# API Latency Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans or superpowers:subagent-driven-development to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make workspace lists stop waiting for repeated GitHub checks, and refresh task lists every 30 seconds.

**Architecture:** All list access checks go through one new function, `installedRemotes`, which first becomes parallel and then gains a 60-second in-memory cache tied to `membership_epoch`. Single resources and changes keep their live checks. The frontend adds link feedback and a pausable refresh timer.

**Tech Stack:** Go, Chi, pgx, sqlc, Next.js 16, TanStack Query 5, Vitest. No new dependency.

**Spec:** [design](../specs/2026-12-24-api-latency-design.md)

## Global Constraints

- Remembered access lasts at most 60 seconds from the start of the check, per server instance, with at most 8,192 entries.
- Only confirmed access is remembered. The cache is never used for a mutation, a single resource, the remote branch list, the merge view, or a workspace that GitHub does not manage.
- No database connection is held while waiting for GitHub or for a lock.
- No migration, new environment variable, new dependency or OpenAPI change. `reconcileActor` logic stays the same.
- Task lists refresh every 30 seconds and pause after 5 idle minutes. Data older than 10 seconds refreshes on return.
- Interface text exists in Thai and English. Motion follows the existing tokens and supports reduced motion.
- Existing tests are not weakened. If one fails because it expects a live list check, stop and report it.
- No Git operation without the user's instruction, so commit steps are left out.

## Before starting

- [ ] Confirm with the user that the other work on `feature/branch-deletion` is finished, and which branch to use.
- [ ] Run `git status --short`. Do not edit a file that has someone else's uncommitted changes.
- [ ] Ask the user to record request times for Overview and Board in the browser network panel, once after 2 idle minutes and once again within 60 seconds. This is the production baseline.

## Review Focus

- A webhook arrives while GitHub is being read: the older answer is never reused (Task 3).
- Access is revoked while a list is remembered: lists may still answer, every change is refused (Task 4).
- One of several repositories in a legacy workspace is not remembered: all are checked again (Task 2).
- The user selects a card, opens a dialog or drags when the timer fires: nothing moves (Task 7).
- The session ends while Board stays open: the timer stops after the 401 (Task 7).

## Files

| File | Responsibility |
| --- | --- |
| `backend/internal/repository/access_cache.go` (new) | Remembered read access and its expiry rules |
| `backend/internal/repository/service.go` | `installedRemotes`, `Proofs`, `List`, `LookupInstallation` |
| `backend/internal/activity/activity.go` | One access check per activity page |
| `backend/internal/database/access_cache_integration_test.go` (new) | Behavior through the real routes and PostgreSQL |
| `frontend/src/components/link-pending.tsx` (new) | Spinner for a link that is loading |
| `frontend/src/lib/use-active.ts` (new) | Whether the user was active in the last 5 minutes |
| `frontend/src/features/tasks/tasks-panel.tsx` | Refresh timer and its pause rules |

---

## Step 1: Fewer GitHub rounds

### Task 1: Parallel, single access checks

**Files:** Modify `backend/internal/repository/service.go`, `backend/internal/activity/activity.go`. Test `backend/internal/repository/service_test.go`, new `backend/internal/database/access_cache_integration_test.go`. Modify `github_concurrency_integration_test.go` (fixture only) and `tests/foundation-smoke.ps1`.

**Produces:**

```go
// installedRemotes returns the given repositories that the actor can access through their stored installation.
// failed holds the reason when an installation could not be checked. The other results are still valid.
func (s *Service) installedRemotes(ctx context.Context, actor, workspace uuid.UUID, rows []sqlc.ListRepositoriesByIDRow) (remotes map[uuid.UUID]Remote, failed, err error)

// ReadableActivity checks repository events and branch events of one activity page.
func (s *Service) ReadableActivity(ctx context.Context, actor, workspace uuid.UUID, repositories, branchRepositories []uuid.UUID) (readable, branchReadable map[uuid.UUID]bool, err error)
```

`Proofs` keeps its signature. `activity.Access` contains only `ReadableActivity`.

- [ ] **Step 1: Write the failing unit tests** in `service_test.go`. Add a provider whose `Installations` and `InstallationRepositories` both call `meet()`, with configurable installation IDs and scan error.
  - `TestLookupInstallationReadsInParallel`: list `[11]`, scan returns repository 101; expect no error. Today `meet()` times out.
  - `TestLookupInstallationIgnoresUnlistedScan`: list `[12]`, scan of 11 returns repository 101, then in a second case fails with `apperr.ProviderUnavailable`; expect `apperr.ErrNotFound` in both cases.
  - `TestLookupInstallationReportsListFailure`: the list fails with `apperr.ProviderUnavailable` and the scan succeeds; expect `apperr.ProviderUnavailable`.
