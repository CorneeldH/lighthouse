# Complexiteitsschuld 6/6: de overige internal-packages onder de harde grens — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** Alle 38 functies in de 26 packages van dit deel komen op cyclomatisch ≤ 20 en cognitief ≤ 25, met ongewijzigd gedrag, zodat #384 de grens als poort kan aanzetten.

**Architectuur:** Pure refactors binnen één package per taak: een beslissing of een fase gaat naar een eigen helper in hetzelfde package (zie `lighthouse-go-standard` regel "deepen, don't split": geen `step1`/`step2` die lokale state doorgeven). Testfuncties met een fixture-lus worden hulpfuncties of `t.Run`-subtests met hetzelfde aantal cases. Eén commit per package.

**Tech stack:** Go, `golangci-lint` (versie in `.golangci-version`) met `gocyclo` en `gocognit`, `go test -race`.

**Spec:** geen aparte spec; het issue (#667) legt grens, lijst en acceptatiecriteria vast. De grens zelf komt uit #384 en staat niet in de repo.

## Globale randvoorwaarden

- Grens: cyclomatisch ≤ 20 en cognitief ≤ 25; een score gelijk aan de grens is groen.
- Geen `//nolint`, geen build-tag, geen wijziging in `.golangci.yml`.
- Geen test afgezwakt, overgeslagen of verwijderd. Het aantal uitgevoerde cases per fixture-test blijft gelijk (vergelijk `go test -v … | grep -c '^=== RUN'` voor en na, of `-json`).
- Publieke signaturen en foutmeldingen blijven ongewijzigd; alleen nieuwe, niet-geëxporteerde helpers in hetzelfde package. Alleen de 26 packages van dit deel worden aangeraakt.
- Artefacten (commitberichten, changelog, dit plan) in het Nederlands; Conventional Commits, scope = package.
- Vóór elke commit: `lighthouse imports check` naast `[test_gate] command` (de commit-test-gate draait die laatste zelf).

## Meetopstelling

Eenmalig, buiten de repo (het bestand mag niet gecommit worden):

```bash
S=<scratchpad>; cat > $S/complexity.yml <<'YML'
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
```

Meetcommando per package: `golangci-lint run -c $S/complexity.yml ./internal/<pkg>`.
Nulmeting van dit plan (38 bevindingen, 36 gocognit en 2 gocyclo): de tabel in het issue, plus twee die het issue niet noemt:

- `internal/kpi/classify_test.go:24` `TestClassifyParity`, gocyclo 22. Hoort bij taak `kpi`.
- `internal/protocol/artefact.go:120` `ParseArtefactMeta`, gocyclo 24. Hoort bij taak `protocol`.

`compileSet` staat in `internal/worktreeaudit/judge.go:259` (het issue zegt dit ook), niet in `collect.go`.

## Review Focus

- `hostconfig.LoadDispatch` (69) en `gitinvocations.TestFixtures` (122): bij herstructureren kan de volgorde van foutmeldingen of de volgorde van cases veranderen; de bestaande tests pinnen dat maar deels. Taak `hostconfig` en `gitinvocations` laten daarom eerst een karakteriseringstest schrijven waar de bestaande dekking de volgorde niet pint.
- `internal/gitpath/guard_test.go` scant andere packages op git-leesaanroepen buiten `gitpath`: een nieuwe helper met een git-aanroep kan die guard rood maken. Taak `gitpath` en elke taak die git aanroept draaien `go test ./internal/gitpath/...`.
- Fixture-tests (`gitinvocations`, `repoidentity`, `mdlinks`, `usage`): het aantal cases blijft gelijk na omzetting naar subtests.
- `hookcheck.TestSmokeRealPackAllOKOnLinux` hangt aan het platform: de taak draait hem op Linux en verandert niets aan zijn skip-voorwaarde.
- Parser/tokenizer-functies (`agentaudit.words`/`scan`, `automemory.tokenize`, `orderedjson.parseValue`, `cron.parseField`): randgevallen van de invoer (lege string, afgebroken quote, geneste waarde) moeten na de splitsing hetzelfde falen of slagen; taak voegt een tabeltest toe voor elk randgeval dat de bestaande tests niet raken.

---

## Werkwijze per taak (geldt voor taak 1 t/m 26)

Elke taak volgt dezelfde zes stappen. De taakkaarten hieronder geven alleen wat per package verschilt (functies, scores, richting).

- [ ] **Stap 1: Basislijn.** `go test -race ./internal/<pkg>/...` is groen; noteer het aantal cases (`go test -v ./internal/<pkg>/... 2>&1 | grep -c '^=== RUN'`) en bewaar de geordende lijst testnamen (`go test -json ./internal/<pkg>/... | jq -r 'select(.Action=="run") | .Test // empty'`). Meet met het meetcommando en bevestig dat precies de functies van de taakkaart gemeld worden.
- [ ] **Stap 2: Karakteriseer wat niet gepind is.** Voor elke functie van de kaart: bepaal welke takken de bestaande tests raken (`go test -coverprofile`, `go tool cover -func`). `coverprofile` meet alleen uitgevoerde statements, niet beide uitkomsten van een beslissing: inventariseer daarom per beslissing die de refactor verplaatst beide uitkomsten (waar/onwaar) en pin elke uitkomst die geen test raakt eerst met een test, die op de ongewijzigde code groen is. Bewijs de nieuwe test met een mutatiecheck (breek de verplaatste beslissing tijdelijk, test moet rood worden, herstel). Commit deze tests niet apart, maar in dezelfde commit als de refactor.
- [ ] **Stap 3: Refactor.** Haal per functie de beslissingen en fases naar benoemde, niet-geëxporteerde helpers in hetzelfde package (richting op de kaart). Vroege `return`s boven geneste `if`s; een `switch` of tabel waar een `if/else`-keten waarden afbeeldt. Testfuncties: het fixture-lichaam wordt een helper met `t *testing.T`, of een `t.Run(naam, …)` per case. Let op: gocognit telt een inline `func`-literal in de ouder mee; de score daalt pas als het lichaam van de closure naar een benoemde helper op package-niveau gaat die `t.Run` aanroept (`gitinvocations.TestFixtures` heeft al `t.Run` per fixture en scoort toch 122).
- [ ] **Stap 4: Meet.** `golangci-lint run -c $S/complexity.yml ./internal/<pkg>` geeft nul bevindingen, en de nieuwe helpers zelf blijven ook onder de grens.
- [ ] **Stap 5: Verifieer gedrag.** `go test -race ./internal/<pkg>/...` groen met hetzelfde aantal cases als stap 1 (of meer, door stap 2), en de geordende lijst fixture-subtestnamen uit stap 1 is na de refactor een deelreeks-gelijke: elke naam van vóór komt er na nog in voor, zodat een nieuwe karakteriseringstest geen verloren fixture-case maskeert; `go test -race ./internal/gitpath/...` bij een taak die een git-aanroep verplaatst (taken 4, 7, 26: de allowlist van `internal/gitpath/guard_test.go` is per bestand, houd de aanroep dus in het bestand waar hij nu staat); `GOOS=windows go vet ./internal/<pkg>/...` waar het package OS-gebonden bestanden heeft; `go test -race -tags e2e,canary ./internal/<pkg>/...` waar het package build-tag-bestanden heeft; `golangci-lint run ./internal/<pkg>/...` met de bestaande `.golangci.yml` blijft op nul; `lighthouse imports check`.
- [ ] **Stap 6: Commit.** `git add internal/<pkg>` en `git commit -m "refactor(<pkg>): <functies> onder de complexiteitsgrens (#667)"`.

---

## Taak 1: `agentaudit`

**Bestanden:** `internal/agentaudit/command.go` (+ bijbehorende `_test.go`).
**Functies:** `words` (`command.go:33`, cognitief 36), `scan` (`command.go:247`, cognitief 50).
**Richting:** beide zijn shell-achtige scanners met een grote toestandslus. Eigen type voor de scanstand (quote-niveau, huidig woord) met een methode per tekenklasse; de lus wordt een `switch` die naar die methoden gaat. Randgevallen die getest moeten zijn: afgebroken quote, escape aan het eind, lege invoer.
**Interfaces:** Produceert niets voor andere taken. Let op: `Collect` in `agentaudit/sources.go:44` is een andere functie met dezelfde naam als die van taak 26; geen naamconflict, andere packages.

## Taak 2: `automemory`

**Bestanden:** `internal/automemory/bashtargets.go`.
**Functies:** `tokenize` (`bashtargets.go:26`, 39).
**Richting:** zelfde techniek als taak 1: scanstand met een methode per tekenklasse. Dit is een tokenizer voor de `memory-gate`-hook: de bestaande tests voor schrijfdoelen blijven de bron van waarheid; voeg randgevalstests toe waar ze ontbreken.

## Taak 3: `checkinstr`

**Bestanden:** `internal/checkinstr/pairing.go`, `internal/checkinstr/mirrorcontent_test.go`.
**Functies:** `checkPairing` (`pairing.go:88`, 33), `TestMirrorContentUnreadable` (`mirrorcontent_test.go:94`, 43).
**Richting:** `checkPairing`: één helper per soort paring-overtreding, die elk een melding teruggeeft; de hoofdfunctie verzamelt ze in dezelfde volgorde als nu. `TestMirrorContentUnreadable`: opzet van de onleesbare situatie naar een helper, de assert-blokken naar `t.Run` per geval. Let op: de testhelper `words` in `size_test.go:11` heeft dezelfde naam als de productiefunctie van taak 1, andere package, geen conflict.

## Taak 4: `checkpointscan`

**Bestanden:** `internal/checkpointscan/push.go`, `internal/checkpointscan/scan.go`.
**Functies:** `push` (`push.go:129`, 43), `ScanBlobs` (`scan.go:385`, 40).
**Richting:** (taakstap 5 draait hier met `LIGHTHOUSE_REQUIRE_GITLEAKS=1`, anders slaan de gitleaks-tests zonder gitleaks over: `internal/checkpointscan/scan_gitleaks_test.go:17-21`.) `push`: splits per fase (selectie, aanroep, verwerking van de uitkomst) naar helpers die een resultaat teruggeven, geen gedeelde lokale state. `ScanBlobs`: de per-blob-afhandeling naar een helper; de lus wordt kort. Elke helper met een git-aanroep moet door `gitpath` (zie Review Focus).

## Taak 5: `cron`

**Bestanden:** `internal/cron/cron.go`.
**Functies:** `parseField` (`cron.go:70`, 31).
**Richting:** `parseField` knipt al op `parseValue` (`cron.go:115`); haal nu de lijst/stap/bereik-gevallen naar eigen helpers (`parseStep`, `parseRange`) met tabeltest per geval, inclusief `*/n`, `a-b/n`, `a,b` en buiten-bereik-fouten.

## Taak 6: `direction`

**Bestanden:** `internal/direction/direction.go`.
**Functies:** `Check` (`direction.go:199`, 48).
**Richting:** `Check` is geëxporteerd en heeft callers buiten het package: signatuur en volgorde van bevindingen blijven gelijk. Eén helper per controle-soort die zijn bevindingen teruggeeft; `Check` voegt ze samen in de huidige volgorde. Stap 2 pint die volgorde met een test voordat er iets verschuift.

## Taak 7: `gitinvocations`

**Bestanden:** `internal/gitinvocations/walk.go`, `internal/gitinvocations/fixtures_test.go`.
**Functies:** `commandStart` (`walk.go:210`, 31), `TestFixtures` (`fixtures_test.go:29`, 122).
**Richting:** `commandStart`: helper per begin-van-commando-teken. `TestFixtures` is de zwaarste (122): splits in een laadfunctie voor de fixtures, een helper die één fixture uitvoert, en een `t.Run` per fixture. Het aantal cases moet gelijk blijven, en de volgorde waarin fixtures lopen ook (stap 1 noteert beide). Dit package heeft maar één `t.Run` per bestand; houd de naamgeving van subtests gelijk aan wat een bestaande CI-selectie verwacht (`grep -rn gitinvocations .github docs` voor je een subtest-naam verandert).

## Taak 8: `gitpath`

**Bestanden:** `internal/gitpath/guard_test.go`.
**Functies:** `TestEveryGitPathReadUsesGitpath` (`guard_test.go:29`, 29).
**Richting:** de broncode-guard: haal de bestandswandeling en het patroonscannen naar twee helpers. De guard moet bewijzen dat hij vangt: voeg een tabeltest toe die een bron met een overtreding aanbiedt en een zonder, als die er nog niet is. Zonder dat is de refactor niet bewezen veilig.

## Taak 9: `hookcheck`

**Bestanden:** `internal/hookcheck/smoke_test.go`.
**Functies:** `TestPayloadPerEvent` (`smoke_test.go:197`, 26), `TestSmokeRealPackAllOKOnLinux` (`smoke_test.go:405`, 26).
**Richting:** beide zitten één punt boven de grens: één helper per test voor het opzetten, of `t.Run` per event. Verander de platform-skip niet.

## Taak 10: `hostconfig`

**Bestanden:** `internal/hostconfig/hostconfig.go`.
**Functies:** `LoadDispatch` (`hostconfig.go:180`, 69).
**Richting:** zwaarste productiefunctie. Geëxporteerd, callers buiten het package. Splits per sectie van de configuratie (één `load<Sectie>` per sectie die zijn deel parset en valideert en een fout teruggeeft); `LoadDispatch` roept ze in de huidige volgorde aan, zodat de eerste fout dezelfde blijft. Stap 2 schrijft een foutvolgorde-test (config met twee fouten) voordat er verplaatst wordt.

## Taak 11: `kpi`

**Bestanden:** `internal/kpi/classify.go`, `internal/kpi/classify_test.go`.
**Functies:** `namesASkill` (`classify.go:102`, 33), `TestClassifyParity` (`classify_test.go:24`, gocyclo 22; staat niet in het issue).
**Richting:** `namesASkill`: de herkenningsregels naar een tabel of helper per vorm. `TestClassifyParity`: de case-tabel naar een helper-functie; de test mag niet minder cases krijgen.

## Taak 12: `labelmigrate`

**Bestanden:** `internal/labelmigrate/plan.go`.
**Functies:** `BuildPlan` (`plan.go:48`, 40).
**Richting:** helper per issue die de stappen (create/relabel/block/status/delete, `plan.go:61-104`) en de bijgewerkte labels van dat ene issue teruggeeft: de gemuteerde labels lopen van relabel door naar de block- en status-beslissingen, dus per-soort-helpers die elk over alle issues lopen verliezen die staat. `BuildPlan` voegt samen in de bestaande volgorde.

## Taak 13: `labels`

**Bestanden:** `internal/labels/labels.go`.
**Functies:** `Sync` (`labels.go:144`, 32).
**Richting:** het vergelijken van gewenst en aanwezig naar een helper die een lijst acties teruggeeft; `Sync` voert uit. Geëxporteerd, callers buiten het package.

## Taak 14: `mdlinks`

**Bestanden:** `internal/mdlinks/mdlinks_test.go`.
**Functies:** `TestFixtures` (`mdlinks_test.go:57`, 60).
**Richting:** laadfunctie, uitvoerhelper per fixture, `t.Run` per fixture; zelfde case-aantal. Dit package heeft al acht `t.Run`s: volg dat patroon.

## Taak 15: `orderedjson`

**Bestanden:** `internal/orderedjson/orderedjson.go`.
**Functies:** `parseValue` (`orderedjson.go:76`, 39).
**Richting:** `switch` op het eerste teken met een helper per waardesoort (object, array, string, getal, literal). Randgevallen: lege invoer, afgebroken waarde, geneste volgorde van sleutels (de volgorde is de reden dat dit package bestaat), dubbele sleutels.

## Taak 16: `overview`

**Bestanden:** `internal/overview/overview.go`.
**Functies:** `BuildAll` (`overview.go:83`, 34), `Build` (`overview.go:148`, 33).
**Richting:** de twee functies delen waarschijnlijk deelstappen; haal die naar gedeelde helpers in plaats van tweemaal uit te splitsen. Geëxporteerd, callers buiten het package.

## Taak 17: `prioweight`

**Bestanden:** `internal/prioweight/prioweight.go`.
**Functies:** `Compute` (`prioweight.go:44`, 41).
**Richting:** de weging per factor naar een helper per factor die zijn bijdrage teruggeeft; `Compute` telt op in de huidige volgorde. Let op afrondings- en optelvolgorde van floats: dezelfde volgorde, anders verschuift een uitkomst. Stap 2 pint de uitkomst met een tabeltest op de bestaande testwaarden.

## Taak 18: `projectconfig`

**Bestanden:** `internal/projectconfig/projectconfig.go`.
**Functies:** `AppendMissing` (`projectconfig.go:38`, 28).
**Richting:** bepalen wat ontbreekt en het wegschrijven in twee helpers; de volgorde van toegevoegde regels blijft gelijk.

## Taak 19: `protocol`

**Bestanden:** `internal/protocol/artefact_test.go`, `internal/protocol/legacy_twins_test.go`, `internal/protocol/artefact.go`.
**Functies:** `runArtefactCase` (`artefact_test.go:176`, 36), `shapeErrors` (`legacy_twins_test.go:455`, 28), `ParseArtefactMeta` (`artefact.go:120`, gocyclo 24; staat niet in het issue).
**Richting:** `ParseArtefactMeta` is geëxporteerd: helper per metaveld, zelfde foutvolgorde. De twee testhelpers: de vergelijkingen naar kleine helpers. `TestClassify` in `status_test.go:8` is een andere functie dan die van taak 23, niet aanraken.

## Taak 20: `repoidentity`

**Bestanden:** `internal/repoidentity/fixtures_test.go`.
**Functies:** `TestFixtures` (`fixtures_test.go:27`, 49).
**Richting:** zoals taak 14 en 7: laadfunctie, uitvoerhelper, `t.Run` per fixture, zelfde case-aantal.

## Taak 21: `server`

**Bestanden:** `internal/server/server_test.go`.
**Functies:** `TestRoutes` (`server_test.go:58`, 29).
**Richting:** de route-tabel blijft; de controle per route naar een helper. Pint de test een aantal routes, dan blijft dat getal staan.

## Taak 22: `settings`

**Bestanden:** `internal/settings/settings.go`.
**Functies:** `walk` (`settings.go:28`, 37), `Apply` (`settings.go:124`, 41).
**Richting:** `walk`: een helper per knooppuntsoort (object, array, scalar). `Apply`: de fases (lezen, samenvoegen, schrijven) naar helpers met een expliciet resultaat. Dit schrijft `.claude/settings.json`: de bestaande tests voor "andere items blijven staan" zijn de bewaker; voeg een test toe als die ontbreekt.

## Taak 23: `turnroots`

**Bestanden:** `internal/turnroots/turn_scenarios_test.go`.
**Functies:** `TestClassify` (`turn_scenarios_test.go:328`, 26).
**Richting:** één punt boven de grens: scenario-uitvoering naar een helper.

## Taak 24: `usage`

**Bestanden:** `internal/usage/alarm_test.go`, `internal/usage/meter_test.go`.
**Functies:** `TestReadAlarmFixtures` (`alarm_test.go:130`, 51), `TestRefreshKeepsOldCache` (`meter_test.go:238`, 30).
**Richting:** fixture-lus naar `t.Run` per fixture met hetzelfde case-aantal; bij `TestRefreshKeepsOldCache` de opzet van de cache naar een helper.

## Taak 25: `usageguard`

**Bestanden:** `internal/usageguard/decide_test.go`.
**Functies:** `TestAlarmParksWithControllerReason` (`decide_test.go:504`, 27).
**Richting:** twee punten boven de grens: opzet naar een helper.

## Taak 26: `worktreeaudit`

**Bestanden:** `internal/worktreeaudit/collect.go`, `internal/worktreeaudit/judge.go`.
**Functies:** `Collect` (`collect.go:170`, 37), `compileSet` (`judge.go:259`, 31).
**Richting:** `Collect`: helper per bron (worktrees, branches, PR's, sessies) die zijn rijen teruggeeft; geëxporteerd, callers buiten het package, rijvolgorde blijft. `compileSet`: helper per patroonsoort. Let op: `Collect` in `agentaudit/sources.go:44` is een andere functie.

---

## Taak 27: Changelog en eindverificatie

**Bestanden:** Nieuw `changelog.d/issue-667-complexiteitsschuld-6-6-de-overige.md` (naam = branch, tekst in het Engels, zie `docs/releasing.md`).

- [ ] **Stap 1: Fragment schrijven.** Naar het patroon van `changelog.d/fix-evidence-pytest-selectie.md`, met `type: internal` (het gedrag verandert niet):

```markdown
---
type: internal
---
Internal refactor: the remaining internal packages (agentaudit through worktreeaudit) stay under the complexity limit gocyclo ≤ 20 and gocognit ≤ 25 (#667).
```

- [ ] **Stap 2: Eindmeting.** Het volledige meetcommando uit het issue over de 26 packages geeft nul bevindingen (`0 issues.`).
- [ ] **Stap 3: Volledige verificatie.** `go test -race ./...` groen; `golangci-lint run ./...` met de bestaande `.golangci.yml` op nul; `lighthouse imports check`. `git diff --stat origin/main` raakt alleen `internal/<26 packages>`, dit plan en het fragment, en `git diff origin/main -- .golangci.yml` is leeg. het aantal `//nolint`-regels van de aangeraakte bestanden is op `HEAD` niet hoger dan op `origin/main`: vergelijk per package `git grep -h 'nolint' origin/main -- internal/<pkg> | sed 's/^[[:space:]]*//' | sort` met `git grep -h 'nolint' HEAD -- internal/<pkg> | sed 's/^[[:space:]]*//' | sort`; een bestaande, gemotiveerde `//nolint` die mee verhuist naar een helper (zoals `internal/checkpointscan/push.go:238`) blijft staan, een nieuwe regel is een fout. Verwijder nooit een bestaande suppressie om de controle te halen.
- [ ] **Stap 4: Documentatie.** Zoek in `docs/` naar verwijzingen naar de verplaatste functies (`git grep -n '<functienaam>' docs`) en werk bij wat naar een regel of functie wijst die verschoven is; geen treffer betekent: niets te doen.
- [ ] **Stap 5: Commit.** `git add changelog.d/issue-667-complexiteitsschuld-6-6-de-overige.md` (plus eventuele documentatiewijzigingen uit stap 4) en `git commit -m "docs(changelog): complexiteitsschuld overige packages (#667)"`.

## Zelfreview

- **Dekking van het issue:** AC 1 (nul bevindingen) → taak 27 stap 2; AC 2 (gedrag, geen afgezwakte test) → globale randvoorwaarden en stap 2/5 per taak; AC 3 (geen nolint/tag/config) → taak 27 stap 3; AC 4 (alleen deze packages) → taak 27 stap 3; AC 5 (`golangci-lint run ./...` nul) → stap 5 per taak en taak 27 stap 3; DoD documentatie → taak 27 stap 4.
- **Afwijking van het issue:** twee extra gocyclo-bevindingen (taak 11 en 19), gevonden bij de nulmeting van dit plan.
- **Open onzekerheden:** de scores van de helpers die ontstaan zijn pas bij uitvoering bekend; elke taak meet ze in stap 4. De body van elke refactor is bewust niet uitgeschreven: dat is code die pas na het lezen van de functie te beslissen is.
