# Reopen After Merge Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. Subagents need the user's explicit permission.

**Goal:** A task in Merged or Done moves back to In progress by itself when its merged branch gets new commits.

**Architecture:** A signed `push` event marks the merge and the branch inside the delivery transaction. The existing settle step then moves the task in its own transaction, because it locks the workspace first. The existing `merge-checks` request finds pushes whose event was lost.

**Tech Stack:** Go, pgx, sqlc 1.31.1, Goose, PostgreSQL, Next.js, Vitest. No new dependency.

**Spec:** [New commits after a merge move the task back](../specs/2027-01-02-reopen-after-merge-design.md)

## Global Constraints

- No commit, push or branch change without the user's instruction. Each task ends with a diff review instead.
- Never edit generated code: `backend/internal/database/sqlc/`, `frontend/src/lib/api-types.ts`.
- The migration is additive and moves no task.
- Only tasks in `merged` or `done` move back. Tasks in `todo` and archived tasks do not.
- Each merge moves its task back at most once.
- The push handler makes no GitHub request and needs no token.
- Fallback: every 15 minutes, for 14 days after the merge, within the existing limit of five branches per request. Branches that are not merged go first.
- Lock order: a transaction that changes a task locks the workspace first. Its first step skips a locked branch, and it then locks all branches of the task before it reads the merges (changed after the review). A webhook transaction locks branches and never the workspace.
- UI text in English and Thai. Both themes, keyboard, reduced motion, and 360, 390 and 1280 pixels.

## Review Focus

1. An old push is delivered after the second merge: the task does not move (Task 2).
2. A person moves the task back to Done and someone pushes again: it stays in Done (Task 2).
3. GitHub deleted the branch on merge and someone pushes it again: the task moves (Task 2).
4. The second pull request was squashed on GitHub and its event was lost: the fallback records that merge instead of reopening the task (Task 3).
5. A branch with new commits is deleted: it no longer keeps the task out of Done (Task 1).

## File Structure

| File | Responsibility |
| --- | --- |
| `backend/migrations/00028_reopen_after_merge.sql` | Two columns |
| `backend/queries/settle.sql` | Marking, pending moves, due branches |
| `backend/queries/pull_request.sql` | Branches of a push, newest merge |
| `backend/internal/settle/service.go` | Moves the task back |
| `backend/internal/branch/push.go` (new) | `ApplyPush` and `NewWork` |
| `backend/internal/webhook/webhook.go` | Reads the push event |
| `backend/internal/settle/commits.go` | Fallback |
| `backend/internal/database/reopen_integration_test.go` (new) | Database tests of this feature |
| `frontend/src/features/branches/branch-state.ts` | The state **New commits** |

## Commands

- Generate queries: `docker run --rm -v "${PWD}/backend:/src" -w /src sqlc/sqlc:1.31.1 generate`
- All integration suites: `./tests/foundation-smoke.ps1` (needs a local Docker engine)
- One suite, with a fresh local database whose name starts with `refline_test_github_` in `REFLINE_GITHUB_REOPEN_TEST_DATABASE_URL`: `go test -tags=integration ./internal/database -run TestReopenDisposable -count=1 -v` in `backend`. A suite without its variable is skipped, which is not a pass.

---

### Task 1: Storage and the move

**Files:**
- Create: `backend/migrations/00028_reopen_after_merge.sql`, `backend/internal/database/reopen_integration_test.go`
- Modify: `backend/queries/settle.sql`, `backend/internal/settle/service.go`, `backend/internal/task/service.go:305-325`, `tests/foundation-smoke.ps1:59`

**Interfaces produced (sqlc):**
- `MarkNewWork(ctx, MarkNewWorkParams{WorkspaceID, BranchID uuid.UUID; Number int64}) (int64, error)`
- `ClearReopen(ctx, ClearReopenParams{WorkspaceID, TaskID uuid.UUID}) (int64, error)`
- `PendingMergeMoves` also returns tasks with a branch that has `reopen_pending`.

