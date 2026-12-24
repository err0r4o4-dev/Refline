package github

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"refline/backend/internal/repository"
)

func run(name, status, conclusion string) string {
	return fmt.Sprintf(`{"name":%q,"status":%q,"conclusion":%q,"html_url":"https://github.com/acme/api/runs/1"}`, name, status, conclusion)
}

func runs(items ...string) string {
	return fmt.Sprintf(`{"total_count":%d,"check_runs":[%s]}`, len(items), strings.Join(items, ","))
}

func statuses(items ...string) string {
	return fmt.Sprintf(`{"state":"pending","total_count":%d,"statuses":[%s]}`, len(items), strings.Join(items, ","))
}

func suite(app, status, conclusion string, runs int) string {
	return fmt.Sprintf(`{"status":%q,"conclusion":%q,"latest_check_runs_count":%d,"app":{"slug":%q,"name":%q}}`, status, conclusion, runs, app, app)
}

func suites(items ...string) string {
	return fmt.Sprintf(`{"total_count":%d,"check_suites":[%s]}`, len(items), strings.Join(items, ","))
}

// A job that waits for another job has no check run yet, so passed runs alone do not prove that CI has finished.
func TestChecksWaitsForSuites(t *testing.T) {
	passed := runs(run("build", "completed", "success"))
	for _, test := range []struct {
		name, runs, suites, state string
		status                    int
	}{
		{"unfinished Actions suite", passed, suites(suite("github-actions", "in_progress", "", 1)), "running", 200},
		{"Actions suite without runs", passed, suites(suite("github-actions", "completed", "success", 1), suite("github-actions", "queued", "", 0)), "running", 200},
		{"held Actions suite before any run", runs(), suites(suite("github-actions", "queued", "", 0)), "running", 200},
		{"unfinished suite of another app", passed, suites(suite("other-ci", "in_progress", "", 1)), "running", 200},
		{"app that never reports", passed, suites(suite("other-app", "queued", "", 0)), "passed", 200},
		{"suite failed after the runs were read", passed, suites(suite("github-actions", "completed", "failure", 2)), "failed", 200},
		{"all suites finished", passed, suites(suite("github-actions", "completed", "success", 1)), "passed", 200},
		{"more suites than one page", passed, `{"total_count":101,"check_suites":[]}`, "unavailable", 200},
		{"suites cannot be read", passed, "{}", "unavailable", 500},
		{"suites cannot be read without runs", runs(), "{}", "unavailable", 500},
		{"a known failure needs no suites", runs(run("build", "completed", "failure")), "{}", "failed", 500},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, "/check-runs"):
					io.WriteString(w, test.runs)
				case strings.HasSuffix(r.URL.Path, "/check-suites"):
					w.WriteHeader(test.status)
					io.WriteString(w, test.suites)
				default:
					io.WriteString(w, statuses())
				}
			}).Checks(context.Background(), "token", "acme", "api", headSHA)
			if got.State != test.state {
				t.Fatalf("checks = %+v", got)
			}
			if (got.State == "running" || got.State == "failed") && (len(got.Items) == 0 || got.Items[0].State != got.State) {
				t.Fatalf("the reason is not listed: %+v", got.Items)
			}
		})
	}
}

func TestChecks(t *testing.T) {
	hundred := make([]string, 100)
	for i := range hundred {
		hundred[i] = run(fmt.Sprintf("job %d", i), "completed", "success")
	}
	passed := run("build", "completed", "success")
	for _, test := range []struct {
		name                     string
		runsStatus, statusStatus int
		runs, statuses           string
		state                    string
		denied                   bool
		total                    int
		first                    string // State of the first item.
	}{
		{"failure in either source", 200, 200, runs(passed), statuses(`{"context":"lint","state":"failure"}`), "failed", false, 2, "failed"},
		{"status error", 200, 200, runs(), statuses(`{"context":"lint","state":"error"}`), "failed", false, 1, "failed"},
		{"running check", 200, 200, runs(passed, run("test", "in_progress", "")), statuses(), "running", false, 2, "running"},
		{"pending status", 200, 200, runs(passed), statuses(`{"context":"deploy","state":"pending"}`), "running", false, 2, "running"},
		{"success, neutral and skipped", 200, 200, runs(passed, run("a", "completed", "neutral"), run("b", "completed", "skipped")), statuses(), "passed", false, 3, "passed"},
		{"no checks", 200, 200, runs(), statuses(), "none", false, 0, ""},
		{"denied without items", 403, 200, "{}", statuses(), "unavailable", true, 0, ""},
		{"hidden without items", 200, 404, runs(passed), "{}", "unavailable", true, 1, "passed"},
		{"denied with a known failure", 403, 200, "{}", statuses(`{"context":"lint","state":"failure"}`), "failed", true, 1, "failed"},
		{"provider error", 500, 200, "{}", statuses(`{"context":"lint","state":"success"}`), "unavailable", false, 1, "passed"},
		{"more checks than one page", 200, 200, fmt.Sprintf(`{"total_count":101,"check_runs":[%s]}`, strings.Join(hundred, ",")), statuses(), "unavailable", false, 101, "passed"},
		{"unknown conclusion", 200, 200, runs(passed, run("new", "completed", "new_value")), statuses(), "unavailable", false, 2, "passed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
				status, body := test.runsStatus, test.runs
				switch r.URL.Path {
				case "/repos/acme/api/commits/" + headSHA + "/check-runs":
				case "/repos/acme/api/commits/" + headSHA + "/status":
					status, body = test.statusStatus, test.statuses
				case "/repos/acme/api/commits/" + headSHA + "/check-suites":
					status, body = 200, suites()
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
				}
				w.WriteHeader(status)
				io.WriteString(w, body)
			})
			got := api.Checks(context.Background(), "token", "acme", "api", headSHA)
			if got.State != test.state || got.Denied != test.denied || got.Total != test.total || got.Items == nil {
				t.Fatalf("checks = %+v", got)
			}
			if first := append(got.Items, repository.Check{})[0].State; first != test.first {
				t.Fatalf("first item = %q, want %q", first, test.first)
			}
		})
	}
	for _, conclusion := range []string{"failure", "timed_out", "cancelled", "action_required", "startup_failure", "stale"} {
		if got := checksOf(t, runs(run("x", "completed", conclusion))); got.State != "failed" {
			t.Errorf("%s = %s", conclusion, got.State)
		}
	}
}

