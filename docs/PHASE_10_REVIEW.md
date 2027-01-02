# Phase 10 review

## Step 1: merge through pull requests (2026-12-23)

Refline can open a pull request from a task branch, show its changes and conflicts, and merge it. All evidence below comes from fake GitHub providers and disposable databases. Nothing has been tested against live GitHub, migrated in production or deployed.

### Results

| Check | Result |
| --- | --- |
| `go test ./...`, `go vet ./...`, `go build ./cmd/api` | Pass |
| `go test -race ./...` | Pass, in the `golang:1.27.5-bookworm` container |
| PostgreSQL integration tests | 16 of 16 pass, including migration 12 down and up |
| `sqlc diff` | No difference |
| OpenAPI `validate`, `check-types` and contract tests | Pass |
| Frontend `test`, `lint`, `typecheck`, `build` | 174 tests pass. Lint has no errors and 3 warnings in files this step did not change |
| `tests/domain-e2e.ps1` | Pass, 46 of 46 documented operations |
| `tests/foundation-smoke.ps1` | Pass on ports 13100, 18100 and 15433 |
| `tests/auth-visual.mjs` | Pass on ports 13120 and 18120 |

### Behavior covered

- Permissions: a Viewer, a non-member and a member without GitHub push access cannot open or merge.
- One attempt at a time: a double click, a replay and four simultaneous merges cause one GitHub call.
- Lost responses: the result stays unknown until GitHub is read again. It is never repeated automatically.
- Changes on GitHub: new commits, a closed pull request, another base branch and a merge made on GitHub.
- GitHub refusals: branch rules, a stale head, denied access and a missing App permission.
- Browser: 1280, 390 and 360 pixels in Light and Dark, Thai and English. Keyboard opening, Escape, focus return, focus after content changes, and reduced motion.

### Defects found by these checks

- The shared rate limit table rejected the new `branch_merge` scope, so every change returned 503. Migration 12 now allows it.
- The Next.js proxy did not allow the new routes, so the browser received 404.

### Independent review

One read-only reviewer examined the change on 2026-12-23. It ran no checks. It found no way to merge twice, cross workspaces or skip authorization. These findings were fixed, each with a test that failed first:

- After an unconfirmed attempt, the next click repeated the old result instead of making a new attempt.
- A pull request moved to another base was reported as closed, and a deleted base made the view fail.
- A base changed just before the merge was not noticed. Refline now reads the pull request again right before merging. GitHub does not pin the base, so a very short window remains.
- A denied change blamed only the user's account. The text now also names the GitHub App permission.
- Repositories without disclosed merge settings offered no method and no reason.

The fixes themselves were checked by tests, not by a second review.

### Open before production

- Add the Pull requests permission to the GitHub App and have installation owners approve it. Until then the dialog explains that the permission is missing.
- Test against live GitHub, then migrate and deploy. Each needs separate approval.
- Later improvements from the review: separate messages for rate limits and expired sign-in during a merge, translations for the remaining error codes, draft pull requests, "at least" for long branch lists, the cause of a polling failure, a merged pull request without a merge SHA, and more tests for attribution, forks and cancelled requests.
- `tests/foundation-smoke.ps1` does not set the `REFLINE_GITHUB_EPOCH_*` variables, so CI skips those older tests. They pass when run separately.

## Step 2: CI results (2026-12-24)

The merge dialog shows the combined check runs and commit statuses of an open pull request. It follows the [implementation plan](superpowers/plans/2026-12-24-phase-10-step-2-ci-results.md). All checks used fake providers and disposable databases.

### Results

| Check | Result |
| --- | --- |
| `go test ./...`, `go vet ./...`, `go build ./cmd/api` | Pass |
| `go test -race ./...` | Not run locally, because no C compiler is installed. Hosted CI runs it |
| `sqlc diff` | Not applicable. No query or migration changed |
| OpenAPI `validate`, `check-types` and contract tests | Pass |
| Frontend `test`, `lint`, `typecheck`, `build` | 212 tests pass, no lint warnings |
| `tests/domain-e2e.ps1` | Pass, 46 of 46 documented operations |
| `tests/foundation-smoke.ps1` | Pass on ports 13200, 18200 and 15533 |
| `tests/auth-visual.mjs` | Pass on ports 13120 and 18120 |