- [ ] **Step 2: Run** `go test ./internal/repository -run TestLookupInstallation -v` in `backend`. Expect the parallel test to fail.
- [ ] **Step 3: Make `LookupInstallation` parallel.** Run the list and `scanInstallation` together. Decide in this order: list error, installation not listed (`ErrNotFound`), repository found, scan error, `ErrNotFound`. Cancel the scan when the list fails.
- [ ] **Step 4: Run the package tests.** Expect PASS, including the unchanged call counts in `lookup_memo_test.go`.
- [ ] **Step 5: Write the failing integration test.** Register `activity.NewService` in `newObservedFixture`. Add `ACCESS_ROUNDS` to `$githubSuites`. In `TestListsReadAccessOnceDisposable` (`REFLINE_GITHUB_ACCESS_ROUNDS_TEST_DATABASE_URL`, TTL one hour), create a managed workspace, a task, and one `branch` activity row, and request the workspace once so that membership is fresh. Then expect for each of `tasks`, `repositories` and `activity`: status 200, `observed.calls` increased by exactly 2, and `github.looked` unchanged. In a workspace that GitHub does not manage, expect `repositories` to still increase `github.looked` by 1.
- [ ] **Step 6: Run the suite** (command below). Expect failure for `repositories` (3 calls) and `activity` (4 calls).
- [ ] **Step 7: Implement `installedRemotes`** by moving the GitHub part of `Proofs` into it. Read the token, then run the list and one scan per stored installation together, with the existing `parallel` limit for scans. Ignore results and errors of installations that are not listed. An `auth.ErrGitHubAuthorization` from a listed scan is returned as `err`, as today. `Proofs` keeps the row query, the `allowInactive` filter and the mapping to `Proof`.
- [ ] **Step 8: Change `repository.List`.** For a managed workspace, build items from `installedRemotes`, return `failed` as an error, and afterwards read the rows again and drop repositories whose installation or state changed. Other workspaces keep `readable`.
- [ ] **Step 9: Implement `ReadableActivity`.** Managed: one `ReadableBranchRepositories` call with the distinct IDs of both lists, returned as both results. Otherwise: run `Readable` and `ReadableBranchRepositories` in parallel. No IDs means no GitHub call. Use it in `activity.List` and keep the role and branch rechecks after it.
- [ ] **Step 10: Run** `go test ./...`, `go vet ./...` and the integration suites. Expect PASS.

**Integration command.** `pwsh tests/foundation-smoke.ps1` creates every disposable database and runs all suites. For one suite during development, start a disposable `postgres:18.7` container on `127.0.0.1`, create a fresh `refline_test_github_*` database, set the suite's variable and `REFLINE_TEST_DATABASE_PORT`, then run `go test -tags=integration ./internal/database -run <Test> -count=1 -v`. A suite that reports SKIP has not passed.

### Task 2: Measure and review step 1

- [ ] **Step 1: Add `TestOverviewAccessTimingDisposable`** (`ACCESS_TIMING` suite). With 100 ms per GitHub call, request `workspaces`, the workspace, `repositories`, `tasks`, `tasks?assigned_to_me=true` and `activity` in parallel with membership already fresh. Log the elapsed time and the call count. Assert at most 8 calls. This is a subset of the Overview requests in the audit, so also run it on the code before Task 1 and record both results.
- [ ] **Step 2: Independent review of step 1**, if the user has authorized a reviewer. Ask specifically whether removing `GET /repos/{owner}/{repo}` from the managed repository list weakens any check.
- [ ] **Step 3: Report** the results. Release only when the user instructs it, then ask for the same browser measurements as the baseline.

## Step 2: Remember read access

### Task 3: Access cache

**Files:** Create `backend/internal/repository/access_cache.go` and `access_cache_test.go`. Modify `service.go`, `github_membership.go`.

**Produces:**

```go
type accessRef struct{ installation, repository int64 }

func newAccessCache(ttl time.Duration) *accessCache
// get succeeds only when every wanted repository has a current entry.
func (c *accessCache) get(actor, workspace uuid.UUID, epoch int64, wanted []accessRef) (map[accessRef]Remote, bool)
func (c *accessCache) generation(workspace uuid.UUID) uint64
func (c *accessCache) put(actor, workspace uuid.UUID, generation uint64, epoch int64, started time.Time, found map[accessRef]Remote)
func (c *accessCache) forgetWorkspace(workspace uuid.UUID)
func (c *accessCache) clock() time.Time
```

- [ ] **Step 1: Write the failing unit tests** with an injected clock.
  - `TestAccessCacheReuse`: an entry stored at `t0` is returned at 59 s and not at 60 s.
  - `TestAccessCacheKeys`: a different user, workspace, installation, repository or epoch each misses.
  - `TestAccessCacheNeedsEveryRepository`: one missing repository of two is a miss.
  - `TestAccessCacheIgnoresOlderGeneration`: `forgetWorkspace` between `generation` and `put` leaves nothing stored.
  - `TestAccessCacheForgetsOneWorkspace`: the other workspace stays.
  - `TestAccessCacheDisabled`: TTL 0 never stores.
  - `TestAccessCacheIsBounded`: 8,193 entries never leave more than 8,192.
