package settle

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
	"refline/backend/internal/repository"
	"refline/backend/internal/task"
)

const (
	maxBranches = 5
	// commitsReadTimeout is short, because the reads follow those of CI within the same request.
	commitsReadTimeout = 4 * time.Second
	// minRead is the least time in which it is worth claiming branches.
	minRead = time.Second
	// storeTime stays free at the end of the request to store the results.
	storeTime = time.Second
)

// CommitsProvider reads a branch and compares commits.
type CommitsProvider interface {
	BranchRef(ctx context.Context, token, owner, repo, branch string) (string, error)
	// HasCommits reports whether head, a branch or a commit, has commits that base does not have.
	HasCommits(ctx context.Context, token, owner, repo, base, head string) (bool, error)
}

// Branches records what happened to a branch on GitHub without Refline.
type Branches interface {
	FindMerge(ctx context.Context, actor, branch uuid.UUID) (bool, error)
	RecordGone(ctx context.Context, actor, branch uuid.UUID) (bool, error)
	// NewWork reports whether a branch has the first commits that were pushed after the merge with this number. It is
	// false when they are already known or when GitHub knows a newer merge, which it records. gone reports that it
	// recorded the deletion of a branch with known new commits.
	NewWork(ctx context.Context, actor, branch uuid.UUID, number int64) (found, gone bool, err error)
}

// WithCommits lets an open page look for commits, merges and deletions of branches. Without it, branches never show them.
func (s *Service) WithCommits(commits CommitsProvider, branches Branches) *Service {
	s.commits, s.branches = commits, branches
	return s
}

// comparison is what GitHub answered about a branch.
type comparison struct {
	head   string // Empty when GitHub has no such branch.
	ahead  bool   // The branch has commits that its base does not have.
	landed bool   // The base has the newest work that Refline saw on the branch.
	moved  bool   // Neither the branch, if it still exists, nor the base has that work.
	err    error
}

// compare reads the branch and compares its commit with the base. An empty branch, a reset or a branch that only followed
// its base has nothing ahead either, so only the arrival of work that was seen before proves a merge.
func (s *Service) compare(ctx context.Context, target repository.BranchTarget, row sqlc.ClaimDueBranchesRow) (result comparison) {
	head, err := s.commits.BranchRef(ctx, target.Token, target.Remote.Owner, target.Remote.Name, row.BranchName)
	if err != nil && !errors.Is(err, apperr.ProviderNotFound) {
		return comparison{err: err}
	}
	result.head = head
	hasCommits := func(sha string) (bool, error) {
		return s.commits.HasCommits(ctx, target.Token, target.Remote.Owner, target.Remote.Name, row.BaseBranch, sha)
	}
	if head != "" && head != row.BaseSha {
		if result.ahead, result.err = hasCommits(head); result.err != nil || result.ahead {
			return result
		}
	}
	if !row.WorkSha.Valid || row.MergedAt.Valid {
		return result
	}
	missing, gone := false, false
	if head != row.WorkSha.String {
		missing, err = hasCommits(row.WorkSha.String)
		if errors.Is(err, apperr.ProviderNotFound) {
			// The commit or the base branch is gone, which proves no merge.
			missing, gone, err = true, true, nil
		}
		result.err = err
	}
	result.landed = result.err == nil && !missing
	result.moved = result.err == nil && missing && !gone
	return result
}

// unread reports whether an error only means that GitHub or the current state gave no answer. The branch becomes due again.
func unread(ctx context.Context, err error) bool {
	var conflict *apperr.Conflict
	var provider apperr.Provider
	return ctx.Err() != nil || skipped(err) || errors.As(err, &conflict) || errors.As(err, &provider) || errors.Is(err, auth.ErrGitHubAuthorization)
}

