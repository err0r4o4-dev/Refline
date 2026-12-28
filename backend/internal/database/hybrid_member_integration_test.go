//go:build integration

package database

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"refline/backend/internal/member"
	"refline/backend/internal/repository"
	"refline/backend/internal/workspace"
)

func TestHybridMemberManagementDisposable(t *testing.T) {
	o := newObservedFixture(t, "REFLINE_GITHUB_HYBRID_MEMBERS_TEST_DATABASE_URL", time.Hour)
	ctx, f, github, svc := o.ctx, o.f, o.github, o.service
	const ownerID, adminID, devID, viewerID, outsiderID = 1, 2, 3, 4, 5
	const friendID = 6
	github.set(func() {
		github.users["friend"] = friendID
		// Personal repository: collaborators receive Push on GitHub, while Refline manages workspace roles independently.
		github.repos[105] = &fakeRepo{
			owner: "owner", name: "personal", organization: false, installation: 11,
			access:      map[int64]repository.Permission{ownerID: repository.Admin, adminID: repository.Push, devID: repository.Push},
			invitations: map[int64]int64{},
		}
		// Organization repository with team-based access for testing github_access_remains.
		github.repos[106] = &fakeRepo{
			owner: "acme", name: "team-repo", organization: true, installation: 11,
			access:      map[int64]repository.Permission{ownerID: repository.Admin, devID: repository.Push, viewerID: repository.Pull},
			teamAccess:  map[int64]repository.Permission{devID: repository.Push},
			invitations: map[int64]int64{},
		}
	})

	owner, admin, dev, outsider, friend := f.login("owner"), f.login("admin"), f.login("dev"), f.login("outsider"), f.login("friend")
	space := o.managed(t, owner, "hybrid-personal", "105", "11")
	base := "workspaces/" + space.String()
	repo := decode[repository.Page[repository.Repository]](t, owner.call("GET", base+"/repositories", "", 200)).Items[0]

	// 1. Role customization on a personal repository survives GitHub sync and reconciliation.
	if got := decode[member.Member](t, owner.call("PATCH", base+"/members/"+admin.id.String(), `{"role":"admin"}`, 200)); got.Role != "admin" {
		t.Fatalf("promoted role = %q, want admin", got.Role)
	}
	if got := decode[member.Member](t, owner.call("PATCH", base+"/members/"+dev.id.String(), `{"role":"viewer"}`, 200)); got.Role != "viewer" {
		t.Fatalf("demoted role = %q, want viewer", got.Role)
	}
	if f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND role='admin' AND role_customized", space, admin.id) != 1 {
		t.Fatal("admin role must be marked customized")
	}
	// Owner cannot have role_customized = true in PostgreSQL.
	if _, err := f.pool.Exec(ctx, "UPDATE workspace_members SET role_customized=true WHERE workspace_id=$1 AND user_id=$2", space, owner.id); err == nil {
		t.Fatal("owner role_customized constraint did not fire")
	}

	// Full roster sync and per-actor reconciliation must preserve customized roles while GitHub access remains.
	owner.call("POST", base+"/members/sync", "", 200)
	if err := svc.ReconcileActor(ctx, admin.id, false); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReconcileActor(ctx, dev.id, false); err != nil {
		t.Fatal(err)
	}
	if got := decode[workspace.Workspace](t, admin.call("GET", base, "", 200)); got.Role != "admin" {
		t.Fatalf("admin role after sync/reconcile = %q, want admin", got.Role)
	}
	if got := decode[workspace.Workspace](t, dev.call("GET", base, "", 200)); got.Role != "viewer" {
		t.Fatalf("dev role after sync/reconcile = %q, want viewer", got.Role)
	}

	// Refline admin can change member/viewer roles locally, but cannot touch owner or promote to admin, and cannot remove without GitHub Admin.
	admin.call("PATCH", base+"/members/"+dev.id.String(), `{"role":"member"}`, 200)
	admin.call("PATCH", base+"/members/"+dev.id.String(), `{"role":"admin"}`, 403)
	admin.call("PATCH", base+"/members/"+owner.id.String(), `{"role":"member"}`, 403)
	dev.call("PATCH", base+"/members/"+admin.id.String(), `{"role":"viewer"}`, 403)
	if code(t, admin.call("DELETE", base+"/members/"+dev.id.String(), "", 409)) != "repository_admin_required" {
		t.Fatal("Refline admin without GitHub repo admin must receive repository_admin_required on removal")
	}

	// 2. Invite friend on personal repo with Refline role=viewer and GitHub permission=push.
	inviteBody := fmt.Sprintf(`{"github_username":"outsider","role":"viewer","repositories":[{"repository_id":%q,"permission":"push"}]}`, repo.ID)
	inv := decode[member.Invitation](t, owner.call("POST", base+"/invitations", inviteBody, 201, "Idempotency-Key", uuid.NewString()))
	if inv.Status != "pending" || len(inv.Repositories) != 1 || inv.Repositories[0].State != "pending" {
		t.Fatalf("pending invitation = %+v", inv)
	}
	// Invitee sees the pending invitation in /invitations before accepting on GitHub.
	mine := decode[repository.Page[member.Invitation]](t, outsider.call("GET", "invitations", "", 200))
	if len(mine.Items) != 1 || mine.Items[0].ID != inv.ID {
		t.Fatalf("invitee pending list = %+v", mine)
	}
	// Invitee accepts on GitHub and opens /workspaces: automatically joins with invited role (viewer) and marks invitation accepted.
	github.set(func() {
		github.repos[105].access[outsiderID] = repository.Push
		clear(github.repos[105].invitations)
	})
	spaces := decode[workspace.Page](t, outsider.call("GET", "workspaces", "", 200))
	var joined *workspace.Workspace
	for i := range spaces.Items {
		if spaces.Items[i].ID == space {
			joined = &spaces.Items[i]
		}
	}
	if joined == nil || joined.Role != "viewer" {
		t.Fatalf("outsider auto-joined workspace = %+v, want role viewer", joined)
	}
	if f.count("SELECT count(*) FROM invitations WHERE id=$1 AND status='accepted'", inv.ID) != 1 {
		t.Fatal("reconciliation did not mark invitation accepted")
	}
	owner.call("POST", base+"/members/sync", "", 200)
	if got := decode[workspace.Workspace](t, outsider.call("GET", base, "", 200)); got.Role != "viewer" {
		t.Fatalf("outsider role after sync = %q, want viewer", got.Role)
	}

	// 3. Roster sync also completes a pending invitation with its invited role (admin).
	friendBody := fmt.Sprintf(`{"github_username":"friend","role":"admin","repositories":[{"repository_id":%q,"permission":"push"}]}`, repo.ID)
	friendInv := decode[member.Invitation](t, owner.call("POST", base+"/invitations", friendBody, 201, "Idempotency-Key", uuid.NewString()))
	github.set(func() {
		github.repos[105].access[friendID] = repository.Push
		clear(github.repos[105].invitations)
	})
	owner.call("POST", base+"/members/sync", "", 200)
	if f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND role='admin' AND role_customized AND removed_at IS NULL", space, friend.id) != 1 {
		t.Fatal("roster sync did not apply invited admin role")
	}
	if f.count("SELECT count(*) FROM invitations WHERE id=$1 AND status='accepted'", friendInv.ID) != 1 {
		t.Fatal("roster sync did not mark invitation accepted")
	}

	// 4. Removing a member in a GitHub-managed workspace revokes collaborator access on GitHub and prevents sync from re-adding them.
	owner.call("DELETE", base+"/members/"+outsider.id.String(), "", 204)
	github.set(func() {
		if github.repos[105].access[outsiderID] != repository.None {
			t.Fatal("GitHub collaborator access was not revoked")
		}
	})
	if f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND removed_at IS NOT NULL AND NOT role_customized", space, outsider.id) != 1 {
		t.Fatal("removed member must be marked removed with role_customized cleared")
	}
	owner.call("POST", base+"/members/sync", "", 200)
	outsider.call("GET", base, "", 404)

	// 5. Losing GitHub access directly removes a member even if their role was customized.
	github.set(func() { delete(github.repos[105].access, friendID) })
	owner.call("POST", base+"/members/sync", "", 200)
	if f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND removed_at IS NOT NULL AND NOT role_customized", space, friend.id) != 1 {
		t.Fatal("member who lost GitHub access must be removed even with customized role")
	}

	// 6. Organization/team access that RemoveCollaborator cannot revoke returns 409 github_access_remains.
	orgSpace := o.managed(t, owner, "hybrid-org", "106", "11")
	orgBase := "workspaces/" + orgSpace.String()
	if code(t, owner.call("DELETE", orgBase+"/members/"+dev.id.String(), "", 409)) != "github_access_remains" {
		t.Fatal("member with remaining team access must return github_access_remains")
	}
	if f.count("SELECT count(*) FROM workspace_members WHERE workspace_id=$1 AND user_id=$2 AND removed_at IS NULL", orgSpace, dev.id) != 1 {
		t.Fatal("refused removal must keep member active")
	}
}
