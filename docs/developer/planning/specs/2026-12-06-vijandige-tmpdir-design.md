# Vijandige TMPDIR: macOS- en Windows-padfouten al op Linux vangen

Datum: 2026-12-06. Status: ontwerp, ter goedkeuring.

## Aanleiding

De vraag was of de Windows- en macOS-ondersteuning naar een eigen repository moet, omdat de tests
daar vaak rood zijn. Dat kan niet zinvol: er is geen aparte client. Windows en macOS draaien
dezelfde binary en pack; platformeigen code is klein (7 `_windows.go`-bestanden, 1 `_darwin.go`).
De fouten zitten in gedeelde code en tests die van Linux uitgaan.

Het rood komt laat. `macos.yml` draait niet op een PR maar als poort in `release.yml`; de
Windows-tests draaien na een merge als meting. Een test die op macOS faalt, komt dus groen op
`main` en blokkeert pas de release, dagen later en vaak samen met andere.

Twee soorten macOS-rood bij de release (laatste 30 runs van `release.yml`):

- **Geannuleerd (21 runs):** `macos / go-test` loopt over zijn `timeout-minutes: 10`. Dat is #571.
- **Rood (7 runs):** echte testfouten. Ze komen steeds terug in dezelfde vorm. `t.TempDir()` ligt op
  macOS onder `/var/folders/…` en `/var` is een symlink naar `/private/var`. `git` en de code
  geven het opgeloste pad, de test verwacht het niet-opgeloste. Voorbeeld:
  `TestCollectFindsWorktreeTranscripts` (24 en 25 november). Eerder gerepareerd in #398, #420 en #503.

## Doel

Een fout van de soort "pad via een symlink" of "ongequote padnaam" wordt rood op de PR die hem
veroorzaakt, op Linux, zonder macOS- of Windows-runner.

Succes: de foutsoort van #398, #420, #503 en de rode releases van november kan niet meer groen op
`main` komen.

## Niet-doelen

- Windows-tests blokkerend maken, of macOS en Windows op de PR draaien (route B uit het gesprek).
  Dat besluit volgt later.
