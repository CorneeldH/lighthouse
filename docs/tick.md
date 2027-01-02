# Tick

`lighthouse tick` is de dispatcher-tick: een eigen proces dat een timer of cron periodiek start.
Het is een korte run, geen daemon. Wie issues vooraf routeert en naar `Controller` zet, leest
[triage.md](triage.md). Het ontwerp staat in
[architecture/dispatcher.md](architecture/dispatcher.md).

## Wat tick doet

1. **Slot.** Neemt `${XDG_RUNTIME_DIR}/lighthouse/tick.lock`. Staat het slot nog vast, dan schrijft
   tick `lighthouse: previous tick still running` naar stderr en eindigt met exitcode 0. Zonder
   `XDG_RUNTIME_DIR` stopt tick met `tick: XDG_RUNTIME_DIR is not set: cannot take tick.lock`; bij een
   relatief pad met `tick: XDG_RUNTIME_DIR is not an absolute path: cannot take tick.lock`.
2. **Token.** Het token komt per repo uit `GH_TOKEN` of `GITHUB_TOKEN` (github) of uit
   `GITLAB_TOKEN` (gitlab), of uit de variabele die `[forge] token_env` van die repo noemt. Een repo
   zonder token krijgt een skip-regel, net als een repo waarvan de forge om een andere reden niet opent.
   Tick stopt alleen als geen enkele repo een forge krijgt, en dan met de eerste tokenfout, bijvoorbeeld
   `tick: no GitHub token: set GH_TOKEN or GITHUB_TOKEN`, de variabele die `[forge] token_env` van die
   repo noemt, of `GITLAB_TOKEN`. `--forge-url` en `LIGHTHOUSE_FORGE_URL`
   gelden alleen voor GitHub-repo's. Het token heeft de scopes `repo` en
   `project` nodig: lighthouse leest en schrijft er comments, reacties en het board mee. Om een
   groene eigen PR of een automatische PR (regel 7, `merge-auto`) te mergen heeft het token ook *Contents: write* nodig. Gebruik een
   classic token, of een fine-grained token dat elke repo dekt waarvan issues op het board staan:
   een issue of PR in een andere repo dan die van de run, die het token niet mag lezen (403 of 404, geen
   rate limit), blijft stil leeg. Een fout bij een item van de eigen repo, een rate limit of een
   fout van `IssueItem` slaat de hele repo over. De
   login van het token zelf heeft push-toegang tot de repo nodig (anders is de collaborator-permissie
   niet te lezen) en een rol in `[dispatch] answer_permissions`: zonder die rol vallen ook de eigen
   🤖-comments van lighthouse weg, zoals Gestart en Hervat.
3. **Configuratie.** Leest `[dispatch]` uit `host.toml` (`$LIGHTHOUSE_HOST_TOML`, anders
   `~/.config/lighthouse/host.toml`). Een ongeldige waarde stopt tick met een fout die de sleutel noemt. Een
   onbekende sleutel onder `[dispatch]` (een typfout als `max_runtme`) stopt tick ook, met een fout die
   de sleutel noemt; sleutels buiten `[dispatch]` blijven genegeerd. Ontbreekt `host.toml`, dan gelden de
   standaardwaarden en zijn er geen repos: tick schrijft dan `lighthouse: no repos in [dispatch] of <pad>`
   (zonder pad: `lighthouse: no host.toml: no repos to check`) naar stderr en eindigt met exitcode 0.
