# Priorities: wat het tabblad leest

Het paneel *Priorities* op het tabblad Intent leest per repo één `forge.Planning` (`internal/forge/planning.go`).
Dit document legt vast wat die lezing opvraagt, wat ze kost en wat live is gecontroleerd.

## Wat `Planning` leest (GitHub)

`Planning` gebruikt geen GraphQL: alleen REST, met conditionele requests (`ETag`), zodat een
ongewijzigde pagina als `304` terugkomt en niet meetelt voor de rate limit. Een leeg
GraphQL-budget laat het tabblad dus niet falen.

1. Issues: `issues?state=open` in pagina's van 100, pull requests overgeslagen. Elk issue draagt
   zijn milestone en labels mee (een open issue in een gesloten milestone houdt
   `Milestone.State == "closed"`). `PlanIssue.BlockedBy` komt uit `issue_dependencies_summary` in
   die lijst; heeft een issue blockers, dan leest `Planning` ze met één `blocked_by`-request per
   issue. Alleen **open** blockers komen erin: een gesloten blocker blokkeert niets.
2. Milestones: alle **open** milestones, ook die zonder issues.
3. Per open milestone één `issues?state=closed&milestone=<n>`; Go houdt de issues met
   `state_reason == completed` over in `MilestoneCount.Closed`, en `Done` is `len(Closed)`.
   `Open` is het aantal open issues (zonder pull requests) uit de lijst van punt 1.

`Done` telt alleen issues gesloten als *completed* (een oud issue zonder `state_reason` telt
als klaar, zoals in `report.go`). REST `closed_issues` telt *not planned* mee en
wordt daarom niet gebruikt. Pull requests en issues gesloten als *not planned* tellen in geen van
beide: niet in `Done` en niet in `Closed`, zodat de blokjes en het percentage niet uiteen kunnen
lopen.

## Kosten van één bouw (GitHub)

