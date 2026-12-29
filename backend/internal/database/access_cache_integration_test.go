//go:build integration

package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/branch"
	"refline/backend/internal/member"
	"refline/backend/internal/repository"
	"refline/backend/internal/task"
)

// accessSpace creates a managed workspace with one repository, one task and one branch event.
func (o observedFixture) accessSpace(t *testing.T, owner client, slug string) (space, repo uuid.UUID) {
	t.Helper()
	space = o.managed(t, owner, slug, "101", "11")
	base := "workspaces/" + space.String()
	repo = decode[repository.Page[repository.Repository]](t, owner.call("GET", base+"/repositories", "", 200)).Items[0].ID
	item := decode[task.Task](t, owner.call("POST", base+"/tasks", fmt.Sprintf(`{"repository_id":%q,"title":"Access","task_type":"fix"}`, repo), 201))
	branch := uuid.Must(uuid.NewV7())
	o.f.exec(`INSERT INTO branches(id,workspace_id,task_id,repository_id,base_branch,base_sha,branch_name,idempotency_key,request_fingerprint,status,remote_sha,created_by)
		VALUES($1,$2,$3,$4,'main',$5,'fix/001-access',$6,sha256('x'),'created',$5,$7)`, branch, space, item.ID, repo, refSHA, uuid.New(), owner.id)
	o.f.exec(`INSERT INTO activity_logs(id,workspace_id,actor_id,action,resource_type,resource_id,repository_id,outcome,metadata)
		VALUES(uuidv7(),$1,$2,'branch.created','branch',$3,$4,'success','{"branch":"fix/001-access"}')`, space, owner.id, branch, repo)
	return space, repo
}

// bumpEpoch reports a change on GitHub the way a webhook does.
const bumpEpoch = "UPDATE github_managed_workspaces SET membership_epoch=membership_epoch+1 WHERE workspace_id=$1"

// renewMembership ends every remembered check of the workspace and reconciles the membership again.
// The next list request then has to check repository access, and only that.
func (o observedFixture) renewMembership(t *testing.T, who client, space uuid.UUID) {
	t.Helper()
	o.f.exec(bumpEpoch, space)
	who.call("GET", "workspaces/"+space.String(), "", 200)
}

func (o observedFixture) lookups() (looked int) {
	o.github.set(func() { looked = o.github.looked })
	return looked
}

// A list checks repository access with one installation list and one scan, which run at the same time.
func TestListsReadAccessOnceDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_ACCESS_ROUNDS_TEST_DATABASE_URL", time.Hour)
	owner := o.f.login("owner")
	space, repo := o.accessSpace(t, owner, "access-rounds")
	base := "workspaces/" + space.String()
	for path, check := range map[string]func([]byte) bool{
		"tasks": func(body []byte) bool { return len(decode[task.Page](t, body).Items) == 1 },
		"repositories": func(body []byte) bool {
			items := decode[repository.Page[repository.Repository]](t, body).Items
			return len(items) == 1 && items[0].ID == repo && items[0].RepoName == "api" && *items[0].DefaultBranch == "main" && items[0].State == "active"
		},
		"activity": func(body []byte) bool {
			for _, item := range decode[activity.Page](t, body).Items {
				if item.Action == "repository.connected" {
					return item.ResourceID != nil // hidden when the repository is not readable
				}
			}
			return false
		},
	} {
		o.renewMembership(t, owner, space)
		var held atomic.Int32
		o.observed.before = func(context.Context) { held.Add(o.f.pool.Stat().AcquiredConns()) }
		calls, looked := o.observed.calls.Load(), o.lookups()
		body := owner.call("GET", base+"/"+path, "", 200)
		o.observed.before = nil
		if held.Load() != 0 {
			t.Errorf("%s holds a database connection while GitHub answers", path)
		}
		if got, gotLooked := o.observed.calls.Load()-calls, o.lookups()-looked; got != 2 || gotLooked != 0 {
			t.Errorf("%s made %d GitHub calls with %d repository lookups, want one installation list and one scan", path, got, gotLooked)
		}
		if !check(body) {
			t.Errorf("%s returned %s", path, body)
		}
	}

	// A repository that changes while GitHub answers is left out.
	repositories := func() int {
		return len(decode[repository.Page[repository.Repository]](t, owner.call("GET", base+"/repositories", "", 200)).Items)
	}
	for name, change := range map[string][2]string{
		"state":        {"UPDATE repositories SET state='disconnected' WHERE workspace_id=$1", "UPDATE repositories SET state='active' WHERE workspace_id=$1"},
		"installation": {"UPDATE github_installations SET github_installation_id=12 WHERE workspace_id=$1", "UPDATE github_installations SET github_installation_id=11 WHERE workspace_id=$1"},
	} {
		o.renewMembership(t, owner, space)
		o.github.set(func() {
			o.github.onScan = func() {
				if _, err := o.f.pool.Exec(o.ctx, change[0], space); err != nil {
					t.Error(err)
				}
			}
		})
		if got := repositories(); got != 0 {
			t.Errorf("%s changed during the check, but the list returned %d repositories", name, got)
		}
		o.f.exec(change[1], space)
		o.renewMembership(t, owner, space)
		if got := repositories(); got != 1 {
			t.Errorf("precondition: the %s is restored, got %d repositories", name, got)
		}
	}

	// A workspace that GitHub does not manage keeps the direct repository check.
	o.f.exec("DELETE FROM github_managed_workspaces WHERE workspace_id=$1", space)
	looked := o.lookups()
	if got := repositories(); got != 1 || o.lookups()-looked != 1 {
		t.Fatalf("an unmanaged workspace listed %d repositories with %d lookups, want one each", got, o.lookups()-looked)
	}
}