- [ ] **Step 1: Write the migration**

```sql
-- +goose Up
-- new_work_at is when Refline first learned of commits that were pushed after this merge. It is set once per merge.
ALTER TABLE pull_requests ADD COLUMN new_work_at timestamptz,
    ADD CONSTRAINT pull_requests_new_work_check CHECK (state = 'merged' OR new_work_at IS NULL);
-- The task of the branch has not been moved back yet.
ALTER TABLE branches ADD COLUMN reopen_pending boolean NOT NULL DEFAULT false;
CREATE INDEX branches_reopen_pending_idx ON branches(id) WHERE reopen_pending;

-- +goose Down
DROP INDEX branches_reopen_pending_idx;
ALTER TABLE branches DROP COLUMN reopen_pending;
ALTER TABLE pull_requests DROP CONSTRAINT pull_requests_new_work_check, DROP COLUMN new_work_at;
```

- [ ] **Step 2: Write the failing tests** in `TestReopenDisposable`

Build the fixture like `TestMergedStatusDisposable`: `mergedFixture`, a settle service `WithAppTokens(f.ci)` and the webhook handler `WithSettler`. Use the variable `REFLINE_GITHUB_REOPEN_TEST_DATABASE_URL` and add `'REOPEN'` to `$githubSuites`. Helper `mark(id)` calls `MarkNewWork` with the highest merged number of the branch and returns the row count.

| Subtest | Assertions |
| --- | --- |
| `moves a merged task back once` | After `merged`, `moves`, `mark`, `moves`: status `in_progress`, one `task.reopened` without an actor, no `task.started`. A second `mark` returns 0 |
| `moves a finished task back` | The same from `done` |
| `leaves To do and archived tasks alone` | Status unchanged, no activity, `reopen_pending` cleared |
| `CI of the first merge does not finish reopened work` | After `mark`, `moves` and `report(sha, "passed")`: still `in_progress` |
| `the next merge finishes the task` | A second `merged` and `moves`: `merged`. CI passed: `done`. A later `mark` returns 1 and moves it back again |
| `a sibling merge does not finish reopened work` | Two branches, one marked, the other merged afterwards: `in_progress` |
| `a deleted branch does not hold back the task` | Mark one of two branches, set its `deleted_at`, merge the other: `merged` |
| `a second merge before the move waits for its own CI` | Task in `done`, `mark`, then `merged` before `moves`: `merged`, not `done`. Its CI passed: `done` |
| `a deletion before the move changes nothing` | Task in `done`, `mark`, set `deleted_at`, `moves`: `done` |
| `migration can be rolled back and applied again` | `DownTo(27)`, then `Up`. Follow the same subtest in `branch_commits_integration_test.go` |

- [ ] **Step 3: Run the suite.** Expected: FAIL, because `MarkNewWork` does not exist.

- [ ] **Step 4: Write the queries** and generate

```sql
-- name: MarkNewWork :execrows
-- Records the first commits after the newest merge of a branch. Skips a locked branch like MarkBranchCommits.
WITH free AS (
    SELECT b.id FROM branches b WHERE b.workspace_id = sqlc.arg(workspace_id) AND b.id = sqlc.arg(branch_id)
    AND b.deleted_at IS NULL FOR UPDATE SKIP LOCKED
), marked AS (
    UPDATE pull_requests p SET new_work_at = now() FROM free
    WHERE p.branch_id = free.id AND p.number = sqlc.arg(number) AND p.state = 'merged' AND p.new_work_at IS NULL
    AND NOT EXISTS (SELECT 1 FROM pull_requests n WHERE n.branch_id = p.branch_id AND n.state = 'merged' AND n.number > p.number)
    RETURNING p.branch_id
)
UPDATE branches b SET reopen_pending = true, merged_at = NULL FROM marked WHERE b.id = marked.branch_id;
```

