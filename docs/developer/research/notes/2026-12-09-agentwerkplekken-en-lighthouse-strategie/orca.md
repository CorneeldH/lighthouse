# Orca (stablyai/orca): profile as of 9 December 2026, with integration options for lighthouse

Scope note: several GitHub repos are named "Orca". The one profiled here is **stablyai/orca** (orca.dev). It is the only "Orca" that is an agent IDE or orchestrator for parallel coding agents in git worktrees. It has 168,419 stars and 10,814 forks (`gh repo view`, 9 Dec 2026), and every other hit is a fork, a mirror or an add-on to it. The unrelated namesakes are:

- `echoVic/risso` ("Orca Agent", a DeepSeek terminal agent, 521 stars).
- `Danau5tin/Orca-Agent-RL` (an RL research repo).
- `orca-ae/orca-agent-engine` (a managed-agent runtime).

Third-party add-ons built on stablyai/orca include:

- `nvergez/orca-viz` (task DAG viewer).
- `ethansmadjaa/orca-dashboard` ("Live web dashboard for Orca coding agents").
- `felix-lj-ct/orca-agent-inbox`.
- `DueGin/orca-ensemble`.

Source for the namesakes and add-ons: [GitHub search](https://github.com/search?q=orca+agent&type=repositories). There is also a Homebrew caveat: bare `orca` is an unrelated Plotly cask, and on Linux the CLI is named `orca-ide` because GNOME's Orca screen reader owns `/usr/bin/orca` ([README](https://github.com/stablyai/orca/blob/main/README.md); [Remote servers doc](https://orca.dev/docs/remote-servers)).

Method: I cloned the repo shallow at HEAD on 2026-12-09 and read its README, its docs site sources (`docs/site/content/docs/*.mdx`, published at orca.dev/docs) and selected source files. I used `gh` for releases, issues and PR statistics, and fetched orca.dev, orca.dev/enterprise and YC/Dealroom-type pages. I posted nothing.

## What is Orca, how is it built, and how does it run agents?

### Takeaway
Orca is an MIT-licensed Electron + React/TypeScript "agent IDE". It runs as a desktop app (macOS, Windows, Linux) and as a headless runtime server (`orca serve` / `orcad`). That server can also serve a **browser web client** and pair with iOS/Android apps. Agents run either as raw CLI TUIs in PTY terminals (node-pty + xterm, "any CLI agent") or as "structured chat" over native protocols:

- Claude: the Agent SDK and stream-json.
- Codex: `app-server`.
- Many others: ACP.

A large `orca` CLI exposes nearly every action to scripts and agents.

### Cited Findings
- Product tagline in Dec 2026: "Bots inside your agent IDE. Open source. Bring your own everything: your Claude Code or Codex, your local or remote machines, your tools. Ask from Slack or your phone." Repo description: "Orca lets you run a fleet of bots with your own subscription (e.g. Claude Code, Grok, Agy, Codex). Available on desktop, mobile and remote runtime." — [README](https://github.com/stablyai/orca/blob/main/README.md); [repo metadata](https://github.com/stablyai/orca)
- Stack: Electron (`electron.vite.config.ts`), React + Vite renderer, `node-pty` ^1.1.0, the `@xterm/*` addons, `@anthropic-ai/claude-agent-sdk` 0.3.330, `ws`, `tweetnacl`. Primary language is TypeScript. The topics also mention `ghostty`, and there is a `src/main/ghostty` module. — [package.json](https://github.com/stablyai/orca/blob/main/package.json); [src/main](https://github.com/stablyai/orca/tree/main/src/main)
- The same renderer is also built as a **web client** (`vite.web.config.ts`: "Resolve assets relatively for reverse-proxy pairing prefixes such as /orca/web-index.html"). — [vite.web.config.ts](https://github.com/stablyai/orca/blob/main/vite.web.config.ts)
- The runtime's WebSocket RPC server serves the static web client at `/web-index.html`, plus `/assets/` and similar paths. The pairing credential travels in the URL fragment (`#pairing=…`) so it "stay[s] out of proxy logs and Referer headers". `orca serve` prints a `Web client URL:` line. — [static-web-client-handler.ts](https://github.com/stablyai/orca/blob/main/src/main/runtime/rpc/transports/websocket/static-web-client-handler.ts); [runtime-rpc-pairing-types.ts](https://github.com/stablyai/orca/blob/main/src/main/runtime/rpc/server/runtime-rpc-pairing-types.ts); [serve-readiness.ts](https://github.com/stablyai/orca/blob/main/src/main/server/serve-readiness.ts)
- Docs refer to a "paired web client" with limitations. It cannot end local desktop PTYs, and there is no Download because that "relies on Electron's save dialog". — [Terminal doc](https://orca.dev/docs/terminal); [SSH doc](https://orca.dev/docs/ssh)
- Remote runtime transport: WebSocket with an E2EE/sealed-frame layer (`src/shared/remote-runtime/e2ee`, `remote-runtime-sealed-frame.ts`) and per-client revocable tokens. The local CLI reaches the runtime over a `node:net` socket. — [src/shared/remote-runtime](https://github.com/stablyai/orca/tree/main/src/shared/remote-runtime); [Remote servers doc](https://orca.dev/docs/remote-servers)
- Two agent surfaces:
  - **Terminal (CLI)**: "if it runs in a terminal, it runs in Orca".
  - **Chat UI / structured chat**, which "communicates directly with the agent and keeps session state in Orca". It covers Claude, Codex, Grok, OpenCode, Pi, OMP, Antigravity, Copilot, Kimi, Cursor, Hermes, Kiro, Goose, Auggie, Gemini CLI, Droid, Kilo, MiMo, Qwen Code and DeepSeek Harness.

  Conversations can move between chat and terminal. Structured chat is not available for WSL or SSH sessions, which stay terminal-backed. — [Chat UI doc](https://orca.dev/docs/agents/native-chat)
- Source modules show the protocol per agent:
  - `src/main/acp/` (dialects, registry, transport, session): ACP.
  - `src/main/claude/` (`claude-stream-json-connection.ts`, `sdk-transport`).
  - `src/main/codex/app-server`.
  - `src/main/jsonl-rpc`.

  DeepSeek Harness runs via `dsh --profile acp`. — [src/main/acp](https://github.com/stablyai/orca/tree/main/src/main/acp); [src/main/claude](https://github.com/stablyai/orca/tree/main/src/main/claude); [Chat UI doc](https://orca.dev/docs/agents/native-chat)
- Agent status (working/waiting/done) comes from Orca-managed hooks installed into the agents. Hook endpoints are written to `{userData}/agent-hooks/endpoint.env` so long-lived PTYs survive an app restart. Orca also reads repo `.claude/` and `.codex/` configs and runs the existing hooks. — [Agent hooks & memory doc](https://orca.dev/docs/agents/hooks-memory)
- Other built-in pieces: Monaco editor, diff viewer with line annotations sent back to the agent, built-in Chromium browser with "Design mode", computer use, iOS/Android emulator control, dictation, usage/account tracking and hot-swap, session-history search across hosts, MCP server management per host, and a plugin catalog. — [README](https://github.com/stablyai/orca/blob/main/README.md); [MCP servers doc](https://orca.dev/docs/agents/mcp-servers)
- Version observed: latest desktop release **v1.4.301** (2026-12-09). Android app pre-release android-v0.0.76. — [Releases](https://github.com/stablyai/orca/releases)

### Inferences
- Orca's center of gravity is a desktop IDE, but the architecture separates a **runtime server** (owns projects, worktrees, PTYs, agent processes) from **clients** (desktop, web, mobile, CLI). That split is what makes it interesting as a "watch/steer UI" for an external dispatcher.
- The web client is a real artifact, but docs treat it as secondary to desktop/mobile and Remote Servers are labelled **Beta**. Expect rough edges.

### Gaps
- I found no public, versioned specification of the runtime RPC/WebSocket protocol. The contracts live in `src/shared/rpc-contract` and `src/shared/remote-runtime/protocol` as internal TypeScript, so treat it as unstable.
- I did not run the web client, so its feature parity with desktop (diff review, chat, terminals) is unverified beyond the doc limitations cited above.

## Which harnesses does it support?

### Takeaway
The README lists 35 named agents plus "any CLI agent":

- **Mainstream:** Claude Code, Codex, Grok, Cursor, GitHub Copilot, OpenCode, Amp, Antigravity, Gemini (via structured chat), Pi, Goose, Cline, Droid, Kilocode, Kimi, Kiro, Qwen Code, Rovo Dev, Devin and more.
- **Newer or regional:** Muse, DeepSeek Harness, ZCode, MiMo, Hermes.

Structured (non-terminal) chat covers about 20 of them.

### Cited Findings
- README "Supported Agents" list: Claude Code, Codex, Grok, Cursor, GitHub Copilot, Muse, DeepSeek Harness, ZCode, OpenCode, MiMo Code, Amp, OpenClaude, Antigravity, Pi, oh-my-pi, Hermes Agent, Devin, Goose, Auggie, Autohand Code, Charm (Crush), Cline, CodeBuddy, Codebuff, Freebuff, Command Code, Continue, Droid, Kilocode, Kimi, Kiro, Mistral Vibe, Qwen Code, Rovo Dev, "+ any CLI agent". — [README](https://github.com/stablyai/orca/blob/main/README.md)
- Gemini CLI is supported in structured chat (requires ≥0.68.0). Copilot needs CLI ≥1.0.88, Kimi ≥2.5.0, Qwen ≥0.16.0, Kiro ≥3.1.0 and Hermes ≥0.23.0. — [Chat UI doc](https://orca.dev/docs/agents/native-chat)
- A maintainer says Orca "sets up 40+ agents from Settings → Agents, and installs and updates its own copy of several agent CLIs (some from the official ACP Registry)". — [maintainer comment on #50068](https://github.com/stablyai/orca/issues/50068)
- Per-agent model/effort selection in orchestration covers Claude, Codex, Copilot, Cursor, Antigravity, Grok, Muse and Pi. Permission modes are Manual, Auto or Yolo for new Claude/Codex sessions. — [Orchestration doc](https://orca.dev/docs/cli/orchestration); [Chat UI doc](https://orca.dev/docs/agents/native-chat)
- Session History scans on-disk transcripts of about 22 CLIs, among them Claude, Codex, Gemini, Antigravity, Copilot, OpenCode, Grok, OpenClaw, Devin, Droid, Kimi and Kiro, and can resume them. — [Session history doc](https://orca.dev/docs/agents/session-history)

### Inferences
- Harness coverage is broader than lighthouse's (Claude Code, Codex, OpenCode). Harness breadth is not a constraint for integration.

### Gaps
- None material.

## Worktree management, multi-repo, remote/SSH/headless, multi-host

### Takeaway
Every Orca workspace is a real `git worktree`. Multi-repo "project groups" exist. Four run modes exist:

- **Local.**
- **SSH target**, where Orca auto-deploys a managed server.
- **Remote Orca Server** (desktop share or headless `orca serve`, with a Linux server-only tarball of about 60 MB and a systemd/launchd service install).
- **Per-workspace Cloud VM** recipes (BYO provider).

Multi-host orchestration ("federated workers") is supported. Externally created worktrees can be shown in Orca.

### Cited Findings
- Run modes and comparison table: Local / SSH target / Remote Orca Server / Cloud VM. "Orca does **not** sell managed VPS hosting." — [Ways to run](https://orca.dev/docs/ways-to-run)
- Remote Orca Server: the "server owns projects, worktrees, terminals, and agent processes; clients are the UI". "Laptop, web, mobile, and automation can share the same runtime." Status is **Beta**. — [Remote servers doc](https://orca.dev/docs/remote-servers); [Ways to run](https://orca.dev/docs/ways-to-run)
- `orca serve` flags:
  - `--bind`, `--pairing-address`, `--port 6768`, `--mobile-pairing`.
  - `--allow-public` and `--refuse-public`. Public addresses are refused by default.
  - `--supervise`, `serve service install` (LaunchAgent or systemd user unit), and `orca pair` to mint new pairings without a restart.
  - `pair devices` / `pair revoke`.
  - Per-terminal cgroup memory limits (`ORCA_TERMINAL_MEMORY_MAX`).
  - Linux server-only tarball (`orca-server-linux-$arch.tar.gz`, glibc ≥2.28).

  "Do not forward the Orca port directly to the public internet. Prefer Tailscale, WireGuard…". — [Remote servers doc](https://orca.dev/docs/remote-servers)
- `orca serve service` is "not available on Windows yet". — [Remote servers doc](https://orca.dev/docs/remote-servers)
- Externally created worktrees: "Worktrees you create yourself with `git worktree add` stay external until you show them in Orca … choose **Show**". Global defaults cover external-worktree sources: "Claude Code worktrees, GSD worktrees, other locations, and any custom absolute-path locations you add". When you `git worktree remove` from the CLI, Orca cleans up its state on the next refresh. — [Worktrees doc](https://orca.dev/docs/model/worktrees)
- Multi-repo: a parent folder with multiple repos can become a **project group** with a folder-level workspace. Child worktrees can nest under a parent workspace in the sidebar. — [Worktrees doc](https://orca.dev/docs/model/worktrees)
- Worktree setup hooks (e.g. `pnpm install`) live per repo. `orca.yaml` defines `scripts.setup` and `environmentRecipes`. — [Agent hooks doc](https://orca.dev/docs/agents/hooks-memory); [orca.yaml in repo](https://github.com/stablyai/orca/blob/main/orca.yaml); [Ways to run](https://orca.dev/docs/ways-to-run)
- Federated workers: `orca orchestration worker-start --on <machine> --worktree new-top-level --repo …`, with `orca host list --json` to pick paired servers. — [Orchestration doc](https://orca.dev/docs/cli/orchestration)

### Inferences
- A lighthouse host (Linux) could run `orca-ide serve` headless next to lighthouse's dispatcher. Humans would then open the printed web-client URL, or a desktop/mobile client, over Tailscale to watch and steer. This is the most direct path to "a web UI for humans".
- Lighthouse-created worktrees under `.claude/worktrees` would most likely be picked up by Orca's "Claude Code worktrees" external source, or by a custom absolute-path root, without any upstream change. That needs testing.

### Gaps
- I did not verify whether a worktree that is "shown" (adopted) behaves identically to an Orca-created one, for example with PR linking and setup hooks.
- Several open bugs affect headless serve:
  - segfault with a browser tab open: [#60980](https://github.com/stablyai/orca/issues/60980);
  - artifacts unavailable: [#33593](https://github.com/stablyai/orca/issues/33593);
  - Linear not connected on headless: [#55498](https://github.com/stablyai/orca/issues/55498);
  - no official container image yet: [#38800](https://github.com/stablyai/orca/issues/38800).

## Forge integration (GitHub, GitLab, Forgejo, …)

### Takeaway
GitHub support is the deepest:

- PR view with checks, reviews, reactions and auto-merge.
- Stacked PRs and merge queue.
- Issues with activity timeline.
- Actions logs inline, "Fix broken checks", and GitHub Projects as a Tasks board.

GitLab MRs/issues/pipelines share the same flow. Bitbucket Cloud, Azure DevOps and Gitea/Forgejo have PR creation/linking. Linear and Jira are task sources.

### Cited Findings
- "GitHub has the deepest Actions and issue support; GitLab merge requests and issues use the same worktree review flow." Bitbucket Cloud connects in-app. The "Open review page" link works for GitHub, GitLab, Bitbucket, Azure DevOps and Gitea. — [Hosted reviews doc](https://orca.dev/docs/review/github)
- **Fix broken checks** hands failed check names and links to an agent. The README also mentions sending "failing checks or PR review comments back to an agent to fix". — [Hosted reviews doc](https://orca.dev/docs/review/github); [README](https://github.com/stablyai/orca/blob/main/README.md)
- Worktrees can be created from a GitHub issue/PR or a Linear issue. CLI examples:
  - `orca worktree create --pr 123`
  - `--gitlab-issue 42 --gitlab-mr 77`
  - `orca worktree show --worktree issue:123`
  - `orca reference add <PR/Linear URL>`

  — [CLI reference](https://orca.dev/docs/cli/reference)
- Gitea/Forgejo: `src/main/gitea/` implements PR creation, reading and mapping. A setting names "Trusted Gitea/Forgejo server URL" (`ORCA_GITEA_API_BASE_URL`). — [gitea-settings.ts](https://github.com/stablyai/orca/blob/main/src/shared/source-control/gitea-settings.ts); [src/main/gitea](https://github.com/stablyai/orca/tree/main/src/main/gitea)
- Bots and automations can trigger "when a pull request opens, a check fails, or a webhook fires". Slack, GitHub, Linear and webhooks connect through Orca Cloud, which holds requests "for up to a day". — [README](https://github.com/stablyai/orca/blob/main/README.md); [Bots security doc](https://orca.dev/docs/bots/security)

### Inferences
- Orca overlaps lighthouse functionally on issue → worktree → PR → fix-red-checks. Its forge layer is UI-oriented and its GitHub bot triggers go via Orca Cloud. Lighthouse's dispatcher stays the source of truth, and Orca would serve as viewer and steering surface.

### Gaps
- Depth of Forgejo/Gitea issue support (as opposed to PRs) is unclear. I saw only PR modules.

## License, maintainers, activity, business model, openness to contributions

### Takeaway
Orca is MIT-licensed and built by Stably AI (YC, San Francisco). The repo was created 2026-03-17. It shows extreme velocity:

- Several desktop releases per day.
- About 10k merged PRs in the last 30 days, clearly agent-driven.
- About 470 contributor pages' worth of contributors.

Core product and self-hosting are free. Revenue appears to come from Orca Cloud (bot connectors, relay, push, managed deployment profiles) and sales-led "Enterprise" rollouts. I found no published pricing.

### Cited Findings
- License MIT. The repo was created 2026-03-17 and last pushed 2026-12-09. It has 168,419 stars, 10,814 forks, 207 watchers, 12,386 open issues and Discussions enabled. — [`gh repo view stablyai/orca`](https://github.com/stablyai/orca)
- Top contributors by commits: nwparker 9,575; brennanb2025 4,287; AmethystLiang 3,252; OrcaWin 3,085; Jinwoo-H 2,824; AmoabaKelvin 2,200. Bots (github-actions, orca-remote-automation, buf0-bot) also commit. The contributor list paginates to 472 entries. — [Contributors API](https://github.com/stablyai/orca/graphs/contributors)
- Cadence:
  - 356 desktop releases between v1.4.102-rc.0 (2026-06-26) and v1.4.301 (2026-12-09).
  - Often 2–4 releases per day in Dec 2026.
  - README: "we ship daily … The changelog is the real feature list."

  — [Releases](https://github.com/stablyai/orca/releases); [README](https://github.com/stablyai/orca/blob/main/README.md)
- Volume over the last 30 days (since 2026-11-09):
  - 10,115 merged PRs, 2,835 closed unmerged, 5,157 open PRs overall.
  - 7,399 new issues.
  - About 2,112 merged PRs by authors outside the six top committers and two bots.

  — [GitHub search API](https://github.com/stablyai/orca/pulls)
- Company: Stably AI. The site says "backed by Y Combinator and built in San Francisco", © 2026 Stably AI. — [orca.dev](https://orca.dev)
- YC lists the company as "stably-ai-orca". Third-party sources call Stably YC W22 with CEO and co-founder Jinjing Liang. — [YC company page](https://www.ycombinator.com/companies/stably-ai-orca)
- Funding figures conflict across aggregators: Caplight $500k, Everydev $7.7M, Dealroom $125k seed. — [Dealroom](https://app.dealroom.co/companies/stably_ai_orca); [Everydev](https://www.everydev.ai/developers/stablyai)
- Business model:
  - "Free and open source". No pricing page (orca.dev/pricing returns 404).
  - The Enterprise page is a "Get in touch" rollout offering: standardize approved agents and integrations, org defaults, self-host desktop or server "inside your own network", "SOC 2 Readiness" badge without a compliance claim.

  — [orca.dev](https://orca.dev); [orca.dev/enterprise](https://orca.dev/enterprise)
- Orca Cloud components:
  - Bot connectors (Slack, GitHub, Linear and webhooks route through Orca Cloud).
  - Managed-configuration profiles "for teams using Orca Cloud" (Jamf, Intune and so on).
  - Mobile relay and push gateway. The relay source is MIT in `cloud/`, and deployment lives in the private `stablyai/orca-cloud` repo.

  — [Bots security doc](https://orca.dev/docs/bots/security); [Managed configuration doc](https://orca.dev/docs/managed-configuration); [cloud/README.md](https://github.com/stablyai/orca/blob/main/cloud/README.md)
- Contributions:
  - The CONTRIBUTING guide asks for the PR template (ELI5, before/after) and requires a linked issue for outside contributors.
  - Tests are wanted "only for logic where a silent regression is costly".
  - Releases are maintainer-managed.
  - Rule: "Keep generic behavior provider-neutral across CLI agents, integrations, and git providers."

  — [CONTRIBUTING.md](https://github.com/stablyai/orca/blob/main/.github/CONTRIBUTING.md)
- Telemetry: anonymous usage data with opt-out documented. — [README](https://github.com/stablyai/orca/blob/main/README.md); [Telemetry doc](https://orca.dev/docs/telemetry)
- Migration guide from Conductor exists, signalling direct competition with Conductor. — [docs/site/content/docs/migrate-from-conductor.mdx](https://github.com/stablyai/orca/blob/main/docs/site/content/docs/migrate-from-conductor.mdx)

### Inferences
- The PR and issue volume (about 340 merged PRs per day) implies Orca is largely built by its own agents and bots. Upstream PRs are plausibly accepted fast, but they also land in a flood. Small, well-scoped, provider-neutral PRs with a linked issue fit their rules.
- With 168k stars in about 9 months and a heavy bot pipeline, the star count is a weak signal of real usage. I found no independent usage numbers.

### Gaps
- No primary-source funding data, team size or revenue.
- I found no HN launch thread. Search returned only mirrors and forks.
- Pricing for Orca Cloud or bots is not published.

## Public roadmap and recent direction (late 2026)

### Takeaway
No formal public roadmap exists. Users asked for one in [#48140](https://github.com/stablyai/orca/issues/48140) (Nov 2026, open, no maintainer reply seen). The de-facto roadmap is the "Coming soon" block in every release note plus the shipping log.

The direction in Nov–Dec 2026 is "Bots": always-on agents triggered from Slack, Linear, GitHub and webhooks, with SOUL.md and MEMORY.md and schedules. Alongside that come remote/headless runtime, mobile, orchestration (coordinator plus workers) and performance.

### Cited Findings
- v1.4.301 (2026-12-09) "Coming soon":
  - "More performance improvements across large workspaces"
  - "Improved git & PR review workflow"
  - "Bot Discord & Lark / Feishu connector (on top of Slack connector)"
  - "Faster typing for remote server on slow internet connection"

  — [v1.4.301 release](https://github.com/stablyai/orca/releases/tag/v1.4.301)
- The README now leads with "Orca Bots: Ask a bot in Slack, Linear, or GitHub to fix a bug, and come back to a tested pull request", plus Bot Schedules & Triggers and Bot Memory in Markdown. — [README](https://github.com/stablyai/orca/blob/main/README.md)
- Orchestration is "Experimental". "The experimental Orchestration panel and its switch are temporarily unavailable". The legacy `orchestration run`, `coordinator-start` and similar commands are retired in favour of Run + Task + `worker-start`. — [Orchestration doc](https://orca.dev/docs/cli/orchestration)
- A request for a "universal agent control plane: 20 gaps against T3 Code" was closed as not planned. The maintainer (AmethystLiang) replied that most items "already exist in Orca in some form". — [#50068](https://github.com/stablyai/orca/issues/50068)
- Open user requests that point toward external-orchestrator use (Nov–Dec 2026) — [#60865](https://github.com/stablyai/orca/issues/60865); [#37407](https://github.com/stablyai/orca/issues/37407); [#37016](https://github.com/stablyai/orca/issues/37016); [#9951](https://github.com/stablyai/orca/issues/9951):
  - "Project Roadmap with ticket execution, review and scheduled runs" ([#60865](https://github.com/stablyai/orca/issues/60865)).
  - "Support super-agent workflows — a stable surface for an external supervisor to observe, steer, and close the loop" ([#37407](https://github.com/stablyai/orca/issues/37407)).
  - `orca events subscribe` ([#37016](https://github.com/stablyai/orca/issues/37016)).
  - Headless dispatch `--headless` ([#9951](https://github.com/stablyai/orca/issues/9951), open since July 2026).

### Inferences
- Stably is moving up-stack toward its own dispatcher ("bots" plus triggers plus orchestration). That overlaps lighthouse's role, which makes a dedicated "external dispatcher" API less likely to be a vendor priority. Community demand for it is visible, though.

### Gaps
- No dated or committed plans beyond the "Coming soon" bullets.
- Discussions were not reviewed in depth.

## Extension points and integration with an external dispatcher (lighthouse)

### Takeaway
Orca has rich extension surfaces:

- **CLI:** worktrees, agents, terminals, orchestration, automations, references, `--json`, multi-host `--environment`.
- **Plugins:** a host API with `workspace.create`, `agent.launch` and `agent.status.changed` events.
- **MCP server management.**
- **Deep links:** `orca://`.
- **Adoption of external git worktrees.**
- **Web client** for remote viewing.

It lacks four things:

- a stable, documented public API or event stream;
- cheap CLI calls (each call boots Electron);
- attaching to agent processes it did not launch (status hooks no-op outside Orca panes);
- process-based headless dispatch.

### Cited Findings
- CLI (all with `--json`), from the [CLI reference](https://orca.dev/docs/cli/reference):
  - **Selectors:** `id:`, `path:`, `branch:`, `issue:`, `active`.
  - **Runtime:** `orca status|open|serve`.
  - **Repos:** `orca repo add --path`.
  - **Worktrees:** `orca worktree create --name … --agent codex --prompt "…" --setup run|skip|inherit`. Also `worktree ps|show|set --comment … --workspace-status in-review --unread` and `worktree rm`.
  - **Agents:** `orca agent launch --agent claude --worktree path:/… --prompt`, and `orca agent list|show|read|send|wait <orca_session_id>`.
  - **Terminals:** `orca terminal create|read|send|wait --for tui-idle`.
  - **Search:** `orca search`.
  - **Automations:** `orca automations create|run`.
  - **Hosts:** `orca environment add --pairing-code "orca://pair?code=..."`.
  - **Status hooks:** `orca agent hooks on|off`.
- Worktree checkpoints: agents (or scripts) set a comment and status on the worktree that is visible in the UI. — [CLI reference](https://orca.dev/docs/cli/reference) ("Use worktree comments for progress checkpoints")
- The orchestration model has Run, Task (pending/ready/dispatched/completed/failed/blocked), Dispatch, Message and Decision gate, plus `worker-start/show/read/stop/release`, `approve`/`deny` of worker permission prompts, and nested worker depth (default 4). — [Orchestration doc](https://orca.dev/docs/cli/orchestration)
- Plugin host API: `workspace.list` (all hosts), `workspace.create`, `agent.launch`, `agent.resume`, `agents.list`, `terminal.create/read/sendText`, `automation.create`, `events.subscribe`. The `agent.status.changed` payload has `state: working|blocked|waiting|done`, `outcome`, `sessionId` and `workspaceId`. Capabilities are explicit (`agent:launch`, `terminal:send` requires a `trusted-worker` profile). Plugins can also contribute MCP servers by `url` or `command`. — [plugin-host-api.md](https://github.com/stablyai/orca/blob/main/docs/reference/plugin-host-api.md); [plugin-manifest.md](https://github.com/stablyai/orca/blob/main/docs/reference/plugin-manifest.md)
- Deep links: Orca registers the `orca` protocol (`setAsDefaultProtocolClient('orca')`). Seen schemes are `orca://pair?code=…`, `orca://bot/<id>?conversation=…` and `orca://session/...`. — [src/main](https://github.com/stablyai/orca/tree/main/src/main); [CLI reference](https://orca.dev/docs/cli/reference)
- Status hooks are scoped to Orca panes. The installed hook scripts return early when `ORCA_PANE_KEY` is unset (`[ -n "${ORCA_PANE_KEY:-}" ] || return 0`), and metadata carries `ORCA_PANE_KEY`, `ORCA_TAB_ID`, `ORCA_AGENT_LAUNCH_TOKEN` and `ORCA_WORKTREE_ID`. — [hook-stdin-contract.ts](https://github.com/stablyai/orca/blob/main/src/main/agent-hooks/installation/scripts/hook-stdin-contract.ts); [hook-post-command.ts](https://github.com/stablyai/orca/blob/main/src/main/agent-hooks/installation/scripts/hook-post-command.ts)
- Transcripts of agents started outside Orca show up read-only in Session History and can be resumed into an Orca terminal ("same cwd, same session ID"). Resume runs only from local workspaces. — [Session history doc](https://orca.dev/docs/agents/session-history)
- Known gaps, from user issues:
  - No push channel for the CLI. External monitors poll `orca worktree ps --json`, while plugins can subscribe. Proposal: NDJSON `orca events subscribe` with an `events_lost` signal ([#37016](https://github.com/stablyai/orca/issues/37016)).
  - Each CLI call spawns a full Electron process (about 1.7 CPU-s per call); request for a lightweight or batched path ([#60389](https://github.com/stablyai/orca/issues/60389), filed 2026-12-08). The same thread asks for internal events (`worker_done`, agent idle) as automation triggers.
  - Headless process dispatch instead of pasting prompts into TUIs ([#9951](https://github.com/stablyai/orca/issues/9951)).
  - Explicit coordinator identity for headless callers ([#57870](https://github.com/stablyai/orca/issues/57870)).
  - External writes into a bot chat ([#46357](https://github.com/stablyai/orca/issues/46357)).
- A community PR "feat(cli): read and message agent chats with orca chat list/read/send" ([PR #33115](https://github.com/stablyai/orca/pull/33115)) was **closed unmerged**. Similar read/send now exists as `orca agent read/send/wait` ([CLI reference](https://orca.dev/docs/cli/reference)).
- Third-party projects already build external views on Orca, e.g. `ethansmadjaa/orca-dashboard` ("Live web dashboard for Orca coding agents: worktrees, issues, PRs, agent states and terminals") and `nvergez/orca-viz`. — [GitHub search](https://github.com/search?q=orca+agent&type=repositories)

### Inferences (integration options for lighthouse, roughly from least to most coupling)
1. **Viewer only, no upstream change.** Run `orca-ide serve` on the lighthouse host and register repos (`orca repo add --path`). Configure the lighthouse worktree root as an external-worktree source so dispatched worktrees appear; humans watch through the web-client URL or desktop/mobile over Tailscale. Limitation: agents lighthouse starts itself (e.g. `claude -p` in a controller run) get **no live status** in Orca, because hooks no-op without `ORCA_PANE_KEY`. Humans see files, diffs and git state, plus transcripts via Session History, but cannot steer the live process.
2. **Orca as the executor, lighthouse as dispatcher.** Lighthouse creates the worktree and launches the agent through Orca. Use `orca worktree create --repo id:… --name issue-<nr>-<slug> --agent claude --prompt "…" --json`, or `orca agent launch --worktree path:<lighthouse worktree>`. Then use `orca agent wait/read/send` and `orca worktree set --comment/--workspace-status` for progress. Humans get live terminals or chat, permission prompts and diff review in Orca, and lighthouse keeps issue selection, gates and PR policy. Costs: polling, about 1.7 CPU-s per CLI call ([#60389](https://github.com/stablyai/orca/issues/60389)), coupling to an unstable CLI surface that ships multiple times a day, and Orca-managed permission modes and hooks interacting with lighthouse's own Claude Code hooks (Orca reads and runs repo `.claude/` hooks).
3. **An Orca plugin as the bridge.** A `trusted-worker` plugin with `agent:read`, `workspace:read`, `agent:launch` and `workspace:write` could subscribe to `agent.status.changed` and forward events to lighthouse, for example through a plugin-contributed MCP server or `plugin.request`. It could also call `workspace.create` and `agent.launch` on lighthouse's request. This avoids per-call Electron spawns and needs no upstream change, but ties lighthouse to the plugin API version (`engines.orca`).
4. **Small upstream changes that would make this clean**, each matching an existing open issue:
   - (a) `orca events subscribe --json` NDJSON stream with sequence and loss signal ([#37016](https://github.com/stablyai/orca/issues/37016)).
   - (b) A daemon-backed lightweight CLI or batched query path ([#60389](https://github.com/stablyai/orca/issues/60389)).
   - (c) Process or structured-protocol headless dispatch with dispatch identity ([#9951](https://github.com/stablyai/orca/issues/9951), [#57870](https://github.com/stablyai/orca/issues/57870)).
   - (d) An "attach/adopt" path that lets an externally launched agent report status into an adopted worktree. Possible forms: a documented env contract or `orca agent register --worktree path:… --session-id …` so hooks run when `ORCA_PANE_KEY` is absent, or an `orca://open?worktree=path:…` deep link so lighthouse can link humans straight to a run.
   - (e) A documented, versioned web-client deep link (`/web-index.html#pairing=…` plus a workspace selector) for linking from lighthouse issue comments.
- Strategic caveat: Orca's own Bots, automations and orchestration cover issue → worktree → PR → fix-checks. Over time Orca competes with lighthouse's dispatcher role, not only complements it. Coupling to its internals (RPC contract, hook env vars) is fragile given the daily releases.

### Gaps
- Not verified hands-on:
  - whether `orca agent launch --worktree path:` works on a "shown" external worktree;
  - whether `orca serve` web client exposes terminals, chat and diff review at parity with desktop;
  - whether plugin workers may open outbound network connections (the manifest shows capabilities, but I found no explicit network capability).
- `orca://` deep-link routes for opening a specific workspace or session were not confirmed. I saw only pair, bot and session handles.
- No published stability or deprecation policy for CLI flags or the plugin host API beyond `engines.orca` version gating.
