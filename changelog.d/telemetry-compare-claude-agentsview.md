---
type: added
---
`lighthouse telemetry collect` now compares each Claude Code session read by the transcript parser with the same session in agentsview and stores the differences, and `lighthouse telemetry compare --repo <repo> [--json]` reports whether the parser could replace agentsview (no unexplained difference over at least 14 days).
