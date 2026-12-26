//go:build integration

package database

import (
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"refline/backend/internal/apperr"
	"refline/backend/internal/branch"
	"refline/backend/internal/repository"
	"refline/backend/migrations"
)

func TestBranchRestoreDisposable(t *testing.T) {
	f := newMergeFixture(t, "REFLINE_GITHUB_BRANCH_RESTORE_TEST_DATABASE_URL")
	refs := f.pulls.fixtureBranchRefs
	const otherSHA = "3333333333333333333333333333333333333333"
	row := func(id uuid.UUID) (task uuid.UUID, name string) {
		if err := f.pool.QueryRow(f.ctx, "SELECT task_id, branch_name FROM branches WHERE id=$1", id).Scan(&task, &name); err != nil {
			t.Fatal(err)
		}
		return task, name
	}
	ref := func(id uuid.UUID) string {
		_, name := row(id)
		refs.mu.Lock()
		defer refs.mu.Unlock()
		return refs.refs["acme/api/"+name]
	}
	setRef := func(id uuid.UUID, sha string) {
		_, name := row(id)
		refs.mu.Lock()
		defer refs.mu.Unlock()
		refs.refs["acme/api/"+name] = sha
		if sha == "" {
			delete(refs.refs, "acme/api/"+name)
		}
	}
	discard := func(t *testing.T, id uuid.UUID) {
		t.Helper()
		_, name := row(id)
		if result, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), headSHA, name); err != nil || result.Branch.DeletedAt == nil {
			t.Fatalf("delete = %+v, %v", result, err)
		}
	}
	// deleted returns an unmerged branch that Refline deleted, with the counters of the provider at zero.
	deleted := func(t *testing.T) uuid.UUID {
		t.Helper()
		id := f.branch(t)
		discard(t, id)
		refs.calls, refs.loseResponse, refs.reject, refs.missingCommit, refs.onCreate, refs.onLookup = 0, false, false, false, nil, nil
		return id
	}
	restoreAs := func(actor, id uuid.UUID, sha string) (branch.ActionResult, error) {
		result, _, err := f.service.Restore(f.ctx, actor, id, uuid.New(), sha)
		return result, err
	}
	restore := func(id uuid.UUID) (branch.ActionResult, error) { return restoreAs(f.member.id, id, headSHA) }
	restored := func(t *testing.T, id uuid.UUID, result branch.ActionResult, err error, calls int) {
		t.Helper()
		if err != nil || result.Action.Kind != "restore" || result.Action.Status != "succeeded" || result.Branch.DeletedAt != nil || result.Branch.RestorableSHA != nil || result.Branch.HTMLURL == nil || ref(id) != headSHA || refs.calls != calls {
			t.Fatalf("restore = %+v, %v with %d provider calls and ref %q", result, err, refs.calls, ref(id))
		}
	}
	still := func(t *testing.T, id uuid.UUID, calls int) {
		t.Helper()
		if refs.calls != calls || f.count("SELECT count(*) FROM branches WHERE id=$1 AND deleted_at IS NOT NULL AND NOT restoring", id) != 1 {
			t.Fatalf("a refused restore changed the branch, %d provider calls", refs.calls)
		}
	}

	t.Run("restores an unmerged branch once", func(t *testing.T) {
		id := deleted(t)
		if single, err := f.creation.Get(f.ctx, f.viewer.id, id); err != nil || single.RestorableSHA == nil || *single.RestorableSHA != headSHA {
			t.Fatalf("branch = %+v, %v", single, err)
		}
		key := uuid.New()
		result, fresh, err := f.service.Restore(f.ctx, f.member.id, id, key, headSHA)
		restored(t, id, result, err, 1)
		again, repeated, err := f.service.Restore(f.ctx, f.member.id, id, key, headSHA)
		if err != nil || !fresh || repeated || again.Action.ID != result.Action.ID || refs.calls != 1 || f.events(id, "branch.restored") != 1 {
			t.Fatalf("replay = %+v, %v", again, err)
		}
		_, err = restore(id)
		wantCode(t, err, "branch_not_deleted")
	})

	t.Run("a merged branch stays merged", func(t *testing.T) {
		id := f.branch(t)
		f.open(t, id)
		if result, err := f.merge(id); err != nil || result.Action.Status != "succeeded" {
			t.Fatalf("merge = %+v, %v", result, err)
		}
		// The commit is known from the merge, even if GitHub deleted the branch itself.
		setRef(id, "")
		discard(t, id)
		refs.calls = 0
		result, err := restore(id)
		restored(t, id, result, err, 1)
		if result.Branch.PullRequest == nil || result.Branch.PullRequest.State != "merged" {
			t.Fatalf("branch = %+v", result.Branch)
		}
	})

	t.Run("each round of deleting and restoring counts", func(t *testing.T) {
		id := deleted(t)
		for round := 1; round <= 2; round++ {
			result, err := restore(id)
			restored(t, id, result, err, round)
			discard(t, id)
		}
		if f.events(id, "branch.restored") != 2 || f.events(id, "branch.deleted_unmerged") != 3 {
			t.Fatal("every round needs its own activity")
		}
	})

	t.Run("permissions", func(t *testing.T) {
		id := deleted(t)
		for actor, want := range map[uuid.UUID]error{f.viewer.id: apperr.ErrForbidden, f.outsider.id: apperr.ErrNotFound} {
			if _, err := restoreAs(actor, id, headSHA); !errors.Is(err, want) {
				t.Fatalf("restore = %v, want %v", err, want)
			}
		}
		access := func(permission repository.Permission) {
			f.github.set(func() { f.github.repos[101].access[2] = permission })
		}
		access(repository.Pull)
		if _, err := restore(id); !errors.Is(err, apperr.ErrForbidden) {
			t.Fatal(err)
		}
		access(repository.Push)
		refs.onLookup = func() { access(repository.Pull) }
		if _, err := restore(id); !errors.Is(err, apperr.ErrForbidden) {
			t.Fatal("push access revoked during the request", err)
		}
		access(repository.Push)
		still(t, id, 0)
		task, _ := row(id)
		f.exec("UPDATE tasks SET archived_at=now() WHERE id=$1", task)
		if _, err := restore(id); err == nil {
			t.Fatal("a branch of an archived task was restored")
		}
		still(t, id, 0)
		f.exec("UPDATE tasks SET archived_at=NULL WHERE id=$1", task)
		// Another person than the one who deleted it.
		result, err := restoreAs(f.owner.id, id, headSHA)
		restored(t, id, result, err, 1)
	})

	t.Run("an uncertain commit is never restored", func(t *testing.T) {
		id := f.branch(t)
		setRef(id, "")
		discard(t, id)
		refs.calls = 0
		if single, err := f.creation.Get(f.ctx, f.member.id, id); err != nil || single.RestorableSHA != nil {
			t.Fatalf("branch = %+v, %v", single, err)
		}
		_, err := restore(id)
		wantCode(t, err, "restore_unavailable")
		still(t, id, 0)
		// A deletion that failed says nothing about a later one.
		id = f.branch(t)
		_, name := row(id)
		f.pulls.reject = apperr.ProviderDenied
		result, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), headSHA, name)
		f.pulls.reject = nil
		if err != nil || result.Action.Status != "failed" || f.count("SELECT count(*) FROM branches WHERE id=$1 AND deleted_sha IS NULL", id) != 1 {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		// A deletion that never reached GitHub, then a push, then a deletion on GitHub: the saved commit is old.
		id = f.branch(t)
		_, name = row(id)
		f.pulls.reject = apperr.ProviderUnavailable
		result, _, err = f.service.Delete(f.ctx, f.member.id, id, uuid.New(), headSHA, name)
		f.pulls.reject = nil
		if err != nil || result.Action.Status != "unknown" {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		setRef(id, otherSHA)
		setRef(id, "")
		if view, err := f.service.View(f.ctx, f.member.id, id, false); err != nil || view.Branch.DeletedAt == nil || view.Branch.RestorableSHA != nil {
			t.Fatalf("view = %+v, %v", view.Branch, err)
		}
		id = deleted(t)
		_, err = restoreAs(f.member.id, id, otherSHA)
		wantCode(t, err, "branch_changed")
		still(t, id, 0)
	})

	t.Run("a branch on GitHub is adopted or kept", func(t *testing.T) {
		id := deleted(t)
		setRef(id, headSHA)
		result, err := restore(id)
		restored(t, id, result, err, 0)
		id = deleted(t)
		setRef(id, otherSHA)
		_, err = restore(id)
		wantCode(t, err, "branch_exists")
		still(t, id, 0)
		// The branch disappears or moves after it was read.
		id = deleted(t)
		setRef(id, headSHA)
		refs.onLookup = func() { setRef(id, "") }
		result, err = restore(id)
		restored(t, id, result, err, 1)
		id = deleted(t)
		setRef(id, headSHA)
		refs.onLookup = func() { setRef(id, otherSHA) }
		if result, err := restore(id); err != nil || errorCode(result) != "failed:branch_exists" || ref(id) != otherSHA {
			t.Fatalf("restore = %+v, %v", result, err)
		}
		still(t, id, 0)
		// Someone creates the branch just before Refline does.
		for sha, want := range map[string]string{headSHA: "succeeded", otherSHA: "failed:branch_exists"} {
			id = deleted(t)
			_, name := row(id)
			refs.onCreate = func() { refs.refs["acme/api/"+name] = sha }
			if result, err := restore(id); err != nil || errorCode(result) != want || ref(id) != sha {
				t.Fatalf("%s = %+v, %v", want, result, err)
			}
		}
	})

	t.Run("refusals of GitHub can be repeated", func(t *testing.T) {
		id := deleted(t)
		refs.missingCommit = true
		if result, err := restore(id); err != nil || errorCode(result) != "failed:commit_unavailable" || result.Branch.DeletedAt == nil {
			t.Fatalf("restore = %+v, %v", result, err)
		}
		still(t, id, 1)
		refs.missingCommit, refs.forbidden = false, true
		if result, err := restore(id); err != nil || errorCode(result) != "failed:github_rejected" {
			t.Fatalf("restore = %+v, %v", result, err)
		}
		refs.forbidden, refs.reject = false, true
		if result, err := restore(id); err != nil || errorCode(result) != "failed:github_denied" {
			t.Fatalf("restore = %+v, %v", result, err)
		}
		if f.events(id, "branch.restore_failed") != 3 {
			t.Fatal("every refusal needs an activity entry")
		}
		result, err := restore(id)
		restored(t, id, result, err, 4)
	})

	t.Run("a lost answer is confirmed by reading GitHub", func(t *testing.T) {
		id := deleted(t)
		refs.loseResponse = true
		key := uuid.New()
		lost, _, err := f.service.Restore(f.ctx, f.member.id, id, key, headSHA)
		if err != nil || lost.Action.Status != "unknown" || lost.Branch.DeletedAt == nil {
			t.Fatalf("restore = %+v, %v", lost, err)
		}
		result, _, err := f.service.Restore(f.ctx, f.member.id, id, key, headSHA)
		restored(t, id, result, err, 1)
		// The request never arrived.
		id = deleted(t)
		refs.loseResponse = true
		if _, _, err := f.service.Restore(f.ctx, f.member.id, id, key, headSHA); err == nil {
			t.Fatal("a key was used for two branches")
		}
		if _, err := restore(id); err != nil {
			t.Fatal(err)
		}
		setRef(id, "")
		_, err = restore(id)
		wantCode(t, err, "action_in_progress")
		f.age(id, 61)
		result, err = restore(id)
		restored(t, id, result, err, 2)
		// Another branch took the name on GitHub.
		id = deleted(t)
		refs.loseResponse = true
		if _, err := restore(id); err != nil {
			t.Fatal(err)
		}
		setRef(id, otherSHA)
		_, err = restore(id)
		wantCode(t, err, "branch_exists")
		still(t, id, 1)
		// The restore may have worked before the branch moved, so the answer must not say that nothing changed.
		id, key = deleted(t), uuid.New()
		refs.loseResponse = true
		if _, _, err := f.service.Restore(f.ctx, f.member.id, id, key, headSHA); err != nil {
			t.Fatal(err)
		}
		setRef(id, otherSHA)
		if result, _, err := f.service.Restore(f.ctx, f.member.id, id, key, headSHA); err != nil || errorCode(result) != "failed:restore_unconfirmed" {
			t.Fatalf("restore = %+v, %v", result, err)
		}
		// Someone pushed on top of the restored commit. An unreadable history decides nothing.
		id, key = deleted(t), uuid.New()
		refs.loseResponse = true
		if _, _, err := f.service.Restore(f.ctx, f.member.id, id, key, headSHA); err != nil {
			t.Fatal(err)
		}
		setRef(id, otherSHA)
		refs.contained = func() (bool, error) { return false, apperr.ProviderUnavailable }
		if _, _, err := f.service.Restore(f.ctx, f.member.id, id, key, headSHA); !errors.Is(err, apperr.ProviderUnavailable) || f.count("SELECT count(*) FROM branch_actions WHERE branch_id=$1 AND kind='restore' AND status='unknown'", id) != 1 {
			t.Fatal("an unreadable history must leave the restore open", err)
		}
		refs.contained = func() (bool, error) { return true, nil }
		result, _, err = f.service.Restore(f.ctx, f.member.id, id, key, headSHA)
		refs.contained = nil
		if err != nil || result.Action.Status != "succeeded" || result.Branch.DeletedAt != nil || refs.calls != 1 || ref(id) != otherSHA || f.events(id, "branch.restored") != 1 || f.events(id, "branch.restore_failed") != 0 {
			t.Fatalf("restore = %+v, %v", result, err)
		}
	})

	t.Run("another branch keeps the name", func(t *testing.T) {
		create := func(id uuid.UUID) (branch.Operation, error) {
			task, name := row(id)
			made, _, err := f.creation.Create(f.ctx, f.member.id, task, uuid.New(), branch.CreateInput{RepositoryID: f.repo, BaseBranch: "main", BranchName: name})
			return made, err
		}
		id := deleted(t)
		made, err := create(id)
		if err != nil || made.Status != "created" {
			t.Fatalf("create = %+v, %v", made, err)
		}
		setRef(id, "")
		_, err = restore(id)
		wantCode(t, err, "branch_reserved")
		still(t, id, 1)
		// A restore claims the name before it calls GitHub.
		id = deleted(t)
		var during error
		refs.loseResponse = true
		if _, err := restore(id); err != nil {
			t.Fatal(err)
		}
		setRef(id, "")
		_, during = create(id)
		wantCode(t, during, "branch_reserved")
	})

	t.Run("races", func(t *testing.T) {
		id := deleted(t)
		var group sync.WaitGroup
		results := make([]string, 4)
		for i := range results {
			group.Go(func() {
				result, err := restore(id)
				if results[i] = result.Action.Status; err != nil {
					results[i] = conflictCode(err)
				}
			})
		}
		group.Wait()
		if refs.calls != 1 || f.events(id, "branch.restored") != 1 || !strings.Contains(strings.Join(results, ","), "succeeded") {
			t.Fatalf("results = %v with %d provider calls", results, refs.calls)
		}
	})

	t.Run("pull requests of the time in between belong to another branch", func(t *testing.T) {
		id := deleted(t)
		_, name := row(id)
		f.exec("UPDATE branch_actions SET attempted_at=now()-interval '3 hours', updated_at=now()-interval '3 hours' WHERE branch_id=$1", id)
		f.exec("UPDATE branches SET created_at=now()-interval '4 hours' WHERE id=$1", id)
		result, err := restore(id)
		restored(t, id, result, err, 1)
		now := time.Now().UTC()
		send := func(e pullEvent) int {
			e.head, e.base, e.installation, e.repo, e.headRepo = name, "main", 11, 101, 101
			f.deliver("pull_request", uuid.NewString(), e.body(), f.secret, 202)
			return f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1", id)
		}
		if send(pullEvent{action: "closed", state: "closed", number: 9101, sha: otherSHA, created: now.Add(-2 * time.Hour), updated: now.Add(-time.Hour), merged: true}) != 0 {
			t.Fatal("the merge of another branch was adopted")
		}
		if send(pullEvent{action: "closed", state: "closed", number: 9102, sha: otherSHA, created: now.Add(-2 * time.Hour), updated: now.Add(-time.Hour)}) != 0 {
			t.Fatal("a closed pull request of another branch was adopted")
		}
		// Restored on GitHub first, with a pull request that is still open.
		if send(pullEvent{action: "synchronize", state: "open", number: 9103, sha: headSHA, created: now.Add(-2 * time.Hour), updated: now}) != 1 {
			t.Fatal("the open pull request of the branch was ignored")
		}
		// Opened and merged just before the restore, by another branch.
		if send(pullEvent{action: "closed", state: "closed", number: 9104, sha: otherSHA, created: now.Add(-30 * time.Second), updated: now.Add(-10 * time.Second), merged: true}) != 1 {
			t.Fatal("a recent merge of another branch was adopted")
		}
		// Restored on GitHub and merged there, before Refline recorded the restore.
		if send(pullEvent{action: "closed", state: "closed", number: 9105, sha: headSHA, created: now.Add(-2 * time.Hour), updated: now.Add(-time.Hour), merged: true}) != 2 {
			t.Fatal("the merge of the branch itself was lost")
		}
	})

	t.Run("a new pull request works after a restore", func(t *testing.T) {
		id := deleted(t)
		result, err := restore(id)
		restored(t, id, result, err, 1)
		f.open(t, id)
		if result, err := f.merge(id); err != nil || result.Branch.PullRequest.State != "merged" {
			t.Fatalf("merge = %+v, %v", result, err)
		}
	})

	t.Run("HTTP", func(t *testing.T) {
		id := deleted(t)
		f.member.t, f.viewer.t, f.outsider.t = t, t, t
		path, body := "branches/"+id.String()+"/restore", `{"head_sha":"`+headSHA+`"}`
		const header = "Idempotency-Key"
		f.member.call("POST", path, body, 400)
		for _, invalid := range []string{``, `{}`, `null`, `{"head_sha":null}`, `{"head_sha":"main"}`, `{"head_sha":"` + headSHA + `","force":"yes"}`} {
			f.member.call("POST", path, invalid, 400, header, uuid.NewString())
		}
		f.member.call("POST", path, body, 403, header, uuid.NewString(), "X-CSRF-Token", "")
		f.viewer.call("POST", path, body, 403, header, uuid.NewString())
		f.outsider.call("POST", path, body, 404, header, uuid.NewString())
		still(t, id, 0)
		refs.loseResponse = true
		key := uuid.NewString()
		f.member.call("POST", path, body, 202, header, key)
		if done := decode[branch.ActionResult](t, f.member.call("POST", path, body, 200, header, key)); done.Branch.DeletedAt != nil || done.Action.Kind != "restore" {
			t.Fatalf("restore = %+v", done)
		}
	})
}

