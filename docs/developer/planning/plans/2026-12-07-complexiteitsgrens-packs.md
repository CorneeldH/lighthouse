# Complexiteitsgrens per functie — implementatieplan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `lighthouse complexity check|show|tighten` dwingt per functie een harde complexiteitsgrens af (cyclomatisch ≤ 20, cognitief ≤ 25) en een teller die niet mag stijgen (aantal > 10 en > 15), voor Go en Node/Expo. Twee Stop-hooks en CI dragen hem, en lighthouse zelf is de eerste toepassing.

**Architecture:** Een nieuw package `internal/complexity` meet Go in-process met de libraries `gocyclo` en `gocognit`, op bestanden die zonder comments geparst zijn. Node meet het met de eslint van het project, met de regels via de CLI. Eén `Run` oordeelt over de harde grens en vergelijkt de tellers met `complexity-baseline.toml`. CLI, hooks en canary's volgen het patroon van `lighthouse imports check` (`internal/importcheck`, `internal/cli/imports.go`, `pack/*/hooks/*-imports-gate.sh`).

**Tech Stack:** Go, `github.com/fzipp/gocyclo` v0.6.0 (BSD-3-Clause), `github.com/uudashr/gocognit` v1.3.0 (MIT), `github.com/BurntSushi/toml` (al in `go.mod`), eslint (van het project), `eslint-plugin-sonarjs` 4.2.3 (LGPL-3.0-only, devDependency), bash voor de hooks.

**Spec:** [2026-12-06-complexiteitsgrens-packs-design.md](../specs/2026-12-06-complexiteitsgrens-packs-design.md)

**Uitzondering:** #384 is geblokkeerd door #667 en #738. Dit plan is op verzoek van Corneel toch nu geschreven; de regel "spec ja, plan nee" blijft verder gelden. Taak 1 t/m 6 raken die twee issues niet. **Taak 7 start pas als #667 en #738 gemerged zijn.** Taak 8 komt na taak 7.

## Global Constraints

- Grenzen: harde grens cyclomatisch `20` en cognitief `25`; teller cyclomatisch `> 10` en cognitief `> 15`. Gelijk aan de grens is groen, alleen strikt erboven telt.
- Exitcodes van `lighthouse complexity`: `0` groen, `1` rood, `3` (`gate.Unchecked`) bij `COULD NOT CHECK`, ook voor een gebruiks- of configfout. Rood wint: is één as rood en een andere niet meetbaar, dan is de uitkomst exit `1`.
- Bevindingsregel, letterlijk: `<file>:<line>: <ID> <func> — <axis> <score> > <limit>`, met `<ID>` een van `hard-cyclomatic`, `hard-cognitive` of `counter-rise`. Bij `counter-rise` is `<file>:<line>` de regel van de sleutel in `complexity-baseline.toml`, en `<func>` is `<lang>.<key>`.
- Go: geparst met `go/parser` **zonder** `parser.ParseComments`, zodat `//nolint`, `//gocyclo:ignore` en `//gocognit:ignore` geen effect hebben. Alle `.go`-bestanden die git volgt, ook testcode en bestanden achter een build-tag. Een pad met een segment `testdata`, `node_modules` of `vendor` telt niet mee (spec §1, *Go*).
- Node: `npx --no-install eslint --no-inline-config --plugin sonarjs --rule 'complexity: [error, 10]' --rule 'sonarjs/cognitive-complexity: [error, 15]' --format json .`, in elke Node-root van `importcheck.Discover(root, "node")`. De config van de adopter wordt niet aangeraakt.
- Talen: zonder `--lang` de packs uit `.lighthouse/manifest.toml`, met `expo` als `node`, net als `manifestLanguages` in `internal/importcheck`.
- Baseline: `complexity-baseline.toml` in de repo-root, secties `[go]` en `[node]`, elk precies `cyclomatic_over_10` en `cognitive_over_15`. De lader is strikt en faalt dicht.
- Uitvoer van de CLI en de hooks is Engels; docs en changelog zijn Nederlands.
- Elk nieuw bestand onder `pack/` krijgt een `[[file]]`-regel met `new = true` in `pack/SOURCES.toml`. Elke wijziging onder `pack/` draait `go run ./cmd/lighthouse init --upgrade` en commit de geïnstalleerde kopie.
- Geen `//nolint`, geen `eslint-disable`, geen nieuwe Python.
- Voor elke commit: `lighthouse imports check` naast `[test_gate] command`.

