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
2. Eén architectuurdoc per area: wat hij doet, zijn packages, zijn hoofdstromen, zijn invarianten,
   waar je begint met lezen en welke aanpakken zijn afgewezen.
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
- Niet-Go-onderdelen (`pack/*`, `web/`) genereren; die noemt de proza met de hand, met een
  gecontroleerd pad.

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

De set areas is die van de richtingsdocs: elk bestand in `[paths] areas` (`docs/developer/areas/`)
heeft een architectuurdoc met dezelfde naam, en omgekeerd. Eén set areas, niet twee (`uitgangspunt E`).

**Taal: Engels.** `[project] code_language` is `en`, de packagecomments zijn Engels, en project A
publiceert deze docs voor agents van anderen. De richtingsdocs blijven Nederlands. Om dat vast te
leggen gaat `docs/architecture/**` in `[project] code_language_paths`. Dan geldt de bestaande regel in
`AGENTS.md` ("everything under `code_language_paths` is English") ook voor de agents die de docs via
#622 bijwerken. Er komt geen losse uitzonderingsregel. *(Keuze van de ontwerper.)*

### 5.2 Wat bij een area hoort

Elke area-doc draagt in zijn front matter welke packages erbij horen, als lijst van paden relatief
aan de repo-root, met `/...` voor een subboom:

```yaml
---
area: dispatcher
summary: Starts, resumes, merges and returns runs unattended, within the usage brake.
packages:
  - internal/dispatch
  - internal/runs/...
---
```

Elk Go-package uit `go list ./...` hoort bij precies één area, ook die onder `ci/`, `cmd/`, `tools/`,
`e2e/` en `pack/`. `summary` is één zin en voedt het systeemdoc.

### 5.3 Wat gegenereerd wordt

Tussen markers in de stijl van de managed blocks van `internal/agentsmd`
(`<!-- lighthouse:begin architecture -->` … `<!-- lighthouse:end architecture -->`). Buiten de
markers raakt de generator niets aan.

**Per area-doc:**

- een tabel met per package het pad (als link naar de map) en de eerste zin van de packagecomment;
- *Depends on*: de areas waarvan packages van deze area importeren;
- *Used by*: de areas die packages van deze area importeren.

**In het systeemdoc:**

- een tabel met per area de link naar zijn doc en zijn `summary`;
- een Mermaid-diagram van de afhankelijkheden tussen areas (alleen tussen areas, niet tussen
  packages: dat blijft één scherm).

Afhankelijkheden komen uit de importgraaf van `go list -json ./...`, alleen imports binnen de module.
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
3. *Invariants*: wat altijd waar moet zijn, met waar het bewaakt wordt (test, hook, check).
4. *Where to start reading*: twee à drie bestanden of packages.
5. *Rejected approaches*: wat geprobeerd of overwogen is en waarom niet. Mag in deze versie
   `None recorded yet.` zijn; #622 vult het uit de specs.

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

- een Go-package dat bij geen area hoort, of bij meer dan één;
- een pad in `packages` dat naar geen package wijst;
- een package zonder packagecomment (`internal/canary` en `internal/repopins` krijgen er bij dit werk
  een);
- een gegenereerd blok dat afwijkt van een verse generatie (de melding noemt
  `lighthouse architecture generate`);
- een area in `[paths] areas` zonder architectuurdoc, of omgekeerd;
- een ontbrekend of extra kopje uit §5.4;
- een repopad tussen backticks in de proza dat niet bestaat. Links dekt `md-link-check` al. Een
  repopad is tekst tussen backticks met minstens één `/` die begint met een naam op het hoogste
  niveau die git volgt (`internal/`, `pack/`, `docs/`, …), zonder spatie, `<`, `*` of `...`. Bestaan
  betekent: `git ls-files` kent het bestand, of een bestand onder die map. Zo geeft een gitignored
  of lokaal pad geen verschil tussen een laptop en CI. *(Keuze van de ontwerper.)*

### 5.6 Waar de check draait

Een stap in `.github/workflows/ci.yml`, naast de stap die `init --upgrade` op `No changes.` controleert.
Niet in de commit-test-gate: een nieuw package mag bestaan voordat zijn area is bijgewerkt, zolang de
PR het rechtzet.

## 6. Relatie met andere issues

- **#622** wordt `blocked_by` het issue van deze spec. #622 levert het proces (spec en plan uit main,
  docs bijwerken in de PR, write-pr controleert); deze spec levert de plek en de vorm.
- **#621** (screenshot als bewijs) en Willisons *linear walkthroughs*: een walkthrough per stroom is
  een mogelijke latere vorm van *Main flows*, niet in deze versie.
- **Contract per onderdeel** (milestone, geparkeerd): een contract zou per package naast de
  packagecomment komen; deze structuur sluit dat niet uit.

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
- **Generiek in `pack/core`**: pas na bewijs in lighthouse zelf.
