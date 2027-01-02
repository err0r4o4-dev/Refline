package branchrule

import "testing"

func TestAllowed(t *testing.T) {
	minimums := []string{"owner", "admin", "member", "none"}
	for role, want := range map[string][4]bool{
		"owner":  {true, true, true, false},
		"admin":  {false, true, true, false},
		"member": {false, false, true, false},
		"viewer": {},
		"":       {},
		"guest":  {},
	} {
		member := role == "owner" || role == "admin" || role == "member"
		for i, minimum := range minimums {
			if got := Allowed(role, minimum, false); got != want[i] {
				t.Errorf("%q with minimum %s = %t", role, minimum, got)
			}
			if got := Allowed(role, minimum, true); got != member {
				t.Errorf("named %q with minimum %s = %t", role, minimum, got)
			}
		}
	}
	for _, minimum := range []string{"", "viewer", "everyone"} {
		if Allowed("owner", minimum, false) || Allowed("owner", minimum, true) {
			t.Errorf("unknown minimum %q was accepted", minimum)
		}
	}
}

func TestValidBranchName(t *testing.T) {
	for _, value := range []string{"main", "release/V1.2", "develop", "feature/thing"} {
		if !ValidBranchName(value) {
			t.Errorf("valid base rejected: %q", value)
		}
	}
	for _, value := range []string{"", "-main", "foo..bar", "foo//bar", "foo/.bar", "foo.lock", "foo.lock/bar", "foo@{bar", "foo bar", "foo~bar", "foo/", "@", "HEAD", "refs/heads/main"} {
		if ValidBranchName(value) {
			t.Errorf("invalid base accepted: %q", value)
		}
	}
}
