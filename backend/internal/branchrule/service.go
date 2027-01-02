package branchrule

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/repository"
)

// The largest save stays below the 16 KiB that the API and the proxy read.
const (
	maxBranches = 20
	maxPeople   = 20  // For one action on one branch.
	maxNamed    = 150 // For all actions of a repository.
	maxChanges  = 2000

	stateReads   = 5
	stateTimeout = 4 * time.Second
)

var (
	actions = []Action{Base, Merge, Delete}

	errStale  = &apperr.Conflict{Code: "version_conflict", Message: "The branch rules changed. Refresh and try again"}
	errPerson = &apperr.Conflict{Code: "branch_rule_person", Message: "A named person is not a member of the workspace"}
)

type Access interface {
	BranchTarget(ctx context.Context, actor, workspace, repository uuid.UUID, write bool) (repository.BranchTarget, error)
}

type Provider interface {
	// BranchRuleState answers "none", "present" or "missing".
	BranchRuleState(ctx context.Context, token, owner, repo, branch string) (string, error)
}

// Service reads and saves the branch rules of a repository.
type Service struct {
	pool     *pgxpool.Pool
	q        *sqlc.Queries
	access   Access
	provider Provider
	logger   *slog.Logger
}

func NewService(pool *pgxpool.Pool, access Access, provider Provider, logger *slog.Logger) *Service {
	return &Service{pool: pool, q: sqlc.New(pool), access: access, provider: provider, logger: logger}
}

type Person struct {
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
	AvatarURL *string   `json:"avatar_url"`
	Role      string    `json:"role"`
}

type Right struct {
	Role    string   `json:"role"`
	People  []Person `json:"people"`
	Allowed bool     `json:"allowed"` // For the caller.
}

type Rights struct {
	Base   Right `json:"base"`
	Merge  Right `json:"merge"`
	Delete Right `json:"delete"`
}

func (r *Rights) of(action Action) *Right {
	switch action {
	case Base:
		return &r.Base
	case Merge:
		return &r.Merge
	default:
		return &r.Delete
	}
}

type BranchRule struct {
	Name   string  `json:"name"`
	GitHub *string `json:"github"` // none, present, missing or unknown. Nil when nobody asked.
	Rights
}

type Rules struct {
	Version  int64        `json:"version"` // 0 while nothing is saved.
	Editable bool         `json:"editable"`
	Default  Rights       `json:"default"`
	Branches []BranchRule `json:"branches"`
}

type RightInput struct {
	Role   string      `json:"role"`
	People []uuid.UUID `json:"people"`
}

type RightsInput struct {
	Base   *RightInput `json:"base"`
	Merge  *RightInput `json:"merge"`
	Delete *RightInput `json:"delete"`
}

func (r RightsInput) all() []*RightInput { return []*RightInput{r.Base, r.Merge, r.Delete} }

type BranchInput struct {
	Name string `json:"name"`
	RightsInput
}

// Update replaces all rules of a repository.
type Update struct {
	Version  *int64        `json:"version"`
	Default  RightsInput   `json:"default"`
	Branches []BranchInput `json:"branches"`
}

func (u Update) validate() error {
	if u.Version == nil || *u.Version < 0 || u.Branches == nil || len(u.Branches) > maxBranches {
		return apperr.ErrInvalid
	}
	rights, names := u.Default.all(), map[string]bool{}
	for _, branch := range u.Branches {
		if !ValidBranchName(branch.Name) || names[branch.Name] {
			return apperr.ErrInvalid
		}
		names[branch.Name] = true
		rights = append(rights, branch.all()...)
	}
	total := 0
	for _, right := range rights {
		if right == nil || right.People == nil || len(right.People) > maxPeople || (strength[right.Role] == 0 && right.Role != "none") {
			return apperr.ErrInvalid
		}
		seen := map[uuid.UUID]bool{}
		for _, person := range right.People {
			if seen[person] {
				return apperr.ErrInvalid
			}
			seen[person] = true
		}
		total += len(right.People)
	}
	if total > maxNamed {
		return apperr.ErrInvalid
	}
	return nil
}

