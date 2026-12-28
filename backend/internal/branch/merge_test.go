package branch

import (
	"strings"
	"testing"
)

func TestValidTitleAndBody(t *testing.T) {
	if !validTitle("feat: REF-001 Add login") {
		t.Fatal("expected valid title")
	}
	for _, invalid := range []string{"", "a\nb", "a\x00b", strings.Repeat("a", 257)} {
		if validTitle(invalid) {
			t.Fatalf("expected invalid title: %q", invalid)
		}
	}
	if got := normalizeBody("  line 1\r\nline 2\rline 3  "); got != "line 1\nline 2\nline 3" {
		t.Fatalf("normalizeBody = %q", got)
	}
	if !validBody("Task: REF-001\n\t- add login") {
		t.Fatal("expected valid multiline body")
	}
	for _, invalid := range []string{"", "bad\x00char", "bad\x07bell", strings.Repeat("a", maxMessageRunes+1)} {
		if validBody(invalid) {
			t.Fatalf("expected invalid body: %q", invalid)
		}
	}
}
