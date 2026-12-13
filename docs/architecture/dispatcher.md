---
area: dispatcher
summary: "The tick: gathers, decides and applies runs per repo, in workplaces, within the brake, and merges deterministically."
packages:
  - internal/brakefaults
  - internal/cron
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
  - internal/telemetry
  - internal/telemetry/collect
  - internal/telemetry/recovery/...
  - internal/telemetry/transcript
  - internal/triage
  - internal/workplace/...
---

# Dispatcher

<!-- lighthouse:begin architecture -->
| Unit | Description |
|---|---|
| [internal/brakefaults](../../internal/brakefaults) | Package brakefaults records the periods in which a brake stayed closed because a measurement failed, and tells a human which of them to look at. |
| [internal/cron](../../internal/cron) | Package cron parses five-field cron expressions and finds the most recent scheduled slot at or before a moment, optionally thinned to every n-th week. |
| [internal/dispatch](../../internal/dispatch) | Package dispatch turns forge reads into the per-repo snapshot a tick decides on. |
| [internal/experiment](../../internal/experiment) | Package experiment decides whether a trajectory (repo + issue) takes part in an explore/exploit experiment. |
| [internal/meminfo](../../internal/meminfo) | Package meminfo reads available memory from a /proc/meminfo-shaped file. |
| [internal/nodeapi](../../internal/nodeapi) | Package nodeapi is the wire contract between the tick and lighthouse serve on a kenn-forge node: the route paths, the version and the bodies both sides share. |
| [internal/nodeserve](../../internal/nodeserve) | Package nodeserve is the node-API of lighthouse serve on a kenn-forge node: what the tick does locally on self, serve does here for a run on this node. |
| [internal/pusher](../../internal/pusher) | Package pusher is the deterministic step that pushes workflow changes for a controller run: the run's worktree is untrusted input, so every check reads the pusher's own bare clone. |
| [internal/repoconfig](../../internal/repoconfig) | Package repoconfig reads the parts of a served repository's lighthouse.toml that lighthouse tick needs: the forge slug, the board, and the [controller] table. |
| [internal/review/compare](../../internal/review/compare) | Package compare reads the review records for the first comparison of #573: what the second reviewer adds to the first. |
| [internal/runs](../../internal/runs) | Package runs keeps the run state of the dispatcher: which issue or schedule has an open run, and how often a trigger has been tried. |
| [internal/scheduled](../../internal/scheduled) | Package scheduled plans and describes scheduled runs: jobs the controller starts on a cron schedule instead of on an issue. |
| [internal/scheduled/archscan](../../internal/scheduled/archscan) | Package archscan is the scheduled job architecture-scan: a periodic, unattended scan of the architecture of a repository that leaves one decision issue. |
| [internal/scheduled/mapplanned](../../internal/scheduled/mapplanned) | Package mapplanned holds the parts of the map-planned job. |
| [internal/scheduled/maprefresh](../../internal/scheduled/maprefresh) | Package maprefresh is the scheduled job map-refresh: it keeps the codebase map (the documents a map command such as /gsd-map-codebase writes) fresh without a human deciding each period whether a refresh is worth it. |
| [internal/scheduled/mapreview](../../internal/scheduled/mapreview) | Package mapreview is the scheduled job map-review: it has a model hold the what and why of the catalog (docs/site/data/catalog.json) against the code each item's ref points at. |
| [internal/scheduled/measurerecovery](../../internal/scheduled/measurerecovery) | Package measurerecovery is the scheduled job measure-recovery: per served repo it runs the recovery measurement of `lighthouse measure-recovery` (recovery.Measure) on the repo's clone, in the controller's process and without an agent (scheduled.Direct). |
| [internal/scheduled/reflect](../../internal/scheduled/reflect) | Package reflect is the scheduled job reflect: it has a skill read what people asked of Claude in the sessions of a repository and write one document of candidate skills. |
| [internal/scheduled/safefs](../../internal/scheduled/safefs) | Package safefs holds the file operations of scheduled jobs that never follow a symlink the agent may have left in the work tree. |
| [internal/scheduled/scheduledtest](../../internal/scheduled/scheduledtest) | Package scheduledtest is test support for packages that exercise scheduled runs. |
| [internal/telemetry](../../internal/telemetry) | Package telemetry holds the data model logic for run and session telemetry. |
| [internal/telemetry/collect](../../internal/telemetry/collect) | Package collect assigns transcript lines to runs and keeps the per-session sidecar of lighthouse and pack versions that the SessionStart hook writes and the collector reads. |
| [internal/telemetry/recovery](../../internal/telemetry/recovery) | Package recovery measures the recovery after merge of the PRs of a repo and records the traits of their trajectories. |
| [internal/telemetry/recovery/recoverytest](../../internal/telemetry/recovery/recoverytest) | Package recoverytest is test support for packages that exercise the recovery measurement: a narrow fake forge and a rig of a bare origin, a clone and a database. |
| [internal/telemetry/transcript](../../internal/telemetry/transcript) | Package transcript parses Claude Code session transcripts (JSONL) into de-duplicated per-message token usage. |
| [internal/triage](../../internal/triage) | Package triage is the pure logic of lighthouse triage (spec 2026-11-01-triage-design). |
| [internal/workplace](../../internal/workplace) | Package workplace is the dispatcher's view of a forge workspace: prepare one, start an agent in it, read its sessions, stop it and remove the workspace. |
| [internal/workplace/kennforge](../../internal/workplace/kennforge) | Package kennforge talks to the kenn-forge HTTP API. |
| [internal/workplace/kennforge/kennforgetest](../../internal/workplace/kennforge/kennforgetest) | Package kennforgetest holds the HTTP fakes of kenn-forge for tests: a fleet hub and a stateful forge. |
| [internal/workplace/local](../../internal/workplace/local) | Package local is the Workplace adapter that needs no Kenn-Forge: a git worktree and a detached `claude -p`. |
| [internal/workplace/workplacetest](../../internal/workplace/workplacetest) | Package workplacetest is the contract every workplace.Workplace adapter keeps. |

