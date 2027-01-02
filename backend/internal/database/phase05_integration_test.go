//go:build integration

package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/branch"
	"refline/backend/internal/health"
	"refline/backend/internal/repository"
	"refline/backend/internal/task"
	"refline/backend/internal/webhook"
	"refline/backend/internal/workspace"
	"refline/backend/migrations"
)

func TestTaskManagementDisposable(t *testing.T) {
	dsn := os.Getenv("REFLINE_TASK_TEST_DATABASE_URL")
	parsed, err := url.Parse(dsn)
	if err != nil || parsed.Hostname() != "127.0.0.1" || parsed.Port() != fixtureDatabasePort(t) || !strings.HasPrefix(parsed.Path, "/refline_test_task_") {
		t.Fatal("task integration requires a disposable local Refline database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("open fixture")
	}
	defer db.Close()
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('public.users') IS NOT NULL OR to_regclass('public.goose_db_version') IS NOT NULL").Scan(&exists); err != nil || exists {
		t.Fatal("fixture database must be fresh")
	}
	migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.DownTo(ctx, 2); err != nil {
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
	github := &fakeGitHub{users: map[string]int64{"owner": 1, "viewer": 2, "member": 3, "outside": 4}, tokens: map[string]int64{}, repos: map[int64]*fakeRepo{
		101: {owner: "acme", name: "api", installation: 11, access: map[int64]repository.Permission{1: repository.Admin, 2: repository.Pull, 3: repository.Push}, invitations: map[int64]int64{}},
		102: {owner: "acme", name: "web", installation: 11, access: map[int64]repository.Permission{1: repository.Admin}, invitations: map[int64]int64{}},
		103: {owner: "outside", name: "other", installation: 12, access: map[int64]repository.Permission{4: repository.Admin, 1: repository.Admin}, invitations: map[int64]int64{}},
	}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	key := make([]byte, 32)
	cipher, err := auth.NewTokenCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	authService := auth.NewService(pool, github, key, "http://localhost:3100", cipher)
	handler := auth.NewHandler(authService, false, logger)
	router := health.NewRouter(pool, logger)
	handler.Register(router)
	workspace.NewService(pool, logger).Register(router, handler.Require)
	repositories := repository.NewService(pool, github, authService, "refline-test", logger)
	repositories.Register(router, handler.Require)
	tasks := task.NewService(pool, repositories, logger)
	tasks.Register(router, handler.Require)
	naming := branch.NewService(pool, repositories, &fixtureNamingProvider{}, "LLM-Model", 4, logger)
	naming.Register(router, handler.Require)
	refs := &fixtureBranchRefs{refs: map[string]string{}}
	creation := branch.NewCreationService(pool, repositories, refs, logger)
	creation.Register(router, handler.Require)
	activity.NewService(pool, repositories, logger).Register(router, handler.Require)
	secret := []byte(strings.Repeat("w", 32))
	webhook.NewHandler(pool, secret, logger).Register(router)
	f := fixture04{t: t, ctx: ctx, pool: pool, github: github, auth: authService, router: router, secret: secret}
	owner, viewer, member, outside := f.login("owner"), f.login("viewer"), f.login("member"), f.login("outside")
	space := decode[workspace.Workspace](t, owner.call("POST", "workspaces", `{"name":"Tasks","slug":"tasks"}`, 201))
	other := decode[workspace.Workspace](t, outside.call("POST", "workspaces", `{"name":"Outside","slug":"outside"}`, 201))
	base := "workspaces/" + space.ID.String()
	otherBase := "workspaces/" + other.ID.String()
	f.exec("INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,'viewer'),($1,$3,'member')", space.ID, viewer.id, member.id)
	f.exec("INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,'member')", other.ID, owner.id)
	repo := decode[repository.Repository](t, owner.call("POST", base+"/repositories", `{"github_repo_id":"101","github_installation_id":"11"}`, 201))
	f.seedLegacyRepository(space.ID, 102, 11, "acme", "web")
	f.seedLegacyRepository(space.ID, 103, 12, "outside", "other")
	destination := decode[repository.Repository](t, owner.call("POST", base+"/repositories", `{"github_repo_id":"102","github_installation_id":"11"}`, 201))
	external := decode[repository.Repository](t, outside.call("POST", otherBase+"/repositories", `{"github_repo_id":"103","github_installation_id":"12"}`, 201))
	create := func(repoID, assignee uuid.UUID) string {
		return fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"Fix task","status":"todo","priority":"high","assignee_ids":["%s"],"due_date":"2026-12-31"}`, repoID, assignee)
	}
	owner.call("POST", base+"/tasks", create(repo.ID, outside.id), 400)
	owner.call("POST", base+"/tasks", fmt.Sprintf(`{"repository_id":"%s","title":"Missing type"}`, repo.ID), 400)
	owner.call("POST", base+"/tasks", fmt.Sprintf(`{"repository_id":"%s","title":"Invalid type","task_type":"unknown"}`, repo.ID), 400)
	owner.call("POST", base+"/tasks", create(external.ID, member.id), 404)
	viewer.call("POST", base+"/tasks", create(repo.ID, member.id), 403)
	outside.call("POST", base+"/tasks", create(repo.ID, member.id), 404)
	if f.count("SELECT count(*) FROM tasks") != 0 {
		t.Fatal("invalid create left tasks")
	}
	first := decode[task.Task](t, member.call("POST", base+"/tasks", create(repo.ID, member.id), 201))
	if first.DisplayID != "REF-001" || first.Version != 1 || first.TaskType == nil || *first.TaskType != "fix" || len(first.AssigneeIDs) != 1 {
		t.Fatalf("invalid task result %+v", first)
	}
	if _, err := pool.Exec(ctx, "UPDATE tasks SET task_type='unknown' WHERE id=$1", first.ID); !violates(err, "23514", "tasks_task_type_check") {
		t.Fatal("database accepted an unsupported task type")
	}
	path := "tasks/" + first.ID.String()
	testBranchSuggestions(f, naming, owner, viewer, member, outside, first, repo.ID, external.ID)
	quotaTask := decode[task.Task](t, outside.call("POST", otherBase+"/tasks", create(external.ID, outside.id), 201))
	testSharedAIQuota(f, repositories, logger, owner, outside, first, quotaTask, repo.ID, external.ID)
	testBranchCreation(f, creation, refs, owner, viewer, member, outside, first, repo.ID, destination.ID, external.ID)
	viewer.call("GET", path, "", 200)
	outside.call("GET", path, "", 404)
	github.set(func() { github.repos[101].installation = 99 })
	owner.call("GET", path, "", 404)
	if page := decode[repository.Page[task.Task]](t, owner.call("GET", base+"/tasks", "", 200)); len(page.Items) != 0 {
		t.Fatal("task list exposed repository outside its stored installation")
	}
	github.set(func() { github.repos[101].installation = 11 })
	github.set(func() {
		github.onRepository = func() {
			f.exec("UPDATE workspace_members SET removed_at=now() WHERE workspace_id=$1 AND user_id=$2", space.ID, member.id)
		}
	})
	member.call("GET", path, "", 404)
	f.exec("UPDATE workspace_members SET removed_at=NULL WHERE workspace_id=$1 AND user_id=$2", space.ID, member.id)
	viewer.call("PATCH", path, `{"version":1,"status":"done"}`, 403)
	viewer.call("PATCH", path, `{"version":1,"task_type":"docs"}`, 403)
	owner.call("PATCH", path, `{"version":1,"task_type":"unknown"}`, 400)
	member.call("PATCH", path, fmt.Sprintf(`{"version":1,"repository_id":"%s"}`, destination.ID), 404)
	owner.call("PATCH", path, fmt.Sprintf(`{"version":1,"repository_id":"%s"}`, external.ID), 404)
	owner.call("PATCH", path, fmt.Sprintf(`{"version":1,"assignee_ids":["%s"]}`, outside.id), 400)
	if got := decode[task.Task](t, owner.call("GET", path, "", 200)); got.Version != 1 || got.AssigneeIDs[0] != member.id {
		t.Fatal("failed update changed task")
	}
	if page := decode[repository.Page[task.Task]](t, member.call("GET", base+"/tasks?assigned_to_me=true&q=FIX&priority=high", "", 200)); len(page.Items) != 1 || page.Items[0].ID != first.ID {
		t.Fatal("combined filters failed")
	}
	moved := decode[task.Task](t, owner.call("PATCH", path, fmt.Sprintf(`{"version":1,"repository_id":"%s","status":"in_progress","task_type":"refactor","due_date":null}`, destination.ID), 200))
	if moved.RepositoryID != destination.ID || moved.Version != 2 || moved.DueDate != nil || moved.DisplayID != first.DisplayID || moved.TaskType == nil || *moved.TaskType != "refactor" {
		t.Fatal("repository move failed")
	}
	assertRetainedBranches(t, owner, member, moved)
	owner.call("PATCH", path, `{"version":1,"title":"Stale"}`, 409)
	member.call("GET", path, "", 404)
	if page := decode[repository.Page[task.Task]](t, member.call("GET", base+"/tasks", "", 200)); len(page.Items) != 0 {
		t.Fatal("task list leaked inaccessible repository")
	}
	if got := decode[task.Task](t, owner.call("GET", path, "", 200)); got.Version != 2 {
		t.Fatal("actor without repository access changed the task")
	}
	// Concurrent creates must allocate distinct numbers and commit only complete tasks.
	var group sync.WaitGroup
	results := make(chan int64, 8)
	for range 8 {
		group.Add(1)
		go func() {
			defer group.Done()
			item, err := tasks.Create(ctx, owner.id, space.ID, task.CreateInput{RepositoryID: repo.ID, Title: "Concurrent", Status: "todo", Priority: "medium", TaskType: "feature"})
			if err != nil {
				t.Errorf("concurrent create: %v", err)
				return
			}
			results <- item.TaskNumber
		}()
	}
	group.Wait()
	close(results)
	seen := map[int64]bool{1: true}
	for number := range results {
		if seen[number] {
			t.Errorf("duplicate number %d", number)
		}
		seen[number] = true
	}
	if len(seen) != 9 {
		t.Fatal("missing created task")
	}
	visible := decode[repository.Page[task.Task]](t, member.call("GET", base+"/tasks?limit=1", "", 200))
	if len(visible.Items) != 1 || visible.Items[0].RepositoryID != repo.ID || visible.NextCursor == nil || strings.Contains(*visible.NextCursor, first.ID.String()) {
		t.Fatal("task pagination exposed an inaccessible task or skipped accessible results")
	}
	if next := decode[repository.Page[task.Task]](t, member.call("GET", base+"/tasks?limit=1&cursor="+*visible.NextCursor, "", 200)); len(next.Items) != 1 || next.Items[0].ID == visible.Items[0].ID {
		t.Fatal("filtered pagination failed to advance")
	}
	page := decode[repository.Page[task.Task]](t, owner.call("GET", base+"/tasks?repository_id="+repo.ID.String()+"&limit=2", "", 200))
	if len(page.Items) != 2 || page.NextCursor == nil {
		t.Fatal("missing task cursor")
	}
	owner.call("GET", base+"/tasks?status=done&cursor="+*page.NextCursor, "", 400)
	// Tasks are listed newest first, so moving the newest before the older one changes its position.
	before := page.Items[1]
	after := page.Items[0]
	reordered := decode[task.Task](t, owner.call("PATCH", "tasks/"+after.ID.String(), fmt.Sprintf(`{"version":%d,"before_task_id":"%s"}`, after.Version, before.ID), 200))
	if reordered.Position == after.Position {
		t.Fatal("reorder did not update position")
	}
	owner.call("DELETE", path+"?version=1", "", 409)
	owner.call("DELETE", path+"?version=2", "", 204)
	archived := decode[task.Task](t, owner.call("GET", path, "", 200))
	if archived.ArchivedAt == nil {
		t.Fatal("archive lost history")
	}
	assertRetainedBranches(t, owner, member, archived)
	owner.call("POST", path+"/branches", fmt.Sprintf(`{"repository_id":"%s","base_branch":"main","branch_name":"fix/001-archived"}`, destination.ID), 409, "Idempotency-Key", uuid.NewString())
	times := decode[map[string]any](t, owner.call("GET", path, "", 200))
	for _, name := range []string{"created_at", "updated_at", "archived_at"} {
		if value, _ := times[name].(string); !strings.HasSuffix(value, "Z") {
			t.Errorf("%s is not UTC: %v", name, times[name])
		}
	}
	// The neighbour of a drag can leave the column before the request arrives.
	for _, fields := range []string{
		fmt.Sprintf(`"before_task_id":"%s"`, archived.ID),
		fmt.Sprintf(`"status":"done","before_task_id":"%s"`, before.ID),
	} {
		body := owner.call("PATCH", "tasks/"+reordered.ID.String(), fmt.Sprintf(`{"version":%d,%s}`, reordered.Version, fields), 409)
		if code(t, body) != "board_changed" {
			t.Errorf("changed neighbour returned %s", body)
		}
	}
	owner.call("GET", base+"/tasks?cursor=", "", 400)
	if page := decode[repository.Page[task.Task]](t, owner.call("GET", base+"/tasks?repository_id="+destination.ID.String(), "", 200)); len(page.Items) != 0 {
		t.Fatal("archived task listed")
	}
	if f.count("SELECT count(*) FROM activity_logs WHERE action='task.created' AND workspace_id=$1", space.ID) != 9 {
		t.Fatal("task activity missing")
	}
	if _, err := pool.Exec(ctx, "INSERT INTO task_assignees(workspace_id,task_id,user_id) VALUES($1,$2,$3)", space.ID, first.ID, outside.id); err == nil {
		t.Fatal("cross-workspace assignee FK accepted")
	}
	testRemovedAssignee(f, owner, member, space.ID, repo.ID, destination.ID)
	testTaskLocks(f, owner, member, space.ID, repo.ID, destination.ID)
	testListProofs(f, owner, space.ID, repo.ID)
	testHiddenSearch(f, owner, member, space.ID, destination.ID)
	// These suites use their own request counters, because the ones above come close to the limit of a minute.
	counted := health.NewRouter(pool, logger)
	task.NewService(pool, repositories, logger).Register(counted, handler.Require)
	activity.NewService(pool, repositories, logger).Register(counted, handler.Require)
	fresh := func(c client) client { c.router = counted; return c }
	testBranchSearch(f, fresh(owner), fresh(member), space.ID, repo.ID, destination.ID)
	testArchivedTasks(f, fresh(owner), fresh(viewer), fresh(member), space.ID, repo.ID, destination.ID)
	testRestore(f, fresh(owner), fresh(viewer), fresh(member), fresh(outside), space.ID, repo.ID, destination.ID)
	testDelete(f, fresh(owner), fresh(viewer), fresh(member), fresh(outside), space.ID, repo.ID, destination.ID)
	testActivityTasks(f, fresh(owner), fresh(viewer), fresh(member), fresh(outside), space.ID, repo.ID, destination.ID)
	testInactiveRepository(f, owner, member, space.ID, repo.ID, destination.ID)
	// An operation already reserved before archival can finish, but its outcome stays private.
	archiveSpace := decode[workspace.Workspace](t, outside.call("POST", "workspaces", `{"name":"Archive in-flight","slug":"archive-in-flight"}`, 201))
	archiveBase := "workspaces/" + archiveSpace.ID.String()
	archiveRepo := decode[repository.Repository](t, outside.call("POST", archiveBase+"/repositories", `{"github_repo_id":"103","github_installation_id":"12"}`, 201))
	archiveTask := decode[task.Task](t, outside.call("POST", archiveBase+"/tasks", fmt.Sprintf(`{"repository_id":"%s","task_type":"feature","title":"Archive during branch creation"}`, archiveRepo.ID), 201))
	branchPath := "tasks/" + archiveTask.ID.String() + "/branches"
	branchBody := fmt.Sprintf(`{"repository_id":"%s","base_branch":"main","branch_name":"feature/001-archive-during-create"}`, archiveRepo.ID)
	refs.onCreate = func() { outside.call("DELETE", archiveBase, "", 204) }
	callsBeforeArchive := refs.calls
	outside.call("POST", branchPath, branchBody, 404, "Idempotency-Key", uuid.NewString())
	var branchID uuid.UUID
	if err := pool.QueryRow(ctx, "SELECT id FROM branches WHERE workspace_id=$1 AND task_id=$2 AND status='created'", archiveSpace.ID, archiveTask.ID).Scan(&branchID); err != nil {
		t.Fatal("in-flight branch outcome was lost", err)
	}
	if f.count("SELECT count(*) FROM tasks WHERE id=$1 AND archived_at IS NULL", archiveTask.ID) != 1 || f.count("SELECT count(*) FROM activity_logs WHERE workspace_id=$1 AND action='branch.created'", archiveSpace.ID) != 1 {
		t.Fatal("archive removed task or branch activity history")
	}
	outside.call("GET", "branches/"+branchID.String(), "", 404)
	outside.call("GET", "tasks/"+archiveTask.ID.String(), "", 404)
	outside.call("POST", branchPath, branchBody, 404, "Idempotency-Key", uuid.NewString())
	if refs.calls != callsBeforeArchive+1 {
		t.Fatal("archive allowed a new branch attempt")
	}
}

// A removed member keeps historical assignments. They must not block other
// changes, but the member cannot be assigned again.
func testRemovedAssignee(f fixture04, owner, member client, space, source, destination uuid.UUID) {
	f.t.Helper()
	body := fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"Removed assignee","assignee_ids":["%s"]}`, source, member.id)
	item := decode[task.Task](f.t, owner.call("POST", "workspaces/"+space.String()+"/tasks", body, 201))
	path := "tasks/" + item.ID.String()
	// Existing tasks have a null type after the additive migration.
	f.exec("UPDATE tasks SET task_type=NULL WHERE id=$1", item.ID)
	f.exec("UPDATE task_assignees SET assigned_at='2026-01-01' WHERE task_id=$1", item.ID)
	f.exec("UPDATE workspace_members SET removed_at=now() WHERE workspace_id=$1 AND user_id=$2", space, member.id)
	patch := func(fields string, want int) {
		f.t.Helper()
		response := owner.call("PATCH", path, fmt.Sprintf(`{"version":%d,%s}`, item.Version, fields), want)
		if want == 200 {
			item = decode[task.Task](f.t, response)
		}
	}
	patch(fmt.Sprintf(`"repository_id":"%s"`, destination), 200)
	if item.RepositoryID != destination || len(item.AssigneeIDs) != 1 || item.AssigneeIDs[0] != member.id || item.TaskType != nil {
		f.t.Fatal("repository move lost the removed assignee")
	}
	patch(`"task_type":"docs"`, 200)
	if item.TaskType == nil || *item.TaskType != "docs" {
		f.t.Fatal("could not classify legacy task")
	}
	patch(fmt.Sprintf(`"assignee_ids":["%s","%s"]`, member.id, owner.id), 200)
	if len(item.AssigneeIDs) != 2 || f.count("SELECT count(*) FROM task_assignees WHERE task_id=$1 AND user_id=$2 AND assigned_at='2026-01-01'", item.ID, member.id) != 1 {
		f.t.Fatal("unchanged assignment was rewritten")
	}
	patch(fmt.Sprintf(`"assignee_ids":["%s"]`, owner.id), 200)
	if len(item.AssigneeIDs) != 1 || item.AssigneeIDs[0] != owner.id {
		f.t.Fatal("assignee was not removed")
	}
	patch(fmt.Sprintf(`"assignee_ids":["%s","%s"]`, member.id, owner.id), 400)
	patch(`"assignee_ids":[]`, 200)
	if len(item.AssigneeIDs) != 0 {
		f.t.Fatal("assignees were not cleared")
	}
	f.exec("UPDATE workspace_members SET removed_at=NULL WHERE workspace_id=$1 AND user_id=$2", space, member.id)
}

// testTaskLocks holds one row lock to stop a request at a known point, so each
// lock-order check is deterministic.
func testTaskLocks(f fixture04, owner, member client, space, low, high uuid.UUID) {
	f.t.Helper()
	if low.String() >= high.String() {
		f.t.Fatal("fixture repositories must be in ID order")
	}
	// Release held locks before the caller closes the pool, also on failure.
	var held []pgx.Tx
	defer func() {
		for _, tx := range held {
			_ = tx.Rollback(context.Background())
		}
	}()
	hold := func(query string, args ...any) pgx.Tx {
		f.t.Helper()
		tx, err := f.pool.Begin(f.ctx)
		if err != nil {
			f.t.Fatal(err)
		}
		held = append(held, tx)
		if _, err := tx.Exec(f.ctx, query, args...); err != nil {
			f.t.Fatal(err)
		}
		return tx
	}
	start := func(c client, method, path, body string) <-chan *httptest.ResponseRecorder {
		f.t.Helper()
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- c.send(method, path, body) }()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			select {
			case response := <-done:
				f.t.Fatalf("%s %s returned %d before the held lock was released", method, path, response.Code)
			default:
			}
			if f.count("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'") > 0 {
				return done
			}
		}
		f.t.Fatalf("%s %s did not wait for the held lock", method, path)
		return nil
	}
	finish := func(tx pgx.Tx, done <-chan *httptest.ResponseRecorder, want int) []byte {
		f.t.Helper()
		if err := tx.Commit(f.ctx); err != nil {
			f.t.Fatal(err)
		}
		w := <-done
		if w.Code != want {
			f.t.Fatalf("waiting request = %d %s, want %d", w.Code, w.Body.String(), want)
		}
		return w.Body.Bytes()
	}
	const holdRepository = "SELECT id FROM repositories WHERE id=$1 FOR NO KEY UPDATE"
	base := "workspaces/" + space.String()

	// A role change committed while a write waits must apply to that write.
	tx := hold("UPDATE workspace_members SET role='viewer' WHERE workspace_id=$1 AND user_id=$2", space, member.id)
	finish(tx, start(member, "POST", base+"/tasks", fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"Demoted"}`, low)), 403)
	f.exec("UPDATE workspace_members SET role='member' WHERE workspace_id=$1 AND user_id=$2", space, member.id)

	// A move locks repositories in ID order, like the webhook. While it waits
	// for the lower ID it must not hold the higher one.
	item := decode[task.Task](f.t, owner.call("POST", base+"/tasks", fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"Lock order"}`, high), 201))
	path := "tasks/" + item.ID.String()

	// Reads use a snapshot, so they finish while a writer holds every lock.
	tx = hold("SELECT w.id FROM workspaces w JOIN workspace_members m ON m.workspace_id=w.id JOIN repositories r ON r.workspace_id=w.id WHERE w.id=$1 FOR UPDATE", space)
	for _, read := range []string{path, base + "/tasks"} {
		owner.call("GET", read, "", 200)
	}
	if err := tx.Rollback(f.ctx); err != nil {
		f.t.Fatal(err)
	}

	tx = hold(holdRepository, low)
	done := start(owner, "PATCH", path, fmt.Sprintf(`{"version":%d,"repository_id":"%s"}`, item.Version, low))
	if _, err := f.pool.Exec(f.ctx, holdRepository+" NOWAIT", high); err != nil {
		f.t.Fatalf("move locked repositories out of ID order: %v", err)
	}
	item = decode[task.Task](f.t, finish(tx, done, 200))
	if item.RepositoryID != low {
		f.t.Fatal("repository move failed")
	}

	// The webhook locks the installation, then references the workspace from
	// activity_logs. It must not wait for a task transaction, which locks the
	// workspace first and the installation last.
	tx = hold(holdRepository, low)
	done = start(owner, "PATCH", path, fmt.Sprintf(`{"version":%d,"title":"Suspended"}`, item.Version))
	f.deliver("installation", "task-lock-suspend", `{"action":"suspend","installation":{"id":11},"sender":{"id":1}}`, f.secret, 202)
	if got := code(f.t, finish(tx, done, 409)); got != "repository_unavailable" {
		f.t.Fatalf("suspended update code %q", got)
	}
	if f.count("SELECT count(*) FROM github_installations WHERE github_installation_id=11 AND state='unavailable'") != 1 {
		f.t.Fatal("suspension was not recorded")
	}
	f.deliver("installation", "task-lock-unsuspend", `{"action":"unsuspend","installation":{"id":11},"sender":{"id":1}}`, f.secret, 202)
	if got := decode[task.Task](f.t, owner.call("GET", path, "", 200)); got.Version != item.Version || got.Title != item.Title {
		f.t.Fatal("suspended update changed the task")
	}
}

