# Complexiteitsschuld 1/6: internal/cli en internal/initcmd — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** Alle functies in `internal/cli` en `internal/initcmd` staan onder de harde grens (gocyclo ≤ 20, gocognit ≤ 25), met ongewijzigd gedrag.

**Architectuur:** Pure extract-refactors: een te complexe functie wordt gesplitst in benoemde helpers in hetzelfde bestand of package, zonder signatuur- of gedragswijziging van de publieke functie. Testfuncties worden gesplitst in een tabel/subtests of in helpers, met dezelfde asserties en dezelfde subtest-namen. De bestaande tests zijn het vangnet; er komen geen nieuwe tests, behalve waar een helper een gat in de dekking blootlegt.

**Tech stack:** Go, golangci-lint v2.15.0 (`gocyclo`, `gocognit`).

**Spec:** geen aparte spec; het issue (#662) legt doel en acceptatiecriteria vast.

## Globale randvoorwaarden

- Geen `//nolint`, geen build-tag en geen wijziging in `.golangci.yml` of `lighthouse.toml` om een functie buiten de meting te houden.
- Geen test afzwakken, overslaan of verwijderen: asserties en subtest-namen voor en na een splitsing zijn gelijk (vergelijk de volledige set subtest-namen uit `go test -json -run '^<Test>$' ./internal/<pkg>` voor en na; een toegevoegde `t.Run`-tabel in een test zonder subtests is toegestaan zolang geen assertie verdwijnt).
- Alleen `internal/cli` en `internal/initcmd` aanraken; een nieuwe helper staat in hetzelfde package.
- Telling: de meting op `main` van vandaag geeft 41 functies, niet 38. Erbij komen `newReviewIndexCommand` (`reviewindex.go:50`, cog 28), `(*hubNode).serveNode` (`tick_nodes_test.go:217`, cyclo 34) en `testTickRestartStopsOnNode` (`tick_nodes_test.go:494`, cyclo 24). Ze horen bij dezelfde packages en vallen onder dit deel.
- `buildPlan` staat op `initcmd.go:511` en `revertSettings` op `uninstall.go:419`; de regelnummers uit het issue zijn verschoven.
- Een pure refactor van `internal/initcmd` verandert niets aan wat `init` schrijft; `go run ./cmd/lighthouse init --upgrade` moet `No changes.` geven.
- Go-norm: `lighthouse-go-standard`; testnorm: `lighthouse-test-standard` (klassezin voor de eerste edit, mutatiecheck voor "klaar").
- Commits zijn atomair (één taak of één cluster), Conventional Commits in het Nederlands, bv. `refactor(cli): splits runLabelsMigrate onder de complexiteitsgrens (#662)`.
- Per PR een fragment in `changelog.d/`.

## Review Focus

- Een testfunctie die na splitsing minder subtests draait dan voor: de telling is gelijk.
- Een niet-testfunctie waarvan de volgorde van bijwerkingen verschuift (`execute`, `buildPlan`, `tick`, `runLabelsMigrate`): schrijf- en foutvolgorde blijft gelijk; bestaande tests dekken dat alleen deels, dus lees de oude volgorde voor de edit.
- Gedeelde fixtures (`gateRun`, `hubNode`, `scenario`): een signatuurwijziging raakt andere tests in hetzelfde package; zoek alle aanroepers.
- Een foutpad dat bij het splitsen een `return` verliest of een fout inslikt: elke helper geeft zijn fout terug en de aanroeper behandelt hem zoals voorheen.
- Build-tags `e2e` en `canary`: de meting en `golangci-lint run ./...` gebruiken ze, `go test -race` niet; draai ook `go vet -tags e2e,canary ./internal/cli ./internal/initcmd`.

## Werkwijze per taak (geldt voor elke taak hieronder)

- [ ] **Stap 1: Lees de functie en noteer de bijwerkingsvolgorde en de foutpaden.** Bij een testfunctie: noteer de subtest-namen en tel de asserties.
- [ ] **Stap 2: Draai de bestaande tests van de functie groen als basis.** `go test -race -run '<Naam>' ./internal/<pkg>`
- [ ] **Stap 3: Splits.** Extraheer benoemde helpers (één verantwoordelijkheid, naam als werkwoord), gebruik early return in plaats van diepe nesting, en een tabel met `t.Run` in plaats van een lus met geneste `if`. Pas geen gedrag aan.
- [ ] **Stap 4: Meet.** `golangci-lint run -c <complexity.yml> ./internal/<pkg>` toont de functie niet meer en geen nieuwe helper boven de grens.
- [ ] **Stap 5: Tests groen en subtest-telling gelijk.** `go test -race ./internal/<pkg>`
- [ ] **Stap 6: Commit.** Eerst `lighthouse imports check` en `go test -race ./internal/<pkg>`; de volledige `[test_gate] command` draait `commit-test-gate` na de commit (met `LIGHTHOUSE_GATE_FILES`/`LIGHTHOUSE_GATE_TMP`), run hem niet los met de hand; rood herstel je in een nieuwe commit. Commit met `git add` op de aangeraakte bestanden.

`complexity.yml` is de config uit het issue; zet hem buiten de repo (scratchpad), nooit in de repo.

## Taak 0: Meetconfig en nulmeting

**Files:**
- Create (buiten de repo): `<scratchpad>/complexity.yml` met de inhoud uit het issue.

- [ ] **Stap 1:** Schrijf `complexity.yml` (`version: "2"`, `run.build-tags: [e2e, canary]`, alleen `gocyclo` min 20 en `gocognit` min 25, `max-issues-per-linter: 0`, `max-same-issues: 0`).
- [ ] **Stap 2:** Draai `golangci-lint run -c <complexity.yml> ./internal/cli ./internal/initcmd`. Verwacht: 41 bevindingen (lijst hierboven).

## Taak 1: initcmd — init-pijplijn (`buildPlan` 104, `execute` 76, `directionPlan` 53)

**Files:** Modify `internal/initcmd/initcmd.go`, `internal/initcmd/direction.go`. Test: `internal/initcmd/initcmd_test.go`, `internal/initcmd/direction_test.go` (bestaand).

**Interfaces:** Produces: ongewijzigde `buildPlan`, `execute`, `directionPlan`; nieuwe privé-helpers in dezelfde bestanden. Hoogste risico: bepaalt wat `init` schrijft.

- [ ] Werkwijze per taak. Splits `buildPlan` per soort plan-item (bijvoorbeeld per bronmap van de pack) in helpers die een deelplan teruggeven, en laat `buildPlan` ze in dezelfde volgorde samenvoegen. Splits `execute` per fase (valideren, schrijven, opruimen).
- [ ] Extra verificatie: `go run ./cmd/lighthouse init --upgrade` geeft `No changes.` en `git status` is schoon.
- [ ] Commit per functie.

## Taak 2: initcmd — uninstall (`uninstallPlan` 51, `revertCreated` 52, `revertSettings` 47)

**Files:** Modify `internal/initcmd/uninstall.go`. Test: `internal/initcmd/uninstall_test.go`.

- [ ] Werkwijze per taak. `revertSettings`: splits per hooksoort (toevoegen/verwijderen/opruimen van een lege sectie). `revertCreated`: splits per soort artefact. Foutvolgorde ongewijzigd.
- [ ] Commit per functie.

## Taak 3: initcmd — overige (`validate` 28, `detect` 27, `current` 38)

**Files:** Modify `internal/initcmd/levels.go`, `select.go`, `workspace.go`.

- [ ] Werkwijze per taak, met early returns en een helper per controle.
- [ ] Commit samen (klein, één logische wijziging).

## Taak 4: initcmd — tests (`TestUpgradeRemovesEmptiedDirs` 43, `TestUpgradeRenamesUnits` 34, `TestPlacesGolden` 38, `TestUninstallRefusesLocalEdit` 26, `TestRemoveEmptyDirs` 31)

**Files:** Modify `internal/initcmd/initcmd_test.go`, `places_test.go`, `uninstall_test.go`.

- [ ] Werkwijze per taak. Zet geneste lussen om in tabeltests of verplaats opzet/controle naar helpers (`t.Helper()`). Subtest-telling gelijk.
- [ ] Commit per bestand.

## Taak 5: cli — commando-bouwers (`newForgeMilestoneWriteCommands` 32, `newSelfUpdateCommand` 30, `newWorktreeAuditCommand` 39, `newReviewIndexCommand` 28)

**Files:** Modify `internal/cli/forgecmd_write.go`, `selfupdate.go`, `worktreeaudit.go`, `reviewindex.go`. Aanroepers: `root.go:108`, `root.go:121`, `forgecmd_read.go:307`, `worktreeaudit_test.go:64`.

- [ ] Werkwijze per taak. Verplaats de `RunE`-closure naar een benoemde functie of een methode met een opties-struct; de commandonaam, flags en helptekst blijven byte-gelijk (er is geen help-test of golden voor deze commando's: leg voor en na `go run ./cmd/lighthouse <commando> --help` vast en vergelijk byte voor byte).
- [ ] Commit per bestand.

## Taak 6: cli — telemetrie, labels en triage (`runLabelsMigrate` 68, `runCollect` 41, `triage` 31, `(*round).candidates` 27, `(*repoGather).gatherFacts` 28)

**Files:** Modify `internal/cli/labels.go`, `telemetry_collect.go`, `triage.go`, `triage_gather.go`. Aanroepers: `labels.go:94`, `telemetry_collect.go:94`.

- [ ] Werkwijze per taak. `runLabelsMigrate`: splits per migratiestap (lezen, plannen, toepassen, rapporteren). `runCollect` heeft een homoniem in `internal/hooks`; raak dat niet aan.
- [ ] Zoek de aanroepers van `triage`, `tick` en `gatherFacts` met `grep -rn '\btriage(' internal/cli` voor de edit (de scout heeft ze niet gezocht).
- [ ] Commit per functie.

## Taak 7: cli — `tick` (33)

**Files:** Modify `internal/cli/tick.go`. Test: `tick_test.go`, `tick_nodes_test.go`, `tick_scheduled_test.go`.

- [ ] Werkwijze per taak. `tick` is niet hetzelfde als de methode `(*scheduledTick).tick` in `tick_scheduled_test.go`. Splits per fase van een tick; de volgorde van acties (bord lezen, kiezen, starten) blijft gelijk.
- [ ] Commit apart (hoog risico, eigen revert).

## Taak 8: cli — tests rond tick (`TestTickStartsNewIssue` cyclo 27, `TestTickPushHandoffYieldsKindPush` 26, `TestTickScheduledRunWaitsForTheBrake` 48, `TestNodeTranscriptFailureIsNotSilent` 27, `(*hubNode).serveNode` cyclo 34, `testTickRestartStopsOnNode` cyclo 24, `TestTickStartsPusherThatResolvesTicksPaths` cyclo 22)

**Files:** Modify `internal/cli/tick_test.go`, `tick_nodes_test.go`, `tick_scheduled_test.go`, `pushworkflows_test.go`.

- [ ] Werkwijze per taak. `serveNode` is een fixture-methode: splits de `switch` per route in een handler-methode; zoek eerst alle gebruikers van `hubNode`.
- [ ] Commit per bestand.

## Taak 9: cli — overige tests (`TestOpenerTokenPerKind` 29, `TestPinsWorkflow_shape` 42, `(*scenario).checkOutput` 27, `TestPostArtefactCases` 48, `TestProtocolParseHeaderFixtures` 37, `(*gateRun).setup` 37, `(*gateRun).step` 55, `TestUnpackTarContainment` 40, `TestLoadJudgeConfig` 32, `TestWorktreeAuditCases` 48)

**Files:** Modify `internal/cli/forges_test.go`, `pinslane_test.go`, `planreviewrecord_test.go`, `postartefact_test.go`, `protocol_test.go`, `roborev_fixture_test.go`, `triage_export_test.go`, `triage_judge_test.go`, `worktreeaudit_test.go`.

- [ ] Werkwijze per taak. `gateRun.setup`/`step` zijn gedeelde fixtures: houd de signatuur, extraheer binnenin. Analogie voor splitsen per geval: `TestWorktreeAuditForge*` in `worktreeaudit_test.go`.
- [ ] Commit per bestand.

## Taak 10: Eindcontrole en fragment

**Files:** Create `changelog.d/issue-662-complexiteitsschuld-1-6-internal-cli-en.md`.

- [ ] **Stap 1:** `golangci-lint run -c <complexity.yml> ./internal/cli ./internal/initcmd` geeft 0 bevindingen (dekt AC 1).
- [ ] **Stap 2:** `golangci-lint run ./...` met de bestaande `.golangci.yml` geeft 0 (AC 5); `git diff origin/main --stat` raakt alleen de twee packages, het plan en het fragment (AC 4); `git diff origin/main | grep -E 'nolint|go:build'` vindt niets nieuws (AC 3).
- [ ] **Stap 3:** `go test -race ./internal/cli ./internal/initcmd` en `go vet -tags e2e,canary ./internal/cli ./internal/initcmd` groen (AC 2); `go run ./cmd/lighthouse init --upgrade` geeft `No changes.`; `lighthouse imports check` groen.
- [ ] **Stap 4:** Schrijf het fragment (type `internal`: een pure refactor start geen dev-build en komt niet in de release notes; een zin in het Engels in de stijl van de bestaande fragmenten, met `(#662)`) en commit.
- [ ] **Stap 5:** Documentatie: zoek met `grep -rn 'gocognit\|complexiteit' docs/` of een document de grens beschrijft; werk alleen bij wat daarover klopt niet meer. Geen nieuw document.
