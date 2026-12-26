package workspace

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"refline/backend/internal/activity"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
)

var (
	ErrNotFound  = errors.New("workspace not found")
	ErrForbidden = errors.New("workspace permission denied")
	ErrConflict  = errors.New("workspace slug already exists")
	ErrInvalid   = errors.New("invalid workspace input")
)

type Workspace struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Slug           string    `json:"slug"`
	TaskPrefix     string    `json:"task_prefix"`
	BranchTemplate string    `json:"branch_template"`
	Role           string    `json:"role"`
	CreatedAt      time.Time `json:"created_at"`
	GitHubManaged  bool      `json:"github_managed"`
}

type Page struct {
	Items      []Workspace `json:"items"`
	NextCursor *string     `json:"next_cursor"`
	// Incomplete means that some of the actor's workspaces were left out because GitHub could not confirm access.
	Incomplete bool `json:"incomplete,omitempty"`
}

type UpdateInput struct {
	Name           *string `json:"name,omitempty"`
	BranchTemplate *string `json:"branch_template,omitempty"`
}

type Service struct {
	pool     *pgxpool.Pool
	queries  *sqlc.Queries
	logger   *slog.Logger
	creates  createLimit
	requests middleware.UserLimit
}

func NewService(pool *pgxpool.Pool, logger *slog.Logger) *Service {
	return &Service{pool: pool, queries: sqlc.New(pool), logger: logger, requests: middleware.UserLimit{Max: requestsPerMinute}}
}

