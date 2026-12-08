# Complexiteitsgrens: kleine punten uit de review van #384 — implementatieplan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Elk punt uit issue #763 is opgelost, of staat als comment op het issue met de reden waarom niet; `lighthouse complexity check` blijft exit 0 op lighthouse zelf.

**Architecture:** Kleine wijzigingen in `internal/complexity` (code en tests), één gedeelde exportfunctie in `internal/lintcheck`, twee Stop-hooks in `pack/go` en `pack/node`, en `docs/complexity.md`. Geen nieuw gedrag buiten de punten van het issue.

**Tech Stack:** Go, bash (hooks), BurntSushi/toml, Go-tests in `internal/complexity`, `internal/cli`, `internal/lintcheck`, `internal/repopins`.

**Spec:** issue #763 (de lijst punten en de twee acceptatiecriteria zijn de spec).

## Global Constraints

- Artefacten (plan, docs, commitberichten, changelog-fragment) zijn Nederlands; code, commentaar en testnamen zijn Engels (`code_language`).
- Marker `// lighthouse: allow-language` blijft staan op elke nieuwe signatuur met een `Lang`.
- Voor elke commit: `lighthouse imports check` naast `[test_gate] command`. Nooit `--no-verify`.
- Een wijziging onder `pack/` draait daarna `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null` en commit de geïnstalleerde kopie; `.claude/hooks/lighthouse/` nooit met de hand.
- Elke test noemt in zijn doc-comment de productiewijziging die hem laat falen (`lighthouse-test-standard`).
- Eén changelog-fragment in `changelog.d/` voor de hele PR (Task 7).

## Besluiten per punt

| Punt van het issue | Besluit |
|---|---|
| `ParseESLint` ongebruikte `dir` | oplossen: parameter weg (Task 1) |
| `Env.LookPath` nergens gelezen | oplossen: gebruiken voor de `npx`-controle (Task 1) |
| `npx` ontbreekt → harde fout | oplossen: `UncheckedError` met reden (Task 1) |
| `exactVersionPattern` dubbel | oplossen: `lintcheck.ExactVersion`, `complexity` importeert die; geen importcyclus (`lintcheck` importeert `complexity` niet) (Task 2) |
| baseline-lader regel 0 | oplossen: quoted header telt mee; inline table en dotted key falen dicht met een duidelijke fout (Task 3) |
| volgorde `unknown section` | oplossen: gesorteerd (Task 3) |
| `WriteBaseline` negatief getal | oplossen: fout (Task 3) |
| `<anonymous>@<regel>` bij alleen cognitieve melding | **niet oplossen**: eslint/sonarjs geeft geen naam, `<bestand>:<regel>` staat al in elke bevinding. Een test pint het gedrag; reden als comment (Task 4) |
| `hardScores` zonder `Func`-tiebreak | oplossen (Task 4) |
| tests `measureNodeRepo`, `Run`/`Show`, `existingFiles`, canary, repopins, CLI | oplossen (Task 5 en 6) |
| hook bij alleen `complexity-baseline.toml` | oplossen: toevoegen aan `PATTERNS` van beide hooks (Task 6) |
| `docs/complexity.md` drie ontbrekende punten | oplossen (Task 7) |

## Review Focus

- `npx` ontbreekt op PATH: `check` moet exit 3 geven met een leesbare reden, geen crash en geen groen.
- Een baseline met `["node"]`, `node.cognitive_over_15 = 3` of `node = { … }`: nooit stil groen, nooit regel 0 in een bevinding.
- `tighten` met één teller omhoog en één omlaag: schrijft niets en is rood.
- Een repo met alleen een gewijzigd `complexity-baseline.toml`: de hook meet toch.
- Een stat-fout die geen ENOENT is (bijvoorbeeld een pad met een bestand als parent): fout, geen stil overslaan.

## File Structure

- `internal/complexity/node.go`, `env.go`, `baseline.go`, `run.go`: code (Tasks 1–4).
- `internal/lintcheck/node.go`: exporteert `ExactVersion` (Task 2).
- `internal/complexity/{node,baseline,run,canary,hook}_test.go`, `internal/cli/complexity_test.go`, `internal/repopins/workflows_test.go`: tests (Tasks 1–6).
- `pack/go/hooks/go-complexity-gate.sh`, `pack/node/hooks/node-complexity-gate.sh` en de geïnstalleerde kopieën: hook (Task 6).
- `docs/complexity.md`, `changelog.d/`: docs (Task 7).

