package auth

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const boardPath = "/workspaces/019abc00-0000-7000-8000-000000000002/board"

// The frontend tests read the same file, so both sides accept the same destinations.
func TestReturnPathSharedCases(t *testing.T) {
	raw, err := os.ReadFile("testdata/return_paths.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Valid   []struct{ Input, Output string }
		Invalid []string
	}
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases.Valid) == 0 || len(cases.Invalid) == 0 {
		t.Fatalf("shared cases are not readable: %v", err)
	}
	for _, test := range cases.Valid {
		for _, input := range []string{test.Input, test.Output} {
			if got, err := returnPath(input); err != nil || got != test.Output {
				t.Errorf("returnPath(%q) = %q, %v, want %q", input, got, err, test.Output)
			}
		}
	}
	for _, input := range cases.Invalid {
		if got, err := returnPath(input); err == nil || got != "" {
			t.Errorf("unsafe return path accepted: %q", input)
		}
	}
}

func TestReturnPathDefaults(t *testing.T) {
	for _, value := range []string{"", "/"} {
		if got, err := returnPath(value); err != nil || got != "/workspaces" {
			t.Errorf("returnPath(%q) = %q, %v", value, got, err)
		}
	}
}

func TestReturnPathRejectsInvalidUTF8(t *testing.T) {
	if _, err := returnPath(boardPath + "?q=%FF"); err == nil {
		t.Error("invalid UTF-8 accepted")
	}
}

// Browsers and Go encode these characters differently.
func TestReturnPathAcceptsBrowserEncoding(t *testing.T) {
	browser, browserErr := returnPath(boardPath + "?q=a*b%7Ec")
	server, serverErr := returnPath(boardPath + "?q=a%2Ab~c")
	if browserErr != nil || serverErr != nil || browser != server {
		t.Errorf("got %q, %v and %q, %v", browser, browserErr, server, serverErr)
	}
}

func TestReturnPathHidesInput(t *testing.T) {
	if _, err := returnPath(boardPath + "?q=secret%0"); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("error is missing or reveals the destination: %v", err)
	}
}
