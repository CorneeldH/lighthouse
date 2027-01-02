---
area: meta
summary: "This repo as a fast loop for agents: CI and its domains, the dogfood checks, test helpers and docs for contributors."
packages:
  - ci/changelog
  - ci/domains
  - ci/guidepin
  - ci/loop_roadmap
  - ci/ruleset
  - e2e
  - internal/architecture
  - internal/coconut
  - internal/kpi
  - internal/maps
  - internal/pins/...
  - internal/repopins
  - internal/stubbin
  - internal/testpath
paths:
  - path: .github/workflows/ci.yml
    summary: CI per domain (Go, web, pack-python), with the dogfood check that init --upgrade says No changes.
  - path: .github/workflows/go-race.yml
    summary: The Go race suite after every push to main, and by hand on a branch.
  - path: .github/workflows/loop-roadmap.yml
    summary: Keeps the roadmap layer of the loop map in step with the issues labelled loop.
  - path: .github/workflows/factory-close.yml
    summary: Turns a PR red that closes an issue still listed under on_the_way in factory.md.
  - path: .github/workflows/pins.yml
    summary: The upstream-pins lane, weekly and by hand.
  - path: .github/workflows/ruleset-check.yml
    summary: Compares the ruleset of main on GitHub with the file in the repo, weekly and by hand.
  - path: .github/rulesets/main.json
    summary: The ruleset of main, in the form of the GitHub API.
  - path: .github/workflows/lighthouse-dependency-review.yml
    summary: The installed copy of the pack/core dependency review, running on this repo.
  - path: .github/workflows/lighthouse-unblock-dependents.yml
    summary: The installed copy of the pack/core unblock lane, running on this repo.
  - path: .github/workflows/lighthouse-go-complexity.yml
    summary: The installed copy of the pack/go complexity workflow, running on this repo.
  - path: .github/workflows/lighthouse-node-complexity.yml
    summary: The installed copy of the pack/node complexity workflow, running on this repo.
  - path: ci/
    summary: The shell and text checks CI runs next to the Go domains (literal lists, no-python, platform tests, tagging).
  - path: ci/guide-init.sh
    summary: "The init steps of the agent install guide, run by `guide-init.yml` (see [product](product.md)) on Linux and in Git Bash on Windows."
  - path: docs/developer/
    summary: "Docs for who works on lighthouse: labels, direction, area docs and the process report."
    affects: false
  - path: changelog.d/
    summary: One changelog fragment per PR, assembled into the release notes.
    affects: false
---

# Meta

