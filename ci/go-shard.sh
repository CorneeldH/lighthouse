#!/usr/bin/env bash
# Print the Go packages of one test shard, one import path per line.
# Usage: go list ./... | ci/go-shard.sh <shard>
#        ci/go-shard.sh --list
# `--list` prints the shard names. A named shard reads `go list ./...` on stdin: `cli`, `pusher`,
# `codelang-dispatch` and `lane-initcmd` are fixed packages, `rest` is every other package, so a
# new package lands in `rest`. A fixed package that is not on stdin (renamed, removed) or an empty
# shard is an error, never a silent green run. Runs no Go itself; needs no bash 4 (macOS has 3.2).
set -euo pipefail

fail() {
  echo "go-shard: $*" >&2
  exit 1
}

prefix=github.com/CorneeldH/lighthouse/
# One shard per line: name:package package (relative to the module). `rest` is not in this block.
fixed="cli:internal/cli
pusher:internal/pusher
codelang-dispatch:internal/codelang internal/dispatch
lane-initcmd:internal/pins/lane internal/initcmd"

names() {
  printf '%s\n' "$fixed" | cut -d: -f1
  echo rest
}

[ $# -eq 1 ] || fail "usage: go list ./... | ci/go-shard.sh <shard> | ci/go-shard.sh --list"
shard=$1
if [ "$shard" = "--list" ]; then
  names
  exit 0
fi
known=$(names)
# A here-string, not a pipe: grep -q exits early and pipefail would turn the SIGPIPE into a failure.
grep -qxF -- "$shard" <<<"$known" || fail "unknown shard: $shard (known: ${known//$'\n'/ })"

all=$(cat)

# Every fixed package of every shard must exist, whichever shard is asked for.
fixed_pkgs=$(printf '%s\n' "$fixed" | cut -d: -f2 | tr ' ' '\n' | sed "s|^|$prefix|")
for pkg in $fixed_pkgs; do
  grep -qxF -- "$pkg" <<<"$all" || fail "package $pkg is not in go list ./...: the shards no longer match the repository"
done

if [ "$shard" = rest ]; then
  out=$(printf '%s\n' "$all" | grep -vxF -- "$fixed_pkgs" || true)
else
  out=$(printf '%s\n' "$fixed" | grep "^$shard:" | cut -d: -f2 | tr ' ' '\n' | sed "s|^|$prefix|")
fi
[ -n "$out" ] || fail "shard $shard is empty"
printf '%s\n' "$out"
