# Branch Rules Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. Subagents need the user's explicit permission.

**Goal:** An Owner sets, per branch, which roles and people can use it as a base, merge into it and delete it, and the API enforces this for every task branch.

**Architecture:** A new Go package `branchrule` owns the rules: storage, the single permission check, and the GET/PUT endpoints. `branch` calls that check before GitHub work and again inside the transaction that reserves an attempt. The frontend reads the caller's rights from the API and only disables controls; it never decides.

**Tech Stack:** Go, Chi, pgx, sqlc, Goose, PostgreSQL 18, go-github v93, Next.js, TanStack Query, Vitest. No new dependency.

**Spec:** [Release and branch rules](../specs/2027-01-02-release-and-branch-rules-design.md), step 1 only. The release path, the **Release into** column, the release warning and the Released label belong to step 2.

## Global Constraints

- No commit, push or branch change without the user's instruction. Each task ends with a diff review instead.
- Never edit generated code: `backend/internal/database/sqlc/`, `frontend/src/lib/api-types.ts`.
- Without saved rules, every existing behavior and test stays the same.
- A rule never replaces the role matrix or the GitHub push check. A Viewer is always refused.
- Roles for an action: `owner`, `admin`, `member`, `none`. `none` allows only named people, which also excludes an Owner who is not named. The Owner can still edit the rules.
- Branch names match exactly, including case. No patterns.
- Limits: 20 named branches per repository, 20 people per action, 150 named rights per repository.
- Refusal by a rule: 403 `branch_rule_denied`. Outdated save: 409 `version_conflict`.
- All GitHub calls use the person's own token. No database transaction is open during a GitHub call.
- UI text in English and Thai. Both themes; 360, 390 and 1280 pixels; keyboard, visible focus and reduced motion. Use existing components and motion tokens.

## Review Focus

1. A named person is later changed to Viewer: every action is refused (Task 1).
2. A person leaves and joins again: the old right stays gone (Task 1).
3. The Owner picks `none` and names nobody: the Owner is refused too, and can still change the rule (Tasks 1 and 2).
4. The rules cannot be loaded in the browser: controls stay enabled and the API decides (Task 4).
5. The default branch is not allowed as a base: the dialog does not preselect it (Task 4).

## File Structure

| File | Responsibility |
| --- | --- |
| `backend/migrations/00027_branch_rules.sql` | Tables |
| `backend/queries/branch_rule.sql` | Queries |
| `backend/internal/branchrule/policy.go` | Actions, `Allowed`, `Check`, `ValidBranchName` |
| `backend/internal/branchrule/service.go` | Read and save |
| `backend/internal/branchrule/http.go` | Routes and decoding |
| `backend/internal/database/branch_rules_integration_test.go` | All database tests of this feature |
| `frontend/src/features/branches/branch-rules.ts` | Types, `useBranchRules`, `denial` |
| `frontend/src/features/workspace/branch-rules-settings.tsx` | Settings tab |
| `frontend/src/features/workspace/branch-right-dialog.tsx` | Dialog for one action of one branch |

---

### Task 1: Storage and the permission check

**Files:**
- Create: `backend/migrations/00027_branch_rules.sql`, `backend/queries/branch_rule.sql`, `backend/internal/branchrule/policy.go`, `backend/internal/branchrule/policy_test.go`, `backend/internal/database/branch_rules_integration_test.go`
- Modify: `backend/internal/apperr/` (the file with `Conflict`), `backend/internal/branch/input.go` and callers of `validBase`, `tests/foundation-smoke.ps1:59`

**Interfaces produced:**

```go
package branchrule

type Action string
const (
	Base   Action = "base"
	Merge  Action = "merge"
	Delete Action = "delete"
)

func ValidBranchName(name string) bool                 // moved from branch.validBase
func Allowed(role, minimum string, named bool) bool
// Check returns nil, apperr.ErrNotFound for a non-member, or *apperr.Denied. q may belong to a transaction.
func Check(ctx context.Context, q *sqlc.Queries, workspace, repository, actor uuid.UUID, branch string, action Action) error

package apperr
type Denied struct{ Code, Message string }             // Error() = Code; Unwrap() = ErrForbidden
```

