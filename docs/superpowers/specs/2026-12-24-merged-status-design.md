# Merged task status and automatic Done

Status — approved by the user and implemented on 2026-12-24. `main` contains it. The open GitHub App settings are in [TODO](../../../TODO.md).

Items marked **(proposed)** were decided by the author. The user approved them with this design.

## Intent

A merged branch is not finished work while CI of the merge commit is still running or has failed. Today a merge does not change the task, and **Move task to Done** is offered immediately. The user wants a status between the merge and Done, so that Done means that the code was merged and passed CI.

## Goals

- Add the status `merged`, shown as **Merged**, between In progress and Done.
- Move the task to Merged when its work is merged, in Refline or on GitHub.
- Move the task to Done automatically when all CI passes, also when nobody has Refline open.
- Keep the task in Merged when CI fails, with a button to move it to Done anyway.

## Non-goals

- Blocking merges on CI. Branch protection on GitHub decides that.
- Reverting a merge or moving a failed task back to In progress.
- Changing tasks that were merged before this release.

A task that reaches Done without confirmed CI or a person's decision is a failure of this design.

## Behavior

| CI of the merge commit | Task | Shown |
| --- | --- | --- |
| Running or not started | Stays in Merged | Waiting for CI |
| All checks passed | Moves to Done | Success |
| Any check failed | Stays in Merged | Failed, with **Move to Done** |
| Failed, then passed after a re-run | Moves to Done | Success |
| No CI, 2 minutes after the merge | Stays in Merged **(proposed)** | No CI, with **Move to Done** |
| Result cannot be read | Stays in Merged **(proposed)** | Unavailable, with **Move to Done** |

"Passed" keeps the definition in `backend/internal/github/checks.go`: at least one check, all successful, neutral or skipped, and a complete reading.

Proposed rules:

- **Several branches.** Only branches with status `created` that are not deleted, or that have a merged pull request, count. The task moves to Merged when all of them are merged, and to Done when CI passed for all of them. An unmerged branch keeps the task where it is.
- **Starting status.** A merge moves a task from To do or In progress. A task in Done stays there. Archived tasks do not change.
- **People win.** Automatic Done applies only while the task is in Merged. The merge moves a task once, so a person who moves it out of Merged is not overruled.
- **Manual changes.** The status menu and dragging keep working, also for tasks without a pull request. Moving a task to Done while its CI is running or failed asks for confirmation. The server does not refuse it.
- **After Done.** A later CI failure does not move the task back.
- **Merge dialog.** The current **Move task to Done** button appears only in the cases that the table allows.

## Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| Badge on In progress | Small change, but no column or filter | Rejected |
| Real status, updated while someone has the board open | No GitHub App change, but late when nobody looks | Kept as the fallback |
| Real status, updated by GitHub webhooks | Works without a user, but needs a server credential and App settings | **Chosen by the user** |

The fallback is needed because a webhook delivery can be lost and the backend has no background worker.

### Server credential

A webhook has no signed-in user, so the server needs its own way to read CI.

| Option | Trade-off | Decision |
| --- | --- | --- |
| Installation token from the App private key | A new production secret. It does not depend on a person and can be limited | **Recommended (proposed)** |
| Stored token of the person who merged | No new secret, but it is removed after sign-out or inactivity, and would act for a person who is absent | Rejected |

Each token is requested for one repository, with only Checks read and Commit statuses read. GitHub limits it to one hour. It is held in memory, never stored or logged, and its value must not be assumed to have a fixed length.

This needs an addition to `docs/SECURITY.md`: the installation token may only read CI of a merge commit that Refline already tracks. It never answers a user's request, so it cannot give a member access that they lack.

## Design

### Data

Migration `00016`:

- Allow `merged` in the `tasks.status` check.
- Add nullable `pull_requests.merge_checks` (`waiting`, `failed`, `passed`, `none`, `unavailable`), allowed only for merged rows, and its check time.
- Add a marker that the merge has not yet been applied to the task.
- Add an index to find merged pull requests by repository and merge SHA.

