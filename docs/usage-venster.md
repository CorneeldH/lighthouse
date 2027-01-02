# Claude-gebruiksvenster

`lighthouse usage` meet hoeveel van het Claude-sessievenster en het weekvenster al verbruikt is.
De meting staat in een cachebestand en, op of boven een drempel, in een alarmbestand dat de shell-guard
leest.

## Commando's

- `lighthouse usage refresh [--force]`: meet nu. Zonder `--force` blijft een cache die jonger is
  dan `cache_ttl_seconds` staan en start `claude` niet.
- `lighthouse usage tick`: ruimt een verlopen alarm op en ververst alleen als er een
  `claude`-proces draait (`pgrep -x claude`). Bedoeld voor een timer. Alleen exitcode 1 van `pgrep` betekent "geen proces"; ontbreekt `pgrep`
  of eindigt het met 2 of 3, dan ververst `tick` toch.

- `lighthouse usage report`: print het rapport van `GET /api/usage` als JSON (zie [Rapport](#rapport)).
  Het meet Claude niet en schrijft niets.

`refresh` en `tick` eindigen altijd met exitcode 0. Bij succes staat er één regel op stdout:
`usage: refreshed`, `fresh`, `busy` of `idle`. `busy` betekent dat een andere verversing de lock
houdt; deze aanroep meet dan niet. Bij een fout staat er één regel
`usage: failed: <fout>` op stderr en blijft de oude cache staan. Een kapotte `host.toml` geeft
`usage: config: <fout>` op stderr; de meting gaat door met de standaardwaarden.
Een sleutel met het verkeerde type (`halt_pct_session = "85"`) telt als een TOML-fout: alle
standaardwaarden plus dezelfde `usage: config:`-regel.

## Paden

Alles staat in `${XDG_CACHE_HOME:-$HOME/.cache}/lighthouse`. Een niet-lege `XDG_CACHE_HOME` wint,
ook een relatieve. Zonder beide eindigt het commando met `usage: failed: ...`.

| Pad | Inhoud |
|---|---|
| `usage-window.json` | de cache van de laatste meting |
| `usage-window.failure.json` | de laatste mislukte meting: `since` (eerste mislukking), `at` en `error`; een geslaagde meting wist het bestand |
| `usage-window.failed-envelope.json` | de ruwe `/usage`-uitvoer van de laatste parse-fout, bruikbaar als fixture; blijft staan |
| `usage-window.alarm` | het alarm, alleen aanwezig op of boven een drempel |
| `usage-window.lock` | lock die gelijktijdige verversingen uitsluit |
| `usage-refresh/` | werkmap van de `claude`-aanroep |

De meter schrijft het alarm ook als kopie in de map van de pauzevlag:
`${LIGHTHOUSE_CONTROLLER_STATE:-${XDG_STATE_HOME:-$HOME/.local/state}/lighthouse/controller}/usage-window.alarm`.
Hij schrijft en verwijdert die kopie samen met het alarm, en `tick` ruimt een verlopen kopie op. Een
controller-run in een container die die map wel mount en de cache van de host niet, ziet zo toch het
alarm (zie [usage-gate.md](usage-gate.md#de-standen)). Lukt het schrijven van de kopie niet, dan
faalt de verversing net als bij het alarm zelf: `usage: failed: <fout>`, en de oude cache blijft.
Zonder plek voor de pauzevlag (geen absolute `LIGHTHOUSE_CONTROLLER_STATE`, `XDG_STATE_HOME` of
`HOME`) is er geen kopie.

De meting is `claude -p /usage --output-format json`, met `usage-refresh/` als werkmap en een
timeout van 60 seconden. De kindsessie krijgt `LIGHTHOUSE_USAGE_REFRESH=1` in zijn omgeving, zodat
hooks kunnen zien dat het om een meting gaat en niet om echt werk.

## Alarmformaat

Eén regel: `<soort> <pct> <reset_local> <reset_at>`, afgesloten met een nieuwe regel.

```text
venster 99 14:30 2026-09-06T12:30:00Z
week 96 do_16:59 2026-09-10T14:59:00Z
```

- `soort` is `venster` (de sessie) of `week`. Staan beide op of boven hun drempel, dan komt alleen
  `venster`.
- Spaties in `reset_local` worden `_`. Een lege `reset_local` of `reset_at` wordt `?`.
- Het bestand verdwijnt zodra geen venster meer op of boven zijn drempel zit, of als `reset_at`
  verstreken is (dat ruimt `tick` op).

## Cacheschema

`usage-window.json` is het contract voor het lezen door andere onderdelen (#65).

```json
{
  "schema": 1,
  "generated_at": "2026-09-06T10:00:00Z",
  "session": {"pct": 99, "reset_at": "2026-09-06T12:30:00Z", "reset_local": "14:30"},
  "week": {"pct": 48, "reset_at": "2026-09-10T14:59:00Z", "reset_local": "do 16:59"}
}
```

- Tijdstempels zijn UTC in `2006-01-02T15:04:05Z`.
- `reset_local` staat in de lokale tijdzone: de sessie als `HH:MM`, de week als `<dag> HH:MM` met
  de dagen `zo ma di wo do vr za`.
- `reset_at` en `reset_local` zijn leeg (`""`) als het venster geen reset meldt.
- Een cache met onleesbare JSON, een ander schema of een kapotte `generated_at` telt als afwezig:
  de volgende verversing meet opnieuw.

## Instellingen

De tabel `[usage]` in `host.toml` (pad uit `LIGHTHOUSE_HOST_TOML`, anders
`~/.config/lighthouse/host.toml`):

```toml
[usage]
halt_pct_session = 85
halt_pct_week = 95
cache_ttl_seconds = 300
```

| Sleutel | Standaard | Geldig |
|---|---|---|
| `halt_pct_session` | 85 | 1 tot en met 100 |
| `halt_pct_week` | 95 | 1 tot en met 100 |
| `cache_ttl_seconds` | 300 | 0 of hoger |

Een waarde buiten het geldige bereik geeft voor die sleutel de standaardwaarde. Een bestand dat
niet als TOML te lezen is, geeft alle standaardwaarden.

## Codex

`lighthouse usage codex` print de Codex-vensters (sessie en week) als JSON op stdout, met exitcode 0.
Anders dan `refresh` en `tick` schrijft dit commando niets: geen alarm, geen cache en geen bestand in
`${XDG_CACHE_HOME:-$HOME/.cache}/lighthouse`.

- **Bron.** `codex app-server`, met `CODEX_HOME` op een van de homes. De binary stuurt `initialize`,
  `initialized` en `account/rateLimits/read`, en geen andere methode.
- **Homes.** Met een gezette `CODEX_HOME` alleen die home (ook zonder `HOME`); anders eerst
  `$HOME/.codex`, dan `$HOME/.codex-specreview`. De eerste home met een leesbare stand wint. Zonder
  `CODEX_HOME` en zonder `HOME` is Codex niet meetbaar.
- **Vensters.** De duur bepaalt welk venster het is (`windowDurationMins`, in het sessielog
  `window_minutes`): korter dan een dag is de sessie, zeven dagen (met 5% speling) is de week.
  Zonder duur telt de plaats, en dan zijn beide vensters nodig: `primary` is de sessie, `secondary`
  de week. Een abonnement zonder sessievenster geeft `session` `null`; dat is een geldige stand, mits
  het ene venster door zijn duur de week is. Zonder weekvenster, of met een onbekende duur, is die
  home niet leesbaar.
- **Terugval.** Falen alle homes, dan leest de binary het sessielog
  (`<home>/sessions/**/rollout-*.jsonl`). De jongste regel over alle homes wint; die stand is een
  ondergrens (`lower_bound` is `true`).
- **Verouderd.** De uitvoer van dit commando heeft geen toestandsveld; je leest de leeftijd af aan
  `age_s`. Alleen `GET /api/usage` kent de toestand `stale` (meting ouder dan 900 s, voor beide
  bronnen).
- **Uitvoer.** Een JSON-object met `source` (`app-server` of `rollout-log`), `generated_at` (UTC),
  `age_s` (leeftijd van de meting op `generated_at`), `source_file` (het pad bij `rollout-log`, anders
  `null`), `lower_bound`, `session` en `week`, elk met `pct` en `reset_at` (UTC), en `reset_credits`.
  `reset_credits` is `{"available": N, "expires": [...]}` (de vervaldata van de beschikbare credits,
  oudste eerst) bij `app-server`, en `null` bij `rollout-log` of als de app-server geen credits
  meldt. Is `rateLimitResetCredits` onleesbaar, dan blijft de stand geldig met `reset_credits`
  `null`. `lighthouse codex-usage read` print dezelfde stand, maar behandelt dat als een fout van die
  home: de volgende home, dan het sessielog.
- **Niet meetbaar.** Eén regel `not measurable: <reden>` op stderr, niets op stdout, exitcode 1.
  Nooit een stand met 0%.
- **Wachttijd.** De binary wacht per home zo lang als `[codex_usage] app_server_timeout_seconds` uit
  `lighthouse.toml` zegt (standaard 20 s; zonder leesbare config ook 20 s).

### `lighthouse codex-usage`

- `codex-usage read` print de stand als hierboven (JSON met inspringing 2, exitcode 0). Niet
  meetbaar, ook bij een configfout: `not measurable: <reden>` op stderr en exitcode 1.
- `codex-usage budget` beslist vóór een review-ronde of Codex nog past, en print één regel JSON met
  `decision` (`codex`, `fallback` of `not_measurable`), `reason`, `window`, `reset_at`,
  `session_pct`, `week_pct`, `source`, `lower_bound`, `thresholds` en als laatste sleutel
  `reset_credits` (`{"available": N, "expires": [...]}` of `null` als onbekend, nooit 0). Exitcode 6
  bij `fallback`, anders 0. Bij `fallback` met `available > 0` noemt `reason` de reset (`; reset
  available (N, first expires <tijd>)`). De beslissing verandert daar niet door: Lighthouse zet een
  reset nooit zelf in. Zonder sessievenster
  beslist de week alleen en is `session_pct` `null`. De drempels komen uit `[codex_usage] review_pct_session` (90) en `review_pct_week` (95).
  Bij een configfout staat `codex-usage: config: <fout>` op stderr en is de uitkomst `not_measurable`.
- **Hostgrens.** Een host kan de drempels voor elke repo op die host begrenzen met `[codex_usage]
  review_pct_session` en `review_pct_week` in `host.toml`. Per sleutel telt de laagste van host en
  repo: de repo kan alleen strenger zijn dan de host, nooit soepeler. Bij `fallback` sluit `reason`
  af met ` (limit from host)` of ` (limit from repo)`: de bron van de grens van het venster dat
  besliste. Een grens van 0 geeft `fallback` zodra er een geldige meting is (een mislukte of verlopen meting blijft `not_measurable`), ook `review_pct_session = 0` op een abonnement zonder sessievenster. In een devcontainer-run leest `budget` de
  hostgrens uit `<LIGHTHOUSE_STATE_DIR>/codex-usage-limits.toml`, dat de tick schrijft. Bestaat
  een hostbron maar is hij onleesbaar of ongeldig, dan is de uitkomst `fallback` met `reason`
  `host limit unreadable: <fout>` (zonder `(limit from …)`), zonder meting; kan de tick `host.toml` niet lezen, dan schrijft hij een `unreadable`-markering, zodat een containerrun `host limit unreadable` meldt terwijl de echte TOML-fout op de stderr van de tick staat; ontbreekt hij, dan telt alleen de repo. Alleen de
  tick van de controller schrijft dat bestand (en haalt het weg zodra `host.toml` geen
  `[codex_usage]` meer heeft): een run op een andere node ziet de hostgrens van de controller niet.
- Een gebruiksfout (onbekend subcommando, extra argument) is exitcode 2.

## Rapport

`lighthouse usage report` print hetzelfde rapport als `GET /api/usage` (zie [API](#api)), als JSON met
inspringing 2 op stdout: de velden `claude` en `codex`, elk met `session` en `week`, en per venster
een toestand `ok`, `stale`, `not_measurable` of `absent`. Het draait zonder `lighthouse serve`.

- **Claude.** Het commando leest de cache van `usage refresh` vers van schijf en meet Claude zelf
  niet; dat doen `refresh` en `tick`. Zonder cache staat Claude op `not_measurable`.
- **Codex.** Het commando meet Codex bij elke aanroep, via `codex app-server` zoals `usage codex`.
- **Schrijft niets.** Het commando schrijft geen lighthouse-cache, alarm of bestand. De app-server van
  Codex bewaart wel zijn eigen staat in de Codex-home, ook bij `usage codex`.
- **Exitcode.** Altijd 0: een bron die niet meetbaar is, is een toestand in het rapport en geen fout.

## API

`lighthouse serve` biedt `GET /api/usage`; `lighthouse usage report` print hetzelfde rapport op de
terminal. Het antwoord heeft de vorm
`{"claude": {"session": W, "week": W}, "codex": {"session": W, "week": W}}`, met voor elk venster `W`:
`state`, `pct`, `reset_at`, `age_s`, `lower_bound` en (alleen bij een reden) `reason`.

Alleen `codex` heeft daarnaast `reset_credits`: `{"available": N, "expires": [...]}` (UTC, oudste
eerst) of `null` als dat onbekend is (sessielog, onleesbare credits, niet meetbaar), nooit `0`.
`{"available": 0, "expires": []}` is wel een bekende stand. `claude` heeft het veld niet.

- **Toestanden.** `ok` (recente meting), `stale` (meting ouder dan 900 s; de grens is `> 900`, niet
  `>=`), `not_measurable` en `absent` (het abonnement heeft dit venster niet; alleen de Codex-sessie).
  Bij `not_measurable` en `absent` zijn `pct` en `age_s` JSON `null`, nooit 0.
- **Claude** komt uit de cache van `usage refresh`. Een cache uit de toekomst geeft `age_s` 0.
  Bij `stale` draagt `reason` de vastgelegde fout, in de vorm `since 16:05: <fout>` (met de
  weekdag als `since` op een andere dag valt). Bij `not_measurable` zonder cache staat die tekst
  tussen haakjes achter `no Claude usage cache`.
- **Codex** wordt door de server gemeten, zoals `usage codex`, en 300 s hergebruikt (een mislukte
  meting 60 s). Gelijktijdige verzoeken delen één app-server.
- **Als service.** Onder de meegeleverde unit (`ProtectHome=read-only`) werkt `codex app-server`,
  omdat de unit `ReadWritePaths=-%h/.codex -%h/.codex-specreview` heeft: de app-server bewaart zijn
  sqlite-staat in de Codex-home en start niet als die alleen-lezen is. Ontbreekt die regel, of staat
  `codex` niet in de `PATH` van de service, dan valt de server terug op het sessielog. Die stand heeft
  `lower_bound` `true` en is vaak verouderd.