`merged_at` is cleared because `ListTaskMerges` would otherwise still count the branch as merged without a pull request.

- `ClearReopen :execrows` sets `reopen_pending = false` for the marked branches of one task.
- `PendingMergeMoves` keeps its workspace filter and `LIMIT 8` and adds the marked branches with `UNION`.
- `ListTaskMerges`: a merged pull request counts only if `p.new_work_at IS NULL OR b.deleted_at IS NOT NULL`. Add `new_work_at` to the lateral select.

- [ ] **Step 5: Implement the move**

- `settle.evaluate`: call `ClearReopen` next to `ClearMergeMoves`, before `ListTaskMerges`. If it cleared a row, and the branches are not all merged or `ClearMergeMoves` also cleared one, call `MoveBySystem(..., []string{"merged", "done"}, "in_progress")` before the existing move to `merged`. A second merge that arrived first then continues to Merged and waits for its own CI. Include the result in `moved`.
- `task.MoveBySystem`: keep the signature. Record `task.reopened` instead of `task.started` when the task leaves `merged` or `done` for `in_progress`. Read the old status before `row` is replaced.
- Update the package comment of `settle`.

- [ ] **Step 6: Run** the `REOPEN` suite and the `MERGED_STATUS` and `BRANCH_COMMITS` suites, then `go test ./...` and `go vet ./...`. Expected: PASS.

- [ ] **Step 7: Review the diff.** Only the files above and generated queries changed.

---

### Task 2: Push event

**Files:**
- Create: `backend/internal/branch/push.go`
- Modify: `backend/internal/webhook/webhook.go`, `backend/internal/webhook/webhook_test.go`, `backend/queries/pull_request.sql`, `backend/queries/settle.sql`, `backend/internal/database/reopen_integration_test.go`

**Interfaces:**
- Consumes: `MarkNewWork` from Task 1.
- Produces:

```go
package branch

// Push is a verified push of new commits to a branch.
type Push struct {
	Branch, Head string
	At           time.Time
}

func ApplyPush(ctx context.Context, q *sqlc.Queries, installation, repositoryID int64, push Push) error
```

- sqlc: `LockBranchesForPush :many`, `NewestMerge :one` (highest merged number of a branch), `ReopenMergedBranch :execrows`.

- [ ] **Step 1: Write the failing unit tests** in `webhook_test.go`

The handler there has a nil pool, so 202 proves that the event never reached the database. Helper `push(edit func(map[string]any)) string` builds a valid event: `ref` `refs/heads/feature/a`, `after` 40 times `a`, `deleted` false, `commits` `[{"distinct":true}]`, installation 1, repository 1 with `pushed_at` 1798848000.

| Case | Status |
| --- | --- |
| `refs/tags/v1`, `deleted: true`, no commits, only `distinct: false` | 202 |
| `pushed_at` null, missing, 0 or `"x"` | 202 |
| `after` is not a commit, installation missing, repository missing, branch name of 256 characters | 400 |

The existing case `unsupported event` sends `push` with `{}` and must still answer 202. Rename it to `push without a branch`.

Add `TestPushTime` for `pushTime(raw json.RawMessage) (time.Time, bool)`: `1798848000` and `"2027-01-02T00:00:00Z"` give their time in UTC. `null`, empty, `0`, `-1`, `"x"` and `{}` give false.

- [ ] **Step 2: Write the failing integration tests** in `TestReopenDisposable`

Helper `pushed(t, id, edit)` delivers a signed event for the branch with `pushed_at` one minute after the merge and a new `after`. Set `merged_at` of the stored merge to a fixed whole second.

