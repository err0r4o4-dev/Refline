# Unmerged Branch Deletion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a member delete a branch that was never merged, and require the typed branch name when commits would be lost.

**Architecture:** `MergeService.Delete` gets a second path for branches without a merged pull request. It reuses the reservation, reconciliation and recording of step 4. The dialog reads the commits from the existing merge view.

**Tech Stack:** Go, Chi, sqlc, Goose, Next.js, TanStack Query.

**Spec:** [design](../specs/2026-12-25-unmerged-branch-deletion-design.md)

## Global Constraints

- The server compares the branch itself. It never accepts a commit count from the browser.
- No transaction stays open during a GitHub call.
- An unconfirmed result is shown as unconfirmed, never as deleted.
- Deleting a merged branch keeps its current behavior, including the refusal `branch_has_new_commits`.
- No new dependency. Text in Thai and English.
- Never edit generated files (`backend/internal/database/sqlc`, `frontend/src/lib/api-types.ts`) by hand.
- No Git operation without the user's instruction, so the commit steps are left out.

## Review Focus

- A merge on GitHub whose webhook was lost: recorded as merged, not deleted as unmerged (Task 2).
- A commit arrives after the dialog opened: refused, commits shown again, typed name cleared (Tasks 2 and 4).
- The branch was already deleted on GitHub, so the view has no head: recorded as deleted (Tasks 2 and 4).
- The answer to an unmerged deletion is lost: confirmed by a replay with the same key (Task 2).
- The base branch is gone, so commits cannot be counted: the name is required (Tasks 2 and 4).

### Task 1: Migration

**Files:** Create `backend/migrations/00017_unmerged_branch_deletion.sql`; test in `backend/internal/database/phase10_delete_integration_test.go`.

**Produces:** `branch_actions` accepts `kind = 'delete'` with `pull_request_id IS NULL` and `expected_sha` set.

- [ ] Write the test `TestUnmergedDeletionMigrationDisposable`, following the up/down pattern of `merged_status_integration_test.go`. Use the new suite `UNMERGED_DELETION` and add it to `$githubSuites` in `tests/foundation-smoke.ps1`. Assert:
  - Up: a `delete` row without a pull request is accepted. A `delete` row without `expected_sha` and a `merge` row without a pull request are refused.
  - Down: succeeds with such a `delete` row present, removes only that row, and keeps `branches.deleted_at`.
  - Up again succeeds.
- [ ] Run `tests/foundation-smoke.ps1`. Expected: the new suite fails because version 17 does not exist.
- [ ] Write the migration. Find the generated name of the old check in `pg_constraint` on a disposable database, and use that name in `DROP CONSTRAINT`. The new constraint is `branch_actions_target_check`:

```sql
CHECK (kind = 'open_pr' OR (expected_sha IS NOT NULL AND (kind = 'delete' OR pull_request_id IS NOT NULL)))
```

  The down migration first runs `DELETE FROM branch_actions WHERE kind = 'delete' AND pull_request_id IS NULL`, then restores the old check under its old name.
- [ ] Run `tests/foundation-smoke.ps1`. Expected: pass.

### Task 2: Service and HTTP

**Files:** Modify `backend/internal/branch/delete.go`, `merge.go`, `merge_http.go`; test `backend/internal/database/phase10_delete_integration_test.go`.

**Consumes:** the constraint from Task 1, and the existing `discover`, `Compare`, `BranchInUse`, `reserve` and `conclude`.

**Produces:**

- `(*MergeService).Delete(ctx context.Context, actor, id, key uuid.UUID, head, confirmName string) (ActionResult, bool, error)`
- Body `{"head_sha": "<40 hex>", "confirm_name"?: "<branch name>"}`
- Conflicts `unmerged_commits` ("The branch has commits that are not in its base branch") and `branch_changed` ("The branch changed. Review its commits again")
- Activity `branch.deleted_unmerged`

- [ ] Add these subtests to `TestBranchDeletionDisposable`. `remove` passes an empty name, and a new `discard(id, name)` passes one:

| Subtest | Setup | Expected |
| --- | --- | --- |
| `deletes an empty branch` | Comparison returns 0 commits | `remove` succeeds, one provider deletion, one `branch.deleted_unmerged`, no `branch.deleted`, action has no pull request |
| `requires the name to discard commits` | Comparison returns 2 commits | `remove` and `discard(id, "other")` give `unmerged_commits` and leave no action. `discard(id, name(id))` succeeds |
| `requires the name without a base` | `f.pulls.missingBase = true` | As above |
| `an open pull request keeps the branch` | `f.open(t, id)` | `branch_in_use`, also with the name |
| `a closed pull request does not` | The same pull request closed | `discard` succeeds, action has no pull request |
| `records a missed merge first` | Pull request merged only on the fake GitHub, no stored row | Succeeds as a merged branch: `branch.merged` and `branch.deleted` once each |
| `a moved head keeps the branch` | `setRef(id, refSHA)` before the request, then from `onUse`, then from `onLookup` right before the deletion | `branch_changed` for the first, `failed:branch_changed` for the last, and never a provider deletion |
| `an absent branch is recorded` | `setRef(id, "")` | `remove` succeeds without a comparison or provider deletion |
| `a lost answer is confirmed` | `loseResponse = true`, then a replay with the same key | `unknown`, then `succeeded`, one provider deletion, one activity entry |
| `the task does not move` | One merged and one unmerged branch in a task that is In progress | After `discard`, the task is still In progress |

- [ ] Extend `permissions` and `races` with an unmerged branch. Extend `HTTP`: `confirm_name` is accepted, and `null`, a number and an unknown field give 400.
- [ ] In `refuses what could lose work`, replace the three `pull_request_not_merged` expectations, because the requirement changed: `unmerged_commits` without a pull request, `branch_in_use` while it is open, and `unmerged_commits` after it is closed.
- [ ] Run the suite. Expected: it does not compile, because `Delete` has no `confirmName`.
- [ ] Implement in this order inside `Delete`, after `reconcile`, `ready` and `refresh`:
  1. When nothing is stored or the stored pull request is closed, call `discover` and record what it finds.
  2. A merged pull request follows the current path unchanged.
  3. An open one returns `errInUse`.
  4. Otherwise read the head. A different head returns `branch_changed`. An absent branch skips the comparison. For a present one, call `Compare` with the recorded base. If `TotalCommits > 0`, or the base is not found, require `confirmName == b.row.BranchName`.
  5. Continue with the shared `BranchInUse`, `recheck`, default branch check, `reserve` and `deleteRef`.
- [ ] Give `remaining` and `deleteRef` the conflict to report for a moved head: `errNewCommits` for a merged branch, `branch_changed` otherwise.
- [ ] In `reserve`, a `delete` without a pull request returns `errInUse` if one is open by now, and `repository.ErrStateChanged` if one is merged by now. `open_pr` keeps its behavior.
- [ ] In `record`, a succeeded `delete` whose action has no `pull_request_id` records `branch.deleted_unmerged`.
- [ ] Add `confirmName` to the request fingerprint only when it is not empty, so that keys from before the deployment still replay.
- [ ] Let `decodeText` accept optional fields without weakening the other endpoints.
- [ ] Remove `errNotMerged` where it can no longer occur. Change the text of `errInUse` to "An open pull request uses this branch".
- [ ] Run `tests/foundation-smoke.ps1`, then `go test ./...` and `go vet ./...` in `backend`. Expected: pass.

### Task 3: Contract and documents

**Files:** `docs/openapi.yaml`, `frontend/src/lib/api-types.ts` (generated), `tests/domain-e2e.mjs`, `docs/PRD.md`, `docs/SECURITY.md`, `docs/ARCHITECTURE.md`, `docs/DATABASE.md`.

- [ ] In `tests/domain-e2e.mjs`, expect `branch_in_use` instead of `pull_request_not_merged` for the open pull request. Create a second branch with commits, and assert 409 `unmerged_commits` without the name and 200 with it.
- [ ] Update `deleteBranch` in the contract with `confirm_name` and the changed codes, then generate the types.
- [ ] PRD: extend R16 with the confirmation table of the design. SECURITY: change the permission row to "Delete a branch" and replace "Delete only a merged branch whose head is still the merged SHA" with the new rule. ARCHITECTURE: update the deletion bullet. DATABASE: add 00017.
- [ ] Run `pnpm --dir frontend typecheck` and `tests/domain-e2e.ps1`. Expected: pass.

### Task 4: Dialog

