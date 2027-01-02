# Score-records

Een score-record is een getypeerd oordeel over één onderwerp: een getal, een label of een ja/nee, met de naam van de meting, de soort beoordelaar en de herkomst. Alle signalen die geen eigen tabel verdienen (ontwerpmetingen, mutatiescores, het gezondheidscijfer van agentsview) gebruiken deze ene vorm in `lighthouse.db`. Een naam bestaat pas als hij geregistreerd is; de registratie legt type, bereik, labels en toegestane onderwerpsoorten vast. De termen staan in de [woordenlijst](woordenlijst.md).

Een score laat niets falen: geen run, commit of PR leest er een om te blokkeren. Geen waarde betekent geen record; er is geen standaardwaarde.

## Tabellen

Migratie `0027_scores.sql` maakt vier tabellen. De registratie:

- `score_configs`: `name`, `data_type` (`numeric`, `categorical`, `boolean`), `integer_only`, `min_value`, `max_value` (inclusief, alleen bij `numeric`), `dimension` (`none` of `required`) en `description`.
- `score_config_labels`: de toegestane labels van een `categorical` naam, minstens één.
- `score_config_subjects`: de onderwerpsoorten waaraan een naam mag hangen, minstens één.

De records staan in `scores`:

| Kolom | Betekenis |
| --- | --- |
| `source`, `source_id`, `recorded_at` | Herkomst zoals elders in de db; `UNIQUE (source, source_id)`, tijd in UTC. |
| `repo` | De repo van het record; de db deelt alle repo's. |
| `name` | Geregistreerde naam (FK op `score_configs`). |
| `dimension` | Leeg bij `none`, verplicht bij `required` (contractnaam, asnaam). |
| `subject_kind`, `subject_id` | Het onderwerp, zie hieronder. |
| `value`, `label` | Precies één van beide: `numeric` en `boolean` (0 of 1) in `value`, `categorical` in `label`. |
| `annotator_kind` | De beoordelaarssoort. |

## Onderwerpsoorten

