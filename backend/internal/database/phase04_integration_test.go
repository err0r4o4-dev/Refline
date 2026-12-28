//go:build integration

package database

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/health"
	"refline/backend/internal/member"
	"refline/backend/internal/repository"
	"refline/backend/internal/webhook"
	"refline/backend/internal/workspace"
	"refline/backend/migrations"
)

type fakeRepo struct {
	owner, name   string
	defaultBranch string // main when empty
	organization  bool
	installation  int64
	access        map[int64]repository.Permission
	teamAccess    map[int64]repository.Permission // organization/team grants that direct collaborator removal does not revoke
	invitations   map[int64]int64                 // invitation ID to user
}

// fakeGitHub evaluates every call as the token's user, like user access tokens do.
type fakeGitHub struct {
	mutex     sync.Mutex
	users     map[string]int64
	tokens    map[string]int64
	repos     map[int64]*fakeRepo
	suspended map[int64]bool // installations the App cannot use, so user tokens cannot either
	nextID    int64
	invites   int
	refreshes int
	// inviteFault runs instead of reporting the result. The invitation is created when the fault returns true.
	inviteFault  func() (bool, error)
	onInvite     func()
	onRepository func()
	onScan       func() // runs once, after an installation listing was read
	scanFault    func(installation int64) error
	listFault    error
	listed       int // Installations calls
	scanned      int // InstallationRepositories calls
	looked       int // Repository calls
	onPermission func()
	refresh      func() (auth.Token, error)
	guarded      []string // Names besides main that a GitHub rule protects. Set before the first request.
}

func (f *fakeGitHub) AuthorizeURL(state, _ string) string {
	return "https://fake.invalid/authorize?state=" + url.QueryEscape(state)
}

func (f *fakeGitHub) Exchange(_ context.Context, code, _ string) (auth.Identity, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	id, ok := f.users[code]
	if !ok {
		return auth.Identity{}, auth.ErrProvider
	}
	token := fmt.Sprintf("access-%s-%d", code, len(f.tokens))
	f.tokens[token] = id
	return auth.Identity{GitHubID: id, Username: code, Token: auth.Token{Access: token, AccessExpiresAt: time.Now().Add(8 * time.Hour), Refresh: "refresh-" + code, RefreshExpiresAt: time.Now().Add(time.Hour * 4000)}}, nil
}

func (f *fakeGitHub) Refresh(context.Context, string) (auth.Token, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.refreshes++
	return f.refresh()
}

func (f *fakeGitHub) caller(token string) (int64, error) {
	if id, ok := f.tokens[token]; ok {
		return id, nil
	}
	return 0, auth.ErrGitHubAuthorization
}

func (f *fakeGitHub) find(owner, name string) (int64, *fakeRepo) {
	for id, repo := range f.repos {
		if repo.owner == owner && repo.name == name {
			return id, repo
		}
	}
	return 0, nil
}

func (f *fakeGitHub) Installations(_ context.Context, token string) ([]int64, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.listed++
	if f.listFault != nil {
		return nil, f.listFault
	}
	user, err := f.caller(token)
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	var ids []int64
	for _, repo := range f.repos {
		if repo.access[user] > 0 && !seen[repo.installation] && !f.suspended[repo.installation] {
			seen[repo.installation] = true
			ids = append(ids, repo.installation)
		}
	}
	return ids, nil
}

func (f *fakeGitHub) remote(id int64, repo *fakeRepo, user int64) repository.Remote {
	return repository.Remote{ID: id, Owner: repo.owner, Name: repo.name, DefaultBranch: cmp.Or(repo.defaultBranch, "main"), Organization: repo.organization, Permission: repo.access[user]}
}

func (f *fakeGitHub) InstallationRepositories(_ context.Context, token string, installation int64, _ int) ([]repository.Remote, bool, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	user, err := f.caller(token)
	if err != nil {
		return nil, false, err
	}
	f.scanned++
	if f.scanFault != nil {
		if err := f.scanFault(installation); err != nil {
			return nil, false, err
		}
	}
	if f.suspended[installation] {
		return nil, false, apperr.ProviderDenied
	}
	var result []repository.Remote
	for id := int64(0); id < 1000; id++ {
		if repo := f.repos[id]; repo != nil && repo.installation == installation && repo.access[user] > 0 {
			result = append(result, f.remote(id, repo, user))
		}
	}
	if callback := f.onScan; callback != nil {
		f.onScan = nil
		f.mutex.Unlock()
		callback()
		f.mutex.Lock()
	}
	return result, false, nil
}

func (f *fakeGitHub) Repository(_ context.Context, token, owner, name string) (repository.Remote, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.looked++
	user, err := f.caller(token)
	if err != nil {
		return repository.Remote{}, err
	}
	id, repo := f.find(owner, name)
	if repo == nil || repo.access[user] == repository.None || f.suspended[repo.installation] {
		return repository.Remote{}, apperr.ProviderNotFound
	}
	remote := f.remote(id, repo, user)
	if callback := f.onRepository; callback != nil {
		f.onRepository = nil
		f.mutex.Unlock()
		callback()
		f.mutex.Lock()
	}
	return remote, nil
}

func (f *fakeGitHub) Branches(_ context.Context, _, _, _ string, _ int, protected bool) ([]repository.RemoteBranch, bool, error) {
	if protected {
		branches := []repository.RemoteBranch{{Name: "main", SHA: "a1", Protected: true}}
		for _, name := range f.guarded {
			branches = append(branches, repository.RemoteBranch{Name: name, SHA: "a1", Protected: true})
		}
		return branches, false, nil
	}
	return []repository.RemoteBranch{{Name: "main", SHA: "a1", Protected: true}, {Name: "feature/one", SHA: "b2"}, {Name: "feature/two", SHA: "c3"}}, false, nil
}

func (f *fakeGitHub) User(_ context.Context, _, username string) (int64, string, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if id, ok := f.users[strings.ToLower(username)]; ok {
		return id, strings.ToLower(username), nil
	}
	return 0, "", apperr.ProviderNotFound
}

