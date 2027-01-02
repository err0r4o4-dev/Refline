//go:build integration

package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/branch"
	"refline/backend/internal/branchrule"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/repository"
	"refline/backend/migrations"
)

type rulesFixture struct {
	*mergeFixture
	q *sqlc.Queries
}

func (f *rulesFixture) reset() {
	f.exec("DELETE FROM branch_rules")
	f.exec("DELETE FROM repository_branch_settings")
	f.exec("UPDATE workspace_members SET role='member' WHERE workspace_id=$1 AND user_id=$2", f.space, f.member.id)
}

// rule stores a rule for a branch, or for the other branches with an empty name.
func (f *rulesFixture) rule(t *testing.T, name, base, merge, remove string) uuid.UUID {
	t.Helper()
	id := newID(t)
	f.exec("INSERT INTO branch_rules(id,workspace_id,repository_id,branch_name,base_role,merge_role,delete_role) VALUES($1,$2,$3,NULLIF($4,''),$5,$6,$7)", id, f.space, f.repo, name, base, merge, remove)
	return id
}

func (f *rulesFixture) name(rule, user uuid.UUID, action branchrule.Action) {
	f.exec("INSERT INTO branch_rule_people(workspace_id,rule_id,action,user_id) VALUES($1,$2,$3,$4)", f.space, rule, string(action), user)
}

func (f *rulesFixture) check(actor uuid.UUID, name string, action branchrule.Action) error {
	return branchrule.Check(f.ctx, f.q, f.space, f.repo, actor, name, action)
}

// fixtureRuleStates is what GitHub reports for each branch. A branch that is not in it cannot be read.
type fixtureRuleStates map[string]string

func (s fixtureRuleStates) BranchRuleState(_ context.Context, token, owner, repo, branch string) (string, error) {
	if state, ok := s[branch]; ok && token != "" && owner == "acme" && repo == "api" {
		return state, nil
	}
	return "", apperr.ProviderUnavailable
}

func right(role string, people ...uuid.UUID) *branchrule.RightInput {
	return &branchrule.RightInput{Role: role, People: append([]uuid.UUID{}, people...)}
}

func rights(base, merge, remove *branchrule.RightInput) branchrule.RightsInput {
	return branchrule.RightsInput{Base: base, Merge: merge, Delete: remove}
}

func everyMember() branchrule.RightsInput {
	return rights(right("member"), right("member"), right("member"))
}

func (f *rulesFixture) path() string { return "repositories/" + f.repo.String() + "/branch-rules" }

func (f *rulesFixture) get(t *testing.T, c client, query string) branchrule.Rules {
	t.Helper()
	c.t = t
	return decode[branchrule.Rules](t, c.call("GET", f.path()+query, "", 200))
}

func (f *rulesFixture) save(t *testing.T, c client, version int64, other branchrule.RightsInput, want int, branches ...branchrule.BranchInput) []byte {
	t.Helper()
	body, err := json.Marshal(branchrule.Update{Version: &version, Default: other, Branches: append([]branchrule.BranchInput{}, branches...)})
	if err != nil {
		t.Fatal(err)
	}
	c.t = t
	return c.call("PUT", f.path(), string(body), want)
}

