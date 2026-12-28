//go:build integration

package database

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/branch"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
	"refline/backend/internal/repository"
	"refline/backend/internal/workspace"
)

const (
	headSHA  = "1111111111111111111111111111111111111111"
	mergeSHA = "2222222222222222222222222222222222222222"
)

// fixturePullRequests behaves like GitHub for one repository. It answers for every token, because access is checked separately.
type fixturePullRequests struct {
	*fixtureBranchRefs
	lock         sync.Mutex
	pulls        map[int64]*repository.PullRequest
	next         int64
	ahead        int
	mergeable    *bool
	methods      []string
	creates      int
	merges       int
	loseResponse bool  // Apply the mutation, then lose the answer.
	reject       error // Refuse the mutation without applying it.
	denied       error // Refuse pull request reads.
	missingBase  bool
	onMerge      func()
	beforeRead   func()
	checks       repository.Checks
	checkedSHAs  []string
	slowChecks   bool // Answer only when the caller gives up.
	deletes      int
	used         bool  // Another open pull request uses the branch.
	useErr       error // Refuse to list open pull requests.
	onUse        func()
	onDelete     func()
	latestErr    error // Refuse to list the newest pull request.
	slowLatest   bool  // Answer that list only when the caller gives up.
	mergedReads  int
	protected         bool  // A GitHub rule covers the branch.
	protectedErr      error // Refuse to read that rule.
	compare           func(base string) (repository.Changes, error)
	lastBody          string
	lastCommitTitle   string
	lastCommitMessage string
}

func (p *fixturePullRequests) add(head, base string) *repository.PullRequest {
	p.next++
	pull := &repository.PullRequest{Number: p.next, Open: true, Mergeable: p.mergeable, HeadSHA: headSHA, HeadBranch: head, BaseBranch: base, HeadRepositoryID: 101, CreatedAt: time.Now(), UpdatedAt: time.Now(), Commits: p.ahead, Files: 1}
	p.pulls[p.next] = pull
	return pull
}

func (p *fixturePullRequests) change(number int64, edit func(*repository.PullRequest)) {
	p.lock.Lock()
	defer p.lock.Unlock()
	edit(p.pulls[number])
	p.pulls[number].UpdatedAt = time.Now()
}

func (p *fixturePullRequests) PullRequest(_ context.Context, _, _, _ string, number int64) (repository.PullRequest, error) {
	p.lock.Lock()
	hook := p.beforeRead
	p.beforeRead = nil
	p.lock.Unlock()
	if hook != nil {
		hook()
	}
	p.lock.Lock()
	defer p.lock.Unlock()
	if p.denied != nil {
		return repository.PullRequest{}, p.denied
	}
	pull := *p.pulls[number]
	pull.Mergeable = p.mergeable
	return pull, nil
}

func (p *fixturePullRequests) FindOpenPullRequest(_ context.Context, _, _, _, head, base string) (repository.PullRequest, error) {
	p.lock.Lock()
	defer p.lock.Unlock()
	if p.denied != nil {
		return repository.PullRequest{}, p.denied
	}
	for _, pull := range p.pulls {
		if pull.Open && pull.HeadBranch == head && pull.BaseBranch == base {
			return *pull, nil
		}
	}
	return repository.PullRequest{}, apperr.ProviderNotFound
}

func (p *fixturePullRequests) LatestPullRequest(ctx context.Context, _, _, _, head, base string) (repository.PullRequest, error) {
	p.lock.Lock()
	defer p.lock.Unlock()
	if p.slowLatest {
		<-ctx.Done()
	}
	if p.latestErr != nil {
		return repository.PullRequest{}, p.latestErr
	}
	if p.denied != nil {
		return repository.PullRequest{}, p.denied
	}
	var latest *repository.PullRequest
	for _, pull := range p.pulls {
		if pull.HeadBranch == head && pull.BaseBranch == base && (latest == nil || pull.Number > latest.Number) {
			latest = pull
		}
	}
	if latest == nil {
		return repository.PullRequest{}, apperr.ProviderNotFound
	}
	found := *latest
	found.Mergeable = p.mergeable
	return found, nil
}

func (p *fixturePullRequests) MergedPullRequest(_ context.Context, _, _, _, head, base string, since time.Time) (repository.PullRequest, error) {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.mergedReads++
	if p.denied != nil {
		return repository.PullRequest{}, p.denied
	}
	var newest *repository.PullRequest
	for _, pull := range p.pulls {
		if pull.Merged && pull.HeadBranch == head && pull.BaseBranch == base && !pull.CreatedAt.Before(since) && (newest == nil || pull.Number > newest.Number) {
			newest = pull
		}
	}
	if newest == nil {
		return repository.PullRequest{}, apperr.ProviderNotFound
	}
	return *newest, nil
}

func (p *fixturePullRequests) CreatePullRequest(_ context.Context, _, _, _, head, base, title, body string) (repository.PullRequest, error) {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.creates++
	p.lastBody = body
	if p.reject != nil {
		return repository.PullRequest{}, p.reject
	}
	pull := p.add(head, base)
	pull.Title = title
	if p.loseResponse {
		return repository.PullRequest{}, apperr.ProviderUnavailable
	}
	return *pull, nil
}

func (p *fixturePullRequests) MergePullRequest(_ context.Context, _, _, _ string, number int64, _, head, commitTitle, commitMessage string) (string, error) {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.merges++
	p.lastCommitTitle, p.lastCommitMessage = commitTitle, commitMessage
	if p.onMerge != nil {
		p.onMerge()
	}
	pull := p.pulls[number]
	if p.reject != nil {
		return "", p.reject
	}
	if !pull.Open {
		return "", apperr.ProviderBlocked
	}
	if pull.HeadSHA != head {
		return "", apperr.ProviderStale
	}
	pull.Open, pull.Merged, pull.MergeSHA, pull.MergedAt, pull.UpdatedAt = false, true, mergeSHA, time.Now(), time.Now()
	if p.loseResponse {
		return "", apperr.ProviderUnavailable
	}
	return mergeSHA, nil
}