func (f *fakeGitHub) UserPermission(_ context.Context, _, owner, name, username string) (repository.Permission, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	_, repo := f.find(owner, name)
	if repo == nil {
		return repository.None, apperr.ProviderNotFound
	}
	permission := repo.access[f.users[username]]
	if callback := f.onPermission; callback != nil {
		f.onPermission = nil
		f.mutex.Unlock()
		callback()
		f.mutex.Lock()
	}
	return permission, nil
}

func (f *fakeGitHub) Invite(_ context.Context, token, owner, name, username, permission string) (int64, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	user, err := f.caller(token)
	if err != nil {
		return 0, err
	}
	f.invites++
	_, repo := f.find(owner, name)
	if repo == nil || repo.access[user] < repository.Admin {
		return 0, apperr.ProviderDenied
	}
	if !repo.organization && permission != "" {
		return 0, apperr.ProviderRejected
	}
	create := true
	var fault error
	if f.inviteFault != nil {
		create, fault = f.inviteFault()
	}
	if create {
		f.nextID++
		repo.invitations[f.nextID] = f.users[username]
	}
	if f.onInvite != nil {
		f.mutex.Unlock()
		f.onInvite()
		f.mutex.Lock()
	}
	return f.nextID, fault
}

func (f *fakeGitHub) CancelInvitation(_ context.Context, _, owner, name string, invitation int64) error {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	_, repo := f.find(owner, name)
	if _, ok := repo.invitations[invitation]; !ok {
		return apperr.ProviderNotFound
	}
	delete(repo.invitations, invitation)
	return nil
}

func (f *fakeGitHub) PendingInvitation(_ context.Context, _, owner, name string, user int64) (int64, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	_, repo := f.find(owner, name)
	for id, invitee := range repo.invitations {
		if invitee == user {
			return id, nil
		}
	}
	return 0, nil
}

func (f *fakeGitHub) RemoveCollaborator(_ context.Context, token, owner, name, username string) error {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	caller, err := f.caller(token)
	if err != nil {
		return err
	}
	_, repo := f.find(owner, name)
	if repo == nil || repo.access[caller] < repository.Admin {
		return apperr.ProviderDenied
	}
	userID, ok := f.users[strings.ToLower(username)]
	if !ok {
		return apperr.ProviderNotFound
	}
	delete(repo.access, userID)
	if teamPerm := repo.teamAccess[userID]; teamPerm > repository.None {
		repo.access[userID] = teamPerm
	}
	for id, invitee := range repo.invitations {
		if invitee == userID {
			delete(repo.invitations, id)
		}
	}
	return nil
}

func (f *fakeGitHub) IsCollaborator(_ context.Context, token, owner, name, username string) (bool, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	caller, err := f.caller(token)
	if err != nil {
		return false, err
	}
	_, repo := f.find(owner, name)
	if repo == nil || repo.access[caller] < repository.Push {
		return false, apperr.ProviderDenied
	}
	userID, ok := f.users[strings.ToLower(username)]
	return ok && repo.access[userID] > repository.None, nil
}

func (f *fakeGitHub) set(change func()) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	change()
}

type client struct {
	t       *testing.T
	router  http.Handler
	session string
	csrf    string
	id      uuid.UUID
}

// send does not touch testing.T, so goroutines can use it.
func (c client) send(method, path, body string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: "refline_session", Value: c.session})
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if method != "GET" {
		r.Header.Set("X-CSRF-Token", c.csrf)
		r.Header.Set("Origin", "http://localhost:3100")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	c.router.ServeHTTP(w, r)
	return w
}

func (c client) call(method, path, body string, want int, headers ...string) []byte {
	c.t.Helper()
	w := c.send(method, path, body, headers...)
	if w.Code != want {
		c.t.Fatalf("%s %s = %d %s, want %d", method, path, w.Code, w.Body.String(), want)
	}
	return w.Body.Bytes()
}

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(body, &value); err != nil {
		t.Fatalf("invalid response: %v", err)
	}
	return value
}

func code(t *testing.T, body []byte) string {
	t.Helper()
	return decode[struct{ Code string }](t, body).Code
}

func states(item member.Invitation) string {
	result := make([]string, 0, len(item.Repositories))
	for _, repo := range item.Repositories {
		result = append(result, repo.State)
	}
	return strings.Join(result, ",")
}

type fixture04 struct {
	t      *testing.T
	ctx    context.Context
	pool   *pgxpool.Pool
	github *fakeGitHub
	auth   *auth.Service
	router http.Handler
	secret []byte
}

func (f fixture04) login(name string) client {
	f.t.Helper()
	location, browser, err := f.auth.Begin(f.ctx, "")
	if err != nil {
		f.t.Fatal(err)
	}
	parsed, _ := url.Parse(location)
	_, session, err := f.auth.Complete(f.ctx, parsed.Query().Get("state"), browser, name, "")
	if err != nil {
		f.t.Fatal(err)
	}
	profile, err := f.auth.Authenticate(f.ctx, session)
	if err != nil {
		f.t.Fatal(err)
	}
	return client{t: f.t, router: f.router, session: session, csrf: profile.CSRFToken, id: profile.User.ID}
}

func (f fixture04) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(f.ctx, query, args...); err != nil {
		f.t.Fatalf("fixture statement failed: %v", err)
	}
}

func (f fixture04) count(query string, args ...any) int {
	f.t.Helper()
	var value int
	if err := f.pool.QueryRow(f.ctx, query, args...).Scan(&value); err != nil {
		f.t.Fatal(err)
	}
	return value
}

// seedLegacyRepository recreates a historical disconnected association in the disposable fixture
// using the schema that preceded permanent repository binding, then reapplies the migration.
func (f fixture04) seedLegacyRepository(workspaceID uuid.UUID, githubID, installationID int64, owner, name string) {
	f.t.Helper()
	db, err := sql.Open("pgx", f.pool.Config().ConnString())
	if err != nil {
		f.t.Fatal("open disposable legacy fixture")
	}
	defer db.Close()
	migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		f.t.Fatal("initialize legacy fixture migration")
	}
	if _, err := migrator.DownTo(f.ctx, 7); err != nil {
		f.t.Fatal("restore pre-binding fixture schema", err)
	}
	f.exec(`INSERT INTO github_installations(id,workspace_id,github_installation_id) VALUES(uuidv7(),$1,$2) ON CONFLICT(workspace_id,github_installation_id) DO NOTHING`, workspaceID, installationID)
	f.exec(`INSERT INTO repositories(id,workspace_id,installation_id,github_repo_id,owner_name,repo_name,default_branch,state)
		SELECT uuidv7(),$1,id,$3,$4,$5,'main','disconnected' FROM github_installations WHERE workspace_id=$1 AND github_installation_id=$2`, workspaceID, installationID, githubID, owner, name)
	if _, err := migrator.Up(f.ctx); err != nil {
		f.t.Fatal("reapply repository binding migration", err)
	}
}

