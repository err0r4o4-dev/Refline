# Phase 05 — Task management verification

Status — closed on local evidence. Final disposable database integration passed. Independent review returned approve with fixes. All High and Medium findings are fixed and re-reviewed. Low findings are fixed and checked by Main only. By decision, tasks stay hidden while the GitHub App has no access. Live GitHub, real devices and hosted CI were not tested. Evidence recorded on 2026-12-20.

## Implementation

- Added Goose migration `00003_tasks_labels.sql`, workspace-scoped task and label queries, generated sqlc bindings, transactional task number allocation, version checks, board positions, scoped foreign keys and archive behavior.
- Added task and label services with role checks, active GitHub App installation verification, transactional rechecks, related-entity validation and activity records. Task updates preserve existing relationships unless explicitly changed. Repository moves validate the source and destination and preserve task identity.
- Registered the OpenAPI task and label endpoints and same-origin proxy routes. Task payload limits accommodate the contract's Unicode descriptions; other payloads retain their existing limits.
- Added Project board and My Tasks navigation, Kanban and List views, search and filters, drag/drop and status selection, create/edit and label dialogs, and task detail with a desktop panel and mobile dialog. The application uses its existing semantic palette and theme preference.
- Extended the existing integration and browser fixtures. The database fixture exercises concurrent creation, rollback of invalid links, stale versions, repository moves, filtering, label removal and archive history. Branch entities belong to Phase 07 and are not yet present for an end-to-end retained-branch test.

## Verification

| Check | Status | Evidence |
| --- | --- | --- |
| Targeted Go task tests | PASS | `go test ./internal/task` after adding null handling and input validation |
| Go impacted tests | PASS | `go test ./...` after the review fixes |
| Go vet and build | PASS | `go vet ./...`, `go vet -tags=integration ./...` and `go build ./...` after the review fixes |
| sqlc generated code | PASS | sqlc 1.31.1 `diff` exit 0 after the review fixes |
| Frontend tests | PASS | Vitest 43 tests in 9 files |
| Frontend lint, typecheck and build | PASS | ESLint, Next typegen, TypeScript and Next production build exit 0 |
| Local browser fixture | PASS | `tests/auth-visual.mjs` on ports 13105 and 18105, Chrome headless, 1280/390/360 CSS pixels, touch emulation, Light/Dark/System, 200% zoom, loading/error/recovery, label/task create, drag/drop, accessible status control, conflict refresh, search, List, My Tasks, archive, read-only task in a disconnected repository, move dialog with conflict recovery, incomplete list notice and retry, and dialogs staying on top across the detail breakpoint. Not rerun after the Low fixes, which changed no frontend runtime code. |
| PostgreSQL integration, earlier implementation | PASS (historical within this phase) | PostgreSQL 18.7 disposable tmpfs, `go test -tags=integration ./internal/database -count=1 -v`, four tests passed in 2.147s including `TestTaskManagementDisposable` |
| Final PostgreSQL integration | PASS | `tests/foundation-smoke.ps1 -FrontendPort 13100 -ApiPort 18100 -DatabasePort 15433` exit 0 after the Low fixes. PostgreSQL 18.7 on tmpfs, four integration tests passed in 3.003s including `TestTaskManagementDisposable`. Health, session and database-outage smoke checks passed. The test project was removed and the development volume was not used. |
| Independent review | PERFORMED | User-authorized read-only `independent-reviewer`, static review of the task backend, migration and proxy routes. First verdict: approve with fixes. Re-reviews of the V2, V2b and M3 fixes of the M1 and M2 changes, and of the M4, M5 and M6 changes: approve. Two Low UI notes on the move dialog were fixed afterwards and verified by the browser fixture only. The L1–L5 fixes were not re-reviewed independently; they change no authorization rule, query or lock. Apart from the parts changed for these findings, the frontend task UI was not reviewed. |
| Real device / live GitHub / hosted CI | BLOCKED | Local fixture and touch emulation only; external actions were not authorized for this phase. |
| Retained branch history integration | NOT APPLICABLE | Branch persistence and branch APIs are planned for Phase 07. Phase 05 preserves task IDs and archives task rows. |

Browser screenshot directory from the final fixture is `C:\Users\title\AppData\Local\Temp\refline-auth-visual-z7UeyQ`. The fixture contains synthetic data only.

## Independent review findings

The reviewer found no confirmed cross-tenant or role bypass. Main checked the findings below against the code. All findings are fixed. M2 is fixed for repositories the GitHub App can still access, and hiding the rest is the chosen policy.