## Review Focus

1. **Een ignore-directive in de adopterscode.** Een functie met `//gocognit:ignore`, `//gocyclo:ignore` of `//nolint` erboven telt gewoon mee. Getest in taak 1.
2. **Een Node-project zonder `node_modules` of zonder de plugin.** Zonder `node_modules` of eslint: `COULD NOT CHECK` met de hint `npm ci`. Zonder exact gepinde `eslint-plugin-sonarjs`: de cyclomatische as meet door, de cognitieve as is `COULD NOT CHECK`. Nooit een stil groen. Getest in taak 2.
3. **Een typo in de baseline** (`cognitive_over15`, `[golang]`). Dat geeft exit 3 met de naam van de sleutel, en wordt nooit stil genegeerd. Getest in taak 3.
4. **Een repo zonder baseline na een upgrade.** De harde grens wordt toch gecontroleerd; de teller slaat over met een hint. Getest in taak 4.
5. **Fixtures met opzettelijk complexe functies onder `testdata/`.** Die tellen niet mee bij het meten van lighthouse zelf. Getest in taak 1, en zichtbaar in taak 7 (de meting van lighthouse is op nul).

---

### Taak 1: Go meten

**Files:**
- Create: `internal/complexity/complexity.go`, `internal/complexity/golang.go`
- Create: `internal/complexity/golang_test.go`, `internal/complexity/testdata/go/sample/sample.go`, `internal/complexity/testdata/go/sample/go.mod`
- Modify: `go.mod`, `go.sum`

**Interfaces:**
- Produces:
  - `type Lang string` (`"go"`, `"node"`)
  - `type Axis string`, met `Cyclomatic Axis = "cyclomatic"` en `Cognitive Axis = "cognitive"`
  - `type Score struct { Lang Lang; File string; Line int; Func string; Axis Axis; Score int }`, met `File` relatief aan de root en slash-gescheiden
  - `const HardCyclomatic, HardCognitive, CounterCyclomatic, CounterCognitive = 20, 25, 10, 15`
  - `func MeasureGo(root string, files []string) ([]Score, error)`: `files` zijn repo-relatieve paden, de caller filtert ze. Voor elke functie levert het een Score per as, ook onder de drempel.
  - `func GoFiles(tracked []string) []string`: houdt de `.go`-bestanden over, zonder `testdata`-, `node_modules`- of `vendor`-segment.

- [ ] **Stap 1: Schrijf de fixture `testdata/go/sample/sample.go`.**
  Ze bevat vier functies:
  - `Flat`: geen takken, scoort 1 en 0.
  - `Nested`: drie geneste `if`-s in een `for`.
  - `Ignored`: hetzelfde lichaam als `Nested`, met `//gocognit:ignore`, `//gocyclo:ignore` en `//nolint` in de doc-comment.
  - `OverHard`: een `switch` met 21 `case`-s, plus één `if` met drie geneste `if`-s, zodat de cognitieve score boven 25 komt.

  Meet de verwachte scores met golangci-lint v2.15.0 en de meetconfig uit #662 (`gocyclo`/`gocognit`, `min-complexity: 0`). Zet de waarden als constanten in de test.

- [ ] **Stap 2: Schrijf de falende tests.**
  - `TestMeasureGoMatchesGolangci`: `MeasureGo` op de fixture geeft voor elke functie en as precies de golangci-waarden uit stap 2.
  - `TestMeasureGoIgnoresDirectives`: `Ignored` krijgt dezelfde scores als `Nested`, en staat in het resultaat.
  - `TestGoFilesSkipsTestdataVendorNodeModules`: invoer `a.go`, `x/testdata/b.go`, `vendor/c.go`, `web/node_modules/d.go`, `e.txt` en `f_test.go` geeft precies `a.go` en `f_test.go`.
  - `TestMeasureGoBuildTagFileCounts`: een bestand met `//go:build e2e` telt mee.