// Tasks in an inactive repository stay readable and can move to an active one.
// Nothing else about them can change. GitHub access is still required, and a
// user token has none while the App installation is suspended.
func testInactiveRepository(f fixture04, owner, member client, space, active, inactive uuid.UUID) {
	f.t.Helper()
	base := "workspaces/" + space.String()
	create := func(title string) task.Task {
		f.t.Helper()
		body := fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"%s"}`, inactive, title)
		return decode[task.Task](f.t, owner.call("POST", base+"/tasks", body, 201))
	}
	moving, staying := create("Inactive-case moving"), create("Inactive-case staying")
	stored := create("Stored-case")
	storedPath := "tasks/" + stored.ID.String()
	owner.call("DELETE", storedPath+"?version=1", "", 204)
	stored = decode[task.Task](f.t, owner.call("GET", storedPath, "", 200))
	restore := func(want int) []byte {
		f.t.Helper()
		return owner.call("POST", storedPath+"/restore", fmt.Sprintf(`{"version":%d}`, stored.Version), want)
	}
	if moving.RepositoryState != "active" {
		f.t.Fatalf("new task repository state %q", moving.RepositoryState)
	}
	path, stayingPath := "tasks/"+moving.ID.String(), "tasks/"+staying.ID.String()
	patch := func(c client, item task.Task, fields string, want int) []byte {
		f.t.Helper()
		return c.call("PATCH", "tasks/"+item.ID.String(), fmt.Sprintf(`{"version":%d,%s}`, item.Version, fields), want)
	}
	readOnly := func(state string) {
		f.t.Helper()
		if got := decode[task.Task](f.t, owner.call("GET", path, "", 200)); got.RepositoryState != state || got.Version != moving.Version {
			f.t.Fatalf("inactive task %+v, want state %s", got, state)
		}
		page := decode[repository.Page[task.Task]](f.t, owner.call("GET", base+"/tasks?q=inactive-case", "", 200))
		if len(page.Items) != 2 || page.Items[0].RepositoryState != state {
			f.t.Fatalf("inactive tasks are not listed: %+v", page.Items)
		}
		for _, fields := range []string{`"title":"Changed"`, `"status":"done"`, `"before_task_id":null`, fmt.Sprintf(`"repository_id":"%s"`, inactive)} {
			if got := code(f.t, patch(owner, moving, fields, 409)); got != "repository_unavailable" {
				f.t.Fatalf("inactive update code %q", got)
			}
		}
		if got := code(f.t, owner.call("DELETE", fmt.Sprintf("%s?version=%d", path, moving.Version), "", 409)); got != "repository_unavailable" {
			f.t.Fatalf("inactive archive code %q", got)
		}
		if page := decode[repository.Page[task.Task]](f.t, owner.call("GET", base+"/tasks?archived=true&q=stored-case", "", 200)); len(page.Items) != 1 || page.Items[0].RepositoryState != state {
			f.t.Fatalf("archived tasks of an inactive repository: %+v", page.Items)
		}
		if got := code(f.t, restore(409)); got != "repository_unavailable" {
			f.t.Fatalf("inactive restore code %q", got)
		}
		if got := code(f.t, owner.call("POST", storedPath+"/delete", fmt.Sprintf(`{"version":%d}`, stored.Version), 409)); got != "repository_unavailable" {
			f.t.Fatalf("inactive delete code %q", got)
		}
		member.call("GET", path, "", 404)
		if page := decode[repository.Page[task.Task]](f.t, member.call("GET", base+"/tasks?q=inactive-case", "", 200)); len(page.Items) != 0 {
			f.t.Fatal("inactive repository exposed tasks without GitHub access")
		}
	}
	f.deliver("installation", "task-inactive-suspend", `{"action":"suspend","installation":{"id":11},"sender":{"id":1}}`, f.secret, 202)
	readOnly("unavailable") // The App can still reach the repository, as after a missed webhook.
	patch(owner, moving, fmt.Sprintf(`"repository_id":"%s"`, active), 404)
	f.github.set(func() { f.github.suspended = map[int64]bool{11: true} })
	owner.call("GET", path, "", 404)
	if page := decode[repository.Page[task.Task]](f.t, owner.call("GET", base+"/tasks?q=inactive-case", "", 200)); len(page.Items) != 0 {
		f.t.Fatal("suspended installation exposed tasks")
	}
	f.github.set(func() { f.github.suspended = nil })
	f.deliver("installation", "task-inactive-unsuspend", `{"action":"unsuspend","installation":{"id":11},"sender":{"id":1}}`, f.secret, 202)
	owner.call("DELETE", "repositories/"+inactive.String(), "", 200)
	readOnly("disconnected")

	// An active repository cannot lose a task to an inactive one.
	other := decode[task.Task](f.t, owner.call("POST", base+"/tasks", fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"Active"}`, active), 201))
	patch(owner, other, fmt.Sprintf(`"repository_id":"%s"`, inactive), 404)

	// A public repository is readable by anyone, but that alone gives no access
	// to its tasks: the App installation must still list it for the user.
	f.github.set(func() { f.github.repos[102].installation = 99 })
	owner.call("GET", path, "", 404)
	f.github.set(func() { f.github.repos[102].installation = 11 })

	// A state change during a list is a conflict, not a silently shorter page.
	owner.call("POST", base+"/repositories", `{"github_repo_id":"102","github_installation_id":"11"}`, 201)
	stored = decode[task.Task](f.t, restore(200))
	owner.call("DELETE", fmt.Sprintf("%s?version=%d", storedPath, stored.Version), "", 204)
	stored = decode[task.Task](f.t, owner.call("GET", storedPath, "", 200))
	f.github.set(func() {
		f.github.onScan = func() { f.exec("UPDATE repositories SET state='disconnected' WHERE id=$1", inactive) }
	})
	if got := code(f.t, owner.call("GET", base+"/tasks?q=inactive-case", "", 409)); got != "repository_unavailable" {
		f.t.Fatalf("changed repository state code %q", got)
	}
	readOnly("disconnected")

	// Moving needs GitHub access to the inactive source.
	patch(member, moving, fmt.Sprintf(`"repository_id":"%s"`, active), 404)
	moved := decode[task.Task](f.t, patch(owner, moving, fmt.Sprintf(`"repository_id":"%s"`, active), 200))
	if moved.RepositoryID != active || moved.RepositoryState != "active" {
		f.t.Fatalf("inactive task did not move: %+v", moved)
	}
	patch(owner, moved, `"title":"Editable again"`, 200)

	// Read access is enough to see a task in the inactive repository.
	f.github.set(func() { f.github.repos[102].access[3] = repository.Push })
	member.call("GET", stayingPath, "", 200)
	f.github.set(func() { delete(f.github.repos[102].access, 3) })
	f.github.set(func() { delete(f.github.repos[102].access, 1) })
	owner.call("GET", stayingPath, "", 404)
}

