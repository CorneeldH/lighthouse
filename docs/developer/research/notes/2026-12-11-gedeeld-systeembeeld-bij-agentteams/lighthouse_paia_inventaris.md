# Current state: system-overview mechanisms in lighthouse and paia (local inventory, 2026-12-11)

Method: read-only inspection of local files plus `git log -1 --format=%cd -- <path>` for freshness. No forge/API calls, so whether scheduled jobs actually ran on the hosts, and whether humans comment on their outputs, is not visible here (see Gaps). Sources are cited as absolute path plus line, in code spans. They are not markdown links because the repo hook `md-link-check` blocks absolute links in `.md` files.

## Lighthouse: which mechanisms produce or maintain a picture of the system?

### Takeaway
Lighthouse has four families. (1) Architecture docs whose tables and one mermaid area-dependency graph are generated from `go list`, and whose CI step fails on drift; the prose around them is hand-written. (2) A static "kaarten" site of five working maps plus one planned map. Its JSON is hand-written, held to `pack/` by node tests, and published to GitHub Pages. (3) Scheduled LLM jobs: `map-planned` runs daily and `architecture-scan` runs quarterly. A `map-refresh` job exists but lighthouse does not schedule it for itself. (4) Operational views: the `serve` SPA (Controller, Priorities, Telemetry tabs), `lighthouse report` and Playwright e2e tests with a manual screenshot script.

### Cited Findings

**Architecture docs (generated block plus hand-written prose)**
- `docs/architecture/README.md` is the system doc. It holds a hand-written intro paragraph, then a block between `<!-- lighthouse:begin architecture -->` and `<!-- lighthouse:end architecture -->`. That block holds an area table (8 areas: core, dispatcher, init, meta, packs, product, server, usage) and a `mermaid graph LR` of area-to-area dependencies. — `/home/corneel/repositories/lighthouse/docs/architecture/README.md:1-68` (block at :14-68)
- It is the only mermaid diagram in `docs/architecture/`. A grep count of "mermaid" gives 1 for README.md and 0 for each of the 8 area docs. — `/home/corneel/repositories/lighthouse/docs/architecture/README.md:43`
- The block is generated. `SystemBlock` writes the area table and the `mermaid graph LR` edges. `AreaBlock` writes per area a "Unit | Description" table (packages, skills, paths) plus "Depends on / Used by". — `/home/corneel/repositories/lighthouse/internal/architecture/generate.go:127-196`
- The edges are derived from code. `deps` counts an edge when a package owned by area A imports a package owned by area B. A package with zero owners or two owners is skipped. — `/home/corneel/repositories/lighthouse/internal/architecture/generate.go:54-77`
- The import data comes from `go list -tags e2e -json ./...`. — `/home/corneel/repositories/lighthouse/internal/architecture/repo.go:35`, `/home/corneel/repositories/lighthouse/internal/architecture/repo.go:176-221`
- The CLI has two subcommands: `lighthouse architecture generate` ("Write the generated blocks of the architecture docs") and `lighthouse architecture check` ("Check the architecture docs against the repo"). — `/home/corneel/repositories/lighthouse/internal/cli/architecture.go:12-90`
- `Check` checks four things:
  - every package and skill is owned by an area;
  - the generated block matches;
  - size limits (system doc 100 lines, area doc 300 lines, summary 120 characters);
  - the prose: heading order, invariants with a test reference or "(no test yet)", and repo paths in code spans that must exist.
  - Sources: `/home/corneel/repositories/lighthouse/internal/architecture/check.go:11-60`, `/home/corneel/repositories/lighthouse/internal/architecture/prose.go:18-31`, `/home/corneel/repositories/lighthouse/internal/architecture/prose.go:119-120`, `/home/corneel/repositories/lighthouse/internal/architecture/prose.go:172`
- CI runs `go run ./cmd/lighthouse architecture check` as the step "architecture docs match the code (docs/architecture/, #726)". — `/home/corneel/repositories/lighthouse/.github/workflows/ci.yml:221-223`
- The config key is `[paths] architecture = "docs/architecture"`. — `/home/corneel/repositories/lighthouse/lighthouse.toml:43`
- Each area doc has YAML front matter (area, summary, packages, skills, paths), the generated block, and hand-written sections in a fixed order. In English the headings are: What it does, Main flows, Invariants, Where to start reading, Rejected approaches, Known pitfalls. — `/home/corneel/repositories/lighthouse/docs/architecture/core.md:1-12`, `/home/corneel/repositories/lighthouse/docs/architecture/core.md:169-246`, `/home/corneel/repositories/lighthouse/docs/architecture/server.md:21-115`
- "Main flows" is prose that names files, for example "Gather, decide, apply ... `gather.go`, `snapshot.go` ... `decide.go` ... `apply.go`". It contains no diagram. — `/home/corneel/repositories/lighthouse/docs/architecture/dispatcher.md:76-84`
- `docs/developer/areas/*.md` is a separate layer of hand-written, Dutch "direction" docs per area (Crux, Leidend beleid, Bewust niet). They are not architecture. — `/home/corneel/repositories/lighthouse/docs/developer/areas/core.md:1-35`
- The architecture docs and their generator were introduced on 2026-12-07 in commit 0b58cf5b7, "feat(architecture): architectuurdocs per area en systeem, met generator en check (#748)". — git log on `/home/corneel/repositories/lighthouse/docs/architecture/README.md`
- Decision records: there is no ADR directory. The closest equivalents are:
  - the "Rejected approaches" section in each area doc;
  - "Bewust niet" in the area direction docs;
  - ~70 dated specs in `docs/developer/planning/specs/`.
  - Source: `/home/corneel/repositories/lighthouse/docs/developer/planning/specs/` (directory listing)