Een bouw kost geen GraphQL-punten. Hij leest één issuelijst (pagina's van 100), de open
milestones, per open milestone één lijst gesloten issues en per issue met blockers één
`blocked_by`-lijst. Elk request is conditioneel (`ETag`): een tweede bouw zonder wijzigingen
krijgt overal `304`, dat niet meetelt voor de rate limit. Heeft de issuelijst van de echte API
geen `issue_dependencies_summary`, dan leest `Planning` de `blocked_by`-lijst van elk issue: dat
is correct maar duurder. De zoekqualifiers en de GraphQL-kostenmeting van #437 zijn vervallen
met de queries waar ze over gingen.

## Twee kostenwijzigingen

- `BuildAll` leest het bord nu één keer per overview-bouw voor repo's die wel een bord hebben maar
  geen statusoptie voor de Controller: ongeveer 53 punten, bij ongeveer 40 bouwen per uur per
  repo. Voorheen werd dat bord daar nooit gelezen.
- GitLab-budget per bouw: 1 + ceil(open/100) issuepagina's, één links-aanroep per open issue en
  één `/issues?state=closed`-aanroep per pagina gesloten issues per open milestone.

## Wat het tabblad toont

`lighthouse serve` toont op het tabblad Intent (`#intent`; `#priorities` leidt daarheen) het paneel
Priorities van één repo, onder het paneel *Course* met de richting van die repo. Het paneel heeft drie
weergaven: een afhankelijkhedengraaf van open issues, een milestone-weergave met voortgang
(`Done` van `Done + Open`, waarbij `Open` het aantal open issues is uit de lijst open issues van `Planning.Issues`, per milestone geteld) en, als laatste rij daarvan, de *Backlog*: de open issues zonder milestone, of in een gesloten milestone. De Backlog is ingeklapt en toont dan alleen de tellingen; een klik op *Backlog* klapt hem uit, en de browser onthoudt dat. Heeft de repo geen open milestone, dan staan dezelfde issues open onder de naam *Open issues*, zonder in- en uitklappen. De blokjes van de Backlog hebben een vaste breedte met het nummer erin (breder bij een nummer van vijf cijfers of meer, zodat het past) en lopen door over zoveel regels als nodig; ze staan in dezelfde volgorde als het open werk in een milestone-balk. De schakelaar *Blocks* kiest die volgorde voor alle rijen: *State* (de standaard, zie *Toestand van een issue*) of *Number*, met de gesloten issues voorop en daarna op nummer; de browser onthoudt de keuze. De tooltip noemt het nummer en de titel, de toestand, waarop het issue wacht en een gesloten milestone (`<milestonetitel> (closed)`). Een bewaarde oude voorkeur voor de tab *Backlog* of *Without milestone* opent Milestones. De derde weergave, *Status*, is een kanban met een kolom per toestand, van links naar rechts: needs session, to do, active, needs action, done. *Blocked* is geen kolom: een geblokkeerd issue staat in de kolom van zijn toestand, met het kruis over het statusblokje en eronder waarop het wacht: `waits on <nr>` (de laagste open blocker, zonder `#`), `waits on external` bij `blocked_external`, of `waits on issue` bij een `blocked_issue` zonder `blocked_by`-relatie (GitLab Free). Elke kaart heeft een kleurstrook in de kleur van de milestone (grijs voor een issue zonder milestone of in een gesloten milestone), het nummer, de titel en, alleen bij een lopende run of een issue dat bij de controller ligt (zie *Toestand van een issue*), het label `controller`, of bij status In progress het label `interactive`. Binnen een kolom staan eerst de kaarten die nergens op wachten, dan die op een issue wachten (`waits on <nr>` en `waits on issue`) en dan die op een derde wachten (`waits on external`); daarbinnen op prio-gewicht aflopend en dan op nummer oplopend (in *active* zakt het werk van de controller, in *needs action* gaat een kaart met een open vraag eerst); de kolom *done* bevat alleen gesloten issues van open milestones en staat op nummer aflopend en toont er 5, met een knop `+ N more` voor de rest. Een filter met een chip per milestone, plus *Without milestone*, bepaalt welke issues in beeld zijn; de keuze staat per browser in `localStorage` onder `lighthouse.priorities`, veld `hiddenMilestones`: de sleutels van de uitgezette milestones (standaard `[]`), zodat een milestone die later verschijnt aan begint. Het oude veld `milestones` wordt niet overgenomen: wie daar een keuze had, ziet na de upgrade eenmalig alle milestones aan en zet ze opnieuw uit. Een tweede filter, *Waits*, heeft een chip per soort wachten: *not waiting*, *waits on issue* en *waits on external*; die keuze staat in het veld `waits` (`null` is alles aan), en ook de kolom *done* telt als *not waiting*. Op Status staat dit filter op de plek van de legenda: de kolommen noemen de toestand al. Het getal op de tab is het aantal open issues in beeld na beide filters, zonder de kolom *done*. De server bouwt de
gegevens per repo, in een eigen refresher los van de overview, elke **300 s** (`PrioritiesInterval`) en
levert ze op `/api/priorities`. De pagina leest, op één plek na: de rang van een milestone
(zie het volgende kopje).

## Laden per repo

`lighthouse serve` houdt één `RepoCache` met per repo twee refreshers: overview (90 s) en planning
(300 s). Ze bouwen alleen voor een repo die iemand heeft gevraagd (`OnDemand`): een vraag houdt de
repo 10 minuten wakker. De Inbox vraagt elke 15 s, Priorities elke 300 s; beide elke 2 s zolang een
gevraagde repo laadt of ververst, en elke 15 s zolang alleen gefaalde repo's over zijn. Een request
leest alleen het geheugen en wacht nooit op de forge. `refreshing` is getoonde data die ouder is
dan het interval plus de bouwtijd van 60 s (standaard 150 s voor de overview, 360 s voor de
planning); `serve --overview-interval` schuift de drempel van de overview mee. Heeft geen gekozen
repo data en laadt, ververst of faalt er een, dan toont het tabblad *Nothing yet in the repos read
so far.* in plaats van een lege weergave. Een mislukte bouw laat de laatste goede waarde staan; de repo staat dan als
`failed` in `sources`, met `error` en `built_at` van die waarde.

- **`sources`.** `/api/priorities` en `/api/inbox` geven een regel per geconfigureerde repo, in
  configuratievolgorde: `state` (`off`, `failed`, `loading`, `ready`), `refreshing`, `built_at` en
  `error`. `off` is een repo die de aanvraag niet vraagt; een repo die niet opent (geen token,
  laadfout, dubbele slug; dan staat het configuratiepad als slug) is `failed`, behalve als hij
  ook niet gevraagd is: dan `off`. Zonder enige geconfigureerde repo is het antwoord 503.
- **Parameters.** `/api/priorities?repos=a/b,c/d` vraagt alleen die repo's; alleen de letterlijke
  waarde `none` betekent geen enkele, een lege lijst betekent alle. `?hidden=a/b`, op `/api/priorities`
  en `/api/inbox`, laat die repo's weg. Een onbekende slug wordt genegeerd.
- **Repokeuze.** De Inbox heeft een filter *Repos* (`web/src/lib/repoFilter.ts`): het geldt ook in
  andere browsertabs, en de browser bewaart de uitgezette repo's in `localStorage` onder
  `lighthouse.repos`, dus een nieuwe repo staat aan. Het tabblad Intent toont één repo, gekozen in de
  lijst *Repo* en bewaard in `lighthouse.priorities`, veld `repo`. Zonder bekende bewaarde keuze is dat
  de eerste repo die het filter van de Inbox niet uitzet, anders de eerste; het tabblad wijzigt dat
  filter niet.
- **Forge-aanroepen.** In `serve` een plafond van 8 gelijktijdige aanroepen per repo en 16 samen,
  10 s per aanroep inclusief de body; in de CLI en de tick 30 s per aanroep. Een bouw heeft 60 s
  per repo en soort (`BuildTimeout`). Elke afgeronde bouw schrijft een logregel (repo, soort, duur,
  aanroepen, fout).
- **Streng.** `/api/questions` en `/api/returned` blijven één strenge lezing (`RepoCache.Strict`):
  502 bij een mislukte overview, 503 zonder forge. De rang van een milestone schrijft
  `PatchPlanning` in de planning van die ene repo.
- **CLI.** `lighthouse priorities --json` en `lighthouse inbox --json` hebben dezelfde `sources`;
  de CLI leest de repo's parallel, met 60 s per repo.

## De rang van een milestone schrijven

De weergave Milestones heeft een schakelaar `Computed` / `Priority`. In `Computed` geldt de
berekende volgorde. In `Priority` staan milestones met een rang bovenaan, op rang, en de
milestones zonder rang daaronder in de berekende volgorde, onder het kopje *No priority yet*, met
de Backlog als laatste rij. In `Computed` scheidt een lijn de Backlog van de milestones. Heeft nog geen milestone een rang,
dan is er geen kopje en geen lijn: de Backlog staat als gewone laatste rij onder de milestones. De knoppen `Up` en `Down` wijzigen
de rang.

- **De regel.** De rang staat in de beschrijving van de milestone, als een regel
  `Priority: N` (N een geheel getal vanaf 1, hoofdletters en omringende spaties doen er niet
  toe). Telt de beschrijving meer geldige regels, dan geldt de eerste. De server schrijft die
  regel; staat hij er niet, dan komt hij onderaan, na een lege regel. De Go-code
  (`internal/priorities/rank.go`) en de SPA (`web/src/lib/priorities/rank.ts`) lezen en
  schrijven hem op dezelfde manier.
- **Het commando.** `lighthouse priorities [--json]` leest de prioriteringslijsten vers van de
  forge, zonder dat `serve` draait, en `lighthouse priorities set-rank --repo <owner/name>
  <number>:<from>:<to>...` schrijft de rang van een of meer milestones (`<from>` is de rang die
  de milestone nu heeft, `none` als hij er geen heeft; `<to>` de nieuwe rang). Met `--json`
  geven beide dezelfde JSON als het endpoint (de lijsten van `/api/priorities` en `{written}`).
  Exit 0 is gelukt, 1 is een forge-, database-, onbekende-repo- of verouderde-rangfout (bij een
  verouderde rang is niets geschreven), 2 is verkeerd gebruik. Een milestone zonder rang zet je
  op rang 1 met `lighthouse priorities set-rank --repo <owner/name> 3:none:1`.
  `lighthouse priorities` ziet dezelfde repo's als `serve` met zijn standaardwaarden (host.toml
  `[dispatch] repos`, anders `LIGHTHOUSE_FORGE_REPO` en `LIGHTHOUSE_FORGE_URL`); een
  `serve --repo`, `serve --forge-url` of `serve --db` die alleen als vlag is gezet ziet het
  commando niet: het leest host.toml en `LIGHTHOUSE_FORGE_*` en gebruikt het standaardpad van
  de database. Het begrip run staat in [de woordenlijst](woordenlijst.md).