func (f fixture04) deliver(event, delivery, body string, secret []byte, want int) {
	f.t.Helper()
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(body))
	r := httptest.NewRequest("POST", "/api/v1/webhooks/github", strings.NewReader(body))
	r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	r.Header.Set("X-GitHub-Event", event)
	r.Header.Set("X-GitHub-Delivery", delivery)
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, r)
	if w.Code != want {
		f.t.Fatalf("webhook %s = %d, want %d", event, w.Code, want)
	}
}

func TestRepositoryMemberWebhookDisposable(t *testing.T) {
	dsn := os.Getenv("REFLINE_GITHUB_TEST_DATABASE_URL")
	parsed, err := url.Parse(dsn)
	if err != nil || parsed.Hostname() != "127.0.0.1" || parsed.Port() != fixtureDatabasePort(t) || !strings.HasPrefix(parsed.Path, "/refline_test_github_") {
		t.Fatal("GitHub integration requires a disposable local Refline test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('public.users') IS NOT NULL OR to_regclass('public.goose_db_version') IS NOT NULL").Scan(&exists); err != nil || exists {
		t.Fatal("GitHub integration database must be fresh")
	}
	migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.DownTo(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Up(ctx); err != nil {
		t.Fatal(err)
	}
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	const owner, admin, dev, viewer, outsider = 1, 2, 3, 4, 5
	access := func(values map[int64]repository.Permission) map[int64]repository.Permission { return values }
	github := &fakeGitHub{
		users:  map[string]int64{"owner": owner, "admin": admin, "dev": dev, "viewer": viewer, "outsider": outsider},
		tokens: map[string]int64{}, nextID: 500,
		repos: map[int64]*fakeRepo{
			101: {owner: "acme", name: "api", organization: true, installation: 11, access: access(map[int64]repository.Permission{owner: repository.Admin, admin: repository.Push}), invitations: map[int64]int64{}},
			102: {owner: "acme", name: "web", organization: true, installation: 11, access: access(map[int64]repository.Permission{owner: repository.Admin}), invitations: map[int64]int64{}},
			103: {owner: "owner", name: "personal", installation: 12, access: access(map[int64]repository.Permission{owner: repository.Admin}), invitations: map[int64]int64{}},
			104: {owner: "other", name: "secret", organization: true, installation: 13, access: access(map[int64]repository.Permission{outsider: repository.Admin}), invitations: map[int64]int64{}},
		},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	key := make([]byte, 32)
	cipher, err := auth.NewTokenCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	service := auth.NewService(pool, github, key, "http://localhost:3100", cipher)
	handler := auth.NewHandler(service, false, logger)
	secret := []byte(strings.Repeat("w", 32))
	fresh := func() http.Handler {
		router := health.NewRouter(pool, logger)
		handler.Register(router)
		workspace.NewService(pool, logger).Register(router, handler.Require)
		repositories := repository.NewService(pool, github, service, "refline-test", logger)
		repositories.Register(router, handler.Require)
		member.NewService(pool, github, service, logger).Register(router, handler.Require)
		activity.NewService(pool, repositories, logger).Register(router, handler.Require)
		webhook.NewHandler(pool, secret, logger).Register(router)
		return router
	}
	current := fresh()
	// resetLimits replaces the services, because their limits are process-local.
	resetLimits := func() { current = fresh() }
	f := fixture04{t: t, ctx: ctx, pool: pool, github: github, auth: service, secret: secret,
		router: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { current.ServeHTTP(w, r) })}

	a, b, c, v, x := f.login("owner"), f.login("admin"), f.login("dev"), f.login("viewer"), f.login("outsider")
	space := decode[workspace.Workspace](t, a.call("POST", "workspaces", `{"name":"One","slug":"one"}`, 201))
	other := decode[workspace.Workspace](t, x.call("POST", "workspaces", `{"name":"Two","slug":"two"}`, 201))
	base := "workspaces/" + space.ID.String()
	for user, role := range map[uuid.UUID]string{b.id: "admin", v.id: "viewer"} {
		f.exec("INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,$3)", space.ID, user, role)
	}

	// Tokens are stored encrypted.
	var stored []byte
	if err := pool.QueryRow(ctx, "SELECT access_token FROM github_user_tokens WHERE user_id=$1", a.id).Scan(&stored); err != nil || strings.Contains(string(stored), "access-owner") {
		t.Fatal("access token is not encrypted at rest")
	}

	// Discovery and connection.
	if got := decode[struct{ URL string }](t, a.call("GET", base+"/github/installation-url", "", 200)).URL; got != "https://github.com/apps/refline-test/installations/new" {
		t.Fatalf("installation URL %q", got)
	}
	for _, path := range []string{"/github/installation-url", "/repositories/available"} {
		v.call("GET", base+path, "", 403)
		x.call("GET", base+path, "", 404)
	}
	github.listFault = apperr.ProviderDenied
	if got := code(t, a.call("GET", base+"/repositories/available", "", 403)); got != "github_discovery_denied" {
		t.Fatalf("discovery denial code = %q", got)
	}
	github.listFault = apperr.ProviderUnavailable
	if got := code(t, a.call("GET", base+"/repositories/available", "", 502)); got != "provider_failure" {
		t.Fatalf("discovery unavailable code = %q", got)
	}
	github.listFault = nil
	candidates := decode[repository.Page[repository.Candidate]](t, a.call("GET", base+"/repositories/available?limit=2", "", 200))
	if len(candidates.Items) != 2 || candidates.NextCursor == nil {
		t.Fatalf("first candidate page %+v", candidates)
	}
	rest := decode[repository.Page[repository.Candidate]](t, a.call("GET", base+"/repositories/available?limit=2&cursor="+*candidates.NextCursor, "", 200))
	if len(rest.Items) != 1 || rest.Items[0].RepoName != "personal" || rest.NextCursor != nil {
		t.Fatalf("second candidate page %+v", rest)
	}
	a.call("GET", base+"/repositories/available?cursor=1.1", "", 400)
	connect := func(who client, repo, installation int64, want int) []byte {
		t.Helper()
		return who.call("POST", base+"/repositories", fmt.Sprintf(`{"github_repo_id":"%d","github_installation_id":"%d"}`, repo, installation), want)
	}
	connect(v, 101, 11, 403)
	connect(x, 104, 13, 404)
	connect(a, 104, 13, 404) // another user's installation
	connect(a, 103, 11, 404) // repository outside the installation
	api := decode[repository.Repository](t, connect(a, 101, 11, 201))
	if code(t, connect(a, 101, 11, 409)) != "already_connected" {
		t.Fatal("duplicate connection must conflict")
	}
	if code(t, connect(a, 102, 11, 409)) != "workspace_repository_bound" {
		t.Fatal("workspace accepted an additional repository")
	}
	if available := decode[repository.Page[repository.Candidate]](t, a.call("GET", base+"/repositories/available", "", 200)); len(available.Items) != 0 || available.NextCursor != nil {
		t.Fatal("a bound workspace offered an unrelated repository")
	}
	if _, err := pool.Exec(ctx, "INSERT INTO repositories(id,workspace_id,installation_id,github_repo_id,owner_name,repo_name) SELECT uuidv7(),$1,id,102,'acme','web' FROM github_installations WHERE workspace_id=$1 LIMIT 1", space.ID); !violates(err, "23514", "workspace_repository_binding") {
		t.Fatal("database accepted an additional repository")
	}
	// Concurrent first connections must leave exactly one association.
	raceSpace := decode[workspace.Workspace](t, a.call("POST", "workspaces", `{"name":"Binding race","slug":"binding-race"}`, 201))
	racePath := "workspaces/" + raceSpace.ID.String() + "/repositories"
	raceResults := make(chan *httptest.ResponseRecorder, 2)
	for _, repoID := range []int64{101, 102} {
		go func() {
			raceResults <- a.send("POST", racePath, fmt.Sprintf(`{"github_repo_id":"%d","github_installation_id":"11"}`, repoID))
		}()
	}
	firstResult, secondResult := <-raceResults, <-raceResults
	if firstResult.Code == 201 {
		firstResult, secondResult = secondResult, firstResult
	}
	if firstResult.Code != 409 || code(t, firstResult.Body.Bytes()) != "workspace_repository_bound" || secondResult.Code != 201 || f.count("SELECT count(*) FROM repositories WHERE workspace_id=$1", raceSpace.ID) != 1 {
		t.Fatalf("concurrent binding responses %d, %d", firstResult.Code, secondResult.Code)
	}
	// Database writers outside the Go service are serialized by the binding constraint too.
	dbRace := decode[workspace.Workspace](t, a.call("POST", "workspaces", `{"name":"Database binding race","slug":"db-binding-race"}`, 201))
	f.exec("INSERT INTO github_installations(id,workspace_id,github_installation_id) VALUES(uuidv7(),$1,11)", dbRace.ID)
	dbResults := make(chan error, 2)
	for _, repoID := range []int64{101, 102} {
		go func() {
			_, err := pool.Exec(ctx, "INSERT INTO repositories(id,workspace_id,installation_id,github_repo_id,owner_name,repo_name) SELECT uuidv7(),$1,id,$2,'acme','fixture' FROM github_installations WHERE workspace_id=$1", dbRace.ID, repoID)
			dbResults <- err
		}()
	}
	firstErr, secondErr := <-dbResults, <-dbResults
	if firstErr == nil {
		firstErr, secondErr = secondErr, firstErr
	}
	if !violates(firstErr, "23514", "workspace_repository_binding") || secondErr != nil || f.count("SELECT count(*) FROM repositories WHERE workspace_id=$1", dbRace.ID) != 1 {
		t.Fatal("database did not serialize concurrent bindings")
	}
	resetLimits()
	// Existing associations are retained and can reconnect after the binding migration.
	f.seedLegacyRepository(space.ID, 102, 11, "acme", "web")
	f.seedLegacyRepository(space.ID, 103, 12, "owner", "personal")
	web := decode[repository.Repository](t, connect(a, 102, 11, 201))
	personal := decode[repository.Repository](t, connect(a, 103, 12, 201))

	// GitHub access filters repositories for every role.
	names := func(who client) string {
		t.Helper()
		var result []string
		for _, item := range decode[repository.Page[repository.Repository]](t, who.call("GET", base+"/repositories", "", 200)).Items {
			result = append(result, item.RepoName)
		}
		return strings.Join(result, ",")
	}
	if names(a) != "api,web,personal" || names(b) != "api" || names(v) != "" {
		t.Fatalf("repository visibility %q %q %q", names(a), names(b), names(v))
	}
	x.call("GET", base+"/repositories", "", 404)
	x.call("GET", "repositories/"+api.ID.String(), "", 404)
	v.call("GET", "repositories/"+api.ID.String(), "", 404)
	b.call("GET", "repositories/"+web.ID.String(), "", 404)
	b.call("DELETE", "repositories/"+web.ID.String(), "", 404)
	for _, path := range []string{"repositories/" + api.ID.String(), base + "/repositories", "repositories/" + api.ID.String() + "/remote-branches"} {
		github.set(func() {
			github.onRepository = func() {
				f.exec("UPDATE workspace_members SET removed_at=now() WHERE user_id=$1 AND workspace_id=$2", b.id, space.ID)
			}
		})
		b.call("GET", path, "", 404)
		f.exec("UPDATE workspace_members SET removed_at=NULL WHERE user_id=$1 AND workspace_id=$2", b.id, space.ID)
	}
	branches := decode[repository.Page[repository.RemoteBranch]](t, a.call("GET", "repositories/"+api.ID.String()+"/remote-branches?q=FEATURE&limit=1", "", 200))
	if len(branches.Items) != 1 || branches.Items[0].Name != "feature/one" || branches.NextCursor == nil {
		t.Fatalf("branch page %+v", branches)
	}
	protected := decode[repository.Page[repository.RemoteBranch]](t, a.call("GET", "repositories/"+api.ID.String()+"/remote-branches?protected=true", "", 200))
	if len(protected.Items) != 1 || protected.Items[0].Name != "main" || !protected.Items[0].Protected {
		t.Fatalf("protected branches %+v", protected)
	}
	for _, invalid := range []string{"", "false", "1"} {
		a.call("GET", "repositories/"+api.ID.String()+"/remote-branches?protected="+invalid, "", 400)
	}
	// The caller can still read the repository, but its stored App installation no longer contains it.
	github.set(func() { github.repos[101].installation = 99 })
	a.call("GET", "repositories/"+api.ID.String()+"/remote-branches", "", 404)
	github.set(func() { github.repos[101].installation = 11 })
	if _, err := pool.Exec(ctx, "INSERT INTO repositories(id,workspace_id,installation_id,github_repo_id,owner_name,repo_name) SELECT uuidv7(),$1,id,999,'a','b' FROM github_installations WHERE workspace_id=$2 LIMIT 1", other.ID, space.ID); !violates(err, "23503", "repositories_workspace_id_installation_id_fkey") {
		t.Fatal("cross-workspace installation accepted")
	}

	// Member roles.
	b.call("PATCH", base+"/members/"+a.id.String(), `{"role":"viewer"}`, 403)
	b.call("PATCH", base+"/members/"+v.id.String(), `{"role":"admin"}`, 403)
	v.call("PATCH", base+"/members/"+v.id.String(), `{"role":"member"}`, 403)
	b.call("PATCH", base+"/members/"+v.id.String(), `{"role":"owner"}`, 400)
	x.call("PATCH", base+"/members/"+v.id.String(), `{"role":"member"}`, 404)
	a.call("PATCH", base+"/members/"+x.id.String(), `{"role":"member"}`, 404)
	a.call("DELETE", base+"/members/"+a.id.String(), "", 403)
	if got := decode[member.Member](t, b.call("PATCH", base+"/members/"+v.id.String(), `{"role":"member"}`, 200)); got.Role != "member" {
		t.Fatal("role change not applied")
	}
	b.call("PATCH", base+"/members/"+v.id.String(), `{"role":"viewer"}`, 200)
	if page := decode[repository.Page[member.Member]](t, v.call("GET", base+"/members?limit=2", "", 200)); len(page.Items) != 2 || page.NextCursor == nil {
		t.Fatal("member pagination failed")
	}

	// Invitations: validation, authorization and partial outcomes.
	body := func(username, role string, items ...string) string {
		list := make([]string, 0, len(items)/2)
		for i := 0; i < len(items); i += 2 {
			list = append(list, fmt.Sprintf(`{"repository_id":"%s","permission":"%s"}`, items[i], items[i+1]))
		}
		return fmt.Sprintf(`{"github_username":"%s","role":"%s","repositories":[%s]}`, username, role, strings.Join(list, ","))
	}
	invite := func(who client, key, request string, want int) []byte {
		t.Helper()
		return who.call("POST", base+"/invitations", request, want, "Idempotency-Key", key)
	}
	apiID, webID, personalID := api.ID.String(), web.ID.String(), personal.ID.String()
	a.call("POST", base+"/invitations", body("dev", "member", apiID, "pull"), 400)
	invite(a, uuid.NewString(), body("dev", "owner", apiID, "pull"), 400)
	invite(a, uuid.NewString(), body("dev", "member", apiID, "pull", apiID, "push"), 400)
	invite(a, uuid.NewString(), body("dev", "member"), 400)
	invite(b, uuid.NewString(), body("dev", "admin", apiID, "pull"), 403)
	invite(v, uuid.NewString(), body("dev", "viewer", apiID, "pull"), 403)
	if code(t, invite(b, uuid.NewString(), body("dev", "member", apiID, "pull"), 409)) != "repository_admin_required" {
		t.Fatal("inviter without GitHub admin access must be refused")
	}
	invite(b, uuid.NewString(), body("dev", "member", webID, "pull"), 404)
	invite(a, uuid.NewString(), body("dev", "member", uuid.Must(uuid.NewV7()).String(), "pull"), 404)
	github.set(func() { github.repos[101].installation = 99 })
	invite(a, uuid.NewString(), body("dev", "member", apiID, "pull"), 404)
	github.set(func() { github.repos[101].installation = 11 })
	if code(t, invite(a, uuid.NewString(), body("viewer", "member", apiID, "pull"), 409)) != "already_member" {
		t.Fatal("existing member was invited")
	}
	if github.invites != 0 || f.count("SELECT count(*) FROM invitations") != 0 {
		t.Fatal("rejected invitations caused side effects")
	}
	resetLimits()

	first, request := uuid.NewString(), body("Dev", "member", apiID, "push", personalID, "pull")
	item := decode[member.Invitation](t, invite(a, first, request, 201))
	if states(item) != "pending,failed" || item.GitHubUsername != "dev" || item.Status != "pending" || item.ExpiresAt.Sub(item.CreatedAt) != 7*24*time.Hour {
		t.Fatalf("partial invitation %+v", item)
	}
	again := decode[member.Invitation](t, invite(a, first, body("dev", "member", personalID, "pull", apiID, "push"), 201))
	if again.ID != item.ID || github.invites != 1 {
		t.Fatal("idempotent replay repeated provider work")
	}
	if code(t, invite(a, first, body("dev", "viewer", apiID, "push", personalID, "pull"), 409)) != "idempotency_mismatch" {
		t.Fatal("changed payload reused the key")
	}
	if code(t, invite(a, uuid.NewString(), body("dev", "member", apiID, "pull"), 409)) != "invitation_pending" {
		t.Fatal("second pending invitation accepted")
	}

	// Only the invited GitHub identity can see or accept.
	if len(decode[repository.Page[member.Invitation]](t, c.call("GET", "invitations", "", 200)).Items) != 1 ||
		len(decode[repository.Page[member.Invitation]](t, x.call("GET", "invitations", "", 200)).Items) != 0 {
		t.Fatal("invitation targeting is wrong")
	}
	v.call("GET", base+"/invitations", "", 403)
	accept := func(who client, id uuid.UUID, want int) []byte {
		t.Helper()
		return who.call("POST", "invitations/"+id.String()+"/accept", "", want)
	}
	accept(x, item.ID, 404)
	if code(t, accept(c, item.ID, 409)) != "repository_access_required" {
		t.Fatal("accepted without repository access")
	}
	c.call("GET", base, "", 404)

	// Revocation withdraws the open GitHub invitation.
	x.call("DELETE", base+"/invitations/"+item.ID.String(), "", 404)
	v.call("DELETE", base+"/invitations/"+item.ID.String(), "", 403)
	x.call("DELETE", "workspaces/"+other.ID.String()+"/invitations/"+item.ID.String(), "", 404)
	revoked := decode[member.Invitation](t, a.call("DELETE", base+"/invitations/"+item.ID.String(), "", 200))
	if revoked.Status != "revoked" || states(revoked) != "revoked,failed" || len(github.repos[101].invitations) != 0 {
		t.Fatalf("revocation %+v", revoked)
	}
	accept(c, item.ID, 409)

	// An ambiguous outcome stays unknown and is reconciled by reading, never by repeating.
	github.set(func() { github.inviteFault = func() (bool, error) { return true, apperr.ProviderUnavailable } })
	second := uuid.NewString()
	request = body("dev", "member", apiID, "push")
	item = decode[member.Invitation](t, invite(a, second, request, 201))
	if states(item) != "unknown" {
		t.Fatalf("ambiguous outcome %s", states(item))
	}
	attempts := github.invites
	if states(decode[member.Invitation](t, invite(a, second, request, 201))) != "unknown" {
		t.Fatal("recent attempt was reconciled while it could be in flight")
	}
	f.exec("UPDATE invitation_repositories SET attempted_at=now()-interval '2 minutes' WHERE invitation_id=$1", item.ID)
	if states(decode[member.Invitation](t, invite(a, second, request, 201))) != "pending" || github.invites != attempts {
		t.Fatal("reconciliation must find the invitation without repeating it")
	}
	github.set(func() { github.inviteFault = nil })

	// Insufficient access and an inviter who lost authority block acceptance.
	github.set(func() { github.repos[101].access[dev] = repository.Pull })
	accept(c, item.ID, 409)
	github.set(func() { github.repos[101].access[dev] = repository.Push })
	github.set(func() { github.repos[101].installation = 99 })
	if code(t, accept(c, item.ID, 409)) != "repository_access_required" {
		t.Fatal("acceptance ignored the revoked App installation")
	}
	github.set(func() { github.repos[101].installation = 11 })
	f.exec("UPDATE invitations SET invited_by=$1 WHERE id=$2", b.id, item.ID)
	f.exec("UPDATE workspace_members SET role='viewer' WHERE user_id=$1", b.id)
	if code(t, accept(c, item.ID, 409)) != "invitation_not_authorized" {
		t.Fatal("invitation outlived the inviter's authority")
	}
	f.exec("UPDATE workspace_members SET role='admin' WHERE user_id=$1", b.id)

	// A disconnect committed during the provider check invalidates acceptance.
	github.set(func() {
		github.onRepository = func() {
			f.exec("UPDATE repositories SET state='disconnected' WHERE id=$1", api.ID)
		}
	})
	if code(t, accept(c, item.ID, 409)) != "repository_access_required" {
		t.Fatal("acceptance used repository state from before the provider call")
	}
	c.call("GET", base, "", 404)
	f.exec("UPDATE repositories SET state='active' WHERE id=$1", api.ID)

	// Concurrent acceptance creates one membership.
	var group sync.WaitGroup
	results := make([]int, 4)
	for i := range results {
		group.Add(1)
		go func() {
			defer group.Done()
			r := httptest.NewRequest("POST", "/api/v1/invitations/"+item.ID.String()+"/accept", nil)
			r.AddCookie(&http.Cookie{Name: "refline_session", Value: c.session})
			r.Header.Set("X-CSRF-Token", c.csrf)
			r.Header.Set("Origin", "http://localhost:3100")
			w := httptest.NewRecorder()
			f.router.ServeHTTP(w, r)
			results[i] = w.Code
		}()
	}
	group.Wait()
	for _, status := range results {
		if status != 200 && status != 409 {
			t.Fatalf("concurrent acceptance statuses %v", results)
		}
	}
	if joined := decode[member.Member](t, accept(c, item.ID, 200)); joined.Role != "member" || joined.User.ID != c.id {
		t.Fatalf("membership %+v", joined)
	}
	if f.count("SELECT count(*) FROM activity_logs WHERE action='member.joined'") != 1 {
		t.Fatal("acceptance was applied more than once")
	}
	if names(c) != "api" {
		t.Fatal("new member cannot read the granted repository")
	}

	// Removal ends access, keeps history and allows a new invitation. Existing access needs no provider change.
	a.call("DELETE", base+"/members/"+c.id.String(), "", 204)
	c.call("GET", base, "", 404)
	c.call("GET", "repositories/"+apiID, "", 404)
	accept(c, item.ID, 409)
	attempts = github.invites
	item = decode[member.Invitation](t, invite(a, uuid.NewString(), body("dev", "viewer", apiID, "pull"), 201))
	if states(item) != "granted" || github.invites != attempts {
		t.Fatal("sufficient access must be recorded without a provider change")
	}
	f.exec("UPDATE invitations SET created_at=now()-interval '8 days',expires_at=now()-interval '8 days'+interval '168 hours' WHERE id=$1", item.ID)
	accept(c, item.ID, 409)
	if list := decode[repository.Page[member.Invitation]](t, a.call("GET", base+"/invitations?limit=1", "", 200)); list.Items[0].Status != "expired" || list.NextCursor == nil {
		t.Fatal("expired invitation is not reported")
	}
	item = decode[member.Invitation](t, invite(a, uuid.NewString(), body("dev", "viewer", apiID, "pull"), 201))
	accept(c, item.ID, 200)
	acceptedInvitationID := item.ID

	resetLimits()

	// A revocation that overtakes the provider call still withdraws the invitation.
	github.set(func() {
		github.onInvite = func() {
			f.exec("UPDATE invitations SET status='revoked' WHERE github_user_id=$1 AND status='pending'", outsider)
		}
	})
	item = decode[member.Invitation](t, invite(a, uuid.NewString(), body("outsider", "member", webID, "push"), 201))
	github.set(func() { github.onInvite = nil })
	if states(item) != "revoked" || len(github.repos[102].invitations) != 0 {
		t.Fatalf("overtaken revocation %+v", item)
	}

	// A demotion during provider permission checking prevents new remote invitations.
	github.set(func() {
		github.repos[101].access[admin] = repository.Admin
		github.onPermission = func() {
			f.exec("UPDATE workspace_members SET role='viewer' WHERE user_id=$1 AND workspace_id=$2", b.id, space.ID)
		}
	})
	attempts = github.invites
	item = decode[member.Invitation](t, invite(b, uuid.NewString(), body("outsider", "member", apiID, "push"), 201))
	if github.invites != attempts {
		t.Fatal("demoted inviter initiated a GitHub invitation")
	}
	a.call("DELETE", base+"/invitations/"+item.ID.String(), "", 200)
	f.exec("UPDATE workspace_members SET role='admin' WHERE user_id=$1 AND workspace_id=$2", b.id, space.ID)
	// A reserved provider request may already be in flight when the inviter is demoted.
	github.set(func() {
		github.onInvite = func() {
			f.exec("UPDATE workspace_members SET role='viewer' WHERE user_id=$1 AND workspace_id=$2", b.id, space.ID)
		}
	})
	item = decode[member.Invitation](t, invite(b, uuid.NewString(), body("outsider", "member", apiID, "push"), 201))
	github.set(func() {
		github.onInvite = nil
		github.repos[101].access[outsider] = repository.Push
	})
	if code(t, accept(x, item.ID, 409)) != "invitation_not_authorized" {
		t.Fatal("a reserved invitation granted membership after the inviter lost authority")
	}
	a.call("DELETE", base+"/invitations/"+item.ID.String(), "", 200)
	f.exec("UPDATE workspace_members SET role='admin' WHERE user_id=$1 AND workspace_id=$2", b.id, space.ID)
	github.set(func() { delete(github.repos[101].access, outsider) })
	github.set(func() { github.repos[101].access[admin] = repository.Push })

	// A username reassigned during a provider check cannot receive a repository invitation.
	github.set(func() {
		github.onPermission = func() {
			github.set(func() { github.users["outsider"] = viewer })
		}
	})
	attempts = github.invites
	item = decode[member.Invitation](t, invite(a, uuid.NewString(), body("outsider", "member", apiID, "push"), 201))
	github.set(func() { github.users["outsider"] = outsider })
	if github.invites != attempts || states(item) != "failed" {
		t.Fatal("a reassigned username received an invitation")
	}
	a.call("DELETE", base+"/invitations/"+item.ID.String(), "", 200)

	// Activity: invitation events are for managers, and unreadable repositories are hidden or redacted.
	list := func(who client, query string) []activity.Item {
		t.Helper()
		return decode[activity.Page](t, who.call("GET", base+"/activity?limit=100"+query, "", 200)).Items
	}
	github.set(func() {
		github.onRepository = func() {
			f.exec("UPDATE workspace_members SET role='viewer' WHERE user_id=$1 AND workspace_id=$2", b.id, space.ID)
		}
	})
	for _, entry := range list(b, "") {
		if entry.ResourceType == "invitation" {
			t.Fatal("activity returned manager-only invitation history after demotion")
		}
	}
	f.exec("UPDATE workspace_members SET role='admin' WHERE user_id=$1 AND workspace_id=$2", b.id, space.ID)
	for _, entry := range list(c, "") {
		if entry.ResourceType == "invitation" || strings.Contains(string(entry.Metadata), "acme/web") {
			t.Fatalf("viewer can see %s %s", entry.Action, entry.Metadata)
		}
	}
	redacted := 0
	for _, entry := range list(b, "&resource_type=repository") {
		if strings.Contains(string(entry.Metadata), "acme/web") || strings.Contains(string(entry.Metadata), "personal") {
			t.Fatal("admin without GitHub access can read repository metadata")
		}
		if entry.ResourceID == nil && string(entry.Metadata) == "{}" {
			redacted++
		}
	}
	if redacted != 2 || len(list(a, "&resource_type=repository")) != 3 {
		t.Fatalf("redacted events %d", redacted)
	}
	x.call("GET", base+"/activity", "", 404)
	a.call("GET", base+"/activity?resource_type=A%27", "", 400)

	// Webhooks: signature, deduplication and state changes.
	removed := `{"action":"removed","installation":{"id":11},"repositories_removed":[{"id":101}]}`
	f.deliver("installation_repositories", "d-1", removed, []byte("wrong"), 401)
	if decode[repository.Repository](t, a.call("GET", "repositories/"+apiID, "", 200)).State != "active" {
		t.Fatal("unsigned delivery changed data")
	}
	f.deliver("installation_repositories", "d-1", removed, secret, 202)
	if decode[repository.Repository](t, a.call("GET", "repositories/"+apiID, "", 200)).State != "unavailable" {
		t.Fatal("removed repository is still active")
	}
	a.call("GET", "repositories/"+apiID+"/remote-branches", "", 409)
	f.deliver("installation_repositories", "d-2", strings.ReplaceAll(strings.ReplaceAll(removed, `"removed"`, `"added"`), "repositories_removed", "repositories_added"), secret, 202)
	f.deliver("installation_repositories", "d-1", removed, secret, 202)
	if decode[repository.Repository](t, a.call("GET", "repositories/"+apiID, "", 200)).State != "active" {
		t.Fatal("repeated delivery was applied again")
	}
	deliveries := f.count("SELECT count(*) FROM github_webhook_deliveries")
	f.deliver("push", "d-3", `{"ref":"refs/heads/main"}`, secret, 202)
	f.deliver("installation", "d-4", `{"action":"suspend"}`, secret, 400)
	if f.count("SELECT count(*) FROM github_webhook_deliveries") != deliveries {
		t.Fatal("unsupported event was stored")
	}
	github.set(func() { github.repos[102].name = "web-renamed" })
	f.deliver("repository", "d-5", `{"action":"renamed","installation":{"id":11},"repository":{"id":102,"name":"web-renamed","default_branch":"main","owner":{"login":"acme"}}}`, secret, 202)
	if decode[repository.Repository](t, a.call("GET", "repositories/"+webID, "", 200)).RepoName != "web-renamed" {
		t.Fatal("rename was not applied")
	}
	f.deliver("installation", "d-6", `{"action":"deleted","installation":{"id":11}}`, secret, 202)
	if decode[repository.Repository](t, a.call("GET", "repositories/"+apiID, "", 200)).State != "unavailable" {
		t.Fatal("uninstalled App left the repository active")
	}
	if code(t, invite(a, uuid.NewString(), body("outsider", "member", apiID, "pull"), 409)) != "repository_unavailable" {
		t.Fatal("unavailable repository accepted an invitation")
	}
	if again := decode[repository.Repository](t, connect(a, 101, 11, 201)); again.ID != api.ID || again.State != "active" {
		t.Fatal("reconnection must keep the repository identity")
	}

	// A taken-over name must not give access to a different repository.
	github.set(func() { github.repos[101].name = "moved" })
	github.set(func() {
		github.repos[105] = &fakeRepo{owner: "acme", name: "api", organization: true, installation: 11, access: map[int64]repository.Permission{owner: repository.Admin}, invitations: map[int64]int64{}}
	})
	a.call("GET", "repositories/"+apiID, "", 404)
	github.set(func() { delete(github.repos, 105); github.repos[101].name = "api" })

	// Revoked GitHub access blocks use at once. Disconnecting keeps history.
	github.set(func() { github.repos[103].access[owner] = repository.None })
	a.call("GET", "repositories/"+personalID+"/remote-branches", "", 404)
	if got := decode[repository.Repository](t, a.call("DELETE", "repositories/"+apiID, "", 200)); got.State != "disconnected" {
		t.Fatal("disconnect failed")
	}
	a.call("DELETE", "repositories/"+apiID, "", 200)
	a.call("GET", "repositories/"+apiID+"/remote-branches", "", 409)
	if f.count("SELECT count(*) FROM activity_logs WHERE action='repository.disconnected'") != 1 || strings.Contains(names(a), "api") {
		t.Fatal("disconnection was not recorded once")
	}
	seen := false
	for _, entry := range list(a, "&resource_type=repository") {
		seen = seen || (entry.Action == "repository.connected" && strings.Contains(string(entry.Metadata), "acme/api"))
	}
	if !seen {
		t.Fatal("history of a disconnected repository is missing")
	}

	// Token refresh happens once for concurrent requests, and a rejected refresh asks for a new sign-in.
	f.exec("UPDATE github_user_tokens SET access_expires_at=now()+interval '1 minute'")
	github.set(func() {
		github.refresh = func() (auth.Token, error) {
			github.tokens["rotated"] = owner
			return auth.Token{Access: "rotated", AccessExpiresAt: time.Now().Add(8 * time.Hour), Refresh: "rotated-refresh", RefreshExpiresAt: time.Now().Add(time.Hour)}, nil
		}
	})
	for range 5 {
		group.Add(1)
		go func() {
			defer group.Done()
			if token, err := service.GitHubToken(ctx, a.id); err != nil || token != "rotated" {
				t.Errorf("refreshed token %v", err)
			}
		}()
	}
	group.Wait()
	if github.refreshes != 1 {
		t.Fatalf("refresh token used %d times", github.refreshes)
	}
	github.set(func() { github.refresh = func() (auth.Token, error) { return auth.Token{}, auth.ErrProvider } })
	if _, err := service.GitHubToken(ctx, b.id); err == nil || f.count("SELECT count(*) FROM github_user_tokens WHERE user_id=$1", b.id) != 1 {
		t.Fatal("temporary refresh failure must keep the stored token")
	}
	b.call("GET", base+"/repositories", "", 502)
	github.set(func() {
		github.refresh = func() (auth.Token, error) { return auth.Token{}, auth.ErrGitHubAuthorization }
	})
	if code(t, b.call("GET", base+"/repositories", "", 401)) != "github_authorization_required" {
		t.Fatal("rejected refresh must ask for sign-in")
	}
	if f.count("SELECT count(*) FROM github_user_tokens WHERE user_id=$1", b.id) != 0 {
		t.Fatal("rejected token was kept")
	}

	// Archived workspace invitations cannot be replayed, even if they were accepted before archival.
	a.call("DELETE", base, "", 204)
	accept(c, acceptedInvitationID, 404)
	if f.count("SELECT count(*) FROM invitations WHERE id=$1", acceptedInvitationID) != 1 {
		t.Fatal("archive removed invitation history")
	}
	// Revoked authorization and the last sign-out delete the token.
	f.deliver("github_app_authorization", "d-7", fmt.Sprintf(`{"action":"revoked","sender":{"id":%d}}`, dev), secret, 202)
	if f.count("SELECT count(*) FROM github_user_tokens WHERE user_id=$1", c.id) != 0 {
		t.Fatal("revoked authorization kept the token")
	}
	parallel := f.login("owner")
	a.call("POST", "auth/logout", "", 204)
	if f.count("SELECT count(*) FROM github_user_tokens WHERE user_id=$1", a.id) != 1 {
		t.Fatal("sign-out deleted a token that another session uses")
	}
	parallel.call("POST", "auth/logout", "", 204)
	if f.count("SELECT count(*) FROM github_user_tokens WHERE user_id=$1", a.id) != 0 {
		t.Fatal("last sign-out kept the token")
	}
}

// Collaborators includes the fixture's effective direct and team-derived access.
func (f *fakeGitHub) Collaborators(_ context.Context, token, owner, name string, page int) ([]repository.Collaborator, bool, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	caller, err := f.caller(token)
	if err != nil {
		return nil, false, err
	}
	_, repo := f.find(owner, name)
	if repo == nil || repo.access[caller] < repository.Admin {
		return nil, false, apperr.ProviderDenied
	}
	if page != 1 {
		return nil, false, nil
	}
	result := make([]repository.Collaborator, 0, len(repo.access))
	for username, id := range f.users {
		if permission := repo.access[id]; permission > repository.None {
			result = append(result, repository.Collaborator{ID: id, Username: username, Permission: permission})
		}
	}
	return result, false, nil
}
