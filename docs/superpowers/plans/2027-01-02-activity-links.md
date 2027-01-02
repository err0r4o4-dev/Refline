# Activity Links Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Selecting an Activity event opens the task or page it is about.

**Architecture:** The Activity list resolves the task of each task and branch event and returns it as `task_id` after the access checks. The frontend derives one link per event from `task_id`, `resource_type` and `action`.

**Tech Stack:** Go, pgx, sqlc 1.31.1, OpenAPI, Next.js, TypeScript, Vitest

**Spec:** [Activity links design](../specs/2027-01-02-activity-links-design.md)

## Global Constraints

- No migration and no new dependency. Generate `backend/internal/database/sqlc/` and `frontend/src/lib/api-types.ts`; do not edit them by hand.
- No Git commits unless the user asks for them.
- Motion: 100-300ms, only color, opacity and transform, no movement with reduced motion.

## Review Focus

- The task moved to a repository the reader cannot open: `task_id` is null (Task 1).
- The task was deleted after older events: all its events lose the link, branch events included (Task 1).
- The task was archived by someone else while an older copy is cached: the link still opens the archive (Task 3).
- A redacted event of an Owner or Admin: no link (Tasks 1 and 2).
- An unknown `tab` in the URL: the default tab opens (Task 3).

### Task 1: `task_id` in the Activity API

**Files:** Modify `backend/queries/branch.sql`, `backend/queries/member.sql`, `backend/internal/activity/activity.go`, `docs/openapi.yaml`. Generate sqlc and `api-types.ts`. Test `backend/internal/database/phase05_integration_test.go`.

**Interfaces:** Produces `activity.Item.TaskID *uuid.UUID` as `task_id`, and `Activity.task_id: string | null`.

- [x] Test `assertActivityTasks`: events of an active, an archived and a deleted task and of their branches, and of a task that moved to a hidden repository. Expect the task ID, the task ID, null and null. It fails when the access check or the deleted check is removed.
- [x] `BranchActivityRepositories` also returns `task_id` and `task_deleted`. New `ActivityTasks :many` returns `id, repository_id` of tasks that are not deleted.
- [x] `List` adds the current repositories of the tasks to the access check and sets `TaskID` only on allowed rows.
- [x] Add the property to the contract, generate the types, run `go test ./...` and `go vet ./...`.

### Task 2: Links in the feed

**Files:** Modify `frontend/src/features/activity/activity-feed.tsx`, `frontend/src/app/globals.css`. Test `activity-feed.test.tsx`.

**Interfaces:** Produces `activityHref(item: Activity): string | null`. Consumes `Activity.task_id`.

- [x] Test every destination of the design, and that each action the backend records has an expected destination. Run and see it fail.
- [x] Implement `activityHref`. `ActivityItem` renders a `Link` or a `div` with the class `activity-row`.

### Task 3: Destinations

**Files:** Modify `sections.ts`, `page.tsx`, `workspace-hub.tsx`, `settings-panel.tsx`, `members-panel.tsx`, `tasks-panel.tsx`. Test `workspace-hub.test.tsx`, `archived-tasks.test.tsx`.

**Interfaces:** Produces `settingsTabs`, `SettingsTab` and `isSettingsTab(value: unknown)` in `sections.ts`; hub props `settingsTab?: SettingsTab` and `membersTab?: 'invites'`.

- [x] Tests: each settings tab and the invitations tab open from the URL, an unknown tab opens the default, and a link to an archived task opens the archive with its details, also from a cached active copy. Run and see them fail.
- [x] Implement, then run lint, type check, tests and build.

### Task 4: Documents and verification

- [x] Update `docs/DESIGN_SYSTEM.md` and `TODO.md`. Check the feed in a browser at 360, 390 and 1280 pixels, in both themes and with reduced motion. Run foundation smoke and domain E2E if Docker is available.