| Subtest | Assertions |
| --- | --- |
| `a push after the merge moves the task back` | `in_progress` after the response, from `merged` and from `done` |
| `a repeated delivery changes nothing` | The same delivery ID twice: one `task.reopened` |
| `respects a person's move` | After reopening, set the task to `done`, push again: `done` |
| `a push from before the merge is ignored` | `pushed_at` one minute before, and equal to `merged_at`: no change |
| `a late push is ignored after the next merge` | Second merge at +10 minutes, push at +1 minute: no change |
| `the merged commit itself is ignored` | `after` equals the merged head: no change |
| `a branch that GitHub deleted and someone pushed again counts` | `created: true`, `before` all zeros: `in_progress` |
| `an open second pull request does not stop the move` | Open row with a higher number, task in `done`: `in_progress` |
| `ignores what does not belong to the branch` | Other installation, repository or branch name, unavailable repository, `deleted_at` set, archived task: `new_work_at` stays null |
| `a merge without a pull request` | `merged_at` set, no pull request: `in_progress`, `merged_at` null, `work_sha` equals `after` |
| `an unmerged branch is left to the comparison` | Task in `todo`: no change to task or branch |
| `an interrupted move is finished later` | Call `ApplyPush` in its own transaction, then `Moves`: `in_progress` |

- [ ] **Step 3: Run both.** Expected: FAIL.

- [ ] **Step 4: Implement the queries and `ApplyPush`**

- `LockBranchesForPush`: the joins and filters of `LockBranchesForPullRequest` without the creation time, plus a task that is not archived. `ORDER BY b.id FOR UPDATE OF b`.
- `ReopenMergedBranch`: for a branch with `merged_at`, set `merged_at = NULL`, `has_commits = true`, `work_sha` and `reopen_pending = true`.
- `ApplyPush`, for each branch: with a newest merge, skip it if `HeadSha == push.Head` or `push.At` is not after `MergedAt`, else call `MarkNewWork`. Without one, call `ReopenMergedBranch` if `push.At` is after `branches.merged_at`.

- [ ] **Step 5: Implement the event in `plan`**

Add `Ref`, `After`, `Deleted` and `Commits []struct{ Distinct bool }` to `payload`, and `PushedAt json.RawMessage` (`pushed_at`) to `remoteRepository`. Check in this order: not `refs/heads/`, deleted or no distinct commit gives `nil, nil`. Then an invalid installation, repository, commit or name gives an error. Then a time that cannot be read gives `nil, nil`. The existing settle call after `store` applies the move, so `receive` does not change.

- [ ] **Step 6: Run** the unit tests, the `REOPEN`, `PULL_REQUEST_EVENT` and `EPOCH_WEBHOOK` suites and `go vet ./...`. Expected: PASS.

- [ ] **Step 7: Review the diff.**

---

### Task 3: Fallback

**Files:**
- Modify: `backend/queries/settle.sql` (`DueCommitRepositories`, `ClaimDueBranches`), `backend/internal/settle/commits.go`, `backend/internal/branch/push.go`, `backend/internal/database/reopen_integration_test.go`, `backend/internal/database/branch_commits_integration_test.go`

**Interfaces:**
- Consumes: `MarkNewWork`, `NewestMerge`.
- Produces: in `settle.Branches` and on `*branch.MergeService`:

```go
// NewWork reports whether a branch has commits that were pushed after the merge with this number. It is false when
// GitHub knows a newer merge, which it records.
NewWork(ctx context.Context, actor, branch uuid.UUID, number int64) (bool, error)
```

- `ClaimDueBranchesRow.MergedNumber int64`, 0 for a branch without a merged pull request.

- [ ] **Step 1: Write the failing tests.** Use a second settle service `WithCommits(commits, f.service)` as in `TestBranchCommitsDisposable`. New commits come from `f.pulls.refs` and `f.pulls.compare`.

