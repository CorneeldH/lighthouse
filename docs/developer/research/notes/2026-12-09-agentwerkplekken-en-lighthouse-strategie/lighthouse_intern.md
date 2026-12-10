# Lighthouse intern: strategie, architectuur en integratienaden met agentwerkplekken

Bron: deze repo op `main` @ `c25c86263` (2026-12-09), plus read-only `gh api` op `CorneeldH/lighthouse`. Links below are relative to this file and resolve to the repo root. Docs zijn Nederlands; deze notities Engels.

## 1. What lighthouse is and does

### Takeaway
Lighthouse is one Go binary that (a) installs a "pack" of hooks/gates, skills and workflows into any repo so agent sessions (Claude Code, also Codex/OpenCode via AGENTS.md) are held to deterministic rules, and (b) on a controller host runs an unattended dispatcher (`lighthouse tick`) that starts, resumes, merges and returns issue runs in "workplaces", with `lighthouse serve` as a read-mostly web UI over one shared SQLite DB.

### Cited Findings
- "Lighthouse is one Go binary, `lighthouse`, that carries its packs inside it. `lighthouse init` copies a pack's skills, hooks, workflows and a managed block of `AGENTS.md` into a repository and records them in a manifest" — [docs/architecture/README.md:1-12](../../../../../docs/architecture/README.md)
- Every gate is Go code: harness runs `.claude/hooks/lighthouse/run.sh` → `lighthouse hook <name>`; skills call deterministic `lighthouse` subcommands instead of shell — [docs/architecture/README.md](../../../../../docs/architecture/README.md)
- `lighthouse tick` runs on a timer and "decides per served repo which issue runs and scheduled runs to start, resume, merge or give back, within the usage brake, while `lighthouse serve` shows the same state in a single-page app; both share one SQLite database" — [docs/architecture/README.md](../../../../../docs/architecture/README.md)
- Eight architecture areas: core, dispatcher, init, meta, packs (Go, Python, Shell, Node, PowerShell, Expo), product, server, usage — [docs/architecture/README.md table](../../../../../docs/architecture/README.md)
- Dispatcher: "Each tick builds one snapshot per served repo from the forge and the run state, decides on it with pure rules, and applies the decisions in a workplace (a local git worktree with a detached `claude -p`, or a kenn-forge workspace). All starts pass the same brake: the usage window, the free memory of the host and the free slots. The tick also merges a finished PR itself, on the SHA it measured, and hands workflow changes to the workflow pusher, so no session ever holds merge rights or a token with `workflow` scope." — [docs/architecture/dispatcher.md:64-72](../../../../../docs/architecture/dispatcher.md)
- Flow: `internal/dispatch` gather.go/snapshot.go → decide.go → apply.go; brake.go; `internal/runs` holds the claim (open row = claim) in SQLite; scheduled jobs (`archscan`, `mapplanned`, `maprefresh`, `measurerecovery`, `reflect`) via `[[schedule]]` + cron — [docs/architecture/dispatcher.md:74-99](../../../../../docs/architecture/dispatcher.md)
- The state shared by the chain is the forge issue (board, labels, `🤖` protocol comments), not a private admin — [docs/developer/strategie.md:38-40](../../../../../docs/developer/strategie.md)
- Version at last release section in CHANGELOG: v0.28.0, 2026-11-24 — [CHANGELOG.md](../../../../../CHANGELOG.md)

### Inferences
- Lighthouse is two products in one binary: a repo-level "agent discipline" layer (pack/core hooks + chain skills; works in any interactive Claude Code session) and a host-level "controller" (tick + workplace + serve). The second is the part that overlaps with agent-workplace tools.

### Gaps
- No public user count / adoption figures; audience list is ordered (Corneel → a befriended developer → CEDA colleagues → everyone).

## 2. Strategy, tenets, non-goals (S1–S9) and roadmap

### Takeaway
Strategy (Rumelt-style) diagnoses that with agents the bottleneck is intent, taste, context, attention and telemetry; policy is measured deterministic evidence through to merge, human keeps instructions/config/promotion, forge issue is the shared state, and "lighthouse provides the capability, each repo applies it". Nine explicit no's (S1–S9) — notably S4 (no second harness for runs, Codex stays reviewer), S5 (no own sandbox), S7 (no third forge), S8 (dispatcher Linux-only). Roadmap = ranked open milestones on the forge, not a doc list.

### Cited Findings
- Diagnosis: what limits an engineer with agents is "intent, taste, context, aandacht (attention), telemetrie" — [docs/developer/strategie.md:8-19](../../../../../docs/developer/strategie.md)
- Audience order: 1 Corneel, 2 a befriended developer, 3 CEDA colleagues, 4 everyone — [strategie.md:21-28](../../../../../docs/developer/strategie.md)
- Guiding policy (4 bullets): trust on measured deterministic evidence so the chain runs to merge (tick merges, canary per rule); human keeps instructions, configuration and promotion (pins, self-learning); forge issue is shared state (board, labels, comments); lighthouse provides the capability, each repo applies it — [strategie.md:30-43](../../../../../docs/developer/strategie.md)
- Deliberately not — [strategie.md:45-72](../../../../../docs/developer/strategie.md):
  - S1 product monitoring (lighthouse measures its own delivery process only)
  - S2 hosting on SDP or SRC: "SRC is een werkplek waarin een run draait, geen plek waar lighthouse zelf draait"
  - S3 a second database next to `lighthouse.db`
  - S4 a second harness for runs; Codex stays reviewer
  - S5 an own sandbox: podman, systemd and Unix permissions suffice
  - S6 automatic promotion of model, skill or configuration
  - S7 a third forge next to GitHub and GitLab
  - S8 dispatcher on Windows or macOS (Linux only)
  - S9 upstream work on own initiative (defect in external tool → issue here with upstream draft)
