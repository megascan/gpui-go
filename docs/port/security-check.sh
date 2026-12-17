#!/bin/sh
set -eu

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"

export GOFLAGS="-mod=readonly"

echo "== go mod verify"
go mod verify

echo "== govulncheck (advisory)"
if command -v govulncheck >/dev/null 2>&1; then
  if ! govulncheck ./...; then
    echo "govulncheck reported advisories (non-blocking; review output above)" >&2
  fi
else
  echo "govulncheck not installed; skipping vulnerability scan"
  echo "To install outside the module directory (e.g. from /tmp):"
  echo "  (cd /tmp && go install golang.org/x/vuln/cmd/govulncheck@latest)"
fi