- [ ] **Stap 3: Draai de tests en zie ze falen.**
  `go test ./internal/complexity/ -run 'MeasureGo|GoFiles'` geeft FAIL (ongedefinieerd).

- [ ] **Stap 4: Implementeer.**
  - Voeg eerst de imports toe, en draai dan `go get github.com/fzipp/gocyclo@v0.6.0 github.com/uudashr/gocognit@v1.3.0 && go mod tidy`. `tidy` vóór de imports zou de modules weer weghalen.
  - Parse elk bestand met `parser.ParseFile(fset, path, nil, 0)`, dus zonder comments.
  - Neem de cyclomatische score uit `gocyclo.AnalyzeASTFile` en de cognitieve uit `gocognit.ComplexityStats`.
  - Zet `Func` zoals de libraries hem geven: `Recv.Method` of `Func`.

- [ ] **Stap 5: Draai de tests en zie ze slagen.**
  `go test ./internal/complexity/` geeft PASS.

- [ ] **Stap 6: Commit.**
  `feat(complexity): Go-functies meten met gocyclo en gocognit (#384)`

### Taak 2: Node meten

**Files:**
- Create: `internal/complexity/node.go`, `internal/complexity/node_test.go`
- Create: `internal/complexity/testdata/node/eslint.json`, met echte uitvoer van eslint 10.16.0 en sonarjs 4.2.3 op `web/`, ingekort tot drie berichten plus één bericht van een andere regel
- Create: `internal/complexity/env.go`

**Interfaces:**
- Consumes: `Score`, `Axis` en `Lang` uit taak 1.
- Produces:
  - `type Env struct { Root string; Stdout, Stderr io.Writer; Exec func(dir string, argv []string, extraEnv []string) (stdout, stderr []byte, code int, err error); LookPath func(string) (string, error) }`. Defaults zoals `withDefaults` in `internal/importcheck`.
  - `type UncheckedError struct { Lang Lang; Axis Axis; Reason string }`. Een lege `Axis` betekent dat beide assen niet meetbaar zijn.
  - `func MeasureNode(dir string, env Env) ([]Score, []UncheckedError, error)`. `dir` is repo-relatief.
  - `func ParseESLint(root, dir string, data []byte) ([]Score, error)`: `root` is absoluut; eslint geeft een absolute `filePath`, die relatief aan `root` wordt gemaakt, ook bij een Node-root `.`

- [ ] **Stap 1: Schrijf de falende tests.**
  - `TestParseESLintRootDotAndSubdir`: met `dir` `.` en met `dir` `web` worden absolute paden onder `root` allebei `<relatief pad>`, slash-gescheiden.
  - `TestParseESLintReadsBothRules`: uit de fixture komen `Score{Func: "buildGraph", Axis: Cyclomatic, Score: 38}` en `Score{Func: "buildGraph", Axis: Cognitive, Score: 60}`. `File` is relatief aan de root (`web/src/lib/priorities/derive.ts`), en het bericht van de andere regel is genegeerd. Het patroon voor cyclomatisch is `has a complexity of (\d+)`, en voor cognitief `from (\d+) to the`. De functienaam komt uit `Function '([^']+)'`. sonarjs noemt geen naam; neem dan `<anonymous>@<line>`, tenzij hetzelfde bestand en dezelfde regel een cyclomatisch bericht met naam hebben.
  - `TestMeasureNodeWithoutNodeModules`: een project zonder `node_modules/eslint` geeft één `UncheckedError` zonder `Axis`, met `npm ci` in de reden.
  - `TestMeasureNodeWithoutPinnedPlugin`: een `package.json` zonder `eslint-plugin-sonarjs`, of met `^4.2.3`, geeft een `UncheckedError{Axis: Cognitive}`. De fake `Exec` ziet dan een argv zonder `--plugin` en zonder de sonarjs-regel, en de cyclomatische scores komen gewoon door.
  - `TestMeasureNodeArgv`: met een gepinde plugin is de argv precies de Node-regel uit Global Constraints, gedraaid in `<root>/<dir>`.