- **Het endpoint.** De CLI roept dezelfde Go-functies aan als het endpoint (`priorities.Load`
  voor het leescommando, `priorities.Rank` voor `set-rank`). `POST
  /api/priorities/milestone-ranks` met `{repo, changes: [{number, from, to}]}`; de SPA berekent welke milestones een nieuwe rang
  krijgen, de server rekent geen
  volgorde uit. Hij leest elke milestone vers van de forge en schrijft pas als elke `from`
  nog klopt, en werkt na elke schrijfactie de cache bij. Antwoorden: 200 met `{written}`; 403
  bij een ontbrekende of verkeerde `Origin`; 404 voor een onbekende repo; 409 als een rang op
  de forge anders is dan `from` (niets geschreven; de cache wordt bijgewerkt); 415 bij een
  andere `Content-Type` dan `application/json`; 422 bij een ongeldige body; 502 of 503 bij een
  forgefout of een niet-geconfigureerde forge. Mislukt een schrijfactie halverwege, dan noemt
  de melding de al geschreven milestones (`written=[...]`). Een onbekend milestonenummer geeft
  502 (een leesfout van de forge), geen 404. De server controleert alleen de milestones die hij
  schrijft: geeft iemand intussen een derde milestone een rang, dan kan een gelijke stand
  ontstaan; de weergaven lossen die deterministisch op (berekende volgorde), de server rekent
  zelf geen volgorde uit.
