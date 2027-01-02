//go:build integration

package database

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"refline/backend/internal/activity"
	"refline/backend/internal/auth"
	"refline/backend/internal/branch"
	"refline/backend/internal/branchrule"
	"refline/backend/internal/health"
	"refline/backend/internal/member"
	"refline/backend/internal/middleware"
	"refline/backend/internal/notify"
	"refline/backend/internal/repository"
	"refline/backend/internal/settle"
	"refline/backend/internal/task"
	"refline/backend/internal/webhook"
	"refline/backend/internal/workspace"
	"refline/backend/migrations"
)

// Only the OAuth redirect URL differs from the existing fixture. The browser
// proxy validates the real GitHub URL, and the test never follows that redirect.
type domainGitHub struct{ *fakeGitHub }

type domainBranchRefs struct{ *fixtureBranchRefs }

func (f domainBranchRefs) CreateBranchRef(ctx context.Context, token, owner, repo, name, sha string) (string, error) {
	if name == "fix/REF-002-login" {
		f.mu.Lock()
		f.loseResponse = true
		f.mu.Unlock()
	}
	return f.fixtureBranchRefs.CreateBranchRef(ctx, token, owner, repo, name, sha)
}

// domainPullRequests has the commits of a pull request pushed to its branch before it opens, as on GitHub.
type domainPullRequests struct{ *fixturePullRequests }

func (f domainPullRequests) CreatePullRequest(ctx context.Context, token, owner, repo, head, base, title, body string) (repository.PullRequest, error) {
	f.mu.Lock()
	f.refs[owner+"/"+repo+"/"+head] = headSHA
	f.mu.Unlock()
	return f.fixturePullRequests.CreatePullRequest(ctx, token, owner, repo, head, base, title, body)
}

// HasCommits reports a commit other than the one at which every branch is created.
func (f domainPullRequests) HasCommits(_ context.Context, _, _, _, _, sha string) (bool, error) {
	return sha != refSHA, nil
}

func (f domainGitHub) AuthorizeURL(state, verifier string) string {
	return "https://github.com/login/oauth/authorize?state=" + url.QueryEscape(state) + "&code_challenge_method=S256"
}

// Go owns each server process directly. Cancellation of the scenario cannot
// bypass cleanup by killing a parent Node process before its finally block.
func startDomainProcess(t *testing.T, parent context.Context, executable, dir string, env []string, args ...string) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(parent)
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir, cmd.Env = dir, env
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	return func() {
		cancel()
		_ = cmd.Wait()
	}
}

