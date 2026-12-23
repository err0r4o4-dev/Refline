//go:build integration

package database

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"refline/backend/internal/repository"
	"refline/backend/internal/workspace"
	"refline/backend/migrations"
)

// The epoch columns are additive: they start at zero and a rollback to the previous migration keeps managed workspaces.
func TestMembershipEpochColumnsDisposable(t *testing.T) {
	m := newManagementFixture(t, "REFLINE_GITHUB_EPOCH_MIGRATION_TEST_DATABASE_URL", time.Second)
	f := m.f
	owner := f.login("owner")
	space := decode[workspace.Workspace](t, owner.call("POST", "workspaces", `{"name":"Epoch","slug":"epoch"}`, 201))
	f.exec("INSERT INTO github_managed_workspaces(workspace_id) VALUES($1)", space.ID)

	state := func() int {
		return f.count(`SELECT count(*) FROM github_managed_workspaces WHERE workspace_id=$1
			AND membership_epoch=0 AND roster_synced_epoch=0 AND roster_synced_at IS NULL`, space.ID)
	}
	if state() != 1 {
		t.Fatal("a managed workspace must start with epoch 0, synced epoch 0 and no sync time")
	}

	db, err := sql.Open("pgx", f.pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.DownTo(f.ctx, 8); err != nil {
		t.Fatal("rollback of the epoch migration", err)
	}
	if f.count("SELECT count(*) FROM github_managed_workspaces WHERE workspace_id=$1", space.ID) != 1 {
		t.Fatal("rolling back must keep managed workspaces")
	}
	if _, err := migrator.Up(f.ctx); err != nil {
		t.Fatal("reapply of the epoch migration", err)
	}
	if state() != 1 {
		t.Fatal("reapplying must keep the managed workspace with default epoch values")
	}
}

// A webhook handled by another server instance bumps the epoch in PostgreSQL. This instance must then reconcile again
// even though its own reuse window (an hour here) has not passed.
func TestReconcileRepeatsAfterEpochBumpDisposable(t *testing.T) {
	m := newManagementFixture(t, "REFLINE_GITHUB_EPOCH_CACHE_TEST_DATABASE_URL", time.Hour)
	ctx, f, github, counting, repositories := m.ctx, m.f, m.github, m.counting, m.repositories
	const outsider = 5
	github.set(func() { github.repos[101].access[outsider] = repository.Pull })

	a, x := f.login("owner"), f.login("outsider")
	space := decode[workspace.Workspace](t, a.call("POST", "workspaces", `{"name":"Epoch","slug":"epoch-cache"}`, 201))
	base := "workspaces/" + space.ID.String()
	a.call("POST", base+"/repositories", `{"github_repo_id":"101","github_installation_id":"11"}`, 201)
	a.call("POST", base+"/github-management", `{"apply":true}`, 200)
	active := func() int {
		return f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND removed_at IS NULL", space.ID, x.id)
	}
	reconcile := func() {
		t.Helper()
		if err := repositories.ReconcileActor(ctx, x.id, false); err != nil {
			t.Fatal(err)
		}
	}
	if active() != 1 {
		t.Fatal("the GitHub reader must be a member before the cache is exercised")
	}
	reconcile()
	calls := counting.installs.Load()
	reconcile()
	if counting.installs.Load() != calls {
		t.Fatal("precondition failed: a fresh reconciliation must be reused")
	}

	github.set(func() { delete(github.repos[101].access, outsider) })
	reconcile()
	if active() != 1 {
		t.Fatal("inside the reuse window the cached result stands until something invalidates it")
	}

	f.exec("UPDATE github_managed_workspaces SET membership_epoch = membership_epoch + 1 WHERE workspace_id=$1", space.ID)
	reconcile()
	if counting.installs.Load() == calls {
		t.Fatal("an epoch bump must make the next request ask GitHub again")
	}
	if active() != 0 {
		t.Fatal("the member whose GitHub access was revoked must be removed once the epoch changed")
	}
}

// epochFixture has three managed workspaces: one and two share installation 11 (repositories 101 and 102),
// three uses installation 12 (repository 103).
type epochFixture struct {
	m               managementFixture
	one, two, three uuid.UUID
}

func newEpochFixture(t *testing.T, env string) epochFixture {
	t.Helper()
	m := newManagementFixture(t, env, time.Hour)
	const owner = 1
	m.github.set(func() {
		m.github.repos[103] = &fakeRepo{owner: "acme", name: "other", organization: true, installation: 12,
			access: map[int64]repository.Permission{owner: repository.Admin}, invitations: map[int64]int64{}}
	})
	a := m.f.login("owner")
	connect := func(slug, repo, installation string) uuid.UUID {
		space := decode[workspace.Workspace](t, a.call("POST", "workspaces", `{"name":"`+slug+`","slug":"`+slug+`"}`, 201))
		base := "workspaces/" + space.ID.String()
		a.call("POST", base+"/repositories", `{"github_repo_id":"`+repo+`","github_installation_id":"`+installation+`"}`, 201)
		a.call("POST", base+"/github-management", `{"apply":true}`, 200)
		return space.ID
	}
	return epochFixture{m: m, one: connect("epoch-one", "101", "11"), two: connect("epoch-two", "102", "11"), three: connect("epoch-three", "103", "12")}
}

func (e epochFixture) epochs() [3]int {
	var out [3]int
	for i, id := range []uuid.UUID{e.one, e.two, e.three} {
		out[i] = e.m.f.count("SELECT membership_epoch FROM github_managed_workspaces WHERE workspace_id=$1", id)
	}
	return out
}

func (e epochFixture) deliver(event, delivery, body string, want int) {
	e.m.f.deliver(event, delivery, body, e.m.f.secret, want)
}

func memberEvent(action string, installation, repo int) string {
	return `{"action":"` + action + `","installation":{"id":` + strconv.Itoa(installation) + `},"repository":{"id":` + strconv.Itoa(repo) + `,"name":"x","default_branch":"main","owner":{"login":"acme"}}}`
}

// Every GitHub change that can alter who may use a workspace bumps the epoch of that workspace only.
func TestWebhookBumpsEpochOnlyForAffectedWorkspacesDisposable(t *testing.T) {
	e := newEpochFixture(t, "REFLINE_GITHUB_EPOCH_WEBHOOK_TEST_DATABASE_URL")
	if got := e.epochs(); got != [3]int{0, 0, 0} {
		t.Fatalf("epochs start at zero: %v", got)
	}
	// A collaborator change on repository 101 reaches only the workspace that connected it, not the one on repository 102
	// in the same installation.
	e.deliver("member", "m-1", memberEvent("removed", 11, 101), 202)
	if got := e.epochs(); got != [3]int{1, 0, 0} {
		t.Fatalf("member.removed on repository 101: %v", got)
	}
	e.deliver("member", "m-2", memberEvent("edited", 11, 101), 202)
	e.deliver("member", "m-3", memberEvent("added", 11, 101), 202)
	if got := e.epochs(); got != [3]int{3, 0, 0} {
		t.Fatalf("member.edited and member.added each bump once: %v", got)
	}
	// A member event for the same repository ID under another installation matches no workspace.
	e.deliver("member", "m-4", memberEvent("removed", 99, 101), 202)
	if got := e.epochs(); got != [3]int{3, 0, 0} {
		t.Fatalf("an unrelated installation must not bump: %v", got)
	}
	e.deliver("installation_repositories", "r-1", `{"action":"removed","installation":{"id":11},"repositories_removed":[{"id":102}]}`, 202)
	if got := e.epochs(); got != [3]int{3, 1, 0} {
		t.Fatalf("removing repository 102 bumps only its workspace: %v", got)
	}
	e.deliver("installation_repositories", "r-2", `{"action":"added","installation":{"id":11},"repositories_added":[{"id":102}]}`, 202)
	if got := e.epochs(); got != [3]int{3, 2, 0} {
		t.Fatalf("adding it back bumps again: %v", got)
	}
	e.deliver("installation", "i-1", `{"action":"suspend","installation":{"id":12}}`, 202)
	if got := e.epochs(); got != [3]int{3, 2, 1} {
		t.Fatalf("suspending installation 12 bumps only workspace three: %v", got)
	}
	e.deliver("installation", "i-2", `{"action":"unsuspend","installation":{"id":12}}`, 202)
	e.deliver("installation", "i-3", `{"action":"deleted","installation":{"id":12}}`, 202)
	if got := e.epochs(); got != [3]int{3, 2, 3} {
		t.Fatalf("unsuspend and delete each bump: %v", got)
	}
	// A delivery that changes nothing, such as deleting an installation twice, leaves the epoch alone.
	e.deliver("installation", "i-4", `{"action":"deleted","installation":{"id":12}}`, 202)
	if got := e.epochs(); got != [3]int{3, 2, 3} {
		t.Fatalf("a repeated deletion changes nothing: %v", got)
	}
}

func TestWebhookDuplicateDeliveryBumpsOnceDisposable(t *testing.T) {
	e := newEpochFixture(t, "REFLINE_GITHUB_EPOCH_DUPLICATE_TEST_DATABASE_URL")
	e.deliver("member", "same", memberEvent("removed", 11, 101), 202)
	e.deliver("member", "same", memberEvent("removed", 11, 101), 202)
	if got := e.epochs(); got != [3]int{1, 0, 0} {
		t.Fatalf("a redelivered event is applied once: %v", got)
	}
}

// A bump that cannot be written must fail the delivery so GitHub sends it again, and the retry must still bump once.
func TestWebhookFailedBumpIsRedeliveredDisposable(t *testing.T) {
	e := newEpochFixture(t, "REFLINE_GITHUB_EPOCH_RETRY_TEST_DATABASE_URL")
	f := e.m.f
	f.exec(`CREATE FUNCTION refuse_epoch_bump() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'epoch bump refused'; END $$`)
	f.exec(`CREATE TRIGGER refuse_epoch_bump BEFORE UPDATE OF membership_epoch ON github_managed_workspaces FOR EACH ROW EXECUTE FUNCTION refuse_epoch_bump()`)
	e.deliver("member", "retry", memberEvent("removed", 11, 101), 503)
	if f.count("SELECT count(*) FROM github_webhook_deliveries WHERE delivery_id='retry'") != 0 || e.epochs() != [3]int{0, 0, 0} {
		t.Fatal("a failed delivery must leave no trace, so that it can be redelivered")
	}
	f.exec("DROP TRIGGER refuse_epoch_bump ON github_managed_workspaces")
	e.deliver("member", "retry", memberEvent("removed", 11, 101), 202)
	if got := e.epochs(); got != [3]int{1, 0, 0} {
		t.Fatalf("the redelivery bumps once: %v", got)
	}
}

func TestWebhookMemberEventValidationDisposable(t *testing.T) {
	e := newEpochFixture(t, "REFLINE_GITHUB_EPOCH_VALIDATION_TEST_DATABASE_URL")
	e.deliver("member", "v-1", `{"action":"removed","installation":{"id":11}}`, 400)
	e.deliver("member", "v-2", `{"action":"removed","repository":{"id":101}}`, 400)
	e.deliver("member", "v-3", memberEvent("unknown", 11, 101), 202)
	e.deliver("member", "v-4", memberEvent("removed", 11, 555), 202)
	if got := e.epochs(); got != [3]int{0, 0, 0} {
		t.Fatalf("invalid, unsupported and unconnected member events change nothing: %v", got)
	}
}

type syncResult struct {
	Synced  bool `json:"synced"`
	Skipped bool `json:"skipped"`
}

// The automatic sync a manager triggers by opening the Members page runs only when the roster is stale.
func TestSyncMembersIfStaleDisposable(t *testing.T) {
	m := newManagementFixture(t, "REFLINE_GITHUB_EPOCH_SYNC_TEST_DATABASE_URL", time.Hour)
	f, github, counting := m.f, m.github, m.counting
	a, dev := f.login("owner"), f.login("dev")
	space := decode[workspace.Workspace](t, a.call("POST", "workspaces", `{"name":"Sync","slug":"epoch-sync"}`, 201))
	base := "workspaces/" + space.ID.String()
	a.call("POST", base+"/repositories", `{"github_repo_id":"101","github_installation_id":"11"}`, 201)
	a.call("POST", base+"/github-management", `{"apply":true}`, 200)
	auto := func(who client, want int) syncResult {
		t.Helper()
		body := who.call("POST", base+"/members/sync?if_stale=true", "", want)
		if want != 200 {
			return syncResult{}
		}
		return decode[syncResult](t, body)
	}
	reads := func() int32 { return counting.collaborators.Load() }
	setEpoch := func(sql string) { f.exec(sql, space.ID) }

	// Enabling management never records a sync, because a webhook between the roster read and the workspace row could
	// not have been counted. The first page open therefore confirms the roster once, and the next one skips.
	before := reads()
	if got := auto(a, 200); !got.Synced || got.Skipped || reads() == before {
		t.Fatalf("the first page open confirms the roster: %+v reads %d->%d", got, before, reads())
	}
	before = reads()
	if got := auto(a, 200); !got.Synced || !got.Skipped || reads() != before {
		t.Fatalf("a freshly synchronized roster is skipped without calling GitHub: %+v reads %d->%d", got, before, reads())
	}

	// A webhook bump makes the roster stale; one sync fixes it and the next call skips again.
	setEpoch("UPDATE github_managed_workspaces SET membership_epoch = membership_epoch + 1 WHERE workspace_id=$1")
	if got := auto(a, 200); !got.Synced || got.Skipped || reads() == before {
		t.Fatalf("a bumped epoch makes the page-open sync run: %+v", got)
	}
	before = reads()
	if got := auto(a, 200); !got.Skipped || reads() != before {
		t.Fatalf("a second page open skips: %+v", got)
	}

	// A roster older than MaxRosterAge is refreshed even without any webhook, which covers a missed event.
	setEpoch("UPDATE github_managed_workspaces SET roster_synced_at = now() - interval '11 minutes' WHERE workspace_id=$1")
	if got := auto(a, 200); got.Skipped || reads() == before {
		t.Fatalf("an old roster is refreshed: %+v", got)
	}

	// The button and the retry path send no if_stale and always synchronize.
	before = reads()
	if body := decode[syncResult](t, a.call("POST", base+"/members/sync", "", 200)); !body.Synced || body.Skipped || reads() == before {
		t.Fatalf("a forced sync always runs: %+v", body)
	}
	before = reads()
	if body := decode[syncResult](t, a.call("POST", base+"/members/sync?if_stale=false", "", 200)); body.Skipped || reads() == before {
		t.Fatalf("if_stale=false is a forced sync: %+v", body)
	}
	a.call("POST", base+"/members/sync?if_stale=maybe", "", 400)

	// A bump that lands while the roster is being read makes that roster outdated. The same sync reads it again.
	counting.duringCollaborators = func() {
		if _, err := f.pool.Exec(f.ctx, "UPDATE github_managed_workspaces SET membership_epoch = membership_epoch + 1 WHERE workspace_id=$1", space.ID); err != nil {
			t.Error(err)
		}
	}
	before = reads()
	a.call("POST", base+"/members/sync", "", 200)
	if got := reads() - before; got != 2 {
		t.Fatalf("a bump during a sync must discard the first roster and read a second one: %d reads", got)
	}
	before = reads()
	if got := auto(a, 200); !got.Skipped || reads() != before {
		t.Fatalf("the second roster is current: %+v", got)
	}

	// Only a manager of a managed workspace may trigger it, and a refusal changes no state.
	members := f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND removed_at IS NULL", space.ID)
	setEpoch("UPDATE github_managed_workspaces SET membership_epoch = membership_epoch + 1 WHERE workspace_id=$1")
	before = reads()
	auto(dev, 403)
	manual := decode[workspace.Workspace](t, a.call("POST", "workspaces", `{"name":"Manual","slug":"epoch-manual"}`, 201))
	a.call("POST", "workspaces/"+manual.ID.String()+"/members/sync?if_stale=true", "", 403)
	if reads() != before {
		t.Fatal("a refused request must not call GitHub")
	}

	// A failed automatic sync removes nobody and leaves the roster stale, so the retry path still has work to do.
	github.set(func() { github.repos[101].access[1] = repository.Push }) // the owner lost administration on GitHub
	auto(a, 403)
	if f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND removed_at IS NULL", space.ID) != members ||
		f.count("SELECT count(*) FROM github_managed_workspaces WHERE workspace_id=$1 AND roster_synced_epoch < membership_epoch", space.ID) != 1 {
		t.Fatal("a failed sync must change no member and keep the workspace stale")
	}
}

// Webhooks that bump the epoch and managers that import the roster run in different transactions. Together they must
// neither deadlock nor lose a bump, and once they stop the recorded sync can never be ahead of the epoch. A sync that
// webhooks overtake on every attempt reports a conflict and writes nothing.
func TestWebhookBumpsDuringSyncsDisposable(t *testing.T) {
	e := newEpochFixture(t, "REFLINE_GITHUB_EPOCH_CONCURRENT_TEST_DATABASE_URL")
	f := e.m.f
	a := f.login("owner")
	base := "workspaces/" + e.one.String()
	// Four senders stay under the handler's own limit of eight concurrent deliveries.
	const senders, perSender, syncers, perSyncer = 4, 6, 4, 2
	const hooks = senders * perSender
	var wg sync.WaitGroup
	statuses := make(chan int, hooks+syncers*perSyncer)
	for s := 0; s < senders; s++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perSender; i++ {
				body := memberEvent("edited", 11, 101)
				mac := hmac.New(sha256.New, f.secret)
				mac.Write([]byte(body))
				r := httptest.NewRequest("POST", "/api/v1/webhooks/github", strings.NewReader(body))
				r.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
				r.Header.Set("X-GitHub-Event", "member")
				r.Header.Set("X-GitHub-Delivery", "concurrent-"+strconv.Itoa(s)+"-"+strconv.Itoa(i))
				w := httptest.NewRecorder()
				f.router.ServeHTTP(w, r)
				statuses <- w.Code
			}
		}()
	}
	for s := 0; s < syncers; s++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perSyncer; i++ {
				if code := a.send("POST", base+"/members/sync", "").Code; code != 409 {
					statuses <- code
				}
			}
		}()
	}
	wg.Wait()
	close(statuses)
	for code := range statuses {
		if code != 200 && code != 202 {
			t.Fatalf("a concurrent webhook or sync failed with %d", code)
		}
	}
	if got := e.epochs()[0]; got != hooks {
		t.Fatalf("every webhook must bump exactly once: epoch %d, want %d", got, hooks)
	}
	if f.count("SELECT count(*) FROM github_managed_workspaces WHERE workspace_id=$1 AND roster_synced_epoch > membership_epoch", e.one) != 0 {
		t.Fatal("a recorded sync can never be ahead of the epoch")
	}
	// Settled: one forced import records the final epoch, and the next page open then skips.
	a.call("POST", base+"/members/sync", "", 200)
	if got := decode[syncResult](t, a.call("POST", base+"/members/sync?if_stale=true", "", 200)); !got.Skipped {
		t.Fatalf("after the last import nothing is stale: %+v", got)
	}
}
