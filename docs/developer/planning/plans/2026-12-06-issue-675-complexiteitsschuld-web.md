# Complexiteitsschuld web/ (#675) Implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** `layoutGraph`, `scc`, `buildGraph` en `milestoneRows` in `web/` onder de harde grens brengen (cyclomatisch ≤ 20, cognitief ≤ 25) zonder gedragswijziging.

**Architectuur:** Pure refactor door extractie naar kleine, niet-geëxporteerde helpers op moduleniveau in hetzelfde bestand, met een commentaarkop per helper (patroon van `liveRun`, `placesByRow`, `milestoneGroup`, `waitsText` in `derive.ts`). Exports en signaturen blijven gelijk, dus callers en type-importers blijven onaangeroerd.

**Tech Stack:** TypeScript, vitest, ESLint (`complexity`, `eslint-plugin-sonarjs@4.2.3` alleen via `--no-save`).

**Spec:** geen spec; het issue #675 (parent #384, deel 7 van 7) is de bron.

## Global Constraints

- Meetcommando (vanuit `web/`): `npm ci && npm i --no-save eslint-plugin-sonarjs@4.2.3 && npx eslint --no-inline-config --plugin sonarjs --rule 'complexity: [error, 20]' --rule 'sonarjs/cognitive-complexity: [error, 25]' .` meldt niets. Score gelijk aan de grens is groen.
- Geen `eslint-disable`, geen nieuwe ignore, geen wijziging in `web/eslint.config.js`.
- Alleen `web/` wordt aangeraakt; `web/package.json` en `web/package-lock.json` blijven ongewijzigd (`git status` na `npm i --no-save` toont ze niet).
- Geen bestaande test afzwakken, overslaan of verwijderen. Karakteriseringstests toevoegen mag.
- Exports en signaturen van `buildGraph`, `milestoneRows`, `layoutGraph` blijven gelijk.
- Volgorde van `Map`-iteratie, `queue`/`indeg`-mutatie en de stabiele sort in `layout.ts` blijft identiek.
- Code-commentaar in `derive.ts` en `layout.ts` blijft Engels; commits in het Nederlands, het changelogfragment in het Engels (conform de bestaande fragmenten).
- Per commit: `[test_gate] command` en `lighthouse imports check`.

## Review Focus

- `buildGraph` met een diamant (twee paden naar één knoop): `depth`, `waiting` en `weight` mogen niet veranderen door de opsplitsing.
- `queue` wordt in `depth` én `weight` gebruikt (`derive.ts:225-231`, `:259`): een gedeelde of herhaalde mutatie verandert stil de uitkomst.
- `layoutGraph` met lege `nodes`: `width` 0 en geen deling door nul bij `cols === 0`.
- `milestoneRows`: ongeblokkeerde `ready`-rijen vóór geblokkeerde (`derive.ts:406-407`).
- `scc` bij een self-loop en bij een cyclus over repo's heen (al gedekt door `derive.test.ts:111-170`; blijft groen).

## Bestanden

- Wijzig: `web/src/lib/priorities/derive.ts` (`scc` :85, `buildGraph` :133, `milestoneRows` :316).
- Wijzig: `web/src/components/priorities/layout.ts` (`layoutGraph` :38).
- Test (toevoegen, niets wijzigen): `web/src/lib/priorities/derive.test.ts`, `web/src/components/priorities/layout.test.ts`.
- Nieuw: `changelog.d/issue-675-complexiteitsschuld-7-7-web-onder-de.md`.

## Taak 1: Basislijn en karakteriseringstests

**Bestanden:**
- Test: `web/src/lib/priorities/derive.test.ts`, `web/src/components/priorities/layout.test.ts`

**Interfaces:**
- Produceert: groene basislijn en tests die het gedrag vastleggen vóór de refactor. Latere taken leunen erop.

- [ ] **Stap 1: Basislijn meten.** Draai `cd web && npm ci && npm test && npm run typecheck && npm run build` en het meetcommando. Verwacht: tests groen; het meetcommando meldt precies de zes bevindingen uit het issue. Zo niet, stop en meld het verschil.
- [ ] **Stap 2: Karakteriseringstests schrijven (die nu al slagen).** In `derive.test.ts`:
  - `buildGraph: diamant geeft vaste depth, waiting en weight` (A→B, A→C, B→D, C→D; assert `depth`, `waiting`, `weight` per knoop met de waarden die de huidige code oplevert).
  - `milestoneRows: ongeblokkeerde rijen staan vóór geblokkeerde` (asserteert de volgorde van `ready`).
  In `layout.test.ts`:
  - `layoutGraph: lege nodes geeft width 0 en geen edges`.
- [ ] **Stap 3: Draai de nieuwe tests tegen ongewijzigde code.** Run: `cd web && npx vitest run src/lib/priorities src/components/priorities`. Verwacht: PASS. Een falende nieuwe test betekent dat de verwachte waarde fout is, niet de code: corrigeer de verwachting naar het huidige gedrag.
- [ ] **Stap 4: Commit** `test(web): karakteriseringstests voor buildGraph, milestoneRows en layoutGraph (#675)`.

