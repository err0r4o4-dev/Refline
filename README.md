# Refline

Refline is a developer workspace that connects GitHub repositories, team tasks and AI-assisted Git branch naming. Teams can organize work on a Kanban board, assign tasks, review a proposed branch name and create that branch on GitHub from Refline.

## Project status

Planning stage. This repository currently contains specifications and agent instructions. Application scaffolding, database migrations, dependencies and external integrations are pending.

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

Exact versions will be selected and locked during foundation setup.

## Local development target

| Service | Host port | Container port (planned) |
| --- | --- | --- |
| Next.js | 3100 | 3000 |
| Go API | 8100 | 8080 |
| PostgreSQL | 5433 | 5432 |

The future browser API base is same-origin `/api/v1`, forwarded to Go. See the [architecture](docs/ARCHITECTURE.md) for routing and the [implementation plan](docs/PLANS.md) for setup and validation. Startup commands will be documented when the application and Compose configuration exist.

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

