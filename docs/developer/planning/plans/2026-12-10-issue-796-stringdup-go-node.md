# String-duplicatie als ratel-as voor Go, Node en Expo — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** `lighthouse complexity` krijgt per taal de teller `repeated_strings` (Go met `go/ast`, Node/Expo met een eigen ESLint-regel), die niet mag stijgen.

**Architectuur:** Een duplicatiebevinding is een `Score` met as `RepeatedStrings`: één per (bestand, waarde) met ≥ 3 voorkomens, `Score` = aantal. Zo erven `CountOver`, `check`, `show`, `tighten`, de hooks en CI de as zonder nieuwe datastroom. Go telt in dezelfde parse als gocyclo/gocognit. Node draait één eslint-run per root via een meegeleverd runner-script (`go:embed`) dat de Node-API van eslint aanroept, met de oude CLI-run als terugval.

**Tech Stack:** Go (stdlib `go/ast`, `embed`), Node ≥ de versie in `web/.nvmrc`, eslint (flat config én eslintrc), `go test` met build-tag `canary`.

**Spec:** [`../specs/2026-12-10-issue-796-stringdup-go-node-design.md`](../specs/2026-12-10-issue-796-stringdup-go-node-design.md)

## Global Constraints

- Geen nieuwe dependency in `go.mod`; alleen stdlib voor de Go-meting.
- Code, meldingen, commentaar en alles onder `pack/**` in het Engels; changelog en docs onder `docs/` in het Nederlands (`code_language = "en"`, `language = "nl"`).
- Getelde posities en uitzonderingen exact zoals spec §5.1. Drempel: ≥ 3 voorkomens per waarde per bestand; alle voorkomens tellen dan mee. `""` telt nooit.
- Baselinesleutel `repeated_strings` (int ≥ 0, eigen regel) in `[go]`/`[node]`, optioneel. Onbekende sleutel blijft een fout.
- Hint bij een ontbrekende sleutel, letterlijk: `no baseline for <lang>.repeated_strings: run lighthouse init --upgrade, then lighthouse complexity tighten`.
- Nooit stil groen: wat niet meet, is `COULD NOT CHECK` (exit 3), per as waar dat kan.
- Go parst zonder `parser.ParseComments`; Node draait met `allowInlineConfig: false`.
- Elke commit: `[test_gate] command` en `lighthouse imports check`; Conventional Commits; nooit `--no-verify`.
- Een wijziging onder `pack/` of wat `init` schrijft: dogfood-init uit `AGENTS.md`, geïnstalleerde kopie mee committen.

## Review Focus

1. Go: haakjes rond een literal (`("open") == s`) en `case "a", "b":` met meerdere waarden — tellen elk (Taak 3).
2. Go: `"a"` en `` `a` `` in hetzelfde bestand zijn één waarde; een raw string met een newline crasht niet (Taak 3).
3. JS/TS: een object-spread `{ ...o, "k": 1 }` en een shorthand `{ open }` crashen niet; alleen `"k"` telt (Taak 5).
4. Een adopter-config die `sonarjs` zelf al als plugin registreert: de runner laadt dezelfde module (via `createRequire` uit de root), dus geen "Cannot redefine plugin" (Taak 4 test met nep-exec op argv; Taak 5 echte fixture).
5. Een baseline met alleen `[go]` zonder `repeated_strings` en `--require-tight`: groen met hint, niet rood (Taak 2).

---

### Task 1: Spike — de runner laadt de regel in flat config én eslintrc

Doel: bewijzen dat spec §5.3 werkt vóór er productcode komt. Faalt een weg, stop en meld het de gebruiker (spec §5.3, *Spike eerst*).

**Files:**
- Create: `internal/complexity/testdata/node-repeated/flat-ts/{package.json,package-lock.json,eslint.config.js,src/a.ts,src/b.js}`
- Create: `internal/complexity/testdata/node-repeated/eslintrc-js/{package.json,package-lock.json,.eslintrc.json,src/a.js}`
- Spike-script (weggooi): in de scratchpad, niet in de repo.