### Behavior covered

- A failed, running, missing or unreadable result never disables the merge.
- An incomplete list, an unknown value or a refused read is never shown as passed.
- A CI read that hangs ends after 4 seconds, and the rest of the dialog still loads.
- Polling for conflicts makes no CI calls. A new head removes the previous result.
- When GitHub refuses the read, the dialog leads to the App approval page.
- Browser: the failed result at 1280, 390 and 360 pixels in Light and Dark, Thai and English, then a merge despite the failure.

### Defects found by these checks

- The text said that a merge was still possible during a conflict and to a Viewer. It now says so only when the user can merge.
- At 360 pixels the disclosure marker was on its own line.

### Open before production

- Add Checks read and Commit statuses read to the GitHub App, and have installation owners approve them.
- Confirm a passed, a failed and a running result on a live pull request.
- No independent review was done for this step. The author reviewed the change.

### Follow-up changes (2026-12-24)

- The check list is always visible. Each check shows the logo of GitHub Actions or Vercel, and a spinner while it runs.
- While CI runs or a conflict is unresolved, an open dialog in a visible tab reads the result every 10 seconds. It shows a failed reading and tries again. There is no **Check again** button.
- After a merge, the branch card in the task detail panel shows CI of the merge commit on the base branch. It updates every 10 seconds while CI runs, and waits up to 2 minutes for CI to start.
- A merged branch no longer shows the switch commands.

## Step 3: merges made outside Refline (2026-12-24)

Signed `pull_request` events now update the branch when someone opens, updates, closes or merges its pull request on GitHub. All checks used fake providers and disposable databases. The schema, the HTTP contract and the frontend did not change.

### Results

| Check | Result |
| --- | --- |
| `go test ./...`, `go vet ./...` (also with the `integration` tag), `go build ./cmd/api`, `sqlc diff` | Pass |
| `go test -race ./...` | Not run locally, because no C compiler is installed |
| `tests/foundation-smoke.ps1` | Pass on ports 13200, 18200 and 15533, including the new `PULL_REQUEST_EVENT` suite |
| `tests/domain-e2e.ps1` | Pass, after a new frontend build |
| Frontend `lint`, `typecheck`, `test` | Not run. No frontend file changed |

### Behavior covered

- A merge is recorded once, also for repeated and simultaneous events and when Refline made the merge itself.
- The person who merged is named only if they are an active member of that workspace. Otherwise Activity shows GitHub.
- Forks, other branches, bases, repositories and installations, disconnected repositories and unconfirmed branches are ignored.
- Late events do not undo a merge or replace a newer pull request.
- Every workspace that tracks the branch is updated, and archived tasks are included.
- The merge view finds a pull request whose events were missed. Without the pull request permission it still shows the changes.

### Defect found by these checks

- A pull request older than the branch is ignored, because it belongs to an earlier branch with the same name. The first version compared GitHub's clock with the database's exactly and could ignore a current pull request. It now allows a difference of one minute.

### Open before production

- Subscribe the GitHub App to `Pull request` events, deploy, and confirm a live merge. Until then only opening the merge view detects a merge made on GitHub.
- A pull request moved to another base is noticed at its next event or when the merge view opens, because `edited` events are not used.
- No independent review was done for this step. The author reviewed the change.

### Closing check (2026-12-24)

- The code is complete and merged into `develop` by PR #16. Hosted CI passed on the pull request and on `develop` at `88419a3`.
- It is not in production, because `main` does not contain it yet.
- The live GitHub App `reflines` is subscribed only to `member` and `repository` events. The live check of this step therefore stays open.

## Step 4: branch deletion (2026-12-24)

