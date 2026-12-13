# Lighthouse's eigen kwaliteitstelemetrie (baseline, main op 2026-12-09)

Scope: what the Telemetry tab of `lighthouse serve` measures, how each number is computed, the data
model behind it, the design decisions of milestone #12, and how far it is from an OpenTelemetry
export. Read-only research on the main checkout (HEAD `c25c86263`). Source links are relative to
this file; line numbers are in the link text.

## 1. What does the Telemetry tab show, and how is each measure computed?

### Takeaway
The tab compares *chain components* (plan_review, spec_review, lane, model, harness) over
*trajectories* (one repo + issue, from issue to merge to 7 days after merge). Per group it shows
Found, Adopted, Cost, Recovered, Recovery items, Questions, Active and Human wait. All aggregation
happens in Go over SQLite; the React UI only draws. The unit of analysis is the trajectory, not
the LLM call: Found/Adopted come from review-record files, Cost from token counts in Claude Code
transcripts times a price table, Recovered from git history and forge issues after merge.

### Cited Findings

**Layout and filters**
- Four parts: Components, Timeline, Trajectories, Coverage. A filter bar (repo, route, plan size,
  PR size, area, model, harness) applies fully to Components and Trajectories; Timeline and
  Coverage only take repo. UI texts are English — [docs/telemetry-ui.md:11-15](../../../../../docs/telemetry-ui.md)
- The tab only reads the database via a read-only connection; it reads no forge and writes
  nothing — [docs/telemetry-ui.md:3-7](../../../../../docs/telemetry-ui.md); `store.OpenReadOnlyLive` in
  [internal/cli/serve.go:209](../../../../../internal/cli/serve.go)
- Components blocks in fixed order: `plan_review`, `spec_review` (toggle: with vs without review),
  `lane` (`sdd` vs `native`), `model`, `harness` (one group per value), then `task_review`,
  `final_review`, `pr_review`, `test_gate` as *unmeasured* blocks with a reason only —
  [internal/telemetry/report/components.go:143-169](../../../../../internal/telemetry/report/components.go)

**Found** (review blocks only; `n/a` elsewhere)
- Found = reviews of that component with `finding_count > 0` / all reviews of that component in the
  group. Aborted reviews count — [components.go:324-358](../../../../../internal/telemetry/report/components.go)
- Source: `review_runs.finding_count`, one row per finished plan/spec review record, written by
  `lighthouse review-index` (also run automatically after `plan-review-record write`) —
  [docs/review-index.md:1-25](../../../../../docs/review-index.md)
- The review records themselves are files in the lighthouse data dir (`<data>/{plan,spec}-review`);
  the DB holds only path, hash, component, key, severity and decision, never content —
  [docs/review-index.md:1-6](../../../../../docs/review-index.md)

