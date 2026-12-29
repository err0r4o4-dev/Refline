//go:build integration

package database

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"refline/backend/internal/ai"
	"refline/backend/internal/branch"
	"refline/backend/internal/task"
)

type fixtureNamingProvider struct{ calls atomic.Int32 }

type throttledNamingProvider struct{}

func (throttledNamingProvider) Suggest(context.Context, ai.Input) (string, error) {
	return "", &ai.RateLimitError{RetryAt: time.Now().Add(time.Minute)}
}

func (p *fixtureNamingProvider) Suggest(_ context.Context, input ai.Input) (string, error) {
	switch p.calls.Add(1) {
	case 2:
		return "invalid/branch", nil
	case 3:
		return "", ai.ErrUnknown
	default:
		// Like the real provider, propose another name once the task has used the first one.
		name := fmt.Sprintf("fix/%03d-login", input.TaskNumber)
		if slices.Contains(input.AvoidNames, name) {
			name = fmt.Sprintf("fix/%03d-session-timeout", input.TaskNumber)
		}
		return name, nil
	}
}

type recordingNamingProvider struct {
	mu      sync.Mutex
	inputs  []ai.Input
	replies []string
}

func (p *recordingNamingProvider) Suggest(_ context.Context, input ai.Input) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	copied := input
	copied.AvoidNames = append([]string(nil), input.AvoidNames...)
	p.inputs = append(p.inputs, copied)
	idx := len(p.inputs) - 1
	if idx < len(p.replies) {
		return p.replies[idx], nil
	}
	return fmt.Sprintf("fix/%03d-alt-%d", input.TaskNumber, idx+1), nil
}

type quotaNamingProvider struct{ calls atomic.Int32 }

func (p *quotaNamingProvider) Suggest(_ context.Context, input ai.Input) (string, error) {
	return fmt.Sprintf("fix/%03d-quota-%d", input.TaskNumber, p.calls.Add(1)), nil
}

func testSharedAIQuota(f fixture04, access branch.RepositoryAccess, logger *slog.Logger, owner, outside client, item, other task.Task, repo, otherRepo uuid.UUID) {
	f.t.Helper()
	provider := &quotaNamingProvider{}
	first := branch.NewService(f.pool, access, provider, "LLM-Model", 100, logger).WithGlobalLimit(5)
	second := branch.NewService(f.pool, access, provider, "LLM-Model", 100, logger).WithGlobalLimit(5)
	input := branch.Input{RepositoryID: repo, BaseBranch: "main", Type: "fix"}
	otherInput := branch.Input{RepositoryID: otherRepo, BaseBranch: "main", Type: "fix"}
	if _, err := first.Suggest(f.ctx, owner.id, item.ID, input); !errors.Is(err, branch.ErrQuota) {
		f.t.Fatal("recent uncertain request must block duplicate task requests")
	}
	// Simulate elapsed recovery time without resetting the daily usage record.
	f.exec("UPDATE ai_requests SET started_at=now()-interval '3 minutes', status='reserved', completed_at=NULL WHERE task_id=$1 AND status='unknown'", item.ID)
	var group sync.WaitGroup
	var successes, limited atomic.Int32
	for i, service := range []*branch.Service{first, second} {
		actor := []uuid.UUID{owner.id, outside.id}[i]
		taskID := []uuid.UUID{item.ID, other.ID}[i]
		request := []branch.Input{input, otherInput}[i]
		group.Go(func() {
			_, err := service.Suggest(f.ctx, actor, taskID, request)
			switch {
			case err == nil:
				successes.Add(1)
			case errors.Is(err, branch.ErrQuota):
				limited.Add(1)
			default:
				f.t.Errorf("unexpected shared quota result: %v", err)
			}
		})
	}
	group.Wait()
	if successes.Load() != 1 || limited.Load() != 1 || provider.calls.Load() != 1 {
		f.t.Fatal("separate services exceeded the shared quota")
	}
	if _, err := second.Suggest(f.ctx, outside.id, other.ID, otherInput); !errors.Is(err, branch.ErrQuota) {
		f.t.Fatal("completed request must still consume the shared daily quota")
	}
	if f.count("SELECT count(*) FROM ai_requests WHERE task_id=$1 AND status='unknown'", item.ID) != 1 {
		f.t.Fatal("expired reservation must be reconciled without refunding usage")
	}
	throttled := branch.NewService(f.pool, access, throttledNamingProvider{}, "LLM-Model", 100, logger).WithGlobalLimit(20)
	if _, err := throttled.Suggest(f.ctx, outside.id, other.ID, otherInput); !errors.Is(err, ai.ErrRateLimited) {
		f.t.Fatal("provider throttling must surface to the caller")
	}
	next := branch.NewService(f.pool, access, provider, "LLM-Model", 100, logger).WithGlobalLimit(20)
	if _, err := next.Suggest(f.ctx, owner.id, item.ID, input); !errors.Is(err, branch.ErrQuota) || provider.calls.Load() != 1 {
		f.t.Fatal("another instance must respect the persisted provider cooldown")
	}
	testTaskScopedAvoidNamesAndDuplicateRetry(f, access, outside, other, otherRepo)
}

