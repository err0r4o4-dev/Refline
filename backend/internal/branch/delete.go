package branch

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/repository"
)

var (
	errNotMerged     = &apperr.Conflict{Code: "pull_request_not_merged", Message: "Only a merged branch can be deleted"}
	errNewCommits    = &apperr.Conflict{Code: "branch_has_new_commits", Message: "The branch has commits that were not merged"}
	errDefaultBranch = &apperr.Conflict{Code: "default_branch", Message: "The default branch of the repository cannot be deleted"}
	errInUse         = &apperr.Conflict{Code: "branch_in_use", Message: "Another open pull request uses this branch"}
)

// remaining reports whether the branch still exists on GitHub. It fails when the branch no longer is at the merged head.
func (s *MergeService) remaining(ctx context.Context, b *subject, merged string) (bool, error) {
	head, err := s.head(ctx, b)
	if err == nil && head != "" && head != merged {
		err = errNewCommits
	}
	return err != nil || head != "", err
}

// head returns the commit of the branch on GitHub, or an empty string when the branch is gone. GitHub also answers
// "not found" to someone who lost access, so an absent branch counts only while the repository can still be read.
func (s *MergeService) head(ctx context.Context, b *subject) (string, error) {
	head, err := s.provider.BranchRef(ctx, b.target.Token, b.owner(), b.repo(), b.row.BranchName)
	if !errors.Is(err, apperr.ProviderNotFound) {
		return head, err
	}
	repository.ForgetLookups(ctx)
	current, err := s.access.BranchTarget(ctx, b.actor, b.row.WorkspaceID, b.row.RepositoryID, false)
	if err == nil && (current.Remote.ID != b.target.Remote.ID || current.Remote.Owner != b.owner() || current.Remote.Name != b.repo()) {
		err = repository.ErrStateChanged
	}
	return "", err
}

// Delete deletes a merged branch on GitHub, or records that it is already gone. head is the merged head that the user saw.
func (s *MergeService) Delete(ctx context.Context, actor, id, key uuid.UUID, head string) (ActionResult, bool, error) {
	if key == uuid.Nil || !validSHA(head) {
		return ActionResult{}, false, apperr.ErrInvalid
	}
	ctx = repository.WithLookupMemo(ctx)
	b, err := s.loadWritable(ctx, actor, id)
	if err != nil {
		return ActionResult{}, false, err
	}
	hash := fingerprintAction(actor, id, "delete", head)
	if result, found, err := s.replay(ctx, actor, b, key, hash); found || err != nil {
		return result, false, err
	}
	if err := s.reconcile(ctx, b); err != nil {
		return ActionResult{}, false, err
	}
	// Reconciling can record an earlier deletion.
	if err := b.ready(); err != nil {
		return ActionResult{}, false, err
	}
	_, stored, err := s.refresh(ctx, b)
	if err != nil {
		return ActionResult{}, false, err
	}
	if stored == nil || stored.State != "merged" {
		return ActionResult{}, false, errNotMerged
	}
	if stored.HeadSha != head {
		return ActionResult{}, false, errNewCommits
	}
	if _, err := s.remaining(ctx, b, head); err != nil {
		return ActionResult{}, false, err
	}
	used, err := s.provider.BranchInUse(ctx, b.target.Token, b.owner(), b.repo(), b.row.BranchName)
	if err != nil {
		return ActionResult{}, false, denied(err)
	}
	if used {
		return ActionResult{}, false, errInUse
	}
	if err := s.recheck(ctx, actor, b); err != nil {
		return ActionResult{}, false, err
	}
	switch b.target.Remote.DefaultBranch {
	case "":
		return ActionResult{}, false, apperr.ProviderUnavailable
	case b.row.BranchName:
		return ActionResult{}, false, errDefaultBranch
	}
	action, fresh, err := s.reserve(ctx, actor, b, attempt{kind: "delete", sha: head, pull: stored, key: key, hash: hash})
	if err != nil {
		return ActionResult{}, false, err
	}
	if !fresh {
		result, _, err := s.replay(ctx, actor, b, key, hash)
		return result, false, err
	}
	return s.conclude(ctx, actor, b, action, s.deleteRef(ctx, b, head))
}

// deleteRef reads the head again right before the deletion, because GitHub cannot delete a branch only if its head matches.
func (s *MergeService) deleteRef(ctx context.Context, b *subject, head string) outcome {
	present, err := s.remaining(ctx, b, head)
	switch {
	case errors.Is(err, errNewCommits):
		return outcome{status: "failed", code: errNewCommits.Code}
	case err != nil:
		return outcome{status: "failed", code: "not_applied"}
	case !present:
		return outcome{status: "succeeded"}
	}
	err = s.provider.DeleteBranchRef(ctx, b.target.Token, b.owner(), b.repo(), b.row.BranchName)
	if err == nil {
		return outcome{status: "succeeded"}
	}
	result := refusal(err)
	if result.status == "failed" {
		// GitHub also rejects the deletion of a branch that is already gone.
		if present, err := s.remaining(ctx, b, head); err == nil && !present {
			return outcome{status: "succeeded"}
		}
	}
	return result
}
