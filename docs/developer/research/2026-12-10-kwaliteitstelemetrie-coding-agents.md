# Lighthouse meet de keten, anderen de aanroep

Niemand anders meet "hoe goed doen coding agents het?" zoals het Telemetry-tabblad van lighthouse dat doet. Andere tools tellen per LLM-aanroep, per sessie, per ontwikkelaar of per PR. Lighthouse telt per **traject**: één issue, van spec en plan via de merge tot zeven dagen erna. Daarbinnen vergelijkt het per ketenonderdeel (`plan_review`, `spec_review`, `lane`, `model`, `harness`). Geen tool en geen studie in dit onderzoek meet de waarde van een review vóór de code, dus van spec of plan. Dat blijft onderscheidend, al is het afwezigheid van bewijs en geen bewijs van afwezigheid. De rest van het tabblad is minder uniek dan het eerdere rapport suggereerde. Kosten en tokens per model meet iedereen. Een "addressed rate" voor reviewcommentaar publiceren GitHub (sinds november 2026) en Cursor. Wetenschappelijke studies koppelen merges aan latere fixes, en doen dat strenger dan lighthouse. **Recovered is in lighthouse een heuristiek.** Het telt een `fix:`-commit op dezelfde bestanden, een revert of een `bug`-issue dat de PR noemt, binnen zeven dagen na de merge. Het is geen herkeuring van de acceptatiecriteria: die bestaat alleen in de skill `lighthouse-close-issue`. Voor dragen of vervangen is de conclusie helder. Langfuse, Opik, Laminar en MLflow zijn OSI-open en zelf te hosten, en ze dragen kosten, tokens en sessies goed. Maar het zijn backends: ze registreren zelf niets. Hun Claude Code-plugins lezen ook gewoon transcripten. Geen van hen kent een "bevinding" of een "traject" als eigen entiteit, en scores lopen overal via een eigen REST-API in plaats van OTLP. Daar zou de lock-in binnenkomen. Lighthouse heeft drie behoeften: registratie over meerdere harnesses, scores en indicaties, en een UI. Die UI bouwt lighthouse zelf. Voor de eerste twee passen agentsview (MIT, lokaal, Go) en de eigen OTel-uitvoer van de harnesses beter dan een platform.

De belangrijkste verschuiving komt uit een spike van 10 december 2026: **zie OTel als registratielaag, niet alleen als exportformaat**. Claude Code, Codex en OpenCode sturen OTLP naar een lokale collector. Lighthouse leest dat in, slaat het op in `lighthouse.db` en legt zijn ketenlaag erover. Twee eigenschappen maken dat haalbaar. Resource-attributen en een inkomende `TRACEPARENT` komen mee, en de `session_id` uit de hooks is gelijk aan die in OTel. Daarmee wordt de koppeling aan issue en ketenonderdeel vastgelegd op het moment zelf, ook in interactieve sessies. Lighthouse heeft vandaag **geen enkele regel OTel-code**, dus dat is nieuw werk. Het rapport sluit af met een voorstel voor twee milestones: registratie via OTel, en scores met een gevalideerd Recovered.

## Lighthouse meet trajecten, geen aanroepen, en heeft zelf nog gaten

Wie wil vergelijken, moet eerst precies weten wat lighthouse meet. **Found** is het aandeel reviews van een onderdeel met minstens één bevinding, afgebroken reviews meegeteld. **Adopted** is het aandeel beslissingen `adopted` binnen de bevindingen met een beslissing (`adopted` plus `rejected`). `left_open` en "geen beslissing" staan apart onder het blok en tellen niet als afgewezen ([components.go](../../../internal/telemetry/report/components.go), [review-index.md](../../../docs/review-index.md)). Die beslissing valt in de adversariële reviewlus zelf, met een Codex-reviewer en Opus als beoordelaar, en `reviewer_source` legt vast wie de bevinding vond. **Cost** is de mediaan van de trajectkosten over gesloten trajecten. Die kosten zijn altijd een schatting: tokens maal [`prices.toml`](../../../internal/telemetry/prices.toml). Een model zonder prijs levert NULL op, nooit een gok ([load.go](../../../internal/telemetry/report/load.go)). **Recovered** is het aandeel gesloten trajecten met minstens één herstelitem in het venster `(merged_at, merged_at + 7 dagen]` ([recovery.go](../../../internal/telemetry/recovery.go)). Een hoger Recovered is dus slechter. Er zijn drie soorten herstelitems:

| Soort | Wat telt |
|---|---|
| `fix` | een commit op de default branch met onderwerp `fix:` of `fix(` die minstens één bestand van de squash-commit raakt |
| `revert` | hetzelfde, met `Revert "`, `revert:` of `revert(` |
| `bug_issue` | een issue met label `bug`, aangemaakt in het venster, dat `#<pr>` noemt |

Daarnaast toont het tabblad Questions, Active en Human wait, uit een tijdlijn die elk moment precies één oorzaak geeft ([timeline.go](../../../internal/telemetry/timeline.go)).

Twee eerdere onderzoeksnotities beschrijven Recovered als "de AC-herkeuring na de merge". **Dat klopt niet.** Geen code onder `internal/telemetry` leest acceptatiecriteria, heropen-events of issueverificatie. De herkeuring na de merge staat in ingang C van [`lighthouse-close-issue`](../../../pack/core/skills/close-issue/claude/SKILL.md): die controleert het bewijs en heropent het issue als het niet houdt. Het resultaat daarvan komt niet in `lighthouse.db` terecht. Recovered is een deterministisch, achterlopend signaal uit git en de forge. Het hangt af van commitdiscipline (Conventional Commits) en van labels. Of het overeenkomt met met de hand gelabelde PR's, is nooit gevalideerd. Het werkt alleen op GitHub, en `measure-recovery` draait niet vanzelf ([install.md](../../../docs/install.md)).

Ook de stand van het werk vraagt precisie. **Milestone #12** ("Telemetrie: wat voegt elk onderdeel toe") heeft 19 gesloten items en geen open items, maar staat op GitHub nog op *open* ([milestone #12](https://github.com/CorneeldH/lighthouse/milestone/12)). **Lighthouse heeft geen OTel- of OTLP-code**: geen exporter, geen receiver, geen afhankelijkheid. Het enige raakvlak staat in de triage-spec. Lighthouse kopieert de `env` uit `~/.claude/settings.json` naar het judge-proces, zodat de OTEL-variabelen van de gebruiker blijven gelden ([triage-spec](../../../docs/developer/planning/specs/2026-11-01-triage-leesgrens-design.md)). Lighthouse leest die stroom zelf niet. De invoer is een eigen parser van Claude Code-JSONL-transcripten ([process.go](../../../internal/telemetry/collect/process.go)).

