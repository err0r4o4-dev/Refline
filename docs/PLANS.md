# Refline Implementation Plan

**Goal** — Ship a product for teams to manage GitHub-connected tasks, create reviewed branches with AI naming assistance and merge them through pull requests.

**Architecture** — Next.js communicates with a Go modular monolith using the OpenAPI REST contract. PostgreSQL stores durable data and operation state. GitHub and the naming provider are called through scoped, testable adapters.

**Tech stack** — Next.js, TypeScript, Tailwind, Go, Chi, pgx, sqlc, Goose, PostgreSQL, Docker Compose, GitHub Actions.

**Specifications** — [PRD](PRD.md), [Architecture](ARCHITECTURE.md), [Database](DATABASE.md), [Design system](DESIGN_SYSTEM.md), [Security](SECURITY.md), [OpenAPI](openapi.yaml). Track progress in [TODO](../TODO.md).

The checkboxes below describe the planned steps and were not updated during implementation. [TODO](../TODO.md) and the phase reviews record what was verified.

## Release state (2027-01-02)

- `main` (`3d1df73`, PR #35) contains everything up to migration 00027, and its CI passed.
- The activity links and the reopening after new commits, with migration 00028, are only on `feature/Activity`.
- A push to `main` deploys to Vercel, but migrations do not run by themselves. This repository has no record of which migrations production has. Check that before the next release, and apply the missing ones in their order before the API that needs them.

## Global constraints

- Use UUID v7 for internal entity IDs and visible task identifiers such as REF-024.
- Use host ports 3100, 8100 and 5433.
- Preserve the Refline brand and Light/Dark/System themes. Use modal forms and responsive task detail.
- Handle permissions and tenant isolation in the backend.
- Use 9Router for naming proposals only and allow manual input. Verify provider configuration and model before live integration.
- Allow multiple branches per task and explicit confirmation before GitHub mutations.
- Execute tasks in reviewable increments. Follow applicable user authorization for Git operations, deployments, external calls and independent review.

## Phase 01 — Final planning and design

**Outputs** — all planning documents, draft API contract, review decisions and approved visual mockups.

- [ ] Review PRD acceptance criteria, API paths, database invariants and permissions together.
- [ ] Confirm exact package/runtime versions and integration feasibility from official documentation.
- [ ] Create board, mobile, branch and modal prototypes in both themes using the supplied Refline reference.
- [ ] Resolve permission, branch recovery, session lifetime and provider compatibility questions before implementing sensitive flows.

## Phase 02 — Foundation

**Create** `frontend/package.json`, `frontend/src/app/`, `backend/go.mod`, `backend/cmd/api/main.go`, `backend/internal/config/`, `backend/internal/database/`, `compose.yaml`, `.gitignore`, empty environment example files, `backend/sqlc.yaml`, initial workflows and test fixtures.

**Interfaces** — Go serves `GET /api/v1/health/live` and `GET /api/v1/health/ready`. Next.js forwards the API route to Go at the configured internal URL. Database readiness requires a successful bounded database check.

- [ ] Scaffold and pin compatible versions. Create a minimal route and verify host ports.
- [ ] Write Go configuration and health endpoint tests covering missing configuration, valid config and database unavailable state.
- [ ] Implement typed configuration, structured errors, health endpoints, pgx connection pool, graceful shutdown and forwarding.
- [ ] Define frontend lint/typecheck/unit/build scripts, backend build/test commands and a CI workflow running local fake-provider checks.
- [ ] Test the Compose configuration locally and verify a disposable database migration smoke test.

**Acceptance** — correct service ports; health reports unavailable database accurately; no required secrets in client bundle or tracked files; baseline build and lint pass.

## Phase 03 — Authentication and workspace

**Create** `backend/internal/auth/`, `backend/internal/workspace/`, `backend/internal/middleware/`, `backend/migrations/` and `backend/queries/` for identity, session and membership; `frontend/src/features/auth/`, `frontend/src/features/workspace/` and relevant pages.

**Interfaces** — OAuth begin/callback, session profile/logout, workspace list/create/detail/settings in the contract. Session middleware exposes verified identity. Every workspace service receives actor and workspace UUID.

- [ ] Test invalid OAuth state, seven-day absolute and 24-hour idle expiry, expired/revoked token, session rotation and CSRF failure with fake OAuth provider.
- [ ] Implement session and identity schema using UUID v7, constrained workspace membership, OAuth adapter and cookie handling.
- [ ] Test workspace creation transaction, role matrix, cross-tenant UUID lookup and last-owner rules.
- [ ] Implement workspace APIs and login/onboarding modal flows with error recovery.
- [ ] Verify frontend request handling, protected routes, keyboard operation and theme preference.

**Acceptance** — same-origin session workflow works, unauthorized requests fail, owner membership and workspace creation are atomic.

## Phase 04 — Repository and invitation integration

**Create** `backend/internal/github/`, `backend/internal/repository/`, `backend/internal/member/`, migration/query files, activity schema and `frontend/src/features/repository/`, `frontend/src/features/members/`.

**Interfaces** — repository discovery/connect/disconnect, remote base branch listing, member role changes, invitations and signed webhooks per OpenAPI. GitHub adapter resolves identity/installation/repo, checks effective access and executes minimal authorized operations.

- [ ] Confirm GitHub OAuth/App token sources, installation flow, applicable permissions, invitation API and organization limitations.
- [ ] Test invalid repo/installation mapping, revoked permissions, cross-workspace access and read-only roles.
- [ ] Implement scoped repository connection and discovery. Store installation identity and connection state. Bind newly created workspaces to a single permanent repository, reject new associations, and allow reconnection of existing repositories. Preserve legacy multi-repository records during migration.
- [ ] Test invitations with matching/mismatched GitHub identities, partial success, seven-day expiry, repeated requests, distinct repository IDs, role escalation and unsupported or insufficient requested repository access. Implement durable per-repository requested permissions, outcomes and membership transitions.
- [ ] Test webhook signature, raw body size and duplicate delivery. Implement only supported events and durable deduplication.
- [ ] Build repository and member dialog experiences, pending states and actionable errors.
- [ ] Verify local mock integration and permission regression coverage. Live GitHub tests require an authorized test repository and explicit approval.

**Acceptance** — invite acceptance cannot grant an unauthorized member access; repo disconnect or revoked provider access blocks future protected operations; audit history remains available to eligible actors.

## Phase 05 — Tasks, board and design system implementation

**Create** `backend/internal/task/`, task/label migration and query files, `frontend/src/components/ui/`, `frontend/src/components/layout/`, `frontend/src/features/tasks/` and board/list pages.

**Interfaces** — task CRUD/archive, labels, status, position and version; list filters and cursor pagination. A task contains display_id and scoped assignee/label UUIDs. TaskUpdate optionally changes the primary repository subject to same-workspace access and optimistic concurrency checks.

- [ ] Write tests for concurrent task numbers, cross-workspace associations, invalid statuses/fields, stale versions, primary repository moves with inaccessible or cross-workspace destinations, retained branch history and transaction rollback.
- [ ] Implement task persistence, workspace counter and validation, then task/label APIs.
- [ ] Implement semantic design tokens, theme switch, shell, cards, board/list and popup forms.
- [ ] Implement status updates through drag/drop and accessible status control. Handle stale versions by refreshing and presenting conflict feedback.
- [ ] Add search, filters, assignee selection, priority, due date, labels and My tasks.
- [ ] Verify 360/390/1280px, Light/Dark/System, 200% zoom and long content, loading/empty/error and recovery.

**Acceptance** — no task number collision, no cross-tenant assignment, and board/list state matches committed API results.

## Phase 06 — AI branch suggestions

**Create** `backend/internal/ai/`, relevant `backend/internal/branch/` naming service and tests, suggestion migration/query files, `frontend/src/features/branches/`.

**Interfaces** — naming adapter receives bounded task fields, task number, selected type and validated template and returns a candidate string or typed error. POST branch-suggestions returns a validated suggestion resource.

- [ ] Verify 9Router protocol and selected model configuration. Decide whether the planned Go OpenAI-compatible client is appropriate.
- [ ] Test default/custom naming grammar, invalid template, invalid provider output, quota races, timeout and manual entry.
- [ ] Implement template validation, bounded request construction, structured response parsing, quota reservations and safe logging.
- [ ] Implement suggestion endpoint and modal with regenerate, editing and manual input.
- [ ] Test with fake 9Router responses; live use requires explicit approval and configured usage limits.

**Acceptance** — the API returns only a validated branch proposal, unknown requests preserve usage evidence and manual input remains usable.

## Phase 07 — GitHub branch creation and activity

**Create/extend** `backend/internal/branch/`, `backend/internal/github/`, branch operation migration/query files, `backend/internal/activity/`, `frontend/src/features/branches/` and activity views.

**Interfaces** — POST task branch with Idempotency-Key, selected repo, base branch and target name; returns confirmed resource or pending operation. GET branch detail returns persisted status. Repository remote refs and task-linked branch list are distinct APIs.

- [ ] Write tests for same-name concurrency, idempotency mismatch, permission revocation, invalid base, remote conflict, timeout after remote creation and restart reconciliation.
- [ ] Implement durable reservations, base SHA capture, bounded remote ref creation and safe outcome reconciliation.
- [ ] Record activity with confirmed actor/outcome and no secrets. Scope activity visibility to actor permissions and repository access.
- [ ] Build a confirmation modal with base selection, name and branch preview. Disable duplicate submission and show pending/unknown/conflict status.
- [ ] Render a validated switch command and GitHub link only for confirmed created branches. Verify multiple branches per task and cross-repository choices only for legacy multi-repository workspaces.
- [ ] Verify all fake-provider tests and reconcile simulated lost response without assuming success.

**Acceptance** — no silent duplicate creation, unresolved operations remain visible, and only confirmed created branches show checkout guidance.

## Phase 08 — System validation

**Create/extend** Vitest and React Testing Library suites, Playwright E2E fixtures, Go integration tests, contract checks and migration validation.

- [ ] Validate the OpenAPI contract with an installed validator and generated client types. Detect request/response drift.
- [ ] Run Go unit, integration, build and vet checks. Run frontend unit, component, lint, type and build checks.
- [ ] Test database up/down/up on an isolated instance and rollback after simulated multi-row failure.
- [ ] Test end-to-end login fixture, invitation fixture, task CRUD, branch suggestion, branch creation, denied role, duplicate click and uncertain provider outcomes.
- [ ] Verify theme, mobile emulation, keyboard, focus, zoom and accessible status updates.
- [ ] Obtain authorized independent architecture/security review and address verified findings before release.

**Acceptance** — checks pass with recorded actual output. Document any unavailable required verification as blocked.

## Phase 09 — Deployment readiness and release

**Create/extend** Dockerfiles, provider deployment configurations, health checks, CI and operational instructions only within authorized scope.

- [ ] Confirm Vercel, Neon and Cloudflare configuration, allowed origins, HTTPS, callback URLs, secret stores and private database connectivity.
- [ ] Verify backups and restore on disposable infrastructure; document rollback and migration sequencing.
- [ ] Verify authenticated API responses cannot be shared-cached.
- [ ] Obtain authorization for live provider checks, deployment target, version, impact and rollback.
- [ ] Run approved smoke checks and document observed results.

**Acceptance** — Refline meets MVP release criteria and has a tested recovery path before public use.

## Phase 10 — Merge through pull requests

Implemented and verified with fake providers. Live checks and part of the independent review are open, see [TODO.md](../TODO.md). Follow the [design](superpowers/specs/2026-12-23-merge-through-pull-requests-design.md). Each step has its own implementation plan and is verified before the next one begins.

1. Merge: [implementation plan](superpowers/plans/2026-12-23-phase-10-step-1-merge.md).
2. CI results: [implementation plan](superpowers/plans/2026-12-24-phase-10-step-2-ci-results.md).
3. Merges made outside Refline: [verification](PHASE_10_REVIEW.md).
4. Branch deletion: [implementation plan](superpowers/plans/2026-12-24-phase-10-step-4-branch-deletion.md).
5. Discord and Slack notifications: [implementation plan](superpowers/plans/2026-12-24-phase-10-step-5-notifications.md).

**Acceptance** — requirements R13 to R17 in the [PRD](PRD.md) pass with fake providers, and an authorized independent review is complete before production use.

## Merged status and automatic Done (2026-12-24)

Implemented and tested with a fake GitHub. `main` contains it. Follow the [design](superpowers/specs/2026-12-24-merged-status-design.md) and the [implementation plan](superpowers/plans/2026-12-24-merged-status.md). The settings and release order are in [Cloud deployment](CLOUD_DEPLOYMENT.md#ci-after-a-merge).

**Acceptance** — requirement R18 in the [PRD](PRD.md) passes with fake providers, an authorized independent review is complete, and passing, failing and re-run CI are checked with a real merge in a test repository.

## API latency (2026-12-24)

All three steps are implemented and tested with a fake GitHub. `main` contains it. The independent review approved step 2 without critical or important findings. Follow the [design](superpowers/specs/2026-12-24-api-latency-design.md) and the [implementation plan](superpowers/plans/2026-12-24-api-latency.md).

1. Fewer GitHub rounds for workspace lists: implemented.
2. Remembered read access for lists, up to 60 seconds: implemented, [measurement](AUDIT_2026-12-23.md#overview-after-remembering-list-access).
3. Navigation feedback and task refresh (Tasks 6 and 7): implemented. The browser check on the local fixture passed 11 of 11 items.

Open: the comparison with Vercel and Neon usage, production request times, and a check with the real GitHub and its `member` webhooks.

### Release and undo order

- Deploy the API before the frontend. To undo, roll the frontend back first.
- The task refresh depends on step 2. Revert it before step 2 or together with it. Otherwise every refresh calls GitHub.
- `main` also contains the Phase 10 work and its migrations. The "Open before production" lists in the [Phase 10 review](PHASE_10_REVIEW.md) still name open live checks.

**Acceptance** — the acceptance list in the design passes.

## Board filters in the URL (2026-12-25)

See the [design](superpowers/specs/2026-12-25-board-filters-in-url-design.md) and the [plan](superpowers/plans/2026-12-25-board-filters-in-url.md).

Release migration 00019 first, then the API, then the frontend. The old API rejects the new sign-in destinations, so a frontend released first breaks sign-in from links. Undo in the reverse order. A sign-in to a board that is in progress during the undo fails, and the person signs in again. This can affect sign-ins started in the last 10 minutes.

## Restore archived tasks (2026-12-26)

See the [design](superpowers/specs/2026-12-26-restore-archived-tasks-design.md) and the [plan](superpowers/plans/2026-12-26-restore-archived-tasks.md).

No migration. Release the API before the frontend. An older API ignores `archived=true` and would show active tasks in the Archived view. Undo in the reverse order.

## Restore a deleted branch (2026-12-26)

See the [design](superpowers/specs/2026-12-26-restore-deleted-branch-design.md) and the [plan](superpowers/plans/2026-12-26-restore-deleted-branch.md).

Release migration 00020 first, then the API, then the frontend. The migration sets the last commit of merged branches that were deleted earlier. Undo in the reverse order. Before undoing the migration, resolve pending and unknown restores as described in [DATABASE](DATABASE.md).

## Branch state from GitHub (2026-12-28)

See the [design](superpowers/specs/2026-12-28-branch-commits-design.md) and the [plan](superpowers/plans/2026-12-28-branch-commits.md).

Release migrations 00021, 00022 and 00023 first, then the API, then the frontend. Undo in the reverse order.

## Delete archived tasks, task IDs in names, member management (2026-12-29)

See the designs for [deletion](superpowers/specs/2026-12-29-delete-archived-tasks-design.md), [task IDs](superpowers/specs/2026-12-29-task-id-in-branch-names-design.md) and [member management](superpowers/specs/2026-12-29-hybrid-member-management-design.md).

Release migrations 00024, 00025 and 00026 first, then the API, then the frontend. Undo in the reverse order. Read the limits of undoing 00024 and 00025 in [DATABASE](DATABASE.md) first.

## Activity links (2027-01-02)

See the [design](superpowers/specs/2027-01-02-activity-links-design.md) and the [plan](superpowers/plans/2027-01-02-activity-links.md). No migration. Release the API before the frontend, and undo in the reverse order.

## Reopen after new commits (2027-01-02)

See the [design](superpowers/specs/2027-01-02-reopen-after-merge-design.md) and the [plan](superpowers/plans/2027-01-02-reopen-after-merge.md).

Release migration 00028 first, then the API, then the frontend. Subscribe the GitHub App to `Push` events, otherwise only an open page finds new commits. Undo in the reverse order. Undoing the migration has an effect on tasks that were moved back, see [DATABASE](DATABASE.md).

## Branch rules (2027-01-02)

See the [design](superpowers/specs/2027-01-02-release-and-branch-rules-design.md) and the [plan](superpowers/plans/2027-01-02-branch-rules.md). This is the first of two steps. The second adds releases from one branch to another.

Release migration 00027 first, then the API, then the frontend. Nothing changes for anyone until an Owner saves rules. Undo in the reverse order. After the API is undone, no rule is enforced, and undoing the migration deletes the rules.

## UI redesign release

Ship the frontend redesign together after all seven steps in the [implementation plan](superpowers/plans/2026-12-28-ui-redesign.md) are verified. The redesign adds no API or schema changes. Release or roll back its frontend on its own. If the branch includes earlier unreleased work, follow the migration and API release order for those features first. Keep release and rollback scoped to the versions verified together.

## Review focus

| Risk | Owning phase and test |
| --- | --- |
| Stale repository access allows remote mutation | 04/07 permission revocation and effective access checks |
| Timeout occurs after provider created a branch | 07 unknown outcome and restart reconciliation |
| Concurrent task/branch creation violates uniqueness | 05/07 task counter and branch reservation races |
| Cross-tenant UUID in payload bypasses membership | 03–07 positive/negative tenant and related-entity tests |
| Dialog or long branch name blocks mobile use | 05/07 360px, 390px and 200% zoom interaction coverage |

## Quality commands

```powershell
pnpm --dir frontend lint
pnpm --dir frontend typecheck
pnpm --dir frontend test
pnpm --dir frontend build
Push-Location backend
go test ./...
go vet ./...
go build ./cmd/api
Pop-Location
docker compose config --quiet
```

`tests/foundation-smoke.ps1` covers migrations and the database integration suites, and `tests/domain-e2e.ps1` covers the browser scenario and the API contract. Run checks before marking the tracker items complete.

## Cloud deployment migration (approved 2026-12-21)

The hosted site moved to Vercel and Neon on 2026-12-21. The gates that are still open are in [TODO](../TODO.md#cloud-migration-tracking).

Target: Vercel Hobby Next.js and Go projects, Neon PostgreSQL Free, Cloudflare Workers AI Free and existing local Docker/9Router. Keep interim deployment available for rollback.

| Phase | Work and acceptance |
| --- | --- |
| 0 | Inspect current tree and baseline Go, frontend and database checks. Record current failures separately. |
| 1 | Verify model catalog, free allowance and REST protocol. User configures account-scoped token securely; verify plan and model with synthetic tasks before enabling production AI. |
| 2 | Reuse existing client; map provider quota failures to manual naming and reserve global/workspace/user allowance on PostgreSQL before calling Cloudflare. Preserve uncertain usage and reject simultaneous duplicate requests. |
| 3 | Use existing cmd/api Go entrypoint; configure bounded pool, signed per-client hosted OAuth rate limits, and review durable operation recovery and shared rate limits. Test concurrent instances and expired reservations. |
| 4 | Separate direct migration DSN from pooled runtime DSN; require PostgreSQL 18 for existing UUID functions; verify disposable migration round trip. |
| 5 | Configure two Vercel project roots, same-origin proxy, isolated environments and signed webhook access. Validate Linux build. |
| 6 | Run full local regressions and approved staging tests with synthetic inputs and disposable data. |
| 7 | Obtain independent security review, verify cost protection and restore/rollback evidence. |
| 8 | Await explicit production deployment approval, including DNS and GitHub settings. |

Rollback: keep the existing deployment and database available, stop new writes before a database cutover, restore a verified backup if necessary, and revert deployment configuration only after validating data consistency. Retain all AI usage reservations across retries.
