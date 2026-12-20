# Phase 07 Branch Creation Implementation Plan

**Goal.** Create and track reviewed GitHub branches from a task, including multiple repositories within a workspace.

**Architecture.** Extend the existing Go branch package and GitHub user-token adapter with durable PostgreSQL reservations. Reuse the existing Next.js task dialog, remote branch API, activity log and permission checks. Reconcile uncertain outcomes on demand when viewing a branch or replaying its key.

**Tech stack.** Go, Chi, pgx, sqlc, Goose, Next.js, React, TanStack Query and Vitest.

**Specification.** [PRD](../../PRD.md), [Architecture](../../ARCHITECTURE.md), [Database](../../DATABASE.md), [Security](../../SECURITY.md), [OpenAPI](../../openapi.yaml), [Phase 07](../../PLANS.md).

## Constraints

- Preserve Phase 06 naming behavior, quota accounting and outstanding checks. Use the same target naming policy for suggestions and manual names.
- Require a selected active repository and existing base branch, explicit confirmation and effective GitHub push permission for creation. Preserve workspace role and installation checks separately.
- Reserve the repository/name and idempotency key before the attempt. Always capture the base SHA before creating a ref.
- Only a confirmed create response may establish `created`. Observation of a ref or matching SHA after a lost response leaves the attempt `unknown`. Observing an absent ref also leaves an uncertain attempt unresolved.
- Keep Phase 07 independent review pending per the user's Main-only decision. Use local fixtures for all provider and database verification.

## Implementation sequence

### 1. Base branch selection

Files: `frontend/src/features/branches/branch-name-dialog.tsx`, `frontend/src/features/branches/branch-name-dialog.test.tsx`, `frontend/src/features/tasks/tasks-panel.tsx`, `frontend/src/lib/use-pages.ts`, `tests/auth-visual.mjs`.

- [x] Use the paginated `GET /repositories/{repository_id}/remote-branches` response for base selection. Default to the repository default branch only when it is in the loaded results. Reset the selected base when changing repositories; block generation while the selected ref is unavailable.
- [x] Verify selected base is passed to the suggestion endpoint, repository change resets the base, unavailable lists recover, and manual copy remains available.
- [x] Verify desktop and narrow-width dialogs, including long branch names, loading and empty results.

Evidence on 2026-12-20: Vitest passed 71 tests across 12 files. Next type generation, TypeScript, ESLint and production build exited 0. Chrome local fixture passed all 14 checks at 1280, 390 and 360 CSS pixels, with touch emulation, Light/Dark/System, 200% zoom, selection and error recovery. Empty and loading base results were checked in component tests. The explicit confirmation step remains in task 4.

### 2. Durable storage and provider adapter

Files: `backend/migrations/00005_branches.sql`, `backend/queries/branch.sql`, generated `backend/internal/database/sqlc/`, `backend/internal/github/api.go`, `backend/internal/github/api_test.go` and `backend/internal/branch/`.

- [x] Add `branches` with UUID v7 ID, composite task/repository/member foreign keys, scoped unique repository/name and workspace/key constraints, 32-byte request fingerprint, captured base SHA, attempt timestamp, safe error code and the contract states `pending`, `created`, `failed`, `conflict`, `unknown`. A confirmed creation requires a remote SHA.
- [x] Generate sqlc queries to reserve, look up by ID or key, atomically claim an attempt, finalize with a conditional update and list authorized operations with UUID cursor paging.
- [x] Implement a branch ref adapter that resolves one exact `refs/heads/` ref and creates a new ref only. Validate the returned ref and SHA. Preserve the existing bounded client and safe provider errors.
- [x] Use fake HTTP tests for exact ref matching, successful creation, rejected creation, pre-existing ref and ambiguous transport/5xx outcomes. Verify the new migration up/down/up against a disposable PostgreSQL instance.

### 3. Creation, reconciliation and authorization

Files: `backend/internal/branch/creation.go`, `backend/internal/branch/creation_http.go`, `backend/internal/repository/service.go`, `backend/cmd/api/main.go`, `backend/internal/database/phase07_integration_test.go` and `frontend/src/lib/auth-proxy.ts`.