- [ ] **Stap 2: Draai de tests en zie ze falen.**
  `go test ./internal/complexity/ -run 'ESLint|MeasureNode'` geeft FAIL.

- [ ] **Stap 3: Implementeer.**
  - Eslint geeft exit 1 als hij bevindingen heeft. Exit 0 en 1 zijn dus allebei een geldige meting.
  - Exit 2, of JSON die niet te lezen is, geeft een `UncheckedError` met de eerste regel van stderr.

- [ ] **Stap 4: Draai de tests en zie ze slagen.**
  `go test ./internal/complexity/` geeft PASS.

- [ ] **Stap 5: Commit.**
  `feat(complexity): Node-functies meten met eslint en sonarjs (#384)`

### Taak 3: Baseline laden en schrijven

**Files:**
- Create: `internal/complexity/baseline.go`, `internal/complexity/baseline_test.go`

**Interfaces:**
- Produces:
  - `const BaselineFile = "complexity-baseline.toml"`
  - `type Counts struct { CyclomaticOver10, CognitiveOver15 int }`
  - `type Baseline struct { Sections map[Lang]Counts; Lines map[string]int }`. `Lines` mapt de sleutel `"go.cognitive_over_15"` op het regelnummer in het bestand.
  - `func LoadBaseline(root string) (Baseline, bool, error)`. `bool` is `false` als het bestand ontbreekt; dat is geen fout.
  - `func WriteBaseline(root string, b Baseline) error`. De secties staan in vaste volgorde (`go`, `node`), elk met de twee sleutels in vaste volgorde en een kop-comment die naar `lighthouse complexity tighten` verwijst.
  - `func CountOver(scores []Score, lang Lang) Counts`

- [ ] **Stap 1: Schrijf de falende tests.**
  - `TestLoadBaselineStrict`, een tabel met fouten die elk de naam van de fout noemen:
    - een onbekende sectie `[golang]`;
    - een onbekende sleutel `cognitive_over15`;
    - een ontbrekende sleutel in een sectie die er staat;
    - een negatieve waarde;
    - een waarde die geen integer is;
    - kapotte TOML.
  - `TestLoadBaselineMissingIsNotAnError`: geeft `ok == false` en `err == nil`.
  - `TestLoadBaselineRecordsLines`: `Lines["node.cyclomatic_over_10"]` is het regelnummer in een fixture-string.
  - `TestWriteBaselineRoundTrip`: schrijven en dan laden geeft dezelfde `Sections`, en schrijven is byte-stabiel.
  - `TestCountOverIsStrict`: scores 10, 11, 15 en 16 geven op cyclomatisch 2 boven 10, en op cognitief 1 boven 15.

- [ ] **Stap 2: Draai de tests en zie ze falen.**
  `go test ./internal/complexity/ -run 'Baseline|CountOver'` geeft FAIL.

- [ ] **Stap 3: Implementeer.**
  Gebruik de `toml.MetaData` van BurntSushi: `Undecoded()` vindt onbekende sleutels, `IsDefined` vindt ontbrekende. De regelnummers zoek je op met een simpele scan naar `^<key>\s*=` binnen de sectie.

- [ ] **Stap 4: Draai de tests en zie ze slagen.**
  `go test ./internal/complexity/` geeft PASS.

- [ ] **Stap 5: Commit.**
  `feat(complexity): strikte baseline complexity-baseline.toml (#384)`

### Taak 4: Oordelen: `Run`, `Show` en `Tighten`

**Files:**
- Create: `internal/complexity/run.go`, `internal/complexity/run_test.go`

