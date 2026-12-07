# Complexiteitsschuld 5/6 (e2e, ci, config, workplace, store, runs, repoconfig, history) Implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntaxis (`- [ ]`).

**Doel:** 37 Go-functies in 11 packages brengen onder gocyclo ≤ 20 en gocognit ≤ 25, zonder gedragswijziging.

**Architectuur:** Pure refactor per package. Productiefuncties splitsen in benoemde hulpfuncties in hetzelfde package, met ongewijzigde signatuur. Grote tests splitsen door closures naar package-level `t.Helper()`-functies te tillen en `t.Run`-bodies naar benoemde functies; subtestnamen blijven identiek. Een taak per package, elk een eigen commit-reeks.

**Tech Stack:** Go, golangci-lint v2.15.0 (`gocyclo`, `gocognit`), `go test -race`, build-tags `e2e` en `canary`.

**Spec:** geen spec; het issue (#666) met acceptatiecriteria is de bron. Deel 5 van 6 van de schuld voor #384.

## Global Constraints

- Meetcommando geeft nul bevindingen voor de packages van dit deel (config: scratchpad `complexity.yml`, `min-complexity` cyclo 20, cognit 25; score gelijk aan de grens is groen).
- Gedrag ongewijzigd: bestaande tests groen; geen test afgezwakt, overgeslagen of verwijderd.
- Geen `//nolint`, geen nieuwe build-tag, geen wijziging in `.golangci.yml` of `lighthouse.toml`.
- Alleen de packages `ci/changelog`, `ci/domains`, `e2e`, `internal/config`, `internal/history`, `internal/repoconfig`, `internal/runs`, `internal/store`, `internal/workplace`, `internal/workplace/kennforge`, `internal/workplace/local` worden aangeraakt; nieuwe helpers staan in hetzelfde package.
- Exporteerde API en signaturen van productiefuncties blijven gelijk.
- `golangci-lint run ./...` met de bestaande `.golangci.yml` blijft op nul.
- Conventional Commits (`refactor(<scope>): …`), Nederlands, nooit `--no-verify`. Voor elke commit naast `[test_gate] command` ook `lighthouse imports check`.
- Subtestnamen (`t.Run`) blijven letterlijk gelijk; helpers die in `e2e` naar package-level gaan krijgen een prefix om botsing met bestaande namen (`git`, `message`, `runs`, `alarm`, `turn`, `worktree`) te voorkomen. Grep de naam vóór toevoegen.
- Helpers die door een niet-getagd en een `e2e`-getagd testbestand worden gedeeld, staan niet in een `e2e`-getagd bestand.

## Review Focus

- Subtest-dekking blijft gelijk: lijst van `--- PASS`-namen voor en na per package is identiek (`go test -v` diff).
- Volgorde en tijdsgevoeligheid in `e2e/golintgate_test.go` (`pastThisSecond`, `promptTS`, `toolTS`, `resultTS`) blijven behouden bij het tillen van closures.
- CI of docs die tests op naam selecteren (`-run`) breken niet: grep `.github/workflows` en `docs` vóór elke hernoeming van een toplevel testfunctie.
- Race- en timinggevoelige tests (`TestFreshDatabaseTwoProcesses`, `TestRealRunKillReachesGrandchild`) blijven stabiel; draai ze 3× met `-race -count=3`.
- Pariteitstests in `internal/config` (config.py) vallen niet om op omgeving (python3/uv); draai ze vóór en na en vergelijk.

---

## Werkwijze per taak (geldt voor Taak 1 t/m 11)

- [ ] **Stap 0: scratchpad.** Kies één absolute map `$SCRATCH` (de scratchpad van de sessie) en schrijf er `complexity.yml` in, letterlijk het blok uit het issue (`lighthouse forge issue view 666 --field body`, versie `version: "2"` met `build-tags: [e2e, canary]`, gocyclo 20, gocognit 25, `max-issues-per-linter: 0`, `max-same-issues: 0`). Shell-variabelen overleven geen volgende Bash-aanroep: schrijf het absolute pad in elk commando uit. De gemeten lijst van Stap B is leidend, niet de tabel van het issue (de repo is sinds de nulmeting veranderd).

Elke taak volgt dezelfde lus. De uitvoerder maakt per functie een eigen keuze voor de naad; het plan legt vast welke functies, welk meetcommando en welk bewijs.

- [ ] **Stap A: baseline.** Draai de package-tests en sla de subtestlijst op: `go test -race -v -count=1 <pkgs> 2>&1 | grep -E '^\s*--- (PASS|FAIL|SKIP)' | sed -E 's/ \([0-9.]+s\)//' | sort > $SCRATCH/<taak>.before` (voor `e2e`: `-tags e2e`).
- [ ] **Stap B: meet.** `golangci-lint run -c $SCRATCH/complexity.yml <pkgs>` en noteer de functies van de taak; dit is de rode toestand.
- [ ] **Stap C: refactor één functie.** Extraheer benoemde hulpfuncties (productie: per stap/sectie/validatie; test: closures en `t.Run`-bodies naar package-level functies met `t.Helper()`, of een tabel waar de cases identiek van vorm zijn). Signatuur, volgorde van effecten en foutmeldingen blijven gelijk.
- [ ] **Stap D: tests.** `go test -race -count=1 <pkgs>` groen; meetcommando toont de functie niet meer, en geen nieuwe bevinding in een hulpfunctie.
- [ ] **Stap E: commit** per functie of per samenhangend bestand: `git add <bestanden> && git commit -m "refactor(<scope>): <functie> onder complexiteitsgrens (#666)"`.
- [ ] **Stap F: bewijs per taak.** Subtestlijst opnieuw naar `.after`; `diff <taak>.before <taak>.after` leeg (voor de namen van de aangeraakte tests). Bij een verschil: draai opnieuw voordat je een regressie aanneemt (flaky tests), en vergelijk PASS/SKIP afzonderlijk.

## Taak 1: ci/changelog en ci/domains (5 functies)

**Bestanden:** `ci/changelog/main.go` (`run`, cog 92), `ci/changelog/reconcile.go` (`loadState`, cog 52), `ci/changelog/changelog_test.go` (`TestCheck`, 31), `ci/changelog/release_fixture_test.go` (`TestReleaseFixture`, 30), `ci/domains/sources_test.go` (`withoutExemptions`, cyclo 34).

**Interfaces:** Consumeert niets. Produceert niets buiten het package; `run` in beide `package main` blijft `run` met dezelfde signatuur.

- [ ] Voer de werkwijze uit voor deze 5 functies. `run` (92) vraagt een splitsing in minstens: argument-/config-lezen, state laden, controle, rapportage; `loadState` per brontype.
- [ ] Pakketten: `./ci/changelog/ ./ci/domains/`.

## Taak 2: internal/config (6 functies)

**Bestanden:** `internal/config/config.go` (`(*Config).board` 35, `build` 64), `host.go` (`LoadHost` 26), `headings_parity_test.go` (`TestHeadingsParity` 38), `parity_test.go` (`TestParityWithConfigPy` 38, `TestFixturesCoverEveryKey` 28).

**Interfaces:** `build` splitsen naar per-sectie functies naast de bestaande accessors `get/getTable/getString/getInt` (config.go ~425-464), `checkSchema`, `scalar`; geen exportwijziging.

- [ ] Voer de werkwijze uit. Draai extra de pariteitstests vóór en na en vergelijk de uitkomst (kunnen python3/uv vragen).
- [ ] Pakketten: `./internal/config/`.

## Taak 3: internal/history en internal/runs (6 functies)

**Bestanden:** `internal/history/analyze.go` (`Analyze` 40), `trunk.go` (`(*trunk).Add` 32), `trunk_test.go` (`TestTrunk` 40); `internal/runs/runs.go` (`Take` 31), `history_test.go` (`TestHistoryOpenAndClosed` cyclo 26), `scheduled_test.go` (`TestScheduledRunColumns` 30).

**Interfaces:** `Analyze` en `Take` houden hun exported signatuur.

- [ ] Voer de werkwijze uit. Pakketten: `./internal/history/ ./internal/runs/`.

## Taak 4: internal/repoconfig (4 functies)

**Bestanden:** `repoconfig.go` (`LoadFile` 34, `Dispatchable` 32), `schedule.go` (`schedulesFrom`, cyclo 21; na de nulmeting van het issue toegevoegd door #692), `experiment_test.go` (`TestExperimentsFrom` 32).

- [ ] Voer de werkwijze uit. Pakketten: `./internal/repoconfig/`.

## Taak 5: internal/store (4 functies)

**Bestanden:** `migrate_test.go` (`TestMigrateTwice` 27, `TestMigration0011Recovery` 33, `TestMigrate0013RebuildsSetups` 38), `process_test.go` (`TestFreshDatabaseTwoProcesses` 34).

- [ ] Voer de werkwijze uit; draai deze taak 3× met `-race -count=3` (proces-/timinggevoelig). Pakketten: `./internal/store/`.

## Taak 6: internal/workplace, kennforge en local (5 functies)

**Bestanden:** `internal/workplace/lifecycle.go` (`Cleanup` 61), `sweep.go` (`Sweep` 27), `kennforge/adapter.go` (`(*Adapter).Spawn` 30), `kennforge/remove_force_test.go` (`TestRemoveForceRefusesWhatIsNotAScheduledWorktree` 34), `local/process_linux_test.go` (`TestRealRunKillReachesGrandchild` 26).

- [ ] Voer de werkwijze uit; `TestRealRunKillReachesGrandchild` 3× met `-race -count=3`. Pakketten: `./internal/workplace/...`.

## Taak 7: e2e, bestand golintgate (1 functie, grootste)

**Bestanden:** `e2e/golintgate_test.go` (`TestGoLintGate` 106).

**Interfaces:** Closures (`newRepo`, `stubEnv`, `bareEnv`, `editTurn`, `cleanTurn`, `worktree`, `turn`, `message`, `silent`, `readLog`, `runs`, `equalLines`, `alarm`, `skipMessage`) worden package-level helpers met prefix `lintGate…` en `bin` + `t` als parameters; elke `t.Run`-body wordt een benoemde functie. Subtestnamen (bv. `clean_passes`) blijven identiek.

- [ ] Voer de werkwijze uit met `-tags e2e`. Pakket: `./e2e/`. Vergelijk `go test -tags e2e -v -run TestGoLintGate ./e2e/` voor/na.

## Taak 8: e2e, overige bestanden (6 functies)

**Bestanden:** `e2e/gofmt_test.go` (`TestGofmtCheck` 48), `prepushscan_test.go` (`TestPrePushScanCeilingBlocksPush` 30), `runsh_test.go` (`TestRunShBuildsOnceAndNeverWaits` 36), `shellcheck_test.go` (`TestShellLintCheck` 53, `TestShellcheckBin` 60), `shellkpi_test.go` (`TestShellKPI` 28).

- [ ] Voer de werkwijze uit met `-tags e2e`. `shellcheck_test.go` heeft env nodig (`SHELLCHECK_BIN`, `LIGHTHOUSE_TOML`, `LIGHTHOUSE_REPO_ROOT`); controleer vooraf welke tests hier skippen en vergelijk dat voor/na.

## Taak 9: afronding en bewijs

- [ ] Meetcommando over alle 11 packages (met scratchpad-config) geeft nul bevindingen.
- [ ] `golangci-lint run ./...` met de bestaande `.golangci.yml` geeft nul.
- [ ] `git diff origin/main...HEAD --stat` raakt alleen bestanden in de 11 packages (plus plan en changelog-fragment); `git diff origin/main...HEAD -- .golangci.yml lighthouse.toml` leeg; `git grep -n 'nolint' -- $(git diff --name-only origin/main...HEAD)` toont niets nieuws.
- [ ] `go test -race ./...` en `go test -tags e2e ./e2e/` groen; `go run ./cmd/lighthouse init --upgrade` meldt `No changes.`
- [ ] Voeg `changelog.d/<naam>.md` toe met front matter `type: internal` en één Nederlandse zin; commit `docs(changelog): fragment voor #666`.
- [ ] Documentatie: controleer of `docs/` een van deze functies of testnamen noemt (`git grep`); werk bij waar nodig, anders vermeld dat er niets te wijzigen was.
