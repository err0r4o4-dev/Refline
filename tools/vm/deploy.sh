#!/usr/bin/env bash
# Releases one commit on the VM, or undoes the last release. See docs/VM_DEPLOYMENT.md.
set -euo pipefail
umask 077
cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

fail() { echo "deploy: $1" >&2; exit 1; }
step() { echo "deploy: $1"; }

if [ $# -ne 1 ] || { [ "$1" != --undo ] && ! [[ $1 =~ ^[0-9a-f]{40}$ ]]; }; then
  echo 'usage: deploy.sh <40-character commit> | deploy.sh --undo' >&2
  exit 2
fi

exec 9> .deploy.lock
flock -n 9 || fail 'another deploy is running'

[ -e release.env ] || : > release.env
current=$(sed -n 's/^REFLINE_COMMIT=//p' release.env)
previous=$(sed -n 's/^REFLINE_PREVIOUS_COMMIT=//p' release.env)
worked=$(sed -n 's/^REFLINE_RELEASE_WORKED=//p' release.env)

# The commit in the environment wins over release.env, which still names the running release.
compose() { REFLINE_COMMIT=$commit docker compose -f compose.vm.yaml --env-file .env --env-file release.env "$@"; }

# Reads one setting without running .env as a script or loading its secrets.
setting() {
  local value
  value=$(sed -n "s/^$1=//p" .env | tail -n 1 | tr -d "\"'\r")
  echo "${value:-$2}"
}

# record <commit> <previous commit> <1 after every check passed>. The previous commit is always one that worked.
record() {
  printf 'REFLINE_COMMIT=%s\nREFLINE_PREVIOUS_COMMIT=%s\nREFLINE_RELEASE_WORKED=%s\n' "$1" "$2" "$3" > release.env.new
  mv -- release.env.new release.env
}

wait_ready() {
  local deadline=$((SECONDS + ${DEPLOY_WAIT_SECONDS:-60}))
  # Only 200 counts. A redirect can be a login page in front of the site.
  until [ "$(curl --silent --max-time 5 --output /dev/null --write-out '%{http_code}' "$1/api/v1/health/ready")" = 200 ]; do
    [ "$SECONDS" -lt "$deadline" ] || return 1
    sleep 1
  done
}

wait_api() { wait_ready "http://127.0.0.1:$(setting REFLINE_API_PORT 8200)"; }

wait_site() {
  if [ "${DEPLOY_SKIP_PUBLIC_CHECK:-}" = 1 ]; then
    wait_ready "http://127.0.0.1:$(setting REFLINE_FRONTEND_PORT 3200)"
  else
    wait_ready "$(setting APP_ORIGIN '')"
  fi
}

if [ "$1" = --undo ]; then
  [ -n "$previous" ] || fail 'no previous release is recorded'
  commit=$previous
  step "undoing $current, back to $previous"
  step 'this does not undo a migration. If the release had one, read its undo notes in docs/PLANS.md first'
  # Images that are still on the VM are enough, so an undo works without the registry.
  compose pull --quiet --policy missing api frontend
  compose up -d --no-deps frontend
  compose up -d --no-deps api
  # A release that never worked is no way back.
  [ "$worked" = 1 ] || current=
  record "$previous" "$current" 1
  hint='docs/VM_DEPLOYMENT.md shows how to read the logs.'
  [ -z "$current" ] || hint="$hint Do not repeat --undo, it would go back to $current"
  wait_api || fail "the API is not ready. $hint"
  wait_site || fail "the site does not answer. $hint"
  step "running $previous"
  exit 0
fi

commit=$1
# Repeating a release, or replacing one that never worked, keeps the way back to the last one that did.
[ "$commit" = "$current" ] || [ "$worked" != 1 ] || previous=$current
if [ -n "$previous" ]; then hint='To go back, run: ./deploy.sh --undo'; else hint='There is no earlier release to go back to.'; fi

step "releasing $commit"
compose pull --quiet api frontend
compose up -d --wait --no-recreate postgres

# A new database has nothing to back up. Any answer besides t or f stops the release.
has_schema=$(compose exec -T postgres psql -U refline -d refline -tAc "SELECT to_regclass('public.goose_db_version') IS NOT NULL")
case $has_schema in
  t) REFLINE_COMMIT=$commit bash refline-backup.sh || fail 'the backup failed. Nothing was changed' ;;
  f) step 'the database is empty, backup skipped' ;;
  *) fail 'the state of the database is unknown. Nothing was changed' ;;
esac

compose run --rm --no-deps migrate || fail 'the migration failed. The API and the frontend were not replaced'

# Recorded before the first container changes, so that --undo works from here on.
record "$commit" "$previous" ''
compose up -d --no-deps api || fail "the API could not be started. The frontend was not replaced. $hint"
wait_api || fail "the API is not ready. The frontend was not replaced. $hint"
compose up -d --no-deps frontend || fail "the frontend could not be started. $hint"
wait_site || fail "the site does not answer. $hint"
record "$commit" "$previous" 1
step "running $commit"