func testBranchSuggestions(f fixture04, service *branch.Service, owner, viewer, member, outside client, item task.Task, repo, external uuid.UUID) {
	f.t.Helper()
	path := "tasks/" + item.ID.String() + "/branch-suggestions"
	body := fmt.Sprintf(`{"repository_id":"%s","base_branch":"main","type":"fix"}`, repo)
	viewer.call("POST", path, body, 403)
	outside.call("POST", path, body, 404)
	owner.call("POST", path, fmt.Sprintf(`{"repository_id":"%s","base_branch":"main"}`, external), 404)
	owner.call("POST", path, fmt.Sprintf(`{"repository_id":"%s","base_branch":"main","type":""}`, repo), 400)
	owner.call("POST", path, fmt.Sprintf(`{"repository_id":"%s","base_branch":"main","exclude_names":null}`, repo), 400)
	owner.call("POST", path, fmt.Sprintf(`{"repository_id":"%s","base_branch":"main","exclude_names":["Bad Name"]}`, repo), 400)
	owner.call("POST", path, fmt.Sprintf(`{"repository_id":"%s","base_branch":"main","exclude_names":["fix/001-a","fix/001-a"]}`, repo), 400)
	f.exec("UPDATE workspaces SET branch_template='invalid' WHERE id=$1", item.WorkspaceID)
	owner.call("POST", path, body, 409)
	f.exec("UPDATE workspaces SET branch_template='{type}/{task_number}-{slug}' WHERE id=$1", item.WorkspaceID)
	if f.count("SELECT count(*) FROM ai_requests") != 0 {
		f.t.Fatal("unauthorized suggestions consumed quota")
	}
	result := decode[branch.Suggestion](f.t, member.call("POST", path, body, 201))
	if result.BranchName != "fix/001-login" || result.RepositoryID != repo || result.TaskID != item.ID {
		f.t.Fatal("incorrect suggestion")
	}
	owner.call("POST", path, body, 502)
	owner.call("POST", path, body, 502)
	if f.count("SELECT count(*) FROM ai_requests WHERE status='unknown'") != 1 {
		f.t.Fatal("unknown usage not retained")
	}
	var group sync.WaitGroup
	var successes, quota atomic.Int32
	for range 6 {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := service.Suggest(f.ctx, owner.id, item.ID, branch.Input{RepositoryID: repo, BaseBranch: "main", Type: "fix"})
			if err == nil {
				successes.Add(1)
			} else if errors.Is(err, branch.ErrQuota) {
				quota.Add(1)
			} else {
				f.t.Errorf("unexpected suggestion error: %v", err)
			}
		}()
	}
	group.Wait()
	if successes.Load() != 1 || quota.Load() != 5 || f.count("SELECT count(*) FROM ai_requests") != 4 || f.count("SELECT count(*) FROM branch_suggestions") != 2 {
		f.t.Fatal("concurrent suggestions exceeded quota or were not persisted")
	}
}

