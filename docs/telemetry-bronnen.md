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

Stap 2 volgt: een vergelijking van beide routes, de omschakeling en de vraag over de marker.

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