| Subtest | Assertions |
| --- | --- |
| `an open page finds a lost push` | `merge-checks` answers `changed: true`, status `in_progress` |
| `a branch at its merged commit is unchanged` | `changed: false` |
| `old commits of a squash do not count` | The base lacks the merged commits and the comparison with the merged head is empty: unchanged |
| `a missed second merge is recorded instead` | `f.pulls` has a newer squashed pull request: it is stored as merged, no `task.reopened` |
| `a branch that is gone or unreadable changes nothing` | `ProviderNotFound` and `ProviderUnavailable`: unchanged, `deleted_at` null |
| `reads a merged branch every 15 minutes for 14 days` | Not claimed at 14 minutes, claimed at 16. Not claimed for a merge 15 days old |
| `branches without a merge go first` | Five due branches without a merge and one merged: the merged one is not claimed |
| `a viewer cannot start the check` | 403, unchanged |
| `reads stop after the first new commit` | With `new_work_at` set, the branch is not claimed |

In `branch_commits_integration_test.go`, change one assertion on purpose: `new commits after such a merge open the branch again` now expects `in_progress` and one `task.reopened`. Keep all other assertions.

- [ ] **Step 2: Run.** Expected: FAIL.

- [ ] **Step 3: Extend both due queries with the same condition.** A branch without a merged pull request keeps its rule. Otherwise it is due if its newest merge has `new_work_at IS NULL`, `merged_at > now() - interval '14 days'`, and `commits_checked_at` is null or at least 15 minutes old. Order unmerged branches first, and repositories with a due unmerged branch first. Return `COALESCE(<newest merged number>, 0)::bigint AS merged_number`. Generate.

- [ ] **Step 4: Implement `NewWork`.** `load` the branch, and return false unless it is `ready`. Call `latest` and `adopt`, and return their error, because a missed squash would look like new commits. Read `NewestMerge` again and return false if its number differs. Then return whether `pushedSince(ctx, b, merge.HeadSha)` has changes. Treat `ProviderNotFound` as false.

- [ ] **Step 5: Call it from `observe`.** A claimed row with `MergedNumber > 0` goes to a new method `recheck` instead of `compare` and `apply`. It passes errors to `unanswered`. Without new work it calls `applyMerge`, which applies a merge that `NewWork` stored. With new work it runs `evaluate` with a first step that calls `MarkNewWork`.

- [ ] **Step 6: Change `start`.** For a row with `MergedAt` the task moves from `merged` or `done`, otherwise from `todo` as today. Pass the allowed statuses as a parameter.

- [ ] **Step 7: Run** the `REOPEN`, `BRANCH_COMMITS`, `MERGED_STATUS` and `BRANCH_DELETION` suites, `go test ./...` and `go vet ./...`. Expected: PASS.

- [ ] **Step 8: Review the diff.**

---

### Task 4: API field and interface

**Files:**
- Modify: `backend/internal/branch/creation.go` (`Operation`, `branchView`), `docs/openapi.yaml` (`Branch`, `checkMergedTasks`), `frontend/src/features/branches/branch-state.ts`, `frontend/src/features/overview/map-rows.ts`, `frontend/src/features/tasks/task-branch.tsx`, `frontend/src/features/activity/activity-feed.tsx`, `frontend/src/lib/i18n/messages/en.ts`, `frontend/src/lib/i18n/messages/th.ts`, `tests/auth-visual.mjs`
- Test: `reopen_integration_test.go`, `branch-state.test.ts`, `map-rows.test.ts`, `activity-feed.test.tsx`, and fixtures that the new required field breaks

**Interfaces produced:** `Branch.has_new_commits: boolean`, required. True when the current pull request is merged, has `new_work_at`, and the branch is not deleted.

- [ ] **Step 1: Write the failing tests**

Backend: `GET /branches/{id}` returns false after a merge, true after a push, false while a second pull request is open, and false after the second merge.

Frontend, with `const reopened=branch({pull_request:pull('merged'),has_new_commits:true})`:

