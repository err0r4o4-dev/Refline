#!/usr/bin/env bash
# Runs the VM scripts in temporary directories with fake docker, age, rclone and curl. Needs Linux (flock).
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
scripts=(deploy.sh refline-backup.sh restore-dump.sh)
for script in "${scripts[@]}"; do
  [ -f "$root/tools/vm/$script" ] || { echo "File not found: tools/vm/$script" >&2; exit 1; }
  bash -n "$root/tools/vm/$script"
done

old=$(printf 'a%.0s' {1..40})
new=$(printf 'b%.0s' {1..40})
third=$(printf 'c%.0s' {1..40})
base=$(mktemp -d)
trap 'rm -rf -- "$base"' EXIT
mkdir "$base/bin"

# Each fake appends one line to $CALLS. Secrets that arrive on standard input are marked as stdin.
cat > "$base/bin/docker" <<'FAKE'
#!/usr/bin/env bash
args="$*"
short=${args#compose -f compose.vm.yaml --env-file .env --env-file release.env }
[ "$short" != "$args" ] || short="UNEXPECTED $args"
echo "docker ${REFLINE_COMMIT:0:1} $short" >> "$CALLS"
case "$args" in
  *to_regclass*) echo "${FAKE_HAS_SCHEMA:-t}" ;;
  *pg_dump*)
    [ -z "${FAKE_DUMP_SLOW:-}" ] || { echo partial; touch "$CALLS.dumping"; sleep 1; }
    [ -z "${FAKE_DUMP_FAILS:-}" ] || { echo partial; exit 1; }
    echo PLAINTEXT ;;
  *pg_restore*) cat > /dev/null; [ -z "${FAKE_RESTORE_FAILS:-}" ] || exit 1 ;;
  *'DROP SCHEMA'*) [ -z "${FAKE_NOT_EMPTY:-}" ] || { echo 'ERROR: cannot drop schema public because other objects depend on it' >&2; exit 1; } ;;
  *' migrate') [ -z "${FAKE_MIGRATE_FAILS:-}" ] || exit 1 ;;
esac
FAKE
cat > "$base/bin/age" <<'FAKE'
#!/usr/bin/env bash
echo "age $*" >> "$CALLS"
[ -z "${FAKE_AGE_FAILS:-}" ] || exit 1
while [ $# -gt 1 ]; do [ "$1" = -o ] && out=$2; shift; done
[ "$(cat "$1")" = PLAINTEXT ] || exit 1
echo SEALED > "$out"
FAKE
cat > "$base/bin/rclone" <<'FAKE'
#!/usr/bin/env bash
echo "rclone $* secret=${RCLONE_CONFIG_FAKE_SECRET:-missing}" >> "$CALLS"
case "$*" in
  *copyto*) [ -z "${FAKE_UPLOAD_FAILS:-}" ] || exit 1; grep -q SEALED "${@: -2:1}" ;;
  *lsf*) echo "${FAKE_REMOTE_SIZE:-7}" ;;
esac
FAKE
cat > "$base/bin/curl" <<'FAKE'
#!/usr/bin/env bash
url="${*: -1}"
case " $* " in *' --config - '*) url="stdin $(cat)" ;; esac
echo "curl $url" >> "$CALLS"
status=200
[ -z "${FAKE_DOWN:-}" ] || case "$url" in *"$FAKE_DOWN"*) status=${FAKE_DOWN_STATUS:-503} ;; esac
case " $* " in *' --write-out %{http_code} '*) printf '%s' "$status" ;; esac
[ "$status" -lt 400 ] || case " $* " in *' --fail '*) exit 22 ;; esac
FAKE
chmod +x "$base/bin/"*
export PATH="$base/bin:$PATH"

