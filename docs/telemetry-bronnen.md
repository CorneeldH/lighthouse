# Telemetriebronnen (#793)

Besluit en stand van stap 1; het architectuuroverzicht staat in [server](architecture/server.md) en [dispatcher](architecture/dispatcher.md). Termen als lane en trajectory staan in de [woordenlijst](woordenlijst.md).

Claude Code stays with the transcript parser
(`internal/telemetry/transcript`), which is frozen: no new harness, no new fields, bugs stay fixed.
Codex and OpenCode come from agentsview, the transcript source of step 1: `internal/agentsview` is
the client, `internal/telemetry/reading` the neutral `Reading` both routes fill, and
`internal/cli/telemetry_collect_agentsview.go` the pass that lists the sessions of a repo, folds a
child session into its root and hands each to `collect` as a `collect.Source`. The intended order
of sources is OTel, then agentsview, then the parser; step 1 builds only the last two (OTel is
#821). Only the allowlist harnesses `codex` and `opencode` are read through agentsview.
A session of those harnesses is stored as *unlinked* (`unlinked_reason` `harness_not_linked`): it
gets no trajectory, plan or issue link, because the issue lines that tie a Claude session to an
issue are not in it. Its usage therefore belongs to no lane: it is kept apart instead of being
folded into a trajectory, so a lane (`mixed`) or a price (`unpriced`) is never made up for it.
What the pass found out is kept per repo in `source_status` (`internal/telemetry/source_status.go`;
states `ok`, `not_configured`, `disabled`, `unreachable`, `auth_required`, `no_codex_source`,
`unknown`), and the coverage lines of Codex and OpenCode
(`internal/telemetry/report/coverage_source.go`) are derived from it: a count when `ok`, else the
reason text of the state. The report opens no connection. Every agentsview failure is a status
line, never a failed Claude transcript. Step 2 follows: a comparison of both routes, the switch
over, and the question about the marker.
Known limits: `MinAPIVersion` is 57 (agentsview v0.51.0, read from its OpenAPI document), while
the spec measured 69 on v0.52.0; 57 is the oldest version with every parameter the client sends.
The fake API fixtures are derived from that OpenAPI document, not captured live: a live check of
`flat=true`, `parent_session_id` and `active_since` is still open. A `--since-last` pass lists the
metadata of all Codex and OpenCode sessions of the host, not only those of the repo.
`no_codex_source` is a judgement about the whole host (no Codex session listed while a Codex
review ran) but is stored per repo.
