# Openness of agent workplaces and orchestrators to a custom development flow (state 2026-12-09)

Scope: can lighthouse's flow — Superpowers skills (brainstorming → spec → plan → subagent-driven
development → review → finish branch) plus lighthouse chain skills (start-issue, write-pr with evidence
tables, fix-pr, close-issue), blocking harness hooks (commit/test/PR gates) and cross-model review
(Codex, roborev) — run inside each candidate unchanged? Tool profiles are in
`../Agentwerkplekken en lighthouse strategie/`; this file only covers the flow/skills/hooks layer.

Lighthouse baseline (from the repo, read-only):
- Lighthouse skills are installed both in `.claude/skills/lighthouse-*` and `.agents/skills/` (repo
  listing); Superpowers is enabled at **project** level: `.claude/settings.json` has
  `enabledPlugins: {"superpowers@superpowers-dev": true}` and `extraKnownMarketplaces` pointing at
  `obra/superpowers` (repo file, checked 2026-12-09).
- Gates are Claude Code hooks registered in project `.claude/settings.json` (PreToolUse `Bash` for
  `main-commit-gate`, `commit-test-gate`, `no-verify-check`, `pr-create-gate`, `workflow-push-gate`,
  `memory-gate`; PostToolUse etc.) — `pack/core/hooks/hooks.json`, `CLAUDE.md`.
- `AGENTS.md` states that Codex and OpenCode do not run these hooks; there is no `.codex/hooks.json`
  in the repo. `pack/core/requires.toml` declares `codex = ["review-spec", "review-plan"]`.
- Consequence: lighthouse's flow needs, from any host, (1) Claude Code with the **project** setting
  source (hooks + project skills + project-enabled plugin), ideally also **user** (for the installed
  plugin cache / user-level skills), (2) cwd = the lighthouse worktree, (3) `codex` and `gh` on PATH,
  (4) no host-imposed flow that conflicts with the chain.

## 1. Built-in flow per tool, and can it be replaced?

### Takeaway
The field splits in three: (a) **flow-neutral workplaces** that impose no development flow and just
run the harness in a worktree (Kenn Forge, Orca, Paseo, T3 Code without Workflows, OpenHands Agent
Canvas with ACP agents); (b) **workflow-as-code orchestrators** with their own, replaceable flow format
(Archon YAML, T3 Workflows TS, Symphony WORKFLOW.md, GitLab Duo flow YAML); (c) **opinionated
board/lifecycle orchestrators** whose lifecycle (spawn → CI/review reactions → merge) is fixed and only
tunable (Orchestrator.inc, Multica, Copilot cloud agent / Agent HQ). Only (a) and (b) can host
lighthouse's chain without the host's lifecycle fighting it.