// load reads the version before the rules, so that a save in between makes the version outdated and not the rules.
func load(ctx context.Context, q *sqlc.Queries, workspace, repo uuid.UUID) (Rules, error) {
	version, err := q.GetBranchRulesVersion(ctx, sqlc.GetBranchRulesVersionParams{WorkspaceID: workspace, RepositoryID: repo})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Rules{}, err
	}
	rows, err := q.ListBranchRules(ctx, sqlc.ListBranchRulesParams{WorkspaceID: workspace, RepositoryID: repo})
	if err != nil {
		return Rules{}, err
	}
	named, err := q.ListBranchRulePeople(ctx, sqlc.ListBranchRulePeopleParams{WorkspaceID: workspace, RepositoryID: repo})
	if err != nil {
		return Rules{}, err
	}
	type key struct {
		rule   uuid.UUID
		action Action
	}
	people := map[key][]Person{}
	for _, row := range named {
		person := Person{ID: row.UserID, Username: row.Username, Role: row.Role}
		if row.AvatarUrl.Valid {
			person.AvatarURL = &row.AvatarUrl.String
		}
		at := key{row.RuleID, Action(row.Action)}
		people[at] = append(people[at], person)
	}
	right := func(rule uuid.UUID, action Action, role string) Right {
		return Right{Role: role, People: append([]Person{}, people[key{rule, action}]...)}
	}
	everyone := Right{Role: "member", People: []Person{}}
	rules := Rules{Version: version, Default: Rights{Base: everyone, Merge: everyone, Delete: everyone}, Branches: []BranchRule{}}
	for _, row := range rows {
		rights := Rights{Base: right(row.ID, Base, row.BaseRole), Merge: right(row.ID, Merge, row.MergeRole), Delete: right(row.ID, Delete, row.DeleteRole)}
		if row.BranchName.Valid {
			rules.Branches = append(rules.Branches, BranchRule{Name: row.BranchName.String, Rights: rights})
		} else {
			rules.Default = rights
		}
	}
	slices.SortFunc(rules.Branches, func(a, b BranchRule) int { return cmp.Compare(a.Name, b.Name) })
	return rules, nil
}

// answer fills in what depends on the caller.
func (r *Rules) answer(actor uuid.UUID, role string) {
	r.Editable = role == "owner"
	fill := func(rights *Rights) {
		for _, action := range actions {
			right := rights.of(action)
			named := slices.ContainsFunc(right.People, func(p Person) bool { return p.ID == actor })
			right.Allowed = Allowed(role, right.Role, named)
		}
	}
	fill(&r.Default)
	for i := range r.Branches {
		fill(&r.Branches[i].Rights)
	}
}

// open confirms with GitHub that the actor can read the repository.
func (s *Service) open(ctx context.Context, actor, repo uuid.UUID) (sqlc.GetMemberRepositoryRow, repository.BranchTarget, error) {
	row, err := s.q.GetMemberRepository(ctx, sqlc.GetMemberRepositoryParams{RepositoryID: repo, ActorID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, repository.BranchTarget{}, apperr.ErrNotFound
	}
	if err != nil {
		return row, repository.BranchTarget{}, err
	}
	target, err := s.access.BranchTarget(repository.WithLookupMemo(ctx), actor, row.WorkspaceID, repo, false)
	return row, target, err
}

// Get returns the rules. With github it also reads whether GitHub protects the named branches.
func (s *Service) Get(ctx context.Context, actor, repo uuid.UUID, github bool) (Rules, error) {
	row, target, err := s.open(ctx, actor, repo)
	if err != nil {
		return Rules{}, err
	}
	rules, err := load(ctx, s.q, row.WorkspaceID, repo)
	if err != nil {
		return Rules{}, err
	}
	rules.answer(actor, row.Role)
	if github {
		s.readStates(ctx, target, rules.Branches)
	}
	return rules, nil
}

// readStates only informs, so a failed read becomes "unknown".
func (s *Service) readStates(ctx context.Context, target repository.BranchTarget, branches []BranchRule) {
	ctx, cancel := context.WithTimeout(ctx, stateTimeout)
	defer cancel()
	slots := make(chan struct{}, stateReads)
	var group sync.WaitGroup
	for i := range branches {
		group.Go(func() {
			state := "unknown"
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
				if got, err := s.provider.BranchRuleState(ctx, target.Token, target.Remote.Owner, target.Remote.Name, branches[i].Name); err == nil {
					state = got
				}
			case <-ctx.Done():
			}
			branches[i].GitHub = &state
		})
	}
	group.Wait()
}

