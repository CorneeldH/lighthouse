# Open-source agentic coding tools and software factories: how they keep a shared architecture picture

Scope: mechanisms that build and refresh an architecture overview of a codebase (maps, diagrams, architecture docs, steering files, wikis). Research date: 2026-12-11. Sources fetched in December 2026 unless marked otherwise. Commercial platforms appear only as contrast.

## Which tools generate a codebase or architecture map, and how (artefact, trigger, deterministic vs LLM, drift detection, audience)?

### Takeaway
Almost every tool produces Markdown written by an LLM, on a manual trigger, meant first as agent context. Only a few add a mechanical freshness signal: CodeBoarding (static analysis plus a per-PR diff), RepoAgent (git-diff-driven pre-commit), OpenWiki and Factory AutoWiki (CI refresh that opens a PR or runs on every push), and GSD intel (snapshot diff). Spec-driven frameworks (Spec Kit, Tessl, superpowers) keep feature specs, not a system map.

### Cited Findings

**GSD (get-shit-done), `/gsd:map-codebase`**
- The original repo `gsd-build/get-shit-done` is archived (notice dated 26 Jun 2026). Development continues as GSD Core at `open-gsd/gsd-core` (v1.7.0 "what's new" doc linked) — [GitHub gsd-build](https://github.com/gsd-build/get-shit-done); [GitHub open-gsd/gsd-core](https://github.com/open-gsd/gsd-core)
- `map-codebase` runs four parallel `gsd-codebase-mapper` agents. They write seven documents in `.planning/codebase/`: STACK.md, INTEGRATIONS.md (tech), ARCHITECTURE.md, STRUCTURE.md (arch), CONVENTIONS.md, TESTING.md (quality), CONCERNS.md (concerns). Each agent writes its file itself, and the orchestrator only receives a confirmation, to save context — [map-codebase.md](https://raw.githubusercontent.com/gsd-build/get-shit-done/main/commands/gsd/map-codebase.md)
- `--fast` spawns one agent with `--focus` tech|arch|quality|concerns|tech+arch (default tech+arch) — [map-codebase.md](https://raw.githubusercontent.com/gsd-build/get-shit-done/main/commands/gsd/map-codebase.md)
- Trigger is manual. Recommended moments: before `/gsd:new-project` on brownfield, "after new-project as code evolves", before major refactoring, at onboarding, "when STATE.md references outdated codebase information". If `.planning/codebase/` exists, it offers refresh or skip. The workflow verifies all seven documents and their line counts, then commits the map — [map-codebase.md](https://raw.githubusercontent.com/gsd-build/get-shit-done/main/commands/gsd/map-codebase.md)
- `--query` mode / `/gsd:intel` (off by default, `intel.enabled: true`): subcommands `query`, `status` (freshness/staleness), `diff` (entries added, removed or changed since last snapshot), `refresh` (a `gsd-intel-updater` agent rewrites structured JSON in `.planning/intel/`). The tooling writes `.last-refresh.json` with timestamps and hashes. One version treats a file older than 24 hours as STALE. File names differ between versions (e.g. stack.json, api-map.json, dependency-graph.json, file-roles.json, arch-decisions.json vs files.json, apis.json, deps.json + arch.md) — [gsd-munch intel.md (npm fork)](https://cdn.jsdelivr.net/npm/gsd-munch@0.11.0/commands/gsd/intel.md); [gsd-intel-updater (fork)](https://cdn.jsdelivr.net/npm/@opengsd/get-shit-done-redux@1.1.0/agents/gsd-intel-updater.md); [GSD brownfield guide (Mintlify)](https://www.mintlify.com/gsd-build/get-shit-done/guides/brownfield-projects). Note: these are fork/mirror sources; verify against the installed version.
- Brownfield guide advises re-running map-codebase when GSD plans conflict with current code patterns — [Mintlify GSD brownfield](https://www.mintlify.com/gsd-build/get-shit-done/guides/brownfield-projects)

**BMAD Method**
- Current docs describe "BMad v7" (© 2026, MIT). Winston is the System Architect agent. Brownfield guides: "Start in an Existing Codebase", "Set and Maintain Project Context", "Walk Through an Existing Codebase" — [docs.bmad-method.org](https://docs.bmad-method.org/)
- Older (v4–v6) `document-project` task scanned the codebase and wrote "AI-friendly documentation" of what EXISTS, "including technical debt and workarounds, inconsistent patterns". `generate-project-context` wrote `_bmad-output/project-context.md` — [BMAD v4.43 document-project task (npm fork)](https://cdn.jsdelivr.net/npm/@ptnglobal/bmad-method@4.43.1/bmad-core/tasks/document-project.md); [Mintlify BMAD project-context](https://www.mintlify.com/bmad-code-org/BMAD-METHOD/guides/project-context)
- Newer `bmad-project-context` skill replaces both (per search summary; deprecation not confirmed on the theory page itself). It keeps a small, verified block in AGENTS.md: "intentionally small, verified, and focused on rules that change agent behavior". It explicitly omits directory maps, framework defaults and history, because descriptive content drifts. Refresh "re-checks caveats and diffs deleted or renamed files since the last verified commit". Audit "verifies each line against the live repo and ends with a block that is the same size or smaller". A rule stays until "the thing it guards is gone, a tool enforces it mechanically, or a human maintainer explicitly retires it". Planning context (rationale, rejected options, domain definitions) lives per initiative/epic in `_bmad-output/` — [BMAD Theory of Project Context](https://docs.bmad-method.org/existing-codebases/theory-of-project-context/)

**GitHub Spec Kit**
- No official command that generates a brownfield architecture document. Official guidance: "You do not need to recreate an existing system from specifications before using Spec Kit. Initialize the repository in place, capture the rules that matter, and use the workflow for the next bounded change" — [Spec Kit: Adopting in an existing project](https://github.github.com/spec-kit/guides/existing-projects.html)
- Issue #1436 notes plain `specify init` "creates generic templates that don't reflect the actual architecture, tech stack, and coding conventions"; community extensions fill the gap (`/speckit.brownfield-bootstrap`; speckit-community "brownfield" v1.0.0 scans the codebase into a project profile and generates mainly the constitution) — [spec-kit issue #1436](https://github.com/github/spec-kit/issues/1436); [spec-kit-brownfield-extensions](https://github.com/wcpaxx/spec-kit-brownfield-extensions); [speckit-community brownfield](https://speckit-community.github.io/extensions/brownfield)

**Kiro steering (AWS, proprietary IDE, openly documented)**
- Foundation steering files `.kiro/steering/product.md`, `tech.md`, `structure.md`; generated by "Generate Steering Docs" in the IDE (LLM scan of the project). `structure.md` covers file organisation, naming, import patterns and architectural decisions. Included in every interaction by default; other inclusion modes `fileMatch`, `manual`, `auto`. Supports AGENTS.md as complementary, always included — [Kiro docs: Steering](https://kiro.dev/docs/steering/)
- Docs do not describe automatic refresh. They state "Steering files are part of your codebase" and recommend reviewing steering changes like code changes; team-wide steering can be pushed via MDM/Group Policy into `~/.kiro/steering` — [Kiro docs: Steering](https://kiro.dev/docs/steering/)
- cc-sdd (open-source Kiro-style SDD for Claude Code/Codex etc.) ships a `kiro-steering` command — [cc-sdd kiro-steering template](https://cdn.jsdelivr.net/npm/cc-sdd@2.0.0/templates/agents/codex/commands/kiro-steering.md)

**OpenHands**
- "Microagents" are renamed "skills"; `.openhands/microagents/` still works. Always-on repo guidance now belongs in AGENTS.md (CLAUDE.md, GEMINI.md also read); SKILL.md for task-specific knowledge in `.agents/skills/`. Older docs: `.openhands/microagents/repo.md` given "to the agent every time it works with this repository" — [OpenHands docs: skills](https://docs.openhands.dev/overview/skills); [OpenHands SDK skill arch](https://docs.openhands.dev/sdk/arch/skill); [older All-Hands docs](https://docs.all-hands.dev/modules/usage/prompting/microagents-repo)
- No generated architecture map found; the files are hand- or agent-written instructions for the agent.

**Aider repo map**
- Repo map is a ranked graph: "each source file is a node and edges connect files which have dependencies"; budget `--map-tokens`, default 1k, expanded dynamically when no files are in chat. Sent to the LLM with each change request — [aider docs: repo map](https://aider.chat/docs/repomap.html)
- Built on every request from the code itself; not a persisted artefact and not meant for human reading (inference from the docs; the page does not state determinism).

**Cline Memory Bank (prompt convention, not built-in feature)**
- Files in `memory-bank/`: projectbrief.md, productContext.md, activeContext.md, systemPatterns.md (architecture/patterns), techContext.md, progress.md. Created on "initialize memory bank"; full review on "update memory bank"; also after significant changes, new patterns, direction changes; activeContext.md after each session. Cline writes them; user can read and edit. Framed as Cline's "only link to previous work" since memory resets — [Cline docs: Memory Bank](https://docs.cline.bot/prompting/cline-memory-bank)

**Agent OS (Builder Methods)**
- v3 ("Leaner and more aligned for 2026"). `discover-standards` extracts "tribal knowledge" from the codebase into documented standards and runs `index-standards`. `plan-product` writes `agent-os/product/mission.md`, `roadmap.md`, `tech-stack.md`. No architecture map or diagram command found — [Agent OS discover-standards](https://buildermethods.com/agent-os/discover-standards); [Agent OS v3 discussion #310](https://github.com/buildermethods/agent-os/discussions/310); [Agent OS repo](https://github.com/buildermethods/agent-os)

**Claude Code / Codex `/init` (AGENTS.md, CLAUDE.md)**
- Claude Code `/init` reads package files, docs, config and code structure and drafts a starter CLAUDE.md; with an existing file it suggests improvements. One-shot, LLM-written, no refresh — [Anthropic blog: Using CLAUDE.md files](https://www.claude.com/blog/using-claude-md-files)
- Codex reads AGENTS.override.md, AGENTS.md, then CLAUDE.md (third-party source) — [MindStudio comparison](https://www.mindstudio.ai/blog/codex-agents-md-vs-claude-code-claude-md-comparison)

**DeepWiki (Cognition, commercial) and deepwiki-open (open source)**
- Devin DeepWiki: autogenerated when repos are connected; wikis contain architecture diagrams, source links, summaries. `.devin/wiki.json` steers page list (max 30 pages, 80 enterprise; `repo_notes` up to 100 notes of 10,000 chars). Steering docs say "Commit the file and regenerate your wiki" (manual regen). Effort levels Low (free), Medium ~5–10 ACUs, High ~20–40 ACUs. Free public version at deepwiki.com — [Devin docs: DeepWiki](https://docs.devin.ai/work-with-devin/deepwiki)
- deepwiki-open (AsyncFuncAI): self-hosted, enter repo name, generates wiki, "visual diagrams", "codemap for code-centric guided tours"; LLM providers OpenAI/Gemini/Ollama — [GitHub deepwiki-open](https://github.com/AsyncFuncAI/deepwiki-open)
- Filesystem cache keyed by repo/owner/language; "Refresh Wiki" button invalidates the cache and regenerates. PR #495 fixes filters being ignored on refresh (merge status unverified) — [deepwiki.com auto-doc of a fork (secondary)](https://deepwiki.com/mathur-exe/deepwiki-open/4.5-wiki-cache); [PR #495 mirror](https://backiee.wasmer.app/http_github_com/AsyncFuncAI/deepwiki-open/pull/495)

**CodeWiki (research, open source)**
- Repository-level docs across seven languages via hierarchical decomposition, recursive multi-agent processing, and synthesis with architecture and data-flow diagrams. CodeWikiBench: 68.79% quality vs DeepWiki 64.06% (authors' own benchmark) — [arXiv 2510.24428](https://arxiv.org/abs/2510.24428)

**OpenWiki (LangChain docs site)**
- Open-source CLI that writes and maintains a Markdown wiki of a codebase; built on Deep Agents. Primary audience agents ("durable context"); humans can browse Markdown and a local visualizer. "Grounded Claims" track "material facts back to versioned source evidence"; Claims pages refresh when evidence changes — [LangChain OpenWiki overview](https://docs.langchain.com/oss/openwiki/overview)
- Automation: scheduled CI (GitHub Actions, GitLab CI, Bitbucket) runs `openwiki code --update --print` and opens a PR/MR when the wiki changes; a clean run skips model work and opens no PR if Markdown and Claims are unchanged. Output `openwiki/`, plus AGENTS.md, CLAUDE.md, `openwiki/.claims/` — [OpenWiki automate updates](https://docs.langchain.com/oss/openwiki/automate-updates.md)

**CodeBoarding**
- Hybrid: "Static analysis extracts code relationships; language models help name and describe the components." Output always `analysis.json` (architecture, descriptions, relationships, source refs) plus nested component diagrams; `--render` to Markdown+Mermaid, HTML, MDX, RST. CLI modes `full`, `incremental` (diffs working tree against previous analysis in `.codeboarding/`; fails without baseline), `partial --component-id`. VS Code extension for exploration. Mentions feeding descriptions into "your coding agent's next prompt" — [GitHub CodeBoarding](https://github.com/CodeBoarding/CodeBoarding)
- Web platform can compare two local `analysis.json` files in the browser — [GitHub CodeBoarding](https://github.com/CodeBoarding/CodeBoarding)

**Swark**
- VS Code extension: file retrieval, prompt building, LLM call through GitHub Copilot (VS Code Language Model API), writes Mermaid in a Markdown file in `swark-output/`. Purely LLM; manual trigger. LLM can produce cycles that break Mermaid syntax; a setting auto-fixes them — [VS Code Marketplace: Swark](https://marketplace.visualstudio.com/items?itemName=swark.swark); [gitee mirror of swark](https://gitee.com/mirrors_buger/swark); [starlog article (secondary)](https://starlog.pages.dev/articles/developer-tools/swark-io-swark)

**RepoAgent (OpenBMB)**
- LLM-based, Python only. AST analysis per object incl. bidirectional call relations; detects git changes (added/deleted/modified) and updates only affected docs; `repoagent run`, `repoagent diff` (preview which docs change), pre-commit hook regenerates on each commit. Output `markdown_docs/` plus JSON hierarchy. Default model gpt-3.5-turbo. Per-object docs, not an architecture overview. Aimed at small teams without documentation staff — [GitHub RepoAgent](https://github.com/OpenBMB/RepoAgent)

**Tessl**
- Spec Registry (>10,000 specs) and Framework launched Sept 2025 in closed beta; framework routes changes through spec then code via MCP — [Tessl launch blog](https://tessl.io/blog/tessl-launches-spec-driven-framework-and-registry/)
- Third-party review: Framework not GA as of mid-2026; regeneration engine "closed beta, JavaScript-only, and non-deterministic". Jan 2026 repositioned as "package manager for agent skills" / Agent Enablement Platform — [codemyspec Tessl review (2026)](https://codemyspec.com/blog/tessl-review)
- Böckeler's taxonomy: spec-first, spec-anchored, spec-as-source — [martinfowler.com SDD tools](https://www.martinfowler.com/articles/exploring-gen-ai/sdd-3-tools.html)

**superpowers (obra)**
- Mostly process documentation: skills folder is "the real source code", thin runtime, no codebase map feature identified — [martianlee: superpowers architecture](https://martianlee.github.io/posts/2026-04-18-superpowers-architecture); [GitHub obra/superpowers](https://github.com/obra/superpowers)

**Commercial contrast**
- Windsurf Codemaps (Cognition, 4 Nov 2025): "AI-annotated structured maps of your code", Fast (SWE-1.5) or Smart (Sonnet 4.5); "Every Codemap is a snapshot of your code"; shareable links within team, @-mention in Cascade. Cognition mentions a possible open `.codemap` protocol (goal, not shipped) — [Cognition blog: Codemaps](https://cognition.com/blog/codemaps); [Windsurf docs: Codemaps](https://docs.windsurf.com/windsurf/codemaps.md)
- Factory AutoWiki: refresh one-time from default branch, or "recurring refresh" installs a CI action that regenerates on every push to default branch. Viewer has version history, search, export to Markdown, optional GitHub Wiki sync. Cards show freshness: green within 7 days, red older; filter Fresh/Stale/No wiki — [Factory docs: wiki web viewer](https://docs.factory.com/cli/features/wiki/web-viewer.md)

### Inferences
- Two families: (a) agent-steering files (Kiro steering, AGENTS.md/CLAUDE.md, BMAD project-context, Cline memory bank, OpenHands skills, Agent OS standards) — LLM-drafted once, then hand-maintained, read by the agent every session, no refresh trigger; (b) generated maps/wikis (GSD map, DeepWiki, deepwiki-open, OpenWiki, CodeBoarding, Swark, RepoAgent, Factory AutoWiki, Codemaps) — regenerated on demand or by CI.
- Deterministic components are rare: CodeBoarding (static analysis graph, per-file content hashes), Aider (dependency-graph ranking), RepoAgent (AST + git diff decides what to regenerate, LLM writes text), GSD intel (hash snapshot drives `diff`/`status`), BMAD refresh (diff of deleted/renamed files since last verified commit). Everything else is LLM-written prose.
- Trend in 2026: BMAD moved away from a large descriptive document (document-project) to a small verified rule block, on the explicit grounds that descriptive content drifts. That is a design statement that a descriptive architecture map does not belong in always-loaded agent context.

### Gaps
- Sourcegraph/Cody and Roo Code memory bank not researched (tool-call budget); no current state verified.
- Aider: tree-sitter basis of the repo map not confirmed in the fetched page (known from an older 2023 aider blog, not re-checked).
- Codex `/init` writing AGENTS.md: only third-party confirmation.
- OpenWiki: GitHub repo, license and whether it draws diagrams not found.
- GSD Core (`open-gsd/gsd-core`) current map-codebase spec not read directly; details come from the archived repo and npm forks.
- Whether Kiro steering files can be regenerated/refreshed automatically: not documented.

## Which tools produce a diagram per PR/run or a diff between two snapshots?

### Takeaway
CodeBoarding is the clearest open-source case: a GitHub Action posts an inline Mermaid architecture diff on each PR against a baseline of the default branch. GSD intel, RepoAgent and OpenWiki diff text/JSON snapshots, not diagrams. Factory AutoWiki (commercial) regenerates per push and keeps version history.

### Cited Findings
- CodeBoarding Action compares PR head with merge base, posts an inline Mermaid architecture diff in one sticky "CodeBoarding review" comment (changed-component count, platform link, machine-readable HTML comment); uploads both analyses as workflow artifact (14-day retention). Mermaid direction fixed `LR`, graph may be reduced to fit GitHub limits — [GitHub CodeBoarding-action](https://github.com/CodeBoarding/CodeBoarding-action)
- Baseline: `sync` saves the default-branch analysis to an orphan `codeboarding/baseline` branch; without baseline the review runs a full analysis of the merge base. Reviews do not commit generated files; `codeboarding_analysis_location: in_place` commits `.codeboarding/` to the synced branch — [GitHub CodeBoarding-action](https://github.com/CodeBoarding/CodeBoarding-action)
- Deterministic part: per-file content hashes between base and head (`analysed_files_changed`). Merge-risk answers come from a model with a second pass to remove false alarms. LLM key required (`llm` input), or `hosted`/`license` via OIDC. Pins CodeBoarding 0.16.0; `depth_cap` default 2; 180-minute job timeout — [GitHub CodeBoarding-action](https://github.com/CodeBoarding/CodeBoarding-action)
- A third-party directory describes marking components added/modified/removed and flagging new dependencies; the action's README does not confirm this — [opensourcealternatives.to CodeBoarding](https://www.opensourcealternatives.to/item/codeboarding); fork-PR limitation: secrets withheld so fork runs fail early; warns against `pull_request_target` — same source
- GSD intel `diff`: entries added, removed or changed since last snapshot (JSON, not a diagram) — [gsd-munch intel.md](https://cdn.jsdelivr.net/npm/gsd-munch@0.11.0/commands/gsd/intel.md)
- RepoAgent `repoagent diff` previews which docs would change; pre-commit hook regenerates per commit — [GitHub RepoAgent](https://github.com/OpenBMB/RepoAgent)
- OpenWiki scheduled CI opens a PR only when wiki Markdown or Claims change, so the PR diff is the snapshot diff — [OpenWiki automate updates](https://docs.langchain.com/oss/openwiki/automate-updates.md)
- Factory AutoWiki recurring refresh on every push to default branch; viewer has version history — [Factory docs](https://docs.factory.com/cli/features/wiki/web-viewer.md)
- Windsurf Codemaps are explicit snapshots; no diff between maps mentioned — [Cognition blog: Codemaps](https://cognition.com/blog/codemaps)

### Inferences
- Only CodeBoarding renders architecture change as a diagram in the review flow, where a human reviewer sees it. All other "diffs" are document/text diffs in a PR.
- The baseline-branch pattern (orphan branch with the last analysis of main) is a reusable design: it gives a stable "before" picture for every PR without committing generated files to main.

### Gaps
- No verification of how CodeBoarding draws the diff diagram itself (static graph vs LLM grouping per run). Since components are grouped by an LLM, component identity between two runs may not be stable; not documented.
- No open-source tool found that renders C4 diagrams per PR.

## Which tools frame the goal as human team understanding rather than agent context?

### Takeaway
Human-facing framing is clearest in the wiki/diagram tools (DeepWiki, deepwiki-open, CodeBoarding, Swark, Codemaps, Factory AutoWiki, RepoAgent). Steering-file systems are framed for the agent, with humans as maintainers and reviewers. OpenWiki states agents as primary audience.

### Cited Findings
- Codemaps: "Understand Code, Before You Vibe It" — human comprehension framed against vibe coding; also @-mentionable as agent context — [Cognition blog: Codemaps](https://cognition.com/blog/codemaps)
- BMAD v7 framing: "You make the calls, so you understand what you ship" — [docs.bmad-method.org](https://docs.bmad-method.org/); but its project-context block targets agent behaviour; humans write, adopt, audit and retire rules — [BMAD Theory of Project Context](https://docs.bmad-method.org/existing-codebases/theory-of-project-context/)
- Kiro presents steering as context for Kiro, but recommends explaining why decisions were made and reviewing steering changes like code — [Kiro docs: Steering](https://kiro.dev/docs/steering/)
- OpenWiki: wiki is durable context for coding agents; humans can browse Markdown and a local visualizer — [LangChain OpenWiki overview](https://docs.langchain.com/oss/openwiki/overview)
- CodeBoarding targets PR reviewers and architecture documentation, plus coding-agent prompts — [GitHub CodeBoarding](https://github.com/CodeBoarding/CodeBoarding)
- RepoAgent targets teams without documentation staff — [GitHub RepoAgent](https://github.com/OpenBMB/RepoAgent)
- Cline Memory Bank: Cline's "only link to previous work"; user can read and edit — [Cline docs](https://docs.cline.bot/prompting/cline-memory-bank)
- GSD map-codebase is input for GSD's own planning (`new-project`, `plan-phase`); no explicit human audience stated — [map-codebase.md](https://raw.githubusercontent.com/gsd-build/get-shit-done/main/commands/gsd/map-codebase.md)

### Inferences
- No framework found that makes a shared human architecture picture a first-class, gated part of the agent workflow (e.g. a review step on the architecture diff before merge). CodeBoarding's PR comment comes closest, but it is informational.
- Software-factory frameworks (GSD, BMAD, Spec Kit, Agent OS, Tessl, superpowers) treat architecture as input to planning, captured once (brownfield onboarding) and then implicitly via feature specs. None keeps a living system-level map updated after each change by default.

### Gaps
- No user surveys found on whether teams actually read the generated maps.

## Known weaknesses reported by users and research (staleness, hallucinated architecture, cost)

### Takeaway
Three recurring problems: LLM-written wikis hallucinate architecture, especially where code has no docs; generated pages are not refreshed when the repo changes; and always-loaded context files rot and may lower agent success while raising cost.

### Cited Findings
- OpenWrt maintainer: DeepWiki "frequently produces hallucinations and factual errors", including misleading architecture or dependency information; a generated page is not regenerated when the repo is updated — [OpenWrt forum](https://forum.openwrt.org/t/important-consideration-deepwiki-ai-generated-docs-may-contain-inaccuracies/249471)
- HN commenters: DeepWiki hallucinated when a name no longer matched what code does; LLVM results "incomplete to just plain incorrect"; good where it regurgitates code docs, "rather bad or simply missing" elsewhere — [HN thread](https://hn.svelte.dev/item/45002092); [HN thread 2](https://hn.svelte.dev/item/45884169)
- Scala contributors complain of "AI slop claiming to be documentation" — [Scala contributors forum](https://contributors.scala-lang.org/t/ai-slop-claiming-to-be-documentation/7382)
- Blog critique: code wikis are "documentation theater"; useful for orientation, not real docs — [passo.uno](https://passo.uno/ai-wikis-docs-teather-as-a-service/)
- Context rot study (Treude & Baltes, arXiv 2606.09090, June 2026): 23.0% of 356 sampled repos (95% CI 18.8–27.2%) had at least one stale code-element reference in AI config files (CLAUDE.md, AGENTS.md, .cursorrules, Copilot instructions); 230 of 18,048 references (1.27%) stale; Copilot instructions and CLAUDE.md highest rates. Manual check of 50 flags: 64% genuine, 24% false positive. Detection: regex identifiers, `git grep` at first commit and HEAD; "lightweight enough to run in continuous integration". Roadmap includes architecture-consistency checks and deterministic detection plus LLM repair — [arXiv 2606.09090](https://arxiv.org/html/2606.09090)
- Gloaguen et al. (ICLR 2026): LLM-generated context files tend to reduce task success vs no context and raise inference cost by over 20%; developer-written files improve only ~4% on average; recommend minimal requirements only — [arXiv 2602.11988](https://arxiv.org/html/2602.11988v1); ICLR abstract says "no improvement" — [ICLR 2026](https://iclr.cc/virtual/2026/10021142)
- Swark: LLM can produce cycles that break Mermaid syntax — [gitee mirror of swark](https://gitee.com/mirrors_buger/swark)
- Cost: DeepWiki Medium ~5–10 ACUs, High ~20–40 ACUs per wiki — [Devin docs](https://docs.devin.ai/work-with-devin/deepwiki); CodeBoarding Action jobs up to 180 min and need an LLM key per run — [CodeBoarding-action](https://github.com/CodeBoarding/CodeBoarding-action); RepoAgent default gpt-3.5-turbo, stronger models suggested for quality — [RepoAgent](https://github.com/OpenBMB/RepoAgent)
- Tessl regeneration engine called "non-deterministic" by a reviewer — [codemyspec Tessl review](https://codemyspec.com/blog/tessl-review)
- Generated `/init` output: reviewers advise checking commands, "a wrong test command is worse than none" — [codewithandrea](https://codewithandrea.com/videos/should-you-use-init/)

### Inferences
- Mitigations seen in tools map onto these weaknesses: grounding claims in versioned evidence (OpenWiki Claims), static analysis for structure with LLM only for naming (CodeBoarding), verified small rule blocks instead of descriptive maps (BMAD), freshness badges (Factory: 7-day threshold; GSD intel: 24h STALE), and PR-gated updates (OpenWiki PR, CodeBoarding comment).
- Separating the human-facing architecture picture from always-loaded agent context is supported by both the BMAD design choice and the Gloaguen et al. results.

### Gaps
- No systematic accuracy audit of DeepWiki or deepwiki-open; evidence is anecdotal plus one competitor benchmark (CodeWiki).
- No user reports found on CodeBoarding PR-diff accuracy or noise.
- No cost figures found for GSD map-codebase runs (four parallel agents).
