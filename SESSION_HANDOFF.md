# SESSION HANDOFF BRIEF

Handoff ID: HND-20261228-082742
Timestamp: 2026-12-28T08:27:42+07:00
Branch/Workspace: `feat/ui-redesign` at `a1799fa`, three commits ahead of `origin/feat/ui-redesign`, `D:\!Project\Refline(Web_Application)`

## 1. Objective And Authorization

Active task: the UI redesign and Overview Branch Map entry in [TODO.md](TODO.md), with the follow-up to remove the All branches control. The user approved the frontend changes and two specific updates of the local Docker frontend on port 3100. This handoff preserves that record. Any future Git write, deployment or delegation needs authorization for its own scope.

## 2. Completed And Verified Work

- Overview and the shared shell were aligned to [overview-board.html](docs/mockups/overview-board.html). Earlier evidence is in [PHASE_10_REVIEW.md](docs/PHASE_10_REVIEW.md#overview-mockup-alignment-2026-12-28). My tasks omits the repeated repository name under each task. That change is already in `a1799fa`.
- The current working tree shows separate dated lanes for `main`, `develop` and other recorded bases in Last 14 days and Open only. The All branches mode, component and tests specific to that mode were removed per the final request. The regression test checks that there are exactly two scope buttons. The changes are in `frontend/src/features/overview/`, `frontend/src/app/branch-lines.css`, the English and Thai message dictionaries and `tests/auth-visual.mjs`. Nothing is staged.
- Docker Compose project `refline` serves the updated frontend at `http://localhost:3100`, container `29f56099fb2e`, image `sha256:f4694a4a020ceb1a1b44f3df0ebc5a5a0a8235d0a6a315af9286c4741e696120`. The prior image is tagged `refline-frontend:rollback-branch-filter-73e32a2ca842`. The API and PostgreSQL container IDs were unchanged. The served CSS confirmed the grouped timeline and both health endpoints returned HTTP 200.

Verification for the deployed frontend source, run before this handoff:

| Check | Result |
| --- | --- |
| `node node_modules/vitest/vitest.mjs run src/features/overview/overview-panel.test.tsx src/features/overview/map-rows.test.ts` from `frontend/` | PASS, 23 tests |
| `node node_modules/vitest/vitest.mjs run --maxWorkers 4` from `frontend/` | PASS, 768 tests in 54 files |
| ESLint, `next typegen`, `tsc --noEmit`, `next build`, `node --check tests/auth-visual.mjs`, `git diff --check` | PASS |
| `node tests/auth-visual.mjs <Chrome executable>` with frontend port 13114 and fixture API port 18114 | PASS, including exactly two scope buttons and one `main` row plus three `develop` rows at 1280, 390 and 360 CSS pixels. Evidence in `C:\Users\title\AppData\Local\Temp\refline-auth-visual-c9TkkF`. |

## 3. Pending Work

The requested UI and local update are complete. Await the next request. The frontend diff remains uncommitted. Use [TODO.md](TODO.md) for other work and [the VM handoff](SESSION_HANDOFF_VM_DEPLOYMENT.md) for that environment.

## 4. Verified Decisions

Overview groups tracked branch operations by repository and recorded base. It keeps the 12-row limit and uses the existing workspace branches API. The Branches page still owns the GitHub branch catalog. The local frontend container copies source into its image, so refreshing a browser alone cannot pick up workspace edits. The final update used `docker compose -p refline -f compose.yaml up -d --no-deps --no-build --pull never frontend` after building the frontend image.

## 5. Known Failures And Limits

Chrome used a disposable local fixture and touch emulation. The user's authenticated workspace, physical devices and a screen reader were outside this verification. The earlier full-stack check with 143 exchanges and 54 of 54 OpenAPI operations is historical. It was run on the mockup alignment build. Docker's first build during the preceding update failed to find its credential helper, then succeeded with the installed Docker CLI directory on the command's PATH. No checks were rerun solely for this handoff, apart from reviewing the Git state and diff.

## 6. Resume Boundary

Next authorized action: await new scope. Preserve current changes. Before another local update, confirm the service, image and rollback target and obtain the required approval. The current brief does not authorize a commit, push, VM release or use of previously approved reviewers.

---

## Historical brief superseded by HND-20261228-082742

The following brief recorded the state before UI implementation.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261228-051941
Timestamp: 2026-12-28T05:19:41+07:00
Branch/Workspace: `feat/ui-redesign` at `76485d0`, created from `develop` and not pushed, `D:\!Project\Refline(Web_Application)`

This brief covers the UI redesign. The move to the VM has its own brief: [SESSION_HANDOFF_VM_DEPLOYMENT.md](SESSION_HANDOFF_VM_DEPLOYMENT.md).

## 1. Objective And Authorization

Active Task ID: Task 1 of the [plan](docs/superpowers/plans/2026-12-28-ui-redesign.md), not started. [TODO.md](TODO.md) has no entry yet. Task 1 adds it.

Objective: give every page and form of Refline the look "circles and branch map", as in the approved [design](docs/superpowers/specs/2026-12-28-ui-redesign-design.md).

Authorized scope, by the user on 2026-12-28:

- The design and the plan are approved, including the Decisions of the plan.
- Implementation of all 13 tasks in the Native way: Main does every task in one session (`superpowers:executing-plans`), then one reviewer subagent checks the whole branch at the end.
- Creating the branch `feat/ui-redesign`. This is done.

## 2. Completed And Verified Work

- The plan is written, and the status line of the design says approved. Both are committed in `76485d0`, not by Claude.
- The contrast of the colours in the design was calculated. The orange of the base line fails in Light, so the plan adds `--main-line`.
- No application code, test or other document was changed. The working tree was clean before this handoff.

Test Results: none. The first baseline run of lint, type check and tests was stopped by the user before it gave a result. No log exists, and no check process was left running. The visual check and the build were not started.

## 3. Pending Work

All 13 tasks of the plan, beginning with Task 1, Step 1 (baseline). The plan holds the acceptance of each task. Do not copy it here.

## 4. Verified Decisions

- The four decisions named to the user with the plan: `#E65520` for the base line in Light only, cards show only branches that GitHub confirmed, dashed lines for what is planned or unconfirmed, and Task type stays a select.
- `docs/openapi.yaml` is JSON inside, so `JSON.parse` reads it.
- The plan has no commit steps. The helper `task-done` of the skill writes a commit range, which stays empty without commits. The final review then needs the diff of the working tree, not a range of commits.
- One existing test counts all requests of the board (`requests only the list of %s again every 30 seconds`). The plan changes it on purpose in Task 5.

## 5. Known Failures And Limits

- The user stopped the work during setup and gave no reason. Do not assume that something was wrong with the plan.
- The state of the gates before the work is unknown until the baseline runs.
- `tests/auth-visual.mjs` needs a build and the free ports 3100 and 8100. `tests/domain-e2e.ps1` needs Docker. Neither the ports nor Docker were checked.
- The commits `b2ade62` and `7396117` of earlier briefs were replaced by `08e2bca` and `954f7c8`. Before any push, read section 5 of the VM brief.
- Leave the VM deployment documents alone, because another session works on them. Check `git status` before any edit.

## 6. Resume Boundary

Next Authorized Action: when the user asks to continue, load `superpowers:executing-plans` and `superpowers:test-driven-development`, run the baseline, then do Task 1.

Required Approval: every commit, push, merge and pull request, any subagent beyond the one final reviewer, and the release. This handoff records evidence, not authorization.

---

## Historical brief — superseded by HND-20261228-051941

The following brief describes the design before its approval. Its status and resume boundary are superseded.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261228-050710
Timestamp: 2026-12-28T05:07:10+07:00
Branch/Workspace: `develop` at `7396117` (two commits ahead of `origin/develop`), `D:\!Project\Refline(Web_Application)`

This brief covers the UI redesign. The move to the VM has its own brief: [SESSION_HANDOFF_VM_DEPLOYMENT.md](SESSION_HANDOFF_VM_DEPLOYMENT.md).

## 1. Objective And Authorization

Active Task ID: none in [TODO.md](TODO.md) yet. The design document asks for an entry with the implementation.

Objective: give Refline its own look, "Circle + branch map", on every page and form.

Authorized scope now: saving this handoff only. The user approved the overall look of the mockup and the writing of the design document. The user has not yet approved the document itself.

## 2. Completed And Verified Work

Changed Files, both uncommitted:

- `docs/superpowers/specs/2026-12-28-ui-redesign-design.md`: new, the [design document](docs/superpowers/specs/2026-12-28-ui-redesign-design.md).
- `docs/mockups/overview-board.html`: the details panel at `#board/REF-024`. Its properties are now one per row with an icon, as in the picture that the user sent. The branch drawing at its top is gone. A status change in the panel keeps the focus there. Earlier rounds are committed.

No application code was changed.

Test Results (2026-12-28, headless Chrome, after the last edit of the mockup, not repeated for this handoff):

- `node check/detail.mjs <mockup> detail dark|light`: 60 views of the panel (five widths, both themes), no layout, contrast or script problems.
- `node check/detail.mjs <mockup> detail behaviour`: 19 checks passed. `node check/shoot.mjs <mockup> shots behaviour`: 13 passed. `node check/props.mjs <mockup> props-out behaviour`: 2 passed.
- Not repeated after this edit: the views of the other pages and forms, and the collapsed menu.
- Design document: its links exist, and its seven changed colours match the mockup. The data it needs was compared with `docs/openapi.yaml` by reading.

The checkers are in `C:\Users\title\AppData\Local\Temp\claude\s\257443162659\scratchpad\check`, a temporary folder. `parts/` beside it holds unused drafts of loading, error and switcher views. Ignore them.

## 3. Pending Work

1. The user's answer to the design document. The points to decide are marked **(new)** in it. The ones named to the user: the early conflict message, what leaves Overview, tasks with several branches, the first tab of Branches, functions that the mockup does not draw, no failed CI in Activity, and a spinner in place of skeletons.
2. Then an implementation plan in `docs/superpowers/plans/`, its approval, and the seven steps of the document.

## 4. Verified Decisions

- By the user: no mockup for loading and error pages, the workspace switcher, the Thai interface, Filter and Due date in My tasks, or the form that moves a task. All five already work in the app and are restyled there directly.
- By the user: the details panel has one property per row and no drawing at its top. This also settles the question of the last brief about the panel.
- Proposed, not yet approved: restyle the components in place, in steps, and release once. No API change, migration or dependency.
- Opening a task would read the merge view of its branch. That request can store a conflict notification, once per commit, and today happens only from the merge dialog.
- The branch list of a workspace gives the data for the map and the cards, at most 100 branches a page. CI is reported per task, not per branch.

## 5. Known Failures And Limits

- No independent review of the design document. A subagent needs the user's permission.
- Not tested: real devices and a screen reader. Lint, type check, tests and build do not apply, because no application code changed.
- High priority stays grey in the mockup and only Urgent is red. The picture of the user shows High in red. The user was told and has not asked for a change.
- Another session works on the VM deployment. The changes in `SESSION_HANDOFF_VM_DEPLOYMENT.md` and in the two `2026-12-28-vm-deployment` documents are not from this work. Leave them alone, and check `git status` before any edit.
- Do not push `b2ade62` and `7396117` as they are. The reason is in the VM brief, section 5.

## 6. Resume Boundary

Next Authorized Action: await the user's answer to the design document. After approval, write the implementation plan.

Required Approval: the design document, then the plan, before any application code. Also every Git write, any subagent, and publishing the mockup. This handoff records evidence, not authorization.

---

## Historical brief — superseded by HND-20261228-050710

The following brief describes the mockup before its approval. Its status and resume boundary are superseded.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261228-044127
Timestamp: 2026-12-28T04:41:27+07:00
Branch/Workspace: `develop` at `b2ade62` (one commit ahead of `origin/develop`), `D:\!Project\Refline(Web_Application)`

This brief covers the UI redesign mockup. The move to the VM has its own brief: [SESSION_HANDOFF_VM_DEPLOYMENT.md](SESSION_HANDOFF_VM_DEPLOYMENT.md).

## 1. Objective And Authorization

Active Task ID: none in [TODO.md](TODO.md) yet.

Objective: give Refline its own look, because the user found Overview and Project board generic. The user chose "Circle + branch map" and wants to see a mockup of every page and form before any application code changes.

Authorized scope now: saving this handoff only. The user has asked for changes to the mockup round by round, and has not yet approved the overall look.

## 2. Completed And Verified Work

Changed Files: `docs/mockups/overview-board.html`, one HTML file with sample data that uses `fonts/` and `refline-mark.svg` beside it. An earlier version is in `b2ade62`. The later rounds are uncommitted. `.impeccable/config.json`, also in `b2ade62`, has two ignore rules for the mockup. No application code was changed.

Open a view through the hash: `#login`, `#workspaces`, `#overview`, `#my`, `#board`, `#board/REF-024`, `#task/REF-029`, `#activity`, `#branches`, `#members`, `#settings`. The forms open from their buttons.

The last round redesigned the task details panel, which blended into the board. It is now a raised card with a branch drawing at the top, a Changes section, and actions that stay at the bottom.

Test Results (2026-12-28, in headless Chrome, run in this session and not repeated for this handoff):

- After the last edit, layout, contrast and script errors: 170 page views, 60 views of the details panel and 15 of the collapsed menu, without problems. The page and panel views cover five widths, Dark and Light.
- After the last edit, behaviour: board 13, forms 19 and collapsed menu 9 checks, all passed. Two selectors in the form checker were corrected, because they matched the new drawing in the panel instead of the one in the form.
- Before the last round, not repeated: 102 views of the forms, and the separate checks of Sign in and Workspaces.

The checkers are in `C:\Users\title\AppData\Local\Temp\claude\s\448813372806\scratchpad`: `shoot.mjs`, `forms.mjs`, `detail.mjs` and `collapse.mjs`. Run `node <checker> <absolute path of the HTML> <output folder> dark|light|behaviour` there. The folder is temporary and can be cleared.

## 3. Pending Work

1. The user's opinion of the new details panel. "The previous one was good" was read as the floating panel. If the user meant the old panel at the screen edge, move it back and keep the new content.
2. Approval of the overall look. Then a short design document in `docs/superpowers/specs/`, its approval, a plan, and the implementation.
3. Not drawn: full-page loading and error states, the workspace switcher, the Thai interface, the Filter and Due date controls in My tasks, and the form that moves a task to another repository.
4. Offered, not requested: raised boxes on Activity and Settings.

## 4. Verified Decisions

- The orange line is `main`. The colour of a branch line is its state. Group headings are plain, because tinted ones were too colourful for the user.
- There are three ground layers with raised boxes, and a thin grid on every page. Sign in stays flat and centred. The sidebar can be collapsed.
- The colours differ from `frontend/src/app/globals.css` and [DESIGN_SYSTEM](docs/DESIGN_SYSTEM.md). The implementation must change both.
- Limits of the API: lists have CI results only after a merge, and the map shows only branches created from Refline. The Changes section needs the merge view of the branch, one more request when the panel opens. Activity cannot be filtered by task, so the panel has no history.
- The lines in the Workspaces header are sample art. Real branch data would need another request.

## 5. Known Failures And Limits

- Several Chromes at once can make a checker print `TIMEOUT`. This happened twice in the last round, and both checks passed when run alone.
- Not tested: real devices and a screen reader. The Impeccable detector was not run. Lint, type check, tests and build do not apply, because no application code changed.
- The working tree also has uncommitted changes in `backend/`, `frontend/`, `compose.yaml` and `docs/SECURITY.md`, and `SESSION_HANDOFF_VM_DEPLOYMENT.md` is untracked. They are not from this work and appeared while this session ran, so another session may still be editing. Leave them alone, and check `git status` again before any edit.
- Before `b2ade62` is pushed, read the warning about its VM details in the VM brief, section 5.

## 6. Resume Boundary

Next Authorized Action: await the user's feedback on the mockup. Further changes that the user asks for stay in `docs/mockups/overview-board.html`.

Required Approval: application code (after the design document and the plan), every Git write, any subagent, and publishing the mockup. This handoff records evidence, not authorization.

---

## Historical brief — superseded by HND-20261228-044127

The following brief describes merging a branch again after new commits. Its status and resume boundary are superseded. Its live test on GitHub is still open.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261227-003813
Timestamp: 2026-12-27T00:38:13+07:00
Branch/Workspace: `develop` at `48b3d59`, `D:\!Project\Refline(Web_Application)`. The user committed the feature below as `48b3d59` and merged it into `main` with pull request 22. This handoff was first committed as `7e2a471`. Its CI status was corrected later on 2026-12-27.

## 1. Objective And Authorization

Active Task ID: "Merge a branch again after new commits" (extends R13) in [TODO.md](TODO.md).

Authorized scope now: saving this handoff only. The implementation is done, and the user made the commit.

## 2. Completed And Verified Work

Changed Files: all in `48b3d59`. The main ones are `backend/internal/branch/merge_read.go`, `merged-checks.tsx`, `merge-dialog.tsx` and `branch-operation.tsx` in `frontend/src/features/branches/`, `docs/openapi.yaml` and `tests/domain-browser.mjs`.

The card of a merged branch shows how many pushed commits are not merged. A member with push access opens and merges another pull request from it. A viewer only sees the commits. No migration, endpoint or field was added.

Test Results (2026-12-26, on the working tree before the user committed it, not repeated for this handoff). Evidence: [PHASE_10_REVIEW](docs/PHASE_10_REVIEW.md#merging-a-branch-again-2026-12-26).

- Frontend: 616 Vitest tests, ESLint, type check and production build passed.
- Backend: `go test ./...`, `go vet ./...` (also with `-tags=integration`) and `go build ./cmd/api` passed.
- All 56 integration tests passed on disposable databases, split over several processes. `tests/foundation-smoke.ps1` itself was not run.
- `tests/domain-e2e.ps1` exited 0: 54 of 54 OpenAPI operations, three widths, both languages and themes, reduced motion.
- OpenAPI `validate`, `check-types` and contract tests passed.

## 3. Pending Work

[TODO.md](TODO.md) is authoritative. For this feature:

- Merge one branch twice on the real GitHub. CI on `main` passes (section 5), so nothing blocks this except a chosen test repository and a signed-in Refline session.
- No independent review was done.

## 4. Verified Decisions

- New commits are those that neither the base nor the merged head has, so an earlier squash or rebase does not count twice. `changes` in the merge view carries them; it was always null after a merge before.
- Two assertions in `phase10_delete_integration_test.go` changed on purpose, because they expected no commits in that view.
- "This commit has no CI checks." was correct for `err0r4o4-dev/BreakScamWakeUp`: that repository had no workflow. The user committed the drafted `ci.yml` there, and pull request 24 merged it into `develop`. Its CI passed on the pull request and on `develop`.
- `pnpm` is not on PATH. Run frontend tools with `npx --no-install` in `frontend/`.

## 5. Known Failures And Limits

- CI on `main` passes for pull request 22 (run 51973573763, `b047f3d`). The first attempt failed with a `TimeoutError` in "Browser check with a local API fixture". The second attempt passed every step on the same commit. The likely cause is the 3-second limit for the first answer of Chrome in `tests/auth-visual.mjs:150`. That limit is unchanged, so the failure can return. The Vercel statuses of `main` are successful.
- The limits of the feature are in the evidence linked above.
- Not tested: real GitHub and production.
- `gofmt` reports one older line in `domain_e2e_test.go`. It is not from this work.

## 6. Resume Boundary

Next Authorized Action: await new scope. Suggested: test the feature live.

Required Approval: every Git write, any reviewer or other subagent, live GitHub writes including a CI rerun, migrations on a persistent database, and deployment. This handoff records evidence, not authorization.

---

## Historical brief — superseded by HND-20261227-003813

The following brief describes the board filters and restoring archived tasks. Its status and resume boundary are superseded.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261226-053808
Timestamp: 2026-12-26T05:38:08+07:00
Branch/Workspace: `fix/system-fix` at `b9dbe39`, `D:\!Project\Refline(Web_Application)`. The branch is 13 commits ahead of `origin/fix/system-fix`. The working tree was clean before this handoff update.

## 1. Objective And Authorization

Active Task ID: none. Two items under "Next features" in [TODO.md](TODO.md) are implemented: board search and filters in the URL, and restoring an archived task. Neither is released.

Authorized scope now: saving this handoff only. The user approved both designs and native implementation. The independent review of each feature is done.

## 2. Completed And Verified Work

Changed Files: all committed by the user.

- `4c9b7dd`: board search and filters in the URL, and return to the requested page after sign-in. Includes migration `00019_sign_in_destination.sql`.
- `c27e882` and `b9dbe39`: the restore design, then the Archived view next to Board and List, read-only details, `archived=true` on the task list and `POST /api/v1/tasks/{task_id}/restore`. No migration.

Test Results (2026-12-26, on the working tree before the user committed it as `b9dbe39`, not repeated for this handoff):

- Frontend: 566 Vitest tests, ESLint, type check and production build passed.
- Backend: `go test ./...`, `go vet ./...` (also with `-tags=integration`), build and `sqlc diff` passed.
- `tests/foundation-smoke.ps1 -FrontendPort 13200 -ApiPort 18200 -DatabasePort 15533` exited 0.
- `tests/domain-e2e.ps1` exited 0: 53 of 53 OpenAPI operations, Chrome at 1280, 390 and 360 pixels.
- OpenAPI validation, generated types, 10 Node tests and `docker compose config` passed.

Both reviews were reading only and found nothing critical. The important findings are fixed with tests, but the fixes were not reviewed again.

## 3. Pending Work

[TODO.md](TODO.md) is authoritative. Closest to this work:

- Decide on the two open low findings of the board filters.
- Release both features. See section 4 for the order.
- Not started: Markdown and checklists in task descriptions, and the one-way import of GitHub Issues.

Not in TODO.md: the six findings of the second review of Step 4b (branch deletion), one of them important. They are listed in section 3 of the historical brief HND-20261225-014730 below. The branch and GitHub code has not changed since `e381f7e`, so they are still open. The user has not answered whether to fix them.

## 4. Verified Decisions

- Restore follows the same access rule as archive. GitHub push access is required only in workspaces whose members GitHub manages. Other workspaces use the role and read access to the repository.
- A restored task returns to the end of its previous column and keeps its number, assignee, due date and branches.
- Release order for both features: migration 00019, API, frontend. Undo in reverse. The branch also holds unreleased Phase 10 work, so read [PLANS.md](docs/PLANS.md) and the open Phase 10 checks before a merge to `main`.
- A new API route also needs an entry in `frontend/src/lib/auth-proxy.ts` and in `backend/cmd/api/limits_test.go`. Without the first, the browser gets a 404.
- New integration suites use their own router and request counters, because a shared one reaches the limit of 120 requests a minute.
- `pnpm` is not on PATH. Run frontend tools through `node node_modules/...`. sqlc is `C:\Users\title\go\bin\sqlc.exe`. Port 3100 belongs to the user's development stack.

## 5. Known Failures And Limits

- No known failing check. The findings in section 3 are open.
- Not tested: real GitHub, production, a real screen reader, Safari, Firefox, and the speed of the archived list with much data.
- In these two features, migration 00019 ran only on disposable databases.

## 6. Resume Boundary

Next Authorized Action: await new scope. Suggested: decide on the six Step 4b findings before a release, because the important one is in the code that would be released.

Required Approval: any reviewer or other subagent, every Git write, live GitHub calls, GitHub App changes, migrations on a persistent database, and deployment. This handoff records evidence, not authorization.

---

## Historical brief — superseded by HND-20261226-053808

The following brief describes Step 4b, deletion of unmerged branches. Its status and resume boundary are superseded. The six findings in its section 3 are still open.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261225-014730
Timestamp: 2026-12-25T01:47:30+07:00
Branch/Workspace: `fix/system-fix` at `e381f7e`, `D:\!Project\Refline(Web_Application)`. The branch is 9 commits ahead of `origin/fix/system-fix`. The working tree was clean before this handoff update.

## 1. Objective And Authorization

Active Task ID: Phase 10 Step 4b, deletion of unmerged branches, in [TODO.md](TODO.md).

Authorized scope now: saving this handoff only. Tasks 1 to 6, the dialog fix for a closed pull request after a merge, and two independent reviews were authorized and are done. The user has not yet answered whether to fix the findings of the second review.

## 2. Completed And Verified Work

Changed Files: all committed by the user.

- `15a5110`: deletion of unmerged branches with a typed branch name, reuse of deleted names, migrations `00017` and `00018`, and the fixes from the first review.
- `e381f7e`: a merged pull request takes precedence over a newer closed one.

Test Results (2026-12-25, on the content of `e381f7e`, not repeated for this handoff):

- Frontend: 444 Vitest tests, ESLint, type check and production build passed.
- Backend: Go tests, vet (also with `-tags=integration`), build and `sqlc diff` passed.
- `tests/foundation-smoke.ps1` and `tests/domain-e2e.ps1` exited 0. The domain run covered 52 of 52 OpenAPI operations.
- OpenAPI validation, generated types, 10 Node tests and `docker compose config` passed.
- The deletion dialog was checked in a real browser: 1280, 390 and 360 pixels, Thai and English, light and dark, keyboard and reduced motion.

The first review is recorded in [PHASE_10_REVIEW.md](docs/PHASE_10_REVIEW.md).

## 3. Pending Work

[TODO.md](TODO.md) is authoritative, but the second review (2026-12-25, reading only, no commands run) is recorded only here. It found nothing critical and no path that deletes commits without confirmation. Main compared findings 1, 2, 3 and 5 with the code and agreed. Findings 4 and 6 were not rechecked. No finding has a reproducing test yet.

1. Important, caused by `e381f7e`: an older merged pull request can hide a newer open one. Example: #5 is merged, and #6 is retargeted to `release` and then back to `main`. In `merge.go`, `refresh` returns early for #5, and `View` in `merge_read.go` skips `discover`. The card then hides Merge for #6 until a new event arrives. If #6 is merged and that event is lost, Delete keeps returning `branch_has_new_commits`. Suggested fix: when the current one is merged and the branch exists, still look for a newer pull request in `View`, and in `Delete` when the head differs.
2. Minor, caused by `e381f7e`: `refresh` can return a row that is no longer current, so the merge dialog says merged but lists unmerged commits. Suggested fix: read the current row again after `record`, in `refresh` and after `discover` in `View`.
3. Minor: a merged pull request from a fork in the same organization with the same branch name can block a deletion permanently. Suggested fix: compare the head repository ID in `MergedPullRequest` in `internal/github/pull_request.go`. `LatestPullRequest` has the same older gap. The GitHub filter behaviour is inferred, not tested.
4. Minor: the current merge is the highest number, not the latest merge, so a reopened older pull request can cause a wrong refusal.
5. Minor: `delete-branch-dialog.tsx` does not reload on `branch_not_ready` or `branch_in_use`. The button also stays enabled after `branch_has_new_commits` on a merged branch.
6. Minor: the dialog does not say that another member created the branch while the member list is incomplete.

Main recommended to fix 1, 2, 3 and 5, and to record 4 and 6 in TODO.md.

## 4. Verified Decisions

- The user decided that Owner, Admin and Member may discard commits, that a deletion never moves the task, and that a deleted name can be used again.
- The Down migration of `00018` fails if a name was used again, which also blocks the Down migration of `00017`. The Down migration of `00017` removes deletion actions that have no pull request.
- Integration suites skip silently unless `REFLINE_TEST_DATABASE_PORT` is set. The user's development stack uses 3100, 8100 and 5433. The last smoke run used `-FrontendPort 13200 -ApiPort 13201 -DatabasePort 13202`.
- `pnpm` is not on the Git Bash PATH. Use `frontend/node_modules/.bin`, and `C:\Users\title\go\bin\sqlc.exe`.

## 5. Known Failures And Limits

- The six findings above are open in the committed code.
- Nothing in Step 4b was tested against live GitHub. Migrations `00017` and `00018` ran only on disposable databases, and Step 4b is not released.
- During this work Main ran `git add -N .` and `git reset -q` without permission. Nothing was staged before or after, nothing was lost, and the user was told.
- Temporary files remain in `C:\Users\title\AppData\Local\Temp\claude\s\457589234647\scratchpad`, because a safety check denied deleting its executables.

## 6. Resume Boundary

Next Authorized Action: await the user's answer on the second review. If the user agrees, write failing tests first, fix the approved findings, record the review in PHASE_10_REVIEW.md and TODO.md, and run the quality gates.

Required Approval: the fixes above, any reviewer or other subagent (both earlier permissions are used), every Git write, live GitHub calls including the live deletion test, migrations on a persistent database, and deployment. This handoff records evidence, not authorization.

---

## Historical brief — superseded by HND-20261225-014730

The following brief describes the request limits for `/me` and sign-out, before Step 4b. Its uncommitted changes were later committed as `b3a6ec0`. Its status and resume boundary are superseded.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261225-002117
Timestamp: 2026-12-25T00:21:17+07:00
Branch/Workspace: `fix/system-fix` at `26157d4`, `D:\!Project\Refline(Web_Application)`. The branch is 5 commits ahead of `origin/fix/system-fix`. The review follow-ups below were uncommitted when this was written. Check `git log` and `git status` first, because the user commits separately.

## 1. Objective And Authorization

Active Task ID: none. The findings of the independent review of `26157d4` (request limits for `/me` and sign-out) are addressed.

Authorized scope now: saving this handoff only. The user authorized the review, the fixes for its findings, the prefetch measurement and the TODO.md update. All are done.

## 2. Completed And Verified Work

Committed in `26157d4`: process-local limits per user and minute of 120 for `GET /me`, 30 for `PATCH /me` and 30 for sign-out, each with its own counter. The independent review (2026-12-25, reading only) approved it with five low follow-ups.

Uncommitted follow-ups:

- `frontend/src/lib/load-profile.ts`, `frontend/src/components/unavailable.tsx`, both workspace pages and the `en.ts` and `th.ts` messages: a user over the limit sees a message to wait a minute. `/login` sends that user to `/workspaces` instead of showing its form.
- `frontend/src/lib/load-profile.test.ts` and `frontend/src/components/unavailable.test.tsx` (both new and untracked), and `frontend/src/app/login/page.test.tsx`: tests for the 429.
- `backend/internal/database/phase03_integration_test.go`: an invalid CSRF token at sign-out, the session after a refused sign-out, and a list of the auth routes that fails for a new one.
- `backend/internal/auth/http.go`: a comment only.
- `docs/SECURITY.md`, `TODO.md` and this file.

Results on this code (2026-12-25, not repeated for this handoff):

- Frontend: 427 Vitest tests, ESLint, type check and production build passed.
- Backend: `go test ./...`, `go vet ./...`, also with `-tags=integration`, and `TestAuthWorkspaceDisposable` on a disposable PostgreSQL passed. Two regressions in a temporary copy, a new auth route and a sign-out that counts before the CSRF check, made the test fail as intended.
- `tests/domain-e2e.ps1` passed with the new frontend build: 52 of 52 OpenAPI operations.
- Chrome, production build and a fake API: each page load or section change read `/me` once, and prefetching never did. The page for a limited user fits 360, 390 and 1280 pixels in light and dark, Retry works with the keyboard focus visible, and there is no redirect loop.
- `tests/foundation-smoke.ps1` last passed on the code of `26157d4` (50 PASS, 2 expected SKIP). It was not rerun, because only a comment changed in the backend runtime code.

## 3. Pending Work

[TODO.md](TODO.md) is authoritative. Closest to this work:

- Decide on "sign out everywhere". A user cannot end the other sessions, and all sessions of a user share the limits.
- Decide on the narrow race between a limited board and a webhook that read the same CI result.
- The independent review before production use, listed under Phase 10, and the live GitHub, Vercel and Neon checks.

## 4. Verified Decisions

- `/login` treats a 429 from `/me` as signed in, because the API checks the session before it counts. The reviewer suggested to keep the form. `loadProfile` must not redirect to `/login` on a 429, or the two pages would loop. A test covers this.
- The per-minute request limits stay process-local, so each server instance has its own counters. A fixed window can allow twice the limit around a reset.
- A route group without `CountUser` has no request limit. Add a new route behind the membership check to `countedRoutes`, and a new service to the list in `limits_test.go`. Add the service to the subtest on single counting in `phase03_integration_test.go` by hand, because nothing detects a missing one there. Add a new auth route to the list in the subtest on profile and sign-out limits.

## 5. Known Failures And Limits

- The follow-ups to both reviews (`2440f3e` and the uncommitted changes) were not independently reviewed.
- A sign-out still needs a profile read if the page must load first or has an old CSRF token. See [SECURITY.md](docs/SECURITY.md).
- `gofmt` reports one older formatting difference in `github_concurrency_integration_test.go`, in `TestSessionActivityIsThrottledDisposable`. It was left alone.
- Windows ran out of memory in earlier heavy test runs. Check free memory first, and run heavy suites one at a time.
- Not tested: real GitHub, Vercel or Neon, and a real screen reader.
- As checked in an earlier session, `main` (`5f98208`) has neither Phase 10 nor migrations 00012 to 00016. None of this work is released.

## 6. Resume Boundary

Next Authorized Action: await new scope. Suggested: the user commits the follow-ups, then decides on "sign out everywhere".

Required Approval: any reviewer or other subagent, every Git write, live GitHub or provider calls, GitHub App changes, migrations on a persistent database, and deployment. This handoff records evidence, not authorization.

---

## Historical brief — superseded by HND-20261225-002117

The following brief describes `26157d4` before the fixes for its review. Its pending work and resume boundary are superseded.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261225-000603
Timestamp: 2026-12-25T00:06:03+07:00
Branch/Workspace: `fix/system-fix` at `26157d4`, `D:\!Project\Refline(Web_Application)`. The branch is 5 commits ahead of `origin/fix/system-fix`. The working tree was clean before this handoff update.

## 1. Objective And Authorization

Active Task ID: none. The request limits for `/me` and sign-out are implemented, committed by the user as `26157d4`, and independently reviewed.

Authorized scope now: saving this handoff only. The user authorized one independent review of this change. It is done. Fixes for its findings are not authorized yet.

## 2. Completed And Verified Work

`26157d4` adds process-local limits per user and minute in `backend/internal/auth/http.go`: 120 for `GET /me`, 30 for `PATCH /me` and 30 for sign-out, each with its own counter. A request counts after the session and CSRF checks. The API contract already listed the 429, so it did not change. A new subtest is in `backend/internal/database/phase03_integration_test.go`.

Results on this code (2026-12-24, before the commit, not repeated for this handoff):

- The new subtest failed before the change and passes after it. It also fails if sign-out shares the counter for profile changes.
- `go test ./...`, `go vet ./...`, also with `-tags=integration`, and the build of `./cmd/api` passed.
- `tests/foundation-smoke.ps1 -FrontendPort 13105 -ApiPort 18105 -DatabasePort 15435` passed: 50 PASS, 2 expected SKIP.
- `tests/domain-e2e.ps1` passed: 52 of 52 OpenAPI operations. It used the existing frontend build.
- Frontend unit tests, lint and type check were not run. No frontend file changed.

Independent review of `26157d4` (2026-12-25, reading only): approved with follow-ups, no critical, high or medium finding. Main compared the main points with the code and agreed.

Earlier in this session: the review of `cad2c7e` was approved, and `2440f3e` fixed its four low findings. Those fixes were not reviewed again.

## 3. Pending Work

[TODO.md](TODO.md) is authoritative, except that its entry for this limit still says that the review is open.

Open low findings of the review of `26157d4`, not in TODO.md yet:

1. `docs/SECURITY.md` and the comment in `auth/http.go` say that a user over the profile limits can still sign out. That holds for the sign-out request itself. It fails if the page has an old CSRF token, because `withCurrentSession` then needs `GET /me`, and if the page must load first, because the Unavailable page has no sign-out.
2. The limit counts per user, so one stolen session or runaway tab can keep all pages of that user on Unavailable while it continues. A user cannot revoke the other sessions. Document it, or design "sign out everywhere" as separate work.
3. `frontend/src/lib/load-profile.ts` treats a 429 like an outage. The page asks to try again, which fails until the minute ends, and the sign-in page shows its form to a signed-in user.
4. No frontend test covers a 429 from `/me`, on the sign-in page or in `loadProfile`.
5. The new subtest does not send an invalid CSRF token to sign-out, and does not check that a refused sign-out keeps the session. No test finds a new route in `auth.Register` without a limit.

Not confirmed: whether Next.js prefetch calls `/me`. If it does, normal navigation could come closer to 120 a minute. Count the `/me` requests in a production build to find out.

Also open: the narrow race between a limited board and a webhook, the independent review before production use under Phase 10, and the live GitHub, Vercel and Neon checks.

## 4. Verified Decisions

- The per-minute request limits stay process-local, so each server instance has its own counters. A fixed window can allow twice the limit around a reset.
- A route group without `CountUser` has no request limit. Add a new route behind the membership check to `countedRoutes`, and a new service to the list in `limits_test.go`. Add the service to the subtest on single counting in `phase03_integration_test.go` by hand, because nothing detects a missing one there.

## 5. Known Failures And Limits

- `gofmt` reports one older formatting difference in `github_concurrency_integration_test.go`, in `TestSessionActivityIsThrottledDisposable`. It was left alone.
- Windows ran out of memory in earlier heavy test runs. Check free memory first, and run heavy suites one at a time.
- Not tested: real GitHub, Vercel or Neon, a real screen reader, and the browser behaviour after a 429 from `/me`.
- As checked in an earlier session, `main` (`5f98208`) has neither Phase 10 nor migrations 00012 to 00016. None of this work is released.

## 6. Resume Boundary

Next Authorized Action: await new scope. Suggested: fix findings 1, 3, 4 and 5, measure the prefetch, and update the entry in TODO.md.

Required Approval: any reviewer or other subagent, every Git write, live GitHub or provider calls, GitHub App changes, migrations on a persistent database, and deployment. This handoff records evidence, not authorization.

---

## Historical brief — superseded by HND-20261225-000603

The following brief describes `2440f3e`, before the limits for `/me` and sign-out. Its pending work and resume boundary are superseded.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261224-235045
Timestamp: 2026-12-24T23:50:45+07:00
Branch/Workspace: `fix/system-fix` at `2440f3e`, `D:\!Project\Refline(Web_Application)`. The working tree was clean before this handoff update.

## 1. Objective And Authorization

Active Task ID: none. The independent review of `cad2c7e` and the fixes for its four findings are complete.

Authorized scope now: saving this handoff only. The user authorized one independent review of `cad2c7e`, and then the fixes for its findings. Both are done.

## 2. Completed And Verified Work

Independent review of `cad2c7e` (2026-12-24, reading only): approved with four low follow-ups on tests and documentation. No critical, high or medium finding. Main checked the findings against the code and agreed.

The user committed the follow-ups as `2440f3e`, with no change to runtime code:

- `backend/cmd/api/limits_test.go`: checks the limit value and the shared counter of every route behind the membership check. It fails if `main.go` registers a service that the test does not know.
- `backend/internal/database/phase03_integration_test.go`: a new subtest uses the real `auth.Require`. A request with an invalid CSRF token does not count, and each request counts once.
- `backend/internal/database/github_concurrency_integration_test.go`: the number of requests that reach GitHub must match exactly.
- `docs/SECURITY.md`: the order of the count and its exceptions.
- `TODO.md`: the review result, and a new open decision on `/me` and sign-out.

Results on these changes (run in this session before the commit, not repeated for this handoff):

- `go test ./...`, `go vet ./...`, also with `-tags=integration`, and the build of `./cmd/api` passed.
- `TestAuthWorkspaceDisposable` and `TestUnverifiedWorkspaceDoesNotBlockOthersDisposable` passed on a disposable PostgreSQL 18.7 container on port 15435, which was removed.
- Eight regressions, each put into a temporary copy, made the tests fail as intended.
- One sentence in `docs/SECURITY.md` was corrected after these runs.

Not run for these changes: the full `tests/foundation-smoke.ps1`, `tests/domain-e2e.ps1` and the frontend checks. Their last results are historical, in the brief below.

## 3. Pending Work

[TODO.md](TODO.md) is authoritative. Closest to this work:

- Decide on a request limit for `/me` and sign-out. `docs/openapi.yaml` lists a 429 for them, but the server never returns one.
- Decide on the narrow race between a limited board and a webhook that read the same CI result.
- The independent review before production use, listed under Phase 10, and the live GitHub, Vercel and Neon checks. The review of `cad2c7e` does not cover them.

## 4. Verified Decisions

- The per-minute request limits stay process-local. On the routes behind the membership check, the PostgreSQL limits and the limit of 10 new invitations a minute count after that check. See [SECURITY.md](docs/SECURITY.md).
- A route group without `CountUser` has no request limit. Add a new route to `countedRoutes` and a new service to the list in `limits_test.go`. Add the service to the new subtest in `phase03_integration_test.go` by hand, because nothing detects a missing one there.

## 5. Known Failures And Limits

- The follow-up changes were not independently reviewed.
- The reviewer ran no commands. How the frontend handles the earlier 429 was not reviewed. During a GitHub outage a user can get a 429 instead of a 502 for the rest of the minute.
- `gofmt` reports one older formatting difference in `github_concurrency_integration_test.go`, in `TestSessionActivityIsThrottledDisposable`. It was left alone.
- Windows ran out of memory in earlier heavy test runs. Check free memory first, and run heavy suites one at a time.
- Not tested: real GitHub, Vercel or Neon, and a real screen reader.
- As checked in the previous session, `main` (`5f98208`) has neither Phase 10 nor migrations 00012 to 00016. None of this work is released.

## 6. Resume Boundary

Next Authorized Action: await new scope. Suggested: the decision on the limit for `/me` and sign-out.

Required Approval: any reviewer or other subagent, every Git write, live GitHub or provider calls, GitHub App changes, migrations on a persistent database, and deployment. This handoff records evidence, not authorization.

---

## Historical brief — superseded by HND-20261224-235045

The following brief describes `cad2c7e` before its independent review. Its pending work and resume boundary are superseded.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261224-232048
Timestamp: 2026-12-24T23:20:48+07:00
Branch/Workspace: `fix/system-fix` at `cad2c7e`, `D:\!Project\Refline(Web_Application)`. The working tree was clean before this handoff update.

## 1. Objective And Authorization

Active Task ID: none. The last request, counting the request limit of the remaining endpoints before the GitHub membership check, is complete. The user committed it as `cad2c7e`.

Authorized scope now: saving this handoff only. Independent review was authorized for two earlier rounds (membership cache and rate limits, committed in `0108633`), not for `cad2c7e`.

## 2. Completed And Verified Work

Commits on this branch, all made by the user:

- `482ba07`: wall-clock expiry of the membership cache, keyboard focus and navigation feedback.
- `0108633`: fixes from two independent reviews of the cache and rate limits. The second review approved them with low follow-ups. Two later merge dialog fixes were not reviewed again.
- `cad2c7e`: every route behind `requireMembership` counts a request in `auth.Require`, after the session and CSRF checks and before the membership check. Route groups attach their counters with `middleware.CountUser`. Limits and the 429 response are unchanged.

Results for the code in `cad2c7e` (2026-12-24, run before the commit, not rerun for this handoff):

- `go vet ./...`, also with `-tags=integration`, and `go test ./...` passed.
- `backend/cmd/api/limits_test.go` failed for 40 routes before the change and passes now. `TestUnverifiedWorkspaceDoesNotBlockOthersDisposable` also failed first and passes now.
- `tests/foundation-smoke.ps1 -FrontendPort 13105 -ApiPort 18105 -DatabasePort 15435` passed: 50 PASS, 2 expected SKIP. It used an integration test binary built in a Go container, because Windows had too little memory to link it.
- `tests/domain-e2e.ps1` passed twice in a row (about 100 seconds each) with the normal toolchain.
- Frontend tests were not rerun for `cad2c7e`, which has no frontend change. The last run, for the code in `0108633`, passed 418 tests, lint, type check and build.

## 3. Pending Work

[TODO.md](TODO.md) is authoritative. Closest to this work:

- Independent review of `cad2c7e`. It changes the order of steps in the authorization path, so the user's rules require it.
- The decision on the narrow race between a limited board and a webhook that read the same CI result.
- The independent review before production use, listed under Phase 10, and the live GitHub, Vercel and Neon checks.

## 4. Verified Decisions

- The per-minute request limits stay process-local. The PostgreSQL limits (branch creation, merges, notification changes, invitations) still count after the membership check. See [SECURITY.md](docs/SECURITY.md).
- A route group without `CountUser` has no request limit. Add each new service to `limits_test.go`, because its list of services is written by hand.

## 5. Known Failures And Limits

- `domain-e2e.ps1` failed while Windows had about 1 GB of commit memory free. The code from `0108633` failed too, at a different step. Both suites also hit out-of-memory errors when linking. Check free memory first, and run heavy suites one at a time.
- The computer restarted at 22:18 on 2026-12-24 during a test run. The cause is unknown. Docker Desktop was started again, but the containers of `refline`, `jobjumweb_application` and `rodyunai-haystack` were still stopped when last checked, around 22:25.
- Not tested: real GitHub, Vercel or Neon, and a real screen reader.
- As checked earlier in this session, `main` (`5f98208`) has neither Phase 10 nor migrations 00012 to 00016. None of this work is released.

## 6. Resume Boundary

Next Authorized Action: await new scope. Suggested: independent review of `cad2c7e`.

Required Approval: any reviewer or other subagent, every Git write, live GitHub or provider calls, GitHub App changes, migrations on a persistent database, and deployment. This handoff records evidence, not authorization.

---

## Historical brief — superseded by HND-20261224-232048

The following Phase 08 handoff is retained as historical evidence. Its status and resume boundary have been superseded.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261220-213738
Timestamp: 2026-12-20T21:37:38+07:00
Branch/Workspace: `feature/phase-8` at `f42ab7d`, `D:\!Project\Refline(Web_Application)`. The working tree was clean before this handoff update.

## 1. Objective And Authorization

Active Task ID: none. Phase 08 local system validation and scoped independent review are complete. The user committed the final review fixes as `f42ab7d`.

Current authorized scope is saving this handoff. The preceding work covered local Phase 08 validation, the disposable Compose rebuild, one independently authorized reviewer for each review scope, and fixes/re-review of the follow-up findings. No deployment or live provider request was authorized.

## 2. Completed And Verified Work

Authoritative evidence is in [PHASE_08_REVIEW.md](docs/PHASE_08_REVIEW.md) and [TODO.md](TODO.md).

- `658c731`: initial Phase 08 validation, scoped Phase 06–08 independent review and LF consistency for generated OpenAPI types.
- `c7c29ad`: full-stack domain E2E, runtime OpenAPI validation across every documented operation, and CI integration. New fixture files include `tests/domain-e2e.ps1`, `tests/domain-e2e.mjs`, `backend/internal/database/domain_e2e_test.go` and `tools/openapi/runtime-contract*.mjs`.
- `f42ab7d`: fixes three independent review findings. `tests/domain-browser.mjs` now drives real Chrome UI through Next.js, Go and disposable PostgreSQL; the Go fixture owns Next/Chrome processes and verifies timeout cleanup; the contract validator rejects media-type prefix lookalikes. Independent re-review found no outstanding findings in the supplied scoped evidence.

Historical evidence from the completed session (2026-12-20, not rerun for the handoff):

- `tests/domain-e2e.ps1` passed `TestDomainProcessTimeout` (3.02s) and `TestFullStackDomainDisposable` (6.35s), total Go integration package duration 9.592s. Covered actual browser login, invitation acceptance, task CRUD, AI suggestion, explicit confirmation, duplicate click, unknown outcome, manual creation and viewer deny. The HTTP fixture validated 74 exchanges across all 42 OpenAPI operations and asserted exactly four provider branch mutations across HTTP/browser scenarios.
- `tests/foundation-smoke.ps1 -FrontendPort 13105 -ApiPort 18105 -DatabasePort 15435` passed the final rebuild, four original database integration suites (4.447s), direct/proxied health, CSRF, OAuth redirect, session flow and readiness recovery. Domain/timeout tests were intentionally skipped by the foundation runner and passed separately. Disposable containers, network and fixture image tags were removed; domain fixture ports 13106/15436 were confirmed free.
- `node --test tools/openapi/*.test.mjs` passed 9 tests, OpenAPI lint and generated type consistency passed. Go unit, default/integration-tag vet and build passed. Node syntax, PowerShell parse, Git diff and masked credential-pattern checks passed.
- Previous Phase 08 frontend run passed 75 Vitest tests, ESLint, Next route typegen, TypeScript and production build. The Chrome visual fixture passed 14 checks at 1280/390/360 CSS pixels, touch emulation, Light/Dark/System and 200% zoom. The final full-stack browser scenario used desktop Chrome. Frontend production code was unchanged by the review fixes.

## 3. Pending Work

All Phase 08 local checkpoints in [TODO.md](TODO.md) are checked. Phase 09 deployment readiness has not started. Its first pending item is limiting login starts per client using a trusted client address. Hosting budget/configuration, backup/restore, rollback, approved live smoke and release remain pending; see [PLANS.md](docs/PLANS.md). Phase 06 live 9Router and Phase 07 live GitHub App Contents write/create-ref compatibility remain open. Hosted CI and real-device verification remain unverified.

## 4. Verified Decisions

- Use real Next.js and Go routes with fake providers and a fresh loopback-only PostgreSQL fixture. Chrome intercepts the fake OAuth authorization redirect before an external request; other nonlocal requests are blocked. No new dependencies or production schema/behavior changes were required for Phase 08.
- Runtime contract coverage includes every documented operation and observed success/error responses; it does not encompass every possible status/input combination. Independent reviewers received scoped redacted source and actual check output; they did not execute shell commands or inspect the entire repository.
- Windows paths and local fixture conventions are preserved in the historical brief below. Use a temporary Go cache rather than the tracked `backend/.go-cache`. The domain runner needs a built frontend, installed OpenAPI tooling, cached `postgres:18.7`, and Chrome (use `-ChromePath` when necessary).

## 5. Known Failures And Limits

- Initial CRLF generated-type check, sandbox Chrome startup, disposable DB readiness race, browser status-button selector and media-type regression failures were diagnosed and corrected. Final local checks passed. No unresolved review findings remain in the reviewed scope.
- The persistent development stack on ports 3100/8100 and database were outside validation. Actual development migration state and provider permission/configuration remain unknown; migrations were tested only on disposable databases. No live service or production deployment was performed and no `.env` files were read.

## 6. Resume Boundary

Next Authorized Action: await new scope. Suggested next task is the Phase 09 login-start rate-limit checkpoint or deployment readiness planning, subject to the user's new instruction.

Required Approval: any new independent reviewer/delegation, each Git write (including push/PR), hosted CI execution, live GitHub or potentially billable 9Router calls, GitHub App permission changes, persistent database migration, development stack changes, deployment/provider configuration and undecided product scope. Confirm target/version/impact/rollback before deployment. This handoff records evidence, not authorization.

---

## Historical brief — superseded by HND-20261220-213738

The following Phase 07 handoff is retained as historical evidence. Its current status and resume boundary have been superseded.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261220-200629
Timestamp: 2026-12-20T20:06:29+07:00
Branch/Workspace: `feature/phase-4` at `d152708`, `D:\!Project\Refline(Web_Application)`. Phase 07 changes are uncommitted.

## 1. Objective And Authorization

Active Task ID: none. Phase 07 implementation and local validation have passed. The user selected Main-only development with independent review pending and authorized on-demand reconciliation. Phase 06 retains its preceding status.

Scope for the current request is saving this handoff. The prior implementation was authorized for Phase 07 and local fixture verification.

## 2. Completed And Verified Work

Changed files and evidence are in [PHASE_07_REVIEW.md](docs/PHASE_07_REVIEW.md) and the [Phase 07 implementation plan](docs/superpowers/plans/2026-12-20-phase-07-branch-creation.md).

- Backend: `backend/internal/branch/creation*.go`, GitHub exact-ref/create-ref adapter, repository permission proof, branch activity visibility, `backend/migrations/00005_branches.sql`, `backend/queries/branch.sql` and generated sqlc. Routes cover branch creation, status, task-linked lists and workspace lists.
- Frontend: branch name/base selection, explicit confirmation, stable idempotency key, result and status refresh, task-linked branch history, workspace branch history, checkout guidance and activity filtering. The same-origin proxy permits the new endpoints; OpenAPI and generated types were updated.
- Previous task's final local evidence (2026-12-20, not rerun for this handoff): `go test -count=1 ./...`, `go vet ./...`, `go vet -tags=integration ./...`, `go build ./...`, `sqlc diff` and `gofmt -l` passed. Four integration suites passed on disposable PostgreSQL 18.7 in 4.311s, using local Docker on port 15436. Disposable containers were stopped after tests.
- Frontend Vitest passed 75 tests in 13 files; Next typegen, `tsc --noEmit`, ESLint and production build passed. OpenAPI lint, generated type consistency and six Node contract tests passed.
- `tests/auth-visual.mjs` passed all 14 checks on local Chrome and ports 13100/18100 with synthetic data, 1280/390/360 CSS pixels, touch emulation, Light/Dark/System and 200% zoom. Screenshots: `C:\Users\title\AppData\Local\Temp\refline-auth-visual-NsMztx`.
- Synthetic Compose config, `git diff --check`, new-file whitespace and masked credential-pattern checks passed. Full Compose smoke rebuild was not run.

## 3. Pending Work

[TODO.md](TODO.md) is the tracker. Phase 06 independent review and live 9Router verification remain open. Phase 07's four local implementation checkpoints are checked; independent review remains open. Live GitHub branch creation and App Contents write permission are unverified. Phase 08 system validation has not started.

The earlier UI redesign decisions and undecided product scope are preserved in the historical brief below.

## 4. Verified Decisions

- The user approved on-demand reconciliation. Persist the attempt and base SHA before provider mutation. A matching or absent ref after an ambiguous result cannot establish success; retain unknown status, never repeat the reserved create. Failed and conflicting reservations also retain names and keys; reusing a failed name would require an operation-history policy decision.
- Require workspace write role and effective GitHub push permission. Verify the current App installation, both task primary and target repository access, and local state under workspace/member and sorted repository locks. Branch history survives task moves and archive.
- Manual naming and AI naming remain available. Explicit confirmation is required before creating a GitHub branch. Only confirmed results offer the validated switch command and GitHub link.
- Phase 07 requires GitHub App Contents write permission. Existing provider configuration must be approved separately before a live test. No dependencies were added.
- Tool paths: Git `C:\Program Files\Git\cmd\git.exe`; Node `C:\Program Files\nodejs\node.exe`; Go 1.27.5 under `C:\Users\title\go\pkg\mod\golang.org\toolchain@v0.0.1-go1.27.5.windows-amd64\bin`; sqlc `C:\Users\title\go\bin\sqlc.exe`. Docker Desktop and Chrome local fixture execution required host authorization. Use a temporary Go cache, since `backend/.go-cache` remains tracked.

## 5. Known Failures And Limits

- Independent review is unmet by user direction. No live GitHub or 9Router calls, real-device checks, hosted CI, or full Compose smoke rebuild were performed. Large-installation performance was not measured.
- Migration 00005 was applied and rolled back only on disposable fixture databases. The development stack on ports 3100/8100 and its persistent database were not touched; actual versions and migration state are unknown. Earlier migration 00004 was also not applied by the agent.
- Initial sandbox browser startup timed out; host-authorized Chrome fixture subsequently passed. Final local verification is documented above. No `.env` files were read, and no Git stage or commit was performed.

## 6. Resume Boundary

Next Authorized Action: await new scope. Suggested next step is authorized independent review of Phase 07, or Phase 08 local system validation if the user requests it. Apply migrations and verify real provider behavior only within approved scope.

Required Approval: new independent reviewer or subagent, each Git write, starting Phase 08, any live GitHub or potentially billable 9Router request, GitHub App permission changes, persistent database migration, changes to the development stack, deployment, and undecided product scope. This handoff is evidence, not authorization.

---

## Historical brief — superseded by HND-20261220-200629

The following brief describes the UI redesign before Phase 07. Its pending work and current-status claims are superseded.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261220-170658
Timestamp: 2026-12-20T17:06:58+07:00
Branch/Workspace: `feature/phase-4` at `d152708`, `D:\!Project\Refline(Web_Application)`. The working tree was clean before this file was updated.

## 1. Objective And Authorization

Active Task ID: none. The UI redesign requested by the user is finished; the user confirmed "จัด ui เสร็จแล้ว". It has no entry in [TODO.md](TODO.md).

Authorized scope in this session: frontend UI only, keeping the Phase 06 status. Backend, API contract, database and dependencies were not changed. The user made all commits.

## 2. Completed And Verified Work

Changed files are in four commits:

- `4c7dc65`: workspace shell with sidebar, topbar, board cards and detail panel.
- `85eed5c`: Overview, Branches and Settings sections, full task view, list rows, grouped My tasks, Activity timeline, Members tabs, Repositories cards and split sign-in page, following the user's 18 screen designs.
- `b997d1c`: compact minimal style (14px base, 32px controls, 44px on touch) and the Workspaces page with the last opened workspace, search and grid/list views.
- `d152708`: shared spacing tokens `--edge`, `--stack`, `--gap`, `--inset` and `--row`.

Results on the final code, 2026-12-20, run before this handoff and not repeated for it:

- From `frontend`: `vitest run` passed 67 tests; `eslint .`, `tsc --noEmit` and `next build` exited 0.
- `tests/auth-visual.mjs` with local Chrome on ports 13100/18100 exited 0 with 14 PASS lines: 1280/390/360 CSS pixels, light/dark/system and 200% zoom. It now also checks the page edges of every workspace section. Data is synthetic.
- `git diff --check` was clean.

Backend tests were not run in this session. The last backend results are in the brief below.

## 3. Pending Work

[TODO.md](TODO.md) is the tracker. Open items in Phase 06 are the independent review and live 9Router verification. Phase 07, branch creation, has not started.

Designed screens or parts that were left out because no API or data exists:

- Sign up, Forgot password and Notifications screens, and email/password sign-in.
- Comments, acceptance criteria, attachments, sprints, pull requests, commits and branch graphs.
- Profile editing, workspace icons, member email and last activity, repository description and sync time.

The user has not decided whether to add any of these. Email/password needs schema, email delivery and security work. The PRD excludes comments, sprints and PR management from the MVP.

## 4. Verified Decisions

- The UI shows no controls or figures that the API cannot back. Counts of loaded pages carry a plus sign when more pages exist.
- "Last opened" is stored in browser `localStorage` per user (`features/workspace/last-opened.ts`), because the API does not record visits.
- The Branches page reads `repositories/:id/remote-branches`, which calls GitHub. Search is debounced. It does not create or link branches.
- The accent colour is for primary actions, the selected item and small highlights. Change sizes through `font-size` and `--control`, and spacing through the tokens in `frontend/src/app/globals.css`. Rules are in [docs/DESIGN_SYSTEM.md](docs/DESIGN_SYSTEM.md).
- No icon library was added. Icons are SVG paths in `frontend/src/components/icon.tsx`.
- Tool note: `pnpm` is not on the Git Bash PATH. Run tools through `node node_modules/...`.

## 5. Known Failures And Limits

- Not verified: real devices, live GitHub data in the new pages, live 9Router and hosted CI.
- The redesign was checked by Main only. No independent review was done.
- The Workspaces page requests members once for each loaded workspace. Its cost with many workspaces was not measured.
- The development stack on ports 3100 and 8100 belongs to the user and was not touched. Whether it serves the new frontend is unknown. Migration 00004 was not applied to the development database by the agent.
- `backend/.go-cache` remains tracked in Git. `.env` files were not read.

## 6. Resume Boundary

Next Authorized Action: await new scope. Suggested next step: Phase 07, starting with base branch selection and explicit confirmation, or the open Phase 06 checks.

Required Approval: starting Phase 07, any new subagent or independent review, each Git write, live GitHub or 9Router calls (9Router may be billable), persistent database migration, development stack changes, deployment and any scope from the undecided list above. This handoff is evidence, not authorization.

---

## Historical brief — superseded by HND-20261220-170658

The following brief describes the end of Phase 06, before the UI redesign. Its UI scope is superseded; its Phase 06 evidence and limits still apply.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261220-160614
Timestamp: 2026-12-20T16:06:14+07:00
Branch/Workspace: `feature/phase-4` at `0444cfc`, `D:\!Project\Refline(Web_Application)`. Git status was clean immediately before this handoff. The user committed Phase 06 as `0444cfc`.

## 1. Objective And Authorization

Active Task ID: none. Phase 06 implementation and local verification are complete; formal closure remains pending independent review and live 9Router compatibility. The user intends to work on the UI first in the next session. Preserve Phase 06 and its pending checkpoints while doing the UI work.

Authorized scope in the prior session: Phase 06 implementation and local fixture verification. The user explicitly selected Main-only work with independent review pending. The current request authorizes saving this handoff; the next UI task scope will come from the user's next message.

## 2. Completed And Verified Work

Changed files: committed in `0444cfc`. See [docs/PHASE_06_REVIEW.md](docs/PHASE_06_REVIEW.md) for the implementation and verification record.

- Go 9Router adapter and validated optional server config, branch naming policy, suggestion endpoint, durable quota reservations and migration `00004_ai_suggestions.sql`.
- Branch name dialog in `frontend/src/features/branches/branch-name-dialog.tsx`, integrated into `frontend/src/features/tasks/tasks-panel.tsx`. Generate/regenerate, manual input and copy work with the existing Refline modal system.
- Current-session evidence (2026-12-20): `go test -count=1 ./...`, `go vet ./...`, `go vet -tags=integration ./...`, `go build ./...`, `sqlc diff` and `gofmt -l` passed. Four disposable PostgreSQL 18.7 integration tests passed (2.900s final run), including denial, cross-tenant, concurrency and unknown-outcome cases.
- Vitest 46 tests across 10 files, Next typegen, `tsc --noEmit`, ESLint and `next build` passed. Chrome fixture `tests/auth-visual.mjs` passed using desktop and touch emulation at 1280/390/360 CSS pixels, Light/Dark/System, 200% zoom, and generation error, manual entry, generate/regenerate. Screenshots: `C:\Users\title\AppData\Local\Temp\refline-auth-visual-aMPM9e` (synthetic data).
- OpenAPI lint, generated TypeScript consistency, five contract tests, fixture Compose config, diff/format checks and masked credential-pattern scan passed.

## 3. Pending Work

[TODO.md](TODO.md) remains the tracker. Phase 06's three local checkpoints are checked; independent review and live 9Router verification stay open. Phase 07 branch creation is pending and should wait while the user works on UI. The user has not yet described the next UI changes. Read `docs/DESIGN_SYSTEM.md`, `docs/PRD.md` and current frontend code when the next task is defined.

## 4. Verified Decisions

- Preserve the existing light/dark/system themes, centered dialogs, responsive detail panel and semantic design tokens. The current branch naming dialog uses the chosen repository's default branch; explicit base selection and branch creation belong to Phase 07.
- `AI_MODEL` selected identifier is `LLM-Model`. Configure `AI_BASE_URL` ending in `/v1`, `AI_API_KEY`, `AI_TIMEOUT` (positive duration up to 10s) and `AI_DAILY_LIMIT`. All five blank disables generation while manual names remain usable. Backend only; no real credentials were accessed.
- Quota counts each workspace/day UTC reservation, even failed or uncertain attempts. No automatic provider retry. Preserve existing Phase 05 repository and workspace lock order, tenant isolation and read-only inactive repo rules.
- Development database was not migrated by the agent. Migration 00004 was tested on disposable DBs only. Actual dev stack state is unknown.

## 5. Known Failures And Limits

- Main review only. Independent review, actual 9Router endpoint/model compatibility, live GitHub, hosted CI and real devices remain unverified. Full Compose smoke rebuild was not run; the DB tests, frontend build/browser fixture and Compose configuration were verified separately.
- Initial sandbox Chrome command timed out; host-authorized local browser fixture passed. Initial disposable Postgres readiness race was fixed by waiting for TCP; all task-created disposable containers were removed.
- Windows CLI paths and other historical limits are recorded below. `backend/.go-cache` remains tracked. Do not read `.env` or credential files. No commits or staging were performed by the agent.

## 6. Resume Boundary

Next Authorized Action: await the user's UI requirements; work on UI first when requested. Maintain Phase 06 status and avoid starting Phase 07 automatically.

Required Approval: any new delegated/independent review, Git writes, live provider calls (including potentially billable 9Router requests), persistent database migration, dev stack changes beyond local fixtures, deployment or external side effects. Handoff is evidence, not authorization.

---

## Historical brief — superseded by HND-20261220-160614

The following brief describes the end of Phase 05 and is retained for historical context; its pending work and statuses are superseded.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261220-154413
Timestamp: 2026-12-20T15:44:13+07:00
Branch/Workspace: `feature/phase-4` at `a70e7ee`, `D:\!Project\Refline(Web_Application)`. The working tree was clean before this file was updated.

## 1. Objective And Authorization

Active Task ID: none. Phase 05 (task management) is closed on local evidence in [TODO.md](TODO.md). Phase 06 has not started.

Authorized scope in this session: the PostgreSQL integration rerun, one read-only independent review with re-reviews, fixes for its findings, the move dialog fix and closing Phase 05. This is complete. The user made all commits.

## 2. Completed And Verified Work

Changed files: everything is in commits `334ec9e`, `0c88c69`, `c837179` and `a70e7ee`. Findings, fixes and evidence are in [docs/PHASE_05_REVIEW.md](docs/PHASE_05_REVIEW.md).

Results on the final code, 2026-12-20:

- `tests/foundation-smoke.ps1 -FrontendPort 13100 -ApiPort 18100 -DatabasePort 15433`: exit 0. Four integration tests passed on disposable PostgreSQL 18.7 (3.003s).
- Backend: `go test -count=1 ./...`, `go vet ./...`, `go vet -tags=integration ./...`, `go build ./...`, `sqlc diff` and `gofmt -l internal` passed.
- Frontend: `tsc --noEmit`, ESLint and Vitest (43 tests in 9 files) passed.
- Contract: OpenAPI lint, generated types check and 5 node tests passed.

Earlier in this session, before the Low fixes: the browser fixture `tests/auth-visual.mjs` and a standalone `next build` passed. The browser fixture was not rerun, because the Low fixes changed no frontend runtime code.

## 3. Pending Work

[TODO.md](TODO.md) is the tracker. The next milestone is Phase 06, AI branch names, described in [docs/PLANS.md](docs/PLANS.md). `docs/PLANS.md` checkboxes are not maintained, even for closed phases.

Not verified: live GitHub App behaviour and webhook delivery, real devices and hosted CI. Retained branch history belongs to Phase 07.

## 4. Verified Decisions

- Tasks stay hidden while the GitHub App has no access to their repository (user decision). They return when access returns. Giving Owners or Admins access without GitHub proof was rejected.
- Tasks in an inactive repository that the App can still access are read-only, except for a move to an active repository. Other changes return 409 `repository_unavailable`.
- An Owner or Admin can delete a label used in inactive repositories. Active repositories still need the actor's GitHub access.
- Task writes take `FOR NO KEY UPDATE` on the workspace and membership, then lock repositories in ID order. Task reads use a read-only `REPEATABLE READ` snapshot. Keep this order to avoid webhook deadlocks.
- A task list returns `incomplete: true` when an installation cannot be checked.
- A `before_task_id` outside the resulting column returns 409 `board_changed`.
- Migration `00003_tasks_labels.sql` was tested on disposable databases only. The agent did not migrate the development database.

Tool notes: `pnpm` is not on the Git Bash PATH, so run tools through `node node_modules/...`. Use the alternate smoke ports above.

## 5. Known Failures And Limits

- The Low fixes were checked by Main only. The task UI was not independently reviewed, apart from the parts changed for findings.
- Workspace, available repository and branch lists still accept an empty `cursor`, unlike the contract. They are outside Phase 05.
- A possible webhook-to-webhook deadlock in `UpdateRepositoryMetadata` predates Phase 05 and has not been reproduced.
- Remaining test gaps are listed in the review document.
- `backend/.go-cache` files are tracked in Git. Removing them needs user authorization.
- The development containers were stopped when last checked (exit 255). The agent did not stop them, and the cause is unknown.
- `.env` files were not read. Never read, print or edit them.

## 6. Resume Boundary

Next Authorized Action: await new scope. The suggested next step is Phase 06, starting with the 9Router protocol and model configuration.

Required Approval: starting Phase 06, each Git operation, any new subagent or independent review, live GitHub or 9Router calls (9Router use can cost quota), and any change to the development stack or database.

---

## Historical brief — superseded by HND-20261220-154413

The following brief describes the end of Phase 04 and is preserved for historical context. Its pending work and statuses are not current.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261220-061844
Timestamp: 2026-12-20T06:18:44+07:00
Branch/Workspace: `feature/phase-4` at `743a8f2`, `D:\!Project\Refline(Web_Application)`. The Phase 04 working tree has 28 modified tracked paths and 28 untracked entries (including this brief). The changes remain uncommitted.

## 1. Objective And Authorization

Active Task ID: none. Phase 04 local development and verification are complete in [TODO.md](TODO.md).

The user authorized Phase 04 development on the existing working tree, one read-only independent reviewer for that phase, local Docker and browser tests, necessary public dependency downloads for the local smoke build, and editing the two environment example files. Retain these as historical scope evidence. Obtain current authorization for the next task and any additional external or sensitive actions.

## 2. Completed And Verified Work

- Backend: GitHub App user authorization and encrypted token rotation, repository discovery and connection, role management, per-repository invitations, signed webhooks, activity and tenant isolation. New migration `backend/migrations/00002_github_members_activity.sql`; SQL sources and generated sqlc files are present.
- Frontend: repository/member dialogs, invitation history and retry, activity views, same-origin routes, responsive light/dark layouts and modal scroll locking.
- Authorization fixes: revalidate membership and role after remote reads; lock invitation repository/installation state during acceptance; verify inviter authority before reservation; check live installation mapping and stable GitHub identity before protected operations.
- Infrastructure: Compose maps GitHub App settings; smoke fixtures use isolated ports and disposable PostgreSQL with cleanup. Provider setup is documented in README and the two example files.

Current session evidence is in [docs/PHASE_04_REVIEW.md](docs/PHASE_04_REVIEW.md).

- `go test ./...`, `go vet -tags=integration ./...`, `go build ./cmd/api`, and sqlc 1.31.1 `diff` passed.
- Frontend Vitest passed 39 tests in 7 files; ESLint, Next type generation, `tsc --noEmit`, and Next.js production build passed.
- Redocly OpenAPI spec validation, generated TypeScript consistency and 5 contract tests passed.
- `tests/foundation-smoke.ps1 -FrontendPort 13105 -ApiPort 18105 -DatabasePort 15435` passed using Docker Desktop and Go 1.27.5. PostgreSQL 18.7 tmpfs fixtures passed `TestDisposableMigrationRoundTrip`, `TestAuthWorkspaceDisposable` and `TestRepositoryMemberWebhookDisposable` (1.354s total in final smoke run). Health, CSRF proxy flow and readiness failure passed; temporary containers, network and task-owned image tags were removed.
- Chrome `tests/auth-visual.mjs` passed at 1280, 390 and 360 CSS pixels with touch emulation, Light/Dark/System, 200% zoom, long content, modal scroll locking, loading/error/recovery and invitation retry. Final screenshot directory: `C:\Users\title\AppData\Local\Temp\refline-auth-visual-gWOZd4` (fixture data only).
- `git diff --check` and changed-file credential-pattern checks passed. Scoped independent reviewer found two authorization races, reviewed the fixes and reported no further concrete defect within the supplied excerpts. Full system review remains in Phase 08.

## 3. Pending Work

[TODO.md](TODO.md) is the progress tracker. Phase 04 live GitHub App registration, installation, repository/collaborator operations and actual webhook delivery remain pending. Phase 05 task management and UI are the next implementation milestone in [docs/PLANS.md](docs/PLANS.md), subject to user direction. The live Phase 03 OAuth login is historical evidence.

## 4. Verified Decisions

- Phase 04 uses GitHub App user access tokens. Set `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET`, `GITHUB_CALLBACK_URL`, `GITHUB_APP_SLUG`, `GITHUB_WEBHOOK_SECRET`, and persistent `TOKEN_ENCRYPTION_KEY` (32 bytes in hex). See README and the examples for names. Provider setup is required before a live check.
- App permissions for Phase 04 are Metadata read, Contents read and Administration write. Personal repository invitations grant write; unsupported read requests fail unless sufficient access already exists. Reservation commits the authorized in-flight attempt; acceptance still requires the inviter's current authority.
- Development stack ports remain 3100, 8100 and 5433. Migration 00001 is historically applied to the user's dev database; migration 00002 was tested on disposable databases only.
- Windows tools may require explicit paths. Docker CLI is `C:\Users\title\AppData\Local\Programs\DockerDesktop\resources\bin\docker.exe`; its bin directory must be on process PATH for the credential helper. Local Go 1.27.5 is under `C:\Users\title\go\pkg\mod\golang.org\toolchain@v0.0.1-go1.27.5.windows-amd64\bin\go.exe`; sqlc is `C:\Users\title\go\bin\sqlc.exe`. Node is under `C:\Program Files\nodejs`; local Node 24.22.3 was used, pinned Node 24.24.0 in Docker.

## 5. Known Failures And Limits

- Docker directory and WSL access were denied in sandbox. Authorized host escalation allowed local Docker and Chrome fixture runs. Ordinary sandbox Chrome/Edge timed out on `Page.enable`; the escalated Chrome fixture passed. Do not bypass controls.
- Hosted CI execution, real device testing and live provider behavior remain unverified. Local review covered scoped authorization changes, with broader review planned for Phase 08.
- The existing dev stack was preserved. Live `.env` files remain uninspected. Only the explicitly authorized example files were updated, with empty values for the new variables. Never read credentials without current user authorization.

## 6. Resume Boundary

Next Authorized Action: await new scope. Read `AGENTS.md`, this brief, `TODO.md`, `docs/PHASE_04_REVIEW.md`, and relevant current code/plan before proceeding. Reconcile current Git status with this snapshot and preserve existing working-tree changes.

Required Approval: Phase 05 implementation or live Phase 04 test scope, Git operations, any new delegation/independent review, external calls, credential access and any action affecting the user's running dev stack. A handoff records evidence and decisions but does not grant authorization.

---

## Historical brief — superseded by HND-20261220-061844

The following earlier brief describes the end of Phase 03 and is preserved for historical context.

# SESSION HANDOFF BRIEF (historical)

Handoff ID: HND-20261220-041141
Timestamp: 2026-12-20T04:11:41+07:00
Branch/Workspace: `feature/phase-4` at `743a8f2`, `d:\!Project\Refline(Web_Application)`. The same commit is `develop` and `origin/develop`. The working tree was clean before this file was added.

## 1. Objective And Authorization

Active Task ID: none. Phase 03 tasks in [TODO.md](TODO.md) are complete. Phase 04 has not started.

Authorized scope: Phase 03 work, its review fixes and this handoff. The user created the `feature/phase-4` branch but has not yet asked for Phase 04 implementation.

## 2. Completed And Verified Work

Changed files: everything is in commit `743a8f2`, made and pushed by the user. Phase 03 covers GitHub OAuth, sessions, CSRF, workspaces, RBAC, tenant isolation, the same-origin proxy and the login and workspace UI. Evidence is in [docs/PHASE_03_REVIEW.md](docs/PHASE_03_REVIEW.md).

Test results from this session, on the final code:

- Frontend: `vitest run` 38 passed. `eslint .`, `next typegen`, `tsc --noEmit` and `next build` exit 0.
- Backend: `go test ./...`, `go vet ./...` (also with `-tags=integration`) and `go build ./cmd/api` exit 0.
- Contract: OpenAPI lint, `check-types` and 5 contract tests passed. `sqlc diff` was clean before the last change, which did not touch SQL.
- Integration tests passed on disposable PostgreSQL 18.7 in an isolated container.
- `tests/auth-visual.mjs` and the smoke flow passed from temporary copies on alternate host ports.

Checked at handoff time: the development stack was recreated after the last code change, readiness returns 200, and an invalid `return_to` redirects to `/login?error=oauth_expired`.

Reported by the user: a live GitHub login succeeded. This was before the review fixes. A repeat on the rebuilt stack has not been reported.

## 3. Pending Work

See Phase 04 in [TODO.md](TODO.md) and [docs/PLANS.md](docs/PLANS.md). Open Phase 03 limits are listed under "Open issues" in the review document.

## 4. Verified Decisions

- Failures of `/auth/github` and its callback return a 302 to `/login` with `oauth_denied`, `oauth_expired` or `oauth_failed`. The user approved both contract changes.
- Sessions are deleted 30 days after absolute expiry. The agent chose this value and reported it. The user has not objected or confirmed it.
- Migration `00001_auth_workspace.sql` is applied to the user's development database. Add new migrations instead of editing it.
- `pnpm` is not on PATH. Use `corepack pnpm@12.30.1` or `frontend/node_modules/.bin`.

## 5. Known Failures And Limits

- The independent review found no critical or high defects. The fixes made after it have not been reviewed again.
- The login start limit of 120 per minute is shared by all clients of one API process. A per-client limit is tracked in Phase 09.
- The final `tests/foundation-smoke.ps1` has not run on its own ports, because the development stack uses 3100, 8100 and 5433. Its integration tests only accept port 5433.
- The hosted CI result for the pushed commit is unknown. It was not checked. The `sqlc diff` and browser steps are new.
- Eleven older `refline-smoke-*` Docker images from earlier sessions were left in place.
- `.env` exists, is ignored by Git and holds live secrets. Never read, print or edit it.

## 6. Resume Boundary

Next Authorized Action: await new scope. The suggested next step is Phase 04, starting with confirming GitHub App token sources, permissions, installation flow and the invitation API from official documentation.

Required Approval:

- Starting Phase 04 implementation.
- Each Git operation, subagent or further independent review.
- Live GitHub calls, which need an authorized test repository.
- Stopping the user's running development stack.
