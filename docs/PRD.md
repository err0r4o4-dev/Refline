# Refline Product Requirements

Status — current requirements. R01 to R20 are implemented and verified with fake providers. Releases from one branch to another are the open second step of R20. [TODO](../TODO.md) records the live checks and releases that are still open.

## Product vision

Refline gives development teams one place to organize work and create consistent Git branches linked to tasks. A member can move from a task description to a reviewed branch name and create that branch without leaving the workspace.

## Users and roles

- **Owner** manages a workspace, membership, settings and repository connections.
- **Admin** manages the team, invitations and repositories.
- **Member** creates and updates tasks, generates branch names and creates authorized branches.
- **Viewer** reads permitted workspace and repository data.

The role matrix and GitHub access requirements are defined in [Security](SECURITY.md).

## Core requirements

| ID | Requirement | Acceptance criteria |
| --- | --- | --- |
| R01 | GitHub login | User signs in and lands in their accessible workspaces. Logout invalidates the session. |
| R02 | Workspace and onboarding | Owner can create a workspace via a modal and delete it from the workspace card details after confirmation. Deletion archives the workspace and retains tasks and activity history. A user can participate in multiple workspaces. |
| R03 | Repository connection | Creating a workspace permanently associates one public or private GitHub repository. Authorized Owner/Admin may reconnect an existing association through the GitHub App. Additional repository connections are rejected. Existing multi-repository workspaces retain their associations and history until their owners decide how to reorganize them. |
| R04 | Invitations and members | Owner/Admin selects GitHub username, read (pull) or write (push) access per repository and a separate workspace role in both manual and GitHub-managed workspaces, changes permitted member roles (preserved across GitHub synchronizations while repository access remains), and removes permitted members (revoking direct collaborator access on connected repositories in GitHub-managed workspaces). Refline tracks pending, accepted, expired and revoked invitations. Acceptance or GitHub synchronization verifies the authenticated GitHub identity and necessary access. |
| R05 | Task CRUD | Authorized members create and edit title, description, status, priority, assignees and due date within the workspace repository. Existing multi-repository workspaces retain task repository moves between their existing associations. The board and My Tasks have an Archived view with the same search and filters. A person who can archive a task can also restore it to the end of its old column, without a time limit. An Owner or Admin can delete an archived task for good after a confirmation. It then leaves Refline, while its branches on GitHub and its history records stay. |
| R06 | Task views | Kanban, List and My Tasks display consistent task state and show a branch line when a confirmed branch is available. The board shows the newest task first by default. The saved board order is a sort option and is needed to drag a card within its column. Search finds a task by its title, its complete ID or the name of a branch created from it. Search, filters, drag/drop and a status control support navigation and updates. The URL keeps search and filters for reloads and sharing with users who have access. Sign-in returns to a linked board or My Tasks page. |
| R07 | Branch suggestions | 9Router generates proposed branch names from task details, type and naming convention. User can regenerate or edit a proposal and enter a branch name manually. New names start with the task ID, for example `feature/REF-024-google-login`, and `feature/REF-024.2-token-refresh` for the second branch of the task. |
| R08 | Branch creation | User chooses an authorized base branch in the workspace repository that the branch rules (R20) let them use, reviews the name and explicitly creates it. Backend handles duplicates, access denied and uncertain outcomes. Multiple branches may link to one task. Legacy multi-repository workspaces retain their existing repository choices. |
| R09 | Branch navigation | Branch history and GitHub links display relevant created branches. Created branches offer a copyable switch command for the selected repository. |
| R10 | Activity | Workspace users see authorized task, membership, repository and branch events. Failed or pending external operations remain identifiable. |
| R11 | Themes and responsive UX | Light, Dark and System themes apply to the workspace canvas, panels and forms. The interface is available in English and Thai. The desktop sidebar can collapse to a rail and retains that choice. Input actions open dialogs or mobile sheets. Task details use a right panel on desktop and a responsive dialog or full page on smaller screens. |
| R12 | Settings | Authorized users manage workspace details and allowed naming convention. Personal profile can change theme preference. |

