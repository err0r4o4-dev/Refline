# GitHub-managed Workspace Implementation Plan

**Goal:** Connect a repository during workspace creation, discover eligible workspaces on sign-in, and synchronize members with GitHub repository access.

**Architecture:** GitHub App user authorization proves the actor's effective repository access. A managed workspace stores its configuration, member identity and history locally. A successful collaborator scan imports identities and derives roles from the strongest connected repository grant, while each protected repository operation still checks the actor's rights on its target repository.

**Scope:** Go, PostgreSQL, sqlc, Next.js, OpenAPI; preserve existing task-type changes and invitation history. Existing workspace owners retain recovery access to reconnect a repository. Existing workspace invitations remain readable for historical purposes. Existing workspaces are not backfilled: an owner opts in through `POST /workspaces/{id}/github-management`, which previews members who lose access or change role before applying and records an activity event.

## Tasks

- [ ] Add additive managed-workspace migration and scoped queries, with rollback preserving memberships, tasks and history.
- [ ] Add GitHub collaborator pagination, role mapping, validated repository discovery and atomic create/connect. Test denied and incomplete provider scans.
- [ ] Reconcile the authenticated actor's membership on protected requests; ensure revoked access, provider failures, public outsiders and cross-tenant IDs cannot grant access. Preserve owner recovery without permitting repository operations beyond current GitHub rights.
- [ ] Synchronize the collaborator roster and protect managed memberships from manual role or invitation overrides. Distinguish account identity from sign-in status.
- [ ] Add repository selection to onboarding and update the Members panel and OpenAPI contract. Preserve existing data and support retry, keyboard, loading and empty states.
- [ ] Verify target tests, impacted integration, migration up/down/up, builds, lint, responsive browser states and scoped independent review. Live provider tests require separate authorization.

## Review focus

- Partial or failed pagination must never remove members or grant a role based on an unverified result.
- A GitHub user with different permissions on two repositories must never gain write rights to a read-only repository through the aggregate workspace role.
- An ordinary public repository reader must not become a member without explicit installation access.
- Concurrent repository disconnect and membership sync must preserve historical data and reject stale grants.
- An unavailable GitHub installation must not expose private tasks, branch history or workspace membership through stale authorization.
- A successful membership reconciliation is reused for `repository.DefaultReconcileTTL` (60 seconds) per actor and workspace in each process, so revoked GitHub access can stay effective for at most that long unless the workspace is changed through the same process (connect, disconnect, sync, opt-in), which forgets it at once. Failures are never cached and fail the request closed.
- Limits of that reuse (see `2026-12-21-automatic-member-sync.md`): webhook handlers for installation deleted/suspended/unsuspended, repositories added/removed and collaborator `member` events bump `github_managed_workspaces.membership_epoch` in PostgreSQL, which ends the reuse in every server instance on its next request. Other changes still wait up to the TTL, including a transfer or an organization team change that GitHub does not report as a `member` event, and a negative result (no access, including a transient 403/404 from GitHub) is reused for the same period. A webhook cannot import the roster, because Refline holds only user access tokens; the roster is imported by a manager's `POST /workspaces/{id}/members/sync?if_stale=true`, which the Members page sends on open, and the import is repeated when the epoch changed or the last import is older than `repository.MaxRosterAge` (10 minutes). Members of a workspace whose managers never open the page keep their previous roster until a manager does.
