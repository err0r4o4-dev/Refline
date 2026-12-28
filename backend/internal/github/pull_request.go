package github

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	gh "github.com/google/go-github/v93/github"
	"refline/backend/internal/apperr"
	"refline/backend/internal/repository"
)

func validSHA(sha string) bool {
	_, err := hex.DecodeString(sha)
	return err == nil && len(sha) == 40 && sha == strings.ToLower(sha)
}

func cleanPullTitle(raw string) string {
	title := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, raw))
	if runes := []rune(title); len(runes) > 256 {
		return string(runes[:256])
	}
	return title
}

func pullRequest(item *gh.PullRequest) (repository.PullRequest, error) {
	result := repository.PullRequest{Number: int64(item.GetNumber()), Title: cleanPullTitle(item.GetTitle()), Open: item.GetState() == "open", Merged: item.GetMerged(), Mergeable: item.Mergeable,
		HeadSHA: item.GetHead().GetSHA(), HeadBranch: item.GetHead().GetRef(), BaseBranch: item.GetBase().GetRef(), HeadRepositoryID: item.GetHead().GetRepo().GetID(),
		CreatedAt: item.GetCreatedAt().Time, UpdatedAt: item.GetUpdatedAt().Time, Commits: item.GetCommits(), Files: item.GetChangedFiles()}
	if result.Merged {
		// Before a merge this field holds GitHub's temporary test commit.
		result.MergeSHA, result.MergedAt, result.MergedBy = item.GetMergeCommitSHA(), item.GetMergedAt().Time, item.GetMergedBy().GetID()
		if !validSHA(result.MergeSHA) || result.MergedAt.IsZero() {
			return repository.PullRequest{}, apperr.ProviderUnavailable
		}
	}
	if result.Number <= 0 || !validSHA(result.HeadSHA) || result.HeadBranch == "" || result.BaseBranch == "" || result.UpdatedAt.IsZero() {
		return repository.PullRequest{}, apperr.ProviderUnavailable
	}
	return result, nil
}

// EventPullRequest reads the pull request of a verified webhook event.
func EventPullRequest(body []byte) (repository.PullRequest, error) {
	var item *gh.PullRequest
	if err := json.Unmarshal(body, &item); err != nil || item == nil {
		return repository.PullRequest{}, apperr.ProviderUnavailable
	}
	result, err := pullRequest(item)
	if err == nil && result.CreatedAt.IsZero() {
		return repository.PullRequest{}, apperr.ProviderUnavailable
	}
	return result, err
}

func (a *API) PullRequest(ctx context.Context, token, owner, repo string, number int64) (repository.PullRequest, error) {
	client, err := a.as(token)
	if err != nil {
		return repository.PullRequest{}, err
	}
	item, _, err := client.PullRequests.Get(ctx, owner, repo, int(number))
	if err != nil {
		return repository.PullRequest{}, failure(err)
	}
	return pullRequest(item)
}

// from reports whether a listed pull request comes from this branch of the repository itself. The head filter of a list names
// an owner, not a repository, so it can also match a fork in the same organization.
func from(item *gh.PullRequest, head string) bool {
	source := item.GetHead().GetRepo().GetID()
	return source != 0 && source == item.GetBase().GetRepo().GetID() && item.GetHead().GetRef() == head
}

// merges reports whether a listed pull request is for exactly this head and base.
func merges(item *gh.PullRequest, head, base string) bool {
	return from(item, head) && item.GetBase().GetRef() == base
}

// FindOpenPullRequest returns the open pull request for exactly this head and base. GitHub allows at most one.
func (a *API) FindOpenPullRequest(ctx context.Context, token, owner, repo, head, base string) (repository.PullRequest, error) {
	client, err := a.as(token)
	if err != nil {
		return repository.PullRequest{}, err
	}
	items, _, err := client.PullRequests.List(ctx, owner, repo, &gh.PullRequestListOptions{State: "open", Head: owner + ":" + head, Base: base, ListOptions: gh.ListOptions{PerPage: 10}})
	if err != nil {
		return repository.PullRequest{}, failure(err)
	}
	for _, item := range items {
		if merges(item, head, base) && item.GetState() == "open" {
			return pullRequest(item)
		}
	}
	return repository.PullRequest{}, apperr.ProviderNotFound
}

