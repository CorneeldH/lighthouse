# Alternatives at the orchestration level: issue-to-merged-PR agent orchestrators (state December 2026)

Scope: tools that turn a backlog into dispatched agent runs with gates, review, PR lifecycle and planning. Agent workplaces (single-developer terminals and diff viewers) are out of scope, except where they grew a board or dispatcher.

Method note: repo metadata (license, stars, last push, latest release) was read with `gh api` on 2026-12-09. Stars and dates are a snapshot of that day. README claims are the projects' own claims; they were not tested.

## 1. What does each tool do at the planning, dispatch, gate and review level? Headless or web UI?

### Takeaway
"Issue to dispatched agent run in a worktree, with CI failures and review comments routed back to the agent" is now built by at least ten open-source projects and by both big forges. They differ in four ways: where the plan lives, whether gates are a written workflow or a prompt, whether review comes from a second model, and whether they enforce anything inside the harness. Almost none enforce anything inside the harness.

### Cited Findings

**Closed reference points (forge vendors)**
- GitHub Agent HQ (Universe, Oct 2025) offers "Mission Control", one place to assign, steer and track agents across GitHub.com, VS Code, mobile and CLI. It also gives admins policies and audit logs for agent access. — [GitHub blog: Introducing Agent HQ](https://github.blog/news-insights/company-news/welcome-home-agents/); [TechTarget](https://www.techtarget.com/searchsoftwarequality/news/366633584/GitHub-Agent-HQ-opens-platform-to-third-party-coding-agents)
- Since 4 Feb 2026, Claude and Codex run as third-party agents in Agent HQ (public preview, Copilot Pro+ and Enterprise). Sessions start from GitHub.com, mobile or VS Code, and `@Claude` and `@Codex` work in PR comments. Each session costs one premium request. — [GitHub blog: Pick your agent](https://github.blog/news-insights/company-news/pick-your-agent-use-claude-and-codex-on-agent-hq/)
- GitHub Universe 2026 (28 Oct 2026) announced the following. — [GitHub blog: Universe 2026](https://blog.github.com/news-insights/company-news/github-universe-2026-evolving-every-layer-of-the-stack/)
  - The **Copilot app**, an agent-first surface for "agentic software delivery" that also covers specs, design discussions and telemetry analysis.
  - **Copilot projects**, which run agent work across several repos in managed parallel sessions.
  - **Copilot automations**, which run on an event, a schedule or by hand for triage and review, and can propose improvements to themselves.
  - **Copilot Fusion**, multi-model routing that is GA per secondary sources.
  - **Code review Max**, a deeper review tier.
  - **AI-credit billing** for Enterprise.
- The GitHub page does not state an availability status for most Universe 2026 items. Secondary sources disagree on preview versus GA. — [inoryva blog](https://inoryva.blogspot.com/2026/11/github-universe-2026-copilot-overhaul.html) vs [GitHub blog](https://blog.github.com/news-insights/company-news/github-universe-2026-evolving-every-layer-of-the-stack/)
- GitHub Agentic Workflows (`gh-aw`, MIT, v1.4.8 on 2026-12-05) writes repo automations in Markdown with YAML frontmatter and compiles them to a GitHub Actions `.lock.yml`. Engines are Copilot, Claude Code, Codex, Gemini and Pi. Agent jobs are read-only and sandboxed by default. Writes go through validated `safe-outputs` jobs with scoped permissions. Versions >= 0.83.3 and < 0.85.4 were retired after a security advisory. — [github/gh-aw README](https://github.com/github/gh-aw)
- GitLab Duo Agent Platform went GA on 15 Jan 2026. — [GitLab blog: GA](https://about.gitlab.com/blog/gitlab-duo-agent-platform-is-generally-available/)
- The GitLab **Developer Flow** (formerly "Issue to MR") analyses an issue, makes a plan, writes the change and opens a draft MR linked to the issue. Triggers: the "Generate MR" button, assigning the Duo Developer service account, or an @mention (added May 2026). Sessions show under Automate > Sessions. — [GitLab docs: Developer Flow](https://docs.gitlab.com/user/duo_agent_platform/flows/foundational_flows/developer/); [GitLab blog May 2026](https://about.gitlab.com/blog/transform-mrs-to-automated-workflow/)
- GitLab blog of 18 Nov 2026 lists the following. — [GitLab blog: recommended config for agentic engineering](https://about.gitlab.com/blog/recommended-config-for-agentic-engineering/)
  - Built-in flows: Developer, Code Review, and Fix CI/CD Pipeline. Ultimate adds SAST and secret false-positive detection and Resolve SAST Vulnerability.
  - Flows run as CI jobs on a runner.
  - Automations start flows on events such as a failed pipeline, or on a schedule.
  - Flows read the project's `AGENTS.md`.
  - The GitLab MCP server lets local harnesses list issues, start Duo sessions and read review threads and pipelines. Named harnesses: Claude Code, Codex, Cursor, OpenCode and Duo CLI.
  - Existing MR approval policies and pipeline execution policies apply to agent MRs.
  - The Code Review flow can approve or request changes (beta).
- Jira (Atlassian) lets teams assign work items to Claude Code, Cursor or GitHub Copilot. Codex is "coming soon". — [Atlassian: agentic engineering in Jira](https://www.atlassian.com/software/jira/guides/agentic-engineering/overview)
- Plane shipped native "Plane Agents" (changelog 30 Sep 2026). You give an agent a job and a trigger or schedule. You assign it to a work item or @mention it, the agent executes and the team reviews. Plane AI is not available on Free workspaces. — [Plane changelog 2026-09-30](https://plane.so/changelog/2026-09-30-plane-agents-propel-new-ai-models); [Plane blog: agents live](https://plane.so/blog/agents-are-now-live-in-plane)
- Factory Droids are described as starting from issue assignment and creating PRs with traceability. The source is a vendor-adjacent comparison, not verified. — [ultrametric.ai](https://ultrametric.ai/arena/software-factory/battle/factory-vs-devin)

**OpenAI Symphony (spec plus reference implementation)**
- Released 27 Apr 2026. Apache-2.0, 28.4k stars, last push 2026-09-15. The README calls it a "low-key engineering preview for testing in trusted environments". — [openai/symphony](https://github.com/openai/symphony); [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony/)
- Symphony is primarily a `SPEC.md`. The reference implementation is in Elixir, and OpenAI suggests you have an agent build your own from the spec. — [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony/)
- The spec covers:
  - polling the tracker with bounded concurrency;
  - per-issue persistent workspaces with lifecycle hooks (`after_create`, `before_run`, `after_run`, `before_remove`);
  - blocker handling;
  - retries with backoff, stall detection and reconciliation;
  - token and rate-limit accounting;
  - a repo-owned `WORKFLOW.md` that holds prompt and runtime settings.
  — [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony/)
- The spec does not cover proof of work, CI, PR review or landing; those live in the workflow prompt. Linear is the only tracker (`tracker.kind: linear`). Codex `app-server` is the default runner protocol. Human review is an optional workflow handoff state. — [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony/)
- OpenAI claims a 500% increase in completed PRs in some teams (vendor claim). — [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony/)

**Open-source dispatchers and "software factories"**
- **Orchestrator.inc** (formerly Agent Orchestrator / "AO"; repo `OrchestratorInc/agent-orchestrator`) — [orchestrator.inc](https://orchestrator.inc/?redirected_from=aoagents.dev); [repo](https://github.com/OrchestratorInc/agent-orchestrator)
  - Apache-2.0, 15.7k stars, v0.15.10 on 2026-12-06. The site names "Untrivial, Inc." as the organization.
  - Desktop app (macOS, Windows, Linux) plus mobile apps. It plans the work and starts one worker per piece, each in its own worktree.
  - A board sorts work into lanes: Working, Needs you, In review, Ready to merge.
  - Failed checks, review comments and merge conflicts go back to the worker that owns the branch. An optional reviewer agent reads each PR before a human does. Auto-merge is optional.
  - Supports 38 agents. Worker, orchestrator and reviewer agent are chosen per project.
  - Paid cloud tiers: $20 and $40 per month.
  - Forge: only GitHub is referenced.
- **Multica** (`multica-ai/multica`) — [README](https://github.com/multica-ai/multica)
  - 59.8k stars, v0.14.3 on 2026-12-09.
  - A team board where agents are assignees. An agent picks up an issue, works on a runtime you control, comments as it goes and hands back for review.
  - Usage analytics per agent and per issue; "review gates" (work lands in review, not in main).
  - Self-host with Docker Compose or Helm.
  - Git hosts: GitHub, GitLab, Gitea and Forgejo, self-hosted included.
  - Agent CLIs: Antigravity, Claude Code, Codex, Cursor, Copilot, OpenCode "and more".
  - License: "Multica License", Apache-2.0 plus extra conditions. A hosted service for third parties needs a commercial license, even when it is free. `server/ee/` and `packages/ee/` fall under separate licenses. This makes it **source-available, not OSI open source**. — [Multica LICENSE](https://github.com/multica-ai/multica/blob/main/LICENSE)
- **SuperPlane** (`superplanehq/superplane`) — [README](https://github.com/superplanehq/superplane)
  - Apache-2.0 core plus an `/ee` enterprise license. 10.4k stars, v1.1.1 on 2026-12-08.
  - A YAML workflow engine for "software factories".
  - The default GitHub workflow picks up issues, refines the plan with a readiness assessment, and sends failed checks and review comments back to the agent. A shared board tracks the tasks.
  - An agent review assesses "merge confidence" before the human review.
  - Self-host on Docker Compose or Kubernetes.
  - The README mentions only GitHub.
- **Archon** (`coleam00/Archon`) — [README](https://github.com/coleam00/Archon)
  - MIT, 24.1k stars, v0.18.0 on 2026-12-02.
  - YAML workflow graphs that mix agent nodes, `until_bash` test loops, human approval `wait` nodes and PR steps.
  - Bundled `archon-ship`: takes a ready issue, writes a brief, then plans, implements, reviews "through specialist lenses", fixes findings and waits for CI.
  - `archon-merge-queue` merges ready PRs through a gate. The gate checks the review verdict and CI at the head commit, and that the base branch is not red. A conflicting PR goes back to the build queue.
  - Event log, transcript and cost per run in your own DB (SQLite or Postgres). Worktree per run.
  - Runs Claude Code, Codex and Pi through their own CLIs and SDKs.
  - The README mentions only GitHub.
- **Gas Town** (`gastownhall/gastown`, Steve Yegge) — [README](https://github.com/gastownhall/gastown)
  - MIT, 19.0k stars, v1.2.1 on 2026-06-06, last push 2026-11-14.
  - A "Mayor" Claude Code coordinator over "rigs" (repos). Workers ("polecats") persist in worktrees.
  - Work is tracked in **Beads** (`gastownhall/beads`, MIT, 29.5k stars), a git-backed issue ledger, not a forge tracker.
  - The "Refinery" is a Bors-style bisecting merge queue with verification gates. It also has severity-routed escalation and a capacity governor against rate limits.
  - Docker Compose sandbox option.
- **Cyrus** (`cyrusagents/cyrus`) — [README](https://github.com/cyrusagents/cyrus)
  - Apache-2.0, 931 stars, v0.2.86 on 2026-11-25.
  - Monitors issues assigned to it in Linear, GitHub, GitLab or Slack. Plane work items are also supported.
  - One worktree per issue. Runs Claude Code, Codex, Cursor, Gemini or OpenCode.
  - Streams activity back to Linear or GitHub, with approvals.
  - Fully self-hosted community mode, or paid plans with the cyrus cloud as the networking layer.
- **Open SWE** (`langchain-ai/open-swe`) — [README](https://github.com/langchain-ai/open-swe)
  - MIT, 11.3k stars.
  - An asynchronous agent started from a dashboard, from GitHub issues and PR conversations, from Slack, or from Linear.
  - Reviews PRs, learns review preferences, monitors CI. Human review runs in Slack.
  - Integrations go through LangSmith Managed Tools (coupled to LangChain's stack).
- **OpenHands** (`OpenHands/OpenHands`) — [README](https://github.com/OpenHands/OpenHands); [commit history](https://github.com/OpenHands/OpenHands/commits/main/openhands/resolver)
  - MIT, 95.2k stars, v1.51.0 on 2026-12-08.
  - Now positioned as "the self-hosted developer control center for coding agents and automations" ("Agent Canvas").
  - Runs OpenHands, Claude Code, Codex, Gemini, Pi, OpenCode "or any ACP-compatible agent" on local, Docker, VM or cloud backends.
  - Automations run on a schedule or a webhook, with Slack, GitHub and Linear integrations.
  - The **V0 resolver was removed on 2026-04-23** (PR #14062); the old standalone `All-Hands-AI/openhands-resolver` repo was archived in 2024.
  - OpenHands Cloud docs still describe labelling a GitLab issue `openhands` or starting a comment with `@openhands`. — [OpenHands docs: GitLab](https://docs.openhands.dev/openhands/usage/cloud/gitlab-installation)
- **Vibe Kanban** (`BloopAI/vibe-kanban`) — [Bloop shutdown post](https://vibekanban.com/blog/shutdown); [repo](https://github.com/BloopAI/vibe-kanban)
  - Apache-2.0, 29.0k stars, v0.1.48 on 2026-12-05.
  - Bloop (the company) shut down on 10 Apr 2026, and the hosted cloud ended. The project lives on as "open source and community maintained" with a local architecture. Remote issues, projects and orgs were removed after 30 days.
  - Function: plan and review parallel agents in worktrees, review diffs inline, create PRs and merge.
  - A self-hosting guide for the cloud edition exists.
- **ccswarm** (`nwiizo/ccswarm`) — [README](https://github.com/nwiizo/ccswarm)
  - MIT, 157 stars.
  - YAML flows: plan, then "Sangha" quorum review, implement, review, fix.
  - Per-stage and per-agent cost breakdown. Remote A2A mentioned.
  - The README admits "gate results are not yet bound to the reviewed" commit.
- **claude-flow**, renamed **ruflo** (`ruvnet/ruflo`) — [repo](https://github.com/ruvnet/ruflo)
  - MIT, 83.6k stars.
  - A swarm/"multi-player" agent harness with memory and federation. Not issue-to-PR-centric.
- Long tail: awesome-agent-orchestrators lists dozens more issue-driven runners. Examples: pappardelle (Linear, Jira or beads issue to worktree, PR and Claude Code session); Orbi (labelled GitHub issues, a separate session reviews, then merge and release); no_human (ticket to reviewed PR, a second model reviews each diff); MindFlock and Aixle Flow (Jira, Linear and GitHub polling with CI and approval gates); Maister (approvals and evidence checks before PR creation); foremerge (acceptance depends on a verification run). — [andyrewlee/awesome-agent-orchestrators](https://github.com/andyrewlee/awesome-agent-orchestrators)

**CI-embedded agents (forge Actions)**
- `anthropics/claude-code-action` (MIT) answers, reviews or implements from `@claude` mentions, issue assignments or explicit prompts. It runs on your own GitHub runner with Anthropic API, Bedrock, Vertex or Microsoft Foundry. — [README](https://github.com/anthropics/claude-code-action)
- `openai/codex-action` (Apache-2.0) and `run-gemini-cli` do the same for their models. — [awesome-agent-orchestrators](https://github.com/andyrewlee/awesome-agent-orchestrators)
- Forgejo and Gitea: only community projects exist. Examples: a Gitea Actions agent triggered by an @mention that opens a PR; a sandboxed OpenCode bot for Forgejo with a permission-gated autonomous lane; Forgejo MCP servers; a Pi Forgejo toolkit with CI watches and guarded merges; Fedora Forge's LLM review on Forgejo Actions (Jan 2026). — [opencode-forgejo-bot](https://git.pleroma.social/opencode-fix-bot/opencode-forgejo-bot); [Fedora Forge post](https://happyassassin.net/posts/2026/01/19/ci-and-llm-review-on-fedora-forge-with-forgejo-actions); [forgejo-mcp](https://codeberg.org/ignasgil/forgejo-mcp)

**Planning side (specs, plans, tasks)**
- **GitHub Spec Kit** (`github/spec-kit`) — [Spec Kit history](https://github.github.com/spec-kit/history.html); [Microsoft dev blog Oct 2026](https://developer.microsoft.com/blog/from-spec-first-to-enterprise-ready-extending-github-spec-kit/); [Spec Kit site](https://github.github.com/spec-kit/)
  - MIT, 154.7k stars, v1.4.9 on 2026-12-08. Version 1.0.0 came on 21 Aug 2026.
  - Four extension layers: presets, extensions, bundles, workflows.
  - About 30 agent integrations and 105 extensions. A Sept 2026 guide claims 50+ agents.
- **BMAD Method** (`bmad-code-org/BMAD-METHOD`) — [README](https://github.com/bmad-code-org/BMAD-METHOD)
  - MIT, 56.4k stars, **v7.2.1 on 2026-12-07**.
  - A "Chief of Staff" `bmad` agent plus specialist persona agents (analyst, PM, architect, Test Architect "release-gate decisions").
  - Built on the open **Agent Skills** format; headless mode for scripts and CI.
  - **BMad Loop** is a separate deterministic loop orchestrator and TUI for unattended epic builds, reviews, verification and commits.
- **Superpowers** (`obra/superpowers`) — [README](https://github.com/obra/superpowers)
  - MIT, 335k stars, v7.0.2 on 2026-11-03.
  - A skills methodology: brainstorming, then worktrees, then writing a plan, then subagent-driven development with review.
  - A bootstrap through a `SessionStart` hook on Claude Code, Codex, Pi, Antigravity and more.
  - No dispatcher, board or forge integration.
- **Task Master** (`eyaltoledano/claude-task-master`) — [LICENSE](https://github.com/eyaltoledano/claude-task-master/blob/main/LICENSE); [README](https://github.com/eyaltoledano/claude-task-master)
  - **MIT plus Commons Clause**, so not OSI open source.
  - 28.6k stars. The last release is task-master-ai@0.43.1 on 2026-03-31; pushes continue to 2026-12-02.
  - An MCP server for PRD-to-task decomposition in Cursor, Windsurf, Claude Code and VS Code. Docs now sit under tryhamster.com.
- **Backlog.md** (`MrLesk/Backlog.md`) — [README](https://github.com/MrLesk/Backlog.md)
  - MIT, 7.7k stars, v1.57.4 on 2026-11-22.
  - Tasks are Markdown files in the repo, with acceptance criteria, milestones and dependencies.
  - "Three review checkpoints": spec, then plan, then code (one task is one context window is one PR).
  - `backlog browser` web UI with board; MCP server.
  - Local-first, "no telemetry".
- **Kiro** (AWS, closed) is a spec-driven IDE and CLI. Its December 2026 GitHub issue tracker shows user complaints about throttling and permission prompts. These are user reports. — [kirodotdev/Kiro issues](https://github.com/kirodotdev/Kiro/issues)

**Review layer**
- **roborev** (`kenn-io/roborev`, formerly `wesm/roborev`) — [README](https://github.com/kenn-io/roborev)
  - MIT, 1.8k stars, v0.78.0 on 2026-12-08.
  - A post-commit git hook reviews every commit in the background, with any agent as reviewer.
  - `/roborev-refine` re-reviews and fixes the branch until every review passes.
  - TUI, browser UI, MCP, and agent hook setup for Codex.
  - `GITLAB_TOKEN` is supported for CI commands.
- **PR-Agent** (`The-PR-Agent/pr-agent`, MIT, 17.0k stars) is now community-run and "not the Qodo free tier". — [repo](https://github.com/The-PR-Agent/pr-agent)

**Older single-issue solvers (2024-era category)**
- SWE-agent (MIT, 21.0k stars) "takes a GitHub issue and tries to automatically fix it". It is still active, but research-oriented. mini-swe-agent (10.4k stars) is its 100-line successor. — [SWE-agent](https://github.com/SWE-agent/SWE-agent); [mini-swe-agent](https://github.com/SWE-agent/mini-swe-agent)
- Sweep pivoted to "AI coding assistant for JetBrains". The last push to its OSS repo was 2025-09-18, so it is effectively out of this category. — [sweepai/sweep](https://github.com/sweepai/sweep)
- Plandex: the last push was 2025-10-03. — [plandex-ai/plandex](https://github.com/plandex-ai/plandex)

### Inferences
- The tools fall into three architectures.
  - **Forge-native agents**: Copilot app and automations, `gh-aw`, GitLab Duo flows, Jira, Plane. Gates are forge policies plus CI.
  - **Desktop or self-hosted dispatchers with a board**: Orchestrator.inc, Multica, Vibe Kanban, Cyrus, OpenHands Agent Canvas. Gates are "review lane" UX.
  - **Workflow-as-code factories**: Archon, SuperPlane, Symphony `WORKFLOW.md`, ccswarm, BMad Loop. Gates are declared steps.
- Lighthouse belongs nearest the third group, but it is the only one found that puts gates *inside the harness* through hooks (commit, test, PR-body and main-branch gates).
- Headless versus UI: nearly every dispatcher ships a UI (desktop app or web board). The headless or CLI-only ones are Symphony, gh-aw, the claude-code-action family, BMad Loop (TUI) and ccswarm.

### Gaps
- No primary source found on Linear's own agent platform in 2026, nor on Devin's or Factory's 2026 product state. Only vendor-adjacent comparisons were found.
- No 2026 material on agents in Huly or Taiga.
- Kiro's 2026 feature set was not verified from AWS sources.
- The Agent HQ tier status after Feb 2026 is unverified.

## 2. License, activity and roadmap direction (late 2026)

### Takeaway
Activity is very high across the category: most repos pushed within days of 2026-12-09. Open-core and source-available licenses are spreading at the top (Multica, SuperPlane `/ee`, Task Master's Commons Clause, Orchestrator.inc paid cloud). The direction is from "one issue, one agent" toward "workflow-as-code software factory" plus "team board where agents are assignees".

### Cited Findings
- Snapshot 2026-12-09 (license / stars / latest release) — `gh api` on each repo:

| Project | License | Stars | Latest release |
|---|---|---|---|
| obra/superpowers | MIT | 335k | v7.0.2, 2026-11-03 |
| github/spec-kit | MIT | 155k | v1.4.9, 2026-12-08 |
| OpenHands/OpenHands | MIT | 95.2k | v1.51.0, 2026-12-08 |
| ruvnet/ruflo (claude-flow) | MIT | 83.6k | — |
| multica-ai/multica | Multica License (source-available) | 59.8k | v0.14.3, 2026-12-09 |
| bmad-code-org/BMAD-METHOD | MIT | 56.4k | v7.2.1, 2026-12-07 |
| BloopAI/vibe-kanban | Apache-2.0 | 29.0k | v0.1.48, 2026-12-05 |
| gastownhall/beads | MIT | 29.5k | — |
| eyaltoledano/claude-task-master | MIT + Commons Clause | 28.6k | 0.43.1, 2026-03-31 |
| openai/symphony | Apache-2.0 | 28.4k | none; last push 2026-09-15 |
| coleam00/Archon | MIT | 24.1k | v0.18.0, 2026-12-02 |
| gastownhall/gastown | MIT | 19.0k | v1.2.1, 2026-06-06 |
| OrchestratorInc/agent-orchestrator | Apache-2.0 | 15.7k | v0.15.10, 2026-12-06 |
| langchain-ai/open-swe | MIT | 11.3k | — |
| superplanehq/superplane | Apache-2.0 + `/ee` | 10.4k | v1.1.1, 2026-12-08 |
| anthropics/claude-code-action | MIT | 10.3k | moving tag `v1` |
| MrLesk/Backlog.md | MIT | 7.7k | v1.57.4, 2026-11-22 |
| github/gh-aw | MIT | 5.8k | v1.4.8, 2026-12-05 |
| kenn-io/roborev | MIT | 1.8k | v0.78.0, 2026-12-08 |
| cyrusagents/cyrus | Apache-2.0 | 0.9k | v0.2.86, 2026-11-25 |
| nwiizo/ccswarm | MIT | 0.2k | — |

- Multica's license bars third-party hosted or embedded use without a commercial license from Index Labs (Hong Kong) Limited. Internal use within one organization is free. — [Multica LICENSE](https://github.com/multica-ai/multica/blob/main/LICENSE)
- Vibe Kanban's company died for lack of a business model ("most of its thousands of daily users were free users"). — [Vibe Kanban shutdown](https://vibekanban.com/blog/shutdown)
- Roadmap direction:
  - GitLab's direction page says the Developer Flow is evolving from an "issue to merge request" automation into "a flexible agentic coding partner". — [GitLab direction](https://www.about.gitlab.com/direction/sec)
  - GitHub's Universe 2026 framing is "agentic software delivery". The Copilot app covers specs and telemetry, and automations propose their own improvements. — [GitHub blog: Universe 2026](https://blog.github.com/news-insights/company-news/github-universe-2026-evolving-every-layer-of-the-stack/)
  - BMAD moved to v7 with a single "Chief of Staff" agent and the Agent Skills format. — [BMAD README](https://github.com/bmad-code-org/BMAD-METHOD)
  - Spec Kit reached 1.x with workflows as an extension layer. — [Microsoft dev blog](https://developer.microsoft.com/blog/from-spec-first-to-enterprise-ready-extending-github-spec-kit/)
  - OpenHands removed the V0 resolver in Apr 2026 and repositioned as a control center for any ACP agent. — [OpenHands commits](https://github.com/OpenHands/OpenHands/commits/main/openhands/resolver); [README](https://github.com/OpenHands/OpenHands)

### Inferences
- The two dominant stars magnets, Superpowers and Spec Kit, are both *planning and method* layers. Dispatchers are an order of magnitude smaller, except OpenHands and Multica. Methodology appears to spread faster than orchestration infrastructure.
- Commercial viability of pure open-source dispatchers is shaky: Bloop shut down. Survivors are adding paid clouds or source-available clauses.

### Gaps
- No commit-count or contributor-count data was collected. Activity is judged only from push and release dates.
- Symphony has had no push since mid-September 2026, and its future is unclear. No OpenAI statement was found.

## 3. Forge support, harness support and open standards used

### Takeaway
Harness-agnosticism is now standard: most tools drive Claude Code, Codex, Cursor, Gemini, OpenCode and Pi through their CLIs, ACP or app-server. Forge-agnosticism is rare. Only Multica (GitHub, GitLab, Gitea and Forgejo, self-hosted) and partly Cyrus (GitHub and GitLab) go beyond GitHub. Forgejo and Gitea have only community bots.

### Cited Findings
- Multica: "GitHub, GitLab, Gitea, or Forgejo — self-hosted included". — [Multica README](https://github.com/multica-ai/multica)
- Cyrus: Linear, GitHub, GitLab and Slack issues; Plane work items; setup guides for GitHub PRs and GitLab MRs. — [Cyrus README](https://github.com/cyrusagents/cyrus)
- OpenHands Cloud has GitLab installation docs (label `openhands` or `@openhands`). — [OpenHands docs](https://docs.openhands.dev/openhands/usage/cloud/gitlab-installation)
- GitHub-only per their READMEs and sites: Orchestrator.inc, Archon, SuperPlane, Open SWE and Vibe Kanban. No GitLab, Gitea or Forgejo was mentioned. — [Orchestrator.inc](https://orchestrator.inc/?redirected_from=aoagents.dev); [Archon](https://github.com/coleam00/Archon); [SuperPlane](https://github.com/superplanehq/superplane)
- Symphony: Linear only as tracker. It uses the `gh` CLI for PR work. — [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony/)
- Gas Town uses its own git-backed Beads ledger instead of a forge tracker. — [Gas Town README](https://github.com/gastownhall/gastown)
- In awesome-agent-orchestrators, cyrus is the only visible entry that mentions GitLab. No visible entry mentions Gitea or Forgejo (first 100k characters of the list read). — [awesome-agent-orchestrators](https://github.com/andyrewlee/awesome-agent-orchestrators)
- Open standards seen:
  - **MCP**: Task Master, Backlog.md, roborev, Vibe Kanban, GitLab MCP server, Forgejo MCP servers, SuperPlane listed on mcpservers.org.
  - **ACP (Agent Client Protocol)**: OpenHands runs "any ACP-compatible agent".
  - **A2A**: ccswarm, remote.
  - **AGENTS.md**: GitLab flows read it.
  - **Agent Skills format**: BMAD; the Superpowers skills; Cyrus setup via `npx skills add`.
  - **Codex app-server protocol**: Symphony.
  — [OpenHands README](https://github.com/OpenHands/OpenHands); [ccswarm](https://github.com/nwiizo/ccswarm); [GitLab blog Nov 2026](https://about.gitlab.com/blog/recommended-config-for-agentic-engineering/); [BMAD](https://github.com/bmad-code-org/BMAD-METHOD)
- The Agentic AI Foundation (Linux Foundation, Dec 2025) hosts MCP, AGENTS.md and goose; Anthropic, Block and OpenAI co-founded it. — [Linux Foundation press release](https://www.linuxfoundation.org/press/linux-foundation-announces-the-formation-of-the-agentic-ai-foundation)
- MCP v1.0 in April 2026 is reported by O'Reilly; not verified against the spec site. — [O'Reilly Radar](https://www.oreilly.com/radar/the-interfaces-are-arriving/)

### Inferences
- A tool that is serious about GitLab plus Forgejo/Gitea and works headless sits in a thin field: Multica (source-available, board-centric) and Cyrus (small, Linear-first). Multi-forge support is still a differentiator.
- No orchestrator uses a shared open standard for "the work item" or "the gate". Every tool has its own workflow YAML or Markdown (Archon YAML, SuperPlane YAML, Symphony `WORKFLOW.md`, gh-aw Markdown, ccswarm YAML). Standardization stops at the agent layer: MCP, ACP, AGENTS.md and Skills.

### Gaps
- Agent Client Protocol governance and status in 2026 were not confirmed; no source was found.
- Multica's actual depth of GitLab, Gitea and Forgejo support (issues versus code hosting only) was not verified beyond the README line.

## 4. Overlap with a lighthouse-style dispatcher

The lighthouse-style dispatcher: picks issues from a board; runs in worktrees or containers; enforces commit, test and PR gates through harness hooks; runs cross-model review; closes issues with verified acceptance criteria; tracks usage and telemetry.

### Takeaway
Each lighthouse capability exists somewhere, but no single open-source tool combines them. The least covered pieces are harness-hook enforcement of gates and evidence-verified issue closure against acceptance criteria. Dispatch from a board, worktrees, and routing CI and review feedback back are fully covered.

### Cited Findings
- **Board or issue pickup to dispatch.** Covered by:
  - Symphony: Linear polling, blockers, concurrency, retries. — [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony/)
  - Multica, Cyrus and Orchestrator.inc. — [Multica](https://github.com/multica-ai/multica); [Cyrus](https://github.com/cyrusagents/cyrus)
  - SuperPlane: issues with a readiness assessment. — [SuperPlane](https://github.com/superplanehq/superplane)
  - Archon: "takes a ready issue". — [Archon](https://github.com/coleam00/Archon)
  - GitLab Developer Flow and Copilot. — [GitLab docs](https://docs.gitlab.com/user/duo_agent_platform/flows/foundational_flows/developer/)
- **Worktrees or containers.** Universal:
  - Archon: a worktree per run. — [Archon](https://github.com/coleam00/Archon)
  - Gas Town: a Docker sandbox. — [Gas Town](https://github.com/gastownhall/gastown)
  - OpenHands: Docker, VM or remote backends. — [OpenHands](https://github.com/OpenHands/OpenHands)
  - GitLab: CI runner jobs. — [GitLab blog](https://about.gitlab.com/blog/recommended-config-for-agentic-engineering/)
  - GitHub: managed sandboxes. — [GitHub blog](https://blog.github.com/news-insights/company-news/github-universe-2026-evolving-every-layer-of-the-stack/)
- **CI failure and review comment loop back to the agent.** Orchestrator.inc, SuperPlane, Open SWE, the GitLab Fix CI/CD flow. — [Orchestrator.inc](https://orchestrator.inc/?redirected_from=aoagents.dev); [SuperPlane](https://github.com/superplanehq/superplane); [Open SWE](https://github.com/langchain-ai/open-swe)
- **Gates.**
  - Archon: declared approval nodes, `until_bash` test loops, a merge-queue gate on review verdict plus CI at the head commit. — [Archon](https://github.com/coleam00/Archon)
  - Gas Town: Refinery verification gates. — [Gas Town](https://github.com/gastownhall/gastown)
  - GitLab: MR approval and pipeline execution policies. — [GitLab blog](https://about.gitlab.com/blog/recommended-config-for-agentic-engineering/)
  - gh-aw: `safe-outputs`. — [gh-aw](https://github.com/github/gh-aw)
  - Hooks: Superpowers uses a `SessionStart` hook only to bootstrap skills, not to block. — [Superpowers](https://github.com/obra/superpowers)
  - Hooks: roborev uses a git post-commit hook and agent hooks for review, not to block commits. — [roborev](https://github.com/kenn-io/roborev)
  - No tool found blocks a commit, push or PR creation through PreToolUse-style harness hooks.
- **Cross-model or independent review.**
  - Orchestrator.inc: a reviewer agent chosen per project. — [Orchestrator.inc](https://orchestrator.inc/?redirected_from=aoagents.dev)
  - no_human: a second model reviews each diff. AgentBridge: Claude Code and Codex review each other. — [awesome list](https://github.com/andyrewlee/awesome-agent-orchestrators)
  - ccswarm: a Sangha quorum, but with gate results "not yet bound to the reviewed" commit. — [ccswarm](https://github.com/nwiizo/ccswarm)
  - roborev: any agent as reviewer. — [roborev](https://github.com/kenn-io/roborev)
  - Archon: specialist review lenses. — [Archon](https://github.com/coleam00/Archon)
  - GitLab Code Review flow: model choice per flow. — [GitLab blog](https://about.gitlab.com/blog/recommended-config-for-agentic-engineering/)
- **Acceptance criteria and verified closure.**
  - Backlog.md: acceptance criteria per task, with human review checkpoints. — [Backlog.md](https://github.com/MrLesk/Backlog.md)
  - Symphony: "proof of work" (CI status, review feedback, walkthrough video), but in the prompt, not the spec. — [Symphony README](https://github.com/openai/symphony)
  - SuperPlane: "merge confidence". — [SuperPlane](https://github.com/superplanehq/superplane)
  - Maister: evidence checks before PR creation. foremerge: acceptance depends on a verification run. — [awesome list](https://github.com/andyrewlee/awesome-agent-orchestrators)
  - No tool found re-verifies acceptance criteria *after merge* and reopens the issue.
- **Usage and telemetry.**
  - Multica: cost per agent and per issue. — [Multica](https://github.com/multica-ai/multica)
  - Archon: cost per run in your own DB. — [Archon](https://github.com/coleam00/Archon)
  - ccswarm: per-stage and per-agent cost. — [ccswarm](https://github.com/nwiizo/ccswarm)
  - Symphony: token and rate-limit accounting. — [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony/)
  - Gas Town: a capacity governor against rate limits. — [Gas Town](https://github.com/gastownhall/gastown)
  - Backlog.md explicitly has "no telemetry". — [Backlog.md](https://github.com/MrLesk/Backlog.md)
- **Planning artefacts (specs, plans, milestones).**
  - Spec Kit and BMAD own spec and plan workflows. — [Spec Kit](https://github.github.com/spec-kit/); [BMAD](https://github.com/bmad-code-org/BMAD-METHOD)
  - Superpowers owns brainstorm, plan and subagent execution. — [Superpowers](https://github.com/obra/superpowers)
  - Backlog.md owns milestones and dependencies. — [Backlog.md](https://github.com/MrLesk/Backlog.md)
  - The GitHub Copilot app now covers specs. — [GitHub blog](https://blog.github.com/news-insights/company-news/github-universe-2026-evolving-every-layer-of-the-stack/)

### Inferences
- **Closest overall matches to lighthouse:**
  - **Archon**: workflow-as-code; issue to plan, implement, review, CI, merge-queue gate; cost per run; self-hosted; MIT. GitHub-only; gates live in the orchestrator, not the harness.
  - **Symphony**: tracker to dispatch spec with workflow hooks; Linear and Codex only; preview.
  - **SuperPlane**: issue refinement, agent review and board.
  - **Gas Town**: merge queue with gates, but its own tracker.
- **Closest on multi-forge:** Multica, but it is source-available and board-centric, with no hook-level gates.
- **Lighthouse's apparently distinctive combination:**
  - gates enforced inside the harness (PreToolUse hooks that block `main` commits, `--no-verify` and PR bodies without `Closes`/`Refs` evidence);
  - post-merge evidence verification of acceptance criteria, with reopen;
  - a repo-installed pack that is upgraded and dogfooded;
  - harness-neutral instruction files (AGENTS.md) plus a forge abstraction (GitHub and GitLab).
  Each piece has neighbours, but no single competitor bundles them.
- Lighthouse is weaker by comparison in two places. It has no UI or board app, where Orchestrator.inc, Multica and Vibe Kanban lead. Forge vendors now ship the same loop natively, with policies and billing integrated.

### Gaps
- The internals were not inspected; the comparison rests on READMEs and docs. Whether, for example, Archon's or SuperPlane's gates can be bypassed by an agent running `git commit --no-verify` was not tested.
- Whether any tool verifies acceptance criteria against the issue body (as opposed to CI and review) could not be confirmed beyond marketing text.

## 5. What is commoditizing and what is still open?

### Takeaway
Commodity: issue-to-draft-PR, a worktree or sandbox per task, harness-agnostic agent launching, routing CI and review feedback back to the agent, AI PR review, and spec/plan templates. Still open: enforceable gates that agents cannot bypass, binding review verdicts to the exact commit, verified acceptance criteria and closure, multi-forge (especially Forgejo/Gitea), a standard workflow and work-item format, and a sustainable open-source business model.

### Cited Findings
- Both forge vendors ship issue-to-PR/MR natively with review and CI-fix flows:
  - GitLab: Developer, Code Review and Fix CI/CD flows. — [GitLab blog Nov 2026](https://about.gitlab.com/blog/recommended-config-for-agentic-engineering/)
  - GitHub: Copilot app, automations and code review tiers. — [GitHub Universe 2026](https://blog.github.com/news-insights/company-news/github-universe-2026-evolving-every-layer-of-the-stack/)
- Trackers ship agent assignment natively: Jira (Claude Code, Cursor, Copilot) and Plane Agents. — [Atlassian](https://www.atlassian.com/software/jira/guides/agentic-engineering/overview); [Plane](https://plane.so/changelog/2026-09-30-plane-agents-propel-new-ai-models)
- The awesome-agent-orchestrators list has many dozens of near-identical "kanban plus worktree plus PR" tools. — [awesome-agent-orchestrators](https://github.com/andyrewlee/awesome-agent-orchestrators)
- OpenAI published the dispatcher as a spec you have an agent re-implement in any language ("succeeded in every language"). — [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony/)
- Open problems named by the projects themselves:
  - ccswarm: gate results are "not yet bound to the reviewed" commit. — [ccswarm](https://github.com/nwiizo/ccswarm)
  - Symphony: approval and sandbox posture are "implementation-defined"; proof of work is not in the spec. — [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony/)
  - gh-aw: a security advisory caused the retirement of releases 0.83.3 to 0.85.4, which shows that agent write paths are still a hard problem. — [gh-aw](https://github.com/github/gh-aw)
- Vibe Kanban's company shut down despite thousands of daily users. — [Vibe Kanban shutdown](https://vibekanban.com/blog/shutdown)

### Inferences
- **Commoditized** (vendor-native or many open-source clones):
  - dispatch from a board;
  - a worktree or sandbox per task;
  - feedback loops from CI and review;
  - AI review;
  - parallel-session UIs;
  - spec and plan templates (Spec Kit, BMAD, Superpowers);
  - harness adapters.
  Building another kanban dispatcher has little distinctive value.
- **Still open** (candidate differentiation for lighthouse):
  1. Gates that agents cannot bypass, enforced at the harness boundary *and* checked again in CI.
  2. Review verdicts bound to a commit SHA and to a different model family.
  3. Acceptance-criteria evidence at PR time, plus post-merge verification and reopen.
  4. First-class GitLab plus Forgejo/Gitea in a fully OSI-licensed tool.
  5. Repo-versioned policy packs that are upgradeable across many repos.
  6. Usage-aware scheduling: Gas Town's capacity governor and Symphony's rate-limit accounting are the only neighbours found.
- **Risk.** Forge vendors (GitHub Copilot automations and approval policies, GitLab pipeline execution policies) can absorb gates on their own forge. Lighthouse's defensible ground is therefore cross-forge and harness-level enforcement, not the dispatch loop.

### Gaps
- No HN or community discussion was collected on which tools teams actually stick with. The claims of commoditization rest on product counts, not usage data.
- No independent benchmark compares orchestrators on merged-PR quality.