// The Overview page sends these requests at once. Every GitHub call takes 100 ms.
func TestOverviewAccessTimingDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_ACCESS_TIMING_TEST_DATABASE_URL", time.Hour)
	owner := o.f.login("owner")
	space, _ := o.accessSpace(t, owner, "access-timing")
	base := "workspaces/" + space.String()
	o.renewMembership(t, owner, space)
	o.observed.before = func(context.Context) { time.Sleep(100 * time.Millisecond) }
	paths := []string{"workspaces", base, base + "/repositories", base + "/tasks", base + "/tasks?assigned_to_me=true", base + "/activity"}
	type result struct {
		path    string
		status  int
		elapsed time.Duration
	}
	load := func(name string) int {
		results := make(chan result, len(paths))
		calls, started := int(o.observed.calls.Load()), time.Now()
		for _, path := range paths {
			go func() {
				status := owner.send("GET", path, "").Code
				results <- result{path, status, time.Since(started)}
			}()
		}
		for range paths {
			got := <-results
			if got.status != 200 {
				t.Errorf("GET %s = %d", got.path, got.status)
			}
			t.Logf("%s after %s", got.path, got.elapsed.Round(time.Millisecond))
		}
		elapsed, made := time.Since(started), int(o.observed.calls.Load())-calls
		t.Logf("%s: %s elapsed, %d GitHub calls", name, elapsed.Round(time.Millisecond), made)
		return made
	}
	if made := load("overview"); made != 2 {
		t.Errorf("the overview made %d GitHub calls, want one installation list and one scan", made)
	}
	if made := load("overview again"); made != 0 {
		t.Errorf("the repeated overview made %d GitHub calls, want 0", made)
	}
}

// The managed repository list shows only what the installation scan confirms.
func TestManagedRepositoryListRefusalsDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_ACCESS_DENIED_TEST_DATABASE_URL", time.Hour)
	const ownerID = 1
	owner := o.f.login("owner")
	space, _ := o.accessSpace(t, owner, "access-denied")
	path := "workspaces/" + space.String() + "/repositories"
	count := func() int {
		return len(decode[repository.Page[repository.Repository]](t, owner.call("GET", path, "", 200)).Items)
	}
	for name, change := range map[string][2]func(){
		// The owner still reaches installation 11 through repository 102.
		"omitted by the scan":    {func() { delete(o.github.repos[101].access, ownerID) }, func() { o.github.repos[101].access[ownerID] = repository.Admin }},
		"suspended installation": {func() { o.github.suspended = map[int64]bool{11: true} }, func() { o.github.suspended = nil }},
	} {
		o.renewMembership(t, owner, space)
		o.github.set(change[0])
		if got := count(); got != 0 {
			t.Errorf("%s: the list returned %d repositories", name, got)
		}
		o.github.set(change[1])
		o.renewMembership(t, owner, space)
		if got := count(); got != 1 {
			t.Errorf("%s: %d repositories after access returned", name, got)
		}
	}
	o.renewMembership(t, owner, space)
	o.github.set(func() { o.github.scanFault = func(int64) error { return apperr.ProviderUnavailable } })
	owner.call("GET", path, "", 502)
	o.github.set(func() { o.github.scanFault = nil })
	if got := count(); got != 1 {
		t.Errorf("%d repositories after GitHub recovered", got)
	}
}