- [ ] **Step 1: Write the failing policy test**

`TestAllowed` is a table over `Allowed(role, minimum, named)`:

| role | owner | admin | member | none | none, named | owner, named |
| --- | --- | --- | --- | --- | --- | --- |
| owner | yes | yes | yes | no | yes | yes |
| admin | no | yes | yes | no | yes | yes |
| member | no | no | yes | no | yes | yes |
| viewer | no | no | no | no | no | no |

An unknown role or minimum is refused, also when named. In `apperr`, `TestWriteDenied` asserts status 403, the given code, and `errors.Is(err, ErrForbidden)`.

- [ ] **Step 2: Run** `go test ./internal/branchrule ./internal/apperr` in `backend`. Expected: build failure, `Allowed` and `Denied` undefined.

- [ ] **Step 3: Implement `policy.go` and `apperr.Denied`**

`Write` maps `*Denied` to 403 before the `ErrForbidden` case. Move `validBase` to `ValidBranchName` unchanged, and move its test cases with it. `Check` uses the query `BranchRight` and returns `&apperr.Denied{Code: "branch_rule_denied", Message: "A branch rule does not allow this"}`.

- [ ] **Step 4: Write the migration**

```sql
-- +goose Up
CREATE TABLE repository_branch_settings (
    repository_id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL,
    version bigint NOT NULL CHECK (version > 0),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES repositories(workspace_id, id)
);

-- A rule without a name covers all branches that have no rule of their own.
CREATE TABLE branch_rules (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL,
    repository_id uuid NOT NULL,
    branch_name text CHECK (char_length(branch_name) BETWEEN 1 AND 255),
    base_role text NOT NULL CHECK (base_role IN ('owner', 'admin', 'member', 'none')),
    merge_role text NOT NULL CHECK (merge_role IN ('owner', 'admin', 'member', 'none')),
    delete_role text NOT NULL CHECK (delete_role IN ('owner', 'admin', 'member', 'none')),
    UNIQUE NULLS NOT DISTINCT (repository_id, branch_name),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES repositories(workspace_id, id)
);

CREATE TABLE branch_rule_people (
    workspace_id uuid NOT NULL,
    rule_id uuid NOT NULL,
    action text NOT NULL CHECK (action IN ('base', 'merge', 'delete')),
    user_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (rule_id, action, user_id),
    FOREIGN KEY (workspace_id, rule_id) REFERENCES branch_rules(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, user_id) REFERENCES workspace_members(workspace_id, user_id)
);
CREATE INDEX branch_rule_people_member_idx ON branch_rule_people(workspace_id, user_id);

-- +goose Down
DROP TABLE branch_rule_people;
DROP TABLE branch_rules;
DROP TABLE repository_branch_settings;
```

- [ ] **Step 5: Write the query `BranchRight`** and generate with `docker run --rm -v "${PWD}/backend:/src" -w /src sqlc/sqlc:1.31.1 generate` from the repository root.

