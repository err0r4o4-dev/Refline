//go:build integration

package database

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"refline/backend/internal/auth"
	"refline/backend/internal/middleware"
	"refline/backend/internal/notify"
	"refline/backend/internal/repository"
	"refline/backend/internal/settle"
	"refline/backend/internal/task"
	"refline/backend/internal/webhook"
	"refline/backend/migrations"
)

// fixtureCI answers CI reads per commit. Unknown commits are still running.
type fixtureCI struct {
	lock   sync.Mutex
	states map[string]string
	reads  []string
	tokens []string
	hook   func(sha string)
	slow   bool
	// limited answers as GitHub does for a user over the limit.
	limited bool
}

func (c *fixtureCI) Checks(ctx context.Context, token, owner, repo, sha string) repository.Checks {
	c.lock.Lock()
	state, slow, limited, hook := c.states[sha], c.slow, c.limited, c.hook
	c.hook = nil
	c.reads, c.tokens = append(c.reads, sha), append(c.tokens, token)
	c.lock.Unlock()
	if hook != nil {
		hook(sha)
	}
	if slow {
		<-ctx.Done()
		state = "unavailable"
	}
	if limited {
		return repository.Checks{State: "unavailable", Limited: true, Items: []repository.Check{}}
	}
	if state == "" {
		state = "running"
	}
	return repository.Checks{State: state, Items: []repository.Check{}}
}

func (c *fixtureCI) set(sha, state string) {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.states[sha] = state
}

func (c *fixtureCI) count(sha string) int {
	c.lock.Lock()
	defer c.lock.Unlock()
	total := 0
	for _, read := range c.reads {
		if read == sha {
			total++
		}
	}
	return total
}

// ChecksToken stands in for the installation token of the App.
func (c *fixtureCI) ChecksToken(_ context.Context, installation, repositoryID int64) (string, error) {
	return fmt.Sprintf("app-%d-%d", installation, repositoryID), nil
}

// mergedFixture follows tasks from a merge to Done.
type mergedFixture struct {
	*mergeFixture
	ci     *fixtureCI
	settle *settle.Service
}

// merged returns a branch whose merge is stored under its own commit but not yet applied to its task.
func (f mergedFixture) merged(t *testing.T, id uuid.UUID) string {
	t.Helper()
	sha := strings.ReplaceAll(uuid.NewString()+uuid.NewString(), "-", "")[:40]
	f.exec(`INSERT INTO pull_requests(id,workspace_id,branch_id,repository_id,number,state,head_sha,merge_sha,merged_at,provider_updated_at,merge_checks,merge_move_pending)
		SELECT uuidv7(),workspace_id,id,repository_id,(SELECT greatest(max(number),5000)+1 FROM pull_requests),'merged',$2,$3,now(),now(),'waiting',true FROM branches WHERE id=$1`, id, headSHA, sha)
	return sha
}

func (f mergedFixture) moves(t *testing.T) {
	t.Helper()
	if err := f.settle.Moves(f.ctx); err != nil {
		t.Fatal(err)
	}
}

// report stores a CI state on GitHub and settles its commit as a webhook does.
func (f mergedFixture) report(t *testing.T, sha, state string) {
	t.Helper()
	f.ci.set(sha, state)
	if err := f.settle.Commit(f.ctx, 11, 101, sha); err != nil {
		t.Fatal(err)
	}
}

func (f mergedFixture) status(t *testing.T, branch uuid.UUID, want string) {
	t.Helper()
	var got string
	if err := f.pool.QueryRow(f.ctx, "SELECT status FROM tasks WHERE id=$1", f.taskOf(branch)).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("task status = %s, want %s", got, want)
	}
}

