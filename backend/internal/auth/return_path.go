package auth

import (
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"refline/backend/internal/middleware"
)

const (
	defaultReturnPath = "/workspaces"
	maxReturnPath     = 2048
)

var (
	errReturnPath = errors.New("invalid return path")
	// Anything outside these characters must be percent-encoded, so a fragment, backslash or line feed never gets through.
	returnQuery    = regexp.MustCompile(`\A(?:[A-Za-z0-9*._~+&=-]|%[0-9A-Fa-f]{2})*\z`)
	returnStatus   = []string{"todo", "in_progress", "merged", "done"}
	returnPriority = []string{"urgent", "high", "medium", "low"}
)

// returnPath allows the workspace list, a board and My Tasks. It builds the result from checked parts and never
// returns the input or puts it in the error, because a destination can contain search text.
// frontend/src/lib/return-path.ts applies the same rules, and both are tested with testdata/return_paths.json.
func returnPath(value string) (string, error) {
	if value == "" || value == "/" || value == defaultReturnPath {
		return defaultReturnPath, nil
	}
	if len(value) > maxReturnPath {
		return "", errReturnPath
	}
	path, query, _ := strings.Cut(value, "?")
	rest, ok := strings.CutPrefix(path, defaultReturnPath+"/")
	if !ok {
		return "", errReturnPath
	}
	workspace, section, _ := strings.Cut(rest, "/")
	if !validReturnID(workspace) || (section != "board" && section != "my-tasks") {
		return "", errReturnPath
	}
	if !returnQuery.MatchString(query) {
		return "", errReturnPath
	}
	params, err := url.ParseQuery(query)
	if err != nil {
		return "", errReturnPath
	}
	for key, values := range params {
		if len(values) != 1 || !validReturnParameter(section, key, values[0]) {
			return "", errReturnPath
		}
	}
	result := defaultReturnPath + "/" + workspace + "/" + section
	if len(params) > 0 {
		result += "?" + params.Encode()
	}
	if len(result) > maxReturnPath {
		return "", errReturnPath
	}
	return result, nil
}

func validReturnParameter(section, key, value string) bool {
	switch key {
	case "assignee":
		if section != "board" {
			return false
		}
		fallthrough
	case "repository", "task":
		return validReturnID(value)
	case "status":
		return slices.Contains(returnStatus, value)
	case "priority":
		return slices.Contains(returnPriority, value)
	case "q":
		return utf8.ValidString(value) && utf8.RuneCountInString(value) <= 160 && strings.TrimFunc(value, browserSpace) != "" && !strings.ContainsRune(value, 0)
	}
	return false
}

// The frontend also checks the variant. A path that only the API accepts would fail after the old session was replaced.
func validReturnID(value string) bool {
	id, err := middleware.ParseID(value)
	return err == nil && id.Variant() == uuid.RFC4122
}

// browserSpace matches the characters that trim removes in JavaScript.
func browserSpace(r rune) bool {
	return r == '\uFEFF' || r != '\u0085' && unicode.IsSpace(r)
}
