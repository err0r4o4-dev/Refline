# Board Filters in the URL Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Subagents need the user's authorization. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A filtered board survives a reload and can be shared as a link, also with a person who must sign in first.

**Architecture:** One hook reads the filters from the URL and changes them with `history.replaceState`. The sign-in destination travels through `/login`, the OAuth state row and the callback. The API, the database and the frontend proxy each check it.

**Tech Stack:** Go, PostgreSQL, Goose, Next.js 16.5 App Router, TanStack Query, Vitest. No new dependency.

**Spec:** [design](../specs/2026-12-25-board-filters-in-url-design.md)

## Global Constraints

- Filter parameters are `q`, `status`, `priority` and `assignee` (Board only). `repository` and `task` keep their meaning.
- `q` has 1 to 160 Unicode characters after trimming and no NUL. IDs are lowercase UUID v7.
- A destination is `/workspaces`, or `/workspaces/{UUID v7}/board` or `/my-tasks` with those six parameters. It has at most 2,048 characters.
- A filter in the page URL that is invalid or repeated is ignored. The same in a sign-in destination rejects the whole destination.
- A filter change causes no server render and no `/me` request. It replaces the history entry.
- Never log a destination or put it in an error message.
- The task API and the visual layout do not change.
- Interface text exists in English and Thai.
- Git operations need the user's own instruction, so the tasks have no commit steps. Never read or edit `.env` files. Production changes need separate approval.

## Decisions

- **Selects do not flash.** Next.js updates `useSearchParams` in a transition, so the hook shows its own latest value until the URL changes.
- **Typing is saved on blur too.** The search draft enters the URL after 350 ms or when the box loses focus. A click on Clear filters or a link therefore leaves no pending update behind.
- **`repository` leaves the key of `WorkspaceHub`.** The first filter writes `repository` to the URL. With the current key, the next server render, for example after a language change, would remount the page and close the open task.
- **Go and TypeScript encode some characters differently**, such as `~` and `*`. Both accept either form and rebuild the path. The proxy sends its own rebuilt path.

## Review Focus

- A user selects a priority and a status quickly: both stay in the URL and on the screen. (Task 2)
- A user changes the language on a filtered board with an open task: the filters and the task stay. (Task 2)
- A user types and clicks Clear filters within 350 ms: the text does not return. (Task 2)
- A link contains an unrelated parameter, such as `utm_source`: the board opens, and sign-in returns to it without that parameter. (Task 3)
- An open task from `?task=` is moved to another repository, then the page is reloaded: the task's own repository is selected. (Task 2)

## Files

| File | Responsibility |
| --- | --- |
| `backend/migrations/00019_sign_in_destination.sql` | Allowed shapes of `oauth_states.return_path` |
| `backend/internal/auth/return_path.go` | Destination rules of the API |
| `backend/internal/auth/testdata/return_paths.json` | Test cases shared by Go and TypeScript |
| `frontend/src/lib/uuid.ts` | The UUID v7 pattern, moved from `auth-proxy.ts` |
| `frontend/src/features/tasks/task-filters.ts` | Read and write filter parameters, without React |
| `frontend/src/features/tasks/use-task-filters.ts` | Filters of the current page |
| `frontend/src/lib/return-path.ts` | Destination rules of the frontend |

---

### Task 1: The API accepts and stores a board destination

**Files:** Create the migration, `return_path.go`, `return_path_test.go` and `return_paths.json`. Modify `backend/internal/auth/security.go` (remove `returnPath`), `backend/internal/auth/security_test.go` (move `TestReturnPathAllowlist`), `backend/internal/database/phase03_integration_test.go`, `docs/openapi.yaml`.

**Produces:** `func returnPath(value string) (string, error)`, unchanged in signature. `return_paths.json` with the shape `{"valid":[{"input":"","output":""}],"invalid":[""]}`.

- [ ] **Step 1: Write the shared cases.** Use `W` = `/workspaces/019abc00-0000-7000-8000-000000000002` and `R` = `019abc00-0000-7000-8000-000000000003`, written out in the file. Outputs have their parameters in alphabetical order.

