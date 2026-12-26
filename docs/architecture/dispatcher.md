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
  - internal/nodeapi
  - internal/nodeserve
  - internal/pusher
  - internal/repoconfig
  - internal/review/compare
  - internal/runs
  - internal/scheduled/...
  - internal/scopedrift
  - internal/telemetry
  - internal/telemetry/collect
  - internal/telemetry/compare
  - internal/telemetry/otel
  - internal/telemetry/reading
  - internal/telemetry/realized
  - internal/telemetry/recovery/...
  - internal/telemetry/transcript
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
| [internal/nodeapi](../../internal/nodeapi) | Package nodeapi is the wire contract between the tick and lighthouse serve on a kenn-forge node: the route paths, the version and the bodies both sides share. |
| [internal/nodeserve](../../internal/nodeserve) | Package nodeserve is the node-API of lighthouse serve on a kenn-forge node: what the tick does locally on self, serve does here for a run on this node. |
| [internal/pusher](../../internal/pusher) | Package pusher is the deterministic step that pushes workflow changes for a controller run: the run's worktree is untrusted input, so every check reads the pusher's own bare clone. |
| [internal/repoconfig](../../internal/repoconfig) | Package repoconfig reads the parts of a served repository's lighthouse.toml that lighthouse tick needs: the forge slug, the board, and the [controller] table. |
| [internal/review/compare](../../internal/review/compare) | Package compare reads the review records for the first comparison of #573: what the second reviewer adds to the first. |
| [internal/runs](../../internal/runs) | Package runs keeps the run state of the dispatcher: which issue or schedule has an open run, and how often a trigger has been tried. |
| [internal/scheduled](../../internal/scheduled) | Package scheduled plans and describes scheduled runs: jobs the controller starts on a cron schedule instead of on an issue. |
| [internal/scheduled/archscan](../../internal/scheduled/archscan) | Package archscan is the scheduled job architecture-scan: a periodic, unattended scan of the architecture of a repository that leaves one decision issue. |
| [internal/scheduled/citestduration](../../internal/scheduled/citestduration) | Package citestduration is the scheduled job ci-test-duration: per served repo it reads the durations of the CI test jobs and opens one issue (marker on line 1, label ci-test-duration) for every job whose median duration is over ci.test_duration_warn_minutes. |
| [internal/scheduled/dependabotrepair](../../internal/scheduled/dependabotrepair) | Package dependabotrepair is the scheduled job dependabot-repair: per served repo it opens one issue for every red Dependabot PR (marker on line 1, label dependabot-repair, board status Controller) so the controller starts a session that repairs it, keeps the marker on the PR's head SHA, and closes the issue when the PR is merged, closed or green. |
| [internal/scheduled/designmetrics](../../internal/scheduled/designmetrics) | Package designmetrics is the scheduled job design-metrics: per served repo it measures the design axes on origin/<default branch> (internal/designmetrics), stores the round in lighthouse.db, compares it with the basis round and, when an axis stands out or is stable, opens or updates one decision issue. |
| [internal/scheduled/mapplanned](../../internal/scheduled/mapplanned) | Package mapplanned holds the parts of the map-planned job. |
| [internal/scheduled/maprefresh](../../internal/scheduled/maprefresh) | Package maprefresh is the scheduled job map-refresh: it keeps the codebase map (the documents a map command such as /lighthouse-gsd-map-codebase writes) fresh without a human deciding each period whether a refresh is worth it. |
| [internal/scheduled/mapreview](../../internal/scheduled/mapreview) | Package mapreview is the scheduled job map-review: it has a model hold the what and why of the catalog (docs/site/data/catalog.json) against the code each item's ref points at. |
| [internal/scheduled/measurerecovery](../../internal/scheduled/measurerecovery) | Package measurerecovery is the scheduled job measure-recovery: per served repo it runs the recovery measurement of `lighthouse measure-recovery` (recovery.Measure) on the repo's clone, in the controller's process and without an agent (scheduled.Direct). |
| [internal/scheduled/reflect](../../internal/scheduled/reflect) | Package reflect is the scheduled job reflect: it has a skill read what people asked of Claude in the sessions of a repository and which review findings keep coming back, and leaves one decision issue of candidate skills and lessons. |
| [internal/scheduled/safefs](../../internal/scheduled/safefs) | Package safefs holds the file operations of scheduled jobs that never follow a symlink the agent may have left in the work tree. |
| [internal/scheduled/scheduledtest](../../internal/scheduled/scheduledtest) | Package scheduledtest is test support for packages that exercise scheduled runs. |
| [internal/scopedrift](../../internal/scopedrift) | Package scopedrift classifies the files of a diff that fall outside what the plan and the spec name, the raw material of the scope.* scores. |
| [internal/telemetry](../../internal/telemetry) | Package telemetry holds the data model logic for run and session telemetry. |
| [internal/telemetry/collect](../../internal/telemetry/collect) | Package collect assigns transcript lines to runs and keeps the per-session sidecar of lighthouse and pack versions that the SessionStart hook writes and the collector reads. |
| [internal/telemetry/compare](../../internal/telemetry/compare) | Package compare holds the pure comparison of two readings of one session: the own transcript parser against agentsview. |
| [internal/telemetry/otel](../../internal/telemetry/otel) | Package otel reads the OTLP files that a harness writes and keeps track of how far each file has been read. |
| [internal/telemetry/reading](../../internal/telemetry/reading) | Package reading holds the source-neutral shape of one session as collect reads it: entries, messages and the folds over them (usage, set-up, lines, written files, questions). |
| [internal/telemetry/realized](../../internal/telemetry/realized) | Package realized judges whether a review finding was processed: whether the artefact section it names changed between the reviewed and the last version, or whether the decision refers to another issue. |
| [internal/telemetry/recovery](../../internal/telemetry/recovery) | Package recovery measures the recovery after merge of the PRs of a repo and records the traits of their trajectories. |
| [internal/telemetry/recovery/recoverytest](../../internal/telemetry/recovery/recoverytest) | Package recoverytest is test support for packages that exercise the recovery measurement: a narrow fake forge and a rig of a bare origin, a clone and a database. |
| [internal/telemetry/transcript](../../internal/telemetry/transcript) | Package transcript parses Claude Code session transcripts (JSONL) into de-duplicated per-message token usage. |
| [internal/triage](../../internal/triage) | Package triage is the pure logic of lighthouse triage (spec 2026-11-01-triage-design). |
| [internal/waitdate](../../internal/waitdate) | Package waitdate reads and writes the date a blocked_external issue waits for. |
| [internal/waitsweep](../../internal/waitsweep) | Package waitsweep applies the wait dates of blocked_external issues on a tick: an until date that has passed releases the issue, a check_on date that has come asks for a look. |
| [internal/workplace](../../internal/workplace) | Package workplace is the dispatcher's view of a forge workspace: prepare one, start an agent in it, read its sessions, stop it and remove the workspace. |
| [internal/workplace/kennforge](../../internal/workplace/kennforge) | Package kennforge talks to the kenn-forge HTTP API. |
| [internal/workplace/kennforge/kennforgetest](../../internal/workplace/kennforge/kennforgetest) | Package kennforgetest holds the HTTP fakes of kenn-forge for tests: a fleet hub and a stateful forge. |
| [internal/workplace/local](../../internal/workplace/local) | Package local is the Workplace adapter that needs no Kenn-Forge: a git worktree and a detached `claude -p`. |
| [internal/workplace/workplacetest](../../internal/workplace/workplacetest) | Package workplacetest is the contract every workplace.Workplace adapter keeps. |

