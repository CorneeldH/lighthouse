#!/usr/bin/env bash
# Runs the init steps of the agent install guide (docs/site/agents/install.md, "Run lighthouse
# init") in a throwaway repository whose .gitignore ignores `.claude/` (#1289): the dry run with
# `--level`, the real run with one `y` on stdin, step 7 (apply the lines that init's own warning
# names, parsed from its stderr, never from a second list here), then `git check-ignore` over every
# path in .lighthouse/manifest.toml and last `init --upgrade </dev/null`, which must print
# `No changes.`. Runs on Linux and in Git Bash on Windows; needs no network and no token.
#
# Usage: ci/guide-init.sh <lighthouse binary>
# Exit: 0 all green, 1 a step failed, 2 wrong usage.
set -u

if [ "$#" -ne 1 ] || [ ! -f "$1" ]; then
  echo "usage: $0 <lighthouse binary>" >&2
  exit 2
fi
BIN=$1
case "$BIN" in
  /* | [A-Za-z]:*) ;;
  *) BIN="$PWD/$BIN" ;;
esac

WORK=$(mktemp -d) || exit 2
trap 'rm -rf "$WORK"' EXIT
REPO="$WORK/repo"
OUT="$WORK/out.txt"
ERR="$WORK/err.txt"
LEVEL=standard
MARKER='add these lines after it, in this order: '

fail() {
  echo "FAIL: $*" >&2
  for f in "$OUT" "$ERR"; do
    if [ -s "$f" ]; then
      echo "--- $(basename "$f") (last 40 lines)" >&2
      tail -n 40 "$f" | tr -d '\r' >&2
    fi
  done
  exit 1
}

# No token and an empty gh config: the guide's init must not reach a forge.
lh() { (cd "$REPO" && env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR="$WORK/gh" "$BIN" "$@"); }

mkdir -p "$REPO" "$WORK/gh"
git -C "$REPO" init -q -b main || fail "git init"
git -C "$REPO" config user.email guide@example.invalid
git -C "$REPO" config user.name guide
git -C "$REPO" config commit.gpgsign false
printf '.claude/\n' >"$REPO/.gitignore"
echo x >"$REPO/README.md"
git -C "$REPO" add .gitignore README.md
git -C "$REPO" commit -q -m init || fail "first commit"

# Step 1: the dry run. An empty stdin is a no: init writes nothing and exits 1.
lh init --level "$LEVEL" </dev/null >"$OUT" 2>"$ERR"
rc=$?
[ "$rc" = 1 ] || fail "dry run: rc $rc, want 1"
grep -q 'nothing written' "$OUT" "$ERR" || fail "dry run: no 'nothing written'"
[ ! -e "$REPO/.lighthouse/manifest.toml" ] || fail "dry run wrote .lighthouse/manifest.toml"
echo "ok: dry run (rc 1, nothing written)"

# Step 4: the real run, approved with one `y`.
printf 'y\n' | lh init --level "$LEVEL" >"$OUT" 2>"$ERR"
rc=$?
[ "$rc" = 0 ] || fail "init: rc $rc, want 0"
[ -f "$REPO/.lighthouse/manifest.toml" ] || fail "init wrote no .lighthouse/manifest.toml"
echo "ok: init --level $LEVEL (rc 0)"

# Step 7: the advice of the ignore warning. One line per rule:
#   ... after the rule <pattern> in <source> add these lines after it, in this order: `a` `b`; then ...
# `tr -d '\r'` keeps a CRLF on Windows out of the lines.
tr -d '\r' <"$ERR" | grep -F "$MARKER" >"$WORK/advice.txt" || fail "init printed no advice ('$MARKER') for the ignored .claude/"
n=0
while IFS= read -r warning; do
  src=${warning%% add these lines after it*}
  src=${src##* in }
  lines=${warning#*"$MARKER"}
  lines=${lines%%; then*}
  [ -f "$REPO/$src" ] || fail "advice names source '$src', not a file in the repo"
  printf '%s\n' "$lines" | tr '`' '\n' | while IFS= read -r l; do
    l=$(printf '%s' "$l" | sed 's/^[[:space:]]*//; s/[[:space:]]*$//')
    [ -n "$l" ] && printf '%s\n' "$l"
  done >>"$REPO/$src"
  echo "ok: applied advice to $src: $lines"
  n=$((n + 1))
done <"$WORK/advice.txt"
[ "$n" -gt 0 ] || fail "no advice applied"

# Every installed path must be visible to git now. -q, not -v: -v also prints a `!` rule that
# re-includes the path, with exit 0. Exit 1 is "not ignored".
manifest_paths() {
  tr -d '\r' <"$REPO/.lighthouse/manifest.toml" | sed -n 's/^path = "\(.*\)"$/\1/p' | sort -u
}
count=0
ignored=""
while IFS= read -r p; do
  count=$((count + 1))
  git -C "$REPO" check-ignore -q --no-index -- "$p"
  case $? in
    1) ;;
    0) ignored="$ignored $p" ;;
    *) fail "git check-ignore failed on $p" ;;
  esac
done < <(manifest_paths; echo .lighthouse/manifest.toml)
[ "$count" -gt 1 ] || fail "manifest lists no paths"
[ -z "$ignored" ] || fail "still ignored by git after the advice:$ignored"
echo "ok: git check-ignore silent for $count installed paths"

# Last: the upgrade finds nothing to do.
lh init --upgrade </dev/null >"$OUT" 2>"$ERR"
rc=$?
[ "$rc" = 0 ] || fail "init --upgrade: rc $rc, want 0"
tr -d '\r' <"$OUT" | grep -qx 'No changes.' || fail "init --upgrade did not print 'No changes.'"
! tr -d '\r' <"$ERR" | grep -q 'is ignored by git' || fail "init --upgrade still warns about an ignored path"
echo "ok: init --upgrade (No changes.)"