```sql
-- name: BranchRight :one
-- The rule of the branch comes first, then the one for other branches. Without both, every Member has the right.
-- A named right from before the current membership does not count.
SELECT m.role, COALESCE(rule.minimum, 'member')::text AS minimum,
    EXISTS (SELECT 1 FROM branch_rule_people p WHERE p.rule_id = rule.id AND p.action = sqlc.arg(action)::text
        AND p.user_id = m.user_id AND p.created_at >= m.joined_at)::boolean AS named
FROM workspace_members m
LEFT JOIN LATERAL (
    SELECT r.id, CASE sqlc.arg(action)::text WHEN 'base' THEN r.base_role WHEN 'merge' THEN r.merge_role WHEN 'delete' THEN r.delete_role ELSE 'none' END AS minimum
    FROM branch_rules r
    WHERE r.workspace_id = m.workspace_id AND r.repository_id = sqlc.arg(repository_id)
      AND (r.branch_name = sqlc.arg(branch_name)::text OR r.branch_name IS NULL)
    ORDER BY r.branch_name IS NULL LIMIT 1
) rule ON true
WHERE m.workspace_id = sqlc.arg(workspace_id) AND m.user_id = sqlc.arg(actor_id) AND m.removed_at IS NULL;
```

- [ ] **Step 6: Write the integration test `TestBranchRulesDisposable`**

Use `newMergeFixture(t, "REFLINE_GITHUB_BRANCH_RULES_TEST_DATABASE_URL")` and add `'BRANCH_RULES'` to `$githubSuites`. Insert rules with SQL and call `branchrule.Check`. Subtests:

- `without rules`: Owner and Member are allowed for all actions, Viewer gets `branch_rule_denied`, outsider gets `ErrNotFound`.
- `the exact name wins`: Other branches `none`, `main` merge `member`: Member may merge into `main`, not into `develop`. `Main` follows Other branches.
- `a named Member`: `main` merge `owner` plus Member: allowed for merge, refused for base and delete.
- `a named person who becomes Viewer`: refused.
- `leaving ends the right`: remove the Member and add them again with the queries `RemoveMember` and `AddMember`: refused, while the row in `branch_rule_people` still exists.
- `another workspace`: a rule of one workspace never changes the answer in another.
- `migration`: down to 26 removes the three tables and up again succeeds.

- [ ] **Step 7: Run** `go test ./...` and `go vet ./...` in `backend`, then `./tests/foundation-smoke.ps1` from the root (needs Docker and free ports). Expected: PASS, and the output lists `TestBranchRulesDisposable` without SKIP.

- [ ] **Step 8: Review** `git status` and `git diff`. Only the files above changed, and the generated code matches `sqlc diff`.

---

### Task 2: Read and save rules

**Files:**
- Create: `backend/internal/branchrule/service.go`, `http.go`, `service_test.go`
- Modify: `backend/internal/github/api.go` and `api_test.go`, `backend/queries/branch_rule.sql`, `backend/cmd/api/main.go`, `backend/cmd/api/limits_test.go`, `docs/openapi.yaml`, `frontend/src/lib/auth-proxy.ts` and its test, `frontend/src/features/activity/activity-feed.tsx` and its test, both message files
- Generated: `frontend/src/lib/api-types.ts`

**Interfaces**

Consumes: Task 1; `repository.Service.BranchTarget(ctx, actor, workspace, repository, false)`; query `GetMemberRepository`.

```go
type Access interface {
	BranchTarget(ctx context.Context, actor, workspace, repository uuid.UUID, write bool) (repository.BranchTarget, error)
}
type Provider interface {
	// BranchRuleState answers "none", "present" or "missing".
	BranchRuleState(ctx context.Context, token, owner, repo, branch string) (string, error)
}
func NewService(pool *pgxpool.Pool, access Access, provider Provider, logger *slog.Logger) *Service
func (s *Service) Get(ctx context.Context, actor, repository uuid.UUID, github bool) (Rules, error)
func (s *Service) Save(ctx context.Context, actor, repository uuid.UUID, input Update) (Rules, error)
func (s *Service) Register(r chi.Router, authenticate func(http.Handler) http.Handler)
```

HTTP contract, with schemas `BranchRules`, `BranchRule`, `BranchRight`, `BranchRulePerson` and `BranchRulesUpdate`:

