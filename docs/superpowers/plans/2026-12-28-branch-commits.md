# Branch commits plan

See the [design](../specs/2026-12-28-branch-commits-design.md). Each step starts with a failing test.

- [x] GitHub client: `HasCommits` compares a branch with its base
- [x] Migration 00021, queries, `settle` reads due branches and moves the task, with an integration test
- [x] `has_commits` in the API and the OpenAPI contract, generated types
- [x] Frontend: state, texts in English and Thai, polling on Board, Branches and Overview
- [x] Documents, all gates, foundation smoke, domain E2E and the Chrome scenario
