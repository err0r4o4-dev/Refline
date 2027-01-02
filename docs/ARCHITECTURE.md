# Refline Architecture

Status — describes the implemented system. Behavior that was not checked against a live provider is marked here or open in [TODO](../TODO.md).

## System

```mermaid
flowchart TD
    Browser["Browser"] --> UI["Next.js frontend :3100"]
    UI --> API["Go REST API :8100"]
    API --> DB["PostgreSQL :5433 host"]
    API --> GH["GitHub OAuth / GitHub App"]
    API --> Router["9Router (local) / Workers AI (hosted)"]
    GH -->|Signed webhooks| API
    API --> Chat["Discord / Slack webhooks"]
```

Go is the sole authority for business rules, sessions, authorization, database operations and external integration. Next.js renders the app and provides a same-origin API forwarding boundary. Use a modular monolith, a single PostgreSQL database and domain packages.

## Layout

```text
frontend/
  src/app/                     pages, route layouts, API proxy, global styles
  src/components/              shared UI: dialog, toast, tabs, icons
  src/features/                activity, auth, branches, members, overview,
                               repository, tasks, workspace
  src/lib/                     generated API types, proxy, i18n, shared utilities
backend/
  cmd/api/                     startup, dependency wiring, migrate and check commands
  internal/config/             typed server configuration
  internal/auth/               GitHub login and session lifecycle
  internal/workspace/          workspace, settings and policies
  internal/member/             member and invitation workflows
  internal/repository/         repository access, GitHub membership and access caches
  internal/task/               task operations
  internal/branch/             suggestions, create, merge, delete, restore, pushes
  internal/branchrule/         who can use, merge into and delete a branch
  internal/settle/             task moves after merges, CI results and new commits
  internal/webhook/            signed GitHub events
  internal/notify/             Discord and Slack channels and outbox
  internal/activity/           activity queries and recording
  internal/github/             GitHub adapter
  internal/ai/                 OpenAI-compatible naming adapter
  internal/middleware/         HTTP errors, identity, CSRF, limits, logging
  internal/health/             liveness and readiness
  internal/apperr/             typed errors with safe codes
  internal/keylock/            in-process lock per key
  internal/database/           pool, migrations, generated sqlc, integration tests
  migrations/                  Goose schema changes
  queries/                     sqlc SQL sources
tests/                         smoke, browser and full-stack checks
tools/openapi/                 contract validation and type generation
tools/vm/                      deployment and backup scripts for the VM
docs/                          product, contract and architecture records
compose.yaml                   local services
compose.vm.yaml                production stack for the VM
.github/workflows/             CI
```

## Boundaries

| Component | Responsibility |
| --- | --- |
| Next.js | Page composition, accessible input, query cache, theme, API calls |
| Go HTTP handlers | Parse and validate requests, map errors, return contract responses |
| Domain services | Authorize operations, enforce invariants, coordinate dependencies |
| Database | Constrain tenant relationships, record durable state, provide transactions |
| GitHub adapter | OAuth, installation access, repository, branch and pull request operations, CI results and invitations |
| AI adapter | Bounded naming request, parse and validate provider response |
| Activity | Actor, action, resource and safe outcome metadata |

Domain packages depend on interfaces for external integrations. Adapters handle provider-specific protocol details. Generated SQL belongs in the database package and is regenerated from migrations/queries.

## Local networking and deployment

- Host ports are 3100 for Next.js, 8100 for Go and 5433 for PostgreSQL. Service-to-service connections use Compose service names and internal ports 3000, 8080 and 5432.
- The browser accesses `/api/v1` on the Next.js origin. Next.js forwards requests to the configured private Go origin, preserving approved cookies, methods and origin context. Use an explicit allowlist of forwarded headers and paths.
- OAuth redirects and session cookies must target the canonical browser origin. Validate callback, cookie and CSRF behavior end-to-end.
- GitHub webhooks may target a dedicated Go HTTPS ingress with signed requests.
- The GitHub App must subscribe to the `member` event (collaborator added, removed or edited), besides installation and repository events, so that a permission change on GitHub advances the workspace's `membership_epoch`. Without it, a changed collaborator list is picked up only by a manager's page-open synchronization, at most `MaxRosterAge` (10 minutes) after the last import. Subscription is a GitHub App setting and has not been verified against a live App.
- Production uses Vercel for Next.js and Go, Neon for PostgreSQL, and Cloudflare for DNS and Workers AI. See [Cloud deployment](CLOUD_DEPLOYMENT.md). A move to a VM behind a Cloudflare Tunnel is prepared, see [VM deployment](VM_DEPLOYMENT.md). Configure DNS/proxy choices according to verified provider compatibility. Keep PostgreSQL private.
- GitHub Actions runs the checks on pull requests, `develop` and `main`. After they pass on `main`, it publishes the container images for the VM. Migrations never run automatically on a hosted database.

