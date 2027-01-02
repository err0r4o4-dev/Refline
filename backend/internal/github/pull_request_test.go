package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"refline/backend/internal/apperr"
	"refline/backend/internal/branch"
	"refline/backend/internal/repository"
)

var _ branch.PullRequestProvider = (*API)(nil)

const headSHA = "0123456789abcdef0123456789abcdef01234567"

func pullJSON(change string) string {
	body := map[string]any{"number": 7, "state": "open", "merged": false, "mergeable": nil, "updated_at": "2026-12-23T00:00:00Z", "merge_commit_sha": strings.Repeat("a", 40),
		"commits": 2, "changed_files": 3, "head": map[string]any{"ref": "feature/x", "sha": headSHA, "repo": map[string]any{"id": 101}}, "base": map[string]any{"ref": "main", "repo": map[string]any{"id": 101}}}
	if change != "" {
		if err := json.Unmarshal([]byte(change), &body); err != nil {
			panic(err)
		}
	}
	encoded, _ := json.Marshal(body)
	return string(encoded)
}

func reply(t *testing.T, method, path string, status int, body string, check func(*http.Request)) *API {
	t.Helper()
	return apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method || r.URL.Path != path {
			t.Errorf("request = %s %s, want %s %s", r.Method, r.URL.Path, method, path)
		}
		if check != nil {
			check(r)
		}
		w.WriteHeader(status)
		io.WriteString(w, body)
	})
}

func TestPullRequestRead(t *testing.T) {
	ctx := context.Background()
	pull, err := reply(t, "GET", "/repos/acme/api/pulls/7", 200, pullJSON(""), nil).PullRequest(ctx, "token", "acme", "api", 7)
	if err != nil || !pull.Open || pull.Merged || pull.Mergeable != nil || pull.HeadSHA != headSHA || pull.HeadBranch != "feature/x" || pull.BaseBranch != "main" ||
		pull.HeadRepositoryID != 101 || pull.Commits != 2 || pull.Files != 3 || pull.UpdatedAt.IsZero() {
		t.Fatalf("pull = %+v, %v", pull, err)
	}
	if pull.MergeSHA != "" {
		t.Fatal("GitHub's test merge commit was reported as a merge")
	}
	merged, err := reply(t, "GET", "/repos/acme/api/pulls/7", 200, pullJSON(`{"state":"closed","merged":true,"merged_at":"2026-12-23T01:00:00Z","merged_by":{"id":42}}`), nil).PullRequest(ctx, "token", "acme", "api", 7)
	if err != nil || merged.Open || !merged.Merged || merged.MergedBy != 42 || merged.MergeSHA != strings.Repeat("a", 40) || merged.MergedAt.IsZero() {
		t.Fatalf("merged = %+v, %v", merged, err)
	}
	for _, change := range []string{`{"head":{"ref":"feature/x","sha":"bad"}}`, `{"number":0}`, `{"merged":true}`, `{"updated_at":null}`} {
		if _, err := reply(t, "GET", "/repos/acme/api/pulls/7", 200, pullJSON(change), nil).PullRequest(ctx, "token", "acme", "api", 7); !errors.Is(err, apperr.ProviderUnavailable) {
			t.Errorf("malformed %s = %v", change, err)
		}
	}
}

func TestFindOpenPullRequest(t *testing.T) {
	check := func(r *http.Request) {
		q := r.URL.Query()
		if q.Get("head") != "acme:feature/x" || q.Get("base") != "main" || q.Get("state") != "open" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
	}
	find := func(body string) error {
		pull, err := reply(t, "GET", "/repos/acme/api/pulls", 200, body, check).FindOpenPullRequest(context.Background(), "token", "acme", "api", "feature/x", "main")
		if err == nil && pull.Number != 7 {
			t.Errorf("pull = %+v", pull)
		}
		return err
	}
	if err := find("[" + pullJSON("") + "]"); err != nil {
		t.Fatal(err)
	}
	if err := find("[]"); !errors.Is(err, apperr.ProviderNotFound) {
		t.Fatal(err)
	}
	// GitHub ignores a head filter it does not understand, so another branch must not be adopted.
	for _, other := range []string{`{"head":{"ref":"feature/other","sha":"` + headSHA + `","repo":{"id":101}}}`, `{"base":{"ref":"release","repo":{"id":101}}}`} {
		if err := find("[" + pullJSON(other) + "]"); !errors.Is(err, apperr.ProviderNotFound) {
			t.Fatal(other, err)
		}
	}
}

