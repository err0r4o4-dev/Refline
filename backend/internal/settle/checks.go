package settle

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"refline/backend/internal/database/sqlc"
)

// startLimit is how long a merge commit without checks counts as waiting for CI to start.
const startLimit = 2 * time.Minute

// readTimeout leaves time to store the result within the deadline of a webhook.
const readTimeout = 3 * time.Second

// merge is a stored merge together with the time at which the read of its CI started.
type merge struct {
	id, workspace, task uuid.UUID
	mergedAt, readAt    time.Time
}

// storedState maps a CI result to the state that is stored for a merge.
func storedState(state string, age time.Duration) string {
	if state == "running" || (state == "none" && age < startLimit) {
		return "waiting"
	}
	return state
}

// store saves the CI state of a merge, unless a newer read did so, and moves its task when nothing is left to wait for.
func (s *Service) store(ctx context.Context, item merge, state string) (bool, error) {
	params := sqlc.StoreMergeChecksParams{ID: item.id, ReadAt: item.readAt, MergeChecks: storedState(state, item.readAt.Sub(item.mergedAt))}
	return s.evaluate(ctx, item.workspace, item.task, func(q *sqlc.Queries) (step, error) {
		// Like every writer of a pull request, this locks the branch first.
		if err := q.LockTaskBranches(ctx, sqlc.LockTaskBranchesParams{WorkspaceID: item.workspace, TaskID: item.task}); err != nil {
			return step{}, err
		}
		changed, err := q.StoreMergeChecks(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			return step{}, nil
		}
		return step{changed: changed}, err
	})
}

func (s *Service) tracked(ctx context.Context, installation, repositoryID int64, sha string) ([]sqlc.TrackedMergesRow, error) {
	return s.q.TrackedMerges(ctx, sqlc.TrackedMergesParams{GithubInstallationID: installation, GithubRepoID: repositoryID, MergeSha: sha})
}

// Tracked reports whether a CI event of the commit can move a task.
func (s *Service) Tracked(ctx context.Context, installation, repositoryID int64, sha string) (bool, error) {
	rows, err := s.tracked(ctx, installation, repositoryID, sha)
	return len(rows) > 0, err
}

// Commit reads all CI of a merge commit after an event about it. The event itself is no proof, because it describes
// only one of several checks. An unreadable result is left to the next event or an open board.
func (s *Service) Commit(ctx context.Context, installation, repositoryID int64, sha string) error {
	if s.tokens == nil {
		return nil
	}
	rows, err := s.tracked(ctx, installation, repositoryID, sha)
	if err != nil || len(rows) == 0 {
		return err
	}
	reading, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	token, err := s.tokens.ChecksToken(reading, installation, repositoryID)
	if err != nil {
		return err
	}
	result := s.checks.Checks(reading, token, rows[0].OwnerName, rows[0].RepoName, sha)
	if result.State == "unavailable" {
		return nil
	}
	var failed error
	for _, row := range rows {
		item := merge{id: row.ID, workspace: row.WorkspaceID, task: row.TaskID, mergedAt: row.MergedAt.Time, readAt: row.ReadAt}
		if _, err := s.store(ctx, item, result.State); err != nil {
			failed = errors.Join(failed, err)
		}
	}
	return failed
}