| Soort | `subject_id` | Toetsing door `RecordScore` |
| --- | --- | --- |
| `trajectory` | `trajectories.id`, decimaal | rij bestaat, zelfde `repo` |
| `session` | `sessions.id`, decimaal | rij bestaat, zelfde `repo` |
| `run` | `runs.id`, decimaal (agentrun of geplande ronde) | rij bestaat, zelfde `repo` |
| `cli_run` | vrije tekst van de producent, bijvoorbeeld `cli-<repo-slug>-<RFC3339>` | niet getoetst |
| `pr` | PR-nummer, decimaal, binnen `repo` | alleen de vorm |
| `finding` | `findings.id`, decimaal | rij bestaat, traject heeft dezelfde `repo` |
| `period` | kalendermaand `YYYY-MM` | alleen de vorm |
| `question` | vrije tekst van de producent; geschreven wordt alleen `c:<commentID>:<j>`, de deelvraag `j` van een 🤖 Vraag-comment (#877) | alleen niet leeg |

Er is geen FK op het onderwerp: één vorm voor acht soorten kan dat niet. Afspraak, door schema noch schrijver afgedwongen: een naam onder `period` hoort dimensie `none` te hebben, want de maand staat al in `subject_id`.

## Beoordelaarssoorten

`CODE` (een berekening), `HUMAN` (een mens), `LLM` (een taalmodel) en `AGENT` (een agent). Een tweede beoordelaar van hetzelfde onderwerp is een tweede record met een eigen `source_id`, en dat is gewild.

## Schrijven en lezen

`telemetry.RecordScore` (en `RecordScores`, alles of niets in één transactie) toetst naam, type, bereik, label, onderwerpsoort, dimensie en onderwerp, en schrijft idempotent op `(source, source_id)`: een tweede schrijf met dezelfde sleutel doet niets, ook met een andere waarde. Een correctie krijgt een nieuwe `source_id`.

Lezen gaat via `internal/telemetry/report`: `Dataset.Scores` en `Trajectory.Scores` in `Load`, en los `ScoresFor`, `RecentSubjects` en `ScoreSeries`. Een db zonder tabel `scores` (versie 26) toont zijn telemetrie gewoon; de tabel staat dan in `Dataset.MissingOptional`, niet in `Missing`.

## Recept voor een producent

Een producent registreert zijn namen in een eigen migratie; de registratie is zo versiebeheerd en onafhankelijk van welke binary de db het laatst opende.

1. Kies een naam met een voorvoegsel per producent (`design.`, `test.`, `recovered.`, `agentsview.`): kleine letters, cijfers, punt en underscore, beginnend met een letter.
2. Schrijf een migratie `NNNN_naam.sql` die per naam een rij in `score_configs` zet, plus de rijen in `score_config_labels` (bij `categorical`) en `score_config_subjects`.
3. Kies een `source_id` die een onderwerp, naam en dimensie één keer laat schrijven, bijvoorbeeld `<repo-slug>:<run>:<naam>:<dimensie>`.
4. Schrijf via `telemetry.RecordScore`, nooit met een directe `INSERT`.

Regels voor wijzigen, omdat oude records geldig moeten blijven:

- Een latere migratie mag een bereik verruimen, een label of een onderwerpsoort toevoegen en de beschrijving aanpassen.
- Ze verwijdert of vernauwt niets waarvoor records bestaan. Een naam met records verwijderen weigert de FK.
- Een andere betekenis krijgt een nieuwe naam.
- Een CHECK verruimen (een nieuwe `subject_kind` of `data_type`) vraagt een tabelherbouw. De lijst van `subject_kind` staat in `scores` en in `score_config_subjects`, en `score_configs` is ouder van een FK. Volg daarvoor het recept van `0020_runs_investigate.sql` (`PRAGMA defer_foreign_keys = ON`), niet dat van 0008.

## De scores `question.recommendation` en `question.answer` (#877)

Per beantwoorde deelvraag van een 🤖 Vraag twee records, onderwerpsoort `question` (het id van de deelvraag) en als verplichte dimensie de soort vraag (`technical`, `interaction` of `model`, zie [soort vraag](woordenlijst.md)). `0045_question_scores.sql` registreert beide als `categorical`. `question.recommendation` heeft beoordelaar `AGENT` (wat de agent aanbeval), `question.answer` beoordelaar `HUMAN` (wat de mens koos).

**Labels.** `a` tot en met `f` is de letter van de gekozen of aanbevolen optie. `own_text` is een antwoord dat de mens zelf typte. `none` bij `question.recommendation` is een vraag zonder aanbeveling. `no_answer` is geregistreerd, maar geen schrijver schrijft het: een deelvraag zonder antwoord krijgt geen record, en een aanbeveling die geen optie `a` tot `f` is ook niet.

**Wie schrijft.**

- De dispatcher, doorlopend: bij een antwoord van een mens op een Vraag met een `kind:`-kop (`internal/dispatch/apply_question_score.go`, via het hervatpad). De dimensie is de soort uit de kop; een `mixed` of ontbrekende kop schrijft niets.
- `lighthouse questions measure --write-scores`, historisch: alleen controllervragen van deze repo, nooit vragen uit transcripts. De dimensie is de soort van de classifier. Dit pad ziet elke comment zonder 🤖 onder de Vraag als antwoord van de mens, terwijl de dispatcher alleen auteurs uit `answer_permissions` vertrouwt.

Beide schrijven met bron `lighthouse` en `source_id` `<repo>:c:<commentID>:<j>:<score>`, dus een deelvraag wordt nooit dubbel geschreven. Wie eerst schrijft, legt de dimensie vast: de unieke sleutel is `(source, source_id)` en de dimensie zit er niet in, dus de dispatcher gebruikt de soort uit de kop en de batch die van de classifier, en een latere schrijf met een andere soort doet niets.

## Besluit over #385 en #620

- **#385 schrijft score-records.** Zijn metingen zijn kengetallen per onderwerp met een vast type: een geplande ronde als `run`, een handmatige als `cli_run`, een maand als `period`. Een trendtabel ernaast is de eigen tabel die deze vorm wil voorkomen. Detailregels (top-tien klonen, hotspots, paren) zijn geen score en blijven buiten de db. #385 brengt een migratie met zijn namen mee: `0030_design_metrics.sql` registreert de namen `design.change_amp.{n,mean,median,p90,share_over_5,covered}`, `design.hotspots.{top10,pairs}`, `design.axis.status`, `design.round.tree` en `design.round.decision` (`0031_design_duplication.sql` registreert `design.duplication.{ratio,lines,clones}`, `0032_design_imports.sql` registreert `design.imports.violations` met de contractnaam als verplichte dimensie). De maand van change amplification staat als onderwerp `period` met dimensie `none`; alleen `design.change_amp.covered` (een `run`) draagt de maand (`YYYY-MM`) als dimensie.
- **#620 schrijft score-records.** Het is een meting geworden, met de naam `test.mutation.score`. Reden: #907 sloot zonder flinch-integratie, dus niets anders meet de testwaarde. Een mutatiescore is een getal tussen 0 en 1, berekend door code, over een `cli_run`.

## De score `test.mutation.score` (#620)

`lighthouse telemetry mutation --package <pad> --report <gremlins-rapport> [--repo-dir <dir>] [--db <pad>] [--json]` leest het
JSON-rapport van `gremlins unleash` (gepind, zie [pins.md](pins.md)) voor één Go-package en schrijft één score-record.
`0044_mutation_scores.sql` registreert de naam als `numeric` met bereik 0 tot 1, onderwerpsoort `cli_run` en het package
(bijvoorbeeld `internal/pusher`) als verplichte dimensie. De bron is `mutation`, de beoordelaar code.

De waarde is `KILLED / (KILLED + LIVED)`: alleen gedode en overlevende mutanten tellen; `NOT COVERED`, `RUN TIMED OUT` en
andere uitkomsten staan buiten de score. De `source_id` is `<repo-slug>:<datum>:test.mutation.score:<package>`: een tweede run
op dezelfde dag schrijft niets nieuws. Het is een meting, geen poort. De detaillijst (tests zonder eigen mutant, de kill matrix)
is geen score en staat in de proefuitkomst, niet in de db; `killed_by` is een ondergrens omdat gremlins met `-failfast` draait.

## De score `decision.shadow` (#812)

Beslist een mens bij een beslispunt van de workflow-route (zie [tick.md](tick.md#beslispunten)), dan schrijft tick
`decision.shadow`: wat de machine zou hebben gezegd. `0035_decision_scores.sql` registreert de naam als `categorical` met de
labels `yes` en `no`, onderwerpsoort `run` en het beslispunt als verplichte dimensie. Het label is het advies van de rij die
het punt vroeg (`runs.decision.advice`); zonder advies (een reviewer die niet kon oordelen) komt er geen record. Het onderwerp
is de rij die het besluit uitvoert, of bij een `no` de rij die vroeg. Alleen besluiten van een mens tellen, nooit die van een
machine. De `source_id` is `<repo>:<run>:decision.shadow:<punt>`; een mislukte schrijf is een logregel en blokkeert niets.
De score meet of een machinebeslisser dezelfde keuze zou maken als de mens, voor je `[decisions]` verruimt.

## De score `adopted_realized` (#831)

*Overgenomen* zegt dat een mens een bevinding van een plan- of spec-review heeft aangenomen; `adopted_realized` zegt of het
artefact daarna ook veranderd is. `0039_adopted_realized.sql` registreert de naam als `categorical` met de labels `yes`, `no`,
`unknown` en `not_measurable`, onderwerpsoort `finding`, zonder dimensie. Termen als bevinding en besluit staan in de
[woordenlijst](woordenlijst.md). De annotator is `code`, de `source_id` is `<repo>:<finding.id>:adopted_realized`.

**Moment.** Bij de eerste meting van de gemergde PR van het issue (`lighthouse measure-recovery`, PR met kop `issue-<nr>-…`),
voor elke overgenomen bevinding van `plan_review` en `spec_review` zonder oordeel. Het oordeel is eenmalig: een bevinding met een
oordeel wordt overgeslagen. Spec en plan staan als versieketen in de issue-comments; die ketens zijn de bron.

**Vergeleken versies.** *Gereviewd* is de complete versie in de keten van het gereviewde bestand waarvan de hash gelijk is aan de
entry van de ronde in `round_artefacts` van `record.json`. *Laatste* is de versie aan het einde van de reviewlus: de hash van
`<kind>.md` naast `record.json`, niet de versie na de bouw (die telt afgevinkte stappen als wijziging).

**Actielijst**, eerste treffer wint. De sectie is de `spec_section` of `plan_section` van de bevinding in `round-<n>.json`; een
verwijzing is `#<nr>` met `<nr>` ongelijk aan het issue zelf.

1. De sectie is in beide versies gevonden en verschilt: `yes`.
2. De sectie ontbreekt in een van beide versies en de reden van het besluit (`round-<n>.decisions.json`) verwijst naar een ander
   issue: `yes`. Zonder zo'n verwijzing: `unknown`, want een kop die ontbreekt of vrije tekst valt buiten de regels.
3. De sectie is in beide gevonden en gelijk, en de reden van het besluit verwijst naar een ander issue: `yes`.
4. De laatste sectie bevat een verwijzing die de gereviewde niet had: `yes`.
5. Anders: `no`. Een antwoord zonder wijziging of verwijzing telt niet.

Een `finding_key` die niet de vorm `r<n>-f<m>` heeft, of een ronde zonder sectie voor de bevinding, geeft `unknown` met reden.
`not_measurable` volgt als een versie ontbreekt: geen keten, `round_artefacts` ontbreekt of de entry is leeg, de gereviewde of
laatste hash staat niet als complete versie in de keten, of `<kind>.md` ontbreekt naast het record. De reden staat in de
uitvoerregel van de meting (`realized #<issue> <key>: <label> — <reden>`). Die regel zie je alleen bij een handmatige
`lighthouse measure-recovery`; het geplande pad gooit de uitvoer weg, dus daar blijft alleen het label over. Een mislukte schrijf is
een logregel en blokkeert niets.

**Wat niet beoordeeld wordt.** Een `record.json` of `<kind>.md` dat niet te lezen is (een verplaatste dataroot, een hub-rij met een
vreemd of leeg `record_path`) geeft geen score maar alleen een uitvoerregel `not judged, tries again later`; een latere meting
probeert het opnieuw. Alleen merges in het meetvenster, of met een open herstelrij, worden beoordeeld: de historie wordt niet
bijgevuld. De terugval op `Task <n>` of `Taak <n>` vergelijkt de héle taaksectie, dus elke wijziging in die taak geeft `yes` voor
elke bevinding die die taak noemt.

**Bij het cijfer.** Een gewijzigde sectie bewijst niet dat de bevinding is opgelost. In de Components-tab telt *Adopted (verwerkt)*
`yes / (yes + no)` over de overgenomen bevindingen met een oordeel; `unknown` en `not_measurable` staan apart als aandeel *unknown*
([telemetry-ui.md](telemetry-ui.md)). Een rechter die `unknown` beoordeelt is nog niet gebouwd; zijn oordelen komen niet in dit cijfer.

## De scores `scope.*` (#855)

`lighthouse telemetry scope [--since <duur>] [--dry-run] [--json]` meet per traject (onderwerpsoort `trajectory`) met een
gemergede PR binnen `--since` hoeveel werk buiten het plan viel. `0040_scope_scores.sql` registreert de namen; de bron is
`scope`, de beoordelaar code. De namen:

- `scope.files_outside_plan` (numeriek): de bestanden van de PR-diff die plan en spec niet noemen. Changelogfragmenten, het
  gebiedsdocument en de geïnstalleerde packkopie tellen niet mee.
- `scope.handoffs` (numeriek): de keren dat een sessie het werk aan de gebruiker overdroeg.
- `scope.new_issues` (numeriek): de nieuwe issues die de sessies aanmaakten.
- `scope.ignore_candidates` (numeriek): de mislukkingen die een sessie als al bestaand markeerde, geteld in een sessie
  zonder overdracht of nieuw issue.
- `scope.unmeasurable` (categorisch): waarom een traject niet te meten is, met het label `no_plan` (geen plan gevonden),
  `unreadable_plan` (het planpad is er, de tekst niet te lezen), `no_pr` (geen gemergede PR met de branch van het traject; het commando schrijft dit label in de praktijk niet, want een traject zonder gemergede PR binnen `--since` valt buiten de lijst) of
  `no_session` (geen leesbaar transcript; een `workplace:`- of `agentsview:`-sessie is geen bestand).

Een run schrijft de vier getallen of één `scope.unmeasurable`; een traject dat eerder niet te meten was en nu wel, houdt het oude
record ernaast. Een lezer neemt het numerieke record als het er is. De `source_id` is `<repo>:<issue>:<naam>`, voor
`scope.unmeasurable` `<repo>:<issue>:scope.unmeasurable:<label>`. Een nieuwe run schrijft niets opnieuw voor een traject met
een numeriek record; een traject dat niet te meten was, wordt elke run opnieuw gemeten en schrijft alleen een nieuw label als het
label verandert. Een traject zonder gemergede PR binnen `--since` staat niet in de lijst. `--dry-run` schrijft
niets en opent de database alleen-lezen. Een mislukte meting van één traject geeft exitcode 1 en stopt de rest niet.

## De scores `agentsview.*` (#832)

De agentsview-pas van `lighthouse telemetry collect` schrijft per sessie twee namen (`0048_agentsview_scores.sql` registreert ze), onderwerpsoort `session`, beoordelaar `CODE`, bron `agentsview`:

- `agentsview.health_grade` (categorisch, dimensie `none`): het gezondheidscijfer `A` tot en met `F`.
- `agentsview.friction` (numeriek, vast een record per dimensie, in deze volgorde): `tool_failure`, `tool_retry`, `edit_churn`, `compaction`, `mid_task_compaction` en `failure_streak`.

De waarden komen uit `DbSession` van `GET /api/v1/sessions`; de pas pint `api_version` 57 (`MinAPIVersion`) en alle negen velden bestaan daar (nagelopen in agentsview v0.51.0). De `source_id` is `<repo>:<sessie>:<naam>:<dimensie>`; bij het cijfer is de dimensie leeg, dus die `source_id` eindigt op `:`.

Een sessie krijgt scores als ze gesloten is, haar signalen niet meer wachten (`pending`) en het cijfer bekend is, en alleen als ze een `sessions`-rij in de repo heeft, want het onderwerp moet bestaan. Dat geldt ook voor een sessie waarvan OTel het gebruik beheert: de pas haalt haar berichten niet op, maar de signalen komen uit de lijst, en de rij die OTel schreef is het onderwerp. Schrijven is eenmalig per sessie: berekent agentsview later anders, dan blijft het eerste record staan (idempotent op `(source, source_id)`).

Het cijfer en de tellingen zijn een heuristiek van agentsview, geen grondwaarheid en geen meting van lighthouse; de UI toont ze met die herkomst ([telemetry-ui.md](telemetry-ui.md)). Zonder `[agentsview]` in `host.toml` of met `off` schrijft de pas niets en blijft de statusregel `agentsview: not_configured`. De samenvatting is `agentsview: N scores`.

Bekende grens: met `--since-last` is het venster `CheckedAt` min een uur. Een sessie waarvan de signalen pas meer dan ongeveer een uur na haar laatste activiteit klaar zijn, kan daardoor nooit gescoord worden. Dat is aanvaard.

De fixture van de client (`internal/agentsview/testdata/sessions_signals.json`) volgt het schema maar is synthetisch; een echte agentsview-instantie is niet getoetst (niet te meten op deze host). Levert de API de velden ooit niet meer, dan is de terugval de MCP-tool `get_quality_signals` (1a), nooit het uitlezen van de SQLite van agentsview.

## De score `recovered.label` (#829)

De heuristiek *Recovered* ([telemetry-ui.md](telemetry-ui.md)) telt herstel na een merge uit commits, bug-issues en heropeningen. `recovered.label` is het oordeel van een beoordelaar over dezelfde vraag, om die heuristiek te toetsen. `0055_recovery_validation.sql` registreert de naam (categorisch, dimensie `none`, onderwerpsoort `pr`) en maakt de tabellen voor de steekproef.

**Definitie.** Een herstel is een wijziging na de merge die nodig was omdat de gemergede PR iets fout deed of kapotmaakte. Gewoon vervolgwerk in hetzelfde bestand telt niet. De beoordelaar kijkt naar hetzelfde venster als de heuristiek, `(merged_at, merged_at + 7 dagen]`, zodat de overeenstemming niet de vensterlengte meet.

**Labels.** `none`, `fix`, `revert` of `reopen`. Geldt er meer dan een, dan gaat `revert` voor `reopen` en `reopen` voor `fix`. In de vergelijking is elk label behalve `none` een herstel.

**Beoordelaar.** Alleen `HUMAN` telt; een taalmodel als beoordelaar zou `LLM` zijn (niet gebouwd). Een label hoort bij een repo en een PR, niet bij een steekproefnaam: een tweede steekproef met een andere naam hergebruikt de labels. Per PR telt het nieuwste label.

### Steekproef

- De populatie is per repo elke PR met een herstelmeting waarvan het venster dicht is (`recovered` of `none`).
- De steekproef is per repo 30 PR's: 15 die de heuristiek `recovered` noemt en 15 die ze `none` noemt. Voor #829 zijn de repo's lighthouse en paia. Heeft een groep er minder, dan gaan ze allemaal mee.
- Waarom zo groot: 60 PR's is de vastgelegde begingrootte van #829, geen uitkomst van een powerberekening. Half om half, zodat beide uitkomsten van de heuristiek genoeg PR's hebben om te beoordelen. Of het genoeg is, blijkt uit het interval: is dat te breed voor een oordeel, dan meldt `report` hoeveel labels erbij moeten.
- De trekking is herhaalbaar: per groep in oplopende volgorde van een SHA-256-hash van seed, repo en PR-nummer.
- Per PR worden de route en de uitkomst van de heuristiek vastgelegd zoals ze bij de trekking waren.
- Een opgeslagen steekproef houdt haar seed, populatietellingen, peildatum en PR's. Een grotere `--per-class` vult alleen aan, met PR's die uiterlijk op de peildatum gemerged zijn (de nieuwste merge bij de eerste trekking).
- Steekproef en labels staan alleen in de lokale database; de hub krijgt ze niet.

### Berekening

- **Weging.** Een half-om-halfsteekproef is niet de populatie. Elke gelabelde PR telt daarom voor de populatie van zijn groep gedeeld door het aantal gelabelde PR's van die groep. Cohens kappa wordt over die gewogen 2x2-tabel berekend.
- **Onzekerheid.** Een 95%-percentielbootstrap: 2000 trekkingen met teruglegging binnen elke groep, met de seed van de steekproef. Trekkingen zonder gedefinieerde kappa vallen weg.
- **Oordeel**, tegen de drempel 0,6: ondergrens minstens 0,6 is `sufficient`; bovengrens onder 0,6 is `low`; anders `undecided`, met een schatting van het aantal extra labels (*N*, over beide groepen samen; zie [Opdrachten](#opdrachten)). Ligt kappa precies op de drempel, dan volgt er geen aantal. Geven heuristiek en beoordelaar alle PR's hetzelfde ene oordeel, dan is kappa niet te berekenen en is het oordeel `undefined`.

Zolang niet elke PR van de steekproef een label heeft, is het oordeel `not_validated`. `report` toont dan alleen de voortgang, zodat de beoordelaar de uitkomst van de heuristiek niet leert kennen. Bij een volledig gelabelde steekproef met een ongedefinieerde kappa eindigt `report` met `<repo>: kappa niet te berekenen (30/30)`. Het tabblad toont *niet gevalideerd*, ook bij een volledig gelabelde steekproef met een ongedefinieerde kappa.

### Opdrachten

Meet eerst het herstel, daarna de drie stappen:

```sh
lighthouse measure-recovery --repo-dir <pad> --days 90 >/dev/null
```

De uitvoer gaat weg omdat `measure-recovery` per PR afdrukt of de heuristiek haar `recovered` noemt; wie dat leest, beoordeelt niet meer blind. Alleen fatale fouten, die de opdracht stoppen, komen op stderr en blijven zichtbaar; meldingen over een afzonderlijke PR of issue gaan mee weg. Open om dezelfde reden de trajecten van deze repo's op het Telemetry-tabblad niet zolang het labelen niet klaar is.

1. `lighthouse telemetry recovery sample --repo-dir <pad>` trekt de steekproef en drukt alleen aantallen af (`--per-class`, standaard 15; `--seed`, standaard 829).
2. `lighthouse telemetry recovery label --repo-dir <pad>` vraagt per PR zonder label een label; gelabelde PR's slaat het over. Het werkt alleen in een terminal. Het toont wat er in het venster gebeurde, niet wat de heuristiek vond: van de commits alleen die een bestand met de merge delen, met die bestandsnamen. De andere commits, ook die alleen een map delen, toont `m`. Bestanden onder `changelog.d/` tellen daarbij niet mee, want elke PR voegt er een toe. Elk antwoord wordt direct bewaard en herhaald als `PR #<n>: <label>`; een volgende run gaat verder waar deze stopte. Kan het bewijs van een PR niet gelezen worden, dan meldt het de fout en gaat het door met de volgende.

   Een fout label corrigeer je met `label --repo-dir <pad> --pr <n>`: dat beoordeelt die ene PR van de steekproef opnieuw, en het nieuwste label telt.
3. `lighthouse telemetry recovery report` drukt per repo tellingen, kappa met interval, oordeel, soorten en routes af, zonder PR-nummers of titels (`--json` voor JSON).

Alle drie kennen `--sample` (standaard `829`) en `--db`.

Is het oordeel `undecided` met *about N extra labels*, trek dan bij met `sample --per-class <15 + N/2>` (N/2 naar boven afgerond; 15 is de vorige `--per-class`) en label de nieuwe PR's. Een groep groeit niet verder dan haar gemeten PR's die uiterlijk op de peildatum gemerged zijn; is een groep op, dan komen er minder dan N bij.

### Grenzen

- Een PR zonder branch `issue-<nr>-…` heeft geen herstelmeting en komt niet in de steekproef.
- Een dichte herstelmeting wordt nooit opnieuw gemeten. Wie de heuristiek aanpast, verandert daarmee de oude uitkomsten niet.
- Bij volledige overeenstemming valt het bootstrapinterval samen tot [1, 1]. Een kleine steekproef toont dan geen onzekerheid, terwijl die er wel is.