func (f mergedFixture) taskOf(branch uuid.UUID) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	if err := f.pool.QueryRow(f.ctx, "SELECT task_id FROM branches WHERE id=$1", branch).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f mergedFixture) checks(branch uuid.UUID) string {
	f.t.Helper()
	var value string
	if err := f.pool.QueryRow(f.ctx, "SELECT coalesce((SELECT merge_checks FROM pull_requests WHERE branch_id=$1 ORDER BY number DESC LIMIT 1),'null')", branch).Scan(&value); err != nil {
		f.t.Fatal(err)
	}
	return value
}

// sibling moves a new branch to the task of another branch.
func (f mergedFixture) sibling(t *testing.T, branch uuid.UUID) uuid.UUID {
	t.Helper()
	id := f.branch(t)
	f.exec("UPDATE branches SET task_id=$2 WHERE id=$1", id, f.taskOf(branch))
	return id
}

func (f mergedFixture) mergeBranch(t *testing.T, id uuid.UUID) {
	t.Helper()
	f.open(t, id)
	if result, err := f.merge(id); err != nil || result.Action.Status != "succeeded" {
		t.Fatalf("merge = %+v, %v", result, err)
	}
}

func (f mergedFixture) task(t *testing.T, id uuid.UUID) task.Task {
	t.Helper()
	f.owner.t = t
	return decode[task.Task](t, f.owner.call("GET", "tasks/"+id.String(), "", 200))
}

