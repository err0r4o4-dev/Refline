package branch

import (
	"fmt"
	"slices"
	"testing"
)

func TestValidExcludeNames(t *testing.T) {
	if !validExcludeNames(nil) || !validExcludeNames([]string{}) {
		t.Fatal("empty exclude_names should be valid")
	}
	if !validExcludeNames([]string{"fix/001-login", "feature/oauth-callback"}) {
		t.Fatal("valid unique branch names should be accepted")
	}
	for _, invalid := range [][]string{
		{""},
		{"Fix/001-login"},
		{"fix/bad name"},
		{"head"},
		{"refs/heads/main"},
		{"fix/001-login", "fix/001-login"},
	} {
		if validExcludeNames(invalid) {
			t.Fatalf("expected invalid exclude_names: %#v", invalid)
		}
	}
	tooMany := make([]string, maxExcludeNames+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("fix/item-%02d", i)
	}
	if validExcludeNames(tooMany) {
		t.Fatal("exclude_names over limit must be rejected")
	}
}

func TestBuildAvoidNamesAndPrependUnique(t *testing.T) {
	excluded := []string{"fix/001-draft", "fix/001-shared"}
	used := make([]string, 0, maxAvoidNames+5)
	used = append(used, "fix/001-shared")
	for i := range maxAvoidNames + 4 {
		used = append(used, fmt.Sprintf("fix/001-old-%02d", i))
	}
	names, set := buildAvoidNames(excluded, used)
	if len(names) != maxAvoidNames {
		t.Fatalf("expected %d avoid names, got %d", maxAvoidNames, len(names))
	}
	if names[0] != "fix/001-draft" || names[1] != "fix/001-shared" {
		t.Fatalf("expected excluded names first, got %#v", names[:3])
	}
	if !isAvoidedName("FIX/001-OLD-28", set) {
		t.Fatal("avoidSet should retain every used name beyond prompt cap")
	}
	retried := prependUnique("fix/001-old-28", names, maxAvoidNames)
	if len(retried) != maxAvoidNames || retried[0] != "fix/001-old-28" || slices.Contains(retried[1:], "fix/001-old-28") {
		t.Fatalf("unexpected retried avoid list: %#v", retried[:3])
	}
}
