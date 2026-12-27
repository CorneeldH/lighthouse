---
type: changed
---
An issue the tick parks behind another issue now stays on Controller with the `blocked_issue` label; it appears under Waiting on issue instead of dropping back to To do. `board-start` and triage treat such a parked Controller issue accordingly: `board-start` moves it to In progress only when no blocker is active any more, and triage no longer counts a parked blocker as active.
