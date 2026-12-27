#!/usr/bin/env bash
# Fails when a release image contains a file that does not belong in a public image.
# usage: image-files.sh <api image> <frontend image>
set -euo pipefail

list() {
  local container
  container=$(docker create "$1")
  docker export "$container" | tar -t || { docker rm "$container" > /dev/null; return 1; }
  docker rm "$container" > /dev/null
}

# Docker itself adds the entries under dev, proc, sys and etc to every container.
api=$(list "$1")
grep -qx 'api' <<< "$api" || { echo "$1 has no /api" >&2; exit 1; }
unexpected=$(grep -Evx 'api|\.dockerenv|(dev|proc|sys)/.*|etc/|etc/(hostname|hosts|mtab|resolv\.conf)|etc/ssl/|etc/ssl/certs/|etc/ssl/certs/ca-certificates\.crt' <<< "$api" || true)
if [ -n "$unexpected" ]; then
  printf 'Unexpected files in %s:\n%s\n' "$1" "$unexpected" >&2
  exit 1
fi

frontend=$(list "$2")
grep -q '^app/\.next/BUILD_ID$' <<< "$frontend" || { echo "$2 has no build in /app" >&2; exit 1; }
unexpected=$(grep '^app/' <<< "$frontend" | grep -v '/node_modules/' | grep -E '/(\.env|\.env\.[^/]*|[^/]*\.pem|[^/]*\.key)/?$' || true)
if [ -n "$unexpected" ]; then
  printf 'Unexpected files in %s:\n%s\n' "$2" "$unexpected" >&2
  exit 1
fi
echo 'PASS both images contain only the expected files'