<!-- lighthouse:begin architecture -->
| Unit | Description |
|---|---|
| [ci/changelog](../../ci/changelog) | Command changelog parses changelog fragments in `changelog.d/*.md` and checks that a PR adds one. |
| [ci/domains](../../ci/domains) | Command domains sorts changed paths into the domains web, pack-python and go, for the jobs of CI. |
| [ci/guidepin](../../ci/guidepin) | Command guidepin pins the install guide of the site to a release. |
| [ci/loop_roadmap](../../ci/loop_roadmap) | Command loop_roadmap checks that the roadmap layer of the loop map matches the issues labelled `loop`. |
| [ci/ruleset](../../ci/ruleset) | Command ruleset keeps the GitHub ruleset of `main` equal to the file in this repository. |
| [e2e](../../e2e) | Package e2e proves the DoD of M0 (a) on a fresh repository: `lighthouse init --yes` installs main-commit-gate, the command registered in .claude/settings.json (`run.sh main-commit-gate`, which runs the lighthouse on the PATH: the binary built here) blocks a commit on main, and `lighthouse init --upgrade` right after gives an empty diff. |
| [internal/architecture](../../internal/architecture) | Package architecture generates and checks the architecture docs: one system doc and one doc per area, whose code-derived parts come from the code itself. |
| [internal/coconut](../../internal/coconut) | Package coconut assesses the gates, hooks and skills of a repo for the coconut audit: per part what it ran, caught and cost over a period, a reason where that is not measurable, and a proposal to turn it off only when the measurement is long enough. |
| [internal/kpi](../../internal/kpi) | Package kpi measures how well the lighthouse-start-issue and lighthouse-fix-pr skills behave, from the Claude Code session transcripts on disk. |
| [internal/maps](../../internal/maps) | Package maps checks and generates the catalog of a repo and the views that refer to it. |
| [internal/pins](../../internal/pins) | Package pins holds what the pin checks share about SKILL.md files. |
| [internal/pins/lane](../../internal/pins/lane) | Package lane renders and recognises the issues and draft pull requests the upstream-pins lane writes. |
| [internal/repopins](../../internal/repopins) | Package repopins holds tests that pin files of this repository against each other: workflows, instruction files, the pack sources and the docs. |
| [internal/stubbin](../../internal/stubbin) | Package stubbin writes fake executables (a stub git, codex, ...) that tests put on the PATH. |
| [internal/testpath](../../internal/testpath) | Package testpath holds helpers for tests that need an absolute path or a home directory that behaves the same on every platform. |
| [.github/workflows/ci.yml](../../.github/workflows/ci.yml) | CI per domain (Go, web, pack-python), with the dogfood check that init --upgrade says No changes. |
| [.github/workflows/go-race.yml](../../.github/workflows/go-race.yml) | The Go race suite after every push to main, and by hand on a branch. |
| [.github/workflows/loop-roadmap.yml](../../.github/workflows/loop-roadmap.yml) | Keeps the roadmap layer of the loop map in step with the issues labelled loop. |
| [.github/workflows/factory-close.yml](../../.github/workflows/factory-close.yml) | Turns a PR red that closes an issue still listed under on_the_way in factory.md. |
| [.github/workflows/pins.yml](../../.github/workflows/pins.yml) | The upstream-pins lane, weekly and by hand. |
| [.github/workflows/ruleset-check.yml](../../.github/workflows/ruleset-check.yml) | Compares the ruleset of main on GitHub with the file in the repo, weekly and by hand. |
| [.github/rulesets/main.json](../../.github/rulesets/main.json) | The ruleset of main, in the form of the GitHub API. |
| [.github/workflows/lighthouse-dependency-review.yml](../../.github/workflows/lighthouse-dependency-review.yml) | The installed copy of the pack/core dependency review, running on this repo. |
| [.github/workflows/lighthouse-unblock-dependents.yml](../../.github/workflows/lighthouse-unblock-dependents.yml) | The installed copy of the pack/core unblock lane, running on this repo. |
| [.github/workflows/lighthouse-go-complexity.yml](../../.github/workflows/lighthouse-go-complexity.yml) | The installed copy of the pack/go complexity workflow, running on this repo. |
| [.github/workflows/lighthouse-node-complexity.yml](../../.github/workflows/lighthouse-node-complexity.yml) | The installed copy of the pack/node complexity workflow, running on this repo. |
| [ci/](../../ci) | The shell and text checks CI runs next to the Go domains (literal lists, no-python, platform tests, tagging). |
| [ci/guide-init.sh](../../ci/guide-init.sh) | The init steps of the agent install guide, run by `guide-init.yml` (see [product](product.md)) on Linux and in Git Bash on Windows. |
| [docs/developer/](../developer) | Docs for who works on lighthouse: labels, direction, area docs and the process report. |
| [changelog.d/](../../changelog.d) | One changelog fragment per PR, assembled into the release notes. |

**Depends on:** [core](core.md), [dispatcher](dispatcher.md), [init](init.md), [server](server.md)

**Used by:** [core](core.md), [dispatcher](dispatcher.md), [init](init.md), [product](product.md), [settings](settings.md)
<!-- lighthouse:end architecture -->

## What it does

