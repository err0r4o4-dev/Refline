# ADR 0001 — Refline foundations

Date — 2026-12-19

Status — accepted product direction. Implementation compatibility and hosting details remain open.

## Context

Refline combines GitHub team access, task organization and AI-assisted branch naming. The user wants to learn Go, prefers separated frontend/backend development and supplied a modern minimal design reference. The MVP requires reliable workspace and repository authorization without a code execution agent.

## Decisions

| Area | Decision | Rationale |
| --- | --- | --- |
| Application | Next.js + Go + PostgreSQL | Clear frontend/backend ownership and opportunity to learn Go while retaining a familiar React UI. |
| Architecture | Go modular monolith | Single deployable API with domain boundaries suits the initial product. |
| Persistence | PostgreSQL, pgx, sqlc, Goose, UUID v7 | Relational constraints, typed SQL and explicit migrations fit memberships, tasks and branch reservations. |
| Auth | GitHub OAuth + server session + GitHub App | Authenticate identity separately from scoped repository integration. |
| AI | User's 9Router via configurable Go adapter | Use the user's gateway to generate candidate branch names. Model/compatibility will be verified later. |
| Branch actions | Explicit human confirmation, multiple branches per task | Retain control over GitHub changes and support multi-repository work. |
| UI | Refline brand, orange accent, Light/Dark/System, modal entry | Match the agreed product reference and keep forms in context. |
| Local ports | 3100, 8100, 5433 | User-approved host ports. |
| Hosting | Vercel + Railway + Cloudflare DNS | Managed deployment proposal after local development. Confirm costs and compatibility before production. |
| Repository layout | Monorepo | Share project documentation and contract across frontend and backend. |

## Alternatives considered

- Next.js full-stack would simplify initial setup and language sharing. Go was chosen to meet the backend learning goal and provide an independent API.
- NestJS would preserve TypeScript across the entire application. Go better matches the user's chosen backend direction.
- Autonomous coding agents introduce execution isolation, additional AI costs and review complexity. The agreed product scope is branch naming only.
- VPS hosting provides more server responsibility and control. Managed hosting is the initial proposal and VPS remains an option after local development.

## Consequences

Maintain two runtimes and an explicit HTTP contract. Enforce scope and permissions in Go. Develop and test provider interactions with adapters and avoid assumptions about actual permissions. Review migration, concurrency and integration recovery before production. New architectural decisions are recorded in additional ADRs when they become necessary.
