//go:build integration

package database

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/branch"
	"refline/backend/internal/repository"
)

func TestBranchDeletionDisposable(t *testing.T) {
	f := newMergeFixture(t, "REFLINE_GITHUB_BRANCH_DELETION_TEST_DATABASE_URL")
	name := func(id uuid.UUID) string {
		var value string
		if err := f.pool.QueryRow(f.ctx, "SELECT branch_name FROM branches WHERE id=$1", id).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	setRef := func(id uuid.UUID, sha string) {
		key := "acme/api/" + name(id)
		f.pulls.mu.Lock()
		defer f.pulls.mu.Unlock()
		if sha == "" {
			delete(f.pulls.refs, key)
			return
		}
		f.pulls.refs[key] = sha
	}
	exists := func(id uuid.UUID) bool {
		key := "acme/api/" + name(id)
		f.pulls.mu.Lock()
		defer f.pulls.mu.Unlock()
		return f.pulls.refs[key] != ""
	}
	merged := func(t *testing.T) uuid.UUID {
		t.Helper()
		id := f.branch(t)
		f.open(t, id)
		if result, err := f.merge(id); err != nil || result.Action.Status != "succeeded" {
			t.Fatalf("merge = %+v, %v", result, err)
		}
		return id
	}
	remove := func(id uuid.UUID) (branch.ActionResult, error) {
		result, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), headSHA)
		return result, err
	}
	kept := func(t *testing.T, id uuid.UUID) {
		t.Helper()
		if f.pulls.deletes != 0 || !exists(id) || f.count("SELECT count(*) FROM branches WHERE id=$1 AND deleted_at IS NOT NULL", id) != 0 {
			t.Fatal("a refused deletion changed the branch")
		}
	}

	t.Run("deletes a merged branch once", func(t *testing.T) {
		id := merged(t)
		key := uuid.New()
		result, fresh, err := f.service.Delete(f.ctx, f.member.id, id, key, headSHA)
		if err != nil || !fresh || result.Action.Kind != "delete" || result.Action.Status != "succeeded" || result.Branch.DeletedAt == nil || result.Branch.HTMLURL != nil || exists(id) {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		again, fresh, err := f.service.Delete(f.ctx, f.member.id, id, key, headSHA)
		if err != nil || fresh || again.Action.ID != result.Action.ID || again.Branch.DeletedAt == nil {
			t.Fatalf("replay = %+v, %v", again, err)
		}
		_, err = remove(id)
		wantCode(t, err, "branch_not_ready")
		if f.pulls.deletes != 1 || f.events(id, "branch.deleted") != 1 {
			t.Fatal("expected one deletion and one activity entry")
		}
		if view := f.view(t, id); view.Branch.DeletedAt == nil || view.Branch.PullRequest.State != "merged" {
			t.Fatalf("view = %+v", view)
		}
		_, _, err = f.service.Open(f.ctx, f.member.id, id, uuid.New(), "Login")
		wantCode(t, err, "branch_not_ready")
	})

	t.Run("permissions", func(t *testing.T) {
		id := merged(t)
		attempt := func(actor uuid.UUID, want error) {
			t.Helper()
			if _, _, err := f.service.Delete(f.ctx, actor, id, uuid.New(), headSHA); !errors.Is(err, want) {
				t.Fatalf("delete = %v, want %v", err, want)
			}
		}
		access := func(permission repository.Permission) {
			f.github.set(func() { f.github.repos[101].access[2] = permission })
		}
		attempt(f.viewer.id, apperr.ErrForbidden)
		attempt(f.outsider.id, apperr.ErrNotFound)
		access(repository.Pull)
		attempt(f.member.id, apperr.ErrForbidden)
		access(repository.Push)
		f.pulls.onUse = func() { access(repository.Pull) }
		attempt(f.member.id, apperr.ErrForbidden)
		access(repository.Push)
		f.pulls.onUse = func() {
			f.exec("UPDATE workspace_members SET removed_at=now() WHERE workspace_id=$1 AND user_id=$2", f.space, f.member.id)
		}
		attempt(f.member.id, apperr.ErrNotFound)
		f.exec("UPDATE workspace_members SET removed_at=NULL WHERE workspace_id=$1 AND user_id=$2", f.space, f.member.id)
		kept(t, id)
	})

	t.Run("refuses what could lose work", func(t *testing.T) {
		id := f.branch(t)
		_, err := remove(id)
		wantCode(t, err, "pull_request_not_merged")
		number := f.open(t, id).Branch.PullRequest.Number
		_, err = remove(id)
		wantCode(t, err, "pull_request_not_merged")
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.Open = false })
		_, err = remove(id)
		wantCode(t, err, "pull_request_not_merged")
		kept(t, id)

		id = merged(t)
		if _, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), "main"); !errors.Is(err, apperr.ErrInvalid) {
			t.Fatal(err)
		}
		_, _, err = f.service.Delete(f.ctx, f.member.id, id, uuid.New(), refSHA)
		wantCode(t, err, "branch_has_new_commits")
		setRef(id, refSHA)
		_, err = remove(id)
		wantCode(t, err, "branch_has_new_commits")
		setRef(id, headSHA)
		f.pulls.used = true
		_, err = remove(id)
		wantCode(t, err, "branch_in_use")
		f.pulls.used = false
		f.pulls.useErr = apperr.ProviderUnavailable
		if _, err = remove(id); !errors.Is(err, apperr.ProviderUnavailable) {
			t.Fatal("an unreadable list must stop the deletion", err)
		}
		f.pulls.useErr = nil
		f.github.set(func() { f.github.repos[101].defaultBranch = name(id) })
		_, err = remove(id)
		wantCode(t, err, "default_branch")
		f.github.set(func() { f.github.repos[101].defaultBranch = "" })
		f.exec("UPDATE tasks SET archived_at=now() WHERE id=(SELECT task_id FROM branches WHERE id=$1)", id)
		_, err = remove(id)
		wantCode(t, err, "branch_context_changed")
		kept(t, id)
		if f.count("SELECT count(*) FROM branch_actions WHERE branch_id=$1 AND kind='delete'", id) != 0 {
			t.Fatal("a refused deletion left an attempt")
		}
	})

	t.Run("a commit pushed just before the deletion keeps the branch", func(t *testing.T) {
		id := merged(t)
		f.pulls.fixtureBranchRefs.onLookup = func() { setRef(id, refSHA) }
		result, err := remove(id)
		if err != nil || errorCode(result) != "failed:branch_has_new_commits" || f.events(id, "branch.delete_failed") != 1 {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		kept(t, id)
	})

	t.Run("records a branch that GitHub already deleted", func(t *testing.T) {
		id := merged(t)
		setRef(id, "")
		if result, err := remove(id); err != nil || result.Action.Status != "succeeded" || result.Branch.DeletedAt == nil || f.pulls.deletes != 0 {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		// Someone else deletes it while the request is on its way, and GitHub rejects the second deletion.
		id = merged(t)
		f.pulls.reject = apperr.ProviderRejected
		f.pulls.onDelete = func() { setRef(id, "") }
		if result, err := remove(id); err != nil || result.Action.Status != "succeeded" || result.Branch.DeletedAt == nil {
			t.Fatalf("delete = %+v, %v", result, err)
		}
	})

	t.Run("an absent branch counts as deleted only while the repository is readable", func(t *testing.T) {
		access := func(permission repository.Permission) {
			f.github.set(func() { f.github.repos[101].access[2] = permission })
		}
		defer access(repository.Push)
		unconfirmed := func(id uuid.UUID, status string) {
			t.Helper()
			if f.count("SELECT count(*) FROM branches WHERE id=$1 AND deleted_at IS NOT NULL", id) != 0 || f.count("SELECT count(*) FROM branch_actions WHERE branch_id=$1 AND kind='delete' AND status=$2", id, status) != 1 {
				t.Fatal("a branch that could not be read was recorded as deleted")
			}
		}
		// GitHub also answers 404 to someone who just lost access.
		id := merged(t)
		f.pulls.onUse = func() {
			setRef(id, "")
			f.pulls.mu.Lock()
			f.pulls.fixtureBranchRefs.onLookup = func() { access(repository.None) }
			f.pulls.mu.Unlock()
		}
		remove(id)
		unconfirmed(id, "failed")

		access(repository.Push)
		id = merged(t)
		f.pulls.loseResponse = true
		if result, err := remove(id); err != nil || result.Action.Status != "unknown" {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		f.pulls.fixtureBranchRefs.onLookup = func() { access(repository.None) }
		if _, err := f.service.View(f.ctx, f.member.id, id, false); err == nil {
			t.Fatal("the view must fail without access")
		}
		unconfirmed(id, "unknown")
	})

	t.Run("a refusal can be repeated", func(t *testing.T) {
		id := merged(t)
		f.pulls.reject = apperr.ProviderDenied
		if result, err := remove(id); err != nil || errorCode(result) != "failed:github_denied" || result.Branch.DeletedAt != nil {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		f.pulls.reject = nil
		if result, err := remove(id); err != nil || result.Action.Status != "succeeded" {
			t.Fatalf("retry = %+v, %v", result, err)
		}
	})

	t.Run("a lost response is confirmed by reading GitHub", func(t *testing.T) {
		id := merged(t)
		f.pulls.loseResponse = true
		key := uuid.New()
		lost, _, err := f.service.Delete(f.ctx, f.member.id, id, key, headSHA)
		if err != nil || errorCode(lost) != "unknown:github_outcome_unknown" || lost.Branch.DeletedAt != nil {
			t.Fatalf("lost = %+v, %v", lost, err)
		}
		again, _, err := f.service.Delete(f.ctx, f.member.id, id, key, headSHA)
		if err != nil || again.Action.Status != "succeeded" || again.Branch.DeletedAt == nil || f.pulls.deletes != 1 || f.events(id, "branch.deleted") != 1 {
			t.Fatalf("replay = %+v, %v", again, err)
		}

		id = merged(t)
		f.pulls.reject = apperr.ProviderUnavailable
		if result, err := remove(id); err != nil || result.Action.Status != "unknown" {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		f.pulls.reject = nil
		_, err = remove(id)
		wantCode(t, err, "action_in_progress")
		f.age(id, 61)
		if view := f.view(t, id); view.Action.Status != "failed" || *view.Action.ErrorCode != "not_applied" || view.Branch.DeletedAt != nil {
			t.Fatalf("view = %+v", view.Action)
		}
	})

	t.Run("races", func(t *testing.T) {
		id := merged(t)
		f.pulls.onDelete = func() { time.Sleep(100 * time.Millisecond) }
		var group sync.WaitGroup
		results := make([]error, 4)
		for i := range results {
			group.Go(func() { _, results[i] = remove(id) })
		}
		group.Wait()
		succeeded := 0
		for _, err := range results {
			if err == nil {
				succeeded++
			} else if code := conflictCode(err); code != "action_in_progress" && code != "branch_not_ready" {
				t.Fatalf("race = %s", code)
			}
		}
		if succeeded != 1 || f.pulls.deletes != 1 || f.events(id, "branch.deleted") != 1 {
			t.Fatalf("%d deletions succeeded with %d provider calls", succeeded, f.pulls.deletes)
		}
	})

	t.Run("a later pull request does not reopen a deleted branch", func(t *testing.T) {
		id := merged(t)
		if _, err := remove(id); err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC().Add(time.Minute)
		e := pullEvent{action: "opened", head: name(id), base: "main", state: "open", sha: headSHA, number: 9001, installation: 11, repo: 101, headRepo: 101, created: now, updated: now}
		f.deliver("pull_request", uuid.NewString(), e.body(), f.secret, 202)
		if f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1", id) != 1 {
			t.Fatal("a pull request of another branch was stored")
		}
	})

	t.Run("HTTP", func(t *testing.T) {
		id := merged(t)
		f.member.t, f.viewer.t, f.outsider.t = t, t, t
		path, body := "branches/"+id.String()+"/delete", `{"head_sha":"`+headSHA+`"}`
		const header = "Idempotency-Key"
		f.member.call("POST", path, body, 400)
		for _, invalid := range []string{``, `{}`, `null`, `{"head_sha":null}`, `{"head_sha":"main"}`, `{"head_sha":"` + strings.ToUpper("a"+headSHA[1:]) + `"}`, `{"head_sha":"` + headSHA + `","force":"yes"}`} {
			f.member.call("POST", path, invalid, 400, header, uuid.NewString())
		}
		f.member.call("POST", path, body, 403, header, uuid.NewString(), "X-CSRF-Token", "")
		f.viewer.call("POST", path, body, 403, header, uuid.NewString())
		f.outsider.call("POST", path, body, 404, header, uuid.NewString())
		kept(t, id)
		f.pulls.loseResponse = true
		key := uuid.NewString()
		f.member.call("POST", path, body, 202, header, key)
		if done := decode[branch.ActionResult](t, f.member.call("POST", path, body, 200, header, key)); done.Branch.DeletedAt == nil {
			t.Fatalf("delete = %+v", done)
		}
	})
}
