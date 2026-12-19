# Phase 01 readiness review

Date: 2026-12-19  
Status: Partial — visual validation and scoped mockup review passed; integration decisions and design approval remain pending.

## Deliverables

- [Interactive board prototype](mockups/index.html). Open locally in a browser. The prototype includes sample tasks, board/list views, search, a priority filter, task detail, create/edit task dialogs, branch suggestion and confirmation dialogs, and Light/Dark/System modes. The responsive styles provide status selection on narrow screens.
- Original product, architecture, database, security and API specifications were inspected. The prototype follows the documented orange palette and shell. The original visual reference and final logo asset are unavailable in the repository; the mark is a provisional CSS interpretation.
- Prototype actions use in-memory sample data. No provider, database or application server is contacted. The mobile menu previews the workspace navigation, and other pages are static placeholders in both navigation layouts.

## Contract and security review

| Area | Observation |
| --- | --- |
| R01–R04 | OAuth, session, workspaces, repositories, invitations and membership operations are present. |
| R05–R06 | Task CRUD/archive, labels, status, position and version fields are present. TaskUpdate omits repository_id although R05 includes repository in editable fields. Clarify whether changing a task's primary repository is permitted before implementing task edits. |
| R07–R09 | Suggestions, remote branch listing, branch creation and task/workspace branch queries are present. Branch creation includes idempotency and CSRF parameters. |
| R10–R12 | Activity, profile theme and workspace settings operations are present. |
| Tenant isolation | Database design specifies composite workspace foreign keys and service checks. Enforcement must be demonstrated in later migration and service tests. |
| Authentication | Cookie security is defined at the contract root. Browser mutation parameters include CSRF. The design proposes seven-day absolute session and invitation lifetimes; idle expiry and retention still require a decision. |
| Recovery | Durable reservations, base SHA and unknown status are specified. A matching ref alone is insufficient evidence of creation. |
| Labels | The API accepts six-digit hex colors; the database design proposes an allowed palette. Clarify the intended server validation before implementation. |

## Provider feasibility and runtime

- Node.js v24.22.3 and Go v1.27.4 were observed using the installed executable paths. Next.js 16 documents a minimum Node.js version of 20.9. Candidate runtime versions require dependency resolution and lockfile validation in Phase 02. Exact Next.js, React, pnpm, Go package, Docker and PostgreSQL versions remain unconfirmed.
- PostgreSQL 18 is a candidate supported baseline. UUID v7 generation remains in Go as specified. [PostgreSQL documentation](https://www.postgresql.org/docs/18/index.html)
- GitHub branch creation requires Contents write access, with endpoint-dependent permissions. Empty repositories cannot receive a new ref through this endpoint. [Git refs](https://docs.github.com/en/rest/git/refs)
- GitHub collaborator invitation requires Administration write permission. Organization-owned repositories support role selection; personal repository behavior and organization policies need verification. The current InvitationCreate schema selects repositories and application role but has no per-repository GitHub permission field. Resolve the intended mapping before Phase 04. [Collaborators](https://docs.github.com/en/rest/collaborators/collaborators)
- GitHub App user access tokens are restricted to the intersection of app and user permissions. This is a candidate for effective access checks and user-authorized operations; the OAuth/App token lifecycle and storage need explicit design. [GitHub App user tokens](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app)
- 9Router documents OpenAI-format chat completions and model discovery. Actual instance compatibility, authentication and model selection remain unknown. No live request was made. [9Router documentation](https://github.com/decolua/9router/blob/master/skills/9router-chat/SKILL.md)
- [Next.js installation requirements](https://nextjs.org/docs/app/getting-started/installation)

## Verification

| Check | Result | Evidence |
| --- | --- | --- |
| OpenAPI specification lint | PASS | Existing Redocly CLI validated the contract, exit 0. |
| API operation inventory | PASS | 42 operations; no missing CSRF parameter found in non-webhook POST/PATCH/PUT/DELETE operations. |
| Prototype script syntax | PASS | Node compiled the embedded script with new Function, exit 0. |
| Desktop, mobile, interaction, zoom, theme and visual checks | PASS | Chrome Headless with host approval, exit 0. Emulated 1280/390/360px, Light/Dark/System, dialogs, focus, full-screen mobile detail, long title, state recovery, 200% effective page zoom and doubled computed font sizes. Sixteen screenshots inspected. |
| Application tests, typecheck, build and lint | NOT APPLICABLE | Phase 02 scaffolding does not exist. |
| Workspace isolation and provider integration tests | BLOCKED | Implementations and disposable fixtures do not exist yet. |
| Independent review | PASS | Authorized separate reviewer inspected the scoped mockup source changes and actual test output. Four findings resolved on re-review. Reviewer did not run browser tests or inspect screenshots. |
| Git diff check | PASS | Existing tracked diff check returned exit 0; new prototype and report are untracked. |

## Mockup review and browser evidence

The first Chrome launch in the managed sandbox failed during GPU process initialization. A fresh local Chrome profile launched through the host approval mechanism enabled browser verification. The test harness [verify.mjs](mockups/verify.mjs) uses Node and the local Chrome DevTools Protocol on loopback. It creates a fresh temporary browser profile and writes screenshots in [evidence](mockups/evidence/). Test execution returned exit 0 and no JavaScript exceptions.

- [Desktop dark board](mockups/evidence/1280-dark-board.png)
- [Desktop light board](mockups/evidence/1280-light-board.png)
- [360px mobile board](mockups/evidence/360-light-board.png)
- [390px mobile detail](mockups/evidence/390-dark-detail.png)
- [390px dark task dialog](mockups/evidence/390-dark-task.png)
- [390px light branch dialog](mockups/evidence/390-light-branch.png)

The authorized independent reviewer initially reported four defects: mobile navigation missing, dirty dialogs without confirmation, missing focus restoration, and branch confirmation losing editing context. These were fixed and retested. The reviewer returned PASS for the mockup after inspecting the changed source and actual browser output; no remaining material defect was reported in that scope.

Mobile results are browser viewport emulation; zoom tests halve the effective CSS viewport at 2x device scale and separately double computed text sizes. No real handset or browser-native text-only zoom setting was used. The review and browser tests do not establish backend security, integration behavior or final design approval.

Following the user's typography choice, Inter and IBM Plex Sans Thai were added as local fonts with their OFL licenses. The browser confirmed that Latin and Thai glyphs were rendered from the requested local fonts. The responsive suite was rerun with exit 0 and refreshed the screenshots. The independent review predates this typography-only update.

## Remaining Phase 01 work

- Obtain original logo and design reference or approval of the provisional design. The scoped visual checks passed in emulation; real-device testing remains for later application validation.
- Confirm package version pins, provider permissions and the configured 9Router model.
- Resolve the task repository, label color, invitation access and session policy decisions.
- Scoped independent mockup review passed. Independent architecture/security review of the implementation remains required in Phase 08.
- Approve the visual mockup and decisions before moving to Phase 02. TODO.md remains pending because its acceptance items have not fully passed.

No Git index, branch, history or remote changes were made. No external integration calls or deployments were made.