// testListProofs checks that a list asks GitHub once per installation, and that
// one failing installation does not hide the others.
func testListProofs(f fixture04, owner client, space, first uuid.UUID) {
	f.t.Helper()
	base := "workspaces/" + space.String()
	second := decode[repository.Repository](f.t, owner.call("POST", base+"/repositories", `{"github_repo_id":"103","github_installation_id":"12"}`, 201))
	for _, repo := range []uuid.UUID{first, second.ID} {
		owner.call("POST", base+"/tasks", fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"Proofs"}`, repo), 201)
	}
	type page struct {
		Items      []task.Task
		Incomplete *bool
	}
	list := func(incomplete bool, want ...uuid.UUID) {
		f.t.Helper()
		got := decode[page](f.t, owner.call("GET", base+"/tasks?q=proofs", "", 200))
		if got.Incomplete == nil || *got.Incomplete != incomplete || len(got.Items) != len(want) {
			f.t.Fatalf("unexpected list %+v", got)
		}
		for i, id := range want {
			if got.Items[i].RepositoryID != id {
				f.t.Fatalf("unexpected task %+v", got.Items[i])
			}
		}
	}
	fault := func(err error, installations ...int64) {
		f.github.set(func() {
			f.github.scanFault = func(id int64) error {
				if slices.Contains(installations, id) {
					return err
				}
				return nil
			}
		})
	}
	defer f.github.set(func() { f.github.scanFault = nil })

	// The whole board spans three repositories in two installations. The newest task comes first.
	f.github.set(func() { f.github.listed, f.github.scanned, f.github.looked = 0, 0, 0 })
	owner.call("GET", base+"/tasks", "", 200)
	f.github.set(func() {
		if f.github.listed != 1 || f.github.scanned != 2 || f.github.looked != 0 {
			f.t.Errorf("list used %d installation, %d scan and %d repository calls", f.github.listed, f.github.scanned, f.github.looked)
		}
	})
	list(false, second.ID, first)
	for _, err := range []error{apperr.ProviderUnavailable, apperr.ProviderRateLimited} {
		fault(err, 12)
		list(true, first)
	}
	fault(apperr.ProviderDenied, 12)
	list(false, first)
	fault(auth.ErrGitHubAuthorization, 12)
	owner.call("GET", base+"/tasks", "", 401)
	fault(apperr.ProviderUnavailable, 11, 12)
	owner.call("GET", base+"/tasks", "", 502)
	fault(nil)
	list(false, second.ID, first)
}

// A filter that matches only a task in an unreadable repository must look the
// same as one that matches nothing, including in the calls made to GitHub.
func testHiddenSearch(f fixture04, owner, member client, space, hidden uuid.UUID) {
	f.t.Helper()
	base := "workspaces/" + space.String() + "/tasks"
	owner.call("POST", base, fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"Zebra","priority":"urgent"}`, hidden), 201)
	if page := decode[repository.Page[task.Task]](f.t, owner.call("GET", base+"?q=zebra", "", 200)); len(page.Items) != 1 {
		f.t.Fatal("search did not find the task for its reader")
	}
	defer f.github.set(func() { f.github.scanFault = nil })
	for status, fault := range map[int]error{200: nil, 429: apperr.ProviderRateLimited, 401: auth.ErrGitHubAuthorization} {
		search := func(query string) string {
			f.github.set(func() {
				f.github.scanFault = func(int64) error { return fault }
				f.github.listed, f.github.scanned, f.github.looked = 0, 0, 0
			})
			w := member.send("GET", base+query, "")
			if w.Code != status {
				f.t.Fatalf("search %s = %d, want %d", query, w.Code, status)
			}
			body := decode[map[string]any](f.t, w.Body.Bytes())
			delete(body, "request_id")
			return fmt.Sprint(w.Code, body, f.github.listed, f.github.scanned, f.github.looked)
		}
		if match, none := search("?q=zebra"), search("?q=unicorn"); match != none {
			f.t.Fatalf("search reveals a hidden task: %s, want %s", match, none)
		}
		if match, none := search("?q=zebra&priority=urgent"), search("?q=zebra&priority=low"); match != none {
			f.t.Fatalf("filter reveals a hidden task: %s, want %s", match, none)
		}
	}
}

