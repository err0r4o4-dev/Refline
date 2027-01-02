# Refline

Refline is a developer workspace that connects GitHub repositories, team tasks and Git branches. Each new workspace belongs to one GitHub repository and keeps that association when reconnecting. A team can plan work on a board, get an AI-assisted branch name, create the branch, merge it through a pull request and follow its CI without leaving Refline.

## Features

- **Workspaces and members:** GitHub sign-in, workspace roles, invitations, and member management that stays in sync with GitHub collaborators.
- **Tasks:** Kanban and List views, My Tasks, search and filters that are kept in the URL, assignees, due dates and priorities. Tasks can be archived, restored and deleted for good.
- **Branches:** names suggested by AI or typed by hand, with the task ID in the name. Refline creates, deletes and restores branches on GitHub.
- **Merging:** pull requests with their changes, conflicts and CI results, and merge commit, squash or rebase. A task moves to Merged, and then to Completed when CI of the merge commit passes. New commits after the merge move it back to In progress.
- **Branch rules:** the Owner decides who can use a branch as a base, merge into it and delete it.
- **Overview and Activity:** a branch map, items that need attention, and a history that links to its tasks.
- **Notifications:** selected events to Discord and Slack.
- **Interface:** English and Thai, light and dark themes, desktop and mobile layouts.

## Project status

Phases 01 to 08 and Phase 10 are implemented and verified with fake providers, disposable databases and a local browser. Many checks against the real GitHub and the hosting providers are still open, and so are releases from one branch to another. [TODO.md](TODO.md) is the record of what is verified, released and open. The phase reviews in `docs/` hold the evidence.

## Technology

| Layer | Stack |
| --- | --- |
| Frontend | Next.js App Router, React, TypeScript, Tailwind CSS, TanStack Query, React Hook Form, Zod |
| Backend | Go, Chi, REST, OpenAPI |
| Database | PostgreSQL, pgx, sqlc, Goose |
| Integrations | GitHub App (sign-in, repositories, webhooks), go-github, 9Router or Cloudflare Workers AI, Discord and Slack webhooks |
| Development | pnpm, Docker Compose, Vitest, React Testing Library, Go testing, browser checks in Chrome |
| Hosting | Vercel Next.js and Go, Neon PostgreSQL, Cloudflare DNS |
| CI | GitHub Actions, which also publishes container images from `main` |

The foundation pins Node.js 24.24.0, pnpm 12.30.1, Next.js 16.5.3, React 19.3.1, Go 1.27.5 and PostgreSQL 18.7. Dependency versions are recorded in `frontend/pnpm-lock.yaml`, `backend/go.mod` and `backend/go.sum`.

## Local development

| Service | Host port | Container port |
| --- | --- | --- |
| Next.js | 3100 | 3000 |
| Go API | 8100 | 8080 |
| PostgreSQL | 5433 | 5432 |

The browser API base is same-origin `/api/v1`. Next.js forwards it to Go. See the [architecture](docs/ARCHITECTURE.md) for routing and the [OpenAPI contract](docs/openapi.yaml) for all operations.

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

#### GitHub App

Register a GitHub App with expiring user authorization tokens, the callback URL above and a webhook secret, and install it on the repositories that you want to use. Every installation owner has to approve permissions that are added later.

| Repository permission | Needed for |
| --- | --- |
| Metadata read | Repository access |
| Administration write | Inviting and removing collaborators |
| Contents write | Creating, merging, deleting and restoring branches |
| Pull requests write | Opening and merging pull requests |
| Checks read, Commit statuses read | CI results |

When an HTTPS ingress is available, set the webhook endpoint to `/api/v1/webhooks/github` and subscribe to these events. Installation and user authorization events arrive without a subscription.

| Event | Effect |
| --- | --- |
| `Repository` | A renamed or transferred repository is updated |
| `Member` | A changed collaborator takes effect in Refline |
| `Pull request` | Merges made on GitHub appear in Refline |
| `Check suite`, `Status` | A merged task moves to Completed when CI passes, and failed CI can send a notification |
| `Push` | New commits on a merged branch move its task back to In progress |

