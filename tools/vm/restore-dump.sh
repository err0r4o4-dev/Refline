#!/usr/bin/env bash
# Restores an unencrypted dump into the empty database of this stack. See docs/VM_DEPLOYMENT.md.
# Never start the API on a copy of production data while production runs. It would invalidate the GitHub tokens there.
set -euo pipefail
umask 077

if [ $# -ne 1 ] || [ ! -f "$1" ]; then
  echo 'usage: restore-dump.sh <file.dump>' >&2
  exit 2
fi
dump=$(realpath -- "$1")
cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

[ -e release.env ] || : > release.env
# Only postgres starts here, but Compose needs a commit to read the file.
deployed=$(sed -n 's/^REFLINE_COMMIT=//p' release.env)
commit=${deployed:-${REFLINE_COMMIT:-none}}
compose() { REFLINE_COMMIT=$commit docker compose -f compose.vm.yaml --env-file .env --env-file release.env "$@"; }
sql() { compose exec -T postgres psql -U refline -d refline -q -v ON_ERROR_STOP=1 -c "$1"; }

compose up -d --wait --no-recreate postgres

# The dump creates the schema itself. RESTRICT refuses when anything is in it. The schema is missing after a power loss
# in the middle of an earlier restore.
if ! sql 'DROP SCHEMA IF EXISTS public RESTRICT'; then
  echo 'restore: the database is not empty or not reachable. Nothing was changed' >&2
  exit 1
fi
# The restore is one transaction, so a failure leaves no schema at all.
trap 'sql "CREATE SCHEMA public"; echo "restore: failed, the database is empty again" >&2' EXIT
# These wait for pg_restore to end, so that the schema is not created while it still runs.
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
compose exec -T postgres pg_restore -U refline -d refline --exit-on-error --single-transaction --no-owner --no-privileges < "$dump"
trap - EXIT
echo 'restore: done'