// testBranchSearch checks that the task search also finds a task by the name of its branch and by its ID.
func testBranchSearch(f fixture04, owner, member client, space, repo, hidden uuid.UUID) {
	f.t.Helper()
	base := "workspaces/" + space.String() + "/tasks"
	create := func(title string) task.Task {
		f.t.Helper()
		return decode[task.Task](f.t, owner.call("POST", base, fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"%s"}`, repo, title), 201))
	}
	link := func(item task.Task, repository uuid.UUID, name, status string, deleted bool) {
		f.t.Helper()
		f.exec(`INSERT INTO branches(id,workspace_id,task_id,repository_id,created_by,base_branch,base_sha,branch_name,status,remote_sha,error_code,idempotency_key,request_fingerprint,deleted_at)
VALUES(uuidv7(),$1,$2,$3,$4,'main',repeat('a',40),$5,$6::text,CASE WHEN $6::text='created' THEN repeat('a',40) END,CASE WHEN $6::text='failed' THEN 'fixture' END,uuidv7(),decode(repeat('00',32),'hex'),CASE WHEN $7::bool THEN now() END)`,
			space, item.ID, repository, owner.id, name, status, deleted)
	}
	check := func(reader client, query string, want ...task.Task) {
		f.t.Helper()
		got := []string{}
		for _, item := range decode[repository.Page[task.Task]](f.t, reader.call("GET", base+"?"+query, "", 200)).Items {
			got = append(got, item.Title)
		}
		titles := []string{}
		for _, item := range want {
			titles = append(titles, item.Title)
		}
		if !slices.Equal(got, titles) {
			f.t.Errorf("search %q = %v, want %v", query, got, titles)
		}
	}
	linked, removed, failed, foreign, archived := create("Case linked"), create("Case removed"), create("Case failed"), create("Case foreign"), create("Case archived")
	link(linked, repo, "feature/Quokka-login", "created", false)
	link(linked, repo, "feature/quokka-login.2", "created", false)
	link(removed, repo, "fix/wombat", "created", true)
	link(failed, repo, "fix/numbat", "failed", false)
	link(foreign, hidden, "fix/bilby", "created", false)
	link(archived, repo, "fix/potoroo", "created", true)
	owner.call("DELETE", fmt.Sprintf("tasks/%s?version=%d", archived.ID, archived.Version), "", 204)

	// Two matching branches list their task once, whatever the letter case.
	check(member, "q=qUOKKA", linked)
	check(member, "q=wombat", removed)
	// A branch that was never created is not found.
	check(member, "q=numbat")
	check(member, "q=potoroo")
	check(member, "archived=true&q=potoroo", archived)
	// The task is readable, but the repository of its branch is not.
	check(owner, "q=bilby", foreign)
	check(member, "q=bilby")
	// The other filters still apply.
	check(member, "q=quokka&status=done")

	check(member, "q="+strings.ToLower(linked.DisplayID), linked)
	check(member, fmt.Sprintf("q=REF-%d", linked.TaskNumber), linked)
	check(member, "archived=true&q="+archived.DisplayID, archived)
}

// testArchivedTasks checks the archived list: its order, its pages and the repositories that stay hidden.
func testArchivedTasks(f fixture04, owner, viewer, member client, space, repo, hidden uuid.UUID) {
	f.t.Helper()
	base := "workspaces/" + space.String() + "/tasks"
	archive := func(repository uuid.UUID, title, fields string) uuid.UUID {
		f.t.Helper()
		item := decode[task.Task](f.t, owner.call("POST", base, fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"Archive-case %s"%s}`, repository, title, fields), 201))
		owner.call("DELETE", fmt.Sprintf("tasks/%s?version=%d", item.ID, item.Version), "", 204)
		return item.ID
	}
	oldest := archive(repo, "oldest", `,"status":"done"`)
	newest := archive(repo, "newest", `,"priority":"urgent"`)
	low := archive(repo, "low", fmt.Sprintf(`,"assignee_ids":["%s"]`, member.id))
	high := archive(repo, "high", "")
	secret := archive(hidden, "secret", "")
	for id, at := range map[uuid.UUID]string{oldest: "2026-01-01T00:00:00.000001Z", low: "2026-01-02T00:00:00.123456Z", high: "2026-01-02T00:00:00.123456Z", secret: "2026-01-03T00:00:00Z", newest: "2026-01-04T00:00:00Z"} {
		f.exec("UPDATE tasks SET archived_at=$2::text::timestamptz WHERE id=$1", id, at)
	}
	list := func(c client, query string, want ...uuid.UUID) {
		f.t.Helper()
		page := decode[repository.Page[task.Task]](f.t, c.call("GET", base+"?q=archive-case"+query, "", 200))
		got := []uuid.UUID{}
		for _, item := range page.Items {
			got = append(got, item.ID)
			if item.ArchivedAt == nil {
				f.t.Fatalf("active task %s in the archived list", item.DisplayID)
			}
		}
		if !slices.Equal(got, want) {
			f.t.Fatalf("list %q = %v, want %v", query, got, want)
		}
	}
	list(owner, "&archived=true", newest, secret, high, low, oldest)
	list(owner, "&archived=true&status=done", oldest)
	list(owner, "&archived=true&priority=urgent", newest)
	list(owner, "&archived=true&assignee_id="+member.id.String(), low)
	list(owner, "&archived=true&repository_id="+hidden.String(), secret)
	for _, query := range []string{"", "&archived=false"} {
		if page := decode[repository.Page[task.Task]](f.t, owner.call("GET", base+"?q=archive-case"+query, "", 200)); len(page.Items) != 0 {
			f.t.Fatalf("archived task in the active list %q", query)
		}
	}
	// Every page holds one task, so equal archive times are also split across pages.
	for _, reader := range []struct {
		client client
		want   []uuid.UUID
	}{{owner, []uuid.UUID{newest, secret, high, low, oldest}}, {member, []uuid.UUID{newest, high, low, oldest}}, {viewer, []uuid.UUID{newest, high, low, oldest}}} {
		got, cursor := []uuid.UUID{}, ""
		for range len(reader.want) {
			body := reader.client.call("GET", base+"?q=archive-case&archived=true&limit=1"+cursor, "", 200)
			if reader.client.id != owner.id && strings.Contains(string(body), secret.String()) {
				f.t.Fatal("archived list revealed a hidden task")
			}
			page := decode[repository.Page[task.Task]](f.t, body)
			for _, item := range page.Items {
				got = append(got, item.ID)
			}
			if page.NextCursor == nil {
				break
			}
			cursor = "&cursor=" + url.QueryEscape(*page.NextCursor)
		}
		if !slices.Equal(got, reader.want) {
			f.t.Fatalf("archived pages = %v, want %v", got, reader.want)
		}
	}
}

