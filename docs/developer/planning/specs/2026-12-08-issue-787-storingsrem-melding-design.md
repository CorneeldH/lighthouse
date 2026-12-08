# Ontwerp: een rem die door een storing dicht blijft, valt op

Datum: 2026-12-08 · Issue: #787 · Bouwt voort op #786 (nog open)

## 1. Intent

Op 2026-12-08 stond de usage-rem van de dispatcher twee uur dicht, omdat de usage-meting faalde
(#782). Dat de rem dichtgaat zonder geldige meting is juist. Maar niemand kreeg een signaal: je zag het
pas toen er niets meer startte.

Een rem die dicht blijft door een *storing*, en niet door een echte grens (een vol venster, te weinig
geheugen, geen vrije plek), moet een mens bereiken. Duurt de storing langer dan een drempel, dan
verschijnt er één melding. Na herstel verschijnt er één herstelmelding, en die blijft staan tot een mens
haar gezien heeft.

## 2. Besluiten van de gebruiker

Uit de brainstorm van 2026-12-08:

1. **Kanaal.** Voor nu een melding in het blok *Controller* van de pagina van `lighthouse serve`, naast
   *Failed scheduled runs* (#579). Geen melding op de host (`notify-send`, ntfy) en geen issue op de
   forge.
2. **Reikwijdte.** Elke rem die door een storing dicht staat, niet alleen de usage-rem (§5.1).
3. **Herstel.** Na herstel slaat de melding om naar "hersteld om `<tijd>`, `<duur>` dicht". Ze blijft
   staan tot een mens haar als bekeken markeert, met de CLI of met een knop. Dat is hetzelfde patroon als
   bij #579.
4. **Opslag (benadering A).** De tick legt storingsperiodes vast in `lighthouse.db`. Serve leest ze en
   past de drempel toe (§4).
5. **Stilgevallen tick.** Een open periode kan alleen worden weggeklikt als de tick zelf stilviel:
   `checked_at` is dan ouder dan een vast stilvalvenster van 15 minuten (§5.6). Markeren sluit de periode met `ended_at = checked_at`.
   Komt de storing bij een volgende tick terug, dan opent er een nieuwe periode. Zolang de tick draait,
   kun je een open periode niet wegklikken.

## 3. Doelen, niet-doelen, anti-doelen

**Doelen**

- Een storingsrem die langer dan de drempel dicht staat, verschijnt op de pagina met rem, reden en
  sinds wanneer.
- Per storingsperiode precies één melding: een volgende tick maakt geen tweede.
- Na herstel toont dezelfde melding het einde en de duur, tot een mens haar markeert.
- De drempel is in te stellen in `host.toml` en heeft een standaardwaarde.
- Markeren kan met de CLI en met een knop; beide lopen door dezelfde Go-functie.
- `docs/tick.md` beschrijft het gedrag.

**Niet-doelen**

- Geen melding op de host of via een externe dienst. Dat kan later een kanaal naast de pagina worden.
- Echte grenzen (`usage: session …`, `memory: MemAvailable … < …`, `slots:`, `software:`) geven geen
  melding: daar werkt de rem zoals bedoeld.
- Een tick die rood eindigt omdat de rem niet kan meten (`tick: the brake cannot check: …`, met een
  onleesbare meter-config, markermap of database) valt buiten deze melding. Een tick die niet draait
  (timer uit) ook.
- `lighthouse run` legt niets vast, ook al leest het dezelfde feiten (`readHostFacts`).
- Geen sectie in het procesverslag (`lighthouse report`).
- Een storing die flappert, met telkens een goede tick binnen de drempel, geeft geen melding. Elke
  periode telt los; perioden worden niet samengevoegd. *(own choice after spec review, r1-f9)*
- De reden van een mislukte usage-meting zelf vastleggen is #786. Deze spec neemt over wat daar
  beschikbaar komt (§5.2).

**Anti-doelen**

- Een melding die stil verdwijnt: door herstel, door een termijn of door een volgende storing.
- Een melding per tick: elke 3 minuten dezelfde melding is ruis, en dan kijkt niemand meer.
- Een melding bij een korte hapering: één gemiste meting onder de drempel is geen storing voor een mens.

## 4. Benaderingen

| | Hoe | Afweging |
|---|---|---|
| **A (gekozen)** | De tick legt per storing een periode vast in een tabel (begin, reden, einde). Serve past de drempel toe bij het lezen. | Herstel is zichtbaar achteraf. Eén rij per periode geeft vanzelf "precies één melding". De vorm is dezelfde voor alle storingsremmen. |
| B | Serve rekent live uit de bronnen (cache-leeftijd van de meter, meminfo, markers van de nodes). Alleen "bekeken" wordt opgeslagen. | Valt af: zonder geschiedenis kan "hersteld om 16:05" niet (besluit 3). |
| C | Vastleggen bij een `defer` in plaats van per tick. | Valt af: een defer ontstaat alleen als er werk klaarstaat. Met een lege wachtrij blijft een storing dan onzichtbaar, terwijl de rem wel dicht is. |
| D | Een JSON-bestand in de state-dir in plaats van een tabel. | Valt af: serve leest al uit `lighthouse.db`, en #579 doet het daar ook. |

## 5. Ontwerp

### 5.1 Welke storingen

Een storing is een rem die dicht staat omdat een meting ontbreekt. De tick leest dat uit `dispatch.Brake`
zoals `readHostFacts` (`internal/cli/brake.go`) hem bouwt:

| `brake` | `node` | Storing wanneer | Reden (voor nu) |
|---|---|---|---|
| `usage` | `""` | `!UsageMeasured` | de tekst van `b.UsageClosed()`, nu `usage: not measured` |
| `memory` | `""` | `MemAvailableGiB == nil` | `memory: MemAvailable not measured` |
| `markers` | node-id | `Nodes[id].Unmeasured` | `markers not readable: <fout>`, de fout die nu alleen op errOut staat (`lighthouse: markers of node …`) |

Een storing telt ongeacht of er werk klaarstaat, en ook als de dispatcher gepauzeerd is: de rem is dan
wel dicht, en na de pauze zou hij niets doorlaten. *(Keuze van de schrijver, bevestigd in de brainstorm.)*

`Brake.closed` geeft alleen de eerste dichte rem terug (usage gaat voor). De detectie hier leest elk veld
apart, zodat een geheugenstoring ook zichtbaar is terwijl usage dicht staat.

### 5.2 Reden en #786

De reden is de tekst uit de tabel hierboven. Voor usage is dat altijd `b.UsageClosed()`, nooit een eigen
tekst. Het plan van #786 maakt daar `usage: not measured (since 16:05: <fout>)` van, via
`Brake.UsageError`. Deze melding neemt die tekst dan vanzelf over. De `since` in die tekst is het begin
van de meetfout volgens de meter; dat kan afwijken van `started_at`. Tests vergelijken de reden met
`UsageClosed()` en niet met een vaste string. *(own choice after spec review, r1-f6)* De tick werkt de reden van een open periode elke tick bij, dus de laatste
bekende reden staat er. *(Keuze van de schrijver.)*

Wordt dit issue vóór #786 gebouwd, dan staat er `usage: not measured`. De vorm verandert daar niet door.

### 5.3 Opslag

Een nieuwe migratie in `internal/store/migrations/` (het volgende nummer na `0022_scheduled_seen.sql`):

```sql
CREATE TABLE brake_faults (
  id INTEGER PRIMARY KEY,
  brake TEXT NOT NULL,        -- usage | memory | markers
  node TEXT NOT NULL DEFAULT '', -- node-id bij markers, anders leeg
  reason TEXT NOT NULL,       -- laatste reden die de tick zag
  started_at TEXT NOT NULL,   -- eerste tick met de storing
  checked_at TEXT NOT NULL,   -- laatste tick die de storing nog zag
  ended_at TEXT,              -- eerste tick zonder de storing; NULL: nog open
  seen_at TEXT                -- wanneer een mens de herstelde periode markeerde
);
CREATE UNIQUE INDEX brake_faults_open ON brake_faults(brake, node) WHERE ended_at IS NULL;
```

Tijden in hetzelfde formaat als `runs.ended_at` (`stamp` in `internal/runs`), zodat een tekstvergelijking
klopt. De partiële unieke index maakt een tweede open periode voor dezelfde rem onmogelijk.

### 5.4 De tick schrijft

Direct na `readHostFacts` in `tick()` (`internal/cli/tick.go`) roept de tick één functie aan,
bijvoorbeeld `brakefaults.Record(ctx, db, faults, nodes, threshold, now)`, met de storingen van §5.1, de
node-id's uit `Brake.Nodes` en de drempel (voor het opruimen). In één transactie:

- een storing zonder open rij: nieuwe rij met `started_at = checked_at = now`;
- een storing met een open rij: `checked_at = now` en `reason` bijgewerkt;
- een open rij zonder storing van nu: `ended_at = now`;
- een open `markers`-rij van een node die niet meer in `Brake.Nodes` staat (weggehaald uit `host.toml`):
  `ended_at = seen_at = now`. Zo'n node is niet hersteld, dus er komt geen herstelmelding. *(own choice
  after spec review, r1-f8)*

Een fout bij het schrijven geeft één regel op errOut en maakt de tick rood (`errSilent`), maar houdt de
rest van de tick niet tegen, zoals de stappen in `runTickTail`. *(Keuze van de schrijver.)* `lighthouse
run` roept `Record` niet aan.

**Opruimen.** Dezelfde aanroep verwijdert herstelde rijen met `ended_at` ouder dan 30 dagen die óf
gemarkeerd zijn, óf korter duurden dan de drempel. Zo groeit de tabel niet onbeperkt bij een
haperende meting. Een herstelde maar ongemarkeerde periode boven de drempel blijft staan (anti-doel:
niet stil verdwijnen). *(Keuze van de schrijver.)*

### 5.5 De drempel

`host.toml`, `[dispatch] fault_alert_after`, een duur zoals `max_wait`, standaard `"30m"`. De sleutel
wordt geparsed zoals `max_runtime` en `max_wait` (`setDuration` in `internal/hostconfig/hostconfig.go`).
Nul of negatief stopt tick met een fout die `dispatch.fault_alert_after` noemt.

Serve leest de drempel bij het opstarten, zoals de rest van `[dispatch]`. Na een wijziging moet serve
dus herstarten. `lighthouse brake faults` leest hem bij elke aanroep. *(Keuze van de schrijver, na de
bouwerscheck.)*

Let op: een oudere binary kent de sleutel niet en stopt elke tick op `dispatch.fault_alert_after:
unknown key`. De docs waarschuwen daarvoor, zoals bij `transcript_url`.

### 5.6 De kern: één Go-API

Een nieuw pakket (bijvoorbeeld `internal/brakefaults`) met naast `Record`:

- `Visible(ctx, db, threshold, names, now) ([]Fault, error)`, met `names` de map van node-id naar de
  naam in `host.toml`: de rijen die een mens moet zien:
  - open (`ended_at IS NULL`) en `now - started_at >= threshold`; of
  - hersteld, `ended_at - started_at >= threshold` en `seen_at IS NULL`.

  Per rij: `ID`, `Brake`, `Node` (de node-id), `NodeName` (uit `names`, met de id als terugval; CLI en
  pagina tonen deze), `Reason`,
  `StartedAt`, `CheckedAt`, `EndedAt` (leeg als open). Open rijen eerst, daarna de nieuwste
  `ended_at`. Een lege lijst is een lege slice, nooit `nil` in JSON.
  Een rij krijgt ook `Stale`: open, met `now - checked_at >= 15m`. De tick viel dan stil. Het
  stilvalvenster is een vaste constante, los van `fault_alert_after`. Met een korte drempel zou een
  gezonde tick anders tussen twee timer-beurten `Stale` lijken, en dan kun je een lopende storing
  wegklikken. 15 minuten is vijf beurten van de systemd-timer (3 min) en drie van het cron-voorbeeld
  (5 min). *(own choice after spec review, r1-f1)*
- `MarkSeen(ctx, db, id, now) error`: zet `seen_at` op `now`.
  - Een herstelde rij krijgt alleen `seen_at`.
  - Een open rij met `Stale` krijgt ook `ended_at = checked_at` (besluit 5). Dat gebeurt in één
    statement met de voorwaarde in de `WHERE`, zodat een tick die net tussendoor schrijft geen periode
    sluit die weer actueel is.
  - Een open rij die niet `Stale` is, is een fout (`ErrStillOpen`). Een onbekend id of een rij die al
    gemarkeerd is, is ook een fout (`ErrUnknown`). Zo valt een herstelmelding nooit stil weg terwijl de
    tick nog draait.

De zichtbaarheid past de drempel toe bij het lezen. Een gewijzigde drempel geldt voor bestaande rijen
zodra de lezer hem opnieuw leest (§5.5). Alleen het opruimen in `Record` (§5.4) gebruikt de drempel bij
het schrijven. *(own choice after spec review, r1-f4)*

### 5.7 CLI

Een nieuwe commandogroep `lighthouse brake` (vaste teksten in het Engels, `code_language = en`):

Beide commando's hebben `--db <pad>`, met dezelfde standaard als `tick` en `serve` (`store.DefaultPath`).
*(own choice after spec review, r1-f2)*

- `lighthouse brake faults [--db <pad>] [--json]`: de lijst van `Visible`, met de drempel uit `host.toml`. Eén regel
  per storing:
  - open: `<id> <brake>[ <node-naam>]: closed since <started_at>, last checked <checked_at>: <reason>`
  - hersteld: `<id> <brake>[ <node-naam>]: recovered at <ended_at> after <duur>: <reason>`

  Een lege lijst geeft `no brake faults`. Exitcode 0 in beide gevallen.
- `lighthouse brake seen [--db <pad>] <id>`: markeert. Een open periode van een draaiende tick of een onbekende
  periode geeft een fout op stderr met exitcode 1, en er wordt niets geschreven. Een open regel met
  `Stale` krijgt in `faults` het achtervoegsel `; tick stalled`.

### 5.8 API en pagina

- `GET /api/brake/faults` (operation `get-brake-faults`): `Visible` met de drempel uit de
  `[dispatch]` die serve al laadt (`internal/cli/serve.go`). Host-breed, niet gefilterd op `slugs`.
- `POST /api/brake/seen` (operation `post-brake-seen`), body `{"id": <n>}`: roept `MarkSeen` aan.
  Dezelfde weringen als `post-scheduled-seen`: alleen `application/json` (415), `Origin` gelijk aan
  `Host` (403) en de bestaande host-allowlist. Een open periode die niet `Stale` is, of een onbekende,
  geeft 422. Het antwoord is de nieuwe lijst van `Visible`.
- In `server.Deps` twee functievelden naast `ScheduledFailures`/`MarkScheduledSeen`; `nil` laat de
  endpoints weg.
- Op de pagina een lijst *Brake faults* in `ControllerSection`, gebouwd zoals `ScheduledFailures.tsx`.
  Hij staat bovenaan in het blok: een stilstaande dispatcher gaat voor een mislukte geplande run.
  - Open: een rode rij met `<brake>[ on <node>] closed since <tijd> (<duur>)`, de reden en `last checked
    <tijd>`. Geen knop, behalve als de rij `Stale` is: dan staat er `tick stalled` en de knop
    *Mark seen*.
  - Hersteld: een rustiger rij met `<brake> recovered at <tijd> after <duur>`, de reden en een knop
    *Mark seen*.

  Bij een lege lijst rendert het blok niets. De UI-tekst is Engels, zoals de rest van de pagina.
  `last checked` maakt zichtbaar dat de tick zelf stilviel: een open periode met een oude `checked_at`.
- De OpenAPI-snapshot (`web/openapi.json`) en de gegenereerde client worden bijgewerkt.

### 5.9 Documentatie

- `docs/tick.md`: een alinea bij de rem met:
  - welke storingen een melding geven;
  - de drempel, en dat serve na een wijziging moet herstarten;
  - het verschil tussen open en hersteld;
  - dat alleen markeren een melding weghaalt, met het commando en de knop;
  - dat je een open periode alleen kunt markeren als de tick stilviel.

  In het `[dispatch]`-blok komt de sleutel `fault_alert_after`, met de waarschuwing voor een oudere
  binary.
- `docs/architecture/dispatcher.md`: het nieuwe pakket in `packages:` en in de gegenereerde tabel
  (`lighthouse architecture`). Anders faalt de architectuurcheck. *(own choice after spec review, r1-f7)*
- `docs/architecture/server.md`: *Writing* noemt het nieuwe schrijfpad naar `lighthouse.db`.
- Een fragment in `changelog.d/`.

## 6. Acceptatie

- AC1 (kanaal en reikwijdte gekozen, en in het issue): §2. Na goedkeuring van deze spec gaat er een
  comment op #787 met de besluiten.
- AC2 (één melding na de drempel, met reden en sinds wanneer; geen herhaling): tests op `Record` (drie
  ticks met dezelfde storing geven één rij) en op `Visible` (onder de drempel leeg, erboven één rij met
  `started_at` en de reden). Een handlertest op `GET /api/brake/faults`.
- AC3 (één herstelmelding): een test waarin een storing verdwijnt. Dezelfde rij krijgt `ended_at`, blijft
  zichtbaar en verdwijnt pas na `MarkSeen`. Een korte storing onder de drempel geeft geen herstelmelding.
- AC4 (drempel in `host.toml` met standaard): een `hostconfig`-test op de standaard, op een eigen waarde
  en op een ongeldige waarde.
- Besluit 5: tests op `MarkSeen` voor een open rij die niet `Stale` is (fout, niets geschreven) en
  voor een `Stale` open rij (gesloten met `ended_at = checked_at`, daarna een nieuwe periode bij een
  terugkerende storing).
- Daarnaast een test per storing uit §5.1 (`usage`, `memory`, `markers` per node). Daarbij een test dat
  een geheugenstoring vastligt terwijl usage ook dicht staat. Verder elk een test op de POST-weringen en
  de exitcodes van `lighthouse brake`.
- De pagina: een vitest op de component met een open rij zonder knop, een `Stale` open rij met
  `tick stalled` en knop, een herstelde rij met knop, en een lege lijst die niets rendert. *(own choice
  after spec review, r1-f10)*

## 7. Aan de bouwer

- De naam en plek van het pakket, en de vorm van `Fault`.
- Hoe de reden van een onleesbare node van `readHostFacts` naar `Record` komt (nu staat ze alleen op
  errOut).
- De Cobra-opbouw van `lighthouse brake`.
- De opmaak van de lijst binnen de stijl van `ScheduledFailures.tsx`, en hoe de duur wordt getoond.
- De volgorde van werken ten opzichte van #786. Raken beide `brake.go`, dan gaat het issue dat het
  laatst merget mee met `main`.
