# Merge through pull requests design

Status — approved by the user on 2026-12-23. Implemented, see the [evidence](../../PHASE_10_REVIEW.md).

Date — 2026-12-23. Tracks Phase 10 in [TODO.md](../../../TODO.md).

Items marked **(proposed)** were decided by the author of this document. The user accepted them with the approval.

## Intent

Refline takes a member from a task to a created branch, then stops. The work of bringing that branch back into its base branch happens on GitHub, and Refline never learns the result. This phase lets a member finish the job from the task: open a pull request, see what will change, see conflicts and CI results, merge, and clean up the branch. It also keeps Refline correct when someone merges on GitHub, and can tell a team channel what happened.

The user asked for merge, conflict handling, branch deletion, detection of merges made outside Refline, CI results and Discord/Slack webhooks. The user has not said why merging in Refline is preferable to merging on GitHub. If there is a specific problem to solve, it may change the priority of the steps.

## Goals

- Merge a branch that Refline created into its recorded base branch through a pull request.
- Show commits, changed files, conflicts and CI results before the merge is confirmed.
- Never report a merge or deletion that GitHub has not confirmed.
- Reflect merges made on GitHub without a manual refresh of each branch.
- Notify Discord or Slack on selected events, without affecting the merge.

## Non-goals

- Code review, comments, approvals, reviewers and diff viewing. Refline links to GitHub for these.
- Resolving conflicts in Refline.
- Auto-merge, merge queues and stacked pull requests.
- Changing the base branch of an existing pull request.
- Merging branches that Refline did not create.
- Notification destinations other than Discord and Slack.

## What would make this a failure

- A merge into `main` that the user did not explicitly confirm, or that contains commits the user did not see.
- A deleted branch that still held unmerged work.
- Refline showing "merged" when GitHub did not merge.
- A repository, branch or task name reaching a chat channel without an Owner or Admin choosing it.

## Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| A. Direct merge with the merges API | Smallest, no new permission. Conflicts are known only after trying, and it fails where the base branch requires pull requests | Not chosen |
| B. Merge through a pull request | Shows conflicts before merging and works with protected branches. Needs new GitHub App permissions and a PRD change | **Recommended by the author. The user said to proceed after B was presented and recorded in TODO.md** |
| C. Resolve conflicts inside Refline | Refline would read and write source code. Largest and riskiest | Not chosen |

B became the better choice once CI results were in scope, because installation owners must approve new permissions in any case.

## User flow

The merge action is on the branch card in the task detail panel, for branches with status `created`.

```text
feature/024-google-login → main              [ PR #57 open ]
2 commits · 5 files · CI passed · No conflicts
[ Review and merge ]   [ Open on GitHub ]
```

```text
Merge feature/024-google-login into main
------------------------------------------------
Commits (2)      a1b2c3d  add google login ...
Files (5)        src/auth/google.ts  +80 -2 ...
CI               2 passed, 1 failed (lint)       ! warning
Conflicts        None
Method           (o) Merge commit  ( ) Squash
------------------------------------------------
                       [ Cancel ]  [ Merge into main ]
```

1. **No pull request yet.** The dialog shows commits and files from a comparison, plus an editable pull request title. The user selects **Open pull request**. GitHub can only report conflicts after this step.
2. **Checking.** GitHub calculates mergeability in the background. The dialog shows a checking state and polls every 2 seconds, for at most 20 seconds, then offers a manual retry.
3. **Conflict.** The merge button is disabled. The dialog links to the pull request on GitHub and shows local commands.
4. **Ready.** The user picks a method and confirms. A failed or running CI result shows a warning but does not disable the button.
5. **Merged.** The card shows `Merged`. The dialog offers **Move task to Done** and, from step 4, **Delete branch**. Neither happens automatically.

Rules for this flow:

- The pull request title defaults to `<type>: <task key> <task title>`, for example `feat: REF-024 Add Google login`, and stays editable. `feature` becomes `feat`, `hotfix` becomes `fix`, and an unclassified task has no prefix. The title is reviewed before sending, because a pull request on a public repository exposes it. The task description is never sent. **(proposed)**
- If other branches of the task are not merged, the Done offer says how many remain. **(proposed)**
- Moving to Done uses the existing task update endpoint with its version check.
- Dialogs replace each other. They do not nest.
- Opening, checking, merging, success and error states follow the existing motion tokens in `frontend/src/app` (`--ease-out`, 100 to 200 ms) and support reduced motion.
- All text is added in Thai and English.

## Permissions

