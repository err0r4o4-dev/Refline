# Phase 10 Step 1: Merge Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A member can open a pull request for a branch created by Refline, review its changes and conflicts, and merge it from the task.

**Architecture:** A new `MergeService` in `backend/internal/branch` follows the existing branch creation pattern: check access, reserve a durable action, call GitHub once, record the confirmed result, and reconcile unknown results by reading GitHub. `pull_requests` mirrors GitHub, and `branch_actions` stores each attempt. The frontend adds one dialog opened from the branch card.

**Tech Stack:** Go, chi, pgx, sqlc, goose, PostgreSQL 18, go-github v93, Next.js, TanStack Query, Vitest, OpenAPI.

**Spec:** `docs/superpowers/specs/2026-12-23-merge-through-pull-requests-design.md`

## Global Constraints

- CI results, webhook events, branch deletion and notifications belong to steps 2 to 5. Do not add them here, except the `delete` action kind and `branches.deleted_at`, which are part of migration 00012.
- Use the acting user's token. Require Owner, Admin or Member plus GitHub push access for both mutations.
- No database transaction stays open during a GitHub call.
- Never report `merged` without GitHub's confirmation.
- Send the reviewed title to GitHub. Never send the task description.
- Keep the 11-second handler timeout. Record outcomes with a separate 3-second context, as `CreationService.Create` does.
- Return at most 100 commits and 100 files.
- Never log or return provider error text.
- Add text in both `en.ts` and `th.ts`. Follow existing motion tokens, 100 to 200 ms, with reduced motion support.
- No new dependency.
- Do not run git index, history or branch operations unless the user instructs it. This plan has no commit steps for that reason.
- Use only fake providers and disposable databases.

## Review Focus

- A new branch with no commits: show "nothing to merge yet" instead of a provider error. (Tasks 5 and 7)
- A commit pushed while the dialog is open: refuse with `head_changed` and reload the changes. (Tasks 5 and 7)
- GitHub merged but the response was lost: show the merge after a reload, and never call merge twice. (Task 5)
- The App has not been granted the new permissions: explain it on this feature only. (Tasks 5 and 7)
- A pull request already opened on GitHub for the same branch and base: adopt it. (Task 5)

## File Structure

| File | Change |
| --- | --- |
| `backend/internal/github/api.go` | Remove debug logging |
| `backend/internal/repository/lookup_memo.go` | New. Per-request reuse of provider reads |
| `backend/internal/repository/pull_request.go` | New. Provider data types |
| `backend/internal/github/pull_request.go` | New. GitHub adapter |
| `backend/migrations/00012_pull_requests.sql` | New |
| `backend/queries/pull_request.sql` | New. Regenerates `internal/database/sqlc` |
| `backend/internal/branch/merge.go` | New. Open and merge |
| `backend/internal/branch/merge_read.go` | New. View and reconciliation |
| `backend/internal/branch/merge_http.go` | New. Handlers |
| `backend/internal/branch/creation.go`, `creation_read.go` | `Operation` gains `pull_request` and `deleted_at` |
| `docs/openapi.yaml`, `frontend/src/lib/api-types.ts` | Contract and generated types |
| `frontend/src/features/branches/merge-dialog.tsx` | New |
| `frontend/src/features/branches/branch-operation.tsx`, `tasks/tasks-panel.tsx`, `activity/activity-feed.tsx` | Entry point, Done offer, labels |

## Test commands

Unit tests run from `backend` with `go test ./...`. Integration tests need a disposable PostgreSQL database and are run by `./tests/foundation-smoke.ps1`, which sets the `REFLINE_*_TEST_DATABASE_URL` variables. Domain E2E is `./tests/domain-e2e.ps1` after a frontend build. Below, "run integration" means `./tests/foundation-smoke.ps1` from the repository root in `pwsh`. Read the script before the first run and confirm that it touches only its own containers.

---

### Task 1: Remove debug logging (B9)

**Files:**
- Modify: `backend/internal/github/api.go` (`Installations`, about line 77)
- Test: `backend/internal/github/api_test.go`

- [ ] **Step 1: Write the failing test** `TestInstallationsLogsNoProviderText`. Set `slog.SetDefault` to a JSON handler over a buffer and restore it in cleanup. Return 403 with `{"message":"private-detail"}` from `apiFixture`, then assert:

```go
if !errors.Is(err, apperr.ProviderDenied) || logs.Len() != 0 {
	t.Fatalf("err = %v, logs = %q", err, logs.String())
}
```

