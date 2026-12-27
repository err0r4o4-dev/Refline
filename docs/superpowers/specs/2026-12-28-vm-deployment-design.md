# Move production to the VM

Date: 2026-12-28. Status: proposed, waiting for approval. Nothing in this document has been built or changed yet.

Items marked **(proposed)** were chosen by the author and not discussed with the owner.

## Intent

Run all of Refline (frontend, API and PostgreSQL) on the owner's VM, in place of Vercel and Neon. The owner asked for the move and did not give a specific reason. The owner confirmed that the machine runs 24 hours a day, and accepts that Refline is down when that machine or its internet connection has a problem.

## Goals

- `https://refline.thirawat.dev` is served from the VM with the existing data.
- PostgreSQL is not published on any host port and is never reachable from outside the VM.
- Existing sessions, GitHub authorizations and notification settings keep working.
- A release or a failed cutover can be undone with written steps.
- One encrypted copy of the database exists outside the VM and its host.

## Non-goals

- High availability, a second server or automatic failover.
- Automatic deployment to the VM.
- Changes to product features, the API contract or the database schema.
- Changes to the other services on the VM.

Losing data, two databases accepting writes at the same time, or breaking another service on the VM is a failure of this design.

## What exists today

### Production

- Two Vercel projects in Singapore serve the frontend and the API. Neon holds the database (PostgreSQL 18).
- `refline.thirawat.dev` is a DNS-only record that points to Vercel. The GitHub App sends webhooks to `refline-staging-api.vercel.app`.
- A push to `main` deploys to Vercel. Migrations are not automatic.
- `origin/main` (`f49f9c2`) contains migrations up to 00020. Which migrations Neon has applied was not checked.
- The GitHub repository is public.

### VM

A Linux VM with Docker and Compose has enough memory and disk for the stack. It already runs other services and a `cloudflared` container, whose routes are managed in the Cloudflare dashboard. A shared backup script on it does not encrypt its copies. The inspected details are kept outside this public repository.

## Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| A. Everything on the VM, behind the existing Cloudflare Tunnel | No inbound web port, and the project has run behind a tunnel before. Depends on Cloudflare | **Chosen** |
| B. Everything on the VM, behind Caddy on ports 80 and 443 | No tunnel. Needs a public address, open ports and certificate care on a machine behind a private network | Not chosen |
| C. Only PostgreSQL on the VM, app stays on Vercel | Smallest change. The database must accept connections from the internet, because Vercel Hobby has no fixed outgoing address | Rejected, breaks the rule to keep PostgreSQL private |

## Architecture

```text
Browser / GitHub webhook
        | HTTPS
  Cloudflare (DNS, TLS)
        | tunnel, outgoing connection from the VM
+-------v------------------- VM ---------------------------+
| cloudflared (existing)                                   |
|   1. /api/v1/webhooks/github -> 127.0.0.1:8200 (api)     |
|   2. everything else         -> 127.0.0.1:3200 (frontend)|
|                                                          |
| Compose project "refline-prod"                           |
|   frontend -> api -> postgres (no host port)             |
|                                                          |
| refline-backup.sh -> encrypted file -> off-site storage  |
+----------------------------------------------------------+
```

- The webhook route must come first and match only that path. The frontend proxy refuses the webhook on purpose, because GitHub calls the API directly.
- No other API path is public. Browsers reach the API through the frontend, as today.
- Both host ports bind to `127.0.0.1`.
- Outgoing access stays open for the API: GitHub, Workers AI and notification hosts.

## Compose stack

Add `compose.vm.yaml` as a complete file, not an override. `compose.yaml` publishes a PostgreSQL port and builds from source, and neither belongs on the VM.

| Service | Image | Host port | Memory limit (proposed) |
| --- | --- | --- | --- |
| `postgres` | `postgres:18.7` | none | 1 GB |
| `migrate` | API image, run by hand with `migrate up` | none | 256 MB |
| `api` | `ghcr.io/err0r4o4-dev/refline-api:<commit>` | `127.0.0.1:8200` | 512 MB |
| `frontend` | `ghcr.io/err0r4o4-dev/refline-frontend:<commit>` | `127.0.0.1:3200` | 1 GB |

- `postgres` and `api` share an internal data network. `api` and `frontend` share a second network. The frontend cannot reach PostgreSQL.
- Use a separate volume, `refline-prod_postgres-data`, mounted at `/var/lib/postgresql`.
- Long-running services use `restart: unless-stopped` and rotated logs (10 MB, 3 files).
- `migrate` is behind a Compose profile, so a restart or a reboot never changes the schema.
- The API image has no shell. Check it from the VM with `/api/v1/health/ready` instead of a container health check.
- The limits are estimates. Measure memory in the rehearsal and adjust them.

