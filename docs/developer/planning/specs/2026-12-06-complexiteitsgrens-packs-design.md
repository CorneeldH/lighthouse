# Complexiteitsgrens per functie in pack/go, pack/node en pack/expo

Issue: #384. Milestone: *Kwaliteitspoorten per taalpack*. Schuld vooraf: #662–#667 en #738 (Go),
en #675 (`web/`).

## Waarom

Het Python-pack begrenst de complexiteit per functie: ruff `C901` en `complexipy` in de ratel
(`pack/python/scripts/quality/ratchet.py`). Go, Node en Expo hebben geen grens. Een onbemande run
kan zo functies laten groeien tot niemand ze meer overziet, en geen poort zegt er iets van. De
milestone vraagt dezelfde norm voor elk taalpack, met lighthouse als eerste toepassing.

## De norm

Dezelfde getallen als Python:

| Schaal | Teller (mag niet stijgen) | Harde grens (nulregel) |
|---|---|---|
| Cyclomatisch | aantal functies > 10 | geen functie > 20 |
| Cognitief | aantal functies > 15 | geen functie > 25 |

Een score gelijk aan de grens is groen; alleen strikt erboven telt. Testcode telt mee. De harde
grens heeft geen baseline, geen bump en geen uitzondering per functie, net als in Python.

## Doelen

- `pack/go` en `pack/node` dwingen de harde grens af en houden de teller bij.
- `pack/expo` valt onder de regel van `pack/node`. Een Expo-repo heeft altijd een `package.json`,
  dus `init` stelt daar ook `pack/node` voor (`pack/node/detect.toml`).
- Lighthouse zelf draait de poort in de hook en in CI, met een baseline die de nulmeting vastlegt.
- Per pack bewijst een canary dat de poort blokkeert op een functie boven de harde grens en op een
  stijgende teller.

## Niet-doelen

- Bevindingen in een gebruikersrepo wegwerken. Een adopter met schuld boven de harde grens ziet
  rood en lost dat in zijn eigen repo op.
- De Python-ratel aanpassen of naar Go porten.
- De baseline automatisch verlagen in een workflow. Dat wordt een vervolgissue (zie *Aan de
  bouwer*).
- De check "linter aangesloten" (`internal/lintcheck`) uitbreiden. Dat is een ander issue van de
  milestone.

## Anti-doelen

- De config van de adopter herschrijven of samenvoegen. Een poort die het `.golangci.yml` of
  `eslint.config.*` van een repo aanpast, is mislukt, ook als hij technisch werkt.
- Een grens die de adopter via zijn eigen config kan ophogen.
- `//nolint` of `eslint-disable` als uitweg voor de grens.

## Randvoorwaarden

- Geen nieuwe Python buiten `pack/python/` (no-go van de milestone). Alles komt in Go.
- Gereedschap is gepind en heeft een getoetste licentie (no-go van de milestone).
- Dogfood: een wijziging onder `pack/` draait ook `go run ./cmd/lighthouse init --upgrade`. CI eist
  dan `No changes.`
- Elk nieuw bestand onder `pack/` krijgt een regel in `pack/SOURCES.toml`.
- Uitvoer van scripts en de CLI is Engels. Deze spec en de docs zijn Nederlands.

## Gekozen aanpak

### 1. Gereedschap

**Go: de libraries, in het lighthouse-binary.** `lighthouse complexity` gebruikt
`github.com/fzipp/gocyclo` (BSD-3-Clause) en `github.com/uudashr/gocognit` (MIT) als Go-library,
gepind in `go.mod`. Er draait geen golangci-lint-pass (keuze Corneel). De redenen:

- golangci-lint respecteert altijd `//nolint`, en dat valt niet uit te zetten. Een kale `//nolint`,
  ooit geschreven voor een andere linter, zou de grens ongemerkt verbergen. De libraries kennen
  geen `//nolint`. Wel lezen ze zelf `//gocyclo:ignore` en `//gocognit:ignore` uit de doc-comment
  van een functie. Daarom parst `lighthouse complexity` de bestanden zonder comments
  (`go/parser` zonder `parser.ParseComments`), zodat ook die directives geen effect hebben.