func TestLatestPullRequest(t *testing.T) {
	latest := func(list, single string) (int64, error) {
		pull, err := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/acme/api/pulls":
				q := r.URL.Query()
				if q.Get("head") != "acme:feature/x" || q.Get("base") != "main" || q.Get("state") != "all" || q.Get("sort") != "created" || q.Get("direction") != "desc" {
					t.Errorf("query = %s", r.URL.RawQuery)
				}
				io.WriteString(w, list)
			case "/repos/acme/api/pulls/7":
				io.WriteString(w, single)
			default:
				t.Errorf("path = %s", r.URL.Path)
			}
		}).LatestPullRequest(context.Background(), "token", "acme", "api", "feature/x", "main")
		if err == nil && (!pull.Merged || pull.MergedBy != 42 || pull.CreatedAt.IsZero()) {
			t.Errorf("pull = %+v", pull)
		}
		return pull.Number, err
	}
	// A list never says who merged, or that a closed pull request was merged, so the full one is read.
	single := pullJSON(`{"state":"closed","merged":true,"created_at":"2026-12-22T00:00:00Z","merged_at":"2026-12-23T01:00:00Z","merged_by":{"id":42}}`)
	other := pullJSON(`{"number":9,"head":{"ref":"feature/other","sha":"`+headSHA+`","repo":{"id":101}}}`) + "," + pullJSON(`{"number":8,"base":{"ref":"release","repo":{"id":101}}}`)
	if number, err := latest("["+other+","+pullJSON(`{"state":"closed"}`)+"]", single); err != nil || number != 7 {
		t.Fatal(number, err)
	}
	if _, err := latest("["+other+"]", single); !errors.Is(err, apperr.ProviderNotFound) {
		t.Fatal(err)
	}
}

func TestCreatePullRequest(t *testing.T) {
	create := func(status int, body string) (repository.PullRequest, error) {
		return reply(t, "POST", "/repos/acme/api/pulls", status, body, func(r *http.Request) {
			var sent map[string]any
			json.NewDecoder(r.Body).Decode(&sent)
			if len(sent) != 4 || sent["title"] != "REF-001 Login" || sent["body"] != "Task: REF-001\n\nSummary of changes" || sent["head"] != "feature/x" || sent["base"] != "main" {
				t.Errorf("body = %v", sent)
			}
		}).CreatePullRequest(context.Background(), "token", "acme", "api", "feature/x", "main", "REF-001 Login", "Task: REF-001\n\nSummary of changes")
	}
	for _, tc := range []struct {
		status int
		body   string
		want   error
	}{
		{201, pullJSON(`{"title":"REF-001\n Login"}`), nil},
		{201, pullJSON(`{"base":{"ref":"other"}}`), apperr.ProviderUnavailable},
		{201, `{}`, apperr.ProviderUnavailable},
		{422, `{}`, apperr.ProviderRejected},
		{403, `{}`, apperr.ProviderDenied},
	} {
		pull, err := create(tc.status, tc.body)
		if !errors.Is(err, tc.want) {
			t.Errorf("%d %s = %v, want %v", tc.status, tc.body, err, tc.want)
		}
		if tc.want == nil && pull.Title != "REF-001 Login" {
			t.Errorf("title = %q", pull.Title)
		}
	}
}

