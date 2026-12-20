package branch

import (
	"strings"
	"unicode/utf8"
)

func validBase(name string) bool {
	if name == "" || len(name) > 255 || !utf8.ValidString(name) || name == "@" || name == "HEAD" || strings.HasPrefix(name, "-") || strings.HasPrefix(name, "refs/") || strings.Contains(name, "..") || strings.Contains(name, "@{") || strings.HasSuffix(name, ".") {
		return false
	}
	for _, char := range name {
		if char <= 32 || char == 127 || strings.ContainsRune("~^:?*[\\", char) {
			return false
		}
	}
	for _, segment := range strings.Split(name, "/") {
		if segment == "" || strings.HasPrefix(segment, ".") || strings.HasSuffix(segment, ".lock") {
			return false
		}
	}
	return true
}
