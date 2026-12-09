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

**Used by:** [core](core.md), [dispatcher](dispatcher.md), [product](product.md), [server](server.md)
<!-- lighthouse:end architecture -->

## What it does

An interactive session and a controller run share one subscription. Usage measures the windows
of that subscription where they come from (the Claude CLI, and the Codex app server or its
rollout files), writes one alarm when a window crosses its threshold, and lets every session and
every run see that alarm in time to finish cleanly. The usage-gate hook interrupts once per
window and asks for a resumable wrap-up; a parked session leaves a resume marker behind, and the
controller's PAUSE flag holds the same way.

## Main flows

- **Measuring.** `lighthouse usage` runs the meter in `internal/usage` (`meter.go`): it reads the
  windows, writes the cache and writes or removes the alarm (`alarm.go`); `lighthouse usage report` prints the same report as `GET /api/usage` without measuring Claude or writing anything. The Codex side
  (`codex.go`, `codex_budget.go`, `codex_rollout.go`) gives the budget the plan and spec reviews
  are judged by. A window that cannot be read is "not measurable", never 0%.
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
- An unreadable PAUSE file counts as no pause,
  `internal/park/pause_test.go:TestReadPauseUnreadableIsInactive`.
- The usage-gate never reads the cache, only the alarm (no test yet).

## Where to start reading

- `internal/usageguard/decide.go`: the whole decision of the gate.
- `internal/usage/meter.go`: how a reading becomes the alarm.
- `docs/usage-gate.md`: the behaviour from the user's side.

## Rejected approaches

- A second writer of the alarm next to `lighthouse usage` (direction doc, N1).
- Stopping a Claude session on the Codex window; that window goes to the UI and the dispatcher
  (N2).

## Known pitfalls

None recorded yet.
