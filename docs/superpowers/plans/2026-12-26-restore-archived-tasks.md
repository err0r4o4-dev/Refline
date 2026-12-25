# Restore Archived Tasks Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Subagents need the user's authorization. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A member finds an archived task in an Archived view and returns it to the board.

**Architecture:** The task list API gets an archived mode with its own query and cursor. A restore endpoint follows the same checks and locks as archiving. The board gets a third view that reuses its search, filters, details and list request.

**Tech Stack:** Go, sqlc 1.31.1, PostgreSQL, Next.js App Router, TanStack Query, Vitest. No new dependency and no migration.

**Spec:** [design](../specs/2026-12-26-restore-archived-tasks-design.md)

## Global Constraints

- Restore needs the same access as archiving: the role Owner, Admin or Member, and push access if GitHub manages the workspace membership. Reading the list needs read access only.
- A restored task goes to the end of its old column. Its number, assignees, due date and branches do not change.
- The task change and one `task.restored` activity commit in the same transaction.
- `archived` accepts `true` or `false`. Without it, the list, its order and its cursors stay as they are.
- The archived list is ordered by archive time, then task ID, both descending.
- The Archived view is on the Board only. It is not in the URL, and the sign-in destination rules do not change.
- Every change needs visible hover, press, focus, loading, success and error feedback, and support for reduced motion. Reuse the existing button and row styles.
- Interface text exists in English and Thai.
- Do not edit sqlc output or `api-types.ts` by hand.
- Git operations need the user's own instruction, so the tasks have no commit steps. Never read or edit `.env` files. Production changes need separate approval.

## Decisions

- **Two queries instead of one.** The archived order differs from the board order, and the existing query stays untouched.
- **The cursor holds microseconds.** PostgreSQL stores the archive time in microseconds, so the cursor loses nothing.
- **A restore keeps the code `repository_unavailable`** but has its own message. The current one tells the user to move the task first, which is impossible for an archived task.
- **The Restore button waits for the new list.** It stays disabled until the refreshed list has arrived, so a second click cannot send an old version.
- **Focus after a restore** goes to the next row, else the previous row, else the page heading. The design names only the next row and the heading.

## Review Focus

- A task is open and the user switches to Archived, or back: no details of the other view stay open. (Task 3)
- A user restores the last row while others remain: focus does not fall back to the page body. (Task 3)
- Several tasks have the same archive time across a page border: each appears exactly once. (Task 1)
- A user opens an archived task in a disconnected repository: the page does not offer "Move to another repository", which the API would refuse. (Task 3)
- An assignee has left the workspace: the task can still be restored and keeps that assignee. (Task 2)

## Files

| File | Responsibility |
| --- | --- |
| `backend/queries/task.sql` | `ListArchivedTasks` and `RestoreTask` |
| `backend/internal/task/http.go`, `service.go` | Filter, cursor, restore rules and route |
| `backend/internal/database/phase05_integration_test.go` | Rules on a real PostgreSQL |
| `docs/openapi.yaml` | Contract |
| `frontend/src/features/tasks/archived-tasks.tsx` | Rows of the Archived view |
| `frontend/src/features/tasks/tasks-panel.tsx` | View choice, request, read-only details and restore |

---

### Task 1: The API lists archived tasks

**Files:** Modify `backend/queries/task.sql`, `backend/internal/task/http.go`, `backend/internal/task/service.go`, `phase05_integration_test.go` and `docs/openapi.yaml`. Create `backend/internal/task/http_test.go`. Regenerate `backend/internal/database/sqlc` and `api-types.ts`.

**Produces:**

```go
// The page cursor of an archived list also needs the archive time.
type ListFilter struct {
	sqlc.ListTasksParams
	Archived      bool
	AfterArchived pgtype.Timestamptz
}
func parseFilter(r *http.Request, actor, workspace uuid.UUID) (ListFilter, string, error)
func (s *Service) List(ctx context.Context, actor uuid.UUID, filter ListFilter) (Page, error)
```

An archived cursor is `<scope>.<archive time in Unix microseconds>_<task ID>`. A normal cursor stays `<scope>.<task ID>`.

