package workspace

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	DefaultTemplate = "{type}/{task_id}-{slug}"
	// ProposalTemplate is what the AI fills in. TaskNaming adds the rest of the workspace template.
	ProposalTemplate = "{type}/{slug}"
	// Leaves room for the type, task number and slug within the 128-character branch name limit.
	maxTemplateLiterals = 64
)

var (
	slugPattern   = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	prefixPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)
	placeholder   = regexp.MustCompile(`\{(?:type|task_id|task_number|slug)\}`)
	namePattern   = regexp.MustCompile(`^[a-z0-9]+(?:[-_]+[a-z0-9]+)*(?:/[a-z0-9]+(?:[-_]+[a-z0-9]+)*)*$`)
)

type CreateInput struct {
	Name       string  `json:"name"`
	Slug       string  `json:"slug"`
	TaskPrefix *string `json:"task_prefix,omitempty"`
}

func (input CreateInput) Validate() error {
	if !validName(strings.TrimSpace(input.Name)) {
		return errors.New("invalid workspace name")
	}
	if len(input.Slug) > 80 || !slugPattern.MatchString(input.Slug) {
		return errors.New("invalid workspace slug")
	}
	if input.TaskPrefix != nil && !prefixPattern.MatchString(*input.TaskPrefix) {
		return errors.New("invalid task prefix")
	}
	return nil
}

// validName rejects NUL because PostgreSQL text cannot store it.
func validName(name string) bool {
	return name != "" && utf8.ValidString(name) && utf8.RuneCountInString(name) <= 80 && !strings.ContainsRune(name, 0)
}

func CanUpdateSettings(role string) bool { return role == "owner" || role == "admin" }

func CanChangeRole(actor, target, replacement string) bool {
	if actor == "owner" {
		return manageableRole(target, true) && manageableRole(replacement, true)
	}
	return actor == "admin" && manageableRole(target, false) && manageableRole(replacement, false)
}

func manageableRole(role string, allowAdmin bool) bool {
	return role == "member" || role == "viewer" || (allowAdmin && role == "admin")
}

func validateTemplate(template string) error {
	types, ids, numbers := strings.Count(template, "{type}"), strings.Count(template, "{task_id}"), strings.Count(template, "{task_number}")
	if len(template) > 128 || strings.Count(template, "{slug}") != 1 || types > 1 || ids > 1 || numbers > 1 || types+ids+numbers == 0 {
		return errors.New("invalid naming template placeholders")
	}
	literals := placeholder.Split(template, -1)
	for _, literal := range literals[1 : len(literals)-1] {
		if !strings.ContainsAny(literal, "-_/") {
			return errors.New("naming template placeholders need a separator")
		}
	}
	if len(strings.Join(literals, "")) > maxTemplateLiterals {
		return errors.New("naming template is too long")
	}
	sample := strings.NewReplacer("{task_id}", "REF-024.2", "{task_number}", "024", "{slug}", "sample", "{type}", "feature").Replace(template)
	if ValidateManualBranchName(sample) != nil {
		return errors.New("invalid naming template format")
	}
	return nil
}
