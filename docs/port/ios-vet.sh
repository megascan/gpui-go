#!/bin/sh
set -e

mode=vet
case "${1:-}" in
vet)
  mode=vet
  shift
  ;;
test|test-c)
  mode=test
  shift
  ;;
esac

if [ "$#" -eq 0 ]; then
  echo "usage: sh docs/port/ios-vet.sh [vet|test|test-c] <packages...>" >&2
  exit 2
fi

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"

go_ver=$(awk '/^go[[:space:]]+/ { gsub(/\r/, ""); print $2; exit }' "$root/go.mod")
if [ -z "$go_ver" ]; then
  echo "ios-vet.sh: failed to determine Go version from go.mod" >&2
  exit 1
fi

purego_ver=$(GOWORK=off go list -m -f '{{.Version}}' github.com/ebitengine/purego)
if [ -z "$purego_ver" ]; then
  echo "ios-vet.sh: failed to determine github.com/ebitengine/purego version" >&2
  exit 1
fi

src="$(go env GOMODCACHE)/github.com/ebitengine/purego@$purego_ver"
if [ ! -d "$src" ]; then
  GOWORK=off go mod download "github.com/ebitengine/purego@$purego_ver"
fi

tmp=$(mktemp -d)
trap 'chmod -R u+w "$tmp"; rm -rf "$tmp"' EXIT
cp -r "$src" "$tmp/purego" && chmod -R u+w "$tmp/purego" && rm -f "$tmp/purego/is_ios.go"
printf 'go %s\nuse %s\nreplace github.com/ebitengine/purego %s => %s/purego\n' \
  "$go_ver" "$root" "$purego_ver" "$tmp" > "$tmp/go.work"

case "$mode" in
vet)
  GOWORK="$tmp/go.work" GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go vet -tags ios "$@"
  ;;
test)
  GOWORK="$tmp/go.work" GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go test -c -o /dev/null -tags ios "$@"
  ;;
esac