### Requirements since Phase 10

R13 to R17 come from the [Phase 10 design](superpowers/specs/2026-12-23-merge-through-pull-requests-design.md). R18 to R20 were added later, and their designs are linked in [TODO](../TODO.md).

| ID | Requirement | Acceptance criteria |
| --- | --- | --- |
| R13 | Merge | A merge needs the right of the branch rules (R20) for the base branch. Opening a pull request does not. A member with push access opens a pull request for a branch created by Refline with a reviewed English-drafted title and description, reviews its commits, files and conflicts, chooses an allowed merge method, reviews a required English-drafted merge commit title and message for merge commit or squash merges (omitted for rebase), and confirms the merge. Refline reports a merge only after GitHub confirms it, then moves the task to Merged (R18). If commits are pushed after the merge, the branch card shows how many are not merged, the task moves back (R18), and a member with push access can open and merge another pull request. |
| R14 | CI results | The merge dialog and task details show available CI results. A failure warns without blocking, unless GitHub blocks the merge. After merge, the task shows CI of the merge commit on the base branch. Overview shows a task-level CI result once on the newest merged row and lists affected Merged tasks under Needs attention. Branch-level styling requires a single confirmed source. |
| R15 | Merges outside Refline | A pull request merged on GitHub for a tracked branch updates its status in Refline. While the board, Branches or Overview is open, Refline also finds a merge without a pull request, which moves the task as in R18, and a branch deleted on GitHub, which does not move the task. A squash or rebase without a pull request, or a merge of commits that Refline never saw, is not detected. New commits on a merged branch are found by GitHub's push event, or within about 15 minutes by an open page for 14 days after the merge. An open page also finds a later merge of these commits. |
| R16 | Branch deletion and restore | An Owner, Admin or Member with push access can delete a branch that Refline created, if the branch rules (R20) allow it. A merged branch, or an unmerged one without commits of its own, needs one confirmation. If commits would be lost, or cannot be counted because the base branch is gone, the dialog shows them and the user types the branch name. A branch that is already gone on GitHub is recorded as deleted. Deletion is refused if the branch changed since the user saw it, has commits added after its merge, is the default branch or is used by an open pull request. The task and the Branches page both offer the deletion. The Branches page marks a branch that GitHub protects and offers no deletion for it. A deletion never moves the task. The name of a deleted branch can be used again. The same people can restore a branch that Refline deleted, in the same task and at the commit it had. Refline never restores another commit and never overwrites a branch on GitHub. A restore is refused if another branch uses the name, and it fails if GitHub no longer has the commit. If the last commit is not certain, the card says so and offers no restore. A restore never moves the task. |
| R17 | Notifications | Owner/Admin can send selected events to one Discord and one Slack channel. All events are off by default, and a delivery failure never affects a merge. |
| R18 | Merged status | When all branches of a task are merged, the task moves to Merged. It moves to Completed by itself when all CI of the merge commits passes, also while nobody has Refline open. With failed, missing or unreadable CI it stays in Merged, and a person who can edit the task can move it to Completed. A move while CI runs or has failed asks for confirmation. When a merged branch gets new commits, a task in Merged or Completed moves back to In progress, once for each merge, so a person who moves it again is not overruled. It stays out of Completed until these commits are merged and their CI passes. |
| R19 | First commit | When a branch gets its first pushed commit, it turns blue with the text "In development", and its task moves from To do to In progress once. Refline looks for the commit while the board, Branches or Overview is open. |
| R20 | Branch rules | The Owner decides for each repository who can use a branch as a base, merge into it and delete it. A rule covers one exact branch name, and Other branches covers the rest. Each right goes to Owner, to Owner and Admin, to Owner, Admin and Member, or only to named people. People can also be named in addition to the roles. A Viewer never has a right. Without saved rules every Owner, Admin and Member has all three rights. Everyone in the workspace who can read the repository on GitHub can read the rules, and a refused person sees who is allowed. A named right ends when the person leaves the workspace. The rules apply only to actions in Refline and only in this workspace. The settings say so and show whether GitHub reports a rule for each branch. |