| ID | Severity | Finding | Evidence |
| --- | --- | --- | --- |
| V1 | Cleared | Role changes while waiting for the workspace lock | `LockAccessibleWorkspace` locks both `workspaces` and `workspace_members` rows, so PostgreSQL re-evaluates the membership row. |
| V2 | High, fixed | Task transactions can deadlock with GitHub webhooks | Reproduced on disposable PostgreSQL 18.7 with the real migrations. Tasks hold the workspace `FOR UPDATE`, then lock repository and installation. Webhooks lock the installation or repository, then need the workspace through the `activity_logs` foreign key. If the webhook is the victim it returns 503, and the suspension is not recorded until redelivery. |
| V2b | Medium, fixed | Repository moves lock source then destination, unsorted | Reproduced against a webhook locking the same repositories in ID order. |
| M1 | Medium, fixed | A label linked to a task in an inactive repository cannot be deleted by anyone | `DeleteLabel` requires a usable proof for every linked repository, including those of archived tasks. |
| M2 | Medium, fixed by policy | Tasks in a disconnected repository return 404 and cannot be moved out | `UsableInstallation` rejects every inactive repository. |
| M3 | Medium, fixed | A removed member who is still assigned blocks repository moves with 400 | Moves re-insert all assignees, `AddTaskAssignee` requires active membership, and `RemoveMember` keeps assignments. |
| M4 | Medium, fixed | Task listing makes several GitHub calls per repository, and one provider error fails the list | `repositoryProofs` calls `UsableInstallation` separately for each repository. |
| M5 | Medium, fixed | Task and label reads take the exclusive workspace lock | `Get`, `List` and `ListLabels` call `lockWorkspace`, and `List` runs two more queries per task while holding it. |
| M6 | Medium, fixed | Task filters reveal matches in repositories the actor cannot read | Found in the M4 review, partly older. Only repositories with matching tasks were checked on GitHub, so errors and timing differed between a hidden match and no match. Reproduced by comparing GitHub call counts. |
| L1–L5 | Low, fixed | Reset `assigned_at`, 400 instead of 409 for a changed reorder neighbour, timestamps not normalized to UTC, small contract differences, defensive `ErrNoRows` mapping | Reported by the reviewer. Main reproduced the neighbour, timestamp and contract findings with failing tests. The `ErrNoRows` path cannot be reached while updates hold the workspace lock. |

Applied fixes:

- V2: `LockAccessibleWorkspace` uses `FOR NO KEY UPDATE OF w, m`. Writers still exclude each other and membership is still re-evaluated, but foreign key checks from webhooks no longer wait.
- V2b: task updates lock the source and destination repositories in ID order.
- M3: assignments that stay are not rewritten. A removed member's assignment survives moves and edits, and that member cannot be newly assigned.
- M1: an Owner or Admin can delete a label used by tasks in inactive repositories. Active repositories still require the actor's GitHub access.
- M2: tasks in an inactive repository are readable and can move to an active one. Every other change returns 409 `repository_unavailable`. Task responses include `repository_state`, and the UI shows these tasks as read-only.
- M4: access is proven with one installation listing and one scan per installation. If an installation cannot be checked, the list still returns the verified tasks with `incomplete: true`, and the UI offers a retry. If nothing can be verified, the error is returned.
- M5: task and label reads use a `REPEATABLE READ`, read-only snapshot instead of row locks. Writes still lock and recheck.
- M6: a task list checks every repository of the workspace, narrowed only by `repository_id`.
- L1–L5: a `before_task_id` that is not in the resulting column returns 409 `board_changed`, with the same answer for moved, archived, unknown and inaccessible tasks. Task timestamps are UTC. An empty `cursor`, non-canonical UUIDs in task bodies and field names with capital letters return 400. An update that matches no row returns 409 `version_conflict`.

The empty `cursor` check is in the shared `PageParams`, so it also applies to the activity, member, invitation and connected repository lists. The workspace, available repository and branch lists read `cursor` themselves and still treat an empty value as the first page.

Accepted cost of M6: an outage, or an installation with more than 1000 repositories, can mark a list as incomplete even when the filter matches nothing there.

Decision for M2 (user, 2026-12-20): tasks stay hidden while the GitHub App has no access to their repository. GitHub documents that a suspended App cannot access the installation account's resources, so access cannot be proven after a suspension, an uninstall or removal from the installation. Giving Owners and Admins access without GitHub proof was rejected because it could show an Admin tasks from a repository they never had access to. The tasks return when App access returns. Live GitHub behaviour was not tested.

Each fix has a regression test in `phase05_integration_test.go` or `input_test.go` that failed before its fix and passes after it, except the unreachable `ErrNoRows` mapping. A test also covers a role change committed while a write waits for the lock.

Main test gaps: installations with more than 1000 repositories, paging across an incomplete page, the GitHub time limit of a list, label deletion during a repository state change, an Admin without access to an active linked repository, same-version concurrent updates, and reorder placement and rebalance. The re-reviewer also noted a possible webhook-to-webhook deadlock in `UpdateRepositoryMetadata`, which predates this phase and has not been reproduced.

## Workspace and remaining checks

The current branch is `feature/phase-4`. During implementation, the user's Git HEAD advanced to `27e2c6d`. The commit includes early Phase 05 files and 2,351 tracked entries from the task-created temporary Go cache. Subsequent Go commands used an OS temporary cache, and 410 untracked cache files were removed. Removing the tracked cache or changing Git history requires user authorization. No Git index, history, branch or remote mutation was performed by the implementation agent.

The application development database was not migrated. Live GitHub, real-device and hosted CI checks remain for the release phases and need their own authorization.
