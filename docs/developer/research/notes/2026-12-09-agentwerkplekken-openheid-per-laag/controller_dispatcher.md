# Openness of agent workplaces and orchestrators at the controller and dispatcher level (state 2026-12-09)

Scope: can lighthouse be a thin *policy* layer (what, when, how many, in what order, when to stop, when
to merge) on top of an existing tool, with that tool doing only execution and UI? Covered: Kenn Forge,
T3 Code, Orca, OpenHands Agent Canvas / Agent Server, Paseo (+ Paseo Hub), Archon, Orchestrator.inc
(AO), Multica, OpenAI Symphony, Vibe Kanban, Gas Town.

Method: earlier profiles in `../Agentwerkplekken en lighthouse strategie/` were reused, not redone.
New facts come from source trees and in-repo docs read with `gh api` (read-only) on 2026-12-09. The
lighthouse side comes from [tick.md](../../../../../docs/tick.md), [workplace.md](../../../../../docs/workplace.md) and
the two controller specs
([naam](../../../../../docs/developer/planning/specs/2026-11-08-ui-controller-naam-design.md),
[knoppen](../../../../../docs/developer/planning/specs/2026-11-24-controller-knoppen-instapniveaus-design.md)).
Nothing was run against a live instance of any candidate. The local Kenn Forge daemon refused an
unauthenticated OpenAPI read (401), so Kenn Forge facts come from its repo docs plus the earlier profile.

What lighthouse's dispatcher does today, as the yardstick:
- A short `lighthouse tick` run from a timer, with a lock, reading `host.toml [dispatch]` and a SQLite
  run store; board, issues, PRs and comments on the forge are the shared state — [tick.md](../../../../../docs/tick.md)
- Start order: Priority band (P0/P1/P2), then a priority weight from milestone rank plus blocked
  issues waiting on it, then trigger time, then repo and issue — [tick.md, *De rem*](../../../../../docs/tick.md)
- One shared brake over all repos of a host: pause, usage (`halt_pct_session`, `halt_pct_week`),
  memory (`MemAvailable - n x reserve_per_run_gb < min_mem_available_gb`), slots, software slots;
  per-node slots for remote nodes — [tick.md, *De rem*](../../../../../docs/tick.md)
- `max_runtime` (default 8h) and `max_wait` (1h) for silent runs, uncertain starts and unanswered
  permission prompts — [tick.md, `[dispatch]`](../../../../../docs/tick.md)
- The workplace seam has eight methods (`Prepare`, `Spawn`, `Sessions`, `Stop`, `Kill`, `Remove`,
  `Lookup`, `Discard`); adapters `kenn-forge` (default) and `local` — [workplace.md](../../../../../docs/workplace.md)
- The Controller web section groups runs as Questions, Returned, Running, Parked, Queue, Night, To clean
  up — [UI naam spec](../../../../../docs/developer/planning/specs/2026-11-08-ui-controller-naam-design.md)

## 1. Controller view: overview of all active agents with status, grouped; can an external tool read and write that state?

### Takeaway
Every candidate has *some* live status per agent, but a cross-repo, cross-host overview with a
"waiting for permission / blocked / done" split exists only in Kenn Forge (fleet hub), Orca, Paseo
(connected hosts), AO, Multica and Archon. Reading that state from outside is well supported (SSE,
WebSocket, OpenAPI, MCP events). *Writing* lighthouse's own state into the tool's view is rare: only
Paseo (free key-value `labels` plus opaque `metadata` on each agent), Orca (worktree comment and
`--workspace-status`), Archon (labels on attention waits) and Kenn Forge (agent-authored worklists, and
forge labels on PRs and issues) offer a write path. T3 Code has none for outside callers.

### Cited Findings

