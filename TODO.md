# Refline Progress

Track project milestones here. Mark only verified implementation outcomes complete.

## Release state

Checked on 2027-01-02 in Git and GitHub Actions.

- `main` is at `3d1df73` (PR #35), and its CI passed. It contains Phase 10 and every later feature up to branch rules, with migrations 00012 to 00027.
- Only `feature/Activity` contains the activity links and the move back to In progress after new commits, with migration 00028.
- [ ] Confirm the state of production. A push to `main` deploys to Vercel, but migrations do not run by themselves, and no applied migration is recorded here. The release items below stay open until this is confirmed

## Phase 01 — Planning and design

- [x] Review and approve PRD, architecture, database, security and API draft
- [x] Confirm provider permissions, 9Router compatibility and model choice
- [x] Finalize logo assets and visual mockups in Light/Dark/Mobile
- [x] Resolve package versions and implementation decisions

Phase 01 planning evidence is recorded in [PHASE_01_REVIEW.md](docs/PHASE_01_REVIEW.md). Provider feasibility is documented and the model is selected. Actual account/instance verification and dependency locking remain in their owning implementation phases.

## Phase 02 — Foundation

- [x] Scaffold Next.js + Go + PostgreSQL project
- [x] Configure Docker Compose on 3100, 8100 and 5433
- [x] Add baseline lint, tests, builds, migrations and CI

Phase 02 local verification and independent review are recorded in [PHASE_02_REVIEW.md](docs/PHASE_02_REVIEW.md). Hosted CI runs on pull requests and on `develop`, and on `main`. It last passed on `main` at `3d1df73` (2027-01-02).

## Phase 03 — Auth and workspace

- [x] GitHub OAuth, session, CSRF
- [x] Workspace onboarding and RBAC
- [x] Tenant isolation and negative permission tests
- [x] Authorized independent review of authentication, RBAC and tenant isolation, with findings fixed
- [x] Redirect a failed login start to the login page
- [x] Redirect failed OAuth callbacks to the login page

Phase 03 local verification with a fake OAuth provider is recorded in [PHASE_03_REVIEW.md](docs/PHASE_03_REVIEW.md). The user confirmed a live local GitHub login on 2026-12-20.

## Phase 04 — Repositories and members

- [x] GitHub App connection and repo access (local fake-provider verification)
- [x] Member invitations and role management (local fake-provider verification)
- [x] Webhook verification and activity history (local signed fixtures)

Phase 04 local verification and scoped independent review are recorded in [PHASE_04_REVIEW.md](docs/PHASE_04_REVIEW.md). Live GitHub App installation, repository mutation and webhook delivery require an authorized test repository and provider configuration. Live verification remains pending.

## Phase 05 — Task management and UI

- [x] Task CRUD, assignment, labels, due date and priority
- [x] Kanban, List, Search, Filter and My Tasks (local browser fixture)
- [x] Refline shell, themes, responsive modal forms (local browser fixture)
- [x] Database integrity checks and conflict handling
- [x] Final disposable PostgreSQL integration rerun after repository installation authorization changes
- [x] Authorized independent review of task authorization and database integrity, with findings fixed (High and Medium fixes re-reviewed; Low fixes checked by Main)

Phase 05 implementation and local verification evidence are recorded in [PHASE_05_REVIEW.md](docs/PHASE_05_REVIEW.md). Final PostgreSQL integration passed. All review findings are fixed. Live GitHub, real-device and hosted CI checks were not run.

## Phase 06 — AI branch names

- [x] 9Router adapter and configuration (local fake-provider verification)
- [x] Naming templates, validated suggestions and manual entry (local API and browser fixtures)
- [x] Usage limits and fake provider tests (disposable PostgreSQL verification)
- [x] Authorized independent review and review fixes (scoped Phase 08 review, no verified defects)
- [ ] Authorized live 9Router instance and model verification

Phase 06 implementation and local evidence are recorded in [PHASE_06_REVIEW.md](docs/PHASE_06_REVIEW.md). The scoped independent review is recorded in [PHASE_08_REVIEW.md](docs/PHASE_08_REVIEW.md). Live 9Router verification remains open.

## Phase 07 — Branch creation

- [x] Base branch selection and explicit confirmation (local browser fixture)
- [x] Idempotent GitHub operations and reconciliation (disposable PostgreSQL and fake-provider verification)
- [x] Multiple task branches, branch list and switch command (local API and browser fixture verification)
- [x] Activity log and permission checks (disposable PostgreSQL verification)
- [x] Authorized independent review and review fixes (scoped Phase 08 review, no verified defects)

Phase 07 implementation and local verification are recorded in [PHASE_07_REVIEW.md](docs/PHASE_07_REVIEW.md). The scoped independent review is recorded in [PHASE_08_REVIEW.md](docs/PHASE_08_REVIEW.md). Live GitHub branch creation and App Contents write permission remain unverified.

## Phase 08 — Validation

- [x] OpenAPI and frontend/backend contract checks (local contract fixtures)
- [x] Unit, integration, migration, E2E, security tests (local fake-provider and browser fixtures)
- [x] Desktop/mobile, keyboard, zoom and theme validation (local browser emulation)
- [x] Authorized independent review (scoped architecture/security review, no verified defects)
- [x] Full disposable Compose smoke rebuild
- [x] Full-stack domain E2E across frontend, Go and PostgreSQL with fake providers
- [x] Runtime request/response contract drift checks (all 42 documented operations exercised)
- [x] Independent review of the new E2E, contract validator and CI changes (three findings fixed and re-reviewed)

Phase 08 local verification and independent review are recorded in [PHASE_08_REVIEW.md](docs/PHASE_08_REVIEW.md). The domain E2E and runtime contract coverage gaps have been addressed, and all three follow-up review findings were fixed and re-reviewed. Live provider verification remains open.

## Phase 09 — Deployment

- [ ] Verify the login limit per client on the hosted site. The code and local tests are complete: Vercel supplies the client address and the frontend signs it for the API
- [ ] Confirm hosting budget and the Vercel, Neon and Cloudflare setup
- [x] Interim hosting target: self-hosting with `docker compose` behind a Cloudflare Tunnel on the free tier, public at `https://refline.thirawat.dev` (CNAME to tunnel `refline`, `cloudflared` runs as the Windows service `Cloudflared`, ingress to `http://localhost:3100`). Tunnel health check returned HTTP 200 on 2026-12-21. Vercel and Neon replaced it on the same day
- [x] Production frontend build for the interim site: `frontend/Dockerfile` has `build` and `production` stages (`next build` and `next start`), started with `docker compose -f compose.yaml -f compose.production.yaml up -d --build frontend`. Plain `docker compose up --build` still uses the `development` stage. Image build, both `docker compose config` checks and local HTTP checks passed on 2026-12-21; no frontend lint, typecheck or tests were run
- [x] Cloudflare Access (self-hosted application `refline`, policy `Allow me`, One-time PIN) restricts `refline.thirawat.dev`; unauthenticated requests to `/` and the health endpoint return a 302 to the Access login (checked 2026-12-21)
- [x] Move from the interim self-hosted site to the cloud: Vercel and Neon replaced the planned Vercel + Railway setup on 2026-12-21. The independent security review below is still open
- [ ] Verify the Windows service starts after a reboot with Docker running (a stopped Docker returns 502). Only needed while the self-hosted site is kept for rollback
- [x] Interim domain configuration: `APP_ORIGIN` and `GITHUB_CALLBACK_URL` point to `https://refline.thirawat.dev` (values confirmed in the running containers), and GitHub login was tested successfully by the user on 2026-12-21. PostgreSQL stays bound to `127.0.0.1`
- [ ] Verify the production configuration on Vercel and Neon: GitHub OAuth callback URL, allowed origins, HTTPS and secure cookies, real secrets from environment variables only, PostgreSQL private
- [ ] Restore and rollback validation
- [ ] Authorized live smoke tests and production release

See [PLANS.md](docs/PLANS.md) for the implementation sequence.

## Phase 10 — Merge through pull requests

Steps 1 to 5 are implemented and verified with fake providers. `main` contains all of them, see [Release state](#release-state). All steps have had an independent review. The fixes from the last review on 2026-12-26 were not reviewed again. Evidence is in [PHASE_10_REVIEW.md](docs/PHASE_10_REVIEW.md). See the [design](docs/superpowers/specs/2026-12-23-merge-through-pull-requests-design.md) and the [step 1 plan](docs/superpowers/plans/2026-12-23-phase-10-step-1-merge.md).

### Design and prerequisites

- [x] Write and approve the design document (approved by the user on 2026-12-23)
- [x] Update PRD, architecture, database and security documents (code review stays out of scope)
- [x] Update the OpenAPI contract together with each step's endpoints, because the domain E2E requires every documented operation to work
- [x] Fix audit items B9 and P3 before step 1
- [ ] Verify live GitHub branch creation and App Contents write permission (open since Phase 07)
- [x] Add the GitHub App permission Pull requests write and approve it on the `err0r4o4-dev` installation (2026-12-24: PR #14 was opened and merged from Refline)
- [ ] Add the GitHub App permissions Checks read and Commit statuses read for step 2, and have every installation owner approve them

### Step 1 — Merge

- [x] Open a pull request from a task branch to its base branch
- [x] Show commits and changed files before confirmation
- [x] Show conflicts before merging, with a link to resolve them on GitHub
- [x] Choose merge commit, squash or rebase from the methods the repository allows
- [x] Merge after explicit confirmation, with permission checks, duplicate-click protection and uncertain-outcome recovery
- [x] Record merges in Activity and offer to move the task to Done

### Step 2 — CI results

Follow the [implementation plan](docs/superpowers/plans/2026-12-24-phase-10-step-2-ci-results.md).

- [x] Read check runs and commit statuses from GitHub, and never report an unreadable or partial result as passed
- [x] Add the CI result to the merge view and the OpenAPI contract
- [x] Show passed, failed and running checks before merging; warn on failure and respect GitHub branch protection
- [x] Lead users to the approval page when the App may not read CI results
- [x] Verify in the browser with fake providers ([evidence](docs/PHASE_10_REVIEW.md))
- [x] Show CI of the merge commit on the task's branch card after a merge
- [ ] Verify on a live pull request after the App permissions are approved

### Step 3 — Merges made outside Refline

- [x] Receive pull request webhook events and update the branch status ([evidence](docs/PHASE_10_REVIEW.md), fake providers only)
- [x] Correct a missed event when someone opens the merge view
- [ ] Subscribe the GitHub App to `Pull request` events and verify a merge made on GitHub live

### Step 4 — Branch deletion

Follow the [implementation plan](docs/superpowers/plans/2026-12-24-phase-10-step-4-branch-deletion.md).

- [x] Delete a merged branch after explicit confirmation, only if Refline created it, it is not a base branch and it has no commits added after the merge ([evidence](docs/PHASE_10_REVIEW.md), fake providers only)
- [ ] Delete one merged branch live

### Step 4b — Deletion of unmerged branches

Implemented on 2026-12-25 and verified with fake providers only ([evidence](docs/PHASE_10_REVIEW.md)). `main` contains it. Follow the [design](docs/superpowers/specs/2026-12-25-unmerged-branch-deletion-design.md) and the [implementation plan](docs/superpowers/plans/2026-12-25-unmerged-branch-deletion.md).

- [x] Approve the design (approved by the user on 2026-12-25), including its proposed items: who may discard commits, no automatic task move, and reuse of a deleted branch's name
- [x] Task 1: migration 00017 allows a deletion without a pull request
- [x] Task 2: delete an unmerged branch in the service, and require the typed branch name when commits would be lost
- [x] Task 3: update the OpenAPI contract, PRD R16, security, architecture and database documents
- [x] Task 4: show the commits that would be lost in the dialog, and offer deletion on the branch card
- [x] Task 5: pass the quality gates and the browser check
- [x] Task 6 (approved): migration 00018 lets a deleted branch's name be used again
- [x] Authorized independent review (2026-12-25, reading only): no critical finding. The important finding and five minor ones are fixed, and the fixes were not reviewed again
- [x] Show a merge in the dialog and on the card when a later pull request was closed
- [x] Second independent review (2026-12-25, reading only): no critical finding. The important finding and three minor ones are fixed with tests ([result](docs/PHASE_10_REVIEW.md#second-independent-review)). The fixes were not reviewed again
- [x] Third independent review (2026-12-26, reading only), of those fixes, steps 2 and 3 and the merge code: approved with follow-ups, no critical or high finding. All six findings are fixed with tests ([result](docs/PHASE_10_REVIEW.md#third-independent-review))
- [x] Fourth independent review (2026-12-26, commit `27f527e`, reading only), of the fixes from the third review: approved with follow-ups, no finding above low. All three findings are fixed with tests ([result](docs/PHASE_10_REVIEW.md#fourth-independent-review)). The fixes were not reviewed again
- [ ] Decide on two open minor findings of the second review: a reopened older pull request that is merged last can cause a wrong refusal, because the merge with the highest number counts, and the dialog does not name the creator while the member list is incomplete
- [ ] Decide on the last open minor finding of the first review: with more than 100 unmerged commits, the dialog lists the oldest 100
- [ ] Delete one empty and one unmerged branch live

### Step 5 — Discord and Slack notifications

Follow the [implementation plan](docs/superpowers/plans/2026-12-24-phase-10-step-5-notifications.md).

- [x] Let Owner/Admin add a Discord or Slack webhook URL in Settings, stored encrypted and masked, with a test button
- [x] Notify on selected events (merged, conflict, CI failed), off by default, with limited retries that never block a merge
- [x] Reject webhook destinations other than Discord and Slack
- [ ] Subscribe the GitHub App to `Check suite` events, apply migrations 00012 to 00020 before deploying, and send a live test to Discord and Slack

### UI and API audit follow-up (2026-12-24)

- [x] Use one danger style for destructive actions and failed states
- [x] Show every API error in the current language, with a test that finds untranslated messages
- [x] Ask before the task, workspace, invitation and branch name forms are closed with unsaved changes
- [x] Confirm workspace creation and deletion, role changes, joining and GitHub membership with a toast
- [x] Add Refline pages for a missing page and an unexpected error
- [x] Record workspace creation and settings changes in Activity
- [x] Edit the branch naming template in Settings, and list branches created from Refline on the Branches page

### Validation

- [x] Unit, integration, contract and browser tests with fake providers for each step
- [x] Authorized independent review of deletion and webhook URL handling ([result](docs/PHASE_10_REVIEW.md))
- [x] Authorized independent review before production use: steps 2 and 3, the fixes from the step 1 review, and the merge code and permissions (2026-12-26, commit `974d97e`, reading only, [result](docs/PHASE_10_REVIEW.md#third-independent-review))

### Merged status and automatic Done

Follow the [design](docs/superpowers/specs/2026-12-24-merged-status-design.md) and the [implementation plan](docs/superpowers/plans/2026-12-24-merged-status.md). `main` contains it.

- [x] Move a task to Merged after its merge, and to Done when all CI of the merge commit passes (fake GitHub only)
- [x] Show the CI state on the board, in the details and in the merge dialog, with a confirmed manual move
- [x] Pass the Go and frontend gates, foundation smoke and domain E2E
- [x] Independent review: no critical finding. The three important findings and one minor one are fixed with tests
- [ ] Decide on the deferred review findings: a failed board read can hide a stored CI result for 5 minutes, work in a secondary repository has no CI state, and `changed` can reveal a move in a repository that the member cannot read
- [ ] Decide on a possible early move to Done: a check suite that starts after another one has passed is not awaited, so the task can move before all CI of the merge commit has finished
- [ ] Create the App private key and store it in the backend's Vercel project (user only)
- [ ] Subscribe the GitHub App to `Pull request`, `Check suite` and `Status` events
- [ ] Verify passing, failing and re-run CI with a real merge in a test repository

## Cloud migration tracking

- [ ] Cloud account free plans, model availability, data policy and synthetic AI live smoke verified
- [x] Shared AI quota concurrency, uncertain reservation recovery and provider cooldown verified on disposable PostgreSQL
- [ ] Neon direct migration and pooled runtime compatibility verified
- [x] Local disposable PostgreSQL shared branch/invitation rate limits, signed per-client OAuth limits and persisted branch/webhook recovery verified
- [ ] Hosted multi-instance rate limiting, Vercel trusted header and GitHub interrupted-operation recovery verified
- [ ] Staging deployment, authentication, webhook and backup/restore verified
- [ ] Independent security review and approval before production deployment

See [Cloud deployment setup](docs/CLOUD_DEPLOYMENT.md).

## Bug and API performance audit

The 2026-12-23 findings and their open work are recorded in [AUDIT_2026-12-23.md](docs/AUDIT_2026-12-23.md#open-work).

## API latency

Follow the [design](docs/superpowers/specs/2026-12-24-api-latency-design.md) and the [implementation plan](docs/superpowers/plans/2026-12-24-api-latency.md). All three steps are implemented, and `main` contains them.

- [x] Step 1: check repository access for workspace lists with fewer GitHub rounds
- [x] Step 2: let lists reuse confirmed read access for up to 60 seconds ([measurement](docs/AUDIT_2026-12-23.md#overview-after-remembering-list-access), fake GitHub only)
- [x] Pass the Go gates, foundation smoke and domain E2E for steps 1 and 2
- [x] Authorized independent review of step 2: approved, no critical or important finding
- [x] Compare the wall clock in the membership check cache (`backend/internal/repository/reconcile_cache.go`), so a suspended server instance cannot reuse a check for longer than 60 seconds
- [x] Independent review of that change (2026-12-24, reading only): approved with one low follow-up
- [x] Rate limit follow-up (`a9907aa`): stop GitHub requests of a limited token until the announced time, limit workspace requests to 120 a minute per user, and pause polling after a 429
- [x] Independent review of the rate limit follow-up (2026-12-24, reading only): approved with follow-ups, no critical or high finding
- [x] Fix the findings of both reviews. A second independent review (2026-12-24, reading only) approved the fixes with low follow-ups:
  - The workspace limit also counts requests that fail the GitHub membership check
  - A secondary GitHub limit sent as 403 without `Retry-After` starts the pause, and a pause ends on time after a suspension
  - A limited user no longer replaces a stored CI result
  - A branch creation checks the pause before it reserves the name. A name stays reserved after GitHub refuses the creation itself
  - The access caches expire when the wall clock moves backwards
  - A 429 from a merge dialog action pauses polling and offers a retry, and a pause counts from the failure
  - Both dialog findings of the second review are fixed with tests, but were not reviewed again
- [x] Count the requests to all other protected endpoints before the membership check too
- [x] Independent review of that change (`cad2c7e`, 2026-12-24, reading only): approved with four low follow-ups on tests and documentation, all addressed. These later changes were not reviewed again
- [x] Limit `/me` to 120 reads and 30 changes a minute per user, and sign-out to 30 with its own counter, as the API contract already allows
- [x] Independent review of that change (`26157d4`, 2026-12-25, reading only): approved with five low follow-ups. These later changes were not reviewed again:
  - A user over the limit sees a message to wait a minute, and the sign-in page no longer shows its form to that user. Both have tests
  - The limit tests also cover an invalid CSRF token at sign-out, the session after a refused sign-out, and a new auth route
  - [SECURITY.md](docs/SECURITY.md) states when a sign-out still needs a profile read, and that all sessions of a user share the limits
- [x] Check whether links that Next.js prefetches use up the `/me` limit. They do not: in Chrome on a production build with a fake API, each page load or section change read the profile once, and prefetching never did
- [ ] Decide on "sign out everywhere". A user cannot end the other sessions, so one stolen session can keep using the shared limits
- [ ] Decide on a narrow race: a limited board can discard a CI result that a webhook reads at the same time. The next board read repairs it
- [x] Step 3: show feedback on sidebar links and the workspace link (Task 6)
- [x] Step 3: refresh Board and My Tasks 30 seconds after the last answer (Task 7)
- [x] Step 3: check the 11 browser items on the local fixture with a fake GitHub, all passed (Task 8). The two last code changes, for a 404 and for errors in the full task view, came after this check and have component tests only
- [ ] Compare the cost estimate with the current limits and usage in Vercel and Neon
- [ ] Record production request times before the release, and again after it
- [ ] Check with the real GitHub, and confirm that `member` webhooks reach production
- [ ] Decide on the release. See the [release and undo order](docs/PLANS.md#release-and-undo-order)

Follow-ups, checked in Chrome on 2026-12-24 with a fake API at 1280, 390 and 360 pixels. A real screen reader was not used:

- [x] Keep the keyboard focus after a section or workspace change: on the section link, or on the page content if that link is not visible
- [x] Tell screen readers that a page is loading, if it takes longer than half a second
- [x] Show feedback in the workspace switcher and on the workspace cards while a page loads

## Next features

Selected by the user on 2026-12-24. Add each feature to the [PRD](docs/PRD.md) when its design is approved.

### Planned

- [ ] Release a branch such as `develop` to another such as `main` from Refline, with rules for who can do what on each branch (R20). See the [design](docs/superpowers/specs/2027-01-02-release-and-branch-rules-design.md) and the [plan](docs/superpowers/plans/2027-01-02-branch-rules.md)
  - [x] Approve the design and the plan of the first step (approved by the user on 2027-01-02)
  - [x] Step 1: migration 00027, API and the Branch rules tab in English and Thai
  - [x] Step 1: pass the Go and frontend gates, foundation smoke and domain E2E in Chrome at 1280, 768, 390 and 360 pixels
  - [x] Step 1: independent review (2027-01-02, reading only): no critical finding. The important one, an old page that could give a right back to someone who left and joined again, and the minor ones are fixed, mostly with tests. The fixes were not reviewed again
  - [ ] Step 1: check the state of GitHub rules and a refused merge live
  - [ ] Step 1: release in the order migration 00027, API, frontend
  - [ ] Step 2: release path, Release tab and released tasks. Needs its own plan

- [x] UI redesign: circles and the branch map on every page and form, without losing a function (extends R06, R11 and R14). See the [design](docs/superpowers/specs/2026-12-28-ui-redesign-design.md), [plan](docs/superpowers/plans/2026-12-28-ui-redesign.md) and [verification](docs/PHASE_10_REVIEW.md#ui-redesign-verification-2026-12-28)
  - [x] Step 1: colours, surfaces and shell
  - [x] Step 2: shared rows, drawings and forms
  - [x] Step 3: tasks
  - [x] Step 4: Overview with the branch map
  - [x] Step 5: Branches, Members, Activity and Settings
  - [x] Step 6: pages outside the shell
  - [x] Step 7: documents, full local checks and independent review
- [ ] A branch shows its first pushed commit and moves its task to In progress (R19). See the [design](docs/superpowers/specs/2026-12-28-branch-commits-design.md) and the [plan](docs/superpowers/plans/2026-12-28-branch-commits.md)
  - [x] Migration 00021, API, Board, Branches and Overview in English and Thai, with the local gates
  - [ ] Push a commit to a real branch and see the change live
  - [ ] Release in the order migration 00021, API, frontend
- [ ] Open branches follow GitHub without a pull request event (extends R15): merges without a pull request and deletions. See [ARCHITECTURE.md](docs/ARCHITECTURE.md)
  - [x] Migrations 00022 and 00023, API and frontend, with the local gates and the database integration suites
  - [ ] Merge and delete a real branch on GitHub and see the change live
  - [ ] Release in the order migrations 00022 and 00023, API, frontend
- [ ] Restore an archived task: list archived tasks and return one to the board, with permission checks and an Activity record (extends R05). See the [design](docs/superpowers/specs/2026-12-26-restore-archived-tasks-design.md) and the [plan](docs/superpowers/plans/2026-12-26-restore-archived-tasks.md)
  - [x] The API lists archived tasks and restores one, with the same access as archiving
  - [x] The board has an Archived view with read-only details and Restore, in English and Thai
  - [x] Pass the Go and frontend gates, foundation smoke and domain E2E in Chrome at 1280, 390 and 360 pixels
  - [x] Independent review (2026-12-26, reading only): no critical finding. The important finding, a failed restore without a message in the full view, and the minor ones are fixed with tests. The fixes were not reviewed again
  - [ ] Release the API before the frontend
- [ ] Delete an archived task for good, and show the archive in My Tasks (extends R05). See the [design](docs/superpowers/specs/2026-12-29-delete-archived-tasks-design.md)
  - [x] Approve the approach and rules (approved by the user on 2026-12-29)
  - [x] Pass the Go and frontend gates, foundation smoke and domain E2E in Chrome at 1280, 390 and 360 pixels
  - [ ] Independent review of the new permission rule
  - [ ] Release in the order migration 00024, API, frontend
- [ ] Put the task ID and a sequence in new branch names (extends R07). See the [design](docs/superpowers/specs/2026-12-29-task-id-in-branch-names-design.md) and the [plan](docs/superpowers/plans/2026-12-29-task-id-in-branch-names.md)
  - [x] Approve the approach and format (approved by the user on 2026-12-29)
  - [x] Pass the Go and frontend gates, foundation smoke and domain E2E
  - [ ] Release in the order migration 00025, API, frontend
- [ ] Hybrid member management in GitHub-managed workspaces (extends R04): invite, change roles, and remove members from Refline while preserving GitHub synchronization. See the [design](docs/superpowers/specs/2026-12-29-hybrid-member-management-design.md)
  - [x] Approve Approach 1 (Hybrid) (approved by the user on 2026-12-29)
  - [x] Migration 00026 (`workspace_members.role_customized`), API, Members UI in English and Thai, OpenAPI contract, Go and frontend gates, `foundation-smoke.ps1` (`TestHybridMemberManagementDisposable`), and `domain-e2e.ps1` (158 validated exchanges, 56/56 OpenAPI operations)
  - [ ] Verify live GitHub collaborator invitation and removal on a real repository
  - [ ] Release in the order migration 00026, API, frontend
- [ ] Open the task or page of an Activity event (extends R10). See the [design](docs/superpowers/specs/2027-01-02-activity-links-design.md) and the [plan](docs/superpowers/plans/2027-01-02-activity-links.md)
  - [x] Approve approach A and the destinations (approved by the user on 2027-01-02)
  - [x] The API returns `task_id`, and the feed, the Settings and Members tabs and the Archived view open from a link
  - [x] Pass the Go unit tests and the frontend gates, and check the links in a browser with synthetic data
  - [x] Pass foundation smoke, which includes `testActivityTasks`, and domain E2E (172 validated exchanges, 58/58 OpenAPI operations)
  - [ ] Release the API before the frontend
- [ ] Keep the board search and filters in the URL, so that a filtered view can be shared and survives a reload (extends R06). See the [design](docs/superpowers/specs/2026-12-25-board-filters-in-url-design.md) and the [plan](docs/superpowers/plans/2026-12-25-board-filters-in-url.md)
  - [x] The API, the database and the frontend accept a board or My Tasks page as the sign-in destination
  - [x] The URL holds the search and filters
  - [x] Pass the Go and frontend gates, foundation smoke and domain E2E, which now checks the filters and sign-in in Chrome at 1280, 390 and 360 pixels
  - [x] Independent review (2026-12-25, reading only): approved with follow-ups, no critical finding. The two important findings and the differences between the Go and TypeScript destination rules are fixed with tests. The fixes were not reviewed again
  - [ ] Decide on the open low findings: a task saved into another repository can add `repository` to the URL of the page opened meanwhile (legacy workspaces), and the browser scenario does not cover Back between two repositories
  - [ ] Release in the order migration 00019, API, frontend
- [ ] Delete a branch from the Branches page and mark protected branches (extends R16). See the [evidence](docs/PHASE_10_REVIEW.md#deletion-from-the-branches-page-2026-12-26)
  - [x] The tab Created from Refline offers Delete branch to Owners, Admins and Members, but not for a protected branch or an archived task
  - [x] A deletion that a GitHub rule refuses says so, also in the task
  - [ ] Check a protected branch and a ruleset on the real GitHub
  - [ ] Release the API before the frontend
- [ ] Restore a deleted branch (extends R16). See the [design](docs/superpowers/specs/2026-12-26-restore-deleted-branch-design.md), the [plan](docs/superpowers/plans/2026-12-26-restore-deleted-branch.md) and the [evidence](docs/PHASE_10_REVIEW.md#restoring-a-deleted-branch-2026-12-26)
  - [x] Approve the design, including its proposed items (approved by the user on 2026-12-26)
  - [x] Migration 00020 stores the commit of a deletion and lets a restore hold the name
  - [x] The API restores a branch once, at the commit it had, and never overwrites a branch on GitHub
  - [x] The task and the Branches page offer Restore branch, in English and Thai
  - [x] Independent review (2026-12-26, reading only): no critical finding. The four important ones are fixed with tests. The fixes were not reviewed again. See the [evidence](docs/PHASE_10_REVIEW.md#independent-review-of-the-restore-2026-12-26)
  - [x] After a lost answer, a branch that has the restored commit in its history counts as restored (decided by the user on 2026-12-26)
  - [ ] Restore one merged and one unmerged branch live
  - [ ] Release in the order migration 00020, API, frontend
- [ ] Merge a branch again after new commits (extends R13). See the [evidence](docs/PHASE_10_REVIEW.md#merging-a-branch-again-2026-12-26)
  - [x] The card shows commits pushed after a merge, and the dialog opens and merges another pull request
  - [ ] Merge one branch twice live
- [ ] New commits after a merge move the task back to In progress (extends R13, R15 and R18). See the [design](docs/superpowers/specs/2027-01-02-reopen-after-merge-design.md) and the [plan](docs/superpowers/plans/2027-01-02-reopen-after-merge.md)
  - [x] Approve the design, including its proposed items (approved by the user on 2027-01-02)
  - [x] Migration 00028, API and frontend in English and Thai, with the local gates, foundation smoke and domain E2E (2027-01-02)
  - [x] Independent review (2027-01-02): no critical finding. Two important and the minor findings were fixed, except those below
  - [x] Independent review of the lock order in `internal/settle` (2027-01-02): the order is sound. A merge that was stored while an open page read the branch could be undone, and a repository event could deadlock with a move. Both are fixed
  - [x] A sign-out during a token refresh no longer blocks foreign-key checks on the user, such as recording a merge (`LockSessionUser` uses `FOR NO KEY UPDATE`)
  - [x] Independent review of the lock fixes (2027-01-02, reading only): no critical or important finding. A first commit that was merged during the check is stored again. That last fix was not reviewed again
  - [x] Known limit, older than this change: a sign-out during a token refresh can still delay a workspace by up to 5 seconds when a member sync updates the same user, and the sign-out itself can then end with 503 and must be repeated. Kept, because a sign-out that does not wait could leave the encrypted token stored (decided by the user on 2027-01-02)
  - [x] Fix three defects with regression tests (2027-01-02): the card did not offer a new pull request while the details stayed open, a restore at the merged commit kept the label New commits, and a branch with new commits that was deleted on GitHub held back its task
  - [ ] Independent review of these three fixes
  - [ ] Left from the review: ask less often when only merged branches wait, and tests for one repository in two workspaces and for a real deletion and restore
  - [ ] Release in the order migration 00028, API, frontend
  - [ ] Subscribe the GitHub App to `Push` events
  - [ ] Push to a merged branch on GitHub and see the change live
- [ ] Support Markdown and checklists in the task description, with sanitized output to prevent XSS (extends R05)
- [ ] Import GitHub Issues as tasks, limited to a one-way, one-time import of the issues a member selects. Link each task to its issue and prevent duplicates. Two-way sync is out of scope. Needs the GitHub App permission Issues read, approved by every installation owner

### Later

- [ ] Command palette (Ctrl+K) to find or create a task from any page. Wait until workspaces have enough tasks to need it
- [ ] Personal notifications. Wait, or start only with "CI of my task failed". An inbox, preferences and due date reminders need a separate decision, because reminders need a scheduled job