func testTaskScopedAvoidNamesAndDuplicateRetry(f fixture04, access branch.RepositoryAccess, owner client, item task.Task, repo uuid.UUID) {
	f.t.Helper()
	// Seed a prior AI suggestion and a deleted branch on this task, plus an active branch on a different task in the same repo.
	f.exec(`INSERT INTO branch_suggestions (id, workspace_id, task_id, repository_id, base_branch, branch_name, model, created_by)
		VALUES ($1,$2,$3,$4,'main','fix/001-prior-suggestion','LLM-Model',$5)`,
		uuid.Must(uuid.NewV7()), item.WorkspaceID, item.ID, repo, owner.id)
	f.exec(`INSERT INTO branches (id, workspace_id, task_id, repository_id, base_branch, base_sha, remote_sha, branch_name, idempotency_key, request_fingerprint, status, created_by, deleted_at)
		VALUES ($1,$2,$3,$4,'main','0123456789abcdef0123456789abcdef01234567','0123456789abcdef0123456789abcdef01234567','fix/001-deleted-branch',$5,decode('0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20','hex'),'created',$6,now())`,
		uuid.Must(uuid.NewV7()), item.WorkspaceID, item.ID, repo, uuid.Must(uuid.NewV7()), owner.id)
	otherTask := decode[task.Task](f.t, owner.call("POST", "workspaces/"+item.WorkspaceID.String()+"/tasks", fmt.Sprintf(`{"repository_id":"%s","title":"Other task","task_type":"fix"}`, repo), 201))
	f.exec(`INSERT INTO branches (id, workspace_id, task_id, repository_id, base_branch, base_sha, remote_sha, branch_name, idempotency_key, request_fingerprint, status, created_by)
		VALUES ($1,$2,$3,$4,'main','0123456789abcdef0123456789abcdef01234567','0123456789abcdef0123456789abcdef01234567','fix/002-other-task-only',$5,decode('1102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20','hex'),'created',$6)`,
		uuid.Must(uuid.NewV7()), item.WorkspaceID, otherTask.ID, repo, uuid.Must(uuid.NewV7()), owner.id)

	// 1) Duplicate on first attempt retries once and succeeds with a fresh name.
	provider := &recordingNamingProvider{replies: []string{"fix/001-prior-suggestion", "fix/001-fresh-retry"}}
	svc := branch.NewService(f.pool, access, provider, "LLM-Model", 100, slog.New(slog.DiscardHandler))
	res, err := svc.Suggest(f.ctx, owner.id, item.ID, branch.Input{
		RepositoryID: repo,
		BaseBranch:   "main",
		Type:         "fix",
		ExcludeNames: []string{"fix/001-manual-draft"},
	})
	if err != nil || res.BranchName != "fix/REF-001.2-fresh-retry" {
		f.t.Fatalf("expected retry to recover with fresh name, got %q err=%v", res.BranchName, err)
	}
	if len(provider.inputs) != 2 || provider.inputs[0].Retry || !provider.inputs[1].Retry {
		f.t.Fatalf("expected exactly 1 duplicate retry, got %d calls", len(provider.inputs))
	}
	firstAvoid := provider.inputs[0].AvoidNames
	for _, want := range []string{"fix/001-manual-draft", "fix/001-prior-suggestion", "fix/001-deleted-branch"} {
		found := false
		for _, got := range firstAvoid {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			f.t.Fatalf("expected %q in avoid_names %v", want, firstAvoid)
		}
	}
	for _, got := range firstAvoid {
		if got == "fix/002-other-task-only" {
			f.t.Fatalf("avoid_names must be scoped to this task only, got %v", firstAvoid)
		}
	}

	// 2) Duplicate on both attempts fails without a 3rd call.
	stuck := &recordingNamingProvider{replies: []string{"fix/001-deleted-branch", "fix/001-fresh-retry"}}
	stuckSvc := branch.NewService(f.pool, access, stuck, "LLM-Model", 100, slog.New(slog.DiscardHandler))
	if _, err := stuckSvc.Suggest(f.ctx, owner.id, item.ID, branch.Input{RepositoryID: repo, BaseBranch: "main", Type: "fix"}); !errors.Is(err, ai.ErrInvalidResponse) {
		f.t.Fatalf("expected ErrInvalidResponse after repeated duplicate, got %v", err)
	}
	if len(stuck.inputs) != 2 {
		f.t.Fatalf("expected at most 2 provider calls on repeated duplicate, got %d", len(stuck.inputs))
	}
	// Leave branches clean for the subsequent Phase 07 creation assertions.
	f.exec("DELETE FROM branches WHERE workspace_id=$1", item.WorkspaceID)
}