// The direct repository check is not enough once GitHub manages the workspace.
func TestRepositoryListDetectsNewManagementDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_ACCESS_SWITCH_TEST_DATABASE_URL", time.Hour)
	owner := o.f.login("owner")
	space, _ := o.accessSpace(t, owner, "access-switch")
	path := "workspaces/" + space.String() + "/repositories"
	o.f.exec("DELETE FROM github_managed_workspaces WHERE workspace_id=$1", space)
	o.github.set(func() {
		o.github.onRepository = func() {
			if _, err := o.f.pool.Exec(o.ctx, "INSERT INTO github_managed_workspaces (workspace_id) VALUES ($1)", space); err != nil {
				t.Error(err)
			}
		}
	})
	calls := o.observed.calls.Load()
	owner.call("GET", path, "", 409)
	if got := o.observed.calls.Load() - calls; got != 1 {
		t.Errorf("the refused list made %d GitHub calls, want 1", got)
	}
	if items := decode[repository.Page[repository.Repository]](t, owner.call("GET", path, "", 200)).Items; len(items) != 1 {
		t.Errorf("the next list returned %d repositories", len(items))
	}
}

// A branch event of a readable repository keeps its details, also for a member who is not a manager.
func TestManagedBranchEventStaysVisibleDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_ACCESS_BRANCH_EVENT_TEST_DATABASE_URL", time.Hour)
	owner, dev := o.f.login("owner"), o.f.login("dev")
	space, _ := o.accessSpace(t, owner, "access-branch-event")
	if o.f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND removed_at IS NULL AND role='viewer'", space, dev.id) != 1 {
		t.Fatal("precondition: dev is a viewer")
	}
	var branch uuid.UUID
	if err := o.f.pool.QueryRow(o.ctx, "SELECT id FROM branches WHERE workspace_id=$1", space).Scan(&branch); err != nil {
		t.Fatal(err)
	}
	for name, who := range map[string]client{"owner": owner, "viewer": dev} {
		seen := false
		for _, item := range decode[activity.Page](t, who.call("GET", "workspaces/"+space.String()+"/activity", "", 200)).Items {
			if item.Action != "branch.created" {
				continue
			}
			seen = true
			var metadata map[string]string
			if err := json.Unmarshal(item.Metadata, &metadata); err != nil {
				t.Fatal(err)
			}
			if item.ResourceID == nil || *item.ResourceID != branch || metadata["branch"] != "fix/001-access" {
				t.Errorf("%s sees a branch event without its details: %+v", name, item)
			}
		}
		if !seen {
			t.Errorf("%s does not see the branch event", name)
		}
	}
}

