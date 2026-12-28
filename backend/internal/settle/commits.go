package settle

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/repository"
	"refline/backend/internal/task"
)

const (
	maxBranches = 5
	// commitsReadTimeout is short, because the reads follow those of CI within the same request.
	commitsReadTimeout = 4 * time.Second
)

// CommitsProvider compares a branch with its base branch.
type CommitsProvider interface {
	BranchProgress(ctx context.Context, token, owner, repo, base, head string) (repository.BranchProgress, error)
	// MergedInto reports whether the base has a merge commit of the commit head since then.
	MergedInto(ctx context.Context, token, owner, repo, base, head string, since time.Time) (bool, error)
}

// Branches records what happened to a branch on GitHub without Refline.
type Branches interface {
	FindMerge(ctx context.Context, actor, branch uuid.UUID) (bool, error)
	RecordGone(ctx context.Context, actor, branch uuid.UUID) (bool, error)
}

// WithCommits lets an open page look for commits, merges and deletions of branches. Without it, branches never show them.
func (s *Service) WithCommits(commits CommitsProvider, branches Branches) *Service {
	s.commits, s.branches = commits, branches
	return s
}

// comparison is what GitHub answered about a branch. landed means that the base has all commits of the branch.
type comparison struct {
	ahead, landed bool
	err           error
}

// compare asks GitHub once, and a second time only for a branch that moved without commits that Refline has seen. Such a
// branch can also have followed its base, so only a merge commit proves a merge. A branch at its first commit has no work.
func (s *Service) compare(ctx context.Context, target repository.BranchTarget, row sqlc.ClaimDueBranchesRow) comparison {
	progress, err := s.commits.BranchProgress(ctx, target.Token, target.Remote.Owner, target.Remote.Name, row.BaseBranch, row.BranchName)
	if err != nil || progress.Ahead || row.MergedAt.Valid || progress.Head == "" || progress.Head == row.BaseSha {
		return comparison{ahead: progress.Ahead, err: err}
	}
	if row.HasCommits {
		return comparison{landed: true}
	}
	landed, err := s.commits.MergedInto(ctx, target.Token, target.Remote.Owner, target.Remote.Name, row.BaseBranch, progress.Head, row.CreatedAt)
	return comparison{landed: landed, err: err}
}

// unread reports whether an error only means that GitHub or the current state gave no answer. The branch becomes due again.
func unread(ctx context.Context, err error) bool {
	var conflict *apperr.Conflict
	var provider apperr.Provider
	return ctx.Err() != nil || skipped(err) || errors.As(err, &conflict) || errors.As(err, &provider) || errors.Is(err, auth.ErrGitHubAuthorization)
}

// observe compares the branches that are due with their base, with the actor's own token. It finds the first commit, a
// merge without a pull request and a deletion on GitHub.
func (s *Service) observe(ctx context.Context, actor, workspace uuid.UUID) (bool, error) {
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
		results := make([]comparison, len(claimed))
		var group sync.WaitGroup
		for i, row := range claimed {
			group.Go(func() { results[i] = s.compare(reading, target, row) })
		}
		group.Wait()
		for i, row := range claimed {
			stored, err := s.apply(ctx, reading, actor, workspace, row, results[i])
			changed, failed = changed || stored, errors.Join(failed, err)
		}
	}
	return changed, failed
}

// apply stores the result for one branch. A failed read is no result.
func (s *Service) apply(ctx, reading context.Context, actor, workspace uuid.UUID, row sqlc.ClaimDueBranchesRow, result comparison) (bool, error) {
	switch {
	case errors.Is(result.err, apperr.ProviderNotFound):
		// The base branch can be missing as well, so this is not yet a deletion.
		gone, err := s.branches.RecordGone(reading, actor, row.ID)
		if err != nil && !unread(reading, err) {
			return false, err
		}
		return s.applyMerge(ctx, workspace, row.TaskID, gone)
	case result.err != nil:
		return false, nil
	case result.ahead && (!row.HasCommits || row.MergedAt.Valid):
		return s.start(ctx, workspace, row.TaskID, row.ID)
	case !result.landed:
		return false, nil
	}
	found, err := s.branches.FindMerge(reading, actor, row.ID)
	if err != nil {
		if unread(reading, err) {
			err = nil
		}
		return false, err
	}
	if found {
		return s.applyMerge(ctx, workspace, row.TaskID, true)
	}
	return s.merge(ctx, workspace, row.TaskID, row.ID)
}

// applyMerge moves the task when the last step stored the merge of a pull request.
func (s *Service) applyMerge(ctx context.Context, workspace, taskID uuid.UUID, changed bool) (bool, error) {
	moved, err := s.evaluate(ctx, workspace, taskID, nil)
	return changed || moved, err
}

// merge records a merge without a pull request and moves the task when all of its branches are merged.
func (s *Service) merge(ctx context.Context, workspace, taskID, branch uuid.UUID) (bool, error) {
	return s.evaluate(ctx, workspace, taskID, func(q *sqlc.Queries) (step, error) {
		rows, err := q.MarkBranchMerged(ctx, sqlc.MarkBranchMergedParams{WorkspaceID: workspace, ID: branch})
		if err != nil || len(rows) == 0 {
			return step{}, err
		}
		err = activity.Record(ctx, q, activity.Entry{Workspace: workspace, Action: "branch.merged", ResourceType: "branch", Resource: branch, Repository: rows[0].RepositoryID,
			Outcome: "success", Metadata: map[string]string{"branch_name": rows[0].BranchName, "base_branch": rows[0].BaseBranch}})
		return step{changed: true, merged: true}, err
	})
}

// start records the first commit of a branch, or new commits after a merge without a pull request, and moves its task out
// of To do. Because this happens once, a person who moves the task back is not overruled.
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
