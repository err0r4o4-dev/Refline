package branchrule

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"refline/backend/internal/apperr"
)

func people(count int) []uuid.UUID {
	ids := make([]uuid.UUID, count)
	for i := range ids {
		ids[i] = uuid.Must(uuid.NewV7())
	}
	return ids
}

func right(role string, named ...uuid.UUID) *RightInput {
	if named == nil {
		named = []uuid.UUID{}
	}
	return &RightInput{Role: role, People: named}
}

func rights() RightsInput {
	return RightsInput{Base: right("member"), Merge: right("member"), Delete: right("member")}
}

func update(edit func(*Update)) Update {
	version := int64(0)
	input := Update{Version: &version, Default: rights(), Branches: []BranchInput{{Name: "main", RightsInput: rights()}}}
	if edit != nil {
		edit(&input)
	}
	return input
}

func named(count int) []BranchInput {
	branches := make([]BranchInput, count)
	for i := range branches {
		branches[i] = BranchInput{Name: fmt.Sprintf("release/%d", i), RightsInput: rights()}
	}
	return branches
}

func TestUpdateValidation(t *testing.T) {
	person, negative := uuid.Must(uuid.NewV7()), int64(-1)
	for name, edit := range map[string]func(*Update){
		"no version":       func(u *Update) { u.Version = nil },
		"negative version": func(u *Update) { u.Version = &negative },
		"no branches":      func(u *Update) { u.Branches = nil },
		"missing action":   func(u *Update) { u.Default.Merge = nil },
		"missing people":   func(u *Update) { u.Branches[0].Delete = &RightInput{Role: "member"} },
		"unknown role":     func(u *Update) { u.Branches[0].Base = right("viewer") },
		"empty role":       func(u *Update) { u.Default.Base = right("") },
		"invalid name":     func(u *Update) { u.Branches[0].Name = "main..old" },
		"repeated name":    func(u *Update) { u.Branches = append(u.Branches, u.Branches[0]) },
		"21 branches":      func(u *Update) { u.Branches = named(21) },
		"21 people":        func(u *Update) { u.Default.Merge = right("none", people(21)...) },
		"repeated person":  func(u *Update) { u.Default.Merge = right("none", person, person) },
		"151 named rights": func(u *Update) {
			u.Branches = named(8)
			for i := range 7 {
				u.Branches[i].Merge = right("owner", people(20)...)
			}
			u.Branches[7].Merge = right("owner", people(11)...)
		},
	} {
		if err := update(edit).validate(); !errors.Is(err, apperr.ErrInvalid) {
			t.Errorf("%s = %v", name, err)
		}
	}
	for name, edit := range map[string]func(*Update){
		"plain":               nil,
		"only other branches": func(u *Update) { u.Branches = []BranchInput{} },
		"case matters":        func(u *Update) { u.Branches = append(u.Branches, BranchInput{Name: "Main", RightsInput: rights()}) },
		"one person in two actions": func(u *Update) {
			u.Default.Base, u.Default.Merge = right("none", person), right("none", person)
		},
	} {
		if err := update(edit).validate(); err != nil {
			t.Errorf("%s = %v", name, err)
		}
	}
}

// DecodeJSON and the frontend proxy read at most 16 KiB.
func TestLargestUpdateFitsTheRequestLimit(t *testing.T) {
	input := update(func(u *Update) {
		u.Branches = named(20)
		for i := range u.Branches {
			u.Branches[i].Name = fmt.Sprintf("%02d", i) + strings.Repeat("x", 253)
		}
		for i := range 7 {
			u.Branches[i].Merge = right("member", people(20)...)
		}
		u.Branches[7].Merge = right("member", people(10)...)
	})
	if err := input.validate(); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(input)
	if err != nil || len(body) >= 16*1024 {
		t.Fatalf("body has %d bytes, %v", len(body), err)
	}
}

func TestDescribeChanges(t *testing.T) {
	alice, bob := Person{ID: uuid.Must(uuid.NewV7()), Username: "alice"}, Person{ID: uuid.Must(uuid.NewV7()), Username: "bob"}
	plain := func() Rights {
		return Rights{Base: Right{Role: "member"}, Merge: Right{Role: "member"}, Delete: Right{Role: "member"}}
	}
	before := Rules{Default: plain(), Branches: []BranchRule{{Name: "main", Rights: plain()}, {Name: "old", Rights: plain()}}}
	before.Branches[0].Merge.People = []Person{bob}
	if got := describe(before, before); got != "" {
		t.Fatalf("no change = %q", got)
	}
	after := Rules{Default: plain(), Branches: []BranchRule{{Name: "develop", Rights: plain()}, {Name: "main", Rights: plain()}}}
	after.Default.Delete.Role = "admin"
	after.Branches[1].Merge = Right{Role: "admin", People: []Person{alice}}
	want := strings.Join([]string{
		"* delete: member -> admin",
		"develop base: default -> member", "develop merge: default -> member", "develop delete: default -> member",
		"main merge: member -> admin, +alice, -bob",
		"old base: member -> default", "old merge: member -> default", "old delete: member -> default",
	}, "\n")
	if got := describe(before, after); got != want {
		t.Fatalf("changes =\n%s", got)
	}
	after.Branches[1].Name = strings.Repeat("ย", 2500)
	if got := []rune(describe(before, after)); len(got) != 2000 || got[1999] != '…' {
		t.Fatalf("long changes have %d characters", len(got))
	}
}
