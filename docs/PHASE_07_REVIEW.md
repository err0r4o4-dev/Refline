# Phase 07 verification

Date — 2026-12-20

Status — local implementation and verification passed. The subsequent authorized scoped independent review found no verified code or security defects. See [Phase 08 verification](PHASE_08_REVIEW.md). Live GitHub branch creation and effective App permissions remain unverified.

## Implementation

- Migration `00005_branches.sql` adds tenant-scoped branch operation records, composite foreign keys, unique repository/name and workspace/idempotency keys, base commit SHA, attempt timestamps and confirmed result constraints. sqlc generated the query layer.
- `backend/internal/branch/creation.go`, `creation_read.go` and `creation_http.go` implement creation, task and workspace lists, and individual operation status. The service validates the current task, naming policy, workspace role and GitHub user/installation access. It checks effective push permission again after inspecting refs, then claims the attempt under the existing workspace/member and ordered repository locks. The provider mutation happens after the reservation commits.
- The GitHub adapter resolves an exact ref and validates the returned commit SHA. It uses a create-only operation. Confirmed creation, refusal, conflict and uncertainty are written with matching activity outcomes. A stale pending attempt or unknown result can be checked on demand. Observing a ref, including a matching SHA, or an absent ref leaves the outcome unknown. Replays retrieve the recorded operation.
- The task detail allows selection of a connected repository and base branch, AI generation or manual naming, and explicit confirmation. The confirmation payload and UUID remain stable during retries. An unchanged AI suggestion can carry its suggestion ID. Task detail and workspace branch history show operation status alongside the separate remote refs view. Only confirmed operations with a validated name and confirmed SHA provide switch commands, with repository context.
- Branch activity checks access to the linked repository and the task's current primary repository, including App installation scope. Archived tasks and repository moves retain the linked history. The same-origin proxy permits the new contract routes and forwards CSRF and idempotency headers.

## Local verification evidence at Phase 07 implementation time

| Check | Result |
| --- | --- |
| Focused GitHub ref adapter and branch confirmation tests | PASS (initial missing-method/missing-control failures observed before implementation) |
| Go unit suite, default and integration-tag vet, `go build ./...` | PASS |
| sqlc diff and gofmt on modified Go files | PASS |
| Disposable PostgreSQL 18.7 integration suite | PASS (4 suites, 4.311s final run) |
| Vitest | PASS (75 tests across 13 files) |
| Next typegen, TypeScript, ESLint, production build | PASS |
| OpenAPI lint, generated TypeScript check, Node contract tests | PASS (6 tests) |
| Local Chrome visual fixture | PASS (14 checks at 1280, 390 and 360 CSS pixels with touch emulation, Light/Dark/System and 200% CSS zoom) |
| Disposable fixture Compose config | PASS |
| Git diff check and masked credential-pattern scan | PASS |
| Independent review | BLOCKED (Main-only development selected by user; review pending) |
| Live GitHub create-ref, real-device validation, hosted CI | BLOCKED (not authorized or unavailable in local fixture scope) |

The disposable database suite checks migration rollback/reapplication, permission revocation during preflight, viewer and read-only denial, cross-workspace denial, incorrect naming policy and base refs, suggestion association, concurrent name requests, idempotency-key mismatch, pre-existing refs, definitive refusal, lost response, stale pending recovery, absent and present ref observations, workspace and task lists, pagination, activity visibility, archived task history and repository move. The Chrome fixture verifies cancellation, confirmation, duplicate click, unknown status, status refresh, confirmed checkout guidance, long content and multiple linked branches. Final screenshots are under `C:\Users\title\AppData\Local\Temp\refline-auth-visual-NsMztx` (synthetic fixture data).

## Operational limits and rollback at Phase 07 implementation time

- A matching ref provides no proof of which request created it. Unknown attempts remain reserved until stronger evidence becomes available. The chosen MVP uses on-demand observation and never replays a reserved create attempt. Failed and conflicting reservations also retain their names and keys. Users can review the recorded outcome and select another name; reusing a failed name would require a separately designed operation-history policy.
- The GitHub App requires Contents write permission in addition to the existing permissions. The signed-in actor needs effective push access. Provider configuration and real permission approval are still pending. No GitHub or 9Router requests were sent by the local fixtures.
- Migration 00005 was run only against disposable PostgreSQL. The development database and stack were left untouched. The local migration down/up check was performed before fixture data was seeded. Dropping a populated branch table would lose history, so a deployed rollback requires a data-preserving plan or an authorized backup/restore.
- The full Docker Compose smoke rebuild and performance with large installations were not measured. Local build, disposable database integration, Chrome fixture and synthetic Compose configuration checks passed independently.
- All Git changes are uncommitted on `feature/phase-4`. Existing `SESSION_HANDOFF.md` changes were preserved. Phase 06 independent review and live 9Router checkpoint remain open.
