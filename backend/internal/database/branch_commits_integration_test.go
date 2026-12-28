//go:build integration

package database

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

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

// fixtureCommits answers whether a branch has commits that its base does not have.
type fixtureCommits struct {
	lock   sync.Mutex
	pushed map[string]bool
	reads  map[string]int
	err    error
	hook   func()
}

func (c *fixtureCommits) HasCommits(_ context.Context, _, _, _, base, head string) (bool, error) {
	c.lock.Lock()
	hook := c.hook
	c.hook = nil
	c.reads[head]++
	pushed, err := c.pushed[head] && base == "main", c.err
	c.lock.Unlock()
	if hook != nil {
		hook()
	}
	return pushed, err
}

func (c *fixtureCommits) set(change func()) {
	c.lock.Lock()
	defer c.lock.Unlock()
	change()
}

func TestBranchCommitsDisposable(t *testing.T) {
	ci := &fixtureCI{states: map[string]string{}}
	f := mergedFixture{mergeFixture: newMergeFixture(t, "REFLINE_GITHUB_BRANCH_COMMITS_TEST_DATABASE_URL"), ci: ci}
	commits := &fixtureCommits{pushed: map[string]bool{}, reads: map[string]int{}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	f.settle = settle.NewService(f.pool, f.repositories, ci, logger).WithCommits(commits)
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
	push := func(id uuid.UUID) { head := name(id); commits.set(func() { commits.pushed[head] = true }) }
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
		f.exec("UPDATE branches SET has_commits=true")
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
		due(id, "1 hour")
		if refresh(t, f.member, 200) || reads(id) != 2 {
			t.Fatal("a branch with commits was read again")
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
