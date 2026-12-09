# Design space versus manage space in agent workplaces and orchestrators (state 2026-12-09)

Method note: repo docs were read with `gh api` from the default branch on 2026-12-09 (links below use `blob/HEAD`). GitHub Copilot docs, the Kiro docs and the OpenHands product page were fetched on the web. Some Kiro, OpenHands and Mission Control details come only from search-result snippets. Those are marked "(snippet)". Nothing was installed or tested hands-on. Earlier profiles in `../Agentwerkplekken en lighthouse strategie/` are not repeated. They are cited only where this note builds on them.

Definitions used (from the user):
- **Design space ("needs mind")**: brainstorming, specs and plans, shaping issues until agents can take them. The bottleneck is human thinking.
- **Manage space ("needs hands")**: agents run and ask questions, need permission, get blocked, or need a human to take over for a while. The bottleneck is human attention.

Lighthouse reference point (read-only, from the repo):
- `lighthouse ask --need mind|hands`: a controller run posts one question to the issue and stops. `mind` is the default and covers a choice. `hands` covers a question where a human must *do* something (push, test by hand, set a secret). The issue gets `needs_hands` while the question is open. — [docs/ask.md](../../../../../docs/ask.md)
- `lighthouse triage`: at gate 4c it writes design questions, each with options and a recommended option, and sets the label `needs_mind`. `/lighthouse-start-issue` removes that label once the spec is approved. An issue with any `needs_*` label never goes to board status `Controller` through triage. — [docs/triage.md](../../../../../docs/triage.md)

## 1. Which tools have an explicit design/planning space next to a run-management space?

### Takeaway
No tool names two top-level modes "design" and "manage". Three products come closest by giving pre-work its own surface with no branch or run: the **GitHub Copilot app** (Chats versus Sessions/Projects), **Multica** (Chat versus issue board plus Inbox) and **Kiro** (Spec documents with review before task execution). Everywhere else, "design" is a **per-session plan mode** inside the same thread or chat that runs the work. The separate attention surface belongs to the manage side only: T3 Code's "Needs you", Orca's inbox, the Orchestrator.inc notification feed, Multica's Inbox and Archon's attention queue. Spec Kit and BMAD are design-only methods that have no run-management UI. BMad Loop is the exception: a separate TUI for unattended runs.

