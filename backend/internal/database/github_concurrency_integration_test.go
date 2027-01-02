//go:build integration

package database

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/health"
	"refline/backend/internal/member"
	"refline/backend/internal/repository"
	"refline/backend/internal/task"
	"refline/backend/internal/workspace"
)

// observedGitHub runs a hook around every GitHub read.
type observedGitHub struct {
	*fakeGitHub
	calls  atomic.Int32
	before func(ctx context.Context)
	// afterRoster runs once, after the next collaborator page was read, to model a newer change by another server instance.
	afterRoster func()
}

func (o *observedGitHub) observe(ctx context.Context) {
	o.calls.Add(1)
	if o.before != nil {
		o.before(ctx)
	}
}

func (o *observedGitHub) Installations(ctx context.Context, token string) ([]int64, error) {
	o.observe(ctx)
	return o.fakeGitHub.Installations(ctx, token)
}

func (o *observedGitHub) InstallationRepositories(ctx context.Context, token string, installation int64, page int) ([]repository.Remote, bool, error) {
	o.observe(ctx)
	return o.fakeGitHub.InstallationRepositories(ctx, token, installation, page)
}

func (o *observedGitHub) Repository(ctx context.Context, token, owner, name string) (repository.Remote, error) {
	o.observe(ctx)
	return o.fakeGitHub.Repository(ctx, token, owner, name)
}

func (o *observedGitHub) Collaborators(ctx context.Context, token, owner, name string, page int) ([]repository.Collaborator, bool, error) {
	o.observe(ctx)
	items, more, err := o.fakeGitHub.Collaborators(ctx, token, owner, name, page)
	if hook := o.afterRoster; hook != nil {
		o.afterRoster = nil
		hook()
	}
	return items, more, err
}

func (o *observedGitHub) RemoveCollaborator(ctx context.Context, token, owner, name, username string) error {
	o.observe(ctx)
	return o.fakeGitHub.RemoveCollaborator(ctx, token, owner, name, username)
}

func (o *observedGitHub) IsCollaborator(ctx context.Context, token, owner, name, username string) (bool, error) {
	o.observe(ctx)
	return o.fakeGitHub.IsCollaborator(ctx, token, owner, name, username)
}

// observedFixture serves the production route wiring, including the membership middleware, over an observed GitHub.
type observedFixture struct {
	managementFixture
	observed *observedGitHub
	service  *repository.Service
}

func newObservedFixture(t *testing.T, env string, ttl time.Duration) observedFixture {
	t.Helper()
	m := newManagementFixture(t, env, ttl)
	observed := &observedGitHub{fakeGitHub: m.github}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	service := repository.NewService(m.f.pool, observed, m.f.auth, "refline-test", logger)
	service.SetReconcileTTL(ttl)
	handler := auth.NewHandler(m.f.auth, false, logger)
	router := health.NewRouter(m.f.pool, logger)
	handler.Register(router)
	require := service.RequireGitHubMembership(handler.Require)
	workspace.NewService(m.f.pool, logger).RegisterReadAndUpdate(router, require)
	service.Register(router, require)
	service.RegisterManagedCreation(router, require)
	member.NewService(m.f.pool, observed, m.f.auth, logger).WithWorkspaceForget(service.ForgetWorkspace).Register(router, require)
	task.NewService(m.f.pool, service, logger).Register(router, require)
	activity.NewService(m.f.pool, service, logger).Register(router, require)
	m.f.router = router
	return observedFixture{managementFixture: m, observed: observed, service: service}
}

func (o observedFixture) managed(t *testing.T, owner client, slug, repo, installation string) uuid.UUID {
	t.Helper()
	body := fmt.Sprintf(`{"name":%q,"slug":%q,"github_repo_id":%q,"github_installation_id":%q}`, slug, slug, repo, installation)
	id := decode[workspace.Workspace](t, owner.call("POST", "workspaces", body, 201)).ID
	if o.f.count("SELECT count(*) FROM activity_logs WHERE workspace_id=$1 AND action='workspace.created' AND actor_id=$2 AND resource_id=$1", id, owner.id) != 1 {
		t.Fatal("creating a workspace must record one activity event")
	}
	return id
}