func checksOf(t *testing.T, runs string) repository.Checks {
	t.Helper()
	return apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/check-runs") {
			io.WriteString(w, runs)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/check-suites") {
			io.WriteString(w, suites())
			return
		}
		io.WriteString(w, statuses())
	}).Checks(context.Background(), "token", "acme", "api", headSHA)
}

func TestChecksProvider(t *testing.T) {
	for body, want := range map[string]string{
		`{"name":"x","status":"completed","conclusion":"success","app":{"slug":"github-actions"}}`: "github_actions",
		`{"name":"x","status":"completed","conclusion":"success","app":{"slug":"vercel"}}`:         "vercel",
		`{"name":"x","status":"completed","conclusion":"success","app":{"slug":"other-ci"}}`:       "",
		`{"name":"x","status":"completed","conclusion":"success"}`:                                 "",
	} {
		if got := checksOf(t, runs(body)).Items[0].Provider; (got == nil && want != "") || (got != nil && *got != want) {
			t.Errorf("%s = %v", body, got)
		}
	}
	for link, want := range map[string]string{"https://vercel.com/team/app": "vercel", "https://vercel.com.evil.test/": "", "http://vercel.com/": ""} {
		if got := statusProvider(link); (got == nil && want != "") || (got != nil && *got != want) {
			t.Errorf("%s = %v", link, got)
		}
	}
}

func TestChecksItems(t *testing.T) {
	for link, kept := range map[string]bool{"https://ci.test/1": true, "http://ci.test/1": false, "javascript:alert(1)": false, "https://user:secret@ci.test/": false, "": false} {
		got := checksOf(t, fmt.Sprintf(`{"total_count":1,"check_runs":[{"name":"x","status":"completed","conclusion":"success","html_url":%q}]}`, link))
		if (got.Items[0].URL != nil) != kept {
			t.Errorf("link %q = %v", link, got.Items[0].URL)
		}
	}
	got := checksOf(t, runs(run(strings.Repeat("ก", 201), "completed", "success"), run("b", "completed", "failure"), run("a", "completed", "failure")))
	if got.Items[0].Name != "a" || got.Items[1].Name != "b" || got.Items[2].Name != strings.Repeat("ก", 200) {
		t.Errorf("items = %+v", got.Items)
	}
}

func TestChecksReportARateLimit(t *testing.T) {
	const passed = `{"total_count":1,"check_runs":[{"name":"build","status":"completed","conclusion":"success"}]}`
	for name, limited := range map[string]string{"runs": "/check-runs", "statuses": "/status", "suites": "/check-suites", "nothing": "none"} {
		t.Run(name, func(t *testing.T) {
			got := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, limited):
					w.WriteHeader(http.StatusTooManyRequests)
				case strings.HasSuffix(r.URL.Path, "/check-runs"):
					io.WriteString(w, passed)
				case strings.HasSuffix(r.URL.Path, "/check-suites"):
					w.WriteHeader(http.StatusInternalServerError)
				default:
					io.WriteString(w, `{"total_count":0,"statuses":[]}`)
				}
			}).Checks(context.Background(), "token", "acme", "api", headSHA)
			if got.State != "unavailable" || got.Limited != (limited != "none") {
				t.Fatalf("checks = %+v", got)
			}
		})
	}
}
