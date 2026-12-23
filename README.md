# Refline

Refline is a developer workspace that connects GitHub repositories, team tasks and AI-assisted Git branch naming. Each new workspace belongs to one GitHub repository and preserves that association when reconnecting. Teams can organize work on a Kanban board, assign tasks, review a proposed branch name and create that branch on GitHub from Refline.

## Project status

Phase 01 design and planning have been approved. Phase 02 provides the application foundation, health endpoints, local containers and baseline quality checks. Phase 03 adds GitHub sign-in, sessions and workspaces, verified locally with a fake OAuth provider and a live GitHub login. Phase 04 adds GitHub App repository connections, members, invitations, signed webhook processing and activity history, verified with local fixtures. See [TODO.md](TODO.md) and [Phase 04 verification](docs/PHASE_04_REVIEW.md) for progress and live integration limits.

Phase 05 adds task and label APIs, task assignment, filtering, Kanban and List views, My Tasks and responsive forms. The local browser fixture passed. Final disposable database verification passed. All independent review findings are fixed. See [Phase 05 verification](docs/PHASE_05_REVIEW.md).

Phase 06 adds local AI branch-name suggestions, editable and manual names, and durable workspace quota accounting. See the [Phase 06 verification](docs/PHASE_06_REVIEW.md) for local evidence and pending independent review and live 9Router verification.

## Technology

| Layer | Planned stack |
| --- | --- |
| Frontend | Next.js App Router, TypeScript, Tailwind CSS, shadcn/ui |
| Backend | Go, Chi, REST, OpenAPI |
| Database | PostgreSQL, pgx, sqlc, Goose |
| Integrations | GitHub OAuth, GitHub App, go-github, user's 9Router |
| Development | pnpm, Docker Compose, Vitest, Playwright, Go testing |
| Hosting | Vercel Next.js and Go, Neon PostgreSQL, Cloudflare DNS |
| CI | GitHub Actions |

The foundation pins Node.js 24.24.0, pnpm 12.30.1, Next.js 16.5.3, React 19.3.1, Go 1.27.5 and PostgreSQL 18.7. Dependency versions are recorded in `frontend/pnpm-lock.yaml`, `backend/go.mod` and `backend/go.sum`.

## Local development target

| Service | Host port | Container port |
| --- | --- | --- |
| Next.js | 3100 | 3000 |
| Go API | 8100 | 8080 |
| PostgreSQL | 5433 | 5432 |

The browser API base is same-origin `/api/v1`. Next.js forwards the health, authentication, profile, workspace, repository, member, invitation, activity and task routes to Go. See the [architecture](docs/ARCHITECTURE.md) for routing and the [implementation plan](docs/PLANS.md) for upcoming features.

### Run locally

Install Docker with Compose, Node.js and Go at the versions above. Keep the three local ports free. Configure `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET` using the OAuth credentials of your registered GitHub App, and set `GITHUB_APP_SLUG` to its URL slug. The registered local callback is `http://localhost:3100/api/v1/auth/github/callback`. Set `GITHUB_WEBHOOK_SECRET` to the same secret configured in the app registration (at least 32 characters). In PowerShell, generate a local development password, session secret and token encryption key and configure the Compose connection.

```powershell
$env:POSTGRES_PASSWORD = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(24))
$env:DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@postgres:5432/refline?sslmode=disable"
$env:APP_ORIGIN = 'http://localhost:3100'
$env:GITHUB_CALLBACK_URL = 'http://localhost:3100/api/v1/auth/github/callback'
$env:SESSION_SECRET = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
$env:TOKEN_ENCRYPTION_KEY = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
docker compose up --build
```

Supply configuration through your environment or ignored local configuration before starting Compose. The migration service applies the domain schema before the API starts. Retain the session secret and token encryption key between restarts. Users with an earlier OAuth App session need to sign in through the GitHub App to authorize repository access.

For Phase 04, register a GitHub App with expiring user authorization tokens and enable installation on the intended test repositories. Grant repository Metadata read, Contents read and Administration write permissions. Configure the callback URL above and a webhook secret. When an authorized HTTPS ingress is available, set its webhook endpoint to `/api/v1/webhooks/github` and subscribe to repository lifecycle changes. Subscribe to `Pull request` events as well, so that merges made on GitHub appear in Refline; this needs the Pull requests permission. Installation and user authorization events are also handled. See the [GitHub App configuration and permission references](docs/PHASE_04_REVIEW.md) before live testing.

Phase 07 branch creation also requires GitHub App repository Contents write permission and effective push access for the signed-in user on the target repository. Review and approve the App permission update in GitHub before a live test. See the provider feasibility notes in [Phase 01 review](docs/PHASE_01_REVIEW.md). The local fixture uses synthetic provider responses. The operation history reserves each repository and branch name permanently, including failed and uncertain attempts, so a retry with the same key retrieves the recorded operation.

