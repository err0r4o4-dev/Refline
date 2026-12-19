# Phase 01 readiness review

Date: 2026-12-20

Status: PASS — planning and design baseline approved and verified. Provider feasibility is documented; actual provider integration and runtime dependency installation remain checks in their owning implementation phases.

## Deliverables

- [Interactive board prototype](mockups/index.html). Open locally in a browser. The prototype includes sample tasks, board/list views, search, a priority filter, task detail, create/edit task dialogs, branch suggestion and confirmation dialogs, and Light/Dark/System modes. The responsive styles provide status selection on narrow screens.
- Original product, architecture, database, security and API specifications were inspected. The December 20 user-supplied reference now guides the grouped sidebar, three-column board, inline task details and branch diagram. The [standalone branch mark](mockups/refline-mark.svg) is a vector interpretation of the reference for the mockup and favicon.
- Prototype actions use in-memory sample data. No provider, database or application server is contacted. The mobile menu previews the workspace navigation, and other pages are static placeholders in both navigation layouts.

## Contract and security review

| Area | Observation |
| --- | --- |
| R01–R04 | OAuth, session, workspaces, repositories, invitations and membership operations are present. The approved invitation request includes independent repository pull/push selections. Session absolute expiry is 7 days, idle expiry 24 hours, and invitation expiry 7 days. |
| R05–R06 | Task CRUD/archive, labels, status, position and version fields are present. The user approved optional repository_id in TaskUpdate. The updated contract requires same-workspace destination access, optimistic concurrency and retained branch history. |
| R07–R09 | Suggestions, remote branch listing, branch creation and task/workspace branch queries are present. Branch creation includes idempotency and CSRF parameters. |
| R10–R12 | Activity, profile theme and workspace settings operations are present. |
| Tenant isolation | Database design specifies composite workspace foreign keys and service checks. Enforcement must be demonstrated in later migration and service tests. |
| Authentication | Cookie security is defined at the contract root. Browser mutation parameters include CSRF. The design proposes seven-day absolute session and invitation lifetimes; idle expiry and retention still require a decision. |
| Recovery | Durable reservations, base SHA and unknown status are specified. A matching ref alone is insufficient evidence of creation. |
| Labels | Approved six-digit hex colors remain the API and database validation rule. The UI offers a palette and computes contrast-safe label text. |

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
| TypeScript | 6.0.2 | [Release](https://github.com/microsoft/TypeScript/releases/tag/v6.0.2), [Next.js ESLint config peer range](https://github.com/vercel/next.js/blob/v16.5.3/packages/eslint-config-next/package.json) |
| ESLint / eslint-config-next | 10.17.0 / 16.5.3 | [ESLint release](https://github.com/eslint/eslint/releases/tag/v10.17.0), [typescript-eslint supported versions](https://typescript-eslint.io/users/dependency-versions/) |
| Tailwind PostCSS plugin | 4.3.5 | [Published package](https://www.npmjs.com/package/%40tailwindcss/postcss?activeTab=versions) |
| Vitest / Vite (test runner dependency) | 5.1.2 / 8.4.4 | [Vitest release](https://github.com/vitest-dev/vitest/releases/tag/v5.1.2), [requirements](https://vitest.dev/guide/), [Vite release](https://github.com/vitejs/vite/releases/tag/v8.4.4) |
| React Testing Library | 16.3.3 | [Published package](https://www.npmjs.com/package/%40testing-library/react?activeTab=versions) |
| Playwright | 1.66.1 | [Release](https://github.com/microsoft/playwright/releases/tag/v1.66.1) |
| Go | 1.27.5 | [Go release history](https://go.dev/doc/devel/release) |
| Chi | 5.5.0 | [Release](https://github.com/go-chi/chi/releases/tag/v5.5.0), [fixed advisory](https://pkg.go.dev/vuln/GO-2026-6824) |
| PostgreSQL | 18.7 | [Supported versions](https://www.postgresql.org/support/versioning/), [18 documentation](https://www.postgresql.org/docs/18/) |
| pgx | 5.11.0 | [Release and Go support](https://github.com/jackc/pgx/releases) |
| sqlc | 1.31.1 | [Release](https://github.com/sqlc-dev/sqlc/releases/tag/v1.31.1) |
| Goose | 3.30.2 | [Release](https://github.com/pressly/goose/releases/tag/v3.30.2) |
| UUID v7 | google/uuid 1.6.0 candidate | [Release](https://github.com/google/uuid/releases/tag/v1.6.0), [NewV7 API](https://pkg.go.dev/github.com/google/uuid#NewV7) |

Use the previously planned runtime and dependency stack. The Next.js package manifest accepts Node 24 and React 19.3.1; its ESLint configuration supports TypeScript 6.0.2 and ESLint 10.17.0. TypeScript 7 is outside that lint peer range. [Next.js manifest](https://github.com/vercel/next.js/blob/v16.5.3/packages/next/package.json). pnpm, Docker and PostgreSQL executable accessibility has not been established in the managed environment. Install and validate workspace-local tooling or approved container images when Foundation begins, and pin remaining libraries during their owning phases. Do not install globally without authorization.

### Approved implementation decisions

- Task repository edits: the user approved optional repository_id in TaskUpdate on December 20. The amended contract and related architecture rules preserve workspace isolation, optimistic concurrency and branch history. Structural regression tests and OpenAPI lint passed.
- Invitations: the user approved explicit pull/push selection per repository, independent of workspace role. InvitationCreate now uses a repository/permission object array and InvitationRepository records the requested permission. Validate provider support and effective access, including personal repository limitations, before attempting grants. The modal previews the approved selection.
- Session lifetime: user approved seven-day absolute lifetime, 24-hour idle timeout, and seven-day invitation expiry. Store last_seen_at, reject expired/revoked sessions and never extend absolute expiry. Retention after expiry/revocation remains an implementation decision.
- Label colors: user approved the six-digit hex contract, UI palette and contrast-safe text computation.
- 9Router: the user selected `LLM-Model` for AI_MODEL on December 20. Verify instance compatibility using an authorized test before integrating live. Keep the model configurable and validate generated branch names server-side.

## Verification

| Check | Result | Evidence |
| --- | --- | --- |
| OpenAPI specification lint | PASS | Existing Redocly CLI validated the contract, exit 0. |
| TaskUpdate repository contract regression | PASS | Node test suite, 2 passed. The repository-field test failed before the amendment and passed afterward. Service authorization tests remain in Phase 05. |
| Invitation and label contract regression | PASS | Node test suite, 3 passed; the two permission-structure tests failed before the amendment and passed afterward. Combined contract suite 5/5; actual provider and session enforcement remains in the owning phases. |
| API operation inventory | PASS | 42 operations; no missing CSRF parameter found in non-webhook POST/PATCH/PUT/DELETE operations. |
| Prototype script syntax | PASS | Node compiled the embedded script with new Function, exit 0. |
| Desktop, mobile, interaction, zoom, theme and visual checks | PASS | Chrome Headless with host approval, exit 0. Reference layout at 1586px; emulated 1280/390/360px, Light/Dark/System, task/branch/invitation dialogs, focus, full-screen mobile detail, long title, state recovery, 200% effective page zoom and doubled computed font sizes. Current screenshots inspected. |
| Application tests, typecheck, build and lint | NOT APPLICABLE | Phase 02 scaffolding does not exist. |
| Workspace isolation and provider integration tests | BLOCKED | Implementations and disposable fixtures do not exist yet. |
| Independent mockup review | PASS | Authorized separate reviewer inspected the original and current reference revision source and browser test output. The resize keyboard-focus finding was corrected, regression-tested and passed re-review. Reviewer did not run the browser or inspect screenshots. |
| Independent planning contract and policy review | PASS | The authorized reviewer examined task repository changes, per-repository permission, session policy, invitation mockup and current test output. No material defect remained in the scoped review. The reviewer did not run the tests independently. |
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

## Foundation and later verification

- The revised reference-based mockup and logo interpretation are approved. The scoped visual checks passed in emulation; real-device testing remains for later application validation.
- Resolve and lock the published Foundation version candidates during Phase 02 installation. Remaining domain dependencies are installed during their owning phases.
- GitHub permissions and 9Router API feasibility were confirmed from provider documentation. Actual account and 9Router instance checks remain required in Phases 04 and 06; they require authorized test credentials and no live calls were made in Phase 01.
- Task repository editing, session/idle/expiry policy, invitation access and label color behavior are approved. The amended structural contract tests passed. Positive/negative authorization, tenant isolation, session concurrency, transaction rollback and real provider compatibility require runtime tests in the owning phases.
- Scoped independent mockup and planning contract reviews passed. Independent architecture/security review of the implementation remains required in Phase 08.

No Git index, branch, history or remote changes were made. No external integration calls or deployments were made.
