# Go-tests op macOS en Windows in shards — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkboxen (`- [ ]`).

**Doel:** de Go-unittests van `macos.yml` en `windows-measure.yml` draaien in vijf parallelle jobs in plaats van één, zodat de wandkloktijd van ±15–19 minuten zakt naar die van de langste shard.

**Architectuur:** één script, `ci/go-shard.sh`, kent de shards. Het leest `go list ./...` op stdin en schrijft de packages van één shard. Vier shards hebben vaste packages (de lange polen); de shard `rest` krijgt elk package dat geen andere shard noemt, zodat een nieuw package nooit wegvalt. Beide workflows draaien `go-test` als matrix over dezelfde vijf shardnamen. Op Windows krijgen de pwsh-test en de e2e-tests een eigen job, en een `summary`-job bouwt de samenvatting uit de artifacts.

**Tech stack:** GitHub Actions, bash (3.2-compatibel: de macOS-runner), Go-tests in `internal/repopins`.

**Spec:** issue #731 (geen aparte spec; de acceptatiecriteria staan in het issue).

## Globale randvoorwaarden

- Elke `go test` in `macos.yml` houdt de vlaggen van de gate: `-race -shuffle=on` (gepind door `TestEveryMacOSGoTestHasGateFlags`).
- Windows houdt zijn huidige vlaggen: `go test -shuffle=on -timeout 20m` (geen `-race`), pwsh `-v -count=1 -run 'TestPowerShell' ./internal/commitgate/`, e2e `-shuffle=on -tags e2e ./e2e/ -v`.
- Shardnamen, in deze volgorde: `cli`, `pusher`, `codelang-dispatch`, `lane-initcmd`, `rest`.
- Vaste packages: `cli` = `internal/cli`; `pusher` = `internal/pusher`; `codelang-dispatch` = `internal/codelang internal/dispatch`; `lane-initcmd` = `internal/pins/lane internal/initcmd`.
- Actions alleen gepind op SHA, met de pins die de repo al gebruikt: `actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2`, `actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333 # v8.0.2`.
- Geen bash-4-constructies in `ci/go-shard.sh` (geen `declare -A`, geen `mapfile`): macOS draait `/bin/bash` 3.2.
- Een lege shard of een vast package dat niet in `go list ./...` staat, is een fout (exit 1), nooit een stille groene run.

## Review-focus

1. **Package hernoemd of verwijderd** (bv. `internal/pusher` gaat weg): de shard moet rood worden met een melding die het package noemt, niet stil niets testen — test in taak 1.
2. **Nieuw package**: valt in `rest` — de dekkingstest van taak 1 (vereniging = `go list ./...`).
3. **Script faalt in de workflow** (`go list` faalt, onbekende shard): `pkgs=$(...)` onder `bash -eo pipefail` stopt de stap; `go test` draait dan niet zonder argumenten — gepind in taak 2 (de `run`-vorm).
4. **Matrix in een workflow wijkt af van het script** (een shard vergeten in één workflow): pin-test in taak 2.
5. **Een Windows-shard valt uit door timeout of annulering**: de samenvatting toont `missing` voor die shard in plaats van een lege of groene rij — taak 3.

---

### Taak 1: `ci/go-shard.sh` met dekkingstest

**Bestanden:**
- Maak: `ci/go-shard.sh` (uitvoerbaar, `#!/usr/bin/env bash`, `set -euo pipefail`, kopcommentaar in de stijl van `ci/tag-with-ui.sh`)
- Test: `internal/repopins/goshard_test.go`

**Interfaces:**
- Produceert: `go list ./... | ci/go-shard.sh <shard>` schrijft de import-paden van `<shard>`, één per regel; `ci/go-shard.sh --list` schrijft de vijf shardnamen, één per regel. Fouten naar stderr met prefix `go-shard: `, exit 1.

- [ ] **Stap 1: Schrijf de falende tests** in `goshard_test.go` (gebruik `needTools(t)` uit `tagwithui_test.go`; draai het script met `exec.Command("bash", script, args...)` en stdin uit een string):
  - `TestGoShardsCoverEveryPackageOnce`: draai `go list ./...` in de repo-root; voer die uitvoer aan elk van de shards uit `--list`; verwacht: elke shard niet-leeg, geen package in twee shards, de vereniging gelijk aan de `go list`-uitvoer.
  - `TestGoShardListNamesFiveShards`: `--list` geeft precies `cli pusher codelang-dispatch lane-initcmd rest`.
  - `TestGoShardFailsOnMissingPackage`: stdin is de echte lijst zonder `github.com/CorneeldH/lighthouse/internal/pusher`; shard `pusher` → exit ≠ 0 en stderr bevat `internal/pusher`. Shard `rest` met dezelfde invoer → ook exit ≠ 0 (een vast package ontbreekt, dus de indeling klopt niet meer).
  - `TestGoShardFailsOnUnknownShard`: shard `nope` → exit ≠ 0, stderr bevat `nope`.
  - Elke test begint met de zin `// A production change that fails this test: …` zoals de rest van `internal/repopins`.

