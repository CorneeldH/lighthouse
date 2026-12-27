# Lighthouse: strategy, positioning and current capabilities (for mapping against JetBrains DevEco 2026)

All paths are relative to the repo root (worktree `fix-onderzoek-jetbrains`, HEAD `4c9dbb4f5`, tags up to `v0.29.0-dev.83`). Milestone texts were read live with `gh api repos/CorneeldH/lighthouse/milestones` on 2026-12-20. Dutch domain terms are kept as they are (traject, stand, rem, werkplek, niveau/level, uitgangspunt, Bewust niet).

## Q1. Stated strategy, vision, target user and product positioning

### Takeaway
Lighthouse is one Go binary (CLI + hooks + skills + web UI) that installs a deterministic "development chain from issue to green PR" into a repo, for AI coding agents (Claude Code first). Its strategy (Rumelt-style) says code is no longer the bottleneck. The bottlenecks are intent, taste, context, attention and telemetry. Lighthouse makes those explicit and builds trust on measured, deterministic evidence, so the chain can run through to the merge unattended. The audiences come in this order: the author (Corneel), a befriended developer, colleagues at CEDA, then everyone.

### Cited Findings
- README positioning: "the development chain from issue to green pull request, built as one Go binary with a web UI. It runs the controller, hooks, test gate, adversarial review, handoff and usage-window logic…". It starts as the author's own tooling (home server, one repo, GitHub), with "a second user, a developer with a laptop and a local server" next. — [README.md](../../../../../README.md)
- Status: it is usable without the controller. `lighthouse init` installs skills and hooks with worktrees, a test gate before every commit, PR bodies with evidence and, with `codex`, adversarial reviews. `lighthouse serve` is "in early development". — [README.md](../../../../../README.md); [docs/getting-started.md](../../../../../docs/getting-started.md)
- Licence: FSL-1.1-ALv2, "Source-available, not OSI open source". Each release becomes Apache-2.0 after two years. Use inside your own organisation is allowed; a "Competing Use" is not; a commercial licence is available. — [README.md](../../../../../README.md)
- **Diagnosis** (strategy): "Agents schrijven de code" (agents write the code). What limits an engineer with agents is not the code but **intent**, **taste**, **context**, **aandacht** (attention: main points first, zoom in where needed) and **telemetrie** ("meten hoe modellen en harnesses worden ingezet, om dat te optimaliseren"). "Wie taste kan uitleggen en in de keten vastlegt, kan op het proces vertrouwen." — [docs/developer/strategie.md](../../../../../docs/developer/strategie.md)
- **Voor wie** (in order): 1. Corneel, 2. a befriended developer, 3. colleagues at CEDA, 4. everyone. — [docs/developer/strategie.md](../../../../../docs/developer/strategie.md)
- **Leidend beleid** (guiding policy):
  - build trust on measured, deterministic evidence so the chain runs to the merge;
  - the human keeps instructions, configuration and promotion;
  - the issue on the forge is the shared state (board, labels, comments), not a separate administration;
  - "Lighthouse levert het vermogen, elke repo past het toe" (lighthouse supplies the capability; each repo applies it).
  — [docs/developer/strategie.md](../../../../../docs/developer/strategie.md)
- Roadmap = the milestones in their ranked order on the forge. There is deliberately no roadmap document (meta/N2). — [docs/developer/strategie.md](../../../../../docs/developer/strategie.md); [docs/developer/areas/meta.md](../../../../../docs/developer/areas/meta.md)
- **Uitgangspunten** (tenets, "X boven Y", in order of precedence):
  - A: the human sets intent and taste, the chain does the rest on evidence, over "the human as ritual approver";
  - B: the purpose of a practice over its human form ("lighthouse is AI-native");
  - C: a loud "could not check" over silent green;
  - D: a check over a judgement or a reminder;
  - E: one source over a copy that can drift;
  - I: one owner per mutable resource;
  - H: every action as a CLI command (an agent operates lighthouse through the terminal);
  - F: overview first;
  - G: few parts that demonstrably add something, over more machinery ("elk onderdeel kost context, tokens en uitleg").
  — [docs/developer/uitgangspunten.md](../../../../../docs/developer/uitgangspunten.md)
- Website tagline: "Skills, hooks and gates that keep your AI coding agent on one chain, from issue to merged pull request." The "Why lighthouse?" list:
  - issues are the source of truth ("you never get locked into one system");
  - route-issue picks how much of the Superpowers process a job needs;
  - "Reviews where mistakes are cheapest. An agent of another model family reviews the spec, the plan and the finished work";
  - "A factory around the skills";
  - "Best practice that stays flexible";
  - "Slower for the machine, faster for you. The checks cost agent time. They save your time: less to review, and less to repair afterwards."
  — [docs/site/index.html](../../../../../docs/site/index.html)
