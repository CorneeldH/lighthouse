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
- Dogfood: een nieuwe skill onder `pack/` gaat ook door `go run ./cmd/lighthouse init --upgrade`.
- Artefacten (comments, docs, deze spec) in het Nederlands; code, namen en commentaar in het Engels.

## Aanpakken

Deel A had geen echte alternatieven: de soort hoort op de Vraag zelf, en de controller post die
Vraag op de plek waar hij nu teruggeeft. Voor het brainstormgeval lagen twee wegen op tafel (mind-
Vraag via de controller, of Teruggegeven met `needs_mind`); gekozen is de Teruggegeven, omdat een
brainstorm een gesprek is en geen antwoord in één comment.

Voor deel B:

| | B1 — skill, schrijven geblokkeerd, controle achteraf | B2 — plan-modus, de controller post |
|---|---|---|
| Hoe | Nieuwe skill `/lighthouse-investigate-return` als gewone run, zonder Edit/Write/NotebookEdit; post zelf een Handoff of een 🤖 Onderzocht | Run in `--permission-mode plan`, schrijft alleen een oordeel naar een notitie in de state-dir; de controller post |
| Read-only | De controller vergelijkt worktree en remote branch voor en na | Sterkst: de run kan niets posten |
| Kosten | Volgt het bestaande patroon van runs (write-handoff, settle) | De Handoff-opbouw opnieuw in Go; headless plan-modus kan hangen op het verlaten ervan |

**Gekozen: B1** (besluit eigenaar). Het volgt het patroon dat runs al hebben, en de meting achteraf
maakt read-only toetsbaar in plaats van beloofd.

## Deel A — mens nodig als Vraag

### A1. De soort op de Vraag

- De Vraag-header krijgt het veld `soort` met waarde `mind` of `hands`. Een Vraag zonder het veld is
  `mind`: zo lezen alle bestaande vragen.
- `lighthouse ask` krijgt `--kind mind|hands`, standaard `mind`. De render zet het veld; de terugleescheck
  van `ask` neemt het mee.
- Skills die met `lighthouse ask` om een handeling vragen (zelf pushen, met de hand testen, een
  secret zetten), geven `--kind hands`. Welke dat zijn, zoekt de bouwer op in `pack/core/skills/`.
- De Vraag van de workflow-pusher (`pusherQuestion`, "push zelf") is een *hands*-Vraag.

### A2. De controller post een hands-Vraag in plaats van een Teruggegeven

Voor de redenen hieronder post de controller een 🤖 Vraag met `soort: hands` in plaats van een
Teruggegeven. Het issue blijft op `Controller`, zonder label. De redenen ontstaan op drie plekken,
en daarmee verschilt wat er na het antwoord opnieuw begint:

| Reden nu | Waar hij ontstaat | Wat de mens doet | Na het antwoord |
|---|---|---|---|
| `reason_permission` | settle, regel 16 (open run, sessie wacht bij haar prompt) | de permissie als allow-regel in de settings zetten | de sessie hervatten met `--resume` |
| `reason_pr_draft` | settle, regel 12 (open run) | de PR uit draft halen, of zeggen dat hij draft blijft | de sessie van de run hervatten |
| `reason_own_work` | `apply`, bij het claimen van de werkplek (`OwnWorkError`) | het eigen werk van de werkplek pushen of opruimen | de geclaimde actie opnieuw |
| `reason_skill_missing` | `handoff()`, bij het beoordelen van een Handoff (geen run) | de skill in de worktree installeren | de Handoff opnieuw beoordelen en zijn `next` starten |
| `reason_pusher_off` | `handoff()`/`pushAnswer`, en een push-rij in settle | `[dispatch.workflow_push]` in `host.toml` zetten | de Handoff opnieuw beoordelen, resp. de pusher-stap opnieuw |

- Is er een open run (`permission`, `pr_draft`), dan gaat die dicht zoals bij een Teruggegeven.
- Bij `reason_permission` stopt de controller de sessie wanneer hij de Vraag post (besluit eigenaar).
  Zo draait er nooit een tweede proces op dezelfde sessie: de mens klikt de prompt niet weg, maar
  zet een allow-regel en antwoordt "gedaan".

