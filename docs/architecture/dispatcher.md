---
area: dispatcher
summary: "The tick: gathers, decides and applies runs per repo, in workplaces, within the brake, and merges deterministically."
packages:
  - internal/brakefaults
  - internal/contradiction
  - internal/cron
  - internal/decision
  - internal/designmetrics/...
  - internal/dispatch
  - internal/experiment
  - internal/meminfo
  - internal/mutation
  - internal/nodeapi
  - internal/nodeserve
  - internal/otelcollector
  - internal/pusher
  - internal/repoconfig
  - internal/review/compare
  - internal/runs
  - internal/scratch
  - internal/scheduled/...
  - internal/scopedrift
  - internal/telemetry
  - internal/telemetry/chainparts
  - internal/telemetry/collect
  - internal/telemetry/compare
  - internal/telemetry/otel
  - internal/telemetry/reading
  - internal/telemetry/realized
  - internal/telemetry/recovery/...
  - internal/telemetry/transcript
  - internal/telemetry/validation
  - internal/triage
  - internal/waitdate
  - internal/waitsweep
  - internal/workplace/...
---

# Dispatcher

<!-- lighthouse:begin architecture -->
| Unit | Description |
|---|---|
| [internal/brakefaults](../../internal/brakefaults) | Package brakefaults records the periods in which a brake stayed closed because a measurement failed, and tells a human which of them to look at. |
| [internal/contradiction](../../internal/contradiction) | Package contradiction reports open issues that contradict themselves, by fixed rules and without a model. |
| [internal/cron](../../internal/cron) | Package cron parses five-field cron expressions and finds the most recent scheduled slot at or before a moment, optionally thinned to every n-th week. |
| [internal/decision](../../internal/decision) | Package decision holds the decision points of the workflow route: the fixed question, the fixed answers and the allowed deciders of each point, the keys and objects that name a decision, and the parser of a human answer. |
| [internal/designmetrics](../../internal/designmetrics) | Package designmetrics measures design axes of a repository over time (duplication, imports, change amplification, hotspots) and writes the scores to lighthouse.db. |
| [internal/designmetrics/designmetricstest](../../internal/designmetrics/designmetricstest) | Package designmetricstest builds git fixtures for the design-metrics tests: a bare origin and a clone of it, with commits at fixed dates. |
| [internal/dispatch](../../internal/dispatch) | Package dispatch turns forge reads into the per-repo snapshot a tick decides on. |
| [internal/experiment](../../internal/experiment) | Package experiment decides whether a trajectory (repo + issue) takes part in an explore/exploit experiment. |
| [internal/meminfo](../../internal/meminfo) | Package meminfo reads available memory from a /proc/meminfo-shaped file and the memory pressure (PSI full avg60) from a /proc/pressure/memory-shaped file. |
| [internal/mutation](../../internal/mutation) | Package mutation reads a gremlins mutation report and derives the score and the kill matrix from it. |
| [internal/nodeapi](../../internal/nodeapi) | Package nodeapi is the wire contract between the tick and lighthouse serve on a kenn-forge node: the route paths, the version and the bodies both sides share. |
| [internal/nodeserve](../../internal/nodeserve) | Package nodeserve is the node-API of lighthouse serve on a kenn-forge node: what the tick does locally on self, serve does here for a run on this node. |
| [internal/otelcollector](../../internal/otelcollector) | Package otelcollector generates the configuration of the local OpenTelemetry collector (otelcol-contrib) that receives the harness telemetry, strips it down to what the ingest reads and writes it to <otel_dir>. |
| [internal/pusher](../../internal/pusher) | Package pusher is the deterministic step that pushes workflow changes for a controller run: the run's worktree is untrusted input, so every check reads the pusher's own bare clone. |
| [internal/repoconfig](../../internal/repoconfig) | Package repoconfig reads the parts of a served repository's lighthouse.toml that lighthouse tick needs: the forge slug, the board, and the [controller] table. |
| [internal/review/compare](../../internal/review/compare) | Package compare reads the review records for the first comparison of #573: what the second reviewer adds to the first. |
| [internal/runs](../../internal/runs) | Package runs keeps the run state of the dispatcher: which issue or schedule has an open run, and how often a trigger has been tried. |
| [internal/scheduled](../../internal/scheduled) | Package scheduled plans and describes scheduled runs: jobs the controller starts on a cron schedule instead of on an issue. |
| [internal/scheduled/archscan](../../internal/scheduled/archscan) | Package archscan is the scheduled job architecture-scan: a periodic, unattended scan of the architecture of a repository that leaves one decision issue. |
| [internal/scheduled/backlogsuggest](../../internal/scheduled/backlogsuggest) | Package backlogsuggest is the scheduled job backlog-suggest: per served repo it has the judge place the backlog issues in the open milestones (backlogjudge.Run), in the controller's process (scheduled.Direct). |
| [internal/scheduled/citestduration](../../internal/scheduled/citestduration) | Package citestduration is the scheduled job ci-test-duration: per served repo it reads the durations of the CI test jobs and opens one issue (marker on line 1, label ci-test-duration) for every job whose median duration is over ci.test_duration_warn_minutes. |
| [internal/scheduled/coconutaudit](../../internal/scheduled/coconutaudit) | Package coconutaudit is the scheduled job coconut-audit: per served repo it runs the coconut audit (internal/coconut), which measures per gate, skill, section and test what it ran and caught, and opens or updates one decision issue with the parts that propose to be pruned. |
| [internal/scheduled/dependabotrepair](../../internal/scheduled/dependabotrepair) | Package dependabotrepair is the scheduled job dependabot-repair: per served repo it opens one issue for every red Dependabot PR (marker on line 1, label dependabot-repair, board status Controller) so the controller starts a session that repairs it, keeps the marker on the PR's head SHA, and closes the issue when the PR is merged, closed or green. |
| [internal/scheduled/designmetrics](../../internal/scheduled/designmetrics) | Package designmetrics is the scheduled job design-metrics: per served repo it measures the design axes on origin/<default branch> (internal/designmetrics), stores the round in lighthouse.db, compares it with the basis round and, when an axis stands out or is stable, opens or updates one decision issue. |
| [internal/scheduled/issuecontradictions](../../internal/scheduled/issuecontradictions) | Package issuecontradictions is the scheduled job issue-contradictions: a weekly, unattended model run that reads the open issues and reports the contradictions between them that the fixed rules of package contradiction cannot see, in one decision issue. |
| [internal/scheduled/mapplanned](../../internal/scheduled/mapplanned) | Package mapplanned holds the parts of the map-planned job. |
| [internal/scheduled/maprefresh](../../internal/scheduled/maprefresh) | Package maprefresh is the scheduled job map-refresh: it keeps the codebase map (the documents a map command such as /lighthouse-gsd-map-codebase writes) fresh without a human deciding each period whether a refresh is worth it. |
| [internal/scheduled/mapreview](../../internal/scheduled/mapreview) | Package mapreview is the scheduled job map-review: it has a model hold the what and why of the catalog (docs/site/data/catalog.json) against the code each item's ref points at. |
| [internal/scheduled/measurerecovery](../../internal/scheduled/measurerecovery) | Package measurerecovery is the scheduled job measure-recovery: per served repo it runs the recovery measurement of `lighthouse measure-recovery` (recovery.Measure) on the repo's clone, in the controller's process and without an agent (scheduled.Direct). |
| [internal/scheduled/reflect](../../internal/scheduled/reflect) | Package reflect is the scheduled job reflect: it has a skill read what people asked of Claude in the sessions of a repository and which review findings keep coming back, and leaves one decision issue of candidate skills and lessons. |
| [internal/scheduled/safefs](../../internal/scheduled/safefs) | Package safefs holds the file operations of scheduled jobs that never follow a symlink the agent may have left in the work tree. |
| [internal/scheduled/scheduledtest](../../internal/scheduled/scheduledtest) | Package scheduledtest is test support for packages that exercise scheduled runs. |
| [internal/scopedrift](../../internal/scopedrift) | Package scopedrift classifies the files of a diff that fall outside what the plan and the spec name, the raw material of the scope.* scores. |
| [internal/scratch](../../internal/scratch) | Package scratch keeps the scratchpads of Claude Code sessions on disk: it holds their directory, tells whether a directory lives on tmpfs (RAM, lost at reboot), and removes what ended sessions left. |
| [internal/telemetry](../../internal/telemetry) | Package telemetry holds the data model logic for run and session telemetry. |
| [internal/telemetry/chainparts](../../internal/telemetry/chainparts) | Package chainparts is the one place that links a skill to the chain part (ketenonderdeel) it runs. |
| [internal/telemetry/collect](../../internal/telemetry/collect) | Package collect assigns transcript lines to runs and keeps the per-session sidecar of lighthouse and pack versions that the SessionStart hook writes and the collector reads. |
| [internal/telemetry/compare](../../internal/telemetry/compare) | Package compare holds the pure comparison of two readings of one session: the own transcript parser against agentsview. |
| [internal/telemetry/otel](../../internal/telemetry/otel) | Package otel reads the OTLP files that a harness writes and keeps track of how far each file has been read. |
| [internal/telemetry/reading](../../internal/telemetry/reading) | Package reading holds the source-neutral shape of one session as collect reads it: entries, messages and the folds over them (usage, set-up, lines, written files, questions). |
| [internal/telemetry/realized](../../internal/telemetry/realized) | Package realized judges whether a review finding was processed: whether the artefact section it names changed between the reviewed and the last version, or whether the decision refers to another issue. |
| [internal/telemetry/recovery](../../internal/telemetry/recovery) | Package recovery measures the recovery after merge of the PRs of a repo and records the traits of their trajectories. |
| [internal/telemetry/recovery/recoverytest](../../internal/telemetry/recovery/recoverytest) | Package recoverytest is test support for packages that exercise the recovery measurement: a narrow fake forge and a rig of a bare origin, a clone and a database. |
| [internal/telemetry/transcript](../../internal/telemetry/transcript) | Package transcript parses Claude Code session transcripts (JSONL) into de-duplicated per-message token usage. |
| [internal/telemetry/validation](../../internal/telemetry/validation) | Package validation checks the Recovered heuristic of the telemetry against labels given by hand, on a sample of merged PRs drawn per repo. |
| [internal/triage](../../internal/triage) | Package triage is the pure logic of lighthouse triage (spec 2026-11-01-triage-design). |
| [internal/waitdate](../../internal/waitdate) | Package waitdate reads and writes the date a blocked_external issue waits for. |
| [internal/waitsweep](../../internal/waitsweep) | Package waitsweep applies the wait dates of blocked_external issues on a tick: an until date that has passed releases the issue, a check_on date that has come asks for a look. |
| [internal/workplace](../../internal/workplace) | Package workplace is the dispatcher's view of a forge workspace: prepare one, start an agent in it, read its sessions, stop it and remove the workspace. |
| [internal/workplace/kennforge](../../internal/workplace/kennforge) | Package kennforge talks to the kenn-forge HTTP API. |
| [internal/workplace/kennforge/kennforgetest](../../internal/workplace/kennforge/kennforgetest) | Package kennforgetest holds the HTTP fakes of kenn-forge for tests: a fleet hub and a stateful forge. |
| [internal/workplace/local](../../internal/workplace/local) | Package local is the Workplace adapter that needs no Kenn-Forge: a git worktree and a detached `claude -p`. |
| [internal/workplace/workplacetest](../../internal/workplace/workplacetest) | Package workplacetest is the contract every workplace.Workplace adapter keeps. |