release_env() { printf 'REFLINE_COMMIT=%s\nREFLINE_PREVIOUS_COMMIT=%s\nREFLINE_RELEASE_WORKED=%s\n' "$1" "$2" "$3" > "$dir/release.env"; }
setup() {
  dir="$base/$1"
  mkdir "$dir"
  for script in "${scripts[@]}"; do cp "$root/tools/vm/$script" "$dir/"; chmod +x "$dir/$script"; done
  cat > "$dir/.env" <<'ENV'
APP_ORIGIN='https://refline.example.com'
REFLINE_API_PORT='8201'
REFLINE_FRONTEND_PORT=3201
SESSION_SECRET='private-$(touch pwned)'
ENV
  cat > "$dir/backup.env" <<'ENV'
AGE_RECIPIENT='age1fixture'
BACKUP_REMOTE='fake:bucket/prod'
RCLONE_CONFIG_FAKE_SECRET='private-storage'
KUMA_PUSH_URL='https://kuma.example.com/api/push/private-push'
ENV
  release_env "$old" '' 1
  cp "$dir/release.env" "$dir/release.before"
  export CALLS="$dir/calls"
  : > "$CALLS"
}

# run <expected exit code> <script> [arguments]; settings for the fakes come from the environment.
run() {
  local expected=$1 status=0
  shift
  (cd / && DEPLOY_WAIT_SECONDS=1 "$dir/$1" "${@:2}") > "$dir/output" 2>&1 || status=$?
  [ "$status" = "$expected" ] || fail "exit $status, expected $expected"
  ! grep -q private "$dir/output" || fail 'a setting was printed'
  ! grep -v -e '^curl stdin' -e '^rclone' "$CALLS" | grep -q private || fail 'a secret is in a command line'
  ! grep -q UNEXPECTED "$CALLS" || fail 'docker was called without the settings files'
  [ ! -e "$dir/pwned" ] || fail '.env was executed'
  [ -z "$(find "$dir" -name '*.dump' ! -name input.dump)" ] || fail 'a plaintext dump was left'
  [ -z "$(find "$dir" -name '.backup.*' ! -name .backup.lock)" ] || fail 'a temporary directory was left'
}
fail() { echo "FAIL ${FUNCNAME[-2]}: $1" >&2; cat "$dir/output" "$CALLS" >&2; exit 1; }
called() { grep -Eq -- "$1" "$CALLS" || fail "missing call: $1"; }
not_called() { ! grep -Eq -- "$1" "$CALLS" || fail "unexpected call: $1"; }
says() { grep -Fq -- "$1" "$dir/output" || fail "missing output: $1"; }
in_order() {
  local pattern line last=0
  for pattern in "$@"; do
    line=$(grep -En -- "$pattern" "$CALLS" | head -1 | cut -d: -f1) || true
    [ -n "$line" ] || fail "missing call: $pattern"
    [ "$line" -gt "$last" ] || fail "wrong order: $pattern"
    last=$line
  done
}
released() { diff <(printf 'REFLINE_COMMIT=%s\nREFLINE_PREVIOUS_COMMIT=%s\nREFLINE_RELEASE_WORKED=%s\n' "$1" "$2" "${3-1}") "$dir/release.env" > /dev/null || fail 'release.env is wrong'; }
unchanged() { cmp -s "$dir/release.before" "$dir/release.env" || fail 'release.env changed'; }

api_up='docker b up .*--no-deps api$'
frontend_up='docker b up .*--no-deps frontend$'
migrate='docker b run --rm --no-deps migrate$'