Owners, Admins and Members can delete a merged branch from the merge dialog or its card, after a separate confirmation. The [plan](superpowers/plans/2026-12-24-phase-10-step-4-branch-deletion.md) lists the decisions. No database migration was needed.

### Behavior covered

- Only a branch that Refline created, whose pull request is merged and whose head is still the merged commit, can be deleted.
- Deletion is refused for the default branch and for a branch that is the base or the head of another open pull request.
- The head is read again right before the deletion. GitHub offers no deletion that depends on the head, so a commit pushed in that short moment can still be lost from the branch. It can normally be restored from the pull request.
- A branch that is already gone is recorded as deleted. An uncertain result is reconciled with GitHub and never shown as deleted.
- A double click sends one request, and a repeated request keeps its idempotency key.

### Not covered

- Another Refline branch that was started from this branch but has no open pull request does not prevent the deletion.
- Only pull requests in the connected repository are checked. If it is a fork, an open pull request from the branch to the original repository is not found.

## Step 4b: deletion of unmerged branches (2026-12-25)

The user approved the [design](superpowers/specs/2026-12-25-unmerged-branch-deletion-design.md) on 2026-12-25, including its proposed items: Owners, Admins and Members may discard commits, a deletion never moves the task, and a deleted branch releases its name. All six tasks of the [plan](superpowers/plans/2026-12-25-unmerged-branch-deletion.md) are implemented. GitHub was a fake in every check.

### Results

| Check | Result |
| --- | --- |
| Frontend lint, type check, build | Passed |
| Frontend tests | 443 passed |
| Go tests, vet, build, `sqlc diff` | Passed |
| `tests/foundation-smoke.ps1`, with the new suites `UNMERGED_DELETION` and `BRANCH_NAME_REUSE` | Passed |
| `tests/domain-e2e.ps1` | Passed, 128 exchanges, 52 of 52 operations |
| Dialog in the browser | 1280, 390 and 360 pixels, English and Thai, both themes, keyboard, reduced motion |

Nine safeguards were removed one at a time in a temporary copy. A test failed for each.

### Differences from the plan

- A merged branch with a later closed pull request still counts as merged. The plan looked only at the newest pull request.
- A branch that was absent when it was checked and returns before the deletion is kept.
- Unreadable pull requests stop a deletion, because a missed merge could not be ruled out.
- A deleted branch no longer reads pull requests from GitHub, because its name can belong to a new branch.

### Independent review

A separate reviewer read the code on 2026-12-25 and ran nothing. It found no critical issue. The code fixes below have tests that failed first, except the one for the creator, which has no test, and the search for a merge on GitHub, whose own test was written together with it. The fixes were not reviewed again.

- Important, fixed: a missed merge stayed hidden when a later pull request was closed. A deletion now searches the closed pull requests of the branch, and stops if there are more than it can read.
- Minor, fixed: a comparison without a total counted as "no commits"; a recorded deletion was offered again; opening a reopened pull request of an earlier branch was reported as a success; the dialog could call a creator a former member before the members were loaded; the rollback notes were incomplete.
- Minor, fixed later on 2026-12-25 and not reviewed again: if a merge was followed by a closed pull request, the dialog showed the branch as unmerged and could offer a deletion that was always refused. The card, both dialogs and the server now all prefer an open pull request, then a merged one, then the newest.
- Minor, open: with more than 100 unmerged commits, the dialog lists the oldest 100 and says that the list is cut. The count is correct.

### Second independent review

A separate reviewer read the later fixes on 2026-12-25 and ran nothing. It found nothing critical, and no path that deletes commits without confirmation. Four of its six findings were fixed on 2026-12-26. The tests for each fix failed first. A third review then examined these fixes, see below.