- Website "Who it is for": "A developer with a GitHub repository and Claude Code. Codex and OpenCode read AGENTS.md too, but the hooks do not run there." Linux is tested; on macOS the CLI runs but the hooks are not tested yet; on Windows, use WSL. — [docs/site/index.html](../../../../../docs/site/index.html)
- Architecture: one binary carries its packs. `init` copies skills, hooks, workflows and a managed `AGENTS.md` block into a repo and records them in a manifest. Every gate is Go code behind `lighthouse hook <name>`. On a controller host, `lighthouse tick` decides per repo which runs to start, resume, merge or give back, within the usage brake. `serve` shows the same state from one SQLite DB. There are eight areas: core, dispatcher, init, meta, packs, product, server, usage. — [docs/architecture/README.md](../../../../../docs/architecture/README.md)
- Product area crux: "Iemand die niet Corneel is, installeert lighthouse zonder hulp en landt een PR." Installation goes through an agent with one guide. "Een andere opzet telt pas als iemand anders er een echt issue mee tot een PR brengt." — [docs/developer/areas/product.md](../../../../../docs/developer/areas/product.md)
- Milestone *Gebruikerstest* (#21, open): "Niemand anders dan Corneel heeft het nog gebruikt." The second user has GitHub, a Windows laptop, a Linux server and no kenn-forge. "Claude Code is voor nu noodzakelijk: alleen daar draaien de hooks." — [milestone 21](https://github.com/CorneeldH/lighthouse/milestone/21)
- Positioning against competitors (own research): workplace features (worktree per task, agent start, CI feedback, board) are commodity. Lighthouse differentiates "in de harness en in het bewijs": blocking hooks with canaries, evidence-table PR bodies, merge on the measured SHA, cross-model-family review, a usage brake, trajectory telemetry. "Geen concurrent bundelt dat." — [docs/developer/research/2026-12-09-agentwerkplekken-en-lighthouse-strategie.md](../../../../../docs/developer/research/2026-12-09-agentwerkplekken-en-lighthouse-strategie.md)
- Positioning against Yegge: lighthouse deliberately sells the *mechanical layer* (merge queue, CI, review, gates) as the product. Yegge says you should build that yourself in an afternoon. The bespoke "entourage" (doctrine, roles, own skills, `AGENTS.md`, `lighthouse.toml`) stays with the repo. Rules must survive a model generation, "daarom zijn ze Go-code met een canary, en geen proza". — [docs/developer/research/2026-12-19-yegge-lessen.md](../../../../../docs/developer/research/2026-12-19-yegge-lessen.md)
- A three-layer split for organisations:
  1. taste and intent stay with the organisation;
  2. open-source building blocks do the heavy mechanical work;
  3. "Lighthouse en lighthouse enterprise" make them usable and measurable (decision points, measuring loop, policy layer). "Lighthouse enterprise kan dat als dienst hosten."
  — [docs/developer/research/2026-12-19-yegge-lessen.md](../../../../../docs/developer/research/2026-12-19-yegge-lessen.md)
- Telemetry positioning: "Lighthouse meet de keten, anderen de aanroep". Others count per LLM call, session, developer or PR. Lighthouse counts per **traject** (one issue, from spec and plan through merge to 7 days after) and compares per chain component. — [docs/developer/research/2026-12-10-kwaliteitstelemetrie-coding-agents.md](../../../../../docs/developer/research/2026-12-10-kwaliteitstelemetrie-coding-agents.md)

### Inferences
- Lighthouse is a governance and verification layer around the agent, not an agent or IDE. Its core bet matches the survey's "specs + ways to verify" and "review burden" themes. It answers them with mechanical gates and evidence instead of more human review.
- The audience is explicitly N=1 now, then small circles (a friend, CEDA). Organisation-level features are a named next step (policy layer, "lighthouse enterprise"), not a current capability.

### Gaps
- No market-sizing or user-research documents exist. Validation by a second user is still open (milestone 21).
- The "faster for you" claim on the website is not backed by any measurement in the repo (see Q5).

## Q2. What lighthouse already does for each survey theme

### Takeaway
Lighthouse has concrete, shipped mechanisms for themes (a) guideline files, (b) specs and verification, (c) reviewing AI output and (e) security, cost and governance. For (d) code ownership, (f) organisational adoption and (g) ROI it has partial mechanisms or open milestones. For (h) multi-harness it is deliberately narrow: Claude Code enforces, Codex reviews, OpenCode reads `AGENTS.md`. There is nothing for Cursor, Copilot or JetBrains. For (j) languages it ships Go/Python/Node(TS)/Shell/PowerShell/Expo packs, and no Rust pack.

### Cited Findings

**(a) Agent guideline files (AGENTS.md/CLAUDE.md)**
- Model: one instruction file for every harness, `AGENTS.md`. `CLAUDE.md` only imports `@AGENTS.md` and adds Claude-only facts (the hooks). "never duplicate a rule between the two". — [AGENTS.md](../../../../../AGENTS.md); [CLAUDE.md](../../../../../CLAUDE.md)
- `init` writes managed blocks between `<!-- lighthouse:begin <pkg> -->` / `<!-- lighthouse:end <pkg> -->`. "Text outside the markers belongs to the project and is never touched." — `internal/agentsmd/agentsmd.go`; init policy: "Lighthouse schrijft nooit zonder akkoord in `AGENTS.md` of `CLAUDE.md` van een projectrepo" — [docs/developer/areas/init.md](../../../../../docs/developer/areas/init.md)
- `lighthouse check-instructions` (`internal/checkinstr`) runs deterministic checks on the instruction layer, among them:
  - the `.claude/skills` and `.agents/skills` mirror;
  - overlap between skill descriptions (shared trigger words);
  - hook enumerations against the pack;
  - word counts.

  Outcomes are ok/FAIL/SKIPPED, and COULD NOT CHECK exits 3. — `internal/checkinstr/run.go`, `internal/checkinstr/overlap.go`, `internal/checkinstr/mirror.go`
- `lighthouse agent-audit` / skill `audit-agent-config`: inventories all agentic config (hooks, permissions, skills, commands, agents, rules, MCP servers) with its source, plus conflicts and overlap with lighthouse hooks. It runs after the first `init`. — [docs/agent-audit.md](../../../../../docs/agent-audit.md); `internal/agentaudit/inventory.go`
- Skill `place-instruction`: decides on which layer a new instruction belongs (CLAUDE.md/AGENTS.md, a path-scoped rule, a skill, or a hook), with a pairing rule ("no hook without a counterpart"). — `pack/core/skills/place-instruction/SKILL.md`
- Meta policy: an instruction rule stays only with a *toetssteen* (touchstone): a hook that carries it, a fact the model cannot derive, or a recent error. — [docs/developer/areas/meta.md](../../../../../docs/developer/areas/meta.md). meta/N1: no direction or status in always-loaded context (`AGENTS.md`, `CLAUDE.md`). — same file
- Harness memory is rejected as a rule carrier. `memory-gate` blocks writes into Claude Code auto-memory; skill `migrate-memory` moves existing memory files into the repo. — [AGENTS.md](../../../../../AGENTS.md); [CLAUDE.md](../../../../../CLAUDE.md); [docs/developer/areas/meta.md](../../../../../docs/developer/areas/meta.md) (N4); `pack/core/skills/migrate-memory/SKILL.md`
- `reflect` scheduled job and skill: turns recurring review findings into lessons, each with exactly one destination (test/lint, hook, instruction or area doc), published as a decision issue. — `pack/core/skills/reflect/SKILL.md`; [docs/architecture/dispatcher.md](../../../../../docs/architecture/dispatcher.md)
- A known gap, from the Yegge research: lighthouse has the "add" side of rules but no fixed pruning step. Proposal: a scheduled pruning round with a decision issue. — [docs/developer/research/2026-12-19-yegge-lessen.md](../../../../../docs/developer/research/2026-12-19-yegge-lessen.md)
- Optional direction documents (strategy, tenets, areas) that skills read to judge fit, with `lighthouse direction check` and `direction refs`. — [docs/richting.md](../../../../../docs/richting.md)

**(b) Giving agents specs and ways to verify their work**
- The chain: `start-issue` → `route-issue` (five gates pick how much process: a known recipe, a bug, design depth) → spec → `review-spec` → plan → `review-plan` → execution (Superpowers SDD or native) → `write-pr` → `close-issue`. — [docs/levels.md](../../../../../docs/levels.md); [docs/architecture/core.md](../../../../../docs/architecture/core.md); [docs/site/index.html](../../../../../docs/site/index.html)
- Spec and plan are gitignored work files. `post-artefact` posts them as a version chain of comments in the issue; `post-artefact fetch` restores them (trusted authors only). What stays goes to `docs/architecture/<area>.md` in the same PR. — [docs/architecture/core.md](../../../../../docs/architecture/core.md); [AGENTS.md](../../../../../AGENTS.md)
- PR bodies need `Closes #N` with an `### Evidence #N` table (`AC | Command | Result`, one row per acceptance criterion), `Refs #N — <reason>`, or `No issue: <reason>`. This is enforced by `pr-create-gate` (`internal/prbody`). Evidence rows run through an allowlist runner (`internal/evidence`: no shell, 4 MiB output cap, deadline). UI criteria can use screenshot evidence on an orphan branch. — `internal/prbody/form.go`; `internal/evidence/split.go`; [docs/architecture/core.md](../../../../../docs/architecture/core.md)
- `commit-test-gate` runs `[test_gate] command` on the files of each commit. `--no-verify` is blocked everywhere (`no-verify-check`). Red is fixed in a new commit. — [CLAUDE.md](../../../../../CLAUDE.md); [docs/developer/areas/core.md](../../../../../docs/developer/areas/core.md)
- Gate integrity:
  - every blocking rule has a canary that proves the gate catches it (`internal/canary`);
  - a gate that cannot check says `COULD NOT CHECK`, never silent green;
  - contract tests on the skill text (`internal/packcontract`).
  — [docs/developer/areas/core.md](../../../../../docs/developer/areas/core.md); [docs/architecture/core.md](../../../../../docs/architecture/core.md)
- `close-issue` entry C re-checks the evidence after the merge and reopens the issue if it does not hold. A reopen within 7 days counts as recovery in telemetry. — [docs/install.md](../../../../../docs/install.md) (Herstel na merge)
- Acceptance criteria must describe a measurable result (#890). — git log `docs(skills): acceptatiecriteria beschrijven een meetbaar resultaat [#890] (#930)`
- Every PR that refs an issue carries a `Docs` row (`lighthouse architecture affected`): it fails while a touched area has no doc change. — [docs/architecture/core.md](../../../../../docs/architecture/core.md)
- Parked milestone *Contract per onderdeel* (#20): explore regenerating code from per-component contracts (intent, numbered obligations, tests), via a flinch trial. "Er is geen gepubliceerd resultaat dat regeneratie betere code geeft." — [milestone 20](https://github.com/CorneeldH/lighthouse/milestone/20)

**(c) Reviewing and correcting AI output; reluctance to delegate debugging and code review**
- Tenet A explicitly rejects "de mens als ritueel goedkeurder": "een goedkeuring die de uitkomst niet verandert, kost aandacht en levert niets." Trust is per kind of change and can be revoked. — [docs/developer/uitgangspunten.md](../../../../../docs/developer/uitgangspunten.md)
- Review is delegated to machines in layers:
  - **Codex** (another model family) does adversarial review of the spec and the plan (`review-spec`, `review-plan`; `internal/review`; on only at the `strict` level);
  - **roborev** does a local review of the diff before `gh pr create` (`internal/roborev`, with a security review when sensitive paths are touched).
  — [docs/getting-started.md](../../../../../docs/getting-started.md); [docs/levels.md](../../../../../docs/levels.md); [docs/architecture/core.md](../../../../../docs/architecture/core.md)
- In the controller, "groen merget zichzelf" (green merges itself): the tick merges deterministically on the measured SHA, and no session holds merge rights (#294). — [docs/architecture/dispatcher.md](../../../../../docs/architecture/dispatcher.md); [docs/developer/areas/dispatcher.md](../../../../../docs/developer/areas/dispatcher.md); [docs/developer/research/2026-12-19-lore-lessen.md](../../../../../docs/developer/research/2026-12-19-lore-lessen.md)
- The Yegge research rejects "the end of human review" ("the proof is always in human, human proof") and keeps human-in-the-loop for decisions and promotion. — [docs/developer/research/2026-12-19-yegge-lessen.md](../../../../../docs/developer/research/2026-12-19-yegge-lessen.md)
- Debugging is delegated with structure:
  - skill `fix-pr` repairs red PRs; it separates red from the environment from red from the code (#933), and handles unprocessed roborev findings;
  - `lighthouse red-cause`;
  - a scheduled job `dependabot-repair`;
  - milestone *Herstel* (closed 2026-12-19): "rood en open criteria zonder extra mensronde".
  — `pack/core/skills/fix-pr`; [docs/architecture/dispatcher.md](../../../../../docs/architecture/dispatcher.md); closed milestone list via gh
- Human attention is a stated constraint. Questions to the human are `🤖 Vraag` comments with a recommended answer. The UI milestone *Serve als werkblad* (#31) gathers "Doen" and "Denken" stacks for what waits on the human. The Yegge research proposes an "aandachtsbudget" (attention budget) as an extra brake reason. — [milestone 31](https://github.com/CorneeldH/lighthouse/milestone/31); [docs/developer/research/2026-12-19-yegge-lessen.md](../../../../../docs/developer/research/2026-12-19-yegge-lessen.md)
- Recommended-answer measurement: #877 measured once from transcripts that "de aanbevolen optie won 71 van de 100 deelvragen". — [docs/developer/research/2026-12-19-yegge-lessen.md](../../../../../docs/developer/research/2026-12-19-yegge-lessen.md)
- Milestone *Bewezen waarde* (#29): "Agents zijn ideale cargo-cultisten: ze vullen elke vorm foutloos in". Plans:
  - log-stand sensors for weakened tests, loosened thresholds and `fix:` commits without a test;
  - a "kokosnootaudit" (coconut audit) per gate;
  - mutation tests.
  — [milestone 29](https://github.com/CorneeldH/lighthouse/milestone/29)

**(d) Loss of code ownership / understanding**
- The research doc on a shared system picture cites the Anthropic RCT (50% vs 67% comprehension, n=52) and METR (19% slower, while developers believed they were 20% faster). It notes team-level loss is "aannemelijk maar niet aangetoond" (plausible but not shown). — [docs/developer/research/2026-12-11-gedeeld-systeembeeld-bij-agentteams.md](../../../../../docs/developer/research/2026-12-11-gedeeld-systeembeeld-bij-agentteams.md)
- Mechanisms that keep shared understanding:
  - living architecture docs per area, updated in the same PR and enforced by the `Docs` evidence row (milestone *Levende docs*, closed 2026-12-20);
  - `lighthouse architecture generate` derives an area graph from `go list`, and CI fails on drift;
  - maps and a system catalogue (`lighthouse map`, website maps 1–6);
  - a glossary (`docs/woordenlijst.md`) seeded into adopting repos;
  - periodic design metrics (duplication, import layers, change amplification, hotspots) as score records;
  - an `architecture-scan` job.
  — [docs/architecture/README.md](../../../../../docs/architecture/README.md); [docs/architecture/factory.md](../../../../../docs/architecture/factory.md); [docs/install.md](../../../../../docs/install.md) (Ontwerpmetingen); [docs/levels.md](../../../../../docs/levels.md)
- The same research notes that the graph has 31 of 56 possible edges, so "zegt het plaatje weinig" (the picture says little), and that no human looks at it at a fixed moment. A weekly review issue as a tick job is proposed. — [docs/developer/research/2026-12-11-gedeeld-systeembeeld-bij-agentteams.md](../../../../../docs/developer/research/2026-12-11-gedeeld-systeembeeld-bij-agentteams.md)
- `code-language-check` keeps names and comments in English under `[project] code_language`. — [CLAUDE.md](../../../../../CLAUDE.md)

**(e) Company concerns: privacy/security, cost, governance, integration**
- *Security*:
  - pre-push `secret-scan` (pinned gitleaks) and `vuln-scan` (pinned osv-scanner) in `.git/hooks/pre-push` and CI;
  - dependency review and Dependabot;
  - `workflow-push-gate`: only the workflow pusher pushes `.github/workflows/`, after lint plus an intent review on its own bare clone;
  - a run never holds a forge token ("De drager heeft er geen veld voor");
  - triage is read-only;
  - `security-sweep` skill, deliberately manual ("a published result is an attack map").
  — [docs/levels.md](../../../../../docs/levels.md); `internal/secretscan/pin.go`; `internal/vulnscan/pin.go`; [docs/workplace.md](../../../../../docs/workplace.md); [docs/architecture/core.md](../../../../../docs/architecture/core.md); [docs/architecture/dispatcher.md](../../../../../docs/architecture/dispatcher.md)
- Open gaps, stated honestly:
  - Milestone *Isolatie* (#15, shaping): runs share one rootless podman devcontainer under the user's UID. Whether a run can read the `gh` keyring token "weet niemand" (nobody knows).
  - Milestone *Security: lighthouse als dienst voor anderen* (#32, shaping): `self-update` checks SHA-256 only against `SHA256SUMS` from the same release. "Dat vangt corruptie, geen gekaapte release." Provenance and a threat model are planned.
  — [milestone 15](https://github.com/CorneeldH/lighthouse/milestone/15); [milestone 32](https://github.com/CorneeldH/lighthouse/milestone/32)
- *Privacy*:
  - telemetry stores question and answer events with "alleen soort, `ref` … en tijdstip, nooit de tekst" (only kind, ref and time, never the text);
  - the planned OTel ingest must keep "geen prompts en geen persoonsgegevens" in `lighthouse.db`, because every Claude Code OTel line carries `user.email`, account ids and `organization.id`;
  - the server has no authentication: the tailnet is the access boundary (server/N2), with a bearer token only for machine-to-machine hub ingest.
  — [docs/install.md](../../../../../docs/install.md); [milestone 27](https://github.com/CorneeldH/lighthouse/milestone/27); [docs/developer/areas/server.md](../../../../../docs/developer/areas/server.md)
- *Cost*:
  - the usage brake: one meter writes the alarm; the usage-gate interrupts once per window and forces a resumable wrap-up; the tick starts nothing above `halt_pct_session`/`halt_pct_week` (default 85% for the Codex session in `internal/config/config.go`; the Yegge doc summarises the Claude brake as "85% sessie of 95% week");
  - telemetry *Cost* per trajectory, always an estimate from `internal/telemetry/prices.toml`;
  - "Lighthouse blijft binnen één abonnement" (no account rotation).
  — [docs/developer/areas/usage.md](../../../../../docs/developer/areas/usage.md); [docs/usage-gate.md](../../../../../docs/usage-gate.md); [docs/install.md](../../../../../docs/install.md); [docs/developer/research/2026-12-19-yegge-lessen.md](../../../../../docs/developer/research/2026-12-19-yegge-lessen.md)
- core/N1 rules out a model in a write hook: "te traag, kost geld, werkt niet offline". — [docs/developer/areas/core.md](../../../../../docs/developer/areas/core.md)
- *Governance*:
  - setup levels `light`/`standard`/`strict` set a stand `off`/`log`/`on` per component; `log` counts what a gate would have blocked, shown in `lighthouse level`;
  - S6: no automatic promotion of model, skill or config; changes follow a human decision via PR;
  - `level-check` warns at session start when a core gate is not `on`;
  - planned milestone *Beslispunten* (#26) adds a configurable decider per decision point (rule, agent, classifier or human).
  — [docs/levels.md](../../../../../docs/levels.md); [docs/developer/strategie.md](../../../../../docs/developer/strategie.md); [CLAUDE.md](../../../../../CLAUDE.md); [docs/developer/research/2026-12-19-yegge-lessen.md](../../../../../docs/developer/research/2026-12-19-yegge-lessen.md)
- *Integration*:
  - forge abstraction `lighthouse forge` over GitHub (REST) and GitLab, with a contract suite;
  - workplace adapters (local, kenn-forge) behind one contract;
  - optional integrations: Superpowers (required plugin), codex, roborev, agentsview, `gsd` codebase mapper;
  - `lighthouse pins` tracks upstream versions of everything taken over, with a weekly lane.
  — [docs/architecture/core.md](../../../../../docs/architecture/core.md); [docs/architecture/dispatcher.md](../../../../../docs/architecture/dispatcher.md); [docs/getting-started.md](../../../../../docs/getting-started.md); [README.md](../../../../../README.md)

**(f) Organisational adoption: guidelines, workshops, tool choice**
- Adoption path for one repo:
  - `lighthouse init` starts at the `light` level and grows to `standard` or `strict` ("Start small");
  - an agent-driven install guide ("de agent doet zelf wat kan en vraagt de rest, elke keuze met een aanbevolen antwoord");
  - `lighthouse-upgrade` is always manual (init/N2).
  — [docs/levels.md](../../../../../docs/levels.md); [docs/developer/areas/product.md](../../../../../docs/developer/areas/product.md); [docs/developer/areas/init.md](../../../../../docs/developer/areas/init.md)
- Organisation level (planned, milestone *Policylaag*, #35):
  - "Lighthouse is een motor per repo en kent geen organisaties";
  - CEDA and ceferonl want to steer their repos together;
  - layers `pack-default < org optional < repo < org mandatory`, pinned by `ref` sha;
  - `init` refuses deviations, `level-check` reports them, CI goes red;
  - external packs;
  - no-gos: scaffold, catalogue and starters, which are "lighthouse enterprise".
  — [milestone 35](https://github.com/CorneeldH/lighthouse/milestone/35); issues #969, #973, #974, #965 via `gh issue list`
- Multi-machine: hub sync sends the log-stand logbook and session telemetry from work machines to a hub. — [docs/hub-sync.md](../../../../../docs/hub-sync.md)
- Reporting: `lighthouse report day|week|month` (merged PRs, closed issues, open PRs and issues, new on the roadmap). — [README.md](../../../../../README.md); [docs/developer/verslag/README.md](../../../../../docs/developer/verslag/README.md)
- No workshop, training or onboarding-programme material exists in the repo. The documentation is per tool (getting started, levels, website maps). — inferred from the `docs/` listing

**(g) ROI measurement: token usage vs net time gain** (details in Q5)
- Measured: tokens and cost estimate per model, per trajectory (`lighthouse telemetry collect`); Found, Adopted, Cost and Recovered per chain component; Active, Human wait and Questions; recovery after merge. — [docs/telemetry-ui.md](../../../../../docs/telemetry-ui.md); [docs/install.md](../../../../../docs/install.md)
- Not measured: net time gain, developer time outside the trajectory window, review costs ("review costs: not recorded"), and Codex/OpenCode harness cost. — [docs/telemetry-ui.md](../../../../../docs/telemetry-ui.md); [milestone 30](https://github.com/CorneeldH/lighthouse/milestone/30)

**(h) Multi-tool / multi-harness**
- Claude Code is the only harness where hooks run (requirements table). — [docs/getting-started.md](../../../../../docs/getting-started.md)
- Codex is the cross-model reviewer, and `lighthouse usage codex` reads its windows. — [docs/getting-started.md](../../../../../docs/getting-started.md); [README.md](../../../../../README.md)
- Codex and OpenCode read `AGENTS.md` and `.agents/skills/lighthouse-*` (a mirror of `.claude/skills`, `internal/packs/packs.go`), but nothing enforces it there. `AGENTS.md` § *Outside Claude Code*: "check the branch yourself… run `[test_gate] command`". — [AGENTS.md](../../../../../AGENTS.md); `internal/packs/packs.go`; `internal/initcmd/initcmd.go` (`installRoots`)
- S4 / dispatcher N1: "Een tweede harness voor runs; Codex blijft reviewer." — [docs/developer/strategie.md](../../../../../docs/developer/strategie.md); [docs/developer/areas/dispatcher.md](../../../../../docs/developer/areas/dispatcher.md)
- init/N1 rejects a Claude Code plugin because `init` copies files so that Codex and OpenCode also get the skills. #971 (open) updates the reasons, since Codex and OpenCode now have plugins too: three formats, a plugin lives per user and not in the repo, and a plugin writes no repo files. — [docs/developer/areas/init.md](../../../../../docs/developer/areas/init.md); issue #971
- Open multi-harness work:
  - #103, a "Kaart per harness" (map per harness: Claude Code, Codex, OpenCode);
  - #389, a first slice with Codex or OpenCode as trajectory source and a "controlematrix" (control matrix), with the note "Dezelfde instructietekst is geen bewijs van afdwinging" (the same instruction text is no proof of enforcement);
  - milestone *Registratie via OTel* (#27), which would make Codex and OpenCode telemetry sources ("worden bron, niet uitvoerder": they become sources, not executors).
  — issues #103, #389; [milestone 27](https://github.com/CorneeldH/lighthouse/milestone/27); [milestone 14](https://github.com/CorneeldH/lighthouse/milestone/14)
- Telemetry today: "Codex en OpenCode als harness: geen bron tot Explore/exploit". — [docs/telemetry-ui.md](../../../../../docs/telemetry-ui.md)
- Cursor, Copilot, Gemini CLI and JetBrains: no code, skill or doc support. They appear only in research notes that list other tools' harness coverage. — `docs/developer/research/notes/2026-12-09-agentwerkplekken-en-lighthouse-strategie/alternatieven_werkplekken.md`

**(i) Small vs large organisations**
- Built for one developer and one host now. "Voor wie" goes Corneel → a friend → CEDA colleagues → everyone. — [docs/developer/strategie.md](../../../../../docs/developer/strategie.md)
- Organisation features are planned: the policy layer (#35) and "lighthouse enterprise" (cross-repo gold sets and judges, central costs, hosted service). — [milestone 35](https://github.com/CorneeldH/lighthouse/milestone/35); [docs/developer/research/2026-12-19-yegge-lessen.md](../../../../../docs/developer/research/2026-12-19-yegge-lessen.md); [docs/developer/research/2026-12-19-lore-lessen.md](../../../../../docs/developer/research/2026-12-19-lore-lessen.md)
- Scale constraints by design:
  - SQLite only (S3);
  - roughly 42 runs per day on one host, given as the reason not to put Temporal under the tick;
  - dispatcher on Linux only (S8);
  - server auth is the tailnet (server/N2).
  — [docs/developer/strategie.md](../../../../../docs/developer/strategie.md); [docs/developer/research/2026-12-20-temporal-en-counting-house.md](../../../../../docs/developer/research/2026-12-20-temporal-en-counting-house.md); [docs/developer/areas/server.md](../../../../../docs/developer/areas/server.md)
- Lore comparison: Lore is a central org platform (TypeScript on Kubernetes, Postgres). Lighthouse is "één binary die de regels in de repo zelf zet". Cross-repo work goes to lighthouse enterprise (#969). — [docs/developer/research/2026-12-19-lore-lessen.md](../../../../../docs/developer/research/2026-12-19-lore-lessen.md)

**(j) Language trends (Go, TypeScript, Python, Rust)**
- Lighthouse itself is Go (the binary and every hook) plus a TS/JS SPA in `web/`. The meta policy is "Go boven Python in de repo". Milestones *Lighthouse zonder Python* and *De repo zonder Python* are closed. — [docs/developer/areas/meta.md](../../../../../docs/developer/areas/meta.md); closed milestones #10, #11
- Language packs, detected by file:
  - go (`go.mod`);
  - python (`pyproject.toml`);
  - node (`**/package.json`; covers JS/TS with knip and eslint);
  - expo;
  - shell (`*.sh`);
  - powershell (`*.ps1`).

  Each brings lint, imports and complexity gates, and vuln-scan where relevant. — `pack/*/detect.toml`; [docs/getting-started.md](../../../../../docs/getting-started.md); [docs/levels.md](../../../../../docs/levels.md)
- There is no Rust pack. Rust appears only as the string `cargo test` in a guard keyword list. — `pack/core/guards.toml` line 37
- Design-metric import parsing covers Go, JS/TS and Python. — [docs/install.md](../../../../../docs/install.md) (Ontwerpmetingen)
- Packs policy: "Per taal het gereedschap dat de taal kent, gepind… geen eigen parser"; packs/N1: never loosen lint or type config to get green. — [docs/developer/areas/packs.md](../../../../../docs/developer/areas/packs.md)

### Inferences
- The strongest overlap with the survey is in (a), (b) and (c): lighthouse turns AGENTS.md from "guidance" into "enforced plus audited", and turns "give agents ways to verify" into blocking gates with canaries and evidence tables.
- Lighthouse partly *agrees* with developers' reluctance to delegate review (cross-model review, close-issue re-verification, the human keeps promotion), and partly *challenges* it (tenet A: no ritual approval; green merges itself in the controller).
- The multi-harness theme (h) is the clearest strategic tension. The survey shows developers spread over many tools; lighthouse enforces only in Claude Code and has deliberately rejected a second run harness (S4).

### Gaps
- No evidence in the repo of any workshop or training material, or of a measured adoption funnel.
- Whether hooks run in SDK hosts or other harnesses is untested ("geen enkele claim is getest" in the workplaces research). — [docs/developer/research/2026-12-09-agentwerkplekken-openheid-per-laag.md](../../../../../docs/developer/research/2026-12-09-agentwerkplekken-openheid-per-laag.md)

## Q3. What lighthouse explicitly decides NOT to do

### Takeaway
Lighthouse keeps an explicit, ID-coded list of "Bewust niet" items: strategy S1–S9, plus N-items per area and "Rejected approaches" per architecture doc. The Yegge research adds a list of practices it will not copy. The themes: no automatic promotion, no second DB, no second run harness, no own sandbox, no third forge, no model in write hooks, no harness memory, and no end of human review.

### Cited Findings
- Strategy "Bewust niet":
  - **S1** no product monitoring; it measures only its own delivery process;
  - **S2** no hosting on SDP/SRC (SRC is a workplace);
  - **S3** no second DB next to `lighthouse.db`;
  - **S4** no second harness for runs; Codex stays reviewer;
  - **S5** no own sandbox ("podman, systemd en Unix-rechten volstaan");
  - **S6** no automatic promotion of model, skill or config ("een wijziging volgt op een menselijk besluit");
  - **S7** no third forge next to GitHub and GitLab;
  - **S8** no dispatcher on Windows or macOS;
  - **S9** no upstream work on its own initiative.
  — [docs/developer/strategie.md](../../../../../docs/developer/strategie.md)
- Area no's:
  - core: N1 no model or external detector in a per-write hook (slow, costly, not offline); N2 no merge command in `lighthouse forge`; N5 no hooks on native Windows;
  - init: N1 no Claude Code plugin; N2 no automatic repo upgrade;
  - product: N1 no installer that installs Claude Code or plugins without consent; N2 no signing, notarising, Homebrew or Scoop; N4 no controller, serve or SPA for a new user (the first version is the manual chain);
  - server: N1 no Postgres; N2 no authentication (tailnet); N3 no forge writes from the UI except milestone rank; N4 no model suggestions without repo direction;
  - dispatcher: N3 no merge of a PR that is not the run's own, and no per-repo switch to turn merging off;
  - usage: N1 no second alarm writer;
  - packs: N1 never loosen lint or type config; N2 no fixing findings in user repos;
  - meta: N1 no direction or status in always-loaded context; N2 no roadmap document; N3 no speed-up by testing less or using paid runners; N4 no harness memory as a rule carrier.
  — [docs/developer/areas/](../../../../../docs/developer/areas/core.md) (core, init, product, server, dispatcher, usage, packs, meta)
- Rejected approaches in the architecture docs include:
  - a scheduled `security-sweep`;
  - an ACP lane or push channel for remote runs ("a failed push looks like silence");
  - the tick inside `serve`;
  - stored waiting-time columns per trajectory;
  - a second store for reflect lessons.
  — [docs/architecture/core.md](../../../../../docs/architecture/core.md); [docs/architecture/dispatcher.md](../../../../../docs/architecture/dispatcher.md)
- What lighthouse does not take from Yegge:
  - rotating Max accounts ("almost certainly a violation"; it stays within one subscription);
  - the Land Rush megabatch without bisection;
  - no sandbox / working under one's own identity;
  - "Het einde van menselijke review" (Yegge reversed it himself);
  - model welfare as a consciousness claim;
  - burning down every two months as a method.
  — [docs/developer/research/2026-12-19-yegge-lessen.md](../../../../../docs/developer/research/2026-12-19-yegge-lessen.md)
- Telemetry and evals: no eval or observability platform (Langfuse, Opik, Laminar, MLflow) as a required component or intermediate layer; no score as a gate; no score adapter for a platform in the core; no export of open trajectories. — [milestone 27](https://github.com/CorneeldH/lighthouse/milestone/27); [milestone 28](https://github.com/CorneeldH/lighthouse/milestone/28)
- Estimation: "Geen schatting in uren, en geen schatting als poort of doel voor een run" (no hour estimates, no estimate as a gate or target); no automatic change of appetite, route or config from the measurement. — [milestone 30](https://github.com/CorneeldH/lighthouse/milestone/30)
- No Temporal or other engine under the tick (S3, replay discipline; "het lastige deel van lighthouse is het waarnemen van agentsessies"). — [docs/developer/research/2026-12-20-temporal-en-counting-house.md](../../../../../docs/developer/research/2026-12-20-temporal-en-counting-house.md)
- Explore/exploit no-gos: no automatic promotion, no loosening of hard limits, no second telemetry store or dashboard, no introduction of all harnesses in one block. — [milestone 14](https://github.com/CorneeldH/lighthouse/milestone/14)
- Policy-layer no-gos: no organisation knowledge and no LLM in lighthouse; no unattended `ref` bump; scaffold and catalogue belong to enterprise. — [milestone 35](https://github.com/CorneeldH/lighthouse/milestone/35)

### Inferences
- Several no's read directly against survey themes:
  - S4 against multi-harness use;
  - S6 and tenet A against "full autonomy";
  - core/N1 against "AI-powered gates";
  - S1 against developer-productivity surveillance (it measures the chain, not people or products).

  A writer can use these as "explicit choices" when a survey finding pushes the other way.
- Precedent for method: the Yegge doc ends with a numbered "Vervolg" list of proposals. Each proposal is tied to existing issues or milestones and checked against S-IDs. A JetBrains report could follow the same pattern: per finding, a verdict of bevestiging, overnemen, aanvullend or "anders, bewust", plus the S/N-ID that carries it.

### Gaps
- Some no's have stale reasons, for example init/N1 (#971 is open to update them).

## Q4. Supported harnesses and forges; anything for JetBrains IDEs?

### Takeaway
Supported harnesses:
- Claude Code: full support, with hooks and skills.
- Codex: reviewer for spec and plan, plus usage windows; it reads `AGENTS.md` and `.agents/skills`.
- OpenCode: reads `AGENTS.md` and skills, with no enforcement.

Supported forges are GitHub (primary) and GitLab. Kenn-forge is a workplace (execution environment), not a forge. There is nothing for JetBrains IDEs, Cursor or Copilot.

### Cited Findings
- Requirements table: Claude Code is required for "running the skills and the hooks". Without it "The hooks do not run. Codex and OpenCode read `AGENTS.md`, but nothing enforces it". — [docs/getting-started.md](../../../../../docs/getting-started.md)
- Skills are installed to both `.claude/skills/lighthouse-*` and `.agents/skills/lighthouse-*`. `agentaudit` labels `.agents/skills/` as "codex". — `internal/packs/packs.go` (line 194), `internal/agentaudit/inventory.go` (line 43)
- Codex roles:
  - adversarial review of spec and plan (`internal/review`; error `CODEX_UNAUTHENTICATED: ~/.codex/auth.json missing` in `internal/review/runner.go`);
  - roborev may use codex;
  - `lighthouse usage codex`;
  - a fallback switch from codex to opus is recorded in telemetry `setup_switches`.
  — [docs/getting-started.md](../../../../../docs/getting-started.md); [docs/install.md](../../../../../docs/install.md)
- Forges: GitHub over REST and GitLab via `lighthouse forge` with one contract suite; S7 rules out a third forge. Some features are GitHub-only, for example `measure-recovery`: "GitLab kan gemergde PR's nog niet opsommen". — [docs/architecture/core.md](../../../../../docs/architecture/core.md); [docs/developer/strategie.md](../../../../../docs/developer/strategie.md); [docs/install.md](../../../../../docs/install.md)
- Workplaces: a local adapter and a kenn-forge adapter behind `internal/workplace`, with podman devcontainers. — [docs/architecture/dispatcher.md](../../../../../docs/architecture/dispatcher.md); [docs/workplace.md](../../../../../docs/workplace.md)
- Platforms: the binary runs on Linux, macOS and Windows (milestone *Platforms: groen op macOS en Windows* is closed). The hooks need WSL on Windows (core/N5, product/N3). The dispatcher runs only on Linux (S8). — [docs/developer/areas/core.md](../../../../../docs/developer/areas/core.md); [docs/developer/areas/product.md](../../../../../docs/developer/areas/product.md); closed milestone #22
- JetBrains: a grep over `*.go`, `*.md` and `*.toml` for `jetbrains|intellij|junie` finds only research notes. One note records that "JetBrains joined Google and Zed" on ACP (Agent Client Protocol) and that ACP complements MCP. The dispatcher doc rejects "The ACP lane" for remote runs. — `docs/developer/research/notes/2026-12-09-agentwerkplekken-en-lighthouse-strategie/alternatieven_werkplekken.md` (line 205); [docs/architecture/dispatcher.md](../../../../../docs/architecture/dispatcher.md)
- No GitHub issue matches "jetbrains" (searched with `gh issue list --search jetbrains`, all states, 2026-12-20). — gh CLI

### Inferences
- A JetBrains user who runs Claude Code (CLI, or through an ACP-based integration) would probably get lighthouse hooks, because the hooks live in the repo's `.claude/settings.json`. This is untested and nowhere documented.
- JetBrains' own agent (Junie) and AI Assistant are not covered: no `AGENTS.md` reading claim and no skills path.

### Gaps
- No test of lighthouse hooks under any IDE-embedded agent host.
- I did not check whether JetBrains' agent reads `AGENTS.md` (outside this repo's scope; another researcher may cover it).

## Q5. What is measured in telemetry/kpi today; any notion of net time gain, cost per error or ROI?

### Takeaway
Lighthouse measures the *trajectory* (one issue, from first session or run until 7 days after merge). For each it records:
- deployment (model, harness, lane);
- tokens and an estimated cost;
- review findings and their adoption;
- post-merge recovery;
- human questions;
- time split into active, human wait, usage, ci_review and pickup.

It does **not** measure net time gain, developer time outside the trajectory, review costs, or cost per error type. All of these are named as open in shaping milestones (*Schatten*, *Scores*, *Bewezen waarde*), and the Yegge doc proposes "kosten per soort fout". The website claim "faster for you" is unmeasured.

### Cited Findings
- Data model in `lighthouse.db`: `trajectories`, `sessions` (interactive only), `setups` (model, effort, harness, tool versions, skills hash, lane `sdd`/`native`), `usage` (tokens and cost per model, `cost_kind` `estimate`/`quota`/`actual`; unknown cost is `NULL`), `findings` (decision `adopted`/`rejected`/`left_open`), `runs.assignment` (`standard`, `shadow:<x>`, `variant:<k>=<v>`). — [docs/install.md](../../../../../docs/install.md) (Telemetry data model)
- Cost is "altijd een raming" (always an estimate): tokens × `internal/telemetry/prices.toml` per model id with an `as_of`. Aliases give `NULL`, "nooit een gok". Side questions are undercounted. — [docs/install.md](../../../../../docs/install.md) (Inzet, kosten en tokens)
- Telemetry tab components:
  - *Found*: share of reviews with at least one finding;
  - *Adopted*: adopted findings among those with a decision;
  - *Cost*: median trajectory cost;
  - *Recovered*: share of trajectories recovered;
  - *Recovery items*;
  - *Questions*: median;
  - *Active* and *Human wait*: median hours.

  Compared per `plan_review`, `spec_review`, `lane`, `model` and `harness`, each block labelled "Observed, not caused" or "Assigned by lighthouse". — [docs/telemetry-ui.md](../../../../../docs/telemetry-ui.md)
- Fixed "not measured": review costs ("a review does not record its tokens separately"), `task_review`, `final_review`, `test_gate`, and Codex and OpenCode as harness. — [docs/telemetry-ui.md](../../../../../docs/telemetry-ui.md)
- Recovery after merge (`measure-recovery`): within `(merged_at, merged_at+7d]`, it counts a `fix:` commit touching the same files, a revert, a `bug` issue naming the PR, or a reopen of the closed issue. Status is `open`, `recovered` or `none`, plus `fixpr_rounds`. — [docs/install.md](../../../../../docs/install.md) (Herstel na merge); `internal/telemetry/recovery.go`
- "Recovered is in lighthouse een heuristiek" (a heuristic), never validated against human labels. Milestone *Scores* plans kappa against a hand-labelled sample (#829) and "Adopted gerealiseerd" (whether a finding was really processed at merge, #831). — [docs/developer/research/2026-12-10-kwaliteitstelemetrie-coding-agents.md](../../../../../docs/developer/research/2026-12-10-kwaliteitstelemetrie-coding-agents.md); [milestone 28](https://github.com/CorneeldH/lighthouse/milestone/28)
- Human time per trajectory: `lighthouse trajectory <issue>` lists question, answer and takeover moments, and splits time over causes `active`, `human`, `usage`, `ci_review`, `pickup` and `unexplained`, each marked `measured`, `estimate` or `running`. — [docs/install.md](../../../../../docs/install.md) (Menswerk en wachttijd per traject)
- Milestone *Schatten* (#30, shaping):
  - "Lighthouse schat niets vooraf";
  - human-attention time outside the trajectory window (issue creation, shaping, waiting in `needs-mind`) is not visible;
  - planned "Drie klokken per issue" (#852): developer time, agent time (Active and cost), and lead time from three starting points;
  - estimates at triage;
  - per-milestone sums against Appetite;
  - DORA analogues (#860).

  It cites METR (19% slower while feeling faster) and DORA's "verification tax" J-curve. Risk named: "een open sessie bewijst niet dat iemand werkt" (an open session does not prove someone is working). — [milestone 30](https://github.com/CorneeldH/lighthouse/milestone/30)
- Cost per error: the Yegge doc proposes "kosten per soort fout (een onterechte blokkade tegenover een gemiste vangst) in plaats van één percentage" for *Scores*. #168 (auto-recommended answer per question category) "wacht op bewijs uit de telemetrie". — [docs/developer/research/2026-12-19-yegge-lessen.md](../../../../../docs/developer/research/2026-12-19-yegge-lessen.md)
- Score records: a typed `scores` table (numeric, categorical or boolean, with annotator `CODE`/`HUMAN`/`LLM`/`AGENT`) for signals such as design metrics, mutation scores and agentsview health. "Een score laat niets falen" (a score never fails anything). — [docs/scores.md](../../../../../docs/scores.md)
- Experiments: `[[experiment]]` in `lighthouse.toml` assigns a share (at most 0.20) of trajectories to a variant, for example plan review by codex or opus, for causal comparison. Milestone *Explore/exploit* is parked until telemetry has data. Its risk list includes "kosten optimaliseren terwijl menswerk en herstel stijgen" (optimising cost while human work and recovery rise) and too little volume ("15 à 30 runs per werkdag"). — [docs/install.md](../../../../../docs/install.md) (Indeling in een experiment); [milestone 14](https://github.com/CorneeldH/lighthouse/milestone/14)
- `internal/kpi` measures how well the `start-issue` and `fix-pr` skills behave, from Claude Code transcripts. It is a Go port of earlier Python scripts. — `internal/kpi/doc.go`
- `lighthouse level` counts what `log`-stand hooks would have blocked, per machine and on the hub. — [docs/levels.md](../../../../../docs/levels.md); [docs/hub-sync.md](../../../../../docs/hub-sync.md)
- Collection covers Claude Code transcripts only (`internal/transcripts`, `telemetry collect`). The OTel milestone (#27) would add Codex and OpenCode. A spike on 2026-12-10 found that Claude Code emits `cost_usd` per call while Codex gives only tokens. "Lighthouse heeft vandaag geen enkele regel OTel-code." — [milestone 27](https://github.com/CorneeldH/lighthouse/milestone/27); [docs/developer/research/2026-12-10-kwaliteitstelemetrie-coding-agents.md](../../../../../docs/developer/research/2026-12-10-kwaliteitstelemetrie-coding-agents.md)
- Website claim: "Slower for the machine, faster for you. The checks cost agent time. They save your time: less to review, and less to repair afterwards." — [docs/site/index.html](../../../../../docs/site/index.html)

### Inferences
- Lighthouse already tracks both sides of the survey's ROI framing (token cost on one side, human wait and recovery on the other) per issue, which most organisations reportedly do not. But it stops short of combining them into a net time gain. Its own shaping docs say developer time is the hard, unmeasured part.
- The "faster for you" website claim is exactly the kind of untested self-report that the METR finding (cited in lighthouse's own docs) warns against. A JetBrains-inspired action could be to measure it via *Schatten* (#852) or to soften the claim.
- The honesty conventions ("not measured" is never 0, "Observed, not caused", "too few" under n<5) are a distinctive answer to "most orgs do not measure ROI reliably".

### Gaps
- No per-developer or per-organisation aggregation exists. By S1 and the per-repo design, this is deliberately absent at the person level.
- No baseline "without lighthouse" comparison exists. All comparisons are within-lighthouse (with or without review, lane, model).
- Claude subscription cost is shown as an API-price estimate, not as the real subscription cost (`quota` stays empty).
