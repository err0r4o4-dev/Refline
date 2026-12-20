//go:build integration

package database

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"refline/backend/internal/activity"
	"refline/backend/internal/auth"
	"refline/backend/internal/branch"
	"refline/backend/internal/health"
	"refline/backend/internal/member"
	"refline/backend/internal/repository"
	"refline/backend/internal/task"
	"refline/backend/internal/webhook"
	"refline/backend/internal/workspace"
	"refline/backend/migrations"
)

// Only the OAuth redirect URL differs from the existing fixture. The browser
// proxy validates the real GitHub URL, and the test never follows that redirect.
type domainGitHub struct{ *fakeGitHub }

func (f domainGitHub) AuthorizeURL(state, verifier string) string {
	return "https://github.com/login/oauth/authorize?state=" + url.QueryEscape(state) + "&code_challenge_method=S256"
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
	if frontendPort == "" || os.Getenv("REFLINE_E2E_NODE") == "" {
		t.Fatal("domain E2E requires a fixture frontend port and Node executable")
	}
	origin := "http://127.0.0.1:" + frontendPort
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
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
		users: map[string]int64{"owner": 1, "dev": 2, "viewer": 3, "outsider": 4}, tokens: map[string]int64{}, nextID: 500,
		repos: map[int64]*fakeRepo{101: {owner: "acme", name: "api", organization: true, installation: 11, access: map[int64]repository.Permission{1: repository.Admin}, invitations: map[int64]int64{}}},
	}}
	// Simulate the invited user accepting GitHub's invitation. Refline must
	// still independently verify the resulting provider permission on accept.
	github.onInvite = func() {
		github.set(func() {
			for _, user := range github.repos[101].invitations {
				permission := repository.Pull
				if user == 2 {
					permission = repository.Push
				}
				github.repos[101].access[user] = permission
			}
		})
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	key := make([]byte, 32)
	cipher, err := auth.NewTokenCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	service := auth.NewService(pool, github, key, origin, cipher)
	handler := auth.NewHandler(service, false, logger)
	router := health.NewRouter(pool, logger)
	handler.Register(router)
	workspace.NewService(pool, logger).Register(router, handler.Require)
	repositories := repository.NewService(pool, github, service, "refline-test", logger)
	repositories.Register(router, handler.Require)
	member.NewService(pool, github, service, logger).Register(router, handler.Require)
	task.NewService(pool, repositories, logger).Register(router, handler.Require)
	branch.NewService(pool, repositories, &fixtureNamingProvider{}, "LLM-Model", 4, logger).Register(router, handler.Require)
	refs := &fixtureBranchRefs{refs: map[string]string{}, loseResponse: true}
	branch.NewCreationService(pool, repositories, refs, logger).Register(router, handler.Require)
	activity.NewService(pool, repositories, logger).Register(router, handler.Require)
	webhook.NewHandler(pool, []byte(strings.Repeat("w", 32)), logger).Register(router)
	server := httptest.NewServer(router)
	defer server.Close()
	cmd := exec.CommandContext(ctx, os.Getenv("REFLINE_E2E_NODE"), "../../../tests/domain-e2e.mjs", server.URL, origin)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("full-stack domain fixture failed: %v", err)
	}
	refs.mu.Lock()
	defer refs.mu.Unlock()
	if refs.calls != 2 {
		t.Fatalf("provider create calls = %d, want 2", refs.calls)
	}
}