## HTTP contract

See [OpenAPI](openapi.yaml). JSON fields use snake_case; resource IDs are UUID strings. Date-time values use ISO 8601 UTC and due dates use calendar dates. Response collections use `items` and `next_cursor` with bounded pagination limits. Errors use a stable code, message and request_id. Use HTTP status codes for malformed inputs, login, authorization, conflict, rate limiting and dependency failures.

Mutating browser endpoints require CSRF tokens and authenticated sessions. External webhook endpoints use their provider signatures.

## Authentication and invitations

Each new workspace is created with one permanent GitHub repository association. Additional repository identities require a separate workspace. Repository discovery within an existing workspace returns only reconnectable existing associations. The Connect service checks the association before contacting GitHub and again within the locked workspace transaction. PostgreSQL reserves one repository binding per workspace and rejects inserts for new identities after the first association. Reconnection preserves the repository UUID and history across installation changes. Existing multi-repository workspaces keep all existing associations and may reconnect them, but cannot add another repository.

GitHub App web authorization authenticates the person and yields their user access token. App installation scopes repository availability. Workspace membership grants application roles independently from GitHub repository access. The server checks the current user, workspace membership and App installation before protected repository operations. The server encrypts access and refresh tokens at rest and serializes refresh-token rotation in PostgreSQL.

Membership checks, roster imports and connection changes read GitHub without holding a database connection. A short transaction then locks the workspace, confirms the starting state is unchanged and writes the result. If the state changed, the server reads GitHub again and returns a conflict after three attempts. Enabling GitHub management, and a roster import whose repositories changed, return the conflict at once.

In a GitHub-managed workspace, the lists of tasks, activity, connected repositories and Refline branches reuse repository access that GitHub confirmed for the same user. Each server instance keeps it in memory for at most 60 seconds from the start of the check. It ends earlier when the membership epoch changes, when a later check refuses the repository, or when the user's GitHub authorization is gone. It also ends on the instance that connects or disconnects a repository, imports the member roster or enables GitHub management. Other workspace changes do not end it. Parallel lists of one user share one check and wait for it without a database connection. Changes to tasks, branches, pull requests and repository connections, views of a single task, repository or branch, remote branch lists, the merge view and workspaces that GitHub does not manage always check GitHub.

Board and My Tasks request their task list again 30 seconds after the last answer. They pause while the tab is hidden, the user is idle or working on a task, or more than one page is loaded, wait 5 minutes after a 429 response, and stop when the user has to sign in again or has lost access to the workspace. This depends on the remembered read access: without it, every refresh would call GitHub. See the [design](superpowers/specs/2026-12-24-api-latency-design.md).

The merge dialog and the CI result of a merged branch also pause while the user is idle and for 5 minutes after a 429 response. A retry button ends that pause. When GitHub announces a limit, the API stops sending requests with that user's token until the announced time, at most one hour, and answers 429 itself. Each server instance keeps this in memory and learns about a limit from its own first refusal.

The invitation targets a GitHub identity and selected workspace repositories, each with an independent requested pull or push permission, in both manual and GitHub-managed workspaces. Record the invitation with a seven-day expiry before attempting external repository access changes, track results individually and make retries safe. Authorize each provider attempt in a workspace transaction that checks the inviter's current role, invitation status and connected repository state. The committed reservation starts an in-flight operation. A subsequent role change blocks new reservations and acceptance; a pending GitHub invitation can be withdrawn through invitation revocation. Accept only as the matching verified GitHub account, or complete automatically during GitHub membership reconciliation or roster import once sufficient effective access for every requested repository is confirmed under transaction locks, preserving the invited workspace role (`role_customized`). Explicit role changes in Refline persist across GitHub synchronizations while repository access remains, and removing a member in a GitHub-managed workspace revokes direct collaborator access on GitHub without holding a database connection before ending workspace membership and advancing `membership_epoch`. Reject unsupported permission changes without granting broader permissions. Organization-specific and personal-repository invitation behavior remains a compatibility check during implementation.

