#!/usr/bin/env bash
# The platform-sensitive Go tests for the macOS and Windows jobs (#779), without -race: the
# race detector and the full suite run on Linux already, so these jobs only prove what differs
# per platform. Whole packages whose code is per platform, plus the named tests of big packages
# that reach a build-tagged file.
# internal/repopins/platformtests_test.go guards these lists: a package with platform code, or a
# platform-tagged test, that no list selects makes it fail.
#   ci/platform-tests.sh                        run both lists
#   ci/platform-tests.sh --list whole|targeted|tests   print one list, one per line
set -uo pipefail

whole=(
  ./internal/flock/ ./internal/stubbin/ ./internal/bashwrites/ ./internal/config/
  ./internal/checkpointscan/ ./internal/deadline/ ./internal/procrun/ ./internal/runs/
  ./internal/shellcmd/ ./internal/sensitiverefs/ ./internal/telemetry/otel/
)

targeted=(
  ./internal/cli/ ./internal/hooks/ ./internal/pusher/ ./internal/scheduled/
  ./internal/codelang/ ./internal/hookcheck/ ./internal/commitgate/ ./internal/worktreeaudit/
  ./internal/gitinvocations/ ./internal/scratch/
)

# Test names; each is a prefix, as go test -run matches it.
tests=(
  TestSpawnDetached TestSpawnHelperProcess
  TestTelemetryCollect TestUsageGate
  TestReviewTimeoutIsReject TestReviewIntent TestFloorRefusesOddRecordFiles
  TestObjectDir TestScratchRefusesAnUnsafeStateDir
  TestQuiet TestMarker TestStateDir TestAbsFileWindows
  TestSmokeExit0WithChildHoldingOutput
  TestPowerShell
  TestOwnPidIsAlive TestEPERMCountsAsAlive TestOnlyESRCHIsDead TestOtherErrnoIsNotMeasurable
  TestPidBeyondCIntIsNotMeasurable TestNonPositivePidIsNotMeasurable TestWindowsPidIsNotMeasurable
  TestFindWindowsCwd TestRepoOfWindowsPath TestExistingAncestorStopsAtTheDriveRoot
  TestCheck_ExampleValueExit0 TestCheck_HomePathExit1 TestCheck_RealPatternExit1
  TestPrePushBlockRefusesOnHit TestPrePushBlockPassesWhenOff
  TestClean_ TestTranscriptIDs
)

case "${1:-}" in
  "") ;;
  --list)
    case "${2:-}" in
      whole) printf '%s\n' "${whole[@]}" ;;
      targeted) printf '%s\n' "${targeted[@]}" ;;
      tests) printf '%s\n' "${tests[@]}" ;;
      *) echo "platform-tests.sh: unknown list: ${2:-}" >&2; exit 2 ;;
    esac
    exit 0
    ;;
  *) echo "platform-tests.sh: unknown argument: $1" >&2; exit 2 ;;
esac

rc=0
# The -run pattern: the test names joined with |, in a subshell so IFS stays as it was.
pattern=$(IFS='|'; echo "^(${tests[*]})")
echo "== whole packages"
go test -shuffle=on -count=1 "${whole[@]}" || rc=1
echo "== targeted tests"
go test -shuffle=on -count=1 -run "$pattern" "${targeted[@]}" || rc=1
exit $rc
