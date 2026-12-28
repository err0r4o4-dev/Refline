# Task ID in branch names

Status: approach B and the format `REF-024.2` approved by the user on 2026-12-29. Items marked **(new)** were added by the author.

## Intent

A branch name should show which task it belongs to, and which branch of the task it is. This reverses the default of migration 00013, which left the task number out.

## Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| A. Change only the workspace template | No code, but no sequence, no capital letters and no help for typed names | Not chosen |
| B. The API works out the start of the name, the dialog fills it in and the user can edit it | Two people can get the same sequence when they open the dialog together. The full names still cannot be equal | **Chosen by the user** |
| C. The server locks the start and builds the name on creation | Always consistent, but changes the contract and removes free names | Not chosen |

## Format

| Branch of the task | Name |
| --- | --- |
| First | `feature/REF-024-google-login` |
| Second | `feature/REF-024.2-token-refresh` |

- The new placeholder `{task_id}` holds the full ID of the task, plus `.n` from the second branch on. The default template is `{type}/{task_id}-{slug}`. `{task_number}` works as before, without a sequence.
- `n` is one more than the number of branches of the task, or than its highest `n` if that is higher **(new)**. Deleted branches count. Failed and conflicting attempts do not.
- Capital letters and the dot are allowed only in the ID of the task itself. Everything else stays lowercase, because names that differ only in case collide in Git on Windows and macOS.
- A task without a type gets the name without the type, for example `REF-024-` **(new)**.
- Existing branches keep their names.

## Behavior

- `GET /tasks/{task_id}/branch-name` returns `{"prefix": "feature/REF-024.2-"}` to anyone who can read the branches of the task.
- The dialog shows the prefix until the user types. If the request fails, it shows `feature/` as before **(new)**.
- The AI proposes only the type and slug. The API removes an ID that the AI added and builds the full name from the template.
- A drafted pull request title leaves the ID out of the summary, because the title already starts with it.

## Data and release

Migration 00025 widens the name checks of `branches` and `branch_suggestions`, changes the default template, and moves workspaces that use `{type}/{slug}`. Custom templates stay. Release it before the API, then the frontend.

The rollback stops with an error while names with capital letters or dots exist. It does not rename or delete them.
