package task

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"refline/backend/internal/apperr"
)

type CreateInput struct {
	RepositoryID uuid.UUID   `json:"repository_id"`
	Title        string      `json:"title"`
	Description  string      `json:"description"`
	Status       string      `json:"status"`
	Priority     string      `json:"priority"`
	AssigneeIDs  []uuid.UUID `json:"assignee_ids"`
	LabelIDs     []uuid.UUID `json:"label_ids"`
	DueDate      *string     `json:"due_date"`
}

func validText(value string, max int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= max && !strings.ContainsRune(value, 0)
}

func validIDs(ids []uuid.UUID) bool {
	if len(ids) > 50 {
		return false
	}
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if id.Version() != 7 || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

func validStatus(value string) bool {
	return value == "todo" || value == "in_progress" || value == "done"
}

func validPriority(value string) bool {
	return value == "urgent" || value == "high" || value == "medium" || value == "low"
}

func (input CreateInput) Validate() error {
	if input.RepositoryID.Version() != 7 || strings.TrimSpace(input.Title) == "" || !validText(input.Title, 160) || !validText(input.Description, 6000) ||
		!validStatus(input.Status) || !validPriority(input.Priority) || !validIDs(input.AssigneeIDs) || !validIDs(input.LabelIDs) {
		return apperr.ErrInvalid
	}
	if input.DueDate != nil {
		date, err := time.Parse(time.DateOnly, *input.DueDate)
		if err != nil || date.Year() < 1 || date.Format(time.DateOnly) != *input.DueDate {
			return apperr.ErrInvalid
		}
	}
	return nil
}
