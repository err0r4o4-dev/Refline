# Merged Status and Automatic Done Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Subagents need the user's authorization. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A merge moves a task to Merged, and passed CI of the merge commit moves it to Done, also when nobody has Refline open.

**Architecture:** `savePull` marks a new merge in its own transaction. A new package `internal/settle` applies marked merges and stored CI results to tasks in separate transactions that lock the workspace first. Signed `check_suite` and `status` events trigger a CI read with a limited installation token. An authenticated endpoint does the same with the user's token as a fallback.

**Tech Stack:** Go, PostgreSQL, sqlc, go-github v93, Next.js, TanStack Query. No new dependency.

**Spec:** [design](../specs/2026-12-24-merged-status-design.md)

## Global Constraints

- Task statuses are `todo`, `in_progress`, `merged`, `done`, in this order.
- Stored CI states are `waiting`, `failed`, `passed`, `none`, `unavailable`. A provider result of `running` is stored as `waiting`. `none` is stored as `waiting` until 2 minutes after the merge.
- An event or a browser never supplies the CI result. The server always reads all checks of the commit.
- Installation tokens name one repository ID and only `checks: read` and `statuses: read`. They stay in memory. Never log a token, JWT or key, and never assume a token length.
- No transaction is open during a GitHub call. Lock order for task changes is workspace, then task and pull request rows.
- `GITHUB_APP_ID` and `GITHUB_APP_PRIVATE_KEY` are both set or both empty. Empty means fallback only.
- Rows merged before migration 00016 keep `merge_checks` NULL, are never processed and never hold back a task.
- Git operations need the user's own instruction, so the tasks have no commit steps. Never read or edit `.env` files. Production, GitHub App and Vercel changes need separate approval.

## Decisions

- `settle` imports `task`, `repository` and `activity`. `branch` and `webhook` import `settle`. `task` must not import `settle`.
- The current pull request of a branch is the open one, else the one with the highest number, as in `CurrentPullRequests`. A new open pull request on a merged branch makes that branch unmerged again.
- A stored result is replaced only by a read that started later. `passed` is replaced only by a read that an event triggered.
- The fallback claims at most 5 commits per request. A `waiting` result is due after 25 seconds. `failed`, `none` and `unavailable` are due after 5 minutes, so that a re-run is noticed without webhooks.
- `Task.merge_checks` combines the current pull requests of the task's primary repository in the order `failed`, `waiting`, `unavailable`, `none`, `passed`. It leaves out branches in other repositories of legacy workspaces, because the reader may not have access to them. The rule for Done always uses all branches.
- Events for untracked commits are answered with 202 without a stored delivery and without a GitHub call.

## Review Focus

- Two events of the same commit arrive together and the slower read has the older result: the newer result stays and the task moves once. (Task 3)
- A person moves the task back to In progress between the merge and passed CI: it stays there. (Task 3)
- The CI event arrives before the merge is stored: the task is settled by the next event or the fallback. (Task 4)
- Someone edits the task while it is moved automatically: their save returns `version_conflict` and no text is lost. (Task 3)
- The private key is pasted into Vercel with `\n` instead of line breaks: it works. (Task 2)

## Files

| File | Responsibility |
| --- | --- |
| `backend/migrations/00016_merged_status.sql`, `backend/queries/settle.sql` | Schema and queries |
| `backend/internal/github/app_token.go` | JWT and limited installation tokens |
| `backend/internal/settle/service.go`, `checks.go`, `http.go` | Task moves, CI reads, fallback endpoint |
| `backend/internal/task/service.go` | Status value, CI state in the view, system move |
| `backend/internal/branch/merge.go`, `backend/internal/webhook/webhook.go` | Triggers |
| `frontend/src/features/tasks/` | Column, card state, confirmation, fallback calls |

---

### Task 1: Schema, status value and CI state of a task

**Files:** Create `backend/migrations/00016_merged_status.sql`, `backend/queries/settle.sql`, `backend/internal/database/merged_status_integration_test.go`. Modify `backend/internal/task/input.go:44`, `backend/internal/task/service.go`, `backend/internal/branch/merge.go` (`savePull`), `backend/queries/pull_request.sql`, `docs/openapi.yaml`, `tests/foundation-smoke.ps1` (add `MERGED_STATUS` to `$githubSuites`). Regenerate `backend/internal/database/sqlc` and `frontend/src/lib/api-types.ts`.

