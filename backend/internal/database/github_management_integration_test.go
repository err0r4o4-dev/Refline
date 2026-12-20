//go:build integration

package database

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"refline/backend/internal/auth"
	"refline/backend/internal/health"
	"refline/backend/internal/repository"
	"refline/backend/internal/webhook"
	"refline/backend/internal/workspace"
	"refline/backend/migrations"
)

// countingGitHub counts the GitHub round trips that membership reconciliation makes.
type countingGitHub struct {
	*fakeGitHub
	installs atomic.Int32
	// during runs once, inside the next Installations call, to model a change that lands mid-reconciliation.
	during func()
	// collaborators counts roster reads, which only a full member synchronization makes.
	collaborators atomic.Int32
	// duringCollaborators runs once, inside the next Collaborators call, to model a change that lands mid-synchronization.
	duringCollaborators func()
}

func (c *countingGitHub) Collaborators(ctx context.Context, token, owner, name string, page int) ([]repository.Collaborator, bool, error) {
	c.collaborators.Add(1)
	if hook := c.duringCollaborators; hook != nil {
		c.duringCollaborators = nil
		hook()
	}
	return c.fakeGitHub.Collaborators(ctx, token, owner, name, page)
}

func (c *countingGitHub) Installations(ctx context.Context, token string) ([]int64, error) {
	c.installs.Add(1)
	if hook := c.during; hook != nil {
		c.during = nil
		hook()
	}
	return c.fakeGitHub.Installations(ctx, token)
}

type managementPreview struct {
	Applied            bool `json:"applied"`
	PendingInvitations int  `json:"pending_invitations"`
	SentInvitations    int  `json:"sent_invitations"`
	Removed            []struct {
		Username string `json:"username"`
	} `json:"removed"`
	Added []struct {
		Username string `json:"username"`
		NewRole  string `json:"new_role"`
	} `json:"added"`
	Changed []struct {
		Username string  `json:"username"`
		Role     string  `json:"role"`
		NewRole  *string `json:"new_role"`
	} `json:"changed"`
}

// managementFixture is a disposable database with a fake GitHub that counts reconciliation round trips.
type managementFixture struct {
	ctx          context.Context
	f            fixture04
	github       *fakeGitHub
	counting     *countingGitHub
	repositories *repository.Service
}

