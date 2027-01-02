# Release and branch rules

Status: approved by the user on 2027-01-02, including the items marked **(proposed)**. Step 1 is implemented with the [plan](../plans/2027-01-02-branch-rules.md), and `main` contains it. Step 2 is open.

The user chose a Release feature with settings, rules per branch, and rights for named people as well as roles. Items marked **(proposed)** were decided by the author.

## Intent

Refline merges a task branch into its base branch and stops there. Work that is merged into `develop` has to be released to `main` on GitHub, and Refline does not show which tasks are released. The user wants to release from Refline, to configure the branches involved, and to decide who can do what with each branch.

Two facts shape the design:

- Today every Owner, Admin and Member with push access can merge a task branch into any base branch, `main` included. Only the workspace role is checked, never the branch. A rule for releases alone would leave this path open.
- Refline can only control what is done through Refline. A person with push access can still push or merge on GitHub, unless a GitHub rule prevents it. See [Limits of enforcement](#limits-of-enforcement).

## Goals

- Release a configured source branch to a configured target branch, for example `develop` to `main`, through a pull request.
- Show the commits, tasks, conflicts and CI of a release before it is confirmed.
- Set for each branch who can use it as a base, merge into it, release into it and delete it, by role and by person.
- Apply the rules to task merges as well as releases.
- Show which tasks are released.

## Non-goals

- Changing branch protection or rulesets on GitHub.
- Running deployments or database migrations.
- More than one release path per repository, such as `develop` to `staging` to `main`.
- Rules with name patterns, such as `release/*`.
- Approvals by a second person, scheduled releases, version numbers, tags and GitHub Releases.
- Merging the target back into the source. Refline only warns.
- Discord and Slack messages about releases. This can follow later.

## What would make this a failure

- A release that the user did not confirm, or with commits the user did not see.
- A person who releases or merges through Refline against a rule.
- `develop` deleted after a release.
- A task shown as released when its work is not in the target.
- Owners believing that Refline protects `main` from direct changes on GitHub.

## Approaches

### Enforcement

| Approach | Trade-off | Decision |
| --- | --- | --- |
| A. Refline checks its own rules and warns when GitHub may allow direct changes to the release target | No new GitHub permission. Does not stop changes made directly on GitHub | **(proposed)** |
| B. Refline also writes the rules to GitHub | Covers direct changes. Needs repository administration, can conflict with existing rules, and available options depend on the GitHub plan and account type | Not chosen. Can be added later |
| C. Only GitHub rules | Nothing to build, but no rights per action in Refline and no explanation before an action fails | Not chosen |
| D. GitHub lets only the Refline App change the target, and Refline merges as the App | Would close the direct way and keep rights for named people. Refline would act with its own rights instead of the person's, which changes the security model, and GitHub would show the App as the one who merged. Not verified for repositories of a personal account | Not chosen. Needs its own design and review |

### Rights

| Approach | Trade-off | Decision |
| --- | --- | --- |
| A. A lowest role per action, plus named people | One Member can release without becoming an Admin | **Chosen by the user** |
| B. Roles only | Simpler, but releasing needs a higher role with other rights | Not chosen |

### Storing a release

| Approach | Trade-off | Decision |
| --- | --- | --- |
| A. Separate tables for releases | Some code resembles branch merges. Task rules and branch deletion cannot affect `develop` | **(proposed)** |
| B. Treat `develop` as a branch of a hidden task | Reuses more code, but `develop` could then move tasks, be counted or be deleted like a task branch | Not chosen |

## Branch rules

Settings gets a tab **Branch rules** for the connected repository. A legacy workspace with several repositories selects one first.

```text
Release     From [ develop v ]  to [ main v ]

! GitHub has no rule for main. People with push access can change it
  outside Refline.                               [ Open GitHub settings ]

Branch           Use as base   Merge into    Release into   Delete
main             Admin         Admin         Owner +1       -
develop          Member        Member        -              -
Other branches   Member        Member        -              Member
                                                   [ Add branch ]
```

Selecting a cell opens a dialog:

```text
Release into main
Role      ( ) Owner  ( ) Owner and Admin
          ( ) Owner, Admin and Member  ( ) Only the people below
People    [ somchai x ]  [ Add a person v ]
```

### Actions

| Action | Covers |
| --- | --- |
| Use as base | Creating a task branch from this branch |
| Merge into | Merging the pull request of a task branch into this branch |
| Release into | Opening and merging the release pull request. Only for the release target |
| Delete | Deleting this branch, if Refline created it for a task |

Opening a pull request for a task branch needs no rule, because it does not change the base branch. Restoring a deleted branch keeps its current check.

### Evaluation

1. Workspace membership, the role matrix and GitHub access are checked as today. A rule never replaces them. A Viewer can therefore do none of these actions, even when named, and everyone needs push access on GitHub.
2. The rule with the exact branch name applies. Without one, **Other branches** applies.
3. The action is allowed if the person has at least the chosen role **or** is named.

Defaults, so that nothing changes until an Owner edits a rule:

| Action | Default |
| --- | --- |
| Use as base, Merge into, Delete | Owner, Admin and Member |
| Release into | Owner only **(proposed)** |

When the Owner first selects a release target that has no rule, the form fills in Admin for its **Use as base** and **Merge into**. The Owner sees this before saving and can change it **(proposed)**.

### Rules about the rules

- Only the Owner can change rules and the release path **(proposed)**. An Admin who could change them could grant themselves the right to release. Every member with access to the repository can read them.
- A right for a named person ends when that person leaves the workspace. It does not return if they join again.
- A changed rule applies at once, also to open pull requests and to branches created earlier.
- The default branch, the release source and the release target can never be deleted in Refline, whatever the rule says.
- At most 20 named branches per repository, 20 people per action and 150 named rights per repository. The last limit keeps a save within the request limit of 16 KB. It was added with the plan.
- A rule stays when its branch disappears from GitHub. Settings marks the branch as missing.

### Limits of enforcement

Checked on 2027-01-02 against the code, the GitHub documentation and the repository `err0r4o4-dev/Refline`, where `main` and `develop` have no protection and no ruleset.

- Refline acts with the token of the person. GitHub rules therefore also apply to releases through Refline, and Refline cannot release for a person whom GitHub refuses.
- "Protected" on GitHub does not mean that direct pushes are blocked. A branch protection rule with default settings only blocks force pushes and deletion, and does not apply to repository administrators.
- Requiring a pull request stops direct pushes, but anyone with push access can still merge a pull request on GitHub.
- Repositories of a personal account cannot limit pushes to named people with branch protection. That needs an organization. A ruleset can restrict updates to people who may bypass it, such as repository administrators. A named Member without that right could then not release through Refline either.
- Private repositories on GitHub Free have neither branch protection nor rulesets.

So on a personal account, a right for a named Member and a full lock on GitHub exclude each other. The settings tab explains this next to the warning, which has these states:

| GitHub reports | Text |
| --- | --- |
| No rule for the target | People with push access can change it outside Refline |
| A rule, but no proof that it limits direct changes | GitHub has a rule for this branch. Check that it limits who can change it |
| No answer | Protection could not be read |

Refline never shows that the target is fully protected, because it cannot prove this with the person's token.

## Release flow

The Branches page gets a tab **Release**. Without a release path, it explains the feature, and the Owner gets a link to Branch rules.

```text
develop -> main                                    [ PR #35 open ]
12 commits · 3 tasks · CI passed · No conflicts
------------------------------------------------------------------
Tasks     REF-021 Google login
          REF-024 Filter tasks
          REF-025 Fix loading state
          + 2 commits without a task
! Merging into main can start a deployment. Refline does not run
  database migrations.
------------------------------------------------------------------
[ Open on GitHub ]                          [ Review and release ]
```

1. **Nothing to release.** The source has no commits that the target lacks. The tab shows the last release.
2. **Ready to open.** The tab compares the branches and lists commits and tasks. **Open release pull request** opens a dialog with an editable title and description. The title starts as `release: <date>` and the description lists task IDs and titles. The dialog says that the text is visible to everyone who can read the repository. Task descriptions are never sent.
3. **Checking.** Conflicts and CI are read as in the merge dialog. An open pull request from the source to the target that was created on GitHub is adopted.
4. **Review.** The dialog shows commits, files, tasks, CI and conflicts for one exact commit.
5. **Confirm.** The button says **Release to main**. Refline always uses a merge commit, so that both branches keep a common history.
6. **Released.** The tab shows who released, when, and which tasks. The source branch stays.

A person without the right sees the same information with disabled buttons and the text of who can release.

### Problems

| Case | Result |
| --- | --- |
| Conflict | No release. The text says to merge the target into the source and resolve it there |
| CI failed, is running or is missing | Warning. The release stays possible unless GitHub blocks it, as for task merges |
| New commits after the review | 409 `head_changed`. The user reviews again |
| The right, membership or push access was withdrawn meanwhile | Checked again just before the merge, then 403 |
| GitHub blocks the merge | The release stays open, with the GitHub reason `merge_blocked` |
| The repository does not allow merge commits | No release. The text names the GitHub setting |
| GitHub deletes head branches after a merge, and the source is not protected | No release, because GitHub could delete `develop`. The text names the GitHub setting. If the setting cannot be read, a warning appears instead |
| The answer of GitHub is lost | The result stays unknown until Refline has read it from GitHub. The merge is never repeated blindly |
| The pull request is merged or closed on GitHub | Found by the webhook, or when the tab is opened |
| The source or target no longer exists | No release. The Owner is asked to change the release path |
| The release path changes while a release pull request is open | Refused until that pull request is merged or closed |
| The target has changes that the source lacks, for example a hotfix | Warning with a link to the comparison on GitHub. The merge commits of earlier releases do not count, because the warning depends on changed files |

## Released label

A task shows **Released** when all its branches are merged, as in R18, and the newest merged work of each one is in the release target:

- a branch merged into the source counts after a release that contains it
- a branch merged directly into the target, such as a hotfix, counts at once
- a branch merged into any other base never counts

The label is separate from the status. A release does not move a task between columns, and CI still decides between Merged and Completed.

Refline finds the tasks of a release by looking for the recorded merge commit of each task branch among the commits of the release pull request. GitHub lists at most 250 commits of a pull request. In a larger release, the tab says that the task list is incomplete, and a task that was not found gets no label. Work released before this feature also gets no label. Both cases avoid a false "Released".

## API

| Endpoint | Purpose | Access |
| --- | --- | --- |
| `GET /repositories/{repository_id}/branch-rules` | Rules, release path, GitHub protection of the named branches, and the actions the caller may do | Member with repository access |
| `PUT /repositories/{repository_id}/branch-rules` | Replace rules and release path, with `version` | Owner |
| `GET /repositories/{repository_id}/release` | Comparison, tasks, open pull request, checks, warnings and last release | Member with repository access |
| `POST /repositories/{repository_id}/release/pull-request` | Open or adopt the release pull request | Right to release |
| `POST /repositories/{repository_id}/release/merge` | Merge the reviewed `head_sha` | Right to release |

- Both POST requests need the CSRF token and an `Idempotency-Key`, and count towards the existing `branch_merge` limit.
- An outdated `version` answers 409 `version_conflict`.
- A refusal by a rule answers 403 `branch_rule_denied`, so that the page can name the rule. It is returned only to people who may read the rules.
- The existing endpoints to create, merge and delete a branch can answer the same code. Their requests do not change.

## Data

Migration 00027, branch rules:

| Table | Content |
| --- | --- |
| `repository_branch_settings` | One row per repository: `version` |
| `branch_rules` | Repository, branch name (null for Other branches), lowest role to use as base, merge and delete: `owner`, `admin`, `member` or `none`. One rule per repository and name |
| `branch_rule_people` | Rule, action, user, `created_at` |

Migration 00028, releases. It also adds the release source and target (both or neither, and different) to `repository_branch_settings`, and the lowest role to release to `branch_rules`:

| Table | Content |
| --- | --- |
| `releases` | The release pull request: source, target, number, state, head, merge commit, who and when. At most one open per repository |
| `release_actions` | Durable attempts to open or merge, like `branch_actions`. At most one unresolved per repository |
| `release_branches` | The task branches in a release, with the commit that was released |

- All tables carry `workspace_id` with composite foreign keys. No row from before this feature changes.
- A named right counts only if its `created_at` is not before the person's current `joined_at`. This ends the right on every path that removes a member, including GitHub synchronization.
- Activity records `branch_rules.updated` with the changed rules, and `release.opened`, `release.merged` and `release.merge_failed`.

## Enforcement

- One function in the backend evaluates a rule. Create, merge, delete and release all use it. The page only uses the result to disable buttons.
- The rule is checked before the work on GitHub starts, and again in the transaction that reserves the attempt. Saving rules takes the same workspace lock, so a change cannot slip between the check and the reservation.
- A repeated request with a known `Idempotency-Key` still returns its recorded result after a rule change, but never starts a new attempt.
- All GitHub calls use the person's own token. Refline never bypasses a GitHub rule.
- The `pull_request` webhook also matches the release path of a repository. Pull requests from forks are ignored.

## Interface

- Text in English and Thai. Both themes, and 360, 390 and 1280 pixels. On narrow screens, each rule is a card instead of a table row.
- Dialogs, loading, success and error states use the existing motion tokens and support reduced motion.
- A disabled action always has its reason as visible text, not only in a tooltip.

## Delivery

Each step can be released on its own.

| Step | Content | Order |
| --- | --- | --- |
| 1 | Branch rules for create, merge and delete, and the settings tab. The **Release into** column and the release path appear in step 2 | Migration 00027, API, frontend |
| 2 | Release tab, release path and Released label | Migration 00028, API, frontend |

Undo in the reverse order. Undoing step 1 removes the rules, so every Member can merge into every branch again. Undoing step 2 removes the release history in Refline. Pull requests and merges on GitHub stay.

Implementation also updates PRD (R20 Branch rules, R21 Release), SECURITY, DATABASE, ARCHITECTURE, DESIGN_SYSTEM, OpenAPI and TODO.

## Verification

- Unit tests for each role, action and named right, with and without a rule.
- Database tests for a rule change during a merge, a person who leaves and rejoins, two simultaneous releases, and isolation between workspaces.
- Fake GitHub tests for every row of the Problems table.
- Browser scenario: set rules, be refused, release, and see the label.
- **Independent review before production**, because this changes authorization.
- Live checks in a test repository, with separate approval: one release, one blocked by a GitHub rule, and one merged on GitHub.

## Left to the builder

Package layout, query shape for the label on the board, exact texts, and how to share code between branch merges and releases without changing the behavior of branch merges.

## Confirmed by the user

1. Refline checks its own rules and only warns about protection on GitHub. People with push access can still change `main` on GitHub.
2. Only the Owner changes rules, and by default only the Owner releases.
3. Releases always use a merge commit.
4. Refline refuses a release while GitHub could delete the source branch afterwards.
5. Branch rules come first, then releases.
