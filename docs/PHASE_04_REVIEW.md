# Phase 04 — Repositories and members verification

Date — December 20, 2026 (Asia/Bangkok). Branch `feature/phase-4`.

Status — local implementation and verification complete. Live GitHub App integration remains pending authorized account and repository checks.

## Implementation

- GitHub App web authorization uses expiring user access tokens and encrypted token storage. Refresh rotation is serialized with a PostgreSQL row lock. Revoked authorization and unused token cleanup are handled by the backend.
- Repository discovery validates the installation and stable GitHub repository ID. Connections are workspace-scoped and retain history after disconnection. Branch listing and invitation operations verify current installation membership and effective user permission, including when webhook delivery is delayed.
- Invitations store stable GitHub user identity, requested permissions per repository, seven-day expiry and an idempotency fingerprint. Requests preserve partial and unknown results. Retrying a request reconciles its recorded attempts without repeating a confirmed remote mutation. Membership acceptance checks the matching identity, current inviter role, requested access and repository availability.
- Signed webhooks use HMAC-SHA256 over a bounded raw body and durable delivery deduplication. Supported installation, repository and authorization changes update local state. Activity records are scoped and repository metadata is hidden from actors without access.
- Repository and member dialogs, pending invitation history, acceptance and activity screens use the same-origin proxy. Invitation refresh retains the original idempotency key. Shared dialogs support responsive layouts, dark theme and scroll locking.

## Provider compatibility and configuration

The Go adapter uses GitHub App user access tokens. GitHub evaluates the intersection of App permissions and the user's access. Configure the App client ID and secret in `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET`, the registered callback in `GITHUB_CALLBACK_URL`, the App URL slug in `GITHUB_APP_SLUG`, and the shared webhook secret in `GITHUB_WEBHOOK_SECRET`. `TOKEN_ENCRYPTION_KEY` is a persistent 32-byte key encoded in hexadecimal. Keep its value in the server credential store.

| Operation | GitHub requirement |
| --- | --- |
| Installation discovery | GitHub App user access token and user access to the installation |
| Repository metadata | Metadata read |
| Remote branch list | Contents read |
| Collaborator invitation and withdrawal | Administration write and effective repository administration rights |
| Webhook delivery | Configured webhook secret, HTTPS ingress and appropriate App event permissions |

Organization-owned repositories can accept explicit `pull` or `push` collaborator permissions, subject to organization policy. Personal-repository invitations grant write access. The adapter rejects an unsupported read invitation unless the person already has sufficient effective access. GitHub's public repository access can survive installation removal, so protected operations also check the stored installation mapping with GitHub.

Official references consulted on December 20, 2026:

- [GitHub App registration](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/registering-a-github-app)
- [User access token authorization](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app) and [refresh rotation](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/refreshing-user-access-tokens)
- [Installation repositories](https://docs.github.com/en/rest/apps/installations) and [App permissions](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/choosing-permissions-for-a-github-app)
- [Branch listing](https://docs.github.com/en/rest/branches/branches) and [collaborator permissions](https://docs.github.com/en/rest/collaborators/collaborators)
- [App webhooks](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/using-webhooks-with-github-apps) and [signature verification](https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries)

## Current verification

| Check | Result | Evidence |
| --- | --- | --- |
| Backend unit and package tests | PASS | `go test ./...` |
| Backend vet and build | PASS | `go vet -tags=integration ./...`, `go build ./cmd/api` |
| Generated SQL consistency | PASS | sqlc 1.31.1 `diff` |
| Frontend tests | PASS | 39 tests across 7 files |
| Frontend lint and types | PASS | ESLint, Next type generation and `tsc --noEmit` |
| Frontend production build | PASS | Next.js 16.5.3 build |
| API contract | PASS | Redocly spec lint, generated TypeScript check, 5 contract tests |
| Full Compose smoke | PASS | Isolated ports 13105, 18105 and 15435. Built all images, verified session/proxy behavior and health responses, removed fixture containers, network and local images |
| PostgreSQL migration and integration | PASS | PostgreSQL 18.7 disposable tmpfs; `TestDisposableMigrationRoundTrip`, `TestAuthWorkspaceDisposable`, `TestRepositoryMemberWebhookDisposable`, final smoke run 1.354s |
| Browser fixture | PASS | Chrome with temporary profile, viewport emulation at 1280, 390 and 360 CSS pixels, light/dark/system, keyboard navigation, 200% CSS zoom, long repository name, dialog scroll locking, loading/error/recovery, invitation retry and activity rendering |
| Live GitHub App | BLOCKED | Live account configuration, an authorized test repository and explicit permission for GitHub operations are required |
| Physical mobile device | NOT APPLICABLE | Responsive checks used Chrome viewport and touch emulation |

The frontend test runtime was Node.js 24.22.3 with the project's locked packages. Docker builds used the pinned Node.js 24.24.0 and Go 1.27.5 images. Backend local testing used Go 1.27.5.

## Independent review

The user authorized one read-only independent reviewer. The initial review identified two authorization races in invitation acceptance and remote invitation reservation. The backend now locks and checks current repository/installation state during acceptance, and checks current inviter authority before committing a provider attempt reservation. Regression fixtures exercise concurrent disconnect, demotion before reservation, demotion during an in-flight attempt, denied acceptance and revocation compensation.

Additional regressions exercise membership removal during GitHub reads, invitation activity after role demotion, stale installation mapping and username reassignment. The reviewer examined the scoped authorization source excerpts, subsequent fixes and reported PostgreSQL and Compose evidence. No further concrete defect was identified in those excerpts. Review coverage was limited to the supplied scope. A complete system-wide review remains in Phase 08.

## Remaining work

- Perform a separately authorized live GitHub App test, including sign-in, installation, repository discovery, collaborator permission behavior and signed webhook delivery. The previous live OAuth login in Phase 03 is historical evidence.
- GitHub App registration, production webhook ingress and actual account permissions have not been validated in this session. The existing development stack and its secrets were preserved.
- Existing changes remain on `feature/phase-4` for the user's Git workflow.
