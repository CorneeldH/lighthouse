# Changelog

All notable changes to lighthouse. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); how versions are
chosen is in [docs/releasing.md](docs/releasing.md). The release workflow writes the sections below from the
fragments in `changelog.d/`; never edit a released section by hand.

## [v0.30.0] - 2026-12-29

### Added

- Scratchpads of Claude Code can live on disk instead of tmpfs: `lighthouse tick` warns when they are on tmpfs and names the `CLAUDE_CODE_TMPDIR` setting that fixes it, local controller runs write to `~/.cache/lighthouse/scratch`, and a kenn-forge profile does with `scratch_tmpdir = true` in `host.toml`. The tick removes the directories of ended sessions there after 3 days without a change.

### Changed

- `lighthouse init` meldt `gitleaks` nu als ontbrekende tool op `standard` en `strict`, waar `secret-scan` aan staat; op `light` niet. De installatiegids en `docs/getting-started.md` noemen de tool.
- De installatiegids voor agents vraagt het niveau nu altijd als eigen keuze, vóór de eerste dry run (`--level`), met de aanbeveling van `lighthouse history` of `light`. Ontbrekende tools en Superpowers vraagt de gids pas na de dry run, uit de `missing dependency:`-regels; Codex alleen op `strict`, de testgate vanaf `standard`, de labels alleen op `light`. `docs/getting-started.md` heeft een installatietabel per tool en OS, met `pwsh`, `PSScriptAnalyzer`, `osv-scanner`, `gitleaks` en een stap voor de Store-stub van `python3` op Windows. De CI-job `guide-init` doorloopt de gidsstappen op Linux en Windows, en tests koppelen de gids aan de niveaus en elke vereiste tool aan een installatiecommando per OS.

### Fixed

- On a new host `lighthouse review-run` now writes `gpt-6.3-astra` as the reviewer model in `~/.codex-specreview/config.toml`, because Codex refuses `gpt-5.6-sol` with a ChatGPT account. An existing `config.toml` is left as it is: if it still names `gpt-5.6-sol`, change its `model` line yourself.
- `lighthouse init` waarschuwt niet meer over de testgate als `commit-test-gate` uit staat. Bij een genegeerde `.claude/` (met of zonder slash, ook `/.claude`) noemt init de regels (`!.claude/`, `.claude/*`, `!.claude/<onderdeel>`) waarna `git check-ignore -q` stil is.

## [v0.29.0] - 2026-12-29

### Added

