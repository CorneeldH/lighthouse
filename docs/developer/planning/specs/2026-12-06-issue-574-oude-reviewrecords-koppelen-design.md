# Ontwerp: oude reviewrecords aan trajecten koppelen

Issue: #574. Milestone: *Telemetrie: wat voegt elk onderdeel toe*. Bouwt op #376 (bevindingen aan
traject), #379 (UI en `review_runs`; spec
[`2026-11-24-issue-379-telemetrie-ui-design.md`](2026-11-24-issue-379-telemetrie-ui-design.md),
sectie *Niet-doelen*).

## Aanleiding en doel

De planreview-vergelijking in de UI heeft historie nodig. Op de host (`beelink`,
`~/.local/share/lighthouse/review-records`) staan 171 plan- en 69 specreview-records
(`record.json`). Op 12 na hebben ze geen `trajectory`-veld; ze zijn van vóór #376.

Het issue ging ervan uit dat `review.IndexRecords` deze records overslaat. Dat klopt maar half.
`review.Trace` koppelt een record zonder traject al: het issue komt uit `issue-<n>` in `chain_key`
of uit `issue_spec.issue`, de repo is de enige bediende clone die `reviewed_sha` bevat. De stand
in `lighthouse.db` op de host (6 december):

| | gekoppeld | `no_trajectory` |
|---|---:|---:|
| `review_runs` plan_review | 1 | 164 |
| `review_runs` spec_review | 11 | 57 |

Tegelijk staan 1103 findings van `plan-review-record` gekoppeld, verdeeld over 105 chains. Van de
221 ongekoppelde runs hebben er 93 gekoppelde findings. Dat is een fout, geen datagat (zie §1).

Doel: elk oud record dat eenduidig aan een traject te koppelen is, staat gekoppeld in `review_runs`
en `findings`; de rest staat ongekoppeld met een precieze reden in de dekking van de UI. Er wordt
niets gegokt.

## Profiel van de oude records

Gemeten op de host, 6 december. De kernvelden (`chain_key`, `plan`/`spec`, `reviewed_sha`,
`findings`, `outcome`, `written_at`) staan in elke `schema_version` van 1 tot en met 6.

| soort | v1 | v2 | v3 | v4 | v5 | v6 |
|---|---:|---:|---:|---:|---:|---:|
| plan | 15 | 6 | 25 | 53 | 70 | 2 |
| spec | – | – | 11 | 16 | 29 | 13 |

Afleidbaarheid zonder `trajectory`-veld:

| situatie | plan | spec | nu gekoppeld door `Trace`? |
|---|---:|---:|---|
| issuenummer in record, `reviewed_sha` in één clone | 89 | 16 | ja |
| issuenummer in record, `reviewed_sha` in geen clone, planpad wel in de historie | 30 | 0 | nee → §2b |
| geen issuenummer in record | 52 | 53 | nee → §2a |

Voor de 105 zonder issuenummer gaf de squash-commit die het plan of de spec toevoegde
(`… (#issue) (#PR)`) dit, vergeleken met de `#<n>` in de eerste 15 regels van het bestand:
66 eens, 12 alleen onderwerp, 3 tegenspraak, 24 geen onderwerp met twee nummers.

SDD-ledgers: op de host staan er geen. `review-index --ledger` leest ze alleen als los pad en ze
worden niet bewaard. De inventaris telt ze als 0; dit ontwerp verandert niets aan ledgers *(mijn
keuze)*.

## Aanpakken

- **a) In de gewone indexer** *(gekozen door de gebruiker)*. De relink-fout wordt hersteld en
  `Trace` krijgt extra bronnen. Een record houdt `source = plan-review-record`; een nieuwe kolom
  zegt hoe het traject is afgeleid. Een droge run van `review-index` geeft de inventaris.
  Idempotent vanzelf, één opslag.
- b) Een apart backfill-subcommando met een eigen `source`. Afgewezen: de indexer schrijft
  hetzelfde record al onder `plan-review-record`, dus dubbele findings en runs (no-go *geen tweede
  opslag*), of twee bronnen die elkaar moeten uitsluiten.
- c) Een los script. Afgewezen: niet getest, en de afleiding is ook voor toekomstige records zonder
  traject nuttig.

## Ontwerp

### 1. De relink-fout

