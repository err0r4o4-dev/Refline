# Phase 03 — Authentication and workspace review

## Implementation

- GitHub OAuth with one-time state bound to the initiating browser, S256 PKCE and an allowlisted return path.
- Opaque server-side sessions stored as hashes, rotated on login, with a seven-day absolute and 24-hour idle expiry. Mutations require a session-bound CSRF token and a matching Origin.
- Workspace list, create, detail and settings APIs. Every query is scoped to the actor's active membership. Workspace and owner membership are created in one transaction.
- Goose migration `00001_auth_workspace.sql` with UUID v7, role and one-active-owner constraints, plus generated sqlc queries.
- Login page, protected workspaces page, create and details dialogs, theme preference and sign out through an allowlisted same-origin proxy.

## Verification

All checks ran locally on 2026-12-20. Integration tests use a fake OAuth provider and disposable PostgreSQL 18.7. The browser check uses a Node API fixture and does not exercise Go.

| Check | Result | Evidence |
| --- | --- | --- |
| Frontend unit tests, lint, typecheck, build | PASS | 38 tests, exit 0 |
| Go unit tests, vet, build | PASS | Includes integration-tag vet, exit 0 |
| Generated code drift | PASS | `sqlc diff` and OpenAPI `check-types`, exit 0 |
| OpenAPI | PASS | Redocly lint and 5 contract tests, exit 0 |
| Schema migration | PASS | Up/Down/Up in `TestAuthWorkspaceDisposable` |
| GitHub adapter | PASS | S256 challenge, verifier, separate users and safe failure stages against a local HTTP fixture |
| OAuth and session | PASS | Invalid, replayed, concurrent and expired state, provider failure, rotation, idle and absolute expiry, logout |
| CSRF | PASS | Missing token and foreign Origin return 403 |
| RBAC and tenant isolation | PASS | Owner, admin, member and viewer settings access, cross-tenant and removed-member 404, owner protection, creation rollback |
| Compose smoke | PASS (alternate ports) | PKCE redirect, protected routes, and a seeded session through the proxy, Go and PostgreSQL with CSRF, create, update and logout. After the review fixes this ran from a copy of `tests/foundation-smoke.ps1` on other host ports because the development stack was running. Its Go integration step ran separately in an isolated container. |
| Browser | PASS | `tests/auth-visual.mjs` in headless Chrome at 1280/390/360 CSS pixels, light/dark, keyboard, focus return, 200% CSS zoom |
| Independent review | PASS after fixes | An authorized separate read-only reviewer found no critical or high defects and judged the phase acceptable after specific fixes. The fixes below have not been reviewed again. |
| Live GitHub OAuth login | PASS (user-reported) | The user signed in locally with their own OAuth app on 2026-12-20. Live cancellation and failure paths were not reported. |
| Hosted GitHub Actions | NOT RUN | Requires authorized Git operations. |

## Issues fixed during verification

- A workspace name containing NUL reached PostgreSQL and returned 503. Validation now returns 400.
- The workspace details dialog offered only Retry after session expiry. It now offers sign in.
- A failed OAuth callback showed the browser a JSON error. With user approval, the contract now returns a 302 to `/login` with one of the fixed codes `oauth_denied`, `oauth_expired` or `oauth_failed`. The proxy does the same when the API is unavailable.

### Independent review findings

| Finding | Resolution |
| --- | --- |
| M1 shared OAuth rate limit | The callback no longer uses a shared limit. Each provider exchange consumes one state, and state creation stays limited. See open issues for the login start limit. |
| M2 branch template validation | Placeholders need a separator, segments cannot end with one, `refs/` is rejected and literal text is limited to 64 characters. |
| M3 missing database deadlines | Requests are bounded to 5 seconds and the OAuth callback to 11 seconds, including connection waits. |
| M4 unlogged failures | Failures log the request ID, operation and a fixed error class. Error text is never logged. |
| L1 failed login start | With user approval, the contract now returns a 302 to `/login` with `oauth_expired` or `oauth_failed`. The proxy does the same when the API is unavailable. |
| L2 parallel logins | A callback that does not match the current state no longer clears a newer sign-in. |
| L3 canonical host | The login form starts OAuth on `APP_ORIGIN`. |
| L4 origin normalization | `APP_ORIGIN` is normalized to the form browsers send. |
| L5 stale tab | A rejected CSRF token is refreshed and retried once for the same user only. |
| L6 lost settings edits | Only changed fields are sent. |
| L7 smoke environment leak | The script restores the caller's environment. |
| L8 contract mismatches | An empty `task_prefix` is rejected, workspace creation is limited to 10 per user per minute, and the HTTPS cookie name is documented. |
| L9 session retention | Sessions are deleted 30 days after their absolute expiry. |
| T1–T5 test gaps | Absolute expiry is isolated from idle expiry, and secure cookies, the GitHub adapter, pagination, constraint names and sign-out failure are covered. CI adds `sqlc diff` and the browser check. |
| Suspected token sharing in go-github | Not a defect. Version 93 copies the HTTP client, and a regression test covers separate users. |

## Open issues

- The login start limit of 120 per minute is shared by all clients of one API process. Someone can exhaust it and block new sign-ins for everyone. A per-client limit needs a trusted client address, which depends on the hosting setup in Phase 09. Existing sessions are unaffected.
- Process-local limits apply separately to each API instance.
- Member role changes have a tested policy function only. Their endpoints belong to Phase 04.
- The new CI steps have not run on GitHub.
