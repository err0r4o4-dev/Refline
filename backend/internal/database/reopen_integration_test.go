//go:build integration

package database

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/branch"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/repository"
	"refline/backend/internal/settle"
	"refline/backend/internal/task"
	"refline/backend/internal/webhook"
	"refline/backend/migrations"
)

func TestReopenDisposable(t *testing.T) {
	f := mergedFixture{mergeFixture: newMergeFixture(t, "REFLINE_GITHUB_REOPEN_TEST_DATABASE_URL"), ci: &fixtureCI{states: map[string]string{}}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	f.settle = settle.NewService(f.pool, f.repositories, f.ci, logger).WithAppTokens(f.ci)
	f.service.WithSettler(f.settle)
	router := f.router.(chi.Router)
	require := auth.NewHandler(f.auth, false, logger).Require
	task.NewService(f.pool, f.repositories, logger).Register(router, require)
	webhook.NewHandler(f.pool, f.secret, logger).WithSettler(f.settle).Register(router)

	// mark records new commits after the newest merge of the branch.
	mark := func(t *testing.T, id uuid.UUID) int64 {
		t.Helper()
		rows, err := sqlc.New(f.pool).MarkNewWork(f.ctx, sqlc.MarkNewWorkParams{WorkspaceID: f.space, BranchID: id,
			Number: int64(f.count("SELECT max(number) FROM pull_requests WHERE branch_id=$1 AND state='merged'", id))})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	moved := func(t *testing.T, id uuid.UUID, action string, want int) {
		t.Helper()
		if got := f.count("SELECT count(*) FROM activity_logs WHERE resource_id=$1 AND action=$2 AND actor_id IS NULL", f.taskOf(id), action); got != want {
			t.Fatalf("%s is recorded %d times, want %d", action, got, want)
		}
	}
	// landed returns a branch whose task is in Merged, with the commit of the merge.
	landed := func(t *testing.T) (uuid.UUID, string) {
		t.Helper()
		id := f.branch(t)
		sha := f.merged(t, id)
		f.moves(t)
		f.status(t, id, "merged")
		return id, sha
	}
	finished := func(t *testing.T) uuid.UUID {
		t.Helper()
		id, sha := landed(t)
		f.report(t, sha, "passed")
		f.status(t, id, "done")
		return id
	}

	t.Run("moves a merged task back once", func(t *testing.T) {
		id, _ := landed(t)
		if mark(t, id) != 1 {
			t.Fatal("new commits were not recorded")
		}
		f.moves(t)
		f.status(t, id, "in_progress")
		if mark(t, id) != 0 {
			t.Fatal("more commits were recorded again")
		}
		f.moves(t)
		moved(t, id, "task.reopened", 1)
		moved(t, id, "task.started", 0)
	})

	t.Run("moves a finished task back", func(t *testing.T) {
		id := finished(t)
		mark(t, id)
		f.moves(t)
		f.status(t, id, "in_progress")
		moved(t, id, "task.reopened", 1)
	})

	t.Run("leaves To do and archived tasks alone", func(t *testing.T) {
		todo, archived := finished(t), finished(t)
		f.exec("UPDATE tasks SET status='todo' WHERE id=$1", f.taskOf(todo))
		f.exec("UPDATE tasks SET archived_at=now() WHERE id=$1", f.taskOf(archived))
		mark(t, todo)
		mark(t, archived)
		f.moves(t)
		f.status(t, todo, "todo")
		f.status(t, archived, "done")
		for _, id := range []uuid.UUID{todo, archived} {
			moved(t, id, "task.reopened", 0)
			if f.count("SELECT count(*) FROM branches WHERE id=$1 AND NOT reopen_pending", id) != 1 {
				t.Fatal("the move is still pending")
			}
		}
	})

	t.Run("CI of the first merge does not finish reopened work", func(t *testing.T) {
		id, sha := landed(t)
		mark(t, id)
		f.moves(t)
		f.report(t, sha, "passed")
		f.status(t, id, "in_progress")
	})

	t.Run("the next merge finishes the task", func(t *testing.T) {
		id := finished(t)
		mark(t, id)
		f.moves(t)
		sha := f.merged(t, id)
		f.moves(t)
		f.status(t, id, "merged")
		f.report(t, sha, "passed")
		f.status(t, id, "done")
		if mark(t, id) != 1 {
			t.Fatal("each merge must be able to reopen the task")
		}
		f.moves(t)
		f.status(t, id, "in_progress")
		moved(t, id, "task.reopened", 2)
	})

	t.Run("a sibling merge does not finish reopened work", func(t *testing.T) {
		id, _ := landed(t)
		mark(t, id)
		f.moves(t)
		second := f.sibling(t, id)
		f.report(t, f.merged(t, second), "passed")
		f.moves(t)
		f.status(t, id, "in_progress")
	})

	t.Run("a deleted branch does not hold back the task", func(t *testing.T) {
		id, _ := landed(t)
		mark(t, id)
		f.moves(t)
		second := f.sibling(t, id)
		f.exec("UPDATE branches SET deleted_at=now() WHERE id=$1", id)
		f.merged(t, second)
		f.moves(t)
		f.status(t, id, "merged")
	})

	t.Run("a second merge before the move waits for its own CI", func(t *testing.T) {
		id := finished(t)
		mark(t, id)
		sha := f.merged(t, id)
		f.moves(t)
		f.status(t, id, "merged")
		f.report(t, sha, "passed")
		f.status(t, id, "done")
	})

	t.Run("a second merge without a known push waits for its own CI", func(t *testing.T) {
		id := finished(t)
		sha := f.merged(t, id)
		f.moves(t)
		f.status(t, id, "merged")
		moved(t, id, "task.reopened", 1)
		f.report(t, sha, "passed")
		f.status(t, id, "done")
	})

	t.Run("a second merge keeps a person's move after the reopening", func(t *testing.T) {
		id := finished(t)
		mark(t, id)
		f.moves(t)
		f.exec("UPDATE tasks SET status='done' WHERE id=$1", f.taskOf(id))
		f.merged(t, id)
		f.moves(t)
		f.status(t, id, "done")
	})

	t.Run("a late report of an earlier merge is no new work", func(t *testing.T) {
		id := finished(t)
		f.merged(t, id)
		f.exec("UPDATE pull_requests SET merged_at=now()-interval '1 day' WHERE branch_id=$1 AND merge_move_pending", id)
		f.moves(t)
		f.status(t, id, "done")
	})

	t.Run("the merge that happened last counts, not the highest number", func(t *testing.T) {
		id := finished(t)
		f.exec("UPDATE pull_requests SET merged_at=now()-interval '1 hour' WHERE branch_id=$1", id)
		mark(t, id)
		f.moves(t)
		sha := f.merged(t, id)
		// The pull request is older than the one that was merged first. It was closed and opened again.
		f.exec("UPDATE pull_requests SET number=(SELECT min(number)-1 FROM pull_requests) WHERE branch_id=$1 AND merge_move_pending", id)
		f.moves(t)
		f.status(t, id, "merged")
		if item, err := f.creation.Get(f.ctx, f.viewer.id, id); err != nil || item.HasNewCommits {
			t.Fatalf("has_new_commits = %v, %v", item.HasNewCommits, err)
		}
		f.report(t, sha, "passed")
		f.status(t, id, "done")
	})

	pending := func() error { return f.settle.Moves(f.ctx) }
	// during runs a move while another transaction holds the branch, as the report of a merge does.
	during := func(t *testing.T, id uuid.UUID, run func() error, write func(pgx.Tx) error) {
		t.Helper()
		result := make(chan error, 1)
		err := pgx.BeginFunc(f.ctx, f.pool, func(tx pgx.Tx) error {
			if _, err := sqlc.New(tx).LockBranch(f.ctx, sqlc.LockBranchParams{WorkspaceID: f.space, ID: id}); err != nil {
				return err
			}
			go func() { result <- run() }()
			for deadline := time.Now().Add(5 * time.Second); f.count("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'") == 0; {
				if time.Now().After(deadline) {
					return fmt.Errorf("the move does not wait for the branch")
				}
				time.Sleep(10 * time.Millisecond)
			}
			return write(tx)
		})
		if err := errors.Join(err, <-result); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("a merge that is stored during the move is not lost", func(t *testing.T) {
		id := finished(t)
		mark(t, id)
		during(t, id, pending, func(tx pgx.Tx) error {
			_, err := tx.Exec(f.ctx, `INSERT INTO pull_requests(id,workspace_id,branch_id,repository_id,number,state,head_sha,merge_sha,merged_at,provider_updated_at,merge_checks,merge_move_pending)
				SELECT uuidv7(),workspace_id,id,repository_id,(SELECT max(number)+1 FROM pull_requests),'merged',$2,$3,now(),now(),'waiting',true FROM branches WHERE id=$1`, id, refSHA, mergeSHA)
			return err
		})
		f.moves(t)
		f.status(t, id, "merged")
	})

	t.Run("a repeated report of a merge does not block the move", func(t *testing.T) {
		id := finished(t)
		mark(t, id)
		f.merged(t, id)
		during(t, id, pending, func(tx pgx.Tx) error {
			_, err := tx.Exec(f.ctx, "UPDATE pull_requests SET updated_at=now() WHERE branch_id=$1 AND merge_move_pending", id)
			return err
		})
		f.status(t, id, "merged")
	})

	t.Run("a repeated report of a merge does not block its CI result", func(t *testing.T) {
		id, sha := landed(t)
		mark(t, id)
		f.ci.set(sha, "passed")
		during(t, id, func() error { return f.settle.Commit(f.ctx, 11, 101, sha) }, func(tx pgx.Tx) error {
			_, err := tx.Exec(f.ctx, "UPDATE pull_requests SET updated_at=now() WHERE branch_id=$1", id)
			return err
		})
		f.status(t, id, "in_progress")
	})

	t.Run("a change of the repository does not wait for a running move", func(t *testing.T) {
		id := finished(t)
		move, err := f.pool.Begin(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer move.Rollback(f.ctx)
		// The activity of a move keeps the repository from being deleted until the transaction ends.
		if _, err := move.Exec(f.ctx, "SELECT 1 FROM repositories WHERE id=(SELECT repository_id FROM branches WHERE id=$1) FOR KEY SHARE", id); err != nil {
			t.Fatal(err)
		}
		change, err := f.pool.Begin(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer change.Rollback(f.ctx)
		if _, err := change.Exec(f.ctx, "SET LOCAL lock_timeout='500ms'"); err != nil {
			t.Fatal(err)
		}
		rows, err := sqlc.New(change).SetInstallationRepositoriesState(f.ctx, sqlc.SetInstallationRepositoriesStateParams{GithubInstallationID: 11, GithubRepoIds: []int64{101}, FromState: "active", ToState: "unavailable"})
		if err != nil || len(rows) != 1 {
			t.Fatalf("changed %d repositories, %v", len(rows), err)
		}
		// A task or branch that is being created still waits for the change.
		if _, err := move.Exec(f.ctx, "SELECT 1 FROM repositories WHERE id=$1 FOR SHARE NOWAIT", rows[0].ID); err == nil {
			t.Fatal("the change does not hold the repository")
		}
	})

	t.Run("a deletion before the move changes nothing", func(t *testing.T) {
		id := finished(t)
		mark(t, id)
		f.exec("UPDATE branches SET deleted_at=now() WHERE id=$1", id)
		f.moves(t)
		f.status(t, id, "done")
	})

	mergedAt := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	// at sets the time of the newest merge.
	at := func(id uuid.UUID, when time.Time) {
		f.exec("UPDATE pull_requests SET merged_at=$2 WHERE id=(SELECT id FROM pull_requests WHERE branch_id=$1 AND state='merged' ORDER BY number DESC LIMIT 1)", id, when)
	}
	next := 0
	// event is a push of a new commit to the branch one minute after mergedAt.
	event := func(id uuid.UUID) map[string]any {
		var name string
		if err := f.pool.QueryRow(f.ctx, "SELECT branch_name FROM branches WHERE id=$1", id).Scan(&name); err != nil {
			t.Fatal(err)
		}
		next++
		return map[string]any{"ref": "refs/heads/" + name, "before": headSHA, "after": fmt.Sprintf("%040x", next), "created": false, "deleted": false, "forced": false,
			"commits": []any{map[string]any{"distinct": true}}, "installation": map[string]any{"id": 11},
			"repository": map[string]any{"id": 101, "pushed_at": mergedAt.Add(time.Minute).Unix()}}
	}
	send := func(t *testing.T, delivery string, event map[string]any) {
		t.Helper()
		body, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		f.t = t
		f.deliver("push", delivery, string(body), f.secret, 202)
	}
	pushedAt := func(event map[string]any, when time.Time) map[string]any {
		event["repository"].(map[string]any)["pushed_at"] = when.Unix()
		return event
	}
	untouched := func(t *testing.T, id uuid.UUID) {
		t.Helper()
		if f.count("SELECT count(*) FROM branches WHERE id=$1 AND NOT reopen_pending", id) != 1 || f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND new_work_at IS NOT NULL", id) != 0 {
			t.Fatal("the push was recorded")
		}
		moved(t, id, "task.reopened", 0)
	}

	t.Run("a push after the merge moves the task back", func(t *testing.T) {
		waiting, _ := landed(t)
		for _, id := range []uuid.UUID{waiting, finished(t)} {
			at(id, mergedAt)
			send(t, uuid.NewString(), event(id))
			f.status(t, id, "in_progress")
		}
	})

	t.Run("a repeated delivery changes nothing", func(t *testing.T) {
		id := finished(t)
		at(id, mergedAt)
		delivery, body := uuid.NewString(), event(id)
		send(t, delivery, body)
		send(t, delivery, body)
		moved(t, id, "task.reopened", 1)
	})

	t.Run("respects a person's move", func(t *testing.T) {
		id := finished(t)
		at(id, mergedAt)
		send(t, uuid.NewString(), event(id))
		f.exec("UPDATE tasks SET status='done' WHERE id=$1", f.taskOf(id))
		send(t, uuid.NewString(), event(id))
		f.status(t, id, "done")
	})

	t.Run("a push from before the merge is ignored", func(t *testing.T) {
		id := finished(t)
		at(id, mergedAt)
		for _, when := range []time.Time{mergedAt.Add(-time.Minute), mergedAt} {
			send(t, uuid.NewString(), pushedAt(event(id), when))
			f.status(t, id, "done")
			untouched(t, id)
		}
	})

	t.Run("a late push is ignored after the next merge", func(t *testing.T) {
		id := finished(t)
		at(id, mergedAt)
		send(t, uuid.NewString(), event(id))
		sha := f.merged(t, id)
		at(id, mergedAt.Add(10*time.Minute))
		f.moves(t)
		f.report(t, sha, "passed")
		f.status(t, id, "done")
		send(t, uuid.NewString(), event(id))
		f.status(t, id, "done")
		moved(t, id, "task.reopened", 1)
	})

	t.Run("the merged commit itself is ignored", func(t *testing.T) {
		id := finished(t)
		at(id, mergedAt)
		body := event(id)
		body["after"] = headSHA
		send(t, uuid.NewString(), body)
		f.status(t, id, "done")
		untouched(t, id)
	})

	t.Run("a branch that GitHub deleted and someone pushed again counts", func(t *testing.T) {
		id := finished(t)
		at(id, mergedAt)
		body := event(id)
		body["created"], body["before"] = true, strings.Repeat("0", 40)
		send(t, uuid.NewString(), body)
		f.status(t, id, "in_progress")
	})

	t.Run("an open second pull request does not stop the move", func(t *testing.T) {
		id := finished(t)
		at(id, mergedAt)
		f.exec(`INSERT INTO pull_requests(id,workspace_id,branch_id,repository_id,number,state,head_sha,provider_updated_at)
			SELECT uuidv7(),workspace_id,id,repository_id,(SELECT max(number)+1 FROM pull_requests),'open',$2,now() FROM branches WHERE id=$1`, id, refSHA)
		send(t, uuid.NewString(), event(id))
		f.status(t, id, "in_progress")
	})

	t.Run("ignores what does not belong to the branch", func(t *testing.T) {
		id := finished(t)
		at(id, mergedAt)
		for name, edit := range map[string]func(map[string]any){
			"other installation": func(e map[string]any) { e["installation"] = map[string]any{"id": 12} },
			"other repository":   func(e map[string]any) { e["repository"].(map[string]any)["id"] = 202 },
			"other branch":       func(e map[string]any) { e["ref"] = "refs/heads/feature/unknown" },
		} {
			body := event(id)
			edit(body)
			send(t, uuid.NewString(), body)
			if f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND new_work_at IS NOT NULL", id) != 0 {
				t.Fatalf("%s was recorded", name)
			}
		}
		for _, change := range [][2]string{
			{"UPDATE repositories SET state='unavailable' WHERE id=(SELECT repository_id FROM branches WHERE id=$1)", "UPDATE repositories SET state='active' WHERE id=(SELECT repository_id FROM branches WHERE id=$1)"},
			{"UPDATE branches SET deleted_at=now() WHERE id=$1", "UPDATE branches SET deleted_at=NULL WHERE id=$1"},
			{"UPDATE tasks SET archived_at=now() WHERE id=(SELECT task_id FROM branches WHERE id=$1)", "UPDATE tasks SET archived_at=NULL WHERE id=(SELECT task_id FROM branches WHERE id=$1)"},
		} {
			f.exec(change[0], id)
			send(t, uuid.NewString(), event(id))
			f.exec(change[1], id)
			untouched(t, id)
		}
		f.status(t, id, "done")
	})

	t.Run("a merge without a pull request", func(t *testing.T) {
		id := f.branch(t)
		f.exec("UPDATE branches SET merged_at=$2, has_commits=true, work_sha=$3 WHERE id=$1", id, mergedAt, headSHA)
		f.exec("UPDATE tasks SET status='merged' WHERE id=$1", f.taskOf(id))
		send(t, uuid.NewString(), pushedAt(event(id), mergedAt))
		f.status(t, id, "merged")
		body := event(id)
		send(t, uuid.NewString(), body)
		f.status(t, id, "in_progress")
		if f.count("SELECT count(*) FROM branches WHERE id=$1 AND merged_at IS NULL AND work_sha=$2", id, body["after"]) != 1 {
			t.Fatal("the branch still counts as merged")
		}
	})

	t.Run("an unmerged branch is left to the comparison", func(t *testing.T) {
		id := f.branch(t)
		send(t, uuid.NewString(), event(id))
		f.status(t, id, "todo")
		if f.count("SELECT count(*) FROM branches WHERE id=$1 AND NOT has_commits AND work_sha IS NULL AND NOT reopen_pending", id) != 1 {
			t.Fatal("the branch changed")
		}
	})

	t.Run("an interrupted move is finished later", func(t *testing.T) {
		id := finished(t)
		at(id, mergedAt)
		var name string
		if err := f.pool.QueryRow(f.ctx, "SELECT branch_name FROM branches WHERE id=$1", id).Scan(&name); err != nil {
			t.Fatal(err)
		}
		if err := pgx.BeginFunc(f.ctx, f.pool, func(tx pgx.Tx) error {
			return branch.ApplyPush(f.ctx, sqlc.New(tx), 11, 101, branch.Push{Branch: name, Head: refSHA, At: mergedAt.Add(time.Minute)})
		}); err != nil {
			t.Fatal(err)
		}
		f.status(t, id, "done")
		f.moves(t)
		f.status(t, id, "in_progress")
	})

	t.Run("a branch shows its new commits until the next merge", func(t *testing.T) {
		id := finished(t)
		at(id, mergedAt)
		want := func(value bool) {
			t.Helper()
			item, err := f.creation.Get(f.ctx, f.viewer.id, id)
			if err != nil || item.HasNewCommits != value {
				t.Fatalf("has_new_commits = %v, %v, want %v", item.HasNewCommits, err, value)
			}
		}
		want(false)
		send(t, uuid.NewString(), event(id))
		want(true)
		f.exec("UPDATE branches SET deleted_at=now() WHERE id=$1", id)
		want(false)
		f.exec("UPDATE branches SET deleted_at=NULL WHERE id=$1", id)
		f.exec(`INSERT INTO pull_requests(id,workspace_id,branch_id,repository_id,number,state,head_sha,provider_updated_at)
			SELECT uuidv7(),workspace_id,id,repository_id,(SELECT max(number)+1 FROM pull_requests),'open',$2,now() FROM branches WHERE id=$1`, id, refSHA)
		want(false)
		f.exec("UPDATE pull_requests SET state='closed' WHERE branch_id=$1 AND state='open'", id)
		want(true)
		f.merged(t, id)
		want(false)
	})

	// An open page finds pushes whose event was lost.
	commits := &fixtureCommits{heads: map[string]string{}, inBase: map[string]bool{}, gone: map[string]bool{}, reads: map[string]int{}}
	page := settle.NewService(f.pool, f.repositories, f.ci, logger).WithCommits(commits, f.service)
	page.Register(router, require)
	look := func(t *testing.T) bool {
		t.Helper()
		changed, err := page.Refresh(f.ctx, f.member.id, f.space)
		if err != nil {
			t.Fatal(err)
		}
		return changed
	}
	remote := func(id uuid.UUID) string {
		var name string
		if err := f.pool.QueryRow(f.ctx, "SELECT branch_name FROM branches WHERE id=$1", id).Scan(&name); err != nil {
			t.Fatal(err)
		}
		return "acme/api/" + name
	}
	onGitHub := func(id uuid.UUID, head string) {
		f.pulls.mu.Lock()
		defer f.pulls.mu.Unlock()
		if head == "" {
			delete(f.pulls.refs, remote(id))
			return
		}
		f.pulls.refs[remote(id)] = head
	}
	// lost returns a finished task whose branch got a commit an hour after its merge, without an event. Only it is due.
	lost := func(t *testing.T) uuid.UUID {
		t.Helper()
		id := finished(t)
		at(id, time.Now().Add(-time.Hour))
		onGitHub(id, refSHA)
		f.exec("UPDATE branches SET commits_checked_at=now()")
		f.exec("UPDATE branches SET commits_checked_at=NULL WHERE id=$1", id)
		return id
	}
	claimed := func(id uuid.UUID) bool {
		return f.count("SELECT count(*) FROM branches WHERE id=$1 AND commits_checked_at > now()-interval '1 minute'", id) == 1
	}

	t.Run("an open page finds a lost push", func(t *testing.T) {
		id := lost(t)
		f.member.t = t
		body := f.member.call("POST", "workspaces/"+f.space.String()+"/merge-checks", "", 200)
		if !decode[struct{ Changed bool }](t, body).Changed {
			t.Fatal("the page does not read the task again")
		}
		f.status(t, id, "in_progress")
		moved(t, id, "task.reopened", 1)
	})

	t.Run("a branch at its merged commit is unchanged", func(t *testing.T) {
		id := lost(t)
		onGitHub(id, headSHA)
		if look(t) || !claimed(id) {
			t.Fatal("the branch must be read without a change")
		}
		f.status(t, id, "done")
		untouched(t, id)
	})

	t.Run("a check without news keeps a person's move to Merged", func(t *testing.T) {
		id := lost(t)
		onGitHub(id, headSHA)
		f.exec("UPDATE tasks SET status='merged' WHERE id=$1", f.taskOf(id))
		if look(t) || !claimed(id) {
			t.Fatal("the branch must be read without a change")
		}
		f.status(t, id, "merged")
	})

	t.Run("old commits of a squash do not count", func(t *testing.T) {
		id := lost(t)
		f.pulls.compare = func(base string) (repository.Changes, error) {
			if base == "main" {
				return repository.Changes{Commits: []repository.Commit{{SHA: headSHA}}, TotalCommits: 1}, nil
			}
			return repository.Changes{}, nil
		}
		if look(t) || !claimed(id) {
			t.Fatal("the branch must be read without a change")
		}
		f.status(t, id, "done")
		untouched(t, id)
	})

	// pull adds a pull request of the branch on GitHub, of which no event arrives.
	pull := func(id uuid.UUID, merged bool) int64 {
		number := int64(f.count("SELECT max(number)+1 FROM pull_requests"))
		now := time.Now().UTC()
		f.pulls.lock.Lock()
		defer f.pulls.lock.Unlock()
		for f.pulls.pulls[number] != nil {
			number++
		}
		item := &repository.PullRequest{Number: number, HeadBranch: strings.TrimPrefix(remote(id), "acme/api/"), BaseBranch: "main", HeadRepositoryID: 101, HeadSHA: refSHA, CreatedAt: now, UpdatedAt: now}
		if merged {
			item.Merged, item.MergeSHA, item.MergedAt = true, fmt.Sprintf("%040x", number), now
		}
		f.pulls.pulls[number] = item
		return number
	}
	recorded := func(t *testing.T, id uuid.UUID, number int64) {
		t.Helper()
		if f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND number=$2 AND state='merged'", id, number) != 1 {
			t.Fatal("the merge was not recorded")
		}
		if f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND number=$2 AND new_work_at IS NOT NULL", id, number) != 0 {
			t.Fatal("the merge has new commits")
		}
	}

	t.Run("a missed second merge is recorded instead", func(t *testing.T) {
		id := lost(t)
		number := pull(id, true)
		look(t)
		recorded(t, id, number)
		f.status(t, id, "merged")
		f.report(t, fmt.Sprintf("%040x", number), "passed")
		f.status(t, id, "done")
	})

	t.Run("a missed second merge is found behind a closed pull request", func(t *testing.T) {
		id := lost(t)
		number := pull(id, true)
		pull(id, false)
		look(t)
		recorded(t, id, number)
		f.status(t, id, "merged")
	})

	t.Run("a branch that is gone or unreadable changes nothing", func(t *testing.T) {
		gone := lost(t)
		onGitHub(gone, "")
		if look(t) || !claimed(gone) {
			t.Fatal("a branch that is gone changed something")
		}
		unread := lost(t)
		f.pulls.latestErr = apperr.ProviderUnavailable
		if look(t) || !claimed(unread) {
			t.Fatal("a failed read changed something")
		}
		f.pulls.latestErr = nil
		for _, id := range []uuid.UUID{gone, unread} {
			if f.count("SELECT count(*) FROM branches WHERE id=$1 AND deleted_at IS NULL", id) != 1 {
				t.Fatal("the branch was recorded as deleted")
			}
			f.status(t, id, "done")
			untouched(t, id)
		}
	})

	// reopened returns a task that new commits moved back, whose branch is due for another look.
	reopened := func(t *testing.T) uuid.UUID {
		t.Helper()
		id := lost(t)
		look(t)
		f.status(t, id, "in_progress")
		// GitHub can be slow to show a branch, so a deletion counts only for one that did not change lately.
		f.exec("UPDATE branches SET commits_checked_at=now()-interval '16 minutes', updated_at=now()-interval '2 minutes' WHERE id=$1", id)
		return id
	}

	t.Run("a deletion on GitHub ends new commits", func(t *testing.T) {
		id := reopened(t)
		onGitHub(id, "")
		if !look(t) {
			t.Fatal("the page does not read the branch again")
		}
		if f.count("SELECT count(*) FROM branches WHERE id=$1 AND deleted_at IS NOT NULL AND deleted_sha IS NULL", id) != 1 || f.events(id, "branch.deleted_on_github") != 1 {
			t.Fatal("the deletion was not recorded")
		}
		// A deletion never moves a task, but it no longer holds it back.
		f.status(t, id, "in_progress")
		f.merged(t, f.sibling(t, id))
		f.moves(t)
		f.status(t, id, "merged")
	})

	t.Run("a deletion after a missed second merge is not recorded", func(t *testing.T) {
		id := reopened(t)
		number := pull(id, true)
		onGitHub(id, "")
		look(t)
		recorded(t, id, number)
		f.status(t, id, "merged")
		if f.count("SELECT count(*) FROM branches WHERE id=$1 AND deleted_at IS NULL", id) != 1 {
			t.Fatal("a merged branch was recorded as deleted")
		}
	})

	// removed returns a branch whose new commits were lost: it was deleted on GitHub and then in Refline.
	removed := func(t *testing.T) uuid.UUID {
		t.Helper()
		id := finished(t)
		mark(t, id)
		f.moves(t)
		f.status(t, id, "in_progress")
		onGitHub(id, "")
		if result, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), headSHA, ""); err != nil || result.Action.Status != "succeeded" {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		return id
	}

	t.Run("a branch restored at its merge has no new commits", func(t *testing.T) {
		id := removed(t)
		result, _, err := f.service.Restore(f.ctx, f.member.id, id, uuid.New(), headSHA)
		if err != nil || result.Action.Status != "succeeded" || result.Branch.HasNewCommits {
			t.Fatalf("restore = %+v, %v", result, err)
		}
		f.status(t, id, "in_progress")
		f.merged(t, f.sibling(t, id))
		f.moves(t)
		f.status(t, id, "merged")
		// The next push is news again.
		if mark(t, id) != 1 {
			t.Fatal("the push after the restore was not recorded")
		}
		f.moves(t)
		f.status(t, id, "in_progress")
	})

	t.Run("a push before a restore is confirmed stays new", func(t *testing.T) {
		id, key := removed(t), uuid.New()
		refs := f.pulls.fixtureBranchRefs
		refs.loseResponse = true
		defer func() { refs.loseResponse, refs.contained = false, nil }()
		if result, _, err := f.service.Restore(f.ctx, f.member.id, id, key, headSHA); err != nil || result.Action.Status != "unknown" {
			t.Fatalf("restore = %+v, %v", result, err)
		}
		onGitHub(id, refSHA)
		refs.contained = func() (bool, error) { return true, nil }
		result, _, err := f.service.Restore(f.ctx, f.member.id, id, key, headSHA)
		if err != nil || result.Action.Status != "succeeded" || !result.Branch.HasNewCommits {
			t.Fatalf("restore = %+v, %v", result, err)
		}
	})

	t.Run("reads a merged branch every 15 minutes for 14 days", func(t *testing.T) {
		id := lost(t)
		onGitHub(id, headSHA)
		f.exec("UPDATE branches SET commits_checked_at=now()-interval '14 minutes' WHERE id=$1", id)
		if look(t); claimed(id) {
			t.Fatal("the branch was read too early")
		}
		f.exec("UPDATE branches SET commits_checked_at=now()-interval '16 minutes' WHERE id=$1", id)
		if look(t); !claimed(id) {
			t.Fatal("the branch was not read")
		}
		f.exec("UPDATE branches SET commits_checked_at=now()-interval '16 minutes' WHERE id=$1", id)
		at(id, time.Now().Add(-15*24*time.Hour))
		if look(t); claimed(id) {
			t.Fatal("an old merge was read")
		}
	})

	t.Run("branches without a merge go first", func(t *testing.T) {
		id := lost(t)
		for range 5 {
			f.exec("UPDATE branches SET commits_checked_at=now()-interval '10 minutes' WHERE id=$1", f.branch(t))
		}
		if look(t); claimed(id) {
			t.Fatal("the merged branch took the place of another one")
		}
		if look(t); !claimed(id) {
			t.Fatal("the merged branch was not read afterwards")
		}
	})

	t.Run("a viewer cannot start the check", func(t *testing.T) {
		id := lost(t)
		f.viewer.t = t
		f.viewer.call("POST", "workspaces/"+f.space.String()+"/merge-checks", "", 403)
		f.status(t, id, "done")
		untouched(t, id)
	})

	t.Run("a missed merge of the new commits is found", func(t *testing.T) {
		for _, closed := range []bool{false, true} {
			id := lost(t)
			look(t)
			f.status(t, id, "in_progress")
			// Open work has no time limit.
			at(id, time.Now().Add(-15*24*time.Hour))
			f.exec("UPDATE branches SET commits_checked_at=now()-interval '16 minutes' WHERE id=$1", id)
			if look(t) || !claimed(id) {
				t.Fatal("the branch must be read without a change")
			}
			number := pull(id, true)
			if closed {
				pull(id, false)
			}
			f.exec("UPDATE branches SET commits_checked_at=now()-interval '16 minutes' WHERE id=$1", id)
			if !look(t) {
				t.Fatal("the page does not read the task again")
			}
			recorded(t, id, number)
			f.status(t, id, "merged")
			moved(t, id, "task.reopened", 1)
		}
	})

	t.Run("merged branches do not put their repository first", func(t *testing.T) {
		merged, waiting, longest := lost(t), f.branch(t), f.branch(t)
		tx, err := f.pool.Begin(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(f.ctx)
		other := uuid.Must(uuid.NewV7())
		for _, statement := range []struct {
			sql  string
			args []any
		}{
			// Only workspaces from before the rule of one repository have a second one.
			{"SET LOCAL session_replication_role=replica", nil},
			{"INSERT INTO repositories(id,workspace_id,installation_id,github_repo_id,owner_name,repo_name) SELECT $1,workspace_id,installation_id,909,owner_name,'other' FROM repositories WHERE id=$2", []any{other, f.repo}},
			{"UPDATE branches SET repository_id=$2, commits_checked_at=now()-interval '20 minutes' WHERE id=$1", []any{longest, other}},
			{"UPDATE branches SET commits_checked_at=now()-interval '10 minutes' WHERE id=$1", []any{waiting}},
			{"UPDATE branches SET commits_checked_at=now()-interval '1 day' WHERE id=$1", []any{merged}},
		} {
			if _, err := tx.Exec(f.ctx, statement.sql, statement.args...); err != nil {
				t.Fatal(err)
			}
		}
		due, err := sqlc.New(tx).DueCommitRepositories(f.ctx, f.space)
		if err != nil || len(due) != 2 || due[0] != other {
			t.Fatalf("due = %v, %v, want %v first", due, err, other)
		}
	})

	t.Run("migration can be rolled back and applied again", func(t *testing.T) {
		id := finished(t)
		mark(t, id)
		db, err := sql.Open("pgx", strings.TrimSpace(f.pool.Config().ConnString()))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := migrator.DownTo(f.ctx, 27); err != nil {
			t.Fatal(err)
		}
		if _, err := migrator.Up(f.ctx); err != nil {
			t.Fatal(err)
		}
		f.pool.Reset()
		f.status(t, id, "done")
		if f.count("SELECT count(*) FROM branches b JOIN pull_requests p ON p.branch_id=b.id WHERE b.id=$1 AND NOT b.reopen_pending AND p.new_work_at IS NULL", id) != 1 {
			t.Fatal("an existing merge must start without new commits")
		}
	})
}