```text
GET /repositories/{repository_id}/branch-rules[?github=true]
200 { "version": 0, "editable": true,
      "default":  { "base": Right, "merge": Right, "delete": Right },
      "branches": [ { "name": "main", "github": "none|present|missing|unknown" | null,
                      "base": Right, "merge": Right, "delete": Right } ] }
Right  = { "role": "owner|admin|member|none", "people": [Person], "allowed": true }
Person = { "id": uuid, "username": string, "avatar_url": string|null, "role": "owner|admin|member|viewer" }

PUT /repositories/{repository_id}/branch-rules        (CSRF token)
{ "version": 0, "default": { "base": {"role": "member", "people": [uuid]}, ... },
  "branches": [ { "name": "main", "base": ..., "merge": ..., "delete": ... } ] }
200 BranchRules    400 invalid_input    403 forbidden    404    409 version_conflict | branch_rule_person
```

`allowed` is the answer for the caller. `version` is 0 while nothing is saved. `branches` is sorted by name.

- [ ] **Step 1: Write failing unit tests** for validation of `Update` in `service_test.go`. Refused with `ErrInvalid`: an unknown role, an invalid or repeated branch name, 21 branches, 21 people for one action, a person twice in one action, 151 named rights in total, a missing action, a negative version. Accepted: exactly 20 branches, and 150 rights. Also assert that the largest accepted body, with 255-character names, encodes to less than 16 KiB, which is the limit of `DecodeJSON` and the proxy.

- [ ] **Step 2: Write failing adapter tests** for `BranchRuleState` in `api_test.go`, in the style of the existing tests: 404 is `missing`; `protected: true` is `present` without a second request; unprotected with one ruleset rule is `present`; unprotected with an empty list is `none`; 500 is an error.

- [ ] **Step 3: Implement.** Decisions:
  - `BranchRuleState` uses `GetBranch`, then `ListRulesForBranchIter` only if the branch is not protected.
  - Both service methods read the workspace with `GetMemberRepository`, then call `BranchTarget` once with `repository.WithLookupMemo`, so a person without GitHub access gets 404.
  - `github=true` reads the state of the named branches, at most 5 at a time and 4 seconds in total. A failed read is `unknown` and never fails the request. Otherwise `github` is null.
  - `Get` leaves out named people whose right no longer counts.
  - `Save` opens its transaction after the GitHub call: `LockWorkspace`, role must be `owner`, compare `version`, every named person must be an active member (else 409 `branch_rule_person`), delete and insert all rules, write `version + 1`. `editable` is true only for the Owner.
  - The same transaction records the activity `branch_rules.updated`: resource type `repository`, resource and repository ID set, metadata `changes` with one line per changed action, for example `main merge: member -> admin, +alice, -bob`. `Other branches` is written as `*`. Cut at 2,000 characters. A save without changes records nothing and keeps the version.
  - Routes use the 11-second timeout and `CountUser` with 120 reads and 30 writes.

- [ ] **Step 4: Wire it up.** Register the service in `main.go`. In `limits_test.go` add it to `services()` and add two entries to `countedRoutes`: 120 for GET, 30 for PUT. Add `['repositories/:id/branch-rules',['GET','PUT']]` to the proxy, with a test that DELETE answers 405. Add the action to the activity feed: English `changed the branch rules`, Thai `เปลี่ยนกฎของ branch`.

- [ ] **Step 5: Add integration subtests** to `TestBranchRulesDisposable`:
  - `only the Owner saves`: Admin, Member and Viewer get 403 and can read; outsider gets 404.
  - `save and read back`: names, roles, people and `allowed` per caller; `version` goes from 0 to 1.
  - `an outdated version`: two saves with version 1, the second gets `version_conflict` and changes nothing.
  - `a person who is not a member`: `branch_rule_person`, and nothing is saved.
  - `the Owner locks themselves out`: `none` without people, `allowed` is false, and a second save still works.
  - `activity`: one record for a change, none for an identical save. A Member without repository access does not see it.
  - `GitHub state`: `missing`, `present` and `unknown` are shown, and a failing provider still answers 200.

