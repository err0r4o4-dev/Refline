// Package member manages workspace membership and GitHub-backed invitations.
package member

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
	"refline/backend/internal/repository"
	"refline/backend/internal/workspace"
)

// Provider adds invitation operations to repository access. Every call uses the acting user's own token.
type Provider interface {
	repository.Provider
	User(ctx context.Context, token, username string) (id int64, login string, err error)
	UserPermission(ctx context.Context, token, owner, name, username string) (repository.Permission, error)
	// Invite returns zero when access was granted without an invitation.
	Invite(ctx context.Context, token, owner, name, username, permission string) (int64, error)
	CancelInvitation(ctx context.Context, token, owner, name string, invitation int64) error
	// PendingInvitation returns zero when the user has no open invitation.
	PendingInvitation(ctx context.Context, token, owner, name string, user int64) (int64, error)
}

type Member struct {
	HasSignedIn bool      `json:"has_signed_in"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	User        auth.User `json:"user"`
	Role        string    `json:"role"`
	JoinedAt    time.Time `json:"joined_at"`
}

type Service struct {
	pool        *pgxpool.Pool
	queries     *sqlc.Queries
	provider    Provider
	tokens      repository.TokenSource
	logger      *slog.Logger
	requests    middleware.UserLimit
	invites     middleware.UserLimit
	sharedLimit *middleware.SharedLimit
}

func NewService(pool *pgxpool.Pool, provider Provider, tokens repository.TokenSource, logger *slog.Logger) *Service {
	return &Service{pool: pool, queries: sqlc.New(pool), provider: provider, tokens: tokens, logger: logger,
		requests: middleware.UserLimit{Max: 120}, invites: middleware.UserLimit{Max: 10}}
}

func (s *Service) WithSharedLimit(limit *middleware.SharedLimit) *Service {
	s.sharedLimit = limit
	return s
}

func role(ctx context.Context, q *sqlc.Queries, workspace, user uuid.UUID) (string, error) {
	value, err := q.GetActiveRole(ctx, sqlc.GetActiveRoleParams{WorkspaceID: workspace, UserID: user})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.ErrNotFound
	}
	return value, err
}

// locked runs change in a transaction that serializes membership and invitation changes of one workspace.
func (s *Service) locked(ctx context.Context, workspace uuid.UUID, change func(*sqlc.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.queries.WithTx(tx)
	if _, err := q.LockWorkspace(ctx, workspace); errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	} else if err != nil {
		return err
	}
	if err := change(q); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func memberFrom(row sqlc.GetMemberRow) Member {
	return Member{WorkspaceID: row.WorkspaceID, User: auth.NewUser(row.ID, row.GithubID, row.Username, row.AvatarUrl), Role: row.Role, JoinedAt: row.JoinedAt.UTC(), HasSignedIn: row.HasSignedIn}
}

func getMember(ctx context.Context, q *sqlc.Queries, workspace, user uuid.UUID) (Member, error) {
	row, err := q.GetMember(ctx, sqlc.GetMemberParams{WorkspaceID: workspace, UserID: user})
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, apperr.ErrNotFound
	}
	if err != nil {
		return Member{}, err
	}
	return memberFrom(row), nil
}

func (s *Service) List(ctx context.Context, actor, workspace uuid.UUID, limit int, after pgtype.UUID) (repository.Page[Member], error) {
	page := repository.Page[Member]{Items: []Member{}}
	if _, err := role(ctx, s.queries, workspace, actor); err != nil {
		return page, err
	}
	rows, err := s.queries.ListMembers(ctx, sqlc.ListMembersParams{WorkspaceID: workspace, AfterID: after, PageLimit: int32(limit + 1)})
	if err != nil {
		return page, err
	}
	if len(rows) > limit {
		rows = rows[:limit]
		next := rows[limit-1].ID.String()
		page.NextCursor = &next
	}
	for _, row := range rows {
		page.Items = append(page.Items, memberFrom(sqlc.GetMemberRow(row)))
	}
	return page, nil
}

func requireManualMembership(ctx context.Context, q *sqlc.Queries, workspaceID uuid.UUID) error {
	managed, err := q.IsGitHubManaged(ctx, workspaceID)
	if err != nil {
		return err
	}
	if managed {
		return apperr.ErrForbidden
	}
	return nil
}

func (s *Service) UpdateRole(ctx context.Context, actor, workspaceID, user uuid.UUID, replacement string) (Member, error) {
	if replacement != "admin" && replacement != "member" && replacement != "viewer" {
		return Member{}, apperr.ErrInvalid
	}
	var result Member
	err := s.locked(ctx, workspaceID, func(q *sqlc.Queries) error {
		actorRole, err := role(ctx, q, workspaceID, actor)
		if err != nil {
			return err
		}
		if err := requireManualMembership(ctx, q, workspaceID); err != nil {
			return err
		}
		if !workspace.CanUpdateSettings(actorRole) {
			return apperr.ErrForbidden
		}
		if result, err = getMember(ctx, q, workspaceID, user); err != nil {
			return err
		}
		if !workspace.CanChangeRole(actorRole, result.Role, replacement) {
			return apperr.ErrForbidden
		}
		if result.Role == replacement {
			return nil
		}
		previous := result.Role
		result.Role = replacement
		if err := q.UpdateMemberRole(ctx, sqlc.UpdateMemberRoleParams{WorkspaceID: workspaceID, UserID: user, Role: replacement}); err != nil {
			return err
		}
		return activity.Record(ctx, q, activity.Entry{Workspace: workspaceID, Actor: actor, Action: "member.role_changed", ResourceType: "member", Resource: user,
			Outcome: "success", Metadata: map[string]string{"username": result.User.Username, "from": previous, "to": replacement}})
	})
	return result, err
}

// Remove ends membership and keeps the row for history. GitHub repository access is not changed.
func (s *Service) Remove(ctx context.Context, actor, workspaceID, user uuid.UUID) error {
	return s.locked(ctx, workspaceID, func(q *sqlc.Queries) error {
		actorRole, err := role(ctx, q, workspaceID, actor)
		if err != nil {
			return err
		}
		if err := requireManualMembership(ctx, q, workspaceID); err != nil {
			return err
		}
		if !workspace.CanUpdateSettings(actorRole) {
			return apperr.ErrForbidden
		}
		target, err := getMember(ctx, q, workspaceID, user)
		if err != nil {
			return err
		}
		if !workspace.CanChangeRole(actorRole, target.Role, target.Role) {
			return apperr.ErrForbidden
		}
		if err := q.RemoveMember(ctx, sqlc.RemoveMemberParams{WorkspaceID: workspaceID, UserID: user}); err != nil {
			return err
		}
		return activity.Record(ctx, q, activity.Entry{Workspace: workspaceID, Actor: actor, Action: "member.removed", ResourceType: "member", Resource: user,
			Outcome: "success", Metadata: map[string]string{"username": target.User.Username, "role": target.Role}})
	})
}
