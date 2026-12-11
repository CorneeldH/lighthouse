# Ontwerp: string-duplicatie als ratel-as voor Go, Node en Expo

Datum: 2026-12-10 · Issue: #796 · Milestone: *Kwaliteitspoorten per taalpack* (#13)

## 1. Intent

#387 gaf de Python-ratel de teller `repeated_strings`: herhaalde string-literals op posities waar
een tikfout stil verkeerd gedrag geeft (een vergelijking, een sleutel, een index, een `case`). De
teller mag niet stijgen. Go, Node en Expo hebben die as nog niet; een statuswaarde die negen keer
letterlijk in een Go- of TypeScript-bestand staat, valt nergens op.

Dit ontwerp geeft Go en Node dezelfde teller, met dezelfde semantiek, in de bestaande
complexiteitsratel (`lighthouse complexity`). Expo meet mee via Node.

## 2. Besluiten van de gebruiker

1. **Go: een eigen meting met `go/ast`**, niet `goconst`. `goconst` telt elke string en is met
   `//nolint` weg te halen; `lighthouse complexity` meet juist buiten golangci-lint om, zodat een
   directive de grens niet verbergt (`docs/complexity.md`, *Waarom `//nolint` … niet werken*).
2. **Node: een eigen ESLint-regel**, meegeleverd in het lighthouse-binary en gedraaid via de
   Node-API van eslint met `overrideConfig`. Niet `sonarjs/no-duplicate-string`: die slaat strings
   korter dan 10 tekens over (juist `status === "open"`) en is niet positie-gebonden.
3. **De teller staat in `complexity-baseline.toml`**, als sleutel `repeated_strings` in `[go]` en
   `[node]`. Hij erft `check`, `tighten`, `counter-rise`, de Stop-hooks en de CI-workflows.
4. **Expo meet mee onder Node**, als gemotiveerde uitzondering: geen eigen gereedschap.
5. **Coverage: niet van toepassing.** Go, Node en Expo hebben geen coverage-ratel; AC3 is leeg.
6. **Versieverschil binary/CI**: de hint bij een ontbrekende sleutel noemt eerst
   `lighthouse init --upgrade`; geen versielogica (§5.4).

## 3. Doelen, niet-doelen, anti-doelen

**Doelen**

- `[go] repeated_strings` en `[node] repeated_strings` zijn tellers die niet mogen stijgen:
  `check` is rood bij een stijging (`counter-rise`), `show` toont de meting, `tighten` verlaagt.
- Dezelfde semantiek als Python (§5.1): alleen positie-gebonden literals, per bestand ≥ 3
  voorkomens, de som over de repo.
- Geen directive verbergt de teller: Go parst zonder commentaar, Node draait zonder inline config.
- Een meting die niet kan, is `COULD NOT CHECK`, nooit een stil groen of een stille nul.
- Bij een stijging ziet de ontwikkelaar per bestand welke literals de teller vullen.
- Elk pack legt het gekozen gereedschap, de pin en de licentie vast, met de reden (AC1).

**Niet-doelen**

- Geen coverage-ratel voor Go, Node of Expo (besluit 5).
- Geen eigen hook, workflow of meting voor Expo (besluit 4).
- Geen periodieke trend in `lighthouse.db`: dat is een ander DoD-punt van milestone #13.
- Geen poort per bestand of per literal: het is één teller per taal.
- Geen migratie van bevindingen in gebruikersrepo's.

**Anti-doelen**

- Een teller die met idioom volloopt (logberichten, foutteksten, struct tags, imports), zodat een
  echte stijging in de ruis verdwijnt.
- Een `//nolint` of `eslint-disable` die de teller verlaagt.
- Een Node-root waar de regel niet draait en de teller toch `0` zegt.
- Een `tighten` die een bestaande teller omhoog schrijft.
- Een bestaande baseline zonder de nieuwe sleutel die elke Stop-hook rood of `COULD NOT CHECK`
  maakt.

## 4. Benaderingen

**Go**

| | Gereedschap | Afweging |
|---|---|---|
| a *(gekozen)* | Eigen meting met `go/ast` in `internal/complexity` | Zelfde posities als Python; parst zonder commentaar, dus `//nolint` werkt niet; geen dependency, geen licentie. Eigen code om te onderhouden. |
| b | `goconst` via golangci-lint | Al in de gepinde golangci-lint, maar telt elke string, is met `//nolint` te onderdrukken en leeft in `.golangci.yml`, die lighthouse niet aan adopters levert. |

