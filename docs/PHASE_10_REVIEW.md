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
