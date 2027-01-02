//go:build integration

package database

import (
	"bytes"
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
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/branch"
	"refline/backend/internal/repository"
	"refline/backend/internal/settle"
	"refline/backend/internal/task"
	"refline/backend/migrations"
)

// fixtureCommits answers like GitHub about the head of a branch and about the commits that its base has.
type fixtureCommits struct {
	lock     sync.Mutex
	next     int
	heads    map[string]string // By branch name. Without an entry, the branch is at its first commit.
	inBase   map[string]bool   // By commit.
	gone     map[string]bool   // GitHub has no such branch.
	baseGone bool
	reads    map[string]int
	err      error
	hook     func()
}

func (c *fixtureCommits) BranchRef(_ context.Context, _, _, _, name string) (string, error) {
	c.lock.Lock()
	hook := c.hook
	c.hook = nil
	c.reads[name]++
	head, gone, err := c.heads[name], c.gone[name], c.err
	c.lock.Unlock()
	if hook != nil {
		hook()
	}
	switch {
	case err != nil:
		return "", err
	case gone:
		return "", apperr.ProviderNotFound
	case head == "":
		return refSHA, nil
	}
	return head, nil
}

func (c *fixtureCommits) HasCommits(_ context.Context, _, _, _, base, sha string) (bool, error) {
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.baseGone || base != "main" {
		return false, apperr.ProviderNotFound
	}
	return !c.inBase[sha], nil
}

// move puts a new commit at the head of the branch.
func (c *fixtureCommits) move(name string, inBase bool) {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.next++
	sha := fmt.Sprintf("%040x", c.next)
	c.heads[name], c.inBase[sha] = sha, inBase
}

func (c *fixtureCommits) set(change func()) {
	c.lock.Lock()
	defer c.lock.Unlock()
	change()
}

// watchedBranches runs a hook around each answer about a branch.
type watchedBranches struct {
	settle.Branches
	found, gone func(context.Context)
}

func (w watchedBranches) FindMerge(ctx context.Context, actor, id uuid.UUID) (bool, error) {
	found, err := w.Branches.FindMerge(ctx, actor, id)
	if w.found != nil {
		w.found(ctx)
	}
	return found, err
}

func (w watchedBranches) RecordGone(ctx context.Context, actor, id uuid.UUID) (bool, error) {
	if w.gone != nil {
		w.gone(ctx)
	}
	return w.Branches.RecordGone(ctx, actor, id)
}