// withBranches adds the branch and merge routes to the router, behind the membership middleware.
func (o observedFixture) withBranches() {
	clean := true
	pulls := &fixturePullRequests{fixtureBranchRefs: &fixtureBranchRefs{refs: map[string]string{"acme/api/fix/001-access": headSHA}},
		pulls: map[int64]*repository.PullRequest{}, ahead: 1, mergeable: &clean, methods: []string{"merge"}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	require := o.service.RequireGitHubMembership(auth.NewHandler(o.f.auth, false, logger).Require)
	router := o.f.router.(chi.Router)
	branch.NewCreationService(o.f.pool, o.service, pulls, logger).Register(router, require)
	branch.NewMergeService(o.f.pool, o.service, pulls, logger).Register(router, require)
}

// get sends one request that must make exactly the given number of GitHub calls.
func (o observedFixture) get(t *testing.T, who client, path string, status, want int) []byte {
	t.Helper()
	calls := o.observed.calls.Load()
	response := who.send("GET", path, "")
	if got := int(o.observed.calls.Load() - calls); response.Code != status || got != want {
		t.Errorf("GET %s = %d with %d GitHub calls, want %d with %d: %s", path, response.Code, got, status, want, response.Body)
	}
	return response.Body.Bytes()
}

// remember renews the membership and fills the access cache of a user through the task list.
func (o observedFixture) remember(t *testing.T, who client, space uuid.UUID) {
	t.Helper()
	path := "workspaces/" + space.String() + "/tasks"
	o.renewMembership(t, who, space)
	if got := visible(t, o.get(t, who, path, 200, 2)); got != 1 {
		t.Errorf("precondition: the first list shows %d tasks", got)
	}
	o.get(t, who, path, 200, 0)
}

// setAccess changes what GitHub reports for a user of repository 101.
func (o observedFixture) setAccess(user int64, permission repository.Permission) {
	o.github.set(func() { o.github.repos[101].access[user] = permission })
}

func (o observedFixture) id(t *testing.T, query string, args ...any) (id uuid.UUID) {
	t.Helper()
	if err := o.f.pool.QueryRow(o.ctx, query, args...).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// accessLists are the lists that may use remembered access. Each shows one entry of the fixture's repository.
func accessLists(space uuid.UUID) []string {
	base := "workspaces/" + space.String()
	return []string{base + "/tasks", base + "/repositories", base + "/branches", base + "/activity?resource_type=branch"}
}

// visible counts the entries of a list. An activity entry counts only when its resource is not hidden.
func visible(t *testing.T, body []byte) (count int) {
	t.Helper()
	for _, item := range decode[struct{ Items []map[string]any }](t, body).Items {
		if id, activity := item["resource_id"]; !activity || id != nil {
			count++
		}
	}
	return count
}

func TestRememberedListsSkipGitHubDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_ACCESS_REUSE_TEST_DATABASE_URL", time.Hour)
	o.withBranches()
	owner, dev := o.f.login("owner"), o.f.login("dev")
	space, _ := o.accessSpace(t, owner, "access-reuse")
	tasks := accessLists(space)[0]
	o.remember(t, owner, space)
	for _, path := range accessLists(space) {
		if got := visible(t, o.get(t, owner, path, 200, 0)); got != 1 {
			t.Errorf("%s shows %d entries from remembered access", path, got)
		}
	}

	// Remembered access belongs to one user. The membership of dev is fresh, so only the list can refuse.
	dev.call("GET", "workspaces/"+space.String(), "", 200)
	o.setAccess(3, repository.None)
	for _, path := range accessLists(space) {
		if got := visible(t, o.get(t, dev, path, 200, 2)); got != 0 {
			t.Errorf("%s shows %d entries to a member without GitHub access", path, got)
		}
	}
	o.get(t, owner, tasks, 200, 0)

	o.renewMembership(t, owner, space)
	o.observed.before = func(context.Context) { time.Sleep(50 * time.Millisecond) }
	calls := o.observed.calls.Load()
	statuses := make(chan int, 6)
	for range 6 {
		go func() { statuses <- owner.send("GET", tasks, "").Code }()
	}
	for range 6 {
		if status := <-statuses; status != 200 {
			t.Errorf("a parallel request returned %d", status)
		}
	}
	o.observed.before = nil
	if got := o.observed.calls.Load() - calls; got != 2 {
		t.Errorf("six parallel requests made %d GitHub calls, want 2", got)
	}

	o.f.exec("DELETE FROM github_managed_workspaces WHERE workspace_id=$1", space)
	for range 2 {
		o.get(t, owner, tasks, 200, 2)
	}
}

// Requests that wait for the check of another request must not use up the connection pool.
func TestAccessWaitHoldsNoConnectionDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_ACCESS_WAIT_TEST_DATABASE_URL", time.Hour)
	owner, dev := o.f.login("owner"), o.f.login("dev")
	space, _ := o.accessSpace(t, owner, "access-wait")
	o.renewMembership(t, owner, space)
	const requests = 12 // more than the ten pooled connections
	release := make(chan struct{})
	o.observed.before = func(context.Context) { <-release }
	calls := o.observed.calls.Load()
	statuses := make(chan int, requests)
	for range requests {
		go func() { statuses <- owner.send("GET", accessLists(space)[0], "").Code }()
	}
	// The requests have reached the lock when they no longer ask for connections.
	stat := o.f.pool.Stat()
	for used, quiet := stat.AcquireCount(), 0; quiet < 10; {
		time.Sleep(30 * time.Millisecond)
		stat = o.f.pool.Stat()
		if quiet++; stat.AcquireCount() != used {
			used, quiet = stat.AcquireCount(), 0
		}
	}
	held, waiting, made := stat.AcquiredConns(), len(statuses) == 0, o.observed.calls.Load()-calls
	other := make(chan int, 1)
	go func() { other <- dev.send("GET", "me", "").Code }()
	select {
	case status := <-other:
		if status != 200 {
			t.Errorf("another user received %d", status)
		}
	case <-time.After(2 * time.Second):
		t.Error("another user waits for a connection")
	}
	close(release)
	for range requests {
		if status := <-statuses; status != 200 {
			t.Errorf("a waiting request returned %d", status)
		}
	}
	if held != 0 || !waiting || made != 2 {
		t.Errorf("%d connections held during the wait, all requests waiting: %v, %d GitHub calls", held, waiting, made)
	}
}

func TestRememberedAccessEndsDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_ACCESS_END_TEST_DATABASE_URL", time.Hour)
	o.withBranches()
	const ownerID, devID = 1, 3
	owner, dev := o.f.login("owner"), o.f.login("dev")
	space, repo := o.accessSpace(t, owner, "access-end")
	tasks := accessLists(space)[0]
	taskBranches := "tasks/" + o.id(t, "SELECT id FROM tasks WHERE workspace_id=$1", space).String() + "/branches"

	for _, try := range []struct {
		name, change string
		args         []any
		status       int
	}{
		{"nothing", "", nil, 200},
		{"new epoch", bumpEpoch, []any{space}, 404},
		{"removed member", "UPDATE workspace_members SET removed_at=now() WHERE workspace_id=$1 AND user_id=$2", []any{space, dev.id}, 404},
		{"deleted authorization", "DELETE FROM github_user_tokens WHERE user_id=$1", []any{dev.id}, 401},
	} {
		o.setAccess(devID, repository.Pull)
		dev = o.f.login("dev") // restores a deleted authorization
		o.remember(t, dev, space)
		o.setAccess(devID, repository.None)
		if try.change != "" {
			o.f.exec(try.change, try.args...)
		}
		calls := o.observed.calls.Load()
		for _, path := range append(accessLists(space), taskBranches) {
			response := dev.send("GET", path, "")
			if response.Code != try.status {
				t.Errorf("%s: GET %s = %d, want %d", try.name, path, response.Code, try.status)
			}
			if try.status == 200 && visible(t, response.Body.Bytes()) != 1 {
				t.Errorf("%s: %s does not show the remembered access", try.name, path)
			}
		}
		if got := o.observed.calls.Load() - calls; try.status == 200 && got != 0 {
			t.Errorf("%s: remembered lists made %d GitHub calls", try.name, got)
		}
		if try.status == 401 {
			remembered := dev.send("GET", tasks, "")
			o.service.SetReconcileTTL(0)
			live := dev.send("GET", tasks, "")
			o.service.SetReconcileTTL(time.Hour)
			if got, want := code(t, remembered.Body.Bytes()), code(t, live.Body.Bytes()); live.Code != 401 || got != want {
				t.Errorf("%s: code %s, a live check returns %d %s", try.name, got, live.Code, want)
			}
		}
	}

	// An owner stays a member without GitHub access, so only the access check can hide the content.
	// The first refusal deletes the entry, so each list starts with a new one.
	for _, path := range append(accessLists(space), taskBranches) {
		o.remember(t, owner, space)
		o.setAccess(ownerID, repository.None)
		o.renewMembership(t, owner, space)
		status := 200
		if path == taskBranches {
			status = 404
		}
		if got := visible(t, o.get(t, owner, path, status, 2)); got != 0 {
			t.Errorf("%s shows %d entries to an owner without GitHub access after a new epoch", path, got)
		}
		o.setAccess(ownerID, repository.Admin)
	}

	// A change through this process ends the reuse without a new epoch.
	o.remember(t, owner, space)
	epoch := "SELECT membership_epoch::int FROM github_managed_workspaces WHERE workspace_id=$1"
	before := o.f.count(epoch, space)
	o.f.exec("UPDATE repositories SET state='disconnected' WHERE id=$1", repo)
	owner.call("POST", "workspaces/"+space.String()+"/repositories", `{"github_repo_id":"101","github_installation_id":"11"}`, 201)
	owner.call("GET", "workspaces/"+space.String(), "", 200)
	if after := o.f.count(epoch, space); after != before {
		t.Fatalf("precondition: the change keeps the epoch, %d became %d", before, after)
	}
	if got := visible(t, o.get(t, owner, tasks, 200, 2)); got != 1 {
		t.Errorf("%d tasks after the repository change", got)
	}
}

// A check that a change overtakes answers its own request, but it must not be remembered.
func TestWebhookDuringAccessCheckDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_ACCESS_RACE_TEST_DATABASE_URL", time.Hour)
	owner := o.f.login("owner")
	space, _ := o.accessSpace(t, owner, "access-race")
	tasks := accessLists(space)[0]
	for name, change := range map[string]func() error{
		"webhook": func() error { _, err := o.f.pool.Exec(o.ctx, bumpEpoch, space); return err },
		"change in this process": func() error {
			_, err := o.service.SyncMembers(o.ctx, owner.id, space, false)
			return err
		},
	} {
		o.renewMembership(t, owner, space)
		var fired atomic.Bool
		o.observed.before = func(context.Context) {
			if fired.CompareAndSwap(false, true) {
				if err := change(); err != nil {
					t.Errorf("%s: %v", name, err)
				}
			}
		}
		owner.call("GET", tasks, "", 200)
		o.observed.before = nil
		if !fired.Load() {
			t.Fatalf("%s: precondition: the list reads GitHub", name)
		}
		owner.call("GET", "workspaces/"+space.String(), "", 200) // renews the membership without a new epoch
		o.get(t, owner, tasks, 200, 2)
		o.get(t, owner, tasks, 200, 0)
	}
}

func TestRefusalIsNotRememberedDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_ACCESS_REFUSAL_TEST_DATABASE_URL", time.Hour)
	const ownerID = 1
	owner := o.f.login("owner")
	space, repo := o.accessSpace(t, owner, "access-refusal")
	tasks := accessLists(space)[0]
	shows := func(path string, calls, want int) {
		t.Helper()
		if got := visible(t, o.get(t, owner, path, 200, calls)); got != want {
			t.Errorf("%s shows %d tasks, want %d", path, got, want)
		}
	}
	o.renewMembership(t, owner, space)
	o.github.set(func() { o.github.scanFault = func(int64) error { return apperr.ProviderUnavailable } })
	o.get(t, owner, tasks, 502, 2)
	o.github.set(func() { o.github.scanFault = nil })
	shows(tasks, 2, 1)

	o.renewMembership(t, owner, space)
	o.setAccess(ownerID, repository.None)
	shows(tasks, 2, 0)
	shows(tasks, 2, 0)
	o.setAccess(ownerID, repository.Admin)
	shows(tasks, 2, 1)

	// In a legacy workspace a list of all repositories can refuse one that is still remembered.
	o.f.seedLegacyRepository(space, 102, 11, "acme", "web")
	o.renewMembership(t, owner, space)
	one := tasks + "?repository_id=" + repo.String()
	shows(one, 2, 1)
	shows(one, 0, 1)
	o.setAccess(ownerID, repository.None)
	shows(one, 0, 1)
	shows(tasks, 2, 0)
	shows(one, 2, 0)
}

func TestRememberedAccessExpiresDisposable(t *testing.T) {
	const ttl = time.Second
	o := newObservedFixture(t, "REFLINE_GITHUB_ACCESS_EXPIRY_TEST_DATABASE_URL", ttl)
	owner := o.f.login("owner")
	space, _ := o.accessSpace(t, owner, "access-expiry")
	tasks := accessLists(space)[0]
	list := func() int { return visible(t, owner.call("GET", tasks, "", 200)) }
	// The new epoch ends the reuse of the entry that the fixture created, so the first list stores one after started.
	// A slow machine only makes it older. The check that it is reused applies only while it is certainly young enough.
	o.renewMembership(t, owner, space)
	started := time.Now()
	if got := list(); got != 1 {
		t.Fatalf("precondition: the first list shows %d tasks", got)
	}
	o.setAccess(1, repository.None)
	if got, age := list(), time.Since(started); got != 1 && age < ttl {
		t.Errorf("%d tasks are visible %s after the check", got, age)
	}
	time.Sleep(ttl + 100*time.Millisecond)
	if got := list(); got != 0 {
		t.Errorf("%d tasks are visible after the remembered access expired", got)
	}
}

// Only the GitHub answer is remembered. The state and the installation of a repository always come from the database.
func TestRememberedAccessFollowsRepositoryStateDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_ACCESS_STATE_TEST_DATABASE_URL", time.Hour)
	o.withBranches()
	owner := o.f.login("owner")
	space, repo := o.accessSpace(t, owner, "access-state")
	// overtaken runs the change while the list waits for the locked token table. It has read the repository by then.
	overtaken := func(path, change string) *httptest.ResponseRecorder {
		t.Helper()
		lock, err := o.f.pool.Begin(o.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Rollback(o.ctx) // an open lock would block the end of the test
		if _, err := lock.Exec(o.ctx, "LOCK TABLE github_user_tokens IN ACCESS EXCLUSIVE MODE"); err != nil {
			t.Fatal(err)
		}
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- owner.send("GET", path, "") }()
		for deadline := time.Now().Add(5 * time.Second); o.f.count("SELECT count(*) FROM pg_locks WHERE NOT granted AND relation='github_user_tokens'::regclass") == 0; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("precondition: %s waits for the token", path)
			}
		}
		o.f.exec(change, space)
		if err := lock.Rollback(o.ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case response := <-done:
			return response
		case <-time.After(15 * time.Second): // longer than the request timeout
			t.Fatalf("GET %s did not return", path)
			return nil
		}
	}
	for name, try := range map[string]struct {
		change, restore string
		calls, visible  int // of a list that starts after the change
		tasks           int // status of a task list that the change overtakes; the other lists leave the repository out
	}{
		"state": {"UPDATE repositories SET state='unavailable' WHERE workspace_id=$1", "UPDATE repositories SET state='active' WHERE workspace_id=$1", 0, 1, 409},
		// The owner cannot reach the repository through installation 12.
		"installation": {"UPDATE github_installations SET github_installation_id=12 WHERE workspace_id=$1", "UPDATE github_installations SET github_installation_id=11 WHERE workspace_id=$1", 2, 0, 200},
	} {
		o.remember(t, owner, space)
		o.f.exec(try.change, space)
		for _, path := range accessLists(space) {
			body := o.get(t, owner, path, 200, try.calls)
			if got := visible(t, body); got != try.visible {
				t.Errorf("%s changed before %s: %d entries, want %d", name, path, got, try.visible)
			}
			if name == "state" && strings.HasSuffix(path, "/repositories") {
				if items := decode[repository.Page[repository.Repository]](t, body).Items; len(items) != 1 || items[0].ID != repo || items[0].State != "unavailable" {
					t.Errorf("the list reports an outdated state: %+v", items)
				}
			}
		}
		o.f.exec(try.restore, space)

		o.remember(t, owner, space)
		for _, path := range accessLists(space) {
			calls := o.observed.calls.Load()
			response, status := overtaken(path, try.change), 200
			if strings.HasSuffix(path, "/tasks") {
				status = try.tasks
			}
			if got := o.observed.calls.Load() - calls; response.Code != status || got != 0 || visible(t, response.Body.Bytes()) != 0 {
				t.Errorf("%s changed during %s: %d with %d GitHub calls: %s", name, path, response.Code, got, response.Body)
			}
			o.f.exec(try.restore, space)
		}
	}
}