func deniedCode(err error) string {
	var denied *apperr.Denied
	if errors.As(err, &denied) {
		return denied.Code
	}
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func wantDenied(t *testing.T, err error) {
	t.Helper()
	if got := deniedCode(err); got != "branch_rule_denied" {
		t.Fatalf("error = %s, want branch_rule_denied", got)
	}
}

func TestBranchRulesDisposable(t *testing.T) {
	merges := newMergeFixture(t, "REFLINE_GITHUB_BRANCH_RULES_TEST_DATABASE_URL")
	f := &rulesFixture{mergeFixture: merges, q: sqlc.New(merges.pool)}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	require := auth.NewHandler(f.auth, false, logger).Require
	service := branchrule.NewService(f.pool, f.repositories, fixtureRuleStates{"main": "present", "develop": "none", "gone": "missing"}, logger)
	service.Register(f.router.(chi.Router), require)
	activity.NewService(f.pool, f.repositories, logger).Register(f.router.(chi.Router), require)
	actions := []branchrule.Action{branchrule.Base, branchrule.Merge, branchrule.Delete}
	allowed := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("refused: %v", err)
		}
	}

	t.Run("without rules", func(t *testing.T) {
		f.reset()
		for _, action := range actions {
			allowed(t, f.check(f.owner.id, "main", action))
			allowed(t, f.check(f.member.id, "main", action))
			wantDenied(t, f.check(f.viewer.id, "main", action))
			if err := f.check(f.outsider.id, "main", action); !errors.Is(err, apperr.ErrNotFound) {
				t.Fatalf("outsider = %v", err)
			}
		}
	})

	t.Run("the exact name wins", func(t *testing.T) {
		f.reset()
		f.rule(t, "", "none", "none", "none")
		f.rule(t, "main", "owner", "member", "admin")
		allowed(t, f.check(f.member.id, "main", branchrule.Merge))
		wantDenied(t, f.check(f.member.id, "main", branchrule.Base))
		wantDenied(t, f.check(f.member.id, "main", branchrule.Delete))
		allowed(t, f.check(f.owner.id, "main", branchrule.Base))
		for _, other := range []string{"develop", "Main", "main/next"} {
			wantDenied(t, f.check(f.member.id, other, branchrule.Merge))
			wantDenied(t, f.check(f.owner.id, other, branchrule.Merge))
		}
		f.exec("UPDATE workspace_members SET role='admin' WHERE workspace_id=$1 AND user_id=$2", f.space, f.member.id)
		allowed(t, f.check(f.member.id, "main", branchrule.Delete))
		wantDenied(t, f.check(f.member.id, "main", branchrule.Base))
	})

	t.Run("a named Member", func(t *testing.T) {
		f.reset()
		id := f.rule(t, "main", "owner", "owner", "none")
		f.name(id, f.member.id, branchrule.Merge)
		allowed(t, f.check(f.member.id, "main", branchrule.Merge))
		wantDenied(t, f.check(f.member.id, "main", branchrule.Base))
		wantDenied(t, f.check(f.member.id, "main", branchrule.Delete))
		allowed(t, f.check(f.member.id, "develop", branchrule.Delete))
	})

	t.Run("a named person who becomes Viewer", func(t *testing.T) {
		f.reset()
		id := f.rule(t, "main", "member", "member", "member")
		f.name(id, f.member.id, branchrule.Merge)
		f.exec("UPDATE workspace_members SET role='viewer' WHERE workspace_id=$1 AND user_id=$2", f.space, f.member.id)
		wantDenied(t, f.check(f.member.id, "main", branchrule.Merge))
	})

	t.Run("leaving ends the right", func(t *testing.T) {
		f.reset()
		id := f.rule(t, "main", "owner", "owner", "owner")
		f.name(id, f.member.id, branchrule.Merge)
		allowed(t, f.check(f.member.id, "main", branchrule.Merge))
		if err := f.q.RemoveMember(f.ctx, sqlc.RemoveMemberParams{WorkspaceID: f.space, UserID: f.member.id}); err != nil {
			t.Fatal(err)
		}
		if err := f.check(f.member.id, "main", branchrule.Merge); !errors.Is(err, apperr.ErrNotFound) {
			t.Fatalf("former member = %v", err)
		}
		if added, err := f.q.AddMember(f.ctx, sqlc.AddMemberParams{WorkspaceID: f.space, UserID: f.member.id, Role: "member"}); err != nil || added != 1 {
			t.Fatal(added, err)
		}
		if f.count("SELECT count(*) FROM branch_rule_people WHERE user_id=$1", f.member.id) != 0 {
			t.Fatal("the named right outlived the membership")
		}
		wantDenied(t, f.check(f.member.id, "main", branchrule.Merge))
		// A right from before the current membership does not count either.
		f.exec("INSERT INTO branch_rule_people(workspace_id,rule_id,action,user_id,created_at) VALUES($1,$2,'merge',$3,'2026-01-01')", f.space, id, f.member.id)
		wantDenied(t, f.check(f.member.id, "main", branchrule.Merge))
		allowed(t, f.check(f.member.id, "develop", branchrule.Merge))
	})

	t.Run("another workspace", func(t *testing.T) {
		f.reset()
		f.rule(t, "", "none", "none", "none")
		other := newID(t)
		// A workspace needs its owner in the same transaction.
		f.exec(`WITH space AS (INSERT INTO workspaces(id,name,slug,task_prefix) VALUES($1,'Other','other-rules','OTH') RETURNING id)
			INSERT INTO workspace_members(workspace_id,user_id,role) SELECT id,$2,'owner' FROM space`, other, f.owner.id)
		if err := branchrule.Check(f.ctx, f.q, other, f.repo, f.owner.id, "main", branchrule.Merge); err != nil {
			t.Fatalf("a rule of another workspace was used: %v", err)
		}
	})

	t.Run("only the Owner saves", func(t *testing.T) {
		f.reset()
		f.save(t, f.member, 0, everyMember(), 403)
		f.save(t, f.viewer, 0, everyMember(), 403)
		f.save(t, f.outsider, 0, everyMember(), 404)
		f.exec("UPDATE workspace_members SET role='admin' WHERE workspace_id=$1 AND user_id=$2", f.space, f.member.id)
		f.save(t, f.member, 0, rights(right("none"), right("none"), right("none")), 403)
		for _, reader := range []client{f.owner, f.member, f.viewer} {
			got := f.get(t, reader, "")
			if got.Editable != (reader.id == f.owner.id) || got.Version != 0 || len(got.Branches) != 0 || got.Default.Merge.Role != "member" || got.Default.Merge.Allowed == (reader.id == f.viewer.id) {
				t.Fatalf("rules = %+v", got)
			}
		}
		f.outsider.call("GET", f.path(), "", 404)
		f.owner.call("GET", "repositories/"+newID(t).String()+"/branch-rules", "", 404)
		f.owner.call("GET", "repositories/no-id/branch-rules", "", 400)
		f.owner.call("GET", f.path()+"?github=yes", "", 400)
		f.owner.call("PUT", f.path(), `{"version":0,"branches":[]}`, 400)
		f.owner.call("PUT", f.path(), `{"version":0,"extra":1}`, 400)
		if f.count("SELECT count(*) FROM branch_rules") != 0 {
			t.Fatal("a refused save stored rules")
		}
	})

	t.Run("no access on GitHub", func(t *testing.T) {
		f.reset()
		f.github.set(func() { delete(f.github.repos[101].access, 2) })
		defer f.github.set(func() { f.github.repos[101].access[2] = repository.Push })
		f.member.call("GET", f.path(), "", 404)
	})

	t.Run("save and read back", func(t *testing.T) {
		f.reset()
		saved := decode[branchrule.Rules](t, f.save(t, f.owner, 0, everyMember(), 200,
			branchrule.BranchInput{Name: "main", RightsInput: rights(right("admin"), right("owner", f.member.id, f.viewer.id), right("none"))},
			branchrule.BranchInput{Name: "develop", RightsInput: everyMember()}))
		if saved.Version != 1 || !saved.Editable || len(saved.Branches) != 2 || saved.Branches[0].Name != "develop" || saved.Branches[1].Name != "main" || saved.Branches[1].GitHub != nil {
			t.Fatalf("saved = %+v", saved)
		}
		for _, test := range []struct {
			reader              client
			base, merge, remove bool
		}{{f.owner, true, true, false}, {f.member, false, true, false}, {f.viewer, false, false, false}} {
			main := f.get(t, test.reader, "").Branches[1]
			if main.Base.Allowed != test.base || main.Merge.Allowed != test.merge || main.Delete.Allowed != test.remove {
				t.Fatalf("rights = %+v, want %+v", main, test)
			}
			if main.Base.Role != "admin" || main.Merge.Role != "owner" || main.Delete.Role != "none" || len(main.Merge.People) != 2 || main.Merge.People[0].Username != "admin" || main.Merge.People[0].Role != "member" || main.Merge.People[1].ID != f.viewer.id {
				t.Fatalf("rule = %+v", main)
			}
			for i, action := range actions {
				if err := f.check(test.reader.id, "main", action); (err == nil) != []bool{test.base, test.merge, test.remove}[i] {
					t.Fatalf("%s is shown differently than it is checked: %v", action, err)
				}
			}
		}
		// A shorter list removes the other rules.
		if got := decode[branchrule.Rules](t, f.save(t, f.owner, 1, everyMember(), 200)); got.Version != 2 || len(got.Branches) != 0 {
			t.Fatalf("rules = %+v", got)
		}
		allowed(t, f.check(f.member.id, "main", branchrule.Base))
	})

	t.Run("an outdated version", func(t *testing.T) {
		f.reset()
		f.save(t, f.owner, 0, rights(right("admin"), right("admin"), right("admin")), 200)
		f.save(t, f.owner, 1, rights(right("owner"), right("owner"), right("owner")), 200)
		if got := code(t, f.save(t, f.owner, 1, everyMember(), 409)); got != "version_conflict" {
			t.Fatal(got)
		}
		if got := f.get(t, f.owner, ""); got.Version != 2 || got.Default.Merge.Role != "owner" {
			t.Fatalf("rules = %+v", got)
		}
	})

	t.Run("two saves at the same time", func(t *testing.T) {
		f.reset()
		results := make(chan int, 2)
		for _, role := range []string{"admin", "owner"} {
			body := fmt.Sprintf(`{"version":0,"branches":[],"default":{"base":%[1]s,"merge":%[1]s,"delete":%[1]s}}`, `{"role":"`+role+`","people":[]}`)
			go func() { results <- f.owner.send("PUT", f.path(), body).Code }()
		}
		if first, second := <-results, <-results; first+second != 200+409 {
			t.Fatal(first, second)
		}
	})

	t.Run("a person who is not a member", func(t *testing.T) {
		f.reset()
		f.save(t, f.owner, 0, rights(right("member"), right("admin", f.member.id), right("member")), 200)
		if got := code(t, f.save(t, f.owner, 1, rights(right("member"), right("none", f.member.id, f.outsider.id), right("member")), 409)); got != "branch_rule_person" {
			t.Fatal(got)
		}
		if got := f.get(t, f.owner, ""); got.Version != 1 || got.Default.Merge.Role != "admin" || len(got.Default.Merge.People) != 1 {
			t.Fatalf("rules = %+v", got)
		}
	})

	t.Run("a person who left is not listed", func(t *testing.T) {
		f.reset()
		f.save(t, f.owner, 0, rights(right("member"), right("none", f.member.id), right("member")), 200)
		if err := f.q.RemoveMember(f.ctx, sqlc.RemoveMemberParams{WorkspaceID: f.space, UserID: f.member.id}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.q.AddMember(f.ctx, sqlc.AddMemberParams{WorkspaceID: f.space, UserID: f.member.id, Role: "member"}); err != nil {
			t.Fatal(err)
		}
		if got := f.get(t, f.owner, ""); len(got.Default.Merge.People) != 0 {
			t.Fatalf("rules = %+v", got)
		}
		// Naming the person again, from the current rules, gives the right again.
		f.save(t, f.owner, 2, rights(right("member"), right("none", f.member.id), right("member")), 200)
		allowed(t, f.check(f.member.id, "main", branchrule.Merge))
	})

	t.Run("rules from before someone left cannot be saved", func(t *testing.T) {
		member := sqlc.RemoveMemberParams{WorkspaceID: f.space, UserID: f.member.id}
		for name, remove := range map[string]func() error{
			"by hand":            func() error { return f.q.RemoveMember(f.ctx, member) },
			"lost GitHub access": func() error { return f.q.RemoveGitHubMember(f.ctx, sqlc.RemoveGitHubMemberParams(member)) },
			"not on the GitHub roster": func() error {
				return f.q.RemoveMissingGitHubMembers(f.ctx, sqlc.RemoveMissingGitHubMembersParams{WorkspaceID: f.space, PresentIds: []uuid.UUID{f.owner.id, f.viewer.id}})
			},
		} {
			t.Run(name, func(t *testing.T) {
				f.reset()
				named := rights(right("member"), right("none", f.member.id), right("none", f.member.id))
				f.save(t, f.owner, 0, named, 200)
				if err := remove(); err != nil {
					t.Fatal(err)
				}
				if got := f.get(t, f.owner, ""); got.Version != 2 {
					t.Fatalf("version = %d, want one step for the person who left", got.Version)
				}
				if _, err := f.q.AddMember(f.ctx, sqlc.AddMemberParams{WorkspaceID: f.space, UserID: f.member.id, Role: "member"}); err != nil {
					t.Fatal(err)
				}
				// The Owner changes something else on a page that still shows the person.
				named.Base = right("admin")
				if got := code(t, f.save(t, f.owner, 1, named, 409)); got != "version_conflict" {
					t.Fatal(got)
				}
				wantDenied(t, f.check(f.member.id, "main", branchrule.Merge))
			})
		}
	})

	t.Run("someone without a named right leaves", func(t *testing.T) {
		f.reset()
		f.save(t, f.owner, 0, rights(right("member"), right("none", f.owner.id), right("member")), 200)
		if err := f.q.RemoveMember(f.ctx, sqlc.RemoveMemberParams{WorkspaceID: f.space, UserID: f.member.id}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.q.AddMember(f.ctx, sqlc.AddMemberParams{WorkspaceID: f.space, UserID: f.member.id, Role: "member"}); err != nil {
			t.Fatal(err)
		}
		if got := f.get(t, f.owner, ""); got.Version != 1 || len(got.Default.Merge.People) != 1 {
			t.Fatalf("rules = %+v", got)
		}
	})

	t.Run("the Owner locks themselves out", func(t *testing.T) {
		f.reset()
		got := decode[branchrule.Rules](t, f.save(t, f.owner, 0, rights(right("none"), right("none"), right("none")), 200))
		if got.Default.Merge.Allowed || !got.Editable {
			t.Fatalf("rules = %+v", got)
		}
		wantDenied(t, f.check(f.owner.id, "main", branchrule.Merge))
		f.save(t, f.owner, 1, everyMember(), 200)
		allowed(t, f.check(f.owner.id, "main", branchrule.Merge))
	})

	t.Run("activity", func(t *testing.T) {
		f.reset()
		f.exec("DELETE FROM activity_logs WHERE action='branch_rules.updated'")
		main := branchrule.BranchInput{Name: "main", RightsInput: rights(right("member"), right("admin", f.member.id), right("member"))}
		f.save(t, f.owner, 0, everyMember(), 200, main)
		if got := decode[branchrule.Rules](t, f.save(t, f.owner, 1, everyMember(), 200, main)); got.Version != 1 {
			t.Fatalf("a save without changes has version %d", got.Version)
		}
		if f.events(f.repo, "branch_rules.updated") != 1 {
			t.Fatal("want one record")
		}
		list := func(c client) string {
			c.t = t
			return string(c.call("GET", "workspaces/"+f.space.String()+"/activity?resource_type=repository", "", 200))
		}
		if got := list(f.member); !strings.Contains(got, `main merge: default -\u003e admin, +admin`) && !strings.Contains(got, `main merge: default -> admin, +admin`) {
			t.Fatal(got)
		}
		f.github.set(func() { delete(f.github.repos[101].access, 2) })
		defer f.github.set(func() { f.github.repos[101].access[2] = repository.Push })
		if got := list(f.member); strings.Contains(got, "branch_rules.updated") {
			t.Fatal(got)
		}
	})

	t.Run("GitHub state", func(t *testing.T) {
		f.reset()
		var branches []branchrule.BranchInput
		for _, name := range []string{"broken", "develop", "gone", "main"} {
			branches = append(branches, branchrule.BranchInput{Name: name, RightsInput: everyMember()})
		}
		f.save(t, f.owner, 0, everyMember(), 200, branches...)
		for i, want := range []string{"unknown", "none", "missing", "present"} {
			if got := f.get(t, f.viewer, "?github=true").Branches[i]; got.GitHub == nil || *got.GitHub != want {
				t.Fatalf("%s = %v, want %s", got.Name, got.GitHub, want)
			}
		}
	})

	// enforce replaces the rules with these for the other branches.
	enforce := func(t *testing.T, base, merge, remove *branchrule.RightInput) {
		t.Helper()
		current, err := service.Get(f.ctx, f.owner.id, f.repo, false)
		if err == nil {
			_, err = service.Save(f.ctx, f.owner.id, f.repo, branchrule.Update{Version: &current.Version, Default: rights(base, merge, remove), Branches: []branchrule.BranchInput{}})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	attempts := func(id uuid.UUID, kind string) int {
		return f.count("SELECT count(*) FROM branch_actions WHERE branch_id=$1 AND kind=$2", id, kind)
	}

	t.Run("create", func(t *testing.T) {
		f.reset()
		task := newID(t)
		f.tasks++
		f.exec(`INSERT INTO tasks(id,workspace_id,repository_id,task_number,title,priority,position,created_by) VALUES($1,$2,$3,$4,'Login','high',$4,$5)`, task, f.space, f.repo, f.tasks, f.owner.id)
		create := func(kind string) error {
			_, _, err := f.creation.Create(f.ctx, f.member.id, task, uuid.New(), branch.CreateInput{RepositoryID: f.repo, BaseBranch: "main", BranchName: fmt.Sprintf("%s/%03d-login", kind, f.tasks)})
			return err
		}
		calls := f.pulls.calls
		refused := func(err error) {
			t.Helper()
			wantDenied(t, err)
			if f.count("SELECT count(*) FROM branches WHERE task_id=$1", task) != 0 || f.pulls.calls != calls {
				t.Fatal("a refused branch was recorded or sent to GitHub")
			}
		}
		enforce(t, right("admin"), right("member"), right("member"))
		f.pulls.onLookup = func() { t.Error("GitHub was asked before the rule") }
		refused(create("feature"))
		f.pulls.onLookup = func() { enforce(t, right("admin"), right("member"), right("member")) }
		enforce(t, right("admin", f.member.id), right("none"), right("none"))
		refused(create("feature"))
		enforce(t, right("admin", f.member.id), right("none"), right("none"))
		allowed(t, create("feature"))
	})

	t.Run("merge", func(t *testing.T) {
		f.reset()
		id := f.branch(t)
		enforce(t, right("none"), right("owner"), right("none"))
		f.open(t, id)
		f.pulls.beforeRead = func() { t.Error("GitHub was asked before the rule") }
		_, err := f.merge(id)
		wantDenied(t, err)
		f.pulls.beforeRead = nil
		if f.pulls.merges != 0 || attempts(id, "merge") != 0 {
			t.Fatal("a refused merge was recorded or sent to GitHub")
		}
		result, _, err := f.service.Merge(f.ctx, f.owner.id, id, uuid.New(), "merge", headSHA, "Login (#1)", "Summary of changes")
		if err != nil || result.Action.Status != "succeeded" {
			t.Fatalf("merge = %+v, %v", result, err)
		}
	})

	t.Run("a rule changes during the merge", func(t *testing.T) {
		f.reset()
		id := f.branch(t)
		f.open(t, id)
		f.pulls.beforeRead = func() { enforce(t, right("member"), right("owner"), right("member")) }
		_, err := f.merge(id)
		wantDenied(t, err)
		if f.pulls.merges != 0 || attempts(id, "merge") != 0 {
			t.Fatal("a refused merge was recorded or sent to GitHub")
		}
	})

	// A save that is not finished yet keeps a merge waiting, and the merge then follows the new rule.
	t.Run("a merge waits for a save", func(t *testing.T) {
		f.reset()
		id := f.branch(t)
		f.open(t, id)
		tx, err := f.pool.Begin(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(f.ctx)
		if _, err := f.q.WithTx(tx).LockWorkspace(f.ctx, f.space); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(f.ctx, "INSERT INTO branch_rules(id,workspace_id,repository_id,base_role,merge_role,delete_role) VALUES($1,$2,$3,'member','owner','member')", newID(t), f.space, f.repo); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { _, err := f.merge(id); done <- err }()
		for waited := 0; f.count("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'") == 0; waited++ {
			select {
			case err := <-done:
				t.Fatalf("the merge did not wait: %v", err)
			case <-time.After(20 * time.Millisecond):
			}
			if waited > 250 {
				t.Fatal("the merge never reached the lock")
			}
		}
		if err := tx.Commit(f.ctx); err != nil {
			t.Fatal(err)
		}
		wantDenied(t, <-done)
		if f.pulls.merges != 0 || attempts(id, "merge") != 0 {
			t.Fatal("a refused merge was recorded or sent to GitHub")
		}
	})

	t.Run("delete", func(t *testing.T) {
		f.reset()
		id := f.branch(t)
		name := fmt.Sprintf("feature/%03d-login", f.tasks)
		remove := func() (branch.ActionResult, error) {
			result, _, err := f.service.Delete(f.ctx, f.member.id, id, uuid.New(), headSHA, name)
			return result, err
		}
		refused := func(err error) {
			t.Helper()
			wantDenied(t, err)
			if f.pulls.deletes != 0 || attempts(id, "delete") != 0 {
				t.Fatal("a refused deletion was recorded or sent to GitHub")
			}
		}
		enforce(t, right("member"), right("member"), right("admin"))
		f.pulls.onUse = func() { t.Error("GitHub was asked before the rule") }
		_, err := remove()
		refused(err)
		enforce(t, right("none"), right("none"), right("none", f.member.id))
		f.pulls.onUse = func() { enforce(t, right("member"), right("member"), right("admin")) }
		_, err = remove()
		refused(err)
		enforce(t, right("none"), right("none"), right("none", f.member.id))
		if result, err := remove(); err != nil || result.Branch.DeletedAt == nil {
			t.Fatalf("delete = %+v, %v", result, err)
		}
		// Restoring undoes a deletion and has no rule.
		enforce(t, right("none"), right("none"), right("none"))
		if result, _, err := f.service.Restore(f.ctx, f.member.id, id, uuid.New(), headSHA); err != nil || result.Branch.DeletedAt != nil {
			t.Fatalf("restore = %+v, %v", result, err)
		}
	})

	t.Run("a lost answer", func(t *testing.T) {
		f.reset()
		id := f.branch(t)
		f.open(t, id)
		key := uuid.New()
		merge := func(key uuid.UUID) (branch.ActionResult, error) {
			result, _, err := f.service.Merge(f.ctx, f.member.id, id, key, "merge", headSHA, "Login (#1)", "Summary of changes")
			return result, err
		}
		f.pulls.loseResponse = true
		if lost, err := merge(key); err != nil || lost.Action.Status != "unknown" {
			t.Fatalf("lost = %+v, %v", lost, err)
		}
		enforce(t, right("none"), right("none"), right("none"))
		if again, err := merge(key); err != nil || again.Action.Status != "succeeded" {
			t.Fatalf("again = %+v, %v", again, err)
		}
		_, err := merge(uuid.New())
		wantDenied(t, err)
		if f.pulls.merges != 1 {
			t.Fatalf("%d merges", f.pulls.merges)
		}
	})

	t.Run("a merge on GitHub", func(t *testing.T) {
		f.reset()
		enforce(t, right("none"), right("none"), right("none"))
		id := f.branch(t)
		now := time.Now().UTC()
		e := pullEvent{action: "closed", head: fmt.Sprintf("feature/%03d-login", f.tasks), base: "main", state: "closed", merged: true, mergedBy: 1, sha: headSHA, number: 7001, installation: 11, repo: 101, headRepo: 101, created: now, updated: now.Add(time.Minute)}
		f.deliver("pull_request", uuid.NewString(), e.body(), f.secret, 202)
		if f.count("SELECT count(*) FROM pull_requests WHERE branch_id=$1 AND state='merged'", id) != 1 {
			t.Fatal("the merge was not recorded")
		}
	})

	t.Run("HTTP", func(t *testing.T) {
		f.reset()
		id := f.branch(t)
		f.open(t, id)
		enforce(t, right("member"), right("owner"), right("member"))
		c := f.member
		c.t = t
		body := c.call("POST", "branches/"+id.String()+"/merge", `{"method":"merge","head_sha":"`+headSHA+`","commit_title":"Login (#1)","commit_message":"Summary of changes"}`, 403, "Idempotency-Key", uuid.NewString())
		if got := code(t, body); got != "branch_rule_denied" {
			t.Fatal(got)
		}
	})

	// Last, because it removes and recreates the tables.
	t.Run("migration", func(t *testing.T) {
		db, err := sql.Open("pgx", f.pool.Config().ConnString())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		migrator, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := migrator.DownTo(f.ctx, 26); err != nil {
			t.Fatal("rollback", err)
		}
		f.pool.Reset()
		if f.count("SELECT count(*) FROM information_schema.tables WHERE table_name IN ('repository_branch_settings','branch_rules','branch_rule_people')") != 0 {
			t.Fatal("rollback left tables behind")
		}
		if _, err := migrator.Up(f.ctx); err != nil {
			t.Fatal("repeat", err)
		}
		f.pool.Reset()
		allowed(t, f.check(f.member.id, "main", branchrule.Merge))
	})
}