| Valid input | Output |
| --- | --- |
| `/workspaces` | same |
| `W/board`, `W/my-tasks` | same |
| `W/board?` | `W/board` |
| `W/board?task=R` | same |
| `W/board?status=todo&repository=R&q=login+page&priority=high&assignee=R` | `W/board?assignee=R&priority=high&q=login+page&repository=R&status=todo` |
| `W/my-tasks?q=%E0%B8%87%E0%B8%B2%E0%B8%99` | same |

Invalid: `//attacker.invalid`, `https://attacker.invalid`, `/\attacker.invalid`, `/%2f%2fattacker.invalid`, `/api/v1/auth/logout`, `/workspaces?next=https://attacker.invalid`, `/workspaces/`, `W/settings`, `W/board/`, `W/board/../settings`, `W/%62oard`, `W/board#x`, `W/board?q=a#x`, `W/board?next=x`, `W/board?status=todo&status=done`, `W/board?status=closed`, `W/board?priority=`, `W/board?q=+`, `W/board?q=%00`, `W/board?q=a%0`, `W/board?q=a\b`, `W/board?q=ง` (not encoded), `W/board?repository=1`, `W/my-tasks?assignee=R`, the workspace ID in uppercase, the workspace ID with version 4, `W/board` followed by a line feed, `W/board?q=` with 161 times `a`, and `W/board?q=` with 160 times `%F0%9F%98%80` and all other parameters, which exceeds the limit.

- [ ] **Step 2: Write the failing Go tests** in `return_path_test.go`:

```go
func TestReturnPathSharedCases(t *testing.T) // every valid input gives its output, and that output gives itself; every invalid input gives "" and an error
func TestReturnPathDefaults(t *testing.T)    // "" and "/" give "/workspaces"
func TestReturnPathRejectsInvalidUTF8(t *testing.T) // W/board?q=%FF
func TestReturnPathAcceptsBrowserEncoding(t *testing.T) // W/board?q=a*b%7Ec and W/board?q=a%2Ab~c give the same output
func TestReturnPathHidesInput(t *testing.T) // the error of W/board?q=secret%0 does not contain "secret"
```

Run in `backend`: `go test ./internal/auth -run ReturnPath`. Expected: FAIL, because board paths are rejected.

- [ ] **Step 3: Implement `returnPath`.** Reject more than 2,048 bytes before parsing and after rebuilding. Cut the value at the first `?`. Match the whole path, and match the raw query against this pattern, before `url.ParseQuery`:

```go
var returnQuery = regexp.MustCompile(`\A(?:[A-Za-z0-9*._~+&=-]|%[0-9A-Fa-f]{2})*\z`)
```

Check IDs with `middleware.ParseID`. If that import causes a cycle, use `uuid.Parse` with the same three conditions. Rebuild with `url.Values.Encode`. Always return the same fixed error. The tests of Step 2 pass.

- [ ] **Step 4: Write the failing integration test** in `phase03_integration_test.go`, after the `beginState` cases:
  - `service.Begin` with `W/board?q=%E0%B8%87%E0%B8%B2%E0%B8%99&status=todo` followed by the callback request redirects to exactly that path.
  - A direct insert into `oauth_states` fails with code `23514` for `https://attacker.invalid`, `//attacker.invalid`, `W/settings`, `W/board#x`, and `W/board?q=` with 2,048 times `a`.
  - With one pending board state and one pending `/workspaces` state, `DownTo(ctx, 18)` keeps only the second, and `Up` succeeds again.

- [ ] **Step 5: Write the migration.** The down part deletes the rows first.