**Depends on:** [core](core.md), [init](init.md), [meta](meta.md), [packs](packs.md), [product](product.md), [server](server.md), [usage](usage.md)

**Used by:** [core](core.md), [init](init.md), [meta](meta.md), [product](product.md), [server](server.md), [settings](settings.md)
<!-- lighthouse:end architecture -->

## What it does

The dispatcher is the controller of `lighthouse tick`: it starts, resumes, merges and gives back issue runs and scheduled runs without anyone watching. Each tick builds one snapshot per served repo from the forge and the run state, decides on it with pure rules, and applies the decisions in a workplace. All starts pass the same brake (see the [glossary](../woordenlijst.md)). The tick also merges a finished PR itself, on the SHA it measured, and hands workflow changes to the workflow pusher, so no session ever holds merge rights or a token with `workflow` scope.

## Main flows

- **Gather, decide, apply.** `internal/dispatch` turns forge reads into a snapshot (`gather.go`, `snapshot.go`), decides per repo (`decide.go` and its `decide_*` siblings) and applies the actions (`apply.go`). The brake lives in `brake.go`, fed by the usage alarm and the PAUSE flag (usage area) and by `internal/meminfo`, and it keeps one slot free for milestone work. `internal/repoconfig` strictly reads the `[controller]` table of each served repo, with `config.UnknownKeyError` for an unknown key.
- **Contradictions.** `internal/contradiction` measures, read-only and without a model, which open issues contradict themselves (eight fixed rules, see *Tegenspraken* in [tick.md](../tick.md#tegenspraken)). `Load` reads one `Planning` and one `BoardItems` per repo, `Check` is pure over that input, and a rule that cannot be measured is an `Unchecked`, never a silent pass. The tick does not read it: `lighthouse contradictions`, `lighthouse inbox` and the contradictions `Refresher` of `lighthouse serve` (`internal/server/contradictions.go`) do. It writes nothing (`internal/contradiction/readonly_test.go:TestLayer1WritesNothing`).
- **The clocks of a trajectory (#852).** `telemetry.Clocks` (`internal/telemetry/clocks.go`) is a pure function from a `ClockInput` (the timeline of runs and sessions, the first run, the issue's creation, `needs-mind` and todo-pickup times, the close and the cost) to exactly eight `Clock` values; it reads no database and the clocks have no sum. `telemetry.ForgeClockTimes` fills the forge times from `forge.LabelEventer`, so a forge without label events gives `no_label_events` instead of an error.
- **The claim.** `internal/runs` keeps the run rows in the shared SQLite database: an open row is the claim, a trigger counts its attempts, and a run without run state is given back.
- **Workplaces** (see the [glossary](../woordenlijst.md)). `internal/workplace` is the one contract, kept by `internal/workplace/workplacetest`; `internal/workplace/local` and `internal/workplace/kennforge` are the adapters. On a kenn-forge node `internal/nodeserve` serves the node API that `internal/nodeapi` defines, so a tick can act on a remote node.
- **The permission mode of a run.** `permission_mode` in `[dispatch.profiles.<name>]` of `host.toml` (`""` for auto, or `bypassPermissions`; the loader normalizes an explicit `"auto"` to `""`) reaches the carrier as `dispatch.Env.PermissionMode(profile)` → `LaunchSpec.PermissionMode` → `--permission-mode` in `NewCarrier`, which refuses any other value and `bypassPermissions` with a deny list. Only an issue-run takes it from its profile; an investigation run (it sets a deny list) and a scheduled run stay auto. The Dependabot repair run (`dependabotStart`, `/lighthouse-fix-pr` on a `dependabot/*` branch) takes the same start path, so it is no exception and runs in bypass on a bypass profile. On a node it travels as `permission_mode` in `nodeapi.LaunchRequest`, and `internal/nodeserve` answers 400 unless the node's own profile of that name also has `bypassPermissions`. The risk: [workplace.md](../workplace.md).
- **A run whose unit is gone (#1159).** `workplace.UnitReader` (`kennforge.Adapter.Unit`, `systemctl --user show`: LoadState, ActiveState, Result, MemoryMax) fills `RunState.Unit` in the gather; the fingerprint and the brake limits see it too, so the tick takes the run back. The decide rule `unitGone` (before `permission` and the silence rules) returns a run whose unit is measured, not running and without a Done or handoff, after a grace age of one minute, and stops it: the slot is free in this tick, no wait for `max_wait`. A slow run, or one that waits on a human or a permission prompt, has a running unit and never counts. An unmeasurable unit (another node, no `unit_prefix`, a failed read) is `nil` and says nothing. The software profile (#1207) runs claude in the shared devcontainer, outside the cgroup of the unit: its unit is read too but marked `UnitState.Shared`, and `RunState.UnitStopped` counts it only together with `RunState.NoSession` (the probe read kenn-forge in the same tick and no session of the workspace is working or waiting). Such a run with a Handoff that ends the chain closes as `handoff` (that Handoff starts); without one it returns with `reason_unit_gone`. With Result `oom-kill` the return names the cause and the limit (`reason_unit_oom`, `MemoryMax=5G`). The limit comes from `[dispatch] memory_max_gb` in `host.toml` (0 or absent: none, nothing changes), passes as `LaunchSpec.MemoryMaxGB` to the carrier (`MemoryMax=<n>G`); the relation with `reserve_per_run_gb` and `slots` is in [tick.md](../tick.md).
- **Scheduled runs.** `internal/scheduled` plans jobs from the `[[schedule]]` entries with `internal/cron`, starts them through the same claim and brake, and checks what the agent left behind; each job (`archscan`, `citestduration`, `dependabotrepair`, `designmetrics`, `mapplanned`, `maprefresh`, `mapreview`, `measurerecovery`, `reflect`) is a subpackage, and `internal/scheduled/safefs` never follows a symlink from the work tree. `dependabotrepair` opens an issue per red Dependabot PR; the tick rule `dependabotStart` (in `next` before `newIssue`) starts `/lighthouse-fix-pr` on its `dependabot/*` branch, and rule 7 never merges it. `citestduration` runs in process and opens one issue per CI test job whose median duration is over `ci.test_duration_warn_minutes` ([tick.md](../tick.md#job-ci-test-duration)).
- **Reflect.** `reflect` reads the prompts of the repo's sessions and the plan, spec and roborev findings of its own repo in `findings` (read-only, `scheduled.Env.DB`; the text stays in the records, read through `record_path`); its gate runs on new sessions or new findings and records the window in the run row, Check holds each new lesson to `min_trajectories` trajectories, and Finish publishes one decision issue through `scheduled.PublishDecisionIssue`, as `archscan` does, with `until` in its marker and no commit. `reflect` and `maprefresh` refuse a slot whose skill is not on `origin/<default>` (`scheduled.SkillInstalled`). The rules: [tick.md](../tick.md#job-reflect).
- **Merging and pushing.** The tick merges a ready PR on the measured head; `internal/pusher` pushes workflow changes after its own checks (lint, intent review in a sandbox) on its own bare clone, because the run's worktree is untrusted input. It pushes and merges with the workflow token of the repo's owner (`WorkflowPush.TokenFileFor`: `[dispatch.workflow_push.token_files]`, else `token_file`), because a fine-grained token covers one owner. Its intent review reads the spec and plan from the chains in the issue (trusted authors only, `Deps.Trust`) and from the branch commit, never from a file in the worktree.
- **The work file at a start.** A spec or plan is a work file that git ignores, so a fresh worktree lacks it. Before a start `internal/dispatch` restores it from the chain in the issue comments (`EnsureWorkFile`, trusted authors only); on a kenn-forge node the file travels in the optional `file` field of the relocate request; an older node answers 422 (`start_failed`).
- **A handoff path outside the workspace.** `dispatch.Relocate` replaces a path outside the worktree by its longest tail that exists there. When no tail exists, apply gives the issue back once (`relocFailed`, `returnOutsideHandoff`, #898) instead of closing the run as `start_failed`: a Returned that names the path, the worktree and what to do, the issue to `To do` and off `Controller`, the run `returned`, the tick exit 0. A retry would find the same, so the consumed trigger never restarts it.
- **A permission prompt for a missing path.** An allow rule does not help (#759), and the first such prompt of a run asks no one (#942): gather searches the run's worktree on self (`FindInWorktree` into `Permission.Candidates`; empty on a node means "not measured", never "no hit"); after `max_wait` `permissionStop` stops the session and closes the run `returned`, without comment or label, keeping the resume prompt on the row (`runs.permission_prompt`, migration 0026); the next tick `permissionResume` resumes the session once (trigger `permission`, the row takes `answer`); a second such prompt in that run hands the human `hands_permission_missing`. When another rule claims the issue in the tick of the stop, that run carries the work on. The order in detail: [tick.md](../tick.md), rule 16.
- **The status label of a closed issue.** In label mode (`forge.status = "labels"`) nothing removes a status label when an issue closes, and a reopened issue would be back in its old status. `Prepare` keeps every closed issue of the `BoardItems` window that still carries one in `Pre.Closed` (read only; it is in the fingerprint), the tick passes it on as `RepoInput.Closed` with `RepoInput.LabelStatus`, and `decide` plans a `status_cleanup` that apply runs as `SetStatus(Done)`. The tick's own merge does the same after the release, but only for a PR that closes the issue (`Action.CleanStatus`); after a `Refs #N` merge the open issue keeps its label, so it stays in Controller for its close-issue run. Only the `BoardItems` window counts: an issue closed more than 14 days (`closedWindow`) before label mode was turned on keeps its label. A failed cleanup is a log line, not an action error, and sets `Result.Retry`: the tick keeps no fingerprint for the repo, so the next tick plans it again; a cleanup that keeps failing makes the repo due on every tick.
- **Label mode writes.** Each `SetStatus` in label mode is one write: on GitHub one `PUT /repos/{repo}/issues/{n}/labels` with the whole label set (read just before), on GitLab one update with `add_labels` and `remove_labels`. A label that is missing is created on first use with a default colour on both forges; `init --create-labels` creates the status labels with the right colour (and labels match case-insensitively). It is read-modify-write on the label set, so a label edit by someone else between the GET and the PUT can be lost on GitHub (accepted risk: the next tick plans the status again). Mode and names: [labelstatus](../woordenlijst.md).
- **Wait dates (#1136).** A `blocked_external` issue can carry a date: `lighthouse state` posts a marker comment of kind `wait_date` (form `until` or `check_on`; a later one, also `none`, replaces the earlier) and `internal/waitdate` reads and writes it. `sweepWaitDates` (`internal/cli/tick_waitdate.go`) runs in `runTickTail` for every repo with a forge, next to the other side tasks and independent of `dispatch.Decide` and of the repo being due: a date must go off on time, and `Decide` runs only for a due repo, so a gate there would let a quiet repo miss its day. `internal/waitsweep` lists the open issues with the label and acts on the newest marker of a trusted author (`admin`, `maintain` or `write` through `Role`, not `answer_permissions`; an untrusted marker is ignored). `until`: the day after the date the sweep posts one comment, removes the label and calls `issuestate.Restore`; the `needs_*` labels stay. `check_on`: on the date it adds `needs_action` (one `EditIssue`; `blocked_external` stays) and posts one comment with a `wait_date_fired` marker for that date, so the same date never fires twice; a later `state label` with `blocked_external` removes that `needs_action` without saving it. A passing outage of the forge (`forge.IsTransient`) is only a line, not a red tick. One issue failing is a line and a red tick, never a stop for the next. Rules and the web view: [core.md](core.md), [server.md](server.md).
- **A Returned settled by a human.** `idle` waits on a trusted last `🤖 Afgehandeld` (`handle-return`).
- **Triage.** `internal/triage` holds the pure rules of `lighthouse triage`, which forwards waiting issues to the tick. An open blocker does not stop the triage: the issue gets a judgment over gates 1 to 4 and `RowBlocked` keeps it off `Controller`; only `blocked_external` and a blocked label without an open relation stop at gate 0. A blocked issue whose only open blocker is already active (on `Controller`, or with an open run in the repo) is forwarded anyway, with a `🤖 Handoff` always; the tick then parks that forwarding (`handoffGuards`) and puts it back on `Controller` (`unparkToDo`) once the blocker is done, with no dispatch code change.
- **Triage estimate (#1227).** Next to the route, the triage judges one T-shirt size per clock: `dev` (a developer by hand), `agent` (an agent working on it) and `lead` (lead time from pick-up to close), each with a short reason. A clock the triage cannot estimate is `unknown` and must carry a reason; a known size carries none. The sizes are working-day bands whose bounds live only in `Bands` in [`internal/triage/estimate.go:25`](../../internal/triage/estimate.go); the table is a reading aid, never a second copy to keep in step:

  | Size | Working days | Appetite |
  | --- | --- | --- |
  | XS | up to 1 | part of Small |
  | S | over 1 up to 2 | Small |
  | M | over 2 up to 4 | Medium |
  | L | over 4 up to 6 | Large |
  | XL | over 6 | above Large |

  `Validate` (`internal/triage/judgment.go`) never rejects a judgment over its estimate: an unknown size, a missing field or an `unknown` without reason becomes `unknown` with a fixed reason, an over-long reason is shortened, and each correction is a note on stderr. The comment gets one line from `estimateLine` (`internal/triage/outcome.go`): a size per clock, the reason in brackets for an `unknown` clock, and the source (`triage <model> v<Version>`); the labels come from the `triage_estimate*` headings in `pack/core/headings.toml` (`triage_estimate_invalid` replaces the fixed English reason of a clock whose estimate the model got wrong, which the store keeps as is). The round stores the estimate (`storeEstimate`, `internal/cli/triage.go`) in `triage_estimates` ([server.md](server.md)) only once the comment is placed, so a `--dry-run` stores nothing, and a failing store is a line on stderr: it never stops the triage of the issue. No-Gos: no hours, no gate or target for a run is derived from a size, and nothing changes automatically from what a run later measures; the estimate is information for a human.
- **Blocker gate on the board status.** One definition of an active blocker (`issuestate.ActiveBlockers`) and one question (`issuestate.MayActivate`, with the exception of #1004 for a sole blocker that is already on `Controller`) serve every writer of `Controller` or `In progress`: triage (`forwardGate`, before comment, handoff and label, so a refused forward writes nothing), `forge issue status`, `board-start` pickUp and reopen, and dependabot-repair `putOnBoard` (these three through `issuestate.MayMoveTo`, which reads the blockers with one board read and fails open), and the tick. Without a Handoff the tick also asks it: `newIssue` of an issue without protocol comment goes to `parkOrHold` when a blocker is active, so no `/lighthouse-start-issue` starts. The other direction: `blocked_issue` added to an `In progress` issue by `state label` or `forge issue edit` moves it to `To do` (`issuestate.DemoteIfInProgress`); `Controller` stays as it is; on the page `Controller` is no state of its own but a mark on *to do* and *active* (#1156: the controller border, see [server.md](server.md)). A human on GitHub is not refusable; the tick catches the result. The transitions, writers and `file:line` are in [blokkade-status](../developer/blokkade-status.md).
- **The waiting list (#1156).** The tick writes, per repo, which issues wait and on what: `dispatch.WaitingViews` lists the issues that have an active blocker (`issuestate.ActiveBlockers`) and no open run, and that the tick itself parked (`Controller` with the `blocked_issue` label, or `To do` with its own Parked as last protocol comment); `dispatch.SaveWaiting` replaces them in one transaction as `tick_state` rows of kind `waiting` (migration 0037), outside the fingerprint, and `LoadView` reads three kinds (run, deferred, waiting). `/api/runs` and `lighthouse runs` carry them as `waiting` (`repo`, `issue`, `title`, `on`, `numbers`, `at`). `On` is always `issue`: the kind `pr` is not implemented, because `mergeHeld` cannot name the PR to wait on without `Decide`. `numbers` are the issue numbers of the active blockers without their repo, so a blocker in another repo cannot be told from one in the own repo. The list lags one tick: `saveRunView` builds it from the precheck of the tick (`checkedRepo.pre`, read before apply), so an issue the tick parks in this tick shows in `waiting` only one tick later.
- **Transcript link.** A node reports `[dispatch] transcript_url` in `GET /api/node/v1/info` (none: no link); `internal/agentsview` probes the optional agentsview behind it.
- **Measuring.** `internal/telemetry` and its subpackages assign transcript lines to runs, parse token usage, and measure the recovery after merge per PR; `internal/experiment` decides whether a trajectory takes part in an explore/exploit experiment, and `internal/review/compare` measures what a second reviewer adds. `internal/telemetry/realized` judges, at the first measurement after the merge (`recovery.realizedPass`), whether each adopted plan or spec finding was processed and writes one `adopted_realized` score per finding (`Judge` is pure, `Measure` does the I/O; a finding that has a verdict is skipped, so the verdict is one-shot); the definition is in [scores.md](../scores.md#de-score-adopted_realized-831). `telemetry.RecordScore` writes a typed score record, idempotent on its origin and checked against the score registry; the shape and the recipe for a producer are in [scores.md](../scores.md). `internal/designmetrics` measures the design axes (duplication, import layers, change amplification and hotspots) and the `design-metrics` job and `lighthouse design-metrics` write them as score records under `design.*`; `RoundResult.Doc` and `ReportDocAxis` are the `--json` form of its round and report, with the values of the text. `internal/scopedrift` classifies the diff files that fall outside the files a plan and spec name (`PlanPaths`, `Outside`), never counting changelog fragments, area docs or the installed pack copy; `lighthouse telemetry scope` (`internal/cli/telemetry_scope*.go`) measures it per merged trajectory with the signals of its sessions and writes the `scope.*` scores (source `scope`, idempotent, `scope.unmeasurable` with a reason label when a plan, PR or session is missing; see [scores.md](../scores.md#de-scores-scope-855)).

### Decision points

The workflow route has three decision points (#812, on the contract of #417): `workflow-push`,
`workflow-merge` and `decisions-change`; two more sit beside them: `ci-rerun` (#1035) on the red-PR route and `question` (#168) for a run's 🤖 Question. `internal/decision` is the leaf that holds them: the table
(`Points`), the keys and objects (`Key`, `ObjectSHAOf`, `ObjectPR`), the parser of a human answer, the
`[decisions]` settings (`ParseSettings`, `Effective`) and the Decision record. `decide` reads no file; every
git measurement happens in the `internal/cli` layer (`decisions.go`, `decisions_widen.go`).

Three roles stay apart. The **decider** says yes or asks: `rule`, `agent` (the reviewers of
`[dispatch.workflow_push]`) or `human`; only a yes can come from a machine, a `no`, an error or a timeout becomes a
Question to a human with the verdict as advice. The **executor** (the pusher, the merge-pusher or the tick) carries
a yes out and reads it from the row (`runs.decision`), never from the Decision comment. The **ledger** is the
Decision comment plus that row: the comment is posted before the action, and a failed post means nothing is done
(`decision post failed`).

| Point | Deciders | Default | `no` |
|---|---|---|---|
| `workflow-push` | `rule`, `agent`, `human` | `agent` under `review = "enforce"`, else `human` | a Herstel, counted toward the repair ceiling |
| `workflow-merge` | `rule`, `agent`, `human` | `rule` (today's merge) | a fix-pr run, ceiling `reason_decision_no_ceiling` |
| `decisions-change` | `human` | `human`, not settable | a fix-pr run, same ceiling |
| `ci-rerun` | `rule`, `human` | `rule` (answer `red`: today's fix-pr route); `agent` falls back to `human` | `red`: a fix-pr run (`reason_ci_rerun_red`, at the ceiling `reason_ci_rerun_red_ceiling`); any other answer, `human` included, leaves the Question open; `flaky`: one rerun |
| `question` | `agent`, `human` | `human` | `human` leaves the Question to the human; `recommended` resumes the run |
| `resume` | `agent`, `human` | `human` | `human` leaves the issue at `To do` for a human; `resume` starts a fresh session (trigger `resume`) |

The `resume` point (#1081) is asked only after a 🤖 Investigated with label `needs_session`; `needs_action` and a Returned without investigation never reach the decider (plan ceilings, `reason_repeat_handoff` and the other hand-back routes stay as they are). The planner rule `resumeDecide` (`internal/dispatch/decide_resume.go`) sits in the To do block before `unparkToDo`, calls no forge, and counts at most two `resume` decisions per issue since the last human answer or real merge; the third stays with the human, and a `resume` never resets a counter of another loop. The applier (`internal/dispatch/apply_resume.go`) calls `Env.JudgeResume` (production judge `internal/cli/resume_judge.go`; an unknown verdict is an error, so `human`), sets the board status before the label, posts the Decision before the claim, and starts the run with trigger `resume` (migration 0038 widens the CHECK on `runs.trigger`). Detail: [tick.md](../tick.md), *Beslispunten*.

The `adopt` point (#1083): the action is repo-level, with no issue and no slot. The planner rule `adoptDecide` (`internal/dispatch/decide_adopt.go`) sits at the end of the tick, after `Finish`, and plans `KindAdoptDecide` for the jobs in `[decisions.adopt] kinds`; the applier (`internal/dispatch/apply_adopt.go`) calls `Env.JudgeAdopt` (production judge `internal/cli/adopt_judge.go`, from `[dispatch.judges.adopt]` or else `[dispatch.question_judge]`), posts the Decision on the decision issue before anything is executed, and opens the issue at `To do`. The per-job form of an adopt and a reject sits behind `scheduled.Adopter`. At most `decision.AdoptCeiling` (3) agent adopts per decision issue per round; a candidate becomes an issue at most once. Detail: [tick.md](../tick.md), *Beslispunten*.

`ci-rerun` is asked per red job of an own PR (object `job:<pr>@<head>:<job>`, `fixPR` in `internal/dispatch/decide.go` calls `ciRerun` in `internal/dispatch/decide_ci_rerun.go`) only under `human`. The executor is the tick: on `flaky` it posts the Decision, then calls `RerunJob(pr, head, job)` on the head of the decision (`KindRerunJob`). At most `maxRerunsPerHead = 3` decisions per head; beyond that the issue goes to a human (`reason_ci_rerun_ceiling`). A refused rerun closes the row as returned with a reason starting `rerun refused: `, and the next tick hands the issue back (`reason_ci_rerun_failed`). Known limit: right after a rerun the forge may still show the old red run, so a fix-pr run can start before the rerun result is in.

- **The setting.** `[decisions.<point>] decider` in `lighthouse.toml`, read each tick from `origin/<default branch>` (never a worktree). A fault in one point makes that point `human`; an unreadable `origin/<default branch>` holds the push and merge-pusher routes of the repo for that tick (`RepoInput.DecisionsErr`); the tick then saves no fingerprint for the repo (`mustRegather`), so the next tick gathers and decides again. A point `[decisions]` does not name gets no `--decider` (`effectiveDeciders`), and no flag keeps today's behaviour, apart from the Decision on a human answer, `no` as Herstel or fix-pr run, and the watch below. The manual `lighthouse run` does not read `[decisions]`.
- **The question point.** The planner rule (`decide_question.go`: floor, ceiling of ten machine answers per issue counted from `runs` rows) plans `KindQuestionDecide`; the applier (`apply_question.go`) calls `Env.JudgeQuestion` (production judge `internal/cli/question_judge.go`, from `[dispatch.question_judge]` in `host.toml`), posts the Decision before the resume and resumes through placement like an answer. A `human` verdict, a judge error or no judge leaves a closed processless decision row.
- **Row keys.** `push:<id>`, `pushanswer:<id>`, `pushed:<id>` and `merge:<pr>:<head>` stay. A human yes on a merge Question runs under `decision:workflow-merge:pr:<n>@<head>` (`Approved`, no new Question); a yes on a decisions-change Question opens a processless row under `decision:decisions-change:pr:<n>@<head>` that the merge rules then read (`decided`).
- **The widening watch.** The tick measures per merge candidate of its own repo (`dispatch.MergeCandidate`) whether it widens `[decisions]` (`forge.PR.WidensDecisions`, `widens`): a point whose decider has a higher `decision.Rank` on the head than on the merge-base. A git failure before the tick knows whether `lighthouse.toml` is touched is unknown (`forge.PR.WideningUnknown`): no route merges the PR that tick, nothing is asked or refused (`wideningGate`, `mergeNow`), and the tick saves no fingerprint for the repo (`mustRegather`), so the next tick measures again. Once `lighthouse.toml` is touched the measurement fails closed: a read or parse error counts as widening. `mergeReady` and the merge-pusher gate hold such a PR with a decisions-change Question until a human yes, on every merge route; a scheduled job refuses it with `PR #<n> widens [decisions]`.
- **Binding of an answer.** A human answer counts only against the row that asked: the newest asking row of this issue (by `StartedAt`) with a record of that point on that object. A comment of the login of the lighthouse token is never read as an answer to a merge or decisions-change Question, so the token must be a login other than the human who answers. Without an asking row the issue goes back with `reason_answer_no_object`.
- **Shadow measurement.** When a human decides, `decision.shadow` records the advice of the asking row as a score (`apply_shadow.go`; see [scores.md](../scores.md)); it never blocks an action.

## Invariants

- Two processes never take the same claim, `internal/runs/process_test.go:TestClaimTwoProcesses`.
- A failed start gets one more attempt, after which the trigger is spent, `internal/runs/runs_test.go:TestSecondStartFailedSpendsTrigger`.
- A scheduled start passes the same brake as an issue run, `internal/dispatch/decide_scheduled_test.go:TestDecideScheduledStartUnderClosedBrake`.
- A slot freed by a closing run is free in the same tick, and the brake never counts below zero, `internal/dispatch/decide_freed_test.go:TestClosingRunFreesSlotSameTick` and `internal/dispatch/brake_test.go:TestBrakeFreedNeverBelowZero`.
- The tick merges only the commit it measured, and refuses a moved or foreign head, `internal/dispatch/apply_scheduled_finish_test.go:TestApplyScheduledMergeOnlyThePushedCommit` and `internal/pusher/merge_test.go:TestMergeRefusesAMovedOrForeignHead`.
- A workflow change after the push is never merged by the tick, `internal/pusher/merge_test.go:TestMergeRefusesWorkflowChangeAfterPush`.
- The merge token goes only to the merge client, and a reviewer never sees a token, `internal/pusher/merge_test.go:TestMergeTokenOnlyToTheMergeClient` and `internal/pusher/review_test.go:TestReviewerEnvHasNoToken`.
- The pusher never reads a spec or plan file in the worktree of a run, `internal/pusher/intent_test.go:TestIntentDocsNeverReadsWorktreeFile`.
- Only comments of trusted authors reach a run as spec or plan, `internal/dispatch/relocate_test.go:TestEnsureWorkFileUntrustedOnlyFails` and `internal/pusher/intent_test.go:TestIntentDocsIgnoresUntrustedAuthor`.
- A start without a trusted chain for its work file fails instead of starting blind, `internal/dispatch/apply_test.go:TestApplierStartWithoutTrustedChainFails`.
- A decision is read from the row, never from a comment, and a failed Decision post executes nothing, `internal/pusher/decide_test.go:TestDecisionPostFailsReleasesReturned`, `internal/pusher/merge_test.go:TestMergeDecisionPostFailedReturns`, `internal/dispatch/apply_push_decision_test.go:TestPushAnswerYesPostFailsClaimsNothing` and `internal/dispatch/apply_decision_answer_test.go:TestDecisionNoFixPostFailsClaimsNothing`.
- Only a yes comes from a machine; a no or a failed reviewer asks a human, `internal/pusher/decide_test.go:TestDecidePushAgentNoAsks`, `internal/pusher/decide_test.go:TestDecidePushReviewerFailureEmptyAdvice` and `internal/pusher/merge_test.go:TestMergeAgentNoAsks`.
- Without `--decider` the pusher behaves as before, `internal/pusher/decide_test.go:TestDecidePushNoDeciderKeepsToday` and `internal/pusher/merge_test.go:TestMergeRuleMergesAsToday`.
- An answer permits only what the asking row recorded, never the SHA in the comment, `internal/dispatch/decide_push_answer_test.go:TestPushAnswerPermitsRowObjectNotQuestionSHA` and `internal/dispatch/decide_decision_answer_test.go:TestMergeQuestionWithoutAskingRowReturns`.
- A comment of the token login is no answer to a merge Question, `internal/dispatch/decide_decision_answer_test.go:TestMergeQuestionIgnoresTokenAnswer`.
- A merge Question is never resumed as a session and a second answer acts once, `internal/dispatch/decide_decision_answer_test.go:TestMergeQuestionNeverResumes` and `internal/dispatch/decide_decision_answer_test.go:TestMergeQuestionSecondAnswerActsOnce`.
- A yes does not merge a moved head, `internal/dispatch/decide_decision_answer_test.go:TestMergeQuestionYesOnMovedHeadDoesNotMerge`.
- A no starts a fix-pr run, and the ceiling returns the issue, `internal/dispatch/decide_decision_answer_test.go:TestMergeQuestionNoStartsFixPR` and `internal/dispatch/decide_decision_answer_test.go:TestMergeQuestionNoCeiling`; a human no on a push Question counts toward the repair ceiling, `internal/dispatch/decide_push_answer_test.go:TestRepairCeilingCountsHumanNo`.
- A failed read of `[decisions]` holds every push route, `internal/dispatch/decide_decisions_test.go:TestDecisionsErrHoldsEveryPushRoute`, and a point error falls back to human, `internal/decision/settings_test.go:TestEffectivePointErrorFallsBackToHuman`.
- A PR that widens `[decisions]` is held on every merge route and refused by a scheduled job, `internal/dispatch/decide_decisions_change_test.go:TestMergeReadyWaitsOnWidening`, `internal/dispatch/decide_decisions_change_test.go:TestMergeByPusherWaitsOnWidening`, `internal/dispatch/decide_scheduled_finish_test.go:TestScheduledWideningFails` and `internal/cli/decisions_widen_test.go:TestWidensUnreadableHeadCounts` (fails closed once touched); an unknown measurement only holds the merge for the tick, `internal/cli/decisions_widen_test.go:TestWidensGitFailureBeforeTouchIsUnknown`, `internal/dispatch/decide_decisions_change_test.go:TestMergeReadyHoldsOnUnknownWidening` and `internal/dispatch/decide_scheduled_finish_test.go:TestScheduledWideningUnknownWaits`.
- A decisions-change Question frees its slot and never resumes a session, `internal/dispatch/decide_decisions_change_test.go:TestDecisionsQuestionFreesSlot` and `internal/dispatch/decide_decisions_answer_test.go:TestDecisionsQuestionAnswerNeverResumes`.
- The shadow measurement never blocks an action and records only human decisions, `internal/dispatch/apply_shadow_test.go:TestShadowRecordErrorBlocksNothing` and `internal/dispatch/apply_shadow_test.go:TestNoShadowRecordForMachineDecision`.
- A first prompt for a missing path resumes the session with the worktree's own path, and a run without a hit resumes once before the human is asked, `internal/dispatch/decide_permission_path_test.go:TestPermissionMissingSkillFileResumesWithWorktreePath` and `internal/dispatch/decide_permission_path_test.go:TestPermissionMissingNoHitResumesThenAsksHuman` (fixtures `internal/dispatch/testdata/decide/permission-missing-*.json`).
- A closed issue in label mode loses its status label in the tick, also when a human closed it, and a failed cleanup is planned again, `internal/cli/tick_labelstatus_test.go:TestTickCleansStatusOfHandClosedIssue` and `internal/cli/tick_labelstatus_test.go:TestTickFailedStatusCleanupPlansAgain`; `Prepare` writes nothing, `internal/dispatch/statuscleanup_test.go:TestPrepareDoesNotWrite`. A label-mode repo without `[forge.board]` starts a run for an open issue with the controller status label, and `status = "labels"` beside a `[forge.board]` table skips the repo, `internal/cli/tick_labelstatus_test.go:TestTickLabelStatusPicksUpController` and `internal/cli/tick_labelstatus_test.go:TestTickLabelStatusWithBoardTableIsConfigError`.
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
- The carrier of a run holds no token, `internal/workplace/carrier_test.go:TestCarrierHasNoToken`.
- A node route takes the worktree path from its own forge, only as a repo toplevel, `internal/nodeserve/handler_test.go:TestResolveRejectsPathNotToplevel`.
- The tick measures a node's raw transcript with the same code as for `self`, `internal/workplace/kennforge/mirror_test.go:TestReadTranscriptOnMirrorEqualsSource`.
- A PR settles a run only when merged or closed after the run started, fixture `pr-merged-before-run` of `internal/dispatch/decide_test.go:TestDecideFixtures`.
- The return is posted before the stop, and a failed stop keeps the row open without a second post, `internal/dispatch/apply_test.go:TestApplyReturnRunStopFailsKeepsRowOpen`.
- The next tick finishes a half-written return instead of posting a second one, `internal/dispatch/apply_test.go:TestApplyReturnHalfWrittenFinishes`.
- A close check that ends without Handoff or Question reads its issue again before apply posts the Returned: a closed issue ends the run as `done` without a Returned, an unreadable issue defers the action, `internal/dispatch/apply_test.go:TestApplyCloseCheckReturnOnIssueClosedSinceGatherEndsDone`, `internal/dispatch/apply_test.go:TestApplyCloseCheckReturnOnOpenIssueStillReturns` and `internal/dispatch/apply_test.go:TestApplyCloseCheckReturnWithUnreadableIssueWaits` (#1192).
- A `To do` issue without the tick's own Parked is never picked up, `internal/dispatch/decide_test.go:TestDecideToDoWithoutOwnParkedUntouched`.
- A `Controller` issue without a next step is returned after three full evaluations, `internal/dispatch/decide_idle_test.go:TestIdleThreeEvaluationsReturn`.
- An issue with an open run is never in the waiting list, and a repeated save replaces the rows of its own repo only, `internal/dispatch/view_test.go:TestWaitingViews`, `internal/dispatch/view_test.go:TestSaveWaitingReplacesRowsOfRepo` and `internal/dispatch/view_test.go:TestSaveWaitingTwiceKeepsLastListAndOtherRepo`.
- A `Controller` issue without a run is *to do* (ready), one with only an open PR is *active*, and `In progress` without a blocker is *active*; the flag `controller` marks a ready or active issue that lies with the controller, `internal/issuestate/state_test.go:TestOfCases`.
- A failed repost of a Handoff or Question defers instead of failing the tick, `internal/dispatch/apply_test.go:TestApplyRepostFailureDefers`.
- A Returned shows only the run's own part of the transcript, `internal/dispatch/decide_returned_test.go:TestReturnedDetailAndLink`.
- A Returned is investigated at most once, and never one that `apply` posts itself, `internal/dispatch/decide_investigate_test.go:TestInvestigateSkipsReturnsApplyPosts`.
- An investigation is read-only by measurement before and after, not by promise, `internal/dispatch/decide_investigate_settle_test.go:TestInvestigateSettleNoRunStateIsWrote`.
- The `restart` field of a hands Question carries a trigger key, never a command, `internal/dispatch/apply_test.go:TestApplyHandsQuestionRestartIsNeverACommand`.
- A review counts as processed only when a trusted marker names the latest review's SHA, `internal/dispatch/roborev_test.go:TestRoborevStaleMarkerStaysOpen`.
- A refused merge is noted against its head, and a new head voids the note, `internal/dispatch/decide_merge_test.go:TestMergeReady`.
- The pusher checks and pushes from its own bare clone without global git config, `internal/pusher/floor_test.go:TestFloorIgnoresWorktreeGitConfig`.
- A check that cannot run is red, and a failing reviewer is a reject, `internal/pusher/lint_test.go:TestLintMissingBinaryIsRed`.
- A workflow that can run before the merge always gets the security review, `internal/pusher/policy_test.go:TestClassPreMergeWorkflowDispatch`.
- The intent review applies only to changed workflows that add no event, action or permission, `internal/pusher/intent_test.go:TestInIntentClassNewFileAndUnparsable`.
- The answer `push` lifts the review, never a red floor, `internal/pusher/pusher_test.go:TestPermitDoesNotLiftRedFloor`.
- Any other answer goes to git first, then to a classifier in an empty temp dir, `internal/cli/answer_classifier_test.go:TestClassifyAnswerRunsInEmptyTempDir`.
- After a manual push the tick starts the pusher once per question, never with a permit, `internal/dispatch/decide_test.go:TestPushedQuestionStartsPusherWithoutPermit`.
- A Herstel goes only for a real red, never `COULD NOT CHECK`, and at most two rounds, `internal/dispatch/decide_test.go:TestRepairCeiling`.
- A schedule has at most one open run, `internal/runs/scheduled_test.go:TestTakeScheduledClaimsPerSchedule`.
- A scheduled run starts only on the tick host, without MCP, `internal/cli/tick_scheduled_test.go:TestTickScheduledSpawnHasToolsAndNoMCP`.
- A scheduled run lands only through a PR after an all-or-nothing postcheck, `internal/scheduled/postcheck_test.go:TestPostcheckRejectsAPathOutsideAllowed`.
- A failed scheduled run stays unseen until a human marks it, `internal/runs/scheduled_unseen_test.go:TestUnseenFailedThenDoneStays`.
- The triage model never overrides a fixed rule, `internal/triage/judgment_test.go:TestValidateGate0FromGo`.
- A defect in the estimate never rejects a judgment, `internal/triage/judgment_test.go:TestValidateEstimate` and `internal/triage/judgment_test.go:TestValidateEstimateMissingFieldIsUnknown`.
- The comment shows the estimate with its source, `internal/triage/outcome_test.go:TestCommentShowsEstimate`.
- A new triage adds an estimate version and never overwrites one, `internal/triage/estimate_store_test.go:TestRecordEstimateVersions`.
- A failing estimate store never stops triage, `internal/cli/triage_test.go:TestTriageEstimateFailureDoesNotStopTriage`; the estimate is stored once the comment is placed, `internal/cli/triage_test.go:TestTriageEstimateStoredWhenLaterStepFails`.
- A triage judgment reads only a throwaway export of `origin/<default branch>`, `internal/cli/triage_export_test.go:TestExportTree`.
- Triage rereads an issue before its first write, `internal/cli/triage_test.go:TestTriageRecheckSkips`.
- The tick rewrites every run view each tick, and `serve` reads only that, `internal/cli/tick_test.go:TestTickRunViewWhenNotDue`.
- Waiting time has one cause per moment, and time without a source is `unexplained`, `internal/telemetry/timeline_test.go:TestTimelineGapIsUnexplained`.
- A trajectory gets `standard` as soon as telemetry creates or links it; the first claim fixes the arm for good, and overrides that provisional one only while the trajectory has no run, `internal/telemetry/record_test.go:TestEnsureTrajectorySetsStandard`, `internal/runs/runs_test.go:TestTakeAppliesToTelemetryCreatedTrajectory` and `internal/runs/runs_test.go:TestTakeKeepsTrajectoryAssignment`.
- The reviewer comparison counts each reviewer by its own severity, `internal/review/compare/tally_test.go:TestTally_CounterfactualUsesOwnSeverity`.
- A forge read (GET) that gets a 502, 503 or 504 is retried once after a backoff, a write never, `internal/forge/github_test.go:TestReadRetriesTransient5xxOnce` and `internal/forge/github_test.go:TestWriteIsNotRetried`.
- The runs view is one `dispatch.RunsDoc`; empty lists marshal to `[]`, so the endpoint and `lighthouse runs --json` print the same JSON, `internal/dispatch/view_test.go`.
- `cron.Parse` never panics and `Last` never passes now, `internal/cron/fuzz_test.go:FuzzParse` (fuzz in CI, see [meta](meta.md)).
- A missing skill fails the gate of `reflect` and `map-refresh` with `COULD NOT CHECK`, never a skip, `internal/scheduled/reflect/window_test.go:TestGateMissingSkillIsErrorNotSkip` and `internal/scheduled/maprefresh/maprefresh_test.go:TestGateMissingSkillIsErrorNotSkip`; every schedule of this repo binds, `internal/cli/schedule_self_test.go:TestOwnSchedulesBind`.
- A new reflect lesson needs findings of this repo from at least `min_trajectories` trajectories, and a finding of another repo never reaches the corpus, `internal/scheduled/reflect/check_test.go:TestCheckRejectsTooFewTrajectories`, `internal/scheduled/reflect/check_test.go:TestCheckRejectsOtherRepoID` and `internal/scheduled/reflect/findings_test.go:TestLoadFindingsOtherRepoExcluded`.
- A reflect round with nothing to decide posts nothing, yet its window moves on, `internal/scheduled/reflect/finish_test.go:TestFinishEmptyResultNoIssueButWindowAdvances`.
- `unpark` takes `blocked_issue` off and then puts back the `needs_action` a block saved (`issuestate.Restore`); when it came back the item goes to To do instead of `Controller`; a failed restore is a log line, never a failed unpark, `internal/dispatch/apply_test.go:TestApplyUnparkRestoresTheSavedAction` and `internal/dispatch/apply_test.go:TestApplyUnparkLogsAFailedRestore`.

## Where to start reading

- `internal/dispatch/decide.go`: what a tick decides, and from which snapshot.
- `internal/runs/runs.go`: the claim and the run state.
- `internal/workplace/workplace.go`: the contract every adapter keeps.

## Rejected approaches

- A second harness for runs; Codex stays the reviewer (direction doc, N1).
- A merge of a PR that is not the run's own (N3, left to #813), or a switch that turns merging off per repo. A decider per decision point in `[decisions]` is allowed: by default a green PR still merges itself.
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
- A timer or process per scheduled job: it bypasses the workplace and the brake.
- A second store for reflect lessons, or a fixed finding key Go counts: the decision issue is all a round keeps, and a key list would become a second taxonomy; the agent clusters, Go counts trajectories.
- Fix-pr or a resume for a scheduled run: a fresh start next period is simpler.
- Freeing a slot only after a successful stop: it couples every start to its closing run.
- The pusher inline in the tick: a review takes minutes and the token would live in the tick.
- The tick spotting unpushed workflow commits itself: guesswork; `next: push-workflows` is explicit.
- A run declaring that a workflow fits the intent: the run would judge its own work.
- The answer classifier before the git check: `ok` on a pushed SHA would run the pusher for nothing.
- Stored waiting-time columns per trajectory: a second store of what `runs` already knows.
- Reading a run's cause back from its stored prompt: the prompt text would become a storage format.
- A `seen_at` column or notification table for failed scheduled runs: a forgotten close path would fail silently; the unseen list is a query over `runs`.
- Workspace cleanup inside the pure decide: decide runs only for a due repo.

## Known pitfalls

- Kenn-forge has no endpoint to stop a session: `Stop` ends the unit with `systemctl --user stop` or `pkill`; without it the runtime limit and the silence rule enforce nothing.
- A merge refusal that fix-pr cannot repair (a required review) costs exactly one fix-pr run.
- A failed stop of a closing run lets one tick run one session above `slots`.
- The pusher floor holds against accidents, not against a lying run: a forged `push` answer or roborev record drops that check, while git checks, policy and linters stay.
- The `runs` table has no trigger `repair`: apply claims a repair resume as `answer`.
- The idle count advances per full gather, so the idle backstop takes hours, not minutes.
- A node that misses `PUT usage` keeps its last pause and alarm until it is reachable again.
- A wait marker outlives its label: if someone removes `blocked_external` by hand and sets it again later, the newest trusted marker still applies, so an old `until` date in the past releases the issue at the next tick (accepted risk; `lighthouse state` with a new date or `none` replaces it).
- A failed `issuestate.Restore` after an `until` release is not retried: the label is off, so the issue is no longer listed. The tick line names the recovery, `lighthouse state restore <nr>`.
- A reflect lesson is its key, and a decision counts only in the open and the last closed reflect issue: a lesson rejected two rounds back, or one under a renamed key, comes back as new.

### Known limits

- A legacy (pre-migration) Vraag permits through the `sha` field of the Question comment, which is not bound to its author; this was already so.
- A yes on a decisions-change Question for a PR that is no longer open does nothing; the issue comes back through the idle rule.
- The manual `lighthouse run` does not read `[decisions]`.
- A duplicate Decision is possible when a post succeeds and the claim then fails.