- **`Origin` moet gelijk zijn aan `Host`.** Het endpoint schrijft op de forge met de rechten van
  de server, dus weigert het een verzoek waarvan de host[:poort] van `Origin` niet die van
  `Host` is. Zo kan een andere website in dezelfde browser het niet aanroepen.
- **Devproxy.** De Vite-devproxy staat daarom op `changeOrigin: false` (`web/vite.config.ts`):
  met `true` zou de proxy `Host` herschrijven naar de backend en antwoordt het endpoint 403.
- **Optimistisch.** De pagina toont de nieuwe volgorde meteen, zet de knoppen uit tot het
  antwoord er is, en draait de wijziging terug bij een fout. Bij een 409 verschijnt een
  melding en toont de lijst wat de forge nu heeft.

## Afgeleide begrippen

De SPA leidt deze begrippen af in `web/src/lib/priorities/derive.ts`; de server levert ze niet.

- **Actief.** Een issue is actief als er een open of geparkeerde run op staat, als de
  bordstatus `Controller` is met een open PR (`open_pr`) en zonder blokkade, of als de bordstatus
  `In progress` is zonder blokkade; met een blokkade zijn `Controller` en `In progress` niet
  actief. `Controller` zonder run en zonder open PR is *to do*: het issue wacht dan op een plek,
  de nacht, de tick of een ander issue (zoals `issueState` en
  [architecture/server.md](architecture/server.md)).