```sql
-- +goose Up
-- A sign-in can return to a board or to My Tasks. The API also checks each parameter.
ALTER TABLE oauth_states DROP CONSTRAINT oauth_states_return_path_check;
ALTER TABLE oauth_states ADD CONSTRAINT oauth_states_return_path_check CHECK (
    return_path = '/workspaces' OR (length(return_path) <= 2048 AND return_path ~
    '^/workspaces/[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}/(board|my-tasks)(\?[A-Za-z0-9*._~+&=%-]*)?$'));

-- +goose Down
-- The old check allows only /workspaces. The affected people start their sign-in again.
DELETE FROM oauth_states WHERE return_path <> '/workspaces';
ALTER TABLE oauth_states DROP CONSTRAINT oauth_states_return_path_check;
ALTER TABLE oauth_states ADD CONSTRAINT oauth_states_return_path_check CHECK (return_path = '/workspaces');
```

- [ ] **Step 6: Update the contract.** In `docs/openapi.yaml`, set `maxLength` of `return_to` to 2048 and describe the allowed destinations. `frontend/src/lib/api-types.ts` changes only if its generator writes the description. Do not edit it by hand.

- [ ] **Step 7: Verify.** Run `go test ./...` and `go vet ./...` in `backend`, then `tests/foundation-smoke.ps1` (needs Docker). Expected: all pass, and the new cases are not skipped.

---

### Task 2: The URL holds the filters

**Files:** Create `uuid.ts`, `task-filters.ts`, `task-filters.test.ts`, `use-task-filters.ts` and `frontend/src/features/tasks/search-params.fixture.ts`. Modify `auth-proxy.ts` (import `uuidV7`), `tasks-panel.tsx`, `workspace-hub.tsx`, the section `page.tsx`, both message files, and the tests that render `TasksPanel` or `WorkspaceHub`.

**Produces:**

```ts
// uuid.ts
export const uuidV7:RegExp;
// task-filters.ts
export type TaskFilters={q:string;status:Status|'';priority:Priority|'';assignee:string};
export const noFilters:TaskFilters;
export function parseTaskFilters(params:URLSearchParams,mine:boolean):TaskFilters;
export function changeTaskFilters(search:string,change:Partial<TaskFilters>,repository:string,mine:boolean):string; // query without "?"
// use-task-filters.ts
export function useTaskFilters(mine:boolean):{filters:TaskFilters;change:(change:Partial<TaskFilters>,repository:string)=>void};
```

`TasksPanel` replaces the props `search` and `onSearch` with `filters:TaskFilters` and `onFilter:(change:Partial<TaskFilters>)=>void`.

- [ ] **Step 1: Write the failing unit tests** in `task-filters.test.ts`:
  - `q=%20login%20&status=todo&priority=high&assignee=<v7>` parses to `login`, `todo`, `high` and the ID. With `mine`, `assignee` is `''`.
  - Each of these gives `''` for that filter and keeps `priority=high`: `status=closed`, `status=todo&status=done`, `q=%20`, `q=a%00`, `q` with 161 characters, `assignee=1`.
  - 160 Thai characters parse, and so do 160 emoji. Count with `[...value].length`.
  - `changeTaskFilters('?task=t&utm=x&status=closed',{q:'งาน'},'r',false)` keeps `task` and `utm`, sets `q` and `repository=r`, and drops the invalid `status`.
  - `changeTaskFilters('?repository=r&task=t&q=a&status=todo',noFilters,'r',false)` has only `repository` and `task`.
  - An empty `repository` argument leaves the current parameter unchanged.

Run: `pnpm --dir frontend test task-filters`. Expected: FAIL, module not found. Implement the module until it passes.

- [ ] **Step 2: Add the test fixture.** `search-params.fixture.ts` exports `useSearchParams()`, which reads `window.location.search` and rerenders after `history.replaceState` and `popstate`, and `resetURL(path='/')`. Tests use it in `vi.mock('next/navigation', ...)` and call `resetURL` in `afterEach`.