**Produces:**
- `tasks.status` allows `merged`.
- `pull_requests.merge_checks text`, `merge_checks_at timestamptz`, `merge_move_pending boolean NOT NULL DEFAULT false`. The first two and a true marker are allowed only when `state = 'merged'`.
- Partial indexes on `(repository_id, merge_sha) WHERE merge_checks IS NOT NULL` and `(id) WHERE merge_move_pending`.
- `Task.MergeChecks *string` with JSON name `merge_checks`, nullable and required in OpenAPI.

- [ ] **Step 1:** Write failing tests. `TestValidStatus`: `merged` is valid, `Merged` is not. `TestMergedStatusDisposable` with `newMergeFixture(t, "REFLINE_GITHUB_MERGED_STATUS_TEST_DATABASE_URL")`:
  - the first merge report stores `merge_checks='waiting'` and `merge_move_pending=true`, and a repeated report changes neither;
  - a row merged before the migration keeps NULL and its task returns `merge_checks: null`;
  - two branches with `passed` and `failed` return `failed`;
  - down turns a `merged` task into `in_progress`, and up runs again.
- [ ] **Step 2:** Run `go test ./internal/task` in `backend`. Expected: FAIL on `merged`.
- [ ] **Step 3:** Implement. Set the columns in `savePull` only in the existing block for the first merge. A merge without a `merge_sha` stores `unavailable`. Load the CI states for a whole page with one query in `taskViews`.
- [ ] **Step 4:** Run `go test ./...`, `go vet ./...`, `npm --prefix tools/openapi run validate`, `npm --prefix tools/openapi run check-types` and `tests/foundation-smoke.ps1`. Expected: PASS, with `MERGED_STATUS` not skipped.

### Task 2: Installation token

**Files:** Create `backend/internal/github/app_token.go`, `app_token_test.go`. Modify `backend/internal/config/config.go`, `config_test.go`, `compose.yaml`, `compose.production.yaml`.

**Produces:**
- `GitHubAppConfig.AppID int64` and `PrivateKey *rsa.PrivateKey`. Both are zero when unset.
- `github.NewAppTokens(appID int64, key *rsa.PrivateKey) *AppTokens`
- `(*AppTokens).ChecksToken(ctx context.Context, installation, repositoryID int64) (string, error)`

- [ ] **Step 1:** Write failing tests with a key generated in the test and a fake transport:
  - config accepts PKCS#1 and PKCS#8 PEM, with real line breaks or `\n`;
  - config rejects only one of the two values, a non-RSA key, a key under 2048 bits and an App ID below 1. The error names the variable and does not contain the value;
  - the JWT uses RS256, `iss` is the App ID, `iat` is 60 seconds in the past, `exp` is at most 10 minutes after `iat`, and the signature verifies;
  - the request body has exactly one `repository_ids` entry and exactly `checks: read` and `statuses: read`;
  - a token is reused until 5 minutes before its expiry and never for another repository or installation;
  - an error for a 401, 403 or 404 contains neither JWT nor response text.
- [ ] **Step 2:** Run `go test ./internal/config ./internal/github`. Expected: FAIL, undefined `NewAppTokens`.
- [ ] **Step 3:** Implement with `crypto/rsa` and `Apps.CreateInstallationToken`. Reuse the redirect rule, timeout and `failure` of `API`. Remove expired entries from the cache on insert.
- [ ] **Step 4:** Run the same tests and `docker compose config --quiet`. Expected: PASS. Compose passes both variables with an empty default.

### Task 3: Settle service

**Files:** Create `backend/internal/settle/service.go`, `checks.go`. Modify `backend/internal/task/service.go`, `backend/queries/settle.sql`. Test in `merged_status_integration_test.go`.

**Consumes:** Task 1 columns, `ChecksToken` from Task 2, and `Checks(ctx, token, owner, repo, sha) repository.Checks` of `github.API`.

**Produces:**