Meta is this repository itself, as the fastest loop for agents and as dogfood. Agents compile, test and read here far more often than a person, so CI runs only the jobs whose domain a change touches, and a test stays only when a production change can make it fail. Lighthouse runs its own `pack/core`: a change to what `init` writes comes with the installed copy, and CI requires `init --upgrade` to say `No changes.`. The area also holds the tools that keep the repo honest about itself: changelog fragments, pins of what lighthouse took over from other projects, tests that pin files of the repo against each other, and the architecture docs you are reading.

`factory.md` splits the repo into what is in the binary, what is this repo only and what is on its way in; a hand list in its front matter holds the last two, and `check` fails on a package or workflow it does not place or a path that is gone. `architecture closes` (workflow `factory-close.yml`) fails a PR with `Closes #N` while `N` is still under `on_the_way`. The tick merges only on `Checks == SUCCESS`, so that red job blocks the tick-merge; the remedy is to remove the line and push a new commit, as editing only the PR body leaves the red check on the same head SHA. A manual merge by a person bypasses it.

## Main flows

- **CI per domain.** `ci/domains` sorts the changed paths of a PR into the domains web, pack-python and go; `.github/workflows/ci.yml` starts only the jobs of the touched domains. `web/package.json` also starts go, so a bump of a pin shared with the ESLint measurement set is red until `internal/complexity/eslint/measure/` follows (`internal/complexity/nodeinstall_test.go:TestMeasureSetPinsMatchWeb`).
- **Changelog and release notes.** Every PR adds a fragment to `changelog.d/`; `ci/changelog` checks that, assembles the notes and drives the release train; `ci/changelog split` cuts a release branch `release/v0.JJMMDD` per UTC day (see [releasing.md](../releasing.md)).
- **Literal lists.** `ci/literal-grep.sh` refuses a literal from `ci/literal-denylist.txt`
  (such as the owner name) in `pack/`; `ci/literal-allowlist.txt` lets through one exact line
  per entry, `<path>:<line text>`. A pack skill that links an absolute docs URL, such as the
  ratchet doc `docs/python-quality.md` in `python-standard`, needs its line there.
- **Next paragraph.** Every blocking `hook.Block` message ends in a `Next:` paragraph, kept by two tests: `internal/hook/nextparagraph_test.go:TestBlockMessagesEndInNext` reads the source
  statically, and `internal/canary/next_test.go:TestEveryBlockingCanaryEndsInNext` (build tag
  `canary`) checks the real message of each blocking canary case.
- **Loop map.** `ci/loop_roadmap` checks that the roadmap layer of the loop map (`docs/site/data/loop.json`) matches the issues labelled `loop`. In PR mode a PR delivers an issue when it closes it with `Closes`, or when it writes `Refs #n` with an `### Evidence #n` table that covers every acceptance criterion of the open issue; a table that covers fewer criteria (or a criterion count that cannot be read: then it counts as delivering) leaves the planned item alone, see `docs/developer/labels.md`.
- **Pins.** `internal/pins` measures each `[pins.*]` upstream and locally; `internal/pins/lane` writes what the weekly lane asks for: a draft PR for a behind skill, file, plugin or tool; an issue
  for a conflict or an error; a third track: one check issue per PR of an `integration_check` pin.
- **Pinned files.** `internal/repopins` is a test-only package that pins workflows, instruction files, pack sources and docs of this repo against each other. `ci/guide-init.sh`, run by `guide-init.yml` (listed in [product](product.md)), walks the init steps of the agent install guide in a repo that ignores `.claude/` and requires `git check-ignore` to stay silent after the advice.
- **Architecture docs.** `internal/architecture` generates the blocks of these docs and
  checks the docs against the code (`lighthouse architecture generate` and `check`), counts words per doc and per paragraph (`Words`, `Paragraphs`) and recognises a part doc by its `area:` front matter. It works in every repo: Go packages only with a tracked `go.mod`, areas from the `*.md` of this folder without `[paths] areas`; `factory.md` and the retired planning map count only in the lighthouse repo (package `cmd/lighthouse`).
