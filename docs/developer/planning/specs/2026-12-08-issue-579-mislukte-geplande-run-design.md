# Ontwerp: een mislukte geplande run valt op

Datum: 2026-12-08 · Issue: #579 · Milestone: *Controller: na een teruggave zelf verder* (#23)

## 1. Intent

Een geplande run die mislukt, sluit als rij `failed` in `lighthouse.db`, en de tick eindigt met
exitcode 0. Wie de run-rijen niet leest, mist het. Bij een job die eens per kwartaal draait, blijft
een mislukking zo een kwartaal onopgemerkt, en de volgende poging ook.

De exitcode blijft wat hij is: hij zegt of de scheduler zelf werkte. Wat ontbreekt, is een plek waar
een mislukte run opvalt en blijft staan tot een mens hem gezien heeft.

## 2. Besluiten van de gebruiker

Uit de comment op #579 (2026-12-08) en de brainstorm:

1. **Waar.** Een melding in het blok *Controller* van de pagina van `lighthouse serve`, naast
   *Workspaces to clean up*. Daarnaast een sectie in het procesverslag (`lighthouse report`).
2. **Wanneer weg.** Alleen als een mens de melding expliciet als bekeken markeert. Een latere
   geslaagde run laat haar staan.
3. **Wat.** Per job de laatste mislukking met slot en reden, plus het aantal mislukkingen sinds de
   laatste keer bekeken.
4. **CLI eerst.** Voor alles van lighthouse is er een CLI; de UI draait daarop. Er is dus een
   commando om te markeren, en de knop op de pagina doet hetzelfde.
5. **Opslag.** Een tabel met per repo en job tot waar bekeken is (optie 1 hieronder).

## 3. Doelen, niet-doelen, anti-doelen

**Doelen**

- Elke `failed` geplande run van elke job (`reflect`, `map-planned`, `map-refresh`,
  `architecture-scan` en elke latere) valt op zonder dat iemand `lighthouse.db` leest.
- De melding toont job, slot en reden, en hoeveel mislukkingen sinds de laatste markering.
- Markeren kan met de CLI en met een knop op de pagina; beide lopen door dezelfde Go-functie.
- Het procesverslag noemt de mislukte geplande runs van de periode.
- `docs/tick.md` beschrijft het gedrag.

**Niet-doelen**

- De exitcode van de tick verandert niet (`docs/tick.md`, *Exitcodes*).
- Geen waarschuwing bij sessiestart (een hook naar het patroon van `level-check`).
- Geen issue of comment op de forge per mislukte run.
- Een gewone `retry` is geen mislukking voor de melding: de volgende tick probeert het slot
  opnieuw, en pas de tweede poging die mislukt, sluit als `failed` (`docs/tick.md`, geplande runs).
  Een *achtergelaten* `retry` telt wel (§5.2).
- Een poort die faalt (`…: gate: <fout>`) valt buiten deze melding: die maakt de tick al rood.

**Anti-doelen**

- Een melding die stil verdwijnt: door een geslaagde run, door een termijn, of doordat een tweede
  mislukking tussen tonen en klikken mee wordt weggemarkeerd.
- Een sluitpad van een geplande run dat de melding mist. Daarom leest de melding de `runs`-rijen zelf
  en schrijft de tick niets extra's (optie 1).
- Een schrijfpad in de UI zonder CLI-tegenhanger.

## 4. Benaderingen

| | Opslag van "bekeken" | Afweging |
|---|---|---|
| **1 (gekozen)** | tabel `scheduled_seen(repo, schedule, seen_through, seen_at)`; de melding is een query over `runs` | De tick verandert niet; elk sluitpad dat `failed` schrijft, telt vanzelf mee, ook een dat nu over het hoofd gezien wordt. "Bekeken" geldt per job tot een tijdstip, niet per run; dat past bij besluit 3. |
| 2 | kolom `seen_at` op elke `runs`-rij | Werkt per run, maar raakt de drukste tabel en laat geen spoor van de markering zelf. |
| 3 | aparte meldingentabel die de tick schrijft bij elke mislukking | Valt af: dubbele staat, en elk sluitpad moet eraan denken. Er zijn er minstens twee (`endScheduled` en de meting binnen het proces); een vergeten pad is precies de stille mislukking die dit issue wegneemt. |

