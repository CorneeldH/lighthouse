# Vijandige TMPDIR: macOS- en Windows-padfouten al op Linux vangen

Datum: 2026-12-06. Status: ontwerp, goedgekeurd; herzien na de plan-review (GOTMPDIR, omvang,
volgorde in vier PR's).

## Aanleiding

De vraag was of de Windows- en macOS-ondersteuning naar een eigen repository moet, omdat de tests
daar vaak rood zijn. Dat kan niet zinvol: er is geen aparte client. Windows en macOS draaien
dezelfde binary en pack; platformeigen code is klein (5 `_windows.go`-bestanden in de
productiecode, 1 `_darwin.go`). *(r1-f2)*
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

Een fout van de soort "pad via een symlink", "ongequote padnaam" of "pad als glob-patroon" wordt
rood op de PR die hem veroorzaakt, op Linux, zonder macOS- of Windows-runner.

Succes: de foutsoort van #398, #420, #503 en de rode releases van november kan niet meer groen op
`main` komen.

## Niet-doelen

- Windows-tests blokkerend maken, of macOS en Windows op de PR draaien (route B uit het gesprek).
  Dat besluit volgt later.
- De macOS-timeout (#571).
- De Windows-scheidingstekens `/` tegenover `\` (#568, deel 1). Die bestaan op Linux niet.
- Open bestanden die op Windows niet te verwijderen zijn (#569) en de quoting van `runPackHook` (#578).
- De Python-tests (`pytest`), de e2e-tests (`-tags e2e`, behalve §5) en de lokale test-gate.

## Anti-doelen

- Een test laten slagen door hem over te slaan (`t.Skip`) of door de vijandige `TMPDIR` voor die
  test terug te zetten. Dan meet de job niets meer.
- Een lintregel tegen een kale `t.TempDir()`. Die komt ruim 1400 keer voor in de tests en
  vergelijkt meestal geen paden; zo'n regel is vooral ruis.

## Aanpakken

1. **Vijandige tijdelijke map op Linux.** De Go-tests draaien met een tijdelijke map via een
   symlink, met een spatie en een backslash in de naam. Vangt ook gevallen die nog niemand kent.
   Vangt de scheidingstekens niet.
2. **Gedeelde helper plus lintregel.** Eén resolvende `TempDir`-helper, en een lint die het kale
   gebruik verbiedt. Veel ruis, en vangt alleen het patroon.
3. **1 als detector, gedeelde hulpmiddelen als middel.** Gekozen. De vijandige map vindt de
   fouten. Voor de reparatie zijn er gedeelde hulpmiddelen (een resolvende tempdir-helper, een
   glob met een letterlijke basismap) en quoting waar de code die verzuimt. Geen lintregel.

## Ontwerp

### 1. De vijandige map in CI

`testing.T.TempDir` maakt zijn map onder `GOTMPDIR` als die gezet is, anders onder `os.TempDir()`
(`TMPDIR`): zie `testing.go:1460` in Go 1.26. Beide variabelen wijzen dus naar de vijandige map.
Een proef toonde dat de Go-toolchain, ook met `-race`, zo'n `GOTMPDIR` aankan.

De jobs `go-test` en `secret-scan` in `.github/workflows/ci.yml` krijgen een stap vóór `go test`.
Die stap maakt een echte map en een symlink ernaar, met een spatie en een backslash in de naam
(bijvoorbeeld `$RUNNER_TEMP/real` en `$RUNNER_TEMP/lh link\x`). De `go test`-stap zelf krijgt
`TMPDIR` en `GOTMPDIR` op de symlink, als `env:` op die stap: de e2e-stap in `secret-scan` erft
ze niet. Een `env:`-waarde expandeert geen shellvariabelen, en in een dubbel-gequote YAML-scalar is
`\x` een escape: schrijf de waarde als `'${{ runner.temp }}/lh link\x'` (enkele quotes).
*(eigen keuze na spec-review, r1-f5)* De `go test`-regels blijven letterlijk gelijk, dus de pin in
`internal/repopins/workflows_test.go` blijft kloppen.

Een commentaar bij de stap noemt waarom de naam zo is, en verwijst naar dit document.

*Keuze van de ontwerper:* in de bestaande jobs, niet in een nieuwe. Dat kost geen extra minuten.
Een rode run is te herkennen aan `lh link\x` in het pad. `secret-scan` doet mee omdat de
gitleaks-tests in `internal/checkpointscan` en `internal/cli` alleen daar hard draaien
(`LIGHTHOUSE_REQUIRE_GITLEAKS=1`); in `go-test` slaan ze over.

### 2. Gedeelde hulpmiddelen

- **`testpath.RealTempDir(t testing.TB) string`** in `internal/testpath`: `t.TempDir()` met de
  symlinks opgelost. Hij vervangt `resolvedTempDir` (`internal/agentaudit/sources_test.go`) en
  `realTempDir` (`internal/checkpointscan/ledger_test.go`).
- **Een glob met een letterlijke basismap**, voor code die nu `filepath.Glob` op een samengesteld
  pad doet. `filepath.Glob` leest ook het mapdeel als patroon; een `\`, `[` of `*` in de map breekt
  de match. De helper krijgt een basismap, die letterlijk blijft, en een relatief patroon met `/`
  als scheidingsteken, dat per segment matcht (bijvoorbeeld `fs.Glob` over `os.DirFS(base)`, met de
  resultaten terug onder `base`). Zo past ook een wildcard in een tussensegment
  (`skills/*/SKILL.md`, `*/skills`). Hij behoudt de semantiek van `filepath.Glob`: gesorteerde
  resultaten; een ontbrekende, onleesbare of niet-map-basis geeft nul matches zonder fout; alleen
  een ongeldig patroon geeft `ErrBadPattern`. `internal/workplace/transcript.go:104-106` rekent
  daarop: een sessie zonder `subagents/` is gewoon. *(eigen keuze na spec-review, r1-f1, r1-f3)*

  Er zijn negen zulke plekken in de productiecode van `internal/`: vijf kopieën van
  `subagents/*.jsonl` (`transcripts`, `hooks/permissioncheck`, `workplace/transcriptdelta`,
  `workplace/transcript`, `workplace/kennforge/mirror`), twee in `triage/judgment.go`
  (`skills/*/SKILL.md`), één in `pins/sources.go` (`*/skills`) en één in `usageguard/decide.go`
  (`*.done`). Alle negen gaan over. Testcode die zelf een samengesteld tempdir-pad globt (zoals
  `doneKeys` in `internal/usageguard/helpers_test.go:80`), gebruikt dezelfde helper; hij is dus
  ook vanuit tests te importeren. *(eigen keuze na spec-review, r1-f4)*

### 3. De fouten die de detector vindt

Een meting op `5f6084b7a` (`go test -count=1 ./...`, `TMPDIR` en `GOTMPDIR` op `lh link\x` via een
symlink) gaf **89 rode tests in 26 packages**. De vier foutsoorten, met voorbeelden uit die meting:

| Foutsoort | Voorbeelden | Reparatie |
|---|---|---|
| **Glob op een samengesteld pad** | `transcripts`, `workplace` (delta, kennforge, local), `nodeserve`, `pins.TestFindSourcePins_*`, `triage.TestCatalog`, `usageguard` (`*.done`), `hooks.TestPermissionNewestToolUse` | de glob uit §2 |
| **Ongequote padnaam in shell** | stub-`claude` in `cli.TestClassifyAnswer*` en `TestExecJudge*` (`syntax error near unexpected token`), stubs in `pusher` en `scheduled` die naar `$DIR/stdin` of `args` schrijven, `deadline`, `commitgate` (`'…/lh' does not exist yet`), `checkpointscan` (`strings.Fields` op de args) | quote het pad, in de test of in de productiecode |
| **Pad in JSON of gitconfig zonder escaping** | `commitgate.TestMovedReadsAPythonWrittenMarker` en `usageguard.TestSpeechFixtures` (`invalid character 'x' in string escape code`), `pins` en `pins/lane` (`bad config line`) | `json.Marshal`/`strconv.Quote`, of quoting volgens het gitconfig-formaat |
| **Pad via een symlink** | `cli.TestCollectFindsWorktreeTranscripts`, `agentaudit`, `bashwrites` (`roots = …/real/…`), `history`, `cli.TestLevelNotes*` | `testpath.RealTempDir`, of de productiecode vergelijkt opgeloste paden |

De indeling per test is een eerste lezing van de eerste foutregel. De bouwer stelt per PR vast
welke tests bij die PR horen.

Per rode test geldt de reparatie die bij de oorzaak hoort:

- **De test verwacht een niet-opgelost pad:** `testpath.RealTempDir`.
- **De productiecode zet een pad ongequote in een shell-commando, JSON of config:** repareer de
  productiecode. Dat is een echte fout, ook op macOS of Windows met een spatie in de
  gebruikersnaam.
- **De test zet zelf een pad ongequote in een fixture, stub of commando:** repareer de test.
- **De productiecode gebruikt een pad als glob-patroon:** de glob uit §2.
- **De test globt zelf een samengesteld tempdir-pad:** ook de glob uit §2.

*Keuze van de ontwerper:* weigert een extern hulpmiddel (git, gitleaks, een script) zelf een
spatie of backslash, en is het in onze code niet te omzeilen, dan stopt het werk en komt de vraag
terug bij de opdrachtgever. Er komt geen `t.Skip` en geen uitzondering op de naam zonder dat
besluit.

### 4. go-standard: drie valkuilen

Onder *Known pitfalls* van `pack/go/skills/go-standard/` (de varianten `claude` en `agents`) komen
deze regels erbij, in het Engels:

- Op macOS ligt `t.TempDir()` onder `/var`, een symlink naar `/private/var`. Resolve het pad
  (`filepath.EvalSymlinks`) als je het vergelijkt met wat `git` of de code teruggeeft.
- Een pad in een shell-commando of in JSON moet gequote worden: het kan een spatie of, op
  Windows, backslashes bevatten.
- `filepath.Glob` leest de hele string als patroon, ook het mapdeel. Een `\`, `[` of `*` in de map
  verandert de match. Houd het mapdeel letterlijk en glob alleen het deel eronder.

De regels zijn algemeen, voor elke Go-repo met de pack: geen naam van een lighthouse-helper of
-job. Omdat dit onder `pack/` valt: `go run ./cmd/lighthouse init --upgrade --yes`, en de
geïnstalleerde kopieën plus `.lighthouse/manifest.toml` committen.

### 5. Twee e2e-tests die een `CODEX_HOME` van buiten lezen (#650)

Issue #650 noemde twee e2e-tests die onder de vijandige map faalden en zonder slaagden:
`TestServeUsageE2E` (`codex.session.state = "stale", want not_measurable`) en
`TestUsageCodexNotMeasurableE2E` (`err = <nil>, want exit 1`). De vijandige map is niet de oorzaak.
Een meting op `de2e3758a` op 2026-12-08: met een gezette `CODEX_HOME` falen beide met precies die
regels, met en zonder vijandige map; zonder `CODEX_HOME` zijn ze in beide gevallen groen. De
eerdere meting liep dus in een omgeving met `CODEX_HOME`.

Het mechanisme: `cleanEnv()` in `e2e/e2e_test.go` geeft de hele omgeving door en filtert alleen
`LIGHTHOUSE_*` en `XDG_STATE_HOME`. Beide tests maken Codex onmeetbaar met een lege `HOME` en een
`PATH` zonder `codex`. Maar `NewCodexReader` (`internal/usage/codex.go`) leest bij een gezette
`CODEX_HOME` alleen die map en kijkt niet naar `HOME`; de test leest dan de echte Codex-data van
de ontwikkelaar.

**Reparatie:** `cleanEnv()` haalt ook `CODEX_HOME` weg, zodat elke e2e-test geïsoleerd is van de
Codex-home van de ontwikkelaar. Een test in `e2e` zet `CODEX_HOME` met `t.Setenv` en eist dat
`cleanEnv()` hem niet bevat. De productiecode blijft zoals hij is: een gezette `CODEX_HOME` als
enige home is bedoeld gedrag.

Afgewogen: alleen de twee tests een eigen `CODEX_HOME` geven. Kleiner, maar de volgende e2e-test
die Codex onmeetbaar wil hebben, loopt in dezelfde val. *Keuze van de gebruiker:* `cleanEnv()`.

## Volgorde: vier PR's

De gebruiker koos voor kleine PR's per foutsoort, met de CI-job als laatste. Elke PR is op zich
te reviewen en te mergen, laat `main` groen en heeft een eigen fragment in `changelog.d/`.

1. **Glob.** De glob uit §2 en de negen plekken. Klaar als de glob-tests uit de meting groen zijn
   onder de vijandige map.
2. **Quoting.** Ongequote padnamen in shell, JSON en gitconfig, in tests en productiecode. Klaar
   als die tests groen zijn onder de vijandige map.
3. **Symlinks en de rest.** `testpath.RealTempDir`, de twee lokale kopieën weg, de
   symlinkgevallen en wat na PR 1 en 2 nog rood is, en `CODEX_HOME` uit `cleanEnv()` (§5). Klaar
   als `go test ./...`, de gitleaks-tests en `go test -tags e2e ./e2e/` helemaal groen zijn onder
   de vijandige map. *(Meting 2026-12-08 op `de2e3758a`: de symlinkgevallen waren al groen; over
   bleven `RealTempDir` en §5.)*
4. **Het net dicht.** De CI-stappen uit §1, de valkuilen uit §4. Bewijs in de PR-body: een
   wegwerptest die `t.TempDir()` vergelijkt met `git rev-parse --show-toplevel` is rood onder de
   vijandige map en groen zonder. De test komt niet in de repo.

Na PR 4 vangt CI de foutsoort op elke PR. Tussen PR 1 en PR 4 kan er een nieuwe fout bijkomen;
PR 3 en 4 meten daarom op de dan actuele `main`.

## Klaar wanneer

- `go-test` en `secret-scan` in `ci.yml` draaien met de vijandige `TMPDIR` en `GOTMPDIR` en zijn
  groen.
- Het bewijs uit PR 4 staat in de PR-body.
- `resolvedTempDir` en `realTempDir` bestaan niet meer; geen productiecode doet `filepath.Glob`
  op een samengesteld pad.
- De drie valkuilen staan in go-standard, en de geïnstalleerde kopie is bijgewerkt.

## Aan de bouwer

- De oorzaak en reparatie per rode test, en welke PR hem oplost.
- Of de 36 losse `filepath.EvalSymlinks(t.TempDir())` in de tests ook naar de helper gaan. Dat is
  geen eis.
- De exacte naam van de symlink, zolang er een spatie en een backslash in staan; testmappen in
  nieuwe tests die ook op Windows draaien, bevatten geen `\` of `*`.