- [ ] **Step 2: Run** `go test ./internal/github -run TestInstallationsLogsNoProviderText -v`. Expected: FAIL with a log line.
- [ ] **Step 3: Delete the `TEMPORARY DEBUG` block** and the unused `fmt` and `log/slog` imports. Keep `return nil, failure(err)`.
- [ ] **Step 4: Run** `go test ./internal/github`. Expected: PASS.

### Task 2: Reuse GitHub lookups within one request (P3)

Creating a branch makes 12 GitHub calls: three access lookups of three calls each, two ref reads and one create. The first two lookups are identical. The third is the recheck before the mutation and must stay live.

**Files:**
- Create: `backend/internal/repository/lookup_memo.go`, `lookup_memo_test.go`
- Modify: `backend/internal/repository/service.go` (`NewService` wraps its provider), `backend/internal/branch/creation.go` (`Create`)
- Test: `backend/internal/database/phase07_integration_test.go`

**Interfaces:**
- Produces:
  - `func WithLookupMemo(ctx context.Context) context.Context`
  - `func ForgetLookups(ctx context.Context)`: no effect without a memo

- [ ] **Step 1: Write failing unit tests** using a counting fake `Provider`:
  - `TestLookupMemoReusesSuccess`: two `LookupInstalled` calls with one memo context make 3 provider calls in total.
  - `TestLookupMemoIsOptIn`: without `WithLookupMemo`, they make 6.
  - `TestForgetLookupsReadsAgain`: a permission lowered between the calls is seen after `ForgetLookups`.
  - `TestLookupMemoSkipsErrorsAndTokens`: a failed call is retried, and a second token never receives the first token's result.
- [ ] **Step 2: Run** `go test ./internal/repository -run LookupMemo -v`. Expected: FAIL, undefined functions.
- [ ] **Step 3: Implement** a mutex-protected map in the context and a `Provider` wrapper that covers `Installations`, `InstallationRepositories` and `Repository`. Key by method, token and arguments, and store successes only. The wrapper must still expose the optional `CommitAuthors` capability when the wrapped provider has it, because `Service` detects it with a type assertion.
- [ ] **Step 4: Use it in `Create`.** Start with `ctx = repository.WithLookupMemo(ctx)`, and call `repository.ForgetLookups(ctx)` immediately before the second `BranchTarget`.
- [ ] **Step 5: Extend the integration test.** Count provider calls in `fakeGitHub`. A successful create in the primary repository must make 6 access calls instead of 9. The existing tests that revoke access during `onLookup` must still return 403 and 404.
- [ ] **Step 6: Run** `go test ./...`, then run integration. Expected: PASS.

This task changes when authorization data is read, so it needs independent review.

### Task 3: Storage

**Files:**
- Create: `backend/migrations/00012_pull_requests.sql`, `backend/queries/pull_request.sql`
- Test: `backend/internal/database/phase10_integration_test.go`

**Interfaces:**
- Produces sqlc methods: `ReserveBranchAction` (returns no row on any conflict), `GetBranchActionByKey`, `ActiveBranchAction`, `FinishBranchAction` (only from `pending` or `unknown`), `UpsertPullRequest`, `CurrentPullRequest` (open first, then newest), `CurrentPullRequests` (by branch IDs).

- [ ] **Step 1: Write the migration.**

