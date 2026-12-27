# Move Production to the VM Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans (or superpowers:subagent-driven-development, if the owner authorizes subagents) to implement this plan task by task. Steps use checkbox (`- [ ]`) syntax. The owner approved the design on 2026-12-28. No subagents, Git operations or changes to the VM, Cloudflare, GitHub, Vercel or Neon are authorized yet.

**Goal:** Serve `https://refline.thirawat.dev` from the VM with the existing data, behind the existing Cloudflare Tunnel.

**Architecture:** GitHub Actions builds public images. The owner starts a release on the VM with one script. A separate Compose project runs the frontend, API and PostgreSQL. Tasks 1 to 5 are code only and can be finished without touching any live system. Tasks 6 to 9 are operations, each with its own approval.

**Tech Stack:** Go 1.27.5, Next.js, PostgreSQL 18.7, Docker Compose, Bash, GitHub Actions, GHCR, cloudflared, age, rclone.

**Spec:** [design](../specs/2026-12-28-vm-deployment-design.md)

## Global Constraints

- PostgreSQL has no published host port. Published ports bind to `127.0.0.1` only: frontend 3200, API 8200. The rehearsal uses 3201 and 8201.
- Never start the application on a copy of production data while production runs.
- Never have two databases that accept writes.
- Never register a self-hosted runner for this public repository.
- No secret in the repository, an image, a command line, a log or the chat. The owner types secret values on the VM.
- Do not change the shared backup script, the other services on the VM or the cloudflared container.
- No schema migration is part of this work.
- Windows OpenSSH (`C:\Windows\System32\OpenSSH\ssh.exe`) is needed for the VM. Git Bash's `ssh` rejects the byte order mark in the SSH config.
- Commit steps are omitted, because Git operations need the owner's instruction. Offer a commit at the end of each code task.

## Status

Tasks 1 to 5 were implemented on 2026-12-28. The images have not been published, and nothing live was changed. An independent review (reading only) approved the login change with changes. All important findings were fixed with tests, but the fixes were not reviewed again. The text of Tasks 1 to 5 below is the original plan. The code differs in these points:

- A key with an HTTP origin is refused by the API, so the local check in Task 5 used an HTTPS origin.
- An IPv6 client is its /64 network.
- The backup reads the whole dump with `pg_restore --file=/dev/null`, because `--list` accepts a dump that is cut off.
- `table-counts.sql` leaves out parentheses in constraints, because PostgreSQL regroups them during a restore.
- `release.env` also records whether the running release passed its checks. A release that never worked is not a way back.
- The public check accepts only status 200, not a redirect.

## Refinements of the design

- **The decryption check is an API command,** `/api check token-key`, so restore drills can use it too.
- **Project name and ports are variables.** The rehearsal can then use the same Compose file next to production.
- **Read-only Neon also protects GitHub tokens.** `LockGitHubToken` uses `FOR UPDATE`, which a read-only transaction refuses before GitHub is called. A refresh already in progress must finish first (Task 8).

## Review Focus

- A visitor sends their own `CF-Connecting-IP` or `x-vercel-forwarded-for` header: it must not select the client identity in the other mode (Task 1). Cloudflare replacing the first one is checked live (Task 6).
- A deploy whose API never becomes ready: the script stops, leaves the frontend alone and prints how to undo (Task 4).
- A backup that fails halfway, or a dump that is cut off: nothing is uploaded, the deploy stops and no plaintext file stays (Task 4).
- A restore into a database that already has tables: refused, nothing is overwritten (Task 4).
- A reboot: the stack returns at the same version and does not run a migration (Tasks 3 and 6).

## Files

