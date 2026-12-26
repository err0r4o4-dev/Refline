package branch

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/repository"
)

var (
	errNotDeleted    = &apperr.Conflict{Code: "branch_not_deleted", Message: "The branch is not deleted"}
	errNoCommit      = &apperr.Conflict{Code: "restore_unavailable", Message: "The last commit of the branch is not known"}
	errBranchExists  = &apperr.Conflict{Code: "branch_exists", Message: "GitHub already has a branch with this name at another commit"}
	commitGone       = outcome{status: "failed", code: "commit_unavailable"}
	existsOnProvider = outcome{status: "failed", code: errBranchExists.Code}
)

// restorable checks that the branch is deleted and that head is the commit it had.
func (b *subject) restorable(head string) error {
	switch {
	case b.row.Status != "created":
		return errNotReady
	case !b.row.DeletedAt.Valid:
		return errNotDeleted
	case !b.row.DeletedSha.Valid:
		return errNoCommit
	case b.row.DeletedSha.String != head:
		return errBranchChanged
	}
	return nil
}

// Restore creates a deleted branch on GitHub again at the commit it had, or records that it is already back.
// head is the commit that the user saw. A branch that exists at another commit is never changed.
func (s *MergeService) Restore(ctx context.Context, actor, id, key uuid.UUID, head string) (ActionResult, bool, error) {
	if key == uuid.Nil || !validSHA(head) {
		return ActionResult{}, false, apperr.ErrInvalid
	}
	ctx = repository.WithLookupMemo(ctx)
	b, err := s.loadWritable(ctx, actor, id)
	if err != nil {
		return ActionResult{}, false, err
	}
	hash := fingerprintAction(actor, id, "restore", head)
	if result, found, err := s.replay(ctx, actor, b, key, hash); found || err != nil {
		return result, false, err
	}
	if err := s.reconcile(ctx, b); err != nil {
		return ActionResult{}, false, err
	}
	if err := b.usable(); err != nil {
		return ActionResult{}, false, err
	}
	// Reconciling can record an earlier restore.
	if err := b.restorable(head); err != nil {
		return ActionResult{}, false, err
	}
	current, err := s.head(ctx, b)
	if err != nil {
		return ActionResult{}, false, err
	}
	if current != "" && current != head {
		return ActionResult{}, false, errBranchExists
	}
	if err := s.recheck(ctx, actor, b); err != nil {
		return ActionResult{}, false, err
	}
	action, fresh, err := s.reserve(ctx, actor, b, attempt{kind: "restore", sha: head, key: key, hash: hash})
	if err != nil {
		return ActionResult{}, false, err
	}
	if !fresh {
		result, _, err := s.replay(ctx, actor, b, key, hash)
		return result, false, err
	}
	return s.conclude(ctx, actor, b, action, s.restoreRef(ctx, b, head, current != ""))
}

// restoreRef creates the branch, unless it is present. A present branch is read again, because it can change until the attempt is reserved.
func (s *MergeService) restoreRef(ctx context.Context, b *subject, sha string, present bool) outcome {
	if present {
		head, err := s.head(ctx, b)
		switch {
		case err != nil:
			return outcome{status: "failed", code: "not_applied"}
		case head == sha:
			return outcome{status: "succeeded"}
		case head != "":
			return existsOnProvider
		}
	}
	return s.createRef(ctx, b, sha)
}

// createRef creates the branch once. GitHub gives the same answer for a branch that exists, a commit that is gone and a name
// that a rule forbids, so the reason is read afterwards.
func (s *MergeService) createRef(ctx context.Context, b *subject, sha string) outcome {
	_, err := s.provider.CreateBranchRef(ctx, b.target.Token, b.owner(), b.repo(), b.row.BranchName, sha)
	if err == nil {
		return outcome{status: "succeeded"}
	}
	result := refusal(err)
	if !errors.Is(err, apperr.ProviderRejected) {
		return result
	}
	head, err := s.head(ctx, b)
	switch {
	case err != nil:
		return result
	case head == sha:
		return outcome{status: "succeeded"}
	case head != "":
		return existsOnProvider
	}
	if exists, err := s.provider.CommitExists(ctx, b.target.Token, b.owner(), b.repo(), sha); err == nil && !exists {
		return commitGone
	}
	return result
}
