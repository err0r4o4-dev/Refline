# UI redesign: circles and the branch map

The user approved this design on 2026-12-28. The [mockup](../../mockups/overview-board.html) shows the approved look, and the [plan](../plans/2026-12-28-ui-redesign.md) records the implementation steps. See the [verification record](../../PHASE_10_REVIEW.md#ui-redesign-verification-2026-12-28) for local results and release status.

Items marked **(new)** are proposals of the author that the mockup does not show or settle. They are approved together with this document.

## Intent

The user found Overview and Project board generic: they could belong to any task manager. Refline connects tasks to Git branches, so its look comes from that. The state of a task is a circle, and a branch is a line that leaves `main` and returns to it.

## Goals

- Give every page and form of the app the look of the mockup, in Light and Dark, English and Thai, from 360 pixels up.
- Show on Overview how the open and recently merged branches relate to `main`, and which tasks need attention.
- Read a task and act on its branch in the details panel without opening a dialog first.

## Non-goals

- New API endpoints, fields or migrations. Every figure comes from the current contract.
- New dependencies. The drawings are inline SVG and the motion is CSS.
- New features in My tasks, the workspace switcher, translation or the form that moves a task. They exist and only change their look.
- Skeleton screens. The spinner stays and takes the new colours **(new)**.

The design fails if a function that the app has today disappears because the mockup does not draw it, or if a drawing shows a state that the API did not report.

## Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| A. Restyle the current components in place, in steps on one branch, and release them together | Keeps the logic, class names and most tests. The branch looks mixed until the last step | **Recommended (new)** |
| B. Build new components next to the old ones and switch with a flag | The old look stays available, but the long components for tasks and merging exist twice | Not recommended |
| C. Change only colours and spacing | Small, but the pages keep the layout that the user called generic | Rejected, because it misses the intent |

## Visual language

| Element | Meaning |
| --- | --- |
| Orange line | The base branch, normally `main`. No other line is orange |
| Line that leaves it | A branch. Its colour is its state: grey without a pull request, blue with an open one, purple when merged, red when CI failed. In the merge form it is also red with conflicts, because only the merge view reports them |
| Line that returns | A merge |
| Circle | The state of a task: dashed for To do, half full for In progress, a dot for Merged, a check for Done |

Colour is never the only sign. Each state also has text, and each drawing is hidden from screen readers next to text that says the same.

### Surfaces

There are three layers: the ground behind the sidebar, the sheet with the page, and raised boxes with the content. A thin grid lies on the sheet and the ground, never inside a box. Sign in is flat, without boxes.

| Token | Light | Dark | Change |
| --- | --- | --- | --- |
| ground | #E4E6EC | #0D0F13 | New |
| canvas | #F7F8FA | #181B21 | Changed |
| surface | #FFFFFF | #21252D | Dark changed |
| raise | #FFFFFF | #2A2F39 | New, for the details panel and menus |
| surface-muted | #EEF0F4 | #2B3039 | Changed |
| border | #E0E1E6 | #30353F | Changed |
| control-border | #8A8D95 | #7F8490 | Dark changed |

Two shadows are new: `lift` for boxes and cards, and `float` for the details panel and menus. The mockup holds their values. The other colours stay as they are. The implementation updates `globals.css`, where the dark values exist for both the system preference and the chosen theme, and [DESIGN_SYSTEM](../../DESIGN_SYSTEM.md), including its rules about shadows and gradients.

## Pages

The mockup is the reference for layout. This section lists what it does not say.

### Shell

- The sidebar button now collapses the sidebar to a 56-pixel rail with icons. Names appear as tooltips on hover and focus. Today the button removes the sidebar.
- The choice is kept in the browser, and the page does not jump while it loads.
- Below 1024 pixels the menu dialog stays as it is today **(new)**. The mockup shows the sidebar from 768 pixels.
- The switcher also works in the rail. Its list opens beside or below the icon and keeps its keyboard behaviour **(new)**.
- Workspaces with several repositories keep their current way to select one **(new)**.

### Overview

- A strip shows the number of tasks per status, with a plus sign when more pages exist, as today.
- The branch map shows the last 14 days, or only open branches. It draws one line per branch, so a task with two branches has two lines **(new)**.
- Needs attention lists tasks of the whole workspace: first failed CI on `main`, then tasks that are overdue or due today.
- Recent activity stays and shows all types, as today **(new)**. The My tasks card and the count of connected repositories leave the page, as in the mockup. Both remain on My tasks and in Settings.

Rules of the map **(new)**:

| Case | Result |
| --- | --- |
| Branch created, not deleted, based on the default branch | Shown |
| Creation pending, failed or without a known result, or branch deleted | Not shown. The task and the Branches page show it |
| Based on another branch | Not shown. A line below the map gives their number and links to Branches |
| Open for more than 14 days | Starts at the left edge |
| Pull request closed without a merge | Drawn as open and grey, with the text "PR closed" |
| Merged, and its task reports failed CI | Red, with the text "CI failed" |
| More than 12 rows | The newest 12 and a link to Branches |
| More pages of branches than the first 100 | A note says that older branches are not shown |
| No branches | A short text with a link to the board, without an empty axis |

The API reports CI per task. If a task has several merged branches, its result is shown on the newest one only. Below 768 pixels each row shows a small drawing in place of the time axis.

### Board, list and My tasks

- A card shows its newest branch that is not deleted, with the state of the pull request. With more branches it adds their number, such as "+1" **(new)**.
- The branches come from the workspace branch list, joined by task. If that list is incomplete or fails, a card without a match shows no branch line. It never claims that a task has no branch **(new)**.
- A card in Merged keeps its CI state and its Move to Done button, which the mockup shows only in the details **(new)**.
- Dragging, board order, search, filters in the URL, the 30-second refresh and the rules of the Archived view stay unchanged.
- My tasks keeps its groups, Status and Priority filters and five sort orders.

### Task details

- From 1280 pixels the panel is a raised card beside the board. Below that it stays a dialog, as today **(new)**.
- It has no drawing at the top. Properties come first, one per row: icon and name on the left, value on the right. Status is a select. The due date has its year, and the repository its full name.
- The Branch section shows the steps of a branch as a vertical line: branched, pull request, merged, CI. Several branches follow each other, newest first **(new)**.
- The main actions stay at the bottom while the content scrolls. They belong to the one branch that is not merged. If there are several, each branch keeps its own actions, and the bottom has none **(new)**.
- Delete branch stays inside the Branch section, away from Merge.
- A read-only task says why, and offers the move to another repository when the user may do it.
- The full view keeps its current behaviour and takes the layout of the mockup.

The Changes section shows the number of files, added and removed lines, commits, files and CI of one unmerged branch. It needs `GET /branches/{branch_id}/merge`, which reads GitHub:

- It is requested once when the panel opens on a task with exactly one unmerged branch, and not again for 60 seconds **(new)**.
- It loads by itself and never delays the rest of the panel. A failure shows a short text and Retry in this section only.
- This request has effects beyond reading. It records what happened to the pull request on GitHub, and it is the moment when Refline notices a conflict and can notify Discord or Slack. Today that happens when someone opens the merge dialog. With this section it happens when someone opens the task, so such a message can arrive earlier. It is still sent only once for each commit.
- The line counts cover the files that GitHub returned. If the list is cut, the section shows the number of files and leaves out the totals of lines **(new)**.
- The limit is 120 requests a minute per user. After a 429 the section waits, as other lists do.

### Branches, Members, Activity, Settings

- Branches opens on Created from Refline, grouped into Open, Merged and Deleted. Today it opens on the GitHub list. A branch whose creation is pending, failed or unknown is in a group Needs a check, first on the page, with its current actions **(new)**.
- Members are grouped by role. Search, the role filter, the sign-in state and synchronization with GitHub stay **(new)**.
- Activity runs along `main`. Merges are circles on it and new branches leave it. A failed branch action is an open red circle. Every other action has no mark. The mockup also shows failed CI there, but the API does not record it as an activity, so it is left out **(new)**. The texts of the actions stay.
- Settings uses lines between its sections in place of cards. Notifications keep every current text, including the privacy note and the reason of a stopped channel.

### Workspaces, Sign in and full-page messages

- Workspaces shows the last opened workspace, invitations and all workspaces. The choice between grid and list stays **(new)**. The lines in its header are decoration and do not claim to show real branches.
- Sign in keeps its error messages, language and theme buttons.
- Page not found, page error, session expired and unavailable use the centred layout of Sign in, without a mockup, as the user decided.

### Forms

- Create, merge, delete and restore show what the action does to `main`. The drawing follows the real state: it shows a branch or a merge only after GitHub confirmed it. An unknown result keeps its dashed line and its current text.
- All dialogs keep their validation, their question before unsaved changes are lost, and their protection against a second submit.
- Below 768 pixels a dialog is a sheet from the bottom.
- Every text of the current dialogs stays, also where the mockup shows a shorter one **(new)**.

## Requests

| Page | Added | Removed |
| --- | --- | --- |
| Overview | One branch list | The list of own tasks |
| Board, List, My tasks | One branch list, refreshed with the tasks | None |
| Task details | One merge view, under the conditions above | None |

No request per card or per row is allowed.

## Motion and accessibility

- Interactive elements have hover, press and focus feedback of 100 to 300 milliseconds. Menus, dialogs and the panel enter with ease-out and leave faster.
- With reduced motion, movement stops, and colour and opacity stay.
- Text has a contrast of at least 4.5:1, and control borders and drawings that carry meaning 3:1, in both themes.
- Touch targets are 44 pixels on touch and narrow screens. All functions work with the keyboard and at 200% zoom.
- Every new text exists in English and Thai. Thai text gets more line height.

## Steps

Each step passes the quality gates before the next one starts. The app stays usable after each.

1. Colours, surfaces, shell, switcher, loading and error states.
2. Shared rows and boxes, the branch drawing, and all forms.
3. Board, list, Archived, My tasks and task details, with the branch line and Changes.
4. Overview with the branch map.
5. Branches, Members, Activity and Settings.
6. Workspaces, Sign in and full-page messages.
7. Remaining documents and the full check of the app.

## Release

Only the frontend changes, so it can be released and undone alone. The branch also contains unreleased work that needs its own order: see [PLANS](../../PLANS.md). Release after step 7, not in parts, so that users never see two looks.

## Checks

- Frontend tests: every row of the map table, the join of tasks and branches with an incomplete list, one and several branches in the panel, the request for Changes and its failures, the sidebar choice, and both languages.
- Existing tests stay unchanged where the behaviour does. The test that expects the sidebar to disappear changes on purpose, as do tests of the page edges, the Overview figures and the first tab of Branches where they exist.
- The browser checks in `tests/auth-visual.mjs` and `tests/domain-e2e.ps1` at 1280, 390 and 360 pixels, both themes, by keyboard, with reduced motion and at 200% zoom.
- A comparison with the mockup page by page, with short and long names and Thai text.
- No change to permissions is planned, so an independent review is not required. A step that touches one needs it.

## Left to the builder

Component names, the split of CSS, exact texts in both languages, the way to keep the sidebar choice without a jump, and the drawing code. Update `TODO.md`, `docs/PLANS.md`, `docs/DESIGN_SYSTEM.md` and the PRD rows R06, R11 and R14 with the implementation.