- De libraries parsen elk `.go`-bestand dat git volgt, plus elk nieuw `.go`-bestand dat git niet
  negeert (`git ls-files --cached --others --exclude-standard`), ongeacht build-tags. Een bestand
  dat een agent schreef zonder `git add` telt ook mee. Bestanden achter `e2e` of `canary` tellen
  dus mee, en er is geen sleutel voor tags nodig. Een pad met een segment `testdata`, `vendor` of
  `node_modules` telt niet mee, net als bij de Go-toolchain en `importcheck`. Vendored code is niet
  van de adopter, en testdata wordt nooit gebouwd; daar staan ook de canary-fixtures. Gegenereerde
  code met de standaardkop (`ast.IsGenerated`) telt ook niet mee, net als bij golangci-lint.
- Het is snel genoeg voor een Stop-hook over de hele repo.
- Bij de adopter komt geen configbestand. AC 1 van #384 ("installeert een golangci-config") wordt
  daarom herschreven: `pack/go` installeert de poort, geen golangci-config.

De scores moeten overeenkomen met golangci-lint v2.15.0, die dezelfde libraries draait. De
nulmeting van #662–#667 is met golangci-lint gedaan. Een test vergelijkt de scores van een paar
fixtures met de waarden die golangci-lint meldt.

**Node en Expo: eslint.** ESLint core `complexity` (MIT) meet de cyclomatische as, en
`cognitive-complexity` uit `eslint-plugin-sonarjs` (LGPL-3.0-only, peer `eslint ^8 || ^9 || ^10`) de
cognitieve. Eslint is al verplicht en exact gepind (`internal/lintcheck/node.go`). De plugin wordt
een devDependency van de adopter en moet net zo exact gepind zijn. Lighthouse levert niets van de
plugin uit en linkt er niet tegen, dus de LGPL legt lighthouse en de adopter geen plicht op. Die
toets komt in de docs. Biome viel af: dat zou een tweede linter naast eslint zijn.

### 2. De config van de adopter blijft onaangeroerd

**Go:** er is geen config; de libraries draaien rechtstreeks.

**Node:** de poort draait eslint met

```bash
eslint --no-inline-config --plugin sonarjs \
  --rule 'complexity: [error, 10]' \
  --rule 'sonarjs/cognitive-complexity: [error, 15]' \
  --format json <root>
```

De eslint-config van de adopter blijft zo gelden. Zijn parser (TypeScript, JSX) en zijn ignores
blijven werken, en de drempels van de poort winnen van de zijne. `--no-inline-config` maakt
`eslint-disable` zonder effect. Andere regels die daardoor afgaan, telt de poort niet: hij leest
alleen `complexity` en `sonarjs/cognitive-complexity` uit de JSON. Ignores in de config blijven
staan. Een voorbeeld is `globalIgnores(['src/api/**'])` in `web/eslint.config.js` voor gegenereerde
code. Zo'n ignore staat zichtbaar in de review en is geen uitweg per functie (keuze Claude).

Beide talen meten op de lage drempels, 10 en 15. Uit dezelfde meting volgen zo de scores per functie
voor de harde grens en de aantallen voor de teller.

### 3. `lighthouse complexity`

Er komt een nieuw Go-package `internal/complexity` met een subcommando, naar het patroon van
`lighthouse imports check`.

**`check [--lang go|node]`** meet en oordeelt:

- Een functie boven 20 of 25 is rood, met bestand, regel, functie, as en score. De harde grens kijkt
  niet naar de baseline. Na 20 meldingen volgt `… and N more`, zoals in Python.
- Per taal en as wordt het aantal functies boven 10 en 15 vergeleken met de baseline:
  - hoger is rood;
  - lager is groen, met de hint om `tighten` te draaien.

**`show`** geeft de tellers en de functies boven de harde grens, zonder oordeel.

**`tighten [--init]`** zet de baseline op de gemeten stand.

