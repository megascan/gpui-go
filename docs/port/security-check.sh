#!/bin/sh
set -eu

GOVULNCHECK_VERSION="v1.11.0"
advisory=0

for arg in "$@"; do
  case "$arg" in
    --advisory)
      advisory=1
      ;;
    -h|--help)
      echo "usage: sh docs/port/security-check.sh [--advisory]"
      exit 0
      ;;
    *)
      echo "unknown argument: $arg" >&2
      echo "usage: sh docs/port/security-check.sh [--advisory]" >&2
      exit 2
      ;;
  esac
done

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"

export GOTOOLCHAIN="local"
export GOFLAGS="-mod=readonly"

echo "== go mod verify"
go mod verify

if [ "$advisory" -eq 1 ]; then
  echo "== govulncheck (advisory)"
else
  echo "== govulncheck"
fi

if ! command -v govulncheck >/dev/null 2>&1; then
  echo "govulncheck not installed." >&2
  echo "To install outside the module directory (e.g. from /tmp):" >&2
  echo "  (cd /tmp && GOTOOLCHAIN=local GOFLAGS=-mod=readonly go install golang.org/x/vuln/cmd/govulncheck@${GOVULNCHECK_VERSION})" >&2
  if [ "$advisory" -eq 1 ]; then
    echo "skipping vulnerability scan (--advisory mode)" >&2
    exit 0
  fi
  exit 1
fi

rc=0
govulncheck ./... || rc=$?
if [ "$rc" -ne 0 ]; then
  if [ "$advisory" -eq 1 ]; then
    echo "govulncheck reported advisories (--advisory mode; non-blocking; review output above)" >&2
    exit 0
  fi
  echo "govulncheck reported vulnerabilities (review output above)" >&2
  exit "$rc"
fi