func TestDomainProcessTimeout(t *testing.T) {
	node := os.Getenv("REFLINE_E2E_NODE")
	if node == "" {
		t.Skip("run tests/domain-e2e.ps1 for fixture process validation")
	}
	ready := filepath.Join(t.TempDir(), "port")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stop := startDomainProcess(t, ctx, node, "", nil, "-e", `require('node:net').createServer().listen(0,'127.0.0.1',function(){require('node:fs').writeFileSync(process.argv[1],String(this.address().port))})`, ready)
	var port []byte
	for ctx.Err() == nil {
		port, _ = os.ReadFile(ready)
		if len(port) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	<-ctx.Done()
	stop()
	if len(port) == 0 {
		t.Fatal("fixture listener did not start before timeout")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:"+string(port))
	if err != nil {
		t.Fatal("timed-out process retained its listener")
	}
	listener.Close()
}

func TestFullStackDomainDisposable(t *testing.T) {
	dsn := os.Getenv("REFLINE_DOMAIN_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("run tests/domain-e2e.ps1 for full-stack validation")
	}
	parsed, err := url.Parse(dsn)
	if err != nil || parsed.Hostname() != "127.0.0.1" || parsed.Port() != fixtureDatabasePort(t) || !strings.HasPrefix(parsed.Path, "/refline_test_domain_") {
		t.Fatal("domain E2E requires a disposable local Refline database")
	}
	frontendPort := os.Getenv("REFLINE_DOMAIN_FRONTEND_PORT")
	node, chrome := os.Getenv("REFLINE_E2E_NODE"), os.Getenv("REFLINE_E2E_CHROME")
	if frontendPort == "" || node == "" || chrome == "" {
		t.Fatal("domain E2E requires a fixture frontend port, Node and Chrome executables")
	}
	origin := "http://127.0.0.1:" + frontendPort
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("open fixture")
	}
	defer db.Close()
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('public.goose_db_version') IS NOT NULL").Scan(&exists); err != nil || exists {
		t.Fatal("domain E2E requires a fresh database")
	}
	migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal("fixture pool")
	}
	defer pool.Close()
	github := domainGitHub{&fakeGitHub{
		users: map[string]int64{"owner": 1, "dev": 2, "viewer": 3, "outsider": 4, "browserdev": 5}, tokens: map[string]int64{}, nextID: 500,
		repos:   map[int64]*fakeRepo{101: {owner: "acme", name: "api", organization: true, installation: 11, access: map[int64]repository.Permission{1: repository.Admin, 2: repository.Push, 3: repository.Pull, 5: repository.Push}, invitations: map[int64]int64{}}, 102: {owner: "acme", name: "web", organization: true, installation: 11, access: map[int64]repository.Permission{1: repository.Admin, 2: repository.Pull}, invitations: map[int64]int64{}}},
		guarded: []string{"fix/006-guarded"},
	}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	key := make([]byte, 32)
	cipher, err := auth.NewTokenCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	service := auth.NewService(pool, github, key, origin, cipher)
	sharedLimit := middleware.NewSharedLimit(pool)
	handler := auth.NewHandler(service, false, logger).WithSharedLimit(sharedLimit)
	router := health.NewRouter(pool, logger)
	handler.Register(router)

	repositories := repository.NewService(pool, github, service, "refline-test", logger)
	membership := repositories.RequireGitHubMembership(handler.Require)
	workspace.NewService(pool, logger).RegisterReadAndUpdate(router, membership)
	repositories.Register(router, membership)
	repositories.RegisterManagedCreation(router, membership)
	member.NewService(pool, github, service, logger).WithSharedLimit(sharedLimit).WithWorkspaceForget(repositories.ForgetWorkspace).Register(router, membership)
	task.NewService(pool, repositories, logger).Register(router, membership)
	branch.NewService(pool, repositories, &fixtureNamingProvider{}, "LLM-Model", 4, logger).Register(router, membership)
	refs := domainBranchRefs{&fixtureBranchRefs{refs: map[string]string{}, loseResponse: true}}
	branch.NewCreationService(pool, repositories, refs, logger).WithSharedLimit(sharedLimit).Register(router, membership)
	clean := true
	pulls := &fixturePullRequests{fixtureBranchRefs: refs.fixtureBranchRefs, pulls: map[int64]*repository.PullRequest{}, ahead: 1, mergeable: &clean, methods: []string{"merge", "squash"},
		checks: repository.Checks{State: "passed", Total: 1, Items: []repository.Check{{Name: "build", State: "passed"}}}}
	chat := &fixtureChat{status: http.StatusNoContent}
	notifications := notify.NewService(pool, cipher, notify.NewSender(chat), logger).WithSharedLimit(sharedLimit)
	notifications.Register(router, membership)
	branchrule.NewService(pool, repositories, fixtureRuleStates{"main": "none", "develop": "present"}, logger).Register(router, membership)
	merges := branch.NewMergeService(pool, repositories, domainPullRequests{pulls}, logger).WithSharedLimit(sharedLimit).WithNotifications(notifications)
	settler := settle.NewService(pool, repositories, domainPullRequests{pulls}, logger).WithCommits(domainPullRequests{pulls}, merges)
	settler.Register(router, membership)
	merges.WithSettler(settler).Register(router, membership)
	activity.NewService(pool, repositories, logger).Register(router, membership)
	webhook.NewHandler(pool, []byte(strings.Repeat("w", 32)), logger).WithNotifications(notifications).WithSettler(settler).Register(router)
	server := httptest.NewServer(router)
	defer server.Close()
	// Loopback-only fixture hook. A workspace can no longer be created without GitHub, so this restores the
	// pre-opt-in state of a connected workspace: manual membership plus one member GitHub does not know.
	// The other hooks set what GitHub reports about conflicts, unmerged commits, pushes and CI.
	legacy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/mergeable" {
			mergeable := r.URL.Query().Get("value") == "true"
			pulls.lock.Lock()
			pulls.mergeable = &mergeable
			pulls.lock.Unlock()
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/ahead" {
			pulls.lock.Lock()
			pulls.ahead = 1
			if r.URL.Query().Get("value") == "0" {
				pulls.ahead = 0
			}
			pulls.lock.Unlock()
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/push" {
			refs.mu.Lock()
			refs.refs["acme/api/"+r.URL.Query().Get("branch")] = mergeSHA
			refs.mu.Unlock()
			// GitHub reports the push with a signed event. Its time has whole seconds, so this one is after every merge.
			body := fmt.Sprintf(`{"ref":"refs/heads/%s","after":"%s","deleted":false,"commits":[{"distinct":true}],"installation":{"id":11},"repository":{"id":101,"pushed_at":%d}}`,
				r.URL.Query().Get("branch"), mergeSHA, time.Now().Add(time.Second).Unix())
			mac := hmac.New(sha256.New, []byte(strings.Repeat("w", 32)))
			mac.Write([]byte(body))
			event := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/github", strings.NewReader(body))
			event.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
			event.Header.Set("X-GitHub-Event", "push")
			event.Header.Set("X-GitHub-Delivery", uuid.NewString())
			answer := httptest.NewRecorder()
			router.ServeHTTP(answer, event)
			if answer.Code != http.StatusAccepted {
				http.Error(w, "fixture failed", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/checks" {
			link, actions, vercel := "https://github.com/acme/api/runs/1", "github_actions", "vercel"
			state := r.URL.Query().Get("state")
			pulls.lock.Lock()
			pulls.checks = repository.Checks{State: state, Total: 2, Items: []repository.Check{{Name: "lint", State: state, URL: &link, Provider: &actions}, {Name: "build", State: "passed", Provider: &vercel}}}
			pulls.lock.Unlock()
			// Stands for the time between two checks, so the next open board reads the new state.
			if _, err := pool.Exec(r.Context(), "UPDATE pull_requests SET merge_checks_at=now()-interval '1 hour' WHERE merge_checks_at IS NOT NULL"); err != nil {
				http.Error(w, "fixture failed", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		workspaceID, err := uuid.Parse(r.URL.Query().Get("workspace"))
		extra, extraErr := uuid.Parse(r.URL.Query().Get("member"))
		if r.Method != http.MethodPost || r.URL.Path != "/legacy-workspace" || err != nil || extraErr != nil {
			http.NotFound(w, r)
			return
		}
		if _, err := pool.Exec(r.Context(), "DELETE FROM github_managed_workspaces WHERE workspace_id=$1", workspaceID); err != nil {
			http.Error(w, "fixture failed", http.StatusInternalServerError)
			return
		}
		if _, err := pool.Exec(r.Context(), "INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,'member') ON CONFLICT DO NOTHING", workspaceID, extra); err != nil {
			http.Error(w, "fixture failed", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer legacy.Close()
	stopNext := startDomainProcess(t, ctx, node, "../../../frontend", append(os.Environ(), "APP_ORIGIN="+origin, "API_INTERNAL_URL="+server.URL, "NEXT_TELEMETRY_DISABLED=1"), "node_modules/next/dist/bin/next", "start", "--hostname", "127.0.0.1", "--port", frontendPort)
	defer stopNext()
	profile := t.TempDir()
	stopChrome := startDomainProcess(t, ctx, chrome, "", nil, "--headless", "--disable-background-networking", "--disable-extensions", "--no-first-run", "--user-data-dir="+profile, "--remote-debugging-port=0", "--remote-debugging-address=127.0.0.1", "about:blank")
	defer stopChrome()
	cmd := exec.CommandContext(ctx, node, "../../../tests/domain-e2e.mjs", server.URL, origin, profile, legacy.URL)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("full-stack domain fixture failed: %v", err)
	}
	refs.mu.Lock()
	defer refs.mu.Unlock()
	if refs.calls != 12 {
		t.Fatalf("provider create calls = %d, want 12", refs.calls)
	}
	if pulls.creates != 3 || pulls.merges != 3 || pulls.deletes != 7 {
		t.Fatalf("provider calls = %d pull requests created, %d merged, %d branches deleted, want 3, 3 and 7", pulls.creates, pulls.merges, pulls.deletes)
	}
	// A test and a merge from the HTTP scenario, then a test from the browser.
	messages := chat.sent()
	if len(messages) != 3 || !strings.Contains(messages[0], "test message") || !strings.HasPrefix(messages[1], "Merged: ") || !strings.Contains(messages[2], "test message") {
		t.Fatalf("chat messages = %q", messages)
	}
}