- **Test support.** `internal/stubbin` writes fake executables for the PATH of a test, `internal/testpath` gives absolute paths and home directories that behave the same on every platform and keeps the scratchpad directory of a test out of the real home (`RunWithTempCache`, `IsolateCache`), and `e2e` (build tag `e2e`) proves the built binary end to end.
- **Measuring the skills.** `internal/kpi` measures `start-issue` and `fix-pr` from the session
  transcripts; `kpi` builds the table, `cli` writes it with `writeJSON`, `Table.MarshalJSON` keeps key order. `internal/coconut` builds on it for `coconut-audit` (`kpi.SkillLoads` counts the skill loads; since #1265 `skillcost.go` adds the tokens and cost per skill from `skill_usage`, with the gaps and their reason; the audit itself is described in [product.md](product.md)). Since #1344 `internal/coconut` also measures the mandatory PR sections with a Codex-judged sample (`judge.go`, `sections.go`) and the tests from the gate-run history (`history.go`), both with an `unmeasured` reason when they cannot run. Since #1261 it reads runs, blocks, notices and duration per gate from `lighthouse.db` (`gateruns.go`, [product.md](product.md)).
- **Work files and living docs.** A spec or plan is a work file in `.lighthouse/work/{specs,plans}/`
  (git ignores it, `init --upgrade` writes the rule and `paths.specs`/`paths.plans`) and never
  lands in a commit. `lighthouse post-artefact` posts it after every review round as a new version
  of a comment chain on the issue; the issue is the archive, the file the workplace, and
  `post-artefact fetch` restores the file from the chain. What stays true after the merge goes to
  `docs/architecture/<area>.md` in the same PR as the code, and `write-pr` checks that with
  `lighthouse architecture affected`. `architecture check` also refuses tracked files under `[paths] retired`,
  `init` notes a tracked `paths.specs` or `paths.plans`, and the workflow `architecture-check` runs it in CI from
  `standard` ([steps](../levende-docs.md)). The old `planning/` map is gone (#835). Terms: [glossary](../woordenlijst.md).
- **Pins without a PATH tool.** A `kind = "tool"` pin with a `version_url` measures the local
  version over HTTP (`internal/pins`, `MeasureToolHTTP`) instead of `<command> version`, as
  `[pins.agentsview]` does for a containerised agentsview. `[agentsview] url` in `host.toml`
  (`hostconfig.LoadAgentsView`) outranks `version_url`; `enabled = false` skips it; `init` skips it.
- **demo-video in CI.** `ci/domains` sorts `pack/demo-video/` and `tests/pack/demo_video/` into the pack-python domain, so its pytest suite runs in that job; the example stories under `pack/demo-video/scripts/demo_video/example/` are exempt from `code_language_paths` because they hold Dutch story text. The silent end-to-end test writes video, srt and frames to `DEMO_VIDEO_EVIDENCE_DIR`; the pack-python job sets it and uploads it as the artifact `demo-video-evidence` (14 days), and `tests/pack/demo_video/real_env/story.md` is exempt too (Dutch story text).

## Invariants

- Every changed path lands in its CI domain, and no Go code reads a path that the go domain
  leaves out, `ci/domains/domains_test.go:TestClassify` and
  `ci/domains/sources_test.go:TestGoSourcesDoNotReadNotGoPaths` (a `docs/` path in a fixture for a temp repo, as in the tests of `internal/backlogjudge`, is an exemption there).
- No Go test reads `tests/` or a root `.md` file, also when the path is built in parts,
  `ci/domains/sources_test.go:TestGoSourcesDoNotReadTestsOrRootMD`. A doc-only change under
  `docs/architecture/` still starts the go job, because the check runs there (`goDocPrefixes` in
  `ci/domains/domains.go`). The same holds for the retired planning map: `architecture check`
  refuses every tracked file under it, so a PR that only adds one must start the
  job too, `internal/architecture/check_test.go:TestCheckFileUnderRetiredPlanningDir`. That
  check is CI-only like the rest of it, never in the commit-test-gate.
- `ci.yml` stays pinned by Go tests: every domain job waits for `changes` and its `if`
  (`internal/repopins/workflows_test.go:TestCIDomainJobsWaitForChanges`), CI has no paths filter
  (`TestCINoPathsFilter`), every `go test` but the PR step of `go-test` keeps the gate flags
  (`TestEveryCIGoTestHasGateFlags`, `TestCIPRGoTestRunsWithoutRace`) and every `uses:` is pinned to a SHA (`TestEveryWorkflowPinsActionsBySHA`).
- `ci-ok` judges every other job of `ci.yml`: red on a failed or cancelled job and when `changes` did not pass, green on a job skipped on purpose, `internal/repopins/ciok_test.go:TestCIOKNeedsEveryJob` and `internal/repopins/ciok_test.go:TestCIOKVerdict`. `secret-scan-pr` scans every commit of a PR, `internal/repopins/ciok_test.go:TestSecretScanPRScansTheWholeRange`.
- The Go programs of `ci/` share one exit contract: 0 ok, 1 verdict, 2 `COULD NOT CHECK` (a failed read, a missing or unparsable input, a failed `gh`) or a usage error. `go run` turns every nonzero exit into 1, so a workflow cannot tell 1 from 2, `ci/loop_roadmap/main_test.go:TestRunMissingMapIsCouldNotCheck` and `ci/ruleset/main_test.go:TestCheck`.
- `ci/ruleset check` ignores what GitHub adds to a ruleset (an empty field, another order), and says so when it may not see the bypass list, `ci/ruleset/diff_test.go:TestDiffEqual` and `ci/ruleset/diff_test.go:TestDiffDeviates`. No workflow writes the ruleset, `internal/repopins/ruleset_test.go:TestRulesetCheckWorkflow`.
- `internal/sensitiverefs` runs in the `secret-scan` job of `ci.yml` (with `-race`) and in `ci/platform-tests.sh`, `internal/repopins/workflows_test.go:TestCISecretScanJobRunsEveryGitleaksTestPackage`.
- `pack-python` is the only domain that runs pytest. A network failure of a tool (curl, uv, go)
  becomes a skip there and every other failure stays red, `tests/pack/python/test_network.py`.
- The Go tests of `go-test`, `go-race`, `secret-scan` and `go-e2e` run in CI under a hostile
  `TMPDIR` and `GOTMPDIR` (a symlink whose name holds a space and a backslash), so a path error
  that shows only on macOS or Windows turns red on Linux, on the PR (`go-race`: after the merge),
  `internal/repopins/workflows_test.go:TestCIGoTestStepsRunUnderAHostileTmpdir`, `TestGoRaceWorkflowRunsRaceOnMain`.
- `go-test` on a PR runs without `-race`; `go-race.yml` runs `go test -race -shuffle=on -timeout 20m ./...`
  after every push to `main` and holds up no PR. The tests of `internal/dispatch` run with `t.Parallel()`,
  except those that set an environment variable or the working directory (#1393). Measured on #1175: `go-test` takes 151 s without
  `-race`, against 509 to 879 s with it. `secret-scan`, `canary`, `go-e2e` and the local gate keep
  `-race`, so nothing is tested less (N3 of `docs/developer/areas/meta.md`),
  `internal/repopins/workflows_test.go:TestCIPRGoTestRunsWithoutRace` and `TestGoRaceWorkflowRunsRaceOnMain`.
- Windows and macOS run only the platform-sensitive Go tests, listed in `ci/platform-tests.sh`,
  without `-race`. A package with a `*_windows.go`, `*_darwin.go` or `*_unix.go` file, or a test
  file that needs one of those platforms, must be in a list, and a listed test name must exist,
  `internal/repopins/platformtests_test.go:TestPlatformTestsCoverTaggedPackages` and
  `TestPlatformTestNamesExist`. `internal/dispatch` and `internal/workplace/local` stay out: no
  dispatcher tests run on those platforms.
- A test builds no `PATH` from a literal `/usr/bin` or `/bin`; it uses `stubbin.Prepend`,
  `Only`, `Alone` or `PathValue`, `internal/stubbin/guard_test.go:TestNoHardcodedUnixPathInTests`.
- A test never uses a POSIX literal such as `/h/x` as an absolute path: `testpath.Abs` takes its
  root from the volume of `os.TempDir()`, and `testpath.SetHome` sets both `HOME` and
  `USERPROFILE`, `internal/testpath/testpath_test.go:TestAbsIsAbsolute` and `TestSetHomeSetsBoth`.
- An `e2e` test that starts a process uses `cleanEnv()` or `hookEnv(bin)`, which drop every
  `LIGHTHOUSE_*` variable, `CODEX_HOME` and `XDG_STATE_HOME`; otherwise a controller run or a
  developer's own state turns the test red on one host and green on another,
  `e2e/cleanenv_test.go:TestCleanEnvDropsCodexHome`. A hook test runs the command that
  `init` registers in `.claude/settings.json`, not the script path,
  `e2e/registrations_test.go:TestHookRegistrations`.
- `TestHookRegistrations` pins per registration its `timeout` and its `onFailure` field, and a registration outside the table must
  carry no `onFailure`; a hook that gains or loses `"block"` by accident turns it red,
  `e2e/registrations_test.go:TestHookRegistrations`.
- A missing tool in CI is never a silent skip: `needTool` (`e2e/hookkit_test.go`) fails when `CI`
  is set (no test yet).
- Go packages are listed with `GOOS=linux go list -tags e2e`, so the output is the same on every
  platform and `e2e/` is seen, `internal/architecture/repo_test.go:TestLoadPackagesE2ETag`.
- A doc is limited in words, not lines: 1000 for the system doc, 5000 for an area doc and a part doc, 7500 for `core`. The finding says to shorten or split the doc, and the local test gate runs the check, `internal/architecture/check_test.go:TestCheckTooLong`, `TestCheckTooLongCore`, `TestCheckTooLongPart` and `TestCheckLinesDoNotCount`.
  - Tables, code blocks, the front matter and the generated block do not count, `internal/architecture/check_test.go:TestWordsSkipsTablesBlocksAndCode`.
  - Every doc has a paragraph of at most 150 words; a list item and a nested list item each start a paragraph of their own, `internal/architecture/paragraph_test.go:TestCheckParagraphTooLong`, `TestCheckParagraphStructures` and `TestCheckParagraphEveryDocKind`.
  - In a repo that is not lighthouse itself a breach is a `warning:` note, not a finding, `internal/architecture/check_test.go:TestCheckTooLongOtherRepoWarns` and `internal/architecture/paragraph_test.go:TestCheckParagraphOtherRepoWarns`.
- A full area doc is split into part docs `<area>-<topic>.md` with the front matter `area: <area>`; the main doc stays the entry, links to each part, and a part with units, an unknown area or no link is a finding, `internal/architecture/check_test.go:TestCheckPartOK`, `TestCheckPartNotLinked`, `TestCheckPartUnknownArea` and `TestCheckPartHasUnits`.
- Every Go package and skill belongs to one area, `internal/architecture/check_test.go:TestCheckUnitOwnedTwice`.
- An invariant bullet carries a test reference or the literal `(no test yet)`; a reference to a
  missing file or a renamed test is a finding, and `architecture check` never stays silently
  green (exit 3 when it cannot check),
  `internal/architecture/prose_test.go:TestCheckTestRefRenamed` and
  `internal/architecture/repo_test.go:TestLoadGoListFails`.
- This repo's own `lighthouse.toml` enables the daily report, because a typo in `[report]` stays
  hidden until `lighthouse report` runs,
  `internal/repoconfig/repo_own_report_test.go:TestOwnLighthouseTomlEnablesReport`.
- A fresh repo gets main-commit-gate, and it blocks a commit on main,
  `e2e/e2e_test.go:TestFreshRepoBlocksCommitOnMain`.
- The CI changelog check exempts only Dependabot's own PR,
  `internal/repopins/changelogjob_test.go:TestCIChangelogExemptsOnlyDependabotsOwnPR`.
- Measuring a pin never runs upstream hooks, `internal/pins/gitupstream_test.go:TestMeasureSource_neverRunsUpstreamHooks`.
- The architecture docs match a fresh generation and pass the check on a clean fixture,
  `internal/architecture/generate_test.go:TestGenerateIdempotent` and
  `internal/architecture/check_test.go:TestCheckClean`.
- A spec or plan chain is read only from comments of an author that `dispatch.Trust` accepts
  (`[dispatch] answer_permissions`), also for the work file the dispatcher restores,
  `internal/postartefact/fetch_test.go:TestFetchWithoutTrustFailsClosed`.
- A work file is told from a tracked file by `git check-ignore`, not by its folder,
  `internal/review/record_test.go:TestStartIgnoredDocNeedsNoCommit`.
- The docs path `docs/install.md` in `internal/initcmd/workflows.go` is a printed pointer, not a
  file the code reads, so the source check lets it through,
  `ci/domains/sources_test.go` (the `exemptions` list).
- The installed copy of the pack equals what `init --upgrade` writes; a CI step in
  `.github/workflows/ci.yml` checks it, not a test (no test yet).
- The parsers get a short fuzz run on every PR: job `go-fuzz` in `.github/workflows/ci.yml` (go
  domain) runs four `go test -fuzz` calls of 15 seconds each, one package and target per call, and
  every call carries a `-fuzztime`, because without it a fuzz run never ends,
  `internal/repopins/workflows_test.go:TestCIFuzzRunsAreBounded`. The targets sit next to the
  code, in the file named fuzz: `internal/prbody` (`FuzzCheckBody`,
  `FuzzClosesTargetsFindsEmbedded`), `internal/cron` (`FuzzParse`) and `internal/config`
  (`FuzzParse`, only `lighthouse.toml`). In `go-test` they run as plain tests over their seed corpus. When to write a property or fuzz test is in the `test-standard` skill
  (`pack/core/skills/test-standard/SKILL.md`, section *Property and fuzz tests*).

## Where to start reading

- `.github/workflows/ci.yml`: what runs on a PR, and when.
- `ci/domains/domains.go`: which path belongs to which domain.
- `docs/developer/labels.md`: the areas and the other label axes.

## Rejected approaches

- Direction or status in always-loaded context (`AGENTS.md`, `CLAUDE.md`) (direction doc, N1).
- Faster CI by testing less or by paid runners (N3).
- The issue comment as the source of a spec or plan: it needs a fetch before every edit, and a
  local edit without a post is lost silently. Keeping both by hand drifts apart.
- The id of the issue comment or a hash of the content as the key between work file and trajectory:
  the id exists only after the post, the hash changes with every edit. The key stays issue number,
  kind and attempt, in the name `<date>-issue-<n>-<slug>[-design].md`.
- "The diff touches something under `docs/`" as the docs check: a changelog fragment already
  satisfies it. `architecture affected` derives the areas from the diff, and only the agent's own
  judgement is not enough.
- A warm Go build cache for CI: it hardly shortens the total. Skipping Go jobs for docs-only PRs
  and parallel jobs were the cheaper wins.
- Splitting pytest across jobs with `pytest-split` (a committed `.test_durations` goes stale) or
  per directory (`tests/pack/` is the bulk, so the split stays lopsided). Pytest now runs only
  over `tests/pack/python/`.
- macOS jobs on every PR: the dispatcher merges only on a green rollup, so every PR waited
  minutes on macOS, and most red runs were flakes or test assumptions that each started a fix-pr
  round. macOS is a gate before the release instead (`docs/releasing.md`).
- A lint rule against a bare `t.TempDir()`: there are 1400+ uses and most compare no paths. The
  hostile `TMPDIR` is the detector; the fix goes into shared helpers or into quoting.
- Making a test pass with `t.Skip`, or by resetting `TMPDIR` for that one test: the job then
  measures nothing. A hostile path that an external tool refuses goes back to its owner as a
  question.
- Moving `ci/literal-grep.sh` or the registered hooks into `internal/repopins`: they run a
  process, so they are black boxes in `e2e/`. `internal/repopins` holds only tests that read files.
- Running the site tests in Go: a Go test that reads `docs/site/data/config.json` does not run on
  a PR that touches only `docs/`, which is outside the go domain. The site tests stay
  `node --test "docs/site/test/*.test.mjs"` (a directory argument fails on Node 22), and the
  `site` job has no domain condition because the tests also read `pack/` and `internal/`.
- Sharded Go tests per platform, a Windows summary job, `continue-on-error` and macOS on every
  PR: replaced by the platform-test lists above.
- Hand-written area docs with only a check (drifts in every package list), or docs generated by
  an LLM in CI (not deterministic, not reviewed): the skeleton comes from the code.
- `architecture check` in the commit-test-gate: a new package may precede its area update within
  a PR. The check runs in CI only (job `go`).
- A coverage requirement for hooks, scripts, workflows and `web/` in the architecture check:
  they have no fixed place for a description, so they sit in front matter `paths` entries, which
  are checked for existence only.
- A separate roadmap document: the milestones in rank order are the roadmap.
- Processing all 300+ old specs and plans in #622, or deleting `planning/` unprocessed (#835 did
  it only after the area docs held what stays): no reviewer for the first, the second loses the
  rejected approaches.

## Known pitfalls

- A path in shell, JSON or gitconfig is quoted or escaped (`json.Marshal`, separate arguments);
  the hostile `TMPDIR` found such gaps in production code too. `stubbin.HostileName()` gives one
  path element that every quoting layer must survive, and it assumes Git-bash first on the
  Windows `PATH`.
- Git and the code under test report symlink-resolved paths. A test that compares them uses
  `testpath.RealTempDir`, because the temp dir can sit under a symlink (`/var` on macOS).
- `stubbin.Make` writes a stub that runs everywhere (a `.cmd` on Windows); a stub that imitates
  POSIX behaviour uses `MakeScript` and `RequirePOSIX`. `Prepend` and `Only` use `t.Setenv`, so a
  parallel test cannot use them, and a `PATH` of only the stub folder breaks `exec.LookPath("git")`,
  so `Only` keeps the tools named in `keep`.
- A fixture expectation follows the form the code under test returns (`filepath.Join` is native,
  `walk.go` is `/`), and a path that goes into JSON passes `fixturesetup.JSONString`,
  `internal/fixturesetup/fixturesetup_test.go:TestFillRootIsSlashForm`.
- The install blocks in `docs/site/install.html` contain `&amp;&amp;`; a test that extracts them
  decodes entities (`decodeEntities` in `docs/site/test/helpers.mjs`).
- A package with only test files has no `go list` `.Doc`; the package comment is read from the
  test files (`e2e/`, `internal/repopins`), `internal/architecture/repo_test.go:TestListPackagesTestOnlyDoc`.
- In the macOS job the e2e and `pack-python` steps carry `if: ${{ !cancelled() }}`, so one red step does not hide the rest, `internal/repopins/workflows_test.go:TestMacOSIsOneJob`.