Sessions use a fixed seven-day absolute lifetime and a 24-hour idle timeout, with server-side activity tracking and revocation.

## Branch creation and consistency

1. Validate session, workspace role, repository access and task/repository relationship.
2. Validate base ref and target name and check naming policy.
3. Resolve the base branch to a commit SHA and check whether the target ref exists.
4. Create or reuse a durable operation reservation under a unique repository/name key and idempotency key. Atomically record the base SHA and attempt timestamp before the external create attempt.
5. Attempt the remote ref creation through an authorized GitHub adapter.
6. Record the confirmed outcome and activity in a database transaction.
7. For timeout or ambiguous responses, keep the operation pending reconciliation. An existing ref does not by itself prove that this operation created it. Verify evidence and surface conflict or unresolved status rather than inventing success.

Use bounded provider requests. Persist operation state across restart. Retry only when safe and reconcile unknown outcomes before replay. A durable worker is a future implementation choice within Go if needed. The MVP does not require Redis, microservices or a code-execution sandbox.

## Pull requests and merging

Implemented in Phase 10. The [design](superpowers/specs/2026-12-23-merge-through-pull-requests-design.md) holds the full behavior.

- Refline merges only through a pull request from a branch it created into that branch's recorded base.
- Opening, merging, deleting and restoring each follow the branch creation pattern: check access, reserve a durable action, call GitHub once, then record the confirmed result. A branch can have only one pending or unknown action.
- A merge request carries the head SHA the user reviewed, so GitHub rejects it if the branch has moved.
- An unknown result is reconciled by reading GitHub. A repeated merge cannot apply twice.
- Signed `pull_request` events (opened, reopened, synchronize, closed) update the pull request of every matching branch in an active repository. A match needs the same installation, repository, branch and base, a head in the same repository, and a pull request newer than the branch. A merge is final, and an older report never replaces a newer one. Opening the merge view corrects a missed event, also when an older pull request of the branch is already merged. A merge without a pull request sends no such event and is found by the comparison below.
- The merge view of a merged branch also reads the branch on GitHub. If its head has moved, the server lists the commits that neither the base nor the merged head has, so commits of an earlier squash or rebase do not count as new. With more than 100 commits in a list, the shorter comparison is used, and the count can be too high. If GitHub cannot answer, the view shows the merge without new commits. A request limit or an expired sign-in is reported.
- A branch is deleted only while its head is the commit the user saw. A merged branch must still be at its merged commit. If it is not, the server first looks on GitHub for a newer pull request that it missed. An unmerged branch is compared with its base first, and the typed branch name is required when commits would be lost or cannot be counted. The default branch and a branch used by an open pull request are refused.
- `internal/branchrule` decides who can use a branch as a base, merge into it and delete it. Creating, merging and deleting check it twice: before they ask GitHub to change anything, and again in the transaction that reserves the action. That transaction and a save of the rules take the same workspace lock, so each action follows either the old or the new rules. A repeated request returns its recorded result without a new check. See the [design](superpowers/specs/2027-01-02-release-and-branch-rules-design.md).
- Refline does not decide what a GitHub branch rule allows. The Branches page reads the names of protected branches in a separate request, so the list does not wait for it, and blocks their Delete button. If that request fails, or a rule is newer, GitHub refuses the deletion and the server reports `branch_protected`.
- A deleted branch releases its name. Its pull requests stay with it, and it no longer reads new ones from GitHub, because the name can belong to a new branch.
- A restore creates a deleted branch again at `branches.deleted_sha`, in the same record, so its task, creator and pull requests stay. That commit is set only if the server read it on GitHub during the deletion, or the merge recorded it, and only by the request that deleted the branch. A deletion whose answer was lost and that is confirmed later keeps no commit, because a push can have happened in between. The restore claims the name in the database before it calls GitHub, so a creation in Refline cannot take it in between. GitHub gives one answer (422) for an existing branch, a missing commit and a forbidden name, so the server reads the branch and the commit afterwards to name the reason. After a lost answer, a branch that has the commit in its history counts as restored, because someone can have pushed since. This can also adopt a branch that someone else created from that commit.
- After a restore, a pull request that was opened and ended while the branch was deleted is ignored, because it belongs to another branch with that name. The exception is one for the restored commit, because the branch was then restored and merged on GitHub first. One that is still open belongs to the branch that exists now. A restored branch whose pull request was merged still counts as merged. Refline offers a new pull request only after someone pushes new commits to it. A restore at the merged commit clears `new_work_at`, so the next push moves the task back again. It stays set if someone pushed before the restore was confirmed.
- Notifications use a PostgreSQL outbox. An event stores its messages in its own transaction, and the request sends them after the commit. The backend has no background worker, so retries run during later webhook deliveries and merge requests.
- The first report of a merge marks the pull request. `internal/settle` then moves the task to Merged when all of its branches are merged, and to Done when CI passed for all of them. This is a separate transaction, because recording a merge holds a branch lock and a task change locks the workspace first. The marker lets a later request finish an interrupted move.
- A completed `check_suite` event or a finished `status` event only names a commit. If it is the merge commit of a tracked pull request, the server reads all of its checks with an installation token and stores the result. It never takes the event as proof. Finished checks count as passed only if no GitHub Actions suite, and no suite with checks, is still unfinished, because a waiting job has no check yet.
- An open board also asks the server to check waiting tasks, at most every 30 seconds, because a webhook can be lost. The server uses the token of that user. It reads a commit with running CI again after 25 seconds, and any other unfinished result after 5 minutes. Without a private key, this is the only way a task reaches Done by itself. Done and archived tasks are not checked.
- The same request compares branches with their base, because Refline receives no event about a merge without a pull request or a deletion on GitHub, and uses push events only for merged branches. It compares at most five branches: one without commits every 25 seconds during its first day, any other every 5 minutes. A branch with a merged pull request is not compared this way, only checked for new commits as described below. The board, Branches and Overview send the request while they show a branch that can still change in an active repository. The board and Overview read the list of repositories again every two minutes, so that they notice when one returns.
  - The first commit sets `branches.has_commits` and moves the task from To do to In progress in one transaction. `branches.work_sha` keeps the newest commit seen that the base did not have. It is cleared when the branch no longer has that commit and the base does not have it either, because the work can then reach the base through another branch.
  - A branch counts as merged without a pull request when its base has the commit in `work_sha`, also if the branch was deleted since. A reset, an empty branch or one that only followed its base is therefore not a merge. The server first looks for a pull request that it missed, and reads the branch again just before it records the merge, so that a push in between stops it. `branches.merged_at` is the time of the discovery, and the task moves to Merged when all of its branches are merged. New commits clear it. No notification is sent. A squash or rebase without a pull request, and commits that reach the base before Refline saw them, are not detected.
  - Refline knows only what a check saw. If work moves to another branch and is merged there between two checks, the old branch counts as merged. If a merged branch gets new commits and is deleted between two checks, it is recorded as merged and deleted without a sign of the lost commits. A branch that was merged before `work_sha` existed is not detected as merged.
  - A branch that GitHub no longer has is recorded as deleted, also after a rename. The server first records a missed merge, and leaves the deletion for the next check if it cannot store that merge. It confirms that the user can still read the repository, and leaves a branch that changed within the last minute or has a running operation. The deletion itself does not move the task. The last commit is not certain, so Refline cannot restore the branch, and it does not notice when the branch returns.
  - A branch without an answer is logged as `branch not compared` and read again later.
