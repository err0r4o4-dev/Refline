# API latency design

Status — approved by the user on 2026-12-24. All three steps are implemented and merged into `develop`, but not released. The browser check passed 11 of 11 items on the local fixture. No schema or GitHub App setting has been changed.

Date — 2026-12-24.

Items marked **(proposed)** were decided by the author of this document. The user accepted them with the approval.

## Intent

The user reported that the API feels slow. Most of the wait comes from GitHub. Every workspace list checks repository access with GitHub again, in several requests that wait for each other. This work removes the repeated waiting without letting anyone change data on an old permission. It also lets the task board show other people's changes without a manual refresh.

## Evidence

Measured on 2026-12-24 with unauthenticated GET requests from the user's machine.

| Measurement | Result |
| --- | --- |
| API with a database ping, direct | about 0.15 s to first byte |
| Web proxy, API and database ping | about 0.18 to 0.27 s |
| First request after idle time | about 1.1 to 1.3 s, probably a cold start |
| Public GitHub API reads | mostly about 0.35 s each |

Authenticated production requests have **not** been measured, because they need a user session. The counts below come from reading the code for a GitHub-managed workspace with one repository. A round is a group of GitHub calls that run at the same time, so rounds decide the wait.

| Request | GitHub rounds today | GitHub calls today |
| --- | --- | --- |
| `GET /workspaces/:id/tasks` | 2 | 2 |
| `GET /workspaces/:id/branches` | 2 | 2 |
| `GET /workspaces/:id/repositories` | 3 | 3 |
| `GET /workspaces/:id/activity` | up to 4 | up to 4 |

The Overview page makes about 11 GitHub calls. The membership check adds one round for an owner and two for other members whenever its 60-second result has expired.

## Goals

- Read each workspace list with at most one GitHub round for repository access.
- Make repeated list reads within 60 seconds without calling GitHub.
- Respond visibly as soon as the user selects a section.
- Show other people's task changes on Board and My Tasks within about 30 seconds.

## Non-goals

- Removing the cold start.
- Storing GitHub permissions in PostgreSQL, or adding Redis or a background worker.
- WebSocket or server-sent events.
- Changing the membership check (`reconcileActor`).
- Refreshing Overview, Activity, Members or branch lists on a timer.
- Changing the HTTP contract. `openapi.yaml` stays the same.

## What would make this a failure

- A change to a task, branch, pull request or invitation that was allowed by a remembered permission.
- A person reading a workspace more than 60 seconds after a check that would have refused them.
- One user's remembered access being used for another user or workspace.
- A card moving or a form changing while the user is working on it.

## Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| 1. Run GitHub reads in parallel | Permissions stay live and the change is small. Every page still waits for GitHub | Included as step 1 |
| 2. Approach 1, and remember read access for 60 seconds | Repeated reads do not wait. A missed webhook can leave read access for up to 60 seconds | **Chosen by the user on 2026-12-24** |
| 3. Keep permissions in PostgreSQL | Fast from the first read. Needs a migration and a sync job, and a missed event stays wrong until the next sync | Not chosen |

The user also chose a 30-second refresh and accepted the 60-second read window.

## Step 1: Fewer GitHub rounds

This step keeps every permission check live.

- `Proofs` and `LookupInstallation` read the installation list and scan the stored installation at the same time. A scan counts only when the installation is in the list. Its result and its error are otherwise discarded.
- An error from the installation list fails the check, as it does today.
- `activity.List` checks repository events and branch events with one `Proofs` call when GitHub manages the workspace. Other workspaces keep their two different checks and run them in parallel.
- `repository.List` uses the repository data from the installation scan when GitHub manages the workspace, and no longer calls `GET /repos/{owner}/{repo}`. **(proposed)** The scan lists only repositories that the user has explicit access to, so it is the stricter of the two checks. The independent reviewer must confirm this.

`LookupInstallation` is also used before changes. Those requests become faster and still read GitHub every time.

## Step 2: Remember read access

### Where it applies

The cache is used only inside `installedRemotes`. Only lists reach it, through `Proofs` and the repository `List`.

| Request | Repository access |
| --- | --- |
| Lists of tasks, activity, connected repositories and Refline branches | Remembered for up to 60 seconds |
| One task, one repository, one branch | Live |
| Remote branch list and merge view | Live |
| Every create, update, archive, merge, delete, connect and invite | Live |
| Any request in a workspace that GitHub does not manage | Live, because it has no membership epoch |

`ReadableInstallation`, `UsableInstallation` and `BranchTarget` must never read the cache, because changes depend on them.

### What is stored

