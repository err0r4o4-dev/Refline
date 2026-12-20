# Automatic Member Sync Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A GitHub-managed workspace keeps its member roster current without the owner pressing "Sync members".

**Architecture:** Signed webhooks no longer only change repository state. They also bump a per-workspace `membership_epoch` in PostgreSQL, so every server instance sees the change and re-reconciles the affected actors at once. Webhooks cannot import the roster themselves, because Refline holds only GitHub App user access tokens and no installation token. A manager's session therefore performs the import: opening the Members page calls the existing sync endpoint with `if_stale=true`, and the server syncs only when the roster is stale.

**Tech Stack:** Go, chi, pgx, sqlc, goose migrations, PostgreSQL, Next.js, TanStack Query, OpenAPI.

**Spec:** Conversation decision on 2026-12-21 (options 1 and 2: webhook invalidation plus sync on page open). Builds on `docs/superpowers/plans/2026-12-21-github-managed-workspaces.md`.

## Global Constraints

- Webhook processing stays in one transaction with `RecordDelivery`; a failed bump returns 503 so GitHub redelivers.
- Webhooks never read or write workspace members, and never call GitHub.
- Failures are never cached; an unavailable GitHub still fails requests closed.
- Additive migration only; the `Down` migration must preserve memberships, tasks and history.
- `POST /workspaces/{id}/members/sync` without `if_stale` keeps today's behavior and response `{synced: true}`.
- Do not run git index, history or branch operations unless the user instructs it. Plan steps contain no commit step for that reason.

## Review Focus

- Epoch bumped by a webhook while a sync or reconciliation is in flight: the result must not be recorded as fresh or as synced.
- Duplicate webhook delivery must not bump twice or skip the bump on a retry after a failed delivery.
- A `member` event for repository A must not invalidate workspaces connected only to repository B or to another installation.
- Automatic sync by a manager who has lost admin access on a connected repository must fail quietly (no role changes, no removals) and show a retry control.
- Opening the Members page repeatedly, in several tabs or by several managers, must not call GitHub more than once per stale period.

## Findings that shape the design

- `Service.SyncMembers` needs the acting manager's token (`s.tokens.GitHubToken(ctx, actor)`), and `webhook.Handler` holds only `pool` and the secret. A webhook therefore cannot import a roster.
- `webhook.plan` handles only `installation.*`, `installation_repositories.*`, `repository.*` and `github_app_authorization.revoked`. A collaborator added, removed or re-permissioned on GitHub produces no handled event today, so Refline learns of it only through a manual or automatic sync.
- `freshness` in `backend/internal/repository/reconcile_cache.go` is process-local, so another instance never sees an invalidation.
- GitHub must deliver the `member` event to Refline. That is a GitHub App setting and is not verified in this repository or session; Task 6 lists it as an external step that needs separate authorization for a live test.

## File Structure

- Create `backend/migrations/00009_membership_epoch.sql`: epoch and sync columns.
- Modify `backend/queries/github_membership.sql`: epoch queries; regenerate `backend/internal/database/sqlc/`.
- Modify `backend/internal/repository/reconcile_cache.go`, `github_membership.go`, `http.go`: epoch-aware cache and conditional sync.
- Modify `backend/internal/webhook/webhook.go`: bump epoch, handle `member`.
- Modify `docs/openapi.yaml`: `if_stale` query parameter and `skipped` response field.
- Modify `frontend/src/features/members/members-panel.tsx` and `members-panel.test.tsx`: automatic sync on open.
- Modify `docs/superpowers/plans/2026-12-21-github-managed-workspaces.md`: replace the reuse-limit note.

---

### Task 1: Membership epoch storage

**Files:**
- Create: `backend/migrations/00009_membership_epoch.sql`
- Modify: `backend/queries/github_membership.sql`
- Test: `backend/internal/database/migration_integration_test.go` (extend the existing round trip)

