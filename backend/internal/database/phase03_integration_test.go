//go:build integration

package database

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
	"refline/backend/internal/activity"
	"refline/backend/internal/auth"
	"refline/backend/internal/branch"
	"refline/backend/internal/health"
	"refline/backend/internal/member"
	"refline/backend/internal/middleware"
	"refline/backend/internal/notify"
	"refline/backend/internal/repository"
	"refline/backend/internal/settle"
	"refline/backend/internal/task"
	"refline/backend/internal/workspace"
	"refline/backend/migrations"
)

type fakeOAuth struct{ exchanges atomic.Int32 }

func (f *fakeOAuth) AuthorizeURL(state, verifier string) string {
	return "https://fake.invalid/authorize?state=" + url.QueryEscape(state)
}

func (f *fakeOAuth) Exchange(_ context.Context, code, verifier string) (auth.Identity, error) {
	f.exchanges.Add(1)
	if len(verifier) != 43 {
		return auth.Identity{}, errors.New("invalid verifier")
	}
	switch code {
	case "first":
		return auth.Identity{GitHubID: 1001, Username: "first", Token: auth.Token{Access: "first-token"}}, nil
	case "second":
		return auth.Identity{GitHubID: 1002, Username: "second", Token: auth.Token{Access: "second-token"}}, nil
	default:
		return auth.Identity{}, errors.New("provider failed")
	}
}

func (f *fakeOAuth) Refresh(context.Context, string) (auth.Token, error) {
	return auth.Token{}, errors.New("unexpected refresh")
}

func violates(err error, code, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && pgErr.ConstraintName == constraint
}

