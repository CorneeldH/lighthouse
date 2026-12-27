# Machine-sync

Een werkmachine stuurt het logboek van de log-stand en de telemetrie van haar sessies naar de hub,
zodat de UI daar ziet wat op elke machine gebeurde en niet alleen op de eigen
([#870](https://github.com/CorneeldH/lighthouse/issues/870)). Termen als *stand*, *run* en
*werkplek*: [woordenlijst](woordenlijst.md). De instelling staat in [install.md](install.md#send-to-a-hub);
het gebied: [architectuur van server](architecture/server.md).

## Twee routes, één verzendcommando

- Telemetrie: *bron → `telemetry collect` → lokale `lighthouse.db` → `lighthouse hub send` → hub*. Ook
  OTel-records gaan zo: de OTel-collector exporteert naar bestanden voor `collect`, nooit naar de hub
  ([#821](https://github.com/CorneeldH/lighthouse/issues/821)).
- Logboek: *hook → logboekbestand van `internal/levellog` → `lighthouse hub send` → hub*.

`telemetry collect` sluit af met dezelfde verzending als `lighthouse hub send`, onder een totale
deadline van 30 seconden. Een mislukte verzending is één regel in de uitvoer van `collect`, geen rode
exitcode en geen opgehouden hook; de cursor blijft staan en de volgende keer gaat alles mee. Zonder
`[hub] url` doet geen van beide iets, en `hub send` zegt dat in één regel. Er verzendt één proces
tegelijk (`hub/send.lock` in de state-map); een tweede slaat over.

## Wat meegaat

- De tabellen `sessions`, `setups`, `usage`, `trajectory_events`, `findings`, `review_runs` en
  `trajectories`. Rijen met een `run_id` gaan niet mee: runs horen bij de hub.
- Rijen reizen met natuurlijke sleutels, nooit met lokale ids, in volgnummervolgorde. De hub slaat de
  `source_id` van een werkmachine op als `<machine>:<source_id>`, zodat machines elkaar niet botsen.
  Een absoluut planpad in de `source_id` van een ledger-finding gaat mee als de eerste 12
  hex-tekens van zijn sha256: hetzelfde vanuit elke map waarin `collect` of `hub send` draait.
- Een sessie of review-run waar een record naar wijst, gaat als ouder mee vóór dat record, in zijn
  huidige staat met zijn eigen volgnummer. Op de hub overschrijft een rij, ook als ouder, alleen een
  rij van dezelfde machine met een lager volgnummer; een oude ouder uit de quarantaine verdringt dus
  geen nieuwere staat.
- Een logregel heet `(bestandssleutel, byte-offset)`. De bestandssleutel noemt één generatie van het
  logboek: de sleutel van het bestand plus de hash van zijn eerste volledige regel
  (`levellog.Head`). Een logboek dat verwijderd of geleegd wordt en opnieuw groeit, begint met een
  andere regel, krijgt een nieuwe sleutel en een eigen cursor vanaf 0; zo overschrijft het geen
  offset die de hub al heeft en slaat het geen regels over.
- Paden gaan relatief aan hun wortel of leeg mee; de home-map in een logregel wordt `~`.
  `sessions.transcript_path` gaat niet mee.
- Van een traject gaan alleen `plan_tasks`, `plan_path`, `route` en `area` mee; `assignment` en
  `experiment_id` zet de hub zelf.

## Tabellen (migratie 0027)

`0029_hub_sync.sql` geeft elke meegestuurde tabel een kolom `sync_seq` uit één teller
(`sync_counter`), gezet door triggers bij elke insert en update. Bestaande rijen krijgen in dezelfde
migratie een volgnummer, dus de eerste verzending draagt de hele geschiedenis. Een delete van een
finding of review-run laat een grafsteen achter in `sync_tombstones`. Aan de kant van de hub:
`hub_machines` (naam en laatst gestuurd), `hub_origin` (machine en volgnummer van de zender per
ontvangen rij), `hub_traj_attr` (herkomst van de vier trajectattributen) en `hub_levellog` (de
doorgestuurde logregels, per machine, bestandssleutel en byte-offset).

## Protocol

Elk verzoek draagt een protocolversie en de lighthouse-versie van de zender; elk antwoord draagt die
van de hub (`internal/hubsync/proto.go`). Een verzoek is hoogstens 1 MiB. De protocolversie gaat
omhoog bij elke wijziging aan de vorm van een record, `TestShapeHashPinsProtocolVersion`. Versie 2
(#826) voegt `usage.chain_part` toe: een hub en een machine met verschillende versies weigeren
elkaar met 409 tot beide zijn bijgewerkt.

| Antwoord | Betekenis | Cursor |
|---|---|---|
| 2xx | bevestigd | schuift op |
| 400 | de genoemde records zijn geweigerd; de rest is aangenomen | schuift op, geweigerde records naar quarantaine |
| 401, 403 | geen of onbekend token, of een `machine` die niet bij het token hoort | blijft; `hub send` en `lighthouse level` melden de weigering |
| 409 | de hub kent deze protocolversie niet | blijft; gemeld als weigering |
| 413 | verzoek te groot | de batch wordt gehalveerd; één te groot record gaat naar quarantaine |
| anders, of netwerkfout | hub uit of onbereikbaar | blijft; de volgende keer gaat alles mee |

Een record in quarantaine (`hub/quarantine.json` in de state-map) is overgeslagen, geteld en gemeld,
en bewaart de lighthouse-versie van de hub bij de weigering. Het gaat opnieuw mee bij de eerste
verzending waarin de hub een andere lighthouse-versie meldt.

## Andere naam of andere hub

De state van de zender (`hub/` in de state-map: cursors, quarantaine, weigering) hangt niet aan de
URL van de hub of aan de naam van de machine. Een cursor zegt alleen tot waar de huidige database
en het huidige logboek bevestigd zijn.

- **Een nieuwe hub** (`[hub] url` naar een andere machine) krijgt alleen wat na de cursors veranderde;
  de geschiedenis ontbreekt daar. Wie alles naar de nieuwe hub wil, verwijdert de map `hub/` in de
  state-map vóór de eerste verzending: dan gaat de hele geschiedenis opnieuw mee. Eén
  `lighthouse hub send` met de cursors op 0 stuurt in batches van hoogstens 1 MiB.
- **Een andere naam** (`[hub] machine`) vraagt eerst een `[hub.machines.<nieuwe naam>]` op de hub.
  De hub slaat rijen op onder `<machine>:<source_id>` en logregels per machine, dus de oude rijen
  blijven onder de oude naam staan en nieuwe rijen komen onder de nieuwe. Met de cursors laten staan
  gaat alleen het nieuwe mee: elke rij staat één keer op de hub, de geschiedenis onder de oude naam.
  Met `hub/` verwijderd gaat alles opnieuw mee onder de nieuwe naam, en telt de hub de geschiedenis
  dubbel zolang de rijen van de oude naam er staan; lighthouse heeft geen commando om die te wissen.
  Hernoem dus liever niet, of laat de cursors staan.

## Op de hub

`POST /api/hub/ingest` bestaat alleen als `host.toml` een tabel `[hub.machines.<naam>]` heeft. De hub
leest elk tokenbestand bij elk verzoek en vergelijkt in constante tijd. Een token dat in de bestanden
van twee machines staat, weigert hij met 500. Bij een 500 zegt het antwoord alleen wat er misging
(`ingest failed`); de oorzaak schrijft de hub naar de stderr van `lighthouse serve`. De route vraagt een token
terwijl de UI zonder authenticatie blijft: een richtingsbesluit over *Bewust niet* N2, door de
gebruiker goedgekeurd met de spec van #870, zie [server](developer/areas/server.md).
Ingest en `GET /api/hub/level?repo=` staan in de API; de eerste staat op de uitzonderingenlijst van
`TestAPIParity` (*machine-tot-machine*), de tweede is `lighthouse level`.

## Tonen

- Elk telemetry-antwoord van de API en de CLI krijgt een blok `machines`: per machine de naam en
  wanneer die laatst met succes stuurde.
- `lighthouse level` op de hub telt het eigen logboek plus de doorgestuurde regels per machine:

  ```text
  pr-create-gate  would have reported 7× since 2026-12-01
    hub 2 · laptop 5 (last sent 2026-12-18 09:12)
  ```

  Zonder rijen van andere machines blijft de uitvoer zoals voorheen. Op een werkmachine meldt
  `level` een weigering van de hub (`hub weigert: <status> <detail>`).
- `lighthouse steer` en het tabblad *Steer* (`GET /api/steer`) tonen per component de stand, het
  logboek per machine en de zin uit `[prevents]`. Op een hub komen de regels uit
  `hubsync.LevelEntries` (de nieuwste per component over alle machines, `internal/hubsync/level_entries.go`),
  anders uit het eigen logboek; `check-instructions` toetst dat elke `[prevents]`-zin in
  [levels.md](levels.md) staat.
- `GET /api/hub/level` telt de eigen regels van een repo alleen als de hub de wortel van die repo
  kent (een repo van `[dispatch]`, of de repo van de huidige map). Zonder wortel meldt het geen eigen
  tellingen, alleen wat de machines stuurden.
