# review-index

`lighthouse review-index` koppelt de bevindingen van de adversariële plan- en spec-reviews, van de
roborev-reviews en de uitspraken van de taakreviews van een SDD-run, aan het traject (repo en issue)
waartoe ze horen. Het
schrijft rijen naar `findings` en, per afgerond plan- of specrecord, één rij naar `review_runs` in `lighthouse.db`; de inhoud van een record of ledger wordt nooit
gekopieerd (alleen pad, hash, component, sleutel, ernst en besluit).

```
lighthouse review-index [--ledger <path>]... [--issue <n>]
lighthouse review-index --dry-run
```

Uitvoer: `indexed: new=<n> updated=<n> unchanged=<n> removed=<n> runs=<n>` (`runs` is het aantal
herschreven run-rijen; een tweede run op ongewijzigde data drukt `runs=0`), daarna één
`skipped: <path>: <reason>` per item dat niet is geïndexeerd. Exit 0 (ook met overgeslagen items),
1 bij een database- of leesfout, 2 bij verkeerd gebruik. Een ontbrekende
`<data>/{plan,spec,roborev}-review` telt als leeg. Een keten of record die niet te lezen of ongeldig is
(bijvoorbeeld een onleesbare map of een `written_at` van `0001-01-01T00:00:00Z`) wordt een
`skipped`-regel; de andere ketens worden gewoon geïndexeerd.

## Reviewrecords

`plan-review-record write` draait dezelfde indexering over de hele datamap nadat het zijn record
heeft geschreven. Een fout daarbij is één regel `REVIEW-INDEX FAILED: <error>` op stderr, een
overgeslagen record één regel `REVIEW-INDEX SKIPPED: <path>: <reason>`; beide veranderen de
exitcode nooit, want het record is het product. `review-index` is de inhaalrun en herkent een
`record.json` dat achteraf is gewijzigd (zelfde pad, andere hash: de rijen worden bijgewerkt, niet
verdubbeld).

- **Traject.** Het record (schema 6) draagt `trajectory`: `null`, of `{repo, issue}`. Het issue is
  `--issue` van `write` (het issue staat dan voor de spec), anders het nummer in de huidige branch
  (`issue-<n>`); de repo is `forge.repo` uit `lighthouse.toml`. Een record met `trajectory: null`,
  of van schema 5 of lager, wordt herleid (zie hieronder); lukt dat niet, dan krijgt het geen
  bevindingen, maar wel een `review_runs`-rij zonder traject (`trajectory_id` leeg, met de reden) en
  verschijnt het als `skipped` met die reden.
