# Restore a Deleted Branch Implementation Plan

> **For agentic workers:** Use superpowers:executing-plans to implement this plan task by task. Steps use checkbox (`- [ ]`) syntax. The user approved starting on 2026-12-26. No subagents, commits or deployment are authorized.

**Goal:** Create a branch that Refline deleted on GitHub again, at the commit it had, in the same task.

**Architecture:** `MergeService.Restore` follows `Delete`: check access, replay, reconcile, read GitHub, recheck access, reserve a `branch_actions` row of kind `restore`, call GitHub once, record. The branch row is the same one, so its task, creator and pull requests stay.

**Tech Stack:** Go, Chi, PostgreSQL, sqlc, Goose, go-github, Next.js, TanStack Query.

**Spec:** [design](../specs/2026-12-26-restore-deleted-branch-design.md)

## Global Constraints

- Never restore a commit that the server did not confirm, and never overwrite a branch on GitHub.
- Owner, Admin or Member, with push access, and only while the task is not archived.
- Generated files (`backend/internal/database/sqlc`, `frontend/src/lib/api-types.ts`) come from their generators only.
- Thai and English, existing motion tokens, reduced motion, keyboard, both themes, 360, 390 and 1280 pixels.
- GitHub is a fake in every check.

## Refinements of the design

- **The name is claimed first.** A creation could take the name while GitHub creates the branch. `branches.restoring` joins the unique index on active names, so the claim happens before the call to GitHub.
- **`deleted_sha` is written when the deletion succeeds,** by the request that made it. A deletion with a lost answer has none. The first version wrote it when the deletion was reserved. The independent review showed that this could restore an old commit.
- **No `restored_at` and `last_deleted_at`.** `branch_actions` already holds both times, for every deletion and restore.
- **A pull request opened while the branch was deleted** is ignored only if it is unknown, ended before the restore and is not for the restored commit. One that is still open belongs to the branch that exists now.

## Review Focus

- A lost answer of GitHub to a restore: confirmed by reading, never sent twice (Task 2).
- A branch deleted, restored and deleted again: each round works and keeps its own Activity (Task 2).
- A name taken by another branch before or during the restore: refused before GitHub is called (Task 2).
- A merged pull request of another branch with the same name while this one was deleted: not adopted (Task 2).
- A double click on Restore: one request (Task 4).

### Task 1: Storage

**Files:** Create `backend/migrations/00020_restore_branch.sql`. Modify `backend/queries/branch.sql`, `backend/queries/pull_request.sql`. Test `backend/internal/database/restore_integration_test.go` (new suite `BRANCH_RESTORE_MIGRATION`), `tests/foundation-smoke.ps1`.

**Produces:** `branches.deleted_sha text`, `branches.restoring boolean`, kind `restore`; queries `SetDeletedSHA`, `ClaimBranchRestore`, `FinishBranchRestore`, `RestoreAfterPullRequest`.

- [x] Test the migration: a merged deletion gets its commit, an unmerged one stays null, `restore` needs a commit, a restoring branch holds its name, and down and up keep the branches
- [x] See it fail, write the migration and queries, run `sqlc generate`, see it pass

### Task 2: Service and API

**Files:** Create `backend/internal/branch/restore.go`. Modify `delete.go`, `merge.go`, `merge_read.go`, `merge_http.go`, `creation.go`, `backend/internal/github/pull_request.go`. Test `restore_integration_test.go` (suite `BRANCH_RESTORE`), `pull_request_test.go`.

**Produces:** `(*MergeService).Restore(ctx, actor, id, key uuid.UUID, head string) (ActionResult, bool, error)`; `(*API).CommitExists(ctx, token, owner, repo, sha string) (bool, error)`; `POST /api/v1/branches/{branch_id}/restore` with `head_sha`; `Branch.restorable_sha`.

| Code | When |
| --- | --- |
| 409 `branch_not_deleted` | The branch is not deleted |
| 409 `restore_unavailable` | The last commit is not certain |
| 409 `branch_changed` | `head_sha` is not the stored commit |
| 409 `branch_exists`, or the same code on a failed action | GitHub has the branch at another commit |
| 409 `branch_reserved` | Another Refline branch uses the name |
| Failed `commit_unavailable` | GitHub refused with 422 and no longer has the commit |

- [x] Write a test for each row of the design's table, each line of Review Focus, permissions, an archived task and HTTP validation. See them fail
- [x] Implement, then run the new, deletion, merge and name reuse suites

### Task 3: Contract

**Files:** `docs/openapi.yaml`, `frontend/src/lib/api-types.ts` (generated), `frontend/src/lib/auth-proxy.ts` and its test, `backend/cmd/api/limits_test.go`, `tests/domain-e2e.mjs`.

- [x] Document `restoreBranch`, the new field and the action kind. Generate the types, allow the route, exercise it in the domain E2E

### Task 4: Interface

**Files:** Create `frontend/src/features/branches/restore-branch-dialog.tsx` and its test. Modify `branch-operation.tsx`, `branches-panel.tsx`, `delete-branch-dialog.tsx`, `tasks-panel.tsx`, `activity-feed.tsx`, both message files, `tests/domain-browser.mjs`.

**Produces:** `RestoreBranchDialog({branch,profile,onProfile,onChanged,onDismiss})`; `BranchOperationCard` and `BranchOperations` gain `onRestore`.

- [x] Card tests: Restore branch for writers on a deleted branch with a commit, a text instead of the button without one, nothing for a viewer or an archived task
- [x] Dialog tests: names the branch and commit, one request after a double click, a lost answer keeps its key, every refusal has a text, focus stays inside
- [x] Implement, then check in Chrome at three widths, in both languages and themes, with keyboard and reduced motion

### Task 5: Documentation and gates

- [x] PRD R16, SECURITY, ARCHITECTURE, DATABASE, PHASE_10_REVIEW, TODO and the status of the design
- [x] All quality gates of `AGENTS.md`, foundation smoke and domain E2E
- [x] Authorized independent review by one read-only subagent, and fixes
