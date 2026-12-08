# Platformtests op Windows en macOS — implementatieplan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Windows en macOS draaien alleen de platformgevoelige Go-tests (een centrale lijst met een pin-test), Windows wordt een poort op elke PR en macOS één job vóór de release en na een merge naar `main`.

**Architecture:** `ci/platform-tests.sh` draagt drie lijsten (hele packages, gerichte packages, testnamen) en draait daarmee `go test` zonder `-race`; `--list <soort>` print een lijst voor de pin-test. `internal/repopins/platformtests_test.go` leidt uit de bronbestanden af wat platformgevoelig is en vergelijkt dat met de lijsten. De workflows roepen alleen het script aan; `ci/go-shard.sh`, `ci/measure-outcome.sh` en hun pins vervallen.

**Tech Stack:** bash, GitHub Actions, Go-tests in `internal/repopins` (stringchecks op workflowtekst, geen YAML-parser).

**Spec:** issue #779 (de sectie *Besluiten* is de spec); meetversie op `origin/fix-platform-test-spike` (niet mergen), commit `cf9108ced`.

## Global Constraints

- Geen `-race` op Windows en macOS; Linux (`ci.yml`) blijft ongewijzigd `-race ./...` draaien.
- Windows: `hooks`, `tests-platform`, `tests-e2e` op elke PR die `cmd/**`, `internal/**`, `pack/**`, `e2e/**`, `go.mod` of `go.sum` raakt, zonder `continue-on-error`.
- macOS: één job met platformtests, e2e en `pack-python` na elkaar; `release.yml` wacht erop; ook na een push naar `main`; niet per PR naar `main`.
- Weg: `ci/go-shard.sh`, matrix `tests`, `tests-pwsh`, `summary`, en hun pins.
- Workflowcommentaar, scriptcommentaar en testnamen in het Engels; commits, changelog-fragment en PR in het Nederlands.
- Elke nieuwe pin-test opent met `// A production change that fails this test: …`.
- Geen dispatcher/`tick`/`serve`-tests op Windows of macOS (milestone-no-go): `internal/workplace/local` en `internal/dispatch` horen niet in de lijst.
- Voor elke commit: `[test_gate] command` uit `lighthouse.toml` en `lighthouse imports check`.

## Besluiten die dit plan vastlegt

1. **Wat platformgevoelig is, voor de pin.** Een bronbestand (geen `_test.go`) met naam `*_windows.go`, `*_darwin.go` of `*_unix.go` maakt zijn package platformgevoelig. Een testbestand is platformgevoelig als zijn naam eindigt op `_windows_test.go`, `_darwin_test.go` of `_unix_test.go`, **of** als zijn `//go:build`-regel `windows`, `darwin` of `unix` *positief* vereist: een gebogen term (`!windows`, `!unix`) telt niet, en een regel die ook `linux` toelaat (`darwin || … || linux`) evenmin, want Linux draait dat bestand al. Zo blijven `internal/evidence`, `internal/prbody`, `internal/repoidentity` (`//go:build !windows`) en `internal/usage/codex_proc_test.go` (`darwin || … || linux`) buiten de lijst. Die tweede vorm vangt `internal/gitinvocations/windows_test.go` en `internal/hookcheck/smoke_unix_test.go`, die anders nergens op Windows draaien. `_linux.go` en `_other.go` tellen niet: Linux dekt ze, of ze hebben een tegenhanger die wel telt.
2. **Testnamen zijn prefixen.** De `-run`-regex is `^(<naam>|<naam>…)`, zonder `$`, zoals in de spike: `TestUsageGate` selecteert de familie `TestUsageGate*`. De pin eist dat elke naam prefix is van minstens één `func Test…` in een gericht package.
3. **macOS na een push faalt zichtbaar, maar blokkeert niets.** Geen `continue-on-error`: een rode run op een `main`-commit is de waarschuwing, en geen workflow of regel wacht op die run. `release.yml` roept de workflow via `workflow_call` aan en blijft erop wachten.
4. **Paden.** Windows PR- en push-trigger delen één lijst: `cmd/**`, `internal/**`, `pack/**`, `e2e/**`, `go.mod`, `go.sum`, `ci/windows-measure.sh`, `ci/platform-tests.sh`, `.github/workflows/windows-measure.yml`. macOS-push gebruikt dezelfde lijst zonder `ci/windows-measure.sh` en zonder `.github/workflows/windows-measure.yml`, en met `tests/pack/python/**`, `pyproject.toml`, `uv.lock` en `.github/workflows/macos.yml`. Het padfilter versmalt "na elke merge" uit het issue bewust: een merge buiten deze paden raakt geen platformcode.
5. **Windows-artefacten vervallen.** Zonder `summary` leest niemand de outcome-bestanden; de log van de job volstaat. `tests-e2e` verliest `mkdir measure`, `tee`, de outcome-stap en `upload-artifact`.