func newManagementFixture(t *testing.T, env string, ttl time.Duration) managementFixture {
	t.Helper()
	dsn := os.Getenv(env)
	parsed, err := url.Parse(dsn)
	if err != nil || parsed.Hostname() != "127.0.0.1" || parsed.Port() != fixtureDatabasePort(t) || !strings.HasPrefix(parsed.Path, "/refline_test_github_") {
		t.Skip("set " + env + " to a fresh disposable refline_test_github_* database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('public.users') IS NOT NULL OR to_regclass('public.goose_db_version') IS NOT NULL").Scan(&exists); err != nil || exists {
		t.Fatal("database must be fresh")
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
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	const owner, admin, dev, viewer, outsider = 1, 2, 3, 4, 5
	github := &fakeGitHub{
		users:  map[string]int64{"owner": owner, "admin": admin, "dev": dev, "viewer": viewer, "outsider": outsider},
		tokens: map[string]int64{}, nextID: 500,
		repos: map[int64]*fakeRepo{
			101: {owner: "acme", name: "api", organization: true, installation: 11, access: map[int64]repository.Permission{owner: repository.Admin, admin: repository.Push, dev: repository.Pull}, invitations: map[int64]int64{}},
			102: {owner: "acme", name: "web", organization: true, installation: 11, access: map[int64]repository.Permission{owner: repository.Admin}, invitations: map[int64]int64{}},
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
	router := health.NewRouter(pool, logger)
	handler.Register(router)
	workspace.NewService(pool, logger).Register(router, handler.Require)
	counting := &countingGitHub{fakeGitHub: github}
	repositories := repository.NewService(pool, counting, service, "refline-test", logger)
	repositories.SetReconcileTTL(ttl)
	repositories.Register(router, handler.Require)
	secret := []byte(strings.Repeat("w", 32))
	webhook.NewHandler(pool, secret, logger).Register(router)
	f := fixture04{t: t, ctx: ctx, pool: pool, github: github, auth: service, router: router, secret: secret}
	return managementFixture{ctx: ctx, f: f, github: github, counting: counting, repositories: repositories}
}

func TestGitHubManagementOptInDisposable(t *testing.T) {
	m := newManagementFixture(t, "REFLINE_GITHUB_MANAGEMENT_TEST_DATABASE_URL", time.Second)
	ctx, f, github, counting, repositories := m.ctx, m.f, m.github, m.counting, m.repositories
	const owner, admin, dev, viewer, outsider = 1, 2, 3, 4, 5
	_, _ = admin, viewer

	a, b, c, v, x := f.login("owner"), f.login("admin"), f.login("dev"), f.login("viewer"), f.login("outsider")
	one := decode[workspace.Workspace](t, a.call("POST", "workspaces", `{"name":"One","slug":"one"}`, 201))
	if one.GitHubManaged {
		t.Fatal("a manually created workspace must not be managed")
	}
	base := "workspaces/" + one.ID.String()
	// "viewer" has no GitHub access; "admin" and "dev" are admins locally but only push or read on GitHub.
	for user, role := range map[string]string{b.id.String(): "admin", c.id.String(): "admin", v.id.String(): "member"} {
		f.exec("INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,$3)", one.ID, user, role)
	}
	// "outsider" can read the repository on GitHub but is not a member yet.
	github.set(func() { github.repos[101].access[outsider] = repository.Pull })
	// An open invitation for a GitHub user who is not a member yet.
	f.exec(`INSERT INTO invitations(id,workspace_id,github_user_id,github_username,role,invited_by,idempotency_key,request_fingerprint,created_at,expires_at)
		VALUES(uuidv7(),$1,900,'pending-person','member',$2,uuidv7(),decode(repeat('ab',32),'hex'),now(),now()+INTERVAL '168 hours')`, one.ID, a.id)
	// A pending row that already passed its expiry is revoked and counted like any other pending row.
	f.exec(`INSERT INTO invitations(id,workspace_id,github_user_id,github_username,role,invited_by,idempotency_key,request_fingerprint,created_at,expires_at)
		VALUES(uuidv7(),$1,901,'stale-person','member',$2,uuidv7(),decode(repeat('cd',32),'hex'),now()-INTERVAL '8 days',now()-INTERVAL '1 day')`, one.ID, a.id)
	enable := func(who client, apply string, want int) []byte {
		t.Helper()
		return who.call("POST", base+"/github-management", `{"apply":`+apply+`}`, want)
	}
	managed := func() int {
		return f.count("SELECT count(*) FROM github_managed_workspaces WHERE workspace_id=$1", one.ID)
	}

	if code(t, enable(a, "false", 409)) != "repository_required" {
		t.Fatal("a workspace without a repository cannot opt in")
	}
	a.call("POST", base+"/repositories", `{"github_repo_id":"101","github_installation_id":"11"}`, 201)
	// The first invitation already reached GitHub; the second never did.
	f.exec(`INSERT INTO invitation_repositories(workspace_id,invitation_id,repository_id,requested_permission,provider_invitation_id,state,attempted_at)
		SELECT i.workspace_id,i.id,r.id,'pull',7,'pending',now() FROM invitations i JOIN repositories r ON r.workspace_id=i.workspace_id WHERE i.workspace_id=$1 AND i.github_username='pending-person'`, one.ID)
	f.exec(`INSERT INTO invitation_repositories(workspace_id,invitation_id,repository_id,requested_permission)
		SELECT i.workspace_id,i.id,r.id,'pull' FROM invitations i JOIN repositories r ON r.workspace_id=i.workspace_id WHERE i.workspace_id=$1 AND i.github_username='stale-person'`, one.ID)
	enable(b, "false", 403) // only an owner may opt in
	enable(x, "false", 404) // not a member
	if managed() != 0 {
		t.Fatal("legacy workspace must not be managed before opt-in")
	}

	preview := decode[managementPreview](t, enable(a, "false", 200))
	if preview.Applied || len(preview.Removed) != 1 || preview.Removed[0].Username != "viewer" || len(preview.Added) != 1 || preview.Added[0].Username != "outsider" || preview.Added[0].NewRole != "viewer" || len(preview.Changed) != 2 || !changedTo(preview, "admin", "member") || !changedTo(preview, "dev", "viewer") {
		t.Fatalf("preview %+v", preview)
	}
	if preview.PendingInvitations != 2 || preview.SentInvitations != 1 || f.count("SELECT count(*) FROM invitations WHERE workspace_id=$1 AND status='pending'", one.ID) != 2 {
		t.Fatalf("preview must report the open invitation without revoking it: %+v", preview)
	}
	if managed() != 0 || f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND removed_at IS NULL", one.ID) != 4 {
		t.Fatal("a preview must not change anything")
	}

	// A GitHub failure while applying leaves the workspace untouched.
	github.set(func() { github.repos[101].access[owner] = repository.Push })
	enable(a, "true", 403)
	github.set(func() { github.repos[101].access[owner] = repository.Admin })
	if managed() != 0 || f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND removed_at IS NULL", one.ID) != 4 {
		t.Fatal("a failed apply must roll back")
	}

	applied := decode[managementPreview](t, enable(a, "true", 200))
	if !applied.Applied || managed() != 1 {
		t.Fatalf("apply %+v", applied)
	}
	if f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND removed_at IS NOT NULL", one.ID, v.id) != 1 ||
		f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND role='viewer' AND removed_at IS NULL", one.ID, c.id) != 1 ||
		f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND role='owner' AND removed_at IS NULL", one.ID, a.id) != 1 {
		t.Fatal("membership does not follow GitHub after opt-in")
	}
	if f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND role='viewer' AND removed_at IS NULL", one.ID, x.id) != 1 {
		t.Fatal("the previewed collaborator was not added")
	}
	if f.count("SELECT count(*) FROM invitation_repositories WHERE workspace_id=$1 AND state='revoked'", one.ID) != 1 || f.count("SELECT count(*) FROM invitation_repositories WHERE workspace_id=$1 AND state='pending' AND provider_invitation_id=7", one.ID) != 1 {
		t.Fatal("only the unattempted invitation repository is revoked; the attempted one keeps its provider id for follow-up")
	}
	if f.count("SELECT count(*) FROM invitations WHERE workspace_id=$1 AND status='pending'", one.ID) != 0 || f.count("SELECT count(*) FROM invitations WHERE workspace_id=$1 AND status='revoked'", one.ID) != 2 {
		t.Fatal("open invitations must be revoked when GitHub takes over")
	}
	if f.count("SELECT count(*) FROM activity_logs WHERE workspace_id=$1 AND action='workspace.github_management_enabled' AND actor_id=$2", one.ID, a.id) != 1 {
		t.Fatal("opt-in must be recorded")
	}
	if code(t, enable(a, "false", 409)) != "already_github_managed" {
		t.Fatal("a managed workspace cannot opt in again")
	}

	// The last repository cannot be disconnected: an empty roster would remove every non-owner member.
	members := func() int {
		return f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND removed_at IS NULL", one.ID)
	}
	before := members()
	var lastRepository uuid.UUID
	if err := f.pool.QueryRow(ctx, "SELECT id FROM repositories WHERE workspace_id=$1 AND state='active'", one.ID).Scan(&lastRepository); err != nil {
		t.Fatal(err)
	}
	if code(t, a.call("DELETE", "repositories/"+lastRepository.String(), "", 409)) != "repository_required" {
		t.Fatal("disconnecting the last repository of a managed workspace must be refused")
	}
	if members() != before || f.count("SELECT count(*) FROM repositories WHERE workspace_id=$1 AND state='active'", one.ID) != 1 {
		t.Fatal("a refused disconnect must change nothing")
	}

	// Reconciliation is reused within the TTL, forgotten when the workspace changes, and repeated afterwards.
	removedDev := func() int {
		return f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND removed_at IS NOT NULL", one.ID, c.id)
	}
	reconcile := func(who client) {
		t.Helper()
		if err := repositories.ReconcileActor(ctx, who.id, false); err != nil {
			t.Fatal(err)
		}
	}
	reconcile(c)
	calls := counting.installs.Load()
	if calls == 0 {
		t.Fatal("the first reconciliation must ask GitHub")
	}
	github.set(func() { delete(github.repos[101].access, dev) }) // GitHub revokes dev
	reconcile(c)
	if counting.installs.Load() != calls || removedDev() != 0 {
		t.Fatal("a reconciliation inside the TTL must not call GitHub or change membership")
	}
	time.Sleep(1300 * time.Millisecond)
	reconcile(c)
	if counting.installs.Load() == calls || removedDev() != 1 {
		t.Fatal("after the TTL the revoked member must be removed")
	}
	reconcile(x)
	calls = counting.installs.Load()
	reconcile(x)
	if counting.installs.Load() != calls {
		t.Fatal("a fresh reconciliation must be reused")
	}
	if _, err := repositories.SyncMembers(ctx, a.id, one.ID, false); err != nil {
		t.Fatal(err)
	}
	reconcile(x)
	if counting.installs.Load() == calls {
		t.Fatal("a workspace change must make the next request reconcile again")
	}

	// A change that lands while a reconciliation is already running must keep that result from being reused.
	time.Sleep(1300 * time.Millisecond)
	counting.during = func() {
		if _, err := repositories.SyncMembers(ctx, a.id, one.ID, false); err != nil {
			t.Error(err)
		}
	}
	reconcile(x)
	calls = counting.installs.Load()
	reconcile(x)
	if counting.installs.Load() == calls {
		t.Fatal("a reconciliation overtaken by a workspace change must not be reused")
	}
}

