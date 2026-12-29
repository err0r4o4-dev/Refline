// Package member manages workspace membership and GitHub-backed invitations.
package member

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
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

// Provider adds invitation and collaborator management operations to repository access. Every call uses the acting user's own token.
type Provider interface {
	repository.Provider
	User(ctx context.Context, token, username string) (id int64, login string, err error)
	UserPermission(ctx context.Context, token, owner, name, username string) (repository.Permission, error)
	// Invite returns zero when access was granted without an invitation.
	Invite(ctx context.Context, token, owner, name, username, permission string) (int64, error)
	CancelInvitation(ctx context.Context, token, owner, name string, invitation int64) error
	// PendingInvitation returns zero when the user has no open invitation.
	PendingInvitation(ctx context.Context, token, owner, name string, user int64) (int64, error)
	Collaborators(ctx context.Context, token, owner, name string, page int) ([]repository.Collaborator, bool, error)
	RemoveCollaborator(ctx context.Context, token, owner, name, username string) error
	IsCollaborator(ctx context.Context, token, owner, name, username string) (bool, error)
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
	forget      func(uuid.UUID)
}

func NewService(pool *pgxpool.Pool, provider Provider, tokens repository.TokenSource, logger *slog.Logger) *Service {
	return &Service{pool: pool, queries: sqlc.New(pool), provider: provider, tokens: tokens, logger: logger,
		requests: middleware.UserLimit{Max: 120}, invites: middleware.UserLimit{Max: 10}}
}

func (s *Service) WithSharedLimit(limit *middleware.SharedLimit) *Service {
	s.sharedLimit = limit
	return s
}

func (s *Service) WithWorkspaceForget(forget func(uuid.UUID)) *Service {
	s.forget = forget
	return s
}