**Interfaces:**
- Consumes: `MeasureGo`, `GoFiles`, `MeasureNode`, `LoadBaseline`, `WriteBaseline` en `CountOver`.
- Produces:
  - `type Options struct { Root string; Langs []Lang; Measure map[Lang]func(root string, env Env) ([]Score, []UncheckedError, error) }`. Bij een lege `Langs` gelden de talen uit het manifest. Bij een lege `Measure` gelden de echte metingen; tests vullen die met fakes.
  - `func Run(o Options, env Env) int`: de check. Exitcodes volgens Global Constraints.
  - `func Show(o Options, env Env) int`: toont de tellers per taal en as en de functies boven de harde grens. Exit 0, of 3 als het niet kan meten.
  - `func Tighten(o Options, env Env, init bool) int`

- [ ] **Stap 1: Schrijf de falende tests, met fake metingen.**
  - `TestRunHardLimitEqualIsGreen`: cyclomatisch 20 en cognitief 25 geven exit 0.
  - `TestRunHardLimitAbove`: cyclomatisch 21 geeft exit 1 en de regel `a.go:3: hard-cyclomatic F — cyclomatic 21 > 20`; cognitief 26 geeft `hard-cognitive`.
  - `TestRunHardLimitTruncates`: 25 functies boven de grens geven 20 regels plus `… and 5 more`.
  - `TestRunCounterRise`: baseline `go.cognitive_over_15 = 3` en een meting van 4 geven exit 1, met `complexity-baseline.toml:<regel>: counter-rise go.cognitive_over_15 — cognitive 4 > 3`.
  - `TestRunCounterDropHints`: een meting van 2 geeft exit 0, met een regel op stdout die `lighthouse complexity tighten` noemt.
  - `TestRunNoBaselineStillJudgesHardLimit`: zonder baseline geeft cognitief 26 exit 1. Zonder overschrijding is het exit 0, met de melding `no baseline for go: run lighthouse complexity tighten --init`.
  - `TestRunNoSectionForActiveLang`: hetzelfde gedrag als zonder baseline, maar per taal.
  - `TestRunBadBaselineIsUnchecked`: een typo in de baseline geeft exit 3 en `complexity: COULD NOT CHECK — …` op stderr.
  - `TestRunRedWinsOverUnchecked`: cyclomatisch 21 en tegelijk `UncheckedError{Axis: Cognitive}` geven exit 1. Stderr noemt dan ook de as die niet gemeten kon worden.
  - `TestRunUncheckedOnly`: alleen een `UncheckedError` geeft exit 3.
  - `TestRunLangsFromManifest`: een temp-repo met `.lighthouse/manifest.toml` met de packs `go`, `node` en `expo`, en een lege `Langs`, meet precies één keer Go en één keer Node. Een fake `Measure` telt de aanroepen per taal. Zonder manifest meet het niets en zegt het dat op stderr, met exit 0.
  - `TestShowListsHardWithoutJudging`: cognitief 26 geeft exit 0, met de functie en de tellers op stdout.
  - `TestShowUncheckedIsThree`: een `UncheckedError` geeft exit 3.
  - `TestTightenNeverRaises`: baseline 3 en meting 4 geven exit 1 en laten het bestand ongewijzigd. Baseline 3 en meting 2 schrijven 2.
  - `TestTightenInitAlwaysWrites`: zonder bestand schrijft `init` de meting weg, ook als er functies boven de harde grens staan. Exit 0.
  - `TestTightenWithoutInitNeedsBaseline`: zonder bestand en zonder `init` is het exit 3, met de hint `--init`.
  - `TestTightenRefusesWhenUnchecked`: met en zonder `init`, en voor zowel een volledig als een half niet-meetbare taal (`UncheckedError{Axis: Cognitive}`), is het exit 3 en blijft het bestand ongewijzigd of afwezig.

- [ ] **Stap 2: Draai de tests en zie ze falen.**
  `go test ./internal/complexity/ -run 'Run|Tighten'` geeft FAIL.

- [ ] **Stap 3: Implementeer.**
  - Bevindingen gaan naar stdout, in de vorm van Global Constraints. `COULD NOT CHECK`-regels gaan naar stderr, met het voorvoegsel `complexity: COULD NOT CHECK — `.
  - Go meet over `GoFiles` van `git ls-files`. Node meet elke Node-root uit `importcheck.Discover`.

