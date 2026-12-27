# UI Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Subagents need the user's authorization. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every page and form of Refline has the "circles and branch map" look, without losing a function that exists today.

**Architecture:** The current components are restyled in place. New logic lives in small pure functions (branch state, join of tasks and branches, map rows, attention list), and the drawings are inline SVG that only render the result of these functions. Two requests are added: one branch list per workspace, and one merge view in the task details.

**Tech Stack:** Next.js 16.5 App Router, React 19, TanStack Query 5, Tailwind CSS 4 with `globals.css`, Vitest, React Testing Library. No new dependency.

**Spec:** [design](../specs/2026-12-28-ui-redesign-design.md), approved by the user on 2026-12-28. Layout reference: [mockup](../../mockups/overview-board.html). Read both before a task. The spec wins where they differ.

## Global Constraints

- Only `frontend/`, `tests/` and `docs/` change. No API endpoint, field, migration or dependency.
- No function of today disappears because the mockup does not draw it. No drawing shows a state that the API did not report.
- Orange is only the base branch. Colour is never the only sign: every state has text, and every drawing has `aria-hidden="true"`.
- No request per card or per row.
- Text contrast is at least 4.5:1. Control borders and drawings that carry meaning have 3:1, in both themes.
- Every new text exists in `en.ts` and `th.ts`. All texts of the current dialogs stay.
- Feedback takes 100 to 300 ms, enters with ease-out and leaves faster. With `prefers-reduced-motion`, movement stops, and colour and opacity stay. No `transition: all`.
- Targets are 44px on touch and narrow screens. Everything works at 360px, by keyboard and at 200% zoom.
- Existing tests change only where this plan names them. If another one fails, the change is wrong until its cause is understood.
- Dark values exist twice in `globals.css` (system preference and `data-theme='dark'`). Change both.
- Git operations need the user's own instruction, so the tasks have no commit steps. The work belongs on its own branch: ask the user to create it, or to allow it, before Task 1.
- Never read or edit `.env` files. Leave the VM deployment documents alone. Release needs separate approval.

## Decisions

The first two need the user's attention, because they add to the spec.

- **The base line needs a darker orange in Light.** The accent `#FF6B35` has only 2.67:1 on the canvas and 2.84:1 on a box, below the 3:1 of the spec. A new token `--main-line` is `#E65520` in Light (3.48:1 and 3.69:1) and equals the accent `#FF6B1A` in Dark (6.05:1). Buttons keep the accent.
- **A card shows only a branch that exists.** The spec says "newest branch that is not deleted". A creation that is pending, failed or unknown has no confirmed branch, so the card leaves it out, as the map does. The details and Branches show it.
- **Solid means confirmed by GitHub, dashed means planned or unconfirmed.** The mockup draws a solid line for a branch that is not created yet. The form draws it dashed.
- **A line that began before the 14 days has no connection to `main`.** It enters from the left edge, so it does not claim a wrong creation day.
- **Merged branches on the map** need a `merged_at` within the 14 days. Without a time they have no place on the axis and are left out.
- **CI of a task belongs to its newest merged branch, also when that branch is deleted.** Then no other branch takes the red colour. Needs attention still names the task.
- **The sidebar choice is a cookie** (`refline-sidebar=collapsed`), like the language. The server renders the right width at once, without an inline script. The proxy does not pass it to the API.
- **The details move out of `tasks-panel.tsx`** into their own file, because their new requests need a component that exists only while a task is open.
- **With no unmerged branch,** the bottom of the details holds Move to Done for a task in Merged, and nothing otherwise.

## Review Focus

- A task has two merged branches and its CI failed: only the newest is red, on the card, the map and Branches. (Tasks 3, 8)
- A branch is created while the clock of the computer is behind: its line stays inside the map. (Task 8)
- The branch list fails or has a second page: cards without a match stay silent, and the board works. (Task 5)
- The user opens, closes and opens a task whose merge view answered 429: no second request. (Task 7)
- The user collapses the sidebar, opens another section and goes Back: it stays collapsed. (Task 2)

## Files

| File | Responsibility |
| --- | --- |
| `frontend/src/app/tokens.test.ts` | Contrast of the tokens, and equal dark blocks |
| `frontend/src/features/workspace/sidebar-choice.ts` | Read and store the sidebar choice |
| `frontend/src/features/branches/branch-state.ts` | State of a branch, join with tasks, steps, the main branch. No React |
| `frontend/src/features/branches/branch-drawing.tsx` | `BranchGlyph` and `BranchArt` |
| `frontend/src/features/branches/use-workspace-branches.ts` | The one branch list of a workspace |
| `frontend/src/features/tasks/task-detail.tsx` | Panel, dialog and full view of a task, moved from `tasks-panel.tsx` |
| `frontend/src/features/tasks/task-changes.tsx` | The Changes section and its request |
| `frontend/src/features/overview/map-rows.ts` | Rules and geometry of the map. No React |
| `frontend/src/features/overview/branch-map.tsx` | Drawing of the map |
| `frontend/src/features/overview/attention.ts` | Which tasks need attention |
| `frontend/src/app/branch-lines.css` | Styles of all drawings, imported by `globals.css` |

Test files lie beside their source. Commands run from the repository root. A step gate is:

```powershell
pnpm --dir frontend lint; pnpm --dir frontend typecheck; pnpm --dir frontend test; pnpm --dir frontend build
node tests/auth-visual.mjs "$env:ProgramFiles/Google/Chrome/Application/chrome.exe"
```

The visual check needs the build and the free ports 3100 and 8100. `REFLINE_VISUAL_FRONTEND_PORT` and `REFLINE_VISUAL_API_PORT` change them. It writes screenshots to a temporary folder that it prints. Compare them with the mockup in both themes. All parts of the gate must pass before the next task that starts a new step.

---

## Step 1: Colours, surfaces and shell

### Task 1: Tokens and surfaces

**Files:** Create `tokens.test.ts`. Modify `globals.css`, `TODO.md`.

**Produces:** CSS variables `--ground`, `--raise`, `--lift`, `--float`, `--main-line`, and `--tone` set by `[data-tone='branch'|'open'|'merged'|'failed'|'todo'|'in_progress'|'done']`.

- [ ] **Step 1: Record the baseline.** Run the step gate on the untouched tree and note failures that exist before the work.
- [ ] **Step 2: Add a TODO entry** "UI redesign" under Next features, Planned, with the links to the spec and this plan, and the seven steps as open boxes.
- [ ] **Step 3: Write the failing test.** Parse `globals.css` with `readFileSync` and read three blocks: `:root`, the one inside `prefers-color-scheme: dark`, and `:root[data-theme='dark']`.

```ts
it('has the same values in both dark blocks',()=>expect(systemDark).toEqual(chosenDark));
it.each(themes)('keeps text readable in %s',(_,t)=>{
  for(const ink of ['text','text-muted','accent-text','todo','in-progress','merged','done','danger','warning'])
    for(const ground of ['ground','canvas','surface','raise','surface-muted'])
      expect(contrast(t[ink],t[ground]),`${ink} on ${ground}`).toBeGreaterThanOrEqual(4.5);
});
it.each(themes)('keeps lines and controls visible in %s',(_,t)=>{
  for(const line of ['main-line','control-border'])for(const ground of ['canvas','surface','raise'])
    expect(contrast(t[line],t[ground]),`${line} on ${ground}`).toBeGreaterThanOrEqual(3);
});
```

`contrast` is the WCAG 2 ratio of two hex colours. The spec values were calculated with it for this plan: the lowest text ratio is 4.60 (`done` on `ground`, Light) and the lowest line ratio is 3.12 (`control-border` on `canvas`, Light).

- [ ] **Step 4: Run** `pnpm --dir frontend exec vitest run src/app/tokens.test.ts`. Expected: FAIL, `--ground` is missing.
- [ ] **Step 5: Change the tokens.** Take the seven rows of the spec table and `--main-line` from Decisions. Copy `--lift` and `--float` from the two token blocks of the mockup. The test passes.
- [ ] **Step 6: Apply the surfaces.** Sidebar on `--ground`. `.hub-body` is the sheet: `--canvas` with the 44px grid at 4% of `--text`, and from 1024px a frame 8px from the window with a 12px radius. Keep the document as the scroll container, as the mockup does with a fixed frame. Boxes (`.panel-card`, `.task-card`) use `--surface` and `--lift`. Menus and the switcher list use `--raise` and `--float`, and lie above the frame. Spinners take `--text-muted`. The grid never shows inside a box.
- [ ] **Step 7: Verify.** Run the step gate. `checkPageEdges` must pass unchanged (36px and 28px, 16px when narrow).

### Task 2: Sidebar rail and switcher

**Files:** Create `sidebar-choice.ts` and its test. Modify `workspace-hub.tsx`, `workspace-nav.tsx`, `workspace-switcher.tsx`, `app/workspaces/[workspaceId]/[section]/page.tsx`, `globals.css`, `workspace-hub.test.tsx`, `workspace-switcher.test.tsx`, `tests/auth-visual.mjs`.

**Produces:**

```ts
export const sidebarCookie='refline-sidebar';
export function parseCollapsed(value:string|undefined):boolean;            // true only for 'collapsed'
export function useSidebarChoice(initial:boolean):[boolean,(collapsed:boolean)=>void];
```

`WorkspaceHub` gets the optional prop `initialCollapsed?:boolean`, default `false`. The page reads it with `cookies()`.

- [ ] **Step 1: Write the failing tests.**
  - `sidebar-choice.test.ts`: `parseCollapsed` is true for `'collapsed'`, and false for `undefined`, `''`, `'open'` and `'x'`. After `setCollapsed(true)`, `document.cookie` contains `refline-sidebar=collapsed`, and a second mount with `initial=false` returns `true` (Back to a cached page).
  - `workspace-hub.test.tsx`: change `groups navigation, marks the current page and collapses the sidebar`. After the click, `aria-expanded` is `false`, `.sidebar` has `data-collapsed`, and the navigation still exists with its seven links and the same names. Clear the cookie in `afterEach`.
  - `workspace-hub.test.tsx`: with `initialCollapsed`, the first render has `data-collapsed`.
  - `workspace-switcher.test.tsx`: inside a collapsed sidebar the trigger keeps its name, and Escape closes the list and returns the focus.
