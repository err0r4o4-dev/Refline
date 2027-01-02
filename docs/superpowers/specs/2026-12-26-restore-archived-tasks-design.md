# Restore an archived task

Status: approved by the user on 2026-12-26. Implemented and independently reviewed. `main` contains it. See the [plan](../plans/2026-12-26-restore-archived-tasks.md).

Items marked **(new)** were added by the author after the first proposal and approved with this design.

## Intent

Archive is the only way to remove a task from the board, and nothing brings it back. The task and its history stay in the database, but no list shows them. The user wants to see archived tasks and return one to the board (extends R05).

## Goals

- List the archived tasks of a workspace, with the current search and filters.
- Read an archived task before restoring it.
- Return one task to the board, with permission checks and an Activity record.

## Non-goals

- Permanent deletion, restoring several tasks at once, and restoring a workspace.
- An Undo button after archiving.
- An Archived view in My Tasks **(new)**.
- The Archived view in the URL **(new)**. The Board/List choice is not there either. The sign-in destination rules stay unchanged.

Showing a task from a repository that the reader cannot read, or restoring one without write access, is a failure of this design.

## Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| A. An Archived view next to Board and List | Reuses the search, filters, rows and details. The toolbar has less room at 360 pixels | **Chosen by the user**, recommended by the author |
| B. A dialog with archived tasks | The board barely changes, but the search and list are built twice, and reading the details is awkward | Not chosen |
| C. Only an Undo button after archiving | Small, but helps only right after a mistake and has no list | Rejected |

## Behavior

```text
[ Board | List | Archived ]                         [Filter]
REF-012  Fix sign-in page   Done    Archived Dec 26   [Restore]
REF-007  Add dark mode      To do   Archived Dec 20   [Restore]
```

- The task archived last comes first. The Sort control is hidden in this view, because board position has no meaning there **(new)**.
- Search and filters apply as on the board. Status means the column the task had when it was archived.
- A row opens the details, which are read-only: no edit, status, branch, merge or delete controls. Branch history stays visible.
- Restore is on the row and in the details. It asks for no confirmation, because archiving again undoes it **(new)**.
- After a restore, the task leaves the list and a message names the column it returned to. Keyboard focus moves to the next row, or to the page heading if none is left **(new)**.
- An empty list says that there are no archived tasks, or that none match the filters **(new)**.
- Changing the view closes the open details **(new)**.

### Rules

| Case | Result |
| --- | --- |
| Owner, Admin or Member. If GitHub manages the workspace membership, also with push access to the repository | Can restore, as for archiving |
| Viewer, or no push access in a workspace managed by GitHub | Can read the list. The API refuses a restore with 403 |
| No read access to the repository | The task is not listed. The API answers 404 |
| The repository is disconnected or unavailable | Listed without Restore, with the reason. The API answers 409 `repository_unavailable` |
| Restored, archived again or changed by someone else first | 409 `version_conflict`. The screen shows a message and the current list |

- The task returns to the end of its old column. Its number, assignees, due date and branches do not change.
- A pull request merged while the task was archived does not move it. After a restore it is in its old column, and a user can move it. A task restored to Merged follows CI again and can reach Done by itself.

## API and data

- `GET /workspaces/{workspace_id}/tasks` accepts `archived=true` and then returns only archived tasks. Without it, or with `false`, nothing changes. Any other value answers 400. The existing repository checks, `incomplete` flag and rate limit apply.
- The cursor of the archived list holds the archive time and the task ID, so tasks archived at the same time are neither skipped nor repeated. It is valid only for the same user, workspace and filters, as today.
- `POST /tasks/{task_id}/restore` takes `{"version": n}` with the CSRF token and returns the task.
- The restore uses the same workspace lock, repository proof and transaction as archiving. The task change and the `task.restored` activity commit together.
- No migration is needed: `archived_at` already exists. No index is added until the list is measured to be slow.

## Release

Release the API before the frontend. An older API ignores `archived=true` and would show active tasks in the Archived view. Undo in reverse order. This work does not depend on migration 00019, but the branch already contains it.

## Checks

- Go integration tests on a disposable PostgreSQL: each row of the rules table, column position, paging, one Activity record, two restores at the same time, and a list that hides unreadable repositories.
- Frontend tests: view, filters, read-only details, restore, conflict, focus and both languages.
- Domain E2E in Chrome: archive, find, read and restore a task at 1280, 390 and 360 pixels, by keyboard and with reduced motion.
- An independent review of the permission checks, if the user authorizes a reviewer.

## Left to the builder

Component and query names, the exact text in English and Thai, and the toolbar layout at 360 pixels, within `docs/DESIGN_SYSTEM.md`. Update the PRD, OpenAPI contract, `docs/SECURITY.md` role table and `TODO.md` with the implementation.
