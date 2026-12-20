//go:build integration

package database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
	"refline/backend/internal/auth"
	"refline/backend/internal/health"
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
}