func (o observedFixture) role(space, user uuid.UUID) int {
	return o.f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND removed_at IS NULL", space, user)
}

// Two workspaces that share collaborators must be able to synchronize at the same time.
func TestConcurrentSyncsWithSharedCollaboratorsDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_SHARED_ROSTER_TEST_DATABASE_URL", time.Hour)
	o.github.set(func() {
		for i := int64(0); i < 60; i++ {
			o.github.users[fmt.Sprintf("shared-%d", i)] = 1000 + i
			o.github.repos[101].access[1000+i] = repository.Pull
			o.github.repos[102].access[1000+i] = repository.Pull
		}
	})
	owner := o.f.login("owner")
	spaces := []uuid.UUID{o.managed(t, owner, "shared-one", "101", "11"), o.managed(t, owner, "shared-two", "102", "11")}
	var wg sync.WaitGroup
	failures := make(chan error, 60)
	for _, space := range spaces {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 25 {
				if _, err := o.service.SyncMembers(o.ctx, owner.id, space, false); err != nil {
					failures <- err
				}
			}
		}()
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Fatalf("a concurrent sync failed: %v", err)
	}
	for _, space := range spaces {
		if got := o.f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND removed_at IS NULL AND role='viewer'", space); got < 60 {
			t.Fatalf("every shared collaborator must be a viewer: %d", got)
		}
	}
}

// GitHub can take seconds to answer. No request may keep a database connection while it waits.
func TestGitHubCallsHoldNoConnectionDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_CONNECTION_TEST_DATABASE_URL", 0)
	owner, dev := o.f.login("owner"), o.f.login("dev")
	var operation string
	held := map[string]int32{}
	o.observed.before = func(context.Context) {
		if n := o.f.pool.Stat().AcquiredConns(); n > 0 {
			held[operation] = n
		}
	}
	run := func(name string, request func()) {
		t.Helper()
		operation = name
		calls := o.observed.calls.Load()
		request()
		if o.observed.calls.Load() == calls {
			t.Fatalf("%s: precondition failed, the operation must call GitHub", name)
		}
	}
	var space uuid.UUID
	run("create", func() { space = o.managed(t, owner, "connections", "101", "11") })
	base := "workspaces/" + space.String()
	run("sync", func() { owner.call("POST", base+"/members/sync", "", 200) })
	run("reconcile", func() { dev.call("GET", base, "", 200) })
	var web repository.Repository
	o.f.seedLegacyRepository(space, 102, 11, "acme", "web")
	run("connect", func() {
		web = decode[repository.Repository](t, owner.call("POST", base+"/repositories", `{"github_repo_id":"102","github_installation_id":"11"}`, 201))
	})
	run("disconnect", func() { owner.call("DELETE", "repositories/"+web.ID.String(), "", 200) })
	o.f.exec("DELETE FROM github_managed_workspaces WHERE workspace_id=$1", space)
	run("enable management", func() { owner.call("POST", base+"/github-management", `{"apply":true}`, 200) })
	if len(held) > 0 {
		t.Fatalf("operations that hold a database connection during a GitHub call: %v", held)
	}
}

func TestSlowMemberSyncsLeaveOtherRequestsResponsiveDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_SLOW_SYNC_TEST_DATABASE_URL", time.Hour)
	owner := o.f.login("owner")
	const syncs = 12 // more than the ten pooled connections
	var spaces []uuid.UUID
	for i := range syncs {
		spaces = append(spaces, o.managed(t, owner, fmt.Sprintf("slow-%d", i), "101", "11"))
	}
	release := make(chan struct{})
	o.observed.before = func(context.Context) { <-release }
	calls := o.observed.calls.Load()
	errs := make(chan error, syncs)
	for _, space := range spaces {
		go func() { _, err := o.service.SyncMembers(o.ctx, owner.id, space, false); errs <- err }()
	}
	for deadline := time.Now().Add(3 * time.Second); o.observed.calls.Load() < calls+syncs && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	started := time.Now()
	status := owner.send("GET", "me", "").Code
	elapsed := time.Since(started)
	close(release)
	for range syncs {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if status != 200 || elapsed > 2*time.Second {
		t.Fatalf("GET /me during %d slow syncs: status %d after %s", syncs, status, elapsed)
	}
}