## Configuration and secrets

The stack lives in `~/apps/refline` with mode `0700`. The environment file has mode `0600` and is never committed. The owner enters all secret values. This directory is outside the shared backup, so the secrets are not copied unencrypted. The owner keeps a copy in a password manager.

| Variable | On the VM |
| --- | --- |
| `REFLINE_DEPLOYMENT_MODE` | `self-hosted` |
| `APP_ORIGIN`, `GITHUB_CALLBACK_URL` | Same as production |
| `DATABASE_URL` | Internal `postgres` host, new password |
| `TOKEN_ENCRYPTION_KEY`, `SESSION_SECRET` | Same values as production |
| `GITHUB_*` | Same values as production |
| `AI_*` | Same values as production, including the Workers AI limits |
| `LOGIN_PROXY_HMAC_KEY` | New value, shared by the frontend and the API |

**Gate:** Vercel does not show the value of a variable marked Sensitive. Before any other work, the owner confirms that a copy of `TOKEN_ENCRYPTION_KEY` and `SESSION_SECRET` exists. Without the first, stored GitHub tokens and notification URLs cannot be read. Without the second, existing sessions may stop working. If a value is lost, stop and decide on a reset before continuing.

## Code change: login limit per client

Today the limit per client works only on Vercel. In `self-hosted` mode all visitors share one limit in memory, so one person can block sign-in for everyone.

- Allow `LOGIN_PROXY_HMAC_KEY` in `self-hosted` mode, in the frontend and in the API.
- Require it when the mode is `self-hosted` and `APP_ORIGIN` uses HTTPS. A local HTTP setup keeps working without it.
- In this mode, the frontend reads the address from `CF-Connecting-IP`. In `vercel` mode it still reads only `x-vercel-forwarded-for`. It never falls back from one to the other.
- The signature, its 30-second validity and the limit of 10 starts a minute stay the same. The API keeps rejecting unsigned starts when a key is set.
- A missing or malformed address refuses the sign-in start, as on Vercel.

`CF-Connecting-IP` is trustworthy only because Cloudflare is the sole outside path to the frontend. The `127.0.0.1` binding is therefore a security requirement. Processes on the VM itself are trusted.

Write the tests first: each mode with the right header, with the other platform's header, with a forged signature header, and with a missing key. This changes an authentication control, so it needs an independent review before release.

## Build and release

1. After the existing checks pass on `main`, a GitHub-hosted job builds both images and pushes them to GHCR, tagged with the full commit. Only this job gets `packages: write`.
2. On the VM, the owner runs `deploy.sh <commit>`. The script:
   1. pulls both images
   2. makes a backup and stops if it fails
   3. runs `migrate up`
   4. replaces the API and waits for it to be ready
   5. replaces the frontend and checks the public URL
3. The script records the previous commit. To undo a release, deploy that commit, frontend first. If the release had a migration, follow its undo notes in [PLANS](../../PLANS.md) first.

Do not register a self-hosted GitHub runner for this repository. It is public, so a pull request from a fork could run code on the VM, where the runner's user controls Docker. Images are public too, and must never contain a secret.

## Backup and restore

- Add `refline-backup.sh` instead of changing the shared backup script. It runs daily at 03:30 **(proposed)** and before each release.
- It makes a `pg_dump` in custom format, encrypts it with an `age` public key and uploads it. The private key stays with the owner, never on the VM.
- Storage: a private Cloudflare R2 bucket **(proposed)**. The owner checks the price and payment terms first. Any other storage outside the VM host works too.
- The storage expires files after 14 days **(proposed)**. The VM's credential covers only this bucket.
- A failed backup exits with an error and alerts through a push monitor.
- Up to about 24 hours of data can be lost if the VM and its host are both lost.
- The shared backup script will also dump this database without encryption. GitHub tokens in it stay encrypted by the application, but names and task content are readable. This design does not change that script.

Restore a downloaded backup into a disposable database before the cutover, and again every three months **(proposed)**.

## Monitoring

- The existing monitor on the VM checks the public health URL. It cannot report that the VM itself is down.
- An external uptime service therefore checks the same URL every 5 minutes **(proposed)**. The owner chooses the service.
- Alert when less than 20% of the VM disk is free **(proposed)**.

## Rehearsal