// Single resources, the remote branch list and the merge view check GitHub even while the lists use remembered access.
func TestSingleResourcesCheckLiveDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_ACCESS_SINGLE_TEST_DATABASE_URL", time.Hour)
	o.withBranches()
	owner, dev := o.f.login("owner"), o.f.login("dev")
	space, repo := o.accessSpace(t, owner, "access-single")
	created := o.id(t, "SELECT id FROM branches WHERE workspace_id=$1", space).String()
	single := []string{"tasks/" + o.id(t, "SELECT id FROM tasks WHERE workspace_id=$1", space).String(), "repositories/" + repo.String(),
		"repositories/" + repo.String() + "/remote-branches", "branches/" + created, "branches/" + created + "/merge"}
	o.remember(t, dev, space)
	for _, path := range single {
		dev.call("GET", path, "", 200)
	}
	o.setAccess(3, repository.None)
	for _, path := range single {
		calls := o.observed.calls.Load()
		if status := dev.send("GET", path, "").Code; status != 404 || o.observed.calls.Load() == calls {
			t.Errorf("GET %s = %d with %d GitHub calls, want a live refusal", path, status, o.observed.calls.Load()-calls)
		}
	}
	for _, path := range accessLists(space) {
		if got := visible(t, o.get(t, dev, path, 200, 0)); got != 1 {
			t.Errorf("precondition: %s still uses remembered access, %d entries", path, got)
		}
	}
}