| File | Responsibility |
| --- | --- |
| `frontend/src/lib/server-config.ts`, `auth-proxy.ts`, `app/api/v1/[...path]/route.ts` | Select the trusted address header |
| `backend/internal/config/config.go` | Same rules for the API |
| `backend/internal/auth/token_check.go`, `backend/cmd/api/main.go`, `backend/queries/auth.sql` | `check token-key` command |
| `compose.vm.yaml`, `tools/vm/env.sample` | Stack and its settings, placeholders only |
| `tools/vm/deploy.sh`, `refline-backup.sh`, `restore-dump.sh`, `table-counts.sql` | Release, backup, restore, comparison |
| `tests/vm-compose.ps1`, `tests/vm-scripts.sh` | Checks for the two rows above |
| `.github/workflows/ci.yml` | Run the checks, publish images |
| `docs/VM_DEPLOYMENT.md` | Operating guide |

---

### Task 1: Login limit per client on the VM

**Files:**
- Modify: `frontend/src/lib/server-config.ts`, `frontend/src/lib/auth-proxy.ts:98-124`, `frontend/src/app/api/v1/[...path]/route.ts`, `backend/internal/config/config.go:52-80`, `backend/cmd/api/main.go:66-68`, `compose.yaml`
- Test: `frontend/src/lib/server-config.test.ts`, `frontend/src/lib/auth-proxy.test.ts`, `backend/internal/config/config_test.go`

**Interfaces:**
- Produces: `type LoginAddressHeader = 'x-vercel-forwarded-for' | 'cf-connecting-ip'`; `ServerConfig.loginAddressHeader?: LoginAddressHeader`, set only together with `loginProxyKey`; `forwardBrowserAPI(request, segments, apiOrigin, fetcher?, loginProxyKey?, loginAddressHeader: LoginAddressHeader = 'x-vercel-forwarded-for')`. The signature of `LoadLoginProxyKey` does not change.

Rules in both languages:

| Mode | Origin | Key |
| --- | --- | --- |
| `vercel` | HTTPS | Required, and `VERCEL=1` (unchanged) |
| `self-hosted` | HTTPS | Required |
| `self-hosted` | HTTP | Optional |
| `local` | HTTP | Refused (unchanged) |

- [x] **Step 1: Write the failing frontend tests.** In `server-config.test.ts`, replace the last assertion of the hosted test, which expects self-hosted HTTPS to work without a key. The design changes that rule.

```ts
const vm = { API_INTERNAL_URL: 'http://api:8080', APP_ORIGIN: 'https://refline.example.com', REFLINE_DEPLOYMENT_MODE: 'self-hosted' };
expect(() => readServerConfig(vm)).toThrow('LOGIN_PROXY_HMAC_KEY');
expect(() => readServerConfig({...vm, LOGIN_PROXY_HMAC_KEY: 'short'})).toThrow('LOGIN_PROXY_HMAC_KEY');
expect(readServerConfig({...vm, LOGIN_PROXY_HMAC_KEY: '01'.repeat(32)}).loginAddressHeader).toBe('cf-connecting-ip');
expect(readServerConfig({...vm, APP_ORIGIN: 'http://localhost:3100'}).loginProxyKey).toBeUndefined();
// `env` is the Vercel fixture that the test already defines.
expect(readServerConfig({...env, LOGIN_PROXY_HMAC_KEY: '01'.repeat(32)}).loginAddressHeader).toBe('x-vercel-forwarded-for');
```

In `auth-proxy.test.ts`, add `uses only the address header of the deployment mode`, with the fake timer and key of the Vercel test:
  - `cf-connecting-ip: 203.0.113.10` plus `x-vercel-forwarded-for: 203.0.113.99`, header argument `'cf-connecting-ip'`: the client is `3f4e796f4145e36ba7ad442e0384dcc3`, and neither address header is forwarded.
  - Only `x-vercel-forwarded-for`, same argument: redirect to `/login?error=oauth_failed`, no fetch.
  - Only `cf-connecting-ip`, default argument: the same refusal.
  - `cf-connecting-ip: 203.0.113.10, 203.0.113.11`: the same refusal.