- Roadmap: "De roadmap zijn de milestones in hun rangorde op de forge … dit document houdt er geen lijst van bij." — [strategie.md:74-78](../../../../../docs/developer/strategie.md)
- Tenets in precedence order: A human sets intent+taste, chain does the rest on evidence (over human as ritual approver); B purpose of a practice over its human form (AI-native); C loud "could not check" over silent green; D a check over a judgement or a reminder; E one source over a copy that can drift; H every action as CLI command over UI-only action ("De UI van `lighthouse serve` draait op de API; API en CLI delen één Go-functie per handeling"); F overview first, zoom in; G few parts that provably add value over more machinery — [docs/developer/uitgangspunten.md](../../../../../docs/developer/uitgangspunten.md)
- Tenet E evidence explicitly cites "werkplek zonder kenn-forge" and "forge via REST" — [uitgangspunten.md:127-131](../../../../../docs/developer/uitgangspunten.md)
- Area no's (dispatcher): N1 second harness for runs; N2 dispatcher on Windows/macOS; N3 merging a PR not the run's own / per-repo switch to turn merging off; N4 own sandbox technique; N5 "Fixes in kenn-forge zelf; een defect daar wordt een issue hier"; N6 what you see of the controller in the SPA → server — [docs/developer/areas/dispatcher.md:32-45](../../../../../docs/developer/areas/dispatcher.md)
- Area no's (server): N1 second DB or Postgres; N2 authentication (tailnet is the access boundary, never `tailscale funnel`); N3 writing to the forge from the UI except milestone rank; N4 model suggestions on Priorities without repo direction as source; N5 what the controller decides → dispatcher — [docs/developer/areas/server.md:31-44](../../../../../docs/developer/areas/server.md)
- Open milestones (gh, 2026-12-09) with open/closed issue counts — [gh api repos/CorneeldH/lighthouse/milestones](https://github.com/CorneeldH/lighthouse/milestones):
  - #5 M4 — SURF Research Cloud als werkplek (0/0; pitch: SRC workspace as a workplace adapter "naast de kenn-forge-workspace uit M2", over SSH; prework against a VM/container on the Beelink; entry criteria: SRC collaboration with budget, access, permission to send code to external LLM API)
  - #12 Telemetrie: wat voegt elk onderdeel toe (0 open/19 closed)
  - #13 Kwaliteitspoorten per taalpack (3/37)
  - #14 Explore/exploit: lighthouse stelt zichzelf bij (3/6)
  - #15 Isolatie: runs zonder toegang tot geheimen van de host (1/0, "in shaping"; first direction: container as boundary, trimmed mounts, fine-grained run token without Workflows permission, separate Unix user only where needed, a canary that tries to read a host secret)
  - #18 Controller: betrouwbaar onbemand draaien (0/40)
  - #19 Veiligheidspoorten (1/16)
  - #20 Contract per onderdeel: code opnieuw genereren uit haar contract (0/0)
  - #21 Gebruikerstest: de tweede gebruiker op de eigen opzet (4/0)
  - #22 Platforms: groen op macOS en Windows (0/19)
  - #23 Controller: na een teruggave zelf verder (1/10)
  - #24 Levende docs (2/2)
  - #25 CLI eerst: elke handeling als CLI-commando (6/2; "Van de veertien operaties van de API hebben er twaalf geen volledig CLI-commando")
- Closed milestones: M0 Pakket, M1 Romp en zicht, M2 Dispatcher (64 issues), M3 Installeerbaar buiten de Beelink, Product: publiek met releases/website/gidsen, Kaarten, Werkplek-adapter zonder kenn-forge (8), GitLab-forge (46), Lighthouse zonder Python, De repo zonder Python, Statusmodel, Systeemoverzicht — [gh api …/milestones?state=closed](https://github.com/CorneeldH/lighthouse/milestones?state=closed)

### Inferences
- The strategic centre of gravity is trust/evidence (gates, canaries, tick merge, telemetry), not the workplace. Workplaces are an adapter seam that lighthouse deliberately keeps thin (S5, N4, N5) and that is planned to grow (M4 SRC adapter is explicitly "a third adapter").
- S4/N1 is the strongest constraint on adopting T3 Code or Orca as run engines: runs must stay Claude Code (`claude -p` / kenn-forge agent target); a tool that runs Codex or other agents as the worker would contradict S4 unless only used as UI/workplace host for Claude Code.
- Tenet H (CLI first) plus server N3 mean any external UI must be a consumer of lighthouse's CLI/JSON API, not a place where lighthouse-only actions live.

### Gaps
- The actual rank order of open milestones (milestoneprioriteit) is stored on the forge; I did not read the rank field, so the current #1 priority is not established here.

## 3. Workplace seam: interface, adapters, and what kenn-forge is used for

### Takeaway
`workplace.Workplace` (internal/workplace/workplace.go:104-121) is an 8-method interface (Prepare, Spawn, Sessions, Stop, Kill, Remove, Lookup, Discard) plus optional interfaces (Transcripts, OrphanChecker, GitMeter, Relocator, PermissionReader, PostFailedReader). Two adapters exist: `kennforge` (default; HTTP to kenn-forge for workspace lifecycle + agent handoff, fleet routes for remote nodes; systemd/podman for stop/kill; podman exec for transcripts) and `local` (git worktree + detached `claude -p` via `setsid -f`, /proc-based process marking). A shared contract suite (`internal/workplace/workplacetest`) is the acceptance test for any new adapter. Lighthouse uses kenn-forge ONLY as a workplace runtime; all PR/issue/board data comes from lighthouse's own forge layer.

### Cited Findings
- Interface (verbatim, internal/workplace/workplace.go:104-121):
  ```go
  type Workplace interface {
      Prepare(ctx context.Context, branch string) (Workspace, error)
      Spawn(ctx context.Context, ws Workspace, l LaunchSpec) (Session, error)
      Sessions(ctx context.Context, workspaceID string) ([]Session, error)
      Stop(ctx context.Context, workspaceID string, sessionIDs []string) error
      Kill(ctx context.Context, workspaceID string, sessionIDs []string) error
      Remove(ctx context.Context, workspaceID string, o RemoveOptions) error
      Lookup(ctx context.Context, workspaceID string) (Workspace, error)
      Discard(ctx context.Context, workspaceID string) error
  }
  ```
  — [internal/workplace/workplace.go:104-121](../../../../../internal/workplace/workplace.go)
- Types: `Workspace{ID, Path, Branch}`; `Session{Key, WorkspaceID, State, SessionID, UpdatedAt}` with stand mapping "working"→Working, "done"→Done, anything else→Waiting; `LaunchSpec{Repo, Issue, SessionID, Mode(start|resume), Profile, Prompt, Native(--model sonnet), InstructionsFile(--append-system-prompt-file), MCPConfig, Tools(--tools), Deny(--disallowedTools), AcceptOwnWork, Unset}` — [workplace.go:20-91](../../../../../internal/workplace/workplace.go)
- Sentinel errors adapters must use: `ErrNotAccepted`, `ErrUncertain`, `ErrDirty`, `ErrGone`, `ErrUnanswered`; `*OwnWorkError` from Prepare when workspace holds unpushed work — [workplace.go:163-195](../../../../../internal/workplace/workplace.go)
- Optional interfaces: `OrphanChecker.BranchNowhere`, `GitMeter{Dirty,Unpushed,Stand}`, `Relocator.Relocate`, `PermissionReader.Permission`, `PostFailedReader.PostFailed` (only kenn-forge on a remote node answers the measurement ones) — [workplace.go:123-161](../../../../../internal/workplace/workplace.go); `workplace.Transcripts` optional `Transcript(ctx, workspaceID, sessionID)` — [docs/workplace.md:254-259](../../../../../docs/workplace.md)
- Adapter is chosen by `[dispatch] workplace` in `host.toml`: `"kenn-forge"` (default) or `"local"`; any other value stops tick with an error. Selection code in `tickEnv.workplace` — [docs/tick.md:1390-1420](../../../../../docs/tick.md); [internal/cli/tick.go:98-130](../../../../../internal/cli/tick.go)
- Callers: apply (`internal/dispatch`) calls `Busy` and `Launch` (Launch = Prepare → runs.SetWorkplace → Spawn → runs.SetSession); `AdoptSessions` in the tick precheck; `Sweep` → `Cleanup` every tick — [docs/workplace.md:165-187, 565-589](../../../../../docs/workplace.md)
- Shared contract: "`internal/workplace/workplacetest` is het contract dat elke `workplace.Workplace`-adapter houdt … Een gedrag dat de ene adapter heeft en de andere niet, valt daar op." Invariant tests `internal/workplace/local/contract_test.go:TestContract` and `internal/workplace/kennforge/contract_test.go:TestContract` — [docs/workplace.md:558-563](../../../../../docs/workplace.md); [docs/architecture/dispatcher.md:120-122](../../../../../docs/architecture/dispatcher.md)
- The spec chose a shared suite (option A) explicitly because "M4 krijgt een derde adapter, en twee suites groeien uit elkaar" — [specs/2026-11-07-werkplek-zonder-kenn-forge-design.md:79-80](../../../../../docs/developer/planning/specs/2026-11-07-werkplek-zonder-kenn-forge-design.md)
- Local adapter design choice: headless `claude -p` detached with `setsid -f` was chosen over tmux (tmux would allow attach/answering prompts but needs a new stand hook, pty, trust-prompt workaround) and over a container per run; "Live meekijken (`tmux attach`) en een permissie-prompt met de hand beantwoorden … kan later een derde adapter worden." — [werkplek-zonder-kenn-forge spec:23-27, 66-80](../../../../../docs/developer/planning/specs/2026-11-07-werkplek-zonder-kenn-forge-design.md)
- Local adapter specifics: worktree under `<repo>/.claude/worktrees/`, state files under `${XDG_STATE_HOME}/lighthouse/dispatch/local/<owner>/<name>/` (workspaces/*.json, sessions/*/*.json + .pid, logs), workspace ID `local-<slug>-<6hex>`; process "mark" = env var `LIGHTHOUSE_CONTROLLER_RUN=<session_id>`, Stop/Kill via pidfd SIGTERM→SIGKILL after re-reading mark; Linux-only (/proc) — [docs/workplace.md:454-548](../../../../../docs/workplace.md)

What lighthouse uses kenn-forge for (all lifecycle, no item data):
- Prepare: `GET` workspaces, filter on `repo.provider == [forge] kind` and `repo.repo_path == [forge] repo` and `git_head_ref == branch`; else `POST /api/v1/repo/<kind>/<repo>/workspaces` and wait for status `ready` (60 s); then `workplace.FollowRemote` does git checkout/ff on the worktree — [docs/workplace.md:30-71](../../../../../docs/workplace.md)
- Spawn: writes a "carrier" JSON (`<statemap>/carriers/<workspace-id>.json`, 0600; version, repo, issue, session_id, mode, profile, args, env, unset, created_at) that the kenn-forge agent target consumes (contract tracked as paia#1661), then `POST /api/v1/workspaces/{id}/runtime/agent-handoffs` with `{"target_key","message"}`; three outcomes accepted / not accepted / uncertain with one re-read; never a second POST. Args include `--permission-mode auto`, `--strict-mcp-config`, `--append-system-prompt-file`, `--session-id`/`--resume`. Env exactly `LIGHTHOUSE_CONTROLLER_RUN` and `LIGHTHOUSE_STATE_DIR`; never a token — [docs/workplace.md:73-163](../../../../../docs/workplace.md)
- Sessions: `/api/v1/workspaces/{id}/runtime` on self — [internal/workplace/kennforge (endpoint strings)](../../../../../internal/workplace/kennforge/client.go)
- Remote nodes (fleet): every `/api/v1/<path>` becomes `/api/v1/fleet/hosts/<node_id>/<path>`; reachability from `GET /api/v1/snapshot?include_peers=true`; measured against forge v0.7.0. Content channel goes directly to `lighthouse serve` on the node via `/api/node/v1/` (launch, carrier, permission, transcript, follow, relocate, git, sessions, stop, kill, usage, markers) with bearer token — [docs/workplace.md:189-252](../../../../../docs/workplace.md)
- Transcripts: profile `software` runs claude in a shared podman devcontainer; adapter does `podman exec <c> sh -c <script>` to tar out `<session>.jsonl` and subagents; other profiles read `~/.claude/projects/<dir>` on host; remote node: tick mirrors via `GET .../transcript/{session}` into `mirror/<node>/<session>/` — [docs/workplace.md:254-288](../../../../../docs/workplace.md)
- Stop: unit `<unit_prefix><profile>-<basename(worktree_path)>`; `systemctl --user stop`, then `is-active` must be inactive/failed; for `software` profile also `podman ps --filter label=devcontainer.local_folder` + `pgrep/pkill -f <session-id>` per container, because "forge heeft geen stop-endpoint" — [docs/workplace.md:325-344](../../../../../docs/workplace.md)
- Kill: only claude processes of given session IDs (pgrep/pkill, podman exec for software); needed because kenn-forge refuses `--resume` (500 `submit initial message failed`) while the old claude lives (#206, #237) — [docs/workplace.md:346-366](../../../../../docs/workplace.md)
- Defaults/config: `[dispatch.forge] url = "http://127.0.0.1:8091"`, `token_file = ~/.kenn/forge/auth_token`, `unit_prefix` (required), `web_url`; profiles have `target_key` — [docs/tick.md:1405-1420](../../../../../docs/tick.md); host-assumptions rows for hostconfig.go:91,94 and stop.go — [docs/host-assumptions.md](../../../../../docs/host-assumptions.md)
- UI link into kenn-forge: `WorkspaceLink.tsx` links to `${forgeUrl}/terminal/<id>` "opens kenn-forge in a new tab" (changed from `/workspaces/<id>` for "the new kenn-forge" in v0.26.0) — [web/src/components/WorkspaceLink.tsx:9](../../../../../web/src/components/WorkspaceLink.tsx); [CHANGELOG.md v0.26.0 Fixed](../../../../../CHANGELOG.md)
- Also: `scheduled/reflect/sessions.go` derives kenn-forge worktree dirs (`work-<…>`) via `kennforge.WorktreeRoot` to find sessions — [internal/scheduled/reflect/sessions.go:35-41](../../../../../internal/scheduled/reflect/sessions.go)
- kenn-forge is pinned as a tool: `[pins.kenn-forge] kind="tool" repo="kenn-io/forge" version="0.10.0"` (bumped in #672) — [lighthouse.toml:94-97](../../../../../lighthouse.toml); [git log c6002e136](../../../../../CHANGELOG.md)

Verification that lighthouse does NOT use kenn-forge's PR/issue cache:
- `grep -rln kenn internal/*.go` (non-test, outside workplace/kennforge) hits only cli/tick.go, cli/nodes.go, hostconfig, dispatch apply (relocator comment), protocol/question.go, workplace, nodeserve, nodeapi, scheduled/reflect, pusher/sandbox, transcripts, server/forge.go — none in `internal/forge`, `internal/dispatch/gather.go` or `internal/forgecache` (my grep, 2026-12-09) — [R/internal](../../../../../internal)
- PR/issue/board/checks data comes from `forge.Forge` (GitHub REST/GraphQL, GitLab REST v4 + GraphQL), ~70 methods incl. `BoardItems`, `OpenPRsWithStatus`, `Checks`, `JobLog`, `MergePR(number, sha)`, `PullHeads`, `IssueClosingHeads`, `FindByMarker` — [internal/forge/forge.go:28-120](../../../../../internal/forge/forge.go)
- Lighthouse has its OWN ETag cache: `internal/forgecache` — "the persistent store behind the forge's ETag cache: one SQLite file next to the state database, shared by every lighthouse process. It is a cache, not state" — file `<state>/lighthouse/forge-cache.db`, table `entries(key, etag, link, body, used_at)`, MaxAge 7 days — [internal/forgecache/forgecache.go:1-53](../../../../../internal/forgecache/forgecache.go)
- State DB: `lighthouse.db` (`internal/store`, numbered atomic migrations) shared by serve, tick, run, telemetry — [internal/store/store.go:37](../../../../../internal/store/store.go); [docs/architecture/server.md:198-199](../../../../../docs/architecture/server.md)
- Skills/hooks use `lighthouse forge …` subcommands (one chain for GitHub and GitLab) — [docs/architecture/core.md "The chain on a forge"](../../../../../docs/architecture/core.md)
- Note: the kenn-forge MCP server in this Claude Code environment advertises PR/issue caching tools (kenn_forge_get_item_context etc.); that is the user's personal Claude Code config, not used by lighthouse code (no reference in internal/).

### Inferences
- The kenn-forge coupling is concentrated in ~1 package (`internal/workplace/kennforge`: adapter.go, client.go, fleet.go, mirror.go, nodeclient.go, node.go, stop.go, transcript.go) plus config keys and one UI link. Several behaviours compensate for kenn-forge gaps (no stop endpoint → systemd/podman; no session_id in hub `/runtime` → node-API; resume 500 while old claude lives → Kill). These workarounds are where host-specific assumptions accumulate (unit_prefix "as forge_agent.sh of the first host makes it").
- Because lighthouse fetches its own forge data with ETag caching, using kenn-forge's item cache would add a second source of PR/issue truth, contradicting tenet E ("één bron") and S3-spirit; the forge-cache.db is already a separate SQLite file justified as cache-not-state.

### Gaps
- I did not read kenn-forge's own API docs; endpoint list is from lighthouse's adapter/doc only (measured "aan forge v0.7.0" for fleet; pin now 0.10.0).

## 4. Forge seam

### Takeaway
`forge.Forge` is one interface with two implementations, GitHub (REST + GraphQL) and GitLab (REST v4 + GraphQL, self-hosted 19.4 EE Premium as first target, gitlab.com should work). A third forge is an explicit no (S7). Mixed GitHub/GitLab repos in one tick/serve install is a goal.

### Cited Findings
- Goals: one `forge.Forge` interface with forge-neutral types; GitHub first, GitLab second; all consumers (dispatch, overview, triage, server, cli) use the interface; "Gemengd in één installatie"; dispatcher works on GitLab too. Non-goal: "Een derde forge (no-go van de milestone)" — [specs/2026-11-08-forge-interface-design.md:22-52](../../../../../docs/developer/planning/specs/2026-11-08-forge-interface-design.md)
- GitLab constraints: BoardItems runs every tick (5 min) per repo, must cost fixed pages not per-issue calls; built-in status only via GraphQL widget; custom statuses *On hold* and *Controller* must be added on the top group — [forge-interface spec:56-80](../../../../../docs/developer/planning/specs/2026-11-08-forge-interface-design.md)
- Compile-time assertions `var _ Forge = (*GitHub)(nil)` and `var _ Forge = (*GitLab)(nil)`; shared contract `internal/forge/forgesuite`, fakes `forgetest`, `gitlabtest` — [internal/forge/forge.go](../../../../../internal/forge/forge.go); [docs/architecture/core.md](../../../../../docs/architecture/core.md)
- Only the tick merges; "A merge command in `lighthouse forge`" is rejected (core N2) — [docs/architecture/core.md Rejected approaches](../../../../../docs/architecture/core.md)
- Recent: GitLab token via glab or `git credential fill` (#658) — [git log b92128140](../../../../../CHANGELOG.md)

### Inferences
- An external tool that brings its own forge integration (T3 Code/Orca PR views, kenn-forge cache) would duplicate `internal/forge`; lighthouse's version is richer on board/status/blocker/protocol-comment semantics, which generic tools do not model.

### Gaps
- None material for this question.

## 5. UI: what lighthouse already has

### Takeaway
`lighthouse serve` is an HTTP API over SQLite + forge with an embedded React/Vite SPA (tabs: controller/runs, questions, returned, usage, priorities incl. milestones/dependencies, status kanban, telemetry, scheduled failures). It is deliberately read-mostly: the only forge write is milestone rank. No auth (tailnet boundary). There is no terminal/agent-interaction UI; the run's terminal is a link out to kenn-forge. Separately there are "kaarten" (maps) of the system on the docs site.

### Cited Findings
- serve "shows what the chain does: open questions, returned issues, runs, the usage windows, the priorities and the telemetry of trajectories … derives no status of its own; it shows what the tick, triage and the board decide" — [docs/architecture/server.md:178-186](../../../../../docs/architecture/server.md)
- API routes: `/api/health, /api/runs, /api/questions, /api/returned, /api/usage, /api/priorities, /api/priorities/milestone-ranks, /api/cleanup, /api/latest-comment, /api/scheduled/failures, /api/scheduled/seen, /api/telemetry/{components,coverage,timeline,trajectories,trajectories/{id}}, /api/openapi, /api/docs, /api/schemas`, plus `/api/node/` (machine-to-machine) — [internal/server/*.go (grep)](../../../../../internal/server/server.go); OpenAPI snapshot test `TestOpenAPISnapshot` — [server.md invariants](../../../../../docs/architecture/server.md)
- Writes: only milestone rank to forge (409 on stale), and `POST /api/scheduled/seen` to lighthouse.db — [server.md:203-207](../../../../../docs/architecture/server.md)
- Telemetry tab: Components (plan_review, spec_review, lane sdd vs native, model, harness; Found/Adopted/Cost/Recovered/…), Timeline, Trajectories, Coverage; reads DB read-only; labels "Observed, not caused" vs "Assigned by lighthouse" — [docs/telemetry-ui.md:1-45](../../../../../docs/telemetry-ui.md)
- Components in web/src: ControllerSection, RunRow, RunBlocks, QuestionList, ReturnedList, UsagePanel, ScheduledFailures, WorkspaceLink, priorities/, telemetry/, Tabs; Status tab kanban with five columns (#557) — [web/src/components](../../../../../web/src/components); [git log 7c8e6aee2](../../../../../CHANGELOG.md)
- Maps spec: six maps K1–K6 (chain, inside a session/guardrails, repo after init, system+roadmap, per harness, configuration) — [specs/2026-10-27-kaarten-design.md](../../../../../docs/developer/planning/specs/2026-10-27-kaarten-design.md)
- CLI-first direction: every serve API operation must get a CLI command returning the same JSON; CI parity check; anti-goals "Een CLI die een draaiende `serve` nodig heeft" and "Een subprocess per verzoek" — [specs/2026-12-08-cli-eerst-design.md](../../../../../docs/developer/planning/specs/2026-12-08-cli-eerst-design.md); milestone #25 (6 open)
- Auth: server N2 "the tailnet is the access boundary, never `tailscale funnel`" — [docs/developer/areas/server.md:34](../../../../../docs/developer/areas/server.md)

### Inferences
- The lighthouse UI is a control-tower/dashboard (what is the chain doing, what needs a human, what did it cost), not a workplace (no editor, terminal, diff review, chat). That is exactly the gap T3 Code/Orca/kenn-forge fill, so the clean split is: external tool = where you watch/steer one agent session; lighthouse serve = fleet-level state, questions, telemetry.
- The OpenAPI + CLI-JSON parity makes lighthouse a feasible data source for an external UI panel.

### Gaps
- No screenshots reviewed; I did not check whether serve exposes run transcripts/live output (it appears not; transcripts are linked via `transcript_url` to agentsview).

## 6. Distinctive vs commodity parts

### Takeaway
Distinctive: the deterministic gate pack with canary-proven blocking rules and "COULD NOT CHECK" semantics; issue/PR discipline skills with evidence tables; a dispatcher that merges itself on the measured SHA with a separated workflow pusher; cross-model review (Codex for spec/plan, roborev before PR); usage brake/gate on Claude subscription windows; trajectory telemetry with recovery-after-merge; pins for upstream drift; explore/exploit with human promotion. Commodity (overlapping external tools): worktree creation, starting/stopping an agent process, transcript viewing, PR/issue listing, a web dashboard.

### Cited Findings
- Gates: hook runtime exit codes 0 pass, 2 block, 3 `COULD NOT CHECK` (turned into block for hooks in `pack/core/hooks/blocking`); every blocking rule has a canary case (`TestEveryCoreReasonHasACanaryCase`), canary never skips — [docs/architecture/core.md Main flows/Invariants](../../../../../docs/architecture/core.md)
- Gate list (main-commit-gate, commit-test-gate, no-verify-check, bash-write-check, pr-create-gate, workflow-push-gate, memory-gate, md-link-check, worktree-check, permission-check, usage-gate, telemetry-collect-check, level-check) — [CLAUDE.md](../../../../../CLAUDE.md)
- Rejected: "A model or external detector in a hook that runs on every write: too slow, costs money, does not work offline" — [core.md Rejected approaches](../../../../../docs/architecture/core.md)
- Setup levels `light|standard|strict`, components with stand `log` — [CHANGELOG v0.26.0](../../../../../CHANGELOG.md)
- Merge safety invariants: tick merges only the commit it measured; refuses workflow change after push; merge token only to merge client; reviewer env has no token — [docs/architecture/dispatcher.md:101-119](../../../../../docs/architecture/dispatcher.md)
- Cross-model review: `review-spec`/`review-plan` run one Codex round (different model family, read-only, clean context) via `internal/review`; `write-pr` runs local roborev review (`internal/roborev`); `review-index` links findings to trajectories in lighthouse.db; `internal/review/compare` "measures what a second reviewer adds" — [core.md](../../../../../docs/architecture/core.md); [docs/review-index.md](../../../../../docs/review-index.md); [dispatcher.md:96-99](../../../../../docs/architecture/dispatcher.md)
- Pins: four kinds (skill, file, plugin, tool) with `lighthouse pins check`; pinned tools superpowers 7.0.2, kenn-forge 0.10.0, roborev 0.77.0, codex 0.174.0 — [docs/pins.md](../../../../../docs/pins.md); [lighthouse.toml:89-110](../../../../../lighthouse.toml)
- Usage gate: reads only the alarm of `lighthouse usage`; warns at prompt, interrupts, forces wrap-up at Stop; thresholds in host.toml — [docs/usage-gate.md](../../../../../docs/usage-gate.md)
- Self-learning: "hoeveel voegt een onderdeel toe, en wanneer?" per component (plan review, model, harness, lane, skill version), then explore/exploit; "lighthouse levert de vaardigheid, elke repo past haar toe" — [specs/2026-11-16-zelflerende-lighthouse-design.md](../../../../../docs/developer/planning/specs/2026-11-16-zelflerende-lighthouse-design.md); S6 forbids auto-promotion — [strategie.md:61-63](../../../../../docs/developer/strategie.md)
- Recent direction (last ~80 commits, Nov–Dec 2026): roborev fixes, usage parsing, scheduled-failure visibility (#579), write-pr interactive session guards PR and squash-merges green (#777), tenet H CLI-first (#772), complexity limits per function in pack/go and pack/node (#384), architecture docs per area with generator/check (#748), GitLab token via glab (#658), controller self-investigates a returned issue (#546), gitleaks workflow in pack/core (#669), GitHub security proposals in init (#616), Windows/macOS CI shards, Status kanban tab (#557), last text + transcript link in "Teruggegeven" (#624) — [git log --oneline -80](../../../../../CHANGELOG.md)

### Inferences
- Unique vs commodity mapping (my judgement): unique = gate pack + canaries, evidence-based PR bodies, tick self-merge on measured SHA + workflow pusher, Codex/roborev cross-model review with telemetry on its value, usage-window brake, trajectory telemetry/recovery measurement, pins. Commodity = worktree/agent lifecycle (`internal/workplace/local` re-implements what T3 Code/Orca/kenn-forge provide), transcript viewing (agentsview already used via `transcript_url`), PR list/status views, dashboard shell.
- The workplace layer is where lighthouse pays the most incidental complexity (systemd/podman/pidfd/carrier versioning/fleet 404 semantics) for commodity function; that is the natural place to lean on an external tool, but only behind the existing interface and contract suite.

### Gaps
- No measurement in repo of how much maintenance effort the kennforge adapter costs vs others (could be estimated from git log on internal/workplace/kennforge; not done).

## 7. Concrete integration sketches (T3 Code / Orca / kenn-forge cache)

### Takeaway
A new workplace = a new package `internal/workplace/<name>` implementing the 8 methods with the sentinel semantics, a `TestContract` against `workplacetest.Run` with its own Fixture, a new value for `[dispatch] workplace` wired in `internal/cli/tick.go` `tickEnv.workplace`, an ID prefix so adapters reject each other's IDs, docs rows in `docs/workplace.md` and `docs/host-assumptions.md`, and a pin if it is an external tool. Using an external tool purely as UI needs no adapter: it consumes lighthouse CLI/JSON or `/api/*` and links (like `WorkspaceLink` → kenn-forge `/terminal/<id>`). Using kenn-forge's forge cache would conflict with tenet E and is not needed.

### Cited Findings (seam requirements, all from repo)
- Selection point: `tickEnv.workplace(cfg, repo, stateDir, node, profile)` returns `local.Adapter` for `"local"` else `kennforge.Adapter`; unknown values must fail with the key named; key list for unknown-key check — [internal/cli/tick.go:98-130](../../../../../internal/cli/tick.go); [werkplek spec:85-99](../../../../../docs/developer/planning/specs/2026-11-07-werkplek-zonder-kenn-forge-design.md)
- ID prefix rule: methods given a foreign-prefixed ID return a plain error `workspace <id> is not a local workspace`, explicitly not `ErrGone` (else Cleanup marks it removed) — [docs/workplace.md:550-556](../../../../../docs/workplace.md)
- Spawn must start exactly the carrier args (`workplace.NewCarrier`): `--permission-mode auto --strict-mcp-config --allowedTools=… [--mcp-config] --append-system-prompt-file <abs> --session-id|--resume <uuid> [--model sonnet] <prompt>` with env `LIGHTHOUSE_CONTROLLER_RUN`, `LIGHTHOUSE_STATE_DIR`, and honour `unset` (token vars) — [docs/workplace.md:73-127, 477-481](../../../../../docs/workplace.md)
- Sessions must report `working|done|other` per session with the run's `session_id`, so `AdoptSessions` and decide work; stand is also derived from transcript (`Background`, `TurnOpen`) — [docs/workplace.md:165-187, 310-323, 482-486](../../../../../docs/workplace.md)
- Transcript must be readable at `~/.claude/projects/<ProjectDir>` or via optional `Transcripts` interface, else run is `ErrNotMeasurable` (telemetry, stall detection) — [docs/workplace.md:254-297](../../../../../docs/workplace.md)
- Kill must end only the given sessions' claude, never a foreign session in the same worktree; empty session ID refused — [docs/workplace.md:346-366](../../../../../docs/workplace.md); anti-goal "Een `Kill` die een interactieve sessie van de gebruiker raakt" — [werkplek spec:38-45](../../../../../docs/developer/planning/specs/2026-11-07-werkplek-zonder-kenn-forge-design.md)
- Prepare/Remove must never discard unpushed work (`OwnWorkError`, `ErrDirty`), use `workplace.FollowRemote` — [docs/workplace.md:38-71, 493-502](../../../../../docs/workplace.md)
- Permission prompts: the `permission-check` hook writes `<state>/runs/<run>/permission.json` so tick distinguishes waiting-for-permission from silent; runs use `--permission-mode auto` and `max_wait` — [CLAUDE.md permission-check](../../../../../CLAUDE.md); [docs/tick.md:1390-1408](../../../../../docs/tick.md)
- Planned third adapter already: M4 SRC adapter over SSH — [milestone #5](https://github.com/CorneeldH/lighthouse/milestone/5); and the local spec names a tmux-based adapter (attach, answer prompts) as possible later third adapter — [werkplek spec:23-27](../../../../../docs/developer/planning/specs/2026-11-07-werkplek-zonder-kenn-forge-design.md)

### Inferences (sketches; external tool capabilities must be verified by the external researchers)
- **T3 Code or Orca as `workplace.Workplace`** (`internal/workplace/t3code` / `.../orca`): Prepare → tool's "create worktree/workspace for branch" API (or fall back to `git worktree add` + register with tool), then `FollowRemote`; Spawn → tool's "start Claude Code session in workspace" with exact carrier args/env and a caller-chosen `--session-id` (hard requirement: the tool must let lighthouse pass the session UUID and argv, or at least report the Claude session ID back); Sessions → tool's session list/status mapped to working/done/waiting, matched on session_id; Stop/Kill → tool's stop endpoint per session (would remove the systemd/podman workarounds if the tool has a real stop); Remove → tool's delete-workspace with a dirty check honoured; Lookup → path+branch; Discard → cancel a pending launch. Transcripts: if the tool runs Claude Code on the same host/user, `~/.claude/projects` works unchanged; otherwise implement `Transcripts`. Needs: a programmatic API (HTTP/CLI/IPC) usable headless from a systemd timer — a desktop-only GUI app with no API cannot be an adapter. S4 means the tool must run Claude Code as the worker (not its own agent/Codex) for runs. S8: the dispatcher stays Linux, so a macOS-only desktop app could only be a remote node, which today only kenn-forge's fleet + node-API supports.
- **Tool as UI on top of lighthouse-dispatched runs** (no adapter): lighthouse keeps `local` or `kenn-forge` adapter; the external tool attaches to the worktree under `.claude/worktrees/` or `~/.kenn/forge/worktrees` and/or resumes `claude --resume <sid>` after the run (local adapter: "Een gebruiker die `claude --resume` draait … houdt de run dus niet in leven"). Integration points: a `[dispatch] workspace_url`/`transcript_url`-style template so serve/`🤖 Teruggegeven` link into the tool (precedent: `transcript_url` → agentsview; `WorkspaceLink` → kenn-forge `/terminal/<id>`), and the tool reading `lighthouse runs/questions --json` (CLI-first milestone #25) or `/api/runs`. Caveat: an interactive session started inside the tool lacks the `LIGHTHOUSE_CONTROLLER_RUN` mark, so the local adapter will not kill it — by design.
- **Using kenn-forge's forge cache**: would require a new `forge.Forge` implementation or a CacheStore backed by kenn-forge; it conflicts with tenet E (one source), duplicates `internal/forgecache` (ETag cache already shared by every lighthouse process), and the cache does not carry lighthouse-specific semantics (board status Controller/On hold, blockers, `🤖` protocol comments, measured head SHA for merge). Low value; the reverse (lighthouse feeding kenn-forge worklists/targets) is not in the codebase.
- **Dropping kenn-forge as default**: the `local` adapter already covers single-host operation; what kenn-forge uniquely adds today is (a) multi-node fleet (runs on other hosts, e.g. `mac-software` profile), (b) the `software` profile devcontainer isolation, (c) a web terminal to watch/steer a run. A replacement workplace must cover the ones the user still wants; isolation is separately being shaped (milestone #15), and S5/N4 say no own sandbox.

### Gaps
- Whether T3 Code or Orca expose a headless API to create workspaces, launch Claude Code with given argv/session ID, list sessions and stop them — not determinable from this repo; external research must answer this, as it decides adapter vs UI-only.
- Whether the user's `software` devcontainer profile and multi-node fleet are still in active use (host.toml is not in the repo).
