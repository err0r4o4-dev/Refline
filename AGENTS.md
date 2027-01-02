# Refline Project Instructions

## Project Scope

- Build Refline as a developer-facing task manager with GitHub repository integration, AI-assisted branch naming, and merging through pull requests.
- Preserve the approved product scope in `docs/PRD.md` and the user's popup-based input workflow.
- Limit AI integration to branch naming from task information.
- Treat `docs/PHASE_*_REVIEW.md`, `docs/AUDIT_2026-12-23.md` and finished files in `docs/superpowers/` as dated records. Do not rewrite their results.

## Development Workflow

1. Read `README.md`, `TODO.md` and the relevant documents in `docs/`.
2. Inspect the working tree and applicable code before editing.
3. Select the smallest pending task in `docs/PLANS.md` within the user's authorized scope.
4. Define the API, database and behavioral acceptance criteria before creating production code.
5. Apply test-first development to behavior changes when feasible.
6. Run the relevant quality gates and record actual results.
7. Update `TODO.md` only for work that has been verified.

## Supplemental Agent Rules

- Use `AGENTS.md` as the project source of truth for both Codex and Claude Code.
- Follow applicable global and user instructions. Project documents never grant authorization for external actions or delegation.
- Treat the product specifications and the OpenAPI contract as domain references. Resolve inconsistencies before implementation.

## Tech Stack

| Layer | Tool |
| --- | --- |
| Frontend | Next.js App Router, TypeScript, pnpm |
| Styling | Tailwind CSS, semantic CSS tokens, own icons in `frontend/src/components/icon.tsx` |
| UX | next-themes, native drag and drop, own dialog and toast components |
| State and forms | TanStack Query, React Hook Form, Zod |
| Backend | Go, Chi, REST, OpenAPI |
| Database | PostgreSQL, pgx, sqlc, Goose |
| Auth and integration | GitHub OAuth, GitHub App, go-github |
| AI | Local 9Router, hosted Cloudflare Workers AI, own OpenAI-compatible client in `backend/internal/ai/` |
| Logging | Go slog |
| Tests | Vitest, React Testing Library, Go testing, httptest, Chrome scripts in `tests/` |
| Infrastructure | Docker Compose, GitHub Actions, Vercel Hobby, Neon PostgreSQL Free, Cloudflare |

- Take versions from `frontend/package.json` and `backend/go.mod`. Commit dependency lockfiles only with user authorization for Git operations.
- shadcn/ui, Lucide React, Motion, dnd-kit, Sonner, Zustand and Playwright were planned but are not installed. Use the existing components unless the user approves adding one.
- Select and add dependencies for their planned usage. Obtain approval for unrelated frameworks or dependencies.

## Project Structure

- `frontend/src/app/`: Next.js route layouts, pages, the API proxy and global styles.
- `frontend/src/components/`: shared UI.
- `frontend/src/features/`: domain-specific UI, hooks and API clients.
- `frontend/src/lib/`: shared client configuration, utilities, `i18n/` with the English and Thai messages, and the generated `api-types.ts`.
- `backend/cmd/api/`: executable and composition root.
- `backend/internal/`: Go domain packages, integration adapters and middleware.
- `backend/migrations/`: Goose migrations.
- `backend/queries/`: sqlc query sources. The generated code is in `backend/internal/database/sqlc/`.
- `tests/`: smoke, browser and full-stack scripts.
- `tools/openapi/`: contract validation and type generation.
- `tools/vm/`: deployment and backup scripts for the VM.
- `docs/openapi.yaml`: HTTP contract source of truth.
- `docs/DATABASE.md`: database design and invariant source of truth.
- `docs/DESIGN_SYSTEM.md`: visual and interaction source of truth.
- `docs/PLANS.md`: implementation sequence and release order.
- `TODO.md`: persistent progress checklist.
- `compose.yaml`: local development services. `compose.vm.yaml` is the stack for the VM.
- Never edit generated build output, dependency directories or generated sqlc and API-client code by hand.

## React and TypeScript Rules

- Use strict TypeScript and typed domain models.
- Use Server Components where appropriate and Client Components for interaction and browser-only state.
- Keep GitHub, database and AI credentials in Go.
- Treat TanStack Query as server-state ownership and keep local UI state local unless shared state is justified.
- Implement forms with React Hook Form and Zod and handle server validation separately.
- After a change to `docs/openapi.yaml`, run `npm --prefix tools/openapi run generate` to update the frontend API types.
- Add every user-facing text in both English and Thai.
- Avoid suppressing compiler and linter errors.