---

### Task 1: `ParseESLint` zonder `dir`, `npx` via `Env.LookPath`

**Files:**
- Modify: `internal/complexity/node.go:103-110` (`ParseESLint`), `:49-51` (`MeasureNode`)
- Modify: `internal/complexity/node_test.go:25,36` (aanroepen van `ParseESLint`)
- Test: `internal/complexity/node_test.go`

**Interfaces:**
- Produces: `func ParseESLint(root string, data []byte) ([]Score, error)`.
- Consumes: `Env.LookPath func(string) (string, error)` (default `exec.LookPath`, `env.go:52-54`).

- [ ] **Step 1: Schrijf de falende test** `TestMeasureNodeNpxMissing` in `node_test.go`: een `Env` met `LookPath` die `exec.ErrNotFound` geeft voor `npx`, een Node-root met `node_modules/eslint`. Verwacht: `MeasureNode` geeft `err == nil`, één `UncheckedError` (`Lang: LangNode`) waarvan de `Reason` `npx` en `PATH` noemt, en `Exec` is niet aangeroepen. Faalt zonder de wijziging omdat `LookPath` niet gelezen wordt.
- [ ] **Step 2: Run** `go test ./internal/complexity/ -run TestMeasureNodeNpxMissing` — verwacht FAIL.
- [ ] **Step 3: Implementeer** in `MeasureNode`, vóór `env.exec`: `if _, err := env.LookPath("npx"); err != nil` → `return nil, []UncheckedError{{Lang: LangNode, Reason: "npx is not on PATH; install Node.js"}}, nil`. Verwijder de parameter `dir` van `ParseESLint` en pas de twee aanroepen in `node_test.go` aan.
- [ ] **Step 4: Run** `go test ./internal/complexity/` — verwacht PASS (bestaande tests injecteren `Exec`; geef ze waar nodig een `LookPath` die slaagt).
- [ ] **Step 5: Commit** `fix(complexity): npx ontbreekt wordt COULD NOT CHECK; ParseESLint zonder ongebruikte dir (#763)`.

### Task 2: Eén `exactVersionPattern`

**Files:**
- Modify: `internal/lintcheck/node.go:115-120` (exporteer als `ExactVersion`, werk de aanroep op `:48` en de test op `internal/lintcheck/node_test.go:117` bij)
- Modify: `internal/complexity/node.go:22-23,88,~190` (verwijder `exactVersionPattern` en `exactVersion`, gebruik `lintcheck.ExactVersion`)

**Interfaces:**
- Produces: `func ExactVersion(v string) bool` in package `lintcheck`.

- [ ] **Step 1: Controleer** `go list -deps ./internal/lintcheck | grep internal/complexity` is leeg (geen cyclus). Is hij niet leeg: stop, laat de duplicatie staan en zet de reden in het issue-comment.
- [ ] **Step 2: Hernoem en exporteer**; de bestaande test `internal/lintcheck/node_test.go:117` is de test (hij hoort `ExactVersion` te dekken). Complexity gebruikt `sonarjsPinned` met `lintcheck.ExactVersion(v)`; de bestaande sonarjs-tests in `node_test.go` dekken het gedrag.
- [ ] **Step 3: Run** `go test ./internal/complexity/ ./internal/lintcheck/ && lighthouse imports check` — verwacht PASS.
- [ ] **Step 4: Commit** `refactor(complexity): één ExactVersion in lintcheck (#763)`.

### Task 3: Baseline-lader en -schrijver

**Files:**
- Modify: `internal/complexity/baseline.go:59-63` (volgorde), `:114-136` (`baselineLines`), `:144-155` (`WriteBaseline`)
- Test: `internal/complexity/baseline_test.go` (tabel bij `:34`, `WriteBaseline`-tests bij `:105-136`)

**Interfaces:**
- Produces: `WriteBaseline(root string, b Baseline) error` geeft een `baselineError` (`<lang>.<key> is negative`) bij een negatieve teller.