- Key: user, workspace, GitHub installation and GitHub repository.
- Value: the repository data from the scan, the membership epoch and the time the check started.
- Only confirmed access is stored. A refusal, a missing repository and an error are never stored.
- The cache lives in the memory of one server instance, holds at most 8,192 entries and is expected to use a few megabytes at most.
- It uses the same duration as the membership check. `SetReconcileTTL(0)` turns both off, so existing tests keep live checks.

### Order of a list request

1. The existing middleware checks the session and the membership.
2. Read the repository rows and the current membership epoch from PostgreSQL.
3. Read the user's stored GitHub token, even when the cache can answer. A deleted authorization then ends access at once.
4. Use the cache only if every requested repository has an entry with the current epoch that is younger than 60 seconds.
5. Otherwise wait for a per-user lock. Read the epoch and the cache again, note the start time, then read GitHub and store the result. Requests from the same page load share this one check.
6. Recheck the membership, installation and repository state in the database, as today, before returning data.

Waiting for the lock must not hold a database connection. A result is not stored if this instance changed the workspace after the check started, which follows the existing `freshness` rule.

### When remembered access ends

| Event | Effect on reads |
| --- | --- |
| A `member`, `installation` or `installation_repositories` webhook changes the epoch | Next request, on every instance. An `installation` or `installation_repositories` event that takes access away changes the epoch only if an affected repository in the workspace was active. Otherwise, for example for a repository disconnected in Refline, at most 60 seconds after the last check started |
| The member is removed in Refline's database | Next request |
| The GitHub authorization is revoked or deleted in Refline | Next request |
| A repository is connected or disconnected in Refline | Next request on the instance that made the change. Other instances may reuse the GitHub check for the rest of its 60 seconds, but still read the current repository state and installation from the database |
| Access changes on GitHub and no webhook arrives, for example through an organization team | At most 60 seconds after the last check started |
| GitHub is unavailable | Remembered reads work for at most the rest of their 60 seconds, then fail as today. They fail earlier when the membership check or the user's GitHub token must be renewed |

A renamed repository can show its old name in the repository list for up to 60 seconds. Data that is already on a user's screen stays there until that page requests it again. When the task list of Board or My Tasks answers 404, because the user cannot open the workspace any more, its tasks are removed from the screen.

### Security documentation

`docs/SECURITY.md` currently requires a live check when reading private repository information. Step 2 replaces that rule with this one, in the same change as the code:

> Check effective GitHub access immediately before every change on GitHub, and before accepting a user's change to a task, branch, pull request or repository connection. Revoking an invitation in Refline and recording the outcome of an accepted operation need only the local checks. Lists in a GitHub-managed workspace may reuse a successful repository access check of the same user for at most 60 seconds per server instance. A change of the membership epoch ends the reuse. Never cache a failed check, and never use a cached check for a mutation. Every other read of task, branch, pull request or repository data checks GitHub live, including every list in a workspace that GitHub does not manage.

`docs/ARCHITECTURE.md` gets a short description of the same behavior.

## Step 3: Navigation feedback and task refresh

### Navigation

An earlier proposal was to add `loading.tsx`. The sidebar is part of the page, so that file would replace the sidebar during every section change. Instead:

- Sidebar links use `useLinkStatus` from Next.js 16. The selected link shows a small spinner while the old page stays visible.
- The spinner appears after 100 ms, so a fast change does not flicker. It keeps its space, so the menu does not move.
- On narrow screens, the menu stays open with the spinner until the new section replaces it. Selecting the current section closes it at once. **(proposed)**
- The **Open workspace** link gets the same feedback.
- Hover, press, focus and reduced-motion behavior follow the existing styles and motion tokens.

### Task refresh

Board and My Tasks request their task list again 30 seconds after the last answer. The timer pauses when:

- the browser tab is hidden;
- a card is being dragged, a task dialog is open or a task change is being saved;
- there was no pointer, keyboard, touch or scroll input for 5 minutes;
- the user has loaded more than the first 100 tasks, because each refresh would request every loaded page. **(proposed)**

When the tab becomes visible or the user becomes active again, the list refreshes at once if it is older than 10 seconds. The user's own changes still appear right after saving.

A failed refresh keeps the current list and shows the existing error with its retry button, also in the full task view. The next successful refresh clears it. Three answers are different:

- A 401 response stops the timer. **(proposed)** The list stays, and the error offers to sign in again.
- A 429 response pauses the timer for 5 minutes. Returning to the tab, becoming active or closing a dialog does not refresh the list during that time. The retry button and the user's own changes still request it at once.
- A 404 response means that the user cannot open the workspace any more. It stops the timer and removes the tasks and their details. A dialog that is already open stays, with the user's text, until it is closed. The page then looks as after a first load that failed: empty columns, and the error with its retry button. A successful retry shows the list and starts the timer again.

