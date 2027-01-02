# Restore a deleted branch

Status: approved by the user on 2026-12-26, including the proposed items. Implemented on 2026-12-26 with fake providers only ([evidence](../../PHASE_10_REVIEW.md#restoring-a-deleted-branch-2026-12-26)). `main` contains it.

The user asked on 2026-12-26 whether a deleted branch can come back, and then asked for a separate design. Items marked **(proposed)** were decided by the author.

## Intent

Refline can delete a branch but not bring it back. A person who deletes the wrong branch must restore it from the pull request on GitHub, or find the last commit and use git. Refline already knows the branch, its task and usually its last commit, so it can offer this itself (extends R16).

## Goals

- Create a deleted branch on GitHub again, at the commit it had when Refline deleted it.
- Keep it in the same task, with its creator and pull requests.
- Say clearly when a restore is not possible.

## Non-goals

- A guarantee. GitHub can remove commits that no branch or pull request uses, and gives no fixed time for this. The typed name before a deletion that loses commits stays.
- Restoring branches that Refline did not create or did not record as deleted, or several branches at once.
- Reopening a pull request, or moving the task.

Restoring a different commit than the one that was deleted, or overwriting a branch that exists on GitHub, is a failure of this design.

## What exists today

- `branch_actions.expected_sha` holds the commit that the user saw. For a branch that was already gone from GitHub and had no merge, the server compared nothing, so this commit can be older than the last one. The stored data cannot tell these two cases apart.
- A deleted branch releases its name (migration 00018), so another branch can use it.
- `CreateBranchRef` creates a branch at a given commit and never overwrites one.

## Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| A. Restore the same record as a new action of kind `restore` | Keeps the task, creator, pull requests and Merged state. A lost answer is confirmed by reading GitHub, as for a deletion. Needs a migration, and a rule for pull requests opened in the meantime | **Recommended** |
| B. Create a new branch record from the saved commit | Reuses the creation code. A merged branch would look unmerged, and a lost answer stays Unknown and keeps the name reserved | Not recommended |
| C. Only show the last commit and a git command | No migration. The user still leaves Refline, and needs a local clone | Fallback |

## Behavior

```text
fix/024-login                      [Deleted]  [#12 Closed]
[Open task]  [Restore branch]
```

The button opens a dialog with the branch name and the short commit, and one confirmation. It is on the card in the task and on the Branches page.

| Case | Result |
| --- | --- |
| The name is free on GitHub and the commit still exists | The branch is created at that commit. The card shows Created again |
| GitHub already has the branch at the same commit, for example restored there | Recorded as restored without a call to create it |
| GitHub has the branch at another commit | Refused, `branch_exists`. Nothing is overwritten |
| Another Refline branch uses the name | Refused, `branch_reserved` |
| GitHub no longer has the commit | Refused, `commit_unavailable` |
| A GitHub rule forbids creating the branch | Failed, `github_rejected` |
| The last commit is not certain | No button. The card says that the last commit is unknown |

Further rules:

- **Permissions.** The same as for a deletion: Owner, Admin or Member, with push access on GitHub, while the task is not archived. A person can restore a branch that someone else deleted **(proposed)**.
- **Task status.** A restore never moves the task. An unmerged branch counts again when Refline decides whether all branches are merged **(proposed)**.
- **Pull requests.** The branch keeps the ones it had. Refline ignores a pull request that was opened and ended while the branch was deleted, because it belongs to another branch with that name **(proposed)**.
- **Activity.** `branch.restored` and `branch.restore_failed`.

## Design

### API

`POST /api/v1/branches/{branch_id}/restore` with `Idempotency-Key` and `head_sha`, the commit that the user saw. It answers with the existing `BranchActionResult`. `Branch` gains `restorable_sha`, which is null when a restore is not possible. The server uses its own stored commit and refuses the request if `head_sha` differs.

### Service

`MergeService.Restore` follows the order of a deletion: check access, replay, reconcile, read GitHub, recheck access, reserve, create once, record. An unknown result counts as restored only when the branch on GitHub is at the expected commit or has it in its history (the second case was approved by the user on 2026-12-26, after the independent review).

GitHub answers a missing commit, an existing branch and a forbidden name with the same status, 422. After such an answer the server reads the branch and then the commit to name the reason.

### Data

Migration `00020`:

- `branches.deleted_sha`, nullable. It is set only if the server read that commit on GitHub during the deletion, or the merge recorded it, and only by the request that deleted the branch (changed after the independent review). `restorable_sha` comes from it.
- `branches.restoring`. A running restore holds the name of the branch, so a creation cannot take it before GitHub answers. Added during implementation. The rule about pull requests reads the times of earlier deletions and restores from `branch_actions`, so it needs no columns.
- `branch_actions.kind` also allows `restore`, which needs `expected_sha`.

Existing merged deletions get `deleted_sha` from their pull request. Existing unmerged deletions stay without it, because their commit is not certain **(proposed)**. The down migration removes the `restore` actions and the new columns. Restored branches stay restored.

### Interface

- The deletion dialog no longer says that Refline cannot restore the branch. It says that a restore can be tried while GitHub still has the last commit.
- Thai and English, existing motion tokens, reduced motion, keyboard use, both themes, and 360, 390 and 1280 pixels.

## Verification

- Go integration tests with a fake GitHub and a disposable database for every row of the table, permissions, a lost answer, simultaneous restores, and a name taken between the check and the call.
- Migration up and down, with existing merged and unmerged deletions.
- Component tests, the browser scenario and the quality gates in `AGENTS.md`.
- An authorized independent review, because the feature writes to GitHub and changes a migration with existing data.
- Before release, with separate approval: restore one merged and one unmerged branch in a test repository. The answers of GitHub for a missing commit are inferred until then.

## Release

Apply migration 00020, deploy the backend, then the frontend. Each step needs the user's approval.