- [ ] **Stap 2: Draai ze, verwacht FAIL** — `go test ./internal/repopins/ -run 'TestGoShard' -v` → FAIL (script bestaat niet).

- [ ] **Stap 3: Schrijf `ci/go-shard.sh`.** De vaste shards als één tekstblok `naam:pakket pakket` per regel, relatief aan de module, met het prefix `github.com/CorneeldH/lighthouse/` vast in het script (geen `go list -m`: het script roept geen Go aan). Lees stdin één keer in een variabele. Controleer eerst dat elk vast package van **alle** shards in stdin staat (anders exit 1 met de naam); geef dan de gevraagde shard, of voor `rest` stdin min alle vaste packages (`grep -vxF`). Lege uitvoer → exit 1.

- [ ] **Stap 4: Draai de tests, verwacht PASS** — zelfde commando. Plus `shellcheck ci/go-shard.sh` (schoon).

- [ ] **Stap 5: Mutatiecheck** — haal tijdelijk de controle op ontbrekende vaste packages weg: `TestGoShardFailsOnMissingPackage` moet rood worden. Zet terug.

- [ ] **Stap 6: Commit** — `git add ci/go-shard.sh internal/repopins/goshard_test.go && git commit -m "ci(go-shard): verdeel go list ./... over vijf shards (#731)"`.

### Taak 2: `macos.yml` — `go-test` als matrix

**Bestanden:**
- Wijzig: `.github/workflows/macos.yml` (job `go-test`, kopcommentaar)
- Wijzig: `internal/repopins/workflows_test.go` (`goTestCommands`, nieuwe pin)

**Interfaces:**
- Gebruikt: `ci/go-shard.sh` en zijn shardnamen uit taak 1.
- Produceert: helper `matrixShards(t *testing.T, workflow, job string) []string` in `workflows_test.go` — de waarden van `shard: [...]` onder `matrix:` van die job. Taak 3 gebruikt hem.

- [ ] **Stap 1: Falende pin-test** `TestGoTestShardsMatchScript` in `workflows_test.go`: `matrixShards(t, "macos.yml", "go-test")` en `matrixShards(t, "windows-measure.yml", "tests")` zijn elk gelijk aan de uitvoer van `ci/go-shard.sh --list`. Voeg in dezelfde test toe: de `run` van `go-test` in `macos.yml` bevat de regel `pkgs=$(go list ./... | ci/go-shard.sh "$SHARD")` en een regel die begint met `go test -race -shuffle=on $pkgs`. Draai → FAIL.

- [ ] **Stap 2: `goTestCommands` per regel.** Laat hem elke regel van een `run`-blok teruggeven die na trimmen met `go test ` begint, niet alleen blokken die ermee beginnen. Draai `go test ./internal/repopins/` → `TestEveryCIGoTestHasGateFlags` houdt 7 (zo niet: het getal in de test volgt niet, de helper is dan fout).

- [ ] **Stap 3: Wijzig `go-test` in `macos.yml`:**
  - `strategy: { fail-fast: false, matrix: { shard: [cli, pusher, codelang-dispatch, lane-initcmd, rest] } }` (blokstijl, zoals de rest van de repo).
  - `timeout-minutes: 15`; vervang het meetcommentaar door: de tijden van #571 plus de meting van 2026-12-07 (stap 11–14 min in één job; `internal/pusher` 343 s, `internal/cli` 332 s) en dat de shards #731 zijn.
  - De teststap: `env: SHARD: ${{ matrix.shard }}` en
    ```yaml
    run: |
      pkgs=$(go list ./... | ci/go-shard.sh "$SHARD")
      go test -race -shuffle=on $pkgs
    ```
    met het commentaar dat `pkgs=` onder `-eo pipefail` de stap stopt als het script faalt, en dat `$pkgs` bewust ongequote is (woordsplitsing).
  - `go-e2e` en `pack-python` blijven ongemoeid.

- [ ] **Stap 4: Draai** `go test ./internal/repopins/` → PASS (ook `TestEveryMacOSGoTestHasGateFlags` met 2, `TestMacOSPackPythonIsOnePytestRun`, de release-pins).

- [ ] **Stap 5: Commit** — `ci(macos): go-test in vijf parallelle shards (#731)`.

