package workspace

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestCreateLimitIsPerUser(t *testing.T) {
	var limit createLimit
	first, second := uuid.New(), uuid.New()
	for range createsPerMinute {
		if !limit.allow(first) {
			t.Fatal("request within the limit was rejected")
		}
	}
	if limit.allow(first) || !limit.allow(second) {
		t.Fatal("limit must apply to one user without affecting another")
	}
}

func TestWorkspaceSettingsRoleMatrix(t *testing.T) {
	for _, test := range []struct {
		role    string
		allowed bool
	}{
		{"owner", true}, {"admin", true}, {"member", false}, {"viewer", false}, {"", false}, {"unknown", false},
	} {
		if CanUpdateSettings(test.role) != test.allowed {
			t.Errorf("role %q settings permission mismatch", test.role)
		}
	}
}

func TestMemberRoleMatrixAndOwnerProtection(t *testing.T) {
	for _, test := range []struct {
		actor, target, replacement string
		allowed                    bool
	}{
		{"owner", "admin", "member", true}, {"owner", "viewer", "admin", true},
		{"admin", "member", "viewer", true}, {"admin", "viewer", "member", true},
		{"admin", "admin", "viewer", false}, {"admin", "member", "admin", false},
		{"owner", "owner", "admin", false}, {"owner", "member", "owner", false},
		{"member", "viewer", "member", false}, {"viewer", "member", "viewer", false},
	} {
		if CanChangeRole(test.actor, test.target, test.replacement) != test.allowed {
			t.Errorf("role transition %s/%s/%s mismatch", test.actor, test.target, test.replacement)
		}
	}
}

func TestWorkspaceValidation(t *testing.T) {
	good := CreateInput{Name: "CodeEnd Studio", Slug: "codeend-studio", TaskPrefix: new("REF")}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, value := range []CreateInput{{Name: "", Slug: "valid"}, {Name: "team", Slug: "../other"}, {Name: "team", Slug: "valid", TaskPrefix: new("lower")}, {Name: "team", Slug: "valid", TaskPrefix: new("")}} {
		if err := value.Validate(); err == nil {
			t.Errorf("invalid workspace accepted: %+v", value)
		}
	}
	for _, value := range []string{DefaultTemplate, "{type}/{slug}", "{type}/{task_number}-{slug}", "{task_number}/{slug}", "team/{type}/{task_number}_{slug}", "ref{task_number}-{slug}", "{task_number}-{type}-{slug}", "{task_id}-{slug}", "team/{type}/{task_id}_{slug}"} {
		if err := validateTemplate(value); err != nil {
			t.Errorf("valid template rejected: %q", value)
		}
	}
	for _, value := range []string{"{slug}", "{type}/{task_number}", "{type}{slug}", "{type}/{task_number}-{task_number}-{slug}", "{type}/{slug}/{slug}", "{task_number}/../{slug}", "{unknown}/{task_number}-{slug}", "{task_number}{slug}", "{type}{task_number}-{slug}", "{type}/{task_id}{slug}", "ref{task_id}-{slug}", "{task_id}-{task_id}-{slug}", "{task_number}x{slug}", "{task_number}-{slug}-", "{type}-/{task_number}-{slug}", "refs/heads/{task_number}-{slug}", "refs/{task_number}-{slug}", strings.Repeat("a", 65) + "/{task_number}-{slug}"} {
		if err := validateTemplate(value); err == nil {
			t.Errorf("invalid template accepted: %q", value)
		}
	}
}