- **Traject herleiden.** Een record zonder geldig `trajectory`-veld (en elke indexering van de
  datamap, ook die na `plan-review-record write`) krijgt een afgeleid traject, of een reden. De
  afleiding heeft twee stappen en gebruikt alleen de bediende repos (`[dispatch] repos` in de
  hostconfig, met `forge.repo` uit hun `lighthouse.toml`). Zij is een eigen functie van de indexer;
  `Trace` en zijn andere aanroepers blijven ongewijzigd.
  - **Repo.** (1) De enige bediende kloon die `reviewed_sha` bevat. (2) Anders de enige bediende
    kloon in wier historie (`git log --all -- <pad>`) het plan- of specpad uit `plan`/`spec`
    voorkomt. (3) Geen of meer dan één: reden `no_repo`. Een absoluut pad doet niet mee in stap 2;
    stap 1 werkt zonder pad.
  - **Issue**, in deze volgorde; een bron verderop telt alleen als de bronnen ervoor niets gaven.
    (1) `issue-<n>` in `chain_key` en `issue_spec.issue`: staan ze er allebei, dan moeten ze gelijk
    zijn, anders `issue_conflict` (komen er twee verschillende in `chain_key` voor, dan ook). (2)
    Anders het onderwerp van de oudste commit op `origin/<default branch>` van de gekozen repo die
    het pad toevoegde (`git log --first-parent --diff-filter=A`), als het eindigt op `(#<issue>)
    (#<pr>)`: het eerste nummer. (3) Niets gevonden: reden `no_issue`.
  - **Kopcontrole.** Bij stap 2 van het issue controleert de kop van het bestand op die commit (de
    `#<n>` in de eerste 15 regels) het onderwerp: noemt de kop nummers en zit het issuenummer er niet
    bij, dan `issue_conflict`. Noemt de kop niets, dan is het onderwerp genoeg.
  - **`linked_by`.** `record` voor een record met een `trajectory`-veld, anders
    `<issuebron>+<repobron>` met issuebron `chain_key`, `issue_spec` of `commit_subject` en repobron
    `reviewed_sha` of `plan_path`, bijvoorbeeld `commit_subject+plan_path`. Alles behalve `record`
    is dus herkenbaar als achteraf afgeleid. Het staat in `review_runs.linked_by` en
    `findings.linked_by`.
  - **De vijf redenen** (`review_runs.unlinked_reason`): `no_repos` (geen bediende repos, of een
    kapotte hostconfig: er is niets afgeleid), `no_repo`, `no_issue`, `issue_conflict` en
    `no_trajectory` (alleen nog de waarde van rijen van vóór de migratie, zie hieronder). Een
    record met een reden krijgt geen bevindingen; bestaande bevindingen van dat record
    (`source = plan-review-record`) worden verwijderd en alleen de run-rij blijft, ongekoppeld, met
    `finding_count`.
  - **Falen dicht.** Zonder leesbare hostconfig, of als één van de bediende repos niet laadt (fout
    in zijn `lighthouse.toml`, dubbele slug), is er niets afgeleid (`no_repos`), zodat een sha die
    ook in de weggelaten kloon staat niet naar de verkeerde repo linkt. Een bestaande koppeling
    wordt dan nooit verlaagd: een gekoppelde rij blijft gekoppeld en neemt repo en issue van het
    opgeslagen traject; een nieuwe rij krijgt `no_repos`. `issue-<n>` telt alleen op een
    woordgrens: `reissue-5` en `issue-5bar` zijn geen verwijzing.
  - **Relink.** Een run-rij en de bevindingen van een record zijn pas actueel als hash én koppeling
    (traject of reden, en `linked_by`) gelijk zijn aan wat de afleiding nu geeft; anders worden ze
    herschreven. Een run die eerst zonder repos werd geïndexeerd wordt zo alsnog gekoppeld.
  - **Kosten.** De indexer draait ook na elke recordschrijving. Een *gekoppelde* run-rij met dezelfde hash en
    een gezette `linked_by` slaat de afleiding over, op elke route. Een ongekoppelde run-rij wordt
    bij elke `lighthouse review-index` opnieuw afgeleid (clones, `origin/<default>` en de bediende
    repos veranderen; een spec die vóór zijn merge `no_issue` kreeg, wordt na de squash-merge
    alsnog gekoppeld). Op de schrijfroute houdt een ongekoppelde rij met dezelfde hash zijn reden,
    behalve `no_trajectory` en `no_repos`: de schrijfroute doet geen git-aanroepen voor oude
    records.
  - **`no_trajectory`.** Na de migratie is dit alleen nog de reden van bestaande rijen; de eerste
    `review-index` herschrijft ze met hun precieze reden.
  - **Plangrootte.** Een gekoppeld planreview-record waarvan het traject geen `plan_tasks` heeft,
    vult `plan_tasks` en `plan_path` met `CountPlanTasks` op het planbestand zoals het is
    vastgelegd: `git show <final_sha>:<pad>` in de afgeleide repo, en als die commit er niet is, de
    versie op `origin/<default branch>`. Alleen bij een echt gedraaide afleiding met `linked_by`
    anders dan `record`; een bestaande `plan_tasks` (uit `telemetry collect`) wordt nooit
    overschreven, en een mislukte vulling wordt op de schrijfroute niet opnieuw geprobeerd.
    Specreviews vullen niets.