- [x] **Step 2: Write the failing Go tests.** In `TestHostedLoginProxyRequiresKey`, change the last case to expect an error that names `LOGIN_PROXY_HMAC_KEY`. Add: self-hosted HTTPS with a 64-character key returns 32 bytes; with `"short"` fails; self-hosted with `http://localhost:3100` and no key returns no key and no error; self-hosted with `VERCEL=1` fails.

- [x] **Step 3: Run them.** `pnpm --dir frontend test src/lib/server-config.test.ts src/lib/auth-proxy.test.ts`, and from `backend`, `go test ./internal/config`. Expected: FAIL on the new cases only.

- [x] **Step 4: Implement both sides.** Pass `loginAddressHeader` through `route.ts`. In `main.go`, change the message to `APP_ORIGIN must use HTTPS when LOGIN_PROXY_HMAC_KEY is set`. In `compose.yaml`, pass `LOGIN_PROXY_HMAC_KEY: ${LOGIN_PROXY_HMAC_KEY:-}` to `api` and `frontend`.

- [x] **Step 5: Verify.** Repeat Step 3, then run the AGENTS quality gates. Expected: PASS.

- [x] **Step 6: Update `docs/SECURITY.md`.** State the VM rule: `CF-Connecting-IP` is trusted only because the frontend is bound to `127.0.0.1` behind Cloudflare.

- [x] **Step 7: Independent review.** Required before release, because this changes an authentication control. Needs the owner's authorization for a reviewer.

### Task 2: Check the encryption key against a restored database

**Files:**
- Create: `backend/internal/auth/token_check.go`
- Modify: `backend/queries/auth.sql`, `backend/cmd/api/main.go:49-61`; regenerate `backend/internal/database/sqlc`
- Test: `backend/internal/auth/token_check_test.go`

**Interfaces:**
- Produces: query `SampleGitHubToken :one` (`SELECT * FROM github_user_tokens ORDER BY updated_at DESC LIMIT 1`); `auth.CheckTokenKey(row sqlc.GithubUserToken, cipher *TokenCipher) error`; command `/api check token-key`.

- [x] **Step 1: Write failing tests.** `TestCheckTokenKey`: a row sealed with key A passes with A and fails with B. The error contains neither the token nor the key.
- [x] **Step 2: Run** `go test ./internal/auth -run TestCheckTokenKey`. Expected: FAIL, undefined.
- [x] **Step 3: Implement.** The command loads `config.Load` and `config.LoadGitHubApp`, reads one row, never calls GitHub and starts no server. Output and exit code:

| Case | Output | Exit |
| --- | --- | --- |
| Key matches | `token key: ok` | 0 |
| Key does not match | `token key: mismatch` | 1 |
| No stored token | `token key: no stored token to check` | 1 |

Keep `migrate up` as it is. The unknown-command error lists both commands.
- [x] **Step 4: Regenerate and verify.** From the repository root: `docker run --rm -v "${PWD}/backend:/src" -w /src sqlc/sqlc:1.31.1 generate`. Then `go test ./...` and `go vet ./...` in `backend`. Expected: PASS.

### Task 3: Compose stack for the VM

**Files:**
- Create: `compose.vm.yaml`, `tools/vm/env.sample`, `tests/vm-compose.ps1`
- Modify: `.github/workflows/ci.yml`

**Interfaces:**
- Produces: services `postgres`, `migrate` (profile `tools`), `api`, `frontend`; variables `REFLINE_PROJECT` (default `refline-prod`), `REFLINE_COMMIT` (required), `REFLINE_FRONTEND_PORT` (3200), `REFLINE_API_PORT` (8200).