- [ ] **Step 2: Run** both files. Expected: FAIL, the navigation disappears and the module is missing.
- [ ] **Step 3: Implement the choice** with `useSyncExternalStore`, as `last-opened.ts` does. The server snapshot is `initial`. The cookie has `path=/`, `max-age=31536000` and `samesite=lax`. A click notifies all mounted users of the hook.
- [ ] **Step 4: Render the rail.** The sidebar always renders. Collapsed it is 56px wide and shows the logo, icons and the avatar with Sign out below it. The width changes at once and only the names fade, so the page never moves in steps. Names stay in the DOM for screen readers. `LinkPending` lies over the icon.
- [ ] **Step 5: Add the tooltips** in CSS from `data-label`, on hover and `:focus-visible`, with `content: attr(data-label) / ''` so that names are not read twice. The rail needs `overflow: visible` for them. Below 480px of height it scrolls instead and shows no tooltip.
- [ ] **Step 6: Place the switcher list** beside the icon in the rail (`left: calc(100% + 8px)`, 240px wide) and below the trigger otherwise. Its tooltip is hidden while the list is open.
- [ ] **Step 7: Change `auth-visual.mjs`** where it waits for `!document.querySelector(".sidebar")`: wait for `.sidebar[data-collapsed]` with a width of 56, reload, check that the width is 56 in the first frame after load, then expand again. Below 1024px the menu dialog stays as it is.
- [ ] **Step 8: Verify** with the step gate. In the browser check the tooltip by keyboard, the switcher in the rail, and reduced motion.

---

## Step 2: Shared rows, drawings and forms

### Task 3: Branch state, join and drawings

**Files:** Create `branch-state.ts`, `branch-drawing.tsx`, their tests and `branch-lines.css`. Modify `globals.css` (import), `en.ts`, `th.ts`.

**Consumes:** `BranchOperation` and `mergeable` from `branch-operation.tsx`, `Task` from `task-model.ts`.

**Produces:**

```ts
export type BranchTone='branch'|'open'|'merged'|'failed';
export type BranchState={tone:BranchTone;key:MessageKey;number?:number};
export function isLive(branch:BranchOperation):boolean;                    // created and not deleted
export function branchState(branch:BranchOperation,checks?:Task['merge_checks']):BranchState;
export type TaskBranches={shown:BranchOperation|null;others:number;checked:string|null};
export function joinBranches(branches:BranchOperation[]):Map<string,TaskBranches>;  // key: task_id
export function mainBranch(branches:BranchOperation[],complete:boolean):BranchOperation|null;

export function BranchGlyph(props:{tone:BranchTone;shape:'out'|'back'|'base'}):ReactNode;
export type ArtState='base'|'empty'|'planned'|'created'|'unopened'|'open'|'failed'|'conflict'|'unconfirmed'|'merged'|'gone';
export function BranchArt(props:{state:ArtState;name:string;base:string}):ReactNode;
```

`shown` is the newest live branch and `others` the number of other live ones. `checked` is the ID of the newest merged branch, also if it is deleted. Newest means `created_at`, then `id`. `mainBranch` returns the only `mergeable` branch, and null for none, for several, or when `complete` is false.

| Key | English | Thai |
| --- | --- | --- |
| `branchState.none` | No PR yet | ยังไม่มี PR |
| `branchState.open` | PR #{number} open | PR #{number} เปิดอยู่ |
| `branchState.closed` | PR closed | PR ปิดแล้ว |
| `branchState.merged` | Merged | Merge แล้ว |
| `branchState.waiting` | CI running | CI กำลังทำงาน |
| `branchState.failed` | CI failed | CI ไม่ผ่าน |

- [ ] **Step 1: Write the failing tests** for `branchState`, with `pull(state)` as the pull request:

| Pull request | Checks | Tone | Key |
| --- | --- | --- | --- |
| none | any | `branch` | `none` |
| open #7 | `failed` | `open` | `open`, number 7 |
| closed | any | `branch` | `closed` |
| merged | none given, `passed`, `none`, `unavailable` | `merged` | `merged` |
| merged | `waiting` | `merged` | `waiting` |
| merged | `failed` | `failed` | `failed` |

- [ ] **Step 2: Write the failing tests** for the join and the drawings:

```ts
it('shows the newest live branch and counts the others');      // old live, new live, newest failed → shown=new, others=1
it('has no branch to show when every branch is deleted');      // shown=null, others=0
it('gives CI to the newest merged branch, also when deleted'); // merged old live, merged new deleted → checked=new
it('orders by creation, not by the order of the list');
it('names a main branch only when exactly one is unmerged and the list is complete');
it('hides every drawing from screen readers');                 // svg aria-hidden in all glyphs and art states
it('draws a circle on main only for a confirmed merge');       // [data-merged] exists only in state 'merged'
it('draws unconfirmed lines dashed');                          // planned, unconfirmed, gone, empty have no solid lane
```

