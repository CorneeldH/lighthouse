---
type: added
---
`lighthouse init` offers a local OTel collector (`otelcol-contrib`, pinned): it receives the Claude Code and Codex telemetry on 127.0.0.1, writes only the log records `telemetry collect` reads to `[telemetry] otel_dir` (personal attributes such as `user.*` and `organization.id` are dropped, rotation by size per `max_size_mb`, old files kept for `max_age_days`, at most three), and can forward an untouched copy to your existing endpoint. Init writes `otelcol.yaml` (and regenerates it from `host.toml` on every later `lighthouse init`), a systemd user unit and the `host.toml` table, and shows the commands; `host-check` and the tick warn when an enabled collector does not run (#822).