// observe compares the branches that are due with their base, with the actor's own token. It finds the first commit, a
// merge without a pull request and a deletion on GitHub. Of a merged branch, it finds only new commits and their merge.
func (s *Service) observe(ctx context.Context, actor, workspace uuid.UUID) (bool, error) {
	if s.commits == nil {
		return false, nil
	}
	repositories, err := s.q.DueCommitRepositories(ctx, workspace)
	if err != nil {
		return false, err
	}
	var reading context.Context
	var failed error
	changed, left := false, maxBranches
	for _, id := range repositories {
		if left == 0 || (reading != nil && reading.Err() != nil) {
			break
		}
		// Access comes first, so that a member without it does not delay the check for others.
		target, err := s.access.BranchTarget(ctx, actor, workspace, id, true)
		if reading == nil {
			// The first access check can be slow and must not use up the time for the reads.
			deadline := time.Now().Add(commitsReadTimeout)
			if end, ok := ctx.Deadline(); ok && end.Add(-storeTime).Before(deadline) {
				deadline = end.Add(-storeTime)
			}
			var cancel context.CancelFunc
			reading, cancel = context.WithDeadline(ctx, deadline)
			defer cancel()
		}
		if skipped(err) {
			continue
		}
		if err != nil {
			return changed, err
		}
		if deadline, _ := reading.Deadline(); time.Until(deadline) < minRead {
			// A claim without time to read would only hide the branches from others.
			break
		}
		claimed, err := s.q.ClaimDueBranches(ctx, sqlc.ClaimDueBranchesParams{WorkspaceID: workspace, RepositoryID: id, ClaimLimit: int32(left)})
		if err != nil {
			return changed, err
		}
		left -= len(claimed)
		stored, failures := make([]bool, len(claimed)), make([]error, len(claimed))
		var group sync.WaitGroup
		for i, row := range claimed {
			group.Go(func() {
				if row.MergedNumber > 0 {
					stored[i], failures[i] = s.recheck(ctx, reading, actor, workspace, row)
					return
				}
				stored[i], failures[i] = s.apply(ctx, reading, actor, workspace, target, row, s.compare(reading, target, row))
			})
		}
		group.Wait()
		changed, failed = changed || slices.Contains(stored, true), errors.Join(failed, errors.Join(failures...))
	}
	return changed, failed
}

// apply stores the result for one branch. A failed read is no result.
func (s *Service) apply(ctx, reading context.Context, actor, workspace uuid.UUID, target repository.BranchTarget, row sqlc.ClaimDueBranchesRow, result comparison) (bool, error) {
	if result.err != nil {
		return false, s.unanswered(reading, row.ID, result.err)
	}
	if result.ahead {
		if !row.HasCommits || row.MergedAt.Valid {
			from := []string{"todo"}
			if row.MergedAt.Valid {
				from = []string{"merged", "done"}
			}
			return s.start(ctx, workspace, row.TaskID, row.ID, result.head, from)
		}
		if result.head == row.WorkSha.String {
			return false, nil
		}
		return false, s.q.SetBranchWork(ctx, sqlc.SetBranchWorkParams{WorkspaceID: workspace, ID: row.ID, WorkSha: result.head})
	}
	if result.moved {
		// The work can still reach the base through another branch, which is no merge of this one.
		err := s.q.ClearBranchWork(ctx, sqlc.ClearBranchWorkParams{WorkspaceID: workspace, ID: row.ID, WorkSha: row.WorkSha.String})
		if err != nil || result.head != "" {
			return false, err
		}
	}
	changed := false
	if result.landed {
		found, err := s.branches.FindMerge(reading, actor, row.ID)
		if err != nil {
			return false, s.unanswered(reading, row.ID, err)
		}
		recorded := found
		if found {
			changed, err = s.applyMerge(ctx, workspace, row.TaskID, true)
		} else {
			// The search for a pull request takes time, in which someone can push. Only a branch that did not move is merged.
			var head string
			head, err = s.commits.BranchRef(reading, target.Token, target.Remote.Owner, target.Remote.Name, row.BranchName)
			if err != nil && !errors.Is(err, apperr.ProviderNotFound) {
				return false, s.unanswered(reading, row.ID, err)
			}
			if head != result.head {
				return false, nil
			}
			changed, recorded, err = s.merge(ctx, workspace, row)
		}
		if err != nil || !recorded {
			// A deletion stored before the merge would hide the merge for good, so it waits for the next check.
			return changed, err
		}
	}
	if result.head != "" {
		return changed, nil
	}
	gone, err := s.branches.RecordGone(reading, actor, row.ID)
	if err != nil {
		return changed, s.unanswered(reading, row.ID, err)
	}
	moved, err := s.applyMerge(ctx, workspace, row.TaskID, gone)
	return changed || moved, err
}