```sql
-- +goose Up
ALTER TABLE branches ADD COLUMN deleted_at timestamptz;
ALTER TABLE branches ADD CONSTRAINT branches_workspace_id_key UNIQUE (workspace_id, id);

CREATE TABLE pull_requests (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    branch_id uuid NOT NULL,
    repository_id uuid NOT NULL,
    number bigint NOT NULL CHECK (number > 0),
    state text NOT NULL CHECK (state IN ('open', 'merged', 'closed')),
    head_sha text NOT NULL CHECK (head_sha ~ '^[0-9a-f]{40}$'),
    merge_sha text CHECK (merge_sha ~ '^[0-9a-f]{40}$'),
    merged_at timestamptz,
    merged_by uuid REFERENCES users(id),
    provider_updated_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((state = 'merged') = (merged_at IS NOT NULL)),
    CHECK (state = 'merged' OR (merge_sha IS NULL AND merged_by IS NULL)),
    UNIQUE (repository_id, number),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, branch_id) REFERENCES branches(workspace_id, id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES repositories(workspace_id, id)
);
CREATE UNIQUE INDEX pull_requests_open_idx ON pull_requests(branch_id) WHERE state = 'open';
CREATE INDEX pull_requests_branch_idx ON pull_requests(workspace_id, branch_id, id DESC);

CREATE TABLE branch_actions (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    branch_id uuid NOT NULL,
    pull_request_id uuid,
    kind text NOT NULL CHECK (kind IN ('open_pr', 'merge', 'delete')),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'succeeded', 'failed', 'unknown')),
    expected_sha text CHECK (expected_sha ~ '^[0-9a-f]{40}$'),
    method text CHECK (method IN ('merge', 'squash', 'rebase')),
    idempotency_key uuid NOT NULL,
    request_fingerprint bytea NOT NULL CHECK (octet_length(request_fingerprint) = 32),
    error_code text CHECK (char_length(error_code) BETWEEN 1 AND 80),
    requested_by uuid NOT NULL,
    attempted_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((kind = 'merge') = (method IS NOT NULL)),
    CHECK (kind = 'open_pr' OR (pull_request_id IS NOT NULL AND expected_sha IS NOT NULL)),
    UNIQUE (workspace_id, idempotency_key),
    FOREIGN KEY (workspace_id, branch_id) REFERENCES branches(workspace_id, id),
    FOREIGN KEY (workspace_id, pull_request_id) REFERENCES pull_requests(workspace_id, id),
    FOREIGN KEY (workspace_id, requested_by) REFERENCES workspace_members(workspace_id, user_id)
);
CREATE UNIQUE INDEX branch_actions_active_idx ON branch_actions(branch_id) WHERE status IN ('pending', 'unknown');
CREATE INDEX branch_actions_branch_idx ON branch_actions(workspace_id, branch_id, id DESC);

-- +goose Down
DROP TABLE branch_actions;
DROP TABLE pull_requests;
ALTER TABLE branches DROP CONSTRAINT branches_workspace_id_key;
ALTER TABLE branches DROP COLUMN deleted_at;
```

- [ ] **Step 2: Write the queries.** `UpsertPullRequest` conflicts on `(repository_id, number)`. It must never change a `merged` row, and must ignore a `provider_updated_at` older than the stored one. When it ignores an update, it returns the stored row.
- [ ] **Step 3: Generate** from the repository root: `docker run --rm -v "${PWD}/backend:/src" -w /src sqlc/sqlc:1.31.1 generate`. Expected: a new `pull_request.sql.go`.
- [ ] **Step 4: Write integration tests.** Follow the up, down, up pattern of the epoch migration test. Assert that a second open pull request for one branch, a second active action for one branch, and a branch from another workspace are rejected (`23505`, `23505`, `23503`). Assert that a late `open` update leaves a merged row unchanged. Register the test's database variable in `tests/foundation-smoke.ps1`.
- [ ] **Step 5: Run integration.** Expected: PASS.

### Task 4: GitHub adapter

**Files:**
- Create: `backend/internal/repository/pull_request.go`, `backend/internal/github/pull_request.go`, `pull_request_test.go`
- Modify: `backend/internal/apperr/errors.go`

**Interfaces:**
- Produces in `repository`:

```go
type PullRequest struct {
	Number                             int64
	Open, Merged                       bool
	Mergeable                          *bool // nil while GitHub is calculating
	HeadSHA, HeadBranch, BaseBranch    string
	HeadRepositoryID                   int64
	MergeSHA                           string // empty unless Merged
	MergedAt                           time.Time
	MergedBy                           int64 // GitHub user ID, 0 if unknown
	UpdatedAt                          time.Time
	Commits, Files                     int
}
type Commit struct{ SHA, Title, Author string }
type ChangedFile struct {
	Path, Status         string
	Additions, Deletions int
}
type Changes struct {
	HeadSHA                string
	Commits                []Commit
	Files                  []ChangedFile
	TotalCommits           int
	TotalFiles             int
	FilesTruncated         bool
}
```

- Produces on `*github.API`. Every method starts with `ctx, token, owner, repo string`:
  - `PullRequest(..., number int64) (repository.PullRequest, error)`
  - `FindOpenPullRequest(..., head, base string) (repository.PullRequest, error)`: `ProviderNotFound` if none
  - `CreatePullRequest(..., head, base, title string) (repository.PullRequest, error)`
  - `MergePullRequest(..., number int64, method, headSHA string) (mergeSHA string, err error)`
  - `Compare(..., base, head string) (repository.Changes, error)`
  - `PullRequestChanges(..., number int64) (repository.Changes, error)`
  - `MergeMethods(...) ([]string, error)`: in the order `merge`, `squash`, `rebase`