- **Toestand van een issue.** `issueState` kiest de eerste passende regel: een gesloten issue is
  *done*; een open vraag geeft *needs action*; het label `needs_session` geeft *needs session*;
  het label `needs_action` geeft *needs action*; een live run geeft *active*, en zonder blokkade
  ook bordstatus `Controller` met een open PR en bordstatus `In progress`; de rest is *to do*
  (intern `ready`), ook `Controller` zonder run en zonder open PR. Los van de toestand ligt een
  *to do*- of *active*-issue *bij de controller* (`controller`) bij een live run, bordstatus
  `Controller` of een plek in de wachtrij `waiting` van de tick (geparkeerd achter een ander
  issue of een PR); op de andere toestanden nooit. Een blokkade (label
  `blocked_issue` of `blocked_external`, of een open blocker) is geen toestand maar een vlag
  (`blocked`): het kruis over de vorm. Een gesloten issue is nooit geblokkeerd. Bij *needs action*
  telt alleen een blokkadelabel: een open blocker alleen zet geen `blocked`, want die stap kan nu
  gezet worden. De labels `needs_action` en `blocked_*` mogen naast elkaar staan (zie
  [developer/labels.md](developer/labels.md), *3- — de blokkade*): dan is de eerste stap van een
  mens terwijl het issue wacht, en draagt het blokje het blokkadeteken. De
  milestone-balk groepeert de blokjes per toestand, van links naar rechts: done, needs action,
  active, to do (eerst zonder kruis), needs session. Binnen een groep staat eerst wat het minst diep
  in een keten van blokkades zit, dan op repo (telt alleen in de Backlog, die repo's kan mengen) en
  dan op nummer; issues in dezelfde cyclus van blokkades blijven bij elkaar. Een laag nummer dat op
  een lange keten wacht, staat dus achter een hoger nummer dat op één issue wacht. `lighthouse state show` drukt dezelfde status
  af (`state: #<nr> <status>`, met `, blocked` erachter bij een blokkade); bij bordstatus
  `Controller` leest het daarvoor de open PR's, met dezelfde branchregel als de server
  (`issue-<nr>` of `issue-<nr>-…`), en een mislukte lezing telt als geen open PR. De wachtrij
  `waiting` kent `state show` niet: het merkteken *bij de controller* drukt het niet af. De API levert daarvoor
  per issue `labels` (de sleutels van de `needs_*`- en `blocked_*`-labels op het issue, nooit
  `null` bij de server), `open_question`, `open_pr`, `prio_weight` en `factor` (zie
  *Prio-gewicht*), per milestone de gesloten issues (`closed`, zonder labels), en naast de repo's de
  wachtrij `waiting` van de laatste tick.
- **Prio-gewicht.** De regel van #445 (`internal/prioweight`). Elke open milestone met een rang
  (`Priority: N`) krijgt een factor: bij M zulke milestones is dat M min de plaats, vanaf 0,
  waarop zijn rang voor het eerst staat in de oplopend gesorteerde rangen; gelijke rangen delen
  een factor, een milestone zonder rang heeft factor 0. `factor` is de factor van de eigen
  milestone van het issue. `prio_weight` is die factor plus, voor elk open issue van dezelfde
  repo dat (direct of via een keten) op dit issue wacht, diens factor maal 2^(k-1), met k de
  langste afstand in stappen, maal het aandeel van dit issue in dat wachtende issue (#1153).
  Een wachtend issue deelt zijn waarde in gelijke delen over zijn blockers en geeft elk deel
  door langs de eigen blockers van die blocker: wacht #3 op #1 en #2, dan krijgt elk de helft
  van de waarde van #3 (twee blockers van factor 1 geven #1 en #2 samen 3, niet 4). Vastzittend
  werk, een issue met `blocked_external` of dat (via een keten) op zo'n issue wacht, geeft zijn
  waarde alleen aan zijn vastzittende blockers: de gewone blocker van vastzittend werk krijgt
  niets en het vastzittende werk krijgt alles (#3 wacht op gewone #1 en op `blocked_external`
  #2: #2 krijgt het hele aandeel, #1 niets). Een cyclus telt als één groep; de leden wachten op
  elkaar zonder te delen, en de groep zit vast zodra één lid vastzit. Het gewicht is een
  kommagetal op drie decimalen afgerond; de API geeft het exacte (afgeronde) getal; de graaf,
  de tick en de triage sorteren erop. Een blokkeerder in een andere repo telt niet mee. De tick leest `blocked_external` van
  de bordkaarten, de triage ook, `/api/priorities` van alle issues. De tick en de triage ordenen met hetzelfde gewicht (zie
  [`tick.md`](tick.md), *De rem*, en [`triage.md`](triage.md)). De graaf sorteert er zijn
  kolommen mee (zie *Sortering van de graaf*).
- **Vormentaal van de graaf.** De graaf tekent de status van een issue met dezelfde vormen als de
  balk, in een blokje van 14 bij 14 px vóór het nummer. De vulling is de toestand, en heeft in
  Milestones, Dependencies en Status dezelfde betekenis:

  | Toestand | Vlak | Cijfer | Te smal voor een cijfer |
  |---|---|---|---|
  | needs session | wit, dunne rand in `outline` | zwart, extra vet, iets groter | leeg wit vlak |
  | to do | grijs (`surface-container-high`) | op een licht label | grijs vlak |
  | active | strepen in de milestonekleur | op een licht label | strepen |
  | needs action | wit, dunne rand in `outline` | wit in een pil in de milestonekleur | stip in de milestonekleur |
  | done | volle milestonekleur | op een licht label | volle kleur |

  In het donkere thema is het witte vlak gebroken wit met een donker cijfer: daar is een mens aan
  zet. De pil en de stip gebruiken in beide thema's de lichte waarde van de milestonekleur, met
  20% zwart erdoor, zodat het witte cijfer 4,5:1 haalt (UI-05). Een blokkade zijn twee strepen (vectorlijnen die in elk blok glad blijven) over de vorm heen,
  op *to do*, *active*, *needs session* en een *needs action* met een blokkadelabel, en elke kant heeft één betekenis: `> ` links voor een
  blokkade door een issue (`blocked_issue`, lost vanzelf op), ` <` rechts voor een externe blokkade
  (`blocked_external`, lost niet vanzelf op), beide als een issue allebei heeft. Elke helft loopt
  vanuit de hoeken naar het midden en komt vlak naast het nummer samen; zonder nummer ontmoeten ze
  elkaar in het midden. Een externe blokkade met een wachtdatum (*dated*) toont daarbij een klokje
  links van het nummer. Dat klokje staat alleen waar het past: op een balk in Milestones in de breedste
  stand, in de Backlog en in de kolom buiten de milestone, en in Dependencies en Status (blokje van
  14 px) vervangt het de strepen. De kolom buiten de milestone wordt alleen breder als een getoonde
  blokkade van buiten zelf geblokkeerd is. Heeft een issue
  ook een blokkade door een issue, dan staan beide helften (`> <`) en geen klokje.
  *Needs action* krijgt het teken alleen bij een blokkadelabel naast `needs_action`; een open blocker
  alleen telt daar niet mee (zie *Toestand van een issue*), want die stap kan nu gezet worden. Een blokje links van de balk (een blokkade van buiten de milestone) houdt
  een rand in de kleur van zijn eigen milestone in plaats van de dunne rand. Een *to do*- of
  *active*-blokje dat bij de controller ligt, krijgt een rand van 2 px in `on-surface`; een blokje
  links van de balk houdt zijn eigen rand en draagt het merkteken dan nergens, ook niet in tooltip
  of oplichten. Een blokje met een
  teken is 20 px breder dan zijn nummer vraagt (49 px bij drie cijfers, 56 bij vier). Past de balk
  dat niet, dan geldt eerst de breedte van een open blok met nummer en pas daarna de huidige breedte
  (zonder extra ruimte, zonder klokje) en anders geen nummers. In de Backlog zijn alle blokjes altijd
  even breed: zodra er één geblokkeerd is, krijgen ze allemaal 20 px extra. Het nummer is nergens
  onderstreept en staat zonder `#`. De tooltip zegt in woorden wat de vorm toont: het nummer en de
  titel, de toestand, `controller` waar die rand staat, en waarop het issue wacht, gescheiden
  door ` · `, bijvoorbeeld `345 <titel> · to do · controller · waits on 401`. De
  legenda is één rij zonder koppen, in de volgorde van het statusbord: needs session, to do, active,
  needs action, done. Na een dun lijntje staan de blokkades apart, op een leeg vlak met een dunne
  grijze rand omdat een blokkade op elke toestand kan liggen: *blocked by issue* (`> `), *blocked
  external* (` <`) en *dated* (het klokje). Na een tweede lijntje staat als laatste *with controller*,
  de vorm van *to do* met de controller-rand, alleen als een issue in de geladen repo's bij de
  controller ligt; de tooltip zegt `The controller is working on this or will start it by itself`. De kleurstrook links is altijd effen in de kleur van de milestone.
  Een externe kaart (andere repo of buiten het filter) heeft geen statusblokje en een doorgetrokken
  grijze rand. Zie [architecture/server.md](architecture/server.md).
- **Oplichten vanuit de legenda.** Een klik op een vorm in de legenda dimt in Dependencies en
  Milestones, ook in een uitgeklapte Backlog, alle issues die niet passen; Status heeft geen legenda en dimt niets; er verdwijnt of verspringt niets, en de tellingen blijven gelijk. De regel
  staat in `matchesHighlight` (`web/src/lib/priorities/highlight.ts`): een toestand past op de
  toestand, ook bij een blokkade, *blocked by issue* past op elk issue dat de linkerhelft toont, ook met een externe
  blokkade ernaast, *blocked external* op elk issue dat de rechterhelft toont, ook met een datum,
  *dated* alleen op een externe blokkade met een wachtdatum, en *with controller* op een issue dat
  bij de controller ligt. Een losse klik op alle blokkades samen bestaat niet meer. Een
  *needs action* zonder blokkadelabel toont geen teken en licht dus bij geen van de drie op; met een blokkadelabel doet ze mee zoals elk geblokkeerd blokje. Er is één
  keuze tegelijk. Een andere vorm vervangt haar; dezelfde vorm of Escape zet haar uit. Een open
  filtermenu of een opgelichte keten in de graaf neemt Escape eerst. De keuze blijft staan bij het
  wisselen van weergave, ook via Status, en wordt niet bewaard: na herladen is ze weg. In de graaf blijft een lijn staan
  als beide issues oplichten, en gaat een aangewezen of vastgezette keten voor zolang hij oplicht. In
  *Milestones* telt een buitenblokkade op haar eigen toestand, en blijft `+N` staan zolang een van de
  ingeklapte issues past. Een gedimd issue komt terug onder de muis en bij toetsenbordfocus.
- **Twee grafen: Ready to go en Blocked external.** *Dependencies* toont twee grafen van de open
  issues in beeld (repo gekozen, milestone door het *Milestone filter*, zie hieronder). Een issue
  *zit vast* als het het label `blocked_external` draagt, of (direct of via een keten, ook over een
  repo-grens) wacht op een issue dat vastzit (`stuckKeys` in `web/src/lib/priorities/derive.ts`).
  `depsSplit` splitst de issues in beeld in *ready* (zit niet vast) en *stuck*. Vastzitten wordt
  berekend over alle issues in het antwoord van `/api/priorities`, ongeacht het filter: een issue
  blijft vastzitten als zijn blocker buiten het filter valt. De bovenste graaf heeft als eerste
  kolom *Ready to go*: elk open issue in beeld dat niet vastzit, ook losse issues zonder edge,
  samen met de verbonden kaarten; de volgende kolommen heten *Waits on N steps*. Daaronder staat het blok
  *Blocked external (n)* met de vastzittende issues: het is dicht bij elk laden (de knop heeft
  `aria-expanded`; de vouwstand wordt niet bewaard) en klapt uit tot een tweede graaf, waarvan de
  eerste kolom *Blocked external* heet. Zonder vastzittende issues is er geen blok. Beide
  grafen tonen de directe blockers van hun leden als grijze kaarten (andere repo, buiten het
  filter of in de andere graaf); die tellen niet mee in *n* en niet in het getal op de tab. Dat getal is het aantal issues in
  beide grafen samen, na het filter.
  Beperking: de server laadt alleen de gekozen repo's (#1200). Een repo die niet in het antwoord
  staat levert geen labels, dus een issue dat alleen op zo'n repo wacht zit niet vast. De
  kleurstrook volgt de milestone en is onafhankelijk van het filter (zie *Milestone filter*).
  Het prio-gewicht telt in Go alleen blockers van dezelfde repo (zie *Prio-gewicht*): een kaart
  kan in een zeldzaam geval het gewicht tonen van een dependent die via een andere repo vastzit.
- **Milestone filter.** In de werkbalk van *Dependencies* staan, van links naar rechts, *Repos*,
  *Milestone filter* en *Sort*. Het *Milestone filter* is hetzelfde filter als op *Status*: één
  keuze voor beide weergaven, opgeslagen in `localStorage` onder `lighthouse.priorities`, veld
  `hiddenMilestones` (de uitgezette milestones, niet het oude `milestones`). Een gesloten
  milestone telt als *Backlog*, zoals op *Status*. De kleur van een milestone hangt af van de
  milestones van de repo's in beeld en niet van het filter: smal filteren verandert geen kleur.
- **Bergop / bergaf.** Een actief issue is bergop als de fase van zijn run een van
  `brainstorming`, `start-issue`, `spec-review`, `writing-plans` of `plan-review` is: het
  denkwerk vóór de uitvoering. Elke andere fase, of een issue dat alleen op het bord actief is,
  is bergaf.
- **Wachtenden.** Per issue het aantal open issues dat er (direct of via ketens) op wacht. De
  leden van een cyclus vormen samen één component en krijgen de diepte van dat component, in
  één kolom; zo blijft de graaf eindig. De sortering van de graaf gebruikt daarnaast het
  *gewicht* (zie *Sortering van de graaf*).
- **Sortering van de graaf.** In de weergave *Dependencies* staat een schakelaar *Sort* met drie
  standen, binnen elke kolom, ook in *Ready to go* over losse en verbonden kaarten samen: *Prio-weight* (standaard): prio-gewicht aflopend, dan de eigen
  factor aflopend, dan de volgorde van dagre; *Weight*: gewicht aflopend, dan de volgorde van
  dagre; *Fewest crossings*: de volgorde van dagre (y-positie, dan nummer), zoals voor #445.
  Gelijke sleutels blijven deterministisch (dagre, dan nummer). Het *gewicht* is de som, over
  alle issues die direct of via andere issues op dit issue wachten, van 2^(k-1), met k de
  langste afstand in stappen; elk wachtend issue telt één keer en een cyclus is één groep. Het
  gewicht rekent `derive.ts` zelf uit over de hele graaf, externe knopen en andere repo's
  inbegrepen. Het prio-gewicht en de factor rekent de graaf niet na: ze komen uit
  `/api/priorities` (#509, zie *Prio-gewicht*); een externe knoop zonder die velden krijgt 0.
  De keuze staat in `localStorage` onder `lighthouse.priorities`, veld `depsOrder`; een
  ontbrekende of vreemde waarde, of een blokkerende `localStorage`, valt terug op *Prio-weight*.
  Elke kaart toont één pil met het getal van de gekozen sortering: bij *Prio-weight* het
  prio-gewicht als afgerond heel getal (`Math.round`; de sortering gebruikt het exacte gewicht),
  bij *Weight* het gewicht (beide alleen als het getal na afronden groter is dan 0, dus geen pil bij een prio-gewicht onder 0,5), bij *Fewest
  crossings* het aantal wachtenden vanaf 2. Het sorteergetal vervangt de pil met het aantal
  wachtenden; er staat nooit meer dan één pil op een kaart. De tooltip toont in elke stand
  `N wait · weight W · factor F · prio-weight P`. Wisselen van *Sort* wisselt het getal zonder
  herladen.
- **Shaping.** Een milestone is in shaping als hij geen open issues heeft en geen issues die als
  `completed` zijn gesloten (`isShaping`: nul issues), of als een regel van de
  milestonebeschrijving (zonder hoofdletters en omringende spaties) `Status: shaping` is. Een
  milestone met nul issues en een lege beschrijving is dus ook shaping. Alleen lege milestones
  (`empty`) sorteren onderaan; een shaping-milestone mét issues sorteert gewoon mee.

## Palet en controle

Het kleurpalet van de milestones is **niet gevalideerd** met de dataviz-validator. De
gebruikersinterface is **niet visueel gecontroleerd in een browser**: alleen de unit- en
componenttests en de build zijn gedraaid. Er is geen e2e-test: `web/e2e/fake-github.ts` kent de REST-routes
van `Planning` (milestones, dependencies) nog niet en is zonder wijziging van de bestaande tests niet uit te breiden.

## Bekende beperkingen

- GitLab-groepsmilestones worden niet opgesomd (alleen projectmilestones). Zulke issues
  verdwijnen uit Milestones, ook uit de rij Backlog.
- GitLab leest de gesloten issues van een milestone op milestonetitel (`/issues?state=closed&milestone=<titel>`).
- Lange pijlen in de graaf delen één baan per overgeslagen kolom.
- De kaartvorm van de graaf (kleurstrook links en een statusblokje van 14 bij 14 px vóór het nummer) is alleen met jsdom getest, niet in een browser bekeken.
- Het palet is niet gevalideerd met de dataviz-validator.
- De gebruikersinterface is niet visueel in een browser gecontroleerd.
- De e2e-test is overgeslagen: `fake-github.ts` kent de REST-routes van `Planning` nog niet.
