package branch

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/repository"
)

// settledAge is how long a branch must stay unchanged in Refline before its absence on GitHub counts, because GitHub can
// be slow to show a new branch.
const settledAge = time.Minute

// observed loads a branch that exists in Refline and applies the results of earlier operations and of its pull requests.
// The merge is nil when the branch has none. An open pull request is an error.
func (s *MergeService) observed(ctx context.Context, actor, id uuid.UUID) (*subject, *sqlc.PullRequest, error) {
	b, err := s.load(ctx, actor, id)
	if err != nil {
		return nil, nil, err
	}
	if err := s.reconcile(ctx, b); err != nil {
		return nil, nil, err
	}
	if err := b.ready(); err != nil {
		return nil, nil, err
	}
	if _, _, err := s.refresh(ctx, b); err != nil {
		return nil, nil, err
	}
	merge, err := s.merged(ctx, s.q, b.row)
	if err == nil && merge == nil {
		merge, err = s.missedMerge(ctx, b)
	}
	return b, merge, err
}

// FindMerge reports whether a pull request merged the branch, and records one that Refline missed.
func (s *MergeService) FindMerge(ctx context.Context, actor, id uuid.UUID) (bool, error) {
	_, merge, err := s.observed(ctx, actor, id)
	return merge != nil, err
}

// RecordGone marks a branch as deleted after someone deleted it on GitHub. It reports false when the branch still exists
// or a running operation decides about it. Its last commit is not certain, so it cannot be restored here.
func (s *MergeService) RecordGone(ctx context.Context, actor, id uuid.UUID) (bool, error) {
	b, _, err := s.observed(ctx, actor, id)
	if err != nil {
		return false, err
	}
	if time.Since(b.row.UpdatedAt) < settledAge {
		return false, nil
	}
	if head, err := s.head(ctx, b); err != nil || head != "" {
		return false, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.q.WithTx(tx)
	row, err := q.LockBranch(ctx, sqlc.LockBranchParams{WorkspaceID: b.row.WorkspaceID, ID: b.row.ID})
	if err != nil {
		return false, err
	}
	if row.DeletedAt.Valid || !row.UpdatedAt.Equal(b.row.UpdatedAt) {
		return false, repository.ErrStateChanged
	}
	latest, err := q.LatestBranchAction(ctx, sqlc.LatestBranchActionParams{WorkspaceID: row.WorkspaceID, BranchID: row.ID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	if latest.Status == "pending" || latest.Status == "unknown" {
		return false, nil
	}
	if b.row, err = q.MarkBranchDeleted(ctx, sqlc.MarkBranchDeletedParams{WorkspaceID: row.WorkspaceID, ID: row.ID}); err != nil {
		return false, err
	}
	if err := b.recordActivity(ctx, q, uuid.Nil, "branch.deleted_on_github", "success", 0); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
