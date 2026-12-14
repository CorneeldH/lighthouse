#!/usr/bin/env bash
# Measures lighthouse on one host the way a user meets it (#90): `init --yes --level strict`
# (the level with every core hook) in a fresh repository, then the core hooks with the payloads
# Claude Code sends them, read from the registrations `init` wrote, and last the hook of
# pack/powershell after `init --upgrade --pack powershell` (#581). Every step runs, a failed step
# does not stop the next. It prints one markdown table, row per step: expected, rc, verdict and
# the first line of stderr, and exits 1 when a row fails. On Linux every row must be a pass; the windows-measure workflow runs it on
# native Windows (Git Bash) as a gate.
#
# Usage: ci/windows-measure.sh <lighthouse binary> <empty work dir>
set -u

BIN=$1
WORK=$2
# run.sh, which runs main-commit-gate and worktree-check, looks up `lighthouse` on the PATH.
BIN_DIR=$(cd "$(dirname "$BIN")" && pwd)
REPO="$WORK/repo"
ROWS=()

# row <step> <expected> <rc> <pass:0|1> <stderr file>
row() {
  local first verdict n
  n=${1%%.*}
  mkdir -p "$WORK/steps"
  cp "$OUT" "$WORK/steps/$n.out" 2>/dev/null
  cp "$5" "$WORK/steps/$n.err" 2>/dev/null
  first=$(grep -m1 -v '^[[:space:]]*$' "$5" 2>/dev/null | cut -c1-160 | tr '|' '/')
  if [ "$4" = 1 ]; then verdict=pass; else verdict=FAIL; fi
  ROWS+=("| $1 | $2 | $3 | $verdict | ${first:+\`$first\`} |")
}

