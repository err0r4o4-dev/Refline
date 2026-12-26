package github

import (
	"cmp"
	"context"
	"errors"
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

// unfinishedSuites lists the check suites that contradict finished runs. A job that waits for another job, or a workflow
// that is held back, has no check run yet. Other apps can leave a suite without runs queued forever, so only a suite of
// GitHub Actions counts without runs. The result is false when the suites were not read completely.
func (a *API) unfinishedSuites(ctx context.Context, client *gh.Client, owner, repo, sha string) ([]repository.Check, bool, error) {
	suites, _, err := client.Checks.ListCheckSuitesForRef(ctx, owner, repo, sha, &gh.ListCheckSuiteOptions{ListOptions: gh.ListOptions{PerPage: 100}})
	if err != nil {
		return nil, false, err
	}
	items, complete := []repository.Check{}, suites.GetTotal() <= len(suites.CheckSuites)
	for _, suite := range suites.CheckSuites {
		app := suite.GetApp()
		if app.GetSlug() != "github-actions" && suite.GetLatestCheckRunsCount() == 0 {
			continue
		}
		switch state := checkState(suite.GetStatus(), suite.GetConclusion()); state {
		case "passed":
		case "":
			complete = false
		default:
			items = append(items, check(cmp.Or(app.GetName(), "CI"), state, "", appProvider(app.GetSlug())))
		}
	}
	return items, complete, nil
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
	limited := func(err error) bool { return errors.Is(failure(err), apperr.ProviderRateLimited) }
	result.Limited = limited(runsErr) || limited(statusErr)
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
	// Suites matter only when nothing else says that CI is running or has failed.
	if complete && !slices.ContainsFunc(result.Items, func(item repository.Check) bool { return item.State != "passed" }) {
		var unfinished []repository.Check
		var suitesErr error
		unfinished, complete, suitesErr = a.unfinishedSuites(ctx, client, owner, repo, sha)
		result.Limited = limited(suitesErr)
		result.Items = append(result.Items, unfinished...)
		result.Total += len(unfinished)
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
