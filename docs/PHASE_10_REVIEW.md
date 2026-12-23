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