## Tasks

| Field | Definition |
| --- | --- |
| id | Internal UUID v7 |
| display_id | Workspace-visible key, e.g. REF-024 |
| title | Required, 1–160 characters |
| description | Optional, maximum 6,000 characters |
| status | todo, in_progress, merged, done |
| priority | urgent, high, medium, low |
| task_type | Required for new tasks, one of feature, fix, hotfix, refactor, docs, test or chore. Existing tasks can remain unclassified until edited. |
| assignee_ids | Zero or more eligible workspace members |
| due_date | Optional calendar date |
| repository_id | Primary repository of the task |

Task numbers are allocated within a workspace and are stable. The workspace creation dialog generates the slug and visible task prefix from the workspace name. REF is the fallback prefix. The API also supports an explicit prefix when creating a workspace. Archived tasks are hidden from the active board and retain branch and activity history.

## Branch workflow

1. Open the task detail surface.
2. Use the workspace's connected repository and select an existing base branch. Legacy multi-repository workspaces may select an existing associated repository.
3. Use the selected task type as the initial branch type, with the option to override it, then generate a name using 9Router or type one manually. Unclassified tasks default to Automatic.
4. Review and edit repository, base branch and name.
5. Select Create branch and confirm the action in the modal.
6. Show created, pending, conflict or failed status.
7. On success, offer the command for a newly checked-out remote branch, assuming the correct local repository and remote named origin.

Example for `feature/REF-024-google-login`:

```sh
git fetch origin
git switch --track origin/feature/REF-024-google-login
```

If the local branch already exists, use `git switch feature/REF-024-google-login`. Use the repository context and validated branch name when displaying commands.

Default format is `<type>/<task-number>-<slug>`. Types are feature, fix, hotfix, refactor, docs, test and chore. The visible UI task number can be zero-padded without changing the stored number.

The MVP supports a workspace-level naming template with a validated limited placeholder set. The allowed grammar and replacement rules are specified in [Architecture](ARCHITECTURE.md).

## Key pages

| Surface | Function |
| --- | --- |
| Sign in | GitHub sign-in and errors |
| Onboarding | Create workspace and connect repository |
| Overview | Task summaries, branch map, items that need attention and recent activity |
| My tasks | Assigned tasks in the workspace repository; legacy workspaces may select among existing associations |
| Project board | Kanban, list and archive, filter, search, task detail |
| Branches | Branches on GitHub, and branch operations created from Refline with their task and status |
| Members | Membership, invitations, roles |
| Activity | Workspace activity feed |
| Settings | Workspace naming, branch rules, Discord and Slack notifications, status and reconnection of the bound repository under Integrations, and profile theme |

## Interaction requirements

Popup forms are the standard for all create/edit actions. Use centered dialogs on desktop and accessible sheets or full-screen dialogs on mobile. Quick read-only task detail can use the right panel. Destructive actions use confirmation dialogs. Show inline errors, pending state, retry when safe and completion feedback.

## Excluded from MVP

AI code generation, commit message generation, automated commit, push commands, automated push, pull request review and AI code review are outside the agreed scope. Opening and merging pull requests for branches created by Refline was added in Phase 10. Automatic merging, merge queues and resolving conflicts inside Refline remain excluded. Realtime collaboration, comments, sprint management, calendar and analytics are future candidates.

## MVP release acceptance

A team can authenticate, connect a repository, invite a colleague, create and assign a task, change its status, generate a valid branch name, create an authorized branch and copy the switch command. A user without the necessary rights cannot alter another workspace or bypass repository access. Both themes and mobile workflows function. Local and integration tests, security review and deployment checks meet the requirements in [Plans](PLANS.md).

## Open implementation decisions

- The selected 9Router model identifier is `LLM-Model`. Confirm actual instance endpoint compatibility without exposing credentials before live integration.
- Verify GitHub App permissions and invitation behavior against repository ownership and organization policy.
- Decide on the move from Vercel and Neon to the VM, and confirm the hosting budget.