| Action | Refline role | GitHub access of the user |
| --- | --- | --- |
| View merge details | Any member | Read |
| Open a pull request, merge, delete a branch | Owner, Admin, Member | Push |
| Manage notifications | Owner, Admin | Not applicable |

Members may merge, matching their right to create branches **(proposed)**. Teams that want tighter control use GitHub branch protection, which Refline does not bypass.

All GitHub calls use the acting user's own token, as today. The service rechecks membership, repository state and push access immediately before each mutation. No database transaction stays open during a GitHub call.

### GitHub App changes

| Setting | Value | Used for |
| --- | --- | --- |
| Pull requests | Read and write | Open and read pull requests, receive `pull_request` events |
| Contents | Write (already required, not verified live) | Merge and delete branches |
| Checks | Read | CI results from GitHub Actions and other apps |
| Commit statuses | Read | CI results from older integrations |
| Events | `pull_request`, `check_suite` | External merges and CI failure notifications |

- Existing installation owners must approve the change. Until then GitHub refuses the new calls. Refline shows that the App may need an updated permission approval and the rest of the product keeps working.
- Merging a pull request that changes `.github/workflows` might need the Workflows permission. Test this against a live repository. If GitHub refuses it, Refline shows the rejection and links to the pull request. Do not request Workflows in advance.

## Data model

Both migrations only add tables and one nullable column. Each down migration drops what its up migration added, so rolling back loses pull request and notification history.

### Migration 00012

**`pull_requests`** mirrors the GitHub pull request of a branch.

| Field | Notes |
| --- | --- |
| id, workspace_id, branch_id, repository_id | Composite foreign keys keep them in one workspace |
| number | GitHub number, unique per repository |
| state | `open`, `merged`, `closed` |
| head_sha | Latest known head |
| merge_sha, merged_at | Set only when merged |
| merged_by | User, null when the person is not a Refline user |
| provider_updated_at | GitHub's update time, used to ignore late webhook events |
| created_at, updated_at | |

At most one `open` row exists per branch. A closed pull request stays as history, and a new one may be opened.

**`branch_actions`** is the durable reservation for each remote mutation, following the existing branch creation pattern.

| Field | Notes |
| --- | --- |
| id, workspace_id, branch_id, pull_request_id | Pull request is null for `open_pr` |
| kind | `open_pr`, `merge`, `delete` |
| status | `pending`, `succeeded`, `failed`, `unknown` |
| expected_sha | The head the user confirmed |
| method | `merge`, `squash` or `rebase`, only for `merge` |
| idempotency_key, request_fingerprint | Same rules as `branches` |
| error_code, requested_by, attempted_at, updated_at | |

A partial unique index allows one `pending` or `unknown` action per branch. This blocks double clicks, and two people merging and deleting at the same time.

**`branches.deleted_at`** is a nullable timestamp. `branches.status` still describes creation only. A deleted branch name stays reserved in Refline and cannot be reused. **(proposed)**

### Migration 00013

**`notification_channels`** has one Discord and one Slack channel per workspace **(proposed)**: id, workspace_id, provider, sealed_url, events, enabled, disabled_reason, created_by and timestamps.

**`notification_deliveries`** is the outbox: id, workspace_id, channel_id, dedupe_key (unique per channel), event, payload, status (`pending`, `sent`, `failed`), attempts, next_attempt_at and timestamps. Rows are deleted after 30 days.

## API

| Method and path | Purpose |
| --- | --- |
| `GET /api/v1/branches/{branch_id}/merge` | Pull request, commits, files, mergeability, allowed methods and CI |
| `POST /api/v1/branches/{branch_id}/pull-request` | Open. Body: `title` |
| `POST /api/v1/branches/{branch_id}/merge` | Merge. Body: `method`, `head_sha` |
| `POST /api/v1/branches/{branch_id}/delete` | Delete the remote branch. Body: `head_sha` |
| `GET /api/v1/workspaces/{workspace_id}/notifications` | List channels without their URLs |
| `PUT`, `DELETE /api/v1/workspaces/{workspace_id}/notifications/{provider}` | Save or remove a channel |
| `POST /api/v1/workspaces/{workspace_id}/notifications/{provider}/test` | Send a test message |

- The three branch mutations require `Idempotency-Key`. They return 200 or 201 when confirmed, and 202 when pending or unknown.
- The existing `Branch` response gains `pull_request` (nullable) and `deleted_at`. Existing fields do not change.
- The merge view returns at most 100 commits and 100 files with the true totals, and links to GitHub for the rest.
- New mutations use the shared PostgreSQL rate limit.
- `docs/openapi.yaml` is updated in the same step as its handlers, because the domain E2E requires every documented operation to work. The frontend types are generated from it.