- [ ] **Step 3: Run** the new files. Expected: FAIL, modules missing.
- [ ] **Step 4: Implement.** Take the paths from `glyph()` and `art()` in the mockup. `BranchArt` differs: `planned` is `ready` with a dashed line, `unconfirmed` is `planned` in grey, `base` is only the base line, and `failed` is `open` in red. Name and base are visible text with an ellipsis and a `title`. The base line uses `--main-line`. The draw animation of 300ms runs only for `created` and `merged`, and not with reduced motion.
- [ ] **Step 5: Verify.** The new tests, lint and type check pass.

### Task 4: Forms

**Files:** Modify `dialog.tsx`, `globals.css`, `task-dialog.tsx`, `move-task-dialog.tsx`, `branch-name-dialog.tsx`, `merge-dialog.tsx`, `delete-branch-dialog.tsx`, `restore-branch-dialog.tsx`, `invite-dialog.tsx`, `github-management-dialog.tsx`, `workspace-details.tsx`, the create form in `workspace-screen.tsx`. Tests: the existing test files of these dialogs.

**Consumes:** `BranchArt`, `ArtState`.

**Produces:** in `merge-dialog.tsx`

```ts
export function mergeArt(state:'loading'|'unresolved'|'none'|'open'|'merged'|'again',mergeability?:MergeView['mergeability'],checks?:MergeChecks['state']):ArtState;
```

- [ ] **Step 1: Write the failing tests.**

| `mergeArt` input | Result |
| --- | --- |
| `loading` | `base` |
| `unresolved` | `unconfirmed` |
| `none`, `again` | `unopened` |
| `open` with `conflict`, any checks | `conflict` |
| `open` with `failed` checks | `failed` |
| `open` otherwise | `open` |
| `merged` | `merged` |

  In the dialog tests, read `data-state` of `.branch-art-form`: Create shows `empty` for an invalid name, `planned` for a valid one, `planned` while the request runs, `created` only for an operation with status `created`, and `unconfirmed` for `unknown` or `pending`. Merge keeps `open` while the merge runs. Delete shows `gone`, and `unconfirmed` after a lost answer. Restore shows `planned`, `unconfirmed`, then `created`.

- [ ] **Step 2: Run** the four branch dialog tests. Expected: FAIL, no drawing.
- [ ] **Step 3: Add the drawings** at the top of the four dialogs. In Merge, Delete and Restore they replace the line with the branch name, and the name stays readable text. `retargeted` and `base_missing` use `open`, because the summary below explains them.
- [ ] **Step 4: Restyle all dialogs** after the mockup: title, 18px between fields, and `.dialog-actions` fixed at the bottom of the scrolling dialog with a line above. Below 768px a dialog is a sheet from the bottom with 16px top corners. The two exceptions stay: the menu drawer and the task details. Task type stays a select, not the row of buttons of the mockup, because both browser scenarios operate `#task-type`. Keep every label, text, validation, discard question and submit lock.
- [ ] **Step 5: Verify** with the step gate. `checkDialogSizes` covers three widths, both themes and 200% zoom. Check by hand that opening, closing and the discard question move correctly and that the focus returns to the opener.

---

## Step 3: Tasks

### Task 5: Branch line on board, list and My tasks

**Files:** Create `use-workspace-branches.ts`. Modify `tasks-panel.tsx`, `archived-tasks.tsx`, `task-badges.tsx`, `merge-state.tsx`, `globals.css`, `en.ts`, `th.ts`, `tasks-panel.test.tsx`.

**Consumes:** `joinBranches`, `branchState`, `BranchGlyph`.

**Produces:**

```ts
// Key ['branch-operations',userId,workspaceId,'all'], path workspaces/{id}/branches?limit=100, so the existing refreshBranches also covers it.
export function useWorkspaceBranches(workspaceId:string,userId:string,refresh?:number|false):ReturnType<typeof usePages<BranchOperation>>;
```

- [ ] **Step 1: Write the failing tests** in `tasks-panel.test.tsx`:

```ts
it('shows the newest branch of a task with the state of its pull request'); // 'fix/001-login', 'PR #7 open', '+1' with the accessible text '1 more branch'
it('shows no branch line and no error when the branch list fails');         // 502 → card present, no .task-branch, no alert
it('shows no branch line and no count for what an incomplete list may miss'); // next_cursor set → matched card has a line without '+1'
it('marks CI only on the newest merged branch');                             // the task has merge_checks 'failed', shown branch is an older merged one → 'Merged'
it('requests the branches once for the whole board');                        // 3 cards → 1 request to /branches
it('keeps CI and Move to Done on a merged card');
```

  Change `requests only the list of %s again every 30 seconds`: the branch list is refreshed with the tasks, so the total becomes `before+4`, and two of these requests go to `/branches`. Rename it to `requests only the tasks and branches of %s again every 30 seconds`.

- [ ] **Step 2: Run** the file. Expected: FAIL.
- [ ] **Step 3: Implement the request.** Pass the same condition as the task list: `present&&!working&&!covered&&30_000`. The error is never shown on the board. The Archived view does not request it.
- [ ] **Step 4: Render the line** `.task-branch` as glyph, branch name and state, below the card and in its own column of a list row. Without a match render nothing. New texts: `tasks.moreBranches.one` "1 more branch" / "อีก 1 branch", and `tasks.moreBranches.many` "{count} more branches" / "อีก {count} branch".
- [ ] **Step 5: Restyle** columns, cards, rows, status circles, priority bars (only Urgent is red), the toolbar, filters, Archived and the groups of My tasks after the mockup. The list view groups by status. The chosen order applies inside each group. If the existing order test expects one flat list, adapt only that test. `StatusIcon` draws the four circles of the spec. The class names `task-card`, `task-row`, `task-column`, `priority` and `task-status-control` stay, because tests and the domain scenario use them.
- [ ] **Step 6: Verify.** Run the tests of `features/tasks`, then the step gate. Check in the browser that dragging, Board order, the search and the status select work.

