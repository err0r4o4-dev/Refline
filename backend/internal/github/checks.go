package github

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"sync"

	gh "github.com/google/go-github/v93/github"
	"refline/backend/internal/apperr"
	"refline/backend/internal/repository"
)

var checkOrder = map[string]int{"failed": 0, "running": 1, "passed": 2}

// checkState returns an empty state for a value this version does not know.
func checkState(status, conclusion string) string {
	if status != "completed" {
		return "running"
	}
	switch conclusion {
	case "success", "neutral", "skipped":
		return "passed"
	case "failure", "timed_out", "cancelled", "action_required", "startup_failure", "stale":
		return "failed"
	}
	return ""
}

// FailedConclusion reports whether a completed check suite counts as failed CI.
func FailedConclusion(conclusion string) bool { return checkState("completed", conclusion) == "failed" }

func statusState(state string) string {
	switch state {
	case "success":
		return "passed"
	case "pending":
		return "running"
	case "failure", "error":
		return "failed"
	}
	return ""
}

func appProvider(slug string) *string {
	switch slug {
	case "github-actions":
		slug = "github_actions"
	case "vercel":
	default:
		return nil
	}
	return &slug
}

// statusProvider uses the link, because the combined status does not name the app that reported it.
func statusProvider(link string) *string {
	if target, err := url.Parse(link); err == nil && target.Scheme == "https" && target.Host == "vercel.com" {
		return appProvider("vercel")
	}
	return nil
}

func check(name, state, link string, provider *string) repository.Check {
	if runes := []rune(name); len(runes) > 200 {
		name = string(runes[:200])
	}
	item := repository.Check{Name: name, State: state, Provider: provider}
	if target, err := url.Parse(link); err == nil && target.Scheme == "https" && target.Host != "" && target.User == nil {
		item.URL = &link
	}
	return item
}

// Checks combines the check runs and commit statuses of a commit. A failed read is a result, not an error,
// and a result that was not read completely is never reported as passed.
func (a *API) Checks(ctx context.Context, token, owner, repo, sha string) repository.Checks {
	result := repository.Checks{State: "unavailable", Items: []repository.Check{}}
	client, err := a.as(token)
	if err != nil {
		return result
	}
	var runs *gh.ListCheckRunsResults
	var combined *gh.CombinedStatus
	var runsErr, statusErr error
	var group sync.WaitGroup
	group.Go(func() {
		runs, _, runsErr = client.Checks.ListCheckRunsForRef(ctx, owner, repo, sha, &gh.ListCheckRunsOptions{ListOptions: gh.ListOptions{PerPage: 100}})
	})
	group.Go(func() {
		combined, _, statusErr = client.Repositories.GetCombinedStatus(ctx, owner, repo, sha, &gh.ListOptions{PerPage: 100})
	})
	group.Wait()

	complete := runsErr == nil && statusErr == nil
	result.Denied = apperr.NoAccess(failure(runsErr)) || apperr.NoAccess(failure(statusErr))
	add := func(name, state, link string, provider *string) {
		if state == "" {
			complete = false
			return
		}
		result.Items = append(result.Items, check(name, state, link, provider))
	}
	if runsErr == nil {
		for _, item := range runs.CheckRuns {
			add(item.GetName(), checkState(item.GetStatus(), item.GetConclusion()), item.GetHTMLURL(), appProvider(item.GetApp().GetSlug()))
		}
		result.Total += max(runs.GetTotal(), len(runs.CheckRuns))
		complete = complete && runs.GetTotal() <= len(runs.CheckRuns)
	}
	if statusErr == nil {
		// GitHub reports the combined state as pending when there are no statuses, so only the entries count.
		for _, item := range combined.Statuses {
			add(item.GetContext(), statusState(item.GetState()), item.GetTargetURL(), statusProvider(item.GetTargetURL()))
		}
		result.Total += max(combined.GetTotalCount(), len(combined.Statuses))
		complete = complete && combined.GetTotalCount() <= len(combined.Statuses)
	}
	slices.SortStableFunc(result.Items, func(a, b repository.Check) int {
		return cmp.Or(cmp.Compare(checkOrder[a.State], checkOrder[b.State]), cmp.Compare(a.Name, b.Name))
	})
	switch {
	case len(result.Items) > 0 && result.Items[0].State != "passed":
		result.State = result.Items[0].State
	case !complete:
	case len(result.Items) == 0:
		result.State = "none"
	default:
		result.State = "passed"
	}
	return result
}
