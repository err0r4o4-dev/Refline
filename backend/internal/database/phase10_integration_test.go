//go:build integration

package database

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pressly/goose/v3"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/repository"
	"refline/backend/internal/workspace"
	"refline/backend/migrations"
)

func newID(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPullRequestStorageDisposable(t *testing.T) {
	m := newManagementFixture(t, "REFLINE_GITHUB_PULL_REQUEST_STORAGE_TEST_DATABASE_URL", time.Hour)
	f := m.f
	owner := f.login("owner")
	space := decode[workspace.Workspace](t, owner.call("POST", "workspaces", `{"name":"Pulls","slug":"pulls"}`, 201))
	other := decode[workspace.Workspace](t, owner.call("POST", "workspaces", `{"name":"Other","slug":"other"}`, 201))
	repo := decode[repository.Repository](t, owner.call("POST", "workspaces/"+space.ID.String()+"/repositories", `{"github_repo_id":"101","github_installation_id":"11"}`, 201))
	task, branch := newID(t), newID(t)
	f.exec(`INSERT INTO tasks(id,workspace_id,repository_id,task_number,title,priority,position,created_by) VALUES($1,$2,$3,1,'Login','high',1,$4)`, task, space.ID, repo.ID, owner.id)
	f.exec(`INSERT INTO branches(id,workspace_id,task_id,repository_id,base_branch,base_sha,branch_name,idempotency_key,request_fingerprint,status,remote_sha,created_by)
		VALUES($1,$2,$3,$4,'main',$5,'feature/001-login',$6,sha256('x'),'created',$5,$7)`, branch, space.ID, task, repo.ID, refSHA, uuid.New(), owner.id)

	db, err := sql.Open("pgx", f.pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.DownTo(f.ctx, 11); err != nil {
		t.Fatal("rollback", err)
	}
	if f.count("SELECT count(*) FROM branches WHERE id=$1", branch) != 1 {
		t.Fatal("rollback must keep branches")
	}
	if _, err := migrator.Up(f.ctx); err != nil {
		t.Fatal("reapply", err)
	}
	f.pool.Reset() // Prepared statements describe the rolled back tables.

	q := sqlc.New(f.pool)
	at := time.Now().UTC().Truncate(time.Second)
	pull := func(number int64, state string, updated time.Time) sqlc.UpsertPullRequestParams {
		row := sqlc.UpsertPullRequestParams{ID: newID(t), WorkspaceID: space.ID, BranchID: branch, RepositoryID: repo.ID, Number: number, State: state, HeadSha: refSHA, ProviderUpdatedAt: updated}
		if state == "merged" {
			row.MergedAt = pgtype.Timestamptz{Time: updated, Valid: true}
			row.MergeSha = pgtype.Text{String: refSHA, Valid: true}
		}
		return row
	}
	open, err := q.UpsertPullRequest(f.ctx, pull(7, "open", at))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.UpsertPullRequest(f.ctx, pull(8, "open", at)); !violates(err, "23505", "pull_requests_open_idx") {
		t.Fatal("a branch accepted two open pull requests", err)
	}
	foreign := pull(9, "closed", at)
	foreign.WorkspaceID = other.ID
	if _, err := q.UpsertPullRequest(f.ctx, foreign); !violates(err, "23503", "pull_requests_workspace_id_branch_id_fkey") {
		t.Fatal("a pull request crossed workspaces", err)
	}
	if _, err := q.UpsertPullRequest(f.ctx, pull(7, "closed", at.Add(-time.Minute))); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("a late report was applied", err)
	}
	if merged, err := q.UpsertPullRequest(f.ctx, pull(7, "merged", at.Add(-time.Minute))); err != nil || merged.ID != open.ID || merged.State != "merged" {
		t.Fatal("a merge must always be recorded", err)
	}
	if _, err := q.UpsertPullRequest(f.ctx, pull(7, "open", at.Add(time.Hour))); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("a merged pull request was reopened", err)
	}

	action := func(kind string) sqlc.ReserveBranchActionParams {
		row := sqlc.ReserveBranchActionParams{ID: newID(t), WorkspaceID: space.ID, BranchID: branch, Kind: kind, IdempotencyKey: uuid.New(), RequestFingerprint: make([]byte, 32), RequestedBy: owner.id}
		if kind != "open_pr" {
			row.PullRequestID = pgtype.UUID{Bytes: open.ID, Valid: true}
			row.ExpectedSha = pgtype.Text{String: refSHA, Valid: true}
		}
		return row
	}
	first, err := q.ReserveBranchAction(f.ctx, action("open_pr"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.ReserveBranchAction(f.ctx, action("delete")); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("two actions were active on one branch", err)
	}
	if _, err := q.UnresolvedBranchAction(f.ctx, sqlc.UnresolvedBranchActionParams{WorkspaceID: space.ID, BranchID: branch}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("a running action was offered for reconciliation", err)
	}
	if _, err := q.FinishBranchAction(f.ctx, sqlc.FinishBranchActionParams{WorkspaceID: space.ID, ID: first.ID, Status: "failed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.FinishBranchAction(f.ctx, sqlc.FinishBranchActionParams{WorkspaceID: space.ID, ID: first.ID, Status: "succeeded"}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("a finished action changed", err)
	}
	if _, err := q.ReserveBranchAction(f.ctx, action("delete")); err != nil {
		t.Fatal("a finished action blocked the next one", err)
	}
	if _, err := q.ReserveBranchAction(f.ctx, action("merge")); !violates(err, "23514", "branch_actions_check") {
		t.Fatal("a merge without a method was stored", err)
	}
}

func optionalID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: id != uuid.Nil} }