- [ ] **Step 1: Schrijf falende tests**: (a) `TestLoadBaselineQuotedHeaderHasLine`: `["node"]` geeft een sleutel met regel > 0. (b) `TestLoadBaselineRejectsInlineTableAndDottedKey`: `node = { cyclomatic_over_10 = 1, cognitive_over_15 = 1 }` en `[node]` met `cognitive_over_15.x = 1` geven een fout die de sleutel noemt, geen regel 0. (c) `TestLoadBaselineUnknownSectionsSorted`: `[zeta]` en `[alpha]` → de fout noemt altijd `alpha` (draai 20 keer). (d) `TestWriteBaselineNegative`: `CyclomaticOver10: -1` → fout `is negative`, bestand niet geschreven.
- [ ] **Step 2: Run** `go test ./internal/complexity/ -run 'Baseline'` — verwacht FAIL.
- [ ] **Step 3: Implementeer**: `sectionLine` accepteert optionele aanhalingstekens rond de naam; na `parseSection` een sleutel zonder regel in `Lines` → `baselineError("%s.%s: use a [%s] section with plain key = value lines", …)`; verzamel de onbekende sectienamen, `sort.Strings`, meld de eerste; `WriteBaseline` valideert vóór het schrijven.
- [ ] **Step 4: Run** `go test ./internal/complexity/` — verwacht PASS.
- [ ] **Step 5: Commit** `fix(complexity): baseline-lader en -schrijver strenger en deterministisch (#763)`.

### Task 4: `hardScores`-volgorde en de anonieme functienaam

**Files:**
- Modify: `internal/complexity/run.go:276-288` (`hardScores`)
- Test: `internal/complexity/run_test.go`, `internal/complexity/node_test.go`

- [ ] **Step 1: Schrijf tests**: `TestHardScoresTieBreaksOnFunc` (twee scores, zelfde `Lang`/`File`/`Line`/`Axis`, `Func` `b` vóór `a` aangeleverd → uitvoer `a`, `b`; faalt zonder de `Func`-vergelijking) en `TestParseESLintCognitiveOnlyIsAnonymous` (pint dat een cognitieve melding zonder cyclomatische buur `<anonymous>@<regel>` blijft).
- [ ] **Step 2: Run** `go test ./internal/complexity/ -run 'HardScores|CognitiveOnly'` — de eerste FAIL.
- [ ] **Step 3: Implementeer** in de `less`: na `axisRank` een vergelijking `a.Func < b.Func`.
- [ ] **Step 4: Run** `go test ./internal/complexity/` — PASS.
- [ ] **Step 5: Commit** `fix(complexity): hardScores sorteert ook op functienaam (#763)`.

### Task 5: Ontbrekende tests in `internal/complexity` en `internal/cli`

**Files:**
- Test: `internal/complexity/run_test.go` (patroon: `TestRunLangsFromManifest :220`, `TestShowUncheckedIsThree :328`, `TestTightenRefusesWhenUnchecked :421`, fake `Exec`/`Env`), `internal/complexity/node_test.go:275`, `internal/cli/complexity_test.go:100`

- [ ] **Step 1: Schrijf de tests** (elk draait groen op de huidige code of toont een echte bug; meld een bug als eigen commit):
  - `TestMeasureNodeRepoDiscoverError`: `Discover` faalt → fout teruggegeven.
  - `TestMeasureNodeRepoOneRootFailsOneSucceeds`: één root zonder `node_modules`, één met geldige eslint-uitvoer → scores van de tweede én een `UncheckedError` van de eerste.
  - `TestMeasureNodeRepoZeroRoots`: nul roots → geen scores, geen `UncheckedError`.
  - `TestRunBrokenManifestIsThree`: kapotte `.lighthouse/manifest.toml` → exit 3.
  - `TestShowBrokenBaselineIsThree`: kapotte baseline → exit 3 en de fout op stderr.
  - `TestRunPrintsGoBeforeNode`: beide talen actief → `go`-regels vóór `node`-regels in de uitvoer.
  - `TestTightenOneUpOneDownWritesNothing`: go-teller omhoog, node-teller omlaag → rood en het baselinebestand byte-gelijk.
  - `TestExistingFilesStatErrorNotENOENT`: een pad waarvan een parent een gewoon bestand is (`ENOTDIR`) → fout, geen stil weglaten.
  - In `internal/cli/complexity_test.go`: `TestComplexityShowPrintsCounters` controleert de volledige regel `go cyclomatic_over_10 = <n> (baseline <m>)` in plaats van `out != ""`; nieuw `TestComplexityParentLangFlag` voor `complexity --lang go check` (de parent-flag voor het subcommando).