deploy_order() {
  setup "$FUNCNAME"
  run 0 deploy.sh "$new"
  in_order 'docker b pull .*api frontend' 'pg_dump' 'rclone.* copyto' "$migrate" "$api_up" 'curl http://127.0.0.1:8201/api/v1/health/ready' "$frontend_up" 'curl https://refline.example.com/api/v1/health/ready'
  released "$new" "$old"
  [ "$(stat -c %a "$dir/release.env")" = 600 ] || fail 'release.env is readable by others'
}
deploy_first() {
  setup "$FUNCNAME"
  rm "$dir/release.env"
  DEPLOY_SKIP_PUBLIC_CHECK=1 run 0 deploy.sh "$new"
  called 'curl http://127.0.0.1:3201/api/v1/health/ready'
  not_called 'curl https://refline'
  released "$new" ''
}
deploy_same_commit() {
  setup "$FUNCNAME"
  release_env "$new" "$old" 1
  run 0 deploy.sh "$new"
  released "$new" "$old"
}
deploy_bad_commit() {
  setup "$FUNCNAME"
  for commit in bbbbbbb latest '' "${new}b" "${new^^}" --help; do
    run 2 deploy.sh "$commit"
  done
  run 2 deploy.sh
  run 2 deploy.sh "$new" extra
  not_called docker
  unchanged
}
deploy_backup_fails() {
  setup "$FUNCNAME"
  FAKE_UPLOAD_FAILS=1 run 1 deploy.sh "$new"
  not_called ' migrate$'
  not_called '--no-deps (api|frontend)'
  unchanged
}
deploy_empty_database() {
  setup "$FUNCNAME"
  FAKE_HAS_SCHEMA=f run 0 deploy.sh "$new"
  says 'backup skipped'
  not_called pg_dump
  called "$migrate"
}
deploy_unknown_database() {
  setup "$FUNCNAME"
  FAKE_HAS_SCHEMA=' ' run 1 deploy.sh "$new"
  not_called ' migrate$'
  unchanged
}
deploy_migration_fails() {
  setup "$FUNCNAME"
  FAKE_MIGRATE_FAILS=1 run 1 deploy.sh "$new"
  not_called '--no-deps (api|frontend)'
  unchanged
}
deploy_api_not_ready() {
  setup "$FUNCNAME"
  FAKE_DOWN=:8201/ run 1 deploy.sh "$new"
  not_called '--no-deps frontend'
  says 'deploy.sh --undo'
  released "$new" "$old" ''
  : > "$CALLS"
  run 0 deploy.sh --undo
  called 'docker a up .*--no-deps api$'
  # The release that never worked is no longer a way back.
  released "$old" ''
}
deploy_two_failures() {
  setup "$FUNCNAME"
  FAKE_DOWN=:8201/ run 1 deploy.sh "$new"
  FAKE_DOWN=:8201/ run 1 deploy.sh "$third"
  released "$third" "$old" ''
  : > "$CALLS"
  run 0 deploy.sh --undo
  in_order 'docker a up .*--no-deps frontend$' 'docker a up .*--no-deps api$'
}
deploy_after_failure() {
  setup "$FUNCNAME"
  FAKE_DOWN=:8201/ run 1 deploy.sh "$new"
  run 0 deploy.sh "$third"
  released "$third" "$old"
  run 0 deploy.sh "$new"
  released "$new" "$third"
}
deploy_public_redirect() {
  setup "$FUNCNAME"
  FAKE_DOWN=refline.example.com FAKE_DOWN_STATUS=302 run 1 deploy.sh "$new"
  says 'the site does not answer'
}
deploy_public_check_fails() {
  setup "$FUNCNAME"
  FAKE_DOWN=refline.example.com run 1 deploy.sh "$new"
  says 'deploy.sh --undo'
  released "$new" "$old" ''
}
deploy_locked() {
  setup "$FUNCNAME"
  flock "$dir/.deploy.lock" sleep 3 &
  local holder=$!
  sleep 0.3
  run 1 deploy.sh "$new"
  not_called docker
  unchanged
  kill "$holder" 2> /dev/null || true
  wait "$holder" 2> /dev/null || true
}
undo_order() {
  setup "$FUNCNAME"
  release_env "$new" "$old" 1
  run 0 deploy.sh --undo
  in_order 'docker a up .*--no-deps frontend$' 'docker a up .*--no-deps api$'
  not_called ' migrate$'
  released "$old" "$new"
  says 'docs/PLANS.md'
}
undo_not_ready() {
  setup "$FUNCNAME"
  release_env "$new" "$old" 1
  FAKE_DOWN=:8201/ run 1 deploy.sh --undo
  released "$old" "$new"
  says "would go back to $new"
}
undo_without_previous() {
  setup "$FUNCNAME"
  run 1 deploy.sh --undo
  not_called ' up '
  unchanged
}
backup_ok() {
  setup "$FUNCNAME"
  run 0 refline-backup.sh
  called "rclone.* copyto .*fake:bucket/prod/refline-[0-9]{8}T[0-9]{6}Z-$old\.dump\.age secret=private-storage"
  called 'age -r age1fixture'
  in_order pg_dump pg_restore '^age' 'rclone.* copyto' 'rclone.* lsf' 'curl stdin .*private-push'
}
backup_bad_dump() {
  for failure in FAKE_DUMP_FAILS FAKE_RESTORE_FAILS FAKE_AGE_FAILS; do
    setup "$FUNCNAME-$failure"
    export "$failure=1"
    run 1 refline-backup.sh
    unset "$failure"
    not_called rclone
    not_called curl
  done
}
backup_bad_upload() {
  for failure in FAKE_UPLOAD_FAILS=1 FAKE_REMOTE_SIZE=3; do
    setup "$FUNCNAME-$failure"
    export "${failure?}"
    run 1 refline-backup.sh
    unset "${failure%=*}"
    not_called curl
  done
}
backup_missing_setting() {
  setup "$FUNCNAME"
  sed -i '/AGE_RECIPIENT/d' "$dir/backup.env"
  run 1 refline-backup.sh
  says AGE_RECIPIENT
  not_called docker
}
# run also checks after success and failure that nothing is left.
backup_no_plaintext() {
  setup "$FUNCNAME"
  mkdir "$dir/.backup.killed"
  echo PLAINTEXT > "$dir/.backup.killed/refline.dump"
  run 0 refline-backup.sh
  for signal in TERM HUP INT; do
    rm -f "$CALLS.dumping"
    # A job in the background ignores INT unless job control starts it.
    set -m
    FAKE_DUMP_SLOW=1 "$dir/refline-backup.sh" > "$dir/output" 2>&1 &
    local backup=$! status=0
    set +m
    for _ in {1..50}; do [ -e "$CALLS.dumping" ] && break; sleep 0.1; done
    [ -n "$(find "$dir" -name '*.dump')" ] || fail 'the dump had not started'
    kill -"$signal" "$backup"
    wait "$backup" || status=$?
    [ "$status" -gt 128 ] || fail "$signal gave exit $status"
    [ -z "$(find "$dir" -name '*.dump' -o -name '.backup.?*' ! -name .backup.lock)" ] || fail "$signal left a plaintext dump"
  done
}
restore_ok() {
  setup "$FUNCNAME"
  rm "$dir/release.env"
  echo DUMP > "$dir/input.dump"
  run 0 restore-dump.sh "$dir/input.dump"
  in_order 'up .*postgres$' 'DROP SCHEMA IF EXISTS public RESTRICT' 'pg_restore .*--exit-on-error --single-transaction'
  not_called 'CREATE SCHEMA'
  not_called '(api|frontend|migrate)$'
}
restore_relative_path() {
  setup "$FUNCNAME"
  echo DUMP > "$dir/input.dump"
  (cd "$dir" && ./restore-dump.sh input.dump) > "$dir/output" 2>&1 || fail 'a relative path was refused'
  called pg_restore
}
restore_not_empty() {
  setup "$FUNCNAME"
  echo DUMP > "$dir/input.dump"
  FAKE_NOT_EMPTY=1 run 1 restore-dump.sh "$dir/input.dump"
  not_called pg_restore
  not_called 'CREATE SCHEMA'
  says 'Nothing was changed'
}
restore_fails() {
  setup "$FUNCNAME"
  echo DUMP > "$dir/input.dump"
  FAKE_RESTORE_FAILS=1 run 1 restore-dump.sh "$dir/input.dump"
  in_order pg_restore 'CREATE SCHEMA public'
}
restore_missing_file() {
  setup "$FUNCNAME"
  run 2 restore-dump.sh "$dir/missing.dump"
  run 2 restore-dump.sh
  not_called docker
}

for test in deploy_order deploy_first deploy_same_commit deploy_bad_commit deploy_backup_fails deploy_empty_database deploy_unknown_database \
  deploy_migration_fails deploy_api_not_ready deploy_two_failures deploy_after_failure deploy_public_check_fails deploy_public_redirect \
  deploy_locked undo_order undo_not_ready undo_without_previous \
  backup_ok backup_bad_dump backup_bad_upload backup_missing_setting backup_no_plaintext \
  restore_ok restore_relative_path restore_not_empty restore_fails restore_missing_file; do
  "$test"
  echo "PASS $test"
done
