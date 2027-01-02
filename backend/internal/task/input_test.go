package task

import (
	"github.com/google/uuid"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeTaskMutations(t *testing.T) {
	for _, body := range []string{`null`, `{"status":null}`, `{"version":1,"unknown":true}`, `{"version":1,"title":null}`} {
		r := httptest.NewRequest("PATCH", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		var input UpdateInput
		if decodeMutation(httptest.NewRecorder(), r, &input, 96*1024, "due_date", "before_task_id") == nil {
			t.Errorf("accepted invalid mutation %s", body)
		}
	}
	r := httptest.NewRequest("PATCH", "/", strings.NewReader(`{"version":1,"due_date":null}`))
	r.Header.Set("Content-Type", "application/json")
	var input UpdateInput
	if err := decodeMutation(httptest.NewRecorder(), r, &input, 96*1024, "due_date", "before_task_id"); err != nil || string(input.DueDate) != "null" {
		t.Fatal("explicit nullable field must be preserved")
	}
}

func TestDecodeTaskMutationRequiresCanonicalIDs(t *testing.T) {
	const id = "01890a5d-ac96-774b-bcce-b302099a8057"
	decode := func(body string) error {
		r := httptest.NewRequest("PATCH", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		return decodeMutation(httptest.NewRecorder(), r, &UpdateInput{}, 96*1024, "due_date", "before_task_id")
	}
	for _, field := range []string{`"repository_id":"%"`, `"before_task_id":"%"`, `"assignee_ids":["%"]`} {
		for _, value := range []string{strings.ToUpper(id), strings.ReplaceAll(id, "-", ""), "{" + id + "}", "urn:uuid:" + id} {
			if body := `{"version":1,` + strings.Replace(field, "%", value, 1) + `}`; decode(body) == nil {
				t.Errorf("accepted %s", body)
			}
		}
		if body := `{"version":1,` + strings.Replace(field, "%", id, 1) + `}`; decode(body) != nil {
			t.Errorf("rejected %s", body)
		}
	}
	for _, body := range []string{`{"version":1,"before_task_id":null}`} {
		if decode(body) != nil {
			t.Errorf("rejected %s", body)
		}
	}
	if decode(`{"version":1,"Title":"Changed"}`) == nil {
		t.Error("accepted a field name that is not in the contract")
	}
}

func TestValidateTaskFields(t *testing.T) {
	repo, _ := uuid.NewV7()
	valid := CreateInput{RepositoryID: repo, Title: "Implement task board", Status: "todo", Priority: "medium", TaskType: "feature"}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*CreateInput){
		func(v *CreateInput) { v.Title = "   " },
		func(v *CreateInput) { v.Title = "bad\x00title" },
		func(v *CreateInput) { v.Status = "invalid" },
		func(v *CreateInput) { v.Priority = "invalid" },
		func(v *CreateInput) { v.TaskType = "invalid" },
		func(v *CreateInput) { v.RepositoryID = uuid.Nil },
		func(v *CreateInput) { v.AssigneeIDs = []uuid.UUID{repo, repo} },
		func(v *CreateInput) { date := "2026-02-30"; v.DueDate = &date },
	} {
		input := valid
		change(&input)
		if input.Validate() == nil {
			t.Errorf("accepted invalid input: %+v", input)
		}
	}
}

func TestTaskTypeRequiredOnCreate(t *testing.T) {
	repo := uuid.Must(uuid.NewV7())
	input := CreateInput{RepositoryID: repo, Title: "New task", Status: "todo", Priority: "medium"}
	if input.Validate() == nil {
		t.Fatal("accepted task without a type")
	}
	for _, taskType := range []string{"feature", "fix", "hotfix", "refactor", "docs", "test", "chore"} {
		input.TaskType = taskType
		if err := input.Validate(); err != nil {
			t.Fatalf("rejected %s: %v", taskType, err)
		}
	}
}

func TestTaskTypeUpdatePreservesLegacyAndTypedTasks(t *testing.T) {
	current := Task{RepositoryID: uuid.Must(uuid.NewV7()), Title: "Legacy", Status: "todo", Priority: "medium"}
	status := "done"
	update := UpdateInput{Version: 1, Status: &status}
	fields, _, err := update.apply(current)
	if err != nil || fields.TaskType != "" {
		t.Fatalf("legacy task update changed type or failed: %v", err)
	}
	fix := "fix"
	fields, _, err = (UpdateInput{Version: 1, TaskType: &fix}).apply(current)
	if err != nil || fields.TaskType != fix {
		t.Fatalf("task type update failed: %v", err)
	}
	current.TaskType = &fix
	fields, _, err = update.apply(current)
	if err != nil || fields.TaskType != fix {
		t.Fatalf("status update lost type: %v", err)
	}
	for _, invalid := range []string{"", "unknown"} {
		if _, _, err := (UpdateInput{Version: 1, TaskType: &invalid}).apply(current); err == nil {
			t.Fatalf("accepted invalid type %q", invalid)
		}
	}
}

func TestValidStatus(t *testing.T) {
	for _, value := range []string{"todo", "in_progress", "merged", "done"} {
		if !validStatus(value) {
			t.Errorf("rejected %s", value)
		}
	}
	for _, value := range []string{"", "Merged", "marge"} {
		if validStatus(value) {
			t.Errorf("accepted %q", value)
		}
	}
}

// Only a complete ID counts, so that a word such as "ref" does not match every task.
func TestSearchedNumber(t *testing.T) {
	for search, want := range map[string]int64{"REF-024": 24, "ref-24": 24, " Ref-1000 ": 1000, "REF-9007199254740991": 9007199254740991} {
		if got := searchedNumber(search, "REF"); !got.Valid || got.Int64 != want {
			t.Errorf("%q = %+v, want %d", search, got, want)
		}
	}
	for _, search := range []string{"", "ref", "REF-", "REF-0", "REF--1", "REF-+1", "REF-1a", "REF-024 login", "024", "APP-024", "feature/REF-024", "REF-99999999999999999999"} {
		if got := searchedNumber(search, "REF"); got.Valid {
			t.Errorf("%q = %d, want no number", search, got.Int64)
		}
	}
}