- [x] **Step 1: Write `tests/vm-compose.ps1`.** It sets synthetic values, reads `docker compose -f compose.vm.yaml --profile tools config --format json` and fails unless:
  - `name` is `refline-prod`, and `REFLINE_PROJECT=refline-rehearsal` changes it
  - `postgres` and `migrate` have no `ports`; the others have one each, with `host_ip` `127.0.0.1` and ports 3200 and 8200
  - `postgres` and `migrate` use only network `data`, which is `internal`; `frontend` uses only `web`; `api` uses both
  - images are `postgres:18.7`, `ghcr.io/err0r4o4-dev/refline-api:<commit>` (`api`, `migrate`) and `ghcr.io/err0r4o4-dev/refline-frontend:<commit>`, and nothing has `build`
  - memory limits are 1 GB, 256 MB, 512 MB and 1 GB for `postgres`, `migrate`, `api` and `frontend`
  - the three long-running services use `unless-stopped` and `json-file` logs with `10m` and `3`; `migrate` uses `no`
  - no service that starts by default depends on `migrate`
  - the API and the frontend both receive `LOGIN_PROXY_HMAC_KEY`, and `config` fails without it, `REFLINE_COMMIT`, `POSTGRES_PASSWORD` or `TOKEN_ENCRYPTION_KEY`
- [x] **Step 2: Run it.** `./tests/vm-compose.ps1`. Expected: FAIL, file not found.
- [x] **Step 3: Write `compose.vm.yaml`.** Take the variables, health check and volume path from `compose.yaml`. Fix `REFLINE_DEPLOYMENT_MODE` to `self-hosted` and `API_INTERNAL_URL` to `http://api:8080`. `api` waits for a healthy `postgres`. Do not pass `DATABASE_MIGRATION_URL`, because host `postgres` is accepted without it.
- [x] **Step 4: Write `env.sample`.** Every variable, with placeholders. Comments: put values in single quotes, because Compose expands `$`; use a password without URL special characters in `DATABASE_URL`; `sslmode=disable` is allowed only inside the Compose network.
- [x] **Step 5: Verify and add to CI.** Run Step 2 again. Expected: PASS. Add it to the `foundation` job after the OpenAPI step.

### Task 4: Release, backup and restore scripts

**Files:**
- Create: `tools/vm/deploy.sh`, `tools/vm/refline-backup.sh`, `tools/vm/restore-dump.sh`, `tools/vm/table-counts.sql`, `tests/vm-scripts.sh`
- Modify: `.github/workflows/ci.yml`

**Interfaces:**
- Consumes: Task 3 services and variables.
- Produces, all run in the stack directory, which holds `compose.vm.yaml`, `.env`, `backup.env` and `release.env`:
  - `deploy.sh <40-character commit>` and `deploy.sh --undo`
  - `refline-backup.sh`
  - `restore-dump.sh <file.dump>`
  - `release.env`: `REFLINE_COMMIT` and `REFLINE_PREVIOUS_COMMIT`
  - `backup.env`: `AGE_RECIPIENT`, `BACKUP_REMOTE` (rclone path), `RCLONE_CONFIG_*`, optional `KUMA_PUSH_URL`

All scripts use `set -euo pipefail` and `umask 077`, call Compose with `--env-file .env --env-file release.env`, and never print settings.

- [x] **Step 1: Write `tests/vm-scripts.sh`.** It runs the scripts in a temporary directory with fake `docker`, `age`, `rclone` and `curl` on `PATH` that log their calls. Cases:

| Test | Assertion |
| --- | --- |
| `deploy_order` | pull, backup, `migrate up`, API, ready check, frontend, public check, in that order. `release.env` then holds both commits |
| `deploy_bad_commit` | A short hash or `latest` exits 2 before any Docker call |
| `deploy_backup_fails` | No migration and no container change. `release.env` is unchanged |
| `deploy_empty_database` | Without the table `goose_db_version`, the backup is skipped with a message |
| `deploy_api_not_ready` | Exit 1, frontend untouched, output contains `deploy.sh --undo` |
| `deploy_locked` | A second run exits 1 while the first holds the lock |
| `undo_order` | Frontend before API, no migration, commits swapped, and a reminder to read the undo notes in PLANS |
| `backup_ok` | Upload name matches `refline-<UTC yyyymmddThhmmssZ>-<commit>.dump.age`, and the push URL is called afterwards |
| `backup_bad_dump` | A failed `pg_dump` or `pg_restore --list` gives no upload, no push and exit 1 |
| `backup_no_plaintext` | No `.dump` file is left after success, failure or `TERM` |
| `restore_not_empty` | Refused when `public` has a table, and `pg_restore` is not called |

