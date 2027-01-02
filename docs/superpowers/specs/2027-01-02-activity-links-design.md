# Open the subject of an Activity event

Status: approach A and the destinations approved by the user on 2027-01-02. Items marked **(new)** were added by the author.

## Intent

Activity says what happened, but the user has to find the task or page by hand. Selecting an event opens what it is about. Events without a destination stay plain text. This extends R10.

## Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| A. The Activity API returns `task_id` | Real links that open in a new tab, and the page knows beforehand which events have a destination. The API must be released first | **Chosen by the user** |
| B. The frontend looks up the task on click | No API change, but the user waits and may only then learn that the task is gone | Not chosen |

## Destinations

| Event | Opens |
| --- | --- |
| Task | Project board with the details of the task |
| Branch, pull request, merge | The task of the branch |
| `branch_rules.updated` | Settings > Branch rules |
| Other repository events | Settings > Integrations |
| Notification | Settings > Notifications |
| Workspace | Settings > General |
| Member joined, role changed | Members |
| Invitation | Members > Invitations |
| Deleted task, removed member, label, event whose resource the user cannot read | Nothing, plain text |

- The links work on the Activity page and in Recent activity on Overview.
- A link to an archived task opens the Archived view with the details of the task. Before, the board opened and showed nothing. This also applies to links from elsewhere.

## API

- `Activity.task_id` is a required, nullable UUID. It is null when the event is not about a task or branch, the task is deleted, or the user cannot read the repository the task is in now.
- A task may have moved since the event, so its current repository is checked too **(new)**. With one repository per workspace this needs no further GitHub request.
- No migration.

## Interface

- The whole row is one link with hover, press and focus feedback and an arrow. The arrow moves only without reduced motion. Plain rows keep the space of the arrow, so the times stay aligned **(new)**.

## Release

The API, then the frontend. An old frontend ignores the field. A new frontend with an old API shows task and branch events as plain text. Undo in the reverse order.