func TestMergePullRequest(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   error
	}{
		{200, `{"merged":true,"sha":"` + headSHA + `"}`, nil},
		{200, `{"merged":false,"sha":"` + headSHA + `"}`, apperr.ProviderUnavailable},
		{200, `{"merged":true,"sha":"short"}`, apperr.ProviderUnavailable},
		{405, `{"message":"private-detail"}`, apperr.ProviderBlocked},
		{409, `{}`, apperr.ProviderStale},
		{403, `{}`, apperr.ProviderDenied},
		{502, `{}`, apperr.ProviderUnavailable},
	} {
		sha, err := reply(t, "PUT", "/repos/acme/api/pulls/7/merge", tc.status, tc.body, func(r *http.Request) {
			var sent map[string]any
			json.NewDecoder(r.Body).Decode(&sent)
			if sent["sha"] != headSHA || sent["merge_method"] != "squash" || sent["commit_title"] != "feat: REF-001 Login (#7)" || sent["commit_message"] != "Task: REF-001\n\nSummary" {
				t.Errorf("body = %v", sent)
			}
		}).MergePullRequest(context.Background(), "token", "acme", "api", 7, "squash", headSHA, "feat: REF-001 Login (#7)", "Task: REF-001\n\nSummary")
		if !errors.Is(err, tc.want) || (tc.want == nil && sha != headSHA) {
			t.Errorf("%d = %q, %v, want %v", tc.status, sha, err, tc.want)
		}
		if refused := apperr.Refused(err); err != nil && refused != (tc.status >= 400 && tc.status < 500) {
			t.Errorf("%d refused = %t", tc.status, refused)
		}
	}
	if _, err := reply(t, "PUT", "/repos/acme/api/pulls/7/merge", 200, `{"merged":true,"sha":"`+headSHA+`"}`, func(r *http.Request) {
		var sent map[string]any
		json.NewDecoder(r.Body).Decode(&sent)
		if sent["sha"] != headSHA || sent["merge_method"] != "rebase" || sent["commit_title"] != nil || sent["commit_message"] != nil {
			t.Errorf("rebase body = %v", sent)
		}
	}).MergePullRequest(context.Background(), "token", "acme", "api", 7, "rebase", headSHA, "ignored", "ignored"); err != nil {
		t.Fatalf("rebase merge = %v", err)
	}
	if _, err := reply(t, "GET", "/repos/acme/api", 409, `{}`, nil).Repository(context.Background(), "token", "acme", "api"); !errors.Is(err, apperr.ProviderRejected) {
		t.Fatalf("409 outside a merge = %v", err)
	}
}

func TestPullRequestChanges(t *testing.T) {
	commit := `{"sha":"` + headSHA + `","commit":{"message":"` + strings.Repeat("ก", 250) + `\n\nbody","author":{"name":"Alice"}},"author":{"login":"alice"}}`
	files := make([]string, 300)
	for i := range files {
		files[i] = fmt.Sprintf(`{"filename":"f%d","status":"modified","additions":1,"deletions":2}`, i)
	}
	compared, err := reply(t, "GET", "/repos/acme/api/compare/main...feature/x", 200, `{"total_commits":120,"commits":[`+commit+`],"files":[`+strings.Join(files, ",")+`]}`, nil).
		Compare(context.Background(), "token", "acme", "api", "main", "feature/x")
	if err != nil || compared.TotalCommits != 120 || len(compared.Commits) != 1 || len(compared.Files) != 100 || compared.TotalFiles != 300 || !compared.FilesTruncated {
		t.Fatalf("compare = %d commits, %d files, %v", len(compared.Commits), len(compared.Files), err)
	}
	if got := compared.Commits[0]; []rune(got.Title)[0] != 'ก' || len([]rune(got.Title)) != 200 || got.Author != "alice" {
		t.Fatalf("commit = %+v", got)
	}
	api := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("per_page") != "100" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		if strings.HasSuffix(r.URL.Path, "/commits") {
			io.WriteString(w, "["+commit+"]")
		} else {
			io.WriteString(w, "["+files[0]+"]")
		}
	})
	listed, err := api.PullRequestChanges(context.Background(), "token", "acme", "api", 7)
	if err != nil || len(listed.Commits) != 1 || len(listed.Files) != 1 || listed.Files[0].Path != "f0" || listed.Files[0].Deletions != 2 {
		t.Fatalf("changes = %+v, %v", listed, err)
	}
}

