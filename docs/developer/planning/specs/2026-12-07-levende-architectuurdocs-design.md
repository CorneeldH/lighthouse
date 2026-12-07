# Ontwerp: levende architectuurdocs, overzicht op elk niveau

Datum: 2026-12-07 · Issue: volgt na deze spec, via `/lighthouse-write-issue` · Blokkeert: #622 ·
Aanleiding: [Agentic Engineering Patterns](https://simonwillison.net/guides/agentic-engineering-patterns)
(Simon Willison) en [software-for-agentic-age](https://github.com/IndrajeetPatil/software-for-agentic-age).

## 1. Intent

Lighthouse moet op elk niveau overzicht geven: van wat het product is tot de code. Er zijn twee assen:

| As | Niveau | Bestaat |
|---|---|---|
| Structuur | product: de kaarten in `docs/site/` | ja |
| | **systeem**: de areas en hoe ze van elkaar afhangen | nee |
| | **area**: hoe een area nu werkt | nee |
| | package: de `// Package`-comment, leesbaar met `go doc` | ja, 123 van 125 Go-packages (`internal/canary` en `internal/repopins` missen) |
| | code | ja |
| Tijd | roadmap: milestones en de kaart | ja |
| | dagboek: `lighthouse report` | machinerie ja, nooit gecommit; apart issue |

Deze spec vult de twee ontbrekende niveaus op de structuuras: systeem en area. Wat er nu is over hoe
de code werkt, staat in 81 specs en 174 plannen. Die beschrijven hoe iets *ooit* gebouwd werd en
drijven daarna af. De richtingsdocs in `docs/developer/areas/` zeggen waar een area heen gaat, niet
hoe hij nu werkt.

Het doel is overzicht, geen herstel van verloren grip: wie op een niveau binnenkomt, ziet het geheel
van dat niveau en kan één stap inzoomen (`uitgangspunt F`).

## 2. Lezers

In volgorde van de strategie:

| Lezer | Taak | Niveau |
|---|---|---|
| Corneel | "Hoe werkt X nu, en hoe hangt het samen?" | systeem, area |
| Zijn eigen agent | Een issue in lighthouse oppakken zonder specs te lezen | area, package |
| Agent van een ander | Lighthouse gebruiken; dat is project A (zie §8), dat hierop bouwt | systeem |
| Developer | Eerst gebruiken via een agent, dan beoordelen of hij het wil, pas daarna bijdragen | systeem, dan area |

## 3. Doelen, niet-doelen, anti-doelen

**Doelen**

1. Een systeemdoc dat de areas en hun onderlinge afhankelijkheden toont, op één scherm.
2. Eén architectuurdoc per area die eenheden bezit (§5.2): wat hij doet, zijn packages, zijn hoofdstromen, zijn invarianten,
   waar je begint met lezen, welke aanpakken zijn afgewezen en welke valkuilen bekend zijn.
3. Wat uit de code af te leiden is (packagelijsten, afhankelijkheden), wordt gegenereerd uit één bron:
   de code (`uitgangspunt E`).
4. Een check faalt zodra de docs en de code uit elkaar lopen (`uitgangspunt D`).

**Niet-doelen** (in deze versie)

- Generiek maken in `pack/core` voor elke repo. Eerst bewijzen in lighthouse zelf (`uitgangspunt G`);
  generiek is een vervolg.
- Publiceren op de site, `llms.txt`, `.md`-mirrors: dat is project A (§8).
- Specs en plannen omzetten naar levende docs, en de regel dat de PR de docs bijwerkt: dat is #622.
- Het dagboek: een apart, klein issue.
- CLI-agentvriendelijkheid (`--json`, een exit-code-contract): een apart vervolg.
- Controle op Go-symbolen in de proza; alleen paden worden gecontroleerd.
- Dekking eisen voor hooks, scripts, workflows en `web/`: die staan met de hand in de front matter,
  met een gecontroleerd pad (§5.2).

**Anti-doelen** (falen, ook als het technisch werkt)

- Docs die er actueel uitzien maar het niet zijn: een check die niet kan draaien, zegt
  `COULD NOT CHECK`, nooit stil groen (`uitgangspunt C`).
- Een muur van gegenereerde tekst die niemand leest. Het systeemdoc past op één scherm; een area-doc
  is overzicht met links omlaag, geen kopie van de code.
- Tekst die een LLM in CI genereert of herschrijft zonder dat iemand hem reviewt (`strategie/S6`).

## 4. Approaches

1. **Met de hand geschreven area-docs, met een check.** Simpel, maar elke packagelijst en elk
   diagram is handwerk dat afdrijft. Afgewezen.
2. **Gegenereerd skelet plus geschreven proza.** Gekozen. Een generator schrijft de delen die uit de
   code volgen; een agent schrijft de proza in de PR. De check genereert opnieuw en vergelijkt, zoals
   CI dat al doet met `init --upgrade` en `No changes.`.
3. **Alles genereren bij publiceren, met een LLM in CI.** Niet deterministisch, niet gereviewd, botst
   met `uitgangspunt D` en `strategie/S6`. Afgewezen.

## 5. Ontwerp

### 5.1 Waar het staat

- `docs/architecture/README.md`: het systeemniveau.
- `docs/architecture/<area>.md`: één bestand per area.

De map komt uit een nieuwe sleutel `[paths] architecture` in `lighthouse.toml`; lighthouse zet hem op
`docs/architecture`. `init` seedt niets en kent de sleutel alleen als configuratie (generiek maken is
een niet-doel). Is de sleutel niet gezet, dan schrijft `generate` niets en zegt `check` op stderr in
één regel dat de architectuurdocs niet aanstaan, met exit 0. Dat volgt `lighthouse direction check`,
maar luider: één regel in plaats van niets. *(Keuze van de ontwerper.)*

**Eén lijst met areas.** De area-docs gebruiken precies de areas van de `2-area:*`-labels uit
[de labeltaxonomie](../../labels.md) en van de richtingsdocs in `[paths] areas`
(`docs/developer/areas/`): nu `core`, `dispatcher`, `init`, `meta`, `packs`, `product`, `server` en
`usage`. Er komt geen tweede lijst (`uitgangspunt E`). Een architectuurdoc zonder richtingsdoc met
dezelfde naam is een bevinding.

Een area die geen enkele eenheid bezit (§5.2), krijgt geen area-doc. Dat geldt mogelijk voor `product`
en `meta`, die weinig Go-code hebben. De check leidt dat af uit de indeling en houdt er geen lijst met
uitzonderingen voor bij. Het systeemdoc noemt zo'n area wel: een rij met de areanaam, een link naar
zijn richtingsdoc en de tekst "no code of its own", zonder `summary`. Een area die wel eenheden bezit
maar geen doc heeft, is een bevinding. *(Eigen keuze na de spec-review, r1-f1.)*

**Taal: Engels.** `[project] code_language` is `en`, de packagecomments zijn Engels, en project A
publiceert deze docs voor agents van anderen. De richtingsdocs blijven Nederlands. Om dat vast te
leggen gaat `docs/architecture/**` in `[project] code_language_paths`. Dan geldt de bestaande regel in
`AGENTS.md` ("everything under `code_language_paths` is English") ook voor de agents die de docs via
#622 bijwerken. Er komt geen losse uitzonderingsregel. *(Keuze van de ontwerper.)*

### 5.2 Wat bij een area hoort: eenheden

Een *eenheid* is wat op packageniveau staat. Niet alles in de repo is een Go-package, dus per soort
staat vast waar de beschrijving vandaan komt:

| Soort | Wat | Beschrijving komt uit | Bij precies één area |
|---|---|---|---|
| Go-package | elk package uit `GOOS=linux go list -tags e2e ./...`, ook onder `ci/`, `cmd/`, `tools/`, `e2e/` en `pack/` | de `// Package`-comment | ja, de check dwingt het af |
| Skill | elke map `pack/*/skills/<name>/` | `description` in de frontmatter van `SKILL.md`, zie hieronder | ja, de check dwingt het af |
| Overig pad | bijvoorbeeld `web/`, `pack/*/hooks/`, `pack/*/scripts/`, `pack/*/workflows/`, `docs/site/`, `.github/workflows/` | één regel die met de hand in de front matter staat | nee: de check controleert alleen of het pad bestaat |

**Go-packages vinden.** Alle Go-bestanden van `e2e/` staan achter de buildtag `e2e`, dus zonder
`-tags e2e` ziet `go list` dat package niet. Generator en check gebruiken daarom
`GOOS=linux go list -tags e2e`. Komt er later een package achter een andere tag, dan hoort die tag
erbij. *(Eigen keuze na de spec-review, r1-f5.)*

**Skills vinden.** Een skill heeft één gedeelde `SKILL.md`, of twee varianten onder `claude/SKILL.md`
en `agents/SKILL.md`. Dat is dezelfde regel als in `internal/packcontract` (`variants` in
`helpers_test.go`). Bij twee varianten is `claude/SKILL.md` de bron van de beschrijving. Een skill
zonder een van beide vormen is een bevinding. *(Eigen keuze na de spec-review, r1-f2.)*

De derde soort valt in deze versie bewust buiten de dekkingseis. Hooks, scripts, workflows en `web/`
hebben geen vaste plek voor een beschrijving. Die plek kiezen is een vraag per soort, en project A
moet hem toch generiek beantwoorden (§8). *(Keuze van de ontwerper.)*

Elke area-doc draagt in zijn front matter welke eenheden erbij horen. Paden zijn relatief aan de
repo-root, met `/...` voor een subboom:

```yaml
---
area: dispatcher
summary: Starts, resumes, merges and returns runs unattended, within the usage brake.
packages:
  - internal/dispatch
  - internal/runs/...
skills:
  - pack/core/skills/start-issue
paths:
  - path: .github/workflows/loop-roadmap.yml
    summary: Runs the roadmap loop on a schedule.
---
```

`summary` is één regel van hoogstens 120 tekens en komt in het systeemdoc. Het contract is een regel,
geen zin: één zin is niet deterministisch te herkennen. Een ontbrekende of lege `summary`, een waarde
over meer dan één regel of een waarde boven 120 tekens is een bevinding (§5.5). *(Eigen keuze na de spec-review,
r1-f7 en r2-f2.)*

### 5.3 Wat gegenereerd wordt

Tussen markers in de stijl van de managed blocks van `internal/agentsmd`
(`<!-- lighthouse:begin architecture -->` … `<!-- lighthouse:end architecture -->`). Buiten de
markers raakt de generator niets aan.

**Per area-doc:**

- een tabel met per eenheid het pad (als link) en de eerste zin van de beschrijving uit §5.2;
- *Depends on*: de areas waarvan packages van deze area importeren;
- *Used by*: de areas die packages van deze area importeren.

**In het systeemdoc:**

- een tabel met per area die eenheden bezit de link naar zijn doc en zijn `summary`; een area zonder
  eenheden krijgt de rij uit §5.1 (link naar het richtingsdoc, "no code of its own");
- een Mermaid-diagram van de afhankelijkheden tussen areas (alleen tussen areas, niet tussen
  packages: dat blijft één scherm).

Afhankelijkheden komen uit de importgraaf van `GOOS=linux go list -tags e2e -json ./...`, alleen imports binnen de module.
Testimports tellen niet mee. De uitvoer is deterministisch: gesorteerd, zonder tijdstempel, en met
een vaste `GOOS=linux`, zodat `generate` op macOS en Windows hetzelfde schrijft als CI. Er zijn
bestanden met build tags. *(Keuze van de ontwerper.)*

### 5.4 Wat geschreven wordt

Elke area-doc heeft deze kopjes, in deze volgorde, buiten de markers. Ze zijn een contract dat code
leest, dus ze krijgen elk een sleutel in `.lighthouse/headings.toml`, met een `nl`- en een
`en`-variant, zoals de kopjes die `direction check` leest. Lezen accepteert elke variant. De docs
zelf schrijven de `en`-variant, omdat ze Engels zijn (§5.1), ook al is `[project] language` `nl`.
*(Keuze van de ontwerper.)*

1. *What it does*: een korte alinea.
2. *Main flows*: de belangrijkste stromen door de area, met de packages die ze dragen.
3. *Invariants*: wat altijd waar moet zijn op het niveau van de area, over packages heen. Elke
   invariant is een bullet die de test noemt die hem bewaakt, tussen backticks: een testbestand
   (`internal/dispatch/claim_test.go`) of een testbestand met een testnaam
   (`internal/dispatch/claim_test.go:TestClaimOnce`). Zie §5.5 voor wat de check daarvan nagaat.
   Een invariant zonder test mag alleen met de letterlijke markering `(no test yet)`. Dat is luid,
   niet stil (`uitgangspunt C`): de check telt die markeringen en meldt het aantal per doc op
   stderr, maar ze maken de check niet rood. *(Keuze van de ontwerper.)*
4. *Where to start reading*: twee à drie bestanden of packages.
5. *Rejected approaches*: wat geprobeerd of overwogen is en waarom niet. Mag in deze versie
   `None recorded yet.` zijn; #622 vult het uit de specs.
6. *Known pitfalls*: wat bij werk in deze area steeds misgaat. Hier komt terecht wat #723 (reflect)
   leert uit terugkerende reviewbevindingen over deze area. Mag in deze versie `None recorded yet.`
   zijn.

**Lengte.** Een area-doc moet in de context van een agent passen. Het systeemdoc is hoogstens 100
regels, een area-doc hoogstens 300, het gegenereerde blok meegeteld. Past een area er niet in, dan is
dat een signaal: de area is te groot, of de proza beschrijft wat in een package hoort. Dat zegt de
check, en hij eist niet dat de doc ingekort wordt tot het past. *(Keuze van de ontwerper; de getallen
mag de bouwer bijstellen na de eerste vulling, met de reden in de PR.)*

Het systeemdoc heeft één alinea proza boven het diagram: hoe lighthouse als geheel draait (binary,
hooks, packs, `serve`, `tick`).

De eerste vulling van alle area-docs hoort bij dit werk: een agent schrijft ze uit de code en de
richtingsdocs, een mens reviewt in de PR. Daarna houdt #622 ze actueel.

### 5.5 Commando's

Naar het voorbeeld van `lighthouse direction check`:

```text
lighthouse architecture generate   # schrijft de blokken tussen de markers
lighthouse architecture check      # verandert niets, meldt bevindingen
```

`check` meldt elke bevinding als `path:line: message`, met deze exitcodes:

| Exit | Betekenis |
|---|---|
| 0 | Geen bevinding |
| 1 | Minstens één bevinding |
| 2 | `COULD NOT CHECK`: geen repo-root, `go list` faalt, of een front matter die niet te parsen is |

De bevindingen:

- een Go-package of skill dat bij geen area hoort, of bij meer dan één;
- een pad in `packages`, `skills` of `paths` dat naar niets wijst;
- een skill zonder `description` in de frontmatter van zijn bron-`SKILL.md` (§5.2);
- een `summary` die ontbreekt, leeg is, over meer dan één regel loopt of langer is dan 120 tekens;
- een relatieve Markdown-link in een architectuurdoc die naar niets wijst. `md-link-check` vangt dat
  alleen bij het schrijven van het doc zelf, en alleen in Claude Code. Een doel dat later verdwijnt,
  vangt alleen deze check. Hij gebruikt daarvoor `internal/mdlinks`. *(Eigen keuze na de
  spec-review, r1-f6.)*
- een invariant zonder testverwijzing en zonder `(no test yet)`;
- een testverwijzing waarvan het bestand niet bestaat (`git ls-files`), of waarvan de testnaam
  niet in dat bestand staat als testfunctie (in Go: `func <Name>(`). Dit vangt een test die
  verdwijnt of hernoemd wordt. Een test die nog bestaat maar de invariant niet meer bewaakt, vangt
  het niet; daarvoor is de review in de PR;
- een doc boven de maximale lengte uit §5.4;
- een package zonder packagecomment (`internal/canary` en `internal/repopins` krijgen er bij dit werk
  een);
- een gegenereerd blok dat afwijkt van een verse generatie (de melding noemt
  `lighthouse architecture generate`);
- een architectuurdoc zonder richtingsdoc in `[paths] areas`. Een area zonder architectuurdoc is
  geen bevinding: zonder eenheden krijgt hij er geen (§5.1), en met eenheden valt hij op als een
  package of skill zonder area. *(Verduidelijkt na de planreview, r1-f4.)*
- een ontbrekend of extra kopje uit §5.4;
- een repopad tussen backticks in de proza dat niet bestaat. Een
  repopad is tekst tussen backticks met minstens één `/` die begint met een naam op het hoogste
  niveau die git volgt (`internal/`, `pack/`, `docs/`, …), zonder spatie, `<`, `*` of `...`. Bestaan
  betekent: `git ls-files` kent het bestand, of een bestand onder die map. Zo geeft een gitignored
  of lokaal pad geen verschil tussen een laptop en CI. *(Keuze van de ontwerper.)* Een
  testverwijzing onder *Invariants* in de vorm `<pad>:<TestName>` telt niet als repopad. Die toetst
  alleen de regel voor testverwijzingen, met het deel vóór de dubbele punt als pad. *(Eigen keuze na
  de spec-review, r1-f3.)*

### 5.6 Hoe een agent het vindt

`AGENTS.md` krijgt in de eigen regels van lighthouse (niet in het managed block) één regel: begin bij
`docs/architecture/README.md` en zoom van daaruit in naar de area-doc. Dat is de ingang voor de eigen
agent, en via project A ook voor die van anderen. De maximale lengte uit §5.4 zorgt dat het
inzoomen in de context past.

### 5.7 Waar de check draait

Een stap in `.github/workflows/ci.yml`, naast de stap die `init --upgrade` op `No changes.` controleert.
Die stap staat in de job `go`, en die job draait alleen als de wijziging het Go-domein raakt
(`ci/domains`). Daarom komt `docs/architecture/` in `goDocPrefixes` in `ci/domains/domains.go`, net als
`docs/developer/areas/`. Zo draait de check ook bij een PR die alleen een area-doc wijzigt.
*(Eigen keuze na de spec-review, r1-f4.)*
Niet in de commit-test-gate: een nieuw package mag bestaan voordat zijn area is bijgewerkt, zolang de
PR het rechtzet.

## 6. Relatie met andere issues

- **#622** wordt `blocked_by` het issue van deze spec. #622 levert het proces (spec en plan uit main,
  docs bijwerken in de PR, write-pr controleert); deze spec levert de plek en de vorm.
- **#621** (screenshot als bewijs) en Willisons *linear walkthroughs*: een walkthrough per stroom is
  een mogelijke latere vorm van *Main flows*, niet in deze versie.
- **#723** (reflect leert van terugkerende reviewbevindingen) heeft *Known pitfalls* (§5.4) als
  bestemming voor wat het over een area leert. Dat issue noemt "het architectuurdocument van die
  area" al; deze spec maakt daar een vast kopje van.
- **#499 en de milestone Contract per onderdeel** (geparkeerd): elke invariant heeft één plek
  (`uitgangspunt E`). Een invariant over één eenheid hoort in het contract van die eenheid, zodra
  dat bestaat. De area-doc linkt er dan naar en herhaalt hem niet. Een invariant over meerdere
  eenheden of over een stroom hoort in de area-doc. Zolang er geen contract is, staat alles in de
  area-doc. Komt er een contract, dan verhuizen de invarianten van die eenheid in dezelfde PR.

## 7. Wat de bouwer kiest

- De indeling van alle 125 Go-packages (118 onder `internal/`) over de acht areas; de check dwingt alleen dat het er precies
  één is.
- De Go-package-indeling van de generator en de check (een nieuw package of een uitbreiding van
  `internal/direction`).
- De exacte vorm van de tabellen en de Mermaid-syntax, binnen §5.3.
- De diepte van de eerste proza, binnen het anti-doel "geen muur van tekst".

## 8. Vervolg, buiten deze spec

- **A. Gebruiksdocs online voor agents en mensen**: `llms.txt`, `.md`-mirrors, config-keys, hooks en
  skills gegenereerd uit hun bron, gepubliceerd via `pages.yml`. Bouwt op `docs/architecture/` voor
  het systeemniveau. Eigen brainstorm.
- **C. Dagboek**: een geplande job die het verslag van `lighthouse report` commit. Apart issue.
- **CLI-agentvriendelijkheid**: `--json` en een exit-code-contract.
- **Generiek in `pack/core`**: pas na bewijs in lighthouse zelf. Dan komt de vraag welke eenheid
  per taal en per soort het "package" is, en waar zijn beschrijving staat (Python-module, npm-package,
  hook, workflow). Dat is dezelfde vraag als bij de derde soort in §5.2.
