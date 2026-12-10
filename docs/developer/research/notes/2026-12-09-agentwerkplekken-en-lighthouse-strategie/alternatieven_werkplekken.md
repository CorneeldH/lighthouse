# Open-source agent workplaces: alternatives to Kenn Forge, T3 Code and Orca (state as of 2026-12-09)

Method note: repo facts (license SPDX, stars, last push, archived flag, latest release) were read with the GitHub API on 2026-12-09 and are cited to the repo URL. Forge support was checked in source trees (adapter directories), not only in marketing text. Comparison blogs (cloudroom.dev, augmentcode, agentastic, paradev) are vendor-written; their numbers often conflict and are used only where a primary source was absent.

## 1. Which candidates exist, and what is their status, license and activity (late 2026)?

### Takeaway
The field consolidated in 2026: several early names died or were renamed (Vibe Kanban's company shut down, Terragon gone, Crystal became Nimbalyst, Superset became Paradev, container-use and Coder AgentAPI archived, Uzi dead), while a new tier of daemon-based, multi-client tools (Paseo, Agent Orchestrator, OpenHands Agent Canvas, Paradev, Emdash, Herdr) is very active. Only a handful combine a headless server, a web UI, an API and multi-forge support.

### Cited Findings

Status table (GitHub API, 2026-12-09):

| Project | License | Stars | Last push | Latest release | Status |
|---|---|---|---|---|---|
| Paseo (getpaseo/paseo) | Apache-2.0 (LICENSE file; GitHub shows NOASSERTION) | 27.6k | 2026-12-09 | v0.20.3, 2026-12-09 | Very active, one maintainer |
| Agent Orchestrator (OrchestratorInc/agent-orchestrator, ex-ComposioHQ) | Apache-2.0 | 15.7k | 2026-12-09 | v0.15.10, 2026-12-06 | Very active, company-backed |
| OpenHands (OpenHands/OpenHands) | MIT | 95.2k | 2026-12-09 | — | Very active; Agent Canvas merged in |
| Paradev (ParadevAI/Paradev, ex-Superset) | MIT | 17.3k | 2026-12-09 | desktop-v2.0.16, 2026-12-08 | Very active, open-core |
| Emdash (generalaction/emdash) | Apache-2.0 | 6.4k | 2026-12-09 | v1.2.17, 2026-12-08 | Active; now branded "Emdash Classic" |
| Vibe Kanban (BloopAI/vibe-kanban) | Apache-2.0 | 29.0k | 2026-12-05 | v0.1.48, 2026-12-05 | Company shut down; community-maintained |
| Nimbalyst (nimbalyst/nimbalyst, ex-Crystal) | MIT | 2.2k | 2026-12-07 | v0.85.2, 2026-12-07 | Active |
| Happy (slopus/happy) | MIT | 25.0k | 2026-12-09 | cli-1.2.5, 2026-09-22 | Active |
| Omnara (omnara-ai/omnara) | Apache-2.0 | 3.5k | 2026-12-09 | — | Active, pivoted to "managed agent platform" |
| Sculptor (imbue-ai/sculptor) | MIT | 289 | 2026-12-09 | — | Active, small |
| Herdr (herdrdev/herdr) | Apache-2.0 | 54.9k | 2026-12-05 | — | Active |
| Claude Squad (smtg-ai/claude-squad) | AGPL-3.0 | 9.0k | 2026-11-13 | v1.0.20, 2026-08-20 | Slow |
| Coder (coder/coder) | AGPL-3.0 | 17.6k | 2026-12-09 | — | Active; Tasks deprecated |
| Coder AgentAPI (coder/agentapi) | MIT | 1.5k | 2026-09-13 | — | Archived, deprecated |
| container-use (dagger/container-use) | Apache-2.0 | 4.1k | 2026-12-07 | — | README: archived, unmaintained |
| Crystal (stravu/crystal) | MIT | 3.1k | 2026-02-26 | — | Replaced by Nimbalyst |
| Terragon (terragon-labs/terragon-oss) | Apache-2.0 | 266 | 2026-02-10 | — | Dead ("was") |
| Uzi (devflowinc/uzi) | MIT | 582 | 2025-06-04 | — | Dead |
| OpenAI Symphony (openai/symphony) | Apache-2.0 | 28.4k | 2026-09-15 | — | Reference spec + Elixir impl, quiet since Sep |
| For comparison: T3 Code (pingdotgg/t3code) | MIT | 94.2k | 2026-12-09 | — | Excluded (covered separately) |
| For comparison: Orca (stablyai/orca) | MIT | 168.4k | 2026-12-09 | — | Excluded (covered separately) |

Sources for the table rows, in order: [Paseo](https://github.com/getpaseo/paseo), [Paseo LICENSE](https://github.com/getpaseo/paseo/blob/main/LICENSE), [Agent Orchestrator](https://github.com/OrchestratorInc/agent-orchestrator), [OpenHands](https://github.com/OpenHands/OpenHands), [Paradev](https://github.com/ParadevAI/Paradev), [Emdash](https://github.com/generalaction/emdash), [Vibe Kanban](https://github.com/BloopAI/vibe-kanban), [Nimbalyst](https://github.com/nimbalyst/nimbalyst), [Happy](https://github.com/slopus/happy), [Omnara](https://github.com/omnara-ai/omnara), [Sculptor](https://github.com/imbue-ai/sculptor), [Herdr](https://github.com/herdrdev/herdr), [Claude Squad](https://github.com/smtg-ai/claude-squad), [Coder](https://github.com/coder/coder), [AgentAPI](https://github.com/coder/agentapi), [container-use](https://github.com/dagger/container-use), [Crystal](https://github.com/stravu/crystal), [Terragon OSS](https://github.com/terragon-labs/terragon-oss), [Uzi](https://github.com/devflowinc/uzi), [Symphony](https://github.com/openai/symphony), [T3 Code](https://github.com/pingdotgg/t3code), [Orca](https://github.com/stablyai/orca).

Status details:
- Vibe Kanban: bloop announced its shutdown on 2026-04-10: "The Vibe Kanban project will live on, open source and community maintained." Remote/cloud services stayed 30 days, then the tool moved "to a fully local architecture"; kanban issues, comments, projects and organisations in the cloud were removed; local workspaces keep working — [vibekanban.com/blog/shutdown](https://vibekanban.com/blog/shutdown). README still says "Vibe Kanban is sunsetting", yet releases continue (v0.1.48 on 2026-12-05) — [GitHub](https://github.com/BloopAI/vibe-kanban).
- Superset was renamed Paradev: `repos/superset-sh/superset` now redirects to ParadevAI/Paradev; README: "Paradev is an open-source Codex App and Conductor alternative" — [GitHub](https://github.com/ParadevAI/Paradev). One comparison says MIT "since November 2026" — [agentastic](https://www.agentastic.dev/compare/ai-coding-agent-orchestration-tools) (unverified date).
- Crystal: repo description "(Crystal is now Nimbalyst)" — [GitHub](https://github.com/stravu/crystal).
- Terragon: repo description "This is the website formally known as Terragon Labs. It was a remote background agent orchestrator for running Claude Code, Codex, and other coding clis in the cloud." — [GitHub](https://github.com/terragon-labs/terragon-oss).
- container-use: README "This project is archived and no longer maintained … We are focusing on making Dagger itself the best build and test environment for agents." (GitHub archived flag still false) — [GitHub](https://github.com/dagger/container-use).
- Coder AgentAPI: README "AgentAPI is deprecated and no longer maintained. We recommend using Coder Agents" — [GitHub](https://github.com/coder/agentapi). Coder Tasks "disabled and deprecated" in v2.37 (2026-09-01); Coder Agents GA in v2.37 — [Coder 2.37 changelog](https://coder.com/changelog/coder-2-37).
- OpenHands: the separate agent-canvas repo is archived with "The OpenHands Agent Canvas has been moved to https://github.com/OpenHands/OpenHands"; OpenHands/legacy is archived — [agent-canvas](https://github.com/OpenHands/agent-canvas), [search summary](https://github.com/OpenHands/legacy).
- Conductor (Melty Labs, YC S24): listed as "Proprietary" and free; Mac-only; Conductor Cloud announced in May — [AlternativeTo](https://alternativeto.net/software/conductor/about), [morphllm](https://www.morphllm.com/conductor-ai-coding). One comparison calls it "closed to new users" — [paradev.com/compare](https://paradev.com/compare/best-ai-coding-agents-2026) (competitor source, unverified).
- Paseo: "built by one person and funded by the people who use it" (GitHub Sponsors) — [README](https://github.com/getpaseo/paseo). A cloudroom comparison also says "one full-time maintainer; no company or investors" — [cloudroom.dev](https://www.cloudroom.dev/blog/open-source-agent-orchestrators). Search results claiming AGPL-3.0 for Paseo are wrong; the LICENSE file says Apache-2.0 — [LICENSE](https://github.com/getpaseo/paseo/blob/main/LICENSE).
- Sculptor: "we don't have the bandwidth to take on a large volume of external contributions" — [README](https://github.com/imbue-ai/sculptor).
- Agent Orchestrator: repo moved from ComposioHQ to OrchestratorInc; product at orchestrator.inc — [cloudroom.dev](https://www.cloudroom.dev/blog/open-source-agent-orchestrators), [GitHub](https://github.com/OrchestratorInc/agent-orchestrator). Telemetry "includes an installation ID and your GitHub username" — [README](https://github.com/OrchestratorInc/agent-orchestrator).
- Curated list with many more (mostly small) entries, incl. ACP GUIs Gerdr, Olympus Coder (desktop + headless server for ACP agents), Volt, Friday, Athas, Nuphos, and "Open Session" (self-hosted server, worktrees/sandboxes, web UI) — [awesome-agent-orchestrators](https://github.com/andyrewlee/awesome-agent-orchestrators).

### Inferences
- Single-vendor startups in this space are fragile (bloop, Terragon, Melty pivot to cloud). Dependence on one is a risk; Paseo has bus-factor 1.
- The open-core pattern dominates: Paradev, Agent Orchestrator, Omnara, Nimbalyst, Coder put remote/cloud/automation behind paid plans while the local core is OSS.

### Gaps
- Open Session, Olympus Coder, Bernstein: no primary-source check done (only list entries).
- Vibe Kanban community governance (who merges, roadmap) after April 2026: not found.

## 2. Architecture: desktop vs web vs server; is headless Linux possible?

### Takeaway
The winning pattern is a daemon/server that owns agent processes plus several thin clients (desktop, web, mobile, CLI). Paseo, OpenHands Agent Canvas, Vibe Kanban and Omnara run headless on Linux with a browser UI; Agent Orchestrator and Paradev run a daemon on a Linux VM but have no self-hosted web UI in the OSS core; Emdash, Nimbalyst, Sculptor are desktop apps; Claude Squad and Herdr are terminal tools.

### Cited Findings
- Paseo: "Paseo runs a local server called the daemon that manages your coding agents. Clients like the desktop app, mobile app, web app, and CLI connect to it." Server install via CLI; Docker image runs "the Paseo daemon and self-hosted web UI", opened at `http://localhost:6767`. Remote access via optional E2E-encrypted relay or direct TCP/Tailscale/VPN. `packages/server` = "agent process orchestration, WebSocket API, MCP server" — [README](https://github.com/getpaseo/paseo).
- OpenHands Agent Canvas: "The self-hosted developer control center for coding agents and automations"; runs on the Agent Server, "a REST API for running multiple agents on a single machine"; web UI at `localhost:8000`; `--backend-only` option; Docker quickstart — [README](https://raw.githubusercontent.com/OpenHands/OpenHands/main/README.md). OpenHands also ships Helm charts (`helm/` in repo root) — [GitHub](https://github.com/OpenHands/OpenHands).
- Vibe Kanban: Rust backend serves a web app; `HOST`, `PORT`, `VK_ALLOWED_ORIGINS`, `VK_ALLOWED_HOSTS` for reverse proxy; "Remote Deployment … via systemctl, Docker, or cloud hosting"; self-hosting guide for "your own Vibe Kanban Cloud instance" — [README](https://github.com/BloopAI/vibe-kanban).
- Agent Orchestrator: Electron desktop app (macOS/Windows/Linux) that runs a daemon; bundles the `ao` CLI; "Run Orchestrator on your own Linux VM and use it from the desktop and mobile apps … sign in to the same account" — [README](https://github.com/OrchestratorInc/agent-orchestrator). Mobile companion over LAN or Tailscale — [cloudroom.dev](https://www.cloudroom.dev/blog/open-source-agent-orchestrators).
- Paradev: "a desktop app, not a terminal app"; Linux AppImage "experimental"; "Run on your laptop, in the cloud, or on a remote machine"; mobile and web apps; remote access is Pro, cloud workspaces Team/Ultra — [README](https://github.com/ParadevAI/Paradev).
- Emdash: desktop (macOS, Windows, Linux x64/ARM64); "Work locally or on your own remote machines over SSH/SFTP" — [README](https://github.com/generalaction/emdash).
- Nimbalyst: desktop (macOS, Windows, Linux) + iOS; collaboration sync via separate hosted server `wss://sync.nimbalyst.com` — [README](https://github.com/nimbalyst/nimbalyst).
- Sculptor: desktop (incl. Linux, Linux ARM64); "Container Backend: running in Docker or on a remote (experimental)" — [README](https://github.com/imbue-ai/sculptor); each agent runs in its own Docker container — [docs.imbue.com](https://docs.imbue.com/features/containers).
- Happy: mobile (iOS/Android/web), desktop app, CLI wrapping Claude Code/Codex, plus `happy-server` "relay server for encrypted sync" — [README](https://github.com/slopus/happy).
- Omnara: Docker Compose self-host; REST API + Postgres event log + workers; `omnarad` daemon on any macOS/Linux machine "with no inbound ports or SSH keys", or sandboxes from 13 providers — [README](https://github.com/omnara-ai/omnara).
- Herdr: TUI multiplexer with a background server; "several machines, one window" over SSH; agents drive it via "cli and socket api" — [README](https://github.com/herdrdev/herdr).
- Claude Squad: terminal app on tmux; needs `gh` — [README](https://github.com/smtg-ai/claude-squad).
- Coder Agents: "The agent loop runs inside the control plane", connects to a workspace only when a tool needs it; web chat UI; "All chat state is stored in the Coder database" — [Coder docs](https://coder.com/docs/ai-coder/agents).
- opencode: `opencode serve` is a headless HTTP server exposing an OpenAPI endpoint (spec at `/doc`); `OPENCODE_SERVER_PASSWORD` basic auth applies to `opencode serve` and `opencode web` — [opencode docs](https://opencode.ai/docs/server/).
- Codex app-server: stdio (default), WebSocket (`--listen ws://…`, "experimental and unsupported"), Unix socket; remote attach with `codex --remote ws://…`; non-loopback listeners unauthenticated by default during rollout — [OpenAI docs](https://learn.chatgpt.com/docs/app-server).

### Inferences
- For a Linux headless web workplace without a desktop, realistic OSS options are Paseo (Docker daemon + web UI), OpenHands Agent Canvas, and community Vibe Kanban. Agent Orchestrator and Paradev need their desktop/mobile clients (and an account for remote) to view a remote host.
- The daemon + multi-client split mirrors what T3 Code (server on your machine, desktop/web/mobile clients) does — [cloudroom.dev](https://www.cloudroom.dev/blog/open-source-agent-orchestrators).

### Gaps
- Whether Agent Orchestrator's daemon exposes a documented HTTP API usable without the desktop app (docs/cli/README.md maps "CLI behavior and daemon route mapping" but was not read).
- Paradev web app: whether it is self-hostable or only cloud-hosted.

## 3. Harness support and protocol used (ACP, MCP, Codex app-server, PTY/tmux)

### Takeaway
Most workplaces still drive harnesses as CLI processes in a PTY/terminal, with deeper "chat mode" integrations per harness. ACP is now the main open protocol for the structured route (OpenHands, Happy, many small GUIs; Codex reaches ACP through an adapter built on its app-server). MCP is used the other way round: the workplace exposes an MCP server so agents can drive it.

### Cited Findings
- Paseo: Claude Code, Codex, Copilot, OpenCode, Pi, Antigravity, Muse Code, plus Cursor, Gemini CLI "and many other agents" — [README](https://github.com/getpaseo/paseo). 40+ per one comparison — [cloudroom.dev](https://www.cloudroom.dev/blog/open-source-agent-orchestrators).
- OpenHands: "Use with OpenHands, Claude Code, Codex, Gemini, Pi, OpenCode, or any agent with Agent-Client Protocol (ACP)" — [README](https://raw.githubusercontent.com/OpenHands/OpenHands/main/README.md). The server launches the agent CLI as a subprocess and talks JSON-RPC over stdio; defaults `npx -y @agentclientprotocol/claude-agent-acp` (Claude Code) and `npx -y @zed-industries/codex-acp` (Codex) — [OpenHands ACP docs](https://docs.openhands.dev/openhands/usage/agent-canvas/acp-agents.md).
- Codex ACP adapter moved: "Development has moved to agentclientprotocol/codex-acp. The new adapter is built on the new Codex App Server" — [zed-industries/codex-acp](https://github.com/zed-industries/codex-acp) (archived 2026-07). Claude adapter lives at agentclientprotocol/claude-agent-acp (Apache-2.0, 2.8k stars) — [GitHub](https://github.com/agentclientprotocol/claude-agent-acp).
- Happy: Claude, Codex, Grok, Gemini (via Antigravity); "OpenCode or any Agent Client Protocol agent plugs in"; original CLI "wraps the Claude Code and Codex harnesses directly" — [README](https://github.com/slopus/happy).
- Paradev: Claude Code, Codex, OpenCode, Cursor Agent, Gemini CLI, Amp "and any other CLI agent"; chat mode for Claude Code, Codex, OpenCode and Pi; "Integration depth varies" — [README](https://github.com/ParadevAI/Paradev).
- Agent Orchestrator: per-task agent/model, "structured chat or the agent's own terminal UI" — [README](https://github.com/OrchestratorInc/agent-orchestrator); 25 harnesses (Claude Code, Codex, Cursor, Goose named) — [cloudroom.dev](https://www.cloudroom.dev/blog/open-source-agent-orchestrators). Source tree has adapters `chatdriver`, `cuadriver`, `container`, `runtime` — [GitHub](https://github.com/OrchestratorInc/agent-orchestrator/tree/main/backend/internal/adapters).
- Emdash: detects Claude Code, Codex, Cursor, OpenCode, Amp, Devin, Qwen Code, Droid, GitHub Copilot — [README](https://github.com/generalaction/emdash).
- Vibe Kanban: Claude Code, Codex, Gemini CLI, GitHub Copilot, Amp, Cursor, OpenCode, Droid, CCR, Qwen Code — [README](https://github.com/BloopAI/vibe-kanban).
- Nimbalyst: Codex, Claude Code; OpenCode and Copilot alpha; Gemini provider — [README](https://github.com/nimbalyst/nimbalyst).
- Sculptor: Claude Code and Pi harness, plus "any terminal-based" agent — [README](https://github.com/imbue-ai/sculptor).
- Claude Squad: any CLI via `-p`, tmux sessions; examples claude, codex, gemini, aider — [README](https://github.com/smtg-ai/claude-squad).
- Herdr: "doesn't wrap or replace them; it owns their terminals" — [README](https://github.com/herdrdev/herdr).
- Coder Agents: own native agent only; "no agent harnesses … installed" in workspaces — [Coder docs](https://coder.com/docs/ai-coder/agents). AgentAPI (deprecated) used to wrap Claude Code, Goose, Aider, Gemini, Amp, Codex, Copilot, Cursor CLI behind HTTP via terminal emulation — [README](https://github.com/coder/agentapi).
- Omnara: runs its own agent loop on workers with models from OpenAI/Anthropic/OpenRouter/self-hosted — [README](https://github.com/omnara-ai/omnara).
- Codex app-server: JSON-RPC 2.0 (header omitted), bidirectional, `initialize`/`initialized` handshake; `experimentalApi` capability gate; schemas "specific to the Codex version you ran"; enterprise integrations should "contact OpenAI to get it added to a known clients list" — [OpenAI docs](https://learn.chatgpt.com/docs/app-server). OpenAI Symphony drives Codex for Linear tickets — [GitHub](https://github.com/openai/symphony).

### Inferences
- An external dispatcher that wants harness-neutral structured control has two realistic open choices: ACP (via adapters for Claude Code and Codex, native for Gemini CLI/opencode/Goose and others) or a workplace's own API. PTY scraping remains the universal fallback.
- Codex app-server is open source and schema-generated but version-coupled and not a stable public contract; ACP's codex adapter insulates consumers from that.

### Gaps
- No verified per-tool statement of whether Paseo/Agent Orchestrator use ACP internally or per-harness drivers.
- Antigravity and Amp ACP support status not verified.

## 4. Worktree/sandbox model and multi-host/remote

### Takeaway
Git worktree per task is the universal baseline; containers are optional (Sculptor, OpenHands sandboxes, Agent Orchestrator container adapter, Omnara sandboxes). Multi-host comes as daemon-per-machine (Paseo, Agent Orchestrator, Omnara, Herdr) or SSH (Emdash, Herdr).

### Cited Findings
- Paseo: `paseo run --provider codex/gpt-5.5 --worktree feature-x "…"`; "run on a remote daemon; --cwd is a path on that host" — [README](https://github.com/getpaseo/paseo).
- Paradev: "Every agent runs in its own Git worktree and branch … worktrees do not sandbox processes" — [README](https://github.com/ParadevAI/Paradev).
- Worktrees "isolate files but not ports, databases, or Docker daemons" — [augmentcode](https://www.augmentcode.com/tools/open-source-agent-orchestrators).
- Agent Orchestrator: worktree-per-worker; adapters for `container` and `workspace`; hosted cloud workspaces from a GitHub repo; own Linux VM as remote host — [README](https://github.com/OrchestratorInc/agent-orchestrator).
- Omnara: machines run `omnarad` (laptop, VM, container) or one of 13 sandbox providers; "If your laptop goes offline, the agent can continue in a sandbox and sync its work" — [README](https://github.com/omnara-ai/omnara).
- Sculptor: one Docker container per agent — [docs.imbue.com](https://docs.imbue.com/features/containers).
- Vibe Kanban: "each workspace gives an agent a branch, a terminal, and a dev server" — [README](https://github.com/BloopAI/vibe-kanban).
- Emdash: remote projects over SSH/SFTP; auth via SSH agent, key or password — [README](https://github.com/generalaction/emdash).
- container-use (archived): "Each agent gets a fresh container in its own git branch", exposed as an MCP server — [README](https://github.com/dagger/container-use).
- Coder: workspaces are the sandbox; Coder Agents control plane connects to the workspace for tool calls — [Coder docs](https://coder.com/docs/ai-coder/agents).

### Inferences
- None of the OSS tools give strong process isolation by default except container-based ones; a lighthouse-style dispatcher that already uses a devcontainer has an isolation story at least as strong as most of them.

### Gaps
- OpenHands Agent Canvas worktree vs sandbox defaults when driving third-party ACP agents: not verified.

## 5. Forge support (GitHub/GitLab/Forgejo/Gitea/…) and issue/PR integration

### Takeaway
Most workplaces are GitHub-only (often via `gh`). Verified multi-forge support exists in Paseo (GitHub, GitLab, Gitea, Forgejo, Codeberg), OpenHands (GitHub, GitLab, Bitbucket incl. Data Center, Azure DevOps, Forgejo), Agent Orchestrator (GitHub, GitLab for SCM and tracker), and Emdash (issue intake from GitHub, GitLab, Forgejo, Linear, Jira and more). T3 Code also has GitHub, GitLab, Bitbucket, Azure DevOps and Forgejo packages. No mature Forgejo/Gitea-native agent workplace exists; only small bots and actions.

### Cited Findings
- Paseo forge modules in `packages/app/src/git/forges/`: `codeberg`, `forgejo`, `gitea`, `github`, `gitlab` — [GitHub tree](https://github.com/getpaseo/paseo/tree/main/packages/app/src/git/forges). Forges are a registry/manifest: "Adding a new forge means adding files in a new directory/module that implement an interface, plus one entry in the centralized registry" — [docs/forge-providers.md](https://github.com/getpaseo/paseo/blob/main/docs/forge-providers.md). GitLab pipelines and change requests are handled in server services — [GitHub](https://github.com/getpaseo/paseo/tree/main/packages/server/src/services).
- OpenHands `ProviderOptions`: github, gitlab, bitbucket, bitbucket_data_center, azure_devops, forgejo — [src/types/settings.ts](https://github.com/OpenHands/OpenHands/blob/main/src/types/settings.ts). Automations "Run on a schedule or in response to webhook events" — [README](https://raw.githubusercontent.com/OpenHands/OpenHands/main/README.md).
- Agent Orchestrator: `backend/internal/adapters/scm/{github,gitlab,multi}` and `tracker/{github,gitlab,multi}` — [GitHub tree](https://github.com/OrchestratorInc/agent-orchestrator/tree/main/backend/internal/adapters); README requires `gh auth` and cloud projects start from a GitHub repository — [README](https://github.com/OrchestratorInc/agent-orchestrator).
- Emdash: "Send issues and tickets from Linear, GitHub, Jira, GitLab, Asana, Featurebase, Monday.com, Forgejo, Plain, or YouTrack into an agent"; review diffs and open PRs — [README](https://github.com/generalaction/emdash).
- Vibe Kanban `crates/git-host/src`: `azure`, `github` only — [GitHub tree](https://github.com/BloopAI/vibe-kanban/tree/main/crates/git-host/src); "open PRs with AI-generated descriptions, review on GitHub" — [README](https://github.com/BloopAI/vibe-kanban).
- Paradev: `gh` "enables the pull request workflows"; automations on GitHub PR events, Slack, Linear, Sentry, webhook (Pro) — [README](https://github.com/ParadevAI/Paradev). Code search for "gitlab" found only marketing/shell files — [GitHub search](https://github.com/ParadevAI/Paradev).
- Claude Squad: needs `gh`; `s` commits and pushes "to github" — [README](https://github.com/smtg-ai/claude-squad).
- Sculptor: "opening a GitHub PR and tracking its status" — [README](https://github.com/imbue-ai/sculptor).
- Omnara: Slack, Discord and GitHub integrations — [README](https://github.com/omnara-ai/omnara).
- T3 Code (comparison): packages `source-control-github`, `-gitlab`, `-bitbucket`, `-azure-devops`, `-forgejo` — [GitHub tree](https://github.com/pingdotgg/t3code/tree/main/packages).
- Forgejo/Gitea-native: claude-code-gitea-action (Claude Code on Gitea comments) — [GitHub](https://github.com/markwylde/claude-code-gitea-action); opencode-forgejo-bot (sandboxed OpenCode PR reviews, webhook dispatcher with SQLite queue) — [git.pleroma.social](https://git.pleroma.social/opencode-fix-bot/opencode-forgejo-bot); Igor, a personal scheduled coding agent submitting to a Forgejo instance — [engineered.at](https://engineered.at/articles/introducing-igor); Fedora Forge uses Forgejo Actions for CI and LLM review — [happyassassin.net](https://happyassassin.net/posts/2026/01/19/ci-and-llm-review-on-fedora-forge-with-forgejo-actions). A Forgejo user found Actions runners poor for multi-round issue context — [search summary, hn.nuxt.dev](https://hn.nuxt.dev/item/48542433).

### Inferences
- On the forge axis, Paseo and OpenHands are the only full-workplace OSS candidates with Forgejo/Gitea support today; Agent Orchestrator covers GitHub+GitLab.
- A Forgejo-first organisation would still need its own dispatcher glue; the native ecosystem is review bots and actions, not workplaces.

### Gaps
- Depth of Paseo's Gitea/Forgejo support (PR creation, checks, issues) not tested; only module presence verified.
- Coder external-auth providers for Coder Agents PR delivery not verified (page only says "branches and pull requests, all under the developer's own identity").
- OpenHands GitLab/Forgejo parity with GitHub (e.g. webhook automations per provider) not verified.

## 6. Integration surface for an external dispatcher (API, CLI, webhooks, events)

### Takeaway
Best external-control surfaces: OpenHands Agent Server (REST + TypeScript client + webhooks/schedules), Paseo (CLI, TypeScript SDK, WebSocket API, MCP server, remote daemons), Omnara (REST API with event stream and approvals, cron triggers), Paradev (CLI/SDK/MCP, automations behind Pro), Agent Orchestrator (`ao` CLI over daemon routes), opencode (OpenAPI server) and Codex app-server (JSON-RPC). Desktop-first tools (Emdash, Nimbalyst, Sculptor) and Claude Squad offer little or nothing.

### Cited Findings
- OpenHands: Agent Server REST API; "A browser-compatible TypeScript client is available in the typescript-client repo"; schedules and webhook automations — [README](https://raw.githubusercontent.com/OpenHands/OpenHands/main/README.md). Python SDK in OpenHands/software-agent-sdk (MIT, active) — [GitHub](https://github.com/OpenHands/software-agent-sdk).
- Paseo: `paseo run …` CLI incl. remote daemons; SDK quickstart/recipes/API reference; daemon has WebSocket API and MCP server; plugins run on the daemon — [README](https://github.com/getpaseo/paseo). "MCP, CLI, TypeScript SDK, plugins"; GitHub/Slack/Discord triggers — [cloudroom.dev](https://www.cloudroom.dev/blog/open-source-agent-orchestrators).
- Omnara: "Your app, the CLI, and the dashboard all use the same REST API"; API covers "launch · input · event stream · approvals"; OpenAPI; cron triggers; `OMNARA_TOKEN` — [README](https://github.com/omnara-ai/omnara).
- Paradev: "Drive the entire app and cloud from the CLI, the SDK, or over MCP. Create workspaces, start agents, and read their terminals" — [README](https://github.com/ParadevAI/Paradev).
- Agent Orchestrator: bundled `ao` CLI; docs/cli "CLI behavior and daemon route mapping" — [README](https://github.com/OrchestratorInc/agent-orchestrator).
- Vibe Kanban: exposes an MCP server (`MCP_HOST`, `MCP_PORT`) and a backend API with configurable allowed origins — [README](https://github.com/BloopAI/vibe-kanban).
- Herdr: "agents drive herdr through the cli and socket api: they can spawn panes, prompt each other, and wait until another agent is genuinely blocked" — [README](https://github.com/herdrdev/herdr).
- Coder Agents: chat API and MCP clients (`busy_behavior: queue`); REST-style routes like `/api/v2/organizations/{organization}/chats/models` — [Coder docs](https://coder.com/docs/ai-coder/agents), [changelog](https://coder.com/changelog/coder-2-37).
- opencode: OpenAPI spec at `/doc` for generating clients — [opencode docs](https://opencode.ai/docs/server/).
- Codex app-server: `generate-ts` / `generate-json-schema`; for CI and job automation OpenAI points to the Codex SDK instead — [OpenAI docs](https://learn.chatgpt.com/docs/app-server).

### Inferences
- For lighthouse as an external orchestrator, OpenHands and Paseo are the two OSS workplaces whose API surface, forge breadth and headless web UI together meet the hard requirements; Omnara meets API/self-host but runs its own agent loop instead of wrapping subscription harnesses.
- A thin approach — dispatcher talks ACP to harnesses directly, workplace only as viewer — is viable because OpenHands and many small GUIs already speak ACP.

### Gaps
- No tool documents a standard event schema (e.g. CloudEvents) for run state; every API is proprietary.

## 7. Emerging open standards as common layer (ACP, MCP, AGENTS.md, A2A, OpenTelemetry)

### Takeaway
MCP and AGENTS.md are settled and governed by the Linux Foundation's Agentic AI Foundation (AAIF); ACP is the de facto client-to-agent protocol for editors/workplaces (v2 in preview, Registry live, remote transport WG) but is not in a foundation; A2A sits in agent-to-agent space with little workplace adoption; OpenTelemetry GenAI conventions are emitted by Codex and Claude Code but are still "Development" status.

### Cited Findings
- AAIF formed 2025-12-09 under the Linux Foundation with founding projects MCP (Anthropic), goose (Block) and AGENTS.md (OpenAI); Platinum members AWS, Anthropic, Block, Bloomberg, Cloudflare, Google, Microsoft, OpenAI — [Linux Foundation](https://linuxfoundation.org/press/linux-foundation-announces-the-formation-of-the-agentic-ai-foundation). 305 member organisations by 2026-10-22 — [Linux Foundation](https://www.linuxfoundation.org/press/agentic-ai-foundation-surpasses-300-members-in-less-than-one-year).
- AGENTS.md adoption "more than 60,000 open source projects" — [Linux Foundation](https://linuxfoundation.org/press/linux-foundation-announces-the-formation-of-the-agentic-ai-foundation); 40,000 per [Campus Technology](https://campustechnology.com/Articles/2025/12/15/Newly-Launched-Agentic-AI-Foundation-Brings-Together-Tech-Giants-for-Open-Source-AI-Development.aspx) (conflict). agentsmd/agents.md repo MIT, 25.9k stars, last push 2026-09-10 — [GitHub](https://github.com/agentsmd/agents.md).
- ACP 2026 timeline: Sergey Ignatov (JetBrains) lead maintainer 2026-02-04; ACP Registry released 2026-03-09; Transports Working Group (WebSockets/HTTP, led by JetBrains and Block) 2026-04-22; ACP v2 draft 2026-07-20; ACP v2 preview 2026-11-20 with "Background work, subagents in the baseline, and replay and retry rules" — [agentclientprotocol.com/updates](https://agentclientprotocol.com/updates.md). Repo Apache-2.0, 4.8k stars, active — [GitHub](https://github.com/agentclientprotocol/agent-client-protocol).
- ACP adoption: JetBrains joined Google and Zed — [The Register](https://www.theregister.com/2025/10/07/jetbrains_acp_vs_code/); "over 25 agents support ACP" and GitHub Copilot CLI support (Jan 2026) — [morphllm](https://www.morphllm.com/agent-client-protocol); AWS rebuilt Kiro around ACP, while VS Code had not adopted ACP as native boundary as of Aug 2026 — [The New Stack](https://thenewstack.io/kiro-agent-client-protocol/). ACP complements MCP: MCP is agent-to-tool, ACP client-to-agent — [Thoughtworks Radar](https://www.thoughtworks.com/radar/platforms/agent-client-protocol-acp).
- Name clash: IBM BeeAI's "Agent Communication Protocol" (also ACP) merged into A2A under the Linux Foundation — [search summary citing Thoughtworks/Register](https://www.thoughtworks.com/radar/platforms/agent-client-protocol-acp) (secondary).
- A2A: a2aproject/A2A Apache-2.0, 26.9k stars, active — [GitHub](https://github.com/a2aproject/A2A). No workplace in this survey advertises A2A.
- OpenTelemetry GenAI: agent spans doc status "Development"; conventions moved to dedicated repo semantic-conventions-genai on 2026-06-12 (semconv v1.42.0) — [OTel spec](https://opentelemetry.io/docs/specs/semconv/gen-ai/gen-ai-agent-spans/index.md), [semantic-conventions-genai](https://github.com/open-telemetry/semantic-conventions-genai); "not one is marked Stable" — [dev.to analysis](https://dev.to/azena-ai/opentelemetrys-genai-semantic-conventions-are-not-stable-yet-heres-what-actually-shipped-in-2026-3mke); Codex, VS Code Copilot and Claude Code (beta) emit OTel GenAI data — [secondary summary, greptime](https://greptime.com/blogs/2026-05-09-opentelemetry-genai-semantic-conventions) (not verified against vendor docs).
- MCP spec repo active (last push 2026-12-08) — [GitHub](https://github.com/modelcontextprotocol/modelcontextprotocol).

### Inferences
- A future-proof stack for lighthouse: AGENTS.md for instructions (already used), MCP to expose lighthouse to agents, ACP to drive heterogeneous harnesses, OTel GenAI for telemetry once stable. A2A is not relevant for coding workplaces yet.
- ACP's missing piece for remote orchestration (WebSocket/HTTP transport) is being standardised in 2026; until then workplaces bridge it with their own daemons.

### Gaps
- No source found for ACP joining AAIF or another foundation.
- Which workplaces export OTel traces themselves (as opposed to the harness) — not found.