// LatestPullRequest returns the pull request for exactly this head and base that is open, or else the newest one.
func (a *API) LatestPullRequest(ctx context.Context, token, owner, repo, head, base string) (repository.PullRequest, error) {
	client, err := a.as(token)
	if err != nil {
		return repository.PullRequest{}, err
	}
	items, _, err := client.PullRequests.List(ctx, owner, repo, &gh.PullRequestListOptions{State: "all", Head: owner + ":" + head, Base: base, Sort: "created", Direction: "desc", ListOptions: gh.ListOptions{PerPage: 10}})
	if err != nil {
		return repository.PullRequest{}, failure(err)
	}
	number := 0
	for _, item := range items {
		if !merges(item, head, base) {
			continue
		}
		if open := item.GetState() == "open"; open || number == 0 {
			number = item.GetNumber()
			if open {
				break
			}
		}
	}
	if number == 0 {
		return repository.PullRequest{}, apperr.ProviderNotFound
	}
	// A list does not say whether or by whom a pull request was merged.
	return a.PullRequest(ctx, token, owner, repo, int64(number))
}

// maxMergedPages bounds the search for a merge. A longer history is reported as unavailable, never as "not merged".
const maxMergedPages = 5

// MergedPullRequest returns the newest merged pull request for exactly this head and base that was created at or after since.
func (a *API) MergedPullRequest(ctx context.Context, token, owner, repo, head, base string, since time.Time) (repository.PullRequest, error) {
	client, err := a.as(token)
	if err != nil {
		return repository.PullRequest{}, err
	}
	options := &gh.PullRequestListOptions{State: "closed", Head: owner + ":" + head, Base: base, Sort: "created", Direction: "desc", ListOptions: gh.ListOptions{PerPage: 100}}
	for range maxMergedPages {
		items, response, err := client.PullRequests.List(ctx, owner, repo, options)
		if err != nil {
			return repository.PullRequest{}, failure(err)
		}
		for _, item := range items {
			if item.GetCreatedAt().Before(since) {
				return repository.PullRequest{}, apperr.ProviderNotFound
			}
			if merges(item, head, base) && item.MergedAt != nil {
				// A list does not say by whom a pull request was merged.
				return a.PullRequest(ctx, token, owner, repo, int64(item.GetNumber()))
			}
		}
		if response.NextPage == 0 {
			return repository.PullRequest{}, apperr.ProviderNotFound
		}
		options.Page = response.NextPage
	}
	return repository.PullRequest{}, apperr.ProviderUnavailable
}

// CreatePullRequest treats a malformed success as uncertain.
func (a *API) CreatePullRequest(ctx context.Context, token, owner, repo, head, base, title, body string) (repository.PullRequest, error) {
	client, err := a.as(token)
	if err != nil {
		return repository.PullRequest{}, err
	}
	item, _, err := client.PullRequests.Create(ctx, owner, repo, gh.CreatePullRequest{Title: &title, Body: &body, Head: head, Base: base})
	if err != nil {
		return repository.PullRequest{}, failure(err)
	}
	result, err := pullRequest(item)
	if err != nil || !result.Open || result.HeadBranch != head || result.BaseBranch != base {
		return repository.PullRequest{}, apperr.ProviderUnavailable
	}
	return result, nil
}

// MergePullRequest merges only if the head still is headSHA. A malformed success is uncertain.
func (a *API) MergePullRequest(ctx context.Context, token, owner, repo string, number int64, method, headSHA, commitTitle, commitMessage string) (string, error) {
	client, err := a.as(token)
	if err != nil {
		return "", err
	}
	options := &gh.PullRequestOptions{SHA: headSHA, MergeMethod: method}
	message := ""
	if method != "rebase" {
		options.CommitTitle = commitTitle
		message = commitMessage
	}
	result, _, err := client.PullRequests.Merge(ctx, owner, repo, int(number), message, options)
	if err != nil {
		var response *gh.ErrorResponse
		if errors.As(err, &response) && response.Response != nil {
			switch response.Response.StatusCode {
			case http.StatusMethodNotAllowed:
				return "", apperr.ProviderBlocked
			case http.StatusConflict:
				return "", apperr.ProviderStale
			}
		}
		return "", failure(err)
	}
	if !result.GetMerged() || !validSHA(result.GetSHA()) {
		return "", apperr.ProviderUnavailable
	}
	return result.GetSHA(), nil
}