**Files:** Modify `frontend/src/features/branches/delete-branch-dialog.tsx`, `branch-operation.tsx`, `frontend/src/features/tasks/tasks-panel.tsx`, `frontend/src/features/activity/activity-feed.tsx`, `frontend/src/lib/i18n/messages/en.ts`, `th.ts`; test the two component test files next to them.

**Consumes:** the body and codes of Task 2, and `MergeView` from `GET branches/{id}/merge` (`head_sha`, `mergeability`, `changes.total_commits`, `changes.commits`).

**Produces:** `DeleteBranchDialog` gains the optional prop `creator?: string`, set only when another member created the branch.

- [ ] Card tests: **Delete branch** is offered to writers for a created branch without a pull request, with a closed one and with a merged one. It is absent for an open one, for a Viewer, and for deleted, pending and failed branches. This changes the current expectation for a branch without a pull request, because the requirement changed.
- [ ] Dialog tests for an unmerged branch:
  - `loads the commits before it offers the deletion`. A failed load shows a retry and no delete button.
  - `deletes an empty branch with one click`, sending only `head_sha`.
  - `asks for the name when commits would be lost`: shows the count and commit titles, stays disabled for a partial name or different case, and sends `{head_sha, confirm_name}` once after a double click.
  - `asks for the name when the base is gone`, and says that the commits cannot be counted.
  - `loads again after branch_changed or unmerged_commits`: clears the name and uses a new key.
  - `records a branch that is already gone`: with an empty `head_sha` in the view, sends `branch.remote_sha`.
  - `shows the last commit after discarding commits`.
  - `names the creator` when the prop is set.
  - The current tests for a merged branch still pass without a request to load commits.
- [ ] Run `pnpm --dir frontend test`. Expected: the new tests fail.
- [ ] Implement. A merged branch keeps the current content. An unmerged branch uses `useQuery` with the options of `merge-dialog.tsx` (`gcTime: 0`, `staleTime: Infinity`, `retry: false`) and its own query key. The name field has a visible label and turns off autocomplete, autocapitalize and spellcheck.
- [ ] If the loaded view shows a merged pull request, switch to the merged content. If it shows an open one, explain it with the text of `branch_in_use`, link to the pull request, and offer no deletion.
- [ ] Add the texts, including `merge.error.unmerged_commits`, `merge.error.branch_changed` and `action.branch.deleted_unmerged`. Remove `merge.error.pull_request_not_merged`. Change `merge.error.branch_in_use` to "An open pull request uses this branch, so it was not deleted."
- [ ] Give the new states hover, press, focus and loading feedback with the existing motion tokens, and support reduced motion.
- [ ] Run lint, typecheck, test and build in `frontend`. Expected: pass.

### Task 5: Verification

- [ ] Extend `tests/domain-browser.mjs` with one empty and one unmerged deletion. Check both themes, both languages, keyboard use, reduced motion, and 360, 390 and 1280 pixels.
- [ ] Run all quality gates in `AGENTS.md`, `tests/foundation-smoke.ps1` and `tests/domain-e2e.ps1`.
- [ ] Record the results in `docs/PHASE_10_REVIEW.md` and update `TODO.md`.
- [ ] Request an independent review of Tasks 1, 2 and 4. It needs the user's authorization.

### Task 6: Reuse the name of a deleted branch

Do this only if the user approves "Reusing a name" in the design.

**Files:** Create `backend/migrations/00018_reuse_deleted_branch_names.sql`; modify `docs/DATABASE.md`; test `backend/internal/database/phase10_delete_integration_test.go`.

- [ ] Tests:
  - After a deletion, the same name can be created again. Without a deletion it is still `branch_reserved`, also in a race of two requests.
  - A late event for the old branch's pull request changes neither branch.
  - Down succeeds without a reused name. With one, it fails with a clear message and changes nothing.
- [ ] Run the suite. Expected: the second creation fails with `branch_reserved`.
- [ ] Write the migration: drop the unique constraint on (`repository_id`, `branch_name`) and create `branches_active_name_idx`, unique on the same columns `WHERE deleted_at IS NULL`. `ReserveBranch` uses `ON CONFLICT DO NOTHING` without a target, so the query does not change.
- [ ] Run `tests/foundation-smoke.ps1`. Expected: pass. Update "the name stays reserved" in `docs/DATABASE.md`.