func (p *fixturePullRequests) Compare(_ context.Context, _, _, _, base, _ string) (repository.Changes, error) {
	p.lock.Lock()
	defer p.lock.Unlock()
	if p.compare != nil && base != "" {
		return p.compare(base)
	}
	if p.missingBase {
		return repository.Changes{}, apperr.ProviderNotFound
	}
	changes := repository.Changes{Commits: []repository.Commit{}, Files: []repository.ChangedFile{}, TotalCommits: p.ahead}
	if p.ahead > 0 {
		changes.Commits = append(changes.Commits, repository.Commit{SHA: headSHA, Title: "Add login", Author: "owner"})
		changes.Files, changes.TotalFiles = append(changes.Files, repository.ChangedFile{Path: "login.go", Status: "added", Additions: 3}), 1
	}
	return changes, nil
}

func (p *fixturePullRequests) PullRequestChanges(ctx context.Context, _, _, _ string, _ int64) (repository.Changes, error) {
	return p.Compare(ctx, "", "", "", "", "")
}

func (p *fixturePullRequests) MergeMethods(context.Context, string, string, string) ([]string, error) {
	p.lock.Lock()
	defer p.lock.Unlock()
	return p.methods, nil
}

func (p *fixturePullRequests) BranchInUse(context.Context, string, string, string, string) (bool, error) {
	p.lock.Lock()
	defer p.lock.Unlock()
	if hook := p.onUse; hook != nil {
		p.onUse = nil
		hook()
	}
	return p.used, p.useErr
}

func (p *fixturePullRequests) ContainsCommit(_ context.Context, _, _, _, head, sha string) (bool, error) {
	if head == sha || p.contained == nil {
		return head == sha, nil
	}
	return p.contained()
}

func (p *fixturePullRequests) CommitExists(context.Context, string, string, string, string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.missingCommit, nil
}

func (p *fixturePullRequests) BranchProtected(context.Context, string, string, string, string) (bool, error) {
	p.lock.Lock()
	defer p.lock.Unlock()
	return p.protected, p.protectedErr
}

func (p *fixturePullRequests) DeleteBranchRef(_ context.Context, _, owner, repo, name string) error {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.deletes++
	if p.onDelete != nil {
		p.onDelete()
	}
	if p.reject != nil {
		return p.reject
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.refs, owner+"/"+repo+"/"+name)
	if p.loseResponse {
		return apperr.ProviderUnavailable
	}
	return nil
}

func (p *fixturePullRequests) Checks(ctx context.Context, _, _, _, sha string) repository.Checks {
	p.lock.Lock()
	p.checkedSHAs = append(p.checkedSHAs, sha)
	slow, checks := p.slowChecks, p.checks
	p.lock.Unlock()
	if slow {
		<-ctx.Done()
		return repository.Checks{State: "unavailable", Items: []repository.Check{}}
	}
	return checks
}

type mergeFixture struct {
	fixture04
	pulls                           *fixturePullRequests
	service                         *branch.MergeService
	creation                        *branch.CreationService
	repositories                    *repository.Service
	owner, member, viewer, outsider client
	space, repo                     uuid.UUID
	tasks                           int
}