1. Compare the applied migrations in Neon with 00020. If they differ, resolve that on the current production first.
2. Start the stack with an **empty** database on a temporary hostname, with a separate test GitHub App and its own secrets. Check sign-in, webhooks and branch creation in a test repository.
3. Restore a Neon dump into a separate disposable database. Compare row counts for every table, constraints and the migration version. Record how long it takes.
4. Check that `TOKEN_ENCRYPTION_KEY` decrypts a stored value from that copy. The check prints only success or failure and does not contact GitHub.
5. Delete the copy and remove the temporary hostname.

**Never start the application on a copy of production data while production is running.** The application renews GitHub tokens, and GitHub replaces the refresh token each time. The copy would invalidate the tokens that production holds. It could also send notifications twice.

## Cutover

Prepare first:

- Disconnect both Vercel projects from Git, so a push to `main` cannot change the version kept for rollback.
- Check the Cloudflare Access application `refline` from the earlier self-hosted site. It applies again once the DNS record is proxied, and would block visitors and GitHub webhooks. Remove or disable it.
- Confirm that Cloudflare does not cache `/api/*`.

Then:

1. Announce the downtime.
2. Make the Neon database read-only for new sessions, end the existing sessions and confirm that a write fails.
3. Dump the `public` schema through the direct Neon URL with PostgreSQL 18 tools, without owners and privileges. Restore it into the empty production database on the VM.
4. Compare row counts and the migration version with Neon.
5. Start the API and the frontend, and check them on the VM.
6. Add the two tunnel routes and point `refline.thirawat.dev` to the tunnel, proxied.
7. Change the GitHub App webhook URL to `https://refline.thirawat.dev/api/v1/webhooks/github`.
8. Check an existing session, a new sign-in, a board, a signed webhook and one branch in a test repository.
9. Redeliver the webhooks that failed during the downtime from the GitHub App page.

The callback URL does not change. The rehearsal gives the expected downtime.

## Rollback

| Situation | Steps |
| --- | --- |
| The VM has not accepted a write | Stop the VM stack. Restore the DNS record and webhook URL, then make Neon writable |
| The VM has accepted writes | Stop the VM stack first. Copy its database back to Neon, compare it, then make Neon writable and restore DNS and the webhook URL. Replacing the Neon data needs the owner's approval |

A page view can already count as a write, because sessions record activity. After step 6 of the cutover, assume the second row. Skipping the copy would lose changes, and users whose GitHub token was renewed on the VM would have to sign in again.

Keep Vercel and Neon for 7 days **(proposed)**, with Neon read-only. Do not release a new migration in that time. Deleting them later needs separate approval.

## Risks

| Risk | Handling |
| --- | --- |
| The host restarts, sleeps or loses its connection | Accepted. Test that the VM and stack return by themselves after a host restart |
| Another service uses up memory or disk | Memory limits, log rotation and the disk alert |
| Another service on the VM is compromised | Separate networks, volume and credentials. Root and Docker access are still shared, so this is only partial protection |
| Cloudflare is unavailable | Accepted |
| Security updates are missed | Keep Ubuntu's automatic updates on. Update the pinned PostgreSQL image by hand |

## Acceptance

- [ ] PostgreSQL has no published host port and is not reachable from the LAN or the internet. Ports 3200 and 8200 are reachable only on the VM itself.
- [ ] Row counts and the migration version match Neon after the cutover restore.
- [ ] An existing session, a new sign-in and a signed webhook work. An unsigned webhook is refused.
- [ ] The sign-in limit applies per client, and forged address headers from outside do not change the client.
- [ ] A release and its undo were both performed.
- [ ] An off-site backup was downloaded, decrypted and restored.
- [ ] The site returns without manual work after a restart of the VM and of its host.
- [ ] An alert arrives when the site is stopped.
- [ ] The other services on the VM work as before.
- [ ] The project quality gates pass, and an independent review of the login change is complete.

## Order of work

1. Confirm the secret copies and the Neon migration version.
2. Change the login limit, with tests and review.
3. Add the Compose file, image build, deploy script and backup script.
4. Rehearse, including restore and restart tests.
5. Cut over.
6. After 7 stable days, decide on Vercel and Neon. Update [ARCHITECTURE](../../ARCHITECTURE.md), [CLOUD_DEPLOYMENT](../../CLOUD_DEPLOYMENT.md), [SECURITY](../../SECURITY.md) and the stack table in [AGENTS](../../../AGENTS.md).

Changes to the VM, Cloudflare, GitHub, Vercel or Neon each need the owner's approval when they are due.

## Left to the builder

Script details, exact Compose syntax, the form of the decryption check and the wording of configuration errors.
