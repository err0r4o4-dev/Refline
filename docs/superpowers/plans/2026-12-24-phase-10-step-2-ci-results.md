# Phase 10 Step 2: CI Results Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The merge dialog shows the CI result of an open pull request, so a member knows before merging whether checks passed, failed or are still running.

**Architecture:** The GitHub adapter reads check runs and commit statuses for the head SHA and reduces them to one state plus a list. `MergeService.View` loads this next to the methods and changes, and a failed CI read never fails the view. The dialog shows the result and warns without disabling the merge.

**Tech Stack:** Go, go-github v93, Next.js, TanStack Query, Vitest, OpenAPI.

**Spec:** `docs/superpowers/specs/2026-12-23-merge-through-pull-requests-design.md`, section "Step 2 — CI results". Requirement R14 in `docs/PRD.md`.

## Global Constraints

- No migration, no stored CI state and no new dependency. A branch card in the task detail panel shows CI only after its merge (added 2026-12-24). Cards of unmerged branches make no extra GitHub calls.
- Webhook events, including `check_suite`, belong to steps 3 and 5. Do not add them here.
- Use the acting user's token. Anyone who can open the merge view can see its CI result.
- A failed or running result warns and never disables the merge button. GitHub branch protection still decides, through the existing `merge_blocked` error.
- Never show an unreadable, incomplete or unknown result as passed.
- Return only names, states and `https` links. Never log or return provider error text.
- Keep the 11-second handler timeout. Give the CI read its own 4-second limit.
- Add text in both `en.ts` and `th.ts`. Follow the existing motion tokens and support reduced motion.
- Do not run git index, history or branch operations unless the user instructs it. This plan has no commit steps for that reason.
- Use only fake providers and disposable databases.

## Review Focus

- The App lacks the new permissions: the merge still works, and the dialog leads to the approval page. (Tasks 1, 2 and 4)
- A repository without CI: show "no checks", not "running". GitHub reports the combined status as `pending` when there are no statuses, so read the individual statuses and ignore the combined state. (Task 1)
- More than 100 checks: never report passed from a partial list. (Task 1)
- A new commit is pushed while the dialog is open: never show the previous commit's CI result for the new head. (Task 4)
- CI is running: the user can refresh the result without closing the dialog. (Task 4)

## Prerequisite for live use

The owner of the `reflines` App adds **Checks: Read-only** and **Commit statuses: Read-only**, and each installation owner accepts the request. Tasks 1 to 5 do not depend on this. Until then, the dialog can show `unavailable`.

## File Structure

| File | Change |
| --- | --- |
| `backend/internal/repository/pull_request.go` | `Checks` and `Check` types |
| `backend/internal/github/checks.go`, `checks_test.go` | New. Reads and combines both sources |
| `backend/internal/branch/merge.go`, `merge_read.go` | Provider method and `MergeView.Checks` |
| `backend/internal/database/phase10_merge_integration_test.go`, `domain_e2e_test.go` | Fake provider and view tests |
| `docs/openapi.yaml`, `frontend/src/lib/api-types.ts` | Contract and generated types |
| `frontend/src/features/branches/merge-dialog.tsx`, `merge-dialog.test.tsx` | Result, warning and refresh |
| `frontend/src/lib/i18n/messages/en.ts`, `th.ts`, `frontend/src/app/globals.css` | Text and styles |
| `tests/domain-e2e.mjs`, `tests/domain-browser.mjs` | Contract and browser coverage |

---

### Task 1: Read CI results from GitHub

**Files:**
- Create: `backend/internal/github/checks.go`, `backend/internal/github/checks_test.go`
- Modify: `backend/internal/repository/pull_request.go`

**Interfaces:**
- Produces:

```go
// Check is one check run or commit status. State is failed, running or passed.
type Check struct {
	Name  string  `json:"name"`
	State string  `json:"state"`
	URL   *string `json:"url"`
}

// Checks is the CI result of one commit. State is failed, running, passed, none or unavailable.
type Checks struct {
	State  string  `json:"state"`
	Denied bool    `json:"denied"` // GitHub refused a read, so the App may lack a permission.
	Total  int     `json:"total"`
	Items  []Check `json:"items"`
}

func (a *API) Checks(ctx context.Context, token, owner, repo, sha string) repository.Checks
```