- [ ] **Step 3: Write the failing hub tests** in `workspace-hub.test.tsx`:
  - `reads the filters from the link`: with `?q=First&status=todo&priority=low`, the first task request has all three, the search box shows `First` and the Filter button shows 2.
  - `writes two quick changes`: change Priority and Status without waiting. `window.location.search` has both and `repository`, both selects show the new value at once, and `history.length` is unchanged.
  - `writes a search once after typing`: three changes give one URL update and one request, as the current typing test expects.
  - `clears a search that is still being typed`: type, blur, click Clear filters, wait 400 ms. `q` is absent, the box is empty and `repository` stays.
  - `follows the URL`: `replaceState` to a URL without filters, as a sidebar click does. The box and the selects are empty.
  - `keeps the open task when the server renders the page again`: render `WorkspaceSection` without parameters, open a task, change a filter, then rerender it with the current parameters. The details stay open and the filter stays.
  - `uses a new repository from the page`: rerender with `repository=repo-2`. The next task request uses `repo-2`.
  - `shows an unknown assignee`: a valid ID that is not a member shows `Unknown member`, and the request has `assignee_id`.
  - `ignores an assignee on My Tasks`: the request has `assigned_to_me=true` and no `assignee_id`.
  - `keeps the repository of a moved task`: open `?task=task-1`, move it to another repository. The URL has the new `repository` and still has `task`.

Expected: FAIL.

- [ ] **Step 4: Implement `useTaskFilters`.** Read `window.location.search` when writing, because it is current even before React rerenders.

```ts
const current=useSearchParams().toString();
const [seen,setSeen]=useState(current);
const [local,setLocal]=useState<string|null>(null);
// Next.js reports the new URL in a transition. Until then the hook shows its own latest change.
if(seen!==current){setSeen(current);setLocal(null);}
const filters=parseTaskFilters(new URLSearchParams(local??current),mine);
```

`change` computes the next query, calls `setLocal(next)`, and calls `window.history.replaceState(null,'',...)` with the current path and the query. It does nothing if the query is unchanged.

- [ ] **Step 5: Use it in the hub.**
  - `WorkspaceHub` owns the hook and passes `filters` and `onFilter` to `TasksPanel`.
  - `onRepositoryChange` sets the chosen repository and calls `change({},id)`.
  - Remove the repository from the `key` in `page.tsx`. When the `initialRepository` prop changes on a mounted hub, set the chosen repository to it during render. On the first render nothing is chosen, so a linked task still decides the repository.
  - `TaskSearch` keeps a draft. It sends the trimmed draft after 350 ms and on blur if it differs from the URL value. When the URL value changes to something other than the trimmed draft, the draft takes that value. Unmounting cancels the timer.

- [ ] **Step 6: Use it in `TasksPanel`.** Remove its state for priority, status and assignee, and its debounce. Clear filters calls `onFilter(noFilters)`. When the assignee is set and not in the loaded members, add an option with `tasks.unknownMember`: `Unknown member` and `ไม่พบชื่อสมาชิก`. Update the props in `tasks-panel.test.tsx`, `merged-tasks.test.tsx` and `success-toasts.test.tsx`. Tests that change a filter need a wrapper that holds `filters`. Do not weaken their assertions.

- [ ] **Step 7: Verify.** Run `pnpm --dir frontend test`, `lint` and `typecheck`. Expected: all pass, including the existing polling tests.

---

### Task 3: Sign-in returns to the linked page

**Files:** Create `return-path.ts` and `return-path.test.ts`. Modify `frontend/src/lib/load-profile.ts`, `frontend/src/lib/auth-proxy.ts`, `frontend/src/app/login/page.tsx`, the section `page.tsx`, `frontend/src/components/request-error.tsx` and their tests.

**Consumes:** `return_paths.json` from Task 1, and `parseTaskFilters` and `uuidV7` from Task 2.

**Produces:**

```ts
export function returnPath(value:unknown):string|null;            // strict, for untrusted input
export function pageDestination(pathname:string,params:URLSearchParams):string|null; // drops unknown and invalid parameters
export function signInPath(destination:string|null,reauthorize?:boolean):string;     // /login, with return_to unless it is null or /workspaces
export function loadProfile(destination?:string|null):Promise<Profile|'limited'|undefined>;
```

