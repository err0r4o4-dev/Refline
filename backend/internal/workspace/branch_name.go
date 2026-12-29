package workspace

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const allowedBranchTypes = "feature|fix|hotfix|refactor|docs|test|chore"

var (
	branchTypePattern = regexp.MustCompile("^(?:" + allowedBranchTypes + ")$")
	// The ID of a task, such as REF-024, with the sequence of a further branch, such as REF-024.2.
	taskIDPattern   = regexp.MustCompile(`(?:^|[/_-])(([A-Z][A-Z0-9]{1,9}-[0-9]{3,16})(?:\.[1-9][0-9]{0,5})?)(?:$|[/_-])`)
	typePlaceholder = regexp.MustCompile(`\{type\}[-_/]*`)
)

func ValidBranchType(value string) bool { return branchTypePattern.MatchString(value) }

// ValidateNamingTemplate exposes the workspace naming policy to the branch service.
func ValidateNamingTemplate(template string) error { return validateTemplate(template) }

// ValidateManualBranchName checks only git-safe syntax; user-typed names need not match the workspace template.
// Capital letters and a dot are allowed only in one task ID.
func ValidateManualBranchName(name string) error {
	_, err := branchTaskID(name)
	return err
}

// ValidateTaskBranchName also rejects the ID of another task than displayID.
func ValidateTaskBranchName(displayID, name string) error {
	id, err := branchTaskID(name)
	if err == nil && id != "" && id != displayID {
		err = errors.New("branch name has the ID of another task")
	}
	return err
}

func branchTaskID(name string) (string, error) {
	id, plain := "", name
	if match := taskIDPattern.FindStringSubmatchIndex(name); match != nil {
		id, plain = name[match[4]:match[5]], name[:match[2]]+"x"+name[match[3]:]
	}
	if len(name) > 128 || !namePattern.MatchString(plain) || name == "head" || strings.HasPrefix(name, "refs/") {
		return "", errors.New("invalid branch name")
	}
	return id, nil
}

// TaskNaming applies the workspace template to one task. Sequence counts the branches of the task from 1.
type TaskNaming struct {
	Template, Prefix string
	Number, Sequence int64
}

// DisplayID is the ID that people see, such as REF-024.
func (n TaskNaming) DisplayID() string { return fmt.Sprintf("%s-%03d", n.Prefix, n.Number) }

// Render builds a full name. The caller validates the result, which can be too long.
func (n TaskNaming) Render(kind, slug string) string {
	id := n.DisplayID()
	if n.Sequence > 1 {
		id += fmt.Sprintf(".%d", n.Sequence)
	}
	return strings.NewReplacer("{type}", kind, "{task_id}", id, "{task_number}", fmt.Sprintf("%03d", n.Number), "{slug}", slug).Replace(n.Template)
}

// Start is the part of a name before the slug. Without a type it leaves the type out.
func (n TaskNaming) Start(kind string) string {
	n.Template, _, _ = strings.Cut(n.Template, "{slug}")
	if kind == "" {
		n.Template = typePlaceholder.ReplaceAllString(n.Template, "")
	}
	return n.Render(kind, "")
}

// Strip removes the ID or number of the task from a name, so that only its own words are left.
func (n TaskNaming) Strip(name string) string {
	id := regexp.MustCompile(fmt.Sprintf(`(?i)(^|[/_-])(?:%s-)?%03d(?:\.[0-9]+)?[-_/]+`, regexp.QuoteMeta(n.Prefix), n.Number))
	if match := id.FindStringSubmatchIndex(name); match != nil {
		return name[:match[3]] + name[match[1]:]
	}
	return name
}

// ValidateBranchName applies the workspace template to generated suggestions.
// An omitted type allows any of the supported types in templates that include it.
func ValidateBranchName(template, selectedType string, number int64, name string) error {
	if err := validateTemplate(template); err != nil {
		return err
	}
	if number <= 0 || (selectedType != "" && !ValidBranchType(selectedType)) || ValidateManualBranchName(name) != nil {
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
		case "{task_id}":
			pattern.WriteString(`[A-Z][A-Z0-9]{1,9}-` + fmt.Sprintf("%03d", number) + `(?:\.[1-9][0-9]{0,5})?`)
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