**Node en Expo**

| | Gereedschap | Afweging |
|---|---|---|
| a | `sonarjs/no-duplicate-string` als derde `--rule` | Al gepind en op licentie getoetst. Andere semantiek: minimaal 10 tekens, niet positie-gebonden. |
| b *(gekozen)* | Eigen ESLint-regel via de Node-API van eslint | Zelfde semantiek; parser en ignores van de adopter gelden; niets in de repo van de adopter. Eigen JS om te onderhouden; `overrideConfig` met een plugin-object vraagt een spike. |
| c | Tellen in Go met een pure-Go JS-parser | Geen TypeScript zonder cgo; Expo is standaard TS. Valt af. |

**Plek van de teller**

| | Waar | Afweging |
|---|---|---|
| a *(gekozen)* | Sleutel `repeated_strings` in `[go]`/`[node]` van `complexity-baseline.toml` | Erft hooks, CI, `tighten` en canaries. De loader moet de sleutel leren. |
| b | Sectie `[duplication]` zoals Python | Past niet: de baseline is per taal ingedeeld, `[duplication]` zou weer per taal moeten splitsen. |
| c | Apart baselinebestand met eigen hook | Dubbele machinerie voor één teller. |

## 5. Ontwerp

### 5.1 Wat telt

Dezelfde regel als Python (#387 §5.3), vertaald per taal. Alleen een string-literal op een van de
posities hieronder telt. **Per bestand**: tel de voorkomens per waarde; elke waarde met ≥ 3
voorkomens draagt al haar voorkomens bij. De teller is de som over alle gemeten bestanden.

De waarde telt, niet de spelling: in Go zijn `"open"` en `` `open` `` dezelfde literal
(`strconv.Unquote`); in JS/TS `'open'`, `"open"` en `` `open` `` (template zonder expressies).

**Go** (`go/ast`, een `*ast.BasicLit` met `Kind == token.STRING`):

| Positie | Voorbeeld |
|---|---|
| operand van een `*ast.BinaryExpr` met `==` of `!=` | `status == "pending"` |
| sleutel van een `*ast.KeyValueExpr` in een `*ast.CompositeLit` | `map[string]int{"open": 1}` |
| index van een `*ast.IndexExpr` | `row["status"]` |
| expressie in de lijst van een `*ast.CaseClause` van een expressie-`switch` | `case "pending":` |

Een string-sleutel in een composite literal is altijd een map-sleutel: struct-velden zijn
identifiers. Een type-`switch` heeft types in zijn cases, geen strings.

**JS/TS** (ESTree, een `Literal` met een `string`-waarde, of een `TemplateLiteral` zonder
expressies):

| Positie | Voorbeeld |
|---|---|
| operand van een `BinaryExpression` met `===`, `!==`, `==`, `!=` | `status === "pending"` |
| linker operand van een `BinaryExpression` met `in` | `"status" in row` |
| sleutel van een `Property` in een `ObjectExpression` (string-literal, niet een identifier) | `{ "open": 1 }` |
| `property` van een `MemberExpression` met `computed: true` | `row["status"]` |
| `test` van een `SwitchCase` | `case "pending":` |

Een identifier-sleutel (`{ open: 1 }`) en een gewone property (`row.status`) tellen niet: dat zijn
namen, en TypeScript of de bundler ziet een tikfout daarin. *(Keuze van de ontwerper.)*

**Wat niet telt**, in beide talen:

- de lege string `""`: een vergelijking ermee is een leegtetoets;
- alles buiten de posities hierboven: argumenten van aanroepen, toewijzingen, returns, struct tags,
  imports, logberichten;
- in TS alles in een type (`type S = "open" | "closed"`, een annotatie): de typechecker toetst het.
  Een type-literal is in ESTree geen `Literal` op een van de posities, dus dit volgt vanzelf; een
  test legt het vast.

**Python verschilt op één punt**, bewust: Python telt ook een string in een tuple of lijst als
operand van `in` (`x in ("open", "closed")`). Het JS-equivalent is een aanroep
(`["open", "closed"].includes(x)`), en Go heeft geen `in`. Geen van beide telt hier.
*(Keuze van de ontwerper.)*

### 5.2 Go-meting

- Nieuwe functie in `internal/complexity` die over dezelfde bestanden loopt als `MeasureGo`: dezelfde
  `git ls-files`-selectie, `GoFiles`, `existingFiles`, dezelfde overslag van gegenereerde code. Ook
  testcode telt, net als bij de complexiteit. *(Keuze van de ontwerper: één bestandsselectie voor
  de hele taal.)*
- Parsen zonder `parser.ParseComments`, zoals nu. Bij voorkeur één parse per bestand voor
  complexiteit en duplicatie samen.
- Alleen stdlib (`go/ast`, `go/parser`, `go/token`, `strconv`): geen nieuwe dependency in `go.mod`.
- Een bestand dat niet parst, is een fout van de meting, zoals nu bij `MeasureGo`.

### 5.3 Node-meting

**De regel.** Een ESLint-regel in JS, met `go:embed` in het binary. Hij verzamelt per bestand de
voorkomens op de posities van §5.1 en meldt in `Program:exit` één bericht per waarde met ≥ 3
voorkomens. Het bericht draagt de waarde en het aantal, zodat lighthouse de som en de plekkenlijst
leest zonder te tellen wat eslint al telde. Regel-ID: `lighthouse/repeated-strings`.

**De aanroep.** Lighthouse schrijft een klein runner-script naar een tijdelijke map en draait het
met `node` in de Node-root. Het script:

1. laadt `eslint` uit de `node_modules` van de root (`createRequire`);
2. maakt `new ESLint({ cwd, allowInlineConfig: false, overrideConfig: … })`, met in `overrideConfig`
   de regel als plugin-object en `'lighthouse/repeated-strings': 'error'`;
3. lint `.` en schrijft het resultaat als JSON naar stdout, in het formaat dat `parseESLint` al
   leest.

`allowInlineConfig: false` is het equivalent van `--no-inline-config`: een `eslint-disable`
verbergt de teller niet. De config van de adopter blijft gelden, dus ook zijn parser en zijn
ignores, zoals nu.

**Eén run of twee.** Bij voorkeur draait dezelfde runner ook `complexity` en
`sonarjs/cognitive-complexity` (sonarjs via `createRequire` uit de root), zodat er per Node-root
één eslint-run is. De Stop-hook heeft een tijdbudget (`execTimeout`), en twee runs verdubbelen het.
Blijkt dat in de spike onhaalbaar, dan een tweede run naast de bestaande CLI-run.
*(Keuze van de ontwerper; de bouwer mag terugvallen en zegt het in de PR.)*

**Flat config én eslintrc.** De huidige CLI-run werkt ook op eslint 8 met `.eslintrc`, zoals bij
Expo SDK ≤ 52 (`eslint-config-expo`). Die roots mogen na de upgrade niet `COULD NOT CHECK` worden:
dat maakt `check` exit 3, blokkeert de workflow en bevriest `tighten` voor alle assen. De runner
steunt daarom beide: bij flat config `overrideConfig` met een plugin-object; bij eslintrc de
legacy-`ESLint`-klasse (eslint 8, of `LegacyESLint` in eslint 9) met de optie `plugins`
(`{ lighthouse: plugin }`) en de regel in `overrideConfig.rules`. *(Keuze van de ontwerper, uit de
builder-check.)*

**Spike eerst.** Het plan begint met het bewijs dat beide wegen de regel laden en draaien: een
flat-config-root met `typescript-eslint`, een eslintrc-root op eslint 8, en een gewone JS-root.
Faalt een van de twee wegen, dan stopt de bouw en komt de keuze terug bij de gebruiker.

**Wanneer niet meetbaar** (allemaal `COULD NOT CHECK` voor de as `repeated_strings` van die root,
nooit nul):

- de bestaande redenen (geen `node_modules/eslint`, geen `npx`/`node`);
- een eslint ouder dan de versie die de spike vaststelt: de reden noemt de gevonden versie en de
  vereiste;
- de runner faalt of geeft onleesbare JSON;
- een fatale parsemelding in een bestand, zoals nu.

Wordt alleen de duplicatie-as niet gemeten, dan meten de complexiteitsassen gewoon door, net als nu
bij een ongepinde sonarjs.

**Expo.** `packLangs` meet `expo` al als `node`. Een repo met Expo krijgt het Node-pack ook
voorgesteld (beide `detect.toml` matchen dezelfde `package.json`), en daarmee de hook en de
workflow. Kiest een adopter het Node-pack af, dan meet `lighthouse complexity check` Expo nog wel,
maar draait er geen hook. `docs/complexity.md` zegt dat.

### 5.4 Baseline en ratel

```toml
[go]
cyclomatic_over_10 = 979
cognitive_over_15 = 560
repeated_strings = 412

[node]
cyclomatic_over_10 = 18
cognitive_over_15 = 4
repeated_strings = 7
```

- De loader kent de sleutel `repeated_strings` (int ≥ 0, een eigen regel in het bestand, zoals de
  andere sleutels). Een onbekende sleutel blijft een fout.
- **Overgang.** De sleutel is optioneel. Ontbreekt hij in een sectie die er wel is, dan is dat geen
  fout en geen rood: `check` en `show` zeggen
  `no baseline for <lang>.repeated_strings: run lighthouse init --upgrade, then lighthouse complexity tighten`,
  zoals nu bij een ontbrekende sectie. `tighten` schrijft hem dan met de gemeten waarde; voor de andere sleutels
  blijft `tighten` alleen verlagen. *(Keuze van de ontwerper: een bestaande baseline mag niet elke
  Stop-hook blokkeren. Python koos bij #387 voor een verplichte sectie, maar daar is de ratel geen
  Stop-hook.)*
- **Versieverschil.** De Stop-hook draait de `lighthouse` op PATH; CI draait de versie uit
  `.lighthouse/manifest.toml`. Na een `self-update` zonder `init --upgrade` zou een agent de sleutel
  met de nieuwe `tighten` schrijven, en weigert de oudere CI-versie hem (`unknown key`). Daarom
  noemt de hint eerst `lighthouse init --upgrade`; in een repo die al bij is, zegt die
  `No changes.`. Geen versielogica in de code. *(Besluit van de gebruiker.)*
- `check` is rood bij een stijging, met de bestaande regel
  `complexity-baseline.toml:<line>: counter-rise <lang>.repeated_strings — repeated-strings <n> > <base>`,
  gevolgd door de plekkenlijst: per bestand de waarden met ≥ 3 voorkomens en hun aantal, hoogstens
  `maxHard` regels.
- `--require-tight` geldt ook voor de nieuwe teller.
- `WriteBaseline` schrijft de sleutel als derde regel van de sectie, byte-stabiel.
- Geen nieuwe hook-regel: een stijging valt onder `counter-rise`, die al in `BLOCKING_RULES` van
  beide Stop-hooks staat en een canary heeft. Wel een extra canary-fixture die bewijst dat een
  stijging van `repeated_strings` de hook blokkeert. *(Keuze van de ontwerper.)*

### 5.5 Licentie en pin (AC1)

`docs/complexity.md` krijgt per taal een regel, naast de bestaande licentieparagraaf:

- **Go**: stdlib, in het binary; geen dependency, geen licentietoets nodig.
- **Node en Expo**: eigen regel, onder de licentie van lighthouse, in het binary. Eslint is een
  devDependency van de adopter (MIT) en wordt als los proces gestart. Geen nieuwe pin: de regel
  reist met de versie van het binary, die de manifest pint.
- Waarom niet `goconst` en niet `sonarjs/no-duplicate-string` (§4).

### 5.6 Registers, tests en documentatie

- **Tests Go**: elke positie van §5.1 telt; `""`, een aanroepargument, een toewijzing, een struct
  tag en een import tellen niet; `"a"` en `` `a` `` zijn één waarde; twee voorkomens tellen niet,
  drie wel en dragen alle drie bij; `//nolint` boven de regel verandert niets; gegenereerde code
  telt niet.
- **Tests Node, met nep-exec** (standaard `go test`): de runner-uitvoer lezen, som en plekkenlijst,
  `COULD NOT CHECK` bij een falende runner of onleesbare JSON, zoals de bestaande tests met
  `testdata/node/eslint.json`.
- **Tests Node, met echte eslint** (build-tag `canary`, in `internal/complexity`): dezelfde gevallen
  als Go in JS en TS, plus: een identifier-sleutel en `row.status` tellen niet, een type-literal
  telt niet, `eslint-disable` verandert niets; één flat-config-fixture en één eslintrc-fixture, elk
  met een eigen gepinde `package.json` en `package-lock.json` onder `testdata`. De CI-job `canary`
  draait al `go test -race -tags canary ./internal/complexity/` met setup-node en `npm ci` voor de
  Node-fixtures; die krijgt de nieuwe fixtures. Zo blijft de lokale `commit-test-gate` zonder
  `node_modules` groen, en is ontbrekende eslint in de canary-job rood, niet overgeslagen.
  *(Keuze van de ontwerper, uit de builder-check.)*
- **Tests baseline en ratel**: loader (sleutel aanwezig, ontbrekend, negatief, geen eigen regel);
  `check` rood bij stijging met plekkenlijst; ontbrekende sleutel is een hint, geen rood;
  `tighten` schrijft een ontbrekende sleutel en verlaagt een bestaande, nooit omhoog;
  `--require-tight`; `COULD NOT CHECK` als alleen de duplicatie-as niet meet.
- **Canary**: een fixture `counter-rise` voor `repeated_strings` onder
  `internal/complexity/testdata/{go,node}-complexity-gate/`.
- **Elders**: alles wat de sleutels `cyclomatic_over_10|cognitive_over_15` of het baselineformaat
  vastlegt (o.a. `internal/cli/complexity_test.go`, `internal/dispatch/testdata/decide/*.json`,
  `internal/packcontract`, `internal/repopins`) blijft groen of krijgt de sleutel.
- **Documentatie**: `docs/complexity.md` (de as, §5.1, de overgang, Expo, §5.5); de skills
  `pack/go/skills/go-standard/` en de Node-instructies onder `pack/node/instructions/` noemen de as
  waar zij de tellers noemen.
- **Dogfood**: `lighthouse complexity tighten` op lighthouse zelf schrijft `repeated_strings` in
  `complexity-baseline.toml`; daarna de dogfood-init uit `AGENTS.md` met `No changes.`.
- **Changelog**: `changelog.d/issue-796-stringdup-go-node.md`, `type: added`: de nieuwe as, en dat
  een bestaande baseline de sleutel krijgt met `lighthouse init --upgrade` en daarna
  `lighthouse complexity tighten`, in die volgorde: een sleutel die een nieuwer binary schreef, laat
  een CI op een oudere manifest-versie falen.

### 5.7 Uitstroom

- AC4 is al waar: de bullet in milestone #13 draagt `→ #796`.
- Na de merge: de bullet beslist alleen duplicatie. "Importlagen en directe imports" in dezelfde
  bullet blijven open; `/lighthouse-close-issue` meldt dat, zodat de bullet een eigen issue krijgt.

## 6. Acceptatie

| Criterium uit #796 | Bewijs |
|---|---|
| Per pack is het gereedschap gekozen, gepind en op licentie getoetst, met de reden vastgelegd | `docs/complexity.md` §5.5; §4 van deze spec |
| Elk van de drie packs krijgt een as die niet mag stijgen (of een gemotiveerde uitzondering) | Go- en Node-tests rood bij stijging; Expo via `packLangs` en `docs/complexity.md` |
| Een coverage-uitsluiting vraagt een schuldissue, voor zover het pack een coverage-ratel heeft | geen coverage-ratel in `pack/{go,node,expo}` (besluit 5); vastgelegd in deze spec |
| De milestone-bullet verwijst naar dit issue | milestone #13, *Nog niet vastgelegd* |

Verificatie: `[test_gate] command` uit `lighthouse.toml`, `lighthouse imports check`,
`lighthouse complexity check` op lighthouse zelf groen, en de dogfood-init met `No changes.`.

## 7. Aan de bouwer

- De precieze Engelse meldingen.
- Hoe de duplicatiemeting naast `Score` in de datastructuur komt (een `Score` is per functie, een
  literal niet).
- De minimale eslint-versie per weg (flat, eslintrc), uit de spike.
- Of het runner-script en de regel één bestand zijn.
- Volgorde en afkapping van de plekkenlijst.