- [x] **Step 2: Run it.** `bash tests/vm-scripts.sh`. Expected: FAIL, scripts not found.
- [x] **Step 3: Implement `refline-backup.sh`.** `pg_dump --format=custom --schema=public --no-owner --no-privileges` through `docker compose exec -T postgres`, check with `pg_restore --list`, encrypt with `age -r`, `rclone copyto`, then compare the remote size. Remove the temporary directory in a trap. The storage expires old files, not the script.
- [x] **Step 4: Implement `deploy.sh`.** Wait up to 60 seconds for `http://127.0.0.1:$REFLINE_API_PORT/api/v1/health/ready`, then check `$APP_ORIGIN/api/v1/health/ready` for up to 60 seconds. If the stack is not public yet, `DEPLOY_SKIP_PUBLIC_CHECK=1` checks the frontend port instead. Lock with `flock`.
- [x] **Step 5: Implement `restore-dump.sh`.** Start only `postgres`. Run `DROP SCHEMA public RESTRICT`, which fails if anything is in it, because the dump creates the schema itself. Then `pg_restore --exit-on-error --single-transaction --no-owner --no-privileges`. If the restore fails, recreate the empty schema.
- [x] **Step 6: Write `table-counts.sql`.** Its output must be identical for equal databases:

```sql
SELECT table_name, (xpath('/row/c/text()', query_to_xml(format('SELECT count(*) AS c FROM %I.%I', table_schema, table_name), false, true, '')))[1]::text AS row_count
FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY table_name;
SELECT conrelid::regclass::text AS table_name, conname, pg_get_constraintdef(oid) FROM pg_constraint WHERE connamespace = 'public'::regnamespace ORDER BY 1, 2;
SELECT indexname, indexdef FROM pg_indexes WHERE schemaname = 'public' ORDER BY 1;
SELECT max(version_id) AS migration FROM goose_db_version WHERE is_applied;
```

- [x] **Step 7: Verify.** `bash tests/vm-scripts.sh` and `bash -n` on each script. Expected: PASS. Add the test to CI after `vm-compose.ps1`.
- [x] **Step 8: Test with real PostgreSQL.** In a disposable local Compose project: migrate, add synthetic rows, back up to a local rclone path with a throwaway age key, decrypt, restore into a second project and compare `table-counts.sql`. Expected: no difference. Remove only these two projects and their volumes.

### Task 5: Images and operating guide

**Files:**
- Modify: `.github/workflows/ci.yml`
- Create: `docs/VM_DEPLOYMENT.md`

**Interfaces:**
- Produces: public images `refline-api` and `refline-frontend`, tagged with the full commit.

- [x] **Step 1: Add job `images`.** `needs: foundation`, only for a push to `refs/heads/main`, with `contents: read` and `packages: write` on this job alone. Use plain `docker` commands and no new action. Log in with `GITHUB_TOKEN` through `--password-stdin`. Build the frontend with `--target production`. Add the label `org.opencontainers.image.source`.
- [x] **Step 2: Refuse files that do not belong in an image.** Before the push, list the files of both images and fail on `.env`, `.env.*`, `*.pem` or `*.key` under `/app`, or anything besides `/api` and the CA file in the API image. Ignore `node_modules`. Docker adds its own `/dev`, `/proc`, `/sys` and `/etc` entries to a container, so allow those.
- [x] **Step 3: Verify locally.** Build both images, run the check from Step 2 and start the stack from `compose.vm.yaml` with synthetic secrets and an HTTP origin. Expected: both health URLs return 200. After `docker compose restart`, the migration did not run again.
- [x] **Step 4: Write `docs/VM_DEPLOYMENT.md`.** Short sections: layout of `~/apps/refline`, release, undo, backup, restore drill every three months, rotate a secret, and update PostgreSQL. Link to the design for reasons.
- [x] **Step 5: Run all quality gates,** `tests/foundation-smoke.ps1` and `tests/domain-e2e.ps1`. Report anything that cannot run.