func TestBranchCommitsDisposable(t *testing.T) {
	ci := &fixtureCI{states: map[string]string{}}
	f := mergedFixture{mergeFixture: newMergeFixture(t, "REFLINE_GITHUB_BRANCH_COMMITS_TEST_DATABASE_URL"), ci: ci}
	commits := &fixtureCommits{heads: map[string]string{}, inBase: map[string]bool{}, gone: map[string]bool{}, reads: map[string]int{}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	f.settle = settle.NewService(f.pool, f.repositories, ci, logger).WithCommits(commits, f.service)
	f.service.WithSettler(f.settle)
	router := f.router.(chi.Router)
	require := auth.NewHandler(f.auth, false, logger).Require
	task.NewService(f.pool, f.repositories, logger).Register(router, require)
	f.settle.Register(router, require)

	name := func(id uuid.UUID) (value string) {
		if err := f.pool.QueryRow(f.ctx, "SELECT branch_name FROM branches WHERE id=$1", id).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	push := func(id uuid.UUID) { commits.move(name(id), false) }
	reads := func(id uuid.UUID) int {
		head := name(id)
		commits.lock.Lock()
		defer commits.lock.Unlock()
		return commits.reads[head]
	}
	due := func(id uuid.UUID, age string) {
		f.exec("UPDATE branches SET commits_checked_at=now()-$2::interval WHERE id=$1", id, age)
	}
	refresh := func(t *testing.T, user client, want int) bool {
		t.Helper()
		user.t = t
		body := user.call("POST", "workspaces/"+f.space.String()+"/merge-checks", "", want)
		return want == 200 && decode[struct{ Changed bool }](t, body).Changed
	}
	shown := func(t *testing.T, id uuid.UUID) bool {
		t.Helper()
		f.viewer.t = t
		return decode[branch.Operation](t, f.viewer.call("GET", "branches/"+id.String(), "", 200)).HasCommits
	}
	// fresh returns a new branch and leaves no other branch to be checked.
	fresh := func(t *testing.T) uuid.UUID {
		t.Helper()
		f.exec("UPDATE branches SET has_commits=true, commits_checked_at=now()")
		return f.branch(t)
	}
	branch.NewCreationService(f.pool, f.repositories, f.pulls, logger).Register(router, require)

	t.Run("the first pushed commit starts the task once", func(t *testing.T) {
		id := fresh(t)
		if refresh(t, f.member, 200) || shown(t, id) {
			t.Fatal("a branch without commits changed")
		}
		f.status(t, id, "todo")
		push(id)
		if refresh(t, f.member, 200) || reads(id) != 1 {
			t.Fatal("the branch was read again within 25 seconds")
		}
		due(id, "26 seconds")
		if !refresh(t, f.member, 200) || !shown(t, id) {
			t.Fatal("the pushed commit was not found")
		}
		f.status(t, id, "in_progress")
		if f.count("SELECT count(*) FROM activity_logs WHERE resource_id=$1 AND action='task.started' AND actor_id IS NULL", f.taskOf(id)) != 1 {
			t.Fatal("the move is not in the activity")
		}
		f.exec("UPDATE tasks SET status='todo' WHERE id=$1", f.taskOf(id))
		due(id, "4 minutes")
		if refresh(t, f.member, 200) || reads(id) != 2 {
			t.Fatal("a branch with commits was read again within 5 minutes")
		}
		due(id, "301 seconds")
		if refresh(t, f.member, 200) || reads(id) != 3 {
			t.Fatal("a branch with commits must be read again, and nothing changed")
		}
		f.status(t, id, "todo")
	})

	t.Run("only a task in To do moves", func(t *testing.T) {
		for _, status := range []string{"in_progress", "merged", "done"} {
			id := fresh(t)
			f.exec("UPDATE tasks SET status=$2 WHERE id=$1", f.taskOf(id), status)
			push(id)
			if !refresh(t, f.member, 200) || !shown(t, id) {
				t.Fatalf("commits of a task in %s were not reported", status)
			}
			f.status(t, id, status)
		}
	})

	t.Run("an older branch is read every five minutes", func(t *testing.T) {
		id := fresh(t)
		f.exec("UPDATE branches SET created_at=now()-interval '25 hours' WHERE id=$1", id)
		refresh(t, f.member, 200)
		due(id, "4 minutes")
		refresh(t, f.member, 200)
		if reads(id) != 1 {
			t.Fatalf("%d reads, want 1", reads(id))
		}
		due(id, "301 seconds")
		refresh(t, f.member, 200)
		if reads(id) != 2 {
			t.Fatalf("%d reads, want 2", reads(id))
		}
	})

	t.Run("a failed read changes nothing and is repeated", func(t *testing.T) {
		id := fresh(t)
		push(id)
		commits.set(func() { commits.err = apperr.ProviderUnavailable })
		if refresh(t, f.member, 200) || shown(t, id) {
			t.Fatal("a failed read was stored")
		}
		commits.set(func() { commits.err = nil })
		due(id, "26 seconds")
		if !refresh(t, f.member, 200) {
			t.Fatal("the read was not repeated")
		}
	})

	t.Run("skips branches that cannot get a first commit", func(t *testing.T) {
		deleted, unconfirmed, archived, merged := fresh(t), f.branch(t), f.branch(t), f.branch(t)
		f.exec("UPDATE branches SET deleted_at=now() WHERE id=$1", deleted)
		f.exec("UPDATE branches SET status='unknown', remote_sha=NULL WHERE id=$1", unconfirmed)
		f.exec("UPDATE tasks SET archived_at=now() WHERE id=$1", f.taskOf(archived))
		f.merged(t, merged)
		refresh(t, f.member, 200)
		for _, id := range []uuid.UUID{deleted, unconfirmed, archived, merged} {
			if reads(id) != 0 {
				t.Fatalf("%s was read", name(id))
			}
		}
	})

	t.Run("a branch deleted during the read stays unchanged", func(t *testing.T) {
		id := fresh(t)
		push(id)
		commits.set(func() { commits.hook = func() { f.exec("UPDATE branches SET deleted_at=now() WHERE id=$1", id) } })
		if refresh(t, f.member, 200) {
			t.Fatal("a deleted branch was reported")
		}
		f.status(t, id, "todo")
	})

	t.Run("a locked branch is left to the next request", func(t *testing.T) {
		id := fresh(t)
		push(id)
		tx, err := f.pool.Begin(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(f.ctx)
		commits.set(func() {
			commits.hook = func() {
				if _, err := tx.Exec(f.ctx, "SELECT 1 FROM branches WHERE id=$1 FOR UPDATE", id); err != nil {
					t.Error(err)
				}
			}
		})
		if refresh(t, f.member, 200) {
			t.Fatal("a locked branch was changed")
		}
		if err := tx.Rollback(f.ctx); err != nil {
			t.Fatal(err)
		}
		due(id, "26 seconds")
		if !refresh(t, f.member, 200) {
			t.Fatal("the released branch was not changed")
		}
	})

	t.Run("reads at most five branches per request", func(t *testing.T) {
		ids := []uuid.UUID{fresh(t)}
		for range 5 {
			ids = append(ids, f.branch(t))
		}
		for _, want := range []int{5, 6} {
			refresh(t, f.member, 200)
			total := 0
			for _, id := range ids {
				total += reads(id)
			}
			if total != want {
				t.Fatalf("%d reads, want %d", total, want)
			}
		}
	})

	t.Run("only people who can change tasks start a check", func(t *testing.T) {
		id := fresh(t)
		push(id)
		refresh(t, f.viewer, 403)
		refresh(t, f.outsider, 404)
		f.github.set(func() { f.github.repos[101].access[2] = repository.Pull })
		refresh(t, f.member, 200)
		f.github.set(func() { f.github.repos[101].access[2] = repository.Push })
		if reads(id) != 0 || f.count("SELECT count(*) FROM branches WHERE id=$1 AND commits_checked_at IS NULL", id) != 1 {
			t.Fatal("a member without push access used up the check of others")
		}
		if !refresh(t, f.member, 200) {
			t.Fatal("a member with push access must start the check")
		}
	})

	// look is the same check without the request limit of the endpoint.
	look := func(t *testing.T) bool {
		t.Helper()
		changed, err := f.settle.Refresh(repository.WithLookupMemo(f.ctx), f.member.id, f.space)
		if err != nil {
			t.Fatal(err)
		}
		return changed
	}
	land := func(id uuid.UUID) {
		head := name(id)
		commits.set(func() { commits.inBase[commits.heads[head]] = true })
	}
	mergedAt := func(t *testing.T, id uuid.UUID) *time.Time {
		t.Helper()
		f.viewer.t = t
		return decode[branch.Operation](t, f.viewer.call("GET", "branches/"+id.String(), "", 200)).MergedAt
	}
	// working returns a branch whose commits were found and that is due again.
	working := func(t *testing.T) uuid.UUID {
		t.Helper()
		id := fresh(t)
		push(id)
		if !look(t) {
			t.Fatal("the commit was not found")
		}
		due(id, "301 seconds")
		return id
	}
	// leave deletes the branch on GitHub, without Refline.
	leave := func(id uuid.UUID) {
		head := name(id)
		commits.set(func() { commits.gone[head] = true })
		f.pulls.mu.Lock()
		delete(f.pulls.refs, "acme/api/"+head)
		f.pulls.mu.Unlock()
		f.exec("UPDATE branches SET updated_at=now()-interval '2 minutes' WHERE id=$1", id)
	}
	deleted := func(id uuid.UUID) bool {
		return f.count("SELECT count(*) FROM branches WHERE id=$1 AND deleted_at IS NOT NULL", id) == 1
	}

	t.Run("a merge without a pull request finishes the branch once", func(t *testing.T) {
		id := working(t)
		land(id)
		if !look(t) || mergedAt(t, id) == nil {
			t.Fatal("the merge was not found")
		}
		f.status(t, id, "merged")
		if f.count("SELECT count(*) FROM activity_logs WHERE resource_id=$1 AND action='branch.merged' AND actor_id IS NULL", id) != 1 {
			t.Fatal("the merge is not in the activity")
		}
		f.exec("UPDATE tasks SET status='in_progress' WHERE id=$1", f.taskOf(id))
		due(id, "301 seconds")
		if look(t) || f.events(id, "branch.merged") != 1 {
			t.Fatal("the merge was applied twice")
		}
		f.status(t, id, "in_progress")
	})

	t.Run("new commits after such a merge open the branch again", func(t *testing.T) {
		id := working(t)
		land(id)
		look(t)
		push(id)
		due(id, "301 seconds")
		if !look(t) || mergedAt(t, id) != nil || !shown(t, id) {
			t.Fatal("the branch still counts as merged")
		}
		f.status(t, id, "in_progress")
		if f.count("SELECT count(*) FROM activity_logs WHERE resource_id=$1 AND action='task.reopened' AND actor_id IS NULL", f.taskOf(id)) != 1 {
			t.Fatal("the move back must be recorded once")
		}
	})

	t.Run("a pull request that is merged during the check is not undone", func(t *testing.T) {
		id := working(t)
		land(id)
		look(t)
		push(id)
		due(id, "301 seconds")
		commits.set(func() {
			commits.hook = func() {
				f.merged(t, id)
				f.moves(t)
			}
		})
		if look(t) {
			t.Fatal("the commits of the merged pull request count as new")
		}
		f.status(t, id, "merged")
		if f.count("SELECT count(*) FROM activity_logs WHERE resource_id=$1 AND action='task.reopened'", f.taskOf(id)) != 0 {
			t.Fatal("the task was moved back")
		}
	})

	t.Run("a first commit that is merged during the check still starts the task", func(t *testing.T) {
		id := fresh(t)
		other := f.branch(t)
		// The other branch is not due, so that the merge is stored during the read of this one.
		f.exec("UPDATE branches SET task_id=$2, commits_checked_at=now() WHERE id=$1", other, f.taskOf(id))
		push(id)
		commits.set(func() {
			commits.hook = func() {
				f.merged(t, id)
				f.moves(t)
			}
		})
		if !refresh(t, f.member, 200) || !shown(t, id) {
			t.Fatal("the first commit was not stored")
		}
		f.status(t, id, "in_progress")
	})

	t.Run("a task waits for its other branches", func(t *testing.T) {
		id := working(t)
		other := f.branch(t)
		f.exec("UPDATE branches SET task_id=$2 WHERE id=$1", other, f.taskOf(id))
		land(id)
		if !look(t) || mergedAt(t, id) == nil {
			t.Fatal("the merge was not found")
		}
		f.status(t, id, "in_progress")
	})

	t.Run("discarded work is not merged", func(t *testing.T) {
		first := working(t)
		commits.set(func() { delete(commits.heads, name(first)) })
		if look(t) || mergedAt(t, first) != nil {
			t.Fatal("a reset to the first commit counts as merged")
		}
		later := working(t)
		commits.move(name(later), true)
		if look(t) || mergedAt(t, later) != nil {
			t.Fatal("a reset to a newer commit of the base counts as merged")
		}
		f.status(t, later, "in_progress")
	})

	t.Run("a branch without seen commits that follows its base is not merged", func(t *testing.T) {
		id := fresh(t)
		commits.move(name(id), true)
		if look(t) || mergedAt(t, id) != nil || shown(t, id) {
			t.Fatal("a branch without work counts as merged")
		}
		f.status(t, id, "todo")
	})

	t.Run("the newest seen commit decides", func(t *testing.T) {
		id := working(t)
		land(id)
		push(id)
		look(t)
		commits.move(name(id), true)
		due(id, "301 seconds")
		if look(t) || mergedAt(t, id) != nil {
			t.Fatal("only the older commits are in the base")
		}
	})

	t.Run("work that moved to another branch does not merge the old one", func(t *testing.T) {
		id := working(t)
		work := commits.heads[name(id)]
		commits.move(name(id), true)
		if look(t) {
			t.Fatal("a reset changed the branch")
		}
		commits.set(func() { commits.inBase[work] = true })
		due(id, "301 seconds")
		if look(t) || mergedAt(t, id) != nil {
			t.Fatal("the merge of the other branch counts for this one")
		}
		f.status(t, id, "in_progress")
	})

	t.Run("a deletion waits until the merge is stored", func(t *testing.T) {
		id := working(t)
		land(id)
		leave(id)
		tx, err := f.pool.Begin(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		locked, released := make(chan struct{}), make(chan struct{})
		var once sync.Once
		lock := func() { once.Do(func() { close(locked) }) }
		// Only this goroutine ends the transaction. The lock ends while an overtaking deletion would wait for it.
		go func() {
			defer close(released)
			<-locked
			time.Sleep(time.Second)
			tx.Rollback(f.ctx)
		}()
		defer func() { lock(); <-released }()
		commits.set(func() {
			commits.hook = func() {
				if _, err := tx.Exec(f.ctx, "SELECT 1 FROM branches WHERE id=$1 FOR UPDATE", id); err != nil {
					t.Error(err)
				}
				lock()
			}
		})
		if look(t) || deleted(id) {
			t.Fatal("the deletion overtook the merge")
		}
		lock()
		<-released
		due(id, "301 seconds")
		if !look(t) || !deleted(id) || f.count("SELECT count(*) FROM branches WHERE id=$1 AND merged_at IS NOT NULL", id) != 1 {
			t.Fatal("the next check did not record both")
		}
	})

	t.Run("a request without time to read claims nothing", func(t *testing.T) {
		id := fresh(t)
		short, cancel := context.WithTimeout(f.ctx, 1800*time.Millisecond)
		defer cancel()
		if _, err := f.settle.Refresh(repository.WithLookupMemo(short), f.member.id, f.space); err != nil {
			t.Fatal(err)
		}
		if reads(id) != 0 || f.count("SELECT count(*) FROM branches WHERE id=$1 AND commits_checked_at IS NULL", id) != 1 {
			t.Fatal("the branch was claimed without time to read it")
		}
	})

	t.Run("a refused pull request read is logged by its code", func(t *testing.T) {
		id := working(t)
		land(id)
		f.pulls.lock.Lock()
		f.pulls.denied = apperr.ProviderDenied
		f.pulls.lock.Unlock()
		var log bytes.Buffer
		service := settle.NewService(f.pool, f.repositories, ci, slog.New(slog.NewTextHandler(&log, nil))).WithCommits(commits, f.service)
		if changed, err := service.Refresh(repository.WithLookupMemo(f.ctx), f.member.id, f.space); err != nil || changed {
			t.Fatalf("refresh = %t, %v", changed, err)
		}
		if !strings.Contains(log.String(), "branch not compared") || !strings.Contains(log.String(), "github_permission_required") {
			t.Fatalf("log = %q", log.String())
		}
	})

	t.Run("deleting new commits after a merge names them as unmerged", func(t *testing.T) {
		id := working(t)
		land(id)
		look(t)
		if _, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), headSHA, name(id)); err != nil {
			t.Fatal(err)
		}
		if f.events(id, "branch.deleted_unmerged") != 1 || f.events(id, "branch.deleted") != 0 {
			t.Fatal("the activity hides the lost commits")
		}
	})

	// watch runs one check with a hook around the answers about branches.
	watch := func(t *testing.T, ctx context.Context, branches watchedBranches) bool {
		t.Helper()
		branches.Branches = f.service
		service := settle.NewService(f.pool, f.repositories, ci, logger).WithCommits(commits, branches)
		changed, err := service.Refresh(repository.WithLookupMemo(ctx), f.member.id, f.space)
		if err != nil {
			t.Fatal(err)
		}
		return changed
	}

	t.Run("a push during the check stops the merge", func(t *testing.T) {
		id := working(t)
		land(id)
		if watch(t, f.ctx, watchedBranches{found: func(context.Context) { push(id) }}) || mergedAt(t, id) != nil {
			t.Fatal("a branch with new commits counts as merged")
		}
		f.status(t, id, "in_progress")
	})

	t.Run("branches that vanished together are recorded side by side", func(t *testing.T) {
		first := working(t)
		second := f.branch(t)
		leave(first)
		leave(second)
		var group sync.WaitGroup
		group.Add(2)
		both := make(chan struct{})
		go func() { group.Wait(); close(both) }()
		changed := watch(t, f.ctx, watchedBranches{gone: func(context.Context) {
			group.Done()
			select {
			case <-both:
			case <-time.After(time.Second):
				t.Error("one deletion waited for the other")
			}
		}})
		if !changed || !deleted(first) || !deleted(second) {
			t.Fatal("a deletion was not recorded")
		}
	})

	t.Run("the reads leave time to store the results", func(t *testing.T) {
		id := working(t)
		land(id)
		short, cancel := context.WithTimeout(f.ctx, 4*time.Second)
		defer cancel()
		end, _ := short.Deadline()
		var reading time.Time
		if !watch(t, short, watchedBranches{found: func(ctx context.Context) { reading, _ = ctx.Deadline() }}) {
			t.Fatal("the merge was not recorded")
		}
		if reading.IsZero() || end.Sub(reading) < time.Second {
			t.Fatalf("the reads end %s before the request", end.Sub(reading))
		}
	})

	t.Run("a deletion that is confirmed later has the right name", func(t *testing.T) {
		for _, test := range []struct {
			ahead       int
			event, not string
		}{{0, "branch.deleted", "branch.deleted_unmerged"}, {1, "branch.deleted_unmerged", "branch.deleted"}} {
			id := working(t)
			land(id)
			look(t)
			confirm := ""
			if test.ahead > 0 {
				confirm = name(id)
			}
			f.pulls.lock.Lock()
			f.pulls.ahead, f.pulls.loseResponse = test.ahead, true
			f.pulls.lock.Unlock()
			key := uuid.New()
			if lost, _, err := f.service.Delete(f.ctx, f.member.id, id, key, headSHA, confirm); err != nil || lost.Action.Status != "unknown" {
				t.Fatalf("lost = %+v, %v", lost, err)
			}
			if again, _, err := f.service.Delete(f.ctx, f.member.id, id, key, headSHA, confirm); err != nil || again.Action.Status != "succeeded" {
				t.Fatalf("replay = %+v, %v", again, err)
			}
			if f.events(id, test.event) != 1 || f.events(id, test.not) != 0 {
				t.Fatalf("%d commits ahead: the activity is not %s", test.ahead, test.event)
			}
		}
	})

	t.Run("a merge that fails to be stored holds back the deletion", func(t *testing.T) {
		id := working(t)
		land(id)
		leave(id)
		f.exec("CREATE FUNCTION refuse_merge() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$")
		f.exec("CREATE TRIGGER refuse_merge BEFORE INSERT ON activity_logs FOR EACH ROW WHEN (NEW.action = 'branch.merged') EXECUTE FUNCTION refuse_merge()")
		changed, err := f.settle.Refresh(repository.WithLookupMemo(f.ctx), f.member.id, f.space)
		f.exec("DROP TRIGGER refuse_merge ON activity_logs")
		f.exec("DROP FUNCTION refuse_merge()")
		if err == nil || changed || deleted(id) {
			t.Fatalf("refresh = %t, %v, deleted %t", changed, err, deleted(id))
		}
		due(id, "301 seconds")
		if !look(t) || !deleted(id) || f.count("SELECT count(*) FROM branches WHERE id=$1 AND merged_at IS NOT NULL", id) != 1 {
			t.Fatal("the next check did not record both")
		}
	})

	t.Run("work of a vanished branch that is merged elsewhere does not merge it", func(t *testing.T) {
		id := working(t)
		work := commits.heads[name(id)]
		leave(id)
		f.exec("UPDATE branches SET updated_at=now() WHERE id=$1", id)
		if look(t) || deleted(id) {
			t.Fatal("a branch that just changed was recorded as deleted")
		}
		commits.set(func() { commits.inBase[work] = true })
		leave(id)
		due(id, "301 seconds")
		if !look(t) || !deleted(id) || f.count("SELECT count(*) FROM branches WHERE id=$1 AND merged_at IS NOT NULL", id) != 0 {
			t.Fatal("the merge of the other branch counts for this one")
		}
		f.status(t, id, "in_progress")
	})

	t.Run("recording a vanished branch with new commits names them as unmerged", func(t *testing.T) {
		id := working(t)
		land(id)
		look(t)
		leave(id)
		if _, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), headSHA, ""); err != nil {
			t.Fatal(err)
		}
		if f.events(id, "branch.deleted_unmerged") != 1 || f.events(id, "branch.deleted") != 0 {
			t.Fatal("the activity hides the lost commits")
		}
	})

	t.Run("a failed comparison does not hold back a confirmed deletion", func(t *testing.T) {
		id := working(t)
		land(id)
		look(t)
		f.pulls.lock.Lock()
		f.pulls.loseResponse = true
		f.pulls.lock.Unlock()
		key := uuid.New()
		if lost, _, err := f.service.Delete(f.ctx, f.member.id, id, key, headSHA, name(id)); err != nil || lost.Action.Status != "unknown" {
			t.Fatalf("lost = %+v, %v", lost, err)
		}
		f.pulls.lock.Lock()
		f.pulls.compare = func(string) (repository.Changes, error) { return repository.Changes{}, apperr.ProviderUnavailable }
		f.pulls.lock.Unlock()
		again, _, err := f.service.Delete(f.ctx, f.member.id, id, key, headSHA, name(id))
		f.pulls.lock.Lock()
		f.pulls.compare = nil
		f.pulls.lock.Unlock()
		if err != nil || again.Action.Status != "succeeded" || f.events(id, "branch.deleted_unmerged") != 1 {
			t.Fatalf("replay = %+v, %v", again, err)
		}
	})

	t.Run("a merge followed by a deletion keeps the merge", func(t *testing.T) {
		id := working(t)
		land(id)
		leave(id)
		if !look(t) || !deleted(id) || f.count("SELECT count(*) FROM branches WHERE id=$1 AND merged_at IS NOT NULL", id) != 1 {
			t.Fatal("the merge or the deletion was not recorded")
		}
		f.status(t, id, "merged")
	})

	t.Run("deleting such a branch in Refline names it as merged", func(t *testing.T) {
		id := working(t)
		land(id)
		look(t)
		f.pulls.lock.Lock()
		f.pulls.ahead = 0
		f.pulls.lock.Unlock()
		if _, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), headSHA, ""); err != nil {
			t.Fatal(err)
		}
		if f.events(id, "branch.deleted") != 1 || f.events(id, "branch.deleted_unmerged") != 0 {
			t.Fatal("the activity calls the branch unmerged")
		}
	})

	t.Run("a missed pull request explains the merge", func(t *testing.T) {
		id := working(t)
		f.open(t, id)
		land(id)
		if look(t) || mergedAt(t, id) != nil {
			t.Fatal("a branch with an open pull request counts as merged")
		}
		f.pulls.change(f.pulls.next, func(pull *repository.PullRequest) {
			pull.Open, pull.Merged, pull.MergeSHA, pull.MergedAt = false, true, mergeSHA, time.Now()
		})
		due(id, "301 seconds")
		if !look(t) || mergedAt(t, id) != nil {
			t.Fatal("the merge must belong to the pull request")
		}
		f.status(t, id, "merged")
		if f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND state='merged'", id) != 1 || f.events(id, "branch.merged") != 1 {
			t.Fatal("the pull request was not recorded once")
		}
	})

	t.Run("a branch deleted on GitHub is recorded as deleted", func(t *testing.T) {
		id := working(t)
		leave(id)
		if !look(t) || !deleted(id) {
			t.Fatal("the deletion was not found")
		}
		if f.count("SELECT count(*) FROM branches WHERE id=$1 AND deleted_sha IS NULL", id) != 1 {
			t.Fatal("the last commit is not certain")
		}
		if f.count("SELECT count(*) FROM activity_logs WHERE resource_id=$1 AND action='branch.deleted_on_github' AND actor_id IS NULL", id) != 1 {
			t.Fatal("the deletion is not in the activity")
		}
		f.status(t, id, "in_progress")
	})

	t.Run("a deleted branch keeps a merge that Refline missed", func(t *testing.T) {
		id := working(t)
		f.open(t, id)
		f.pulls.change(f.pulls.next, func(pull *repository.PullRequest) {
			pull.Open, pull.Merged, pull.MergeSHA, pull.MergedAt = false, true, mergeSHA, time.Now()
		})
		leave(id)
		if !look(t) || !deleted(id) || f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND state='merged'", id) != 1 {
			t.Fatal("the merge or the deletion was not recorded")
		}
		f.status(t, id, "merged")
	})

	t.Run("an answer that proves no deletion changes nothing", func(t *testing.T) {
		present := working(t)
		commits.set(func() { commits.baseGone = true })
		f.exec("UPDATE branches SET updated_at=now()-interval '2 minutes' WHERE id=$1", present)
		if look(t) || deleted(present) {
			t.Fatal("a missing base branch counts as a deletion")
		}
		commits.set(func() { commits.baseGone = false })
		recent := working(t)
		leave(recent)
		f.exec("UPDATE branches SET updated_at=now() WHERE id=$1", recent)
		if look(t) || deleted(recent) {
			t.Fatal("GitHub can still be slow to show a new branch")
		}
		hidden := working(t)
		leave(hidden)
		commits.set(func() {
			commits.hook = func() { f.github.set(func() { f.github.repos[101].access[2] = repository.None }) }
		})
		look(t)
		f.github.set(func() { f.github.repos[101].access[2] = repository.Push })
		if deleted(hidden) {
			t.Fatal("lost access counts as a deletion")
		}
	})

	t.Run("a running operation decides about the branch itself", func(t *testing.T) {
		id := working(t)
		leave(id)
		f.exec("INSERT INTO branch_actions(id,workspace_id,branch_id,kind,expected_sha,idempotency_key,request_fingerprint,requested_by) VALUES($1,$2,$3,'delete',$4,$5,sha256('x'),$6)", newID(t), f.space, id, headSHA, uuid.New(), f.member.id)
		if look(t) || deleted(id) {
			t.Fatal("the running deletion was overtaken")
		}
	})

	t.Run("migration can be rolled back and applied again", func(t *testing.T) {
		id := fresh(t)
		db, err := sql.Open("pgx", strings.TrimSpace(f.pool.Config().ConnString()))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := migrator.DownTo(f.ctx, 20); err != nil {
			t.Fatal(err)
		}
		if _, err := migrator.Up(f.ctx); err != nil {
			t.Fatal(err)
		}
		f.pool.Reset()
		if f.count("SELECT count(*) FROM branches WHERE id=$1 AND NOT has_commits AND commits_checked_at IS NULL", id) != 1 {
			t.Fatal("an existing branch must start without a result")
		}
	})
}