// The services are called directly, so no membership check can refuse before them.
func TestRememberedAccessNeverAllowsChangesDisposable(t *testing.T) {
	f := newMergeFixture(t, "REFLINE_GITHUB_ACCESS_MUTATION_TEST_DATABASE_URL")
	f.exec("INSERT INTO github_managed_workspaces (workspace_id) VALUES ($1)", f.space)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tasks := task.NewService(f.pool, f.repositories, logger)
	merged := f.branch(t)
	f.open(t, merged)
	if _, err := f.merge(merged); err != nil {
		t.Fatal(err)
	}
	opened := f.branch(t)
	f.open(t, opened)
	f.exec("UPDATE workspaces SET next_task_number=$2 WHERE id=$1", f.space, f.tasks+1) // the fixture numbers its tasks itself
	var item uuid.UUID
	if err := f.pool.QueryRow(f.ctx, "SELECT task_id FROM branches WHERE id=$1", opened).Scan(&item); err != nil {
		t.Fatal(err)
	}
	reads := func() (total int) {
		f.github.set(func() { total = f.github.listed + f.github.scanned + f.github.looked })
		return total
	}
	remembered := func(actor uuid.UUID) {
		t.Helper()
		before := reads()
		page, err := f.creation.ListTask(f.ctx, actor, item, 10, optionalID(uuid.Nil))
		if err != nil || len(page.Items) == 0 || reads() != before {
			t.Fatalf("precondition: the list uses remembered access: %+v, %v, %d GitHub reads", page, err, reads()-before)
		}
	}
	fill := func(actor uuid.UUID) {
		t.Helper()
		if _, err := f.creation.ListTask(f.ctx, actor, item, 10, optionalID(uuid.Nil)); err != nil {
			t.Fatal(err)
		}
		remembered(actor)
	}
	version := func() int64 { return int64(f.count("SELECT version::int FROM tasks WHERE id=$1", item)) }
	actor := f.member.id
	operations := []struct {
		name string
		run  func() error
	}{
		{"task read", func() error { _, err := tasks.Get(f.ctx, actor, item); return err }},
		{"task create", func() error {
			_, err := tasks.Create(f.ctx, actor, f.space, task.CreateInput{RepositoryID: f.repo, Title: "New", Status: "todo", Priority: "medium", TaskType: "fix"})
			return err
		}},
		{"task update", func() error {
			title, kind := "Changed", "fix"
			_, err := tasks.Update(f.ctx, actor, item, task.UpdateInput{Version: version(), Title: &title, TaskType: &kind})
			return err
		}},
		{"branch create", func() error {
			_, _, err := f.creation.Create(f.ctx, actor, item, uuid.New(), branch.CreateInput{RepositoryID: f.repo, BaseBranch: "main", BranchName: "fix/900-new"})
			return err
		}},
		{"merge", func() error { _, err := f.merge(opened); return err }},
		{"branch delete", func() error {
			_, _, err := f.service.Delete(f.ctx, actor, merged, uuid.New(), headSHA, "")
			return err
		}},
		{"task archive", func() error { return tasks.Archive(f.ctx, actor, item, version()) }},
		{"task restore", func() error { _, err := tasks.Restore(f.ctx, actor, item, version()); return err }},
	}
	state := func() string {
		f.pulls.lock.Lock()
		defer f.pulls.lock.Unlock()
		f.pulls.mu.Lock()
		defer f.pulls.mu.Unlock()
		return fmt.Sprintf("%d tasks, version %d, %d branches, %d actions, %d archived, %d pull requests, %d merges, %d deletions, %d refs created", f.count("SELECT count(*) FROM tasks"), version(),
			f.count("SELECT count(*) FROM branches"), f.count("SELECT count(*) FROM branch_actions"), f.count("SELECT count(*) FROM tasks WHERE archived_at IS NOT NULL"), f.pulls.creates, f.pulls.merges, f.pulls.deletes, f.pulls.calls)
	}

	fill(actor)
	f.github.set(func() { delete(f.github.repos[101].access, 2) })
	before := state()
	for _, operation := range operations {
		if err := operation.run(); !errors.Is(err, apperr.ErrNotFound) && !apperr.NoAccess(err) {
			t.Errorf("%s without GitHub access = %v", operation.name, err)
		}
	}
	if after := state(); after != before {
		t.Errorf("refused changes had an effect: %s, before: %s", after, before)
	}
	remembered(actor)

	// The same operations succeed with access, so nothing else refused them.
	f.github.set(func() { f.github.repos[101].access[2] = repository.Push })
	for _, operation := range operations {
		if err := operation.run(); err != nil {
			t.Errorf("%s with GitHub access = %v", operation.name, err)
		}
	}
	if f.pulls.merges != 1 || f.pulls.deletes != 1 || f.pulls.calls != 1 {
		t.Errorf("provider writes: %s", state())
	}

	// Invitations have no route to remembered access. Both managed and manual workspaces check the inviter's own
	// GitHub admin access live, even while an older remembered entry still exists.
	members := member.NewService(f.pool, f.github, f.auth, logger).WithWorkspaceForget(f.repositories.ForgetWorkspace)
	invite := func() error {
		_, err := members.Create(f.ctx, f.owner.id, f.space, uuid.New(), member.CreateInput{GitHubUsername: "outsider", Role: "viewer", Repositories: []member.RepositoryRequest{{RepositoryID: f.repo, Permission: "pull"}}})
		return err
	}
	fill(f.owner.id)
	f.github.set(func() { f.github.repos[101].access[1] = repository.Push })
	remembered(f.owner.id)
	calls := reads()
	wantCode(t, invite(), "repository_admin_required")
	if reads() == calls || f.github.invites != 0 || f.count("SELECT count(*) FROM invitations") != 0 {
		t.Errorf("an invitation in a managed workspace must check GitHub live and refuse without effect (reads=%d, invites=%d)", reads()-calls, f.github.invites)
	}
	f.exec("DELETE FROM github_managed_workspaces WHERE workspace_id=$1", f.space)
	wantCode(t, invite(), "repository_admin_required")
	if f.github.invites != 0 || f.count("SELECT count(*) FROM invitations") != 0 {
		t.Error("a refused invitation had an effect")
	}
	f.github.set(func() { f.github.repos[101].access[1] = repository.Admin })
	if err := invite(); err != nil || f.github.invites != 1 {
		t.Errorf("an invitation with admin access = %v, %d sent", err, f.github.invites)
	}
}
