# Agents op Temporal en andere durable-execution-engines (stand december 2026)

Peildatum: 2026-12-20. Oudere feiten dragen hun datum. Bijna alle bronnen over Temporal zijn van Temporal zelf (blog, docs, case studies). Lees ze dus als vendorclaims, tenzij anders vermeld.

## 1. OpenAI Agents SDK + Temporal, en draait Codex op Temporal?

### Takeaway
De integratie van de OpenAI Agents SDK met Temporal draait de agent-loop in een Workflow en elke modelcall als Activity. Ze kwam in public preview op 2025-07-30 en is GA sinds 2026 (Python en TypeScript). Dat Codex op Temporal draait, staat alleen in een Temporal-blog met een citaat van een Codex-engineer (mei 2025). OpenAI zelf heeft dat nergens gepubliceerd.

### Cited Findings
- Public preview van de integratie aangekondigd op 2025-07-30 — [Temporal blog](https://temporal.io/blog/announcing-openai-agents-sdk-integration); [BusinessWire 2025-07-30](https://www.businesswire.com/news/home/20250730783559/en)
- Een zoekresultaat met een snippet van de Temporal-blog noemt GA voor Python per 2026-03-23. Die datum heb ik niet zelf op de pagina gelezen — [Temporal blog](https://temporal.io/blog/announcing-openai-agents-sdk-integration)
- Replay 2026 (blog van 2026-05-06): "the general integration with the OpenAI Agents SDK is now Generally Available". Sandbox-support in de Python SDK is aangekondigd zonder status — [Temporal: Replay 2026 product announcements](https://temporal.io/blog/replay-2026-product-announcements)
- Blog van 2026-10-30 noemt de integratie GA voor Python (`temporalio-openai-agents`) en TypeScript (`@temporalio/openai-agents`). De integraties staan nu in de repo `temporalio/ai-integrations` — [Temporal: AI framework integrations](https://temporal.io/blog/ai-framework-integrations)
- Werking volgens de docs:
  - De agent-loop, de toolselectie en handoffs draaien in de Workflow. Modelcalls zijn Activities: die retryen durable en worden bij replay niet herhaald.
  - I/O-tools worden Activities via `activity_as_tool()`. Een inline `@function_tool` draait in de Workflow en moet deterministisch zijn.
  - `LocalShellTool` en `ComputerTool` worden niet ondersteund.
  — [Temporal docs: OpenAI Agents SDK integration](https://docs.temporal.io/develop/python/integrations/openai-agents)
- Human-in-the-loop: een `HostedMCPTool` met `require_approval` roept `on_approval_request` aan in de Workflow-context. Die callback kan wachten op een Signal of Update van buiten — [Temporal docs](https://docs.temporal.io/develop/python/integrations/openai-agents)
- MCP: elke MCP-operatie is een Activity. De MCP-server zelf valt buiten de durability. `factory_argument` komt in de Workflow-history en mag dus geen secrets bevatten — [Temporal docs](https://docs.temporal.io/develop/python/integrations/openai-agents)
- Sandbox (pre-release): een `SandboxAgent` krijgt shell en filesystem, en elke sandbox-operatie is een eigen Activity. Verdwijnt de sandbox van de Worker, dan volgt een niet-retrybare `SandboxLost`. Voor productie adviseert de doc een remote client zoals Daytona of E2B. Public preview van de sandbox-integratie per 2026-04-16 — [Temporal docs](https://docs.temporal.io/develop/python/integrations/openai-agents); [Temporal changelog](https://temporal.io/changelog/openai-agents-sdk-sandbox-integration-public-preview)
- Versies en eisen volgens de docs:
  - Versie 1.0.0 verhuist de integratie naar het pakket `temporalio-openai-agents` (import `temporalio.openai_agents`).
  - Vanaf 2.0.0 zijn er breaking changes.
  - De integratie vereist Python 3.11+ en Temporal Python SDK 1.36.0+.
  - Een eerdere zoeksnippet noemde Python 3.10+ en SDK 1.33.0+. De docs zijn dus inmiddels opgehoogd.
  — [Temporal docs](https://docs.temporal.io/develop/python/integrations/openai-agents)
- Codex op Temporal: "Temporal is a critical part of the infrastructure powering Codex, responsible for executing our core control flows." Het citaat is van Will Wang (SWE, Codex). Het staat in een Temporal-blog van 2025-05-17 — [Temporal: Improving our Java SDK with Codex](https://temporal.io/blog/improving-java-sdk-codex-openai)
- Een ZenML-samenvatting van Temporal-materiaal noemt "OpenAI (Codex on the web)" als gebruiker. Dat is een secundaire bron — [ZenML LLMOps database](https://www.zenml.io/llmops-database/building-reliable-production-ai-agents-with-durable-execution-infrastructure)
- a16z noemt OpenAI, Replit, Lovable, Abridge en Anthropic als bedrijven die op Temporal leunen. Dit staat in de aankondiging van de Series D — [a16z: Investing in Temporal](https://a16z.com/announcement/investing-in-temporal/)

### Inferences
- Het integratiepatroon is "het framework houdt zijn programmeermodel, Temporal maakt model- en toolcalls tot Activities". De unit of work is één agent-run (een Workflow), niet een issue of een PR.
- `LocalShellTool` wordt niet ondersteund. Daarom is de integratie niet bedoeld om een lokale coding-CLI in een werkmap te draaien. Sandboxes zijn het antwoord voor code-executie, en die zijn pas sinds 2026 in preview.
- Codex-cloud gebruikt Temporal voor de "core control flows" (taakorkestratie). Dat zegt niets over hoe de agent-loop zelf gebouwd is.

### Gaps
- Geen primaire OpenAI-bron (engineering-blog of docs) gevonden die bevestigt dat Codex op Temporal draait. Het enige citaat staat op temporal.io.
- De exacte GA-datum (2026-03-23) heb ik niet op de bronpagina zelf gelezen, alleen in een zoeksnippet.
- Ik heb niet nagegaan of andere OpenAI-infrastructuur (ChatGPT agent, Operator) op Temporal draait.

## 2. Temporal's eigen AI- en agentaanbod in 2026; Replay 2026; klanten

### Takeaway
Temporal profileert zich in 2026 als "durable execution for AI" (Series D: $300M bij $5B, februari 2026). Het aanbod bestaat uit zes onderdelen:
- framework-integraties (GA, oktober 2026);
- een Claude Agent SDK-integratie (pre-release);
- de experimentele Temporal Agent Kit/Harness (augustus 2026);
- een Sandbox Orchestration Harness (mei 2026);
- Workflow Streams en Serverless Workers (Replay, mei 2026);
- een AI Partner Ecosystem (november 2026).

Replit is de best gedocumenteerde agentklant. Bij Lovable gaat het volgens Temporal om billing, niet om de agent zelf.

### Cited Findings
- Series D van $300M bij een waardering van $5B, februari 2026 — [BusinessWire 2026-02-17](https://www.businesswire.com/news/home/20260217453156/en); [a16z](https://a16z.com/announcement/investing-in-temporal/)
- Replay 2026 werd gehouden in San Francisco, begin mei 2026. De productblog is van 2026-05-06. Aankondigingen relevant voor agents:
  - Serverless Workers, eerst op AWS Lambda (Pre-release).
  - Standalone Activities (Public Preview voor Go, Python en .NET).
  - Workflow Streams: durable streaming van LLM-tokenbatches op basis van Signals en Updates (Public Preview).
  - External Payload Storage (Public Preview).
  - Een Google ADK-integratie.
  - GA van de OpenAI Agents SDK-integratie, plus sandbox-support.
  - Het AI Partner Ecosystem.
  - AWS AI Competency in de categorie Agentic AI.
  - Worker Versioning en Task Queue Priority & Fairness werden GA.
  — [Temporal: Replay 2026 product announcements](https://temporal.io/blog/replay-2026-product-announcements)
- In die Replay-blog worden geen klanten genoemd. De blog noemt ook geen Claude Agent SDK, Pydantic AI, Vercel AI SDK of LangGraph — [Temporal](https://temporal.io/blog/replay-2026-product-announcements)
- GA-integraties per 2026-10-30:
  - Google ADK (Python, Go, TS)
  - OpenAI Agents SDK (Python, TS)
  - AWS Strands (Python, TS)
  - LangGraph (Python)
  - LangSmith (Python, TS)
  - Vercel AI SDK (TS)
  - Gemini SDK (Python)

  Pydantic AI, Mastra en Braintrust zijn integraties die partners bouwen — [Temporal: AI framework integrations](https://temporal.io/blog/ai-framework-integrations)
- Claude Agent SDK-integratie (Python, pre-release, docs bijgewerkt op 2026-12-08):
  - `TemporalClaudeSDKClient` draait in een Workflow. Custom tools, hooks en `can_use_tool` draaien in de Workflow en moeten deterministisch zijn.
  - De Worker start Claude Code standaard als subprocess. De communicatie loopt via Activities (`TemporalTransport`).
  - Per private Worker zijn er standaard tot 10 connecties.
  - `can_use_tool` heeft geen tijdslimiet en kan wachten op menselijke goedkeuring via een Signal of Update.
  - Ingebouwde sandboxing is er niet. Een sample draait Claude Code in een Docker-sandbox.
  - Waarschuwing: "Because Claude Code repeats interrupted turns, tools, hooks, and approval requests may run more than once."
  — [Temporal docs: Claude Agent SDK integration](https://docs.temporal.io/develop/python/integrations/claude-agent-sdk)
- Temporal Agent Kit / "Temporal Agent Harness":
  - Geplaatst op 2026-08-20 en bijgewerkt op 2026-12-15. Status: experimenteel, "Earlier than public preview", een Temporal Labs-project.
  - Het is een "outer harness" om een "inner harness" heen. De inner harness is een agent-SDK: OpenAI Agents SDK, PydanticAI of Gemini.
  - Elke agent is een Workflow.
  - Functies: tool-call-approvals via een gelaagde policy-laag, turns, typed operations en agent-compositie, Code Mode met durable sandboxes, callback-tools en een AgentEvent-stream voor audit en eval.
  - Claude Code en Codex worden alleen als contrast genoemd ("full-featured harnesses"), niet als ondersteunde runtime.
  — [Temporal blog](https://temporal.io/blog/temporal-agent-harness-durable-agent-infrastructure); [repo temporal-community/temporal-agent-kit](https://github.com/temporal-community/temporal-agent-kit)
- Sandbox Orchestration Harness:
  - Een communityproject: Code Exchange op 2026-05-01, blog op 2026-05-07, Go-samples.
  - Het koppelt het provisionen, persisteren en opruimen van sandboxes aan de lifecycle van een agent-Workflow.
  — [Temporal blog](https://temporal.io/blog/temporal-sandbox-orchestration-harness-the-missing-layer-for-running-agents); [Code Exchange](https://temporal.io/code-exchange/temporal-sandbox-orchestration-harness)
- AI Partner Ecosystem (blog van 2026-11-19), met per partner de rol:
  - NVIDIA: NeMo Relay en OpenShell voor governance en sandboxes.
  - Google Cloud: ADK, en Serverless Workers op Cloud Run.
  - AWS: Strands, Lambda, en Bedrock AgentCore Runtime.
  - Cursor: een Temporal-plugin voor de coding-agent.
  - Lovable: "runs usage metering and billing on Temporal".
  - Modal: sandboxes via de Sandbox Orchestration Harness.
  - Braintrust, Langfuse en Arize: observability.
  - OpenRouter, MongoDB en Databricks.
  — [Temporal: AI partner ecosystem](https://temporal.io/blog/temporal-ai-partner-ecosystem)
- temporal.io/ai:
  - Positionering: "orchestrator for AI applications".
  - Een ai-cookbook met recepten: hello-world LLM, agentic loop met tool calling, en MCP ("durable tools").
  - Logo's: OpenAI, Lovable, GitLab, Snap, Netflix, Cloudflare en Abridge.
  - Case studies: ZoomInfo (multi-agent) en Retool (Agents-product gebouwd op Temporal).
  — [Temporal AI](https://temporal.io/ai)
- Temporal Developer Skill/plugin voor coding-agents. Die leert de agent correcte Temporal-code schrijven: determinisme, Activities en retries — [Temporal blog](https://temporal.io/blog/introducing-temporal-developer-skill); [docs: Develop with AI](https://docs.temporal.io/with-ai)
- Replit (case study van 2025-09-15):
  - Elke agent is een eigen Workflow. Een unieke Workflow-ID zorgt voor één actieve agent per user-sessie. Temporal is het "control plane" van Replit Agent.
  - Workflow Updates voor tussentijdse interactie, zoals een consent-bericht.
  - Ook deployments, checkpoints en de domein-lifecycle draaien op Temporal.
  - Migratie in november 2024, "a couple of weeks".
  - Multi-Region Replication voorkwam een incident.
  - Geen schaalcijfers.
  — [Temporal case study: Replit](https://temporal.io/resources/case-studies/replit-uses-temporal-to-power-replit-agent-reliably-at-scale)
- Andere AI-klanten in de case-study-index:
  - Strada (verzekeringsagents).
  - StackAI: het faalpercentage van indexering daalde van 20% naar onder 0,1%.

  Dit heb ik alleen via een zoeksnippet gezien — [Temporal case studies](https://temporal.io/resources/case-studies)
- Macroscope (een talk uit 2026):
  - Elke feature is een Temporal-workflow. Check runs zijn state machines. Grote PR's worden uitgewaaierd over child workflows.
  - Murmur draait vloten coding-agents (Claude Code, Codex, bring-your-own-key) in VM's.
  - VM-lifecycle-workflows staan los van de agent-workflows. Idle agents die op review of CI wachten, krijgen hun VM uitgezet.
  - De VM-laag is untrusted: een Temporal Proxy staat ervoor, met JWT's per worker en task queue.
  - Zelf gerapporteerd: "32x productivity" en ~40% van de PR's auto-approved.
  — [ZenML samenvatting](https://www.zenml.io/llmops-database/orchestrating-fleet-scale-ai-coding-agents-with-temporal-workflows); [originele video](https://www.youtube.com/watch?v=iv3kfcXFS7w)

### Inferences
- Temporal verkoopt geen agentproduct maar infrastructuur. Daarbovenop bouwt het een laag adapters (integraties) en experimentele "outer harness"-bouwstenen: Agent Kit en de Sandbox Harness. Het eigen agentaanbod blijft onder public preview.
- Bij de klantclaims moet je drie dingen uit elkaar houden:
  - Replit: control plane van de agent, goed gedocumenteerd.
  - OpenAI Codex: control flows, één citaat.
  - Lovable: billing, geen agent-loop.

  Logo's en "relies on Temporal" zeggen niet wélk deel op Temporal draait.

### Gaps
- Geen Lovable-case study of engineering-blog gevonden die agentgebruik op Temporal beschrijft. Alleen billing en metering zijn genoemd.
- Over Cursor heb ik niets gevonden dat zegt dat Cursor's eigen agents op Temporal draaien. Wel een plugin in Cursor's marketplace.
- Het volledige Replay 2026-schema (talks over agents) heb ik niet doorgelopen. Er was een talk "How OpenAI uses Codex to change how we build" (Replay 2025), maar die heb ik niet bekeken — [Temporal](https://temporal.io/resources/replay/how-openai-uses-codex-to-change-how-we-build)
- Ik vond geen onafhankelijke adoptiecijfers voor Agent Kit of de Sandbox Harness.

## 3. Andere agentframeworks met een durable-execution-backend

### Takeaway
Alle onderzochte frameworks zijn algemene agent-backends: model- en toolcalls worden durable stappen, met human-in-the-loop via wacht-op-event. Geen ervan is zelf een coding-agent-orchestrator. Pydantic AI is het meest backend-agnostisch: tien engines.

### Cited Findings
- Pydantic AI: durable execution via Temporal, DBOS, Prefect, Restate, Hatchet, AWS Lambda, Absurd, pgtask, Azure Durable Task en Apache Airflow. Een agent gebruikt één engine.
  - Modelrequests worden durable units. Function tools draaien meestal als activity of step, behalve bij DBOS.
  - Citaat: "a restarted run replays the completed ones from the journal and retries the one in flight".
  — [Pydantic AI docs: durable execution](https://pydantic.dev/docs/ai/integrations/durable_execution/overview/)
- LangGraph:
  - Durability vereist een checkpointer. LangGraph checkpoint per super-step.
  - Side effects moeten in tasks.
  - In-memory savers verliezen alles bij een herstart. Productie vraagt bijvoorbeeld PostgresSaver.
  - Er is een Temporal-integratie voor LangGraph (Python), GA in oktober 2026.
  — [LangGraph docs: durable execution](https://docs.langchain.com/oss/python/langgraph/durable-execution); [checkpointers](https://docs.langchain.com/oss/langgraph/checkpointers); [Temporal](https://temporal.io/blog/ai-framework-integrations)
- Vercel Workflow (WDK):
  - Beta sinds oktober 2025, nu GA. Volgens Vercel: >100M runs, >500M steps en >1.500 klanten.
  - Een secundaire bron dateert de GA op april 2026. Dat heb ik niet bij Vercel zelf bevestigd.
  - AI SDK 7 vervangt `DurableAgent` door `WorkflowAgent` (`@ai-sdk/workflow`).
  — [Vercel blog](https://vercel.com/blog/a-new-programming-model-for-durable-execution); [AI SDK docs](https://ai-sdk.dev/docs/reference/ai-sdk-workflow); [Vercel KB migratie](https://vercel.com/kb/guide/durableagent-to-workflowagent)
- Een vergelijkingsblog noemt voor Vercel Workflow limieten van 25.000 events en 10.000 steps per run (Node.js). Een andere bron spreekt dat tegen ("no limit"). Niet geverifieerd — [startupik](https://startupik.com/durable-execution-engine-ai-agents/); [rework](https://resources.rework.com/tools/ai-data-infra/best-durable-execution-platforms-for-ai-agents-2026)
- Inngest AgentKit (TypeScript):
  - Agents en netwerken van agents met een router.
  - Modelcalls via `step.ai`, side effects via `step.run`, human-in-the-loop via `step.waitForEvent`.
  - Mastra heeft `createInngestAgent()`.
  — [Inngest: Durable Agents](https://www.inngest.com/docs/learn/durable-agents); [AgentKit](https://agentkit.inngest.com/); [Mastra](https://mastra.ai/reference/agents/inngest-agent)
- Restate:
  - Draait een agent in een Restate-handler en maakt model- en toolcalls durable steps.
  - Integraties met Vercel AI SDK (blog november 2025), OpenAI Agents SDK, Google ADK, Pydantic AI en LangChain.
  - Patronen: saga-rollback, parallelle tools en streaming.
  — [Restate docs: AI](https://docs.restate.dev/ai); [Restate use case AI agents](https://docs.restate.dev/use-cases/ai-agents); [Restate blog Vercel](https://restate.dev/blog/building-durable-agents-with-vercel-and-restate); [ai-examples](https://github.com/restatedev/ai-examples)
- DBOS: geen server. Workflow-state wordt gecheckpoint in je eigen Postgres. Pydantic AI kent `DBOSDurability`/DBOSAgent. Secundaire bron plus de Pydantic-docs — [startupik](https://startupik.com/durable-execution-engine-ai-agents/); [Pydantic AI docs](https://pydantic.dev/docs/ai/integrations/durable_execution/overview/)
- Cloudflare:
  - Agents SDK: elke agent is een Durable Object met eigen SQLite. "Fibers" checkpointen werk (`stash()`, `onFiberRecovered`).
  - Cloudflare Workflows: `step.do()` persisteert stapresultaten. Er is een gids "durable agents".
  - Project Think: primitieven voor long-running agents, waaronder sub-agents en sandboxed code execution.
  — [Cloudflare Workflows: durable agents](https://developers.cloudflare.com/workflows/get-started/durable-agents); [Cloudflare Agents](https://www.cloudflare.com/products/agents/); [Agents changelog](https://developers.cloudflare.com/changelog/product/agents/)

### Inferences
- Indeling:
  - (b) Algemene agent-runtimes en frameworks: Pydantic AI, LangGraph, Inngest AgentKit, Vercel WorkflowAgent, Cloudflare Agents SDK, de Restate-integraties en Temporal Agent Kit.
  - (a) Durable-execution-infra: Temporal, Restate, DBOS, Inngest, Vercel Workflow, Cloudflare Workflows en Hatchet.
- Geen van deze frameworks heeft issue → branch → PR → merge als unit of work. Wat je hier "SDLC" noemt, moet je zelf bovenop bouwen.

### Gaps
- Ik vond geen DBOS-eigen agentproduct, alleen de Pydantic-integratie. De DBOS-docs heb ik niet direct geraadpleegd.
- Exacte GA-data voor Vercel Workflow en Cloudflare Agents/Project Think zijn niet geverifieerd.

## 4. Bouwt iemand coding-agent-/SDLC-orchestratie op Temporal?

### Takeaway
Ja, maar weinig en vooral klein. Commercieel: Macroscope/Murmur (vlootorkestratie van Claude Code en Codex in VM's) en de control planes van Replit Agent en Codex-cloud. Open source: een paar kleine projecten (eborden/logseq-mcp-server-orchestrator, npow/sagaflow). Temporal levert zelf een Claude Agent SDK-integratie (pre-release), die Claude Code als subprocess van een Worker draait. De meeste issue→PR-dispatchers (orch, Baton, cezar, ProPR, Gas Town) gebruiken géén Temporal.

### Cited Findings
- eborden/logseq-mcp-server, plan #625 "Temporal orchestrator for the issue-to-PR loop (v1)":
  - Geopend op 2026-10-17, gesloten op 2026-10-19, met 7 sub-issues.
  - Workflow-ID = issuenummer, en dat is meteen de claim.
  - Elke Claude-sessie (implementer, reviewer, fixer) is een Activity (`runClaudeSession`, idempotent en begrensd). `gh`-calls zijn ook Activities.
  - Maintainer-approval loopt via een Signal.
  - TypeScript, met `temporal server start-dev` op SQLite.
  - Expliciete non-goals: nooit mergen, geen host-queue, geen scheduler.
  - Motivatie: "No durable record of runs", "Gates are prose a model can skip".
  - Exit-criterium: een gekilde worker verliest de run niet en start geen tweede sessie of PR.
  — [GitHub issue #625](https://github.com/eborden/logseq-mcp-server/issues/625); [sub-issue #629](https://github.com/eborden/logseq-mcp-server/issues/629)
- npow/sagaflow: MIT, Python, "durable agent workflows that outlive your session". Getagd met temporal, claude-code en durable-execution. Alleen via een ecosyste.ms-vermelding gezien — [awesome.ecosyste.ms](https://awesome.ecosyste.ms/projects/github.com%2Fnpow%2Fsagaflow)
- Macroscope/Murmur:
  - Agents plannen, schrijven code, openen PR's, reageren op review en CI, en itereren tot de PR merge-ready is ("We open a task, we go away").
  - Gebouwd op Temporal-workflows.
  - Via MCP kan een lokale Claude-sessie taken uitwaaieren.
  — [ZenML](https://www.zenml.io/llmops-database/orchestrating-fleet-scale-ai-coding-agents-with-temporal-workflows)
- Temporal Claude Agent SDK-integratie: Claude Code draait als subprocess van een Worker, en hooks en `can_use_tool` zijn durable in de Workflow (zie §2) — [Temporal docs](https://docs.temporal.io/develop/python/integrations/claude-agent-sdk)
- Issue→PR-orchestrators zonder Temporal:
  - kninetimmy/orch: issue, worktree, PR, reviewer-agent, CI en menselijke merge-approval; ondersteunt Claude Code, Codex en OpenCode.
  - open-mercato/cezar: agent-steps en shell-checks in een worktree, met een draft-PR.
  - mraza007/baton: pollt issues en draait Claude Code in worktrees.
  — [orch](https://github.com/kninetimmy/orch); [cezar](https://github.com/open-mercato/cezar); [Augment: 9 open-source orchestrators](https://www.augmentcode.com/tools/open-source-agent-orchestrators); [awesome-agent-orchestrators](https://github.com/andyrewlee/awesome-agent-orchestrators)
- Gas Town (Steve Yegge, 2026):
  - Een open-source orchestrator voor Claude Code, Codex en Gemini, met Beads als persistente werkadministratie (oktober 2025).
  - De backend verhuisde naar Dolt. Er is een hosted versie via Kilo.
  - Geen Temporal.
  — [The New Stack](https://thenewstack.io/steve-yegges-ai-agent-orchestration-project-gas-town-comes-to-the-cloud-and-brings-the-wasteland-with-it/); [SE Daily 2026-02-12](https://softwareengineeringdaily.com/2026/02/12/gas-town-beads-and-the-rise-of-agentic-development-with-steve-yegge/); [Maggie Appleton](https://maggieappleton.com/gastown)
- Wheelhouse: volgens één bron zei Yegge in augustus 2026 dat zijn Gas Town-workflow mislukt was. Hij zou zijn overgestapt op Wheelhouse, een privé-harness voor zijn game Wyvern. Dit is dun gesourcet — [AI Engineer: Gas Town org-pagina](https://www.ai.engineer/orgs/gas-town)

### Inferences
- Het logseq-plan lijkt sterk op lighthouse:
  - per issue één run;
  - CLI-sessie als bounded en idempotente stap;
  - menselijke goedkeuring als gate;
  - geen auto-merge.

  Het verschil: daar levert Temporal de durability en dedup (de Workflow-ID als claim). In lighthouse doet een eigen dispatcher dat.
- Het lastige punt bij "Claude Code als Temporal-Activity": een CLI-sessie is lang, stateful in een werkmap en niet deterministisch. Temporal waarschuwt zelf dat turns, tools en hooks dubbel kunnen draaien. Dan ligt idempotentie bij de gates en de git-operaties, niet bij de engine.
- Commerciële spelers op Temporal (Replit, Codex-cloud, Murmur) bouwen een control plane voor vloten sandboxes of VM's. Dat is een andere schaal en een ander trust-model dan een lokale dispatcher op de eigen machine van één developer.

### Gaps
- Geen productieklare open-source "software factory" op Temporal gevonden met gates, een usage-rem en deterministische merges zoals in lighthouse.
- De inhoud en activiteit van npow/sagaflow heb ik niet zelf geverifieerd.
- Over Wheelhouse heb ik niets technisch gevonden, en geen onafhankelijke bevestiging.

## 5. Productcategorie-analyse: taxonomie

### Takeaway
Er zijn vier lagen die vaak onder één noemer "agent orchestration" vallen. Ze verschillen in koper, unit of work, state-model en trust-model. Temporal en vergelijkbare engines zijn laag (a). Frameworks met een durable backend zijn (b). Counting House-achtige casework is (c). Lighthouse, Gas Town en Murmur zijn (d). Een (d)-product kan (a) als onderlaag gebruiken, zoals Murmur en het logseq-plan doen. Het is zelf geen (a) of (b).

### Cited Findings
- Durable-execution-infra (a):
  - Temporal positioneert zich als "orchestrator for AI applications" en levert Workflows, Activities, Signals en Updates, retries en Worker Versioning — [Temporal AI](https://temporal.io/ai); [Replay 2026](https://temporal.io/blog/replay-2026-product-announcements)
  - Restate, DBOS, Inngest, Vercel Workflow en Cloudflare Workflows bieden hetzelfde primitief met verschillende ops-modellen: een serverbinary, alleen Postgres, of managed/serverless — [startupik](https://startupik.com/durable-execution-engine-ai-agents/); [Cloudflare](https://developers.cloudflare.com/workflows/get-started/durable-agents)
- Frameworks met durability (b): het programmeermodel blijft, de engine journalt model- en toolcalls — [Pydantic AI](https://pydantic.dev/docs/ai/integrations/durable_execution/overview/); [Temporal integraties](https://temporal.io/blog/ai-framework-integrations); [Temporal Agent Kit](https://temporal.io/blog/temporal-agent-harness-durable-agent-infrastructure)
- Enterprise- en casework-richting (c):
  - Partnervoorbeelden in Temporal's ecosystem: Databricks Lakebase slaat "case evidence and review decisions" op. NVIDIA NeMo Relay en OpenShell doen "policy-based governance".
  - Agent Kit heeft gelaagde approval-policies en een AgentEvent-stream voor audit en eval.
  — [Temporal partner ecosystem](https://temporal.io/blog/temporal-ai-partner-ecosystem); [Agent Kit](https://temporal.io/blog/temporal-agent-harness-durable-agent-infrastructure)
- SDLC-factories en dispatchers (d): de unit is een issue of taak, en het resultaat is een PR. Gates zijn review, CI en menselijke approval. Isolatie loopt via een worktree, container of VM — [Murmur/ZenML](https://www.zenml.io/llmops-database/orchestrating-fleet-scale-ai-coding-agents-with-temporal-workflows); [logseq #625](https://github.com/eborden/logseq-mcp-server/issues/625); [orch](https://github.com/kninetimmy/orch); [Gas Town](https://thenewstack.io/steve-yegges-ai-agent-orchestration-project-gas-town-comes-to-the-cloud-and-brings-the-wasteland-with-it/)

### Inferences
Taxonomie, afgeleid uit de bronnen hierboven. Het is een synthese, geen bronclaim.

| | (a) Durable-execution-infra | (b) Agent-runtime/-framework met durability | (c) Agent-on-rails / casework (Counting House-patroon) | (d) SDLC software factory / coding-agent-dispatcher |
|---|---|---|---|---|
| Voorbeelden | Temporal (Cloud), Restate, DBOS, Inngest, Vercel Workflow, Cloudflare Workflows/Durable Objects, Hatchet | OpenAI Agents SDK + Temporal, Pydantic AI (10 backends), LangGraph + checkpointer, Inngest AgentKit, Vercel WorkflowAgent, Cloudflare Agents SDK, Temporal Agent Kit | Backoffice-flows (claims, KYC, billing), Temporal-partnerarchitecturen (Databricks case evidence, NeMo governance) | lighthouse, Gas Town, Murmur (Macroscope), Codex-cloud en Replit Agent (control plane), orch/Baton/cezar, logseq-orchestrator |
| Koper | Platform- en backend-engineering | Applicatieteams die een agent in een product bouwen | Operations, compliance, enterprise-IT (risk owner) | Engineeringteam of individuele developer, die eigen repo's beheert |
| Unit of work | Workflow-run met Activities | Eén agent-run of -turn; model- en toolcalls als stap | Eén case of dossier (bijvoorbeeld een claim of factuur) | Eén issue of taak, met een PR of merge als resultaat |
| State-model | Event-history/journal, deterministische replay | Journal van modelcalls plus agent-context (thread/checkpoint) | Casestatus in een DB, saga met compensaties, policy-tabel als bron van beslissingen | Git (branch/worktree), issue-tracker, CI-status, runlog; de agent-sessie zelf is wegwerp |
| Trust-model | Vertrouwt workercode; fouten opvangen via retries | Model is onbetrouwbaar per call; tools via approval-callbacks | Model is een stateless adviseur. Beslissingen staan in de policy-tabel, evals poorten wijzigingen, menselijke review per uitzondering | Agent is een onbetrouwbare schrijver met brede tooltoegang. Hooks en gates, tests, review, merge-regels en een budgetrem begrenzen hem; isolatie per worktree, container of VM |
| Wat het níet is | Geen agent, geen SDLC-kennis | Geen issue/PR-lifecycle, geen repo-gates | Geen vrije agent-loop, geen coding | Geen generieke workflow-engine, geen businessproces-automatisering |

- Kernverschil tussen (d) en (a)/(b): in (d) is de agent een ingekochte, volledige CLI-harness (Claude Code, Codex). De orchestrator ziet hem als black box: een stap met een werkmap. In (b) is de agent-loop zelf code in de Workflow. Temporal's Agent Kit kiest bewust voor die kant en zet Claude Code en Codex daar als contrast tegenover.
- In (d) kan Temporal de onderlaag zijn: de Workflow-ID als claim, Signals als approval, Activities voor `claude` en `gh`. De durability dekt dan wel de orchestratie, maar niet de sessie. Een onderbroken CLI-turn wordt herhaald. Daarom blijven idempotente gates en deterministische merges ook dan nodig.
- (c) en (d) delen het "rails"-idee: het model beslist niet over de uitkomst, de gates wel. Maar ze verschillen in wat de stap is. In (c) is het een korte, stateless modelcall. In (d) is het een urenlange sessie met schrijfrechten.

### Gaps
- Het "Counting House"-patroon heb ik in deze ronde niet zelf opgezocht. De beschrijving in kolom (c) volgt de opdrachtomschrijving (stateless modelcalls, policy-tabel, evals, saga-orchestrator).
- Er zijn geen marktcijfers per categorie gevonden, zoals omzet of aantal kopers.
