---
type: added
---
`lighthouse telemetry collect` writes the agentsview session signals as scores: `agentsview.health_grade` (A to F) and `agentsview.friction` (six counts) for each closed Codex or OpenCode session that has a session row, also when OTel owns its usage, once per session. The Telemetry tab shows them under Coverage, marked `agentsview, heuristiek`, because they are agentsview's heuristic and not a measurement of lighthouse. Without `[agentsview]` nothing changes.