**Kenn Forge**
- Agent statuses come from agent lifecycle hooks: working, approval needed, input needed, done; v0.11.0
  added "Waiting" for background work — earlier profile [kenn_forge.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/kenn_forge.md), citing [releases](https://github.com/kenn-io/forge/releases)
- Fleet topology: one hub, many spokes; hub to spoke provider events go over SSE, spoke to hub over a
  WebSocket tunnel, and the hub proxies REST/WebSocket to spokes — [context/fleet-architecture.md](https://github.com/kenn-io/forge/blob/main/context/fleet-architecture.md)
- State reads for outsiders: `/api/v1/snapshot` (with `include_peers=true`, which lighthouse already
  uses), SSE `/api/v1/events`, `/federation/events` — earlier profile, local OpenAPI v0.10.0; [workplace.md](../../../../../docs/workplace.md)
- Worklists: "an ordered list of pull requests and issues, possibly across repositories and providers,
  that an agent builds for a maintainer". Agents write them through MCP with rank, a 1-10 score,
  section, note and caveat; "the UI never edits or reorders items"; Forge derives Fresh, Changed or Gone
  on read — [context/worklists.md](https://github.com/kenn-io/forge/blob/main/context/worklists.md)
- Bulk label, assignee and merge actions on forge PRs exist in the UI — [docs/workflows.md](https://github.com/kenn-io/forge/blob/main/docs/workflows.md)

**T3 Code**
- Outside MCP clients get `t3_thread_list/read/wait` and MCP Events (`io.modelcontextprotocol/events`)
  by poll, stream or HTTPS webhook (1-hour leases, latest 1,000 milestones in memory) for turn,
  approval, guest, PR-watch and workflow events — [docs/user/outside-agents.md](https://github.com/pingdotgg/t3code/blob/main/docs/user/outside-agents.md)
- `t3_thread_update` updates "T3 thread metadata", but the earlier profile found no way for outside
  callers to set labels or a status badge; a status-badge request is open as discussion #51850 — [t3McpToolPresentation.ts](https://github.com/pingdotgg/t3code/blob/main/packages/shared/src/t3McpToolPresentation.ts); earlier profile [t3_code.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/t3_code.md)

**Orca**
- Plugin event `agent.status.changed` carries `state: working|blocked|waiting|done`, `outcome`,
  `sessionId`, `workspaceId`; `workspace.list` spans all hosts — [plugin-host-api.md](https://github.com/stablyai/orca/blob/main/docs/reference/plugin-host-api.md)
- External tools write state with `orca worktree set --comment … --workspace-status in-review`; the CLI
  has no push channel (open issue #37016), so outside monitors poll `orca worktree ps --json` — earlier profile [orca.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/orca.md); [CLI reference](https://orca.dev/docs/cli/reference)
- Status hooks only fire inside Orca panes (`ORCA_PANE_KEY`), so agents started outside Orca show no live status — [hook-stdin-contract.ts](https://github.com/stablyai/orca/blob/main/src/main/agent-hooks/installation/scripts/hook-stdin-contract.ts)

**OpenHands Agent Canvas / Agent Server**
- `ConversationExecutionStatus`: `idle`, `running`, `paused`, `waiting_for_confirmation`, `finished`,
  `error`, `stuck`, `deleting`; terminal = finished, error, stuck — [state.py](https://github.com/OpenHands/software-agent-sdk/blob/main/openhands-sdk/openhands/sdk/conversation/state.py)
- The Agent Server has REST, WebSocket and configurable webhooks for events — [agent_server README](https://github.com/OpenHands/software-agent-sdk/blob/main/openhands-agent-server/openhands/agent_server/README.md)
- Canvas "can connect to multiple agent backends" and lets you "switch between local, remote, and cloud
  agents" — [README](https://github.com/OpenHands/OpenHands)

**Paseo**
- Agent record: `lastStatus` (`initializing`, `idle`, `running`, `error`, `closed`),
  `requiresAttention`, `attentionReason` (`finished`, `error`, `permission`), free `labels`
  (`Record<string,string>`) and plugin-owned `metadata` that "Paseo stores and forwards and never reads";
  state changes stream to clients over WebSocket — [docs/data-model.md](https://github.com/getpaseo/paseo/blob/main/docs/data-model.md); [docs/agent-lifecycle.md](https://github.com/getpaseo/paseo/blob/main/docs/agent-lifecycle.md)
- Connected hosts: a daemon can route to other daemons; `list_agents`, `get_agent_status`,
  `create_agent` accept a `serverId`; the parent's Subagents track shows children across hosts — [docs/connected-hosts.md](https://github.com/getpaseo/paseo/blob/main/docs/connected-hosts.md)

**Archon**
- Attention queue API: `GET /api/runs/attention`, SSE `/api/runs/attention/stream` with
  `Last-Event-ID` resume, `POST /api/runs/{runId}/attention/labels` to set labels on a wait — [reference/api.md](https://github.com/coleam00/Archon/blob/dev/packages/docs-web/src/content/docs/reference/api.md)
- `GET /api/dashboard/conversations` (active and queued work), SSE `/api/stream/__dashboard__`
  (multiplexed workflow events), `GET /api/health` with concurrency counts; OpenAPI at `/api/openapi.json` — same source
- Per-item decisions are on the work item: `value.stage`, `value.facts.build.status`
  (`next|asking|ready|parked`), `value.facts.merge.status` (`waiting|asking|merged|returned|parked`) — [archon-cli queues skill](https://github.com/coleam00/Archon/blob/dev/.claude/skills/archon-cli/operate/queues.md)

**Orchestrator.inc (AO)**
- Board lanes (Working, Needs you, In review, Ready to merge); display status (`working`,
  `needs_input`, `ci_failed`, `mergeable`) "is never stored", it is computed at read time from durable
  facts in SQLite — [docs/architecture.md](https://github.com/OrchestratorInc/agent-orchestrator/blob/main/docs/architecture.md); earlier notes [alternatieven_orkestratie.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/alternatieven_orkestratie.md)
- OpenAPI (425 paths) with SSE `GET /api/v1/events` (replay after a sequence, `Last-Event-ID`),
  `/api/v1/approvals/stream`, `/api/v1/notifications/stream`, `/api/v1/webhook` — [openapi.yaml](https://github.com/OrchestratorInc/agent-orchestrator/blob/main/backend/internal/httpd/apispec/openapi.yaml)

**Multica**
- Task queue statuses in Postgres: `queued`, `deferred`, `dispatched`, `running`,
  `waiting_local_directory`, plus terminal states — [agent.sql](https://github.com/multica-ai/multica/blob/main/server/pkg/db/queries/agent.sql)
- CLI: `issue status`, `issue assign`, `issue runs`, `issue run-messages`, `issue usage`, `issue
  rerun`, labels — [server/cmd/multica/cmd_issue.go](https://github.com/multica-ai/multica/blob/main/server/cmd/multica/cmd_issue.go)
- The published OpenAPI ("Multica Public API v1") covers only plugin context, issues, comments, task
  messages and storage; its server is `https://plugin-api.multica.ai/v1` — [openapi.yaml](https://github.com/multica-ai/multica/blob/main/server/pkg/publicapi/v1/openapi.yaml)

**Symphony**
- Status surface is OPTIONAL: dashboard at `/`, `GET /api/v1/state` (running, retrying, token totals,
  rate limits), `GET /api/v1/<issue_identifier>`; "Endpoints SHOULD be read-only except for operational
  triggers like `/refresh`" — [SPEC.md §13.7](https://github.com/openai/symphony/blob/main/SPEC.md)

**Vibe Kanban**
- MCP task server tools for workspaces, sessions, task attempts, issues, tags, assignees — [crates/mcp/src/task_server/tools](https://github.com/BloopAI/vibe-kanban/tree/main/crates/mcp/src/task_server/tools)

**Gas Town**
- Telemetry goes out as standard OTLP to any OTLP backend; best-effort, off unless an endpoint is set — [otel-architecture.md](https://github.com/gastownhall/gastown/blob/main/docs/design/otel/otel-architecture.md)
- Agent control today is tmux `send-keys` injection; a "Factory Worker API" is proposed to replace it — [agent-api-inventory.md](https://github.com/gastownhall/gastown/blob/main/docs/design/agent-api-inventory.md)

### Inferences
- For lighthouse's grouping (Questions, Returned, Running, Parked, Queue, Night, To clean up) no tool has
  the same buckets. Paseo is the only one where lighthouse can attach its own bucket to every agent
  without an upstream change (`labels`, `metadata`). Kenn Forge worklists could carry the *Queue*
  (ranked, sectioned, with caveats) but not per-run status.
- A tool's "needs you" or "waiting_for_confirmation" status is close to lighthouse's permission-prompt
  signal (`permission.json`). Consuming it would replace one lighthouse hook, but only for runs the tool
  launched.
- Statuses differ per tool (OpenHands 8, Paseo 5 + attention reason, Orca 4, Kenn Forge 4-5, AO derived).
  No common schema exists, so lighthouse needs one mapping per adapter. This repeats the earlier finding
  that no tool documents a standard event schema.

### Gaps
- Kenn Forge `/events` SSE payload types and whether the snapshot exposes per-agent status were not read
  (401 locally; not found in repo docs).
- Whether OpenHands Canvas shows agents of several backends *at once* or only the selected one: the
  README says "switch", which suggests one at a time; not verified.
- Multica's internal (non-plugin) HTTP API used by its CLI is not published as OpenAPI; its stability is
  unknown.

## 2. Dispatcher: concurrency limits, queues, ordering, scheduling, resource and usage brakes; can an external layer control them?

### Takeaway
Three tools have a real dispatcher with a concurrency cap and ordering: Symphony (spec; global and
per-state caps; priority then age), Multica (per-runtime cap 1-50, default 6; priority then age) and
Gas Town (`scheduler.max_polecats`, batch size, spawn delay). Archon caps per *provider* across all
processes and has holds; Orca's coordinator caps at 4 by default; Paseo Hub has `max_concurrency` per
trigger; OpenHands has `max_concurrent_runs` per server. Kenn Forge, T3 Code (outside workflows), AO and
Vibe Kanban have no run-level dispatcher. None has lighthouse's combination of a usage brake, a memory
brake and milestone/blocker-weighted ordering. In every dispatcher-bearing tool the ordering rule is
internal; an outside layer can only pick *what* to submit and *when*.

### Cited Findings

**Symphony (spec plus Elixir reference)**
- `agent.max_concurrent_agents` (default 10) and `agent.max_concurrent_agents_by_state`; `available_slots
  = max(max_concurrent_agents - running_count, 0)` — [SPEC.md §5, §8.3](https://github.com/openai/symphony/blob/main/SPEC.md)
- Sort order: `priority` 1..4 ascending first, then `created_at` oldest first, then identifier — [SPEC.md §8.2](https://github.com/openai/symphony/blob/main/SPEC.md)
- Adapter-derived `dispatchable` boolean "for provider-specific rules that the generic scheduler cannot
  infer safely, such as assignment, board membership, or blocker semantics" — [SPEC.md §4.1.1](https://github.com/openai/symphony/blob/main/SPEC.md)
- Retries with backoff `min(10000 * 2^(attempt-1), max_retry_backoff_ms)`; stall detection kills a worker
  after `codex.stall_timeout_ms` (default 300000) — [SPEC.md §8.4, §8.5](https://github.com/openai/symphony/blob/main/SPEC.md)
- Non-goal: "General-purpose workflow engine or distributed job scheduler" and "Rich web UI or
  multi-tenant control plane" — [SPEC.md §2.2](https://github.com/openai/symphony/blob/main/SPEC.md)
- Correction to the earlier notes (which said Linear only): the reference repo now holds tracker
  adapters for Linear, GitHub, GitLab, Jira and Asana; a commit on 2026-09-09 is "Use Bearer
  authentication for GitLab API requests (#124)"; last push 2026-09-15 — [elixir/lib/symphony_elixir](https://github.com/openai/symphony/tree/main/elixir/lib/symphony_elixir); [commits](https://github.com/openai/symphony/commits/main)

**Multica**
- `DefaultMaxConcurrentTasks = 6`, range 1-50 — [agentconfig/concurrency.go](https://github.com/multica-ai/multica/blob/main/server/internal/agentconfig/concurrency.go)
- `multica runtime concurrency <runtime-id> <limit|none>` sets or clears a runtime-wide cap via PATCH
  `max_concurrent_tasks` — [cmd_runtime.go](https://github.com/multica-ai/multica/blob/main/server/cmd/multica/cmd_runtime.go)
- `ClaimAgentTask`: per-(issue, agent) serialization; only on an `online`, recently seen runtime; order
  `ORDER BY atq.priority DESC, atq.created_at ASC, atq.id ASC` — [agent.sql](https://github.com/multica-ai/multica/blob/main/server/pkg/db/queries/agent.sql)
- CLI `issue reorder <id>` and queued-agent switching exist; scheduler jobs include usage accounting
  (`jobs_task_usage.go`) and autopilot quotas — [cmd_issue.go](https://github.com/multica-ai/multica/blob/main/server/cmd/multica/cmd_issue.go); [server/internal/scheduler](https://github.com/multica-ai/multica/tree/main/server/internal/scheduler)

**Gas Town**
- `scheduler.max_polecats` (-1 direct dispatch, N>0 deferred), `scheduler.batch_size` (default 1),
  `scheduler.spawn_delay`; `toDispatch = min(capacity, batchSize, readyCount)`; runs at step 14 of a
  3-minute daemon heartbeat; `gt scheduler pause|resume|run|clear` — [docs/design/scheduler.md](https://github.com/gastownhall/gastown/blob/main/docs/design/scheduler.md)
- Active polecats are counted by scanning tmux sessions, both scheduled and directly slung, "because API
  rate limits, memory, and CPU are shared resources" — same source
- Readiness comes from `bd ready` (Beads dependency graph); scheduling state lives on ephemeral "sling
  context" beads — same source

**Archon**
- `concurrency.maxConversations` (default 10, env `MAX_CONCURRENT_CONVERSATIONS`);
  `concurrency.providers.<id>: N` caps attempts per provider "across every Archon process sharing this
  database"; no default caps; retry backoff holds no slot; a rate limit "never lowers the cap" — [getting-started/configuration.md](https://github.com/coleam00/Archon/blob/dev/packages/docs-web/src/content/docs/getting-started/configuration.md)
- `archon hold set` on install, project or item; `hold allow` exceptions — [reference/cli.md](https://github.com/coleam00/Archon/blob/dev/packages/docs-web/src/content/docs/reference/cli.md)
- Runs API: start, cancel, resume, abandon, approve, reject, respond, answer, signal, end-turn; starts
  can return `queued-capacity` — [reference/api.md](https://github.com/coleam00/Archon/blob/dev/packages/docs-web/src/content/docs/reference/api.md)
- The bundled SDLC pack has intake, build queue ("claims the best waiting triaged item, or the one
  `number` names"), merge queue (merge through a gate, return, ask, or wait for checks) and
  `maintainers.json` trust; the merge gate requires green CI at the PR head — [queues skill](https://github.com/coleam00/Archon/blob/dev/.claude/skills/archon-cli/operate/queues.md)

**Orca**
- Orchestration coordinator: `MAX_CONCURRENT_DEFAULT = 4`, overridable via the `maxConcurrent` RPC
  param; takes ready tasks in DB order and creates at most one worker terminal per tick — [coordinator.ts](https://github.com/stablyai/orca/blob/main/src/main/runtime/orchestration/coordinator/coordinator.ts)
- Tasks `pending|ready|dispatched|completed|failed|blocked`; `worker-start/stop/release`,
  `--retry-of`, `approve`/`deny` of worker permission prompts — [cli/orchestration.mdx](https://github.com/stablyai/orca/blob/main/docs/site/content/docs/cli/orchestration.mdx)

**Paseo / Paseo Hub**
- Hub trigger config has optional `max_concurrency`; scheduled occurrences count toward it — [hub docs/scheduled-triggers.md](https://github.com/getpaseo/hub/blob/main/docs/scheduled-triggers.md); [schema.ts](https://github.com/getpaseo/hub/blob/main/src/triggers/configuration/schema.ts)
- "Hub owns conversation keys, trigger policy, execution records, and the mapping to workspace/agent IDs.
  None of these routing concepts are part of the generic daemon RPCs" — [docs/hub.md](https://github.com/getpaseo/paseo/blob/main/docs/hub.md)
- A code search for `maxConcurrent` in the daemon finds only git-command and UI limits, no agent cap — [code search](https://github.com/search?q=repo%3Agetpaseo%2Fpaseo+maxConcurrent&type=code)

**OpenHands**
- `max_concurrent_runs` ("Override the conversation-step concurrency limit") is set at `POST /api/init`
  on the Agent Server — [init_router.py](https://github.com/OpenHands/software-agent-sdk/blob/main/openhands-agent-server/openhands/agent_server/init_router.py)

**T3 Code**
- Workflows: whole-workflow `concurrency: 4`, step pools `within("builders", { limit: 4 })`, waiting
  runs "show as Queued in FIFO order"; webhooks rate-limited to 60 runs/min — [docs/user/workflows.md](https://github.com/pingdotgg/t3code/blob/main/docs/user/workflows.md)
- `t3_queue` is a per-thread message queue (`edit`, `promote_to_steer`), not a dispatch queue — [McpHttpServer.ts](https://github.com/pingdotgg/t3code/blob/main/apps/server/src/mcp/McpHttpServer.ts)
- Outside callers can launch, wait, interrupt and `t3_thread_force_stop`; `clientRequestId` makes
  launch idempotent — earlier profile [t3_code.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/t3_code.md)

**Orchestrator.inc (AO)**
- Session control: `POST /api/v1/sessions/{id}/kill`, `/send`, `/stop-turn`, `/restore`;
  `/api/v1/orchestrators/delegate` — [openapi.yaml](https://github.com/OrchestratorInc/agent-orchestrator/blob/main/backend/internal/httpd/apispec/openapi.yaml)
- Usage-limit handling: domain types `usage_limit`, a migration `usage_limit_auto_resume`, and Codex
  account capacity and switching — [repo tree](https://github.com/OrchestratorInc/agent-orchestrator/tree/main/backend/internal/domain)
- A code search for a global session cap found only `maxConcurrentVersionMoves` and
  `maxConcurrentUpdateChecks = 2` — [code search](https://github.com/search?q=repo%3AOrchestratorInc%2Fagent-orchestrator+maxConcurrent&type=code)

**Kenn Forge**
- No agent-run concurrency cap or dispatch queue was found. It does have a prompt queue per session
  ("Queue drains one prompt per `end_turn`") and a devbox launch queue "keyed by item and host" — [context/workspace-runtime-lifecycle.md](https://github.com/kenn-io/forge/blob/main/context/workspace-runtime-lifecycle.md); [context/fleet-architecture.md](https://github.com/kenn-io/forge/blob/main/context/fleet-architecture.md)
- Missing for an outside dispatcher: a stop/kill endpoint per agent session, a session id the caller
  sets, target-version discovery; lighthouse stops software-profile runs with systemctl, podman and pkill — [workplace.md](../../../../../docs/workplace.md); earlier profile [kenn_forge.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/kenn_forge.md)

**Vibe Kanban**
- No dispatcher cap found; `concurrency` hits in a code search are only GitHub workflow keys and a Rust
  crate — [code search](https://github.com/search?q=repo%3ABloopAI%2Fvibe-kanban+concurrency&type=code)

### Inferences
- **Override surface, per tool.** Where a dispatcher exists, an outside layer can set the *cap* (Multica
  CLI, Gas Town `gt config`, Archon global YAML, OpenHands `/api/init`, Symphony `WORKFLOW.md` reloaded
  live) and can *pause* (Gas Town, Archon holds). No tool takes an externally computed order; Symphony
  comes nearest through the tracker `priority` field and the adapter `dispatchable` flag, and Multica
  through the task `priority` column. To keep lighthouse's ordering, lighthouse must submit one run at a
  time and leave the tool's cap above its own.
- **Brakes.** Usage brakes exist as per-provider caps (Archon), usage-limit auto-resume (AO), token and
  rate-limit accounting (Symphony) and a resource-motivated cap (Gas Town). None reads the Claude
  subscription percentage or host `MemAvailable` the way lighthouse's brake does. These brakes stay
  lighthouse's.
- **Kill and session id.** Kenn Forge, which lighthouse already uses, is the weakest here: no kill
  endpoint. AO (`kill`), Archon (`cancel`, `abandon`), T3 (`force_stop`), Orca (`worker-stop`), OpenHands
  and Paseo (cancel/archive) all expose a stop. No tool lets the caller set the harness session id the
  way `claude --session-id` does; T3's `clientRequestId` and Paseo's journalled agent id give idempotency
  instead.
- **Two tools are a dispatcher.** Archon's SDLC pack and Symphony overlap lighthouse's *policy*, not
  just its execution: Archon has trust lists, Returned, parked, holds and a merge gate at the head SHA,
  and Symphony has the tracker poll, claim, reconcile and stall loop. Building on either means replacing
  lighthouse's tick, not sitting on top of it.

### Gaps
- Gas Town's order among ready beads (priority or FIFO) is not stated in the scheduler doc; not checked
  in code.
- Orca's `listTasks({ ready: true })` ordering was not read; assumed DB order.
- Whether Multica's cap can be set per agent as well as per runtime was not confirmed (the field exists
  on runtimes; `agent_concurrency_test.go` hints at an agent-level check).

## 3. Where does run state live, and is it reachable over open protocols?

### Takeaway
Only Symphony keeps no database: the tracker plus the filesystem are the state, which is how lighthouse
treats the forge. Every other candidate keeps run state in its own store: SQLite (Kenn Forge, AO,
Archon, Paseo), Postgres (Multica, Archon optional, Paseo Hub), JSON files (Paseo), or a Dolt-backed
git ledger (Gas Town Beads). Access is mostly self-describing HTTP (OpenAPI at Archon, AO, Kenn Forge,
OpenHands) with SSE or WebSocket streams, plus MCP (T3, Kenn Forge, Vibe Kanban, Paseo). ACP is used
*downward* to drive harnesses (OpenHands, Kenn Forge, T3), never as a control API upward. OpenTelemetry
export is real only in Gas Town (OTLP).

### Cited Findings
- Symphony: "Restart recovery is tracker-driven and filesystem-driven (without a durable orchestrator
  DB)"; goal "Support tracker/filesystem-driven restart recovery without requiring a persistent
  database" — [SPEC.md §2.1, §7.4](https://github.com/openai/symphony/blob/main/SPEC.md)
- AO: "Storage layer persists minimal facts" in SQLite with a `change_log` table fed by triggers;
  status derived on read — [docs/architecture.md](https://github.com/OrchestratorInc/agent-orchestrator/blob/main/docs/architecture.md)
- Archon: runs, events and items in its own DB, shared by server, CLI and detached runs; provider
  concurrency is enforced "across every Archon process sharing this database" — [configuration.md](https://github.com/coleam00/Archon/blob/dev/packages/docs-web/src/content/docs/getting-started/configuration.md); `archon state get work/<issue>` — [queues skill](https://github.com/coleam00/Archon/blob/dev/.claude/skills/archon-cli/operate/queues.md)
- Archon writes its decision onto the forge too: "The verdict becomes the item's stage and a route
  label" — [queues skill](https://github.com/coleam00/Archon/blob/dev/.claude/skills/archon-cli/operate/queues.md)
- Paseo: JSON stores per agent and schedule, plus `paseo.db` (SQLite) for timelines and message queues;
  "JSON stores have no schema-versioning/migration framework" — [docs/data-model.md](https://github.com/getpaseo/paseo/blob/main/docs/data-model.md)
- Multica: Postgres tables such as `agent_task_queue`; Multica issues are native to Multica (its docs
  compare it with Linear and Jira) — [agent.sql](https://github.com/multica-ai/multica/blob/main/server/pkg/db/queries/agent.sql); [docs compare/linear-jira](https://github.com/multica-ai/multica/tree/main/apps/docs/content/docs/compare)
- Gas Town: work and scheduling state are beads (Dolt storage, git-backed); ephemeral sling-context beads
  hold scheduling JSON — [scheduler.md](https://github.com/gastownhall/gastown/blob/main/docs/design/scheduler.md); [dolt-storage.md](https://github.com/gastownhall/gastown/blob/main/docs/design/dolt-storage.md)
- Kenn Forge: a local SQLite mirror of forge data plus workspace and runtime rows; the hub owns provider
  facts and launch specs for the fleet — [fleet-architecture.md](https://github.com/kenn-io/forge/blob/main/context/fleet-architecture.md); earlier profile [kenn_forge.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/kenn_forge.md)
- OpenAPI documents: Archon `/api/openapi.json`; AO `backend/internal/httpd/apispec/openapi.yaml`; Kenn
  Forge `/api/v1/openapi.json` (`info.version` 0.1.0); Multica only for the plugin API — sources above
- Gas Town emits OTLP and says "You are not obligated" to use its default backends — [otel-architecture.md](https://github.com/gastownhall/gastown/blob/main/docs/design/otel/otel-architecture.md)
- ACP is the harness-facing protocol: OpenHands runs "any ACP-compatible agent"; Kenn Forge has warm ACP
  processes for `claude-agent-acp` and `codex-acp` — [OpenHands README](https://github.com/OpenHands/OpenHands); [kenn_forge.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/kenn_forge.md)

### Inferences
- Lighthouse's "forge is the shared, open state" is shared only by Symphony (by design) and partly by
  Archon (it writes a route label but keeps the truth in its DB). For every other tool, a run exists
  first in the tool's private store. Lighthouse would then hold two sources of truth, the forge board and
  the tool's run table, and must reconcile them every tick, as it already does with Kenn Forge workspaces
  (`AdoptSessions`, `ErrGone`).
- An open protocol at the controller level does not exist. Each OpenAPI is the vendor's own schema. MCP
  gives a uniform *transport*, not a uniform run model. The thinnest portable seam stays lighthouse's own
  eight-method workplace interface, with one adapter per tool.

### Gaps
- No candidate documents CloudEvents or any shared run-event schema (repeats the earlier finding).
- Archon's DB schema stability policy and Kenn Forge's API deprecation policy were not found.

## 4. Lock-in signals: cloud accounts, relays, proprietary protocols, open-core, license, API stability, governance

### Takeaway
Cleanest: Symphony (Apache-2.0 spec, no DB, no account, but quiet since 2026-09-15), Archon (MIT, no
account, self-hosted, but a fast-moving API), Gas Town (MIT, OTLP, but last push 2026-11-14 and tmux
injection), Paseo plus Paseo Hub (Apache-2.0, self-hosted Hub, optional relay, bus factor 1), Kenn
Forge (MIT, local, but pre-1.0 with weekly breaking releases and no stop endpoint). Strongest lock-in:
Multica (source-available "Multica License" plus `/ee`, own issue tracker, plugin API hosted at
`plugin-api.multica.ai`) and AO (remote hosts need an AO account sign-in and a Cloudflare tunnel;
telemetry includes the GitHub username). T3 Code is MIT but its policy auto-closes extension and
plugin proposals, and outside MCP needs OAuth with 30-day sign-ins.

### Cited Findings
- **Multica** — "The Multica License does not apply to the files in the `server/ee/` and `packages/ee/`
  directories"; Part I: no hosted service to third parties and no embedding in a commercially
  distributed product without a commercial license from Index Labs (Hong Kong) Limited, "whether or not
  you charge for it" — [LICENSE](https://github.com/multica-ai/multica/blob/main/LICENSE); EE "Interim Terms" — [server/ee/LICENSE](https://github.com/multica-ai/multica/blob/main/server/ee/LICENSE)
- **AO** — "AO account sign-in is required for desktop remote hosts"; "No inbound ports: devices reach
  the VM through a Cloudflare tunnel"; remote hosts are "experimental" — [docs/self-hosted-remote.md](https://github.com/OrchestratorInc/agent-orchestrator/blob/main/docs/self-hosted-remote.md). Telemetry "includes an installation ID and your GitHub username"; paid cloud tiers $20 and $40 per month — earlier notes [alternatieven_werkplekken.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/alternatieven_werkplekken.md), [alternatieven_orkestratie.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/alternatieven_orkestratie.md)
- **Paseo** — LICENSE: Apache-2.0 except third-party parts (GitHub shows NOASSERTION) — [LICENSE](https://github.com/getpaseo/paseo/blob/main/LICENSE). Hub: "Self-hosted automation for Paseo daemons", Apache-2.0, "early development. Expect breaking changes and data loss"; default origin `https://hub.paseo.sh` when no URL is given; the relay "has no role in Hub enrollment, authentication, dispatch, or reconnects" — [getpaseo/hub README](https://github.com/getpaseo/hub); [docs/hub.md](https://github.com/getpaseo/paseo/blob/main/docs/hub.md). The relay is a separate Apache-2.0 repo `getpaseo/paseo-relay` — [org repos](https://github.com/getpaseo)
- **T3 Code** — "Architecture overhauls (extensions, plugins, new connection methods)" are auto-closed — [CONTRIBUTING.md](https://github.com/pingdotgg/t3code/blob/main/CONTRIBUTING.md); outside MCP uses OAuth, sign-ins last 30 days — [outside-agents.md](https://github.com/pingdotgg/t3code/blob/main/docs/user/outside-agents.md)
- **Kenn Forge** — MIT, company-backed (Kenn Software), pre-1.0 (`info.version` 0.1.0), ~1 release a
  week, no CONTRIBUTING, no public deprecation policy — earlier profile [kenn_forge.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/kenn_forge.md)
- **OpenHands** — MIT for both Canvas and the SDK/Agent Server; Canvas "can optionally" run agents on
  OpenHands Cloud or Enterprise — [README](https://github.com/OpenHands/OpenHands); [software-agent-sdk](https://github.com/OpenHands/software-agent-sdk)
- **Archon** — MIT, default branch `dev`, last push 2026-12-09; one forge plugin (`forge-github`) in the
  repo, behind a forge plugin contract with a conformance suite — [repo](https://github.com/coleam00/Archon); [plugins](https://github.com/coleam00/Archon/tree/dev/plugins); [packages/forge](https://github.com/coleam00/Archon/tree/dev/packages/forge/src)
- **Symphony** — Apache-2.0; "low-key engineering preview"; last push 2026-09-15 (release 0.0.3) — [repo](https://github.com/openai/symphony); [commits](https://github.com/openai/symphony/commits/main)
- **Gas Town** — MIT; last push 2026-11-14 — [repo](https://github.com/gastownhall/gastown)
- **Vibe Kanban** — Apache-2.0; company shut down 2026-04-10; commits on 2026-12-05 are security fixes
  and a version bump by one maintainer; the tree still has `crates/remote` (billing, GitHub app) and a
  `relay-tunnel` crate — [shutdown post](https://vibekanban.com/blog/shutdown); [commits](https://github.com/BloopAI/vibe-kanban/commits/main); [crates](https://github.com/BloopAI/vibe-kanban/tree/main/crates)
- **Orca** — MIT, ships several times a day, CLI calls boot Electron (~1.7 CPU-s each, issue #60389) — earlier profile [orca.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/orca.md)

### Inferences
- License alone does not decide openness at this layer. The practical lock-in comes from (a) where the
  queue and run truth live (own DB versus forge), (b) whether remote or multi-host needs the vendor's
  account or relay (AO yes; Paseo, Kenn Forge and OpenHands no), and (c) how fast the API moves without
  a contract (Kenn Forge, Archon, Orca, AO all ship near-daily).
- Multica is the only candidate where building lighthouse *as a product others host* would itself need a
  commercial license.

### Gaps
- Whether AO's local daemon API works fully without an AO account (local-only use) was not verified.
- Governance (who merges, any foundation) is undocumented for every candidate; none is in a foundation.

## 5. Which candidates let lighthouse keep the policy while the tool does execution and UI?

### Takeaway
Best fit for "lighthouse decides what, when, how many and in what order; the tool runs and shows":
**Paseo** (daemon API with create/cancel/archive, free labels and metadata per agent, multi-host
routing, attention reason `permission`, no cap of its own to fight; Hub optional), **OpenHands Agent
Server** (REST, WebSocket and webhooks, explicit `waiting_for_confirmation` and `stuck`, per-server
`max_concurrent_runs` that lighthouse can set high), and **Kenn Forge** as today (no dispatcher to
conflict with, but no kill, no caller-set session id and no run labels). T3 Code and Orca work as
executors but give the outside caller little write-back. Archon, Symphony, Multica, Gas Town and AO
each *are* a dispatcher with their own policy; lighthouse on top would duplicate or fight their queue.
Symphony's spec is the most useful as a *reference* for lighthouse's own tick, since it shares the
"tracker is the state, no DB" stance.

### Cited Findings
- Paseo daemon RPCs for agent creation, messaging, cancellation, archival and observation, with
  `server_info.features` capability checks; "do not silently fall back to creating a fresh agent when
  continuation was requested" — [docs/hub.md](https://github.com/getpaseo/paseo/blob/main/docs/hub.md)
- Paseo agent `labels` and `metadata` (plugin-owned, never read by Paseo) — [docs/data-model.md](https://github.com/getpaseo/paseo/blob/main/docs/data-model.md)
- OpenHands statuses and `max_concurrent_runs` — [state.py](https://github.com/OpenHands/software-agent-sdk/blob/main/openhands-sdk/openhands/sdk/conversation/state.py); [init_router.py](https://github.com/OpenHands/software-agent-sdk/blob/main/openhands-agent-server/openhands/agent_server/init_router.py)
- Kenn Forge agent-handoff API and MCP `spawn_workspace_with_agent` with `resume`; missing stop endpoint
  and session id — earlier profile [kenn_forge.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/kenn_forge.md); [workplace.md](../../../../../docs/workplace.md)
- T3: `t3_thread_launch` with `workspaceStrategy: existing_worktree` and idempotent `clientRequestId`;
  no outside label write — [t3_code.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/t3_code.md)
- Orca: `orca agent launch --worktree path:…`, `worktree set --comment --workspace-status`; plugin
  `agent.status.changed` — [orca.md](../2026-12-09-agentwerkplekken-en-lighthouse-strategie/orca.md)
- Archon build queue "claims the best waiting triaged item, or the one `number` names" — [queues skill](https://github.com/coleam00/Archon/blob/dev/.claude/skills/archon-cli/operate/queues.md)
- Symphony: the HTTP API "MUST NOT become REQUIRED for orchestrator correctness" — [SPEC.md §13.7](https://github.com/openai/symphony/blob/main/SPEC.md)

### Inferences
Rough fit as an execution and UI layer under lighthouse policy (+ good, ~ partial, - poor):

| Tool | Own dispatcher to fight? | Start / stop a specific run | Caller-set id or idempotent start | Write lighthouse state into view | Multi-host overview | Account or relay needed | Fit |
|---|---|---|---|---|---|---|---|
| Paseo (daemon) | no (Hub optional) | + create, cancel, archive | ~ journalled agent id | + labels, metadata | + connected hosts | no | best |
| OpenHands Agent Server | cap only, settable | + REST | ~ | ~ (not found) | ~ backend switch | no (Cloud optional) | good |
| Kenn Forge | no | ~ spawn yes, no kill | ~ MCP `resume` | ~ worklists, forge labels | + fleet hub | no | good, as today |
| T3 Code | only inside workflows | + launch, force_stop | + `clientRequestId` | - | ~ linked environments | OAuth for MCP | fair |
| Orca | coordinator (cap 4) only if used | + via CLI or plugin | ~ | ~ comment, status | + all hosts | no | fair (Electron CLI cost) |
| Vibe Kanban | no | ~ MCP sessions | ~ | ~ tags on issues | - | no | weak (maintenance mode) |
| AO | lanes, usage auto-resume | + kill, send | ~ | ~ | ~ remote via account | yes for remote | weak |
| Archon | yes (queues, holds, caps) | + cancel, abandon | ~ | + attention labels | ~ shared DB | no | competes |
| Symphony | yes (it is one) | n/a, in-process | n/a | n/a | - | no | reference only |
| Multica | yes (claim order, caps) | ~ rerun, status | ~ | + labels on its own issues | + runtimes | own server; license | competes |
| Gas Town | yes (`max_polecats`) | ~ `gt` CLI | ~ | ~ beads | ~ rigs | no | competes |

- Keeping things open is easiest when the tool has *no* dispatcher. A tool that has one pulls lighthouse
  into its ecosystem twice: its queue becomes the truth, and the forge board becomes a mirror.
- The minimal upstream asks that would make Kenn Forge as good a substrate as Paseo are the three
  already named: a per-session stop/kill endpoint, a caller-supplied session id, and labels or metadata
  on a workspace runtime. Paseo already has all three in some form.

### Gaps
- None of the "fit" ratings were tested end-to-end; they rest on docs and source.
- Whether OpenHands Agent Server conversations accept arbitrary labels or metadata from the caller was
  not checked.
- Paseo's behaviour when a lighthouse Claude Code hook blocks (exit 2) inside a Paseo-managed agent was
  not verified.
