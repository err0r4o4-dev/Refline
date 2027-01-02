# Refline Security Design

Status — planned security requirements. Provider permissions and deployment configuration require implementation-time verification and independent authorized review before release.

## Trust boundaries

The browser is untrusted. Next.js forwards requests to Go; Go authenticates, validates and authorizes every protected operation. PostgreSQL and credentials remain private. GitHub and 9Router are external integrations with constrained, validated inputs and timeouts.

## Role matrix

All repository-scoped operations also require the necessary GitHub access.

| Action | Owner | Admin | Member | Viewer |
| --- | --- | --- | --- | --- |
| View authorized tasks and branches | Yes | Yes | Yes | Yes |
| Create/edit/archive/restore tasks | Yes | Yes | Yes | No |
| Permanently delete an archived task | Yes | Yes | No | No |
| Generate/manual-edit branch names | Yes | Yes | Yes | No |
| Create branch | Yes† | Yes† | Yes† | No |
| Open a pull request | Yes | Yes | Yes | No |
| Merge | Yes† | Yes† | Yes† | No |
| Delete a branch | Yes† | Yes† | Yes† | No |
| Restore a deleted branch, also one that someone else deleted | Yes | Yes | Yes | No |
| Manage Discord and Slack notifications | Yes | Yes | No | No |
| Invite/revoke pending invitations | Yes | Yes | No | No |
| Manage members | Yes | Yes* | No | No |
| Connect/disconnect repositories | Yes | Yes | No | No |
| Update workspace settings | Yes | Yes | No | No |
| Read branch rules | Yes | Yes | Yes | Yes |
| Change branch rules | Yes | No | No | No |
| Archive workspace | Yes | No | No | No |

*Admins manage Member and Viewer roles only. Owners manage Admin, Member and Viewer roles. No endpoint can remove or promote an owner by ordinary role editing. Workspace hard deletion and owner transfer are deferred pending separate designs.

