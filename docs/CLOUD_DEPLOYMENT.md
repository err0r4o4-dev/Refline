
# Cloud deployment setup

Status — `refline.thirawat.dev` moved to Vercel and Neon on 2026-12-21. The gates below were not all completed, and [TODO](../TODO.md#cloud-migration-tracking) lists the open ones. A later move to a VM is prepared in [VM deployment](VM_DEPLOYMENT.md).

A push to `main` deploys both projects. Migrations never run automatically: apply them with the direct URL before the API that needs them. See the [release state](PLANS.md#release-state-2027-01-02).

## Architecture

Two Vercel projects use the same repository. The names below are the proposal, and the live projects have other names.

| Project | Root | Preset |
| --- | --- | --- |
| refline-frontend | frontend | Next.js |
| refline-backend | backend | Go |

The Go preset detects the existing cmd/api/main.go and PORT. Go 1.27.5 is declared in go.mod. The frontend keeps its existing server-side API forwarding, and browsers use the frontend origin. The backend webhook path is /api/v1/webhooks/github and requires valid GitHub signatures. Vercel Go is a beta runtime, so a local Linux build is only one acceptance step.

## Workers AI account

1. Sign in to Cloudflare and open Workers AI in the intended account.
2. Confirm Workers Free in billing and subscriptions. Do not upgrade or attach a payment method for this setup.
3. Select Use REST API and Create a Workers AI API Token. Restrict the account resource to Refline's account and use Workers AI Read and Edit permissions.
4. Copy the account ID and save the token directly in the backend environment or a credential store. Do not paste it into chat, source control, or shell arguments.
5. Check Models and Usage in that account. The free allowance is 10,000 neurons each UTC day. Verify the account has no paid subscriptions before live requests.
6. Test synthetic Thai and English task titles with the three requested model IDs if available. Record valid branch-name rate, latency, token/Neuron consumption, response format and failures. Select the smallest reliable available model; keep AI disabled until this test and the provider data policy/license review pass.

Official model pages for llama-3.1-8b-instruct-fp8-fast and qwen3-30b-a3b-fp8 currently redirect to the unavailable catalog despite pricing entries. llama-3.3-70b-instruct-fp8-fast has a public model page and is a provisional smoke-test candidate. Model availability in the intended account and actual inference usage remain unverified.

After confirming the account and model, load the backend AI variables through your local credential store. From backend, explicitly set REFLINE_AI_LIVE_SMOKE=true in the process environment and run go test -tags=live ./internal/ai -run "^TestLiveBranchNaming$" -count=1 -v. Unset the opt-in afterwards. This runs at most two synthetic requests for the configured model, stops on first failure and prints locale, latency and provider-reported token counts when available. When the response includes token usage, the test reports input, output and total tokens without logging prompt or response content. It does not exercise application quota accounting. Compare the account dashboard usage before and after; repeat separately for local 9Router or another confirmed available model within the approved free budget.

## Backend variables

| Variable | Local | Hosted |
| --- | --- | --- |
| APP_ORIGIN | http://localhost:3100 | https://refline.thirawat.dev (production) |
| DATABASE_URL | Local PostgreSQL | Neon pooled URL with verified TLS and pool_max_conns=3 |
| DATABASE_MIGRATION_URL | Optional local direct URL | Direct URL supplied only to the migration command |
| AI_BASE_URL | http://localhost:20128/v1 (host process); host.docker.internal inside Docker | https://api.cloudflare.com/client/v4/accounts/<ACCOUNT_ID>/ai/v1 |
| AI_API_KEY | Local gateway credential | Account-scoped Workers AI token |
| AI_MODEL | Existing local model | Verified model ID from the approved candidates |
| AI_TIMEOUT | Existing duration | Start with 5s, tune within 10s |
| AI_DAILY_LIMIT | Existing workspace budget | Start with 5 requests per workspace/day |
| AI_GLOBAL_DAILY_LIMIT | Optional | Required, start with 10 and maximum 20 requests/day |
| AI_CLOUDFLARE_FREE_PLAN_CONFIRMED | Empty | Set true only after confirming Workers Free and no automatic billing |
| LOGIN_PROXY_HMAC_KEY | Empty | Same random 32-byte key encoded as 64 hex characters in both projects, separate key per environment |
| REFLINE_DEPLOYMENT_MODE | local for HTTP development; Compose defaults self-hosted | vercel in both projects |

Keep existing GitHub App, OAuth and session variables in the backend environment. Use a separate test App, encryption key, session secret and database for staging. Do not share production credentials with Preview deployments. Set frontend APP_ORIGIN to that environment's public origin, and API_INTERNAL_URL to the corresponding HTTPS backend origin. Neither is a NEXT_PUBLIC secret.

Hosted AI receives bounded task title, type, task number and naming template. Descriptions are omitted for Cloudflare data minimization; local 9Router continues to receive the bounded description. AI reservations count every attempted request including failures. For a configured global limit, PostgreSQL serializes reservations across instances with a transaction advisory lock. The shared limit is a request ceiling, not measured neurons. Five requests per user in a rolling minute, two recent reserved or uncertain requests globally and one recent reserved or uncertain request per task are enforced. After two minutes, an interrupted reservation is eligible for reconciliation to unknown and retains daily usage. The recovery window cannot establish that an uncertain remote request has stopped. Provider timeouts are bounded at 10 seconds; no automatic retry or paid fallback occurs. HTTP 429 permits manual entry and persists the provider Retry-After cooldown across instances, using one minute when there is no usable header. Cloudflare Free plan remains the billing boundary.

## Neon and migration

Choose PostgreSQL 18 (existing migrations use uuid_extract_version). Confirm Neon Free plan and database region. Select pooled connectivity for runtime, direct connectivity for Goose session locks and backups. Keep SSL enabled and credentials in a secure store.

Run migration from an authorized migration environment with direct and runtime URLs supplied as environment variables. Use the existing Go command:

    go run ./cmd/api migrate up

Remote migrations require an explicitly configured direct URL. The Go migration command rejects an implicit remote migration URL and a standard Neon pooler hostname; verify the actual direct endpoint when using any custom DNS alias. No boot-time migration is added to the API. Verify full migrations up/down/up only against disposable databases. Neon transaction pooling supports protocol-level prepared statements; Goose session locks require direct connectivity. Confirm pooling, transactions, constraints, session persistence and concurrent reservation behavior. Limit instance pool size initially to three and tune after connection/compute measurements.

Before production migration, take an encrypted backup of the original PostgreSQL via pg_dump using a direct connection. Restore to an isolated PostgreSQL 18 target with pg_restore, compare row counts and invariants, and test OAuth/session behavior. Preserve the encryption key needed for existing GitHub tokens securely. Stop writes during cutover, repeat final sync, verify and switch traffic only with approval.

## Serverless request controls

Migration 00011 adds minute-window request counters and AI cooldown metadata. Hosted OAuth starts are limited to ten requests per signed client identity per minute, branch creation to 30 per authenticated actor and invitation creation to ten per authenticated actor. Local OAuth preserves the original process-local cap. A new counter bucket triggers cleanup of counters older than one hour. Fixed windows can permit twice the limit across a minute boundary. Other process-local request limits and webhook memory slots remain per instance.

Set REFLINE_DEPLOYMENT_MODE=vercel in both projects and enable Vercel system environment variables (VERCEL=1). Hosted mode fails when the system identity or HMAC key is missing. HTTPS application origins require an explicit deployment mode, so they cannot silently use local defaults. Use self-hosted only for the existing Docker deployment. Self-hosted mode with an HTTPS origin also requires LOGIN_PROXY_HMAC_KEY and trusts only the CF-Connecting-IP address, see [Security](SECURITY.md#hosted-ai-and-request-limits). Generate a random 32-byte HMAC key in a credential store and install its 64-character hex representation as LOGIN_PROXY_HMAC_KEY in both server environments. Never use a NEXT_PUBLIC variable or reuse a staging key in production. The frontend trusts the Vercel-overwritten x-vercel-forwarded-for address, sends a keyed pseudonym and a timestamped HMAC assertion to Go, and Go rejects missing, forged and expired assertions. Raw IP addresses are not stored in the rate-limit table. Only OAuth start requires this internal assertion; callbacks and signed GitHub webhooks retain their original paths and checks. Use DNS-only Cloudflare records for the Vercel frontend when cutover is approved, or verify that an upstream proxy does not collapse user addresses before public use.

## CI after a merge

A merged task moves to Done without an open board only if the backend can read CI by itself. This needs three settings, and each change needs explicit approval:

1. In the GitHub App, subscribe to `Pull request`, `Check suite` and `Status` events. The App needs read access to Pull requests, Checks and Commit statuses.
2. In the GitHub App, generate a private key. Store it as `GITHUB_APP_PRIVATE_KEY` in the backend project only, marked as sensitive, together with `GITHUB_APP_ID`. Never paste the key in chat, a file in the repository or a command line. Delete the downloaded file afterwards.
3. Redeploy the backend. The start log says if CI after a merge is read by webhook or only by an open board.

Also subscribe to `Push`, which moves a finished task back when its merged branch gets new commits. It needs no key. Without it, only an open page finds such commits. Release migration 00028 before the backend, and the backend before the frontend.

Both variables are optional. Without the key, Refline uses only the open board. To replace the key, generate a second one, update the variable, redeploy, confirm the start log and then delete the old key in GitHub. If a key may have leaked, delete it in GitHub first.

Release migration 00016 first, then the backend and the frontend directly after each other. An older frontend has no Merged column and hides such tasks. To undo, turn `merged` tasks into `in_progress` before the older frontend returns. This changes data and needs approval.

## Deployment and rollback gates

- Verify Hobby eligibility for personal or non-commercial use, Neon Free eligibility, quotas, billing settings and anticipated workload. No automatic upgrades.
- Build both projects locally and on approved staging; test OAuth, session persistence, logout, repository authorization, webhook deliveries and retries, manual naming and AI.
- Keep preview project credentials isolated. Ensure the GitHub webhook reaches the backend directly and signed requests are accepted; verify deployment protection configuration before registering the endpoint.
- Review remaining process-local request limits, verify the Vercel client header and HMAC trust boundary on staging, and test cold starts and recovery after interrupted GitHub operations. Existing durable records are a foundation; hosted multi-instance and restart recovery remain release gates.
- Obtain independent review of quota, auth and security changes before public beta.
- Confirm current DNS and certificate configuration. Change production domain and GitHub App callback/webhook settings only after explicit approval.
- Revert traffic to the interim deployment or last verified version if smoke tests fail. For a data cutover, reconcile new writes before any rollback; prevent split-brain writes. Restore a verified backup only with explicit authorization.

## Free-tier and data policy notes

Vercel Hobby currently includes 1 million function invocations, 4 active CPU hours and 360 GB-hours of memory per month. Usage can pause after limits are reached, and Go runtime is beta. Hosted functions accept up to 4.5 MB request bodies by default, below the existing local webhook limit of 5 MiB. Verify supported GitHub event sizes and failed-delivery recovery.

Neon Free currently includes 100 CU-hours per project per month, 1 GB Postgres storage per project and 5 GB public transfer per month. Compute suspends after five minutes idle, and resource exhaustion can suspend database access or block writes. Back up before quotas are exhausted.

Refline does not count Vercel or Neon usage. A request that Refline answers with 429 still counts as a function call. Check both usage pages regularly.

Cloudflare describes standard stateless Workers AI inference as zero-retention and excludes customer input from training, with operational metadata and specified safety/legal exceptions. Do not enable AI Gateway logging, caching or storage. Review applicable Llama 3.3 license and acceptable-use terms, including attribution requirements for products containing Llama Materials, before selecting the public production model. Confirm the user-facing privacy notice and avoid sending private code, credentials or personal information.

## Official references

- https://developers.cloudflare.com/workers-ai/get-started/rest-api/
- https://developers.cloudflare.com/workers-ai/configuration/open-ai-compatibility/
- https://developers.cloudflare.com/workers-ai/platform/pricing/
- https://developers.cloudflare.com/workers-ai/models/
- https://vercel.com/docs/functions/runtimes/go
- https://vercel.com/docs/plans/hobby
- https://neon.com/docs/introduction/plans

- https://developers.cloudflare.com/workers-ai/platform/data-usage/
- https://github.com/meta-llama/llama-models/blob/main/models/llama3_3/LICENSE
- https://vercel.com/legal/terms
- https://vercel.com/docs/functions/limitations
- https://neon.com/docs/connect/connection-pooling
- https://vercel.com/docs/headers/request-headers