- [x] Add the existing contract's POST `tasks/{task_id}/branches`, GET `tasks/{task_id}/branches`, GET `branches/{branch_id}` and GET `workspaces/{workspace_id}/branches`. Use the existing canonical UUID idempotency header convention, CSRF middleware, rate limits and strict request decoding.
- [x] Validate task visibility, role and active repositories. Require effective push permission against the target repository through `repository.LookupInstalled` and recheck local state under the workspace/member then sorted repository lock order. Validate the task number and naming template with `workspace.ValidateBranchName` and base ref with `validBase`.
- [x] Include actor, task, target repository, base ref, target name and optional suggestion ID in the canonical request fingerprint. Validate a supplied suggestion against its task and repository. Replay the same key/payload and reject mismatches; competing names must make at most one provider attempt per reservation.
- [x] Resolve the base SHA and check for an existing target. Persist the SHA and claim the attempt in one transaction before the remote create. Keep transactions short and provider calls bounded. Record outcomes and activity atomically using `activity.Record`.
- [x] On definitive refusal, persist `failed` or verified `conflict`. On ambiguous results, persist `unknown`. A crash after claiming the attempt is uncertain; a subsequent read or same-key replay checks the remote ref without replaying the create. Use a bounded grace period for a still-running request, and conditional updates that cannot overwrite a confirmed response.
- [x] List branch associations only when the actor can read both the task's current primary repository and the linked repository. Recheck local proofs before returning. Preserve archived task associations and retained history after a task repository change.
- [x] Test viewer denial, GitHub read-only access, cross-workspace repository and ID denial, permission revocation before claim, invalid base/name, duplicate names, idempotency mismatch, multiple linked branches, archive/move history, concurrent replays, lost response and restart reconciliation. Assert that no unauthorized request issues a provider mutation and that an uncertain response never becomes a confirmed creation from ref observation alone.

### 4. Explicit confirmation and branch history

Files: `frontend/src/features/branches/branch-name-dialog.tsx`, `frontend/src/features/branches/branches-panel.tsx`, `frontend/src/features/tasks/tasks-panel.tsx`, `frontend/src/lib/auth-proxy.ts` and related tests.

- [x] After valid inputs, show a confirmation step with the repository, base ref and target name. Only the confirmation action calls the POST endpoint. Keep the stable UUID idempotency key across retries of the same reviewed input and prevent simultaneous submissions.
- [x] Handle 200, 201 and 202 responses and render `pending`, `created`, `failed`, `conflict` and `unknown` with actionable status text. Preserve the reviewed payload and key after an ambiguous browser response. Refresh status through the branch detail endpoint.
- [x] Display task-linked branches in the task detail and workspace branch operations in the Branches page. Retain the distinct remote refs view. Offer a GitHub link and copyable `git fetch origin` / `git switch --track origin/<validated-name>` only for confirmed created branches, with repository context and the local-branch alternative.
- [x] Test cancellation, deliberate confirmation, double clicks, retry key reuse, unknown status, recovery, multiple branches, read-only tasks and safe command rendering. Extend the local browser fixture to verify 360, 390 and 1280 CSS pixels, Light/Dark/System, keyboard focus, long and short content, error/empty/loading/recovery, and 200% zoom.

### 5. Verification and rollback

- [x] Run focused and full Go tests, integration-tag vet, Go build, sqlc diff and formatting checks. Run the disposable PostgreSQL integration suite, including migration round trip and concurrency checks.
- [x] Run frontend Vitest, Next type generation, TypeScript, ESLint, production build, browser fixture, OpenAPI validation, generated type consistency, contract tests and Git diff checks.
- [x] Record actual evidence in the Phase 07 review report, check changed files for secrets, and update only verified tracker items. Keep independent review pending until authorized and completed. See [Phase 07 verification](../../PHASE_07_REVIEW.md) for current evidence and outstanding review.
- [x] Rollback during local development by retaining the previous application version and testing migration down/up exclusively on disposable data. A deployed downgrade dropping branch history requires a separately authorized data-preserving migration or backup/restore plan. Keep durable unknown reservations; rollback never deletes a GitHub branch.
