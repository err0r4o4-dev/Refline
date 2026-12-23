# Phase 10 Step 5: Discord and Slack Notifications Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Tell one Discord and one Slack channel per workspace about merges, conflicts and failed CI, without affecting a merge.

**Architecture:** A new package `internal/notify` owns channels, the outbox and delivery. `branch` and `webhook` only enqueue in their transaction. HTTP handlers flush the outbox after the commit, because the backend has no background worker.

**Tech Stack:** Go, PostgreSQL, sqlc, `net/http`, Next.js, TanStack Query.

**Spec:** [design](../specs/2026-12-23-merge-through-pull-requests-design.md), section "Step 5 — Discord and Slack notifications".

## Global Constraints

- Accept only `https://discord.com/api/webhooks/<id>/<token>` and `https://hooks.slack.com/services/<a>/<b>/<c>`. Rebuild the URL from validated parts.
- Never return the URL after saving and never log it. A Go `url.Error` contains the URL, so only its kind may be used.
- All events are off by default. Only Owner and Admin manage or list channels.
- 2-second limit for sending. 3 attempts or 24 hours. Respect `Retry-After`. Rows are kept for 30 days.
- Disable the channel after 401, 403, 404 or 410. 5 test messages per workspace per minute.

## Decisions

- The migration is 00015, because 00013 and 00014 were used by other work.
- A flush claims at most 4 due deliveries, new ones first. The spec says 2, but one event can already need 2.
- `PUT` keeps the saved URL when `url` is absent, so events can change without entering the URL again.
- Saving or removing a channel is recorded in Activity with the provider only, so that members can see where data goes.
- Failed conclusions are the ones that the merge view already shows as failed.
- A flush is skipped when less than 3 seconds of the request remain. The delivery stays due.

## Review Focus

- A URL with a lookalike host, a port, credentials, a query or extra path segments is rejected.
- A task title with `@everyone`, `<!channel>` or a masked link reaches the channel as plain text.
- The same merge from Refline and the webhook sends one message.
- A channel that is slow, redirects or fails never delays the response by more than about 2 seconds or changes the merge result.
- An Admin replaces the URL while an old delivery fails with 404: the new channel stays enabled.

### Task 1: URL, message and sender

**Files:** Create `backend/internal/notify/target.go`, `message.go`, `sender.go` and tests.

**Produces:** `ParseURL(provider, raw string) (string, error)`; `Message{Event, Repository, Branch, Base, TaskKey, Title, URL}`; `(*Sender).Send(ctx, provider, url string, m Message) Result`, where `Result` has a kind (`sent`, `retry`, `refused`, `gone`, `denied`) and `RetryAfter`.

- [x] Unit tests with a fake transport for the Review Focus, 204, 400, 401, 404, 410, 429, 500 and a timeout. Then implement.

### Task 2: Storage and service

**Files:** Create `backend/migrations/00015_notifications.sql`, `backend/queries/notification.sql`, `backend/internal/notify/service.go`, `delivery.go`, `http.go`; modify `backend/internal/auth/token.go`, `cmd/api/main.go`; test `backend/internal/database/phase10_notification_integration_test.go`; add the suite `NOTIFICATION` to `tests/foundation-smoke.ps1`.

**Produces:** `notify.Enqueue(ctx, q, event string, pullRequest uuid.UUID) error`, `notify.EnqueueFailedChecks(ctx, q, installation, repository int64, head string) error`, `(*Service).Flush(ctx)`, and the four routes of the spec.

- [x] Integration tests for roles, encryption, retries, expiry, disabling, leases and the migration down and up. Then implement.

### Task 3: Events

**Files:** Modify `backend/internal/branch/merge.go`, `merge_http.go`, `backend/internal/webhook/webhook.go`, `backend/internal/github/checks.go`.

- [x] Integration tests: a merge is sent once from both paths, a conflict once per head, failed CI once per head and only for a tracked open pull request. Then implement.

### Task 4: Contract, proxy and settings

**Files:** `docs/openapi.yaml`, `frontend/src/lib/api-types.ts` (generated), `auth-proxy.ts` and its test, `tests/domain-e2e.mjs`, `tests/domain-browser.mjs`, `domain_e2e_test.go`; create `frontend/src/features/workspace/notification-settings.tsx` and its test; modify `settings-panel.tsx`, `activity-feed.tsx`, both message files, `globals.css`.

- [x] Component tests: the URL is never shown again, events start off, privacy text is present, a Member sees no form, test and remove work, a disabled channel gives its reason. Then implement and check in the browser.