De tabel is een voorstel van de ontwerper (zie *Wat de bouwer beslist*): het criterium is "een mens
doet één handeling, en daarna kan hetzelfde werk door". Een reden die niet aan dat criterium voldoet,
blijft een Teruggegeven en valt onder deel B.

De Vraag van de controller draagt:

- de reden als tekst, met het argument (tool en pad, de PR, de werkplek);
- één vraag met de opties "gedaan" en "geef terug", aanbevolen `a`;
- de sessie van de run in de voetregel als die te hervatten is; anders het veld `herstart` met wat
  opnieuw begint: `handoff:<comment-id>` (de Handoff opnieuw beoordelen) of het commando van de
  geclaimde actie.

### A3. Na het antwoord

- **"gedaan"** (of elk antwoord dat niet "geef terug" is): met een sessie hervat `answer()` die zoals
  nu, met de vraag en het antwoord als prompt. Zonder sessie begint de controller opnieuw met wat
  `herstart` noemt, met sleutel `answer:<antwoord-id>`.
- **"geef terug"**: Teruggegeven met de oorspronkelijke reden, naar `To do` met `needs_hands`, zonder
  onderzoek (een mens koos dit).
- Een Vraag van een agent (`lighthouse ask`) houdt het gedrag van nu, ook met `soort: hands`.

### A4. Status, web en idle

- `issuestate.Of`: rij 2 wordt "het `needs_mind`-label of een open *mind*-Vraag"; rij 3 wordt "het
  `needs_hands`-label zonder blokkade, of een open *hands*-Vraag". Een open *hands*-Vraag is
  *needs hands* ook met een blokkade: de mens kan zijn handeling doen, wat er verder ook wacht.
- Dezelfde regel in `web/src/lib/priorities/derive.ts`, met nieuwe gevallen in
  `tests/pack/fixtures/issue-state/cases.json`.
- De web toont de soort bij elke vraag onder *Questions*.
- Het vangnet (`idle`) laat een issue met een open Vraag al met rust; dat geldt voor beide soorten.

## Deel B — de controller onderzoekt een teruggave

### B1. Welke teruggave

De tick start een onderzoek als alles hieronder geldt:

- de laatste protocol-comment is een eigen 🤖 Teruggegeven (token-login);
- de reden is niet `reason_needs_brainstorm` of `reason_interactive`, en het is geen teruggave van
  regel 13 met een actieve blokkade;
- het issue heeft geen open run;
- de sleutel `investigate:<comment-id van de Teruggegeven>` is nog niet gebruikt;
- de Teruggegeven komt niet van een onderzoeksrun zelf, en niet na een onderzoek zonder voortgang
  (§B4).

### B2. De Teruggegeven wacht op het onderzoek

Een Teruggegeven die aan §B1 voldoet, zet nog geen label en laat het issue op `Controller`. Pas de
uitkomst van het onderzoek beslist. Dat betekent:

- `apply` slaat bij zo'n teruggave label en status over (de comment komt wel, de run gaat dicht);
- `finishReturn` maakt zo'n teruggave niet af zolang het onderzoek nog moet of loopt;
- de nieuwe regel `investigate` staat in `next()` vóór `finishReturn`, na `retry`.

