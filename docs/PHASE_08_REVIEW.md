# Phase 08 verification

Date — 2026-12-20

Status — local fixture validation, full Compose smoke rebuild, full-stack domain E2E and runtime contract validation passed. The authorized independent reviews and re-review of all three follow-up findings passed within their scoped evidence. Live provider and hosted CI verification remain open.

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
| Full-stack domain E2E | PASS (follow-up, real Next.js → Go → PostgreSQL with fake providers) |
| Runtime contract drift checks | PASS (follow-up, 74 validated exchanges over 42/42 documented operations) |
| Independent review of follow-up changes | PASS (three findings fixed and re-reviewed) |
| Live provider, hosted CI and real-device tests | BLOCKED (outside local fixture scope) |

The database suites exercised migration round trips, authentication, workspace authorization, repository access, invitations, signed webhooks, task management, AI suggestions and branch creation with fake providers. The first disposable database start encountered a PostgreSQL readiness race. Waiting for TCP readiness inside the container resolved it. Both temporary containers were removed.

The browser fixture exercised protected routes, keyboard focus, validation, theme persistence, task and repository flows, invitation retry, branch confirmation and uncertain outcomes, and responsive accessibility at 1280, 390 and 360 CSS pixels with 200% zoom. Mobile checks used touch emulation. The initial sandbox run timed out at `Page.enable`; the host-authorized retry passed. Screenshots are in `C:\Users\title\AppData\Local\Temp\refline-auth-visual-PkFZg1` (synthetic data).

The authorized `tests/foundation-smoke.ps1 -FrontendPort 13105 -ApiPort 18105 -DatabasePort 15435` run rebuilt the frontend, API and migration images. The disposable PostgreSQL service used tmpfs, and the migration service completed before API startup. Direct and proxied health endpoints returned 200, the frontend page returned 200, unknown routes returned 404, and unauthenticated protected routes returned 401. The OAuth start returned a PKCE redirect and cookie without following the redirect. The same-origin session flow verified CSRF rejection, workspace creation and update, and logout. All four database integration suites passed in 3.702s. After stopping PostgreSQL, readiness returned 503 and liveness remained 200 through both origins. The script exited successfully and removed its four containers, network and three image tags.

## Independent review

The user authorized one read-only independent reviewer. The reviewer inspected scoped source excerpts from the Phase 06 and 07 changes, relevant workspace/repository locking and authorization, AI request bounds and output validation, branch reservation and reconciliation, scoped SQL constraints, history visibility, HTTP/proxy controls, branch confirmation and checkout guidance, relevant integration assertions and Phase 08 changes. The reviewer found no verified code or security defects in the supplied evidence. The reviewer received redacted excerpts and actual test output from Main and did not run tests or inspect the entire repository. Model/provider independence was not verified.

The review identified two validation gaps. The browser domain workflows use a fake API, whereas the original real frontend-to-Go-to-PostgreSQL smoke covers workspace operations. The targeted contract suite and generated types also did not establish comprehensive runtime request/response drift detection. The follow-up work addresses both gaps.

## Follow-up domain E2E and runtime contract verification