- New commits on a merged branch move its task from Merged or Done back to In progress.
  - A signed `push` event counts if it brings a commit that is new to the repository to a branch, its head is not the merged commit, and `repository.pushed_at` is later than the newest merge. A late delivery of an older push therefore changes nothing. The event needs no GitHub request and no token. A push to a branch that GitHub deleted after the merge counts too.
  - The delivery sets `pull_requests.new_work_at` and `branches.reopen_pending`, and `internal/settle` moves the task afterwards, as it does for a merge. `new_work_at` is set once per merge, so a person who moves the task again is not overruled. While it is set, the branch does not count as merged, unless it was deleted. If the next merge was stored before the move, or before Refline knew of the new commits, a task in Done goes to Merged and waits for its CI. The settle step locks the workspace and then the branches of the task, so a merge that is stored at the same time is not lost. The merge that happened last counts, not the one with the highest number.
  - A lost event is found by the request above. It reads a merged branch every 15 minutes, after all other branches that are due. It first looks for a newer merged pull request, also behind a later one that was closed, because the commits of a missed squash would look new, and then uses the same comparison as the merge view. This search ends 14 days after the merge. Once new commits are known, it has no time limit and only looks for their pull request or the deletion of the branch, so that neither a lost merge nor a deleted branch holds back the task for good. Such a deletion is recorded like that of an unmerged branch: it does not move the task, and the branch cannot be restored in Refline, because its last commit is not certain.
  - A merge commit of the base into the branch counts as a new commit. If the new commits are removed, or reach the base without a pull request, the task stays in In progress until a person moves it. The branch keeps the label New commits and counts as unmerged, so it also holds back a task with other merged branches, until another pull request of it is merged or the branch is deleted.