### Task 6: Task details

**Files:** Create `task-detail.tsx` and `task-detail.test.tsx`. Modify `tasks-panel.tsx`, `branch-operation.tsx`, `merged-checks.tsx`, `branch-state.ts`, `globals.css`, `en.ts`, `th.ts`.

**Consumes:** `mainBranch`, `branchState`, `BranchOperations`.

**Produces:**

```ts
export type BranchStep={id:'base'|'branch'|'pull'|'merged'|'next';tone:'main'|BranchTone|'future';done:boolean};
export function branchSteps(branch:BranchOperation):BranchStep[];           // branch-state.ts
export function BranchMainActions(props:{branch:BranchOperation;canWrite:boolean;onMerge?:()=>void}):ReactNode; // Merge or View changes, Copy command, GitHub
export function TaskDetail(props:TaskDetailProps):ReactNode;                // variant:'panel'|'dialog'|'full'
```

`BranchOperations` gets `mainId?:string`. That card leaves out `BranchMainActions`, because the bottom of the details shows them. `TaskDetailProps` takes the values and callbacks that `detail`, `fullPage`, `properties`, `branch` and `actions` use in `tasks-panel.tsx` today. All state and mutations stay in `tasks-panel.tsx`.

- [ ] **Step 1: Move without change.** Extract the details and the full view. All existing tests pass unchanged before anything else changes.
- [ ] **Step 2: Write the failing tests** for `branchSteps`:

| Branch | Steps |
| --- | --- |
| created, no pull request | `base`, `branch`, `next` (future) |
| pull request open or closed | `base`, `branch`, `pull`, `next` |
| merged | `base`, `branch`, `pull`, `merged` |
| pending, failed, conflict, unknown | none, the current text stays |

- [ ] **Step 3: Write the failing tests** in `task-detail.test.tsx`, with the fetch mock style of `merged-tasks.test.tsx`:

```ts
it('shows one property per row with the year and the full repository name'); // 'Dec 31, 2026', 'acme/api'
it('puts the actions of the one unmerged branch at the bottom');             // Merge is in .detail-foot and nowhere else; Delete branch is not in it
it('leaves the actions with each branch when two are unmerged');             // no .detail-foot, two Merge buttons
it('lists several branches with the newest first');
it('offers Move to Done at the bottom for a merged task');
it('says why a task is read-only and offers the move');                     // text of today and 'Move to another repository'
it('keeps the focus on the status after a change');
it('keeps every action of today');                                          // Edit, Archive, Create branch, Full view, Close, Restore for a deleted branch
```

- [ ] **Step 4: Run** the file. Expected: FAIL.
- [ ] **Step 5: Implement the layout.** The header and the bottom stay, and the middle scrolls. Order in the middle: title, description, reason for read-only with its action, properties, Branch, Changes (Task 7), Archive. CI after a merge stays a property, without its button. `MergedChecks` is the last step of a merged branch and keeps its polling, its new commits and its Open again. Create branch is primary without a branch and secondary with one. The panel has `--raise` and `--float`, and keeps its content while the selection changes, so it enters only once. The full view shows the properties as a strip above two columns.
- [ ] **Step 6: Verify.** Run the tests of `features/tasks`, `features/branches` and `workspace-hub.test.tsx` without other changes to them, then the step gate. Check at 1280px and 1279px, and with a long description that the bottom stays visible at 200% zoom.

### Task 7: Changes section

**Files:** Create `task-changes.tsx` and `task-changes.test.tsx`. Modify `task-detail.tsx`, `merge-dialog.tsx`, `en.ts`, `th.ts`, `tests/auth-visual.mjs`.

**Consumes:** `mainBranch`, `Changes` from `merge-dialog.tsx`, `CheckResults`, `RequestError`, `explain`.

**Produces:**

```ts
export const changesKey=(userId:string,branchId:string)=>['branch-changes',userId,branchId] as const;
export function lineTotals(changes:MergeChanges):{added:number;removed:number}|null; // null when files_truncated or total_files>files.length
export function TaskChanges(props:{branch:BranchOperation;userId:string;onChanged:()=>Promise<void>}):ReactNode;
```

- [ ] **Step 1: Write the failing tests:**

```ts
it('requests the merge view once for exactly one unmerged branch');
it('requests nothing for no branch, a merged one, two unmerged ones or an incomplete branch list');
it('requests nothing when the repository of the branch is not active');
it('does not request again within 60 seconds');            // close and open at 59 s → 1 request, at 61 s → 2
it('does not request again on focus');
it('keeps the rest of the details usable while it loads and when it fails'); // pending request → properties and Merge visible; 502 → short text and Retry only here
it('waits after a 429');                                   // open, close, open → 1 request; Retry → 2
it('leaves out the line totals when the file list is cut'); // files_truncated → '3+ files' text, no '+' or '−' total
it('refreshes the lists once when GitHub reports another pull request state'); // list says open, view says merged → onChanged once
it('uses what the merge dialog has just read');            // a view with changes in the dialog → no request afterwards
it('shows no CI line without a result');                   // checks null
```

