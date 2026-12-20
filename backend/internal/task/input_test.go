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
	for _, field := range []string{`"repository_id":"%"`, `"before_task_id":"%"`, `"assignee_ids":["%"]`, `"label_ids":["%"]`} {
		for _, value := range []string{strings.ToUpper(id), strings.ReplaceAll(id, "-", ""), "{" + id + "}", "urn:uuid:" + id} {
			if body := `{"version":1,` + strings.Replace(field, "%", value, 1) + `}`; decode(body) == nil {
				t.Errorf("accepted %s", body)
			}
		}
		if body := `{"version":1,` + strings.Replace(field, "%", id, 1) + `}`; decode(body) != nil {
			t.Errorf("rejected %s", body)
		}
	}
	for _, body := range []string{`{"version":1,"before_task_id":null}`, `{"version":1,"label_ids":[]}`} {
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