- [ ] **Step 2: Run** `go test ./internal/complexity/ ./internal/cli/` — PASS (of een bug gevonden en eerst als eigen `fix`-commit opgelost).
- [ ] **Step 3: Commit** `test(complexity): dekking voor de gaten uit de review van #384 (#763)`.

### Task 6: Canary, repopins en hooks

**Files:**
- Modify: `internal/complexity/canary_test.go:149-165` (`runCanary`), `internal/repopins/workflows_test.go:540-549`
- Modify: `pack/go/hooks/go-complexity-gate.sh:72-80`, `pack/node/hooks/node-complexity-gate.sh:74-77` (`PATTERNS`)
- Test: `internal/complexity/hook_test.go`; fixtures `tests/pack/fixtures/hooks/Stop/{go,node}-complexity-gate.json` bijwerken als een test ze telt
- Modify (dogfood): `.claude/hooks/lighthouse/` via `init --upgrade`

- [ ] **Step 1: Schrijf falende tests**: (a) `runCanary` telt de bevindingsregels en eist er precies één (`finding.FindAllString(stderr, -1)`); faalt als een fixture er twee geeft. (b) `TestCIChecksComplexityInGoAndWeb` vergelijkt de setup-go-SHA van de `web`-job met die van de `go`-job (twee regex-captures, gelijk). (c) In `hook_test.go` `TestComplexityHookMeasuresBaselineOnlyTurn` per hook: een beurt die alleen `complexity-baseline.toml` schrijft is `touched`, niet `untouched` (patroon van de bestaande hooktests).
- [ ] **Step 2: Run** `go test ./internal/complexity/ ./internal/repopins/` — (c) FAIL.
- [ ] **Step 3: Implementeer**: voeg `complexity-baseline.toml` toe aan `PATTERNS` in beide hooks.
- [ ] **Step 4: Dogfood**: draai de `init --upgrade` uit Global Constraints en commit de bijgewerkte kopie in `.claude/hooks/lighthouse/`; een tweede run meldt `No changes.`.
- [ ] **Step 5: Run** `go test ./internal/complexity/ ./internal/repopins/ && go test -tags canary ./internal/complexity/` — PASS.
- [ ] **Step 6: Commit** `fix(complexity): een beurt die alleen de baseline wijzigt triggert de hook (#763)` (pack, kopie en tests in één commit); de test-only wijzigingen van (a) en (b) in een eigen `test(complexity)`-commit.

### Task 7: Docs, changelog en afsluiting

**Files:**
- Modify: `docs/complexity.md` (sectie `tighten`, sectie *De Stop-hooks*, sectie *Node: eslint en de plugin*; hook-patroonlijst noemt nu ook `complexity-baseline.toml`)
- Create: `changelog.d/complexiteit-kleine-punten.md`

- [ ] **Step 1: Docs**: noem `tighten` zonder baseline (schrijft niets en geeft exit 3, of de werkelijke uitkomst — controleer met `go run ./cmd/lighthouse complexity tighten` in een lege tempdir), een repo zonder manifest (`complexity: no .lighthouse/manifest.toml: no language to check`, exit 0), fatale eslint-meldingen (bestand per regel op stderr, `COULD NOT CHECK`, exit 3), `npx` niet op PATH, en de toegevoegde hook-trigger.
- [ ] **Step 2: Changelog** `changelog.d/complexiteit-kleine-punten.md` met `type: fixed`, één regel Engels over `npx` ontbreekt, de strengere baseline-lader en de hook die ook op `complexity-baseline.toml` triggert.
- [ ] **Step 3: Verifieer**: `go test ./... ` (of `[test_gate] command`), `lighthouse imports check`, `go run ./cmd/lighthouse complexity check` → exit 0, en de installed-copy-check uit Task 6 geeft `No changes.`.
- [ ] **Step 4: Comment op #763** met de reden voor het ene niet-opgeloste punt (`<anonymous>@<regel>`) en het resultaat per punt; `lighthouse forge issue comment 763 --body-file <bestand>` (sandbox uit).
- [ ] **Step 5: Commit** `docs(complexity): ontbrekende gevallen en changelog (#763)`.