# hook <event> <registration substring> <bash command in the payload>: runs the one registered
# command through bash with CLAUDE_PROJECT_DIR set, the directory of BIN first on the PATH and the
# payload on stdin; sets RC, OUT, ERR.
# The payload cwd is $REPO, or $HOOK_CWD when set. With $HOOK_FILE set, the payload is an Edit|Write
# one (`tool_name: Write`, `tool_input.file_path`) and the registration is the one whose matcher
# names Write, the one worktree-check has.
hook() {
  local cmd payload
  OUT="$WORK/out.txt"
  ERR="$WORK/err.txt"
  : >"$OUT"
  : >"$ERR"
  cmd=$(jq -r --arg ev "$1" --arg name "$2" --arg file "${HOOK_FILE:-}" \
    '[.hooks[$ev][] | select(if $file != "" then (.matcher // "" | contains("Write")) else (.matcher == "Bash" or .matcher == null or .matcher == "") end) | .hooks[].command | select(contains($name))] | first // empty' \
    "$REPO/.claude/settings.json" 2>>"$ERR")
  if [ -z "$cmd" ]; then
    echo "no registration for $2 under $1" >>"$ERR"
    RC=127
    return
  fi
  payload=$(jq -cn --arg ev "$1" --arg cwd "${HOOK_CWD:-$REPO}" --arg c "$3" --arg file "${HOOK_FILE:-}" \
    'if $file != "" then {session_id: "measure", hook_event_name: $ev, tool_name: "Write", cwd: $cwd, tool_input: {file_path: $file, content: "x"}}
     else {session_id: "measure", hook_event_name: $ev, tool_name: "Bash", cwd: $cwd, tool_input: {command: $c}, tool_response: {stdout: "", stderr: "", interrupted: false}} end')
  (cd "$REPO" && printf '%s' "$payload" | PATH="$BIN_DIR:$PATH" CLAUDE_PROJECT_DIR="$REPO" \
    LIGHTHOUSE_HOST_TOML="$WORK/host.toml" XDG_RUNTIME_DIR="$WORK" \
    bash -c "$cmd") >"$OUT" 2>"$ERR"
  RC=$?
}

# ok <rc wanted> [text that must be in stdout or stderr]: also fails on COULD NOT CHECK.
ok() {
  [ "$RC" = "$1" ] || return 1
  ! grep -q 'COULD NOT CHECK' "$OUT" "$ERR" || return 1
  [ -z "${2:-}" ] || cat "$OUT" "$ERR" | grep -qF "$2"
}

mark() { if "$@"; then echo 1; else echo 0; fi; }

ENV="$WORK/env.txt"
{
  uname -s
  bash --version | head -1
  git --version
  for p in python3 python py uv jq pwsh; do
    printf '%s: %s\n' "$p" "$(command -v "$p" || echo missing)"
  done
  python3 --version 2>&1 || true
} >"$ENV" 2>&1

mkdir -p "$REPO"
git -C "$REPO" init -q -b main
git -C "$REPO" config user.email measure@example.invalid
git -C "$REPO" config user.name measure
git -C "$REPO" config commit.gpgsign false
echo x >"$REPO/README.md"
git -C "$REPO" add README.md
git -C "$REPO" commit -q -m init

OUT="$WORK/out.txt"
ERR="$WORK/err.txt"
(cd "$REPO" && "$BIN" init --yes --level strict) >"$OUT" 2>"$ERR"
RC=$?
# Not `ok`: the diff init prints carries the skills, whose text names COULD NOT CHECK.
init_ok() { [ "$RC" = 0 ] && [ "$(head -1 "$OUT")" = "Packages: core" ]; }
row "1. \`lighthouse init --yes --level strict\`" "rc 0, \`Packages: core\`" "$RC" "$(mark init_ok)" "$ERR"

git -C "$REPO" add -A >/dev/null 2>&1
git -C "$REPO" commit -q -m "lighthouse init" >/dev/null 2>&1

hook PreToolUse "run.sh main-commit-gate" "git commit -m x"
row "2. main-commit-gate, commit on \`main\`" "rc 2, blocked" "$RC" "$(mark ok 2 'Main-commit gate: blocked')" "$ERR"

# Claude Code on Windows sends the cwd as `C:\...`: a directory the command creates below it is
# still in the repo, so a commit there is on main too.
HOOK_CWD=$(cygpath -w "$REPO" 2>/dev/null || printf '%s' "$REPO")
hook PreToolUse "run.sh main-commit-gate" "mkdir new && cd new && git commit -m x"
HOOK_CWD=
row "2b. main-commit-gate, commit in a fresh dir, Windows cwd" "rc 2, blocked" "$RC" "$(mark ok 2 'Main-commit gate: blocked')" "$ERR"

hook PreToolUse "run.sh commit-test-gate pre" "git commit -m x"
row "3. commit-test-gate pre, on \`main\`" "rc 0, \`nothing was tested\`" "$RC" "$(mark ok 0 'nothing was tested')" "$ERR"

git -C "$REPO" checkout -q -b issue-1-x
hook PreToolUse "run.sh main-commit-gate" "git commit -m x"
row "4. main-commit-gate, commit on a branch" "rc 0" "$RC" "$(mark ok 0)" "$ERR"

hook PreToolUse "run.sh commit-test-gate pre" "git commit -m x"
row "5. commit-test-gate pre, on a branch" "rc 0" "$RC" "$(mark ok 0)" "$ERR"
echo y >"$REPO/a.txt"
git -C "$REPO" add a.txt
git -C "$REPO" commit -q -m "a" >/dev/null 2>&1
hook PostToolUse "run.sh commit-test-gate post" "git commit -m x"
row "6. commit-test-gate post, after a commit" "rc 0" "$RC" "$(mark ok 0)" "$ERR"

hook PreToolUse "run.sh bash-write-check pre" "echo z > b.txt"
row "7. bash-write-check pre" "rc 0" "$RC" "$(mark ok 0)" "$ERR"
echo z >"$REPO/b.txt"
hook PostToolUse "run.sh bash-write-check post" "echo z > b.txt"
row "8. bash-write-check post" "rc 0" "$RC" "$(mark ok 0)" "$ERR"

hook PreToolUse "run.sh pr-create-gate" "gh pr create --title x --body x"
row "9. pr-create-gate, body without issue line" "rc 2" "$RC" "$(mark ok 2)" "$ERR"
hook PreToolUse "run.sh pr-create-gate" "gh pr create --title x --body 'No issue: a measurement on Windows'"
row "10. pr-create-gate, \`No issue:\` body" "rc 0" "$RC" "$(mark ok 0)" "$ERR"

# With a [test_gate] command, post runs it on the commit's files, inside a gate slot.
printf '\n[test_gate]\ncommand = "git --version"\n' >>"$REPO/lighthouse.toml"
git -C "$REPO" commit -q -am "test gate" >/dev/null 2>&1
hook PreToolUse "run.sh commit-test-gate pre" "git commit -m x"
echo c >"$REPO/c.txt"
git -C "$REPO" add c.txt
git -C "$REPO" commit -q -m "c" >/dev/null 2>&1
hook PostToolUse "run.sh commit-test-gate post" "git commit -m x"
row "11. commit-test-gate post, with \`[test_gate] command\`" "rc 0, \`git version\`" "$RC" "$(mark ok 0 'git version')" "$ERR"

# `check-hooks` runs every registered hook in a smoketest and reads the line endings and the shell.
(cd "$REPO" && PATH="$BIN_DIR:$PATH" "$BIN" check-hooks) >"$OUT" 2>"$ERR"; RC=$?
row "12. \`lighthouse check-hooks\`" "rc 0" "$RC" "$(mark ok 0)" "$ERR"

# A worktree root outside the repo, in a path with spaces (#496): `[worktree] root` is absolute, the
# worktree lives there, and the hooks must read both the main checkout and that worktree right. The
# payload paths are in Windows form (`C:\...`), the way Claude Code sends them. worktree-check blocks
# from `standard` on (the measured repo is `strict`), so the rows read its exit code and message:
# rc 2 and `Worktree check:` for a write in the main checkout on main, none for a write in the
# external worktree.
EXT=$(cygpath -m "$WORK/external root" 2>/dev/null || printf '%s' "$WORK/external root")
git -C "$REPO" checkout -q main
printf '\n[worktree]\nroot = "%s/worktrees"\n' "$EXT" >>"$REPO/lighthouse.toml"
git -C "$REPO" commit -q -am "worktree root" >/dev/null 2>&1
mkdir -p "$WORK/external root/worktrees"
git -C "$REPO" worktree add -q -b issue-2-ext "$WORK/external root/worktrees/issue-2-ext" >"$OUT" 2>"$ERR"
RC=$?
row "13. \`git worktree add\` into a root outside the repo, path with spaces" "rc 0" "$RC" "$(mark ok 0)" "$ERR"
WT_WIN=$(cygpath -w "$WORK/external root/worktrees/issue-2-ext" 2>/dev/null || printf '%s' "$WORK/external root/worktrees/issue-2-ext")
REPO_WIN=$(cygpath -w "$REPO" 2>/dev/null || printf '%s' "$REPO")
# The separator of a Windows path; on a host without cygpath (a Linux run) the paths stay POSIX.
SEP=/
command -v cygpath >/dev/null 2>&1 && SEP='\'

# no_text <text>: the hook said nothing that contains the text.
no_text() { ! cat "$OUT" "$ERR" | grep -qF "$1"; }
rc0_no_check() { ok 0 && no_text 'Worktree check:'; }

HOOK_FILE="$REPO_WIN${SEP}new.txt" hook PreToolUse "run.sh worktree-check" ""
row "14. worktree-check, write in the main checkout on \`main\`" "rc 2, \`Worktree check:\`" "$RC" "$(mark ok 2 'Worktree check:')" "$ERR"
HOOK_FILE="$WT_WIN${SEP}new.txt" HOOK_CWD="$WT_WIN" hook PreToolUse "run.sh worktree-check" ""
row "15. worktree-check, write in the external worktree" "rc 0, no \`Worktree check:\`" "$RC" "$(mark rc0_no_check)" "$ERR"
HOOK_CWD="$WT_WIN" hook PreToolUse "run.sh main-commit-gate" "git commit -m x"
row "16. main-commit-gate, commit in the external worktree" "rc 0" "$RC" "$(mark ok 0)" "$ERR"

# pack/powershell (#581): `--pack` adds it to the measured repo, rows 1 and 12 stay on core alone.
# Its hook runs on an Edit|Write of a `.ps1` file, with pwsh and PSScriptAnalyzer from the host.
(cd "$REPO" && PATH="$BIN_DIR:$PATH" "$BIN" init --upgrade --yes --pack powershell) >"$OUT" 2>"$ERR"
RC=$?
# Not `ok`, as row 1: the diff init prints carries the skills, whose text names COULD NOT CHECK.
upgrade_ok() { [ "$RC" = 0 ] && grep -q '^packages = .*"powershell"' "$REPO/.lighthouse/manifest.toml"; }
row "16b. \`lighthouse init --upgrade --yes --pack powershell\`" "rc 0, manifest names \`powershell\`" "$RC" "$(mark upgrade_ok)" "$ERR"
printf 'Invoke-Expression "x"\n' >"$REPO/bad.ps1"
HOOK_FILE="$REPO_WIN${SEP}bad.ps1" hook PostToolUse "powershell-lint-check" ""
row "17. powershell-lint-check, \`Invoke-Expression\` in a \`.ps1\`" "rc 2, \`[powershell-lint-check/PSAvoidUsingInvokeExpression]\`" "$RC" "$(mark ok 2 '[powershell-lint-check/PSAvoidUsingInvokeExpression]')" "$ERR"
printf 'Write-Output "x"\n' >"$REPO/good.ps1"
HOOK_FILE="$REPO_WIN${SEP}good.ps1" hook PostToolUse "powershell-lint-check" ""
row "18. powershell-lint-check, a clean \`.ps1\`" "rc 0" "$RC" "$(mark ok 0)" "$ERR"

echo "### Host"
echo
echo '```'
cat "$ENV"
echo '```'
echo
echo "| Step | Expected | rc | Verdict | First stderr line |"
echo "|---|---|---|---|---|"
printf '%s\n' "${ROWS[@]}"
case "${ROWS[*]}" in
*"| FAIL |"*) exit 1 ;;
esac
exit 0
