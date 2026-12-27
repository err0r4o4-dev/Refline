# VM deployment

How to run Refline on the VM. The [design](superpowers/specs/2026-12-28-vm-deployment-design.md) explains the reasons, and the [plan](superpowers/plans/2026-12-28-vm-deployment.md) holds the cutover steps.

Three rules always apply:

- Never publish a PostgreSQL port, and keep the other ports on `127.0.0.1`. The login limit trusts an address header that only Cloudflare may set.
- Never start the API on a copy of production data while production runs. It would invalidate the GitHub tokens that production holds.
- Never commit `.env`, `backup.env` or `release.env`, and never paste their content anywhere.

## Layout

Everything is in `~/apps/refline`, mode `0700`.

| File | Content |
| --- | --- |
| `compose.vm.yaml` | The stack: `postgres`, `migrate`, `api` and `frontend` |
| `deploy.sh`, `refline-backup.sh`, `restore-dump.sh`, `table-counts.sql` | Copies from `tools/vm/` |
| `.env` | Settings and secrets, mode `0600`. Start from `tools/vm/env.sample` |
| `backup.env` | Backup settings, mode `0600` |
| `release.env` | The running commit, the previous one that worked, and whether the running one passed its checks. In production, only `deploy.sh` writes it |

Install or update the files from the commit that you release:

```bash
cd ~/apps/refline
commit=<40-character commit>
for file in compose.vm.yaml tools/vm/deploy.sh tools/vm/refline-backup.sh tools/vm/restore-dump.sh tools/vm/table-counts.sql; do
  curl --fail --silent --show-error --location --remote-name "https://raw.githubusercontent.com/err0r4o4-dev/Refline/$commit/$file" || break
done
chmod 700 ./*.sh
```

For other Compose commands, define this helper in the same directory. It passes both settings files.

```bash
compose() { docker compose -f compose.vm.yaml --env-file .env --env-file release.env "$@"; }
compose ps
compose logs --tail 100 api
```

Do not run `compose config`. It prints every secret.

## Release

1. Wait until CI on `main` has published the images of the commit.
2. Read the release notes of the change in [PLANS](PLANS.md).
3. Install the files of that commit, see [Layout](#layout). Otherwise a change to the stack or the scripts has no effect.
4. Run `./deploy.sh <40-character commit>`.

The script pulls the images, makes a backup, runs the migrations, replaces the API, waits until it is ready, replaces the frontend and checks the public URL. It stops at the first problem and says what was changed. Before the public address points to the VM, use `DEPLOY_SKIP_PUBLIC_CHECK=1 ./deploy.sh <commit>`.

If a step after the backup fails, fix the cause and run the same command again, release a corrected commit, or undo the release. The way back always leads to the last release that passed its checks.

Old images stay on the disk. List them with `docker image ls 'ghcr.io/err0r4o4-dev/*'` and remove those older than the previous release with `docker image rm`.

## Undo

1. If the release had a migration, read its undo notes in [PLANS](PLANS.md) first. The script never changes the schema.
2. Run `./deploy.sh --undo`. It returns to the previous commit, frontend first.

Running it a second time returns to the newer commit, if that one had worked. If the release also changed `compose.vm.yaml`, install the file of the previous commit before the undo.

## Backup

`refline-backup.sh` dumps the database, checks the dump, encrypts it with `age` and uploads it with `rclone`. `deploy.sh` runs it before each release. Cron runs it daily:

```text
30 3 * * * $HOME/apps/refline/refline-backup.sh >> $HOME/apps/refline/backup.log 2>&1
```

`backup.env` is a Bash file. Put each value in single quotes. Example for Cloudflare R2:

```bash
AGE_RECIPIENT='age1...'
BACKUP_REMOTE='r2:<bucket>'
RCLONE_CONFIG_R2_TYPE='s3'
RCLONE_CONFIG_R2_PROVIDER='Cloudflare'
RCLONE_CONFIG_R2_ENDPOINT='https://<account>.r2.cloudflarestorage.com'
RCLONE_CONFIG_R2_ACCESS_KEY_ID='...'
RCLONE_CONFIG_R2_SECRET_ACCESS_KEY='...'
RCLONE_CONFIG_R2_NO_CHECK_BUCKET='true'
KUMA_PUSH_URL='https://...'
```

- Only the public `age` key is on the VM. Without the private key, no backup can be read, so keep it in two safe places.
- Limit the storage credential to this bucket. Let the bucket expire files after 14 days.
- The push monitor raises the alert when no backup arrives.

## Restore drill

Do this every three months, and after a change to the backup. Use a separate project, and start only its database.

1. Create `~/apps/refline-restore`, mode `0700`, with the files from [Layout](#layout). Copy `.env` and set `REFLINE_PROJECT='refline-restore'`.
2. On your own computer, download a backup and decrypt it: `age -d -i <private key file> -o refline.dump <file>.dump.age`. Copy `refline.dump` to the new directory.
3. Run `./restore-dump.sh refline.dump`. It refuses a database that is not empty.
4. Use the commit in the backup's file name to check the encryption key. Expected: `token key: ok`. The command does not contact GitHub. Do not use `export` for the commit, because it would also apply to production in the same shell.

   ```bash
   echo 'REFLINE_COMMIT=<commit>' > release.env
   compose run --rm --no-deps api check token-key
   ```

5. Compare the contents with production. Tables that changed after the backup can differ.

   ```bash
   compose exec -T postgres psql -U refline -d refline < table-counts.sql
   ```

6. Check that `compose ps` names only `refline-restore` containers. Then run `compose --profile tools down -v`, which deletes this copy and its volume, and delete the directory with the unencrypted dump.

### Restore production after a loss

This is not the drill. Work in `~/apps/refline` with its own `.env`, and keep `REFLINE_PROJECT` as it is.

1. Make sure that no other copy of production is running.
2. Download and decrypt the backup as in step 2 of the drill.
3. Run `./restore-dump.sh refline.dump`. If it refuses, the database still holds data. Do not delete that data before you have a copy of it.
4. Run `./deploy.sh <commit>` with the commit in the backup's file name.
5. Delete the unencrypted dump. **Never run `down -v` here**, because it deletes the production database.

## Rotate a secret

Change the value in `.env`, then run `compose up -d --no-deps api frontend`. Keep a copy in the password manager.

| Secret | Effect |
| --- | --- |
| `LOGIN_PROXY_HMAC_KEY` | None. Both services must restart together |
| `SESSION_SECRET` | People stay signed in, but must reload open pages and repeat a sign-in that is in progress |
| `GITHUB_CLIENT_SECRET`, `GITHUB_WEBHOOK_SECRET`, `GITHUB_APP_PRIVATE_KEY` | Change it in the GitHub App at the same time |
| `POSTGRES_PASSWORD` | Set the new password first with `compose exec postgres psql -U refline -d refline` and `\password`. Then change it in `POSTGRES_PASSWORD` and `DATABASE_URL` |
| `TOKEN_ENCRYPTION_KEY` | Do not change it. Stored GitHub tokens and notification URLs become unreadable, and there is no re-encryption yet |
| `age` key pair | Replace `AGE_RECIPIENT`. Keep the old private key until the last backup made with it has expired |

## Update PostgreSQL

For a new minor version of PostgreSQL 18:

1. Change the image tag in `compose.vm.yaml` in the repository, and release that commit as usual, including its files. `deploy.sh` does not replace a running database.
2. Run `./refline-backup.sh`.
3. Run `compose up -d --wait postgres`. The site is unavailable for a moment.
4. Check `/api/v1/health/ready`.

A new major version needs a dump and a restore into a new volume. Plan it separately.