// BranchInUse reports whether an open pull request merges the branch or merges into it. A fork can merge into the branch,
// but a branch of a fork with the same name is another branch.
func (a *API) BranchInUse(ctx context.Context, token, owner, repo, branch string) (bool, error) {
	client, err := a.as(token)
	if err != nil {
		return false, err
	}
	var target, source bool
	var targetErr, sourceErr error
	var group sync.WaitGroup
	group.Go(func() {
		items, _, err := client.PullRequests.List(ctx, owner, repo, &gh.PullRequestListOptions{State: "open", Base: branch, ListOptions: gh.ListOptions{PerPage: 1}})
		target, targetErr = len(items) > 0, failure(err)
	})
	group.Go(func() {
		items, response, err := client.PullRequests.List(ctx, owner, repo, &gh.PullRequestListOptions{State: "open", Head: owner + ":" + branch, ListOptions: gh.ListOptions{PerPage: 100}})
		if err != nil {
			sourceErr = failure(err)
			return
		}
		source = slices.ContainsFunc(items, func(item *gh.PullRequest) bool { return from(item, branch) })
		if !source && response.NextPage != 0 {
			sourceErr = apperr.ProviderUnavailable // The rest was not read, so the branch is not known to be unused.
		}
	})
	group.Wait()
	if targetErr != nil {
		return false, targetErr
	}
	return target || source, sourceErr
}

// BranchProtected reports whether a GitHub rule covers the branch. The rule can still allow a deletion.
func (a *API) BranchProtected(ctx context.Context, token, owner, repo, branch string) (bool, error) {
	client, err := a.as(token)
	if err != nil {
		return false, err
	}
	found, _, err := client.Repositories.GetBranch(ctx, owner, repo, branch, 0)
	if err != nil {
		return false, failure(err)
	}
	return found.GetProtected(), nil
}

// ContainsCommit reports whether the history of head has the commit.
func (a *API) ContainsCommit(ctx context.Context, token, owner, repo, head, sha string) (bool, error) {
	client, err := a.as(token)
	if err != nil {
		return false, err
	}
	result, _, err := client.Repositories.CompareCommits(ctx, owner, repo, sha, head, &gh.ListOptions{PerPage: 1})
	if err != nil {
		if err = failure(err); errors.Is(err, apperr.ProviderNotFound) {
			return false, nil
		}
		return false, err
	}
	switch result.GetStatus() {
	case "ahead", "identical":
		return true, nil
	case "behind", "diverged":
		return false, nil
	}
	return false, apperr.ProviderUnavailable
}

// BranchProgress reports whether head has commits that base does not have.
func (a *API) BranchProgress(ctx context.Context, token, owner, repo, base, head string) (repository.BranchProgress, error) {
	client, err := a.as(token)
	if err != nil {
		return repository.BranchProgress{}, err
	}
	result, _, err := client.Repositories.CompareCommits(ctx, owner, repo, base, head, &gh.ListOptions{PerPage: 1})
	if err != nil {
		return repository.BranchProgress{}, failure(err)
	}
	if result.AheadBy == nil {
		return repository.BranchProgress{}, apperr.ProviderUnavailable
	}
	if result.GetAheadBy() > 0 {
		return repository.BranchProgress{Ahead: true}, nil
	}
	return repository.BranchProgress{Head: result.GetMergeBaseCommit().GetSHA()}, nil
}

// MergedInto reports whether one of the newest 100 commits of base since then is a merge of the commit head. The first
// parent of a merge is the base itself. A squash, a rebase or a fast-forward leaves no such commit.
func (a *API) MergedInto(ctx context.Context, token, owner, repo, base, head string, since time.Time) (bool, error) {
	client, err := a.as(token)
	if err != nil {
		return false, err
	}
	commits, _, err := client.Repositories.ListCommits(ctx, owner, repo, &gh.CommitsListOptions{SHA: base, Since: since, ListOptions: gh.ListOptions{PerPage: 100}})
	if err != nil {
		return false, failure(err)
	}
	return slices.ContainsFunc(commits, func(commit *gh.RepositoryCommit) bool {
		return len(commit.Parents) > 1 && slices.ContainsFunc(commit.Parents[1:], func(parent *gh.Commit) bool { return parent.GetSHA() == head })
	}), nil
}