**Stop here.** Tasks 1 to 5 reach `main` only on the owner's instruction, after the review of Task 1. A push to `main` also deploys to Vercel. Vercel already has its key, so its behavior does not change.

---

### Task 6: Prepare the VM and rehearse with an empty database

Needs approval for: packages and directories on the VM, a temporary tunnel route, a test GitHub App, a storage bucket and a restart of the VM and its host.

- [ ] **Step 1: Pass the gates.** The owner confirms, without sending any value:
  - copies of `TOKEN_ENCRYPTION_KEY` and `SESSION_SECRET` exist. If not, stop and plan a reset
  - the migration version in Neon: `SELECT max(version_id) FROM goose_db_version WHERE is_applied;`. Expected: `20`. If lower, fix production first
  - the storage and its price are acceptable
- [ ] **Step 2: Prepare.** The owner installs `age` and `rclone` with `sudo`, and creates the age key pair on their own computer. Only the public key goes to the VM. After the first image build, the owner makes both GHCR packages public.
- [ ] **Step 3: Create `~/apps/refline-rehearsal`** (0700) with the released files. The owner fills in `.env` (0600) with test values, `REFLINE_PROJECT=refline-rehearsal` and ports 3201 and 8201.
- [ ] **Step 4: Add the routes** for `refline-rehearsal.thirawat.dev`. First, path `^/api/v1/webhooks/github$` to `http://127.0.0.1:8201`. Second, everything else to `http://127.0.0.1:3201`.
- [ ] **Step 5: Deploy and check.**

| Check | Expected |
| --- | --- |
| `docker port` for PostgreSQL | Empty |
| Ports 3201 and 8201 from another device in the LAN | Refused |
| Sign-in, board, branch creation in a test repository | Work |
| Signed webhook from the test App; unsigned `POST` to the same path | Accepted; refused |
| Any other API path on the webhook route, for example `/api/v1/webhooks/github/x` | 404 from the frontend |
| 11 sign-in starts in one minute, each with a different forged `CF-Connecting-IP` | The 11th is refused |
| A sign-in start from another network in the same minute | Works |
| `docker stats` under use | Below the limits, otherwise adjust them |

- [ ] **Step 6: Release and undo once.** Deploy a second commit without a migration, then `deploy.sh --undo`. Expected: the site works after each.
- [ ] **Step 7: Restart the VM, then its host,** at a time that suits the other services. Expected: all stacks return without manual work, and Refline has the same commit.

### Task 7: Rehearse with real data, application off

Needs approval for: reading production data from Neon, and a temporary Neon branch.

- [ ] **Step 1: Create `~/apps/refline`** (0700). The owner fills in `.env` with production values and a new `LOGIN_PROXY_HMAC_KEY` and database password. The owner also writes `neon.env` (0600) with `PGHOST` (direct, not `-pooler`), `PGUSER`, `PGPASSWORD`, `PGDATABASE`, `PGSSLMODE=verify-full` and `PGSSLROOTCERT=system`.
- [ ] **Step 2: Dump Neon.** Note the time it takes.

```bash
docker run --rm --env-file neon.env -v /etc/ssl/certs:/etc/ssl/certs:ro postgres:18.7 \
  pg_dump --format=custom --schema=public --no-owner --no-privileges > neon.dump
```

