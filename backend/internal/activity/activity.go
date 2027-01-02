// Package activity records and lists workspace events.
package activity

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
)

const requestTimeout = 11 * time.Second

var resourceTypePattern = regexp.MustCompile(`^[a-z_]{0,80}$`)

// Entry describes an event. Metadata must contain only allowlisted, non-secret values.
type Entry struct {
	Workspace    uuid.UUID
	Actor        uuid.UUID
	Action       string
	ResourceType string
	Resource     uuid.UUID
	Repository   uuid.UUID
	Outcome      string
	Metadata     map[string]string
}

func optional(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: id != uuid.Nil} }

// Record inserts the event using the caller's transaction. A nil actor marks a verified system event.
func Record(ctx context.Context, q *sqlc.Queries, entry Entry) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if entry.Metadata == nil {
		entry.Metadata = map[string]string{}
	}
	metadata, err := json.Marshal(entry.Metadata)
	if err != nil {
		return err
	}
	return q.InsertActivity(ctx, sqlc.InsertActivityParams{
		ID: id, WorkspaceID: entry.Workspace, ActorID: optional(entry.Actor), Action: entry.Action, ResourceType: entry.ResourceType,
		ResourceID: optional(entry.Resource), RepositoryID: optional(entry.Repository), Outcome: entry.Outcome, Metadata: metadata,
	})
}

// Item is an event as the actor may see it. TaskID is the task to open for a task or branch event, and nil when
// the actor cannot open one.
type Item struct {
	ID           uuid.UUID       `json:"id"`
	WorkspaceID  uuid.UUID       `json:"workspace_id"`
	ActorID      *uuid.UUID      `json:"actor_id"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resource_type"`
	ResourceID   *uuid.UUID      `json:"resource_id"`
	TaskID       *uuid.UUID      `json:"task_id"`
	Outcome      string          `json:"outcome"`
	Metadata     json.RawMessage `json:"metadata"`
	CreatedAt    time.Time       `json:"created_at"`
}