- [ ] **Step 2: Run** the file. Expected: FAIL.
- [ ] **Step 3: Implement the request** with `useQuery`: `staleTime: 60_000`, `retry: false`, `retryOnMount: false`, `refetchOnWindowFocus: false`, `refetchOnReconnect: false`, no interval. The unused result lives for 5 minutes, which is also the pause after a 429. Compare the state of the pull request inside the query function, so it runs once per request and not once per render.
- [ ] **Step 4: Let `MergeDialog` write** each view with `changes` that it reads to `changesKey`. It sends no request for this.
- [ ] **Step 5: Render** the number of files, the totals with a two-colour bar, commits, files and `CheckResults`. Reuse `Changes`. New texts: `detail.changes` "Changes" / "การเปลี่ยนแปลง", `detail.changesFailed` "The changes could not be read from GitHub." / "อ่านการเปลี่ยนแปลงจาก GitHub ไม่สำเร็จ".
- [ ] **Step 6: Verify.** Extend the fixture of `auth-visual.mjs` with `GET /branches/{id}/merge`, because its current branch route does not match that path. Run the step gate, then `./tests/domain-e2e.ps1` (needs Docker). If a count of requests or notifications there fails, check it against the spec's note on earlier conflict messages before changing the test.

---

## Step 4: Overview

### Task 8: Rules of the map

**Files:** Create `map-rows.ts`, `map-rows.test.ts`, `attention.ts`, `attention.test.ts`.

**Consumes:** `isLive`, `branchState`, `joinBranches`, `localDay`.

**Produces:**

```ts
export type MapScope='recent'|'open';
export type MapRow={branch:BranchOperation;task?:Task;state:BranchState;start:number;end:number|null;clipped:boolean}; // fractions 0..1 of the 14 days
export type BranchMapData={rows:MapRow[];more:number;otherBase:number;baseName:string|null};
export function mapRows(input:{branches:BranchOperation[];tasks:Task[];repositories:Repository[];scope:MapScope;now:number}):BranchMapData;
export function lanePath(row:Pick<MapRow,'start'|'end'|'clipped'>,index:number,width:number):string;

export type AttentionItem={task:Task;reason:'ci'|'overdue'|'today';days:number};
export function attention(tasks:Task[],today:string):AttentionItem[];
```

`more` counts rows beyond 12. `otherBase` counts branches that only miss the map because of their base. `baseName` is null when the repositories have different default branches. A branch whose repository is not loaded is left out and not counted.

- [ ] **Step 1: Write one failing test per row of the map table in the spec**, with `now=Date.parse('2026-12-28T12:00:00Z')`, plus:

```ts
it('puts the newest branch first');
it('draws two lines for a task with two branches');
it('leaves out merges older than 14 days or without a time');
it('keeps a branch from the future inside the map');            // created_at after now → start 1, never more
it('shows only unmerged branches in the open scope');           // also an open one older than 14 days
it('counts other bases only for branches of the chosen scope');
it('colours only the newest merged branch when CI failed');
it('keeps a branch whose task is not loaded');                  // task undefined, state without CI
it.each([
  [{start:.25,end:.75,clipped:false},'M50 36V56Q50 67 61 67H139Q150 67 150 56V36'],
  [{start:.25,end:null,clipped:false},'M50 36V56Q50 67 61 67H200'],
  [{start:0,end:null,clipped:true},'M0 67H200'],
  [{start:0,end:.75,clipped:true},'M0 67H139Q150 67 150 56V36'],
])('draws %o at width 208',(row,path)=>expect(lanePath(row,0,208)).toBe(path));
```

  Geometry: `x(f)=f*(width-8)`, the base line at y 36, row `i` at y `48+38*i+19`, corner radius 11. A merged line is at least 22 wide and an open one at least 15, and both stay inside `width-8` by moving their start to the left.

- [ ] **Step 2: Write the failing tests for `attention`:** failed CI of a task in Merged comes first, and of a task in Done is left out. Then To do and In progress tasks with a due date up to today, the oldest first. A due date of `2026-12-26` on `2026-12-28` has `days` 2. A task appears once.
- [ ] **Step 3: Run** both files, expect FAIL, implement, and expect PASS.

### Task 9: Overview page

**Files:** Create `branch-map.tsx`, `overview-panel.test.tsx`. Modify `overview-panel.tsx`, `branch-lines.css`, `globals.css`, `en.ts`, `th.ts`, `workspace-hub.test.tsx`, `tests/auth-visual.mjs`.

**Consumes:** Task 8, `useWorkspaceBranches`, `BranchGlyph`, `ActivityItem`.

**Produces:** `BranchMap(props:{data:BranchMapData;incomplete:boolean;workspaceId:string})`.