// A result that GitHub returned before a newer change must not bring back access which that change removed.
func TestOlderGitHubResultNeverRestoresAccessDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_STALE_RESULT_TEST_DATABASE_URL", 0)
	const devID = 3
	owner, dev := o.f.login("owner"), o.f.login("dev")
	space := o.managed(t, owner, "stale-result", "101", "11")
	if o.role(space, dev.id) != 1 {
		t.Fatal("precondition: dev is a member")
	}
	// Another instance sees the revocation and removes the member while this one still holds the older answer.
	revoke := func() {
		delete(o.github.repos[101].access, devID)
		if _, err := o.f.pool.Exec(o.ctx, "UPDATE workspace_members SET removed_at=now() WHERE workspace_id=$1 AND user_id=$2", space, dev.id); err != nil {
			t.Error(err)
		}
	}
	restore := func() {
		o.github.set(func() { o.github.repos[101].access[devID] = repository.Pull })
		if err := o.service.ReconcileActor(o.ctx, dev.id, false); err != nil || o.role(space, dev.id) != 1 {
			t.Fatalf("precondition: access is restored: %v", err)
		}
	}
	o.github.set(func() { o.github.onScan = revoke })
	if err := o.service.ReconcileActor(o.ctx, dev.id, false); err != nil {
		t.Fatal(err)
	}
	if o.role(space, dev.id) != 0 {
		t.Fatal("reconciliation restored revoked access from an older GitHub answer")
	}
	restore()
	o.observed.afterRoster = func() { o.github.set(revoke) }
	if _, err := o.service.SyncMembers(o.ctx, owner.id, space, false); err != nil {
		t.Fatal(err)
	}
	if o.role(space, dev.id) != 0 {
		t.Fatal("a member sync restored revoked access from an older GitHub answer")
	}
}

// A page load sends several requests at once. They share one reconciliation.
func TestParallelRequestsShareOneReconciliationDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_PARALLEL_TEST_DATABASE_URL", time.Hour)
	owner, dev := o.f.login("owner"), o.f.login("dev")
	space := o.managed(t, owner, "parallel", "101", "11")
	base := "workspaces/" + space.String()
	o.observed.before = func(context.Context) { time.Sleep(50 * time.Millisecond) }
	calls := o.observed.calls.Load()
	statuses := make(chan int, 6)
	for range 6 {
		go func() { statuses <- dev.send("GET", base, "").Code }()
	}
	for range 6 {
		if status := <-statuses; status != 200 {
			t.Fatalf("status %d", status)
		}
	}
	if got := o.observed.calls.Load() - calls; got != 2 {
		t.Fatalf("six parallel requests made %d GitHub calls, want one installation list and one scan", got)
	}
}

