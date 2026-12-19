# Refline

Refline is a developer workspace that connects GitHub repositories, team tasks and AI-assisted Git branch naming. Teams can organize work on a Kanban board, assign tasks, review a proposed branch name and create that branch on GitHub from Refline.

## Project status

Phase 01 design and planning have been approved. Phase 02 provides the application foundation, health endpoints, local containers and baseline quality checks. Phase 03 adds GitHub sign-in, sessions and workspaces, verified locally with a fake OAuth provider and a live GitHub login. See [TODO.md](TODO.md) for verified progress.

## Technology

| Layer | Planned stack |
| --- | --- |
| Frontend | Next.js App Router, TypeScript, Tailwind CSS, shadcn/ui |
| Backend | Go, Chi, REST, OpenAPI |
| Database | PostgreSQL, pgx, sqlc, Goose |
| Integrations | GitHub OAuth, GitHub App, go-github, user's 9Router |
| Development | pnpm, Docker Compose, Vitest, Playwright, Go testing |
| Hosting | Vercel, Railway Go service, Railway PostgreSQL, Cloudflare DNS |
| CI | GitHub Actions |

The foundation pins Node.js 24.24.0, pnpm 12.30.1, Next.js 16.5.3, React 19.3.1, Go 1.27.5 and PostgreSQL 18.7. Dependency versions are recorded in `frontend/pnpm-lock.yaml`, `backend/go.mod` and `backend/go.sum`.

## Local development target

| Service | Host port | Container port |
| --- | --- | --- |
| Next.js | 3100 | 3000 |
| Go API | 8100 | 8080 |
| PostgreSQL | 5433 | 5432 |

The browser API base is same-origin `/api/v1`. Next.js forwards the health, authentication, profile and workspace routes to Go. See the [architecture](docs/ARCHITECTURE.md) for routing and the [implementation plan](docs/PLANS.md) for upcoming features.

### Run locally

Install Docker with Compose, Node.js and Go at the versions above. Keep the three local ports free. Configure `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET` using your registered GitHub OAuth app. The registered local callback is `http://localhost:3100/api/v1/auth/github/callback`. In PowerShell, generate a local development password and session secret and configure the Compose connection.

```powershell
$env:POSTGRES_PASSWORD = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(24))
$env:DATABASE_URL = "postgres://refline:$($env:POSTGRES_PASSWORD)@postgres:5432/refline?sslmode=disable"
$env:APP_ORIGIN = 'http://localhost:3100'
$env:GITHUB_CALLBACK_URL = 'http://localhost:3100/api/v1/auth/github/callback'
$env:SESSION_SECRET = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
docker compose up --build
```

Supply configuration through your environment or ignored local configuration before starting Compose. The migration service applies the domain schema before the API starts. Retain the session secret between restarts.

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

The script uses a uniquely named Compose project and temporary PostgreSQL storage. It exercises the frontend and Go health routes, database readiness failure, Goose migration up/down/up, and the authentication and workspace integration tests with a fake OAuth provider. CI runs these checks using local services and fixtures.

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
