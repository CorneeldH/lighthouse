# Prioritization in agent workplaces and orchestrators (state 2026-12-09)

Method note. Primary sources only, where possible. I shallow-cloned each open-source repo on 2026-12-09 and grepped its source and docs. The commits I read:

- kenn-io/forge `79d5fa6`
- openai/symphony `be10a1b`
- gastownhall/beads `b9fabb2`
- gastownhall/gastown `94cc822`
- multica-ai/multica `417a942`
- BloopAI/vibe-kanban `09576b3`
- OrchestratorInc/agent-orchestrator `47618a5`
- coleam00/Archon `fb6ac21`
- cyrusagents/cyrus `a98805c`
- pingdotgg/t3code `590b24ce`
- stablyai/orca `5a21d7d3`
- OpenHands/OpenHands `5e9922b`
- getpaseo/paseo `2904e52`

Links below point to `main`. Closed products (GitHub, GitLab, Linear, Plane) come from vendor docs and changelogs. General tool profiles are in `../Agentwerkplekken en lighthouse strategie/` and are not repeated here.

**Lighthouse baseline, for a like-for-like comparison** ([docs/priorities.md](../../../../../docs/priorities.md), [milestone priority spec](../../../../../docs/developer/planning/specs/2026-11-20-milestone-prioriteit-design.md)):

- Every input is forge state: open issues, open milestones, `blocked_by` (GitHub REST `issue_dependencies`; GitLab links), labels `needs_*`/`blocked_*`, and board status.
- A human-chosen milestone rank lives *on the forge* as a line `Priority: N` in the milestone description. The UI writes it with optimistic concurrency (409 on a stale `from`).
- `prio_weight` = the factor of the issue's own milestone, plus, for every open issue that waits on it (transitively), that waiter's factor × 2^(k-1).
- The same weight orders the Status kanban, the dependency graph, the tick and the triage.
- Nothing is stored in a private DB except per-browser view preferences.

## Q1. Which tools have a ranked or weighted priority view, and how is the weight set?

### Takeaway
No candidate computes a weight that combines dependency depth with a chosen milestone order, as lighthouse's `prio_weight` does. Ordering falls into five patterns:

1. A tracker priority enum plus age (Symphony, Beads, Multica, Vibe Kanban, Linear, Plane, GitHub issue fields).
2. AI-assigned triage fields with a fixed pickup order (Archon, GitLab Planner).
3. An agent-written ranked list (Kenn Forge worklists).
4. Manual drag order on a board (Multica, Vibe Kanban, Linear, Orca via GitHub Projects, OpenHands Kanban Manager).
5. No ordering at all: first-in-first-out, on assignment or by trigger (Orchestrator.inc, T3 Code, Cyrus, Paseo, Gas Town convoys).

### Cited Findings