// Listing workspaces must not depend on workspaces that the user cannot reach.
func TestWorkspaceListIgnoresUnrelatedWorkspacesDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_DISCOVERY_TEST_DATABASE_URL", time.Hour)
	const outsiderID = 5
	o.github.set(func() {
		o.github.repos[103] = &fakeRepo{owner: "other", name: "shared", installation: 12, access: map[int64]repository.Permission{1: repository.Admin, outsiderID: repository.Pull}, invitations: map[int64]int64{}}
	})
	owner, outsider := o.f.login("owner"), o.f.login("outsider")
	for i := range 8 {
		o.managed(t, owner, fmt.Sprintf("unrelated-%d", i), "101", "11")
	}
	reachable := []uuid.UUID{o.managed(t, owner, "reachable-0", "103", "12"), o.managed(t, owner, "reachable-1", "103", "12")}
	o.f.exec("DELETE FROM workspace_members WHERE user_id=$1", outsider.id) // discovery has to add the membership

	calls := o.observed.calls.Load()
	page := decode[workspace.Page](t, outsider.call("GET", "workspaces", "", 200))
	if len(page.Items) != 2 || page.Items[0].ID != reachable[0] || page.Items[1].ID != reachable[1] {
		t.Fatalf("discovery must add both reachable workspaces and nothing else: %+v", page.Items)
	}
	if got := o.observed.calls.Load() - calls; got != 2 {
		t.Fatalf("discovery made %d GitHub calls, want one installation list and one shared scan", got)
	}
	// The first request also wrote the new memberships, so the baseline is a repeated one with an empty cache.
	repeat := func() int64 {
		o.service.SetReconcileTTL(time.Hour)
		queries := o.f.pool.Stat().AcquireCount()
		outsider.call("GET", "workspaces", "", 200)
		return o.f.pool.Stat().AcquireCount() - queries
	}
	small := repeat()
	for i := range 20 {
		o.managed(t, owner, fmt.Sprintf("more-%d", i), "101", "11")
	}
	if large := repeat(); large > small {
		t.Fatalf("20 more unrelated workspaces raised the database work from %d to %d", small, large)
	}
}

// One workspace that GitHub cannot confirm is withheld. The others keep working.
func TestUnverifiedWorkspaceDoesNotBlockOthersDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_ISOLATION_TEST_DATABASE_URL", 0)
	const devID = 3
	o.github.set(func() {
		o.github.repos[103] = &fakeRepo{owner: "other", name: "broken", installation: 12, access: map[int64]repository.Permission{1: repository.Admin, devID: repository.Pull}, invitations: map[int64]int64{}}
	})
	owner, dev := o.f.login("owner"), o.f.login("dev")
	healthy, broken := o.managed(t, owner, "healthy", "101", "11"), o.managed(t, owner, "broken", "103", "12")
	brokenRepo := decode[repository.Page[repository.Repository]](t, owner.call("GET", "workspaces/"+broken.String()+"/repositories", "", 200)).Items[0].ID
	healthyRepo := decode[repository.Page[repository.Repository]](t, owner.call("GET", "workspaces/"+healthy.String()+"/repositories", "", 200)).Items[0].ID
	o.github.set(func() {
		o.github.scanFault = func(installation int64) error {
			if installation == 12 {
				return apperr.ProviderUnavailable
			}
			return nil
		}
	})
	page := decode[workspace.Page](t, dev.call("GET", "workspaces", "", 200))
	if len(page.Items) != 1 || page.Items[0].ID != healthy || !page.Incomplete {
		t.Fatalf("the list must hold only the verified workspace and say that it is incomplete: %+v", page)
	}
	dev.call("GET", "workspaces/"+healthy.String(), "", 200)
	dev.call("GET", "repositories/"+healthyRepo.String(), "", 200)
	dev.call("GET", "workspaces/"+broken.String(), "", 502)
	dev.call("GET", "repositories/"+brokenRepo.String(), "", 502)
	dev.call("GET", "tasks/"+uuid.Must(uuid.NewV7()).String(), "", 502) // the workspace cannot be determined
	if o.role(broken, dev.id) != 1 {
		t.Fatal("a GitHub failure must not remove a member")
	}
	// An ID in a workspace of others must look like an ID that does not exist.
	foreign := o.managed(t, owner, "foreign", "102", "11")
	foreignRepo := decode[repository.Page[repository.Repository]](t, owner.call("GET", "workspaces/"+foreign.String()+"/repositories", "", 200)).Items[0].ID
	dev.call("GET", "repositories/"+foreignRepo.String(), "", 502)
	// A stranger must not learn that an unverified workspace exists.
	outsider := o.f.login("outsider")
	o.github.set(func() { o.github.repos[103].access[5] = repository.Pull })
	if page := decode[workspace.Page](t, outsider.call("GET", "workspaces", "", 200)); len(page.Items) != 0 || page.Incomplete {
		t.Fatalf("an unverified workspace of others was disclosed: %+v", page)
	}
	o.github.set(func() { o.github.scanFault = nil })
	if page := decode[workspace.Page](t, dev.call("GET", "workspaces", "", 200)); len(page.Items) != 2 || page.Incomplete {
		t.Fatalf("both workspaces return once GitHub answers: %+v", page)
	}
	// A failure to list installations leaves nothing verified.
	o.github.set(func() { o.github.listFault = errors.Join(apperr.ProviderUnavailable) })
	dev.call("GET", "workspaces", "", 502)
	// Requests that fail the check with GitHub count too, and requests over the limit do not reach GitHub.
	listed := func() (total int) {
		o.github.set(func() { total = o.github.listed })
		return total
	}
	for _, target := range []struct{ method, path string }{
		{"GET", "workspaces"}, {"POST", "workspaces"}, {"GET", "workspaces/" + healthy.String() + "/tasks"}, {"GET", "workspaces/" + healthy.String() + "/activity"},
	} {
		before, refused := listed(), 0
		// More than two full windows, because the minute can change during the loop.
		for range 250 {
			if dev.send(target.method, target.path, "").Code == 429 {
				refused++
			}
		}
		// Each request within the limit lists the installations once.
		if sent := listed() - before; refused == 0 || sent != 250-refused {
			t.Errorf("%s %s: %d requests were refused and %d reached GitHub", target.method, target.path, refused, sent)
		}
		if code := owner.send(target.method, target.path, "").Code; code != 502 {
			t.Errorf("%s %s: another user was limited too: %d", target.method, target.path, code)
		}
	}
}

func TestManagementRejectsInvalidJSONDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_INVALID_JSON_TEST_DATABASE_URL", time.Hour)
	owner := o.f.login("owner")
	space := o.managed(t, owner, "invalid-json", "101", "11")
	owner.call("POST", "workspaces/"+space.String()+"/github-management", `{bad`, 400)
}

func TestTaskListStartsWithNewestDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_TASK_ORDER_TEST_DATABASE_URL", time.Hour)
	owner := o.f.login("owner")
	base := "workspaces/" + o.managed(t, owner, "task-order", "101", "11").String()
	repo := decode[repository.Page[repository.Repository]](t, owner.call("GET", base+"/repositories", "", 200)).Items[0].ID
	for i := 1; i <= 5; i++ {
		owner.call("POST", base+"/tasks", fmt.Sprintf(`{"repository_id":%q,"title":"Task %d","task_type":"fix"}`, repo, i), 201)
	}
	var seen []string
	path := base + "/tasks?limit=2"
	for {
		page := decode[task.Page](t, owner.call("GET", path, "", 200))
		for _, item := range page.Items {
			seen = append(seen, item.DisplayID)
		}
		if page.NextCursor == nil {
			break
		}
		path = base + "/tasks?limit=2&cursor=" + *page.NextCursor
	}
	if got := fmt.Sprint(seen); got != "[REF-005 REF-004 REF-003 REF-002 REF-001]" {
		t.Fatalf("tasks must be listed newest first without gaps or repeats: %s", got)
	}
}

// Activity is recorded at most once a minute, so ordinary requests do not write to the session row.
func TestSessionActivityIsThrottledDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_SESSION_TEST_DATABASE_URL", time.Hour)
	owner := o.f.login("owner")
	seen := func(query string) int { return o.f.count("SELECT count(*) FROM sessions WHERE "+query+" AND user_id=$1", owner.id) }
	o.f.exec("UPDATE sessions SET created_at=now()-interval '3 hours', expires_at=now()-interval '3 hours'+interval '168 hours', last_seen_at=now()-interval '30 seconds' WHERE user_id=$1", owner.id)
	owner.call("GET", "me", "", 200)
	if seen("last_seen_at < now()-interval '25 seconds'") != 1 {
		t.Fatal("a recently seen session must not be written again")
	}
	o.f.exec("UPDATE sessions SET last_seen_at=now()-interval '2 minutes' WHERE user_id=$1", owner.id)
	owner.call("GET", "me", "", 200)
	if seen("last_seen_at > now()-interval '10 seconds'") != 1 {
		t.Fatal("older activity must be recorded")
	}
	o.f.exec("UPDATE sessions SET created_at=now()-interval '30 hours', expires_at=now()-interval '30 hours'+interval '168 hours', last_seen_at=now()-interval '25 hours' WHERE user_id=$1", owner.id)
	owner.call("GET", "me", "", 401)
}

