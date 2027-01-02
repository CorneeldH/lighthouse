---
area: packs
summary: "The language packs (Go, Python, Shell, Node, PowerShell, Expo) and their gates: lint, imports, complexity, tests."
packages:
  - contract/gate
  - internal/complexity
  - internal/gate
  - internal/importcheck
  - internal/importparse
  - internal/lintcheck
skills:
  - pack/expo/skills/...
  - pack/go/skills/...
  - pack/node/skills/...
  - pack/demo-video/skills/...
  - pack/python/skills/...
  - pack/shell/skills/...
paths:
  - path: pack/go/
    summary: "The Go pack: gofmt, golangci-lint, import and complexity gates, the Go standard skill and its instructions."
  - path: pack/python/
    summary: "The Python pack: ruff, ty and import gates, the pytest selector gate_python.py and the Python skill."
  - path: pack/shell/
    summary: "The Shell pack: the shellcheck gate and the shell standard skill."
  - path: pack/node/
    summary: "The Node pack: the import gate on undeclared dependencies, the complexity gate and the stack skill for a new frontend."
  - path: pack/powershell/
    summary: "The PowerShell pack: the PSScriptAnalyzer lint gate."
  - path: pack/expo/
    summary: "The Expo pack: the skill that refreshes the lockfiles of Expo apps."
  - path: tests/pack/
    summary: The Python tests of the packs and the shared fixtures the Go tests read too.
    affects: false
---

# Packs

<!-- lighthouse:begin architecture -->
| Unit | Description |
|---|---|
| [contract/gate](../../contract/gate) | Package gate_test is the flinch Contract suite of internal/gate: it proves the obligations in README.md through the exported API only (Go, Node, GoPackages, NodeTouches, Env). |
| [internal/complexity](../../internal/complexity) | Package complexity measures the per-function complexity of the code in a repository. |
| [internal/gate](../../internal/gate) | Package gate holds the test-gate selectors: they map the files of a commit to what a test command should run, and run it. |
| [internal/importcheck](../../internal/importcheck) | Package importcheck is the gate on undeclared direct imports: it finds the projects of a repository per language, hands each to a Checker and combines the results into one exit code. |
| [internal/importparse](../../internal/importparse) | Package importparse reads the imports of source files, shared by the checks that need them. |
| [internal/lintcheck](../../internal/lintcheck) | Package lintcheck is the gate on a repository whose linter is not wired: per language it asks a Checker whether the linter, its pin and the CI step are in place, and combines the answers into one exit code. |
| [pack/demo-video/skills/demo-video](../../pack/demo-video/skills/demo-video) | Use when making or remaking a demo video of a feature, platform or application — with a Dutch ElevenLabs voice, Dutch and English subtitles and an AI label — from a `story.md` and a `record.py`, driven by the engine `.lighthouse/scripts/demo_video/demo_video.py`. |
| [pack/expo/skills/refresh-expo-lockfiles](../../pack/expo/skills/refresh-expo-lockfiles) | Refresh the dependencies of the Expo apps in this repository so the CI check on them goes green again. |
| [pack/go/skills/go-standard](../../pack/go/skills/go-standard) | Use when writing or changing Go in this repository — packages, `_test.go` files, and the gofmt/vet/golangci-lint/race checks on them — and when planning a refactor, merging packages or choosing a test strategy, before a file is open. |
| [pack/node/skills/frontend-stack](../../pack/node/skills/frontend-stack) | Use when starting a new frontend or web app in a repository, or choosing its framework, router, data fetching, UI library, package manager or linter, before the first file or scaffold command. |
| [pack/python/skills/python-standard](../../pack/python/skills/python-standard) | Use when writing or changing Python in this repository's source or test directories — modules, pytest tests, and the ruff/ty checks on them — and when planning a refactor, merging modules or choosing a test strategy, before a file is open. |
| [pack/shell/skills/shell-standard](../../pack/shell/skills/shell-standard) | Use when writing or changing shell that guards something — hooks in .claude/hooks/, pre-commit, pre-push or CI gate scripts, and the tests that assert on them. |
| [pack/go/](../../pack/go) | The Go pack: gofmt, golangci-lint, import and complexity gates, the Go standard skill and its instructions. |
| [pack/python/](../../pack/python) | The Python pack: ruff, ty and import gates, the pytest selector gate_python.py and the Python skill. |
| [pack/shell/](../../pack/shell) | The Shell pack: the shellcheck gate and the shell standard skill. |
| [pack/node/](../../pack/node) | The Node pack: the import gate on undeclared dependencies, the complexity gate and the stack skill for a new frontend. |
| [pack/powershell/](../../pack/powershell) | The PowerShell pack: the PSScriptAnalyzer lint gate. |
| [pack/expo/](../../pack/expo) | The Expo pack: the skill that refreshes the lockfiles of Expo apps. |
| [tests/pack/](../../tests/pack) | The Python tests of the packs and the shared fixtures the Go tests read too. |