**Depends on:** [core](core.md), [init](init.md), [meta](meta.md), [product](product.md), [server](server.md), [usage](usage.md)

**Used by:** [core](core.md), [init](init.md), [meta](meta.md), [product](product.md), [server](server.md)
<!-- lighthouse:end architecture -->

## What it does

The dispatcher is the controller of `lighthouse tick`: it starts, resumes, merges and gives back
issue runs and scheduled runs without anyone watching. Each tick builds one snapshot per served
repo from the forge and the run state, decides on it with pure rules, and applies the decisions
in a workplace (a local git worktree with a detached `claude -p`, or a kenn-forge workspace). All
starts pass the same brake: the usage window, the free memory of the host and the free slots. The
tick also merges a finished PR itself, on the SHA it measured, and hands workflow changes to the
workflow pusher, so no session ever holds merge rights or a token with `workflow` scope.

## Main flows

- **Gather, decide, apply.** `internal/dispatch` turns forge reads into a snapshot
  (`gather.go`, `snapshot.go`), decides per repo (`decide.go` and its `decide_*` siblings) and
  applies the actions (`apply.go`). The brake lives in `brake.go`, fed by the usage alarm and the
  PAUSE flag (usage area) and by `internal/meminfo`. `internal/repoconfig` reads the
  `[controller]` table of each served repo.
- **The claim.** `internal/runs` keeps the run rows in the shared SQLite database: an open row is
  the claim, a trigger counts its attempts, and a run without run state is given back.
- **Workplaces.** `internal/workplace` is the one contract (prepare, start, sessions, stop,
  remove), kept by `internal/workplace/workplacetest`; `internal/workplace/local` and
  `internal/workplace/kennforge` are the adapters. On a kenn-forge node `internal/nodeserve`
  serves the node API that `internal/nodeapi` defines, so a tick can act on a remote node.
- **Scheduled runs.** `internal/scheduled` plans jobs from the `[[schedule]]` entries with
  `internal/cron`, starts them through the same claim and brake, and checks what the agent left
  behind; each job (`archscan`, `mapplanned`, `maprefresh`, `mapreview`, `measurerecovery`, `reflect`) is a
  subpackage, and `internal/scheduled/safefs` never follows a symlink from the work tree.
