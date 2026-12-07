#!/usr/bin/env bash
# Print the outcome one windows-measure job wrote: the content of <dir>/<name>.outcome, or the
# word `missing` when the file is absent or empty (a job that timed out or was cancelled never
# wrote it). Usage: ci/measure-outcome.sh <dir> <name>. Always exits 0; needs no bash 4.
set -euo pipefail

[ $# -eq 2 ] || { echo "usage: ci/measure-outcome.sh <dir> <name>" >&2; exit 2; }
file=$1/$2.outcome
outcome=
if [ -s "$file" ]; then
  outcome=$(tr -d '\r\n' <"$file")
fi
echo "${outcome:-missing}"