// testRestore checks who can restore a task, what a refused restore leaves behind and what a restored task keeps.
func testRestore(f fixture04, owner, viewer, member, outside client, space, repo, hidden uuid.UUID) {
	f.t.Helper()
	base := "workspaces/" + space.String() + "/tasks"
	create := func(repository uuid.UUID, fields string) task.Task {
		f.t.Helper()
		return decode[task.Task](f.t, owner.call("POST", base, fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"Restore-case"%s}`, repository, fields), 201))
	}
	archive := func(item task.Task) task.Task {
		f.t.Helper()
		path := "tasks/" + item.ID.String()
		owner.call("DELETE", fmt.Sprintf("%s?version=%d", path, item.Version), "", 204)
		return decode[task.Task](f.t, owner.call("GET", path, "", 200))
	}
	restore := func(item task.Task) (string, string) {
		return "tasks/" + item.ID.String() + "/restore", fmt.Sprintf(`{"version":%d}`, item.Version)
	}
	events := func() int { return f.count("SELECT count(*) FROM activity_logs WHERE action='task.restored'") }

	active := create(repo, "")
	secret := archive(create(hidden, ""))
	item := create(repo, fmt.Sprintf(`,"status":"in_progress","priority":"high","due_date":"2026-12-31","assignee_ids":["%s","%s"]`, viewer.id, member.id))
	f.exec("INSERT INTO branches(id,workspace_id,task_id,repository_id,created_by,base_branch,base_sha,branch_name,status,error_code,idempotency_key,request_fingerprint) VALUES(uuidv7(),$1,$2,$3,$4,'main',repeat('a',40),'fix/restore-case','failed','fixture',uuidv7(),decode(repeat('00',32),'hex'))", space, item.ID, repo, owner.id)
	stored := archive(item)
	path, body := restore(stored)
	refuse := func(c client, path, body string, want int, wantCode string, headers ...string) {
		f.t.Helper()
		if got := code(f.t, c.call("POST", path, body, want, headers...)); wantCode != "" && got != wantCode {
			f.t.Fatalf("restore %s code %q, want %q", body, got, wantCode)
		}
	}
	refuse(viewer, path, body, 403, "")
	// With membership managed by GitHub, a member also needs push access, as for every other task change.
	f.exec("INSERT INTO github_managed_workspaces (workspace_id) VALUES ($1)", space)
	f.github.set(func() { f.github.repos[101].access[3] = repository.Pull })
	refuse(member, path, body, 403, "")
	f.github.set(func() { f.github.repos[101].access[3] = repository.Push })
	refuse(outside, path, body, 404, "")
	secretPath, secretBody := restore(secret)
	refuse(member, secretPath, secretBody, 404, "")
	refuse(owner, path, body, 403, "", "X-CSRF-Token", "")
	refuse(owner, path, body, 403, "", "Origin", "https://attacker.invalid")
	for _, invalid := range []string{`{}`, `{"version":0}`, `{"version":null}`, fmt.Sprintf(`{"version":%d,"status":"done"}`, stored.Version)} {
		refuse(owner, path, invalid, 400, "")
	}
	refuse(owner, path, `{"version":1}`, 409, "version_conflict")
	activePath, activeBody := restore(active)
	refuse(owner, activePath, activeBody, 409, "version_conflict")
	for _, before := range []task.Task{active, stored, secret} {
		if got := decode[task.Task](f.t, owner.call("GET", "tasks/"+before.ID.String(), "", 200)); got.Version != before.Version || (got.ArchivedAt == nil) != (before.ArchivedAt == nil) {
			f.t.Fatalf("refused restore changed %s", before.DisplayID)
		}
	}
	if events() != 0 {
		f.t.Fatal("refused restore was recorded")
	}

	// The column continued without the task, and one assignee left the workspace.
	last := create(repo, `,"status":"in_progress"`)
	f.exec("UPDATE workspace_members SET removed_at=now() WHERE workspace_id=$1 AND user_id=$2", space, viewer.id)
	restored := decode[task.Task](f.t, member.call("POST", path, body, 200))
	f.exec("DELETE FROM github_managed_workspaces WHERE workspace_id=$1", space)
	f.exec("UPDATE workspace_members SET removed_at=NULL WHERE workspace_id=$1 AND user_id=$2", space, viewer.id)
	if restored.ArchivedAt != nil || restored.Version != stored.Version+1 || restored.Status != "in_progress" || restored.TaskNumber != item.TaskNumber || restored.Priority != "high" ||
		restored.DueDate == nil || *restored.DueDate != "2026-12-31" || !slices.Equal(restored.AssigneeIDs, item.AssigneeIDs) || restored.RepositoryState != "active" {
		f.t.Fatalf("restored task %+v, before archiving %+v", restored, item)
	}
	if f.count("SELECT count(*) FROM tasks a JOIN tasks b ON b.id=$2 WHERE a.id=$1 AND a.position > b.position", item.ID, last.ID) != 1 {
		f.t.Fatal("restored task is not at the end of its column")
	}
	if f.count("SELECT count(*) FROM branches WHERE task_id=$1 AND branch_name='fix/restore-case'", item.ID) != 1 {
		f.t.Fatal("restore lost a branch")
	}
	if events() != 1 || f.count("SELECT count(*) FROM activity_logs WHERE action='task.restored' AND resource_id=$1 AND actor_id=$2 AND repository_id=$3 AND outcome='success'", item.ID, member.id, repo) != 1 {
		f.t.Fatal("restore was not recorded once")
	}
	listed := func(query string) bool {
		f.t.Helper()
		page := decode[repository.Page[task.Task]](f.t, owner.call("GET", base+"?q=restore-case"+query, "", 200))
		return slices.ContainsFunc(page.Items, func(row task.Task) bool { return row.ID == item.ID })
	}
	if !listed("") || listed("&archived=true") {
		f.t.Fatal("restored task is in the wrong list")
	}
	edited := decode[task.Task](f.t, owner.call("PATCH", "tasks/"+item.ID.String(), fmt.Sprintf(`{"version":%d,"title":"Restore-case edited"}`, restored.Version), 200))

	// Two people restore the task at the same time. Both have read it as archived when the held lock is released.
	path, body = restore(archive(edited))
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(f.ctx, "SELECT id FROM workspaces WHERE id=$1 FOR UPDATE", space); err != nil {
		f.t.Fatal(err)
	}
	results := make(chan *httptest.ResponseRecorder, 2)
	for _, c := range []client{owner, member} {
		go func() { results <- c.send("POST", path, body) }()
	}
	waiting := func() int {
		return f.count("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'")
	}
	for deadline := time.Now().Add(5 * time.Second); waiting() < 2; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			f.t.Fatal("the restores did not overlap")
		}
	}
	if err := tx.Commit(f.ctx); err != nil {
		f.t.Fatal(err)
	}
	first, second := <-results, <-results
	if first.Code == 409 {
		first, second = second, first
	}
	if first.Code != 200 || second.Code != 409 || code(f.t, second.Body.Bytes()) != "version_conflict" || events() != 2 {
		f.t.Fatalf("concurrent restores = %d and %d with %d events", first.Code, second.Code, events())
	}
}

// testDelete checks who can delete an archived task, that nothing shows it afterwards and which records stay.
func testDelete(f fixture04, owner, viewer, member, outside client, space, repo, hidden uuid.UUID) {
	f.t.Helper()
	base := "workspaces/" + space.String() + "/tasks"
	create := func(repository uuid.UUID) task.Task {
		f.t.Helper()
		return decode[task.Task](f.t, owner.call("POST", base, fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"Delete-case"}`, repository), 201))
	}
	archive := func(item task.Task) task.Task {
		f.t.Helper()
		path := "tasks/" + item.ID.String()
		owner.call("DELETE", fmt.Sprintf("%s?version=%d", path, item.Version), "", 204)
		return decode[task.Task](f.t, owner.call("GET", path, "", 200))
	}
	remove := func(c client, item task.Task, version int64, want int, wantCode string, headers ...string) {
		f.t.Helper()
		body := c.call("POST", "tasks/"+item.ID.String()+"/delete", fmt.Sprintf(`{"version":%d}`, version), want, headers...)
		if wantCode != "" && code(f.t, body) != wantCode {
			f.t.Fatalf("delete = %s, want %q", body, wantCode)
		}
	}
	role := func(name string) {
		f.exec("UPDATE workspace_members SET role=$3 WHERE workspace_id=$1 AND user_id=$2", space, member.id, name)
	}
	deleted := func() int { return f.count("SELECT count(*) FROM tasks WHERE deleted_at IS NOT NULL") }

	active, stored, secret := create(repo), archive(create(repo)), archive(create(hidden))
	f.exec("INSERT INTO branches(id,workspace_id,task_id,repository_id,created_by,base_branch,base_sha,branch_name,status,error_code,idempotency_key,request_fingerprint) VALUES(uuidv7(),$1,$2,$3,$4,'main',repeat('a',40),'fix/delete-case','failed','fixture',uuidv7(),decode(repeat('00',32),'hex'))", space, stored.ID, repo, owner.id)
	path := "tasks/" + stored.ID.String()

	remove(viewer, stored, stored.Version, 403, "")
	remove(member, stored, stored.Version, 403, "")
	remove(outside, stored, stored.Version, 404, "")
	remove(owner, stored, stored.Version, 403, "", "X-CSRF-Token", "")
	remove(owner, stored, stored.Version-1, 409, "version_conflict")
	remove(owner, active, active.Version, 409, "version_conflict")
	for _, invalid := range []string{`{}`, `{"version":0}`, `{"version":null}`} {
		owner.call("POST", path+"/delete", invalid, 400)
	}
	role("admin")
	defer role("member")
	remove(member, secret, secret.Version, 404, "")
	// With membership managed by GitHub, an admin also needs push access.
	f.exec("INSERT INTO github_managed_workspaces (workspace_id) VALUES ($1)", space)
	f.github.set(func() { f.github.repos[101].access[3] = repository.Pull })
	remove(member, stored, stored.Version, 403, "")
	f.github.set(func() { f.github.repos[101].access[3] = repository.Push })
	f.exec("DELETE FROM github_managed_workspaces WHERE workspace_id=$1", space)
	if deleted() != 0 || f.count("SELECT count(*) FROM activity_logs WHERE action='task.deleted'") != 0 {
		f.t.Fatal("a refused deletion had an effect")
	}
	if _, err := f.pool.Exec(f.ctx, "UPDATE tasks SET deleted_at=now() WHERE id=$1", active.ID); err == nil {
		f.t.Fatal("the database accepted the deletion of an active task")
	}

	remove(member, stored, stored.Version, 204, "")
	remove(owner, stored, stored.Version+1, 404, "")
	owner.call("GET", path, "", 404)
	owner.call("GET", path+"/branches", "", 404)
	owner.call("POST", path+"/restore", fmt.Sprintf(`{"version":%d}`, stored.Version+1), 404)
	owner.call("PATCH", path, fmt.Sprintf(`{"version":%d,"title":"Changed"}`, stored.Version+1), 404)
	for query, want := range map[string]uuid.UUID{"": active.ID, "&archived=true": secret.ID} {
		page := decode[repository.Page[task.Task]](f.t, owner.call("GET", base+"?q=delete-case"+query, "", 200))
		if len(page.Items) != 1 || page.Items[0].ID != want {
			f.t.Fatalf("list %q after a deletion: %+v", query, page.Items)
		}
	}
	if deleted() != 1 || f.count("SELECT count(*) FROM branches WHERE task_id=$1", stored.ID) != 1 {
		f.t.Fatal("deletion must keep the records of the task")
	}
	if f.count("SELECT count(*) FROM activity_logs WHERE action='task.deleted' AND resource_id=$1 AND actor_id=$2 AND repository_id=$3 AND outcome='success'", stored.ID, member.id, repo) != 1 {
		f.t.Fatal("deletion was not recorded once")
	}
	remove(owner, secret, secret.Version, 204, "")
	if next := create(repo); next.TaskNumber <= secret.TaskNumber {
		f.t.Fatalf("task number %d was used again", next.TaskNumber)
	}
}