**Interfaces:**
- Produces (sqlc, `sqlc.Queries`):
  - `ManagedWorkspacesForActor` returns rows `{WorkspaceID uuid.UUID, MembershipEpoch int64}` instead of bare IDs.
  - `BumpMembershipEpoch(ctx, workspaceIDs []uuid.UUID) error`
  - `WorkspacesForRepository(ctx, WorkspacesForRepositoryParams{GithubInstallationID, GithubRepoID int64}) ([]uuid.UUID, error)`
  - `GetRosterState(ctx, workspaceID uuid.UUID) (GetRosterStateRow{MembershipEpoch, RosterSyncedEpoch int64, RosterSyncedAt pgtype.Timestamptz}, error)`
  - `MarkRosterSynced(ctx, MarkRosterSyncedParams{WorkspaceID uuid.UUID, Epoch int64}) error`

- [ ] **Step 1: Extend the migration round-trip test** to assert that after `Up` the three columns exist on `github_managed_workspaces` with defaults `0`, `0`, `NULL`, and that `Down` then `Up` keeps existing `github_managed_workspaces` rows.
- [ ] **Step 2: Run** `go test ./internal/database -run TestDisposableMigrationRoundTrip` using the repo's disposable PostgreSQL pattern. Expected: FAIL, columns missing.
- [ ] **Step 3: Add `00009_membership_epoch.sql`.** `Up`: `ALTER TABLE github_managed_workspaces ADD COLUMN membership_epoch bigint NOT NULL DEFAULT 0, ADD COLUMN roster_synced_epoch bigint NOT NULL DEFAULT 0, ADD COLUMN roster_synced_at timestamptz`. `Down`: drop the three columns.
- [ ] **Step 4: Write the five queries.** `BumpMembershipEpoch` is `UPDATE ... SET membership_epoch = membership_epoch + 1 WHERE workspace_id = ANY($1)`, ordered by `workspace_id` to keep lock order stable. `MarkRosterSynced` sets `roster_synced_epoch = $epoch, roster_synced_at = now()` and never lowers the epoch. `WorkspacesForRepository` returns workspaces with an active or unavailable repository row for that installation and repository ID, regardless of state, so an unavailable repository is still invalidated.
- [ ] **Step 5: Regenerate sqlc** with the repo's own command (read the sqlc config and package scripts first; do not guess it). Run the Step 2 command. Expected: PASS.

### Task 2: Epoch-aware reconciliation cache

**Files:**
- Modify: `backend/internal/repository/reconcile_cache.go`, `backend/internal/repository/github_membership.go:271-305`
- Test: `backend/internal/repository/reconcile_cache_test.go`, `backend/internal/database/github_management_integration_test.go`

**Interfaces:**
- Consumes: Task 1 `ManagedWorkspacesForActor` rows.
- Produces: `freshness.due(actor uuid.UUID, workspaces []workspaceEpoch) []workspaceEpoch` and `freshness.mark(actor, workspace uuid.UUID, generation uint64, epoch int64, started time.Time)` with `type workspaceEpoch struct{ ID uuid.UUID; Epoch int64 }`. An entry is due when its stored epoch differs from the current one.

- [ ] **Step 1: Write failing unit tests** in `reconcile_cache_test.go`: `TestFreshnessDueWhenEpochChanges` (mark at epoch 3, `due` with epoch 4 returns the workspace, with epoch 3 does not) and `TestFreshnessIgnoresMarkWhenGenerationChanged` kept green with the new signature.
- [ ] **Step 2: Write failing integration test** `TestReconcileRepeatsAfterEpochBumpFromAnotherInstanceDisposable`: two `repository.Service` instances over one database; instance A reconciles an actor, `BumpMembershipEpoch` runs through a separate connection, GitHub fake now denies the actor; instance A's next request removes the member within the same second even though the TTL is 60 seconds.
- [ ] **Step 3: Run** `go test ./internal/repository -run Freshness` and the integration test. Expected: FAIL to compile or fail.
- [ ] **Step 4: Implement.** `ReconcileActor` reads the epoch with the workspace list, so an epoch bump before the GitHub read is always observed. The epoch stored by `mark` is the one read before any GitHub call. Keep generation, TTL and failure handling unchanged.
- [ ] **Step 5: Run** both commands again plus `go test ./internal/repository`. Expected: PASS.

### Task 3: Webhooks bump the epoch and handle `member`

**Files:**
- Modify: `backend/internal/webhook/webhook.go`
- Test: `backend/internal/database/phase04_integration_test.go` (existing `TestRepositoryMemberWebhookDisposable` pattern) or a new `webhook_epoch_integration_test.go` next to it