## Taak 2: `scc` en `buildGraph` onder de grens

**Bestanden:**
- Wijzig: `web/src/lib/priorities/derive.ts:85-279`

**Interfaces:**
- Verbruikt: de tests uit Taak 1 en de bestaande `derive.test.ts`.
- Produceert: `scc` en `buildGraph` met ongewijzigde signaturen; nieuwe niet-geëxporteerde helpers (namen vrij te kiezen, bijvoorbeeld `makeNodes`, `linkEdges`, `condense`, `computeDepth`, `computeWaiting`, `computeWeight`) die de fasen van `buildGraph` dragen: nodes (:158-187), edges (:188-197), index/adj (:199-203), scc + selfLoop (:205-209), gecondenseerde DAG + depth (:211-231), waiting (:233-250), weight (:252-267), terugschrijven (:269-277).

- [ ] **Stap 1: `scc` opsplitsen** zodat cognitief ≤ 25: haal de geneste `while`/`do-while`-tak (afwikkelen van de component) naar een helper op moduleniveau. Run: `cd web && npx vitest run src/lib/priorities`. Verwacht: PASS.
- [ ] **Stap 2: `buildGraph` fase voor fase extraheren**, telkens één fase per stap, na elke fase de tests draaien. Lokale staat (`comp`, `count`, `cadj`, `queue`, `members`, `adj`, `idx`) gaat als parameter mee; `queue`/`indeg` worden alleen gemuteerd waar ze nu gemuteerd worden. De geneste ternary op :174-179 wordt een helper met vroege returns. Doel: cyclomatisch ≤ 20 en cognitief ≤ 25 voor `buildGraph` én elke nieuwe helper.
- [ ] **Stap 3: Meten.** Draai het meetcommando; verwacht: geen bevinding meer voor `scc` en `buildGraph`, en geen nieuwe bevinding op een helper.
- [ ] **Stap 4: Verifiëren.** `cd web && npm test && npm run typecheck && npm run build`. Verwacht: groen.
- [ ] **Stap 5: Commit** `refactor(web): buildGraph en scc onder de complexiteitsgrens (#675)`.

## Taak 3: `milestoneRows` onder de grens

**Bestanden:**
- Wijzig: `web/src/lib/priorities/derive.ts:316-431` (regelnummers schuiven na Taak 2)

**Interfaces:**
- Produceert: `milestoneRows` met ongewijzigde signatuur; helpers op moduleniveau voor de transitieve blockers + outside-berekening (:356-369) en voor de `toBlock`/`doneBlocks`/`workBlocks`-ordening (:381-410).

- [ ] **Stap 1: Helpers extraheren** (stap per helper, telkens `cd web && npx vitest run src/lib/priorities src/components/priorities`, verwacht PASS). De `ready`-ordening (ongeblokkeerd vóór geblokkeerd) blijft identiek.
- [ ] **Stap 2: Meten** met het meetcommando; verwacht: geen bevinding meer voor `milestoneRows`.
- [ ] **Stap 3: Commit** `refactor(web): milestoneRows onder de complexiteitsgrens (#675)`.

## Taak 4: `layoutGraph` onder de grens

**Bestanden:**
- Wijzig: `web/src/components/priorities/layout.ts:38-125`

**Interfaces:**
- Produceert: `layoutGraph` met ongewijzigde signatuur; helpers op moduleniveau voor kolommen packen met sort (:64-78) en voor edge-punten plus lane-routing (:87-118), naar het patroon van `orderKey`, `edgeSegments` en `edgePath`.

- [ ] **Stap 1: Helpers extraheren**; de stabiele sort en de `Map`-volgorde van `byDepth` blijven identiek. Run: `cd web && npx vitest run src/components/priorities`. Verwacht: PASS.
- [ ] **Stap 2: Meten**; verwacht: geen bevinding meer voor `layoutGraph` (cyclomatisch én cognitief).
- [ ] **Stap 3: Commit** `refactor(web): layoutGraph onder de complexiteitsgrens (#675)`.

## Taak 5: Afronding

**Bestanden:**
- Nieuw: `changelog.d/issue-675-complexiteitsschuld-7-7-web-onder-de.md`

- [ ] **Stap 1: Changelogfragment** in het formaat van de andere fragmenten (`type: internal`: gedragsneutrale refactor, volgens `docs/releasing.md` geen release-item en geen dev-build; één Engelse regel met `(#675)`).
- [ ] **Stap 2: Eindcontrole.** Vanuit `web/`: `npm test`, `npm run lint`, `npm run typecheck`, `npm run build` en het meetcommando; verwacht: alles groen en het meetcommando zwijgt. Vanuit de root: `git status --short` en `git diff origin/main...HEAD --stat` (drie punten: alleen wat de branch zelf wijzigt) tonen alleen `web/`, het plan en het changelogfragment; `package.json`/`package-lock.json`/`eslint.config.js` ongewijzigd; `git diff origin/main...HEAD -- web | grep -c eslint-disable` is 0 (het plan zelf valt buiten `web/`).
- [ ] **Stap 3: Commit** `docs(changelog): fragment voor complexiteitsschuld web (#675)`.