## 5. Ontwerp

**Job is de schemanaam.** Overal waar deze spec "job" zegt, gaat het om de `name` van het
`[[schedule]]`-blok: dat is wat `runs.schedule` en `trigger_key` dragen. Twee schema's met hetzelfde
`job`-type zijn twee aparte meldingen. *(Keuze van de schrijver.)*

### 5.1 Opslag

Migratie `0022_scheduled_seen.sql`:

```sql
CREATE TABLE scheduled_seen (
  repo TEXT NOT NULL,
  schedule TEXT NOT NULL,
  seen_through TEXT NOT NULL, -- ended_at van de laatste mislukking die gemarkeerd is
  seen_at TEXT NOT NULL,      -- wanneer de mens markeerde
  PRIMARY KEY (repo, schedule)
);
```

Tijden in hetzelfde formaat als `runs.ended_at` (`stamp` in `internal/runs`), zodat een
tekstvergelijking klopt.

### 5.2 De kern: één Go-API in `internal/runs`

Een nieuw bestand naast `slots.go`, met twee functies. CLI en server roepen alleen deze aan.

- `Unseen(ctx, db, repos []string) ([]Failure, error)`: per (repo, schedule) met minstens één
  mislukking (een `failed` geplande run, of een achtergelaten `retry`, hieronder) waarvan `ended_at > seen_through` (of zonder rij in `scheduled_seen`):
  - `Repo`, `Schedule`;
  - de laatste mislukking: `Slot` (uit `trigger_key` `scheduled:<schedule>:<slot>`), `Reason`,
    `EndedAt`, `RunID`;
  - `Count`: het aantal zulke runs;
  - `SeenAt`: de vorige markering, leeg als er nog geen was.

  `repos` is een lijst: `nil` geeft alle repo's in de database, een lege niet-`nil` slice geen enkele
  *(own choice after spec review, B-f1)*. Een aanroeper die een bediende lijst heeft (de server)
  geeft dus nooit `nil` door. Volgorde: `EndedAt` van de laatste
  mislukking, nieuwste eerst.

  **Een achtergelaten `retry` telt als mislukking.** De planner draait bij meer open slots alleen het
  laatste (`docs/tick.md`, de planner, regel 1). Een slot met alleen een `retry`-rij krijgt dan nooit
  een tweede poging en nooit `failed`. Zo'n `retry` telt mee als mislukking zodra het slot
  geen tweede poging en geen open run meer kan krijgen: het slot zelf staat in `schedule_slots` als
  `skipped` (de poort van de retry-tick zei overslaan), of hetzelfde schema heeft in een later slot een
  run of een `skipped` rij in `schedule_slots` (`internal/runs/slots.go`, `SkipSlot`). Elke job heeft
  een overslaan-uitkomst, dus een kwartaaljob met alleen een `retry` en een volgend slot dat
  overgeslagen wordt, moet óók opvallen *(A-f1)*. Een schema dat niet meer in `lighthouse.toml`
  staat telt gewoon mee: de melding leest `runs`, niet de configuratie. De reden krijgt het voorvoegsel
  `slot abandoned after retry: ` (Engels, zoals de overige redenen in `internal/dispatch`; zie §5.3).
  *(Keuze van de schrijver: het anti-doel "geen stille mislukking" beslist het.)*