func TestMergedStatusDisposable(t *testing.T) {
	f := mergedFixture{mergeFixture: newMergeFixture(t, "REFLINE_GITHUB_MERGED_STATUS_TEST_DATABASE_URL"), ci: &fixtureCI{states: map[string]string{}}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	f.settle = settle.NewService(f.pool, f.repositories, f.ci, logger).WithAppTokens(f.ci)
	f.service.WithSettler(f.settle)
	router := f.router.(chi.Router)
	require := auth.NewHandler(f.auth, false, logger).Require
	task.NewService(f.pool, f.repositories, logger).Register(router, require)
	f.settle.Register(router, require)
	webhook.NewHandler(f.pool, f.secret, logger).WithSettler(f.settle).Register(router)
	suite := func(sha, conclusion string) string {
		return fmt.Sprintf(`{"action":"completed","installation":{"id":11},"repository":{"id":101},"check_suite":{"head_sha":"%s","conclusion":"%s"}}`, sha, conclusion)
	}
	status := func(sha, state string) string {
		return fmt.Sprintf(`{"state":"%s","sha":"%s","installation":{"id":11},"repository":{"id":101}}`, state, sha)
	}
	send := func(t *testing.T, event, body string) {
		t.Helper()
		f.t = t
		f.deliver(event, uuid.NewString(), body, f.secret, 202)
	}

	t.Run("marks the first report of a merge", func(t *testing.T) {
		id := f.branch(t)
		f.open(t, id)
		if got := f.checks(id); got != "null" {
			t.Fatalf("open pull request has CI state %s", got)
		}
		if _, err := f.merge(id); err != nil {
			t.Fatal(err)
		}
		if f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND merge_checks='waiting' AND merge_checks_at IS NULL AND merge_move_pending", id) != 1 {
			t.Fatal("the merge was not marked")
		}
		f.exec("UPDATE pull_requests SET merge_checks='passed', merge_move_pending=false WHERE branch_id=$1", id)
		f.view(t, id)
		if f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND merge_checks='passed' AND NOT merge_move_pending", id) != 1 {
			t.Fatal("a repeated report changed the marked merge")
		}
	})

	t.Run("shows the most important CI state of a task", func(t *testing.T) {
		first := f.branch(t)
		if got := f.task(t, f.taskOf(first)); got.MergeChecks != nil {
			t.Fatalf("task without a merge has CI state %s", *got.MergeChecks)
		}
		f.mergeBranch(t, first)
		second := f.sibling(t, first)
		f.mergeBranch(t, second)
		for _, pair := range [][3]string{{"passed", "passed", "passed"}, {"passed", "none", "none"}, {"none", "unavailable", "unavailable"}, {"unavailable", "waiting", "waiting"}, {"failed", "waiting", "failed"}} {
			f.exec("UPDATE pull_requests SET merge_checks=$2 WHERE branch_id=$1", first, pair[0])
			f.exec("UPDATE pull_requests SET merge_checks=$2 WHERE branch_id=$1", second, pair[1])
			if got := f.task(t, f.taskOf(first)); got.MergeChecks == nil || *got.MergeChecks != pair[2] {
				t.Fatalf("CI state of %v = %v", pair, got.MergeChecks)
			}
		}
	})

	t.Run("moves a task to Merged and then to Done", func(t *testing.T) {
		id := f.branch(t)
		sha := f.merged(t, id)
		before := f.task(t, f.taskOf(id))
		f.moves(t)
		f.status(t, id, "merged")
		f.report(t, sha, "running")
		f.status(t, id, "merged")
		if f.checks(id) != "waiting" {
			t.Fatalf("running CI is stored as %s", f.checks(id))
		}
		f.report(t, sha, "passed")
		f.report(t, sha, "passed")
		f.moves(t)
		after := f.task(t, f.taskOf(id))
		if after.Status != "done" || after.Version != before.Version+2 {
			t.Fatalf("task = %s version %d, want done version %d", after.Status, after.Version, before.Version+2)
		}
		for _, action := range []string{"task.merged", "task.completed"} {
			if f.count("SELECT count(*) FROM activity_logs WHERE resource_id=$1 AND action=$2 AND actor_id IS NULL", f.taskOf(id), action) != 1 {
				t.Fatalf("%s must be recorded once without a person", action)
			}
		}
		if token := f.ci.tokens[len(f.ci.tokens)-1]; token != "app-11-101" {
			t.Fatalf("CI was read with %s", token)
		}
	})

	t.Run("keeps failed work in Merged until a re-run passes", func(t *testing.T) {
		id := f.branch(t)
		sha := f.merged(t, id)
		f.moves(t)
		f.report(t, sha, "failed")
		f.status(t, id, "merged")
		if f.checks(id) != "failed" {
			t.Fatalf("CI state = %s", f.checks(id))
		}
		f.report(t, sha, "running")
		f.status(t, id, "merged")
		f.report(t, sha, "passed")
		f.status(t, id, "done")
	})

	t.Run("does not finish work without a confirmed result", func(t *testing.T) {
		id := f.branch(t)
		sha := f.merged(t, id)
		f.moves(t)
		f.exec("UPDATE pull_requests SET merged_at=now()-interval '1 minute' WHERE branch_id=$1", id)
		f.report(t, sha, "none")
		if f.checks(id) != "waiting" {
			t.Fatalf("CI that may still start is stored as %s", f.checks(id))
		}
		f.exec("UPDATE pull_requests SET merged_at=now()-interval '3 minutes' WHERE branch_id=$1", id)
		f.report(t, sha, "none")
		if f.checks(id) != "none" {
			t.Fatalf("missing CI is stored as %s", f.checks(id))
		}
		f.report(t, sha, "unavailable")
		if f.checks(id) != "none" {
			t.Fatal("an unreadable result replaced the last one")
		}
		f.status(t, id, "merged")
	})

	t.Run("waits for all branches of a task", func(t *testing.T) {
		first := f.branch(t)
		second := f.sibling(t, first)
		deleted := f.sibling(t, first)
		f.exec("UPDATE branches SET deleted_at=now() WHERE id=$1", deleted)
		one := f.merged(t, first)
		f.moves(t)
		f.status(t, first, "todo")
		f.report(t, one, "passed")
		f.status(t, first, "todo")
		two := f.merged(t, second)
		f.moves(t)
		f.status(t, first, "merged")
		f.report(t, two, "failed")
		f.status(t, first, "merged")
		f.report(t, two, "passed")
		f.status(t, first, "done")
	})

	t.Run("deleting unmerged work does not move the task", func(t *testing.T) {
		first := f.branch(t)
		second := f.sibling(t, first)
		f.exec("UPDATE tasks SET status='in_progress' WHERE id=$1", f.taskOf(first))
		f.merged(t, first)
		f.moves(t)
		f.status(t, first, "in_progress")
		var name string
		if err := f.pool.QueryRow(f.ctx, "SELECT branch_name FROM branches WHERE id=$1", second).Scan(&name); err != nil {
			t.Fatal(err)
		}
		f.pulls.mu.Lock()
		f.pulls.refs["acme/api/"+name] = headSHA
		f.pulls.mu.Unlock()
		if result, _, err := f.service.Delete(f.ctx, f.member.id, second, uuid.New(), headSHA, name); err != nil || result.Branch.DeletedAt == nil {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		f.moves(t)
		f.status(t, first, "in_progress")
	})

	t.Run("counts new work on a merged branch", func(t *testing.T) {
		id := f.branch(t)
		sha := f.merged(t, id)
		f.moves(t)
		f.exec(`INSERT INTO pull_requests(id,workspace_id,branch_id,repository_id,number,state,head_sha,provider_updated_at)
			SELECT uuidv7(),workspace_id,id,repository_id,(SELECT max(number)+1 FROM pull_requests),'open',$2,now() FROM branches WHERE id=$1`, id, refSHA)
		f.report(t, sha, "passed")
		f.status(t, id, "merged")
	})

	t.Run("a closed pull request after the merge does not hold the task", func(t *testing.T) {
		id := f.branch(t)
		sha := f.merged(t, id)
		f.exec(`INSERT INTO pull_requests(id,workspace_id,branch_id,repository_id,number,state,head_sha,provider_updated_at)
			SELECT uuidv7(),workspace_id,id,repository_id,(SELECT max(number)+1 FROM pull_requests),'closed',$2,now() FROM branches WHERE id=$1`, id, refSHA)
		f.moves(t)
		f.status(t, id, "merged")
		if got := f.task(t, f.taskOf(id)).MergeChecks; got == nil || *got != "waiting" {
			t.Fatalf("shown CI state = %v", got)
		}
		f.report(t, sha, "passed")
		f.status(t, id, "done")
	})

	t.Run("respects what people and earlier merges decided", func(t *testing.T) {
		done := f.branch(t)
		f.merged(t, done)
		f.exec("UPDATE tasks SET status='done' WHERE id=$1", f.taskOf(done))
		archived := f.branch(t)
		archivedSHA := f.merged(t, archived)
		f.exec("UPDATE tasks SET archived_at=now() WHERE id=$1", f.taskOf(archived))
		f.moves(t)
		f.status(t, done, "done")
		f.status(t, archived, "todo")
		f.report(t, archivedSHA, "passed")
		f.status(t, archived, "todo")

		back := f.branch(t)
		backSHA := f.merged(t, back)
		f.moves(t)
		f.exec("UPDATE tasks SET status='in_progress' WHERE id=$1", f.taskOf(back))
		f.moves(t)
		f.report(t, backSHA, "passed")
		f.status(t, back, "in_progress")

		manual := f.branch(t)
		f.exec("UPDATE tasks SET status='merged' WHERE id=$1", f.taskOf(manual))
		f.moves(t)
		f.status(t, manual, "merged")

		mixed := f.branch(t)
		f.merged(t, mixed)
		f.exec("UPDATE pull_requests SET merge_checks=NULL, merge_move_pending=false WHERE branch_id=$1", mixed)
		newer := f.sibling(t, mixed)
		sha := f.merged(t, newer)
		f.moves(t)
		f.report(t, sha, "passed")
		f.status(t, mixed, "done")
	})

	t.Run("refuses an edit from before an automatic move", func(t *testing.T) {
		id := f.branch(t)
		f.merged(t, id)
		before := f.task(t, f.taskOf(id))
		f.moves(t)
		f.owner.t = t
		f.owner.call("PATCH", "tasks/"+before.ID.String(), fmt.Sprintf(`{"version":%d,"title":"Edited"}`, before.Version), 409)
	})

	t.Run("moves once for simultaneous events", func(t *testing.T) {
		id := f.branch(t)
		sha := f.merged(t, id)
		f.ci.set(sha, "passed")
		var group sync.WaitGroup
		for range 10 {
			group.Go(func() {
				if err := f.settle.Moves(f.ctx); err != nil {
					t.Error(err)
				}
				if err := f.settle.Commit(f.ctx, 11, 101, sha); err != nil {
					t.Error(err)
				}
			})
		}
		group.Wait()
		f.status(t, id, "done")
		if f.count("SELECT count(*) FROM activity_logs WHERE resource_id=$1 AND action IN ('task.merged','task.completed')", f.taskOf(id)) != 2 {
			t.Fatal("each move must be recorded once")
		}
	})

	t.Run("keeps the newer of two overlapping reads", func(t *testing.T) {
		id := f.branch(t)
		sha := f.merged(t, id)
		f.moves(t)
		f.ci.set(sha, "failed")
		f.ci.lock.Lock()
		f.ci.hook = func(string) { f.report(t, sha, "none") }
		f.ci.lock.Unlock()
		f.exec("UPDATE pull_requests SET merged_at=now()-interval '3 minutes' WHERE branch_id=$1", id)
		if err := f.settle.Commit(f.ctx, 11, 101, sha); err != nil {
			t.Fatal(err)
		}
		if f.checks(id) != "none" {
			t.Fatalf("the older read replaced the newer one with %s", f.checks(id))
		}
	})

	t.Run("reads only commits of active repositories that Refline follows", func(t *testing.T) {
		id := f.branch(t)
		sha := f.merged(t, id)
		f.moves(t)
		f.ci.set(sha, "passed")
		silent := func(name string, installation, repo int64) {
			t.Helper()
			if tracked, err := f.settle.Tracked(f.ctx, installation, repo, sha); err != nil || tracked {
				t.Fatalf("%s is followed: %v", name, err)
			}
			if err := f.settle.Commit(f.ctx, installation, repo, sha); err != nil || f.ci.count(sha) != 0 {
				t.Fatalf("%s was read: %v", name, err)
			}
		}
		silent("another installation", 12, 101)
		silent("another repository", 11, 102)
		f.exec("UPDATE repositories SET state='unavailable' WHERE id=$1", f.repo)
		silent("an inactive repository", 11, 101)
		f.exec("UPDATE repositories SET state='active' WHERE id=$1", f.repo)
		f.exec("UPDATE workspaces SET archived_at=now() WHERE id=$1", f.space)
		silent("an archived workspace", 11, 101)
		f.exec("UPDATE workspaces SET archived_at=NULL WHERE id=$1", f.space)
		if tracked, err := f.settle.Tracked(f.ctx, 11, 101, sha); err != nil || !tracked {
			t.Fatalf("the merge is not followed: %v", err)
		}
		f.status(t, id, "merged")
	})

	t.Run("reads a commit once for several tasks", func(t *testing.T) {
		first, second := f.branch(t), f.branch(t)
		sha := f.merged(t, first)
		f.merged(t, second)
		f.exec("UPDATE pull_requests SET merge_sha=$2 WHERE branch_id=$1", second, sha)
		f.moves(t)
		f.report(t, sha, "passed")
		f.status(t, first, "done")
		f.status(t, second, "done")
		if f.ci.count(sha) != 1 {
			t.Fatalf("%d CI reads for one commit", f.ci.count(sha))
		}
	})

	t.Run("a merge in Refline moves the task before the response", func(t *testing.T) {
		id := f.branch(t)
		f.open(t, id)
		f.member.t = t
		f.member.call("POST", "branches/"+id.String()+"/merge", `{"method":"merge","head_sha":"`+headSHA+`","commit_title":"Merge login","commit_message":"Summary of changes"}`, 200, "Idempotency-Key", uuid.NewString())
		f.status(t, id, "merged")
	})

	t.Run("a merge on GitHub moves the task by event or when it is viewed", func(t *testing.T) {
		id := f.branch(t)
		now := time.Now().UTC().Truncate(time.Second).Add(time.Minute)
		merged := pullEvent{action: "closed", head: fmt.Sprintf("feature/%03d-login", f.tasks), base: "main", state: "closed", sha: headSHA, number: 9001,
			installation: 11, repo: 101, headRepo: 101, created: now, updated: now, merged: true, mergedBy: 2}
		send(t, "pull_request", merged.body())
		f.status(t, id, "merged")

		id = f.branch(t)
		f.open(t, id)
		f.pulls.lock.Lock()
		for _, pull := range f.pulls.pulls {
			if pull.HeadBranch == fmt.Sprintf("feature/%03d-login", f.tasks) {
				pull.Open, pull.Merged, pull.MergeSHA, pull.MergedAt, pull.UpdatedAt = false, true, mergeSHA, time.Now(), time.Now()
			}
		}
		f.pulls.lock.Unlock()
		f.viewer.t = t
		f.viewer.call("GET", "branches/"+id.String()+"/merge", "", 200)
		f.status(t, id, "merged")
	})

	t.Run("CI events settle a merge only when everything has passed", func(t *testing.T) {
		id := f.branch(t)
		sha := f.merged(t, id)
		f.ci.set(sha, "running")
		send(t, "check_suite", suite(sha, "success"))
		f.status(t, id, "merged") // The event also applied the waiting merge.
		send(t, "status", status(sha, "pending"))
		if f.ci.count(sha) != 1 {
			t.Fatalf("%d CI reads, want one for the finished suite", f.ci.count(sha))
		}
		f.ci.set(sha, "failed")
		send(t, "check_suite", suite(sha, "failure"))
		if f.checks(id) != "failed" {
			t.Fatalf("CI state = %s", f.checks(id))
		}
		f.ci.set(sha, "passed")
		send(t, "status", status(sha, "success"))
		f.status(t, id, "done")
	})

	t.Run("ignores CI of commits that Refline does not follow", func(t *testing.T) {
		id := f.branch(t)
		sha := strings.Repeat("b", 40)
		before := f.count("SELECT count(*) FROM github_webhook_deliveries")
		f.ci.set(sha, "passed")
		send(t, "check_suite", suite(sha, "success"))
		send(t, "status", status(sha, "success"))
		if f.ci.count(sha) != 0 || f.count("SELECT count(*) FROM github_webhook_deliveries") != before {
			t.Fatal("an unknown commit caused a CI read or a stored delivery")
		}
		f.merged(t, id)
		f.exec("UPDATE pull_requests SET merge_sha=$2 WHERE branch_id=$1", id, sha)
		send(t, "status", status(sha, "success"))
		f.status(t, id, "done")
	})

	t.Run("answers GitHub in time when CI cannot be read", func(t *testing.T) {
		id := f.branch(t)
		sha := f.merged(t, id)
		f.ci.lock.Lock()
		f.ci.slow = true
		f.ci.lock.Unlock()
		started := time.Now()
		send(t, "check_suite", suite(sha, "success"))
		f.ci.lock.Lock()
		f.ci.slow = false
		f.ci.lock.Unlock()
		if took := time.Since(started); took > 4*time.Second {
			t.Fatalf("the response took %s", took)
		}
		f.status(t, id, "merged")
		if f.checks(id) != "waiting" {
			t.Fatalf("CI state = %s", f.checks(id))
		}
	})

	t.Run("a slow CI read does not hold back due messages", func(t *testing.T) {
		cipher, err := auth.NewTokenCipher(make([]byte, 32))
		if err != nil {
			t.Fatal(err)
		}
		chat := &fixtureChat{status: 204}
		notifier := notify.NewService(f.pool, cipher, notify.NewSender(chat), logger).WithSharedLimit(middleware.NewSharedLimit(f.pool))
		messages := chi.NewRouter()
		notifier.Register(messages, require)
		webhook.NewHandler(f.pool, f.secret, logger).WithSettler(f.settle).WithNotifications(notifier).Register(messages)
		usual, owner := f.router, f.owner.router
		f.router, f.owner.router = messages, messages
		defer func() { f.router, f.owner.router = usual, owner }()
		f.owner.t = t
		f.owner.call("PUT", "workspaces/"+f.space.String()+"/notifications/discord", `{"url":"`+discordHook+`","events":["ci_failed"],"enabled":true}`, 200)
		open := f.branch(t)
		f.open(t, open)
		sha := f.merged(t, f.branch(t))
		f.exec("UPDATE pull_requests SET head_sha=$2 WHERE branch_id=$1", open, sha)
		f.ci.lock.Lock()
		f.ci.slow = true
		f.ci.lock.Unlock()
		send(t, "check_suite", suite(sha, "failure"))
		f.ci.lock.Lock()
		f.ci.slow = false
		f.ci.lock.Unlock()
		if len(chat.sent()) != 1 {
			t.Fatalf("%d messages sent, want 1", len(chat.sent()))
		}
		f.exec("DELETE FROM notification_channels")
	})

	t.Run("a failing move does not change the result of a merge", func(t *testing.T) {
		id := f.branch(t)
		f.open(t, id)
		f.exec("ALTER TABLE tasks ADD CONSTRAINT fixture_block CHECK (status <> 'merged') NOT VALID")
		f.member.t = t
		f.member.call("POST", "branches/"+id.String()+"/merge", `{"method":"merge","head_sha":"`+headSHA+`","commit_title":"Merge login","commit_message":"Summary of changes"}`, 200, "Idempotency-Key", uuid.NewString())
		send(t, "check_suite", suite(strings.Repeat("c", 40), "success"))
		f.exec("ALTER TABLE tasks DROP CONSTRAINT fixture_block")
		f.status(t, id, "todo")
		f.moves(t)
		f.status(t, id, "merged")
	})

	refresh := func(t *testing.T, user client, want int) bool {
		t.Helper()
		user.t = t
		body := user.call("POST", "workspaces/"+f.space.String()+"/merge-checks", "", want)
		return want == 200 && decode[struct{ Changed bool }](t, body).Changed
	}
	// quiet leaves only the merges of the current test to be checked.
	quiet := func() {
		f.exec("UPDATE pull_requests SET merge_checks='passed', merge_move_pending=false WHERE state='merged'")
	}
	due := func(id uuid.UUID, age string) {
		f.exec("UPDATE pull_requests SET merge_checks_at=now()-$2::interval WHERE branch_id=$1", id, age)
	}

	t.Run("an open board settles merges without webhooks", func(t *testing.T) {
		quiet()
		id := f.branch(t)
		sha := f.merged(t, id)
		if !refresh(t, f.member, 200) {
			t.Fatal("the unfinished move was not reported")
		}
		f.status(t, id, "merged")
		if token := f.ci.tokens[len(f.ci.tokens)-1]; strings.HasPrefix(token, "app-") {
			t.Fatal("a member's request used the token of the App")
		}
		f.ci.set(sha, "passed")
		if refresh(t, f.owner, 200) || f.ci.count(sha) != 1 {
			t.Fatal("CI was read again within 25 seconds")
		}
		due(id, "26 seconds")
		if !refresh(t, f.owner, 200) {
			t.Fatal("the finished task was not reported")
		}
		f.status(t, id, "done")
		due(id, "1 hour")
		if refresh(t, f.owner, 200) || f.ci.count(sha) != 2 {
			t.Fatal("passed CI was read again")
		}
	})

	t.Run("an open board notices a re-run after five minutes", func(t *testing.T) {
		quiet()
		id := f.branch(t)
		sha := f.merged(t, id)
		f.ci.set(sha, "failed")
		refresh(t, f.member, 200)
		f.ci.set(sha, "passed")
		due(id, "4 minutes")
		refresh(t, f.member, 200)
		f.status(t, id, "merged")
		due(id, "301 seconds")
		refresh(t, f.member, 200)
		f.status(t, id, "done")
	})

	t.Run("an open board shows a result that cannot be read", func(t *testing.T) {
		quiet()
		id := f.branch(t)
		f.ci.set(f.merged(t, id), "unavailable")
		if !refresh(t, f.member, 200) || f.checks(id) != "unavailable" {
			t.Fatalf("CI state = %s", f.checks(id))
		}
		f.status(t, id, "merged")
	})

	t.Run("a limited member does not hide a stored result", func(t *testing.T) {
		quiet()
		failed, waiting := f.branch(t), f.branch(t)
		f.ci.set(f.merged(t, failed), "failed")
		sha := f.merged(t, waiting)
		refresh(t, f.member, 200)
		limit := func(limited bool) {
			f.ci.lock.Lock()
			defer f.ci.lock.Unlock()
			f.ci.limited = limited
		}
		limit(true)
		defer limit(false)
		due(failed, "301 seconds")
		due(waiting, "26 seconds")
		if refresh(t, f.member, 200) || f.checks(failed) != "failed" || f.checks(waiting) != "waiting" {
			t.Fatalf("CI states = %s, %s", f.checks(failed), f.checks(waiting))
		}
		limit(false)
		f.ci.set(sha, "passed")
		due(waiting, "26 seconds")
		refresh(t, f.owner, 200)
		f.status(t, waiting, "done")
	})

	t.Run("reads at most five commits per request", func(t *testing.T) {
		quiet()
		shas := []string{}
		for range 6 {
			shas = append(shas, f.merged(t, f.branch(t)))
		}
		total := func() (reads int) {
			for _, sha := range shas {
				reads += f.ci.count(sha)
			}
			return reads
		}
		refresh(t, f.member, 200)
		if total() != 5 {
			t.Fatalf("%d reads, want 5", total())
		}
		refresh(t, f.member, 200)
		if total() != 6 {
			t.Fatalf("%d reads, want 6", total())
		}
	})

	t.Run("only people who can change tasks start a check", func(t *testing.T) {
		quiet()
		id := f.branch(t)
		sha := f.merged(t, id)
		refresh(t, f.viewer, 403)
		refresh(t, f.outsider, 404)
		f.github.set(func() { f.github.repos[101].access[2] = repository.Pull })
		refresh(t, f.member, 200)
		f.github.set(func() { f.github.repos[101].access[2] = repository.Push })
		if f.ci.count(sha) != 0 || f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND merge_checks_at IS NULL", id) != 1 {
			t.Fatal("a member without push access used up the check of others")
		}
		refresh(t, f.member, 200)
		if f.ci.count(sha) != 1 {
			t.Fatal("a member with push access must start the check")
		}
	})

	t.Run("migration can be rolled back and applied again", func(t *testing.T) {
		id := f.branch(t)
		f.mergeBranch(t, id)
		f.exec("UPDATE tasks SET status='merged' WHERE id=$1", f.taskOf(id))
		db, err := sql.Open("pgx", f.pool.Config().ConnString())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := migrator.DownTo(f.ctx, 15); err != nil {
			t.Fatal(err)
		}
		if f.count("SELECT count(*) FROM tasks WHERE id=$1 AND status='in_progress'", f.taskOf(id)) != 1 {
			t.Fatal("a merged task must return to in progress")
		}
		if _, err := migrator.Up(f.ctx); err != nil {
			t.Fatal(err)
		}
		f.pool.Reset()
		if got := f.task(t, f.taskOf(id)); f.checks(id) != "null" || got.MergeChecks != nil {
			t.Fatal("an earlier merge must stay without a CI state")
		}
	})
}
