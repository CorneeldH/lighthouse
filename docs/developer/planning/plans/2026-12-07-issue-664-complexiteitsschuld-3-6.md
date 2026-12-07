# Complexiteitsschuld 3/6 (internal/codelang, review, forge e.a.) — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** Het meetcommando van #664 (gocyclo > 20, gocognit > 25) geeft nul bevindingen voor de elf packages van dit deel, zonder gedragswijziging.

**Architectuur:** Pure refactor: elke te complexe functie wordt gesplitst in kleine, benoemde helpers in hetzelfde package en hetzelfde bestand (of een bestaand zusterbestand). Een te complexe test wordt gesplitst in `t.Helper()`-helpers en `t.Run`-subtests met dezelfde assertions. Geen nieuwe API, geen exportwijziging, geen configwijziging.

**Tech stack:** Go, golangci-lint v2.15.0 (`gocyclo`, `gocognit`).

**Spec:** geen aparte spec; het issue (#664) en de meting leggen de HOW vast.

## Meting (nulmeting op deze branch)

De nulmeting geeft **51** bevindingen, tien meer dan de 41 in het issue (de tabel van het issue is van eerder op `main`). De AC is "nul bevindingen", dus alle 51 vallen onder dit plan. De tien extra staan hieronder met `+`.

Meetcommando (config staat nog niet in de repo; maak hem in de scratchpad, nooit in de repo):

```bash
cat > "$SCRATCH/complexity.yml" <<'YML'
version: "2"
run:
  build-tags: [e2e, canary]
linters:
  default: none
  enable: [gocyclo, gocognit]
  settings:
    gocyclo: {min-complexity: 20}
    gocognit: {min-complexity: 25}
issues:
  max-issues-per-linter: 0
  max-same-issues: 0
YML
golangci-lint run -c "$SCRATCH/complexity.yml" ./internal/codelang ./internal/evidence ./internal/forge ./internal/forge/forgesuite ./internal/park ./internal/postartefact ./internal/prbody ./internal/review ./internal/review/compare ./internal/roborev ./internal/triage
```

## Globale randvoorwaarden

- Gedrag ongewijzigd. Geen test afgezwakt, overgeslagen of verwijderd; een gesplitste test houdt elke assertion en elk geval.
- Geen `//nolint`, geen build-tag, geen wijziging in `.golangci.yml`, geen config in de repo om een functie buiten de meting te houden.
- Alleen de elf packages raken. Een nieuwe helper staat in hetzelfde package; grep eerst of de naam vrij is (`grep -rn 'func <naam>' internal/<pkg>`), want testhelpers worden over bestanden gedeeld.
- Geëxporteerde signaturen blijven gelijk, ook `forgesuite.pagination(t *testing.T, f Fixture)`: andere packages roepen de suite aan.
- Een score gelijk aan de grens is groen; mik op ≤ 15 per helper, zodat een kleine latere wijziging niet meteen weer rood is.
- Bestanden met build-tags (`e2e`, `canary`, `windows`) alleen gecompileerd met de tags: verifieer met `go vet -tags e2e,canary ./internal/<pkg>/...`.
- Volgorde van evaluatie, foutberichten en bijeffecten blijven identiek. Splits op een natuurlijke naad (een `case`-tak, een lus-lichaam, een validatieblok), niet op een herordening.
- Artefacten (commitberichten, changelog-fragment) in het Nederlands. Atomaire commits: één per task, `refactor(<pkg>): …`.
- Voor elke commit: `[test_gate] command` (`lighthouse gate go -- go test -race`) en `lighthouse imports check`. Nooit `--no-verify`.
- Dogfood: een refactor onder `internal/` die niet verandert wat `init` schrijft, vraagt geen `init --upgrade`; controleer dat aan het eind met `go run ./cmd/lighthouse init --upgrade` (moet `No changes.` geven).
- Per PR een fragment in `changelog.d/` (laatste task).

## Review Focus

- Een gesplitste lus verliest een `continue`/`break`/vroege `return`: een helper die een bool of fout teruggeeft moet de aanroeper laten stoppen waar het origineel stopte.
- Een helper deelt een veranderlijke variabele (teller, buffer, cursor) met de aanroeper en verliest een update bij waarde-in-plaats-van-pointer.
- Een test die in subtests wordt gesplitst deelt state tussen subtests (fixture, `t.Setenv`, `t.TempDir`) en verandert zo de volgorde-afhankelijkheid.
- `defer` of `t.Cleanup` verhuist naar een helper en draait te vroeg.
- Een splitsing in een tagged bestand (`windows`, `e2e`, `canary`) compileert niet onder de standaard-build en blijft zo onopgemerkt.

Elke task pint dit met de bestaande tests plus, per functie zonder dekking, een karakteriseringstest die vóór de refactor groen is (zie Taakpatroon).

## Taakpatroon (geldt voor elke task)

Per functie `F` in de task:

- [ ] **A. Dekking:** `go test -race -coverprofile=/tmp/c.out ./internal/<pkg>/... && go tool cover -func=/tmp/c.out | grep '<F>'` (scratchpad). Voor een functie in een `_test.go`-bestand: noteer vooraf het aantal `=== RUN`-regels (`go test -v -run '^<F>$' ./internal/<pkg>/... | grep -c '=== RUN'`) en het aantal assert-aanroepen; na de splitsing mogen beide niet dalen. Dekt de test een tak van `F` niet, schrijf eerst een karakteriseringstest in het bestaande testbestand die het huidige gedrag van die tak vastlegt en nu al groen is. Classificatie vooraf: "deze test faalt als de splitsing de tak verandert".
- [ ] **B. Splits:** haal de zwaarste geneste blokken uit `F` naar benoemde helpers (`<F><Onderdeel>`), zonder signatuurwijziging van `F`. Herhaal tot `F` onder de grens zit.
- [ ] **C. Verifieer:** `go test -race ./internal/<pkg>/...` groen; `go vet -tags e2e,canary ./internal/<pkg>/...` (voor `internal/codelang` ook `GOOS=windows go vet ./internal/codelang/...`, vanwege `hook_windows_test.go`); het meetcommando voor het package meldt `F` niet meer en geen nieuwe bevinding.
- [ ] **D. Mutatiecheck** (alleen bij een nieuwe karakteriseringstest): breek tijdelijk de gesplitste tak, zie de test falen, herstel.

Na alle functies van de task: `lighthouse imports check`, `golangci-lint run ./...` (bestaande `.golangci.yml`) op nul, commit `refactor(<pkg>): <functies> onder de complexiteitsgrens (#664)`.

## Taken

Volgorde: klein naar groot, zodat het patroon in de eerste tasks vaststaat. De packages zijn onderling onafhankelijk; de volgorde is vrij.

### Task 1: internal/park en internal/prbody

**Files:** Modify `internal/park/pause.go` (`Until`, cog 26); `internal/prbody/form.go` (`CheckBody`, cog 27). Test: bestaande tests in beide packages.

**Interfaces:** Consumes: niets. Produces: ongewijzigde `Until` en `CheckBody` (zelfde signatuur).

- [ ] Taakpatroon A–D voor `Until` en `CheckBody`.
- [ ] Commit.

### Task 2: internal/triage en internal/postartefact

**Files:** Modify `internal/triage/outcome_test.go` (`TestCommentShape`, cog 36), `internal/triage/outcome.go` (+`Choose`, cyc 21), `internal/triage/judgment.go` (+`checkRoute`, cyc 24), `internal/postartefact/postartefact_test.go` (`TestPostArtefactPushDecisionPerForge`, cog 35).

**Interfaces:** Produces: ongewijzigde `Choose(f Facts, devs []Deviation, g0 *Gate0, j *Judgment, l repoconfig.Labels, t Target) Outcome` en `checkRoute(j *Judgment, raw rawJudgment, f Facts, c Context) error`.

- [ ] Taakpatroon A–D. De twee tests: tabel-gedreven subtests met dezelfde cases en assertions; de loop-body wordt een `t.Helper()`-helper.
- [ ] Commit.

### Task 3: internal/roborev

**Files:** Modify `internal/roborev/classify.go` (`Classify`, cog 26), `internal/roborev/record.go` (`validate` cog 26, `Record` cog 34), `internal/roborev/gate.go` (+`gate`, cyc 23).

**Interfaces:** Produces: ongewijzigde signaturen, o.a. `gate(root string, budget Budget, alarm ClaudeAlarm, push bool) (*orderedjson.Object, error)`. Let op: `Classify` bestaat ook in `internal/protocol`, `turnroots`, `bashwrites`; die blijven buiten scope.

- [ ] Taakpatroon A–D.
- [ ] Commit.

### Task 4: internal/evidence

**Files:** Modify `internal/evidence/run.go` (`runCapped` cog 29, `run` cog 32), `internal/evidence/split.go` (`(*lexer).token`, cog 46).

**Interfaces:** Produces: ongewijzigde `run`, `runCapped`, `(*lexer).token`. De lexer-state (`pos`, buffer) blijft op de `*lexer`; helpers zijn methoden op `*lexer`.

- [ ] Taakpatroon A–D; `(*lexer).token` splitst per quote-/escape-toestand (één methode per tak van de toestandsmachine).
- [ ] Commit.

### Task 5: internal/codelang (scanners en lexer)

**Files:** Modify `internal/codelang/pylex.go` (`(*pyLexer).next` cog 33, +`(*pyLexer).fstringText` cyc 22), `scan_go.go` (`scanGoText` cog 40), `scan_markdown.go` (`scanMarkdown` cog 44), `scan_python.go` (`compoundKeyword` cog 26, `(*pyReader).header` cog 34, `(*pyReader).statement` cog 27, `decodeEscapes` cyc 21), `scan_shell.go` (`scanShellText` cog 54).

**Interfaces:** Produces: ongewijzigde signaturen. Lexers/readers behouden hun state op de receiver; helpers zijn methoden of krijgen de state als pointer.

- [ ] Taakpatroon A–D; de scanners zijn toestandsmachines: één helper per toestand of per regelsoort. Dekking vooraf per scanner meten (hoog risico: `scanShellText`, `scanMarkdown`).
- [ ] Commit.

### Task 6: internal/codelang (tests)

**Files:** Modify `internal/codelang/check_test.go` (`TestCheckFixture` cog 34, `TestUnitsFixture` cog 54), `internal/codelang/llm_test.go` (`newFakeLLM` cog 36). Let op: `hook_windows_test.go` en andere tagged bestanden delen helpers; grep de namen eerst.

**Interfaces:** Produces: `newFakeLLM` houdt zijn signatuur en gedrag.

- [ ] Taakpatroon A–C: de fixturelus wordt `t.Run` per fixture met een helper voor de vergelijking; elke fixture en elke assertion blijft bestaan. Controleer het aantal draaiende subtests voor/na met `go test -run <naam> -v | grep -c '^=== RUN'` (aantal fixtures moet gelijk zijn, subtests komen erbij).
- [ ] Commit.

### Task 7: internal/forge (productiecode)

**Files:** Modify `internal/forge/gitlab_board.go` (`(*GitLab).applyWidget` cog 37), `internal/forge/issues.go` (`(*GitHub).IssueChanges` cog 34), `internal/forge/planning.go` (`(*GitHub).planIssues` cog 31), `internal/forge/pr.go` (`rollup` cog 27), `internal/forge/gitlab_write.go` (+`(*GitLab).API` cyc 24).

**Interfaces:** Produces: ongewijzigde methoden; `forge.Forge`-interface en de `forgesuite`-contracttests blijven groen.

- [ ] Taakpatroon A–D.
- [ ] Commit.

### Task 8: internal/forge (tests)

**Files:** Modify `internal/forge/board_test.go` (`TestBoardItemsOtherRepoNotVisible` cog 30), `gitlab_board_test.go` (`TestGitLabBoardItemsClosingPRs` cyc 26), `gitlab_planning_test.go` (`TestGitLabPlanningLinksAndClosedIssues` cyc 21), `itemtable_test.go` (+`TestItemTableKeepsVanishedItems` cyc 25).

**Interfaces:** Produces: niets nieuws; testhelpers in hetzelfde package, namen vooraf gegrept.

- [ ] Taakpatroon A–C: opdelen met `t.Run` en `t.Helper()`-helpers; geen assertion verdwijnt.
- [ ] Commit.

### Task 9: internal/forge/forgesuite

**Files:** Modify `internal/forge/forgesuite/suite.go` (`pagination` cog 50, `prFields` cyc 21, `prLifecycleByMarker` cyc 21, +`planning` cyc 32, +`milestoneCountsAndState` cyc 21).

**Interfaces:** Produces: ongewijzigde suite-functies met `(t *testing.T, f Fixture)`; elke caller (`internal/forge`-tests, eventuele andere) blijft compileren: `go vet -tags e2e,canary ./...` over de hele repo moet groen zijn.

- [ ] Taakpatroon A–C (de suite is zelf testcode: dekking blijft de contracttests tegen de fixtures; gedrag controleren door `go test -race ./internal/forge/...` vóór en na en het aantal subtests te vergelijken).
- [ ] Commit.

### Task 10: internal/review/compare

**Files:** Modify `internal/review/compare/join.go` (`ByClass` cog 52), `tally.go` (`Tally` cog 26), `select_test.go` (`TestSelect_KeepsOnlyPairedCodexWithVersion` cyc 25).

**Interfaces:** Produces: ongewijzigde `ByClass` en `Tally`.

- [ ] Taakpatroon A–D (de test: subtests per case).
- [ ] Commit.

### Task 11: internal/review

**Files:** Modify `internal/review/index.go` (`indexChain` cog 74, +`linkOf` cyc 21), `openpoints.go` (`PROpenPoints` cog 27), `pair.go` (`validateFindings` cog 27), `pair_test.go` (`checkPairStep` cog 43), `record.go` (`BuildRecord` cog 76), `runner.go` (`RunRound` cog 45), `runner_ports_test.go` (`TestRoundPicksPromptAndSchemaByKindVerifyAndSkillDir` cog 27), `derive.go` (+`derive` cyc 31).

**Interfaces:** Produces: ongewijzigde `BuildRecord`, `RunRound`, `PROpenPoints`, `indexChain`, `derive`. Hoogste risico van het plan (`BuildRecord` 76, `indexChain` 74): meet dekking vooraf en leg ontbrekende takken vast met karakteriseringstests; splits in meerdere stappen (eerst de diepste geneste blokken, meet, dan de rest). Eventueel één commit per functie.

- [ ] Taakpatroon A–D.
- [ ] Commit(s).

### Task 12: Afronding

**Files:** Create `changelog.d/issue-664-complexiteitsschuld-3-6-internal.md` (naam = branch, zie `docs/releasing.md`).

- [ ] Fragment, in het Engels (zo eist `docs/releasing.md` het voor een gebruiker) en `type: internal` (een pure refactor is voor een gebruiker onzichtbaar en start geen dev-build):

```markdown
---
type: internal
---
Complexity debt 3/6: 51 functions in codelang, evidence, forge, park, postartefact, prbody, review, roborev and triage are split below the limit (gocyclo ≤ 20, gocognit ≤ 25), with no change in behaviour (#664).
```

- [ ] Eindmeting: meetcommando op de elf packages geeft nul bevindingen; `golangci-lint run ./...` nul; `go test -race ./...`; `lighthouse imports check`; `go run ./cmd/lighthouse init --upgrade` geeft `No changes.`; `git diff --stat origin/main` raakt alleen de elf packages, het plan en het fragment.
- [ ] Commit `docs(changelog): fragment voor #664`.