- [ ] **Stap 4: Draai de tests en zie ze slagen.**
  `go test ./internal/complexity/` geeft PASS.

- [ ] **Stap 5: Commit.**
  `feat(complexity): harde grens, teller en tighten (#384)`

### Taak 5: CLI `lighthouse complexity`

**Files:**
- Create: `internal/cli/complexity.go`, `internal/cli/complexity_test.go`
- Modify: de plek waar `newImportsCommand()` geregistreerd wordt (zoek die met `grep -n newImportsCommand internal/cli/*.go`)

**Interfaces:**
- Consumes: `complexity.Run`, `complexity.Show` en `complexity.Tighten`.
- Produces:
  - `lighthouse complexity check [--lang go|node]...`
  - `lighthouse complexity show [--lang go|node]...`
  - `lighthouse complexity tighten [--lang go|node]... [--init]`
  - Een ontbrekend of onbekend subcommando, een onbekende `--lang`, een extra argument of een vlagfout geeft exit 3 met `complexity: COULD NOT CHECK — <reden>`, zoals `importsUnchecked`.
  - `var complexityTune func(o *complexity.Options, env *complexity.Env)` voor tests.

- [ ] **Stap 1: Schrijf de falende tests.**
  - `TestComplexityUnknownSubcommandIsUnchecked`: exit 3, met de naam van het subcommando in de melding.
  - `TestComplexityUnknownLangIsUnchecked`: exit 3.
  - `TestComplexityCheckPassesExitCode`: met een fake meting via `complexityTune` geven 0, 1 en 3 dezelfde exitcode.
  - `TestComplexityTightenInitFlag`: `--init` komt aan in `Tighten`.

- [ ] **Stap 2: Draai de tests en zie ze falen.**
  `go test ./internal/cli/ -run Complexity` geeft FAIL.

- [ ] **Stap 3: Implementeer.**
  Volg `internal/cli/imports.go`.

- [ ] **Stap 4: Draai de tests en zie ze slagen.**
  `go test ./internal/cli/` geeft PASS. Ook `go run ./cmd/lighthouse complexity show --lang go` draait in de worktree en toont tellers.

- [ ] **Stap 5: Commit.**
  `feat(cli): lighthouse complexity check, show en tighten (#384)`

### Taak 6: Docs en go-standard

**Files:**
- Create: `docs/complexity.md`, in het Nederlands. Inhoud:
  - de norm (tabel uit de spec);
  - de drie subcommando's met hun exitcodes;
  - het baselineformaat;
  - waarom `//nolint` en de ignore-directives niet werken;
  - de licentietoets van sonarjs (LGPL-3.0-only, devDependency, lighthouse levert niets uit en linkt niet);
  - de CI-stap voor een adopter (`lighthouse complexity check`);
  - hoe een adopter met schuld begint: `tighten --init`, en daarna de functies boven de harde grens oplossen.
- Modify: `pack/go/skills/go-standard/claude/SKILL.md` en `pack/go/skills/go-standard/agents/SKILL.md`, sectie *Reaching a complexity limit*. De zin "whether `gocyclo` or `gocognit` measure it depends on the project's `.golangci.yml`" wordt: de grens is 20/25, gemeten door `lighthouse complexity check`, en `//nolint` helpt niet. Zet in de KPI-tabel de rij `Complexity at the limit | lighthouse complexity check | rc 0`.
- Modify: de geïnstalleerde kopieën, via `go run ./cmd/lighthouse init --upgrade`.
- Create: `changelog.d/complexiteitsgrens.md` met `type: added`.

- [ ] **Stap 1: Schrijf de docs en pas de skill aan.**

- [ ] **Stap 2: Installeer en controleer.**
  `go run ./cmd/lighthouse init --upgrade` schrijft de skillkopieën. Daarna geeft `go run ./cmd/lighthouse init --upgrade </dev/null` als uitvoer `No changes.`, en `go test ./internal/packs/ ./internal/repopins/` is PASS. Draai ook de md-link-check op de nieuwe docs.