### Cited Findings
**Kenn Forge** (flow-neutral)
- No workflow engine; workspaces = worktrees, custom `[[agents]]` entries (`key`, `label`, `command`,
  `env`, `enabled`, optionally `protocol = "acp"`) run any command, which is how lighthouse's
  `forge_agent.sh` targets already launch — [configuration.md](https://github.com/kenn-io/forge/blob/main/docs/configuration.md) (via earlier note `kenn_forge.md`)
- Context injection: Codex and Pi get `AGENTS.override.md` (context plus the root `AGENTS.md`, up to
  1 MiB); Claude gets an **additive** `CLAUDE.local.md`; source prose is fenced in
  `<untrusted-source-text>` — [context/workspace-apis.md](https://github.com/kenn-io/forge/blob/main/context/workspace-apis.md)
- `kenn-forge agent setup` installs Forge's own status hooks into `~/.claude/settings.json` and Codex
  hooks; issue #2228 asks setup to leave hooks other managers wrote alone — [v0.9.0](https://github.com/kenn-io/forge/releases/tag/v0.9.0), [#2228](https://github.com/kenn-io/forge/issues/2228)

**T3 Code** (flow-neutral by default; optional Workflows)
- Workflows (Labs/beta) are TypeScript files in `~/.t3/workflows/` (or `T3CODE_WORKFLOWS`), each
  default-exporting `workflow(name, options, Effect.fn(...))`; primitives `step`, `ask` (human
  answer with choices/links), `agent` (runs "in a regular thread" hidden from the sidebar), `subject`,
  `title`, `stop`, `tags`, `concurrency`, `within(pool,{limit})`, `store`, `signal`, `withdraw`;
  triggers: `every`, `daily`, webhooks, new issues/PRs — [workflows.md](https://github.com/pingdotgg/t3code/blob/main/docs/user/workflows.md)
- No bundled opinionated development workflow is documented; "Runs only advance while the server that
  started them is online" — [workflows.md](https://github.com/pingdotgg/t3code/blob/main/docs/user/workflows.md)
- `delegate_task` (v0.1.0): cross-provider child agents, "the recommended way to combine harnesses" —
  [v0.1.0 release](https://github.com/pingdotgg/t3code/releases/tag/v0.1.0)

**Orca** (flow-neutral; plugins/Bots on top)
- Orca "reads each repo's `.claude/` and `.codex/` configuration"; "Hooks you already have will run
  when Orca launches the agent in a worktree of that repo"; `CLAUDE.md`/`AGENTS.md` "are left alone —
  they belong to the agent" — [Orca docs: hooks & memory](https://orca.dev/docs/agents/hooks-memory)
- Orca's own status hooks are separate and can be switched off (Settings → Agents → Agent status
  hooks) — [Orca docs: hooks & memory](https://orca.dev/docs/agents/hooks-memory)
- Plugin host API (`workspace.create`, `agent.launch`, `automation.create`, `events.subscribe`) and
  Bots (SOUL.md/MEMORY.md, schedules, triggers via Orca Cloud) exist, but no development-flow format —
  earlier note `orca.md` ([README](https://github.com/stablyai/orca/blob/main/README.md))

**Paseo** (flow-neutral)
- "Use your tools, your configs, and your skills"; orchestration via skills installed with
  `npx skills add getpaseo/paseo` (`/paseo-handoff`, `/paseo-advisor`, `/paseo-committee`); plugins
  "run on the daemon and show up in every client" — [Paseo README](https://github.com/getpaseo/paseo)
- No mandated flow is described — [Paseo README](https://github.com/getpaseo/paseo)

**OpenHands** (flow-neutral control center; own skills system)
- Project skills in `<project>/.agents/skills/`, user `~/.agents/skills/`, public registry; legacy
  `.openhands/skills/` and `.openhands/microagents/` "remain supported"; "OpenHands supports the Agent
  Skills specification" plus extensions (keyword `triggers`, path-triggered rules) that "Other Agent
  Skills clients may ignore" — [OpenHands docs: skills](https://docs.openhands.dev/overview/skills)
- Root `AGENTS.md` "Full content is included in the initial system prompt"; it "also recognizes
  `CLAUDE.md` and `GEMINI.md`" — [OpenHands docs: skills](https://docs.openhands.dev/overview/skills)
- Runs Claude Code, Codex, Gemini, Pi, OpenCode "or any agent with Agent-Client Protocol (ACP)";
  default Claude launcher `npx -y @agentclientprotocol/claude-agent-acp` — [OpenHands README](https://raw.githubusercontent.com/OpenHands/OpenHands/main/README.md) (via earlier note)

**Archon** (workflow-as-code, replaceable)
- Workflows are YAML graphs in `.archon/workflows/` (e.g. `.archon/workflows/build-feature.yaml`):
  `prompt:` agent nodes, bash/script nodes, `loop:` with `until_bash` and `max_iterations`, `wait:`
  with `form: approval`, `when:` conditions, child workflows; run with `archon workflow run <name>
  "<input>"`. Discovered from bundled, global and project sources; bundled ones can be copied — [Archon README](https://github.com/coleam00/Archon)
- Bundled `sdlc` pack is opinionated: `archon-intake`, `archon-build-queue`, `archon-ship`,
  `archon-merge-queue`, `archon-discoveries` (issue → merged PR) — [Archon README](https://github.com/coleam00/Archon)
- Per-node `hooks:` (Claude only) are static SDK hook responses, e.g. `PreToolUse` → `matcher:
  "Bash"` → `permissionDecision: deny` — [Archon hooks guide](https://raw.githubusercontent.com/coleam00/Archon/main/packages/docs-web/src/content/docs/guides/hooks.md)

**Symphony** (spec; workflow = one Markdown file)
- `WORKFLOW.md` = Markdown with optional YAML front matter (`tracker`, `polling`, `workspace`, `hooks`,
  `agent`, `codex`); the body is the per-issue prompt template with `issue` and `attempt` — [SPEC.md §5.2–5.4](https://raw.githubusercontent.com/openai/symphony/main/SPEC.md)
- Workspace hooks `after_create` (fatal on failure), `before_run` (aborts attempt), `after_run`,
  `before_remove` (logged), run via `sh -lc` in the workspace, "fully trusted configuration" — [SPEC.md §5.3.4, §9.4, §15.4](https://raw.githubusercontent.com/openai/symphony/main/SPEC.md)
- Default agent `codex app-server`, launched "via `bash -lc` in the workspace directory"; the spec
  says nothing about AGENTS.md or skills — [SPEC.md §5.3.6](https://raw.githubusercontent.com/openai/symphony/main/SPEC.md)
- Proof of work, CI, PR review and landing are not in the spec but in the workflow prompt — [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony/)

**Orchestrator.inc** (opinionated lifecycle, tunable)
- "Failed checks, review comments, and merge conflicts go back to the worker that owns the branch
  until the PR is approved"; optional reviewer agent — [README](https://raw.githubusercontent.com/OrchestratorInc/agent-orchestrator/main/README.md)
- TUI sessions run "inside a native PTY/ConPTY runtime, with tmux as a legacy or fallback runtime";
  Chat sessions use "a native protocol controller"; project worktrees at
  `worktrees/<project-id>/<session-id>`; "Every file an adapter writes must be in `.gitignore`" —
  [docs/architecture.md](https://raw.githubusercontent.com/OrchestratorInc/agent-orchestrator/main/docs/architecture.md)
- Tuning is via `agent-orchestrator.yaml` `reactions` (`ci-failed`, `changes-requested`,
  escalateAfter) per third-party mirrors of the ComposioHQ-era docs; defaults differ between mirrors —
  [mintlify mirror: reactions](https://www.mintlify.com/ComposioHQ/agent-orchestrator/configuration/reactions) (secondary, unverified against current repo)

**Multica** (opinionated board, skills in its own store)
- Agents are assignees on a team board; daemon "runs on your machine, next to your code" and detects
  every supported CLI; Autopilots run on cron — [Multica README](https://raw.githubusercontent.com/multica-ai/multica/main/README.md)
- Workspace skills are stored **in Multica** (`SKILL.md` + supporting files, ≤1 MiB each, ≤512 files /
  8 MiB), attached per agent; repo skills in `.claude/skills/` or `.agents/skills/` "stay managed by
  the repository" and are not auto-registered; import from GitHub/ClawHub/Skills.sh — [Multica docs: skills](https://multica.ai/docs/skills)

**GitHub Copilot / Agent HQ** (forge-native, opinionated, partly configurable)
- Custom agents: Markdown + YAML frontmatter (`name`, `description` required, `target`, `tools`,
  `model`, `disable-model-invocation`, `user-invocable`, `mcp-servers`, `metadata`), body ≤30,000
  chars; enterprise/org/repo precedence — [GitHub docs: custom agents configuration](https://docs.github.com/en/copilot/reference/custom-agents-configuration)
- Third-party agents: Claude "uses the Claude Agent SDK", Codex "use[s] the Codex SDK"; public
  preview; same protections as Copilot; CodeQL/secret scanning after changes — [GitHub docs: third-party agents](https://docs.github.com/en/copilot/concepts/agents/about-third-party-agents)

**GitLab Duo flows** (reference; proprietary catalog)
- Custom flows are YAML that "must comply with the flow registry v1 specification"; components Agent,
  Tool, AI Task, Human Input; managed per project or in the AI Catalog; triggered by mention/assign/
  assign-reviewer of a service account `ai-<flow>-<group>` — [GitLab docs: custom flows](https://docs.gitlab.com/user/duo_agent_platform/flows/custom/)
- External agents (Claude Code, Codex) run as a CI/CD job with `image`, `commands`, `variables`,
  `injectGatewayToken`; they get no project CI variables by default — [GitLab docs: external agents](https://docs.gitlab.com/user/duo_agent_platform/agents/external/)

### Inferences
- In the flow-neutral tools, lighthouse's flow is "replaced" trivially: there is nothing to replace;
  the chain lives in skills + hooks inside the harness.
- In Archon/T3/Symphony the host flow *is* replaceable, but replacing it means re-expressing
  lighthouse's chain as host steps; running the chain unchanged means a single agent node/step that
  says "run /lighthouse-start-issue N" — the host then adds little beyond scheduling.
- Orchestrator.inc and Multica feed CI failures and review comments back to the worker themselves;
  that overlaps with `lighthouse-fix-pr` and lighthouse's dispatcher and would cause double handling
  unless the reactions are switched off.

### Gaps
- Orchestrator.inc's current config schema (`agent-orchestrator.yaml`, `agentRules`) was not
  verified in the OrchestratorInc repo; only secondary mirrors were found.
- Multica's daemon launch flags and exact skill write location ("Daemon and runtimes" page) not read.
- GitLab flow registry v1 schema page not read.

## 2. Are Claude Code project skills/hooks/MCP honored when the tool runs the agent (SDK vs CLI vs ACP)?

### Takeaway
Yes for almost every candidate that runs Claude Code locally: PTY/CLI hosts run the stock CLI, and
the Agent SDK hosts checked in source (T3, Orca, Paseo, Archon, the ACP adapter used by OpenHands)
all pass `settingSources` including `"project"`, which loads `.claude/settings.json` hooks, project
skills, CLAUDE.md and project plugins. The exceptions are Archon (never loads `settings.local.json`),
T3 with a custom Claude home (drops `"user"`), host-internal helper agents (hooks disabled), Codex
project hooks (need hash-trust), and cloud agents (Copilot, Agent HQ, GitLab) where `.claude/`
hook support is undocumented or limited to Copilot's own format.

### Cited Findings
**Claude Agent SDK semantics**
- Omitting `settingSources` "is equivalent to `["user", "project", "local"]`"; `"project"` loads
  project `settings.json` and hooks, CLAUDE.md and `.claude/rules`, project skills, commands and
  subagents from `<cwd>/.claude/`; project `settings.json` loads "from `<cwd>/.claude/` with no
  parent-directory fallback" — [Claude Code docs: SDK features](https://code.claude.com/docs/en/agent-sdk/claude-code-features)
- Filesystem hooks and programmatic hooks "run side by side"; for a PreToolUse deny "The reason is sent
  to Claude as the tool result" — [Claude Code docs: SDK features](https://code.claude.com/docs/en/agent-sdk/claude-code-features)
- Managed policy, `~/.claude.json`, auto memory and claude.ai MCP connectors are read regardless of
  `settingSources` — [Claude Code docs: SDK features](https://code.claude.com/docs/en/agent-sdk/claude-code-features)

**Per tool (source-checked 2026-12-09)**
- T3 Code: main adapter `settingSources: customHome ? ["project", "local"] : ["user", "project",
  "local"]`; "T3 Code drives your Claude Code installation, login, skills, and plugins" — [ClaudeAdapterV2.ts](https://github.com/pingdotgg/t3code/blob/main/apps/server/src/orchestration-v2/Adapters/ClaudeAdapterV2.ts), [providers-claude.md](https://github.com/pingdotgg/t3code/blob/main/docs/user/providers-claude.md) (via earlier note). The capability probe sets `settings: { disableAllHooks: true }` with the comment "disable hooks so health checks do not run SessionStart repeatedly" — [ClaudeProvider.ts](https://github.com/pingdotgg/t3code/blob/main/apps/server/src/provider/ClaudeProvider.ts)
- Orca structured chat: `CLAUDE_DEFAULT_SETTING_SOURCES = ['user', 'project', 'local']`, with
  `systemPrompt: { type: 'preset', preset: 'claude_code' }` — [claude-discovery-options.ts](https://github.com/stablyai/orca/blob/main/src/main/claude/structured/launch/claude-discovery-options.ts), [claude-structured-launch-resolution.ts](https://github.com/stablyai/orca/blob/main/src/main/claude/structured/launch/claude-structured-launch-resolution.ts). Terminal mode runs the CLI and repo hooks run — [Orca docs](https://orca.dev/docs/agents/hooks-memory)
- Paseo: `CLAUDE_SETTING_SOURCES = ["user", "project", "local"]`; adds its own `Stop` observer hook;
  "Internal agents do daemon work such as naming a branch, so the user's and project's hooks must not
  run for them" (`disableAllHooks` when `internal`) — [agent.ts](https://github.com/getpaseo/paseo/blob/main/packages/server/src/server/agent/providers/claude/agent.ts)
- Archon: default `['project', 'user']`, per node `settingSources` or `assistants.claude.settingSources`
  in `.archon/config.yaml`; "Archon never loads `.claude/settings.local.json`"; `<cwd>` is the run's
  worktree — [Archon hooks guide](https://raw.githubusercontent.com/coleam00/Archon/main/packages/docs-web/src/content/docs/guides/hooks.md), [config.ts](https://github.com/coleam00/Archon/blob/main/packages/providers/src/claude/config.ts)
- claude-agent-acp (OpenHands' default Claude launcher, also used by other ACP clients):
  `settingSources: ["user", "project", "local"]` — [src/v2/agent.ts](https://github.com/agentclientprotocol/claude-agent-acp/blob/main/src/v2/agent.ts)
- Kenn Forge / Orchestrator.inc TUI: stock CLI in tmux/Rex or PTY, so all Claude Code settings apply;
  Kenn Forge adds `CLAUDE.local.md` (needs the `local` source, which the CLI loads) — [workspace-apis.md](https://github.com/kenn-io/forge/blob/main/context/workspace-apis.md), [architecture.md](https://raw.githubusercontent.com/OrchestratorInc/agent-orchestrator/main/docs/architecture.md)

**Codex side (relevant for cross-model review and Symphony)**
- Codex reads hooks from `/etc/codex/hooks.json`, `$CODEX_HOME/hooks.json` and `.codex/hooks.json`
  (trusted project) or `[hooks]` in `config.toml`; "Before a non-managed hook can run, Codex requires
  you to review and trust the exact hook definition", tracked by hash; `--dangerously-bypass-hook-trust`
  for unattended runs; PreToolUse can deny via `permissionDecision: deny` or exit 2 — [Codex docs: hooks](https://learn.chatgpt.com/docs/hooks)
- The hooks page does not document behaviour under `codex app-server` or `codex exec` — [Codex docs: hooks](https://learn.chatgpt.com/docs/hooks)

**Copilot / cloud**
- Copilot reads project skills from `.github/skills`, `.claude/skills` or `.agents/skills`; surfaces:
  Copilot app, CLI, cloud agent and code review, IDE agent mode; "Supported locations depend on the
  surface" — [GitHub docs: agent skills](https://docs.github.com/en/copilot/concepts/agents/about-agent-skills)
- Copilot hooks: repo `.github/hooks/*.json` (CLI and cloud agent; cloud agent loads only this
  location); preToolUse deny via `{"permissionDecision": "deny", ...}` or exit 2; cloud agent runs a
  subset of events and treats `"ask"` as `"deny"`; the CLI also reads "Cross-tool
  `.claude/settings.json` and `.claude/settings.local.json`" — [GitHub docs: hooks configuration](https://docs.github.com/en/copilot/reference/hooks-configuration)
- Agent HQ third-party Claude runs on the Claude Agent SDK; the docs say nothing about CLAUDE.md,
  `.claude/settings.json` hooks, skills or MCP — [GitHub docs: third-party agents](https://docs.github.com/en/copilot/concepts/agents/about-third-party-agents)
- GitLab external agents: docs do not say whether CLAUDE.md/AGENTS.md/`.claude` settings are honored;
  they run a CI job image with your `commands` — [GitLab docs: external agents](https://docs.gitlab.com/user/duo_agent_platform/agents/external/)

**How a block reaches the human**
- SDK hosts: a PreToolUse deny becomes the tool result Claude sees (docs above); the host renders it as
  a failed tool call in its chat. CLI/PTY hosts show Claude Code's own TUI block message.
- Archon: native hook events are recorded in the run record as `hook` provider events with status and
  exit code and shown in the console; YAML `hooks:` record none — [Archon hooks guide](https://raw.githubusercontent.com/coleam00/Archon/main/packages/docs-web/src/content/docs/guides/hooks.md)
- Codex: `systemMessage` is "Surfaced as a warning in the UI or event stream"; for PostToolUse blocks
  Codex "replaces the tool result with that feedback" — [Codex docs: hooks](https://learn.chatgpt.com/docs/hooks)

### Inferences
- Lighthouse's gates block in every local host checked, because they are project hooks and every
  host passes `"project"` (or runs the CLI). Lighthouse needs nothing from `settings.local.json`, so
  Archon's exclusion of `local` does not hurt it.
- Superpowers is enabled at project level in `.claude/settings.json`, so it loads even when a host
  drops `"user"` (T3 with custom home), provided the plugin is installed in that Claude home. This is
  inferred, not tested.
- A block in an SDK host is seen first by the model, not by the human. Lighthouse's `COULD NOT CHECK`
  and gate texts only reach the human as a red tool call in the host's transcript; no host surfaces
  "blocked by gate X" as a first-class state. Hosts with "needs you" states (T3, Orchestrator.inc,
  Orca) trigger on permission prompts, not on hook denials.
- Kenn Forge's injected `CLAUDE.local.md` is additive and harmless for lighthouse (lighthouse does
  not commit one), but it is a second instruction source outside the repo's place-instruction layers.
- Cross-model review via Codex works in every host where `codex` is on PATH, because lighthouse calls
  it from a skill. Codex's *own* hooks would need hash-trust in headless runs; lighthouse does not
  install Codex hooks today.

### Gaps
- No host was tested end-to-end with a lighthouse hook returning exit 2; the rendering of the denial
  in each UI is inferred from SDK semantics.
- Multica, Orchestrator.inc Chat mode and Agent HQ: settingSources/flags not verified in source
  (GitHub code search hit rate limits for Multica and Orchestrator.inc returned no `settingSources`
  hits, suggesting CLI launch, unconfirmed).
- Whether OpenHands adds its own skills into the context of an ACP Claude session, on top of Claude's
  own, is not documented.

## 3. Workflow definition format and portability (lock-in)

### Takeaway
The only portable flow layer is the one lighthouse already uses: Agent Skills (`SKILL.md`), AGENTS.md
and MCP, read by Claude Code, Codex, Copilot, OpenHands, Multica (import) and 40+ clients. Every
host-level workflow format is proprietary and host-bound: Archon YAML (open source, but
Archon-specific), T3 Workflows (TypeScript on T3's Effect runtime, `~/.t3/workflows`), Symphony
`WORKFLOW.md` (open spec, Codex app-server-centric, thin), Copilot custom agents (`*.agent.md`,
Copilot-only keys), GitLab flow registry YAML (catalog-bound). Hooks are the weak spot: Claude Code,
Codex and Copilot all have a PreToolUse deny contract, but in three different config files.

### Cited Findings
- Agent Skills: "a lightweight, open format"; a skill is a folder with `SKILL.md` (`name`,
  `description` at minimum) plus optional `scripts/`, `references/`, `assets/`; progressive disclosure;
  "originally developed by Anthropic, released as an open standard" — [agentskills.io](https://agentskills.io)
- Repo license: code Apache-2.0, docs CC-BY-4.0; `GOVERNANCE.md` and `MAINTAINERS.md` exist — [agentskills/agentskills](https://github.com/agentskills/agentskills)
- Adopters: client showcase at agentskills.io/clients (JS-rendered, list not retrievable); secondary
  sources count 40+ / 44 products incl. Claude Code, Cursor, OpenAI Codex, Gemini CLI, GitHub Copilot,
  VS Code, OpenCode, Goose, Roo Code, JetBrains Junie, Kiro, Factory, Amp — [env.dev](https://env.dev/ai/agent-skills), [neura.market](https://www.neura.market/ai-agents/resources/guides/agent-skills-client-showcase) (secondary)
- First-party confirmations: Copilot (`.github/skills`, `.claude/skills`, `.agents/skills`) — [GitHub docs](https://docs.github.com/en/copilot/concepts/agents/about-agent-skills); OpenHands ("supports the Agent Skills specification") — [OpenHands docs](https://docs.openhands.dev/overview/skills); Claude Agent SDK (`.claude/skills/<name>/SKILL.md`, no programmatic registration API) — [Claude Code docs](https://code.claude.com/docs/en/agent-sdk/claude-code-features); Multica (`SKILL.md` + supporting files) — [Multica docs](https://multica.ai/docs/skills); T3 ships a `t3-workflows` skill to copy into `~/.claude/skills/` or `~/.agents/skills/` — [workflows.md](https://github.com/pingdotgg/t3code/blob/main/docs/user/workflows.md); Paseo distributes its skills via `npx skills add` — [Paseo README](https://github.com/getpaseo/paseo)
- OpenHands' `triggers` extensions are explicitly non-portable: "Other Agent Skills clients may ignore
  these OpenHands extensions" — [OpenHands docs](https://docs.openhands.dev/overview/skills)
- Hook contracts: Claude (settings.json, exit 2 / `permissionDecision`), Codex (`.codex/hooks.json`,
  same deny shape plus hash-trust) — [Codex docs](https://learn.chatgpt.com/docs/hooks); Copilot
  (`.github/hooks/*.json`, camelCase events, same deny shape; CLI also reads `.claude/settings.json`) —
  [GitHub docs](https://docs.github.com/en/copilot/reference/hooks-configuration)
- Kenn Forge plans to serve its guidance as MCP Skills extension resources
  (`skill://kenn-forge/<name>/SKILL.md`, SEP-2640) — [#2232](https://github.com/kenn-io/forge/issues/2232)
- Symphony suggests building your own implementation from `SPEC.md`; reference impl in Elixir —
  [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony/)
- GitLab: "Publishing a copy creates a new catalog item that is not linked to the original"; Restricted
  flows "Cannot be viewed or turned on outside that top-level group" — [GitLab docs: custom flows](https://docs.gitlab.com/user/duo_agent_platform/flows/custom/)

### Inferences
- Lock-in ranking (lowest first): flow in skills + AGENTS.md + MCP (lighthouse today) < Symphony
  WORKFLOW.md (Markdown prompt + small YAML, trivially re-implementable) < Archon YAML (open source,
  readable, but node/hook semantics are Archon's) < T3 Workflows (code on T3's runtime, server must
  stay up) < Copilot custom agents / GitLab flow registry (forge-bound, catalog-bound).
- Lighthouse's gates are the least portable part: they are Claude Code hooks. Copilot CLI reads
  `.claude/settings.json` (partial portability for free); Codex would need a generated
  `.codex/hooks.json` with hash-trust; cloud agents would need `.github/hooks/*.json`. A lighthouse
  pack that emits the same gate into all three hook formats would remove most host lock-in.
- `.agents/skills/` is the shared directory for Codex, Copilot and OpenHands; lighthouse already
  writes there, so its skills travel; Superpowers (a Claude plugin) does not travel the same way
  unless installed per harness.

### Gaps
- The official agentskills.io client list could not be read (client-rendered); adopter counts come
  from secondary sites.
- Whether Copilot *cloud agent* (not CLI) reads `.claude/settings.json` hooks: docs say cloud agent
  loads only `.github/hooks/*.json`, so likely not; not tested.

## 4. Which tool lets lighthouse's flow run with the least change?

### Takeaway
Least change: hosts that run stock Claude Code in the lighthouse worktree with full setting sources
and impose no flow — Kenn Forge (CLI in tmux/Rex, already used), Orca (terminal or Agent SDK with
user/project/local), Paseo (SDK, user/project/local) and T3 Code (SDK, user/project/local unless a
custom home). Next: OpenHands via `claude-agent-acp` (same sources, but its own skills/AGENTS.md
layer and UI on top), then Archon (one-node workflow wrapping the chain, `local` excluded). Most
change: Orchestrator.inc and Multica (lifecycle reactions duplicate fix-pr/dispatcher), Symphony
(Codex-first, Linear-only), Copilot/Agent HQ and GitLab Duo (cloud runtime, own hook/flow format,
`.claude` hooks not documented as honored).

### Cited Findings
- T3, Orca, Paseo and claude-agent-acp all load `["user","project","local"]`; Archon `['project',
  'user']` — source files cited in section 2.
- Orca: existing repo hooks "will run when Orca launches the agent in a worktree of that repo" — [Orca docs](https://orca.dev/docs/agents/hooks-memory)
- Paseo: "Use your tools, your configs, and your skills" — [Paseo README](https://github.com/getpaseo/paseo)
- Archon: `<cwd>` for settings is "the run's worktree when it has one" — [Archon hooks guide](https://raw.githubusercontent.com/coleam00/Archon/main/packages/docs-web/src/content/docs/guides/hooks.md)
- Orchestrator.inc sends failed checks, review comments and conflicts back to the worker until approval
  — [README](https://raw.githubusercontent.com/OrchestratorInc/agent-orchestrator/main/README.md)
- Symphony treats "user-input-required turns as hard failure" in its high-trust example and uses Codex
  app-server by default — [SPEC.md §10.5, §5.3.6](https://raw.githubusercontent.com/openai/symphony/main/SPEC.md)
- Copilot cloud agent loads hooks only from `.github/hooks/*.json` — [GitHub docs](https://docs.github.com/en/copilot/reference/hooks-configuration)

### Inferences
- Ranking for "runs unchanged" (CLI or SDK with project+user sources, worktree cwd, no conflicting
  lifecycle):
  1. Kenn Forge — unchanged (already the lighthouse workplace); only addition is `CLAUDE.local.md`.
  2. Orca (terminal mode), Paseo — unchanged; host adds only status hooks/observer hooks.
  3. T3 Code / Orca structured chat — unchanged in default config; watch custom Claude home (drops
     user source) and the fact that a gate block shows as a failed tool call, not a host state.
  4. OpenHands + claude-agent-acp — likely unchanged for Claude; OpenHands' own `.agents/skills`
     handling would also pick up lighthouse's `.agents/skills/` copies when OpenHands' own agent runs.
  5. Archon — runs unchanged inside one `prompt:` node per chain step; Archon's value would be the
     outer loop, which duplicates lighthouse's dispatcher.
  6. Orchestrator.inc, Multica — run the CLI (likely), so hooks block, but their reactions/board must
     be disabled or reconciled with lighthouse's fix-pr and dispatcher.
  7. Symphony, Copilot/Agent HQ, GitLab Duo — need a port: Codex-first or cloud runtimes, hooks in
     another format, `.claude` config honoring undocumented.
- Strategic: no host offers a portable *flow* format worth adopting; lighthouse's choice to carry the
  flow in skills + hooks + AGENTS.md is the portable layer. The remaining lock-in risk is the hook
  layer (Claude-only), not the host.

### Gaps
- None of the rankings is backed by an end-to-end run of `/lighthouse-start-issue` inside the host;
  all are from docs and source.
- Whether Superpowers' plugin install (marketplace fetch from `obra/superpowers`) succeeds inside
  each SDK host's Claude home on a fresh machine was not verified.