**Interfaces:**
- Consumes: Task 1 `BumpMembershipEpoch`, `WorkspacesForRepository`.
- Produces: `plan` handles `member.added`, `member.removed`, `member.edited` (payload fields `repository.id` and `installation.id`). Epoch bumps run for `installation.deleted|suspend|unsuspend`, `installation_repositories.added|removed` and the `member.*` actions, inside the existing `change` closure so they share the delivery transaction.

- [ ] **Step 1: Write failing integration tests**, using signed deliveries as the existing webhook test does:
  - `TestWebhookInstallationSuspendBumpsEpochOnlyForItsWorkspaces`: two workspaces on different installations; only the suspended one's epoch goes from 0 to 1.
  - `TestWebhookMemberRemovedBumpsEpochForConnectedWorkspaces`: a `member` delivery for repository A bumps workspaces connected to A and not a workspace connected to B on the same installation.
  - `TestWebhookDuplicateDeliveryBumpsOnce`: the same delivery ID twice leaves the epoch at 1.
  - `TestWebhookFailedBumpIsRedelivered`: force the bump to fail, expect 503 and no delivery row; a retry succeeds and bumps once.
  - `TestWebhookMemberPayloadWithoutRepositoryIsRejected`: missing `repository.id` returns 400 and changes nothing.
- [ ] **Step 2: Run** `go test ./internal/database -run Webhook`. Expected: FAIL.
- [ ] **Step 3: Implement** in `plan`: validate `member.*` like `repository.*` (positive IDs). For `installationState` and `repositoriesState`, collect `row.WorkspaceID` values and call `q.BumpMembershipEpoch` after the activity records. For `member.*`, call `WorkspacesForRepository` then bump. Do not take any `workspaces` row lock in the webhook (see Phase 5 review V2).
- [ ] **Step 4: Run** the Step 2 command plus `go test ./internal/webhook ./internal/database`. Expected: PASS. Add a deadlock check: run the existing concurrent task/webhook test from the Phase 5 review under `-race -count=5`.

### Task 4: Conditional sync endpoint

**Files:**
- Modify: `backend/internal/repository/github_membership.go:190-228`, `backend/internal/repository/http.go:28,164-167`, `docs/openapi.yaml`
- Test: `backend/internal/database/github_management_integration_test.go`, `tests/` OpenAPI contract run (`tools/openapi/runtime-contract.mjs`)

**Interfaces:**
- Consumes: Task 1 `GetRosterState`, `MarkRosterSynced`.
- Produces: `(*Service).SyncMembers(ctx, actor, workspaceID uuid.UUID, onlyIfStale bool) (skipped bool, err error)`; constant `MaxRosterAge = 10 * time.Minute`. HTTP: `POST /api/v1/workspaces/{workspace_id}/members/sync?if_stale=true` returns `{"synced": true, "skipped": <bool>}`; `skipped` is omitted when false.

- [ ] **Step 1: Write failing integration tests:**
  - `TestSyncMembersIfStaleSkipsFreshRoster`: after a sync, `onlyIfStale=true` returns `skipped=true` and makes zero GitHub calls.
  - `TestSyncMembersIfStaleRunsAfterEpochBump` and `...AfterMaxRosterAge`.
  - `TestSyncMembersForcedAlwaysRuns`: `onlyIfStale=false` always syncs.
  - `TestSyncMembersDoesNotMarkSyncedWhenEpochBumpedDuringSync`: the epoch changes between reading the roster and commit; `roster_synced_epoch` stays at the older value, so the next conditional call syncs again.
  - `TestSyncMembersIfStaleDeniedForNonManagerAndManualWorkspace`: 403 as today; no state change.
  - `TestSyncMembersIfStaleFailureLeavesMembersAndStaysStale`: provider error or lost admin returns the error, no member removed, workspace still stale.