- Zonder `--init` verlaagt het alleen, nooit omhoog.
- `--init` schrijft de eerste meting en mag altijd, ook als er functies boven de harde grens staan.
  De teller staat los van de harde grens (keuze Claude).
- Het schrijft het bestand zo dat de verlaging als regel in de diff staat.

**Exitcodes:**

| Uitkomst | Exitcode |
|---|---|
| groen | 0 |
| rood | 1 |
| gebruiks- of configfout: `COULD NOT CHECK` met de reden | 3 (`gate.Unchecked`) |
| niet meetbaar: `COULD NOT CHECK` met de reden | 3 (`gate.Unchecked`) |

Niet meetbaar is bijvoorbeeld: eslint of de plugin ontbreekt, of de JSON is onleesbaar. Kan één as
niet gemeten worden terwijl een andere rood is, dan wint rood met exit 1. De melding noemt dan ook
de as die niet gemeten kon worden (keuze Claude).

**Baseline:** een eigen bestand `complexity-baseline.toml` in de repo-root, niet
`quality-baseline.toml`. De lader van de Python-ratel is strikt per sectie, en een tweede eigenaar
van dat bestand breekt hem. Per actieve taal is er een sectie met precies twee sleutels:

```toml
[go]
cyclomatic_over_10 = 0   # gemeten na #662–#667
cognitive_over_15 = 0

[node]
cyclomatic_over_10 = 0
cognitive_over_15 = 0
```

- De lader is strikt en faalt dicht. Een onbekende sectie, een onbekende sleutel of een ontbrekende
  sleutel van een sectie die er staat, geeft exit 3.
- Ontbreekt het bestand of de sectie van een actieve taal, dan controleert `check` toch de harde
  grens. Alleen de teller slaat het dan over, met de melding `no baseline for <lang>: run lighthouse
  complexity tighten --init` (keuze Claude). Zo krijgt een adopter met schuld na een upgrade rood
  op de harde grens, niet blijvend `COULD NOT CHECK`.

**Welke talen actief zijn:** de packs die `init` installeerde, volgens de bestaande installatiestand.
Node-roots vindt `check` zoals `internal/lintcheck` dat doet: elke map met een `package.json` die
git volgt.

### 4. Waar de poort draait

**Hooks.** Elk pack krijgt een Stop-hook: `go-complexity-gate` en `node-complexity-gate`. Zo'n hook
is een dunne schil om `lighthouse complexity check --lang <taal>`, naar het patroon van
`node-imports-gate.sh`.

- Hij draait alleen als de beurt de checkout raakte (`turn-roots`, zoals de imports-gates).
- Go meet dan de hele repo, en Node alle Node-roots. De teller telt per taal over de hele repo;
  een meting van een deel van de roots zou een stijging in een andere root missen (keuze Claude).
- Op rood blokkeert hij met exit 2; kan hij niet meten, dan meldt hij `COULD NOT CHECK`.
- De blokkerende redenen `hard-cyclomatic`, `hard-cognitive` en `counter-rise` staan in de
  regellijst van de hook. Zo dekt de canary-bijectie in `internal/canary/lists_test.go` ze.

**Levels.** De gates zijn aan zoals `go-lint-gate`: op elk level behalve `light` (keuze Claude).

**CI van lighthouse.**

- In de job `go` komt de stap `go run ./cmd/lighthouse complexity check --lang go`.
- In de job `web` komt de stap `go run ./cmd/lighthouse complexity check --lang node`, want alleen
  die job heeft npm. Of de job `web` Go heeft, zoekt de bouwer uit; anders bouwt hij het binary in
  een eerdere stap.

**CI van een adopter.** De docs geven de stap. Een workflow-template valt buiten dit issue.

### 5. Lighthouse als eerste toepassing

- `web/` krijgt `eslint-plugin-sonarjs` exact gepind in `devDependencies`.
- Zolang de poort er niet is, kan er nieuwe schuld bijkomen. Op 2026-12-07 stonden vier functies
  boven de grens die niet in de nulmeting zaten; die werkt #738 weg.
