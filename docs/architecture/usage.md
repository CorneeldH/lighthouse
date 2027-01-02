---
area: usage
summary: Measures the subscription usage windows, writes the one alarm, and has the usage-gate wrap sessions up in time.
packages:
  - internal/park
  - internal/usage
  - internal/usageguard
---

# Usage

<!-- lighthouse:begin architecture -->
| Unit | Description |
|---|---|
| [internal/park](../../internal/park) | Package park reads and writes what the usage guard leaves behind: the resume markers of parked sessions and the PAUSE flag. |
| [internal/usage](../../internal/usage) | Package usage reads the Claude subscription usage windows from the CLI. |
| [internal/usageguard](../../internal/usageguard) | Package usageguard is the decider of the usage-gate hook: who speaks, once per window, when the usage alarm is up or the controller's PAUSE flag holds. |

**Depends on:** [core](core.md), [init](init.md)

**Used by:** [core](core.md), [dispatcher](dispatcher.md), [product](product.md), [server](server.md), [settings](settings.md)
<!-- lighthouse:end architecture -->

## What it does

An interactive session and a controller run share one subscription. Usage measures the windows
of that subscription where they come from (the Claude CLI, and the Codex app server or its
rollout files), writes one alarm when a window crosses its threshold, and lets every session and
every run see that alarm in time to finish cleanly. The usage-gate hook interrupts once per
window and asks for a resumable wrap-up; a parked session leaves a resume marker behind, and the
controller's PAUSE flag holds the same way.

## Main flows

- **Measuring.** `lighthouse usage` runs the meter in `internal/usage` (`meter.go`): it reads the windows, writes the cache and writes or removes the alarm (`alarm.go`); `lighthouse usage report` prints the same report as `GET /api/usage` without measuring Claude or writing anything. The Codex side (`codex.go`, `codex_budget.go`, `codex_rollout.go`, `codex_slots.go`) gives the budget the plan and spec reviews are judged by. A window that cannot be read is "not measurable", never 0%. A failed Claude measurement leaves the old cache in place and is recorded in a failure file next to it (`failure.go`), which the report, the dashboard and the dispatcher's defer reason all quote. `CODEX_HOME`, when set, is the only Codex home the reader measures (`codex.go`). `LoadBudgetConfig` (`codex_budget.go`) takes the review limits from two sources, the repo's `lighthouse.toml` and the host's `[codex_usage]` in `host.toml` (`codex_limits.go`), and the lowest per key wins, so a repo can only be stricter than its host.
  - `reason` of a `fallback` ends in ` (limit from host|repo)`. A devcontainer run cannot see `host.toml`: the controller tick (`internal/cli/tick_codexlimits.go`) is the only writer of `codex-usage-limits.toml` in the state directory, removes it when the table is gone, and `budget` reads that file when `LIGHTHOUSE_STATE_DIR` is set. A host source that exists but is unreadable or invalid gives `fallback` with the reason `host limit unreadable: <err>` (no `(limit from …)` suffix, unlike other fallbacks). When the tick cannot read `host.toml` it writes an `unreadable` marker instead, so a container run reports `host limit unreadable` while the real TOML error is in the tick's stderr; a missing source leaves the repo limits alone. A run on another node does not see the controller's file.
- **The gate.** The usage-gate hook in `internal/hooks/usagegate.go` reads only the alarm and the
  PAUSE flag and hands them to `internal/usageguard`, which decides who speaks and when: a
  warning at a prompt, a block once per window in a tool call or at stop, once per subagent.
- **Parking.** `internal/park` writes and reads the resume markers of parked sessions and the
  PAUSE flag (`lighthouse pause`); the dispatcher reads both for its brake and to resume a run
  after the reset.

## Invariants

- The gate speaks once per window, in a tool call and at stop alike,
  `internal/usageguard/decide_test.go:TestToolBlocksOncePerWindow` and
  `internal/usageguard/decide_test.go:TestStopOncePerWindow`.
- Parallel tool calls make the gate speak only once,
  `internal/usageguard/decide_test.go:TestParallelToolSpeaksOnce`.
- An unwritable state directory makes the gate silent, never red,
  `internal/usageguard/decide_test.go:TestUnwritableStateDirIsSilent`.
- The meter removes the alarm when the window falls below the threshold,
  `internal/usage/meter_test.go:TestRefreshRemovesAlarmBelowThreshold`.
- A Codex window that cannot be read is not measurable, not 0%,
  `internal/usage/codex_budget_test.go:TestBudgetNilIsNotMeasurable`.
- The duration of a Codex window says whether it is the session or the week, and a plan without a
  session window is a valid reading without one,
  `internal/usage/codex_slots_test.go:TestParseAppServerWindowsByDuration`.
- An unreadable PAUSE file counts as no pause,
  `internal/park/pause_test.go:TestReadPauseUnreadableIsInactive`.
