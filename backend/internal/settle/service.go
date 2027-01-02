// Package settle moves tasks to In progress after the first commit of a branch, to Merged after a merge and to Done
// after CI of the merge commit has passed. New commits after the merge move them back to In progress.
package settle

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/repository"
	"refline/backend/internal/task"
)

// ChecksProvider reads the CI of a commit.
type ChecksProvider interface {
	Checks(ctx context.Context, token, owner, repo, sha string) repository.Checks
}

// TokenSource returns a token of the App that can only read the CI of one repository.
type TokenSource interface {
	ChecksToken(ctx context.Context, installation, repositoryID int64) (string, error)
}

// Access confirms the actor's own access to a repository.
type Access interface {
	BranchTarget(ctx context.Context, actor, workspace, repository uuid.UUID, write bool) (repository.BranchTarget, error)
}

type Service struct {
	pool     *pgxpool.Pool
	q        *sqlc.Queries
	access   Access
	checks   ChecksProvider
	tokens   TokenSource
	commits  CommitsProvider
	branches Branches
	logger   *slog.Logger
}

func NewService(pool *pgxpool.Pool, access Access, checks ChecksProvider, logger *slog.Logger) *Service {
	return &Service{pool: pool, q: sqlc.New(pool), access: access, checks: checks, logger: logger}
}

// WithAppTokens lets signed webhooks read CI. Without it, only a member's open board does.
func (s *Service) WithAppTokens(tokens TokenSource) *Service {
	s.tokens = tokens
	return s
}

// Moves applies merges, and new commits after them, that are stored but not yet applied to their task. One failure does not stop the others.
func (s *Service) Moves(ctx context.Context) error {
	_, err := s.moves(ctx, pgtype.UUID{})
	return err
}

// moves reports whether a task moved. A valid workspace limits it to that workspace.
func (s *Service) moves(ctx context.Context, workspace pgtype.UUID) (bool, error) {
	pending, err := s.q.PendingMergeMoves(ctx, workspace)
	if err != nil {
		return false, err
	}
	var failed error
	changed := false
	for _, item := range pending {
		moved, err := s.evaluate(ctx, item.WorkspaceID, item.TaskID, nil)
		changed, failed = changed || moved, errors.Join(failed, err)
	}
	return changed, failed
}

// step is what the first step of evaluate changed. merged marks a new merge, so that the task can move.
type step struct{ changed, merged bool }

// evaluate moves the task as far as its stored merges allow and reports whether anything changed. Callers may repeat it.
// The optional first step runs in the same transaction, so a stored result is never left without its move.
// Writers of a pull request hold the lock of its branch and never wait for the workspace, so this must not run in their transaction.
func (s *Service) evaluate(ctx context.Context, workspace, id uuid.UUID, first func(*sqlc.Queries) (step, error)) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.q.WithTx(tx)
	if _, err := q.LockWorkspace(ctx, workspace); errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	var done step
	if first != nil {
		if done, err = first(q); err != nil {
			return false, err
		}
	}
	// The first step skips a locked branch, and this waits for it. From here on, nobody can store a merge until the move is done.
	key := sqlc.LockTaskBranchesParams{WorkspaceID: workspace, TaskID: id}
	if err := q.LockTaskBranches(ctx, key); err != nil {
		return false, err
	}
	unseen, err := q.HasUnseenWork(ctx, sqlc.HasUnseenWorkParams(key))
	if err != nil {
		return false, err
	}
	marked, err := q.ClearMergeMoves(ctx, sqlc.ClearMergeMovesParams{WorkspaceID: workspace, TaskID: id})
	if err != nil {
		return false, err
	}
	reopened, err := q.ClearReopen(ctx, sqlc.ClearReopenParams{WorkspaceID: workspace, TaskID: id})
	if err != nil {
		return false, err
	}
	merges, err := q.ListTaskMerges(ctx, sqlc.ListTaskMergesParams{WorkspaceID: workspace, TaskID: id})
	if err != nil {
		return false, err
	}
	merged, passed := len(merges) > 0, false
	finished := true
	for _, merge := range merges {
		merged = merged && merge.Merged
		passed = passed || merge.MergeChecks.String == "passed"
		// Merges from before this feature have no state and do not hold back the task.
		finished = finished && (!merge.MergeChecks.Valid || merge.MergeChecks.String == "passed")
	}
	moved := false
	// A merge that followed the new commits at once still takes the task through Merged, so that it waits for its own CI.
	var from []string
	if reopened > 0 && (!merged || marked > 0) {
		from = []string{"merged", "done"}
	} else if unseen {
		from = []string{"done"}
	}
	if len(from) > 0 {
		if moved, err = task.MoveBySystem(ctx, q, workspace, id, from, "in_progress"); err != nil {
			return false, err
		}
	}
	if (marked > 0 || done.merged) && merged {
		landed, err := task.MoveBySystem(ctx, q, workspace, id, []string{"todo", "in_progress"}, "merged")
		if err != nil {
			return false, err
		}
		moved = moved || landed
	}
	if merged && finished && passed {
		completed, err := task.MoveBySystem(ctx, q, workspace, id, []string{"merged"}, "done")
		if err != nil {
			return false, err
		}
		moved = moved || completed
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return done.changed || moved, nil
}