Houdt de rem de start tegen (pauze, of een `KindDefer` voor slots of usage), dan wacht het
onderzoek: het issue blijft op `Controller` zonder label tot de rem opengaat. Juist de teruggaven na
een usage-parkering (#481, #19) moeten onderzocht worden, en die vallen samen met een dichte
usage-rem. Ontwerpkeuze, zie *Wat de bouwer beslist*. Mislukt de start na `retry`, dan gaat de
teruggave de weg van nu: label en `To do`.

### B3. De onderzoeksrun

- **Commando**: `/lighthouse-investigate-return <nr>`, een nieuwe skill in `pack/core/skills/`,
  trigger `investigate`. Alleen de regel `investigate` start hem: een Handoff met dit commando in
  `next:` wijst `judgeHandoff` af. Zo loopt het onderzoek nooit zonder de meting van hieronder en de
  lusbewaking van §B4.
- **Plek**: de worktree van het issue, via `Prepare` zoals elke run, op de node die de worktree
  heeft. Is er geen worktree meer (werkplek verdwenen), dan maakt `Prepare` er een vanaf
  `origin/<branch>`; de meting begint na `Prepare`. De hoofdcheckout is geen plek: `Prepare` weigert
  die.
- **Wat de run leest**:
  - het transcript van de run die teruggaf (sessie-id en pad staan in de prompt; #624 las het al);
  - het SDD-grootboek in `.superpowers/sdd/`, als dat er is;
  - `git log origin/<branch>..HEAD`, `git status`, en de testopdracht uit `[test_gate]`;
  - de comments van het issue (`lighthouse forge issue view`).
- **Wat de run niet mag**: Edit, Write en NotebookEdit staan uit (`--tools` zonder die drie);
  `git commit` en `git push` staan op de weigerlijst.
- **Meting achteraf (AC2)**: bij de start legt de controller vast in de runrij: `Dirty` en
  `Unpushed` van de worktree (de meter van `workplace`, die ook op een andere node antwoordt) en de
  sha van `origin/<branch>` (`git ls-remote`, door de controller zelf). Bij het afsluiten meet hij
  opnieuw. Is één van de drie anders, dan gaat het issue naar `To do` met `needs_hands` en reden
  `reason_investigate_wrote`, en telt de uitkomst van de run niet. Grens: was de worktree al vuil
  of al ongepusht, dan ziet de ja/nee-meter een extra wijziging niet; dan is de weigering van
  schrijf-tools het vangnet. Ontwerpkeuze, zie *Wat de bouwer beslist*.
- **Uitkomst "hervatten veilig"**: de run post een 🤖 Handoff met dezelfde kop als de vorige Handoff
  van het issue (`issue`, `worktree`, `branch`, `anchor`, `next`) en de stand uit het onderzoek in de
  body. Heeft het issue nog geen Handoff (gestart met 🚀 via `newIssue`), dan komt de kop uit de
  runrij die teruggaf: issue, worktree, branch, `anchor: #<nr>` en als `next` het commando van die
  run. Settle sluit de run met `handoff` en de tick start de volgende fase zoals bij elke Handoff.
  `repeatsHandoff` vangt hier vrijwel niets (de body draagt het onderzoek); AC5 rust op §B4.
- **Uitkomst "mens nodig"**: de run post een 🤖 Onderzocht, een nieuw protocol-soort, met de velden
  `label` (`needs_hands` of `needs_mind`) en `oorzaak`, en in de body precies wat de mens moet doen.
  De controller zet het issue op `To do` met dat ene label.
- **Geen van beide**: settle-regel 14 geeft terug met `reason_no_handoff`. Die teruggave komt van de
  onderzoeksrun en gaat dus direct naar de mens (§B4).

### B4. Geen lus (AC1, AC5)

- `investigate:<id>` is per Teruggegeven één keer bruikbaar (`spent`), zoals `repair:<id>`.
- Een Teruggegeven die de onderzoeksrun zelf veroorzaakt (de runrij heeft trigger `investigate`),
  wordt niet onderzocht.
- Een Teruggegeven na een Handoff van een onderzoeksrun wordt niet onderzocht, tenzij er tussen die
  Handoff en deze Teruggegeven een andere Handoff staat. Die tussenliggende Handoff is voortgang: het
  werk kwam een fase verder, en een nieuwe doodloper verdient dan weer een onderzoek.

In de drie gevallen gaat de teruggave de weg van nu: label volgens `ReturnLabelKey` en `To do`.

### B5. Docs en pack

- `docs/tick.md`: de nieuwe regel `investigate` in de regelvolgorde, §B1–B4 onder *Teruggegeven en
  het statusmodel*, de nieuwe redenen in de redentabel, en de regel "post een Handoff om te
  hervatten" aangepast. De *hands*-Vraag van de controller in de tabel van de settle-regels (regel 16
  en de andere uit §A2).
- Protocol-docs: het veld `soort` op de Vraag, het veld `herstart` op een Vraag van de controller, en
  de nieuwe soort 🤖 Onderzocht.
- `pack/core/headings.toml`: koppen voor Onderzocht en de nieuwe redenen, in elke taal van het pack.
- De DoD van de milestone *Statusmodel* ("🤖 Teruggegeven en parkeren zetten een issue op `To do` met
  een label") blijft waar voor de teruggaven die overblijven; rij 2 van het statusmodel verandert
  (§A4).
- Een fragment in `changelog.d/`.

## Acceptatiecriteria

Uit het issue, met de keuzes hierboven erin:

1. De tick start bij een Teruggegeven die aan §B1 voldoet één onderzoeksrun, en niet opnieuw voor
   dezelfde teruggave.
2. De onderzoeksrun schrijft niets in de worktree en pusht niets; doet hij dat toch, dan gaat het
   issue naar de mens en telt zijn uitkomst niet.
3. Bij "hervatten veilig" staat er een 🤖 Handoff met dezelfde kop als de vorige Handoff, en de tick
   start de volgende fase.
4. Bij "mens nodig" staat het issue op `To do` met één blokkadelabel en een 🤖 Onderzocht die zegt
   wat de mens moet doen.
5. Een tweede teruggave na een hervatting, zonder voortgang ertussen, gaat naar de mens, niet in een
   lus terug naar het onderzoek.
6. `docs/tick.md` beschrijft de nieuwe stap.

En voor deel A:

7. `lighthouse ask --kind hands` post een Vraag met `soort: hands`; zonder `--kind` is het `mind`.
8. Voor de redenen van §A2 post de controller een *hands*-Vraag; het issue blijft op `Controller`
   zonder label, en "gedaan" hervat de sessie of begint opnieuw met wat `herstart` noemt.
9. Een open *hands*-Vraag is status *needs hands*, een open *mind*-Vraag *needs mind*, in Go en web
   gelijk (`cases.json`).
10. `reason_needs_brainstorm` en `reason_interactive` gaan zoals nu naar `To do` met `needs_mind`,
    zonder onderzoek.

## Keuzes van de ontwerper

Na de builder-check zelf beslist; de eigenaar kan ze terugdraaien:

- **Rem dicht = wachten** (§B2), niet terugvallen op `To do`.
- **Meting met de ja/nee-meter plus `ls-remote`** (§B3), geen nieuwe meetcall op de node voor HEAD
  of een porcelain-hash.
- **Geen worktree → `Prepare` maakt er een** (§B3), in plaats van het onderzoek over te slaan.
- **Kop uit de runrij** als er geen eerdere Handoff is (§B3).
- **`judgeHandoff` wijst het onderzoekscommando af** (§B3).

## Wat de bouwer beslist

- De precieze lijst van §A2: elke reden die aan het criterium voldoet, mag erbij; twijfel blijft
  Teruggegeven. Ontwerpkeuze, de lijst hierboven is een voorstel.
- Hoe de onderzoeksrun als Kind door `runKinds` gaat (een `KindStart` met trigger `investigate`, of
  een eigen Kind), en waar de meting van §B3 in de runrij komt.
- De vorm van de prompt van de onderzoeksrun (welke velden van de teruggave en het transcript erin
  komen), binnen wat §B3 noemt.
- Of de weigering van `git commit`/`git push` via een PreToolUse-regel of een permissieregel in de
  launch gaat; de meting achteraf is het bewijs, de weigering een vangnet.
- Het fixture-ontwerp in `internal/dispatch/testdata/decide/`; de bestaande fixtures die het huidige
  gedrag pinnen (`*return*.json`, `apply_test.go`) gaan mee.