- `MarkSeen(ctx, db, repo, schedule string, through, now time.Time) error`: zet `seen_through` op
  `through` en `seen_at` op `now`. `seen_through` gaat nooit terug: een `through` vóór de bestaande
  waarde laat de rij staan en is geen fout. Eerst de geldigheid: een `through` die niet de `ended_at`
  is van een mislukking van dit schema (een `failed` run of een achtergelaten `retry`), is een fout,
  ook als hij ouder is dan de bestaande waarde: zo markeert niemand een mislukking die nog niet
  gebeurde. Pas daarna de monotoniciteit *(own choice after spec review, B-f5)*. De update is één
  statement (`INSERT … ON CONFLICT DO UPDATE … WHERE excluded.seen_through > scheduled_seen.seen_through`,
  de validatie in dezelfde transactie), zodat CLI en pagina tegelijk markeren zonder dat de waarde
  teruggaat *(A-f5)*. *(Keuze van de schrijver.)*

**Geen stille dubbele markering.** Een markering gaat tot de mislukking die getoond werd
(`through` = `EndedAt` van de getoonde laatste mislukking), niet tot "nu". Mislukt de job opnieuw
tussen tonen en klikken, dan blijft die nieuwe mislukking staan.

### 5.3 CLI

Een nieuwe commandogroep `lighthouse scheduled`:

- `lighthouse scheduled failures [--repo <owner/name>] [--json]`: de lijst van `Unseen`. Alle
  vaste teksten zijn Engels (`code_language = en` voor `internal/**`; ook het voorvoegsel in §5.2)
  *(own choice after spec review, A-f3)*. Zonder
  `--repo` binnen een repo met `lighthouse.toml`: die repo (`forge.repo`); buiten een repo: alle
  repo's. Tekstvorm, één regel per job:
  `<repo> <job>: <n> failed since <seen_at|start>; last slot <slot>: <reason>; through <ended_at>`
  (de `through` is de waarde voor `seen --through`).
  Lege lijst: `no unseen failed scheduled runs`. Exitcode 0 in beide gevallen.
- `lighthouse scheduled seen <job> [--repo <owner/name>] [--through <ended_at>]`: markeert. Zonder
  `--through` markeert het tot de laatste mislukking die `Unseen` op dat moment geeft, en drukt die
  af (`marked through <slot> (<ended_at>)`). Een mislukking die tussen `failures` en `seen` binnenkwam,
  wordt dan mee gemarkeerd; dat is voor de CLI aanvaard, wie dat niet wil geeft `--through` mee
  *(A-f6)*. Een job zonder onbekeken mislukking: melding op stderr,
  exitcode 0, niets geschreven. Een ongeldige `--through`: exitcode 1.

### 5.4 API en pagina

- `GET /api/scheduled/failures` (operation `get-scheduled-failures`): `Unseen` over de `slugs` die
  `serve` ook aan `/api/runs` geeft, zodat de pagina dezelfde repo's toont. Zijn die `slugs` `nil` (serve zonder `[dispatch]`-repo's en
  zonder `--repo`, `internal/cli/serve.go:120-123`), dan geeft de handler `[]` en niet alle repo's uit
  de database *(B-f1/A-f2)*; een lege lijst is `[]`,
  nooit `null`. *(Keuze van de schrijver.)*
- `POST /api/scheduled/seen` (operation `post-scheduled-seen`), body
  `{"repo": "...", "schedule": "...", "through": "<ended_at>"}`: roept `MarkSeen` aan. Dezelfde
  weringen als `post-milestone-ranks`: alleen `application/json` (415) en `Origin` gelijk aan `Host`
  (403), plus de bestaande host-allowlist. Een ongeldige `through` geeft 422, en een `repo` buiten de `slugs` van `serve` ook (geen mutatie)
  *(B-f2)*. Antwoord: de nieuwe lijst van `Unseen` over diezelfde `slugs`, zodat de pagina
  niet hoeft te wachten.