func changedTo(preview managementPreview, username, role string) bool {
	for _, item := range preview.Changed {
		if item.Username == username && item.NewRole != nil && *item.NewRole == role {
			return true
		}
	}
	return false
}

// Every operation that changes a managed workspace must make the next request reconcile again, even inside the TTL.
// The TTL is long, so a reconciliation after an operation can only come from the cache being forgotten.
func TestReconcileCacheForgottenAfterWorkspaceChangesDisposable(t *testing.T) {
	m := newManagementFixture(t, "REFLINE_GITHUB_CACHE_TEST_DATABASE_URL", time.Hour)
	ctx, f, github, counting, repositories := m.ctx, m.f, m.github, m.counting, m.repositories
	const outsider = 5
	github.set(func() { github.repos[101].access[outsider] = repository.Pull })

	a, x := f.login("owner"), f.login("outsider")
	space := decode[workspace.Workspace](t, a.call("POST", "workspaces", `{"name":"Cache","slug":"cache"}`, 201))
	base := "workspaces/" + space.ID.String()
	a.call("POST", base+"/repositories", `{"github_repo_id":"101","github_installation_id":"11"}`, 201)
	enable := func() { a.call("POST", base+"/github-management", `{"apply":true}`, 200) }
	enable()
	if f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND removed_at IS NULL", space.ID, x.id) != 1 {
		t.Fatal("the GitHub reader must be a member before the cache is exercised")
	}

	reconcile := func() {
		t.Helper()
		if err := repositories.ReconcileActor(ctx, x.id, false); err != nil {
			t.Fatal(err)
		}
	}
	// forgotten proves that op made the next reconciliation ask GitHub even though the previous one is still fresh.
	forgotten := func(name string, op func()) {
		t.Helper()
		reconcile()
		calls := counting.installs.Load()
		reconcile()
		if counting.installs.Load() != calls {
			t.Fatalf("%s: precondition failed, a fresh reconciliation must be reused", name)
		}
		op()
		calls = counting.installs.Load()
		reconcile()
		if counting.installs.Load() == calls {
			t.Fatalf("%s: the workspace change did not make the next request reconcile again", name)
		}
	}

	var web repository.Repository
	f.seedLegacyRepository(space.ID, 102, 11, "acme", "web")
	forgotten("connect", func() {
		web = decode[repository.Repository](t, a.call("POST", base+"/repositories", `{"github_repo_id":"102","github_installation_id":"11"}`, 201))
	})
	forgotten("disconnect", func() {
		a.call("DELETE", "repositories/"+web.ID.String(), "", 200)
	})
	forgotten("sync members", func() {
		a.call("POST", base+"/members/sync", "", 200)
	})
	// Opt-in can only meet a cached entry from an earlier managed period, so the fixture returns the workspace to manual first.
	forgotten("opt-in", func() {
		f.exec("DELETE FROM github_managed_workspaces WHERE workspace_id=$1", space.ID)
		enable()
	})
}