- [ ] **Step 3: Restore** in a separate directory with `REFLINE_PROJECT=refline-restore`. Run `table-counts.sql` on both sides and compare. Rows can differ only in tables that production changed since the dump. Constraints, indexes and the version must match.
- [ ] **Step 4: Check the key.** `docker compose run --rm --no-deps api check token-key`. Expected: `token key: ok`. Do not start `api` or `frontend` in this project.
- [ ] **Step 5: Test the write stop on a temporary Neon branch,** with the SQL from Task 8, Step 2. Expected: a write through the pooled URL fails, `pg_dump` still works, and the reset makes it writable again.
- [ ] **Step 6: Test the off-site backup.** Back up this copy, download it on the owner's computer, decrypt it and restore it.
- [ ] **Step 7: Clean up.** Remove the `refline-restore` and `refline-rehearsal` projects with their volumes, the dump files, the temporary routes, the Neon branch and the test App. Name each one to the owner before deleting it.
- [ ] **Step 8: Report** the measured downtime and all results. The owner decides on the date.

### Task 8: Cut over

Needs explicit approval on the day. Expect every step to be done by, or together with, the owner.

- [ ] **Step 1: Prepare.** Disconnect both Vercel projects from Git. Remove or disable the Cloudflare Access application `refline`. Confirm that no cache rule covers `/api/*`. Note the current DNS record and webhook URL. Confirm that the commit to deploy is the one on Vercel and that its images exist.
- [ ] **Step 2: Stop writes in Neon** (direct URL). Replace `<db>` with the database name.

```sql
ALTER DATABASE <db> SET default_transaction_read_only = on;
-- Repeat until this returns 0, so that a GitHub token refresh in progress can finish.
SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid() AND xact_start IS NOT NULL;
SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid();
```

  Then, through the **pooled** URL: `CREATE TABLE cutover_probe (id int);`. Expected: `cannot execute CREATE TABLE in a read-only transaction`. If it succeeds, drop the table, undo with `ALTER DATABASE <db> RESET default_transaction_read_only;` and stop.
- [ ] **Step 3: Dump, restore, compare.** As in Task 7, into `refline-prod`. Expected: `table-counts.sql` has no difference, and `check token-key` returns ok. Otherwise undo Step 2 and stop.
- [ ] **Step 4: Start.** `DEPLOY_SKIP_PUBLIC_CHECK=1 ./deploy.sh <commit>`. This also makes the first off-site backup. From here, assume that the VM has accepted writes.
- [ ] **Step 5: Switch traffic.** Replace the DNS record of `refline.thirawat.dev` with the two tunnel routes, webhook first, to ports 8200 and 3200. Set the webhook URL of the GitHub App to `https://refline.thirawat.dev/api/v1/webhooks/github`.
- [ ] **Step 6: Check.** Public health, an existing session, a new sign-in, a board, a webhook with status 2xx in the App's delivery list, one branch in a test repository, and one AI name.
- [ ] **Step 7: Redeliver** the webhooks that failed during the downtime.
- [ ] **Step 8: Schedule and watch.** Add `refline-backup.sh` to cron at 03:30. In the monitor, add the public health check, a push monitor with a 26-hour limit and an alert below 20% free disk. Add the external check. Stop the frontend for a moment to prove that an alert arrives.

**Rollback:** follow the table in the [design](../specs/2026-12-28-vm-deployment-design.md#rollback). After Step 4 the database must first be copied back to Neon, with approval. Neon becomes writable only when the VM stack is stopped.

### Task 9: Finish

- [ ] **Step 1: Watch for 7 days.** Check memory, disk, the daily backup and the alerts. Release no migration in this time.
- [ ] **Step 2: Go through the acceptance list** in the design and record the evidence.
- [ ] **Step 3: Update** `docs/ARCHITECTURE.md`, `docs/CLOUD_DEPLOYMENT.md`, `docs/SECURITY.md`, `docs/PLANS.md`, `TODO.md`, `README.md` and the stack table in `AGENTS.md`.
- [ ] **Step 4: Ask the owner** whether to keep or delete the Vercel projects, the Neon project and the old Windows tunnel. Delete `neon.env` when Neon is no longer the rollback.