// CommitExists reports whether GitHub still has a commit. It can remove one that no branch uses.
func (a *API) CommitExists(ctx context.Context, token, owner, repo, sha string) (bool, error) {
	client, err := a.as(token)
	if err != nil {
		return false, err
	}
	if _, _, err = client.Git.GetCommit(ctx, owner, repo, sha); err != nil {
		if err = failure(err); errors.Is(err, apperr.ProviderNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// DeleteBranchRef deletes a branch. GitHub cannot make this depend on the current head, so callers check it just before.
func (a *API) DeleteBranchRef(ctx context.Context, token, owner, repo, branch string) error {
	client, err := a.as(token)
	if err != nil {
		return err
	}
	_, err = client.Git.DeleteRef(ctx, owner, repo, "heads/"+branch)
	return failure(err)
}

func commits(items []*gh.RepositoryCommit) []repository.Commit {
	result := make([]repository.Commit, 0, min(len(items), repository.MaxChanges))
	for _, item := range items[:min(len(items), repository.MaxChanges)] {
		title, _, _ := strings.Cut(item.GetCommit().GetMessage(), "\n")
		if runes := []rune(title); len(runes) > 200 {
			title = string(runes[:200])
		}
		author := item.GetAuthor().GetLogin()
		if author == "" {
			author = item.GetCommit().GetAuthor().GetName()
		}
		result = append(result, repository.Commit{SHA: item.GetSHA(), Title: title, Author: author})
	}
	return result
}

func files(items []*gh.CommitFile) []repository.ChangedFile {
	result := make([]repository.ChangedFile, 0, min(len(items), repository.MaxChanges))
	for _, item := range items[:min(len(items), repository.MaxChanges)] {
		result = append(result, repository.ChangedFile{Path: item.GetFilename(), Status: item.GetStatus(), Additions: item.GetAdditions(), Deletions: item.GetDeletions()})
	}
	return result
}

// Compare lists what a pull request from head into base would contain.
func (a *API) Compare(ctx context.Context, token, owner, repo, base, head string) (repository.Changes, error) {
	client, err := a.as(token)
	if err != nil {
		return repository.Changes{}, err
	}
	result, _, err := client.Repositories.CompareCommits(ctx, owner, repo, base, head, &gh.ListOptions{PerPage: repository.MaxChanges, Page: 1})
	if err != nil {
		return repository.Changes{}, failure(err)
	}
	// A deletion relies on this count, so a missing one must not read as "no commits".
	if result.TotalCommits == nil || result.GetTotalCommits() < len(result.Commits) {
		return repository.Changes{}, apperr.ProviderUnavailable
	}
	return repository.Changes{Commits: commits(result.Commits), Files: files(result.Files), TotalCommits: result.GetTotalCommits(), TotalFiles: len(result.Files), FilesTruncated: len(result.Files) > repository.MaxChanges}, nil
}

// PullRequestChanges returns the first commits and files. The pull request itself holds the totals.
func (a *API) PullRequestChanges(ctx context.Context, token, owner, repo string, number int64) (repository.Changes, error) {
	client, err := a.as(token)
	if err != nil {
		return repository.Changes{}, err
	}
	var result repository.Changes
	var commitErr, fileErr error
	var group sync.WaitGroup
	group.Go(func() {
		var items []*gh.RepositoryCommit
		items, _, commitErr = client.PullRequests.ListCommits(ctx, owner, repo, int(number), &gh.ListOptions{PerPage: repository.MaxChanges})
		result.Commits, result.TotalCommits = commits(items), len(items)
	})
	group.Go(func() {
		var items []*gh.CommitFile
		items, _, fileErr = client.PullRequests.ListFiles(ctx, owner, repo, int(number), &gh.ListOptions{PerPage: repository.MaxChanges})
		result.Files, result.TotalFiles = files(items), len(items)
	})
	group.Wait()
	if err := errors.Join(commitErr, fileErr); err != nil {
		if commitErr != nil {
			return repository.Changes{}, failure(commitErr)
		}
		return repository.Changes{}, failure(fileErr)
	}
	return result, nil
}

// MergeMethods returns the methods that the repository allows.
func (a *API) MergeMethods(ctx context.Context, token, owner, repo string) ([]string, error) {
	client, err := a.as(token)
	if err != nil {
		return nil, err
	}
	item, _, err := client.Repositories.Get(ctx, owner, repo)
	if err != nil {
		return nil, failure(err)
	}
	if item.AllowMergeCommit == nil && item.AllowSquashMerge == nil && item.AllowRebaseMerge == nil {
		// GitHub did not disclose the settings. It still refuses a method that is not allowed.
		return []string{"merge", "squash", "rebase"}, nil
	}
	methods := []string{}
	for _, method := range []struct {
		name    string
		allowed bool
	}{{"merge", item.GetAllowMergeCommit()}, {"squash", item.GetAllowSquashMerge()}, {"rebase", item.GetAllowRebaseMerge()}} {
		if method.allowed {
			methods = append(methods, method.name)
		}
	}
	return methods, nil
}
