# Phase 08 verification

Date — 2026-12-20

Status — local fixture validation, full Compose smoke rebuild and scoped independent architecture/security review passed on `feature/phase-8` at `d26a937`. Phase closure remains pending two validation coverage gaps.

## Changes

- Pin the generated TypeScript API contract to LF in `.gitattributes`. The OpenAPI generator's check failed on a Windows CRLF checkout. Comparing the temporary generated file after normalizing line endings confirmed identical content. Regeneration and the original strict check then passed.
- Record the current local checks in `TODO.md`.

## Current verification evidence

| Check | Result |
| --- | --- |
| OpenAPI Redocly lint | PASS |
| Generated API type consistency | PASS after LF fix |
| Node contract tests | PASS (6 tests) |
| Go unit tests, vet, integration-tag vet and build | PASS |
| sqlc generated query consistency | PASS |
| Disposable PostgreSQL 18.7 integration | PASS (4 suites, 3.513s) |
| Vitest | PASS (75 tests across 13 files) |
| Next typegen, TypeScript, ESLint and production build | PASS |
| Chrome browser fixture | PASS (14 reported checks) |
| Synthetic disposable Compose configuration | PASS |
| Git diff, new-file whitespace and masked credential-pattern scan | PASS |
| Independent architecture/security review | PASS (scoped redacted evidence, no verified code/security defects) |
| Full Compose smoke rebuild | PASS (authorized disposable project, four database suites in 3.702s) |
| Full-stack domain E2E | BLOCKED (domain browser fixture uses a fake API; full-stack smoke covers workspace operations) |
| Comprehensive runtime contract drift checks | BLOCKED (targeted contract tests and generated type checks passed) |
| Live provider, hosted CI and real-device tests | BLOCKED (outside local fixture scope) |

The database suites exercised migration round trips, authentication, workspace authorization, repository access, invitations, signed webhooks, task management, AI suggestions and branch creation with fake providers. The first disposable database start encountered a PostgreSQL readiness race. Waiting for TCP readiness inside the container resolved it. Both temporary containers were removed.

The browser fixture exercised protected routes, keyboard focus, validation, theme persistence, task and repository flows, invitation retry, branch confirmation and uncertain outcomes, and responsive accessibility at 1280, 390 and 360 CSS pixels with 200% zoom. Mobile checks used touch emulation. The initial sandbox run timed out at `Page.enable`; the host-authorized retry passed. Screenshots are in `C:\Users\title\AppData\Local\Temp\refline-auth-visual-PkFZg1` (synthetic data).

The authorized `tests/foundation-smoke.ps1 -FrontendPort 13105 -ApiPort 18105 -DatabasePort 15435` run rebuilt the frontend, API and migration images. The disposable PostgreSQL service used tmpfs, and the migration service completed before API startup. Direct and proxied health endpoints returned 200, the frontend page returned 200, unknown routes returned 404, and unauthenticated protected routes returned 401. The OAuth start returned a PKCE redirect and cookie without following the redirect. The same-origin session flow verified CSRF rejection, workspace creation and update, and logout. All four database integration suites passed in 3.702s. After stopping PostgreSQL, readiness returned 503 and liveness remained 200 through both origins. The script exited successfully and removed its four containers, network and three image tags.

## Independent review

The user authorized one read-only independent reviewer. The reviewer inspected scoped source excerpts from the Phase 06 and 07 changes, relevant workspace/repository locking and authorization, AI request bounds and output validation, branch reservation and reconciliation, scoped SQL constraints, history visibility, HTTP/proxy controls, branch confirmation and checkout guidance, relevant integration assertions and Phase 08 changes. The reviewer found no verified code or security defects in the supplied evidence. The reviewer received redacted excerpts and actual test output from Main and did not run tests or inspect the entire repository. Model/provider independence was not verified.

The review identified two validation gaps. The browser domain workflows use a fake API, whereas the real frontend-to-Go-to-PostgreSQL smoke covers workspace operations. Full-stack domain workflows remain unverified. The targeted contract suite and generated types also do not establish comprehensive runtime request/response drift detection. These are open Phase 08 validation items.

## Remaining work

- Extend local domain E2E and runtime contract coverage to address the two review gaps before closing Phase 08.
- Verify GitHub App Contents write permission, live GitHub branch creation and 9Router compatibility within explicitly approved provider scopes.
- Verify hosted CI and real devices when available. The persistent development database was outside the fixture scope.