type Page struct {
	Items      []Item  `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

// Access reports which repositories the actor can currently read on GitHub.
type Access interface {
	// ReadableActivity checks the repositories of repository events and of branch events, which can need a stricter check.
	ReadableActivity(ctx context.Context, actor, workspace uuid.UUID, repositories, branchRepositories []uuid.UUID) (readable, branchReadable map[uuid.UUID]bool, err error)
}

type Service struct {
	queries *sqlc.Queries
	access  Access
	logger  *slog.Logger
	limit   middleware.UserLimit
}

func NewService(pool *pgxpool.Pool, access Access, logger *slog.Logger) *Service {
	return &Service{queries: sqlc.New(pool), access: access, logger: logger, limit: middleware.UserLimit{Max: 120}}
}

func (s *Service) Register(r chi.Router, authenticate func(http.Handler) http.Handler) {
	r.With(middleware.Timeout(requestTimeout), middleware.CountUser(&s.limit, &s.limit), authenticate).Get("/api/v1/workspaces/{workspace_id}/activity", s.listHTTP)
}

func pointer(id pgtype.UUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}
	value := uuid.UUID(id.Bytes)
	return &value
}

// List hides events of unreadable repositories from members and viewers. Owners and admins still see
// that the event happened, without its resource or metadata. A page can be short while a cursor is returned.
func (s *Service) List(ctx context.Context, actor, workspace uuid.UUID, limit int, before pgtype.UUID, resourceType string) (Page, error) {
	role, err := s.queries.GetActiveRole(ctx, sqlc.GetActiveRoleParams{WorkspaceID: workspace, UserID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return Page{}, apperr.ErrNotFound
	}
	if err != nil {
		return Page{}, err
	}
	manager := role == "owner" || role == "admin"
	rows, err := s.queries.ListActivity(ctx, sqlc.ListActivityParams{
		WorkspaceID: workspace, ResourceType: pgtype.Text{String: resourceType, Valid: resourceType != ""},
		IncludeInvitations: manager, BeforeID: before, PageLimit: int32(limit + 1),
	})
	if err != nil {
		return Page{}, err
	}
	page := Page{Items: []Item{}}
	if len(rows) > limit {
		rows = rows[:limit]
		next := rows[limit-1].ID.String()
		page.NextCursor = &next
	}
	var repositories []uuid.UUID
	var branchIDs, taskIDs []uuid.UUID
	branchRepositories := map[uuid.UUID]bool{}
	seen := map[uuid.UUID]bool{}
	check := func(id uuid.UUID) {
		if !seen[id] {
			seen[id] = true
			repositories = append(repositories, id)
		}
	}
	for _, row := range rows {
		if row.ResourceType == "branch" {
			if row.ResourceID.Valid {
				branchIDs = append(branchIDs, uuid.UUID(row.ResourceID.Bytes))
			}
			if row.RepositoryID.Valid {
				branchRepositories[uuid.UUID(row.RepositoryID.Bytes)] = true
			}
			continue
		}
		if row.ResourceType == "task" && row.ResourceID.Valid {
			taskIDs = append(taskIDs, uuid.UUID(row.ResourceID.Bytes))
		}
		if row.RepositoryID.Valid {
			check(uuid.UUID(row.RepositoryID.Bytes))
		}
	}
	// A task can have moved since its event, so the repository it is in now must be readable too.
	taskRepositories := map[uuid.UUID]uuid.UUID{}
	if len(taskIDs) > 0 {
		tasks, err := s.queries.ActivityTasks(ctx, sqlc.ActivityTasksParams{WorkspaceID: workspace, TaskIds: taskIDs})
		if err != nil {
			return Page{}, err
		}
		for _, task := range tasks {
			taskRepositories[task.ID] = task.RepositoryID
			check(task.RepositoryID)
		}
	}
	branchRepos, err := s.queries.BranchActivityRepositories(ctx, sqlc.BranchActivityRepositoriesParams{WorkspaceID: workspace, BranchIds: branchIDs})
	if err != nil {
		return Page{}, err
	}
	for _, branch := range branchRepos {
		branchRepositories[branch.PrimaryRepositoryID] = true
	}
	ids := make([]uuid.UUID, 0, len(branchRepositories))
	for id := range branchRepositories {
		ids = append(ids, id)
	}
	readable, branchReadable, err := s.access.ReadableActivity(ctx, actor, workspace, repositories, ids)
	if err != nil {
		return Page{}, err
	}
	role, err = s.queries.GetActiveRole(ctx, sqlc.GetActiveRoleParams{WorkspaceID: workspace, UserID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return Page{}, apperr.ErrNotFound
	}
	if err != nil {
		return Page{}, err
	}
	manager = role == "owner" || role == "admin"
	currentBranches, err := s.queries.BranchActivityRepositories(ctx, sqlc.BranchActivityRepositoriesParams{WorkspaceID: workspace, BranchIds: branchIDs})
	if err != nil {
		return Page{}, err
	}
	primaryAccess := map[uuid.UUID]bool{}
	branchTasks := map[uuid.UUID]*uuid.UUID{}
	for _, branch := range currentBranches {
		primaryAccess[branch.ID] = branchReadable[branch.PrimaryRepositoryID]
		if !branch.TaskDeleted {
			branchTasks[branch.ID] = &branch.TaskID
		}
	}
	for _, row := range rows {
		if !manager && row.ResourceType == "invitation" {
			continue
		}
		item := Item{
			ID: row.ID, WorkspaceID: row.WorkspaceID, ActorID: pointer(row.ActorID), Action: row.Action, ResourceType: row.ResourceType,
			ResourceID: pointer(row.ResourceID), Outcome: row.Outcome, Metadata: row.Metadata, CreatedAt: row.CreatedAt.UTC(),
		}
		allowed := !row.RepositoryID.Valid || readable[uuid.UUID(row.RepositoryID.Bytes)]
		if row.ResourceType == "branch" {
			allowed = row.RepositoryID.Valid && branchReadable[uuid.UUID(row.RepositoryID.Bytes)] && primaryAccess[uuid.UUID(row.ResourceID.Bytes)]
		}
		if !allowed {
			if !manager {
				continue
			}
			item.ResourceID, item.Metadata = nil, json.RawMessage("{}")
		} else if row.ResourceType == "branch" {
			item.TaskID = branchTasks[uuid.UUID(row.ResourceID.Bytes)]
		} else if source, found := taskRepositories[uuid.UUID(row.ResourceID.Bytes)]; row.ResourceType == "task" && found && readable[source] {
			item.TaskID = item.ResourceID
		}
		page.Items = append(page.Items, item)
	}
	return page, nil
}

func (s *Service) listHTTP(w http.ResponseWriter, r *http.Request) {
	actor := auth.ProfileFromContext(r.Context()).User.ID
	workspace, err := middleware.ParseID(chi.URLParam(r, "workspace_id"))
	limit, before, pageErr := middleware.PageParams(r)
	resourceType := r.URL.Query().Get("resource_type")
	if err != nil || pageErr != nil || !resourceTypePattern.MatchString(resourceType) {
		apperr.Write(s.logger, w, "activity", apperr.ErrInvalid)
		return
	}
	page, err := s.List(r.Context(), actor, workspace, limit, before, resourceType)
	if err != nil {
		apperr.Write(s.logger, w, "activity", err)
		return
	}
	middleware.JSON(w, 200, page)
}
