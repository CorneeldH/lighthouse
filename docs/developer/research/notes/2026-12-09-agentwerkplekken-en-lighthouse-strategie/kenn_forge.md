# Kenn Forge (kenn-forge): profile as of 9 December 2026

Scope: what Kenn Forge is, who builds it, license and openness, architecture, features, API surface
(HTTP, MCP, fleet), supported forges and harnesses, UI, roadmap and direction, open standards,
extensibility, and integration points for an external orchestrator such as lighthouse.

Method: GitHub repo metadata, releases, issues and docs read with `gh` (read-only); kenn.io and
forge.kenn.io fetched; the local install inspected read-only: `~/.local/bin/kenn-forge`, the daemon
metadata in `~/.kenn/forge/daemon.*.json`, and the OpenAPI document served by the running daemon at
`http://127.0.0.1:8091/api/v1/openapi.json`. Local observations are cited as "local" with the path or
command. The local daemon runs **v0.10.0** (built 2026-11-30). The latest release is **v0.11.0**
(2026-12-08). Local API counts below come from v0.10.0.

## 1. Who maintains Kenn Forge, where is the source, what license, how active is development?

### Takeaway
Kenn Software, Inc. builds Kenn Forge. This small company is led by Wes McKinney (creator of pandas,
co-creator of Apache Arrow). The source is the public MIT-licensed Go repo `kenn-io/forge`. The project
moves very fast: 11 releases since August 2026, roughly one a week since November, and about 346
merged PRs in the 30 days before 9 Dec 2026. Four core people write most of the code, with heavy agent
assistance.

