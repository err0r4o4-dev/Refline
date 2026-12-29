//go:build integration

package database

import (
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"

	"refline/backend/internal/workspace"
	"refline/backend/migrations"
)

func TestBranchTemplateMigrationDisposable(t *testing.T) {
	m := newManagementFixture(t, "REFLINE_GITHUB_BRANCH_TEMPLATE_TEST_DATABASE_URL", time.Hour)
	f := m.f
	owner := f.login("owner")
	standard := decode[workspace.Workspace](t, owner.call("POST", "workspaces", `{"name":"Standard","slug":"standard"}`, 201))
	custom := decode[workspace.Workspace](t, owner.call("POST", "workspaces", `{"name":"Custom","slug":"custom"}`, 201))
	const numbered, customTemplate = "{type}/{task_number}-{slug}", "team/{task_number}-{slug}"
	f.exec("UPDATE workspaces SET branch_template=$2 WHERE id=$1", custom.ID, customTemplate)
	expect := func(stage string, id uuid.UUID, want string) {
		t.Helper()
		if f.count("SELECT count(*) FROM workspaces WHERE id=$1 AND branch_template=$2", id, want) != 1 {
			t.Fatalf("%s: workspace must use template %q", stage, want)
		}
	}
	expect("create", standard.ID, "{type}/{task_id}-{slug}")
	taskID := decode[workspace.Workspace](t, owner.call("POST", "workspaces", `{"name":"Task ID","slug":"task-id"}`, 201))
	f.exec("UPDATE workspaces SET branch_template='team/{task_id}-{slug}' WHERE id=$1", taskID.ID)

	db, err := sql.Open("pgx", f.pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.DownTo(f.ctx, 24); err != nil {
		t.Fatal("rollback of the task ID", err)
	}
	expect("rollback of the task ID", standard.ID, "{type}/{slug}")
	expect("rollback of the task ID", taskID.ID, customTemplate)
	if _, err := migrator.DownTo(f.ctx, 12); err != nil {
		t.Fatal("rollback", err)
	}
	// The previous release rejects templates without a task number.
	expect("rollback", standard.ID, numbered)
	expect("rollback", custom.ID, customTemplate)
	if _, err := migrator.Up(f.ctx); err != nil {
		t.Fatal("reapply", err)
	}
	expect("reapply", standard.ID, workspace.DefaultTemplate)
	expect("reapply", custom.ID, customTemplate)
	if f.count("SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND table_name='workspaces' AND column_name='branch_template' AND column_default=quote_literal($1::text) || '::text'", workspace.DefaultTemplate) != 1 {
		t.Fatal("column default must match the application default")
	}
}