- [ ] **Step 1: Write the failing unit tests** in `http_test.go`, `TestParseArchivedFilter`:
  - `archived=true` sets `Archived`. No parameter and `archived=false` leave it `false`.
  - `archived=`, `archived=1` and `archived=TRUE` return `apperr.ErrInvalid`.
  - A cursor built from the returned scope, `1766700000123456` and a UUID v7 gives exactly that `AfterArchived` time and `AfterID`.
  - These cursors fail with `archived=true`: only a task ID, `abc_<id>`, `-1_<id>`, `1766700000123456_x`, and the scope of a list without `archived`. The archived cursor fails without `archived=true`.

Run `go test ./internal/task` in `backend`. Expected: FAIL, because `Archived` is unknown.

- [ ] **Step 2: Write the failing integration test** `testArchivedTasks(f, owner, viewer, member, space, repo, hidden)`, called in `TestTaskManagementDisposable` before `testInactiveRepository`. `member` cannot read `hidden`, as in `testHiddenSearch`.
  - Create four tasks in `repo` and one in `hidden`, with titles that start with `Archive-case`. Archive them through the API. With `f.exec`, give two tasks in `repo` the same `archived_at` and the others different times.
  - `owner` with `archived=true&q=archive-case` gets all five, ordered by archive time and then ID, both descending. Each has `archived_at`.
  - `limit=1` pages through the same five without a gap or a repeat.
  - `member` and `viewer` get only the tasks they can read, and the `member` response does not mention the hidden task or its ID in a cursor.
  - `status`, `priority` and `assignee_id` narrow the archived list.
  - The same search without `archived` returns nothing.

This test needs its fixture database, so it runs in Step 5.

- [ ] **Step 3: Add the query** and generate with `sqlc generate` in `backend`:

```sql
-- name: ListArchivedTasks :many
-- Last archived first. The ID separates tasks with the same archive time.
SELECT t.* FROM tasks t WHERE t.workspace_id = sqlc.arg(workspace_id) AND t.archived_at IS NOT NULL
AND t.repository_id = ANY(sqlc.arg(readable_repository_ids)::uuid[])
AND (sqlc.narg(after_id)::uuid IS NULL OR (t.archived_at, t.id) < (sqlc.narg(after_archived)::timestamptz, sqlc.narg(after_id)::uuid))
-- then the repository, status, priority, search and assignee conditions of ListTasks, unchanged
ORDER BY t.archived_at DESC, t.id DESC LIMIT sqlc.arg(page_limit);
```

If sqlc is not installed, ask before downloading it. Version 1.31.1 must leave the other generated files unchanged.

- [ ] **Step 4: Implement** the filter, the cursor and the choice of query in `List`. The repository proofs, `checkProofs`, `incomplete` and the one extra row stay shared by both lists.

- [ ] **Step 5: Verify.** `go test ./...` and `go vet ./...` pass. Then run `tests/foundation-smoke.ps1` (needs Docker). Expected: PASS with `testArchivedTasks` included. To see the test fail first, run it once before Step 4 is complete.

- [ ] **Step 6: Update the contract.** Add the boolean query parameter `archived` (default `false`) to `listTasks` and describe both orders. In `tools/openapi`, run `npm run validate`, `npm run generate` and `npm run check-types`. Expected: all pass.

---

### Task 2: The API restores a task

**Files:** Modify `backend/queries/task.sql`, `http.go`, `service.go`, `phase05_integration_test.go`, `backend/internal/database/access_cache_integration_test.go`, `docs/openapi.yaml` and `tests/domain-e2e.mjs`.

**Consumes:** `archived=true` from Task 1.

**Produces:**

```go
type RestoreInput struct {
	Version int64 `json:"version"`
}
func (s *Service) Restore(ctx context.Context, actor, id uuid.UUID, version int64) (Task, error)
```

`POST /api/v1/tasks/{task_id}/restore`, operation `restoreTask`, body schema `TaskRestore` (`version` required, minimum 1, no other fields), answer 200 with `Task`.

- [ ] **Step 1: Write the failing integration tests** in `testRestore(f, owner, viewer, member, outside, space, repo, hidden)`, after `testArchivedTasks`:

| Case | Expected |
| --- | --- |
| `viewer`; in a workspace managed by GitHub, a member with only read access on GitHub | 403 |
| `outside`; `member` for a task in `hidden` | 404 |
| Request without the CSRF token | 403 |
| Body `{}`, `{"version":0}`, `{"version":null}`, `{"version":1,"status":"done"}` | 400 |
| An old version; a task that is not archived | 409 `version_conflict` |
| `member` with the current version | 200, `archived_at` null, version one higher |
| Two restores at the same time | One 200, one 409 `version_conflict` |

