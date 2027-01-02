//go:build integration

package database

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/repository"
	"refline/backend/internal/workspace"
)

// pullEvent is a pull_request delivery as GitHub sends it for the fixture repository.
type pullEvent struct {
	action, head, base, state, sha string
	number, mergedBy               int64
	installation, repo, headRepo   int64
	merged                         bool
	created, updated               time.Time
}

func (e pullEvent) body() string {
	pull := map[string]any{"number": e.number, "state": e.state, "merged": e.merged, "created_at": e.created, "updated_at": e.updated, "merge_commit_sha": mergeSHA,
		"head": map[string]any{"ref": e.head, "sha": e.sha, "repo": map[string]any{"id": e.headRepo}}, "base": map[string]any{"ref": e.base}}
	if e.merged {
		pull["merged_at"], pull["merged_by"] = e.updated, map[string]any{"id": e.mergedBy}
	}
	encoded, _ := json.Marshal(map[string]any{"action": e.action, "installation": map[string]any{"id": e.installation}, "repository": map[string]any{"id": e.repo}, "pull_request": pull})
	return string(encoded)
}

func TestPullRequestWebhookDisposable(t *testing.T) {
	f := newMergeFixture(t, "REFLINE_GITHUB_PULL_REQUEST_EVENT_TEST_DATABASE_URL")
	start := time.Now().UTC().Truncate(time.Second)
	number := int64(1000)
	// event describes an open pull request for the latest branch. Each call uses a new number.
	event := func(edit func(*pullEvent)) pullEvent {
		number++
		e := pullEvent{action: "opened", head: fmt.Sprintf("feature/%03d-login", f.tasks), base: "main", state: "open", sha: headSHA, number: number,
			installation: 11, repo: 101, headRepo: 101, created: start.Add(time.Minute), updated: start.Add(time.Minute)}
		if edit != nil {
			edit(&e)
		}
		return e
	}
	merge := func(e pullEvent, by int64) pullEvent {
		e.action, e.state, e.merged, e.mergedBy, e.updated = "closed", "closed", true, by, e.updated.Add(time.Minute)
		return e
	}
	send := func(t *testing.T, e pullEvent) {
		t.Helper()
		f.t = t
		f.deliver("pull_request", uuid.NewString(), e.body(), f.secret, 202)
	}
	state := func(t *testing.T, id uuid.UUID, number int64) string {
		t.Helper()
		var value string
		if err := f.pool.QueryRow(f.ctx, "SELECT coalesce((SELECT state FROM pull_requests WHERE branch_id=$1 AND number=$2),'none')", id, number).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	want := func(t *testing.T, id uuid.UUID, number int64, value string) {
		t.Helper()
		if got := state(t, id, number); got != value {
			t.Fatalf("pull request %d = %s, want %s", number, got, value)
		}
	}

	t.Run("follows a pull request made and merged on GitHub", func(t *testing.T) {
		id := f.branch(t)
		e := event(nil)
		send(t, e)
		want(t, id, e.number, "open")
		if f.events(id, "branch.merged") != 0 {
			t.Fatal("an open pull request was recorded as a merge")
		}
		e.action, e.sha, e.updated = "synchronize", refSHA, e.updated.Add(time.Minute)
		send(t, e)
		if f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND head_sha=$2", id, refSHA) != 1 {
			t.Fatal("the new head was not stored")
		}
		merged := merge(e, 2)
		send(t, merged)
		send(t, merged)
		send(t, e) // A late event does not undo the merge.
		want(t, id, e.number, "merged")
		if f.events(id, "branch.merged") != 1 || f.count("SELECT count(*) FROM activity_logs WHERE resource_id=$1 AND actor_id=$2 AND action='branch.merged'", id, f.member.id) != 1 {
			t.Fatal("the merge must be recorded once for the member who merged")
		}
		item, err := f.creation.Get(f.ctx, f.viewer.id, id)
		if err != nil || item.PullRequest == nil || item.PullRequest.State != "merged" || *item.PullRequest.MergedBy != f.member.id {
			t.Fatalf("branch = %+v, %v", item, err)
		}
	})

	t.Run("names only active members", func(t *testing.T) {
		id := f.branch(t)
		e := merge(event(nil), 999)
		send(t, e)
		if f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND merged_by IS NULL AND state='merged'", id) != 1 ||
			f.count("SELECT count(*) FROM activity_logs WHERE resource_id=$1 AND actor_id IS NULL AND action='branch.merged'", id) != 1 {
			t.Fatal("a stranger's merge must be recorded without a member")
		}
		id = f.branch(t)
		f.exec("UPDATE workspace_members SET removed_at=now() WHERE workspace_id=$1 AND user_id=$2", f.space, f.member.id)
		defer f.exec("UPDATE workspace_members SET removed_at=NULL WHERE workspace_id=$1 AND user_id=$2", f.space, f.member.id)
		send(t, merge(event(nil), 2))
		if f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND merged_by IS NULL AND state='merged'", id) != 1 {
			t.Fatal("a removed member was named")
		}
	})

	t.Run("ignores what does not belong to the branch", func(t *testing.T) {
		id := f.branch(t)
		for name, edit := range map[string]func(*pullEvent){
			"fork":               func(e *pullEvent) { e.headRepo = 202 },
			"deleted fork":       func(e *pullEvent) { e.headRepo = 0 },
			"other branch":       func(e *pullEvent) { e.head = "feature/unknown" },
			"other base":         func(e *pullEvent) { e.base = "release" },
			"other repository":   func(e *pullEvent) { e.repo, e.headRepo = 202, 202 },
			"other installation": func(e *pullEvent) { e.installation = 12 },
			"older branch with the same name": func(e *pullEvent) {
				e.created = start.Add(-24 * time.Hour)
			},
		} {
			send(t, merge(event(edit), 2))
			if f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1", id) != 0 {
				t.Fatalf("%s was stored", name)
			}
		}
		e := event(func(e *pullEvent) { e.action = "labeled" })
		send(t, e)
		want(t, id, e.number, "none")
		f.exec("UPDATE branches SET status='unknown', remote_sha=NULL WHERE id=$1", id)
		e = event(nil)
		send(t, e)
		want(t, id, e.number, "none")
	})

	t.Run("a disconnected repository is not updated", func(t *testing.T) {
		id := f.branch(t)
		f.exec("UPDATE repositories SET state='disconnected' WHERE id=$1", f.repo)
		defer f.exec("UPDATE repositories SET state='active' WHERE id=$1", f.repo)
		e := event(nil)
		send(t, e)
		want(t, id, e.number, "none")
	})

	t.Run("rejects a malformed pull request", func(t *testing.T) {
		f.branch(t)
		for _, edit := range []func(*pullEvent){func(e *pullEvent) { e.number = 0 }, func(e *pullEvent) { e.sha = "bad" }, func(e *pullEvent) { e.installation = 0 }, func(e *pullEvent) { e.repo = 0 }, func(e *pullEvent) { e.head = "a\x00b" }} {
			f.t = t
			f.deliver("pull_request", uuid.NewString(), event(edit).body(), f.secret, 400)
		}
		f.deliver("pull_request", uuid.NewString(), `{"action":"closed","installation":{"id":11},"repository":{"id":101}}`, f.secret, 400)
	})

	t.Run("events out of order", func(t *testing.T) {
		id := f.branch(t)
		first := event(nil)
		closed := first
		closed.action, closed.state, closed.updated = "closed", "closed", first.updated.Add(time.Minute)
		second := event(func(e *pullEvent) { e.created, e.updated = start.Add(5*time.Minute), start.Add(5*time.Minute) })
		// The second one is reported while the first still looks open. GitHub allows only one, so the first is over.
		send(t, first)
		send(t, second)
		want(t, id, first.number, "closed")
		want(t, id, second.number, "open")
		send(t, first)
		send(t, closed)
		want(t, id, first.number, "closed")
		want(t, id, second.number, "open")

		// An old report about an unknown pull request does not replace the open one.
		old := event(nil)
		send(t, old)
		want(t, id, old.number, "none")
		want(t, id, second.number, "open")

		// The close of the first was a merge after all.
		send(t, merge(first, 2))
		want(t, id, first.number, "merged")
		if f.events(id, "branch.merged") != 1 {
			t.Fatal("the merge was not recorded")
		}
	})

	t.Run("a pull request moved to another base no longer counts", func(t *testing.T) {
		id := f.branch(t)
		e := event(nil)
		send(t, e)
		e.base = "release"
		send(t, merge(e, 2))
		want(t, id, e.number, "closed")
		if f.events(id, "branch.merged") != 0 {
			t.Fatal("a merge into another base was recorded")
		}
	})

	t.Run("tolerates a clock difference with GitHub", func(t *testing.T) {
		id := f.branch(t)
		early := start.Add(-30 * time.Second)
		e := event(func(e *pullEvent) { e.created = early })
		send(t, e)
		want(t, id, e.number, "open")
		id = f.branch(t)
		f.pulls.add(fmt.Sprintf("feature/%03d-login", f.tasks), "main").CreatedAt = early
		if view := f.view(t, id); view.Branch.PullRequest == nil {
			t.Fatal("the merge view ignored a current pull request")
		}
	})

	t.Run("updates archived tasks", func(t *testing.T) {
		id := f.branch(t)
		f.exec("UPDATE tasks SET archived_at=now() WHERE id=(SELECT task_id FROM branches WHERE id=$1)", id)
		e := merge(event(nil), 2)
		send(t, e)
		want(t, id, e.number, "merged")
	})

	t.Run("updates every workspace and names only its own members", func(t *testing.T) {
		id := f.branch(t)
		other := decode[workspace.Workspace](t, f.owner.call("POST", "workspaces", `{"name":"Second","slug":"second"}`, 201)).ID
		repo := decode[repository.Repository](t, f.owner.call("POST", "workspaces/"+other.String()+"/repositories", `{"github_repo_id":"101","github_installation_id":"11"}`, 201)).ID
		task, twin := newID(t), newID(t)
		f.exec(`INSERT INTO tasks(id,workspace_id,repository_id,task_number,title,priority,position,created_by) VALUES($1,$2,$3,1,'Login','high',1,$4)`, task, other, repo, f.owner.id)
		f.exec(`INSERT INTO branches(id,workspace_id,task_id,repository_id,base_branch,base_sha,branch_name,idempotency_key,request_fingerprint,status,remote_sha,created_by)
			SELECT $1,$2,$3,$4,base_branch,base_sha,branch_name,$5,request_fingerprint,status,remote_sha,created_by FROM branches WHERE id=$6`, twin, other, task, repo, uuid.New(), id)
		e := merge(event(nil), 2)
		send(t, e)
		want(t, id, e.number, "merged")
		want(t, twin, e.number, "merged")
		if f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND merged_by=$2", id, f.member.id) != 1 || f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND merged_by IS NULL", twin) != 1 {
			t.Fatal("membership of one workspace leaked into the other")
		}
	})

	t.Run("a merge from Refline and its event are recorded once", func(t *testing.T) {
		for _, during := range []bool{true, false} {
			id := f.branch(t)
			opened := f.open(t, id).Branch.PullRequest.Number
			e := merge(event(func(e *pullEvent) { e.number = opened }), 2)
			if during {
				f.pulls.onMerge = func() { send(t, e) }
			}
			result, err := f.merge(id)
			if err != nil || result.Action.Status != "succeeded" || result.Branch.PullRequest.State != "merged" {
				t.Fatalf("merge = %+v, %v", result, err)
			}
			send(t, e)
			if f.events(id, "branch.merged") != 1 || *result.Branch.PullRequest.MergedBy != f.member.id {
				t.Fatal("the merge must be recorded once")
			}
		}
	})

	t.Run("simultaneous events", func(t *testing.T) {
		id := f.branch(t)
		e := event(nil)
		// send sets the test of the fixture, which the goroutines share.
		f.t = t
		var group sync.WaitGroup
		for i := range 6 {
			item := e
			if i%2 == 0 {
				item = merge(e, 2)
			}
			group.Go(func() { f.deliver("pull_request", uuid.NewString(), item.body(), f.secret, 202) })
		}
		group.Wait()
		want(t, id, e.number, "merged")
		if f.events(id, "branch.merged") != 1 {
			t.Fatal("the merge was recorded more than once")
		}
	})

	t.Run("the merge view corrects missed events", func(t *testing.T) {
		name := func() string { return fmt.Sprintf("feature/%03d-login", f.tasks) }
		id := f.branch(t)
		missed := f.pulls.add(name(), "main")
		if view := f.view(t, id); view.Branch.PullRequest == nil || view.Branch.PullRequest.State != "open" || view.Mergeability != "clean" {
			t.Fatalf("missed open = %+v", view)
		}
		f.pulls.change(missed.Number, func(pull *repository.PullRequest) { pull.Open = false })
		next := f.pulls.add(name(), "main")
		f.pulls.change(next.Number, func(pull *repository.PullRequest) {
			pull.Open, pull.Merged, pull.MergeSHA, pull.MergedAt, pull.MergedBy = false, true, mergeSHA, time.Now(), 2
		})
		for range 2 {
			if view := f.view(t, id); view.Branch.PullRequest.Number != next.Number || view.Branch.PullRequest.State != "merged" || view.Checks == nil {
				t.Fatalf("missed merge = %+v", view)
			}
		}
		if f.events(id, "branch.merged") != 1 {
			t.Fatal("the missed merge must be recorded once")
		}

		id = f.branch(t)
		old := f.pulls.add(name(), "main")
		f.pulls.change(old.Number, func(pull *repository.PullRequest) {
			pull.Open, pull.Merged, pull.MergeSHA, pull.MergedAt, pull.CreatedAt = false, true, mergeSHA, time.Now(), start.Add(-24*time.Hour)
		})
		if view := f.view(t, id); view.Branch.PullRequest != nil || view.Changes == nil {
			t.Fatalf("an older branch with the same name was used: %+v", view)
		}
		// Without the pull request permission the changes stay visible.
		f.pulls.denied = apperr.ProviderDenied
		if view := f.view(t, id); view.Changes == nil {
			t.Fatalf("view without permission = %+v", view)
		}
	})
}
