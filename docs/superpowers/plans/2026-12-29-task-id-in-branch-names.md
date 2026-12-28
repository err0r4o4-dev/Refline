# Task ID in branch names: implementation plan

**Goal:** Put the task ID and a sequence in new branch names. **Spec:** [design](../specs/2026-12-29-task-id-in-branch-names-design.md)

**Constraints:** No commit without the user's instruction. Leave the uncommitted work on deleting archived tasks as it is. Generate sqlc code, never edit it.

- [x] 1. `workspace`: `{task_id}` in templates, `ValidateManualBranchName`, `ValidateTaskBranchName`, `TaskNaming`, with unit tests
- [x] 2. Migration 00025 and the query `NextBranchSequence`, with the migration suite
- [x] 3. `branch`: build suggestions from type and slug, check the ID on creation, `GET /tasks/{task_id}/branch-name`, with integration tests
- [x] 4. Contract and frontend types, template validation, safe names, dialog, pull request title, with unit tests
- [x] 5. Documents and the gates of AGENTS.md

**Review focus:** the ID of another task, a proposal that already holds the ID, a deleted or failed earlier branch, a slug that starts with a digit, a name typed before the prefix arrives.
