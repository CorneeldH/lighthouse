# Mens nodig als Vraag, en de controller onderzoekt een teruggave zelf — ontwerp

Issue: #546. Bouwt voort op het statusmodel van
[Statusmodel: vijf statussen in de flow](2026-11-24-statusmodel-mind-hands-design.md) (#588) en op
de laatste tekst en transcript-link in de Teruggegeven (#624).

## Waarom

Een controller-issue dat een mens nodig heeft, gaat nu bijna altijd met een 🤖 Teruggegeven naar
`To do` met een label. Daarna gebeurt er niets meer tot een mens een Handoff post. Dat kost op twee
plekken:

- **Teruggaven die de controller zelf had kunnen hervatten, blijven liggen.** Alleen de handmatige
  uurloop deed het onderzoek (label eraf, read-only kijken, Handoff of het juiste label). Die loop
  draait niet vanzelf: #481 en #19 na een usage-parkering, #513 en #514.
- **Twee wegen naar een mens, met een verschillende afloop.** Een 🤖 Vraag houdt het issue op
  `Controller` en het antwoord hervat de run; een 🤖 Teruggegeven haalt het issue van de controller
  af, en een antwoord doet niets. Voor "zet even een secret" of "geef permissie" is de tweede weg te
  zwaar: de mens doet één ding, en daarna moet hij ook nog een Handoff schrijven.

Besluit van de eigenaar (commentaar op #546, 25 november): de controller gaat zoveel mogelijk zelf
verder. Mens nodig wordt een open vraag van de soort *mind* (kies of beslis) of *hands* (doe iets en
meld dat het gedaan is). Teruggegeven blijft voor doodlopers, en voor werk dat een gesprek vraagt.

## Doelen

**Deel A — mens nodig als Vraag.**

- Een 🤖 Vraag heeft een soort: `mind` of `hands`. Beide houden het issue op `Controller`; een
  antwoord hervat het werk.
- De controller post zelf een *hands*-Vraag waar hij nu teruggeeft omdat een mens één handeling moet
  doen (§A2).
- Een open *mind*-Vraag is status *needs mind*, een open *hands*-Vraag status *needs hands*: ze
  landen in die kolom op de kanban en staan onder *Questions* met hun soort.

**Deel B — de controller onderzoekt een teruggave.**

- Na een Teruggegeven die geen gesprek vraagt, start de tick één read-only onderzoeksrun.
- Die run hervat het werk met een Handoff, of geeft het issue aan een mens met precies wat die moet
  doen.
- Eén onderzoek per teruggave, en geen lus: een nieuwe teruggave zonder voortgang sinds het
  onderzoek gaat direct naar de mens.

## Niet-doelen

- Brainstormen via de controller. `reason_needs_brainstorm` en `reason_interactive` blijven een
  Teruggegeven naar `To do` met `needs_mind`; route-issue leest `needs_mind` als "interactief
  oppakken", en dat blijft zo. Deel B slaat deze teruggaven over.
- Issues die nu al op `To do` staan na een teruggave. Er is geen migratie: alleen teruggaven van na
  de uitrol worden onderzocht.
- Het herstelpad van de workflow-pusher (🤖 Herstel, `repairResume`) en `retry` veranderen niet.
- Andere board-statussen of nieuwe labels.

## Anti-doelen

- **Een lus.** Teruggave → onderzoek → Handoff → zelfde teruggave → onderzoek… is erger dan nu. AC5
  en §B4 sluiten hem uit.
- **Een onderzoeksrun die schrijft.** Een run die "even" iets repareert in de worktree of pusht, doet
  ongecontroleerd werk. De controller meet dat na afloop (§B3); "read-only" staat niet alleen in een
  prompt.
- **Een hands-Vraag die nergens heen kan.** Een antwoord op een vraag van de controller hervat altijd
  iets: de sessie, of het commando opnieuw. Nooit een `reason_answer_no_session`.
- **Twee regels voor de status.** `issuestate.Of`, `issueState()` in de web en `cases.json` blijven
  één regel.

## Beperkingen

- De beslisregels staan in `internal/dispatch/decide.go` (`next()`, `finishReturn`, `answer`), de
  afhandeling in `apply.go`, het label per reden in `ReturnLabelKey`.
- Een nieuw commando komt alleen door de allowlist in `internal/dispatch/judge.go`; `lighthouse run`
  past alleen de Kinds in `runKinds` (`internal/cli/run.go`) toe.
- `repeatsHandoff` geeft een Handoff terug die gelijk is aan de vorige zonder voortgang.
- `carrier.go` start elke run met `--permission-mode auto`; `--tools` beperkt de ingebouwde tools,
  maar dat Bash daarmee echt weg is, is niet bewezen. Bash is voor het onderzoek ook nodig (git,
  tests, de Handoff posten). Read-only is dus niet af te dwingen met tools alleen.
- Dogfood: een wijziging onder `pack/` (koppen, skills die `--need hands` geven) gaat ook door `go run ./cmd/lighthouse init --upgrade`.
- Artefacten (comments, docs, deze spec) in het Nederlands; code, namen en commentaar in het Engels.

## Aanpakken

Deel A had geen echte alternatieven: de soort hoort op de Vraag zelf, en de controller post die
Vraag op de plek waar hij nu teruggeeft. Voor het brainstormgeval lagen twee wegen op tafel (mind-
Vraag via de controller, of Teruggegeven met `needs_mind`); gekozen is de Teruggegeven, omdat een
brainstorm een gesprek is en geen antwoord in één comment.

Voor deel B:

| | B1 — skill, schrijven geblokkeerd, controle achteraf | B2 — plan-modus, de controller post |
|---|---|---|
| Hoe | Onderzoeksrun als gewone run (instructies uit de binary, §B3), zonder Edit/Write/NotebookEdit; post zelf een Handoff of een 🤖 Onderzocht | Run in `--permission-mode plan`, schrijft alleen een oordeel naar een notitie in de state-dir; de controller post |
| Read-only | De controller vergelijkt worktree en remote branch voor en na | Sterkst: de run kan niets posten |
| Kosten | Volgt het bestaande patroon van runs (write-handoff, settle) | De Handoff-opbouw opnieuw in Go; headless plan-modus kan hangen op het verlaten ervan |

**Gekozen: B1** (besluit eigenaar). Het volgt het patroon dat runs al hebben, en de meting achteraf
maakt read-only toetsbaar in plaats van beloofd.

## Deel A — mens nodig als Vraag

### A1. De soort op de Vraag

- De Vraag-header krijgt het veld `need` met waarde `mind` of `hands`. Een Vraag zonder het veld is
  `mind`: zo lezen alle bestaande vragen. Protocol-sleutels zijn Engels, zoals de bestaande
  (`internal/protocol/header.go`). *(eigen keuze na spec-review, r1-f13)*
- `lighthouse ask` krijgt `--need mind|hands`, standaard `mind`. De render zet het veld; de
  terugleescheck van `ask` neemt het mee.
- Skills die met `lighthouse ask` om een handeling vragen (zelf pushen, met de hand testen, een
  secret zetten), geven `--need hands`. Welke dat zijn, zoekt de bouwer op in `pack/core/skills/`.
- De Vraag van de workflow-pusher (`pusherQuestion`, "push zelf") is een *hands*-Vraag.

### A2. De controller post een hands-Vraag in plaats van een Teruggegeven

Voor de redenen hieronder post de controller een 🤖 Vraag met `need: hands` in plaats van een
Teruggegeven. Het issue blijft op `Controller`, zonder label. De redenen ontstaan op drie plekken,
en daarmee verschilt wat er na het antwoord opnieuw begint:

| Reden nu | Waar hij ontstaat | Wat de mens doet | Na "gedaan" |
|---|---|---|---|
| `reason_permission` | settle, regel 16 (open run, sessie wacht bij haar prompt) | de permissie als allow-regel in de settings zetten | de sessie hervatten met `--resume` |
| `reason_pr_draft` | settle, regel 12 (open run) | de PR uit draft halen | de sessie van de run hervatten |
| `reason_own_work` | `apply`, bij het claimen van de werkplek (`OwnWorkError`) | het eigen werk van de werkplek pushen of opruimen | de geclaimde actie opnieuw |
| `reason_skill_missing` | `handoff()`, bij het beoordelen van een Handoff (geen run) | de skill installeren in de repo-checkout van de controller (`lighthouse init --upgrade` daar): `Installed` leest `Repo.Dir`, niet de worktree (`internal/cli/tick.go:954`) | de Handoff opnieuw beoordelen en zijn `next` starten |
| `reason_pusher_off` | `handoff()`/`pushAnswer`, en een push-rij in settle | `[dispatch.workflow_push]` in `host.toml` zetten | de Handoff opnieuw beoordelen, resp. de pusher-stap opnieuw |

- Is er een open run (`permission`, `pr_draft`), dan gaat die dicht zoals bij een Teruggegeven.
- Bij `reason_permission` stopt de controller de sessie wanneer hij de Vraag post (besluit eigenaar).
  Zo draait er nooit een tweede proces op dezelfde sessie: de mens klikt de prompt niet weg, maar
  zet een allow-regel en antwoordt "gedaan".
- Bij `reason_pr_draft` is er geen optie "blijft draft": regel 12 vuurt op elke open draft-PR, dus
  hervatten met een draft-PR geeft meteen een nieuwe Vraag. Wie de PR draft wil houden, kiest
  "geef terug". *(r1-f6)*

De tabel is een voorstel van de ontwerper (zie *Wat de bouwer beslist*): het criterium is "een mens
doet één handeling, en daarna kan hetzelfde werk door". Een reden die niet aan dat criterium voldoet,
blijft een Teruggegeven en valt onder deel B.

De Vraag van de controller draagt:

- het veld `reason` met de redensleutel (`reason_permission`, …). Daaraan herkent `answer()` een
  Vraag van de controller; een Vraag van een agent heeft het veld niet. *(r1-f7)*
- de reden als tekst, met het argument (tool en pad, de PR, de werkplek);
- één vraag met twee opties: a "gedaan" en b "geef terug", aanbevolen `a`;
- de sessie van de run in de voetregel als die te hervatten is; anders het veld `restart` met de
  triggersleutel van wat opnieuw begint: `handoff:<comment-id>` voor een Handoff, of de sleutel van
  de geclaimde actie of de pusher-stap (`merge:<pr>:<head>`, …). De controller bouwt de actie
  opnieuw uit de runrij of de comment die de sleutel noemt, met branch, Native, Skip en reden zoals
  de eerste keer; een commando gaat altijd opnieuw door `Judge`. Het veld draagt nooit een vrij
  commando. *(r1-f8)*

### A3. Na het antwoord

Alleen voor een Vraag met het veld `reason` (een Vraag van de controller):

- **"geef terug"**: het antwoord is `b`, of de letterlijke tekst van optie b in de taal van de repo
  (hoofdletters en witruimte tellen niet). Dan volgt een Teruggegeven met de oorspronkelijke reden,
  naar `To do` met `needs_hands`, zonder onderzoek: een mens koos dit. *(r1-f7)*
- **elk ander antwoord** telt als "gedaan": met een sessie hervat `answer()` die zoals nu, met de
  vraag en het antwoord als prompt. Zonder sessie bouwt de controller de actie van `restart` opnieuw,
  met sleutel `answer:<antwoord-id>`.

Een Vraag van een agent (`lighthouse ask`, zonder `reason`) houdt het gedrag van nu, ook met
`need: hands`.

### A4. Status, web en idle

- `issuestate.Of`: rij 2 wordt "het `needs_mind`-label of een open *mind*-Vraag"; rij 3 wordt "het
  `needs_hands`-label zonder blokkade, of een open *hands*-Vraag". Een open *hands*-Vraag is
  *needs hands* ook met een blokkade: de mens kan zijn handeling doen, wat er verder ook wacht.
  `Input` krijgt naast `OpenQuestion` de soort van die vraag.
- Dezelfde regel in `web/src/lib/priorities/derive.ts`, met nieuwe gevallen in
  `tests/pack/fixtures/issue-state/cases.json`.
- De soort moet de web bereiken: `priorities.Build` geeft nu alleen de bool `open_question` door
  (`internal/priorities/priorities.go`). Er komt een veld voor de soort in de overview en de
  gegenereerde API, anders toont productie elke *hands*-Vraag als *needs mind*. *(r1-f12)*
- De web toont de soort bij elke vraag onder *Questions*.
- Het vangnet (`idle`) laat een issue met een open Vraag al met rust; dat geldt voor beide soorten.

## Deel B — de controller onderzoekt een teruggave

### B1. Welke teruggave

De tick start een onderzoek als alles hieronder geldt:

- de laatste protocol-comment is een eigen 🤖 Teruggegeven (token-login), gepost door de tick
  (`decide`/settle);
- de reden is niet `reason_needs_brainstorm` of `reason_interactive`, en het is geen teruggave van
  regel 13 met een actieve blokkade;
- het issue heeft geen open run;
- de sleutel `investigate:<comment-id van de Teruggegeven>` is nog niet gebruikt;
- de Teruggegeven komt niet van een onderzoeksrun zelf, niet na een onderzoek zonder voortgang, en
  niet na een 🤖 Onderzocht (§B4).

Teruggaven die `apply` zelf post en meteen afmaakt (`returnFixPR`, `recoverReturn`,
`returnStartFailed` bij de tweede poging, `reason_own_work` als die niet onder §A2 valt), houden de
weg van nu: label en `To do`, zonder onderzoek. *(eigen keuze na spec-review, r1-f11)*

### B2. De Teruggegeven wacht op het onderzoek

Een Teruggegeven die aan §B1 voldoet, zet nog geen label en laat het issue op `Controller`. Pas de
uitkomst van het onderzoek beslist. Dat betekent:

- `apply` slaat bij zo'n teruggave label en status over (de comment komt wel, de run gaat dicht);
- `finishReturn` maakt zo'n teruggave niet af zolang het onderzoek nog moet of loopt;
- de nieuwe regel `investigate` staat in `next()` vóór `finishReturn`, na `retry`.

Houdt de rem de start tegen (pauze, of een `KindDefer` voor slots of usage), dan wacht het
onderzoek: het issue blijft op `Controller` zonder label tot de rem opengaat. Juist de teruggaven na
een usage-parkering (#481, #19) moeten onderzocht worden, en die vallen samen met een dichte
usage-rem. Mislukt de start na `retry`, dan gaat de teruggave de weg van nu: label en `To do`.

### B3. De onderzoeksrun

- **Instructies uit de binary, niet uit de branch.** Een skill wordt uit de worktree van het issue
  gelezen, en een branch van vóór de uitrol heeft hem niet: elke start zou op `Unknown command`
  stuklopen, zoals de close-check vóór #416. De instructies van het onderzoek zitten daarom in de
  lighthouse-binary en gaan mee via het instructiebestand van de launch
  (`--append-system-prompt-file`); de prompt van de run noemt het issue, de teruggave en het
  transcript. Er komt geen slash-commando en dus geen plek op de allowlist van `judge.go`: een
  Handoff kan het onderzoek niet starten, alleen de regel `investigate`. De runrij krijgt trigger
  `investigate`. *(eigen keuze na spec-review, r1-f4)*
- **Plek**: de worktree van het issue, op de node die hem heeft. De start neemt een werkplek met
  eigen werk (vuil, of commits die origin niet heeft) aan zoals een resume dat doet, zonder checkout:
  juist zo'n werkplek moet onderzocht worden. Er zijn twee `Prepare`-aanroepen, en beide
  behandelen de `OwnWorkError` voor trigger `investigate` als voor een resume: die in `apply`
  (`internal/dispatch/apply.go`, nu alleen voor `KindResume`) en die in `workplace.Launch`
  (`internal/workplace/lifecycle.go`, nu alleen voor `Mode == "resume"`). `LaunchSpec` krijgt daarvoor
  een eigen veld (bijvoorbeeld `AcceptOwnWork`), zodat de onderzoeksrun een verse sessie blijft
  (`--session-id`, geen `--resume`). *(r1-f1, r2-f1)* Is er geen
  worktree meer (werkplek verdwenen), dan maakt `Prepare` er een vanaf `origin/<branch>`. De
  hoofdcheckout is geen plek: `Prepare` weigert die.
- **Wat de run leest**:
  - het transcript van de run die teruggaf (sessie-id en pad staan in de prompt; #624 las het al);
  - het SDD-grootboek in `.superpowers/sdd/`, als dat er is;
  - `git log origin/<branch>..HEAD` en `git status`;
  - de teststand uit het grootboek en het transcript. De run draait de testopdracht niet: wat die
    achterlaat, kan de meting omzetten. *(eigen keuze na spec-review, r1-f10)*
  - de comments van het issue (`lighthouse forge issue view`).
- **Wat de run niet mag**: Edit, Write en NotebookEdit staan uit (`--tools` zonder die drie);
  `git commit` en `git push` staan op de weigerlijst.
- **Eigen afsluiting in settle.** Een run met trigger `investigate` gaat niet door de gewone
  settle-regels: geen `mergeReady`, geen `prDraft`, geen fix-pr-start, geen groen-regel, ongeacht de
  PR's van het issue. Settle sluit hem op drie manieren: op een Handoff, op een 🤖 Onderzocht, of
  anders (klaar zonder beide, stilte, time-out) met een Teruggegeven `reason_no_handoff`, ook als het
  issue een PR heeft. *(r1-f2)*
- **Meting (AC2).** Bij de start legt de controller vast in de runrij: `Dirty` en `Unpushed` van de
  worktree (de meter van `workplace`, die ook op een andere node antwoordt) en de sha van
  `origin/<branch>` (`git ls-remote`, door de controller zelf). De meting na afloop hoort bij het
  verzamelen (gather, in de `RunState` van de open onderzoeksrij), vóór `decide`: een Handoff sluit
  de run en start de volgende fase in dezelfde tick, dus een meting in `apply` komt te laat.
  *(r1-f3)* Is één van de drie anders, dan sluit settle de run niet op zijn Handoff of Onderzocht,
  maar met een Teruggegeven `reason_investigate_wrote` naar `To do` met `needs_hands`; de uitkomst
  telt niet. Antwoordt de node niet op de meting, dan telt dat als anders: zonder meting geen
  uitkomst. *(eigen keuze na spec-review, r1-f14)* Grens: was de worktree al vuil of al ongepusht,
  dan ziet de ja/nee-meter een extra wijziging niet; dan is de weigering van schrijf-tools het
  vangnet.
- **Uitkomst "hervatten veilig"**: de run post een 🤖 Handoff met dezelfde kop als de vorige Handoff
  van het issue (`issue`, `worktree`, `branch`, `anchor`, `next`) en de stand uit het onderzoek in de
  body. Heeft het issue nog geen Handoff (gestart met 🚀 via `newIssue`), dan komt de kop uit de
  runrij die teruggaf: issue, worktree, branch, `anchor: #<nr>` en als `next` het commando van die
  run. Settle sluit de run met `handoff` en de tick start de volgende fase zoals bij elke Handoff.
  `repeatsHandoff` vangt hier vrijwel niets (de body draagt het onderzoek); AC5 rust op §B4.
- **Uitkomst "mens nodig"**: de run post een 🤖 Onderzocht, een nieuwe protocol-soort, met de velden
  `label` (`needs_hands` of `needs_mind`) en `cause`, en in de body precies wat de mens moet doen.
  De controller zet het issue op `To do` met dat ene label.
- **Afmaken van een Onderzocht.** Mislukt het label of de board-write, dan maakt een regel
  `finishInvestigated` (naast `finishReturn`) het af: is de laatste protocol-comment een eigen
  Onderzocht en is er geen open run en geen blokkadelabel, dan opnieuw label en `To do`. Het vangnet
  (`idle`) telt een issue met een eigen Onderzocht als laatste protocol-comment niet, zoals bij een
  eigen Teruggegeven. *(r1-f9)*

### B4. Geen lus (AC1, AC5)

- `investigate:<id>` is per Teruggegeven één keer bruikbaar (`spent`), zoals `repair:<id>`.
- Een Teruggegeven die de onderzoeksrun zelf veroorzaakt (de runrij heeft trigger `investigate`),
  wordt niet onderzocht.
- Een Teruggegeven waarvan de protocol-comment ervoor een eigen 🤖 Onderzocht is, wordt niet
  onderzocht. *(r1-f9)*
- Een Teruggegeven na een Handoff van een onderzoeksrun wordt niet onderzocht, tenzij er tussen die
  Handoff en deze Teruggegeven een andere Handoff staat. Die tussenliggende Handoff is voortgang: het
  werk kwam een fase verder, en een nieuwe doodloper verdient dan weer een onderzoek. Een Handoff
  "is van een onderzoeksrun" als hij gepost is tussen de start en de afsluiting van een runrij met
  trigger `investigate` van dit issue: Handoffs dragen geen sessie-voetregel. *(r1-f15)*

In deze gevallen gaat de teruggave de weg van nu: label volgens `ReturnLabelKey` en `To do`.

### B5. Docs en pack

- `docs/tick.md`: de nieuwe regels `investigate` en `finishInvestigated` in de regelvolgorde, de
  eigen afsluiting van een onderzoeksrun bij de settle-regels, §B1–B4 onder *Teruggegeven en het
  statusmodel*, de nieuwe redenen in de redentabel, en de regel "post een Handoff om te hervatten"
  aangepast. De *hands*-Vraag van de controller in de tabel van de settle-regels (regel 12 en 16) en
  bij de andere redenen uit §A2.
- Protocol-docs: de velden `need`, `reason` en `restart` op de Vraag, en de nieuwe soort
  🤖 Onderzocht met `label` en `cause`.
- `pack/core/headings.toml`: koppen voor Onderzocht, de opties "gedaan" en "geef terug", en de
  nieuwe redenen, in elke taal van het pack.
- De DoD van de milestone *Statusmodel* ("🤖 Teruggegeven en parkeren zetten een issue op `To do` met
  een label") blijft waar voor de teruggaven die overblijven; rij 2 van het statusmodel verandert
  (§A4).
- Een fragment in `changelog.d/`.

## Acceptatiecriteria

Uit het issue, met de keuzes hierboven erin:

1. De tick start bij een Teruggegeven die aan §B1 voldoet één onderzoeksrun, en niet opnieuw voor
   dezelfde teruggave.
2. De onderzoeksrun schrijft niets in de worktree en pusht niets; doet hij dat toch, of is het niet
   te meten, dan gaat het issue naar de mens en telt zijn uitkomst niet.
3. Bij "hervatten veilig" staat er een 🤖 Handoff met dezelfde kop als de vorige Handoff, en de tick
   start de volgende fase.
4. Bij "mens nodig" staat het issue op `To do` met één blokkadelabel en een 🤖 Onderzocht die zegt
   wat de mens moet doen.
5. Een tweede teruggave na een hervatting, zonder voortgang ertussen, gaat naar de mens, niet in een
   lus terug naar het onderzoek.
6. `docs/tick.md` beschrijft de nieuwe stap.
7. Een onderzoeksrun merget geen PR, start geen fix-pr-run en wordt niet gestopt door een draft-PR.

En voor deel A:

8. `lighthouse ask --need hands` post een Vraag met `need: hands`; zonder `--need` is het `mind`.
9. Voor de redenen van §A2 post de controller een *hands*-Vraag met `reason`; het issue blijft op
   `Controller` zonder label. "gedaan" hervat de sessie of bouwt de actie van `restart` opnieuw;
   "geef terug" (b) zet het issue op `To do` met `needs_hands`.
10. Een open *hands*-Vraag is status *needs hands*, een open *mind*-Vraag *needs mind*, in Go en web
    gelijk (`cases.json`), en de web toont dat ook in productie.
11. `reason_needs_brainstorm` en `reason_interactive` gaan zoals nu naar `To do` met `needs_mind`,
    zonder onderzoek.

## Keuzes van de ontwerper

Na de builder-check en de spec-review zelf beslist; de eigenaar kan ze terugdraaien:

- **Rem dicht = wachten** (§B2), niet terugvallen op `To do`.
- **Meting met de ja/nee-meter plus `ls-remote`** (§B3), geen nieuwe meetcall op de node voor HEAD
  of een porcelain-hash; geen antwoord telt als anders.
- **Geen worktree → `Prepare` maakt er een** (§B3), in plaats van het onderzoek over te slaan.
- **Kop uit de runrij** als er geen eerdere Handoff is (§B3).
- **Instructies uit de binary**, geen skill en geen slash-commando (§B3).
- **De run draait de tests niet** (§B3).
- **Teruggaven van `apply` zelf** worden niet onderzocht (§B1).
- **Engelse protocol-sleutels** `need`, `reason`, `restart`, `cause` (§A1, §A2, §B3).
- **Elke Teruggegeven telt bij een actieve blokkade** (§B1): `investigable` sluit elke Teruggegeven uit
  zolang er een blokkade actief is, niet alleen die van regel 13. De judge houdt een niet-spec-Handoff
  onder een blokkade vast, dus een hervatting zou blijven staan; de richting is veilig (minder
  onderzoeken). Zo geeft de regel bij het plaatsen en bij het herlezen hetzelfde antwoord.
- **Onderzocht wint van een Handoff** als de run beide postte; een onbekend label geeft `needs_hands`;
  elk einde zonder oordeel is `reason_no_handoff`; de onderzoeksrun eindigt altijd (zijn claude gaat
  dood); een niet te meten uitkomst is `reason_investigate_wrote` (§B3).

## Wat de bouwer beslist

- De precieze lijst van §A2: elke reden die aan het criterium voldoet, mag erbij; twijfel blijft
  Teruggegeven. Ontwerpkeuze, de lijst hierboven is een voorstel.
- Hoe de onderzoeksrun als Kind door `runKinds` gaat (een `KindStart` met trigger `investigate`, of
  een eigen Kind), en waar de meting van §B3 in de runrij komt.
- De vorm van de prompt en de instructies van de onderzoeksrun (welke velden van de teruggave en het
  transcript erin komen), binnen wat §B3 noemt.
- Of de weigering van `git commit`/`git push` via een PreToolUse-regel of een permissieregel in de
  launch gaat; de meting achteraf is het bewijs, de weigering een vangnet.
- Het fixture-ontwerp in `internal/dispatch/testdata/decide/`; de bestaande fixtures die het huidige
  gedrag pinnen (`*return*.json`, `apply_test.go`) gaan mee.
- Of de plan deel A en deel B als twee plannen of als twee delen van één plan opzet.
