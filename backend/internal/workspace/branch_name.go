package workspace

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const allowedBranchTypes = "feature|fix|hotfix|refactor|docs|test|chore"

var branchTypePattern = regexp.MustCompile("^(?:" + allowedBranchTypes + ")$")

func ValidBranchType(value string) bool { return branchTypePattern.MatchString(value) }

// ValidateNamingTemplate exposes the workspace naming policy to the branch service.
func ValidateNamingTemplate(template string) error { return validateTemplate(template) }

// ValidateManualBranchName checks only git-safe syntax; user-typed names need not match the workspace template.
func ValidateManualBranchName(name string) error {
	if len(name) > 128 || !namePattern.MatchString(name) || name == "head" || strings.HasPrefix(name, "refs/") {
		return errors.New("invalid branch name")
	}
	return nil
}

// ValidateBranchName applies the same workspace template to suggestions and manual names.
// An omitted type allows any of the supported types in templates that include it.
func ValidateBranchName(template, selectedType string, number int64, name string) error {
	if err := validateTemplate(template); err != nil {
		return err
	}
	if number <= 0 || (selectedType != "" && !ValidBranchType(selectedType)) || len(name) > 128 || !namePattern.MatchString(name) || name == "head" || strings.HasPrefix(name, "refs/") {
		return errors.New("invalid branch name")
	}
	var pattern strings.Builder
	pattern.WriteString("^")
	offset := 0
	for _, match := range placeholder.FindAllStringIndex(template, -1) {
		pattern.WriteString(regexp.QuoteMeta(template[offset:match[0]]))
		switch template[match[0]:match[1]] {
		case "{type}":
			if selectedType == "" {
				pattern.WriteString("(?:" + allowedBranchTypes + ")")
			} else {
				pattern.WriteString(selectedType)
			}
		case "{task_number}":
			pattern.WriteString(fmt.Sprintf("%03d", number))
		case "{slug}":
			pattern.WriteString("[a-z0-9]+(?:[-_]+[a-z0-9]+)*")
		}
		offset = match[1]
	}
	pattern.WriteString(regexp.QuoteMeta(template[offset:]))
	pattern.WriteString("$")
	if !regexp.MustCompile(pattern.String()).MatchString(name) {
		return errors.New("branch name does not match workspace template")
	}
	return nil
}