- Produces in `apperr`: `ProviderBlocked Provider = "blocked"` and `ProviderStale Provider = "stale"`. Both count as `Refused`.

- [ ] **Step 1: Write failing table tests** with `apiFixture`. Assert the method, path, query and body of each request, and:

| Case | Expected |
| --- | --- |
| Merge 200 with `merged: true` and a valid SHA | The SHA |
| Merge 200 with `merged: false` or an invalid SHA | `ProviderUnavailable` |
| Merge 405, 409, 403, 502 | `ProviderBlocked`, `ProviderStale`, `ProviderDenied`, `ProviderUnavailable` |
| Merge request body | Contains `sha` and `merge_method` |
| Pull request with `mergeable: null` | `Mergeable == nil` |
| Unmerged pull request with `merge_commit_sha` | `MergeSHA == ""`, because GitHub reports a test commit there |
| Create 201 with a different head or base | `ProviderUnavailable` |
| Create 422 | `ProviderRejected` |
| Find | Query has `head=acme:feature/x`, `base=main`, `state=open` |
| Compare with 300 files | 100 files and `FilesTruncated` |
| 409 from any other method | Still `ProviderRejected` |

- [ ] **Step 2: Run** `go test ./internal/github -run PullRequest -v`. Expected: FAIL.
- [ ] **Step 3: Implement.** Map 405 and 409 only inside `MergePullRequest`, so other callers keep today's behavior. Validate SHAs as `refSHA` does. Commit titles are the first line, cut to 200 characters.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.

### Task 5: Merge service

**Files:**
- Create: `backend/internal/branch/merge.go`, `merge_read.go`
- Modify: `backend/internal/branch/creation.go`, `creation_read.go`
- Test: `backend/internal/database/phase10_integration_test.go`

**Interfaces:**
- Consumes: Tasks 2 to 4, and existing `CreationAccess`, `lockContext`, `writeRole`, `validSHA`, `currentProofs`.
- Produces:

```go
type PullRequestView struct {
	Number   int64      `json:"number"`
	State    string     `json:"state"`
	HeadSHA  string     `json:"head_sha"`
	HTMLURL  string     `json:"html_url"`
	MergedAt *time.Time `json:"merged_at"`
	MergedBy *uuid.UUID `json:"merged_by"`
}
type Action struct {
	ID        uuid.UUID `json:"id"`
	Kind      string    `json:"kind"`
	Status    string    `json:"status"`
	ErrorCode *string   `json:"error_code"`
}
type MergeView struct {
	Branch       Operation `json:"branch"`
	Action       *Action   `json:"action"`       // latest action
	HeadSHA      string    `json:"head_sha"`
	Mergeability string    `json:"mergeability"` // none, checking, clean, conflict
	Methods      []string  `json:"methods"`
	Changes      *Changes  `json:"changes"`      // nil when not requested
}
type ActionResult struct {
	Action Action    `json:"action"`
	Branch Operation `json:"branch"`
}
func NewMergeService(pool *pgxpool.Pool, access CreationAccess, provider PullRequestProvider, logger *slog.Logger) *MergeService
func (s *MergeService) View(ctx context.Context, actor, branchID uuid.UUID, changes bool) (MergeView, error)
func (s *MergeService) Open(ctx context.Context, actor, branchID, key uuid.UUID, title string) (ActionResult, bool, error)
func (s *MergeService) Merge(ctx context.Context, actor, branchID, key uuid.UUID, method, headSHA string) (ActionResult, bool, error)
```

`Operation` gains `PullRequest *PullRequestView` (`pull_request`) and `DeletedAt *time.Time` (`deleted_at`). `Changes` is the JSON form of `repository.Changes` with snake_case names. `PullRequestProvider` is the Task 4 method set.

**Decisions:**

