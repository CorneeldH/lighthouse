# Telemetriebronnen (#793)

Besluit en stand van stap 1; het architectuuroverzicht staat in [server](architecture/server.md) en [dispatcher](architecture/dispatcher.md). Termen als lane en trajectory staan in de [woordenlijst](woordenlijst.md).

Claude Code blijft bij de transcriptparser (`internal/telemetry/transcript`), die bevroren is: geen
nieuwe harness, geen nieuwe velden, bugs blijven gerepareerd. Codex en OpenCode komen van agentsview,
de transcriptbron van stap 1: `internal/agentsview` is de client, `internal/telemetry/reading` de
neutrale `Reading` die beide routes vullen, en `internal/cli/telemetry_collect_agentsview.go` de
pas die de sessies van een repo opvraagt, een kindsessie in zijn wortelsessie samenvoegt en elke
sessie als `collect.Source` aan `collect` geeft.

De voorrang van bronnen is OTel, dan agentsview, dan de parser; stap 1 bouwde de laatste twee, OTel
volgt in [stap 3](#stap-3-otel-821). Alleen de harnesses `codex` en `opencode` van de allowlist worden via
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

## Stap 3: OTel (#821)

De bron `otel` leest de eigen telemetrie van de harnesses: de OTLP/JSON-bestanden die een lokale
OpenTelemetry-collector wegschrijft. `lighthouse telemetry collect` doet dat in een pas na de
agentsview-pas (`internal/cli/telemetry_collect_otel.go`), en alleen met `[telemetry] otel_dir` in
`host.toml`: een absoluut pad naar de map met de bestanden. Zonder die sleutel leest en schrijft de pas
niets en drukt ze geen regel af.

**Bestandsformaat.** De map wordt niet recursief gelezen; alleen `*.jsonl` en `*.json` tellen, een
symlink naar een map niet. Elke regel is één OTLP/JSON-batch (`internal/telemetry/otel/readfile.go`).
Per bestand bewaart `otel_files` de offset, zodat een volgende pas alleen de nieuwe regels leest. NUL-bytes
worden weggelaten; een bestand dat kleiner werd dan de offset wordt opnieuw vanaf 0 gelezen. Een
vertaalde regel wordt een rij in `otel_events`, met een `source_id` waaraan de rij herkenbaar is, zodat
een tweede lezing niets dubbel telt.

**Vertaling.** Eén bestand, `internal/telemetry/otel/translate.go`, legt de attribuutnamen vast, tegen de
gepinde `SemconvVersion` (`1.37.0`).

| Harness | Regel met gebruik | Sessiesleutel | Model | Tokens | Kosten |
| --- | --- | --- | --- | --- | --- |
| Claude Code (`service.name` `claude-code`) | `api_request` (ook `claude_code.api_request`) | `session.id` | `model` | `input_tokens`, `output_tokens`, `cache_read_tokens`, `cache_creation_tokens` | `cost_usd`, kostensoort `reported` |
| Codex (`codex`, `codex_cli_rs`) | `codex.sse_event` met `event.kind` `response.completed` | `conversation.id` | `gen_ai.request.model`, anders `model` | `gen_ai.usage.input_tokens`, `gen_ai.usage.output_tokens`, `gen_ai.usage.cache_read.input_tokens` | geen; `prices.toml` rekent, kostensoort `estimate` |

Bekende regels zonder gebruik (`user_prompt`, `tool_result`, ...) worden overgeslagen. Een regel van
een andere harness, een onbekende regel of een regel zonder wat de vertaling nodig heeft is
*onvertaalbaar*: de pas telt ze in `otel_files` en meldt toestand `untranslated` met het aantal.
OpenCode is onvertaalbaar: er is geen vertaling voor. Een batch van een ander signaal (metrics,
traces) wordt als genegeerd geteld.

**Voorrang per eigenaar.** Het gebruik van één eigenaar (een run of een sessie) komt van één bron.
Heeft OTel gebruik voor een eigenaar, dan claimt de OTel-pas die (`ClaimOwner`) en verwijdert ze het gebruik
van de andere bronnen; agentsview en de parser schrijven daarna voor die eigenaar geen gebruik meer
(`OwnedBySource`). De setup blijft één rij, geschreven door de eerste bron die er een heeft. De
agentsview-pas slaat bovendien een sessie over waarvan `(harness, sleutel)` in `otel_events` staat.

**Kostensoorten.** `reported`: de harness gaf zelf de kosten (Claude Code, `cost_usd`); `estimate`:
lighthouse rekende met `prices.toml`. Zie ook de [woordenlijst](woordenlijst.md).

**Koppeling.** Een OTel-sessie koppelt niet via een transcript maar via resource-attributen:
`lighthouse.issue` bepaalt het traject, `lighthouse.chain_part` komt in `sessions.chain_part`.
Zonder `lighthouse.issue` is de sessie ongekoppeld met `no_issue_number`. Een bestaande koppeling blijft
behouden (`KeepLink`): een OTel-pas wijzigt geen traject dat al bestaat.

**Repofilter.** De bron kent geen repo van zichzelf. De collector-config of de launcher zet het
resource-attribuut `lighthouse.repo` (de slug, bijvoorbeeld `owner/repo`); een sessie van een andere repo wordt
overgeslagen en geteld. Zonder dat attribuut hoort een sessie bij de repo als ze al een sessierij heeft of de
sessie van een run (`runs.session_id`) van die repo is.

**Statusregel.** De pas eindigt met één regel `otel: <toestand>` (`ok`, `untranslated`, `unknown`) en
bewaart die in `source_status` met bron `otel`. Elke fout is een statusregel, nooit een mislukte collect.

**Opslag.** `otel_files` en `otel_events` worden niet naar de hub gesynchroniseerd; ook `chain_part` blijft
buiten de hub (`Excluded` in `internal/hubsync/tables.go`).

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

### OTel (#821)

- De agentsview-skip en het behouden van de koppeling werken alleen als de agentsview-sessiesleutel
  gelijk is aan de OTel-`conversation.id` (Codex). Dat is zonder echte data niet geverifieerd: de
  fixtures zijn synthetisch. Bij een andere sleutel telt agentsview het gebruik naast OTel dubbel. Niet
  opgelost.
- Een transcript- of agentsview-pas op een sessie die van OTel is koppelt die nooit nieuw
  (`keepsLink`): de koppeling komt alleen van OTel zelf.
- `prices.toml` kent geen Codex-modellen: Codex-gebruik uit OTel blijft ongeprijsd (geen kosten) tot er
  prijzen zijn. Claude Code geeft zelf zijn kosten (`reported`).
- De Codex-attribuutnamen en `SemconvVersion = "1.37.0"` komen uit met de hand geschreven fixtures; de
  eerste echte collector-bestanden bevestigen de vorm.
- Een `host.toml` die niet parset geeft in de OTel-pas geen regel (de plek waar hij gelezen wordt meldt
  het); een relatieve `otel_dir` geeft een regel `otel: unknown`.
- Een bestand dat mislukt telt als fout en geeft toestand `unknown`; de andere bestanden en sessies
  worden wel verwerkt. Een mislukt bestand wordt elke pas opnieuw gelezen.
- `tick` leest OTel niet zelf; alleen `collect` doet het.
- `lighthouse.run_id` koppelt niet: de koppeling met een run loopt via `runs.session_id`.
- `otel_files`, `otel_events` en `chain_part` gaan niet naar de hub.
