# Telemetry: het tabblad

Het tabblad *Telemetry* van `lighthouse serve` (`#telemetry`) laat per onderdeel van de keten zien
wat de telemetrie in `lighthouse.db` erover zegt: helpt een planreview, wat kost een traject, hoe
vaak moest werk na de merge hersteld worden. Het tabblad leest alleen de database, via een
readonly-verbinding; het leest geen forge en schrijft niets. De UI-teksten zijn Engels, zoals de
rest van de UI. De uitzondering is *niet gevalideerd* bij *Recovered*.

![Het tabblad Telemetry](images/ui-telemetry-light.png)

In het donkere thema ziet het tabblad er zo uit: [ui-telemetry-dark.png](images/ui-telemetry-dark.png).

## De vier delen

Bovenaan staat een filterbalk (repo, route, plangrootte, PR-grootte, gebied, model, harness). Het
volle filter geldt voor Components en Trajectories; Timeline en Coverage nemen alleen de repo.

- **Components.** Eén vergelijkingsblok per onderdeel: `plan_review` en `spec_review` (met en
  zonder review), `lane` (`sdd` tegen `native`), `model` en `harness` (een groep per waarde). Per
  groep het aantal trajecten (in een reviewblok ook het aantal reviews), en: *Found* (aandeel
  reviews met minstens één bevinding), *Adopted (besluit)* (overgenomen bevindingen van die met een
  besluit), *Adopted (verwerkt)* (van de overgenomen plan- en spec-bevindingen met een oordeel: het
  aandeel `yes` tegen `yes` plus `no`; eronder het aandeel *unknown* over alle oordelen, `not_measurable`
  inbegrepen; de definitie staat in [scores.md](scores.md#de-score-adopted_realized-831)),
  *Cost* (mediaan van de trajectkosten, met `cost_kind`), *Recovered* (aandeel hersteld),
  *Recovery items* (gemiddeld aantal herstelacties), *Recovery items / 100 lines* (herstelacties
  per 100 gewijzigde coderegels), *Questions* (mediaan, alleen over trajecten
  met een run of sessie), *Active* en *Human wait* (mediaan in uren; de API levert seconden).
  Found en de twee Adopted-kolommen gelden alleen in een reviewblok; elders staan ze als *n/a*. Kosten en afloop
  tellen alleen over afgeronde trajecten: minstens één herstelmeting en geen met een open venster.
  Onder een reviewblok staat per groep het aantal bevindingen met de verdeling naar ernst, en
  hoeveel er open zijn gelaten (`left_open`) of nog geen besluit hebben (`undecided`).

  Elk vergelijkingsblok draagt een label: *Observed, not caused* (correlatie: de groepen zijn niet
  door lighthouse ingedeeld) of *Assigned by lighthouse* (elke groep is zuiver ingedeeld en
  minstens één is een `variant:`). Een reviewblok zegt onder de tabel dat de reviewkosten niet
  gemeten zijn zolang geen traject in *with* kosten van dat ketenonderdeel heeft. Onder het blok staat hoeveel trajecten buiten de vergelijking vallen en waarom,
  voor zover het blok dat telt: buiten het cohort bij de reviewblokken, geen of gemengde lane bij
  `lane`, en lopend of zonder herstelmeting bij elk blok. Trajecten zonder model of met meer dan
  één harness staan in geen blok en ook niet in die regel; Coverage telt ze (`no_model`,
  `harness_mixed`). Een Codex-sessie die alleen een plan- of specreview is (`review-run`), telt met
  tokens en kosten mee, maar niet voor harness, model, set-up of toewijzing van het traject: dat is
  hulp bij het werk, niet het werk zelf. `task_review`, `final_review` en `test_gate` hebben (nog) geen bron: zij staan
  er zonder label, alleen met hun reden. `pr_review` is geen vergelijking: roborev schrijft geen
  `review_runs`-rij, dus geen cohort plaatst een traject met of zonder. Het blok heeft één groep
  `roborev` over de trajecten met bevindingen van `component = 'pr_review'`: het aantal
  bevindingen, de verdeling naar ernst, hoeveel `left_open` of zonder besluit zijn, en Adopted over
  de bevindingen met een besluit. Het blok draagt geen label.

  *Recovery items / 100 lines* telt eerst de herstelacties en de coderegels van de groep op en
  deelt ze dan. Alleen afgeronde trajecten waarvan elke PR gemeten coderegels heeft, met een som
  boven 0, tellen mee; `n` is hun aantal.

  Boven de blokken staat per repo (het repofilter geldt) of *Recovered* tegen handlabels getoetst
  is: `Recovered (<repo>): κ 0.68, <datum>` of `Recovered (<repo>): niet gevalideerd`. Staat er
  (onder het repofilter) geen repo in de data, dan staat er `Recovered: niet gevalideerd`. Het
  tabblad leest alleen de steekproef `829`. Definitie, steekproef en grenzen staan in
  [scores.md](scores.md#de-score-recoveredlabel-829).

  Validatie: niet gevalideerd.

- **Timeline.** Per ISO-week de kosten (staven) en de mensvragen (lijn), en daaronder een tabel met
  per week de afgeronde trajecten en hoeveel daarvan hersteld moesten worden. Een week vóór de
  eerste meting van een reeks is *not measured*, niet 0. De kosten vallen in de week van
  `usage.recorded_at`: de week waarin `telemetry collect` ze vastlegde, niet de week waarin het werk
  gebeurde. Een eerste `collect` over oude transcripten zet dus alle eerdere kosten in één week; dat
  is een bekende beperking.
- **Trajectories.** Alle trajecten, sorteerbaar op repo, issue, grootte, kosten en herstel, en te
  filteren op onderdeel. Herstel staat als *window open*, *recovered*, *no recovery needed* of
  *not measured* (geen herstelmeting). Een regel opent het detail (`#telemetry/trajectory/<id>`):
  runs en sessies met tokens en kosten per model, reviews met hun bevindingen, *Other findings*
  (bevindingen zonder reviewrun, zoals een SDD-ledger), herstelmetingen, gebeurtenissen en de tijd
  per oorzaak in uren. Van een bevinding staan alleen onderdeel, sleutel, ernst, besluit
  (*undecided* zonder besluit) en recordpad.
- **Coverage.** Elk gat in de meting als aantal met reden: sessies en reviewrecords zonder traject
  (één regel per reden, ook met 0: `no_trajectory`, `no_repos`, `no_repo`, `no_issue` en
  `issue_conflict`, als `review_runs_unlinked_<reden>`),
  trajecten vóór het cohort van een review, zonder inzet, kosten, route, gebied of PR-grootte,
  buiten de afloop (lopend of zonder herstelmeting) of buiten de lane-, model- of
  harnessvergelijking, en wat helemaal niet gemeten wordt. De regel `sessions_no_chain_skill` telt
  sessies met OTel-gebruik die op een traject staan maar waarin geen ketenskill is vastgelegd:
  hun gebruik heeft ketenonderdeel `""` en valt buiten de reviewkosten.

### Interactieve reviews

De hook `session-chain-check` legt per sessie vast welke ketenskill wanneer begon. De OTel-pas
deelt het gebruik van de sessie daarmee in tijdvensters in, en schrijft het per model en per
ketenonderdeel in `usage` (`chain_part`). Een traject met interactief gebruik onder `spec_review`
of `plan_review` staat in het reviewblok bij *with*, ook zonder `review_runs`-rij. De maat
`review_cost` (`Group.ReviewCost`) telt in die groep de kosten van dat ketenonderdeel; in elke
andere groep is hij *not applicable*. Let op: `review_cost` telt alle trajecten in *with*, ook
lopende, terwijl de andere kostenmaten alleen afgesloten trajecten tellen. Zolang geen enkel
traject in *with* kosten per ketenonderdeel heeft, blijft de reden `not measured — review costs are not recorded`.
Een ketenonderdeel loopt door tot de volgende ketenskill: werk ertussen (zoals het schrijven van het plan na `lighthouse-review-spec`) telt in dat onderdeel mee, dus `review_cost` kan te hoog uitvallen.
Zie [telemetry-bronnen](telemetry-bronnen.md) voor de tijdvensters.

### Reviewrecords zonder traject en het startpunt

Elke regel voor reviewrecords zonder traject draagt de notitie dat ongekoppelde reviews de groep
*zonder* kunnen vervuilen: een traject met een ongekoppelde review telt als *zonder*. De regels
tellen over alle repos (`review_runs` bewaart geen repo); onder een repofilter zegt de notitie dat
ook. `no_trajectory` betekent nu alleen: rijen van vóór de migratie die nog niet opnieuw zijn
afgeleid (draai `lighthouse review-index`). Het startpunt van de vergelijking per repo en onderdeel
is de eerste gekoppelde review-run, ongeacht `linked_by`; door het koppelen van oude records
(zie [`review-index.md`](review-index.md)) verschuift het voor de planreview naar eind september.
Trajecten van vóór de telemetrie bestaan vrijwel alleen doordat een review ze aanmaakte, dus
*met* reikt verder terug dan *zonder*; het correlatielabel blijft staan. Het koppelen maakt ook
trajecten voor oude issues aan, waardoor regels als `no_setup` en `no_usage` stijgen: dat zijn echte
gaten.

## Signalen van agentsview (#832)

Onder Coverage staat, als er scores zijn, een sectie met de sessies waarvoor agentsview een
gezondheidscijfer en friction-tellingen gaf. De regels komen uit `agentsview_sessions` in de
coverage-respons: de 50 laatst gescoorde sessies, gefilterd op de repo van het tabblad, zonder
koppeling naar een traject (zulke sessies zijn niet aan een traject gebonden). Elke regel draagt
de vaste tekst `agentsview, heuristiek`: het is de inschatting van agentsview, geen meting van
lighthouse. Zonder scores is de sectie er niet. Namen en regels: [scores](scores.md#de-scores-agentsview-832).

## Wat *not measured* betekent

Een maat zonder waarde heet *not measured*, nooit 0: er is geen bron, of geen enkel traject in de
groep levert de waarde. De reden staat erbij (als tooltip in een cel, als tekst in Coverage). Een
maat over minder dan vijf eenheden staat grijs met *too few* en de eenheid: *trajectories*, of
*reviews* bij Found, *decided findings* bij Adopted (besluit) en *adopted findings* bij Adopted (verwerkt). Vast *not measured*
zijn:

- de **reviewkosten**, maar alleen zolang er niets te meten valt. De regel `review_costs` in Coverage
  telt de geprijsde `usage`-rijen van Codex-sessies met ketenonderdeel `plan_review` of `spec_review`
  (de reviews van [`review-run`](telemetry-bronnen.md#stap-3-otel-821)); zonder zo'n rij staat er
  `review costs: not recorded`. Interactief reviewgebruik van een andere harness telt niet voor die
  regel, wel voor `review_cost` in de reviewblokken (zie *Interactieve reviews* hierboven);
- `task_review`: een SDD-ledger komt alleen met een handmatige `review-index --ledger` in de
  database en heeft geen besluit per bevinding;
- `final_review` en `test_gate`: geen bron in deze milestone; `pr_review` heeft er een (de
  roborev-bevindingen, zie [`review-index.md`](review-index.md)) en staat in Coverage met het
  aantal geïndexeerde bevindingen;
- Codex en OpenCode als harness: geen bron tot Explore/exploit.

## Werktijd en wachttijd van de mens

`lighthouse trajectory` en `lighthouse telemetry clocks collect` leggen per issue acht klokken vast
(tabel `trajectory_clocks`). Drie ervan gaan over de mens, en ze zijn niet hetzelfde:

- **Werktijd van de mens** is de *shapetijd* en het aantal ingrepen. De shapetijd (`dev_shape`) is
  de tijd dat sessies aan het issue gekoppeld waren, vóór de eerste run. Het is open-sessietijd en
  dus een bovengrens: een open sessie bewijst niet dat iemand werkt. Zonder run of zonder gekoppelde
  sessie is de klok *not measured* (`no_run`, `no_linked_session`). De ingrepen
  (`dev_interventions`) zijn een telling: de vragen aan de mens plus de keren dat een run
  interactief moest worden.
- **Wachttijd van de mens** is `Human` in de timeline: een open vraag en de teruggave. Dit is de
  tijd dat het traject op de mens wacht, niet de tijd dat de mens werkt.
- `dev_verification` (de verificatietijd van de developer) heeft nog geen bron: de klok staat op
  *not measured* met reden `no_source`.

Beide staan los van de agenttijd (`Active`, klok `agent_active`) en van de doorlooptijd (de
`lead_*`-klokken), en worden nooit opgeteld: er is geen totaal. De meting is individueel, voor de
developer zelf; er is geen aggregatie per persoon.

## Wat het tabblad vult

Drie opdrachten schrijven wat het tabblad leest; geen ervan draait vanuit het tabblad. De
vier leesopdrachten `lighthouse telemetry components|coverage|timeline|trajectories` geven
dezelfde JSON als de endpoints hieronder, zonder draaiende `serve`.

- **`lighthouse telemetry collect`** leest de Claude Code-transcripten van de repo: inzet
  (`setups`: model, harness, lane), tokens en kosten (`usage`), sessies en hun vragen. De
  SessionStart-hook `telemetry-collect-check` start hem per sessie. Zie
  [`install.md`](install.md), *Inzet, kosten en tokens*.
- **`lighthouse review-index`** koppelt de plan- en specreviewrecords aan hun traject: één
  `review_runs`-rij per afgerond record en de bevindingen in `findings`. Zie
  [`review-index.md`](review-index.md).
- **`lighthouse measure-recovery --repo-dir <pad>`** meet per gemergde PR het herstel na de merge
  (`recoveries`, `recovery_items`) en legt de kenmerken van het traject vast: route (uit het
  triagecomment van `lighthouse triage` of van `/lighthouse-start-issue`, dat met
  `lighthouse route-mark` ook voor handwerk een route vastlegt), gebied (uit het gebiedslabel) en PR-grootte (coderegels). Een traject zonder
  triagemarker kost bij elke run twee forge-lezingen en een `traits #<issue>:`-regel, tot de
  marker er is. Een gebied zoekt hij alleen met `[labels] area_prefix`. Wat de forge niet kon
  leveren (bijvoorbeeld een mislukte lezing van de comments) blijft leeg tot een volgende run.
  Een herstel is van een van vier soorten: `fix`, `revert`, `bug_issue` of `reopen`. `reopen` is
  een issue dat de PR met `Closes` sloot en dat in `(merged_at, merged_at + 7 dagen]` heropend
  wordt, bijvoorbeeld door ingang C van `lighthouse-close-issue`. Een heropening buiten het venster
  of van een issue dat de PR alleen met `Refs` noemt telt niet. Alleen het issue van de branch
  (`issue-<n>-…`) wordt gecontroleerd, niet elk ander issue dat de PR met `Closes` sluit. Zie
  [`install.md`](install.md), *Herstel na merge*.

Een database die nog niet gemigreerd is (zonder `review_runs` of een andere tabel) geeft geen
fout: Coverage meldt *database not migrated* met de ontbrekende tabellen.

## Endpoints

Het tabblad leest vijf endpoints; elk heeft een CLI-tegenhanger (zie [`install.md`](install.md),
*Inzet, kosten en tokens*) die dezelfde JSON uit dezelfde functie print. De filterparameters zijn `repo`, `route`, `size`, `pr_size`,
`area`, `model` en `harness`:

- `GET /api/telemetry/components` (alle filterparameters) — de vergelijkingsblokken, met `label`,
  `label_note` en per maat `value`, `n` en `reason`, en `validation`: per repo `kappa` (`null` is
  niet gevalideerd), `date`, `labeled` en `total`;
- `GET /api/telemetry/timeline?repo=` — de weken en markeringen;
- `GET /api/telemetry/trajectories` (alle filterparameters plus `component`) — de trajectenlijst;
- `GET /api/telemetry/trajectories/{id}` — het detail van één traject;
- `GET /api/telemetry/coverage?repo=` — de dekkingsregels, en `agentsview_sessions` als er agentsview-scores zijn.

Een screenshot van het tabblad maak je met
`cd web && node e2e/screenshot.mjs <url> <bestand> telemetry`.
