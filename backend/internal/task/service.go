package task

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
	"refline/backend/internal/repository"
)

var (
	stale = &apperr.Conflict{Code: "version_conflict", Message: "Task changed. Refresh and try again"}
	// Tasks in an inactive repository are read-only, except for a move to an active one.
	errInactive = &apperr.Conflict{Code: "repository_unavailable", Message: "Repository is not active. Move the task to an active repository first"}
)

type RepositoryAccess interface {
	UsableInstallation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (repository.Proof, error)
	ReadableInstallation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (repository.Proof, error)
}

type Service struct {
	pool   *pgxpool.Pool
	q      *sqlc.Queries
	access RepositoryAccess
	logger *slog.Logger
	limit  middleware.UserLimit
}

func NewService(pool *pgxpool.Pool, access RepositoryAccess, logger *slog.Logger) *Service {
	return &Service{pool: pool, q: sqlc.New(pool), access: access, logger: logger, limit: middleware.UserLimit{Max: 120}}
}

type Task struct {
	ID              uuid.UUID   `json:"id"`
	WorkspaceID     uuid.UUID   `json:"workspace_id"`
	RepositoryID    uuid.UUID   `json:"repository_id"`
	RepositoryState string      `json:"repository_state"`
	DisplayID       string      `json:"display_id"`
	TaskNumber      int64       `json:"task_number"`
	Title           string      `json:"title"`
	Description     string      `json:"description"`
	Status          string      `json:"status"`
	Priority        string      `json:"priority"`
	AssigneeIDs     []uuid.UUID `json:"assignee_ids"`
	LabelIDs        []uuid.UUID `json:"label_ids"`
	DueDate         *string     `json:"due_date"`
	Position        string      `json:"position"`
	Version         int64       `json:"version"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	ArchivedAt      *time.Time  `json:"archived_at"`
}

func dateValue(value *string) pgtype.Date {
	if value == nil {
		return pgtype.Date{}
	}
	date, _ := time.Parse(time.DateOnly, *value)
	return pgtype.Date{Time: date, Valid: true}
}

func taskView(ctx context.Context, q *sqlc.Queries, row sqlc.Task, prefix, repositoryState string) (Task, error) {
	assignees, err := q.ListTaskAssignees(ctx, sqlc.ListTaskAssigneesParams{WorkspaceID: row.WorkspaceID, TaskID: row.ID})
	if err != nil {
		return Task{}, err
	}
	labels, err := q.ListTaskLabels(ctx, sqlc.ListTaskLabelsParams{WorkspaceID: row.WorkspaceID, TaskID: row.ID})
	if err != nil {
		return Task{}, err
	}
	result := Task{ID: row.ID, WorkspaceID: row.WorkspaceID, RepositoryID: row.RepositoryID, RepositoryState: repositoryState, DisplayID: fmt.Sprintf("%s-%03d", prefix, row.TaskNumber), TaskNumber: row.TaskNumber, Title: row.Title, Description: row.Description, Status: row.Status, Priority: row.Priority, AssigneeIDs: append([]uuid.UUID{}, assignees...), LabelIDs: append([]uuid.UUID{}, labels...), Position: strconv.FormatInt(row.Position, 10), Version: row.Version, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
	if row.DueDate.Valid {
		value := row.DueDate.Time.Format(time.DateOnly)
		result.DueDate = &value
	}
	if row.ArchivedAt.Valid {
		result.ArchivedAt = &row.ArchivedAt.Time
	}
	return result, nil
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	return err
}

func canWrite(role string) bool { return role == "owner" || role == "admin" || role == "member" }

func (s *Service) checkWorkspace(ctx context.Context, actor, workspace uuid.UUID, write bool) error {
	role, err := s.q.GetActiveRole(ctx, sqlc.GetActiveRoleParams{WorkspaceID: workspace, UserID: actor})
	if err != nil {
		return notFound(err)
	}
	if write && !canWrite(role) {
		return apperr.ErrForbidden
	}
	return nil
}

func lockWorkspace(ctx context.Context, q *sqlc.Queries, actor, workspace uuid.UUID, write bool) (sqlc.LockAccessibleWorkspaceRow, error) {
	row, err := q.LockAccessibleWorkspace(ctx, sqlc.LockAccessibleWorkspaceParams{WorkspaceID: workspace, ActorID: actor})
	if err != nil {
		return row, notFound(err)
	}
	if write && !canWrite(row.Role) {
		return row, apperr.ErrForbidden
	}
	return row, nil
}

func lockRepo(ctx context.Context, q *sqlc.Queries, workspace, id uuid.UUID, proof repository.Proof) error {
	current, err := q.LockTaskRepository(ctx, sqlc.LockTaskRepositoryParams{WorkspaceID: workspace, ID: id})
	if err != nil {
		return notFound(err)
	}
	if current.GithubInstallationID != proof.Installation {
		return apperr.ErrNotFound
	}
	if current.State != proof.State {
		return repository.ErrStateChanged
	}
	return nil
}

// links replaces only the given associations. Assignments that stay are not
// rewritten: they may belong to a removed member, who cannot be assigned again.
func links(ctx context.Context, q *sqlc.Queries, workspace, id uuid.UUID, assignees, labels *[]uuid.UUID) error {
	if assignees != nil {
		// A nil slice would become NULL and match no rows.
		keep := append([]uuid.UUID{}, *assignees...)
		if err := q.RemoveTaskAssigneesExcept(ctx, sqlc.RemoveTaskAssigneesExceptParams{WorkspaceID: workspace, TaskID: id, KeepIds: keep}); err != nil {
			return err
		}
		current, err := q.ListTaskAssignees(ctx, sqlc.ListTaskAssigneesParams{WorkspaceID: workspace, TaskID: id})
		if err != nil {
			return err
		}
		for _, user := range *assignees {
			if slices.Contains(current, user) {
				continue
			}
			count, err := q.AddTaskAssignee(ctx, sqlc.AddTaskAssigneeParams{WorkspaceID: workspace, TaskID: id, UserID: user})
			if err != nil {
				return err
			}
			if count != 1 {
				return apperr.ErrInvalid
			}
		}
	}
	if labels != nil {
		if err := q.ClearTaskLabels(ctx, sqlc.ClearTaskLabelsParams{WorkspaceID: workspace, TaskID: id}); err != nil {
			return err
		}
		for _, label := range *labels {
			count, err := q.AddTaskLabel(ctx, sqlc.AddTaskLabelParams{WorkspaceID: workspace, TaskID: id, LabelID: label})
			if err != nil {
				return err
			}
			if count != 1 {
				return apperr.ErrInvalid
			}
		}
	}
	return nil
}

// All board mutations hold the workspace lock. Rebalance positions only when
// adjacent keys have no gap; IDs and task versions remain stable for other cards.
func position(ctx context.Context, q *sqlc.Queries, workspace, repo, id uuid.UUID, status string, before *uuid.UUID) (int64, error) {
	rows, err := q.ListColumnTasks(ctx, sqlc.ListColumnTasksParams{WorkspaceID: workspace, RepositoryID: repo, Status: status})
	if err != nil {
		return 0, err
	}
	rows = slices.DeleteFunc(rows, func(row sqlc.ListColumnTasksRow) bool { return row.ID == id })
	index := len(rows)
	if before != nil {
		index = slices.IndexFunc(rows, func(row sqlc.ListColumnTasksRow) bool { return row.ID == *before })
		if index < 0 {
			return 0, apperr.ErrInvalid
		}
	}
	var low int64
	if index > 0 {
		low = rows[index-1].Position
	}
	if index == len(rows) && low < 9223372036854774783 {
		return low + 1024, nil
	}
	if index < len(rows) && rows[index].Position > low+1 && low >= 0 {
		return low + (rows[index].Position-low)/2, nil
	}
	for i, row := range rows {
		slot := i + 1
		if i >= index {
			slot++
		}
		if err := q.SetTaskPosition(ctx, sqlc.SetTaskPositionParams{WorkspaceID: workspace, ID: row.ID, Position: int64(slot) * 1024}); err != nil {
			return 0, err
		}
	}
	return int64(index+1) * 1024, nil
}

func record(ctx context.Context, q *sqlc.Queries, actor uuid.UUID, row sqlc.Task, action string) error {
	return activity.Record(ctx, q, activity.Entry{Workspace: row.WorkspaceID, Actor: actor, Action: action, ResourceType: "task", Resource: row.ID, Repository: row.RepositoryID, Outcome: "success"})
}

func (s *Service) Create(ctx context.Context, actor, workspace uuid.UUID, input CreateInput) (Task, error) {
	if err := input.Validate(); err != nil {
		return Task{}, err
	}
	if err := s.checkWorkspace(ctx, actor, workspace, true); err != nil {
		return Task{}, err
	}
	proof, err := s.access.UsableInstallation(ctx, actor, workspace, input.RepositoryID)
	if err != nil {
		return Task{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	locked, err := lockWorkspace(ctx, q, actor, workspace, true)
	if err != nil {
		return Task{}, err
	}
	if err := lockRepo(ctx, q, workspace, input.RepositoryID, proof); err != nil {
		return Task{}, err
	}
	number, err := q.AllocateTaskNumber(ctx, workspace)
	if err != nil {
		return Task{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Task{}, err
	}
	pos, err := position(ctx, q, workspace, input.RepositoryID, id, input.Status, nil)
	if err != nil {
		return Task{}, err
	}
	row, err := q.InsertTask(ctx, sqlc.InsertTaskParams{ID: id, WorkspaceID: workspace, RepositoryID: input.RepositoryID, TaskNumber: number, Title: input.Title, Description: input.Description, Status: input.Status, Priority: input.Priority, DueDate: dateValue(input.DueDate), Position: pos, CreatedBy: actor})
	if err != nil {
		return Task{}, err
	}
	if err := links(ctx, q, workspace, id, &input.AssigneeIDs, &input.LabelIDs); err != nil {
		return Task{}, err
	}
	if err := record(ctx, q, actor, row, "task.created"); err != nil {
		return Task{}, err
	}
	result, err := taskView(ctx, q, row, locked.TaskPrefix, proof.State)
	if err != nil {
		return Task{}, err
	}
	return result, tx.Commit(ctx)
}

func (s *Service) Get(ctx context.Context, actor, id uuid.UUID) (Task, error) {
	result, _, err := s.getWithProof(ctx, actor, id)
	return result, err
}

func (s *Service) getWithProof(ctx context.Context, actor, id uuid.UUID) (Task, repository.Proof, error) {
	row, err := s.q.FindMemberTask(ctx, sqlc.FindMemberTaskParams{ActorID: actor, TaskID: id})
	if err != nil {
		return Task{}, repository.Proof{}, notFound(err)
	}
	proof, err := s.access.ReadableInstallation(ctx, actor, row.WorkspaceID, row.RepositoryID)
	if err != nil {
		return Task{}, repository.Proof{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Task{}, repository.Proof{}, err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	locked, err := lockWorkspace(ctx, q, actor, row.WorkspaceID, false)
	if err != nil {
		return Task{}, repository.Proof{}, err
	}
	current, err := q.GetWorkspaceTask(ctx, sqlc.GetWorkspaceTaskParams{WorkspaceID: row.WorkspaceID, ID: id})
	if err != nil {
		return Task{}, repository.Proof{}, notFound(err)
	}
	if current.RepositoryID != row.RepositoryID {
		return Task{}, repository.Proof{}, stale
	}
	if err := lockRepo(ctx, q, row.WorkspaceID, row.RepositoryID, proof); err != nil {
		return Task{}, repository.Proof{}, err
	}
	result, err := taskView(ctx, q, current, locked.TaskPrefix, proof.State)
	if err != nil {
		return Task{}, repository.Proof{}, err
	}
	return result, proof, tx.Commit(ctx)
}

func (s *Service) Update(ctx context.Context, actor, id uuid.UUID, input UpdateInput) (Task, error) {
	current, source, err := s.getWithProof(ctx, actor, id)
	if err != nil {
		return Task{}, err
	}
	if err := s.checkWorkspace(ctx, actor, current.WorkspaceID, true); err != nil {
		return Task{}, err
	}
	if current.Version != input.Version || current.ArchivedAt != nil {
		return Task{}, stale
	}
	fields, before, err := input.apply(current)
	if err != nil {
		return Task{}, err
	}
	if !source.Active() && fields.RepositoryID == current.RepositoryID {
		return Task{}, errInactive
	}
	destination := source
	if fields.RepositoryID != current.RepositoryID {
		destination, err = s.access.UsableInstallation(ctx, actor, current.WorkspaceID, fields.RepositoryID)
		if err != nil {
			return Task{}, err
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	locked, err := lockWorkspace(ctx, q, actor, current.WorkspaceID, true)
	if err != nil {
		return Task{}, err
	}
	row, err := q.GetWorkspaceTask(ctx, sqlc.GetWorkspaceTaskParams{WorkspaceID: current.WorkspaceID, ID: id})
	if err != nil {
		return Task{}, notFound(err)
	}
	if row.Version != input.Version || row.ArchivedAt.Valid {
		return Task{}, stale
	}
	if row.RepositoryID != current.RepositoryID {
		return Task{}, stale
	}
	// Lock repositories in ID order, like webhook updates, to avoid deadlocks.
	proofs := map[uuid.UUID]repository.Proof{row.RepositoryID: source, fields.RepositoryID: destination}
	for _, repo := range slices.SortedFunc(maps.Keys(proofs), func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) }) {
		if err := lockRepo(ctx, q, current.WorkspaceID, repo, proofs[repo]); err != nil {
			return Task{}, err
		}
	}
	pos := row.Position
	if fields.RepositoryID != row.RepositoryID || fields.Status != row.Status || input.BeforeTaskID != nil {
		pos, err = position(ctx, q, current.WorkspaceID, fields.RepositoryID, id, fields.Status, before)
		if err != nil {
			return Task{}, err
		}
	}
	row, err = q.UpdateTask(ctx, sqlc.UpdateTaskParams{RepositoryID: fields.RepositoryID, Title: fields.Title, Description: fields.Description, Status: fields.Status, Priority: fields.Priority, DueDate: dateValue(fields.DueDate), Position: pos, WorkspaceID: current.WorkspaceID, ID: id, ExpectedVersion: input.Version})
	if err != nil {
		return Task{}, err
	}
	if err := links(ctx, q, current.WorkspaceID, id, input.AssigneeIDs, input.LabelIDs); err != nil {
		return Task{}, err
	}
	if err := record(ctx, q, actor, row, "task.updated"); err != nil {
		return Task{}, err
	}
	result, err := taskView(ctx, q, row, locked.TaskPrefix, destination.State)
	if err != nil {
		return Task{}, err
	}
	return result, tx.Commit(ctx)
}

func (s *Service) Archive(ctx context.Context, actor, id uuid.UUID, version int64) error {
	current, source, err := s.getWithProof(ctx, actor, id)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	if _, err := lockWorkspace(ctx, q, actor, current.WorkspaceID, true); err != nil {
		return err
	}
	if err := lockRepo(ctx, q, current.WorkspaceID, current.RepositoryID, source); err != nil {
		return err
	}
	if current.Version != version || current.ArchivedAt != nil {
		return stale
	}
	if !source.Active() {
		return errInactive
	}
	row, err := q.ArchiveTask(ctx, sqlc.ArchiveTaskParams{WorkspaceID: current.WorkspaceID, ID: id, Version: version})
	if errors.Is(err, pgx.ErrNoRows) {
		return stale
	}
	if err != nil {
		return err
	}
	if err := record(ctx, q, actor, row, "task.archived"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) List(ctx context.Context, actor uuid.UUID, filter sqlc.ListTasksParams) (repository.Page[Task], error) {
	page := repository.Page[Task]{Items: []Task{}}
	if err := s.checkWorkspace(ctx, actor, filter.WorkspaceID, false); err != nil {
		return page, err
	}
	repos, err := s.q.ListTaskRepositories(ctx, sqlc.ListTaskRepositoriesParams{
		WorkspaceID: filter.WorkspaceID, AfterID: filter.AfterID, RepositoryID: filter.RepositoryID,
		Status: filter.Status, Priority: filter.Priority, Search: filter.Search,
		AssigneeID: filter.AssigneeID, LabelID: filter.LabelID,
	})
	if err != nil {
		return page, err
	}
	readable, err := s.repositoryProofs(ctx, actor, filter.WorkspaceID, repos, s.access.ReadableInstallation)
	if err != nil {
		return page, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return page, err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	locked, err := lockWorkspace(ctx, q, actor, filter.WorkspaceID, false)
	if err != nil {
		return page, err
	}
	// Apply access restrictions before pagination. A cursor may reference only
	// a task included in the returned page, never an inaccessible task.
	filter.ReadableRepositoryIds = make([]uuid.UUID, 0, len(readable))
	for _, repo := range repos {
		proof, ok := readable[repo]
		if !ok {
			continue
		}
		if err := lockRepo(ctx, q, filter.WorkspaceID, repo, proof); errors.Is(err, apperr.ErrNotFound) {
			continue
		} else if err != nil {
			return page, err
		}
		filter.ReadableRepositoryIds = append(filter.ReadableRepositoryIds, repo)
	}
	limit := filter.PageLimit
	filter.PageLimit++
	rows, err := q.ListTasks(ctx, filter)
	if err != nil {
		return page, err
	}
	if len(rows) > int(limit) {
		rows = rows[:limit]
		cursor := rows[len(rows)-1].ID.String()
		page.NextCursor = &cursor
	}
	for _, row := range rows {
		item, err := taskView(ctx, q, row, locked.TaskPrefix, readable[row.RepositoryID].State)
		if err != nil {
			return page, err
		}
		page.Items = append(page.Items, item)
	}
	return page, tx.Commit(ctx)
}

func (s *Service) repositoryProofs(ctx context.Context, actor, workspace uuid.UUID, repos []uuid.UUID,
	prove func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (repository.Proof, error)) (map[uuid.UUID]repository.Proof, error) {
	proofs := make(map[uuid.UUID]repository.Proof, len(repos))
	var mutex sync.Mutex
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(8)
	for _, repo := range repos {
		group.Go(func() error {
			proof, err := prove(groupCtx, actor, workspace, repo)
			if errors.Is(err, apperr.ErrNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			mutex.Lock()
			proofs[repo] = proof
			mutex.Unlock()
			return nil
		})
	}
	return proofs, group.Wait()
}
