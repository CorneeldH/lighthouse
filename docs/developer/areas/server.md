# Area: server

## Crux

De waarheid snel tonen, zonder verouderde data te verbergen. `lighthouse serve` laat zien wat de
keten doet: vragen, teruggegeven issues, runs, het usage-venster en de prioritering. Een snelle
pagina is verleidelijk met een cache, maar een pagina die oude data of een fout als leeg vlak toont,
verbergt precies de vraag waar iemand op wacht. Wat de UI toont, zegt hetzelfde als het board en de
controller.

## Leidend beleid

- Een fout gaat vóór oude data, en een fout of lege lijst is nooit een leeg vlak; elk blok toont data,
  een lege-melding of een foutmelding
  ([forge-blokken cache](https://github.com/CorneeldH/lighthouse/issues/307),
  [UI voor M1](https://github.com/CorneeldH/lighthouse/pull/109)). Uitzondering voor Priorities en
  Inbox: een repo waarvan de bouw faalt houdt zijn laatste goede data, mits de pagina de fout en het
  tijdstip van die data erbij toont (`sources` met `error` en `built_at`), zodat één falende repo
  de andere niet verbergt ([#1137](https://github.com/CorneeldH/lighthouse/issues/1137)).
  `/api/questions` en `/api/returned` blijven onverkort: een mislukte bouw geeft 502, geen oude data.
- Wat niet meetbaar is, ziet er niet uit als 0%: de UI stuurt op de toestand, niet op een getal
  ([UI voor M1](https://github.com/CorneeldH/lighthouse/pull/109)).
- De UI leidt geen eigen status af die afwijkt van wat tick en triage beslissen; regel en weergave
  delen hun testgevallen
  ([statusmodel](https://github.com/CorneeldH/lighthouse/pull/441),
  [prioritering](https://github.com/CorneeldH/lighthouse/pull/405)).
- Eén bron voor de UI van een release: de binary bedt de gebouwde SPA in, en geen gebouwde bestanden
  op `main` ([SPA-skelet](https://github.com/CorneeldH/lighthouse/pull/105),
  [UI in go install](https://github.com/CorneeldH/lighthouse/issues/349)).
- De milestone-titel linkt naar de URL die de forge-lezer levert (`forge.Milestone.URL`), nooit naar een
  in de SPA gebouwde URL; bij een lege URL blijft de titel platte tekst.
- Machine-sync: een werkmachine stuurt logboek en telemetrie naar de hub met `POST /api/hub/ingest`
  (`internal/server/hub.go`, handler in `internal/hubsync`). De route staat op de uitzonderingenlijst
  van `TestAPIParity` met reden *machine-tot-machine*: de CLI-tegenhanger is de zendkant
  `lighthouse hub send`. Alleen een hub met `[hub.machines]` serveert hem. De telling per machine van
  `lighthouse level` heeft wel een eigen leesroute, `GET /api/hub/level`, die dezelfde Go-functie
  gebruikt. Ontwerp en protocol: [architectuur van server](../../architecture/server.md).

## Bewust niet

- **N1** Een tweede database of Postgres naast SQLite
  ([romp van serve](https://github.com/CorneeldH/lighthouse/pull/76),
  [M1](https://github.com/CorneeldH/lighthouse/milestone/2)).
- **N2** Authenticatie: de tailnet is de toegangsgrens, nooit `tailscale funnel`
  ([romp van serve](https://github.com/CorneeldH/lighthouse/pull/76)).
  Richtingsbesluit (#870, door de gebruiker goedgekeurd met de spec): de ingest-route
  `POST /api/hub/ingest` vraagt wel een bearer-token, omdat een werkmachine er schrijft. Dat is
  machine-tot-machine; de UI en de overige API-routes blijven zonder authenticatie, en de tailnet
  blijft hun toegangsgrens. Zonder `[hub.machines]` in `host.toml` bestaat de route niet.
- **N3** Schrijven naar de forge vanuit de UI, op de rang van een milestone na; ook die heeft een
  CLI-tegenhanger
  ([statusmodel](https://github.com/CorneeldH/lighthouse/pull/441),
  [milestoneprioriteit](https://github.com/CorneeldH/lighthouse/pull/468),
  [CLI eerst](https://github.com/CorneeldH/lighthouse/pull/772)).
  Uitzondering (#873): instellingen. Een wijziging in `lighthouse.toml` of in de stand (`level`,
  `components.*`) wordt nooit direct geschreven maar een branch en PR (`settings/serve-*`), met
  `lighthouse config set|pr|discard` als CLI-tegenhanger op dezelfde functies; alleen `host.toml`
  van deze machine wordt direct geschreven, en vanuit de UI alleen voor sleutels op de allowlist.
  Ontwerp: [architectuur van server](../../architecture/server.md), *Writing*.
- **N4** Modelsuggesties op het Priorities-tabblad zonder de richting van een repo als bron
  ([prioritering](https://github.com/CorneeldH/lighthouse/pull/405),
  [statusmodel](https://github.com/CorneeldH/lighthouse/pull/441)).
- **N5** Wat de controller beslist en doet; de server toont het alleen → dispatcher
  ([labels](../labels.md)).
