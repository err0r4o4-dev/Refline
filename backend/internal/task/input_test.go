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

func TestValidateTaskFields(t *testing.T) {
	repo, _ := uuid.NewV7()
	valid := CreateInput{RepositoryID: repo, Title: "Implement task board", Status: "todo", Priority: "medium"}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*CreateInput){
		func(v *CreateInput) { v.Title = "   " },
		func(v *CreateInput) { v.Title = "bad\x00title" },
		func(v *CreateInput) { v.Status = "invalid" },
		func(v *CreateInput) { v.Priority = "invalid" },
		func(v *CreateInput) { v.RepositoryID = uuid.Nil },
		func(v *CreateInput) { v.AssigneeIDs = []uuid.UUID{repo, repo} },
		func(v *CreateInput) { v.LabelIDs = []uuid.UUID{uuid.New()} },
		func(v *CreateInput) { date := "2026-02-30"; v.DueDate = &date },
	} {
		input := valid
		change(&input)
		if input.Validate() == nil {
			t.Errorf("accepted invalid input: %+v", input)
		}
	}
}