- Vlak voor `tighten --init` meet deze branch `origin/main` daarom opnieuw, voor Go en voor `web/`
  (keuze Corneel). Elke functie die dan nog boven de harde grens staat, lost deze branch zelf op.
  Pas daarna draait hij `lighthouse complexity tighten --init`, met `check` op exit 0, en commit
  hij `complexity-baseline.toml`.
- Die laatste stap wacht op de merge van #667 en #738. Anders raakt deze branch dezelfde functies
  als zij. De stappen ervoor (`internal/complexity`, hooks, canary's) raken die packages niet.

Nulmeting op 2026-12-06:

| | Boven de harde grens | Tussen nieuw en hard |
|---|---:|---:|
| Go, cyclomatisch | 12 | 435 |
| Go, cognitief | 223 | 514 |
| `web/`, cyclomatisch | 2 | 18 |
| `web/`, cognitief | 4 | niet gemeten |

Go is gemeten met golangci-lint v2.15.0, testcode meegeteld. `web/` is gemeten met eslint 10.16.0 en
sonarjs 4.2.3.

### 6. Tests

**Canary's** in `internal/canary`, per pack, voor elke blokkerende reden:

- een Go-fixture en een TS/TSX-fixture met een functie boven elk van de twee harde grenzen;
- een fixture met een baseline die lager staat dan de meting (`counter-rise`).

De TSX-fixture dekt Expo.

**Unit-tests** in `internal/complexity`:

- de scores van de libraries op fixtures zijn gelijk aan wat golangci-lint meldt;
- de JSON van eslint wordt goed geparsed;
- een score gelijk aan de grens is groen, één erboven is rood;
- een stijgende teller is rood, een dalende groen met hint;
- `tighten` verhoogt nooit;
- de lader is strikt: een typo in een sleutel geeft exit 3;
- `//gocyclo:ignore` en `//gocognit:ignore` boven een functie hebben geen effect;
- zonder baseline controleert `check` toch de harde grens;
- een ontbrekende plugin geeft `COULD NOT CHECK`, en rood wint van `COULD NOT CHECK`.

## Overwogen alternatieven

| Vraag | Gekozen | Afgevallen, en waarom |
|---|---|---|
| Go meten | gocyclo en gocognit als library (keuze Corneel) | golangci-lint-pass met eigen config: `//nolint` verbergt de grens, en de build-tags moeten ergens vandaan komen. Daar een aparte scan op `//nolint` naast zetten geeft twee mechanismen voor één grens |
| Gereedschap Node/Expo | eslint `complexity` + sonarjs | alleen eslint core: geen cognitieve as. Biome: een tweede linter naast eslint |
| Teller | Go-subcommando met eigen baseline (keuze Corneel) | alleen de harde grens: dekt de norm niet. `new-from-rev`: verbergt oude schuld en telt niets af. Shell-hook met een baselinebestand: tellen en strikt laden in shell is broos |
| Bestaande schuld boven de harde grens | eerst wegwerken in #662–#667 en #675 (keuze Corneel) | schuldlijst per functie: een uitzondering die Python niet kent. Alleen gewijzigde code meten: oude schuld blijft onzichtbaar |
| Grenzen voor Go | gelijk aan Python | ophogen vanwege `if err != nil`: de schuld zit niet in de grens (137 productiefuncties boven 25, 87 boven 30, 37 boven 40), en een eigen Go-norm breekt de gelijkheid tussen de packs |

## Aan de bouwer

- Het JSON-formaat van eslint `--format json`, en hoe functienaam en score uit de melding komen. Een
  voorbeeld: `Function 'buildGraph' has a complexity of 38.` en `Refactor this function to reduce its
  Cognitive Complexity from 60 to the 25 allowed.`
- De pinsleutel voor `eslint-plugin-sonarjs` en de versies van de twee Go-libraries in `go.mod`.
- Waar de hooks hun regellijst houden, naar het patroon van de bestaande gates.
- Twee vervolgissues: een voor automatisch `tighten` (een scheduled job of een workflow), en een
  voor een workflow-template bij adopters.