- [ ] **Step 2: Run** `go test ./internal/repository -run TestAccessCache -v`. Expect a compile failure.
- [ ] **Step 3: Implement the cache.** Follow `freshness` in `reconcile_cache.go` for the mutex, generations and eviction. Eviction may drop valid entries, because an extra check is always safe.
- [ ] **Step 4: Connect it to the service.** Add `access *accessCache` and `reads keylock.Lock`. `NewService` and `SetReconcileTTL` create both caches with the same TTL. Add `func (s *Service) forgetWorkspace(workspace uuid.UUID)`, which clears both caches, and use it at the two `s.fresh.forgetWorkspace` calls in `github_membership.go`.
- [ ] **Step 5: Use it in `installedRemotes`**, in this order:
  1. Read the epoch with `GetRosterState`. No row means that GitHub does not manage the workspace: check live, without cache or lock.
  2. Read the user's token.
  3. Try `get`.
  4. On a miss, take `s.reads` for the user. Then take `clock()` and `generation`, read the epoch again and try `get` again.
  5. Read GitHub and call `put` with the epoch from item 4 and the confirmed repositories, even when `failed` is set. An epoch read after GitHub must never be stored, because it could make an older answer look current.
- [ ] **Step 6: Run** `go test -race ./internal/repository`. Expect PASS. If the race detector cannot run on Windows, run it in the `golang` container that matches `go.mod`.

### Task 4: Prove the limits through the API

**Files:** `backend/internal/database/access_cache_integration_test.go`, `tests/foundation-smoke.ps1`.

Each test needs its own suite name in `$githubSuites`. All use a TTL of one hour, so that only the tested event can end the reuse.

- [ ] **Step 1: `TestRememberedListsSkipGitHubDisposable`** (`ACCESS_REUSE`). After one `tasks` request, `tasks`, `repositories` and `activity` make 0 GitHub calls. Six parallel first `tasks` requests with a 50 ms delay make exactly 2 calls after membership is fresh. In a workspace that GitHub does not manage, a repeated `tasks` request makes 2 calls again.
- [ ] **Step 2: `TestRememberedAccessEndsDisposable`** (`ACCESS_END`). Start each case with a remembered list for `dev`, remove `dev` from repository 101 in the fake GitHub, and then:

  | Event | Expected `tasks` response |
  | --- | --- |
  | None | 200, no GitHub call |
  | `membership_epoch` increased by SQL | 404 |
  | `removed_at` set on the membership | 404 |
  | The `github_user_tokens` row of `dev` deleted | Same status and code as a live check without a token |

  Also check that a list of the owner makes GitHub calls again after a repository change through `changeWorkspace`.
- [ ] **Step 3: `TestWebhookDuringAccessCheckDisposable`** (`ACCESS_RACE`). With membership fresh, use `observed.before` to increase the epoch once during the first access check. The next `tasks` request must call GitHub again.
- [ ] **Step 4: `TestRefusalIsNotRememberedDisposable`** (`ACCESS_REFUSAL`). Make the scan fail once with `apperr.ProviderUnavailable`; the next request must call GitHub and return 200. Separately, a repository without access is checked on every request.
- [ ] **Step 5: `TestRememberedAccessNeverAllowsChangesDisposable`** (`ACCESS_MUTATION`). Build on `newMergeFixture` with `SetReconcileTTL(time.Hour)`. Create a branch with an open pull request, fill the cache with `creation.ListTask`, then remove the member's GitHub access. Expect errors and no provider write from task create, update and archive, branch create, and merge. Do the same for branch delete on a merged branch, and for an invitation by an owner without GitHub admin access. `tasks/:id` must be refused too.
- [ ] **Step 6: Run all suites and `go test ./...`.** Expect PASS and no SKIP in the smoke run. Then break the epoch comparison in `get` temporarily, confirm that `ACCESS_END` fails, and restore it.

### Task 5: Documentation, measurement and review

**Files:** `docs/SECURITY.md`, `docs/ARCHITECTURE.md`, `docs/AUDIT_2026-12-23.md`, `docs/PLANS.md`, `TODO.md`.