- **Reviewer per bevinding.** `findings` draagt `reviewer_source` (`codex`, `fallback` of `both`; `roborev` bij een roborev-bevinding) en de ernst per reviewer (`severity_codex`, `severity_fallback`), uit `source` en `severity_by_source` van de bevinding; een bevinding zonder `source` (verificatieronde) laat ze leeg. `findings.source` blijft de herkomst `plan-review-record`.
- **Reviewruns.** Per afgerond record één rij in `review_runs`: `source = plan-review-record`,
  `source_id = <kind>/<chain>/<attempt>/record.json`, component (`plan_review` of `spec_review`),
  pad en hash van het record, `ran_at` (`written_at`), `outcome` (`converged`, `round_limit` of
  `aborted`) en `finding_count` (ook 0), `review_mode`, `reviewers` (JSON-array) en de indeling
  (`assignment`, standaard `standard`, en `assignment_applied`, leeg zonder veld in het record).
  `reviewers` volgt de werkelijke samenstelling van ronde 1: `["opus"]` bij `review_mode =
  fallback`, `["codex","opus"]` bij een gepaarde ronde 1 (`paired` in het record), anders
  `["codex"]`. Een record zonder `review_mode` laat `review_mode` en `reviewers` leeg (NULL). Een
  nieuwere poging vervangt de rij van de oudere, en
  dezelfde hash verandert niets. Per keten gebeurt het verwijderen van oude rijen, het schrijven
  van de run en het schrijven van de bevindingen in één transactie: bij een fout blijven de rijen
  van de vorige poging staan. Een onleesbaar record of een foute `written_at` blijft een
  `skipped`-regel zonder rij. Het ledger (`--ledger`) schrijft geen `review_runs`. Het tabblad
  Telemetry leest deze rijen voor de vergelijking met en zonder review: zie
  [`telemetry-ui.md`](telemetry-ui.md).
- **Nieuwste poging per keten.** Per keten telt de poging met de grootste naam. Heeft die alleen
  `attempt.json` (nog `.<attempt>.tmp/`, of een mislukte `write`), dan geldt de keten als niet
  geslaagd: de bevindingen van oudere pogingen verdwijnen en er komen er geen bij.
- **Roborev-record.** `lighthouse roborev-gate record --done …` schrijft naast zijn state een
  reviewrecord naar `<datamap>/roborev-review/<keten>/<poging>/record.json`, langs beide routes
  (`/lighthouse-write-pr` lokaal, `/lighthouse-fix-pr` met `--raw`). De keten is één padsegment
  `<owner>-<name>--<branch>--<reviewed_sha>` (een `/` in de branch wordt `-`), dus elke roborev-ronde
  is een eigen keten; de poging begint met een UTC-tijdstempel, zodat alleen een herhaalde `record` op
  dezelfde sha de vorige vervangt. Per bevinding staan er `finding_id` (`f<n>` in de volgorde van de
  ruwe review), `path`, `line`, `severity`, `decision` en `problem`. Geen record bij `skip`, bij een
  `done` zonder ruwe review, of op een branch zonder `issue-<nr>-` (geen traject). Een schrijffout
  is één regel `warning: roborev review record not written: …` op stderr, nooit een fout van
  `record`. Ook in een controller-run gaat het record naar de datamap.
