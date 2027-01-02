---
area: product
summary: The lighthouse binary and its command line, self-update, releases, the website and the documentation for users.
packages:
  - cmd/lighthouse
  - internal/checkjson
  - internal/cli
  - internal/direction
  - internal/prompt
  - internal/redcause
  - internal/selfupdate
  - internal/version
  - tools/check_cla
  - tools/servedir
paths:
  - path: docs/site/
    summary: The static website with download, install guide and the reference of the chain, without a build step.
  - path: .github/workflows/release.yml
    summary: Tags and publishes a release with binaries per platform and checksums.
  - path: .github/workflows/build.yml
    summary: Builds the release binaries and the embedded UI for a tag.
  - path: .github/workflows/release-train.yml
    summary: Splits a release branch off main and moves it forward hourly, from candidate to release.
  - path: .github/workflows/prerelease.yml
    summary: Builds a prerelease for a test or release candidate tag.
  - path: .github/workflows/dev-build.yml
    summary: Makes a dev build after a merge to main that adds a releasable changelog fragment.
  - path: .github/workflows/windows-measure.yml
    summary: "The Windows gate on every PR: hooks, platform tests and e2e on native Windows in Git Bash."
  - path: .github/workflows/guide-init.yml
    summary: "Runs the init steps of the agent install guide with an ignored `.claude/`, on Linux and in Git Bash on Windows."
  - path: .github/workflows/macos.yml
    summary: "The macOS tests a release waits for, and a warning after a merge to `main`."
  - path: .github/workflows/pages.yml
    summary: Publishes the website.
  - path: .github/workflows/cla.yml
    summary: Runs the CLA gate on every pull request.
  - path: docs/install.md
    summary: The install guide for agents and people.
---

# Product

<!-- lighthouse:begin architecture -->
| Unit | Description |
|---|---|
| [cmd/lighthouse](../../cmd/lighthouse) | Command lighthouse installs the lighthouse packages into a repository. |
| [internal/checkjson](../../internal/checkjson) | Package checkjson holds the shared envelope for the JSON output of the checks. |
| [internal/cli](../../internal/cli) | Package cli defines the lighthouse command line. |
| [internal/direction](../../internal/direction) | Package direction checks the shape of the direction documents of a repo: the strategy, the tenets and one area file per area label. |
| [internal/prompt](../../internal/prompt) | Package prompt reads answers and payloads from a shared input stream. |
| [internal/redcause](../../internal/redcause) | Package redcause separates red CI caused by the environment from red caused by code. |
| [internal/selfupdate](../../internal/selfupdate) | Package selfupdate replaces the running lighthouse binary with the latest GitHub release, after verifying its SHA-256 checksum. |
| [internal/version](../../internal/version) | Package version reports the version of the lighthouse binary. |
| [tools/check_cla](../../tools/check_cla) | Command check_cla is the CLA gate: every identity in a pull request must be covered by the signature register. |
| [tools/servedir](../../tools/servedir) | Command servedir serves one directory over HTTP, for looking at a static site locally. |
| [docs/site/](../site) | The static website with download, install guide and the reference of the chain, without a build step. |
| [.github/workflows/release.yml](../../.github/workflows/release.yml) | Tags and publishes a release with binaries per platform and checksums. |
| [.github/workflows/build.yml](../../.github/workflows/build.yml) | Builds the release binaries and the embedded UI for a tag. |
| [.github/workflows/release-train.yml](../../.github/workflows/release-train.yml) | Splits a release branch off main and moves it forward hourly, from candidate to release. |
| [.github/workflows/prerelease.yml](../../.github/workflows/prerelease.yml) | Builds a prerelease for a test or release candidate tag. |
| [.github/workflows/dev-build.yml](../../.github/workflows/dev-build.yml) | Makes a dev build after a merge to main that adds a releasable changelog fragment. |
| [.github/workflows/windows-measure.yml](../../.github/workflows/windows-measure.yml) | The Windows gate on every PR: hooks, platform tests and e2e on native Windows in Git Bash. |
| [.github/workflows/guide-init.yml](../../.github/workflows/guide-init.yml) | Runs the init steps of the agent install guide with an ignored `.claude/`, on Linux and in Git Bash on Windows. |
| [.github/workflows/macos.yml](../../.github/workflows/macos.yml) | The macOS tests a release waits for, and a warning after a merge to `main`. |
| [.github/workflows/pages.yml](../../.github/workflows/pages.yml) | Publishes the website. |
| [.github/workflows/cla.yml](../../.github/workflows/cla.yml) | Runs the CLA gate on every pull request. |
| [docs/install.md](../install.md) | The install guide for agents and people. |

**Depends on:** [core](core.md), [dispatcher](dispatcher.md), [init](init.md), [meta](meta.md), [packs](packs.md), [questions](questions.md), [server](server.md), [settings](settings.md), [usage](usage.md)

**Used by:** [core](core.md), [dispatcher](dispatcher.md), [init](init.md), [server](server.md), [settings](settings.md)
<!-- lighthouse:end architecture -->

## What it does

Product is lighthouse as someone else gets it: one binary, downloaded from a release or the
website, installed with an agent and one guide, that updates itself. The binary's command line
(`cmd/lighthouse` and `internal/cli`) is the shell around every other area: each subcommand is a
thin cobra command that reads flags and configuration and calls the package of its area. Releases
are automatic, with binaries per platform and SHA-256 checksums, and come only from a commit on
which the macOS tests were green. The area also owns `lighthouse direction check`, the shape
check of the direction documents of a repo, `lighthouse direction refs <file>`, which checks the
direction IDs a spec or plan cites, and the CLA gate on contributions.