func TestMergedPullRequest(t *testing.T) {
	since := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	item := func(number int, created, merged string) string {
		return pullJSON(fmt.Sprintf(`{"number":%d,"state":"closed","created_at":"%s","merged_at":%s}`, number, created, merged))
	}
	const day, at = "2026-12-22T00:00:00Z", `"2026-12-23T01:00:00Z"`
	find := func(pages func(page string) (body string, more bool)) (int64, error) {
		pull, err := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			if r.URL.Path == "/repos/acme/api/pulls/7" {
				io.WriteString(w, pullJSON(`{"state":"closed","merged":true,"merged_at":"2026-12-23T01:00:00Z","merged_by":{"id":42}}`))
				return
			}
			if r.URL.Path != "/repos/acme/api/pulls" || q.Get("head") != "acme:feature/x" || q.Get("base") != "main" || q.Get("state") != "closed" || q.Get("sort") != "created" || q.Get("direction") != "desc" {
				t.Errorf("request = %s", r.URL)
			}
			body, more := pages(q.Get("page"))
			if more {
				w.Header().Set("Link", `<https://api.github.com/repos/acme/api/pulls?page=2>; rel="next"`)
			}
			io.WriteString(w, body)
		}).MergedPullRequest(context.Background(), "token", "acme", "api", "feature/x", "main", since)
		return pull.Number, err
	}
	number, err := find(func(page string) (string, bool) {
		if page == "2" {
			return "[" + item(7, day, at) + "]", false
		}
		return "[" + item(9, day, "null") + "]", true
	})
	if err != nil || number != 7 {
		t.Fatal("a merge behind a closed pull request on a later page", number, err)
	}
	if _, err := find(func(string) (string, bool) { return "[" + item(7, "2026-12-19T00:00:00Z", at) + "]", true }); !errors.Is(err, apperr.ProviderNotFound) {
		t.Fatal("a merge of an earlier branch", err)
	}
	if _, err := find(func(string) (string, bool) { return "[" + item(9, day, "null") + "]", false }); !errors.Is(err, apperr.ProviderNotFound) {
		t.Fatal("no merge", err)
	}
	if _, err := find(func(string) (string, bool) { return "[" + item(9, day, "null") + "]", true }); !errors.Is(err, apperr.ProviderUnavailable) {
		t.Fatal("an endless list must not read as not merged", err)
	}
}