```go
type ChecksProvider interface {
	Checks(ctx context.Context, token, owner, repo, sha string) repository.Checks
}
type TokenSource interface {
	ChecksToken(ctx context.Context, installation, repositoryID int64) (string, error)
}

func NewService(pool *pgxpool.Pool, access Access, checks ChecksProvider, logger *slog.Logger) *Service
func (s *Service) WithAppTokens(tokens TokenSource) *Service // Without it, Commit does nothing.
func (s *Service) Moves(ctx context.Context) error           // Applies up to 8 marked merges.
func (s *Service) Tracked(ctx context.Context, installation, repositoryID int64, sha string) (bool, error)
func (s *Service) Commit(ctx context.Context, installation, repositoryID int64, sha string) error

// Package task. The caller holds the workspace lock. It reports false when the task is archived or not in one of the from statuses.
func MoveBySystem(ctx context.Context, q *sqlc.Queries, workspace, id uuid.UUID, from []string, to string) (bool, error)
```

`Access` contains only the `BranchTarget` method of `repository.Service`.

`evaluate(ctx, workspace, task)` is the one place that decides. In one transaction it:
1. locks the workspace with `LockWorkspace` and reads the task, its counted branches and their current pull requests;
2. if a marker is set, clears the markers of the task, and when all counted branches are merged moves the task from `todo` or `in_progress` to `merged`;
3. if the task is `merged`, all counted branches are merged, no `merge_checks` is other than `passed` or NULL, and at least one is `passed`, moves it to `done`.

Counted branches have status `created` and are either not deleted or have a merged current pull request. `MoveBySystem` puts the task at the end of the column, increases `version` and records `task.merged` or `task.completed` without an actor.

- [ ] **Step 1:** Write failing integration tests, one subtest each:
  - merge, `waiting`, then `passed`: In progress → Merged → Done, version increased by 2, one activity entry per move;
  - `failed` stays in Merged, and a later `passed` moves it to Done;
  - `none` is `waiting` at 1 minute and `none` at 3 minutes, and `none` and `unavailable` stay in Merged;
  - two branches: no move after the first merge, Merged after the second, Done only when both passed;
  - a task in Done, an archived task, and a task moved from Merged to In progress by a person do not change;
  - a task without a pull request that a person moved to Merged stays there;
  - `Moves` after an interruption between the merge and the move finishes it;
  - ten simultaneous `Commit` calls move the task once;
  - a read that started earlier but ended later does not replace the newer result;
  - an edit with the version from before the move returns `version_conflict`;
  - the same SHA in another installation, an inactive repository or an archived workspace is not read or changed;
  - the same commit in two workspaces settles both with one CI read.
- [ ] **Step 2:** Run the suite through `tests/foundation-smoke.ps1`. Expected: FAIL to build, undefined `settle`.
- [ ] **Step 3:** Implement. Take the read's start time from the database before the CI call, and store the result only if `merge_checks_at` is NULL or not later. Log only the error class of a failed read.
- [ ] **Step 4:** Run the suite and `go test -race ./...`. Expected: PASS. If the race detector has no C compiler locally, report it as not run.

### Task 4: Triggers

**Files:** Modify `backend/internal/webhook/webhook.go`, `webhook_test.go`, `backend/internal/branch/merge.go`, `merge_http.go`, `backend/cmd/api/main.go`. Test in `merged_status_integration_test.go`.

**Produces:** `(*webhook.Handler).WithSettler(*settle.Service) *Handler`, `(*branch.MergeService).WithSettler(*settle.Service) *MergeService`. Both work without a settler, so existing tests stay valid.

- [ ] **Step 1:** Write failing tests:
  - `pull_request.closed` with a merge moves the task to Merged in the same request;
  - merging in Refline returns after the task is Merged, and opening the merge view of a merge made on GitHub does the same;
  - `check_suite.completed` with any conclusion, and `status` with `success`, `failure` or `error`, start a read for a tracked commit. `status` with `pending` does not;
  - a `success` event while another check still runs leaves the task in Merged;
  - an event for an untracked commit makes no GitHub call and stores no delivery;
  - a CI event before the stored merge changes nothing, and the next event settles the task;
  - `status` with an invalid `sha` or a missing installation returns 400;
  - a CI read that hangs still returns 202 within 5 seconds, and the state stays `waiting`;
  - a failing settle step does not change the response of a merge or a webhook;
  - a failed suite on an open pull request still sends its notification once.
