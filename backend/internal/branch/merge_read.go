package branch

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"refline/backend/internal/apperr"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/notify"
	"refline/backend/internal/repository"
)

// PullRequestView is the last state that Refline recorded for a branch's pull request.
type PullRequestView struct {
	Number   int64      `json:"number"`
	State    string     `json:"state"`
	HeadSHA  string     `json:"head_sha"`
	HTMLURL  string     `json:"html_url"`
	MergedAt *time.Time `json:"merged_at"`
	MergedBy *uuid.UUID `json:"merged_by"`
}

type MergeView struct {
	Branch Operation `json:"branch"`
	// Action is the latest attempt on the branch.
	Action  *Action `json:"action"`
	HeadSHA string  `json:"head_sha"`
	// Mergeability is none, checking, clean, conflict, retargeted or base_missing.
	Mergeability string              `json:"mergeability"`
	Methods      []string            `json:"methods"`
	Changes      *repository.Changes `json:"changes"`
	// Checks is the CI result of HeadSHA, or of the merge commit after a merge.
	// It is nil without an open or merged pull request, or without changes.
	Checks *repository.Checks `json:"checks"`
}

// checksTimeout leaves time for the rest of the view when CI results, or pull requests after a merge, are slow.
const checksTimeout = 4 * time.Second

func pullRequests(ctx context.Context, q *sqlc.Queries, workspace uuid.UUID, branches ...uuid.UUID) (map[uuid.UUID]sqlc.PullRequest, error) {
	rows, err := q.CurrentPullRequests(ctx, sqlc.CurrentPullRequestsParams{WorkspaceID: workspace, BranchIds: branches})
	if err != nil {
		return nil, err
	}
	result := make(map[uuid.UUID]sqlc.PullRequest, len(rows))
	for _, row := range rows {
		result[row.BranchID] = row
	}
	return result, nil
}

func pullRequestView(row sqlc.PullRequest, owner, repo string) *PullRequestView {
	view := &PullRequestView{Number: row.Number, State: row.State, HeadSHA: row.HeadSha,
		HTMLURL: fmt.Sprintf("https://github.com/%s/%s/pull/%d", url.PathEscape(owner), url.PathEscape(repo), row.Number)}
	if row.MergedAt.Valid {
		at := row.MergedAt.Time.UTC()
		view.MergedAt = &at
	}
	if row.MergedBy.Valid {
		by := uuid.UUID(row.MergedBy.Bytes)
		view.MergedBy = &by
	}
	return view
}

