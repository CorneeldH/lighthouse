#!/usr/bin/env bash
# SPIKE (not for merge): the platform-sensitive Go tests for macOS and Windows, without -race.
# Whole packages whose code is per platform, plus the tests in big packages that reach a
# build-tagged file. Measures how long a stripped platform job takes, incl. start-up.
set -uo pipefail
rc=0

full="./internal/flock/ ./internal/stubbin/ ./internal/bashwrites/ ./internal/config/
./internal/checkpointscan/ ./internal/deadline/ ./internal/procrun/
./internal/runs/"

targeted="./internal/cli/ ./internal/hooks/ ./internal/pusher/ ./internal/scheduled/
./internal/codelang/ ./internal/hookcheck/ ./internal/commitgate/ ./internal/worktreeaudit/"

run='^(TestSpawnDetached|TestSpawnHelperProcess'
run+='|TestTelemetryCollect|TestUsageGate'
run+='|TestReviewTimeoutIsReject|TestReviewIntent|TestFloorRefusesOddRecordFiles'
run+='|TestScratchRefusesAnUnsafeStateDir'
run+='|TestQuiet|TestMarker|TestStateDir|TestAbsFileWindows'
run+='|TestSmokeExit0WithChildHoldingOutput'
run+='|TestPowerShell'
run+='|TestOwnPidIsAlive|TestEPERMCountsAsAlive|TestOnlyESRCHIsDead|TestOtherErrnoIsNotMeasurable'
run+='|TestPidBeyondCIntIsNotMeasurable|TestNonPositivePidIsNotMeasurable|TestWindowsPidIsNotMeasurable)'

echo "== whole packages"
# shellcheck disable=SC2086 # word splitting on purpose
time go test -shuffle=on -count=1 $full || rc=1
echo "== targeted tests"
# shellcheck disable=SC2086
time go test -shuffle=on -count=1 -run "$run" $targeted || rc=1
exit $rc
