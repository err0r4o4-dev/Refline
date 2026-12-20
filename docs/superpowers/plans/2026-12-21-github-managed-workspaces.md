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
- Limits of that reuse: webhook handlers (installation deleted/suspended/unsuspended, repositories added/removed) do not forget a workspace, so their effect on membership also waits up to the TTL; a different server instance never sees another instance's invalidation; and a negative result (no access, including a transient 403/404 from GitHub) is reused for the same period. An owner's Sync members clears all of these in the instance that handles it.
