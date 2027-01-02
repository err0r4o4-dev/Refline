# Board search and filters in the URL

Status: approved by the user on 2026-12-25, including the proposed items. Implemented and independently reviewed. `main` contains it. See the [plan](../plans/2026-12-25-board-filters-in-url.md).

Items marked **(proposed)** were decided by the author and approved by the user.

## Intent

The board keeps its search and filters in memory, so a reload clears them and a copied link shows the unfiltered board. The user wants a filtered view that can be shared and survives a reload (extends R06).

A person who is not signed in must also reach the filtered view after signing in. Today every sign-in ends at `/workspaces`.

## Goals

- Reload a filtered board, or open its link, and see the same search and filters.
- Return to the linked board or My Tasks page after sign-in.

## Non-goals

- Access without sign-in. A link carries filter values only. The API checks the session and permissions of the person who opens it, as today.
- Sort order and the Board/List choice in the URL **(proposed)**.
- A share button, saved views or short links.
- Returning to other pages after sign-in. They still lead to `/workspaces` **(proposed)**.

A redirect to another site, or a link that shows a task its reader may not see, is a failure of this design.

## Approaches

### Filter state

| Approach | Trade-off | Decision |
| --- | --- | --- |
| Read filters from the URL and change it with `history.replaceState` | The screen and the URL always agree. State moves out of `TasksPanel` and `WorkspaceHub` | **Chosen**, recommended by the author and approved with this design |
| Keep the current state and copy it to the URL | Smaller change, but the two copies can differ, for example after a click on Board in the sidebar | Not chosen |
| `router.replace` | Renders on the server and reads `/me` for each change, which counts toward its limit of 120 a minute | Rejected |

### Sign-in

| Approach | Trade-off | Decision |
| --- | --- | --- |
| A. Always end at `/workspaces` | No change to sign-in, but the person must open the link again | Not chosen |
| B. Return to the linked page | Convenient, but changes a security control | **Chosen by the user** |

For B, the destination is stored with the one-time OAuth state **(proposed)**. The API contract already has `return_to`, and the state binds the destination to one sign-in in one browser. A separate cookie would avoid a migration, but two sign-ins in different tabs could swap destinations.

## Behavior

```text
/workspaces/{id}/board?repository={id}&q=login&status=todo&priority=high&assignee={id}
```

| Parameter | Accepted value |
| --- | --- |
| `repository`, `task` | As today |
| `q` | 1 to 160 characters after trimming |
| `status` | `todo`, `in_progress`, `merged`, `done` |
| `priority` | `urgent`, `high`, `medium`, `low` |
| `assignee` | A UUID v7. Board only |

- An invalid or repeated filter value is ignored, and the other filters still apply.
- Search text enters the URL 350 ms after the last key, the same delay as today's request.
- Changes replace the current history entry, so Back leaves the board instead of undoing filters one by one **(proposed)**.
- Each filter change also writes the selected repository, so a legacy workspace with several repositories opens the right one. If the selected repository changes, the URL follows.
- Clear filters removes `q`, `status`, `priority` and `assignee`. It keeps `repository` and `task`.
- A click on Board or My Tasks in the sidebar opens that page without filters.
- My Tasks supports `q`, `status` and `priority`. A shared link shows the tasks of the person who opens it.
- If the assignee is not in the loaded members, the filter still applies and the control shows "Unknown member" **(proposed)**.
- The layout does not change. The Filter button already shows the number of active filters.

### Sign-in

| Situation | Result |
| --- | --- |
| Signed out, opens a board or My Tasks link | Sign in, then the linked page with its filters |
| Session expires while using the board, then Sign in | The same page with its filters **(proposed)** |
| Already signed in, opens `/login` with a destination | The destination |
| Destination is missing, invalid or too long | `/workspaces` |
| GitHub sign-in is cancelled or fails | The sign-in page, as today. The destination is lost, so the person opens the link again **(proposed)** |
| No access to the workspace | The existing error, without workspace data |

## Design

### Frontend

- One module parses and writes the filter parameters. `TasksPanel` reads them through `useSearchParams`. The task API needs no change.
- The search box keeps a local draft while typing. Clear filters and navigation reset the draft and cancel its pending update.
- Next.js applies `replaceState` to `useSearchParams` in a transition. Selects must not flash their old value, and quick successive changes must not overwrite each other.
- The section page passes its destination to `/login?return_to=...`. The sign-in form submits it in place of the fixed `/workspaces`.
- `auth-proxy.ts` accepts only the exact callback destination `/workspaces` today. It gains the same rules as the API.

### API

`returnPath` accepts `/workspaces`, or `/workspaces/{UUID v7}/board` and `/workspaces/{UUID v7}/my-tasks` with the parameters above. It rebuilds the path from the validated parts and never returns the input itself. It rejects:

- a scheme, host, fragment, backslash or control character
- an encoded path
- an unknown or repeated parameter, or an invalid value

The sign-in page uses the same rules first, so a bad link falls back to `/workspaces` instead of failing sign-in. Both languages share one list of test cases.

The limit is 2,048 characters after encoding, because 160 Thai characters alone need 1,440. The OpenAPI limit for `return_to` rises from 500 to 2,048.

### Database

`oauth_states.return_path` has a check that allows only `/workspaces`. A new migration replaces it with a check for the two path shapes and the length. The API validates the parameters.

The down migration first deletes pending states with another destination, then restores the old check. The people affected must start sign-in again. Rows expire after 10 minutes.

## Security and privacy

- Search text becomes visible in browser history, in copied links and possibly in hosting request logs. During sign-in it is also stored in `oauth_states`. The destination is not sent to GitHub, which receives only the random state.
- The destination must not be written to application logs.
- This changes a sign-in control, so it needs an **independent review** before release. The user must authorize the reviewer.

## Release and undo

Release in this order: migration, API, frontend. The old API rejects the new destinations, so a frontend released first would break sign-in from links. Undo in the reverse order.

## Acceptance

- Reload and a copied link restore every filter on Board and My Tasks, including Thai search text.
- The request and the controls match the URL after typing, Clear filters, a sidebar click, Back and Forward.
- Changing a filter causes no server render and no `/me` request.
- Sign-in from a filtered link and from a `?task=` link returns to that page.
- Go and TypeScript tests reject external, protocol-relative, backslash, encoded, unknown-section, unknown-parameter and oversized destinations.
- The database accepts the two new path shapes and rejects others. Migration up and down pass on a disposable database.
- A person without access sees no workspace data.
- The controls work by keyboard at 360, 390 and 1280 pixels.
- The quality gates in [AGENTS.md](../../../AGENTS.md#quality-gates) pass.

After approval, update the PRD (R06), OpenAPI, DATABASE, SECURITY and TODO with the implementation.