## Step 1 — Merge

**Open.** Reserve the action, then create the pull request from the branch to its recorded base branch. If GitHub reports that an open pull request with the same head and base already exists, adopt it. Only one can be open for that pair, so adopting it is safe.

**Merge.**

1. Read the pull request and check that it is open, has the expected base, and has the head SHA the user confirmed. If the head moved, return `head_changed` and ask for a new review.
2. Refuse when GitHub reports a conflict, or when mergeability is still unknown.
3. Refuse a method that the repository does not allow.
4. Recheck access, reserve the action, then merge with the confirmed SHA. GitHub rejects the request if the head no longer matches.
5. Record the result and an activity entry in one transaction.

| GitHub result | Refline result |
| --- | --- |
| Merged | `succeeded`, pull request `merged` |
| 405 | `failed`, `merge_blocked`: branch protection or another GitHub rule |
| 409 | `failed`, `head_changed` |
| 403 | `failed`, `github_denied`: missing permission or App approval |
| Timeout, 5xx or malformed success | `unknown` |

`apperr` currently maps both 405 and 409 to one kind, so the GitHub adapter needs distinct errors for them.

**Unknown outcomes.** Opening the merge view reconciles them:

- `open_pr`: look for an open pull request with the same head and base. If none exists 60 seconds after the attempt, mark the action failed and allow a retry.
- `merge`: read the pull request. If merged, record it, and name the person from GitHub's `merged_by`, not from the person who clicked. If it is still open 60 seconds after the attempt, mark the action failed and allow a retry. A repeat cannot merge twice.
- `delete`: read the ref. If absent, record the deletion. If present after 60 seconds, mark the action failed.

**Activity.** Entries use resource type `branch`, so the existing repository visibility checks apply. Actions are `branch.pr_opened`, `branch.merged`, `branch.merge_failed`, `branch.deleted` and `branch.delete_failed`.

**Archived tasks** cannot open, merge or delete **(proposed)**. Webhook updates still apply to them.

## Step 2 — CI results

Combine check runs and commit statuses for the head SHA:

| Result | Condition, first match wins |
| --- | --- |
| Failed | Any check failed, timed out, was cancelled or needs action |
| Running | Any check is queued, running or pending |
| Passed | At least one check, all successful, neutral or skipped |
| No checks | None reported |
| Unavailable | The CI request failed or was refused |

Only names, states and `https` links are shown. `Unavailable` is shown as such, never as passed, and does not block a merge.

## Step 3 — Merges made outside Refline

Handle `pull_request` with actions `opened`, `reopened`, `synchronize` and `closed`, inside the existing signed and deduplicated webhook transaction.

- Match by installation ID, repository ID, head repository, head branch and base branch. Ignore forks and branches Refline did not create. One repository can belong to several workspaces, so update each match.
- Events can arrive late or out of order. `merged` is final. For other states, ignore a payload whose `updated_at` is older than the stored `provider_updated_at`.
- `closed` with `merged: true` stores the merge and records activity. The actor is set only if GitHub's merging user is an active member of that workspace.
- If Refline already recorded the same merge, no second activity entry or notification is created.
- A missed delivery is corrected when someone opens the merge view.

A branch merged on GitHub by a direct push, without a pull request, is not detected.

## Step 4 — Branch deletion

All of these must hold immediately before deletion:

- Refline created the branch and its pull request is merged.
- The current remote head equals the head SHA that was merged.
- It is not the repository's default branch, or the base branch of any open pull request.
- The user confirmed in a dialog that names the branch.

If the branch is already absent, for example because the repository deletes merged branches automatically, record it as deleted.

GitHub has no "delete only if the SHA matches" request. A commit pushed between the check and the deletion could lose its branch. The window is one request long. The dialog states that a deleted branch can normally be restored from the pull request on GitHub.

## Step 5 — Discord and Slack notifications

**Events**, all off by default:

| Event | Sent when |
| --- | --- |
| Merged | A merge is recorded, from Refline or the webhook |
| CI failed | A `check_suite` completes with a failure for the head of a tracked open pull request, once per head SHA |
| Conflict | Refline observes a conflict, once per head SHA |

GitHub sends no event for conflicts, so a conflict is reported only when someone opens the merge view in Refline. The settings page says this. `check_suite` does not cover integrations that report only commit statuses, so their failures appear in the merge view but send no notification.

**Message content** is the event, repository, branch, base branch, task key and title, and a link. No description, code, commit message or email. The settings page states that this information leaves Refline and is visible to everyone in the channel, including people without repository access.

**Delivery.** The backend runs on Vercel and has no background worker.