- Important, fixed: an older merged pull request could hide a newer open one, for example after the newer one was moved to another base and back. The merge view now also looks for a newer pull request after a merge. The card then updates and does not show CI of the newer pull request as CI of the merge.
- Important, fixed with it: if the newer pull request was merged and its event was lost, every deletion was refused. The server now compares the branch on GitHub with the recorded merge and records the newer merge. That request is still refused, because the user has not seen those commits. The dialog then loads the newer merge and can delete it.
- Minor, fixed: after a newer pull request was closed or moved, the merge view could name the merge but list unmerged commits.
- Minor, fixed: a pull request from a fork in the same organization with the same branch name could block a deletion permanently. The searches for a pull request now accept only a head in the same repository. The check for open pull requests before a deletion still counted such a fork, until the third review. That GitHub's filter returns such forks is inferred, not tested on GitHub.
- Minor, fixed: the deletion dialog did not load the branch again after `branch_not_ready`, `branch_in_use`, or `branch_has_new_commits` on a merged branch. It no longer offers to repeat a deletion that new commits refused.
- Minor, open: the current merge is the one with the highest number, not the latest. An older pull request that is reopened and merged later can cause a wrong refusal.
- Minor, open: the dialog does not say that another member created the branch while the member list is incomplete.

Loading the merge view of a merged branch now needs up to two more GitHub requests, unless Refline has recorded its deletion. This includes the card, which reads it every 10 seconds while CI runs.

Checks of these fixes on 2026-12-26, with a fake GitHub and disposable databases:

| Check | Result |
| --- | --- |
| Frontend tests, lint, type check, build | Passed, 575 tests |
| Go tests, vet (also with the `integration` tag), build, `sqlc diff` | Passed |
| OpenAPI `validate`, `check-types` and contract tests | Passed. The contract did not change |
| `tests/foundation-smoke.ps1` | Passed on ports 13200, 18200 and 15533 |
| `tests/domain-e2e.ps1` | Passed, 137 exchanges, 53 of 53 operations |

The browser scenario covers deletion, but not the new refusals in the dialog. Those have component tests only.

### Third independent review

A separate reviewer read commit `974d97e` on 2026-12-26 and ran nothing. The review also covered steps 2 and 3 and the merge code and permissions as they were in that commit. It approved both parts with follow-ups. It found no critical or high defect, no deletion of unseen commits apart from the known short window, no double merge and no access across workspaces. Main compared all six findings with the code and agreed. They are fixed. A fourth review then examined the fixes, see below.

- Medium, fixed: an open pull request from a fork in the same organization with the same branch name still blocked every deletion. It no longer counts. If the list is too long to read, the deletion stops.
- Medium, fixed: "CI passed." could stay in the merge dialog while a later check ran or failed, if a repository runs CI for the push and again for the pull request. The dialog now follows passed CI for two minutes after it opens a pull request or sees a new head. It does not do this for a pull request that was opened earlier.
- Low, fixed: the deletion dialog blocked a branch that someone had pushed to and merged while the dialog was open. It now blocks only the head that the server refused, and says that the branch changed.
- Low, fixed: when GitHub could not list pull requests, the merge view of a merged branch failed. It now shows the recorded merge, and waits at most 4 seconds for that list. A request limit or an expired sign-in is still reported.
- Low, fixed: two tests of the pull request search no longer checked the branch name.
- Low, fixed: one deletion could search GitHub for a merge twice.
- Plausible, open: if a check suite of a merge commit starts after another one has passed, a task can move to Done too early. An open board does not read a passed result again.

The reviewer did not examine live GitHub behavior, the Thai texts, or the dialogs in a browser.

The same checks as after the second review passed again on 2026-12-26 with these fixes: 580 frontend tests, all Go and contract checks, `tests/foundation-smoke.ps1`, and `tests/domain-e2e.ps1` with 53 of 53 operations. The new dialog states still have component tests only.

### Fourth independent review

A separate reviewer read the fixes of the third review (commit `27f527e`) on 2026-12-26 and ran nothing. It approved them with follow-ups and found no critical, high or medium defect. It found three low defects that these fixes had introduced. Main compared them with the code and agreed. All three are fixed, and the tests for each fix failed first. These latest fixes were not reviewed again.

