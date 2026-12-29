# Delete an archived task and show the archive in My Tasks

Status: approach and rules approved by the user on 2026-12-29. Items marked **(new)** were added by the author.

## Intent

A task can be archived and restored, but it can never be removed from the archive. The user wants to delete a task for good, and to use the archive from My Tasks as well. This extends R05 and replaces the non-goals "Permanent deletion" and "An Archived view in My Tasks" of the [restore design](2026-12-26-restore-archived-tasks-design.md).

## Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| A. Hide the task for good with `deleted_at` | Works for every task and keeps branch, pull request and AI quota records. The text of the task stays in the database | **Chosen by the user** |
| B. Remove the row | The data is gone, but its branches, pull requests and AI quota records must go too, or tasks with a branch cannot be deleted | Not chosen |

## Rules

| Case | Result |
| --- | --- |
| Owner or Admin with the access that archiving needs | Can delete an archived task, after a confirmation that says it cannot be undone |
| Member or Viewer | Sees no Delete. The API answers 403. A Member can still archive and restore |
| No read access to the repository, or the task is already deleted | 404 |
| The task is active, or its version changed | 409 `version_conflict` |
| The repository is disconnected or unavailable **(new)** | No Delete, as for Restore. The API answers 409 `repository_unavailable` |

- An archived task can be restored without a time limit. Nothing deletes archived tasks by itself.
- A deleted task leaves every task list and cannot be read, changed or restored in Refline.
- Deletion does not touch GitHub. A branch of the task stays on the Branches page as a branch of an archived task, so it can no longer be merged or deleted in Refline, only on GitHub **(new)**.
- The task number is not used again. Activity records `task.deleted`.
- My Tasks gets a List/Archived switch. Its archive holds the tasks assigned to the user, in every status, with the same actions and rules.

## API and data

- `POST /tasks/{task_id}/delete` takes `{"version": n}` with the CSRF token and answers 204. `DELETE /tasks/{task_id}` still archives.
- Migration 00024 adds the nullable `tasks.deleted_at`. A check allows it only on an archived task, so every query for active tasks already leaves deleted ones out.

## Release

Migration 00024, then the API, then the frontend. Undo in the reverse order. Undoing the migration brings deleted tasks back into the archive.