- Refusals before a reservation are `apperr.Conflict`: `branch_not_ready`, `pull_request_exists`, `pull_request_not_open`, `nothing_to_merge`, `head_changed`, `merge_conflict`, `mergeability_unknown`, `merge_method_not_allowed`, `action_in_progress`, plus the existing `idempotency_mismatch`.
- Final `error_code` values: `merge_blocked`, `head_changed`, `github_denied`, `github_rejected`, `github_outcome_unknown`, `not_applied`.
- Titles are trimmed, 1 to 256 characters, with no control characters.
- The pull request must have the recorded base, the recorded head branch and the connected repository as its head repository.
- The view needs read access. A read refused with 403 after repository access has passed returns the conflict `github_permission_required`.
- `View` reconciles the active action first, when it is `unknown` or has been `pending` for more than 60 seconds, using the rules in the design. It locks the action row and changes it only if it is still active. An action is never marked `not_applied` within 60 seconds of `attempted_at`.
- `merged_by` comes from GitHub's user ID. It is null when that user is not known to Refline.
- Activity uses resource type `branch` and actions `branch.pr_opened`, `branch.merged` and `branch.merge_failed`. Metadata is `branch_name`, `base_branch` and `number`. Write it in the same transaction as the state change, so one merge produces one entry.

- [ ] **Step 1: Add a `fixturePullRequests` fake** beside `fixtureBranchRefs`. It stores pull requests, counts mutations and supports `onMerge`, `loseResponse`, `reject error`, `mergeable *bool` and `ahead int`.
- [ ] **Step 2: Write failing tests:**

| Test | Assertion |
| --- | --- |
| `TestMergeHappyPathDisposable` | Open, view, merge. State `merged`, one activity entry each, one merge call |
| `TestMergePermissions` | Viewer 403, push revoked 403, outsider 404, member removed before reservation 404. No mutation, no action row |
| `TestOpenWithoutCommits` | `nothing_to_merge`, no create call |
| `TestOpenAdoptsExisting` | A pull request opened on GitHub is adopted without a duplicate |
| `TestMergeRefusals` | Conflict, unknown mergeability, moved head, disallowed method, archived task. Zero merge calls |
| `TestMergeProviderResults` | 405, 409 and 403 end as `failed` with the listed codes, and the branch can be tried again |
| `TestMergeLostResponse` | `unknown`, then `View` reports `merged`. Exactly one merge call |
| `TestMergeNotApplied` | `unknown` and still open: unchanged at 59 seconds, `not_applied` after 60. Set `attempted_at` in SQL |
| `TestMergeReplayAndRace` | Same key returns the same action. A changed body returns `idempotency_mismatch`. Two concurrent merges make one call and one `action_in_progress` |
| `TestMergeAttribution` | A merge by an unknown GitHub user stores null |
| `TestMergeMissingPermission` | `github_permission_required` for the view, while the branch list still works |

- [ ] **Step 3: Run integration.** Expected: FAIL.
- [ ] **Step 4: Implement `Open` and `Merge`.** Order: validate, authorize, replay check, provider reads, `ForgetLookups`, second `BranchTarget`, reserve with `lockContext`, one provider mutation, record. If `CreatePullRequest` returns `ProviderRejected`, call `FindOpenPullRequest` once and adopt a match.
- [ ] **Step 5: Implement `View` and reconciliation.** Before a pull request exists, use `Compare`. Afterwards use `PullRequestChanges`. Run independent reads concurrently with `sync.WaitGroup`.
- [ ] **Step 6: Add the pull request to branch lists** with one `CurrentPullRequests` query per page, and no GitHub calls.
- [ ] **Step 7: Run** `go test ./...`, `go vet ./...` and integration. Expected: PASS.

### Task 6: HTTP and contract

**Files:**
- Create: `backend/internal/branch/merge_http.go`
- Modify: `backend/cmd/api/main.go`, `docs/openapi.yaml`, `frontend/src/lib/api-types.ts` (generated), `tests/domain-e2e.mjs`, `backend/internal/database/domain_e2e_test.go`
- Test: `backend/internal/database/phase10_integration_test.go`

**Interfaces:**
- Produces:

| Operation | Method and path | Success |
| --- | --- | --- |
| `getBranchMerge` | `GET /branches/{branch_id}/merge?changes=true\|false` (default true) | 200 `MergeView` |
| `openPullRequest` | `POST /branches/{branch_id}/pull-request` with `{title}` | 201 new, 200 replay or confirmed failure, 202 pending or unknown |
| `mergeBranch` | `POST /branches/{branch_id}/merge` with `{method, head_sha}` | 200 confirmed, 202 pending or unknown |