### Taak 3: `windows-measure.yml` — shards, e2e apart, samenvatting

**Bestanden:**
- Wijzig: `.github/workflows/windows-measure.yml`
- Wijzig: `internal/repopins/workflows_test.go` (pin)

**Interfaces:**
- Gebruikt: `matrixShards` uit taak 2.

- [ ] **Stap 1: Falende pin-test** `TestWindowsMeasureTestsSplit`: jobs `tests`, `tests-e2e` en `summary` bestaan; `tests` en `tests-e2e` dragen `if: github.event_name != 'pull_request'`; `summary` draagt `needs: [tests, tests-e2e]` en een `if:` met `always()`; `tests` bevat geen `-tags e2e` en geen `TestPowerShell`, `tests-e2e` wel beide; `summary` gebruikt `actions/download-artifact@` met `pattern: windows-measure-tests-*`. Draai → FAIL.

- [ ] **Stap 2: Job `tests`** (matrix zoals macOS, `fail-fast: false`, `timeout-minutes: 30`): de bestaande checkout-dans (`core.autocrlf`), `setup-go`, `setup-uv` (blijft: wat de unittests nodig hebben verandert niet), `mkdir -p "$RUNNER_TEMP/measure"`. Teststap `id: gotest`, `continue-on-error: true`, `env: SHARD`:
  ```bash
  pkgs=$(go list ./... | ci/go-shard.sh "$SHARD")
  go test -shuffle=on -timeout 20m $pkgs 2>&1 | tee "$RUNNER_TEMP/measure/go-test-$SHARD.txt"
  ```
  Daarna een stap `if: always()` die `${{ steps.gotest.outcome }}` (via `env: OUTCOME`) schrijft naar `$RUNNER_TEMP/measure/go-test-$SHARD.outcome`. Upload `if: always()` als `windows-measure-tests-${{ matrix.shard }}` met pad `${{ runner.temp }}/measure/`.

- [ ] **Stap 3: Job `tests-e2e`** (`timeout-minutes: 20`): dezelfde opzet zonder matrix; de stappen `gopwsh` en `goe2e` ongewijzigd (uitvoer `go-pwsh.txt`, `go-e2e.txt`), elk gevolgd door hun `.outcome`-bestand; upload als `windows-measure-tests-e2e`.

- [ ] **Stap 4: Job `summary`** (`runs-on: ubuntu-latest`, `timeout-minutes: 5`, `if: always() && github.event_name != 'pull_request'`): download met `pattern: windows-measure-tests-*`, `merge-multiple: true`, `path: measure`. Schrijf dezelfde twee tabellen als nu naar `$GITHUB_STEP_SUMMARY`; de Go-tabel krijgt een rij per shard (`go-test (cli)` … `go-test (rest)`) en `go-e2e`, met de uitkomst uit het `.outcome`-bestand en `missing` als dat ontbreekt. De FAIL-kolom en de pwsh-telling gebruiken de bestaande `grep`-regels, per bestand.

- [ ] **Stap 5: Kopcommentaar en paths.** Pas het commentaar bovenaan aan (`tests` is nu vijf shards plus `tests-e2e`, `summary` bundelt). Zet `ci/go-shard.sh` bij de `push`-paths.

- [ ] **Stap 6: Draai** `go test ./internal/repopins/ ./ci/...` → PASS; `actionlint` als hij lokaal staat, anders melden dat het niet gecontroleerd is.

- [ ] **Stap 7: Commit** — `ci(windows-measure): Go-tests in shards, e2e en samenvatting apart (#731)`.

### Taak 4: Meten, changelog, PR

- [ ] **Stap 1:** changelog-fragment `changelog.d/issue-731-go-tests-in-shards.md`, `type: changed`, één zin (Engels, zoals de andere fragmenten): de macOS- en Windows-Go-tests draaien in vijf parallelle shards.
- [ ] **Stap 2:** volledige gate lokaal (`[test_gate] command` uit `lighthouse.toml`) en `lighthouse imports check`.
- [ ] **Stap 3:** push de branch; start beide met de hand: `gh workflow run macos.yml --ref issue-731-ci-shards` en `gh workflow run windows-measure.yml --ref issue-731-ci-shards`. Noteer per job start/eind (`gh run view <id> --json jobs`). Verwacht: alle macOS-jobs groen; Windows `summary` toont vijf shardrijen en `go-e2e`, uitkomsten zoals op `main` (rode tests van #559 mogen rood blijven).
- [ ] **Stap 4:** PR via `/lighthouse-write-pr`, met de tabel voor/na (voor: macOS-run 47819387532, 15 min; Windows-run 47833557261, 19 min).