func (s *Service) Create(ctx context.Context, actor uuid.UUID, input CreateInput) (Workspace, error) {
	if actor == uuid.Nil || input.Validate() != nil {
		return Workspace{}, ErrInvalid
	}
	prefix := "REF"
	if input.TaskPrefix != nil {
		prefix = *input.TaskPrefix
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Workspace{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Workspace{}, err
	}
	defer tx.Rollback(ctx)
	q := s.queries.WithTx(tx)
	row, err := q.InsertWorkspace(ctx, sqlc.InsertWorkspaceParams{ID: id, Name: strings.TrimSpace(input.Name), Slug: input.Slug, TaskPrefix: prefix, BranchTemplate: DefaultTemplate})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "workspaces_slug_key" {
			return Workspace{}, ErrConflict
		}
		return Workspace{}, err
	}
	if err := q.InsertOwnerMembership(ctx, sqlc.InsertOwnerMembershipParams{WorkspaceID: id, UserID: actor}); err != nil {
		return Workspace{}, err
	}
	if err := RecordCreated(ctx, q, actor, id); err != nil {
		return Workspace{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Workspace{}, err
	}
	return Workspace{row.ID, row.Name, row.Slug, row.TaskPrefix, row.BranchTemplate, "owner", row.CreatedAt.UTC(), false}, nil
}

// RecordCreated adds the first activity event of a workspace.
func RecordCreated(ctx context.Context, q *sqlc.Queries, actor, id uuid.UUID) error {
	return activity.Record(ctx, q, activity.Entry{Workspace: id, Actor: actor, Action: "workspace.created", ResourceType: "workspace", Resource: id, Outcome: "success"})
}

type withheldKey struct{}

// WithWithheld excludes workspaces from List because the actor's current access to them could not be verified.
func WithWithheld(ctx context.Context, ids []uuid.UUID) context.Context {
	return context.WithValue(ctx, withheldKey{}, ids)
}

// withheldWorkspaces never returns nil, which PostgreSQL would read as NULL and match no workspace at all.
func withheldWorkspaces(ctx context.Context) []uuid.UUID {
	if ids, ok := ctx.Value(withheldKey{}).([]uuid.UUID); ok && ids != nil {
		return ids
	}
	return []uuid.UUID{}
}

func (s *Service) List(ctx context.Context, actor uuid.UUID, limit int, cursor string) (Page, error) {
	if actor == uuid.Nil || limit < 1 || limit > 100 {
		return Page{}, ErrInvalid
	}
	var after pgtype.UUID
	if cursor != "" {
		id, err := uuid.Parse(cursor)
		if err != nil || id.Version() != 7 || id.String() != cursor {
			return Page{}, ErrInvalid
		}
		after = pgtype.UUID{Bytes: id, Valid: true}
	}
	withheld := withheldWorkspaces(ctx)
	rows, err := s.queries.ListAccessibleWorkspaces(ctx, sqlc.ListAccessibleWorkspacesParams{ActorID: actor, AfterID: after, WithheldIds: withheld, PageLimit: int32(limit + 1)})
	if err != nil {
		return Page{}, err
	}
	var hidden int64
	if len(withheld) > 0 {
		// Only the actor's own workspaces count. Others must stay undisclosed.
		if hidden, err = s.queries.CountActiveMemberships(ctx, sqlc.CountActiveMembershipsParams{ActorID: actor, WorkspaceIds: withheld}); err != nil {
			return Page{}, err
		}
	}
	page := Page{Items: make([]Workspace, 0, min(len(rows), limit)), Incomplete: hidden > 0}
	for _, row := range rows[:min(len(rows), limit)] {
		page.Items = append(page.Items, Workspace{row.ID, row.Name, row.Slug, row.TaskPrefix, row.BranchTemplate, row.Role, row.CreatedAt.UTC(), row.GithubManaged})
	}
	if len(rows) > limit {
		next := page.Items[len(page.Items)-1].ID.String()
		page.NextCursor = &next
	}
	return page, nil
}

func (s *Service) Get(ctx context.Context, actor, id uuid.UUID) (Workspace, error) {
	row, err := s.queries.GetAccessibleWorkspace(ctx, sqlc.GetAccessibleWorkspaceParams{ActorID: actor, WorkspaceID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Workspace{}, ErrNotFound
	}
	if err != nil {
		return Workspace{}, err
	}
	return Workspace{row.ID, row.Name, row.Slug, row.TaskPrefix, row.BranchTemplate, row.Role, row.CreatedAt.UTC(), row.GithubManaged}, nil
}

func (s *Service) Update(ctx context.Context, actor, id uuid.UUID, input UpdateInput) (Workspace, error) {
	if input.Name == nil && input.BranchTemplate == nil {
		return Workspace{}, ErrInvalid
	}
	var name, template pgtype.Text
	if input.Name != nil {
		value := strings.TrimSpace(*input.Name)
		if !validName(value) {
			return Workspace{}, ErrInvalid
		}
		name = pgtype.Text{String: value, Valid: true}
	}
	if input.BranchTemplate != nil {
		if validateTemplate(*input.BranchTemplate) != nil {
			return Workspace{}, ErrInvalid
		}
		template = pgtype.Text{String: *input.BranchTemplate, Valid: true}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Workspace{}, err
	}
	defer tx.Rollback(ctx)
	q := s.queries.WithTx(tx)
	current, err := q.LockAccessibleWorkspace(ctx, sqlc.LockAccessibleWorkspaceParams{ActorID: actor, WorkspaceID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Workspace{}, ErrNotFound
	}
	if err != nil {
		return Workspace{}, err
	}
	if !CanUpdateSettings(current.Role) {
		return Workspace{}, ErrForbidden
	}
	row, err := q.UpdateAccessibleWorkspace(ctx, sqlc.UpdateAccessibleWorkspaceParams{ActorID: actor, WorkspaceID: id, Name: name, BranchTemplate: template})
	if err != nil {
		return Workspace{}, err
	}
	// Each setting that really changed gets its own event.
	for _, change := range []struct{ field, from, to string }{{"name", current.Name, row.Name}, {"branch_template", current.BranchTemplate, row.BranchTemplate}} {
		if change.from == change.to {
			continue
		}
		if err := activity.Record(ctx, q, activity.Entry{Workspace: id, Actor: actor, Action: "workspace.updated", ResourceType: "workspace", Resource: id, Outcome: "success",
			Metadata: map[string]string{"field": change.field, "from": change.from, "to": change.to}}); err != nil {
			return Workspace{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Workspace{}, err
	}
	return Workspace{row.ID, row.Name, row.Slug, row.TaskPrefix, row.BranchTemplate, row.Role, row.CreatedAt.UTC(), row.GithubManaged}, nil
}

func (s *Service) Archive(ctx context.Context, actor, id uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.queries.WithTx(tx)
	current, err := q.LockAccessibleWorkspace(ctx, sqlc.LockAccessibleWorkspaceParams{ActorID: actor, WorkspaceID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if current.Role != "owner" {
		return ErrForbidden
	}
	changed, err := q.ArchiveOwnedWorkspace(ctx, sqlc.ArchiveOwnedWorkspaceParams{ActorID: actor, WorkspaceID: id})
	if err != nil {
		return err
	}
	if changed != 1 {
		return ErrNotFound
	}
	if err := activity.Record(ctx, q, activity.Entry{Workspace: id, Actor: actor, Action: "workspace.archived", ResourceType: "workspace", Resource: id, Outcome: "success"}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