### Cited Findings
- Repo `kenn-io/forge` is public, primary language Go, MIT license, created 2026-03-30. Last push was
  2026-12-09. It has 208 stars and 32 forks, and the homepage is forge.kenn.io — [GitHub API repo metadata](https://github.com/kenn-io/forge)
- Repo description: "Local-first maintainer console with built-in agent workspaces: triage PRs, issues,
  and CI across GitHub, GitLab, Forgejo, and Gitea, then turn any item into a worktree session running
  your coding agent. One binary, no inbox." — [kenn-io/forge](https://github.com/kenn-io/forge)
- The README states the copyright holder: "Copyright (c) 2026 Kenn Software, Inc." NOTICE adds:
  "Earlier contributions also carry the following copyright notice: Copyright (c) 2026 Wes McKinney and
  kenn-forge contributors". So the project began as Wes McKinney's personal project — [NOTICE](https://github.com/kenn-io/forge/blob/main/NOTICE), [README](https://github.com/kenn-io/forge/blob/main/README.md)
- Kenn Software describes itself as "a small team of veteran builders led by Wes McKinney" building "a
  new stack of development and knowledge systems for the agentic era". The named team is Wes McKinney,
  Phillip Cloud and Marius van Niekerk — [kenn.io](https://kenn.io)
- Sibling Kenn products (versions as on kenn.io in Dec 2026; the second number is likely GitHub stars):
  - AgentsView v0.50.0 (6,656)
  - msgvault v0.27.0
  - roborev v0.78.0 (1,844): background code review
  - kata v0.26.0: local issue tracker for agents
  - Kenn Forge v0.11.0 (208)
  - docbank v0.20.0
  - Ghosthub v0.15.0: Mac terminal for tmux, Herdr and Zellij
  - kwt v0.11.0: worktree and tmux manager
  - BenchDB

  — [kenn.io](https://kenn.io)
- kenn.io publishes no funding, pricing or business model, and no explicit roadmap. It has per-product
  "devlog" links and blog posts such as "How Kenn is doing Agentic Engineering" (Aug 12, 2026) — [kenn.io](https://kenn.io)
- Top contributors by commit count: mariusvniekerk 962, wesm 467, rodboev 313, cpcloud 234,
  renovate[bot] 123, salmonumbrella 17, kenn-hound[bot] 14, then a long tail of 1–3 commits — [GitHub contributors API](https://github.com/kenn-io/forge/graphs/contributors)
- Merged PRs from 2026-11-09 to 2026-12-09: 346.
  - By author: rodboev 100, mariusvniekerk 72, wesm 66, cpcloud 64, renovate 14, kenn-hound bot 14,
    salmonumbrella 13, biggestbinary 2, AlexanderLanin 1.
  - PR numbers reached #2300 on 2026-12-09.

  — [kenn-io/forge pulls](https://github.com/kenn-io/forge/pulls?q=is%3Apr+is%3Amerged)
- Release history:
  - v0.1.0 (2026-08-04, "first public release")
  - v0.2.0 (08-11), v0.3.0 (09-19), v0.5.0 and v0.5.1 (10-23)
  - v0.6.0 (11-07), v0.7.0 (11-12), v0.8.0 (11-14), v0.9.0 (11-24), v0.10.0 (12-01)
  - v0.11.0 (12-08)

  — [Releases](https://github.com/kenn-io/forge/releases)
- The issue tracker is lightly used: 14 open and about 90 closed issues. Discussions are disabled. Work
  is driven by PRs — [Issues](https://github.com/kenn-io/forge/issues)
- The repo is built for agents. It has `AGENTS.md`, `CLAUDE.md`, `.claude/`, `.codex/`, `.agents/`,
  `.roborev.toml`, `.kata.toml` and a `context/` directory with about 30 topic docs. Issues and PRs are
  often "Drafted with Codex" — [repo tree](https://github.com/kenn-io/forge), [issue #2127](https://github.com/kenn-io/forge/issues/2127)
- Distribution:
  - GitHub Releases with binaries for Linux, macOS and Windows (amd64 and arm64), plus an Android APK
    (a client only) and `SHA256SUMS`.
  - Source builds need Go 1.27.4+ and Bun. The repo also contains Rust (`Cargo.toml`, a Rust PTY manager).
  - Workspaces need Git and tmux or Rex on a Unix-like host. Windows supports the dashboard and
    provider actions only.

  — [README](https://github.com/kenn-io/forge/blob/main/README.md)
- Requests for PyPI or npm distribution (#911) got the reply "duly noted" from wesm. Public container
  images are pending (#2127, #1263), and image publication sits in a private `kenn-io/kenn-dist`
  pipeline — [#911](https://github.com/kenn-io/forge/issues/911), [#2127](https://github.com/kenn-io/forge/issues/2127)

### Inferences
- Kenn Forge is a company-backed open-source project (MIT) with a tight core team. It is not a
  community project, so direction is set by Kenn Software.
- It is pre-1.0 and changes fast. Each weekly release brings dozens of changes and sometimes breaking
  changes (see section 3). Any integration should expect API drift.
- The heavy use of sibling Kenn libraries (`go.kenn.io/kit`, `kwt`, `kata`, `kit-ui`) means some
  behaviour lives in other kenn-io repos. Agent-hook config mutation, for example, sits in kit.

### Gaps
- No public statement on governance, a commercial edition, funding or long-term commitment was found.
- The kenn.io devlog pages were not fetched individually.
- The git history before the move to the kenn-io org was not checked. NOTICE suggests an earlier
  personal-copyright phase, but no earlier repo name was found.

## 2. What features exist now?

### Takeaway
Kenn Forge has two halves in one Go binary:
- an agent-workspace manager: worktrees, agent chats over ACP, T3 Code, tmux or Rex terminals,
  adoption of external agents, quick actions, a fleet and devboxes;
- a local SQLite mirror of forge data: PRs, issues, diffs, CI checks, reviews, stacks, merge queues,
  Dependabot alerts and notifications, across GitHub, GitLab, Forgejo, Gitea and Bitbucket, with a
  dense Svelte web UI, a phone UI and an Android app.

Worklists and an MCP companion with 23–24 tools tie the two halves together for agents.

### Cited Findings
- **Positioning.** "An integrated agent workspace with local-first code forge sync … pairs isolated Git
  worktrees for coding agents (native ACP chats, embedded T3 Code threads, and durable tmux or Rex
  terminals) with a local SQLite mirror of your pull requests, issues, diffs, merge queues, security
  alerts, and activity across GitHub, GitLab, Forgejo, Gitea, and Bitbucket, served from one binary." — [README](https://github.com/kenn-io/forge/blob/main/README.md)
- **Architecture.** "A Go/Huma server syncs provider-backed pull requests, issues, and activity into
  SQLite and serves an embedded Svelte 5 SPA. Kata and Docs are separate first-class modes … builds
  without CGO." — [AGENTS.md](https://github.com/kenn-io/forge/blob/main/AGENTS.md)
- **Target user.** PRODUCT.md describes the user as "maintainers who manage pull requests, issues,
  reviews, CI signals, and local workspaces across a small fixed set of repositories". Design values:
  "Expert, dense, calm, and sharp" and keyboard-first — [PRODUCT.md](https://github.com/kenn-io/forge/blob/main/PRODUCT.md)
- **Forges.** The canonical providers are GitHub, GitLab, Forgejo, Gitea and Bitbucket Cloud/Data
  Center. `gitealike` is the shared adapter for Forgejo and Gitea. "Provider capabilities vary." — [AGENTS.md](https://github.com/kenn-io/forge/blob/main/AGENTS.md), [README](https://github.com/kenn-io/forge/blob/main/README.md)
  - Note: the GitHub repo description and PRODUCT.md still list only four forges (no Bitbucket), so
    Bitbucket support is newer.
  - Azure DevOps is requested (#1497, open, no response) — [#1497](https://github.com/kenn-io/forge/issues/1497)
- **Harnesses.** "Run coding agents (Claude Code, Codex, Antigravity, Pi, T3 Code, or custom CLIs) in
  worktree-backed workspaces with ACP or embedded T3 Code chats, durable tmux or Rex sessions,
  one-click quick actions, and external-agent adoption." — [README](https://github.com/kenn-io/forge/blob/main/README.md)
  - v0.11.0 adds icons for Factory Droid, fx, Open Interpreter and Muse Personal. — [v0.11.0](https://github.com/kenn-io/forge/releases/tag/v0.11.0)
  - Shared warm ACP agent processes exist for `claude-agent-acp`, `codex-acp` and `omp`. — [v0.6.0](https://github.com/kenn-io/forge/releases/tag/v0.6.0)
- **Custom agents.** Add an `[[agents]]` entry with `key`, `label`, `command`, `env`, `enabled` and an
  optional `protocol = "acp"` or `"t3code"`. Forge strips tokens from agent environments and applies the
  per-agent `env` on top — [configuration.md](https://github.com/kenn-io/forge/blob/main/docs/configuration.md)
  - Locally, lighthouse's host uses three custom targets: `forge_agent.sh software|notes|infra`. — local `~/.kenn/forge/config.toml`
- **Workspaces.**
  - Each workspace has its own worktree from a Forge-managed bare clone, at
    `<platform>/<host>/<owner>/<name>/<item>`.
  - A workspace can come from a PR, an issue (from `origin/HEAD`), an ad-hoc branch, a Kata task, or a
    local project.
  - Forge keeps a warm "spare worktree" per repo.
  - Deletion is a compare-and-swap with conflict codes `worktreeDirty`, `workspaceSetupInProgress` and
    `workspaceDeletionInProgress`.

  — [context/workspace-apis.md](https://github.com/kenn-io/forge/blob/main/context/workspace-apis.md)
- **Agent context injection.** Codex and Pi get `AGENTS.override.md` (context plus the root
  `AGENTS.md`, up to 1 MiB). Claude gets an additive `CLAUDE.local.md`. Source-system prose is wrapped in
  `<untrusted-source-text>` fences as a prompt-injection boundary — [context/workspace-apis.md](https://github.com/kenn-io/forge/blob/main/context/workspace-apis.md)
- **Adopting external agents.** With `[workspaces] adopt_external_agents = true` (v0.10.0), Forge
  adopts agents started elsewhere: external terminals, Herdr panes, or T3 Code threads. Adoption happens
  once the agent's worktree holds an open PR's head. Deleting an adopted workspace removes only the
  Forge record — [configuration.md](https://github.com/kenn-io/forge/blob/main/docs/configuration.md), [v0.10.0](https://github.com/kenn-io/forge/releases/tag/v0.10.0)
- **Agent status via hooks.** `kenn-forge agent-hook` receives lifecycle hooks
  (`POST /api/v1/agent-hooks/{agent}`, with headers such as `X-Kenn-Forge-Runtime-Session-Key`).
  - Statuses: working, approval needed, input needed, done. v0.11.0 adds "Waiting" for background work.
  - `kenn-forge agent setup` wires Claude Code and Codex hooks plus MCP in one command (v0.9.0).

  — local OpenAPI; [forge.kenn.io](https://forge.kenn.io); [v0.9.0](https://github.com/kenn-io/forge/releases/tag/v0.9.0); [v0.11.0](https://github.com/kenn-io/forge/releases/tag/v0.11.0)
- **Forge cache: sync and search.** Forge syncs PRs, issues, commits, merge queues and security alerts
  into SQLite, searchable by text or meaning (optional embeddings), offline too — [forge.kenn.io](https://forge.kenn.io)
- **Forge cache: merge queues (v0.6.0).** A Queues tab, add and remove PRs from GitHub merge queues,
  merge whole native stacks (`gh stack`), deferred "merge after CI", and approve waiting Actions runs on
  fork PRs — [v0.6.0](https://github.com/kenn-io/forge/releases/tag/v0.6.0)
- **Forge cache: security alerts (v0.10.0).** Dependabot alerts and CVEs: an Open vulnerabilities
  counter, filters (Has CVE, Severity, Fix available), and
  `GET /host/{platform_host}/repo/{provider}/{owner}/{name}/security-alerts` — [v0.10.0](https://github.com/kenn-io/forge/releases/tag/v0.10.0); local OpenAPI
- **Forge cache: changed-line counts (v0.9.0).** `GET /pulls` reports `line_kinds` (code, docs, data,
  generated), computed from local clones — [v0.9.0](https://github.com/kenn-io/forge/releases/tag/v0.9.0)
- **gh shim.** A `gh` symlink to `kenn-forge` answers piped `gh pr list` and `gh pr view <n>` JSON
  queries from synced data and passes everything else to the real `gh` — [README](https://github.com/kenn-io/forge/blob/main/README.md)
- **Review triage.**
  - roborev integration (v0.9.0): a Roborev chip with the review history (Current, Superseded,
    Addressed), and a three-state Roborev findings filter in the UI and the MCP pull list.
  - MCP tool `kenn_forge_find_review_candidates`.

  — [v0.9.0](https://github.com/kenn-io/forge/releases/tag/v0.9.0), [kenn-forge-mcp.md](https://github.com/kenn-io/forge/blob/main/docs/kenn-forge-mcp.md)
- **Worklists.** Ranked lists of synced PRs and issues, built by people or agents.
  - Each item can carry a score, section, note and caveat.
  - Forge tracks freshness ("fresh, changed, or gone since the list was written") and handled marks.
  - Lists can be shared as `kenn://` links or `/worklists/import#v1...`.

  — [kenn-forge-mcp.md](https://github.com/kenn-io/forge/blob/main/docs/kenn-forge-mcp.md)
- **Fleet.** One hub owns provider sync, provider changes and the fleet-wide view. Each spoke owns its
  local repos, worktrees, Git, processes and tmux.
  - It runs over private HTTPS, with Tailscale Serve supported.
  - A NAT'd spoke keeps a tunnel to the hub (v0.6.0).
  - "Linux devboxes can attach using short-lived GitHub App credentials."
  - "In a fleet, update the hub before the spokes" (v0.7.0).

  — [federated-fleet.md](https://github.com/kenn-io/forge/blob/main/docs/federated-fleet.md), [forge.kenn.io](https://forge.kenn.io), [v0.6.0](https://github.com/kenn-io/forge/releases/tag/v0.6.0), [v0.7.0](https://github.com/kenn-io/forge/releases/tag/v0.7.0)
- **UI.**
  - Web UI at `http://127.0.0.1:8091` (Svelte), a phone UI (`/m/...`) and an Android client APK.
  - "Embedded Forge" can be themed by a host page; Ghosthub embeds it.
  - Other modes: a Docs mode (local Markdown folders) and a Kata mode.

  — [README](https://github.com/kenn-io/forge/blob/main/README.md), [v0.11.0](https://github.com/kenn-io/forge/releases/tag/v0.11.0), [kenn.io](https://kenn.io)
- **CLI.** Subcommands: `activity`, `agent`, `agent-hook`, `api` (relays one request to the daemon),
  `archive`, `config`, `daemon`, `devbox`, `docs`, `embeddings`, `fleet`, `gh`, `github-app`, `issues`,
  `mcp`, `pulls`, `quickstart`, `rate-limits`, `repos`, `serve`, `stacks`, `sync`, `version`,
  `workspaces`. Output is JSON, YAML or JSONL — local `kenn-forge --help` (v0.10.0 binary)
- **Telemetry.** Anonymous usage telemetry is opt-in and off by default — [configuration.md](https://github.com/kenn-io/forge/blob/main/docs/configuration.md)

### Inferences
- Lighthouse uses only the workspace and runtime half. The forge-cache half overlaps with what lighthouse
  does today through `gh` and its own forge layer: PR state, CI checks, merge queues, review state and
  security alerts. That overlap could be read from Forge with no extra provider API budget.
- Forge's own agent-context injection (`CLAUDE.local.md`, `AGENTS.override.md`) and its hook-based
  status are parallel mechanisms to lighthouse's carrier, instructions file and transcript reading. An
  integration should decide who owns that layer.

### Gaps
- The full docs of `docs/workflows/` (worklists, workspaces) and `docs/devboxes.md` were not read in
  full.
- Whether the security-alert sync covers forges other than GitHub (Dependabot) was not verified. Docs
  mention only Dependabot.

## 3. What is on the roadmap / recent changelog direction (late 2026)?

### Takeaway
Kenn Software publishes no formal roadmap. The direction is visible in releases and in a few
"Roadmap:" issues:
1. More terminal and agent hosts: Rex in v0.11.0, Herdr Core next, T3 Code, Antigravity, Pi.
2. Deeper agent adoption and ACP chat quality.
3. Fleet and devbox maturity.
4. Merge-queue and review workflow (roborev).
5. Security alerts.
6. Easier onboarding: token setup, local-only repos.
7. Scale and performance on large stores.
8. MCP alignment with new spec features, such as the Skills extension.

### Cited Findings
- **v0.11.0 (2026-12-08).**
  - Rex as a terminal multiplexer instead of tmux (workspaces survive Forge restarts).
  - A built-in T3 Code agent with embedded chat.
  - Token-based account connect for GitHub, GitLab, Forgejo and Gitea.
  - Setup without any code host (local Git repos only).
  - `@org/team` author filters.
  - Settings UI for sync, notifications and idle-stop.
  - A Waiting status for agents with background work.
  - Antigravity steering.
  - Performance work, for example the Open PR list paged at 200 (from 714 ms to 59 ms at 8,808 PRs).
  - Many sync robustness fixes for GitLab, Gitea and GitHub.
  - "MCP 2026-07-28 stdio clients now negotiate `2026-07-28`."

  — [v0.11.0](https://github.com/kenn-io/forge/releases/tag/v0.11.0)
- **v0.11.0 breaking changes.** T3 Code adoption moved from hooks to T3 Code's thread inventory.
  `[notifications] enabled` was replaced by `polling_disabled` and `sync_interval` — [docs/changelog.md](https://github.com/kenn-io/forge/blob/main/docs/changelog.md)
- **v0.10.0 (2026-12-01).**
  - The `kenn-forge mcp serve` stdio relay.
  - `adopt_external_agents`.
  - `agent-hook status` and `--dry-run`.
  - Merge-queue pill and panel.
  - Hover previews across all five forges.
  - Security alert tracking.
  - Roborev shared-key auth.
  - Spoke-to-spoke login tickets.

  — [v0.10.0](https://github.com/kenn-io/forge/releases/tag/v0.10.0)
- **v0.9.0 (2026-11-24).**
  - Resume ACP agent sessions, including ones started in the agent's CLI.
  - `kenn-forge agent setup`.
  - Roborev review history and filters.
  - Tailscale Serve `app_capability` auth.
  - Kata-task source in `kenn_forge_spawn_workspace_with_agent`.
  - `line_kinds`.
  - An `Archived` flag on `/repos`.

  — [v0.9.0](https://github.com/kenn-io/forge/releases/tag/v0.9.0)
- **v0.7.0 (2026-11-12).**
  - Breaking: `kenn-forge pulls` and `issues` print compact summaries (`--full` restores full records).
  - Create workspaces on any fleet machine from any UI.
  - Declarative fleet membership in `config.toml`.
  - Upgrade note: "update the hub before the spokes".

  — [v0.7.0](https://github.com/kenn-io/forge/releases/tag/v0.7.0)
- **v0.6.0 (2026-11-07).**
  - Merge queues, stack merge, failed-CI-to-agent-chat prompts.
  - `source_revision` on workspace create ("so repeated agent runs use the same source").
  - `disable_forge_tools` for ACP agents.
  - Agents park after 30 minutes idle.
  - MCP tool descriptions 72% shorter.
  - Manual kanban states removed, and "Upgrading permanently deletes stored kanban values".

  — [v0.6.0](https://github.com/kenn-io/forge/releases/tag/v0.6.0)
- **Open roadmap and direction issues.**
  - #2266 "Roadmap: run workspace terminals in Herdr Core" (2026-12-07), building on the Rex work
    (#2220, #2234, #2248, #2263, #2265).
  - #2232 "MCP: serve guidance through the Skills extension" (SEP-2640), as `skill://kenn-forge/<name>/SKILL.md`.
  - #2228 agent setup should leave hooks and MCP servers that other managers wrote alone.
  - #2127 and #1263 public container images and running without startup scripts.
  - #1497 Azure DevOps.
  - #930 Linear integration interest.
  - #911 PyPI and npm distribution.

  — [#2266](https://github.com/kenn-io/forge/issues/2266), [#2232](https://github.com/kenn-io/forge/issues/2232), [#2228](https://github.com/kenn-io/forge/issues/2228), [#2127](https://github.com/kenn-io/forge/issues/2127), [#1497](https://github.com/kenn-io/forge/issues/1497), [#911](https://github.com/kenn-io/forge/issues/911)
- **Activity on main after v0.11.0** (2026-12-08/09): onboarding (agent setup prompt), mobile `kenn://`
  links, theme work for embedding, agent-hook foreign-hook handling, and moving slow startup work off
  `/healthz` (open PR #2213) — [commits](https://github.com/kenn-io/forge/commits/main)

### Inferences
- The center of gravity is moving toward "Forge as the hub for any agent runtime." It adds
  multiplexers (tmux, Rex, Herdr Core) and agent hosts (ACP, T3 Code), and adopts agents it did not
  start. For lighthouse, Forge increasingly wants to observe externally started agents rather than only
  launch them. `adopt_external_agents` plus hooks could let lighthouse launch runs its own way (local
  adapter) and still have them show up in Forge.
- Breaking changes appear in about one release in three: v0.6.0 (kanban removed), v0.7.0 (CLI output,
  fleet store format) and v0.11.0 (T3 Code, notifications). The HTTP API has no version promise (see
  section 5).

### Gaps
- No public roadmap document, milestone set or project board was found. Direction is inferred from
  releases and a handful of issues.
- The kenn.io blog posts and devlogs were not read, so they may hold roadmap statements.

## 4. What open standards does it use or support?

### Takeaway
Kenn Forge uses or supports these standards:
- **MCP**: HTTP endpoint plus a stdio relay, protocol revision 2026-07-28, with Skills extension
  adoption planned.
- **Agent Client Protocol (ACP)**: its native chat transport for Claude (`claude-agent-acp`), Codex
  (`codex-acp`), omp and Antigravity (`agy acp`).
- **OpenAPI 3.1**: an API document generated by Huma.
- **git worktrees**: plain worktrees from bare managed clones.
- **AGENTS.md conventions**: `AGENTS.override.md` and `CLAUDE.local.md` for injected context.
- **Agent lifecycle hooks**: Claude Code and Codex hook configs.

### Cited Findings
- **MCP endpoint.** "MCP is served by the running daemon over HTTP" at `http://127.0.0.1:8091/mcp` by
  default (on by default when bound to loopback). Stdio clients use `kenn-forge mcp serve`. The older
  standalone stdio server that opened SQLite directly was removed. "The tool list exposes 23 curated
  tools by default, and 24 when Kata task targets are available." — [kenn-forge-mcp.md](https://github.com/kenn-io/forge/blob/main/docs/kenn-forge-mcp.md)
- **MCP protocol version.** stdio clients negotiate MCP `2026-07-28` (fixed in v0.11.0) — [v0.11.0](https://github.com/kenn-io/forge/releases/tag/v0.11.0)
- **MCP guidance.** Guidance is now a custom `kenn-forge://mcp/guidance` resource plus a
  review-candidates prompt. Plan: serve it through the MCP Skills extension (SEP-2640) — [#2232](https://github.com/kenn-io/forge/issues/2232)
- **MCP Apps.** The OpenAPI document lists `/mcp-apps/resource` and `/mcp-apps/call-tool`, and the MCP
  tool list includes `kenn_forge_render_app` and `kenn_forge_show_media`. This suggests MCP Apps
  (interactive UI) support; the docs reviewed do not mention it — local OpenAPI and the MCP tool list in
  this session
- **ACP.** "native ACP chats"; ACP options per quick action (model, effort, mode); resume of ACP
  sessions; `[[agents]] protocol = "acp"` — [README](https://github.com/kenn-io/forge/blob/main/README.md), [v0.6.0](https://github.com/kenn-io/forge/releases/tag/v0.6.0), [v0.9.0](https://github.com/kenn-io/forge/releases/tag/v0.9.0), [configuration.md](https://github.com/kenn-io/forge/blob/main/docs/configuration.md)
- **OpenAPI.** The local daemon serves `GET /api/v1/openapi.json`: OpenAPI 3.1.0, title "kenn-forge
  API", `info.version` 0.1.0, 380 paths (v0.10.0) — local `curl http://127.0.0.1:8091/api/v1/openapi.json`
  - v0.6.0 notes say "The API document marks UUID fields with `format: uuid`". — [v0.6.0](https://github.com/kenn-io/forge/releases/tag/v0.6.0)
- **Hooks.** Agent hooks are installed into `~/.claude/settings.json` and Codex hooks. Kit owns hook
  config mutation, and Forge never enables auto-approval — [context/workspace-apis.md](https://github.com/kenn-io/forge/blob/main/context/workspace-apis.md), [v0.11.0](https://github.com/kenn-io/forge/releases/tag/v0.11.0)
- **Git worktrees.** Forge uses bare managed clones (`core.bare=true`) with worktrees under
  `~/.kenn/forge/worktrees/...`. kwt (`go.kenn.io/kwt`) holds the reusable worktree lifecycle — [context/workspace-apis.md](https://github.com/kenn-io/forge/blob/main/context/workspace-apis.md)

### Inferences
- MCP and OpenAPI are the two standard integration surfaces. ACP is internal (Forge acts as the ACP
  client toward agents) and is not an interface Forge exposes to orchestrators.

### Gaps
- Agent-to-agent protocols (A2A) and ACP-as-server: no evidence found either way.
- The exact list of MCP tools that changed in v0.11.0 was not verified against the live v0.11.0 binary.

## 5. Integration points for an external orchestrator (spawn runs, read state, use the forge cache), and how easy is it to contribute upstream?

### Takeaway
An orchestrator has four surfaces:
1. The full HTTP API under `/api/v1` with bearer-token auth. It covers workspaces, runtime sessions,
   agent handoffs, fleet proxy routes, the snapshot, SSE `/events`, pulls, issues, security alerts and
   worklists.
2. The MCP companion: spawn a workspace with an agent, send messages, read item context, diffs, stacks
   and merge queues, and write worklists.
3. Custom `[[agents]]` targets: any command, which is how lighthouse's carrier and `forge_agent.sh`
   hook in.
4. Agent lifecycle hooks and external-agent adoption.

The API is unversioned in practice (`info.version` 0.1.0, pre-1.0, frequent change). Upstream
contributions are possible, and some external PRs are merged. But the codebase is large, agent-driven
and core-team dominated, and there is no CONTRIBUTING guide.

### Cited Findings
- **Auth and endpoint.** The daemon binds `127.0.0.1:8091`, `require_auth: true`, with the token at
  `~/.kenn/forge/auth_token`. MCP is listed at `127.0.0.1:8126` in local metadata. `node_id` is present
  (fleet) — local `~/.kenn/forge/daemon.3847400.json`
- **Main API groups** (v0.10.0, path prefix after `/api/v1`):
  - workspaces: `GET`/`POST /workspaces`, `/workspaces/{id}` and `/workspaces/{id}/runtime`, plus
    `runtime/sessions`, `runtime/agent-handoffs`, `targets`, `diff`, `diff/watch`, `commits`, `files`,
    `push`, `pull`, `retry`
  - ad-hoc workspaces: `POST /repo/{provider}/{owner}/{name}/workspaces` and
    `/host/{platform_host}/repo/...`
  - fleet: `/fleet/hosts/{host_key}/...`, which mirrors every workspace and runtime route; devbox:
    `/devboxes/{connection_id}/...`
  - host runtime sessions: `/runtime/sessions`
  - state: `/snapshot`, `/snapshot/raw`, `/snapshot/aggregate`, `/events` ("Stream server events"),
    `/federation/events`
  - forge cache: `/pulls...`, `/issues...`, `/stacks`, `/activity/thread-events`, `/notifications...`,
    `/rate-limits`, `/sync`, `/sync/status`, `/archive/snapshot`, `.../security-alerts`,
    `DELETE .../merge/queue`
  - worklists: `/worklists...`
  - other: `/kata/...`, `/settings/agents`

  — local OpenAPI (v0.10.0)
- **The `kenn-forge api` CLI** relays one request to the running daemon and adds the `/api/v1` prefix
  (v0.9.0) — [v0.9.0](https://github.com/kenn-io/forge/releases/tag/v0.9.0)
- **Endpoint contracts.** Workspace creation is event-confirmed (`workspace_created`). An endpoint may
  return 202 for an existing workspace. Hand-offs to `POST .../runtime/agent-handoffs` "deliver once to
  a named `session_key` without launching a second runtime" — [context/workspace-apis.md](https://github.com/kenn-io/forge/blob/main/context/workspace-apis.md)
- **Pinning the source.** `source_revision` on workspace create pins an exact commit (v0.6.0) — [v0.6.0](https://github.com/kenn-io/forge/releases/tag/v0.6.0)
- **MCP handoff contract.**
  - `kenn_forge_list_agent_targets`, then `kenn_forge_spawn_workspace_with_agent`. The source is a PR or
    issue, a repo with an optional ad-hoc branch, or a Kata task. The tool creates or reuses a workspace,
    launches a runtime, submits one message, and waits for the live hook session.
  - The tool "does not clean up a workspace or runtime after a later failure". On timeout, call again
    with `resume` (workspace ID plus runtime session key) to avoid a second agent.
  - `kenn_forge_send_agent_message` sends follow-ups.
  - "Historical sessions and arbitrary terminal bytes are not available through MCP."

  — [kenn-forge-mcp.md](https://github.com/kenn-io/forge/blob/main/docs/kenn-forge-mcp.md)
- **MCP forge cache tools.** `kenn_forge_list_repos` (stable `platform_repo_id` keys),
  `find_review_candidates`, `get_item_context`, `get_item_diff`, `get_stack_context`,
  `list_pull_contexts` (with `merge_queue: true`), `search_items` (with `semantic: true`) and
  `list_activity`. They "return the queue state Forge last synced and never add to or remove from a
  queue" — [kenn-forge-mcp.md](https://github.com/kenn-io/forge/blob/main/docs/kenn-forge-mcp.md)
- **Library.** Some Go packages are importable as a library, for example `go.kenn.io/forge/landedwork`
  for classifying changed files (v0.11.0) — [v0.11.0](https://github.com/kenn-io/forge/releases/tag/v0.11.0)
- **What lighthouse uses today.**
  - Through `internal/workplace/kennforge`: `/api/v1/workspaces`,
    `/api/v1/repo/<kind>/<repo>/workspaces`, `/api/v1/workspaces/{id}/runtime`,
    `.../runtime/agent-handoffs` with `{target_key, message}`, and
    `/api/v1/snapshot?include_peers=true`.
  - The fleet routes `/api/v1/fleet/hosts/<node_id>/...` were "Measured against forge v0.7.0".

  — [docs/workplace.md](../../../../../docs/workplace.md), [docs/host-assumptions.md](../../../../../docs/host-assumptions.md)
- **Gaps lighthouse documents in Forge's API.**
  - "Lighthouse cannot ask kenn-forge which versions a target knows (there is no endpoint for it)."
  - The hub `/runtime` has no `session_id`.
  - Forge has no stop endpoint for a software-profile claude, so lighthouse uses
    systemctl, podman and pkill.
  - Forge refuses a dirty workspace with 409 and has no force parameter except
    `DELETE ...?force=true` in the orphan case.
  - A non-bare clone makes every `DELETE` return 500.

  — [docs/workplace.md](../../../../../docs/workplace.md)
  - Upstream, deletion is a CAS with conflict codes. "Offer force-delete only for dirty worktrees." — [context/workspace-apis.md](https://github.com/kenn-io/forge/blob/main/context/workspace-apis.md)
- **External PRs are accepted.**
  - Merged PRs by non-core authors include AlexanderLanin #2270 (2026-12-07, CI pin), biggestbinary
    #1966 (MCP: spawn workspaces for Kata tasks) and #1965, and hughdbrown #1306 (Rust PTY parity).
  - Two Copilot-agent PRs were closed unmerged.
  - The repo setting `pull_request_creation_policy` is `all`.

  — [kenn-io/forge pulls](https://github.com/kenn-io/forge/pulls?q=is%3Apr), GitHub API repo metadata
- **Contradiction on opening PRs.** In #2127, contributor salmonumbrella wrote "on our fork since we
  can't open new PRs here" and asked a core member to open it. This contradicts the current `all`
  policy. It may reflect a past or temporary restriction — [#2127](https://github.com/kenn-io/forge/issues/2127)
- **No contribution scaffolding.** The GitHub community profile shows no CONTRIBUTING, code of
  conduct, issue template or PR template (health 37%) — GitHub community profile API
- **AGENTS.md working rules.**
  - "Make the smallest change … Ask before adding unrequested state, caches, caps, retries, guards,
    options, compatibility shims, or UI."
  - "One PR, one vertical slice."
  - "Never copy unexported logic from a sibling repo; expose a small helper upstream or defer."
  - "Done means shown."
  - Review findings are handled through roborev.
  - Provider-backed features must work across every provider within its declared capabilities.

  — [AGENTS.md](https://github.com/kenn-io/forge/blob/main/AGENTS.md)
- **CI.** CI runs on GitHub-hosted runners "including pull requests from forks". Container image
  publication is reserved to the private external pipeline — [context/pull-request-workflow.md](https://github.com/kenn-io/forge/blob/main/context/pull-request-workflow.md)
- **Issue responsiveness is mixed.** #911 got a reply from wesm. #1497 (Azure DevOps) and #2127 have
  had no core response yet. The user's own #1192 (2026-09-26, about the CI "latest outcome") has one
  comment. — [#911](https://github.com/kenn-io/forge/issues/911), [#1497](https://github.com/kenn-io/forge/issues/1497), [#1192](https://github.com/kenn-io/forge/issues/1192)

### Inferences
- **Spawning runs.** The handoff API (`runtime/agent-handoffs` plus custom `[[agents]]`) and the MCP
  `spawn_workspace_with_agent` already cover "create workspace, launch agent, deliver prompt". The
  `resume` semantics on MCP match lighthouse's "never a second spawn" rule. Missing for lighthouse:
  - a stop or kill endpoint per agent session;
  - a session identifier that the orchestrator sets (lighthouse's `--session-id`);
  - target or carrier version discovery.

  These gaps look like small, well-scoped upstream asks. Each fits "one PR, one vertical slice" if
  framed as provider-neutral workspace-runtime features.
- **Reading state.** `/snapshot` plus SSE `/events` give a push channel that lighthouse does not use
  yet. It polls and reads transcripts instead.
- **Forge cache.** For PR state, CI checks, merge-queue position, review decisions, roborev findings
  and Dependabot alerts, lighthouse could read Forge (HTTP `/pulls` and `/issues`, or MCP tools)
  instead of calling `gh`. That saves API budget and gives one cache across the fleet (synced once on
  the hub). The costs:
  - a hard dependency on a pre-1.0 API with no stability promise;
  - "last synced" staleness (Forge's own MCP instructions say to use `gh` after a push or for data Forge
    reports stale);
  - Forge's repo coverage depends on what is configured in its `[[repos]]`.
- **Contribution ease.** Technically feasible. External PRs do land, AGENTS.md gives clear rules, CI
  runs on forks, and the team merges about 11 PRs a day. The friction:
  - a large Go, Svelte and Rust codebase (380 API paths);
  - norms that are strongly agent- and roborev-driven;
  - provider-neutrality requirements;
  - a core team that sets direction with no public roadmap process;
  - one report of contributors being unable to open PRs.

  The most promising route is a small issue first, with a concrete API gap and a proposed shape,
  followed by a single-slice PR.
- **Version skew.** The local daemon runs v0.10.0 and lighthouse's fleet code was measured at v0.7.0,
  so lighthouse should re-measure on upgrade. Because breaking changes ship often, lighthouse's
  shared contract suite (`workplacetest`) is the right safety net.

### Gaps
- No explicit API stability or deprecation policy was found for `/api/v1`.
- The payload format of `/events` (SSE event types) and `/snapshot` was not inspected in this research.
- Whether Forge would accept orchestrator-oriented features (session-id passthrough, stop endpoints,
  carrier version negotiation) is untested. No issue or discussion on external orchestrators was found.
- The full MCP tool list (23–24 tools) is documented, but not every tool's parameters were captured
  here.
