package branch

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"refline/backend/internal/apperr"
	"refline/backend/internal/database/sqlc"
)

// Push is a verified push of new commits to a branch.
type Push struct {
	Branch, Head string
	At           time.Time
}

// ApplyPush records that a merged branch got new commits, for every workspace that tracks it. It uses the caller's
// transaction and leaves the task to the settle step. A branch that is not merged is left to the comparison with its base.
func ApplyPush(ctx context.Context, q *sqlc.Queries, installation, repositoryID int64, push Push) error {
	rows, err := q.LockBranchesForPush(ctx, sqlc.LockBranchesForPushParams{GithubInstallationID: installation, GithubRepoID: repositoryID, BranchName: push.Branch})
	if err != nil {
		return err
	}
	for _, row := range rows {
		merge, err := q.NewestMerge(ctx, sqlc.NewestMergeParams{WorkspaceID: row.WorkspaceID, BranchID: row.ID})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if row.MergedAt.Valid && push.At.After(row.MergedAt.Time) {
				if _, err := q.ReopenMergedBranch(ctx, sqlc.ReopenMergedBranchParams{WorkspaceID: row.WorkspaceID, ID: row.ID, WorkSha: push.Head}); err != nil {
					return err
				}
			}
		case err != nil:
			return err
		// A delivery can be late, so a push from before the merge says nothing about the commits after it.
		case merge.HeadSha != push.Head && push.At.After(merge.MergedAt.Time):
			if _, err := q.MarkNewWork(ctx, sqlc.MarkNewWorkParams{WorkspaceID: row.WorkspaceID, BranchID: row.ID, Number: merge.Number}); err != nil {
				return err
			}
		}
	}
	return nil
}

// NewWork reports whether a branch has the first commits that were pushed after the merge with this number. It is false
// when they are already known or when GitHub knows a newer merge, which it records. Without an answer about pull requests it is an error, because the commits of a
// missed squash would look new. gone reports that a branch with known new commits no longer exists, which it records too,
// because such a branch would hold back its task for good.
func (s *MergeService) NewWork(ctx context.Context, actor, id uuid.UUID, number int64) (found, gone bool, err error) {
	b, err := s.load(ctx, actor, id)
	if err != nil {
		return false, false, err
	}
	if b.ready() != nil {
		return false, false, nil
	}
	key := sqlc.NewestMergeParams{WorkspaceID: b.row.WorkspaceID, BranchID: b.row.ID}
	merge, err := s.q.NewestMerge(ctx, key)
	if err != nil {
		return false, false, notFound(err)
	}
	latest, err := s.latest(ctx, b)
	if _, err := s.adopt(ctx, b, &merge, latest, err); err != nil {
		return false, false, err
	}
	if latest.Number > merge.Number && b.state(latest) == "closed" {
		// A later pull request without a merge can hide the merge.
		if _, err := s.missedMerge(ctx, b); err != nil && !errors.Is(err, errInUse) {
			return false, false, err
		}
	}
	if merge, err = s.q.NewestMerge(ctx, key); err != nil || merge.Number != number {
		return false, false, err
	}
	if merge.NewWorkAt.Valid {
		gone, err = s.RecordGone(ctx, actor, id)
		return false, gone, err
	}
	changes, err := s.pushedSince(ctx, b, merge.HeadSha)
	if errors.Is(err, apperr.ProviderNotFound) {
		// The branch or its base is gone.
		return false, false, nil
	}
	return changes != nil, false, err
}