- `tests/domain-e2e.ps1` runs a uniquely named `postgres:18.7` container with tmpfs on loopback and cleans it up. `backend/internal/database/domain_e2e_test.go` starts the real domain HTTP routers against a fresh database using the existing fake provider implementations. `tests/domain-e2e.mjs` starts the built Next.js frontend and drives its actual API proxy with separate browser-cookie clients. OAuth redirects are checked without visiting GitHub; the fixture completes authentication locally using fake codes.
- `tools/openapi/runtime-contract.mjs` validates runtime operation matching, request parameters and bodies, documented response statuses, response headers and JSON schemas through the installed JSON Schema 2020-12 validator already locked with Redocly. The fixture asserts coverage of every documented operation. Signed webhooks are exercised directly against Go because the browser proxy excludes this route.
- The final run validated 74 exchanges covering all 42 OpenAPI operations, including login, workspace and repository access, invitation acceptance and revocation, member roles, task and label CRUD, AI provider errors, branch creation and uncertain reconciliation, concurrent duplicate submission, permission denial, signed webhook acceptance and invalid signature rejection, and logout. Go integration reported `TestFullStackDomainDisposable` PASS (1.97s), package duration 2.105s. The fixture asserts exactly two provider branch mutations despite duplicate and replay requests.
- The contract tool suite passed 9 tests, including rejection of missing required parameters, wrong formats, invalid dates, unexpected fields, undocumented response statuses, incorrect media types and malformed nested response objects. OpenAPI lint and generated type consistency passed. Coverage is across all operations and the observed success and error cases; every possible status and input combination was not exercised.
- Go unit tests, vet, integration-tag vet and build passed. Frontend Vitest (75 tests), ESLint, Next typegen, TypeScript and production build passed. No production behavior or schema changes were needed. The CI workflow now runs the domain fixture after its foundation smoke step; hosted execution remains unverified.
- The foundation smoke rerun passed, including all four original database integration suites (3.405s), and cleaned up its disposable Compose resources. The domain test is intentionally skipped in the foundation-only runner because it needs its own database and Node frontend; it ran successfully in the separate domain runner. Workflow YAML parsing, PowerShell parsing and Node syntax checks passed.
- At the time of the follow-up, the domain scenario drove HTTP through the actual frontend proxy, and browser UI interactions were covered by the separate Chrome fixture. The subsequent independent review and fixes are recorded below.

## Follow-up independent review and fixes

The user authorized a read-only independent review of commit `c7c29ad` against `658c731`. The reviewer inspected the scoped test, validation and CI diff and its verification evidence, and identified three findings. Main checked each against the implementation, made fixture-only corrections, and provided the resulting source excerpts and test output for independent re-review.

| Finding | Severity | Verified correction |
| --- | --- | --- |
| Domain browser interactions were isolated from the real Go and PostgreSQL stack | Medium | `tests/domain-browser.mjs` now drives the production Next.js UI through the actual Go fixture and disposable database. OAuth redirects are intercepted before any external request. The scenario verifies login, invite/accept, task create/edit/archive, AI suggestion, confirmation cancellation, duplicate click, uncertain branch result, confirmed manual creation and denied viewer controls. |
| Timeout could kill the Node scenario before its child Next.js server was stopped | Medium | Go directly owns Next.js and Chrome under the same bounded context and reaps each process. `TestDomainProcessTimeout` verifies that the listener port is available after a real timeout. |
| Media type prefix lookalikes were accepted | Low | The validator compares the media type token before parameters, case-insensitively. Regression tests initially failed for `application/jsonp` and `application/json-malformed`, then passed after the correction. |

All three findings were re-reviewed with no outstanding findings in the supplied scope. The reviewer inspected Main-provided scoped source excerpts and actual test output; the reviewer did not execute commands or inspect the entire repository. The previous scoped review covers the prior domain implementation. Hosted CI and live providers were outside both reviews.

### Current verification after review fixes

- `TestDomainProcessTimeout` passed (3.02s). `TestFullStackDomainDisposable` passed (6.35s), including the real full-stack Chrome scenario. The Go integration run completed in 9.592s. The HTTP fixture still validated 74 exchanges across all 42 OpenAPI operations, and the database fixture asserted exactly four provider branch mutations across the HTTP and browser scenarios.
- All 9 OpenAPI tool tests passed. Go unit tests, default and integration-tag vet, and build passed. Node syntax, PowerShell parsing and diff checks passed. Frontend code and dependencies were unchanged. The actual browser used desktop emulation on local Chrome; the earlier responsive browser fixture remains the evidence for 360/390/1280px and zoom.
- The final foundation Compose smoke rerun passed all four original database integration suites (4.447s), health and readiness checks, and cleanup. The domain and process timeout tests were intentionally skipped by the foundation-only runner because both passed separately in the domain runner.
- The disposable database and fixture processes were cleaned up. No development stack, persistent database, production service or real provider was used.

## Remaining work

- Verify GitHub App Contents write permission, live GitHub branch creation and 9Router compatibility within explicitly approved provider scopes.
- Verify hosted CI and real devices when available. The persistent development database was outside the fixture scope.
