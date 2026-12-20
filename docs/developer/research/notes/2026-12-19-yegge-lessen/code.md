# Code: Beads, Gas Town en Gas City

Gelezen op 2026-12-19 uit blobless clones van `main`. Commitaantallen zijn zonder merge-commits
(`git log --no-merges`), per maand van 2026. Geen van de zeven repo's is gearchiveerd
(`archived: false` volgens de GitHub-API).

## beads

- URL: https://github.com/gastownhall/beads · gelezen 2026-12-19 · laatste commit 2026-12-17
  (`d021f43`), laatste stabiele release 1.4.0 (tag 2026-12-10), 1.4.1-rc.2 op 2026-12-19.
- Status: **levend**, wel dalend tempo sinds de piek in februari.

| jan | feb | mrt | apr | mei | jun | jul | aug | sep | okt | nov | dec |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1061 | 1177 | 847 | 422 | 454 | 198 | 738 | 472 | 265 | 445 | 200 | 56 |

**Wat het doet.** `bd`, een "distributed graph issue tracker for AI agents, powered by Dolt": een
afhankelijkheidsgraaf als geheugen voor coding agents, in plaats van markdown-plannen
([README](https://github.com/gastownhall/beads/blob/main/README.md)).

**Ontwerpkeuzes.**
- *Issuegraaf.* Blokkerende relaties `blocks`, `parent-child`, `conditional-blocks` (B alleen als A
  faalt) en `waits-for` (fan-in over alle kinderen); niet-blokkerend `related`, `tracks`,
  `discovered-from` e.a. Gates brengen externe condities (PR-merge, CI-run, timer) in de graaf
  ([dependencies.md](https://github.com/gastownhall/beads/blob/main/docs/core-concepts/dependencies.md)).
- *Ready-queue.* `bd ready` toont werk zonder open blokkers; `bd update <id> --claim` zet atomair
  assignee + `in_progress`; `bd close` maakt afhankelijken vrij. Hiërarchische ids `bd-a3f8.1.1`
  voor epics; `bd defer --until` verbergt een ouder en zijn kinderen.
- *Ids.* Hash-ids (`bd-a1b2`) i.p.v. volgnummers, omdat agents, branches en forks anders botsen bij
  merge ([hash-ids.md](https://github.com/gastownhall/beads/blob/main/docs/core-concepts/hash-ids.md)).
- *Opslag en merge.* Dolt is de enige bron van waarheid: embedded (één schrijver,
  `.beads/embeddeddolt/`) of `dolt sql-server` (meerdere schrijvers). Sync over machines met
  `bd dolt push/pull` naar `refs/dolt/data` op dezelfde git-remote, los van de codebranches;
  Dolt doet cell-level merge. `.beads/issues.jsonl` is alleen nog export voor viewers, geen backup
  en geen sync-kanaal: import is upsert-only en ziet geen deletes
  ([sync-concepts.md](https://github.com/gastownhall/beads/blob/main/docs/core-concepts/sync-concepts.md),
  [dolt.md](https://github.com/gastownhall/beads/blob/main/docs/architecture/dolt.md)).
- *Productgrens.* Beads kent geen orkestratie: routing, modelkeuze, retries en scheduling horen in
  de laag erboven; extra data gaat eerst in issue-metadata. Beads wordt geen storage-engine; een
  `depguard`-regel verbiedt `dolthub`-imports buiten `internal/storage/` en `internal/doltserver/`
  ([PROJECT_CHARTER.md](https://github.com/gastownhall/beads/blob/main/engdocs/PROJECT_CHARTER.md)).
- *Agentintegratie.* `bd init` schrijft `AGENTS.md` en hooks voor Claude Code, Codex en Cursor;
  `bd prime` geeft werkcontext plus herinneringen; `bd rules audit/compact` zoekt tegenspraak in
  `.claude/rules/*.md`; `bd github sync` werkt standaard in twee richtingen.
- *Roadmap 1.4.* Versioned beads met `expectedRevision`-CAS, achter een flag
  ([ROADMAP.md](https://github.com/gastownhall/beads/blob/main/ROADMAP.md)).

**Verwijderd en waarom.**
- Feb 2026, 0.51.0: "Dolt-native cleanup" in acht fasen: daemon, 3-way merge-engine,
  tombstones/soft-delete, JSONL-synclaag, SQLite-backend en storage-factory weg; `bd sync` werd een
  no-op "as Dolt handles persistence directly"
  ([CHANGELOG](https://github.com/gastownhall/beads/blob/main/CHANGELOG.md),
  [Phase 6](https://github.com/gastownhall/beads/commit/a3bf3ee38178b590d2bb4339670236ebc69cce97)).
- Mrt 2026: SQLite "Beads Classic" en de laatste daemon-resten weg; bd is "purely CLI-driven"
  ([87493ce](https://github.com/gastownhall/beads/commit/87493ce917c79d2425601bae7f79e5304c8fef28)).
- Jul 2026: pluggable backends (Postgres/MySQL/SQLite) gebouwd en vóór een release teruggedraaid,
  "to keep Beads as simple as possible and consume as few resources as possible"
  ([#4847](https://github.com/gastownhall/beads/commit/69f33cedd31dba2c814bcc198ebb0d1304a9d759),
  [PROPOSAL-pluggable-storage-backends.md](https://github.com/gastownhall/beads/blob/main/PROPOSAL-pluggable-storage-backends.md));
  twee dagen later ook SQLite opnieuw weg, alleen Dolt blijft
  ([6fd9dbd](https://github.com/gastownhall/beads/commit/6fd9dbda7db846556cb23ec81d0284c254346940)).
  Verwijderde backends blijven als "tombstone" herkend en falen gesloten.

## gastown

- URL: https://github.com/gastownhall/gastown · gelezen 2026-12-19 · laatste commit 2026-12-17
  (`c781c12`, README-notitie) · laatste release v1.2.1 op 2026-06-06.
- Status: **in onderhoud, opgevolgd door Gas City**. Na juli bijna alleen security-, dependency- en
  docsfixes; de README raadt aan "running Gas Town as part of Gas City"
  ([6f35d06](https://github.com/gastownhall/gastown/commit/6f35d068f79bdaa9aa1e925c707048f03f853f2c)).

| jan | feb | mrt | apr | mei | jun | jul | aug | sep | okt | nov | dec |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1036 | 1864 | 1111 | 177 | 330 | 111 | 113 | 0 | 0 | 8 | 5 | 2 |

**Wat het doet.** `gt`, een "multi-agent workspace manager" voor 20–30 agents in tmux, met werk in
Beads ([README](https://github.com/gastownhall/gastown/blob/main/README.md)).

**Ontwerpkeuzes.**
- *Rollen.* Mayor (coördinator); per rig (repo) Polecats (vaste identiteit, kortlevende sessie,
  eigen worktree), Witness (levenscyclus), Refinery (merge-queue); Deacon patrouilleert over alle
  rigs, Dogs doen onderhoud. Convoys bundelen beads; Molecules zijn TOML-formules als stappen.
- *Merge-queue.* Refinery batcht merge requests na `gt done`, draait gates en merget naar main met
  een "Bors-style bisecting queue".
- *Propulsion principle.* "If you find something on your hook, YOU RUN IT": geen supervisor die
  vraagt of je al begonnen bent
  ([propulsion-principle.md](https://github.com/gastownhall/gastown/blob/main/docs/concepts/propulsion-principle.md)).
- *ZFC, Zero Framework Cognition.* "Agent decides. Go transports.": Go-code maakt geen
  inhoudelijke afwegingen ([plugin-system.md](https://github.com/gastownhall/gastown/blob/main/docs/design/plugin-system.md)).
- *Capaciteit en kosten.* `scheduler.max_polecats` begrenst dispatch "to prevent API rate limit
  exhaustion" ([scheduler.md](https://github.com/gastownhall/gastown/blob/main/docs/design/scheduler.md));
  cost tiers met effort per rol. Escalatie op ernst via `gt escalate`; `gt seance` bevraagt eerdere
  sessies via `.events.jsonl`.

**Verwijderd en waarom.**
- `gt swarm` en `internal/swarm`, verouderd "in favor of gt convoy" (−2.278 regels)
  ([3137ca4](https://github.com/gastownhall/gastown/commit/3137ca4b237a34424f7e7f0562e76c91c1e06c20)).
- Dolt-branch per polecat: er werden geen branches meer gemaakt, dus de code ging weg
  ([fffd558](https://github.com/gastownhall/gastown/commit/fffd5585092040f9a0f23b1d2f38a8f55a7c76fe)).
- JSONL-fallbacks, mee met Beads naar Dolt-only
  ([b4d1414](https://github.com/gastownhall/gastown/commit/b4d141454acc4d0975018e43d207f68a3e04b77e)).
- Heuristiek `shouldBeWisp` (gokte op titels/labels), omdat het ZFC schond; de check doet nu alleen
  data-integriteit ([8a9efdc](https://github.com/gastownhall/gastown/commit/8a9efdc098c197c1ad19aafc24560e56fe244400)).

## gascity

- URL: https://github.com/gastownhall/gascity · gelezen 2026-12-19 · laatste commit 2026-12-19
  (`77fde84`) · laatste release v1.5.3 op 2026-12-16.
- Status: **levend, hoofdproduct**; "stewarded by Gas City, Inc.".

| jan | feb | mrt | apr | mei | jun | jul | aug | sep | okt | nov | dec |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| — | 315 | 1030 | 1136 | 922 | 820 | 693 | 481 | 531 | 1071 | 573 | 191 |

**Wat het doet.** `gc`, een platform om "software factories" uit teams van coding agents te bouwen.
Je geeft werk; een formule deelt het op in beads, draait agents parallel, gate't elke stap op
review en toont alles in een dashboard
([README](https://github.com/gastownhall/gascity/blob/main/README.md)).

**Ontwerpkeuzes.**
- *Zes primitieven*: Agent, Bead, Formula, Rig, Pack, Event. De SDK bevat "zero hardcoded role
  names"; Mayor, Witness enz. zijn packconfiguratie. Een nieuwe primitief moet de "Primitive Test"
  halen, met als derde voorwaarde "Judgment out of Go"
  ([nine-concepts.md](https://github.com/gastownhall/gascity/blob/main/engdocs/architecture/nine-concepts.md)).
- *Supervisie.* `gc supervisor run` host per city een controller: tick (standaard 30 s) plus fsnotify
  op `city.toml`, reconcilieert gewenste tegen draaiende sessies, schaalt pools via een
  `check`-commando ([controller.md](https://github.com/gastownhall/gascity/blob/main/engdocs/architecture/controller.md)).
  Health Patrol volgt Erlang/OTP: config-drift via SHA-256-fingerprint, crash-loop-quarantaine
  (`max_restarts` per `restart_window`, alleen in geheugen), idle-timeout
  ([health-patrol.md](https://github.com/gastownhall/gascity/blob/main/engdocs/architecture/health-patrol.md)).
- *Crons/watchers.* Orders met triggers `cooldown`, `cron`, `condition`, `event`, `manual`; een
  exec-order draait shell zonder LLM, een formula-order maakt een wisp voor een agentpool
  ([orders.md](https://github.com/gastownhall/gascity/blob/main/engdocs/architecture/orders.md)).
- *Handoffs.* Mail is een bead van type `message`; nudge typt tekst in een sessie. Formules v2
  compileren naar een graaf met control beads (check, retry, fan-out, tally, drain).
- *Merge-queue* zit in de Gastown-pack: polecat → refinery → closed, zonder aparte MR-beads.
  Strategie per bead: `direct` (fast-forward + push) of `mr`/`pr`; in PR-modus sluit de bead pas
  als de merge-commit op de doelbranch is geverifieerd
  ([mol-refinery-patrol.toml](https://github.com/gastownhall/gascity-packs/blob/main/gastown/formulas/mol-refinery-patrol.toml)).
  Polecats verloren hun sluitrecht: "only refinery closes work beads"
  ([8e8d837](https://github.com/gastownhall/gascity/commit/8e8d837d04e2480da172ee3ba95a7593879a660c)).
  `internal/reviewquorum` legt reviewverdicten per lane vast (`pass`, `fail`, `awaiting_reviewers` …).
- *Fences.* De bead-store heeft geen CAS, geen atomaire batches op externe stores en transacties die
  niet kunnen lezen; elke sessie-refactor noemt welke fence hij gebruikt
  ([session-store-fences.md](https://github.com/gastownhall/gascity/blob/main/engdocs/design/session-store-fences.md)).
- *Sandboxing.* Expliciet geen sandbox: "Those commands are a feature, not a sandbox." Bead-tekst,
  mail en PR-tekst gelden als onbetrouwbare data; geërfde env-vars die op secrets lijken worden
  gestript ([trust-boundaries.md](https://github.com/gastownhall/gascity/blob/main/docs/reference/trust-boundaries.md)).
  Runtimes: tmux, subprocess, exec, Kubernetes, ACP.
- *Kosten.* Config `pricing` per (provider, model); voorstel "usage facts" met tokens, wall-time en
  `CostUSDEstimate` per run, `Unpriced` gemarkeerd i.p.v. weggelaten
  ([usage-facts-v0.md](https://github.com/gastownhall/gascity/blob/main/engdocs/design/usage-facts-v0.md)).

**Verwijderd en waarom.**
- SQLite/coordstore-bead-provider: "the sqlite coordination-store experiment is over"; nu een
  harde fout ([fc4fd18](https://github.com/gastownhall/gascity/commit/fc4fd18021e0d6e257fece81693d60eb35694b9b)).
- Per-key controllerstack (workqueue, router, barrier) na de single-pass planner
  ([9e8370e](https://github.com/gastownhall/gascity/commit/9e8370e35c5419c3f67d982faf8350058238e5cd));
  roadmap 1.6: reconciler v2 vervangt de tick-reconciler, "and the legacy path is deleted"
  ([ROADMAP.md](https://github.com/gastownhall/gascity/blob/main/ROADMAP.md)).
- Order `wisp-compact`, die nooit een wisp selecteerde maar wel als geslaagd telde
  ([e2cb303](https://github.com/gastownhall/gascity/commit/e2cb3038b04efb25d37de14f798e575d30010a22)).
- Run-diff-tab in het dashboard; alleen het transcript bleef
  ([c1c2c20](https://github.com/gastownhall/gascity/commit/c1c2c2049d99a4fb3b025883ca078748d3206fae)).

## gascity-packs

- URL: https://github.com/gastownhall/gascity-packs · laatste commit 2026-12-11 · **levend, laag
  tempo**. Per maand: mrt 55, apr 11, mei 61, jun 124, jul 62, aug 20, sep 41, okt 36, nov 26, dec 1.
- Opt-in packs, geïmporteerd via `pack.toml` en gepind in `packs.lock` (commit + sha256 in
  [registry.toml](https://github.com/gastownhall/gascity-packs/blob/main/registry.toml)). Onder meer
  `gascity`, `gastown`, `github`, `pr-pipeline`, `pr-review`, `superpowers`, `bmad`, `gstack`,
  `slack-*`, `runtime-cloudflare`, `runtime-herdr-core`.

## gascity-project-dashboard

- URL: https://github.com/gastownhall/gascity-project-dashboard · laatste commit 2026-12-13 ·
  **levend** (wekelijkse bot-commit): mei 5, jun 4, jul 4, aug 11, sep 3, okt 4, nov 5, dec 2.
- Een wekelijkse workflow schrijft een rij in `data/gascity/snapshots.jsonl` en publiceert Markdown
  naar de gascity-wiki ([README](https://github.com/gastownhall/gascity-project-dashboard/blob/main/README.md)).
- Metrics ([Project-Dashboard.md](https://github.com/gastownhall/gascity-project-dashboard/blob/main/dashboard/Project-Dashboard.md)):
  bereik (stars, forks, views/clones 14 d, release-downloads, referrers); productvertrouwen (CI-succes
  7 d, mislukte main-commits, mediaan/p90 CI-duur, docs aanwezig); community (issues/PR's geopend en
  gesloten 7 d, open en stale PR's, extern aandeel, merge-tijd, first human response,
  "Human-reviewed agent PRs, 30d"); kwaliteit (stale issues, bug-, docs- en regressie-issues,
  Dependabot- en code-scanning-alerts); ecosysteem (aantal packs).
- Stand 2026-12-13: 854 open PR's, waarvan 511 stale; 101 PR's gemerged in 7 dagen; human-reviewed
  agent-PR's 0 % ("Needs attention"); 150 Dependabot- en 159 code-scanning-alerts.

## wasteland

- URL: https://github.com/gastownhall/wasteland · laatste commit 2026-11-01 · **sluimerend**: feb
  133, mrt 169, apr 25, mei 2, jun 3, jul 1, okt 4, nov 1 (okt–nov alleen dependency/security).
- "Federation protocol for Gas Towns": elke rig forkt een commons-database op DoltHub (wanted board,
  rig-register, opleveringen); `wl claim`, `wl done --evidence <PR-url>`, reputatie via "stamps"
  ([README](https://github.com/gastownhall/wasteland/blob/main/README.md)).

## rbe-worker

- URL: https://github.com/gastownhall/rbe-worker · laatste commit 2026-11-08 · **levend,
  infrastructuur**: sep 5, okt 43, nov 3.
- Worker en gedeelde clienttooling van de remote-execution-farm (Bazel) "rbe-west", afgesplitst uit
  gascity en beads. Producten gebruiken het op commit-SHA, nooit `main`; downloads zijn gepind op
  sha256 en in tijd begrensd ([README](https://github.com/gastownhall/rbe-worker/blob/main/README.md)).

## Vergelijkbaar met lighthouse

- *Grootboek.* Beads/Gas City houden werk in Dolt (hash-ids, cell-level merge); lighthouse gebruikt
  GitHub-issues en het board. Beads gooide JSONL-sync, de 3-way merge-engine en de daemon weg toen
  Dolt dat overnam: een eigen synclaag bleek duur, en lighthouse heeft er geen.
- *Ready-queue.* `bd ready` + atomaire `--claim` lijkt op tick die issues kiest. Beads typeert
  blokkades (`blocks`, `waits-for`, `conditional-blocks`) en heeft gates op PR/CI/timer.
- *Supervisie.* De Gas City-controller (tick 30 s, reconcile, crash-loop-quarantaine, idle-timeout)
  is de tegenhanger van tick; orders (`cron`, `event`, `condition`) lijken op geplande jobs.
- *Merge.* Refinery merget per bead, `direct` of via PR, en sluit pas na een geverifieerde
  merge-commit. Werkers mogen niet zelf sluiten. Dat lijkt op squash-merge per PR plus
  `lighthouse-close-issue`, dat bewijs achteraf controleert.
- *Regels in code, oordeel bij de agent.* ZFC ("Agent decides. Go transports.") en "Judgment out of
  Go" staan tegenover lighthouse-gates die in Go/shell wel beslissen (`main-commit-gate`,
  `pr-create-gate`). Gas City noemt zijn commando's uitdrukkelijk geen sandbox.
- *Kosten.* Gastown begrensde via `max_polecats` en cost tiers; Gas City begrenst via poolgrootte
  (`max_active_sessions`) en meet via `pricing` + usage facts. Een rem op verbruik zoals de
  usage-brake van lighthouse staat niet in de gelezen docs.
- *Metrics.* Het projectdashboard meet repo-gezondheid (CI, stale PR's, human-reviewed agent-PR's)
  en geen agentkwaliteit. Opvallend: 0 % human review op agent-PR's en 511 stale PR's.
- *Snoeien.* Beide projecten verwijderen veel, en met reden in de commit: verwijderde backends
  blijven als tombstone gesloten falen, en een order die "slaagt" zonder effect gaat eruit.
