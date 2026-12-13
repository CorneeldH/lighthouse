# Deterministic architecture diagrams per CI run / PR (Go + Python)

Scope: tools and practices to (a) derive architecture views from source, (b) keep layout stable between runs, (c) show an architecture diff in a PR, (d) enforce architecture rules (fitness functions). Focus: Go (lighthouse) and Python monorepo (paia). Research date 2026-12-11; 15 tool calls. Several tool details came from search snippets or READMEs without a release date; those are marked.

## 1. Which tools produce module/dependency views from Go and Python code, and in which formats?

### Takeaway
Go: `goda` (DOT, package-set algebra), `godepgraph` (DOT, possibly Mermaid), `go-arch-lint graph` (SVG from the declared architecture), `depdog graph` (DOT/Mermaid, multi-language), `go-structurizr` (C4 PlantUML from a scraped object graph). Python: `pydeps` (DOT/SVG + JSON deps), `tach show` (DOT, web), `import-linter`/`grimp` (graph as library, no picture), `depdog`. Native Mermaid/d2/C4 output is rare; DOT is the common denominator, and a small script that turns a sorted edge list into Mermaid/d2 is the usual glue.

### Cited Findings
**Go**
- `goda` subcommands: `graph`, `list`, `cut`, `tree`, `weight`, `weight-diff`, `exec`; graph output is piped to Graphviz: `goda graph "github.com/loov/goda/..." | dot -Tsvg -o graph.svg` — [goda README](https://github.com/loov/goda)
- `goda` has a package-selection expression language: `./...`, `:import`, `:import:all`, `:all`, set ops `+`/`-` (e.g. `pkg/...:all - golang.org/x/tools/...`), functions `reach(...)`, `shared(...)`, `deadcode(...)`, `goos=windows(...)`, `-std` to include stdlib; `-type edges` gives a `go mod graph`-like edge list customisable with `-f` — [goda README](https://github.com/loov/goda)
- goda README warns "the exact syntax of the command line arguments has not yet been finalized" — [goda README](https://github.com/loov/goda)
- `goda graph -cluster -short` emits each package-tree level as a DOT `subgraph cluster_<path>`; cross-cluster edges use `lhead` — [Debian source dot.go](https://sources.debian.org/src/goda/0.5.7-1/internal/graph/dot.go), [cmd.go](https://sources.debian.org/src/goda/0.5.7-1/internal/graph/cmd.go)
- Known crash in `WriteClusters` with `goda graph -cluster -short` on a private module (fix version unknown) — [goda issue #62](https://github.com/loov/goda/issues/62)
- `godepgraph` generates Go package dependency graphs in Graphviz DOT; one source also claims Mermaid output, pkg.go.dev page mentions only DOT — [pkg.go.dev godepgraph](https://pkg.go.dev/github.com/kisielk/godepgraph) (Mermaid claim unverified)
- `go-arch-lint graph` renders from the same `.go-arch-lint.yml` used by `check`; types `flow` (default) and `di` (`--type di`); default output `./go-arch-lint-graph.svg`; flags `--arch-file`, `--project-path`, `--include-vendors`, `--focus <component>` — [go-arch-lint docs (algolia mirror)](https://docsearch.algolia.com/mcp/docs/repo/fe3dback/go-arch-lint), [pkg.go.dev](https://pkg.go.dev/github.com/fe3dback/go-arch-lint)
- `depdog graph` outputs the dependency graph as DOT or Mermaid; depdog statically scans source (no build) and supports Go, Rust, Python, Kotlin, Java, Scala, Elm, Ruby, TS/JS with one rule format; v1.1.0 dated 21 Jul 2026, page says a newer module version exists — [pkg.go.dev depdog](https://pkg.go.dev/github.com/matterpale/depdog)
- `go-structurizr` (Krzysztof Reczek, Dec 2021): a small Go command instantiates the service; a scraper crawls from that object, YAML rules match components by name/package regex and assign name/description/tag (`APP`, `DOMAIN`, `DB`); a view renders `.plantuml`, then `plantuml` CLI makes PNG. Needs code that can be instantiated — [Three Dots Labs](https://threedots.tech/post/auto-generated-c4-architecture-diagrams-in-go/)
- `gomodblame` generates a Mermaid graph of how go.mod dependencies are pulled in (module level, not package level) — [pkg.go.dev gomodblame](https://beta.pkg.go.dev/github.com/qualidafial/gomodblame)

**Python**
- `pydeps`: `-o <file> -T svg|png`, `--show-dot`, `--dot-output <file>`, `--no-output`, `--show-deps` (JSON-ish mapping per module with `imported_by` etc.), `--deps-output <file>`, `--show-raw-deps`, `--externals` (JSON list of direct external deps) — [pydeps on PyPI](https://pypi.python.org/pypi/pydeps)
- `tach show` writes `tach_module_graph.dot`; `tach show --web` renders remotely from `tach.toml` contents (sends config off-machine); `tach report <path>` lists dependencies and usages; `tach map` produces JSON dependency maps — [tach README](https://raw.githubusercontent.com/tach-org/tach/main/README.md)
- A tach author on HN says `tach show --mermaid` produces Mermaid for local viewing; the README does not document it — [HN comment](https://hn.svelte.dev/item/43174041), [tach README](https://github.com/tach-org/tach)
- import-linter builds its graph with grimp; for rules beyond built-in contracts, write grimp-based pytest tests next to `lint-imports` — [import-linter docs](https://import-linter.readthedocs.io/en/stable/readme.html), [Platform Django template guide](https://platform-django-template.readthedocs.io/en/latest/4-guides/module-boundary-enforcement.html)

### Inferences
- For a reproducible "drawn the same every time" pipeline, the safest primitive is a **sorted edge list** (goda `-type edges`, pydeps `--show-deps` JSON, tach `map` JSON, depdog `--format json`), committed or stored as an artefact; the picture is a rendering of that file. Diffs then become text diffs of edges.
- Package-level graphs of a whole Go module or Python monorepo are too large to read; teams collapse to "components" (go-arch-lint components, tach modules, import-linter layers, depdog components). The rule config doubles as the grouping for the diagram.
- depdog is the only tool found that covers both Go and Python with one config plus graph and diff commands; it is young (2026) and single-maintainer-looking, so maturity is a risk.

### Gaps
- go-callvis, go-cleanarch, emerge, pyreverse: not verified in this run (no tool calls left). From memory only: go-callvis renders call graphs via Graphviz in an interactive web server; pyreverse (pylint) emits UML class/package diagrams (DOT, PlantUML, and in recent versions Mermaid); emerge exports graphs for a D3 web view and GraphML. Verify before use.
- Native d2 or Structurizr/LikeC4 output from any Go/Python code analyser: none found.
- Tach maintenance: README content sits at both `tach-org/tach` and `gauge-sh/tach` with docs at docs.gauge.sh; no notice found clarifying who maintains it now.

## 2. Architecture-as-code (Structurizr, LikeC4, d2, Mermaid C4): combining a hand model with code-derived facts

### Takeaway
The hand-written model (Structurizr DSL, LikeC4) carries the C4 context/container level; code-derived facts enter either through generators that emit model fragments (Structurizr component finder for Java, go-structurizr for Go) or through a separate checker that compares model and code (Archyl drift score, rule linters). No Go/Python tool was found that checks a Structurizr or LikeC4 model against imports directly; the practical bridge is "rule file = component map", rendered and checked by the same tool.

### Cited Findings
- Structurizr DSL supports `!docs` and `!adrs` to attach Markdown/AsciiDoc docs and ADRs to workspace, software system or container — [Structurizr ADRs](https://docs.structurizr.com/dsl/adrs), [DSL language reference](https://docs.structurizr.com/dsl/language)
- Structurizr component finder reverse-engineers components with BCEL + JavaParser and pluggable matching rules, reachable via Java API and the `!components` DSL keyword; JVM only; full docs early access on Patreon — [Component finder](https://docs.structurizr.com/java/component), [introduction (Spring PetClinic example)](https://docs.structurizr.com/java/component/introduction)
- LikeC4 is a DSL describing architecture as one model compiled into multiple diagrams; CI via CLI and GitHub Actions — [LikeC4 repo](https://github.com/likec4/likec4), [likec4/actions](https://github.com/likec4/actions)
- `likec4 validate` checks syntax and layout drift (outdated manual layout), exits non-zero; `--no-layout` skips the layout check; `likec4 export png -o <dir>` uses Playwright screenshots — [LikeC4 CLI docs](https://likec4-docs-astro.pages.dev/tooling/cli)
- LikeC4 docs suggest a preview build in CI to compare diagrams with the previous/main build (pattern, not a built-in drift detector) — [LikeC4 CLI docs](https://likec4-docs-astro.pages.dev/tooling/cli)
- Archyl computes a deterministic 0–100 drift score by checking that each documented system maps to a repo, each container to a directory, each code element to an existing file, and both ends of each relationship still exist; uses only path-existence checks via the Git provider API; GitHub Action `archyl-com/actions/drift-score@v1` with a threshold (example 70, suggested start 50–60); SaaS with API key — [DEV: Architecture drift detection](https://dev.to/eko/architecture-drift-detection-keep-your-code-aligned-with-design-kae)
- Thoughtworks podcast: Structurizr/C4 diagram source cannot enforce constraints, "we can't execute that particular diagram source code to enforce those constraints" — [Thoughtworks podcast: Architecture as code](https://www.thoughtworks.com/insights/podcasts/technology-podcasts/architecture-as-code)
- Example pipeline (May 2025): C4-PlantUML `.puml` sources in `.diagrams/`, GitHub workflow on `push` paths `'**/*.puml'`, installs graphviz + latest plantuml.jar, renders `java -jar plantuml.jar -tsvg -pipe`, commits `.images/` only when changed (`git diff --cached --quiet || git commit ...`) — [Christopher Bimson](https://christopher-bimson.github.io/2025/05/automating-architecture-diagrams)

### Inferences
- A workable split for lighthouse/paia: hand-write the L1/L2 (context, containers) in Structurizr DSL or LikeC4; generate the L3 (component/package) view from code via the rule tool's component map. The rule file (`.go-arch-lint.yml`, `tach.toml`, `.importlinter`, `depdog.yaml`) is the checked link between both.
- Downloading `plantuml.jar` "latest" in CI (as in the Bimson example) breaks determinism; pin the version.

### Gaps
- No source found on Backstage checking models against code for Go/Python.
- Mermaid C4 and d2 used as targets of generated architecture: no team write-up found.
- No 2024–2026 Simon Brown writing on model-vs-code checking surfaced.

## 3. Layout stability: same layout every run

### Takeaway
Two strategies: (1) auto-layout from a canonically sorted input with pinned renderer versions (deterministic in practice, but a single new node can reshuffle the picture), or (2) stored manual positions (Structurizr `workspace.json`, LikeC4 manual layout, d2 TALA `top`/`left`) that survive between runs but need drift checks and break on renames. Graphviz offers `ordering=out` and rank constraints; known bugs exist.

### Cited Findings
- Graphviz `ordering=out`: a node's out-edges appear left-to-right in input order; dot only; graph attribute overrides node attribute — [Graphviz ordering attr](https://graphviz.org/docs/attrs/ordering/)
- Known Graphviz bug #1152: `ordering=out` not obeyed in some cases; workaround with invisible `rank=same` edge and per-node `ordering=in` — [Graphviz forum](https://forum.graphviz.org/t/ordering-nodes-dot/280)
- d2 layout engines: dagre (default, bundled, layered, based on dot), ELK (more mature, maintained), TALA (designed for software architecture); choose with `--layout=elk` or `$D2_LAYOUT`; `top`/`left` position locking works only in TALA; container-to-child connections do not work in dagre — [d2 layouts](https://d2lang.com/tour/layouts/)
- A Rust port of d2 reports byte-for-byte matches with upstream golden boards across dagre, ELK and TALA (except XML declaration, version stamp, trailing newline), suggesting stable output for fixed input — [d2-rs](https://docs.rs/crate/d2-rs/0.1.7)
- Structurizr: positions are not in the DSL; they live in `workspace.json`; on re-parse layout is merged back from the existing `workspace.json`, and the merge cannot match renamed/recreated elements so positions get lost; `autoLayout` per view disables manual editing; if any view is manual, push `workspace.json` — [Structurizr manual layout](https://docs.structurizr.com/ui/diagrams/manual-layout), [troubleshooting](https://docs.structurizr.com/local/troubleshooting), [Lite workflow](https://docs.structurizr.com/lite/workflow)
- Manual layout in Structurizr produces large `workspace.json` diffs and hard git conflicts — [structurizr/cli discussion #162](https://github.com/structurizr/cli/discussions/162)
- LikeC4 detects outdated manual layout with `likec4 validate` — [LikeC4 CLI](https://likec4-docs-astro.pages.dev/tooling/cli)
- Bimson notes auto-layout "is not always aesthetic" and does not address stability between renders — [Christopher Bimson](https://christopher-bimson.github.io/2025/05/automating-architecture-diagrams)

### Inferences
- Determinism recipe (synthesis, not from one source): sort nodes and edges before emitting; emit a fixed node set per view (all declared components, also when they have no edges) so additions do not shift ranks; pin graphviz/d2/plantuml/mermaid-cli versions (container image); strip version stamps/timestamps from SVG before comparing; group into clusters by top-level component; use `rank=same` for each layer.
- "Same layout over time" for side-by-side comparison is better served by a fixed skeleton (component boxes with fixed positions, e.g. d2 `grid-rows`/TALA `top/left`, or a committed LikeC4/Structurizr manual layout) with edges colored by change, than by re-running a layered auto-layout on the whole graph.

### Gaps
- No primary source found stating dagre/ELK/Graphviz are deterministic across versions, or describing a seed option. Graphviz release-to-release layout changes not documented in results.
- Mermaid layout stability (dagre vs ELK in Mermaid) not researched.

## 4. Architecture diffs in PRs

### Takeaway
Ready-made PR-comment actions exist mainly for JS/TS (dependency-cruiser-report-action, delta-typescript-graph-action). For Go and Python, `depdog diff --since origin/<base> --format github` + `gh pr comment` is the closest off-the-shelf option. Otherwise the pattern is DIY: compute edge sets at base and head, diff them, render added/removed edges as Mermaid in one sticky comment.

### Cited Findings
- `MH4GF/dependency-cruiser-report-action@v2` (JS/TS): on `pull_request`, needs `permissions: pull-requests: write`; appends changed file paths to the cruise script: `--output-type mermaid --config <cfg> <changed files>`; inputs `config-file`, `cruise-script`, `package-manager`, `working-directory`; requires dependency-cruiser ≥ 11.10.0 — [README](https://github.com/MH4GF/dependency-cruiser-report-action)
- Mermaid text fits directly into a PR comment (unlike SVG/PNG); node IDs are hex by default, `minify: false` makes them readable — [DEV write-up](https://dev.to/mh4gf/visualize-typescript-dependencies-of-changed-files-in-a-pull-request-using-127j)
- `delta-typescript-graph-action` renders changed files and related dependency files as Mermaid in the PR — [repo](https://github.com/ysk8hori/delta-typescript-graph-action)
- `depdog diff --since <ref>` shows cross-component import edges added/removed relative to a git ref, flags boundary crossings, always exits 0; formats `github` (Markdown), `sarif`, `json` (stable schema, sorted delta). Workflow:
  ```yaml
  - name: Architecture diff
    run: |
      go run github.com/matterpale/depdog/cmd/depdog diff \
        --since origin/${{ github.base_ref }} --format github > diff.md
      gh pr comment ${{ github.event.number }} --body-file diff.md
    env: { GH_TOKEN: ${{ github.token }} }
  ```
  — [pkg.go.dev depdog](https://pkg.go.dev/github.com/matterpale/depdog)
- Practice: update one existing PR comment instead of posting new ones, and only when the diff changes — [Medium: Surfacing PR hidden changes](https://medium.com/@cycki/surfacing-pull-request-hidden-changes-but-for-lazy-people-196d825519c9)
- `e18e/action-dependency-diff` compares package dependencies (not module imports) between two refs — [repo](https://github.com/e18e/action-dependency-diff)
- `synapsecns/git-changes-action` exports the list of Go modules changed in a PR, optionally with dependents — [docs](https://synapsecns.github.io/sanguine/contrib/git-changes-action)
- `goda weight-diff` compares binary size across versions (size, not structure) — [goda README](https://github.com/loov/goda)
- LikeC4: preview build in CI to compare against main build — [LikeC4 CLI](https://likec4-docs-astro.pages.dev/tooling/cli)

### Inferences
- DIY for lighthouse (Go): `goda list`/`goda graph -type edges` (or `go list -deps -json`) at `origin/main` and `HEAD`, collapse packages to components, `sort -u`, `comm -13`/`comm -23` for added/removed, render Mermaid with added edges in green, removed dashed red. For paia (Python): `pydeps --show-deps --no-output` JSON or `tach map`/grimp at both refs, same diff.
- A committed "architecture snapshot" file (sorted edges) gives a snapshot test for free: CI regenerates it and fails or comments if it differs; the PR diff of that file is the architecture diff.

### Gaps
- No Go- or Python-specific Marketplace action besides depdog found. CodeSee (closed 2024, from memory, unverified here) not researched.
- No published "architecture snapshot test" write-up by a named engineering team found.

## 5. Fitness functions / ArchUnit-style checks for Go and Python

### Takeaway
Go: go-arch-lint (YAML components + `check` + `graph`), arch-go (YAML rules or inside `go test`), depdog (allow/deny/boundaries, baseline ratchet). Python: import-linter (`layers`, `independence`, `forbidden` contracts via `lint-imports`), tach (declared deps, public interfaces, no cycles), grimp for custom pytest rules. In go-arch-lint, tach and depdog the rule file also defines the diagram's nodes, which ties checks and pictures together.

### Cited Findings
- go-arch-lint compares the actual (code) dependency graph with the desired graph in YAML — [go-arch-lint docs](https://docsearch.algolia.com/mcp/docs/repo/fe3dback/go-arch-lint)
- arch-go: `arch-go.yml` with `version`, `threshold`, `dependenciesRules`; rules match packages by pattern with `shouldOnlyDependsOn` / `shouldNotDependsOn` over internal, standard and external deps; compliance and coverage thresholds default 100%; `arch-go describe` prints rules; can run inside `go test` via its API — [arch-go repo](https://www.github.com/fdaines/arch-go), [pkg.go.dev](https://pkg.go.dev/github.com/arch-go/arch-go)
- depdog: components by path glob with `allow`/`deny`, `boundaries` to isolate a group in one line, `default` fallback, `severity: warn`, `skip` patterns, `depdog baseline` ratchet fails only on new violations, pre-commit installer, LSP, MCP server, TUI — [pkg.go.dev depdog](https://pkg.go.dev/github.com/matterpale/depdog)
- import-linter: `layers` (higher may import lower, not reverse; e.g. `mypackage.high`, `.medium`, `.low`), `independence` (no imports either direction, including indirect chains); `lint-imports` exits 1 on violation; options `--contract`, `--no-cache`, `--show-timings`; v2.0 adds `exclude_type_checking_imports` — [import-linter docs](https://import-linter.readthedocs.io/en/stable/contract_types/), [layers](https://import-linter.readthedocs.io/en/stable/contract_types/layers/), [usage v2.0](https://import-linter.readthedocs.io/en/v2.0/usage.html)
- tach: enforces imports only from declared dependencies (`depends_on` in `tach.toml`), cross-module calls via public interface, no cycles; `tach check` exits non-zero with file:line; written in Rust — [tach README](https://raw.githubusercontent.com/tach-org/tach/main/README.md), [PyPI](https://pypi.org/project/tach/)
- Thoughtworks Radar "architectural fitness function" technique blip dates from May 2018 and is not on the current Radar; ArchUnit blip notes Java only — [Radar: fitness function](https://www.thoughtworks.com/en-cl/radar/techniques/architectural-fitness-function), [Radar: ArchUnit](https://thoughtworks.com/radar/tools/archunit)
- Thoughtworks podcast: most fitness functions are "10 or 15 lines of scripting code", not elaborate frameworks — [Thoughtworks podcast](https://www.thoughtworks.com/insights/podcasts/technology-podcasts/architecture-as-code)
- Article "The dependency rule written as a CI check in Go" exists (not fetched) — [DEV](https://dev.to/gabrielanhaia/the-dependency-rule-written-as-a-ci-check-in-go-51co)

### Inferences
- The rule file is the shared object: it names components (diagram nodes), states allowed edges (diagram "should" edges), and the checker reports actual edges. Rendering "allowed vs actual" in one diagram (actual edges black, violations red, allowed-but-unused grey) links fitness function and picture.
- lighthouse already has a scheduled `architecture-scan` skill; a sorted edge snapshot plus a go-arch-lint or depdog config would make that scan comparable per run.

### Gaps
- go-cleanarch, `kcmvp/archunit`, `go-arctest` not examined beyond search titles ([kcmvp/archunit](https://pkg.go.dev/github.com/kcmvp/archunit), [go-arctest](https://itnext.io/go-arctest-simplifying-architecture-testing-in-go-projects-d059361de5cc)).
- No Radar blip found for import-linter, tach, LikeC4 or d2 (live Radar not checked).
- "Building Evolutionary Architectures" (2nd ed.) not consulted directly.

## 6. Real examples of per-run diagrams in docs sites as a time series

### Takeaway
No public example found of a team publishing code-derived architecture diagrams per run as a time series in MkDocs or Docusaurus. Closest: committed rendered SVGs in the repo (git history is the time series), LikeC4 preview builds compared to main, and versioned docs via `mike`.

### Cited Findings
- Bimson pipeline commits rendered SVGs to `.images/` and embeds them in READMEs; source control gives history and diff — [Christopher Bimson](https://christopher-bimson.github.io/2025/05/automating-architecture-diagrams)
- `mike` deploys multiple MkDocs versions to a git branch; deploying one version overwrites only that version — [mike on PyPI](https://pypi.python.org/project/mike/)
- mkdocs-network-graph-plugin graphs documentation pages/links, not code modules — [PyPI](https://pypi.org/project/mkdocs-network-graph-plugin/)
- LikeC4 has GitHub Actions for building/deploying the static diagram site — [likec4/actions](https://github.com/likec4/actions)

### Inferences
- A time series can be built from: per-commit edge snapshot files (JSON/TSV) on `main`, a docs-build step (MkDocs hook or Docusaurus plugin) that renders each snapshot with the same fixed skeleton, and a page listing snapshots by date/tag. Metrics per snapshot (edge count, cross-component edges, violations, cycles) give a chart that is easier to compare than pictures.

### Gaps
- No engineering-team blog (2023–2026) describing architecture diagram time series found; no pydeps/goda MkDocs plugin found.