| Key | English | Thai |
| --- | --- | --- |
| `map.title` | Branch map | แผนที่ branch |
| `map.recent` / `map.open` | Last 14 days / Open only | 14 วันล่าสุด / เฉพาะที่เปิดอยู่ |
| `map.empty` | No branches to show. Open a task on the board to create one. | ยังไม่มี branch ให้แสดง เปิดงานบนบอร์ดเพื่อสร้าง branch |
| `map.more` | Showing the newest 12. See all branches | แสดง 12 รายการล่าสุด ดู branch ทั้งหมด |
| `map.otherBase` | {count} on another base branch | {count} branch แตกจาก base อื่น |
| `map.incomplete` | Older branches are not shown. | ไม่ได้แสดง branch ที่เก่ากว่านี้ |
| `map.defaultBranch` | Default branch | branch เริ่มต้น |
| `attention.title` | Needs attention | ต้องดูแล |
| `attention.ci` | CI failed on {base} | CI บน {base} ไม่ผ่าน |
| `attention.today` | Due today | ครบกำหนดวันนี้ |
| `attention.overdue.one` / `.many` | {count} day overdue / {count} days overdue | เลยกำหนด {count} วัน |
| `attention.none` | Nothing needs attention. | ไม่มีงานที่ต้องดูแล |
| `attention.noneLoaded` | Nothing in the loaded tasks needs attention. | ไม่มีงานที่ต้องดูแลในรายการที่โหลดแล้ว |
| `attention.more` | {count} more on the board | อีก {count} งานบนบอร์ด |

- [ ] **Step 1: Write the failing tests:**

```ts
it('shows the number of tasks per status with a plus sign for more pages'); // links to board?status=todo and so on
it('gives every branch a row with its text, also without a drawing');       // jsdom has no width → rows, states and sr-only dates are there
it('links a row to its task');                                             // /workspaces/{id}/board?task={task}; Branches for an archived task
it('switches to open branches only');                                      // aria-pressed, no merged row, no request
it('says that older branches, more rows and other bases are not shown');
it('shows a text and no axis without branches');
it('keeps the rest of the page when the branch list fails');               // Retry inside the map section only
it('does not say that nothing needs attention when tasks are missing');    // next_cursor or incomplete → attention.noneLoaded
it('does not request the own tasks');                                      // no assigned_to_me; one request to /branches
```

  Change `summarizes workspace data on the overview` in `workspace-hub.test.tsx`: To do shows 2, the branch `fix/002-second` has no row because it has no merge time, recent activity stays, and the My tasks link is gone.

- [ ] **Step 2: Run** both files. Expected: FAIL.
- [ ] **Step 3: Implement the page:** status strip, map, then Needs attention (at most 10 rows) beside Recent activity (5 items, all types). Repositories are already loaded by the hub, so their query adds no request. The map waits for branches, tasks and repositories, so no colour changes after the first drawing. If only the tasks fail, it draws without titles and CI. Remove unused `overview.*` messages.
- [ ] **Step 4: Implement the drawing.** Measure the track with `ResizeObserver` and draw nothing without it or without a width. Older lines lie below newer ones, with a halo in the canvas colour. Ticks every 2 days, every 4 below 420px, in the user's locale and time zone. Hover or focus on a row dims the other lines. Below 768px each row shows `BranchGlyph` in place of the axis.
- [ ] **Step 5: Change `auth-visual.mjs`:** wait for `.map-row` in place of `.overview-tasks li`, and give the fixture one open and one merged branch with times relative to now.
- [ ] **Step 6: Verify** with the step gate. Compare with the mockup at 1280px, 1024px with the rail and with the full sidebar, 390px and 360px, with Thai text.

---

## Step 5: Branches, members, activity and settings

### Task 10: Branches

**Files:** Modify `branches-panel.tsx`, `branch-operation.tsx`, `branch-state.ts`, `globals.css`, `en.ts`, `th.ts`, `branches-panel.test.tsx`, `workspace-hub.test.tsx`.

**Produces:** in `branch-state.ts`: `export type BranchGroup='check'|'open'|'merged'|'deleted'` and `export function branchGroup(branch:BranchOperation):BranchGroup`. A status other than `created` is `check`, then `deleted_at` is `deleted`, then a merged pull request is `merged`, else `open`.

- [ ] **Step 1: Write the failing tests:** one per result of `branchGroup`, including `conflict`. In `branches-panel.test.tsx`: the page opens on Created from Refline, the groups come in the order Needs a check, Open, Merged, Deleted, empty groups have no heading, a count has a plus sign with more pages, and a pending branch keeps Check status.
- [ ] **Step 2: Change two tests in `workspace-hub.test.tsx`** because of the first tab. `lists branches of the first active repository…` selects On GitHub first. `lists the branches created from Refline…` expects Created from Refline to be selected, still exactly one request with `repository_id`, and no request for CI.
- [ ] **Step 3: Run** the files, expect FAIL, then implement. Each branch stays an `article.branch-operation`, because tests and the domain scenario use it. Its row shows glyph, name, link to the task, state and actions. Copy and GitHub become icon buttons with their current names. Protected, the reasons without a button and the texts of an unconfirmed creation stay visible. New texts: `branches.group.check` "Needs a check" / "ต้องตรวจสอบ", `.open` "Open" / "เปิดอยู่", `.merged` "Merged" / "Merge แล้ว", `.deleted` "Deleted" / "ลบแล้ว".
- [ ] **Step 4: Restyle On GitHub** as one box of rows with search, Default and Protected.
- [ ] **Step 5: Verify** with the tests of `features/branches`, lint and type check.