// The head filter names an owner, not a repository, so a fork in the same organization can match it.
func TestPullRequestListsSkipForks(t *testing.T) {
	const at = "2026-12-23T01:00:00Z"
	fork := func(number int, state, merged string) string {
		return pullJSON(fmt.Sprintf(`{"number":%d,"state":"%s","created_at":"%s","merged_at":%s,"head":{"ref":"feature/x","sha":"%s","repo":{"id":202}}}`, number, state, at, merged, headSHA))
	}
	deleted := pullJSON(fmt.Sprintf(`{"number":10,"state":"closed","created_at":"%s","merged_at":"%s","head":{"ref":"feature/x","sha":"%s","repo":null}}`, at, at, headSHA))
	own := func(state, merged string) string {
		return pullJSON(fmt.Sprintf(`{"state":"%s","created_at":"%s","merged_at":%s}`, state, at, merged))
	}
	for name, test := range map[string]struct {
		forks, own string
		read       func(*API) (int64, error)
	}{
		"merged": {fork(9, "closed", `"`+at+`"`) + "," + deleted, own("closed", `"`+at+`"`), func(api *API) (int64, error) {
			pull, err := api.MergedPullRequest(context.Background(), "token", "acme", "api", "feature/x", "main", time.Time{})
			return pull.Number, err
		}},
		"latest": {fork(9, "open", "null") + "," + deleted, own("closed", "null"), func(api *API) (int64, error) {
			pull, err := api.LatestPullRequest(context.Background(), "token", "acme", "api", "feature/x", "main")
			return pull.Number, err
		}},
		"open": {fork(9, "open", "null"), own("open", "null"), func(api *API) (int64, error) {
			pull, err := api.FindOpenPullRequest(context.Background(), "token", "acme", "api", "feature/x", "main")
			return pull.Number, err
		}},
	} {
		read := func(list string) (int64, error) {
			return test.read(apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if number, single := strings.CutPrefix(r.URL.Path, "/repos/acme/api/pulls/"); single {
					io.WriteString(w, pullJSON(`{"number":`+number+`}`))
					return
				}
				io.WriteString(w, "["+list+"]")
			}))
		}
		if number, err := read(test.forks + "," + test.own); err != nil || number != 7 {
			t.Errorf("%s behind a fork = %d, %v", name, number, err)
		}
		if number, err := read(test.forks); !errors.Is(err, apperr.ProviderNotFound) {
			t.Errorf("%s only in a fork = %d, %v", name, number, err)
		}
	}
}

func TestCompareNeedsATotal(t *testing.T) {
	for _, body := range []string{`{"commits":[],"files":[]}`, `{"total_commits":0,"commits":[{"sha":"` + headSHA + `","commit":{"message":"x"}}],"files":[]}`} {
		if _, err := reply(t, "GET", "/repos/acme/api/compare/main...feature/x", 200, body, nil).Compare(context.Background(), "token", "acme", "api", "main", "feature/x"); !errors.Is(err, apperr.ProviderUnavailable) {
			t.Errorf("%s = %v", body, err)
		}
	}
}

func TestMergeMethods(t *testing.T) {
	methods, err := reply(t, "GET", "/repos/acme/api", 200, `{"allow_rebase_merge":true,"allow_merge_commit":true,"allow_squash_merge":false}`, nil).MergeMethods(context.Background(), "token", "acme", "api")
	if err != nil || !slices.Equal(methods, []string{"merge", "rebase"}) {
		t.Fatalf("methods = %v, %v", methods, err)
	}
	methods, err = reply(t, "GET", "/repos/acme/api", 200, `{"id":101}`, nil).MergeMethods(context.Background(), "token", "acme", "api")
	if err != nil || !slices.Equal(methods, []string{"merge", "squash", "rebase"}) {
		t.Fatalf("methods without settings = %v, %v", methods, err)
	}
}

func TestDeleteBranchRef(t *testing.T) {
	for status, want := range map[int]error{204: nil, 422: apperr.ProviderRejected, 403: apperr.ProviderDenied, 404: apperr.ProviderNotFound, 500: apperr.ProviderUnavailable} {
		err := reply(t, "DELETE", "/repos/acme/api/git/refs/heads/feature/x", status, "", nil).DeleteBranchRef(context.Background(), "token", "acme", "api", "feature/x")
		if !errors.Is(err, want) {
			t.Fatalf("%d = %v, want %v", status, err, want)
		}
	}
}