- The GitHub App needs Pull requests write, Contents write, Checks read and Commit statuses read, plus the `pull_request`, `check_suite`, `status` and `push` events. The live App is not subscribed to the first three yet (checked 2026-12-24), and `push` has not been checked.

## Naming policy

Default template `{type}/{task_id}-{slug}`, for example `fix/REF-024-login`. From the second branch of a task on, `{task_id}` has a sequence, for example `fix/REF-024.2-login`. Deleted branches count, failed and conflicting attempts do not. The sequence is a proposal, not a reservation, so two people can get the same one with different slugs. A workspace may configure a template using only these placeholders, each at most once, separated by permitted literal characters. Require `{slug}` and at least one of `{type}`, `{task_id}` and `{task_number}`. The naming provider proposes only a type and slug, and the API builds the full name from the template. Names without an ID can collide, and branch creation rejects a name that is already reserved. Preserve a predictable machine-safe output. Task number padding is three digits minimum. Type values are feature, fix, hotfix, refactor, docs, test and chore.

Validation supports lowercase ASCII target branch names built from alphanumeric segments, hyphens, underscores and slash separators. Capital letters and a dot are allowed only in the ID of the task itself. Require a leading alphanumeric character, prevent empty segments, leading/trailing separators, reserved refs, and provider-invalid names. Apply the Git ref validation and repository policy in addition to this conservative grammar. Limit to 128 characters. Existing base branch names are selected from the authorized repository and are validated separately as Git refs.

Treat AI output as a proposal. Parse a bounded response with one branch_name field and revalidate it. Display validation errors and a manual input path. Do not send repository contents or secrets.

## Configuration

Environment variable names (values supplied through local environment or provider secret stores):

| Service | Variable names |
| --- | --- |
| Frontend server | API_INTERNAL_URL, APP_ORIGIN |
| Go | PORT, APP_ORIGIN, DATABASE_URL, SESSION_SECRET |
| Migration command | DATABASE_MIGRATION_URL (direct connection, required for a remote database) |
| GitHub App web authorization | GITHUB_CLIENT_ID, GITHUB_CLIENT_SECRET, GITHUB_CALLBACK_URL |
| GitHub App integration | GITHUB_APP_SLUG, GITHUB_WEBHOOK_SECRET, TOKEN_ENCRYPTION_KEY |
| CI after a merge (optional) | GITHUB_APP_ID, GITHUB_APP_PRIVATE_KEY |
| AI | AI_BASE_URL, AI_API_KEY, AI_MODEL, AI_TIMEOUT, AI_DAILY_LIMIT, AI_GLOBAL_DAILY_LIMIT, AI_CLOUDFLARE_FREE_PLAN_CONFIRMED |
| Hosted login proxy | REFLINE_DEPLOYMENT_MODE, LOGIN_PROXY_HMAC_KEY (server-only, both projects) |

The API uses the GitHub App client ID and secret to obtain and refresh user access tokens for all provider operations. The user selected `LLM-Model` as the 9Router model identifier for `AI_MODEL`. Configure it through the environment and verify the user's instance compatibility before live use. The server validates settings on startup and reports missing variable names without values. Production secrets must remain server-side.

## Reliability and observations

Use structured `slog` logs with request IDs and safe identifiers. Provide liveness and readiness checks. Track integration failure and latency without leaking provider responses. Store activity events with tenant context. Use timeouts, bounded request bodies, graceful shutdown, database pool limits and backup/restore validation before deployment.

## Architecture decisions

See [ADR 0001](adr/0001-record-architecture-decisions.md). Its hosting proposal (Vercel and Railway) was replaced by Vercel and Neon on 2026-12-21.
