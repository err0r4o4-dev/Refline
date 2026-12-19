# Phase 01 readiness review

Date: 2026-12-20

Status: Partial — visual baseline approved, reference-based mockup and amended task API contract validated. Remaining integration and implementation-policy decisions are pending.

## Deliverables

- [Interactive board prototype](mockups/index.html). Open locally in a browser. The prototype includes sample tasks, board/list views, search, a priority filter, task detail, create/edit task dialogs, branch suggestion and confirmation dialogs, and Light/Dark/System modes. The responsive styles provide status selection on narrow screens.
- Original product, architecture, database, security and API specifications were inspected. The December 20 user-supplied reference now guides the grouped sidebar, three-column board, inline task details and branch diagram. The [standalone branch mark](mockups/refline-mark.svg) is a vector interpretation of the reference for the mockup and favicon.
- Prototype actions use in-memory sample data. No provider, database or application server is contacted. The mobile menu previews the workspace navigation, and other pages are static placeholders in both navigation layouts.

## Contract and security review

| Area | Observation |
| --- | --- |
| R01–R04 | OAuth, session, workspaces, repositories, invitations and membership operations are present. |
| R05–R06 | Task CRUD/archive, labels, status, position and version fields are present. The user approved optional repository_id in TaskUpdate. The updated contract requires same-workspace destination access, optimistic concurrency and retained branch history. |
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

### Foundation version candidates (December 20)

The installed executables still report Node 24.22.3 and Go 1.27.4. The following published versions are candidates for the Foundation lockfiles and container tags. Version publication was checked against project release or package pages. Actual peer dependency resolution, package installation, image availability and builds remain unverified.