After every refused request, the task and the number of activities are unchanged. After a success:
  - The task has the highest position in its old column, also when another task was added to that column meanwhile.
  - Number, status, assignees, due date and branches are unchanged. One assignee was removed from the workspace before the restore.
  - There is exactly one `task.restored` activity with the actor and the repository.
  - The task is in the normal list and no longer in the archived one, and it can be edited and archived again.

- [ ] **Step 2: Extend two existing tests.**
  - In `testInactiveRepository`, archive one more task while its repository is active. While it is inactive but readable, the task is listed with `archived=true` and its `repository_state`, and a restore answers 409 `repository_unavailable`. After the repository is active again, the restore succeeds.
  - In `access_cache_integration_test.go`, add the case `task restore` next to `task archive`: remembered access never allows it.

- [ ] **Step 3: Add the query** and generate:

```sql
-- name: RestoreTask :one
UPDATE tasks SET archived_at = NULL, position = sqlc.arg(position), updated_at = now(), version = version + 1
WHERE workspace_id = sqlc.arg(workspace_id) AND id = sqlc.arg(id) AND version = sqlc.arg(expected_version) AND archived_at IS NOT NULL RETURNING *;
```

- [ ] **Step 4: Implement `Restore`** in the order of `Archive`: `getWithProof`, `CanWrite`, `lockWorkspace`, `lockRepo`, version and archived check, active repository, `position` at the end of the column, `RestoreTask`, `record`, `taskView`, commit. No row from `RestoreTask` means `stale`. The inactive error is a new conflict with code `repository_unavailable` and the message `Repository is not active. Reconnect it to restore the task`. Decode with `decodeMutation` and a limit of 1,024 bytes.

- [ ] **Step 5: Update the contract and the API scenario.** Document `restoreTask` with the responses of `updateTask`. In `tests/domain-e2e.mjs`, before the final checks after `runDomainBrowser`: archive the task, find it with `archived=true`, restore it with 200, repeat the request with 409, and archive it again with the new version.

- [ ] **Step 6: Verify.** Run the checks of Task 1, Steps 5 and 6. Expected: all pass.

---

### Task 3: The board shows and restores archived tasks

**Files:** Create `archived-tasks.tsx` and `archived-tasks.test.tsx` in `frontend/src/features/tasks`. Modify `tasks-panel.tsx`, `task-model.ts`, `frontend/src/features/activity/activity-feed.tsx`, both message files, `frontend/src/lib/auth-proxy.ts` (the list of allowed routes), and `globals.css` if the rows need it.

**Consumes:** `archived=true` and `POST tasks/{id}/restore`.

**Produces:**

```tsx
export function ArchivedTasks(props:{
  tasks:Task[];selected:string|null;restoring:string|null; // restoring is the ID of the task being restored
  canRestore:(task:Task)=>boolean;notice:(task:Task)=>string|null;
  onOpen:(id:string)=>void;onRestore:(task:Task)=>void;
}):ReactNode;
```

Each row has the display ID, a title button with the ID `task-<id>` and the label `Open REF-001 Title`, the old column, the archive date in a `<time>`, and the button `Restore`, whose accessible name is `Restore REF-001`.

| Key | English | Thai |
| --- | --- | --- |
| `tasks.view.archived` | Archived | คลังงาน |
| `tasks.archivedOn` | Archived {date} | เก็บเมื่อ {date} |
| `tasks.restore` | Restore | กู้คืน |
| `tasks.restoreLabel` | Restore {id} | กู้คืน {id} |
| `tasks.restored` | {id} restored to {status} | กู้คืน {id} แล้ว อยู่ที่ {status} |
| `tasks.changedRestore` | Task changed. Review the refreshed list before restoring. | งานมีการเปลี่ยนแปลง ตรวจสอบรายการที่รีเฟรชแล้วก่อนกู้คืน |
| `tasks.archivedNote` | This task is archived and read-only. | งานนี้อยู่ในคลังและอ่านได้อย่างเดียว |
| `tasks.archivedInactive` | Reconnect its repository to restore it. | เชื่อมต่อ repository ของงานนี้อีกครั้งเพื่อกู้คืน |
| `tasks.none.archived` | No archived tasks match. Archived tasks appear here. | ไม่พบงานในคลัง งานที่เก็บเข้าคลังจะแสดงที่นี่ |
| `action.task.restored` | restored a task | กู้คืนงานจากคลัง |