func TestAuthWorkspaceDisposable(t *testing.T) {
	dsn := os.Getenv("REFLINE_AUTH_TEST_DATABASE_URL")
	parsed, err := url.Parse(dsn)
	if err != nil || parsed.Hostname() != "127.0.0.1" || parsed.Port() != fixtureDatabasePort(t) || !strings.HasPrefix(parsed.Path, "/refline_test_auth_") {
		t.Fatal("auth integration requires a disposable local Refline test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("open fixture failed")
	}
	defer db.Close()
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('public.users') IS NOT NULL OR to_regclass('public.goose_db_version') IS NOT NULL").Scan(&exists); err != nil || exists {
		t.Fatal("auth integration database must be fresh")
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		t.Fatal("migration provider failed")
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("schema up failed: %T", err)
	}
	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatal("schema down failed")
	}
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('public.users') IS NOT NULL").Scan(&exists); err != nil || exists {
		t.Fatal("schema rollback incomplete")
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal("schema reapply failed")
	}
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal("pool unavailable")
	}
	defer pool.Close()
	t.Run("shared request limits", func(t *testing.T) {
		limits := []*middleware.SharedLimit{middleware.NewSharedLimit(pool), middleware.NewSharedLimit(pool)}
		subject := uuid.New()
		var group sync.WaitGroup
		var allowed, rejected atomic.Int32
		for i := range 12 {
			group.Go(func() {
				err := limits[i%2].Check(ctx, "branch_create", subject, 2)
				switch {
				case err == nil:
					allowed.Add(1)
				case errors.Is(err, middleware.ErrRateLimited):
					rejected.Add(1)
				default:
					t.Errorf("shared rate limit failed: %T", err)
				}
			})
		}
		group.Wait()
		// Allow a wall-clock minute boundary while still proving each window is bounded.
		if allowed.Load() < 2 || rejected.Load() == 0 || allowed.Load()+rejected.Load() != 12 {
			t.Fatal("independent instances failed to enforce shared rate limit")
		}
		var maxCount int
		if err := pool.QueryRow(ctx, "SELECT max(request_count) FROM request_rate_limits WHERE scope='branch_create' AND subject=$1", subject).Scan(&maxCount); err != nil || maxCount != 2 {
			t.Fatal("database limit exceeded")
		}
		if err := limits[1].Check(ctx, "branch_create", uuid.New(), 2); err != nil {
			t.Fatal("other actor was limited")
		}
		if err := limits[1].Check(ctx, "invitation_create", subject, 2); err != nil {
			t.Fatal("independent operation was limited")
		}
	})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	fake := &fakeOAuth{}
	cipher, err := auth.NewTokenCipher(make([]byte, 32))
	if err != nil {
		t.Fatal("token cipher failed")
	}
	service := auth.NewService(pool, fake, make([]byte, 32), "http://localhost:3100", cipher)
	handler := auth.NewHandler(service, false, logger)
	workspaces := workspace.NewService(pool, logger)
	router := health.NewRouter(pool, logger)
	handler.Register(router)
	workspaces.Register(router, handler.Require)
	request := func(method, path, body string, cookie *http.Cookie, csrf, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if csrf != "" {
			r.Header.Set("X-CSRF-Token", csrf)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	assertStatus := func(w *httptest.ResponseRecorder, want int) {
		t.Helper()
		if w.Code != want {
			t.Fatalf("HTTP status %d, expected %d", w.Code, want)
		}
	}
	const origin = "http://localhost:3100"
	assertStatus(request("GET", "/api/v1/me", "", nil, "", ""), 401)
	assertStatus(request("GET", "/api/v1/workspaces", "", nil, "", ""), 401)
	assertLoginError := func(w *httptest.ResponseRecorder, code string) {
		t.Helper()
		assertStatus(w, 302)
		if got := w.Header().Get("Location"); got != "/login?error="+code {
			t.Fatalf("callback location %q, expected error %q", got, code)
		}
		for _, cookie := range w.Result().Cookies() {
			if cookie.Name == "refline_session" {
				t.Fatal("failed callback changed the session cookie")
			}
		}
	}
	login := func(code string, previous *http.Cookie) (*http.Cookie, auth.Profile) {
		t.Helper()
		begin := request("GET", "/api/v1/auth/github", "", nil, "", "")
		assertStatus(begin, 302)
		location, err := url.Parse(begin.Header().Get("Location"))
		if err != nil {
			t.Fatal("invalid provider redirect")
		}
		state := location.Query().Get("state")
		browser := begin.Result().Cookies()[0]
		wrong := request("GET", "/api/v1/auth/github/callback?code="+code+"&state="+state, "", nil, "", "")
		assertLoginError(wrong, "oauth_expired")
		before := fake.exchanges.Load()
		assertLoginError(request("GET", "/api/v1/auth/github/callback?code="+code+"&state="+strings.Repeat("A", 43), "", browser, "", ""), "oauth_expired")
		if fake.exchanges.Load() != before {
			t.Fatal("invalid state reached OAuth provider")
		}
		r := httptest.NewRequest("GET", "/api/v1/auth/github/callback?code="+code+"&state="+state, nil)
		r.AddCookie(browser)
		if previous != nil {
			r.AddCookie(previous)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		assertStatus(w, 302)
		if fake.exchanges.Load() != before+1 {
			t.Fatal("OAuth exchange count mismatch")
		}
		var session *http.Cookie
		for _, cookie := range w.Result().Cookies() {
			if cookie.Name == "refline_session" {
				session = cookie
			}
		}
		if session == nil || !session.HttpOnly || session.SameSite != http.SameSiteLaxMode || session.MaxAge != int(auth.SessionLifetime.Seconds()) {
			t.Fatal("session cookie attributes invalid")
		}
		assertLoginError(request("GET", "/api/v1/auth/github/callback?code="+code+"&state="+state, "", browser, "", ""), "oauth_expired")
		if fake.exchanges.Load() != before+1 {
			t.Fatal("replayed state reached OAuth provider")
		}
		me := request("GET", "/api/v1/me", "", session, "", "")
		assertStatus(me, 200)
		var profile auth.Profile
		if json.Unmarshal(me.Body.Bytes(), &profile) != nil || profile.User.ID.Version() != 7 || profile.CSRFToken == "" {
			t.Fatal("invalid authenticated profile")
		}
		return session, profile
	}
	first, actor := login("first", nil)
	stateURL, browserToken, err := service.Begin(ctx, "/workspaces")
	if err != nil {
		t.Fatal("concurrent state fixture failed")
	}
	stateLocation, err := url.Parse(stateURL)
	if err != nil {
		t.Fatal("invalid state URL")
	}
	state := stateLocation.Query().Get("state")
	var group sync.WaitGroup
	results := make(chan error, 2)
	before := fake.exchanges.Load()
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			_, _, err := service.Complete(ctx, state, browserToken, "first", "")
			results <- err
		}()
	}
	group.Wait()
	close(results)
	successes := 0
	for result := range results {
		if result == nil {
			successes++
		} else if !errors.Is(result, auth.ErrUnauthenticated) {
			t.Fatal("unexpected concurrent login failure")
		}
	}
	if successes != 1 || fake.exchanges.Load() != before+1 {
		t.Fatal("OAuth state was consumed more than once")
	}
	rotated, actorAgain := login("first", first)
	if actor.User.ID != actorAgain.User.ID || first.Value == rotated.Value {
		t.Fatal("session rotation failed")
	}
	assertStatus(request("GET", "/api/v1/me", "", first, "", ""), 401)
	second, other := login("second", nil)
	assertStatus(request("POST", "/api/v1/workspaces", `{"name":"One","slug":"one"}`, rotated, "", origin), 403)
	assertStatus(request("POST", "/api/v1/workspaces", `{"name":"One","slug":"one"}`, rotated, actorAgain.CSRFToken, "https://other.invalid"), 403)
	created := request("POST", "/api/v1/workspaces", `{"name":"One","slug":"one"}`, rotated, actorAgain.CSRFToken, origin)
	assertStatus(created, 201)
	var space workspace.Workspace
	if json.Unmarshal(created.Body.Bytes(), &space) != nil || space.Role != "owner" || space.ID.Version() != 7 {
		t.Fatal("workspace creation invalid")
	}
	path := "/api/v1/workspaces/" + space.ID.String()
	assertStatus(request("GET", path, "", second, "", ""), 404)
	assertStatus(request("PATCH", path, `{"name":"cross tenant"}`, second, other.CSRFToken, origin), 404)
	list := request("GET", "/api/v1/workspaces", "", second, "", "")
	assertStatus(list, 200)
	var page workspace.Page
	if json.Unmarshal(list.Body.Bytes(), &page) != nil || len(page.Items) != 0 {
		t.Fatal("tenant workspace list leaked")
	}
	t.Run("workspace requests are limited per user", func(t *testing.T) {
		router := health.NewRouter(pool, logger)
		workspace.NewService(pool, logger).RegisterReadAndUpdate(router, handler.Require)
		call := func(path string, session *http.Cookie) int {
			r := httptest.NewRequest("GET", path, nil)
			r.AddCookie(session)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			return w.Code
		}
		limited := 0
		// More than two full windows, because the minute can change during the loop.
		for range 250 {
			if call("/api/v1/workspaces", second) == 429 {
				limited++
			}
		}
		if limited == 0 || call("/api/v1/workspaces", rotated) != 200 {
			t.Fatalf("limited %d requests, or limited another user", limited)
		}
	})
	t.Run("each request counts once and only after the CSRF check", func(t *testing.T) {
		// The invalid ID or body ends each request in the handler, so a second count there would show too.
		for _, target := range []struct {
			method, path string
			max          int
		}{
			{"GET", "workspaces/x", 120}, {"POST", "workspaces", 120}, {"GET", "repositories/x", 120}, {"GET", "tasks/x", 120},
			{"GET", "workspaces/x/members", 120}, {"GET", "workspaces/x/notifications", 120}, {"GET", "workspaces/x/activity", 120},
			{"POST", "tasks/x/branch-suggestions", 30}, {"POST", "workspaces/x/merge-checks", 30},
			{"GET", "branches/x", 120}, {"GET", "branches/x/merge", 120},
		} {
			router := health.NewRouter(pool, logger)
			repositories := repository.NewService(pool, nil, service, "refline-test", logger)
			workspace.NewService(pool, logger).RegisterReadAndUpdate(router, handler.Require)
			repositories.Register(router, handler.Require)
			repositories.RegisterManagedCreation(router, handler.Require)
			task.NewService(pool, repositories, logger).Register(router, handler.Require)
			branch.NewService(pool, repositories, nil, "", 0, logger).Register(router, handler.Require)
			branch.NewCreationService(pool, repositories, nil, logger).Register(router, handler.Require)
			branch.NewMergeService(pool, repositories, nil, logger).Register(router, handler.Require)
			notify.NewService(pool, cipher, nil, logger).Register(router, handler.Require)
			settle.NewService(pool, repositories, nil, logger).Register(router, handler.Require)
			member.NewService(pool, nil, service, logger).Register(router, handler.Require)
			activity.NewService(pool, repositories, logger).Register(router, handler.Require)
			send := func(csrf string) int {
				r := httptest.NewRequest(target.method, "/api/v1/"+target.path, nil)
				r.AddCookie(second)
				r.Header.Set("X-CSRF-Token", csrf)
				r.Header.Set("Origin", origin)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, r)
				return w.Code
			}
			if target.method != "GET" {
				for range target.max + 5 {
					if code := send("invalid"); code != 403 {
						t.Fatalf("%s %s with an invalid CSRF token: %d", target.method, target.path, code)
					}
				}
			}
			statuses := map[int]int{}
			for range target.max + 5 {
				statuses[send(other.CSRFToken)]++
			}
			if statuses[400] != target.max || statuses[429] != 5 {
				t.Errorf("%s %s: statuses %v, want %d requests within the limit", target.method, target.path, statuses, target.max)
			}
		}
	})
	assertStatus(request("POST", "/api/v1/workspaces", `{"name":"duplicate","slug":"one"}`, second, other.CSRFToken, origin), 409)
	if _, err := pool.Exec(ctx, "INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,'owner')", space.ID, other.User.ID); !violates(err, "23505", "workspace_one_active_owner") {
		t.Fatal("second owner accepted")
	}
	if _, err := pool.Exec(ctx, "UPDATE workspace_members SET removed_at=now() WHERE workspace_id=$1 AND user_id=$2", space.ID, actor.User.ID); !violates(err, "23514", "workspace_members_check") {
		t.Fatal("owner removal accepted")
	}
	if _, err := pool.Exec(ctx, "UPDATE workspace_members SET role='member' WHERE workspace_id=$1 AND user_id=$2", space.ID, actor.User.ID); !violates(err, "23514", "") {
		t.Fatal("last owner demotion accepted")
	}
	if _, err := pool.Exec(ctx, "INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,'viewer')", space.ID, other.User.ID); err != nil {
		t.Fatal("viewer fixture failed")
	}
	assertStatus(request("GET", path, "", second, "", ""), 200)
	assertStatus(request("PATCH", path, `{"name":"viewer edit"}`, second, other.CSRFToken, origin), 403)
	if _, err := pool.Exec(ctx, "UPDATE workspace_members SET role='admin' WHERE workspace_id=$1 AND user_id=$2", space.ID, other.User.ID); err != nil {
		t.Fatal("admin fixture failed")
	}
	assertStatus(request("PATCH", path, `{"name":"admin edit"}`, second, other.CSRFToken, origin), 200)
	for _, body := range []string{`{"name":"nul\u0000name"}`, `{"name":"   "}`, `{"branch_template":"{slug}"}`, `{"slug":"changed"}`, `{}`} {
		assertStatus(request("PATCH", path, body, second, other.CSRFToken, origin), 400)
	}
	// Saving the same values again changes nothing, so only the creation and the two real changes are recorded.
	assertStatus(request("PATCH", path, `{"name":" admin edit ","branch_template":"{type}/{task_id}-{slug}"}`, second, other.CSRFToken, origin), 200)
	assertStatus(request("PATCH", path, `{"name":"admin edit","branch_template":"{type}/{task_number}-{slug}"}`, second, other.CSRFToken, origin), 200)
	var events string
	if err := pool.QueryRow(ctx, "SELECT string_agg(concat_ws('|', action, actor_id=$2, resource_type, resource_id=workspace_id, outcome, metadata->>'field', metadata->>'from', metadata->>'to'), E'\n' ORDER BY id) FROM activity_logs WHERE workspace_id=$1", space.ID, other.User.ID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if want := "workspace.created|f|workspace|t|success\nworkspace.updated|t|workspace|t|success|name|One|admin edit\nworkspace.updated|t|workspace|t|success|branch_template|{type}/{task_id}-{slug}|{type}/{task_number}-{slug}"; events != want {
		t.Fatalf("workspace activity:\n%s\nwant:\n%s", events, want)
	}
	assertStatus(request("POST", "/api/v1/workspaces", `{"name":"nul\u0000name","slug":"nul"}`, second, other.CSRFToken, origin), 400)
	if _, err := pool.Exec(ctx, "UPDATE workspace_members SET role='member' WHERE workspace_id=$1 AND user_id=$2", space.ID, other.User.ID); err != nil {
		t.Fatal("member fixture failed")
	}
	assertStatus(request("GET", path, "", second, "", ""), 200)
	assertStatus(request("PATCH", path, `{"name":"member edit"}`, second, other.CSRFToken, origin), 403)
	if _, err := pool.Exec(ctx, "UPDATE workspace_members SET removed_at=now() WHERE workspace_id=$1 AND user_id=$2", space.ID, other.User.ID); err != nil {
		t.Fatal("removed member fixture failed")
	}
	assertStatus(request("GET", path, "", second, "", ""), 404)
	assertStatus(request("PATCH", path, `{"name":"removed edit"}`, second, other.CSRFToken, origin), 404)
	list = request("GET", "/api/v1/workspaces", "", second, "", "")
	assertStatus(list, 200)
	page = workspace.Page{}
	if json.Unmarshal(list.Body.Bytes(), &page) != nil || len(page.Items) != 0 {
		t.Fatal("removed member still lists the workspace")
	}
	archiveSpace, err := workspaces.Create(ctx, actor.User.ID, workspace.CreateInput{Name: "Archive fixture", Slug: "archive-fixture"})
	if err != nil {
		t.Fatal(err)
	}
	archivePath := "/api/v1/workspaces/" + archiveSpace.ID.String()
	assertStatus(request("DELETE", archivePath, "", nil, "", ""), 401)
	assertStatus(request("DELETE", archivePath, "", rotated, "", origin), 403)
	assertStatus(request("DELETE", archivePath, "", rotated, actorAgain.CSRFToken, "https://other.invalid"), 403)
	assertStatus(request("DELETE", archivePath, "", second, other.CSRFToken, origin), 404)
	for _, role := range []string{"admin", "member", "viewer"} {
		if _, err := pool.Exec(ctx, "INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,$3) ON CONFLICT(workspace_id,user_id) DO UPDATE SET role=excluded.role", archiveSpace.ID, other.User.ID, role); err != nil {
			t.Fatal(err)
		}
		assertStatus(request("DELETE", archivePath, "", second, other.CSRFToken, origin), 403)
	}
	assertStatus(request("GET", archivePath, "", rotated, "", ""), 200)
	archiveResults := make(chan int, 2)
	for range 2 {
		go func() {
			archiveResults <- request("DELETE", archivePath, "", rotated, actorAgain.CSRFToken, origin).Code
		}()
	}
	firstStatus, secondStatus := <-archiveResults, <-archiveResults
	if !(firstStatus == 204 && secondStatus == 404 || firstStatus == 404 && secondStatus == 204) {
		t.Fatalf("concurrent archive statuses %d, %d", firstStatus, secondStatus)
	}
	assertStatus(request("GET", archivePath, "", rotated, "", ""), 404)
	assertStatus(request("GET", archivePath, "", second, "", ""), 404)
	assertStatus(request("PATCH", archivePath, `{"name":"changed"}`, rotated, actorAgain.CSRFToken, origin), 404)
	var retainedMembers, auditEvents int
	if err := pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM workspace_members WHERE workspace_id=$1), (SELECT count(*) FROM activity_logs WHERE workspace_id=$1 AND action='workspace.archived') FROM workspaces WHERE id=$1 AND archived_at IS NOT NULL", archiveSpace.ID).Scan(&retainedMembers, &auditEvents); err != nil || retainedMembers != 2 || auditEvents != 1 {
		t.Fatalf("archive did not preserve membership and record one activity event: %v", err)
	}
	beginState := func() (string, string) {
		t.Helper()
		location, browser, err := service.Begin(ctx, "/workspaces")
		if err != nil {
			t.Fatal("state fixture failed")
		}
		parsed, err := url.Parse(location)
		if err != nil {
			t.Fatal("invalid state URL")
		}
		return parsed.Query().Get("state"), browser
	}
	expiredState, expiredBrowser := beginState()
	if _, err := pool.Exec(ctx, "UPDATE oauth_states SET expires_at=now()-interval '1 second'"); err != nil {
		t.Fatal("expired state fixture failed")
	}
	before = fake.exchanges.Load()
	if _, _, err := service.Complete(ctx, expiredState, expiredBrowser, "first", ""); !errors.Is(err, auth.ErrUnauthenticated) || fake.exchanges.Load() != before {
		t.Fatal("expired OAuth state was accepted")
	}
	failedState, failedBrowser := beginState()
	if _, session, err := service.Complete(ctx, failedState, failedBrowser, "rejected", ""); !errors.Is(err, auth.ErrProvider) || session != "" {
		t.Fatal("provider failure must not create a session")
	}
	for _, test := range []struct{ query, code string }{{"code=rejected", "oauth_failed"}, {"error=access_denied", "oauth_denied"}} {
		state, browser := beginState()
		cookie := &http.Cookie{Name: "refline_oauth", Value: browser}
		assertLoginError(request("GET", "/api/v1/auth/github/callback?"+test.query+"&state="+state, "", cookie, "", ""), test.code)
	}
	t.Run("sign-in destination", func(t *testing.T) {
		board := "/workspaces/019abc00-0000-7000-8000-000000000002/board"
		destination := board + "?q=%E0%B8%87%E0%B8%B2%E0%B8%99&status=todo"
		begin := func(path string) (string, string) {
			t.Helper()
			location, browser, err := service.Begin(ctx, path)
			if err != nil {
				t.Fatalf("destination was not stored: %v", err)
			}
			parsed, err := url.Parse(location)
			if err != nil || strings.Contains(location, "board") {
				t.Fatal("invalid provider URL, or it reveals the destination")
			}
			return parsed.Query().Get("state"), browser
		}
		state, browser := begin(destination)
		done := request("GET", "/api/v1/auth/github/callback?code=first&state="+state, "", &http.Cookie{Name: "refline_oauth", Value: browser}, "", "")
		if done.Code != 302 || done.Header().Get("Location") != destination {
			t.Fatalf("callback = %d %q", done.Code, done.Header().Get("Location"))
		}
		for _, path := range []string{"https://attacker.invalid", "//attacker.invalid", "/workspaces/019abc00-0000-7000-8000-000000000002/settings", board + "#x", board + "\n", board + "?q=" + strings.Repeat("a", 2048)} {
			_, err := pool.Exec(ctx, "INSERT INTO oauth_states(state_hash,browser_hash,return_path,expires_at) VALUES(sha256($1::text::bytea),sha256($1::text::bytea),$1,now()+interval '1 minute')", path)
			if !violates(err, "23514", "oauth_states_return_path_check") {
				t.Errorf("database accepted %.80q: %v", path, err)
			}
		}
		if _, err := pool.Exec(ctx, "DELETE FROM oauth_states"); err != nil {
			t.Fatal(err)
		}
		begin(destination)
		begin("/workspaces")
		if _, err := provider.DownTo(ctx, 18); err != nil {
			t.Fatalf("migration down failed: %v", err)
		}
		var rows int
		var kept string
		if err := pool.QueryRow(ctx, "SELECT count(*), min(return_path) FROM oauth_states").Scan(&rows, &kept); err != nil || rows != 1 || kept != "/workspaces" {
			t.Errorf("after the rollback: %d rows, %q, %v", rows, kept, err)
		}
		if _, err := provider.Up(ctx); err != nil {
			t.Fatalf("migration did not apply again: %v", err)
		}
	})
	if _, err := workspaces.Create(ctx, uuid.Must(uuid.NewV7()), workspace.CreateInput{Name: "rollback", Slug: "rollback"}); !violates(err, "23503", "workspace_members_user_id_fkey") {
		t.Fatal("nonexistent owner create succeeded")
	}
	if err := pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM workspaces WHERE slug='rollback')").Scan(&exists); err != nil || exists {
		t.Fatal("failed owner creation did not roll back")
	}
	assertStatus(request("PATCH", "/api/v1/me", `{"theme":"dark"}`, rotated, actorAgain.CSRFToken, origin), 200)
	// Age the fixture sessions using only their hashes. Values are never logged.
	hash := sha256.Sum256([]byte(rotated.Value))
	if _, err := pool.Exec(ctx, "UPDATE sessions SET created_at=now()-interval '2 days',expires_at=now()+interval '5 days',last_seen_at=now()-interval '25 hours' WHERE token_hash=$1", hash[:]); err != nil {
		t.Fatal("idle expiry fixture failed")
	}
	assertStatus(request("GET", "/api/v1/me", "", rotated, "", ""), 401)
	abs, _ := login("first", nil)
	absoluteHash := sha256.Sum256([]byte(abs.Value))
	if _, err := pool.Exec(ctx, "UPDATE sessions SET created_at=now()-interval '1 minute'-interval '168 hours',expires_at=now()-interval '1 minute',last_seen_at=now()-interval '2 minutes' WHERE token_hash=$1", absoluteHash[:]); err != nil {
		t.Fatal("absolute expiry fixture failed")
	}
	assertStatus(request("GET", "/api/v1/me", "", abs, "", ""), 401)
	for _, test := range []struct {
		expiry string
		kept   bool
	}{{"31 days", false}, {"29 days", true}} {
		id := uuid.Must(uuid.NewV7())
		staleHash := sha256.Sum256([]byte(id.String()))
		if _, err := pool.Exec(ctx, "INSERT INTO sessions(id,user_id,token_hash,created_at,last_seen_at,expires_at) SELECT $1,$2,$3,e-interval '168 hours',e-interval '168 hours',e FROM (SELECT now()-$4::text::interval AS e) x", id, actor.User.ID, staleHash[:], test.expiry); err != nil {
			t.Fatal("stale session fixture failed")
		}
		beginState()
		if err := pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM sessions WHERE id=$1)", id).Scan(&exists); err != nil || exists != test.kept {
			t.Fatalf("session expired %s ago kept = %t, want %t", test.expiry, exists, test.kept)
		}
	}
	// A callback that does not match the current browser state must leave the newer sign-in usable.
	newState, newBrowser := beginState()
	newCookie := &http.Cookie{Name: "refline_oauth", Value: newBrowser}
	mismatched := request("GET", "/api/v1/auth/github/callback?code=second&state="+strings.Repeat("A", 43), "", newCookie, "", "")
	assertLoginError(mismatched, "oauth_expired")
	if len(mismatched.Result().Cookies()) != 0 {
		t.Fatal("mismatched callback cleared another sign-in")
	}
	completed := request("GET", "/api/v1/auth/github/callback?code=second&state="+newState, "", newCookie, "", "")
	assertStatus(completed, 302)
	if completed.Header().Get("Location") != "/workspaces" {
		t.Fatal("newer sign-in did not complete")
	}
	for _, slug := range []string{"page-a", "page-b"} {
		if _, err := workspaces.Create(ctx, actor.User.ID, workspace.CreateInput{Name: slug, Slug: slug}); err != nil {
			t.Fatal("pagination fixture failed")
		}
	}
	pager, _ := login("first", nil)
	seen, cursor := map[uuid.UUID]bool{}, ""
	for pages := 1; ; pages++ {
		response := request("GET", "/api/v1/workspaces?limit=2"+cursor, "", pager, "", "")
		assertStatus(response, 200)
		page = workspace.Page{}
		if json.Unmarshal(response.Body.Bytes(), &page) != nil || len(page.Items) > 2 {
			t.Fatal("invalid page")
		}
		for _, item := range page.Items {
			if seen[item.ID] {
				t.Fatal("workspace repeated across pages")
			}
			seen[item.ID] = true
		}
		if page.NextCursor == nil {
			if pages != 2 || len(seen) != 3 {
				t.Fatalf("pagination returned %d workspaces in %d pages", len(seen), pages)
			}
			break
		}
		cursor = "&cursor=" + *page.NextCursor
	}
	unavailable, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal("unavailable pool fixture failed")
	}
	unavailable.Close()
	var logs bytes.Buffer
	offline := auth.NewHandler(auth.NewService(unavailable, fake, make([]byte, 32), origin, cipher), false, slog.New(slog.NewJSONHandler(&logs, nil)))
	offlineRouter := health.NewRouter(unavailable, logger)
	offline.Register(offlineRouter)
	failedStart := httptest.NewRecorder()
	offlineRouter.ServeHTTP(failedStart, httptest.NewRequest("GET", "/api/v1/auth/github", nil))
	assertLoginError(failedStart, "oauth_failed")
	if !strings.Contains(logs.String(), `"operation":"oauth_start"`) || !strings.Contains(logs.String(), failedStart.Header().Get("X-Request-ID")) {
		t.Fatal("failed login start was not logged with its request ID")
	}
	for _, query := range []string{"limit=0", "limit=101", "limit=x", "limit=", "cursor=invalid", "cursor=" + uuid.NewString()} {
		assertStatus(request("GET", "/api/v1/workspaces?"+query, "", pager, "", ""), 400)
	}
	assertStatus(request("POST", "/api/v1/auth/logout", "", second, other.CSRFToken, origin), 204)
	assertStatus(request("GET", "/api/v1/me", "", second, "", ""), 401)

	t.Run("profile and sign-out requests are limited per user", func(t *testing.T) {
		router := health.NewRouter(pool, logger)
		auth.NewHandler(service, false, logger).Register(router)
		// This list is written by hand. Give a new route a limit, and add a case for it below.
		routes, authRouter := map[string]bool{}, chi.NewRouter()
		auth.NewHandler(service, false, logger).Register(authRouter)
		if err := chi.Walk(authRouter, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			routes[method+" "+strings.TrimPrefix(route, "/api/v1/")] = true
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if want := map[string]bool{"GET auth/github": true, "GET auth/github/callback": true, "GET me": true, "PATCH me": true, "POST auth/logout": true}; !maps.Equal(routes, want) {
			t.Fatalf("auth routes %v, want %v", routes, want)
		}
		respond := func(method, path, session, csrf string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(method, "/api/v1/"+path, nil)
			r.AddCookie(&http.Cookie{Name: "refline_session", Value: session})
			r.Header.Set("X-CSRF-Token", csrf)
			r.Header.Set("Origin", origin)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			return w
		}
		send := func(method, path, session, csrf string) int { return respond(method, path, session, csrf).Code }
		signIn := func(code string) (session, csrf string) {
			location, browser, err := service.Begin(ctx, "")
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := url.Parse(location)
			if err != nil {
				t.Fatal(err)
			}
			if _, session, err = service.Complete(ctx, parsed.Query().Get("state"), browser, code, ""); err != nil {
				t.Fatal(err)
			}
			profile, err := service.Authenticate(ctx, session)
			if err != nil {
				t.Fatal(err)
			}
			return session, profile.CSRFToken
		}
		profileSession, profileCSRF := signIn("second")
		for _, target := range []struct {
			method, path string
			max, status  int
		}{
			{"GET", "me", 120, 200},
			{"PATCH", "me", 30, 400}, // no body, so the profile does not change
		} {
			if target.method != "GET" {
				for range target.max + 5 {
					if code := send(target.method, target.path, profileSession, "invalid"); code != 403 {
						t.Fatalf("%s %s with an invalid CSRF token: %d", target.method, target.path, code)
					}
				}
			}
			statuses := map[int]int{}
			for range target.max + 5 {
				statuses[send(target.method, target.path, profileSession, profileCSRF)]++
			}
			if statuses[target.status] != target.max || statuses[429] != 5 {
				t.Errorf("%s %s: statuses %v, want %d requests within the limit", target.method, target.path, statuses, target.max)
			}
		}
		for range 35 {
			if code := send("POST", "auth/logout", profileSession, "invalid"); code != 403 {
				t.Fatalf("sign-out with an invalid CSRF token: %d", code)
			}
		}
		// The profile limits do not refuse a sign-out. Each sign-out ends its session, so each one needs a new session.
		for i := range 30 {
			session, csrf := signIn("second")
			if code := send("POST", "auth/logout", session, csrf); code != 204 {
				t.Fatalf("sign-out %d: %d", i+1, code)
			}
		}
		session, csrf := signIn("second")
		if w := respond("POST", "auth/logout", session, csrf); w.Code != 429 || len(w.Result().Cookies()) != 0 {
			t.Errorf("sign-out over the limit: %d, %d changed cookies", w.Code, len(w.Result().Cookies()))
		}
		if _, err := service.Authenticate(ctx, session); err != nil {
			t.Errorf("a refused sign-out ended the session: %v", err)
		}
		session, csrf = signIn("first")
		if me, signOut := send("GET", "me", session, ""), send("POST", "auth/logout", session, csrf); me != 200 || signOut != 204 {
			t.Errorf("another user was limited too: %d, %d", me, signOut)
		}
	})
	t.Run("hosted login limit isolates signed clients", func(t *testing.T) {
		key := bytes.Repeat([]byte{1}, 32)
		frontends := make([]http.Handler, 2)
		for i := range frontends {
			router := health.NewRouter(pool, logger)
			auth.NewHandler(service, false, logger).WithSharedLimit(middleware.NewSharedLimit(pool)).WithLoginProxyKey(key).Register(router)
			frontends[i] = router
		}
		signed := func(address string) *http.Request {
			mac := hmac.New(sha256.New, key)
			mac.Write([]byte("refline-login-client:v1:" + address))
			subject := hex.EncodeToString(mac.Sum(nil)[:16])
			now := strconv.FormatInt(time.Now().Unix(), 10)
			mac.Reset()
			mac.Write([]byte("refline-login:v1:" + now + ":" + subject))
			request := httptest.NewRequest("GET", "/api/v1/auth/github", nil)
			request.Header.Set("X-Refline-Login-Client", subject)
			request.Header.Set("X-Refline-Login-Time", now)
			request.Header.Set("X-Refline-Login-Signature", hex.EncodeToString(mac.Sum(nil)))
			return request
		}
		call := func(index int, request *http.Request) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			frontends[index].ServeHTTP(w, request)
			return w
		}
		unsigned := httptest.NewRequest("GET", "/api/v1/auth/github", nil)
		unsigned.Header.Set("X-Forwarded-For", "203.0.113.10")
		assertLoginError(call(0, unsigned), "oauth_failed")
		forged := signed("203.0.113.10")
		forged.Header.Set("X-Refline-Login-Client", "00000000000000000000000000000001")
		assertLoginError(call(1, forged), "oauth_failed")
		var allowed, denied int
		for i := range 25 {
			w := call(i%2, signed("203.0.113.10"))
			if w.Header().Get("Location") == "/login?error=oauth_failed" {
				denied++
				if len(w.Result().Cookies()) != 0 {
					t.Fatal("throttled login created a browser state")
				}
			} else if w.Code == 302 && strings.HasPrefix(w.Header().Get("Location"), "https://fake.invalid/authorize") {
				allowed++
			} else {
				t.Fatal("unexpected hosted login response")
			}
		}
		if allowed < 10 || denied == 0 {
			t.Fatal("signed client did not hit shared rate limit across handlers")
		}
		other := call(1, signed("203.0.113.11"))
		if other.Code != 302 || !strings.HasPrefix(other.Header().Get("Location"), "https://fake.invalid/authorize") {
			t.Fatal("one throttled client blocked a different signed client")
		}
	})
}