- [ ] **Step 1: Update `SECURITY.md`.** Replace the rule that starts with "Validate effective GitHub access when reading private repository-scoped information" with the text in the spec section "Security documentation". Keep its sentence about the least-privileged credential.
- [ ] **Step 2: Update `ARCHITECTURE.md`** with a short paragraph: which lists reuse access, for how long, and what ends it.
- [ ] **Step 3: Repeat the timing test** with remembered access. Expect 0 GitHub calls and less than 0.1 s. Add the before and after values to the audit and say which requests were measured.
- [ ] **Step 4: Add the work to `PLANS.md` and `TODO.md`**, marking only verified items.
- [ ] **Step 5: Run** the backend quality gates, `pwsh tests/foundation-smoke.ps1`, `pwsh tests/domain-e2e.ps1` and `git diff --check`.
- [ ] **Step 6: Independent review of step 2**, with the user's authorization. It is required before merging. The reviewer gets the spec, the diff and the test output, and checks every caller of `installedRemotes`: only `Proofs` and `List` are allowed.

## Step 3: Navigation feedback and task refresh

Do not release Task 7 before step 2.

### Task 6: Feedback for links

**Files:** Create `frontend/src/components/link-pending.tsx`. Modify `workspace-nav.tsx`, `workspace-cards.tsx`, `frontend/src/app/globals.css`. Test `workspace-hub.test.tsx`, new `link-pending.test.tsx`.

**Produces:** `LinkPending(): ReactNode`, rendered inside a `next/link`.

- [ ] **Step 1: Write the failing tests.** With `useLinkStatus` mocked from `next/link`, `LinkPending` always renders one `aria-hidden` element and sets `data-pending` only while pending. In the narrow-screen menu, selecting another section keeps the menu open, and selecting the current section closes it.
- [ ] **Step 2: Implement `LinkPending`** with the existing `button-spinner` style. Its space is always reserved. It fades in with `opacity` over 150 ms after a 100 ms delay. Reduced motion follows the existing spinner rule.
- [ ] **Step 3: Use it** in the sidebar section links and in the **Open workspace** link. In `WorkspaceNav`, call `onNavigate` for a section link only when it is the current section. The brand link keeps closing the menu.
- [ ] **Step 4: Run** `pnpm --dir frontend test`. Expect PASS.

### Task 7: Task refresh

**Files:** Create `frontend/src/lib/use-active.ts` and `use-active.test.ts`. Modify `frontend/src/lib/use-pages.ts`, `frontend/src/features/tasks/tasks-panel.tsx`. Test `tasks-panel.test.tsx`.

**Produces:**

```ts
export function useActive(idleAfter=300_000):boolean;
export function usePages<T>(queryKey:readonly unknown[],path:string,enabled=true,refresh:number|false=false)
```

- [ ] **Step 1: Write the failing `useActive` tests** with fake timers: true at first, false after 300,000 ms without input, true again after `pointermove`, `pointerdown`, `keydown`, `touchstart` or `scroll`, and no listeners after unmount.
- [ ] **Step 2: Implement `useActive`** with passive, capturing window listeners. Input while active only restarts the timer and must not render the component again.
- [ ] **Step 3: Write the failing panel tests** with fake timers, counting task list requests:
  - one more request after 30 s, on Board and on My Tasks;
  - none while `document.visibilityState` is `hidden`, a dialog is open, a card is dragged, a change is being saved, the user is idle, or two pages are loaded;
  - becoming active refreshes once when the list is older than 10 s, and not when it is newer;
  - a 500 response keeps the cards and shows the error, and the next success clears it;
  - no request after a 401 response;
  - the open task and the focused element stay the same after a refresh.
- [ ] **Step 4: Implement the timer.** `usePages` passes a `refetchInterval` function that returns `refresh`, or `false` after a 401 or when more than one page is loaded. `TasksPanel` passes `30_000`, or `false` while `dragged`, `dialogOpen`, `!active`, or a save, move or archive is pending. On the change from idle to active, refetch if `dataUpdatedAt` is older than 10 s and no other pause rule applies. Hidden tabs and the return to a tab use the TanStack Query defaults.
- [ ] **Step 5: Run** `pnpm --dir frontend lint`, `typecheck`, `test` and `build`. Expect PASS.

### Task 8: Browser check and release preparation

- [ ] **Step 1: Check in a real browser** against the local domain fixture at 360, 390 and 1280 pixels, in both themes, with keyboard only and with reduced motion. With a slowed `/me` response, the sidebar stays visible and the selected link shows the spinner. A task changed in a second session appears within 30 seconds. Scroll position and focus stay the same.
- [ ] **Step 2: Run** `pwsh tests/domain-e2e.ps1`.
- [ ] **Step 3: Compare the cost estimate** in the spec with the current Vercel and Neon limits and usage. The user provides the usage or authorizes access to it.
- [ ] **Step 4: Report** changed files, results, open items and checks that did not run. After a release that the user has instructed, ask for the browser measurements again and compare them with the baseline.

## Undoing a step

Each step can be reverted alone, except that Task 7 must be reverted before or together with step 2. Step 2 can also be turned off by passing 0 to `newAccessCache` in `NewService`. There is no data to migrate back.