†The branch rules of the repository can take this right from a role, the Owner included, or give it to named people. See [Branch rules](#branch-rules).

## Authentication

- Validate OAuth state, exact registered callback and the verified GitHub identity. Use PKCE when supported by the selected flow. Restrict post-login redirect destinations.
- After sign-in, redirect only to `/workspaces`, or to the board or My Tasks page of a workspace with known, valid parameters. The API and the frontend proxy check the destination and rebuild it from its parts, and the database checks its shape. Both test suites share `backend/internal/auth/testdata/return_paths.json`. Never log a destination.
- The board search is part of the URL. It can appear in browser history, shared links and hosting request logs.
- Generate cryptographically random opaque session tokens, persist only token hashes and rotate the session on login. Use Secure, HttpOnly cookies in HTTPS environments and appropriate SameSite settings.
- Enforce a seven-day absolute session lifetime and a 24-hour idle timeout. Record activity at most once a minute, so an idle session can end up to one minute early but never late. Update activity only for a valid session, without extending the fixed absolute expiry or reviving expired or revoked sessions.
- Return a fresh CSRF token through the authenticated session API, validate it on browser mutations, and check allowed Origin for unsafe requests.
- Logout revokes the server session and expires the browser cookie.

## Authorization and tenant isolation

- Resolve the authenticated user from the session and verify membership per request.
- Reuse a successful GitHub membership check for at most 60 seconds per server instance. A webhook that changes the membership epoch ends the reuse earlier. Never cache a failed check.
- When GitHub cannot confirm one managed workspace, block requests for that workspace and withhold it from the workspace list. Requests for other workspaces continue. Block a request when its workspace cannot be determined. Mark the list incomplete only for the user's own memberships, so the existence of other workspaces is not disclosed.
- Read GitHub without a database transaction. Read the starting state before the first repository scan or roster read. Before writing the result, lock the workspace and recheck the repositories, current membership, membership epoch and last roster import. If any of them changed, discard the answer and read GitHub again. An older answer then cannot restore access whose removal a webhook, a roster import or a membership change has already recorded.
- One window remains. If no webhook has reported a revocation yet and two checks overlap on different server instances, the older one can grant or raise access after the newer check found nothing to change. The older one can also be a roster import or a repository change. It lasts until the other instance checks again, at most 60 seconds after that check started. Closing it needs a revision per member that every check advances.
- Give a resource ID in a workspace of others the same response as an ID that does not exist, also while a workspace cannot be confirmed.
- Use resource-specific queries scoped to workspace ID. Validate related task, repository, assignee and invitation UUIDs against the same workspace.
- Treat a connected GitHub App installation as a workspace capability that still requires user-level authorization. Do not let installation tokens bypass a member's necessary repository rights.
- Enforce the permanent repository association in the Connect service and PostgreSQL. Check current manager permissions before revealing association conflicts. Reconnection cannot change the GitHub repository identity or use a repository from another workspace. Legacy additional associations remain subject to existing repository-specific permission checks.
- Check effective GitHub access immediately before every change on GitHub, and before accepting a user's change to a task, branch, pull request or repository connection. Revoking an invitation in Refline and recording the outcome of an accepted operation need only the local checks. Lists in a GitHub-managed workspace may reuse a successful repository access check of the same user for at most 60 seconds per server instance. A change of the membership epoch ends the reuse. Never cache a failed check, and never use a cached check for a mutation. Every other read of task, branch, pull request or repository data checks GitHub live, including every list in a workspace that GitHub does not manage. Invitation lists and responses are an exception: they show Refline's repository IDs, requested permissions and states without a GitHub check. Only an Owner or Admin of the workspace and the invited GitHub account can read them, and they never contain repository names. Select the least-privileged provider credential compatible with the operation.
- Some changes do not end this reuse early, but the 60-second limit always holds. The epoch does not change when access changes through a team or organization without a `member` event, when a repository is transferred (`repository` events only update its stored name and default branch), or when a webhook does not arrive. An `installation` or `installation_repositories` event that takes access away changes the epoch only if an affected repository in the workspace was active, so a repository disconnected in Refline can stay readable after the App loses it. A 401 from GitHub ends the user's remembered access only when a list check itself fails with it.
- For a task's primary repository change, verify the actor's task-update role and required effective access to its current and destination repositories. Validate the destination and retained task associations within the workspace, enforce the current task version, and keep existing branch-history visibility subject to each branch repository's independent access checks.
- Keep tasks in an inactive (unavailable or disconnected) repository readable to members who pass the same GitHub and App installation check as for an active repository. While the App is suspended, uninstalled or lacks the repository, its tasks stay hidden. Remembered read access can keep them visible to a member for at most 60 seconds when no epoch change reaches the server. Reject changes except a move to an active existing repository in a legacy multi-repository workspace. Deleting a label used by such tasks requires the Owner or Admin role.
- Choose the repositories to check for a task list without using task content, so that GitHub errors, call counts and timing do not reveal matches in repositories the actor cannot read. Leave out tasks whose repository could not be checked and mark the list as incomplete.
- Return an authorization-safe error for cross-tenant lookups, without leaking resource existence.
- Recheck membership and relevant permissions after external waits where local state may have changed.
- Redact repository/task metadata from activity or workspace lists for actors without access to the related repository.

## GitHub

Validate app installation identity and repository identity with GitHub, bind each connected repository to its authorized workspace, and use the API permissions necessary for selected operations. Recheck permissions when connecting, inviting or creating a branch. Document the exact token type, permissions and provider behavior during integration against official documentation. Organizations may require additional policy or administrator approval.

Invitation expiry is seven days. An Owner can invite Admin, Member or Viewer, and an Admin can invite Member or Viewer, in both manual and GitHub-managed workspaces. Each selected repository has a separately requested GitHub permission of pull (read) or push (write). Validate distinct same-workspace repository IDs and actor authorization for every target before any provider mutation, record requested permissions and preserve them in the idempotency fingerprint. Verify actual effective access before recording granted or accepting the invitation. In a GitHub-managed workspace, customized roles (`role_customized`) never bypass repository-level GitHub permission checks, and removing a member verifies the actor's live GitHub admin access on every connected active repository, revokes direct collaborator access, and refuses with a conflict if organization or team access remains. If a personal or organization repository cannot grant the requested access, report the per-repository failure without granting broader access. Existing sufficient access can satisfy the request without a provider mutation; do not downgrade existing access as a side effect.

Verify webhook signatures over the raw body, enforce size limits, deduplicate delivery IDs in durable storage and process only supported event types. Invalid signatures or unsupported payloads must not modify data.

## 9Router

The user's own 9Router is the AI gateway. Verify the configured endpoint, authentication scheme, API compatibility and selected model before live calls. Only the server reads AI configuration. Requests include bounded task title, description where needed, task number, task type and allowed template. Do not send repository contents, credentials, session information or other users' private data.

Treat output as untrusted data. Parse the expected structured response and validate the branch name against the same server rules used by manual input. Never execute model output. Reserve quota atomically to bound concurrent AI use. Provide manual input when the provider is unavailable. Unknown call outcomes retain usage evidence.

## Secure request and branch handling

Use bounded JSON bodies, strict UUID/enum validation, standardized errors and per-user/workspace throttling for sensitive operations. Use parameterized SQL. Render user input as text; sanitize any future rich text. Do not interpolate unchecked user text into shell commands. The copyable branch-switch command uses only a validated safe branch name. Native Git operations, repositories and credentials are never exposed by executing commands on the server.

Require reviewed input and explicit confirmation before remote branch creation. Persist an idempotent reservation and reconcile unknown outcomes. Avoid blindly retrying invitations or branch creates after an ambiguous timeout.

## Merging, deletion and notifications

Implemented in Phase 10. The [design](superpowers/specs/2026-12-23-merge-through-pull-requests-design.md) holds the full rules. Independent review is required before production use.

- Use the acting user's own token and require push access. Recheck membership, repository state and push access immediately before opening, merging, deleting or restoring. Never bypass GitHub branch protection.
- Merge only the head SHA the user confirmed. Delete a branch only while its head is the commit the user saw, and a merged branch only while its head is still the merged SHA. The server compares an unmerged branch with its base on every request and requires the typed branch name when commits would be lost or cannot be counted. It never accepts a count from the browser. Before it treats a branch as unmerged, it looks for a merge that Refline missed.
- Use an installation token only to read CI of a merge commit that Refline already tracks. Request it for one repository with Checks read and Commit statuses read, keep it in memory only, and never log it. It never answers a user's request, so it cannot give a member access that they lack. Only the server start reads the App private key, and an invalid key stops the start with an error that does not contain it.
- The browser never sends a CI result. A webhook event is never proof of one either, so the server always reads the commit itself.
- A signed push event is enough to move a task from Merged or Done back to In progress, because it describes the push completely. It never counts as a merge or a CI result. The check by an open page uses the member's own token and needs a role that can change tasks and push access.
- Restore a branch only at the commit that the server read during the deletion or that the merge recorded. The browser sends only the commit that the user saw, and a difference is refused. Create the branch with GitHub's create-only call, so an existing branch is never overwritten.
- Never present an unknown result as merged, deleted or restored.
- Use a `pull_request` event only after its signature is verified. Ignore forks, and name the person who merged only if they are an active member of that workspace.
- Send only the title the user reviewed to a pull request. Never send the task description.
- Accept only exact Discord and Slack webhook URL formats over HTTPS and rebuild the URL from validated parts. Do not follow redirects or return the provider response.
- Encrypt webhook URLs, never return them after saving and never log them. Escape message text so that it cannot mention people or channels.
- Tell Owner/Admin that a notification exposes repository, branch and task names to everyone in the channel.

## Branch rules

The [design](superpowers/specs/2027-01-02-release-and-branch-rules-design.md) holds the full rules. Independent review is required before production use.

- The API enforces the rules. The texts and disabled buttons in the browser are only hints.
- Only the Owner saves rules. A save names the version it started from, and an older version is refused.
- Check the right before any request to GitHub that changes something. Check it again in the transaction that reserves the action, under the workspace lock that a save of the rules also takes. An action reserved before a rule changed still finishes.
- A rule only takes rights away from a role that could act before, or names people with such a role. Workspace role, repository access, push access and GitHub's own rules are still checked. A Viewer never has a right, also when named.
- A named right ends with the membership, however it ends. The database then also raises the version of the rules, so a save from a page that still shows the person is refused. Someone who joins again has to be named again.
- Restoring a branch and opening a pull request have no rule.

Limits of enforcement:

- The rules do not apply on GitHub. Anyone with push access can still push, merge and delete there, unless a GitHub rule prevents it. Merges made on GitHub are recorded as before.
- The rules belong to one workspace. If the same GitHub repository is connected in another workspace, the rules there apply to branches created there.
- The settings show whether GitHub reports a rule for a branch, but not whether that rule blocks direct changes. Never call a branch fully protected.

## Secrets and logs

- Keep OAuth secrets, GitHub App private keys, webhook secrets, session secrets, database URLs and 9Router credentials server-side.
- Store local secrets in ignored files or credential stores. Only variable names and empty examples belong in tracked examples.
- Reject missing required configuration with safe variable-name errors.
- Do not log tokens, session cookies, invite secrets, raw provider output or sensitive task descriptions.
- Audit membership, permission-sensitive actions, repository connection, task mutation and branch attempts with safe identifiers, outcome and timestamps.

## Operational protection

Use TLS and suitable cookie configuration. Configure Cloudflare DNS initially and verify proxy behavior, cache rules and security features before enabling them. Mark authenticated API responses private/no-store and prevent shared CDN caching of user or workspace data. Limit production database ingress to authorized services. Test backup restoration and configure application health checks. Separate local, test and production environments.

## Required security verification

| Test area | Cases |
| --- | --- |
| Login/session | Invalid OAuth state, unsafe return destination, unauthenticated requests, seven-day absolute and 24-hour idle expiry, expired/revoked session, login rotation |
| CSRF/CORS | Missing or incorrect token, disallowed origin, legitimate same-origin mutation |
| RBAC | Owner/Admin/Member/Viewer positive and negative cases, role escalation and last owner |
| Tenant isolation | Cross-tenant task, branch, member, repo and activity ID attempts |
| GitHub | Revoked access, invalid webhook signature, repeated delivery, invitation partial success, distinct repository IDs, role escalation, read/write permission mismatch, unsupported provider permission, webhook-driven membership invalidation across instances, a webhook racing a roster import and a failed automatic sync that must not remove members |
| Branches | Duplicate, simultaneous request, idempotency payload mismatch, timeout reconciliation |
| Merge and deletion | Moved head, moved base, conflict, blocked merge, lost response, double click, merge against delete, commits added after merge, base or default branch, unmerged commits without the typed name, missed merge, branch that disappears or returns, reused name |
| Restore | Uncertain or different commit, commit gone, branch present at the same or another commit, name used by another branch before or during the restore, lost response, simultaneous restores, revoked push access, pull requests of another branch with the name |
| CI after a merge | Forged or unrelated event, other installation or workspace, repeated and simultaneous events, incomplete reading, manual move during a check, token scope, no key or token in logs and errors |
| Branch rules | Each role and named people for each action, Viewer and former member who are named, a save from before someone left, changes by anyone but the Owner, stale save, people and repositories of another workspace, a rule that changes while a merge runs |
| Notifications | Lookalike hosts, redirects, mention injection, duplicate events, URL absent from responses and logs |
| AI | Malformed output, invalid branch name, timeout, quota enforcement and manual fallback |
| Logs | No credential/session/token exposure, safe error envelopes |
| Database | Transaction rollback, composite FK isolation, migration rollback and restore test |

Use fake providers in routine tests. Real external integration checks need user approval, configured test repository and bounded cost. Production readiness requires an independent review with explicit authorization.

## Hosted AI and request limits

Cloudflare Workers AI is the proposed hosted naming provider; the existing 9Router remains available locally. The hosted adapter requires an operator confirmation of Workers Free and a bounded database-backed global request budget. The provider account, quota, model license and privacy terms must be verified before enabling hosted inference. Provider cooldown is persisted without logging response content. Multi-instance limits for OAuth starts, branch creation, merges, notification settings and invitations use PostgreSQL counters. Reads, including workspace requests, are limited to 120 a minute per user and server instance. Each group of routes has its own counter, so this is not a total over all groups. These limits stay process-local, because a shared counter would add a database write to every read. On every route behind the GitHub membership check, a process-local limit counts a request after the session and CSRF checks and before the membership check. Failed membership checks therefore count, and refused requests do not reach GitHub. A request with an invalid CSRF token does not count. The PostgreSQL limits on these routes and the additional process-local limit of 10 new invitations a minute count after the membership check. `/me` and sign-out do not use the membership check. They have process-local limits per user, counted after the session and CSRF checks: 120 profile reads, 30 profile changes and 30 sign-outs a minute. Sign-out has its own counter, so the profile limits do not refuse a sign-out request. A page that has to load the profile first, or to replace an old CSRF token, still needs a profile read. All sessions of a user share the limits, so one stolen session or runaway tab can keep the other pages of that user from loading while it continues. A user cannot end the other sessions yet. Hosted OAuth starts use the server-only LOGIN_PROXY_HMAC_KEY and a timestamped signature over a keyed client-IP pseudonym. Direct unsigned login starts are rejected whenever the key is set. Vercel mode reads the client address only from `x-vercel-forwarded-for`. Self-hosted mode reads it only from `CF-Connecting-IP`, requires the key for an HTTPS origin and never falls back to the other header. A missing or malformed address refuses the login start. An IPv6 client is its /64 network, because one visitor usually controls all addresses in it. `CF-Connecting-IP` is trusted only because Cloudflare is the sole outside path to the frontend, so the frontend port must stay bound to `127.0.0.1` behind the Cloudflare Tunnel. Processes on that host are trusted. Actual trusted edge header behavior and hosted security checks remain release requirements.