- De macOS-timeout (#571).
- De Windows-scheidingstekens `/` tegenover `\` (#568, deel 1). Die bestaan op Linux niet.
- Open bestanden die op Windows niet te verwijderen zijn (#569) en de quoting van `runPackHook` (#578).
- De Python-tests (`pytest`), de e2e-tests (`-tags e2e`) en de lokale test-gate.

## Anti-doelen

- Een test laten slagen door hem over te slaan (`t.Skip`) of door de vijandige `TMPDIR` voor die
  test terug te zetten. Dan meet de job niets meer.
- Een lintregel tegen een kale `t.TempDir()`. Die komt 1384 keer voor in de tests en vergelijkt
  meestal geen paden; zo'n regel is vooral ruis.

## Aanpakken

1. **Vijandige `TMPDIR` op Linux.** De Go-tests draaien met een `TMPDIR` die via een symlink loopt
   en een spatie en een backslash in de naam heeft. Vangt ook gevallen die nog niemand kent.
   Vangt de scheidingstekens niet.
2. **Gedeelde helper plus lintregel.** Eén resolvende `TempDir`-helper, en een lint die het kale
   gebruik verbiedt. Veel ruis, en vangt alleen het patroon.
3. **1 als detector, een gedeelde helper als middel.** Gekozen. De vijandige `TMPDIR` vindt de
   fouten. Voor de reparatie is er één gedeelde, resolvende helper, en de quoting van paden waar
   de code dat verzuimt. Geen lintregel.

## Ontwerp

### 1. De vijandige `TMPDIR` in CI

De job `go-test` in `.github/workflows/ci.yml` krijgt een stap vóór `go test`. Die stap maakt een
echte map en een symlink ernaar, met een spatie en een backslash in de naam (bijvoorbeeld
`$RUNNER_TEMP/real` en `$RUNNER_TEMP/lh link\x`). Daarna draait `go test -race -shuffle=on ./...`
ongewijzigd, met:

- `TMPDIR` op de symlink. `t.TempDir()` en `os.MkdirTemp("", …)` volgen `TMPDIR`;
- `GOTMPDIR` op een gewone map, zodat de Go-toolchain zelf niet door de naam struikelt.

Een commentaar bij de stap noemt waarom de naam zo is, en verwijst naar dit document.

*Keuze van de ontwerper:* in de bestaande job, niet in een nieuwe. Dat kost geen extra minuten.
Een rode run is te herkennen aan `lh link\x` in het pad. De `go test`-regel blijft letterlijk
gelijk, dus de pin in `internal/repopins/workflows_test.go` blijft kloppen.

### 2. Eén gedeelde helper: `testpath.RealTempDir`

`internal/testpath` krijgt `RealTempDir(t testing.TB) string`: `t.TempDir()` met de symlinks
opgelost (`filepath.EvalSymlinks`), en een `t.Fatal` bij een fout. De doc-comment noemt het
macOS-geval (`/var` → `/private/var`) en wanneer je hem gebruikt: als de test een pad vergelijkt
met wat `git` of de code teruggeeft.

De twee lokale kopieën verdwijnen en gebruiken voortaan de helper: `resolvedTempDir` in
`internal/agentaudit/sources_test.go` en `realTempDir` in `internal/checkpointscan/ledger_test.go`.

### 3. De fouten die de detector vindt

Een schone meting op `3bc41075c` (`go test -shuffle=on ./...` zonder `-race`, met gitleaks
geïnstalleerd) gaf 3 rode tests. Alle drie slagen ze met een gewone `TMPDIR`:

- `checkpointscan.TestScanBlobsCallsGitleaksDirWithTheOriginalFlags`: de test splitst de
  argumenten met `strings.Fields` en breekt op de spatie in het pad.
- `cli.TestTriageJudgesInExport`: vermoedelijk `filepath.Glob(filepath.Join(skillDir, …))` in
  `internal/triage/judgment.go:111`. De `\` in de mapnaam werkt daar als glob-escape.
- `workplace/kennforge.TestTranscriptSoftwareFromTheContainer`: vermoedelijk hetzelfde
  glob-probleem in `internal/transcripts/transcripts.go:61`.

Een eerdere meting met 70 rode tests draaide in een vervuilde hoofdcheckout (`unknown directory
lib/` in `pack/core`) en telt niet.

Per rode test de oorzaak, en de reparatie die erbij hoort:

- **De test verwacht een niet-opgelost pad:** gebruik `testpath.RealTempDir`.
- **De productiecode zet een pad ongequote in een shell-commando, JSON of config:** repareer de
  productiecode (quote, of `json.Marshal`/`strconv.Quote`). Dat is een echte fout, ook op
  macOS of Windows met een spatie in de gebruikersnaam.
- **De test zet zelf een pad ongequote in een fixture of commando:** repareer de test.
- **De productiecode gebruikt een pad als glob-patroon** (`filepath.Glob` op een `Join` met een
  map): escape het mapdeel, of lees de map met `os.ReadDir` en match alleen de naam.

*Keuze van de ontwerper:* weigert een extern hulpmiddel (git, gitleaks, een script) zelf een
spatie of backslash, en is het in onze code niet te omzeilen, dan stopt het werk en komt de vraag
terug bij de opdrachtgever. Er komt geen `t.Skip` en geen uitzondering op de naam zonder dat
besluit.

### 3b. Ook de job `secret-scan`

De gitleaks-tests in `internal/checkpointscan` en `internal/cli` slaan over in `go-test`, omdat
gitleaks daar niet staat. Ze draaien hard in de job `secret-scan` (`LIGHTHOUSE_REQUIRE_GITLEAKS=1`).
*Keuze van de ontwerper:* die job krijgt dezelfde vijandige `TMPDIR` en `GOTMPDIR`, anders kan de
foutsoort via die tests alsnog groen op `main` komen. De `go test`-regels blijven letterlijk
gelijk.

### 4. go-standard: drie valkuilen

Onder *Known pitfalls* van `pack/go/skills/go-standard/` (de varianten `claude` en `agents`) komen
deze regels erbij:

- Op macOS ligt `t.TempDir()` onder `/var`, een symlink naar `/private/var`. Resolve het pad
  (`filepath.EvalSymlinks`) als je het vergelijkt met wat `git` of de code teruggeeft.
- Een pad in een shell-commando of in JSON moet gequote worden: het kan een spatie of, op
  Windows, backslashes bevatten.
- *Keuze van de ontwerper, uit de meting:* `filepath.Glob` leest de hele string als patroon, ook
  het mapdeel. Een `\`, `[` of `*` in de map verandert de match. Escape het mapdeel, of glob
  alleen de naam.

De regels zijn algemeen, voor elke Go-repo met de pack: geen naam van een lighthouse-helper of
-job. Omdat dit onder `pack/` valt: `go run ./cmd/lighthouse init --upgrade` en de geïnstalleerde
kopie committen.

### 5. Changelog

Een fragment in `changelog.d/`.

## Klaar wanneer

- `go-test` en `secret-scan` in `ci.yml` draaien met de vijandige `TMPDIR` en zijn groen.
- Een proef bewijst dat de job de foutsoort vangt: een test die `t.TempDir()` vergelijkt met
  het pad dat `git rev-parse --show-toplevel` teruggeeft, is rood in die job. De proef komt niet
  in de repo; het bewijs staat in de PR-body.
- `resolvedTempDir` en `realTempDir` bestaan niet meer.
- De drie valkuilen staan in go-standard, en de geïnstalleerde kopie is bijgewerkt.

## Aan de bouwer

- De oorzaak en reparatie per rode test.
- Of de 36 losse `filepath.EvalSymlinks(t.TempDir())` in de tests ook naar de helper gaan. Dat is
  geen eis.
- De exacte naam van de symlink, zolang er een spatie en een backslash in staan.