**Interfaces:**
- Produces: twee fixtures met exact gepinde devDependencies en een lockfile. `flat-ts`: `eslint` `10.16.0`, `@typescript-eslint/parser` `8.74.0`, `typescript` `6.0.3`, `eslint-plugin-sonarjs` `4.2.3` (dezelfde pins als `testdata/node-complexity-gate/*`), en `eslint.config.js` registreert `sonarjs` zelf (Review Focus 4). `eslintrc-js`: `eslint` `8.57.1` en een `eslint-plugin-sonarjs`-versie waarvan de peer-range eslint 8 dekt (kies in de spike, exact pinnen).
- Produces: de minimale eslint-versie per weg (spec §7), als zin voor `docs/complexity.md` in Taak 6.

- [ ] **Step 1:** Maak beide fixtures; `npm install --ignore-scripts` per fixture voor de lockfile; `node_modules` niet committen.
- [ ] **Step 2:** Schrijf in de scratchpad een runner-schets: `createRequire(<root>/package.json)` → `import(pathToFileURL(require.resolve('eslint')).href)` (een kaal Windows-pad faalt met `ERR_UNSUPPORTED_ESM_URL_SCHEME`; dit geldt voor elke import van een opgelost pad); met `loadESLint` (eslint ≥ 8.57) de klasse die de CLI ook zou kiezen, anders `ESLint`; flat (`ESLintClass.configType === 'flat'`): `overrideConfig: [{ plugins: { lighthouse, sonarjs }, rules }]`; eslintrc: optie `plugins: { lighthouse, sonarjs }` en `overrideConfig: { plugins: ['lighthouse','sonarjs'], rules }`. Een dummyregel die elk `Literal` meldt.
- [ ] **Step 3:** Draai de schets in beide fixtures. Verwacht: JSON met meldingen van `lighthouse/<dummy>`, `complexity` en `sonarjs/cognitive-complexity`; in `flat-ts` ook voor `src/a.ts`; geen "Cannot redefine plugin".
- [ ] **Step 4:** Leg de uitkomst en de minimale versies vast in de commitboodschap. Commit de fixtures.

```bash
git add internal/complexity/testdata/node-repeated
git commit -m "test(complexity): fixtures voor de eslint-runner, flat en eslintrc (#796)"
```

### Task 2: De as `RepeatedStrings` in baseline en ratel

**Files:**
- Modify: `internal/complexity/complexity.go` (as), `baseline.go` (sleutel, loader, writer, `CountOver`), `run.go` (`counterAxes`, `counterKey`, `get`/`set`, `hardScores`, `counterRises`, `counterHints`, `Show`, `lowerBaseline`, `reportUnchecked`)
- Test: `internal/complexity/baseline_test.go`, `internal/complexity/run_test.go`

**Interfaces:**
- Produces: `const RepeatedStrings Axis = "repeated-strings"`; `keyRepeated = "repeated_strings"`.
- Produces: `Counts{CyclomaticOver10, CognitiveOver15, RepeatedStrings int; HasRepeatedStrings bool}`; `set(RepeatedStrings, n)` zet ook `HasRepeatedStrings = true`.
- Produces, de vorm van een duplicatiebevinding (Taak 3 en 4 leveren hem): `Score{Lang, File, Line: eerste voorkomen, Func: strconv.Quote(waarde), Axis: RepeatedStrings, Score: aantal ≥ 3}`.
- `CountOver` telt voor `RepeatedStrings` de som van `Score`, niet het aantal bevindingen, en `CountOver` zet `HasRepeatedStrings = true` onvoorwaardelijk (ook zonder bevindingen; veilig, want `initBaseline` draait alleen als niets unchecked is); zo schrijft `initBaseline` (`run.go`, `sections[l] = CountOver(...)`) de sleutel ook bij `tighten --init`.