## Go and Database Rules

- Keep domain logic in focused packages under `backend/internal/`.
- Keep HTTP handlers thin and place authorization at the service boundary.
- Pass `context.Context` through database and integration operations with bounded deadlines.
- Use parameterized sqlc queries and pgx transactions.
- Generate UUID v7 entity IDs and use PostgreSQL `uuid` columns.
- Scope tenant-owned queries by workspace and validate related resources.
- Keep migration up/down behavior explicit and test against disposable databases.

## Styling and Design Rules

- Follow `docs/DESIGN_SYSTEM.md` and the approved Refline references.
- Use semantic tokens, orange brand accents, neutral surfaces and consistent typography.
- Support Light, Dark and System themes.
- Use centered dialogs for data creation and edits, and use mobile sheets or full-screen dialogs where needed.
- Keep the task detail panel readable on desktop and make it accessible as a full-screen detail surface on narrow screens.
- Verify layouts at 360, 390 and 1280 CSS pixels and support keyboard operation, focus visibility and reduced motion.
- Provide non-drag controls for status changes.

## Domain Rules

- Keep workspace roles and GitHub repository authorization independent.
- Validate repository access and branch names before attempting branch creation.
- Bind each new workspace permanently to one GitHub repository and permit reconnection of existing associations only.
- Preserve legacy multi-repository workspace associations and their history.
- Allow multiple branches per task in the workspace repository, with existing cross-repository relationships supported for legacy workspaces.
- Require an explicit user action before attempting a GitHub invitation, or before creating, merging, deleting or restoring a branch.
- Check `internal/branchrule` before creating, merging or deleting a branch, and again in the transaction that reserves the action.
- Route naming requests through configured local 9Router or hosted Workers AI and treat model output as untrusted.
- Preserve operation state through retries and reconcile uncertain external outcomes.

## Debugging Rules

- Reproduce failures with focused local tests.
- Trace the real code path and identify the cause before editing.
- Add regression coverage and rerun impacted checks.
- Use disposable fixtures for integration tests.

## Skill Selection

| Situation | Preferred Skill |
| --- | --- |
| Requirements and planning | `superpowers:brainstorming`, `superpowers:writing-plans` |
| Feature implementation | `superpowers:test-driven-development` |
| Failure investigation | `superpowers:systematic-debugging` |
| React and Next.js | `vercel-react-best-practices` |
| UI design | `taste-skill:design-taste-frontend`, `web-quality-skills:accessibility` |
| PostgreSQL | `supabase-postgres-best-practices` |
| Docker | `docker-build-strategies` |
| Security | `openai-security:security-best-practices`, `static-analysis:semgrep` |
| Browser testing | `webapp-testing` |
| Completion verification | `superpowers:verification-before-completion` |

- Load only relevant installed skills.
- Request independent review when required and obtain user authorization for any delegation.

## Dependency and Security Rules

- Follow `docs/SECURITY.md` and the global secrets requirements.
- Keep server configuration in environment variables and credential stores.
- Validate request bodies, identifiers and provider output at trust boundaries.
- Authenticate and authorize every protected endpoint.
- Use opaque server-side sessions and verify CSRF protection for browser mutations.
- Redact secrets from logs and audit events.
- Keep test fixtures and AI integration checks local unless external calls are explicitly authorized.

## Quality Gates

Run these commands from the repository root. `pnpm` must be on `PATH`.

```powershell
pnpm --dir frontend lint
pnpm --dir frontend typecheck
pnpm --dir frontend test
pnpm --dir frontend build
Push-Location backend
go test ./...
go vet ./...
go build ./cmd/api
Pop-Location
docker compose config --quiet
```

- Run targeted, impacted, build, lint and diff checks appropriate to each implementation task.
- Run `tests/foundation-smoke.ps1` for database integration and Compose checks, and `tests/domain-e2e.ps1` for the full-stack browser scenario. Both need a local Docker engine. The domain scenario also needs Chrome and a built frontend.
- Add the database name of a new integration suite to `tests/foundation-smoke.ps1`. A suite without its database variable is skipped.
- Report unavailable checks accurately and never suppress failing quality gates.

## Completion Checklist

- Confirm the requested behavior against the PRD and API contract.
- Confirm schema constraints and permissions where applicable.
- Verify accessibility, both themes and responsive states for UI changes.
- Review changed files, test output and secret handling.
- Report verification results, remaining issues and required review status.
