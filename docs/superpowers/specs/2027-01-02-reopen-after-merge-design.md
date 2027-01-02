# New commits after a merge move the task back

Status: approved by the user on 2027-01-02, including the proposed items. Implemented and verified locally on 2027-01-02. Not released, and not tried on GitHub.

Items marked **(proposed)** were decided by the author and approved by the user.

Size: small change across database, API and frontend.

## Intent

A merged branch can get new commits. Refline already shows them on the branch card and can merge them through another pull request, but the task stays in Merged or Done. The board then says that the work is finished while it is not. The user wants the status to move by itself.

## Goals

- Move the task from Merged or Done to In progress when its merged branch gets new commits.
- Do this also while nobody has Refline open.
- Keep the task out of Done until the new commits are merged and their CI has passed.

## Non-goals

- Moving a task in To do. Someone put it there by hand after the merge.
- Moving archived tasks.
- Opening the next pull request automatically.
- Using the push event for the first commit of a branch or for merges without a pull request **(proposed)**. The current comparison keeps doing that.

A task that is moved back repeatedly against a person's decision, or without new commits, is a failure of this design.

## Behaviour

| Event | Task |
| --- | --- |
| New commits on a merged branch, task in Merged or Done | Moves to In progress, recorded in Activity without an actor |
| More commits before the next merge | Does not move again, also if a person moved it by hand |
| The new commits are merged | Merged, then Done after CI passed, as today |
| CI of the first merge passes while new commits are not merged | Stays in In progress |
| Another branch of the task is merged meanwhile | Stays in In progress until all branches are merged |
| A branch is pushed again after GitHub deleted it on merge | Counts as new commits **(proposed)**. Repositories that delete merged branches automatically need this |
| Branch recorded as deleted in Refline | Ignored, because its name can belong to another branch |
| A branch with known new commits is deleted on GitHub | Recorded as deleted by an open page. Does not move the task, but no longer holds it back (added on 2027-01-02) |
| A deleted branch is restored at its merged commit | Counts as merged again, and the next push counts as new commits (added on 2027-01-02) |

## Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| Compare merged branches while a page is open | No GitHub App change, but late, and nothing happens while nobody looks | Kept as the fallback |
| `push` webhook | Almost immediate and works without a user, but the App needs another subscription | **Chosen by the user** |
| Move when the next pull request opens | Smallest change, but the status is wrong until then | Not chosen |

For Done, the user chose to move the task back. Leaving Done alone would make the feature rarely visible, because a task leaves Merged as soon as CI passes.

## Design

### Data

Migration `00028`, additive only:

- `pull_requests.new_work_at timestamptz`, allowed only for merged rows: when Refline first learned of commits after this merge. It is set once. The next merge is another row, so each merge can move the task back once. Only a restore at the merged commit clears it, because the earlier commits are then gone.
- `branches.reopen_pending boolean NOT NULL DEFAULT false`: the move has not been applied yet. It has the same purpose as `merge_move_pending`.

A branch counts as merged for its task only if its current merged pull request has no `new_work_at`. A deleted branch still counts, so lost commits do not hold back the task. A branch that was merged without a pull request keeps using `merged_at`, which new commits already clear.

Tasks are not moved by the migration. The fallback can move a task whose branch already has unmerged commits, if the merge is at most 14 days old **(proposed)**.

### Push event

1. `plan` accepts `push` for `refs/heads/*` if the event does not delete the branch and at least one commit is `distinct`, which means new to the repository. Everything else is ignored without a database write. A branch that only fast-forwards to its base has no such commit.
2. In the delivery transaction, lock the matching branches by installation, repository and name, as pull request events do. Continue only if the branch is merged, `after` is not its merged head, and `repository.pushed_at` is later than the merge. The time check stops a late delivery of an old push from moving the task.
3. Store `new_work_at`, or clear `merged_at` and set `work_sha` for a merge without a pull request. Set `reopen_pending`.
4. After the commit, the existing settle step takes the workspace lock, clears the marker and moves the task if its branches are still not all merged. If the next merge arrived in between, the task moves to Merged and waits for its CI, so it does not stay in Done. The same happens when a second merge is stored before any report of the new commits. An interrupted move is finished by a later request.

