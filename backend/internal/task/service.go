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
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
	"refline/backend/internal/repository"
)

var (
	stale = &apperr.Conflict{Code: "version_conflict", Message: "Task changed. Refresh and try again"}
	// A card leaves its column when someone moves or archives it during a drag.
	errBoardChanged = &apperr.Conflict{Code: "board_changed", Message: "Board changed. Refresh and try again"}
	// Tasks in an inactive repository are read-only, except for a move to an active one.
	errInactive = &apperr.Conflict{Code: "repository_unavailable", Message: "Repository is not active. Move the task to an active repository first"}
	// An archived task cannot move, so only the repository can become active again.
	errRestoreInactive = &apperr.Conflict{Code: "repository_unavailable", Message: "Repository is not active. Reconnect it to restore the task"}
	errDeleteInactive  = &apperr.Conflict{Code: "repository_unavailable", Message: "Repository is not active. Reconnect it to delete the task"}
)

type RepositoryAccess interface {
	UsableInstallation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (repository.Proof, error)
	ReadableInstallation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (repository.Proof, error)
	Proofs(ctx context.Context, actor, workspace uuid.UUID, ids []uuid.UUID, allowInactive bool) (proofs map[uuid.UUID]repository.Proof, failed, err error)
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
	TaskType        *string     `json:"task_type"`
	AssigneeIDs     []uuid.UUID `json:"assignee_ids"`
	DueDate         *string     `json:"due_date"`
	Position        string      `json:"position"`
	Version         int64       `json:"version"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	ArchivedAt      *time.Time  `json:"archived_at"`
	// MergeChecks is the CI state of the merged work, or nil without a merge that Refline follows.
	MergeChecks *string `json:"merge_checks"`
}

// mergeCheckOrder puts the state that needs attention first.
var mergeCheckOrder = []string{"failed", "waiting", "unavailable", "none", "passed"}

func dateValue(value *string) pgtype.Date {
	if value == nil {
		return pgtype.Date{}
	}
	date, _ := time.Parse(time.DateOnly, *value)
	return pgtype.Date{Time: date, Valid: true}
}

func taskView(ctx context.Context, q *sqlc.Queries, row sqlc.Task, prefix, repositoryState string) (Task, error) {
	items, err := taskViews(ctx, q, row.WorkspaceID, []sqlc.Task{row}, prefix, map[uuid.UUID]string{row.RepositoryID: repositoryState})
	if err != nil {
		return Task{}, err
	}
	return items[0], nil
}

func taskViews(ctx context.Context, q *sqlc.Queries, workspace uuid.UUID, rows []sqlc.Task, prefix string, states map[uuid.UUID]string) ([]Task, error) {
	items := make([]Task, 0, len(rows))
	if len(rows) == 0 {
		return items, nil
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	assigned, err := q.ListAssigneesOfTasks(ctx, sqlc.ListAssigneesOfTasksParams{WorkspaceID: workspace, TaskIds: ids})
	if err != nil {
		return nil, err
	}
	assignees := map[uuid.UUID][]uuid.UUID{}
	for _, link := range assigned {
		assignees[link.TaskID] = append(assignees[link.TaskID], link.UserID)
	}
	checks, err := q.ListMergeChecksOfTasks(ctx, sqlc.ListMergeChecksOfTasksParams{WorkspaceID: workspace, TaskIds: ids})
	if err != nil {
		return nil, err
	}
	mergeChecks := map[uuid.UUID]string{}
	for _, check := range checks {
		current, found := mergeChecks[check.TaskID]
		if !found || slices.Index(mergeCheckOrder, check.MergeChecks) < slices.Index(mergeCheckOrder, current) {
			mergeChecks[check.TaskID] = check.MergeChecks
		}
	}
	for _, row := range rows {
		item := Task{ID: row.ID, WorkspaceID: row.WorkspaceID, RepositoryID: row.RepositoryID, RepositoryState: states[row.RepositoryID], DisplayID: fmt.Sprintf("%s-%03d", prefix, row.TaskNumber), TaskNumber: row.TaskNumber, Title: row.Title, Description: row.Description, Status: row.Status, Priority: row.Priority, AssigneeIDs: append([]uuid.UUID{}, assignees[row.ID]...), Position: strconv.FormatInt(row.Position, 10), Version: row.Version, CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC()}
		if row.TaskType.Valid {
			item.TaskType = &row.TaskType.String
		}
		if row.DueDate.Valid {
			value := row.DueDate.Time.Format(time.DateOnly)
			item.DueDate = &value
		}
		if row.ArchivedAt.Valid {
			value := row.ArchivedAt.Time.UTC()
			item.ArchivedAt = &value
		}
		if state, found := mergeChecks[row.ID]; found {
			item.MergeChecks = &state
		}
		items = append(items, item)
	}
	return items, nil
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	return err
}

func canWrite(role string) bool { return role == "owner" || role == "admin" || role == "member" }

// canDelete is stricter than canWrite, because nobody can undo a deletion.
func canDelete(role string) bool { return role == "owner" || role == "admin" }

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

// lockWorkspace serializes writers in one workspace. Reads use snapshot instead.
func lockWorkspace(ctx context.Context, q *sqlc.Queries, actor, workspace uuid.UUID) (sqlc.LockAccessibleWorkspaceRow, error) {
	row, err := q.LockAccessibleWorkspace(ctx, sqlc.LockAccessibleWorkspaceParams{WorkspaceID: workspace, ActorID: actor})
	if err != nil {
		return row, notFound(err)
	}
	if !canWrite(row.Role) {
		return row, apperr.ErrForbidden
	}
	return row, nil
}

// snapshot starts a read-only view of the database for an active member. All
// reads see one committed state without locks, so readers never wait for writers.
func (s *Service) snapshot(ctx context.Context, actor, workspace uuid.UUID) (pgx.Tx, *sqlc.Queries, sqlc.GetAccessibleWorkspaceRow, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, nil, sqlc.GetAccessibleWorkspaceRow{}, err
	}
	q := s.q.WithTx(tx)
	row, err := q.GetAccessibleWorkspace(ctx, sqlc.GetAccessibleWorkspaceParams{WorkspaceID: workspace, ActorID: actor})
	if err != nil {
		_ = tx.Rollback(ctx)
		return nil, nil, row, notFound(err)
	}
	return tx, q, row, nil
}

// checkProofs returns the repositories whose proof still matches the snapshot.
// A changed installation drops the repository. A changed state is a conflict.
func checkProofs(ctx context.Context, q *sqlc.Queries, workspace uuid.UUID, proofs map[uuid.UUID]repository.Proof) ([]uuid.UUID, error) {
	rows, err := q.ListRepositoriesByID(ctx, sqlc.ListRepositoriesByIDParams{WorkspaceID: workspace, RepositoryIds: slices.AppendSeq([]uuid.UUID{}, maps.Keys(proofs))})
	if err != nil {
		return nil, err
	}
	valid := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		err := checkProof(proofs[row.ID], row.GithubInstallationID, row.State)
		if errors.Is(err, apperr.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		valid = append(valid, row.ID)
	}
	return valid, nil
}

func lockRepo(ctx context.Context, q *sqlc.Queries, workspace, id uuid.UUID, proof repository.Proof) error {
	current, err := q.LockTaskRepository(ctx, sqlc.LockTaskRepositoryParams{WorkspaceID: workspace, ID: id})
	if err != nil {
		return notFound(err)
	}
	return checkProof(proof, current.GithubInstallationID, current.State)
}

func checkProof(proof repository.Proof, installation int64, state string) error {
	if installation != proof.Installation {
		return apperr.ErrNotFound
	}
	if state != proof.State {
		return repository.ErrStateChanged
	}
	return nil
}

// links replaces only the given associations. Assignments that stay are not
// rewritten: they may belong to a removed member, who cannot be assigned again.
func links(ctx context.Context, q *sqlc.Queries, workspace, id uuid.UUID, assignees *[]uuid.UUID) error {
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
			return 0, errBoardChanged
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

var systemMoves = map[string]string{"in_progress": "task.started", "merged": "task.merged", "done": "task.completed"}

// MoveBySystem moves a task to the end of a column after a verified event. The caller holds the
// workspace lock. It reports false when the task is archived or not in one of the from statuses.
func MoveBySystem(ctx context.Context, q *sqlc.Queries, workspace, id uuid.UUID, from []string, to string) (bool, error) {
	row, err := q.GetWorkspaceTask(ctx, sqlc.GetWorkspaceTaskParams{WorkspaceID: workspace, ID: id})
	if err != nil {
		return false, notFound(err)
	}
	if row.ArchivedAt.Valid || !slices.Contains(from, row.Status) {
		return false, nil
	}
	pos, err := position(ctx, q, workspace, row.RepositoryID, id, to, nil)
	if err != nil {
		return false, err
	}
	action := systemMoves[to]
	if to == "in_progress" && row.Status != "todo" {
		action = "task.reopened"
	}
	if row, err = q.MoveTaskStatus(ctx, sqlc.MoveTaskStatusParams{WorkspaceID: workspace, ID: id, Status: to, Position: pos}); err != nil {
		return false, err
	}
	return true, record(ctx, q, uuid.Nil, row, action)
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
	locked, err := lockWorkspace(ctx, q, actor, workspace)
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
	row, err := q.InsertTask(ctx, sqlc.InsertTaskParams{ID: id, WorkspaceID: workspace, RepositoryID: input.RepositoryID, TaskNumber: number, Title: input.Title, Description: input.Description, Status: input.Status, Priority: input.Priority, TaskType: pgtype.Text{String: input.TaskType, Valid: true}, DueDate: dateValue(input.DueDate), Position: pos, CreatedBy: actor})
	if err != nil {
		return Task{}, err
	}
	if err := links(ctx, q, workspace, id, &input.AssigneeIDs); err != nil {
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
	tx, q, space, err := s.snapshot(ctx, actor, row.WorkspaceID)
	if err != nil {
		return Task{}, repository.Proof{}, err
	}
	defer tx.Rollback(ctx)
	current, err := q.GetWorkspaceTask(ctx, sqlc.GetWorkspaceTaskParams{WorkspaceID: row.WorkspaceID, ID: id})
	if err != nil {
		return Task{}, repository.Proof{}, notFound(err)
	}
	if current.DeletedAt.Valid {
		return Task{}, repository.Proof{}, apperr.ErrNotFound
	}
	if current.RepositoryID != row.RepositoryID {
		return Task{}, repository.Proof{}, stale
	}
	valid, err := checkProofs(ctx, q, row.WorkspaceID, map[uuid.UUID]repository.Proof{row.RepositoryID: proof})
	if err != nil {
		return Task{}, repository.Proof{}, err
	}
	if len(valid) == 0 {
		return Task{}, repository.Proof{}, apperr.ErrNotFound
	}
	result, err := taskView(ctx, q, current, space.TaskPrefix, proof.State)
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
	if !source.CanWrite {
		return Task{}, apperr.ErrForbidden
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
	locked, err := lockWorkspace(ctx, q, actor, current.WorkspaceID)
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
	row, err = q.UpdateTask(ctx, sqlc.UpdateTaskParams{RepositoryID: fields.RepositoryID, Title: fields.Title, Description: fields.Description, Status: fields.Status, Priority: fields.Priority, TaskType: pgtype.Text{String: fields.TaskType, Valid: fields.TaskType != ""}, DueDate: dateValue(fields.DueDate), Position: pos, WorkspaceID: current.WorkspaceID, ID: id, ExpectedVersion: input.Version})
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, stale
	}
	if err != nil {
		return Task{}, err
	}
	if err := links(ctx, q, current.WorkspaceID, id, input.AssigneeIDs); err != nil {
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
	if !source.CanWrite {
		return apperr.ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	if _, err := lockWorkspace(ctx, q, actor, current.WorkspaceID); err != nil {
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

// Restore returns an archived task to the end of the column it had. It needs the same access as Archive.
func (s *Service) Restore(ctx context.Context, actor, id uuid.UUID, version int64) (Task, error) {
	current, source, err := s.getWithProof(ctx, actor, id)
	if err != nil {
		return Task{}, err
	}
	if !source.CanWrite {
		return Task{}, apperr.ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	locked, err := lockWorkspace(ctx, q, actor, current.WorkspaceID)
	if err != nil {
		return Task{}, err
	}
	if err := lockRepo(ctx, q, current.WorkspaceID, current.RepositoryID, source); err != nil {
		return Task{}, err
	}
	if current.Version != version || current.ArchivedAt == nil {
		return Task{}, stale
	}
	if !source.Active() {
		return Task{}, errRestoreInactive
	}
	// Every change raises the version, so RestoreTask matches only if the column below is still the right one.
	pos, err := position(ctx, q, current.WorkspaceID, current.RepositoryID, id, current.Status, nil)
	if err != nil {
		return Task{}, err
	}
	row, err := q.RestoreTask(ctx, sqlc.RestoreTaskParams{Position: pos, WorkspaceID: current.WorkspaceID, ID: id, ExpectedVersion: version})
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, stale
	}
	if err != nil {
		return Task{}, err
	}
	if err := record(ctx, q, actor, row, "task.restored"); err != nil {
		return Task{}, err
	}
	result, err := taskView(ctx, q, row, locked.TaskPrefix, source.State)
	if err != nil {
		return Task{}, err
	}
	return result, tx.Commit(ctx)
}

// Delete hides an archived task for good. The row stays, because branches, pull requests and AI requests refer to it.
func (s *Service) Delete(ctx context.Context, actor, id uuid.UUID, version int64) error {
	current, source, err := s.getWithProof(ctx, actor, id)
	if err != nil {
		return err
	}
	if !source.CanWrite {
		return apperr.ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	locked, err := lockWorkspace(ctx, q, actor, current.WorkspaceID)
	if err != nil {
		return err
	}
	if !canDelete(locked.Role) {
		return apperr.ErrForbidden
	}
	if err := lockRepo(ctx, q, current.WorkspaceID, current.RepositoryID, source); err != nil {
		return err
	}
	if current.Version != version || current.ArchivedAt == nil {
		return stale
	}
	if !source.Active() {
		return errDeleteInactive
	}
	row, err := q.DeleteTask(ctx, sqlc.DeleteTaskParams{WorkspaceID: current.WorkspaceID, ID: id, Version: version})
	if errors.Is(err, pgx.ErrNoRows) {
		return stale
	}
	if err != nil {
		return err
	}
	if err := record(ctx, q, actor, row, "task.deleted"); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Page is incomplete when some repositories could not be checked on GitHub.
// Their tasks are left out. Each page checks again, so a list is complete only
// if none of its pages is incomplete.
type Page struct {
	repository.Page[Task]
	Incomplete bool `json:"incomplete"`
}

// ListFilter selects active tasks, or archived ones. The page cursor of an archived list also needs the archive time.
type ListFilter struct {
	sqlc.ListTasksParams
	Archived      bool
	AfterArchived pgtype.Timestamptz
}

// cursor names the last task of a page. PostgreSQL stores the archive time in microseconds, so nothing is lost.
func (filter ListFilter) cursor(row sqlc.Task) string {
	if filter.Archived {
		return fmt.Sprintf("%d_%s", row.ArchivedAt.Time.UnixMicro(), row.ID)
	}
	return row.ID.String()
}

func (filter ListFilter) rows(ctx context.Context, q *sqlc.Queries) ([]sqlc.Task, error) {
	if !filter.Archived {
		return q.ListTasks(ctx, filter.ListTasksParams)
	}
	return q.ListArchivedTasks(ctx, sqlc.ListArchivedTasksParams{
		WorkspaceID: filter.WorkspaceID, ReadableRepositoryIds: filter.ReadableRepositoryIds, AfterID: filter.AfterID, AfterArchived: filter.AfterArchived,
		RepositoryID: filter.RepositoryID, Status: filter.Status, Priority: filter.Priority, Search: filter.Search, SearchNumber: filter.SearchNumber, AssigneeID: filter.AssigneeID, PageLimit: filter.PageLimit,
	})
}

// listProofTimeout leaves time to return the verified tasks when GitHub is slow.
const listProofTimeout = 8 * time.Second

func (s *Service) List(ctx context.Context, actor uuid.UUID, filter ListFilter) (Page, error) {
	page := Page{Page: repository.Page[Task]{Items: []Task{}}}
	if err := s.checkWorkspace(ctx, actor, filter.WorkspaceID, false); err != nil {
		return page, err
	}
	// Check every repository, whatever the task filters match. Otherwise GitHub
	// errors and timing would reveal matches in repositories the actor cannot read.
	repos, err := s.q.ListWorkspaceRepositoryIDs(ctx, sqlc.ListWorkspaceRepositoryIDsParams{WorkspaceID: filter.WorkspaceID, RepositoryID: filter.RepositoryID})
	if err != nil {
		return page, err
	}
	proofCtx, cancel := context.WithTimeout(ctx, listProofTimeout)
	defer cancel()
	proofs, failed, err := s.access.Proofs(proofCtx, actor, filter.WorkspaceID, repos, true)
	if err != nil {
		return page, err
	}
	if failed != nil {
		if len(proofs) == 0 {
			return page, failed
		}
		s.logger.Warn("task list is incomplete", "error_class", middleware.ErrorClass(failed))
	}
	tx, q, space, err := s.snapshot(ctx, actor, filter.WorkspaceID)
	if err != nil {
		return page, err
	}
	defer tx.Rollback(ctx)
	// Apply access restrictions before pagination. A cursor may reference only
	// a task included in the returned page, never an inaccessible task.
	filter.ReadableRepositoryIds, err = checkProofs(ctx, q, filter.WorkspaceID, proofs)
	if err != nil {
		return page, err
	}
	filter.SearchNumber = searchedNumber(filter.Search.String, space.TaskPrefix)
	limit := filter.PageLimit
	filter.PageLimit++
	rows, err := filter.rows(ctx, q)
	if err != nil {
		return page, err
	}
	if len(rows) > int(limit) {
		rows = rows[:limit]
		cursor := filter.cursor(rows[len(rows)-1])
		page.NextCursor = &cursor
	}
	states := make(map[uuid.UUID]string, len(proofs))
	for id, proof := range proofs {
		states[id] = proof.State
	}
	page.Items, err = taskViews(ctx, q, filter.WorkspaceID, rows, space.TaskPrefix, states)
	if err != nil {
		return page, err
	}
	page.Incomplete = failed != nil
	return page, tx.Commit(ctx)
}
