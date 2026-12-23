# Phase 10 Step 4: Branch Deletion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a member delete a merged branch that Refline created, without ever deleting unmerged work.

**Architecture:** `MergeService.Delete` follows the existing merge pattern: check access, reserve a `branch_actions` row of kind `delete`, call GitHub once, record the result. Migration 00012 already has the `delete` kind and `branches.deleted_at`, so the schema does not change.

**Tech Stack:** Go, Chi, sqlc, go-github, Next.js, TanStack Query.

**Spec:** [design](../specs/2026-12-23-merge-through-pull-requests-design.md), section "Step 4 — Branch deletion".

## Global Constraints

- Explicit confirmation in a dialog that names the branch. Nothing is deleted automatically.
- Every check runs again immediately before the deletion. No transaction stays open during a GitHub call.
- An unconfirmed result is shown as unconfirmed, never as deleted.
- Text in Thai and English. Reduced motion, keyboard and 360, 390 and 1280 pixels supported.
- No Git operation without the user's instruction, so the commit steps are left out.

## Decisions

- The branch is also refused when it is the head of another open pull request, because GitHub would close that pull request. The spec names only the base case.
- The remote head is read before the action is reserved, for a clean `409`, and again right before the deletion, to keep the unsafe window to one request.
- After GitHub refuses the deletion, the ref is read once. GitHub answers 422 for a branch that is already gone.
- A deleted branch has no `html_url`, and pull request events no longer match it.

## Review Focus

- The branch was already deleted by GitHub: recorded as deleted without a second call.
- A commit arrives between the first check and the deletion: refused, branch kept.
- The answer is lost: unknown, then confirmed by a replay with the same key.
- A second open pull request uses the branch: refused.
- A merge and a deletion, or two deletions, at the same time: one provider call.

### Task 1: Provider

**Files:** Modify `backend/internal/github/pull_request.go`; test `backend/internal/github/pull_request_test.go`.

**Produces:** `(*API).BranchInUse(ctx, token, owner, repo, branch string) (bool, error)` and `(*API).DeleteBranchRef(ctx, token, owner, repo, branch string) error`.

- [x] Tests: in use as base, in use as head, unused, a failed list is an error; 204 deletes `heads/<branch>`, 422 is `ProviderRejected`, 403 is `ProviderDenied`, 500 is `ProviderUnavailable`.
- [x] Implement and run `go test ./internal/github`.

### Task 2: Service and HTTP

**Files:** Create `backend/internal/branch/delete.go`; modify `merge.go`, `merge_read.go`, `merge_http.go`, `creation.go`, `backend/queries/branch.sql`, `backend/queries/pull_request.sql`; test `backend/internal/database/phase10_delete_integration_test.go`.

**Produces:** `(*MergeService).Delete(ctx, actor, id, key uuid.UUID, head string) (ActionResult, bool, error)` and `POST /api/v1/branches/{branch_id}/delete` with body `{"head_sha": "<40 hex>"}`.

New conflict codes: `pull_request_not_merged`, `branch_has_new_commits`, `default_branch`, `branch_in_use`. Activity: `branch.deleted`, `branch.delete_failed`.

- [x] Integration tests for the Review Focus, permissions, the default branch, an archived task and HTTP validation.
- [x] Implement, run `sqlc generate`, then the suite.

### Task 3: Contract and proxy

**Files:** `docs/openapi.yaml`, `frontend/src/lib/api-types.ts` (generated), `frontend/src/lib/auth-proxy.ts` and its test, `tests/domain-e2e.mjs`, `domain_e2e_test.go`.

- [x] Document `deleteBranch`, generate the types, allow the route in the proxy, exercise it in the domain E2E.

### Task 4: Dialog

**Files:** Create `frontend/src/features/branches/delete-branch-dialog.tsx` and its test; modify `merge-dialog.tsx`, `branch-operation.tsx`, `tasks-panel.tsx`, `activity-feed.tsx`, both message files.

- [x] Tests: names the branch, sends the merged head once on a double click, replays the same key while unconfirmed, explains each refusal, offers nothing to a Viewer.
- [x] Implement. The dialog replaces the merge dialog, and focus stays inside when its content changes.