- [ ] **Step 1: Update OpenAPI.** Add the operations and the `PullRequest`, `BranchAction`, `MergeView`, `MergeChanges`, `PullRequestCreate`, `BranchMerge` and `BranchActionResult` schemas. Add the two required, nullable `Branch` fields. Reuse the existing parameters and error responses.
- [ ] **Step 2: Generate and check** with `npm --prefix tools/openapi run generate`, then `validate`, then `check-types`. Expected: PASS.
- [ ] **Step 3: Write failing handler tests:** missing or malformed `Idempotency-Key`, unknown JSON field, invalid SHA and `changes=maybe` return 400. A missing CSRF token returns 403.
- [ ] **Step 4: Implement `Register`** with the limits and 11-second timeout used by `CreationService`. Use the shared limit scope `branch_merge`, 30 per minute, for both mutations. Wire it in `main.go` and in the E2E server.
- [ ] **Step 5: Extend `tests/domain-e2e.mjs`** to open and merge one branch, so that all 45 operations have a runtime exchange.
- [ ] **Step 6: Run** `go test ./...`, integration and `./tests/domain-e2e.ps1`. Expected: PASS with `45/45 OpenAPI operations`.

### Task 7: Merge dialog

**Files:**
- Create: `frontend/src/features/branches/merge-dialog.tsx`, `merge-dialog.test.tsx`
- Modify: `branch-operation.tsx`, `branch-operation.test.tsx`, `tasks-panel.tsx`, `activity-feed.tsx`, `en.ts`, `th.ts`, the stylesheet that holds `.branch-operation`

**Interfaces:**
- Produces:
  - `MergeDialog({branch, task, remaining, canWrite, profile, onProfile, onDone, onChanged, onDismiss})`, where `remaining` is the number of other unmerged branches of the task
  - `BranchOperationCard` gains `onMerge?: () => void` and a pull request chip

- [ ] **Step 1: Write failing component tests:**
  - No commits: shows the empty text, and no open button.
  - No pull request: the title starts as `REF-024 <task title>` and is editable. Submitting sends only `title`.
  - Checking: polls `?changes=false` every 2 seconds and stops after 20 seconds with a retry button. Use fake timers.
  - Conflict: merge is disabled, with a GitHub link and local commands.
  - Methods: only allowed methods are listed, with the first selected.
  - `head_changed`: reloads the changes, shows a notice and requires a new click.
  - Double click: sends one request. A retry after a network error reuses the same idempotency key.
  - Unknown: says the result is not confirmed, offers a check, and never says merged.
  - Merged: offers Done and mentions `remaining` when it is above 0. The task changes only after a click.
  - `github_permission_required`: explains that an installation owner may need to approve new permissions.
  - Viewer: sees the details without mutation buttons.
- [ ] **Step 2: Run** `pnpm --dir frontend test -- merge-dialog`. Expected: FAIL.
- [ ] **Step 3: Implement the dialog** with the existing `Dialog`, `RequestError`, `LoadingState` and `withCurrentSession`. Accept GitHub links only from `https://github.com`, as `githubLink` does. Render commit titles and paths as text. Announce state changes through one `role="status"` element. For local commands, reuse the safe-name check from `switchCommand` and show the base name only if it passes too:

```text
git fetch origin
git switch <branch>
git merge origin/<base>
```

- [ ] **Step 4: Connect it.** Open it from the card. Reuse `moveTask(task, 'done')` for the Done offer. Refresh branches, activity and tasks after each change. Add labels for the three activity actions in both languages.
- [ ] **Step 5: Add micro-interactions:** hover, press and focus feedback, a fade between dialog states, and progress on the active button. Under reduced motion, keep only opacity and color.
- [ ] **Step 6: Run** `pnpm --dir frontend test`, `lint`, `typecheck` and `build`. Expected: PASS.

### Task 8: Verification

- [ ] **Step 1:** Extend `tests/domain-browser.mjs` to open and merge a branch, and to check that a viewer has no merge button.
- [ ] **Step 2:** In a real browser with the fake providers, check 360, 390 and 1280 pixels, Light and Dark, Thai and English, keyboard use, focus return and reduced motion. Record what was checked.
- [ ] **Step 3:** Run all commands in `.github/workflows/ci.yml` that work locally, including `go test -race ./...` and `sqlc diff`. Record actual results and anything not run.
- [ ] **Step 4:** Record evidence in `docs/PHASE_10_REVIEW.md`, and update `TODO.md` and the audit's B9 and P3 only for verified work.
- [ ] **Step 5:** Request an independent review of Tasks 2 to 6. This needs the user's authorization to use a reviewer.

## Not covered by this plan

Changing the GitHub App, testing against live GitHub, migrating production and deploying each need separate approval. Until the App has the Pull requests permission, this feature shows `github_permission_required` in production.