| Component | Candidate | Evidence |
| --- | --- | --- |
| Node.js | 24.24.0 LTS | [Security release](https://nodejs.org/en/blog/release/v24.24.0) |
| pnpm | 12.30.1 | [Published package](https://www.npmjs.com/package/pnpm?activeTab=versions), [Node 24 compatibility](https://pnpm.io/installation/) |
| Next.js | 16.5.3 | [Published package](https://www.npmjs.com/package/next?activeTab=versions), [support policy](https://nextjs.org/support-policy) |
| React / React DOM | 19.3.1 | [React](https://www.npmjs.com/package/react?activeTab=versions), [React DOM](https://www.npmjs.com/package/react-dom?activeTab=versions) |
| Tailwind CSS | 4.3.5 | [Published package](https://www.npmjs.com/package/tailwindcss?activeTab=dependencies) |
| TypeScript | 7.1.2 candidate, subject to Next.js tooling and lint compatibility | [Published package](https://www.npmjs.com/package/typescript?activeTab=code) |
| Go | 1.27.5 | [Go release history](https://go.dev/doc/devel/release) |
| Chi | 5.5.0 | [Release](https://github.com/go-chi/chi/releases/tag/v5.5.0), [fixed advisory](https://pkg.go.dev/vuln/GO-2026-6824) |
| PostgreSQL | 18.7 | [Supported versions](https://www.postgresql.org/support/versioning/), [18 documentation](https://www.postgresql.org/docs/18/) |
| pgx | 5.11.0 | [Release and Go support](https://github.com/jackc/pgx/releases) |
| sqlc | 1.31.1 | [Release](https://github.com/sqlc-dev/sqlc/releases/tag/v1.31.1) |
| Goose | 3.30.2 | [Release](https://github.com/pressly/goose/releases/tag/v3.30.2) |
| UUID v7 | google/uuid 1.6.0 candidate | [Release](https://github.com/google/uuid/releases/tag/v1.6.0), [NewV7 API](https://pkg.go.dev/github.com/google/uuid#NewV7) |

Use the previously planned runtime and dependency stack. pnpm, Docker and PostgreSQL executable accessibility has not been established in the managed environment. Install and validate workspace-local tooling or approved container images when Foundation begins, and pin the remaining libraries during their owning phases. Do not install globally without authorization.

### Decisions awaiting confirmation

- Task repository edits: the user approved optional repository_id in TaskUpdate on December 20. The amended contract and related architecture rules preserve workspace isolation, optimistic concurrency and branch history. Structural regression tests and OpenAPI lint passed.
- Invitations: the PRD distinguishes GitHub access from the workspace role, while the current request only contains repository IDs and the role. Recommend explicit least-privilege repository access selection where GitHub supports it, and record/provider-verify the actual outcome per repository. Decide the request schema and personal/organization policy before implementing invitations.
- Session lifetime: retain the proposed seven-day absolute lifetime and seven-day invitation expiry. Recommend a configurable, shorter idle timeout and retention policy finalized before authentication implementation.
- Label colors: the hex color API is broader than the database palette requirement. Recommend deciding an approved palette and contrast handling before task implementation.
- 9Router: the user selected `LLM-Model` for AI_MODEL on December 20. Verify instance compatibility using an authorized test before integrating live. Keep the model configurable and validate generated branch names server-side.

## Verification

| Check | Result | Evidence |
| --- | --- | --- |
| OpenAPI specification lint | PASS | Existing Redocly CLI validated the contract, exit 0. |
| TaskUpdate repository contract regression | PASS | Node test suite, 2 passed. The repository-field test failed before the amendment and passed afterward. Service authorization tests remain in Phase 05. |
| API operation inventory | PASS | 42 operations; no missing CSRF parameter found in non-webhook POST/PATCH/PUT/DELETE operations. |
| Prototype script syntax | PASS | Node compiled the embedded script with new Function, exit 0. |
| Desktop, mobile, interaction, zoom, theme and visual checks | PASS | Chrome Headless with host approval, exit 0. Reference layout at 1586px; emulated 1280/390/360px, Light/Dark/System, task/branch/invitation dialogs, focus, full-screen mobile detail, long title, state recovery, 200% effective page zoom and doubled computed font sizes. Current screenshots inspected. |
| Application tests, typecheck, build and lint | NOT APPLICABLE | Phase 02 scaffolding does not exist. |
| Workspace isolation and provider integration tests | BLOCKED | Implementations and disposable fixtures do not exist yet. |
| Independent mockup review | PASS | Authorized separate reviewer inspected the original and current reference revision source and browser test output. The resize keyboard-focus finding was corrected, regression-tested and passed re-review. Reviewer did not run the browser or inspect screenshots. |
| Git diff check | PASS | Tracked diff check returned exit 0. |

## Mockup review and browser evidence

The first Chrome launch in the managed sandbox failed during GPU process initialization. A fresh local Chrome profile launched through the host approval mechanism enabled browser verification. The test harness [verify.mjs](mockups/verify.mjs) uses Node and the local Chrome DevTools Protocol on loopback. It creates a fresh temporary browser profile and writes screenshots in [evidence](mockups/evidence/). Test execution returned exit 0 and no JavaScript exceptions.

- [Reference-sized desktop dark board and detail](mockups/evidence/1586-dark-reference.png)
- [Reference-sized desktop light board and detail](mockups/evidence/1586-light-reference.png)
- [Desktop dark board](mockups/evidence/1280-dark-board.png)
- [Desktop light board](mockups/evidence/1280-light-board.png)
- [360px mobile board](mockups/evidence/360-light-board.png)
- [390px mobile detail](mockups/evidence/390-dark-detail.png)
- [390px dark task dialog](mockups/evidence/390-dark-task.png)
- [390px light branch dialog](mockups/evidence/390-light-branch.png)
- [390px dark invitation dialog](mockups/evidence/390-dark-invite.png)
- [1280px light invitation dialog](mockups/evidence/1280-light-invite.png)

The authorized independent reviewer initially reported four defects: mobile navigation missing, dirty dialogs without confirmation, missing focus restoration, and branch confirmation losing editing context. These were fixed and retested. The reviewer returned PASS for the mockup after inspecting the changed source and actual browser output; no remaining material defect was reported in that scope.

Mobile results are browser viewport emulation; zoom tests halve the effective CSS viewport at 2x device scale and separately double computed text sizes. No real handset or browser-native text-only zoom setting was used. The review and browser tests do not establish backend security, integration behavior or final design approval.

Following the user's typography choice, Inter and IBM Plex Sans Thai were added as local fonts with their OFL licenses. The browser confirmed that Latin and Thai glyphs were rendered from the requested local fonts. The responsive suite was rerun with exit 0 and refreshed the screenshots.

The December 20 design revision applies selected-task inline detail, the branch diagram, grouped navigation, card labels and priorities, branch states, per-column task creation, search, sorting and filtering from the supplied reference. The mockup also includes the required Invite Member dialog under Mockup previews. Branch names retain the approved task-number template, and invitations and branch creation remain local simulations. Avatars are represented by initials until GitHub profile images are available. The current browser run passed all checks including suggested branch state, reference layout, local logo, both fonts, modal property edits, branch confirmation, invitation validation, unsaved checkbox selection and keyboard focus during desktop-to-mobile resize. The user approved this design baseline on December 20.

## Remaining Phase 01 work

- The revised reference-based mockup and logo interpretation are approved. The scoped visual checks passed in emulation; real-device testing remains for later application validation.
- Confirm package version pins and integration feasibility. The configured 9Router model identifier is selected; instance compatibility remains unverified.
- Resolve label color, invitation access and session policy decisions. Task repository editing is approved and the API amendment is validated.
- Scoped independent mockup review passed. Independent architecture/security review of the implementation remains required in Phase 08.
- Resolve the remaining decisions before moving to Phase 02. TODO.md marks the visual mockup milestone complete and retains the other pending Phase 01 items.

No Git index, branch, history or remote changes were made. No external integration calls or deployments were made.