// unanswered logs why a branch has no result and returns only errors that are not about GitHub or the current state.
func (s *Service) unanswered(ctx context.Context, branch uuid.UUID, err error) error {
	if !unread(ctx, err) {
		return err
	}
	class := middleware.ErrorClass(err)
	var conflict *apperr.Conflict
	if errors.As(err, &conflict) {
		class = conflict.Code
	}
	s.logger.Warn("branch not compared", "branch", branch, "error_class", class)
	return nil
}

// applyMerge moves the task when the last step stored the merge of a pull request.
func (s *Service) applyMerge(ctx context.Context, workspace, taskID uuid.UUID, changed bool) (bool, error) {
	moved, err := s.evaluate(ctx, workspace, taskID, nil)
	return changed || moved, err
}

// merge records a merge without a pull request and moves the task when all of its branches are merged. It also reports
// whether the merge was recorded, because a locked branch is skipped.
func (s *Service) merge(ctx context.Context, workspace uuid.UUID, row sqlc.ClaimDueBranchesRow) (changed, recorded bool, err error) {
	changed, err = s.evaluate(ctx, workspace, row.TaskID, func(q *sqlc.Queries) (step, error) {
		rows, err := q.MarkBranchMerged(ctx, sqlc.MarkBranchMergedParams{WorkspaceID: workspace, ID: row.ID, WorkSha: row.WorkSha.String})
		if err != nil || len(rows) == 0 {
			return step{}, err
		}
		recorded = true
		err = activity.Record(ctx, q, activity.Entry{Workspace: workspace, Action: "branch.merged", ResourceType: "branch", Resource: row.ID, Repository: rows[0].RepositoryID,
			Outcome: "success", Metadata: map[string]string{"branch_name": rows[0].BranchName, "base_branch": rows[0].BaseBranch}})
		return step{changed: true, merged: true}, err
	})
	return changed, recorded && err == nil, err
}

// recheck looks for commits that were pushed after the merge of a pull request and moves the task back once. Afterwards it
// looks for their merge or the deletion of the branch.
func (s *Service) recheck(ctx, reading context.Context, actor, workspace uuid.UUID, row sqlc.ClaimDueBranchesRow) (bool, error) {
	found, gone, err := s.branches.NewWork(reading, actor, row.ID, row.MergedNumber)
	if err != nil {
		return false, s.unanswered(reading, row.ID, err)
	}
	if !found {
		// The search can have stored a newer merge. Without one, the task stays where a person put it.
		moved, err := s.moves(ctx, pgtype.UUID{Bytes: workspace, Valid: true})
		return gone || moved, err
	}
	return s.evaluate(ctx, workspace, row.TaskID, func(q *sqlc.Queries) (step, error) {
		marked, err := q.MarkNewWork(ctx, sqlc.MarkNewWorkParams{WorkspaceID: workspace, BranchID: row.ID, Number: row.MergedNumber})
		return step{changed: marked > 0}, err
	})
}

// start records the first commit of a branch, or new commits after a merge without a pull request, and moves its task to
// In progress if it has one of the given statuses. Because this happens once, a person who moves the task back is not overruled.
func (s *Service) start(ctx context.Context, workspace, taskID, branch uuid.UUID, work string, from []string) (bool, error) {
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
	marked, err := q.MarkBranchCommits(ctx, sqlc.MarkBranchCommitsParams{WorkspaceID: workspace, ID: branch, WorkSha: work})
	if err != nil || marked == 0 {
		return false, err
	}
	if _, err := task.MoveBySystem(ctx, q, workspace, taskID, from, "in_progress"); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