- [ ] **Step 2:** Run `go test ./internal/webhook` and the suite. Expected: FAIL.
- [ ] **Step 3:** Implement. `status` has its commit in the top-level field `sha`. Settle after the commit and after the concurrency slot is free, first `Moves`, then `Commit`, then the notification flush. Limit `Commit` to 2.5 seconds. In `main.go`, call `WithAppTokens` only when the key is configured, and log once at start whether webhook CI reads are on.
- [ ] **Step 4:** Run `go test ./...`, `go vet ./...`, `go build ./cmd/api` and the smoke test. Expected: PASS, including `PULL_REQUEST_EVENT`, `NOTIFICATION` and the merge suite.

### Task 5: Fallback endpoint

**Files:** Create `backend/internal/settle/http.go`. Modify `backend/cmd/api/main.go`, `docs/openapi.yaml`, `frontend/src/lib/auth-proxy.ts` and its test, `tests/domain-e2e.mjs`. Regenerate the API types.

**Produces:** `POST /api/v1/workspaces/{workspace_id}/merge-checks` with body `{}`, session and CSRF protection. Response 200 `{"changed": boolean}`, true when a task moved or a stored state changed.

- [ ] **Step 1:** Write failing tests:
  - Owner, Admin and Member with push access get 200. A Viewer gets 403, and an outsider 404;
  - a member without push access to the repository causes no CI read for it, and other repositories are still checked;
  - a sixth due commit waits for the next request;
  - a second request within 25 seconds makes no CI read, also from another user;
  - an unfinished move is completed;
  - `passed` results are not read again, and a `failed` result is read again after 5 minutes;
  - the proxy allows only `POST` on this path.
- [ ] **Step 2:** Run the suite and `pnpm --dir frontend test auth-proxy`. Expected: FAIL with 404.
- [ ] **Step 3:** Implement with `Access.BranchTarget(ctx, actor, workspace, repository, true)`. Check access before claiming a commit, so that a user without access does not delay others. Claim by updating `merge_checks_at` with `SKIP LOCKED`. Use a user limit of 30 requests per minute.
- [ ] **Step 4:** Run Go tests, smoke, OpenAPI scripts and the proxy test. Expected: PASS.

### Task 6: Board and task views

**Files:** Modify `frontend/src/features/tasks/task-model.ts`, `task-badges.tsx`, `tasks-panel.tsx`, `task-dialog.tsx`, `frontend/src/features/overview/overview-panel.tsx`, `frontend/src/features/activity/activity-feed.tsx`, both message files, `frontend/src/app/globals.css`, and their tests. Create `frontend/src/features/tasks/merge-state.tsx`, `use-merge-checks.ts` and tests.

**Produces:**
- `statuses=['todo','in_progress','merged','done']`
- `needsDoneConfirmation(task:Task):boolean`, true when `merge_checks` is `waiting` or `failed` and the task is not done
- `<MergeState task onDone? />`, the CI state and, when allowed, the button
- `useMergeChecks({workspaceId,profile,onProfile,tasks,enabled})`

Texts:

| Key | English | Thai |
| --- | --- | --- |
| `status.merged` | Merged | Merge แล้ว |
| `mergeState.waiting` | Waiting for CI | รอ CI |
| `mergeState.failed` | CI failed | CI ไม่ผ่าน |
| `mergeState.passed` | CI passed | CI ผ่านแล้ว |
| `mergeState.none` | No CI | ไม่มี CI |
| `mergeState.unavailable` | CI result unavailable | อ่านผล CI ไม่ได้ |
| `mergeState.moveDone` | Move to Done | ย้ายไปเสร็จแล้ว |
| `mergeState.confirmTitle` | Move to Done before CI passes? | ย้ายไปเสร็จแล้วทั้งที่ CI ยังไม่ผ่าน? |
| `action.task.merged` | moved a task to Merged | ย้ายงานไป Merge แล้ว |
| `action.task.completed` | moved a task to Done after CI passed | ย้ายงานไปเสร็จแล้วหลัง CI ผ่าน |

