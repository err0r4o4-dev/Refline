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
		result, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), headSHA, "")
		return result, err
	}
	discard := func(id uuid.UUID, confirm string) (branch.ActionResult, error) {
		result, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), headSHA, confirm)
		return result, err
	}
	attempts := func(id uuid.UUID) int {
		return f.count("SELECT count(*) FROM branch_actions WHERE branch_id=$1 AND kind='delete'", id)
	}
	// discarded checks that an unmerged branch was deleted once and is recorded as such.
	discarded := func(t *testing.T, id uuid.UUID, result branch.ActionResult, err error, deletes int) {
		t.Helper()
		if err != nil || result.Action.Status != "succeeded" || result.Branch.DeletedAt == nil || f.pulls.deletes != deletes || exists(id) {
			t.Fatalf("delete = %+v, %v with %d provider calls", result, err, f.pulls.deletes)
		}
		if f.events(id, "branch.deleted_unmerged") != 1 || f.events(id, "branch.deleted") != 0 {
			t.Fatal("expected one activity entry for an unmerged deletion")
		}
		if f.count("SELECT count(*) FROM branch_actions WHERE branch_id=$1 AND kind='delete' AND status='succeeded' AND pull_request_id IS NULL", id) != 1 {
			t.Fatal("an unmerged deletion must not name a pull request")
		}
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
		result, fresh, err := f.service.Delete(f.ctx, f.member.id, id, key, headSHA, "")
		if err != nil || !fresh || result.Action.Kind != "delete" || result.Action.Status != "succeeded" || result.Branch.DeletedAt == nil || result.Branch.HTMLURL != nil || exists(id) {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		again, fresh, err := f.service.Delete(f.ctx, f.member.id, id, key, headSHA, "")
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
		_, _, err = f.service.Open(f.ctx, f.member.id, id, uuid.New(), "Login", "Summary of changes")
		wantCode(t, err, "branch_not_ready")
	})

	kinds := map[string]func(*testing.T) uuid.UUID{"merged": merged, "unmerged": f.branch}
	t.Run("permissions", func(t *testing.T) {
		for kind, create := range kinds {
			t.Log(kind)
			id := create(t)
			attempt := func(actor uuid.UUID, want error) {
				t.Helper()
				if _, _, err := f.service.Delete(f.ctx, actor, id, uuid.New(), headSHA, name(id)); !errors.Is(err, want) {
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
		}
	})

	t.Run("refuses what could lose work", func(t *testing.T) {
		id := f.branch(t)
		_, err := remove(id)
		wantCode(t, err, "unmerged_commits")
		number := f.open(t, id).Branch.PullRequest.Number
		_, err = remove(id)
		wantCode(t, err, "branch_in_use")
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.Open = false })
		_, err = remove(id)
		wantCode(t, err, "unmerged_commits")
		kept(t, id)

		id = merged(t)
		if _, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), "main", ""); !errors.Is(err, apperr.ErrInvalid) {
			t.Fatal(err)
		}
		// Everything on the branch is merged, so only the head that the user saw is old.
		_, _, err = f.service.Delete(f.ctx, f.member.id, id, uuid.New(), refSHA, "")
		wantCode(t, err, "branch_changed")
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
		if attempts(id) != 0 {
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

	t.Run("deletes an empty branch", func(t *testing.T) {
		id := f.branch(t)
		f.pulls.ahead = 0
		result, err := remove(id)
		discarded(t, id, result, err, 1)
	})

	t.Run("requires the name to discard commits", func(t *testing.T) {
		for _, missingBase := range []bool{false, true} {
			id := f.branch(t)
			f.pulls.ahead, f.pulls.missingBase = 2, missingBase
			for _, confirm := range []string{"", "other", strings.ToUpper(name(id)), name(id) + " "} {
				_, err := discard(id, confirm)
				wantCode(t, err, "unmerged_commits")
			}
			kept(t, id)
			if attempts(id) != 0 {
				t.Fatal("a refused deletion left an attempt")
			}
			result, err := discard(id, name(id))
			discarded(t, id, result, err, 1)
		}
	})

	t.Run("an open pull request keeps the branch and a closed one does not", func(t *testing.T) {
		id := f.branch(t)
		number := f.open(t, id).Branch.PullRequest.Number
		for _, confirm := range []string{"", name(id)} {
			_, err := discard(id, confirm)
			wantCode(t, err, "branch_in_use")
		}
		kept(t, id)
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.Open = false })
		result, err := discard(id, name(id))
		discarded(t, id, result, err, 1)
	})

	// github adds a pull request that Refline has not heard of.
	github := func(id uuid.UUID, edit func(*repository.PullRequest)) {
		head := name(id)
		f.pulls.lock.Lock()
		defer f.pulls.lock.Unlock()
		edit(f.pulls.add(head, "main"))
	}
	t.Run("records a missed merge first", func(t *testing.T) {
		id := f.branch(t)
		github(id, func(pull *repository.PullRequest) {
			pull.Open, pull.Merged, pull.MergeSHA, pull.MergedAt = false, true, mergeSHA, time.Now()
		})
		result, err := remove(id)
		if err != nil || result.Action.Status != "succeeded" || result.Branch.PullRequest == nil || result.Branch.PullRequest.State != "merged" {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		if f.events(id, "branch.merged") != 1 || f.events(id, "branch.deleted") != 1 || f.events(id, "branch.deleted_unmerged") != 0 {
			t.Fatal("a missed merge was not recorded")
		}
	})

	t.Run("finds a missed merge behind a later closed pull request", func(t *testing.T) {
		for _, stored := range []bool{true, false} {
			id := f.branch(t)
			merge := func(pull *repository.PullRequest) {
				pull.Open, pull.Merged, pull.MergeSHA, pull.MergedAt = false, true, mergeSHA, time.Now()
			}
			if stored {
				f.pulls.change(f.open(t, id).Branch.PullRequest.Number, merge)
				f.exec("UPDATE pull_requests SET state='closed' WHERE branch_id=$1", id)
			} else {
				github(id, merge)
			}
			github(id, func(pull *repository.PullRequest) { pull.Open = false })
			setRef(id, refSHA)
			_, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), refSHA, name(id))
			wantCode(t, err, "branch_has_new_commits")
			kept(t, id)
			if f.pulls.mergedReads != 1 {
				t.Fatalf("one request searched %d times for a merge", f.pulls.mergedReads)
			}
			setRef(id, headSHA)
			if result, err := remove(id); err != nil || result.Action.Status != "succeeded" {
				t.Fatalf("delete = %+v, %v", result, err)
			}
			if f.events(id, "branch.merged") != 1 || f.events(id, "branch.deleted") != 1 || f.events(id, "branch.deleted_unmerged") != 0 {
				t.Fatal("a missed merge was not recorded")
			}
		}
	})

	t.Run("a missed open pull request keeps the branch", func(t *testing.T) {
		id := f.branch(t)
		github(id, func(*repository.PullRequest) {})
		_, err := discard(id, name(id))
		wantCode(t, err, "branch_in_use")
		kept(t, id)
	})

	t.Run("unreadable pull requests keep the branch", func(t *testing.T) {
		id := f.branch(t)
		f.pulls.denied = apperr.ProviderDenied
		_, err := discard(id, name(id))
		wantCode(t, err, "github_permission_required")
		kept(t, id)
	})

	t.Run("a later closed pull request does not hide a merge", func(t *testing.T) {
		id := merged(t)
		github(id, func(pull *repository.PullRequest) { pull.Open = false })
		f.exec(`INSERT INTO pull_requests(id,workspace_id,branch_id,repository_id,number,state,head_sha,provider_updated_at)
			SELECT uuidv7(),workspace_id,id,repository_id,$2,'closed',$3,now() FROM branches WHERE id=$1`, id, f.pulls.next, headSHA)
		setRef(id, refSHA)
		// The dialog and the card must show the merge that the server decides by, and the commits that it does not cover.
		if view := f.view(t, id); view.Branch.PullRequest.State != "merged" || view.HeadSHA != headSHA || view.Changes == nil || view.Changes.TotalCommits != 1 {
			t.Fatalf("view = %+v", view)
		}
		if single, err := f.creation.Get(f.ctx, f.viewer.id, id); err != nil || single.PullRequest.State != "merged" {
			t.Fatalf("branch = %+v, %v", single, err)
		}
		_, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), refSHA, name(id))
		wantCode(t, err, "branch_has_new_commits")
		kept(t, id)
		setRef(id, headSHA)
		if result, err := remove(id); err != nil || result.Action.Status != "succeeded" || f.events(id, "branch.deleted") != 1 {
			t.Fatalf("delete = %+v, %v", result, err)
		}
	})

	t.Run("a merged branch that is gone can be recorded after an old head was refused", func(t *testing.T) {
		id := merged(t)
		setRef(id, "")
		_, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), refSHA, "")
		wantCode(t, err, "branch_changed")
		if result, err := remove(id); err != nil || result.Action.Status != "succeeded" || f.pulls.deletes != 0 || f.events(id, "branch.deleted") != 1 {
			t.Fatalf("delete = %+v, %v", result, err)
		}
	})

	// store records a pull request that GitHub added last, as an earlier event reported it.
	store := func(id uuid.UUID, state string) {
		f.exec(`INSERT INTO pull_requests(id,workspace_id,branch_id,repository_id,number,state,head_sha,provider_updated_at)
			SELECT uuidv7(),workspace_id,id,repository_id,$2,$3,$4,now()-interval '1 hour' FROM branches WHERE id=$1`, id, f.pulls.next, state, refSHA)
	}
	t.Run("an older merge does not hide a newer open pull request", func(t *testing.T) {
		// The newer one is unknown, or was moved to another base and back, which sends no event.
		for _, known := range []bool{false, true} {
			id := merged(t)
			github(id, func(pull *repository.PullRequest) { pull.HeadSHA = refSHA })
			number := f.pulls.next
			if known {
				store(id, "closed")
			}
			setRef(id, refSHA)
			if view := f.view(t, id); view.Branch.PullRequest.Number != number || view.Branch.PullRequest.State != "open" || view.Mergeability != "clean" || view.HeadSHA != refSHA || view.Changes == nil {
				t.Fatalf("view with known=%t = %+v, %+v", known, view, view.Branch.PullRequest)
			}
			result, _, err := f.service.Merge(f.ctx, f.member.id, id, uuid.New(), "merge", refSHA, "Merge login", "Summary of changes")
			if err != nil || result.Action.Status != "succeeded" || result.Branch.PullRequest.Number != number || f.events(id, "branch.merged") != 2 {
				t.Fatalf("merge = %+v, %v", result, err)
			}
		}
	})

	t.Run("a deletion notices a newer open pull request behind a merge", func(t *testing.T) {
		id := merged(t)
		github(id, func(pull *repository.PullRequest) { pull.HeadSHA = refSHA })
		setRef(id, refSHA)
		_, err := remove(id)
		wantCode(t, err, "branch_in_use")
		kept(t, id)
	})

	t.Run("a deletion records a newer merge whose event was lost", func(t *testing.T) {
		for _, laterClosed := range []bool{false, true} {
			id := merged(t)
			github(id, func(pull *repository.PullRequest) {
				pull.Open, pull.Merged, pull.MergeSHA, pull.MergedAt, pull.HeadSHA = false, true, mergeSHA, time.Now(), refSHA
			})
			number := f.pulls.next
			if laterClosed {
				github(id, func(pull *repository.PullRequest) { pull.Open, pull.HeadSHA = false, refSHA })
			}
			setRef(id, refSHA)
			// The dialog still shows the first merge, so the user has not seen the commits of the second one.
			_, err := remove(id)
			wantCode(t, err, "branch_changed")
			kept(t, id)
			if single, err := f.creation.Get(f.ctx, f.viewer.id, id); err != nil || single.PullRequest.Number != number || single.PullRequest.HeadSHA != refSHA {
				t.Fatalf("branch = %+v, %v", single.PullRequest, err)
			}
			if result, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), refSHA, ""); err != nil || result.Action.Status != "succeeded" || f.events(id, "branch.merged") != 2 {
				t.Fatalf("delete = %+v, %v", result, err)
			}
		}
	})

	t.Run("the view follows the merge when a newer pull request is no longer open", func(t *testing.T) {
		for name, edit := range map[string]func(*repository.PullRequest){
			"closed":     func(pull *repository.PullRequest) { pull.Open = false },
			"other base": func(pull *repository.PullRequest) { pull.BaseBranch = "release" },
		} {
			for _, changes := range []bool{true, false} {
				id := merged(t)
				github(id, func(pull *repository.PullRequest) { pull.HeadSHA = refSHA })
				store(id, "open")
				setRef(id, refSHA)
				f.pulls.change(f.pulls.next, edit)
				view, err := f.service.View(f.ctx, f.viewer.id, id, changes)
				if err != nil || view.Branch.PullRequest.State != "merged" || view.HeadSHA != headSHA || view.Mergeability != "none" || (view.Changes != nil) != changes {
					t.Fatalf("%s with changes=%t = %+v, %v", name, changes, view, err)
				}
			}
		}
	})

	t.Run("a pull request that arrives during the request stops the deletion", func(t *testing.T) {
		store := func(id uuid.UUID, state string) {
			f.exec(`INSERT INTO pull_requests(id,workspace_id,branch_id,repository_id,number,state,head_sha,merged_at,provider_updated_at)
				SELECT uuidv7(),workspace_id,id,repository_id,(SELECT max(number)+100000 FROM pull_requests),$2,$3,CASE WHEN $2='merged' THEN now() END,now() FROM branches WHERE id=$1`, id, state, headSHA)
		}
		id := f.branch(t)
		f.pulls.onUse = func() { store(id, "open") }
		_, err := discard(id, name(id))
		wantCode(t, err, "branch_in_use")
		kept(t, id)
		id = f.branch(t)
		f.pulls.onUse = func() { store(id, "merged") }
		if _, err := discard(id, name(id)); !errors.Is(err, repository.ErrStateChanged) {
			t.Fatal(err)
		}
		kept(t, id)
	})

	t.Run("a moved head keeps the branch", func(t *testing.T) {
		id := f.branch(t)
		setRef(id, refSHA)
		_, err := discard(id, name(id))
		wantCode(t, err, "branch_changed")
		kept(t, id)
		for _, during := range []func(func()){
			func(move func()) { f.pulls.onUse = move },
			func(move func()) { f.pulls.fixtureBranchRefs.onLookup = move },
		} {
			id := f.branch(t)
			during(func() { setRef(id, refSHA) })
			result, err := discard(id, name(id))
			if err != nil || errorCode(result) != "failed:branch_changed" || f.events(id, "branch.delete_failed") != 1 {
				t.Fatalf("delete = %+v, %v", result, err)
			}
			kept(t, id)
		}
	})

	t.Run("an absent branch is recorded", func(t *testing.T) {
		id := f.branch(t)
		setRef(id, "")
		result, err := remove(id)
		discarded(t, id, result, err, 0)

		// It comes back before the deletion, and its commits were never compared.
		id = f.branch(t)
		setRef(id, "")
		f.pulls.onUse = func() { setRef(id, headSHA) }
		if result, err := remove(id); err != nil || errorCode(result) != "failed:branch_changed" {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		kept(t, id)
	})

	t.Run("a lost answer to an unmerged deletion is confirmed", func(t *testing.T) {
		id := f.branch(t)
		f.pulls.loseResponse = true
		key := uuid.New()
		attempt := func(confirm string) (branch.ActionResult, error) {
			result, _, err := f.service.Delete(f.ctx, f.member.id, id, key, headSHA, confirm)
			return result, err
		}
		if lost, err := attempt(name(id)); err != nil || errorCode(lost) != "unknown:github_outcome_unknown" || lost.Branch.DeletedAt != nil {
			t.Fatalf("lost = %+v, %v", lost, err)
		}
		_, err := attempt("other")
		wantCode(t, err, "idempotency_mismatch")
		result, err := attempt(name(id))
		discarded(t, id, result, err, 1)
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

	t.Run("a refused deletion names the protection of the branch", func(t *testing.T) {
		for name, test := range map[string]struct {
			reject    error
			protected bool
			unread    error
			want      string
		}{
			"protected":             {apperr.ProviderRejected, true, nil, "failed:branch_protected"},
			"not protected":         {apperr.ProviderRejected, false, nil, "failed:github_rejected"},
			"unreadable protection": {apperr.ProviderRejected, true, apperr.ProviderUnavailable, "failed:github_rejected"},
			"missing permission":    {apperr.ProviderDenied, true, nil, "failed:github_denied"},
		} {
			id := merged(t)
			f.pulls.reject, f.pulls.protected, f.pulls.protectedErr = test.reject, test.protected, test.unread
			if result, err := remove(id); err != nil || errorCode(result) != test.want || result.Branch.DeletedAt != nil || !exists(id) {
				t.Fatalf("%s = %+v, %v", name, result, err)
			}
		}
		// A rule can allow deletions, so only GitHub's refusal counts.
		id := merged(t)
		f.pulls.protected = true
		if result, err := remove(id); err != nil || result.Action.Status != "succeeded" {
			t.Fatalf("allowed by the rule = %+v, %v", result, err)
		}
	})

	t.Run("a branch says whether its task is archived", func(t *testing.T) {
		id := merged(t)
		check := func(want bool) {
			t.Helper()
			single, err := f.creation.Get(f.ctx, f.member.id, id)
			if err != nil || single.TaskArchived != want {
				t.Fatalf("branch = %+v, %v", single, err)
			}
			page, err := f.creation.ListTask(f.ctx, f.member.id, single.TaskID, 10, optionalID(uuid.Nil))
			if err != nil || len(page.Items) != 1 || page.Items[0].TaskArchived != want {
				t.Fatalf("list = %+v, %v", page, err)
			}
			if view := f.view(t, id); view.Branch.TaskArchived != want {
				t.Fatalf("view = %+v", view)
			}
		}
		check(false)
		f.exec("UPDATE tasks SET archived_at=now() WHERE id=(SELECT task_id FROM branches WHERE id=$1)", id)
		check(true)
		if _, err := remove(id); err == nil || !exists(id) {
			t.Fatal("a branch of an archived task was deleted")
		}
	})

	t.Run("a lost response is confirmed by reading GitHub", func(t *testing.T) {
		id := merged(t)
		f.pulls.loseResponse = true
		key := uuid.New()
		lost, _, err := f.service.Delete(f.ctx, f.member.id, id, key, headSHA, "")
		if err != nil || errorCode(lost) != "unknown:github_outcome_unknown" || lost.Branch.DeletedAt != nil {
			t.Fatalf("lost = %+v, %v", lost, err)
		}
		again, _, err := f.service.Delete(f.ctx, f.member.id, id, key, headSHA, "")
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
		for kind, create := range kinds {
			id := create(t)
			confirm, event := "", "branch.deleted"
			if kind == "unmerged" {
				confirm, event = name(id), "branch.deleted_unmerged"
			}
			f.pulls.onDelete = func() { time.Sleep(100 * time.Millisecond) }
			var group sync.WaitGroup
			results := make([]error, 4)
			for i := range results {
				group.Go(func() { _, results[i] = discard(id, confirm) })
			}
			group.Wait()
			succeeded := 0
			for _, err := range results {
				if err == nil {
					succeeded++
				} else if code := conflictCode(err); code != "action_in_progress" && code != "branch_not_ready" {
					t.Fatalf("%s race = %s", kind, code)
				}
			}
			if succeeded != 1 || f.pulls.deletes != 1 || f.events(id, event) != 1 {
				t.Fatalf("%s: %d deletions succeeded with %d provider calls", kind, succeeded, f.pulls.deletes)
			}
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
		id = f.branch(t)
		discardPath, confirmed := "branches/"+id.String()+"/delete", `{"head_sha":"`+headSHA+`","confirm_name":"`+name(id)+`"}`
		for _, invalid := range []string{`null`, `1`, `"x","force":"yes"`} {
			f.member.call("POST", discardPath, `{"head_sha":"`+headSHA+`","confirm_name":`+invalid+`}`, 400, header, uuid.NewString())
		}
		f.member.call("POST", discardPath, `{"confirm_name":"`+name(id)+`"}`, 400, header, uuid.NewString())
		f.member.call("POST", discardPath, body, 409, header, uuid.NewString())
		kept(t, id)
		f.member.call("POST", discardPath, confirmed, 200, header, uuid.NewString())
		merged(t)
		f.pulls.loseResponse = true
		key := uuid.NewString()
		f.member.call("POST", path, body, 202, header, key)
		if done := decode[branch.ActionResult](t, f.member.call("POST", path, body, 200, header, key)); done.Branch.DeletedAt == nil {
			t.Fatalf("delete = %+v", done)
		}
	})
}

func TestUnmergedDeletionMigrationDisposable(t *testing.T) {
	f := newMergeFixture(t, "REFLINE_GITHUB_UNMERGED_DELETION_TEST_DATABASE_URL")
	db, err := sql.Open("pgx", f.pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	insert := func(id uuid.UUID, kind string, sha, method any) error {
		_, err := f.pool.Exec(f.ctx, `INSERT INTO branch_actions(id,workspace_id,branch_id,kind,status,expected_sha,method,idempotency_key,request_fingerprint,requested_by)
			SELECT uuidv7(),workspace_id,id,$2,'succeeded',$3,$4,uuidv4(),sha256('x'),$5 FROM branches WHERE id=$1`, id, kind, sha, method, f.member.id)
		return err
	}
	check := func(t *testing.T, id uuid.UUID) {
		t.Helper()
		if err := insert(id, "delete", headSHA, nil); err != nil {
			t.Fatal("a deletion without a pull request was refused", err)
		}
		if err := insert(id, "delete", nil, nil); !violates(err, "23514", "branch_actions_target_check") {
			t.Fatal("a deletion without a commit was stored", err)
		}
		if err := insert(id, "merge", headSHA, "merge"); !violates(err, "23514", "branch_actions_target_check") {
			t.Fatal("a merge without a pull request was stored", err)
		}
	}
	id := f.branch(t)
	f.exec("UPDATE branches SET deleted_at=now() WHERE id=$1", id)
	check(t, id)
	other := f.branch(t)
	f.open(t, other)
	if result, err := f.merge(other); err != nil || result.Action.Status != "succeeded" {
		t.Fatalf("merge = %+v, %v", result, err)
	}
	f.exec(`INSERT INTO branch_actions(id,workspace_id,branch_id,pull_request_id,kind,status,expected_sha,idempotency_key,request_fingerprint,requested_by)
		SELECT uuidv7(),workspace_id,branch_id,id,'delete','failed',head_sha,uuidv4(),sha256('x'),$2 FROM pull_requests WHERE branch_id=$1`, other, f.member.id)

	if _, err := migrator.DownTo(f.ctx, 16); err != nil {
		t.Fatal("rollback", err)
	}
	f.pool.Reset()
	if f.count("SELECT count(*) FROM branch_actions WHERE branch_id=$1", id) != 0 || f.count("SELECT count(*) FROM branch_actions WHERE branch_id=$1", other) != 3 {
		t.Fatal("rollback must remove only deletions without a pull request")
	}
	if f.count("SELECT count(*) FROM branches WHERE id=$1 AND deleted_at IS NOT NULL", id) != 1 {
		t.Fatal("rollback must keep the deletion of the branch")
	}
	if err := insert(id, "delete", headSHA, nil); !violates(err, "23514", "branch_actions_check1") {
		t.Fatal("rollback must restore the old check under its name", err)
	}
	if _, err := migrator.Up(f.ctx); err != nil {
		t.Fatal("reapply", err)
	}
	f.pool.Reset()
	check(t, id)
}

func TestBranchNameReuseDisposable(t *testing.T) {
	f := newMergeFixture(t, "REFLINE_GITHUB_BRANCH_NAME_REUSE_TEST_DATABASE_URL")
	row := func(id uuid.UUID) (task uuid.UUID, name string) {
		t.Helper()
		if err := f.pool.QueryRow(f.ctx, "SELECT task_id, branch_name FROM branches WHERE id=$1", id).Scan(&task, &name); err != nil {
			t.Fatal(err)
		}
		return task, name
	}
	create := func(task uuid.UUID, name string) (branch.Operation, error) {
		result, _, err := f.creation.Create(f.ctx, f.member.id, task, uuid.New(), branch.CreateInput{RepositoryID: f.repo, BaseBranch: "main", BranchName: name})
		return result, err
	}
	discard := func(t *testing.T, id uuid.UUID) {
		t.Helper()
		_, name := row(id)
		if result, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), headSHA, name); err != nil || result.Branch.DeletedAt == nil {
			t.Fatalf("delete = %+v, %v", result, err)
		}
	}
	pulls := func(id uuid.UUID) int { return f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1", id) }

	t.Run("only a deleted branch releases its name", func(t *testing.T) {
		id := f.branch(t)
		task, name := row(id)
		_, err := create(task, name)
		wantCode(t, err, "branch_reserved")
		discard(t, id)
		var group sync.WaitGroup
		results := make([]error, 2)
		for i := range results {
			group.Go(func() {
				var made branch.Operation
				if made, results[i] = create(task, name); results[i] == nil && made.Status != "created" {
					results[i] = errors.New(made.Status)
				}
			})
		}
		group.Wait()
		if (results[0] == nil) == (results[1] == nil) {
			t.Fatalf("race = %v", results)
		}
		for _, err := range results {
			if err != nil {
				wantCode(t, err, "branch_reserved")
			}
		}
		if f.count("SELECT count(*) FROM branches WHERE branch_name=$1", name) != 2 {
			t.Fatal("the deleted branch must stay recorded")
		}
	})

	t.Run("two branches with one name keep their own pull requests", func(t *testing.T) {
		old := f.branch(t)
		task, name := row(old)
		number := f.open(t, old).Branch.PullRequest.Number
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.Open = false })
		discard(t, old)
		made, err := create(task, name)
		if err != nil || made.Status != "created" {
			t.Fatalf("create = %+v, %v", made, err)
		}
		// GitHub still lists the old pull request under this name.
		if view := f.view(t, made.ID); view.Branch.PullRequest != nil || view.HeadSHA != refSHA || pulls(made.ID) != 0 {
			t.Fatalf("view = %+v", view)
		}
		now := time.Now().UTC().Add(time.Minute)
		late := pullEvent{action: "closed", head: name, base: "main", state: "closed", sha: headSHA, number: number, installation: 11, repo: 101, headRepo: 101, created: now.Add(-time.Hour), updated: now, merged: true}
		f.deliver("pull_request", uuid.NewString(), late.body(), f.secret, 202)
		late.created = now
		f.deliver("pull_request", uuid.NewString(), late.body(), f.secret, 202)
		if pulls(old) != 1 || pulls(made.ID) != 0 || f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND state='closed'", old) != 1 {
			t.Fatal("a late event changed a branch")
		}
		// Someone reopens the old pull request on the new branch. It cannot be stored twice, so opening one is no success.
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.Open = true })
		if result, _, err := f.service.Open(f.ctx, f.member.id, made.ID, uuid.New(), "Login", "Summary of changes"); err != nil || errorCode(result) != "failed:branch_in_use" || result.Branch.PullRequest != nil {
			t.Fatalf("open = %+v, %v", result, err)
		}
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.Open = false })
		// The old branch adopts neither a reopened pull request nor one of the new branch.
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.Merged, pull.MergedAt, pull.MergeSHA = true, time.Now(), mergeSHA })
		f.pulls.lock.Lock()
		f.pulls.add(name, "main")
		f.pulls.lock.Unlock()
		if view := f.view(t, old); view.Branch.PullRequest.Number != number || view.Branch.PullRequest.State != "closed" || pulls(old) != 1 {
			t.Fatalf("view of the deleted branch = %+v", view)
		}
		if view := f.view(t, made.ID); view.Branch.PullRequest == nil || view.Branch.PullRequest.Number == number {
			t.Fatalf("view of the new branch = %+v", view)
		}
	})

	t.Run("rollback", func(t *testing.T) {
		db, err := sql.Open("pgx", f.pool.Config().ConnString())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
		if err != nil {
			t.Fatal(err)
		}
		before := f.count("SELECT count(*) FROM branches")
		if _, err := migrator.DownTo(f.ctx, 17); err == nil || !strings.Contains(err.Error(), "used again") {
			t.Fatal("a reused name must stop the rollback with a clear message", err)
		}
		if f.count("SELECT count(*) FROM branches") != before || f.count("SELECT count(*) FROM pg_indexes WHERE indexname='branches_active_name_idx'") != 1 {
			t.Fatal("a refused rollback changed the database")
		}
		f.exec("UPDATE branches SET branch_name=branch_name||'-old' WHERE deleted_at IS NOT NULL")
		if _, err := migrator.DownTo(f.ctx, 17); err != nil {
			t.Fatal("rollback", err)
		}
		if f.count("SELECT count(*) FROM pg_constraint WHERE conname='branches_repository_id_branch_name_key'") != 1 {
			t.Fatal("rollback must restore the constraint")
		}
		if _, err := migrator.Up(f.ctx); err != nil {
			t.Fatal("reapply", err)
		}
	})
}
