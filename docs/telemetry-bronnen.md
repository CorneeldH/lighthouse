# Telemetriebronnen (#793)

Besluit en stand van stap 1; het architectuuroverzicht staat in [server](architecture/server.md) en [dispatcher](architecture/dispatcher.md). Termen als lane en trajectory staan in de [woordenlijst](woordenlijst.md).

Claude Code blijft bij de transcriptparser (`internal/telemetry/transcript`), die bevroren is: geen
nieuwe harness, bugs blijven gerepareerd. Er zijn twee bewuste uitbreidingen: de
scope-drifttellingen `Entry.Signals` ([#855](scores.md#de-scores-scope-855)) en de
[skillmarkering per bericht](#tokens-en-kosten-per-skill-1265). Codex en OpenCode komen van agentsview,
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

Naast het gebruik leest dezelfde pas per gesloten sessie de signaalvelden van `DbSession`
(gezondheidscijfer, friction-tellingen) uit `GET /api/v1/sessions` en schrijft ze als score-records
`agentsview.health_grade` en `agentsview.friction` (`internal/cli/telemetry_collect_agentsview_scores.go`;
namen, `source_id` en grenzen in [scores](scores.md#de-scores-agentsview-832)). `api_version` 57 is
gepind. Het zijn heuristieken van agentsview, geen grondwaarheid. Alleen sessies met een
`sessions`-rij in de repo krijgen ze, ook als OTel hun gebruik beheert. Een sessie waarvan de signalen pas ruim een uur na haar laatste activiteit
klaar zijn, kan bij `--since-last` ongescoord blijven. De fixture is schema-conform en synthetisch; een
echte instantie is niet getoetst. Levert de API de velden niet meer, dan is `get_quality_signals`
(MCP, 1a) de terugval, nooit het uitlezen van de SQLite van agentsview. De transcriptparser blijft
bevroren.

## Tokens en kosten per skill (#1265)

De parser markeert per bericht bij welke skill het hoort. Daarvoor kreeg hij drie velden:
`Message.Skill`, `Message.Agent` en `Entry.Prompt`. Reden: alleen het transcript toont waar een skill
begint en waar de volgende vraag van de gebruiker komt. Bewaard worden namen, nooit tekst. Een
skilltekst telt daarom alleen als de regel een metaregel is (`isMeta`), het tekstblok met
`Base directory for this skill:` begint en de naam alleen uit letters, cijfers, `.`, `_`, `:` en `-`
bestaat. Een regel die die woorden alleen aanhaalt, opent geen venster.

Het venster is vlak, zonder stapel. Het opent waar de tekst van een skill geladen wordt en sluit bij
de volgende skill of bij de volgende echte prompt. Een toolresultaat, een metaregel (`isMeta`) en een
machinemelding (`origin.kind` anders dan `human`) zijn geen prompt. Een slash-commando is dat wel: het
sluit het lopende venster, en de skilltekst op de regel erna opent een nieuw venster. Een subagent
telt in zijn geheel bij de skill die liep toen hij startte.

`collect` schrijft de sommen per run of sessie, model en skill in de tabel `skill_usage`. De rij met
skill `''` is de rest: alles buiten een skill. De tabel is lokaal en gaat niet naar de hub. De kosten
volgen de regels van `usage`, en `collect` prijst ook hier rijen met `NULL` kosten alsnog (de regel
`repriced <n> usage rows` telt ze niet mee).

Alleen de transcriptbron schrijft `skill_usage`, ook als OTel het gebruik van die run of sessie
beheert; de sommen per skill kunnen dan afwijken van `usage`. OTel en agentsview kennen geen skills:
een rest-rij van hen zou dezelfde tokens dubbel tellen. Een Codex- of OpenCode-sessie heeft daarom
geen verdeling, net als een sessie van vóór deze meting die niet opnieuw gelezen is. De audit
[`lighthouse coconut-audit`](architecture/product.md) telt ze als gat met de reden
`no split per skill recorded`.

`--since-last`, dat de SessionStart-hook en de tick gebruiken, slaat ongewijzigde transcripts over,
dus oude sessies vullen zich niet vanzelf. Eén `lighthouse telemetry collect` zonder `--since-last`,
per repo, vult de Claude Code-historie waarvan het transcript nog op de machine staat.

Grens: de audit kiest sessies en runs op hun starttijd, niet op het moment van een bericht. Een
sessie die vóór `--since` begon en daarna een skill uitvoerde, ontbreekt in de sommen per skill en
in de gaten, ook al telt die aanroep wel bij `ran`.

Grens: de vaste last van skilltekst die elke beurt opnieuw wordt meegestuurd, is niet over de skills
verdeeld. Die tokens tellen bij het venster van het bericht waarin ze staan.

Grens: een subagentbestand zonder leesbare tijdstempel is niet aan een venster te koppelen. Zijn
tokens tellen bij de rest, zonder aparte melding.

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
OpenTelemetry-collector wegschrijft. `lighthouse telemetry collect` doet dat in een eigen pas
(`internal/cli/telemetry_collect_otel.go`), direct na de transcriptpas en vóór de agentsview-pas, en
alleen met `[telemetry] otel_dir` in `host.toml`: een absoluut pad naar de map met de bestanden. Zonder
die sleutel leest en schrijft de pas niets en drukt ze geen regel af. Met `--dry-run` drukt de pas
alleen `otel: dry run, N files would be read` af en bewaart ze niets.

**Wie het bestand schrijft.** De lokale OTel-collector die `lighthouse init` voorstelt (#822,
[install](install.md#otel-collector-en-fan-out)) schrijft `lighthouse-logs.jsonl` in `otel_dir`, met 0700 op de map en
0600-rechten (`UMask=0077`). Het bevat alleen de logrecords die deze pas leest (`api_request`,
Codex `response.completed`) en alleen de attributen die ze nodig heeft: `user.*` en `organization.id`
komen er niet in, metrics en spans nooit. Het bestand roteert alleen op grootte (`max_size_mb`, standaard 50 MB); `max_age_days`
(standaard 7) is de bewaartijd van geroteerde bestanden en geen rotatietrigger, en er blijven hooguit drie
oude bestanden. Schrijft de collector tussen twee `collect`-runs meer dan drie keer `max_size_mb`, dan
verdwijnt een oud bestand voordat het gelezen is. Een geroteerd bestand heeft een ander pad en wordt
opnieuw vanaf het begin gelezen; dubbel tellen voorkomt `ON CONFLICT(source_id) DO NOTHING` in de store
(`internal/telemetry/otel/store.go`), niet de offset. De doorgestuurde kopie naar een ander endpoint
is ongewijzigd, op de records van Codex-reviews na (die gaan niet mee, zie hieronder), en staat hier buiten.

**Bestandsformaat.** De map wordt niet recursief gelezen; alleen `*.jsonl` en `*.json` tellen, een
symlink naar een map niet. Elke regel is één OTLP/JSON-batch (`internal/telemetry/otel/readfile.go`).
Per bestand bewaart `otel_files` de offset, zodat een volgende pas alleen de nieuwe regels leest. NUL-bytes
worden weggelaten. Een bestand met een andere inode, of dat kleiner werd dan de offset, wordt opnieuw
vanaf 0 gelezen. Een laatste regel zonder newline blijft ongelezen tot hij compleet is. Een vertaalde
regel wordt een rij in `otel_events`, met een `source_id` waaraan de rij herkenbaar is, zodat een
tweede lezing niets dubbel telt. Die `source_id` eindigt op de `timeUnixNano` van het record, of op de
`observedTimeUnixNano` als die ontbreekt of 0 is (`<tijd>` hieronder). Codex zet alleen de
`observedTimeUnixNano`, en zonder traces ook geen `spanId`:
`claude-code:<session.id>:<event.sequence>:<tijd>` en
`codex:<conversation.id>:<spanId>:<tijd>` (zonder `spanId`:
`codex:<conversation.id>:<tijd>`). Zo blijven twee records met hetzelfde volgnummer (na een
resume) of dezelfde span twee events, en geeft herlezen dezelfde id.

**Vertaling.** Eén bestand, `internal/telemetry/otel/translate.go`, legt de attribuutnamen vast, tegen de
gepinde `SemconvVersion` (`1.37.0`).

| Harness | Regel met gebruik | Sessiesleutel | Model | Tokens | Kosten |
| --- | --- | --- | --- | --- | --- |
| Claude Code (`service.name` `claude-code`) | `api_request` (ook `claude_code.api_request`) met `event.sequence`; een record zonder `event.sequence` is onvertaalbaar | `session.id` | `model` | `input_tokens`, `output_tokens`, `cache_read_tokens`, `cache_creation_tokens` | `cost_usd`, kostensoort `reported` |
| Codex (`service.name` `codex_exec` bij `codex exec`, `codex-app-server`, `codex_cli_rs` of `codex`) | `codex.sse_event` met `event.kind` `response.completed` en een aantal input- of outputtokens; een ander `event.kind` en een `response.completed` zonder tokens worden stil overgeslagen | `conversation.id` | `gen_ai.request.model`, anders `model` (dat zet Codex op de logs) | `input_token_count`, `output_token_count`, `cached_token_count`, `cache_write_token_count`, als tekst of getal; ontbreken input en output, dan `gen_ai.usage.*` (die zet Codex alleen op spans). De gelezen en geschreven cachetokens tellen bij OpenAI mee in de input en gaan er daarom af | geen eigen bedrag; `estimate` uit tokens × `prices.toml`, dat van de Codex-modellen alleen het reviewmodel `gpt-6.3-astra` kent (zie de limieten) |

Bekende regels zonder gebruik (`user_prompt`, `tool_result`, ...) worden overgeslagen. Een regel van
een andere harness, een onbekende regel of een regel zonder wat de vertaling nodig heeft is
*onvertaalbaar*: de pas telt ze in `otel_files` en meldt toestand `untranslated` met het aantal. Die
teller is cumulatief per bestand: `untranslated` blijft elke pas staan tot het bestand opnieuw vanaf 0
gelezen wordt.
Codex logt `response.completed` soms ook zonder tokens: met alleen `duration_ms` (het SSE-transport) of
met alleen `error.message` (een mislukt antwoord). Die records geven geen rij, anders stond er een gemeten
nul.
OpenCode is onvertaalbaar: er is geen vertaling voor. Een batch van een ander signaal (metrics,
traces) wordt als genegeerd geteld.

**Codex-reviews van `review-run` (#824).** De Codex-sessie van een plan- of specreview draait in een
schone `CODEX_HOME`, zonder eigen telemetrie-instelling. `lighthouse review-run` geeft die daarom per
aanroep mee, als `host.toml` de lokale collector aanzet ([install](install.md#otel-collector-en-fan-out))
en die op `127.0.0.1:4317` antwoordt (`reviewCollectorRunning`, `internal/cli/reviewrun.go`). Anders
draait Codex zonder telemetrie en verloopt de review gewoon. De instelling
(`internal/review/otel.go`) bestaat uit `-c`-opties die alleen de logexporter op
`http://127.0.0.1:4318/v1/logs` richten (traces en metrics staan uit) en uit
`OTEL_RESOURCE_ATTRIBUTES`, met achter de paren van de gebruiker:

- `lighthouse.repo`: `[forge] repo` uit `lighthouse.toml`; zonder slug blijft het weg;
- `lighthouse.chain_part`: `plan_review` of `spec_review`, naar `--kind`;
- `lighthouse.issue`: uit `--issue`, dat de reviewskills meegeven; zonder issue blijft het weg en
  krijgt de sessie geen traject, tenzij de omgeving al een `lighthouse.issue` had;
- `lighthouse.review_id`: de map van `OUT` en het rondenummer, bij `--verify` met `:verify`.

Een `lighthouse.repo` dat de gebruiker zelf al zette, blijft zoals het is. Een geërfde
`lighthouse.chain_part`, `lighthouse.issue` of `lighthouse.review_id` hoort bij de sessie die de review
startte; de eigen waarde van `review-run` vervangt die. Zonder `lighthouse.repo` slaat de OTel-pas een
nieuwe reviewsessie over (zie *Repofilter*): zet dus `[forge] repo`, anders komen er geen reviewkosten.
Dezelfde attributen, zonder `lighthouse.repo`, gaan ook mee als `otel.span_attributes`; dat heeft geen
effect zolang traces uit staan. De lokale collector bewaart
`lighthouse.review_id` niet (niet in `allowedResourceAttributes`, `internal/otelcollector/config.go`).
Het attribuut heeft wel een taak: met `forward` in `host.toml` laat de doorstuurpijplijn elk logrecord
met `lighthouse.review_id` op de resource vallen (`filter/forward`), zodat een review niets naar het
externe endpoint stuurt.

**Een al geïnstalleerde collector bijwerken.** Een collector van vóór #824 draait met een
`otelcol.yaml` die de `*_token_count`-attributen van Codex weggooit: de reviews komen dan zonder tokens
binnen en geven geen rij. Met `forward` stuurt die oude config de reviewrecords bovendien ongestript
door naar het externe endpoint. Draai met de nieuwe versie een gewone `lighthouse init` (niet `--upgrade`), die
`otelcol.yaml` opnieuw genereert, en herstart daarna de collector:
`systemctl --user restart lighthouse-otelcol.service` ([install](install.md#otel-collector-en-fan-out)).
Wat de oude config al weggooide, komt niet terug.

**Voorrang per eigenaar.** Het gebruik van één eigenaar (een run of een sessie) komt van één bron.
Heeft OTel gebruik voor een eigenaar, dan claimt de OTel-pas die (`ClaimOwner`) en verwijdert ze het gebruik
van de andere bronnen; agentsview en de parser schrijven daarna voor die eigenaar geen gebruik meer
(`writing.decide` met `ClaimOwner` en `OwnedBySource`, `internal/telemetry/collect/process.go`). De setup blijft één rij: de eerste bron die er een schrijft is er eigenaar van en
ververst hem bij een volgende pas (`SetupSource`); een andere bron laat hem staan. De agentsview-pas
slaat een sessie over waarvan OTel het gebruik al bezit (`otelOwned`, via `SessionOwnedBySource`, dat
ook beslist of een andere bron het traject behoudt, `KeepLink`); een sessie die alleen
events in `otel_events` heeft, wordt wel gelezen (zie *Repofilter*).

**Kostensoorten.** `reported`: de harness gaf zelf de kosten op elk bericht van dat model (Claude Code,
`cost_usd`); `estimate`: lighthouse rekende met `prices.toml`. Zie ook de [woordenlijst](woordenlijst.md).

**Koppeling.** Een OTel-sessie koppelt niet via een transcript maar via resource-attributen:
`lighthouse.issue` bepaalt het traject, `lighthouse.chain_part` komt in `sessions.chain_part`.
Zonder `lighthouse.issue` is de sessie ongekoppeld met `no_issue_number`. Heeft de sessie al een
traject, dan blijft dat behouden (`KeepLink`): een OTel-pas wijzigt geen traject dat al bestaat. Een
sessie zonder traject krijgt wel de koppeling van deze pas. De ingest leest alleen `lighthouse.run_id`,
`lighthouse.issue`, `lighthouse.repo` en `lighthouse.chain_part` (`internal/telemetry/otel/translate.go`).
`lighthouse.lane` (`native`, `standard` of `scheduled`) reist mee als resource-attribuut dat de
collector doorlaat voor later gebruik; het staat niet op de run en de ingest leest het niet. Alleen
het trace-id wordt opgeslagen, in `runs.trace_id`. Een gestarte run krijgt beide van de dispatcher
(zie [tick.md](tick.md#wat-een-run-meegeeft-in-otel)).

**Tijdvensters per ketenonderdeel (#826).** De hook `session-chain-check` schrijft per sessie een
zijbestand met vensters: een `session_start`-venster met de branch en een `skill`-venster per
ketenskill die de sessie aanroept. De OTel-pas deelt de events van een sessie daarmee in: een
event krijgt het ketenonderdeel van het laatste `skill`-venster dat niet later begon dan het event
zelf (`internal/telemetry/collect/windows.go`); een andere skill verandert niets. Het
resource-attribuut `lighthouse.chain_part` geldt voor de hele sessie en wint van de vensters.
Een sessie zonder ketenskill krijgt ketenonderdeel `""` en telt in Coverage als
`sessions_no_chain_skill`. Ontbreekt `lighthouse.issue`, dan koppelt de branch van het eerste
venster de sessie aan een issue (koppelbasis `branch`). Het gebruik gaat per (sessie, model,
ketenonderdeel) naar `usage` (migratie 0047); een ketenonderdeel dat een latere pas niet meer
vindt, wordt uit `usage` verwijderd zodat het niet dubbel telt. De doorwerking in Components staat
in [telemetry-ui](telemetry-ui.md).
De skills die een venster openen: `lighthouse-review-spec` is `spec_review`, `lighthouse-review-plan` is `plan_review`, `subagent-driven-development` en `executing-plans` zijn `lane`.

**Repofilter.** De bron kent geen repo van zichzelf. De collector-config of de launcher zet het
resource-attribuut `lighthouse.repo` (de slug, bijvoorbeeld `owner/repo`); een sessie van een andere repo wordt
overgeslagen en geteld. Zonder dat attribuut hoort een sessie bij de repo als ze al een sessierij heeft of de
sessie van een run (`runs.session_id`) van die repo is. Zo'n sessie (bijvoorbeeld een interactieve
Codex-sessie) telt bij de eerste pas als andere repo; agentsview of de parser schrijft dan haar rij.
De bestanden worden voor alle repo's tegelijk gelezen: de pas van repo A leest ook de events van repo B
en slaat die sessie over. Onder `--since-last` leest de OTel-pas daarom naast de sessies met nieuwe
events ook elke sessie van de repo waarvan OTel het gebruik nog niet bezit, op een sessierij of een run:
haar laatste repo-attribuut is de repo, of ze heeft er geen en een sessierij of run van de repo kent
haar. Zo neemt de pas van repo B haar sessie alsnog, en neemt OTel een sessie zonder repo-attribuut over
van agentsview of de parser, zonder nieuwe events. Een sessie waarvan elke run pas na haar laatste event
begon, valt erbuiten: die zou elke pas opnieuw overgeslagen worden.

**Statusregel.** De pas eindigt met één regel `otel: <toestand>` (`ok`, `untranslated`, `unknown`) en
bewaart die in `source_status` met bron `otel`. Elke fout is een statusregel, nooit een mislukte collect.

**Opslag.** `otel_files` en `otel_events` worden niet naar de hub gesynchroniseerd; ook `chain_part` blijft
buiten de hub (`Excluded` in `internal/hubsync/tables.go`). `usage.chain_part` gaat wel mee: zonder die
kolom zou de unieke sleutel van de hub twee ketenonderdelen van één sessie en model weigeren.

### Fallback naast OTel (#827)

Een sessie die OTel en een transcript (of agentsview) allebei zien, telt één keer: per `session_id`
schrijft één bron `usage`, en `otel` wint, in beide volgordes (`writing.decide` met `ClaimOwner` en `OwnedBySource` in
`internal/telemetry/collect/process.go`; `SessionOwnedBySource` beslist alleen `KeepLink`). De herkomst staat in `usage.source` en `usage.cost_kind`
(`otel` met `reported` tegenover een transcript of agentsview). De bron die verliest voegt wel
sessiegegevens toe: het transcript vult `started_at` aan (het vroegste telt, een latere pas verschuift
het alleen naar vroeger) en vervangt een `otel:`-`transcript_path` door het echte pad
(`RecordSession`, `internal/telemetry/record.go`). Een tweede pas verandert niets.

**Onvolledige OTel.** Een OTel-sessie is onvolledig als ze begon voordat haar eerste OTel-event
kwam: het gebruik van voor dat event ontbreekt dan en kan te laag zijn. Dat is alleen zichtbaar als
de fallback de sessie ook las, want alleen dan ligt `started_at` vóór het eerste event. In de
gewone volgorde (transcripten, OTel, agentsview; `internal/cli/telemetry_collect.go`) slaat de
agentsview-pas een sessie over die OTel al bezit (`otelOwned` in `internal/cli/telemetry_collect_agentsview.go`),
dus agentsview vult dan niets aan: onvolledige OTel is in de praktijk alleen voor Claude Code
zichtbaar, via het transcript. Voor Codex en OpenCode alleen als agentsview de sessie las voordat er
OTel-events waren. De grens is
een tolerantie van 2 minuten (`incompleteTolerance`, `internal/telemetry/report/coverage_origin.go`).
Het is een heuristiek: het eerste opgeslagen OTel-event is een `api_request` (`user_prompt` wordt niet
opgeslagen, zie `knownNonUsage` in `internal/telemetry/otel/translate.go`), en een hervat transcript
met oudere regels kan een vals alarm geven. Dat eerste `api_request` wordt aan het einde van de
aanroep gelogd, dus ook een eerste modelaanroep van meer dan 2 minuten kan een vals alarm geven.

**Coverage per maand.** `lighthouse telemetry coverage` toont per maand (`YYYY-MM` van `started_at`)
drie regels: `sessions_otel_<maand>` (gebruik uit OTel), `sessions_fallback_<maand>` (gebruik uit een
transcript of agentsview, geen OTel) en `sessions_otel_incomplete_<maand>` (onvolledige OTel). Alleen
`sessions`-rijen tellen; het gebruik van dispatcher-runs (`run_id`) telt niet mee. Op een hub is
onvolledigheid niet meetbaar, want `otel_events` wordt niet gesynchroniseerd: de regel toont dan
*not measured* met een notitie, nooit een 0. Heeft maar een deel van de OTel-sessies events in de
database, dan staat er `(measured over N of M OTel sessions)` en geldt het aantal alleen voor die N.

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
- Een transcript- of agentsview-pas op een sessie die van OTel is, behoudt alleen een traject dat al
  bestaat (`keepsLink`). Een OTel-sessie zonder traject (`no_issue_number`) kan daarna nog door de
  transcriptpas gekoppeld worden, via de branch van het transcript.
- Onder `--since-last` wordt een sessie waarvan `collect.Process` mislukte niet opnieuw geprobeerd tot
  ze nieuwe events krijgt of een volledige pas zonder `--since-last` draait.
- Een bestand dat met `copytruncate` geleegd wordt en vóór de volgende lezing weer voorbij de bewaarde
  offset groeit, verliest zijn nieuwe begin: de pas leest vanaf de oude offset verder. Dat hoort bij de
  offset-aanpak.
- `prices.toml` kent van de Codex-modellen alleen `gpt-6.3-astra`. Gebruik van een ander model, ook een
  eigen `model` in de `config.toml` van de reviewer, blijft ongeprijsd (geen kosten). Claude Code geeft
  zelf zijn kosten (`reported`).
- Eén ongeprijsde reviewrij maakt de kosten van het hele traject onbekend (`finishCost`,
  `internal/telemetry/report/load.go`), ook als al het andere werk een bedrag heeft: een deelsom mag niet
  als totaal verschijnen. Dat gebeurt bij een eigen `model` en bij een oude `config.toml`:
  `review-run` schrijft de standaardconfig alleen als `~/.codex-specreview/config.toml` (of die in
  `CODEX_SPECREVIEW_HOME`) ontbreekt of leeg is, dus een bestaand bestand met de vroegere standaard
  `gpt-5.6-sol` blijft staan. Zet daarin `model = "gpt-6.3-astra"`, of verwijder het bestand, dan schrijft
  de volgende review de huidige standaard. Dat werkt alleen voor nieuwe reviews.
- De schatting voor `gpt-6.3-astra` gebruikt het standaardtarief: boven 272.000 inputtokens per request is
  ze te laag. Codex meldt geschreven cachetokens zonder bewaartijd; ze tellen tegen het tarief van 30
  minuten, dus bij een bewaartijd van 12 uur is de schatting ook te laag.
- De keten is op 2027-01-02 één keer live gevolgd: een echte review met Codex 0.180.0 via `review-run`
  en de collector gaf een geprijsde `plan_review`-rij. De tests gebruiken een nep-`codex` en fixtures.
- De Codex-namen (`service.name` `codex_exec`, de `*_token_count`-attributen, alleen
  `observedTimeUnixNano`) zijn die van Codex 0.180.0. Een andere Codex-versie kan ze wijzigen; een
  `response.completed` zonder een bekende tokennaam wordt dan stil overgeslagen.
- `SemconvVersion = "1.37.0"` komt uit met de hand geschreven fixtures; de eerste echte
  collector-bestanden bevestigen de vorm.
- Een `host.toml` die niet parset geeft in de OTel-pas geen regel (de plek waar hij gelezen wordt meldt
  het); een relatieve `otel_dir` geeft een regel `otel: unknown`. Omdat `LoadTelemetry` dan als geheel
  faalt, meldt `tick` die fout met het voorvoegsel `version change:` (`lighthouse: version change:
  telemetry.otel_dir: ... is not an absolute path`) en doet die tick geen versievoorstellen: `proposals_repo` wordt genegeerd.
- Een bestand dat mislukt telt als fout en geeft toestand `unknown`; de andere bestanden en sessies
  worden wel verwerkt. Een mislukt bestand wordt elke pas opnieuw gelezen.
- `tick` leest OTel niet zelf; alleen `collect` doet het.
- `lighthouse.run_id` koppelt niet: de koppeling met een run loopt via `runs.session_id`.
- `otel_files`, `otel_events` en `sessions.chain_part` gaan niet naar de hub; `usage.chain_part` wel.
- Zonder fallback is een onvolledige OTel-sessie niet zichtbaar: de regel `sessions_otel_incomplete_<maand>`
  ziet alleen sessies die ook een transcript of agentsview las (#827). Omdat de agentsview-pas een
  sessie overslaat die OTel al bezit, is dat in de gewone volgorde alleen het transcript, dus alleen
  Claude Code; Codex en OpenCode alleen als agentsview de sessie vóór de eerste OTel-events las.
- Dat het Codex-transcript en de OTel-`conversation.id` dezelfde sleutel geven, is niet live bevestigd
  (zie de eerste limiet onder OTel); bij een andere sleutel telt dezelfde sessie als twee.