- [ ] **Step 1: Schrijf de falende tests**
  - `TestLoadBaselineRepeatedStringsOptional`: `[go]` met twee sleutels laadt, `HasRepeatedStrings == false`; met `repeated_strings = 7` → `7`, `true`, en `Lines["go.repeated_strings"]` ≠ 0; `repeated_strings = -1` → fout `go.repeated_strings is negative`; `repeated_strings = "x"` → `is not an integer`.
  - `TestTightenInitWritesRepeatedStrings`: `tighten --init` schrijft `repeated_strings = <n>` als derde regel van de sectie; vastgepind met twee gevallen, bevindingen (`<n>` = som) én nul bevindingen (`repeated_strings = 0` staat er toch).
  - `TestLoadBaselineRepeatedStringsOptional` dekt ook het inline-table-geval zonder eigen regel voor `repeated_strings` (spec §5.6); breid `requireLines` uit zodat de sleutel een eigen regel eist wanneer hij aanwezig is.
  - `TestWriteBaselineRepeatedStrings`: round-trip byte-stabiel; de sleutel staat als derde regel van de sectie; zonder `Has…` geen regel.
  - `TestCountOverSumsRepeatedStrings`: twee bevindingen met `Score` 3 en 5 → `RepeatedStrings == 8`.
  - `TestRunRepeatedStringsRise`: baseline `repeated_strings = 7`, meting 8 → exit 1; stdout heeft `complexity-baseline.toml:<n>: counter-rise go.repeated_strings — repeated-strings 8 > 7`, en daarna per bevinding `<file>:<line>: repeated-strings <quoted> — <n> occurrences`, gesorteerd op bestand en regel, hoogstens `maxHard` en dan `… and <k> more`.
  - `TestRunRepeatedStringsMissingKeyHints`: sectie zonder sleutel → exit 0 en de hint uit Global Constraints; ook met `RequireTight` exit 0 (Review Focus 5).
  - `TestRunRepeatedStringsNeverHard`: een bevinding met `Score` 1000 geeft geen `hard-`-regel.
  - `TestShowRepeatedStrings`: `go repeated_strings = 8 (baseline 7)`; zonder sleutel `go repeated_strings = 8 (no baseline)` plus de hint uit Global Constraints (spec §5.4: `show` zegt hem ook).
  - `TestTightenWritesMissingRepeatedKey`: sleutel ontbreekt → geschreven met de meting, stdout `go.repeated_strings set to 8`; bestaande `7` en meting 8 → exit 1, niets geschreven.
  - `TestTightenRepeatedUncheckedLeavesFile`: `UncheckedError{Lang: LangGo, Axis: RepeatedStrings}` → exit 3, bestand ongewijzigd.
- [ ] **Step 2:** `go test ./internal/complexity/` → FAIL op de nieuwe tests.
- [ ] **Step 3:** Implementeer. `hardScores` neemt alleen `Cyclomatic` en `Cognitive`. `counterRises` en `--require-tight` slaan een as zonder baselinewaarde over (`!HasRepeatedStrings`). `reportUnchecked` zegt `all axes` in plaats van `both axes` bij `Axis == ""`. `lowerBaseline` schrijft een ontbrekende sleutel, verlaagt de rest, nooit omhoog.
- [ ] **Step 4:** `go test ./...` → PASS. Pas bestaande verwachtingen met `both axes` aan, en alles wat het baselineformaat vastlegt (`internal/cli/complexity_test.go`, `internal/dispatch/testdata/decide/*.json`, `internal/packcontract`, `internal/repopins`).
- [ ] **Step 5:** Commit: `feat(complexity): as repeated_strings in baseline en ratel (#796)`.

### Task 3: Go-meting

**Files:**
- Create: `internal/complexity/repeated_go.go`
- Modify: `internal/complexity/golang.go` (`MeasureGo` roept de nieuwe functie aan op dezelfde `*ast.File`)
- Test: `internal/complexity/repeated_go_test.go`

**Interfaces:**
- Consumes: de bevindingvorm uit Taak 2.
- Produces: `func goRepeatedStrings(rel string, fset *token.FileSet, file *ast.File) []Score`.

- [ ] **Step 1: Schrijf de falende tests.** Hulpfunctie: schrijf één bron naar een tempmap, `MeasureGo`, filter `Axis == RepeatedStrings`.
  - `TestGoRepeatedCountsPositions`: per positie (`==`, `!=`, map-literal-sleutel, ook in `[]map[string]int{{"a": 1}}`, index, `case`) drie voorkomens van `"open"` → één bevinding, `Score` 3, `Func` `"\"open\""`, `Line` = eerste.
  - `TestGoRepeatedIgnoresOtherPositions`: `""`, aanroepargument, toewijzing, return, struct tag, import → geen bevinding.
  - `TestGoRepeatedTwoIsNotEnough`: twee voorkomens → geen bevinding.
  - `TestGoRepeatedRawAndInterpretedAreOne`: `"a"`, `` `a` ``, `"a"` → `Score` 3 (Review Focus 2).
  - `TestGoRepeatedParensAndMultiCase`: `("x") == s`, `case "x", "y":` en `s != "x"` → `"x"` 3 (Review Focus 1).
  - `TestGoRepeatedIgnoresNolint`: `//nolint` boven elke regel verandert niets.
  - `TestGoRepeatedSkipsGenerated`: kop `// Code generated … DO NOT EDIT.` → geen bevinding.