func newMergeFixture(t *testing.T, env string) *mergeFixture {
	t.Helper()
	m := newManagementFixture(t, env, time.Hour)
	f := &mergeFixture{fixture04: m.f, repositories: m.repositories}
	m.github.set(func() { m.github.repos[101].access[4] = repository.Pull })
	f.owner, f.member, f.viewer, f.outsider = f.login("owner"), f.login("admin"), f.login("viewer"), f.login("outsider")
	space := decode[workspace.Workspace](t, f.owner.call("POST", "workspaces", `{"name":"Merge","slug":"merge"}`, 201))
	f.space = space.ID
	f.exec("INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,'member'),($1,$3,'viewer')", space.ID, f.member.id, f.viewer.id)
	f.repo = decode[repository.Repository](t, f.owner.call("POST", "workspaces/"+space.ID.String()+"/repositories", `{"github_repo_id":"101","github_installation_id":"11"}`, 201)).ID
	f.pulls = &fixturePullRequests{fixtureBranchRefs: &fixtureBranchRefs{refs: map[string]string{}}, pulls: map[int64]*repository.PullRequest{}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	f.service = branch.NewMergeService(f.pool, m.repositories, f.pulls, logger)
	f.creation = branch.NewCreationService(f.pool, m.repositories, f.pulls, logger)
	f.service.WithSharedLimit(middleware.NewSharedLimit(f.pool)).Register(f.router.(chi.Router), auth.NewHandler(f.auth, false, logger).Require)
	return f
}

// branch resets the provider's behavior and stores a created branch with its own task.
func (f *mergeFixture) branch(t *testing.T) uuid.UUID {
	t.Helper()
	f.t = t
	clean := true
	p := f.pulls
	p.lock.Lock()
	p.ahead, p.mergeable, p.methods, p.creates, p.merges, p.loseResponse, p.reject, p.denied, p.onMerge, p.beforeRead = 1, &clean, []string{"merge", "squash"}, 0, 0, false, nil, nil, nil, nil
	p.missingBase, p.deletes, p.used, p.useErr, p.onUse, p.onDelete = false, 0, false, nil, nil, nil
	p.latestErr, p.slowLatest, p.mergedReads = nil, false, 0
	p.protected, p.protectedErr, p.compare = false, nil, nil
	p.lastBody, p.lastCommitTitle, p.lastCommitMessage = "", "", ""
	p.checks, p.checkedSHAs, p.slowChecks = repository.Checks{State: "passed", Total: 1, Items: []repository.Check{{Name: "build", State: "passed"}}}, nil, false
	p.lock.Unlock()
	f.tasks++
	task, id, name := newID(t), newID(t), fmt.Sprintf("feature/%03d-login", f.tasks)
	f.exec(`INSERT INTO tasks(id,workspace_id,repository_id,task_number,title,priority,position,created_by) VALUES($1,$2,$3,$4,'Login','high',$4,$5)`, task, f.space, f.repo, f.tasks, f.owner.id)
	f.exec(`INSERT INTO branches(id,workspace_id,task_id,repository_id,base_branch,base_sha,branch_name,idempotency_key,request_fingerprint,status,remote_sha,created_by)
		VALUES($1,$2,$3,$4,'main',$5,$6,$7,sha256('x'),'created',$5,$8)`, id, f.space, task, f.repo, refSHA, name, uuid.New(), f.owner.id)
	p.mu.Lock()
	p.refs["acme/api/"+name] = headSHA
	p.mu.Unlock()
	return id
}

func (f *mergeFixture) open(t *testing.T, id uuid.UUID) branch.ActionResult {
	t.Helper()
	result, fresh, err := f.service.Open(f.ctx, f.member.id, id, uuid.New(), "REF-001 Login", "Task: REF-001\n\nSummary of changes")
	if err != nil || !fresh || result.Action.Status != "succeeded" || result.Branch.PullRequest == nil || result.Branch.PullRequest.State != "open" {
		t.Fatalf("open = %+v, %v", result, err)
	}
	return result
}

func (f *mergeFixture) merge(id uuid.UUID) (branch.ActionResult, error) {
	result, _, err := f.service.Merge(f.ctx, f.member.id, id, uuid.New(), "merge", headSHA, "REF-001 Login (#1)", "Task: REF-001\n\nSummary of changes")
	return result, err
}

func (f *mergeFixture) view(t *testing.T, id uuid.UUID) branch.MergeView {
	t.Helper()
	view, err := f.service.View(f.ctx, f.viewer.id, id, true)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func (f *mergeFixture) events(id uuid.UUID, action string) int {
	return f.count("SELECT count(*) FROM activity_logs WHERE resource_id=$1 AND action=$2", id, action)
}

func (f *mergeFixture) age(id uuid.UUID, seconds int) {
	f.exec("UPDATE branch_actions SET attempted_at=now()-make_interval(secs=>$2) WHERE branch_id=$1 AND status IN ('pending','unknown')", id, seconds)
}

func conflictCode(err error) string {
	var conflict *apperr.Conflict
	if errors.As(err, &conflict) {
		return conflict.Code
	}
	return fmt.Sprint(err)
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if got := conflictCode(err); got != code {
		t.Fatalf("error = %s, want %s", got, code)
	}
}

func errorCode(result branch.ActionResult) string {
	if result.Action.ErrorCode == nil {
		return result.Action.Status
	}
	return result.Action.Status + ":" + *result.Action.ErrorCode
}

func TestMergeServiceDisposable(t *testing.T) {
	f := newMergeFixture(t, "REFLINE_GITHUB_MERGE_TEST_DATABASE_URL")

	t.Run("opens, shows and merges", func(t *testing.T) {
		id := f.branch(t)
		before := f.view(t, id)
		if before.Branch.PullRequest != nil || before.Mergeability != "none" || before.HeadSHA != headSHA || before.Changes == nil || before.Changes.TotalCommits != 1 {
			t.Fatalf("view before = %+v", before)
		}
		f.open(t, id)
		view := f.view(t, id)
		if view.Mergeability != "clean" || view.HeadSHA != headSHA || strings.Join(view.Methods, ",") != "merge,squash" || len(view.Changes.Files) != 1 || view.Branch.PullRequest.HTMLURL != fmt.Sprintf("https://github.com/acme/api/pull/%d", view.Branch.PullRequest.Number) || view.PullRequestTitle == nil || *view.PullRequestTitle != "REF-001 Login" {
			t.Fatalf("view = %+v", view)
		}
		if f.pulls.lastBody != "Task: REF-001\n\nSummary of changes" {
			t.Fatalf("lastBody = %q", f.pulls.lastBody)
		}
		if quick, err := f.service.View(f.ctx, f.viewer.id, id, false); err != nil || quick.Changes != nil || quick.Mergeability != "clean" {
			t.Fatalf("quick view = %+v, %v", quick, err)
		}
		result, err := f.merge(id)
		if err != nil || result.Action.Status != "succeeded" || result.Branch.PullRequest.State != "merged" || result.Branch.PullRequest.MergedBy == nil || *result.Branch.PullRequest.MergedBy != f.member.id {
			t.Fatalf("merge = %+v, %v", result, err)
		}
		if f.pulls.lastCommitTitle != "REF-001 Login (#1)" || f.pulls.lastCommitMessage != "Task: REF-001\n\nSummary of changes" {
			t.Fatalf("merge message = %q / %q", f.pulls.lastCommitTitle, f.pulls.lastCommitMessage)
		}
		if f.pulls.merges != 1 || f.events(id, "branch.pr_opened") != 1 || f.events(id, "branch.merged") != 1 {
			t.Fatal("expected one merge call and one activity entry for each step")
		}
		_, err = f.merge(id)
		wantCode(t, err, "pull_request_not_open")
		single, err := f.creation.Get(f.ctx, f.viewer.id, id)
		if err != nil || single.PullRequest == nil || single.PullRequest.State != "merged" {
			t.Fatalf("branch = %+v, %v", single, err)
		}
		page, err := f.creation.ListTask(f.ctx, f.viewer.id, single.TaskID, 10, optionalID(uuid.Nil))
		if err != nil || len(page.Items) != 1 || page.Items[0].PullRequest == nil || page.Items[0].PullRequest.State != "merged" {
			t.Fatalf("branch list = %+v, %v", page, err)
		}
	})

	t.Run("lists the newest branch first across pages", func(t *testing.T) {
		oldest := f.branch(t)
		first, err := f.creation.Get(f.ctx, f.viewer.id, oldest)
		if err != nil {
			t.Fatal(err)
		}
		want := []uuid.UUID{newID(t), newID(t)}
		for i, id := range want {
			f.exec(`INSERT INTO branches(id,workspace_id,task_id,repository_id,base_branch,base_sha,branch_name,idempotency_key,request_fingerprint,status,remote_sha,created_by)
				VALUES($1,$2,$3,$4,'main',$5,$6,$7,sha256('x'),'created',$5,$8)`, id, f.space, first.TaskID, f.repo, refSHA, fmt.Sprintf("%s-%d", first.BranchName, i), uuid.New(), f.owner.id)
		}
		slices.Reverse(want)
		want = append(want, oldest)
		var got []uuid.UUID
		after := uuid.Nil
		for range want {
			page, err := f.creation.ListTask(f.ctx, f.viewer.id, first.TaskID, 1, optionalID(after))
			if err != nil || len(page.Items) != 1 {
				t.Fatalf("page after %v = %+v, %v", got, page, err)
			}
			got = append(got, page.Items[0].ID)
			if page.NextCursor == nil {
				break
			}
			after = uuid.MustParse(*page.NextCursor)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("branches = %v, want %v", got, want)
		}
		page, err := f.creation.List(f.ctx, f.viewer.id, sqlc.ListBranchOperationsParams{WorkspaceID: f.space, PageLimit: 3})
		if err != nil || len(page.Items) != 3 || page.Items[0].ID != want[0] || page.Items[2].ID != oldest {
			t.Fatalf("workspace branches = %+v, %v", page, err)
		}
	})

	t.Run("permissions", func(t *testing.T) {
		id := f.branch(t)
		attempt := func(actor uuid.UUID, want error) {
			t.Helper()
			if _, _, err := f.service.Open(f.ctx, actor, id, uuid.New(), "Login", "Summary of changes"); !errors.Is(err, want) {
				t.Fatalf("open = %v, want %v", err, want)
			}
			if _, _, err := f.service.Merge(f.ctx, actor, id, uuid.New(), "merge", headSHA, "Merge login", "Summary of changes"); !errors.Is(err, want) {
				t.Fatalf("merge = %v, want %v", err, want)
			}
		}
		attempt(f.viewer.id, apperr.ErrForbidden)
		attempt(f.outsider.id, apperr.ErrNotFound)
		if _, err := f.service.View(f.ctx, f.outsider.id, id, true); !errors.Is(err, apperr.ErrNotFound) {
			t.Fatal(err)
		}
		access := func(permission repository.Permission) {
			f.github.set(func() { f.github.repos[101].access[2] = permission })
		}
		access(repository.Pull)
		attempt(f.member.id, apperr.ErrForbidden)
		access(repository.Push)
		f.pulls.fixtureBranchRefs.onLookup = func() { access(repository.Pull) }
		if _, _, err := f.service.Open(f.ctx, f.member.id, id, uuid.New(), "Login", "Summary of changes"); !errors.Is(err, apperr.ErrForbidden) {
			t.Fatal("push access revoked during the request", err)
		}
		access(repository.Push)
		if f.pulls.creates != 0 || f.count("SELECT count(*) FROM branch_actions WHERE branch_id=$1", id) != 0 {
			t.Fatal("a denied request left an attempt")
		}
		f.open(t, id)
		f.pulls.beforeRead = func() { access(repository.Pull) }
		if _, err := f.merge(id); !errors.Is(err, apperr.ErrForbidden) {
			t.Fatal("push access revoked before the merge", err)
		}
		access(repository.Push)
		f.pulls.beforeRead = func() {
			f.exec("UPDATE workspace_members SET removed_at=now() WHERE workspace_id=$1 AND user_id=$2", f.space, f.member.id)
		}
		if _, err := f.merge(id); !errors.Is(err, apperr.ErrNotFound) {
			t.Fatal("member removed before the merge", err)
		}
		f.exec("UPDATE workspace_members SET removed_at=NULL WHERE workspace_id=$1 AND user_id=$2", f.space, f.member.id)
		if f.pulls.merges != 0 {
			t.Fatal("a denied merge reached GitHub")
		}
	})

	t.Run("a branch without commits has nothing to merge", func(t *testing.T) {
		id := f.branch(t)
		f.pulls.ahead = 0
		_, _, err := f.service.Open(f.ctx, f.member.id, id, uuid.New(), "Login", "Summary of changes")
		wantCode(t, err, "nothing_to_merge")
		if view := f.view(t, id); f.pulls.creates != 0 || view.Changes.TotalCommits != 0 {
			t.Fatalf("creates = %d, view = %+v", f.pulls.creates, view)
		}
	})

	t.Run("adopts a pull request opened on GitHub", func(t *testing.T) {
		id := f.branch(t)
		f.pulls.add(fmt.Sprintf("feature/%03d-login", f.tasks), "main")
		if f.open(t, id); f.pulls.creates != 0 {
			t.Fatal("a duplicate was requested")
		}
		_, _, err := f.service.Open(f.ctx, f.member.id, id, uuid.New(), "Login", "Summary of changes")
		wantCode(t, err, "pull_request_exists")
	})

	t.Run("reopens after a pull request was closed on GitHub", func(t *testing.T) {
		id := f.branch(t)
		number := f.open(t, id).Branch.PullRequest.Number
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.Open = false })
		_, err := f.merge(id)
		wantCode(t, err, "pull_request_not_open")
		if again := f.open(t, id); again.Branch.PullRequest.Number == number {
			t.Fatal("the closed pull request was reused")
		}
	})

	t.Run("a pull request moved to another base is not merged", func(t *testing.T) {
		id := f.branch(t)
		number := f.open(t, id).Branch.PullRequest.Number
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.BaseBranch = "release" })
		_, err := f.merge(id)
		wantCode(t, err, "pull_request_not_open")
		if f.pulls.merges != 0 {
			t.Fatal("merged into an unreviewed base")
		}
		f.pulls.missingBase = true
		if view := f.view(t, id); view.Mergeability != "retargeted" || view.Changes != nil || view.Branch.PullRequest.Number != number {
			t.Fatalf("moved pull request = %+v", view)
		}
		f.pulls.missingBase = false
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.BaseBranch = "main" })
		if view := f.view(t, id); view.Mergeability != "clean" || view.Branch.PullRequest.State != "open" {
			t.Fatalf("moved back = %+v", view)
		}
	})

	t.Run("a base changed just before the merge is not merged", func(t *testing.T) {
		id := f.branch(t)
		number := f.open(t, id).Branch.PullRequest.Number
		f.pulls.beforeRead = func() {
			f.pulls.beforeRead = func() {
				f.pulls.change(number, func(pull *repository.PullRequest) { pull.BaseBranch = "release" })
			}
		}
		_, err := f.merge(id)
		wantCode(t, err, "pull_request_not_open")
		if f.pulls.merges != 0 {
			t.Fatal("merged into an unreviewed base")
		}
	})

	t.Run("a deleted base branch can still be shown", func(t *testing.T) {
		id := f.branch(t)
		f.pulls.missingBase = true
		if view := f.view(t, id); view.Mergeability != "base_missing" || view.Changes != nil {
			t.Fatalf("view = %+v", view)
		}
		_, _, err := f.service.Open(f.ctx, f.member.id, id, uuid.New(), "Login", "Summary of changes")
		wantCode(t, err, "base_branch_unavailable")
	})

	t.Run("finds a merge of a pull request that was closed and reopened", func(t *testing.T) {
		id := f.branch(t)
		number := f.open(t, id).Branch.PullRequest.Number
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.Open = false })
		if view := f.view(t, id); view.Branch.PullRequest.State != "closed" {
			t.Fatalf("view = %+v", view)
		}
		f.pulls.change(number, func(pull *repository.PullRequest) {
			pull.Merged, pull.MergeSHA, pull.MergedAt = true, mergeSHA, time.Now()
		})
		if view := f.view(t, id); view.Branch.PullRequest.State != "merged" || f.events(id, "branch.merged") != 1 {
			t.Fatalf("view = %+v", view)
		}
	})

	t.Run("refuses before calling GitHub", func(t *testing.T) {
		id := f.branch(t)
		_, err := f.merge(id)
		wantCode(t, err, "pull_request_not_open")
		number := f.open(t, id).Branch.PullRequest.Number
		no := false
		f.pulls.mergeable = &no
		_, err = f.merge(id)
		wantCode(t, err, "merge_conflict")
		if view := f.view(t, id); view.Mergeability != "conflict" {
			t.Fatal(view.Mergeability)
		}
		f.pulls.mergeable = nil
		_, err = f.merge(id)
		wantCode(t, err, "mergeability_unknown")
		if view := f.view(t, id); view.Mergeability != "checking" {
			t.Fatal(view.Mergeability)
		}
		yes := true
		f.pulls.mergeable = &yes
		_, _, err = f.service.Merge(f.ctx, f.member.id, id, uuid.New(), "rebase", headSHA, "", "")
		wantCode(t, err, "merge_method_not_allowed")
		if _, _, err = f.service.Merge(f.ctx, f.member.id, id, uuid.New(), "rebase", headSHA, "Title", "Body"); !errors.Is(err, apperr.ErrInvalid) {
			t.Fatal("rebase with commit message must be rejected", err)
		}
		if _, _, err = f.service.Merge(f.ctx, f.member.id, id, uuid.New(), "merge", headSHA, "", "Body"); !errors.Is(err, apperr.ErrInvalid) {
			t.Fatal("merge without commit title must be rejected", err)
		}
		if _, _, err = f.service.Merge(f.ctx, f.member.id, id, uuid.New(), "merge", headSHA, "Title", "   "); !errors.Is(err, apperr.ErrInvalid) {
			t.Fatal("merge without commit message must be rejected", err)
		}
		if _, _, err = f.service.Merge(f.ctx, f.member.id, id, uuid.New(), "octopus", headSHA, "Title", "Body"); !errors.Is(err, apperr.ErrInvalid) {
			t.Fatal(err)
		}
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.HeadSHA = refSHA })
		_, err = f.merge(id)
		wantCode(t, err, "head_changed")
		f.exec("UPDATE tasks SET archived_at=now() WHERE id=(SELECT task_id FROM branches WHERE id=$1)", id)
		_, _, err = f.service.Merge(f.ctx, f.member.id, id, uuid.New(), "merge", refSHA, "Merge login", "Summary of changes")
		wantCode(t, err, "branch_context_changed")
		if f.pulls.merges != 0 {
			t.Fatal("a refused merge reached GitHub")
		}
		for _, title := range []string{"", "  ", "a\nb", strings.Repeat("a", 257)} {
			if _, _, err := f.service.Open(f.ctx, f.member.id, id, uuid.New(), title, "Summary"); !errors.Is(err, apperr.ErrInvalid) {
				t.Fatalf("title %q = %v", title, err)
			}
		}
		for _, body := range []string{"", "   ", "a\x00b", strings.Repeat("a", 4001)} {
			if _, _, err := f.service.Open(f.ctx, f.member.id, id, uuid.New(), "Login", body); !errors.Is(err, apperr.ErrInvalid) {
				t.Fatalf("body %q = %v", body, err)
			}
		}
	})

	t.Run("records GitHub refusals and allows another attempt", func(t *testing.T) {
		id := f.branch(t)
		f.pulls.reject = apperr.ProviderDenied
		if result, _, err := f.service.Open(f.ctx, f.member.id, id, uuid.New(), "Login", "Summary of changes"); err != nil || errorCode(result) != "failed:github_denied" {
			t.Fatalf("open = %+v, %v", result, err)
		}
		f.pulls.reject = nil
		f.open(t, id)
		for fault, want := range map[apperr.Provider]string{apperr.ProviderBlocked: "merge_blocked", apperr.ProviderStale: "head_changed", apperr.ProviderDenied: "github_denied", apperr.ProviderRejected: "github_rejected"} {
			f.pulls.reject = fault
			if result, err := f.merge(id); err != nil || errorCode(result) != "failed:"+want {
				t.Fatalf("%s = %+v, %v", fault, result, err)
			}
		}
		if f.events(id, "branch.merge_failed") != 4 {
			t.Fatal("refusals were not recorded")
		}
		f.pulls.reject = nil
		if result, err := f.merge(id); err != nil || result.Action.Status != "succeeded" {
			t.Fatalf("merge = %+v, %v", result, err)
		}
	})

	t.Run("a lost merge response is confirmed by reading GitHub", func(t *testing.T) {
		id := f.branch(t)
		number := f.open(t, id).Branch.PullRequest.Number
		f.pulls.loseResponse = true
		result, err := f.merge(id)
		if err != nil || errorCode(result) != "unknown:github_outcome_unknown" || result.Branch.PullRequest.State != "open" {
			t.Fatalf("lost = %+v, %v", result, err)
		}
		// Someone who does not use this workspace merged it, so no member is named.
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.MergedBy = 999 })
		view := f.view(t, id)
		if view.Action.Status != "succeeded" || view.Branch.PullRequest.State != "merged" || view.Branch.PullRequest.MergedBy != nil {
			t.Fatalf("view = %+v", view)
		}
		f.view(t, id)
		if f.pulls.merges != 1 || f.events(id, "branch.merged") != 1 {
			t.Fatal("the merge was repeated or recorded twice")
		}
	})

	t.Run("a lost open response is confirmed by reading GitHub", func(t *testing.T) {
		id := f.branch(t)
		f.pulls.loseResponse = true
		if result, _, err := f.service.Open(f.ctx, f.member.id, id, uuid.New(), "Login", "Summary of changes"); err != nil || result.Action.Status != "unknown" {
			t.Fatalf("lost = %+v, %v", result, err)
		}
		if view := f.view(t, id); view.Action.Status != "succeeded" || view.Branch.PullRequest == nil || f.pulls.creates != 1 {
			t.Fatalf("view = %+v", view)
		}
	})

	t.Run("an attempt that was not applied can be repeated after a minute", func(t *testing.T) {
		id := f.branch(t)
		f.open(t, id)
		f.pulls.reject = apperr.ProviderUnavailable
		if result, err := f.merge(id); err != nil || result.Action.Status != "unknown" {
			t.Fatalf("merge = %+v, %v", result, err)
		}
		f.pulls.reject = nil
		f.age(id, 50)
		if view := f.view(t, id); view.Action.Status != "unknown" {
			t.Fatalf("too early: %+v", view.Action)
		}
		_, err := f.merge(id)
		wantCode(t, err, "action_in_progress")
		f.age(id, 61)
		if view := f.view(t, id); view.Action.Status != "failed" || *view.Action.ErrorCode != "not_applied" {
			t.Fatalf("view = %+v", view.Action)
		}
		if result, err := f.merge(id); err != nil || result.Action.Status != "succeeded" {
			t.Fatalf("retry = %+v, %v", result, err)
		}
	})

	t.Run("replays and races", func(t *testing.T) {
		id := f.branch(t)
		f.open(t, id)
		key := uuid.New()
		first, fresh, err := f.service.Merge(f.ctx, f.member.id, id, key, "merge", headSHA, "Merge login", "Summary of changes")
		if err != nil || !fresh {
			t.Fatal(err)
		}
		again, fresh, err := f.service.Merge(f.ctx, f.member.id, id, key, "merge", headSHA, "Merge login", "Summary of changes")
		if err != nil || fresh || again.Action.ID != first.Action.ID || f.pulls.merges != 1 {
			t.Fatalf("replay = %+v, %v", again, err)
		}
		_, _, err = f.service.Merge(f.ctx, f.member.id, id, key, "squash", headSHA, "Merge login", "Summary of changes")
		wantCode(t, err, "idempotency_mismatch")
		_, _, err = f.service.Merge(f.ctx, f.member.id, id, key, "merge", headSHA, "Merge login", "Different message")
		wantCode(t, err, "idempotency_mismatch")
		if _, _, err = f.service.Merge(f.ctx, f.owner.id, id, key, "merge", headSHA, "Merge login", "Summary of changes"); !errors.Is(err, apperr.ErrNotFound) {
			t.Fatal("another user's key", err)
		}

		id = f.branch(t)
		f.open(t, id)
		f.pulls.onMerge = func() { time.Sleep(100 * time.Millisecond) }
		var group sync.WaitGroup
		results := make([]error, 4)
		for i := range results {
			group.Go(func() { _, results[i] = f.merge(id) })
		}
		group.Wait()
		succeeded := 0
		for _, err := range results {
			if err == nil {
				succeeded++
			} else if code := conflictCode(err); code != "action_in_progress" && code != "pull_request_not_open" {
				t.Fatalf("race = %s", code)
			}
		}
		if succeeded != 1 || f.pulls.merges != 1 || f.events(id, "branch.merged") != 1 {
			t.Fatalf("%d merges succeeded with %d provider calls", succeeded, f.pulls.merges)
		}
	})

	t.Run("explains a missing App permission", func(t *testing.T) {
		id := f.branch(t)
		f.open(t, id)
		f.pulls.denied = apperr.ProviderDenied
		_, err := f.service.View(f.ctx, f.member.id, id, true)
		wantCode(t, err, "github_permission_required")
		if item, err := f.creation.Get(f.ctx, f.member.id, id); err != nil || item.PullRequest == nil {
			t.Fatal("the branch itself must stay readable", err)
		}
	})

	t.Run("reports CI for the reviewed head only", func(t *testing.T) {
		id := f.branch(t)
		if view := f.view(t, id); view.Checks != nil {
			t.Fatal("CI was reported without a pull request")
		}
		number := f.open(t, id).Branch.PullRequest.Number
		if quick, err := f.service.View(f.ctx, f.viewer.id, id, false); err != nil || quick.Checks != nil {
			t.Fatal("polling must not read CI", err)
		}
		if len(f.pulls.checkedSHAs) != 0 {
			t.Fatalf("unneeded CI reads: %v", f.pulls.checkedSHAs)
		}
		f.pulls.checks.State = "failed"
		view := f.view(t, id)
		if view.Checks == nil || view.Checks.State != "failed" || len(f.pulls.checkedSHAs) != 1 || f.pulls.checkedSHAs[0] != view.HeadSHA {
			t.Fatalf("checks = %+v for %v", view.Checks, f.pulls.checkedSHAs)
		}
		f.pulls.change(number, func(pull *repository.PullRequest) { pull.BaseBranch = "release" })
		if view := f.view(t, id); view.Mergeability != "retargeted" || view.Checks != nil || len(f.pulls.checkedSHAs) != 1 {
			t.Fatalf("retargeted = %s, %+v", view.Mergeability, view.Checks)
		}
	})

	t.Run("CI never blocks the view or the merge", func(t *testing.T) {
		for _, state := range []string{"failed", "unavailable"} {
			id := f.branch(t)
			f.open(t, id)
			f.pulls.checks.State = state
			f.view(t, id)
			if result, err := f.merge(id); err != nil || result.Action.Status != "succeeded" {
				t.Fatalf("merge with %s CI = %+v, %v", state, result, err)
			}
			if quick, err := f.service.View(f.ctx, f.viewer.id, id, false); err != nil || quick.Checks != nil {
				t.Fatal("polling must not read CI after the merge", err)
			}
			view := f.view(t, id)
			if view.Checks == nil || view.Checks.State != state || view.HeadSHA != headSHA || f.pulls.checkedSHAs[len(f.pulls.checkedSHAs)-1] != mergeSHA {
				t.Fatalf("CI after the merge = %+v for %v", view.Checks, f.pulls.checkedSHAs)
			}
		}
		id := f.branch(t)
		f.open(t, id)
		f.pulls.slowChecks = true
		started := time.Now()
		view := f.view(t, id)
		if view.Changes == nil || len(view.Methods) != 2 || view.Checks == nil || view.Checks.State != "unavailable" || time.Since(started) > 8*time.Second {
			t.Fatalf("slow CI = %+v after %s", view, time.Since(started))
		}
	})

	t.Run("a merge stays visible when newer pull requests cannot be read", func(t *testing.T) {
		id := f.branch(t)
		f.open(t, id)
		if result, err := f.merge(id); err != nil || result.Action.Status != "succeeded" {
			t.Fatalf("merge = %+v, %v", result, err)
		}
		visible := func(reason string) {
			t.Helper()
			started := time.Now()
			view, err := f.service.View(f.ctx, f.viewer.id, id, true)
			if err != nil || view.Branch.PullRequest.State != "merged" || view.Checks == nil || view.Checks.State != "passed" || time.Since(started) > 6*time.Second {
				t.Fatalf("%s = %+v, %v after %s", reason, view, err, time.Since(started))
			}
		}
		f.pulls.latestErr = apperr.ProviderUnavailable
		visible("unavailable")
		f.pulls.slowLatest = true
		visible("slow")
		f.pulls.slowLatest = false
		// An answer at the last moment must still be recorded.
		late := f.branch(t)
		f.open(t, late)
		if result, err := f.merge(late); err != nil || result.Action.Status != "succeeded" {
			t.Fatalf("merge = %+v, %v", result, err)
		}
		f.pulls.lock.Lock()
		var head string
		for _, pull := range f.pulls.pulls {
			if pull.Number == f.pulls.next {
				head = pull.HeadBranch
			}
		}
		newer := f.pulls.add(head, "main").Number
		f.pulls.slowLatest = true
		f.pulls.lock.Unlock()
		if view, err := f.service.View(f.ctx, f.viewer.id, late, true); err != nil || view.Branch.PullRequest.Number != newer || view.Branch.PullRequest.State != "open" {
			t.Fatalf("late answer = %+v, %v", view, err)
		}
		f.pulls.slowLatest = false
		// The client has to react to these.
		for _, fault := range []error{apperr.ProviderRateLimited, auth.ErrGitHubAuthorization} {
			f.pulls.latestErr = fault
			if _, err := f.service.View(f.ctx, f.viewer.id, id, true); !errors.Is(err, fault) {
				t.Fatalf("view = %v, want %v", err, fault)
			}
		}
		// Without a merge, an unread pull request must not look like none.
		id = f.branch(t)
		f.pulls.latestErr = apperr.ProviderUnavailable
		if _, err := f.service.View(f.ctx, f.viewer.id, id, true); !errors.Is(err, apperr.ProviderUnavailable) {
			t.Fatal(err)
		}
	})

	const nextSHA, otherSHA = "3333333333333333333333333333333333333333", "4444444444444444444444444444444444444444"
	listed := func(shas ...string) repository.Changes {
		changes := repository.Changes{Commits: []repository.Commit{}, Files: []repository.ChangedFile{{Path: "login.go", Status: "modified"}}, TotalCommits: len(shas), TotalFiles: 1}
		for _, sha := range shas {
			changes.Commits = append(changes.Commits, repository.Commit{SHA: sha, Title: "Work", Author: "owner"})
		}
		return changes
	}
	// pushed merges a branch and then moves it on GitHub. The comparisons are with the base and with the merged head.
	pushed := func(t *testing.T, withBase, withMerged repository.Changes) (uuid.UUID, string) {
		t.Helper()
		id := f.branch(t)
		name := f.open(t, id).Branch.BranchName
		if result, err := f.merge(id); err != nil || result.Action.Status != "succeeded" {
			t.Fatalf("merge = %+v, %v", result, err)
		}
		f.pulls.mu.Lock()
		f.pulls.refs["acme/api/"+name] = nextSHA
		f.pulls.mu.Unlock()
		f.pulls.compare = func(base string) (repository.Changes, error) {
			if base == headSHA {
				return withMerged, nil
			}
			return withBase, nil
		}
		return id, name
	}
	shas := func(changes *repository.Changes) string {
		if changes == nil {
			return "none"
		}
		found := []string{fmt.Sprint(changes.TotalCommits)}
		for _, commit := range changes.Commits {
			found = append(found, commit.SHA[:1])
		}
		return strings.Join(found, " ")
	}

	t.Run("a merged branch with new commits is merged again", func(t *testing.T) {
		// After a squash the base lacks the merged commits too, but they are not new.
		id, _ := pushed(t, listed(headSHA, nextSHA), listed(nextSHA))
		view := f.view(t, id)
		if shas(view.Changes) != "1 3" || len(view.Changes.Files) != 1 || view.Branch.PullRequest.State != "merged" || view.Mergeability != "none" || view.HeadSHA != headSHA || view.Checks == nil {
			t.Fatalf("view = %+v, commits %s", view, shas(view.Changes))
		}
		if quick, err := f.service.View(f.ctx, f.viewer.id, id, false); err != nil || quick.Changes != nil {
			t.Fatal("polling must not read commits", err)
		}
		first := view.Branch.PullRequest.Number
		second := f.open(t, id).Branch.PullRequest.Number
		if second == first {
			t.Fatal("the merged pull request was used again")
		}
		f.pulls.change(second, func(pull *repository.PullRequest) { pull.HeadSHA = nextSHA })
		if view := f.view(t, id); view.Mergeability != "clean" || view.HeadSHA != nextSHA || view.Branch.PullRequest.Number != second {
			t.Fatalf("second view = %+v", view)
		}
		result, _, err := f.service.Merge(f.ctx, f.member.id, id, uuid.New(), "merge", nextSHA, "Merge login again", "Summary of new commits")
		if err != nil || result.Action.Status != "succeeded" || result.Branch.PullRequest.Number != second || result.Branch.PullRequest.State != "merged" {
			t.Fatalf("second merge = %+v, %v", result, err)
		}
		if view := f.view(t, id); view.Changes != nil || view.HeadSHA != nextSHA {
			t.Fatalf("after the second merge = %+v", view)
		}
		if f.events(id, "branch.pr_opened") != 2 || f.events(id, "branch.merged") != 2 {
			t.Fatal("expected activity for both pull requests")
		}
	})

	t.Run("counts only commits that were never merged", func(t *testing.T) {
		long := listed(headSHA)
		long.TotalCommits = 150
		for _, test := range []struct {
			name                 string
			withBase, withMerged repository.Changes
			want                 string
		}{
			{"the base was merged into the branch", listed(nextSHA), listed(otherSHA, nextSHA), "1 3"},
			{"the branch was moved to the base", listed(), listed(otherSHA), "none"},
			{"the branch was moved back", listed(headSHA), listed(), "none"},
			{"a list is incomplete", long, listed(otherSHA, nextSHA), "2 4 3"},
		} {
			id, _ := pushed(t, test.withBase, test.withMerged)
			if got := shas(f.view(t, id).Changes); got != test.want {
				t.Errorf("%s = %s, want %s", test.name, got, test.want)
			}
		}
	})

	t.Run("a merge stays visible when new commits cannot be read", func(t *testing.T) {
		id, name := pushed(t, listed(nextSHA), listed(nextSHA))
		visible := func(reason, want string) {
			t.Helper()
			view := f.view(t, id)
			if view.Branch.PullRequest.State != "merged" || view.Checks == nil || shas(view.Changes) != want {
				t.Fatalf("%s = %+v, commits %s", reason, view, shas(view.Changes))
			}
		}
		// GitHub can have removed the merged head after a forced push.
		f.pulls.compare = func(base string) (repository.Changes, error) {
			if base == headSHA {
				return repository.Changes{}, apperr.ProviderNotFound
			}
			return listed(nextSHA), nil
		}
		visible("unknown merged head", "1 3")
		for _, fault := range []error{apperr.ProviderNotFound, apperr.ProviderUnavailable, apperr.ProviderDenied, apperr.ProviderRejected} {
			f.pulls.compare = func(string) (repository.Changes, error) { return repository.Changes{}, fault }
			visible(fault.Error(), "none")
		}
		// The client has to react to these.
		for _, fault := range []error{apperr.ProviderRateLimited, auth.ErrGitHubAuthorization} {
			f.pulls.compare = func(string) (repository.Changes, error) { return repository.Changes{}, fault }
			if _, err := f.service.View(f.ctx, f.viewer.id, id, true); !errors.Is(err, fault) {
				t.Fatalf("view = %v, want %v", err, fault)
			}
		}
		f.pulls.mu.Lock()
		delete(f.pulls.refs, "acme/api/"+name)
		f.pulls.mu.Unlock()
		visible("deleted on GitHub", "none")
	})

	t.Run("HTTP", func(t *testing.T) {
		id := f.branch(t)
		f.owner.t, f.member.t, f.viewer.t, f.outsider.t = t, t, t, t
		base := "branches/" + id.String()
		opening := `{"title":"REF-001 Login","body":"Task: REF-001\n\nSummary of changes"}`
		merging := `{"method":"merge","head_sha":"` + headSHA + `","commit_title":"REF-001 Login (#1)","commit_message":"Task: REF-001\n\nSummary of changes"}`
		const header = "Idempotency-Key"

		for _, key := range []string{"", "not-a-uuid", uuid.Nil.String(), strings.ToUpper("0a9b8c7d-0000-4000-8000-00000000000a")} {
			f.member.call("POST", base+"/pull-request", opening, 400, header, key)
			f.member.call("POST", base+"/merge", merging, 400, header, key)
		}
		for _, body := range []string{``, `{}`, `null`, `[]`, `{"title":null}`, `{"title":7}`, `{"title":"a"}`, `{"title":"a","body":" "}`, `{"title":"a","body":"b","draft":"yes"}`, `{"Title":"a","body":"b"}`, `{"title":"  ","body":"b"}`, `{"title":"a\nb","body":"b"}`, `{"title":"` + strings.Repeat("a", 257) + `","body":"b"}`, `{"title":"a","body":"` + strings.Repeat("a", 4001) + `"}`} {
			f.owner.call("POST", base+"/pull-request", body, 400, header, uuid.NewString())
		}
		for _, body := range []string{`{}`, `{"method":"merge"}`, `{"method":"merge","head_sha":"` + headSHA + `"}`, `{"method":"merge","head_sha":"` + headSHA + `","commit_title":"Title"}`, `{"method":"merge","head_sha":"` + headSHA + `","commit_title":" ","commit_message":"Msg"}`, `{"method":"rebase","head_sha":"` + headSHA + `","commit_title":"Title"}`, `{"method":"rebase","head_sha":"` + headSHA + `","commit_message":"Msg"}`, `{"method":"rebase","head_sha":"` + headSHA + `","commit_title":""}`, `{"method":"merge","head_sha":"main","commit_title":"Title","commit_message":"Msg"}`, `{"method":"fast","head_sha":"` + headSHA + `","commit_title":"Title","commit_message":"Msg"}`, `{"method":"merge","head_sha":"` + headSHA + `","commit_title":"Title","commit_message":"Msg","force":"yes"}`} {
			f.owner.call("POST", base+"/merge", body, 400, header, uuid.NewString())
		}
		f.member.call("GET", base+"/merge?changes=maybe", "", 400)
		f.member.call("GET", "branches/not-an-id/merge", "", 400)
		f.member.call("POST", base+"/pull-request", opening, 403, header, uuid.NewString(), "X-CSRF-Token", "")
		f.member.call("POST", base+"/merge", merging, 403, header, uuid.NewString(), "X-CSRF-Token", "")
		f.viewer.call("POST", base+"/pull-request", opening, 403, header, uuid.NewString())
		f.outsider.call("GET", base+"/merge", "", 404)
		if f.pulls.creates+f.pulls.merges != 0 {
			t.Fatal("a rejected request reached GitHub")
		}

		key := uuid.NewString()
		opened := decode[branch.ActionResult](t, f.member.call("POST", base+"/pull-request", opening, 201, header, key))
		if replay := decode[branch.ActionResult](t, f.member.call("POST", base+"/pull-request", opening, 200, header, key)); replay.Action.ID != opened.Action.ID {
			t.Fatal("replay returned another action")
		}
		if view := decode[branch.MergeView](t, f.viewer.call("GET", base+"/merge", "", 200)); view.Changes == nil || view.Mergeability != "clean" {
			t.Fatalf("view = %+v", view)
		}
		if view := decode[branch.MergeView](t, f.viewer.call("GET", base+"/merge?changes=false", "", 200)); view.Changes != nil {
			t.Fatal("changes=false returned changes")
		}
		f.pulls.loseResponse = true
		if lost := decode[branch.ActionResult](t, f.member.call("POST", base+"/merge", merging, 202, header, uuid.NewString())); lost.Action.Status != "unknown" {
			t.Fatalf("lost merge = %+v", lost)
		}
		if f.count("SELECT coalesce(sum(request_count),0)::int FROM request_rate_limits WHERE scope='branch_merge' AND subject=$1", f.member.id) == 0 {
			t.Fatal("changes must count toward the limit shared by API instances")
		}
		status := 0
		for range 31 {
			status = f.member.send("POST", base+"/merge", `{}`, header, uuid.NewString()).Code
		}
		if status != 429 {
			t.Fatalf("31st change in a minute = %d", status)
		}
	})
}