Phase 10 also requires the GitHub App permissions Pull requests write, Checks read and Commit statuses read, and subscriptions to the `Pull request` and `Check suite` events. Every installation owner has to approve new permissions. Discord and Slack notifications need no environment variables: an Owner or Admin adds an incoming webhook URL under Settings, Notifications, and Refline encrypts it with `TOKEN_ENCRYPTION_KEY`.

Open [Refline](http://localhost:3100), [liveness](http://localhost:3100/api/v1/health/live) and [readiness](http://localhost:3100/api/v1/health/ready). Retain the same password for subsequent starts using the existing development database. Store real configuration securely using the variable names in `.env.example`. `docker compose down` stops the project and preserves its database volume.

### Quality checks

```powershell
corepack pnpm@12.30.1 --dir frontend install --frozen-lockfile --ignore-scripts
corepack pnpm@12.30.1 --dir frontend test
corepack pnpm@12.30.1 --dir frontend lint
corepack pnpm@12.30.1 --dir frontend typecheck
$env:APP_ORIGIN = 'http://localhost:3100'
$env:API_INTERNAL_URL = 'http://127.0.0.1:8100'
corepack pnpm@12.30.1 --dir frontend build
Push-Location backend
go test ./...
go vet ./...
go build ./cmd/api
Pop-Location
```

Run the end-to-end foundation test with a local Docker Linux engine and the development ports free.

```powershell
pwsh -NoProfile -File tests/foundation-smoke.ps1
```

The script uses a uniquely named Compose project and temporary PostgreSQL storage. It exercises the frontend and Go health routes, database readiness failure, Goose migration up/down/up, and authentication, workspace, repository, invitation, webhook and task integration tests with fake providers. When the development stack is running, choose unused test ports with `-FrontendPort 13105 -ApiPort 18105 -DatabasePort 15435`. CI runs these checks using local services and fixtures.

After the frontend build, install the OpenAPI tooling using `npm ci --prefix tools/openapi --ignore-scripts --no-audit --no-fund` if it is not already installed. Run the full-stack domain fixture with the local `postgres:18.7` image and Chrome available:

```powershell
node --test tools/openapi/*.test.mjs
pwsh -NoProfile -File tests/domain-e2e.ps1
```

The domain fixture uses the production Next.js server and same-origin forwarding, Go HTTP handlers with fake GitHub and naming providers, and a fresh PostgreSQL database in a uniquely named temporary container. It validates observed requests and responses against the OpenAPI schemas, asserts that every documented operation was exercised, and drives Chrome through login, invitation acceptance, task management and reviewed branch creation. It also verifies denied actions, idempotent replay, uncertain branch outcomes and timeout cleanup. The fixture uses loopback ports 13106 and 15436 by default, configurable with `-FrontendPort` and `-DatabasePort`. Use `-ChromePath` if Chrome is installed at a different path. CI runs it after the foundation smoke test.

### AI branch naming (Phase 06)

Configure the Go API with `AI_BASE_URL` (the 9Router OpenAI-compatible base URL ending in `/v1`), `AI_API_KEY`, `AI_MODEL` (selected model identifier `LLM-Model`), `AI_TIMEOUT` (a positive Go duration up to 10 seconds), and `AI_DAILY_LIMIT` (positive requests per workspace per UTC day). Leave all AI variables empty to disable AI generation and keep manual naming available. Use HTTPS for remote gateways. HTTP is supported for local loopback and Docker Desktop's `host.docker.internal`.

The API reserves each request before contacting 9Router, including requests that fail or have an uncertain outcome. The user can edit or copy a validated proposal without creating a GitHub branch. Phase 07 adds the explicit branch creation workflow. Confirm model and endpoint compatibility with an authorized live test before enabling generation against the actual gateway.

## Documentation

- [Product requirements](docs/PRD.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Database design](docs/DATABASE.md)
- [Design system](docs/DESIGN_SYSTEM.md)
- [Security](docs/SECURITY.md)
- [OpenAPI contract](docs/openapi.yaml)
- [Implementation plan](docs/PLANS.md)
- [Architecture decisions](docs/adr/0001-record-architecture-decisions.md)
- [Progress tracker](TODO.md)
- [Codex instructions](AGENTS.md)
- [Claude Code instructions](CLAUDE.md)

## Project scope

The MVP includes GitHub authentication, workspaces, repository access, invitations, task management, branch naming through 9Router, branch creation, activity history and accessible light/dark interfaces. See the PRD for exclusions and acceptance criteria.

## Cloud hosting preparation

The approved target is two Vercel Hobby projects, Neon PostgreSQL Free and Cloudflare Workers AI Free. The interim self-hosted deployment remains the rollback target. See [cloud deployment setup and gates](docs/CLOUD_DEPLOYMENT.md).
