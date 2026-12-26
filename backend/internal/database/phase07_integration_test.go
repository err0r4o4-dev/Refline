//go:build integration

package database

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/branch"
	"refline/backend/internal/repository"
	"refline/backend/internal/task"
)

const refSHA = "0123456789abcdef0123456789abcdef01234567"

type fixtureBranchRefs struct {
	mu           sync.Mutex
	refs         map[string]string
	calls        int
	loseResponse bool
	reject       bool
	limited      bool
	forbidden    bool // A rule refuses the name.
	// missingCommit refuses a new branch, because GitHub no longer has its commit.
	missingCommit bool
	contained     func() (bool, error) // Whether a branch that moved still has the restored commit. Nil means no.
	onLookup      func()
	onCreate      func()
}

func (p *fixtureBranchRefs) BranchRef(_ context.Context, _, owner, repo, name string) (string, error) {
	p.mu.Lock()
	callback := p.onLookup
	p.onLookup = nil
	sha := p.refs[owner+"/"+repo+"/"+name]
	p.mu.Unlock()
	if callback != nil {
		callback()
	}
	if name == "main" {
		return refSHA, nil
	}
	if sha == "" {
		return "", apperr.ProviderNotFound
	}
	return sha, nil
}

func (p *fixtureBranchRefs) Limited(string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.limited
}

func (p *fixtureBranchRefs) CreateBranchRef(_ context.Context, _, owner, repo, name, sha string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	if callback := p.onCreate; callback != nil {
		p.onCreate = nil
		callback()
	}
	if p.reject {
		p.reject = false
		return "", apperr.ProviderDenied
	}
	key := owner + "/" + repo + "/" + name
	if p.refs[key] != "" || p.missingCommit || p.forbidden {
		return "", apperr.ProviderRejected
	}
	p.refs[key] = sha
	if p.loseResponse {
		p.loseResponse = false
		return "", apperr.ProviderUnavailable
	}
	return sha, nil
}