## Main flows

- **The command line.** `cmd/lighthouse/main.go` calls `internal/cli`, whose `root.go` adds every subcommand; to find where a command works, open its file in `internal/cli` and follow the call.
- **Retired directories.** `internal/cli/architecture.go` passes `[paths] retired` to `architecture check`, which reports every tracked file under such a directory in any repo, with or without `go.mod` ([levende-docs.md](../levende-docs.md)).
- **Evidence publish.** `internal/cli/evidence.go`: `lighthouse evidence publish <png> --issue <nr> --command <cell>` prints a UI Evidence screenshot link ([ui-evidence.md](../ui-evidence.md)).
- **Scratchpad housekeeping of the tick (#1255).** `internal/cli/tick_scratch.go` warns when the scratchpads of Claude Code are on tmpfs and removes dead ones after 3 days; the logic is in `internal/scratch` (dispatcher area), see *Scratchpads van Claude Code* in [tick.md](../tick.md#scratchpads-van-claude-code).
- **The three clocks (#852).** `lighthouse trajectory <issue>` (`internal/cli/trajectory.go`) prints the eight clocks of an issue under a `Clocks` heading, and as `clocks` in `--json`, and stores them in `trajectory_clocks`. The triage estimate of an issue (#1227) is not one of these clocks: it lives in its own table `triage_estimates` (see *Triage estimate* in [dispatcher.md](dispatcher.md)). `lighthouse telemetry clocks collect` (`internal/cli/telemetry_clocks_collect.go`) does the same for every trajectory of the repo: it writes to `lighthouse.db`, prints one summary line, and a forge error on one issue skips that issue only (a line on stderr).
- **Work file and docs subcommands.** `internal/cli/postartefact.go` adds `post-artefact fetch` (restores a spec or plan work file from the chain on the issue, trusted authors only) and `internal/cli/architecture.go`
  adds `architecture affected [--commit] [--except]` (areas a diff touches; exits 1 while one has no doc change) and
  `architecture closes` (factory.md). `internal/cli/map.go` adds `map check` (catalog and views against the code; exit 1,
  or 3 for `COULD NOT CHECK`) and `map generate` (missing items, never a human's text; [meta.md](meta.md)).
  `handle-return <nr> [--note]` (`internal/cli/handlereturn.go`) posts a `🤖 Afgehandeld` under the
  last `🤖 Teruggegeven`, for a trusted token login only. `state controller <nr> [--after-week|--withdraw]` (`internal/cli/statecontroller.go`) hands an issue to the controller, now or after the usage week, or takes it back ([dispatcher.md](dispatcher.md)). `compare-reviewers` is `Hidden: true`. `lighthouse tick` builds the judge of the `question` decision point from `[dispatch.question_judge]` (`internal/cli/question_judge.go`), and the judge of `adopt` in `internal/cli/adopt_judge.go` (`[dispatch.judges.adopt]`, else `question_judge`); the judge of `permission` comes from the same table (`internal/cli/permission_judge.go`) and reads the prompt's tool and path in the run's resolved worktree; `lighthouse run` never calls it ([dispatcher.md](dispatcher.md#decision-points)).
  With `forge.status = "labels"`, `internal/cli/forges.go` opens the forge without a board; `forge issue status`, `triage`, `serve` and `tick` keep the status in a label ([dispatcher.md](dispatcher.md)). `tick` also reads the failed jobs of an open red PR (`internal/cli/ci_rerun_jobs.go`, `withFailedJobs`) when the decider of `ci-rerun` is not the default rule, so the decision point has a job to name ([dispatcher.md](dispatcher.md)).
- **CLI first (tenet H).** Every API operation of `serve` has a CLI command that calls the same Go
  function and prints the same JSON, read fresh with no running `serve`: `inbox`, `questions`, `returned`, `priorities`, `contradictions` (`internal/cli/contradictions.go`: open issues that contradict themselves, with the command that repairs each; read-only, [dispatcher.md](dispatcher.md))
  (with no token variable they fall back on `gh auth token`, see [server.md](server.md); the text form of `inbox` ends with a line `not shown, outside the milestone focus: <repo> (<n>), …` when the milestone focus of *Needs session* leaves issues out), `telemetry components|coverage|timeline|trajectories [id]`, `level` and `steer` (`internal/cli/steer.go`, the report behind the *Steer* tab).
  `telemetry collect` reads Codex and OpenCode through agentsview and compares Claude Code with it ([telemetry-bronnen](../telemetry-bronnen.md)); its agentsview pass also writes the `agentsview.*` score records of closed sessions (#832, [scores](../scores.md#de-scores-agentsview-832)); the base hook `session-chain-check` records the chain skill and branch of a session as time windows, from which the OTel pass assigns usage to a chain part (`usage.chain_part`, #826); `telemetry compare` shows that comparison and is a CLI command only, with no `serve` endpoint ([server.md](server.md)). Exceptions: `get-health` and `get-latest-comment`; `internal/cli/api_parity_test.go` holds it.
- **coconut-audit (#853 and #1344).** `internal/cli/coconutaudit.go` prints `lighthouse coconut-audit [--json] [--since] [--transcripts-dir]`, built by `internal/coconut`: per gate, hook, section and skill what it ran, caught and cost, from the level log and report (`internal/levelreport`) and, for skills, the loads in the session transcripts of this machine (`kpi.SkillLoads`). A value is measured or carries a reason (`unmeasured`); nothing is guessed. A part gets a proposal only after `MinMeasuredDays` (28) days; the run floor (`MinMeasuredRuns`, 20) is not used in part 1. It only proposes: nothing is switched off. The scheduled job `coconut-audit` (`internal/scheduled/coconutaudit`, quarterly, see [tick.md](../tick.md#job-coconut-audit)) runs it and opens one decision issue with the candidates. Sections and tests are measured too (#1344, below).
- **coconut-audit sections and tests (#1344).** A section is a mandatory part of a PR body (`evidence`, `no-issue`) or of a merged PR (`changelog-fragment`). `coconut.Build` draws a sample of at most 5 merged PRs per section (`SampleMax`) and a Codex judge gives a verdict per PR (`ran`, `caught`); the candidates of the sample are named per `section:<name>#<pr>` in the decision issue as evidence for a human, and nothing is switched off automatically. Codex is required: without it the section is `unmeasured` with a reason, never 0. The judge runs with a clean `CODEX_HOME`, a timeout of 2 minutes per call and a total deadline of 10 minutes, and only in the audit, never in a hook; there is no same-family check, because nothing in code decides the family of the judge. The sample reads the merged PRs of the last 92 days at most (a quarter, `sampleWindowDays`; from the install or `--since` when that is later), because a search over a longer period fails above 1000 results; the gate history is not bounded by it. The changelog-fragment section reads the PR files newest merge first, one call per PR, until 5 PRs with a fragment are found (never one call per merged PR), on GitHub only; other forges report `not supported on this forge`. Tests are measured from the gate-run history: `commitgate` writes one row per gate run to the table `test_gate_runs` in `lighthouse.db` (`internal/hooks` recorder, `store` migration 0049, key `coconut.RepoKey`, so `internal/hooks` now depends on `internal/coconut`), and `coconut.Build` reads it read-only (`store.OpenReadOnly`). The history starts at deployment and covers interactive sessions only: a controller run cannot write the database. It counts per gate run, not per test, so per-test failure is not known; a gate run where every selector skipped still counts as `ran` (a known inflation); a run that ends in `COULD NOT CHECK` is not recorded. Terms: [woordenlijst](../woordenlijst.md). **coconut-audit limits.** A transcript prefix can count a neighbouring repo with the same path prefix. A flat worktree directory shared by several repos (such as `~/worktrees/<name>`) becomes a prefix and counts their sessions, because neither exclusion (parent of the main checkout, ancestor of `$HOME`) catches it; an absolute `worktree.root` outside the main checkout is deliberately not used as prefix. The text form shows `ran` and `caught`; the unmeasured reasons are in `--json`. Scope is the transcripts of this machine only. `measured_days` counts from the install date (or `--since`), not from when a component went to `log` or was added: a component that switched stand or arrived with a pack upgrade less than 28 days ago can show a `candidate_off` after fewer days of real data; a per-component start time is a follow-up.
- **Version and self-update.** `internal/version` reports the build-time version and reads `vcs.revision` and `vcs.modified` from the build info;
  `lighthouse version` adds `ui: <commit> (<status>)`, the commit and status (`ok`, `stale`, `unknown`, `release`) of the embedded UI from `internal/web`. `internal/selfupdate`
  replaces the binary with the newest release of its channel (checksum verified, no downgrade).
  `--channel release|dev` stores it in `~/.config/lighthouse/channel`: `release` reads `/releases/latest`,
  `dev` the highest semver of the release list (drafts skipped). The new binary then runs hidden
  `self-update --check-repos`: a `repo <dir> does not load: <error>` line per failing `[dispatch] repos` entry (exit 0).
- **Releases.** The release workflows tag and publish; a hand-set tag is not the way (see `docs/releasing.md`). `ci/changelog` (meta) assembles the notes from `changelog.d/`.
- **The website.** `docs/site/` is a static site (HTML, CSS, ES modules; no build step, framework or external library), published as it is by `pages.yml`. One component, `docs/site/map.js`,
  draws the maps from hand-written JSON in `docs/site/data/`. The node tests
  (`node --test "docs/site/test/*.test.mjs"`) compare that JSON with `pack/`, `hooks.json`,
  `config.py`, `build.yml` and `internal/initcmd/testdata/places.golden`, so a map cannot go stale
  silently; run them after touching `docs/site/` (a reader listed for a key, a skill too, must name it in its text). `tools/servedir` serves it locally.
- **The install page.** `docs/site/install.html` leads with a block per platform that downloads the binary and `SHA256SUMS` from `releases/latest/download/`, verifies the checksum and only
  then moves the binary to `~/.local/bin`. `docs/site/platform.js` picks the platform;
  `docs/site/download.js` opens that block and fills the release label.
- **Direction.** `internal/direction` checks the strategy, the tenets and one area file per area
  label, with headings from `.lighthouse/headings.toml` in any language variant. `CheckRefs`
  reads a spec or plan and checks every `strategie/S<n>`, `<area> N<n>` and `uitgangspunt <letter>`
  against those documents: an unknown ID or a lapsed tenet is a finding; an unset direction path
  skips that kind with a line saying so. It checks that the ID exists, not whether the work fits
  it: that is the reviewer's judgement. `DocIDs` lists the IDs one document holds by the same rules (the backlog judgment of #439 uses it). It is not in CI, because spec and plan are gitignored work files; `review-spec` and `review-plan` run it (issue #774). The shape check also wants a *deliberately open* section (`strategy_open`, `**O<n>**` bullets) in the strategy, and a column field `*Kolom: intent|taste|context*` on every direction point (`internal/direction/columns.go`); that check switches on only once any document carries a field (then exactly one per point; a lapsed tenet is exempt). `[paths] taste_strategy` and `context_strategy` (no default, no seeding) are read like the strategy, for headings and `S`/`O` IDs, and never column-checked. Details: the [direction document](../richting.md).
- **Triage and blockers.** `lighthouse triage` (`internal/cli/triage.go`) no longer stops an issue with an open blocker at gate 0: it judges the issue and writes the comment, and the issue stays off `Controller`, unless its only open blocker is already active (on `Controller`, or with an open run in the repo).
- **A red PR.** The core skill `fix-pr` runs `lighthouse red-cause <pr>`. Per red check,
  `internal/redcause` asks: is it also red on the default branch (`red_on_main`; null when
  unsure), does the diff touch the failed packages, and does the log match a known environment
  pattern. `omgeving` (environment) needs `red_on_main` true, `diff_touches` false and a known
  pattern; `code` is a red check the diff touches that is green on the default branch; the rest is
  `onbekend` (unknown). The pattern list lives in the table of `internal/redcause`; `timed out` is
  not in it, because Go's `panic: test timed out` is a code failure. Output: a JSON array of
  `check`, `red_on_main`, `diff_touches`, `env_pattern`, `conclusion` and `reasons`; exit 0 also for
  environment and unknown, 1 on an error, 2 on a usage or config error. Blind spots: `go.work`,
  `vendor/modules.txt`, cgo, CI config changes.
- **Contributions.** `tools/check_cla` checks that every identity in a pull request is signed.
- **demo-video on the website and in the docs.** The pack is listed in `docs/site/data/packs.json` and `docs/site/data/config.json`, with the user guide in `docs/demo-video.md`; the site tests (`docs/site/test/packs.test.mjs`) cover the new pack entry.
- **Questions and ask (#877).** `lighthouse questions measure` and `lighthouse questions rights` (`internal/cli/questions*.go`) measure and show the decision right per question kind; `lighthouse ask --kind` (`internal/cli/ask_kind.go`) puts the kind in the Question header and refuses a kind set to `self` before any session check, also with `--dry-run` ([ask.md](../ask.md#soort-vraag), [scores.md](../scores.md#de-scores-questionrecommendation-en-questionanswer-877)).

## Invariants

- `lighthouse roborev-gate record --security <text>` stores the security-review outcome, and the body line shows it only after a `done` review, `internal/cli/roborev_fixture_test.go:TestRoborevRecordSecurityFlag`. `lighthouse serve` opens a forge client per repo through one shared `forge.Gate` (8 calls per repo, with a call timeout instead of a client `Timeout`); the commands without a repo choice (`lighthouse priorities`, `lighthouse inbox`) keep reading every repo, `internal/cli/forges_test.go:TestForRepoUsesOwnGatePerRepo`.
- A `done` `lighthouse roborev-gate record` also writes a review record under the data directory and indexes it, keyed to
  the trajectory of `forge.repo`; without `forge.repo` it writes none, `internal/roborev/reviewrecord_test.go`.
- Self-update keeps the old binary on a bad checksum and never downgrades,
  `internal/selfupdate/selfupdate_test.go:TestRunKeepsBinaryOnBadChecksum` and
  `internal/selfupdate/selfupdate_test.go:TestRunNeverDowngrades`.
- A release waits for the macOS tests, `internal/repopins/release_test.go:TestReleaseWaitsForMacOS`, and pushes its tag and
  branch atomically, `internal/repopins/release_test.go:TestReleasePushesAtomically`.
- An unsigned identity in a pull request fails the CLA gate,
  `tools/check_cla/main_test.go:TestRunUnsignedIdentityExits1WithReport`.
- The direction documents of this repo have their shape, `internal/direction/direction_test.go:TestDirectionDocumentsHaveTheirShape`.
- `lighthouse tick` skips a repo whose forge read still gives a 502, 503 or 504 after its retry and exits 0; any other
  error exits 1, `internal/cli/tick_test.go:TestTickTransientForgeErrorSkipsRepoWithExit0`.
- `architecture affected` exits 0 when every touched area has its doc in the diff, 1 when one is untouched and 3 when it
  cannot measure, `internal/cli/architecture_test.go:TestAffectedUntouchedExits1` and
  `internal/cli/architecture_test.go:TestAffectedEmptyDiffExits3`.
- `COULD NOT CHECK` also exits 3 in `architecture`, `agent-audit`, `check-instructions`, `check-hooks`, `direction check|refs`, `map check|generate`, `pins lane` and `checkpoint-scan`; the last keeps 2 for BLOCKED, a memory-ceiling abort and a failed `git push` (outcomes, not tool errors); where the command has `--json` (`direction check|refs`, `architecture check|affected|closes`, `map check`, `imports check|baseline`, `lint check`, `check-hooks`, `check-instructions`, `agent-audit`, `complexity check|show`, `evidence check|run`) the text line stays on stderr (`evidence check|run` print it on stdout in text form and move it to stderr only under `--json`) and stdout gets the envelope below, `internal/checkpointscan/push_test.go:TestPushCouldNotCheckPushesNothing`, `internal/cli/direction_test.go:TestDirectionCheckCommand` and `internal/cli/map_test.go:TestMapBrokenConfig`.
- `post-artefact fetch` writes only what a trusted author posted,
  `internal/postartefact/fetch_test.go:TestFetchWithoutTrustFailsClosed`.
- A command that fails exits with its own code, not a generic one, `internal/cli/root_test.go:TestExecuteExitError`. A usage error cobra finds itself (an unknown flag, a wrong argument count) exits 2 via `usageExit`/`usageSelf`/`usageArgs` in `internal/cli/usageerrors.go`; `execute()` keeps 1 as its default. Only `hook` and `route-mark` keep 1; `TestEveryFlagCommandIsExit2OrKept` in `internal/cli/usageerrors_family_test.go` catches a new command without it.
- Every command meets the agent checklist of [`docs/cli-inventory.md`](../cli-inventory.md), which the
  cobra tree generates (`-update`): `--json` or a reason, `Example:`, an `Exit:` line (0 ok, 1
  failure, 2 usage, 3 `COULD NOT CHECK`; the deviations are listed with an issue) and `agent.stdin`,
  `internal/cli/inventory_test.go:TestCLIInventory`, `internal/cli/stdin_annotated_test.go:TestStdinAnnotated`
  and `internal/cli/example_test.go:TestExamplesResolve`; the 84 commands of #992 have one pinned non-zero code each that
  the `Exit:` line names, `internal/cli/exitlines_test.go:TestExitLinesPinned` (with `TestExitPinsCoverEveryExitRow`).
- A prompt goes through `internal/prompt`: only `y` or `yes` confirms, EOF is a no, `internal/prompt/prompt_test.go:TestConfirm`.
- A payload command exits 2 (64 for `pr-body-gate`) with `expects a payload on stdin, not a terminal` on a terminal,
  `internal/cli/payload_stdin_test.go:TestPayloadCommandsRejectTerminal`.
- `--json` output goes through one `writeJSON`: one compact line, no HTML escaping,
  `internal/cli/jsonout_test.go:TestWriteJSON`; shapes: `Test{MeasureStartIssue,MeasureFixPR,CompareReviewers,Trajectory,WorktreeAudit,Report,DesignMetricsMeasure,DesignMetricsReport}JSON` in `internal/cli`.
- `state show`, `run`, `tick` and `triage` have `--json` with the fields of their golden tests (`run` outcome: `started`, `not_accepted`, `pusher_next_tick`, `paused`, `deferred`, `failed` or `nothing_to_start`); exit codes are as without `--json`, a `state show` error stays plain text,
  `internal/cli/state_json_test.go:TestStateShowJSON_Golden`, `internal/cli/run_json_test.go:TestRunJSON_Golden`, `internal/cli/tick_json_test.go:TestTickJSON_Golden`, `internal/cli/triage_json_test.go:TestTriageJSON_Golden` and `internal/cli/triage_json_test.go:TestTriageExitCodesUnchangedWithJSON`.
- The check commands share one JSON envelope (`internal/checkjson`, printed by `--json` through `writeJSON`): `status` (`ok`, `findings` or `could_not_check`), `findings` (an array, never `null`, each with `key`, `path`, `line` and `message`; `line` 0 and `path` "" when there is none), `details` (an object per command, only when set) and `reason` (only at `could_not_check`, whose envelope goes to stdout while the text line stays on stderr). Exit codes are as without `--json`. The `key` is `direction.check`, `direction.refs`, `architecture.check`, `architecture.affected`, `architecture.closes`, `map.check`, the import rule id (`imports check`) or the linter (`lint check`), `check-hooks`, `check-instructions`, the key of the conflict or overlap finding itself (`agent-audit`; stale ignore keys are no finding and surface is not in the JSON), `complexity.hard-cyclomatic`, `complexity.hard-cognitive`, `complexity.counter-rise`, `complexity.counter-drop`, `evidence.check`, `evidence.run` or `evidence.run.no-block`; `direction refs` puts what it skipped in `details.skipped` (an array of reasons), `architecture affected` lists every area in `details.areas`, `architecture closes` outside the lighthouse repo gives `details.skipped` as an array with the reason, `imports check` puts `[baseline]` findings in `details.baseline` (only `[new]` ones are findings) and what it could not check in `details.unchecked`, `imports baseline` gives `details.recorded` and `details.file`, `lint check` lists the wired linters in `details.wired` (each `"<linter>"`, or `"<linter> (<dir>)"` for a Node root) and gives a vuln-scan finding the key `vuln-scan` with an empty path, `check-hooks` and `check-instructions` put what they skipped in `details.skipped`, `agent-audit` gives the state of each source in `details.sources`, the stale ignore keys in `details.stale_ignore` and the sources of each finding in `details.finding_sources` (conflicts and overlap candidates are findings, so without `--strict` the status is `findings` at exit 0, and with `--strict` an unmeasurable source gives `could_not_check` at exit 3), `complexity check` puts its hints (`no baseline`, `dropped`) in `details.hints`, what it could not check in `details.unchecked`, the repeated strings behind a counter rise in `details.repeated` (counter to lines) and lists every hard finding, `complexity show` never judges (status `ok` at exit 0 with `details.counters` and `details.hard`, and `details.hints` when it has hints, `could_not_check` at exit 3), `evidence run` gives one row per criterion in `details.rows` (`ac`, `outcome`, `detail`; a failing, invalid or unmeasurable row is a finding, a missing Evidence block gives `evidence.run.no-block`, exit codes 4 and 2 unchanged), `evidence check` gives one finding with the reason at exit 1, and `evidence check` and `evidence run` write `COULD NOT CHECK: <reason>` to stderr at exit 3, `check-instructions --json` rejects `--print-mirror-exceptions` as a usage error, a usage error under `--json` gives the `could_not_check` envelope where the command exits 3 (`complexity`) and an empty stdout where it exits 2 (the others), `imports check` with `[imports] check = false` prints `ok` with no findings, and `architecture check|affected|closes` and `map check` without their config print `ok` with no findings. Golden tests: `internal/cli/direction_json_test.go:TestDirectionCheckJSON_Golden`, `internal/cli/direction_json_test.go:TestDirectionRefsJSON_Golden`, `internal/cli/direction_json_test.go:TestDirectionCheckJSONExitCodesUnchanged`, `internal/cli/architecture_json_test.go:TestArchitectureCheckJSON_Golden` and `internal/cli/architecture_json_test.go:TestArchitectureCheckJSONExitCodesUnchanged`, `internal/cli/architecture_json_test.go:TestArchitectureAffectedJSON_Golden`, `internal/cli/architecture_json_test.go:TestArchitectureAffectedJSONExitCodesUnchanged`, `internal/cli/architecture_json_test.go:TestArchitectureClosesJSON_Golden`, `internal/cli/architecture_json_test.go:TestArchitectureClosesJSONExitCodesUnchanged`, `internal/cli/map_json_test.go:TestMapCheckJSON_Golden`, `internal/cli/map_json_test.go:TestMapCheckJSONExitCodesUnchanged`, `internal/cli/imports_json_test.go:TestImportsCheckJSON_Golden`, `internal/cli/imports_json_test.go:TestImportsCheckJSONExitCodesUnchanged`, `internal/cli/imports_json_test.go:TestImportsBaselineJSON_Golden`, `internal/cli/imports_json_test.go:TestImportsBaselineJSONExitCodesUnchanged`, `internal/cli/lint_json_test.go:TestLintCheckJSON_Golden`, `internal/cli/lint_json_test.go:TestLintCheckJSONExitCodesUnchanged`, `internal/cli/checkhooks_json_test.go:TestCheckHooksJSON_Golden`, `internal/cli/checkhooks_json_test.go:TestCheckHooksJSONExitCodesUnchanged`, `internal/cli/checkhooks_json_test.go:TestCheckHooksUsageErrorJSON_Golden`, `internal/cli/checkinstructions_json_test.go:TestCheckInstructionsJSON_Golden`, `internal/cli/checkinstructions_json_test.go:TestCheckInstructionsJSONExitCodesUnchanged`, `internal/cli/checkinstructions_json_test.go:TestCheckInstructionsUsageErrorJSON_Golden`, `internal/cli/checkinstructions_json_test.go:TestCheckInstructionsJSONRejectsPrintMirrorExceptions`, `internal/cli/checkinstructions_json_test.go:TestCheckInstructionsJSONNoRepoRoot`, `internal/cli/agentaudit_json_test.go:TestAgentAuditJSON_Golden`, `internal/cli/agentaudit_json_test.go:TestAgentAuditJSONExitCodesUnchanged`, `internal/cli/agentaudit_json_test.go:TestAgentAuditUsageErrorJSON_Golden`, `internal/cli/agentaudit_json_test.go:TestAgentAuditJSONCouldNotCheckBeforeMeasure`, `internal/cli/complexity_json_test.go:TestComplexityJSON_Golden`, `internal/cli/complexity_json_test.go:TestComplexityJSONExitCodesUnchanged`, `internal/cli/complexity_json_test.go:TestComplexityCheckJSONListsAllHard`, `internal/cli/complexity_json_test.go:TestComplexityJSONUsageErrors`, `internal/cli/complexity_json_test.go:TestComplexityJSONNoRepoRoot`, `internal/cli/evidence_json_test.go:TestEvidenceCheckJSON_Golden`, `internal/cli/evidence_json_test.go:TestEvidenceRunJSON_Golden`, `internal/cli/evidence_json_test.go:TestEvidenceJSONExitCodesUnchanged`, `internal/cli/evidence_json_test.go:TestEvidenceJSONCouldNotCheckLineOnStderr`, `internal/cli/evidence_json_test.go:TestEvidenceUsageErrorJSON_Golden`.
- The 13 `forge` write commands have `--json` and print one object: `issue create`/`edit` the issue as `forge issue view --json`, `issue comment` and `pr comment` `id`, `author`, `body`, `created_at` and `url`, `pr create` the change as `forge pr view --json` (after a partial failure the same object on stdout, `created …` on stderr, exit code unchanged), `milestone create`/`edit` the milestone plus `url`, `advisory create` `id` and `url`. `issue close`, `issue reopen`, `issue block` and `label create` give a minimal object because the forge returns nothing; `visibility` wraps its value. Text output and exit codes stay as they were, `internal/cli/forgecmd_write_json_test.go:TestIssueWriteJSONGolden`, `internal/cli/forgecmd_write_json_test.go:TestCommentJSONGolden`, `internal/cli/forgecmd_write_json_test.go:TestPRCreateJSONGolden`, `internal/cli/forgecmd_write_json_test.go:TestPRCreateJSONPartialFailure`, `internal/cli/forgecmd_write_json_test.go:TestMilestoneWriteJSONGolden`, `internal/cli/forgecmd_write_json_test.go:TestMiscWriteJSONGolden`, `internal/cli/forgecmd_write_json_test.go:TestIssueWriteTextUnchanged` and `internal/cli/forgecmd_write_json_test.go:TestMiscWriteTextUnchanged`.
- `self-update` skips only the literal version `dev`, refuses native Windows, sends the GitHub token to the API only
  (never to the asset and checksum downloads) and replaces the target of a symlink, not the link,
  `internal/selfupdate/selfupdate_test.go:TestRunSkipsDevBuild`, `internal/selfupdate/selfupdate_test.go:TestRunRejectsWindows`,
  `internal/selfupdate/selfupdate_test.go:TestRunSendsTokenToAPIOnlyNotToDownloads` and
  `internal/selfupdate/selfupdate_test.go:TestRunReplacesSymlinkTarget`.
- Only a workflow makes a tag, and only the train decides when: `release.yml` has no `push` or `schedule` trigger, so a
  release comes from a merged release PR on a `release/vX.Y` branch,
  `internal/repopins/releasetrain_test.go:TestReleaseHasNoPushOrScheduleTrigger`.
- The release logic always comes from `main`, also on a release branch,
  `internal/repopins/releasetrain_test.go:TestTrainChecksOutLogicFromMain`; a release is refused when something
  was merged after the soak, `internal/repopins/releasetrain_test.go:TestReleaseRefusesWhenParentIsNotTheRCSource`.
- A fragment an earlier release shipped is never released again, whatever the merge order; the source is git, not
  `CHANGELOG.md`, `ci/changelog/released_test.go:TestReleasedFragmentIsNotRereleased`.
- The tag carries the built UI (`internal/web/dist`), built in a read-only job: no job that holds
  a write token runs `npm`, and a retry never rebuilds,
  `internal/repopins/release_test.go:TestWritingJobsRunNoNPM` and
  `internal/repopins/release_test.go:TestReleaseRetryDoesNotRebuild`; publishing needs the
  `go-install` job, `internal/repopins/release_test.go:TestPublishNeedsGoInstall`.
- `contents: write` sits only in the jobs that tag or publish, and no workflow interpolates an expression in a `run:`
  script, `internal/repopins/release_test.go:TestWritePermissionOnlyWhereNeeded` and
  `internal/repopins/release_test.go:TestNoInputsInRunScripts`.
- A manual `prerelease.yml` run makes `-test.N` tags only, so it never touches the dev and rc numbering,
  `internal/repopins/release_test.go:TestPrereleaseManualRunMakesTestTagsOnly`.
- The binary lives in `~/.local/bin` in every unit and guide, and the upgrade unit names that directory where it runs,
  `internal/repopins/binarydir_test.go:TestUpgradeUnitWritesWhereItRuns`.
- The agent install guide (`docs/site/agents/install.md`) is held to the code: every `--flag`
  exists in `init`, and the failure messages and `No changes.` are the ones `init` prints,
  `internal/repopins/docs_test.go:TestAgentGuideInitFlagsExist` and
  `internal/repopins/docs_test.go:TestAgentGuideFailureMessagesArePrinted`.
- `docs/install.md` has a section per opt-in (roborev, unblock lane, board), and the "not installed" message of `init` names the unblock one, `internal/repopins/docs_test.go:TestInstallHasUnblockLaneSection`;
  its agentsview section names the Codex and OpenCode sources (#1085, order: [server.md](server.md)), `internal/repopins/docs_test.go:TestInstallNamesAgentsviewSources`.
- The `check-hooks` table of `docs/install.md` explains a `timed out` line: run it again, a busy machine or slow disk can cause it, a reinstall does not help; the line itself is the one `check-hooks` prints,
  `internal/repopins/docs_test.go:TestInstallExplainsCheckHooksTimedOut`.
- One `y` on stdin approves the `init` diff and leaves `host.toml` unwritten,
  `internal/initcmd/initcmd_test.go:TestOneApprovalLineSkipsHostTOML`.
- The install blocks check the checksum before the binary is moved or run, chain every step with
  `&&` and pipe nothing to a shell,
  `docs/site/test/download.test.mjs` (test "checksum comes before the binary is used"); the page works
  without JS, `docs/site/test/download.test.mjs` (test "install page works without JS").
- The release assets the site links are exactly the assets `build.yml` builds, plus `SHA256SUMS`,
  `docs/site/test/download.test.mjs` (test "site assets are the built assets").
- Site JS writes data only through `textContent` and attributes, never HTML,
  `docs/site/test/pages.test.mjs` (test "component never writes html from data").
- Every local `.js` and `.css` reference carries the `?v=<hash>` of the site, so an old cache
  never mixes a new page with an old module,
  `docs/site/test/assets.test.mjs` (test "every local asset carries the site version").
- Every place `init` writes is one row on the repo map (except `CLAUDE.md`), and each row's
  adds/edits matches `places.golden`: a new `init` target without a row fails the site test,
  `internal/initcmd/places_test.go:TestPlacesGolden` and
  `docs/site/test/repo.test.mjs` (test "the map matches the places init writes").
- Every key of `config.py`, also an init-only one like `init.dependabot`, is on the config map, and
  no controller or dispatch option is, `docs/site/test/config.test.mjs` (test "every key is on the map").
- `direction check` stays silent when none of `paths.strategy`, `paths.tenets` and `paths.areas`
  is set; one key set opts the repo in and the unset ones are errors naming the key. It reuses
  `labels.ParseTaxonomy`, with no second parser for the area table,
  `internal/direction/direction_test.go:TestCheckSkipsRepoWithoutDirectionKeys` and
  `internal/direction/direction_test.go:TestCheckStillFailsOnPartialKeys`. It checks form only,
  never whether the content is wise.
- A PR that only edits a direction document still runs the Go checks, because those documents are Go domain input,
  `ci/domains/domains_test.go:TestClassify`.
- `lighthouse runs` and `lighthouse cleanup` read `lighthouse.db` fresh, with no `serve` running,
  and with `--json` print the document of `/api/runs` and `/api/cleanup`, a leftover's `recovery` too, `internal/cli/runscmd_test.go:TestRunsAndCleanupMatchEndpoint` `internal/cli/runscmd_test.go:TestCleanupHumanNamesRecovery`.
- `lighthouse state restore <nr>` is recovery: it puts back a saved `needs_action` only with an open marker and no block label left, and writes nothing otherwise, `internal/cli/state_test.go:TestStateRestore`.
- `lighthouse state answer <nr>` and `lighthouse state done <nr>` are the CLI counterpart of the answer and done routes of `serve` (#871): they call the same `inboxact` functions, so a reply from the UI and from the command line are the same comment, `internal/cli/state_test.go`.

## Where to start reading

- `internal/cli/root.go`: every subcommand, and the file it lives in.
- `internal/selfupdate/selfupdate.go`: how the binary replaces itself.
- `docs/releasing.md`: how a release is made.

## Rejected approaches

- An installer that installs Claude Code or plugins without consent; the agent asks first (direction doc, N1).
- Signing or notarising, Homebrew and Scoop (N2).
- `architecture affected` asking for a change "under `docs/`" instead of deriving the areas from the diff, or leaving
  the judgement to the agent: see [meta](meta.md).
- `curl … | sh`, an `install.sh` on the site, or running anything before the checksum is checked: a script has to be
  verified before it runs, which in practice becomes `curl | sh`.
- A bare binary download as the main install route: no exec bit, no checksum check, and macOS quarantines it (N2). The
  copyable command is the main route.
- Baking the release version into the site at deploy time: a missed trigger leaves an old version. The page links
  `releases/latest/download/` and reads the label from the API.
- A site generator or any build step for the site, and relative links from the site into the repo (they die when only
  `docs/site/` is served; links out are absolute GitHub URLs).
- On the maps: an "over time" roadmap view, nested-shell floor plans, and a zones/owner/legend version of the repo map
  were rejected as unclear. The repo map is a plain tree with a switch, and it describes, it does not steer `init`.
- Releasing on every merge, or a single weekly cron moment that releases whatever `main` holds: users got half
  releases. A release is cut per ISO week from the first scheduled run with releasable fragments, as
  `release/v0.JJWW` (`v0.JJWW.PATCH`, see [releasing.md](../releasing.md)), and takes all of `main`; each branch
  soaks seven days on dev by itself, and a cherry-picked subset never ran on dev. One cron moment is unreliable, so
  the hourly run checks "already cut this week" instead. There is no milestone trigger. A
  critical fix ships alone as a patch via a cherry-pick PR.
- A release candidate that becomes a release by itself after quiet days, or a manual dispatch with a refusal: the
  merge of the release PR is the maintainer's judgement.
- Release notes written by a model in CI: an API key in a public repo, different notes per run.
- The built UI in PRs or on `main`: parallel UI PRs would conflict on hashed file names, and `main`'s tracked `dist`
  would lag behind `web/`. Only the tag commit carries `dist`, so `@main` serves the placeholder.
- Building the UI in the job that tags and pushes, or tagging by hand: npm install scripts would run next to a write
  token. A failed `web` check on a pushed tag is fixed by a new patch release, never by moving the tag.
- A generated agent install guide: it is handwork; tests pin its facts to the source.
- `--yes` for the `init` diff in the agent guide: after the diff `init` also asks `Write
  ~/.config/lighthouse/host.toml? [y/N]`, which the dry run never reaches. The guide pipes a single `y`.
- A roadmap or "near goal" section in the direction documents: that is status; the milestones in their ranking are the
  roadmap, and direction documents carry direction only. Direction is not put in always-loaded context (`AGENTS.md`)
  either: it costs tokens for no gain.

## Known pitfalls

- A browser rarely tells Apple silicon from Intel. `choosePlatform` defaults a Mac to
  `darwin-arm64` with an "Intel Mac?" note, and only `userAgentData.architecture == "x86"`
  switches. Android and iPhone must pick no tab: Android user agents contain "Linux", and a bare
  `win` matches "Darwin" (`docs/site/test/download.test.mjs`).
- `~/.local/bin` is often not on `PATH` on a fresh machine until a new login, so the last install
  step calls the binary by its full path.
- Editing any `docs/site/*.js` or `*.css` without `node docs/site/test/version.mjs` turns the
  asset-version test red.
- `places.golden` is built from a real `init` run with a stubbed `Lookup` that answers every key;
  without it no workflow is installed and the golden silently drops that place.
- In the repo map `--force` is all-or-nothing: one edited unit makes the whole `init --upgrade`
  refuse. The chip marks rows that can cause the refusal, not rows that are protected.
- A tag built from a dirty tree reports `dev`. `build.yml` builds from a clean checkout of exactly the tag, output outside the tree.
- `sort -V` ranks `0.29.0` before `0.29.0-rc.2`; compare versions with `lighthouse version compare`.
- Dogfood copies (`.claude/skills/…`) are not readers of a config key: readers on the config map
  live under `pack/`, `internal/` or `cmd/`.