// reconcile settles an attempt without a confirmed result by reading GitHub. It never repeats the attempt.
// An absent result counts as not applied only after a minute, when the original request can no longer be running.
func (s *MergeService) reconcile(ctx context.Context, b *subject) error {
	found, err := s.q.UnresolvedBranchAction(ctx, sqlc.UnresolvedBranchActionParams{WorkspaceID: b.row.WorkspaceID, BranchID: b.row.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	action := found.BranchAction
	var o outcome
	switch action.Kind {
	case "open_pr":
		if o.pull, err = s.find(ctx, b); err != nil {
			return err
		}
		if o.pull != nil {
			o.status = "succeeded"
		}
	case "merge":
		stored, err := s.q.GetPullRequest(ctx, sqlc.GetPullRequestParams{WorkspaceID: b.row.WorkspaceID, ID: uuid.UUID(action.PullRequestID.Bytes)})
		if err != nil {
			return err
		}
		pull, err := s.provider.PullRequest(ctx, b.target.Token, b.owner(), b.repo(), stored.Number)
		if err != nil {
			return denied(err)
		}
		o.pull = &pull
		if b.state(pull) == "merged" {
			o.status = "succeeded"
		}
	case "delete":
		head, err := s.head(ctx, b)
		if err != nil {
			return err
		}
		if head == "" {
			o.status = "succeeded"
		}
	case "restore":
		head, err := s.head(ctx, b)
		if err != nil {
			return err
		}
		if head == "" {
			break
		}
		// Someone can have pushed after the restore. A branch without the commit may still have been restored before it moved,
		// so this is not the same as a refusal.
		restored := head == action.ExpectedSha.String
		if !restored {
			if restored, err = s.provider.ContainsCommit(ctx, b.target.Token, b.owner(), b.repo(), head, action.ExpectedSha.String); err != nil {
				return err
			}
		}
		o = outcome{status: "succeeded"}
		if !restored {
			o = outcome{status: "failed", code: "restore_unconfirmed"}
		}
	default:
		return nil
	}
	if o.status == "" {
		if !found.Expired {
			return nil
		}
		o.status, o.code = "failed", "not_applied"
	}
	_, _, err = s.record(ctx, b, &action, o)
	return err
}

// discover finds and records a pull request that was opened on GitHub when its webhook event did not arrive.
// A closed one says nothing new about a branch that was merged.
func (s *MergeService) discover(ctx context.Context, b *subject, stored *sqlc.PullRequest) (*repository.PullRequest, error) {
	found, err := s.latest(ctx, b)
	return s.adopt(ctx, b, stored, found, err)
}

func (s *MergeService) latest(ctx context.Context, b *subject) (repository.PullRequest, error) {
	return s.provider.LatestPullRequest(ctx, b.target.Token, b.owner(), b.repo(), b.row.BranchName, b.row.BaseBranch)
}

// adopt records the answer of latest when it says something new about the branch.
func (s *MergeService) adopt(ctx context.Context, b *subject, stored *sqlc.PullRequest, found repository.PullRequest, err error) (*repository.PullRequest, error) {
	if errors.Is(err, apperr.ProviderNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, denied(err)
	}
	// An older pull request belongs to an earlier branch with the same name.
	if !b.matches(found) || found.CreatedAt.Add(clockTolerance).Before(b.row.CreatedAt) || (stored != nil && !found.Open && (found.Number <= stored.Number || stored.State == "merged" && !found.Merged)) {
		return nil, nil
	}
	if _, _, err := s.record(ctx, b, nil, outcome{pull: &found}); err != nil {
		return nil, err
	}
	return &found, nil
}

// newer looks for a pull request after a recorded merge. The merge is true without an answer, so a list that is slow or
// unavailable must not hide it. The limit covers only GitHub, so an answer at the last moment is still recorded.
func (s *MergeService) newer(ctx context.Context, b *subject, merge *sqlc.PullRequest) (*repository.PullRequest, error) {
	limited, cancel := context.WithTimeout(ctx, checksTimeout)
	defer cancel()
	found, err := s.latest(limited, b)
	if errors.Is(err, apperr.ProviderUnavailable) {
		s.logger.Warn("newer pull request not read", "branch", b.row.ID)
		return nil, nil
	}
	return s.adopt(ctx, b, merge, found, err)
}

func (s *MergeService) checks(ctx context.Context, b *subject, sha string) *repository.Checks {
	ctx, cancel := context.WithTimeout(ctx, checksTimeout)
	defer cancel()
	checks := s.provider.Checks(ctx, b.target.Token, b.owner(), b.repo(), sha)
	return &checks
}

// View returns what a merge would do. Without changes it only refreshes the pull request, which suits polling.
func (s *MergeService) View(ctx context.Context, actor, id uuid.UUID, changes bool) (MergeView, error) {
	ctx = repository.WithLookupMemo(ctx)
	b, err := s.load(ctx, actor, id)
	if err != nil {
		return MergeView{}, err
	}
	if err := s.reconcile(ctx, b); err != nil {
		return MergeView{}, err
	}
	pull, stored, err := s.refresh(ctx, b)
	if err != nil {
		return MergeView{}, err
	}
	// A merge does not end the search, because the branch can have a newer pull request.
	if changes && b.row.Status == "created" && !b.row.DeletedAt.Valid && (stored == nil || stored.State != "open") {
		look := s.discover
		if stored != nil && stored.State == "merged" {
			look = s.newer
		}
		found, err := look(ctx, b, stored)
		// Changes stay visible without the pull request permission.
		if err != nil && !errors.Is(err, errPermission) {
			return MergeView{}, err
		}
		if found != nil {
			if stored, err = s.current(ctx, s.q, b.row); err != nil {
				return MergeView{}, err
			}
			if stored != nil && stored.Number == found.Number {
				pull = found
			}
		}
	}
	view := MergeView{Mergeability: "none", Methods: []string{}}
	token, owner, repo := b.target.Token, b.owner(), b.repo()
	switch {
	case pull != nil && pull.Open && b.state(*pull) != "open":
		view.HeadSHA, view.Mergeability = pull.HeadSHA, "retargeted"
	case pull != nil && b.state(*pull) == "open":
		view.HeadSHA, view.Mergeability = pull.HeadSHA, "checking"
		if pull.Mergeable != nil {
			view.Mergeability = "conflict"
			if *pull.Mergeable {
				view.Mergeability = "clean"
			}
		}
		if view.Mergeability == "conflict" && stored != nil {
			// GitHub sends no event for a conflict, so reading it here is the only chance to report it.
			if err := notify.Enqueue(ctx, s.q, "conflict", stored.ID); err != nil {
				s.logger.Warn("conflict notification not stored", "branch", b.row.ID)
			}
		}
		var methodsErr, changesErr error
		var group sync.WaitGroup
		group.Go(func() { view.Methods, methodsErr = s.provider.MergeMethods(ctx, token, owner, repo) })
		if changes {
			group.Go(func() {
				var listed repository.Changes
				listed, changesErr = s.provider.PullRequestChanges(ctx, token, owner, repo, pull.Number)
				listed.TotalCommits, listed.TotalFiles = max(pull.Commits, len(listed.Commits)), max(pull.Files, len(listed.Files))
				listed.FilesTruncated = listed.TotalFiles > len(listed.Files)
				view.Changes = &listed
			})
			group.Go(func() { view.Checks = s.checks(ctx, b, pull.HeadSHA) })
		}
		group.Wait()
		if methodsErr != nil {
			return MergeView{}, methodsErr
		}
		if changesErr != nil {
			return MergeView{}, denied(changesErr)
		}
	case stored != nil && stored.State == "merged":
		view.HeadSHA = stored.HeadSha
		if changes && stored.MergeSha.Valid {
			view.Checks = s.checks(ctx, b, stored.MergeSha.String)
		}
	case b.row.Status == "created" && !b.row.DeletedAt.Valid:
		head, err := s.provider.BranchRef(ctx, token, owner, repo, b.row.BranchName)
		if errors.Is(err, apperr.ProviderNotFound) {
			break // The branch was deleted on GitHub.
		}
		if err != nil {
			return MergeView{}, err
		}
		view.HeadSHA = head
		if changes {
			listed, err := s.provider.Compare(ctx, token, owner, repo, b.row.BaseBranch, head)
			if errors.Is(err, apperr.ProviderNotFound) {
				view.Mergeability = "base_missing"
				break
			}
			if err != nil {
				return MergeView{}, err
			}
			view.Changes = &listed
		}
	}
	if err := s.branches.checkReadContext(ctx, actor, b.task, b.proofs); err != nil {
		return MergeView{}, err
	}
	pulls, err := pullRequests(ctx, s.q, b.row.WorkspaceID, b.row.ID)
	if err != nil {
		return MergeView{}, err
	}
	view.Branch = branchView(b.row, b.task.ArchivedAt.Valid, owner, repo, pulls)
	action, err := s.q.LatestBranchAction(ctx, sqlc.LatestBranchActionParams{WorkspaceID: b.row.WorkspaceID, BranchID: b.row.ID})
	if err == nil {
		latest := actionView(action)
		view.Action = &latest
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return MergeView{}, err
	}
	return view, nil
}
