//go:build integration

package database

import (
	"context"
	"database/sql"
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
	label := decode[task.Label](t, owner.call("POST", base+"/labels", `{"name":"Backend","color":"#ff6b35"}`, 201))
	otherLabel := decode[task.Label](t, outside.call("POST", otherBase+"/labels", `{"name":"Private","color":"#ff6b35"}`, 201))
	viewer.call("POST", base+"/labels", `{"name":"Denied","color":"#ffffff"}`, 403)
	owner.call("POST", base+"/labels", `{"name":" backend ","color":"#123456"}`, 409)
	owner.call("PATCH", base+"/labels/"+otherLabel.ID.String(), `{"name":"Denied"}`, 404)
	create := func(repoID, assignee, labelID uuid.UUID) string {
		return fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"Fix task","status":"todo","priority":"high","assignee_ids":["%s"],"label_ids":["%s"],"due_date":"2026-12-31"}`, repoID, assignee, labelID)
	}
	owner.call("POST", base+"/tasks", create(repo.ID, outside.id, label.ID), 400)
	owner.call("POST", base+"/tasks", fmt.Sprintf(`{"repository_id":"%s","title":"Missing type"}`, repo.ID), 400)
	owner.call("POST", base+"/tasks", fmt.Sprintf(`{"repository_id":"%s","title":"Invalid type","task_type":"unknown"}`, repo.ID), 400)
	owner.call("POST", base+"/tasks", create(repo.ID, member.id, otherLabel.ID), 400)
	owner.call("POST", base+"/tasks", create(external.ID, member.id, label.ID), 404)
	viewer.call("POST", base+"/tasks", create(repo.ID, member.id, label.ID), 403)
	outside.call("POST", base+"/tasks", create(repo.ID, member.id, label.ID), 404)
	if f.count("SELECT count(*) FROM tasks") != 0 {
		t.Fatal("invalid create left tasks")
	}
	first := decode[task.Task](t, member.call("POST", base+"/tasks", create(repo.ID, member.id, label.ID), 201))
	if first.DisplayID != "REF-001" || first.Version != 1 || first.TaskType == nil || *first.TaskType != "fix" || len(first.AssigneeIDs) != 1 || len(first.LabelIDs) != 1 {
		t.Fatalf("invalid task result %+v", first)
	}
	if _, err := pool.Exec(ctx, "UPDATE tasks SET task_type='unknown' WHERE id=$1", first.ID); !violates(err, "23514", "tasks_task_type_check") {
		t.Fatal("database accepted an unsupported task type")
	}
	path := "tasks/" + first.ID.String()
	testBranchSuggestions(f, naming, owner, viewer, member, outside, first, repo.ID, external.ID)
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
	member.call("DELETE", base+"/labels/"+label.ID.String(), "", 403)
	if got := decode[task.Task](t, owner.call("GET", path, "", 200)); got.Version != 2 || len(got.LabelIDs) != 1 || got.LabelIDs[0] != label.ID {
		t.Fatal("actor without repository access changed task labels")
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
	before := page.Items[0]
	after := page.Items[1]
	reordered := decode[task.Task](t, owner.call("PATCH", "tasks/"+after.ID.String(), fmt.Sprintf(`{"version":%d,"before_task_id":"%s"}`, after.Version, before.ID), 200))
	if reordered.Position == after.Position {
		t.Fatal("reorder did not update position")
	}
	owner.call("DELETE", base+"/labels/"+label.ID.String(), "", 204)
	changed := decode[task.Task](t, owner.call("GET", path, "", 200))
	if len(changed.LabelIDs) != 0 || changed.Version != 3 {
		t.Fatal("label removal did not update task state")
	}
	owner.call("DELETE", path+"?version=2", "", 409)
	owner.call("DELETE", path+"?version=3", "", 204)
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
	owner.call("GET", base+"/labels?cursor=", "", 400)
	if page := decode[repository.Page[task.Task]](t, owner.call("GET", base+"/tasks?repository_id="+destination.ID.String(), "", 200)); len(page.Items) != 0 {
		t.Fatal("archived task listed")
	}
	// A new association can appear while the deletion is waiting on GitHub.
	// The transaction must recheck the affected repositories, including archived tasks.
	raceLabel := decode[task.Label](t, member.call("POST", base+"/labels", `{"name":"Race label","color":"#123456"}`, 201))
	activeTask := decode[task.Task](t, member.call("GET", "tasks/"+visible.Items[0].ID.String(), "", 200))
	linked := decode[task.Task](t, member.call("PATCH", "tasks/"+activeTask.ID.String(), fmt.Sprintf(`{"version":%d,"label_ids":["%s"]}`, activeTask.Version, raceLabel.ID), 200))
	github.set(func() {
		github.onScan = func() {
			f.exec("INSERT INTO task_labels(workspace_id,task_id,label_id) VALUES($1,$2,$3)", space.ID, first.ID, raceLabel.ID)
		}
	})
	member.call("DELETE", base+"/labels/"+raceLabel.ID.String(), "", 403)
	if got := decode[task.Task](t, member.call("GET", "tasks/"+linked.ID.String(), "", 200)); got.Version != linked.Version || len(got.LabelIDs) != 1 || got.LabelIDs[0] != raceLabel.ID {
		t.Fatal("failed concurrent label deletion changed accessible task")
	}
	if got := decode[task.Task](t, owner.call("GET", path, "", 200)); len(got.LabelIDs) != 1 || got.LabelIDs[0] != raceLabel.ID {
		t.Fatal("failed concurrent label deletion changed inaccessible task")
	}
	owner.call("DELETE", base+"/labels/"+raceLabel.ID.String(), "", 204)
	if f.count("SELECT count(*) FROM activity_logs WHERE action='task.created'") != 9 {
		t.Fatal("task activity missing")
	}
	if _, err := pool.Exec(ctx, "INSERT INTO task_labels(workspace_id,task_id,label_id) VALUES($1,$2,$3)", space.ID, first.ID, otherLabel.ID); err == nil {
		t.Fatal("cross-workspace label FK accepted")
	}
	if _, err := pool.Exec(ctx, "INSERT INTO task_assignees(workspace_id,task_id,user_id) VALUES($1,$2,$3)", space.ID, first.ID, outside.id); err == nil {
		t.Fatal("cross-workspace assignee FK accepted")
	}
	testRemovedAssignee(f, owner, member, space.ID, repo.ID, destination.ID)
	testTaskLocks(f, owner, member, space.ID, repo.ID, destination.ID)
	testListProofs(f, owner, space.ID, repo.ID)
	testHiddenSearch(f, owner, member, space.ID, destination.ID)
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
	finish(tx, start(member, "POST", base+"/labels", `{"name":"Demoted","color":"#123456"}`), 403)
	f.exec("UPDATE workspace_members SET role='member' WHERE workspace_id=$1 AND user_id=$2", space, member.id)

	// A move locks repositories in ID order, like the webhook. While it waits
	// for the lower ID it must not hold the higher one.
	item := decode[task.Task](f.t, owner.call("POST", base+"/tasks", fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"Lock order"}`, high), 201))
	path := "tasks/" + item.ID.String()

	// Reads use a snapshot, so they finish while a writer holds every lock.
	tx = hold("SELECT w.id FROM workspaces w JOIN workspace_members m ON m.workspace_id=w.id JOIN repositories r ON r.workspace_id=w.id WHERE w.id=$1 FOR UPDATE", space)
	for _, read := range []string{path, base + "/tasks", base + "/labels"} {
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
	label := decode[task.Label](f.t, owner.call("POST", base+"/labels", `{"name":"Inactive","color":"#123456"}`, 201))
	create := func(title string) task.Task {
		f.t.Helper()
		body := fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"%s","label_ids":["%s"]}`, inactive, title, label.ID)
		return decode[task.Task](f.t, owner.call("POST", base+"/tasks", body, 201))
	}
	moving, staying := create("Moving"), create("Staying")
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
		page := decode[repository.Page[task.Task]](f.t, owner.call("GET", base+"/tasks?label_id="+label.ID.String(), "", 200))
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
		member.call("GET", path, "", 404)
		if page := decode[repository.Page[task.Task]](f.t, member.call("GET", base+"/tasks?label_id="+label.ID.String(), "", 200)); len(page.Items) != 0 {
			f.t.Fatal("inactive repository exposed tasks without GitHub access")
		}
	}
	f.deliver("installation", "task-inactive-suspend", `{"action":"suspend","installation":{"id":11},"sender":{"id":1}}`, f.secret, 202)
	readOnly("unavailable") // The App can still reach the repository, as after a missed webhook.
	patch(owner, moving, fmt.Sprintf(`"repository_id":"%s"`, active), 404)
	f.github.set(func() { f.github.suspended = map[int64]bool{11: true} })
	owner.call("GET", path, "", 404)
	if page := decode[repository.Page[task.Task]](f.t, owner.call("GET", base+"/tasks?label_id="+label.ID.String(), "", 200)); len(page.Items) != 0 {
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
	f.github.set(func() {
		f.github.onScan = func() { f.exec("UPDATE repositories SET state='disconnected' WHERE id=$1", inactive) }
	})
	if got := code(f.t, owner.call("GET", base+"/tasks?label_id="+label.ID.String(), "", 409)); got != "repository_unavailable" {
		f.t.Fatalf("changed repository state code %q", got)
	}
	readOnly("disconnected")

	// Moving needs GitHub access to the inactive source.
	patch(member, moving, fmt.Sprintf(`"repository_id":"%s"`, active), 404)
	moved := decode[task.Task](f.t, patch(owner, moving, fmt.Sprintf(`"repository_id":"%s"`, active), 200))
	if moved.RepositoryID != active || moved.RepositoryState != "active" || len(moved.LabelIDs) != 1 {
		f.t.Fatalf("inactive task did not move: %+v", moved)
	}
	patch(owner, moved, `"title":"Editable again"`, 200)

	// Members cannot change tasks in the inactive repository through a label,
	// even with GitHub access. Admins can, even without it, because the
	// repository may no longer exist.
	f.github.set(func() { f.github.repos[102].access[3] = repository.Push })
	member.call("GET", stayingPath, "", 200)
	member.call("DELETE", base+"/labels/"+label.ID.String(), "", 403)
	f.github.set(func() { delete(f.github.repos[102].access, 3) })
	f.exec("UPDATE workspace_members SET role='admin' WHERE workspace_id=$1 AND user_id=$2", space, member.id)
	member.call("DELETE", base+"/labels/"+label.ID.String(), "", 204)
	if got := decode[task.Task](f.t, owner.call("GET", stayingPath, "", 200)); len(got.LabelIDs) != 0 || got.Version != staying.Version+1 {
		f.t.Fatalf("label removal did not update the inactive task: %+v", got)
	}
	f.github.set(func() { delete(f.github.repos[102].access, 1) })
	owner.call("GET", stayingPath, "", 404)
}

// testListProofs checks that a list asks GitHub once per installation, and that
// one failing installation does not hide the others.
func testListProofs(f fixture04, owner client, space, first uuid.UUID) {
	f.t.Helper()
	base := "workspaces/" + space.String()
	second := decode[repository.Repository](f.t, owner.call("POST", base+"/repositories", `{"github_repo_id":"103","github_installation_id":"12"}`, 201))
	label := decode[task.Label](f.t, owner.call("POST", base+"/labels", `{"name":"Proofs","color":"#123456"}`, 201))
	for _, repo := range []uuid.UUID{first, second.ID} {
		owner.call("POST", base+"/tasks", fmt.Sprintf(`{"repository_id":"%s","task_type":"fix","title":"Proofs","label_ids":["%s"]}`, repo, label.ID), 201)
	}
	type page struct {
		Items      []task.Task
		Incomplete *bool
	}
	list := func(incomplete bool, want ...uuid.UUID) {
		f.t.Helper()
		got := decode[page](f.t, owner.call("GET", base+"/tasks?label_id="+label.ID.String(), "", 200))
		if got.Incomplete == nil || *got.Incomplete != incomplete || len(got.Items) != len(want) {
			f.t.Fatalf("unexpected list %+v", got)
		}
		for i, id := range want {
			if got.Items[i].RepositoryID != id || len(got.Items[i].LabelIDs) != 1 {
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

	// The whole board spans three repositories in two installations.
	f.github.set(func() { f.github.listed, f.github.scanned, f.github.looked = 0, 0, 0 })
	owner.call("GET", base+"/tasks", "", 200)
	f.github.set(func() {
		if f.github.listed != 1 || f.github.scanned != 2 || f.github.looked != 0 {
			f.t.Errorf("list used %d installation, %d scan and %d repository calls", f.github.listed, f.github.scanned, f.github.looked)
		}
	})
	list(false, first, second.ID)
	for _, err := range []error{apperr.ProviderUnavailable, apperr.ProviderRateLimited} {
		fault(err, 12)
		list(true, first)
	}
	labelPath := base + "/labels/" + label.ID.String()
	owner.call("DELETE", labelPath, "", 429)
	fault(apperr.ProviderDenied, 12)
	list(false, first)
	owner.call("DELETE", labelPath, "", 403)
	fault(auth.ErrGitHubAuthorization, 12)
	owner.call("GET", base+"/tasks", "", 401)
	fault(apperr.ProviderUnavailable, 11, 12)
	owner.call("GET", base+"/tasks", "", 502)
	fault(nil)
	list(false, first, second.ID)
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