Daaruit volgen gaten die bij de vergelijking horen. De dimensie `harness` heeft vandaag één gemeten waarde: `harness_codex` en `harness_opencode` staan in Coverage als "niet gemeten" ([coverage.go](../../../internal/telemetry/report/coverage.go); [#389](https://github.com/CorneeldH/lighthouse/issues/389)). Reviewkosten worden niet gemeten, omdat Codex-uitvoer geen tokens bevat. `task_review`, `final_review`, `pr_review` (roborev) en `test_gate` hebben geen bron. Elke vergelijking krijgt het label "correlation" ("Observed, not caused"), behalve groepen die via explore/exploit zuiver zijn toegewezen ([label.go](../../../internal/telemetry/report/label.go); [spec #388](../../../docs/developer/planning/specs/2026-11-24-issue-388-explore-exploit-design.md)). Onder n = 5 kleurt een cel grijs. Bij de verificatie in #584 stond de live database op 366 trajecten, waarvan 142 met een plan ([#584](https://github.com/CorneeldH/lighthouse/issues/584)). Na de filters blijven per groep dus kleine aantallen over.

Het gegevensmodel bepaalt hoe een export eruit kan zien. Het is een relationele ster rond `trajectories (repo, issue)`, met runs, sessies, setups, usage, findings, review_runs, recoveries en events. Elke rij heeft herkomst `(source, source_id, recorded_at)` en schrijvers zijn idempotent ([gegevensmodel-spec](../../../docs/developer/planning/specs/2026-11-19-telemetrie-gegevensmodel-design.md)). Eén eventtabel met JSON-payloads is bewust afgewezen. Dat is precies de vorm van OTel, dus een exporter moet het model platslaan. Aanroepdetail is er niet: per run of sessie bewaart lighthouse tokens per model, zonder latency, toolcalls of inhoud. Uit de database zijn dus geen spans per aanroep te reconstrueren. Voor een export is dat een beperking. Voor registratie is het een gat dat OTel juist vult: de harnesses leveren dat aanroepdetail zelf (zie *OTel als registratielaag werkt*).

## Anderen meten per model, per reviewer en na de merge, niet per ketenstap

De vraag "meet iemand dit ook?" valt uiteen in vijf deelvragen. Op vier ervan is het antwoord ja, op één nee.

Kosten en tokens per model en sessie meet iedereen. Claude Code exporteert zelf kosten in USD per aanroep, tokens inclusief cache, model en sessie-id ([Claude Code monitoring](https://code.claude.com/docs/en/monitoring-usage)). agentsview indexeert transcripten van Claude Code, Codex en meer dan 50 andere agents, met kosten per sessie ([agentsview](https://github.com/kenn-io/agentsview)). Langfuse, Laminar, MLflow en Braintrust hebben elk een Claude Code-integratie. Op Cost is lighthouse niet onderscheidend, en ook niet beter: zijn bedrag is een schatting uit tokens.

Uitkomst per agent en model na de merge meten git-ai en de wetenschap. git-ai (Apache-2.0) schrijft per PR `primary_agent`, `primary_model`, `percent_ai`, tokens en `estimated_cost_usd` weg ([Git AI DevLake-plugin](https://usegitai.com/docs/sdk-api/devlake-plugin)). Het teamproduct meet bovendien "AI-Code Rework", het percentage AI-regels dat binnen een week na het shippen weer verandert ([usegitai.com](https://usegitai.com/)). De licentie van dat teamproduct staat nergens vermeld. Takerngsaksiri, Duong en Barnett koppelen 6.774 gemergede agent-PR's aan kandidaat-fixes en laten elke fix verifiëren door mensen en een LLM-rechter (kappa 0,78). Gemergede agent-PR's krijgen met **1,62 keer de odds** een geverifieerde fix vergeleken met mens-PR's, en 69,6% van die fixes komt van dezelfde agent ([arXiv 2609.26847](https://arxiv.org/abs/2609.26847)). Kraishan volgt 37.623 PR's van vijf agents in een venster van 90 dagen en vindt verschillen die per leverancier sterk uiteenlopen, bijvoorbeeld reverts bij Codex 6,1% tegenover 14,5% bij Devin ([arXiv 2609.17598](https://arxiv.org/abs/2609.17598)). Dat is dezelfde vraag als Recovered, alleen met een gevalideerde koppeling. Lighthouse heeft die validatie niet.

Een "addressed rate" voor reviewbevindingen meten GitHub en Cursor, met scherpere definities. Sinds november 2026 levert de Copilot usage metrics API per repo per dag `total_comments_evaluated` en `total_comments_addressed`. Daarbij horen uitsplitsingen naar severity, soort commentaar en customization (instructies, skills, MCP) ([GitHub changelog](https://blog.github.com/changelog/2026-11-05-usage-metrics-api-adds-code-review-details-and-addressed-rate/)). "Addressed" is een opgesomde lijst handelingen: de suggestie toepassen, Copilot laten fixen, de code aanpassen, of antwoorden dat de fix in een latere PR komt. GitHub beoordeelt dat **op het moment van de merge**. Cursor meet de "resolution rate" van Bugbot ook bij de merge, door een LLM die het eindresultaat leest, en controleerde die rechter steekproefsgewijs met de PR-auteurs ([Cursor](https://cursor.com/blog/building-bugbot)). Hier zit een verschil dat de onderhouder moet kennen. Lighthouse's Adopted is een **uitgesproken besluit** in de reviewlus, geen vastgestelde verandering in de eindcode. GitHub en Cursor meten de realisatie, lighthouse de intentie.

Kwaliteit per sessie meten agentsview en Braintrust. agentsview geeft elke sessie een gezondheidscijfer van A tot F op basis van fouten, retries, edit-churn en compacties, en noemt dat zelf "heuristics, not ground truth" ([session-intelligence](https://github.com/kenn-io/agentsview/blob/main/docs/session-intelligence.md)). Braintrusts recept "coding agent insights" groepeert traces van Claude Code, Codex en anderen naar facetten als *context debt* en *primary failure mode* ([Braintrust cookbook](https://docs.braintrust.dev/cookbook/recipes/CodingAgentInsights)).

De waarde van een ketenstap vóór de code meet niemand. Geen tool en geen studie in dit onderzoek meet wat een spec- of planreview toevoegt. AI-impacttools rekenen per ontwikkelaar, team of tool. Reviewbots meten alleen hun eigen commentaar op een diff. Onderzoek gebruikt agent of model als eenheid ([AIDev](https://arxiv.org/html/2602.09185v1)). Het dichtst bij komt de bevinding van Xia en Miller: elke 10 procentpunt meer PR's zonder review hangt samen met ongeveer 6% meer onderhoudslast bij agentbijdragen ([arXiv 2607.09902](https://arxiv.org/abs/2607.09902)). Dat ondersteunt het idee om reviewstappen apart te meten, maar meet het zelf niet.

De slotgracht is daarmee smaller en preciezer dan "lighthouse meet kwaliteit en anderen niet". Onderscheidend zijn drie dingen. Ten eerste de **eenheid**: een traject dat reviewrecords van vóór de code via de merge koppelt aan wat er daarna gebeurt. Ten tweede **Found en Adopted per pre-code-stap**, met de reviewer-bron (Codex, fallback of beide). Ten derde de **meetdiscipline**: "niet gemeten" met reden in plaats van 0, een correlatielabel op elke vergelijking, en zuiver toegewezen varianten via explore/exploit (milestone #14). Niet onderscheidend zijn kosten, attributie per model, de addressed rate en het koppelen van een merge aan latere fixes. De belangrijkste nuance is dat die slotgracht niet in de telemetrie zit. Hij zit in de **keten die de data produceert**: de skills die spec- en planreviews draaien en per bevinding een besluit vastleggen. Een concurrent kan het tabblad in een middag namaken. Zonder reviewrecords met besluiten heeft dat tabblad niets om te tonen. Omgekeerd voegt de telemetrie pas iets toe als de aantallen groeien en Recovered gevalideerd is.

## Eval- en observabilityplatforms dragen de aanroep, niet het traject

De gebruiker legt een harde lijn: OSI-open source, open standaarden, zelf te hosten en lokaal, met een goede web-UI. Onderstaande tabel trekt die lijn. De niet-OSI-tools blijven erin, als bron van ideeën.

| Tool | Licentieklasse | Zelf hosten | OTLP in | Late scores | Claude Code / Codex | Rol voor lighthouse |
|---|---|---|---|---|---|---|
| **Langfuse** | OSI-kern: MIT buiten `ee/` | zwaar: web, worker, Postgres, ClickHouse, Redis, MinIO | HTTP, geen gRPC | trace, observation en sessie; typen; idempotent | Stop-hook-plugins voor beide | exportdoel; beste scoremodel |
| **Opik** | OSI: Apache-2.0, hele repo | zwaarst: MySQL, ClickHouse, Zookeeper, Redis, MinIO, Java en Python | alleen spans | trace, span en thread; numeriek | Claude Code via native OTel (bèta); Codex zonder tokens | exportdoel; schoonste licentie |
| **Laminar** | OSI: Apache-2.0 | Postgres, ClickHouse, Quickwit, Rust-server | OTel-native, endpoint niet geverifieerd | score op trace of span via ID | plugins voor Claude Code, Codex en OpenCode | exportdoel; SQL-dashboards; jong |
| **MLflow** | OSI: Apache-2.0, Linux Foundation | één server, SQLite mogelijk | niet geverifieerd | niet geverifieerd | `mlflow autolog claude` | neutraalste kandidaat; eerst verifiëren |
| **SigNoz** | open core: MIT buiten `ee/` | ja | ja | n.v.t. (APM) | kant-en-klare dashboards voor beide | kosten en tokens, geen evals |
| **grafana/otel-lgtm** | — | één container | ja | nee | via native OTel | lokale dev-stack |
| **Uptrace** | OSI, copyleft: AGPL-3.0 | ja | ja | niet onderzocht | niet onderzocht | generieke backend |
| **Arize Phoenix** | **niet-OSI**: ELv2 | lichtst: één proces, SQLite | HTTP en gRPC | annotaties met upsert | `coding-harness-tracing` (Apache-2.0) | leren; geen doel |
| **Helicone** | OSI (Apache-2.0), maar in onderhoudsmodus | zwaar, met Kafka | proxy | score per request | geen | afvallen |
| **Braintrust** | **niet-OSI / SaaS** | control plane gehost; licentiesleutel | — | `logFeedback` op span-ID | plugin (MIT) | leren |
| **Logfire, W&B Weave** | **niet-OSI**: server gesloten | alleen met enterprise-licentie | — | — | Weave-plugin | leren |

Bronnen per rij: [Langfuse-licentie](https://github.com/langfuse/langfuse/blob/main/LICENSE), [Langfuse OTel](https://langfuse.com/docs/opentelemetry/get-started), [Opik-licentie](https://github.com/comet-ml/opik/blob/main/LICENSE), [Opik compose](https://github.com/comet-ml/opik/blob/main/deployment/docker-compose/docker-compose.yaml), [Laminar](https://github.com/lmnr-ai/lmnr), [MLflow Claude Code](https://mlflow.org/docs/latest/genai/tracing/integrations/listing/claude_code/), [SigNoz](https://github.com/SigNoz/signoz), [otel-lgtm](https://grafana.com/docs/opentelemetry/docker-lgtm/), [Uptrace](https://github.com/uptrace/uptrace), [Phoenix-licentie](https://github.com/Arize-ai/phoenix/blob/main/LICENSE), [Helicone](https://hackernoon.com/two-acquisitions-deep-two-still-standing-whats-really-happening-to-open-source-llm-observability), [Braintrust deployment](https://docs.braintrust.dev/admin/deployment), [Logfire](https://pydantic.dev/articles/logfire-self-hosting-announcement), [Weave](https://docs.wandb.ai/weave/guides/integrations/claude_code).

Drie bevindingen bepalen de rol van deze platforms. De eerste: **ze modelleren allemaal trace, span en sessie, en niets daarbuiten.** Geen van Langfuse, Phoenix en Opik kent een bevinding, PR of acceptatiecriterium als eigen entiteit. Een export moet die dus als span of sessie vermommen, en verliest joins als "bevindingen per issue over sessies heen". Groeperen op een vrij attribuut is het zwakste punt. Bij Langfuse is metadata zonder prefix "not filterable", en met prefix een filter, geen groeperingsdimensie ([Langfuse OTel](https://langfuse.com/docs/opentelemetry/get-started); [dashboards](https://langfuse.com/docs/metrics/features/custom-dashboards)). Opik splitst alleen uit naar model, provider, tags en naam. Een vergelijking per ketenonderdeel, het hart van het tabblad, is daar dus alleen te maken met tags of aparte projecten.

De tweede: **late scores kunnen overal, maar nooit via een standaard.** Langfuse heeft het rijkste model. Scores zijn numeriek, categorisch, boolean of tekst. Ze hangen aan een trace, observation of sessie. Ze zijn idempotent op `id` + `name` + datum en mogen zelfs vóór hun trace binnenkomen ([Langfuse custom scores](https://langfuse.com/docs/evaluation/evaluation-methods/custom-scores)). Phoenix heeft annotaties met annotatorsoorten HUMAN, LLM, CODE en sinds november DECISION en AGENT ([Phoenix release notes](https://arize.com/docs/phoenix/release-notes)). Opik accepteert alleen numerieke feedback. Maar geen van de drie neemt scores aan via OTLP, en Opik zegt het expliciet: het "ingests only trace spans, not metrics or events" ([Opik Claude Code](https://www.comet.com/docs/opik/integrations/claude-code)). Found, Adopted en Recovered kunnen daar dus alleen binnenkomen via de REST-API van elke leverancier. Daar zit de lock-in, niet in de traces.

De derde: **de markt consolideert snel.** Langfuse ging in januari 2026 naar ClickHouse ([Langfuse](https://langfuse.com/blog/joining-clickhouse.md)). Arize, met Phoenix, ging in oktober voor $915 miljoen naar Dynatrace ([Dynatrace](https://www.dynatrace.com/news/press-release/dynatrace-to-acquire-arize/)). Traceloop, met OpenLLMetry, ging in maart naar ServiceNow ([Traceloop](https://www.traceloop.com/blog/traceloop-is-joining-servicenow)), en Promptfoo in dezelfde maand naar OpenAI ([OpenAI](https://openai.com/index/openai-to-acquire-promptfoo/)). Helicone werd twee keer verkocht en krijgt sinds maart geen nieuwe features meer. Een permissieve licentie houdt forken mogelijk, maar richting en snelheid liggen bij de koper. Dat pleit ervoor geen van deze tools de plek van de vergelijking te maken.

Het sterkste tegenargument verdient een eerlijke weging. Waarom niet gewoon Langfuse als opslag en UI nemen? Het is MIT op alles wat lighthouse nodig heeft, de `ee/`-map bevat alleen beheerfuncties als SCIM, auditlog en dataretentie ([Langfuse open source](https://langfuse.com/docs/open-source)), het heeft Claude Code- en Codex-plugins en het beste scoremodel. Daar staan zes of meer containers op een ontwikkellaptop tegenover, plus een opslagmigratie van v3 naar v4 die zelfhosters moesten doorlopen. Inhoudelijk kent het geen bevinding als entiteit en geen groepering op ketenonderdeel. En het botst met eigen besluiten: milestone #12 zegt "geen tweede store", spec #388 zegt "geen tweede telemetrie-opslag of tweede dashboard" ([spec #388](../../../docs/developer/planning/specs/2026-11-24-issue-388-explore-exploit-design.md)), en tenet E zegt "één bron boven een kopie die kan afdrijven" ([uitgangspunten](../../../docs/developer/uitgangspunten.md)). Een export *uit* `lighthouse.db` schendt die regels niet. Een tool die de plek van de vergelijking wordt, doet dat wel.

Wie toch een doel moet kiezen, kiest per rol. Voor een **lokale dev-stack** is `grafana/otel-lgtm` het kleinst: één container met Collector, Prometheus, Tempo, Loki en Grafana. Voor **kosten en tokens uit de harnesses** heeft SigNoz kant-en-klare dashboards voor Claude Code en Codex ([SigNoz](https://signoz.io/docs/claude-code-monitoring/)). Voor **traces met scores** past Langfuse het best op het datamodel, Opik het best op licentie en Laminar het best op SQL-dashboards. MLflow is de neutraalste partij, met Linux Foundation-governance en een Claude Code-integratie met hooks. Maar of MLflow OTLP ontvangt en late beoordelingen aan een bestaande trace hangt, is in dit onderzoek niet geverifieerd. Phoenix is technisch de mooiste sidecar: één proces op SQLite, air-gapped te draaien. Maar ELv2 is geen OSI-licentie, en ook `phoenix-evals` valt onder ELv2 ([Phoenix-repo](https://github.com/Arize-ai/phoenix)). Phoenix blijft dus een bron van ideeën.

Voor **registratie** is de vergelijking anders dan voor opslag. Langfuse, Opik, Laminar en MLflow registreren zelf niets. Hun Claude Code- en Codex-integraties zijn Stop-hooks die het transcript lezen, of ze ontvangen de native OTel van de harness. Wat ze toevoegen, is opslag, een UI en een score-API. De UI bouwt lighthouse zelf, en de score-API is de plek van de lock-in. Daar komen zes of meer containers bij. **agentsview** past beter op wat lighthouse nodig heeft:

- **Bronnen:** het leest transcripten van Claude Code, Codex en meer dan 50 andere agents.
- **Vorm:** het draait lokaal op SQLite, is in Go geschreven en heeft een MIT-licentie.
- **Scores zonder model:** een gezondheidscijfer van A tot F, een uitkomst en een Friction Log ([quality](https://github.com/kenn-io/agentsview/blob/main/docs/quality.md)).
- **Toegang:** een MCP-server, en sync naar Postgres en ClickHouse.

De beperkingen zijn wel reëel:

- geen OTel, in of uit;
- het bestaat sinds februari 2026 en komt van één klein bedrijf, dezelfde leverancier als kenn-forge en roborev;
- of het een stabiele API of stabiel schema heeft, en of een sessie een eigen label kan krijgen, is niet onderzocht. Dat is precies de open vraag van [#793](https://github.com/CorneeldH/lighthouse/issues/793).

Door de MIT-licentie blijft het afhankelijkheidsrisico beperkt: forken kan altijd. De rol die daaruit volgt, is bron van sessiesignalen en fallback voor de registratie, niet de registratie zelf.

## De OTel-standaard draagt kosten en bevindingen, maar niet het herstel

De OTel GenAI-conventies zijn in juni 2026 uit de kernrepo verhuisd naar `semantic-conventions-genai`. De eerste eigen release, **v0.1.0 van 21 november 2026**, staat volledig op status *Development* ([semconv-genai releases](https://github.com/open-telemetry/semantic-conventions-genai/releases); [README](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/README.md)). Er is geen datum voor stabiel. v0.1.0 brak al veel: `gen_ai.client.token.usage` is vervangen door aparte histogrammen, `cache_creation` heet nu `cache_write`, en `invoke_workflow` is opgegaan in `invoke_agent` ([CHANGELOG](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/CHANGELOG.md)). Het risico zit dus niet bij een leverancier maar bij het tempo van de standaard. Pin de versie en houd de vertaling op één plek.

Toch biedt de standaard verrassend veel. Er zijn agent-spans (`invoke_agent`, `plan`, `execute_tool`) met `gen_ai.agent.name`, tokenattributen inclusief cache, `gen_ai.request.model` en `gen_ai.provider.name`. Belangrijker: er is een **standaard evaluatie-event**, `gen_ai.evaluation.result`, met `gen_ai.evaluation.name`, `score.value`, `score.label` en `explanation`. Het hangt aan de beoordeelde span of via `gen_ai.response.id` ([gen-ai-events](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/gen-ai-events.md)). Er is geen conventie voor menselijke feedback, voor de identiteit van de beoordelaar, voor geld, voor een issue, of voor "bevinding overgenomen". Wel zijn de VCS-conventies sinds core v1.43.0 (juli 2026) *release candidate*. Daarmee drukt `vcs.change.id` plus `vcs.change.state = merged` een gemergede PR standaard uit ([semconv releases](https://github.com/open-telemetry/semantic-conventions/releases); [VCS-registry](https://opentelemetry.io/docs/specs/semconv/registry/attributes/vcs/)). Volgens de documentatie zet Claude Code die `vcs.*`-sleutels zelf ([Claude Code monitoring](https://code.claude.com/docs/en/monitoring-usage)). In de spike met Claude Code 2.1.337 kwamen ze niet mee, ook niet met een origin-remote. Lighthouse kan dus niet op `vcs.*` uit de harness rekenen voor de koppeling. Gebruikt lighthouse ze zelf in een export, dan blijven het de natuurlijke sleutels voor een PR.

De vertaling van lighthouse naar OTel valt in drie lagen uiteen. Die lagen zijn een afleiding uit de bronnen hierboven; ze zijn niet gebouwd of getest.

| Lighthouse | OTel-element | Opmerking |
|---|---|---|
| run, sessie | span `invoke_agent` (internal) met `gen_ai.agent.name` = onderdeel | `gen_ai.conversation.id` alleen voor een echte sessie-id, niet voor het traject |
| `usage` per model | `gen_ai.usage.input_tokens`, `.output_tokens`, `.cache_read.input_tokens`, `.cache_write.input_tokens`; `gen_ai.request.model` | Claude Code telt `input_tokens` zonder cache; de som is nodig |
| `cost`, `cost_kind` | eigen `lighthouse.cost.estimate_usd`, `lighthouse.cost_kind` | geen standaardattribuut voor geld |
| traject (repo, issue), lane, harness, route, area | eigen `lighthouse.trajectory.*`, `lighthouse.lane`, `lighthouse.harness` | op elke span, anders kan geen backend groeperen |
| PR en merge | `vcs.change.id`, `vcs.change.state=merged`, `vcs.repository.url.full` | release candidate |
| bevinding met besluit | `gen_ai.evaluation.result`: naam = onderdeel, `score.label` = `adopted`/`rejected`/`left_open`, severity als eigen attribuut | `explanation` leeg: de database bewaart geen bevindingtekst, en dat is een anti-doel van spec #379 |
| Recovered | `gen_ai.evaluation.result` met naam `lighthouse.recovered`, label `recovered`/`none` | pas na sluiting van het venster; geen herkeuring van AC |
| Components-aggregaten, cohortregels, correlatielabel, Coverage | niet exporteren | analyse-uitvoer, geen telemetrie |

Twee knelpunten volgen uit die tabel. Ten eerste is het traject geen OTel-begrip. Het spant dagen, meerdere processen en activiteit van anderen na de merge. Het moet dus een gedeeld attribuut op elke span worden, eventueel met span-links. Ten tweede verandert Recovered na zeven dagen van `open` naar `recovered` of `none`, terwijl spans na afloop onveranderlijk zijn. De simpelste oplossing is alleen **gesloten trajecten** te exporteren, in batch. Dan bestaat de mutatie niet meer. Trace-ID's die lighthouse afleidt uit de herkomstsleutel `(source, source_id)` houden een herhaalde export stabiel. Of een backend dubbele spans dan samenvoegt, verschilt per backend en is niet onderzocht.

De harnesses zelf leveren OTel, en dat is de goedkoopste aanvulling. **Claude Code** exporteert metrics en log-events stabiel over OTLP, en traces als bèta. Het levert `cost_usd` per `api_request`, tokens met cache-uitsplitsing, `subagent_completed`, `code_edit_tool.decision` (accept/reject) en `skill_activated`. Eigen `OTEL_RESOURCE_ATTRIBUTES`-sleutels komen volgens de documentatie op elk metric-datapunt ([Claude Code monitoring](https://code.claude.com/docs/en/monitoring-usage)). In de spike stonden ze ook op elke logregel en span. Het gebruikt eigen namen (`claude_code.*`) en zet zelf geen `gen_ai.usage.*`. **Codex** heeft een `[otel]`-sectie die standaard uit staat. Codex zet de huidige `gen_ai.usage.*`-namen op zijn spans ([session_telemetry.rs](https://github.com/openai/codex/blob/main/codex-rs/otel/src/events/session_telemetry.rs)). De bron bevat `codex.turn.cost_microusd` ([codex-rs/otel](https://github.com/openai/codex/tree/main/codex-rs/otel/src)), maar Codex 0.174.0 stuurde in de spike geen bedrag mee, alleen tokens. Dat raakt een open gat: **reviewkosten staan op "niet gemeten" omdat Codex-uitvoer geen tokens bevat**. Codex' eigen OTel heeft die tokens wel, en `prices.toml` maakt er een schatting van. **agentsview** (MIT) leest Codex-transcripten ook, maar kent geen OTel: het ontvangt het niet en exporteert het niet ([go.mod](https://github.com/kenn-io/agentsview/blob/main/go.mod)). Het komt bovendien van Kenn Software, dezelfde kleine leverancier als kenn-forge en roborev. Het eerdere rapport noemde die concentratie al als risico.

Kan lighthouse-telemetrie dus zonder lock-in als OTel worden geëxporteerd? **Voor de helft van de metingen wel, en met een ontwerpkeuze ook voor de rest.** Cost, tokens, model, sessies en PR's passen op standaardnamen, en elke OTLP-backend ontvangt ze. Found, Adopted en Recovered passen op `gen_ai.evaluation.result`, ook een standaard. Alleen tonen de platforms die events niet als score, want ze nemen geen scores via OTLP aan. Wie ze daar als score wil zien, schrijft per platform een adapter op de REST-API. Dat is de enige plek waar afhankelijkheid ontstaat. Die blijft beperkt als zo'n adapter dun en optioneel is, en buiten de kern van lighthouse leeft.

## OTel als registratielaag werkt, mits lighthouse de koppeling zelf vastlegt

De vorige sectie behandelt OTel als exportformaat. Het kan ook andersom: de harnesses sturen hun OTel naar lighthouse, en lighthouse slaat het op in `lighthouse.db`, met de ketenlaag erover. Een spike op 10 december 2026 heeft dat getoetst ([spike-notitie](notes/2026-12-10-kwaliteitstelemetrie-coding-agents/spike_otel_registratie.md)).

De opzet was een lokale `otelcol-contrib` 0.155.0 met een OTLP-ontvanger en een `file`-exporter. Die schrijft OTLP/JSON-regels, die lighthouse idempotent kan inlezen. De sessies draaiden in een wegwerprepo op branch `issue-999-spike`, met een projectskill en twee projecthooks (`SessionStart`, `PreToolUse` op `Skill`).

| Vraag | Claude Code 2.1.337 | Codex 0.174.0 | OpenCode 1.17.13 |
|---|---|---|---|
| OTLP naar een eigen collector | ja, via `env` in `--settings` | ja, via `-c otel.*` | ja, via `OTEL_EXPORTER_OTLP_ENDPOINT` |
| `OTEL_RESOURCE_ATTRIBUTES` komt mee | ja, op elke logregel, metric en span | ja | ja |
| Inkomende `TRACEPARENT` wordt parent | ja | ja | nee |
| Eigen attributen op spans | n.v.t. | ja, `otel.span_attributes` | niet getest |
| Kosten in USD | ja, `cost_usd` per `api_request` | nee, alleen tokens | niet getest |
| Tokens | ja, met cache, eigen namen | ja, `gen_ai.usage.*` | niet getest |
| Skillnaam | ja, `skill_activated`, maar alleen met `OTEL_LOG_TOOL_DETAILS=1` (anders `custom_skill`) | gedocumenteerd, niet waargenomen | niet getest |
| Branch of `vcs.*` | nee | nee | nee |
| Volume van een kleine sessie | ~10 spans | ~1.200 spans | honderden interne spans |

OpenCode kon geen model aanroepen: de free tier vraagt 1.18.0 of nieuwer. Kosten en tokens zijn daar dus niet getest, het transport wel.

**Koppeling ook bij interactieve sessies.** Een sessie die lighthouse zelf start, krijgt traject, run en ketenonderdeel mee als resource-attributen, en hangt via `TRACEPARENT` onder de span van de keten. Een interactieve sessie heeft die tags niet: bij de start is het ketenonderdeel nog niet bekend. De spike laat zien dat lighthouse dat anders kan oplossen:

- De `session_id` in de hook-payload is gelijk aan `session.id` op elke OTel-regel, dus de join werkt.
- De `PreToolUse`-hook op `Skill` krijgt de skillnaam (`tool_input.skill`) en de `cwd`. OTel legt hetzelfde vast als `skill_activated`, met tijdstempel en `prompt.id`.
- Het ketenonderdeel wordt zo een **tijdvenster binnen de sessie**. Van `lighthouse-review-spec` tot de volgende ketenskill is het `spec_review`.
- Het issue komt nog uit de branch. Het verschil met nu is dat de hook de branch op het moment zelf vastlegt, in plaats van dat lighthouse hem achteraf afleidt uit het transcript.

**Zes voorwaarden** volgen uit de spike. Elk hoort als acceptatiecriterium in het issue dat het raakt.

1. **Eén endpoint.** `env` in `~/.claude/settings.json` wint van de omgeving van het proces; alleen `--settings` wint daar weer van. Claude Code stuurt naar één endpoint. Heeft de gebruiker al een eigen OTel-backend, dan moeten die en lighthouse één lokale collector delen, die naar beide doorstuurt.
2. **Attributen samenvoegen.** `OTEL_RESOURCE_ATTRIBUTES` overschrijft, dus lighthouse vult de waarde van de gebruiker aan in plaats van die te vervangen.
3. **Persoonsgegevens strippen.** Elke Claude Code-regel bevat `user.email`, account-id's en `organization.id`. De collector haalt die weg voordat iets wordt opgeslagen. Prompts zijn standaard geredigeerd, en dat blijft zo.
4. **Volume filteren.** Codex levert per sessie ruim duizend interne spans. De collector bewaart alleen wat lighthouse nodig heeft, bijvoorbeeld `handle_responses` en de `codex.*`-events.
5. **Kosten voor Codex.** Codex levert tokens, geen bedrag. `prices.toml` blijft daarvoor nodig, en de kosten blijven daar `estimate`.
6. **Uitval.** Draait de collector niet, dan is de OTel van die sessie weg. Transcripten blijven daarom nodig, als fallback en voor de historie. Daarvoor zijn de eigen parser of agentsview geschikt.

Wat de spike niet heeft getest, kan bij de uitvoering mee:

- Codex-hooks en `codex.skill_invocation` in de praktijk;
- `vcs.*` bij een echte GitHub-remote;
- de filter- en strip-processors in de collector;
- het gedrag bij uitval van de collector.

Daarmee ziet de verdeling van lagen er zo uit:

| Laag | Bron | Open of eigen |
|---|---|---|
| Registratie harness: kosten, tokens, tools, timing | OTLP van Claude Code, Codex en OpenCode, via een lokale collector naar een bestand, ingelezen in `lighthouse.db` | OTel en collector open; ingest eigen |
| Koppeling aan de keten | resource-attributen en `TRACEPARENT` bij gestarte runs; hooks en `skill_activated` per `session_id` bij interactieve sessies | eigen |
| Fallback en historie | transcripten, via de eigen parser of agentsview | eigen of MIT |
| Sessiesignalen | het gezondheidscijfer en de friction van agentsview, ingelezen als score met `source=agentsview` | MIT, optioneel |
| Ketenfeiten: Found, Adopted, Recovered | reviewrecords, git en forge, rechtstreeks door lighthouse | eigen; dit is de moat |
| Scoremodel | eigen getypeerde records met beoordelaarssoort, naar het idee van Langfuse en Phoenix | eigen |
| UI | het eigen tabblad | eigen |

Dit is een derde antwoord op [#793](https://github.com/CorneeldH/lighthouse/issues/793), naast "eigen parser" en "agentsview": **native OTel voor nieuwe sessies, en parser of agentsview voor historie en uitval.** Het past ook bij de no-go's van milestone #12 en #14. De collector schrijft naar een bestand en is geen tweede opslag. Lighthouse leest het in en blijft de enige bron.

## AI-impacttools meten adoptie en DORA, en leveren vooral definities

Engineering-analytics meet een andere vraag: hoeveel AI wordt er gebruikt, en wordt het team er sneller of slechter van? **DX** (sinds eind 2025 van Atlassian) meet Utilization, Impact (onder meer change failure rate) en Cost. Daaronder valt het "agent hourly rate": menselijke uren gedeeld door AI-uitgaven ([DX AI Measurement Framework](https://getdx.com/ai-measurement-framework/)). **Faros** classificeert code als mens of AI en noemt AI-regelpercentages een diagnose van lagere orde ([Faros](https://www.faros.ai/blog/lines-of-code-metric-ai-vanity-outcome)). De Community Edition gaf op 9 december 2026 een 404, alleen forks bestaan nog. **Jellyfish, LinearB, Swarmia en Span** zitten in dezelfde hoek, met eigen detectoren voor AI-code. De bronnen daarover zijn grotendeels vendor-materiaal. Allemaal zijn ze SaaS: bron van ideeën, geen kandidaat.

Aan de open kant zitten drie projecten. **Apache DevLake** (Apache-2.0) correleert Copilot-adoptie met DORA in Grafana ([Microsoft DevBlog](https://devblogs.microsoft.com/all-things-azure/measuring-actual-ai-impact-for-engineering-with-apache-devlake/)). **git-ai** schrijft auteurschap per regel als git note en levert per PR agent, model, kosten en rework. **Agent Trace** is een open specificatie (CC BY 4.0) voor attributie per regelbereik, met `model_id`, `tool` en een vrije `metadata`-sleutel. De spec zegt expliciet dat ze niet beoordeelt of AI-bijdragen goed of slecht zijn ([agent-trace.dev](https://agent-trace.dev/)). De GitHub-repo waar de site naar verwijst, gaf op 9 december een 404. **Claude Code analytics** telt bewust conservatief: alleen gemergede PR's met zekere matches, en geaccepteerde regels die later verwijderd worden, worden niet afgetrokken ([Claude Code analytics](https://code.claude.com/docs/en/analytics)).

Voor lighthouse leveren deze tools geen opslag maar **definities**. GitHubs addressed rate is een opgesomde actielijst, beoordeeld bij de merge, met uitsplitsing naar severity en soort. Bugbot gebruikt een LLM-rechter bij de merge met een steekproef bij auteurs. git-ai meet rework binnen een week. DX stelt kosten tegenover tijdwinst. Uit onderzoek komen drie methodelessen, en die zijn het meest direct bruikbaar. Valideer een fix-koppeling met mensen plus een LLM-rechter en rapporteer kappa ([arXiv 2609.26847](https://arxiv.org/abs/2609.26847)). Normaliseer naar churn, omdat verschillen tussen agents in ruwe aantallen dan grotendeels verdwijnen ([arXiv 2601.20109](https://arxiv.org/abs/2601.20109)). Groepeer per repository. Rahman, Begoug en Shihab laten zien dat één ontwerpkeuze het oordeel omdraait: regels als onafhankelijk behandelen of per repository clusteren maakt van 15 op 22 specificaties "agentcode wordt sneller aangepast" 3 op 22 ([arXiv 2611.21784](https://arxiv.org/abs/2611.21784)). Lighthouse, met kleine n, meerdere repo's en een 7-dagenvenster op basis van commitonderwerpen, is precies het soort meting dat zo'n keuze kan omdraaien.

## Overnemen, exporteren en zelf houden

Het principe van de gebruiker is: gebruik wat van anderen is zolang je er niet afhankelijk van wordt. Dat vertaalt zich in vier bakken:

- **Registreren** met wat de harnesses zelf in een open standaard uitsturen.
- **Overnemen** wat een open standaard of definitie is.
- **Exporteren** naar wat open en zelf te hosten is.
- **Zelf houden** wat de keten uniek maakt. Een nieuwe component komt er alleen in als hij bewezen iets toevoegt (tenet G). Daarom begint het exportspoor bij een bestand, niet bij een draaiende backend.

| Bak | Wat | Concreet | Waarom |
|---|---|---|---|
| **Registreren** | native OTel van Claude Code, Codex en OpenCode | lokale collector met `file`-exporter; `lighthouse telemetry collect` leest de OTLP/JSON-bestanden idempotent in, met `source=otel` | multi-harness via een gedocumenteerd contract in plaats van een intern transcriptformaat; levert ook aanroepdetail |
| **Registreren** | koppeling bij de bron | gestarte runs: `--settings` (Claude Code) en `-c otel.*` (Codex) met endpoint, resource-attributen en `TRACEPARENT`; interactief: hooks en `skill_activated` per `session_id` | maakt koppelen via de branch achteraf overbodig; ketenonderdeel als tijdvenster |
| **Registreren** | transcripten als fallback | eigen parser of agentsview voor historie en voor sessies zonder draaiende collector; ontdubbelen op `session_id` | uitval van de collector kost geen data |
| **Overnemen** | OTel GenAI-namen, gepind op semconv-genai v0.1.0 (core v1.45.0) | tokens, model, provider, agentnaam en `gen_ai.evaluation.result` in de exporter; één vertaalbestand | open standaard; churn opvangen op één plek |
| **Overnemen** | VCS-semconv (RC) | `vcs.change.id`, `vcs.change.state`, `vcs.repository.url.full`, `vcs.ref.head.name` | standaardsleutel voor een PR in een export; Claude Code 2.1.337 stuurde ze in de spike niet mee |
| **Overnemen** | scoremodel als idee | elke meting als getypeerd record met naam, type, waarde, beoordelaarssoort (CODE, HUMAN, LLM, AGENT) en idempotente id | Langfuse- en Phoenix-concepten, zonder hun code |
| **Overnemen** | definitie van Adopted aanscherpen | naast het besluit in de lus ook "gerealiseerd bij de merge", naar de actielijst van GitHub | intentie en realisatie apart zichtbaar |
| **Overnemen** | validatie van Recovered | steekproef van met de hand gelabelde PR's, kappa rapporteren, uitsplitsen per repo, normaliseren naar codegrootte | de heuristiek is nooit gevalideerd |
| **Exporteren** | `lighthouse telemetry export` als CLI (tenet H, naast #769) | alleen gesloten trajecten, eenrichting, eerst naar een OTLP/JSON-bestand en daarna optioneel naar een OTLP-endpoint | geen tweede store; elke Collector kan het bestand opnieuw afspelen |
| **Exporteren** | doelen, OSI en zelf te hosten | `grafana/otel-lgtm` (dev), SigNoz (kosten), Langfuse, Opik of Laminar (traces), MLflow na verificatie | geen keuze vastleggen; de export is het contract |
| **Exporteren** | scoreadapters | alleen op verzoek, dun, buiten de kern, per platform | hier komt de lock-in binnen |
| **Aanvullen** | reviewkosten via Codex-OTel | de Codex-reviewer stuurt OTel naar de collector; tokens naar `usage`, bedrag via `prices.toml` | vult het gat `review_costs`; de spike bevestigt tokens, geen bedrag |
| **Aanvullen** | sessiesignalen van agentsview | gezondheidscijfer en friction als score met `source=agentsview`, alleen als agentsview gekoppeld is (#792) | goedkope indicatie per sessie; heuristiek, geen grondwaarheid |
| **Aanvullen** | herkeuring van ingang C als signaal | een heropening door `lighthouse-close-issue` na de merge als vierde herstelsoort (`reopen`) | maakt van Recovered deels echt een AC-signaal |
| **Zelf houden** | `lighthouse.db`, trajectkoppeling, `review-index`, `measure-recovery`, Components, Coverage, het tabblad | ongewijzigd | de keten is de moat; tenet E; no-go's van #12 en #388 |
| **Niet doen** | Phoenix, Braintrust, Logfire of Weave als doel | alleen ideeën lenen | niet-OSI of niet lokaal |
| **Niet doen** | de transcriptparser weggooien | de parser blijft als fallback en voor historie; OTel wordt de eerste bron voor nieuwe sessies | OTel vraagt een draaiende collector; transcripten staan altijd op schijf |
| **Niet doen** | een platform als registratielaag | Langfuse, Opik, Laminar of MLflow niet tussen harness en lighthouse zetten | ze voegen opslag en UI toe, geen registratie; de lock-in zit in hun score-API |

Vier volgordeoverwegingen:

- **Eerst registratie.** Zonder Codex-sessies in de telemetrie heeft de dimensie `harness` één waarde. Dan kunnen explore/exploit-vergelijkingen over harnesses niet beginnen.
- **Valideren vóór exporteren.** Het validatiewerk aan Recovered gaat voor de export. Een export van een ongevalideerde maat verspreidt een getal dat niemand kan controleren.
- **`reopen` is klein.** Die uitbreiding sluit het verschil tussen wat Recovered heet en wat het meet. Tot dan moet de documentatie blijven zeggen dat het een heuristiek is.
- **Milestone #12 sluiten.** Alle items zijn klaar, en de punten onder *Nog niet vastgelegd* in de pitch verwijzen naar gesloten issues (#373, #375). Een eerdere versie van dit rapport noemde een open vraag over retentie; die staat niet in de pitch.

## Voorstel: twee milestones, registratie en scores

De gebruiker deelt het werk op in drie lagen: registratie over meerdere harnesses, scores en indicaties, en de UI. De UI bouwt lighthouse zelf; die is in milestone #12 al gemaakt en volgt de data. De eerste twee lagen moeten open zijn, zodat lighthouse ze kan laten aansluiten op de eigen keten. Dat geeft twee milestones in deze volgorde.

Sinds 10 december 2026 staan beide op GitHub, met issues en blokkaderelaties:

- **A:** [milestone #27](https://github.com/CorneeldH/lighthouse/milestone/27) (*Registratie: elke harness en elk ketenonderdeel via OTel*). De oplossing hieronder staat daar verdeeld over:
  - #793, de bronkeuze;
  - #822, de collector;
  - #821, de ingest;
  - #823, de gestarte runs;
  - #824, de reviewkosten;
  - #825, de omgeving bij `init`;
  - #826, de hook die tijdvensters vastlegt;
  - #827, de fallback.
- **B:** [milestone #28](https://github.com/CorneeldH/lighthouse/milestone/28) (*Scores: getallen die meten wat ze beloven*), met de onderdelen B1 tot en met B6 als #828 tot en met #833.

De appetite van B is daar Large geworden, niet Medium: met de handmatige steekproef van #829 past het niet in drie à vier dagen.

### Milestone A: Registratie via OTel, elke harness en elk ketenonderdeel

**Probleem.** Lighthouse leest alleen transcripten van Claude Code, met een eigen parser van een intern formaat. Codex-sessies, waarin de plan- en specreviews lopen, en OpenCode-sessies ontbreken. Daardoor heeft de dimensie `harness` één waarde en staan de reviewkosten op "niet gemeten". De koppeling aan issue en ketenonderdeel wordt achteraf geraden uit branch en transcript. Aanroepdetail (latency, tools) ontbreekt.

**Appetite.** Large (5-6 dagen).

**Oplossing.**

1. **Spec.** OTel als registratielaag, met collector-opzet, fan-out naar een bestaande backend van de gebruiker, strip- en filterregels, de vertaling per harness op één plek en een gepinde semconv-versie. Dit beantwoordt #793.
2. **Ingest.** `lighthouse telemetry collect` leest OTLP/JSON-bestanden van de collector idempotent in, met `source=otel`. Sessies, usage en kosten komen daaruit: `cost_usd` van Claude Code, tokens met `prices.toml` voor Codex.
3. **Gestarte runs.** Dispatcher en reviewskills geven endpoint, resource-attributen (traject, run, ketenonderdeel) en `TRACEPARENT` mee: via `--settings` aan Claude Code en via `-c otel.*` aan Codex. Een bestaande `OTEL_RESOURCE_ATTRIBUTES` wordt aangevuld, niet vervangen.
4. **Interactieve sessies.** `lighthouse init` zet de OTel-`env` in de settings, samengevoegd met wat de gebruiker al heeft, en `OTEL_LOG_TOOL_DETAILS=1`. Een hook legt per `session_id` de ketenskill en de branch vast, en de telemetrie leidt daaruit tijdvensters per ketenonderdeel af.
5. **Fallback.** Transcripten blijven de bron voor historie en voor sessies zonder collector. Ontdubbelen gaat op `session_id`. Of de parser van lighthouse of agentsview dat doet, volgt uit de spec.

**Risico's.**

- De GenAI-semconv staat op *Development* en breekt; pin de versie.
- Claude Code-traces zijn bèta.
- Een collector die niet draait. De fallback vangt dat op, maar de spec moet zeggen hoe lighthouse dat zichtbaar maakt.
- Persoonsgegevens in de ruwe OTel.

**Definition of Done.**

- Een traject met een Claude Code-lane en een Codex-planreview toont kosten en tokens van beide harnesses, uit OTel.
- Een interactieve sessie met `lighthouse-review-spec` telt als `spec_review` zonder koppeling achteraf.
- Een sessie zonder collector staat er via de fallback, met reden.

**No-go's.**

- Geen tweede opslag: de collector schrijft een bestand, `lighthouse.db` blijft de bron.
- Geen platform als verplichte component.
- Codex, OpenCode en agentsview zijn geen voorwaarde.
- Geen prompts of persoonsgegevens in `lighthouse.db`.

### Milestone B: Scores die beloven wat ze meten

**Probleem.** Recovered heet herstel, maar is een niet-gevalideerde heuristiek op commitonderwerpen. Adopted meet het besluit in de reviewlus, niet wat bij de merge in de code staat. Signalen als het gezondheidscijfer van agentsview, de ontwerpmetingen van #385 en mutatiescores (#620) hebben geen gedeelde vorm in `lighthouse.db`.

**Appetite.** Medium (3-4 dagen).

**Oplossing.**

1. **Getypeerde score-records.** Elk record heeft een naam, een type, een waarde, een beoordelaarssoort (CODE, HUMAN, LLM, AGENT), een bron en een idempotente id, naar het idee van Langfuse en Phoenix. Afnemers zijn Recovered, agentsview-signalen en de trends van #385.
2. **Recovered valideren.** Een met de hand gelabelde steekproef van PR's, met kappa gerapporteerd, uitgesplitst per repo en genormaliseerd naar codegrootte.
3. **`reopen` als vierde herstelsoort.** Een heropening door ingang C van `lighthouse-close-issue` telt mee.
4. **Adopted gerealiseerd.** Naast het besluit ook "verwerkt bij de merge", naar de actielijst van GitHubs addressed rate. Intentie en realisatie staan apart.
5. **Sessiesignalen van agentsview.** Optioneel, als score met `source=agentsview`, op voorwaarde van #792.
6. **Export.** `lighthouse telemetry export` voor gesloten trajecten, als OTLP/JSON-bestand, met `gen_ai.evaluation.result` voor Found, Adopted en Recovered. Dit is het laatste item, omdat valideren vóór exporteren gaat.

**No-go's.**

- Geen score die als poort gaat werken.
- Geen automatische wijziging aan model, skill of configuratie.
- Geen scoreadapter voor een platform in de kern.

### Raakvlakken met bestaande issues

De check is gedaan op 10 december 2026, over de open issues in *Kwaliteitspoorten per taalpack* (#13), *Explore/exploit* (#14) en de backlog zonder milestone, plus de telemetrie-issues in andere milestones.

| Issue | Milestone | Raakvlak | Voorstel |
|---|---|---|---|
| [#793](https://github.com/CorneeldH/lighthouse/issues/793) Bronkeuze telemetrie | backlog | de vraag die milestone A beantwoordt | gedaan: verplaatst naar A, met de spike als comment; #821 en #822 wachten erop |
| [#792](https://github.com/CorneeldH/lighthouse/issues/792) agentsview als optionele integratie | backlog | voorwaarde voor sessiesignalen en eventueel de fallback | backlog houden; B5 wacht erop |
| [#389](https://github.com/CorneeldH/lighthouse/issues/389) Multi-harness, eerste slice | #14 | het eerste criterium ("Codex- of OpenCode-sessie als bron van het traject") is de kern van A | gedaan: #389 wacht op #821 en houdt de dispatcherkeuze, de controlematrix en de escalatie; het comment wijst op de botsing van het tweede criterium met `strategie/S4` |
| [#643](https://github.com/CorneeldH/lighthouse/issues/643) Vergelijking 1, fase 2 | #14 | de primaire uitkomstmaat is "herstel na merge", dus de niet-gevalideerde heuristiek; de variant draait op Codex | comment geplaatst: #829 vóór het besluit, of het besluit vermeldt dat de uitkomstmaat niet gevalideerd is; de Codex-kosten komen uit #824; geen harde blokkade |
| [#168](https://github.com/CorneeldH/lighthouse/issues/168) auto_aanbevolen | #14 | afnemer van de telemetrie | geen wijziging |
| [#769](https://github.com/CorneeldH/lighthouse/issues/769) CLI voor de vijf telemetry-operaties | #25 | `lighthouse telemetry export` hoort in dezelfde commandogroep | B6 volgt de naamgeving van #769 |
| [#723](https://github.com/CorneeldH/lighthouse/issues/723) Reflect leert van terugkerende bevindingen | #24 | brengt roborev-bevindingen in `findings`, waarmee `pr_review` een bron krijgt | geen wijziging; de score-records van B moeten niet botsen met `findings` |
| [#385](https://github.com/CorneeldH/lighthouse/issues/385) Periodieke ontwerpmetingen | #13 | schrijft trends naar `lighthouse.db` "als kwaliteitssignaal voor de telemetrie" | comment geplaatst: het spec van #828 beslist of #385 de score-records gebruikt |
| [#620](https://github.com/CorneeldH/lighthouse/issues/620) Mutatietests | backlog | wacht op Recovered (#377) als maat voor wat ontsnapt | comment geplaatst: na #829 is Recovered de gevalideerde maat die #620 nodig heeft |
| [#796](https://github.com/CorneeldH/lighthouse/issues/796), [#499](https://github.com/CorneeldH/lighthouse/issues/499) | #13 | poorten en ratels, geen telemetrie | geen raakvlak |
| [#103](https://github.com/CorneeldH/lighthouse/issues/103) Kaart per harness | backlog | de OTel-configuratie per harness hoort op die kaart | aanvulling bij A, geen afhankelijkheid |
| milestone [#12](https://github.com/CorneeldH/lighthouse/milestone/12) | — | 19 van 19 items gesloten, milestone nog open | sluiten |

De overige backlog-issues (#810, #795, #774, #741, #621, #580, #563, #501, #439, #347, #316, #181, #158, #77, #73) raken telemetrie niet.

## Conclusie

Het onderzoek verschuift de vraag. "Meet iemand anders dit?" is minder interessant dan "welk deel van wat lighthouse meet, is van lighthouse?". Het antwoord is kleiner dan gedacht, en sterker. Kosten, attributie per model, de addressed rate en fix-koppeling na de merge zijn gemeengoed, en de anderen doen ze soms beter. Wat overblijft is de koppeling van een besluit vóór de code aan een uitkomst na de merge, binnen één traject. Dat bestaat alleen omdat de lighthouse-keten zulke besluiten vastlegt. De telemetrie is dus geen product naast de keten, maar het meetinstrument ervan. Een export die de keten zichtbaar maakt in andermans dashboard versterkt de positie eerder dan dat hij haar weggeeft.

De standaarden zijn er net op tijd, en ze werken in twee richtingen. **Naar binnen** sturen Claude Code, Codex en OpenCode hun OTel naar een lokale collector. De spike toont dat tags en trace-context meekomen, en dat hooks dezelfde `session_id` zien. Daarmee wordt de registratie multi-harness. De koppeling aan de keten wordt vastgelegd op het moment zelf, ook als een sessie interactief begint. **Naar buiten** maken `gen_ai.evaluation.result` en de VCS-conventies een neutrale export mogelijk, ook al tonen de platforms de evaluaties nog niet als score. In beide richtingen blijft `lighthouse.db` de enige bron. Geen platform komt tussen harness en lighthouse.

Wat lighthouse van anderen gebruikt, is dus standaard of forkbaar. OTel en de collector zijn open standaard en open source. agentsview is een optionele MIT-bron voor sessiesignalen. Het scoremodel van Langfuse en Phoenix leent lighthouse als idee, zonder hun code. Wat lighthouse zelf houdt, is wat de moat vormt: de keten, de koppeling en de UI. Eerst komt registratie, zodat `harness` meer dan één waarde krijgt. Daarna volgt een eerlijkheidsslag: Recovered valideren en de AC-herkeuring van ingang C erin opnemen. Pas dan is het getal dat lighthouse naar buiten brengt het getal dat het belooft te zijn.