- [ ] **Step 6: Update OpenAPI and generate types.** Operations `getBranchRules` and `saveBranchRules`. Add `branch_rule_denied` to the descriptions of the 403 answers of `createBranch`, `mergeBranch` and `deleteBranch`.

```powershell
npm --prefix tools/openapi run validate
npm --prefix tools/openapi run generate
npm --prefix tools/openapi run check-types
```

- [ ] **Step 7: Run** `go test ./...`, `go vet ./...`, `pnpm --dir frontend test`, `pnpm --dir frontend typecheck` and `./tests/foundation-smoke.ps1`. Expected: PASS. Review the diff.

---

### Task 3: Enforce the rules

**Files:**
- Modify: `backend/internal/branch/creation.go`, `merge.go`, `delete.go`
- Test: `backend/internal/database/branch_rules_integration_test.go`

**Interfaces consumed:** `branchrule.Check` and its actions.

| Operation | Action and branch | First check | Second check |
| --- | --- | --- | --- |
| `CreationService.Create` | `Base`, `input.BaseBranch` | After the first `BranchTarget`, before the first `BranchRef` | In `reserve`, after `lockContext` |
| `MergeService.Merge` | `Merge`, `b.row.BaseBranch` | After `replay`, before `reconcile` | In `reserve`, after `lockContext` |
| `MergeService.Delete` | `Delete`, `b.row.BranchName` | After `replay`, before `reconcile` | In `reserve`, after `lockContext` |

`Open`, `Restore`, suggestions, webhooks and the reconciliation of unknown results have no rule check.

- [ ] **Step 1: Write failing integration subtests.** Save rules through `branchrule.Service.Save`.
  - `create`: base `main` needs `admin`. The Member gets `branch_rule_denied`, no row in `branches` and no provider call to create a ref. After being named, the same Member succeeds.
  - `merge`: merge into `main` needs `owner`. The Member can open the pull request but not merge it; `f.pulls.merges` stays 0 and no `branch_actions` row with kind `merge` exists. The Owner can merge.
  - `delete`: Other branches delete `admin`. The Member is refused, `f.pulls.deletes` stays 0.
  - `a rule changes during the merge`: change the rule in the provider hook `beforeRead`, after the first check. The merge is refused and `f.pulls.merges` stays 0.
  - `a lost answer`: merge with `loseResponse`, then forbid merging. The same key returns the recorded result, a new key is refused.
  - `a merge on GitHub`: with merging forbidden for everyone, `ApplyEvent` still records the merge.
  - `HTTP`: `POST /branches/{id}/merge` answers 403 with the code `branch_rule_denied`.

- [ ] **Step 2: Run** `./tests/foundation-smoke.ps1`. Expected: the new subtests fail because the operations succeed.

- [ ] **Step 3: Implement the six checks** as in the table.

- [ ] **Step 4: Run** `go test ./...`, `go vet ./...` and `./tests/foundation-smoke.ps1`. Expected: PASS, including all earlier merge, deletion and restore suites without changes to them. Review the diff.

---

### Task 4: Explain refusals where people work

**Files:**
- Create: `frontend/src/features/branches/branch-rules.ts`, `branch-rules.test.ts`
- Modify: `merge-dialog.tsx`, `delete-branch-dialog.tsx`, `branch-name-dialog.tsx`, `branches-panel.tsx` in `frontend/src/features/branches/`, `frontend/src/features/tasks/tasks-panel.tsx`, both message files, and the tests of these components

**Interfaces produced:**

```ts
export type BranchRules=components['schemas']['BranchRules'];
export type RuleAction='base'|'merge'|'delete';
export function useBranchRules(userId:string,repositoryId:string|undefined):UseQueryResult<BranchRules>; // key ['branch-rules',userId,repositoryId]
export function ruleFor(rules:BranchRules,branch:string):BranchRules['default'];       // exact name, else default
// The reason as text, or undefined if allowed or while the rules are unknown.
export function denial(t:Translate,rules:BranchRules|undefined,branch:string,action:RuleAction):string|undefined;
```