- Low, fixed: if the server found an older merge behind commits that were not merged, the deletion dialog said that the branch had changed and offered a deletion that was always refused. The server used one code for two situations. `branch_changed` now means that the user saw an old head, also when everything on the branch is merged or the branch is gone. `branch_has_new_commits` now means only that the branch has commits that the merge does not cover, and the dialog then offers no deletion.
- Low, fixed: the merge dialog did not follow passed CI after an unconfirmed opening was confirmed, after GitHub refused an old head, or when another reading brought a new head. Every new head that the dialog loads now starts the two minutes.
- Low, fixed: the limit of 4 seconds in the merge view of a merged branch also covered the database. A late answer from GitHub, or a wait for the branch lock, could fail the view. The limit now covers only GitHub.

If GitHub refuses the list of pull requests with another client error, such as 422, the merge view of a merged branch still fails. If someone merges the refused commits in the moment before the dialog reads the branch again, the dialog must be opened again before it can delete the branch.

The checks passed again on 2026-12-26 with these fixes: 585 frontend tests, all Go and contract checks, the integration tests, `tests/foundation-smoke.ps1`, and `tests/domain-e2e.ps1` with 137 exchanges and 53 of 53 operations. The OpenAPI contract changed only in the description of the deletion. The new dialog states have component tests only.

### Open before production

- Apply migrations 00017 and 00018 before deploying the backend. Without 00017, the deletion of an unmerged branch fails.
- Delete one empty and one unmerged branch live.

## Deletion from the Branches page (2026-12-26)

The tab "Created from Refline" offers the same deletion dialog as the task. The rules and permissions of a deletion did not change. GitHub was a fake in every check.

- `GET /repositories/{repository_id}/remote-branches?protected=true` lists only branches that a GitHub rule protects. The page reads it in one extra request, only for people who can delete, and blocks Delete branch for these names.
- `Branch.task_archived` tells the page to hide Delete branch. The server already refused that deletion.
- If GitHub refuses a deletion with 422 and the branch is protected, the action fails with `branch_protected` instead of `github_rejected`.

| Check | Result |
| --- | --- |
| Frontend lint, type check, tests, build | Passed |
| Go tests, vet (also with the `integration` tag), build, `sqlc diff` | Passed |
| OpenAPI `validate`, `check-types` and contract tests | Passed |
| `tests/foundation-smoke.ps1` | Passed on ports 3190, 8190 and 5493 |
| `tests/domain-e2e.ps1` | Passed, 138 exchanges, 53 of 53 operations. It deletes from the page and checks a protected branch at 1280, 390 and 360 pixels, in English and Thai and both themes, with keyboard and reduced motion |

These runs also contained the newest-first order of tasks and branches, which was developed at the same time.

### Limits

- A protection rule can allow deletions. Refline blocks the button anyway and points to GitHub. In the task, the button stays available and GitHub decides.
- The page reads at most 100 protected branches. For any others, GitHub refuses the deletion.
- Not checked on the real GitHub: that rulesets, not only classic branch protection, set `protected`, and that a refused deletion answers 422.
- No independent review was made. The change adds no permission and no new way to delete.

## Restoring a deleted branch (2026-12-26)

The user approved the [design](superpowers/specs/2026-12-26-restore-deleted-branch-design.md) on 2026-12-26. Tasks 1 to 4 of the [plan](superpowers/plans/2026-12-26-restore-deleted-branch.md) are implemented. GitHub was a fake in every check.

- `POST /branches/{branch_id}/restore` creates the branch again at `restorable_sha`, in the same task. A restore is one durable action, like a deletion.
- Migration 00020 stores the last commit of a deletion only when it is certain, and lets a running restore hold the name of the branch.
- The branch card in the task and on the Branches page offers Restore branch, or says that the last commit is not known.
- The deletion dialog now says that a restore can be tried.

