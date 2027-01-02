package branch

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/repository"
)

var (
	errUnmerged      = &apperr.Conflict{Code: "unmerged_commits", Message: "The branch has commits that are not in its base branch"}
	errBranchChanged = &apperr.Conflict{Code: "branch_changed", Message: "The branch changed. Review its commits again"}
	errNewCommits    = &apperr.Conflict{Code: "branch_has_new_commits", Message: "The branch has commits that were not merged"}
	errDefaultBranch = &apperr.Conflict{Code: "default_branch", Message: "The default branch of the repository cannot be deleted"}
	errInUse         = &apperr.Conflict{Code: "branch_in_use", Message: "An open pull request uses this branch"}
)

// remaining reports whether the branch still exists on GitHub. It fails with moved when the branch is not at the expected head.
func (s *MergeService) remaining(ctx context.Context, b *subject, expected string, moved *apperr.Conflict) (bool, error) {
	head, err := s.head(ctx, b)
	if err == nil && head != "" && head != expected {
		err = moved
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

// merged returns the merge of the branch, or nil when it was never merged. An open pull request prevents a deletion.
func (s *MergeService) merged(ctx context.Context, q *sqlc.Queries, row sqlc.Branch) (*sqlc.PullRequest, error) {
	stored, err := s.current(ctx, q, row)
	if err != nil || stored == nil {
		return nil, err
	}
	if stored.State == "open" {
		return nil, errInUse
	}
	if stored.State != "merged" {
		return nil, nil
	}
	return stored, nil
}

// missedMerge records a merge that GitHub knows and Refline does not, even when a later pull request was closed.
func (s *MergeService) missedMerge(ctx context.Context, b *subject) (*sqlc.PullRequest, error) {
	found, err := s.provider.MergedPullRequest(ctx, b.target.Token, b.owner(), b.repo(), b.row.BranchName, b.row.BaseBranch, b.row.CreatedAt.Add(-clockTolerance))
	if errors.Is(err, apperr.ProviderNotFound) {
		return s.merged(ctx, s.q, b.row)
	}
	if err != nil {
		return nil, denied(err)
	}
	if b.state(found) != "merged" {
		return nil, repository.ErrStateChanged
	}
	if _, _, err := s.record(ctx, b, nil, outcome{pull: &found}); err != nil {
		return nil, err
	}
	return s.merged(ctx, s.q, b.row)
}

// losesCommits reports whether the branch has commits that its base lacks. Commits that cannot be counted are treated as lost.
func (s *MergeService) losesCommits(ctx context.Context, b *subject, head string) (bool, error) {
	changes, err := s.provider.Compare(ctx, b.target.Token, b.owner(), b.repo(), b.row.BaseBranch, head)
	if errors.Is(err, apperr.ProviderNotFound) {
		return true, nil
	}
	return changes.TotalCommits > 0, err
}

// landed reports whether a branch that was merged without a pull request loses nothing with head. It only decides the name
// of the activity, so a comparison without an answer counts as a loss and does not stop the deletion.
func (s *MergeService) landed(ctx context.Context, b *subject, head string) bool {
	if !b.row.MergedAt.Valid {
		return false
	}
	lost, err := s.losesCommits(ctx, b, head)
	return err == nil && !lost
}

// Delete deletes a branch on GitHub, or records that it is already gone. head is the commit that the user saw.
// confirmName must be the name of the branch when commits would be lost.
func (s *MergeService) Delete(ctx context.Context, actor, id, key uuid.UUID, head, confirmName string) (ActionResult, bool, error) {
	if key == uuid.Nil || !validSHA(head) {
		return ActionResult{}, false, apperr.ErrInvalid
	}
	ctx = repository.WithLookupMemo(ctx)
	b, err := s.loadWritable(ctx, actor, id)
	if err != nil {
		return ActionResult{}, false, err
	}
	values := []string{head}
	if confirmName != "" {
		values = append(values, confirmName)
	}
	hash := fingerprintAction(actor, id, "delete", values...)
	if result, found, err := s.replay(ctx, actor, b, key, hash); found || err != nil {
		return result, false, err
	}
	if err := b.permitted(ctx, s.q, actor, "delete"); err != nil {
		return ActionResult{}, false, err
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
	if stored == nil || stored.State == "closed" {
		// A merge whose event was lost must not be treated as unmerged work.
		if _, err := s.discover(ctx, b, stored); err != nil {
			return ActionResult{}, false, err
		}
	}
	pull, err := s.merged(ctx, s.q, b.row)
	if err != nil {
		return ActionResult{}, false, err
	}
	searched := pull == nil
	if searched {
		if pull, err = s.missedMerge(ctx, b); err != nil {
			return ActionResult{}, false, err
		}
	}
	current, err := s.head(ctx, b)
	if err != nil {
		return ActionResult{}, false, err
	}
	present := current != ""
	if !searched && present && current != pull.HeadSha {
		// A later pull request can use or have merged the newer commits, and its events can be lost as well.
		if _, err := s.discover(ctx, b, pull); err != nil {
			return ActionResult{}, false, err
		}
		if pull, err = s.missedMerge(ctx, b); err != nil {
			return ActionResult{}, false, err
		}
	}
	expected, moved := head, errBranchChanged
	if pull != nil {
		moved = errNewCommits
	}
	if pull != nil && pull.HeadSha != head && (!present || current == pull.HeadSha) {
		// Everything on the branch is merged. Only the head that the user saw is old.
		return ActionResult{}, false, errBranchChanged
	}
	if (present && current != head) || (pull != nil && pull.HeadSha != head) {
		return ActionResult{}, false, moved
	}
	if pull == nil && !present {
		expected = "" // Nothing was compared, so a branch that comes back must stay.
	}
	if pull == nil && present && confirmName != b.row.BranchName {
		lost, err := s.losesCommits(ctx, b, head)
		if err != nil {
			return ActionResult{}, false, err
		}
		if lost {
			return ActionResult{}, false, errUnmerged
		}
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
	action, fresh, err := s.reserve(ctx, actor, b, attempt{kind: "delete", sha: head, pull: pull, key: key, hash: hash})
	if err != nil {
		return ActionResult{}, false, err
	}
	if !fresh {
		result, _, err := s.replay(ctx, actor, b, key, hash)
		return result, false, err
	}
	landed := s.landed(ctx, b, head)
	o := s.deleteRef(ctx, b, expected, moved)
	o.deletedSHA, o.landed = expected, landed
	return s.conclude(ctx, actor, b, action, o)
}

// deleteRef reads the head again right before the deletion, because GitHub cannot delete a branch only if its head matches.
func (s *MergeService) deleteRef(ctx context.Context, b *subject, expected string, moved *apperr.Conflict) outcome {
	present, err := s.remaining(ctx, b, expected, moved)
	switch {
	case errors.Is(err, moved):
		return outcome{status: "failed", code: moved.Code}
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
		if present, err := s.remaining(ctx, b, expected, moved); err == nil && !present {
			return outcome{status: "succeeded"}
		}
	}
	if errors.Is(err, apperr.ProviderRejected) {
		// GitHub gives no stable reason, so an unreadable rule keeps the general answer.
		if protected, err := s.provider.BranchProtected(ctx, b.target.Token, b.owner(), b.repo(), b.row.BranchName); err == nil && protected {
			result.code = "branch_protected"
		}
	}
	return result
}