## Review Focus

1. **Een nieuw `_windows.go` in een package dat niet op de lijst staat** — de pin moet rood worden, niet de Windows-run groen blijven zonder die code te testen. Gedekt in Task 1 (`TestPlatformTestsCoverTaggedPackages`).
2. **Een hernoemde test die in de regex staat** — `go test -run` met een naam die niets matcht is groen (`no tests to run`); alleen de pin vangt het. Gedekt in Task 1 (`TestPlatformTestNamesExist`).
3. **Een rode platformtest halverwege de macOS-job** — e2e en `pack-python` moeten toch draaien, anders verbergt één rode stap de rest. Gedekt in Task 3 (`if: ${{ !cancelled() }}` op de latere stappen, gepind).
4. **Een fout in het script zelf (verkeerd package-pad)** — `go test` met een onbestaand pad faalt luid, maar het script moet die exit-code doorgeven en niet na de tweede `go test` op 0 eindigen. Gedekt in Task 1 (`TestPlatformTestsPackagesExist` en `rc`-afhandeling in het script).
5. **Een PR die alleen `e2e/**` of `pack/python/**` raakt** — de Windows-poort moet dan draaien; de huidige PR-trigger mist `e2e/**` en noemt alleen `pack/core/**` en `pack/powershell/**`. Gedekt in Task 2 (`TestWindowsGateTriggers`).

---

### Task 1: `ci/platform-tests.sh` en zijn pin

**Files:**
- Create: `ci/platform-tests.sh` (executable, `git add --chmod=+x`)
- Create: `internal/repopins/platformtests_test.go`

**Interfaces:**
- Produces: `ci/platform-tests.sh` zonder argumenten draait `go test -shuffle=on -count=1 <whole…>` en daarna `go test -shuffle=on -count=1 -run '^(<names>)' <targeted…>`, beide ook na een rode eerste, en eindigt 1 als een van beide rood was. `ci/platform-tests.sh --list whole|targeted|tests` print die lijst, één per regel (packages als `./internal/<naam>/`), exit 0. Onbekend argument: exit 2 met de naam op stderr.
- Produces: Go-helpers in `platformtests_test.go`: `runPlatformTests(t *testing.T, args ...string) (stdout, stderr string, code int)` (zelfde vorm als `runGoShard`, roept `bash ci/platform-tests.sh` aan) en `platformList(t *testing.T, kind string) []string` (faalt bij exit ≠ 0). Gebruikt de bestaande `needTools`, `repoRoot`, `read`, `assertTrackedExecutable`; niets uit `goshard_test.go`, zodat Task 4 dat bestand zonder verhuizing weghaalt.

- [ ] **Step 1: Schrijf de pin-tests**

In `internal/repopins/platformtests_test.go`:

- `TestPlatformTestsCoverTaggedPackages`: loop `internal/` en `cmd/` door (`filepath.WalkDir` vanaf `repoRoot`); elk package-dir met een niet-testbestand `*_windows.go`, `*_darwin.go` of `*_unix.go` moet als `./<dir>/` voorkomen in `whole ∪ targeted`. Foutmelding noemt het package en het bestand.
- `TestPlatformTestNamesExist`: verzamel per gericht package alle `^func (Test\w+)\(` uit alle `*_test.go` (ongeacht build tag); elke naam uit `--list tests` moet prefix zijn van minstens één. Foutmelding noemt de naam.
- `TestPlatformTaggedTestsAreSelected`: elk testbestand dat volgens besluit 1 platformgevoelig is (naam-suffix, of eerste `//go:build`-regel die `windows`, `darwin` of `unix` positief vereist: de regel wordt als boolean-uitdrukking gelezen, term voor term; een term met `!` ervoor telt niet, en een regel met een `linux`-term telt niet; geen kale `\b`-regex), ligt in een heel package, of in een gericht package waar elke `func Test…` erin een naam uit `--list tests` als prefix heeft, en dat package heeft minstens één zo'n gekozen `func Test…` (een bestand met alleen hulpfuncties slaagt niet vacuüm). Bestand in een package dat in geen van beide lijsten staat: fout met bestandsnaam.
- `TestPlatformTestsPackagesExist`: elk item van `whole` en `targeted` is een bestaande map met minstens één `_test.go`; `whole ∩ targeted` is leeg.
- `TestPlatformTestsRunsWithoutRace`: de scripttekst (zonder commentaarregels) bevat geen `-race` en bevat `-shuffle=on`.
- `TestPlatformTestsScriptIsTrackedExecutable`: `assertTrackedExecutable(t, "ci/platform-tests.sh")`.
- `TestPlatformTestsListRejectsUnknownKind`: `--list nope` geeft exit ≠ 0 en `nope` op stderr.

