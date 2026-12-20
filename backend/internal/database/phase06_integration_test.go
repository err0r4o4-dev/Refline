//go:build integration

package database

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/google/uuid"
	"refline/backend/internal/ai"
	"refline/backend/internal/branch"
	"refline/backend/internal/task"
)

type fixtureNamingProvider struct{ calls atomic.Int32 }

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