- **Merging and pushing.** The tick merges a ready PR on the measured head; `internal/pusher`
  pushes workflow changes after its own checks (lint, intent review in a sandbox) on its own bare
  clone, because the run's worktree is untrusted input. Its intent review reads the spec and plan
  from the chains in the issue (trusted authors only, `Deps.Trust`) and from the branch commit,
  never from a file in the worktree.
- **The work file at a start.** A spec or plan is a work file that git ignores, so a fresh
  worktree lacks it. Before a start `internal/dispatch` restores it from the chain in the issue
  comments (`EnsureWorkFile`, trusted authors only); on a kenn-forge node the file travels in the
  optional `file` field of the relocate request. A node older than this change answers 422 and the
  start becomes `start_failed`.
- **Triage.** `internal/triage` holds the pure rules of `lighthouse triage`, which forwards
  waiting issues to the tick.
- **Measuring.** `internal/telemetry` and its subpackages assign transcript lines to runs,
  parse token usage, and measure the recovery after merge per PR; `internal/experiment` decides
  whether a trajectory takes part in an explore/exploit experiment, and `internal/review/compare`
  measures what a second reviewer adds.

## Invariants

- Two processes never take the same claim,
  `internal/runs/process_test.go:TestClaimTwoProcesses`.
- A failed start gets one more attempt, after which the trigger is spent,
  `internal/runs/runs_test.go:TestSecondStartFailedSpendsTrigger`.
- A scheduled start passes the same brake as an issue run,
  `internal/dispatch/decide_scheduled_test.go:TestDecideScheduledStartUnderClosedBrake`.
- A slot freed by a closing run is free in the same tick, and the brake never counts below zero,
  `internal/dispatch/decide_freed_test.go:TestClosingRunFreesSlotSameTick` and
  `internal/dispatch/brake_test.go:TestBrakeFreedNeverBelowZero`.
- The tick merges only the commit it measured, and refuses a moved or foreign head,
  `internal/dispatch/apply_scheduled_finish_test.go:TestApplyScheduledMergeOnlyThePushedCommit`
  and `internal/pusher/merge_test.go:TestMergeRefusesAMovedOrForeignHead`.
- A workflow change after the push is never merged by the tick,
  `internal/pusher/merge_test.go:TestMergeRefusesWorkflowChangeAfterPush`.
- The merge token goes only to the merge client, and a reviewer never sees a token,
  `internal/pusher/merge_test.go:TestMergeTokenOnlyToTheMergeClient` and
  `internal/pusher/review_test.go:TestReviewerEnvHasNoToken`.
- The pusher never reads a spec or plan file in the worktree of a run,
  `internal/pusher/intent_test.go:TestIntentDocsNeverReadsWorktreeFile`.
- Only comments of trusted authors reach a run as spec or plan,
  `internal/dispatch/relocate_test.go:TestEnsureWorkFileUntrustedOnlyFails` and
  `internal/pusher/intent_test.go:TestIntentDocsIgnoresUntrustedAuthor`.
- A start without a trusted chain for its work file fails instead of starting blind,
  `internal/dispatch/apply_test.go:TestApplierStartWithoutTrustedChainFails`.
- Every workplace adapter keeps the one contract,
  `internal/workplace/local/contract_test.go:TestContract` and
  `internal/workplace/kennforge/contract_test.go:TestContract`.

## Where to start reading

- `internal/dispatch/decide.go`: what a tick decides, and from which snapshot.
- `internal/runs/runs.go`: the claim and the run state.
- `internal/workplace/workplace.go`: the contract every adapter keeps.

## Rejected approaches

- A second harness for runs; Codex stays the reviewer (direction doc, N1).
- A merge of a PR that is not the run's own, or a switch that turns merging off per repo (N3).
- The pusher reading the spec and plan from the worktree: the worktree is untrusted input, so the
  issue chain is the source.
- The comment id or a content hash as the key between work file and run: see [meta](meta.md).

## Known pitfalls

None recorded yet.