- [ ] **Step 2: Run** `go test ./internal/database -run SyncMembers`. Expected: FAIL.
- [ ] **Step 3: Implement.** Inside the existing workspace-locked transaction: read `GetRosterState` before fetching the roster, return `skipped=true` when `onlyIfStale` and `epoch == synced_epoch` and `now - synced_at < MaxRosterAge`; after `syncConnectedRoster` call `MarkRosterSynced` with the epoch read at the start; commit; keep `s.fresh.forgetWorkspace`. The authorization checks (`requireManager`, `IsGitHubManaged`) run before the staleness check. Parse `if_stale` in `syncMembersHTTP` and reject non-boolean values with `apperr.ErrInvalid`.
- [ ] **Step 4: Update `docs/openapi.yaml`:** optional `if_stale` boolean query parameter, optional `skipped` response property, documented 400 for an invalid value. Run the OpenAPI lint and runtime contract commands from `package.json` (read the scripts first).
- [ ] **Step 5: Run** the Step 2 command and `go test ./...` for the touched packages. Expected: PASS.

### Task 5: Sync on opening the Members page

**Files:**
- Modify: `frontend/src/features/members/members-panel.tsx:37,59`, `frontend/src/lib/api-types.ts` only if the sync response type is shared there
- Test: `frontend/src/features/members/members-panel.test.tsx`

**Interfaces:**
- Consumes: Task 4 `POST workspaces/{id}/members/sync?if_stale=true` returning `{synced: boolean; skipped?: boolean}`.
- Produces: no new exports. The primary "Sync members" button is removed from the normal state. A secondary "Try sync again" button shows only after an automatic sync failed.

- [ ] **Step 1: Write failing tests** with the existing fetch-mock style in `members-panel.test.tsx`:
  - `syncs once on open for an owner of a managed workspace` (one POST with `if_stale=true`, member list refetched after success).
  - `does not sync again on re-render`.
  - `does not sync for member and viewer roles, or for a manual workspace`.
  - `shows "Syncing members…" while pending and nothing visible when skipped`.
  - `shows the error and a "Try sync again" button after failure; clicking it sends a POST without `if_stale`, so the retry is forced.`
  - `does not render "Sync members" button`.
- [ ] **Step 2: Run** `npm test -- members-panel` in `frontend` (confirm the script name in `package.json`). Expected: FAIL.
- [ ] **Step 3: Implement.** Replace `sync` with a mutation taking `{force:boolean}`; fire it from a `useEffect` guarded by a `useRef` flag when `githubManaged && manager`. Keep `RequestError` for failures. Update `tests/domain-browser.mjs:128,141` which click "Sync members": the browser test must instead open the page and wait for "browserdev" to appear.
- [ ] **Step 4: Run** the Step 2 command, the frontend type check and lint scripts, then `tests/domain-browser.mjs` only if the repo's browser test setup runs locally without a live GitHub call.

### Task 6: Documentation, external setting and review

**Files:**
- Modify: `docs/superpowers/plans/2026-12-21-github-managed-workspaces.md:25-26`, `docs/SECURITY.md` GitHub test list, and the phase review doc for this branch

- [ ] **Step 1: Replace the reuse-limit note** to say webhooks now bump `membership_epoch` across instances, a negative result is still reused until the epoch changes or the TTL passes, and members who never see a manager open the page still wait for the next manager visit or `MaxRosterAge`.
- [ ] **Step 2: Add the GitHub App requirement** to the deployment notes: subscribe to the `member` event. State that this is not verified until a separately authorized live test, and that without it the page-open sync plus `MaxRosterAge` still bound staleness to 10 minutes after a manager visit.
- [ ] **Step 3: Run the full gates:** backend `go vet`, `go test ./...` with the disposable database, frontend lint, type check and unit tests, build, and OpenAPI lint. Report any gate that cannot run.
- [ ] **Step 4: Independent review (required).** This changes authorization invalidation and a concurrency invariant, so request the `independent-reviewer` with a scoped diff, the Review Focus list and check output. Only with your explicit delegation approval. If it is not approved, record the review as unmet in the report.

## Self-Review

- Coverage: option 1 is Tasks 1-3 (webhook invalidation, with the roster import deferred to a manager's token), option 2 is Tasks 4-5, and each Review Focus line has a named test (Tasks 2-5).
- Names checked across tasks: `membership_epoch`, `roster_synced_epoch`, `roster_synced_at`, `BumpMembershipEpoch`, `MarkRosterSynced`, `MaxRosterAge`, `if_stale`, `skipped`.
- Not covered by design: a workspace whose managers never open the Members page. Closing that gap needs a server credential (GitHub App installation token) or a background job, which this plan does not add.