`Checks` returns no error, because every failure is a result that the user sees.

Mapping of each item:

| Source value | Item state |
| --- | --- |
| Check run not `completed`; status `pending` | `running` |
| Conclusion `success`, `neutral` or `skipped`; status `success` | `passed` |
| Conclusion `failure`, `timed_out`, `cancelled`, `action_required`, `startup_failure` or `stale`; status `failure` or `error` | `failed` |
| Anything else | Left out of `Items`, and the read counts as incomplete |

Overall state, first match wins: any `failed` item, any `running` item, then `unavailable` if a read failed or was incomplete, then `none` without items, then `passed`. A read is also incomplete when its `total_count` is higher than the number of returned entries.

- [ ] **Step 1: Write failing tests** in `checks_test.go` with `apiFixture`, answering `/repos/acme/api/commits/{sha}/check-runs` and `/repos/acme/api/commits/{sha}/status`:

| Test case | Expected |
| --- | --- |
| One `success` run and one `failure` status | `failed`, total 2, the failed item first |
| One `in_progress` run and one `success` run | `running` |
| Runs with `success`, `neutral` and `skipped` | `passed` |
| No runs, and a status response with `"state":"pending","statuses":[]` | `none` |
| Check runs return 403, statuses are empty | `unavailable`, `Denied` true |
| Check runs return 403, one status `failure` | `failed`, `Denied` true |
| Check runs return 500, one status `success` | `unavailable`, `Denied` false |
| `total_count` 101 with 100 successful runs | `unavailable` |
| Unknown conclusion `new_value` | `unavailable` |
| `html_url` or `target_url` of `javascript:alert(1)` or `http://ci.test` | `URL` is nil |

- [ ] **Step 2: Run** `go test ./internal/github -run TestChecks` from `backend`. Expected: FAIL, `Checks` is undefined.
- [ ] **Step 3: Implement `Checks`.** Read `client.Checks.ListCheckRunsForRef` and `client.Repositories.GetCombinedStatus` concurrently, each with `PerPage: 100` and one page. Use `failure(err)` and `apperr.NoAccess` to set `Denied`. Sort items by failed, running, passed, then name. Limit names to 200 runes. `Items` is never nil.
- [ ] **Step 4: Run** `go test ./internal/github`. Expected: PASS.

### Task 2: Add the result to the merge view

**Files:**
- Modify: `backend/internal/branch/merge.go` (`PullRequestProvider`), `backend/internal/branch/merge_read.go` (`MergeView`, `View`)
- Test: `backend/internal/database/phase10_merge_integration_test.go`

**Interfaces:**
- Consumes: `repository.Checks` and `API.Checks` from Task 1
- Produces: `PullRequestProvider.Checks(ctx context.Context, token, owner, repo, sha string) repository.Checks` and `MergeView.Checks *repository.Checks` with the JSON name `checks`

`checks` is set only when `changes` is true, for an open pull request that targets the recorded base or, after a merge, for the merge commit. It is null in every other case, so polling for mergeability adds no CI calls.

- [ ] **Step 1: Write failing integration tests.** Give `fixturePullRequests` a `checks repository.Checks` field and record the SHA it was asked for.
  - An open pull request returns the fake result, and the requested SHA equals `view.HeadSHA`.
  - `changes=false`, no pull request, merged and retargeted return nil and make no CI call.
  - A CI read that blocks until its context ends still returns the view with the methods and changes.
  - `unavailable` and `failed` results do not stop `Merge` from succeeding.
- [ ] **Step 2: Run** `./tests/foundation-smoke.ps1` from the repository root in `pwsh`. Expected: FAIL on the new cases.
- [ ] **Step 3: Implement.** Add the read to the existing `sync.WaitGroup` in `View` with `context.WithTimeout(ctx, 4*time.Second)`.
- [ ] **Step 4: Run** `go test ./...`, `go vet ./...` and `./tests/foundation-smoke.ps1`. Expected: PASS.

### Task 3: Contract

**Files:**
- Modify: `docs/openapi.yaml`, `frontend/src/lib/api-types.ts` (generated), `tests/domain-e2e.mjs`, `backend/internal/database/domain_e2e_test.go`