- The usage-gate never reads the cache, only the alarm (no test yet).
- Only an alarm that is a regular file (no symlink), has exactly the four fields
  `<kind> <pct> <reset_local> <reset_at>`, a kind of `venster` or `week`, a numeric pct and a
  `reset_at` in the future counts. Everything else counts as no alarm, and the gate never deletes
  one: only the meter writes and prunes it. `internal/usage/alarm_test.go:TestReadAlarmFixtures`.
- A session or agent id that is not `[A-Za-z0-9_-]{1,128}` counts as absent, because it ends up
  in file names, `internal/usageguard/context_test.go:TestUnsafeIDsCountAsAbsent`.
- An unreadable payload never makes the gate speak at stop,
  `internal/usageguard/decide_test.go:TestUnreadablePayload`.
- Only the main thread parks. A tool call inside a subagent gets the subagent reason and writes
  no marker, because parallel subagents share a session and a worktree and would race for the
  marker and the handoff, `internal/usageguard/decide_test.go:TestPauseNeedsOptionToolAndMainThread`.
- The gate is silent while `LIGHTHOUSE_USAGE_REFRESH=1`: the child session of a measurement must
  not be stopped by the alarm it is measuring, `internal/hooks/usagegate_test.go:TestUsageGateSilent`.
- A failed Claude measurement keeps the old cache,
  `internal/usage/meter_test.go:TestRefreshKeepsOldCache`; a corrupt cache counts as absent
  and the refresh goes on, `internal/usage/meter_test.go:TestRefreshCorruptCacheRefreshes`.
- In the failure file `since` stays on the first failure of a run and only `at` and the error
  move on; a success removes the file,
  `internal/usage/meter_test.go:TestRefreshFailureKeepsSince` and
  `internal/usage/meter_test.go:TestRefreshSuccessClearsFailure`.
- The Codex reader speaks only `initialize`, `initialized` and `account/rateLimits/read`, never a
  method that spends a reset credit, `internal/usage/codex_test.go:TestCodexAppServerMethods`.
  Codex writes no alarm and no cache.
- `reset_credits` is `null` when unknown, never `0`,
  `internal/usage/report_test.go:TestReportCodexResetCredits`; a measurement older than 900 s
  is stale, in both sources.
- `lighthouse usage report` and `GET /api/usage` are the same `Reporter`; the report measures
  nothing and writes nothing, `internal/usage/report_test.go:TestReporterWritesNothing`.
- A path variable that is not absolute (`XDG_*`, `LIGHTHOUSE_CONTROLLER_STATE`) counts as unset,
  `internal/park/pause_test.go:TestPauseFile`.

## Where to start reading

- `internal/usageguard/decide.go`: the whole decision of the gate.
- `internal/usage/meter.go`: how a reading becomes the alarm.
- `docs/usage-gate.md`: the behaviour from the user's side.
- `usage.ConfigKeys` and `usage.CheckConfig` give the keys of `[usage]` and refuse an out-of-range
  value; a writer of `host.toml` (the settings UI) uses them, so a threshold is refused where
  `LoadConfig` would silently take the default.

## Rejected approaches

- A second writer of the alarm next to `lighthouse usage` (direction doc, N1).
- Stopping a Claude session on the Codex window; that window goes to the UI and the dispatcher
  (N2).
- Thresholds in the gate. They live in `[usage]` of `host.toml` and apply in the meter, so
  warning and interruption fire on the same threshold. An early warning below the brake, as the
  predecessor had, was dropped with it, and so was a faster refresh just below the threshold.
- The gate measuring: it reads the alarm, never the cache, and never calls `claude`.
- A poller of resume markers inside a repo. The poller is the controller's job: it belongs to a
  user and may run work on another machine.
- One script with all options as branches, or one hook per option. The first cannot be tested or
  removed per option; the second has no conditional registration and lets the base and the
  controller block the same call with contradicting reasons. One decider decides who speaks.
- Parking from a subagent (see Invariants).
- Falling back to `$HOME/.codex` when `CODEX_HOME` is set: the budget would measure another
  account than the one the review runs with.
- A second output format for `usage report`, a `--json` flag, or a Claude measurement started by
  it: that is what `refresh` and `tick` are for.
- A measurement failure stored in the cache itself: the cache schema stays as it is and the
  failure file sits beside it.

## Known pitfalls

- A long line in a Codex rollout log (over 64 KiB) must not end the scan of the rest of the
  file; the default `bufio.Scanner` limit does that silently.
- The app server may print noise or answer another id first; skip it instead of reading it as
  the answer. A hung app server that ignores SIGTERM is killed after 2 s.
- A failure line is cut to its first line and 300 bytes, otherwise a multi-line error breaks the
  defer reason and the badge. A failure of an earlier day gets a weekday in front (`do 16:05`).
- A test that runs the gate or the meter must point `HOME` and the `XDG_*` variables at a
  temporary directory and clear `CODEX_HOME` and `LIGHTHOUSE_CONTROLLER_*`, otherwise the real
  alarm or home of the developer changes the result.
- A brake that stays closed because a measurement failed (`internal/brakefaults`) is the
  dispatcher's; here only the reason text `Brake.UsageClosed()` comes from this area.