```ts
expect(branchState(reopened,'failed')).toEqual({tone:'open',key:'branchState.newCommits'});
expect(branchGroup(reopened)).toBe('open');
expect(isMerged(reopened)).toBe(true); // The merge dialog and the deletion rules do not change.
const now=Date.parse('2026-12-21T00:00:00Z'),all={items:[],complete:false};
expect(awaitsGitHub(branch({pull_request:pull('merged')}),all,now)).toBe(true);
expect(awaitsGitHub(branch({pull_request:pull('merged')}),all,now+14*86_400_000)).toBe(false);
expect(awaitsGitHub(reopened,all,now)).toBe(false);
```

Also: `branchStateForTask` gives **New commits** when the task has several merged branches and failed CI. In the branch map, a reopened branch is open work and its line has `end: null`. The activity feed shows the text of `task.reopened`.

- [ ] **Step 2: Run** `pnpm --dir frontend test` and the `REOPEN` suite. Expected: FAIL.

- [ ] **Step 3: Implement the field and the contract.** Describe `has_new_commits` in `docs/openapi.yaml`, and add the check of merged branches to the description of `checkMergedTasks`. Run `npm --prefix tools/openapi run generate`, `validate` and `check-types`.

- [ ] **Step 4: Implement the interface**

- `branchState`, and `branchStateForTask` before its task rules, check `has_new_commits` first. `branchGroup` returns `open` for it.
- `awaitsGitHub(branch, repositories, now=Date.now())`: a merged branch counts for 14 days after `pull_request.merged_at`, unless it has new commits. Replace the old assertion that a merged branch never counts.
- `isOpenBranch` and `mapRows` treat a reopened branch as not merged. `TaskBranch` uses the shape `out` for it.

| Key | English | Thai |
| --- | --- | --- |
| `branchState.newCommits` | New commits | มี commit ใหม่ |
| `action.task.reopened` | moved a task back to In progress after new commits | ย้ายงานกลับไปยังกำลังดำเนินการหลังมี commit ใหม่ |

Use a fixed time or an older `merged_at` in component tests that count requests, because a recent merge now keeps the fallback request running.

- [ ] **Step 5: Run** `pnpm --dir frontend lint`, `typecheck`, `test` and `build`, the `REOPEN` suite and `node --test tools/openapi/*.test.mjs`. Expected: PASS.

- [ ] **Step 6: Check in a browser** the board card, task details, Branches, Overview and Activity of a reopened task: 360, 390 and 1280 pixels, both themes and languages, keyboard, reduced motion. Record what could not be checked.

- [ ] **Step 7: Review the diff.**

---

### Task 5: Documents and full verification

**Files:**
- Modify: `docs/PRD.md` (R13, R15, R18), `docs/ARCHITECTURE.md:129-138`, `docs/DATABASE.md`, `docs/SECURITY.md:73-94`, `docs/CLOUD_DEPLOYMENT.md:73`, `docs/PHASE_10_REVIEW.md:334`, `TODO.md`

- [ ] **Step 1: Update the documents**

- PRD: what moves a task back, once per merge, and the fallback limits.
- ARCHITECTURE: the event, the two columns, the fallback. Correct "Refline receives no event about a push" and "A branch with a merged pull request is not compared".
- SECURITY: a signed push event is enough to move a task back, because it describes the push completely. It never counts as a CI result or a merge.
- CLOUD_DEPLOYMENT: add `Push` to the subscribed events.
- PHASE_10_REVIEW: mark the old limit as ended and link the spec.
- TODO: list the migration, the App subscription and the live test as open.

- [ ] **Step 2: Run every gate in `AGENTS.md`**, then `sqlc/sqlc:1.31.1 diff`, `tests/foundation-smoke.ps1` and `tests/domain-e2e.ps1`. Expected: PASS. The domain scenario merges one branch twice, so a changed label or status there can be intended. Compare it with the spec before changing an assertion.

- [ ] **Step 3: Review the whole diff** for unrelated changes and secrets, and set the spec status to implemented only for what was verified.

## Release

Not part of this plan. Each step in the spec needs the user's explicit approval: migration, backend, frontend, the `Push` subscription, and a live test.
