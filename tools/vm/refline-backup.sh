#!/usr/bin/env bash
# Dumps the database, encrypts the dump and uploads it. The storage expires old files. See docs/VM_DEPLOYMENT.md.
set -euo pipefail
umask 077
cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

fail() { echo "backup: $1" >&2; exit 1; }

[ -e release.env ] || : > release.env
deployed=$(sed -n 's/^REFLINE_COMMIT=//p' release.env)
# The name records the release that wrote the data. Compose also needs a commit to read the file.
commit=${deployed:-${REFLINE_COMMIT:-none}}
compose() { REFLINE_COMMIT=$commit docker compose -f compose.vm.yaml --env-file .env --env-file release.env "$@"; }

# shellcheck source=/dev/null
. ./backup.env
[ -n "${AGE_RECIPIENT:-}" ] || fail 'AGE_RECIPIENT is missing in backup.env'
[ -n "${BACKUP_REMOTE:-}" ] || fail 'BACKUP_REMOTE is missing in backup.env'
for name in "${!RCLONE_CONFIG_@}"; do export "${name?}"; done

# One backup at a time, so that whatever an earlier killed run left behind can be removed safely.
exec 8> .backup.lock
flock -w 600 8 || fail 'another backup is still running'
rm -rf -- .backup.??????
work=$(mktemp -d "$PWD/.backup.XXXXXX")
# Bash also runs this when TERM or HUP ends the script, but it would ignore a single INT.
trap 'rm -rf -- "$work"' EXIT
trap 'exit 130' INT

compose exec -T postgres pg_dump -U refline -d refline --format=custom --schema=public --no-owner --no-privileges > "$work/refline.dump" ||
  fail 'pg_dump failed, nothing was uploaded'
# Reads the whole dump. --list reads only the start and would accept a dump that is cut off.
compose exec -T postgres pg_restore --file=/dev/null < "$work/refline.dump" || fail 'the dump is not readable, nothing was uploaded'

name="refline-$(date -u +%Y%m%dT%H%M%SZ)-$commit.dump.age"
age -r "$AGE_RECIPIENT" -o "$work/$name" "$work/refline.dump" || fail 'encryption failed, nothing was uploaded'
rm -f -- "$work/refline.dump"
rclone --quiet copyto "$work/$name" "$BACKUP_REMOTE/$name" || fail 'the upload failed'
size=$(rclone --quiet lsf --format s "$BACKUP_REMOTE/$name") || fail 'the uploaded file could not be checked'
[ "$size" = "$(stat -c %s "$work/$name")" ] || fail 'the uploaded file has a different size'
echo "backup: uploaded $name"

if [ -n "${KUMA_PUSH_URL:-}" ]; then
  # Through standard input, because the URL contains a token. A missing push raises the alert by itself.
  printf 'url = "%s"\n' "$KUMA_PUSH_URL" | curl --silent --fail --max-time 10 --output /dev/null --config - ||
    echo 'backup: the push monitor could not be reached' >&2
fi
