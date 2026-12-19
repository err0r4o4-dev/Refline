package member

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
)

func TestInvitationInputAndFingerprint(t *testing.T) {
	one, two := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	input := CreateInput{"Dev-User", "member", []RepositoryRequest{{one, "pull"}, {two, "push"}}}
	if input.validate() != nil {
		t.Fatal("valid invitation rejected")
	}
	same := CreateInput{"dev-user", "member", []RepositoryRequest{{two, "push"}, {one, "pull"}}}
	if !bytes.Equal(input.fingerprint(), same.fingerprint()) {
		t.Error("order and username case must not change the fingerprint")
	}
	for _, changed := range []CreateInput{
		{"dev-user", "viewer", input.Repositories}, {"other", "member", input.Repositories},
		{"dev-user", "member", []RepositoryRequest{{one, "push"}, {two, "push"}}}, {"dev-user", "member", input.Repositories[:1]},
	} {
		if bytes.Equal(input.fingerprint(), changed.fingerprint()) {
			t.Errorf("fingerprint ignores a change: %+v", changed)
		}
	}
	for _, invalid := range []CreateInput{
		{"", "member", input.Repositories}, {"../x", "member", input.Repositories}, {"a b", "member", input.Repositories}, {"-a", "member", input.Repositories},
		{"dev", "owner", input.Repositories}, {"dev", "member", nil}, {"dev", "member", []RepositoryRequest{{one, "admin"}}},
		{"dev", "member", []RepositoryRequest{{one, "pull"}, {one, "push"}}}, {"dev", "member", []RepositoryRequest{{uuid.New(), "pull"}}},
	} {
		if invalid.validate() == nil {
			t.Errorf("invalid invitation accepted: %+v", invalid)
		}
	}
}

func TestInviteRoleMatrix(t *testing.T) {
	for _, test := range []struct {
		actor, invited string
		allowed        bool
	}{
		{"owner", "admin", true}, {"owner", "viewer", true}, {"admin", "member", true}, {"admin", "admin", false},
		{"owner", "owner", false}, {"member", "viewer", false}, {"viewer", "viewer", false},
	} {
		if canInvite(test.actor, test.invited) != test.allowed {
			t.Errorf("%s inviting %s", test.actor, test.invited)
		}
	}
}
