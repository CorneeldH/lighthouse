---
area: server
---

# Server: telemetry

Part of the [server](server.md) area: the Telemetry tab, its dataset and sources, and the rules its endpoints keep.

## Main flows

- **Telemetry.** `internal/telemetry/report` loads the dataset of the Telemetry tab and holds its classification and labelling rules; `.../e2efixture` seeds a database for `web/e2e`. Its `report.*View` functions build each endpoint's JSON; the handlers in `internal/server/telemetry.go` are thin shells around them, and `lighthouse telemetry components|coverage|timeline|trajectories` (`internal/cli/telemetry_read.go`) is the second shell, printing the same JSON from a live read-only connection without a running `serve`. `lighthouse telemetry compare --repo <repo> [--json]` (`internal/cli/telemetry_compare.go`, `report.CompareView`) prints whether the transcript parser may replace agentsview for Claude Code ([telemetry-bronnen](../telemetry-bronnen.md)). `report.Group` carries `Adopted` (the decision), `AdoptedRealized` (yes / (yes + no) over the adopted findings with an `adopted_realized` verdict) and `AdoptedUnknown` (the share of `unknown` and `not_measurable` among all verdicts), only in a review block ([scores.md](../scores.md#de-score-adopted_realized-831)).
  - `Dataset.Scores` and `Trajectory.Scores` carry the score records ([scores.md](../scores.md)); `ScoresFor`, `RecentSubjects` and `ScoreSeries` read them without `Load`. A database without the `scores` table lands in `Dataset.MissingOptional`, not `Missing`. The table `trajectory_clocks` (migration 0041) holds the eight clocks of one issue, one row per clock with its state and reason, replaced as a set by `telemetry.RecordClocks` and read back by `LoadClocks`. It is local: `hub send` does not sync it. The table `pr_decisions` (migration 0050, #813, `internal/store/prdecisions.go`) holds the decision on a PR without an issue, one row per repo, PR and head; it is the ledger of the `merge-auto` point ([dispatcher.md](dispatcher.md)). The table `triage_estimates` (migration 0046, #1227) holds the triage estimate of an issue: key `repo`, `issue`, `version`, `clock` (`dev`, `agent`, `lead`), with `size` (`XS` to `XL` or `unknown`), `reason` (required exactly for `unknown`), `model`, `triage_version` and `estimated_at`.
  - `triage.RecordEstimate` adds the next version in one transaction and never overwrites an earlier one; `triage.LoadEstimates` reads them back. The source of a row is `model` plus `triage_version` (`triage.Model`, `triage.Version`). It is local like `trajectory_clocks`, with no sync trigger, and not part of it ([dispatcher.md](dispatcher.md)). The table `test_gate_runs` (migration 0049, #1344) holds one row per commit-test-gate run, keyed by `coconut.RepoKey`; it is local, with no sync trigger, and `coconut-audit` reads it read-only ([product.md](product.md)). The tables `gate_runs` (one row per gate run, unique per repo and line id) and `gate_run_days` (totals per gate and UTC day of runs older than 90 days) (migration 0054, #1261, `internal/store/gateruns.go`) are keyed by `coconut.RepoKey`, local, with no sync trigger ([core.md](core.md)). A clock without a value is `not_measurable` or `not_applicable` with a reason, never 0, and the clocks are never added together ([telemetry-ui](../telemetry-ui.md)).
- **Recovered validation (#829).** `internal/telemetry/validation` checks the Recovered heuristic against hand labels ([scores.md](../scores.md#de-score-recoveredlabel-829)): it draws a stratified sample per repo, gathers the evidence a human judges, and computes a weighted kappa with a bootstrap interval. Migration 0055 adds `recovery_samples` and `recovery_sample_prs` and registers the score `recovered.label`; samples and labels are local, `hub send` does not sync them. `lighthouse telemetry recovery sample|label|report` (`internal/cli/telemetry_recovery.go`) writes and prints them; `report.ComponentsReport.Validation` (`internal/telemetry/report/validation.go`) reads them for the Telemetry tab.
- **Telemetry sources (#793).** Three sources, in this order of precedence: OTel (the harnesses' own telemetry, #821), then agentsview (transcripts of Codex and OpenCode, `internal/agentsview`), then the own transcript parser (`internal/telemetry/transcript`, Claude Code only). A source lower in the list fills in only what the ones above it do not deliver. The parser is frozen: no new harness, bugs still get fixed, and there are two deliberate extensions: the scope-drift counts `Entry.Signals` (#855), and `Message.Skill`, `Message.Agent` and `Entry.Prompt` (#1265), the latter because only the transcript shows which skill a message ran in; it stays as the safety net for Claude Code on a host without agentsview. Only `codex` and `opencode` are read through agentsview. The stored `source_status` and the coverage lines derived from it show per repo what a pass found; an agentsview error is a status line, never a failed Claude transcript.
  - Only the transcript source writes `skill_usage`, the tokens and cost per skill (migration 0053, local, not synced): one row per run or session, model and skill, `''` for the rest. A skill window is flat, a subagent counts for the skill running when it started, and the fixed cost of resent skill text is not apportioned ([telemetry-bronnen](../telemetry-bronnen.md#tokens-en-kosten-per-skill-1265)).
  - The OTel pass of `collect` (`internal/cli/telemetry_collect_otel.go`, package `internal/telemetry/otel`) runs only with `[telemetry] otel_dir` in `host.toml`: it reads the OTLP/JSON files of a local collector offset-aware, keeps them in `otel_files` and `otel_events` (neither synced to the hub) and hands each session to `collect`. Precedence holds per owner (run or session): an owner with OTel usage gets usage from OTel alone, then agentsview, then the parser; the setup row stays with the source that wrote it first. Interactive sessions are cut into time windows per chain part from the sidecar of `session-chain-check` (#826): usage gets `usage.chain_part`, Components counts it, and a session without a chain skill counts under the trajectory of its branch without a chain part, with the reason in Coverage.
  - Plan and spec reviews through Codex reach this pass because `review-run` starts Codex with OTel pointed at the local collector ([core.md](core.md)). The coverage line `review_costs` is measured, with the number of rows, once `usage` holds a priced `plan_review` or `spec_review` row of a Codex session in the filtered repo, and not measured otherwise (`reviewCostsLine`, `internal/telemetry/report/coverage.go`).
  - Decision and known limits in [telemetry-bronnen](../telemetry-bronnen.md). The agentsview pass also writes the `agentsview.health_grade` and `agentsview.friction` scores of closed sessions (#832, migration 0048, [scores.md](../scores.md#de-scores-agentsview-832)); the coverage response carries them as `agentsview_sessions` (omitempty, built in `internal/telemetry/report/agentsview_signals.go` from the score records joined on `sessions`, the 50 most recently scored, following the repo filter). The entries carry no `trajectory_id`: agentsview sessions are stored `harness_not_linked`, so the trajectory detail never sees them. The transcript parser stays frozen.

## Invariants

- The telemetry endpoints read through a live read-only connection (`mode=ro`, never `immutable`, no
  migration): a write is refused, a row written after the open is visible, and a database that is
  not migrated gives a coverage message instead of a 500,
  `internal/store/store_test.go:TestOpenReadOnlyLiveRefusesWrites`,
  `internal/store/store_test.go:TestOpenReadOnlyLiveSeesLaterWrites` and
  `internal/server/telemetry_test.go:TestTelemetryUnmigratedDatabaseIsCoverageNotError`.
- Coverage shows the origin per month (#827), from `sessions` rows only: `sessions_otel_YYYY-MM`, `sessions_fallback_YYYY-MM` and `sessions_otel_incomplete_YYYY-MM`, never `0` without `otel_events` ([telemetry-bronnen](../telemetry-bronnen.md)),
  `internal/telemetry/report/coverage_origin_test.go:TestOriginCoveragePerMonth` and `internal/telemetry/collect/process_otel_test.go:TestIncompleteOtelVisibleInCoverage`.
- Only a terminal session writes a `HUMAN` recovery label: `label` refuses when stdin is not a
  terminal, and no other command records `recovered.label`,
  `internal/cli/telemetry_recovery_test.go:TestRecoveryLabelRefusesPipe`.
- Every telemetry endpoint reads the same filters (repo, route, size, PR size, area, model, harness),
  `internal/server/telemetry_test.go:TestTelemetryFiltersAreParsedOnEveryEndpoint`.
- A measurement that is missing is `null` and shown as "not measured", never `0`: an unpriced usage
  row gives no cost, an empty group no value, and every measure carries its own `n`; a group under
  five trajectories is grey, `internal/telemetry/report/load_test.go:TestLoadCostIsNilForUnpricedRow`,
  `internal/telemetry/report/components_test.go:TestComponentsEmptyGroupHasNullNotZero`,
  `internal/telemetry/report/components_test.go:TestComponentsPerMeasureN` and
  `web/src/components/telemetry/telemetry.test.tsx`.
- A comparison block says `correlation` unless every group is pure and at least one is a
  `variant:` group (then `assigned`); the label is computed in Go and shown inside the block,
  `internal/telemetry/report/label_test.go:TestComparisonLabel`,
  `internal/telemetry/report/components_test.go:TestComponentsLabelCorrelationAndAssigned` and
  `web/src/components/telemetry/telemetry.test.tsx`.
- Roborev findings are indexed in `findings` with `reviewer_source` `roborev` and component
  `pr_review`; the telemetry component block counts them in one group, not as a comparison, because
  roborev writes no `review_runs` row,
  `internal/telemetry/report/components_test.go`.
- The trajectory detail shows keys, severity, decision and `record_path` of findings, never text of
  a review or transcript,
  `internal/telemetry/report/detail_test.go:TestLoadDetailListsFindingsWithoutContent`.
- Plan and spec review compare only trajectories after the first linked review of that component in
  the repo; earlier ones are counted in coverage, not in "without",
  `internal/telemetry/report/components_test.go:TestComponentsCohortExcludesEarlierPlans`.