- **Roborev-bevindingen.** Naast `plan-review` en `spec-review` loopt de index over
  `roborev-review`. De
  bevindingen komen in `findings` met `source = plan-review-record`,
  `source_id = roborev/<keten>/<poging>/<finding_id>`, `component = pr_review`,
  `reviewer_source = roborev` en `decision` rechtstreeks uit het record (`adopted`, `rejected`,
  `left_open`). Het record draagt altijd zijn `trajectory`; zonder traject is het een
  `skipped`-regel. Roborev schrijft geen `review_runs`-rij. Per keten telt de nieuwste poging; een
  onleesbaar record is een `skipped`-regel met reden, en een keten met alleen een `.tmp`-poging
  verliest de bevindingen van oudere pogingen. `findings` krijgt geen tekst: de job `reflect` leest
  het probleem van een plan-, spec- of roborev-bevinding via `record_path` uit het record (zie
  [tick.md](tick.md#job-reflect)).
- **Besluit.** `accept`, `spec`, `minor_yes` worden `adopted`; `reject`, `minor_no` worden
  `rejected`; `accepted_open`, `defer` worden `left_open`; geen besluit (alleen `aborted`) blijft
  leeg.

## Inventaris: `--dry-run`

`lighthouse review-index --dry-run` schrijft niets en opent de database niet. Het drukt per record
(de nieuwste attempt van elke keten) één regel, in de vorm

```text
plan/<chain>/<attempt> schema=4 → CorneeldH/personal_ai_agent#1021 (chain_key+reviewed_sha)
spec/<chain>/<attempt> schema=5 → ongekoppeld: no_issue
roborev/<chain>/<attempt> schema=1 → CorneeldH/lighthouse#723 (record)
```

en daarna een tabel met de aantallen per soort, `schema_version` en uitkomst (`linked_by` of
reden), `older attempts (not read)` (oudere attempts van een keten, die de indexer niet leest),
`attempts without record.json` (afgebroken runs) en `SDD-ledgers: 0 (niet bewaard)`. Het kan niet
met `--ledger` worden gecombineerd (exit 2).

Het doet dezelfde afleiding als de indexer, maar past geen kostenregels en geen opgeslagen
koppelingen toe, en bootst twee dingen van de indexer niet na: het behouden van een opgeslagen
koppeling of precieze reden (zonder bediende repos houdt de indexer een al gekoppelde rij gekoppeld
en een opgeslagen precieze reden staan; de inventaris toont dan `no_repos`), en het overslaan van
een record met een foute `written_at` of indeling. Bij zulke records kan de inventaris dus méér
koppelen dan de indexer doet. Een roborev-record leest de inventaris met dezelfde parser als de
indexer: het draagt zijn traject zelf, en een record dat de indexer zou overslaan (geen traject,
foute `written_at`, foute bevindingen) staat er als `ongekoppeld: <reden>`, in de tabel als
`roborev schema=<n> skipped`.

## SDD-ledger

`--ledger <path>` leest de regels `Task <n>: ... Ruling: ...` van een SDD-ledger als
`task_review`-bevindingen (ernst leeg). `Task <n>: parked ...` is `rejected` (de code blijft), elke
andere uitspraak is `left_open`; een `Ruling:`-regel zonder `Task <n>:`-voorvoegsel wordt
overgeslagen. Het ledger hoort bij het issue van `--issue`, anders bij het `issue-<n>` in het
planpad op de eerste regel (`# SDD ledger — plan: <path>`). Zonder een van beide wordt het met een
reden overgeslagen. Een ledger zonder die planregel wordt ook overgeslagen, omdat de bevindingen
dan geen stabiel id kunnen krijgen. Het ledgerpad wordt absoluut vastgelegd.

Het ledger heeft in deze repo geen vast formaat (het komt uit de externe superpowers-skill
`subagent-driven-development`) en wordt aan het eind van de SDD-run verwijderd: draai
`review-index --ledger` vóór die opruiming. Het automatisch aanroepen vanuit de skill hoort niet bij
deze wijziging.

## Vergelijking van de tweede reviewer

`lighthouse compare-reviewers` leest dezelfde reviewrecords (alleen gepaarde `review_mode: codex`
met een gevulde `reviewer.codex_version`, de nieuwste poging per keten) en het herstel na merge
uit `lighthouse.db`, en print een markdown-rapport: geselecteerde en afgevallen records per reden,
bevindingen per bron met de ernst van die bron zelf, de 90%-toets met Wilson-interval (`niet
gedefinieerd` zonder overgenomen BLOCKER- of MAJOR-bevindingen), een tabel per kenmerkklasse
(`geen conclusie` onder 10 trajecten per groep) en een apart blok voor fallbacks en
niet-toegepaste indelingen. Het schrijft niets. Exit 0 gemeten, 1 lees- of databasefout, 2 verkeerd
gebruik. Het is de eerste vergelijking van #573; er volgt geen automatische wijziging aan model,
skill of harness.