4. **Database.** Opent de SQLite-database naast `serve`
   (`${XDG_STATE_HOME:-~/.local/state}/lighthouse/lighthouse.db`, of `--db <pad>`). Daar staat de
   runstaat: claim, pogingen en vrijgeven. Ook de telemetrie staat daar (trajecten, sessies, inzet,
   verbruik en bevindingen, zie [install.md](install.md#telemetry-data-model)).
5. **Controle per repo.** Leest het `lighthouse.toml` van elke repo in `[dispatch] repos`. Voldoet
   een repo niet, dan slaat tick hem luid over met `lighthouse: skip <pad>: <redenen>` op stderr en
   gaat door met de rest.
6. **Precheck.** Per bedienbare repo leest tick het board, de open runs en de runhistorie, en rekent
   daaruit een vingerafdruk: per item in Controller of On hold, of met een open run, of op To do met een eigen Geparkeerd, de Status, Priority en de `updatedAt`
   van item en issue, de voorgangers van een On hold-item, de voorgangers van een geparkeerd item (To do met een eigen Geparkeerd, of Controller met het label `blocked_issue`), de PR's van een item met een open run, en
   de open runs zelf met de stand van hun forge-sessie (`working`, `waiting` of `done`; een sessie die
   tick niet kan lezen telt als niet meetbaar), de resume-markers met `controller: true` waarvan de
   laatste run van de sessie in deze repo staat, het einde van de pauze (zie *De rem*), en in
   labelmodus elk gesloten issue dat nog een statuslabel draagt. De markers
   leest tick één keer per tick voor alle repo's; een onleesbare markermap stopt de tick, want dan
   kan noch de rem noch de afloop (regel 5) kijken. Per open run met een werkplek meet tick ook de
   afloop: de laatste gebeurtenis in het transcript (subagents meegeteld, per draad), of de sessie
   nog een eerste commando mist (`Unknown command:`) of nooit een assistent-beurt had, en de laatste
   permissie-prompt (`permission.json`, door de hook `permission-check` geschreven: tool, pad en
   draad, en of het pad van een bestandstool niet bestond (`missing`; bij `Write` telt de map) met de
   worktree van de sessie (`worktree`)) en de laatste
   mislukte post (`post-failed.json`, zie regel 14a). Bij het
   Software-profiel haalt de werkplek het transcript uit de devcontainer, zodat ook daar een
   onbekend commando binnen één tick `start_failed` wordt (#237). Is er (nog) geen transcript, dan
   is de run niet meetbaar: geen fout, en de afloop valt terug op de forge-stand.
   Een run die tick niet kan meten (stand of afloop) schrijft
   `lighthouse: measure <repo>: run <id>: <fout>` naar stderr; de andere runs worden wel gemeten. Een
   sessie die de tick zonder sleutel aantreft (een onzekere start) zoekt `workplace.AdoptSessions`
   op; mislukt dat zoeken, dan schrijft tick `lighthouse: measure <repo>: <fout>` naar stderr en meet
   de rest toch. Vindt het haar niet, dan is dat aan decide (regel 15). Een nieuwe comment telt mee
   via de `updatedAt` van het issue; een sessie die klaar is via haar stand. Tick slaat de volledige gather
   alleen over als de vingerafdruk gelijk is aan de vorige, de vorige volledige gather jonger is dan
   30 minuten, en er sinds die gather geen tijdgrens viel. Tijdgrenzen zijn per open run
   `started_at + max_runtime` en `started_at + max_wait`, `max_wait` na zijn laatste activiteit en na
   zijn permissie-prompt, per marker zijn `reset_at`, en het begin van het `night`-venster.
   Activiteit en prompts staan niet in de vingerafdruk: ze veranderen elke tick, en deze grenzen laten
   tick kijken als hun `max_wait` verloopt.
   Vingerafdruk en tijd van de laatste volledige gather staan in de tabel `tick_state` van de database.
   Na apply schrijft tick per repo waarvan de precheck slaagde ook de stand van zijn runs in `tick_state`
   (soort `run`, sleutel het issuenummer, of `scheduled:<naam>` voor een geplande run), elke tick, ook als de gather niet aan de beurt is. Een
   run die apply in deze tick start of afsluit, staat er dus na deze tick al in of al niet meer in. Per
   open run en per geparkeerde run (met een marker die hem nog hervat) de titel van het issue van
   het board, `open` of `parked`, het commando, de fase (afgeleid uit het commando, bijvoorbeeld `sdd` of `spec-review`), voor een
   subagent-driven-development-run de huidige taak, het aantal taken en de stap (`build`, `review` of
   `final-review`, gelezen uit het plan en het ledger `progress.md` in de werkmap van de run; leeg als
   die niet te lezen zijn), de trigger, het profiel, de workspace, `started_at`,
   de forge-stand die de precheck mat (`working`, `waiting` of `done`; leeg als tick hem niet kon
   meten, voor een run die deze tick startte en voor een geparkeerde run) en de
   tijd van de tick. Een issue met een open én een geparkeerde run staat er één keer, als `open`.
   Mislukt de precheck, dan blijven de rijen van de vorige tick staan. `serve` leest ze voor
   `GET /api/runs` en de blokken *Running runs*, *Parked runs*, *Queue* en *Night*, zonder de forge (zie [install.md](install.md)).
7. **Gather.** Is de repo aan de beurt, dan leest tick de comments van elk item en bouwt de snapshot:
   de items in Controller, de geparkeerde items (op Controller, of als legacy op To do; zie *Blokkades*) en de legacy-items op On hold, plus elk item met een open run in een andere status, met hun velden, voorgangers en PR's (de PR's die het issue sluiten
   plus de PR's op de branch van de laatste run van het issue, ook als die run al dicht is, met hun
   checks; een nacontrole-run telt daarvoor niet mee, zie *De werkplek van de nacontrole*), hun comments en de open runs. Van een mergeklare PR bij een open run leest tick ook de
   PR-comments, voor de roborev-stand (`""`, `processed` of `open`). Zo blijft een gemergde PR die het issue niet sluit zichtbaar.
   Een item met een open run buiten Controller en On hold doet mee om die run af te sluiten:
   `lighthouse-close-issue` zet het item op Done voordat tick de closecheck-run ziet eindigen. Voor
   zo'n item start of hervat tick niets, en hij zet het niet terug naar Controller. Alleen comments van vertrouwde auteurs komen erin: hun rol op de repo (`role_name` van de
   collaborator-permissie) staat in `[dispatch] answer_permissions`. Een 🤖-comment van een andere
   auteur valt weg met een regel op stderr. Een 🚀 telt alleen als de login van het token hem zette;
   die login vraagt tick hoogstens één keer per tick op, en niet als geen repo aan de beurt is. Na de
   comments leest tick de runhistorie (zie *De volgorde van een start*) en de skills in
   `.claude/skills/` van de main checkout. Na de gather schrijft tick
   `lighthouse: gathered <repo>: <n> items (<reden>)` naar stderr; de reden is `first`, `changed`,
   `stale` of `boundary`. Het board, de PR's van een branch en de blokkades leest tick bij GitHub
   via REST met conditionele requests (`ETag`): een ongewijzigde pagina komt als `304` terug en telt
   niet mee voor de rate limit. Ook het opzoeken van één issue op het board
   (`IssueItem`, voor een open run waarvan het item gearchiveerd of van het board gehaald is) gaat via
   REST: de tick roept bij GitHub geen GraphQL aan, dus een uitgeputte GraphQL-limiet stopt hem niet.
   `IssueItem` vindt een gearchiveerd item via een tabel van item-id's in de cache, die elke
   volledige lijstlezing van het board bijwerkt. Elke lijst leest tick via de `Link`-header tot het einde: een lange lijst voorgangers
   of sluitende PR's wordt niet afgekapt.
   De reads van de gather, bij GitHub, per soort:
   - Het board: de `projectsV2`-pagina's, eenmaal per tick en gedeeld door alle items.
   - Per board-item: `dependencies/blocked_by` alleen bij een open issue met `total_blocked_by > 0`.
     Een gesloten issue start of hervat geen run, dus zijn blokkades leest tick niet.
   - Per PR: `pulls/<n>` plus de checks, hoogstens één keer per (repo, PR, head-sha) per tick en per GitHub-client (één per repo). Het
     geheugen leeft alleen in de GitHub-client van een tick; `serve`, de workflow-pusher en
     `postartefact` lezen steeds opnieuw. Een mislukte read wordt niet onthouden.
   - Per run-branch: één `pulls?head=`.
   - De comments, de reacties, de `user` en de collaborator-permissie zoals hierboven beschreven.

   Een `304` kost nog steeds een round trip: minder requests verkort de tick, de cache doet dat niet.
   Een 403 of 404 op een extra aanroep (voorgangers, checks of mergebaarheid van een PR) negeert tick
   alleen bij een item van een andere repo dan die van de run, en nooit bij een 403 van een rate
   limit. Elke andere fout van GitHub slaat de repo luid over met `lighthouse: skip <pad>: <fout>` en
   bewaart niets, zodat de volgende tick opnieuw kijkt.

   **Tijdelijke fouten.** Een read (GET) die 502, 503 of 504 geeft, is een storing bij GitHub die
   vanzelf overgaat. De forge-client doet dan één nieuwe poging na 2 seconden. Mislukt die ook, dan
   slaat tick alleen die repo over met de gewone `lighthouse: skip <pad>: <fout>`-regel, gaat door met
   de rest en eindigt met exitcode 0: de volgende tick leest de repo opnieuw. Een schrijfactie (POST,
   PATCH, DELETE) wordt nooit opnieuw geprobeerd. Elke andere fout (een 4xx, een 500, een netwerkfout,
   een fout in de eigen code of in de config van een repo) blijft een skip met exitcode 1.

8. **Decide.** Eén keer per tick, over alle gegatherde repo's samen, beslist tick wat er moet
   gebeuren: een run sluiten, een issue teruggeven, een 🚀 herstellen, een issue parkeren of
   terugzetten (zie *Blokkades*), en per issue hoogstens één start of hervatting. Decide is puur: het
   leest alleen de snapshots, de runhistorie, de standen, de metingen, de markers en de klok. De
   regels staan in [architecture/dispatcher.md](architecture/dispatcher.md); de afloop van een open run staat in *Afloop* hieronder.
9. **Apply.** Tick voert de acties in volgorde uit. Een mislukte actie houdt de rest niet tegen. Een
   uitgestelde start (buiten het `night`-venster, of een bezette werkplek)
   schrijft `lighthouse: deferred <repo>#<n>: <reden>` naar stderr. Een repo met een mislukte actie
   krijgt `lighthouse: apply <repo>: <fouten>`, en tick eindigt dan met exitcode 1. Wat apply
   onderweg meldt (een claim die een ander proces al had, een onzekere launch) staat ook op stderr,
   met `lighthouse: ` ervoor. In labelmodus haalt apply het statuslabel weg van een gesloten issue
   dat er nog een draagt (`status_cleanup`); lukt dat niet, dan meldt tick
   `lighthouse: <repo>#<n>: status label not removed: <fout>`, eindigt niet met 1, en bewaart geen
   vingerafdruk, zodat de volgende tick het opnieuw plant; blijft de opruiming mislukken, dan is de
   repo elke tick aan de beurt. Na een eigen merge haalt apply het label alleen weg als de PR het
   issue sluit; na een `Refs #N`-merge blijft het open issue op Controller voor zijn close-issue-run.
   Alleen het venster van gesloten issues telt: een issue dat meer dan 14 dagen voor het aanzetten
   van labelmodus sloot, houdt zijn statuslabel.
10. **Opruimen.** Na apply ruimt tick de forge-workspaces op van issues die niet meer op `Controller`
    of `On hold` staan en niet als geparkeerd op `To do` (zie *Blokkades*), zonder open run, zonder levende vreemde sessie, schoon en gepusht. Dat gebeurt
    elke tick, ook voor een repo die niet *due* was, maar alleen voor een repo waarvan de precheck
    slaagde. De werkplek van een geplande run zonder open run erop gaat geforceerd weg (zie *Geplande
    runs*). Een verwijderde workspace geeft `lighthouse: removed workspace <id> of <repo>#<n>`, of
    `… of <repo> scheduled:<naam>` voor een geplande run. Een
    workspace die moet blijven, geeft geen regel: hij staat onder *Leftover workspaces*. Een fout
    (een `Remove` die geen 409 is, een record dat niet weg te schrijven is) geeft
    `lighthouse: cleanup <repo>: <fouten>`, en tick eindigt met exitcode 1. De regels staan in
    [workplace.md](workplace.md), *Opruimen* en *Wie roept dit aan*.

**De merge.** Regel 7 voert apply uit als een squash-merge (`merge_method: squash`) met de gemeten
head-SHA, zonder commit-titel en zonder branch-opruiming. Gaat de merge door, dan volgt de 🤖 Klaar met
`note_merged`. Drie soorten fout:

- 409 of "Base branch was modified": de head verschoof. Apply schrijft een `deferred`-regel en doet niets;
  de volgende tick meet opnieuw.
- Een weigering van GitHub (een verplichte review, een branch-bescherming): apply noteert de fout met de
  head-SHA op de open run (`MergeSHA`, `MergeError`). De volgende tick kiest fix-pr (regel 13, oorzaak
  *merge mislukt*), en is de sleutel gebruikt, dan gaat het issue terug.
- Een andere fout (netwerk, 5xx): een mislukte actie, dus exitcode 1.

**De workflow-push.** Raakt een branch `.github/workflows/`, dan pusht een run niet: GitHub weigert dat
met het token van tick, en een run krijgt nooit een token met `workflow`-scope
(`workflow-push-gate` blokkeert zo'n `git push` in een controller-run). Alleen de eigen wijziging van de
branch telt: commits die al op `origin/<default>` staan niet, en een pad uit de netto diff alleen als
`HEAD` er ook verschilt van de merge-base met `origin/<default>` (de main die de branch het laatst
binnenhaalde). Een merge van main die alleen de workflows van main
binnenbrengt (de update-merge van fix-pr) pusht de run dus zelf; een eigen workflow-wijziging naast die
merge, of een conflict dat anders dan main is opgelost, telt wel. De run draait roborev over de
ongepushte range en post een 🤖 Handoff met `next: push-workflows` (en, zolang er nog geen PR is,
`after: /lighthouse-write-pr <nr>` en de `roborev:`-regel van `lighthouse roborev-gate body-line
--push`). `Judge` kent `push-workflows` als eigen verdict; het staat niet in de lijst van
slash-commando's.

- **De route.** Decide maakt van die handoff een `push`-actie onder dezelfde voorwaarden als een gewone
  handoff-start: de trigger is nog niet gebruikt, geen actieve blokkade en de rem is open (zie hieronder).
  Daarbovenop moet `[dispatch.workflow_push]` bestaan, de run die de handoff schreef op deze host
  gedraaid hebben en de `after` door `Judge` komen. Anders post tick een 🤖 Teruggegeven met
  *workflow-pusher staat uit: [dispatch.workflow_push] ontbreekt in host.toml* of *de run die deze
  handoff schreef draaide op een andere host dan de pusher*, of een handoff zonder geldige `after` met
  *handoff onleesbaar*: nooit een stille skip.
- **De start.** Apply claimt een rij in `runs` (command `push-workflows`, zonder sessie, zonder
  werkplek, met de trigger-sleutel van de handoff), zet 🚀 op de handoff en start
  `lighthouse push-workflows` losgekoppeld met `setsid`, met een opgeschoonde omgeving: `PATH`, `HOME`,
  `XDG_RUNTIME_DIR` en het forge-token (als `GH_TOKEN`, om te lezen en te posten), en het pad naar
  database, pauzevlag, kloon, state-map en `host.toml` als vlag. Het workflow-token staat nooit in de
  omgeving van tick, van een run of van een reviewer; alleen het ene `git push` krijgt het, als
  `http.extraHeader` in de omgeving van dat commando, nooit in argv. De stdout en stderr van de pusher
  gaan naar `/dev/null`: de uitkomst staat in zijn comment en op zijn rij, niet in een logbestand.
  Alleen tick start een pusher; `lighthouse run` doet dat niet (zie *`lighthouse run`*).
- **De vloer.** In deze volgorde, en de eerste rode stap stopt alles: de worktree is die van de run die de
  handoff schreef en staat op `branch` (nooit de default branch), schoon, een fast-forward van
  `origin/<branch>`, alleen commits van deze branch, en een roborev-record dat precies de gepushte SHA
  dekt; dan de rem niet op pauze; dan de policy op de workflow-diff (actions op een SHA van 40 hex,
  een expliciet `permissions`-blok, geen `pull_request_target` of `workflow_run`) en `actionlint` en
  `zizmor`, gemeten tegen de merge-base zodat een bestaande bevinding niet elke wijziging blokkeert.
  De pusher werkt in een eigen bare kloon (`<state>/push/<owner>/<name>.git`) onder een `flock`
  en leest de worktree van de run alleen met `rev-parse` en `status`, met een eigen git-dir. Ontbreekt
  `bwrap`, `actionlint` of `zizmor` op `PATH`, dan is de stap rood met `COULD NOT CHECK`, nooit groen.
  **Al gepusht.** Bevat `origin/<branch>` de SHA al, ook onder een merge die iemand met de hand
  pushte, dan is de fast-forward groen en vervalt de roborev-eis: er valt niets te pushen. Na de
  rem stopt de vloer daar. Policy, lint, review en `git push` vallen weg, en de pusher sluit zoals na
  een eigen push (de handoff of de push-notitie van *De uitkomst*). De rij noteert de SHA, zodat
  de merge door de pusher hem kent. Voor elke SHA die de pusher zelf pusht, draaien vloer, policy,
  `actionlint` en `zizmor` altijd.
- **De review.** Workflows die alleen `schedule` hebben, of `push` op precies de default branch, zijn
  post-merge en gaan na de vloer zonder review. Al het andere is pre-merge (ook `workflow_dispatch` en
  `workflow_call`) en gaat eerst langs de reviewers van `[dispatch.workflow_push]`. Met `review =
  "shadow"` (de standaard) draaien ze en staat hun oordeel in de Vraag, maar beslissen ze niet: ook bij
  unaniem `approve` komt de Vraag. Met `"enforce"` pusht de pusher alleen als elke reviewer `approve` geeft;
  een `reject`, ongeldige JSON, een time-out of een exit ≠ 0 telt als `reject`. Minder dan twee
  reviewers met een eigen onderwerp keurt nooit goed. Wie beslist, stelt `[decisions]` in `lighthouse.toml` in
  (zie *Beslispunten*); `review = "enforce"` is dan alleen nog de standaard van `workflow-push`.
- **De intent-toets (#551).** Vóór de security-review kijkt de pusher of een pre-merge wijziging
  zonder toestemming in de klasse *intent* valt. Dat geldt als elke toegevoegde of gewijzigde
  workflow (een verwijderde telt niet) aan vijf eisen voldoet, met de geparste workflow op de
  merge-base en op de SHA, beide in de eigen kloon:
  1. het bestand bestond al op de merge-base: een nieuwe workflow valt erbuiten;
  2. geen nieuw event onder `on:` (een filter als `paths`, `branches`, `tags` of `types` mag
     veranderen), en een workflow die alleen post-merge draaide, wordt niet pre-merge;
  3. geen nieuwe action: elke `uses:` (stap en job, met ref) stond er al; een andere pin is ook nieuw;
  4. geen ruimere permission: per scope, top-level en per job, is het effectieve niveau niet hoger
     (`none` < `read` < `write`; `write-all` is `write`, `read-all` is `read`; een job zonder
     `permissions` erft de top-level, en een ontbrekende top-level telt als de ruimste);
  5. geen nieuw secret (`secrets.<naam>`, `secrets: inherit`, `github.token`/`GITHUB_TOKEN`), geen
     nieuwe `runs-on`, geen nieuwe `environment:` en geen nieuwe of gewijzigde `container:` of
     service: die tellen als geheel (image, `options`, `volumes`, `ports`, `credentials`). Komt een
     runner, environment of container uit een expressie, dan telt een wijziging van de matrix of de
     inputs als een nieuwe waarde.

  Een workflow die niet parset, valt erbuiten. Nieuwe `run:`-stappen, `env:`, `with:` en jobs uit
  bestaande bouwstenen vallen erbinnen. Daar zijn de intent-reviewer en `zizmor` de wacht.

  Met `[dispatch.workflow_push.intent]` in `host.toml` draait in die klasse één intent-reviewer, in
  dezelfde `bwrap`, met dezelfde scrub, guard en hetzelfde budget als de andere reviewers. Hij
  krijgt de workflow-diff, de titel en de body van het issue, en elk bestand onder `paths.specs` en
  `paths.plans` van `lighthouse.toml` dat de branch toevoegt of wijzigt, gelezen op de SHA. Elk stuk
  is afgekapt op 30 000 tekens en staat tussen eigen markeringen als onbetrouwbare data. Hij keurt
  alleen goed als elke regel van de diff aantoonbaar volgt uit issue, spec of plan; bij twijfel
  wijst hij af. Ongeldige JSON, een time-out of een exit ≠ 0 telt als `reject`. Het besluit:

  | Klasse | Intent | Wat volgt |
  |---|---|---|
  | intent | `approve` | geen security-review; de pusher pusht, in `shadow` en in `enforce` |
  | intent | `reject` | een Vraag met het oordeel van de intent-reviewer (onderwerp `intent`) |
  | intent | geen `[dispatch.workflow_push.intent]`, of issue, spec- of planmap niet leesbaar | de gewone weg van de security-review, alsof de klasse er niet was |
  | geen intent | — | de gewone weg; de intent-reviewer draait niet |

  Vloer, policy, `actionlint` en `zizmor` draaien ook in de klasse *intent*; de toets vervangt alleen
  de security-review. Een wijziging die nieuwe rechten geeft, gaat nooit zonder security-review naar
  origin. Spec en plan op de branch zijn door dezelfde run geschreven; de issue-body is het enige
  anker van buiten de run. Dat is hygiëne tegen ongelukken, geen vertrouwensgrens: de grens blijft
  dat GitHub een push van `.github/workflows/` zonder `workflow`-scope weigert.
- **De uitkomst.** Op de bouwroute (nog geen PR) post de pusher een 🤖 Handoff zonder sessie met
  `next: <after>`, de `lane` van de push-handoff (als die er een had), `range: <oud>..<nieuw>` en
  `workflows: <bestanden>`, en de rij sluit als `handoff`:
  de keten gaat verder met `/lighthouse-write-pr`. Op de fix-pr-route (de PR bestaat) post hij een
  🤖-comment met `branch`, `range` en `workflows`, en de rij blijft open als eigenaar van de PR (zie
  *Afloop van een push-rij*). Rood is een 🤖 Vraag als een antwoord `push` er iets mee kan, en de rij
  sluit als `question`. Anders is rood een 🤖 Teruggegeven, en de rij sluit als `returned`.
- **De Vraag.** Alleen voor een rode stap met een SHA: de review (shadow of een `reject`), het token of de
  push zelf, en elke rode stap van een run met toestemming. De kop is `🤖 Vraag · push-workflows`, met de
  velden `sha` (de SHA waarvoor een antwoord toestemming geeft), `worktree`, `branch`, `after`, `lane`
  (als de push-handoff er een had) en `step`, en geen sessie-voet. Daaronder eerst de vraag (wat een
  antwoord `push` doet) en de sluitregel, zodat de lijst open vragen van de controller alleen die vraag
  toont. Na de sluitregel staan de rode stap met zijn reden, bij een Vraag van de review wat er in
  `[dispatch.workflow_push]` ontbreekt, het oordeel per reviewer, de workflow-diff
  in een codeblok (een hek langer dan elke reeks backticks in de diff) en onder *Zelf pushen*
  `cd <worktree> && git push -u origin HEAD`. Is de diff te lang voor een comment (65535 tekens), dan
  staat de volledige diff als bijlage in `<state>/push/<owner>/<name>/<sha>-<run>.diff` (mode `0600`),
  niet in de worktree: die is van de run. Een Vraag adviseert nooit een token-scope te verruimen;
  weigert GitHub het token, dan zegt de Vraag alleen dat de forge het token voor deze wijziging weigerde.
  Wat ontbreekt, staat vóór de diff, zodat een afgekapte diff het niet wegneemt. Zonder reviewers
  zegt een regel (`question_push_no_reviewers`) dat er geen zijn en hoe je ze instelt:
  `[[dispatch.workflow_push.reviewers]]` en `review = "enforce"` in `host.toml`. Zonder
  `[dispatch.workflow_push.intent]` noemt een tweede regel (`question_push_no_intent`) die tabel.
  `lighthouse level` meldt hetzelfde op één regel, als de standaard-`host.toml` de huidige repo in
  `[dispatch] repos` heeft (vergeleken op `[forge] repo`, dus ook vanuit een worktree) en
  `[dispatch.workflow_push]` reviewers of intent mist. Dat is een melding, geen fout. Wat een antwoord van de mens
  doet (`yes`, of `no <reden>` als Herstel) staat onder *Beslispunten*.
- **De Teruggegeven.** Een rode stap vóór de vloer een SHA las (trigger, config, route, de vloer, policy,
  lint) is geen vraag: een antwoord `push` kan er niets mee. De pusher post dan een 🤖 Teruggegeven
  zonder sessie, met `reason: workflow-pusher rood: <stap>` en de velden `worktree`, `branch`, `after`,
  `lane` en `step`. De tekst heeft de rode stap met zijn reden, de workflow-diff ingeklapt
  (`<details>`), wat je kunt doen en onder *Zelf pushen* het push-commando. De volgende tick geeft het
  issue terug zoals elke Teruggegeven: label `needs_action` en To do (`finishReturn`).
- **De Herstel.** Een rode `policy`, `lint` of `roborev` (niet `COULD NOT CHECK:`; een
  `RuleParse`-overtreding telt mee) is te repareren door de run zelf. Bij `roborev` zegt de
  hervattingsprompt de review V2b opnieuw te draaien met `lighthouse roborev-gate gate --push`: dat
  herstelt geen commit maar het record. De pusher post dan een 🤖 Herstel zonder sessie, met `step` en de
  velden van de Teruggegeven, en de rij sluit als `handoff`: het werk gaat door, het issue wordt niet
  teruggegeven. Alleen een Herstel van de token-login telt. De regel `repair` in `next` hervat de run
  die de handoff schreef (trigger `repair`, sleutel `repair:<comment-id>`, bij de claim `answer`) met
  een prompt die de stap, de reden en de URL van de Herstel noemt. De volgorde van `next` is
  `retry, investigate, finishReturn, finishInvestigated, usageResume, parkMarkerGone, pushedByHand,
  answer, permissionResume, repairResume, closeCheck, dependabotStart, newIssue, handoff, idle` (zie *Het onderzoek van een Teruggegeven*). Het To do-blok van `rules()` (`resumeDecide`, daarna `unparkToDo`) staat buiten die lijst (zie *Beslispunten*). Het plafond is
  twee rondes: de derde aaneengesloten Herstel geeft het issue terug met een Teruggegeven
  (`reason_pusher_red_ceiling`). De telling begint opnieuw bij een groene doorgang (een push of een
  Vraag) en bij elke Teruggegeven van de token-login, ook een die voor een geweigerde start is
  gepost. Vindt tick geen run of geen sessie voor de handoff, dan geeft hij het issue meteen terug.
- **Het antwoord op een pusher-Vraag is toestemming, in gewone taal.** Voor precies de `sha` uit de laatste
  Vraag van de pusher. Per antwoord loopt de stroom zo: (1) exact `push`, of het beslisantwoord `yes`
  (ook `ja`), start de pusher meteen, zonder classifier. (2) Elk ander antwoord gaat eerst langs git (zie
  *Afloop van een push-rij*): bevat origin de SHA, dan gaat de keten verder, ongeacht de tekst. (3) Staat
  de SHA niet op origin, dan leest tick eerst het beslisantwoord aan zijn woorden: `no <reden>` (ook
  `nee <reden>`) wordt zonder classifier een 🤖 Besluit `no` en een 🤖 Herstel; een kale `no` zonder reden
  geeft geen Herstel (de run heeft dan niets om te herstellen) maar één 🤖-reactie, en de Vraag blijft
  open. (4) Elk ander antwoord leest een classifier: `permit`, `pushed` of `other`. Bij `permit` start tick de pusher opnieuw met
  `--permit <sha>`, ook voor een Vraag zonder `after:`; hij draait de vloer opnieuw, en alleen als de SHA
  niet verschoof gaat hij zonder review door, zoals bij een geslaagde push. Bij `pushed`, `other`, een
  falende classifier of een time-out post tick één 🤖-reactie die zegt wat wel werkt en start niets: de
  reactie is de nieuwe open Vraag voor een volgend antwoord, en het issue gaat niet terug. Een Vraag
  waarna de worktree verschoof, geeft geen toestemming: de pusher geeft dan dezelfde Vraag opnieuw.
  De classifier is één `claude -p` zonder tools (`--tools ""`), met een JSON-schema voor de uitkomst, in
  een lege tijdelijke map en zonder forge-token in de omgeving, met een time-out van 60 seconden. Hij
  leest alleen de rode stap, de SHA, de branch en de tekst van het antwoord; de antwoordtekst staat in een
  data-blok en is nooit een instructie. In twijfel (een vraag, een voorwaarde, *niet pushen*) is de
  uitkomst `other`. Toestemming heft alleen de review op (een `reject` of shadow mode), nooit een rode
  vloer, policy of lint. Bekende grens: de toestemming blijft SHA-gebonden (de classifier beslist nooit
  over een andere SHA dan die van de Vraag) en de pusher draait de vloer altijd, wat de classifier ook
  zegt; een run post met hetzelfde account als de gebruiker en kan dus een toestemming geven, en dan
  valt de review weg en blijft de vloer staan. De roborev-records zijn door de run beheerd: check 5 is
  hygiëne tegen een vergeten of verouderde review, geen vertrouwensgrens. GitHub's eigen scope-controle
  blijft de grens.
- **De start na een handmatige push (#551).** Pusht iemand de branch met de hand onder een open
  pusher-Vraag, dan zet tick de keten zelf voort. `Prepare` leest de comments alleen van een item
  met status Controller waarvan de laatste runs-rij een push-rij is die sloot als `question`. Is de
  laatste beurt daar een pusher-Vraag zonder antwoord (met de definitie van een antwoord en het
  vertrouwensfilter van `Complete`), en zijn `sha`, `worktree` en `branch` geldig, dan vraagt hij de
  forge of `<branch>` de `sha` bevat (`BranchContains`: op GitHub de compare-API, `identical` of
  `ahead`; op GitLab de merge-base die gelijk is aan `sha`; een branch die niet bestaat is
  `false`). Het id van die Vraag komt op het item (`PushedQuestion`) en in de vingerafdruk, zodat
  een tick zonder board-wijziging de push toch ziet. Een fout van de forge geeft een log-regel,
  geen start en geen bewaarde vingerafdruk: de volgende tick probeert het opnieuw. De regel
  `pushedByHand` in `next`, direct vóór `answer`, geeft dan een `push`-actie met trigger `pushed`
  en sleutel `pushed:<vraag-id>`, alleen als de sleutel nog niet gebruikt is, er geen open run is,
  `[dispatch.workflow_push]` bestaat en de Vraag geen antwoord heeft. Apply claimt de rij met
  trigger `answer` (de runs-tabel kent geen `pushed`; de sleutel draagt het onderscheid) en zet 🚀
  op de Vraag. De actie geeft **geen toestemming** (`--permit`): die komt alleen van het antwoord
  `push` van een mens. De pusher neemt `worktree`, `branch`, `after` en `lane` uit die Vraag, ziet
  op de vloer dat origin de SHA al heeft (*Al gepusht*) en sluit met de handoff of de push-notitie.
  Heeft origin de SHA toch niet (een race), dan loopt de hele weg met review en eindigt die in een
  nieuwe Vraag met een nieuw id; tick start daarvoor pas weer als `BranchContains` waar is. Eén
  start per Vraag, dus geen lus. Een 🤖 Teruggegeven van de pusher geeft bewust **geen** start: hij
  draagt geen `sha` (hij komt van een rode stap vóór de vloer een SHA las) en het issue is al terug
  bij een mens (`needs_action`). Een rode roborev-stap is sinds #551 een Herstel, geen Teruggegeven.
- **Geen handoff naar de pusher boven een skip.** Is het push-record na V2b van
  `/lighthouse-write-pr` geen `done` (`gate --push` gaf `skip`, of `record --skip`), dan post de run
  geen handoff met `next: push-workflows` maar draait V2b opnieuw. Lukt dat niet (een
  Codex-alarm, geen `claude` op `PATH`), dan gaat de handoff met de reden naar de mens, nooit naar
  de pusher. Zo staat het in de skills `write-pr` en `write-handoff`.
- **Wat de hook niet dekt.** `workflow-push-gate` leest het commando; een alias, `eval git push`,
  `G=git; $G push`, een script dat pusht of een herschreven remote-tracking-ref ontsnapt eraan. Het is
  een vangnet tegen ongelukken, geen grens: de grens blijft dat GitHub een push met `.github/workflows/`
  zonder `workflow`-scope weigert, en dat het token van een run die scope niet heeft.
- **De merge door de pusher.** Of GitHub een API-merge van een PR die `.github/workflows/` wijzigt weigert
  voor een token zonder `workflow`-scope, is niet geverifieerd (taak 1 van het plan zonder
  workflow-credential overgeslagen). Daarom bestaat de route, en gebruikt tick hem alleen als er een
  pusher-comment bestaat voor de head-branch van de PR: dan start regel 7 niet de merge van tick maar
  `lighthouse push-workflows --merge --pr <n> --sha <head>`. Zonder zo'n comment merget tick zelf, zoals
  voorheen. De pusher leest de gepushte SHA uit zijn eigen rijen in de database (nooit uit een
  comment) en eist dat die een voorouder is van de PR-head en dat de PR naar de default branch wijst.
  Dan haalt hij de default branch en de branch op (`M` is die main) en meet hij wat de squash in main brengt:
  `T` is de tree van `git merge-tree --write-tree M H` (git 2.38 of nieuwer op de host). Een pad onder
  `.github/workflows/` *landt* als zijn versie in `T` anders is dan in `M`, en *wijkt af* tenzij het precies
  zo is gereviewd (zelfde versie in `T`, de head en de gepushte SHA) en main sinds die push niets aan het
  bestand wijzigde. Een merge van main die geen workflow van de branch raakt, en een fix-commit buiten
  `.github/workflows/` (op de bouwroute volgt na de push nog een changelog-fragment), wijken niet af: dan merget
  hij met het workflow-token. Een afwijking is geen weigering maar een nieuwe review: policy en
  `actionlint`/`zizmor` op `M..T`, daarna de reviewers van `[dispatch.workflow_push]` op die ene diff. Een
  afwijkend pad dat in `T` ontbreekt of een workflow is die alleen post-merge draait, vraagt geen review. Wie
  beslist, volgt het beslispunt `workflow-merge` (zie *Beslispunten*). Keuren de reviewers unaniem goed, dan
  plaatst de pusher een 🤖 Besluit, ook zonder `[decisions]`, en merget hij. Anders, en bij een rode policy of lint, komt de
  Vraag van `workflow-merge`. Bij een merge post hij een 🤖 Klaar zonder sessie met `note_merged` en sluit zijn rij
  als `done`. Weigert hij, dan post hij een Teruggegeven met `reason: workflow-pusher rood: <stap>` en
  onder *Zelf mergen* `gh pr merge <n> --squash --match-head-commit <head>`, en sluit zijn rij als
  `returned`. Is `[dispatch.workflow_push]` weg, dan gaat het issue terug met *workflow-pusher staat uit*; is de
  sleutel `merge:<pr>:<head>` al gebruikt, dan met *merge mislukt*.

  *De Vraag.* Ze noemt alle landende paden bij naam, de afwijkende met hun reden ("anders dan gereviewd" of
  "main wijzigde dit bestand intussen"), het commando om zelf te mergen (met `--match-head-commit`) en de regel
  dat een antwoord van het inlog van het lighthouse-token niet telt. Past de diff niet, dan staat de volledige
  diff als bijlage bij de Vraag en zegt ze dat hij is ingekort; lukt de bijlage niet, dan is dat een storing en komt
  er geen Vraag. De rij van de Vraag bewaart de `M` van dat moment (`base` in `runs.decision`). Een antwoord
  vindt die rij zonder tijdsvergelijking: per PR en head stelt maar één rij deze Vraag.

  *Een `yes`.* Hij dekt wat de Vraag liet zien, en heft de vloer niet op: de rij van een `yes` meet opnieuw,
  draait bij een afwijking policy en lint opnieuw (alleen de review vervalt) en vergelijkt met `base`. Landen
  andere paden of andere versies dan de Vraag liet zien (main wijzigde ze na de Vraag), of is `base` onbekend
  bij een afwijking, of is de vloer rood, dan volgt een Teruggegeven met die reden en het merge-commando.

  *Een storing en main die schuift.* Een storing (mislukte fetch of `merge-tree`, git ouder dan 2.38, een bezette
  lock, `COULD NOT CHECK` van policy of lint) sluit de rij als `start_failed` zonder comment; de regel `retry` start
  hem één keer opnieuw en geeft na de tweede mislukking het issue terug met die oorzaak. Omdat policy, lint en
  review tijd kosten, leest de pusher de PR en main opnieuw vóór Besluit en merge (bij een afwijking of een review), en vóór de tweede mergepoging
  na een verschoven head of base: landen dan andere paden of versies, dan is dat een storing (eerste keer) of een
  Teruggegeven (na de head-verschuiving). Een conflict in `merge-tree` is een Teruggegeven.

**De vingerafdruk na apply.** Tick bewaart de vingerafdruk van de precheck pas na apply, en alleen
voor een repo zonder uitgestelde en zonder mislukte actie ([architecture/dispatcher.md](architecture/dispatcher.md)). Zo probeert de volgende
tick het opnieuw, ook als op het board niets veranderde: een start die op de nacht wacht, begint in
de eerste tick binnen het venster. Hetzelfde geldt voor een repo waarvan tick deze tick iets niet kon
lezen of meten: een niet gecontroleerde push met de hand, een onleesbare `[decisions]`, een onbekende
verruimingsmeting van een PR of, onder `ci-rerun` `agent`, rode jobs die niet te lezen zijn of nog niet klaar zijn. Die staan niet in de vingerafdruk, dus zonder bewaarde vingerafdruk is de
repo de volgende tick weer aan de beurt.

**De volgorde van een start.** Eerst bereidt apply de werkplek voor en kijkt of die bezet is, dan
claimt het de run (`runs.Take`), dan post het de 🤖 Gestart of Hervat, dan de 🚀 op de comment die
de start uitlokte, en als laatste start het de agent. Mislukt het schrijven van de run-instructies
of de post, dan sluit apply de run als `start_failed` en start er niets. `lighthouse run` neemt
geen `tick.lock`, maar volgt dezelfde volgorde: zijn rij staat in de database vóór zijn Gestart op
het issue. Daarom leest tick de runhistorie pas ná de comments. Wie de Gestart ziet, ziet zo ook de
rij, en tick geeft een verse run nooit terug als wees (`runstaat kwijt`). Claimen tick en `run`
dezelfde trigger tegelijk, dan wint één `runs.Take`; de ander post niets.

**Het pad in het commando.** Een handoff die in een andere checkout is geschreven, noemt zijn spec of
plan daar, bijvoorbeeld in een worktree onder de hoofdcheckout. De run kan dat pad niet lezen: zijn
devcontainer mount alleen de forge-worktrees (#237). Ligt het pad-argument van een start buiten de
worktree van de run, dan vervangt apply het door de langste staart van minstens twee delen die daar
als bestand bestaat (`dispatch.Relocate`). Dat geldt voor de Gestart, de rij en de prompt. Bestaat
geen staart, dan geeft apply het issue één keer terug (#898): een 🤖 Teruggegeven met het pad, de
worktree en wat de mens doet (het bestand committen en pushen, of de handoff opnieuw schrijven), het
issue naar `To do` met `needs_hands` en niet meer op `Controller`, de run gesloten als `returned` en
er start niets. De tick eindigt met exit 0, en de verbruikte trigger start het issue de volgende tick
niet opnieuw. Alleen een pad op deze host krijgt zo een teruggave; een node die het verzoek weigert en
een ontbrekende vertrouwde keten blijven `start_failed`.

**Het werkbestand terug.** Valt het pad onder `paths.specs` of `paths.plans`, dan is het een
gitignored werkbestand dat een verse worktree niet heeft (#622). Vóór de relocatie haalt apply de
keten met de bestandsnaam van het pad uit het issue, met alleen comments van auteurs die door
`[dispatch] answer_permissions` komen (`dispatch.EnsureWorkFile`), ook als het pad al onder de
worktree ligt. Op deze host schrijft apply het bestand in de worktree als het ontbreekt; een bestaand
bestand blijft staan. Op een node gaat het mee in het relocate-verzoek (veld `file`) en schrijft de
node het als het ontbreekt. Geen vertrouwde keten: `start_failed` met reden `handoff path: issue #<n>
has no complete trusted <soort> chain <bestand>`. Een node van vóór dit veld weigert het verzoek
(422), en de start wordt ook dan `start_failed`.

**De werkplek van de nacontrole.** Na de merge van een PR die het issue niet sluit, start tick
`/lighthouse-close-issue <n>` (trigger `closecheck`). Die run draait niet op de issue-branch, maar op
een eigen branch per PR: `closecheck/issue-<n>-pr-<pr>`. Niemand pusht die branch, dus de werkplek
maakt hem nieuw vanaf `origin/<standaardbranch>`. Zo leest de nacontrole de skills van de
standaardbranch. Op de issue-branch zou hij de skills lezen van de laatste commit die die worktree
kende: een skill-fix die later op de standaardbranch kwam, ontbreekt daar, en is de branch na de
merge van origin verwijderd, dan werkt de werkplek hem niet meer bij (#416). Elke PR krijgt een nieuwe branch,
dus ook een worktree die van een eerdere nacontrole bleef staan, houdt geen oude skills vast. Een
hervatting na een antwoord loopt op dezelfde branch. De PR's van het issue blijven op de branch van
de run vóór de nacontrole: de gather slaat een `closecheck/`-branch over (`dispatch.IssueBranches`).
Een handoff vanuit die werkplek (`/lighthouse-write-handoff`) pusht de branch dus ook niet, en noemt
`worktree:` de hoofdcheckout en `branch:` de standaardbranch, nooit de `closecheck/`-branch.

**Een geweigerde of onzekere launch.** Weigert de werkplek de launch, dan meldt apply
`<repo>#<n>: launch of run <id> not accepted: <reden>` op stderr, op één regel. Onder de 🤖 Gestart
post het een 🤖 Teruggegeven *start mislukt: <reden>* met de sessie van de run, en de run is gesloten
als `start_failed`. De volgende tick start een tweede poging, met een nieuwe Gestart of Hervat; tot
dan toont de UI het issue als teruggegeven. Een hervatting na de usage-reset krijgt de Teruggegeven
pas na haar tweede weigering: haar tweede poging post geen kop, dus een eerdere Teruggegeven bleef de
laatste kop terwijl de agent draait. Een onzekere launch geeft `<repo>#<n>: launch of run <id> uncertain:
<fout>` en post niets op het issue: er kan een agent draaien. Decide beslist later over de open run.

Run-instructies en dragers staan onder `${XDG_STATE_HOME:-~/.local/state}/lighthouse/dispatch`. De
forge-kant (workspace, agent starten, bezet, opruimen) staat in [workplace.md](workplace.md). Een
Vraag aan de gebruiker vanuit de werkplek post `lighthouse ask`, zie [ask.md](ask.md).

## Afloop

Per open run beslist decide elke tick wat er van de run wordt, op de metingen van stap 6. De
volgorde is vast en de eerste treffer wint. Het ontwerp staat in
[architecture/dispatcher.md](architecture/dispatcher.md). "Klaar" is
een forge-stand `done` zonder werk na de Stop in het transcript: geen lopend achtergrondwerk
(`Background` is 0) en geen beurt na de laatste Stop (`TurnOpen` is onwaar), zie
[workplace.md](workplace.md#transcripten). Forge zet een sessie op `done` bij de Stop-hook, ook
als claude haar beurt beëindigt om op een Bash-taak met `run_in_background` of een async subagent
te wachten, en houdt die stand terwijl claude een nieuwe beurt neemt op de melding van dat werk.
Zo'n sessie is niet klaar en valt onder de stilte- en looptijdregels 17 en 19 (#270).
"Activiteit" is de laatste gebeurtenis in het transcript (alle draden), en
zonder transcript de tijd van de forge-sessie. Een PR telt alleen als hij van deze run is: een
gemergde of gesloten PR van vóór `started_at` niet. `max_wait` en `max_runtime` komen uit
`host.toml`; staat een limiet op nul, dan staan de regels die haar gebruiken uit.

| # | Situatie | Uitkomst | Reden op de 🤖 Teruggegeven |
|---|---|---|---|
| 1-3 | Klaar-comment, Handoff (niet het einde van de keten), Vraag | zoals voorheen, en de claude van de run beëindigen | |
| 4 | Een eigen 🤖 Teruggegeven van deze sessie staat er al | rij `returned`; de sessie stoppen als ze niet klaar is en de werkplek er nog is, zonder sessie de launch vergeten | |
| 5 | Resume-marker (`controller: true`) van deze sessie, geschreven op of na `started_at` van de run | rij `parked`, sessie blijft staan | |
| 6 | PR van deze run gemerged | rij `done`, de claude van de run beëindigen | |
| 6b | Klaar en het issue is `CLOSED` | rij `done`, geen post (een close-check-run die zijn issue sloot), de claude van de run beëindigen | |
| 7 | (niet bij een issue met het label `dependabot-repair`, zie [Job `dependabot-repair`](#job-dependabot-repair)) Klaar en een groene eigen PR (niet draft, `MERGEABLE`, checks groen, roborev verwerkt of afwezig), de rem open (zie *De rem*) | squash-merge op de gemeten head, 🤖 Klaar met `note_merged`, de claude van de run beëindigen; met `[decisions.merge] decider = "human"` eerst de Vraag van het beslispunt `merge` (de run sluit als `question`), en pas na het `yes` op de gevraagde head de merge (zie *Beslispunten*) | |
| 7b | Klaar en een groene vreemde PR, geen open eigen PR | 🤖 Klaar zoals voorheen, de claude van de run beëindigen; of en hoe een automatisch gemaakte PR merget, regelt het beslispunt `merge-auto` (zie *Beslispunten*) | |
| 8 | Werkplek verdwenen | Teruggegeven | werkplek verdwenen |
| 9 | `Unknown command:` in het transcript | rij `start_failed`, sessie stoppen als ze niet klaar is | |
| 10 | Klaar, maar nooit een assistent-beurt | rij `start_failed` | |
| 11 | PR van deze run gesloten zonder merge, en geen open PR | Teruggegeven, sessie stoppen als ze niet klaar is | PR gesloten |
| 12 | Open PR is draft | do-Vraag (`reason_pr_draft`, zie *Mens nodig als Vraag*), sessie stoppen als ze niet klaar is; de run sluit als `question` | PR is draft |
| 13 | Klaar en een eigen PR met een van vier oorzaken: rode checks, een merge-conflict, een onverwerkte roborev-review of een mislukte merge | fix-pr-start (sleutel `fixpr:<pr>:<sha>`, plafond 3 runs per PR); is het plafond bereikt, of is de sleutel al gebruikt, of is er een actieve blokkade, dan Teruggegeven; houdt de rem de start tegen, dan blijft de run open (zie hieronder) | per oorzaak *PR rood*, *PR heeft een merge-conflict*, *PR heeft een onverwerkte roborev-review* of *merge mislukt*; bij het plafond met ` na 3 fix-pr-runs` erachter (*onverwerkte roborev-review na 3 fix-pr-runs*) |
| 13b | Klaar en alleen een vreemde PR die rood is of een merge-conflict heeft (geen eigen open PR met een oorzaak) | Teruggegeven, sessie stoppen als ze niet klaar is | *PR rood* resp. *PR heeft een merge-conflict* |
| 13c | Klaar met een Handoff die de keten eindigt (`next: /lighthouse-close-issue`), en geen PR van deze run | rij `handoff`, de claude van de run beëindigen; dezelfde tick start `/lighthouse-close-issue <nr>` op die handoff (sleutel `handoff:<comment-id>`), tenzij er een open PR is of een PR die na de handoff mergede of sloot: dan wacht het einde op die PR (#285) | |
| 14a | Klaar, geen PR, geen Handoff of Vraag, wel een `post-failed.json` van op of na `started_at` (bij een onleesbare: de wijzigingstijd van het bestand; onbekend telt) | leest de body als een 🤖 Handoff of 🤖 Vraag voor het issue van de run, hoorde de mislukte post bij dat issue (`issue` van de notitie) en is de run jonger dan `max_runtime` (of `max_runtime` is 0): `repost`, de controller post de body letterlijk en de run blijft open. Is de run `max_runtime` of ouder, of is de body leeg, een andere soort comment of van een ander issue, hoorde de mislukte post bij een ander issue, of is de notitie onleesbaar: Teruggegeven, zoals regel 14 | *post mislukt: <fout uit de notitie>*, resp. *post mislukt: notitie onleesbaar* |
| 14 | Klaar, geen PR, geen Handoff of Vraag | Teruggegeven | geen handoff of vraag; bij een run met command `/lighthouse-close-issue` (trigger `closecheck` of `handoff`): *nacontrole: criteria open* |
| 15 | `max_wait` > 0, run gemeten maar zonder sessie, ouder dan `max_wait` | Teruggegeven, launch vergeten | start onzeker: geen sessie gevonden |
| 16 | `max_wait` > 0, permissie-prompt van deze run (niet van vóór `started_at`) waarna zijn draad `max_wait` lang niets deed | do-Vraag (`reason_permission`, zie *Mens nodig als Vraag*), de sessie wordt gestopt; de run sluit als `question`. Een prompt voor een pad dat niet bestaat vraagt de eerste keer niemand (#942): de sessie stopt, de run sluit als `returned` zonder comment of label en bewaart de hervattingsprompt in `permission_prompt`, en de volgende tick hervat dezelfde sessie (`permissionResume`, zie *Verschillen met de spec-tabel*). Pas een tweede zo'n prompt in die hervatte run wordt de do-Vraag, met `hands_permission_missing` | wacht op permissie (met tool en pad) |
| 17 | `max_wait` > 0, niet klaar, geen openstaande permissie-prompt, geen activiteit in `max_wait` (geteld vanaf `started_at` op zijn vroegst) | Teruggegeven, sessie stoppen | geen activiteit in max_wait |
| 18 | Idem, maar zonder transcript: stand `waiting` en de forge-sessie `max_wait` oud, ook geteld vanaf `started_at` op zijn vroegst (zonder forge-tijd niet) | Teruggegeven, sessie stoppen | geen activiteit in max_wait (forge-stand; transcript niet meetbaar) |
| 19 | `max_runtime` > 0, run ouder dan `max_runtime` | Teruggegeven, sessie stoppen | time-out (max_runtime) |

Een run met trigger `investigate` gaat niet door deze regels maar door een eigen afsluiting: zie *Het onderzoek van een Teruggegeven*.

Regel 14: een nacontrole die op een ander issue wacht, eindigt in een Handoff naar zichzelf (`next: /lighthouse-close-issue <nr>`). Tick parkeert dat issue (zie *Blokkades*) en start de nacontrole opnieuw zodra de voorganger gesloten is. Een nacontrole waarvan elk open criterium code of docs in deze repo is, vinkt de afgeronde criteria af en eindigt zonder vraag in een Handoff `next: /lighthouse-start-issue <nr>` (#889); ook die run sluit als `handoff`, niet via regel 14. Eindigt een nacontrole zonder Handoff of Vraag, dan zijn de criteria open gebleven en geeft regel 14 die eigen reden. De gather las het issue vóór het einde van de sessie, dus apply leest het issue opnieuw voordat het die Teruggegeven plaatst: is het issue intussen gesloten, dan sluit de run als `done` en komt er geen Teruggegeven (#1192). Kan apply het issue niet lezen, dan geeft deze tick het niet terug: de actie wordt uitgesteld en de run blijft open voor de volgende tick. Ook een start-issue-run in een controller-run die vindt dat het werk al op de standaardbranch staat (`already done? likely`) eindigt in een Handoff `next: /lighthouse-close-issue <nr>` (rij 13c start die nacontrole), of in een Vraag bij twijfel of een mislukte fetch (`not measurable`). Eindigt ze zonder beide, dan geeft regel 14 *geen handoff of vraag*.

Regel 13: houdt de rem de fix-pr-start tegen (uitstel of weigering), dan vervalt de afsluiting van de run: ze blijft open en de volgende tick vindt dezelfde oorzaak opnieuw. Alleen een actieve blokkade (de issue-blokkade van de start), een al gebruikte sleutel of het plafond geeft Teruggegeven.

Regel 13, de prompt (#623): de claim van een fix-pr-start slaat de oorzaak op in de kolom `cause` van de
`runs`-rij: de headings-sleutel van de reden (`reason_pr_red`, `reason_pr_conflict`,
`reason_pr_roborev` of `reason_merge_failed`), bij een mislukte merge met `: <foutmelding>` erachter. De
prompt staat in de taal van de repo, met als oorzaaktekst dezelfde tekst als de reden van het Teruggegeven: het commando op
de eerste regel, dan `Oorzaak: <tekst>` (bij een argument met ` — <foutmelding>`, op één regel en op
160 tekens afgekapt met `…`), dan, als er eerdere fix-pr-runs op dezelfde PR zijn, `Eerdere fix-pr-runs op
#<pr>:` met één regel per run (`- run <n>: <oorzaak> → <uitkomst>`, de uitkomst als `handoff`,
`returned`, `done` enzovoort, bij een `returned` met `: <reden>` erachter, ook op 160 tekens), en als
laatste `(issue #<nr>, controller-run)`. De runs staan in id-volgorde, met dezelfde filter als het
plafond (hoogstens 3, geen `start_failed`); de open run telt als `handoff`, want die sluit in dezelfde
tick en start de volgende. Een lege, onbekende of onleesbare `cause` (een rij van vóór de kolom) geeft
*oorzaak niet te lezen*, nooit een fout.

Regel 14a (#395): een run die zijn Handoff of Vraag niet gepost kreeg, liet vroeger niets achter en kreeg
*geen handoff of vraag*; de keten stond stil. Nu schrijft `lighthouse forge issue comment` (niet `pr comment`)
en `lighthouse ask` bij elke fout nadat de bedoeling vaststaat een notitie `post-failed.json`, alleen in een
controller-run (`LIGHTHOUSE_CONTROLLER_RUN` in uuid-vorm en `LIGHTHOUSE_STATE_DIR` gezet). Dat is dus ook een fout
bij het openen van de forge of bij de GET van `ask`, maar niet een onleesbaar body-bestand, een ongeldig nummer,
een vraag die anders terugleest of `ask --dry-run`. De notitie staat in
`<LIGHTHOUSE_STATE_DIR>/runs/<run>/post-failed.json`, naast `permission.json`, met de velden `version` (1), `at`
(milliseconden, UTC), `issue`, `command` (`forge issue comment` of `ask`), `error` (op één regel) en `body`, in die
volgorde. Een volgende mislukte post in dezelfde run overschrijft ze: alleen de nieuwste telt. Lukt het schrijven
niet, dan meldt het commando een regel met `COULD NOT CHECK` op stderr; de exitcode en foutmelding van de mislukte
post veranderen nooit. Tick leest de notitie lokaal uit de runmap, en op een node via
`GET …/runs/{session}/post-failed` (`404` met code `no_post_failed` is "geen notitie"; een `404` zonder code komt van
een oude node en telt ook als "geen notitie", zodat die run niet onmeetbaar wordt en terugvalt op regel 14).
Een notitie van vóór `started_at` hoort bij een eerdere run in dezelfde sessie (een hervatting houdt de sessie) en
telt niet. Een onleesbare notitie stopt de tick niet. Ze heeft geen leesbare `at`, dus telt de wijzigingstijd van het
bestand: lokaal de `mtime`, op een node de header `X-Lighthouse-Mod-Time` van de route (RFC 3339 met nanoseconden;
`Last-Modified` heeft alleen seconden). Is die van vóór `started_at`, dan telt ze niet en geldt regel 14; anders geeft
ze de reden *post mislukt: notitie onleesbaar*. Een oude node stuurt die header niet: de tijd is dan onbekend, en de
onleesbare notitie telt (#457).

De keuze voor regel 14a is A+ boven twee alternatieven. A (alleen een reden op de Teruggegeven) laat de keten
stilstaan tot iemand de handoff met de hand post. B (de mislukte `forge issue comment` herkennen in het transcript)
is breekbaar, want het leunt op commandotekst en foutmeldingen, en geeft de controller geen body om te posten. A+
neemt de post over: de notitie bevat de volledige body, de controller post die via REST en probeert het elke tick
opnieuw. De posts van de run zijn al REST, dus een fout is meestal een limiet, een netwerkfout of een 5xx, en gaat
over: de winst zit in het opnieuw proberen in de tijd. Een mislukte repost is een deferral
(`lighthouse: deferred <repo>#<n>: …`), geen tickfout: de andere acties lopen door, de run blijft open en de tickstaat
van die repo wordt niet bewaard, zodat de volgende tick opnieuw gathert en herpost (anders slaat de precheck de repo
tot 30 minuten over). Een blijvende fout, zoals een 422 of 403, maakt zo niet elke tick rood. Decide telt geen
pogingen; `max_runtime` is de grens, en staat die op 0, dan is er geen grens. Staat de post er eenmaal, dan gaan regel
2 of 3 voor en geldt 14a niet meer.

Verschillen met de spec-tabel, bewust:

- Wacht op permissie (16) stopt de sessie niet: de prompt kan nog beantwoord worden. Een nieuwe
  start van het issue in dezelfde workspace beëindigt haar claude wel, na de claim: de nieuwe
  Handoff vervangt de openstaande prompt, en zolang die claude leeft weigert forge de start (#263,
  zie *Afloop*). Alleen
  activiteit van de draad van de prompt, nieuwer dan de prompt, telt als beantwoord; een subagent die
  verder werkt houdt de hoofdthread niet in leven. De hook schrijft `at` in milliseconden, zoals het
  transcript: de `tool_use` achter de prompt valt meestal in dezelfde seconde. Zolang een prompt
  openstaat, gelden 17 en 18 niet: een wachtende sessie schrijft niets.
- Een ontbrekend pad bij regel 16 (#942). De tick zoekt in de worktree van de run naar het pad van
  de prompt (`FindInWorktree`: de bestanden met de langste gedeelde staart van minstens twee
  componenten), alleen op self; een run op een node meet niets. Na `max_wait` stopt de eerste zo'n
  prompt de sessie en sluit de run als `returned`, zonder comment of label; de hervattingsprompt
  staat op de gesloten rij (`runs.permission_prompt`). De volgende tick hervat dezelfde sessie één
  keer (trigger `permission`, sleutel `permission:<run-id>`, bij de claim `answer`) met de ene
  treffer, de treffers om uit te kiezen, of het gevraagde pad met de opdracht zelf te zoeken. Een
  tweede zo'n prompt in die hervatte run wordt de do-Vraag `reason_permission` met
  `hands_permission_missing`. Zie [dispatcher.md](architecture/dispatcher.md).
- Een resume hergebruikt de sessie, en daarmee haar transcript en `permission.json`. Wat van vóór
  `started_at` van de run is, telt daarom niet als prompt of als laatste activiteit. Zo ook de
  marker: een marker van vóór `started_at` hoort bij een eerdere parkering (de usage-hervatting die
  hem beantwoordde kon hem niet verwijderen) en parkeert de hervatte run niet opnieuw. Parkeert de
  usage-guard de hervatte run zelf, dan schrijft hij een nieuwe marker met een nieuwe `created_at`.
- Regel 15 geldt alleen voor een run die tick heeft gemeten. Een storing bij forge geeft dus nooit
  een Teruggegeven voor een run die misschien draait.
- Regel 6b: een sessie die klaar is op een gesloten issue laat geen Handoff, Vraag of PR achter.

Apply voert de uitkomst uit. `repost` post de body van de notitie en sluit niets. Een Teruggegeven post eerst en sluit de rij dan als `returned`; een
`close` met `Stop` stopt de sessie voor elke uitkomst, ook voor `start_failed`. Een
teruggave uit de run-uitkomsten (regels 5-19, via `runCtx.returned`) zet een codeblok `detail` in de
comment, met één regel met label per onderdeel, in vaste volgorde en in de taal van de repo (labels uit
`headings.toml`, #623):

1. `laatste tekst`: de laatste assistent-tekst van de run (witruimte samengevoegd, ten hoogste 300
   tekens met `…`, op woordgrenzen afgebroken rond 100 tekens per regel; een langer woord staat
   ongebroken op een eigen regel; vervolgregels springen twee spaties in).
2. `laatste tool`: de laatste `tool_use` als `<tool> — <kern>` (zie [workplace.md](workplace.md#transcripten),
   `LastTool`), op 160 tekens afgekapt.
3. `git status`: het aantal bestanden per soort (`3 gewijzigd, 1 nieuw`, ook `verwijderd` en `ongevolgd`),
   of `schoon`.
4. `laatste commit`: `<korte sha> <onderwerp>` van de laatste commit van de werkplek, op 160 tekens.
5. `permissie`: `<tool> — <pad>` van een permissie-prompt van deze run, op 160 tekens.
6. `roborev terug`: bij een fix-pr-plafond (regel 13) de bestanden waarop roborev in meer dan één ronde
   een bevinding deed: `<pad> (<n> rondes): <ernst> — <tekst>`, één regel per bestand in volgorde van
   eerste verschijning, elke regel op 160 tekens (`detailFieldRunes`) en het hele onderdeel op 600
   tekens; wat niet past eindigt in `… en <k> meer`. Een bevinding zonder pad telt niet, een ronde is
   een review per SHA.

Alleen de tekst en de tool van op of na `started_at` tellen: een hervatte run deelt sessie en
transcript met een eerdere run, ook de permissie-prompt van vóór `started_at` telt niet. Regels
zonder inhoud ontbreken, met drie uitzonderingen die `niet te lezen` tonen in plaats van te zwijgen:
`laatste tekst` én `laatste tool` bij een transcript dat niet te lezen is of een werkplek die weg is
(beide samen, niet maar één); `git status` én `laatste commit` bij een werkplek die weg is, een git
die niet te vragen was (`Measured` onwaar, ook een node die geen `GitMeter` heeft) of een stand zonder
commit (dan alleen `laatste commit: niet te lezen`); en `roborev terug` bij een review-comment die
`lighthouse roborev` niet herkent, of een ronde zonder SHA (*roborev-bevindingen niet te lezen*). Zonder sessie (`RunReturn` uit: een
push-rij, startfout, eigen werk, `reason_state_lost`, de fix-pr-omzetting) staat alleen de roborev-regel
er, als ze er is; een push-rij loopt nog wel door `pushOutcome` en `fixPR` en krijgt die dus.

Het hele blok, labels en vervolgregels meegeteld, is hoogstens 1500 tekens (`detailTotalRunes`). Is het
langer, dan krimpt eerst `roborev terug` (tot ze niet meer past en wegvalt), daarna `laatste tekst`,
elk op tekens met `…`. De andere regels blijven staan. De git-stand leest apply zelf: op `self` met
`git` in de werkplek, voor een run op een node via de `GitMeter` van zijn workplace (`GET
workspaces/{id}/git`); een mislukte lezing geeft één logregel en `niet te lezen`, nooit een gestopte
post. Met `[dispatch] transcript_url` staat er
direct na `session:` een regel `transcript: <url>` (#624): voor een run op deze host uit zijn eigen
sjabloon, voor een run op een node uit het sjabloon dat die node in `info` meldt (#792). Meldt de node
er geen, dan staat er `transcript: geen link beschikbaar voor deze node`.
Het commando van de laatste tool (Bash) en het pad van de permissie komen zo in een issue-comment, die
publiek kan zijn: dat is een bekende blootstelling, en deze details redigeren niets.
Stoppen gaat op
de sessie-id van de run, niet op de forge-sleutel: de werkplek zoekt het proces op die id. Een stop
of vergeet op een rij zonder sessie of werkplek slaat apply over. Mislukt het stoppen na de post, dan
ziet de volgende tick regel 4 en post niets opnieuw: ze stopt of vergeet en sluit alleen. Een
`start_failed` krijgt de bestaande tweede poging. Een geweigerde launch post apply zelf al een
Teruggegeven met de oorzaak (*start mislukt: …*); na twee mislukte pogingen post tick die alleen als
de post van apply mislukte.

Een claude blijft na zijn laatste antwoord draaien, ook bij een forge-stand `done`, en forge weigert een
hervatting van zijn sessie zolang hij leeft (#206). Een run die sluit als `done`, `handoff` of
`question` (regels 1-3, 6, 6b, 7 (merge), 7b en de fix-pr-handoff van regel 13) draagt daarom `End`: apply
beëindigt met `Kill` alleen de claude van die sessie-id, nooit de unit, zodat een interactieve sessie in
dezelfde worktree doordraait. Een run zonder sessie-id slaat apply over. Mislukt `Kill`, dan blijft de
rij open en probeert de volgende tick het opnieuw; een 🤖 Klaar staat er dan al, en regel 1 sluit. Een
start of hervatting doet na de claim nog een `Kill`, vóór de 🤖 Gestart of Hervat en de launch: op
elke sessie in de workspace van een gesloten eigen run, in welke forge-stand ook, en bij een
hervatting ook op haar eigen sessie. Ook een geparkeerde run, een eerdere mislukte `Kill` of een run
die met *wacht op permissie* (16) is teruggegeven laat zo geen claude achter die de handoff blokkeert
(#263). Mislukt die `Kill`, dan sluit de run als `start_failed` (*end earlier claude: …*), zonder post.

### Mens nodig als Vraag

Een reden die alleen een handeling van een mens vraagt (en daarna kan hetzelfde werk door) post de
controller als 🤖 Vraag met `need: do`, niet als Teruggegeven. Het issue blijft op `Controller`,
zonder label; de status volgt de Vraag (`needs_action`, ook bij een blokkade, en dan zonder
blokkadevlag). De redenen:

| Reden | Waar | Wat de mens doet | Na "gedaan" |
|---|---|---|---|
| `reason_permission` | regel 16 | de permissie als allow-regel in de settings zetten. Bestond het pad niet, dan komt deze Vraag pas bij de tweede prompt in de run die de eerste al hervatte (`hands_permission_missing`); een allow-regel helpt dan niet: "gedaan" antwoorden met het juiste pad of een aanwijzing in de tekst (ligt het pad naast de worktree van de run, dan noemt de Vraag die worktree als kandidaat). Met `[decisions.permission] decider = "agent"` kan een beoordelaar één tool op één bestaand pad in de worktree vooraf toestaan, vóór deze Vraag (zie *Beslispunten*, `permission`) | de sessie hervat met `--resume`; de tekst van het antwoord gaat mee in de hervatting |
| `reason_pr_draft` | regel 12 | de PR uit draft halen | de sessie hervat |
| `reason_own_work` | claim van de werkplek | het eigen werk pushen of opruimen | de geclaimde actie opnieuw (kan dat niet, zonder sleutel, dan de oude Teruggegeven) |
| `reason_skill_missing` | beoordeling van een Handoff | de skill installeren in de repo-checkout van de controller | de Handoff opnieuw door `Judge` |
| `reason_pusher_off` | Handoff, pusher-antwoord, push-rij, merge door de pusher | `[dispatch.workflow_push]` in `host.toml` zetten | de pusher-stap of Handoff opnieuw |

De Vragen van de beslispunten `workflow-merge` en `decisions-change` (`point:` in de kop) zijn geen Vraag van deze
tabel: ze hebben geen `reason`, hun antwoord is `yes` of `no <reden>` en wat dat doet staat onder *Beslispunten*.

Alle andere redenen (`reason_pusher_node`, `reason_pusher_silent`, `reason_merge_failed`, *PR rood*,
*PR gesloten*, *start mislukt*, ...) blijven een Teruggegeven.

De Vraag draagt de velden `need` (`do`; zonder veld is een Vraag `decide`), `reason` (de redensleutel:
daaraan herkent `answer()` een Vraag van de controller, een Vraag van een agent heeft hem niet) en
`restart`. `restart` is de triggersleutel van wat opnieuw begint (`handoff:<id>`, `pushanswer:<id>`,
`merge:<pr>:<head>`, de sleutel van een push- of werkplekactie); hij staat er alleen als de Vraag geen
sessie heeft om te hervatten, en is nooit een vrij commando: een sleutel die niet aan het patroon
voldoet, wordt geweigerd. Er zijn twee opties, a *gedaan* (aanbevolen) en b *geef terug*.

Het antwoord op een Vraag met `reason`: `b` of de tekst van optie b (hoofdletters en witruimte tellen
niet) geeft het issue terug met een Teruggegeven met de oorspronkelijke reden, naar To do met
`needs_action`, zonder onderzoek: een mens koos dit. Elk ander antwoord telt als gedaan: met een sessie
hervat de controller die onder de sleutel `answer:<antwoord-id>`; zonder sessie bouwt hij de actie van
`restart` opnieuw (een commando gaat altijd opnieuw door `Judge`; een push-herstart houdt de
pushsleutel). Is de rij of de comment van `restart` weg, dan volgt een Teruggegeven
(`reason_answer_no_run`). Een Vraag van een agent (`lighthouse ask`) houdt zijn gedrag, ook met
`need: do`; zie [ask.md](ask.md).

### Het onderzoek van een Teruggegeven

Een Teruggegeven van de tick is vaak een stuk werk dat een mens niet hoeft te hebben. Daarom wacht
zo'n Teruggegeven eerst op een onderzoek (#546): een korte, read-only run die het transcript en de
werkplek leest en beslist of het werk veilig hervat kan worden.

**Welke Teruggegeven (regel `investigate`, vóór `finishReturn`).** Alles hieronder moet gelden:

- de laatste protocol-comment is een eigen Teruggegeven (token-login) die de tick postte, zonder
  `step`-veld: elke Teruggegeven met `step` (de pusher) is uitgesloten, niet alleen de eerste. Die
  van `apply` zelf (`returnFixPR`, `recoverReturn`, `returnStartFailed`, `returnOwnWork`) houden de
  weg van nu;
- het issue is open, staat op `Controller`, heeft geen blokkadelabel, geen open run (behalve een die in
  dezelfde tick sluit) en een bruikbare branch (niet de default branch);
- de reden is niet `reason_needs_brainstorm`, `reason_interactive`, `reason_own_work` (de
  terugvaller van `apply`), `reason_start_failed` of `reason_pusher_no_after`, en er is **geen actieve
  blokkade**. Dat laatste geldt voor elke Teruggegeven, niet alleen die van regel 13 (zie
  *Keuzes van de ontwerper* in #546);
- `investigate:<comment-id van de Teruggegeven>` is nog niet gebruikt.

Een Teruggegeven die dit haalt krijgt geen label en blijft op `Controller` (`apply` slaat label en
status over, de comment komt wel en de run sluit). Houdt de rem de start tegen (pauze, `KindDefer` voor
slots of usage), dan wacht het onderzoek zonder label. Mislukt de start na `retry`, dan gaat de
Teruggegeven de weg van nu.

**Geen lus.** Geen onderzoek bij een Teruggegeven die een onderzoeksrun zelf veroorzaakte (de laatste
runrij heeft trigger `investigate`), na een eigen Onderzocht, na een do-Vraag die met "geef terug"
beantwoord is, of na een Handoff van een onderzoeksrun zonder dat er tussen die Handoff en de
Teruggegeven een andere Handoff staat (een Handoff is "van een onderzoeksrun" als hij tussen start en
einde van zo'n runrij is gepost). Dan gaat de Teruggegeven de weg van nu: label en To do.

**De run.** Trigger `investigate`, sleutel `investigate:<id>`, een verse sessie op de worktree van het
issue (zonder worktree maakt `Prepare` er een vanaf `origin/<branch>`). De start neemt een werkplek
met eigen werk aan, zoals een hervatting, zonder checkout. De instructies zitten in de binary
(`internal/dispatch/instructions/investigate.md`, via het instructiebestand van de launch); er is geen
skill en geen slash-commando, dus een Handoff kan het onderzoek niet starten. De prompt wordt in
`decide` gebouwd en noemt de Teruggegeven, de reden, de sessie en
het transcript. De run krijgt alleen Bash, Read, Grep en Glob, en de weigerlijst
`--disallowedTools=Bash(git commit *),Bash(git push *),Bash(git -C * commit *),Bash(git -C * push *)`
als permissieregel in de carrier. Of claude die regels echt toepast is nog **niet met een echte run
geverifieerd** (de vorm parseert zonder waarschuwing); de meting hieronder is het vangnet. Een oude
node die de velden niet kent antwoordt 422, en de start sluit als `start_failed` (fail-closed). De
🤖 Gestart met leeg commando van zo'n start negeert settle.

**Eigen werk (naad).** Het onderzoek neemt een werkplek met eigen werk aan, maar zijn Handoff start
een verse `KindStart` die door `returnOwnWork` gaat. Staat er dan niet-gepushed of vuil werk, dan is
het resultaat een do-Vraag met `reason_own_work`: geen lus, maar de vooronderstelling dat een
Handoff het werk hervat geldt voor dat geval niet.

**Uitkomsten, in volgorde.**

1. Een 🤖 Onderzocht van de eigen sessie met `label` (`needs_session` of `needs_action`) en `cause`: de
   controller zet het issue op To do met dat label; elk ander of ontbrekend label geeft `needs_action`.
   Een Onderzocht wint van een Handoff als de run beide postte. Eerst het label, dan de run sluiten:
   mislukt het label, dan blijft de run open en leest settle de Onderzocht opnieuw.
2. Een 🤖 Handoff (kop van de vorige Handoff, of uit de runrij als die er niet is): de run sluit als
   `handoff` en de tick start de volgende fase.
3. Elk einde zonder oordeel (klaar zonder beide, stilte, time-out, permissie-prompt, werkplek
   verdwenen, onzekere start): Teruggegeven `reason_no_handoff` (met `needs_action`), ook als het issue
   een PR heeft: geen merge, geen fix-pr, geen draft-regel. Een door usage geparkeerde onderzoeksrun
   sluit zo ook (`heldByHuman` houdt hem uit een latere hervatting).

De onderzoeksrun wordt altijd beëindigd (zijn claude gaat dood), tenzij hij al gestopt of weggegooid is
of de werkplek weg is: er valt niets te hervatten.

**Meting.** Bij de start legt de controller in de runrij `measure_dirty`, `measure_unpushed` en
`measure_remote_sha` vast (de meter van de werkplek, en `git ls-remote` van de controller). Na afloop
meet de tick opnieuw, **na het lezen van de comments en vóór `decide`** (`gatherRepo` en `lighthouse
run`): een schrijfactie vóór het oordeel telt zo altijd mee. Is één van de drie anders, is de meting
na afloop mislukt of is een startkolom NULL (niet meetbaar), dan sluit de run niet op zijn Handoff of
Onderzocht maar met een Teruggegeven `reason_investigate_wrote` naar To do met `needs_action`. Een
branch die niet op origin staat telt als gemeten (lege sha aan beide kanten is gelijk). De meting
geldt pas als er een uitkomst is: een hik terwijl de run werkt sluit niets.

**`finishInvestigated`.** Is de laatste protocol-comment een eigen Onderzocht, zonder open run en zonder
blokkadelabel, dan zet deze regel label en To do opnieuw, ook als een mens het label verwijderde. Het
vangnet (`idle`) telt zo'n issue niet.

**Het beslispunt `resume`.** Na een Onderzocht met `needs_session` wacht het issue in To do op een mens,
tenzij `[decisions.resume] decider = "agent"` staat (#1081). De vraag is: kan het werk na deze teruggave
zonder mens verder? De antwoorden zijn `resume` (start een verse sessie onder trigger `resume`) en `human`;
de standaard is `human`, dus het gedrag van nu. Het plafond is twee `resume`-besluiten per issue zonder
tussenliggend mensantwoord of merge. De uitvoerder is tick, die het 🤖 Besluit vóór de claim post. Een
Onderzocht met `needs_action` en een Teruggegeven zonder onderzoek bereiken het punt nooit. Alles staat
onder *Beslispunten*, bij `resume`.

### Afloop van een push-rij

Een push-rij (command `push-workflows`) heeft geen werkplek en geen transcript. De regels die daarop
meten (8-10 en 14-19) gelden er niet voor; de pusher sluit zijn eigen rij (`handoff`, `question`,
`returned` of `done`). Staat zijn Teruggegeven er al maar de rij nog open (de pusher stierf tussen post
en sluiten), dan sluit tick de rij als `returned`, zonder sessie of werkplek aan te raken. Ze telt niet mee voor `slots` en `max_software` en houdt geen geheugenreserve vast: er draait
geen sessie, ook niet terwijl de rij op CI wacht.

- **Pusher stil.** Staat de rij na `[dispatch.workflow_push] timeout` (standaard 30 minuten) nog open
  zonder gepushte SHA, dan komt een 🤖 Teruggegeven met *pusher reageerde niet*.
- **Gepusht (fix-pr-route).** Zodra de pusher de gepushte SHA op de rij schreef, is de rij eigenaar van de
  PR en gelden de regels 6, 7 en 13 alsof het een Klaar-run met een eigen PR is: gemerged wordt `done`,
  groen wordt gemerged (zie *De merge door de pusher* hierboven), rood wordt een fix-pr-start. Een
  workflow-fix kost zo geen extra fix-pr-run bovenop het plafond van 3.
- **Afwijkingen van de spec, bewust.** Een gepushte rij zonder PR, op een issue dat open blijft, gaat
  terug na dezelfde timeout met *de pusher pushte, maar er kwam geen handoff of PR*. Een gepushte rij
  sluit ook als haar PR gesloten wordt zonder merge of als het issue met de hand gesloten wordt (6b); de
  spec noemt alleen 6, 7 en 13, maar dan bleef het issue voor altijd ongestart. En de merge door de
  pusher leest de gepushte SHA uit de eigen rijen van de pusher, niet uit zijn comment.
- **Start mislukt.** Sluit de rij met `start_failed` (de pusher kon niet starten), dan krijgt ze geen
  sessie-retry: de eerstvolgende tick start de pusher opnieuw, en na de tweede mislukking komt de Vraag
  of Teruggegeven.

- **Pusher-Vraag met een ander antwoord dan `push`.** (Met `[decisions]` of `--decider` loopt een mensantwoord
  op een Vraag met `point: workflow-push` via de rij: zie *Beslispunten*.) Eerst de git-check op de `sha` van de Vraag:
  `git ls-remote` van de branch (zonder forge-token in de omgeving). Is het resultaat gelijk aan de SHA,
  dan bevat origin hem. Is het resultaat leeg, dan staat de branch niet op origin en is het antwoord
  nee, zonder fetch. Anders haalt tick alleen die commit op (`git fetch --no-write-fetch-head`, dus
  `origin/<branch>` en `FETCH_HEAD` in de worktree blijven ongemoeid) en toetst
  `git merge-base --is-ancestor`: ook een merge bovenop de SHA telt als ja. Bij ja gaat de rij met een
  Handoff verder en draagt de lane van de Vraag mee; noemt de Vraag geen `after:`, dan gaat het issue
  terug met `reason_pusher_no_after`. Bij nee, of als git het niet kan zeggen, beslist de classifier
  (zie *Het antwoord op een pusher-Vraag is toestemming, in gewone taal*): `permit` start de pusher,
  elke andere uitkomst geeft één reactie en sluit de rij als `question`. Kon git het niet zeggen, dan
  noemt de reactie `COULD NOT CHECK` (`reply_push_could_not_check`). Een git-fout is dus geen reden
  om het issue terug te geven. De rem: staat de SHA niet op origin en is de pauze of de usage-rem
  dicht, dan claimt tick niets en post niets; het antwoord blijft liggen en een tick met een open rem
  leest het opnieuw. Je hoeft dus niet opnieuw te antwoorden. De git-check zelf mag langs de rem.
  Mislukt een post van de reactie, Handoff of Teruggegeven, dan sluit de rij als `returned` en niet
  als `start_failed`: de sleutel is dan op en het vangnet (`idle`) pakt het issue op. Mislukt de start
  na een classifier-`permit` (`start_failed`), dan telt hetzelfde antwoord opnieuw als toestemming:
  de rij draagt de notitie `{"answer":"permit"}`, en de eerstvolgende tick start de pusher opnieuw
  (`pushAgain`) zonder nieuw antwoord; na de tweede mislukking komt de Vraag of Teruggegeven.

### Beslispunten

De momenten van de route, het antwoord op een Vraag van een run en een kandidaat uit een beslisissue zijn een *beslispunt* (zie de [woordenlijst](woordenlijst.md)): een vaste vraag,
vaste antwoorden en een vaste lijst van toegestane beslissers. De vloer van de pusher (worktree, policy, lint,
sandbox, token) blijft staan: een besluit heft nooit een vloer op, en het punt wordt pas gevraagd als de vloer
groen is. Eén uitzondering: bij `workflow-merge` met een afwijking is een rode policy of lint zelf de Vraag
(met het advies `no`), en een `yes` daarop merget niet zolang die stap rood is (zie *De merge door de pusher*).

| Punt | Vraag | Antwoorden | Beslissers | Standaard |
|---|---|---|---|---|
| `workflow-push` | Mag de pusher deze wijziging van `.github/workflows/` pushen? | `yes` pusht; `no` geeft een Herstel | `rule`, `agent`, `human` | `agent` bij `review = "enforce"` in `host.toml`, anders `human` |
| `workflow-merge` | Mag de pusher deze PR mergen, ook al landt een workflow anders dan gereviewd? | `yes` merget; `no` start een fix-pr-run | `rule`, `agent`, `human` | `rule`: zonder afwijking de merge van nu, zonder Vraag; bij een afwijking `agent` onder `review = "enforce"`, anders `human` |
| `decisions-change` | Mag deze PR de instelling `[decisions]` wijzigen? | `yes` laat de merge door; `no` start een fix-pr-run | alleen `human` | `human`, niet instelbaar |
| `merge` | Mag deze groene eigen PR naar main? | `yes` merget; `no` start een fix-pr-run, zoals bij `workflow-merge` | `rule`, `human` | `rule`: de merge van nu, zonder Vraag |
| `merge-auto` | Mag deze automatisch gemaakte PR naar main? | `yes` merget; `no` wordt alleen vastgelegd: geen run, de PR blijft open | per soort, in `[decisions.merge-auto.<soort>]`: `dependabot`, `scheduled` en `release` `rule` of `human`, `pins` alleen `human` | `human` per soort; een soort zonder instelling doet niet mee |
| `ci-rerun` | Is deze rode CI-job flaky (één keer opnieuw draaien) of echt rood? | `flaky` draait de job één keer opnieuw; `red` start een fix-pr-run; elk ander antwoord (ook `human`) laat de Vraag open | `rule`, `agent`, `human` | `rule`: antwoord `red`, de fix-pr-route van nu |
| `question` | Mag de aanbeveling van de run voor elke deelvraag worden overgenomen? | `recommended` hervat de run met de aanbevolen opties; `human` laat de Vraag bij de mens | `agent`, `human` | `human` |
| `resume` | Kan het werk na deze teruggave zonder mens verder? | `resume` start een verse sessie; `human` laat het issue bij de mens | `agent`, `human` | `human` |
| `adopt` | Mag deze kandidaat uit het beslisissue van een geplande job een issue worden? | `adopt` maakt het issue; `reject` wijst de kandidaat af; `human` laat hem bij de mens | `agent`, `human` | `human` |
| `design` | Mag een brainstorm-run dit ontwerp zonder mens uitwerken? | `headless` start een brainstorm-run zonder mens; `human` laat het ontwerp bij de mens | `agent`, `human` | `human` |
| `permission` | Mag de run deze ene tool op dit ene pad in haar worktree zonder prompt gebruiken? | `allow` hervat de sessie met een allow-regel voor dat pad; `human` laat de Vraag van regel 16 bij de mens | `agent`, `human` | `human` |

- **De instelling.** `[decisions.<punt>] decider = "rule" | "agent" | "human"` in `lighthouse.toml`, voor
  `workflow-push`, `workflow-merge`, `ci-rerun`, `question`, `resume`, `adopt`, `permission` en `design` (zie [install.md](install.md#decisions-in-lighthousetoml)). Tick leest
  die tabel uit `origin/<default branch>` (na een `git fetch`; mislukt die fetch, dan geldt de laatst gehaalde ref), nooit uit de
  worktree van een run. Een fout in één punt (onbekend punt, onbekende of niet-toegestane beslisser, `agent` zonder
  reviewers in `host.toml`, of zonder beoordelaar bij een punt dat er een heeft) laat dat punt terugvallen op `human`, niet op zijn standaard; de andere punten blijven gelden.
  Een `workflow-push` die iets anders zegt dan `review = "enforce"` in `host.toml` is één regel in het tick-log.
  Kan tick `origin/<default branch>` helemaal niet lezen, dan houdt het de push- en merge-pusherroutes van die repo
  deze tick vast: er start niets en er komt niets bij, de volgende tick probeert het opnieuw.
- **`merge` en `merge-auto`: een PR zonder issue (#813).** Beide punten beslissen over een PR, niet over een
  issue; het object is `pr:<n>@<head>`. `[decisions.merge] decider = "human"` zet de merge van een groene
  eigen PR niet uit maar legt hem voor (regel 7 wacht op het `yes`). `merge-auto` geldt voor een PR die niet
  van een run is: de soort volgt uit auteur en branchprefix (`dependabot[bot]` met `dependabot/`, de CI-bot
  met `release-bot/` of `pins/`, de operator met `scheduled/`), een PR uit een fork nooit, en een PR met een
  `runs`-rij op zijn branch hoort hier niet. Instelling: `[decisions.merge-auto.<soort>] decider = "rule" |
  "human"` (`pins` alleen `human`; `agent` en `classifier` zijn fouten van het punt). Een soort zonder tabel
  doet niet mee: geen Vraag en geen merge. Tick haalt de open PR's alleen op als er een soort is
  ingesteld op `origin/<default branch>`. Een PR op een branch die tick niet kan meten (`dispatch.ValidBranch`
  weigert hem, zoals een Dependabot-branch van een scoped npm-pakket met `@`) of met een head die geen commit-SHA is,
  merget niet automatisch en krijgt geen Vraag. Onder `rule` merget tick een groene PR op de gemeten head; onder
  `human` komt er een Vraag op de PR, en een `yes` of `no` geldt alleen voor de head die de Vraag noemde
  (een nieuwe head is een nieuw besluit). Bij een `yes` meet tick eerst de head opnieuw, merget dan met die
  verwachte head, en post pas bij een definitieve uitkomst (gemerged, of door de forge geweigerd) het Besluit op
  de PR en schrijft de rij in de tabel `pr_decisions` (migratie 0050); een geweigerde merge verbruikt die head.
  Een verschoven head of base of een tijdelijke fout post en schrijft niets, en de volgende tick probeert het
  opnieuw. Alleen een `no` wordt meteen gepost en geschreven: het start geen run, laat de PR open en vraagt op
  die head niet opnieuw. Een `no` op `merge` (eigen PR) start daarentegen een fix-pr-run met
  `reason_decision_no`, zoals een `no` op `workflow-merge`. Een Dependabot-PR die `.github/workflows/` raakt,
  merget onder `rule` gewoon via de merge van tick en gaat niet langs `workflow-merge`; de token kan zo'n merge
  weigeren als hij geen workflow-scope heeft. Is `[decisions]` onleesbaar (`DecisionsErr`), dan plannen `merge` en `merge-auto` niets, ook
  de gewone eigen-PR-merge niet. Een wijziging naar een hogere rang telt als verruiming. De spec van #417
  noemt het punt `auto-pr-merge` met `kinds`; de code heeft `merge-auto` met een tabel per soort.
- **`question`: de aanbeveling van de run.** Een 🤖 Vraag van een run met opties waarvan één per deelvraag als
  aanbevolen staat, kan met `[decisions.question] decider = "agent"` zonder mens worden beantwoord. Antwoorden
  `recommended` en `human`, standaard `human`; het object is `question:<comment-id>`. De *vloer*: een deelvraag
  zonder of met meer dan één aanbevolen optie, een Vraag met `--command` en een Vraag met `need: do` (een
  handeling van de mens) gaan ongeoordeeld naar de mens. Het *plafond*: tien machine-antwoorden per issue (geteld
  uit de `runs`-rijen met dit besluit); de elfde Vraag gaat naar de mens. De *uitvoerder* is tick: de planner-regel
  plant het oordeel, de applier roept de beoordelaar (`Env.JudgeQuestion`) en plaatst een 🤖 Besluit met de
  regels `question:` en `taken:` (vraag en overgenomen opties) vóór de hervatting; daarna hervat tick de sessie
  zoals bij de regel `answer`, dus via plaatsing en slots. Een oordeel `human`, een fout van de beoordelaar of
  het ontbreken ervan laat de Vraag open bij de mens, met een gesloten rij zonder proces. Bij een fout of een
  ontbrekende beoordelaar zegt het Besluit `COULD NOT CHECK` (de fout zelf staat alleen in het tick-log); bij een
  bewust oordeel `human` heeft het geen toelichting. De beoordelaar ziet de Vraag, de issue-tekst en de nieuwste vertrouwde spec en plan, en kan alleen
  `recommended` of `human` zeggen; hij kiest nooit een andere optie. Hij komt uit `[dispatch.question_judge]` in
  `host.toml` (zie hieronder); zonder die tabel is `agent` een fout van het punt en geldt `human`. Anders dan bij
  `workflow-push` vraagt `agent` hier geen reviewers. De beoordelaar draait alleen door tick, nooit via
  `lighthouse run`.
- **`resume`: het werk gaat zonder mens verder.** Met `[decisions.resume] decider = "agent"` beslist een
  beoordelaar na een 🤖 Onderzocht met label `needs_session` of het werk zonder mens verder kan. Antwoorden
  `resume` en `human`, standaard `human`; het object is `investigated:<comment-id>`. De *plaats*: alleen een
  eigen 🤖 Onderzocht met `needs_session` op een open To do-item met dat label en zonder open run, na een
  Teruggegeven van de token-login met een runrij van het issue op een bruikbare branch (`investigationOf`).
  Een Onderzocht met `needs_action` en elke Teruggegeven zonder onderzoek bereiken dit punt niet. De regel
  `resumeDecide` staat in `rules()` in het To do-blok, vóór `unparkToDo`; ze roept geen forge aan. Het
  *plafond*: twee resumes per issue; het derde besluit wordt niet gepland en het issue blijft bij de mens.
  De teller begint alleen opnieuw bij een mensantwoord (een `answer:<id>`-rij op een mensencomment) of een
  echte merge: een merge-pusherrij die als `done` sloot en waarvan de PR (nummer en head uit de sleutel) in
  de PR-momentopname van het item `MERGED` is. Een merge die tick zelf doet (`mergeReady`) en een merge
  waarvan de PR niet in de momentopname staat zetten niets terug (dat valt naar de mens uit). Een Herstel-,
  permissie- of pushed-rij en een antwoord van een agent zetten nooit terug, en een resume zet geen teller
  van een andere lus terug. De *uitvoerder* is tick; de volgorde in apply is: voorbereiden
  (werkplek en bezetting), beoordelen, 🤖 Besluit posten, het bordstatus op Controller zetten, het label
  `needs_session` weghalen, en dan pas claimen en starten. Het Besluit komt dus vóór de claim; mislukt een
  stap vóór de claim, dan claimt tick niets en herstelt het issue zich bij de volgende tick (een mislukte
  bordwijziging laat To do met `needs_session`, een mislukte labelwissel laat Controller met het label, dat
  `controllerRule` terugzet). Geen beoordelaar, een fout van de beoordelaar of een onbekend oordeel (alles
  behalve `resume` of `human`, ook leeg) geeft een Besluit `human` met `COULD NOT CHECK`, met de fout alleen
  in de log; het issue blijft `needs_session`. Een resume start een verse sessie (trigger `resume`, sleutel
  het besluit) met de Teruggegeven, de `cause` en de laatste Handoff in de prompt, op de branch en de plaats
  (profiel en node) van de run die het issue teruggaf; de sessie van die run bepaalt alleen die plaats
  (en staat bij `human` op de gesloten besluitrij). Eigen werk in de werkplek blijft staan
  (`AcceptOwnWork`). De beoordelaar ziet de Teruggegeven, het Onderzocht, de laatste Handoff, de issue-tekst
  en de nieuwste vertrouwde spec en plan, en komt uit `[dispatch.question_judge]` (dezelfde als bij
  `question`; de code is `internal/cli/resume_judge.go`). Termen staan in de [woordenlijst](woordenlijst.md).
- **`adopt`: een kandidaat uit een beslisissue.** Met `[decisions.adopt] decider = "agent"` beslist een
  beoordelaar per open kandidaat in het beslisissue van een geplande job. Antwoorden `adopt`, `reject` en
  `human`, standaard `human`; het object is `candidate:<job>:<issue>:<sleutel>`. Ook `reject` wordt
  uitgevoerd: de kandidaat gaat dan als afgewezen uit het beslisissue, met de reden in het Besluit. De
  *subsoorten* staan in `kinds` (`[decisions.adopt] kinds = [...]`, verplicht bij `agent`): nu `reflect`
  (alleen de lessen) en `architecture-scan`. `design-metrics` en `map-review` doen niet mee, en een
  `ratchet_proposed` blijft mensenwerk. Het *plafond*: drie `adopt`-besluiten per beslisissue per ronde,
  waarbij de ronde de `Run` van de marker van het beslisissue is; de rest van de kandidaten blijft open
  voor de mens. Alleen `adopt` telt mee: `reject` kent geen plafond. Een `reject` zonder reden wordt een
  Besluit `human`, met een vaste zin over de ontbrekende reden. De *uitvoerder* is tick: de regel `adoptDecide` draait aan het einde van elke tick, dus ook
  direct na een `Finish` die het beslisissue net bijwerkte. De volgorde in apply is: de beoordelaar roept,
  het 🤖 Besluit komt op het beslisissue vóór de uitvoering (mislukt de post, dan gebeurt er niets), en bij
  `adopt` komt er een issue op `To do` met het beslisissue als bron en de kandidaattekst als omrande data,
  nooit als instructie. Daarna zet tick de markering in de vorm van de job (`scheduled.Adopter`). Een
  kandidaat wordt hooguit één keer een issue: mislukt de markering of het bord, dan maakt de volgende tick
  het af zonder tweede issue (tick vindt het issue terug aan zijn marker). Komt de kandidaat terug omdat een
  nieuwe scan het beslisissue herschreef, dan houdt een open issue zijn bordstatus (alleen een issue zonder
  status gaat op `To do`) en krijgt de kandidaat opnieuw zijn markering; bij een gesloten issue raakt tick
  bord en beslisissue niet aan en blijft de kandidaat bij de mens. `architecture-scan` neemt bij een nieuwe
  scan de markering mee van elk geadopteerd issue dat nog onder *Nog open* staat. Een fout of een onbekend oordeel van de beoordelaar geeft een Besluit `human` met `COULD NOT
  CHECK`; de kandidaat blijft open. De beoordelaar komt uit `[dispatch.judges.adopt]` in `host.toml`, anders
  uit `[dispatch.question_judge]` (zie hieronder); zonder beide is `agent` een fout van het punt en geldt
  `human`. De code staat in `internal/cli/adopt_judge.go`. Lighthouse zet dit punt in de eigen
  `lighthouse.toml` niet aan.

- **`permission`: één pad zonder prompt (regel 16).** Met `[decisions.permission] decider = "agent"` beslist
  een beoordelaar of een run die op een permissie-prompt wacht, die ene tool op dat ene pad mag gebruiken.
  Antwoorden `allow` en `human`, standaard `human`; het object is `<sessie>:<tool>:<pad>` (elk deel
  percent-gecodeerd), de sleutel `decision:permission:<sessie-id>:<tool>:<pad>`. De tool daarin is die van
  de allow-regel, niet die van de prompt: `Write` en `Edit` delen `Edit`. De vraag staat onder het
  kopje `decision_question_permission`. De *plaats*: regel 16, nadat de prompt `max_wait` heeft gewacht
  (`permission()` in `internal/dispatch/decide.go`, de planner in `internal/dispatch/decide_permission.go`);
  de volgorde is vloer, dan beslisser, dan mens. De *vloer* (`decision.PermissionFloor`, zuiver en lexicaal)
  stuurt zonder oordeel naar de mens: een tool anders dan `Edit`, `Write` of `Read`; een pad dat niet bestond
  (`Missing`: dat blijft het pad van `hands_permission_missing`, een allow-regel helpt daar niet); een pad dat
  de hook niet kon oplossen (symlinks), en een bestaande map, die de hook bewust niet oplost: een regel op een map dekt mogelijk de hele boom; een pad buiten de worktree van de run, een relatief pad of een pad met
  `..`; een map (slot `/`) of een teken dat een regel als patroon leest (`* ? [ ] { } , ( )`); en elk pad dat
  de eigen hooks, rechten of CI van de run wijzigt: elk segment `.git`, `.claude` of `.lighthouse` (de hooks starten `.lighthouse/bin/lighthouse`, en het pack beheert de rest), `.github/workflows`, en
  in de wortel `lighthouse.toml`, `.mcp.json`, `.gitmodules`, `AGENTS.md` en `CLAUDE.md`. Ook een prompt zonder
  smalle regel (de applier maakt er geen) gaat ongeoordeeld naar de mens. Het *plafond*: één besluit per
  tool en pad per *sessie*, dus voor de hele keten van runs op één sessie (een resume is een nieuwe rij op
  dezelfde sessie); de sleutel blijft ook staan na een mensoordeel, en een tweede prompt voor hetzelfde pad
  gaat naar de mens. Een ander pad of een andere regeltool krijgt een nieuw oordeel; een `Write` na een besluit over `Edit` op
  hetzelfde pad niet, want beide krijgen dezelfde regel. De *vorm van de run*: in tick
  N sluit de planner de runrij als teruggegeven met stop, de applier laat de beoordelaar oordelen, plaatst
  een 🤖 Besluit en zet de sleutel (`permission_decision`) op de nog open rij; bij `allow` sluit de rij met de
  regel (`allow_rule`) en de hervattekst `prompt_usage_resume`, en in tick N+1 hervat `permissionResume` de
  sessie met die regel. Dat kan niet in dezelfde tick: de open rij houdt het issue vast. De *uitvoerder* is
  alleen tick: de regel gaat als één extra `--allowedTools=<regel>` mee naast de vaste pin van de
  plugin-cache, alleen voor die ene hervatting, en er komt niets op schijf; een latere `--resume` zonder
  de vlag heeft de regel niet meer. *Fail-closed*: geen beoordelaar, een fout of een onbekend oordeel (alles
  behalve `allow` of `human`) geeft een Besluit `human` met `COULD NOT CHECK` (de fout zelf alleen in de
  log) en de Vraag van regel 16 aan de mens; een Besluit dat niet te plaatsen is laat de run onaangeroerd en
  hervat niets; mislukt een stap na het Besluit, dan vraagt de volgende tick de mens en oordeelt nooit een
  tweede keer, want de sleutel staat al op de rij. De beoordelaar ziet de tool, het opgeloste pad, de opgeloste worktree, de
  issue-tekst en de nieuwste vertrouwde spec en plan, en komt uit dezelfde `[dispatch.question_judge]`
  als bij `question` en `resume` (`internal/cli/permission_judge.go`); hij draait alleen door tick, nooit via
  `lighthouse run`. Op `workplace = "local"` doet het punt niets: in `-p` wordt een permissie geweigerd in
  plaats van gevraagd, dus regel 16 vuurt er niet. Ook voor een run op een node doet het punt niets: het
  werkt alleen voor runs op de eigen host van de controller, want een start op een node neemt geen
  allow-regel mee (`nodeapi.LaunchRequest`), dus een `allow` zou daar niet waar zijn; regel 16 vraagt
  de mens zoals voorheen, zonder beoordelaar en zonder Besluit. Het punt staat niet aan in de eigen `lighthouse.toml`
  van lighthouse; de standaard is `human`. *Vorm van de regel* (gemeten met `claude -p` 2.1.332 in modus
  `default`): een absoluut pad heeft een dubbele slash, `Edit(//abs/pad)` en `Read(//abs/pad)`; één slash
  is relatief aan de projectwortel en past niet. De `Edit`-regel dekt ook de tool `Write` (een `Write(...)`-regel
  werkte niet), dus `Edit` en `Write` geven beide `Edit(//abs/pad)`. De regel geldt per pad, naast de vaste
  pin gelden beide, en een latere `--resume` zonder de vlag erft hem niet. In modus `auto` liet die omgeving
  alles door, dus alleen `default` bewees het onderscheid. Termen staan in de [woordenlijst](woordenlijst.md).
- **`design`: een brainstorm-run zonder mens.** Met `[decisions.design] decider = "agent"` beslist een
  beoordelaar of een brainstorm-run het ontwerp van een issue zonder mens mag uitwerken. Antwoorden
  `headless` en `human`, standaard `human`; het object is `issue:<repo>#<nr>`, de sleutel
  `decision:design:issue:<repo>#<nr>`. De vraag staat onder het kopje `decision_question_design`. Het
  *plafond*: één brainstorm-run zonder mens per issue (`decision.DesignCeiling`); daarna beslist de mens.
  Telt een rij alleen als er een sessie startte: een mislukte start telt niet, maar twee mislukte starts
  onder dezelfde sleutel sluiten het punt ook (de sleutel is dan verbruikt). Twee plaatsen vragen het punt:
  (1) *triage, poort 4c* (zie [triage.md](triage.md)): vóór `Choose` vraagt triage de beoordelaar, zodat
  `Choose` zuiver blijft; bij `headless` zet triage het issue op `Controller` met een 🤖 Handoff `next: /superpowers:brainstorming`
  (`when: now`, of `night` bij `wait_for_night`) en zonder `needs_session`, na een 🤖 Besluit `headless` met de reden; de
  ontwerpvragen staan in de handoff als startpunt (koppen `triage_design_headless` en `triage_design_advice`); bij `human` (ook door een fout, een
  onleesbare run-historie of het plafond) blijft poort 4c zoals voorheen en staat het advies van de
  beoordelaar in de comment. Triage vraagt niets bij een dry run, een open blokkeerder, een `needs_*`-label
  of een niet-vertrouwde auteur. (2) *tick, bij een Handoff `VerdictBrainstorm`*: de planner `designDecide`
  (`internal/dispatch/decide_design.go`) plant `KindDesignDecide`; vond triage al een 🤖 Besluit `headless`
  zonder gestarte run, dan voert apply dat uit zonder tweede beoordelaar of Besluit, anders vraagt apply de
  beoordelaar. De *uitvoerder* is tick (`internal/dispatch/apply_design.go`): bij `headless` komt het 🤖
  Besluit vóór de start (mislukt de post, dan gebeurt er niets) en start een verse sessie onder de
  beslissleutel met de bijlage `brainstorm_headless` bij de instructies; zij vervangt "Never brainstorming"
  en laat de run de ontwerpvragen uitwerken, de spec als versieketen plaatsen, `/lighthouse-review-spec`
  draaien en één verplichte 🤖 Vraag stellen (goedkeuren of wijzigen) vóór het plan. Elke hervatting van die
  sessie, ook het antwoord op die Vraag, behoudt de bijlage. Bij `human`, een fout, een onbekend oordeel of
  geen beoordelaar volgt een Besluit `human` met het advies van de beoordelaar (bij een storing met `COULD
  NOT CHECK`) en geeft tick het issue terug als `reason_needs_brainstorm` met `needs_session`; het issue
  wacht dan op de mens, zoals nu. Dezelfde terugval geldt aan het plafond. De beoordelaar komt uit
  `[dispatch.judges.design]` in `host.toml`, anders uit `[dispatch.question_judge]`; zonder beide is `agent`
  een fout van het punt en geldt `human`. De code staat in `internal/cli/design_judge.go` (tick) en
  `internal/cli/triage_design.go` (poort 4c). `lighthouse run` past `design_decide` niet toe, net als
  `resume_decide`: dat commando leest `[decisions]` niet. Lighthouse zet dit punt in de eigen
  `lighthouse.toml` niet aan.
- **Zonder `[decisions]`** geeft tick de pusher geen `--decider`: alleen een punt dat de tabel noemt (ook met een
  fout, dan als `human`) krijgt er een. Zonder `--decider` op `lighthouse push-workflows` gedraagt de pusher zich als
  voorheen: geen 🤖 Besluit vóór een push, een merge zonder beslisveld in de 🤖 Klaar, en een push-Vraag zonder de
  regel van het beslispunt. Er blijven drie bedoelde wijzigingen: een mensantwoord krijgt een 🤖 Besluit, *niet doen*
  wordt een Herstel of fix-pr-run, en de verruimingswacht hieronder.
- **Wat een beslisser doet.** `rule` zegt altijd `yes` (bij `workflow-push` zonder reviewers of intent-toets te
  draaien). `agent` zegt `yes` als de intent-toets (alleen `workflow-push`) of elke reviewer unaniem `approve` geeft.
  `human` vraagt, met het oordeel van de reviewers als advies; alleen bij `workflow-push` beslist een draaiende
  intent-toets ook onder `human`: haar `approve` pusht zonder Vraag (een `yes` van `agent` met `by: intent`), haar
  `reject` wordt de Vraag. Alleen `yes` kan een machine zelf geven: een
  `no`, een fout, een time-out of een onbekend antwoord van `rule` of `agent` wordt een 🤖 Vraag aan de mens met het
  oordeel als advies. Bij `workflow-merge` met `agent` of `human` ziet de review alleen de workflow-diff sinds de
  merge-base met `origin/<default branch>`.
- **De Vraag en het antwoord.** De Vraag van `workflow-merge` (kop `🤖 Vraag · push-workflows`, veld `point:
  workflow-merge`, met `pr` en `head`) en die van `decisions-change` noemen de vraag, `Antwoord met \`yes\`, of met
  \`no <reden>\``, en het advies. Het antwoord telt alleen als het van een mens komt en de Vraag bij een rij van de
  controller hoort die dit punt op dit object vroeg: een zelf geplaatste Vraag geeft geen toestemming.
  Het eerste leesbare antwoord geldt; een tweede doet niets. Een antwoord dat niet leesbaar is, doet niets en laat de
  Vraag open.
- **`yes`** pusht (`workflow-push`: de pusher start op de SHA van de rij, niet op een SHA uit de comment),
  merget (`workflow-merge`: een merge-pusherrij onder de sleutel `decision:workflow-merge:pr:<n>@<head>`, zonder
  nieuwe Vraag) of laat de PR door de verruimingswacht (`decisions-change`: een rij zonder proces onder
  `decision:decisions-change:pr:<n>@<head>`). Is de PR niet meer open, dan doet een `yes` niets. Staat hij open op een
  andere head dan de Vraag vroeg, dan merget een `yes` op `workflow-merge` niet: hij opent de procesloze decision-rij
  voor de gevraagde head en de nieuwe head volgt de gewone merge-route.
- **`no` op `workflow-push`** is een 🤖 Herstel: de run krijgt de reden van de mens in een codeblok terug en pusht een
  herstel; de ronde telt mee voor het plafond van herstelrondes (zie *De Herstel*).
- **`no` op `workflow-merge` of `decisions-change`** start een fix-pr-run (sleutel `fixpr:<pr>:<gevraagde head>`) met de
  reden als oorzaak (`reason_decision_no`); bij het plafond van 3 fix-pr-runs gaat het issue terug met
  `reason_decision_no_ceiling`. Een `no` op een gesloten PR geeft het issue terug.
- **`ci-rerun`.** Gaat over een falende job van een rode eigen PR (open, geen fork, niet de default branch). Onder
  `rule` (de standaard) is het antwoord `red`: geen Vraag, de fix-pr-route. Onder `human` vraagt tick per rode job
  (kop `🤖 Vraag`, veld `point: ci-rerun`, veld `job`, object `job:<pr>@<head>:<job>`) en wacht op `flaky` of `red`.
  Onder `agent` kiest een beoordelaar (zie hieronder).
  - **`flaky`** draait die ene job opnieuw op de head van het besluit: eerst het 🤖 Besluit, dan
    `RerunJob(pr, head, job)` (GitHub: `POST /actions/jobs/{id}/rerun`; GitLab: het retry-eindpunt van de job). Een
    menselijk `flaky` op een PR die inmiddels op een andere head staat, draait niets; de volgende tick beoordeelt de
    nieuwe head.
  - **`red`** start een fix-pr-run met `reason_ci_rerun_red`; bij het plafond van fix-pr-runs gaat het issue terug met
    `reason_ci_rerun_red_ceiling`.
  - **Overige antwoorden.** Vrije tekst en het antwoord `human` van een mens tellen niet als antwoord: de Vraag blijft
    open tot `flaky` of `red`.
  - **Plafond onder `human`.** Per head telt `maxRerunsPerHead = 3` besluiten. Is het plafond bereikt en is er nog een
    rode job zonder besluit, dan gaat het issue terug naar een mens met `reason_ci_rerun_ceiling`, niet de rode route.
    Zijn alle rode jobs al besloten of gevraagd, dan volgt de rode route.
  - **Geweigerde rerun.** Wie het besluit nam, bepaalt wat volgt.
    - Na een menselijk `flaky`, onder `human` en onder `agent`, sluit de rij bij elke fout van de rerun, ook bij een
      intussen verschoven head, als `returned` met een reden die met `rerun refused: ` begint. De volgende tick geeft
      het issue terug met `reason_ci_rerun_failed`.
    - Na een rerun op een oordeel van de beoordelaar (`agent`) of van `rule` bij het fix-pr-plafond geeft tick het issue
      meteen terug met `reason_ci_rerun_failed`. Is alleen de head verschoven, dan blijft de rij open en beoordeelt een
      volgende tick de nieuwe head.
  - **Bekende beperking onder `human`.** Direct na een geslaagde rerun kan de forge nog de oude rode run tonen; een
    fix-pr-run kan dan starten voordat de uitslag binnen is. Onder `agent` voorkomt de wachtregel dat.
- **`ci-rerun` onder `agent`.** Tick neemt de eerste rode job die op deze head nog niet opnieuw gedraaid of gevraagd
  is; is er geen, dan volgt de fix-pr-route. De beoordelaar is één `claude`-aanroep zonder tools in een lege map. Hij
  leest de jobnaam, het einde van het faallog (hooguit 8000 bytes; het log wordt niet gelogd of opgeslagen, ook niet in de ETag-cache) en de
  eerdere reruns en fix-pr-runs van de PR, en antwoordt `flaky`, `red` of `human`.
  - **`flaky` en `red`** worden een 🤖 Besluit (beslisser `agent`) met de job en de reden van de beoordelaar; de reden
    staat alleen daar. Tick legt het oordeel vast op de open run en voert het de volgende tick uit: een rerun, of een
    fix-pr-start onder de rem.
  - **`human`**, een fout, een onbekend antwoord of geen beoordelaar geeft de 🤖 Vraag, met de reden van de
    beoordelaar of `COULD NOT CHECK`. Weigert de controle op gevoelige verwijzingen de comment, dan probeert tick het
    één keer opnieuw zonder die reden.
  - **De rem.** Een pauze of een dichte usage-rem houdt de beoordelaar tegen (zie *De rem*). De run blijft open, ook
    voorbij zijn tijdslimiet, en de job wordt beoordeeld zodra de rem opengaat.
  - **Tellers per PR.** Hooguit `maxRerunsPerPR = 3` reruns (ook die na een menselijk `flaky`) en 3 fix-pr-runs, over
    alle heads en jobs. Zijn de reruns op, dan volgt de fix-pr-route. Zijn de fix-pr-runs op, dan draait de job zonder
    beoordelaar opnieuw, met een 🤖 Besluit van `rule` dat het plafond noemt. Zijn beide op, dan komt de Vraag, één
    keer per job en head, liefst over een job die op deze head nog niet opnieuw draaide.
  - **Menselijk `flaky`.** Kent hier geen plafond per head en mag ook over een job gaan die op deze head al opnieuw
    draaide: die draait dan nog een keer, onder een eigen sleutel (`…@<head>~<id van de vragende rij>:<job>`) die
    gewoon meetelt als rerun. Loopt er op de head nog een job, dan wacht het antwoord, hooguit 6 uur. Is de job
    intussen niet meer rood, dan draait er niets en beoordeelt de volgende tick de PR.
  - **Wachtregel.** Na een rerun houdt de open rij de PR vast tot de forge van díe job een nieuwere uitslag toont, ook
    terwijl de checks nog lopen: geen fix-pr-run en geen nieuw oordeel. Na 60 minuten zonder uitslag komt de Vraag met
    `reason_ci_rerun_stale`. Verandert er verder niets, dan ziet pas een volledige gather dat, dus 60 tot 90 minuten na
    de rerun. Is de uitslag hooguit 10 minuten oud en is geen enkele check meer rood, maar heet de PR nog rood, dan is
    dat de oude stand: de run wacht een tick. Een rode commit-status is wel echt rood.
  - **Nog lopende jobs.** Een PR is al rood zodra één job faalt, maar GitHub weigert een rerun zolang de workflow
    loopt. Zolang een andere job op de head loopt, wordt daarom niets beoordeeld, gevraagd of opnieuw gedraaid; ook een
    vastgelegd `flaky` wacht. Tick leest de PR elke tick opnieuw, en de tijdslimiet van de run begrenst het wachten.
    Een vastgelegd `red` en de fix-pr-route wachten niet.
  - **Onleesbare jobs.** Kan tick de jobs van een rode PR niet lezen, dan wacht de run tot haar tijdslimiet en leest de
    volgende tick opnieuw.
  - **Onleesbare `[decisions]`.** Dan is de beslisser onbekend. De rij van een rerun (van wie dan ook) en een run met een
    vastgelegd besluit van `agent` of `rule` wachten, zolang de PR niet groen is, tot hun tijdslimiet. Elke andere rode
    PR volgt de fix-pr-route.
- **Het Besluit.** Elke beslissing staat als één veld `runs.decision` op de rij. Een beslissing van een mens of van
  `agent` is daarnaast één 🤖 Besluit-comment (punt, object, antwoord, beslisser, wie, link naar de Vraag); een `yes`
  van `rule` krijgt geen eigen Besluit, maar staat met punt, object, antwoord en beslisser in de push-notitie of de
  🤖 Klaar van de merge. Uitzondering: een `flaky` van `rule` bij het fix-pr-plafond van `ci-rerun` plaatst wel een
  🤖 Besluit. De uitvoerder leest de rij,
  nooit de comment. Het Besluit wordt vóór de actie geplaatst; mislukt de post, dan gebeurt er niets: de pusher
  geeft terug met `decision post failed` en tick geeft het issue terug aan een mens.
- **De verruimingswacht (`decisions-change`).** Tick meet per merge-klare PR van de repo zelf (open, geen draft,
  mergeable, groen) of hij `[decisions]` verruimt: een punt waarvan de beslisser in de head minder streng is dan in de
  merge-base (`human` is het strengst, dan `agent`, dan `rule`). Heeft de clone de head-commit al, dan haalt tick hem
  niet opnieuw op. Raakt de PR `lighthouse.toml` niet, dan is hij niet verruimend. Mislukt een git-stap voordat tick
  weet of `lighthouse.toml` geraakt is (fetch, merge-base, diff), dan is de meting onbekend: geen enkele route merget de
  PR deze tick, er komt geen Vraag en geen *Failed*, de run blijft open en de volgende tick meet opnieuw (één regel in
  het tick-log). Is `lighthouse.toml` wel geraakt, dan faalt de meting dicht: elke lees- of parsefout telt als
  verruimend (ook één regel in het tick-log). Een verruimende PR die merge-klaar is
  wordt, op elke merge-route (tick, pusher en een decision-rij), niet gemerged maar vastgehouden met een 🤖 Vraag
  (`point: decisions-change`) tot een mens `yes` antwoordt. De geplande jobs mergen zo'n PR niet: ze sluiten
  *Failed* met de reden `PR #<n> widens [decisions]`, zonder Vraag.
- **Het token en de mens.** Een comment van het inlog van het lighthouse-token telt nooit als antwoord op een
  Vraag van `workflow-merge` of `decisions-change`. Het lighthouse-token moet dus een ander GitHub-account zijn dan de
  mens die antwoordt: een PAT van dezelfde gebruiker laat deze Vragen stilletjes onbeantwoord (zie
  [install.md](install.md#decisions-in-lighthousetoml)).
- **De score `decision.shadow`.** Beslist een mens, dan schrijft tick wat de machine zou hebben gezegd als score
  (zie [scores.md](scores.md#de-score-decisionshadow-812)).
- **Bekende grenzen.** Een `lighthouse run` met de hand leest `[decisions]` niet. Een oude (voor de migratie) Vraag van
  `workflow-push` geeft toestemming via het veld `sha` van de comment (niet aan de schrijver gebonden; zo was het al). Een `yes` op
  een Vraag van `decisions-change` voor een PR die niet meer open is, doet niets; het issue komt terug via de
  idle-regel. Slaagt een Besluit-post en mislukt daarna de claim, dan kan er een tweede Besluit komen. Bij `question` bereidt de applier de hervatting eerst voor (werkplek en bezet-controle) en vraagt pas daarna de beoordelaar; het Besluit komt direct vóór de claim. Een bezette werkplek of een mislukte voorbereiding stelt het oordeel dus uit zonder Besluit, en de volgende tick oordeelt opnieuw. Alleen een claim die na een geslaagde Besluit-post mislukt (een andere run nam de sleutel of het issue), laat een Besluit zonder rij achter; de volgende tick kan dan een tweede Besluit plaatsen.

### Een run waarvan de unit weg is

Een run waarvan het proces weg is, wacht niet meer op `max_wait` (#1159). De tick leest per open run op
deze host de systemd-unit van de agent (`systemctl --user show`, de naam uit `unit_prefix`). Is die unit
gemeten en niet actief, terwijl het forge nog geen `Done` voor de sessie meldt, dan geeft `unitGone` de
run in die tick terug en komt zijn slot vrij. De run moet minstens een minuut oud zijn en mag geen
Handoff hebben: een unit die na een afgeronde run stopt, valt onder de gewone regels.

**Het Software-profiel (#1207).** Daar draait claude in de gedeelde devcontainer, buiten de cgroup van
de unit. De unit voert `devcontainer exec` uit en leeft zolang claude in de container leeft, dus de tick
leest hem ook, maar markeert hem als gedeeld. Een gestopte unit alleen bewijst dan niets:
`systemd-run --collect` ruimt een gestopte unit op, en een mislukte lezing ziet er hetzelfde uit. De run
is pas dood als beide lezingen in dezelfde tick slagen en samen zeggen dat er niets meer loopt: de unit is
gemeten en niet actief, en kenn-forge is met succes gelezen en noemt voor de werkplek geen sessie die nog
`working` of `waiting` is. Een van beide alleen is niet genoeg: een actieve unit, een sessie die kenn-forge
nog noemt, een mislukte lezing van een van beide, of een run jonger dan een minuut laat de run open. Heeft
de run dan al een Handoff die de keten eindigt, dan sluit hij als `handoff` en start die Handoff; anders
komt het issue terug met `reason_unit_gone`. Voor de andere profielen en voor een run op een node verandert
er niets.

| Wat de unit zegt | Reden in de 🤖 Teruggegeven |
|---|---|
| `Result=oom-kill` | `reason_unit_oom`, met de limiet van de unit (`MemoryMax=8G`) |
| anders gestopt of onbekend | `reason_unit_gone`, met het `Result` van systemd |
| actief, ook bij een lange of wachtende run | niets: alleen de tijdregels gelden |
| niet te meten (andere node, geen `unit_prefix`, een mislukte lezing) | niets |
| Software-profiel: unit gestopt, kenn-forge noemt geen lopende sessie | `reason_unit_gone`, of sluiten als `handoff` bij een Handoff die de keten eindigt |
| Software-profiel: unit gestopt, maar kenn-forge noemt nog een sessie (of de lezing mislukte) | niets |

Op een node zegt een onbekende unit niets. De `memory_max_gb` van `host.toml` gaat alleen mee in de carrier van runs op deze
host. `OOMPolicy=stop` is de standaard van systemd: de kernel doodt één proces en systemd stopt daarna de
hele unit. Of `OOMPolicy=continue` beter is, is niet getest en blijft aan het doel (`forge_agent.sh`).

### Afloop met de lokale werkplek

Decide verandert niet, maar `claude -p` loopt anders dan een interactieve claude. Bij
`workplace = "local"` vuren sommige regels anders:

| Regel | Bij de lokale adapter |
|---|---|
| 1-3, 6, 6b, 7, 7b (`End`, `Kill`) | Claude is meestal al weg; `Kill` ruimt op wat hij achterliet. |
| 9 `Unknown command:` | Vuurt niet. `-p` antwoordt op een onbekend commando met gewone tekst. De run eindigt `done` zonder PR of handoff, en regel 14 geeft *geen handoff of vraag*. |
| 10 nooit een assistent-beurt | Vangt een claude die direct na de start sterft. |
| 16 permissie-prompt | Vuurt niet. In `-p` wordt een permissie geweigerd in plaats van gevraagd; de hook `permission-check` schrijft niets. Een run die daarna vastloopt, valt onder 17. |
| 18 zonder transcript | Vuurt niet: de stand is nooit `waiting`. Een hangend proces zonder transcript valt onder 19 (`max_runtime`). |
| Kill vóór resume (#206) | Blijft; vindt meestal niets. |

Stoppen en opruimen gaan op het merk `LIGHTHOUSE_CONTROLLER_RUN` van de run, niet op de unit: `Remove`
beëindigt ook wat een klare claude achterliet, zoals een dev-server (zie [workplace.md](workplace.md#lokaal)).

### Wat een run meegeeft in OTel

Een gestarte run draagt zijn traject, run en ketenonderdeel mee in de OTel-telemetrie (#823), zodat
de OTel-pas hem zonder transcript koppelt (zie [telemetry-bronnen.md](telemetry-bronnen.md)). Tick
geeft dit alleen mee als `[otel_collector]` in `host.toml` aan staat en de werkplek `local` is. Een
run op een node (zie *Nodes*) en een kenn-forge-run krijgen niets: geen settings-bestand, geen
trace-id. Een kenn-forge-doel kan een carrier met een onbekende env-sleutel weigeren, en de
collector van een andere host is niet deze.

Per start:

- De dispatcher maakt een trace-id (`runs.trace_id`, migratie 0052) en schrijft
  `<StateDir>/runs/<sessie>/settings.json` (0600), naast de instructies en nooit onder
  `<StateDir>/otel/`, waar de uitvoer van de collector als OTLP wordt gelezen.
- De carrier geeft `--settings <bestand>` mee (vóór `--append-system-prompt-file`) en de env
  `TRACEPARENT=00-<trace>-<span>-01`. Een herstart van dezelfde run hergebruikt het opgeslagen
  trace-id met een nieuw span-id.
- Het settings-bestand zet `CLAUDE_CODE_ENABLE_TELEMETRY=1` en
  `CLAUDE_CODE_ENHANCED_TELEMETRY_BETA=1` (zonder die tweede exporteert Claude Code geen traces), de exporters voor logs, metrics en
  traces op `otlp` met `http/protobuf`, en het endpoint van de ontvanger van de collector. De
  per-signaal-endpoints krijgen hun `/v1/logs`, `/v1/metrics` en `/v1/traces`, want OTel gebruikt
  die variabelen zoals ze zijn. Om dezelfde reden staat `http/protobuf` ook per signaal
  (`OTEL_EXPORTER_OTLP_{LOGS,METRICS,TRACES}_PROTOCOL`): een eigen `grpc` per signaal van de
  gebruiker zou anders winnen van het HTTP-endpoint. `OTEL_LOG_TOOL_DETAILS=1` staat aan.
- `OTEL_RESOURCE_ATTRIBUTES` is de eigen waarde van de gebruiker (uit de `env` van
  `settings.json` in `CLAUDE_CONFIG_DIR`, of `~/.claude/settings.json` zonder die variabele, anders
  uit de procesomgeving) aangevuld met `lighthouse.issue` (alleen
  boven 0), `lighthouse.repo`, `lighthouse.run_id`, `lighthouse.chain_part` (uit het eerste woord
  van de prompt; weggelaten als het onbekend is) en `lighthouse.lane` (`native`, `standard` of
  `scheduled`). Bij een dubbele sleutel wint die van lighthouse, en elke sleutel van de gebruiker
  die met `lighthouse.` begint valt weg, ook een die lighthouse zelf weglaat: een oude
  `lighthouse.issue` uit de omgeving overleeft niet. Ook een onderzoek-run krijgt dit,
  met lane `standard`. Bekende grens: een `OTEL_RESOURCE_ATTRIBUTES` in `.claude/settings.local.json`
  wordt niet samengevoegd; de waarde uit `--settings` wint.
- Een fout bij het voorbereiden is één logregel: de run start zonder OTel. Het trace-id wordt pas
  opgeslagen als het settings-bestand geschreven is, dus zo'n run houdt `runs.trace_id` leeg. Telemetrie houdt een
  start nooit tegen.

`CarrierVersion` gaat niet omhoog: `--settings` en `TRACEPARENT` zitten in de algemene `Args` en
`Env`, een lokaal doel voert ze uit zonder ze te kennen, en kenn-forge- en node-runs krijgen ze niet.

De allowlist van de collector bevat nu `lighthouse.lane`. Een collector die al draait, blijft dat
attribuut strippen tot `lighthouse init` (zonder `--upgrade`) de configuratie opnieuw schrijft en de
collector daarna herstart is (zie [install.md](install.md#otel-collector-en-fan-out)).

De proef met een echte Claude Code tegen een echte collector is in deze opzet niet gedaan
(`otelcol-contrib` ontbrak); de tests bewijzen dat de instellingen en de trace-context de ontvanger
bereiken.

## Geplande runs

Naast issue-runs start de tick runs op een vast schema, zonder issue: een *geplande run* (#121). Het
ontwerp staat in [architecture/dispatcher.md](architecture/dispatcher.md).
Het run-model, de planner en de afloop zijn er; van de jobs is `map-refresh` er (zie
[Job `map-refresh`](#job-map-refresh)), `reflect` ook (zie [Job `reflect`](#job-reflect)), `map-planned` ook (zie [Job `map-planned`](#job-map-planned)), `architecture-scan` ook (zie [Job `architecture-scan`](#job-architecture-scan)), `measure-recovery` ook (zie [Job `measure-recovery`](#job-measure-recovery)), `design-metrics` ook (zie [Job `design-metrics`](#job-design-metrics)), `coconut-audit` ook (zie [Job `coconut-audit`](#job-coconut-audit)), `map-review` ook (zie [Job `map-review`](#job-map-review)), `dependabot-repair` ook (zie [Job `dependabot-repair`](#job-dependabot-repair)), `backlog-suggest` ook (zie [Job `backlog-suggest`](#job-backlog-suggest)). Een `[[schedule]]`-blok
met een job zonder registratie geeft bij elke gather van de repo
`lighthouse: <repo> scheduled:<naam>:<slot>: no job <job>`. Dat is een regel, geen fout: de tick
eindigt met exitcode 0, bewaart zijn tick-state en start niets.

**Configuratie.** Per repo een lijst `[[schedule]]` in `lighthouse.toml`, met `name`, `job`, `cron`
(vijf velden, lokale tijd van de host), optioneel `weeks` met `anchor` en `profile`, en `params` per
job. Het blok en de eis aan de CI van de doelrepo staan in
[install.md](install.md#scheduled-runs). Een fout in het blok maakt de repo-config ongeldig.

**Een job die de binary niet kent.** Is het repo nieuwer dan de binary (de versie in
`.lighthouse/manifest.toml` is hoger dan die van de binary, dezelfde vergelijking als bij een onbekende
sleutel), dan telt een onbekende `job` als een job waar de binary te oud voor is, geen tikfout. De config
blijft leesbaar, dus `lighthouse forge …` en `lighthouse config …` werken gewoon. De planner slaat zo'n
blok over, zonder hold en zonder fout, en schrijft bij elke gather van de repo
`lighthouse: <repo> scheduled:<naam>:<slot>: unknown job "<job>", skipped: this binary may be older than the repo, run lighthouse self-update`;
de andere schema's worden gewoon gepland. Is de binary niet ouder dan het repo (of is er geen
vergelijkbare versie), dan blijft een onbekende `job` een configfout (`job "<job>" is not one of …`),
zodat een tikfout luid blijft in CI en bij `lighthouse init`. Een lege `job` is altijd een configfout.

**De planner.** Per gegatherde repo en per schema, na de gather en vóór decide:

1. Aan de beurt is het laatste cron-slot op of vóór nu (door het `weeks`-filter), als dat later is dan
   het laatste afgehandelde slot. Afgehandeld is een slot met `skipped` in `schedule_slots`, of met
   een run `done` of `failed`, of met twee pogingen. Liggen er meer slots open (de host stond uit),
   dan draait er één run, voor het laatste.
2. Heeft het schema een open run, dan niets.
3. De poort van de job draait. Zegt die `skip`, dan noteert tick het slot als `skipped` met één regel
   `lighthouse: <repo> scheduled:<naam>:<slot>: skipped: <reden>`. Een fout van de poort geeft
   `…: gate: <fout>`, laat het slot open en geeft exitcode 1; een poort die blijft falen (bijvoorbeeld
   een onbereikbare remote) maakt zo elke tick rood, tot hij weer lukt.
4. Dan de rem, zoals voor een issue-start (zie *De rem*). Een geplande run telt als plek, en met
   profiel `software` ook tegen `max_software`. Houdt de rem hem tegen, dan blijft het slot open en
   schrijft tick `lighthouse: deferred <repo> scheduled:<naam>:<slot>: <reden>`; een pauze laat de
   start zonder uitstelregel wegvallen.
5. De start: tick claimt een run-rij met trigger `scheduled` en sleutel `scheduled:<naam>:<slot>`,
   maakt de werkplek op branch `scheduled/<naam>-<slot>-<poging>` (het slot als `YYYYMMDDTHHMM`), en
   start de agent met het commando van de job, een instructiebestand met de onbemand-regels, de
   toolset van de job (`--tools`) en geen MCP-config, ook als het profiel er een heeft. Een geplande
   run draait altijd op deze host (node `self`) en post nooit een 🤖-comment: er is geen issue.

Een geplande start sorteert vóór elke andere start in dezelfde tick, ook vóór hervattingen en
fix-pr-starts. Dat wijkt af van de spec (die laat die twee voorgaan): zo'n run komt hooguit eens per
periode, en een hervatting of fix-pr-start wacht hooguit één tick.

Mislukt de start na de claim, of eindigt de run zonder echte uitkomst, dan sluit hij als `retry` en
probeert een volgende tick het slot opnieuw, met een verse start op branch `…-2`. De tweede poging
die mislukt, sluit als `failed`: dan wacht het schema op zijn volgende slot. Een geplande run wordt
nooit hervat. Het volgende slot, de `max_runtime` uit het verdict van de job en `pr_at` plus 60
minuten zijn tijdgrenzen van de precheck.

**De afloop.** Decide heeft een eigen tak voor geplande runs, met dezelfde metingen. Per open rij
geldt de eerste regel die past:

| Situatie | Uitkomst |
|---|---|
| Usage-parkering, werkplek verdwenen, een claim zonder werkplek ouder dan `max_wait`, regels 9, 10 en 15-19 (`max_runtime` uit het verdict) | `retry` (de laatste poging `failed`); een PR van de run wordt gesloten en de branch verwijderd |
| Sessie klaar, nog geen PR | de claude stoppen, de git-toestand van de werkplek vergelijken met die bij de start, dan de nacontrole; geslaagd: commit, push, PR; niets veranderd: `done` zonder PR; mislukt: `failed` met reden |
| Eigen PR gemerged | `done` |
| Eigen PR op een andere head dan de gepushte commit | PR sluiten, `failed` (*branch changed after push*) |
| Eigen PR rood of met een merge-conflict | PR sluiten, branch verwijderen, `failed`; geen fix-pr-run |
| Eigen PR groen en geen pauze (`checks` is `SUCCESS`: een repo zonder CI-checks merget nooit en de PR sluit na 60 minuten) | squash-merge op de gemeten head, branch verwijderen, `done` |
| Merge geweigerd (bijvoorbeeld een verplichte review) | PR sluiten, branch verwijderen, `failed` met de reden van de forge |
| Head verschoven bij de merge | niets; de volgende tick meet opnieuw |
| Eigen PR gesloten zonder merge | branch verwijderen, `failed` |
| 60 minuten na `pr_at` niet gemerged | PR sluiten, `failed` |

Alleen een pauze houdt de merge tegen; een dichte usage-, geheugen- of plekkenrem niet, want de merge
kost geen agent. Pauze en rem tellen mee in de 60 minuten. De PR heet
`chore: geplande run <naam> (<slot>)`, met als body `No issue: geplande run <naam> (<slot>)`, en
gaat naar de standaardbranch. Elke afsluiting schrijft één regel
`lighthouse: <repo> scheduled:<naam>:<slot>: run <id> <uitkomst>[: <reden>]`.

**Een mislukte run valt op.** Een geplande run die `failed` sluit, blijft zichtbaar tot iemand hem
markeert als bekeken; een latere `done` run van dezelfde job haalt hem niet weg (#579). Ook een
achtergelaten `retry` telt mee: een slot met alleen een `retry`-rij dat geen tweede poging en geen
open run meer kan krijgen, omdat het slot zelf `skipped` is of het schema in een later slot een run of
een `skipped` slot heeft. De reden krijgt dan het voorvoegsel `slot abandoned after retry: `. De
melding leest `runs`, niet de configuratie, dus ze blijft ook als het schema uit `lighthouse.toml`
verdween.

- `lighthouse scheduled failures [--repo <owner/name>] [--json]` toont per job één regel:
  `<repo> <job>: <n> failed since <seen_at|start>; last slot <slot>: <reden>; through <ended_at>`.
  De telling `n` is het aantal mislukkingen sinds de laatste markering (of sinds het begin), niet
  alleen die van het laatste slot. Zonder `--repo` binnen een repo met `lighthouse.toml` geldt
  `forge.repo`; buiten een repo alle repo's. Een lege lijst geeft `no unseen failed scheduled runs`.
- `lighthouse scheduled seen <job> [--repo <owner/name>] [--through <ended_at>]` markeert. Zonder
  `--through` gaat het tot de laatste mislukking op dat moment en drukt `marked through <slot> (<ended_at>)`
  af. Buiten een repo is `--repo` verplicht (anders een gebruiksfout, exitcode 2). Een ongeldige `--through` geeft exitcode 1; een job zonder onbekeken mislukking een melding op
  stderr, exitcode 0 en niets geschreven.
- `lighthouse runs [--repo <owner/name>] [--json]` en `lighthouse cleanup [--json]` tonen wat het blok *Controller* van `lighthouse serve` toont: de lopende en geparkeerde runs met de uitgestelde starts, en de achtergebleven werkplekken. `--json` geeft hetzelfde document als `/api/runs` en `/api/cleanup`.
- Op de pagina van `lighthouse serve` staat de lijst *Failed jobs* met per job een knop
  *Mark seen*. De lijst blijft leeg (en dus onzichtbaar) zolang er niets openstaat.

Alleen markeren haalt een mislukking weg. De markering gaat tot de mislukking die getoond werd
(`through`), niet tot nu: mislukt de job opnieuw tussen tonen en klikken, dan blijft die nieuwe staan.
`seen_through` gaat nooit terug. Het procesverslag toont de mislukkingen van de periode los van
"bekeken" (zie [report.md](report.md#inhoud)).

**Het token.** De push gebruikt het forge-token van de repo als HTTPS-credential, nooit de `origin`
of de config van de werkplek. Git draait in een tijdelijke bare repository onder de statemap, met de
objecten van de werkplek als alternates, en pusht precies de gecontroleerde commit naar
`refs/heads/<branch>` op een expliciete URL, zonder `--force`. Het wachtwoord komt uit een inline
credential-helper die alleen voor die host geldt en de tokenvariabele uit de omgeving leest: argv
bevat alleen haar naam. De omgeving is schoon (geen systeem- of globale git-config, geen prompt), en
een foutmelding toont het token nooit. Het token heeft voor de PR, de merge en het verwijderen van
de branch *Contents: write* en *Pull requests: write* nodig.

De agent zelf erft het token niet. Lokaal start hij met `env -u` voor elke tokenvariabele. Onder
kenn-forge staat die lijst als `unset` in de drager, die dan versie 2 heeft; een target dat alleen
versie 1 kent, weigert de start (zie [workplace.md](workplace.md)). Een target dat de versie
negeert, start de agent met zijn eigen omgeving, ook met een token daarin. Verder isoleert de lokale
werkplek geen credentials: de agent draait als de gebruiker van de tick en kan lezen wat die mag
lezen, zoals `gh`-`hosts.yml` en git-credentials.

**Opruimen.** Een geplande werkplek zonder open run erop gaat in stap 10 geforceerd weg, ook als hij
vuil of niet gepusht is; zie *Geforceerd opruimen* in [workplace.md](workplace.md#geforceerd-opruimen-121).

## Job `map-refresh`

De job ververst de codebase-kaart (de documenten die het map-commando schrijft), alleen als de code
genoeg bewogen is. Het standaardcommando is `/lighthouse-gsd-map-codebase`, uit `pack/core`: de skill `gsd-map-codebase` en zijn agent
`gsd-codebase-mapper` (geïnstalleerd als `lighthouse-gsd-map-codebase` en
`lighthouse-gsd-codebase-mapper`) komen uit get-shit-done, met een pin volgens [pins.md](pins.md);
de repo heeft geen eigen kopie meer nodig. `skill:gsd-map-codebase` staat uit op niveau `light` en aan
vanaf `standard`, net als `skill:architecture-scan`. De poort controleert na de meting dat de skill van
`command` op `origin/<standaardbranch>` staat; zo niet, dan is het een fout, geen skip
(`COULD NOT CHECK: <command> is not installed — run /lighthouse-upgrade`), zoals bij `reflect`. Op
`light` gebeurt dat dus bij elke tick. Het `[[schedule]]`-blok noemt `job = "map-refresh"`; alle `params` zijn optioneel.
Een ongeldige waarde, een onbekende sleutel of een lege `documents` is een configfout:
`lighthouse: <repo> scheduled:<naam>:<slot>: config: <fout>` bij elke tick, exitcode 1, geen run.

| Param | Standaard |
|---|---|
| `command` | `/lighthouse-gsd-map-codebase` |
| `fast_args` | `--fast --focus tech+arch` |
| `map_dir` | `.planning/codebase` |
| `publish_dir` | leeg (geen spiegel) |
| `documents` | `STACK`, `INTEGRATIONS`, `ARCHITECTURE`, `STRUCTURE`, `CONVENTIONS`, `TESTING`, `CONCERNS` (bestand `<naam>.md`) |
| `min_lines` | `20` |
| `drift_paths` | `["src", "apps", "scripts", "deploy", "tests"]` |
| `drift_low`, `drift_high`, `new_dir_weight` | `25`, `150`, `10` |
| `tools` | `Read Write Glob Grep Bash Agent` (een string of een lijst) |
| `max_runtime_fast`, `max_runtime_full` | `45m`, `120m` |

**De poort.** Na een `git fetch origin <standaardbranch>` meet de poort op `origin/<standaardbranch>`:
de basis is de laatste commit die `map_dir` raakte, de score is het aantal gewijzigde bestanden onder
`drift_paths` sinds de basis plus `new_dir_weight` keer het aantal nieuwe mappen onder `drift_paths`.
Onder `drift_low` is het `skip`; tot en met `drift_high` is het de snelle modus (`command` met
`fast_args`, limiet `max_runtime_fast`); daarboven de volledige (limiet `max_runtime_full`). Is
`map_dir` nog nooit gecommit, dan is het altijd de volledige modus. Een poortfout noemt het
git-subcommando en de exitcode, nooit een pad van deze host.

**Waar `map_dir` niet mag staan.** Staat `map_dir` in `.gitignore`, dan is hij voor git nooit gecommit: de
poort ziet altijd "nog nooit gemapt" (volledige modus) en `Finish` ziet geen verschil met HEAD, dus
er komt nooit een PR. Dat is een dure run die stil niets oplevert. Een gecommitte symlink als
bovenliggende map van `map_dir` laat `Cleanup` en de insluiting bij elke run mislukken.

**Insluiting.** De run schrijft alleen onder `map_dir/` en `publish_dir/`. Voor de controle haalt
`Cleanup` elke symlink in die mappen (en in hun bovenliggende mappen) weg met `Lstat` en `Remove`:
een link wordt losgemaakt, nooit gevolgd, en `Check` en `Finish` lezen en schrijven nooit door een
link.

**Volledigheid en afronden.** `Check`: elk document uit `documents` bestaat onder `map_dir` als gewoon
bestand met minstens `min_lines` regels; een ontbrekend, een te kort en een verwijderd document laten
de run `failed` eindigen. `Finish`: is `map_dir` byte-gelijk aan HEAD, dan wordt `publish_dir` terug
gezet en volgt geen PR (`done` zonder PR). Anders worden de documenten gekopieerd (geen symlink) naar
`publish_dir`, met een `index.md` met modus, score, basiscommit en datum. Daarna volgen de
secret-scan, de commit, de push en de PR zoals bij elke geplande run.

## Job `reflect`

De job leert van twee bronnen: wat er in de sessies van de repo aan Claude gevraagd is, en welke
reviewbevindingen over meerdere trajecten terugkomen (#723). Per ronde laat hij één beslisissue
achter met skill-kandidaten en lessen; een mens beslist. De job past zelf niets toe: geen issue per
les, geen edit, geen label op een ander issue, en hij schrijft geen document meer onder
`docs/developer/reflect/`. De skill is `/lighthouse-reflect`, uit `pack/core` (afgeleid
van claude-reflect, MIT). `skill:reflect`
staat uit op niveau `light` en aan vanaf `standard`, net als `skill:architecture-scan`.

Alle `params` zijn optioneel. Een ongeldige waarde of een onbekende sleutel is een configfout, zoals
bij `map-refresh`: `lighthouse: <repo> scheduled:<naam>:<slot>: config: <fout>` bij elke tick,
exitcode 1, geen run.

| Param | Standaard | Betekenis |
|---|---|---|
| `command` | `/lighthouse-reflect` | Het slash-commando; de job voegt `--corpus` en `--out` toe |
| `min_sessions` | `20` | Nieuwe sessies waarbij de poort een run start |
| `min_findings` | `30` | Nieuwe bevindingen waarbij de poort een run start |
| `min_trajectories` | `3` | Verschillende trajecten waaruit een nieuwe les moet steunen |
| `window_min_days`, `window_max_days` | `14`, `90` | Vloer en plafond van het nieuwe venster; het plafond is ook de terugblik |
| `max_corpus_bytes`, `max_prompt_chars` | `400000`, `400` | Budget van de prompts (en de issuebodies), lengte van één prompt in tekens |
| `max_findings_bytes`, `max_finding_chars` | `600000`, `400` | Budget van de bevindingen, lengte van één bevindingstekst in tekens |
| `labels` | leeg | Extra labels op het beslisissue, naast `needs_session` (een string of een lijst) |
| `tools` | `Read Glob Grep Write` | De toolset van de agent (geen Bash; een string of een lijst) |
| `max_runtime` | `60m` | De maximale looptijd van de sessie |

`output_dir` en `min_lines` bestaan niet meer: een `[[schedule]]` die ze zet, krijgt de configfout
`params: unknown key "output_dir"`.

**Bronnen.** *Prompts*: sessiebestanden onder `~/.claude/projects` van de repo-map, van haar
`--claude-worktrees-`-mappen en van de kenn-forge-werkplekken van de repo
(`<home>/.kenn/forge/worktrees/<kind>/<host>/<repo>/…`, afgeleid van de kenn-forge-adapter). Een map
van een andere kloon met een langere naam telt niet mee. Een sessie is **controller** als haar
sessie-id in `runs.session_id` staat (elke trigger behalve `scheduled`), anders **interactief**: de
database is de bron, niet het pad. Sessies van geplande runs, ook de eerdere reflect-rondes, tellen
niet mee. *Bevindingen*: de rijen van `findings` met `component` `plan_review`, `spec_review` of
`pr_review` (roborev, zie [review-index.md](review-index.md)) waarvan het traject bij deze repo hoort
(`trajectories.repo` is `forge.repo`); de database is gedeeld, dus een bevinding van een andere repo
telt nergens mee. `task_review` valt erbuiten: het ledger is na de run weg, dus er is geen tekst. De
job leest `lighthouse.db` alleen.

**Vensters.** Een ronde heeft twee termijnen.

- *Nieuw* loopt vanaf het einde van de vorige ronde tot nu. Dat einde is het latere van `until` in de
  marker van het jongste reflect-issue (open of gesloten) en `until` van het venster in de jongste
  `done`-run-rij van dit schema; een ronde die geen issue maakte, laat alleen het tweede achter. Het
  begin ligt minstens `window_min_days` en hoogstens `window_max_days` terug; zonder vorige ronde is
  het de vloer. Is er nog geen reflect-issue en geen `done`-run, dan telt de datum van het jongste
  `docs/developer/reflect/<datum>-skill-kandidaten.md` op `origin/<standaardbranch>` eenmalig als
  einde van de vorige ronde, zodat een repo van vóór #723 geen gat en geen dubbele ronde krijgt.
- *Terugblik* loopt vanaf `window_max_days` dagen terug tot `until`. De bevindingen in het corpus
  beslaan de hele terugblik, gemarkeerd met `new`; zo bereikt een herhaling die over twee rondes verspreid ligt toch
  `min_trajectories`.

De poort legt beide begins en `until` (nu) vast in het verdict van de run-rij. `Stage` en `Check`
lezen het venster daar, nooit opnieuw berekend: een latere klok zou het venster onder de gekozen
bevindingen verschuiven. `Stage` leest dus geen bevinding die na `until` is vastgelegd: een
bevinding die tussen poort en `Stage` geïndexeerd wordt, zou anders als nieuw in het corpus staan,
terwijl `Check` haar afwijst.

**De poort.** Eerst controleert de poort dat de skill van `command` op `origin/<standaardbranch>`
staat (`.claude/skills/<naam>/SKILL.md`). Zo niet, dan is het een fout, geen skip:
`COULD NOT CHECK: /lighthouse-reflect is not installed — run /lighthouse-upgrade`, de slot blijft
staan en de tick eindigt met exitcode 1. Op `light` gebeurt dat dus bij elke tick. Kan git de ref
niet lezen (geen `origin/<standaardbranch>`, geen repository), dan is het ook een fout, maar een
andere: `COULD NOT CHECK: git ls-tree <ref> for <command>: …`, zonder het advies om te upgraden.
Een repo zonder forge of zonder `labels.needs_session` geeft ook een fout. Daarna de dubbele poort: de run start als
de nieuwe sessies minstens `min_sessions` zijn **of** de nieuwe bevindingen minstens `min_findings`.
Anders `skip`, met beide tellingen in de regel
(`N new sessions (min M), F new findings (min G) in the last D days`). Het run-id is
`reflect-<UTC yyyymmddThhmm>`.

**Het corpus.** `.lighthouse/run/reflect-corpus.json` (JSON):

- `prompts`: `interactive` en `controller`, elk Markdown met per sessie
  `### <datum> · sessie <id>`. Go haalt de gebruikersprompts uit de sessies (de extractie en de
  `SKIP_PATTERNS`, afgeleid van claude-reflect, MIT). Een regel die niet te lezen is of
  groter dan `max_corpus_bytes`, wordt overgeslagen; een prompt wordt op `max_prompt_chars` tekens
  afgekapt. Binnen `controller` staat een prompt die vaker voorkomt één keer onder
  `### Herhaalde prompts`, met `×N`. Het budget gaat half om half over de twee soorten; wat de ene
  niet gebruikt, gaat naar de andere.
- `findings`: per bevinding `id` (`findings.source_id`), `trajectory` (`<repo>#<issue>`),
  `component`, `reviewer_source`, `severity`, `decision`, `text` (het probleem uit het record, op
  `max_finding_chars` tekens afgekapt), `new` (vastgelegd sinds het begin van *nieuw*) en, alleen
  bij een bevinding die een les van het open reflect-issue noemt en die buiten het venster valt,
  `outside_window: true`: die draagt een bestaande les, nooit een nieuwe. De tekst
  komt uit de records zelf, via `record_path`: bij plan en spec uit `round-<n>.json` van die poging,
  bij roborev uit `record.json`. Een bevinding waarvan het record niet te lezen is, telt in
  `findings_skipped`, nooit als fout. De vulvolgorde tot `max_findings_bytes` op is: de bevindingen
  die de lessen van het open reflect-issue noemen (ook van buiten de terugblik), dan de nieuwe, dan
  de oudere, binnen elke groep de jongste eerst. `findings_dropped` telt wat buiten het budget viel.
- `min_trajectories`, `window` (`from`: begin van de terugblik, `to`: `until` van het venster).
- `open_issue` en `last_closed_issue`: het oudste open en het laatst gesloten reflect-issue als
  `{"number": <nr>, "body": "<markdown>"}`, de body opnieuw gelezen en met de vinkjes en de
  `→ #<nr>`-regels; `null` als er geen is. De bodies worden nooit afgekapt; hun bytes gaan van het
  budget van de prompts af.

Het corpus is invoer, nooit gezag: `Check` en `Finish` lezen de werkplek, de forge en de database
opnieuw. `Cleanup` haalt het corpus weg vóór de insluiting, zodat het nooit op een branch komt.

**Het resultaat.** De agent schrijft alleen `reflect-result.md` in de root van de werkplek (het
commando krijgt `--corpus .lighthouse/run/reflect-corpus.json --out reflect-result.md`); elk ander
pad of een symlink laat de run mislukken. Koppen en veldnamen komen uit
[`.lighthouse/headings.toml`](../.lighthouse/headings.toml) (`reflect_*`), in elke taalvariant te
lezen. Twee `##`-secties:

- *Skill-kandidaten* (uit de prompts): per kandidaat een blok ``### <naam> (`<sleutel>`)`` met
  precies één `- [ ] Afgewezen`.
- *Lessen* (uit de bevindingen): per les een blok ``### <naam> (`<sleutel>`)`` met de velden
  `Bestemming:`, `Voor:` (`bouwer`: vooral overgenomen bevindingen; `reviewer`: vooral afgewezen,
  de reviewer meldt steeds iets wat niet klopt), `Plek:` (het bestand of de laag), `Bevindingen:`
  (de `id`'s), `Voorstel:` en precies één `- [ ] Afgewezen`.

**Bestemmingen.** Een les heeft precies één `Bestemming`, de goedkoopste die haar voorkomt:
`test/lint`, `hook`, `instructie` (op de laag die `/lighthouse-place-instruction` kiest) of
`area-doc` (het area-doc onder `lighthouse config paths.architecture`). Geen, twee of een andere
waarde laat de run mislukken. Ligt de oorzaak in een geïnstalleerd packbestand, dan noemt `Plek:` dat
bestand en zegt het voorstel dat de wijziging in het pack van lighthouse hoort.

**Check.** Gezag zijn de werkplek, de forge en de database, nooit het corpus:

- `reflect-result.md` is het enige gewijzigde pad, bevat geen geheim (secretscan) en parseert tegen
  de koppen; elke les heeft een geldige `Bestemming` en `Voor`;
- een **nieuwe** les (haar sleutel staat niet in het open issue): elke `id` bestaat in `findings`,
  hoort bij deze repo en valt in de terugblik (tot `until`); de `id`'s komen uit minstens
  `min_trajectories` verschillende trajecten; minstens één is nieuw;
- een les **uit het open issue** wordt alleen op sleutel en vinkje getoetst. Haar `id`'s komen uit de
  body van het open issue. Een `id` die niet meer in `findings` staat, is geen fout: de les krijgt de
  notitie `(bevinding <id> niet meer in findings)`;
- elk vinkje en elke `→ #<nr>` van het open issue blijft staan;
- een les die in het laatst gesloten issue een besluit kreeg (`- [x] Afgewezen` of `→ #<nr>`), komt
  alleen terug met een regel `eerder afgewezen, opnieuw omdat <reden>`;
- de body past met de marker binnen 60 000 tekens.

**Het beslisissue.** `Finish` publiceert via hetzelfde beslisissue als `architecture-scan`
(`scheduled.PublishDecisionIssue`): label `needs_session` plus `labels`, titel
`reflect: Lessen en kandidaten`, en op regel 1 de marker
`<!-- lighthouse: {"kind":"reflect","version":1,"run":"<run-id>","base":"<sha>","first":"<datum>","scans":<n>,"until":"<datum>"} -->`,
met `until` het einde van het venster. Is er geen open reflect-issue, dan maakt `Finish` er een;
anders werkt het de body bij en plaatst het de vorige body als comment met de kop
`reflect: Lessen en kandidaten (<datum van de vorige ronde>)`. De vinkjes van de levende body blijven
staan, ook een vinkje dat een mens na `Check` zette. Een resultaat zonder onbesliste kandidaat of les,
terwijl er geen open issue is, maakt niets; het venster schuift dan toch op, via `until` in de
run-rij. Heeft het open issue het run-id van deze run al, dan doet een herhaalde `Finish` niets.
Elke route van `Finish` verwijdert het resultaatbestand: de run eindigt `done` zonder commit en
zonder PR.

**Een les aannemen** is mensenwerk: de mens maakt een issue (`/lighthouse-write-issue`) of doet de
wijziging, en zet `→ #<nr>` bij de les; een les die niet deugt krijgt `- [x] Afgewezen`. Een les is
één sleutel: een besluit telt alleen in het open en in het laatst gesloten issue, onder dezelfde
sleutel.

**Cleanup en mislukken.** `Cleanup` maakt symlinks onder `.lighthouse/run` los, verwijdert het
corpus en laat de run mislukken als `git status` geen niet-leeg resultaatbestand toont, tenzij het
open reflect-issue het run-id van de run al draagt (een eerdere nacontrole publiceerde en verwijderde
het). De soorten mislukken zijn die van `architecture-scan`: een poortfout geeft geen run-rij en
exitcode 1; een fout van `Stage` sluit de run als `retry`; een fout van `Cleanup`, `Check` of
`Finish` sluit hem als `failed`.

## Job `map-planned`

De job zet open issues met het label van een geplande kaart (een rij met `Document` en `Planned` in het
labelsdocument, `[paths] labels`) als geplande items op dat kaartdocument; skill `/lighthouse-map-planned`.
Hij heeft geen `params`: een sleutel in `[schedule.params]` is een configfout. Een
oudere `lighthouse`-binary kent de job niet en weigert een `lighthouse.toml` met `job = "map-planned"`
(de repo wordt overgeslagen); bouw de host opnieuw na de merge, vóór de schedule meedraait.

**De veldentabel.** Welke velden de plek op de kaart draagt, staat per soort item in een tweede tabel in
het labelsdocument, met de koppen `Label`, `Item`, `Place` en `From issue` (zie
[labels.md](developer/labels.md)). `Label` is het label van de rij; `Item` de soort item, met
tussen haakjes de plek in het document waar zo'n item staat; `Place` de velden die de plek onder
`### Op de kaart` noemt; `From issue` de velden die `map-planned` uit titel en body van het issue
overneemt, zonder iets te verzinnen. `write-issue` baseert stap 3f op die tabel en vraagt de velden
van `Place`. Zonder tabel, of zonder rij voor het label, blijft stap 3f zoals hij was, en zet `map-planned` het item zoals de uitleg het geeft, zonder andere velden.

**De poort.** Na een fetch leest de poort de rijen van het labelsdocument op `origin/<standaardbranch>`.
Zonder `paths.labels`, zonder bestand of zonder rij met `Document` en `Planned` geeft hij `skip`
(`no planned documents`). Een issue is aan de beurt als het open is, het label van de rij draagt (bij
`Planned = milestone` ook een milestone heeft), niet in het kaartdocument staat (alleen een veld met
sleutel `issue` telt, geen getal elders) en geen open of afgehandelde vraag van de job heeft. Is er
niets aan de beurt, dan `skip` (`every planned issue is on its map`); anders is de score het aantal issues. Staat `paths.tenets`, `paths.areas` of `paths.strategy` in de config maar bestaat
het pad niet op `origin/<standaardbranch>`, dan faalt de poort met een fout die sleutel en pad noemt; een niet gezette sleutel wordt overgeslagen.

**Het corpus.** `.lighthouse/run/map-planned-corpus.json` (JSON): taal, paden van taxonomie, tenets,
gebieden en strategie, het labelprefix van gebieden (`area_prefix`), de documenten (label, pad, `Planned`) en per issue nummer, titel, body, labels, milestone, rij
en, na een vertrouwd antwoord op een eerdere vraag, dat antwoord. De agent leest dit bestand, niet de
forge; nergens daarna wordt het als gezag gelezen. De agent schrijft alleen de kaartdocumenten en
`.lighthouse/run/map-planned-result.json` met `questions` en `decisions` (waarde `no-item`: het issue
krijgt geen item). Toolset: `Read Write Edit Glob Grep`; `max_runtime` is `30m`.

**Comments.** `Cleanup` valideert het resultbestand als geheel tegen het labelsdocument op de basis van de
run en de forge en plaatst de vragen en beslissingen als comment met de kop `🗺 Kaart · map-planned`
(`nl`; anders `🗺 Map · map-planned`) en de machineregel
`<!-- lighthouse:map-planned kind=<question|decision> topic=<place|wish> off=<letter> -->`. Een vraag over
een wens zet ook het label `needs_session`. Een issue met al een open of afgehandelde vraag krijgt geen
tweede comment, dus een herhaalde `Cleanup` post niets dubbel. Een antwoord telt alleen van een login met
een rol uit `answer_permissions`; een andere heropent niets en sluit niets af. Daarna worden corpus en
resultbestand verwijderd, zodat ze nooit op de branch komen.

**Insluiting en afronden.** `Allowed` is een grof, stateloos filter op de vorm van het pad: nooit onder
`.git/`, `.lighthouse/`, `.claude/` of `.agents/`, verder een JSON- of YAML-bestand of het fragment van
`Finish`. `Check` beslist, met als gezag het labelsdocument op de merge-base en de forge (nooit het
corpus): elk gewijzigd pad, ook een nieuw bestand, is een kaartdocument van een rij of dat fragment; elk
gewijzigd document is te lezen als gewoon bestand, en elk issuenummer dat erbij kwam draagt het label van
een rij van dat document. `Finish` schrijft, waar de repo `changelog.d/` heeft, het fragment
`changelog.d/scheduled-map-planned-<run>.md` met `type: internal` en een vaste zin.

## Job `architecture-scan`

De job scant elk kwartaal de architectuur van de repo op ondiepe modules en laat één beslisissue achter met
gerangschikte verdiepingskandidaten (#386); skill `/lighthouse-architecture-scan`. Hij wijzigt geen code en
maakt alleen dat ene issue. Een oudere `lighthouse`-binary kent de job niet en weigert een `lighthouse.toml`
met `job = "architecture-scan"` (de repo wordt overgeslagen); bouw de host opnieuw na de merge, vóór de
schedule meedraait (zie [install.md](install.md)).

| Param | Standaard | Betekenis |
|---|---|---|
| `command` | `/lighthouse-architecture-scan` | Het slash-commando; de job voegt `--corpus` en `--out` toe |
| `window` | `3 months` | Het venster waarover de hotspots worden geteld (`git log --since`) |
| `labels` | geen | Extra labels op het scanissue, naast `needs_session` |
| `tools` | `Read Glob Grep Write` | De toolset van de agent; elke tool buiten die lijst (nooit `Bash` of `Agent`) is een configfout |
| `max_runtime` | `60m` | De maximale looptijd van de sessie |

Een onbekende sleutel in `[schedule.params]` is een configfout.

**De poort.** Na een fetch vergelijkt de poort `origin/<standaardbranch>` met de `base` in de marker van
het open scanissue. Zijn ze gelijk, dan `skip` (er is niets nieuws om te scannen); anders start de run met
een run-id `scan-<tijdstempel>`. Elke fout van de poort (fetch, forge, geen `labels.needs_session`) is een
fout, nooit een skip: er komt geen run-rij, de tick eindigt met exitcode 1 en de volgende tick probeert het
opnieuw, zoals bij `map-planned`.

**Het corpus.** `.lighthouse/run/architecture-scan-corpus.json` (JSON): `language`, `search_dirs` (de
zoekpaden, uit `[paths] search_dirs`), `paths` (de kaartdocumenten van `[paths]` die in de werkplek
bestaan), `hotspots` (per bestand `path` en `changes` binnen het venster, de 200 drukste bestanden), `base` (de sha van de standaardbranch), `issues` (open issues met nummer, titel, labels en body, de
body op 2000 tekens afgekapt), `open_scan` en `last_closed_scan` (het scanissue met nummer, body met de
vinkjes en comments, oudste eerst). Het corpus is invoer, nooit gezag: de agent kan het bewerken, dus
`Check` en `Finish` lezen de forge opnieuw. Het corpus is hoogstens 400 000 bytes groot.

**Het resultaat.** De agent schrijft alleen `architecture-scan-result.md` in de root van de werkplek: elk
ander pad of een symlink laat de run mislukken. De vaste koppen komen uit
[`.lighthouse/headings.toml`](../.lighthouse/headings.toml) (`scan_candidates`, `scan_still_open`,
`scan_method`, `scan_top`) in de taal van de repo. Een kandidaat is een `###`-blok
`### <naam> (`<sleutel>`)` met velden en claims; een claim is een bullet die op precies één markering eindigt:
``[nagemeten: `<commando>` → <uitkomst>]``, `[niet nagemeten]` of `[niet meetbaar vanaf hier]`. Een kandidaat
die een open issue al dekt, staat onder *nog open* als `- #<nr> — <kandidaat>`. Een kandidaat uit het
referentie-issue zonder vinkje komt bijgewerkt terug onder dezelfde sleutel; een afgewezen kandidaat
(`- [x] Afgewezen`) blijft altijd, met zijn vinkje, zodat de beslissing nooit verder terug hoeft te worden
gezocht dan dat issue. Een afgewezen kandidaat die met nieuw bewijs terugkomt, krijgt een gewone regel (geen
bullet) `eerder afgewezen, opnieuw omdat …`.

**Het scanissue en de marker.** Een scanissue is een issue met het label `needs_session`, de marker op
regel 1 van de body en als auteur de login van het token; zijn er meerdere open, dan telt het oudste. De
marker is `<!-- lighthouse: {"kind":"architecture-scan","version":1,"run":"<run-id>","base":"<sha>","first":"<datum>","scans":<n>} -->`;
regel 2 is een waarschuwing dat de kandidaten al `first` onbeslist zijn (kop `scan_unresolved`). Is er geen
open scanissue, dan maakt `Finish` er een met de titel `architecture-scan: <Kandidaten>`; is er wel een, dan
werkt het de body bij en plaatst het de vorige body als comment met de kop `<Scan van> <datum>`. De vinkjes
van afgewezen kandidaten in de levende body blijven behouden. Een resultaat zonder niet-afgewezen kandidaat
en zonder open scanissue maakt niets. De body is hoogstens 60 000 tekens, marker en waarschuwing inbegrepen.
Heeft het open scanissue het run-id van deze run al, dan doet een herhaalde `Finish` niets.

**Cleanup en Check.** `Cleanup` verwijdert het corpus en laat de run mislukken als `git status` geen
niet-leeg resultaatbestand toont; het ontbreken van het bestand is alleen goed als het open scanissue het
run-id van de run al draagt (een eerdere postcheck publiceerde en verwijderde het). `Allowed` laat alleen het
resultaatpad toe. `Check` heeft als gezag de werkplek en de forge, nooit het corpus: het resultaat is het
enige gewijzigde pad, parseert tegen de koppen van de repo, bevat geen geheim (secretscan), noemt onder
*nog open* alleen open issues buiten het scanissue zelf, houdt elk vinkje van het levende referentie-issue
en past binnen de bodylimiet.

**Mislukken.** Drie soorten. Een fout van de poort geeft geen run-rij en tick-exitcode 1 (de slot blijft
staan). Een fout van `Stage` (corpus bouwen of wegschrijven) sluit de run als `retry`, zodat de slot
openblijft, en bij de tweede poging als `failed`; die apply-actie mislukt, dus de tick eindigt met
exitcode 1. Een fout van `Cleanup`, `Check` of `Finish` na de sessie sluit de run als `failed` (reden
`postcheck: cleanup:`, `check:` of `finish:`), zonder retry, en de tick eindigt met
exitcode 0. Faalt `Cleanup` of `Check`, dan is er geen issue of comment; een fout van `Finish` zelf kan een
al gepubliceerd issue of een al geplaatste comment laten staan. Elke `Finish`-route verwijdert het resultaatbestand, ook vroege uitgangen, zodat het
nooit op een branch komt. Telemetrie van de run volgt in #375.

## Job `measure-recovery`

De job draait per bediende repo de meting van `lighthouse measure-recovery` (zie
[install.md](install.md#herstel-na-merge)): herstel na merge in `recoveries` en `recovery_items`, en
route, gebied en omvang per traject. Het `[[schedule]]`-blok noemt `job = "measure-recovery"`; de enige
`params`-sleutel is `days` (een geheel getal van 1 tot en met 3650, standaard 30): de PR's die in de
laatste `days` dagen mergeden, naast elke open meting daarbuiten. `days = 0`, een andere waarde of een
onbekende sleutel is een configfout, zoals bij `map-refresh`.

```toml
[[schedule]]
name = "recovery"
job  = "measure-recovery"
cron = "0 3 * * *"

[schedule.params]
days = 45
```

**Zonder agent.** De job heeft geen poort die overslaat (elke beurt krijgt een run; de meting slaat
zelf over wat al afgesloten is) en geen agent. De controller claimt de run en draait de meting in zijn
eigen proces, synchroon binnen de tick (de tick gaat pas verder als de meting klaar is), met zijn
eigen `lighthouse.db`: geen werkplek, geen instructiebestand, geen branch, geen
PR. De meting haalt eerst `origin/<standaardbranch>` op in de checkout van de repo (de map van zijn
`lighthouse.toml`) en leest de forge van de tick. Lukt ze, dan sluit de run als `done`; faalt ze (git,
forge, database, of een GitLab-repo, waar `MergedPRs` nog niet bestaat), dan als `failed` met
`run: <oorzaak>` als reden, en de tick meldt de fout. `failed` sluit de beurt af: de volgende poging
is de volgende beurt van de cron. De regels per PR en de `traits`-regels van de opdracht gaan in een
tick nergens heen.

## Job `design-metrics`

De job meet per bediende repo de ontwerpassen (zie `lighthouse design-metrics` in
[install.md](install.md#ontwerpmetingen)) op `origin/<standaardbranch>` en schrijft ze als score-records
`design.*` ([scores.md](scores.md)) in `lighthouse.db`. Het `[[schedule]]`-blok noemt
`job = "design-metrics"`; de job heeft geen `params`, de instellingen staan in `[design_metrics]`.

```toml
[[schedule]]
name = "design-metrics"
job  = "design-metrics"
cron = "0 5 1 * *"
```

**Zonder agent.** Zoals `measure-recovery` heeft de job geen poort die overslaat en geen agent: de
controller draait de meting synchroon in zijn eigen proces, zonder werkplek, branch of PR. Een fout in
één as maakt alleen die as *niet gemeten* in de ronde; de job faalt alleen bij een fout die geen as is
(db niet schrijfbaar, repo onleesbaar), bij een configfout in `[design_metrics]` of een contract, of bij een
mislukte publicatie van het beslisissue.

**Assen.** `duplication`, `imports`, `change_amp` (per maand) en `hotspots`; zo staan ze ook in het rapport. Duplicatie meet op genormaliseerde
regels: `lines` zijn de regelposities van de eerste plek van elke kloongroep, `ratio` is `lines` gedeeld
door alle genormaliseerde regels. Een kloon is een groep opeenvolgende vensters van `window` regels
(standaard 6) met minstens `min_chars` tekens (standaard 40) die op twee of meer plekken voorkomen, in `[design_metrics.duplication]`
([install.md](install.md#ontwerpmetingen)).

Importlagen (`imports`) tellen overtredingen van de contracten in `[[design_metrics.contracts]]`
(`layers`: een laag importeert alleen lagen eronder; `forbidden`: niets onder `from` importeert iets
onder `to`), per contract als score `design.imports.violations` met de contractnaam als dimensie, voor
een geplande ronde (`run`) en een handmatige (`cli_run`). Heeft de repo geen contracten, dan is de
status *geen contracten*: geen record, geen kopwaarde, de as valt nooit op en het rapport toont
`geen contracten`. De opzet en de leesregels per taal staan in [install.md](install.md#ontwerpmetingen).

**Vergelijken.** Een ronde vergelijkt met de laatste afgehandelde, verse, geplande ronde (een ronde is
afgehandeld als haar beslisissue gepubliceerd is of niets opviel; de status staat als
`design.round.decision`). Een as valt op als de kopwaarde relatief minstens `threshold` en absoluut
minstens `min_delta.<as>` verschuift, in beide richtingen. De eerste geplande ronde publiceert nooit.

**Beslisissue.** Alle opvallende assen van een ronde gaan in één issue met het label uit `labels.needs_session`
(`Ontwerpmetingen: opvallende verschuivingen`); staat er al een open beslisissue, dan wordt dat
bijgewerkt en gaat de vorige body als comment. Een as die `stable_rounds` rondes binnen de drempel bleef
(change amplification telt maanden: `stable_rounds` maanden), komt met de vraag of hij een ratel wordt,
één keer per as (machineregel `ratchet_proposed`). De ratel zelf maakt een mens, de job nooit.
Zonder forge schrijft de job alleen de records en blijft de ronde open.

## Job `coconut-audit`

De job draait per bediende repo de kokosnootaudit: ze bouwt het rapport van `lighthouse coconut-audit` (`coconut.Build`) in haar eigen proces, zie
[architecture/product.md](architecture/product.md), en opent één beslisissue met de onderdelen die voorstellen
om gesnoeid te worden (#853). Het `[[schedule]]`-blok noemt `job = "coconut-audit"`; de job heeft geen
`params`.

```toml
[[schedule]]
name = "coconut-audit"
job  = "coconut-audit"
cron = "0 6 2 1,4,7,10 *"
```

**Zonder agent.** Zoals `design-metrics` heeft de job geen poort die overslaat en geen agent: de controller
draait de audit synchroon in zijn eigen proces, zonder werkplek, branch of PR. De job faalt bij een fout in
de audit zelf en bij een mislukte publicatie van het beslisissue. Heeft de repo geen logboek, is het rapport
*niet gemeten* (`Unmeasured`), is er geen kandidaat of is er geen forge, dan doet de job niets en komt er
geen issue.

**Kandidaten.** Een onderdeel is kandidaat als de audit er `candidate_off` voor voorstelt: een gemeten nul op de
beslissende maat, pas na `MinMeasuredDays` (28) gemeten dagen. Een preventief onderdeel voorkomt iets en
wordt met die reden genoemd. De job stelt alleen voor.

**Beslisissue.** Het issue (`Kokosnootaudit: kandidaten om te snoeien`) krijgt het label uit
`labels.needs_session`. Per kandidaat staat er één blok met soort, stand, wat het draaide, ving en voorkomt,
de vraag `Wat doen we? uitzetten op light / opheffen / houden.` en één machineregel `candidate_proposed` met de naam. Eén kandidaat komt in hooguit één issue voor: staat de
naam al in een open issue van de job, dan wordt hij niet opnieuw genoemd, en een gesloten issue onderdrukt de
kandidaat voorgoed (de mens besliste). Staat er een open issue, dan wordt dat bijgewerkt en gaat de vorige
body als comment; na een update blijven alleen de machineregels van eerdere voorstellen in de body staan; hun blok staat in de comment `Vorige ronde`. Een body boven de grens
(60000 tekens) is een fout, geen afgekapt issue.

**Wat de job niet doet.** Niets uitzetten, opheffen of aanpassen: dat beslist een mens, de strategie staat
in `strategie/S6`.

**Secties en tests (#1344).** Per verplichte sectie (`evidence`, `no-issue`, `changelog-fragment`) trekt de audit een
steekproef van hooguit 5 gemergde PR's; Codex oordeelt per PR en is verplicht: zonder Codex is de sectie
`unmeasured` met een reden, nooit 0. De rechter draait met een schone `CODEX_HOME`, 2 minuten per aanroep
en 10 minuten in totaal, alleen in de audit en nooit in een hook. De steekproef leest de gemergde PR's van de laatste 92 dagen (een kwartaal, of vanaf de installatie of `--since` als dat later is); de testgeschiedenis valt daar niet onder. De PR-bestanden voor de sectie
`changelog-fragment` komen per PR met één aanroep, nieuwste merge eerst en tot er 5 PR's met een fragment zijn, alleen van GitHub (elders: `not supported on this forge`).
Het beslisissue noemt de kandidaten uit de steekproef per `section:<naam>#<pr>` als bewijs voor een mens;
er gaat niets vanzelf uit. Tests komen uit de geschiedenis van de testpoort (`test_gate_runs` in
`lighthouse.db`): die begint bij de uitrol, telt alleen interactieve sessies (een controller-run kan de
database niet schrijven), telt per poortrun en niet per test, telt een run waarin elke selector oversloeg toch
als `ran` (bekende overschatting) en legt een `COULD NOT CHECK`-run niet vast.

## Job `map-review`

De job legt `what` en `why` van de catalogus (`docs/site/data/catalog.json`, zie
[architecture/meta.md](architecture/meta.md)) tegen de code waar de `ref` van elk item naar wijst, voor
de items waarvan die code veranderde sinds de vorige review (#867). `map check` houdt de verwijzingen
recht, deze job de woorden. Het `[[schedule]]`-blok noemt `job = "map-review"`; alle `params` zijn
optioneel. Een ongeldige waarde of een onbekende sleutel is een configfout:
`lighthouse: <repo> scheduled:<naam>:<slot>: config: <fout>` bij elke tick, exitcode 1, geen run. De
instructies staan in de job zelf (geen skill); de sessie krijgt de ID's van de items en draait
`lighthouse map check`.

| Param | Standaard |
|---|---|
| `max_runtime` | `30m` |
| `max_items` | `20` (1 tot en met 1000 items per run) |
| `tools` | `Read Edit Glob Grep Bash` (een string of een lijst) |

**De poort.** Na een `git fetch origin <standaardbranch>` leest de poort de catalogus op
`origin/<standaardbranch>` en meet welke paden veranderden sinds een vertrekpunt: de commit van
`origin/<standaardbranch>` die de laatste `done`-run van dit schema mat, en zonder die (of als origin
hem niet meer heeft) de laatste squash-commit van een eigen PR (`chore: geplande run <naam> (…)`). Een
item is aan de beurt als een `ref`-pad gelijk is aan een gewijzigd pad of een map is die er een
bevat; zonder vertrekpunt is elk item met een `ref` aan de beurt. Daarbij komt de rest van de laatste
`done`-run, los van het vertrekpunt. De poort sorteert de ID's, geeft de eerste `max_items` aan de run
en bewaart de rest voor de volgende. Niets aan de beurt is `skip` (`no ref changed since <sha>`).

Vertrekpunt en rest staan in het runrecord: `scheduled.Verdict` kreeg daarvoor twee optionele velden,
`Head` (de gemeten commit) en `Rest` (de ID's die wachten, komma-gescheiden), die de rij van de run in
zijn `Record` bewaart; de poort leest ze met `scheduled.DecodeRecord`, en een rij die niet te
decoderen is telt niet mee. Zo gaat een rest niet verloren als een run de catalogus wijzigt en zijn
merge een nieuwe marker-commit zet, en herhaalt een run zonder wijziging (die geen commit en geen PR
maakt, dus geen marker) zich de week erna niet: de volgende poort meet vanaf de commit die hij zag.
Een mislukte run verschuift niets; de volgende neemt zijn items opnieuw.

**Insluiting.** De run schrijft alleen `docs/site/data/catalog.json` en het notitiebestand
`map-review-notes.md` in de root van de werkplek. `Cleanup` maakt een symlink op die paden los,
nooit gevolgd.

**Volledigheid en afronden.** `Check`: de catalogus is gelijk aan die van de start van de run (`Env.Base`, nooit HEAD: bij een hervatte run is HEAD de uitkomst zelf) als je in elk item
`what` en `why` weglaat (een ander veld, een nieuw of weggehaald item of een andere volgorde laat de
run `failed` eindigen), `lighthouse map check` is schoon, en een notitiebestand is een gewoon bestand
van hoogstens 50000 tekens zonder secret. `Finish` leest het notitiebestand, haalt het altijd weg (het
wordt nooit gecommit) en opent, als het tekst bevat, een beslisissue met label `needs_session`, of werkt
het open beslisissue bij zoals `architecture-scan` dat doet (de vorige tekst gaat in een comment). Dit
wijkt af van de spec, die een regel in de PR-body vroeg: een job zet de PR-body niet, want de
dispatcher maakt de PR pas na `Finish` met een vaste body. Daarna volgen de secret-scan, de commit, de
push en de PR zoals bij elke geplande run; is alleen het notitiebestand geschreven, dan volgt geen PR
(`done` zonder PR). De PR van zo'n run heeft geen changelog-fragment nodig: de CI-job `changelog`
slaat de controle over voor een branch `scheduled/map-review-*` van deze repo met de titel
`chore: geplande run map-review (<slot>)`.

## Job `dependabot-repair`

De job maakt voor elke rode Dependabot-PR één issue en laat de controller daar een `/lighthouse-fix-pr`-sessie op de
branch van die PR op starten (#865). Het `[[schedule]]`-blok noemt `job = "dependabot-repair"`; er zijn
geen `params`.

```toml
[[schedule]]
name = "dependabot-repair"
job  = "dependabot-repair"
cron = "0 7 * * *"
```

**Zonder agent.** Zoals `measure-recovery` draait de job in het proces van de controller
(`scheduled.Direct`): geen werkplek, geen branch, geen PR van de job zelf. Het werk van de agent zit in
de sessie die de tick-regel `dependabotStart` start.

**De poort.** Een PR telt als rode Dependabot-PR als hij open is, door `dependabot[bot]` is geopend,
een head-branch `dependabot/*` heeft, uit deze repo komt (geen fork) en een rode rollup heeft
(`FAILURE` of `ERROR`; `PENDING` en een groene rollup tellen niet). De poort slaat over als er geen
rode PR is en geen open issue af te sluiten (`no red dependabot PR`), en op GitLab altijd
(`no dependabot on gitlab`). Een fout bij het lezen van de forge is een fout van de poort, geen skip.

**Het issue per PR.** Voor elke rode PR zonder open issue maakt de job er één met het label
`dependabot-repair` (de job maakt het label zelf aan als het ontbreekt), zet het op het bord met status
`Controller` en schrijft op regel 1 van de body een marker
`<!-- lighthouse: {"kind":"dependabot-repair","version":1,"pr":N,"sha":"…","ref":"dependabot/…"} -->`
met het nummer van de PR, zijn head-SHA en zijn head-branch. De rest van de body noemt de PR, de
falende checks en de grens (zie hieronder). Wordt de PR opnieuw rood op een nieuwe head, dan zet de
job alleen `sha` in de marker om en zet het issue terug op het bord als het eraf viel. Een nieuwe `sha`
telt alleen vóór de eerste start: dan start `dependabotStart` met de sleutel van de nieuwe head.

**De start.** De tick-regel `dependabotStart` staat in `next` vóór `newIssue`. Hij start `/lighthouse-fix-pr <PR>`
op de head-branch van de Dependabot-PR (`dependabot/…`), met de sleutel `fixpr:<PR>:<sha>` uit de marker
en reden `reason_pr_red`, eenmalig: alleen voor een issue zonder protocolcomment, zonder open run en
met een nog niet verbruikte sleutel. Regel 13 vangt een rode PR alleen zolang de run open is. Wordt de
PR na een afgesloten run opnieuw rood, ook op een nieuwe head, dan start de tick niets meer: dat is een
bekende beperking. `newIssue` laat zo'n issue met rust, ook als de sleutel verbruikt is; zonder
leesbare marker valt het issue door naar een gewone `/lighthouse-start-issue`-run. Ook `idle` laat het
issue met rust (geen markering, geen Teruggegeven): de Run van de job sluit het.

**Aanname over vertrouwen.** De tick leest de marker (pr, sha, ref) uit de body van een issue met het
label `dependabot-repair` dat de token-login schreef, net als de job (`FindDecisionIssue`). Het label
leggen vraagt triagerechten; `ref` moet met `dependabot/` beginnen en een geldige branchnaam zijn. Een
issue met het label maar van een andere auteur, zonder leesbare marker of met een andere `ref`, krijgt
geen fix-pr-start en valt door naar `newIssue`.

**Geen merge door tick.** Regel 7 slaat een issue met het label over: ook een Klaar-run met een groene
PR eindigt als Klaar, en een mens merget de Dependabot-PR. Dit is tijdelijk, tot #813. Ook een groene
PR met een open roborev-review eindigt zo als Klaar, zonder fix-pr-run: de tick merget deze PR's nooit. Het issue
sluit door de Run van de job zelf (de PR is gemerged, gesloten of weer groen en er is geen open run),
niet door `closeCheck`.

**De grens.** De prompt van de fix-pr-run en de body van het issue zeggen allebei: repareer alleen wat
de bump brak. Vraagt het meer (een API-wijziging die code herschrijft, een major-sprong, een
afhankelijkheid die weg moet), dan pusht de agent niets, zet zijn bevindingen als comment op het
issue en op de PR, en eindigt met een 🤖 Vraag. De grens wordt niet hard gemeten: er is geen
controle op het aantal bestanden of regels van de push, alleen deze opdracht.

**`[dependabot skip]` en wat Dependabot daarna doet.** Commits van de reparatie dragen geen
`[dependabot skip]`: met die tag force-pusht Dependabot over de fix heen, en de body verbiedt de tag
daarom. Zonder tag stopt Dependabot met rebasen; daarna is de PR van ons en lost fix-pr een conflict op
met een merge van de standaardbranch. Voor een groep geldt: een bewerkte PR rebaset Dependabot niet
meer, dus een gerepareerde groep-PR die open staat krijgt vermoedelijk geen nieuwe updates. Of de
backend van GitHub zo'n PR bij een nieuwe update toch sluit en vervangt, is niet na te gaan (die is niet
open source); een vervanger is een gewone kandidaat voor het volgende slot. Drie punten zijn bewust
besloten: de agent zet zijn voortgang in 🤖-comments op het issue, de grens is niet hard gemeten, en het
gedrag van een bewerkte groep-PR volgt uit de check *Gedrag van Dependabot nagelopen* in #865 na de
eerste rondes.

**Wat de pusher doet.** Een push naar `dependabot/*` is voor de workflow-pusher een gewone branch: de
branchregel (`^[A-Za-z0-9._/-]+$`) laat hem toe; er is geen beperking. De start van fix-pr op een
branch die alleen op origin staat gaat door de werkplek van de run (zie [workplace.md](workplace.md)). Het pad
van de kennforge-werkplek (`internal/workplace/kennforge/adapter.go`) is niet lokaal getest.

## Job `backlog-suggest`

De job laat per gediende repo het oordeel (`backlogjudge.Run`) de issues van de backlog in de open
milestones plaatsen en bewaart het resultaat voor het paneel onder de backlogrij van de Milestones-weergave
van `serve` (#439). Het `[[schedule]]`-blok noemt `job = "backlog-suggest"`; er zijn geen `params`.

```toml
[[schedule]]
name = "backlog-suggest"
job  = "backlog-suggest"
cron = "0 5 * * *"
```

Zet het blok pas als de host een binary draait die de job kent: een oudere binary weigert een
onbekende `job` of slaat de planning over (zie *Geplande runs*). Dit repo zelf heeft het blok sinds
de host `v0.31.0-dev.21` draait.

**Zonder werkplek.** Zoals `measure-recovery` en `dependabot-repair` draait de job in het proces van de
controller (`scheduled.Direct`): geen werkplek, geen branch, geen PR. De poort laat elk slot door; het
oordeel slaat over wat het niet kan oordelen. De claude van het oordeel komt uit de tick (`env.Judge`).

**Eén oordeel per repo.** Een tabelslot (`backlog_judgment`) laat per repo één oordeel tegelijk lopen, ook
tussen de tick en de knop *Judge now* van `serve`. Houdt een ander oordeel het slot, dan is de run klaar
met een regel `backlog-suggest: <repo>: a judgment already runs`, geen fout. Een slot ouder dan tien
minuten geldt als verlaten. Het laatste geldige oordeel staat in `backlog_suggestions`; een mislukt
oordeel laat het vorige staan en zet alleen een `last_error`.

**Niets naar de forge.** De job leest issues en milestones en schrijft alleen naar `lighthouse.db`. Wie
de suggesties wil zien, gebruikt `lighthouse backlog suggestions --repo <repo>` of het paneel; wie ze
opnieuw wil laten oordelen, `lighthouse backlog judge`. Wat een suggestie doet, beslist een mens.

## Exitcodes

| Code | Wanneer |
|---|---|
| 0 | Alle repo's zijn bedienbaar en hun precheck, gather en acties lukten (een uitgestelde start telt als gelukt), of een vorige tick draait nog |
| 1 | Minstens één repo overgeslagen (niet bedienbaar, of de gather mislukte), een mislukte actie in apply, een mislukte opruiming, of een fout (geen `XDG_RUNTIME_DIR`, geen token, ongeldige `host.toml`, database niet te openen) |

## Blokkades

Een voorganger is *actief* als hij `OPEN` is en geen gemergde PR heeft. Gesloten zonder merge telt als
vervallen. Een issue is *uitvoerend* als zijn laatste Handoff een `next` heeft buiten de spec-fase
(`/lighthouse-review-spec` en de spec zelf); een Handoff naar `writing-plans` of `/lighthouse-review-plan` is dus uitvoerend en parkeert.

- **Parkeren.** Heeft een uitvoerend issue in Controller een actieve voorganger, dan parkeert tick het.
  Eerst komt de comment `🤖 Geparkeerd` (`🤖 Parked`) met één regel
  `blocked_by: <repo>#<n> (<boardstatus>), …`; staat de voorganger niet op hetzelfde board, dan staat
  er geen status tussen haakjes; een tweede regel `stays: controller` zegt dat het issue op Controller
  blijft. Daarna krijgt het issue het label `blocked_issue`; de boardstatus blijft `Controller`, dus het
  item houdt zijn plek en het overzicht toont het onder *Waiting*. Latere ticks schrijven niets
  zolang de blokkade duurt. De run en de werkplek blijven staan. Een issue in de spec-fase blijft
  staan; de blokkade hindert pas bij een plan of bij uitvoering, dus de plan-handoff is een parkeerreden.
- **`blocked_external` op Controller.** Een open issue op Controller met het label `blocked_external`
  wacht en wordt niet geparkeerd: de tick start er niets voor (ook geen spec-fase), geeft het niet
  terug, verandert de status niet en telt het niet mee voor `reason_no_rule`. Gaat het label eraf, dan
  gelden weer de gewone regels. Met een datum gaat dat vanzelf:
  `lighthouse state label <nr> blocked_external --until <datum>` en daarna
  `lighthouse forge issue status <nr> Controller` laat het issue de dag na die datum aan de beurt
  komen. Een run die al liep toen het label erop kwam, wordt gewoon afgehandeld, met zijn merge en zijn
  fix-pr-start. Heeft het issue dan ook een actieve voorganger, dan kan de tick het nog wel parkeren;
  `blocked_issue` vervangt dan het label (één blokkadelabel per issue).
- **Afmaken.** Slaagt de comment maar mislukt het label, dan eindigt tick met
  exitcode 1 en bewaart hij de vingerafdruk van de repo niet. De volgende tick ziet zijn eigen
  Geparkeerd als laatste beurt en zet het label alleen opnieuw (`hold`). Hij post nooit een
  tweede Geparkeerd. Een halve parkering (comment gepost, label niet) wordt zo hersteld.
- **Unpark op Controller.** Een Controller-item met het label `blocked_issue`, een eigen Geparkeerd
  als laatste beurt en zonder `blocked_external`, waarvan geen voorganger meer actief is, krijgt alleen
  het label weg (`unpark` met `Action.Kept`: de status staat al op Controller). Een teruggekomen
  `needs_action` gaat nog steeds naar To do. De Handoff start in de tick erna: het weghalen van het
  label verschuift de vingerafdruk. Een issue dat een fix-pr-start krijgt blijft eerst staan.
- **Terugzetten (legacy).** Een To do-item dat `OPEN` is, waarvan de laatste 🤖-comment (Rebased niet
  meegeteld) een eigen Geparkeerd zonder `stays: controller` is, het park van vóór #1156 (auteur is de login van het token) en dat geen actieve voorganger
  meer heeft, gaat terug naar Controller (`unpark`): het label `blocked_issue` gaat eraf (ook als de
  unblock-lane het al weghaalde), een `needs_action` die de blokkade bewaarde komt terug (zie
  [developer/labels.md](developer/labels.md), *3- — de blokkade*; een mislukte terugzet is een
  logregel, geen mislukte `unpark`) en de status wordt Controller, of To do als `needs_action` terugkwam:
  dan handelt eerst de mens. Dat geldt ook voor een voorganger in
  een andere repo. De volgende tick start de laatste Handoff. Een To do-item met een `needs_*`-label of
  `blocked_external` wordt niet teruggezet.
- **Menselijk To do.** Een To do-item zonder eigen Geparkeerd als laatste protocol-comment (of met een
  van een andere auteur, of met een Geparkeerd dat op Controller blijft) raakt lighthouse nooit aan: een `To do` dat
  een mens zette blijft staan.
- **Bekende rest.** De gedeelde uitzondering van #1004 in `internal/issuestate` (`boardgate.go`,
  `controllerBlocker` en `MayActivate`) laat één actieve blocker door die op Controller staat, dus ook een
  geparkeerde; alleen `lighthouse triage` (`Target.SoleActive`) telt een geparkeerde blocker niet meer als
  actief. Een `forge issue status` of dependabot-repair voor een issue met zo'n blocker wordt daarom niet
  geweigerd maar doorgelaten. `board-start` gebruikt die uitzondering niet voor een geparkeerd issue op
  Controller: dat gaat pas naar In progress als geen enkele voorganger meer actief is, en een mislukte
  blockerlezing houdt het vast. Voor een issue op To do of On hold geldt de uitzondering daar nog wel.
  Een fix-pr-run op een geparkeerd item houdt het label: `keptUnpark` doet niets zolang er een
  fix-pr-start is, dus zo'n run draait met `blocked_issue` aan en het label gaat er pas af in een tick
  zonder fix-pr-start.
- **Legacy `On hold`.** Een bestaand `On hold`-issue met een eigen Geparkeerd wordt nog steeds naar
  Controller teruggezet, maar niets schrijft `On hold` meer; een mens op `On hold` blijft ongemoeid.
  Migratie van bestaande `On hold`-issues is een apart issue. `On hold` is geen verplichte
  boardstatus meer.
- **Commentaarlezing voor To do.** Voor To do-items leest tick de comments alleen als de
  `updatedAt` van het item veranderde (`tick_state`-sleutel `todo`); de eerste tick na de
  uitrol leest elk open To do-item zonder blokkadelabel één keer.

## Na afloop van de gebruiksweek

Een mens kan een issue aan de controller geven met de keuze *na afloop week*: het staat op `Controller`,
maar er start niets voor tot het weekvenster van Claude is gereset. Dat spaart de rest van het
weekbudget voor interactief werk. Het werkt met een board en met `[forge] status = "labels"`.

| Commando | Gevolg |
|---|---|
| `lighthouse state controller <nr> --after-week` | status `Controller`, start pas na de reset |
| `lighthouse state controller <nr>` | status `Controller`, start zodra de remmen het toelaten; een eerdere keuze vervalt |
| `lighthouse state controller <nr> --withdraw` | status `To do`; een eerdere keuze vervalt |

- **Vastlegging.** De keuze is een marker-comment (`"kind":"after_week"`) met het resetmoment
  `reset_at` uit de meting van `lighthouse usage` op de machine van het commando. De nieuwste marker van een auteur uit
  `answer_permissions` telt; het commando weigert een token-login die daar niet in staat.
- **Wachten.** Zolang het venster loopt, stelt decide elke start, hervatting en fix-pr van het issue uit
  met `after week: waits for the reset of the week window at <moment>`, ook als alle remmen open zijn en ook in
  `lighthouse run`. Een lopende run gaat door, en een pusher of merge ook: die draaien geen sessie. De regel
  staat in `lighthouse runs` en in het blok *Queue* van `lighthouse serve`.
- **Na de reset** telt het issue in de eerste tick mee als een gewoon `Controller`-issue, met de gewone
  remmen en volgorde. Reset het venster eerder dan gemeten, dan eindigt het wachten ook eerder.
- **Niet gemeten.** Kende het commando het resetmoment niet, dan neemt de tick zijn eigen meting. Is die er
  ook niet, dan wacht het issue met `after week: reset of the week window not measured`.
- **Met de hand op het board.** Wie het issue zelf op `To do` zet, laat de marker staan: terug op `Controller`
  in dezelfde week wacht het nog steeds. `lighthouse state controller <nr>` haalt de keuze weg.

## Tegenspraken

Een open issue kan zichzelf tegenspreken: een wachtlabel zonder `blocked_by`-relatie, een open blocker
zonder label, een issue op een actieve status dat geblokkeerd is. De tick leest zulke issues bij elke
beslissing goed genoeg om te parkeren of te wachten, maar meldt ze niet. `internal/contradiction` meldt
ze, zonder model en zonder te schrijven: elke melding is vers uit de forge gemeten en verdwijnt zodra
de forge klopt. De melding krijgt geen label en geen comment; `Fix` is een commando dat een mens zelf
draait.

| Sleutel | Wat klopt niet | Herstel (`Fix`) |
|---|---|---|
| `blocked-without-relation` | Label `blocked_issue`, maar geen `blocked_by`-relatie. | `lighthouse forge issue edit <nr> --remove-label blocked_issue` |
| `blocked-lapsed` | Label `blocked_issue`, maar elke blocker is gesloten of heeft een gemergde PR. | `lighthouse forge issue edit <nr> --remove-label blocked_issue` |
| `relation-without-label` | Een actieve blocker (zie *Blokkades*), maar geen label `blocked_issue` of `blocked_external`. Een enige actieve blocker die zelf op Controller staat of een open run heeft is de uitzondering van #1004 en geen melding. | `lighthouse forge issue edit <nr> --add-label blocked_issue` |
| `two-wait-labels` | `blocked_issue` en `blocked_external` staan samen. | `--remove-label blocked_issue` zonder actieve blocker, anders `--add-label blocked_issue --remove-label blocked_external`. Zijn de blockers niet gelezen (buiten het board, zonder board, GitLab), dan is `Fix` leeg: welk label weg moet is dan niet te zeggen |
| `active-status-with-block` | Status `Controller` of `In progress`, maar het issue is geblokkeerd. Een issue dat de tick zelf parkeerde (🤖 Geparkeerd) en de uitzondering van #1004 zonder label zijn geen melding. | `lighthouse forge issue status <nr> "To do"` |
| `closed-milestone` | Open issue in een gesloten milestone. | `lighthouse forge issue edit <nr> --milestone <open milestone>` |
| `wait-cycle` | Het issue zit in een cyclus van `blocked_by`-relaties: elk wacht op een ander, dus geen van hen komt vrij. De melding noemt de kortste cyclus door het issue. | Geen commando (`Fix` is leeg): de reden noemt de relatie die weg moet, het weghalen is een menselijke keuze |

De labelnamen zijn die van de repo (`[labels]` in `lighthouse.toml`); de tabel noemt de standaardnamen.
Een blocker draagt de boardstatus van zijn eigen item, ook van een andere repo op hetzelfde board: zo
ziet de uitzondering van #1004 een blocker op Controller.

### Waar je de meldingen ziet

- **Inbox, stapel *Contradictions*.** `GET /api/inbox` draagt `contradictions` en `contradictions_unchecked`
  naast de stapels *Needs action now* en *Needs session now*; de pagina toont ze als een eigen stapel met per
  melding de reden en het herstelcommando om te kopiëren. De stapel leest alleen de laatste meting en
  wacht nooit. `lighthouse inbox` leest ze vers; een repo waarvan die lezing mislukt geeft één regel
  `all` met reden `lezing mislukt: <fout>`, zoals de server, en de rest van de inbox blijft staan. Een
  runs-database op het standaardpad die niet te openen is maakt alleen de run-regels *niet gecontroleerd*.
- **CLI.** `lighthouse contradictions [--repo owner/name] [--json]` leest per repo vers en drukt per
  melding `#<nr>  <regel>  <reden>` met daaronder `herstel: <commando>` (bij meer dan één repo
  `owner/repo#<nr>`). `--json` geeft `findings` en `unchecked`, nooit `null`.

| Exitcode | Wanneer |
|---|---|
| 0 | Alles klopt, ook als alleen regels niet gecontroleerd konden worden |
| 1 | Minstens één melding |
| 2 | Configuratie of forge stuk, of verkeerd gebruik |

### Zonder meting

Een regel die niet gemeten kan worden is nooit stilzwijgend "klopt": hij staat als *niet gecontroleerd*
in de uitvoer (CLI: `niet gecontroleerd: <regel> — <reden>`; Inbox: `contradictions_unchecked`), één
keer per regel en repo. Exitcode 0 blijft dan staan; de regel staat er wel.

| Situatie | Niet gecontroleerd |
|---|---|
| GitLab | De vier blockerregels (`blocked-without-relation`, `blocked-lapsed`, `relation-without-label`, `wait-cycle`): `BlockedBy` onderscheidt op GitLab Free "geen relaties" niet van "niet leesbaar". De andere regels meten wel |
| Repo zonder board | De vijf regels die de boardstatus of de blockers lezen (`blocked-without-relation`, `blocked-lapsed`, `relation-without-label`, `active-status-with-block`, `wait-cycle`); de label- en milestoneregels meten |
| Open issue buiten het board | `off-board`, één regel met de nummers; voor die issues vallen dezelfde vijf regels weg, de rest meet |
| Geen runs-database | `relation-without-label` en `active-status-with-block` (`open runs niet te lezen`): zonder open runs is de uitzondering van #1004 niet te beoordelen. De CLI leest de database van `--db` (standaard de datamap) |
| Server: nog geen momentopname | Per repo één regel `all`, reden `nog niet gelezen` |
| Server: lezen mislukt | Per repo één regel `all`, reden `lezing mislukt`; dat geldt ook als de laatste goede momentopname ouder is dan de drempel |
| Repo niet te openen (CLI) | Per repo één regel `all`, reden `lezing mislukt: <reden>`, naast de regel op stderr; in tekst en `--json` |

Een leesfout van de forge in `lighthouse contradictions` is geen *niet gecontroleerd* maar exitcode 2,
met de repo voor de melding: een half resultaat bestaat niet. `lighthouse inbox` maakt er per repo één
regel `all` van, zoals de server.

### Belasting van de server

`lighthouse serve` krijgt per repo een derde `Refresher` (`contradictions`, naast `overview` en
`planning`, zie [architecture/server.md](architecture/server.md)) met de intervallen van `planning`.
Dat is extra forgelast: tot nu las de server alleen `BoardStatuses`, de nieuwe refresher leest per repo
elke `PrioritiesInterval` het hele board met `BoardItems` (per geblokkeerd item een blocker-lezing,
per sluitende PR een verrijking), plus één `Planning` en voor een issue op Controller met een blokkade
één `Comments`. Op een board dat meerdere repo's delen leest elke repo het hele board; dat is
aanvaard. De `Planning`-lezing blijft conditioneel ([priorities.md](priorities.md#laden-per-repo)). Bij
een Projects-board loopt de lijstlezing via REST en kan de 304-cache hem beantwoorden; bij
`forge.status = "labels"` is de boardlezing GraphQL en kent hij die winst niet.

### Job `issue-contradictions`

De vaste regels hierboven zien alleen labels, relaties, status en milestones. Of twee issues elkaar
in hun tekst tegenspreken, vraagt lezen: dat doet de geplande job `issue-contradictions`
(`internal/scheduled/issuecontradictions`) met een model, en ook hij meldt alleen.

- **Ritme.** Wekelijks (`cron = "0 7 * * 1"` in `lighthouse.toml`). `Gate` start geen model: hij
  leest de open issues en vergelijkt hun vingerafdruk met die van de vorige ronde. Gelijk is een
  skip (`no issue changed since the last round`).
- **Vingerafdruk.** Een sha256 over per issue `nummer|staat|titel|sha256(body)|labels|milestone`,
  gesorteerd op nummer. `updated_at` en comments tellen niet mee: een nieuwe comment alleen start geen
  ronde. Het beslisissue van de job zelf telt niet mee. De vorige waarde staat in de marker van het
  open beslisissue; zonder open beslisissue in de `Head` van de laatste geslaagde run van de
  schedule, dus een mislukte run meet de week erna opnieuw.
- **Corpus en gereedschap.** `Stage` schrijft de open issues (titel, labels, milestone, body
  afgekapt op 2000 tekens, de laatste drie comments op 1000, samen hoogstens 400000 bytes) naar
  `.lighthouse/run/issue-contradictions-corpus.json`, met bovenaan de sleutels van de vaste regels,
  die het model niet meldt. De skill `lighthouse-issue-contradictions` krijgt alleen `Read`, `Glob`,
  `Grep` en `Write`: nooit `Bash` of `Agent`, want daarmee kon hij een gecontroleerd issue wijzigen.
  Hij schrijft één bestand, `issue-contradictions-result.json`.
- **Check.** Het corpus is geen gezag. `Check` leest elk genoemd issue opnieuw van de forge, afgekapt
  zoals het corpus, en weigert een kandidaat zonder minstens twee nummers, zonder citaat per issue, met
  een citaat dat niet letterlijk in titel, body of laatste comments staat, of met een gesloten issue
  of het beslisissue zelf.
- **Afgewezen kandidaten.** Elke kandidaat heeft de sleutel `<gesorteerde nummers>|<type>` en een
  vakje *Afgewezen*. Onderaan de body staat een machineblok (HTML-commentaar met JSON) met per sleutel
  de vingerafdruk van elk betrokken issue. Een afgevinkte kandidaat waarvan geen issue veranderde,
  neemt de job ongewijzigd en afgevinkt mee, ook als het model hem niet opnieuw meldt; een nieuwe
  melding ervan komt niet terug. Verandert een betrokken issue (titel, body, labels, staat,
  milestone), dan vervalt de afwijzing en komt een nieuwe melding terug met een leeg vakje.
- **Finish.** De enige forge-schrijver, en hij schrijft alleen het beslisissue: hoogstens één, met
  label `labels.needs_session` plus de `labels` van de params. Een update bewaart de vorige body als
  comment. Zonder open beslisissue en zonder terugkerende kandidaat maakt hij niets; de vingerafdruk
  staat dan in de `Head` van de run, zodat de volgende `Gate` overslaat.

| Param | Standaard | Betekenis |
|---|---|---|
| `command` | `/lighthouse-issue-contradictions` | De skill die de sessie start. |
| `tools` | `Read Glob Grep Write` | Het gereedschap van de sessie; alleen een deel van deze vier mag. |
| `max_runtime` | `30m` | Maximale duur van de sessie. |
| `labels` | geen | Extra labels op het beslisissue. |

## Teruggegeven en het statusmodel

Elke 🤖 Teruggegeven die niet op een onderzoek wacht (zie *Het onderzoek van een Teruggegeven*) zet
het issue op `To do` met één label en laat de Priority staan; ook een issue dat een mens op In
progress zette terwijl er een run open was. De volgorde is: comment,
label en status, dan de run sluiten. Mislukt het label, dan blijft de run open.

| Reden op de Teruggegeven | Label |
|---|---|
| `reason_needs_brainstorm` | `needs_session` |
| `reason_interactive` | `needs_session` |
| regel 13 met actieve blokkade | `blocked_issue` |
| `reason_investigate_wrote` | `needs_action` |
| `reason_no_handoff` | `needs_action` |
| `reason_sensitive_refs` | `needs_action` |
| een 🤖 Onderzocht | het `label` van de comment (`needs_session` of `needs_action`; een onbekend label geeft `needs_action`) |
| alle andere redenen | `needs_action` |

- Een eigen Teruggegeven als laatste protocol-comment van een Controller-issue zonder open run en zonder
  blokkadelabel wordt opnieuw teruggegeven (label en To do), tenzij het een Teruggegeven is die op het
  onderzoek wacht (zie *Het onderzoek van een Teruggegeven*); post een Handoff om te hervatten. Na een
  🤖 Onderzocht staat het issue met zijn label op To do: een mens hervat met een Handoff (een antwoord
  hervat niet: `answer()` vraagt een Vraag), een nieuw
  onderzoek komt er niet vanzelf.
- **Afhandelen zonder label.** `lighthouse handle-return <nr> [--note <tekst>]` handelt de laatste
  Teruggegeven van een issue af met een `🤖 Afgehandeld` (met `returned:` de URL van die Teruggegeven
  en, met `--note`, een regel `note:`). Het commando werkt alleen als de laatste kop van het issue een
  Teruggegeven is en de token-login vertrouwd is (`[dispatch] answer_permissions`); een Afgehandeld
  van een onvertrouwde auteur telt niet. Label en `To do` blijven staan en de Teruggegeven wordt niet
  aangeraakt. De lijst Returned van `lighthouse serve` toont het issue dan niet meer; `idle` wacht op een
  vertrouwde Afgehandeld en geeft het issue niet opnieuw terug. Een nieuwe Teruggegeven vult de lijst
  weer. Een Controller-issue zonder label met een Teruggegeven die op het onderzoek wacht
  (`finishReturn`) blijft na `handle-return` op Controller staan en wordt niet onderzocht.
  `/lighthouse-start-issue` roept `handle-return` zelf aan wanneer een mens een issue buiten een
  controller-run oppakt en de laatste kop een Teruggegeven is.
- **Uitrol.** Na de upgrade gaan bestaande Controller-issues waarvan de laatste protocol-comment een
  eigen Teruggegeven is (geen blokkadelabel, geen open run) één keer naar To do met een label
  (`needs_action`, tenzij de redentekst anders afbeeldt). Is die Teruggegeven van de tick en zonder
  `step`, met een reden die een onderzoek toelaat, dan gaat eerst het onderzoek: `investigate` loopt
  vóór `finishReturn` en kent geen tijdgrens, dus ook een oudere eigen Teruggegeven op Controller
  zonder label wordt onderzocht.
- Een eerste mislukte start blijft op Controller zonder label (er komt een tweede poging); pas de
  tweede poging geeft het issue terug.

- **Teruggaven zonder vervolg.** Een Controller-issue dat nergens meer heen kan, krijgt een Teruggegeven
  met een reden in plaats van te blijven staan:
  - `reason_*` voor een beantwoorde Vraag zonder run of zonder bekende sessie (ook de sessie van een
    ander issue);
  - een PR die gesloten is zonder merge, na de eindhandoff (een oudere, verlaten PR blokkeert het
    eindcommando niet). Sluit in dezelfde tick nog een open run op die PR (regel 11), dan geeft
    alleen die sluiting het issue terug: één Teruggegeven per issue per tick;
  - een geparkeerde run waarvan de marker weg is (de marker is niet onleesbaar en de markers zijn
    compleet gelezen).
- **Vangnet.** Een Controller-issue waar geen enkele regel iets voor doet, wordt na drie volledige
  gathers (drie evaluaties, ruim een uur) teruggegeven met `reason_no_rule` en de eerste regel van het
  laatste protocol-comment. De teller staat in `tick_state`, kind `fingerprint`, sleutel `idle`, en telt
  per volledige gather; een issue dat in een evaluatie niet idle is, valt uit de teller. Het vangnet
  laat een issue met rust bij een pauze (een marker, of `MarkersIncomplete`: kon één node-marker niet
  gelezen worden, dan telt die evaluatie voor de hele repo niet), een open run, een bezette werkplek,
  een open PR en een open vraag. Alleen een open PR houdt het vangnet tegen: een PR die na de
  eindhandoff gemerged is niet, want idle komt na de close-check, die dan al liep of niet van
  toepassing is. Een Teruggegeven van de eigen bot-login als laatste protocol-comment stopt het
  tellen tot er een nieuw protocol-comment komt.

## sensitive-refs

Staat het component `sensitive-refs` met naam op `on` (zie [sensitive-refs.md](sensitive-refs.md)),
dan doet de tick vier dingen extra.

- **De lijst kopiëren.** `syncSensitiveRefsLists` leest per repo de namenlijst op de host en schrijft
  een kopie naar `<state>/sensitive-refs/<owner>__<repo>.txt`, waar de runs van die tick hem lezen. Is
  de lijst weg, leeg of onleesbaar, dan komt er een marker `unreadable` in plaats van een kopie, en
  wordt de tick rood met één regel. Staat het component uit, dan verdwijnt een oude kopie.
- **Uitstel.** Ontbreekt de lijst, dan stelt Decide elke start, hervatting en beoordelaar van die repo
  uit met `sensitive-refs: list missing`. Een push valt hier niet onder.
- **Beperking: nodes.** De kopie staat in de state-map van deze tick. Een start of hervatting (ook een
  beoordelaar) die naar een andere node gaat, wordt daarom uitgesteld met `sensitive-refs: list not
  available on node`. Een repo die aan een node is vastgepind draait niet tot het component uit staat
  of het profiel verandert. Een run die al op een node open stond toen het component aanging, werkt
  met de lijst van die node; alleen als de check daar een schrijfactie weigerde en de run zonder
  Handoff eindigt, komt hij terug als `reason_no_handoff` in plaats van `reason_sensitive_refs`: zijn
  marker staat op de node.
- **Een geweigerde run.** Schreef een run met een marker `sensitive-refs.json` zonder Handoff en
  zonder PR, dan geeft de tick hem terug met `reason_sensitive_refs`; bij een onderzoeksrun wint
  `investigate_wrote` als die ook geldt.
- **Een geweigerde Teruggegeven.** Weigert de check de Teruggegeven van de tick, dan volgt een poging
  zonder detail en daarna een met alleen de vaste reden en de sessie (geen reden-argument, geen
  transcriptlink); die sluit de run. Alleen als de check niet kan draaien blijft de run open en
  probeert de tick het elke tick opnieuw, zonder verzoek naar de forge.

## `needs_*` op Controller

Een `needs_*`-label op een Controller-issue start geen run. Zonder open run gaat het issue naar
`To do` en blijft het label staan; een open run loopt door. Een groene fix-pr-PR (de `fix.merge`-push)
gaat nog altijd vóór de needs-check langs.

## `lighthouse gather`

```bash
lighthouse gather <repo-dir> [--db <pad>]
```

Bouwt de snapshot van één repo zoals tick dat doet, en schrijft hem als JSON naar stdout (twee
spaties inspringing, `"version": 1`, tijden in UTC). Het gebruikt hetzelfde token, dezelfde
`host.toml` en dezelfde database als tick, maar neemt geen `tick.lock`, draait geen precheck en
bewaart geen stand in `tick_state`. De repo moet bedienbaar zijn (zie *Vereisten per repo*).

De uitvoer op een nep-GitHub is de fixture
[`internal/dispatch/testdata/snapshot.json`](../internal/dispatch/testdata/snapshot.json): daarop
wordt decide getest.

## `lighthouse run`

```bash
lighthouse run <owner/name>#<issue> [--db <pad>]
```

Start of hervat één issue nu, zoals de volgende tick dat zou doen. De repo moet in
`[dispatch] repos` staan (gezocht op de `repo` uit zijn `lighthouse.toml`) en bedienbaar zijn; anders
stopt `run` met exitcode 1, bijvoorbeeld met `run: <owner/name> is not in [dispatch] repos of <pad>`.
Hetzelfde token, dezelfde `host.toml` en dezelfde database als tick.

`run` neemt geen `tick.lock` en draait geen precheck: het doet een volledige gather van de repo, dan
decide, en voert alleen de acties van dat issue uit van de soort `close`, `defer`, `start` of `resume`.
De `close` gaat mee, want een open run die in deze beslissing sluit (bijvoorbeeld op een 🤖 Vraag met
een antwoord), zou de claim van de hervatting anders laten mislukken. Een Teruggegeven, een Klaar en
een 🚀-herstel laat `run` aan de tick. Hetzelfde geldt voor parkeren, afmaken en terugzetten (zie
*Blokkades*): een uitvoerend issue met een actieve voorganger geeft in `run` dus `nothing to start`. `run` bewaart geen vingerafdruk in `tick_state` en ruimt geen workspaces op:
dat doet alleen de tick.

Het eindigt met één regel op stderr, alle vijf met exitcode 0:

- `lighthouse: started <repo>#<n>`;
- `lighthouse: deferred <repo>#<n>: <reden>` (buiten het `night`-venster, of een bezette werkplek);
- `lighthouse: not accepted <repo>#<n>`: de werkplek weigerde de launch. Onder de 🤖 Gestart staat
  een Teruggegeven met de reden, de run is gesloten als `start_failed`, en de volgende tick behandelt het als elke mislukte start
  (een tweede poging, na twee mislukte pogingen een Teruggegeven);
- `lighthouse: the pusher of <repo>#<n> starts at the next tick`: decide plant een pusher, en die
  start alleen de tick;
- `lighthouse: nothing to start for <repo>#<n>`, ook als de tick de claim van dezelfde trigger net
  won: dan post `run` niets (zie *De volgorde van een start*).

Een mislukte actie geeft `lighthouse: apply <repo>: <fouten>` en exitcode 1. Wat apply onderweg meldt,
staat ervoor op stderr, zoals bij tick.

`run` start nooit een pusher: ook een handoff `next: push-workflows` laat het aan de tick, net als het
parkeren en het terugzetten. Een groene PR waarop de pusher pushte, merget via de merge-pusher; de
sluiting van de run die de PR aan die pusher overdraagt laat `run` dan ook liggen. Zonder die pusher
bleef er geen open run over die de merge opnieuw plant.

## De rem

Decide geeft de starts en hervattingen in deze volgorde: eerst de Priority-band, dan het prio-gewicht
van hoog naar laag, dan het tijdstip van de trigger, dan repo en issue. Priority is een handmatige
override op dat gewicht: `P0` gaat vóór alles, `P1` of een lege Priority volgt het gewicht, `P2` komt
achter alles. Het gewicht is dat van [`priorities.md`](priorities.md) (#445): de rang van de
milestone (`Priority: N` in de beschrijving van een open milestone; bij M milestones met een rang is
de factor M min de plaats, vanaf 0, waarop die rang voor het eerst staat in de oplopend gesorteerde
rangen, zodat gelijke rangen een factor delen en een gat geen factor kost: rangen 1, 2, 5 geven 3, 2,
1 en rangen 1, 1, 3 geven 3, 3, 1) plus, per issue dat op dit issue wacht, diens factor maal
2^(k-1), met k de langste afstand, maal het aandeel van dit issue in het wachtende issue (dat deelt zijn waarde in gelijke delen over zijn blockers; vastzittend werk, `blocked_external` direct of via een keten, geeft alles aan zijn vastzittende blockers en niets aan gewone); een cyclus telt als één groep. De tick leest daarvoor
`PrioInputs` (open issues met hun milestone en de open milestones) en leest geen
`ClosedInMilestone` en geen `blocked_by`. Op GitHub gaat dat via de ETag-transport, zodat een
ongewijzigde pagina een `304` is; GitLab heeft die transport niet en leest de pagina's elke keer
helemaal. De blokkeerders komen uit het bord: de graaf bestaat uit de `BlockedBy` van elk bord-item van
de repo. Een open blokkeerder buiten het bord telt dus wél mee (hij staat in de open issues en krijgt
de factor van het bord-item dat op hem wacht), maar een wachtende buiten het bord niet: zijn
`BlockedBy` is onbekend, dus hij voegt niets toe aan het gewicht van zijn blokkeerder, en een keten
die via zo'n issue loopt houdt daar op. Een blokkeerder in een andere repo telt nooit mee. Daarin
kunnen de tick en `/api/priorities` verschillen. Prepare (de precheck van elke tick) leest
`PrioInputs` niet; het bewaart alleen de graaf van het bord. Complete leest het, dus alleen voor
een repo die due is, en alleen als er minstens één item overblijft; een fout daarin is de fout van
Complete, nooit een gewicht van 0. Een rustige tick wordt er dus niet langer van.

Voor elke start of hervatting die decide kiest, toetst tick één gedeelde rem over alle repo's van de
host. Per kandidaat, in deze volgorde; de eerste dichte rem geeft de uitsteltekst:

| Rem | Dicht als | Uitsteltekst |
|---|---|---|
| Pauze | de pauzevlag geldt (zie *Pauze*) | geen: de start valt weg, zonder defer |
| Usage | niet gemeten, of `session_pct` >= `halt_pct_session`, of `week_pct` >= `halt_pct_week` | `usage: not measured`, met een bekende fout `usage: not measured (since 16:05: no session window in /usage output)`, of `usage: session 87%, week 40%` |
| Geheugen | `MemAvailable` niet gemeten, of `MemAvailable - n x reserve_per_run_gb < min_mem_available_gb` | `memory: MemAvailable not measured` of `memory: MemAvailable 9.5 GiB - 1 x 3 GiB < 8 GiB` |
| Geheugendruk | PSI `full` `avg60` (uit `/proc/pressure/memory`) >= `max_mem_pressure_pct`; `0` = uit; niet gemeten = open | `memory: pressure full avg60 10.1 % >= 5.0 %` |
| CPU-druk | PSI `some` `avg60` (uit `/proc/pressure/cpu`) >= `max_cpu_pressure_pct`; `0` = uit; niet gemeten = open | `cpu: pressure some avg60 30.0 % >= 25.0 %` |
| Plekken | `in_use` plus de al toegelaten starts >= `slots` | `slots: 4 of 4 in use` |
| Milestone-plek | de start is van een issue zonder open milestone, de repo heeft minstens één open milestone, en na de al toegelaten starts is er nog maar één plek vrij (of minder) | `milestone: 1 of 3 slots free, one kept for milestone work` |
| Software | profiel `software`, en `software_in_use` plus de al toegelaten software-starts >= `max_software` | `software: 2 of 2 in use` |

- Triage gebruikt dezelfde uitsteltekst voor de usage-rem.
- **Milestone-plek.** Wie met milestones werkt, zegt daarmee wat belangrijk is; de volgorde helpt
  alleen tussen starts die tegelijk klaarstaan, niet als de plekken al vol zitten met werk zonder
  milestone. Daarom houdt de rem de laatste vrije plek vrij: een start van een issue zonder open
  milestone wacht zolang er nog maar één plek vrij is, in een repo met minstens één open milestone.
  Er is geen instelling voor. Grenzen: een prio-gewicht boven 0 telt als werk met prioriteit, en
  `P0` gaat voor de regel; een run die al een plek heeft, een hervatting en elke fix-pr-start vallen erbuiten; bij één
  plek in totaal geldt de regel niet; op een node telt hij per node. Heeft de repo geen open
  milestones, dan verandert er niets. Een milestone zonder `Priority: N` telt wel als milestone. De
  reden staat bij het issue in de Queue.
- **Geheugendruk.** De rem stelt een start of hervatting uit als de geheugendruk van de host hoog is,
  ook als `MemAvailable` ruim genoeg is. Hij leest niet de regel `some`, maar alleen de regel `full` van
  `/proc/pressure/memory` (PSI): het deel van de tijd dat alle taken tegelijk op geheugen wachten. Reden
  voor `full` boven `SwapFree`: swap die voor 98 % vol staat bij PSI 0.0 is een host die rustig loopt,
  en die mag de rem niet sluiten; de druk zelf is wat de host vertraagt. Reden voor `avg60` boven
  `avg10` of `avg300`: `avg10` springt op een korte piek (een build die even aanzwelt) en `avg300`
  reageert te laat; een minuut volgt een aanhoudende toestand en negeert een piek. Dezelfde rem geldt
  niet voor een handmatige start, een run op een node, een lopende run (die wordt nooit gestopt) of een
  close- of post-actie. Een niet gemeten druk laat de rem open: een ontbrekend `/proc/pressure/memory`
  (een kernel zonder PSI) zonder melding, een onleesbaar of niet te ontleden bestand met één
  regel op stderr. Dat is een bewuste uitzondering op "niet gemeten sluit de rem" voor de andere
  remmen, omdat een host zonder PSI anders nooit meer start. De waarde 10.1 in de fixture van het
  issue is een aangenomen waarde en de standaard 5.0 is een gekozen waarde, niet afgeleid uit metingen.
- **Ruling AC4.** Een host met PSI boven 5.0 en zonder sleutel `max_mem_pressure_pct` stopt met
  starten: de rem staat standaard aan waar PSI leesbaar is. Wie dat niet wil, zet de sleutel op `0`.
- **CPU-druk.** De rem stelt een start of hervatting uit als de CPU-druk van de host hoog is, ook
  als het geheugen ruim genoeg is. Hij leest de regel `some` van `/proc/pressure/cpu` (PSI), niet
  `full`: bij een hele host komt `full` voor CPU zelden voor, en `some` is het deel van de tijd dat
  minstens één taak op CPU wacht. Reden voor `avg60`: een minuut volgt een aanhoudende toestand en
  negeert een korte piek, net als bij geheugendruk. De standaard 25.0 ligt ruim boven de 3,4 % van
  11:44 en is een gekozen waarde, niet afgeleid uit metingen. De rem geldt niet voor een handmatige
  start, een run op een node of een lopende run. Een niet gemeten druk laat de rem open, zoals bij
  geheugendruk, zodat macOS zich gedraagt als nu.
- **Ruling CPU-druk.** De rem staat standaard aan waar PSI leesbaar is; `max_cpu_pressure_pct = 0`
  zet hem uit. De rem houdt alleen nieuwe starts tegen en remt een lopende run niet af. Een
  CPU-grens per run (CPUWeight/CPUQuota) valt buiten dit issue, omdat software-runs in de cgroup
  van de gedeelde container draaien.
- **Verband met `slots`.** Met een rem op CPU- en geheugendruk kan `slots` hoger staan, omdat de
  rem de pieken opvangt; `slots` zelf verandert niet.
- Een run op een node (zie *Nodes* hieronder) kent een eigen rem: geen geheugentoets (het geheugen is
  niet van deze host) en de plekken van die node in plaats van `slots`. De pauze, usage en software
  gelden voor elke run. Uitstelteksten: `slots: 2 of 2 in use on <naam>` en, als het profiel zijn node
  uit `host.toml` kwijt is terwijl er nog runs op staan, `slots: node <node_id> not configured`. Een
  geparkeerde hervatting op een node telt mee maar wordt niet door de plekkenrem tegengehouden.
- De rem houdt alleen starts en hervattingen tegen. De afloop van open runs (sluiten, Teruggegeven,
  stoppen, 🤖 Klaar, zie *Afloop*) gaat door, ook tijdens een pauze of bij een dichte usage-rem.
  Twee uitzonderingen. De eerste is de merge van regel 7. Een pauze, een item buiten `Controller`
  en een actieve blokkeerder houden de merge tegen (net als `UNKNOWN` of checks `PENDING`), en de
  run blijft dan open. Alleen de time-out (regel 19, bij `max_runtime` > 0) geeft hem dan nog
  terug, met *time-out (max_runtime)*. De tweede is de fix-pr-handoff van regel 13. Stelt de rem
  de fix-pr-start uit, of houdt de pauze hem tegen, dan sluit de run niet. Hij blijft open tot de
  start doorgaat, in de tick waarin de rem opengaat.
- Een push (handoff `push-workflows`, het antwoord `push`, of de merge door de pusher) toetst alleen
  Pauze en Usage, net als een gewone handoff-start: Geheugen, Plekken en Software slaat hij over.
  Is de rem dicht, dan blijft de handoff of de merge-rij open en probeert de volgende tick het opnieuw.
  De pusher zelf controleert de pauzevlag ook, als stap 6 van zijn vloer.
- De beoordelaar van `ci-rerun` toetst ook alleen Pauze en Usage: hij is één `claude`-aanroep over een run die open
  blijft. Is de rem dicht, dan blijft die run open en beoordeelt een latere tick de job.
- `n` bij Geheugen is het aantal starts en hervattingen dat deze tick al door de rem kwam: een net
  gestarte run reserveert van dezelfde meting.
- `in_use` komt uit de database en geldt voor de hele host: de open runs over alle repo's, plus de
  geparkeerde runs (een marker met `controller: true` waarvan de laatste run van de sessie nog
  hervatbaar is). `software_in_use` telt daarvan de runs met profiel `software`.
- Een run die in deze tick sluit, geeft zijn plek al aan de starts van deze tick: een plek van de
  host, op een node de plek van die node, en bij profiel `software` ook zijn software-plek. Drie
  sluitingen geven niets vrij. Een geparkeerde run blijft in `in_use` tot zijn usage-hervatting.
  De fix-pr-handoff van regel 13 geeft niets vrij voor een ander: de fix-pr-start erft de plek
  (zie hieronder). Een merge
  (regel 7) laat de run open als GitHub hem weigert; zijn plek komt pas de tick erna vrij. Mislukt
  de stop van een sessie, dan draait er één tick een run boven `slots` of `max_software`. De
  volgende tick telt beide, laat geen start door en stopt de sessie alsnog (na een Teruggegeven via
  regel 4).
- Een usage-hervatting (de geparkeerde run na de reset, trigger `usage`) slaat Plekken, de milestone-plek
  en Software over en telt er niet in mee: de run zit al in `in_use`. Hij telt wel mee in `n` van Geheugen.
- Hetzelfde geldt voor de fix-pr-start van regel 13, als hij op de node en met het profiel van de
  run komt die in dezelfde tick sluit: die run zit al in `in_use` (of in de plekken van zijn
  node). Telde hij als nieuwe run, dan hielden open runs die op een rode PR wachten bij volle
  plekken elkaars plek vast: geen start, dus geen afsluiting (#334). Plaatst de keuzeregel de
  start op een andere node, of met een ander profiel (software of niet), dan telt hij als nieuwe
  run: de plek van de sluitende run komt daar niet vrij.
- Een marker met `pause: true` hervat zodra er geen pauze meer geldt, ook vóór zijn `reset_at`; de
  toets `reset_at <= nu` slaat tick bij hem over.
- Een marker die nooit meer hervat (de laatste run sloot als Handoff, Vraag of Klaar, de herkansing
  is op, de laatste run sloot als `parked` maar de sleutel van de marker is al gebruikt, of het
  issue is gesloten of uit Controller en On hold) ruimt tick op, anders bleef hij in
  `in_use` tellen. Een marker van een repo die deze tick niet gathert, blijft staan.
- De uitgestelde starts staan met hun titel en reden in de tickstand (`tick_state`, soort
  `deferred`, sleutel het issuenummer of `scheduled:<naam>`); de blokken *Queue* (elke reden behalve `night`) en *Night* tonen ze. Bij een
  pauze valt de start weg zonder defer, zodat tick zijn vingerafdruk bewaart; de pauzevlag zit zelf
  in de vingerafdruk.
- [`lighthouse run`](#lighthouse-run) toetst alleen Pauze en Usage. Geheugen, Plekken, de milestone-plek
  en Software slaat het over: wie een issue met de hand start, beslist zelf.

De markers en de pauzevlag staan beschreven in [usage-gate.md](usage-gate.md) (*Contract*).

## Een storingsrem die lang dicht blijft

Een storing is een rem die dicht staat omdat een meting ontbreekt, niet omdat een grens bereikt is
(#787). Elke tick legt ze vast in de tabel `brake_faults` van `lighthouse.db`, één periode per storing:

| Rem | Storing wanneer | Reden |
|---|---|---|
| Usage | de usage is niet gemeten | `usage: not measured (since 16:05: <fout>)`; zonder bekende fout `usage: not measured` |
| Geheugen | `MemAvailable` is niet gemeten | `memory: MemAvailable not measured` |
| Markers | de markers van een node zijn niet leesbaar | `markers not readable: <fout>` |

Een echte grens (`usage: session 87%, week 40%`, `memory: MemAvailable 9.5 GiB - 1 x 3 GiB < 8 GiB`,
`slots:`, `software:`) is geen storing: daar werkt de rem zoals bedoeld. Een storing telt ook zonder
klaarstaand werk en tijdens een pauze.

Pas als een storing langer dan `fault_alert_after` duurt (standaard `30m`, zie *`[dispatch]` in
`host.toml`*) staat ze als melding in het blok *Controller* van `lighthouse serve` en in
`lighthouse brake faults [--json]`. Serve leest de drempel bij het opstarten: herstart serve na een
wijziging. De CLI leest hem bij elke aanroep. Zolang de storing duurt, staat de melding open met de
rem, de reden en het begin; na herstel staat ze er als hersteld, met het einde en de duur dicht. Een
herstelde periode korter dan de drempel geeft nooit een melding. Per periode is er precies één
melding.

Alleen markeren haalt een melding weg: `lighthouse brake seen <id>` of de knop *Mark seen* (de web-API
is `GET /api/brake/faults` en `POST /api/brake/seen`). Een hersteld geval is altijd te markeren. Een
open periode alleen als de tick stilviel: `checked_at` is dan minstens 15 minuten oud (de tick werkt
`checked_at` elke tick bij). Markeren sluit de periode dan met `ended_at = checked_at`; komt de storing
terug, dan opent er een nieuwe periode. Zolang de tick draait, weigert `brake seen` een open periode.

## Pauze

```bash
lighthouse pause [--until HH:MM]
lighthouse pause off
```

`lighthouse pause` schrijft de pauzevlag: tot het einde ervan start de tick zelf niets meer. Een
lopende controller-run gaat niet door: de usage-gate-hook toetst de vlag in stand `tool`, dus de run
parkeert bij zijn volgende tool-call van de hoofdthread (zie
[usage-gate.md](usage-gate.md#de-pauzevlag)). Een geparkeerde run hervat na het einde van de pauze
(of na `pause off`). Tot die tijd staat hij als `parked` in
`GET /api/runs` en in het blok *Parked runs* (zie [install.md](install.md#running-runs)).

- Zonder `--until` duurt de pauze tot het eerstvolgende begin van `[dispatch] night` (21:00 bij de
  standaard): vandaag, of morgen als dat begin vandaag al voorbij is. Een lege `night` (begin gelijk
  aan einde) heeft geen begin; dan is `--until` verplicht.
- Tijdens `night` is `--until` verplicht; de fout stelt de eerstvolgende hele uren voor.
- `--until HH:MM` is het eerstvolgende moment met die klokstand, binnen 24 uur. Een klokstand die
  verder weg ligt, of die niet bestaat (de uren die de zomertijd overslaat), is een fout.
- Zomertijd telt mee: de klok is de lokale wandtijd, en bij de dubbele uren van het najaar geldt het
  eerste moment na nu.
- `lighthouse pause off` verwijdert de vlag; zonder vlag meldt het `lighthouse: no pause`.

Het pad van de vlag staat in [usage-gate.md](usage-gate.md) (*Contract*).

## De tick onder systemd of cron

Met de lokale werkplek start de tick de runs zelf, losgekoppeld, en laat ze doorlopen als hij klaar is.
Draait de tick in een systemd-service met de standaard `KillMode=control-group`, dan doodt systemd na
afloop elk proces in de cgroup van de unit, en `setsid` ontsnapt daar niet aan: elke run zou met de tick
sterven. De tick-unit [`lighthouse-tick.service`](../deploy/systemd/lighthouse-tick.service) (met de
[timer](../deploy/systemd/lighthouse-tick.timer), elke 3 minuten) staat daarom op `KillMode=process`: alleen
de tick zelf wordt gestopt. Ze heeft ook geen hardening (`ProtectHome`, `ProtectSystem`,
`NoNewPrivileges`), want die zou voor elke run gelden. Een operator ziet bij elke tick terwijl er runs
leven in de journal `Found left-over process … in control group while starting unit. Ignoring.`: dat is
verwacht, de runs van een eerdere tick leven nog in dezelfde cgroup.

Voor `XDG_RUNTIME_DIR` (tick stopt zonder), `HOME`, `GH_TOKEN` en een `PATH` met `claude` zorgt de unit zelf;
de installatie staat in [install.md](install.md). Onder cron zet de regel `XDG_RUNTIME_DIR` zelf en leest
hij `forge.env`:

```text
*/5 * * * * export XDG_RUNTIME_DIR=/run/user/$(id -u) PATH="$HOME/.local/bin:$HOME/go/bin:/usr/local/bin:/usr/local/go/bin:/usr/bin:/bin"; set -a; . "$HOME/.config/lighthouse/forge.env"; set +a; lighthouse tick
```

## `[dispatch]` in `host.toml`

Elke sleutel is optioneel; dit zijn de standaarden.

```toml
[dispatch]
workplace = "kenn-forge"     # of "local"; met local geen [dispatch.forge] en geen target_key
repos = ["/home/me/repositories/lighthouse"]  # absolute paden van de main checkouts; standaard []
slots = 4                    # lopende plus geparkeerde runs op de host
max_software = 2             # runs tegelijk in het Software-profiel
min_mem_available_gb = 8     # rem: MemAvailable - n x reserve >= min
max_mem_pressure_pct = 5.0   # rem: PSI full avg60 < dit percentage; 0 = uit
max_cpu_pressure_pct = 25.0  # rem: PSI some avg60 (CPU) < dit percentage; 0 = uit
reserve_per_run_gb = 3       # reserve per lopende run
memory_max_gb = 0            # geheugenlimiet van de unit van een run (MemoryMax), in GiB; 0 geeft er geen mee
night = "21:00-08:00"        # venster voor `when: night`, lokale tijd
max_runtime = "8h"           # bovengrens per run
max_wait = "1h"              # grens voor een stille run, een onzekere start of een permissie-prompt zonder antwoord
answer_permissions = ["admin", "maintain"]
fault_alert_after = "30m"    # hoe lang een storingsrem dicht moet staan voor een melding (zie *Een storingsrem die lang dicht blijft*)
transcript_url = ""           # sjabloon met {session} voor de link in een 🤖 Teruggegeven, bv. "http://<agentsview>/sessions/{session}"; leeg: geen link

[dispatch.forge]
url = "http://127.0.0.1:8091"  # waar lighthouse de forge-API aanspreekt
web_url = ""                   # link naar het forge-dashboard op de webpagina, bv. een tailscale-serve-adres; leeg: url
token_file = "/home/me/.kenn/forge/auth_token"   # standaard: <home>/.kenn/forge/auth_token
unit_prefix = "paia-forge-"    # prefix van de systemd-unit per run; verplicht met kenn-forge, geen standaard
```

`unit_prefix` is letterlijk (met slotstreepje); zonder de sleutel faalt elke `Stop` met een fout die
`dispatch.forge.unit_prefix` noemt. Met `workplace = "local"` leest tick `[dispatch.forge]` niet en is `target_key` onder
`[dispatch.profiles.<naam>]` niet nodig; `mcp_config` van het profiel geldt wel. Een andere waarde dan
`kenn-forge` of `local` stopt tick met een fout die de sleutel noemt. Zie *Lokaal* in
[workplace.md](workplace.md#lokaal), *Afloop met de lokale werkplek* hierboven en, voor de tick als systemd-unit of cron-taak,
*De tick onder systemd of cron* hieronder.

`transcript_url` zet een regel `transcript: <url>` in een 🤖 Teruggegeven, met `{session}` vervangen
door de sessie van de run (#624). De link staat er alleen bij een teruggave uit een run met een
gelezen transcript. Voor een run op een node geldt het sjabloon van die node: zet `[dispatch]
transcript_url` in de `host.toml` van de node, die het als `transcript_url` meldt in `GET
/api/node/v1/info`; een agentsview indexeert alleen het eigen volume. Zonder sjabloon krijgt een
run op een node de regel `transcript: geen link beschikbaar voor deze node`. Geldig is leeg, of een sjabloon dat met `http://` of `https://` begint, `{session}`
bevat en geen witruimte heeft. Elke andere waarde stopt tick met een fout die
`dispatch.transcript_url` noemt. Let op: een oudere
binary kent de sleutel niet en stopt elke tick op `dispatch.transcript_url: unknown key`. Zet hem
pas nadat de nieuwe binary er staat, en haal hem weg vóórdat je een oudere binary terugzet.

`lighthouse init` biedt agentsview aan als optionele integratie (#792). Het zoekt een draaiende
agentsview (`GET /api/ping`, standaard `http://127.0.0.1:8080`, of `--agentsview-url`) en schrijft
dan in `host.toml` een tabel `[agentsview]` (`url`, `enabled`) en
`[dispatch] transcript_url = "<url>/sessions/{session}"`. Bij een nee komt er `enabled = false` en
vraagt init het nooit meer; `init --upgrade` vraagt niets en meldt hooguit één regel die de twee
regels noemt om met de hand in `host.toml` te zetten (`[agentsview] url` en `[dispatch] transcript_url`).
`host-check` waarschuwt op stderr als agentsview aan staat maar niet bereikbaar is, zonder de
exitcode te wijzigen. `lighthouse pins check` meet de versie via `[pins.agentsview]` met
`version_url` (`/api/v1/version`). Voor de sleutel `[dispatch] transcript_url` die init ook schrijft
geldt de waarschuwing hierboven over een oudere binary (#624); de tabel `[agentsview]` zelf is
onschadelijk voor een oudere binary.

`fault_alert_after` is de duur (zoals `max_runtime`) die een storingsrem dicht moet staan voordat er een
melding komt. Geldig is een positieve duur. Ook hier geldt: een oudere binary kent de sleutel niet en
stopt elke tick op `dispatch.fault_alert_after: unknown key`; zet hem pas na de nieuwe binary en haal
hem weg vóór je een oudere terugzet. `lighthouse serve` leest hem bij het opstarten, dus herstart serve
na een wijziging.

### `[dispatch.question_judge]`

De beoordelaar van het beslispunt `question` (zie *Beslispunten*). Zonder deze tabel is `decider = "agent"` voor
dat punt een fout en geldt `human`.

```toml
[dispatch.question_judge]
settings = "~/.config/lighthouse/question-judge.json"   # pad van een Claude-instellingenbestand
env      = ["ANTHROPIC_API_KEY"]                          # namen van variabelen die de beoordelaar mag zien
```

- `settings` krijgt `~` uitgebreid; tick leest het bestand bij het eerste oordeel. Een leesfout geeft per Vraag een
  oordeel dat mislukt, dus `human`, en laat tick niet falen.
- `env` noemt de variabelen die de beoordelaar van de omgeving van tick meekrijgt, voor zover gezet.

### `[dispatch.judges.<punt>]`

Een eigen beoordelaar per beslispunt: `[dispatch.judges.question]`, `[dispatch.judges.resume]`, `[dispatch.judges.permission]`,
`[dispatch.judges.design]`, `[dispatch.judges.adopt]` of `[dispatch.judges.ci-rerun]`, met dezelfde sleutels als `[dispatch.question_judge]`. Zonder eigen tabel valt het punt
terug op `[dispatch.question_judge]`; zonder beide is `decider = "agent"` een fout van het punt. Een andere
subsleutel onder `dispatch.judges` wordt geweigerd.

```toml
[dispatch.judges.adopt]
settings = "~/.config/lighthouse/adopt-judge.json"
env      = ["ANTHROPIC_API_KEY"]
```

### `[dispatch.workflow_push]`

Zonder deze tabel is de route uit: elke handoff `next: push-workflows` geeft een 🤖 Teruggegeven. Wie de pusher
beslist (`rule`, `agent` of `human`), staat niet hier maar in `[decisions]` van `lighthouse.toml`: zie *Beslispunten*.

```toml
[dispatch.workflow_push]
token_file = "~/.kenn/workflow-push.token"   # verplicht; mode precies 0600; zie install.md
review     = "shadow"                         # shadow (standaard) | enforce
timeout    = "30m"                            # standaard; minimaal 10m; zie Tijdsbudgetten

[dispatch.workflow_push.token_files]          # optioneel; een eigen token per repo-eigenaar
my-org = "~/.kenn/workflow-push-my-org.token" # zelfde eisen als token_file

[[dispatch.workflow_push.reviewers]]
topic   = "supply-chain"            # supply-chain | secrets | injection; elk onderwerp één keer
command = ["codex", "exec", "--sandbox", "read-only", "--output-last-message", "{out}", "-"]
binds   = ["~/.codex/auth.json"]    # alleen-lezen paden; nooit onder ~/.config/lighthouse
env     = []                        # namen van variabelen die doorgaan, nooit GH_TOKEN of GITHUB_TOKEN

[[dispatch.workflow_push.reviewers]]
topic   = "injection"
command = ["claude", "-p", "--tools", ""]

[dispatch.workflow_push.intent]     # optioneel; zonder tabel geen intent-toets
command = ["claude", "-p", "--tools", ""]
binds   = []
env     = []
```

- `token_file` krijgt `~` uitgebreid. Het bestand moet een gewoon bestand zijn (geen symlink) met mode
  precies `0600` (`0400` wordt geweigerd), met één token. De pusher leest het pas na een groene vloer en
  review.
- `token_files`: per repo-eigenaar een eigen tokenbestand, met dezelfde eisen als `token_file`. Een
  fine-grained token hoort bij één eigenaar, dus wie repo's van een persoon en van een organisatie laat
  pushen, geeft elke eigenaar een eigen token. De pusher kiest het bestand bij de eigenaar uit de slug van
  de repo, zonder onderscheid tussen hoofd- en kleine letters; een eigenaar zonder regel gebruikt
  `token_file`. Een lege eigenaar, een eigenaar met `/`, een leeg pad of een eigenaar die twee keer staat
  (los van hoofdletters) is een fout bij het laden van `host.toml`. Geen reviewer mag een van deze bestanden
  binden.
- `reviewers`: nul, of twee of drie met elk een eigen `topic`. Eén reviewer is een fout bij het laden van
  `host.toml`. Zonder reviewers gaat een post-merge-wijziging door en vraagt een pre-merge-wijziging
  altijd, behalve als de intent-toets haar goedkeurt. De prompts zitten in de lighthouse-binary
  (`embed`), nooit in de branch.
- `intent`: één reviewer zonder `topic`, met `command`, `binds` en `env` en dezelfde validatie als
  een reviewer (hetzelfde `{out}`-commando, dezelfde binds-regels). Hij beslist alleen in de klasse
  *intent* (zie *De intent-toets* hierboven), in `shadow` en in `enforce`. Zonder de tabel gaat een
  wijziging in die klasse de gewone weg.
- `command` krijgt de prompt en de diff op stdin. `{out}` wordt het pad van een uitvoerbestand; staat het er
  niet in, dan is stdout de uitvoer. Het oordeel is één JSON-object `{"verdict":
  "approve"|"reject", "findings": [{"file","line","issue","evidence"}]}` uit dat bestand of dat laatste
  bericht, niet uit een eventstroom.
- `claude -p --tools ""` is de tool-loze vorm (bevestigd aan de hand van `claude --help`), zonder `{out}`:
  stdout is de uitvoer. De vlaggen van `codex exec` zijn **niet geverifieerd**: `codex` staat niet op de
  ontwikkelmachine. Het codex-voorbeeld is het voorbeeld uit de spec, geen geteste configuratie; controleer
  de vlaggen met `codex exec --help` voor je erop vertrouwt.
- Elke reviewer draait onder `bwrap` met een lege tijdelijke map als enige schrijfbare bind, de binary en
  zijn bibliotheken alleen-lezen, en alleen wat `binds` en `env` toestaan. De pusher dwingt dat zelf af en
  vertrouwt de vlaggen van het commando niet. Een bind mag het tokenbestand, de forge-tokenmap, `~/.config/lighthouse`, `~/.config/gh`,
  `~/.kenn/forge`, de state-map van de pusher of de kloon niet raken, en moet bestaan: anders weigert
  de pusher de review.
- **Het netwerk blijft aan** (`--share-net`): een reviewer is een model-CLI en moet zijn API bereiken.
  Dat deelt ook abstracte Unix-sockets met de host. Een reviewer met tools kan zijn eigen gebonden
  authenticatiebestanden en `env`-waarden lezen en over het netwerk versturen. Daarom staat er in de
  sandbox alleen de diff en de alleen-lezen paden uit `binds`, nooit een token, en daarom zijn
  tool-loze reviewers (`--tools ""`) de bedoeling. De pusher scrubt de waarden van het forge-token, het
  workflow-token en elke `env`-waarde van 8 tekens of meer uit alle reviewer-tekst voor die in een
  comment komt.
- `actionlint` en `zizmor` zijn niet getest tegen een echte repo: hun JSON- en exitcodeformaten zijn
  gecontroleerd tegen nep-uitvoer. Draai de pusher één keer met de hand op een echte repo voor je erop
  vertrouwt.

**Tijdsbudgetten.** Van `timeout` gaat een kwart naar het wachten op de `flock` van de kloon (7 minuten 30
bij 30 minuten) en de helft naar elke reviewer (15 minuten; de reviewers draaien parallel). Het laatste
kwart is de marge voor vloer, policy, lint en push. Alles valt onder één deadline: de start van de
push-rij plus `timeout`, min 2 minuten voor de laatste post en 1 minuut marge. Zo post de pusher zijn
eigen Vraag of Teruggegeven vóór tick de rij teruggeeft met *pusher reageerde niet*. Een pusher die pas na die
deadline start, doet en post niets; vlak voor de push kijkt hij of de rij nog open is, en pusht niet
als tick haar al teruggaf. Een `timeout` onder 10 minuten weigert `host.toml`.

### Nodes

Met `[dispatch.nodes.<naam>]` draait een run op een andere kenn-forge-node dan die van `[dispatch.forge]`.
Die eigen node heet `self` (in code en database de lege string); de naam `self` is gereserveerd.

Een run op een node krijgt geen OTel-meegave, zie *Wat een run meegeeft in OTel*. Een collector die al
draait, blijft `lighthouse.lane` strippen tot `lighthouse init` (zonder `--upgrade`) hem opnieuw configureert
en hij herstart is (zie [install.md](install.md#otel-collector-en-fan-out)).

```toml
[dispatch.nodes.mac]
node_id = "node-a"   # het node-id op de fleet-hub; verplicht, uniek, niet "self"
slots = 2            # runs tegelijk op deze node; verplicht, minstens 1
serve_url = "https://node-a.example.ts.net:8127"   # lighthouse serve op de node; verplicht
serve_token_file = "/home/jij/.config/lighthouse/node-a.token"   # absoluut pad; verplicht

[dispatch.profiles.mac-software]
node = "mac"         # naam van een [dispatch.nodes]-tabel; leeg: self
```

**Brekende wijziging (#327).** `serve_url` (https, of http naar loopback) en `serve_token_file`
(absoluut pad) zijn verplicht per node; zonder een van beide laadt `host.toml` niet. De node draait
`lighthouse serve` met `[node] token_file` (zie [install.md](install.md#a-node-for-another-host)). Per
tick vraagt de tick eerst `GET /api/node/v1/info`; bij een andere `version` dan `1` of een onbereikbare
`serve` is elke aanroep naar die node die tick niet meetbaar. De rem is per node: de markers van de node
worden gelezen, en alleen onleesbare markers sluiten de node, met reden `markers not readable`. De tick
stuurt de pauze en het usage-alarm elke tick naar de node. `mcp_config` van een profiel met `node` is
een pad op die node; de tick stuurt het ongewijzigd mee.

Zonder `[dispatch.nodes]` is er niets anders dan voorheen. Een `node` die geen tabel heeft, is een
fout bij het laden van `host.toml`. De hub (forge v0.7.0 of later) bereikt de node via de fleet-routes
`/api/v1/fleet/hosts/<node_id>/...`; zie *kenn-forge* in [workplace.md](workplace.md#een-run-op-een-andere-node).

**Keuzeregel.** Een nieuwe start kiest locatielabel, dan profiel, dan node:

1. De repo heeft `[labels] location_prefix` én `[controller.locations]`, en het issue draagt precies
   één label met die prefix: de waarde erna (exact, hoofdlettergevoelig) wordt opgezocht in
   `[controller.locations]` van `lighthouse.toml` (`<waarde> = "<profiel>"`). Dat profiel is het
   profiel van de run.
2. Zonder locatielabel, zonder `location_prefix` of zonder `[controller.locations]`, is het profiel
   `[controller] profile`.
3. De node is de `node` van dat profiel in `host.toml`; geen `node` is `self`.

Een hervatting en een retry kiezen niet opnieuw: ze erven profiel en node van de rij van hun eerdere run
(de hervatting van de rij met hetzelfde `session_id`, de retry van de rij met dezelfde trigger). Een label
dat tijdens een run wijzigt, verplaatst die run dus niet. Een locatielabel dat niet in
`[controller.locations]` staat, en meer dan één locatielabel, stellen de start uit, met
`locatie <waarde> onbekend` en `meer dan één locatielabel`. `[controller.locations]` zonder
`[controller]` is een fout.

`slots` en `max_software` zijn minstens 1, `min_mem_available_gb`, `reserve_per_run_gb`, `memory_max_gb`, `max_mem_pressure_pct` en `max_cpu_pressure_pct` minstens 0 (een negatieve waarde is een fout; `max_mem_pressure_pct = 0` en `max_cpu_pressure_pct = 0` zetten de drukrem uit).

**Geheugenlimiet, reserve en slots** (#1159). Drie getallen horen bij elkaar. `memory_max_gb` is wat één run
echt mag gebruiken: de controller zet het als `memory_max` in de carrier, en een doel dat dat veld kent zet
het als `MemoryMax` op de unit van de agent. Zonder de sleutel (of met 0) staat er geen veld in de carrier en
houdt het doel zijn eigen limiet. `reserve_per_run_gb` is wat de rem per lopende run van `MemAvailable`
aftrekt, en `slots` is hoeveel runs tegelijk mogen lopen. De rem is alleen zinvol als de reserve minstens de
limiet dekt: zet `reserve_per_run_gb` op `memory_max_gb` of hoger, anders mag de rem een run starten die
meer vraagt dan hij heeft gereserveerd. Het slechtste geval is `slots x memory_max_gb`; houd dat onder het
geheugen van de host min `min_mem_available_gb`. Een run waarvan de unit door de kernel is gestopt omdat hij
de limiet haalde, komt terug met `reason_unit_oom` en noemt die limiet (zie *Een run waarvan de unit weg is*).

`repos` mag alleen absolute paden bevatten. Per rechtenprofiel kan `[dispatch.profiles.<naam>]` staan;
de spec beschrijft de sleutels.

`permission_mode` onder `[dispatch.profiles.<naam>]` (#1098) kiest de `--permission-mode` van een
issue-run op dat profiel: `"auto"` (standaard, ook zonder de sleutel) of `"bypassPermissions"`. Elke
andere waarde laat `host.toml` falen met `dispatch.profiles.<naam>.permission_mode: "<waarde>" is neither
"auto" nor "bypassPermissions"`. Alleen een issue-run zonder weigerlijst krijgt de mode; een onderzoeksrun
en een geplande run blijven `auto`. Ook de Dependabot-herstelrun (`/lighthouse-fix-pr` op een `dependabot/*`-branch) krijgt de mode van zijn profiel. Een node weigert een start met `bypassPermissions` met een 400, tenzij
het profiel met dezelfde naam in zijn eigen `host.toml` ook `bypassPermissions` heeft: bypass gaat nooit aan
op een machine die er niet zelf voor koos. Het risico staat in [workplace.md](workplace.md#het-dragercontract-paia1661).

```toml
[dispatch.profiles.devcontainer]
permission_mode = "bypassPermissions"   # alleen waar je de grens rond de run vertrouwt
```

`model` en `effort` onder `[dispatch.profiles.<naam>]` (#1391) kiezen het model en de effort van elke run op
dat profiel: issue-runs, onderzoeksruns en geplande runs, bij een start en bij een hervatting. Ze gaan als
`--model` en `--effort` mee in de drager en gaan boven de `settings.json` van de gebruiker en van de repo.
Interactieve sessies merken er dus niets van.

```toml
[dispatch.profiles.devcontainer]
model = "sonnet"     # een alias van Claude Code, of een volledige id zoals "claude-sonnet-5-6"
effort = "medium"    # low, medium, high, xhigh of max
```

- **Zonder de sleutels** geeft lighthouse niets mee en gelden de instellingen van de werkplek. Alleen de
  native lane krijgt dan `--model sonnet`; een `model` in het profiel gaat daarvoor.
- **Een alias volgt Claude Code, niet de kalender.** `sonnet` is het nieuwste Sonnet dat de geïnstalleerde
  versie kent: op 2 januari 2027 was dat `claude-sonnet-5-6` op 2.1.358 en nog `claude-sonnet-5-5` op 2.1.353. Werk
  Claude Code op de werkplek bij, of zet de volledige id.
- **Een subagent** met een eigen model in zijn definitie of aanroep houdt dat model.
- Een ongeldige waarde laat `host.toml` falen met de naam van de sleutel. Op een profiel met `node` zijn beide
  sleutels een fout: een run op een andere node krijgt ze niet.

## Volgorde van paden bij de merge

Twee PR's kunnen elk een bestand met een volgnummer toevoegen, bijvoorbeeld een databasemigratie
`0043_….sql`, in een andere bestandsnaam. Git ziet geen conflict, de checks van elke PR zijn groen
(ze meten tegen een `main` zonder de andere), en na de tweede merge weigert `loadMigrations`
(`internal/store/migrate.go`) de database te openen. Daarom mergt tick een PR die zo'n pad raakt
alleen als zijn branch bijna alles heeft wat `main` daar sinds het splitspunt kreeg.

De paden staan in `lighthouse.toml`:

```toml
[merge]
ordered_paths = ["internal/store/migrations/"]
```

Elk item is een pad of map binnen de repo, relatief, zonder `..`. Zonder `[merge]` of met een lege
lijst verandert er niets: geen meting en geen extra CI-run. Per open PR die kan mergen (open, geen
draft, `MERGEABLE`, groen, in deze repo) meet tick bij de gather drie dingen met git, op de clone van
de repo, in de volgorde van `withWidening`:

- **Raakt hij het pad?** `git diff --name-only <splitspunt> <head> -- <paden>`. Zo niet, dan merget de
  PR zoals altijd.
- **Mist de branch iets?** `git diff --name-only <splitspunt> origin/<default> -- <paden>`: elk bestand
  dat daar bijkwam, ontbreekt in de branch. Is er zo'n bestand, dan merget tick niet. De PR gaat naar
  een fix-pr-run met `reason_pr_order` als oorzaak, met de bestanden van `main` als argument. De
  fix-run werkt de branch bij (`git merge origin/<default>`) en nummert zo nodig opnieuw. Die run telt
  niet mee voor de drie fix-pr-runs per PR: zijn trigger-sleutel eindigt op `:order`, en `fixPRRuns`
  en `CountFixPRRounds` slaan die over. Een tweede order-run op dezelfde head geeft het issue terug met
  dezelfde oorzaak.
- **Eén per tick.** Raken twee PR's van één repo het pad en zijn ze in dezelfde tick groen, dan merget
  alleen de eerste. De tweede blijft open en staat de tick erna achter op `main`, dus krijgt hij een
  fix-run.

De controle zit in `mergeReady`, vóór de keuze tussen de gewone merge en de merge door de
workflow-pusher: ze geldt dus voor beide wegen, ook voor een merge nadat een mens ja zei op
`workflow-merge` of `decisions-change`. Een geplande run (`scheduled_merge`) wacht op dezelfde manier
zolang zijn PR achterstaat of niet meetbaar is, en valt anders terug op zijn `pr_timeout`.

Kan tick de paden niet meten (een `fetch` van `origin/<default>` of van de branch mislukt, geen
splitspunt, een `git diff` faalt, of een item van `ordered_paths` is geen relatief pad binnen de
repo), dan merget hij die PR niet en schrijft hij `lighthouse: order <repo>: PR #<n>: COULD NOT
CHECK [merge] ordered_paths: <reden>: no merge this tick` naar stderr. Er komt geen fix-run en geen
vraag: de run blijft open en de volgende tick meet opnieuw.

## Vereisten per repo

Het `lighthouse.toml` van elke repo in `repos` heeft:

- een `[controller]`-tabel (de standaard van `spec_review` en `plan_review` komt uit het niveau, zie
  [Controller knobs per level](levels.md#controller-knobs-per-level));
- `[usage_guard]` met `controller = true`;
- `[forge.board]` met `project_number` (positief), `project_id`, `status_field_id` en
  `priority_field_id`, en onder `status_options` minstens `To do`, `In progress`, `Done` en `Controller`.

Ontbreekt iets, dan staan alle ontbrekende sleutels, bij naam, in één `skip`-regel.

Optioneel, voor een run op een andere node (zie *Nodes*): `[labels] location_prefix` (bv. `"loc:"`) en

```toml
[controller.locations]
mac = "mac-software"   # waarde na de prefix = profiel uit [dispatch.profiles] van host.toml
```

Een lege profielnaam is een fout; de tabel vereist `[controller]`. Een repo zonder `location_prefix`
gedraagt zich als voorheen, en een repo met `location_prefix` maar zonder `[controller.locations]` ook:
hij negeert locatielabels, ook twee tegelijk. Een upgrade is daarom veilig. Pas de tabel maakt het
label bindend: een onbekende waarde of twee labels stellen de start dan uit.

## Versiewissel

Elk uur kijkt de tick in `lighthouse.db` naar wisselingen van versie: superpowers, model (per lane) en harness
(per harnessnaam), afgeleid uit de setups van de runs. Het moment van de laatste kijk staat in de
state-map (`telemetry/`) en wordt ook na een mislukte kijk geschreven, zodat een logregel hooguit eens per uur
verschijnt. Per reeks telt alleen de laatste wissel. De tick installeert niets en leest alleen de database.

```toml
[telemetry]
proposals_repo = "eigenaar/repo"   # waar de voorstellen komen; moet een repo van [dispatch] zijn
```

Zonder `proposals_repo`, of met een repo die niet in `[dispatch] repos` staat, geeft de tick één logregel en
gaat verder; een forge die deze tick niet opende telt wel als mislukking. Per wissel opent de tick één issue
met de machineregel `<!-- lighthouse-version-change: <dimensie> [<reeks>] →<nieuw> -->`. Staat die regel al
in een issue, open of gesloten, dan komt er geen tweede. De taal volgt `[project] language` van de repo. Een
mislukte wissel geeft een logregel en de andere gaan door.

**De markering.** `telemetry.VersionMarkers` geeft elke wissel, ook de overgeslagen (`Skip`), als punt met een
week (`VersionMarker.Week`, een `time.Time` op de maandag van de ISO-week); de issues gebruiken alleen de
deelverzameling van `LatestProposals`. #379 leest dit als `markers` op de tijdlijn. Is #379 nog niet
gemerged, dan is de koppeling er nog niet: wie als laatste merget, legt haar. Controleer met
`git fetch && git grep -n 'Markers' origin/main -- internal/telemetry`; zet dan `Week` om naar de string
`2006-01-02` van `Marker.Week` van #379 en voeg de test toe dat een wissel in de juiste week verschijnt.

## Pakketachterstand

Elk uur vergelijkt de tick per repo van `[dispatch] repos` de pakketversie met de versie van de binary en
meldt een achterstand met een issue. Het moment van de laatste kijk staat in de state-map
(`telemetry/last-pack-check`) en wordt ook na een mislukte kijk geschreven. De tick installeert niets en
pusht niets: hij draait geen `init --upgrade`. Besluiten en afwijzingen staan in de
[architecture/dispatcher.md](architecture/dispatcher.md) (#475).

**De bron.** De pakketversie is het veld `version` van `.lighthouse/manifest.toml` zoals dat op de default
branch van origin staat (`git fetch` en `git show`), niet de werkboom van de repo: na de merge van de
upgrade-PR loopt de lokale checkout achter en zou direct een nieuw issue komen. Een mislukte `fetch` is een
mislukking van de tick. Een ontbrekend manifest, een manifest zonder leesbare `version` of `version = "dev"`
geeft één logregel en geen issue, en telt niet als mislukking. Een repo zonder forge in deze tick telt wel
als mislukking, net als een binaryversie die niet te lezen is (dan slaat de stap alle repo's over). Is de
binary zelf `dev` (de lighthouse-repo,
een ontwikkelbuild), dan doet de stap niets en schrijft hij niets.

**De drempel.** De binary moet minstens één minor verder zijn dan het manifest. Er wordt vergeleken op
`major.minor`: een verschil in alleen de patch telt niet, een prerelease (`v0.29.0-rc.1`) telt als `0.29`, en
bij `0.x` telt een hogere minor als verder, net als een hogere major. Een binary die ouder is dan het
manifest meldt niet.

**Het rollende issue.** Per repo staat er hooguit één open issue, met drie machineregels in de body:

```text
<!-- lighthouse-pack-behind -->
<!-- lighthouse-pack-from: v0.9.0 -->
<!-- lighthouse-pack-target: v0.22.0 -->
```

`from` is de manifestversie bij het aanmaken en verandert niet meer; `target` is de binaryversie en schuift
mee. De titel is `Pakket loopt achter: v0.9.0 → v0.22.0` (in de taal van `[project] language`). De body noemt
beide versies, de release notes, de vervolgstap en een criteriasectie die geen versie noemt: het manifest
staat op een hogere minor dan `from`, de testgate is groen, `lighthouse check-instructions` is groen.

- *Open issue met de marker:* staat zijn `target` op een lagere minor dan de binary, dan herschrijft de tick
  titel, versietekst en `target`; de criteria en `from` blijven staan, ook als er al een run of PR op loopt.
  Anders niets. Bij meer dan één open markerissue telt het hoogste nummer; een PR met de marker telt niet.
- *Geen open issue, wel gesloten:* een gesloten issue met de marker houdt een nieuw issue tegen zolang het
  manifest op origin op `major.minor` niet voorbij zijn `from` is en de binary niet voorbij zijn `target`.
  Daarvoor is geen sluitreden nodig (GitLab kent er geen): de regels in de body zijn het signaal. Is het
  manifest wel voorbij `from` (een gedeeltelijke upgrade) of de binary voorbij `target` en loopt de repo nog
  achter, dan komt er een nieuw issue. Een gesloten issue zonder `from` of `target` houdt niets tegen.
- *Geen issue:* de tick maakt er een, zet het op het bord met status `To do`. Mislukt het bord, dan blijft het
  issue staan, geeft de tick een logregel en `failed`, en zet hij het bord bij de volgende kijk niet opnieuw.

**De mens start de run.** Het issue komt op `To do`, niet op `Controller`: een upgrade raakt alle skills van
een repo tegelijk en het moment is aan de mens. De mens sleept het issue naar `Controller`; de run start dan
`/lighthouse-upgrade` in controller-modus (zonder vraag, zie
[de skill](../pack/core/skills/upgrade/claude/SKILL.md)) en levert een PR met `Refs #<nr>`. De dispatcher
merget de groene PR daarna zelf, zoals bij elk issue op `Controller` (*Afloop*, rij 7). De controller-modus
werkt alleen als `.claude/skills/lighthouse-upgrade/SKILL.md` (Codex: `.agents/skills/lighthouse-upgrade/SKILL.md`)
in de repo een sectie `## Controller run` heeft; zonder die sectie draait de mens `/lighthouse-upgrade` of
`lighthouse init --upgrade` zelf in plaats van het issue naar `Controller` te slepen. De mens kan
`/lighthouse-upgrade` ook zelf draaien.

## Zicht

Wat de tick gestart heeft, zie je terug in `GET /api/runs` en in de blokken *Running runs*, *Parked runs*, *Queue* en *Night* van
`lighthouse serve`: de open en geparkeerde runs en de uitgestelde starts, uit de tickstand. Zie
[install.md](install.md#running-runs) voor het gebruik.

Een geplande run staat in dezelfde lijsten:

| Waar | Een geplande run |
|---|---|
| `runs` in `GET /api/runs` | `schedule` is de schemanaam, `issue` 0 en `title` leeg; `pr_at` zodra zijn PR openstaat. Twee open geplande runs van één repo staan er allebei |
| `deferred` in `GET /api/runs` | een uitgestelde geplande start, met `schedule` |
| `GET /api/cleanup` | een geplande werkplek die niet weg kon, met `schedule` |
| De pagina | `<repo> · scheduled <naam>` in plaats van een issuenummer, zonder link; bij een open PR *PR open since HH:MM* |

Een bezette werkplek staat in *Queue* (uitgestelde start) en een open vraag met een antwoord van
iemand die niet mag antwoorden (`answer_permissions`) blijft als open vraag in
`GET /api/questions` staan: een onvertrouwd antwoord beantwoordt niet.

De uitkomst en de reden van een gesloten geplande run staan in de runrij (`outcome`, `reason`).

## Job `ci-test-duration`

De job meldt een CI-testjob die te traag wordt (#1131): per testjob één issue zodra de mediaan van de
laatste duren boven de grens ligt. Het `[[schedule]]`-blok noemt `job = "ci-test-duration"`; er zijn geen
`params`. De grens en de namen staan in `lighthouse.toml`, niet in het blok.

```toml
[[schedule]]
name = "ci-test-duration"
job  = "ci-test-duration"
cron = "0 6 * * *"
```

```toml
[ci]
test_duration_warn_minutes = 4          # standaard 4; "inf" zet de bewaking uit
test_job_names = ["go", "node"]         # standaard leeg: elke job die tests draait
```

**Zonder agent.** Zoals `measure-recovery` draait de job in het proces van de controller
(`scheduled.Direct`): geen werkplek, geen branch, geen PR. Hij raakt geen check en geen bord en maakt
nooit een check rood; het enige resultaat is een issue.

**De poort.** De poort slaat over bij `monitoring off (inf)` en op GitLab altijd
(`no job durations on gitlab`). Een fout bij het lezen van `lighthouse.toml` is een fout van de poort,
geen skip.

**De meting.** De job leest de job-duren van de laatste 5 geslaagde workflow-runs op de standaardbranch.
Een job met minder dan 3 runs krijgt geen issue (te weinig meetpunten). De mediaan (bij een even aantal
het gemiddelde van de twee middelste) moet strikt boven `ci.test_duration_warn_minutes` liggen; gelijk
aan de grens is geen overschrijding. Heeft een job minder dan 3 runs op de standaardbranch, dan meet de
job hem op de `pull_request`-runs van gemergede PR's; de tekst van het issue zegt dat. Die terugval geldt
per job: een andere testjob die wel op de standaardbranch draait, verandert er niets aan. Een run van een fork-PR waarvan de
headbranch `main` heet kan meetellen. Op de standaardbranch bekijkt
de job hoogstens 5 pagina's met runs, voor de PR's de laatste 10 gemergede PR's; van elk van die twee leest
hij de jobs van hoogstens 100 runs. Per workflow zijn dat er hoogstens 10, zodat een workflow die de hele
dag draait de andere niet verdringt.

**Welke jobs.** Een job telt als hij tests draait, hoe hij ook heet. De job leest daarvoor de workflows in
`.github/workflows/` van de checkout: een job met een testcommando in een `run`-stap telt (`go test`,
`pytest`, `npm run e2e`, `vitest`, `cargo test`, `make test` en soortgelijke; de lijst staat in
`internal/scheduled/citestduration/testjobs.go`). Commentaar, het installeren van een testtool en een stap of
job met `if: false` tellen niet. De naam geldt binnen de workflow zelf: een `web` die bouwt telt niet omdat
een `web` in een andere workflow tests draait. Een aanroep van een lokale herbruikbare workflow volgt de job. Een job met `test` in de naam telt altijd, ook als hij een eigen script of een externe action
aanroept. Met `ci.test_job_names` tellen alleen die exacte namen. Een workflow die niet te lezen is, is een
fout in de uitkomst; de andere workflows tellen gewoon.

**Het issue per job.** Voor elke job boven de grens zonder open issue maakt de job er één met het label
`ci-test-duration` (de job maakt het label zelf aan als het ontbreekt) en schrijft op regel 1 van de body
een marker `<!-- lighthouse: {"kind":"ci-test-duration","version":1,"job":"…"} -->` met de jobnaam. Per
jobnaam is er hoogstens één open issue: loopt de job opnieuw over de grens, dan overschrijft hij de body
en de titel (die de mediaan draagt) van dat issue en maakt geen tweede. Hij vindt het issue aan het label
`ci-test-duration` (hoofdlettergevoelig) plus de marker op regel 1; haalt iemand het label weg of verplaatst
de marker, dan opent de volgende overschrijding een nieuw issue. Sluit een mens het issue, dan opent die
ook een nieuw. De job sluit zelf niets.

**De langzaamste tests.** Staat in het log van de nieuwste run een pytest-blok `slowest … durations`,
dan noemt het issue de vijf langzaamste regels eruit. Zonder zo'n blok (geen pytest, geen
`--durations`) of zonder log blijft dat deel weg; dat is geen fout.

**Fouten.** Een fout bij één job (lezen van het log, schrijven van het issue) wordt verzameld en na de
andere jobs gemeld; ze stopt de rest niet.

## Scratchpads van Claude Code

Claude Code legt de bestanden van een sessie standaard onder `/tmp/claude-<uid>`, en `/tmp` is op veel
hosts tmpfs: RAM, en onder druk swap. Lighthouse wil ze op schijf, onder `~/.cache/lighthouse/scratch`
(`scratch.Dir`; `$XDG_CACHE_HOME/lighthouse/scratch` als dat een absoluut pad is). Daarvoor is de
variabele `CLAUDE_CODE_TMPDIR`; Claude Code legt `claude-<uid>` dan onder dat pad en maakt een
ontbrekende map zelf aan.

- **Een interactieve sessie** krijgt de variabele niet vanzelf: zet hem in `~/.claude/settings.json` onder
  `env`, `{"env": {"CLAUDE_CODE_TMPDIR": "/home/<jij>/.cache/lighthouse/scratch"}}` (een absoluut pad,
  geen `~`). Lighthouse schrijft dat bestand nooit zelf.
- **Een controller-run op de lokale werkplek** (`workplace = "local"`) krijgt hem altijd.
- **Een controller-run via kenn-forge** krijgt hem in de `env` van de drager als het profiel erom vraagt:

  ```toml
  [dispatch.profiles.infra]
  scratch_tmpdir = true   # het target kent CLAUDE_CODE_TMPDIR in de drager
  ```

  Standaard staat het uit, want een target mag een drager met een onbekende sleutel in `env` weigeren, en
  dan start geen enkele run op dat profiel. Zet het pas aan als het target de variabele aan `claude`
  doorgeeft en de run op hetzelfde pad mag schrijven. Op een profiel met `node` is de sleutel een fout: een
  run op een andere node krijgt de variabele niet. In een devcontainer waar `/tmp` op de overlay staat (dus
  op schijf) voegt hij niets toe.

Direct na het nemen van `tick.lock`, vóór `LoadDispatch`, doet de tick twee dingen die hem nooit laten
falen (`scratchHousekeeping` in `internal/cli/tick_scratch.go`).

- **Waarschuwing.** Staat de scratchpad-wortel van Claude Code op tmpfs, dan komt er één regel op
  stderr: `lighthouse: scratchpads of Claude Code are on tmpfs (<wortel>): set CLAUDE_CODE_TMPDIR to
  <scratch.Dir>; they are now in <wortel>/claude-<uid>`. De tick leest de variabele uit `env` in
  `settings.json` van de Claude Code-configuratiemap (`$CLAUDE_CONFIG_DIR`, anders `~/.claude`; alleen
  lezen), anders uit de omgeving, anders `/tmp`, en beoordeelt de wortel met `scratch.OnTmpfs` over
  `/proc/self/mountinfo`. Kan hij het niet vaststellen, dan zwijgt hij.
- **Opruimen.** Van een beëindigde sessie, interactief of een controller-run, verdwijnen de mappen onder
  `scratch.Dir` als er 3 dagen niets in wijzigde (`scratch.Clean`). Een fout is één regel
  `lighthouse: scratch:`. Blijft een oude sessie staan omdat niet vast te stellen is of ze loopt, dan zegt
  `lighthouse: scratch: kept <n> old session(s): cannot tell whether they still run` dat. Verder is het stil.

**Welke mappen bij een sessie horen.** Claude Code 2.1.358 maakt er per sessie een of twee onder `claude-<uid>`:
`-<project>/<sessie-id>`, en meestal `s/<kort id>` met daarin de `scratchpad`. Het korte id is een hash van het
sessie-id (`shortID` in `internal/scratch/session.go`; gemeten, niet gedocumenteerd door Claude Code). De
opruimer neemt de sessie-id's uit de projectmappen en uit de transcripten (`projects/*/<sessie-id>.jsonl`)
en zoekt daar de korte id's bij. Een kort id zonder bekende sessie blijft staan, dus een versie die anders
hasht, leidt tot niet opruimen en nooit tot te veel opruimen. Een wijziging in één van de mappen telt voor
de hele sessie.

**Wanneer een sessie beëindigd is** (`scratch.ProcLiveness`, uit `/proc` en
`~/.claude/sessions/<pid>.json`, waar Claude Code elke lopende sessie registreert):

| Uitkomst | Wanneer | Gevolg |
|---|---|---|
| loopt | een proces is geregistreerd met het sessie-id, noemt het op de opdrachtregel, of heeft een bestand of zijn werkmap in een van de mappen; ook als daar iets gemount is | blijft staan, hoe oud ook |
| onbekend | niet lopend, maar er draait een Claude Code-proces waarvan de sessie niet vast te stellen is (ook een niet geregistreerd proces, zoals in een container, dat in hetzelfde project na een `/clear` deze sessie kan draaien), of `/proc` is niet leesbaar | blijft staan |
| beëindigd | geen van beide | weg na 3 dagen zonder wijziging |

Symlinks worden niet gevolgd of verwijderd, niets buiten `scratch.Dir` wordt geraakt, en andere mappen van
Claude Code (zoals `cc-socks` en `bundled-skills`) blijven ongemoeid. Wat al in `/tmp/claude-<uid>` staat,
ruimt lighthouse niet op; dat verdwijnt bij een reboot. Een run op een andere node wordt niet opgeruimd.

De tick ziet alleen de processen van zijn eigen pid-namespace. Deel `scratch.Dir` daarom niet met een
container waarin een eigen tick draait.