// testActivityTasks checks which task and branch events name a task to open.
func testActivityTasks(f fixture04, owner, viewer, member, outside client, space, repo, hidden uuid.UUID) {
	f.t.Helper()
	base := "workspaces/" + space.String()
	create := func(title string) task.Task {
		f.t.Helper()
		item := decode[task.Task](f.t, owner.call("POST", base+"/tasks", fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"%s"}`, repo, title), 201))
		branchID := uuid.Must(uuid.NewV7())
		f.exec("INSERT INTO branches(id,workspace_id,task_id,repository_id,created_by,base_branch,base_sha,branch_name,status,error_code,idempotency_key,request_fingerprint) VALUES($1,$2,$3,$4,$5,'main',repeat('a',40),$6,'failed','fixture',uuidv7(),decode(repeat('00',32),'hex'))", branchID, space, item.ID, repo, owner.id, "fix/"+title)
		f.exec("INSERT INTO activity_logs(id,workspace_id,action,resource_type,resource_id,repository_id,outcome,metadata) VALUES(uuidv7(),$1,'branch.failed','branch',$2,$3,'failure',jsonb_build_object('branch_name',$4::text))", space, branchID, repo, "fix/"+title)
		return item
	}
	archive := func(item task.Task) {
		f.t.Helper()
		owner.call("DELETE", fmt.Sprintf("tasks/%s?version=%d", item.ID, item.Version), "", 204)
	}
	active, archived, deleted, moved := create("link-active"), create("link-archived"), create("link-deleted"), create("link-moved")
	archive(archived)
	archive(deleted)
	owner.call("POST", "tasks/"+deleted.ID.String()+"/delete", fmt.Sprintf(`{"version":%d}`, deleted.Version+1), 204)
	owner.call("PATCH", "tasks/"+moved.ID.String(), fmt.Sprintf(`{"version":%d,"repository_id":"%s"}`, moved.Version, hidden), 200)

	for name, reader := range map[string]struct {
		client
		readsHidden bool
	}{"owner": {owner, true}, "member": {member, false}} {
		tasks, branches := map[uuid.UUID]int{}, map[string]int{}
		for _, item := range decode[activity.Page](f.t, reader.call("GET", base+"/activity?limit=100", "", 200)).Items {
			if item.ResourceType != "task" && item.ResourceType != "branch" {
				if item.TaskID != nil {
					f.t.Fatalf("%s: %s names a task", name, item.Action)
				}
				continue
			}
			if item.ResourceID == nil {
				if item.TaskID != nil {
					f.t.Fatalf("%s: a redacted event names a task", name)
				}
				continue
			}
			var metadata map[string]string
			if err := json.Unmarshal(item.Metadata, &metadata); err != nil {
				f.t.Fatal(err)
			}
			for _, want := range []struct {
				task  task.Task
				title string
				open  bool
			}{{active, "link-active", true}, {archived, "link-archived", true}, {deleted, "link-deleted", false}, {moved, "link-moved", reader.readsHidden}} {
				switch {
				case item.ResourceType == "task" && *item.ResourceID == want.task.ID:
					tasks[want.task.ID]++
				case item.ResourceType == "branch" && metadata["branch_name"] == "fix/"+want.title:
					branches[want.title]++
				default:
					continue
				}
				if (item.TaskID != nil) != want.open || want.open && *item.TaskID != want.task.ID {
					f.t.Fatalf("%s: %s of %s names task %v, want open=%t", name, item.Action, want.title, item.TaskID, want.open)
				}
			}
		}
		for _, item := range []task.Task{active, archived, deleted, moved} {
			if tasks[item.ID] == 0 {
				f.t.Fatalf("%s: no event of task %s", name, item.ID)
			}
		}
		wantMoved := 0
		if reader.readsHidden {
			wantMoved = 1
		}
		if branches["link-active"] != 1 || branches["link-archived"] != 1 || branches["link-deleted"] != 1 || branches["link-moved"] != wantMoved {
			f.t.Fatalf("%s: branch events %v", name, branches)
		}
	}
}