- [ ] **Stap 3: Commit.**
  `docs(complexity): norm, baseline en licentietoets (#384)`

### Taak 7: Lighthouse schoon en de baseline (wacht op de merge van #667 en #738)

**Files:**
- Modify: elke functie die `lighthouse complexity check` op dat moment nog boven de harde grens meldt
- Modify: `web/package.json`, `web/package-lock.json`
- Create: `complexity-baseline.toml`

- [ ] **Stap 1: Controleer dat de blockers gemerged zijn.**
  `lighthouse forge issue blockers 384` toont #667 en #738 als `closed`, met een gemergede PR. Anders stopt deze taak.

- [ ] **Stap 2: Werk de branch bij.**
  `git fetch origin main && git merge origin/main`. De branch staat op origin, dus mergen, niet rebasen.

- [ ] **Stap 3: Pin de plugin in `web/`.**
  `cd web && npm i -D -E eslint-plugin-sonarjs@4.2.3`

- [ ] **Stap 4: Meet opnieuw.**
  `go run ./cmd/lighthouse complexity check`. Noteer elke `hard-*`-regel; `counter-rise` kan hier nog niet, want er is geen baseline.

- [ ] **Stap 5: Los elke gemelde functie op.**
  Volg de go-standard-sectie *Reaching a complexity limit*: maak de functie dieper in plaats van hem op te knippen. Het gedrag blijft gelijk en geen test wordt afgezwakt. Elke Go-functie krijgt een commit `refactor(<pkg>): <func> onder de complexiteitsgrens (#384)`, en `web/` krijgt er één.

- [ ] **Stap 6: Controleer dat alles schoon is.**
  `go run ./cmd/lighthouse complexity check` geeft exit 0, zonder `hard-*`-regel. Ook `go test ./...`, en in `web/` `npm test` en `npm run lint`, zijn groen.

- [ ] **Stap 7: Leg de baseline vast.**
  `go run ./cmd/lighthouse complexity tighten --init`. Daarna geeft `go run ./cmd/lighthouse complexity check` exit 0.

- [ ] **Stap 8: Commit.**
  `chore(complexity): nulmeting van lighthouse in complexity-baseline.toml (#384)`, met de pin in `web/` erbij.

### Taak 8: Hooks, canary's en CI

**Files:**
- Create: `pack/go/hooks/go-complexity-gate.sh` en `pack/node/hooks/node-complexity-gate.sh`
- Modify: `pack/go/hooks/hooks.json` en `pack/node/hooks/hooks.json`. Voeg een Stop-hook toe met timeout 120.
- Modify: `pack/go/levels.toml`. Voeg `go-complexity-gate = "off"` toe onder `[light.components]`.
- Modify: `pack/node/levels.toml`. Voeg een `[light.components]` toe met `node-complexity-gate = "off"`.
- Modify: `pack/SOURCES.toml`. Voeg twee `[[file]]`-regels toe met `new = true`.
- Modify: `internal/packs/core_test.go`, de lijsten van go en node. Voeg de geïnstalleerde `.claude/hooks/lighthouse/*-complexity-gate.sh` toe, en zet het aantal `hooks` van go op 4.
- Modify: `internal/packs/nodepack_test.go`, als die het aantal hooks pint.
- Modify: `internal/hookcheck/smoke_test.go`. Voeg aan `toolOf` toe: `"node-complexity-gate.sh": {"node"}`.
- Create: `internal/complexity/canary_test.go`, met `//go:build canary`.
- Create: `internal/complexity/testdata/go-complexity-gate/{hard-cyclomatic,hard-cognitive,counter-rise}/` en `internal/complexity/testdata/node-complexity-gate/{hard-cyclomatic,hard-cognitive,counter-rise}/`. Elke map bevat een mini-repo en een `canary.json` (`hook`, `touch`, `exit`, `id`).
- Modify: `.github/workflows/ci.yml`:
  - In de job `go`, na `go build`: de stap `go run ./cmd/lighthouse complexity check --lang go`.
  - In de job `web`: `actions/setup-go`, met dezelfde gepinde SHA als de job `go` en `go-version-file: go.mod`. Na `npm ci` volgt een stap met `working-directory: .` die `go run ./cmd/lighthouse complexity check --lang node` draait.
  - In de job `canary`: `go test -race -tags canary ./internal/complexity/`.
