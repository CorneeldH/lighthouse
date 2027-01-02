# De Yes-No Machine van Yegge: wat de Inbox leert over beslissen met beeld

Steve Yegge beschrijft in [Meet the Yes-No Machine](https://steve-yegge.medium.com/meet-the-yes-no-machine-62c8fa57ea01) (1 januari 2027) een scherm tussen hem en zijn agents. Anderen noemen het volgens hem een *Decision Console*. De kern: "you have the LLM feed you information in chunks as small as practical, so you can absorb them quickly and make the calls." De tekst is gelezen op 2027-01-01; de schermafbeeldingen zijn bekeken op 2027-01-02 ([#1343](https://github.com/CorneeldH/lighthouse/issues/1343)).

Vier conclusies voor lighthouse.

1. **De motor staat er al, het scherm niet.** Een 🤖 Vraag met een bundel van hooguit vier deelvragen, elk met opties en een aanbeveling, is wat Yegge's formulier ook doet. De Inbox toont er alleen de vraagzin en de optieteksten van: geen context, geen aanbeveling en geen beeld.
2. **Overnemen: beslissen met beeld.** Drie vaste vormen (varianten naast elkaar, voor en na, een tabel van oud naar nieuw) dekken wat zijn schermen laten zien. Het beeld hoort op de branch `lighthouse-evidence`, niet in een eigen opslag.
3. **Overnemen: een keuze met toelichting en een uitweg naar een gesprek.** Zijn antwoord is altijd een keuze plus optionele tekst, met *Discuss* als uitweg. Dat past binnen een antwoord op een 🤖 Vraag (`server/N3`); alleen *composing* vanuit de UI vraagt een nieuw besluit.
4. **Bewust anders: seats, personages en Beads.** Lighthouse splitst per repo en area en houdt het issue op de forge als gedeelde staat (`docs/developer/strategie.md:38`), zonder tweede database (`strategie/S3`).

## Bronnen en methode

- **Bron.** De beschrijving van [#1343](https://github.com/CorneeldH/lighthouse/issues/1343), met de samenvatting van het artikel, en de comment *Plaatjes bekeken* op dat issue. De beschrijving is geschreven uit een kopie van het artikel die Corneel aanleverde; de comment uit het bekijken van het artikel in Chrome op de Mac, op 2027-01-02.
- **Beperking.** Medium geeft HTTP 403 op automatisch ophalen, dus het artikel is voor deze notitie niet opnieuw gelezen. De volledige tekst en de schermafbeeldingen staan niet in deze publieke repo; deze notitie geeft een samenvatting en korte citaten. Wat niet in de twee bronteksten staat, is hier als *niet na te gaan* gemarkeerd.
- **Lighthouse nu.** Elke bewering over lighthouse noemt een bestand met regelnummer, gelezen op 2027-01-02 op de branch van deze notitie, of een issue.
- **Zelfrapportage.** Zijn opzet rust op volledig vertrouwen in de agents, voor een eigen game. Zijn cijfers (5 tot 10 keer sneller, 100 tot 200 beslissingen per dag) zijn zelfrapportage over twee weken. Aan het einde staan er 207 verzoeken en 201 leesitems open: kleine brokken lossen de schaarse aandacht niet vanzelf op.
- **Reclame.** Het artikel eindigt met reclame voor een betaalde Beads-dienst. De aanbeveling van Beads weegt daarom licht (zie *Vraag 7 en 8*).

## Wat de schermafbeeldingen laten zien

De beschrijvingen hieronder komen uit de comment *Plaatjes bekeken* op [#1343](https://github.com/CorneeldH/lighthouse/issues/1343), niet uit eigen waarneming.

1. **Het hoofdscherm, *The Yes-No Machine* (in Emacs).** Links de agents, elk met een paar items (`?` en een korte titel) en een teller zoals `+35 more`. Midden boven het beeld: spritevarianten naast elkaar en drie gezichten uitvergroot. Midden onder het formulier: id, wie het vroeg en wanneer, de vraag in één zin, `default:` (wat er gebeurt zonder antwoord), `see:` (het pad naar het beeld), `needs: screen`, zeven keuzes en een tekstveld dat leeg mag blijven. Knoppen: *Send*, *Discuss*, *Request Info*, *Obsolete* en *Close*. Rechts *Coming due* (vandaag, morgen), *Lately*, *Health* en vier regels machinerie.
2. ***Every work item builds a custom visualizer page for me*.** Links het formulier met de agentsessie erboven, rechts een HTML-pagina voor dit ene item. Die toont de huidige bomen naast twee alternatieven, uitvergroot én op speelgrootte, met een lijst gemeten afwijkingen. Onderaan dezelfde vraag met vrijwel dezelfde opties en de statusregel `(no choice yet)`.
3. ***Yes-Noer with a judging page popped open in a browser*.** Een lokaal bestand in Chrome. De titel is de vraag, daaronder waar je op moet letten en dat er nog niets veranderd is. Voor en na naast elkaar in twee situaties (*In the open*, *Between walls*); het bijschrift noemt ook wat nog fout is. Opties: niets landen (default), uitgeschakeld landen, nu aanzetten, nog een ronde, afwijzen. Rechtsboven 189 asks en 170 te lezen, met een trendgrafiekje.
4. ***More Yesses and Nos*.** Zelfde indeling. Het beeld is een tabel van oud naar nieuw figuur met aantallen per groep: één besluit over 54 personages. Tellers: 162 asks (−106), 141 te lezen en `held back: 35 hands`. De comment leidt daaruit af dat needs-hands-items vermoedelijk bewust worden achtergehouden; het artikel zelf is daarop niet na te gaan.
5. **Guildhall met *Replies* (tweet van 23 december).** Het midden is nog een gewone agentsessie, met daaronder telefoonschermen voor en na. Rechts *Building*, *Next*, *Replies* en *Needs Steve*; *Replies* toont steeds zijn bericht met het antwoord eronder. Links nog veel machinerie.

Twee extra's uit dezelfde comment:

- ***I still sometimes have to type into agent sessions*** laat zien wat *Discuss* doet. De sessie krijgt een prompt: de vraag blijft open, tijdens het gesprek gaat er geen default in, de agent geeft kort de keuze en zijn voorkeur, en hij legt het besluit als antwoord vast.
- **Wheelhouse**, de voorganger, had alleen een agentlijst, machinerie en één sessie. Geen vragen of formulieren.

Wat *Request Info* en *Obsolete* precies doen, beschrijven de bronnen niet; dat is niet na te gaan.

## Oordeel per onderwerp

| Onderwerp | Yegge | Lighthouse nu | Oordeel | Reden |
|---|---|---|---|---|
| *Composing*: nieuw werk vragen | De mens start werk vanuit de console | Een issue via `/lighthouse-write-issue`, in een sessie. `server/N3` staat vier schrijfacties vanuit de UI toe, een nieuw issue is er geen van (`docs/developer/areas/server.md:52-55`) | `later` | Een nieuw issue vanuit de UI vraagt een nieuw besluit op `server/N3`. Dat beschrijft deze notitie als voorstel (vraag 6). Het issue zette al "nagaan of dat nodig is", en de bronnen tonen die behoefte niet. |
| *Judging or discussing* | Per item een formulier met beeld, een default, keuzes en een vrij tekstveld; *Discuss* als uitweg | Een 🤖 Vraag met opties; de Inbox toont alleen de vraagzin (`internal/overview/overview.go:370`, `internal/protocol/status.go:137`) en de optieteksten zonder aanbeveling (`internal/overview/overview.go:392-407`), als platte tekst (`web/src/components/inbox/Stack.tsx:47`) | `overnemen` | Het voorlopige oordeel "grootste winst" blijft staan: de motor bestaat, het scherm mist context, beeld, toelichting en een uitweg. Vijf vervolgstappen, zie *Vervolg*. |
| *Needs-hands*: altijd op vraag van een agent | Aparte soort; `held back: 35 hands` | `need: do` in de 🤖 Vraag (`internal/protocol/question.go:17-22`, `docs/ask.md:48-51`) met `needs_action`; [#1260](https://github.com/CorneeldH/lighthouse/issues/1260) (open) maakt van elke stop een Vraag met vaste opties | `al goed` | Grotendeels gedekt, zoals het issue al zei; wat ontbreekt, regelt #1260. |
| Controle vooraf | Een verse, vijandige agent leest alles voordat het naar de mens gaat | `lighthouse ask` leest de gerenderde vraag terug op vorm (`docs/ask.md:19-20`), niet op inhoud; review bestaat op spec, plan en PR, niet op de Vraag | `later` | Er is geen meting van hoe vaak een Vraag feitelijk fout is of schijnopties heeft; een extra modelronde per Vraag kost verbruik onder de rem. Zie vraag 5. |
| *Lanes* en seats | Elke agent een naam, een emoji en een vakgebied | Splitsing per repo en per area (`2-area:*`); in lighthouse is een baan (`Lane`) iets anders: de route die een handoff doorgeeft ([woordenlijst](../../woordenlijst.md)) | `bewust anders` | Zie vraag 7. |
| Beads | Een eigen werkgraaf voor duizenden kleine eenheden | Het issue op de forge is de gedeelde staat; geen tweede database (`docs/developer/strategie.md:56`) | `bewust anders` | Zie vraag 8. |

## Oordeel per advies

| Advies | Yegge | Lighthouse nu | Oordeel | Reden |
|---|---|---|---|---|
| 1. Gebruik alleen de beste modellen | Hij bedoelt het ontwerp; "the implementation can go to any model you trust" | Ontwerp, spec en plan in een sessie met de mens; uitvoering op een lane naar keuze van de gebruiker, Codex reviewt ([Yegge-onderzoek van 19 december](2026-12-19-yegge-lessen.md), rij *Rollen per model*) | `al goed` | Het voorlopige "Deels" wordt `al goed`: zijn advies gaat over het ontwerp, en daar zit lighthouse al op het sterkste model plus de mens. |
| 2. Bouw de Yes-No Machine eerst | De console vóór de rest | De motor (tick, Vraag, antwoord uit de UI) bestaat al | `later` | Geen nieuwe bouw vóór de rest; wel een reden om de Inbox-stappen uit *Vervolg* voorrang te geven. |
| 3. Een verse, vijandige agent leest alles voordat het naar een mens gaat | Adversariële controle op elke vraag | Review op spec, plan en PR; op de Vraag alleen een vormcontrole (`docs/ask.md:19-20`) | `later` | Het voorlopige "Overnemen verkennen" wordt `later`: eerst meten hoe vaak een Vraag fout is (vraag 5). Zonder die meting is de kost niet te wegen. |
| 4. Laat geen bureaucratie groeien | Minder regels, minder machinerie | Regels groeien; er is geen vaste snoeistap ([Yegge-onderzoek van 19 december](2026-12-19-yegge-lessen.md), *Regels snoeien*) | `overnemen` → #1379 | Hetzelfde voorstel als punt 1 van *Vervolg* in dat onderzoek; het is nog niet als issue aangemaakt. |
| 5. Alle pushes naar main door één deur | Eén weg naar main | Alles gaat via een PR; de tick merget | `al goed` | Bevestiging. |
| 6. Duurzame werkregistratie, wegwerpsessies | Werk overleeft de sessie | Issue, spec en plan op de forge; handoffs | `al goed` | Bevestiging. |
| 7. *Seats* met een eigen *lane*, en zorg voor het welzijn van het model | Personages per vakgebied | Splitsing per repo en area | `bewust anders` | Personages niet; de redenen voor de splitsing staan bij vraag 7. |

## Antwoorden op de vragen

### 1. Speccen met beeld

**Nu.** Een 🤖 Vraag heeft geen veld voor een beeld: `QuestionFields` kent fase, taak, plek, wat, commando's, vragen, `need`, `reason`, `restart` en `kind` (`internal/protocol/question.go:49-63`). De Inbox toont de vraag als platte tekst (`web/src/components/inbox/Stack.tsx:47`). In `web/src` staat geen `<img>`, geen markdownrenderer en geen `dangerouslySetInnerHTML` (grep op 2027-01-02), en `web/package.json` heeft geen markdownpakket. Een beeld in de Inbox tonen kan dus nog niet.

**Waar het beeld staat.** Op de orphan branch `lighthouse-evidence`; die bestaat nu op origin (`git ls-remote origin lighthouse-evidence` gaf op 2027-01-02 een ref). Een eigen opslag of een kolom in `lighthouse.db` voor beelden botst met het uitgangspunt dat het issue op de forge de gedeelde staat is (`docs/developer/strategie.md:38`). Twee haken:

- `lighthouse evidence publish` publiceert alleen een PNG die een UI-test tijdens de run schreef (`docs/ui-evidence.md:33-38`), en een los geplakt plaatje telt niet als bewijs (`docs/ui-evidence.md:6`). Een mockup bij een spec is geen bewijs. Hij vraagt dus een eigen soort commit op dezelfde branch, met een eigen pad, die `close-issue` en `evidence run` nooit als bewijs lezen.
- Deze repo is publiek, dus alles op die branch is openbaar. Een beeld bij een Vraag hoort daar alleen als het ook in het issue had mogen staan.

**Terug naar de spec.** Het antwoord is een comment op het issue, zoals nu. De controller hervat de sessie die de Vraag stelde met dat antwoord (`docs/ask.md:3-5`). Die sessie verwerkt het in de spec, die als versieketen van comments op het issue staat ([AGENTS.md](../../../AGENTS.md), *Planning documents*). Er is geen nieuw kanaal nodig.

**Oordeel:** `overnemen` → #1375: een beeld bij een 🤖 Vraag, gepubliceerd op `lighthouse-evidence` en getoond in de Inbox.

### 2. Kleine brokken

**Nu.** `lighthouse ask` bundelt 1 tot 4 vragen in één comment, elk met 2 tot 6 opties en precies één aanbeveling (`docs/ask.md:29-42`, `internal/protocol/question.go:13`). De Inbox toont per issue één open Vraag: de vragen staan in een map per issue (`internal/inbox/inbox.go:105`, `:236`). Een soort vraag die op `self` staat, komt niet bij de mens (`docs/ask.md:63-66`).

**Een spec opdelen.** Ja, voor de keuzes in een spec: drie losse keuzes zijn één Vraag met drie deelvragen. Bundelen zoals bij *More Yesses and Nos* (één besluit over 54 personages) houdt het aantal laag. `ask` vraagt wel een controller-run (`docs/ask.md:12-13`); een interactieve sessie heeft nog geen beschreven commando, en dat is een criterium van [#1260](https://github.com/CorneeldH/lighthouse/issues/1260).

**Wanneer het niet werkt.** Als de opties zelf nog niet bestaan, of als een keuze de andere verandert. Dan is een gesprek nodig. *Discuss* is daarvoor de uitweg: de vraag blijft open, er gaat geen default in, en het besluit wordt het antwoord. In lighthouse past dat als vaste optie *bespreken in een sessie*, die `needs_session` zet; een sessie starten vanuit de UI staat bij de No-Gos van [milestone 41](https://github.com/CorneeldH/lighthouse/milestone/41), *Inbox en Priorities: zien wat nu aandacht vraagt* ("Een sessie starten of met een run praten vanuit de UI (#795)"; gelezen met `lighthouse forge milestone view` op 2027-01-02).

**Honderden vragen voorkomen.** Drie remmen bestaan al: hooguit vier vragen per comment, één open Vraag per issue in de Inbox, en `[question_rights]`. De vierde, een aandachtsbudget voor de rem van de tick, is voorgesteld in het [Yegge-onderzoek van 19 december](2026-12-19-yegge-lessen.md) (*Tempo en aandacht als rem*). Yegge's eigen 207 open verzoeken laten zien dat kleine brokken zonder zo'n rem gaan stapelen.

**Oordeel:** `overnemen` → #1378: een vaste optie *bespreken* die de Vraag openhoudt en `needs_session` zet. Daarnaast `overnemen` → #1374: de Inbox toont de context van een Vraag (`what`, `where`) en markeert de aanbevolen optie, het equivalent van Yegge's `default:`.

### 3. Judging

**Nu.** Een UI-criterium kan een Evidence-rij met een screenshot krijgen: *Result* eindigt op ` · ![alt](url)` met een link die de commit pint (`docs/ui-evidence.md:21-29`), en lighthouse zet dat in deze repo zelf aan (`lighthouse.toml:184-186`, `docs/ui-evidence.md:56`). De Inbox toont geen PR's en geen beelden (`web/src/components/inbox/Stack.tsx:26-52`). Een groene PR merget de tick zelf ([#294](https://github.com/CorneeldH/lighthouse/issues/294)).

**Antwoord.** Ja, het kan: een Vraag met de UI-rij als beeld (voor en na), *waar let je op* en *wat is nog fout*, en als opties goedkeuren of teruggeven. Het antwoord is dan een gewoon antwoord op een 🤖 Vraag. Twee voorwaarden: het beeld uit vraag 1, en een plek in de keten waar de tick op het oordeel wacht in plaats van zelf te mergen. Dat laatste is een beslispunt in de zin van [#417](https://github.com/CorneeldH/lighthouse/issues/417): een vaste vraag, vaste antwoorden en een instelbare beslisser, hier de mens.

**Oordeel:** `overnemen` → #1376: een visueel oordeel over een PR in de Inbox, op het contract van #417.

### 4. Visualisaties per item

**Vaste set.** De vijf schermen laten drie vormen zien: varianten naast elkaar (sprites, bomen), voor en na (judging-pagina, Guildhall) en een tabel van oud naar nieuw (54 personages). Die dekken de vier beslissingen uit de vraag:

| Beslissing | Vorm |
|---|---|
| ontwerpkeuze | varianten naast elkaar, met de aanbevolen variant gemarkeerd |
| UI-wijziging | voor en na, met *waar let je op* en *wat is nog fout* |
| architectuur | varianten naast elkaar als Mermaid-diagram, in de tekst van de Vraag |
| keuze tussen opties | tabel van oud naar nieuw, of opties met hun gevolg per rij |

Een vaste set is een haalbaar begin: elke vorm is een of twee afbeeldingen plus tekst, en dat past in de Vraag uit vraag 1.

**Eigen pagina per item (alternatief).** Yegge laat de agent per item een HTML-pagina bouwen, die hij als lokaal bestand in Chrome opent. Dat geeft meer vrijheid, maar de pagina is code van een agent. `lighthouse serve` embedt de SPA in de binary (`docs/architecture/server.md:52`); in `internal/server` en `web/src` staat geen `Content-Security-Policy`, geen `iframe` en geen `sandbox` (grep op 2027-01-02). Zo'n pagina veilig tonen vraagt minstens een iframe met `sandbox` zonder scripts, van een andere origin dan de API die schrijft. **Open punt**: of dat genoeg is, en of een pagina zonder scripts nog iets toevoegt boven de vaste set. Daarom nu niet.

**Oordeel:** vaste set valt onder het vervolgissue van vraag 1; de eigen pagina is `later`.

### 5. Controle vooraf

**Nu.** `lighthouse ask` weigert een vraag die het zelf niet terug kan lezen (`docs/ask.md:19-20`), en elke vraag moet een aanbeveling hebben (`docs/ask.md:41-42`). Of de feiten kloppen en de opties echt zijn, controleert niemand vóór de Inbox. Bij een antwoord schrijft de dispatcher de scores `question.recommendation` en `question.answer` per soort vraag (`docs/ask.md:57-61`).

**Loont het?** Niet na te gaan met wat er is: er bestaat geen telling van Vragen met foute feiten of schijnopties. De kost is wel te benoemen: een extra modelronde per Vraag, die de repo moet lezen om feiten te toetsen, en die onder dezelfde verbruiksrem valt als de runs. Bij 100 tot 200 beslissingen per dag, zoals Yegge meldt, is dat een tweede run per beslissing.

**Oordeel:** `later`. Eerst een signaal dat een Vraag fout was, bijvoorbeeld een antwoord dat geen van de opties kiest of een toelichting (vraag 6) die de premisse tegenspreekt. Pas met die telling is een vijandige controle af te wegen, en dan als beslisser op het contract van #417.

### 6. Schrijven vanuit de UI

**Nu.** `server/N3` staat vier schrijfacties vanuit de UI toe: de rang van een milestone, een antwoord-comment op een 🤖 Vraag, `needs_action` weghalen en een instellingen-PR (`docs/developer/areas/server.md:52-55`). Een Vraag naar één punt is vanuit de UI nog niet te beantwoorden (`docs/developer/areas/server.md:66-68`). Het antwoord is de tekst van `protocol.RenderAnswer` (`docs/inbox-acties.md:14-16`). Met opties neemt die alleen de keuze: de vrije tekst telt alleen bij een vraag zonder opties (`internal/protocol/question.go:452-471`). De UI volgt dat: een tekstveld verschijnt alleen zonder opties (`web/src/components/inbox/AnswerControls.tsx:61-75`, `:89-96`).

**Past een oordeel binnen *antwoord op een 🤖 Vraag*?** Ja. Goedkeuren, teruggeven, een ontwerpkeuze en een spec-opmerking zijn allemaal een comment als antwoord op een open Vraag. Yegge's knoppen vallen er ook onder:

| Yegge | Als antwoord op een 🤖 Vraag |
|---|---|
| *Send* met keuze en tekst | keuze plus optionele toelichting; vraagt een wijziging van `RenderAnswer`, geen nieuw besluit |
| *Discuss* | vaste optie *bespreken in een sessie*, die `needs_session` zet (vraag 2) |
| *Request Info* | een antwoord met alleen tekst; wat Yegge's knop precies doet, is niet na te gaan |
| *Obsolete* | de vaste optie *sluiten* uit [#1260](https://github.com/CorneeldH/lighthouse/issues/1260) |

Eén haak: op een handen-Vraag leest de tick de kale optietekst (`gedaan`, `geef terug`, `docs/inbox-acties.md:15-16`). Een toelichting erbij mag die lezing niet breken.

**En *composing*?** Een nieuw issue vanuit de UI past niet in de vier acties. Dat vraagt een nieuw besluit. **Voorstel**, geen wijziging van `server/N3` in deze notitie: een vijfde schrijfactie *een issue aanmaken*, met als CLI-tegenhanger `lighthouse forge issue create`, op dezelfde functies zoals `server/N3` dat voor de andere vier eist. Een sessie starten vanuit de UI blijft erbuiten: dat is een No-Go van [milestone 41](https://github.com/CorneeldH/lighthouse/milestone/41).

**Oordeel:** `overnemen` → #1377: een keuze plus optionele toelichting in één antwoord. *Composing* vanuit de UI is `later`.

## Schetsen

### a. Eén spec-beslissing met beeld

```text
┌ Inbox · Needs action ────────────────────────────────────────────────┐
│ #N Nieuwe kaart voor de Inbox (voorbeeld)               need: decide │
│ fase: spec · waar: keuze 2 van 3 · wat: de indeling van de kaart     │
│                                                                      │
│  [ variant A ]   [ variant B ★ ]   [ variant C ]   ← lighthouse-     │
│   beeld          beeld              beeld            evidence        │
│                                                                      │
│ Welke indeling krijgt de kaart?                                      │
│  ( ) A: titel boven, acties rechts                                   │
│  (•) B: titel boven, acties onder   ★ aanbevolen                     │
│  ( ) C: compact, acties bij hover                                    │
│ Toelichting (mag leeg): [ B, maar met de teller rechts        ]      │
│                                                                      │
│  [Verstuur]   [Bespreken in een sessie]                              │
└──────────────────────────────────────────────────────────────────────┘
        │ antwoord-comment: "B — toelichting: …"
        ▼
  tick hervat de run ──► run verwerkt de keuze in de spec (nieuwe versie als comment)
```

### b. Eén visueel oordeel over een PR

```mermaid
flowchart TD
    PR["PR #N groen (voorbeeld)<br/>Evidence: UI-rij met voor en na"] --> Q["🤖 Vraag: visueel oordeel<br/>beeld voor en na (lighthouse-evidence)<br/>waar let je op: de teller rechtsboven<br/>wat is nog fout: de focusring in donker"]
    Q --> I{"Inbox: de mens kiest"}
    I -->|goedkeuren| M["tick merget op de gemeten SHA"]
    I -->|teruggeven + toelichting| R["run hervat met de toelichting"]
    I -->|bespreken in een sessie| S["needs_session"]
```

## Vraag 7 en 8

**Vraag 7, lanes.** `bewust anders`. De personages neemt lighthouse niet over. Zijn drie redenen voor de splitsing zijn al gedekt of passen niet: een smallere context komt bij lighthouse uit de area (`2-area:*`, met een eigen doc per area), overzicht voor de mens uit de Inbox per repo, en bewuste spanning tussen belangen uit de review door een ander model en de mens. Het woord *lane* heeft in lighthouse bovendien al een andere betekenis (de baan in een handoff, [woordenlijst](../../woordenlijst.md)). Voor paia is het oordeel `later`: de bronnen zeggen niets over de groei van paia, dus een splitsing per vakgebied is pas te toetsen als de context per repo en area daar te breed blijkt.

**Vraag 8, Beads.** `bewust anders`. Zijn argument is de hoeveelheid: duizenden kleine eenheden passen niet in een tracker voor mensen. Lighthouse heeft die hoeveelheid niet als doel; een Vraag bundelt juist kleine keuzes in één comment op het issue. Een eigen werkgraaf is een tweede database, en die sluit `strategie/S3` uit (`docs/developer/strategie.md:56`). Het [Yegge-onderzoek van 19 december](2026-12-19-yegge-lessen.md) koos bewust voor het issue op de forge (rij *Werkgraaf*). Het artikel eindigt met reclame voor een betaalde Beads-dienst, dus zijn aanbeveling weegt licht.

## Vervolg

Per oordeel *overnemen* een vervolgissue. Ze staan niet op Controller: Corneel kiest na het lezen van deze notitie wat er gebouwd wordt.

1. De Inbox toont de context van een 🤖 Vraag (`what`, `where`) en markeert de aanbevolen optie (vraag 2; *judging*) → #1374
2. Een beeld bij een 🤖 Vraag, gepubliceerd op `lighthouse-evidence` en getoond in de Inbox, met de vaste set van drie vormen (vraag 1 en 4) → #1375
3. Een visueel oordeel over een PR in de Inbox: de UI-rij voor en na, met goedkeuren of teruggeven, op het contract van #417 (vraag 3) → #1376
4. Een keuze plus optionele toelichting in één antwoord op een 🤖 Vraag (vraag 6) → #1377
5. Een vaste optie *bespreken in een sessie* die de Vraag openhoudt en `needs_session` zet (vraag 2) → #1378
6. Een vaste snoeironde voor regels, hooks en instructies, met een beslisissue per ronde (advies 4; punt 1 van *Vervolg* in het [Yegge-onderzoek van 19 december](2026-12-19-yegge-lessen.md)) → #1379

Geen issue, met reden:

- *Composing* vanuit de UI (`later`): vraagt een nieuw besluit op `server/N3`, beschreven als voorstel bij vraag 6.
- Controle vooraf (`later`): eerst een telling van foute Vragen (vraag 5).
- Een eigen pagina per item (`later`): de veiligheid in `lighthouse serve` is een open punt (vraag 4).