- Een test bewijst dat `lighthouse sensitive-refs check` geen waarde, pad of regel achterlaat in de state-map met levellog en telemetrie, ook niet bij een treffer in de bestandsnaam (#1170).
- New skill `frontend-stack` in the node pack: it sets the stack for a new frontend (React, TypeScript, Vite, TanStack Router and Query, shadcn/ui, pnpm, Biome, a client generated from OpenAPI) and yields to the stack a repository already has (#1303).
- Het gereedschap `gremlins` (mutatietests, #620) is gepind in `lighthouse.toml`, en `docs/scores.md` legt vast dat #620 de meting `test.mutation.score` wordt over een `cli_run`.
- `lighthouse telemetry mutation --package <pad> --report <bestand>` schrijft de mutatiescore (`test.mutation.score`, 0 tot 1) van één Go-package als score-record over een `cli_run`; dezelfde dag opnieuw draaien schrijft niets nieuws.
- De webinterface heeft een toegankelijkheidspoort (WCAG 2.2 AA): een lintregel, axe-controles, een toetsenbordronde en een controle op live regio's houden regels UI-23 tot en met UI-30 af.
- The Components tab separates *Adopted (besluit)* from *Adopted (verwerkt)*: after the merge, `measure-recovery` judges whether each adopted plan or spec finding changed its artefact section, and records the verdict as the score `adopted_realized`.
- `lighthouse architecture generate` and `check` keep the architecture docs in `docs/architecture/` in step with the code.
- Decision point adopt: an agent may adopt or reject candidates in the decision issues of scheduled jobs (default human, ceiling three per round); a judge per decision point can be set in host.toml.
- Decision point design: an agent may let a brainstorm run work out an issue without a human, at triage gate 4c and at a brainstorm handoff (default human, one headless brainstorm run per issue); a judge can be set in host.toml.
- Decision point permission: an agent may allow one tool on one path inside the run's worktree after a permission prompt (default human, one allow per tool and path per session).
- Decision point resume: after an Investigated with needs_session an agent may continue the work without a human (default human, ceiling two).
- Een `blocked_external`-issue kan een datum krijgen met `lighthouse state label <nr> blocked_external --until <JJJJ-MM-DD>` of `--check-on <JJJJ-MM-DD>`: de tick haalt het label de dag na de datum weg, of vraagt op de datum om een nieuwe blik, en de Prioriteiten-kaart toont de datum.
- De telemetrie leest Codex- en OpenCode-sessies via agentsview, als `[agentsview]` in `host.toml` aan staat. Het coverage-overzicht noemt per harness het aantal sessies, of de reden waarom er geen is (agentsview niet ingesteld, uit, niet bereikbaar, vraagt authenticatie of leest geen Codex). Claude Code-telemetrie verandert niet.
- Een catalogus van alle onderdelen (`catalog.json`) en perspectieven die ernaar verwijzen: `[[map]]`-blokken in `lighthouse.toml` beschrijven ze. `lighthouse map check` vergelijkt catalogus en perspectieven met de code (geen netwerk, geen model) en `lighthouse map generate` vult wat ontbreekt en de velden die uit de code volgen; CI draait de check op elke PR.
  
  De nieuwe geplande job `map-review` legt wekelijks `what` en `why` van de catalogus tegen de code achter elke `ref` en past alleen die tekst aan, voor de items waarvan de code veranderde (hoogstens `max_items` per run, de rest in de volgende). Een item dat niet te herstellen is komt in een beslisissue. Zie `docs/tick.md`, *Job `map-review`*.
- `lighthouse direction check|refs` and `lighthouse architecture check` take `--json` and print the findings in one shared envelope (`status`, `findings`, optional `details` and `reason`); exit codes are unchanged.
- `lighthouse architecture affected|closes`, `map check`, `imports check|baseline` and `lint check` take `--json` and print their findings in the shared envelope; baseline findings of `imports check` go to `details.baseline`, and exit codes are unchanged.
- A red job on an own PR can now be rerun once on the head of a human decision (`flaky`) through the new `ci-rerun` decision point, with a ceiling of three reruns per head.
- The new scheduled job `ci-test-duration` watches the duration of the CI test jobs: when the median of the last 5 successful runs on the default branch is over `ci.test_duration_warn_minutes` (default 4, `"inf"` switches it off), it opens one issue per job with the label `ci-test-duration` and updates that issue on the next overrun. `ci.test_job_names` names the jobs to watch. See `docs/tick.md`, *Job `ci-test-duration`*.
- New commands `lighthouse questions` and `lighthouse returned` list the open questions and the returned issues in the terminal, the CLI counterpart of `GET /api/questions` and `GET /api/returned`; they read the forge fresh and need no running `serve`.
- `lighthouse coconut-audit` reports per gate and skill what it caught, how often it ran and what it cost, with a reason for everything it cannot measure.
- `lighthouse complexity check --require-tight` fails when a counter dropped below `complexity-baseline.toml`, so the PR that lowers the count also lowers the baseline with `lighthouse complexity tighten`. Lighthouse's own CI uses it; adopters add the flag to their CI step on `pull_request` (see `docs/complexity.md`).
- New command `lighthouse complexity check|show|tighten`: a function above the hard limit (cyclomatic 20, cognitive 25) is red, and the number of functions above 10 and 15 may not rise against `complexity-baseline.toml`; `//nolint` and `eslint-disable` do not exempt a function. The Stop hooks `go-complexity-gate` (pack `go`) and `node-complexity-gate` (pack `node`) measure the whole checkout at the end of a turn that touched Go or Node code, so existing debt above the hard limit blocks every such turn: after the upgrade, run `lighthouse complexity show`, fix the functions above the limit and run `lighthouse complexity tighten --init` (the gates are off at level `light`; see `docs/complexity.md`).
- Het pack `demo-video` heeft de opdracht `scan`, die faalt als de ElevenLabs-sleutel in een bestand van de videomap staat. De stille testrun bewaart video, ondertitels en beelden als bewijs (CI-artefact `demo-video-evidence`) en een extra test neemt een video op tegen een echte omgeving via `lighthouse serve`; zie `docs/demo-video.md`.
- Het nieuwe pack `demo-video` (`lighthouse init --pack demo-video`) maakt een demovideo met een Nederlandse ElevenLabs-stem, ondertitels in het Nederlands en het Engels en een AI-label, uit een `story.md` en een `record.py`. De skill `lighthouse-demo-video` loopt het werk stap voor stap af; zie `docs/demo-video.md`.
- Periodieke ontwerpmetingen: de geplande job `design-metrics` en het commando `lighthouse design-metrics measure` en `report` meten change amplification en hotspots van de repo, schrijven ze als score-records `design.*` en openen één beslisissue wanneer een as opvallend verschuift of stabiel genoeg is voor een ratelvoorstel. Instellingen staan in `[design_metrics]`.
- De ontwerpmetingen meten nu ook duplicatie: `lighthouse design-metrics measure` en de job `design-metrics` tellen klonen op genormaliseerde regels (instelbaar in `[design_metrics.duplication]`, `window` en `min_chars`), schrijven `design.duplication.{ratio,lines,clones}` als score-records en tonen de ratio in `report` en in het beslisissue.
- De ontwerpmetingen meten nu ook importlagen: contracten in `[[design_metrics.contracts]]` (`kind = "layers"`, een laag importeert alleen lagen eronder, of `kind = "forbidden"`) worden bij elke ronde getoetst voor Go, JS/TS en Python. `lighthouse design-metrics measure` en de job `design-metrics` schrijven `design.imports.violations` per contract als score-record en tonen het aantal overtredingen in `report` en in het beslisissue; zonder contracten staat de as op *geen contracten*. De Go-importparse is verhuisd naar het gedeelde package `internal/importparse`.
- The web UI of `lighthouse serve` now has a design system as its foundation: one source for the design tokens (`web/src/styles/tokens.css`), a rulebook `web/DESIGN.md` (UI-01 to UI-22) with patterns per task, and the `ui-standard` skill that loads before UI work. The lint rules for loose styles only warn for now; they become errors later.
- `tick`, `run`, `triage` and `state show` now accept `--json`: one line of JSON with the result of the command, so an agent can read the dispatcher without parsing the text. The text output and the exit codes do not change.
- De dispatcher houdt één plek vrij voor milestonewerk: een issue zonder open milestone start in een repo met een open milestone pas als er twee plekken vrij zijn. Zie `docs/tick.md`, *De rem*.
- `docs/architecture/factory.md` toont wat factory is, wat alleen deze repo is en wat onderweg erin is, en `lighthouse architecture closes` maakt een PR rood die een issue sluit dat nog onderweg staat.
- `/lighthouse-write-handoff` also offers the block as a suggested session with a start button where the harness supports it (Claude Code in VS Code: `suggestSession`). The block stays in the chat.
- In Priorities, click a shape in the legend to light up the issues with that status, or every blocked issue, in all four views. The other issues are dimmed and stay in place; click the shape again or press Escape to undo it.
- In de Inbox van `lighthouse serve` kun je een 🤖 Vraag beantwoorden en een item als gedaan melden, ook met `lighthouse state answer` en `lighthouse state done`.
- The first tab of the `lighthouse serve` UI is now the Inbox: the stacks *Needs action* and *Needs session* show what waits on you, and the Machine strip under them holds the former Controller blocks (brake faults, running, parked, queue, night, to clean up, scheduled failures), one to open at a time. `GET /api/inbox` and the new command `lighthouse inbox` serve the same two stacks; `#controller` still lands on the Inbox.
- `lighthouse inbox` toont ook open milestones zonder open issues, met hun Definition of Done.
- The Inbox machine strip has a queue *Waiting on issue* between *Queue* and *Night*: each line names the issue and what it waits on (`waits on 401`, `waits on PR 12`). The block only exists while an issue waits.
- `lighthouse init --local` installs lighthouse so that `git status` stays empty: the instruction block goes to `CLAUDE.local.md`, the hooks to `.claude/settings.local.json`, and the other files are excluded through `.git/info/exclude`. `lighthouse uninstall` undoes it. Not yet covered: new linked worktrees, Codex and OpenCode (#1065).
- In a new linked worktree of a local install, `lighthouse init --upgrade` lays the ignored lighthouse files down again (`lighthouse.toml`, hooks, skills, agents, `CLAUDE.local.md`, `.claude/settings.local.json`) without a conflict, and `lighthouse-start-issue` runs it for you; `git status` stays empty (#1065).
- `lighthouse serve` shows and changes settings in three layers (`lighthouse.toml`, stand, `host.toml`) in the *Steer* tab. A change in `lighthouse.toml` becomes a branch `settings/serve-*` and one stacked PR instead of a direct write; the CLI counterpart is `lighthouse config --all --json` and `lighthouse config set|pr|discard`. The `[controller]` check of the configuration is stricter: an unknown key in `[controller]` of `lighthouse.toml` now fails every normal load of the configuration (fix or remove the key), and that load error shows in the UI. The PR of a settings round needs no changelog fragment.
- The Python pack's ty-gate and the python-standard skill now take the ty version from an optional `.ty-version` file in the repository root (default: the pack pin 0.0.72), so a repo can pin another ty without editing a pack file.
- `[init] dependabot = false` in `lighthouse.toml` makes `lighthouse init` stop seeding `.github/dependabot.yml`, also on `init --upgrade`; `init` then reports `dependabot: skipped by lighthouse.toml`.
- Een rechtenprofiel in `host.toml` kan met `permission_mode = "bypassPermissions"` issue-runs zonder permissieprompts starten; standaard blijft `auto`.
- The tick defers starts and resumes while the host memory pressure (PSI `full` avg60 in `/proc/pressure/memory`) is at or above `dispatch.max_mem_pressure_pct` (default 5.0, `0` switches it off); a host without a readable PSI file is not braked.
- `lighthouse sensitive-refs check` finds references to specific parties, machines and accounts in tracked files: patterns from `.sensitive-refs.toml` and a per-repo name list kept outside the repo, with an opt-in component, a pre-push call and a CI workflow (#1170).
- With the `sensitive-refs` component on, forge writes (`lighthouse forge`, `post-artefact` and the controller's own comments) are checked against the patterns and the name list before a request leaves, and a controller run whose write was refused is returned with the fixed reason `reason_sensitive_refs` (#1170).
- `lighthouse init` installs a `lighthouse-architecture-check.yml` workflow at `standard` and `strict`, `lighthouse architecture check` refuses tracked files under the directories in the new `[paths] retired`, and `init` notes a `paths.specs` or `paths.plans` that git tracks (#1172).
- The tick defers starts and resumes while the host CPU pressure (PSI `some` avg60 in `/proc/pressure/cpu`) is at or above `dispatch.max_cpu_pressure_pct` (default 25.0, `0` switches it off); a host without a readable PSI file is not braked, and a running run is never slowed.
- `host.toml` `[codex_usage]` now caps the Codex review thresholds for every repo on the host (#1185).
- `lighthouse telemetry collect` reads the Claude Code transcripts of a repo into `lighthouse.db`: the setup (model, effort, versions, lane) and the tokens with an estimated cost per model, from `internal/telemetry/prices.toml`. A SessionStart hook, `telemetry-collect-check`, starts it per session, and `tick` collects the runs at most hourly (#375).
- `lighthouse serve` has a Telemetry tab: per component (plan and spec review, lane, model, harness) a comparison with its label (*Observed, not caused* or *Assigned by lighthouse*), a weekly timeline of cost, questions and recovery, a sortable list of trajectories with a detail view, and a coverage block that names every gap as *not measured* with its reason. `review-index` now records every review run in `review_runs`, also without findings, and `measure-recovery` records the route, area and PR size of each trajectory (#379).
- The tick proposes one issue per version change of superpowers, model or harness in `[telemetry] proposals_repo` of `host.toml`, and derives the change list from the setups; `VersionMarkers` supplies the markers for the timeline (#380).
- The scheduled job `architecture-scan` scans the architecture of a repository every quarter for shallow modules and leaves one `needs_mind` issue with ranked deepening candidates, each claim marked as measured or not; the skill `/lighthouse-architecture-scan` is part of the core pack (#386).
- The tick now opens one rolling upgrade issue in each repo whose installed pack is a minor or more behind the binary, and `/lighthouse-upgrade` has a controller mode, so dragging that issue to `Controller` produces the upgrade PR.
- `lighthouse history` reads the Claude Code transcripts of a repo and prints one JSON report: where pushes go, how work is tracked, memory, shell, hooks and worktrees, each with a meaning and a proposal, plus a recommended start level (`--sources`, `--since`, `--projects-dir`). It reads only. The agent install guide gets a History step that asks for consent per harness and uses the report to steer the level and the first choices (#491).
- `init` zet `autoMemoryEnabled` in `.claude/settings.json` op `false`, volgens de stand van de hook `memory-gate`, en controleert dat bestand nu altijd: een misvormde `settings.json` laat `init` ook mislukken als er geen hook verandert. `memory-gate` blokkeert een schrijfactie in een auto-memory-map van Claude Code, via `Edit`, `Write` of een Bash-commando; lezen blijft vrij. Op `light` logt hij alleen. `lighthouse memory scan` toont de memory-bestanden van de repo met een voorgestelde bestemming, en de skill `/lighthouse-migrate-memory` verdeelt ze per groep na akkoord over instructies, issues, docs en `host.toml` (#497).
- The controller asks a human with a 🤖 Question (`need: hands`) instead of returning the issue when a reason only needs a person's action, and a Returned that needs no human is first investigated by a read-only run that resumes the work with a Handoff or hands the issue over with a 🤖 Onderzocht (docs/tick.md, #546).
- The protocol gains the kind `🤖 Onderzocht` (fields `label` and `cause`), the reason `reason_investigate_wrote`, the run trigger `investigate` and the measure columns of an investigation run in the run table, the groundwork for the controller investigating a returned issue (#546).
- The close-issue skill documents `lighthouse ask --need mind|hands`: `hands` only for a question that asks a person to do something, `mind` (the default) for a decision (#546).
- De workflow-pusher pusht een workflow-wijziging zonder mens als die bij de bedoeling past (#551). Een pre-merge wijziging aan bestaande workflows zonder nieuw event, nieuwe action of pin, ruimere permission, nieuw secret, nieuwe runner, environment of image gaat met `[dispatch.workflow_push.intent]` in `host.toml` langs één intent-reviewer, die de diff weegt tegen issue, spec en plan; een `approve` pusht zonder security-review, ook in `shadow`. Staat de SHA al op origin, dan is de vloer groen zonder roborev-eis en zonder push. Een rode roborev-stap wordt een Herstel. Een Vraag van de review en `lighthouse level` zeggen welke reviewers of welke intent-toets ontbreken. Pusht iemand de branch met de hand onder een open pusher-Vraag, dan start tick de pusher één keer (sleutel `pushed:<vraag-id>`, zonder toestemming) en loopt de keten door. Een run post geen handoff `next: push-workflows` meer boven een roborev-skip.
- Een `[[experiment]]`-blok in `lighthouse.toml` (`id`, `component`, `choice`, `share` tot 0.20, `sample`, `start`) deelt trajecten bij hun eerste claim in een variant in voor `plan_review` of `spec_review` (`codex` of `opus`); het traject houdt zijn indeling, de run krijgt hem in de prompt en de review-skills passen hem toe. `lighthouse.db` krijgt de indeling, de reviewers, de bron en ernst per reviewer van een bevinding en de inzet per run (`setups.prompt_hashes`, `controller_settings`, `setup_switches`), `review-index` herleidt het traject van een record, en de geplande job `measure-recovery` meet het herstel na merge zonder agent (#572).
- `lighthouse compare-reviewers` meet de eerste vergelijking van de tweede reviewer: gepaarde Codex-records met aantallen afgevallen records, bevindingen per bron met eigen ernst, de 90%-toets met Wilson-interval en een tabel per kenmerkklasse met `geen conclusie` onder 10 trajecten per groep. Het schrijft niets (#573).
- New language pack `powershell`: `lighthouse init` detects a repository with `.ps1` or `.psm1` files and reports a missing `pwsh` or PSScriptAnalyzer, and the `powershell-lint-check` hook blocks after an Edit, Write or Bash write on five fixed PSScriptAnalyzer rules, with canaries on Linux and a measurement on Windows (#581).
- `lighthouse self-update --channel release|dev` chooses which releases the binary follows, `lighthouse channel` prints it, and `lighthouse version compare` orders two versions by semver (#582).
- Milestone titles in `lighthouse serve` are now links to the milestone on the forge, opening in a new tab (#583).
- The Codex reset credits are now reported in `GET /api/usage`, in `codex-usage budget` and in the usage panel (#585).
- Each card in the Dependencies view shows the number of the chosen sort (prio-weight, weight, or the waiting count from 2), so it is visible why one card sits above another (#611).
- On `standard` and `strict`, every push and every PR that adds a known vulnerable dependency now stops: `lighthouse vuln-scan` runs the pinned osv-scanner 2.7.1 from the `pre-push` block and from a new `lighthouse-vuln-scan.yml` workflow, on the lockfiles the go, python, node and expo packs declare, and blocks only advisories the base did not have. Without osv-scanner, with another version or without osv.dev, a push that touches a lockfile or manifest stops with `COULD NOT CHECK`; an advisory without a fix can be accepted in `[vuln_scan]` of `lighthouse.toml` on the default branch (see `docs/vuln-scan.md`, #615).
- In a public GitHub repository `lighthouse init` proposes the free GitHub security on the same diff and approval as the files: the workflow `lighthouse-dependency-review.yml` and the settings Dependabot alerts, Dependabot security updates and CodeQL default setup that are off, set only after a typed `y` and never under `--yes`. A private repository gets nothing, with one line why; `[security] github` in `lighthouse.toml` turns a part off for good (#616).
- `lighthouse init` seeds a `.github/dependabot.yml` with one block per ecosystem it finds (`github-actions`, `gomod`, `npm`, `uv`, `pip`, `docker`) when the file does not exist, never overwrites it afterwards, and warns about a workflow that runs on a self-hosted runner without a `dependabot[bot]` guard (#617).
- On `standard` and `strict`, `lighthouse init` now writes a block at the top of `.git/hooks/pre-push` that scans every push for secrets with gitleaks, over the commit range and the Entire checkpoints, and seeds a `.gitleaks.toml` when the repo has none. The scan needs gitleaks 8.30.1 on `PATH`; without it, or with another version, every push stops with `COULD NOT CHECK`, also to a local path. `level-check` warns when the block is missing; see `docs/secret-scan.md` (#618).
- Nieuwe skill `/lighthouse-security-sweep` en de commando's `lighthouse forge advisory create` en `lighthouse forge visibility`: een beveiligingsronde over de repo, waarvan een bevestigde bevinding als privé melding wordt ingediend.
- Een 🤖 Teruggegeven uit een run toont de laatste tekst van Claude in die run, en met `[dispatch] transcript_url` in `host.toml` een link naar het transcript, bijvoorbeeld in agentsview (#624).
- `lighthouse init` installs a `lighthouse-secret-scan.yml` workflow that scans the commit range of a PR and of a push with the pinned gitleaks and the repo's `.gitleaks.toml`, and skips itself when the repo has no `.gitleaks.toml` (#669).
- A binary built from a clone now reports when its embedded web UI does not match `web/` of that build: the UI build writes a stamp (`ui-build.json`), `/api/health` and `lighthouse version` show the UI commit and status (`ok`, `stale`, `unknown`, `release`), `lighthouse serve` logs a warning and the UI shows a banner on `stale`.
- `lighthouse init` installs a `lighthouse-go-complexity.yml` workflow with the pack `go` and a `lighthouse-node-complexity.yml` workflow with the pack `node`, which run `lighthouse complexity check` in CI (the Node one after `npm ci` in each root that the new `lighthouse complexity roots` prints) (#762).
- `lighthouse runs` and `lighthouse cleanup` print the open and parked runs, the deferred starts and the leftover workspaces that the `lighthouse serve` UI shows; `--json` prints the same document as the API.
- `lighthouse telemetry components`, `coverage`, `timeline` en `trajectories [id]` printen dezelfde JSON als de telemetry-endpoints van `lighthouse serve`, uit dezelfde functies en zonder draaiende `serve`.
- A brake that stays closed because a measurement is missing now raises an alert in the Controller block and in `lighthouse brake faults` after `[dispatch] fault_alert_after` (default 30m); `lighthouse brake seen <id>` or *Mark seen* clears it.
- `lighthouse init` biedt agentsview aan als optionele integratie: het zoekt een draaiende agentsview, schrijft `[agentsview]` en `[dispatch] transcript_url` in `host.toml` (`--agentsview-url` kiest een andere URL; een nee wordt onthouden en `init --upgrade` vraagt niets). `host-check` waarschuwt als agentsview aan staat maar niet bereikbaar is, `pins check` meet zijn versie via `[pins.agentsview]` met `version_url`, en een node meldt zijn eigen `transcript_url` in `GET /api/node/v1/info`, zodat ook een run op een node een transcript-link krijgt; zonder sjabloon staat er `transcript: geen link beschikbaar voor deze node`. Een oudere binary kent alleen de sleutel `[dispatch] transcript_url` niet (#624): zet die pas nadat de nieuwe binary er staat.
- `lighthouse complexity` heeft een derde as, `repeated_strings`, voor Go en Node (en daarmee Expo): het aantal herhaalde string-literals, dat niet mag stijgen en dat `//nolint` of `eslint-disable` niet verbergt. Een bestaande baseline krijgt de sleutel met eerst `lighthouse init --upgrade` en dan `lighthouse complexity tighten`; tot dan is een ontbrekende sleutel een hint, geen rood. De Node-meting vraagt eslint 8.57 of nieuwer: met een oudere eslint is deze as `COULD NOT CHECK`, dus `check` geeft exit 3, de workflow `lighthouse-node-complexity` is rood en `tighten` weigert; werk eslint bij (bijvoorbeeld door een verouderde Expo SDK bij te werken), zie `docs/complexity.md`.
- The new hook `session-chain-check` records the chain skill and branch of a Claude Code session, and the OTel pass of `telemetry collect` divides the usage of that session into time windows per chain part. The Components tab now counts interactive plan and spec reviews and shows `review_cost` for them (usage is stored per chain part, migration 0047), and Coverage reports sessions without a chain skill as `sessions_no_chain_skill`. The hub sync protocol goes to `ProtocolVersion` 2: a hub and a machine on different versions refuse each other with a 409 until both are upgraded (#826).
- Coverage shows per month how many sessions got their usage from OTel, from the fallback (transcript or agentsview) and how many OTel sessions are incomplete. A session seen by both OTel and a transcript counts once, with OTel winning.
- `lighthouse measure-recovery` now counts a reopened issue that the PR closed with `Closes`, within the seven-day window, as a fourth kind of recovery (`reopen`).
- `lighthouse red-cause <pr>` tells a red check caused by the environment from one caused by the code of the PR, and `fix-pr` opens an issue instead of re-running or pushing when the cause is the environment.
- The scheduled job `coconut-audit` builds the coconut report in its own process every quarter and opens one decision issue with the candidates to prune.
- `lighthouse telemetry scope` meet per gemergd traject hoeveel werk buiten het plan viel (bestanden buiten plan en spec, overdrachten, nieuwe issues, mislukkingen als al bestaand gemarkeerd) en schrijft dat als `scope.*`-scores; een traject zonder plan, PR of sessie krijgt `scope.unmeasurable` met de reden.
- `lighthouse init` zet op `standard` en `strict` een woordenlijst-sjabloon op `[paths] glossary` (standaard `docs/glossary.md`), laat een bestaande woordenlijst staan en `uninstall` verwijdert alleen een onaangeroerd sjabloon; een repo die zijn woordenlijst op een ander pad bewaart, krijgt bij `init --upgrade` ook `docs/glossary.md`, tenzij hij `[paths] glossary` zet of de component `glossary` uitzet.
- Elke blokkerende hookmelding eindigt met een `Next:`-alinea die zegt wat de agent nu doet; twee tests bewaken dat. `docs/levels.md` noemt per gate en hook het probleem dat hij voorkomt. (#859)
- The scheduled job `dependabot-repair` opens an issue for every red Dependabot PR, and the tick starts `/lighthouse-fix-pr` on that PR's branch.
- `docs/python-quality.md` describes the `quality-baseline.toml` schema, the `.ruff-version` and `.complexipy-version` pin files, how to make a first baseline and an example nightly workflow; `python-standard` and the `python.nightly_workflow` config entry link to it.
- `lighthouse uninstall` removes what `lighthouse init` installed: the units of the manifest, and what init created (files, sections, keys), after a diff and approval (`--yes`, `--force`). Seeded project files, `.lighthouse/run`, forge labels and `host.toml` stay and are reported. The record of what init created is a new file, `created.toml`, which an older binary ignores: what an `--upgrade` with an older binary creates is not recorded, so it stays on uninstall and is reported (#91).
- `lighthouse lint check` recognises Biome as the linter of a Node root, and `lighthouse complexity check` measures Node roots with its own pinned eslint instead of the eslint of the repository.
- `--json` on the remaining check commands: `check-hooks`, `check-instructions`, `agent-audit`, `complexity check|show` and `evidence check|run`.
- `lighthouse design-metrics measure --json` en `design-metrics report --json` geven dezelfde waarden als de tekst als één regel JSON op stdout. `measure` geeft per as `axis`, `status`, `reason`, `head` (`null` zonder kopwaarde) en `detail`, en slaat de handmatige ronde op zoals zonder `--json`. `report` geeft `latest` (de nieuwste geplande ronde), per as de kopwaarde met `previous`, `diff` en `diff_unit` (`percent` of `absolute`) plus de waarden van die as, en `manual` voor een handmatige ronde die nieuwer is. Tekstuitvoer en exitcodes blijven gelijk; `docs/cli-inventory.md` wijst beide commando's nu aan als flag.
- `[forge] status = "labels"` keeps the status of an issue in labels (`to-do`, `in-progress`, `controller`) instead of a board: `lighthouse tick`, `board-start`, `forge issue status`, triage and `serve` run without `[forge.board]`, `init --create-labels` creates the status labels, and the tick removes the status label of a closed issue. See "Labelstatus instead of a board" in `docs/getting-started.md`.
- `lighthouse level` gains `--json` and `--since`, `lighthouse level log` shows the log-mode logbook, and `lighthouse serve` shows the level, the per-component stands, the counts and the logbook through an API and a Levels tab.
- `lighthouse measure-start-issue-kpi`, `measure-fix-pr-kpi`, `compare-reviewers` en `trajectory` kennen nu `--json`: één regel JSON op stdout met dezelfde cijfers als de tekstuitvoer, ook bij een leeg resultaat. De tekstuitvoer en de exitcodes blijven ongewijzigd.
- A failed scheduled run stays visible in `lighthouse scheduled failures`, on the serve page and in the report until it is marked seen.
- `lighthouse check-instructions` now checks the lists of hooks (`CLAUDE.md`) and base components (`docs/levels.md`, `docs/install.md`) against `hooks.json` and `levels.toml`.
- `lighthouse init` offers a local OTel collector (`otelcol-contrib`, pinned): it receives the Claude Code and Codex telemetry on 127.0.0.1, writes only the log records `telemetry collect` reads to `[telemetry] otel_dir` (personal attributes such as `user.*` and `organization.id` are dropped, rotation by size per `max_size_mb`, old files kept for `max_age_days`, at most three), and can forward an untouched copy to your existing endpoint. Init writes `otelcol.yaml` (and regenerates it from `host.toml` on every later `lighthouse init`), a systemd user unit and the `host.toml` table, and shows the commands; `host-check` and the tick warn when an enabled collector does not run (#822).
- `telemetry collect` reads the OTLP/JSON files of a local collector (`[telemetry] otel_dir`): Claude Code and Codex usage from their own telemetry, with the cost Claude Code reports. Upgrade the hub first: an older hub rejects the cost kind `reported` and usage tombstones, and quarantines those items.
- A CI test (`TestAPIParity`) fails on an API operation in `web/openapi.json` that has no CLI command and no exception with a reason; the temporary exceptions name the issue that closes them (#766–#770).
- The pins lane opens one pack-integration check issue next to the draft PR of a plugin or tool pin that sets `integration_check = true`.
- `lighthouse priorities` en `lighthouse priorities set-rank` geven de prioritering en schrijven de rang van een milestone zonder draaiende `serve`.
- The Priorities blocks of an issue that lies with the controller (status Controller, a live run or a place in the tick's waiting list) get a border and a legend item *controller*, and an issue on Controller without a run now counts as *to do*, with only an open PR as *active*.
- A repository can set `[decisions.question]` to `agent` so a controller run's 🤖 Question is answered with the run's own recommendation per sub-question (default `human`, at most ten per issue) (#168).
- `lighthouse.toml` accepts a `[question_rights]` table that sets per question kind (`technical`, `interaction`, `model`) whether the human is asked (`ask`, the default) or the agent decides itself (`self`). `lighthouse questions measure` measures how often the recommended choice wins per kind (transcripts and controller questions; counts only, `--write-scores` records the scores), and `lighthouse questions rights` prints the effective right per kind.
  
  `lighthouse ask --kind technical|interaction|model` (per `--question`) records the kind of a question in the header of the 🤖 Question. When `[question_rights]` sets that kind to `self`, ask posts nothing and exits 1: the agent decides it itself and records it under "Zelf beslist" in the spec. A question without `--kind` renders as before.
  
  The `start-issue` skill hands `superpowers:brainstorming` this right: it reads `lighthouse questions rights`, decides a `self` kind itself under the fixed spec section "Zelf beslist" with a reason per choice, and asks the human for an `ask` kind.
- `lighthouse report --json` geeft het periodeverslag (periode, gemergde PR's, gesloten issues, open PR's, roadmap en mislukte geplande runs) als één regel JSON op stdout, uit hetzelfde bronmodel als de markdown. De sink is dan niet van belang en er wordt geen bestand geschreven; een uitgeschakeld verslag en een forgefout houden hun exitcode.
- `lighthouse review-index` now links old review records that have no trajectory to their repo and issue (from the record, the clone history or the squash-merge commit) and fills in the plan size; `--dry-run` prints an inventory without changing anything, and the Coverage tab of `lighthouse serve` shows unlinked reviews per reason.
- `review-index` leest de reviewrecords van roborev (`roborev-review`) en zet hun bevindingen in `findings` (`component = pr_review`, `reviewer_source = roborev`); het tabblad Telemetry toont ze in een eigen blok `pr_review` en in Coverage.
- `/lighthouse-write-pr` also runs the roborev review with type `security` when the range touches a path in `review.security_paths`; the PR body says whether it ran and why.
- De database heeft tabellen voor getypeerde score-records (een registratie van namen en de records zelf) en `telemetry.RecordScore` schrijft ze idempotent, zodat een nieuw signaal geen eigen tabel nodig heeft.
- Een UI-criterium krijgt een Evidence-rij met een UI-test en een screenshot op de branch `lighthouse-evidence`, via `lighthouse evidence publish` (#621).
- `lighthouse direction refs <bestand>` toetst richtings-ID's in een spec of plan; de spec- en plan-review draaien het en geven de richting aan de reviewer.
- `/lighthouse-start-issue` legt de gekozen route vast met `lighthouse route-mark`: een triagecomment met marker, zodat `measure-recovery` en het tabblad Telemetry ook voor handwerk de route kennen.
- Het tabblad *Levels* van `lighthouse serve` heet nu *Steer* (`#levels` stuurt door naar `#steer`) en toont per component de stand, het logboek van elke machine en wat het component voorkomt. `lighthouse steer [--json]` geeft hetzelfde rapport op de command line. Op een hub komen de regels van alle machines uit de hub-database.
  
  Elk component en elke vlag in de `levels.toml` van een pack heeft nu een Engelse zin onder `[prevents]`. `lighthouse check-instructions` controleert dat elke zin letterlijk in `docs/levels.md` staat.
- `lighthouse contradictions` en de Inbox-stapel *Klopt niet* melden open issues die zichzelf tegenspreken (een wachtlabel zonder `blocked_by`-relatie, een open blocker zonder label, een geblokkeerd issue op Controller, een wachtkring en meer), met het herstelcommando erbij; een regel die niet te meten is staat als *niet gecontroleerd*, en er wordt niets geschreven.
- `lighthouse telemetry collect` now compares each Claude Code session read by the transcript parser with the same session in agentsview and stores the differences, and `lighthouse telemetry compare --repo <repo> [--json]` reports whether the parser could replace agentsview (no unexplained difference over at least 14 days).
- `lighthouse handle-return <nr>` settles a returned issue with a `🤖 Handled` (nl `Afgehandeld`), without touching its label or status.
- De hook `test-weakening-check` meldt na een commit een verwijderde of overgeslagen test, een versoepelde testconfiguratie, een inline onderdrukking of een `fix` zonder test; hij blokkeert nooit en staat op `log` in `light`, `standard` en `strict`. De regels van een controller-run komen na de volgende `lighthouse tick` in het logboek van de repo.
- `lighthouse trajectory` now prints and stores eight clocks per issue (human shape time, human interventions, human verification time, agent time, agent cost and three lead times, never summed; verification time has no source yet and is reported as not measurable), and the new `lighthouse telemetry clocks collect` does the same for every trajectory of the repo.
- Triage zet een geblokkeerd issue waarvan de enige open blokkeerder al actief is door naar `Controller`, met altijd een `🤖 Handoff`, zodat de tick het parkeert tot die blokkeerder klaar is.
- De triage legt per issue een schatting vast: een T-shirtmaat (`XS` tot `XL`, met een vaste bandbreedte in dagen) per hoofdklok, of `unknown` met een reden. De schatting staat in `lighthouse.db` (tabel `triage_estimates`, een nieuwe versie per triage) en de triagecomment toont hem met maat en bron.
- A failed usage measurement now shows its error and start time in `GET /api/usage`, on the dashboard and in the defer reason, and a parse error keeps the raw envelope.
- `lighthouse usage report` print het Claude- en Codex-gebruiksrapport als JSON, gelijk aan `GET /api/usage`, zonder `serve`, zonder Claude te meten en zonder iets te schrijven (#770).
- `lighthouse --version` prints the same as `lighthouse version`, and `lighthouse --help` lists the flag.
- Elk uitvoerbaar commando heeft nu een `Example` in `--help`, en een test controleert dat de voorbeelden naar bestaande commando's en vlaggen verwijzen.
- Een werkmachine met `[hub]` in `host.toml` stuurt logboek en telemetrie naar de hub (`lighthouse hub send`, en `telemetry collect` sluit ermee af), en `lighthouse level` op de hub telt per machine.
- The workflow route has three decision points (`workflow-push`, `workflow-merge`, `decisions-change`) whose decider (`rule`, `agent` or `human`) a repository sets in `[decisions]` of its `lighthouse.toml`; a human `no` now becomes a Herstel or a fix-pr run, and a PR that widens `[decisions]` waits for a human `yes`. Use a lighthouse token that is a separate GitHub login from the human who answers.
- De workflow-pusher kiest een token per repo-eigenaar uit `[dispatch.workflow_push.token_files]` in `host.toml`, zodat repo's van een persoon en van een organisatie elk een eigen fine-grained token gebruiken (#1128). Een eigenaar zonder regel gebruikt `token_file`. Een oudere binary weigert een `host.toml` met deze tabel.
- `lighthouse worktree-audit --json` geeft de gegevens van de gekozen view als één regel JSON (`cleanup`, `sessions`, `origin`, `kpi`, `only` of `issue`), met het oordeel per rij; de exitcodes van `--only` en `--issue` blijven gelijk.

### Changed

- De e2e-fixture van GitHub kent een schrijfgerechtigde commentauteur, en vier screenshotspecs tonen de blokkadetekens op Milestones en Dependencies in licht en donker (#1259).
- `docs/pins.md` legt de licentie (Apache-2.0) en de onderhoudsstatus van het gepinde `gremlins` vast (#620).
- `lighthouse architecture` now works in a repo without Go: areas claim files with `paths:`, Go packages appear only with a tracked `go.mod`, and the command is no longer hidden.
- De CLI heeft nu één conventie voor agenten, met een gegenereerde inventaris in `docs/cli-inventory.md` die een test bewaakt: elk commando heeft een `--json` of een reden waarom niet, een voorbeeld, een `Exit:`-regel en een stdin-annotatie. Een commando dat een payload op stdin verwacht stopt met exit 2 (64 voor `pr-body-gate`) en `expects a payload on stdin, not a terminal` als stdin een terminal is, in plaats van te wachten op typen. Vragen lopen via één prompt-pakket: `labels migrate` schrijft na een "nee" of EOF nu een regel-einde, en `config --json`, `brake faults --json`, `scheduled failures --json`, `runs --json`, `cleanup --json`, `questions --json`, `returned --json` en `priorities --json` escapen `<`, `>` en `&` niet meer, en `pins check --json`, `level` en `level log` geven één regel in plaats van ingesprongen JSON (steeds dezelfde waarden). `init --upgrade` meldt bestaande bestanden per soort (`direction: 3 documents present`, `dependabot: <pad> present`) in plaats van `exists; left as it is` per bestand.
- Every panel and tab of the `lighthouse serve` UI now says what belongs there when it is empty and what to do next, and an error names its cause and the next step.
- The whole `lighthouse serve` UI now follows the design system: every colour comes from the tokens, as a role (`act`, `think`, `done`, `wait`, `error`) or a data colour, the old `--lh-*` variables are gone, and the loose-style lint rules (UI-01, UI-08, UI-09) are now errors instead of warnings. The screenshots in `docs/images/` are retaken, every tab in light and dark.
- `docs/architecture/dispatcher.md` now holds the invariants, rejected approaches and pitfalls that were only in the dispatcher specs and plans.
- `docs/tick.md` noemt bij `reflect` en `map-refresh` de skill uit `pack/core` en niet meer personal_ai_agent als herkomst (#723).
- 84 commando's noemen hun exitcodes nu in `--help` op een `Exit:`-regel, en een test pint per commando minstens één niet-nul code die de regel noemt. Er verandert geen code: alleen de helptekst en de tests.
- The `act` colour (open questions, returned issues) is a clear orange in light and dark, so it no longer reads as the red of a failure or the yellow of a waiting item.
- The *Backlog* tab of Priorities is gone: the open issues without a milestone are now the last row of *Milestones*, folded until you click it, and open when a repository has no milestones. Once a milestone has a rank, that row and the milestones without a rank stand apart under *No priority yet* in the *Priority* order. The new *Blocks* switch orders the blocks of every row by state or by number.
- Evidence now allows `uv run pytest -m <marker> --collect-only` under the test directory (#684).
  Evidence now also allows `uv run --with pytest pytest`, and no other `uv run` option (#684).
- The Inbox of `lighthouse serve` uses shorter, clearer names: *Waiting on issue* is now *Waiting*, *Scheduled failures* is *Failed jobs*, *To clean up* is *Leftovers*, and the stack *Klopt niet* is *Contradictions*. `lighthouse runs` and `lighthouse inbox` print the new headings too.
- The Inbox of `lighthouse serve` shows the Machine strip above the *Needs action* and *Needs session* stacks, and gets a repo filter above the stacks once their items come from more than one repo. The browser remembers which repos are off; a repo that gets items later starts on.
- *Needs session* in the Inbox and in `lighthouse inbox` follows the milestone focus of each repo: with prioritised milestones it lists only their issues, with milestones but no priority only issues in a milestone, and without milestones every issue, as before. A line under the stack counts the issues it leaves out.
- `lighthouse init` and `lighthouse init --upgrade` now end with a line `Stamped <version> by <path>`, so a version stamp that differs from `lighthouse version` shows which binary wrote it.
- After `/lighthouse-write-pr` an interactive session now watches the new PR: a red check or a conflict goes to `/lighthouse-fix-pr`, a green PR is squash-merged. The forge references have a new `§merge` section for GitHub and GitLab.
- The milestone filter on the Status view of Priorities is a dropdown with *Select all* and *Select none* once it has more than five options, instead of a row of chips; the repo filter follows the same rule. Design rule UI-31 in `web/DESIGN.md` sets the limit.
- In the *Milestones* tab of `lighthouse serve` a milestone bar whose blocks are too narrow for a number now gives the open blocks room for their number and narrows the done blocks, instead of listing the open issues in a *to do:* line; that line stays only when even the open blocks do not fit with a number.
- In the *Milestones* tab of `lighthouse serve` a milestone row no longer repeats its open issues in a *to do:* line while the bar shows the number in each block; the line stays only when the blocks are too narrow for a number.
- In Priorities, an issue that needs action is now an empty shape with a solid line, so it no longer looks like an active one, which keeps its stripes. The legend is one row in the order of the status board, with *blocked* set apart behind a thin line.
- With more than five repos, the *Repos* filter on Inbox and Priorities names the selected repos on the button instead of only counting them.
- `/lighthouse-start-issue` settles a Returned with `lighthouse handle-return` when a person picks the issue up interactively, so it leaves the Returned list.
- The Status view of `lighthouse serve` sorts each column in tiers before the priority weight: in to do an issue with `blocked_external` sinks to the bottom, in active the controller's work sinks below interactive work, and in needs mind an open question (a decision) comes first and a `needs_mind` label alone (shaping) last.
- `[labels]` in `lighthouse.toml` has a new key `needs_mind` (default `needs-mind`) that replaces `needs_shaping` and `needs_decision`, and `needs_testing` is folded into `needs_hands`; a file with an old key is refused with the name of the migration command. `lighthouse labels migrate` rewrites `lighthouse.toml` and moves the labels on the forge (#588).
  The status of an issue is now one of *needs mind*, *to do*, *active*, *needs hands* and *done*, and a blockade is a flag drawn as a cross over the shape; `/api/priorities` returns the `labels` of each open issue and the legend has the headings *Milestones*, *Progress* and *Labels*.
- The Controller tab shows colour again: a panel, its count and its summary tile take the meaning of what it holds (questions and returned issues orange, running runs blue, waiting items yellow, failures red) and stay neutral while empty. In Priorities, the view, the sort order and the repo filter are three visibly different controls, the separate milestone legend is gone, and a Dependencies card names its milestone, full title and state at once on hover or focus.
- The thirteen `lighthouse forge` write commands now accept `--json`: `issue create`, `issue edit`, `issue comment`, `pr comment`, `pr create`, `milestone create`, `milestone edit` and `advisory create` print the created or changed object on one line; `issue close`, `issue reopen`, `issue block` and `label create` print a minimal object (for example `{"number":7,"state":"closed"}`) because the forge returns nothing, and `visibility` wraps its single value as `{"visibility":"…"}`. Text output and exit codes stay the same; on a partly failed `pr create` the same object goes to stdout and the `created …` line stays on stderr. `docs/cli-inventory.md` now shows the flag for these commands.
- The `go-test` CI job runs without `-race` on a pull request; the new `go-race` workflow runs the race suite after every push to `main`.
- `/lighthouse-write-handoff` no longer prints the full block next to the start button of `suggestSession`: one reference line takes its place, and the block follows on request. Without a start button the block is printed as before.
- De reden bij N1 in de init-docs is bijgewerkt: Codex en OpenCode hebben ook plugins, maar een plugin kent drie formaten, leeft per gebruiker of host en schrijft geen repo-bestanden.
- `lighthouse init --upgrade` meldt zijn succes kort: de hookcheck geeft één samenvattende regel, pakkethints staan in één regel, een ongewijzigd secret-scan-blok is stil en `No changes.` is de laatste regel.
- De webinterface krijgt in light een warm papieren achtergrond; panelen en kaarten hebben in beide thema's geen rand, betekenislabels zijn volledig gekleurd, links in tekstinkt zijn altijd onderstreept en een oranje onderstreping markeert dat de mens aan de beurt is.
- The Python pack now sets `[test_gate] command` to `python3 .lighthouse/scripts/gate_python.py -- uv run pytest -q`, so the test gate runs only the tests that belong to the commit and skips a commit without Python. `init --upgrade` rewrites exactly the old default `uv run pytest -q` and shows old and new; a custom command stays untouched.
- `needs_action` and a block label (`blocked_issue`, `blocked_external`) now exclude each other: the question is *can the human do this now?* `lighthouse state label` and `lighthouse state return` with a block remove `needs_action` and save the action in a marker comment; once no block label is left, the unblock lane, the tick's unpark and the new `lighthouse state restore <nr>` put `needs_action` back; an unparked issue that got it back goes to To do, and a failed restore makes the unblock lane red so a rerun restores it. `lighthouse state label <nr> needs_action` lifts a block. A `blocked_by` relation may stay next to `needs_action`, and an issue in *needs action* (label or open question) no longer shows the blocked flag; `needs_session` next to a block is unchanged (#1151).
- The priority weight of a waiting issue is now shared among its blockers, and work stuck on `blocked_external` gets all of it.
- The *Dependencies* tab shows a *Ready to go* graph with every open issue in view that is not stuck, loose ones included, and a collapsed *Blocked external (n)* graph below; a *Milestone filter* next to *Repos* is shared with *Status* (#1154).
- On Priorities a blocked block now shows what it waits on: `>` on the left for a blocked issue, `<` on the right for something external, and a clock for a wait date. The legend lists each kind apart and puts *with controller* last, with a tooltip.
- The guides now describe three setups, and the binary is in `~/.local/bin` everywhere; if you already run the systemd units with `~/go/bin`, move the binary or adjust `ExecStart`. Run `lighthouse init --upgrade` in every repo on the host first, and only then use a `host.toml` without `tailscale_ip`. (#252)
- `spec_review` and `plan_review` in `[controller]` now take their default from the installed level (off on `light` and `standard`, on on `strict`), and `bij_rondegrens` defaults to `"doorgaan"` (#255).
- The manual chain is verified on a real self-hosted GitLab (19.4, Premium): `init`, `start-issue` and `write-pr` brought one issue of a project repo to a merge request with the hooks active, and every defect found has an issue of its own (#358).
- Een test bewijst dat het tokenverbruik van een geplande `architecture-scan`-run in de telemetrie staat (`usage`-rijen met tokens en kosten op de run, zonder issue) (#386).
- Een bestaande `quality-baseline.toml` met uitsluitingen als kale string, of zonder sectie `[duplication]`, is rood tot hij is bijgewerkt (de melding zegt hoe): een coverage-uitsluiting is nu `{ path, issue }` met een open schuldissue, en de teller `repeated_strings` is verplicht. Een uitsluiting vraagt in CI een forge-token (`GH_TOKEN` en `permissions: issues: read`).
- Een antwoord in gewone taal op een pusher-Vraag (bijvoorbeeld "ga je gang" of "heb zelf gepusht") wordt nu gelezen. Staat de SHA al op origin, dan gaat de keten verder; anders beslist een classifier of het toestemming is en start tick de pusher voor precies die SHA. Elk ander antwoord krijgt één reactie die zegt wat wel werkt (#552).
- `write-issue` asks for the fields the taxonomy file lists per kind of item before it writes the place on the map, and `map-planned` takes them from the issue without inventing (#554).
- The *Without milestone* tab of the Priorities page is now *Backlog* and shows a status block per row (#556).
- The Priorities page has a *Status* tab: a kanban with five columns (needs mind, to do, active, needs hands, done) and a filter on milestone. A blocked issue keeps its column, with the cross on its block and what it waits on (`waits on 375`, `waits: external`, `waits: issue`) (#557).
- Releases now follow a finished milestone after seven days on the dev channel; a critical fix can ship on its own as a patch (#582).
- The *Dependencies* tab shows a *Blocked external (n)* block under the graph: the issues in view that carry `blocked_external` and have no relation in the graph, in the order of the chosen sort. The *No open dependencies* block is gone; loose issues are on *Status* and *Backlog* (#612).
- A fix-pr start now tells the run why it was started and what earlier fix-pr runs on the same PR did, and the detail block of a *Teruggegeven* comment shows the last text, the last tool, the git status, the last commit, a pending permission and recurring roborev findings in a fixed order, each capped, with `niet te lezen` where a part could not be read.
- The codex pin in `lighthouse.toml` follows upstream again: 0.174.0 (was 0.171.0).
- The kenn-forge pin in `lighthouse.toml` follows upstream again: 0.10.0 (was 0.8.0).
- The roborev pin in `lighthouse.toml` follows upstream again: 0.77.0 (was 0.75.0). roborev 0.76.0 adds SQLite migrations 15 to 20: back up `~/.roborev/reviews.db` before upgrading.
- On GitLab, lighthouse now finds a token without `GITLAB_TOKEN` in the environment: it asks `glab auth git-credential get`, then `git credential fill` for the `[forge] host`, as it asks `gh auth token` on GitHub. (#658)
- The pins lane now opens a draft PR per plugin or tool pin that is behind upstream, instead of an issue.
- `docs/secret-scan.md` now says where the pinned gitleaks comes from in each environment that pushes (the shared devcontainer, the host of the checkpoint-push timer, CI), how to install it on the host with a sha256 check, and in which order the devcontainer and the host follow a pin bump.
- De Windows-job `tests-e2e` draait met `-v` en zet de 25 traagste e2e-tests in de samenvatting van de stap, zodat een splitsing of inkorting op een meting rust.
- Windows en macOS draaien alleen nog de platformgevoelige Go-tests (`ci/platform-tests.sh`); de rest bewijst Linux. Windows is een poort op elke PR (hooks, platformtests en e2e, zonder shards en zonder `summary`-job); macOS is één job (platformtests, e2e en `pack-python`) vóór de release en na een merge naar `main`.
- De map `docs/developer/planning/` is verwijderd, en `lighthouse architecture check` meldt voortaan elk bestand dat er nog onder staat. Na `lighthouse init --upgrade` (die `paths.specs` en `paths.plans` zet) lezen de commando's de oude standaardmap `docs/developer/planning/{specs,plans}` niet meer mee: verplaats daar vastgelegde specs en plannen naar de map van `paths.*`, of laat `paths.*` ongezet.
- `fix-pr` and `test-standard` now ask for a cause sentence before a fix, and stop and report when a test seems to contradict the specification (#850).
- The statuses *needs mind* and *needs hands* are now *needs session* and *needs action*: the `[labels]` keys are `needs_session` and `needs_action` (default labels `needs-session` and `needs-action`), and `lighthouse ask --need` takes `decide|do` instead of `mind|hands`; a `lighthouse.toml` with an old key is refused with the name of the migration command. `lighthouse labels migrate --stage files|forge` renames the two labels in place on the forge, so every issue keeps its label, and rewrites the taxonomy file and `[labels]`; old Question and Investigated comments stay readable (#868).
- The after-merge check of `lighthouse-close-issue` no longer asks a question when every open criterion is code or docs in the repo: it ticks the finished criteria and hands off to `lighthouse-start-issue`.
- `write-issue` now asks for an acceptance criterion that names an observable result, and `start-issue` reports a criterion that describes an action, with a measurable form, without blocking the start.
- `lighthouse compare-reviewers` no longer appears in `lighthouse --help`: it is for the lighthouse repo only and keeps working under its full name.
- `docs/install.md` now describes how to set up roborev, the unblock lane and the project board; the `workflow … not installed` message for a missing `ci.bot_*` key points to it.
- The meta architecture doc now describes the literal lists in `ci/` and the allowlist line for the ratchet doc link in `python-standard`.
- `worktree-check` blokkeert vanaf het niveau `standard` een `Edit` of `Write` in de main checkout op de default branch; `.claude/allow-main` is de uitweg en `light` waarschuwt zoals voorheen. De blokkade geldt voor de main checkout van de repo van de sessie; de main checkout van een andere repo op `main` geeft alleen een waarschuwing.
- Align the start-issue, write-pr and review-spec skills and the PR template with superpowers 7.1.0.
- `COULD NOT CHECK` geeft nu exit 3 in `architecture`, `agent-audit`, `check-instructions`, `check-hooks`, `direction check` en `direction refs`, `map check` en `map generate`, `pins lane` en `checkpoint-scan`, zodat een aanroeper `COULD NOT CHECK` (3) kan onderscheiden van een gebruiksfout (2) en een bevinding (1). `checkpoint-scan` houdt exit 2 voor een gebruiksfout, geblokkeerd, afgebroken op het geheugenplafond en een mislukte `git push`.
- An issue the tick parks behind another issue now stays on Controller with the `blocked_issue` label; it appears under Waiting on issue instead of dropping back to To do. `board-start` and triage treat such a parked Controller issue accordingly: `board-start` moves it to In progress only when no blocker is active any more, and triage no longer counts a parked blocker as active.
- The unused key `paths.history` is gone from the `lighthouse.toml` schema and the configuration map; `lighthouse config --kind paths.history` now reports it as `unknown`.
- The `architecture-scan` skill pin follows upstream `improve-codebase-architecture` (#752); the upstream change (a grilling step) is not part of our scan skill.
- `agentsview` is raised from `0.51.0` to `0.52.0`.
- `codex` is raised from `0.174.0` to `0.177.4`.
- `codex` is raised from `0.177.4` to `0.179.0`.
- `kenn-forge` is raised from `0.10.0` to `0.12.0`.
- `roborev` is raised from `0.77.0` to `0.79.0`.
- `superpowers` is raised from `7.0.2` to `7.1.0`.
- Priorities en Inbox laden per repo: één falende of trage repo verbergt de andere niet meer. `/api/priorities` en `/api/inbox` geven een regel per repo in `sources` (`off`, `failed`, `loading`, `ready`, met `error` en `built_at`), houden na een mislukte bouw de laatste goede data, en lezen alleen het geheugen. De pagina toont per repo een regel bij een fout of laden en kiest repo's via `?repos=` en `?hidden=`. De forge-aanroepen van `serve` hebben een plafond (8 per repo, 16 samen) en 10 s per aanroep; `lighthouse priorities`, `lighthouse inbox`, `lighthouse questions` en `lighthouse returned` lezen repo's parallel, elk met een eigen deadline, via dezelfde poort met 30 s per aanroep; `priorities` en `inbox` hebben dezelfde `sources` in `--json`. `/api/questions` en `/api/returned` blijven streng, maar bouwen nu ook per repo en alleen op aanvraag: een repo die 10 minuten niemand vraagt, leest `serve` niet.
- On *Priorities* the fill of a block now tells its state, the same in Milestones, Dependencies and Status: *needs session* is a white shape with a bold number, *needs action* a white shape with its number in a pill in the milestone colour (a dot when the block is too narrow), and it never shows the blocked cross. The underlined number for a human turn is gone, and a block's tooltip names the state and what the issue waits on.
- De geplande job `reflect` leert nu ook van reviewbevindingen die over meerdere trajecten terugkomen, en laat per ronde één beslisissue achter met skill-kandidaten en lessen (elk met precies één bestemming: `test/lint`, `hook`, `instructie` of `area-doc`) in plaats van een document onder `docs/developer/reflect/`. Daarvoor schrijft `lighthouse roborev-gate record --done` een reviewrecord onder `roborev-review/`, zodat roborev-bevindingen in `findings` komen. De params `output_dir` en `min_lines` vervallen: een `[[schedule]]` die ze zet, krijgt een configfout. Nieuw zijn `min_findings` (30), `min_trajectories` (3), `max_findings_bytes` (600000), `max_finding_chars` (400) en `labels`. De standaardcommando's zijn nu `/lighthouse-reflect` voor `reflect` en `/lighthouse-gsd-map-codebase` voor `map-refresh`, beide uit `pack/core`; een repo op een ouder pack krijgt `COULD NOT CHECK` tot `/lighthouse-upgrade`. Lighthouse plant `reflect` voor zichzelf, wekelijks (#723).
- After an approved spec, `start-issue` runs `/lighthouse-review-spec` in the same session; `write-handoff` then advises and asks *interactive or controller* for the reviewed spec, instead of posting the unreviewed spec to the controller. Brainstorming checks every claim about existing code against its file and line before review, and specs and plans prescribe English under `code_language_paths`. `write-pr` no longer treats a cancelled check as red when it watches a PR to the merge. These are the lessons of the first reflect round (#1011).
- On the Status view of Priorities, cards that wait on nothing come first in each column, then the ones that wait on an issue, then the ones that wait on a third party. A Waits filter (not waiting, waits on issue, waits on external) takes the place of the legend there, because the columns already name the state. A card now reads `waits on external` or `waits on issue` instead of `waits: external` or `waits: issue`.
- De schermafbeeldingen van het tabblad Steer staan in `docs/images/` (`ui-steer-light.png` en `ui-steer-dark.png`).
- An e2e test now measures that the Telemetry timeline chart fills the content width at 1366×768 and 1920×1080, and two evidence tests screenshot the timeline in light and dark.
- The Telemetry timeline chart now fills the content width, and the weekly table collapses runs of weeks without activity into one summary row with the period.
- De skill `lighthouse-test-standard` zegt nu wanneer een property- of fuzz-test past (parsers van vrije tekst, round-trips en idempotentie) en wanneer niet (spiegeltests, netwerk of tijd, een vaste uitkomst) (#856).
- De testgate wacht niet meer op vrije swap: `host.gate_min_swap_free_gb` vervalt. Een `host.toml` die de sleutel nog heeft, geeft één melding en wordt niet geblokkeerd; `gate_min_mem_available_gb` werkt als voorheen (#1254).
- De architectuurdocumentatie beschrijft de drie telemetriebronnen en hun voorrang, en de installatiehandleiding zegt wat er gebeurt als de agentsview-bron `~/.codex` of de OpenCode-map ontbreekt (#1085).
- Een test legt vast dat een doorzetting langs een actieve blokkeerder meetelt voor `max_forwarded` (#1004).
- `lighthouse triage` geeft een issue met een open blokkeerder een oordeel over poort 1 t/m 4. De blokkade houdt het alleen van `Controller` af; `blocked_external` en een blokkadelabel zonder open relatie blijven een stop op poort 0.
- `docs/architecture/usage.md` now holds the invariants, rejected approaches and pitfalls that were only in the usage specs and plans.
- Een onbekende sleutel in `lighthouse.toml` geeft rc 2 met bestand en sleutelnaam; is de repo nieuwer dan de binary, dan komt er één melding om `lighthouse self-update` te draaien, en `lighthouse init --upgrade` haalt verwijderde sleutels uit `lighthouse.toml`.
- Spec and plan are now work files in `.lighthouse/work/{specs,plans}/` that git ignores, posted to the issue as a version chain (`lighthouse post-artefact`, restored by `post-artefact fetch`, trusted authors only); `init --upgrade` writes the ignore rule and `paths.specs`/`paths.plans`. `lighthouse architecture affected` checks that every touched area has its doc in the PR. The minimal binary version for chains with work files is the release of this PR, for nodes too: the relocate request has a new `File` field, and an older node answers 422, so the start becomes `start_failed`.

### Fixed

- A gating hook that runs out of time now blocks the call (Claude Code 2.1.295+) through `onFailure: "block"`; `bash-write-check pre` gets a timeout of 15 s and `bash-write-check post` blocks when pre left no trace; `check-hooks` explains a timeout (#1292).
- Go gaat in `go.mod` van 1.26.10 naar 1.26.12 (#1311). `govulncheck` vond bereikbare kwetsbaarheden in de standaardbibliotheek van 1.26.10 (6 op `main`, 24 in de binary van v0.28.0); 1.26.12 verhelpt ze alle.
- Pack files and the version-change notice of `lighthouse tick` now refer to lighthouse-only docs by an absolute URL (and `CorneeldH/lighthouse#388`) instead of a relative path that does not exist in the adopting repository; a contract test catches a new relative reference.
- `lighthouse agent-audit` (and the summary `lighthouse init` ends with) now writes English headings and texts (`Sources`, `Conflicts`, `Overlap candidates`, `Surface`, `Inventory`) instead of Dutch ones; the audit skill and `docs/agent-audit.md` follow.
- An issue with an active blocker no longer lands on `Controller` or `In progress`: triage, `forge issue status`, `board-start`, dependabot-repair and the tick refuse or park it, and adding `blocked_issue` to an `In progress` issue moves it to `To do`.
- `lighthouse check-hooks` meldt geen CRLF meer in binaire bestanden of bestanden die git negeert onder de hookmap, zoals `__pycache__/*.pyc`; een gevolgd tekstbestand met CRLF blijft FAIL geven.
- De CI-job `binary` faalt niet meer op een 403 van `packages.microsoft.com` bij `playwright install --with-deps`: de Microsoft-apt-bron van de runner wordt eerst verwijderd.
- Cobra usage errors (an unknown flag, a wrong number of arguments) now exit 2 instead of 1; `lighthouse hook` and `lighthouse route-mark` keep their own exit codes.
- `lighthouse complexity` now reports a missing `npx` as `COULD NOT CHECK` with a clear reason naming the Node root, the baseline loader is stricter (line numbers for quoted headers, inline tables and dotted keys, deterministic `unknown section` order, no negative numbers), and the Stop hooks also trigger on a turn that only changes `complexity-baseline.toml`.
- A controller run with `--permission-mode auto` no longer hangs on Claude Code's "Teach auto mode about your environment?" dialog: `init` sets `skillOverrides["auto-mode-setup"] = "off"` in `.claude/settings.json` unless the project already has a value for it.
- The count in an inactive Priorities toolbar button no longer loses contrast. The e2e fixtures and screenshots now cover every run and issue state.
- On Windows, the forge cache and the transcript mirror no longer block deleting files: `forgecache.Lazy` has a `Close` that every command calls at its end, and `RemoveMirror` releases the lock before it removes the lock file and the directory (#569).
- `lighthouse forge api graphql` on GitLab now reaches `<host>/api/graphql` instead of answering 404 from `/api/v4/graphql`; `api/graphql` keeps working.
- `lighthouse forge pr checks` on GitLab now shows a pipeline that fails before its jobs (for example an error in `.gitlab-ci.yml`) as one `pipeline` check with bucket `fail` and the pipeline link, instead of `[]` (#678).
- `lighthouse init --labels` no longer sets `[labels] area_prefix`: a fresh repo has no area labels, so the prefix made `/lighthouse-write-issue` step 3b demand a label that cannot exist. Set it once the Areas table of the label taxonomy is filled in.
- `lighthouse init --upgrade --labels --create-labels` creates the missing labels on the forge also when the upgrade diff is declined (no tty), as the help says: the flag is the approval for the labels. This holds when the label taxonomy is already in the repository.
- `lighthouse init` now adds the worktree root (`[worktree] root`, by default `/.claude/worktrees/`) to `.gitignore` when it lies inside the repository and git does not ignore it yet, so the main checkout shows no `?? .claude/worktrees/` after the first worktree. `lighthouse uninstall` removes the rule again.
- `lighthouse init` in a repo with `[forge] kind = "gitlab"` now installs the PR template at `.gitlab/merge_request_templates/Default.md`, where GitLab reads it, instead of at `.github/pull_request_template.md`.
- `pr-create-gate` now says `non-literal --body-file path — write the path out literally` when the path of `--body-file` holds a variable, instead of the misleading `non-literal body — use --body-file`.
- `pr-create-gate` no longer blocks `lighthouse forge pr create --help`, `gh pr create --help` and `glab mr create --help` (also `-h`): a help call makes no PR, so there is no body to check.
- The Inbox and Priorities tabs share one repo filter: a change on one tab also applies to the other. `/api/priorities` takes a `hidden` parameter for it. An earlier repo choice made on Priorities is dropped; the one of the Inbox is kept.
- The roborev gate picks `claude-code` as the fallback review agent only when `claude auth status` says claude is logged in. In the run devcontainer Claude Code removes its OAuth token from the environment of its Bash tool, so a nested claude had no login and the review failed at once with `Review Failed`, without a reason. The gate now skips with `claude niet ingelogd (claude auth status: exit 1)` instead (#750).
- The `ruff-format-check` hook of the Python pack formats and auto-fixes an edited file only in a project that has a ruff config (`ruff.toml`, `.ruff.toml` or `[tool.ruff]` in `pyproject.toml`); in a repo on black it no longer rewrites the whole file, so `black --check` stays green. The blocking rules still run everywhere.
- The Windows job `tests-platform` no longer fails with `go: unlinkat …\cli.test.exe: Access is denied` after all tests passed: the helper child of the detached-start test lived 3s past its test and locked the test binary whenever `go test` ended sooner. The child now lives until the test releases it, and the test waits until it is reaped.
- The usage meter now reads `/usage` on a plan without a five-hour session window. Before, every refresh failed on the missing `Current session:` line, and the usage gate kept braking on the last measurement of the previous plan.
- Subagent transcripts, skills and usage markers are now also found when their directory name contains a `[`, `*` or `\`.
- Paths with a space or backslash are now quoted in the shell lines the tool prints for you to paste: the push hint after a refused push, the `gate-node` fix hint and the kenn-forge repair hint for a clone that is not bare.
- `/lighthouse-write-pr` no longer refuses a PR when the commit gate stopped on an exit code the project listed in `test_gate.unchecked_exit_codes`; it reports "not checked" in `## Verification` (#685).
- De CI-job `go-test` werd na 10 minuten geannuleerd terwijl de suite 9m26 tot 9m54 duurt; de job heeft nu 20 minuten, en een echte hang krijgt de goroutine-dump van `go test` zelf.
- `/lighthouse-write-handoff` no longer pushes a `closecheck/` branch, and a handoff written from a close-check workspace names the main checkout and the default branch.
- A start whose handoff path is outside the worktree and has no file there now gives the issue back once with a 🤖 Returned, instead of failing every tick with exit 1.
- The resume after a 🤖 Repair of the workflow pusher now asks the run to copy `after` and `lane` of the Repair literally into its new `next: push-workflows` handoff, so the build route (no PR yet) no longer goes red at `route`.
- De imports-gates (`python-`, `go-` en `node-imports-gate`) blokkeren niet meer direct na de eerste `lighthouse init` op ongedeclareerde imports die er al waren. `lighthouse init` legt ze vast in `.lighthouse/imports-baseline.toml` (ook los te schrijven met `lighthouse imports baseline`); de melding noemt elke bevinding `[baseline]` of `[new]` en alleen een nieuwe blokkeert.
- A trajectory that only consists of interactive sessions now always has an assignment (`standard`). The first run claim still overrides it while the trajectory has no run, and migration 0025 fills in the existing trajectories that have none.
- `lighthouse init --upgrade` weigert niet meer op een ontbrekend bestand dat git negeert, zoals `.agents/skills/` in een verse worktree: het bestand wordt opnieuw geschreven. De waarschuwing over genegeerde bestanden noemt nu wat je eraan kunt doen.
- `lighthouse init` zet de superpowers-plugin aan in `.claude/settings.json`, zonder een bestaande keuze te overschrijven, en `lighthouse uninstall` draait dat terug (#1103).
- The pack no longer names a `[controller]` key the loader rejects, and `self-update` now lists each `[dispatch] repos` entry that no longer loads under the new binary.
- Git paths (`--show-toplevel`, `--git-common-dir`, `--git-dir`, `worktree list`) are converted to the operating system's native form in the hooks, `init`, the worktree audit and the other read sites, so they compare correctly on Windows and messages show native paths (#565).
- `lighthouse telemetry collect` estimates a cost for `claude-fable-5-2` and `claude-haiku-5-5`: both are now in `internal/telemetry/prices.toml`. For Haiku the table holds the rate for prompts up to 100,000 tokens, so a longer prompt is underestimated. Run `lighthouse telemetry collect` once without `--since-last` to fill the cost of earlier rows (#584).
- Controller-runs get `lighthouse_version` and `pack_version` again: in a controller run the `telemetry-collect-check` hook writes its sidecar and log line in `<state>/runs/<session>/`, the one part of the state directory the devcontainer mounts writable, and collect reads both sidecars. `telemetry collect` reprices usage rows with a `NULL` cost once their model has a price, from the stored tokens (cache writes at the 1h rate), also when the transcript is gone. Coverage gets a `runs_no_setup` line, and `unpriced_usage` names the models without a price (#584).
- The *Returned* card of the controller panel in `lighthouse serve` (and `/api/returned`) lists returned issues again. Since #448 a returned issue moves to `To do` with a `needs_*` label, outside the `Controller` status the overview read; it now also reads the `To do` issues with a `needs_*` label, for the Returned list only (#605).
- `workflow-push-gate` and `lighthouse post-artefact` count only a branch's own workflow change. A merge of main that only brings in the workflows of `origin/main` no longer blocks the push or sends the run to the workflow pusher; the branch's own workflow change beside that merge still counts (#606).
- De commitgate-tests quoten het `cd`-pad, zodat een tijdelijke map met een spatie of backslash ze niet breekt.
- `lighthouse init` now warns when `[test_gate] command` runs `uv run pytest` but `pyproject.toml` gives `uv run` no pytest to start (not a dependency, only in a non-default group or an extra, or installed by nox or tox), and names a command that does run (#654).
- `lighthouse init --upgrade --labels --create-labels` asks no diff question when the taxonomy is already on disk: it creates the missing labels and leaves the upgrade diff unwritten (#680).
- The prompts, schemas and SKILL.md of `lighthouse-review-spec` and `lighthouse-review-plan` now ask for a review report in `review_markdown` instead of reasoning, and the Opus dispatch asks for `model=<your exact model ID>` instead of the ID from its system prompt, so Anthropic's safeguards no longer stop the Opus reviewer with `[reasoning_extraction]`.
- A render error in one tab of `lighthouse serve` now shows an error message in place of that tab instead of a blank page; the tab bar and the other tabs keep working (#742).
- Een 🤖 Vraag bij een permissie-prompt voor een pad dat niet bestaat, raadt geen allow-regel meer aan. Ze vraagt "gedaan" te antwoorden met het juiste pad of een aanwijzing, en noemt de worktree van de run als kandidaat als het pad ernaast ligt.
- Een sessie die om een pad vraagt dat niet bestaat, krijgt eerst zelf een antwoord in plaats van een 🤖 Vraag aan de mens. De dispatcher zoekt het pad in de worktree van de run (op de staart van het pad) en hervat de sessie met het ene treffer, de lijst van treffers of de opdracht zelf te zoeken. Pas een tweede ontbrekend pad in dezelfde run vraagt de mens. Een run op een node meet geen treffers en krijgt altijd de opdracht zelf te zoeken. De review-skills noemen hun eigen bestanden daarnaast met paden vanaf de reporoot, zodat het pad uit #906 niet meer ontbreekt.
- The pin of `/lighthouse-security-sweep` is dropped: upstream (gstack) removed its `/cso` skill, so there is nothing left to measure. The skill is now `origin: own`; the attribution stays.
- Cleanup now removes a workspace whose only leftover is an unfinished merge, and a dirty leftover shows a recovery recipe in `lighthouse cleanup`, `/api/cleanup` and the UI.
- The plan and spec reviews keep their round files in `.lighthouse/work/<kind>-review/` inside the repository instead of under `TMPDIR`, so a controller run reads them without a permission prompt.
- In the priorities views of `lighthouse serve` (dependencies, milestones, backlog, status), an issue link now opens the newest comment of the issue, through `/api/latest-comment`, instead of the top of the issue page; the lists on the controller tab already did.
- De leescommando's `inbox`, `questions`, `returned` en `priorities` tonen de issues nu ook zonder `GH_TOKEN` als `gh` is ingelogd: ze vallen terug op `gh auth token` (glab bij GitLab), en de melding noemt `gh auth login`. `tick` en `serve` veranderen niet. Ook de melding van `ask`, `forge` en `board-start` noemt nu `gh auth login`.
- Een nacontrole waarvan het issue sluit terwijl de tick bezig is, eindigt als `done` en krijgt geen `🤖 Teruggegeven` met `nacontrole: criteria open`. Kan de tick het issue niet opnieuw lezen, dan geeft hij het in die tick niet terug.
- `lighthouse check-hooks` on native Windows starts a hook through Git Bash with each argument quoted the way Node quotes it, so a registered command such as `"$CLAUDE_PROJECT_DIR"/.claude/hooks/lighthouse/gofmt-check.sh` keeps its quotes instead of failing with `unexpected EOF`; the e2e tests start hooks the same way, and the go pack hooks run in `windows-measure` instead of being skipped (#578).
- Padnamen met een spatie of backslash breken niet meer in shell-commando's, JSON en TOML van de tests. De open-quote-terugval van `bashwrites` houdt een dubbel-gequote pad met spatie heel, `ReadProgress` leest een plan-pad met spatie, en de hook-sleutel van een script met spatie wordt gequote.
- `lighthouse pins check --local` now measures agentsview at the `[agentsview] url` from `host.toml` before the `version_url` from `lighthouse.toml`, skips the pin with a non-error line when `enabled = false`, and names the URL and its source in an `error` line (#1038).
- `lighthouse plan-review-record start` and `lighthouse review-run` accept an absolute path to a spec or plan inside the repository, and name an outside path as given.
- The pre-push secret scan now picks its binary like `run.sh`: the checkout binary only when `.lighthouse/bin/stamp` is HEAD and there is no `.lighthouse/bin/use-path`, otherwise `lighthouse` on the PATH. A stale checkout binary is the last resort, and its `COULD NOT CHECK` names the rebuild command.
- De tests van `internal/pusher` laten geen achtergrondonderhoud van git meer achter in hun tijdelijke map, waardoor ze niet meer sporadisch falen bij het opruimen (#1202).
- `lighthouse init` with `pack/python` installs `.lighthouse/scripts/ruff.toml` next to the vendored scripts. Ruff takes the nearest config per file, so a repo with `select = ["ALL"]` or `fix = true` no longer flags or rewrites the scripts under `.lighthouse/`; the repo's own ruff config stays untouched, and `uninstall` removes the file again (#1041).
- `lighthouse roborev-gate body-line --push` now finds a `done` push record with the short sha that `record --done` writes, also after fix commits, and gives the `roborev-lokaal` marker instead of "Roborev overgeslagen: geen reviewuitkomst vastgelegd"; like the workflow pusher, it counts an abbreviation of seven characters or more.
- The repair command for **label missing** in `route-issue` now also removes `labels.blocked_external`.
- A run whose unit is gone (for example after an OOM kill) is now taken back in the same tick and frees its slot, instead of holding it for an hour; the return names the cause and the unit's limit. `host.toml` gains `[dispatch] memory_max_gb`, which is passed to the run's unit, and the docs explain how it relates to `reserve_per_run_gb` and `slots`.
- `run.sh` retries a hook with `lighthouse` on the PATH when the checkout binary stops on a key of `lighthouse.toml` it does not know, as after a merge of main before the rebuild. When the PATH binary does not know the key either, the hook still blocks, and the message names the binary, the key and the way out (`.lighthouse/bin/use-path`).
- `lighthouse init` reads a 404 from `automated-security-fixes` as Dependabot security updates off, so it proposes turning them on in a public repo.
- Een Software-run die direct na de start stopt, houdt zijn plek geen uur meer bezet: de tick leest nu ook voor dat profiel de unit, en sluit de run als de unit niet actief is en kenn-forge in dezelfde tick geen lopende sessie noemt (met een Handoff die de keten eindigt als `handoff`, anders terug met `reason_unit_gone`).
- `lighthouse-start-issue` zegt nu dat de routeregel van `lighthouse-route-issue` geen eindpunt is, en noemt per uitkomst de volgende stap, zodat een controller-run bij een open blokkade een herstart-handoff post in plaats van zonder handoff te stoppen.
- De e2e-test `TestGoLintGate` draait zijn subtests parallel en logt per onderdeel de duur, zodat `tests-e2e` op Windows niet meer tegen de timeout van 10 minuten loopt (#1126).
- A forge read that gets a 502, 503 or 504 is retried once; when that fails too, `lighthouse tick` skips only that repo and exits 0 instead of 1.
- Triage now shortens an over-long `headless_reason` on a word boundary and reports it on stderr, instead of rejecting the whole judgment.
- All web UI tabs now share one content width, so the header no longer shifts when you switch tab. The Controller tab is wider and the Status columns shrink instead of scrolling sideways.
- `lighthouse usage` reads the `/usage` output again since it puts a segment such as `3h 1m of 5h` between `used` and `resets`; without that the meter stayed stale and the dispatcher deferred every run with `usage: not measured`.
- Rijen, kaarten en tegels van Priorities (`BacklogView`, `StatusView`, `NodeCard`) staan op `surface-raised`, zoals het warme papier-ontwerp voorschrijft.
- `lighthouse worktree-audit` noemt een branch niet meer veilig om te verwijderen als er na de merge van de PR een commit bij kwam, als hij alleen bestaande bestanden wijzigt, als hij leeg is, of als een sessie er vanuit een submap of vanuit een andere clone (een kenn-forge-workspace) op werkt.

## [v0.28.0] - 2026-11-24

### Added

- `lighthouse trajectory <issue>` shows when each question, answer and takeover of a trajectory was and how its time divides over active, human, usage, ci_review, pickup and unexplained time, each marked measured, estimate or running. The dispatcher now records questions, answers and Done as events for this (#378).

### Changed

- `lighthouse state show`, the Priorities tab's bar, legend and dependency graph now use six statuses: blocked, needs shaping, to do, active, needs human and done. Each has one shape, and the `, needs human` suffix of `state show` is gone (#555).

### Fixed

- On native Windows the state database and the forge cache open again: the SQLite `file:` URI put the drive letter in the authority (`invalid uri authority: C:%5CUsers…`), so `serve`, `tick`, `run` and every command that reads the store failed. The path now goes in as `/C:/…` (#559).
  
  The usage gate's keys no longer hold a `:`, which Windows refuses in a file name: every `:` of the RFC 3339 time is a `-` (`venster-2026-09-06T12-30-00Z.tool.done`). A key written by an older version is not found, so the gate may speak once more in a window that was open during the upgrade.
  
  `windows-measure`'s `tests` job gives `go test` 20 minutes per package and the job 45 minutes: `internal/cli` alone ran past the default ten, and the timeout panic hid its failures. Tests of what does not exist on native Windows (POSIX modes, signals, `bwrap`, the controller, the `shellcheck` download) now skip there with a reason; `docs/host-assumptions.md` lists them (#559).

## [v0.27.0] - 2026-11-24

### Added

- `docs/levels.md` explains per setup level what it skips and why, and the install guide says when to scale up to the next level.
- `lighthouse lint check` checks per language pack that the linter is really wired: the version is pinned, the config keeps the blocking rules of the linter hook on, and a CI step runs the linter so that a finding turns CI red. `lighthouse init` runs it after installing and lists what is missing, without failing. See `docs/lint-check.md`.
- The Dependencies view sorts each column by prio-weight by default, with a switch to plain weight or fewest crossings; the pill hover shows weight, factor and prio-weight.
- `[test_gate] on` kiest wanneer de test-gate draait: `commit` (standaard, zoals voorheen), `pr` (vóór een `gh pr create`, op de branch-diff) of `both`. Bij `pr` en `both` blokkeert een commando dat een commit en een PR-create combineert, met het verzoek ze te splitsen. Een onleesbare `lighthouse.toml` blokkeert nu ook een `gh pr create`, en bij een onleesbare config zonder `on` noemt het blok bij de commit nu `on` in plaats van `forge.default_branch`; de oorzaaktekst blijft gelijk.

### Changed

- In the Priorities tab, the Milestones view labels its computed order `%` instead of `Computed`: that order sorts milestones on the share of issues done. The button's accessible name and tooltip say `% done`.

### Fixed

- A Controller issue that has nowhere to go is now recovered or returned with a reason (pusher question with another answer, answered question without a run, closed PR, missing park marker, idle safety net). A busy workplace and an untrusted answer now show up in the UI.

## [v0.26.0] - 2026-11-23

### Added

- This repository now enables its own daily report and gives the process report a fixed place under docs/developer/verslag.
- `lighthouse level` shows the setup level of a repository, the stand per component, how often each component on `log` would have reported since the level was set, and which hooks of the next level are not measured yet. It never claims the next level is within reach.
- A component can now be set to the stand `log` in `[components]`: its Go hook runs but never blocks and never speaks, and writes one line per would-be report to a logbook outside the repository.
- `lighthouse init` now knows setup levels (`light`, `standard`, `strict`): `--level` chooses what gets installed, `level` in `lighthouse.toml` and `.lighthouse/components.toml` record the choice, and `[components]` switches single components on or off; the requirements of switched-off components no longer count. A first `init` in a new repository chooses `light`, and an existing repository without `level` behaves as `strict`. `init` now also fails on an invalid `lighthouse.toml`, because an existing file is read with `config.Load`.
- Skill texts now carry `if installed` conditional references, and a `[calls]` table keeps the hand-overs between skills consistent per level. The managed block drops the lines of components that are off and warns when a core gate is not on.

### Changed

- `git commit --no-verify` (and `-n`) is now blocked by its own base hook `no-verify-check`, on every branch and at every level: it has no stand and no override, so it stays blocked when `commit-test-gate` or `main-commit-gate` is off. The `--no-verify` rule in the instruction block is its own line, so it stays at every level. Update the `lighthouse` binary before `init --upgrade` reaches a machine: an older binary does not know `no-verify-check`, and because the hook is in `blocking` it would block Bash calls there.
- Dashboard: issue numbers without # on a light chip, a system/light/dark switch in the header, all UI text in English.

### Fixed

- The controller page links a workspace to `<workspace_url>/terminal/<id>`, the path of the new kenn-forge, instead of `/workspaces/<id>`.

## [v0.25.0] - 2026-11-23

### Added

- The location of the worktrees can now be set with `[worktree] root` in `lighthouse.toml` (default `.claude/worktrees`, relative to the main checkout or absolute, also outside the repository). Hooks, the worktree audit and the skills read that location, and `lighthouse init` warns about a repository or worktree root inside a sync folder.

### Changed

- The Milestones view in the Priorities tab now lists shaped milestones first by percent done, then milestones still in shaping by finished and total issues, and empty milestones last.
- The new `[pr_gate] issue` setting (`optional`, `required` or `evidence`) lets a repo decide how strict `pr-create-gate` is about the issue a pull request names, and `lighthouse-write-pr` follows it.
- Een rode `policy` of `lint` van de workflow-pusher gaat niet meer meteen terug naar de gebruiker: de pusher post een 🤖 Herstel, en tick hervat de run die de handoff schreef zodat die de workflow-wijziging zelf repareert. Na twee rondes zonder groen geeft tick het issue alsnog terug met een 🤖 Teruggegeven. Een Teruggegeven van de token-login zet de telling terug.
- De tick en triage starten in volgorde van prio-gewicht (milestone-rang en `blocked_by`, #445) en de board-Priority is nu een handmatige override: `P0` vóór alles, `P1` of leeg volgt het gewicht, `P2` achter alles; `/api/priorities` toont het gewicht.
- A controller run of start-issue that finds the work already on the default branch now ends in a handoff to /lighthouse-close-issue or a question instead of plain chat text, so the controller no longer hands the issue back.
- lighthouse-route-issue now stops at needs_hands and needs_testing and reports what the human has to do first; the triage marker for those labels holds while the label stays.

### Fixed

- `lighthouse pins check` meet een upstream met meer dan 1000 releases (openai/codex) weer: de releases worden newest-first gelezen en de meting stopt na de pagina met de release van de pin, zodat GitHub geen 422 ("Only the first 1000 results are available") meer geeft en een meting een paar pagina's kost in plaats van ongeveer 35.

## [v0.24.1] - 2026-11-22

### Fixed

- De loop-kaart toont de nacontrole-vervolgstap (#394) als werkend; `loop-roadmap` op `main` is weer groen.
- Een controller-run die de usage-gate parkeert schrijft zijn resume-marker nu naar `<LIGHTHOUSE_STATE_DIR>/resume`, de map die een kenn-forge-container deelt met de host, en de controller leest die map naast de eigen marker-map. Zo gaat een geparkeerde run in een container niet meer terug met *geen handoff of vraag*. Een marker die de controller niet kan lezen geeft de reden *geparkeerd, marker niet leesbaar*. (#513)

## [v0.24.0] - 2026-11-22

### Added

- Lighthouse legt de richting van een repo vast in drie documenten (strategie, uitgangspunten en areas), met de nieuwe sleutel `paths.strategy` in `lighthouse.toml` en een vormtest die ze controleert.
- `lighthouse check-hooks` checks that the hooks registered in `.claude/settings.json` can run: the shell (`sh`, or Git Bash on Windows), the scripts, the line endings and a smoketest per hook. `lighthouse init` runs it after writing and prints the result, and sets `.gitattributes` rules so a checkout does not turn the hooks into CRLF.
- Direction documents are optional for every repo: `lighthouse init --direction` seeds a strategy, tenets and one file per area from templates (only what is missing, never overwriting), and `lighthouse direction check` verifies them in any language and stays silent in a repo without those keys.

### Changed

- A red step of the workflow pusher that an answer `push` cannot act on (trigger, config, route, floor, policy, lint, and every refusal of the merge pusher) is no longer a 🤖 Question but a 🤖 Returned with `reason: workflow pusher red: <step>`, the diff folded and the command under *Push it yourself* or *Merge it yourself*; tick then gives the issue back with `needs_hands`. A real pusher Question opens with the question itself, so the controller's list of open questions no longer shows the whole diff.
- `write-issue`, `map-planned` en `close-issue` lezen de richting van de repo voordat ze iets doen.
- A close-issue check that waits for a predecessor now ends in a handoff to itself (or asks a question) instead of ending silently, and a close run that ends with neither gets its own reason, "nacontrole: criteria open". A blocked issue may now get a spec but no plan, both interactively and in the controller.
- The tool pins in `lighthouse.toml` follow upstream again: codex 0.171.0 (was 0.157.0), kenn-forge 0.8.0 (was 0.5.1) and roborev 0.75.0 (was 0.69.0).
- De afhankelijkhedengraaf in de Prioritering-tab tekent de toestand met dezelfde vormentaal als de milestone-balk, en issues zonder afhankelijkheden krijgen een volwaardige kaart in een raster onder de graaf.
- `IssueItem` en `Planning` van de GitHub-forge gebruiken geen GraphQL meer. Een leeg GraphQL-budget laat het opzoeken van een boarditem en het tabblad Prioritering daardoor niet meer falen. Een gearchiveerd item blijft vindbaar, ook in een nieuw proces, als een eerdere boardlezing het zag (tot 30 dagen daarna). `MilestoneCount.Done` telt nog altijd alleen als *completed* gesloten issues.
- Bij een vol Codex-budget reviewt roborev met Claude, zolang `claude` op PATH staat en het Claude-alarm uit is. Daardoor eindigt een workflow-push in een vol Codex-venster niet meer in een Vraag. De marker en het record noemen de agent.
- Lighthouse runs natively on Windows: Claude Code runs the hooks in Git Bash, where every core hook passes, the test gate included. The getting-started guide, the install page and the agent guide now name that route, with Git for Windows as the requirement; WSL is no longer needed. The site opens the Windows tab for a Windows visitor.

### Fixed

- `lighthouse init --upgrade` treats a file that only has CRLF line endings as unchanged and writes it back with LF, without `--force`. An existing CRLF file without a manifest line is also repaired by `init`.
- A run in a kenn-forge container whose transcript is not on the host is no longer handed back as *no handoff or question* at its first ended turn with a running subagent (#514). The adapter now reads such a transcript from the devcontainer for every profile, not only `software`, and a transcript that stays not measurable counts as work after the Stop: the run stays open until the silence or runtime rules decide.
- Een antwoord op een 🤖 Vraag dat de prompt van de hervatting boven de 64 KiB van kenn-forge brengt, maakt de start niet meer onmogelijk: de prompt bevat dan alleen het begin van het antwoord en een verwijzing naar de comment met het volledige antwoord. Een kort antwoord blijft letterlijk. De grens (`protocol.PromptLimit`) staat op één plek.

## [v0.23.0] - 2026-11-22

### Added

- `lighthouse init` sets `"language": "dutch"` in `.claude/settings.json` when `[project] language` is `nl`, so Claude Code replies in Dutch; a `language` that is already there stays, with a warning. The core block now also puts chat replies in `[project] language`, except with `en`.
- De repokaart heeft een stand Upgrade die per rij toont wat `init --upgrade` doet en waar `--force` nodig is.
- De weergave *Milestones* van het tabblad Prioritering heeft een stand *Prioriteit*, naast *Berekend*, met Omhoog en Omlaag. `lighthouse serve` schrijft daarbij een regel `Priority: N` in de beschrijving van de milestone (`POST /api/priorities/milestone-ranks`) en eist daarvoor een `Origin` gelijk aan `Host`. De Vite-devproxy staat daarom op `changeOrigin: false`.
- De geplande job `map-planned` zet open issues met het label van een geplande kaart als geplande items op hun kaartdocument en stelt een vraag waar de plek of de wens onduidelijk is. Deze repo zet de job aan (elke dag om 05:00).
- Een run kan zijn eigen `CODEX_HOME` krijgen: is die gezet, dan meten `lighthouse codex-usage`, de roborev-gate en `lighthouse usage` alleen die home, en haalt `review-run` zijn `auth.json` daar vandaan. Zonder `CODEX_HOME` blijft alles bij `~/.codex` en `~/.codex-specreview`.

### Changed

- The *Open questions* block of `lighthouse serve` shows only the question itself, numbered in a bundle; where, what, the options and the commands stay on the issue behind the link.
- `lighthouse init` schrijft een korter core-blok in `AGENTS.md`: de lijst met skills is eruit, want de skillcatalogus draagt ze, en de regels over de ontsnapping en de worktree zijn ingekort, want de hookmeldingen dragen ze; `lighthouse init --upgrade` verwijdert daarnaast het shellblok.
- Een tick doet minder opeenvolgende GitHub-reads: de blokkades van een gesloten issue worden niet meer gelezen en een open PR wordt per head hoogstens één keer verrijkt met mergebaarheid en checks.
- `write-issue` legt bij een nieuw issue met het label van een geplande kaart de plek en de wens van het item vast.

### Fixed

- `run.sh` neemt het build-slot als bestand met noclobber (`O_EXCL`) in plaats van met `mkdir`. De uutils-`mkdir` van de CI-runner `ubuntu-26.04` is niet atomair: parallelle runs wonnen het slot soms tegelijk en bouwden dubbel, wat `TestRunShBuildsOnceAndNeverWaits` willekeurig rood maakte.
- A tick reports a kenn-forge clone that is no longer bare (`core.bare` not `true`, or `core.worktree` set) with the repair, and exits 1. Cleanup removes a workspace whose worktree directory is gone when its PR merged or its branch is nowhere, instead of keeping it as `not measurable`.

## [v0.22.0] - 2026-11-21

### Changed

- The status model now runs through tick and triage: every returned issue ends on To do with one label, parking is To do with `blocked_issue` (the tick moves it back), a `needs_*` label on a Controller issue starts no run, and triage sets `needs_shaping` at gate 4c. `On hold` is no longer written and no longer a required board status. After the upgrade, Controller issues whose last protocol comment is their own return move once to To do with a label.
- De milestone-balk in het tabblad Prioritering tekent elk issue in een van vijf toestanden (af, actief, oppakbaar, mens nodig, geblokkeerd) met één vormentaal, en groepeert de blokjes per toestand. De API levert daarvoor het blokkerende label, of er een needs_*-label op staat, de open vraag en de gesloten issues mee.

### Fixed

- Een controller-run die op een ander open issue wacht, start niet langer elke tick opnieuw. De tick geeft het issue terug (`dezelfde handoff als de vorige, zonder voortgang`) zodra een uitvoerende handoff woordelijk gelijk is aan de vorige, waarvan de run al klaar is. De skill `write-handoff` noemt de uitweg: eerst de `blocked_by`-relatie en het label leggen, dan pas de handoff schrijven.

## [v0.21.0] - 2026-11-21

### Added

- Een nieuwe poort controleert dat elke directe import in een manifest is gedeclareerd: `lighthouse imports check` draait `go mod tidy -diff` (Go), knip (node) en deptry (Python), per Stop-hook (`go-imports-gate`, `python-imports-gate`, `node-imports-gate`) en in `commit-test-gate`, ook met `[test_gate] command = ""`. Uitzetten kan alleen met `[imports] check = false`. Kan de commit-gate de check niet draaien, dan blokkeert zij met `COULD NOT CHECK`; de Stop-hooks melden dat zonder te blokkeren. Bekende beperking: bij `git commit -a` in één Bash-aanroep is er bij `pre` nog niets gestaged, dus slaat de commit-gate de check over; stage in een aparte aanroep. In een Expo-project zonder `main` of entry vindt knip niets. De CI-job `canary` houdt de checkers zelf in de gaten.

### Changed

- `/lighthouse-close-issue`, `lighthouse unblock-dependents` and `lighthouse worktree-audit` now read and write issues and pull requests through `lighthouse forge` instead of `gh`, so they work on GitLab as well as GitHub; checking workflow runs and the release flow still use `gh`. Without an unblock lane (GitLab, or GitHub without a bot in `[ci]`) the session releases the waiting issues itself with `lighthouse unblock-dependents`, which reports `released issues not read` with exit 1 when it cannot read the forge, and exits 2 with one line on stderr when the token is missing or the configuration is broken. When `worktree-audit` cannot read the PR status from the forge, it now writes one line to stderr instead of staying silent.

### Fixed

- An unreadable `post-failed.json` left by an earlier run in the same session no longer hands a later run back with *post mislukt: notitie onleesbaar*. Such a note is now dated by its file's modification time, which serve sends in the new `X-Lighthouse-Mod-Time` header on a node.

## [v0.20.0] - 2026-11-21

### Added

- The `lighthouse.db` database now holds a telemetry data model: trajectories, sessions, assignments, usage and findings, with idempotent writers and a linking rule for interactive sessions.
- `lighthouse measure-recovery` meet per gemergde PR het herstel in de 7 dagen na de merge (fix- en revert-commits op dezelfde bestanden, bug-issues die de PR noemen) en het aantal `fix-pr`-rondes ervoor, en schrijft dat idempotent in `lighthouse.db` (tabellen `recoveries` en `recovery_items`, migratie 0011). Alleen GitHub.
- New command `lighthouse state`: `show <nr>` prints the state of an issue (done, active, needs human, blocked or ready), `label <nr> <key>` sets a blocking label with the rank rule (the lowest rank wins, the others go), and `return <nr> <key>` also moves the issue to `To do` on the board, leaving its Priority alone. Triage gate 0 now uses the same rules.

### Changed

- `plan-review-record` now writes the review record on every machine; the host.toml restriction and exit code 3 are gone.
  The review record is now schema 6 and carries a `trajectory` (repo and issue, or `null`), taken from `--issue` or the issue branch and `forge.repo`.
  The new `lighthouse review-index [--ledger <path>]... [--issue <n>]` links the findings of plan and spec review records, and the rulings of an SDD ledger, to their trajectory in `lighthouse.db`; `plan-review-record write` runs the same indexing after writing (a failure there is a warning).
- Core hook blocks now carry the reason as `[<hook>/<id>]`. The go and shell hooks block a configuration that switches off a floor rule (the linters `errcheck`, `govet`, `ineffassign`, `staticcheck` and `unused`, and the shellcheck codes SC2164, SC2046, SC2115, SC2155 and SC2034), and name the route for existing debt: `issues.new-from-rev` for Go, a motivated `# shellcheck disable=SCxxxx <reason>` for shell.
- The controller reads and writes the GitHub board, pull requests and blockers through REST with conditional requests, so an exhausted GraphQL limit normally no longer stops a tick.
- `post-artefact`, `labels` (and so `init --create-labels`) and `worktree-audit` no longer call `gh` but read and write through the forge layer, so they work on GitLab too. New forge methods `CommitKnown`, `CreateLabel`, `PullHeads` and `IssueClosingHeads`, and a new command `lighthouse forge label create`. `lighthouse init` no longer writes the GitHub workflows on a GitLab repo; the workflows keep `gh`, recorded as an exception in `lighthouse-forge`.
- The skills fix-pr, write-handoff, review-plan and upgrade no longer call `gh` directly but go through `lighthouse forge`, so they work on GitLab too, and `requires.toml` names `gh` only per forge. New commands: `lighthouse releases`, `lighthouse forge pr checks`, `forge pr view --comments` and the read form `forge issue status <nr>`.

### Fixed

- A controller run whose handoff or question post fails no longer stalls the chain: the run leaves a `post-failed.json` note, and the controller posts the comment itself or hands the issue back with the error. `lighthouse post-artefact` no longer uses GraphQL.

## [v0.19.0] - 2026-11-19

### Added

- Scheduled job `reflect` (#121): a `[[schedule]]` block with `job = "reflect"` has a skill read the prompts of the repo's sessions and write one document of skill candidates. A Go gate counts the sessions since the last round (interactive and controller, told apart by the run history; sessions of scheduled runs do not count) and skips a round below `min_sessions`; Go writes the prompts into one corpus file with the sections Interactief and Controller, within `max_corpus_bytes`, which the run reads instead of raw sessions. The run may write one dated document and `output_dir/index.md`, with no Bash; the corpus never reaches the branch. See `docs/tick.md`.

### Fixed

- A controller run that ends with a handoff to `/lighthouse-close-issue` and no pull request now closes at once and starts the close-check run, instead of waiting for a pull request until `max_runtime` hands the issue back with *time-out*.
- The close check after a merged `Refs` PR now runs on its own branch `closecheck/issue-<n>-pr-<pr>`, made from `origin/<default branch>`, so it follows the skills of the default branch instead of a stale issue branch.

## [v0.18.0] - 2026-11-19

### Added

- `lighthouse serve` shows a Prioritering tab with a dependency graph, milestone progress and issues without a milestone.
- A workflow change now reaches origin without a run ever holding a token with `workflow` scope: a run whose branch touches `.github/workflows/` no longer pushes (`workflow-push-gate`) but hands off with `next: push-workflows`, and the tick starts `lighthouse push-workflows`. That process checks the worktree, roborev, a policy, `actionlint` and `zizmor`, has two or three reviewers in a `bwrap` sandbox judge a pre-merge workflow (in `shadow` mode by default: the answer `push` permits the commit), and then pushes with the workflow token from `[dispatch.workflow_push] token_file`. Without that table the route is off. The pusher also has a merge path, but the assumption that GitHub refuses such a merge with the run token is not verified. See `docs/tick.md` and `docs/install.md`.
- Scheduled job `map-refresh` (#121): a `[[schedule]]` block with `job = "map-refresh"` keeps the codebase map fresh. A Go gate measures the drift of `origin/<default branch>` since the last commit that touched `map_dir` (changed files under `drift_paths` plus a weight per new directory) and skips, runs the fast map or the full map; the result is checked for completeness (`documents`, `min_lines`), mirrored into `publish_dir` with an `index.md`, and lands through the auto-merged PR of the scheduled run. Invalid params are a config error logged at each tick. See `docs/tick.md`.
- The forge token can now be set per repo through `forge.token_env` instead of only `GH_TOKEN`/`GITHUB_TOKEN`, and triage, serve and ask open a forge per repo behind a forge interface.
- Lighthouse spreekt nu met GitLab: `[forge] kind = "gitlab"` (met `host` voor een zelf gehoste GitLab en `GITLAB_TOKEN`) opent een GitLab-client achter dezelfde forge-interface, `serve` toont de runs van zo'n repo en `run` accepteert subgroepen. De status van een issue komt uit de ingebouwde issuestatus van GitLab (*On hold* en *Controller* moeten op de bovenste groep van de lifecycle staan), en `[forge.board]` kent voor GitLab alleen `status_options` en `priority_options`. De Python-scripts van `pack/core` blijven voor GitLab ongeschikt tot een follow-up.
- `lighthouse forge` is het nieuwe oudercommando voor wat beide forges delen: issues, PR's en MR's, milestones, labels, blockers en `api` als uitwijkweg (in Evidence alleen GET), op GitHub en GitLab, zonder `merge`-commando en met de exitcodes 0, 1 en 2. De skill `lighthouse-forge` beschrijft per forge wat verschilt, en `lighthouse-start-issue`, `lighthouse-route-issue`, `lighthouse-write-issue` en `lighthouse-write-pr` gebruiken `lighthouse forge` in plaats van `gh`; `gh` blijft nodig voor `gh auth token` als terugval. De hooks (`pr-create-gate`) en `lighthouse evidence` werken op beide forges, en `board-start` draait zonder `gh`. De overige skills en scripts met `gh` volgen in vervolgissues.
- `lighthouse pins check` measures what lighthouse took over (skills, files, plugins and tools) against upstream and against what is installed, and `lighthouse init` reports local pin drift on stderr.
- `lighthouse pins lane` and the weekly `pins.yml` workflow turn each pin that is behind or cannot be measured into one draft PR (a clean merge of a skill or file, on `pins/<key>`) or one issue (a conflict, a plugin or tool behind its release, an error), without duplicates and without ever merging.
- `lighthouse report day|week|month` makes a report of merged PRs, closed issues, open PRs and new roadmap issues, enabled per repo with `[report] enabled = true`.
- `/lighthouse-upgrade` brings a repository to the version of the installed `lighthouse` binary: it offers `lighthouse self-update` when a newer release exists, shows the release notes in between, runs `lighthouse init --upgrade` in a worktree, checks the test gate, `check-instructions.sh` and `No changes.`, and commits only what the upgrade wrote. Push and PR follow only after your approval.
- `lighthouse agent-audit` lists the hooks, permission rules, skills, agents, rules and MCP servers of a repository, its user and its enabled plugins, each with its source, and reports conflicts between them and project hooks that overlap a lighthouse hook; it changes nothing. The first `lighthouse init`, and `lighthouse init --upgrade --audit`, end with a short summary, and the new skill `/lighthouse-audit-agent-config` judges each overlap candidate. See `docs/agent-audit.md`.

### Changed

- The shared instructions now say a branch that is already pushed is updated with `origin/<default branch>` by `git merge`, never by rebase plus force-push. `lighthouse-write-handoff` and `lighthouse-fix-pr` follow that rule.
- `pr-create-gate` runs in the `lighthouse` binary through `.claude/hooks/lighthouse/run.sh` and no longer needs `python3` or `jq`, and the skills `write-pr` and `close-issue` check and run Evidence rows with `lighthouse evidence check|run` and check a PR body outside Claude Code with `lighthouse pr-body-gate`, in place of `evidence.py` and `pr_body_gate.py`. Update the binary on your PATH before `lighthouse init --upgrade`: an older binary does not know these commands, and `pr-create-gate` then blocks every Bash call.
- `commit-test-gate` runs in the `lighthouse` binary through `.claude/hooks/lighthouse/run.sh`, and needs no `python3` or `jq` any more. Gate slots now also work on Windows. Update the binary on your PATH before `lighthouse init --upgrade`: an older binary does not know this hook.
- The skill scripts `board-start`, `post-artefact`, `unblock-dependents` and `worktree-audit` are now commands of the `lighthouse` binary (`lighthouse board-start`, and so on) and need no `python3` for them any more; the unblock workflow downloads the binary instead of installing `uv`. Update the binary on your PATH before `lighthouse init --upgrade`: an older binary does not know these commands.
  
  A `dev` manifest outside the lighthouse repository (for example a binary built by `go install @main`) now makes the unblock-dependents workflow fail, where the Python version worked. `lighthouse init --upgrade` removes `.lighthouse/lib/lighthouse_lib/{protocol,artefacts,pr_body_gate,git_invocations,repo_identity}.py`: that matters for any project script that imports one of them.
- `lighthouse check-instructions` replaces `.lighthouse/scripts/check-instructions.sh` and no longer needs `python3` or `sha256sum`. A repository that calls `.lighthouse/scripts/check-instructions.sh` from its own hooks or CI must switch to `lighthouse check-instructions`, because `init --upgrade` removes the script.
- De pakketten `go` en `node` leveren `gate_go.py` en `gate_node.py` niet meer mee: `[test_gate] command` roept `lighthouse gate go` en `lighthouse gate node` aan, met dezelfde uitvoer en exitcodes. `lighthouse init --upgrade` zet het oude commando om en meldt andere verwijzingen naar de scripts. De `lighthouse`-binary op het PATH moet deze release zijn, anders geeft de test-gate `unknown command "gate"`. `python3` staat niet meer in `requires.toml` van `go`, `node`, `shell` en `expo`.
- De Python-lib van `pack/core` (`.lighthouse/lib/`) en `create_labels.py` zijn weg: geen script van `pack/core` is nog Python. `lighthouse init --upgrade` ruimt ze op in een bestaande repo; een lokaal gewijzigd bestand onder `.lighthouse/lib/` blijft staan en wordt gemeld. Een host zonder `python3` werkt nu volledig, behalve voor het pakket `python` (`ty-gate`, `gate_python`, `python-standard`). De installatiegids vraagt Python niet meer als vereiste. Werk de binary op je PATH bij vóór `lighthouse init --upgrade`.
- `lighthouse serve` rebuilds the forge overview every 90 s with a 60 s time-out per build, and the page re-reads *Open questions* and *Returned* every 15 s, so a new question or return is on the page within the 3-minute tick interval.
- Every packaged skill now declares its origin (`metadata.origin`), so a pin check can tell the skills lighthouse wrote from the ones it took over.
- Breaking: a run on another kenn-forge node now keeps its content (carrier, transcript, markers, usage brake, stop and kill) on that node, reached through `lighthouse serve` with `[node] token_file`; every `[dispatch.nodes.<name>]` in `host.toml` now needs `serve_url` and `serve_token_file`, and the node's own `host.toml` needs `[dispatch.forge]` and `[dispatch.profiles]`. Without `[node]` the routes under `/api/node/v1/` stay 404, and `serve` does not start without a forge token. macOS example: `deploy/launchd/com.lighthouse.serve.plist`.
- A slot that a closing run frees in a tick now goes to the starts of that same tick, for `slots`, `max_software` and node slots; a parked run, a fix-pr handoff and a merge free nothing until the next tick.

### Fixed

- `lighthouse-close-issue` in controller mode asks one question when an acceptance criterion is still open after the merge (new work, split off or close), instead of ending silently and being handed back with *no handoff or question*.
- `lighthouse gate go` now selects the package of a deleted file or directory also when its path runs through a symlink, such as `/var` to `/private/var` on macOS.
- The transcript of a run in the devcontainer now lists its subagent transcripts by name, as on the host, also when the container's file system does not sort them, such as APFS on macOS.
- `go install` of a tag now serves the web UI instead of the placeholder.
- The controller no longer hands a run back when its workspace only runs ahead of `origin/<branch>`: the run starts on that HEAD, and a resume of the same session is never handed back for own work. `/lighthouse-write-handoff` now pushes the branch before the `🤖 Handoff` in controller mode and in the pause form, never the default branch.

## [v0.17.0] - 2026-11-14

### Added

- The dispatcher can place a run on another kenn-forge node. `[dispatch.nodes.<name>]` in `host.toml` names a node and its slots, a profile gets a `node`, and `[controller.locations]` with `[labels] location_prefix` in `lighthouse.toml` lets an issue's location label pick the profile. The brake counts slots per node, and a resume or retry stays on the node of its run. A repo that already has `location_prefix` is unaffected until it adds `[controller.locations]`: without that table location labels are ignored. Real runs on another node still wait for #327, because forge reports no session id there.
- `checkpoint_scan.py push --report-rss` reports gitleaks' peak RSS per batch. `docs/secret-scan.md` gets a *Host-deploy* section with an example systemd user service and hourly timer that push checkpoints scanned; a held ref leaves the unit `failed`.

### Changed

- `code-language-check` runs in the `lighthouse` binary (`lighthouse hook code-language-check`) instead of bash and Python; the verdicts are unchanged. Python that tokenizes but does not parse (`x = = 1`) is now scanned instead of reported as `COULD NOT CHECK`. Update the `lighthouse` binary on your PATH and run `lighthouse init --upgrade`.
- `bash-write-check` runs in the `lighthouse` binary through `.claude/hooks/lighthouse/run.sh`, and `go-lint-gate` and `ty-gate` find the checkouts of a turn with `lighthouse turn-roots`. Update the binary on your PATH before `lighthouse init --upgrade`: an older binary does not know these commands.
- `lighthouse roborev-gate`, `lighthouse roborev-comment` and `lighthouse codex-usage` replace the Python scripts in `write-pr` and `fix-pr`.
- Open questions and Returned now answer straight from an overview that serve refreshes every 2 minutes, the page polls every minute, and on a forge failure the page shows an error instead of old data.

### Fixed

- A fix-pr start no longer waits for a free slot: it replaces the run that closes in the same tick, which already holds one. With all slots held by runs on a red PR, the tick started nothing and those runs stayed open.

## [v0.16.2] - 2026-11-13

### Fixed

- `lighthouse tick` writes the run view after apply: a run the tick starts shows in `GET /api/runs` and *Running runs* after that same tick, and a run it closes is gone after that same tick, instead of one tick later. The tick timer in `deploy/systemd/lighthouse-tick.timer` now starts the tick every 3 minutes instead of every 5; hosts that copied the unit copy it again.

## [v0.16.1] - 2026-11-13

### Fixed

- The `lighthouse serve` page now follows the dark colour scheme of the system; before, it always stayed light. The workspace id in *Workspaces to clean up* links to kenn-forge, as it already did in a run row. Screen readers no longer hear the tick age every minute, only the refresh.

## [v0.16.0] - 2026-11-13

### Added

- `host.toml` gets an optional boolean key `host.controller`. `true` makes `lighthouse config host-check` and `plan-review-record` treat this machine as the controller host without measuring an address (for a host without Tailscale); `false` says it is not. Without the key nothing changes: `host.tailscale_ip` bound on this machine decides. Upgrade order: run `lighthouse init --upgrade` in every repository on the host first, then set the key.
- `lighthouse measure-start-issue-kpi` and `lighthouse measure-fix-pr-kpi` replace `.lighthouse/scripts/measure_start_issue_kpi.py` and `measure_fix_pr_kpi.py`, with the same metrics, flags and JSON output. `lighthouse init --upgrade` removes the two scripts; update the `lighthouse` binary on your PATH before you run the measurements in the `start-issue` and `fix-pr` skills.
- The tick squash-merges a green own PR of a finished run, on the measured head. Fix-pr now also starts on a merge conflict, an unprocessed roborev review and a failed merge, not only on a red PR. The tick's token needs *Contents: write* for this.

### Changed

- The systemd unit prefix of kenn-forge runs now comes from `[dispatch.forge] unit_prefix` in `host.toml`, with no default in the code. Hosts that use kenn-forge must add `unit_prefix = "paia-forge-"`, otherwise every `Stop` fails with an error naming the key.
- The spec and plan reviews run through `lighthouse review-run`, `lighthouse plan-review-record` and `lighthouse review-pair`; they no longer need `python3`. New: `lighthouse codex-usage read|budget`. `lighthouse usage codex` changes its JSON: `source_file` is now always present (`null` when unset), there is a new `reset_credits` key, and the time per Codex home comes from `[codex_usage] app_server_timeout_seconds` instead of a fixed 20 s.

### Fixed

- `lighthouse serve` no longer shows `done · next tick decides` for a run whose session still has background work or an open turn after its Stop. The page now shows such a run as `working`, the same measure the tick uses to decide a run is done.

## [v0.15.0] - 2026-11-09

### Changed

- `main-commit-gate` and `worktree-check` run in the `lighthouse` binary through `.claude/hooks/lighthouse/run.sh`. They no longer need `python3` or `jq`. Update the binary on your PATH before `lighthouse init --upgrade`: an older binary does not know these hooks, and `main-commit-gate` then blocks every Bash call.

### Fixed

- A controller run in a container that mounts the controller state but not the host's `~/.cache/lighthouse` now parks when the usage window is full. The meter also writes the usage alarm next to the pause flag, and in a controller run the usage gate and `lighthouse usage alarm` read that copy when their own alarm is missing.

## [v0.14.0] - 2026-11-09

### Added

- The `lighthouse serve` page now has separate Running, Parked, Queue and Night blocks and a summary
  row of tiles that jump to each block. Every run shows its phase, task progress, duration and stand
  (working, waiting or done). While a refresh runs, the page header shows `refreshing…` instead of
  each card.
- `lighthouse config`, `lighthouse headings` and `lighthouse protocol` replace the Python config readers in skills: `lighthouse config <key>`, `lighthouse config --json <key>` and `lighthouse config host-check` read `lighthouse.toml` and `host.toml` with the exit codes and output of `config.py`. Hooks can run through `.claude/hooks/lighthouse/run.sh`.
- `lighthouse usage alarm` prints the valid usage alarm and replaces `alarm.sh`. The hooks `usage-gate`, `permission-check` and `md-link-check` now run through `run.sh <name>` on the lighthouse binary with the same verdicts as before, and the stop gates of the `go` and `python` packs read the alarm through the binary.

### Changed

- Skills and `AGENTS.md` read `lighthouse.toml` and the headings through `lighthouse config` and `lighthouse headings` instead of `config.py` and `headings.py`, and the `python` pack's `ratchet.py` and `prcov_issues.py` call the binary too. Update the `lighthouse` binary on your PATH before you run a skill: an older binary does not know `config` and the skill reads every key as unset.
  CI jobs that run `ratchet.py` (`pack/python`) must now install the `lighthouse` binary, since it reads its config through `lighthouse config --json`.
- The `lighthouse serve` page is named lighthouse, with the version as a badge in the header.
  Everything about the automatic runs sits under the Controller section heading, which also shows
  the age of the last tick. The browser title is `lighthouse · Controller`.

### Fixed

- The kenn-forge link in the Controller section can point elsewhere than the forge API lighthouse
  talks to: set `[dispatch.forge] web_url` in `host.toml`, for instance to the tailscale serve
  address. Without `web_url` the link stays `[dispatch.forge] url`.

## [v0.13.2] - 2026-11-08

### Fixed

- The controller no longer hands back a run as "no handoff or question" while the session waits on a subagent it resumed with `SendMessage`, as a subagent-driven-development fix round does.

## [v0.13.1] - 2026-11-08

### Fixed

- `lighthouse tick` now cleans up a workspace whose HEAD is behind the head of its merged PR, for
  example after a fix pushed from another session, instead of keeping it as `unpushed commits`.
  When that PR head cannot be fetched, the workspace stays as `not measurable`.

## [v0.13.0] - 2026-11-08

### Added

- `forge.kind = "gitlab"` is valid in `lighthouse.toml`, with repository paths that have subgroups (`group/subgroup/name`) and an optional `forge.host` for a self-hosted GitLab. `lighthouse init` recognises GitLab remotes (https, scp and `ssh://`, gitlab.com and self-hosted via `--forge-host`) and proposes `[forge]`. There is no GitLab client yet.
- In the `lighthouse serve` UI the Refresh button spins and each card shows `refreshing…` while a
  refresh runs. Every `owner/name#number` links to the newest comment of that issue on GitHub.
- `lighthouse tick` can run without kenn-forge: with `[dispatch] workplace = "local"` in `host.toml`
  each run gets a git worktree and a detached `claude -p` on the host. `deploy/systemd/` has a tick
  unit and timer for it.
- `lighthouse init --labels` proposes a label taxonomy file, `[labels]` and `[paths] labels` in the usual diff, under the same single approval. Add `--create-labels` to create the missing labels on the GitHub remote afterwards, or leave it out to get the `gh label create` lines to run yourself.

### Changed

- `host.tailscale_ip` is optional in `host.toml`, so a host without Tailscale can set the `gate_*` keys. Run `lighthouse init --upgrade` in every repository on the host first: an older copy rejects a `host.toml` without `tailscale_ip`, and its test gate then blocks every commit.

### Fixed

- Een fix-pr-start die de rem uitstelt of de pauze tegenhoudt, wacht nu in de wachtrij zoals elke
  andere start. De run blijft open en er volgt geen 🤖 Teruggegeven "PR rood" meer; gaat de rem open
  en is de PR nog rood, dan start `/lighthouse-fix-pr` in die tick. Een actieve blokkeerder, het
  plafond en een gebruikte SHA geven het issue nog steeds terug.

## [v0.12.1] - 2026-11-07

### Fixed

- A reused forge workspace follows `origin/<branch>` after the branch was rebased and force-pushed:
  commits that are on origin as a patch-equal commit no longer count as own work. A workspace with real
  own work or a dirty work tree no longer starts the run silently on its old `HEAD`; the dispatcher hands
  the run back with the reason, the workspace and the number of own commits.

## [v0.12.0] - 2026-11-07

### Added

- `lighthouse self-update` replaces the binary with the newest release when it is newer and its checksum matches; `deploy/systemd/lighthouse-upgrade.timer` runs it daily and restarts `lighthouse.service`.

### Fixed

- The dispatcher no longer hands back a controller run whose session ended its turn to wait for a background Bash task or an async subagent; such a run now counts as working until that work ends.

## [v0.11.4] - 2026-11-07

### Fixed

- The worktree audit measures a lock pid without `/proc`, so it works on macOS; a pid it cannot measure
  blocks removal. `docs/host-assumptions.md` lists every assumption about the host.

## [v0.11.3] - 2026-11-07

### Fixed

- A new start of an issue no longer fails with a kenn-forge 500 while the session of a run handed back as "waiting on a permission" still lives in its workspace: the start ends that earlier claude after its claim.

## [v0.11.2] - 2026-11-07

### Fixed

- On native Windows (Git Bash), `commit-test-gate` and `bash-write-check` no longer block every commit on a missing `fcntl` module, and `lighthouse usage` can take its lock. A `[test_gate] command` still cannot run there: the gate slots need `flock`.

## [v0.11.1] - 2026-11-07

### Fixed

- `/lighthouse-write-handoff` prints the block after the `AskUserQuestion` instead of before it. The question dialog hid the block, so the user often saw none.

## [v0.11.0] - 2026-11-07

### Added

- `lighthouse triage` reads `milestone_title_exclude` in `[controller.triage]`: an issue in a milestone whose title matches that regex is no candidate.

## [v0.10.1] - 2026-11-07

### Fixed

- A controller run in the devcontainer no longer stalls on a permission prompt when a skill reads its own reference files from the plugin cache.

## [v0.10.0] - 2026-11-07

### Changed

- `/lighthouse-close-issue` entry B closes an issue in the same turn once the verdict table is shown with every criterion `demonstrably done` and the DoD met, without a confirmation question. Every other outcome still stops before the close.
- `/lighthouse-write-pr` now always links the issue with `Refs #N`, with an Evidence table of the proven criteria, and `/lighthouse-close-issue` runs that table after the merge and closes the issue. A controller run that finishes a build pushes and hands the PR to a fresh `/lighthouse-write-pr` session, and the controller starts the close check after every merged PR it opened.

### Fixed

- The shell package verifies its pinned `shellcheck` download with `shasum -a 256` when `sha256sum` is missing, as on macOS. CI now runs the Go and Python tests on macOS as well.

## [v0.9.0] - 2026-11-07

### Added

- Release binaries now embed the real web UI, so `lighthouse serve` works after a plain download.

### Changed

- The test gate waits, within its deadline, while the host has less `MemAvailable` or free swap than `gate_min_mem_available_gb` and `gate_min_swap_free_gb` in `host.toml`, `gate_slots` caps the gate slots per host, and lighthouse's own gate passes `--basetemp` to pytest.
- `lighthouse-write-pr` updates the document that a label of a linked issue names, such as a map, in the same PR. `lighthouse-write-issue` sets such a label after checking the issue against that document.

### Fixed

- Controller runs in the devcontainer no longer strand silently. `Kill` and `Stop` find the session's `claude` in every devcontainer, so a new start in an existing workspace no longer fails with a 500. The tick reads a Software run's transcript from the container and sees an unknown command within one tick. A start moves a plan path from another checkout into the run's own worktree. The lighthouse project settings enable the superpowers plugin.

## [v0.8.8] - 2026-11-06

### Fixed

- `lighthouse tick` now closes an open run on an issue that left Controller and On hold, such as a close-check run whose issue `lighthouse-close-issue` already moved to Done. Before, such a run never closed and kept holding a slot.

## [v0.8.7] - 2026-11-06

### Fixed

- In a clone of a fork `gh pr create` opened the PR in the upstream repo, because `lighthouse-write-pr`
  passed no `--repo`. The skill now passes `--repo` with `forge.repo`, as does every other writing
  `gh` command in the skills, and `pr-create-gate` blocks a `gh pr create` without `--repo`, `-R` or
  `GH_REPO` and names the exact `--repo <forge.repo>` to add.

## [v0.8.6] - 2026-11-06

### Fixed

- `lighthouse init` and `init --upgrade` now warn when git ignores a file they install, for example `.lighthouse/lib/` under a `lib/` rule, with the rule that ignores it. Such a file works locally but never reaches a commit.

## [v0.8.5] - 2026-11-02

### Fixed

- The dispatcher starts `/lighthouse-review-spec` and `/lighthouse-review-plan` again: its allowlist
  still held the names from before the rename and returned every review handoff. A handoff with an
  old name now starts the review under its new name.

## [v0.8.4] - 2026-11-02

### Fixed

- The checkpoint secret scan no longer holds checkpoints back on Entire's `turnAttributionKey` or on an Anthropic beta header that gitleaks cut off at a chunk boundary.

## [v0.8.3] - 2026-11-02

### Fixed

- The tick now removes the forge workspace of an issue that left Controller once it has no open run, no live foreign session, no local changes and no unpushed commits. A workspace it must keep is listed under *Workspaces to clean up*.

## [v0.8.2] - 2026-11-02

### Fixed

- The install guide for agents now has the agent ask to add `@AGENTS.md` to an existing `CLAUDE.md` and carry on, instead of leaving it open and stopping before the check.

## [v0.8.1] - 2026-11-01

### Fixed

- `bash-write-check` no longer hands a file that lighthouse itself installed (a file unit in `.lighthouse/manifest.toml`) to its gates, so `ruff format` or `gofmt` no longer rewrites it when `lighthouse init` runs in an agent's Bash call, and `lighthouse init --upgrade` afterwards says `No changes.`

## [v0.8.0] - 2026-11-01

### Changed

- The `lighthouse-triage.service` example in `docs/triage.md` now loads the token from an `EnvironmentFile`, sets a `PATH` that finds `claude`, and runs the binary from `~/go/bin`, where the install guide puts it.
- The *De pauzevlag* section of `docs/usage-gate.md` now says how to set the pause flag: `lighthouse pause` and `lighthouse pause off`, with a link to `tick.md#pauze`.

### Fixed

- A controller run that ended on a question, a handoff or Done no longer leaves its `claude` running in the workplace, so resuming it after an answer no longer fails with `submit initial message failed`. The tick ends only that session's process, never the unit, so an interactive session in the same worktree runs on.

## [v0.7.3] - 2026-11-01

### Fixed

- `docs/tick.md` (*Pauze*) no longer says a running run carries on during a pause. The tick starts nothing, and a running controller run parks at its next tool call; the text now says so and links to the pause flag in `usage-gate.md`.

## [v0.7.2] - 2026-11-01

### Fixed

- `lighthouse triage` no longer forwards an issue to `Controller` when a commit under another issue number already did the work. The judgment now weighs the code it reads, and reports such an issue as already done.

## [v0.7.1] - 2026-11-01

### Fixed

- A controller run that asks a question with `lighthouse ask` now stops without posting a handoff. The run instructions and the handoff skill both say so, so the question stays the last turn on the issue and the answer resumes the session.

## [v0.7.0] - 2026-11-01

### Changed

- `docs/tick.md` now says in the *Pauze* section that a parked run shows as `parked` in `GET /api/runs` and on the *Running runs* card.

### Fixed

- A controller run now writes the text of a `lighthouse ask` question in the `[project] language` of `lighthouse.toml`, so a question no longer comes out half in English.

## [v0.6.0] - 2026-11-01

### Added

- `/lighthouse-write-pr` runs a local roborev (Codex) review before the PR is opened when `[review] roborev = "local"` is set, processes the findings and records them in a PR comment. The dispatcher starts `/lighthouse-fix-pr` on a red PR (trigger `fixpr`), at most 3 runs per PR; after that the run returns with "PR red after 3 fix-pr runs".

### Changed

- `docs/tick.md` now has a *Zicht* section that points to `GET /api/runs` and the *Running runs* card of `lighthouse serve`, with a link to `docs/install.md`.

### Fixed

- Triage now judges an issue in a temporary export of the tracked content of the default branch, so it no longer reads untracked files, ignored files or other worktrees. A free-text field that is too long, or a `redundancy_evidence` field with prose instead of references, now makes the judgment invalid.
  The judgment no longer loads Claude Code settings sources: only `env` and `modelSettings` are taken from the user settings file, so auth that lives only there (for example `apiKeyHelper`) no longer reaches it.

## [v0.5.0] - 2026-11-01

### Added

- A map of your repo after `lighthouse init` in `docs/site/repo.html` shows, as a tree, every place `init` writes, with a link to where each is explained. A switch shows what `init` adds and which of your files it edits. A test fails when `init` writes to a place that is not on the map.
- The web UI has a *Running runs* card, fed by the new read-only `GET /api/runs`: the open and parked runs with their command, trigger, profile, workspace and measured stand, and the deferred starts with their reason. It reads the state the tick writes every tick, so it costs no forge calls. With `[dispatch] repos` in `host.toml`, `serve` now shows every repo listed there instead of the one `--repo`, and every question, returned issue and run carries its `repo`, shown as `owner/name#number`.

### Changed

- The configuration page reads more easily. In `lighthouse.toml` and `host.toml` what a key does now stands as a comment behind the key, aligned per table, with a heading and a blank line per topic. Below the files each table has a title and a short explanation, and a key with a fixed set of values shows them as options with the default highlighted, such as `nl` and `en` for `[project] language`.

### Fixed

- A launch the workplace refuses now names its reason on the tick line and posts a 🤖 Returned *start failed: <reason>* under its 🤖 Started, so the issue shows why no agent runs. An uncertain launch names its cause on the tick line and posts nothing, since an agent may be running.

## [v0.4.1] - 2026-11-01

### Fixed

- A resumed run without a measurable transcript is no longer returned as silent on its first tick: the forge-silence rule now counts from the run's start at the earliest, as the transcript rule already did.

## [v0.4.0] - 2026-11-01

### Added

- A map of the configuration in `docs/site/config.html` lists every key of `lighthouse.toml` and `host.toml` with whether you set it, its default, and the skills, hooks and code that read it. A test fails when a key in `config.py` or the `[usage]` table of `host.toml` is missing from the map.
- `lighthouse tick` checks one shared brake on the host before every start or resume: the pause flag, the usage window, MemAvailable, slots and software runs, with the reason in the deferred line. `lighthouse pause [--until HH:MM]` and `lighthouse pause off` set and clear the pause flag, and a controller run the usage guard parked resumes with `ga verder` after the reset.
- `lighthouse tick` parks an executing issue that has an active blocker (a `🤖 Geparkeerd` comment with `blocked_by`, then the board to On hold), finishes a half-done park on the next tick, and puts the issue back in Controller once no blocker is active; an On hold set by a human stays untouched. The overview (`lighthouse serve`, `/api/questions`, `/api/returned`) shows only Controller issues when the repo is in `host.toml [dispatch]` with a `[forge.board]`.
- `lighthouse triage` routes the candidate issues of every repo with `[controller.triage]` through one read-only `claude -p` judgment each, writes a triage comment with the route line (and design questions at gate 4c), and moves an issue on gate 4a, 4b or 2 to `Controller` with a `🤖 Handoff` that waits for the night window. `--dry-run` judges without writing.

### Changed

- The configuration page in `docs/site/config.html` reads as a reference now: first where `lighthouse.toml` and `host.toml` live, then both files in full with a comment and the default of every key, and per table one row per key with its level, default, what it does and what reads it. It replaces the key buttons, the level filter and the drawer. A test fails when the files on the page stop passing `config.py`.
- On the loop and the session map, a click on a chip or a handoff that the chosen route passes by now switches to the first route it is on, so the clicked step lights up with its neighbours.
- The loop shows auto-answer as its own planned step, next to triage: a controller run that takes a clear recommendation itself instead of asking.
- The loop map now lives at `loop.html`; `chain.html` forwards there, so older links keep working. The route buttons no longer show the gate number of `route-issue`, such as "(4c)".
- The GitHub section of the reference page now explains what lighthouse keeps on GitHub: issues, milestones, labels, the board and pull requests. It also says what `lighthouse init` puts in `.github/`: the pull request template and, with `[ci]` set, the unblock-dependents workflow, and no CI, release workflow or issue templates.
- The tick now decides the outcome of every open run: it hands the issue back with an honest reason when a session is silent, waits on a permission prompt, did not start, or leaves a draft, closed or red PR. It stops the session when needed and closes a run whose issue was closed. A new hook, `permission-check`, notes a permission prompt of a controller run.
- A pull request that touches only `CONTRIBUTING.md`, `SECURITY.md` or `CLA.md` no longer starts the Go jobs in CI, and each CI pytest part names itself in the pytest header (`LIGHTHOUSE_PYTEST_SHARD=2/3`), also under `-n auto`.

### Fixed

- The triage comment of `lighthouse triage` no longer turns `@name`, `#N` or `owner/repo#N` in the model's free text into a mention or a cross-reference: a zero-width joiner follows the `@` or `#`. The gate-0 blockers and the `#N` of a possible duplicate, which Go writes itself, stay clickable.

## [v0.3.0] - 2026-11-01

### Added

- A map of one session in `docs/site/session.html` follows a turn from prompt to stop: the writing skills that load before the model writes, and every hook on the event it runs on, with its matcher, package and behaviour. The index and the getting-started guide link to it.
- The system map (`system.html`) now shows lighthouse in three steps: install once on your workstation, `lighthouse init` in your repo, and run the loop, with every box linking to the details. A new reference page (`reference.html`) lists every skill, agent, hook and workflow per pack, each linking to its place in the repository. Every map now gives each sort of part one glyph from a single table, and the chain map is called "The loop".
- `lighthouse tick` runs as its own process next to `lighthouse serve`: it reads `[dispatch]` from `host.toml`, claims runs in the shared SQLite run state and reports every repository it skips, with the reason.
- `lighthouse tick` reads the board, the pull requests and the comments of trusted authors for every dispatchable repository, skips a repository whose state has not changed, and `lighthouse gather <repo-dir>` prints that snapshot as JSON.
- The dispatcher can prepare a kenn-forge workspace, start an agent in it through a carrier file, stop it and clean up leftovers, with rules for a busy workplace and for workspaces that must stay.
- `lighthouse tick` now decides and applies after the gather (start, resume, defer, close, restore the rocket), `lighthouse run <owner/name>#<n>` starts one issue at once, and `lighthouse ask` posts a question from the workplace.
- A new package `node` adds `gate_node.py`, the test-gate selector for a JavaScript project: when the commit touches the package directory it runs the npm scripts you name (lint, typecheck, test) after any drift check (`--drift gen=src/api`). Add it with `lighthouse init --upgrade --pack node` and put it in `[test_gate] command` yourself, for example `python3 .lighthouse/scripts/gate_node.py --dir web -- lint test`, and list exit code 3 (could not check) in `[test_gate] unchecked_exit_codes`.
- Install with your agent: paste one sentence from the install page, and the agent follows a guide written for it, asking before it installs or writes anything.
- A map site in `docs/site/` shows how an issue moves through lighthouse, from idea to close, with the skills, agents, hooks and GitHub steps at each phase and the packs `init` adds. Open it with `python3 -m http.server --directory docs/site`; it is also published on GitHub Pages.

### Changed

- The chain map no longer has an "Always on" band: it shows the flow from idea to main. `usage-guard` is on the session map, and `instrument` and `worktree-audit`, which sit outside that flow, move to the overview map later.
- The chain map shows three planned handoffs: build to verify-pr and merge to close-issue (#147), and a red PR to fix-pr (#119).
- The chain map shows the pick-up steps in the order `start-issue` runs them, draws the chosen route as a solid yellow line, keeps the "Always on" band lit on every route, and opens the details of a chip in a drawer from the right, with the routes it is on and its neighbours on the chosen route.
- On the chain map every skill, agent and hook is on at least one route, with examples marked as such, and a new route shows work without an issue. The details say whether a step is a skill, an agent, a hook or a workflow and how it starts (user-invoked, invoked by a skill, model-invoked or a hook event), and list how it works as steps.
- On the chain map, agents have a colour of their own, the legend lists Superpowers first, and the details name what a step is and how it starts in one term each.
- The chain map explains its reasoning in a "Wait, but why?" section, hides planned steps behind a "Show roadmap" switch, and marks every agent with ◆ whatever starts it.
- The chain map's roadmap layer shows exactly the open issues labelled `chain` (now roborev and automatic triage), checked by a new `chain-roadmap` workflow. The chain page explains its routes and handoffs in a short "Wait, but why?", the overview page carries the broader "Why lighthouse?", and the details end with a link to the part's full definition.
- The chain map's details explain each step in a few sentences, with a "How it works" section on the mechanism and a "When, who and why" section for the facts. It draws only the chosen route, shows the commit and write hooks as examples on the small-job route, and places the link check at the spec.
- The system map (`system.html`) shows `in repo: $ lighthouse init` as the head of step 2, no longer lists `host.toml` in that step, and drops its legend. Rules and Config, and The loop and A session, now each have a colour of their own on every map.
- Skills and hooks now follow one naming convention: a skill is named after its task (`write-pr`) or ends on `-standard`; a hook ends on `-gate` (can stop the action) or `-check` (reports after the action). "Write gates" are now "write checks". Skills (all keep the `lighthouse-` prefix in the installed name): `verify-pr` is `write-pr`, `handoff` is `write-handoff`, `instrument` is `place-instruction`, `spec-adversarial-review` is `review-spec`, `plan-adversarial-review` is `review-plan`, `worktree-audit` is `audit-worktrees`, `testing` is `test-standard`, `go-writing` is `go-standard`, `python-writing` is `python-standard`, `shell-gates` is `shell-standard`. Hooks: `main-commit-guard` is `main-commit-gate`, `commit-tests` is `commit-test-gate`, `usage-guard` is `usage-gate`, `go-check` is `go-lint-gate`, `ty-check` is `ty-gate`, `worktree-guard` is `worktree-check`, `worktree-linkcheck` is `md-link-check`, `code-language` is `code-language-check`, `bash-write-gates` is `bash-write-check`, `gofmt` is `gofmt-check`, `ruff-format` is `ruff-format-check`, `shellcheck` is `shell-lint-check`. `lighthouse init --upgrade` removes the installed copies under the old names. If you changed such an old copy locally, the upgrade refuses and writes nothing: revert your change, or run it with `--force` to remove the copy anyway. The `[usage_guard]` and `[test_gate]` sections in `lighthouse.toml` keep their names.
- The `lighthouse-spec-adversary` agent is gone: the review skills retry a failed round 1 with Codex themselves.
- The site opens with what lighthouse is and why, and installs on a page of its own: your platform open, the others one click away.
- The `go-check` and `ty-check` Stop hooks now skip a checkout where the turn touched no Go or Python path, and say so in one line instead of linting it. An edit, a Bash write or a commit in the turn still runs the check.

### Fixed

- The session map no longer shows a separate "A skill loads" moment before the tool call. A skill loads through the Skill tool and an agent starts through the Agent tool, so the standard skills and `issue-impact-scout` now sit in the column "The tool or skill call", between the hooks before and after a tool runs. The loop no longer draws the agent, and its legend drops "lighthouse agent".

## [v0.2.0] - 2026-10-31

### Added

- Every GitHub release now carries prebuilt binaries for Linux, macOS and Windows (amd64 and arm64 where available) with a `SHA256SUMS` file, so you can install lighthouse without Go.
- Releases are automatic: a merged fix ships as a patch release, everything else in the weekly minor release; the policy is in `docs/releasing.md`. `/lighthouse-verify-pr` writes a changelog fragment in repositories that opt in with `changelog.d/.lighthouse`.

### Changed

- Since v0.1.6: lighthouse's own code is in English and a code-language hook checks it, blocking Stop gates stay quiet while a valid usage alarm is set, and the test gate now runs after the commit and only on what the commit touches. `/lighthouse-write-issue` gained a path for updating an existing issue, the repository has a getting-started guide, contribution guidelines and a CLA check, and work started on a web UI that shows open questions, returned issues and the usage window (release binaries still serve a placeholder page).

### Fixed

- lighthouse builds on Windows again; `lighthouse serve` reports that its database lock is not supported there.

## Earlier versions

v0.1.0–v0.1.6: internal pre-releases.