Existing rows keep `merge_checks` empty, are not processed, and do not hold back a task. The up migration changes no existing data. The down migration must first turn `merged` tasks into `in_progress`, which loses that distinction.

### Flow

1. `savePull` records the first report of a merge. In the same transaction it sets `merge_checks` to `waiting` and the marker.
2. After the commit, a settle step moves the task to Merged. It is separate because `savePull` holds a branch lock, while task changes lock the workspace first. The marker lets a later run finish an interrupted step.
3. `check_suite.completed` and `status` events look up tracked merge commits by installation, repository and SHA. Other commits are ignored without a GitHub call.
4. For a match, the server reads all checks of the commit. The event itself is never taken as proof, because it describes only one suite or status.
5. The settle step stores the result. If the conditions for Done hold, it moves the task, increases its version and records activity without an actor.

The settle step can run repeatedly and at the same time without a second move. No transaction stays open during a GitHub call. The webhook answers within its current time limit, so a slow CI read is left to the fallback.

### Fallback

While the board is visible, it asks the server to check waiting tasks, at most every 30 seconds with its existing refresh. The server uses the token of that user, applies the normal task-update and repository access checks, and limits the number of commits per request. The browser never sends a CI result. A shared minimum interval per commit prevents repeated reads by several viewers.

### API and interface

- `docs/openapi.yaml`: add `merged` to the task status, the CI state to the task, and one endpoint for the fallback. Regenerate the frontend types.
- Board: a fourth column with waiting, failed, no-CI and unavailable states on the card. Check the layout at 360, 390 and 1280 pixels.
- Also update the status menu, filters, My Tasks, Overview counts, the merge dialog, and the Thai and English texts.
- Merged tasks count as open work in Overview and My Tasks **(proposed)**.
- State changes follow the existing motion tokens and reduced-motion rules. Failure is shown with text and an icon as well as color.

### Configuration

`GITHUB_APP_ID` and `GITHUB_APP_PRIVATE_KEY` are optional. Without them Refline starts normally and uses only the fallback. An invalid key stops the start with an error that does not contain the value. Signing uses the Go standard library, and `go-github` requests the token, so no dependency is added.

## Known limits

- An external CI service that reports its first check only after all others have passed can be missed. The task is then already Done.
- When the webhook is lost or the key is missing, the task waits until a member who can edit it opens the board.

## Verification

- Go unit and integration tests with a fake GitHub and a disposable database: every row of the behavior table, several branches, manual moves, repeated and simultaneous events, an event before the merge is recorded, interrupted settling, archived tasks, and another workspace or installation.
- Tests that the installation token is limited to one repository and two read permissions, and that no secret appears in logs or errors.
- Migration up and down.
- Frontend component tests, and a browser check of the board, keyboard use, narrow layouts and reduced motion.
- The project quality gates in `AGENTS.md`.
- An authorized independent review, because the change adds a server credential.

## Release

Each step needs the user's explicit approval:

1. Migrate the database, then deploy the backend, then the frontend.
2. Create a private key in the GitHub App and store it in the backend's Vercel environment. Never paste it in chat.
3. Subscribe the App to `Pull request`, `Check suite` and `Status` events. It needs read access to Pull requests, Checks and Commit statuses. The last recorded check, on 2026-12-24, found only `member` and `repository` subscribed.
4. Test with a real merge in a test repository: passing, failing and re-run CI.

A backend from before this release cannot accept `merged` in a task update, so roll back the frontend first and keep the migration.

## Left to the implementation plan

Names of the marker, endpoint and activity actions, the batch size, and the shared interval.

## Sources

- [GitHub webhook events](https://docs.github.com/en/webhooks/webhook-events-and-payloads): `check_suite` completed needs Checks read, and `status` needs Commit statuses read
- [GitHub App installation tokens](https://docs.github.com/en/rest/apps/apps): repository and permission limits, one-hour lifetime
