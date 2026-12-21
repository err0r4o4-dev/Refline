//go:build integration

package database

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
		return fmt.Sprintf("fix/%03d-login", input.TaskNumber), nil
	}
}

func testSharedAIQuota(f fixture04, access branch.RepositoryAccess, logger *slog.Logger, owner, outside client, item, other task.Task, repo, otherRepo uuid.UUID) {
	f.t.Helper()
	provider := &fixtureNamingProvider{}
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
}

func testBranchSuggestions(f fixture04, service *branch.Service, owner, viewer, member, outside client, item task.Task, repo, external uuid.UUID) {
	f.t.Helper()
	path := "tasks/" + item.ID.String() + "/branch-suggestions"
	body := fmt.Sprintf(`{"repository_id":"%s","base_branch":"main","type":"fix"}`, repo)
	viewer.call("POST", path, body, 403)
	outside.call("POST", path, body, 404)
	owner.call("POST", path, fmt.Sprintf(`{"repository_id":"%s","base_branch":"main"}`, external), 404)
	owner.call("POST", path, fmt.Sprintf(`{"repository_id":"%s","base_branch":"main","type":""}`, repo), 400)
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
