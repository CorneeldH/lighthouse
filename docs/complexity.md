# Complexiteitsgrens: een harde grens en een teller

`lighthouse complexity` meet de complexiteit van elke functie en houdt twee regels af. Een functie
boven de **harde grens** is rood. Het **aantal** functies boven de lage drempel mag niet stijgen. Dat
aantal heet de teller.

Naast de twee complexiteitstellers is er een derde as, `repeated_strings`: het aantal
herhaalde string-literals. Ook die mag niet stijgen (zie [Herhaalde strings](#herhaalde-strings)).

```
lighthouse complexity check|show|tighten|roots [--lang go|node]... [--require-tight]
```

Alleen `check` kent `--require-tight`; `show` en `tighten` weigeren de vlag.

Zonder `--lang` meet het commando de taalpacks uit `.lighthouse/manifest.toml`: `go` als `go`,
`node` en `expo` als `node`. Met `--lang` alleen die taal. Het commando raakt de config van de
adopter niet aan: er komt geen `.golangci.yml` of `eslint.config.*` bij.

## De norm

| | Cyclomatisch | Cognitief |
|---|---|---|
| Harde grens: een functie erboven is rood | 20 | 25 |
| Teller: het aantal functies erboven mag niet stijgen | 10 | 15 |

Gelijk aan de grens is groen. Alleen een score strikt erboven telt.

De harde grens werkt per functie en geldt altijd. De teller werkt per taal en vergelijkt het aantal
met de [baseline](#de-baseline). Zo mag bestaande schuld blijven staan, maar groeit hij niet.

## De drie subcommando's

### `check`

`check` controleert de harde grens en de teller. Elke bevinding is één regel op stdout:

```
<bestand>:<regel>: <ID> <functie> — <as> <score> > <grens>
```

`<ID>` is `hard-cyclomatic`, `hard-cognitive` of `counter-rise`. `check` toont hoogstens 20 harde
bevindingen, en daarna `… and N more`.

Bij een stijging van `repeated_strings` volgt op de `counter-rise`-regel de plekkenlijst: per bestand
de waarden met minstens drie voorkomens en hun aantal, hoogstens 20 regels.

Bij `counter-rise` wijst `<bestand>:<regel>` naar de sleutel in `complexity-baseline.toml`. De
functienaam is dan `<taal>.<sleutel>`, bijvoorbeeld `go.cognitive_over_15`. Is het aantal lager
dan de baseline, dan volgt een hint: `go.cognitive_over_15 dropped from 5 to 3: run lighthouse
complexity tighten`.

Met `--require-tight` is een teller onder zijn baseline rood (exit `1`), met de `dropped`-regel als
bevinding. Zonder de vlag blijft het een hint. Zo dwingt CI af dat de PR die de teller verlaagde ook
de baseline verlaagt.

Ontbreekt de baseline of de sectie van een taal, dan controleert `check` toch de harde grens. Alleen
de teller slaat over, met `no baseline for <taal>: run lighthouse complexity tighten --init`. Ook met
`--require-tight` blijft een ontbrekende sectie een hint.

### `show`

`show` oordeelt niet. Het print per taal en as het aantal, met de baseline erbij, en daarna de
functies boven de harde grens:

```
go cyclomatic_over_10 = 4 (baseline 6)
go cognitive_over_15 = 2 (baseline 2)
```

Een as die niet te meten is, heet `<taal> <sleutel> not measurable`. `show` toont ook
`<taal> repeated_strings = <n> (baseline <m>)`, en `<taal> repeated_strings = <n> (no baseline)` zolang
de sleutel in de baseline ontbreekt.

### `tighten`

`tighten` verlaagt de baseline naar de gemeten aantallen. Het verhoogt nooit. Per verlaagde waarde
print het `go.cognitive_over_15 lowered from 5 to 3`. Een ontbrekende `repeated_strings` schrijft
`tighten` wel, met de gemeten waarde (`go.repeated_strings set to 412`); zie
[de overgang](#de-overgang-voor-een-bestaande-baseline). Staat een teller boven de baseline, dan is het
resultaat rood en schrijft `tighten` niets. Is een actieve taal niet volledig meetbaar, dan blijft
het bestand zoals het is.

Zonder `complexity-baseline.toml` schrijft `tighten` niets: het geeft `COULD NOT CHECK — no
complexity-baseline.toml: run lighthouse complexity tighten --init` en exit `3`. Een repo zonder
`.lighthouse/manifest.toml` heeft zonder `--lang` geen taal om te meten: `check`, `show` en `tighten` printen dan
`complexity: no .lighthouse/manifest.toml: no language to check` en geven exit `0`.

`tighten --init` is bedoeld voor de eerste keer. Het schrijft de gemeten aantallen van de actieve
talen in de baseline en print `wrote complexity-baseline.toml`. Het overschrijft de secties van die
talen, ook als de baseline er al was, en controleert niet op een stijging: een waarde kan dus
omhooggaan. Secties van talen die niet actief zijn, blijven staan. Een baseline die niet laadt,
vervangt `--init` als geheel, met de regel `complexity-baseline.toml did not load (<reden>):
replaced` en exit `0`.

## Exitcodes

| Uitkomst | Exitcode |
|---|---|
| groen | `0` |
| rood: een functie boven de harde grens, een teller boven de baseline, of met `--require-tight` een teller onder de baseline | `1` |
| `COULD NOT CHECK`, met de reden op stderr | `3` |

`3` geldt ook voor een gebruiks- of configfout: een onbekend subcommando, een onbekende `--lang`,
een extra argument of een kapotte baseline. Rood wint: is één as rood en een andere niet meetbaar,
dan is het resultaat exit `1`. De niet meetbare as staat dan toch op stderr. Dat geldt ook voor een
kapotte baseline: de harde grens hangt niet van de baseline af, dus een functie erboven geeft exit
`1`, met de fout in de baseline op stderr.

## De baseline

De baseline is `complexity-baseline.toml` in de root van de repo. Per actieve taal staat er één
sectie, met drie sleutels, waarvan `repeated_strings` optioneel is:

```toml
# Maintained by "lighthouse complexity tighten": values may only go down.
# Per language: the number of functions above the counter threshold.

[go]
cyclomatic_over_10 = 0
cognitive_over_15 = 0
repeated_strings = 0

[node]
cyclomatic_over_10 = 0
cognitive_over_15 = 0
repeated_strings = 0
```

De lader is strikt en faalt dicht. Een onbekende sectie (`[golang]`), een onbekende sleutel, een
ontbrekende sleutel (behalve `repeated_strings`, zie hieronder), een waarde die geen geheel getal is en een negatief getal geven exit `3` bij
`check`, `show` en `tighten`, met de naam van de sleutel. Alleen `tighten --init` vervangt zo'n
bestand. Een typo als `cognitive_over15` wordt dus nooit stil genegeerd.

### De overgang voor een bestaande baseline

`repeated_strings` is optioneel. Een baseline van vóór deze as heeft de sleutel niet, en dat is geen
fout en geen rood: `check` en `show` zeggen
`no baseline for <taal>.repeated_strings: run lighthouse init --upgrade, then lighthouse complexity tighten`,
en meten de andere assen gewoon door. Doe dan in deze volgorde:

1. `lighthouse init --upgrade`. In een repo die al bij is, zegt dat `No changes.`
2. `lighthouse complexity tighten`. Dat schrijft de sleutel met de gemeten waarde.

De volgorde telt. De Stop-hook draait de `lighthouse` op het PATH, CI de versie uit
`.lighthouse/manifest.toml`. Schrijft een nieuwer binary de sleutel terwijl de manifest nog een
oudere versie noemt, dan weigert de CI de baseline (`unknown key`).

Je verlaagt de baseline met `lighthouse complexity tighten`. Een waarde met de hand verhogen is
mogelijk, maar het staat in de diff van de PR en dus in de review. In CI dwingt
`lighthouse complexity check --require-tight` af dat de PR die de teller verlaagde, ook de baseline
verlaagt.

## Herhaalde strings

De as `repeated_strings` telt voor Go en Node hoe vaak een string-literal terugkomt op een plek waar
een tikfout niemand opvalt. Het is dezelfde regel als de duplicatie-as van Python, vertaald per taal.
Alleen een literal op een van de posities hieronder telt. **Per bestand** telt lighthouse de
voorkomens per waarde; elke waarde met minstens 3 voorkomens draagt al haar voorkomens bij. De
teller is de som over alle gemeten bestanden.

De waarde telt, niet de spelling: in Go zijn `"open"` en `` `open` `` dezelfde literal; in JS en TS
`'open'`, `"open"` en `` `open` `` (zonder expressies) ook.

| Taal | Positie | Voorbeeld |
|---|---|---|
| Go | operand van `==` of `!=` | `status == "pending"` |
| Go | sleutel in een composite literal (een map) | `map[string]int{"open": 1}` |
| Go | index | `row["status"]` |
| Go | `case` van een expressie-`switch` | `case "pending":` |
| JS/TS | operand van `===`, `!==`, `==`, `!=` | `status === "pending"` |
| JS/TS | linker operand van `in` | `"status" in row` |
| JS/TS | string-sleutel in een object, ook een berekende (`{["a"]: 1}`) | `{ "open": 1 }` |
| JS/TS | berekende property | `row["status"]` |
| JS/TS | `case` van een `switch` | `case "pending":` |

Wat niet telt, in beide talen: de lege string `""`; alles buiten de posities hierboven (argumenten
van aanroepen, toewijzingen, returns, struct tags, imports, logberichten); een identifier-sleutel
(`{ open: 1 }`) en een gewone property (`row.status`), omdat dat namen zijn die de compiler of de
bundler controleert; en in TypeScript alles in een type (`type S = "open" | "closed"`).
Python telt ook een string in een tuple of lijst achter `in`; Go heeft geen `in` en het
JS-equivalent is een aanroep, dus die telt hier niet.

Een `//nolint` of `eslint-disable` verandert de teller niet. Ook testcode telt; gegenereerde Go-code
niet.

### Node en Expo

De meting is een eigen ESLint-regel, `lighthouse/repeated-strings`, die in het binary zit. Lighthouse
meet een Node-root met een **eigen, vastgepinde meetset**, niet met de linter of de config van de
repo: een root die met Biome lint, of waar niets is geïnstalleerd, wordt dus net zo gemeten. De
meetset is eslint, `eslint-plugin-sonarjs`, `typescript` en `typescript-eslint`, met exacte versies
in het binary (dezelfde als de devDependencies van `web/`). Lighthouse installeert hem bij het eerste
gebruik met `npm ci --include=dev --ignore-scripts` in `<cache>/node-measure/<hash van de lockfile>`, met `<cache>`
gelijk aan `$XDG_CACHE_HOME/lighthouse` als dat een absoluut pad is (een relatief pad is volgens de
XDG-spec ongeldig en telt niet), of anders `~/.cache/lighthouse`. Daarna is het een cache-treffer.
Een halve installatie wordt nooit gebruikt: het bestand `.complete` komt pas na een geslaagde `npm ci`.

Daarna schrijft lighthouse een klein runner-script naar een tijdelijke map en draait het met `node` in
de Node-root, tegen de meetset. Het script zet de regel erbij met `allowInlineConfig: false` en leest
de uitkomst. Dezelfde run meet ook `complexity` en `sonarjs/cognitive-complexity`, zodat er één
eslint-run per root is. De runner gebruikt geen config van de adopter: een eigen parser voor
TypeScript en JSX zit erin. In een git-repository meet de runner alleen de bestanden die git volgt of
niet negeert (`git ls-files --cached --others --exclude-standard`), zodat build-uitvoer uit
`.gitignore` (`out/`, `.expo/`, `.turbo/`) buiten de meting blijft en een nieuw, nog niet toegevoegd
bestand er wel in zit. Buiten git, of als git faalt, loopt de runner zelf door de root. In beide
gevallen worden `node_modules`, `dist`, `build`, `coverage` en `.next` overgeslagen.

Mislukt de installatie van de meetset (geen `npm` op PATH, geen netwerk, een `npm ci` die faalt), dan
is de Node-root `COULD NOT CHECK`, voor alle assen, met de reden erbij. Dat geldt ook voor `tighten`,
dat dan weigert te schrijven.

Faalt de runner op een andere manier (exit `2`) of geeft hij onleesbare JSON, dan is de hele
Node-root `COULD NOT CHECK`, voor alle assen. Alleen een onleesbare `lighthouse/repeated-strings`-melding
maakt alleen die as onmeetbaar. Nooit een stil nul.

Expo telt als Node: `lighthouse complexity` meet `expo` als `node`. Een repo met Expo krijgt het
pack `node` ook voorgesteld, en daarmee de Stop-hook en de workflow. Kiest een adopter het pack
`node` af, dan meet `lighthouse complexity check` Expo nog wel, maar draait er geen hook.

### Gereedschap, licentie en pin per pack

| Pack | Gereedschap | Licentie en pin | Reden |
|---|---|---|---|
| `go` | `go/ast` uit de stdlib, in het binary | geen dependency, geen toets nodig | `goconst` telt elke string, is met `//nolint` te onderdrukken en leeft in een `.golangci.yml` die lighthouse niet levert |
| `node` | eigen eslint-regel, in het binary, en een meegebrachte meetset (eslint, sonarjs, typescript, typescript-eslint) | de regel onder de licentie van lighthouse; de meetset is vastgepind in het binary en draait als los proces (eslint MIT); de pins reizen met het binary dat de manifest pint | `sonarjs/no-duplicate-string` heeft andere semantiek (minimaal 10 tekens, niet positie-gebonden) |
| `expo` | als `node` | als `node` | Expo meet als `node`; geen eigen as |

Een coverage-ratel bestaat in geen van deze packs, dus er is geen coverage-uitsluiting die een
schuldissue vraagt.

## Waarom `//nolint` en ignore-directives niet werken

De grens is geen uitweg per functie. Een kale `//nolint`, ooit voor een andere linter geschreven,
zou de grens ongemerkt verbergen. Daarom meet `lighthouse complexity` buiten golangci-lint om.

- **Go.** `lighthouse complexity` parst met `go/parser` zonder `parser.ParseComments`. `//nolint`,
  `//gocyclo:ignore` en `//gocognit:ignore` zijn dan niet eens zichtbaar. Een functie met zo'n
  regel erboven telt gewoon mee.
- **Node.** De meting draait eslint zonder inline config (`--no-inline-config`, in de runner
  `allowInlineConfig: false`). Een `eslint-disable` heeft geen effect.
  De eslint-config van de repo telt niet mee, dus ook een ignore daarin, zoals
  `globalIgnores(['src/api/**'])`, sluit niets uit van de meting.

Wat wel telt:

- Go: alle `.go`-bestanden die git volgt, plus nieuwe `.go`-bestanden die git niet negeert (ook
  zonder `git add`), ook testcode en bestanden achter een build-tag.
- Go: niet een pad met een segment `testdata`, `node_modules` of `vendor`.
- Go: niet gegenereerde code met de standaardkop (`// Code generated … DO NOT EDIT.` vóór de
  `package`-regel), net als bij golangci-lint. Zo'n kop is het Go-equivalent van de
  `globalIgnores` hierboven: hij staat zichtbaar in het bestand en dus in de review.

## Node: eslint en de plugin

De cyclomatische as meet de eslint-regel `complexity`. De cognitieve as meet
`sonarjs/cognitive-complexity` uit `eslint-plugin-sonarjs`. De meting draait per Node-root met
`node <tijdelijke map>/runner.mjs --measure-dir <meetset>`: het runner-script uit het binary, dat
eslint en de plugin uit de meetset in de cachemap laadt (zie [Node en Expo](#node-en-expo)),
`allowInlineConfig: false` zet en de twee regels plus `lighthouse/repeated-strings` draait (zie
[Herhaalde strings](#herhaalde-strings)). De meting leest alleen de genoemde regels uit de JSON. Er is
geen terugval op `npx` of op de eslint van de repo.

Een Node-root die niet te meten is, geeft nooit een stil groen:

- `node` niet op PATH: `COULD NOT CHECK`, met de reden `node is not on PATH, needed for the Node
  root <root>; install Node.js`, en exit `3`.
- De meetset niet te installeren: `COULD NOT CHECK`, met de reden. Bijvoorbeeld `npm is not on PATH,
  needed to install the measurement set; install Node.js`, of `npm ci for the measurement set exited
  <code>: <eerste regel>` (geen netwerk, geen schrijfrecht op de cachemap).
- Een bestand dat eslint niet kan parseren (een fatale melding): `COULD NOT CHECK`, exit `3`. Elk
  zo'n bestand krijgt een eigen regel op stderr, `<bestand>:<regel>: eslint could not check this
  file: <melding van eslint>`.

De adopter pint niets: de pins van de meetset zitten in het binary. De meetset (`internal/complexity/eslint/measure/`) deelt zijn pins met `web/package.json`; `TestMeasureSetPinsMatchWeb` is rood als ze verschillen.

## De licentie van sonarjs

`eslint-plugin-sonarjs` heeft de licentie LGPL-3.0-only. De toets voor de licentie:

- Lighthouse levert de plugin niet mee in het binary. Het binary bevat alleen de lockfile van de
  meetset; `npm ci` haalt de plugin bij het eerste gebruik uit het npm-register, in de cachemap van de
  gebruiker.
- Lighthouse linkt er niet tegen. Het draait `eslint` met de plugin als los proces.
- De LGPL legt daarom lighthouse en de adopter geen plicht op. De plugin wordt niet gewijzigd en
  niet met lighthouse verspreid.

De Go-libraries `github.com/fzipp/gocyclo` (BSD-3-Clause) en `github.com/uudashr/gocognit` (MIT)
zitten in het lighthouse-binary. Ze zijn gepind in `go.mod`.

## De Stop-hooks

Het pack `go` heeft de Stop-hook `go-complexity-gate`, het pack `node` de Stop-hook
`node-complexity-gate`. Ze draaien `lighthouse complexity check --lang go` of `--lang node` aan het
einde van een beurt, zodat de sessie een te complexe functie nog met de context oplost.

- Een hook meet alleen een checkout waarin de beurt een pad van zijn taal raakte: voor `go` een
  `.go`-bestand of `go.mod`, voor `node` een JavaScript- of TypeScript-bestand, `package.json` of een
  `eslint.config.*`; voor allebei ook `complexity-baseline.toml`, zodat een beurt die alleen de
  baseline wijzigt de hook triggert. Die checkout meet hij helemaal, voor `node` elke Node-root
  erin: de teller telt over de hele repo.
- Een bevinding (`hard-cyclomatic`, `hard-cognitive` of `counter-rise`) blokkeert met exit 2 en gaat
  terug naar het model.
- Is de meting groen maar heeft ze iets te melden, zoals `no baseline for <taal>: run lighthouse
  complexity tighten --init` of een teller die daalde, dan geeft de hook die regels door als
  `systemMessage`, voorafgegaan door zijn naam. Hij blokkeert dan niet.
- Kan een hook niet meten, dan meldt hij `COULD NOT CHECK` als `systemMessage` en eindigt hij met exit 0.
  Zolang het usage-alarm staat, meldt hij `not checked`.
- Een meting heeft 100 seconden, voor alle Node-roots samen; de hook zelf stopt na 120. Een run
  (ook de installatie van de meetset) die dan nog loopt, en elke root die daarna nog aan de beurt was, telt als niet meetbaar.
- Er is geen sleutel om ze uit te zetten. Op het level `light` staan ze uit, net als `go-lint-gate`.

## De CI-stap voor een adopter

`lighthouse init` installeert de CI-stap als workflow: `lighthouse-go-complexity.yml` met het pack `go` en
`lighthouse-node-complexity.yml` met het pack `node`. Een rode meting (exit `1`) en `COULD NOT CHECK` (exit `3`) blokkeren dan de PR; een
losse `- run:`-stap is niet meer nodig.

- Beide workflows halen de lighthouse-versie van `.lighthouse/manifest.toml`.
- De Node-workflow draait `npm ci` in elke root die `lighthouse complexity roots --lang node` noemt, en eist
  daar een `package-lock.json`. Voor de meting zelf is dat niet meer nodig, want die installeert haar
  eigen meetset (zie [Node en Expo](#node-en-expo)); alleen de workflow doet het nog. Node draait op `lts/*`. Een adopter met een eigen
  Node-eis kan dat in de geïnstalleerde kopie niet aanpassen, want `init` overschrijft die.
- Op GitLab installeert init geen workflows; daar zet de adopter de CI-job zelf op: de lighthouse-binary
  installeren, voor Node `npm ci` draaien in elke Node-root, en dan `lighthouse complexity check --lang go|node`.

Een adopter die ook een strakke baseline wil, voegt `--require-tight` toe aan de check (zie hieronder); dat vraagt een eigen
aanpassing van de job, want de geïnstalleerde workflows draaien `lighthouse complexity check --lang go|node` zonder die vlag.
Draai zo'n stap op `pull_request`, niet op een push naar `main`. Verlagen twee PR's allebei de teller,
dan blijft de baseline te hoog na de tweede merge. De volgende PR is dan rood; draai
`lighthouse complexity tighten` en commit het bestand om het op te lossen.

## Beginnen met schuld

Een repo met bestaande complexe functies begint zo:

1. Draai `lighthouse complexity show`. Dat toont de aantallen en de functies boven de harde grens.
2. Draai `lighthouse complexity tighten --init`, één keer. Dat schrijft `complexity-baseline.toml` uit de
   gemeten aantallen. Commit het bestand.
3. Los de functies boven de harde grens op. Zolang er één staat, is `check` rood (`hard-cyclomatic`
   of `hard-cognitive`). Het baselinebestand verbergt die functies niet.
4. Verlaag de baseline na een opruiming met `lighthouse complexity tighten`. Met `--require-tight` in de
   CI-stap dwingt CI dat af: een PR die een teller verlaagt, moet ook de baseline verlagen
   (zie [de CI-stap](#de-ci-stap-voor-een-adopter)).

Los een te complexe functie op door een beslissing achter een eigen type of functie te verbergen,
met een eigen test. Knip haar niet in stukken die alleen samen te begrijpen zijn.