// removeMember ends a membership the way another server instance does.
func (o observedFixture) removeMember(t *testing.T, space, user uuid.UUID) {
	t.Helper()
	if _, err := o.f.pool.Exec(o.ctx, "UPDATE workspace_members SET removed_at=now() WHERE workspace_id=$1 AND user_id=$2", space, user); err != nil {
		t.Error(err)
	}
}

// Workspaces in one installation share a scan. The scan must not be applied to a state that is newer than itself.
func TestSharedScanNeverRestoresAccessDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_SHARED_SCAN_TEST_DATABASE_URL", 0)
	const devID = 3
	o.github.set(func() { o.github.repos[102].access[devID] = repository.Pull })
	owner, dev := o.f.login("owner"), o.f.login("dev")
	first, second := o.managed(t, owner, "scan-one", "101", "11"), o.managed(t, owner, "scan-two", "102", "11")
	if o.role(first, dev.id) != 1 || o.role(second, dev.id) != 1 {
		t.Fatal("precondition: dev is a member of both workspaces")
	}
	o.github.set(func() {
		o.github.onScan = func() {
			o.github.set(func() { delete(o.github.repos[102].access, devID) })
			o.removeMember(t, second, dev.id)
		}
	})
	if err := o.service.ReconcileActor(o.ctx, dev.id, false); err != nil {
		t.Fatal(err)
	}
	if o.role(first, dev.id) != 1 || o.role(second, dev.id) != 0 {
		t.Fatal("a shared scan restored access that was revoked after it was read")
	}

	// A repository that moves to another installation during the scan keeps its members.
	o.github.set(func() {
		o.github.onScan = func() {
			o.github.set(func() { o.github.repos[101].installation = 12 })
			if _, err := o.f.pool.Exec(o.ctx, "UPDATE github_installations SET github_installation_id=12 WHERE workspace_id=$1", first); err != nil {
				t.Error(err)
			}
		}
	})
	if err := o.service.ReconcileActor(o.ctx, dev.id, false); err != nil {
		t.Fatal(err)
	}
	if o.role(first, dev.id) != 1 {
		t.Fatal("a retry with an outdated installation list removed a member")
	}
}