- [ ] **Step 2: Draai ze en zie ze falen**

Run: `go test -shuffle=on -run 'TestPlatform' ./internal/repopins/`
Expected: FAIL, `COULD NOT CHECK` of exit-fout: `ci/platform-tests.sh` bestaat niet.

- [ ] **Step 3: Schrijf `ci/platform-tests.sh`**

Begin bij de spike (`git show origin/fix-platform-test-spike:ci/platform-tests.sh`), herschreven met bash-arrays `whole=(…)`, `targeted=(…)`, `tests=(…)`, `set -uo pipefail`, en een `case "${1:-}"` voor `--list`. Header-commentaar: waarom alleen platformgevoelig (#779), waarom geen `-race`, en dat `internal/repopins/platformtests_test.go` de lijst bewaakt. Startlijsten uit de spike plus wat de pin eist:

- `whole`: `flock stubbin bashwrites config checkpointscan deadline procrun runs shellcmd`
- `targeted`: `cli hooks pusher scheduled codelang hookcheck commitgate worktreeaudit gitinvocations`
- `tests`: de namen uit de spike plus `TestFindWindowsCwd TestRepoOfWindowsPath TestExistingAncestorStopsAtTheDriveRoot`.

Laat de pin de lijst bepalen: voeg toe wat hij noemt, tot hij groen is. Verwacht dat `internal/evidence`, `internal/prbody`, `internal/repoidentity` en `internal/usage` er niet door in een lijst komen (hun tags zijn negatief of laten Linux toe); noemt de pin ze wel, dan is de tag-regel fout, niet de lijst. Een package dat de pin noemt en dat klein is of geheel platformcode bevat, gaat in `whole`; anders in `targeted` met de namen van de tests die de platformcode raken.

- [ ] **Step 4: Draai de pins en het script op Linux**

Run: `go test -shuffle=on -run 'TestPlatform' ./internal/repopins/ && ci/platform-tests.sh`
Expected: PASS; het script eindigt met exit 0 en draait elk package uit beide lijsten (geen `no test files` voor een `whole`-package).

- [ ] **Step 5: Mutatiecheck**

Haal tijdelijk `shellcmd` uit `whole` → `TestPlatformTestsCoverTaggedPackages` rood met `internal/shellcmd`. Hernoem tijdelijk `TestAbsFileWindows` in de lijst naar `TestAbsFileWindowz` → `TestPlatformTestNamesExist` rood. Zet beide terug.

- [ ] **Step 6: Commit**

```bash
git add --chmod=+x ci/platform-tests.sh
git add internal/repopins/platformtests_test.go
git commit -m "test(ci): ci/platform-tests.sh kiest de platformgevoelige Go-tests, met pin (#779)"
```

### Task 2: Windows wordt een poort

**Files:**
- Modify: `.github/workflows/windows-measure.yml` (header L1–10, triggers L13–38, jobs `tests` L86–138, `tests-pwsh` L140–174, `tests-e2e` L176–208, `summary` L212–250)
- Modify: `internal/repopins/workflows_test.go` (`TestWindowsMeasureTestsSplit` L700–735 vervangen)

**Interfaces:**
- Consumes: `ci/platform-tests.sh` uit Task 1.

- [ ] **Step 1: Vervang de pin**

Haal `TestWindowsMeasureTestsSplit` weg. Nieuw:

- `TestWindowsGate`: `jobs(stripComments(...windows-measure.yml))` heeft precies de jobs `hooks`, `tests-platform`, `tests-e2e`. Geen job bevat `continue-on-error`, `if: github.event_name != 'pull_request'` of `-race`. `tests-platform` bevat `run: ci/platform-tests.sh` en `shell: bash`; `tests-e2e` bevat `go test -shuffle=on -tags e2e ./e2e/` en `astral-sh/setup-uv@`.
- `TestWindowsGateTriggers`: in `onBlock` staan onder `pull_request: paths:` én onder `push: paths:` elk van `cmd/**`, `internal/**`, `pack/**`, `e2e/**`, `go.mod`, `go.sum`, `ci/platform-tests.sh`, `ci/windows-measure.sh`, `.github/workflows/windows-measure.yml`; geen van beide noemt `ci/go-shard.sh` of `ci/measure-outcome.sh`.

- [ ] **Step 2: Zie ze falen**

Run: `go test -shuffle=on -run 'TestWindowsGate' ./internal/repopins/`
Expected: FAIL (job `tests` en `summary` bestaan nog; `e2e/**` ontbreekt in de PR-paden).

- [ ] **Step 3: Pas de workflow aan**

Spike-diff als basis voor de jobs. `tests-platform` en `tests-e2e` zonder `if`; `tests-e2e` zonder `continue-on-error`, `mkdir`, `tee`, outcome-stap en upload. Behoud in beide de autocrlf-stappen met één verwijzing naar het commentaar bij `hooks`. Triggers volgens besluit 4. Herschrijf de header: drie jobs, alle drie een poort op elke PR met die paden; waarom alleen platformgevoelig (procesopstart op Windows, #779; spike-meting 3:23 wandklok); git- en cli-logica bewijst Linux.

- [ ] **Step 4: Groen**

Run: `go test -shuffle=on ./internal/repopins/`
Expected: PASS (`goshard_test.go` blijft groen zolang `ci/go-shard.sh` bestaat; Task 4 haalt beide weg).

- [ ] **Step 5: Commit**

```bash
git add .github/workflows/windows-measure.yml internal/repopins/workflows_test.go
git commit -m "ci(windows): poort op elke PR met hooks, platformtests en e2e (#779)"
```

### Task 3: macOS wordt één job

**Files:**
- Modify: `.github/workflows/macos.yml`
- Modify: `internal/repopins/workflows_test.go` (`TestEveryMacOSGoTestHasGateFlags` L101–105, `TestGoTestShardsMatchScript` L142–167, `TestMacOSPackPythonIsOnePytestRun` L169–182, `matrixShards` en `shardLine` L107–140)
- Modify: `internal/repopins/release_test.go` (`TestMacOSGateTriggers` L432–440)

**Interfaces:**
- Consumes: `ci/platform-tests.sh` uit Task 1. `release.yml` roept `./.github/workflows/macos.yml` aan; de job-id `macos` in `release.yml` blijft, dus `TestReleaseWaitsForMacOS` blijft ongewijzigd.

- [ ] **Step 1: Vervang de pins**

- Haal `TestEveryMacOSGoTestHasGateFlags`, `TestGoTestShardsMatchScript`, `matrixShards` en `shardLine` weg.
- `TestMacOSIsOneJob` (vervangt `TestMacOSPackPythonIsOnePytestRun`): macos.yml heeft precies één job, `platform`, zonder `strategy:`, `matrix`, `LIGHTHOUSE_PYTEST_SHARD` of `-race`. Zijn stappen bevatten, in deze volgorde (index in de jobtekst oplopend): `run: ci/platform-tests.sh`, `go test -shuffle=on -tags e2e ./e2e/ -v`, `uv run pytest -n auto tests/pack/python/`. De e2e- en pytest-stap hebben elk `if: ${{ !cancelled() }}` (Review Focus 3). `goTestCommands(t, "macos.yml")` geeft precies één regel.
- `TestMacOSGateTriggers`: behoud `workflow_call`, `workflow_dispatch` en `pull_request` naar `release/**`; vervang `mustNotContain(… "push", …)` door een match op `push:\s*\n\s+branches: \[main\]` en blijf `schedule` verbieden. Pas het commentaar erboven aan: na een merge naar `main` een waarschuwing, geen PR naar `main`.

- [ ] **Step 2: Zie ze falen**

Run: `go test -shuffle=on -run 'TestMacOS' ./internal/repopins/`
Expected: FAIL (drie jobs, geen `push`).

- [ ] **Step 3: Pas de workflow aan**

Eén job `platform`, `runs-on: macos-latest`, `timeout-minutes: 25`. Stappen: checkout (met `ref: ${{ inputs.ref || github.sha }}`), setup-go, setup-uv, `uv sync --locked`, `ci/platform-tests.sh` (`shell: bash`), e2e, pytest; de laatste twee met `if: ${{ !cancelled() }}`. Trigger `push: branches: [main]` met de paden van besluit 4. Herschrijf de header: één job omdat macOS-runners schaars zijn (spike: één job tegelijk, 15 min wachten); poort vóór de release (#337); na een merge naar `main` een waarschuwing die niets blokkeert; geen PR naar `main`. Commentaar bij de job: gemeten in de spike `go-e2e` 3:44 en `pack-python` 2:25–3:33.

- [ ] **Step 4: Groen**

Run: `go test -shuffle=on ./internal/repopins/`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add .github/workflows/macos.yml internal/repopins/workflows_test.go internal/repopins/release_test.go
git commit -m "ci(macos): één job met platformtests, e2e en pack-python, ook na een merge (#779)"
```

### Task 4: Shards en summary weg, docs bij

**Files:**
- Delete: `ci/go-shard.sh`, `ci/measure-outcome.sh`, `internal/repopins/goshard_test.go`
- Modify: `docs/releasing.md:107-114`, `docs/host-assumptions.md:53`, `docs/architecture/product.md:55-56`, `internal/commitgate/pwsh_test.go:15`
- Create: `changelog.d/issue-779-platformtests.md`

**Interfaces:**
- Consumes: als Task 1 `goList` of de exec-helper uit `goshard_test.go` hergebruikt, staan die nu in `platformtests_test.go`.

- [ ] **Step 1: Verwijder**

`git rm ci/go-shard.sh ci/measure-outcome.sh internal/repopins/goshard_test.go`. Daarna `git grep -n 'go-shard\|measure-outcome\|shardNames\|matrixShards' -- ':!CHANGELOG.md' ':!changelog.d' ':!docs/developer/planning'` geeft niets.

- [ ] **Step 2: Docs**

- `docs/releasing.md`: `macos.yml` draait de platformgevoelige Go-tests (`ci/platform-tests.sh`), e2e en `pack-python` in één job, ook na een merge naar `main`; geen "race tests".
- `docs/host-assumptions.md:53`: de rij noemt de jobs `tests-platform` en `tests-e2e` (geen shards, geen `summary`) en dat alleen platformgevoelige tests op Windows draaien; de rest bewijst Linux (#779).
- `docs/architecture/product.md:55`: `windows-measure.yml` is de Windows-poort (hooks, platformtests, e2e); `:56`: macOS-tests waar een release op wacht, en een waarschuwing na een merge.
- `internal/commitgate/pwsh_test.go:15`: `go test ./...` → `ci/platform-tests.sh`.
- `changelog.d/issue-779-platformtests.md`, vorm van `issue-731-go-tests-in-shards.md`, `type: changed`: Windows en macOS draaien alleen de platformgevoelige Go-tests; Windows is een poort op elke PR, macOS één job vóór de release en na een merge naar `main`.

- [ ] **Step 3: Volle gate**

Run: `go test -race -shuffle=on ./...`, dan `lighthouse imports check`, dan `ci/platform-tests.sh`. (De commit gate draait `[test_gate] command` uit `lighthouse.toml` alleen op de packages van de commit; hier hele suite, omdat pins over het hele repo kijken.)
Expected: alles groen.

- [ ] **Step 4: Commit**

```bash
git add -A ci internal/repopins docs changelog.d internal/commitgate/pwsh_test.go
git commit -m "ci: go-shard, measure-outcome en de Windows-summary vervallen (#779)"
```

### Task 5: Meten op de branch

Geen code; levert het laatste AC.

- [ ] **Step 1:** Push de branch en open de PR via `/lighthouse-write-pr`. In een controller-run blokkeert `workflow-push-gate` de push, want de branchrange raakt `.github/workflows/`: post dan de handoff `next: push-workflows` en laat de workflow-pusher pushen; ga daarna verder met de PR. De PR-body wordt na Step 3 bijgewerkt met de run-ID's en wandklok (eerst `Refs #779 — <reden>` met de criteria die al bewezen zijn). De PR start `windows-measure.yml` (paden geraakt).
- [ ] **Step 2:** Start `macos.yml` met de hand op de branch: `gh workflow run macos.yml --ref issue-779-platformtests`.
- [ ] **Step 3:** Noteer van beide runs de wandklok (eerste job-start tot laatste job-einde, plus wachttijd op een runner apart) en de run-ID's in de PR-body. Een rode platformtest op Windows of macOS: repareer per klasse, of `skipOnWindows` met een issue (milestone-no-go: geen skip zonder issue).