**Depends on:** [init](init.md)

**Used by:** [dispatcher](dispatcher.md), [product](product.md)
<!-- lighthouse:end architecture -->

## What it does

A language pack installs, per language, the gates an unattended run relies on: a linter and a
formatter check on what a turn wrote, a gate on undeclared direct imports, and a selector that
lets the test gate run only the tests a commit touches. The gates are bash hooks around the
tool of the language, pinned and with a checked license; the Go side supplies the commands they
call (`lighthouse gate`, `lighthouse imports check`, `lighthouse lint check`). A gate is made
reliable by proof, a canary per rule, never by loosening its configuration until it is green. `contract/gate/` is a one-off flinch trial (#907): black-box tests of `internal/gate`, run by `go test ./...`; the flinch tool is not in go.mod, pack or CI.

## Main flows

- **Mutation measurement (#620).** A measurement, not a gate, first for Go; the pack for Python (mutmut) and JS/TS (Stryker) follows after the trial. `gremlins` is pinned (`[pins.gremlins]`, v0.10.2, release binary, not in `go.mod`); `lighthouse telemetry mutation` (`internal/mutation`) writes `test.mutation.score` per package, see [scores.md](../scores.md#de-score-testmutationscore-620). The tests without a mutant of their own are no score: the detail list lives in the comment on #620 (<https://github.com/CorneeldH/lighthouse/issues/620#issuecomment-8104512036>), not in a file (precedent #385). The command does not produce that list; a one-off script did, so a later periodic run has no list unless that script runs again. Trial on `internal/pusher`: 661 mutants, 80.0%, about 29 minutes; the list is candidates only, nothing was removed.
- **Test selection.** `[test_gate] command` calls `lighthouse gate go` or `lighthouse gate node`
  (`internal/gate`), and for Python `pack/python/scripts/gate_python.py`. The fragment of `pack/python` sets
  `[test_gate] command` to `python3 .lighthouse/scripts/gate_python.py -- uv run pytest -q`, and `init --upgrade`
  rewrites exactly the old default `uv run pytest -q` to it (`rewriteGateDefault` in
  `internal/initcmd/gatecommand.go`). Each maps the files of a commit to the packages, test files or web
  checks to run, and runs them; a selector that cannot decide exits 3, which `unchecked_exit_codes` reports as not tested.
- **Templates.** `pack/core/templates/` holds the files init seeds once instead of installing them
  as units: `labels.md`, the direction templates (`area.md`, `strategy.md`, `tenets.md`),
  `pull_request_template.md` and `glossary.md`. The glossary template is kept as `Pack.GlossaryTemplate` and seeded at `[paths] glossary`; see [init](init.md).
- **Choosing packs.** `init` proposes a pack from `pack/<p>/detect.toml`; only tracked or
  not-ignored files count, so `.venv` and `node_modules` never trigger one. `--upgrade` never adds
  a pack silently: it prints a stderr note with the `--pack` command and stdout stays
  `No changes.`. Packs apply core first, then alphabetically. A pack's `lighthouse.toml.fragment` only fills
  missing keys and never overwrites a project value. Go is detected on a tracked root `go.mod`,
  Python on a root `pyproject.toml`, Expo on `"expo"` in a `package.json`.
- **Direct imports.** `internal/importcheck` finds the projects of a repository per language and
  hands each to a checker: `go mod tidy -diff` for Go, deptry for Python, knip for Node. The
  verdicts combine into one exit code, findings winning over `COULD NOT CHECK`; a missing tool or
  environment is `COULD NOT CHECK`. The commit gate runs `lighthouse imports check --files <commit
  files>` itself, also without a `[test_gate] command`; `[imports] check = false` is the only
  opt-out. The pins of deptry and knip live in `internal/importcheck/pins.go`. Details:
  [test-gate.md](../test-gate.md). The per-file Go import parse is `internal/importparse`, shared
  by `internal/importcheck` and `internal/designmetrics` (its import-layer axis), so both read
  imports from one source. `Check` returns a `Result` that `Run` prints; the CLI builds `--json` from it.
- **Imports baseline.** `internal/importcheck/baseline.go` reads the `imports-baseline.toml` file in `.lighthouse`:
  one `[[finding]]` per language, file, rule and import, without a line number. With the file
  present every finding of `lighthouse imports check` ends in `[baseline]` or `[new]` and only a
  `[new]` one gives exit 1; without it nothing is labelled and every finding blocks. The imports
  gates stay `on` at every level (they have no stand, so not in `components.toml`); the baseline
  is what keeps `light` soft. A broken file is `COULD NOT CHECK`, never an empty baseline.
  `lighthouse imports baseline` writes it, keeping the entries of other languages. Details: [levels.md](../levels.md#the-imports-gate-and-its-baseline).
- **Lint wiring.** `internal/lintcheck` checks per language that the linter, its pin and the CI
  step are in place in a repo, and computes the floor: the blocking rules of the hook minus the
  rules that are not linter rules (`NON_LINTER_RULES` in the hook). A CI step it does not
  recognise is red, and lighthouse's own CI runs it as job `lint-check`. Details:
  [lint-check.md](../lint-check.md). `Check` returns a `Result` that `Run` prints; the CLI builds `--json` from it.
- **Node linters.** A Node root is wired with eslint or Biome (`@biomejs/biome` pinned exactly, `biome.json(c)`,
  a CI step `biome check|lint|ci`); both present must both be wired. No linter gives a finding
  proposing Biome (`recommended` rules, one `biome.json`); `init` writes none. `web/` stays eslint.
- **Lint gates.** Go lints once per turn at Stop, only the checkouts in which the turn touched a
  Go path (`lighthouse turn-roots --match`); gofmt is the per-edit gate. The floor is read from
  the effective result (`golangci-lint linters --json`, `shellcheck-repo.sh --check-floor`),
  never from `--enable-only` or `--norc`. A PowerShell hook passes its fixed rules through
  `-IncludeRule`, so a user settings file cannot switch one off.
- **Complexity limit.** `internal/complexity` measures every function: Go with gocyclo and
  gocognit as libraries, Node with an embedded pinned eslint per Node root, independent of the
  repo's own linter (Expo counts as Node). A function above the hard limit is red, and the counters (cyclomatic, cognitive, `repeated_strings`) may not
  rise against `complexity-baseline.toml`. `check --require-tight` also makes a drop red; CI
  runs it on pull requests, the Stop hooks `go-complexity-gate` and `node-complexity-gate` (which
  call `lighthouse complexity check`) do not. Adopters get `lighthouse-go-complexity.yml` or
  `lighthouse-node-complexity.yml` with their pack. Details: [complexity.md](../complexity.md).
- **Python ratchet.** `pack/python/scripts/quality/ratchet.py` has the arms `ruff` (counted
  rules, complexipy, `[duplication] repeated_strings`; may not rise), `show`, `tighten` (only
  lowers), `coverage` (diff coverage) and `nightly` (judges merged PRs). A `[coverage] exclude`
  entry is `{ path, issue }` and must point at an open issue, looked up live by `coverage` and
  `nightly` only. Baseline, pin files and nightly workflow for adopters:
  [python-quality.md](../python-quality.md). The ty-gate and the python-standard skill take the ty
  version from an optional `.ty-version` in the repo root (fallback: the pack pin), outside the ratchet.
- **Vulnerable dependencies.** Each language pack declares in `vuln-scan.toml` which lockfiles
  osv-scanner scans and which manifests trigger a scan, and names osv-scanner in `requires.toml`.
  The scan itself lives in `pack/core` and `internal/vulnscan` ([core](core.md)); see
  [vuln-scan.md](../vuln-scan.md).
- **The hooks.** Each pack has a `hooks` directory with `hooks.json` (the registrations init
  merges) and the bash gates, such as `pack/go/hooks/go-lint-gate.sh`.
- **Skills.** Each language has its standard skill (`go-standard`, `python-standard`,
  `shell-standard`); Expo has `refresh-expo-lockfiles`. The Node pack has `frontend-stack`, on at every
  level; a repo without a `package.json` needs `lighthouse init --upgrade --pack node` to get it.

## Invariants

- The Python scripts that `init` vendors stay out of the repo's own ruff: `pack/python/scripts/ruff.toml` (an adopter gets it next to the scripts, in `.lighthouse/scripts/`) is the nearest config for them, so `select = ["ALL"]` or `fix = true` of the repo never
  reaches them, `tests/pack/python/test_vendored_lint.py`.
- A file under `pack/` refers to a lighthouse-only doc by an absolute URL, never by a relative `docs/<file>.md` path,
  `internal/packcontract/packfiles_test.go:TestPackHasNoRelativeLighthouseDocsRefs`.
- Every rule of the import gates has a canary and every canary its rule,
  `internal/importcheck/canary_test.go:TestCanaryBijection`.
- The Go lint gate keeps its floor against a hostile adopter config,
  `internal/canary/go_test.go:TestGoLintGateFloorHostileConfig`.
- The PowerShell lint rules and their canaries are a bijection, `internal/canary/powershell_test.go:TestPowershellLintBijection`;
  a pack under `pack/` without a checker or a `packsWithoutLanguage` entry is unchecked, `internal/lintcheck/packs_test.go:TestEveryPackDirIsKnown`.
- Every ruff rule of the Python pack blocks on its canary,
  `tests/pack/python/test_canary.py:test_every_ruff_rule_blocks`.
- A selector without its tool is unchecked, never green,
  `internal/gate/go_test.go:TestGoMissingGoIsUnchecked`.
- The Go import checker is unchecked when it cannot run,
  `internal/importcheck/golang_test.go:TestGoCheckerUncheckedCases`.
- A floor without its hook is unchecked,
  `internal/lintcheck/floor_test.go:TestFloorMissingHookIsUnchecked`.
- A gate that stops on a signal is red (128+signal), and an unknown gate name is exit 3, never a
  silent green, `internal/gate/go_test.go:TestGoSignalledCommandIsRed` and
  `internal/cli/gate_test.go:TestGateUnknownSubcommandIsUnchecked`.
- A shell or Go config that switches off a floor rule blocks loudly, a stricter adopter config
  stays stricter (the floor is no ceiling), `internal/canary/shell_test.go:TestShellFloorHostile`
  and `internal/canary/go_test.go:TestGoLintGateFloorKeepsStricterAdopterConfig`.
- Every hook declares `BLOCKING_RULES` with one fixture per rule and none without a rule; a
  missing, empty or duplicate list fails instead of running zero canaries,
  `internal/canary/lists_test.go:TestBlockingRulesRejectsMissingEmptyOrDuplicate`.
- A CI step the lint check cannot prove exits with the linter's status is red,
  `internal/lintcheck/ciexit_test.go:TestExitStatusAllowlist`.
- A missing `uv`, `npx` or `go` fails a canary in CI and skips it locally, so a skipped canary
  never reads as green, `internal/importcheck/fakeenv_test.go` (`needTool`) and
  `internal/canary/lists_test.go:TestCanaryNeverSkips`.
- Complexity measures Go without comments, so `//nolint` has no effect,
  `internal/complexity/golang_test.go:TestMeasureGoIgnoresDirectives`.
- The hard limit never reads the baseline, and a score equal to the limit is green,
  `internal/complexity/run_test.go:TestRunNoBaselineStillJudgesHardLimit` and
  `TestRunHardLimitEqualIsGreen`.
- The complexity baseline loader fails closed (unknown section or key, missing key, non-integer
  is exit 3), and `tighten` never raises and refuses to write when a language is unmeasurable,
  `internal/complexity/baseline_test.go:TestLoadBaselineStrict` and
  `internal/complexity/run_test.go:TestTightenRefusesWhenUnchecked`.
- An unknown section or key in the baseline gives `config.UnknownKeyError`, so a baseline from a
  newer repo version names `lighthouse self-update` instead of a bare `unknown key`,
  `internal/config/unknown_test.go:TestUnknownKeyByVersion`.
- A half install of the Node measurement set is never used, `internal/complexity/nodeinstall_test.go:TestEnsureMeasureSetFailedInstallLeavesNoMarker`;
  generated files are not measured, `internal/complexity/node_test.go:TestWithoutGeneratedDropsMarkedFiles`; a root with Biome gets its own lint verdict, `internal/lintcheck/node_test.go:TestNodeCheckerBiomeWired`.
- A counter drop is red only under `--require-tight`, and an unmeasured axis is never a drop,
  `internal/complexity/run_test.go:TestRunRequireTightDropIsRed` and
  `TestRunRequireTightUnmeasuredAxisIsNoDrop`.
- The complexity workflows never mask a failure (no `continue-on-error`, no `|| true`), pin the
  lighthouse version from the manifest and run `npm ci` per Node root,
  `internal/packcontract/workflowcomplexity_test.go:TestComplexityWorkflowsNeverMaskFailure`.
- The accept list and `[vuln_scan] exclude` are read from the default branch, never from the
  pushed tree, and only advisories new on the head block,
  `internal/cli/vuln_scan_test.go:TestAcceptOnlyFromDefaultBranch` and
  `internal/vulnscan/diff_test.go:TestCompareOnlyNewBlocks`.
- Every blocking reason of the vulnerability scan has a canary,
  `internal/canary/vulnscan_test.go:TestEveryReasonHasACanary`.
- The Python `repeated_strings` measurement fails closed: a parse error or failing
  `git ls-files` is an error naming the path, never zero,
  `tests/pack/python/test_repeated_strings.py:test_syntax_error_names_path_version_and_advice`.
- A coverage exclusion without an open issue is red, and an unreadable issue counts as not open,
  `tests/pack/python/test_ratchet.py:test_check_unreadable_issue_fails`.
- A pack scan test binds every `[controller]` key named under `pack/` to `repoconfig.ControllerKeys`,
  so the pack never names a key the loader rejects,
  `internal/packcontract/controllerkeys_test.go:TestPackNamesOnlyKnownControllerKeys`.

## Where to start reading

- `internal/gate/gate.go`: what a selector is and how it exits.
- `internal/importcheck/importcheck.go`: one checker per language, one exit code.
- `pack/go/hooks/go-lint-gate.sh`: a typical pack hook.

## Rejected approaches

- Loosening a lint or type configuration to get a gate green, also in lighthouse itself
  (direction doc, N1).
- New Python outside `pack/python`; the bash hooks of the packs stay bash around their linter
  (N3).
  Exception: `pack/demo-video` ships its own Python (the engine of the demo-video skill). The pack
  is voluntary: only whoever turns it on needs `uv`, and the hooks and gates stay free of new
  Python. The pack can also record a real environment (`lighthouse serve`) instead of mock data; `tests/pack/demo_video/test_real_environment.py` covers it.
  The voice of the engine is chosen by name or ID (`demo_video.voice`); the default stays Bart, which
  with an ID needs no `voices_read` right, and a chosen voice that does not exist is never replaced by Bart.
- A stand-alone `go vet` in the Go Stop hook: it ignores `.golangci.yml` and would block on old
  debt that `issues.new-from-rev` hides. Go lints once per turn, not per edit, because a package
  often does not compile halfway through a change.
- A `.golangci.yml` or a `lighthouse.toml.fragment` shipped by `pack/go`: the adopter's own
  config is the blocking set, and a fragment key two packs deliver stops `init`.
- A floor check through `--enable-only` or `--norc`: both drop the adopter's own rules, so the
  hook would block less than the real run.
- A dynamic lint check (running the CI step on a canary copy) or only checking that a lint step
  exists: CI depends on runners and secrets, and presence misses `continue-on-error` and `|| true`.
- An escape hatch in `lighthouse.toml` for the lint floor: a second hand-kept rule list.
- Own import detection per language (a mapping of import names, a `go list` parser, `depcheck`,
  `depguard`): deptry, `go mod tidy -diff` and knip already know it. The gate installs no
  `node_modules` in the user's repo; its pinned measurement set lives in `<cache>/node-measure/<lockhash>`.
- golangci-lint for Go complexity: it always honours `//nolint` and needs build tags from
  somewhere. Biome as Node *measuring tool*: no score per function. Raising the Go limits for
  `if err != nil`: debt is not in the limit, and a Go-only norm breaks parity between packs.
- `new-from-rev` for complexity debt and a per-function debt list: the first hides old debt and
  counts nothing down, the second is an exception Python does not have.
- A bot PR that runs `complexity tighten` after a merge: an extra PR per drop, and the gain can be
  spent until it merges. Enforcing per PR instead leaves the baseline too high when two parallel
  PRs both lower it; the next PR is red through someone else's work and one `tighten` fixes it.
- One shared complexity workflow for both packs: a repo with both packs would get two units on
  one path. A Node root without `package-lock.json` is red, not skipped.
- Counting every string literal for `repeated_strings`, `goconst` and `sonarjs/no-duplicate-string`:
  they count everything, are suppressible or skip short strings, and are not position-bound.
- A live issue check in every Python baseline `load()`: every `ruff` run would need network and a
  token.
- A `govulncheck`, `pip-audit` or `npm audit` per language, a bash hook per pack, or CI only for
  the vulnerability scan: three databases, four copies, and the vulnerable version is already on
  origin.

## Known pitfalls

- `typecheck` is a blocking reason of `go-lint-gate` but not a linter in golangci-lint 2.15: it
  cannot be switched off and has no floor, hence `NON_LINTER_RULES`. Shell does the same with
  `strict-style`.
- A canary copies its violation to a neutral name (`canary.<ext>`) and needs exit 2 plus the
  tool's own marker, not a loose substring. Canaries that need real linters run behind the
  `canary` build tag in one CI job that fails, never skips, on a missing tool; plain
  `go test ./...` runs only the untagged bijection tests.
- Go is detected on a tracked root `go.mod` only; one in a subdirectory does not count. A
  `-shuffle=on` run never comes from the test cache, so the test gate leaves it out and CI keeps
  it.
- The commit gate skips the import check on `git commit -a` or `git add -A && git commit` in one
  Bash call, because nothing is staged on `pre`. Findings in files outside `--files` do not block
  unless a manifest or lockfile of that project is touched. Expo has no import hook of its own;
  `pack/node` covers it through knip's Expo plugin.
- After an upgrade a repo without `complexity-baseline.toml` is red on the hard limit, never a
  permanent `COULD NOT CHECK`; the hook shows the `tighten --init` hint. The Node measurement no
  longer depends on the repo: it needs `node` and, on first use, `npm` and network. In git it
  measures what git tracks or does not ignore. A failed install is `COULD NOT CHECK`.
- Run `lighthouse init --upgrade` before `lighthouse complexity tighten`: a key written by a
  newer binary is rejected as unknown by CI on an older manifest version. A Node finding for a
  cognitive-only report has no function name (`<anonymous>@<line>`).
- Run the `--require-tight` step on `pull_request`, never on a push to `main`: parallel PRs that
  both lower the baseline would turn `main` red. The installed complexity workflows cannot be
  adjusted, because `init --upgrade` overwrites them, and they measure Node a second time next to
  `ci.yml`.
- Python: with any coverage exclusion, `coverage` and `nightly` need a forge token in CI
  (`GH_TOKEN` and `permissions: issues: read`). Run the ratchet with the project's Python, an
  older interpreter makes the duplication measurement red. A new `scripts/quality` module is
  registered in `pack/SOURCES.toml`, `pack/python/levels.toml` and the file lists in
  `internal/packs/component_test.go` and `core_test.go`.
- Every `pack/<pack>/levels.toml` has a `[prevents]` table with one line per component: the problem it
  stops. `docs/levels.md` is checked against it and the *Steer* tab shows it ([core](core.md)).
- PowerShell: the helper `psscriptanalyzer-repo.ps1` needs `#!/usr/bin/env pwsh` or it installs
  as 0644, the hook normalises Windows backslash paths to find the repo of the edited file, and
  the canary harness strips every `LIGHTHOUSE_*` variable: a test passes `LIGHTHOUSE_PSSA_VERSION`.
- The pre-push block of the vulnerability scan lives in the shared git dir and the binary per
  checkout; a checkout whose binary does not know `vuln-scan` ends in `COULD NOT CHECK`. Details:
  [vuln-scan.md](../vuln-scan.md).