`indexChain` schrijft de run-rij alleen als `record_sum` veranderd is (`runCurrent`,
`internal/review/index.go`). Een run die eerst zonder bediende repos werd geïndexeerd, staat dan op
`no_trajectory` en wordt nooit meer gekoppeld, ook als zijn findings in een latere run wel
gekoppeld worden.

Nieuw: een run-rij is pas actueel als de hash én de koppeling (traject, of reden, en `linked_by`)
gelijk zijn aan wat de afleiding nu geeft. Anders wordt hij herschreven.

Hetzelfde geldt voor de finding-rijen van het record: een finding is pas actueel als hash, traject
en `linked_by` gelijk zijn. Anders wordt hij herschreven, en de `UPDATE` in `recordFindingTx`
(`internal/telemetry/record.go`) zet dan ook `trajectory_id` en `linked_by`. Zo krijgen de 1103
bestaande findings hun `linked_by`, en verhuist een finding mee als de afleiding van zijn record
verandert *(eigen keuze na specreview, r1-f1)*.

Geeft de afleiding een reden in plaats van een traject (`no_repo`, `no_issue`, `issue_conflict`),
dan worden alle bestaande findings van dat record (`source = plan-review-record`, `source_id` onder
de attempt) verwijderd: een finding kan niet zonder traject bestaan, en een oude koppeling laten
staan herhaalt de fout van hierboven. Alleen de run-rij blijft, ongekoppeld, met
`finding_count` *(eigen keuze na specreview, r2-f1)*. Uitzondering is `no_repos`: dan is er niets
afgeleid en blijft de koppeling staan (hieronder).

Zonder bediende repos (geen dispatch-config, of een kapotte) kan de indexer niet afleiden. Hij
verlaagt dan geen bestaande koppeling: een gekoppelde rij blijft gekoppeld, en een nieuwe rij krijgt
de reden `no_repos`. Een behouden koppeling neemt repo en issue van het opgeslagen traject en schrijft
de findings gewoon, ook bij een gewijzigde hash *(eigen keuze na specreview, r1-f5)* *(mijn keuze; nu kan een run zonder repos een gekoppelde rij niet overschrijven
zolang de hash gelijk is, maar wel bij een gewijzigde hash)*.

### 2. De afleiding

Alleen voor een record zonder geldig `trajectory`-veld. Twee stappen: eerst de repo, dan het issue.
Het resultaat is een traject plus `linked_by`, of een reden.

**Repo.**

1. De enige bediende clone die `reviewed_sha` bevat (zoals nu).
2. **b)** Anders de enige bediende clone in wier historie (`git log --all -- <pad>`) het plan- of
   specpad uit `plan`/`spec` voorkomt.
3. Geen of meer dan één → reden `no_repo`.

Alle `plan`/`spec`-paden op de host zijn repo-relatief (`docs/developer/planning/…`); geen
normalisatie nodig. Een absoluut pad doet niet mee in de stappen die het pad gebruiken (repo stap 2,
issue stap 2, §5); repo stap 1 werkt zonder pad *(eigen keuze na specreview, r1-f7)*.

**Issue**, in deze volgorde. Een bron verderop wordt alleen geraadpleegd als de bronnen ervoor
niets gaven; alleen geraadpleegde bronnen worden tegen elkaar gehouden *(mijn keuze: de bronnen in
het record zelf zijn de sterkste, en een kruiscontrole kost per gekoppeld record git-aanroepen)*:

1. `issue-<n>` in `chain_key` en `issue_spec.issue`. Staan ze er allebei, dan moeten ze gelijk zijn;
   anders reden `issue_conflict` *(mijn keuze; nu wint `chain_key` stil, op de host spreken ze elkaar
   nergens tegen)*.
2. **a)** Anders het onderwerp van de oudste commit op `origin/<default branch>` van de gekozen
   repo die het pad toevoegde (`git log --first-parent --diff-filter=A origin/<default> -- <pad>`),
   als het eindigt op `(#<issue>) (#<pr>)`: het eerste nummer. Alleen de default branch: een nog
   bestaande featurebranch heeft de commit zonder `(#issue) (#PR)` *(mijn keuze)*.
   De kop van het bestand (de `#<n>` in de eerste 15 regels, op die commit) spreekt het tegen als
   hij nummers noemt en het issuenummer er niet bij zit: reden `issue_conflict`. Noemt de kop niets,
   dan is het onderwerp genoeg *(gekozen door de gebruiker)*.