1. Write the delivery in the same transaction as the event.
2. After commit, try once with a 2-second limit, before the response is returned.
3. Later GitHub webhook deliveries and merge requests pick up at most two due deliveries, claimed with a lease so that instances do not send the same one together.
4. Stop after 3 attempts or 24 hours. Respect `Retry-After`.

A quiet workspace may therefore get a late retry or none. A timeout can also cause a duplicate message. If this is not good enough in practice, a scheduled job can be added later. **(proposed)**

**URL safety**

- Accept only `https://discord.com/api/webhooks/<id>/<token>` and `https://hooks.slack.com/services/<a>/<b>/<c>`. Reject ports, credentials, queries, fragments and extra path segments. Rebuild the URL from its validated parts.
- Do not follow redirects. Discard the response body beyond a small limit and never return or log it.
- Encrypt the URL with the existing AES-GCM key, bound to the channel ID. Never return it after saving. Show only the provider, status and save date. Never log it.
- Escape Slack control characters and disable Discord mentions, so a task title cannot ping a channel.
- Disable the channel after 401, 403, 404 or 410, and show the reason in Settings.
- Limit test messages to 5 per workspace per minute.

## Performance

The [2026-12-23 audit](../../AUDIT_2026-12-23.md) measured 12 GitHub calls and 1.23 seconds to create a branch, with 100 ms per call. The merge view would add about 8 calls on top of access checks.

- Load commits, files and CI concurrently after the access check.
- Fetch the full view only when the dialog opens. Branch cards use stored state, so lists make no extra GitHub calls. Polling requests only mergeability.
- Keep every operation inside the existing 11-second request limit. Reserve 3 seconds for recording the outcome.
- Fix audit items B9 (debug logging) and P3 (repeated lookups in one request) before step 1. B9 currently logs provider messages, and P3 removes calls that every new endpoint would repeat. **(proposed)** P3 needs independent review.

## Testing

Use fake GitHub, Discord and Slack servers and disposable PostgreSQL. Write the failing test first.

| Area | Required cases |
| --- | --- |
| Authorization | Viewer, read-only GitHub user, removed member, other workspace, access revoked before the mutation |
| Merge | Each method, disallowed method, conflict, unknown mergeability, moved head, 403, 405, 409, timeout before and after GitHub applied it |
| Concurrency | Double click, two users merging, merge against delete, webhook against API response |
| Webhook | Invalid signature, repeated and out-of-order delivery, fork, untracked branch, several workspaces |
| Deletion | New commit, default branch, base of another pull request, already deleted, timeout |
| Notifications | Host lookalikes, redirects, mention injection, 429, 404, duplicate events, URL absent from responses and logs |
| UI | Both languages and themes, keyboard, 360, 390 and 1280 pixels, reduced motion |
| Database | Both migrations up, down and up; cross-workspace foreign keys |

Live checks need separate approval and a test repository: real merge with each method, a protected branch, a workflow file change, webhook delivery, and one message to each chat service.

## Delivery order

1. Update PRD, architecture, database and security documents. The PRD change allows opening and merging pull requests and keeps review out of scope.
2. Fix B9 and P3.
3. Build steps 1 to 5 in order. Each step is usable and tested before the next begins. Step 5 can move ahead of step 4.
4. Obtain independent review of authorization, merge, deletion, webhook and URL handling.
5. With explicit approval for each: change the GitHub App, run live checks, migrate production, deploy.

Each step has its own implementation plan.

## Left to the implementer

- Package layout. `internal/branch` can hold steps 1 to 4, with a separate `internal/notify` for step 5.
- Exact error text, component boundaries and visual details within the design system.
- Whether the CI and pull request reads share a small concurrent helper.

## Not verified

- Live branch creation and Contents write permission, open since Phase 07.
- The exact permission for `check_suite` events, and the behavior of workflow file changes. Confirm both in current GitHub documentation or a live test.
- The current Slack and Discord URL formats and error codes. Confirm in their official documentation before step 5.
- This document has not had an independent review.

## References

- [GitHub pull request endpoints](https://docs.github.com/en/rest/pulls/pulls)
- [GitHub App permissions](https://docs.github.com/en/rest/authentication/permissions-required-for-github-apps)
- [GitHub check runs](https://docs.github.com/en/rest/checks/runs)
- [GitHub webhook payloads](https://docs.github.com/en/developers/webhooks-and-events/webhooks/webhook-events-and-payloads)
- [Discord rate limits](https://docs.discord.com/developers/topics/rate-limits)
- [Vercel cron limits](https://vercel.com/docs/cron-jobs/usage-and-pricing)
