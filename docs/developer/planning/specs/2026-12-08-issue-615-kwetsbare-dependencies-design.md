# Ontwerp: scanner op kwetsbare dependencies per taalpack

Datum: 2026-12-08 · Issue: #615 · Milestone: *Veiligheidspoorten: kwetsbare dependencies en
geheimen, publiek en privé* (#19)

## 1. Intent

Geen taalpack controleert of een dependency een bekende kwetsbaarheid heeft. Een onbemande run kan
zo een kwetsbare versie binnenhalen zonder dat een poort het ziet. Dat moet ook in een privérepo
gelden, zonder GitHub Advanced Security.

De poort blokkeert alleen wat er *bijkomt*. Bestaande kwetsbaarheden zijn een meting, geen
blokkade: oude schuld mag een repo niet stilzetten (leidend beleid van de area `packs`).

## 2. Besluiten van de gebruiker

Uit de brainstorm van 2026-12-08, op de drie vragen van de triage-comment op #615:

1. **Scanner.** osv-scanner voor alle vier de taalpacks (go, python, node, expo), ook voor Go. Eén
   pin, één uitvoerformaat, één exitcontract. Voor Go doet osv-scanner de bereikbaarheidsanalyse
   met de govulncheck-bibliotheek zelf. Dit wijkt af van de issuetekst ("govulncheck voor
   `pack/go`"); de keuze stond open in de milestone en is hiermee beslist.
2. **Waar.** In het `pre-push`-blok van `pack/core`, naast de secret-scan, en in CI. De git-hook
   werkt in elke harness (ook Codex en OpenCode) en bij handwerk. Een commit met een kwetsbare
   versie blijft lokaal staan, maar verlaat de machine niet.
3. **Wat erbij komt.** Scan op de basis en op de kop; blokkeer alleen op een advisory-ID die op de
   kop staat en op de basis niet.
4. **Niet aangeroepen Go-code.** Een nieuw advisory in Go-code die niet wordt aangeroepen,
   blokkeert toch; de melding zegt `not called`. Het doel is geen bekende kwetsbare versie
   binnenhalen, en wat vandaag niet wordt aangeroepen, kan morgen wel aangeroepen worden.
5. **Uitweg.** Een advisory zonder veilige versie kan worden geaccepteerd in een lijst in
   `lighthouse.toml`, met ID, reden en vervaldatum. Een regel telt alleen als hij al op de remote
   default branch staat, dus na een gemergde PR met menselijke review. De `osv-scanner.toml` van
   de repo telt niet. Een agent kan een uitzondering voorstellen, maar niet in dezelfde push laten
   werken (5.5).

Keuzes van de ontwerper, na de builder-check, staan in de tekst gemarkeerd met *(keuze)*.

## 3. Doelen, niet-doelen, anti-doelen

**Doelen**

- Een push die een kwetsbare versie toevoegt, stopt met pakket, versie en advisory-ID.
- Een push die geen lockfile of manifest raakt, of alleen een bestaande kwetsbaarheid laat staan,
  gaat door.
- Zonder scanner, met een andere versie dan de pin of zonder bereik naar de database: `COULD NOT
  CHECK`, nooit groen.
- CI draait dezelfde scan op elke PR en elke push, en een check bewijst dat die stap er staat.
- Lighthouse draait de scan zelf (dogfood), op zijn eigen `go.mod` en de lockfiles van de andere
  packs die het installeert.

**Niet-doelen**

- Bevindingen in een gebruikersrepo wegwerken (no-go van de milestone).
- Een periodieke meting over de hele lockfile; dat is de security-sweep van de milestone.
- Dependabot, `dependency-review-action` en CodeQL voor publieke repo's; dat is een eigen spoor van
  de milestone.

**Anti-doelen** (werkt technisch, maar is toch mislukt)

- Een push die stopt op een kwetsbaarheid die er al stond. Dan zet oude schuld de repo stil.
- Een scan die groen geeft als osv.dev niet bereikbaar is.
- Een eigen lockfile-parser of een eigen kwetsbaarhedendatabase (no-go van de milestone).
- Vier kopieën van dezelfde logica, één per pack.

## 4. Aanpakken

| | Aanpak | Afweging |
|---|---|---|
| **A** (gekozen) | Een subcommando `lighthouse vuln-scan` in de binary, aangeroepen uit het bestaande `pre-push`-blok en uit een workflow; elk taalpack declareert zijn lockfiles | Volgt de secret-scan (#618) één op één: pin in Go, `COULD NOT CHECK`-contract, canary's in Go. Eén plek voor de logica |
| B | Een bash-hook per taalpack, zoals `go-lint-gate` | Vier kopieën; een Stop-hook draait niet bij een push en niet in Codex |
| C | Alleen CI | Het simpelst, maar de kwetsbare versie staat al op origin voordat iemand het ziet |

Voor de scanner zelf zijn ook pip-audit en npm audit (naast govulncheck) overwogen: drie
gereedschappen met drie databases, en npm audit is niet los te pinnen. osv-scanner alleen is
gekozen (besluit 1).

## 5. Ontwerp

### 5.1 Pin en licentie

- `internal/vulnscan/pin.go` met `OSVScannerVersion`, naar het voorbeeld van
  `internal/secretscan/pin.go`: `NormalizeVersion` en `CheckVersion` op de uitvoer van
  `osv-scanner --version`. Een andere versie is `COULD NOT CHECK` met de gepinde versie en de
  installatie-URL.
- De licentietoets staat in het commentaar bij de pin, zoals in `internal/importcheck/pins.go`:
  licentie (osv-scanner: Apache-2.0, te bevestigen bij het pinnen), waar die gelezen is, en dat
  ze verenigbaar is.
- De pin staat ook als `VERSION` en `SHA256` in de workflow (5.8). Een test houdt die gelijk aan
  de constante, zoals `TestSecretScanWorkflowPinMatchesBinary`.
- De builder kiest de nieuwste stabiele v2-release.

### 5.2 Wat elk taalpack declareert

Elk taalpack krijgt een bestand (naam aan de builder, bijvoorbeeld `pack/<taal>/vuln-scan.toml`)
met twee lijsten paden die git volgt:

- **lockfiles**: wat osv-scanner scant;
- **trigger**: lockfiles plus manifests; raakt een push er geen, dan scant de poort niet.

| Pack | Lockfiles (osv-scanner leest ze) | Extra trigger (manifest) |
|---|---|---|
| go | `go.mod` (op elke diepte) | — |
| python | `uv.lock`, `poetry.lock`, `pylock.toml`, `pdm.lock`, `Pipfile.lock`, `requirements*.txt` | `pyproject.toml` |
| node | `package-lock.json`, `pnpm-lock.yaml`, `yarn.lock`, `bun.lock` | `package.json` |
| expo | als node | als node |

Patronen gelden op elke diepte (`**/`) *(keuze)*. Een pad met een segment `testdata` valt
standaard buiten de scope *(keuze)*: fixtures dragen bewust oude versies, en lighthouse zelf heeft
er tientallen (`internal/complexity/testdata/**`, `internal/importcheck/testdata/**`). Meer
uitsluitingen kunnen in `[vuln_scan] exclude` (globs) in `lighthouse.toml`. Elk pack noemt osv-scanner in
`requires.toml`, met `vuln-scan` als unit. Een pack zonder lockfile in de repo scant niets.

De scope van een scan is de vereniging van de lijsten van de packs in
`.lighthouse/manifest.toml`. Een lockfile van een ecosysteem zonder pack (bijvoorbeeld
`Cargo.lock`) valt erbuiten.

### 5.3 Wat "erbij komt"

- **Sleutel.** Een bevinding is het drietal (pad van de lockfile, pakketnaam, advisory-ID). Een
  bevinding is nieuw als de sleutel op de kop staat en op de basis niet. Een upgrade van een pakket
  dat onder hetzelfde advisory blijft vallen, is dus niet nieuw; een nieuw project met een
  kwetsbaar pakket wel. Aliassen (een GHSA- en een CVE-ID voor hetzelfde lek) tellen als één:
  de builder gebruikt de groepering van osv-scanner.
- **Basis.** Alleen de lockfiles uit de scope, gelezen uit de basiscommit (`git show` of `git
  archive` naar een tijdelijke map), gescand zonder bereikbaarheidsanalyse.
- **Kop.** De boom van de gepushte tip, niet de werkmap: een push kan een andere branch dan HEAD
  sturen. De builder zet de tip uit in een tijdelijke map (`git archive`) en scant daar, met de
  Go-bereikbaarheidsanalyse aan.
- **Bereikbaarheid.** Die verrijkt alleen de melding: `called`, `not called` of `call unknown`
  (de analyse kon niet draaien, bijvoorbeeld zonder `go` op `PATH`). Een nieuwe bevinding blokkeert
  in alle drie de gevallen (besluit 4); `call unknown` is dus geen `COULD NOT CHECK`.
- **Go stdlib.** Advisories op het pakket `stdlib` (uit de `go`- of `toolchain`-regel van
  `go.mod`) tellen niet *(keuze)*: die regel is een minimumversie, niet de toolchain die draait.
- **Config van de repo.** De scan geeft osv-scanner altijd een eigen, lege config mee
  (`--config=<tijdelijk bestand>`), zodat een `osv-scanner.toml` in de gepushte boom geen
  bevinding wegfiltert (besluit 5).
- **Bestaande bevindingen.** Eén regel op stderr met het aantal, zonder blokkade.

### 5.4 Het subcommando

`lighthouse vuln-scan` (verborgen, zoals `secret-scan`), twee vormen:

- `vuln-scan pre-push <remote> <url>` leest de ref-regels zoals git ze aan `pre-push` geeft;
- `vuln-scan range <basis> <kop>` voor CI.

Exit 0: doorgaan; exit 10: geblokkeerd (een nieuwe bevinding of `COULD NOT CHECK`). In deze
volgorde, per ref:

1. Component `vuln-scan` staat uit: exit 0.
2. Verwijderingen en entire-refs tellen niet.
3. **Basis per ref.** De merge-base van de kop met de sha van de remote als die commit lokaal
   bestaat. Bij een nieuwe branch: de merge-base met `<remote>/<default branch>`. De merge-base met de default branch is altijd ook een basis (behalve in CI bij de push naar de default branch zelf), zodat een merge van main in een al gepushte branch niet blokkeert op wat main al had. Is er geen basis (eerste push van een repo), dan
   meet de scan alleen en blokkeert niet: alles zou "nieuw" zijn, en dat is oude schuld.
4. Raakt het bereik basis..kop geen triggerpad uit de scope: exit 0, zonder osv-scanner. Dat
   houdt een push zonder dependencywijziging vrij van netwerk en gereedschap.
5. osv-scanner niet op `PATH`, of een andere versie dan de pin: `COULD NOT CHECK`.
6. Scan basis en kop (5.3). Exitcode 129 van osv-scanner (vraag aan osv.dev mislukt), 127, 130 of
   een onleesbare JSON: `COULD NOT CHECK`. Exitcode 1 is "bevindingen", 0 "geen", 128 ("no
   package sources found") "geen". Let op: osv-scanner geeft exit 1 ook als een andere lockfile
   niet te lezen was (1 gaat voor 127). Een lockfile uit de scope die niet in de resultaten staat
   of een parsefout gaf, is dus ook `COULD NOT CHECK`.
7. Trek de geaccepteerde advisories af (5.5).
8. Nieuwe bevindingen: blokkeer. De melding noemt per bevinding lockfile, pakket, versie,
   advisory-ID en bereikbaarheid, één regel elk, en eindigt met de remedie (een niet-kwetsbare
   versie kiezen).

Hookmeldingen zijn Engels, met de vaste vorm `COULD NOT CHECK — <reden>; that is not a green
light` van de bestaande poorten. Elke blokkerende reden staat in een lijst in de code met een
canary (5.9).

### 5.5 De acceptlijst

```toml
[vuln_scan]
exclude = ["vendor/**"]

[[vuln_scan.accept]]
id = "GHSA-xxxx-xxxx-xxxx"
reason = "geen gefixte versie; de kwetsbare functie draaien we niet"
until = "2027-03-01"
```

- `id` (verplicht) mag elke alias van het advisory zijn; de vergelijking gebruikt de aliassen uit
  de JSON van osv-scanner. `reason` en `until` zijn verplicht. Een regel zonder een van de drie,
  of met een datum die niet te lezen is, is `COULD NOT CHECK` met de regel erbij.
- **Alleen van de default branch.** De scan leest de lijst uit `lighthouse.toml` op
  `<remote>/<default branch>` (pre-push: de remote-tracking ref; CI: de tip van de basisbranch),
  nooit uit de gepushte boom of de werkmap. Een regel die in dezelfde push of PR bijkomt, telt
  dus niet; hij werkt pas na de merge.
- Een regel na `until` telt niet meer. Een verlopen regel voor een advisory dat al op de basis
  stond, verandert niets: dat is een bestaande bevinding.
- Een geaccepteerde nieuwe bevinding staat in de meetregel op stderr, met ID en `until`.

### 5.6 Het `pre-push`-blok

Het bestaande blok in `pack/core/scripts/secret-scan-block.sh` krijgt een tweede aanroep, na de
secret-scan en op dezelfde bewaarde ref-regels, met hetzelfde exitpatroon (10: stop; elke andere
niet-0: `pre-push: COULD NOT CHECK — … vuln-scan …`). Geen tweede blok: dat zou stdin opnieuw
moeten bewaren en doorgeven.

De markers van het blok blijven `lighthouse secret-scan`, zodat `init`, `uninstall` en
`level-check` hun bestaande blok blijven vinden; hernoemen is een migratie die dit issue niet
nodig heeft. Wel moet het blok er staan als *een* van de twee componenten aan staat, en zet elk
subcommando zijn eigen component na (stap 1 in 5.4). Hoe `init` dat combineert (component-mapping
in `pack/core/levels.toml`) is aan de builder.

### 5.7 De stand

Een nieuw component `vuln-scan` in `pack/core/levels.toml`: `off` op `light`, `on` op `standard`
en `strict`, net als `secret-scan`. Een `light`-repo hoeft dus geen osv-scanner te installeren.
Een override in `[components]` werkt zoals voor elk component. `level-check` meldt het ontbreken
van het blok ook voor `vuln-scan` (dezelfde regel als voor `secret-scan`).

### 5.8 CI en het bewijs dat hij draait

- Een workflow-sjabloon `pack/core/workflows/vuln-scan.yml`, naar het voorbeeld van
  `secret-scan.yml`: op `pull_request` en `push`, `contents: read`, actions gepind op SHA,
  osv-scanner geïnstalleerd met `VERSION` en `SHA256`, dan `lighthouse vuln-scan range <basis>
  <kop>`. De binary rekent de merge-base zelf uit *(keuze)*: bij een PR van de PR-basis en de kop,
  bij een push van `github.event.before` en de kop (bij een nieuwe branch met de default branch).
  Zo telt een upgrade die na de afsplitsing op main kwam, niet als "nieuw" op de branch.
- **Afwijking (keuze van de ontwerper):** het sjabloon is geen basisunit maar de unit van het
  component `vuln-scan`. `TestLevelsNameOnlyRealComponents` eist dat elk component in een
  `levels.toml` een unit heeft; daarom staat `[owners] "workflows/vuln-scan.yml" = "vuln-scan"` in
  `pack/core/levels.toml` en geeft `fileComponent` (`internal/packs/component.go`) een workflow met
  zo'n regel die eigenaar (zonder regel blijft een workflow basis). Op `light` staat `vuln-scan` uit en
  installeert `init` de workflow dus niet; de workflow hoeft zichzelf niet over te slaan, en de
  lint-check "workflow ontbreekt terwijl `vuln-scan` aan staat" krijgt zijn volle betekenis. De
  lighthouse-binary haalt de workflow zoals `unblock-dependents.yml` (`gh release download`, of een
  build bij versie `dev`).
- **Bewijs dat de scanner in CI draait** (AC 6): `lighthouse lint check` geeft een bevinding als
  `vuln-scan` aan staat en de geïnstalleerde workflow ontbreekt (een gebruiker kan hem
  weghalen), of als zijn `VERSION` niet gelijk is aan `OSVScannerVersion`. De builder kiest of dat een eigen checker wordt naast de
  taalcheckers in `internal/lintcheck` of een regel in de bestaande; het mag niet stilzwijgend
  groen zijn als de workflow mist.
- Lighthouse draait de workflow zelf (dogfood) en zijn eigen `ci.yml` krijgt geen tweede kopie.
  Lighthouse installeert `core`, `go` en `node`; zijn eigen `uv.lock` valt dus buiten de scope.
  Dat is genoeg voor AC 7 (de Go-scanner); `pack/python` op lighthouse zelf is een eigen keuze
  buiten dit issue.

### 5.9 Canary's en tests

- Elke blokkerende reden heeft een canary in `internal/canary`, met een stub van osv-scanner uit
  `internal/stubbin` die vaste JSON en exitcodes geeft: nieuwe bevinding, versie naast de pin,
  geen osv-scanner, exit 129, onleesbare JSON, een lockfile met parsefout naast exit 1, een
  onleesbare acceptregel, een acceptregel die alleen in de push staat.
- Tests voor de vrijspraak-paden: geen triggerpad in het bereik; alleen een bestaande bevinding;
  een upgrade binnen hetzelfde advisory; geen basis; een lockfile onder `testdata/`; een
  `stdlib`-advisory; een geaccepteerde regel van de default branch.
- Een test dat een `osv-scanner.toml` in de gepushte boom geen bevinding wegfiltert.
- Een test die de pin van het workflow-sjabloon gelijk houdt aan de constante.
- Contracttests waar een nieuw component of een nieuw packbestand dat vraagt
  (`internal/packs`, `internal/levels`, `pack/SOURCES.toml`, de e2e-dogfoodtest).
- Een echte scan tegen osv.dev hoort niet in de unit-tests; de builder mag één e2e-test toevoegen
  die overslaat zonder osv-scanner of netwerk.

### 5.10 Documentatie en dogfood

- `docs/vuln-scan.md` (Nederlands), naar het voorbeeld van `docs/secret-scan.md`: het blok, het
  subcommando, de stand, de pin, de workflow. Verwijzingen in `docs/levels.md` en
  `docs/architecture/packs.md`.
- Een fragment in `changelog.d/`.
- `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade
  </dev/null` en de geïnstalleerde kopie committen; CI vraagt `No changes.`

## 6. Aan de builder

- De bestandsnaam van de packdeclaratie (5.2).
- De gepinde osv-scanner-release en de bevestiging van de licentie.
- Hoe `init` het gedeelde blok installeert als één van de twee componenten aan staat (5.6).
- Of de CI-check een eigen checker in `internal/lintcheck` wordt of een regel in een bestaande
  (5.8).
- De exacte tekst van de meldingen, binnen het vaste `COULD NOT CHECK`-patroon.