3. Niets gevonden → reden `no_issue`.

`linked_by` is `record` voor een record met een `trajectory`-veld, anders `<issuebron>+<repobron>`
met issuebron `chain_key`, `issue_spec` of `commit_subject` en repobron `reviewed_sha` of
`plan_path`; bijvoorbeeld `commit_subject+plan_path`. Alles behalve `record` is herkenbaar als
achteraf afgeleid.

De afleiding is een eigen functie die alleen de indexer aanroept. `Trace` en zijn andere
aanroepers (`internal/review/compare/select.go`, `internal/telemetry/collect/reviews.go`) blijven
ongewijzigd *(mijn keuze: collect draait bij elke SessionStart en leest elke attempt; daar horen
geen extra git-aanroepen)*.

Kosten: de indexer draait ook na elke recordschrijving (`indexAfterWrite`). Alleen een gekoppelde
uitkomst wordt vastgehouden *(eigen keuze na specreview, r1-f2)*:

- Een record waarvan de run-rij dezelfde hash heeft en `linked_by` gezet, slaat de afleiding over en
  houdt die koppeling, op elke route.
- Een ongekoppelde run-rij (elke reden) wordt bij elke `lighthouse review-index` opnieuw afgeleid:
  of een record te koppelen is, hangt af van clones, `origin/<default>` en de bediende repos, en
  die veranderen. Zo wordt een spec die vóór zijn merge `no_issue` kreeg, na de squash-merge alsnog
  gekoppeld.
- Op de schrijfroute (`indexAfterWrite`) houdt een ongekoppelde run-rij met dezelfde hash zijn
  opgeslagen reden, behalve `no_trajectory` en `no_repos`. Zo kost de schrijfroute geen
  git-aanroepen voor oude records.

### 3. Opslag

Eén migratie:

- `review_runs.linked_by` en `findings.linked_by`, `TEXT`, nullable (NULL voor rijen van andere
  bronnen).
- De `CHECK` op `review_runs.unlinked_reason` wordt `IN ('no_trajectory', 'no_repos', 'no_repo',
  'no_issue', 'issue_conflict')`. `no_trajectory` blijft toegestaan voor bestaande rijen; de eerste
  indexrun na de migratie herschrijft ze met hun precieze reden (§1). SQLite past een `CHECK` alleen
  aan door de tabel opnieuw op te bouwen.

`telemetry.RecordReviewRun` krijgt `LinkedBy` en een reden in plaats van de vaste `no_trajectory`.
`RecordFinding` krijgt alleen `LinkedBy`: een finding heeft altijd een traject (`trajectory_id NOT
NULL`) en dus geen reden *(eigen keuze na specreview, r1-f8)*.

De originele bestanden blijven ongewijzigd: de indexer leest alleen.

### 4. Dekking

`report.Coverage` toont één regel per reden (`review_runs_unlinked_<reden>`) in plaats van de ene
regel `review_runs_unlinked`, met een leesbare reden, naar het voorbeeld van
`sessionUnlinkedReasons`. Een reden met 0 rijen staat er ook, als 0.

### 5. Plangrootte van oude trajecten

Een gekoppeld planreview-record waarvan het traject geen `plan_tasks` heeft, vult `plan_tasks` en
`plan_path` met `CountPlanTasks` op het planbestand zoals het
is vastgelegd: `git show <final_sha>:<pad>` in de afgeleide repo, en als die commit er niet is, de
versie op `origin/<default branch>` *(gekozen door de gebruiker; de terugval is mijn keuze)*. Een
bestaande `plan_tasks` (uit `telemetry collect`) wordt nooit overschreven. Op de host heeft nu 40
van de 99 gekoppelde trajecten een plangrootte. Specreviews vullen niets.

- `CountPlanTasks` staat nu in `internal/telemetry/collect`, dat `internal/review` al importeert.
  Hij verhuist naar een pakket dat beide kunnen importeren (bijv. `internal/telemetry`) *(eigen
  keuze na specreview, r1-f3)*.