// A webhook reports a change through the epoch only. An answer from before it must not grant or raise access.
func TestEpochBumpDiscardsOlderAnswerDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_EPOCH_RECHECK_TEST_DATABASE_URL", 0)
	const devID = 3
	owner, dev := o.f.login("owner"), o.f.login("dev")
	space := o.managed(t, owner, "epoch-recheck", "101", "11")
	webhook := func(permission repository.Permission) func() {
		return func() {
			o.github.set(func() { o.github.repos[101].access[devID] = permission })
			if _, err := o.f.pool.Exec(o.ctx, "UPDATE github_managed_workspaces SET membership_epoch=membership_epoch+1 WHERE workspace_id=$1", space); err != nil {
				t.Error(err)
			}
		}
	}
	viewers := func() int {
		return o.f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND removed_at IS NULL AND role='viewer'", space, dev.id)
	}
	sync := func() error { _, err := o.service.SyncMembers(o.ctx, owner.id, space, false); return err }
	reconcile := func() error { return o.service.ReconcileActor(o.ctx, dev.id, false) }
	for _, run := range []struct {
		name    string
		hook    func(func())
		refresh func() error
	}{
		{"reconciliation", func(f func()) { o.github.set(func() { o.github.onScan = f }) }, reconcile},
		{"member sync", func(f func()) { o.observed.afterRoster = f }, sync},
	} {
		o.github.set(func() { o.github.repos[101].access[devID] = repository.Admin })
		run.hook(webhook(repository.Pull))
		if err := run.refresh(); err != nil {
			t.Fatalf("%s: %v", run.name, err)
		}
		if viewers() != 1 {
			t.Fatalf("%s raised a role from an answer older than the webhook", run.name)
		}
		o.removeMember(t, space, dev.id)
		run.hook(webhook(repository.None))
		if err := run.refresh(); err != nil {
			t.Fatalf("%s: %v", run.name, err)
		}
		if o.role(space, dev.id) != 0 {
			t.Fatalf("%s granted access from an answer older than the webhook", run.name)
		}
		o.github.set(func() { o.github.repos[101].access[devID] = repository.Pull })
		if err := reconcile(); err != nil || viewers() != 1 {
			t.Fatalf("precondition: dev is a viewer again: %v", err)
		}
	}
	// A sync that webhooks overtake on every attempt reports a conflict and writes nothing.
	reads := 0
	var overtake func()
	overtake = func() {
		reads++
		webhook(repository.Admin)()
		o.observed.afterRoster = overtake
	}
	o.observed.afterRoster = overtake
	owner.call("POST", "workspaces/"+space.String()+"/members/sync", "", 409)
	o.observed.afterRoster = nil
	if reads != 3 || viewers() != 1 {
		t.Fatalf("an overtaken sync must stop after three reads and change no member: %d reads", reads)
	}
}

// Connecting or disconnecting a repository must not apply a roster that is older than a finished member sync.
func TestRepositoryChangesRespectNewerSyncDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_CHANGE_SYNC_TEST_DATABASE_URL", time.Hour)
	const devID = 3
	owner, dev := o.f.login("owner"), o.f.login("dev")
	space := o.managed(t, owner, "change-sync", "101", "11")
	base := "workspaces/" + space.String()
	o.f.seedLegacyRepository(space, 102, 11, "acme", "web")
	o.f.exec("INSERT INTO github_managed_workspaces (workspace_id) VALUES ($1) ON CONFLICT DO NOTHING", space)
	var web repository.Repository
	for _, run := range []struct {
		name   string
		change func()
	}{
		{"connect", func() {
			web = decode[repository.Repository](t, owner.call("POST", base+"/repositories", `{"github_repo_id":"102","github_installation_id":"11"}`, 201))
		}},
		{"disconnect", func() { owner.call("DELETE", "repositories/"+web.ID.String(), "", 200) }},
	} {
		o.github.set(func() { o.github.repos[101].access[devID] = repository.Pull })
		o.removeMember(t, space, dev.id)
		fired := false
		o.observed.afterRoster = func() {
			fired = true
			o.github.set(func() { delete(o.github.repos[101].access, devID) })
			if _, err := o.f.pool.Exec(o.ctx, "UPDATE github_managed_workspaces SET roster_synced_at=now() WHERE workspace_id=$1", space); err != nil {
				t.Error(err)
			}
		}
		run.change()
		if !fired {
			t.Fatalf("%s: precondition, the change reads the roster", run.name)
		}
		if o.role(space, dev.id) != 0 {
			t.Fatalf("%s restored access from a roster older than a finished sync", run.name)
		}
	}
}

