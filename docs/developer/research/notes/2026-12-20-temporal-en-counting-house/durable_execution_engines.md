# Durable-execution engines (stand december 2026), met Temporal als middelpunt, beoordeeld voor lighthouse

Peildatum: 2026-12-20. GitHub-cijfers (sterren, licentie, laatste release) zijn op die dag opgehaald met `gh api repos/<repo>` en `gh api repos/<repo>/releases/latest`; de bron-URL is telkens de repo-pagina. Claims die alleen uit een zoeksamenvatting komen en niet op de bronpagina zelf zijn gecontroleerd, staan gemarkeerd met *(zoeksamenvatting)*.

## 1. Temporal in 2026: product, licentie, SDK's, Cloud, Replay 2026, financiering, self-hosting en valkuilen

### Takeaway
Temporal is de marktleider, MIT-gelicenseerd, met een volwassen Go SDK. In 2026 haalde het $550M Series E op ($12,55B waardering). Self-hosting voor productie vraagt Postgres, MySQL of Cassandra. SQLite, ook in `temporal server start-dev` en in de embedded Go-server, is volgens de docs expliciet alleen voor test en ontwikkeling. Determinisme en versionering zijn de bekende pijnpunten.

### Cited Findings

**Product, licentie, versies (GitHub, 2026-12-20)**
- `temporalio/temporal` (server): 25.171 sterren, licentie MIT, laatste release v1.33.0 (2026-12-17) — [GitHub temporalio/temporal](https://github.com/temporalio/temporal)
- `temporalio/cli` (bevat `temporal server start-dev`): MIT, v1.11.0 (2026-12-17), 396 sterren — [GitHub temporalio/cli](https://github.com/temporalio/cli)
- `temporalio/sdk-go`: MIT, v1.53.0 (2026-12-08), 1.015 sterren — [GitHub temporalio/sdk-go](https://github.com/temporalio/sdk-go)

**Replay 2026 (gepubliceerd 6 mei 2026)**
- Serverless Workers: "now in Pre-release" bij Replay. Temporal Cloud start, schaalt en stopt de Workers, met AWS Lambda als eerste platform. — [Temporal blog, Replay 2026 announcements](https://temporal.io/blog/replay-2026-product-announcements)
- Later status: de server-changelog noemt Serverless Workers op AWS Lambda public preview vanaf 3 augustus 2026, en pre-release-entries voor GCP Cloud Run (6 augustus) en AWS Bedrock AgentCore (18 september) *(zoeksamenvatting)* — [Temporal changelog, server](https://temporal.io/changelog/product-area/server)
- Workflow Streams: "Now in Public Preview" — [Temporal blog, Replay 2026](https://temporal.io/blog/replay-2026-product-announcements)
- Standalone Activities: Public Preview voor de Go, Python en .NET SDK's, Pre-release voor Java en TypeScript — [Temporal blog, Replay 2026](https://temporal.io/blog/replay-2026-product-announcements)
- External Payload Storage: Public Preview voor Python en Go — [Temporal blog, Replay 2026](https://temporal.io/blog/replay-2026-product-announcements)
- Worker Versioning: "now Generally Available". Task Queue Priority and Fairness: "now Generally Available" — [Temporal blog, Replay 2026](https://temporal.io/blog/replay-2026-product-announcements)
- Integratie met de OpenAI Agents SDK is GA. Er is ook een Google ADK-integratie, zonder genoemde status — [Temporal blog, Replay 2026](https://temporal.io/blog/replay-2026-product-announcements)
- De Replay-blogpost zegt niets over de OSS-server zelf — [Temporal blog, Replay 2026](https://temporal.io/blog/replay-2026-product-announcements)

**Financiering**
- Series E: $550M bij een waardering van $12,55B, aangekondigd 14 september 2026, geleid door Lightspeed — [Temporal news](https://temporal.io/news/temporal-raises-550m-at-a-12-55b-valuation); [Cooley](https://www.cooley.com/news/coverage/2026/2026-09-14-lightspeed-leads-temporals-$550-million-series-e)
- Bronnen verschillen over de co-leads. SiliconANGLE noemt Wellington Management. Unite.AI noemt Wellington, Goldman Sachs Alternatives Growth Equity en Tiger Global *(zoeksamenvatting)* — [SiliconANGLE](https://siliconangle.com/?p=846820); [Unite.AI](https://www.unite.ai/?p=466302)
- Totaal opgehaald circa $1,2B. Eerder in 2026 was er een Series D van $300M bij $5B (17 februari 2026, geleid door a16z). Pulse2 meldt een annualized revenue run rate boven $250M *(zoeksamenvatting, niet op de bronpagina gecontroleerd)* — [Pulse2](https://pulse2.com/temporal-raises-550-million-series-e-at-12-55-billion-valuation/); [GeekWire](https://www.geekwire.com/2026/temporal-raises-550m-hits-12-55b-valuation-as-agentic-ai-wave-fuels-massive-growth/)

**Temporal Cloud-prijzen**
- Actions vanaf $50 per miljoen ($0,00005 per Action). Het docs-voorbeeld toont staffels van $50, $45 en $40 per miljoen — [Temporal Cloud pricing docs](https://docs.temporal.io/cloud/pricing)
- De pricing-pagina noemt een self-service-ondergrens van $25 per miljoen; grotere korting alleen met een commit *(zoeksamenvatting)* — [temporal.io/pricing](https://temporal.io/pricing)
- Er is $5 gratis gebruik per maand, volgens Temporal circa 100.000 Actions. Een kleine PoC of hobbyproject binnen die credit kost niets *(zoeksamenvatting)* — [Temporal blog, monthly usage credit](https://temporal.io/blog/temporal-cloud-monthly-usage-credit); [Temporal Cloud pricing docs](https://docs.temporal.io/cloud/pricing)
- Een derde partij beweert dat volumekorting alleen geldt op Business, Enterprise en Mission Critical, en dat Pay-As-You-Go altijd $50 per miljoen betaalt. Business kost het hoogste van $500 per maand of 10% van het gebruik. Essentials ($100) is in september 2026 vervangen door Developer-support zonder minimum. Dit spreekt de docs gedeeltelijk tegen en is niet geverifieerd — [DEV, Temporal pricing teardown 2026](https://dev.to/beton/temporal-pricing-teardown-2026-2j11); tegengesproken door [Temporal Cloud pricing docs](https://docs.temporal.io/cloud/pricing) ("Pay-As-You-Go pricing automatically applies volume prices")

**Self-hosting: database en SQLite**
- De ondersteunde productie-persistence is Cassandra 3.11 en 4.0, PostgreSQL 13.18, 14.15, 15.10 en 16.6, en MySQL 5.7 en 8.0. SQLite is alleen bedoeld voor ontwikkeling en test *(zoeksamenvatting)* — [Temporal docs, persistence](https://docs.temporal.io/self-hosted-guide/persistence)
- Visibility: SQLite ≥ 3.31.0 werkt als advanced Visibility store (server ≥ 1.20). Elasticsearch is optioneel en "Recommended for high-volume Visibility workloads". Cassandra-visibility is verwijderd in v1.24 — [Temporal docs, Visibility](https://docs.temporal.io/self-hosted-guide/visibility)
- `temporal server start-dev` draait standaard op een in-memory SQLite. `--db-filename` maakt het persistent. De CLI-docs zeggen dat de dev server niet voor productie bedoeld is — [Temporal CLI server reference](https://docs.temporal.io/cli/server); [Run a development server](https://docs.temporal.io/develop/run-a-development-server)
- De server is in te bedden als Go-library via `go.temporal.io/server/temporal` en `temporal.NewServer()`. Voor SQLite gelden `sqliteschema.SetupSchema()` en `NumHistoryShards: 1`. De docs waarschuwen letterlijk: "Embedded deployments with SQLite are suitable for **testing and development only**." Andere genoemde beperkingen: één writer, geen schaal — [Temporal docs, embedded server](https://docs.temporal.io/self-hosted-guide/embedded-server)
- Forumantwoord van 22 augustus 2025 van gebruiker "maxim", waarschijnlijk CTO Maxim Fateev (niet bevestigd op de pagina): "SQLite can be used from a single process only". Temporal schaalt door processen toe te voegen op één DB — [Temporal community forum](https://community.temporal.io/t/what-are-the-shortcomings-of-running-temporal-with-sqlite-in-production-for-small-scale-use-cases/18257)
- Productie-architectuur volgens concurrent Restate: vier Temporal-services, een externe database en worker-processen (vendorclaim) — [Restate vs Temporal (bijgewerkt 16 december 2026)](https://www.restate.dev/vs/temporal)

**Determinisme en versionering**
- Versionering van lopende workflows gaat via de `patched()`/`deprecatePatch()`-API (laat versietakken achter) of via Worker Versioning ("a whole deployment orchestration system") *(zoeksamenvatting van een concurrent)* — [Weft temporal-comparison](https://raw.githubusercontent.com/stevekinney/weft/HEAD/documentation/architecture/temporal-comparison.md)
- Fowler-artikel (Kiran Prakash, 10 november 2026): replay draait de code tussen stappen opnieuw, dus gewijzigde regels kunnen geschorste runs breken. Op Temporal liep een run in hun test stil door onder de oude regel; op Cloudflare faalde dezelfde check — [martinfowler.com, Long-horizon agents and durable execution](https://martinfowler.com/articles/durable-execution-agents.html)
- Temporal publiceert zelf anti-patterns ("Spooky Stories") en een PDF over deterministische executie — [Temporal blog, Spooky Stories](https://temporal.io/blog/spooky-stories-chilling-temporal-anti-patterns-part-1); [Ensuring deterministic execution (PDF)](https://assets.temporal.io/w/ensuring-deterministic-execution.pdf)

### Inferences
- Voor lighthouse (één host, geen DB-server) is self-hosted Temporal in productie alleen "officieel" met een extra Postgres- of MySQL-proces plus de Temporal-server. Het SQLite-pad (dev server of embedded) werkt technisch, maar valt buiten support. Dat botst met het doel "één Go-binary + één SQLite".
- Temporal Cloud is voor het volume van lighthouse (tientallen runs per dag, enkele activities per run) financieel verwaarloosbaar, mogelijk binnen de $5-credit. Maar het maakt een lokale tool afhankelijk van een SaaS-control plane. De workers (Claude Code-sessies in worktrees) moeten toch lokaal draaien, dus serverless workers helpen niet.
- Workflow Streams en Standalone Activities zijn in 2026 nog preview: geen basis om op te bouwen.

### Gaps
- Geen betrouwbaar cijfer gevonden over geheugen- en CPU-footprint van een minimale self-hosted Temporal-server (single binary `temporal server start-dev` of de vier services).
- De actuele status van Serverless Workers en Workflow Streams in december 2026 (GA of niet) is niet op een primaire pagina gecontroleerd.
- De precieze prijsregels (volumekorting per plan) spreken elkaar tegen tussen docs en een derde partij; niet opgelost.

## 2. Alternatieven: deployment, opslag, licentie, Go-support, momentum

### Takeaway
Het landschap splitst in drie groepen. (a) Server-engines: Temporal, Restate, Inngest, Hatchet. (b) Library-engines op je eigen DB: DBOS, go-workflows. (c) Cloud-native diensten: Cloudflare Workflows, AWS Lambda durable functions en Step Functions, Azure Durable Functions/DTS. Alleen DBOS Go en go-workflows draaien als library in het proces, met SQLite als opslag.

### Cited Findings

**Restate**
- Eén self-contained binary met embedded opslag (RocksDB). Productieclusters draaien meerdere nodes van dezelfde binary. App-code wordt via HTTP aangeroepen (push), zonder worker-pollingloop. Opties: self-host, Restate Cloud of BYOC — [Restate vs Temporal (16 december 2026)](https://www.restate.dev/vs/temporal); [Restate 1.5-aankondiging](https://restate.dev/blog/announcing-restate-1-5)
- Single binary sinds 1.0; HA en clustering kwamen in 1.2 — [Restate 1.0](https://restate.dev/blog/announcing-restate-1.0-restate-cloud-and-our-seed-funding-round); [Restate 1.2](https://restate.dev/blog/announcing-restate-1.2)
- Licentie: Business Source License 1.1, met een Additional Use Grant die alleen een "Public Restate Platform Service" uitsluit (LICENSE-bestand, 2026-12-20) — [GitHub restatedev/restate](https://github.com/restatedev/restate)
- Server: 4.850 sterren, v1.8.2 (2026-12-17). Go SDK `restatedev/sdk-go`: MIT, v1.2.1 (2026-12-10), 71 sterren — [GitHub restatedev/restate](https://github.com/restatedev/restate); [GitHub restatedev/sdk-go](https://github.com/restatedev/sdk-go)
- SDK's: TypeScript, Python, Go, Java, Kotlin, Ruby en Rust — [Restate vs Temporal](https://www.restate.dev/vs/temporal)
- Financiering: seed van $7M (juni 2024). De Restate-site noemt een Series A van $20M; datum en bedrag niet verder gecontroleerd — [TechCrunch 2024](https://techcrunch.com/2024/06/12/restate-raises-7m-for-its-lightweight-workflows-as-code-platform); [restate.dev/cloud](https://www.restate.dev/cloud)
- Vendor-benchmark: 5.922 tegen 148 workflows/s en p99 van 16 ms tegen 566 ms ten opzichte van Temporal (zelf gedraaid door Restate) — [Restate vs Temporal](https://www.restate.dev/vs/temporal)
- Thoughtworks Technology Radar heeft Restate opgenomen (ring niet gecontroleerd) — [Thoughtworks Radar, Restate](https://www.thoughtworks.com/radar/platforms/restate)

**DBOS (Transact Go)**
- Library, geen server. Systeem-DB is Postgres/CockroachDB (`SystemDBPool`) of SQLite (`DatabaseURL` met `sqlite:` of `SQLiteSystemDB *sql.DB`). SQLite vraagt een blank import van `github.com/dbos-inc/dbos-transact-golang/dbos/driver/sqlite`; de driver is pure Go (modernc.org/sqlite), zonder cgo. Standaardpool voor SQLite is 8 connecties — [DBOS Go configuration](https://docs.dbos.dev/golang/reference/configuration)
- Conductor en enterprise-extensies vallen onder een aparte licentie ("DBOS Conductor and Enterprise Extensions Software License") en vragen een key — [DBOS Go configuration](https://docs.dbos.dev/golang/reference/configuration)
- Docs zijn deels inconsistent: de Go programming guide zegt nog "requires a Postgres database" *(zoeksamenvatting)* — [DBOS Go programming guide](https://docs.dbos.dev/golang/programming-guide)
- `dbos-inc/dbos-transact-golang`: MIT, v1.11.0 (2026-12-15), 894 sterren — [GitHub dbos-transact-golang](https://github.com/dbos-inc/dbos-transact-golang)
- De C#-SDK noemt SQLite "first-class production target for small single-host projects"; voor Go niet zo letterlijk gevonden *(zoeksamenvatting)* — [NuGet Dbos.Transact.Sqlite](https://www.nuget.org/packages/Dbos.Transact.Sqlite/)

**Inngest**
- Self-host: één binary, "a single binary that includes all Inngest services" (`inngest start`). Persistence standaard SQLite (`./.inngest/main.db`); queue en state standaard in een in-memory Redis. Postgres en externe Redis zijn nodig voor meer dan één node — [Inngest self-hosting](https://www.inngest.com/docs/self-hosting)
- "Inngest's support team does not guarantee direct support for self-hosted instances." Postgres-data wordt niet automatisch opgeschoond — [Inngest self-hosting](https://www.inngest.com/docs/self-hosting)
- Licentie: server SSPL v1.0 met "Apache 2.0 Future License". 6.145 sterren, v1.58.0 (2026-12-18). Go SDK bestaat (v0.16 genoemd in de docs) — [GitHub inngest/inngest](https://github.com/inngest/inngest); [Inngest self-hosting](https://www.inngest.com/docs/self-hosting)

**Hatchet**
- Platform voor taken, AI-agents en durable workflows. Gebruikt Postgres als durability-laag voor runtime en observability. Load-getest tot 10k taken/s. SDK's: Python, TypeScript, Go en Ruby. Cloud of self-host — [GitHub hatchet-dev/hatchet README](https://github.com/hatchet-dev/hatchet)
- MIT, 8.483 sterren, v0.123.4 (2026-12-07); nog steeds 0.x-versionering — [GitHub hatchet-dev/hatchet](https://github.com/hatchet-dev/hatchet)
- YC W24 — [Launch HN: Hatchet](https://hn.svelte.dev/item/40810986)

**go-workflows (cschleiden)**
- Embedded Go-library, "borrows heavily from Temporal … (Cadence) … DTFx". Backends: in-memory, SQLite, MySQL, PostgreSQL en Redis. Workflows kunnen in hetzelfde proces als de worker starten — [GitHub cschleiden/go-workflows README](https://github.com/cschleiden/go-workflows)
- Aanbevolen SQLite-setup: WAL, `busy_timeout=5000`, `SetMaxOpenConns(1)`, `NewSqliteBackendWithDB` voor een bestaande `*sql.DB` — [go-workflows docs](https://cschleiden.github.io/go-workflows)
- MIT, 543 sterren, v1.4.2 (2026-06-05); laatste push 2026-08-11. Eén maintainer, lager tempo — [GitHub cschleiden/go-workflows](https://github.com/cschleiden/go-workflows)

**Azure Durable Functions / Durable Task**
- `microsoft/durabletask-go`: Apache-2.0, v1.0.0-beta5 (2026-12-08), 316 sterren. De README zegt nu: "DTS is the only supported runtime. This SDK does not include a storage backend." DTS is de beheerde Durable Task Scheduler — [GitHub microsoft/durabletask-go](https://github.com/microsoft/durabletask-go)

**Cloudflare Workflows**
- GA sinds 7 april 2025, met `waitForEvent` toegevoegd bij GA — [Cloudflare blog, Workflows GA](https://blog.cloudflare.com/workflows-ga-production-ready-durable-execution/)
- 10.000 stappen per instance standaard, maximaal 25.000; 1.024 op Workers Free. `step.sleep` telt niet mee. Wachtende instances (`waitForEvent`) tellen niet mee voor concurrency — [Cloudflare Workflows limits](https://developers.cloudflare.com/workflows/reference/limits); [Workers API](https://developers.cloudflare.com/workflows/build/workers-api)
- Python Workflows in open beta sinds 2025-08-22; geen GA gevonden. Geen Go — [Cloudflare Workflows changelog](https://developers.cloudflare.com/workflows/reference/changelog)

**AWS Lambda durable functions**
- Executie kan tot één jaar wachten, zonder compute-kosten tijdens het wachten. Bij hervatten draait de code vanaf het begin en worden voltooide stappen overgeslagen, dus code moet deterministisch zijn — [AWS Lambda durable functions docs](https://docs.aws.amazon.com/lambda/latest/dg/durable-functions.html)
- SDK's gevonden voor JavaScript/TypeScript en Python, plus een Java-snippet. Geen Go-SDK gevonden — [AWS Durable execution SDK](https://docs.aws.amazon.com/lambda/latest/dg/durable-execution-sdk.html); [AWS pause/resume](https://docs.aws.amazon.com/durable-execution/patterns/best-practices/pause-resume/)

### Inferences
- Momentum (sterren, release-tempo, funding): Temporal ≫ Hatchet ≈ Inngest > Restate > DBOS Go > go-workflows > durabletask-go. Alle repos behalve go-workflows hadden in december 2026 nog een release.
- Licentierisico voor intern gebruik is laag bij alle opties. Alleen BSL (Restate) en SSPL (Inngest) beperken het aanbieden als dienst, wat lighthouse niet doet. DBOS en go-workflows zijn MIT.
- Cloudflare, AWS en Azure vallen af voor lighthouse: geen Go-SDK (Cloudflare, AWS), of alleen een beheerde runtime (Azure DTS). Het werk moet bovendien lokaal draaien in git-worktrees met CLI-abonnementen.

### Gaps
- AWS Step Functions (prijs per state transition, limieten) niet onderzocht in deze ronde.
- DBOS-financiering en Inngest- of Hatchet-funding in 2026 niet geverifieerd.
- De exacte Restate Series A (bedrag en datum) niet op een primaire pagina gecontroleerd.

## 3. Wat draait embedded of als één extra proces op één Linux-host naast SQLite, zonder cluster?

### Takeaway
In het proces, op SQLite: DBOS Transact Go (MIT, actief) en go-workflows (MIT, kleiner). Eén extra proces, zonder externe DB: Restate (RocksDB, BSL) en Inngest (SQLite plus in-memory Redis, SSPL, self-host zonder support-garantie). Temporal kan technisch embedded of als één proces op SQLite draaien, maar de docs noemen dat uitdrukkelijk alleen geschikt voor test en ontwikkeling. Hatchet vraagt Postgres.

### Cited Findings
- DBOS Go: SQLite-systeem-DB via `sqlite:`-URL of eigen `*sql.DB`; pure-Go driver, zonder cgo — [DBOS Go configuration](https://docs.dbos.dev/golang/reference/configuration)
- go-workflows: SQLite-backend, ook met een bestaande `*sql.DB`; worker en client in hetzelfde proces — [go-workflows docs](https://cschleiden.github.io/go-workflows); [GitHub README](https://github.com/cschleiden/go-workflows)
- Restate: "self-contained single binary with embedded storage" (RocksDB) — [Restate vs Temporal](https://www.restate.dev/vs/temporal)
- Inngest: single binary; SQLite "does not support scaling beyond a single node" — [Inngest self-hosting](https://www.inngest.com/docs/self-hosting)
- Temporal embedded/dev: "Embedded deployments with SQLite are suitable for testing and development only" — [Temporal embedded server](https://docs.temporal.io/self-hosted-guide/embedded-server); [Temporal CLI server](https://docs.temporal.io/cli/server)
- Hatchet: "uses Postgres as a durability layer" — [GitHub hatchet-dev/hatchet](https://github.com/hatchet-dev/hatchet)
- De concurrent Weft positioneert zich expliciet als durable engine op SQLite zonder externe afhankelijkheden, tegenover Temporal (Postgres, Elasticsearch, meerdere services). Bevooroordeelde bron — [Weft temporal-comparison](https://raw.githubusercontent.com/stevekinney/weft/HEAD/documentation/architecture/temporal-comparison.md)

### Inferences
- Alleen DBOS Go en go-workflows kunnen in dezelfde SQLite-database als lighthouse wonen, als extra tabellen. Lighthouse houdt dan één binary en één DB-bestand. Let op: beide nemen een eigen schema en migraties mee, en go-workflows adviseert `SetMaxOpenConns(1)`. Dat kan botsen met de schrijfpatronen van lighthouse op dezelfde handle; een apart DB-bestand voorkomt dat.
- Een extra proces (Restate of Inngest) introduceert procesbeheer (systemd, upgrades, poorten). Dat is precies de operationele last die de huidige tick-plus-SQLite-loop vermijdt.
- Het kernprobleem van lighthouse past slecht in het durable-execution-model. Een run is een extern proces (een Claude Code- of Codex-sessie) dat uren duurt. In elke engine wordt dat één lange "activity" of "step". Na een crash herstart de engine die activity, maar het hervatten van de sessie zelf (`--resume`, worktree-staat) blijft domeinlogica die lighthouse hoe dan ook moet schrijven. De engine vervangt dus vooral de toestandsmachine en de timers, niet het moeilijke deel.
- De usage brake (abonnementsvensters) is een globale, gedeelde limiet. Temporal Task Queue Priority and Fairness (GA in 2026) en Hatchet-concurrency raken dit, maar vragen in alle gevallen eigen logica voor vensterstanden. Dit is een inferentie, niet onderzocht per engine.

### Gaps
- Geen bron gevonden die DBOS Go of go-workflows op SQLite beschrijft in langdurige productie met runs van uren.
- Niet gecontroleerd of DBOS-queues en `Recv`/`SetEvent` volledig werken op de SQLite-backend van de Go SDK.

## 4. Kritiek, faalverhalen, en durable execution voor lange LLM- en agentloops

### Takeaway
De terugkerende kritiek op Temporal voor kleine teams: operationele complexiteit, een leercurve van weken, determinismefouten bij codewijzigingen en versionering van lopende workflows. Er zijn verhalen over productie-outages door replay-fouten. Voor agentloops is er sterke adoptie (Replit Agent op Temporal, OpenAI Agents SDK-integratie). Het Fowler-artikel waarschuwt: "Durable is not the same as correct."

### Cited Findings
- Een onafhankelijke gids noemt operationele complexiteit het grootste nadeel; ontwikkelaars hebben 2 tot 4 weken nodig om er comfortabel mee te worden *(zoeksamenvatting)* — [HackerNoon, practical guide to Temporal](https://hackernoon.com/a-practical-guide-to-temporal-what-it-does-how-it-compares-and-when-to-use-it)
- Faalverhaal: "One Line, One Outage: Why Temporal's Replay Broke Production (and the Real Fix)", over een `GetVersion`-fix; alleen de titel en tag gezien, de inhoud niet gelezen — [Hashnode](https://hashnode.com/posts/temporal-replay-broke-production-workflow-getversion/69f91ce446610fd60636e7b0)
- HN-commentaren via een mirror. Een team van 15 met een groot bedrijf op Temporal: "determinism sucks, and you have to make everything idempotent in activities". Een ander: werkte prima voor een kleine lokale workflow, maar "when thinking on scaling it, it just didn't make sense for my use case". Thread-context niet bevestigd — [HN-mirror item 48331337](https://remix-hn-clone.vercel.app/item/48331337)
- Fowler/Prakash (10 november 2026). Agents zijn gedistribueerde systemen. Durable execution logt externe stappen en replayt. Grenzen: replay na codewijziging, at-least-once (idempotency keys nodig), niet-geziene uitkomsten, verouderde beslissingen, wake-up-kosten bij lange logs (snapshots of `continue_as_new`), prompt injection. Aanbevelingen: compenserende tools, beslissingen met vervaldatum, regels in code, parallel change voor versies. Gebouwd op Temporal en Cloudflare Workflows; Restate, Inngest en DBOS genoemd. Geen vergelijking met een simpele DB-loop — [martinfowler.com](https://martinfowler.com/articles/durable-execution-agents.html)
- Replit verhuisde de control plane van Replit Agent naar Temporal; elke agent is een eigen Workflow; de migratie duurde circa twee weken; met Workflow Updates en Multi-Region Replication (vendor-casestudy, september 2025) — [Temporal case study, Replit](https://temporal.io/resources/case-studies/replit-uses-temporal-to-power-replit-agent-reliably-at-scale)
- De OpenAI Agents SDK-integratie met Temporal is GA (Replay 2026). Een post uit april 2026 beschrijft een sandbox-agent-extensie die als durable workflow draait — [Temporal blog, Replay 2026](https://temporal.io/blog/replay-2026-product-announcements); [Temporal blog, agentic sandboxes](https://temporal.io/blog/introducing-temporal-and-agentic-sandboxes-openai-agents-sdk)
- Er is geen bewijs gevonden dat OpenAI Codex zelf op Temporal draait. Er is alleen een Replay-sessie "How OpenAI Uses Codex to Change How We Build" — [Replay 2026 schedule](https://replay.temporal.io/schedule/how-openai-uses-codex-to-change-how-we-build)
- Gartner (oktober 2025): durable execution zal agentprestaties bij complexe, lange taken onderscheiden *(zoeksamenvatting, betaalmuur)* — [Gartner](https://www.gartner.com/en/documents/7094332)

### Inferences
- Voor een eenmansproject als lighthouse wegen de genoemde kosten (leercurve, determinismediscipline, versioneren bij elke wijziging van de run-logica) zwaar. Lighthouse wijzigt zijn beslislogica vaak, en `init --upgrade` en releases volgen elkaar snel op. Elke wijziging aan een workflow met lopende runs wordt dan een versioneringsvraag. In een tick-plus-DB-loop is de staat expliciete data en is er geen replay.
- Het tick-model van lighthouse is in wezen een reconcile-loop: lees de wereld (GitHub, DB), beslis, handel idempotent. Dat ontwijkt determinisme- en replayproblemen, maar moet idempotentie en compensatie zelf regelen. Precies die punten (idempotency keys, compenserende acties) noemt Fowler ook bij durable engines als eigen verantwoordelijkheid.

### Gaps
- Geen gedetailleerd post-mortem gevonden van een klein team dat Temporal weer verliet; alleen losse HN-commentaren.
- Geen gepubliceerd voorbeeld gevonden van een orchestrator voor coding-agents (lokale CLI-sessies in worktrees) op een durable engine.

## 5. Saga's/compensaties, idempotentie, human-in-the-loop, timers en audit-historie per engine

### Takeaway
Alle engines bieden duurzame timers en een vorm van wachten op externe events voor dagen tot een jaar. Saga's zijn overal een codepatroon (compensaties zelf schrijven), geen kant-en-klaar primitief in de gevonden bronnen. Idempotentie van externe acties blijft overal de verantwoordelijkheid van de ontwikkelaar.

### Cited Findings
- **Temporal:** Workflow Updates (gebruikt door Replit) voor interactie met lopende workflows. Event-historie maakt replay en audit mogelijk, maar lange logs maken wakker worden duur (`continue_as_new`) — [Replit case study](https://temporal.io/resources/case-studies/replit-uses-temporal-to-power-replit-agent-reliably-at-scale); [martinfowler.com](https://martinfowler.com/articles/durable-execution-agents.html)
- **Temporal:** activities moeten idempotent zijn (HN-ervaring) — [HN-mirror](https://remix-hn-clone.vercel.app/item/48331337)
- **Restate:** duurzame timers. Een handler kan suspenderen zonder levend proces en "including after waits of months" worden hervat. Human-in-the-loop via awakeables of durable promises; per-entiteit-berichten via Virtual Objects. Voltooide stappen komen uit het journal en worden niet opnieuw uitgevoerd — [Restate vs Temporal](https://www.restate.dev/vs/temporal)
- **Inngest:** `waitForEvent` (de Runner hervat bij een matchende expressie) en `cancelOn` voor annulering. Postgres bewaart events, runs en traces zonder automatische opschoning, wat een audit-spoor geeft maar ook groei — [Inngest self-hosting](https://www.inngest.com/docs/self-hosting)
- **Hatchet:** "persists the history of all executions (up to a defined retention period)", met monitoring en replay van gefaalde taken — [GitHub hatchet-dev/hatchet](https://github.com/hatchet-dev/hatchet)
- **Cloudflare Workflows:** `step.waitForEvent`; wachtende instances tellen niet mee voor concurrency; `step.sleep` en `step.sleepUntil` tellen niet mee voor de staplimiet — [Cloudflare limits](https://developers.cloudflare.com/workflows/reference/limits); [Cloudflare blog, GA](https://blog.cloudflare.com/workflows-ga-production-ready-durable-execution/)
- **AWS Lambda durable functions:** wachten tot één jaar zonder compute-kosten. Callbacks (`wait_for_callback`) met bijvoorbeeld een timeout van zeven dagen — [AWS durable functions](https://docs.aws.amazon.com/lambda/latest/dg/durable-functions.html); [AWS Public Sector blog](https://aws.amazon.com/blogs/publicsector/building-resilient-government-workflows-with-aws-lambda-durable-functions/)
- **Azure durabletask-go:** instance-ID-reusebeleid (`DedupeStatuses`) als idempotentie bij het starten; ContinueAsNew; history-streaming per execution-ID — [GitHub microsoft/durabletask-go README](https://github.com/microsoft/durabletask-go)
- **Algemeen (Fowler):** runtimes retryen, maar maken een retry niet veilig. Gebruik idempotency keys die gelijk blijven over retries, en compenserende tools (bijvoorbeeld een order annuleren) voor niet-geziene uitkomsten — [martinfowler.com](https://martinfowler.com/articles/durable-execution-agents.html)

### Inferences
- Voor lighthouse zijn de relevante primitieven: wachten op CI of review (dagen), timers (tick), en "geef terug" of "merge" als vervolgstappen. Die primitieven bestaan in elke engine. Maar lighthouse leest GitHub nu al per tick (pull), dus `waitForEvent` levert pas winst op met webhooks naar een lokaal proces. Dat vraagt een publiek bereikbaar endpoint, wat de single-host-opzet ingewikkelder maakt.
- Audit: de huidige SQLite-staat van lighthouse kan dezelfde audit-trail leveren als een tabel met events. Engines bieden dit standaard met UI (Temporal Web UI, Hatchet, Inngest-dashboard), wat de belangrijkste "gratis" winst zou zijn.

### Gaps
- Geen primaire bron gelezen over saga- of compensatie-API's in Temporal Go, DBOS Go of go-workflows. Ze worden meestal als codepatroon beschreven, maar dat is niet geverifieerd.
- Signals en events in go-workflows en `Recv`/`SetEvent` in DBOS Go zijn niet in hun docs gecontroleerd.
- AWS Step Functions (`waitForTaskToken`, prijs per transitie) niet onderzocht.
