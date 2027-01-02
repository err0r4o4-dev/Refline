# Refline Database Design

Status — describes the schema after migration 00028. The SQL in `backend/migrations/` is authoritative.

## Conventions

Use PostgreSQL `uuid` for internal entity identifiers. Generate UUID v7 in Go through an approved UUID library. External GitHub numeric identifiers remain numeric (encode identifiers as strings if exposed in JSON to avoid JavaScript precision loss). Join tables use composite primary keys. Use `timestamptz` for timestamps and UTC at API boundaries. Use `date` for due dates.

## Entity relationships

```mermaid
erDiagram
    users ||--o{ sessions : has
    users ||--o{ workspace_members : joins
    workspaces ||--o{ workspace_members : contains
    workspaces ||--o{ github_installations : configures
    github_installations ||--o{ repositories : makes_available
    workspaces ||--o{ invitations : issues
    invitations ||--o{ invitation_repositories : requests
    repositories ||--o{ invitation_repositories : targets
    repositories ||--o{ tasks : owns
    tasks ||--o{ task_assignees : assigns
    workspace_members ||--o{ task_assignees : receives
    tasks ||--o{ branch_suggestions : generates
    tasks ||--o{ branches : links
    repositories ||--o{ branches : contains
    branches ||--o{ pull_requests : has
    branches ||--o{ branch_actions : attempts
    repositories ||--o| repository_branch_settings : has
    repositories ||--o{ branch_rules : limits
    branch_rules ||--o{ branch_rule_people : names
    workspace_members ||--o{ branch_rule_people : receives
    workspaces ||--o{ activity_logs : records
    workspaces ||--o| github_managed_workspaces : opts_into
    workspaces ||--o{ notification_channels : configures
    notification_channels ||--o{ notification_deliveries : queues
```

## Tables

All entity `id` fields below are UUID v7 primary keys unless noted. Tenant tables include `workspace_id` where necessary for scoped queries and composite foreign keys.