**Depends on:** [core](core.md), [init](init.md), [meta](meta.md), [packs](packs.md), [product](product.md), [questions](questions.md), [server](server.md), [usage](usage.md)

**Used by:** [core](core.md), [init](init.md), [meta](meta.md), [product](product.md), [questions](questions.md), [server](server.md), [settings](settings.md)
<!-- lighthouse:end architecture -->

## What it does

The dispatcher is the controller of `lighthouse tick`: it starts, resumes, merges and gives back issue runs and scheduled runs without anyone watching. Each tick builds one snapshot per served repo from the forge and the run state, decides on it with pure rules, and applies the decisions in a workplace. All starts pass the same brake (see the [glossary](../woordenlijst.md)). The tick also merges a finished PR itself, on the SHA it measured, and hands workflow changes to the workflow pusher, so no session ever holds merge rights or a token with `workflow` scope.

## Main flows
- **Gather, decide, apply.** `internal/dispatch` turns forge reads into a snapshot (`gather.go`, `snapshot.go`), decides per repo (`decide.go` and its `decide_*` siblings) and applies the actions (`apply.go`). The brake lives in `brake.go`, fed by the usage alarm and the PAUSE flag (usage area) and by `internal/meminfo`, and it keeps one slot free for milestone work. `internal/repoconfig` strictly reads the `[controller]` table of each served repo, with `config.UnknownKeyError` for an unknown key. Its `LenientSource` reads only kind, host and repo of `[forge]` and validates nothing (the zero `protocol.Source` for an unreadable file); `direction show` and `serve` build the links of a direction document with it. Its `Paths` also carries `taste_strategy` and `context_strategy` (empty when unset), the extra strategy documents of [richting](../richting.md).
- **The claim.** `internal/runs` keeps the run rows in the shared SQLite database: an open row is the claim, a trigger counts its attempts, and a run without run state is given back.
- **Scratchpads of Claude Code (#1255).** `internal/scratch` holds the scratchpad directory (`Dir`), the tmpfs check (`OnTmpfs`, over `/proc/self/mountinfo`) and the cleaner. `scratchHousekeeping` (`internal/cli/tick_scratch.go`) runs once per tick right after `tick.lock` and never fails it: `warnScratchTmpfs` warns, `cleanScratch` removes the directories of ended sessions without a change in 3 days. `Clean` works per session, not per directory: `session.go` joins the project directories of a session id with its scratchpad `s/<short id>`, a hash that Claude Code does not document, so an id that matches nothing is kept.
  - `ProcLiveness` calls a session Dead only when every running Claude Code process is known to run another one, from the registrations in `~/.claude/sessions` and the command lines; one process it cannot place makes the answer Unknown, and Unknown is kept. The age check runs before liveness. The local adapter always sets `CLAUDE_CODE_TMPDIR`; the kenn-forge adapter only for a profile with `scratch_tmpdir = true` (`Adapter.Scratch`), because a target may refuse a carrier with an env key it does not know. See *Scratchpads van Claude Code* in [tick.md](../tick.md#scratchpads-van-claude-code).
- **Workplaces** (see the [glossary](../woordenlijst.md)). `internal/workplace` is the one contract, kept by `internal/workplace/workplacetest`; `internal/workplace/local` and `internal/workplace/kennforge` are the adapters. On a kenn-forge node `internal/nodeserve` serves the node API that `internal/nodeapi` defines, so a tick can act on a remote node.
- **The model and effort of a run.** `model` and `effort` in `[dispatch.profiles.<name>]` of `host.toml` reach the carrier as `dispatch.Env.Model(profile)` → `LaunchSpec.Model`/`Effort` → `--model`/`--effort` in `NewCarrier`, for issue, investigation and scheduled runs alike. They win over the native lane's `--model sonnet`; a profile with a `node` refuses them.
- **The permission mode of a run.** `permission_mode` in `[dispatch.profiles.<name>]` of `host.toml` (`""` for auto, or `bypassPermissions`; the loader normalizes an explicit `"auto"` to `""`) reaches the carrier as `dispatch.Env.PermissionMode(profile)` → `LaunchSpec.PermissionMode` → `--permission-mode` in `NewCarrier`, which refuses any other value and `bypassPermissions` with a deny list. Only an issue-run takes it from its profile; an investigation run (it sets a deny list) and a scheduled run stay auto. The Dependabot repair run (`dependabotStart`, `/lighthouse-fix-pr` on a `dependabot/*` branch) takes the same start path, so it is no exception and runs in bypass on a bypass profile. On a node it travels as `permission_mode` in `nodeapi.LaunchRequest`, and `internal/nodeserve` answers 400 unless the node's own profile of that name also has `bypassPermissions`. The risk: [workplace.md](../workplace.md).
- **A run whose unit is gone (#1159).** `workplace.UnitReader` (`kennforge.Adapter.Unit`, `systemctl --user show`: LoadState, ActiveState, Result, MemoryMax) fills `RunState.Unit` in the gather; the fingerprint and the brake limits see it too, so the tick takes the run back. The decide rule `unitGone` (before `permission` and the silence rules) returns a run whose unit is measured, not running and without a Done or handoff, after a grace age of one minute, and stops it: the slot is free in this tick, no wait for `max_wait`. A slow run, or one that waits on a human or a permission prompt, has a running unit and never counts. An unmeasurable unit (another node, no `unit_prefix`, a failed read) is `nil` and says nothing.
  - The software profile (#1207) runs claude in the shared devcontainer, outside the cgroup of the unit: its unit is read too but marked `UnitState.Shared`, and `RunState.UnitStopped` counts it only together with `RunState.NoSession` (the probe read kenn-forge in the same tick and no session of the workspace is working or waiting). Such a run with a Handoff that ends the chain closes as `handoff` (that Handoff starts); without one it returns with `reason_unit_gone`. With Result `oom-kill` the return names the cause and the limit (`reason_unit_oom`, `MemoryMax=5G`). The limit comes from `[dispatch] memory_max_gb` in `host.toml` (0 or absent: none, nothing changes), passes as `LaunchSpec.MemoryMaxGB` to the carrier (`MemoryMax=<n>G`); the relation with `reserve_per_run_gb` and `slots` is in [tick.md](../tick.md).
- **The work file at a start.** A spec or plan is a work file that git ignores, so a fresh worktree lacks it. Before a start `internal/dispatch` restores it from the chain in the issue comments (`EnsureWorkFile`, trusted authors only); on a kenn-forge node the file travels in the optional `file` field of the relocate request; an older node answers 422 (`start_failed`).
- **A handoff path outside the workspace.** `dispatch.Relocate` replaces a path outside the worktree by its longest tail that exists there. When no tail exists, apply gives the issue back once (`relocFailed`, `returnOutsideHandoff`, #898) instead of closing the run as `start_failed`: a Returned that names the path, the worktree and what to do, the issue to `To do` and off `Controller`, the run `returned`, the tick exit 0. A retry would find the same, so the consumed trigger never restarts it.
- **A permission prompt for a missing path.** An allow rule does not help (#759), and the first such prompt of a run asks no one (#942): gather searches the run's worktree on self (`FindInWorktree` into `Permission.Candidates`; empty on a node means "not measured", never "no hit"); after `max_wait` `permissionStop` stops the session and closes the run `returned`, without comment or label, keeping the resume prompt on the row (`runs.permission_prompt`, migration 0026); the next tick `permissionResume` resumes the session once (trigger `permission`, the row takes `answer`); a second such prompt in that run hands the human `hands_permission_missing`. When another rule claims the issue in the tick of the stop, that run carries the work on. The order in detail: [tick.md](../tick.md), rule 16.
- **Decisions, merging and pushing.** The decision points (`workflow-push`, `workflow-merge`, `decisions-change`, `ci-rerun`, `question`, `resume`, `permission`), their deciders, how the tick merges a ready PR and how the pusher lands workflow changes are in [dispatcher-decisions](dispatcher-decisions.md), with their invariants.
- **Board status, waiting and triage.** The status label of a closed issue, label-mode writes, wait dates, blockers, the waiting list, the transcript link and triage are in [dispatcher-board](dispatcher-board.md), with their invariants.
- **Lanes and measuring.** Contradictions, the clocks of a trajectory, scheduled runs, reflect and the measuring of runs are in [dispatcher-lanes](dispatcher-lanes.md), with their invariants.
- **Usage per skill (#1265).** `telemetry collect` writes, next to `usage`, the rows of `skill_usage` from the transcript source only, for runs and sessions alike; `RepriceUsage` prices both ([server-telemetry](server-telemetry.md)).

## Invariants

- Two processes never take the same claim, `internal/runs/process_test.go:TestClaimTwoProcesses`.
- A failed start gets one more attempt, after which the trigger is spent, `internal/runs/runs_test.go:TestSecondStartFailedSpendsTrigger`.
- A scheduled start passes the same brake as an issue run, `internal/dispatch/decide_scheduled_test.go:TestDecideScheduledStartUnderClosedBrake`; a `[[schedule]]` whose `job` this binary does not know, in a repo newer than the binary, is skipped by the tick (no hold, no failure, the job named in the line, `lighthouse self-update` advised) and never stops other `lighthouse` calls; without that skew it stays a config error, `internal/cli/tick_scheduled_test.go:TestTickScheduledJobFromNewerRepo` and `internal/repoconfig/skew_test.go:TestUnknownScheduleJobInNewerRepoLoads`.
- A slot freed by a closing run is free in the same tick, and the brake never counts below zero, `internal/dispatch/decide_freed_test.go:TestClosingRunFreesSlotSameTick` and `internal/dispatch/brake_test.go:TestBrakeFreedNeverBelowZero`.
- Only comments of trusted authors reach a run as spec or plan, `internal/dispatch/relocate_test.go:TestEnsureWorkFileUntrustedOnlyFails` and `internal/pusher/intent_test.go:TestIntentDocsIgnoresUntrustedAuthor`.
- A start without a trusted chain for its work file fails instead of starting blind, `internal/dispatch/apply_test.go:TestApplierStartWithoutTrustedChainFails`.
- A first prompt for a missing path resumes the session with the worktree's own path, and a run without a hit resumes once before the human is asked, `internal/dispatch/decide_permission_path_test.go:TestPermissionMissingSkillFileResumesWithWorktreePath` and `internal/dispatch/decide_permission_path_test.go:TestPermissionMissingNoHitResumesThenAsksHuman` (fixtures `internal/dispatch/testdata/decide/permission-missing-*.json`).
- Every workplace adapter keeps the one contract, `internal/workplace/local/contract_test.go:TestContract` and `internal/workplace/kennforge/contract_test.go:TestContract`.
- Only one tick runs at a time, and a tick runs beside a `serve` on the same database, `internal/cli/tick_test.go:TestTickLockBusy` and `internal/cli/tick_test.go:TestTickBesideServe`.
- A rocket and a Herstel count only from the token's own login, `internal/dispatch/gather_test.go:TestRocketOnlyFromTokenLogin`.
- A start claims before it posts, and a failure before the launch releases the claim as `start_failed`, `internal/dispatch/apply_test.go:TestApplyClaimLostPostsNothing`.
- A launch that may have started an agent (a timeout) is never repeated and gets no Returned, `internal/workplace/kennforge/adapter_test.go:TestSpawnTimeoutNeverRespawns`.
- Starts go by priority band (`P0`, then `P1` or unknown, `P2` last), then weight, then time, `internal/dispatch/decide_order_test.go:TestStartOrderP2LastDespiteWeight`.
- The weight of that order shares the value of a waiting issue over its blockers, and stuck work (`blocked_external`, directly or through a chain) gives all of it to its stuck blockers only; the tick reads the stuck issues from the board items, `internal/dispatch/priority_external_test.go:TestWeightsExternalTable`.
- An unreadable `components.toml` makes a repo not dispatchable, never a silent review knob, `internal/repoconfig/repoconfig_test.go:TestLoadBrokenComponentsSetsControllerErr`.
- An unmeasured brake reading keeps the brake closed (except the memory pressure, see below), also for a node with unreadable markers, `internal/dispatch/brake_test.go:TestBrakeClosesNodeWithUnmeasuredMarkers`.
- A start or resume is deferred while PSI `full` avg60 is at or above `dispatch.max_mem_pressure_pct` (default 5.0, `0` = off), and an unmeasured pressure keeps the brake open: the explicit exception to the previous rule (for memory pressure and CPU pressure alike), `internal/dispatch/brake_test.go:TestBrakeMemPressure`.
- A start or resume is deferred while PSI `some` avg60 of `/proc/pressure/cpu` is at or above `dispatch.max_cpu_pressure_pct` (default 25.0, `0` = off); an unmeasured pressure keeps this brake open too, `internal/dispatch/brake_test.go:TestBrakeCPUPressure`.
- A usage resume of a parked run takes no slot and posts nothing, but counts for memory and CPU pressure, `internal/dispatch/brake_test.go:TestBrakeParkedResume` (memory) and `internal/dispatch/brake_test.go:TestBrakeCPUPressure` (CPU).
- A closing run frees its slot in the same tick only when the next tick would no longer count it, `internal/dispatch/decide_freed_test.go:TestFreesSlot`.
- A bad location label defers the start instead of falling back to the default profile, and a resume stays on its node, `internal/dispatch/placement_test.go:TestPlacementResumeKeepsNode`.
- `slots` count per node, and an unreachable node holds back only its own starts, `internal/cli/tick_nodes_test.go:TestTickUnreachableNodeDoesNotBlockOther`.
- A reading that cannot be measured (`updated_at`, `pgrep`, a 404 the hub cannot confirm) is never "gone" or "stopped", `internal/workplace/kennforge/fleet_test.go:TestRemoteNotFoundUnreachableIsUncertain`.
- A workplace is never cleaned up under an open run, a foreign session or unpushed work; only a costless unfinished merge is aborted, on self only, `internal/workplace/lifecycle_test.go:TestCleanupStaleForeignSessionStays` and `internal/workplace/lifecycle_test.go:TestCleanupAbortsMergeInMergedPR`.
- The sweep removes a dirty scheduled workspace but never an issue run's, `internal/workplace/sweep_test.go:TestSweepDirtyIssueStaysScheduledGoes`.
- The local adapter signals only processes of the same user that carry the run's mark, `internal/workplace/local/procs_linux_test.go:TestSignalSkipsOtherMark`.
- `Remove` never deletes an adopted worktree or the local branch, `internal/workplace/local/remove_test.go:TestRemoveAdoptedLeavesWorktree`.
- A run started on this host with `[otel_collector]` enabled exports to that collector (#823): `otelFor` (`internal/dispatch/otel.go`) mints the trace id (`runs.trace_id`, reused on a restart), writes `<StateDir>/runs/<session>/settings.json` and the carrier passes `--settings` and `TRACEPARENT`; a node run and a kenn-forge run get none of it, and `CarrierVersion` stays (both live in the generic `Args` and `Env`). See [tick.md](../tick.md#wat-een-run-meegeeft-in-otel), `internal/dispatch/otel_test.go:TestOtelForWritesSettings`, `internal/dispatch/otel_test.go:TestOtelForSkipsNonLocal` and `internal/cli/tick_otelcollector_test.go:TestRunOtelEndpoint`.
- With `forward` set, the collector keeps the log records of a Codex review (`lighthouse.review_id`) on the machine, `internal/otelcollector/proof_test.go:TestProof_ForwardDropsReviewRecords`.
- The carrier of a run holds no token, `internal/workplace/carrier_test.go:TestCarrierHasNoToken`.
- A node route takes the worktree path from its own forge, only as a repo toplevel, `internal/nodeserve/handler_test.go:TestResolveRejectsPathNotToplevel`.
- The tick measures a node's raw transcript with the same code as for `self`, `internal/workplace/kennforge/mirror_test.go:TestReadTranscriptOnMirrorEqualsSource`.
- A PR settles a run only when merged or closed after the run started, fixture `pr-merged-before-run` of `internal/dispatch/decide_test.go:TestDecideFixtures`.
- The return is posted before the stop, and a failed stop keeps the row open without a second post, `internal/dispatch/apply_test.go:TestApplyReturnRunStopFailsKeepsRowOpen`.
- The next tick finishes a half-written return instead of posting a second one, `internal/dispatch/apply_test.go:TestApplyReturnHalfWrittenFinishes`.
- A failed repost of a Handoff or Question defers instead of failing the tick, `internal/dispatch/apply_test.go:TestApplyRepostFailureDefers`.
- A Returned shows only the run's own part of the transcript, `internal/dispatch/decide_returned_test.go:TestReturnedDetailAndLink`.
- A Returned is investigated at most once, and never one that `apply` posts itself, `internal/dispatch/decide_investigate_test.go:TestInvestigateSkipsReturnsApplyPosts`.
- An investigation is read-only by measurement before and after, not by promise, `internal/dispatch/decide_investigate_settle_test.go:TestInvestigateSettleNoRunStateIsWrote`.
- The `restart` field of a hands Question carries a trigger key, never a command, `internal/dispatch/apply_test.go:TestApplyHandsQuestionRestartIsNeverACommand`.

## Where to start reading

- `internal/dispatch/decide.go`: what a tick decides, and from which snapshot.
- `internal/runs/runs.go`: the claim and the run state.
- `internal/workplace/workplace.go`: the contract every adapter keeps.

## Rejected approaches

- A second harness for runs; Codex stays the reviewer (direction doc, N1).
- A switch that turns merging off per repo (N3). A PR that is not the run's own may merge through the decision point `merge-auto` (#813; kind from author and branch prefix, never a fork), and `[decisions.merge] decider = "human"` does not turn the merge off but asks first: by default a green own PR still merges itself.
- The pusher reading the spec and plan from the worktree: the worktree is untrusted input, so the issue chain is the source.
- The comment id or a content hash as the key between work file and run: see [meta](meta.md).
- The tick inside `serve`: nothing would start without `serve`, and it needs a writing endpoint.
- A reaction as the dedup key of a trigger: anyone can set one; only the `runs` table dedups.
- Triage inside the tick or as a kenn-forge run: it would hold `tick.lock` or a slot for minutes.
- Deny rules or a git worktree as the triage read boundary: a denylist is never complete and a worktree reads as running work; a throwaway export is the boundary.
- An interactive claude in tmux for the local adapter: it needs a pty, a state hook and a trust edit; a detached `claude -p` is `working` while alive.
- PR comments in the GraphQL board query: the cost multiplies by every PR of every item.
- `SwapFree` or `some` pressure as the memory-pressure signal: swap at 98 % with PSI 0.0 is a calm host, and `full` is the time all tasks stall; `avg60` follows a sustained state where `avg10` jumps on a spike and `avg300` reacts late. The 10.1 of the issue fixture is an assumed value and the default 5.0 a chosen one, not derived from measurements. Ruling AC4: a host with PSI above 5.0 and no key stops starting; the brake is on by default where PSI is readable.
- A memory brake on another node: forge reports no memory per node, so `slots` is the rule.
- The ACP lane or a push channel for a remote run: a failed push looks like silence, and the argument contract would depend on forge.
- A second store for reflect lessons, or a fixed finding key Go counts: the decision issue is all a round keeps, and a key list would become a second taxonomy; the agent clusters, Go counts trajectories.
- A timer or process per scheduled job: it bypasses the workplace and the brake. Fix-pr or a resume for a scheduled run: a fresh start next period is simpler.
- Freeing a slot only after a successful stop: it couples every start to its closing run. The pusher inline in the tick: a review takes minutes and the token would live in the tick.
- The tick spotting unpushed workflow commits itself: guesswork; `next: push-workflows` is explicit. A run declaring that a workflow fits the intent: the run would judge its own work.
- The answer classifier before the git check: `ok` on a pushed SHA would run the pusher for nothing. Stored waiting-time columns per trajectory (a second store of what `runs` already knows), or reading a run's cause back from its stored prompt (the prompt text would become a storage format).
- A `seen_at` column or notification table for failed scheduled runs: a forgotten close path would fail silently; the unseen list is a query over `runs`.
- Workspace cleanup inside the pure decide: decide runs only for a due repo.

## Known pitfalls

- Kenn-forge has no endpoint to stop a session: `Stop` ends the unit with `systemctl --user stop` or `pkill`; without it the runtime limit and the silence rule enforce nothing.
- A merge refusal that fix-pr cannot repair (a required review) costs exactly one fix-pr run.
- A failed stop of a closing run lets one tick run one session above `slots`.
- The pusher floor holds against accidents, not against a lying run: a forged `push` answer or roborev record drops that check, while git checks, policy and linters stay.
- The `runs` table has no trigger `repair`: apply claims a repair resume as `answer`.
- The idle count advances per full gather, so the idle backstop takes hours, not minutes; a node that misses `PUT usage` keeps its last pause and alarm until it is reachable again.
- A wait marker outlives its label: if someone removes `blocked_external` by hand and sets it again later, the newest trusted marker still applies, so an old `until` date in the past releases the issue at the next tick (accepted risk; `lighthouse state` with a new date or `none` replaces it).
- A failed `issuestate.Restore` after an `until` release is not retried: the label is off, so the issue is no longer listed. The tick line names the recovery, `lighthouse state restore <nr>`.
- A reflect lesson is its key, and a decision counts only in the open and the last closed reflect issue: a lesson rejected two rounds back, or one under a renamed key, comes back as new.
- With `sensitive-refs` on, the tick copies the name list of each repo into its state directory (`sensitive-refs/<owner>__<repo>.txt`, or an `unreadable` marker), `internal/cli/tick_sensitiverefs_test.go:TestSyncSensitiveRefsLists_CopiesAndMarks`; a run reads that copy and never the secret, `internal/cli/tick_sensitiverefs_test.go:TestGuard_RunUsesStateCopy` and `internal/cli/tick_sensitiverefs_test.go:TestGuard_RunWithoutCopyIsCouldNotCheck`. A refused write leaves a marker `sensitive-refs.json` in the run directory; a Done run with the marker and no Handoff and no PR is Returned with the fixed reason `reason_sensitive_refs`, `internal/dispatch/decide_sensitiverefs_test.go:TestRefusedWriteReturnsIssueWithFixedReason`, and a marker of an earlier run does not count, `internal/dispatch/decide_sensitiverefs_test.go:TestRefusedWriteOfEarlierRunIsNoHandoff`. `holdSensitiveRefs` defers every start, resume and judge while the list is missing or the run is headed to a node, with the fixed reasons `sensitive-refs: list missing` and `sensitive-refs: list not available on node`, `internal/dispatch/decide_sensitiverefs_test.go:TestDecideDefersRunsWhileNameListMissing`.
  - A refused Returned gets up to three attempts in one apply: the full body, the body without its detail, and the fixed reason with the session only (no reason argument, no transcript link, since a name counts on an exempt line too), which closes the run, `internal/dispatch/apply_guard_test.go:TestApplyReturnRefusedTwicePostsFixedReason` and `internal/dispatch/apply_guard_test.go:TestApplyReturnNameInTranscriptPostsWithoutLink`; only when the check cannot run (the host list is unreadable) is that last body refused too, and the run stays open and is retried each tick with no forge request, `internal/dispatch/apply_guard_test.go:TestApplyReturnCouldNotCheckKeepsRunOpen`. A refused `forge issue comment` or `ask` writes no post-failed note, `internal/cli/tick_sensitiverefs_test.go:TestGuard_RefusedCommentLeavesNoBody`. A refused Started fails the start with a fixed cause, `internal/dispatch/apply_guard_test.go:TestApplyStartedRefusedFailsStart`.
  - While `sensitive-refs` is on, a run headed to another node waits in the Queue (`sensitive-refs: list not available on node`), because the list copy lives in the state directory of this tick; a repo pinned to a node does not run until the component is off. A run already open on a node when the component is switched on works with that node's own list; only when the check there refused a write and the run ends without a Handoff is it Returned as `reason_no_handoff` instead of `reason_sensitive_refs`, because its marker lives on the node.

### Known limits

- A legacy (pre-migration) Vraag permits through the `sha` field of the Question comment, which is not bound to its author; this was already so.
- A yes on a decisions-change Question for a PR that is no longer open does nothing; the issue comes back through the idle rule.
- A duplicate Decision is possible when a post succeeds and the claim then fails.