**Kenn Forge (worklists)**
- A worklist is "a ranked list of pull requests and issues that an agent builds for you". Each item has the agent's rank, an optional score from 1 to 10, a section, a note and a caveat (info/warning/critical). The list keeps its "recipe", the criteria and searches the agent used. The UI switches between **Agent order** (sections in rank order) and **Score**. — [docs/workflows/worklists.md](https://github.com/kenn-io/forge/blob/main/docs/workflows/worklists.md)
- Freshness: "Forge records each item's state when the agent writes the list: head commit, comment count, CI result, review decision, and whether it was open". Rows show what changed since then, and there is a filter "N changed since". — [worklists.md](https://github.com/kenn-io/forge/blob/main/docs/workflows/worklists.md)
- Worklists shipped in v0.5.0 (2026-10-23). v0.6.0 (2026-11-07) "Removed manual kanban states". — [docs/changelog.md](https://github.com/kenn-io/forge/blob/main/docs/changelog.md)
- Weight comes from the agent (an LLM) only. Forge itself computes no order. The human marks rows "handled" but does not re-rank them in the UI; to refresh, the agent reruns the recipe. — [worklists.md](https://github.com/kenn-io/forge/blob/main/docs/workflows/worklists.md), [kenn-forge-mcp.md](https://github.com/kenn-io/forge/blob/main/docs/kenn-forge-mcp.md)

**OpenAI Symphony**
- Normalized issue fields include `priority` (integer or null; "Lower numbers are higher priority in dispatch sorting"), `labels`, `blocked_by` and a required adapter-derived `dispatchable`. — [SPEC.md §4.1](https://github.com/openai/symphony/blob/main/SPEC.md)
- Dispatch sorting: "1. `priority` ascending for values `1..4`; all other integers and null sort after that bucket. 2. `created_at` oldest first. 3. `identifier` lexicographic tie-breaker". — [SPEC.md §8.2](https://github.com/openai/symphony/blob/main/SPEC.md)
- The priority is Linear's own field (0 = none, 1 = Urgent … 4 = Low). The schema is as vendored in T3 Code's Linear package. — [linear.graphql.ts](https://github.com/pingdotgg/t3code/blob/main/packages/issue-tracker-linear/schema/linear.graphql.ts)

**Beads / Gas Town**
- Priority is an integer 0–4 ("0 critical → 4 backlog"), default 2. — [docs/core-concepts/index.md](https://github.com/gastownhall/beads/blob/main/docs/core-concepts/index.md), [CLI_REFERENCE.md](https://github.com/gastownhall/beads/blob/main/docs/CLI_REFERENCE.md)
- `bd ready` lists "tasks with no open blockers". Sort policies are `hybrid` (default), `priority` and `oldest`. The `hybrid` policy "prioritizes recent issues by priority, older by age", with a 48-hour cutoff in `sortReadyIssues`. — [README.md](https://github.com/gastownhall/beads/blob/main/README.md), [internal/types/types.go](https://github.com/gastownhall/beads/blob/main/internal/types/types.go), [internal/storage/issueops/ready_work.go](https://github.com/gastownhall/beads/blob/main/internal/storage/issueops/ready_work.go)
- `bd ready --claim` / `bd serve` "claims in `priority` order". — [README.md](https://github.com/gastownhall/beads/blob/main/README.md)
- Gas Town groups beads into "Convoys". The Mayor (an LLM coordinator) creates them: `gt convoy create "Feature X" gt-abc12 gt-def34`. There is no separate ranking layer. — [gastown README](https://github.com/gastownhall/gastown/blob/main/README.md)

**Archon**
- The triage agent declares `type`, `size`, `complexity`, `importance` (`low|medium|high`, "This is not priority") and `urgency` (`now|soon|none`). Then: "Never derive a priority; the queue that picks the item orders it from these fields." — [.archon/workflows/sdlc/triage/commands/triage.md](https://github.com/coleam00/Archon/blob/main/.archon/workflows/sdlc/triage/commands/triage.md)
- `PICKUP_ORDER` = urgency desc, importance desc, size asc, created asc, then issue number. "An item whose last attempt failed sorts after every other". — [.archon/workflows/sdlc/.shared/workitem.ts](https://github.com/coleam00/Archon/blob/main/.archon/workflows/sdlc/.shared/workitem.ts)
- Work orders let an operator constrain the queue: "the work items an operator approved for the factory … With `orders_only` on, the build queue claims only members of an open order." — [.shared/order.ts](https://github.com/coleam00/Archon/blob/main/.archon/workflows/sdlc/.shared/order.ts)

**Multica**
- Issue `priority` is one of `urgent, high, medium, low, none`, plus a manual `position FLOAT`. Statuses are `backlog, todo, in_progress, in_review, done, blocked, cancelled`. — [server/migrations/001_init.up.sql](https://github.com/multica-ai/multica/blob/main/server/migrations/001_init.up.sql)
- Projects also have a priority (migration 035). Boards support grouping, ordering and drag-and-drop. — [projects.mdx](https://github.com/multica-ai/multica/blob/main/apps/docs/content/docs/projects.mdx), [issues.mdx](https://github.com/multica-ai/multica/blob/main/apps/docs/content/docs/issues.mdx)
- Agent runs start on assignment: "When assigned to an agent or a squad, the issue enqueues immediately unless it is in `backlog`". The run queue is claimed `ORDER BY atq.priority DESC, atq.created_at ASC`. — [issues.mdx](https://github.com/multica-ai/multica/blob/main/apps/docs/content/docs/issues.mdx), [server/pkg/db/queries/agent.sql](https://github.com/multica-ai/multica/blob/main/server/pkg/db/queries/agent.sql)
- Sub-issue "stages" (1, 2, 3) form a built-in ordering: "A later stage automatically waits for every sub-issue in all earlier stages to reach `done` or `cancelled`". — [issues.mdx](https://github.com/multica-ai/multica/blob/main/apps/docs/content/docs/issues.mdx)

**Vibe Kanban**
- Priority is the enum `('urgent','high','medium','low')`. Issues have a `sort_order`. The docs say: "To reorder issues within a column, make sure sorting is set to **Manual**. Other sort modes (Priority, Created, Updated) override manual ordering." — [crates/remote/migrations/20260112000000_remote-projects.sql](https://github.com/BloopAI/vibe-kanban/blob/main/crates/remote/migrations/20260112000000_remote-projects.sql), [docs/issue-management.mdx](https://github.com/BloopAI/vibe-kanban/blob/main/docs/issue-management.mdx)
- Since the shutdown, issue management "needs a self-hosted Vibe Kanban Cloud server". Agents do not auto-pick; a human starts a workspace from an issue. — [issue-management.mdx](https://github.com/BloopAI/vibe-kanban/blob/main/docs/issue-management.mdx)

**OpenHands Agent Canvas (Kanban Manager extension, beta)**
- "You queue requests as cards, a manager agent picks them up and dispatches workers". The board lets you "create, edit, reorder and verify tickets". The manager is a cron automation that runs `python3 main.py` once a minute. — [OpenHands/extensions apps/kanban-manager/README.md](https://github.com/OpenHands/extensions/blob/main/apps/kanban-manager/README.md)
- Agent Canvas automations themselves are cron/webhook triggered, with no backlog ranking. — [automations.mock.ts](https://github.com/OpenHands/OpenHands/blob/main/src/mocks/automations.mock.ts), [README](https://github.com/OpenHands/OpenHands/blob/main/README.md)

**Orchestrator.inc**
- The opt-in intake observer "polls a project's configured tracker for eligible issues and starts one worker session per issue". The filter is open state plus an optional assignee and label. The loop spawns in list order and applies no sort or priority. — [backend/internal/observe/trackerintake/observer.go](https://github.com/OrchestratorInc/agent-orchestrator/blob/main/backend/internal/observe/trackerintake/observer.go)
- The board lanes (Working, Needs you, In review, Ready to merge) are lifecycle lanes, not a priority order. — earlier note `alternatieven_orkestratie.md`

**T3 Code**
- The issue list sort is only `["updated", "created"]`. The issue contract has no priority or milestone field. — [packages/contracts/src/issue.ts](https://github.com/pingdotgg/t3code/blob/main/packages/contracts/src/issue.ts)
- Workflow issue triggers fire "on new issues or PRs … only items opened after the workflow first loads". Waiting runs in a pool "show as **Queued** in FIFO order". — [docs/user/workflows.md](https://github.com/pingdotgg/t3code/blob/main/docs/user/workflows.md)

**Orca**
- "Orca surfaces a full GitHub Projects view under the **Tasks** sidebar entry … Board project views render as a kanban you can drag cards across, and the drop writes the card's status field back to the project". — [docs/site/content/docs/review/github.mdx](https://github.com/stablyai/orca/blob/main/docs/site/content/docs/review/github.mdx)
- The type model includes Projects v2 `MILESTONE` and `ITERATION` fields, `groupByFields` and `sortByFields`. — [src/shared/github/projects/project-types.ts](https://github.com/stablyai/orca/blob/main/src/shared/github/projects/project-types.ts)
- Bots take jobs from chat, Slack, Linear, GitHub or a schedule, for example "a Linear issue labeled bot:scout". — [docs/site/content/docs/bots/index.mdx](https://github.com/stablyai/orca/blob/main/docs/site/content/docs/bots/index.mdx)

**Cyrus**
- Cyrus "monitors (Linear|GitHub|GitLab|Slack) issues assigned to it". Work starts on delegation or assignment, so the order is the human's. Linear `priority`/`priorityLabel` only pass through to the agent via MCP tools. — [README.md](https://github.com/cyrusagents/cyrus/blob/main/README.md), [packages/mcp-tools/src/tools/cyrus-tools/index.ts](https://github.com/cyrusagents/cyrus/blob/main/packages/mcp-tools/src/tools/cyrus-tools/index.ts)

**Paseo**
- Issues and PRs are only attached as prompt context ("Attach GitHub issues and pull requests to an agent as part of its prompt context"). Workspace labels are a host-local catalog. Paseo has no backlog or priority model. — [CHANGELOG.md](https://github.com/getpaseo/paseo/blob/main/CHANGELOG.md), [docs/data-model.md](https://github.com/getpaseo/paseo/blob/main/docs/data-model.md)

**Closed reference points**
- **Linear.** Issue `priority` (0–4), `sortOrder` ("position of the issue related to other issues"), `prioritySortOrder` and `subIssueSortOrder` are all API fields. — [Linear GraphQL schema as vendored in T3 Code](https://github.com/pingdotgg/t3code/blob/main/packages/issue-tracker-linear/schema/linear.graphql.ts)
- **Linear Triage Intelligence** suggests "teams, projects, assignees, and labels"; the docs do not mention priority. Suggestions "can be configured to auto-apply". It needs a Business or Enterprise plan. — [Linear docs: Triage Intelligence](https://linear.app/docs/triage-intelligence)
- **GitHub issue fields.**
  - Default org fields are Priority, Effort, Start date and Target date. They went GA on 2026-07-02. — [GitHub changelog 2026-07-02](https://github.blog/changelog/2026-07-02-issue-fields-are-now-generally-available)
  - REST can read and set values per issue (`GET/POST/PUT /repos/{owner}/{repo}/issues/{n}/issue-field-values`). — [REST docs](https://docs.github.com/en/rest/issues/issue-field-values)
  - User-level field definitions exist at `/user/issue-fields`. — [REST docs](https://docs.github.com/en/rest/users/issue-fields)
  - Personal-account availability is reported GA around 2026-11-11, but only by a secondary source. — [windowsforum write-up](https://windowsforum.com/news/github-issue-types-and-fields-now-generally-available-for-personal-accounts.451870/)
- **GitHub issue statuses and repository boards** (public preview, 2026-11-23).
  - Statuses: Backlog, Todo, In progress, In review, Done, Not planned, Duplicate.
  - Automation: "assigning an agent moves it to In progress". Status is readable and settable through GraphQL, REST and MCP. Status changes can trigger Copilot automations.
  - Boards offer sorting, but the changelog describes no rank within a column.
  - Source: [GitHub changelog 2026-11-23](https://blog.github.com/changelog/2026-11-23-issue-statuses-and-repository-boards-are-in-public-preview/)
- **GitLab Duo Planner Agent** (GA in 18.8; Free, Premium and Ultimate) applies "frameworks like RICE, MoSCoW, or WSJF to rank work items". It identifies blocked work, and can update labels, milestones and blocking links "either when asked or after it asks for confirmation". — [GitLab docs: Planner Agent](https://docs.gitlab.com/user/duo_agent_platform/agents/foundational_agents/planner/)
- **Plane.** Work items carry State, Priority, Assignees, dates, Cycle and Modules. Plane's guidance: agents "can gather context and recommend a priority, but the decision must be made by the team". — [Plane blog: agentic workflows](https://plane.so/blog/how-modern-teams-run-agentic-workflows-in-plane), [Plane blog: agents live](https://plane.so/blog/agents-are-now-live-in-plane)

### Inferences
- Lighthouse's `prio_weight` combines three things in a way no candidate does:
  - a human-chosen milestone rank;
  - the transitive count of waiters;
  - exponential decay with distance.
- The nearest relatives each take a different route:
  - Archon: AI-assessed urgency and importance, then size.
  - Symphony and Beads: a priority enum, then age.
  - Kenn Forge: an LLM's free-form rank with a recipe.
- A five-level enum (urgent … none) is the industry default: Linear, Multica, Vibe Kanban, Plane, Beads and now GitHub issue fields. Lighthouse ranks *milestones*, not issues. That is a deliberate difference, close to Shape Up "bets".
- Kenn Forge worklists are the closest UX analogue to a "Priorities tab": a ranked list with sections and freshness. But the ranking is an agent's opinion at write time, not a derived, repeatable formula.

### Gaps
- Orchestrator.inc: I did not verify whether its "orchestrator agent" planning mode (LLM decomposition) orders the pieces. I only read the tracker-intake observer.
- Linear: I did not verify whether Linear Agent or Triage Intelligence sets priority in 2026. The docs page does not list it.
- GitHub repository boards: whether manual in-column ranking exists is not stated in the changelog.
- Gas Town: I did not read the Mayor's prompt to see how it chooses which beads go into a convoy.

## Q2. Do they handle dependencies, blockers and milestones when choosing next work?

### Takeaway
Blockers are widely respected as a *gate*, not a weight: Symphony, Beads, Multica, Vibe Kanban (data only), GitHub, GitLab Planner and Plane. Archon routes blocked items to a `blocked` stage. Milestones barely play a role in any open-source dispatcher's choice. Only Orca (through GitHub Projects fields) and the GitLab Planner (as an LLM input) even see them. Lighthouse is the only one where dependency depth and milestone rank *raise* an issue's weight.

### Cited Findings
- **Symphony.**
  - The adapter sets `dispatchable` for "provider-specific rules … such as assignment, board membership, or blocker semantics". — [SPEC.md §4.1.1](https://github.com/openai/symphony/blob/main/SPEC.md)
  - The Linear reference implementation blocks only issues in state `todo` that have a non-terminal blocker (`blocked_before_dispatch?`). — [elixir/lib/symphony_elixir/linear/client.ex](https://github.com/openai/symphony/blob/main/elixir/lib/symphony_elixir/linear/client.ex)
  - The spec has no milestone field, and the Elixir lib has no milestone or cycle code (grep). — [SPEC.md](https://github.com/openai/symphony/blob/main/SPEC.md)
- **Beads.**
  - "An issue is ready when ALL of its blocking dependencies are closed." — [docs/core-concepts/dependencies.md](https://github.com/gastownhall/beads/blob/main/docs/core-concepts/dependencies.md)
  - Hierarchy is through epics. Deferring a parent hides its children from `bd ready`. — [README.md](https://github.com/gastownhall/beads/blob/main/README.md)
  - Beads has no milestone concept of its own. Its GitHub sync pushes "blocks" dependencies as GitHub issue dependencies and epic links as sub-issues ("Additive — stale remote relationships are left untouched"). — [cmd/bd/github.go](https://github.com/gastownhall/beads/blob/main/cmd/bd/github.go)
- **Multica.**
  - Dependencies use `issue_dependency` with `blocks|blocked_by|related`. — [001_init.up.sql](https://github.com/multica-ai/multica/blob/main/server/migrations/001_init.up.sql)
  - "While unfinished blockers remain, assigning an agent or squad … does not start a run". Once every blocker is done or cancelled, "an agent or squad assignee starts automatically". — [issues.mdx](https://github.com/multica-ai/multica/blob/main/apps/docs/content/docs/issues.mdx)
  - Multica has no milestone object. Projects with a priority and sub-issue stages fill that role. — [projects.mdx](https://github.com/multica-ai/multica/blob/main/apps/docs/content/docs/projects.mdx)
- **Vibe Kanban.** The relationship types are `('blocking','related','has_duplicate')`. Nothing auto-dispatches, so blockers are informational. — [remote-projects.sql](https://github.com/BloopAI/vibe-kanban/blob/main/crates/remote/migrations/20260112000000_remote-projects.sql)
- **Archon.** Triage can return `BLOCKED` ("a prerequisite that has its own owner…"), with a `blocked_by` array. Build-pick has a `blocked.ts` revisit step ("The build queue's second look at a blocked item"). No milestone input was found. — [triage.md](https://github.com/coleam00/Archon/blob/main/.archon/workflows/sdlc/triage/commands/triage.md), [archon-triage-block.yaml](https://github.com/coleam00/Archon/blob/main/.archon/workflows/sdlc/triage/archon-triage-block.yaml), [sdlc/README.md](https://github.com/coleam00/Archon/blob/main/.archon/workflows/sdlc/README.md)
- **Kenn Forge.**
  - "Blocked by" exists only for PR stacks (`computeBlockedBy` in stack health). — [internal/server/pullapi/stack_health.go](https://github.com/kenn-io/forge/blob/main/internal/server/pullapi/stack_health.go)
  - A grep for "milestone" across `internal/**/*.go` finds a single hit. Issue dependencies and milestones are not part of the synced model, so a worklist recipe cannot filter on them.
- **Orchestrator.inc, T3 Code, Cyrus, Paseo.** No blocker or milestone logic was found in intake or triggers. — [observer.go](https://github.com/OrchestratorInc/agent-orchestrator/blob/main/backend/internal/observe/trackerintake/observer.go), [issue.ts](https://github.com/pingdotgg/t3code/blob/main/packages/contracts/src/issue.ts)
- **Cyrus with Plane.** The Plane integration reads "Sub-issues and blocked-by relations of Plane work items" as context. — [docs/PLANE.md](https://github.com/cyrusagents/cyrus/blob/main/docs/PLANE.md)
- **Orca.** It reads GitHub Projects `MILESTONE` and `ITERATION` field types and the view's sort and group, so a Projects view sorted by milestone or iteration shows that way. — [project-types.ts](https://github.com/stablyai/orca/blob/main/src/shared/github/projects/project-types.ts)
- **GitHub.**
  - Issue dependencies are GA since 2025-08. A blocked issue shows a "Blocked" icon, and `is:blocked` filters work. — [GitHub docs: creating issue dependencies](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/creating-issue-dependencies), [REST issue-dependencies](https://docs.github.com/en/rest/issues/issue-dependencies)
  - No source states that Copilot or an agent refuses or reorders work based on blockers or priority.
- **GitLab Planner.** It identifies "blocked work and understanding relationships between items" and can set blocks and blocked-by links. — [GitLab Planner docs](https://docs.gitlab.com/user/duo_agent_platform/agents/foundational_agents/planner/)

### Inferences
- The industry pattern is "blocked ⇒ not dispatchable". It is not "many waiters ⇒ more important". Lighthouse's waiter-weighted bottleneck ranking (the 2^(k-1) term) appears to be unique among these candidates.
- Milestone order as a ranking input is absent from every open-source dispatcher. Most have no milestone object at all; Multica and Plane use projects, modules or cycles instead.

### Gaps
- Whether GitHub's Copilot automations (Universe 2026) can be configured to pick "the next Todo by Priority" from a repository board is not documented in the sources I read.
- The Plane Agents trigger configuration (whether an agent can pull from a cycle by priority) is not verified from primary docs.

## Q3. Where does priority state live: forge or a private DB? Can it be exported or set via an API?

### Takeaway
Only lighthouse, Orca (GitHub Projects), Symphony and Cyrus (Linear), and GitHub and GitLab natively keep priority in the tracker of record. Every board-centric tool keeps its own DB:

| Tool | Where priority lives |
|---|---|
| Multica | Postgres |
| Vibe Kanban | Postgres of a self-hosted "cloud" |
| Archon | Its state store |
| Kenn Forge | SQLite |
| Beads | Dolt |
| OpenHands Kanban | JSON files |

Most expose an API or MCP to *set* that state. Only Beads syncs priority back to the forge, as labels.

### Cited Findings
- **Kenn Forge.**
  - Worklists live in local SQLite tables `forge_worklists` (title, recipe, created_by, workspace_id) and `forge_worklist_items` (position, score, section, note, caveat, snapshot columns, handled_at). — [internal/db/migrations/000070_worklists.up.sql](https://github.com/kenn-io/forge/blob/main/internal/db/migrations/000070_worklists.up.sql)
  - Settable through the MCP tool `kenn_forge_put_worklist` ("Pass `worklist_id` to replace an existing list") and HTTP `/worklists...`. "None of these tools call provider APIs." — [kenn-forge-mcp.md](https://github.com/kenn-io/forge/blob/main/docs/kenn-forge-mcp.md)
  - Export and sharing go through `kenn://` and `/worklists/import#v1...` links. "Handled marks stay with your copy and are not part of the link." — [worklists.md](https://github.com/kenn-io/forge/blob/main/docs/workflows/worklists.md)
- **Symphony.** It is read-only toward the tracker for ordering. Priority, state and blockers live in Linear (`tracker.kind: linear`); Symphony keeps only in-memory claims and retries. — [SPEC.md](https://github.com/openai/symphony/blob/main/SPEC.md)
- **Beads.**
  - Storage is a Dolt DB in `.beads/`. Sync runs through `bd dolt push/pull` against `refs/dolt/data` on the git remote, and `.beads/issues.jsonl` is an export. — [README.md](https://github.com/gastownhall/beads/blob/main/README.md)
  - GitHub, GitLab, Jira and Linear sync commands exist (`cmd/bd/github.go`, `gitlab.go`, `jira.go`, `linear.go`).
  - GitHub priority maps through labels: "GitHub uses label-based priority (string), not numeric". Labels look like `priority::high`. — [internal/github/fieldmapper.go](https://github.com/gastownhall/beads/blob/main/internal/github/fieldmapper.go), [internal/github/types.go](https://github.com/gastownhall/beads/blob/main/internal/github/types.go)
  - Linear maps through `linear.priority_map.*`. — [CLI_REFERENCE.md](https://github.com/gastownhall/beads/blob/main/docs/CLI_REFERENCE.md)
- **Multica.**
  - Postgres (`issue`, `issue_dependency`, `agent_task_queue`). — [001_init.up.sql](https://github.com/multica-ai/multica/blob/main/server/migrations/001_init.up.sql)
  - "Multica does not import from or sync with Linear or Jira, so decide which system owns each issue." — [compare/linear-jira.mdx](https://github.com/multica-ai/multica/blob/main/apps/docs/content/docs/compare/linear-jira.mdx)
  - The forge integration only links PRs to Multica issues by identifier (`MUL-123`) and moves the issue's status on merge. Forge issues are not imported. — [github-integration.mdx](https://github.com/multica-ai/multica/blob/main/apps/docs/content/docs/github-integration.mdx), [vcs-integration.mdx](https://github.com/multica-ai/multica/blob/main/apps/docs/content/docs/vcs-integration.mdx)
  - A CLI exists (`multica issue list --blocked`). — [issues.mdx](https://github.com/multica-ai/multica/blob/main/apps/docs/content/docs/issues.mdx)
- **Vibe Kanban.**
  - Issues, priority, sort_order and relationships live in the remote crate's Postgres, which needs a self-hosted cloud server. — [issue-management.mdx](https://github.com/BloopAI/vibe-kanban/blob/main/docs/issue-management.mdx)
  - The MCP tools `create_issue`/`update_issue` accept `priority`; `list_issue_priorities` returns urgent, high, medium, low; `create_issue_relationship` also exists. These "work only when Vibe Kanban is connected to a self-hosted cloud". — [docs/integrations/vibe-kanban-mcp-server.mdx](https://github.com/BloopAI/vibe-kanban/blob/main/docs/integrations/vibe-kanban-mcp-server.mdx)
  - The remote crate has an export route (`crates/remote/src/routes/export.rs`).
- **Archon.**
  - Work items (`archon state get work/42`) hold `facts.triage` (urgency, importance, size, complexity) and the queue statuses. — [sdlc/README.md](https://github.com/coleam00/Archon/blob/main/.archon/workflows/sdlc/README.md)
  - Only type and size become forge labels: "Of triage's five fields only type and size become labels, the two a person filters by; complexity, importance and urgency stay in the verdict." — [.shared/labels.ts](https://github.com/coleam00/Archon/blob/main/.archon/workflows/sdlc/.shared/labels.ts)
  - Work orders are state documents `work-order/<id>`. — [.shared/order.ts](https://github.com/coleam00/Archon/blob/main/.archon/workflows/sdlc/.shared/order.ts)
  - The engine DB is SQLite or Postgres (earlier note `alternatieven_orkestratie.md`).
- **OpenHands Kanban Manager.** "There is no database and no backend process." The store is JSON (`index.json`, `workspaces/<id>/tickets/<tid>/ticket.json`) on the Agent Server filesystem. — [kanban-manager README](https://github.com/OpenHands/extensions/blob/main/apps/kanban-manager/README.md)
- **Orca.** Priority and order stay in GitHub Projects v2. A drag "writes the card's status field back to the project". Linear and Jira are alternative task sources. — [review/github.mdx](https://github.com/stablyai/orca/blob/main/docs/site/content/docs/review/github.mdx)
- **T3 Code.** It holds no priority state. Saved PR views are "stored per device". — [docs/user/source-control.md](https://github.com/pingdotgg/t3code/blob/main/docs/user/source-control.md)
- **GitHub.**
  - Priority is now a first-class issue field with REST read and write (`/issues/{n}/issue-field-values`) and MCP. — [REST issue-field-values](https://docs.github.com/en/rest/issues/issue-field-values), [changelog 2026-07-02](https://github.blog/changelog/2026-07-02-issue-fields-are-now-generally-available)
  - Status is settable via GraphQL, REST and MCP. — [changelog 2026-11-23](https://blog.github.com/changelog/2026-11-23-issue-statuses-and-repository-boards-are-in-public-preview/)
- **Linear.** `priority`, `sortOrder` and `prioritySortOrder` are GraphQL fields, so an external layer can set the order. — [Linear schema](https://github.com/pingdotgg/t3code/blob/main/packages/issue-tracker-linear/schema/linear.graphql.ts)
- **Plane.** The public API covers work items, cycles, modules, labels and states. — third-party listing [jentic.com](https://jentic.com/apis/plane.so/plane.md); primary docs not verified.

### Inferences
- Two families:
  - **Tracker-of-record tools:** Symphony, Cyrus, Orca, T3 Code, Orchestrator.inc intake, and lighthouse. They read priority and order from the forge or Linear and keep at most runtime claims locally.
  - **Backlog-owning tools:** Multica, Vibe Kanban, Beads/Gas Town, the OpenHands Kanban Manager and Archon (the triage verdict). They keep priority in their own store. Of these, only Beads pushes a projection back to the forge, as labels and dependency links.
- Kenn Forge sits in between. Its *data* is a forge mirror, but the *ranking* is private SQLite state, shareable only as a Forge link.
- The GitHub issue-field Priority (REST-writable) and issue statuses (Nov 2026) now give an open, forge-native place for per-issue priority and Backlog/Todo/In progress status. This overlaps with lighthouse's board-status and label conventions.

### Gaps
- Whether GitHub issue fields and issue statuses are available on user-owned repos is not confirmed by a primary source. The REST `/user/issue-fields` endpoint exists, but the GA announcement for personal accounts was seen only on a secondary site.
- The Multica public REST API surface for setting `position`/`priority` was not read. A CLI and MCP skill exist, but I did not verify their parameters.
- The format of Vibe Kanban's export route was not read.

## Q4. Could lighthouse's priority model sit on top (lighthouse sets the order, the tool executes), or does the tool want to own the backlog? Lock-in assessment.

### Takeaway
The easiest executors to drive with lighthouse's order are Symphony, through its spec, and Kenn Forge, through `put_worklist`. Symphony needs a GitHub adapter that maps `prio_weight` to `priority` and blockers to `dispatchable`. Kenn Forge takes a lighthouse-computed ranking as a worklist with a recipe and freshness, but it is a view, not a dispatcher. Orca, Cyrus, T3 Code and Orchestrator.inc execute whatever is assigned, labelled or triggered, so lighthouse controls order by *when* it assigns or labels. Multica, Vibe Kanban, Beads/Gas Town and the OpenHands Kanban Manager want to own the backlog: using them for prioritization means a second source of truth. Archon is self-contained: its AI triage order competes with lighthouse's unless `orders_only` work orders are used.

### Cited Findings
- **Symphony** says adapter-specific rules belong in the adapter: "Provider-specific routing/blocker/assignment rules become explicit `dispatchable`". The reference supports only `tracker.kind: linear`, but the spec is the product ("have an agent build your own from the spec"). — [SPEC.md](https://github.com/openai/symphony/blob/main/SPEC.md), [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony/)
- **Kenn Forge.** The MCP is designed for agents to write ranked lists (`kenn_forge_put_worklist`; "copy its identity from a Forge read"). Items must already be synced by Forge. — [kenn-forge-mcp.md](https://github.com/kenn-io/forge/blob/main/docs/kenn-forge-mcp.md)
- **Orchestrator.inc** intake filters on open state, assignee and one label, and spawns per issue. — [observer.go](https://github.com/OrchestratorInc/agent-orchestrator/blob/main/backend/internal/observe/trackerintake/observer.go)
- **Cyrus** acts on assignment or delegation. — [README](https://github.com/cyrusagents/cyrus/blob/main/README.md)
- **Orca Bots** act on a Linear label (`bot:scout`), GitHub events or schedules. — [bots/index.mdx](https://github.com/stablyai/orca/blob/main/docs/site/content/docs/bots/index.mdx)
- **T3 Code** workflows fire only on *new* issues or PRs. — [workflows.md](https://github.com/pingdotgg/t3code/blob/main/docs/user/workflows.md)
- **Archon.** `orders_only` makes "the build queue claim only members of an open order". The order is approved by an operator and stored in Archon state. Within the allowed set, `PICKUP_ORDER` (urgency, importance, size, age) still decides. — [.shared/order.ts](https://github.com/coleam00/Archon/blob/main/.archon/workflows/sdlc/.shared/order.ts), [.shared/workitem.ts](https://github.com/coleam00/Archon/blob/main/.archon/workflows/sdlc/.shared/workitem.ts)
- **Multica** positions itself beside Linear and Jira: "Keep roadmaps and cross-team planning in Linear or Jira. Create the engineering issues meant for agents in a Multica project". There is no sync. — [compare/linear-jira.mdx](https://github.com/multica-ai/multica/blob/main/apps/docs/content/docs/compare/linear-jira.mdx)
- **Vibe Kanban** issue management depends on a self-hosted cloud after the hosted service ended; remote issues were deleted 30 days after shutdown. — [issue-management.mdx](https://github.com/BloopAI/vibe-kanban/blob/main/docs/issue-management.mdx), [Vibe Kanban shutdown](https://vibekanban.com/blog/shutdown)
- **Beads/Gas Town** replace the forge tracker with a Dolt ledger and sync priority to GitHub only as `priority::*` labels. — [beads README](https://github.com/gastownhall/beads/blob/main/README.md), [internal/github/fieldmapper.go](https://github.com/gastownhall/beads/blob/main/internal/github/fieldmapper.go)
- **GitHub.** Assigning an agent moves an issue to In progress, and status changes can trigger Copilot automations. The forge itself now offers the status-driven dispatch hook. — [changelog 2026-11-23](https://blog.github.com/changelog/2026-11-23-issue-statuses-and-repository-boards-are-in-public-preview/)
- **GitLab Planner** writes labels, milestones and blocking links back to GitLab work items after confirmation, so the forge stays the source of truth. — [GitLab Planner docs](https://docs.gitlab.com/user/duo_agent_platform/agents/foundational_agents/planner/)

### Inferences

Fit and lock-in per tool (my assessment from the findings above):

| Tool | Priority view? | Weighting | Deps / milestones in choice | Where state lives | Can lighthouse set the order? | Lock-in |
|---|---|---|---|---|---|---|
| Kenn Forge | Yes (worklists) | Agent rank + score 1–10 | Deps: PR stacks only; milestones: no | Local SQLite | Yes, `put_worklist` via MCP or HTTP | Low-medium: a view, and the forge stays the source |
| Symphony | No UI ranking; dispatch sort | Tracker priority, then age | Blockers gate (Todo only); milestones: no | Linear (tracker) | Yes, if an adapter maps `prio_weight` to `priority` | Low (spec), but Linear-only today |
| Beads / Gas Town | `bd ready` | P0–P4, hybrid recency/age | Blockers gate; epics; milestones: no | Dolt in git refs | Via `bd update --priority` | High: replaces the forge tracker |
| Archon | Implicit queue | AI urgency/importance/size, then age | Triage `BLOCKED`; milestones: no | Archon state DB | Partly (`orders_only`) | Medium-high: own work-item model |
| Multica | Board, manual position | Enum + manual position | Blockers gate, stages; projects instead of milestones | Postgres | Via API/CLI into *its* issues | High: separate backlog, no forge import |
| Vibe Kanban | Board, manual sort | Enum + manual sort_order | Blocking relation stored; no auto-dispatch | Self-hosted Postgres | Via MCP into *its* issues | High, with a fragile vendor |
| OpenHands Kanban Mgr | Board, reorder | Manual + LLM manager | Not found | JSON files | Write JSON files | Medium (beta extension) |
| Orchestrator.inc | Lifecycle lanes | None (FIFO) | No | Forge issues + own SQLite | By label or assignee timing | Low for the backlog |
| Orca | GitHub Projects view | Project sort/fields | Projects fields | GitHub Projects (forge) | Yes: write Projects fields | Low (forge-native) |
| T3 Code | No | updated/created | No | None | Only by creating issues | Low |
| Cyrus | No | Human assignment | Plane blockers as context | Linear/GitHub | By assigning | Low (Linear-first) |
| Paseo | No | — | — | — | — | None |
| Linear / Plane | Yes | Enum + manual sortOrder; AI suggestions | Blocking relations, projects/cycles | Vendor SaaS (Plane self-hostable) | Via API | High: tracker replacement |
| GitHub issue fields/statuses | Repository boards | Priority field (enum) | `is:blocked` filter; milestones | Forge | Via REST/GraphQL/MCP | None (it *is* the forge) |
| GitLab Planner | LLM ranking | RICE/MoSCoW/WSJF on request | Reads/writes blocking + milestones | Forge | Is itself an agent | Low (forge-native) |

Conclusions:

- Lighthouse's design choice, rank on the forge with a derived weight, is in the minority among open-source tools. It aligns with where the forges themselves moved in 2026: GitHub issue fields and statuses, and the GitLab Planner.
- No open-source tool forces lighthouse to give up the forge as the source of truth if lighthouse treats it as an *executor*. Lock-in only appears when a tool's own board becomes where priority is decided: Multica, Vibe Kanban, Beads, Archon triage.
- Kenn Forge worklists fit lighthouse's model. `prio_weight` order becomes the worklist rank. Sections can be the Status columns or milestones; notes can be `waits on <nr>`. The recipe can say "lighthouse prio_weight at <time>". Forge's freshness tracking then adds what lighthouse's Priorities tab lacks, "changed since ranked". The ranking stays private to one Forge install, which is not a forge-open artifact.
- A Symphony-style adapter on GitHub could take `priority` = a bucketed `prio_weight` and `dispatchable` = no open blockers and not `needs_mind`. That reproduces lighthouse's tick semantics only coarsely: Symphony honours only buckets 1..4, then age.
- Candidate follow-up for lighthouse: whether to mirror the milestone rank or the issue-level weight into GitHub's native Priority issue field. That would let Copilot, Orca and others see it without reading `Priority: N` from milestone descriptions. GitLab has no equivalent enum (weight is a number; Premium for blocking links), so the description line stays the portable carrier.

### Gaps
- I did not test any of these tools against a live lighthouse repo. Fit statements are inferred from code and docs.
- No primary source on GitHub Agent HQ / Mission Control choosing work by Priority field or board order.
- Whether Kenn Forge plans to sync issue dependencies or milestones is not stated in docs or changelog up to v0.11.0 (2026-12-08).
