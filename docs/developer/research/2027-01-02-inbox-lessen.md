# Opkomen en wegzakken: wat lighthouse van zes inboxen leert

De Inbox van lighthouse toont wat nu op de mens wacht, onder meer in de stapels *Needs action now* en *Needs session now*; daarnaast zijn er de stapel *Contradictions* en de groep milestones zonder open issue. Sinds [#1298](https://github.com/CorneeldH/lighthouse/issues/1298) blijft een geblokkeerd issue daar in de regel buiten en telt de stapel hoeveel dat er zijn ([server](../../architecture/server.md)). Voor de spike [#1145](https://github.com/CorneeldH/lighthouse/issues/1145) is nagegaan hoe zes producten hun inbox inrichten: wat komt er binnen, wat zakt weg, en hoe komt het terug. De uitkomsten zijn genummerde conclusies, **Overnemen** of **Bewust niet**. Ze bouwen voort op #1298 en vervangen het niet.

Drie lijnen lopen door de conclusies heen.

1. **De Inbox is getrieerd, niet "ongelezen".** Een item staat erin omdat er nu iets van de mens nodig is, en gaat eruit als dat is afgehandeld.
2. **Wegzakken is niet verdwijnen.** Wat niet getoond wordt, blijft vindbaar, met de reden erbij.
3. **Regels horen in de repo.** Vandaag staan de regels van de Inbox in Go-code (`place` in `internal/inbox/inbox.go` en `issuestate.Of`). In het ontwerp moeten ze in `lighthouse.toml` komen, zodat ze via een PR veranderen ([instellingen](../areas/settings.md)), na een besluit van de mens (S6 in [de strategie](../strategie.md)). Wat je in de UI filtert, blijft alleen een weergavekeuze.

## HEY

### Hoe het de inbox inricht

- Een nieuwe afzender gaat eerst door de [Screener](https://help.hey.com/article/722-the-screener): ja of nee. Ja stuurt de mail naar de Imbox, of naar keuze naar The Feed of Paper Trail. Nee houdt de afzender buiten, zonder dat die het merkt. Eerdere keuzes staan in de Screener History en zijn te herzien.
- De [Imbox](https://help.hey.com/article/759-imbox) is voor belangrijke, directe mail. Bovenaan staat *New for You* (ongelezen), daaronder *Previously Seen*. HEY heeft geen archief; een nieuw bericht in een gelezen draad zet de draad weer bovenaan.
- [The Feed](https://help.hey.com/article/761-the-feed) is voor nieuwsbrieven en abonnementen, al geopend en nieuwste eerst. Standaard wordt mail daar na 90 dagen opgeruimd.
- [Paper Trail](https://help.hey.com/article/787-paper-trail) is voor bonnen, orderbevestigingen en andere transactiemail.
- De bestemming is een instelling per afzender; een losse mail verplaatsen verandert die instelling niet ([Imbox](https://help.hey.com/article/759-imbox)).
- [Bubble Up](https://hey.com/features/bubble-up/) legt een mail een tijd weg en laat hem daarna weer bovenaan de Imbox komen. [Set Aside](https://hey.com/features/set-aside/) legt mail op een eigen stapeltje onderaan het scherm, om later op terug te komen.

### Wat lighthouse overneemt of bewust niet

1. **Overnemen: de bestemming volgt uit een vaste, herzienbare regel per soort.** Bij HEY kiest de gebruiker één keer per afzender waar mail heen gaat. Bij lighthouse is de soort de toestand van het issue (label, open Vraag, blokkade, datum). De regel staat nu in code en moet in `lighthouse.toml` komen.
2. **Bewust niet: een Screener.** Lighthouse laat niet per issue of per afzender toe of weren. Wat in de Inbox komt, volgt uit wat er van de mens nodig is; een handmatige poort ervoor is een tweede keer triëren.
3. **Bewust niet: *New for You* en *Previously Seen*.** Gezien zijn zegt niet of er nog iets moet gebeuren. Een gelezen Vraag zonder antwoord wacht nog steeds.
4. **Bewust niet: aparte bakken zoals The Feed en Paper Trail.** Informatie die niets vraagt, hoort niet in de Inbox; daarvoor zijn de andere weergaven van `lighthouse serve` en de forge.

## Superhuman

### Hoe het de inbox inricht

- [Split Inboxes](https://help.superhuman.com/hc/en-us/articles/46005619081101-Default-Split-Inbox) zijn secties bovenaan de inbox, elk met een teller. *Important* bevat persoonlijke en belangrijke berichten, *Other* mailinglijsten en automatische berichten; verder zijn er onder meer VIP, Team, News en Calendar.
- Een [eigen split](https://help.superhuman.com/hc/en-us/articles/46005636204941-Custom-Split-Inbox) is een zoekdefinitie (`From:`, `Subject:` enzovoort) of een Auto Label. Superhuman raadt niet meer dan zeven splits aan, en een lege split is te verbergen.
- Een split bevat wat nog actie vraagt; afgehandelde mail hoort in een map ([FAQ](https://help.superhuman.com/hc/en-us/articles/46005619081101-Default-Split-Inbox)).
- [Remind Me](https://help.superhuman.com/hc/en-us/articles/46005666142733-Remind-Me) haalt een bericht uit de inbox en zet het op het gekozen moment weer bovenaan. Standaard geldt *if no reply*: komt er eerder antwoord, dan vervalt de herinnering. Met *regardless* komt het bericht altijd terug. Wat wacht, staat in de map Reminders; wat terug is, kan een eigen split krijgen.

### Wat lighthouse overneemt of bewust niet

5. **Overnemen: terugkomen op een gebeurtenis, niet alleen op een datum.** *If no reply* is een regel als "komt op als er niets gebeurt". De echte tegenhanger is een `In progress` die dagen stilligt. De andere voorbeelden in #1145 komen op door iets dat wel gebeurt (een blocker die dichtgaat, een Teruggegeven) of op een datum (`--check-on`).
6. **Overnemen: zien dát iets terug is.** Superhuman kan wat terugkomt een eigen split geven. Lighthouse moet dat uitbreiden met iets dat de bron niet beschrijft: een issue dat opkomt, toont in de Inbox ook waarom (bijvoorbeeld "blocker #N dicht"). In de eerste versie krijgt van het opkomen alleen `stale` een eigen reden.
7. **Bewust niet: snoozen als handeling van de gebruiker in de eerste versie.** Een wachtdatum staat al op het issue zelf (`blocked_external` met een datum) en geldt dan voor iedereen. Een persoonlijke snooze vraagt een toestand per gebruiker die de eerste versie niet nodig heeft.
8. **Bewust niet: door de gebruiker gebouwde splits.** De twee werkstapels blijven *Needs action now* en *Needs session now*, naast *Contradictions* en de milestones zonder open issue. Meer splitsen gebeurt met filters, die niets aan de regels veranderen.

## Gmail

### Hoe het de inbox inricht

- De gebruiker kiest een [indeling](https://support.google.com/mail/answer/18522?hl=en): *Default* (tabbladen), *Important first*, *Unread first*, *Starred first*, *Priority Inbox* of *Multiple Inboxes*.
- *Priority Inbox* verdeelt de inbox in zelfgekozen secties, zoals "Important and unread", "Starred", "Everything else" of een eigen label ([bron](https://support.google.com/mail/answer/18522?hl=en)).
- Met *Default* sorteert Gmail zelf in [categorieën](https://support.google.com/mail/answer/3094499?hl=en) (Primary, Social, Promotions, Updates, Forums). Verplaatsen helpt Gmail je voorkeur leren; eigen categorieën maken kan niet.
- [Belangrijkheid](https://support.google.com/mail/answer/186543?hl=en) leidt Gmail af uit onder meer aan wie je mailt, wat je opent en beantwoordt en wat je archiveert. Bij het merkteken is te zien waarom een mail belangrijk is, en je kunt het corrigeren.
- Een [gesnoozede mail](https://support.google.com/mail/answer/7622010?hl=en&co=GENIE.Platform%3DDesktop) verdwijnt tijdelijk uit de inbox, komt op het gekozen moment bovenaan terug en is intussen te vinden onder *Snoozed*.
- Of en wanneer Gmail uit zichzelf aan een onbeantwoorde mail herinnert (*nudges*): niet nagegaan.

### Wat lighthouse overneemt of bewust niet

9. **Overnemen: de reden is op te vragen.** Gmail laat zien waarom het iets belangrijk vindt. Lighthouse moet bij een weggezakt item de regel tonen die het deed zakken.
10. **Bewust niet: een geleerde of verborgen rangorde.** De plaats in de Inbox moet volgen uit geschreven regels en het prio-gewicht, niet uit gedrag van de gebruiker. Anders zou een instelling zonder PR veranderen ([instellingen](../areas/settings.md)).
11. **Bewust niet: een keuze uit meerdere indelingen.** Er is één betekenis van de Inbox. Twee mensen op dezelfde repo zien dezelfde regels; alleen de filters verschillen.

## Shortwave

### Hoe het de inbox inricht

Alles hieronder komt uit de gids [Customize your Shortwave](https://shortwave.com/docs/guides/customize-your-shortwave-settings).

- *Bundles* voegen verwante draden samen tot één regel, die je in één keer kunt snoozen, verwijderen of op *done* zetten. Er zijn bundels per label en per afzender of mailinglijst.
- *Delivery schedules* houden mail met een label of van een contact vast tot een gekozen moment.
- *Splits* zijn tabbladen die als zoekweergave over de inbox liggen. *Other* vangt wat nergens past. Een split toont alleen wat nog in de inbox staat; wat *done* is, vind je via zoeken.
- *Done* archiveert, maar verandert niet of iets gelezen is.
- Met *AI filters* beschrijf je in gewone taal wat gelabeld, gearchiveerd of als belangrijk gemerkt wordt. Je kunt op geselecteerde mail nakijken wat een filter doet en waarom.

### Wat lighthouse overneemt of bewust niet

12. **Overnemen: afgehandeld en gelezen zijn twee dingen.** Alleen afhandelen haalt een item uit de Inbox; openen doet niets.
13. **Bewust niet: iets uit beeld halen dat alleen via zoeken terug te vinden is.** Wat in Shortwave *done* is, staat in geen enkele split meer. Lighthouse telt al per stapel wat door een blokkade niet getoond wordt, en moet dat straks voor elke reden van wegzakken doen.
14. **Bewust niet: bundels in de eerste versie.** Elk item vraagt een eigen oordeel; een bundel die je in één keer afdoet, past daar niet bij.
15. **Bewust niet: bezorgschema's.** De Inbox wordt gelezen als de mens tijd heeft; vasthouden tot een uur voegt niets toe.
16. **Bewust niet: filters in vrije taal die een model uitvoert.** Regels zijn vaste voorwaarden op feiten van het issue.

## Linear

### Hoe het de inbox inricht

- De [Inbox](https://linear.app/docs/inbox) is het meldingencentrum: gebeurtenissen op issues waarop je geabonneerd bent, onder meer doordat je ze maakte, kreeg toegewezen of genoemd werd. Wat erin komt, kun je niet kiezen.
- Het tabblad *Priority* scheidt wat aandacht vraagt van de rest. Linear kiest dat standaard zelf; je kunt het aanpassen ([changelog 2026-09-03](https://linear.app/changelog/2026-09-03-priority-inbox)). Op welke gronden Linear kiest: niet nagegaan.
- *Snooze* verbergt een melding tot een tijdstip, waarna ze terugkomt; gesnoozede meldingen zijn weer te tonen. Een *reminder* verbergt niets en geeft op het moment een melding. Archiveren kan niet, verwijderen wel ([bron](https://linear.app/docs/inbox)).
- [Triage](https://linear.app/docs/triage) is iets anders: de instroom van een team, voor issues uit integraties of van buiten het team. Je accepteert, wijst af (met een uitleg), markeert als duplicaat of snoozet. Een gesnoozed triage-issue komt terug op het tijdstip of eerder bij nieuwe activiteit, en is te zien via de weergaveopties.
- Triage-regels (betaalde plannen) passen bij binnenkomst eigenschappen aan of sturen door, van boven naar beneden.

### Wat lighthouse overneemt of bewust niet

17. **Overnemen: de inbox is een werklijst van oordelen, met een vaste uitkomst per item.** Triage eindigt in accepteren, afwijzen of uitstellen. Bij lighthouse is een item een Vraag met context en eventueel een beeld, en is het klaar als het antwoord gegeven of de handeling gedaan is ([#1374](https://github.com/CorneeldH/lighthouse/issues/1374), [#1375](https://github.com/CorneeldH/lighthouse/issues/1375), [#1377](https://github.com/CorneeldH/lighthouse/issues/1377), [#1378](https://github.com/CorneeldH/lighthouse/issues/1378)).
18. **Overnemen: nieuwe activiteit haalt iets uit zijn slaap.** Een gebeurtenis die ertoe doet (blocker dicht, Teruggegeven, nieuwe Vraag) weegt zwaarder dan een regel die iets liet zakken.
19. **Bewust niet: een meldingenstroom.** Lighthouse toont toestanden van issues, niet elke gebeurtenis. Eén issue staat één keer in de Inbox.
20. **Bewust niet: een tweede bak voor de instroom.** Nieuwe issues beoordelen is triage van het issue zelf en niet iets van de Inbox; "nieuw" wordt hoogstens een filter of markering.

## GitHub Notifications

### Hoe het de inbox inricht

- De [inbox](https://docs.github.com/en/subscriptions-and-notifications/how-tos/viewing-and-triaging-notifications/managing-notifications-from-your-inbox) toont alles wat niet *Done* of uitgeschreven is, gelezen en ongelezen; `is:unread` toont alleen het ongelezene.
- *Done* haalt een melding weg; ze blijft 3 maanden te zien via `is:done`. *Save* bewaart haar onbeperkt. *Unsubscribe* haalt haar weg tot je weer wordt genoemd of om een review wordt gevraagd ([bron](https://docs.github.com/en/subscriptions-and-notifications/how-tos/viewing-and-triaging-notifications/managing-notifications-from-your-inbox)).
- Er zijn vaste filters (onder meer toegewezen, reviewverzoek, genoemd) en tot 15 eigen filters, op `repo:`, `is:`, `reason:`, `author:` en `org:`. Zoeken op titel en uitsluiten met `NOT` kan niet ([filters](https://docs.github.com/en/subscriptions-and-notifications/reference/inbox-filters)).
- Of een melding die op *Done* staat terugkomt bij nieuwe activiteit: niet nagegaan.

### Wat lighthouse overneemt of bewust niet

21. **Overnemen: elke reden is een filter.** GitHub heeft `reason:`. In het ontwerp hoort de reden waarom iets opkwam of wegzakte zichtbaar en filterbaar te zijn, ook voor het weggezakte. In de eerste versie tonen weggezakte items hun reden en krijgt van het opkomen alleen `stale` een eigen reden; een filter op reden komt er niet in.
22. **Bewust niet: *Done* als knop die iets uit beeld haalt zonder het af te handelen.** Bij lighthouse verdwijnt een item doordat de toestand op de forge verandert. Anders loopt de Inbox uit de pas met het issue.
23. **Bewust niet: *Saved* of andere toestand per gebruiker in de eerste versie.** Geen gezien, bewaard of gesnoozed: de regels (straks in `lighthouse.toml`) en de feiten op het issue bepalen de plaats.
24. **Bewust niet: filters opslaan als regels.** Een filter in de UI is een weergavekeuze van de gebruiker. Een regel die voor iedereen geldt, zal via `lighthouse.toml` en een PR gaan.

## Wat dit voor het ontwerp betekent

| Vraag uit #1145 | Antwoord | Conclusies |
|---|---|---|
| Nieuw, ongelezen of getrieerd? | Getrieerd; "klaar" is afgehandeld | 3, 12, 17, 22 |
| Wat laat opkomen? | Een gebeurtenis of datum die maakt dat de mens nu iets kan | 5, 6, 18 |
| Wat laat wegzakken? | Een regel op feiten van het issue; vindbaar met reden | 9, 13, 21 |
| Waar staan de regels? | Nu in code; ze moeten in `lighthouse.toml` komen. De UI filtert alleen | 1, 10, 24 |
| Gezien en snoozen? | Niet in de eerste versie | 7, 23 |

Of een `In progress` een item van zijn plaats haalt, volgt niet uit deze zes producten. Dat legt de spec vast.

## Bronnen en methode

Alles is gelezen op 2027-01-02, alleen uit pagina's van de makers zelf. Niet geprobeerd in de producten: dit beschrijft wat de documentatie zegt. Wat niet na te gaan was, staat hierboven als "niet nagegaan". De help van Superhuman weigert een gewoon ophalen van de webpagina (HTTP 403); die drie artikelen zijn gelezen via de openbare help-center-API van Superhuman. De link in de tabel wijst naar het artikel zelf.

| Product | Pagina | Geraadpleegd |
|---|---|---|
| HEY | [The Screener](https://help.hey.com/article/722-the-screener) | 2027-01-02 |
| HEY | [The Imbox](https://help.hey.com/article/759-imbox) | 2027-01-02 |
| HEY | [The Feed](https://help.hey.com/article/761-the-feed) | 2027-01-02 |
| HEY | [Paper Trail](https://help.hey.com/article/787-paper-trail) | 2027-01-02 |
| HEY | [Bubble Up](https://hey.com/features/bubble-up/) | 2027-01-02 |
| HEY | [Set Aside](https://hey.com/features/set-aside/) | 2027-01-02 |
| Superhuman | [Default Split Inbox](https://help.superhuman.com/hc/en-us/articles/46005619081101-Default-Split-Inbox) | 2027-01-02 |
| Superhuman | [Custom Split Inbox](https://help.superhuman.com/hc/en-us/articles/46005636204941-Custom-Split-Inbox) | 2027-01-02 |
| Superhuman | [Remind Me](https://help.superhuman.com/hc/en-us/articles/46005666142733-Remind-Me) | 2027-01-02 |
| Gmail | [Change your Gmail inbox layout](https://support.google.com/mail/answer/18522?hl=en) | 2027-01-02 |
| Gmail | [Organize your emails into categories](https://support.google.com/mail/answer/3094499?hl=en) | 2027-01-02 |
| Gmail | [Importance markers](https://support.google.com/mail/answer/186543?hl=en) | 2027-01-02 |
| Gmail | [Snooze emails until later](https://support.google.com/mail/answer/7622010?hl=en&co=GENIE.Platform%3DDesktop) | 2027-01-02 |
| Shortwave | [Customize your Shortwave](https://shortwave.com/docs/guides/customize-your-shortwave-settings) | 2027-01-02 |
| Linear | [Inbox](https://linear.app/docs/inbox) | 2027-01-02 |
| Linear | [Triage](https://linear.app/docs/triage) | 2027-01-02 |
| Linear | [Priority inbox, changelog 2026-09-03](https://linear.app/changelog/2026-09-03-priority-inbox) | 2027-01-02 |
| GitHub | [Managing notifications from your inbox](https://docs.github.com/en/subscriptions-and-notifications/how-tos/viewing-and-triaging-notifications/managing-notifications-from-your-inbox) | 2027-01-02 |
| GitHub | [Inbox filters](https://docs.github.com/en/subscriptions-and-notifications/reference/inbox-filters) | 2027-01-02 |