func TestContainsCommit(t *testing.T) {
	base := strings.Repeat("a", 40)
	contains := func(status int, body string) (bool, error) {
		return reply(t, "GET", "/repos/acme/api/compare/"+base+"..."+headSHA, status, body, nil).ContainsCommit(context.Background(), "token", "acme", "api", headSHA, base)
	}
	for state, want := range map[string]bool{"ahead": true, "identical": true, "behind": false, "diverged": false} {
		if got, err := contains(200, `{"status":"`+state+`"}`); err != nil || got != want {
			t.Errorf("%s = %t, %v", state, got, err)
		}
	}
	if got, err := contains(404, ""); err != nil || got {
		t.Errorf("a missing commit = %t, %v", got, err)
	}
	for status, body := range map[int]string{200: `{}`, 500: ""} {
		if _, err := contains(status, body); !errors.Is(err, apperr.ProviderUnavailable) {
			t.Errorf("%d = %v", status, err)
		}
	}
}

func TestCommitExists(t *testing.T) {
	for status, want := range map[int]bool{200: true, 404: false} {
		got, err := reply(t, "GET", "/repos/acme/api/git/commits/"+headSHA, status, `{"sha":"`+headSHA+`"}`, nil).CommitExists(context.Background(), "token", "acme", "api", headSHA)
		if err != nil || got != want {
			t.Fatalf("%d = %t, %v", status, got, err)
		}
	}
	if _, err := reply(t, "GET", "/repos/acme/api/git/commits/"+headSHA, 500, "", nil).CommitExists(context.Background(), "token", "acme", "api", headSHA); !errors.Is(err, apperr.ProviderUnavailable) {
		t.Fatal(err)
	}
}

func TestBranchProtected(t *testing.T) {
	for body, want := range map[string]bool{`{"name":"feature/x","protected":true}`: true, `{"name":"feature/x","protected":false}`: false} {
		got, err := reply(t, "GET", "/repos/acme/api/branches/feature/x", 200, body, nil).BranchProtected(context.Background(), "token", "acme", "api", "feature/x")
		if err != nil || got != want {
			t.Fatalf("%s = %t, %v", body, got, err)
		}
	}
	if _, err := reply(t, "GET", "/repos/acme/api/branches/feature/x", 404, "", nil).BranchProtected(context.Background(), "token", "acme", "api", "feature/x"); err == nil {
		t.Fatal("an unreadable branch was reported as not protected")
	}
}

func TestBranchRuleState(t *testing.T) {
	const branchPath, rulesPath = "/repos/acme/api/branches/release/next", "/repos/acme/api/rules/branches/release/next"
	for name, test := range map[string]struct {
		branchStatus, rulesStatus int
		protected                 bool
		rules, want               string
		failed                    bool
		requests                  int
	}{
		"missing":             {branchStatus: 404, want: "missing", requests: 1},
		"branch protection":   {branchStatus: 200, protected: true, want: "present", requests: 1},
		"ruleset":             {branchStatus: 200, rulesStatus: 200, rules: `[{"type":"deletion","ruleset_source_type":"Repository","ruleset_source":"acme/api","ruleset_id":1}]`, want: "present", requests: 2},
		"no rule":             {branchStatus: 200, rulesStatus: 200, rules: `[]`, want: "none", requests: 2},
		"unreadable branch":   {branchStatus: 500, failed: true, requests: 1},
		"unreadable rulesets": {branchStatus: 200, rulesStatus: 500, failed: true, requests: 2},
	} {
		t.Run(name, func(t *testing.T) {
			requests := 0
			api := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
				requests++
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case branchPath:
					w.WriteHeader(test.branchStatus)
					fmt.Fprintf(w, `{"name":"release/next","protected":%t}`, test.protected)
				case rulesPath:
					w.WriteHeader(test.rulesStatus)
					io.WriteString(w, test.rules)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
				}
			})
			got, err := api.BranchRuleState(context.Background(), "token", "acme", "api", "release/next")
			if got != test.want || (err != nil) != test.failed || requests != test.requests {
				t.Fatalf("state = %q, %v after %d requests", got, err, requests)
			}
		})
	}
}