func testBranchCreation(f fixture04, service *branch.CreationService, refs *fixtureBranchRefs, owner, viewer, member, outside client, item task.Task, repo, destination, external uuid.UUID) {
	f.t.Helper()
	path := "tasks/" + item.ID.String() + "/branches"
	makeInput := func(repository uuid.UUID, name, base string) string {
		return fmt.Sprintf(`{"repository_id":"%s","base_branch":"%s","branch_name":"%s"}`, repository, base, name)
	}
	key := uuid.NewString()
	var suggestionID uuid.UUID
	if err := f.pool.QueryRow(f.ctx, "SELECT id FROM branch_suggestions WHERE task_id=$1 AND repository_id=$2 AND branch_name='fix/001-login' LIMIT 1", item.ID, repo).Scan(&suggestionID); err != nil {
		f.t.Fatal("expected existing suggestion")
	}
	body := fmt.Sprintf(`{"repository_id":"%s","base_branch":"main","branch_name":"fix/001-login","suggestion_id":"%s"}`, repo, suggestionID)
	viewer.call("POST", path, body, 403, "Idempotency-Key", key)
	outside.call("POST", path, body, 404, "Idempotency-Key", key)
	owner.call("POST", path, makeInput(external, "fix/001-login", "main"), 404, "Idempotency-Key", key)
	owner.call("POST", path, makeInput(repo, "fix//invalid", "main"), 400, "Idempotency-Key", key)
	owner.call("POST", path, makeInput(repo, "fix/001-login", "missing"), 409, "Idempotency-Key", key)
	owner.call("POST", path, fmt.Sprintf(`{"repository_id":"%s","base_branch":"main","branch_name":"fix/001-mismatch","suggestion_id":"%s"}`, repo, suggestionID), 400, "Idempotency-Key", key)
	f.github.set(func() { f.github.repos[101].access[3] = repository.Pull })
	member.call("POST", path, body, 403, "Idempotency-Key", key)
	f.github.set(func() { f.github.repos[101].access[3] = repository.Push })
	refs.onLookup = func() { f.github.set(func() { f.github.repos[101].access[3] = repository.Pull }) }
	member.call("POST", path, body, 403, "Idempotency-Key", key)
	f.github.set(func() { f.github.repos[101].access[3] = repository.Push })
	refs.onLookup = func() {
		f.exec("UPDATE workspace_members SET removed_at=now() WHERE workspace_id=$1 AND user_id=$2", item.WorkspaceID, member.id)
	}
	member.call("POST", path, body, 404, "Idempotency-Key", key)
	f.exec("UPDATE workspace_members SET removed_at=NULL WHERE workspace_id=$1 AND user_id=$2", item.WorkspaceID, member.id)
	if refs.calls != 0 || f.count("SELECT count(*) FROM branches") != 0 {
		f.t.Fatal("denied branch request left an attempt")
	}
	accessCalls := func() (total int) {
		f.github.set(func() { total = f.github.listed + f.github.scanned + f.github.looked })
		return total
	}
	before := accessCalls()
	created := decode[branch.Operation](f.t, member.call("POST", path, body, 201, "Idempotency-Key", key))
	if calls := accessCalls() - before; calls != 6 {
		f.t.Fatalf("branch creation made %d access calls, want one lookup and one recheck of 3 calls each", calls)
	}
	if created.Status != "created" || created.RemoteSHA == nil || *created.RemoteSHA != refSHA || created.HTMLURL == nil {
		f.t.Fatal("created branch missing confirmed evidence")
	}
	replay := decode[branch.Operation](f.t, member.call("POST", path, body, 200, "Idempotency-Key", key))
	if replay.ID != created.ID || refs.calls != 1 {
		f.t.Fatal("replay repeated provider create")
	}
	member.call("POST", path, makeInput(repo, "fix/001-other", "main"), 409, "Idempotency-Key", key)
	member.call("POST", path, body, 409, "Idempotency-Key", uuid.NewString())
	outside.call("GET", "branches/"+created.ID.String(), "", 404)
	viewer.call("GET", "branches/"+created.ID.String(), "", 200)
	// The second repository is visible only to the owner. A lost response must stay unknown.
	refs.loseResponse = true
	unknownKey := uuid.NewString()
	lostBody := makeInput(destination, "fix/001-web", "main")
	lost := decode[branch.Operation](f.t, owner.call("POST", path, lostBody, 202, "Idempotency-Key", unknownKey))
	if lost.Status != "unknown" || lost.HTMLURL != nil || lost.RemoteSHA != nil {
		f.t.Fatal("lost response reported success")
	}
	member.call("GET", "branches/"+lost.ID.String(), "", 404)
	observed := decode[branch.Operation](f.t, owner.call("GET", "branches/"+lost.ID.String(), "", 200))
	if observed.Status != "unknown" || observed.ErrorCode == nil || *observed.ErrorCode != "ref_present_unconfirmed" || observed.HTMLURL != nil {
		f.t.Fatal("ref observation invented success")
	}
	owner.call("POST", path, lostBody, 202, "Idempotency-Key", unknownKey)
	delete(refs.refs, "acme/web/fix/001-web")
	observed = decode[branch.Operation](f.t, owner.call("GET", "branches/"+lost.ID.String(), "", 200))
	if observed.Status != "unknown" || observed.ErrorCode == nil || *observed.ErrorCode != "ref_absent_unconfirmed" {
		f.t.Fatal("absent ref observation incorrectly resolved outcome")
	}
	if refs.calls != 2 {
		f.t.Fatal("uncertain attempt was replayed")
	}
	if page := decode[repository.Page[branch.Operation]](f.t, member.call("GET", path, "", 200)); len(page.Items) != 1 {
		f.t.Fatal("linked branch list leaked a repository")
	}
	if page := decode[repository.Page[branch.Operation]](f.t, owner.call("GET", path, "", 200)); len(page.Items) != 2 {
		f.t.Fatal("multiple task branches missing")
	}
	// Simulate a restart after the attempt was durably claimed.
	f.exec("UPDATE branches SET status='pending',attempted_at=now()-interval '1 minute',error_code=NULL WHERE id=$1", lost.ID)
	observed = decode[branch.Operation](f.t, owner.call("GET", "branches/"+lost.ID.String(), "", 200))
	if observed.Status != "unknown" || refs.calls != 2 {
		f.t.Fatal("stale pending attempt was replayed")
	}
	var group sync.WaitGroup
	for range 5 {
		group.Add(1)
		go func() {
			defer group.Done()
			_, _, err := service.Create(f.ctx, owner.id, item.ID, uuid.New(), branch.CreateInput{RepositoryID: repo, BaseBranch: "main", BranchName: "fix/999-race"})
			if err != nil && !errors.Is(err, apperr.ErrForbidden) {
				var conflict *apperr.Conflict
				if !errors.As(err, &conflict) {
					f.t.Errorf("concurrent operation: %v", err)
				}
			}
		}()
	}
	group.Wait()
	if refs.calls != 3 || f.count("SELECT count(*) FROM branches WHERE branch_name='fix/999-race' AND status='created'") != 1 {
		f.t.Fatal("git-safe manual name outside the template was not created exactly once")
	}
	if f.count("SELECT count(*) FROM activity_logs WHERE resource_type='branch' AND outcome='success'") != 2 {
		f.t.Fatal("branch activity outcome mismatch")
	}
	refs.refs["acme/api/fix/001-existing"] = refSHA
	conflict := decode[branch.Operation](f.t, owner.call("POST", path, makeInput(repo, "fix/001-existing", "main"), 200, "Idempotency-Key", uuid.NewString()))
	if conflict.Status != "conflict" || conflict.HTMLURL != nil || refs.calls != 3 {
		f.t.Fatal("pre-existing ref incorrectly created")
	}
	// A limit that starts after the last access check must not use up the name.
	setLimited := func(limited bool) {
		refs.mu.Lock()
		defer refs.mu.Unlock()
		refs.limited = limited
	}
	setLimited(true)
	attempts, calls := f.count("SELECT count(*) FROM branches"), refs.calls
	limitedBody := makeInput(repo, "fix/001-limited", "main")
	owner.call("POST", path, limitedBody, 429, "Idempotency-Key", uuid.NewString())
	if f.count("SELECT count(*) FROM branches") != attempts || refs.calls != calls {
		f.t.Fatal("a limited request left an attempt")
	}
	setLimited(false)
	refs.reject = true
	failedKey := uuid.NewString()
	failedBody := makeInput(repo, "fix/001-rejected", "main")
	failed := decode[branch.Operation](f.t, owner.call("POST", path, failedBody, 200, "Idempotency-Key", failedKey))
	if failed.Status != "failed" || failed.HTMLURL != nil {
		f.t.Fatal("definitive refusal not recorded")
	}
	owner.call("POST", path, failedBody, 200, "Idempotency-Key", failedKey)
	if refs.calls != 4 {
		f.t.Fatal("failed request replayed")
	}
	workspacePath := "workspaces/" + item.WorkspaceID.String() + "/branches"
	page := decode[repository.Page[branch.Operation]](f.t, owner.call("GET", workspacePath+"?status=created&limit=1", "", 200))
	if len(page.Items) != 1 || page.NextCursor == nil {
		f.t.Fatal("branch pagination missing cursor")
	}
	page = decode[repository.Page[branch.Operation]](f.t, owner.call("GET", workspacePath+"?status=created&limit=1&cursor="+*page.NextCursor, "", 200))
	if len(page.Items) != 1 || page.NextCursor != nil {
		f.t.Fatal("second branch page incorrect")
	}
	activityPath := "workspaces/" + item.WorkspaceID.String() + "/activity?resource_type=branch"
	for _, event := range decode[repository.Page[struct{ Metadata map[string]string }]](f.t, member.call("GET", activityPath, "", 200)).Items {
		if event.Metadata["branch_name"] == "fix/001-web" {
			f.t.Fatal("activity leaked inaccessible target")
		}
	}
}

func assertRetainedBranches(t *testing.T, owner, member client, item task.Task) {
	path := "tasks/" + item.ID.String() + "/branches"
	member.call("GET", path, "", 404)
	if page := decode[repository.Page[branch.Operation]](t, owner.call("GET", path, "", 200)); len(page.Items) != 5 {
		t.Fatal("task move lost branch history")
	}
	if page := decode[repository.Page[struct{ ID uuid.UUID }]](t, member.call("GET", "workspaces/"+item.WorkspaceID.String()+"/activity?resource_type=branch", "", 200)); len(page.Items) != 0 {
		t.Fatal("activity leaked inaccessible primary repository")
	}
}
