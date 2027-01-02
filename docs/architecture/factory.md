---
on_the_way:
  - path: internal/pins
    issue: 891
    summary: Pins for every repo, with a lane through init.
  - path: .github/workflows/pins.yml
    issue: 891
    summary: The upstream-pins lane that will ship with init.
  - path: internal/scheduled/reflect
    issue: 723
    summary: The reflect scheduled job, on its way into the binary for every repo.
  - path: internal/scheduled/maprefresh
    issue: 723
    summary: The map-refresh scheduled job, on its way into the binary for every repo.
repo_only:
  - path: internal/cli/comparereviewers.go
    issue: 893
    reason: The reviewer comparison is a lighthouse-only tool.
---

# Factory

<!-- lighthouse:begin architecture -->
## Factory

| Area | Contents |
|---|---|
| [core](core.md) | 48 packages: internal/automemory, internal/bashwrites, internal/boardstart, internal/checkinstr, internal/checkpointscan, internal/codelang, internal/commitgate, internal/datadir, internal/deadline, internal/dirglob, internal/evidence, internal/flock, internal/fnmatch, internal/forge, internal/frontmatter, internal/gitinvocations, internal/gitpath, internal/history, internal/hook, internal/hookcheck, internal/hooks, internal/issuestate, internal/levellog, internal/levelreport, internal/levels, internal/mdlinks, internal/orderedjson, internal/postartefact, internal/prbody, internal/procrun, internal/protocol, internal/pytext, internal/repoidentity, internal/review, internal/roborev, internal/routemark, internal/secretscan, internal/sensitiverefs, internal/shellcmd, internal/transcripts, internal/turnroots, internal/unblock, internal/vulnscan, internal/weakening, internal/wordcount, internal/workflowguard, internal/worktreeaudit, internal/worktreeroot |
| [dispatcher](dispatcher.md) | 45 packages: internal/brakefaults, internal/contradiction, internal/cron, internal/decision, internal/designmetrics, internal/dispatch, internal/experiment, internal/meminfo, internal/mutation, internal/nodeapi, internal/nodeserve, internal/otelcollector, internal/pusher, internal/repoconfig, internal/review/compare, internal/runs, internal/scheduled (12), internal/scopedrift, internal/scratch, internal/telemetry (9), internal/triage, internal/waitdate, internal/waitsweep, internal/workplace (3) |
| [init](init.md) | 20 packages: internal/agentaudit, internal/agentsmd, internal/agentsview, internal/config, internal/created, internal/deps, internal/hostconfig, internal/initcmd, internal/labelmigrate, internal/labels, internal/localinstall, internal/manifest, internal/otelenv, internal/packs, internal/policy, internal/projectconfig, internal/reconcile, internal/settings, internal/versionskew, pack |
| [meta](meta.md) | 4 packages: internal/architecture, internal/coconut, internal/kpi, internal/maps |
| [packs](packs.md) | 5 packages: internal/complexity, internal/gate, internal/importcheck, internal/importparse, internal/lintcheck |
| [product](product.md) | 8 packages: cmd/lighthouse, internal/checkjson, internal/cli, internal/direction, internal/prompt, internal/redcause, internal/selfupdate, internal/version |
| [questions](questions.md) | 2 packages: internal/questionright, internal/questionstat |
| [server](server.md) | 14 packages: internal/backlogjudge, internal/forgecache, internal/hubsync, internal/inbox, internal/inboxact, internal/overview, internal/priorities, internal/prioweight, internal/report, internal/server, internal/steer, internal/store, internal/telemetry/report, internal/web |
| [settings](settings.md) | 1 packages: internal/settingspr |
| [usage](usage.md) | 3 packages: internal/park, internal/usage, internal/usageguard |
| [packs](packs.md) | 8 packs: core, demo-video, expo, go, node, powershell, python, shell; 8 workflows |

## This repo only

| Area | Contents |
|---|---|
| [core](core.md) | 6 packages: internal/canary, internal/fixturesetup, internal/forge/forgesuite, internal/gitenvscrub, internal/packcontract, internal/scriptcase |
| [dispatcher](dispatcher.md) | 1 packages: internal/telemetry/validation |
| [meta](meta.md) | 7 packages: ci/changelog, ci/domains, ci/guidepin, ci/loop_roadmap, e2e, internal/repopins, internal/stubbin; 4 workflows |
| [packs](packs.md) | 1 packages: contract/gate |
| [product](product.md) | 2 packages: tools/check_cla, tools/servedir; 10 workflows |
| [server](server.md) | 1 packages: internal/telemetry/report/e2efixture |
| — | internal/**/…test (8) |
| — | 6 installed copies of pack workflows |

| Path | Area | Reason |
|---|---|---|
| internal/cli/comparereviewers.go | [product](product.md) | The reviewer comparison is a lighthouse-only tool. [#893](https://github.com/CorneeldH/lighthouse/issues/893) |

## On the way in

| Path | Area | Issue | Summary |
|---|---|---|---|
| internal/pins | [meta](meta.md) | [#891](https://github.com/CorneeldH/lighthouse/issues/891) | Pins for every repo, with a lane through init. |
| .github/workflows/pins.yml | [meta](meta.md) | [#891](https://github.com/CorneeldH/lighthouse/issues/891) | The upstream-pins lane that will ship with init. |
| internal/scheduled/reflect | [dispatcher](dispatcher.md) | [#723](https://github.com/CorneeldH/lighthouse/issues/723) | The reflect scheduled job, on its way into the binary for every repo. |
| internal/scheduled/maprefresh | [dispatcher](dispatcher.md) | [#723](https://github.com/CorneeldH/lighthouse/issues/723) | The map-refresh scheduled job, on its way into the binary for every repo. |
<!-- lighthouse:end architecture -->

Factory is the part of this repository that every repo gets through the binary. Three kinds exist:
what is in the binary (Factory), what only this repo has (This repo only) and what is on its way
in, listed by hand in the front matter. A line under `on_the_way` leaves when the PR with
`Closes #N` for its issue lands (the `factory-close` check turns that PR red until it does); a
`repo_only` line stays.