func TestBranchRestoreMigrationDisposable(t *testing.T) {
	f := newMergeFixture(t, "REFLINE_GITHUB_BRANCH_RESTORE_MIGRATION_TEST_DATABASE_URL")
	db, err := sql.Open("pgx", f.pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	remove := func(id uuid.UUID) {
		t.Helper()
		var name string
		if err := f.pool.QueryRow(f.ctx, "SELECT branch_name FROM branches WHERE id=$1", id).Scan(&name); err != nil {
			t.Fatal(err)
		}
		if result, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), headSHA, name); err != nil || result.Action.Status != "succeeded" {
			t.Fatalf("delete = %+v, %v", result, err)
		}
	}
	unmerged := f.branch(t)
	remove(unmerged)
	restored := f.branch(t)
	remove(restored)
	if result, _, err := f.service.Restore(f.ctx, f.member.id, restored, uuid.New(), headSHA); err != nil || result.Action.Status != "succeeded" {
		t.Fatalf("restore = %+v, %v", result, err)
	}
	merged := f.branch(t)
	f.open(t, merged)
	if result, err := f.merge(merged); err != nil || result.Action.Status != "succeeded" {
		t.Fatalf("merge = %+v, %v", result, err)
	}
	remove(merged)
	insert := func(id uuid.UUID, sha any) error {
		_, err := f.pool.Exec(f.ctx, `INSERT INTO branch_actions(id,workspace_id,branch_id,kind,status,expected_sha,idempotency_key,request_fingerprint,requested_by)
			SELECT uuidv7(),workspace_id,id,'restore','failed',$2,uuidv4(),sha256('x'),$3 FROM branches WHERE id=$1`, id, sha, f.member.id)
		return err
	}
	if err := insert(unmerged, nil); !violates(err, "23514", "branch_actions_target_check") {
		t.Fatal("a restore without a commit was stored", err)
	}

	if _, err := migrator.DownTo(f.ctx, 19); err != nil {
		t.Fatal("rollback", err)
	}
	f.pool.Reset()
	if f.count("SELECT count(*) FROM branch_actions WHERE branch_id=$1 AND kind='delete'", restored) != 1 || f.count("SELECT count(*) FROM branch_actions WHERE branch_id=$1", restored) != 1 ||
		f.count("SELECT count(*) FROM branches WHERE deleted_at IS NULL AND id=$1", restored) != 1 || f.count("SELECT count(*) FROM branches WHERE deleted_at IS NOT NULL") != 2 {
		t.Fatal("rollback must remove only the restore actions")
	}
	if err := insert(unmerged, headSHA); !violates(err, "23514", "branch_actions_kind_check") {
		t.Fatal("rollback must refuse the kind again", err)
	}
	if _, err := migrator.Up(f.ctx); err != nil {
		t.Fatal("reapply", err)
	}
	f.pool.Reset()
	if f.count("SELECT count(*) FROM branches WHERE id=$1 AND deleted_sha=$2", merged, headSHA) != 1 || f.count("SELECT count(*) FROM branches WHERE id=$1 AND deleted_sha IS NULL", unmerged) != 1 {
		t.Fatal("only the commit of a merged deletion is certain")
	}
	if _, err := f.pool.Exec(f.ctx, "UPDATE branches SET restoring=true WHERE id=$1", restored); err == nil {
		t.Fatal("only a deleted branch can be restoring")
	}
	// An older API deletes without a commit, so none may wait on a branch that exists.
	if _, err := f.pool.Exec(f.ctx, "UPDATE branches SET deleted_sha=$2 WHERE id=$1", restored, headSHA); err == nil {
		t.Fatal("a branch that exists kept a commit to restore")
	}
}