A refresh does not show a loading state or a toast, and it keeps the scroll position, focus and open task.

### Cost

Each refresh uses two Vercel function calls, one for the web proxy and one for the API. The numbers are upper limits for the timer, because the 30 seconds start after each answer.

| Interval | Calls per open tab and hour | Five people, 8 hours, 22 days |
| --- | --- | --- |
| 15 s | 480 | about 422,000 a month |
| **30 s** | **240** | **about 211,000 a month** |
| 60 s | 120 | about 106,000 a month |

These numbers leave out normal use. Refreshing also keeps the Neon database awake, which is why the timer stops after 5 idle minutes. With both checks remembered for 60 seconds, one active user needs about 240 GitHub calls an hour on one instance. The usual limit is 5,000 an hour.

Three cases cost more:

- In a workspace that GitHub does not manage, every refresh reads GitHub, because its access is never remembered.
- The membership check covers all managed workspaces of the user, not only the open one. A user with several workspaces needs more GitHub calls.
- When GitHub limits requests, the API answers 429. The timer then waits 5 minutes instead of 30 seconds.

Before step 3 is deployed, compare the estimate with the current limits and usage in Vercel and Neon.

## Expected result

These are estimates, based on 0.35 s for one GitHub round and about 0.2 s for the rest.

| Tasks list | Today | After steps 1 and 2 |
| --- | --- | --- |
| Repeated within 60 seconds | about 0.9 s | about 0.2 s |
| Membership check expired, owner | about 1.3 s | about 0.9 s |
| Membership check expired, other members | about 1.6 s | about 1.3 s |

A cold start adds to each value. The first read stays noticeably slower because the membership check is not changed. If that is still a problem after measurement, the membership check could fill the new cache and save one more round. That is a separate decision, because it changes the most sensitive access code.

## Delivery

The steps are released in this order, the API before the frontend. The task refresh must be reverted before step 2 or together with it. None needs a migration, a new dependency or a new environment variable.

1. Fewer GitHub rounds. Measure before and after.
2. Remembered read access, with the `SECURITY.md` and `ARCHITECTURE.md` changes.
3. Navigation feedback and task refresh. The timer must not be released before step 2, because it would call GitHub on every refresh.

Steps 1 and 2 change authorization code and need an independent review before they are merged. The reviewer needs the user's authorization. Commits, merges and deployment also need a separate instruction from the user.

## Acceptance

### Backend

- [ ] Each list in the evidence table makes at most one GitHub round for repository access.
- [ ] A second identical list request within 60 seconds makes no GitHub call.
- [ ] Parallel first requests of one user share one repository access check.
- [ ] An Overview load with both checks remembered makes no GitHub call.
- [ ] A changed epoch, a deleted GitHub authorization, a removed member and an expired entry each end the reuse.
- [ ] A webhook that arrives during a check does not leave its older result in use.
- [ ] Access is never shared between users, workspaces, installations or repositories.
- [ ] A refusal or error is not remembered.
- [ ] With list access remembered and access then removed in the fake GitHub, task, branch, merge and invitation changes are refused.
- [ ] A workspace that GitHub does not manage always gets a live check.
- [ ] Scan errors of an installation that the user cannot use do not fail the request.

### Frontend

- [ ] The selected sidebar link shows feedback and the sidebar does not disappear.
- [ ] The list refreshes after 30 seconds, and each pause rule has a test.
- [ ] Returning to the tab or becoming active refreshes a list older than 10 seconds once.
- [ ] A refresh keeps the scroll position, focus, open task and form input.
- [ ] The behavior is checked in a browser at 360, 390 and 1280 pixels, in both themes, with the keyboard and with reduced motion.

### Checks and measurement

- [ ] The quality gates in `AGENTS.md`, the PostgreSQL integration tests and the Go race detector pass.
- [ ] The in-process measurement from the [2026-12-23 audit](../../AUDIT_2026-12-23.md), with 100 ms per GitHub call, is repeated. The Overview page with remembered checks took 0.41 s and should take less than 0.1 s.
- [ ] The user records request times in the browser network panel before step 1 and after each release. No cookies or headers are shared.

## Risks

- Unverified: whether `member` webhooks reach the production API. The 60-second limit holds without them.
- Unverified: how many server instances Vercel runs. Each has its own cache, so more instances mean more first reads.
- Other work is in progress on `feature/branch-deletion` and has recently changed files that this design touches. Implementation should start from a settled commit.