### Cited Findings
**GitHub Copilot app / Agent HQ (closed, reference)**
- Three session modes. Interactive: "The agent suggests changes and waits for your input before proceeding." Plan: "The agent creates a plan first. You review and approve the plan before the agent executes it." Autopilot: "works fully autonomously … without waiting for input." The mode can change at any time. — [GitHub Docs: Copilot app agent sessions](https://docs.github.com/en/copilot/how-tos/github-copilot-app/agent-sessions)
- **Chats** are conversations that create no branch or worktree. They are for brainstorming and exploring ideas "before starting a session". **Projects** let you "give Copilot a goal and let it coordinate the work" across one or more repos. Plan mode is a step inside a session, not a separate workspace. — [GitHub Docs: Copilot app agent sessions](https://docs.github.com/en/copilot/how-tos/github-copilot-app/agent-sessions)
- The Copilot app is in technical preview. — [GitHub Docs search summary](https://docs.github.com/en/copilot/how-tos/github-copilot-app/agent-sessions) (snippet)

**Multica**
- Chat "fits work that hasn't become a clear issue yet: sorting out ideas, checking on the workspace, discussing an approach". A chat "is **not bound to any issue**". The agent "won't turn the conversation into issues on its own". — [Multica docs: chat.mdx](https://github.com/multica-ai/multica/blob/HEAD/apps/docs/content/docs/chat.mdx)
- Direct chats are private to their creator. "Put conclusions the team needs to see into an issue, a project description, or a skill." Workspace docs exist as shared documents that agents can create and edit. — [chat.mdx](https://github.com/multica-ai/multica/blob/HEAD/apps/docs/content/docs/chat.mdx); [workspace-docs.mdx](https://github.com/multica-ai/multica/blob/HEAD/apps/docs/content/docs/workspace-docs.mdx)
- Workflows define status columns, and each step can hand off to an agent (for example Development, then Review). A **Backlog** status lets you create an issue "without starting anything yet". — [Multica docs: workflows.mdx](https://github.com/multica-ai/multica/blob/HEAD/apps/docs/content/docs/workflows.mdx); [issue-wakeups.mdx](https://github.com/multica-ai/multica/blob/HEAD/apps/docs/content/docs/issue-wakeups.mdx)

**Kiro (AWS, closed, reference)**
- A spec is three files: `requirements.md` (or `bugfix.md`), `design.md` and `tasks.md`. Feature Specs come in two variants, Requirements-First and Design-First. Each document has a Review button to comment on passages. **Quick Spec** "auto-generate[s] all three artifacts without approval gates". Running all tasks builds a dependency graph and runs independent tasks in parallel waves, with real-time status. — [Kiro docs: Specs](https://kiro.dev/docs/specs/)
- Kiro's blog describes the standard flow as three phases that you approve one by one. — [Kiro blog: Specs just got faster](https://kiro.dev/blog/faster-smarter-specs/) (snippet; the docs page itself does not name per-phase approval gates)

**T3 Code**
- Plan mode is a per-thread interaction mode. Provider adapters must "Hide plan mode unless it produces proposed-plan cards". Users can cite text in "an expanded proposed plan" and comment on it in the composer. — [T3 internals: 03_providers.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/internals/03_providers.md); [T3 docs: composer.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/composer.md)
- Workflows (Labs) are durable TypeScript pipelines, for example "triage → fix → approval → release". They have a separate **Open workflows** view with **Needs you** and **All runs** tabs. — [T3 docs: workflows.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/workflows.md)
- The sidebar splits threads into Pinned, Active, Working (beta), Snoozed and Settled. — [T3 docs: thread-sidebar.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/thread-sidebar.md)

**Orca**
- In a Claude or Codex structured chat, `/plan` enters **Plan** mode for the next fresh turn. A Plan pill exits back to Build. Plan mode and permissions are separate settings. Copilot chat offers Build and Plan modes. — [Orca docs: native-chat.mdx](https://github.com/stablyai/orca/blob/HEAD/docs/site/content/docs/agents/native-chat.mdx)
- Orchestration has Runs, each "a durable namespace and home inbox", and Tasks: "a work item with a spec, dependencies, and status". — [Orca docs: cli/orchestration.mdx](https://github.com/stablyai/orca/blob/HEAD/docs/site/content/docs/cli/orchestration.mdx)

**Vibe Kanban**
- Agents have variants such as DEFAULT and PLAN. Shift+Tab switches the agent profile "(e.g., from PLAN to DEFAULT)". — [VK docs: creating-tasks.mdx](https://github.com/BloopAI/vibe-kanban/blob/HEAD/docs/core-features/creating-tasks.mdx); [monitoring-task-execution.mdx](https://github.com/BloopAI/vibe-kanban/blob/HEAD/docs/core-features/monitoring-task-execution.mdx)
- The board columns To do → In Progress → In Review move automatically with agent attempts. Manual drags "won't trigger any functionality". — [creating-tasks.mdx](https://github.com/BloopAI/vibe-kanban/blob/HEAD/docs/core-features/creating-tasks.mdx)
- With an MCP client you describe a feature and add "then turn this plan into issues". — [VK docs: vibe-kanban-mcp-server.mdx](https://github.com/BloopAI/vibe-kanban/blob/HEAD/docs/integrations/vibe-kanban-mcp-server.mdx)
- The company behind Vibe Kanban shut down. The repo is still Apache-2.0 and active. — [Vibe Kanban shutdown post](https://vibekanban.com/blog/shutdown) (via the earlier note `alternatieven_orkestratie.md`)

**Kenn Forge**
- There is no spec or plan feature. The closest design-side surfaces are **Worklists** ("a ranked list of pull requests and issues" you step through one item at a time, which an agent can build over MCP) and the **Triage issues** workflow (Activity/Issues, then **Create Workspace** "when an issue is ready for code"). — [Forge docs: worklists.md](https://github.com/kenn-io/forge/blob/HEAD/docs/workflows/worklists.md); [issue-triager.md](https://github.com/kenn-io/forge/blob/HEAD/docs/workflows/issue-triager.md)
- Manual kanban states were removed in v0.6.0. — earlier note `kenn_forge.md`, citing [Forge changelog](https://github.com/kenn-io/forge/blob/main/docs/changelog.md)

**Paseo**
- Planning is done in conversation: "Keep planning in your main chat and delegate implementation". Agent profiles carry "When to use" notes for "UI work, planning, or independent review". — [Paseo docs: orchestration-workflows.md](https://github.com/getpaseo/paseo/blob/HEAD/public-docs/orchestration-workflows.md); [orchestration.md](https://github.com/getpaseo/paseo/blob/HEAD/public-docs/orchestration.md)

**Archon**
- An attention wait can "review a generated plan before expensive work". The documented example is `plan-review-implement`: a plan node, then a `wait: attention` node with `form: approval`, then implement. — [Archon docs: approval-nodes.md](https://github.com/coleam00/Archon/blob/HEAD/packages/docs-web/src/content/docs/guides/approval-nodes.md)

**Orchestrator.inc (agent-orchestrator)**
- The core flow is "add project → spawn session/orchestrator → attach terminal → observe PR → merge". Native Chat renders "plans" among other content. No separate planning space was found. — [AO docs/STATUS.md](https://github.com/OrchestratorInc/agent-orchestrator/blob/HEAD/docs/STATUS.md)

**OpenAI Symphony**
- Symphony is a scheduler/runner plus a tracker reader. Design lives in the tracker (Linear). "A successful run can end at a workflow-defined handoff state (for example `Human Review`)". — [Symphony SPEC.md](https://github.com/openai/symphony/blob/HEAD/SPEC.md)

**OpenHands Agent Canvas**
- Agent Canvas is "The self-hosted developer control center for coding agents and automations". Its code has moved into `OpenHands/OpenHands`. — [OpenHands README](https://github.com/OpenHands/OpenHands); [OpenHands/agent-canvas README](https://github.com/OpenHands/agent-canvas)
- OpenHands Cloud got a Planning Agent with Plan Mode and Code Mode. Plan mode writes a structured `PLAN.md` (beta, March 2026). — [OpenHands Product Update March 2026](https://openhands.dev/blog/openhands-product-update---march-2026) (snippet; not confirmed for Agent Canvas)

**Spec Kit / BMAD (design side)**
- Spec Kit: `/speckit-specify`, `/speckit-plan`, `/speckit-tasks`, `/speckit-implement`, repeated "until convergence reports `Converged`". It also has clarification, checklists, consistency analysis, an "Idea assessment" with a "go, clarify, or stop decision", and Workflows to "Automate prompts, commands, gates, and shell tasks". — [github/spec-kit README](https://github.com/github/spec-kit)
- BMAD v7 has two lanes. The **Fast Lane** takes small changes straight to Build and Verify. **Full Depth** runs: Mary clarifies; John, Sally and Winston plan and design; Sofia slices; Amelia builds and verifies. **BMad Loop** is a "Deterministic loop orchestrator and TUI that drives unattended epic builds". — [BMAD-METHOD README](https://github.com/bmad-code-org/BMAD-METHOD)

### Inferences
- The market splits "design" in two:
  - (a) A **mode inside a run**: plan mode in T3, Orca, Copilot, Vibe Kanban PLAN and OpenHands. Its gate is "approve the plan, then the same agent executes".
  - (b) **Documents or conversations before any run**: Kiro specs, Copilot Chats, Multica Chat and Docs, Spec Kit and BMAD.
  - Only (b) matches the user's "design space", where the human is the bottleneck. Only the Copilot app and Multica put (b) and a manage surface in one product.
- Lighthouse already has the (b) pattern in a forge-native form: triage gate 4c with `needs_mind`, then spec and plan, then approval removes the label. No workplace has an equivalent "this issue is not ready for agents; here are the design questions with options and a recommendation" state, except Multica's Backlog status and Spec Kit's "clarify" decision.

### Gaps
- Kiro's chat ("vibe") versus spec mode split is not described on the docs page that was fetched. The per-phase approval comes only from a blog snippet.
- How OpenHands Agent Canvas handles plans and approvals was not confirmed. The docs pages under `openhands/usage/agent-canvas/` were not read.
- The Copilot app "Projects" coordination model (goal, then sub-sessions) was not read in depth.

## 2. How do tools show "needs human" across many runs (inbox, badges, notifications, mobile)?

### Takeaway
Almost every tool now has a per-run status that separates "needs approval" from "needs input", and pushes it to a phone. A real cross-run **attention inbox** exists in T3 Code ("Needs you", for workflow questions only), Orca (bell inbox plus a coordinator inbox), Orchestrator.inc (`needs_input` notification feed), Multica (an issue-centric Inbox with CLI access) and Archon (attention queue). Kenn Forge deliberately has no inbox: it uses a status sort in the sidebar. Only T3 Code lets the user define **kinds** of questions that the inbox can filter on. That is the closest existing hook for a mind/hands split.

### Cited Findings
- **T3 Code**
  - **Needs you** "lists the questions waiting on you and moves to the next one once you answer". You answer in place (press a number, then Enter). — [T3 workflows.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/workflows.md)
  - Workflows declare `asks: { kindKey: "Label" }` and pass `kind` to `ask(...)` "to filter open questions under **Needs you**". The CLI equivalent is `t3 workflow questions --kind <kind>`. Choices can require a reason, and each answer records `answeredAt` and `answeredBy`. — [T3 workflows.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/workflows.md)
  - In the thread sidebar, running threads collapse into **Working** and "return to the top of Active when they finish, fail, or need input". Snoozed threads wake "early on approvals, questions, errors, or new messages". Pending questions and approvals block auto-settlement. — [T3 thread-sidebar.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/thread-sidebar.md)
  - Subagent approval requests "appear in the parent conversation with the subagent's name". — [T3 permission-modes.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/permission-modes.md)
  - Mobile: "push alerts, Live Activities, and home-screen widgets on iOS and Android when agents finish, fail, or need your approval or input". Background push needs T3 Connect. — [T3 mobile-notifications.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/mobile-notifications.md)
- **Orca**
  - "Notifications & Inbox": a header bell "shows unread notifications across all worktrees". A notification jumps to its worktree and pane. On macOS the Dock shows a badge, and you can mute a workspace. Per host, the settings have separate switches for "agent completion, agent input, and terminal bell", and phone push is available. — [Orca notifications.mdx](https://github.com/stablyai/orca/blob/HEAD/docs/site/content/docs/notifications.mdx)
  - The orchestration inbox has message types `status`, `dispatch`, `worker_done`, `escalation`, `question` and `heartbeat`. A **Decision gate** is "a coordinator-owned question that blocks a task until it is resolved". A worker permission prompt becomes an escalation. Only a person can allow it, unless the user enables "Let coordinators approve worker permission prompts". — [Orca cli/orchestration.mdx](https://github.com/stablyai/orca/blob/HEAD/docs/site/content/docs/cli/orchestration.mdx)
- **Orchestrator.inc** has "Durable dashboard notifications for `needs_input`, `ready_to_merge`, `pr_merged`, and `pr_closed_unmerged`". The desktop shows "one newest-first feed", with no Unread/All tabs. Worker reports carry an "attention state". A mobile app pairs over LAN. — [AO STATUS.md](https://github.com/OrchestratorInc/agent-orchestrator/blob/HEAD/docs/STATUS.md)
- **Multica**
  - The Inbox "collects the work activity that concerns you and flags where something changed that needs your attention". It has one row per issue and three tabs: Inbox, Snoozed and Archived. It fires on @-mentions, on status changes (opt-in) and when "every blocker on an issue assigned to you ends". The CLI has `multica inbox list --unread --since 1d --output json`. — [Multica inbox.mdx](https://github.com/multica-ai/multica/blob/HEAD/apps/docs/content/docs/inbox.mdx)
  - An agent may read the owner's notifications only when the server verifies that the owner is "the upstream human who triggered the run". — [inbox.mdx](https://github.com/multica-ai/multica/blob/HEAD/apps/docs/content/docs/inbox.mdx)
  - A mobile app exists. — [Multica docs tree: mobile-app.mdx](https://github.com/multica-ai/multica/blob/HEAD/apps/docs/content/docs/mobile-app.mdx)
- **Archon**: "A workflow that needs input pauses at a `wait: attention` node … the question waits in the attention queue". "Archon does not route the question or care who answers: a person in the console or chat, an agent through the CLI, or a handler workflow all use the same answer channel." — [Archon approval-nodes.md](https://github.com/coleam00/Archon/blob/HEAD/packages/docs-web/src/content/docs/guides/approval-nodes.md)
- **Kenn Forge**
  - Tagline: "your coding agent. One binary, no inbox." — [kenn-io/forge](https://github.com/kenn-io/forge) (via earlier note `kenn_forge.md`)
  - GitHub notifications have "no standalone inbox surface, route, or header tab". They are rows "inside the Activity feed". — [Forge context/notifications-in-activity.md](https://github.com/kenn-io/forge/blob/HEAD/context/notifications-in-activity.md)
  - With hooks installed, the sidebar shows "when an agent is working, waiting for approval, waiting for input, or done". The Agent status sort lists waiting agents right after working agents. Without hook reports it falls back to tmux activity. — [Forge workspaces.md](https://github.com/kenn-io/forge/blob/HEAD/docs/workflows/workspaces.md)
- **Vibe Kanban**: approvals show as a row with approve/deny buttons under the action. They are "currently supported for Codex, with Claude Code coming soon". A finished attempt moves the task to **In Review**. — [VK monitoring-task-execution.mdx](https://github.com/BloopAI/vibe-kanban/blob/HEAD/docs/core-features/monitoring-task-execution.mdx); [creating-tasks.mdx](https://github.com/BloopAI/vibe-kanban/blob/HEAD/docs/core-features/creating-tasks.mdx)
- **Copilot / Mission Control**
  - Mission Control was announced as one place "to assign, steer, and track Copilot coding agent tasks". — [GitHub changelog 2025-10-28](https://github.blog/changelog/2025-10-28-a-mission-control-to-assign-steer-and-track-copilot-coding-agent-tasks/)
  - Its task view lets you "jump in when Copilot needs your input". — search summary of the same changelog (snippet)
  - Remote control lets the starting account answer plan approval prompts for a Copilot CLI session. — [GitHub Docs: about remote control](https://docs.github.com/en/copilot/concepts/agent-capabilities/agent-powered-workflows-and-operations/about-remote-control) (snippet)
  - The Copilot app sessions page names no inbox or badges. Tool approval is "Ask every time" or "Assisted". — [Copilot app agent sessions](https://docs.github.com/en/copilot/how-tos/github-copilot-app/agent-sessions)
- **Symphony**: "Approval requests and user-input-required events MUST NOT leave a run stalled indefinitely." Implementations may satisfy them, surface them to an operator, auto-resolve them or fail the run. Example high-trust policy: auto-approve commands and edits, and "Treat user-input-required turns as hard failure". — [Symphony SPEC.md §10.5](https://github.com/openai/symphony/blob/HEAD/SPEC.md)
- **Paseo**
  - Per-device notification preferences sync with mobile push tokens. — [Paseo docs/notifications.md](https://github.com/getpaseo/paseo/blob/HEAD/docs/notifications.md)
  - "Summarize what the subagents are doing and flag anything blocked" is something you ask an orchestrating agent to do, not a UI inbox. — [orchestration-workflows.md](https://github.com/getpaseo/paseo/blob/HEAD/public-docs/orchestration-workflows.md)

### Inferences
- The manage-side signal has converged on a small set of states: working, waiting for approval, waiting for input, done/failed, and "waiting on background work" (Forge v0.11, the T3 Working section). That set is a de-facto standard without a spec. Forge, T3 and Orca each derive it from harness hooks or ACP events.
- Every tool treats **permission prompts** and **questions** as different things. None separates "needs thought/a decision" (mind) from "needs a physical action" (hands), the way lighthouse's `--need` does. T3's user-defined `asks` kinds and Archon's typed forms are the only places where such a split could be expressed today.
- Multica's Inbox is about issue activity (comments, mentions, blockers), not agent permission prompts. It sits closer to lighthouse's forge-native model, where questions are issue comments, than the session-centric inboxes of T3, Orca and AO.

### Gaps
- No documentation was found on how Multica surfaces a permission prompt or a mid-run question from a daemon agent. It may run agents without prompts.
- The OpenHands Agent Canvas status and notification model was not found. The product page does not describe it.
- Paseo's UI attention indicators (statuses in `AgentLifecycleStatus`) were not enumerated.

## 3. Interactive takeover of an autonomous run: supported? how?

### Takeaway
Takeover has become common, in three flavours:
- (a) **Steer or queue** a message into the running turn: T3, Orca, Paseo, Multica, Copilot and Forge via Slack.
- (b) **Attach to the live terminal** of a run: Kenn Forge tmux/Rex, Orchestrator.inc mux/tmux, Orca terminal panes.
- (c) **Fork or continue** the conversation in another surface: Orca "Continue in terminal/chat", Copilot `/resume` in the CLI, Forge "continue an agent you started elsewhere" after it exits.

Clean "take the wheel, then hand back to autonomy" as one explicit action was not found. Tools approximate it by switching permission mode or interaction mode mid-session (T3, Copilot) or by answering a gate (Archon, T3 Workflows).

### Cited Findings
- **T3 Code**
  - The composer can **Steer** ("Injects the message into the running turn (when supported by the agent)") or queue a follow-up. A side chat (`/side`, `/btw`) asks a question with the parent's context "while the parent keeps working". — [T3 composer.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/composer.md); [thread-sidebar.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/thread-sidebar.md)
  - Each workflow `agent` step "runs in a regular thread (hidden from sidebar lists) that you can open live from the run". Failed or timed-out agent steps pause for manual resume. — [T3 workflows.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/workflows.md)
  - You set the permission mode per thread (Supervised, Auto-accept edits, Auto, Full access). — [T3 permission-modes.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/permission-modes.md)
- **Orca**
  - "Continue in terminal" starts a new terminal agent with a copy of the conversation. "Continue in chat" opens a terminal agent's conversation in a structured chat. For terminal-backed chats, a **Show terminal** button switches back. Settings has a shortcut "Switch between Chat UI and terminal".
  - A queued message can be **Steered** into the running turn.
  - — [Orca native-chat.mdx](https://github.com/stablyai/orca/blob/HEAD/docs/site/content/docs/agents/native-chat.mdx)
  - Clicking a task ID "focuses the assigned terminal, including when the task lives in a remote or SSH runtime". — [Orca cli/orchestration.mdx](https://github.com/stablyai/orca/blob/HEAD/docs/site/content/docs/cli/orchestration.mdx)
- **Kenn Forge**
  - Terminal sessions "keep running under tmux or Rex when you leave the page, reload the browser, or attach from another terminal". "Supervised chat clients such as Slack can also steer a turn they already started." — [Forge workspaces.md](https://github.com/kenn-io/forge/blob/HEAD/docs/workflows/workspaces.md)
  - Adopting external agents (off by default):
    - In a Herdr pane, "you can type in either place and the other shows it". In any other terminal, "the chat is read-only until the agent exits". After the exit, "your next prompt continues the same session in Forge".
    - Adopted T3 Code threads show T3's own chat, and Forge "marks the workspace when the thread waits for your answer or approval".
    - — [Forge workspaces.md](https://github.com/kenn-io/forge/blob/HEAD/docs/workflows/workspaces.md)
- **Orchestrator.inc**
  - "Terminal mux over WebSocket (`/mux`)" uses a detached native PTY host, with "per-client `tmux attach`" for legacy handles. Compatible sessions expose "Switch to chat UI" / "Switch to terminal UI". — [AO STATUS.md](https://github.com/OrchestratorInc/agent-orchestrator/blob/HEAD/docs/STATUS.md)
  - ADR 0002 insists that some reviewer CLIs run "as visible interactive TUIs". "Headless, JSON, RPC, print, and one-shot modes are not acceptable substitutes." — [AO ADR 0002](https://github.com/OrchestratorInc/agent-orchestrator/blob/HEAD/docs/adr/0002-secure-interactive-reviewer-gateway.md)
- **Copilot**
  - Steering a cloud session: "Copilot implements your input after it finishes its current tool call". Steering is not available for third-party agents.
  - Sessions can be steered from GitHub Mobile and resumed in Copilot CLI (Sessions tab or `/resume`).
  - — [GitHub Docs: manage and track agents](https://docs.github.com/en/copilot/how-tos/copilot-on-github/use-copilot-agents/manage-and-track-agents)
  - In the app, the mode (Interactive, Plan, Autopilot), model and effort can change during a session. — [Copilot app agent sessions](https://docs.github.com/en/copilot/how-tos/github-copilot-app/agent-sessions)
- **Paseo**: a sending agent can set MCP `activeTurnBehavior` or CLI `--behavior` to `steer`. Agents can prompt agents they did not launch, by agent ID. — [Paseo orchestration-workflows.md](https://github.com/getpaseo/paseo/blob/HEAD/public-docs/orchestration-workflows.md)
- **Multica**: "**Add to current run**" joins a message to the running reply; "**Start after this run**" queues it. — [Multica chat.mdx](https://github.com/multica-ai/multica/blob/HEAD/apps/docs/content/docs/chat.mdx)
- **Vibe Kanban**: follow-up messages continue the conversation after execution. — [VK monitoring-task-execution.mdx](https://github.com/BloopAI/vibe-kanban/blob/HEAD/docs/core-features/monitoring-task-execution.mdx)
- **Archon**: legacy "interactive loops" were migrated to attention waits. A chat answer is applied "only when your message clearly is one". "A question or an ambiguous message leaves the run paused." — [Archon approval-nodes.md](https://github.com/coleam00/Archon/blob/HEAD/packages/docs-web/src/content/docs/guides/approval-nodes.md)

### Inferences
- For lighthouse's controller runs (`claude -p`, headless), the realistic takeover path is a workplace that can **adopt** or **attach** to an externally started session: Kenn Forge adoption plus tmux/Rex, Orca with a runtime-launched agent, or T3 via `existing_worktree` launch. A one-shot `claude -p` cannot be steered mid-turn. Takeover therefore means "resume the session interactively", which Forge supports once the agent has exited. This matches lighthouse's ask-then-stop-then-resume model.
- The "hand back" half is underdeveloped everywhere. No tool has an explicit "return this run to autonomous/controller mode" action that also restores the run's gates. Lighthouse could own that transition through its board status (`Controller`) and the `needs_*` labels.

### Gaps
- Whether Orca or T3 can attach to a `claude -p` process they did not start was not verified. The earlier Orca note says status hooks no-op outside Orca panes.
- Copilot app takeover of a cloud session into a local interactive session was not confirmed beyond CLI `/resume`.

## 4. Can an external layer feed the design space and receive agent questions (API, MCP, webhooks)? Is the separation configurable?

### Takeaway
Feeding work and reading attention state from outside is possible in most tools. The **mapping of states is configurable** in only a few:
- T3 Workflows: user-defined question `kind`s, webhooks, and a CLI `questions`/`signal`.
- Archon: typed attention forms, an HTTP answer endpoint, and "doesn't care who answers".
- Multica: customizable workflow statuses with agent handoffs, plus an inbox CLI.
- Vibe Kanban: custom columns and MCP `create_issue`.
- Kenn Forge: MCP worklists and workspace spawn.

None exposes a "design versus manage" concept that lighthouse could map onto directly. Lighthouse would map its own two axes (pre-run `needs_mind` versus in-run `🤖 Vraag`, and mind versus hands) onto each tool's primitives.

### Cited Findings
- **T3 Code**
  - `t3 workflow questions [--kind <kind>]` lists open questions. `t3 workflow signal '{"choice":"yes"}' --run <run> --wait <name>` answers one. `withdraw` cancels one. Webhooks deduplicate on `X-GitHub-Delivery`, are rate-limited to 60 runs/min and are capped at 1 MiB. — [T3 workflows.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/workflows.md)
  - MCP Events cover "turn, approval, guest, PR watch, and workflow events" via poll, stream or HTTPS webhooks. — earlier note `t3_code.md`, citing [T3 outside-agents.md](https://github.com/pingdotgg/t3code/blob/HEAD/docs/user/outside-agents.md)
- **Archon**: answers arrive over the CLI (`archon workflow approve|reject|respond <run-id>`), chat, the web console, or `POST /api/workflows/runs/<run-id>/answer` with `{ occurrence, choose?, text? }`. An answer to an earlier pause is refused. The `approval` form returns `{ decision, text }`. — [Archon approval-nodes.md](https://github.com/coleam00/Archon/blob/HEAD/packages/docs-web/src/content/docs/guides/approval-nodes.md)
- **Multica**
  - Workflows: "Name the workflow and choose its status columns". Each agent step has "When done, move to" and "If rejected, send back to". "Handing to a member assigns the work without starting an agent." — [Multica workflows.mdx](https://github.com/multica-ai/multica/blob/HEAD/apps/docs/content/docs/workflows.mdx)
  - The inbox CLI uses `--output json`. Agents may read the triggering human's notifications. — [Multica inbox.mdx](https://github.com/multica-ai/multica/blob/HEAD/apps/docs/content/docs/inbox.mdx)
  - The license is source-available ("Multica License"). Hosted third-party use needs a commercial license. — earlier note `alternatieven_orkestratie.md`, citing [Multica LICENSE](https://github.com/multica-ai/multica/blob/main/LICENSE)
- **Vibe Kanban**
  - MCP tools include `create_issue`, `update_issue` (with `status`), `list_issues`, `create_issue_relationship` and `get_execution`. Org, project and issue tools need a self-hosted cloud. — [VK vibe-kanban-mcp-server.mdx](https://github.com/BloopAI/vibe-kanban/blob/HEAD/docs/integrations/vibe-kanban-mcp-server.mdx)
  - Columns are customizable; Backlog and Cancelled are hidden by default. — [VK cloud/kanban-board.mdx](https://github.com/BloopAI/vibe-kanban/blob/HEAD/docs/cloud/kanban-board.mdx)
- **Orca**: the orchestration CLI has `orchestration send`, `check`, and `approve`/`deny --dispatch <id> --prompt <approvalId> --reason`. It prints JSON with `--json`. — [Orca cli/orchestration.mdx](https://github.com/stablyai/orca/blob/HEAD/docs/site/content/docs/cli/orchestration.mdx)
- **Orchestrator.inc**: it has a notification read/ack API and an OpenAPI spec generated from Go DTOs. — [AO STATUS.md](https://github.com/OrchestratorInc/agent-orchestrator/blob/HEAD/docs/STATUS.md)
- **Kenn Forge**
  - MCP companion tools include building and importing worklists, spawning a workspace with an agent, sending an agent a message, and listing workspace agent sessions. — tool names exposed by the local `kenn-forge` MCP server in this session (`kenn_forge_put_worklist`, `kenn_forge_import_worklist`, `kenn_forge_spawn_workspace_with_agent`, `kenn_forge_send_agent_message`, `kenn_forge_list_workspace_agent_sessions`); [Forge worklists.md](https://github.com/kenn-io/forge/blob/HEAD/docs/workflows/worklists.md)
  - Agent status arrives via `POST /api/v1/agent-hooks/{agent}`. — earlier note `kenn_forge.md`
- **Paseo** has Hub triggers for GitHub, Linear, Slack, Discord, webhooks and schedules, plus an SDK event subscription to agent status. — [Paseo public-docs tree](https://github.com/getpaseo/paseo/tree/HEAD/public-docs); [sdk/events.md](https://github.com/getpaseo/paseo/blob/HEAD/public-docs/sdk/events.md)
- **Symphony** reads candidate issues by tracker state. Handoff states are defined per workflow, and the approval/input posture is implementation-defined. — [Symphony SPEC.md](https://github.com/openai/symphony/blob/HEAD/SPEC.md)
- **Copilot app** has deep links: "start a session directly in the app using deep links from markdown files, third-party tools, or scripts". The page names no API, MCP or webhooks. — [Copilot app agent sessions](https://docs.github.com/en/copilot/how-tos/github-copilot-app/agent-sessions)
- **OpenHands Agent Canvas** has automations triggered by GitHub webhooks or cron, a library of MCP connections, and Slack/GitHub/Linear integrations. — [Agent Canvas product page](https://www.openhands.dev/product/agent-canvas); [OpenHands README](https://github.com/OpenHands/OpenHands)

### Inferences
- **Lighthouse's model has two axes; the tools collapse them into one.**
  - Axis 1 is *phase*: pre-run design (`needs_mind` from triage gate 4c, resolved by spec approval) versus in-run attention (a controller run's `🤖 Vraag`).
  - Axis 2 is *kind of human contribution*: `mind` (decide) versus `hands` (do).
  - The user's "design versus manage" is axis 1. Lighthouse's labels currently name axis 2: `needs_mind` is set both at triage (design) and, as the default, on in-run questions; `needs_hands` is set only in-run.
  - Workplaces model only axis 1 implicitly (a plan mode or chat versus a run) and inside a run a third split: permission versus question.
  - A mapping layer has to keep the axes apart, or "needs mind" in the inbox will mix design-ready issues with blocked runs.
- Best-fitting primitives per tool (lighthouse state → tool primitive):

  | Tool | Pre-run design (`needs_mind` at triage) | In-run question (`🤖 Vraag`, mind/hands) |
  |---|---|---|
  | T3 Code | No design primitive; it would be a thread or a workflow `ask` | Workflow `ask` with `kind: mind` or `kind: hands`, filtered in **Needs you** |
  | Archon | Attention wait with a form; no design space | Attention wait with a form; same channel, typed answers |
  | Multica | A **Backlog** or a custom "Design" status with no agent handoff, refined in Chat/Docs | Custom status plus inbox notification |
  | Kenn Forge | A worklist section ("design") | Its workspace status `input needed`, but only via harness hooks, not forge comments |
  | Orca | No design primitive | Orchestration `question` or `escalation` message, or a Decision gate |
- Because lighthouse already puts design questions and run questions on the **forge issue** (comments plus labels), the tools that read forge state natively fit without new upstream work. Kenn Forge's cache can filter issues by label (`needs_mind`, `needs_hands`) into worklists; Multica's issue inbox is a second candidate. Session-centric inboxes (T3, Orca, AO) would need lighthouse to push each question into their primitives.

### Gaps
- No payload schema was found for T3 MCP Events or Archon attention events. The earlier T3 note flags this gap too.
- It was not verified whether Multica's Inbox can be fed by an external system (not only by in-app actions).
- It was not verified whether Kenn Forge worklists can be built from a label query without an agent in the loop, for example a saved search.