// Save replaces the rules. Only the Owner can, also when a rule excludes the Owner.
func (s *Service) Save(ctx context.Context, actor, repo uuid.UUID, input Update) (Rules, error) {
	if err := input.validate(); err != nil {
		return Rules{}, err
	}
	row, _, err := s.open(ctx, actor, repo)
	if err != nil {
		return Rules{}, err
	}
	space := row.WorkspaceID
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Rules{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.q.WithTx(tx)
	// Role changes and the actions that check a rule lock the same row.
	if _, err := q.LockWorkspace(ctx, space); errors.Is(err, pgx.ErrNoRows) {
		return Rules{}, apperr.ErrNotFound
	} else if err != nil {
		return Rules{}, err
	}
	role, err := q.GetActiveRole(ctx, sqlc.GetActiveRoleParams{WorkspaceID: space, UserID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return Rules{}, apperr.ErrNotFound
	}
	if err != nil {
		return Rules{}, err
	}
	if role != "owner" {
		return Rules{}, apperr.ErrForbidden
	}
	before, err := load(ctx, q, space, repo)
	if err != nil {
		return Rules{}, err
	}
	if before.Version != *input.Version {
		return Rules{}, errStale
	}
	if err := replace(ctx, q, space, repo, input); err != nil {
		return Rules{}, err
	}
	after, err := load(ctx, q, space, repo)
	if err != nil {
		return Rules{}, err
	}
	changes := describe(before, after)
	if changes == "" {
		before.answer(actor, role)
		return before, nil
	}
	after.Version = before.Version + 1
	if err := q.SaveBranchRulesVersion(ctx, sqlc.SaveBranchRulesVersionParams{RepositoryID: repo, WorkspaceID: space, Version: after.Version}); err != nil {
		return Rules{}, err
	}
	if err := activity.Record(ctx, q, activity.Entry{Workspace: space, Actor: actor, Action: "branch_rules.updated", ResourceType: "repository", Resource: repo, Repository: repo, Outcome: "success", Metadata: map[string]string{"changes": changes}}); err != nil {
		return Rules{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Rules{}, err
	}
	after.answer(actor, role)
	return after, nil
}

func replace(ctx context.Context, q *sqlc.Queries, space, repo uuid.UUID, input Update) error {
	if err := q.DeleteBranchRules(ctx, sqlc.DeleteBranchRulesParams{WorkspaceID: space, RepositoryID: repo}); err != nil {
		return err
	}
	people := sqlc.InsertBranchRulePeopleParams{WorkspaceID: space}
	insert := func(name string, rights RightsInput) error {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		for i, right := range rights.all() {
			for _, person := range right.People {
				people.RuleIds = append(people.RuleIds, id)
				people.Actions = append(people.Actions, string(actions[i]))
				people.UserIds = append(people.UserIds, person)
			}
		}
		return q.InsertBranchRule(ctx, sqlc.InsertBranchRuleParams{
			ID: id, WorkspaceID: space, RepositoryID: repo, BranchName: pgtype.Text{String: name, Valid: name != ""},
			BaseRole: rights.Base.Role, MergeRole: rights.Merge.Role, DeleteRole: rights.Delete.Role,
		})
	}
	if err := insert("", input.Default); err != nil {
		return err
	}
	for _, branch := range input.Branches {
		if err := insert(branch.Name, branch.RightsInput); err != nil {
			return err
		}
	}
	if len(people.UserIds) == 0 {
		return nil
	}
	added, err := q.InsertBranchRulePeople(ctx, people)
	if err == nil && added != int64(len(people.UserIds)) {
		return errPerson
	}
	return err
}

// describe lists the changed actions for the activity log, and is empty without a change. "*" stands for the other
// branches, and "default" for a branch without a rule of its own.
func describe(before, after Rules) string {
	var lines []string
	compare := func(name string, old, new *Rights) {
		for _, action := range actions {
			from, to := Right{Role: "default"}, Right{Role: "default"}
			if old != nil {
				from = *old.of(action)
			}
			if new != nil {
				to = *new.of(action)
			}
			var parts []string
			if from.Role != to.Role {
				parts = append(parts, from.Role+" -> "+to.Role)
			}
			parts = append(parts, missing("+", to.People, from.People)...)
			parts = append(parts, missing("-", from.People, to.People)...)
			if len(parts) > 0 {
				lines = append(lines, name+" "+string(action)+": "+strings.Join(parts, ", "))
			}
		}
	}
	compare("*", &before.Default, &after.Default)
	old, new, names := map[string]*Rights{}, map[string]*Rights{}, []string{}
	for i := range before.Branches {
		old[before.Branches[i].Name] = &before.Branches[i].Rights
		names = append(names, before.Branches[i].Name)
	}
	for i := range after.Branches {
		new[after.Branches[i].Name] = &after.Branches[i].Rights
		names = append(names, after.Branches[i].Name)
	}
	slices.Sort(names)
	for _, name := range slices.Compact(names) {
		compare(name, old[name], new[name])
	}
	text := []rune(strings.Join(lines, "\n"))
	if len(text) > maxChanges {
		return string(text[:maxChanges-1]) + "…"
	}
	return string(text)
}

// missing returns the people of a that b does not have.
func missing(sign string, a, b []Person) []string {
	var names []string
	for _, person := range a {
		if !slices.ContainsFunc(b, func(other Person) bool { return other.ID == person.ID }) {
			names = append(names, sign+person.Username)
		}
	}
	return names
}
