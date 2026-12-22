package workspace

import (
	"strings"
	"testing"
)

func TestValidateBranchName(t *testing.T) {
	const numbered = "{type}/{task_number}-{slug}"
	for _, tc := range []struct {
		template, kind, name string
		number               int64
		valid                bool
	}{
		{DefaultTemplate, "fix", "fix/login", 24, true},
		{DefaultTemplate, "fix", "feature/login", 24, false},
		{numbered, "fix", "fix/024-login", 24, true},
		{numbered, "", "feature/1000-login", 1000, true},
		{"work/{task_number}_{slug}", "", "work/024_login", 24, true},
		{numbered, "fix", "feature/024-login", 24, false},
		{numbered, "", "bug/024-login", 24, false},
		{numbered, "fix", "fix/24-login", 24, false},
		{numbered, "fix", "fix/024-login/extra", 24, false},
		{numbered, "fix", "fix/024-../login", 24, false},
		{numbered, "fix", "fix/024-Login", 24, false},
		{numbered, "fix", "fix/024-" + strings.Repeat("a", 121), 24, false},
		{"refs/{task_number}-{slug}", "", "refs/024-login", 24, false},
		{"{task_number}-{unknown}-{slug}", "", "024-x-login", 24, false},
	} {
		if got := ValidateBranchName(tc.template, tc.kind, tc.number, tc.name) == nil; got != tc.valid {
			t.Errorf("name %q (template %q): got valid=%v, want %v", tc.name, tc.template, got, tc.valid)
		}
	}
}
