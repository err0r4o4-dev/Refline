# Branch commits design

Date: 2026-12-28. The user chose the approach and the task move in chat. Size: small change across database, API and frontend.

## Intent

A branch looked the same before and after someone pushed work to it. The user wants a pushed commit to turn the branch blue and to change its state.

## Behaviour

| Branch | Colour | Text |
| --- | --- | --- |
| No commit found | grey | No commits yet |
| Has commits, no pull request | blue | Has commits |
| Pull request open, closed or merged | unchanged | unchanged |

- A branch has commits when GitHub counts at least one that its base branch does not have. Local commits that are not pushed are invisible.
- When the first commit of a branch is found, its task moves from To do to In progress. Tasks in another status and archived tasks do not move.
- The result is final for the branch, so a person who moves the task back is not overruled. A second branch of the same task counts on its own.
- This departs from the mockup, which draws every branch without a pull request in grey. The text tells the two blue states apart, and the branch map keeps the inner dot for an open pull request only.

## Approaches

1. **Ask GitHub while a page is open (chosen).** Extends `POST /workspaces/{id}/merge-checks`. Works locally without changes to the GitHub App. Nothing changes while nobody has Refline open.
2. A `push` webhook. Faster and works without an open page, but needs a new App subscription and a public URL. It can be added later on the same columns.

## Design

- Migration 00021 adds `branches.has_commits` (default false) and `branches.commits_checked_at`. Two columns are needed because the time limits how often GitHub is asked.
- One request reads at most five branches with the caller's own token and push access: every 25 seconds for a branch younger than a day, else every 5 minutes. A branch with a merged pull request is not read. A failed read changes nothing and is repeated later.
- Storing the result and moving the task is one transaction that locks the workspace first. It skips a branch that another request has locked, because those requests lock in the other order.
- `Branch.has_commits` is added to the API. Board, Branches and Overview ask every 30 seconds while a branch without commits is shown and the user can change tasks.

## Release

Migration, API, frontend, in this order.