- [ ] **Step 1: Write the failing tests** in `archived-tasks.test.tsx`. Render `TasksPanel` with a fake `fetch`, as in `tasks-panel.test.tsx`:
  - Archived is a third button of the view group on the Board, with `aria-pressed`. My Tasks does not have it.
  - Selecting it requests the list with `archived=true` and the current filters. Going back to Board requests it without `archived`.
  - Rows keep the order of the response. The Sort control is hidden, and is back in Board and List.
  - Switching the view in either direction closes the open details, also for a task from `?task=`.
  - Details of an archived task show the note and Restore, and no Edit, status select, Archive, Create branch or "Move to another repository". Branch history is requested.
  - A viewer sees rows and details without Restore. A task in an inactive repository shows the reason and no Restore.
  - Restore sends one `POST` with the version and CSRF token, also after a double click. The button is disabled until the new list has arrived. The message is `REF-001 restored to To do`.
  - A 409 with `version_conflict` shows `tasks.changedRestore` and requests the list again. Any other error, such as 403 or `repository_unavailable`, shows its own message near the list, and the task stays.
  - Focus moves to the next row, for the last row to the previous one, and for the only row to the heading. The same applies after a restore from the details, also on a narrow screen where they are a dialog.
  - An empty list shows `tasks.none.archived`. An incomplete list shows the existing notice.
  - No `merge-checks` request is sent in this view.
  - The activity feed shows "restored a task". Rows, messages and dates also render in Thai.

Run `pnpm --dir frontend test archived-tasks`. Expected: FAIL, because there is no Archived button.

- [ ] **Step 2: Implement.**
  - `view` becomes `'board'|'list'|'archived'`. One function changes it and clears `selected` and `expanded`.
  - `editable` is `false` for a task with `archived_at`. The "Move to another repository" action and the current read-only note exclude archived tasks.
  - A pending restore counts as `working`, so the 30-second refresh and a running request cannot replace the list meanwhile. The mutation awaits `refresh()` in `onSuccess`.
  - Format the archive date in the user's time zone, unlike `formatCardDate`, which formats calendar dates in UTC.
  - The heading `tasks-title` gets `tabIndex={-1}` for the focus fallback.

- [ ] **Step 3: Check the layout.** At 360 pixels the three view buttons stay readable, wrap without overflow and keep the touch height of `--control`. Hover, press and focus come from the shared button styles. Do not animate the layout when a row leaves.

- [ ] **Step 4: Verify.** Run `pnpm --dir frontend test`, `lint`, `typecheck` and `build`. Expected: all pass, with no change to an existing assertion.

---

### Task 4: Whole flow, documents and review

**Files:** Modify `tests/domain-browser.mjs`, `docs/PRD.md` (R05), `docs/SECURITY.md`, `docs/PLANS.md`, the spec status and `TODO.md`.

- [ ] **Step 1: Extend the browser scenario.** After the last step archives `Browser domain updated`: open Archived, search for the task, open its details, check that they are read-only, and restore it. The message names the column, and the task is on the board again after a reload. Do the restore with the keyboard and check the focused element. Check for horizontal overflow at 1280, 390 and 360 pixels, and that reduced motion leaves no movement. As `viewer`, check that Restore is missing. Then archive the task again, because later steps expect that. If the user's request limit is reached, run the step as another user instead of raising the limit.

- [ ] **Step 2: Run `tests/domain-e2e.ps1`** (needs Docker, Chrome and a built frontend). Expected: PASS, with `restoreTask` among the covered operations.

- [ ] **Step 3: Update the documents.** PRD R05 describes the archived list and the restore. The SECURITY role table says "Create/edit/archive/restore tasks". PLANS gives the order API, then frontend, and the reverse for undo, because an older API ignores `archived=true` and would show active tasks. TODO records only verified work.

- [ ] **Step 4: Run all quality gates** in [AGENTS.md](../../../AGENTS.md#quality-gates), `tests/foundation-smoke.ps1` and `git diff --check`, and read the full diff. Report each check that could not run.

- [ ] **Step 5: Independent review.** With the user's authorization, one read-only reviewer checks the permission rules, the hidden repositories, the cursor and the concurrent restore. Give it the spec, this plan, the diff and the test results, without secrets. Verify its findings and fix the important ones with tests. Until then, report the review as not done and do not release.