- [ ] **Step 1:** Write failing component tests:
  - the board has four columns, and the mobile tabs, filter and status menus include Merged;
  - a Merged card shows its CI state as text and icon. `waiting` has no button. `failed`, `none`, `unavailable` and `passed` have one, but not for a Viewer or an inactive repository;
  - menu, drag and task form ask for confirmation for `waiting` and `failed`. Cancel sends no request and keeps the previous value. A task with `merge_checks: null` moves without a question;
  - the hook posts once when the list is loaded, and then at most every 30 seconds while a listed Merged task is not `passed`. It stops while the tab is hidden, a dialog is open or a card is dragged, and for a Viewer;
  - `changed: true` refreshes the task list, and an error of this call shows no message and does not repeat faster;
  - Merged tasks are open work in Overview and My Tasks, and Overview has a Merged count.
- [ ] **Step 2:** Run `pnpm --dir frontend test`. Expected: FAIL.
- [ ] **Step 3:** Implement. Use the existing `Dialog`, `Icon`, motion tokens and refresh conditions of `tasks-panel.tsx`. Add a `--merged` token for both themes with at least 4.5:1 contrast as text on `--surface`. Give the button hover, press and focus states, and remove movement under `prefers-reduced-motion`.
- [ ] **Step 4:** Run lint, typecheck, test and build. Expected: PASS.

### Task 7: Merge dialog and details

**Files:** Modify `frontend/src/features/branches/merge-dialog.tsx`, `merged-checks.tsx`, `tasks-panel.tsx` and tests.

- [ ] **Step 1:** Write failing tests:
  - after a merge the dialog says that the task is in Merged and moves to Done when CI passes, and it shows no Done button while CI is `waiting`;
  - with unmerged branches it shows the existing `merge.remaining` text instead;
  - with `failed`, `none` or `unavailable` the button appears and uses the confirmation of Task 6 where required;
  - the task list is refreshed after a merge, so the card appears in Merged.
- [ ] **Step 2:** Run `pnpm --dir frontend test merge`. Expected: FAIL.
- [ ] **Step 3:** Implement with `MergeState`. New text `merge.autoDone`: "The task is in Merged. It moves to Done when CI passes." / "งานอยู่ใน Merge แล้ว และจะย้ายไปเสร็จแล้วเมื่อ CI ผ่าน"
- [ ] **Step 4:** Run lint, typecheck, test and build. Expected: PASS.

### Task 8: Documents, full verification and review

**Files:** Modify `docs/PRD.md`, `docs/DATABASE.md`, `docs/ARCHITECTURE.md`, `docs/SECURITY.md`, `docs/DESIGN_SYSTEM.md`, `docs/CLOUD_DEPLOYMENT.md`, `docs/PLANS.md`, `TODO.md`, `tests/domain-browser.mjs`.

- [ ] **Step 1:** Update the documents. `SECURITY.md` gets the installation token rule from the spec. `CLOUD_DEPLOYMENT.md` gets the two variables, the three event subscriptions and key replacement.
- [ ] **Step 2:** Extend the domain browser scenario: merge, Merged with waiting CI, failed CI with a confirmed move, and passed CI with an automatic move.
- [ ] **Step 3:** Run all quality gates in `AGENTS.md`, `tests/foundation-smoke.ps1` and `tests/domain-e2e.ps1`. Record the real results.
- [ ] **Step 4:** Check in a browser at 360, 390 and 1280 pixels, in both themes, with keyboard only and with reduced motion.
- [ ] **Step 5:** Check the diff for unintended files and secrets.
- [ ] **Step 6:** Ask the user to authorize the independent review of the credential, webhook and access code. Fix verified findings. Without it, the work is not ready for production.

## Release

Not part of the implementation. Each item needs its own approval. Follow the release section of the spec, with these additions:

- Deploy the backend and frontend directly after each other. The old frontend has no Merged column, so it hides such tasks until it is replaced.
- To undo, turn `merged` tasks into `in_progress` before returning to the old frontend. This changes data and needs approval.
- Without the key and event subscriptions, the release works with the fallback only.