- [ ] **Step 2:** `go test ./internal/complexity/ -run TestGoRepeated` → FAIL.
- [ ] **Step 3:** Implementeer met `ast.Inspect`; houd de ouder bij om de posities te herkennen; `ast.Unparen` voor haakjes; waarde via `strconv.Unquote`. Een `CaseClause` alleen binnen `*ast.SwitchStmt`, niet `*ast.TypeSwitchStmt`.
- [ ] **Step 4:** `go test ./internal/complexity/` → PASS.
- [ ] **Step 5:** Commit: `feat(complexity): Go-meting voor repeated_strings met go/ast (#796)`.

### Task 4: Node-runner en -regel, gelezen met nep-exec

**Files:**
- Create: `internal/complexity/eslint/runner.mjs`, `internal/complexity/eslint/repeated-strings.mjs`
- Modify: `internal/complexity/node.go` (embed, runner-run, terugval, parse), `pack/node/requires.toml`
- Test: `internal/complexity/node_test.go`

**Interfaces:**
- Consumes: de bevindingvorm uit Taak 2; de laadweg uit Taak 1.
- Produces: regel-ID `lighthouse/repeated-strings`; bericht exact `<JSON-gequote waarde> occurs <n> times`, gemeld op het eerste voorkomen, één per waarde met ≥ 3 per bestand.
- Produces: runner-aanroep `node <tmp>/runner.mjs [--cognitive]` in de Node-root, JSON op stdout in het formaat van `eslintFile`; exit `3` met een regel op stderr = deze eslint is te oud voor de runner (minimale versie uit Taak 1).
- `pack/node/requires.toml`: `node` krijgt `lighthouse complexity check`; `npx` houdt alleen `lighthouse imports check` als de terugval geen `npx` meer nodig heeft, anders beide.

- [ ] **Step 1: Schrijf de falende tests** (nep-`Env.Exec`):
  - `TestMeasureNodeRunnerArgv`: argv is `node`, een pad dat eindigt op `runner.mjs`, en `--cognitive` alleen als sonarjs exact gepind is; het script bestaat tijdens de run.
  - `TestParseESLintRepeatedStrings`: een melding `"open" occurs 5 times` van `lighthouse/repeated-strings` → `Score{Axis: RepeatedStrings, Func: "\"open\"", Score: 5}`; een bericht dat het patroon niet volgt → `UncheckedError` voor die as, geen nul.
  - `TestMeasureNodeRunnerTooOldFallsBack`: runner exit 3 → tweede aanroep is de bestaande CLI-argv (`TestMeasureNodeArgv`), en `UncheckedError{Axis: RepeatedStrings}` met de stderr-regel als reden.
  - `TestMeasureNodeRunnerFailureIsUnchecked`: runner exit 2 of onleesbare JSON → `UncheckedError` voor de hele root.
  - `TestMeasureNodeNodeMissing`: `node` niet op PATH → `COULD NOT CHECK` met `node is not on PATH, needed for the Node root <root>; install Node.js`.
- [ ] **Step 2:** `go test ./internal/complexity/ -run 'Node|ESLint'` → FAIL.
- [ ] **Step 3:** Implementeer. De regel volgt spec §5.1 (JS/TS-tabel en *Wat niet telt*); `TemplateLiteral` zonder expressies telt als string. De runner importeert `eslint` en `eslint-plugin-sonarjs` via `createRequire(<root>/package.json)` en `import(pathToFileURL(require.resolve(...)).href)` (Windows-veilig, ook al draait de canary alleen op Linux; zet daar een regel commentaar bij), zodat dezelfde module-instantie wordt gebruikt als in de config van de adopter (Review Focus 4). Schrijf beide `.mjs` naar `os.MkdirTemp` en ruim op.
- [ ] **Step 4:** `go test ./internal/complexity/ ./internal/packs/` → PASS.
- [ ] **Step 5:** Commit: `feat(complexity): Node-meting voor repeated_strings via eigen eslint-regel (#796)`.