| Check | Result |
| --- | --- |
| `TestBranchRestoreDisposable`, `TestBranchRestoreMigrationDisposable` | Passed. Before the review, five rules were each broken once in a copy, and the tests failed every time |
| Frontend lint, type check, 610 tests, build | Passed |
| Go tests, vet (also with the `integration` tag), build, `sqlc diff` | Passed |
| OpenAPI `validate`, `check-types` and contract tests | Passed |
| `tests/foundation-smoke.ps1` | Passed on ports 3190, 8190 and 5493 |
| `tests/domain-e2e.ps1` | Passed, 143 exchanges, 54 of 54 operations. It restores a branch from the page and checks the dialog at 1280, 390 and 360 pixels, in English and Thai and both themes, with keyboard and reduced motion |

### Limits

- A restored branch whose pull request was merged still counts as merged. Refline offers a new pull request only after new commits ([details](#merging-a-branch-again-2026-12-26)).
- Unmerged branches that were deleted before migration 00020 cannot be restored in Refline, because their last commit is not certain.
- Not checked on the real GitHub: how it answers for a missing commit, a forbidden name and an existing branch.
- A deletion whose answer was lost keeps no commit, so that branch cannot be restored in Refline.
- After a lost answer, Refline can adopt a branch that someone else created from the same commit.
- A push between the last read and the deletion on GitHub is missed, because GitHub has no conditional deletion. The saved commit is then one push behind.
- A merged branch is restored at its merged commit. Commits pushed after the merge are not known if the branch was already gone.

### Independent review of the restore (2026-12-26)

The user authorized one read-only reviewer. It ran no tests and found nothing critical. Main confirmed the findings, with a failing test first for each code change marked "Fixed". The checks above ran on the fixed code. The fixes were not reviewed again.

| Finding | Result |
| --- | --- |
| Important: a deletion confirmed later could save an old commit | Fixed. Only the request that deleted the branch saves the commit |
| Important: an older API could leave an old commit behind | Fixed. The database allows a commit only on a deleted branch |
| Important: a merge was lost if the branch was first restored on GitHub | Fixed for a pull request at the restored commit. One with another head is still ignored |
| Important: a restore with a lost answer is recorded as failed once someone pushes | Fixed. The user decided on 2026-12-26 that a branch with the commit in its history counts as restored. A branch without it gives `restore_unconfirmed` |
| Minor: a present branch was not read again after the reservation | Fixed |
| Minor: a merge less than a minute before the restore was adopted from another branch | Fixed |
| Minor: texts claimed more than is known, or hid an earlier failed creation | Reworded. A failed creation still holds its name, as before |
| Minor: rollback steps for pending restores did not work, and effects of a rollback | Documented in [DATABASE](DATABASE.md) |
| Minor: a push during a deletion, and commits after a merge | Documented as limits |

## Merging a branch again (2026-12-26)

A merged branch can get new commits. The card in the task now shows how many are not merged. A member with push access can open another pull request from the card and merge it in the same dialog. A viewer sees the commits only. No migration, endpoint or field was added: `changes` in the merge view was always null after a merge, and now lists these commits.

| Check | Result |
| --- | --- |
| Integration suites with disposable databases | All 56 tests passed, each on its own database. `tests/foundation-smoke.ps1` itself was not run |
| `go test ./...`, `go vet` (also with the `integration` tag), `go build ./cmd/api` | Passed |
| Frontend `lint`, `typecheck`, `test`, `build` | Passed, 616 tests |
| OpenAPI `validate`, `check-types` and contract tests | Passed |
| `tests/domain-e2e.ps1` | Passed, 143 exchanges, 54 of 54 operations. It merges a branch twice and checks the card at 1280, 390 and 360 pixels, in English and Thai and both themes, with keyboard and reduced motion |

Two older assertions changed on purpose. They expected no commits in the view of a merged branch that had moved.

### Limits

- The card reads new commits when it loads and while it follows CI. A push after that shows after a reload.
- The merge view of a merged branch needs one more GitHub request, and two more when the branch has moved.
- After a squash or rebase, GitHub also lists the old commits in the new pull request, and they can cause conflicts.
- Ended on 2027-01-02: a push alone did not move the task. It now moves back to In progress, see the [design](superpowers/specs/2027-01-02-reopen-after-merge-design.md).
- Not checked on the real GitHub, and not reviewed independently.

## Step 5: Discord and Slack notifications (2026-12-24)

Owners and Admins can connect one Discord and one Slack incoming webhook under Settings, Notifications. The [plan](superpowers/plans/2026-12-24-phase-10-step-5-notifications.md) lists the decisions.

### Behavior covered

- Only the exact webhook URL formats of `discord.com` and `hooks.slack.com` are accepted. Redirects are not followed. The URL is stored encrypted and never returned or logged.
- Every event starts off. Merged, conflict and failed CI can be selected, and each event is sent once per channel.
- Messages are stored in the transaction of the event and sent after it commits, so a failing chat provider does not undo or fail a merge.
- Retries are limited and respect `Retry-After`. A denied or removed webhook turns its channel off, and Settings explains why.
- Names in messages are escaped and cannot mention people or channels.

### Limits

- There is no background worker. A waiting retry is sent only during a later webhook delivery or merge request.
- A conflict is noticed only when someone opens the merge view.
- Failed CI needs the `check_suite` event of the GitHub App. CI that reports only commit statuses sends no message.
- Sending happens inside the request that caused it, so a slow chat provider can delay that response by up to about three seconds.

### Differences from the design

- The migration is `00015_notifications.sql`, because 00013 and 00014 were already used.
- One request sends up to four waiting messages instead of two, so that both channels can receive two events.

## Checks for steps 4 and 5

All checks used fake providers and disposable databases. Nothing was sent to GitHub, Discord or Slack.

| Check | Result |
| --- | --- |
| `go test ./...`, `go vet ./...` (also with the `integration` tag), `go build ./cmd/api`, `sqlc diff` | Pass |
| `go test -race ./...` | Pass in the `golang:1.27.5-bookworm` container. It covers unit tests, not the integration suites |
| `tests/foundation-smoke.ps1` | Pass on ports 3190, 8190 and 5493, including the new `BRANCH_DELETION` and `NOTIFICATION` suites |
| Frontend `lint`, `typecheck`, `test`, `build` | Pass, 246 tests |
| OpenAPI `validate`, `check-types` and contract tests | Pass |
| `tests/domain-e2e.ps1` | Pass, 51 of 51 documented operations, including deletion and notification settings in Chrome |
| Layout of the new dialog and settings | Pass at 1280, 390 and 360 pixels, in English and Thai, light and dark |
| Motion of the new dialogs | Pass. With reduced motion only opacity and colors change |
| `tests/auth-visual.mjs` | Pass |

### Independent review of steps 4 and 5

A separate read-only reviewer agent inspected the code of steps 4 and 5 on 2026-12-24 and checked the fixes afterwards. It ran no tests and did not cover the merge code of step 1 as a whole. It found no critical or high defect, and three medium ones, all fixed with regression tests:

- Removing a channel during a merge or a webhook delivery could undo the record of that event.
- Slow chat providers could make the webhook endpoint refuse further GitHub deliveries.
- A new URL for a channel that Refline had turned off left the channel off.

Five low findings were fixed too. The one about a repeated request that returns an outdated branch has no regression test. The sixth, about pull requests from a fork, is a documented limit of step 4.

### Open before production

- Subscribe the GitHub App to `Pull request` and `Check suite` events. An organization or account owner has to make this change on GitHub.
- Apply migrations 00014 and 00015 before deploying the new backend. Without 00015, recording a merge fails.
- Delete one real branch, and send one real message to Discord and to Slack.
- The live App has write access to Administration, Actions, Checks and Commit statuses. This design needs only read access to Checks and Commit statuses, and does not use Actions. Consider reducing them.
- Step 1 was reviewed on 2026-12-23, but its fixes were not reviewed again. The merge code and permissions, and steps 2 and 3, were reviewed on 2026-12-26 ([result](#third-independent-review)).

## UI redesign verification (2026-12-28)

The redesign was tested in the working tree of `feat/ui-redesign`, with `d3f256b` as the baseline. The change covers the frontend and browser fixtures. The API contract, backend and migrations have no changes from this work. The checks used installed frontend dependencies with Node.js 24.22.3, and the domain fixture used Go 1.27.5.

| Check | Result |
| --- | --- |
| Focused Overview, branch state, Tasks and Workspace Hub tests | PASS, 174 tests after the review fixes |
| Frontend suite | PASS, 763 tests in 54 files after the review fixes |
| Frontend lint, typecheck and production build | PASS |
| `tests/auth-visual.mjs` | PASS in Chrome on a local fixture. It exercised 1280, 390 and 360 CSS pixels, keyboard interaction, light and dark themes, Thai and 200% CSS zoom. The branch drawing animated under the default motion preference and stayed still with reduced motion. At 360px and 200% zoom, the full-page error actions stayed visible. Narrow layouts used touch emulation. |
| `tests/domain-e2e.ps1` | PASS on the final build in 144.310 seconds, with disposable PostgreSQL and fake providers. It validated 143 exchanges and 54 of 54 OpenAPI operations, including branch checks, permissions and task interactions. |
| Tracked and untracked diff whitespace and visual fixture syntax | PASS |
| Separate Go unit, vet, build, Compose and foundation smoke checks | NOT APPLICABLE to the frontend change. The domain fixture built and exercised the real Go API. |

Real devices, a screen reader and a live GitHub account were outside the local fixture. The redesign has not been released.

An independent read-only reviewer inspected the redacted diff and found two important issues. The task endpoint reports aggregate CI, so ambiguous results now use a task-level label and the branch keeps its actual merge state. The Branch Map now indicates when its repository data is partial and lets the user load the next page. Regression tests cover both fixes. A minor finding remains for the collapsed sidebar in a short viewport, where tooltips are hidden and the controls retain their accessible names. The reviewer inspected the original diff, and Main verified the fixes.

## Overview mockup alignment (2026-12-28)

This pass starts from `9565a2c` and uses [`overview-board.html`](mockups/overview-board.html) as the visual reference. Overview now uses the mockup's summary and status bars, an unboxed Branch Map with dated grid lines, and the same layout for Needs attention and Recent activity. The shared sidebar and repository breadcrumb, workspace list, sign-in, board, and repository pages follow the reference's spacing and component styling. The application still loads its task, branch and activity content from the existing API, so the displayed text and dates depend on the active workspace and language.

| Check | Current result |
| --- | --- |
| Focused Overview, activity and workspace tests | PASS, 39 tests. The new regression test failed before compact activity entries were fixed to display failed outcomes. |
| Frontend suite | PASS, 764 tests in 54 files |
| Frontend lint, typecheck and production build | PASS |
| `tests/auth-visual.mjs` | PASS in Chrome. The test opened the mockup and compared the status bar height, map border, timeline visibility, map row height, scope control border and lower column count at 1280, 390 and 360 CSS pixels. It also exercised light and dark themes, English and Thai, keyboard and reduced motion, loading, empty, error and recovery states, and layout at 200% CSS zoom. Narrow layouts used touch emulation. |
| `tests/domain-e2e.ps1` | PASS on the final build in 145.738 seconds. The disposable full-stack fixture used PostgreSQL and fake providers and validated 143 exchanges and 54 of 54 OpenAPI operations. |
| Diff whitespace and browser fixture syntax | PASS |
| Separate Go unit, vet, build, Compose and foundation smoke checks | NOT APPLICABLE to this frontend change. The domain fixture compiled and exercised the Go API. |

One authorized read-only reviewer found that compact recent activity entries hid failed outcomes. The fix restores those outcome labels, and the reviewer confirmed the follow-up diff. Real devices, a screen reader and live providers were outside the local verification.
