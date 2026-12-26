---
type: added
---
`telemetry collect` reads the OTLP/JSON files of a local collector (`[telemetry] otel_dir`): Claude Code and Codex usage from their own telemetry, with the cost Claude Code reports. Upgrade the hub first: an older hub rejects the cost kind `reported` and usage tombstones, and quarantines those items.
