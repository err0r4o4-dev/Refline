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
		{ProposalTemplate, "fix", "fix/login", 24, true},
		{ProposalTemplate, "fix", "feature/login", 24, false},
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

func TestTaskIDInBranchNames(t *testing.T) {
	for name, want := range map[string]bool{
		"feature/REF-024-google-login": true, "feature/REF-024.2-token": true, "REF-024": true, "feature/ref-024-login": true, "my-own-name": true,
		"feature/REF-0245-login": false, "feature/KINE-024-login": false, "feature/REF-024.0-login": false, "feature/REF-024..2-login": false,
		"feature/REF-024.lock": false, "feature/REF-024.2.3-login": false, "feature/REF-024-Login": false, "feature/login.2": false,
		"feature/xREF-024-login": false, "feature/REF-024-": false, "REF-024/REF-024": false, "feature/REF-024.1234567-login": false,
	} {
		if got := ValidateTaskBranchName("REF-024", name) == nil; got != want {
			t.Errorf("name %q: got valid=%v, want %v", name, got, want)
		}
	}
	if ValidateManualBranchName("feature/KINE-024.2-login") != nil {
		t.Error("a name with the ID of any task must be safe")
	}
}

func TestRenderBranchName(t *testing.T) {
	for _, tc := range []struct {
		template, kind   string
		sequence         int64
		name, namePrefix string
	}{
		{DefaultTemplate, "feature", 1, "feature/REF-024-login", "feature/REF-024-"},
		{DefaultTemplate, "feature", 2, "feature/REF-024.2-login", "feature/REF-024.2-"},
		{"{type}/{slug}", "fix", 2, "fix/login", "fix/"},
		{"team/{task_number}_{slug}", "fix", 2, "team/024_login", "team/024_"},
		{"{task_id}/{type}-{slug}", "fix", 3, "REF-024.3/fix-login", "REF-024.3/fix-"},
	} {
		naming := TaskNaming{Template: tc.template, Prefix: "REF", Number: 24, Sequence: tc.sequence}
		if got := naming.Render(tc.kind, "login"); got != tc.name {
			t.Errorf("template %q: got name %q, want %q", tc.template, got, tc.name)
		}
		if got := naming.Start(tc.kind); got != tc.namePrefix {
			t.Errorf("template %q: got start %q, want %q", tc.template, got, tc.namePrefix)
		}
	}
	if got := (TaskNaming{Template: DefaultTemplate, Prefix: "REF", Number: 24, Sequence: 1}).Start(""); got != "REF-024-" {
		t.Errorf("a task without a type: got start %q", got)
	}
}

func TestStripTaskID(t *testing.T) {
	naming := TaskNaming{Prefix: "REF", Number: 24}
	for name, want := range map[string]string{
		"fix/REF-024-login": "fix/login", "fix/ref-024.2-login": "fix/login", "fix/024-login": "fix/login", "024_login": "login",
		"fix/login": "fix/login", "fix/2-factor": "fix/2-factor", "fix/1024-bytes": "fix/1024-bytes", "fix/REF-024": "fix/REF-024",
	} {
		if got := naming.Strip(name); got != want {
			t.Errorf("strip %q: got %q, want %q", name, got, want)
		}
	}
}
