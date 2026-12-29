//go:build integration

package database

import (
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/branch"
)

func TestBranchNameDisposable(t *testing.T) {
	f := newMergeFixture(t, "REFLINE_GITHUB_BRANCH_NAME_TEST_DATABASE_URL")
	taskID := newID(t)
	f.exec(`INSERT INTO tasks(id,workspace_id,repository_id,task_number,title,priority,position,created_by,task_type) VALUES($1,$2,$3,24,'Login','high',1,$4,'feature')`, taskID, f.space, f.repo, f.owner.id)
	expectStart := func(stage, want string) {
		t.Helper()
		got, err := f.creation.NameStart(f.ctx, f.viewer.id, taskID)
		if err != nil || got.Prefix != want {
			t.Fatalf("%s: prefix = %q, %v, want %q", stage, got.Prefix, err, want)
		}
	}
	create := func(name string) (branch.Operation, error) {
		result, _, err := f.creation.Create(f.ctx, f.member.id, taskID, uuid.New(), branch.CreateInput{RepositoryID: f.repo, BaseBranch: "main", BranchName: name})
		return result, err
	}
	f.pulls.mu.Lock()
	f.pulls.refs["acme/api/main"] = refSHA
	f.pulls.mu.Unlock()

	expectStart("first", "feature/REF-024-")
	if _, err := f.creation.NameStart(f.ctx, f.outsider.id, taskID); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("outsider read the name: %v", err)
	}
	for _, name := range []string{"feature/REF-025-login", "feature/REF-024-Login", "feature/login.2"} {
		if _, err := create(name); !errors.Is(err, apperr.ErrInvalid) {
			t.Fatalf("%q: error = %v, want invalid", name, err)
		}
	}
	first, err := create("feature/REF-024-login")
	if err != nil || first.Status != "created" {
		t.Fatalf("first branch = %+v, %v", first, err)
	}
	expectStart("second", "feature/REF-024.2-")

	provider := &recordingNamingProvider{replies: []string{"feature/login", "feature/REF-024-session"}}
	naming := branch.NewService(f.pool, f.repositories, provider, "LLM-Model", 100, slog.New(slog.NewTextHandler(io.Discard, nil)))
	suggestion, err := naming.Suggest(f.ctx, f.member.id, taskID, branch.Input{RepositoryID: f.repo, BaseBranch: "main", Type: "feature"})
	if err != nil || suggestion.BranchName != "feature/REF-024.2-session" || len(provider.inputs) != 2 {
		t.Fatalf("suggestion = %q after %d calls, %v; want a new slug with the second sequence", suggestion.BranchName, len(provider.inputs), err)
	}

	f.exec("UPDATE branches SET deleted_at=now() WHERE id=$1", first.ID)
	expectStart("after a deletion", "feature/REF-024.2-")
	if second, err := create(suggestion.BranchName); err != nil || second.Status != "created" {
		t.Fatalf("second branch = %+v, %v", second, err)
	}
	f.exec("UPDATE branches SET status='failed', remote_sha=NULL, error_code='github_rejected', deleted_at=NULL WHERE id=$1", first.ID)
	expectStart("after a failed first attempt", "feature/REF-024.3-")
	f.exec("UPDATE tasks SET task_type=NULL WHERE id=$1", taskID)
	expectStart("without a type", "REF-024.3-")
}
