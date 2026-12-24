# Deleting a branch that was not merged

Status — approved by the user on 2026-12-25, including the proposed items, and implemented. See the [evidence](../../PHASE_10_REVIEW.md).

Items marked **(proposed)** were decided by the author and approved by the user.

## Intent

Refline can delete only a merged branch. A branch that was created by mistake or abandoned stays in the task, holds the task back from Merged, and can be removed only on GitHub. The user wants to delete it in Refline.

This changes a safety rule of [Phase 10 step 4](2026-12-23-merge-through-pull-requests-design.md): until now, Refline never deleted unmerged work.

## Goals

- Delete a branch that Refline created and that was never merged.
- Show how many commits would be lost before anything is deleted.
- Make losing commits a deliberate act: the user types the branch name.

## Non-goals

- Deleting branches that Refline did not create, or several branches at once.
- Closing a pull request. The user closes it on GitHub first.
- Restoring a deleted branch.
- Deleting a merged branch that received new commits after its merge. It stays refused, because a squash or rebase merge makes the count of lost commits misleading **(proposed)**.

Deleting commits that the user was not shown and did not confirm is a failure of this design.

## Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| Only branches without commits | No work can be lost, but an abandoned branch stays | Rejected |
| All unmerged branches, with stronger confirmation when commits would be lost | Covers both cases, but work can be lost | **Chosen by the user** |

## Behavior

A commit counts as unmerged when it is in the branch but not in the branch's recorded base. The count comes from the existing GitHub comparison. A commit that exists only in some other branch still counts, so the warning can be too strict but not too weak.

| Branch | Confirmation |
| --- | --- |
| Merged, head unchanged | As today |
| Not merged, no unmerged commits | One click in the dialog |
| Not merged, with unmerged commits | The dialog shows the count and the latest commits, and the user types the branch name |
| Not merged, base branch is gone | The count is unknown. The dialog says so, and the user types the branch name |
| Already gone on GitHub | One click. Recorded as deleted without a call to delete it |

Deletion is refused when:

- the branch is the default branch
- an open pull request uses it as head or base, including its own
- its head differs from the head that the user saw. The dialog then loads the commits again and clears the typed name
- another operation on the branch has no confirmed result

A closed pull request that was not merged does not prevent the deletion.

Further rules:

- **Permissions.** The same as for a merged branch: Owner, Admin or Member, with push access on GitHub. This includes branches that another member created. The dialog names that member **(proposed)**. The alternative is to let only the creator, an Admin or an Owner discard commits.
- **Task status.** A deletion never moves a task. If the remaining branches are all merged, a person moves the task **(proposed)**. The merge already used its one automatic move.
- **Activity.** `branch.deleted` stays for merged branches. `branch.deleted_unmerged` records the others, so the team can see who discarded a branch.
- **Recovery.** GitHub offers no restore button for a branch without a pull request. The dialog says that Refline cannot restore the branch, and shows the last commit SHA after the deletion.

## Design

### API

`POST /api/v1/branches/{branch_id}/delete` keeps `head_sha` and gains the optional `confirm_name`.

The server decides whether a name is needed. It compares the branch again on every request and never trusts a count from the browser. A request from an older frontend has no `confirm_name`, so it can never discard commits.

| Code (409) | Meaning |
| --- | --- |
| `unmerged_commits` | New. Commits would be lost, or cannot be counted, and `confirm_name` is missing or different |
| `branch_changed` | New. The head differs from `head_sha` |
| `branch_in_use` | Also covers the branch's own open pull request |
| `pull_request_not_merged` | Removed, because it can no longer occur |

The dialog reads the head, the count and the commits from the existing `GET /branches/{branch_id}/merge`. No new read endpoint is needed.

### Service

`MergeService.Delete` keeps its order: check access, replay, reconcile, check, recheck access, reserve, delete once, record. Only the check in the middle has two paths, for merged and unmerged branches.

Before it treats a branch as unmerged, it looks on GitHub for a pull request that Refline missed. Otherwise a lost webhook would turn a merged branch into an unmerged one, and its merge would never be recorded.

GitHub cannot delete a branch only if its head matches. As in step 4, the head is read again right before the deletion, and a commit pushed within that one request can be lost.

### Data

Migration `00017` relaxes one check on `branch_actions`: a `delete` action no longer needs a pull request, but still needs `expected_sha`. A missing `pull_request_id` marks the deletion of an unmerged branch. The up migration changes no rows. The down migration must delete the action rows that the old check forbids. The branches keep `deleted_at`.

### Reusing a name **(proposed, separate decision)**

Today a name stays reserved after a deletion. A user who deletes a wrongly created branch will often want the same name again, and gets `branch_reserved`.

Proposal: migration `00018` replaces the unique constraint on (`repository_id`, `branch_name`) with a unique index over branches that are not deleted. Pull request events already ignore deleted branches and pull requests older than the branch.

The cost: once a name was reused, the down migration cannot restore the old constraint and stops with an error. The feature works without this part, so it is the last task of the plan.

### Interface

- The task's branch card offers **Delete branch** for every created branch without an open pull request.
- The dialog first shows a loading state, then one of the confirmations above. A failed load offers a retry and no deletion.
- The delete button stays disabled until the typed name matches exactly. Pasting is allowed.
- Text in Thai and English, existing motion tokens, reduced motion, keyboard use, and 360, 390 and 1280 pixels.

## Verification

- Go integration tests with a fake GitHub and a disposable database for every table row and refusal, a head that moves at each step, a lost answer, simultaneous requests and a missed merge.
- Migration up and down.
- Component tests and a browser check of the dialog.
- The project quality gates in `AGENTS.md`.
- An authorized independent review, because the change widens a destructive permission.

## Release

Each step needs the user's explicit approval: apply the migration, deploy the backend, then the frontend. Then delete one empty and one unmerged branch in a test repository.
