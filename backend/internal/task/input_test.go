package task

import (
	"github.com/google/uuid"
	"testing"
)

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
