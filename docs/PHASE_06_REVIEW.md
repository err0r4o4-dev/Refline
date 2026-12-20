# Phase 06 verification

Date — 2026-12-20

Status — local implementation and verification passed. The subsequent authorized scoped independent review found no verified code or security defects. See [Phase 08 verification](PHASE_08_REVIEW.md). Live 9Router compatibility verification remains pending.

## Implementation

- `backend/internal/ai` uses the OpenAI-compatible non-streaming chat completions protocol documented by [9Router](https://github.com/decolua/9router/blob/master/skills/9router-chat/SKILL.md). The request is bounded, the response is parsed as a single `branch_name` field, redirects are refused, and transport uncertainty is classified without retrying. No new Go dependency is needed.
- `backend/internal/config/ai.go` validates gateway settings. All five settings may be empty to disable generation. Partial configuration fails safely by naming invalid variables. Remote HTTPS, local loopback HTTP, and Docker Desktop host HTTP are supported. The timeout is capped at ten seconds to fit the existing browser and API deadlines. Model selection is configured through `AI_MODEL`; the approved identifier is `LLM-Model`.
- `backend/internal/branch` implements the existing OpenAPI suggestion endpoint. It verifies the actor, workspace, task and both repository access proofs. It locks the workspace and repositories in Phase 05 order before reserving quota. Provider calls are outside the database transaction. A validated proposal is stored with its usage outcome in one transaction after the task version, template and local authorization are rechecked.
- Migration `00004_ai_suggestions.sql` adds tenant-scoped suggestion and AI request records. Every reserved request counts toward the workspace's limit for its UTC reservation day, including failed and unknown requests. A crash can leave a durable reserved record, which continues to count against the limit.
- The task detail's Branch name dialog supports generation, regeneration, manual editing and copying. It uses the active selected repository's default branch. Explicit base selection and branch creation are Phase 07 work. Manual drafts remain usable after provider errors.
- The Compose service receives AI configuration on the Go server only. The disposable smoke override disables AI to avoid accidental live usage during tests.

## Evidence at Phase 06 implementation time

| Check | Result |
| --- | --- |
| Go unit suite (`go test -count=1 ./...`) | PASS |
| Go vet (default and integration tags), build (`go build ./...`) | PASS |
| sqlc generated output consistency | PASS |
| PostgreSQL 18.7 disposable database integration | PASS — all four integration tests, 2.900s on final backend code |
| Phase 06 fixture cases | PASS — unauthorized and cross-workspace requests, invalid template and input, validated proposal, invalid model response, unknown provider result, concurrent requests at quota |
| Frontend Vitest | PASS — 46 tests across 10 files |
| Next type generation, TypeScript, ESLint, production build | PASS |
| Chrome headless local fixture | PASS — branch generation failure, manual entry, successful generation, regenerate, 1280/390/360 CSS pixels, touch emulation, Light/Dark/System, 200% CSS zoom and long content |
| OpenAPI spec lint, generated TypeScript check, contract tests | PASS — five contract tests |
| Compose and disposable smoke configuration | PASS — fixture variables only |
| Main scoped diff, formatting and credential-pattern scan | PASS — 29 changed paths checked |
| Full Compose foundation smoke | BLOCKED — full image rebuild may require external dependency downloads; database integration, browser production build, and Compose configuration exercised separately |
| Live 9Router request and actual instance/model compatibility | BLOCKED — explicit live call authorization and provider configuration required |
| Independent review | BLOCKED — user directed Main-only work, with review pending |
| Real device and hosted CI | BLOCKED — local emulation used, hosted execution not verified |

The initial browser command timed out at `Page.enable` inside the sandbox. The authorized local host execution passed. The first disposable database attempt encountered a temporary PostgreSQL initialization server; waiting for TCP readiness resolved it. All disposable containers created for this work were removed. The development database and live configuration were not used.

Browser fixture screenshots are in `C:\Users\title\AppData\Local\Temp\refline-auth-visual-aMPM9e` and contain synthetic fixture data. No live GitHub or 9Router calls were made. The working tree remains uncommitted on `feature/phase-4`.