- Modify: de geïnstalleerde kopieën, via `go run ./cmd/lighthouse init --upgrade`.

**Interfaces:**
- Consumes: de CLI uit taak 5 en de bevindingsregel uit Global Constraints.
- Produces: twee hooks. Elk heeft `BLOCKING_RULES="hard-cyclomatic,hard-cognitive,counter-rise"` op één regel.

- [ ] **Stap 1: Schrijf de canary's.**
  Volg het patroon van `internal/importcheck/canary_test.go`. Neem `TestComplexityCanaryBijection` over, voor een fixture per ID en geen andere, en `TestComplexityCanaryPerRule`, voor exit 2 en een bevindingsregel met de ID op stderr.
  - De Go-fixtures hebben `go.mod` plus een bestand met de overschrijding.
  - De `counter-rise`-fixtures hebben een baseline die één lager staat dan de meting.
  - De Node-fixtures hebben een `package.json` met eslint 10.16.0 en `eslint-plugin-sonarjs` 4.2.3, beide exact gepind, plus een `eslint.config.js` die `.ts` en `.tsx` parst met de parser die de fixture pint. `runCanary` draait in de temp-repo `npm ci`; de job `canary` heeft netwerk.
  - De `hard-cognitive`-fixture van Node is een `.tsx`-component. Die dekt Expo.

- [ ] **Stap 2: Draai de canary's en zie ze falen.**
  `go test -tags canary ./internal/complexity/` geeft FAIL (de hooks ontbreken).

- [ ] **Stap 3: Schrijf de twee hooks.**
  - Kopieer `go-imports-gate.sh` en `node-imports-gate.sh`, met dezelfde blokken: tools, payload, `stop_hook_active`, het usage-alarm, `turn-roots --match` en `check_root`.
  - Er komt geen opt-out-sleutel en geen `--files`: een geraakte checkout wordt helemaal gemeten (spec §4).
  - De patronen zijn voor go `'*.go' go.mod`, en voor node `'*.js' '*.jsx' '*.ts' '*.tsx' '*.mjs' '*.cjs' package.json 'eslint.config.*'`.
  - Op rood, dat is exit 1 met een bevindingsregel, schrijft de hook naar stderr: `Reduce the function: deepen it (see the go-standard skill), do not add //nolint or eslint-disable — they have no effect.` Daarna exit 2.

- [ ] **Stap 4: Registreer de hooks.**
  Vul `hooks.json`, `levels.toml` en `SOURCES.toml` aan, en de packtests en `toolOf`.

- [ ] **Stap 5: Installeer en draai alles.**
  - `go run ./cmd/lighthouse init --upgrade` schrijft de hooks in `.claude/hooks/lighthouse/`.
  - Daarna moeten groen zijn:
    - `go test -tags canary ./internal/complexity/`
    - `go test ./internal/packs/ ./internal/hookcheck/ ./internal/repopins/ ./internal/canary/`
    - `go run ./cmd/lighthouse init --upgrade </dev/null`, met als uitvoer `No changes.`
    - `go run ./cmd/lighthouse complexity check`, met exit 0

- [ ] **Stap 6: Commit, in drie atomaire commits.**
  1. `feat(pack/go): go-complexity-gate als Stop-hook (#384)`
  2. `feat(pack/node): node-complexity-gate als Stop-hook (#384)`
  3. `ci: complexiteitsgrens in de jobs go, web en canary (#384)`

  Elk heeft zijn tests en de geïnstalleerde kopie erbij.

- [ ] **Stap 7: Maak de PR.**
  Gebruik `/lighthouse-write-pr` met `Closes #384` en een Evidence-tabel per AC. Maak ook twee vervolgissues met `/lighthouse-write-issue`: een voor automatisch `tighten`, en een voor een workflow-template bij adopters.
