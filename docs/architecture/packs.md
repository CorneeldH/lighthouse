---
area: packs
summary: "The language packs (Go, Python, Shell, Node, PowerShell, Expo) and their gates: lint, imports, complexity, tests."
packages:
  - internal/complexity
  - internal/gate
  - internal/importcheck
  - internal/lintcheck
skills:
  - pack/expo/skills/...
  - pack/go/skills/...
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
    summary: "The Node pack: the import gate on undeclared dependencies and the complexity gate."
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
| [internal/complexity](../../internal/complexity) | Package complexity measures the per-function complexity of the code in a repository. |
| [internal/gate](../../internal/gate) | Package gate holds the test-gate selectors: they map the files of a commit to what a test command should run, and run it. |
| [internal/importcheck](../../internal/importcheck) | Package importcheck is the gate on undeclared direct imports: it finds the projects of a repository per language, hands each to a Checker and combines the results into one exit code. |
| [internal/lintcheck](../../internal/lintcheck) | Package lintcheck is the gate on a repository whose linter is not wired: per language it asks a Checker whether the linter, its pin and the CI step are in place, and combines the answers into one exit code. |
| [pack/expo/skills/refresh-expo-lockfiles](../../pack/expo/skills/refresh-expo-lockfiles) | Refresh the dependencies of the Expo apps in this repository so the CI check on them goes green again. |
| [pack/go/skills/go-standard](../../pack/go/skills/go-standard) | Use when writing or changing Go in this repository — packages, `_test.go` files, and the gofmt/vet/golangci-lint/race checks on them — and when planning a refactor, merging packages or choosing a test strategy, before a file is open. |
| [pack/python/skills/python-standard](../../pack/python/skills/python-standard) | Use when writing or changing Python in this repository's source or test directories — modules, pytest tests, and the ruff/ty checks on them — and when planning a refactor, merging modules or choosing a test strategy, before a file is open. |
| [pack/shell/skills/shell-standard](../../pack/shell/skills/shell-standard) | Use when writing or changing shell that guards something — hooks in .claude/hooks/, pre-commit, pre-push or CI gate scripts, and the tests that assert on them. |
| [pack/go/](../../pack/go) | The Go pack: gofmt, golangci-lint, import and complexity gates, the Go standard skill and its instructions. |
| [pack/python/](../../pack/python) | The Python pack: ruff, ty and import gates, the pytest selector gate_python.py and the Python skill. |
| [pack/shell/](../../pack/shell) | The Shell pack: the shellcheck gate and the shell standard skill. |
| [pack/node/](../../pack/node) | The Node pack: the import gate on undeclared dependencies and the complexity gate. |
| [pack/powershell/](../../pack/powershell) | The PowerShell pack: the PSScriptAnalyzer lint gate. |
| [pack/expo/](../../pack/expo) | The Expo pack: the skill that refreshes the lockfiles of Expo apps. |
| [tests/pack/](../../tests/pack) | The Python tests of the packs and the shared fixtures the Go tests read too. |

**Depends on:** [init](init.md)

**Used by:** [product](product.md)
<!-- lighthouse:end architecture -->

## What it does

A language pack installs, per language, the gates an unattended run relies on: a linter and a
formatter check on what a turn wrote, a gate on undeclared direct imports, and a selector that
lets the test gate run only the tests a commit touches. The gates are bash hooks around the
tool of the language, pinned and with a checked license; the Go side of lighthouse supplies the
commands they call (`lighthouse gate`, `lighthouse imports check`, `lighthouse lint check`). A
gate is made reliable by proof, a canary per rule, never by loosening its configuration until it
is green.

## Main flows

- **Test selection.** `[test_gate] command` calls `lighthouse gate go` or `lighthouse gate node`
  (`internal/gate`), and for Python `pack/python/scripts/gate_python.py`. Each maps the files of
  a commit to the packages, test files or web checks to run, and runs them; a selector that
  cannot decide exits 3, which `unchecked_exit_codes` reports as not tested.
- **Direct imports.** `internal/importcheck` finds the projects of a repository per language and
  hands each to a checker: `go mod tidy -diff` for Go, deptry for Python, knip for Node. The
  verdicts combine into one exit code; a missing tool or environment is `COULD NOT CHECK`.
- **Lint wiring.** `internal/lintcheck` checks per language that the linter, its pin and the CI
  step are in place in a repo, and computes the floor: the blocking rules of the hook minus the
  rules that are not linter rules.
- **Complexity limit.** `internal/complexity` measures every function: Go with gocyclo and
  gocognit as libraries, Node with eslint per Node root. A function above the hard limit is red,
  and the count above the counter thresholds may not rise against `complexity-baseline.toml`.
  The Stop hooks `go-complexity-gate` and `node-complexity-gate` call `lighthouse complexity check`.
- **Vulnerable dependencies.** Each language pack declares in `vuln-scan.toml` which lockfiles
  osv-scanner scans and which manifests trigger a scan, and names osv-scanner in `requires.toml`.
  The scan itself lives in `pack/core` and `internal/vulnscan` ([core](core.md)); see
  [vuln-scan.md](../vuln-scan.md).
- **The hooks.** Each pack has a `hooks` directory with `hooks.json` (the registrations init
  merges) and the bash gates, such as `pack/go/hooks/go-lint-gate.sh`.
- **Skills.** Each language has its standard skill (`go-standard`, `python-standard`,
  `shell-standard`); Expo has `refresh-expo-lockfiles`.

## Invariants

- Every rule of the import gates has a canary and every canary its rule,
  `internal/importcheck/canary_test.go:TestCanaryBijection`.
- The Go lint gate keeps its floor against a hostile adopter config,
  `internal/canary/go_test.go:TestGoLintGateFloorHostileConfig`.
- The PowerShell lint rules and their canaries are a bijection,
  `internal/canary/powershell_test.go:TestPowershellLintBijection`.
- Every ruff rule of the Python pack blocks on its canary,
  `tests/pack/python/test_canary.py:test_every_ruff_rule_blocks`.
- A selector without its tool is unchecked, never green,
  `internal/gate/go_test.go:TestGoMissingGoIsUnchecked`.
- The Go import checker is unchecked when it cannot run,
  `internal/importcheck/golang_test.go:TestGoCheckerUncheckedCases`.
- A floor without its hook is unchecked,
  `internal/lintcheck/floor_test.go:TestFloorMissingHookIsUnchecked`.

## Where to start reading

- `internal/gate/gate.go`: what a selector is and how it exits.
- `internal/importcheck/importcheck.go`: one checker per language, one exit code.
- `pack/go/hooks/go-lint-gate.sh`: a typical pack hook.

## Rejected approaches

- Loosening a lint or type configuration to get a gate green, also in lighthouse itself
  (direction doc, N1).
- New Python outside `pack/python`; the bash hooks of the packs stay bash around their linter
  (N3).

## Known pitfalls

None recorded yet.