### Task 11: Members, Activity and Settings

**Files:** Modify `members-panel.tsx`, `workspace-invitations.tsx`, `my-invitations.tsx`, `activity-panel.tsx`, `activity-feed.tsx`, `settings-panel.tsx`, `notification-settings.tsx`, `repositories-panel.tsx`, `globals.css`, `en.ts`, `th.ts` and the existing test files of these features.

**Produces:** in `activity-feed.tsx`: `export function activityNode(item:Activity):'merge'|'branch'|'failed'|null`.

- [ ] **Step 1: Write the failing tests.**

| Action | Outcome | Node |
| --- | --- | --- |
| `branch.merged` | success | `merge` |
| `branch.created` | success | `branch` |
| `branch.failed`, `branch.conflict`, `branch.merge_failed`, `branch.delete_failed`, `branch.restore_failed` | any | `failed` |
| any `branch.*` | failure | `failed` |
| `branch.pr_opened`, `branch.restored`, `branch.deleted`, `branch.pending`, `branch.unknown`, `task.merged` | success or pending | null |

  Members: groups in the order Owner, Admin, Member, Viewer with counts, no heading for an empty role, and search and the role filter still work together.

- [ ] **Step 2: Run** them, expect FAIL, then implement. In Activity the base line runs down the days, and `ActivityItem` without the line stays usable on Overview. In Members keep the sign-in state, synchronization, its retry, the GitHub links and the permissions note. In Settings replace the cards with lines between sections, and keep every text of Notifications, including the privacy note and the reason of a stopped channel.
- [ ] **Step 3: Verify** with the step gate. Update the ready selectors in `auth-visual.mjs` only where a class name had to change.

---

## Step 6: Pages outside the shell

### Task 12: Workspaces, Sign in and full-page messages

**Files:** Modify `workspace-screen.tsx`, `workspace-cards.tsx`, `account-header.tsx`, `my-invitations.tsx`, `login/page.tsx`, `error.tsx`, `not-found.tsx`, `unavailable.tsx`, `globals.css`, `branch-lines.css`.

- [ ] **Step 1: Restyle Workspaces:** header box, last opened workspace with decorative lines, invitations, then all workspaces with search and the choice between grid and list. The order of invitations changes from first to second, as in the mockup.
- [ ] **Step 2: Restyle Sign in:** centred text, the base line as a horizon below, without boxes. Keep the hidden `return_to`, the error messages, and the language and theme buttons. The heading of level 1 is `login.tagline1` and `login.tagline2` together ("From task to branch."), followed by `login.description`. Remove the messages `login.title`, `login.tagline3` and `login.about` with the old layout.
- [ ] **Step 3: Use the same centred layout** for page not found, page error, session expired and unavailable. The existing tests in `fallback-pages.test.tsx`, `unavailable.test.tsx` and both login test files pass unchanged.
- [ ] **Step 4: Verify** with the step gate, and by hand at 360px, with a long workspace name, in Thai and at 200% zoom.

---

## Step 7: Documents and the full check

### Task 13: Close the work

**Files:** Modify `docs/DESIGN_SYSTEM.md`, `docs/PRD.md` (R06, R11, R14), `docs/PLANS.md`, `TODO.md`, `docs/PHASE_10_REVIEW.md` or a new evidence section where the project keeps it.

- [ ] **Step 1: Update DESIGN_SYSTEM:** the token table with `--main-line`, surfaces, the two shadows, the grid, the meaning of lines and circles, solid and dashed, the rail, the details panel, sheets, and the rules about shadows and gradients that no longer hold.
- [ ] **Step 2: Update the PRD rows:** R06 (branch line), R11 (surfaces, rail), R14 (CI in the details and on the map). Add a release section to PLANS: frontend only, released once after Step 7, undone alone, and after the unreleased work that the branch contains.
- [ ] **Step 3: Remove dead code:** unused CSS classes, messages and exports of the old look. Search each one in `frontend/src` and `tests` first.
- [ ] **Step 4: Run the full check** and record the real output:

```powershell
pnpm --dir frontend lint; pnpm --dir frontend typecheck; pnpm --dir frontend test; pnpm --dir frontend build
node tests/auth-visual.mjs "$env:ProgramFiles/Google/Chrome/Application/chrome.exe"
./tests/domain-e2e.ps1
git diff --check
```

  The Go checks do not apply, because no backend file changes. Confirm that with `git status`.

- [ ] **Step 5: Check by hand** each page and form against the mockup at 1280, 390 and 360 pixels, in both themes and languages, by keyboard, with reduced motion, at 200% zoom, and with short and long names.
- [ ] **Step 6: Go through the function list.** For each page compare the actions of the old version (`git show HEAD:<file>`) with the new one. Every missing action is a defect.
- [ ] **Step 7: Update TODO** only for what was verified. Report what was not: real devices, a screen reader, and live GitHub.

No permission changes, so the spec requires no independent review. If a task touches one, stop and ask for it.
