# Langfuse, Arize Phoenix and Comet Opik as carriers or complements of lighthouse quality telemetry (as of 2026-12-09)

Scope: three open-source LLM observability/evaluation platforms, judged against lighthouse's Telemetry tab (per chain part — spec_review, plan_review, lane, model, harness — the measures Found, Adopted, Cost, Recovered). Primary sources: GitHub repos read via `gh api` on 2026-12-09 (LICENSE files, compose files, release lists, source tree) and the official docs. Everything below is dated 2026 unless flagged otherwise.

## Q1. License: what is OSI-licensed, what is not

### Takeaway
Opik is the only one of the three that is fully OSI-licensed (Apache-2.0, whole repo). Langfuse is open core: MIT outside `ee/` directories, and a commercial license inside them. Since mid-2025 every product feature has been MIT; only enterprise admin add-ons (SCIM, audit log, data retention and similar) are EE. Phoenix's server is ELv2, which is source-available and NOT OSI. Phoenix has no feature gates. Its client/OTel packages are Apache-2.0, but `phoenix-evals` (Python) is ELv2 too.

### Cited Findings
- **Langfuse root LICENSE** (copyright "2023-2026 ClickHouse, Inc."): content under `ee/`, `web/src/ee/`, `worker/src/ee/` and `packages/shared/src/server/ee/` is under `ee/LICENSE`. Everything else is "MIT Expat". — [langfuse/LICENSE](https://github.com/langfuse/langfuse/blob/main/LICENSE)
- **`ee/LICENSE`** says "Langfuse's core is permissively licensed (MIT license). Certain parts of the periphery of Langfuse are commercially licensed." EE code may only be used with an agreement or subscription. — [langfuse/ee/LICENSE](https://github.com/langfuse/langfuse/blob/main/ee/LICENSE)
- **What sits in `web/src/ee/features`** (checked 2026-12-09): access-audit-log, admin-api, audit-log-viewer, billing, external-media-storage, groups, multi-tenant-sso, public-sharing, scim, sfdc-sync, sso-settings, storage-role-auth, support-access, ui-customization, verified-domains. `worker/src/ee`: cloudSpendAlerts, cloudUsageMetering, dataRetention, fipsMode, meteringDataPostgresExport, usageThresholds. None of these is a tracing, scoring, evaluation, dashboard or annotation feature. — [langfuse/web/src/ee](https://github.com/langfuse/langfuse/tree/main/web/src/ee)
- **Langfuse open-source page:** "All product features" — tracing, evaluations, prompt management, experiments, annotation, playground — are "MIT licensed without any usage limits" for OSS self-host. SCIM, audit logging and data retention policies "require a commercial license when you self-host". — [langfuse.com/docs/open-source](https://langfuse.com/docs/open-source)
- **Phoenix root LICENSE** is "Elastic License 2.0 (ELv2)". It forbids providing the software "to third parties as a hosted or managed service", and forbids circumventing "license key functionality". — [Arize-ai/phoenix/LICENSE](https://github.com/Arize-ai/phoenix/blob/main/LICENSE)
- **Phoenix sub-package licenses** (checked 2026-12-09): `packages/phoenix-otel`, `packages/phoenix-client` and `js/packages/phoenix-cli` are Apache-2.0. `packages/phoenix-evals` (Python) is ELv2. Separate LICENSE files also exist for `js/packages/phoenix-evals`, `phoenix-config` and `phoenix-sqlean` (not inspected). — [phoenix repo tree](https://github.com/Arize-ai/phoenix)
- **Phoenix license doc:** "Self-hosting on your own infrastructure or in your cloud account is free and fully permitted. There are no feature gates." The doc also calls Phoenix "fully open-source", which is inaccurate under the OSI definition. — [docs/phoenix/self-hosting/license.mdx](https://github.com/Arize-ai/phoenix/blob/main/docs/phoenix/self-hosting/license.mdx)
- **Phoenix self-hosting page:** "free to self-host with no feature limitations… No license fees, no usage limits, no feature gates." — [arize.com/docs/phoenix/self-hosting](https://arize.com/docs/phoenix/self-hosting)
- **OpenInference** (the semantic conventions Phoenix uses) and Arize's `coding-harness-tracing` are Apache-2.0. — [Arize-ai/coding-harness-tracing](https://github.com/Arize-ai/coding-harness-tracing) (license via GitHub API)
- **Opik LICENSE:** Apache License 2.0, "Copyright (c) Comet ML, Inc". GitHub reports SPDX `Apache-2.0` for the whole repo. — [comet-ml/opik/LICENSE](https://github.com/comet-ml/opik/blob/main/LICENSE)
- **Opik README:** "Opik's full observability, evaluation, and optimization platform is Apache-2.0 licensed and free to self-host". — [comet-ml/opik README](https://github.com/comet-ml/opik)
- **Opik self-host page:** self-hosted includes all features "without user management features". — [comet.com/docs/opik/self-host/overview](https://www.comet.com/docs/opik/self-host/overview)
- **Plugin licenses:** the Langfuse Claude-Observability-Plugin is MIT. The Opik `opik-claude-code-plugin` is Apache-2.0. — GitHub API on [langfuse/Claude-Observability-Plugin](https://github.com/langfuse/Claude-Observability-Plugin) and [comet-ml/opik-claude-code-plugin](https://github.com/comet-ml/opik-claude-code-plugin)

### Inferences
- **For an "OSI only" policy:** Opik passes, and Langfuse passes as long as nothing in `ee/` is used. Nothing lighthouse needs is in `ee/`; data retention is the only borderline one. Phoenix does not pass (ELv2). ELv2 does allow free internal self-hosting. It does not allow offering Phoenix as a managed service to third parties. That matters only if lighthouse ever bundled a hosted Phoenix for users.
- **Phoenix evaluators:** `phoenix-evals` is ELv2 as well, so even Phoenix's evaluator library is not OSI. The Apache-2.0 parts are only the client, OTel helper and CLI.

### Gaps
- The SPDX check for Phoenix's `js/packages/phoenix-evals`, `phoenix-config` and `phoenix-sqlean` was not done.
- No primary source found for the exact date Langfuse moved its former paid features to MIT. The 2025 date is from memory and could not be cited.
- No source found that lists which Opik Cloud features (SSO, workspaces, RBAC) are absent from OSS, beyond "user management".

## Q2. Self-hosting footprint and offline use

### Takeaway
- **Phoenix:** lightest by far. One Python process (`pip install arize-phoenix && phoenix serve`, or one container) on SQLite by default, Postgres optional. It explicitly can run air-gapped.
- **Langfuse v4:** six-plus containers (web, worker, Postgres, ClickHouse, Redis, MinIO/S3, optional AI gateway). Its docs say internet access is optional.
- **Opik:** heaviest local compose: MySQL, ClickHouse, Zookeeper, Redis, MinIO, Java backend, Python backend, frontend, and optional guardrails, Jaeger and OTel collector.

### Cited Findings
- **Langfuse `docker-compose.yml`** (2026-12-09) has these services: `langfuse-worker`, `langfuse-web` (image tag default `4`), `langfuse-ai-gateway`, `clickhouse` (26.3.62.3), `minio`, `redis:7` and `postgres:17`. — [langfuse/docker-compose.yml](https://github.com/langfuse/langfuse/blob/main/docker-compose.yml)
- **Langfuse architecture:**
  - Components: Web (UI+API) and Worker (async). Postgres holds transactional data, ClickHouse holds traces, observations and scores, Redis/Valkey is cache and queue, and S3/Blob holds raw events and media.
  - Docker Compose is a "Single VM without high availability, scaling, or backups". Production runs on Helm, AWS, Azure or GCP.
  - "Internet access is optional". It can run on-prem or in a VPC.
  - No minimum CPU or RAM figure appears on the overview page. — [langfuse.com/self-hosting](https://langfuse.com/self-hosting)
- **Langfuse v4:**
  - Uses an "observations-first data model built on a new, wide, and (mostly) immutable ClickHouse table" that removes read-time joins.
  - v4 is GA for self-host. Cloud became v4-only from 2026-11-16.
  - The upgrade guide exists and is required. — [langfuse.com/changelog/2026-08-17-langfuse-v4](https://langfuse.com/changelog/2026-08-17-langfuse-v4); [upgrade v3 to v4](https://langfuse.com/self-hosting/upgrade/upgrade-guides/upgrade-v3-to-v4)
- **Phoenix install:** the README gives `pip install arize-phoenix` / `phoenix serve` and `uvx arize-phoenix serve`. Images are on Docker Hub, and a Helm chart exists. — [Phoenix README](https://github.com/Arize-ai/phoenix)
- **Phoenix storage:** "If URL is not specified, by default Phoenix starts with a file-based SQLite database in a temporary folder". PostgreSQL is supported, with an optional read replica since 14.0.0. — [self-hosting/configuration.mdx](https://github.com/Arize-ai/phoenix/blob/main/docs/phoenix/self-hosting/configuration.mdx)
- **Phoenix repo compose:** two services, `phoenix` (ports 6006 and 4317) and `postgres:16`. — [Phoenix docker-compose.yml](https://github.com/Arize-ai/phoenix/blob/main/docker-compose.yml)
- **Phoenix privacy and auth:**
  - Data "stays entirely within your infrastructure—nothing is sent to Arize and can be fully air-gapped".
  - Auth options are OAuth2, LDAP and local accounts.
  - Since 2026-11-02, auth is on by default for non-loopback hosts (breaking). — [Phoenix self-hosting](https://arize.com/docs/phoenix/self-hosting); [Phoenix release notes](https://arize.com/docs/phoenix/release-notes)
- **Opik `deployment/docker-compose/docker-compose.yaml`** (2026-12-09) has these services:
  - storage and infrastructure: `mysql:8.4.2`, `redis:7.2.4`, `clickhouse` (26.3.62.3), `zookeeper:3.9.7`, `minio` (+ `minio-init`, `mc`)
  - application: `backend` (opik-backend), `python-backend`, `frontend`
  - extras: `guardrails-backend`, `demo-data-generator`, `jaeger`, `otel-collector` (contrib 0.139.0)

  — [opik docker-compose.yaml](https://github.com/comet-ml/opik/blob/main/deployment/docker-compose/docker-compose.yaml)
- **Opik local install:** `./opik.sh` (Linux/Mac) or `opik.ps1`, with the UI at `http://localhost:5173`. The docs call it "Perfect to get started but not production-ready". Kubernetes is the production path. — [Opik self-host overview](https://www.comet.com/docs/opik/self-host/overview)

### Inferences
- **Langfuse and Opik on ClickHouse:** both need ClickHouse plus an object store, so a local developer laptop setup costs several GB of RAM. Neither offers a single-binary mode.
- **Phoenix:** the only one that can be "just another local process" next to lighthouse, comparable to a sidecar.
- **Offline use:** all three can run without internet for ingest and storage. LLM-as-judge features need a reachable LLM endpoint.

### Gaps
- No official minimum CPU/RAM figures were retrieved for any of the three (Langfuse links per-component pages; Opik's page states none).
- Opik's minimal profile was not verified: which `opik.sh` flags skip guardrails, Jaeger and the collector.

## Q3. Open standards: OTLP ingest, semantic conventions, export

### Takeaway
All three accept OTLP traces. Phoenix also accepts gRPC; Langfuse does not. Langfuse and Opik read both OTel GenAI semconv and OpenInference. Phoenix stores OpenInference natively and converts GenAI semconv server-side. None of the three offers OTLP *out*. Export runs through REST/SDK/CLI (all three), CSV/JSON (Opik CLI, Langfuse UI), scheduled blob export (Langfuse), and read-only analytics SQL over MCP (Phoenix).

### Cited Findings
- **Langfuse OTLP:**
  - Endpoint is `/api/public/otel` (traces: `/api/public/otel/v1/traces`).
  - Protocols: "OTLP over HTTP with both HTTP/JSON and HTTP/protobuf". "gRPC is not supported yet."
  - It targets OTel GenAI semconv, and also reads OpenInference (`input.value`/`output.value`) and MLflow.
  - Session comes from `langfuse.session.id`, `session.id` or `gen_ai.conversation.id`.
  - Filterable metadata requires the `langfuse.trace.metadata.<key>` prefix. Unmapped attributes land in `metadata.attributes` and "are not filterable".
  - Attributes must be set on every span (baggage or `propagate_attributes()`) to filter or aggregate. — [Langfuse OTel get-started](https://langfuse.com/docs/opentelemetry/get-started)
- **Phoenix OTLP:** port 6006 HTTP `/v1/traces` (protobuf) plus UI. Port 4317 gRPC. Project is set via resource attribute `openinference.project.name`. — [Phoenix configuration (Context7 / repo docs)](https://github.com/Arize-ai/phoenix/blob/main/docs/phoenix/self-hosting/configuration.mdx); [Gemini Go example](https://github.com/Arize-ai/phoenix/blob/main/docs/phoenix/integrations/llm-providers/google-gen-ai/gemini-go-sdk.mdx)
- **Phoenix GenAI conversion:**
  - Phoenix source contains `src/phoenix/trace/gen_ai/conversion.py`, docstring "Convert OTel GenAI semantic-convention attributes back to OpenInference attributes". — [phoenix/src/phoenix/trace/gen_ai/conversion.py](https://github.com/Arize-ai/phoenix/blob/main/src/phoenix/trace/gen_ai/conversion.py)
  - The older docs page instead tells users to translate OpenLIT, OpenLLMetry and GenAI conventions client-side with span processors. The two sources partly conflict; the server-side converter is the newer evidence. — [Translating Semantic Conventions](https://github.com/Arize-ai/phoenix/blob/main/docs/phoenix/tracing/concepts-tracing/translating-conventions.mdx)
- **Opik OTLP:**
  - Endpoint path is `/api/v1/private/otel` (Cloud: `https://www.comet.com/opik/api/v1/private/otel`). Headers are `Authorization`, `Comet-Workspace` and `projectName`.
  - It reads OTel GenAI semconv, OpenInference, and Opik attributes: `opik.project_name`, `opik.tags`, `opik.metadata.<key>`, `thread_id`, `opik.trace_id`/`opik.parent_span_id`.
  - `gen_ai.conversation.id` becomes the thread. `gen_ai.usage.cost` sets cost (always shown as USD).
  - It "ingests only trace spans, not metrics or events". — [Opik OpenTelemetry docs (via Context7)](https://github.com/comet-ml/opik/blob/main/apps/opik-documentation/documentation/fern/docs-v2/integrations/opentelemetry.mdx); [Opik Claude Code page](https://www.comet.com/docs/opik/integrations/claude-code)
- **Langfuse data access:**
  - Public REST API with an Observations API v2 and an Experiments API.
  - Metrics API v2 for aggregates of cost, usage, latency, volume and scores.
  - Scheduled "Blob Storage Export", UI export, MCP server, CLI (`npx @langfuse/cli api …`), and PostHog/Mixpanel export.
  - The OpenAPI spec is at `/api/openapi.yaml` on self-host v4.36.0+.
  - The page states no plan or self-host availability for blob export. — [Langfuse API & data platform](https://langfuse.com/docs/api-and-data-platform/overview)
- **Opik export:**
  - `opik export WORKSPACE PROJECT {all|dataset|traces|experiment|prompt} --format json|csv --filter …` writes local files. Use workspace `default` on self-host.
  - The UI exports at most 100 rows as CSV. — [Opik export_data (via Context7)](https://github.com/comet-ml/opik/blob/main/apps/opik-documentation/documentation/fern/docs-v2/observability/export_data.mdx)
- **Phoenix data access:**
  - "Trace filter expressions and read-only analytics SQL over MCP" (release 2026-08-17).
  - REST expansion including a transfer-traces endpoint (2026-08-12).
  - REST routes include `GET /projects/{id}/sessions`, `POST /session_annotations` and `POST /session_notes`. — [Phoenix release notes](https://arize.com/docs/phoenix/release-notes); [routers/v1/sessions.py](https://github.com/Arize-ai/phoenix/blob/main/src/phoenix/server/api/routers/v1/sessions.py)

### Inferences
- **Export target:** lighthouse could emit OTLP spans with GenAI semconv plus a few platform-specific attributes, and reach all three without a vendor SDK. Each platform needs its own attribute for grouping: `langfuse.trace.metadata.*`, `opik.metadata.*`/`opik.tags`, or OpenInference `metadata`/`tag.tags`. Writing all three namespaces is cheap.
- **Scores:** none of the three ingests scores over OTLP (no OTLP-native "score" signal). Found, Adopted and Recovered would go through each platform's REST/SDK score API, so that part is vendor-specific.

### Gaps
- Not verified whether Langfuse's blob export is MIT or EE on self-host. It is not in the `ee/` listing above, which suggests MIT, but that is unconfirmed.
- Not verified whether Phoenix's analytics SQL is available over REST as well as MCP.

## Q4. Data model: scores on non-LLM events, late scores, session/custom-entity scores, grouping by arbitrary attribute

### Takeaway
All three model traces, spans/observations and sessions/threads. All three let you attach a score to an existing trace after the fact via API, which covers a "recovered after merge" score added days later.

- **Langfuse:** richest score model. Scores attach to trace, observation, session or dataset run, with NUMERIC, CATEGORICAL, BOOLEAN and TEXT types and an idempotent `id`. A score can even arrive before its trace.
- **Phoenix:** annotations on span, trace, session and document, with label/score/explanation, annotator kinds (HUMAN, LLM, CODE, and since Nov 2026 DECISION and AGENT), and upsert by `identifier`.
- **Opik:** feedback scores on trace, span and thread. Values are numeric with an optional reason.

None supports scores on custom entities: a "finding", a PR or an acceptance criterion would have to be modelled as a trace or span. Grouping by arbitrary attribute is the weakest point:

- Langfuse groups by fixed dimensions, with metadata as a filter.
- Opik breakdowns are MODEL, PROVIDER, TAGS and NAME.
- Phoenix charts per annotation name, and has SQL over MCP.

### Cited Findings
- **Langfuse score targets:** trace (`traceId`), observation (`observationId` plus `traceId`), session (only `sessionId`), and dataset runs. — [Langfuse custom scores](https://langfuse.com/docs/evaluation/evaluation-methods/custom-scores)
- **Langfuse score types:** NUMERIC (float), CATEGORICAL (string), BOOLEAN (1/0, returned as boolean by v3 read), and TEXT (1–500 chars). — [same](https://langfuse.com/docs/evaluation/evaluation-methods/custom-scores)
- **Langfuse score configs:** `configId` validates name, type, min/max and categories. — [same](https://langfuse.com/docs/evaluation/evaluation-methods/custom-scores)
- **Langfuse score idempotency:** a score is identified by `id` + `name` + `toDate(timestamp)`. A new write replaces the old one only when all three match. A score "can be ingested before its trace exists". Partial-update merging is deprecated. — [same](https://langfuse.com/docs/evaluation/evaluation-methods/custom-scores)
- **Langfuse custom dashboards:**
  - Data sources: traces, observations, scores (numeric/categorical/boolean), users and sessions.
  - Grouping examples: "user, model, time, trace name, etc." Metadata and tags are documented as *filters*.
  - Charts: line, bar, time series, pie. JSON import/export.
  - Dashboards/widgets are manageable via unstable `/api/public/unstable` endpoints. — [Langfuse custom dashboards](https://langfuse.com/docs/metrics/features/custom-dashboards)
- **Phoenix annotations:**
  - Span and document annotations, with labels, scores and explanations.
  - Annotator kinds are Human, LLM and Code.
  - Configs are categorical, continuous or freeform, with an optimization direction. — [Phoenix annotations concepts](https://arize.com/docs/phoenix/tracing/concepts-tracing/annotations-concepts)
- **Phoenix 2026 session annotation releases:**
  - Session annotations in CLI and TS client (2026-04-30).
  - `POST /v1/session_notes` (2026-04-28).
  - Note `identifier` for upserts; bulk-delete and query of annotations by identifier (2026-05-13).
  - Session-level annotation editing in the UI (2026-07-14).
  - Metrics page charts for span, trace and session annotations, one chart per annotation name (2026-06-16, 2026-08-04).
  - DECISION and AGENT annotator kinds (2026-11-02). — [Phoenix release notes](https://arize.com/docs/phoenix/release-notes)
- **Opik feedback scores:**
  - `log_traces_feedback_scores` / `logTracesFeedbackScores` and `logSpansFeedbackScores` take an existing trace/span `id`, so late scoring is supported.
  - Scores carry `value` (numeric in examples) and an optional `reason`.
  - Annotation queues exist for human review. — [Opik annotate traces](https://www.comet.com/docs/opik/tracing/annotate_traces)
- **Opik thread scores:**
  - `Opik.log_threads_feedback_scores(scores=[{"id": thread_id, "name", "value": float, "reason", "project_name"}])`.
  - `evaluate_threads(...)` runs conversation metrics over threads selected by an OQL filter (metadata via dot notation, feedback_scores, tags, usage, cost). — [Opik Python SDK docs (via Context7)](https://github.com/comet-ml/opik/blob/main/apps/opik-documentation/python-sdk-docs/source/Opik.rst)
- **Opik dashboards:**
  - Widget types PROJECT_METRICS and PROJECT_STATS_CARD.
  - Breakdown fields MODEL, PROVIDER, TAGS and NAME.
  - Chart types LINE, BAR and RADAR.
  - "Group By for Metrics Widget" and an "Experiment Leaderboard" widget were added 2026-01-27. — [Opik dashboard example (via Context7)](https://github.com/comet-ml/opik/blob/main/sdks/python/examples/dashboard_example.ipynb); [Opik changelog 2026-01-27](https://github.com/comet-ml/opik/blob/main/apps/opik-documentation/documentation/fern/docs-v2/changelog/2026-01-27.mdx)

### Inferences
Mapping lighthouse measures, best fit Langfuse:
- **Found:** one span per finding, or a NUMERIC score "found" on the review trace.
- **Adopted:** a BOOLEAN score per finding observation. It can arrive later with an idempotent `id`.
- **Cost:** native, from token usage and model price.
- **Recovered:** a session- or trace-level score posted days later, keyed `trace_id-recovered`. Keep the same `name`; mind the timestamp-date rule.
- **Grouping:** grouping by `chain_part` or `harness` most safely goes in as trace *name*, *tags* or *user/environment* rather than free metadata. Whether metadata can be a group-by dimension in dashboards is unconfirmed.

Phoenix and Opik:
- **Phoenix:** session annotations with `identifier` upsert and a CODE annotator kind fit "computed by lighthouse, not by an LLM". Per-annotation-name charts give Found/Adopted rates. Slicing by chain part needs separate projects, or the analytics SQL.
- **Opik:** breakdown by TAGS is the only free dimension. `chain_part:plan_review` would have to be a tag. Numeric-only values make "adopted" a 0/1 float.

Lighthouse's model is relational (finding → adoption → post-merge AC check):
- None of the three models a finding as a first-class entity.
- All three would force a mapping onto trace/span/session, and lose joins like "findings per issue across sessions".
- This argues for export-target use, not replacement.

### Gaps
- Not confirmed whether Langfuse accepts a custom (backdated) `timestamp` on score create (the docs page shows none in examples). The API reference was not read.
- Not confirmed whether Langfuse dashboards can group by a metadata key.
- Not confirmed whether Opik feedback scores accept categorical or boolean value types: examples are numeric only, and the docs mention categorical feedback definitions in the UI only indirectly.
- Not confirmed whether Phoenix's trace and session annotations are upserted by `identifier` the same way as notes.

## Q5. Coding-agent integrations (Claude Code, Codex)

### Takeaway
All three now have Claude Code paths, and Langfuse and Phoenix (via Arize) also have Codex tracing:

- **Langfuse:** official hook plugins for both Claude Code and Codex. A Stop hook reads the transcript and emits one trace per turn, grouped by session.
- **Arize:** an Apache-2.0 `coding-harness-tracing` (Claude Code, Codex, Cursor, …) emits OpenInference AGENT/LLM/TOOL spans, including subagent subtrees, into Phoenix or Arize AX.
- **Opik:** recommends Claude Code's *native* OTel export (beta flag required). Its Claude Code plugin gives skills plus MCP only. Codex native OTel carries no prompt, token or cost data.

All three also ship MCP servers and skills so the agent can *read* its traces.

### Cited Findings
- **Langfuse Claude Code:**
  - Recommended route is the "Langfuse Observability Plugin" (needs Python 3.9+, `langfuse>=4.0,<5`). The manual route is `~/.claude/hooks/langfuse_hook.py`.
  - Only the **Stop** hook is documented. It reads the transcript incrementally.
  - Captures per turn: a trace named `Claude Code - Turn N`; generations (`Claude Generation N`) with input/output/cache token counts; tool spans (`Tool: <name>`). Turns are grouped by `session_id`.
  - Opt-in via `TRACE_TO_LANGFUSE="true"`.
  - Subagents are not mentioned. — [Langfuse Claude Code integration](https://langfuse.com/integrations/developer-tools/claude-code.md)
  - A search snippet of a newer doc version mentions PreToolUse, SessionEnd and PostToolUse hooks. This conflicts with the fetched page, which lists Stop only. — [search result for same URL](https://langfuse.com/integrations/developer-tools/claude-code)
- **Langfuse Claude Code gateway:** a separate beta "AI Gateway" route uses Claude Code's beta OTel tracing. — [claude-code-gateway](https://langfuse.com/integrations/developer-tools/claude-code-gateway.md)
- **Langfuse Codex:**
  - Plugin hooks (Stop per turn) read the rollout transcript. Needs Node 22+ and Codex 0.143+, with `[features] hooks = true` and `[plugins."tracing@codex-observability-plugin"] enabled = true`.
  - Captures prompts, reasoning summaries, tool calls (shell, patches, MCP, web search, subagent spawns), and tokens (input/output/cached/reasoning).
  - Also captures model, reasoning effort, CLI version, subagent threads nested under the turn, and `skill:<name>` tags.
  - Fails open. A sidecar file prevents duplicates. — [Langfuse Codex integration](https://langfuse.com/integrations/developer-tools/codex.md)
- **Langfuse other agents:** an overview page (table "as of July 2026") lists Claude Code (Stop hook), Codex (plugin hooks), GitHub Copilot (native OTel), Cursor, Kiro, OpenCode and Augment Code. — [Tracing coding agents with Langfuse](https://langfuse.com/resources/engineering/coding-agent-tracing.md)
- **Arize `coding-harness-tracing`:**
  - Apache-2.0, 71 stars, pushed 2026-12-09.
  - "Trace coding harnesses like claude-code, cursor, and codex to Arize AX or Phoenix" with OpenInference spans.
  - Claude Code turns become an `AGENT` span containing per-response `LLM` spans, correlated `TOOL` spans, and "a foreground subagent AGENT subtree when available".
  - Installer writes `~/.arize/harness/config.json` and registers hooks in `~/.claude/settings.json`. A marketplace plugin `claude-code-tracing@coding-harness-tracing` also exists. — [Arize-ai/coding-harness-tracing README](https://github.com/Arize-ai/coding-harness-tracing)
  - Arize AX docs mention 16 hook events (search snippet, not fetched). — [Arize AX Claude Code tracing](https://arize.com/docs/ax/integrations/platforms/claude-code/claude-code-tracing)
- **Phoenix plugins in the main repo** (`plugins/claude`, `plugins/codex`):
  - They register the Phoenix remote MCP server (`<endpoint>/mcp`, Phoenix ≥19.0.0).
  - They install five skills: phoenix-cli, phoenix-error-analysis, phoenix-evals, phoenix-harbor, phoenix-tracing.
  - These are for *reading* traces, not for tracing the agent. — [phoenix/plugins/claude/arize-phoenix/README.md](https://github.com/Arize-ai/phoenix/tree/main/plugins/claude/arize-phoenix)
  - Released as "Plugins for Claude Code, Codex, and Cursor" (2026-09-14). — [Phoenix release notes](https://arize.com/docs/phoenix/release-notes)
- **Phoenix ATIF:**
  - ATIF trajectory upload converts JSON into span trees (2026-04-03); ATIF v1.7 with embedded subagent trajectories (2026-05-15).
  - A Harbor plugin turns ATIF trajectories into traces, one session per trial (2026-09-08). — [Phoenix release notes](https://arize.com/docs/phoenix/release-notes)
- **Opik Claude Code:**
  - The plugin (`/plugin install opik --marketplace comet-ml/opik-mcp`) installs skills and MCP (tools read/list/write/schema/read_skill) and "does not log sessions".
  - Tracing uses Claude Code native OTel and requires `CLAUDE_CODE_ENABLE_TELEMETRY=1`, `CLAUDE_CODE_ENHANCED_TELEMETRY_BETA=1` and `OTEL_TRACES_EXPORTER=otlp`.
  - Span names are `claude_code.interaction` (per prompt), `claude_code.llm_request` (model, tokens, cost) and `claude_code.tool`.
  - Content is redacted unless `OTEL_LOG_USER_PROMPTS`, `OTEL_LOG_TOOL_DETAILS` and `OTEL_LOG_TOOL_CONTENT` are set. — [Opik Claude Code](https://www.comet.com/docs/opik/integrations/claude-code.md)
  - A search-engine summary claimed the plugin turns each turn into a trace (`/opik:trace-claude-code start`, `OPIK_CC_PROJECT`, `OPIK_CC_PARENT_TRACE_ID`). This conflicts with the fetched docs and probably describes an older plugin version ([comet-ml/opik-claude-code-plugin](https://github.com/comet-ml/opik-claude-code-plugin), Apache-2.0, 9 stars, pushed 2026-12-07).
- **Opik coding-agents overview:**
  - Claude Code: native OTel (beta).
  - Copilot: native OTel.
  - Cursor: Opik Cursor extension, with content plus token usage and cost.
  - Codex: native OTel via `config.toml`, "Operational spans and events only; no prompt text, tokens or cost on the trace signal".
  - Other agents emitting `gen_ai.*`: OTLP. — [Opik coding agents](https://www.comet.com/docs/opik/integrations/coding-agents/llms.txt)

### Inferences
- **Trajectory views:** none of the three has a dedicated "coding-agent trajectory" view beyond the generic trace tree and session timeline. Phoenix comes closest with ATIF import, AGENT spans and subagent subtrees.
- **Overlap with lighthouse hooks:** lighthouse already installs Claude Code hooks (`.claude/hooks/lighthouse/`). A second Stop hook from Langfuse or Arize would coexist, but doubles transcript reading. The cleaner integration is lighthouse emitting OTLP itself, or setting Claude Code's native OTel env, as Opik does.
- **Codex:** Langfuse's transcript-based Codex hook captures tokens. Native Codex OTel (Opik) does not. For the Cost measure, transcript parsing still wins.

### Gaps
- Arize's `tracing/codex` capture details (tokens, cost) were not read.
- No verified source on whether any platform links agent traces to git commits, PRs or issues natively. None was found; probably none does.

## Q6. Web UI, API, activity, ownership/funding (lock-in risk)

### Takeaway
All three are very active: releases on 2026-12-08 or 2026-12-09.

- **Langfuse:** largest community (38.4k stars). Acquired by ClickHouse in January 2026. MIT core kept; copyright now ClickHouse, Inc.
- **Arize (Phoenix):** acquired by Dynatrace (announced 2026-08-13, closed about 2026-10-01/02, $915M). Phoenix "remains available as an open-source project" under ELv2.
- **Comet (Opik):** still independent. No 2026 funding round found; last confirmed round is the 2021 Series B.

Ownership risk is lowest for Opik on licensing (Apache-2.0, forkable). It is real for Phoenix: ELv2 plus a large-vendor parent.

### Cited Findings
- **GitHub stats** (via `gh api`, 2026-12-09):

  | Repo | Stars | Forks | Open issues | Latest releases | Contributor pages (per_page=1, incl. anon) |
  |---|---|---|---|---|---|
  | langfuse/langfuse | 38,415 | 4,424 | 1,313 | v4.95.0 (2026-12-08), v4.94.0 (12-04), v4.93.0 (12-03) | ≈248 |
  | Arize-ai/phoenix | 12,606 | 1,380 | 1,246 | arize-phoenix-v22.2.0 (2026-12-08), plus phoenix-evals 2.9.0, phoenix-client 8.1.0 | ≈314 |
  | comet-ml/opik | 23,598 | 2,022 | 233 | 2.4.11 (2026-12-09), 2.4.10 (12-08), 2.4.9 (12-08) | ≈229 |

  — [langfuse](https://github.com/langfuse/langfuse), [phoenix](https://github.com/Arize-ai/phoenix), [opik](https://github.com/comet-ml/opik)
- **ClickHouse–Langfuse:**
  - ClickHouse acquired Langfuse, announced 2026-01-16 alongside a $400M raise; terms undisclosed.
  - Core stays MIT; Langfuse Cloud continues; the team joins ClickHouse. — [Langfuse: joining ClickHouse](https://langfuse.com/blog/joining-clickhouse.md); [ClickHouse blog](https://clickhouse.com/blog/clickhouse-acquires-langfuse-open-source-llm-observability); [InfoWorld](https://www.infoworld.com/article/4118621/clickhouse-buys-langfuse-as-data-platforms-race-to-own-the-ai-feedback-loop.html); [Orrick](https://www.orrick.com/en/news/2026/01/open-source-llm-observability-langfuse-acquired-by-clickhouse-inc)
  - The LICENSE copyright line now reads "ClickHouse, Inc." — [langfuse/LICENSE](https://github.com/langfuse/langfuse/blob/main/LICENSE)
- **Dynatrace–Arize:**
  - Dynatrace agreed to acquire Arize for $915M (about $815M cash plus replacement equity), announced 2026-08-13.
  - Closing is reported as 2026-10-01 (The New Stack) and as 2026-10-02 (Dynatrace release).
  - "Phoenix remains available as an open-source project"; Arize AX stays standalone for now. — [Dynatrace press release](https://www.dynatrace.com/news/press-release/dynatrace-to-acquire-arize/); [Dynatrace completes acquisition](https://dynatrace.com/news/blog/dynatrace-completes-acquisition-of-arize); [ITPro](https://www.itpro.com/uk/business/acquisition/dynatrace-acquires-observability-firm-arize-in-usd915m-deal); [TechTarget](https://www.techtarget.com/it-strategy/news/366648773/Dynatrace-acquires-Arize-for-AI-agent-development)
  - Arize's previous round was a $70M Series C (2025-02-20). — [TechCrunch 2025](https://techcrunch.com/2025/02/20/arize-ai-hopes-it-has-first-mover-advantage-in-ai-observability)
- **Comet:** last known round is a $50M Series B (2021, flagged as old). Comet's own site cites $70M total; Tracxn cites $63M. No 2026 round found. — [Comet press release](https://www.comet.com/site/about-us/news/press-releases/comet-raises-50-million-series-b-to-accelerate-ml-development-for-the-enterprise/); [Tracxn](https://tracxn.com/d/companies/comet/__wncY9epFSLD_hRgY8W6CH43cFfifgHwpfH4sU2Zsy_o)
- **Langfuse v4 UI and API:**
  - Initial table loads go "from seconds to milliseconds"; dashboards on long ranges are ≥10x faster.
  - Public REST, Metrics API v2 and an OpenAPI spec exist. — [Langfuse v4 changelog](https://langfuse.com/changelog/2026-08-17-langfuse-v4); [API overview](https://langfuse.com/docs/api-and-data-platform/overview)
- **Phoenix 2026 UI and API:**
  - Command palette and session stats panel (07-14).
  - Two-lane experiment compare (11-25).
  - Persistent agent sessions with retention controls (08-11).
  - Phoenix became an OAuth2 authorization server (07-17, breaking).
  - Multiple breaking changes in 2026 (v18 session filters; auth default; `cumulative_*` filters removed 11-23). — [Phoenix release notes](https://arize.com/docs/phoenix/release-notes)

### Inferences
- **Phoenix churn:** major version 22 by December 2026, with several breaking changes per quarter. An integration against its REST/GraphQL needs version pinning.
- **Langfuse migrations:** Langfuse's v3→v4 storage migration shows that self-hosters face large migrations too.
- **Opik release cadence:** several patch releases per day, which signals rapid change. Comet's lack of recent funding news is a mild continuity risk, mitigated by Apache-2.0.
- **Acquisition pattern:** both acquisitions put the OSS product inside a larger data or observability vendor. The ClickHouse fit is natural, since Langfuse runs on ClickHouse. The Dynatrace fit may pull Phoenix toward Dynatrace integration over time.

### Gaps
- No independent UI-quality comparison (2026) was found. UI statements above are from vendor release notes only.
- Contributor counts are approximations from GitHub pagination (they include anonymous contributors), not exact.

## Q7. Concepts worth learning from (without becoming dependent)

### Takeaway
Six borrowable ideas:
1. Langfuse's typed, config-validated, idempotent scores, attachable to sessions and arriving before their trace.
2. Phoenix's annotator-kind taxonomy (HUMAN, LLM, CODE, DECISION, AGENT) plus `identifier`-based upsert and per-annotation-name metric charts.
3. Opik's thread-level evaluation and OQL filter language.
4. Annotation queues (Langfuse, Opik) for human labeling of findings.
5. Experiment comparison (Phoenix two-lane compare, Opik leaderboard widget).
6. ATIF as a portable agent-trajectory format (Phoenix).

### Cited Findings
- **Langfuse score semantics:**
  - Four data types plus score configs that validate name, type, range and categories.
  - Idempotency key = `id` + `name` + date.
  - "can be ingested before its trace exists". — [Langfuse custom scores](https://langfuse.com/docs/evaluation/evaluation-methods/custom-scores)
- **Phoenix annotation model:**
  - Annotator kinds Human, LLM and Code, extended with DECISION and AGENT (2026-11-02).
  - Configs are categorical, continuous or freeform, with an optimization direction (maximize/minimize/none).
  - Upsert by identifier; metric charts per annotation name at span, trace and session level. — [Phoenix annotation concepts](https://arize.com/docs/phoenix/tracing/concepts-tracing/annotations-concepts); [Phoenix release notes](https://arize.com/docs/phoenix/release-notes)
- **Opik:**
  - `evaluate_threads` applies conversation metrics over threads selected by OQL (`metadata.x`, `feedback_scores.y`, `tags contains`, `total_estimated_cost`).
  - The Experiment Leaderboard widget shipped 2026-01-27. — [Opik SDK docs (via Context7)](https://github.com/comet-ml/opik/blob/main/apps/opik-documentation/python-sdk-docs/source/evaluation/evaluate_threads.rst); [Opik changelog 2026-01-27](https://github.com/comet-ml/opik/blob/main/apps/opik-documentation/documentation/fern/docs-v2/changelog/2026-01-27.mdx)
- **Annotation queues:** Opik has them for "organize your traces for review and labeling". — [Opik annotate traces](https://www.comet.com/docs/opik/tracing/annotate_traces)
- **Langfuse:** lists annotation, evaluations (LLM-as-judge) and experiments among its MIT features. — [Langfuse open source](https://langfuse.com/docs/open-source)
- **Phoenix experiments and evaluators:** two-lane experiment compare (2026-11-25); multi-criteria classification evaluators that record one evaluation per criterion from one LLM call (2026-12-08). — [Phoenix release notes](https://arize.com/docs/phoenix/release-notes)
- **ATIF:** Phoenix imports ATIF v1.0–v1.7 agent trajectories (with embedded subagents) and converts them to span trees. — [Phoenix release notes](https://arize.com/docs/phoenix/release-notes)

### Inferences
Concrete, dependency-free lessons for lighthouse's Telemetry tab:
- **(a)** Make each measure a typed "score" record: name, data type, value, source/annotator kind (CODE for lighthouse-computed, HUMAN for a user verdict, LLM for a judge), entity ref (session, run, finding), and an idempotent id. That makes "Recovered" a late-arriving upsert, not a mutation.
- **(b)** Keep a score-config registry, so Found, Adopted and Recovered have fixed types and ranges.
- **(c)** Group by explicit dimensions (chain_part, model, harness) stored as first-class columns, not free metadata. The platforms show that free metadata becomes filter-only.
- **(d)** Optionally emit OTLP spans with GenAI semconv (`gen_ai.request.model`, `gen_ai.usage.*`, `gen_ai.conversation.id` = lighthouse session/run) plus `langfuse.trace.metadata.chain_part` / `opik.metadata.chain_part` / `opik.tags`. Then any of the three can be an optional export target without lighthouse depending on one.

Ranking per role:
- **Export target:** Langfuse fits best on data model (session scores, BOOLEAN type, idempotent late scores), but has a heavy footprint.
- **Local sidecar:** Phoenix fits best on footprint (single process, SQLite), but is ELv2.
- **Licensing:** Opik fits best (Apache-2.0), but is heavy and has the weakest score typing (numeric only).

### Gaps
- Not verified whether Langfuse LLM-as-judge evaluators can run on sessions (not only traces/observations), or whether Langfuse annotation queues accept sessions.
- No evidence found of any of the three supporting scores on a custom entity type (for example a "finding" or "PR") outside trace/span/session/dataset/experiment.