| Table | Key fields | Constraints and lifecycle |
| --- | --- | --- |
| users | id, github_id bigint, username, avatar_url, theme, has_signed_in, created_at, updated_at | Unique github_id; username can change; theme is light, dark or system. `has_signed_in` is false for a collaborator who was imported from GitHub and never signed in. |
| github_user_tokens | user_id, access_token bytea, access_expires_at, refresh_token bytea, refresh_expires_at, updated_at | PK user_id; both tokens are encrypted. |
| sessions | id, user_id, token_hash, expires_at, last_seen_at, revoked_at, created_at | Unique token hash; store hash of opaque token; expiry/revocation checked on every request. Absolute lifetime 7 days and idle timeout 24 hours. |
| oauth_states | state_hash, browser_hash, return_path, expires_at | Short-lived one-time OAuth state keyed by token hash and bound to the initiating browser. Consumed atomically before exchanging the authorization code. `return_path` is `/workspaces`, or a board or My Tasks path of at most 2,048 characters (migration `00019_sign_in_destination.sql`). The down migration deletes pending sign-ins with another path. |
| workspaces | id, name, slug, task_prefix, next_task_number, branch_template, created_at, updated_at, archived_at | Unique slug; next task number positive; use an owner membership as the authoritative owner role. |
| workspace_members | workspace_id, user_id, role, role_customized, joined_at, removed_at | PK (workspace_id, user_id); exactly one active owner per workspace in MVP (`role_customized` is always false for `owner`); customized non-owner roles persist across GitHub synchronizations until removal; keep removed membership for historical references. |
| github_installations | id, workspace_id, github_installation_id bigint, state, created_at, updated_at | Unique (workspace_id, github_installation_id); sharing an installation never grants cross-workspace authorization. |
| repositories | id, workspace_id, installation_id, github_repo_id bigint, owner_name, repo_name, default_branch, state, created_at, updated_at | Unique (workspace_id, github_repo_id); installation must belong to the same workspace. |
| github_managed_workspaces | workspace_id, membership_epoch, roster_synced_epoch, roster_synced_at | A row means that GitHub manages the members. Webhooks raise `membership_epoch` when access may have changed, which ends remembered access on every server instance. |
| workspace_repository_bindings | workspace_id, github_repo_id | One permanent binding per workspace; deferred foreign key to an existing repository identity. |
| invitations | id, workspace_id, github_user_id bigint, github_username, role, invited_by, status, idempotency_key, request_fingerprint, expires_at, created_at, updated_at | Target stable verified identity; one active pending invite per workspace and GitHub user; unique (workspace_id, idempotency_key). Role cannot be owner. Invitation lifetime 7 days. |
| invitation_repositories | workspace_id, invitation_id, repository_id, requested_permission, provider_invitation_id bigint nullable, state, updated_at | Composite PK (invitation_id, repository_id); both resources belong to workspace. Requested permission is pull or push. States pending, granted, failed, unknown, revoked. |
| tasks | id, workspace_id, repository_id, task_number bigint, title, description, status, priority, task_type, due_date, position, version, created_by, created_at, updated_at, archived_at, deleted_at | Unique (workspace_id, task_number); primary repo in workspace; version optimistic concurrency. Position is a bigint sort key scoped to board/status. Task type is constrained to the supported branch types and remains nullable for legacy tasks. |
| task_assignees | workspace_id, task_id, user_id, assigned_at | Composite PK (task_id, user_id); same-workspace active membership required when assigning. |
| branch_suggestions | id, workspace_id, task_id, repository_id, base_branch, branch_name, model, created_by, created_at | Validated suggested name; no raw AI response or credentials. Repository is in task workspace. |
| branches | id, workspace_id, task_id, repository_id, base_branch, base_sha, branch_name, idempotency_key, request_fingerprint, status, created_by, attempted_at, remote_sha, error_code, deleted_at, deleted_sha, restoring, has_commits, commits_checked_at, merged_at, work_sha, reopen_pending, created_at, updated_at | Unique (repository_id, branch_name) among branches that are not deleted or that are being restored; unique (workspace_id, idempotency_key); evidence of remote result and safe error code. |
| repository_branch_settings | repository_id, workspace_id, version, updated_at | One row per repository with saved branch rules. The version refuses a save that started from older rules. Without a row every Owner, Admin and Member has all rights. |
| branch_rules | id, workspace_id, repository_id, branch_name nullable, base_role, merge_role, delete_role | Unique (repository_id, branch_name), also for the one row without a name, which covers all other branches. Roles are owner, admin, member or none. |
| branch_rule_people | workspace_id, rule_id, action, user_id, created_at | Composite PK (rule_id, action, user_id); action is base, merge or delete; same-workspace membership required. A row counts only if it is not older than the person's `joined_at`. When `workspace_members.removed_at` is set, a trigger deletes the person's rows and raises `version` for the affected repositories. |
| activity_logs | id, workspace_id, actor_id nullable, action, resource_type, resource_id, outcome, metadata jsonb, created_at | Append-only application records; actor may be null for verified system events; redacted allowlisted metadata. |
| ai_requests | id, workspace_id, task_id, actor_id, model, quota_date, status, started_at, completed_at, retry_after | Durable quota reservation and safe outcome (reserved, success, failed, unknown). Enforce workspace/day limits with a transaction-locked counter or equivalent atomic reservation. No prompt/credential storage. |
| github_webhook_deliveries | id, delivery_id, event_type, status, received_at, processed_at | Unique delivery_id; persist verified event processing state to support replay protection. Provider delivery IDs are external strings. |
| request_rate_limits | scope, subject, window_start, request_count | Composite PK (scope, subject, window_start); shared request counters per minute. |

