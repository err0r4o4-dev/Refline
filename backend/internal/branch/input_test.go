package branch

import "testing"

func TestBaseBranchValidation(t *testing.T) {
	for _, value := range []string{"main", "release/V1.2", "develop", "feature/thing"} {
		if !validBase(value) {
			t.Errorf("valid base rejected: %q", value)
		}
	}
	for _, value := range []string{"", "-main", "foo..bar", "foo//bar", "foo/.bar", "foo.lock", "foo.lock/bar", "foo@{bar", "foo bar", "foo~bar", "foo/", "@", "HEAD", "refs/heads/main"} {
		if validBase(value) {
			t.Errorf("invalid base accepted: %q", value)
		}
	}
}