**Adopted**
- Adopted = findings with `decision = 'adopted'` / findings with a decision (`adopted` +
  `rejected`). `left_open` and no decision (`undecided`) are counted separately and shown under the
  block, not as rejected — [components.go:339-359](../../../../../internal/telemetry/report/components.go);
  [spec #379 §4](../../../../../docs/developer/planning/specs/2026-11-24-issue-379-telemetrie-ui-design.md)
- Decision mapping from the record: `accept`, `spec`, `minor_yes` -> `adopted`; `reject`,
  `minor_no` -> `rejected`; `accepted_open`, `defer` -> `left_open`; none (only on `aborted`) ->
  empty — [docs/review-index.md:109-111](../../../../../docs/review-index.md)
- The decision is the reviewing agent's/human's ruling in the adversarial review loop (Codex
  reviewer + Opus), recorded per finding, with `reviewer_source` (`codex`, `fallback`, `both`) and
  severity per reviewer — [migration 0017](../../../../../internal/store/migrations/0017_findings_reviewer.sql);
  [docs/review-index.md:90](../../../../../docs/review-index.md)
- Under each review block: number of findings, distribution by severity, `left_open`, `undecided`
  — [docs/telemetry-ui.md:24-26](../../../../../docs/telemetry-ui.md)

**Cost**
- Cost = median of trajectory cost over *closed* trajectories of the group, with `cost_kind`
  (`estimate`, `quota`, `actual`, or `mixed`) — [components.go:276-315](../../../../../internal/telemetry/report/components.go)
- Trajectory cost = sum of `usage.cost` over all runs and sessions; NULL if there are no usage rows
  or any row is unpriced ("a partly priced sum is too low") —
  [internal/telemetry/report/load.go:41-44, 266-280](../../../../../internal/telemetry/report/load.go);
  [spec #379 §4](../../../../../docs/developer/planning/specs/2026-11-24-issue-379-telemetrie-ui-design.md)
- Cost is always an *estimate*: tokens (input, output, cache read, cache write 5m/1h) times
  `internal/telemetry/prices.toml` (USD per million tokens, rows with `as_of` "valid from", source
  = Anthropic pricing page). An unpriced model id (e.g. alias `sonnet`) gives NULL, never a guess;
  the Haiku 5.5 long-prompt tier is not modelled, so estimates for prompts >100k are too low —
  [internal/telemetry/prices.toml:1-40](../../../../../internal/telemetry/prices.toml);
  [docs/install.md:513-526](../../../../../docs/install.md)
- Review cost is fixed *not measured* ("review costs: not recorded"): Codex output has no tokens and
  the collector reads only Claude transcripts — [docs/telemetry-ui.md:79-80](../../../../../docs/telemetry-ui.md);
  [spec #379 Niet-doelen](../../../../../docs/developer/planning/specs/2026-11-24-issue-379-telemetrie-ui-design.md)
- Timeline puts cost in the ISO week of `usage.recorded_at` (collection time), not of the work; a
  first collect over old transcripts puts all earlier cost into one week (known limitation) —
  [docs/telemetry-ui.md:37-42](../../../../../docs/telemetry-ui.md)

**Recovered / Recovery items (after merge)**
- Recovered = share of closed trajectories with at least one PR whose recovery status is
  `recovered`; Recovery items = mean number of recovery items per closed trajectory —
  [components.go:287-317](../../../../../internal/telemetry/report/components.go)
- A recovery item is, inside the window `(merged_at, merged_at + 7 days]`: (a) a default-branch
  commit whose subject starts `fix:`/`fix(` and touches at least one file the squash-merge commit
  touched (`fix`); (b) same with `Revert "`/`revert:`/`revert(` (`revert`); (c) an issue labelled
  `bug`, created in the window, that names `#<pr>` in title or body (`bug_issue`) —
  [internal/telemetry/recovery.go:18-174](../../../../../internal/telemetry/recovery.go);
  [docs/install.md:454-460](../../../../../docs/install.md)
- Status is `open` while the window runs (even with items), then `recovered` or `none`; closed rows
  are never re-measured — [recovery.go:79-133](../../../../../internal/telemetry/recovery.go)
- Also stored: `fixpr_rounds` = dispatcher `fix-pr` runs that started before merge (pre-merge
  repair, interactive fixes not counted) — [docs/install.md:469-471](../../../../../docs/install.md)
- Written by `lighthouse measure-recovery --repo-dir <path> [--days 14]`, manually, from cron or as
  scheduled job `measure-recovery`; GitHub only (GitLab cannot list merged PRs) —
  [docs/install.md:444-475](../../../../../docs/install.md);
  [internal/telemetry/recovery/recovery.go:48-118](../../../../../internal/telemetry/recovery/recovery.go)
- The same run records trajectory traits used as filters: route (gate from the triage comment
  marker), area (from the label with `[labels] area_prefix`), PR size in code lines (classed
  below/above `roborev.Threshold`) — [docs/install.md:476-487](../../../../../docs/install.md);
  [internal/telemetry/report/classify.go:42-48](../../../../../internal/telemetry/report/classify.go)
- Recovery is *not* an acceptance-criteria re-check: no code under `internal/telemetry` reads AC,
  reopen events or issue verification (grep for reopen/acceptance/criteri returns nothing). The AC
  re-check after merge lives in the `lighthouse-close-issue` skill (entry C: check evidence after
  merge, reopen if it does not hold), outside telemetry — grep result; skill description in session
  context.

**"Closed" trajectory (population for Cost and outcomes)**
- Closed = at least one `recoveries` row and none `open`; closing moment = latest `merged_at`. Running
  trajectories and those without a recovery measurement are excluded and counted under each block
  (`running`, `no_recovery`) — [load.go:282-301](../../../../../internal/telemetry/report/load.go);
  [components.go:245-264](../../../../../internal/telemetry/report/components.go)

**Questions, Active, Human wait**
- Questions = median of `question` events per closed trajectory with a run or session, from two
  sources: dispatcher runs (`run_id`, written by `internal/dispatch/apply_events.go`) and
  `AskUserQuestion` tool uses in closed interactive sessions (only kind, ref
  `<session>:<tool_use_id>` and time stored, never text) —
  [load.go:595-612](../../../../../internal/telemetry/report/load.go);
  [internal/dispatch/apply_events.go:28-42](../../../../../internal/dispatch/apply_events.go);
  [docs/install.md:540-546](../../../../../docs/install.md)
- Active and Human wait = medians (hours in UI, seconds in API) from a per-trajectory timeline that
  gives every moment exactly one cause: `active`, `human`, `usage`, `ci_review`, `pickup`,
  `unexplained`, with precedence so parallel runs never count twice —
  [internal/telemetry/timeline.go:3-35](../../../../../internal/telemetry/timeline.go)

**Grouping rules**
- Review blocks: only trajectories with a plan (`plan_tasks` set). *With* = has a linked review of
  that component; *without* = none and created at/after the cohort start (first linked review run
  of that repo+component); otherwise `before_cohort` (outside) —
  [components.go:175-199](../../../../../internal/telemetry/report/components.go);
  [load.go:105-146](../../../../../internal/telemetry/report/load.go)
- Lane: from skills loaded in the transcript — `superpowers:subagent-driven-development` -> `sdd`,
  `superpowers:executing-plans` -> `native`; mixed/unknown outside —
  [internal/telemetry/transcript/setup.go:188-198](../../../../../internal/telemetry/transcript/setup.go)
- Model = dominant model by cost (else by tokens); harness = the one harness of the trajectory,
  `mixed` if more than one (then outside) —
  [load.go:242-264](../../../../../internal/telemetry/report/load.go);
  [classify.go:100-138](../../../../../internal/telemetry/report/classify.go)
- Plan size classes from plan task count: small <=3, medium <=8, large >8 —
  [classify.go:14-32](../../../../../internal/telemetry/report/classify.go)
- Every block has a label: `correlation` ("Observed, not caused: reviews run more often on hard
  issues.") unless every group is pure in assignment and at least one is `variant:` (then
  `assigned`, "Assigned by lighthouse") —
  [internal/telemetry/report/label.go:11-40](../../../../../internal/telemetry/report/label.go)
- Missing = *not measured* with a reason, never 0; n < 5 shown grey with "too few
  trajectories/reviews/decided findings" —
  [docs/telemetry-ui.md:71-77](../../../../../docs/telemetry-ui.md);
  [web/src/components/telemetry/MeasureCell.tsx:4-33](../../../../../web/src/components/telemetry/MeasureCell.tsx)

**Trajectories, detail, coverage**
- Trajectory list sortable on repo, issue, size, cost, recovery; detail (`#telemetry/trajectory/<id>`)
  shows runs and sessions with tokens and cost per model, reviews with findings, other findings
  (e.g. SDD ledger), recovery measurements, events, time per cause. Of a finding only component, key,
  severity, decision, record path — no text — [docs/telemetry-ui.md:43-49](../../../../../docs/telemetry-ui.md)
- Coverage lists every measurement gap with count and reason (unlinked sessions/review records per
  reason, trajectories without setup/cost/route/area/PR size, runs without setup, open sessions) plus
  fixed unmeasured lines: `task_review`, `final_review`, `pr_review`, `test_gate`, `review_costs`,
  `harness_codex`, `harness_opencode` —
  [internal/telemetry/report/coverage.go:135-158](../../../../../internal/telemetry/report/coverage.go)

**Scale of real data (live DB on the work host, 2026-12-06)**
- `trajectories` 366 (142 with `plan_tasks`); `usage` 1331 rows, 204 with `run_id`; per model opus
  930, sonnet 356, haiku 44, fable 1, all `cost_kind = estimate`; 957 ended runs without setup,
  nearly all from before the first collect on 2026-11-25 —
  [issue #584 verification comment](https://github.com/CorneeldH/lighthouse/issues/584)

### Inferences
- Found/Adopted are *evaluation outcomes of an agent's review step*, judged inside the workflow
  (adversarial reviewer + adjudication), not by an LLM-as-judge over traces. Recovered is a
  *lagging, deterministic outcome signal* derived from git and forge, 7 days after merge.
- None of the four headline measures is request-level: they aggregate per trajectory (issue)
  and per component group. Only token/cost inputs are per message.
- The statistics are deliberately modest: medians, ratios, a min-n of 5, and an explicit
  correlation-vs-assigned label instead of significance tests (the separate `compare-reviewers`
  report adds a Wilson interval — [docs/review-index.md:152-160](../../../../../docs/review-index.md)).

### Gaps
- No measured screenshot values or per-component results were read; the live DB is on another host.
- `final_review`, `pr_review` (roborev), `test_gate` and review cost have no source at all.

## 2. Data model and storage

### Takeaway
One SQLite file, `lighthouse.db` (pure-Go `modernc.org/sqlite`), shared by serve, tick and the
telemetry writers, with numbered migrations. The central key is `trajectories (repo, issue)`.
Everything else hangs off it: runs (dispatcher), sessions (interactive), setups, usage, findings,
review_runs, recoveries, recovery_items, trajectory_events. Each telemetry row carries provenance
`(source, source_id, recorded_at)` and writers are idempotent.

### Cited Findings
- Driver `modernc.org/sqlite v1.63.0` — [go.mod:14](../../../../../go.mod)
- Migration 0010 creates `trajectories (id, repo, issue, created_at, UNIQUE(repo, issue))`, adds
  `runs.trajectory_id` and `runs.assignment` (`standard` | `shadow:<x>` | `variant:<k>=<v>`), and
  tables `sessions`, `setups`, `usage`, `findings` —
  [0010_telemetry.sql:1-83](../../../../../internal/store/migrations/0010_telemetry.sql)
- `sessions`: source, source_id, repo, harness, session_key, transcript_path, branch,
  trajectory_id, `link_basis` (`branch`|`transcript`), `unlinked_reason` (`main_only`,
  `no_issue_branch`, `no_issue_number`), assignment, started_at, ended_at — [0010:13-31](../../../../../internal/store/migrations/0010_telemetry.sql)
- `setups` (one per run or session): model, effort, harness, harness_version,
  superpowers_version, lighthouse_version, pack_version, skills_hash, lane (0013), prompt_hashes
  and controller_settings JSON (0018); `setup_switches` records model/reviewer changes within a
  run (e.g. Codex -> Opus fallback) —
  [0013_deployment.sql](../../../../../internal/store/migrations/0013_deployment.sql);
  [0018_setups_deployment.sql](../../../../../internal/store/migrations/0018_setups_deployment.sql)
- `usage` (per run or session per model): input, output, cache_read, cache_write tokens, cost,
  cost_kind — [0010:46-59](../../../../../internal/store/migrations/0010_telemetry.sql)
- `findings`: trajectory_id, run_id/session_id, component, finding_key, severity, decision,
  record_path, record_sum, plus reviewer_source, severity_codex, severity_fallback (0017),
  linked_by (0019) — [0010:61-73](../../../../../internal/store/migrations/0010_telemetry.sql)
- `review_runs` (0014, rebuilt 0019): one row per finished review record — component
  (`plan_review`|`spec_review`), record_path/sum, ran_at, outcome (`converged`, `round_limit`,
  `aborted`), finding_count, review_mode, reviewers JSON, assignment, assignment_applied,
  linked_by, unlinked_reason (`no_trajectory`, `no_repos`, `no_repo`, `no_issue`,
  `issue_conflict`). 0014 also adds `trajectories.route`, `.area`, `recoveries.code_lines` —
  [0014_review_runs.sql](../../../../../internal/store/migrations/0014_review_runs.sql);
  [0019_review_links.sql](../../../../../internal/store/migrations/0019_review_links.sql)
- `recoveries (trajectory_id, pr, merged_at, window_end, status, fixpr_rounds)` and
  `recovery_items (recovery_id, kind fix|revert|bug_issue, ref, at)` —
  [0011_recovery.sql](../../../../../internal/store/migrations/0011_recovery.sql)
- `trajectory_events (trajectory_id, run_id|session_id, kind question|answer|done, ref, at)` —
  [0012_trajectory_events.sql](../../../../../internal/store/migrations/0012_trajectory_events.sql)
- `trajectories.assignment` and `experiment_id` (0015): explore/exploit arm fixed at first claim —
  [0015_assignment.sql](../../../../../internal/store/migrations/0015_assignment.sql)
- Provenance `(source, source_id, recorded_at)` unique on `(source, source_id)` on every telemetry
  row; writers idempotent (`INSERT … ON CONFLICT DO NOTHING`) —
  [docs/install.md:410-425](../../../../../docs/install.md);
  [spec gegevensmodel](../../../../../docs/developer/planning/specs/2026-11-19-telemetrie-gegevensmodel-design.md)

**How a trajectory is linked, issue -> merge -> recovery**
- Dispatcher runs: `Take` links every issue run to its trajectory when it claims the run —
  [docs/install.md:418-420](../../../../../docs/install.md)
- Interactive session: whole session to one trajectory or none. Lines on the default branch don't
  count; the `issue-<N>` branch with most lines wins (basis `branch`); fallback: the issue number
  the transcript names most (basis `transcript`); else an unlinked reason —
  [docs/install.md:427-438](../../../../../docs/install.md);
  [internal/telemetry/link.go:1-40](../../../../../internal/telemetry/link.go)
- Review records: record schema 6 carries `trajectory {repo, issue}`; older records are derived
  via `reviewed_sha`/plan path in git history and issue from `chain_key`, `issue_spec` or the
  squash commit subject, with `linked_by` showing the derivation —
  [docs/review-index.md:27-58](../../../../../docs/review-index.md)
- Merge and recovery: PR -> issue via head branch `issue-<nr>-…`; merge commit = squash commit with
  `(#<pr>)` in subject — [docs/install.md:454-468](../../../../../docs/install.md)
- Scheduled runs have no issue and so no trajectory — [docs/install.md:439-441](../../../../../docs/install.md)

**Writers**
- `lighthouse telemetry collect [--repo-dir] [--db] [--since-last] [--dry-run]` parses Claude Code
  JSONL transcripts under `~/.claude/projects` (plus subagent files), de-duplicates usage per
  `message.id`, derives setup and lane, writes questions/answers —
  [internal/cli/telemetry_collect.go:71-110](../../../../../internal/cli/telemetry_collect.go);
  [docs/install.md:488-526](../../../../../docs/install.md);
  [spec #375](../../../../../docs/developer/planning/specs/2026-11-24-issue-375-inzet-kosten-tokens-design.md)
- SessionStart hook `telemetry-collect-check` writes a version observation sidecar and starts
  `lighthouse telemetry collect --since-last` detached; never blocks, never opens the DB —
  [internal/hooks/telemetrycollectcheck.go:23-44](../../../../../internal/hooks/telemetrycollectcheck.go)
- `tick` collects controller runs from the workplace's raw transcript bytes, open runs at most
  hourly — [docs/install.md:556-560](../../../../../docs/install.md)
- `lighthouse review-index` (findings, review_runs) and `lighthouse measure-recovery` (recoveries,
  traits) — [docs/telemetry-ui.md:86-103](../../../../../docs/telemetry-ui.md)

### Inferences
- The model is a normalised relational star around the trajectory, chosen over a single event table
  with JSON payloads (option B rejected: "every UI question becomes JSON parsing") —
  [spec gegevensmodel, Aanpakken](../../../../../docs/developer/planning/specs/2026-11-19-telemetrie-gegevensmodel-design.md).
  That is the opposite of OTel's span/event shape; an exporter would have to flatten it.
- The `trajectory` (repo+issue) corresponds to what trace tools call a session/thread at best, but
  it spans days, many processes, several harness sessions and post-merge activity by other people.

### Gaps
- No retention or redaction policy exists; it is listed as open in the milestone pitch ("Hoe lang
  transcriptinhoud en afgeleide records bewaard blijven…") — [milestone #12](https://github.com/CorneeldH/lighthouse/milestone/12)

## 3. Milestone "Telemetrie: wat voegt elk onderdeel toe": issues and decisions

### Takeaway
Milestone #12 has 0 open and 19 closed items (issues + PRs) but is still in state *open* on GitHub
(not closed, contrary to the brief). Nine issues, built 2026-11-19 to 2026-12-07. Key design
choices: trajectory as unit; one store (`lighthouse.db`), review records stay files; estimate cost
from tokens x price table; correlation label on every comparison; no automatic changes; Codex and
OpenCode out of scope.

### Cited Findings
- State: `open`, open_issues 0, closed_issues 19 — `gh api repos/{owner}/{repo}/milestones` (run
  2026-12-09); [milestone #12](https://github.com/CorneeldH/lighthouse/milestone/12)
- Issues: #373 data model (closed 2026-11-19), #375 setup/lane/cost/tokens (11-24), #376 review
  findings to trajectory (11-21), #377 recovery after merge (11-21), #378 human work and wait time
  (11-24), #379 Telemetry UI (11-25), #380 version change as timeline marker (11-25), #574 link old
  review records (12-07), #584 verify after a week of real work (12-06) — `gh issue list --milestone`
- Question it answers: "hoeveel voegt een onderdeel toe, en wanneer? Vangt de planreview iets, bij
  welke plangrootte, met welk model, en wat kost hij?" — [milestone #12 description](https://github.com/CorneeldH/lighthouse/milestone/12)
- Pitch risks: reading correlation as cause ("een review draait juist bij lastige issues"); a second
  store; silently dropped unlinked sessions; costs not always dollars (estimate, quota, actual kept
  apart); dependence on kenn-forge, Codex, roborev — [milestone #12](https://github.com/CorneeldH/lighthouse/milestone/12)
- No-gos: no second store; Codex/roborev/kenn-forge not required; no automatic change to model,
  skill or config; no product monitoring; no Codex or OpenCode sessions as source — [milestone #12](https://github.com/CorneeldH/lighthouse/milestone/12)

**Rejected alternatives / metrics and why**
- Data model: single event table with JSON payload rejected (UI queries become JSON parsing, checks
  move to Go); wide columns on `runs` rejected (no room for multiple findings per run or usage per
  model); per-(cwd,branch) session segments rejected ("eenvoud weegt zwaarder") —
  [spec gegevensmodel:75-99](../../../../../docs/developer/planning/specs/2026-11-19-telemetrie-gegevensmodel-design.md)
- Cost source: tokens x price table (`estimate`) chosen over quota share of the 5h/week window
  (`quota`: "niet eerlijk toe te rekenen bij parallelle sessies") and over both. Actual billed cost
  not measured: user is on a subscription; `total_cost_usd` exists only in the `claude -p` JSON
  envelope. In-transcript `cost-state` lines rejected as source (in ~half of transcripts, not
  splittable per run window) —
  [spec #375:30-40, 58-66, 96-104](../../../../../docs/developer/planning/specs/2026-11-24-issue-375-inzet-kosten-tokens-design.md)
- Collection trigger: SessionEnd hook rejected (does not fire on a killed session); chosen: collect
  command + tick job + background catch-up at SessionStart — [spec #375:106-113](../../../../../docs/developer/planning/specs/2026-11-24-issue-375-inzet-kosten-tokens-design.md)
- UI architecture: aggregation in Go chosen over raw rows to React (harder to test, payload grows)
  and over CLI-first report (AC needed timeline and drilldown) —
  [spec #379 Aanpak](../../../../../docs/developer/planning/specs/2026-11-24-issue-379-telemetrie-ui-design.md)
- Review cost: explicitly a non-goal, shown as not measured (Codex output has no tokens) —
  [spec #379 Niet-doelen](../../../../../docs/developer/planning/specs/2026-11-24-issue-379-telemetrie-ui-design.md)
- `task_review` (SDD ledger) not compared: ledger reaches the DB only through manual `review-index
  --ledger`, is deleted at end of the SDD run, has no per-task review unit and no adopted decision;
  "a comparison would measure who indexed the ledger" —
  [components.go:134](../../../../../internal/telemetry/report/components.go)
- Anti-goals: a comparison that looks causal; a missing measure shown as 0; transcript or review
  content in the UI; a UI that writes —
  [spec #379 Anti-doelen](../../../../../docs/developer/planning/specs/2026-11-24-issue-379-telemetrie-ui-design.md)
- Version changes (#380) are derived from `setups`, not stored; a stored `version_changes` table and
  a separate `telemetry changes` command plus job were rejected —
  [spec #380:41-56](../../../../../docs/developer/planning/specs/2026-11-24-issue-380-versiewissel-design.md)
- Follow-up milestone #14 "Explore/exploit: lighthouse stelt zichzelf bij" (3 open, 6 closed) adds
  deterministic assignment of trajectories to `variant:<component>=<choice>` arms (hash of repo+issue
  under `share`, `sample` cap, intention-to-treat on fallback) —
  [docs/install.md:589-640](../../../../../docs/install.md);
  [spec #388 Uitkomstmaten:133-145](../../../../../docs/developer/planning/specs/2026-11-24-issue-388-explore-exploit-design.md)
- #388 No-go: "Geen tweede telemetrie-opslag of tweede dashboard: vergelijkingen leven in
  `lighthouse.db` en in hun issue" — [spec #388:342-347](../../../../../docs/developer/planning/specs/2026-11-24-issue-388-explore-exploit-design.md)
- #584 verification found real bugs: controller-run sidecars written to a read-only mount (all 148
  run setups had NULL versions), missing prices, no re-pricing of rows whose transcript was gone;
  all fixed in #652 — [issue #584](https://github.com/CorneeldH/lighthouse/issues/584)

### Inferences
- The "no second store / no second dashboard" no-go is the strongest internal argument against
  adopting Langfuse/Phoenix/Opik *as store*; an OTel export *from* `lighthouse.db` would not violate
  it, but a tool that becomes the place of comparison would.
- Multi-arm experiments with assignment labels already exist in-house; this overlaps the
  "experiments/datasets" features of external eval tools, but on trajectories, not prompts.

### Gaps
- PR numbers of the 19 closed items were not enumerated individually.

## 4. OpenTelemetry: existing export/import, and what would map

### Takeaway
There is no OTel/OTLP code in lighthouse: no exporter, no receiver, no OTel dependency. Telemetry
ingests Claude Code JSONL transcripts with an own parser, not Claude Code's OTel stream. The only
OTel mention in code-adjacent docs is passing the user's `env` (so the user's own `OTEL_*`
variables keep working) to triage judge processes. Token/cost/model/session data would map onto
OTel GenAI attributes; findings, adoption, trajectory traits, assignment and post-merge recovery
have no request-level home.

### Cited Findings
- Grep over `*.go`, `*.ts(x)`, `*.md`, `*.toml`, `*.sh`, `go.mod` for `otel|otlp|opentelemetry|gen_ai`
  finds no implementation; hits are only `openTelemetryDB` (a test helper name in
  `internal/store/migrate_test.go`), planning docs and research notes — grep run 2026-12-09
- Triage spec: lighthouse copies `env` from `~/.claude/settings.json` onto the judge process "Zo
  blijven de OTEL-telemetrie-variabelen gelden" — i.e. Claude Code's own OTel, configured by the
  user, keeps flowing to wherever the user sends it; lighthouse does not read it —
  [spec triage-leesgrens:112-117](../../../../../docs/developer/planning/specs/2026-11-01-triage-leesgrens-design.md)
- Ingest is Claude Code only: `harnessName = "claude-code"`; transcripts found under
  `~/.claude/projects` — [internal/telemetry/collect/process.go:15-22](../../../../../internal/telemetry/collect/process.go);
  [internal/transcripts/transcripts.go](../../../../../internal/transcripts/transcripts.go)
- Codex and OpenCode: "no source" until Explore/exploit; #389 (open) asks Codex/OpenCode sessions as
  trajectory source — [coverage.go:154-155](../../../../../internal/telemetry/report/coverage.go);
  [issue #389](https://github.com/CorneeldH/lighthouse/issues/389)
- Open #793 (2026-12-08): keep the own transcript parser or read raw sessions from agentsview (which
  reads Codex too). Lighthouse keeps the domain linking (session -> issue/trajectory, run,
  assignment, findings) either way; agentsview's stable API/schema/versioning not yet researched —
  [issue #793](https://github.com/CorneeldH/lighthouse/issues/793)
- Earlier research: "de telemetrie staat in `lighthouse.db`. Een OTel-export zou openheid geven
  zonder lock-in; de conventies staan nog op 'Development'" —
  [2026-12-09-agentwerkplekken-openheid-per-laag.md:191](../../2026-12-09-agentwerkplekken-openheid-per-laag.md);
  OTel GenAI agent spans at Development status, conventions moved to `semantic-conventions-genai`
  repo (semconv v1.42.0) — [alternatieven_werkplekken.md:208](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/alternatieven_werkplekken.md)

### Inferences
Mapping, field by field (inference; attribute names follow the GenAI conventions as reported by the
earlier research, not re-verified here):
- **Maps naturally (request/session level):** `usage` rows -> token usage attributes per model
  (input, output, cache read, cache write); `setups.model`, `effort`, `harness`, `harness_version`
  -> resource or span attributes; `sessions` / `runs` -> one trace or root span per session/run
  with start/end; `trajectory_events` question/answer -> span events with timestamps;
  `setup_switches` -> events. `cost` + `cost_kind` has no settled standard attribute and would be a
  custom attribute (`lighthouse.cost.estimate_usd`, `lighthouse.cost_kind`).
- **Maps awkwardly:** the trajectory as a cross-process, multi-day unit. OTel has no native "issue"
  scope; options are a shared custom attribute (`lighthouse.trajectory.id`, `repo`, `issue`) on every
  span, or span links between session/run traces. Trace tools then group by that attribute (similar
  to a session/thread id).
- **Maps as evaluation, not as telemetry of a request:** `review_runs` (a review step: outcome,
  finding_count, reviewers, assignment) could be a span of an agent step; each `finding` with
  severity and decision resembles an evaluation/annotation/score attached to that span. Adoption is
  a human-or-agent judgement made later, so it would be an update or a separate event, which
  OTel spans (immutable after end) do not support well; eval platforms model this as scores
  attached after the fact.
- **Does not map to OTel at all:** post-merge recovery (`recoveries`, `recovery_items`) is measured
  up to 7 days after the last agent activity, from git commits and forge issues by anyone, and
  changes status from `open` to `recovered`/`none`. Trajectory traits (route, area, PR size, plan
  size), assignment arms and the Components aggregates (medians, ratios, correlation label, cohort
  rules, coverage gaps) are analysis outputs, not telemetry. These would stay in `lighthouse.db`,
  or be exported as late "score" records keyed by trajectory id, not as spans.
- **Lock-in assessment:** because `lighthouse.db` is the source of truth with stable provenance keys
  `(source, source_id)` and idempotent writers, a one-way OTLP exporter (spans per run/session with
  usage and setup attributes, plus trajectory id) is additive and keeps the no-second-store rule.
  The quality signals that make lighthouse distinctive (Found, Adopted, Recovered) would need a
  scores/annotations channel that is vendor-specific today (Langfuse scores, Phoenix annotations,
  Opik feedback scores), which is where lock-in could re-enter.
- Request-level detail (individual LLM calls, latency, tool calls, prompts) is *not* in the DB:
  the collector keeps tokens per model per run/session and drops content, so an export from the DB
  cannot reconstruct per-call spans; that would need Claude Code's own OTel stream or the
  transcripts.

### Gaps
- Whether Claude Code's native OTel events carry the git branch/cwd needed to link to a trajectory
  was not checked here (outside codebase scope).
- No spec or issue in the repo designs an OTel export; #793 is the closest open decision.

## 5. Web UI: serving, stack, filters, drilldown

### Takeaway
`lighthouse serve` is one Go process on `127.0.0.1:8127` that serves a huma (OpenAPI) JSON API and
an embedded React 19 + Vite + Tailwind/shadcn SPA from the same address; telemetry is one tab
(`#telemetry`) reading five GET endpoints. No auth (local/tailnet boundary).

### Cited Findings
- Default address `127.0.0.1:8127`; "the API and the web UI on one address" —
  [internal/cli/serve.go:37-72](../../../../../internal/cli/serve.go)
- SPA embedded via `//go:embed all:dist placeholder` —
  [internal/web/web.go:1-12](../../../../../internal/web/web.go)
- Stack: React 19.3, Vite, TanStack Query, base-ui, shadcn, Tailwind 4, orval-generated client from
  OpenAPI, Vitest and Playwright e2e (with a seeded fixture DB) —
  [web/package.json](../../../../../web/package.json);
  [docs/architecture/server.md:31-32](../../../../../docs/architecture/server.md)
- Endpoints via huma: `GET /api/telemetry/components`, `/timeline?repo=`, `/trajectories` (+
  `component`), `/trajectories/{id}`, `/coverage?repo=`; filter params repo, route, size, pr_size,
  area, model, harness — [internal/server/telemetry.go:80-140](../../../../../internal/server/telemetry.go);
  [docs/telemetry-ui.md:108-118](../../../../../docs/telemetry-ui.md)
- UI components: `ComparisonBlock`, `ComponentsView`, `CoverageView`, `FilterBar`, `MeasureCell`,
  `TelemetryTab`, `TimelineView`, `TrajectoryDetail`, `TrajectoryList` —
  [web/src/components/telemetry/](../../../../../web/src/components/telemetry/TelemetryTab.tsx)
- Design principle: "De logica zit in Go en is daar getest; de UI is dun" —
  [spec #379 Ontwerpprincipe](../../../../../docs/developer/planning/specs/2026-11-24-issue-379-telemetrie-ui-design.md)
- Earlier research: serve is read-mostly, no auth (tailnet boundary) —
  [lighthouse_intern.md:153](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/lighthouse_intern.md)

### Inferences
- Because the API is OpenAPI-described JSON, a second consumer (CLI per #769, or an exporter) can
  reuse the same aggregates without the UI.

### Gaps
- No CLI for the five read operations yet (#769 open).

## 6. Known limitations and open issues

### Takeaway
Main limits: only Claude Code transcripts; review cost and four components unmeasured; estimate cost
only; week attribution by collection time; correlational comparisons with small n; recovery
heuristic based on commit subjects and `bug` labels; GitHub only for recovery.

### Cited Findings
- Fixed *not measured*: review costs, `task_review`, `final_review`, `pr_review`, `test_gate`,
  Codex and OpenCode harness — [docs/telemetry-ui.md:71-84](../../../../../docs/telemetry-ui.md)
- Timeline cost week = `recorded_at` of collection, not work week — [docs/telemetry-ui.md:39-42](../../../../../docs/telemetry-ui.md)
- Unlinked review records can pollute the *without* group; cohort start shifted to end of September
  after linking old records; linking old records raises `no_setup`/`no_usage` gaps —
  [docs/telemetry-ui.md:57-69](../../../../../docs/telemetry-ui.md)
- Side questions do not always land in the transcript and are under-counted; Haiku long-prompt
  pricing under-estimated — [docs/install.md:518-523](../../../../../docs/install.md)
- Recovery heuristic: only conventional `fix:`/`revert` subjects touching the same files, or
  `bug`-labelled issues naming `#<pr>`; interactive fix-pr rounds not counted; GitLab refused —
  [recovery.go:160-174](../../../../../internal/telemetry/recovery.go);
  [docs/install.md:454-475](../../../../../docs/install.md)
- `measure-recovery` does not run by itself; needs manual run, cron or scheduled job —
  [docs/install.md:447-449](../../../../../docs/install.md)
- Open issues: #793 own parser vs agentsview as source; #769 CLI for the five telemetry operations;
  #389 Codex/OpenCode as trajectory source; #643 run variant `plan_review=codex` and decide; #723
  learn from recurring review findings; #168 auto-recommendation once telemetry supports it; #620
  mutation tests as a measure of what a test adds (blocked) —
  `gh issue list --state open --search "telemetrie OR telemetry OR herstel OR trajecten"` (2026-12-09);
  [issue #793](https://github.com/CorneeldH/lighthouse/issues/793);
  [issue #769](https://github.com/CorneeldH/lighthouse/issues/769);
  [issue #389](https://github.com/CorneeldH/lighthouse/issues/389)

### Inferences
- The two biggest blind spots relative to external tracing tools are per-call visibility (latency,
  tool calls, prompts) and non-Claude harnesses; the two biggest strengths relative to them are
  outcome linkage to issue/PR/merge and post-merge recovery, which trace-centric tools do not
  measure out of the box.

### Gaps
- Not checked: whether the recovery heuristic has been validated against hand-labelled PRs (no
  issue or doc found claiming that).