`pull_requests`, `branch_actions`, `notification_channels` and `notification_deliveries` are described in [Phase 10 tables](#phase-10-tables).

## Enum values

| Domain | Values |
| --- | --- |
| role | owner, admin, member, viewer |
| status (task) | todo, in_progress, merged, done |
| priority | urgent, high, medium, low |
| invitation.status | pending, accepted, expired, revoked |
| invitation_repositories.requested_permission | pull, push |
| repository.state / installation.state | active, unavailable, disconnected |
| branch.status | pending, created, failed, conflict, unknown |
| pull_request.state | open, merged, closed |
| branch_action.kind | open_pr, merge, delete, restore |
| branch_action.status | pending, succeeded, failed, unknown |
| notification_channel.provider | discord, slack |
| notification event | merged, conflict, ci_failed |
| notification_delivery.status | pending, sent, failed |
| activity.outcome | success, failure, pending |

Use explicit check constraints or PostgreSQL enum types consistently. Invalid values must fail database writes.

## Database invariants

- Every tenant-owned entity references its workspace. Add unique (workspace_id, id) on entities referenced by composite foreign keys.
- Migration `00008_workspace_repository_binding.sql` reserves the earliest existing repository association for each workspace. A primary key serializes first bindings, and a trigger rejects new repository identities after the first association, including disconnected ones. Existing repository rows and related history are retained; reconnecting any pre-existing association is permitted. Repository identity and workspace assignment are immutable. Rollback removes only the added triggers, function and binding table.
- Enforce matching workspace IDs through composite foreign keys for task/repository, branch/task/repository, suggestion/task/repository, member/assignee, invitation/repository relationships.
- Validate active membership, active repository and permission at service boundaries before writes. Preserve historical rows when membership or repository access is revoked. Two writes are allowed on tasks in an inactive repository: a move to an active repository.
- A session expires at the earlier of its fixed absolute expiry or 24 hours after last_seen_at. Initialize last_seen_at on login and update it monotonically only on valid authenticated activity without extending the absolute expiry or reviving expired or revoked sessions.
- Keep sessions, including revoked ones, for 30 days after their absolute expiry, then delete them when a new login begins.
- Persist one requested permission per invitation/repository. Include requested permissions in the idempotency fingerprint, reject duplicate repository IDs and verify sufficient effective access before setting the repository state to granted.
- Allocate task_number atomically from the workspace counter within the creation transaction. Prefix stays stable after tasks exist unless a separately approved migration changes this policy.
- One task can link to multiple branches in its workspace repository. Legacy multi-repository workspaces retain existing cross-repository associations and access checks.
- For legacy multi-repository workspaces, a primary repository change validates both repository access and retained task associations, checks the task version, and allocates the destination board position within the same transaction. Keep existing task-linked branches, their repository IDs and historical activity intact. Composite foreign keys keep retained assignees in the workspace. Active membership is required only for newly added assignees, so a removed member's assignment does not block the change.
- Use a unique branch reservation to serialize competing create requests. Reuse an idempotency key for the same payload and reject mismatched payloads with that key. Safe retries of a failed reservation require proof that no remote branch was created; unknown states reconcile first.
- GitHub is authoritative for remote ref uniqueness, including a GitHub repository connected independently in several workspaces. Handle provider conflicts without inferring operation ownership from a matching name.
- Use a transaction for local related writes such as task plus assignees, membership acceptance and local activity updates. External GitHub operations cannot be atomic with PostgreSQL; persist operation state and reconcile.
- Enforce the last-owner rule transactionally. Use a partial unique index for at most one active owner. A transfer mechanism, if added later, must maintain exactly one owner with a locked workspace transaction.
- Archive tasks and disconnect repositories to retain referenced history. Workspace deletion sets `archived_at` and retains its related records. Only the active owner may archive a workspace, and the archive and audit event commit together. No workspace hard-delete operation in the MVP.

## Initial indexes

| Table | Index keys |
| --- | --- |
| sessions | token_hash unique; expires_at |
| workspace_members | user_id, removed_at; workspace_id, role, removed_at |
| repositories | workspace_id, state; github_repo_id |
| invitations | workspace_id, status, expires_at; github_user_id, status |
| tasks | workspace_id, repository_id, status, position; workspace_id, updated_at; workspace_id, due_date |
| task_assignees | user_id, workspace_id |
| branches | repository_id, branch_name unique while not deleted or while being restored; task_id, created_at; workspace_id, status, updated_at |
| activity_logs | workspace_id, created_at DESC, id DESC |

Measure search before adding text search indexes. The task search is a bounded, parameterized substring match on the title and on the names of the task's created branches, which `branches(workspace_id, task_id, id)` finds, or an exact match on the task number. It only reads branches in repositories that the actor can read. Cursors must be deterministic and scoped to filters.

## Migrations

Migrations 00001 to 00005 created the areas 1 to 4 below. Later ones are listed here and under [Phase 10 tables](#phase-10-tables).

1. Foundation — users, sessions, workspaces and memberships.
2. GitHub — installations, repositories, invitations, invitation repositories, activity records and webhook delivery deduplication.
3. Tasks — tasks, assignee join table, counters and indexes.
4. AI and branches — suggestions, AI quota reservations and branch reservations.
5. Labels removal — migration `00010_drop_labels.sql` drops `labels` and `task_labels`. Existing label data is deleted; the down migration recreates empty tables.
6. GitHub-managed workspaces — `00007` adds the opt-in and `users.has_signed_in`, `00008` the permanent repository binding, and `00009` the membership epoch.
7. Smaller changes — `00006` adds the task type, `00011` the shared request limits, `00013` removes the task number from the default branch template (replaced by `00025`), `00014` adds the session index, and `00019` allows a board or My Tasks page as the sign-in destination.

Use Goose up/down migrations and sqlc queries with pgx. Verify migration application, rollback and reapplication on a disposable PostgreSQL instance. No destructive changes against persistent data without authorization. Test UUID round trips, uniqueness, concurrent task numbers, tenant-inconsistent foreign keys, rollback of a multi-row operation and concurrent branch reservation.

## Phase 10 tables

The [design](superpowers/specs/2026-12-23-merge-through-pull-requests-design.md) lists their fields.

| Migration | Change | Invariants |
| --- | --- | --- |
| 00012 | `pull_requests` | Unique (repository_id, number). At most one open pull request per branch. `merged` is final. |
| 00012 | `branch_actions` | Durable attempts to open, merge or delete. Unique (workspace_id, idempotency_key). At most one pending or unknown action per branch. |
| 00012 | `request_rate_limits.scope` | Also accepts `branch_merge`. |
| 00012 | `branches.deleted_at` | Nullable. `branches.status` still describes creation only. Until 00018 the name stays reserved. |
| 00015 | `notification_channels` | One channel per workspace and provider. The URL is encrypted. |
| 00015 | `notification_deliveries` | Outbox with a unique deduplication key per channel. Rows are kept for 30 days. |
| 00015 | `request_rate_limits.scope` | Also accepts `notification_change` and `notification_test`. |
| 00016 | `tasks.status` | Also accepts `merged`. |
| 00016 | `pull_requests.merge_checks`, `merge_checks_at`, `merge_move_pending` | CI state of the merge commit, the time of its last read, and a marker that the merge has not been applied to the task. Only merged rows can have a state. Older merges stay empty and are not processed. |
| 00017 | `branch_actions` | A `delete` action needs `expected_sha` but no pull request. A missing `pull_request_id` marks the deletion of an unmerged branch. |
| 00018 | `branches` | (repository_id, branch_name) is unique only among branches that are not deleted. |
| 00020 | `branches.deleted_sha` | Commit that a deleted branch had. Null when it is not certain, and always null while the branch exists. |
| 00020 | `branches.restoring` | A restore is running and holds the name of the branch. |
| 00021 | `branches.has_commits` | GitHub reported a commit that the base branch does not have. Never becomes false again. Existing branches start with false. |
| 00021 | `branches.commits_checked_at` | Last time GitHub was asked to compare the branch with its base. |
| 00022 | `branches.merged_at` | Time at which Refline found that the base branch has the work of the branch without a merged pull request. Null again after new commits. Existing branches start without it, and a rollback drops it. |
| 00023 | `branches.work_sha` | Newest commit seen on the branch that its base did not have. Proof for `merged_at`. Null again when that commit is on neither the branch nor its base. Existing branches start without it. |
| 00024 | `tasks.deleted_at` | Time of a permanent deletion, allowed only on an archived task. No task endpoint returns the task again. Its row stays for its branches, pull requests and AI requests. |
| 00025 | `branches`, `branch_suggestions`, `workspaces` | Names accept capital letters and dots, which the API allows only in a task ID. The default template becomes `{type}/{task_id}-{slug}`, also for workspaces that used `{type}/{slug}`. |
| 00026 | `workspace_members.role_customized` | Marks non-owner roles set explicitly in Refline or through an accepted invitation so GitHub synchronization keeps them while repository access remains. Cleared on removal and when a legacy workspace opts into GitHub management. |
| 00027 | `repository_branch_settings`, `branch_rules`, `branch_rule_people` | Who can use a branch as a base, merge into it and delete it. |
| 00028 | `pull_requests.new_work_at`, `branches.reopen_pending` | When Refline first learned of commits after a merge, and a marker that the task has not been moved back yet. Only merged rows can have `new_work_at`. Restoring the branch at the merged commit clears it. |
| 00020 | `branch_actions` | Also accepts `restore`, which needs `expected_sha`. |

Migrations 00012 and 00015 only add objects. Rolling one back deletes the history stored in its tables. Migration 00016 changes no existing data. Rolling it back turns `merged` tasks into `in_progress` and deletes the stored CI states.

Migrations 00017 and 00018 change no existing data. Rolling back 00017 deletes the actions of unmerged deletions, and the branches keep `deleted_at`. First resolve pending and unknown ones by opening their branches, because their evidence is deleted too. Rolling back 00018 stops with an error, without any change, once the name of a deleted branch was used again. Because 00018 is rolled back first, this also blocks 00017.

Migration 00020 sets `deleted_sha` of existing merged deletions from their pull request. Existing unmerged deletions stay without it, because their commit can be older than the last one. Rolling it back deletes the `restore` actions and both columns, and restored branches stay restored. First resolve pending and unknown restores. Otherwise a branch that is back on GitHub stays marked as deleted. The card of a deleted branch has no view that does this, so list them and call `GET /branches/{branch_id}/merge` for each as a member who can read the repository, at least a minute after the attempt:

```sql
SELECT branch_id, status, attempted_at FROM branch_actions WHERE kind = 'restore' AND status IN ('pending', 'unknown');
```

Applying it again after a rollback does not bring the `restore` actions back. Refline can then adopt an old pull request of another branch that used the name while this one was deleted.

Migration 00024 changes no existing data. Rolling it back drops the column, so deleted tasks are in the archive again.

Rolling back migration 00025 stops with an error while a branch or suggestion has a capital letter or dot in its name. It changes no names. Templates with `{task_id}` go back to one that the previous release accepts.

Migration 00027 only adds tables. Rolling it back deletes all branch rules, so every Owner, Admin and Member with push access can again create from, merge into and delete every branch.

Migration 00028 only adds columns and moves no task. After it, an open page can move a task back if its branch already has unmerged commits and was merged at most 14 days ago. The older API ignores the columns. Rolling the migration back keeps the status of every task, but tasks that were moved back can then reach Done through CI of the earlier merge.

## Open decisions

None. The approved policy uses a 7-day invitation expiry, 7-day session absolute lifetime and 24-hour session idle timeout. The project uses PostgreSQL 18 and `google/uuid`.

## Cloud migration controls

Migration 00011 introduces fixed-minute request counters keyed by operation and user (a signed client pseudonym for hosted OAuth starts), plus AI retry-after metadata and supporting indexes. The API uses these counters for login starts, authenticated branch creation and invitation requests. Shared AI quota checks run in a transaction under a database advisory lock. Expired AI reservations become unknown and keep their original UTC daily usage. Cleanup of old request counters does not remove AI accounting records. Direct connections are required for remote migration; the application may use transaction pooling.

## Shared rows and connections

- Write several `users` rows in one statement ordered by `github_id`. Concurrent roster imports then lock shared rows in the same order.
- Do not call GitHub while holding a pooled connection. The refresh of a GitHub user token is the one exception: it holds that user's token row because GitHub accepts a refresh token only once. Other requests of that user on the same server instance wait without a connection.
- `ListTasks` and `ListBranchOperations` return the newest row first and their cursors continue with older rows.
- Migration `00014_session_user_index.sql` adds a partial index on live sessions by user.
