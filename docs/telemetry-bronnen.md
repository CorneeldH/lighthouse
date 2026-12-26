# Telemetriebronnen (#793)

Besluit en stand van stap 1; het architectuuroverzicht staat in [server](architecture/server.md) en [dispatcher](architecture/dispatcher.md). Termen als lane en trajectory staan in de [woordenlijst](woordenlijst.md).

Claude Code blijft bij de transcriptparser (`internal/telemetry/transcript`), die bevroren is: geen
nieuwe harness, geen nieuwe velden, bugs blijven gerepareerd. Codex en OpenCode komen van agentsview,
de transcriptbron van stap 1: `internal/agentsview` is de client, `internal/telemetry/reading` de
neutrale `Reading` die beide routes vullen, en `internal/cli/telemetry_collect_agentsview.go` de
pas die de sessies van een repo opvraagt, een kindsessie in zijn wortelsessie samenvoegt en elke
sessie als `collect.Source` aan `collect` geeft.

De bedoelde voorrang van bronnen is OTel, dan agentsview, dan de parser; stap 1 bouwt alleen de
laatste twee (OTel is #821). Alleen de harnesses `codex` en `opencode` van de allowlist worden via
agentsview gelezen.

Een sessie van die harnesses wordt als *ongekoppeld* bewaard (`unlinked_reason`
`harness_not_linked`): geen trajectory, geen plan en geen issuekoppeling, omdat de issueregels die
een Claude-sessie aan een issue binden er niet in staan. Het gebruik hoort daarom bij geen lane: het
wordt apart gehouden in plaats van in een trajectory opgeteld, zodat er nooit een lane (`mixed`) of
prijs (`unpriced`) voor wordt verzonnen.

Wat de pas vond, staat per repo in `source_status` (`internal/telemetry/source_status.go`; toestanden
`ok`, `not_configured`, `disabled`, `unreachable`, `auth_required`, `no_codex_source`, `unknown`).
De coverage-regels van Codex en OpenCode (`internal/telemetry/report/coverage_source.go`) zijn
daaruit afgeleid: een aantal bij `ok`, anders de redentekst van de toestand. Het rapport opent geen
verbinding. Elke agentsview-fout is een statusregel, nooit een mislukt Claude-transcript.

## Stap 2: vergelijking (#1086)

Na de agentsview-pas leest `collect` elke Claude Code-sessie van de repo een tweede keer via
agentsview (agentnaam `claude`) en legt die lezing naast die van de parser
(`internal/telemetry/compare`, de pas in `internal/cli/telemetry_compare_collect.go`). Elk veld dat
verschilt wordt een rij in `source_diff` (`internal/telemetry/source_diff.go`), met een uitleg als
het verschil een bekende oorzaak heeft; `source_compare` bewaart per sessie wanneer die voor het
laatst vergeleken is. De vergelijking is alleen een meting: de parser blijft de enige schrijver van
`setups`, `usage` en de rest, en agentsview schrijft voor Claude Code niets. De skill-marker en de
antwoordtijd komen uit het transcriptbestand zelf, want agentsview geeft ze niet; ze doen dus niet
mee aan de vergelijking.

`lighthouse telemetry compare --repo <repo> [--json]` toont het resultaat. `ReadyToSwitch` is waar
als er geen onverklaard verschil is (open, of binnen de laatste twee weken opgelost) en de
vergelijking minstens 14 dagen beslaat. Omschakelen naar agentsview als bron van Claude Code
(criterium 3 van #1086) staat nog open: dit is alleen het bewijs dat het kan.

## Bekende limieten

- `MinAPIVersion` is 57 (agentsview v0.51.0, gelezen uit het OpenAPI-document); op v0.52.0 is
  gemeten: 69. 57 is de oudste versie met elke parameter die de client stuurt.
- De nepAPI-fixtures zijn afgeleid van dat OpenAPI-document, niet live opgenomen: een live
  controle van `flat=true`, `parent_session_id` en `active_since` staat nog open.
- Een `--since-last`-pas vraagt de metadata van alle Codex- en OpenCode-sessies van de host op, niet
  alleen die van de repo.
- `no_codex_source` is een oordeel over de hele host (geen Codex-sessie in de lijst terwijl een
  Codex-review liep) maar wordt per repo bewaard.
- Een oude Codex-sessie uit `~/.codex` in het venster van een volledige pas verbergt dat
  `~/.codex-specreview` ontbreekt: de status blijft dan `ok`, want agentsview geeft geen
  informatie per bronmap.
- De bronstatus wordt niet naar de hub gesynchroniseerd: een hub toont voor Codex en OpenCode
  `onbekend`, nooit een nul.
- De agentnaam `claude` is afgeleid van het OpenAPI-document, niet live bevestigd.
- Controller-runs (`tick_collect`) vallen buiten de vergelijking.
- Een transcript dat in het laatste uur (`collect.CloseAfter`) veranderde, wordt nog niet
  vergeleken en krijgt geen rij in `source_compare`; een latere pas vergelijkt het als het stil
  ligt. `last_compared` is het begin van de pas, dus een schrijfactie tijdens de pas leidt tot een
  nieuwe vergelijking. Onder `--since-last` wordt een sessie alleen opnieuw vergeleken als haar
  transcript na `last_compared` veranderde: loopt agentsview met indexeren meer dan dat uur achter,
  dan blijft het verschil als onverklaarde rij staan tot een volledige collect zonder
  `--since-last`.
- Een mislukte `Messages`-read van agentsview voor één sessie slaat alleen die sessie over (een
  regel `compare: skipped session <id> (<fout>)`); is agentsview onbereikbaar of vraagt het om
  authenticatie, dan worden de al vergeleken sessies bewaard en stopt de pas met
  `compare: skipped (<toestand>)`. De volgende ronde probeert de rest opnieuw.
- `not_configured` en `disabled` drukken geen compare-regel af; `no_codex_source` vergelijkt
  gewoon, want agentsview antwoordde. Elke andere toestand drukt `compare: skipped (<toestand>)`.
- De tabel van `telemetry compare` toont de open verschillen en de opgeloste die nog blokkeren
  (kolom `RESOLVED` met de dag van oplossen); de overige opgeloste staan alleen in `--json`.
- De eerste `--since-last`-pas na de upgrade vergelijkt elk transcript eenmaal.