func TestBranchesAsksOnlyForProtected(t *testing.T) {
	for protected, want := range map[bool]string{true: "true", false: ""} {
		branches, _, err := reply(t, "GET", "/repos/acme/api/branches", 200, `[{"name":"main","protected":true,"commit":{"sha":"a1"}}]`, func(r *http.Request) {
			if got := r.URL.Query().Get("protected"); got != want {
				t.Errorf("protected = %q, want %q", got, want)
			}
		}).Branches(context.Background(), "token", "acme", "api", 1, protected)
		if err != nil || len(branches) != 1 || !branches[0].Protected {
			t.Fatalf("branches = %+v, %v", branches, err)
		}
	}
}

func TestBranchInUse(t *testing.T) {
	fork := pullJSON(`{"head":{"ref":"feature/x","sha":"` + headSHA + `","repo":{"id":202}}}`)
	for name, test := range map[string]struct {
		base, head string
		status     int
		more       bool
		used       bool
		want       error
	}{
		"unused":              {"[]", "[]", 200, false, false, nil},
		"base":                {"[" + pullJSON(`{"base":{"ref":"feature/x"}}`) + "]", "[]", 200, false, true, nil},
		"base of a fork":      {"[" + pullJSON(`{"base":{"ref":"feature/x","repo":{"id":101}},"head":{"ref":"y","sha":"`+headSHA+`","repo":{"id":202}}}`) + "]", "[]", 200, false, true, nil},
		"head":                {"[]", "[" + pullJSON("") + "]", 200, false, true, nil},
		"head of a fork":      {"[]", "[" + fork + "]", 200, false, false, nil},
		"head of a lost fork": {"[]", "[" + pullJSON(`{"head":{"ref":"feature/x","sha":"`+headSHA+`","repo":null}}`) + "]", 200, false, false, nil},
		"head behind a fork":  {"[]", "[" + fork + "," + pullJSON("") + "]", 200, true, true, nil},
		"too many fork heads": {"[]", "[" + fork + "]", 200, true, false, apperr.ProviderUnavailable},
		"unreadable":          {"[]", "[]", 500, false, false, apperr.ProviderUnavailable},
	} {
		api := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
			query := r.URL.Query()
			if r.URL.Path != "/repos/acme/api/pulls" || query.Get("state") != "open" {
				t.Errorf("%s: request = %s", name, r.URL)
			}
			if query.Get("base") == "feature/x" {
				io.WriteString(w, test.base)
				return
			}
			if query.Get("head") != "acme:feature/x" {
				t.Errorf("%s: request = %s", name, r.URL)
			}
			if test.more {
				w.Header().Set("Link", `<https://api.github.com/repos/acme/api/pulls?page=2>; rel="next"`)
			}
			w.WriteHeader(test.status)
			io.WriteString(w, test.head)
		})
		used, err := api.BranchInUse(context.Background(), "token", "acme", "api", "feature/x")
		if used != test.used || !errors.Is(err, test.want) {
			t.Fatalf("%s = %v, %v", name, used, err)
		}
	}
}

func TestHasCommits(t *testing.T) {
	has := func(status int, body string) (bool, error) {
		return reply(t, "GET", "/repos/acme/api/compare/main...feature/x", status, body, nil).HasCommits(context.Background(), "token", "acme", "api", "main", "feature/x")
	}
	for body, want := range map[string]bool{`{"ahead_by":2}`: true, `{"ahead_by":1,"behind_by":4}`: true, `{"ahead_by":0,"behind_by":3}`: false} {
		if got, err := has(200, body); err != nil || got != want {
			t.Errorf("%s = %t, %v", body, got, err)
		}
	}
	// A missing count is no evidence that the branch is empty.
	if _, err := has(200, `{}`); !errors.Is(err, apperr.ProviderUnavailable) {
		t.Errorf("without a count = %v", err)
	}
	if _, err := has(404, `{}`); !errors.Is(err, apperr.ProviderNotFound) {
		t.Errorf("without the branch = %v", err)
	}
}