func (s *Service) notifyWorkspaceChanged(workspaceID uuid.UUID) {
	if s.forget != nil {
		s.forget(workspaceID)
	}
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

func (s *Service) UpdateRole(ctx context.Context, actor, workspaceID, user uuid.UUID, replacement string) (Member, error) {
	if replacement != "admin" && replacement != "member" && replacement != "viewer" {
		return Member{}, apperr.ErrInvalid
	}
	var result Member
	changed := false
	err := s.locked(ctx, workspaceID, func(q *sqlc.Queries) error {
		actorRole, err := role(ctx, q, workspaceID, actor)
		if err != nil {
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
		changed = true
		return activity.Record(ctx, q, activity.Entry{Workspace: workspaceID, Actor: actor, Action: "member.role_changed", ResourceType: "member", Resource: user,
			Outcome: "success", Metadata: map[string]string{"username": result.User.Username, "from": previous, "to": replacement}})
	})
	if err == nil && changed {
		s.notifyWorkspaceChanged(workspaceID)
	}
	return result, err
}

func (s *Service) collaboratorLoginByID(ctx context.Context, token, owner, name string, targetID int64) (string, error) {
	for page := 1; page <= 10; page++ {
		items, more, err := s.provider.Collaborators(ctx, token, owner, name, page)
		if err != nil {
			return "", err
		}
		for _, item := range items {
			if item.ID == targetID {
				return item.Username, nil
			}
		}
		if !more {
			return "", nil
		}
	}
	return "", apperr.ProviderUnavailable
}

// Remove ends membership and keeps the row for history. In a manual workspace GitHub repository access is not changed.
// In a GitHub-managed workspace direct collaborator access on every connected repository is revoked first without holding a database connection.
func (s *Service) Remove(ctx context.Context, actor, workspaceID, user uuid.UUID) error {
	managed, err := s.queries.IsGitHubManaged(ctx, workspaceID)
	if err != nil {
		return err
	}
	var repos []sqlc.ListConnectedRepositoriesRow
	if managed {
		actorRole, err := role(ctx, s.queries, workspaceID, actor)
		if err != nil {
			return err
		}
		if !workspace.CanUpdateSettings(actorRole) {
			return apperr.ErrForbidden
		}
		target, err := getMember(ctx, s.queries, workspaceID, user)
		if err != nil {
			return err
		}
		if !workspace.CanChangeRole(actorRole, target.Role, target.Role) {
			return apperr.ErrForbidden
		}
		targetGitHubID, err := strconv.ParseInt(target.User.GitHubID, 10, 64)
		if err != nil {
			return err
		}
		repos, err = s.queries.ListConnectedRepositories(ctx, workspaceID)
		if err != nil {
			return err
		}
		if len(repos) == 0 {
			return errRepoConnected
		}
		for _, repo := range repos {
			if !repo.Usable {
				return errRepoConnected
			}
		}
		token, err := s.tokens.GitHubToken(ctx, actor)
		if err != nil {
			return err
		}
		remotes := make([]repository.Remote, 0, len(repos))
		for _, repo := range repos {
			remote, err := repository.LookupInstalled(ctx, s.provider, token, repo.GithubInstallationID, repo.GithubRepoID, repo.OwnerName, repo.RepoName)
			if errors.Is(err, apperr.ErrNotFound) {
				return errRepoConnected
			}
			if err != nil {
				return err
			}
			if remote.Permission < repository.Admin {
				return errRepoAdmin
			}
			remotes = append(remotes, remote)
		}
		resolvedID, resolvedLogin, userErr := s.provider.User(ctx, token, target.User.Username)
		if userErr != nil && !errors.Is(userErr, apperr.ProviderNotFound) {
			return userErr
		}
		verifiedLogin := ""
		if userErr == nil && resolvedID == targetGitHubID {
			verifiedLogin = resolvedLogin
		}
		for _, remote := range remotes {
			login := verifiedLogin
			if login == "" {
				login, err = s.collaboratorLoginByID(ctx, token, remote.Owner, remote.Name, targetGitHubID)
				if err != nil {
					return err
				}
				if login == "" {
					continue
				}
			}
			if err := s.provider.RemoveCollaborator(ctx, token, remote.Owner, remote.Name, login); err != nil && !errors.Is(err, apperr.ProviderNotFound) {
				return err
			}
			if invID, err := s.provider.PendingInvitation(ctx, token, remote.Owner, remote.Name, targetGitHubID); err == nil && invID > 0 {
				_ = s.provider.CancelInvitation(ctx, token, remote.Owner, remote.Name, invID)
			}
			stillCollaborator, err := s.provider.IsCollaborator(ctx, token, remote.Owner, remote.Name, login)
			if err != nil {
				return err
			}
			if stillCollaborator {
				return errGitHubAccessRemains
			}
		}
	}
	err = s.locked(ctx, workspaceID, func(q *sqlc.Queries) error {
		actorRole, err := role(ctx, q, workspaceID, actor)
		if err != nil {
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
		nowManaged, err := q.IsGitHubManaged(ctx, workspaceID)
		if err != nil {
			return err
		}
		if nowManaged != managed {
			return repository.ErrStateChanged
		}
		if managed {
			nowRepos, err := q.ListConnectedRepositories(ctx, workspaceID)
			if err != nil {
				return err
			}
			if !slices.Equal(repos, nowRepos) {
				return repository.ErrStateChanged
			}
		}
		if err := q.RemoveMember(ctx, sqlc.RemoveMemberParams{WorkspaceID: workspaceID, UserID: user}); err != nil {
			return err
		}
		if err := q.BumpMembershipEpoch(ctx, []uuid.UUID{workspaceID}); err != nil {
			return err
		}
		return activity.Record(ctx, q, activity.Entry{Workspace: workspaceID, Actor: actor, Action: "member.removed", ResourceType: "member", Resource: user,
			Outcome: "success", Metadata: map[string]string{"username": target.User.Username, "role": target.Role}})
	})
	if err == nil && managed {
		s.notifyWorkspaceChanged(workspaceID)
	}
	return err
}