`MergeDialog` and `DeleteBranchDialog` get the optional prop `denied?:string` from their parent, so that they send no extra request. `BranchNameDialog` calls `useBranchRules` itself, because its repository can change.

Copy. `{who}` joins the role text and the usernames with a comma, or is `rules.who.none`:

| Key | English | Thai |
| --- | --- | --- |
| `rules.denied.base` | You cannot create a branch from {branch}. Allowed: {who}. | คุณสร้าง branch จาก {branch} ไม่ได้ ผู้ที่ทำได้: {who} |
| `rules.denied.merge` | You cannot merge into {branch}. Allowed: {who}. | คุณ merge เข้า {branch} ไม่ได้ ผู้ที่ทำได้: {who} |
| `rules.denied.delete` | You cannot delete {branch}. Allowed: {who}. | คุณลบ {branch} ไม่ได้ ผู้ที่ทำได้: {who} |
| `rules.who.owner` | Owner | เจ้าของ |
| `rules.who.admin` | Owner and Admin | เจ้าของและผู้ดูแล |
| `rules.who.member` | Owner, Admin and Member | เจ้าของ ผู้ดูแล และสมาชิก |
| `rules.who.none` | no one | ไม่มีใคร |
| `merge.error.branch_rule_denied` | A branch rule does not allow this. | กฎของ branch นี้ไม่อนุญาตให้ทำรายการนี้ |

- [ ] **Step 1: Write failing tests.**
  - `branch-rules.test.ts`: `ruleFor` prefers the exact name and treats `Main` as another branch; `denial` is undefined without rules and when allowed; the text lists the role and the names, and uses `no one` for `none` without people.
  - Merge dialog with `denied`: the reason is visible text, the merge button is disabled and points to the reason with `aria-describedby`, and **Open pull request** still works.
  - Delete dialog with `denied`: the reason is visible and the delete button is disabled.
  - Create dialog: options that are not allowed are disabled. A default branch that is not allowed is not preselected and the reason is shown. When the rules request fails, the default branch is preselected and creating works.
  - A 403 `branch_rule_denied` from the API shows the explanation in all three dialogs.

- [ ] **Step 2: Run** `pnpm --dir frontend test`. Expected: the new tests fail.

- [ ] **Step 3: Implement.** The parents read the rules only while a dialog is open. In the create dialog the base is `baseChoice`, else the default branch if it is allowed, else empty. Where existing test mocks reject unknown requests, add an answer for `branch-rules`; do not change their assertions.

- [ ] **Step 4: Run** `pnpm --dir frontend test`, `lint` and `typecheck`. Expected: PASS. Review the diff.

---

### Task 5: Settings tab

**Files:**
- Create: `frontend/src/features/workspace/branch-rules-settings.tsx`, `branch-rules-settings.test.tsx`, `branch-right-dialog.tsx`
- Modify: `frontend/src/features/workspace/settings-panel.tsx`, `frontend/src/app/globals.css`, both message files

**Interfaces consumed:** Task 2 API, `BranchRules` from Task 4. Produces `BranchRulesSettings(props:PanelProps)`.

Behavior:

- Tab **Branch rules** (Thai **กฎของ branch**) with the `branch` icon, after Integrations. Everyone can read it. Without `editable` there are no controls, and the text says that only the Owner can change the rules.
- A table with the columns Branch, Use as base, Merge into, Delete, and the last row **Other branches**. Below 768 pixels, the existing breakpoint, each row is a card with labeled values. An older workspace with several repositories selects one first.
- Each cell is a button with the role and `+n` for named people. It opens `BranchRightDialog`: four role options as radio buttons, and people from the members list without Viewers. A named person who is now a Viewer stays listed with the note that the right has no effect.
- **Add branch** offers the branches on GitHub that have no row. The new row starts as a copy of Other branches. A row can be removed, and then Other branches applies.
- Changes stay in a draft until **Save**, which sends everything with `version`. **Discard changes** returns to the saved rules.
- On `version_conflict` the draft stays visible, with the text that someone else changed the rules and the button **Load current rules**.
- A branch that is `missing` on GitHub gets a chip with that text.
- Always visible: `These rules apply in Refline. People with push access can still change branches on GitHub.` / `กฎเหล่านี้มีผลเฉพาะใน Refline ผู้ที่มีสิทธิ์ push ยังแก้ branch บน GitHub ได้โดยตรง`. For a named branch with state `none`, add that GitHub has no rule for it. For `present`, add that the GitHub rule may not limit direct changes. Never call a branch fully protected.
- Loading, saving, saved (toast) and error states. Hover, `:active` and `:focus-visible` on every control, 100 to 200 ms with the existing tokens, and no movement with reduced motion.

- [ ] **Step 1: Write failing tests:** a Member sees values without controls; the Owner changes merge for `main` to Admin plus one person, and the PUT body equals the full set with the loaded `version`; Save is disabled without changes; a Viewer is not offered as a person; adding and removing a branch; `version_conflict` keeps the draft until Load current rules; the note about GitHub is always present; `missing`, `none` and `present` show their texts.
- [ ] **Step 2: Run** `pnpm --dir frontend test branch-rules-settings`. Expected: FAIL, module not found.
- [ ] **Step 3: Implement.** Read with `?github=true`, and after a save also invalidate `['branch-rules']` and `['activity']`.
- [ ] **Step 4: Run** `pnpm --dir frontend test`, `lint`, `typecheck` and `build`. Expected: PASS. Review the diff.

---

### Task 6: End-to-end checks, documents and review

**Files:**
- Modify: `tests/domain-e2e.mjs`, `tests/domain-browser.mjs`, the Go fixture of the domain scenario if it needs the new provider method, `tests/auth-visual.mjs` if its pages request the rules
- Modify: `docs/PRD.md` (R20 Branch rules, and the base and merge wording of R08, R13 and R16), `docs/SECURITY.md` (role matrix, limits of enforcement), `docs/DATABASE.md`, `docs/ARCHITECTURE.md`, `docs/DESIGN_SYSTEM.md`, `docs/PLANS.md` (release and undo notes), `TODO.md`

- [ ] **Step 1: Extend the API scenario,** before the first branch is created: read the rules (version 0); a Member's PUT gets 403; the Owner sets base `main` to `admin`; the Member's create gets 403 `branch_rule_denied`; the Owner names the Member; the existing create then succeeds. Every documented operation needs an exchange, so this also covers `getBranchRules` and `saveBranchRules`.
- [ ] **Step 2: Extend the browser scenario:** the Owner changes a rule with the keyboard, the Member sees the reason in the merge dialog, in English and Thai, both themes, at 1280, 390 and 360 pixels without horizontal overflow, and with reduced motion.
- [ ] **Step 3: Update the documents.** Describe only what is implemented. The `TODO.md` entry keeps the review, live checks and release open.
- [ ] **Step 4: Run all gates** and record the real output: the commands in `AGENTS.md`, `sqlc diff`, the OpenAPI commands from Task 2, `./tests/foundation-smoke.ps1` and `./tests/domain-e2e.ps1`.
- [ ] **Step 5: Independent review.** Required before production, because this changes authorization. Ask the user for permission to use a separate reviewer. Give it the design, the diff and the test output. Triage every finding. Until then, report the review as open.
- [ ] **Step 6: Hand over.** Commit and release only on the user's instruction. Release order: migration 00027, API, frontend. Undo: frontend, API, migration 00027. After an undo, every Member can merge into every branch again.