- Op de pagina een lijst *Failed scheduled runs* in `ControllerSection`, gebouwd zoals
  `CleanupList` (query-hook in `web/src/lib/queries.ts`, aanroep in `web/src/lib/api.ts`). Per job een
  rij met repo, job, slot, reden, "n× since <seen_at>" en een knop *Mark seen*. De lijst rendert niets
  bij een lege, geslaagde response; dat wijkt af van `CleanupList`
  (`web/src/components/CleanupList.tsx:20-31`, toont dan *No workspaces to clean up*) *(B-f4)*. De UI-tekst is Engels, zoals de rest van de pagina.

### 5.5 Procesverslag

`lighthouse report` krijgt een sectie *Mislukte geplande runs* (en de Engelse tegenhanger in
`reportText`): elke mislukking (zoals in §5.2) van `forge.repo` met `ended_at` in de periode, met job,
slot en reden. Los van "bekeken": het verslag is een terugblik, geen meldingenbak.

De bron is `lighthouse.db` op `store.DefaultPath`, injecteerbaar via `reportEnv` zodat een test een
fixture-database kan aanwijzen (`internal/cli/report.go:21-28`). De grenzen van de periode (lokale
datums, `report.NewPeriod`) worden naar UTC-stempels omgezet vóór de vergelijking met `ended_at`
*(A-f4)*. Het verslag opent de database alleen als het bestand
bestaat, en schrijft er nooit in en migreert haar niet. Ontbreekt het bestand (een andere machine),
dan zegt de sectie dat in één regel; een database die niet te lezen is, geeft een regel met de fout.
Een lege periode: één regel *geen*.

### 5.6 Documentatie

- `docs/tick.md`: een alinea bij de geplande runs: waar een `failed` run opvalt, wat de telling
  betekent, en dat alleen markeren hem weghaalt (met beide commando's en de knop).
- `docs/report.md`: de nieuwe sectie.
- `docs/architecture/server.md`: *Writing* noemt het tweede schrijfpad (naar `lighthouse.db`, niet
  naar de forge), en de invariant van de weringen.
- Een fragment in `changelog.d/`.

## 6. Acceptatie

- AC1 (keuze met reden): deze spec, §2 en §4.
- AC2: een `failed` geplande run van elke job staat in `lighthouse scheduled failures` en op de
  pagina, met job, slot en reden. Bewijs: een test op `Unseen` met runs van twee jobs en twee repo's,
  en een handlertest op `GET /api/scheduled/failures`.
- AC3: na een `done` run in een later slot staat de mislukking er nog, met de juiste telling. Bewijs:
  een test op `Unseen` met `failed` gevolgd door `done`. Ook: een mislukking na de getoonde
  `through` blijft staan na `MarkSeen`, en een achtergelaten `retry` staat in de lijst.
  Een achtergelaten `retry` telt ook als het slot zelf of een later slot `skipped` is (test per geval).
- AC4: `docs/tick.md` beschrijft het gedrag.
- AC5: het procesverslag toont de mislukkingen van de periode los van "bekeken"; een ontbrekend of
  onleesbaar databasebestand en een lege periode geven elk hun regel (§5.5). Bewijs: een test op de
  rapportsectie met een fixture-database *(B-f3)*.
- AC6: de POST-weringen (415, 403, 422 voor een ongeldige `through` en voor een `repo` buiten de
  `slugs`), de exitcodes van `lighthouse scheduled`, en `MarkSeen` (geldigheid vóór monotoniciteit,
  nooit terug) hebben elk een test *(A-f7)*.

## 7. Aan de bouwer

- De precieze naam en plek van het nieuwe bestand in `internal/runs` en de vorm van `Failure`.
- De Cobra-opbouw van `lighthouse scheduled` en de afleiding van de repo uit `lighthouse.toml`.
- De opmaak van de lijst op de pagina binnen de stijl van `CleanupList`.
- Of het verslag `store.Open` met een alleen-lezen-DSN gebruikt of een eigen open.
- De updates van de OpenAPI-snapshot en van de architectuurdocs (`lighthouse architecture`).