To let the server read CI after a merge while nobody has Refline open, also set `GITHUB_APP_ID` and `GITHUB_APP_PRIVATE_KEY`. Both are optional. Without them, an open board does this check.

Creating and merging branches also needs push access of the signed-in user. Discord and Slack need no environment variables: an Owner or Admin adds an incoming webhook URL under Settings, Notifications, and Refline encrypts it with `TOKEN_ENCRYPTION_KEY`.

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

The script uses a uniquely named Compose project and temporary PostgreSQL storage. It exercises the frontend and Go health routes, database readiness failure, Goose migration up/down/up, and the database integration suites with fake providers. When the development stack is running, choose unused test ports with `-FrontendPort 13105 -ApiPort 18105 -DatabasePort 15435`. CI runs these checks using local services and fixtures.

After the frontend build, install the OpenAPI tooling using `npm ci --prefix tools/openapi --ignore-scripts --no-audit --no-fund` if it is not already installed. Run the full-stack domain fixture with the local `postgres:18.7` image and Chrome available:

```powershell
node --test tools/openapi/*.test.mjs
pwsh -NoProfile -File tests/domain-e2e.ps1
```

The domain fixture uses the production Next.js server and same-origin forwarding, Go HTTP handlers with fake GitHub and naming providers, and a fresh PostgreSQL database in a uniquely named temporary container. It validates observed requests and responses against the OpenAPI schemas, asserts that every documented operation was exercised, and drives Chrome through the main workflows, from login and invitations to tasks, branches and merges. It also verifies denied actions, idempotent replay, uncertain branch outcomes and timeout cleanup. The fixture uses loopback ports 13106 and 15436 by default, configurable with `-FrontendPort` and `-DatabasePort`. Use `-ChromePath` if Chrome is installed at a different path. CI runs it after the foundation smoke test.

### AI branch naming

Configure the Go API with `AI_BASE_URL` (the 9Router OpenAI-compatible base URL ending in `/v1`), `AI_API_KEY`, `AI_MODEL` (selected model identifier `LLM-Model`), `AI_TIMEOUT` (a positive Go duration up to 10 seconds), and `AI_DAILY_LIMIT` (positive requests per workspace per UTC day). Leave all AI variables empty to disable AI generation and keep manual naming available. Use HTTPS for remote gateways. HTTP is supported for local loopback and Docker Desktop's `host.docker.internal`.

The API reserves each request before contacting the provider, including requests that fail or have an uncertain outcome. The user reviews and can edit every proposal, and nothing is created on GitHub until they confirm it. For Cloudflare Workers AI, see [cloud deployment](docs/CLOUD_DEPLOYMENT.md). Confirm model and endpoint compatibility with an authorized live test before enabling generation against the actual gateway.

## Documentation

- [Product requirements](docs/PRD.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Database design](docs/DATABASE.md)
- [Design system](docs/DESIGN_SYSTEM.md)
- [Security](docs/SECURITY.md)
- [OpenAPI contract](docs/openapi.yaml)
- [Implementation plan and release order](docs/PLANS.md)
- [Cloud deployment](docs/CLOUD_DEPLOYMENT.md)
- [VM deployment](docs/VM_DEPLOYMENT.md)
- [Phase 10 verification](docs/PHASE_10_REVIEW.md)
- [Architecture decisions](docs/adr/0001-record-architecture-decisions.md)
- [Progress tracker](TODO.md)
- [Codex instructions](AGENTS.md)
- [Claude Code instructions](CLAUDE.md)

## Project scope

See the [PRD](docs/PRD.md) for requirements, exclusions and acceptance criteria. AI is used only to suggest branch names.

## Hosting

The hosted site uses two Vercel Hobby projects, Neon PostgreSQL Free and Cloudflare DNS. Migrations do not run automatically, so apply them before the API that needs them. See [cloud deployment setup and gates](docs/CLOUD_DEPLOYMENT.md). A move to a VM is prepared in [VM deployment](docs/VM_DEPLOYMENT.md).
