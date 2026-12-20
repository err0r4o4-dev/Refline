package repository

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"refline/backend/internal/database/sqlc"
	"testing"

	"refline/backend/internal/apperr"
)

func TestGitHubWorkspaceRole(t *testing.T) {
	for _, tc := range []struct {
		permission Permission
		want       string
	}{
		{None, ""}, {Pull, "viewer"}, {Push, "member"}, {Admin, "admin"},
	} {
		if got := githubWorkspaceRole(tc.permission); got != tc.want {
			t.Errorf("permission %v: got %q, want %q", tc.permission, got, tc.want)
		}
	}
}

type pagedProvider struct {
	Provider
	pages [][]Collaborator
	fail  int // 1-based page that fails; 0 means none
	calls int
}

func (p *pagedProvider) Collaborators(_ context.Context, _, _, _ string, page int) ([]Collaborator, bool, error) {
	p.calls++
	if page == p.fail {
		return nil, false, apperr.ProviderUnavailable
	}
	return p.pages[page-1], page < len(p.pages), nil
}

func user(id int64, name string, permission Permission) Collaborator {
	return Collaborator{ID: id, Username: name, Permission: permission}
}

func TestCollaboratorsReadsEveryPage(t *testing.T) {
	s := &Service{provider: &pagedProvider{pages: [][]Collaborator{{user(1, "a", Admin)}, {user(2, "b", Pull)}}}}
	got, err := s.collaborators(context.Background(), "t", Remote{Owner: "o", Name: "r"})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
}

// A failed page must fail the whole scan so a partial roster can never remove members.
func TestCollaboratorsFailsOnPartialScan(t *testing.T) {
	s := &Service{provider: &pagedProvider{pages: [][]Collaborator{{user(1, "a", Admin)}, {user(2, "b", Pull)}}, fail: 2}}
	got, err := s.collaborators(context.Background(), "t", Remote{})
	if got != nil || !errors.Is(err, apperr.ProviderUnavailable) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestCollaboratorsRejectsTooManyPages(t *testing.T) {
	pages := make([][]Collaborator, maxScanPages+1)
	for i := range pages {
		pages[i] = []Collaborator{user(int64(i+1), "u", Pull)}
	}
	s := &Service{provider: &pagedProvider{pages: pages}}
	got, err := s.collaborators(context.Background(), "t", Remote{})
	var conflict *apperr.Conflict
	if got != nil || !errors.As(err, &conflict) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestCollaboratorsRejectsUnverifiedEntries(t *testing.T) {
	for name, item := range map[string]Collaborator{
		"no id":         user(0, "a", Pull),
		"no username":   user(1, "", Pull),
		"no permission": user(1, "a", None),
	} {
		s := &Service{provider: &pagedProvider{pages: [][]Collaborator{{item}}}}
		if got, err := s.collaborators(context.Background(), "t", Remote{}); got != nil || err == nil {
			t.Errorf("%s: got %v, %v", name, got, err)
		}
	}
}

// Different permissions on two repositories merge into the strongest grant for the roster only;
// repository operations are authorized per repository elsewhere.
func TestStrongestGrantsKeepsMaximum(t *testing.T) {
	got := strongestGrants([]Collaborator{user(1, "a", Admin), user(1, "a", Pull), user(2, "b", Pull), user(2, "b", Push)})
	if got[1].Permission != Admin || got[2].Permission != Push || len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}

func TestPlanManagementReportsRemovalsAndRoleChanges(t *testing.T) {
	keep, drop, change := uuid.New(), uuid.New(), uuid.New()
	members := []sqlc.ListActiveMemberStatesRow{
		{UserID: keep, GithubID: 1, Username: "keep", Role: "member"},
		{UserID: drop, GithubID: 2, Username: "drop", Role: "admin"},
		{UserID: change, GithubID: 3, Username: "change", Role: "admin"},
		{UserID: uuid.New(), GithubID: 9, Username: "boss", Role: "owner"},
	}
	grants := strongestGrants([]Collaborator{user(1, "keep", Push), user(3, "change", Pull), user(9, "boss", Admin), user(4, "newbie", Pull)})
	got := planManagement(members, grants)
	if len(got.Removed) != 1 || got.Removed[0].UserID != drop || got.Removed[0].NewRole != nil {
		t.Fatalf("removed: %+v", got.Removed)
	}
	if len(got.Changed) != 1 || got.Changed[0].UserID != change || got.Changed[0].NewRole == nil || *got.Changed[0].NewRole != "viewer" {
		t.Fatalf("changed: %+v", got.Changed)
	}
	if len(got.Added) != 1 || got.Added[0].Username != "newbie" || got.Added[0].NewRole != "viewer" {
		t.Fatalf("added: %+v", got.Added)
	}
	if got.Applied {
		t.Fatal("a plan is not applied")
	}
}