- [ ] **Step 1: Write the failing tests** in `return-path.test.ts`:
  - All shared cases. Read the file with `readFileSync(new URL('../../../backend/internal/auth/testdata/return_paths.json',import.meta.url))`.
  - `returnPath` gives `null` for `undefined`, `''` and an array.
  - `pageDestination('W/board','utm_source=x&status=closed&q=login')` gives `W/board?q=login`. For `W/settings` it gives `null`.
  - The output of `pageDestination` always passes `returnPath`. Check 160 Thai characters with all other parameters, and `~*'()!`.
  - `signInPath` encodes the destination once: `new URL(result,'http://x').searchParams.get('return_to')` equals it.

Expected: FAIL. Implement the module with the raw query pattern of Task 1 and sorted parameters until it passes.

- [ ] **Step 2: Write the failing flow tests:**
  - `load-profile.test.ts`: no session and a 401 both redirect to `/login?return_to=...` when a destination is given, and to `/login` otherwise. 429 and 503 still do not redirect.
  - `login/page.test.tsx`: a valid `return_to` is the value of the hidden field, and a signed-in user is redirected to it. `https://attacker.invalid`, `//attacker.invalid` and an array give `/workspaces` in both places. The existing `error` and `reauthorize` cases keep the form.
  - `auth-proxy.test.ts`: the callback may redirect to `W/board?q=login`. It answers `/login?error=oauth_failed` for `W/settings`, `W/board?next=x` and `//attacker.invalid`. A login start still never redirects to a page of the app. A start request with a destination of 160 Thai characters, encoded by a form, stays under the 4,096 limit.
  - `request-error.test.tsx`: a 401 on `W/board?q=login` links to `/login?reauthorize=1&return_to=...`. On `/workspaces` it links to `/login?reauthorize=1`.

- [ ] **Step 3: Implement.**
  - The section page builds its destination with `pageDestination` before `loadProfile`. Its `searchParams` type becomes `Promise<Record<string,string|string[]|undefined>>`. A repeated parameter must reach `pageDestination` as repeated.
  - The proxy sends the result of `returnPath(location)` as `Location`, not the original value.
  - `RequestError` reads `window.location` only when it shows the sign-in link.
  - The other uses of `signInAgain` are on `/workspaces` and stay as they are.

- [ ] **Step 4: Verify.** Run `pnpm --dir frontend test`, `lint`, `typecheck` and `build`. Expected: all pass.

---

### Task 4: Whole flow, documents and review

**Files:** Modify `tests/domain-e2e.mjs`, `docs/PRD.md` (R06), `docs/DATABASE.md`, `docs/SECURITY.md`, `docs/PLANS.md` and `TODO.md`.

- [ ] **Step 1: Extend the full-stack test.** In `domain-e2e.mjs`, let `login(name,destination)` send `return_to` and expect it as the callback location. After the workspace exists, sign the owner in again with a filtered board destination in a new `browser()`. Run `tests/domain-e2e.ps1` (needs Docker, Chrome and a built frontend). Expected: PASS.

- [ ] **Step 2: Check in Chrome** on a production build with the local fixture and a fake GitHub, at 360, 390 and 1280 pixels:
  - Reload and a copied link restore every filter on Board and My Tasks, with Thai search text.
  - A filter change causes no page or `/me` request in the network log, and the select does not flash.
  - Back leaves the board, and Forward restores the filters.
  - A click on Board in the sidebar clears the filters.
  - A language change keeps the filters and the open task.
  - Sign-in from a filtered link and from a `?task=` link returns to that page.
  - A person without access sees no workspace data.
  - The filters work with the keyboard only, and focus stays on the changed control.

- [ ] **Step 3: Update the documents.** SECURITY states the allowed destinations and that search text is visible in URLs. DATABASE describes migration 00019. PLANS gives the release order: migration, API, frontend, and the reverse for undo. TODO records only verified work.

- [ ] **Step 4: Run all quality gates** in [AGENTS.md](../../../AGENTS.md#quality-gates) and read the full diff. Report each check that could not run.

- [ ] **Step 5: Independent review.** Ask the user to authorize a read-only reviewer for the sign-in change. Give it the spec, the diff and the test results, without secrets. Verify and fix its findings. Until then, report the review as not done and do not release.
