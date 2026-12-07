# Complexiteitsschuld 2/6 (internal/dispatch, telemetry, scheduled, pusher) Implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** 40 Go-functies in 10 packages onder gocyclo ≤ 20 en gocognit ≤ 25 brengen, zonder gedragswijziging.

**Architectuur:** Pure refactor per package: logica die een functie te complex maakt gaat naar kleine helpers in hetzelfde package (extract function, vroege returns, tabel in plaats van `if`-ketens). Testfuncties worden table-driven of gesplitst in subtests/helpers, zonder één assertie te verliezen. Publieke signaturen veranderen niet.

**Tech Stack:** Go, golangci-lint v2.15.0 (gocyclo, gocognit), `lighthouse gate go`.

**Spec:** [issue #663](https://github.com/CorneeldH/lighthouse/issues/663) is de spec; er is geen apart specdocument. Het meetcommando en de functielijst staan daar.

## Globale randvoorwaarden

- Grens: gocyclo ≤ 20, gocognit ≤ 25 (een score gelijk aan de grens is groen).
- Geen `//nolint`, geen build-tag, geen wijziging in `.golangci.yml` of `lighthouse.toml`.
- Geen test afgezwakt, overgeslagen of verwijderd; aantal asserties per testgedrag blijft gelijk.
- Alleen deze packages: `internal/dispatch`, `internal/pusher`, `internal/scheduled/{archscan,mapplanned,maprefresh,reflect}`, `internal/telemetry`, `internal/telemetry/{recovery,report,transcript}`. Geen aanraking van `internal/cli`, `internal/server`, `internal/telemetry/collect` of andere `scheduled`-packages.
- Nieuwe helpers staan in hetzelfde package; geen nieuw gedeeld package (ook `cleanDir` blijft per package gedupliceerd).
- Exporteerde signaturen blijven gelijk: `dispatch.Prepare`, `Complete`, `LoadView`, `telemetry.RecordRecovery`, `transcript.Reading.SetupBetween`, `report.Timeline`.
- Foutteksten blijven letterlijk gelijk (de drie `parse`-functies verschillen bewust: `allowEmpty` alleen in maprefresh, bovengrens `num` 1_000_000 vs 100_000_000).
- Commits: Conventional Commits in het Nederlands, één logische wijziging per commit (`refactor(<package>): …`). Voor elke commit `lighthouse imports check` naast `[test_gate] command`.

## Aandachtspunten voor review

- `maprefresh` `parse` (cog 41) heeft geen eigen `params_test.go`: gedrag is niet vastgepind. Taak 5 begint met een karakteriseringstest.
- Foutberichten zijn tekstgebonden: een herformulering is een gedragswijziging.
- Functies met externe aanroepers (`Prepare`, `Complete`, `LoadView`, `SetupBetween`, `Timeline`, `RecordRecovery`) mogen hun signatuur niet wijzigen.
- Testrefactor mag geen subtest stilletjes maskeren (bijv. `t.Run` met een early `return` die assertie overslaat).
- Per taak de packagetests met `-race` draaien, niet alleen de gerefactorde functie.

---

## Werkwijze per functie (geldt voor elke taak)

1. Meet: schrijf de meetconfig één keer naar `/tmp/complexity.yml` (zie Taak 0) en draai hem op het package van de taak. Noteer de bevindingen als voor-meting.
2. Controleer dat er een test is die het gedrag van de functie pint. Ontbreekt die, voeg eerst een karakteriseringstest toe en laat hem groen draaien op de ongewijzigde code (aparte commit: `test(<package>): …`).
3. Refactor: extract coherente blokken (validatie, een lus-body, een `switch`-arm) naar benoemde helpers; vervang geneste `if`'s door guard-clauses; houd volgorde van bijwerkingen en foutafhandeling identiek.
4. Draai `go test -race ./<package>/...`; draai de meetconfig opnieuw: nul bevindingen voor de functie.
5. `golangci-lint run ./<package>/...` met de bestaande config blijft nul; `lighthouse imports check`.
6. Commit per functie of per sterk samenhangend cluster.

Een helper die zelf boven de grens uitkomt telt als open bevinding: splits verder.

---

### Taak 0: Meetconfig en nulmeting

**Bestanden:** geen in de repo (alleen `/tmp/complexity.yml`).

- [ ] **Stap 0:** `origin/main` is verder dan deze branch (o.a. #711 herschrijft `decide.go` en `apply.go` in `internal/dispatch`). Draai `git fetch origin && git merge origin/main` (branch staat nog niet op origin of is gepusht: merge, geen rebase) en los conflicten op vóór enige meting. Alle regelnummers en functienamen hieronder zijn indicatief; vanaf hier is de actuele meting de werklijst.
- [ ] **Stap 1:** schrijf `/tmp/complexity.yml` met de inhoud uit het issue (versie 2, `run.build-tags: [e2e, canary]`, alleen `gocyclo` min-complexity 20 en `gocognit` min-complexity 25, `max-issues-per-linter: 0`, `max-same-issues: 0`).
- [ ] **Stap 2:** draai het meetcommando uit het issue over de 10 packages. Verwacht: ongeveer 40 bevindingen; het issue noemt er 40, maar op HEAD vóór de merge waren het er 45 (o.a. `(applier).apply`, `(applier).finishScheduled`, `TestApplyScheduledStart`, `(*Job).Check` in archscan, `TestReviewRunLinkAndFindingLink`) en na de merge wijzigen namen (bijv. `decideIssue` is `(issueCtx).rules`, `handoff` is `(issueCtx).judgeHandoff`). Elke bevinding van de actuele uitvoer die in de 10 packages valt hoort bij de taak van zijn package, ook als hij niet in de takenlijst staat; zet hem in de voor-meting van die taak. Na een cognitieve fix kan een cyclomatische bevinding op dezelfde regel zichtbaar worden (golangci-lint ontdubbelt per regel): meet na elke fix opnieuw.
- [ ] **Stap 3:** `lighthouse imports check` kan exit 3 geven (`COULD NOT CHECK`, bijv. `node_modules` in `web` ontbreekt); dat is niet groen. Draai dan `npm ci --prefix web` en herhaal.

### Taak 1: `internal/scheduled/{archscan,maprefresh,reflect}` — `parse`

**Bestanden:**
- Wijzig: `internal/scheduled/archscan/params.go:57`, `internal/scheduled/maprefresh/params.go:50`, `internal/scheduled/reflect/params.go:45`
- Test: `internal/scheduled/archscan/params_test.go`, `internal/scheduled/reflect/params_test.go`, nieuw `internal/scheduled/maprefresh/params_test.go`

**Aanpak:** de drie functies delen een skelet (`defaults()`, `errs`, `bad`, `known`-sleutels, `str`/`num`-closures, `errors.Join`). Til de closures per package naar package-level helpers; behoud de per-package verschillen. Precedent: `config.validate()` in maprefresh (`params.go:176`) en `strList` in archscan (`params.go:30-53`); gebruik `strList`-achtige lijsthelpers ook in maprefresh en reflect.

- [ ] **Stap 1:** schrijf `internal/scheduled/maprefresh/params_test.go` met karakteriseringstests voor defaults, onbekende sleutel, lege string (`allowEmpty`), `num` buiten bereik (bovengrens 1_000_000 in de foutmelding), `tools`, `max_runtime_fast` en `max_runtime_full` (`max_runtime` bestaat niet; zie `params.go:56-57`, `168-169`). Draai op ongewijzigde code: `go test ./internal/scheduled/maprefresh/ -run Params -v` → PASS.
- [ ] **Stap 2:** commit `test(maprefresh): params-gedrag vastleggen`.
- [ ] **Stap 3:** refactor `parse` per package (drie commits, `refactor(<package>): parse in helpers splitsen`).
- [ ] **Stap 4:** `go test -race ./internal/scheduled/archscan/ ./internal/scheduled/maprefresh/ ./internal/scheduled/reflect/` → PASS; meting voor `parse` nul.

### Taak 2: `internal/scheduled/archscan` — `parseResult`, tests; `mapplanned`

**Bestanden:**
- Wijzig: `internal/scheduled/archscan/result.go:124` (`parseResult`, cog 53), `internal/scheduled/mapplanned/mapplanned.go:145` (`(*Job).dueOf`), `:497` (`checkDocument`)
- Test: `internal/scheduled/archscan/corpus_test.go:377`, `finish_test.go:151`; `result_test.go` pint `parseResult` (circa 15 tests); voor `mapplanned` zijn de bestaande tests nog niet in kaart gebracht.

- [ ] **Stap 1:** zoek de tests van `dueOf` en `checkDocument` (`grep -n "dueOf\|checkDocument" internal/scheduled/mapplanned/*_test.go`); ontbreekt dekking, voeg een karakteriseringstest toe en commit apart.
- [ ] **Stap 2:** refactor `parseResult` in fasen (kop/secties/claims, elk een helper met eigen foutpad; volgorde van validaties blijft gelijk). Commit.
- [ ] **Stap 3:** refactor `dueOf` en `checkDocument`. Commit per functie.
- [ ] **Stap 4:** refactor `TestStageOverCapKeepsScanBody` en `TestFinishRepeatedPostsOnce`: opbouw van fixtures naar helpers, assertie-blokken naar `assertX(t, …)`-helpers (met `t.Helper()`). Commit.
- [ ] **Stap 5:** `go test -race ./internal/scheduled/archscan/ ./internal/scheduled/mapplanned/` → PASS.

### Taak 3: `internal/pusher`

**Bestanden:**
- Wijzig: `intent.go:388` (`scanText`), `pusher.go:205` (`(*push).pushUnderLock`), `pusher.go:414` (`targetOf`, cog 42), `sandbox.go:70` (`checkBinds`)
- Test: `pusher_test.go:888` (`TestPushTokenOnlyInPushCommandEnv`, cog 38), `pusher_test.go:1541` (`TestQuestionNamesMissingReviewers`), `review_test.go:754` (`TestReviewInputSectionsHaveOwnBoundary`)

**Aanpak:** `targetOf` per vorm van het doel een helper (switch op soort); `pushUnderLock` de fasen (voorcontrole, push, nacontrole) als methoden; `checkBinds` per bind-controle een predicate. Tests: table-driven met `t.Run`.

- [ ] **Stap 1:** refactor de vier productiefuncties, commit per functie; na elke commit `go test -race ./internal/pusher/`.
- [ ] **Stap 2:** refactor de drie testfuncties; behoud elke assertie (controleer met `git diff` dat het aantal `t.Error`/`t.Fatal`/`require` per gedrag gelijk is). Commit.
- [ ] **Stap 3:** meting `./internal/pusher` nul.

### Taak 4: `internal/dispatch` — productiecode

**Bestanden:** `apply.go:458` (`(applier).start`, cog 41), `brake.go:50` (`(*Brake).apply`), `decide.go:415` (`decideIssue`, cog 40), `decide.go:606` (`settle`), `decide.go:2071` (`(issueCtx).handoff`), `gather.go:124` (`Prepare`, cog 45), `gather.go:411` (`Complete`, cog 41), `view.go:147` (`LoadView`).

**Aanpak:** exporteerde functies behouden signatuur (aanroepers: `internal/cli/tick.go:719`, `gather.go:74`, `tick.go:946`, `labels.go:68`, `state.go:92`, `serve.go:255`). `decideIssue` en `settle`: per beslisregel een kleine methode op `issueCtx`, aangeroepen in dezelfde volgorde (eerste treffer wint blijft behouden). `Prepare`/`Complete`: per fase een helper.

- [ ] **Stap 1:** per functie `go test -race ./internal/dispatch/` vóór en na; commit per functie (`refactor(dispatch): …`).
- [ ] **Stap 2:** nog eens `go build ./...` om te bewijzen dat externe aanroepers intact zijn.

### Taak 5: `internal/dispatch` — testcode

**Bestanden:** `apply_scheduled_lifecycle_test.go:39` (cog 36), `apply_test.go:2364` (cyc 21), `apply_test.go:3380` (cog 44), `decide_merge_test.go:347`, `instructions_test.go:11`.

- [ ] **Stap 1:** per test fixtureopbouw en herhaalde assertieblokken naar helpers (`t.Helper()`), losse scenario's naar `t.Run`; geen assertie weglaten.
- [ ] **Stap 2:** `go test -race ./internal/dispatch/` → PASS; commit per test.

### Taak 6: `internal/telemetry` en subpackages

**Bestanden:**
- `internal/telemetry`: `timeline.go:256` (`questionsAndAnswers`, cog 47), `timeline.go:558` (`sweep`), `versions.go:92` (`dimensionChanges`), `record_recovery.go:27` (`RecordRecovery`); test `gitsource_test.go:58`
- `recovery`: `recovery.go:122` (`traitPass`, cog 41), `recovery.go:206` (`jobsToMeasure`)
- `report`: `load.go:231` (`(*acc).finish`), `timeline.go:88` (`Timeline`, cog 41); test `detail_test.go:79` (cyc 21)
- `transcript`: `parse.go:152` (`(*Reading).addLine`), `setup.go:148` (`(Reading).SetupBetween`)

**Aanpak:** `RecordRecovery`, `Timeline` en `SetupBetween` behouden signatuur (aanroepers `recovery.go:108`, `internal/server/telemetry.go:98`, `collect/process.go:258,307`). `addLine`: een dispatch per regeltype. `questionsAndAnswers`/`sweep`: lus-body naar helper; `traitPass`: per trait een helper.

- [ ] **Stap 1:** refactor per package, commit per functie; na elk `go test -race ./internal/telemetry/...`.
- [ ] **Stap 2:** testrefactor `TestGitSource` en `TestLoadDetailQuestionSplit` (table-driven). Commit.
- [ ] **Stap 3:** `go build ./...` bewijst de externe aanroepers.

### Taak 7: Afronding

**Bestanden:** `changelog.d/refactor-complexiteitsschuld-2-6.md` (nieuw); documentatie alleen als een bestaand doc naar een gewijzigd gedrag of bestandsstructuur verwijst (`grep -rn` op de gewijzigde functienamen in `docs/`).

- [ ] **Stap 1:** fragment met front matter `type: internal` en één Nederlandse zin: functies in dispatch, telemetry, scheduled en pusher onder de complexiteitsgrens gebracht, gedrag ongewijzigd (zelfde vorm als `changelog.d/fix-evidence-pytest-selectie.md`).
- [ ] **Stap 2:** acceptatiecontrole: meetcommando over de 10 packages → nul bevindingen; `golangci-lint run ./...` met de bestaande config → nul; `lighthouse gate go -- go test -race` (of de volledige `[test_gate] command`) groen; `lighthouse gate go` zonder `-- CMD` is geen geldige vorm (exit 3, `COULD NOT CHECK`); `lighthouse imports check` groen; `git diff --stat origin/main...HEAD` (drie punten, na de merge van Taak 0) raakt alleen de 10 packages, `changelog.d/` en dit plan; `git diff origin/main...HEAD | grep -nE "nolint|^\+(//go:build|// \+build)"` leeg (geen nieuwe `nolint` en geen nieuwe build-tag).
- [ ] **Stap 3:** commit `docs(changelog): fragment complexiteitsschuld 2/6`; daarna `/lighthouse-write-pr`.
