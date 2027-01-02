package task

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"refline/backend/internal/apperr"
	"refline/backend/internal/workspace"
)

type CreateInput struct {
	RepositoryID uuid.UUID   `json:"repository_id"`
	Title        string      `json:"title"`
	Description  string      `json:"description"`
	Status       string      `json:"status"`
	Priority     string      `json:"priority"`
	TaskType     string      `json:"task_type"`
	AssigneeIDs  []uuid.UUID `json:"assignee_ids"`
	DueDate      *string     `json:"due_date"`
}

func validText(value string, max int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= max && !strings.ContainsRune(value, 0)
}

// searchedNumber returns the task number when the search is a complete task ID, such as REF-024 or ref-24.
func searchedNumber(search, prefix string) pgtype.Int8 {
	name, digits, _ := strings.Cut(strings.TrimSpace(search), "-")
	number, err := strconv.ParseUint(digits, 10, 63)
	if err != nil || number == 0 || !strings.EqualFold(name, prefix) {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: int64(number), Valid: true}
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
	return value == "todo" || value == "in_progress" || value == "merged" || value == "done"
}

func validPriority(value string) bool {
	return value == "urgent" || value == "high" || value == "medium" || value == "low"
}

func (input CreateInput) Validate() error {
	if !workspace.ValidBranchType(input.TaskType) {
		return apperr.ErrInvalid
	}
	return input.validateFields()
}

func (input CreateInput) validateFields() error {
	if input.RepositoryID.Version() != 7 || strings.TrimSpace(input.Title) == "" || !validText(input.Title, 160) || !validText(input.Description, 6000) ||
		!validStatus(input.Status) || !validPriority(input.Priority) || !validIDs(input.AssigneeIDs) {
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

// UpdateInput uses raw JSON for nullable fields so omission preserves the value.
type UpdateInput struct {
	RepositoryID *uuid.UUID      `json:"repository_id"`
	Title        *string         `json:"title"`
	Description  *string         `json:"description"`
	Status       *string         `json:"status"`
	Priority     *string         `json:"priority"`
	TaskType     *string         `json:"task_type"`
	AssigneeIDs  *[]uuid.UUID    `json:"assignee_ids"`
	DueDate      json.RawMessage `json:"due_date"`
	BeforeTaskID json.RawMessage `json:"before_task_id"`
	Version      int64           `json:"version"`
}

type VersionInput struct {
	Version int64 `json:"version"`
}

func (input UpdateInput) apply(current Task) (CreateInput, *uuid.UUID, error) {
	result := CreateInput{RepositoryID: current.RepositoryID, Title: current.Title, Description: current.Description, Status: current.Status, Priority: current.Priority, AssigneeIDs: current.AssigneeIDs, DueDate: current.DueDate}
	if current.TaskType != nil {
		result.TaskType = *current.TaskType
	}
	if input.TaskType != nil {
		if !workspace.ValidBranchType(*input.TaskType) {
			return result, nil, apperr.ErrInvalid
		}
		result.TaskType = *input.TaskType
	}
	if input.RepositoryID != nil {
		result.RepositoryID = *input.RepositoryID
	}
	if input.Title != nil {
		result.Title = *input.Title
	}
	if input.Description != nil {
		result.Description = *input.Description
	}
	if input.Status != nil {
		result.Status = *input.Status
	}
	if input.Priority != nil {
		result.Priority = *input.Priority
	}
	if input.AssigneeIDs != nil {
		result.AssigneeIDs = *input.AssigneeIDs
	}
	if input.DueDate != nil && json.Unmarshal(input.DueDate, &result.DueDate) != nil {
		return result, nil, apperr.ErrInvalid
	}
	var before *uuid.UUID
	if input.BeforeTaskID != nil && json.Unmarshal(input.BeforeTaskID, &before) != nil {
		return result, nil, apperr.ErrInvalid
	}
	if before != nil && (before.Version() != 7 || *before == current.ID) {
		return result, nil, apperr.ErrInvalid
	}
	if input.Version < 1 || (input.RepositoryID == nil && input.Title == nil && input.Description == nil && input.Status == nil && input.Priority == nil && input.TaskType == nil && input.AssigneeIDs == nil && input.DueDate == nil && input.BeforeTaskID == nil) {
		return result, nil, apperr.ErrInvalid
	}
	return result, before, result.validateFields()
}