**Interfaces:**
- Produces: schemas `MergeChecks` and `MergeCheck`, and the required, nullable property `MergeView.checks`

- [ ] **Step 1: Extend `tests/domain-e2e.mjs`.** After opening the pull request, assert `reviewed.checks.state === 'passed'`. Assert that `checks` is null with `?changes=false` and before the pull request exists. Set the fake result in `domain_e2e_test.go`.
- [ ] **Step 2: Update `docs/openapi.yaml`.** Use enums for both states, `maxItems: 200` for `items`, `maxLength: 200` for `name`, and a nullable `url` with the pattern `^https://`.
- [ ] **Step 3: Generate and check** with `npm --prefix tools/openapi run generate`, then `validate`, then `check-types`. Expected: PASS.
- [ ] **Step 4: Run** `./tests/domain-e2e.ps1` after a frontend build. Expected: PASS, with every documented operation exercised.

### Task 4: Show the result in the merge dialog

**Files:**
- Modify: `frontend/src/features/branches/merge-dialog.tsx`, `merge-dialog.test.tsx`, `frontend/src/lib/i18n/messages/en.ts`, `th.ts`, `frontend/src/app/globals.css`

**Interfaces:**
- Consumes: `MergeView.checks` from Task 3, and the existing `AppApproval` component in `merge-dialog.tsx`

| State | English | Thai |
| --- | --- | --- |
| `passed` | CI passed. | CI ผ่านแล้ว |
| `failed` | CI failed: {failed} of {total}. You can still merge. | CI ไม่ผ่าน {failed} จาก {total} รายการ แต่ยัง merge ได้ |
| `running` | CI is still running. You can wait or merge now. | CI ยังรันไม่เสร็จ รอก่อนหรือ merge เลยก็ได้ |
| `none` | This commit has no CI checks. | commit นี้ไม่มี CI |
| `unavailable` | Could not read the CI result. Check it on GitHub before merging. | อ่านผล CI ไม่ได้ กรุณาดูบน GitHub ก่อน merge |

- [ ] **Step 1: Write failing component tests:**
  - Each state shows its English text. The merge button stays enabled for all five when `mergeability` is `clean`.
  - `failed` lists the failed check by name with its link. Names are rendered as text, tested with `<b>lint</b>`.
  - A link that is not `https` is not rendered.
  - `unavailable` with `denied: true` shows **Open approval page on GitHub**. With `denied: false` it does not.
  - `running` reloads the full view every 10 seconds and shows the new result, without a button (changed 2026-12-24).
  - A `?changes=false` poll keeps the shown result when `head_sha` is unchanged. When `head_sha` changes, the previous result disappears and the full view is loaded.
  - No pull request, or a merged one, shows no CI section.
- [ ] **Step 2: Run** `pnpm --dir frontend test -- merge-dialog`. Expected: FAIL.
- [ ] **Step 3: Implement.** Put the section between the changes and the merge method. Use a `<details>` list like `Changes`, open only for `failed`. Show the state with an icon and text, not color alone. Keep `checks` together with `changes` where a poll merges its result into the cached view.
- [ ] **Step 4: Add micro-interactions:** hover, press and focus feedback on links and the summary, and the existing fade for the section. Under reduced motion, keep only opacity and color.
- [ ] **Step 5: Run** `pnpm --dir frontend test`, `lint`, `typecheck` and `build`. Expected: PASS.

### Task 5: Verification

- [ ] **Step 1:** Extend `tests/domain-browser.mjs` to show a failed result, and then merge anyway.
- [ ] **Step 2:** In a real browser with fake providers, check 360, 390 and 1280 pixels, Light and Dark, Thai and English, keyboard use and reduced motion. Record what was checked.
- [ ] **Step 3:** Run the commands in `.github/workflows/ci.yml` that work locally. Record actual results and anything not run.
- [ ] **Step 4:** Record evidence in `docs/PHASE_10_REVIEW.md`, and update `TODO.md` only for verified work.
- [ ] **Step 5:** With the user's approval, change the App permissions and confirm one passed, one failed and one running result on a live pull request.

## Not covered by this plan

CI logs, rerunning a job, CI on cards of unmerged branches, and CI failure notifications. Deploying to production needs separate approval.