- De vulling loopt alleen mee met een afleiding die echt draait, en alleen voor `linked_by` anders
  dan `record`: nieuwe records laten de plangrootte aan `telemetry collect`. Een mislukte vulling
  wordt op de schrijfroute niet opnieuw geprobeerd *(eigen keuze na specreview, r1-f4)*.

### 6. Het startpunt van de vergelijking

`Cohorts()` blijft zoals het is: het startpunt per repo en onderdeel is de eerste gekoppelde
review-run, ongeacht `linked_by`. Na de backfill verschuift het voor de planreview naar eind
september *(gekozen door de gebruiker)*. Gevolgen die zichtbaar blijven:

- Een traject met een ongekoppelde review telt als *zonder*. De dekkingsregels van §4 tonen hoeveel
  dat er kunnen zijn, met de notitie dat ze de groep *zonder* kunnen vervuilen.
- Trajecten van vóór de telemetrie (november) bestaan vrijwel alleen doordat een review ze aanmaakte;
  *met* reikt daardoor verder terug dan *zonder*. Het correlatielabel blijft staan.

### 7. Inventaris: `review-index --dry-run`

Schrijft niets en opent de database niet voor schrijven. Drukt per record één regel:

```text
plan/<chain>/<attempt> schema=4 → CorneeldH/personal_ai_agent#1021 (chain_key+reviewed_sha)
spec/<chain>/<attempt> schema=5 → ongekoppeld: no_issue
```

Daarna een tabel met aantallen per soort × `schema_version` × uitkomst (`linked_by` of reden), en
de aantallen die de indexer niet leest: oudere attempts van een chain (de nieuwste telt) en
attempts zonder `record.json` (afgebroken runs; op de host 8 plan, 6 spec). SDD-ledgers: 0, met de
reden dat ze niet bewaard worden.

### 8. Eenmalige run en samenvatting

Na de merge, op de host: `lighthouse review-index --dry-run` (inventaris), dan
`lighthouse review-index` twee keer; de tweede drukt `new=0 updated=0 removed=0 runs=0`.
`review-index` drukt daarvoor ook `runs=<n>`, het aantal herschreven run-rijen *(eigen keuze na
specreview, r1-f6)*. Daarna een
comment op #574 met wat de oude reviews laten zien: per onderdeel hoeveel runs gekoppeld zijn, hoe
vaak er iets gevonden werd, hoe vaak overgenomen (`decision`), per plangrootteklasse waar
`plan_tasks` bekend is, gemarkeerd als correlatie. De cijfers komen uit de bestaande aggregaten
van `internal/telemetry/report`, niet uit losse SQL *(mijn keuze)*.

Bijwerking: `ensureTrajectory` maakt trajecten aan voor oude issues. Daardoor stijgen
dekkingsregels als `no_setup` en `no_usage`. Dat zijn echte gaten en ze blijven zichtbaar. De
findings hebben er al 99 aangemaakt *(mijn keuze)*.

## Niet-doelen

- Records herschrijven, of een `trajectory`-veld achteraf in een bestand zetten.
- SDD-ledgers bewaren of opzoeken.
- De repo opslaan in `review_runs` (de dekking telt nog steeds over alle repos).
- Oudere attempts van een chain indexeren.

## Anti-doelen

- Een koppeling die op één bron rust terwijl een geraadpleegde andere bron iets anders zegt.
- Een dekking die een ongekoppeld record als 0 of als stil weglaten toont.

## Aan de bouwer

- De exacte vorm van de migratie (tabel opbouwen) en de testfixtures.
- De tekst van de dekkingsregels en de `--dry-run`-uitvoer, binnen de vorm hierboven.
- `docs/review-index.md` en `docs/telemetry-ui.md` bijwerken; een fragment in `changelog.d/`.

## Verificatie

- Unit: afleiding per bron en per reden, met een nep-`hasCommit` en nep-git; de relink van een
  rij met gelijke hash; geen verlaging zonder repos; idempotentie (tweede run verandert niets);
  `plan_tasks` gevuld als hij leeg is en nooit overschreven.
- Migratie: `internal/store/migrate_test.go`.
- Dekking: `internal/telemetry/report/coverage_test.go`.
- Host: de inventaris telt 240 records; na de run is `review_runs` met gekoppelde findings maar
  zonder traject 0, en hebben meer dan 40 gekoppelde trajecten een `plan_tasks`.
