# Complexiteitsschuld 8: vier functies onder de harde grens — implementatieplan

> **Voor uitvoerders:** verplichte sub-skill: `superpowers:subagent-driven-development` (aanbevolen) of `superpowers:executing-plans`. Stappen gebruiken checkboxes (`- [ ]`).

**Doel:** vier functies boven de grens (gocyclo ≤ 20, gocognit ≤ 25) terugbrengen onder de grens, met ongewijzigd gedrag (#738, deel 8 van #384).

**Architectuur:** per functie een pure extractie van zelfstandige beslissingen naar helpers in hetzelfde bestand (diepe helpers met een eigen taak, geen `step1(a,b,c,d)`-brokken, zie `lighthouse-go-standard`, *Reaching a complexity limit: deepen, don't split*). Geen publieke signatuur verandert.

**Tech stack:** Go, `golangci-lint` (gocyclo, gocognit), `go test -race`.

**Spec:** geen; de acceptatiecriteria van #738 leggen het HOW vast.

## Globale randvoorwaarden

- Geen `//nolint`, geen build-tag, geen wijziging in `.golangci.yml`.
- Geen test afgezwakt, overgeslagen of verwijderd. Elke assertie van een testfunctie komt terug in een helper of in de rest van de functie.
- In `internal/kpi` en `internal/protocol` alleen de functie uit de tabel aanraken (lopend #667); een nieuwe helper staat in hetzelfde bestand. Enige uitzondering: de nieuwe volgordetest van Task 2 staat in een nieuw bestand, zodat `artefact_test.go` (met #667-functie `runArtefactCase`) onaangeroerd blijft.
- De meting op de vier packages meldt na afloop nog drie bekende gocognit-treffers die bij #667 horen en buiten scope blijven: `internal/kpi/classify.go` `namesASkill`, `internal/protocol/artefact_test.go` `runArtefactCase`, `internal/protocol/legacy_twins_test.go` `shapeErrors`. Een andere melding is een fout.
- Code, namen en commentaar in het Engels; commitberichten in het Nederlands; changelog-fragment in het Engels (`docs/releasing.md`: "in English").
- Voor elke commit: `[test_gate] command` uit `lighthouse.toml` en `lighthouse imports check`.

## Review Focus

- `postcheck`: de returnvorm `PostcheckResult{Failure: reason}, err` en het geval `err == nil` met leeg resultaat (niets gewijzigd) blijven identiek; `Postcheck` redigeert op die vorm.
- `ParseArtefactMeta`: volgorde van de checks (verplichte velden vóór types, `part <= parts` in de geldigheidsketen) en de sleutelvolgorde van `Extra`. `TestArtefactCases` pint die NIET vast (`metaView` sorteert via `orderedjson.Canonical` en decodeert naar een ongeordende map, `artefact_test.go:127-138`); Task 2 voegt daarom vooraf een eigen volgordetest toe.
- `TestClassifyParity`: `knownDivergence`-afhandeling (`r.Want != true`) en de `exempt != len(knownDivergence)`-telling blijven bestaan.
- `TestLaunchWritesCarrierAtNodeStateDir`: de `runtime.GOOS != "windows"`-tak voor mode 0600 en de lus die mappen in `carriers/` afkeurt blijven bestaan.
- Meetconfig buiten de repo; een per ongeluk gecommitte `complexity.yml` is een fout.

---

## Task 0: Meetconfig en nulmeting

**Files:** geen in de repo (`$TMPDIR/complexity.yml`).

- [ ] **Stap 1:** schrijf `complexity.yml` uit het meetcommando van #738 in de scratchpad-map (gocyclo 20, gocognit 25, `build-tags: [e2e, canary]`, `max-issues-per-linter: 0`, `max-same-issues: 0`).
- [ ] **Stap 2:** draai `golangci-lint run -c <config> ./internal/kpi ./internal/nodeserve ./internal/protocol ./internal/scheduled`. Verwacht: 7 meldingen: de vier functies uit de tabel (gocyclo) plus de drie bekende #667-treffers (gocognit: `namesASkill`, `runArtefactCase`, `shapeErrors`), die buiten scope blijven. Een andere melding: stop en meld.

## Task 1: `postcheck` (internal/scheduled/postcheck.go:87)

**Files:**
- Modify: `internal/scheduled/postcheck.go:87-158`
- Test: `internal/scheduled/postcheck_test.go` (bestaand, `TestPostcheck*`); e2e onder `internal/scheduled/{maprefresh,mapplanned,reflect,archscan}`

**Interfaces:**
- Consumes: bestaande `resume`, `checkCommit`, `g.contained`, `failed(...)`.
- Produces: private helpers in hetzelfde bestand; `Postcheck` en `postcheck` houden hun signatuur.

- [ ] **Stap 1:** draai de bestaande tests als nulmeting: `go test -race ./internal/scheduled/...`. Verwacht: PASS.
- [ ] **Stap 2:** neem de twee identieke containment-blokken (l.118-121 en 129-132) op in één helper, bijvoorbeeld `func (g gitRepo) containedResult(...) (PostcheckResult, bool, error)` (exacte ontvanger en parameters volgen uit `g.contained`; de helper geeft de `Failure`/`err`-return ongewijzigd door, ook het lege-resultaat-geval).
- [ ] **Stap 3:** haal de HEAD-guard (symbolic-ref plus reset, l.106-113) en de stage-en-verifieer-reeks (add, write-tree, diffTree, `extra`-check, verifyObjects, l.133-149) uit `postcheck` als helpers. De stage-en-verifieer-helper moet ook `tree` teruggeven (`postcheck` heeft die nodig voor `g.commit`, l.150) plus een stop-signaal, bijvoorbeeld `(tree string, res PostcheckResult, stop bool, err error)`; bij `stop` geeft `postcheck` `res, err` ongewijzigd door. De HEAD-guard krijgt dezelfde stop-vorm. Het lege-resultaat-geval (`err == nil`, `Failure == ""`) blijft identiek.
- [ ] **Stap 4:** `go test -race ./internal/scheduled/... ./internal/dispatch/...` en `go test ./internal/scheduled/...` dekt ook de e2e-tests onder `maprefresh`, `mapplanned`, `reflect` en `archscan`: er bestaat geen `e2e`-build-tag. Verwacht: PASS.
- [ ] **Stap 5:** meet met de config uit Task 0 op `./internal/scheduled`. Verwacht: `postcheck` en nieuwe helpers niet gemeld.
- [ ] **Stap 6:** commit: `refactor(scheduled): postcheck onder complexiteitsgrens (#738)`.

## Task 2: `ParseArtefactMeta` (internal/protocol/artefact.go:120)

**Files:**
- Modify: `internal/protocol/artefact.go:120-186` (alleen deze functie, helpers in hetzelfde bestand)
- Test: `internal/protocol/artefact_test.go` (`TestArtefactCases`, alleen lezen); Create: `internal/protocol/artefact_extra_order_test.go`

**Interfaces:**
- Consumes: bestaande `readObject` (`(value, bool)`).
- Produces: private helpers; `ParseArtefactMeta` houdt zijn signatuur.

- [ ] **Stap 1:** nulmeting `go test -race ./internal/protocol/... ./internal/postartefact/...`. Verwacht: PASS.
- [ ] **Stap 1b:** schrijf in het nieuwe bestand `artefact_extra_order_test.go` een test die `ParseArtefactMeta` aanroept met meerdere onbekende sleutels in niet-alfabetische volgorde en `m.Extra.Keys()` (of de gerenderde metadata van `RenderArtefact`) letterlijk met de invoervolgorde vergelijkt. Draai hem vóór de refactor: hij moet slagen. Mutatiecontrole: sorteer tijdelijk de sleutels, zie hem falen, herstel.
- [ ] **Stap 2:** extraheer de legacy-sleutel-hernoeming (l.133-141) en de Extra-lus (l.176-184, sleutelvolgorde behouden) als helpers. Extraheer eventueel de `*OK`-vlaggen plus `positive()` (l.147-164) als één parseerhelper die de getypeerde velden en een `ok` teruggeeft. De volgorde van de checks blijft gelijk.
- [ ] **Stap 3:** tests als stap 1. Verwacht: PASS.
- [ ] **Stap 4:** meet `./internal/protocol`; `ParseArtefactMeta` niet gemeld. `git diff --stat` toont alleen `artefact.go` en het nieuwe `artefact_extra_order_test.go`.
- [ ] **Stap 5:** commit: `refactor(protocol): ParseArtefactMeta onder complexiteitsgrens (#738)`.

## Task 3: `TestLaunchWritesCarrierAtNodeStateDir` (internal/nodeserve/statemap_test.go:71)

**Files:**
- Modify: `internal/nodeserve/statemap_test.go:71-124`

**Interfaces:**
- Consumes: bestaande `argAfter`, `decodeCarrier`, `newFixture`.
- Produces: `t.Helper()`-helpers in hetzelfde bestand.

- [ ] **Stap 1:** nulmeting `go test -race ./internal/nodeserve/...`. Verwacht: PASS.
- [ ] **Stap 2:** til de onafhankelijke assertieblokken naar `t.Helper()`-helpers: bestand lezen en mode 0600 (met de `runtime.GOOS`-tak), onDisk-versus-got, de drie argumenten via `argAfter` (`--session-id`, `--mcp-config`, `--append-system-prompt-file`), en de lus die mappen in `carriers/` afkeurt. Elke assertie blijft, met dezelfde foutmeldingen.
- [ ] **Stap 3:** mutatiecontrole: breek tijdelijk elk geëxtraheerd blok (bijvoorbeeld mode 0644) en zie de test falen; herstel.
- [ ] **Stap 4:** `go test -race ./internal/nodeserve/...`; meet `./internal/nodeserve`.
- [ ] **Stap 5:** commit: `refactor(nodeserve): TestLaunchWritesCarrierAtNodeStateDir onder complexiteitsgrens (#738)`.

## Task 4: `TestClassifyParity` (internal/kpi/classify_test.go:24)

**Files:**
- Modify: `internal/kpi/classify_test.go:24-94` (alleen deze functie)

**Interfaces:**
- Consumes: fixture `tests/pack/fixtures/kpi/classify.json`.
- Produces: helper(s) in hetzelfde bestand.

- [ ] **Stap 1:** nulmeting `go test -race ./internal/kpi/...`. Verwacht: PASS.
- [ ] **Stap 2:** vervang de `switch r.Fn` van 9 cases plus default (l.50-78) door een tabel `map[string]func(...)` of een dispatch-helper; de default (onbekende `Fn`) blijft een testfout. `knownDivergence`-afhandeling, vergelijking en de `exempt`-telling (l.80-93) blijven ongewijzigd.
- [ ] **Stap 3:** mutatiecontrole: voeg tijdelijk een onbekende `Fn` of een extra divergentie toe en zie de test falen; herstel.
- [ ] **Stap 4:** `go test -race ./internal/kpi/...`; meet `./internal/kpi`; `git diff --stat` toont alleen `classify_test.go`.
- [ ] **Stap 5:** commit: `refactor(kpi): TestClassifyParity onder complexiteitsgrens (#738)`.

## Task 5: Afronding

**Files:**
- Create: `changelog.d/<branch>.md` met `<branch>` = `git branch --show-current` (`docs/releasing.md`: bestandsnaam is de branchnaam); vorm van `changelog.d/issue-665-complexiteitsschuld-4-6-internal-packs.md` (`type: internal`)

- [ ] **Stap 1:** schrijf het fragment in het Engels.
- [ ] **Stap 2:** volledige meting op de vier packages: geen van de vier tabelfuncties gemeld; alleen de drie #667-treffers uit Task 0 blijven over. `go test -race ./internal/scheduled/... ./internal/protocol/... ./internal/nodeserve/... ./internal/kpi/... ./internal/postartefact/... ./internal/dispatch/...` en `lighthouse imports check`.
- [ ] **Stap 3:** `git diff origin/main --stat` bevat geen `.golangci.yml`; `git diff origin/main -- '*.go' | grep -nE '^\+.*(//nolint|//go:build|// \+build)'` geeft niets; in `kpi` en `protocol` alleen `classify_test.go`, `artefact.go` en het nieuwe `artefact_extra_order_test.go`.
- [ ] **Stap 4:** commit: `docs(changelog): fragment voor #738`.