`pushed_at` can be a number, a text or empty. Without a usable time, the event changes nothing and the fallback decides.

The signed event itself is enough, so the server needs no GitHub request, no new token and no wider permission. This differs from CI, where one event describes only part of the result.

### Fallback

`POST /workspaces/{id}/merge-checks` also compares merged branches, with the caller's token and push access. It reuses `pushedSince`, which ignores the old commits of a squash or rebase. A merged branch is read every 15 minutes, for 14 days after its merge **(proposed)**. Once new commits are known, the reads go on without a time limit, only to find the pull request that merges them (changed after the review) or the deletion of the branch (changed after a bug report on 2027-01-02). They share the limit of five branches per request. Branches that are not merged go first, so finding first commits does not become slower. A branch that is gone before new commits are known, or that is unreadable, changes nothing.

The result is stored only if the pull request that was compared is still the newest merge of the branch.

### API and interface

- Add `has_new_commits` to `Branch` in `docs/openapi.yaml`. This is an additive change.
- Show such a branch as **New commits** in the blue of open work, and list it with open branches instead of merged ones. The icon and text carry the meaning as well as the colour.
- Add the Activity action `task.reopened`: "moved a task back to In progress after new commits", in English and Thai.
- Pages with a recently merged branch keep sending the fallback request.
- No new control is added. The changed label uses the existing motion tokens and reduced-motion rules.

### Documents

Update R13, R15 and R18 in `docs/PRD.md`, and `ARCHITECTURE.md`, `DATABASE.md`, `SECURITY.md`, `CLOUD_DEPLOYMENT.md` and `TODO.md`. `PHASE_10_REVIEW.md` lists "a push alone does not move the task" as a limit, which ends with this change.

## Known limits

- Merging the base into the branch after a squash creates a merge commit. It counts as a new commit, so the task moves back although no work was added. The branch card counts it the same way today.
- If the new commits are removed again, or reach the base without a pull request, the task stays in In progress until a person moves it. The branch keeps the label New commits and counts as unmerged until another pull request of it is merged or the branch is deleted.
- A push in the same second as the merge, a payload over 5 MB and a lost event are left to the fallback.
- The fallback does not see a push later than 14 days after the merge. The event has no such limit.

## Verification

- Go tests for event filtering: tags, deletions, no distinct commit, each form of `pushed_at`, a wrong signature.
- Integration tests with a disposable database and a fake GitHub: each row of the behaviour table, repeated and late deliveries, an interrupted move, a second merge at the same time, several branches, a squash merge, another workspace or installation, a merge without a pull request, and a viewer who cannot trigger the fallback.
- Migration up and down.
- Frontend tests for the new state, and a browser check at 360, 390 and 1280 pixels, in both languages and themes, with reduced motion.
- The quality gates in `AGENTS.md`.

## Release

Each step needs the user's explicit approval:

1. Apply the migration, then deploy the backend, then the frontend.
2. Subscribe the GitHub App to `Push`. The last recorded check, on 2026-12-24, found that `Pull request`, `Check suite` and `Status` were not subscribed either. Without `Pull request`, a merge made on GitHub can reach Refline late, and a push before that is left to the fallback.
3. Push to a merged branch in a test repository and see the task move.

Until step 2, only the fallback works.

## Left to the implementation plan

Query and function names, the order of due branches, and the exact Thai label.

## Sources

- [GitHub push event](https://docs.github.com/en/webhooks/webhook-events-and-payloads#push)
- [Octokit push event schema](https://github.com/octokit/webhooks/blob/main/payload-schemas/api.github.com/push/event.schema.json): `distinct`, `deleted`, `after` and the forms of `pushed_at`
