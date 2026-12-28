package settle

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/task"
)

const (
	maxBranches = 5
	// commitsReadTimeout is short, because the reads follow those of CI within the same request.
	commitsReadTimeout = 3 * time.Second
)

// CommitsProvider reports whether a branch has commits that its base branch does not have.
type CommitsProvider interface {
	HasCommits(ctx context.Context, token, owner, repo, base, head string) (bool, error)
}

// WithCommits lets an open page look for the first commit of a branch. Without it, branches never show commits.
func (s *Service) WithCommits(commits CommitsProvider) *Service {
	s.commits = commits
	return s
}

// firstCommits looks for the first commit of the branches that are due, with the actor's own token.
func (s *Service) firstCommits(ctx context.Context, actor, workspace uuid.UUID) (bool, error) {
	if s.commits == nil {
		return false, nil
	}
	repositories, err := s.q.DueCommitRepositories(ctx, workspace)
	if err != nil {
		return false, err
	}
	reading, cancel := context.WithTimeout(ctx, commitsReadTimeout)
	defer cancel()
	var failed error
	changed, left := false, maxBranches
	for _, id := range repositories {
		if left == 0 || reading.Err() != nil {
			break
		}
		// Access comes first, so that a member without it does not delay the check for others.
		target, err := s.access.BranchTarget(ctx, actor, workspace, id, true)
		if skipped(err) {
			continue
		}
		if err != nil {
			return changed, err
		}
		claimed, err := s.q.ClaimDueBranches(ctx, sqlc.ClaimDueBranchesParams{WorkspaceID: workspace, RepositoryID: id, ClaimLimit: int32(left)})
		if err != nil {
			return changed, err
		}
		left -= len(claimed)
		found := make([]bool, len(claimed))
		var group sync.WaitGroup
		for i, row := range claimed {
			group.Go(func() {
				// A failed read is no result. The branch becomes due again.
				has, err := s.commits.HasCommits(reading, target.Token, target.Remote.Owner, target.Remote.Name, row.BaseBranch, row.BranchName)
				found[i] = err == nil && has
			})
		}
		group.Wait()
		for i, row := range claimed {
			if !found[i] {
				continue
			}
			stored, err := s.start(ctx, workspace, row.TaskID, row.ID)
			changed, failed = changed || stored, errors.Join(failed, err)
		}
	}
	return changed, failed
}

// start records the first commit of a branch and moves its task out of To do. Because this happens once per branch,
// a person who moves the task back is not overruled.
func (s *Service) start(ctx context.Context, workspace, taskID, branch uuid.UUID) (bool, error) {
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
	marked, err := q.MarkBranchCommits(ctx, sqlc.MarkBranchCommitsParams{WorkspaceID: workspace, ID: branch})
	if err != nil || marked == 0 {
		return false, err
	}
	if _, err := task.MoveBySystem(ctx, q, workspace, taskID, []string{"todo"}, "in_progress"); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