### Task 5: Echte eslint en echte hooks (build-tag `canary`)

**Files:**
- Create: `internal/complexity/repeated_canary_test.go` (`//go:build canary`)
- Modify: `internal/complexity/canary_test.go` (alleen een gedeelde helper als dat nodig is), `internal/complexity/hook_test.go` (`TestGateFindingBlocksWithHint`, regel 116-118: de oude adviesregel), `pack/go/hooks/go-complexity-gate.sh` en `pack/node/hooks/node-complexity-gate.sh` (alleen de adviesregel)

**Interfaces:**
- Consumes: fixtures uit Taak 1; `fixtureRepo`, `runHook`, `writeFile` uit `canary_test.go`.

- [ ] **Step 1: Schrijf de tests**
  - `TestNodeRepeatedRealESLint` per fixture (`flat-ts`, `eslintrc-js`), na `npm ci`: elke positie uit spec §5.1 telt drie keer; niet tellen: `""`, aanroepargument, identifier-sleutel, `row.status`, `type S = "open" | "closed"` (alleen in `flat-ts`), object-spread en shorthand (Review Focus 3); `// eslint-disable` verandert niets.
  - `TestComplexityCanaryRepeatedStringsRise` per hook (`go`, `node`), naar het patroon van `TestComplexityCanaryNoBaselineHint`: baseline met `repeated_strings = 0`, een bestand met drie keer `"open"` → exit 2 en precies één `counter-rise`-regel op stderr. Geen nieuwe fixture-map: `TestComplexityCanaryBijection` eist één map per ID. De node-variant kopieert `package.json`, `package-lock.json` en `eslint.config.js` uit `testdata/node-repeated/flat-ts` (`fixtureRepo` draait `npm ci`).
- [ ] **Step 2:** Werk `TestGateFindingBlocksWithHint` in `hook_test.go` bij naar de nieuwe adviesregel; `go test -race -tags canary ./internal/complexity/ -run 'Repeated|GateFindingBlocksWithHint'` → FAIL (de adviesregel en eventuele gaten uit Taak 4).
- [ ] **Step 3:** Pas in beide hooks de adviesregel aan zodat hij ook een herhaalde literal dekt (vervang hem door een constante), zonder `BLOCKING_RULES` te wijzigen.
- [ ] **Step 4:** `go test -race -tags canary ./internal/complexity/` → PASS. CI hoeft niet te veranderen: de job `canary` draait dit pakket al met setup-node.
- [ ] **Step 5:** Commit: `test(complexity): repeated_strings met echte eslint en hooks (#796)`.

### Task 6: Documentatie, dogfood en changelog

**Files:**
- Modify: `docs/complexity.md`, `pack/go/skills/go-standard/{claude,agents}/SKILL.md` (alleen waar de tellers staan), `pack/node/instructions/*` (idem, als zij de tellers noemen)
- Modify: `complexity-baseline.toml`
- Create: `changelog.d/issue-796-stringdup-go-node.md`
- Modify: geïnstalleerde kopieën die de dogfood-init schrijft

- [ ] **Step 1:** `docs/complexity.md`: de as en wat telt (spec §5.1), de overgang en de hint (spec §5.4), Expo via Node (spec §5.3), gereedschap/licentie/pin per pack met de reden en de minimale eslint-versies uit Taak 1 (spec §5.5). Relatieve links.
- [ ] **Step 2:** `(cd web && npm ci)` (de worktree heeft geen `web/node_modules`; zonder is de Node-as unchecked en schrijft tighten niets), daarna `go run ./cmd/lighthouse complexity tighten` in de worktree → `go.repeated_strings set to <n>` en `node.repeated_strings set to <n>`; daarna `go run ./cmd/lighthouse complexity check` → exit 0.
- [ ] **Step 3:** Changelog-fragment, `type: added`, tekst uit spec §5.6.
- [ ] **Step 4:** `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null`; commit wat hij schrijft; tweede run → `No changes.`.
- [ ] **Step 5:** `[test_gate] command` en `lighthouse imports check` → groen.
- [ ] **Step 6:** Commit: `docs(complexity): repeated_strings voor Go en Node, baseline van lighthouse (#796)`.