**Kaarten (static map site, `docs/site/`)**
- Spec of 2026-10-27, issues #99–#104, defines six maps:
  - K1 the chain;
  - K2 inside a session;
  - K3 your repo after init;
  - K4 the system and the roadmap;
  - K5 per harness;
  - K6 the configuration.
  - Source: `/home/corneel/repositories/lighthouse/docs/developer/planning/specs/2026-10-27-kaarten-design.md:1-19`
- The spec chose approach 1: "Statische site, data met de hand, dekkingstests". Approach 2, a generator that derives the inventory from `pack/`, was deferred, "zeker voor de roadmap". A "Roadmap uit GitHub" view is listed under "Later". — `/home/corneel/repositories/lighthouse/docs/developer/planning/specs/2026-10-27-kaarten-design.md:314-323`, `/home/corneel/repositories/lighthouse/docs/developer/planning/specs/2026-10-27-kaarten-design.md:393-400`
- The spec names a known risk: "De dekkingstest ziet een chip die ontbreekt, maar niet een tekst die niet meer klopt." Each chip therefore carries a `source` so that "een review hem kan nalopen". — `/home/corneel/repositories/lighthouse/docs/developer/planning/specs/2026-10-27-kaarten-design.md:418-421`
- What was built:
  - pages `loop.html`, `session.html`, `repo.html`, `system.html` and `config.html`, plus `chain.html`, `install.html` and `reference.html`;
  - the shared component `map.js` and `map.css`;
  - data in `docs/site/data/{loop,session,repo,system,config,packs}.json`.
  - The index shows Map 5 "Per harness" as `status-planned` (#103), with no link.
  - Sources: `/home/corneel/repositories/lighthouse/docs/site/index.html:95-125`, `/home/corneel/repositories/lighthouse/docs/site/` (listing)
- Data shape:
  - `loop.json`: 7 phases, 35 chips, 11 handoffs, 8 routes;
  - `session.json`: 6 phases, 36 chips, 13 routes;
  - `system.json`: "What you have once lighthouse is installed, and what happens when you work", 3 steps and 3 sections;
  - `repo.json`: 19 rows;
  - `config.json`: "Every key of lighthouse.toml and host.toml".
  - Source: `/home/corneel/repositories/lighthouse/docs/site/data/` (parsed locally)
- No code in the repo writes `docs/site/data/*.json`. A grep for writers found only readers:
  - the node tests in `docs/site/test/*.test.mjs` (coverage, links, packs, config, loop, session, repo, system);
  - `ci/loop_roadmap`;
  - `internal/scheduled/mapplanned`.
  - Source: `/home/corneel/repositories/lighthouse/docs/site/test/` (listing)
- The node site tests run in the test gate when a commit touches `docs/site/`, `pack/`, `internal/`, `cmd/`, `tools/` or `build.yml`. — `/home/corneel/repositories/lighthouse/lighthouse.toml:45-48` (the `[test_gate] command`)
- Publishing: `pages.yml` deploys `docs/site` to GitHub Pages on every push to main that touches `docs/site/**`, and on manual dispatch. — `/home/corneel/repositories/lighthouse/.github/workflows/pages.yml:1-40`
- Roadmap layer of the loop map:
  - Label `loop` has Document `docs/site/data/loop.json` and Planned `milestone`. — `/home/corneel/repositories/lighthouse/docs/developer/labels.md:26-28`, `/home/corneel/repositories/lighthouse/docs/developer/labels.md:31-63`
  - The `loop-roadmap.yml` workflow (`go run ./ci/loop_roadmap`) checks two things. Main mode: every planned item names an open `loop` issue. PR mode: a PR that closes a `loop` issue must touch `loop.json`. — `/home/corneel/repositories/lighthouse/.github/workflows/loop-roadmap.yml:1-40`, `/home/corneel/repositories/lighthouse/ci/loop_roadmap/main.go:1-20`

**Scheduled jobs (`[[schedule]]`, run by `lighthouse tick`)**
- Lighthouse schedules two jobs for itself:
  - `map-planned`, cron `0 5 * * *` (daily 05:00);
  - `architecture-scan`, cron `0 6 1 1,4,7,10 *` (quarterly), with `labels = ["2-area:core"]`.
  - Source: `/home/corneel/repositories/lighthouse/lighthouse.toml:118-131`
- `map-planned` puts open issues that carry a planned-document label onto that map as `planned` items. The skill is `/lighthouse-map-planned`, the toolset is `Read Write Edit Glob Grep` and the limit is 30m.
  - It posts questions and decisions as issue comments headed `🗺 Kaart · map-planned`. A question about a wish also gets `needs_mind`.
  - It ends in a PR, as every scheduled run does.
  - Sources: `/home/corneel/repositories/lighthouse/docs/tick.md:954-1000`, `/home/corneel/repositories/lighthouse/pack/core/skills/map-planned/SKILL.md:1-15`, `/home/corneel/repositories/lighthouse/internal/scheduled/mapplanned/mapplanned.go:24-40`
- `architecture-scan` scans for "ondiepe modules" (shallow modules). Its input is git-log hotspots over a 3-month window (the 200 busiest files).
  - It leaves one decision issue labelled `needs_mind` with ranked deepening candidates. Each claim is marked `[nagemeten: …]`, `[niet nagemeten]` or `[niet meetbaar vanaf hier]`.
  - It skips when `origin/<default>` equals the `base` in the open scan issue's marker. It changes no code.
  - Sources: `/home/corneel/repositories/lighthouse/docs/tick.md:1002-1070`, `/home/corneel/repositories/lighthouse/pack/core/skills/architecture-scan/SKILL.md:1-25`
  - The skill is adapted from mattpocock/skills `improve-codebase-architecture` (MIT). — `/home/corneel/repositories/lighthouse/pack/core/skills/architecture-scan/SKILL.md:4-9`
- `map-refresh` keeps a `/gsd-map-codebase` snapshot fresh.
  - Defaults: `map_dir` `.planning/codebase`, 7 documents (STACK, INTEGRATIONS, ARCHITECTURE, STRUCTURE, CONVENTIONS, TESTING, CONCERNS).
  - A drift gate scores changed files plus 10 × new directories under `drift_paths`. Below 25 it skips, up to 150 it runs a fast map, above that a full map.
  - Behaviour follows paia's former `scripts/codebase_map_refresh.py`.
  - Lighthouse's own `lighthouse.toml` does not schedule it.
  - Sources: `/home/corneel/repositories/lighthouse/docs/tick.md:862-906`, `/home/corneel/repositories/lighthouse/internal/scheduled/maprefresh/maprefresh.go:1-6`
- `reflect` writes a document of skill candidates from session prompts. It is about skills, not about the system picture. — `/home/corneel/repositories/lighthouse/docs/tick.md:908-952`

**Report / verslag**
- `lighthouse report day|week|month` lists from the forge, each item with a link:
  - merged PRs and closed issues ("Gedaan");
  - open PRs with status, and issues newly added to milestones ("Gaande");
  - failed scheduled runs, read from `lighthouse.db`.
  - It contains no diagrams. It is off by default.
  - Sources: `/home/corneel/repositories/lighthouse/docs/report.md:1-11`, `/home/corneel/repositories/lighthouse/docs/report.md:80-131`
- Lighthouse enables it with `sink = "file"`, `dir = "docs/developer/verslag"`. — `/home/corneel/repositories/lighthouse/lighthouse.toml:113-117`
- The README says that generated reports go into `day/`, `week/` and `month/`, and that "Het commando commit niets: een mens commit het bestand". — `/home/corneel/repositories/lighthouse/docs/developer/verslag/README.md:7-9`
- `docs/developer/verslag/` contains only `README.md`: no report has been committed. No workflow or `[[schedule]]` runs `lighthouse report`. A grep in `.github/workflows` and `pack/core` found no caller. — `/home/corneel/repositories/lighthouse/docs/developer/verslag/` (listing)
- The README says there is deliberately no roadmap document; the roadmap is the milestones in rank order on the forge. — `/home/corneel/repositories/lighthouse/docs/developer/verslag/README.md:13-16`

**`lighthouse imports`**
- `internal/importcheck` is a gate on undeclared direct imports. Per language:
  - Go: `go mod tidy -diff`, classified as indirect-import or missing-require;
  - Python: deptry;
  - Node: knip, "unlisted" category only.
  - It does not build or expose a module graph. The only module-graph consumer is `internal/architecture` (via `go list`, above).
  - Source: `/home/corneel/repositories/lighthouse/internal/importcheck/` (package doc comments in `importcheck.go`, `golang.go`, `node.go`, `python.go`)

**Web UI (`lighthouse serve`) and its tests**
- The SPA has the tabs Controller, Priorities and Telemetry. — `/home/corneel/repositories/lighthouse/web/src/components/Tabs.tsx:5-9`
- The Priorities tab lays out the issue/milestone dependency graph with dagre. It reads `forge.Planning`, which is REST only, with ETags. — `/home/corneel/repositories/lighthouse/web/src/components/priorities/layout.ts:1-15`, `/home/corneel/repositories/lighthouse/docs/priorities.md:1-8`
- Playwright e2e tests in `web/e2e/ui.e2e.ts` run against a built binary and a fake GitHub. They cover lists, usage, errors, theme and the telemetry tab, about 11 tests. — `/home/corneel/repositories/lighthouse/web/playwright.config.ts:1-11`, `/home/corneel/repositories/lighthouse/web/e2e/ui.e2e.ts:17-228`
- CI runs them with `LIGHTHOUSE_BIN=... npm run e2e`. — `/home/corneel/repositories/lighthouse/.github/workflows/ci.yml:419-423`
- Screenshot capture is manual. `npm run screenshot` runs `web/e2e/screenshot.mjs` ("Screenshot of the running UI for the README and the DoD"), which defaults to `docs/images/ui-m2.png`. No workflow calls it. — `/home/corneel/repositories/lighthouse/web/package.json:17-18`, `/home/corneel/repositories/lighthouse/web/e2e/screenshot.mjs:1-12`
- Committed images:
  - `docs/images/ui-m1.png` (2026-10-27);
  - `ui-m2.png` (2026-11-13), used in README.md:35;
  - `ui-telemetry.png` (2026-11-25), used in docs/telemetry-ui.md:9;
  - `docs/images/issue-156/` (install/index page shots).
  - Source: git log on each file
- No video capture exists: a grep for `recordVideo` and `video` in config and test files found nothing relevant.

### Inferences
- The only artefact derived from code is the area table and dependency graph in `docs/architecture/`. It is a module-level view at 8-area granularity, and CI enforces it on every PR. Everything else that explains behaviour is hand-written: the area prose, the "Main flows", and the kaarten JSON. Those parts are held only by existence and coverage tests, not by semantic checks.
- Every lighthouse mechanism that maintains a picture targets agents or CI correctness. None of them puts a rendered picture in front of a human at a regular moment, except the `architecture-scan` issue. That issue is quarterly, `needs_mind`, and textual, not visual.

### Gaps
- I could not see whether `map-planned` or `architecture-scan` has actually produced PRs or a scan issue. That needs forge access, which was out of scope. The `architecture-scan` skill's last commit is 2026-12-08, and the first quarterly slot after that is 2027-01-01, so a run is unlikely to have happened yet. This is an inference from cron plus date, not a verified fact.
- I could not verify how often the Pages site is visited or reviewed.

## Lighthouse: freshness, generated vs hand-written, and human review

### Takeaway
The generated architecture block is always current: CI fails otherwise, and the last commit was 2026-12-09. The hand-written kaarten JSON ranges from 2026-11-16 (`system.json`) to 2026-12-09. None of it has a human review routine. A human sees it only when touching a PR, the Pages site or a `needs_mind` issue.

### Cited Findings

The table lists last-commit dates (`git log -1 --format=%cd`).

| Artefact | Kind | Trigger / cadence | Last commit |
|---|---|---|---|
| `docs/architecture/README.md` block + mermaid | generated from `go list` (`architecture generate`), CI-checked | every PR (ci.yml:221-223) | 2026-12-08 (668102a4e) |
| `docs/architecture/*.md` prose | hand-written (agent/human), structure CI-checked | with code PRs | dir 2026-12-09 (c5c71cfa9) |
| `docs/site/data/loop.json` | hand-written; roadmap layer filled by `map-planned` (LLM) | daily 05:00 + loop-roadmap workflow on issues/PRs | 2026-11-25 |
| `docs/site/data/session.json` | hand-written, coverage tests | on change | 2026-12-08 |
| `docs/site/data/repo.json` | hand-written, coverage tests | on change | 2026-12-07 |
| `docs/site/data/config.json`, `packs.json` | hand-written, coverage tests | on change | 2026-12-09 |
| `docs/site/data/system.json` (K4) | hand-written | on change | 2026-11-16 |
| architecture-scan issue | LLM-written | quarterly | not observable locally |
| `docs/developer/verslag/` | generated by `lighthouse report` (manual run, human commits) | none scheduled | only README, 2026-11-23 |
| UI screenshots | manual Playwright script | ad hoc | 2026-10-27 / 2026-11-13 / 2026-11-25 |

- Review points that exist:
  - the architecture-scan issue carries `needs_mind` and keeps rejected candidates via checkboxes (`- [x] Afgewezen`). — `/home/corneel/repositories/lighthouse/docs/tick.md:1040-1052`
  - map-planned questions go to issue comments plus `needs_mind`. — `/home/corneel/repositories/lighthouse/docs/tick.md:983-991`
  - the K3 and K4 spec required Corneel to approve every sketch, but only once, at build time. — `/home/corneel/repositories/lighthouse/docs/developer/planning/specs/2026-10-27-kaarten-design.md:402-408`
- Scheduled GitHub workflows (cron) exist only for `release-train` (hourly at :17) and `pins` (Monday 05:17). Neither produces a system picture. — `/home/corneel/repositories/lighthouse/.github/workflows/release-train.yml:17`, `/home/corneel/repositories/lighthouse/.github/workflows/pins.yml:16`

### Inferences
- `system.json` (K4, "The system") is the oldest map data, at 2026-11-16. Since then the architecture docs (2026-12-07), the scheduled jobs and several features have landed. Its own spec notes that the coverage test cannot catch stale text, so K4 is the map most likely to lag.

### Gaps
- No local evidence shows whether anyone reads the Pages site or the generated mermaid graph on a schedule.

## Paia: which mechanisms produce or maintain a picture of the system?

### Takeaway
Paia has a broader human-facing set:
- hand-written mermaid architecture docs (dependency view and data flow);
- 17 inline ADRs plus 6 dated decision files;
- an LLM-written `gsd-map-codebase` snapshot, now refreshed by lighthouse's `map-refresh` job;
- a YAML-driven "systeemkaarten" set with six lenses (brillen) plus an intake explorer, rendered by Zensical macros;
- a hand-written HTML map of the agentic chain;
- two GitHub workflows that keep the map data honest when issues close.

The docs site is Zensical, not MkDocs. It is served live on the Beelink.

### Cited Findings

**Architecture docs (hand-written)**
- `overview.md` describes "the *dependency graph* (which module imports which)". It has 4 hand-written mermaid diagrams:
  - Three-Layer Model (Integration, Domain, Foundation), at line 11;
  - Meeting Pipeline, at line 85;
  - Dictation Pipeline, at line 96;
  - Morning Routine, at line 106.
  - It also has a Module Overview, Dependency Rules and a Web Dashboard Architecture section.
  - Its last commit is 2026-10-24.
  - Source: `/home/corneel/repositories/personal_ai_agent/docs/developer/architecture/overview.md:1-142`
- `application-flow.md` is the data-flow view (Intake, Nexus, Flow). It contains per-module status tables (✅/🔨/📋 with issue links) and a "Where the gaps are" section.
  - It calls itself "a **living document**": the visual map lives in `systeem/`, and this document keeps the module tables. "Update it when features land."
  - It currently contains 0 mermaid blocks. Its last commit is 2026-11-21.
  - Sources: `/home/corneel/repositories/personal_ai_agent/docs/developer/architecture/application-flow.md:1-12`, `/home/corneel/repositories/personal_ai_agent/docs/developer/architecture/application-flow.md:202-228`
- `decisions.md`, "Architecture Decision Records", holds 17 numbered decisions inline (Decision / Why / Trade-off). Last commit 2026-11-07. — `/home/corneel/repositories/personal_ai_agent/docs/developer/architecture/decisions.md:1-25`
- `docs/developer/decisions/` holds 6 dated decision files (2026-06-27 to 2026-08-24). Last commit 2026-08-24. — `/home/corneel/repositories/personal_ai_agent/docs/developer/decisions/` (listing)
- `docs/ROADMAP.md` is an ASCII vision diagram of Intake → Nexus → Flow on Beelink infrastructure. Last commit 2026-11-02. — `/home/corneel/repositories/personal_ai_agent/docs/ROADMAP.md:1-12`
- Other hand-written explainers:
  - `docs/developer/walkthroughs/meeting-processing-pipeline.md` (2026-11-01);
  - `docs/developer/explanations/pipeline-explorer.html` with 10 JS flow files: audio, dictation, email, entity-linking, llm-routing, meeting, and others (2026-10-24);
  - `docs/developer/areas/*.md`, 9 direction docs (2026-11-29).
  - Sources: `/home/corneel/repositories/personal_ai_agent/docs/developer/walkthroughs/meeting-processing-pipeline.md:1-5`, `/home/corneel/repositories/personal_ai_agent/docs/developer/explanations/pipeline-explorer/flows/` (listing)

**Codebase map (LLM-written, scheduled)**
- `docs/developer/codebase/index.md` says:
  - "Machine-written snapshot ... produced by the `gsd-map-codebase` mapper agents and mirrored here from `.planning/codebase/` ... **Do not edit these files by hand**".
  - "Last refresh: **2026-11-01**, Mode: **fast**, Drift: **25**, Previous map commit `e452582d`".
  - There are 7 documents: STACK, INTEGRATIONS, ARCHITECTURE, STRUCTURE, CONVENTIONS, TESTING, CONCERNS.
  - Source: `/home/corneel/repositories/personal_ai_agent/docs/developer/codebase/index.md:1-24`
- `ARCHITECTURE.md` front matter has `last_mapped_commit: 4aaef07d…` and "Analysis Date: 2026-11-01". — `/home/corneel/repositories/personal_ai_agent/docs/developer/codebase/ARCHITECTURE.md:1-6`
- Refresh history of `docs/developer/codebase`:
  - 2026-09-01: full, drift 872;
  - 2026-10-01: full, drift 1180;
  - 2026-10-27: full, drift 1220;
  - 2026-11-01: fast, drift 25;
  - after that, only incidental edits on 2026-11-07.
  - Source: git log on `/home/corneel/repositories/personal_ai_agent/docs/developer/codebase`
- `scripts/codebase_map_refresh.py` and `deploy/beelink/codebase-map-refresh.timer` no longer exist. Two commits removed them on 2026-11-19:
  - 531dbd277, "chore(beelink): timers en scripts van map-refresh en reflect weg";
  - 48f0d9973, "feat(lighthouse): codebase-map en reflect als geplande runs, eigen timers weg (#1784)".
  - Source: git log `--diff-filter=D` on those paths in `/home/corneel/repositories/personal_ai_agent`
- Their replacement is the paia `lighthouse.toml` `[[schedule]] name = "codebase-map"`, `job = "map-refresh"`, cron `0 4 1 * *`, `publish_dir = "docs/developer/codebase"`. — `/home/corneel/repositories/personal_ai_agent/lighthouse.toml:60-73`
- `index.md` still says: "Refreshes run monthly from `deploy/beelink/codebase-map-refresh.timer` ... see `scripts/codebase_map_refresh.py`". Both files are gone. — `/home/corneel/repositories/personal_ai_agent/docs/developer/codebase/index.md:13-14`

**Systeemkaarten: six brillen plus the intake explorer (YAML data, rendered by macros)**
- Spec of 2026-11-21 (#1792). Intent: the system idea existed only as ASCII and mermaid in `application-flow.md`. Corneel wants to show it simply to others (colleagues, Npuls, LinkedIn) and in full to himself "als denk- en prioriteringskaart". One map carried too many axes, hence six lenses (brillen). — `/home/corneel/repositories/personal_ai_agent/docs/developer/planning/specs/2026-11-21-systeemkaarten-brillen-design.md:9-30`
- The six brillen:
  1. Het idee (SVG, no states or issue numbers);
  2. Hoe het werkt (technical SVG, Beelink as an engine band);
  3. De Nexus door ACE;
  4. Kenniswerk;
  5. Ritmes (rows realtime / daily / nightly / weekly / monthly / quarterly / trigger);
  6. Bronnen naar betekenis.
  - Source: `/home/corneel/repositories/personal_ai_agent/docs/developer/planning/specs/2026-11-21-systeemkaarten-brillen-design.md:191-234`
- Data: `docs/systeem/kaarten/kaart.yaml`, schema `kaart/1`, 1062 lines, 85 `onderdelen`. Each has a `stand`: 22 `draait`, 33 `deels`, 21 `idee` (by grep count).
  - Rule: `draait` must point to a `pad` or a `verwijzing`; `deels` must point to an `issue`.
  - The `brillen:` section starts at line 749.
  - Sources: `/home/corneel/repositories/personal_ai_agent/docs/systeem/kaarten/kaart.yaml:1-30`, `/home/corneel/repositories/personal_ai_agent/docs/systeem/kaarten/kaart.yaml:749-1008`
- Validation: `tests/unit/test_kaart.py::test_kaart_klopt` checks paths, references, route IDs, and that a running onderdeel only has flowing steps. — `/home/corneel/repositories/personal_ai_agent/docs/systeem/kaarten/kaart.yaml:17-18`, `/home/corneel/repositories/personal_ai_agent/tests/unit/test_kaart.py:184-475`
- Intake explorer: `docs/systeem/intake.yaml`, schema `verkenner/1`, 1862 lines.
  - Each step has `zone` (`mac-iphone | cloud-extern | beelink | github`) and `status` (`stroomt | kan-stil-uitvallen | ontbreekt | nog-niet-uitgezocht`).
  - Each repo step has `pad + symbool`, "nooit een regelnummer".
  - Source: `/home/corneel/repositories/personal_ai_agent/docs/systeem/intake.yaml:1-20`
- Line numbers are derived from code at render time. `zoek_regel` turns path plus symbol into a line number, and `controleer` checks that it exists. — `/home/corneel/repositories/personal_ai_agent/src/docs_site/verkenner.py:8-9`, `/home/corneel/repositories/personal_ai_agent/src/docs_site/verkenner.py:436-474`
- Rendering: `docs_macros.py` registers the Zensical macros `planning_pages`, `verkenner(area)`, `kaart(bril)` and `kaart_tegels()`, via `src/docs_site/kaart.py` and `verkenner.py`. — `/home/corneel/repositories/personal_ai_agent/docs_macros.py:19-20`, `/home/corneel/repositories/personal_ai_agent/docs_macros.py:65-95`
- `docs/systeem/index.md` calls `{{ kaart_tegels() }}`: "zes manieren om hetzelfde systeem te bekijken". — `/home/corneel/repositories/personal_ai_agent/docs/systeem/index.md:1-14`

**Docs site (Zensical, with no `mkdocs.yml`)**
- `zensical.toml`:
  - `site_dir = "site"` (gitignored);
  - extra CSS and JS for kaarten and verkenner;
  - `watch = ["src", "deploy/beelink", "apps", "scripts", ".claude/skills"]` so that derived line numbers re-render;
  - an explicit `nav` guarded by `tests/unit/test_docs_nav.py`;
  - macros module `docs_macros`.
  - Sources: `/home/corneel/repositories/personal_ai_agent/zensical.toml:1-76`, `/home/corneel/repositories/personal_ai_agent/zensical.toml:239-240`
- `mkdocs.yml` does not exist and has no git history in this repo.
- Served live: `deploy/beelink/docs-site.service` runs `uv run zensical serve --dev-addr 100.76.126.126:8123`, Tailscale-only. Route "static build plus webserver" was rejected. The dashboard embeds it as a `/docs` iframe. — `/home/corneel/repositories/personal_ai_agent/deploy/beelink/docs-site.service:1-14`, `/home/corneel/repositories/personal_ai_agent/deploy/beelink/docs-site.service:49`
- No GitHub workflow builds or deploys the docs site. A grep for `zensical` in `.github/workflows` found nothing.

**Agentic-lighthouse map (hand-written HTML)**
- `docs/developer/agentic-lighthouse.md` puts the development chain (issue to merged PR) on one map:
  - 15 stations in swim lanes per zone: GitHub, Beelink, Harness, Repo, Extern;
  - hand-written HTML/CSS (`.sf-` classes);
  - "Dit is een **verwijzende kaart, geen tweede bron** ... Wijkt deze kaart af van de bron, dan heeft de bron gelijk en is de kaart verouderd."
  - Last commit 2026-11-29.
  - The only test that references it is `tests/unit/test_docs_theme.py`.
  - Source: `/home/corneel/repositories/personal_ai_agent/docs/developer/agentic-lighthouse.md:1-40`

**Workflows that keep map data honest (not generators)**
- `kaart-issues.yml` (#1798) runs `scripts/kaart_issues.py` in two modes:
  - PR mode fails when a PR closes a `kaart` issue without touching `kaart.yaml`, or while that issue is still `issue:` on the map;
  - safety-net mode (on issues, label and push events) fails when an `issue:` on the map is not an open issue with label `kaart`, and comments on close or unlabel.
  - It has no schedule. It runs on the self-hosted Beelink runner.
  - Source: `/home/corneel/repositories/personal_ai_agent/.github/workflows/kaart-issues.yml:1-40`
- `verkenner-status.yml` (#1594): on `issues: closed`, it posts a comment naming the explorer step and its status "zodat de data niet stilletjes veroudert". — `/home/corneel/repositories/personal_ai_agent/.github/workflows/verkenner-status.yml:1-30`
- Other workflows: `apps.yml`, `ci.yml`, `nightly-tests.yml`, `quality-baseline-ratchet.yml`, `release-train.yml`, `roborev.yml`, `sync-shaping-board.yml` and others. None generates docs or diagrams. This is based on file names plus the zensical grep; the bodies of the other workflows were not read in full. — `/home/corneel/repositories/personal_ai_agent/.github/workflows/` (listing)

**E2E / Playwright status**
- `testing.md` lists marker `e2e`, "Browser tests requiring Playwright", as not run in pre-commit. Command: `uv run pytest -m e2e` after `uv sync --extra e2e && playwright install`. — `/home/corneel/repositories/personal_ai_agent/docs/developer/testing.md:38`, `/home/corneel/repositories/personal_ai_agent/docs/developer/testing.md:44`
- The evaluation recommends a two-tier approach:
  - Tier 1 now: NiceGUI `user_simulation` smoke tests;
  - Tier 2 later: Playwright for "visuele verificatie", "Al toegevoegd als `[e2e]` optional dependency".
  - Last commit 2026-06-02.
  - Source: `/home/corneel/repositories/personal_ai_agent/docs/developer/tool-evaluation-e2e-testing.md:1-30`, `/home/corneel/repositories/personal_ai_agent/docs/developer/tool-evaluation-e2e-testing.md:108-122`
- `pyproject.toml` declares `e2e = ["playwright>=1.40.0"]` and the marker. — `/home/corneel/repositories/personal_ai_agent/pyproject.toml:100-102`, `/home/corneel/repositories/personal_ai_agent/pyproject.toml:151`
- Only tier 1 exists: `tests/integration/test_web_smoke.py` uses `nicegui.testing.user_simulation`. A grep found no test file using `playwright` or `pytest.mark.e2e` under `tests/`. — `/home/corneel/repositories/personal_ai_agent/tests/integration/test_web_smoke.py:9-26`

### Inferences
- Paia has two parallel status models for the same system:
  - the per-module status tables in `application-flow.md`;
  - the `stand` of each onderdeel in `kaart.yaml`.
  - The brillen spec acknowledges this and defers the merge to a separate issue (spec Niet-doelen). The two can therefore diverge.
  - Sources: `/home/corneel/repositories/personal_ai_agent/docs/developer/planning/specs/2026-11-21-systeemkaarten-brillen-design.md:32-40`, `/home/corneel/repositories/personal_ai_agent/docs/developer/architecture/application-flow.md:8-12`
- The intake explorer's `zone` field is the closest thing either repo has to a deployment view. The agentic-lighthouse map's zone lanes are a second one, limited to the dev chain. Neither is generated from deploy files.

### Gaps
- I could not determine whether the lighthouse `map-refresh` run on 2026-12-01 skipped (drift < 25) or did not run. There is no commit to `docs/developer/codebase` after 2026-11-07, and run records live in the host's `lighthouse.db`.
- I did not read the full content of `overview.md` against the current `src/` layout. Its last commit (2026-10-24) is the refactor that phased out `src/dictation`, yet it still has a "Dictation Pipeline" mermaid section (line 94). Whether that section is still accurate was not verified.

## Paia: freshness, generated vs hand-written, and human review

### Takeaway
Paia's freshest system pictures are the YAML-driven kaarten (2026-11-21/22) and `agentic-lighthouse.md` (2026-11-29). The architecture overview (2026-10-24) and the codebase map (content 2026-11-01) are older. The codebase map's own index is stale about its refresh mechanism. Review happens only event-driven, through issue-close comments and PR checks. There is no scheduled human review of any picture.

### Cited Findings

| Artefact | View | Kind | Trigger / cadence | Last commit |
|---|---|---|---|---|
| `architecture/overview.md` | module dependency (3 layers) + 3 data-flow pipelines, mermaid | hand-written | ad hoc | 2026-10-24 |
| `architecture/application-flow.md` | data flow + per-module status | hand-written "living document" | "when features land" | 2026-11-21 |
| `architecture/decisions.md` + `decisions/` | ADRs | hand-written | ad hoc | 2026-11-07 / 2026-08-24 |
| `codebase/*.md` | stack, structure, architecture, concerns | LLM-written (`/gsd-map-codebase`) | monthly, drift-gated (`map-refresh` via lighthouse tick) | content 2026-11-01 |
| `systeem/kaarten/kaart.yaml` (6 brillen) | conceptual + roadmap state (draait/deels/idee) | hand-written YAML, rendered by macros, validated by tests | `kaart-issues` workflow on issue/PR events | 2026-11-22 |
| `systeem/intake.yaml` | intake routes with zone (where it runs) and status | hand-written YAML; line numbers derived from code at render | `verkenner-status` comment on issue close | 2026-11-09 |
| `agentic-lighthouse.md` | dev chain, 15 stations × 5 zones | hand-written HTML | ad hoc | 2026-11-29 |
| `ROADMAP.md` | vision ASCII | hand-written | ad hoc | 2026-11-02 |
| `reflect/*-skill-kandidaten.md` | skill candidates (not system picture) | LLM-written | biweekly `reflect` job | 2026-12-07 |

- Sources for the dates: git log on each path under `/home/corneel/repositories/personal_ai_agent/docs/`.
- `ARCHITECTURE.md` (codebase map) mentions an application-level "weekly review (Sunday 07:00)". That is a feature of the product (`src/agents/scheduler.py`), not a review of the system docs. — `/home/corneel/repositories/personal_ai_agent/docs/developer/codebase/ARCHITECTURE.md:183`

### Inferences
- The `map-refresh` gate is drift-based. Its output is a PR with LLM-written docs, which the tick merges when green (paia `lighthouse.toml:60-61`: "Elke run eindigt in een PR die de tick zelf merget als hij groen is"). So a refreshed codebase map can land with no human reading it.

### Gaps
- I could not check who reads the Beelink docs site, or how often. There is no local evidence.

## What is absent in both repos

### Takeaway
Neither repo has any of the following:
- per-PR or per-run generated diagrams;
- diagram diffs;
- a generated deployment view;
- click-through videos;
- a scheduled human review routine for the system picture.

The only per-PR picture mechanism is lighthouse's `architecture check`, which fails on drift but shows no diff image. The only partial deployment views are hand-written: paia's `zone` fields and agentic-lighthouse lanes.

### Cited Findings
- **Per-PR / per-run diagrams**:
  - In lighthouse, `architecture check` in CI only verifies that the generated block matches. It renders nothing into the PR. — `/home/corneel/repositories/lighthouse/.github/workflows/ci.yml:221-223`
  - `pages.yml` deploys the hand-written site on push to main, not per PR. — `/home/corneel/repositories/lighthouse/.github/workflows/pages.yml:1-12`
  - In paia, no workflow builds docs. A grep for `zensical` in `.github/workflows` found nothing.
- **Diagram diffs**: no mechanism found in either repo. The lighthouse mermaid is text in the PR diff and nothing more. — `/home/corneel/repositories/lighthouse/docs/architecture/README.md:43-68`
- **Deployment view**:
  - lighthouse's architecture docs cover module areas only, and its kaarten cover chain, session, repo, system and config;
  - paia has partial hand-written zone tagging in `intake.yaml` (`zone: mac-iphone | cloud-extern | beelink | github`) and in `agentic-lighthouse.md` (5 zones);
  - deploy units live in `deploy/beelink/*.service|*.timer|*.container`, each with a `*-verification.md`, but nothing aggregates them into a picture.
  - Sources: `/home/corneel/repositories/personal_ai_agent/docs/systeem/intake.yaml:10-12`, `/home/corneel/repositories/personal_ai_agent/docs/developer/agentic-lighthouse.md:12-20`, `/home/corneel/repositories/personal_ai_agent/deploy/beelink/` (listing)
- **Click-through videos / screenshots**:
  - lighthouse has Playwright e2e tests in CI, but takes no video. Screenshots come only from the manual `npm run screenshot`. — `/home/corneel/repositories/lighthouse/web/e2e/screenshot.mjs:1-4`, `/home/corneel/repositories/lighthouse/.github/workflows/ci.yml:419-423`
  - paia has no Playwright tests at all; Playwright is "Tier 2 — Later". — `/home/corneel/repositories/personal_ai_agent/docs/developer/tool-evaluation-e2e-testing.md:115-118`
- **Weekly review routine**:
  - lighthouse's `report week` exists, but no schedule runs it and no report has been committed. — `/home/corneel/repositories/lighthouse/docs/developer/verslag/README.md:7-9`
  - the only recurring human-facing system artefact is the quarterly `architecture-scan` `needs_mind` issue. — `/home/corneel/repositories/lighthouse/lighthouse.toml:126-131`
  - paia has no equivalent. Its `lighthouse.toml` schedules only `map-refresh` and `reflect`, and has no `[paths] architecture`, no `architecture-scan`, no `map-planned` and no `[report]`. — `/home/corneel/repositories/personal_ai_agent/lighthouse.toml:60-80`, `/home/corneel/repositories/personal_ai_agent/lighthouse.toml:108-114`
- **Lighthouse's own adoption gaps**:
  - lighthouse does not run `map-refresh` on itself; its `lighthouse.toml` has no such `[[schedule]]`. — `/home/corneel/repositories/lighthouse/lighthouse.toml:118-131`
  - paia has not adopted `lighthouse architecture generate/check`: there is no `[paths] architecture`. That subcommand only lists Go packages (`go list`), so it does not apply to paia's Python code as written. — `/home/corneel/repositories/lighthouse/internal/architecture/repo.go:176-177`
- **Generated from code**: only lighthouse's area table and mermaid dependency graph. Paia's explorer line numbers are also derived from code, but its diagrams are not. Everything else in both repos is hand-written or LLM-written.

### Inferences
- Both repos guard their pictures against existence drift: a missing chip, a closed issue still marked planned, an ownerless package, a dead path. They do not guard against semantic drift, meaning text that no longer describes behaviour. Lighthouse's kaarten spec says so explicitly (`/home/corneel/repositories/lighthouse/docs/developer/planning/specs/2026-10-27-kaarten-design.md:418-421`). Paia's agentic-lighthouse map defers to "de bron".
- Two concrete stale spots are visible in local files today:
  - paia `docs/developer/codebase/index.md:13-14` points to a removed timer and script;
  - lighthouse `docs/site/data/system.json` (K4) has not changed since 2026-11-16.

### Gaps
- Forge-side signals were out of scope: open `needs_mind` scan issues, `map-planned` comments, closed-issue comments from `verkenner-status`. They would show whether any human review actually happens.