// Many requests of one user with an expiring token must not fill the connection pool while GitHub renews it.
func TestTokenRefreshUsesOneConnectionDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_TOKEN_REFRESH_TEST_DATABASE_URL", time.Hour)
	dev := o.f.login("dev")
	o.f.exec("UPDATE github_user_tokens SET access_expires_at=now()+interval '1 minute' WHERE user_id=$1", dev.id)
	entered, release := make(chan struct{}, 20), make(chan struct{})
	o.github.set(func() {
		o.github.refresh = func() (auth.Token, error) {
			entered <- struct{}{}
			<-release
			o.github.tokens["renewed"] = 3
			return auth.Token{Access: "renewed", AccessExpiresAt: time.Now().Add(8 * time.Hour), Refresh: "next", RefreshExpiresAt: time.Now().Add(time.Hour * 4000)}, nil
		}
	})
	const requests = 12 // more than the ten pooled connections
	results := make(chan string, requests)
	for range requests {
		go func() {
			token, err := o.f.auth.GitHubToken(o.ctx, dev.id)
			if err != nil {
				token = err.Error()
			}
			results <- token
		}()
	}
	<-entered
	time.Sleep(300 * time.Millisecond) // let the other requests reach their wait
	held := o.f.pool.Stat().AcquiredConns()
	close(release)
	for range requests {
		if got := <-results; got != "renewed" {
			t.Fatalf("every request must receive the renewed token: %s", got)
		}
	}
	if held > 1 || len(entered) != 0 {
		t.Fatalf("one renewal must hold one connection: %d held, %d further renewals", held, len(entered))
	}
}

// A sign-out waits for a renewal of the token. Meanwhile it must not stop others from recording what the user did, but
// a sign-in must wait for it.
func TestSignOutLocksDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_SIGN_OUT_TEST_DATABASE_URL", time.Hour)
	waits := func(t *testing.T) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); o.f.count("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'") == 0; {
			if time.Now().After(deadline) {
				t.Fatal("the request does not wait")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	tokens := func(id uuid.UUID) int {
		return o.f.count("SELECT count(*) FROM github_user_tokens WHERE user_id=$1", id)
	}

	t.Run("a sign-out during a renewal does not block a reference to the user", func(t *testing.T) {
		dev := o.f.login("dev")
		renewal, err := o.f.pool.Begin(o.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer renewal.Rollback(o.ctx)
		if _, err := sqlc.New(renewal).LockGitHubToken(o.ctx, dev.id); err != nil {
			t.Fatal(err)
		}
		signedOut := make(chan error, 1)
		go func() { signedOut <- o.f.auth.Logout(o.ctx, dev.session) }()
		waits(t)
		// A foreign key to the user takes this lock, for example when a merge is recorded.
		_, blocked := o.f.pool.Exec(o.ctx, "SELECT 1 FROM users WHERE id=$1 FOR KEY SHARE NOWAIT", dev.id)
		if err := renewal.Commit(o.ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-signedOut; err != nil || tokens(dev.id) != 0 {
			t.Fatalf("sign-out: %v, %d tokens left", err, tokens(dev.id))
		}
		if blocked != nil {
			t.Fatalf("the sign-out blocks a reference to the user: %v", blocked)
		}
	})

	t.Run("a sign-in waits for a sign-out and keeps its new token", func(t *testing.T) {
		dev := o.f.login("dev")
		location, browser, err := o.f.auth.Begin(o.ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := url.Parse(location)
		if err != nil {
			t.Fatal(err)
		}
		signOut, err := o.f.pool.Begin(o.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer signOut.Rollback(o.ctx)
		q, hash := sqlc.New(signOut), sha256.Sum256([]byte(dev.session))
		if _, err := q.LockSessionUser(o.ctx, hash[:]); err != nil {
			t.Fatal(err)
		}
		signedIn := make(chan error, 1)
		go func() {
			_, _, err := o.f.auth.Complete(o.ctx, parsed.Query().Get("state"), browser, "dev", "")
			signedIn <- err
		}()
		waits(t)
		if err := errors.Join(q.RevokeSession(o.ctx, hash[:]), q.DeleteUnusedGitHubToken(o.ctx, dev.id), signOut.Commit(o.ctx)); err != nil {
			t.Fatal(err)
		}
		if err := <-signedIn; err != nil || tokens(dev.id) != 1 {
			t.Fatalf("sign-in: %v, %d tokens, want 1", err, tokens(dev.id))
		}
	})
}
