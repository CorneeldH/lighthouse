# Inventaris: wat lighthouse al vastlegt als principes, regels, gates en skills

Peildatum 2026-12-11, `main` op `566ba6943`. Alle paden zijn relatief aan de repo-root
(`/home/corneel/repositories/lighthouse`); bronnen staan als `pad:regel` in een code-span, niet als
markdown-link. Tellingen komen uit `wc -l`, `wc -w`, `ls` en `grep` op die commit.

## Welke pragmatische principes belichaamt lighthouse al, en in welk onderdeel?

### Takeaway
Lighthouse belichaamt een groot deel van de Pragmatic-Programmer-ideeën al als *check* in plaats van als advies: DRY (uitgangspunt E plus spiegel- en drift-checks), "crash early" (exitcode 3 `COULD NOT CHECK`), "test your tests" (canary per regel, mutatiecheck), "broken windows" (complexiteitsteller die niet mag stijgen), versiebeheer en automatisering (hooks, CI, releaseworkflow) en "stone soup"/"good enough" (drie niveaus met een `log`-stand). Voor de Unix-filosofie: één binary met deterministische subcommando's, vaste exitcodes en `pad:regel: melding`-uitvoer, en uitgangspunt H "elke handeling als CLI-commando".

### Cited Findings

**Hooks/gates in `pack/core` (Go-code achter `lighthouse hook <naam>`; registratie in `pack/core/hooks/hooks.json`)**

Mechaniek: exit 0 = door, 2 = blok, 3 = `COULD NOT CHECK`; `run.sh` maakt van 3 een blok voor elke hook in `pack/core/hooks/blocking` — `docs/architecture/core.md:178-183`. Blokkeerlijst (8): `main-commit-gate`, `commit-test-gate`, `no-verify-check`, `pr-create-gate`, `workflow-push-gate`, `bash-write-check`, `md-link-check`, `code-language-check` — `pack/core/hooks/blocking`.

| Hook | Event | Wat het afdwingt | Hard/zacht | Bron |
|---|---|---|---|---|
| `main-commit-gate` | PreToolUse Bash | geen commit/push op `main`, ook via `git -C` en `cd` | hard | `CLAUDE.md:15-16` |
| `no-verify-check` | PreToolUse Bash | `--no-verify`/`-n` geblokkeerd op elke branch, basishook | hard, niet uit te zetten | `CLAUDE.md:20-21`, `pack/core/levels.toml:6-15` |
| `commit-test-gate` | Pre/PostToolUse Bash | `[test_gate] command` op de bestanden van de commit; rood melden | hard (pre), meldt rood (post) | `CLAUDE.md:17-19` |
| `bash-write-check` | Pre/PostToolUse Bash | draait de schrijfchecks op wat een Bash-call schreef | hard (draagt standen van andere checks) | `CLAUDE.md:24-25`, `docs/levels.md:26` |
| `pr-create-gate` | PreToolUse Bash | PR-body moet `Closes #N` met bewijs, `Refs #N — <reden>` of `No issue: <reden>` bevatten | hard | `CLAUDE.md:26-27` |
| `workflow-push-gate` | PreToolUse Bash | in een controller-run geen push die `.github/workflows/` raakt | hard, basishook | `CLAUDE.md:28-31` |
| `memory-gate` | PreToolUse Edit/Write/Bash | geen schrijven naar harness-memory (deny, exit 0) | hard (niet in `blocking`) | `CLAUDE.md:38-39` |
| `worktree-check` | PreToolUse Edit/Write | schrijven in main-checkout op `main` | zacht: waarschuwt alleen | `CLAUDE.md:40-41` |
| `md-link-check` | PostToolUse Edit/Write | markdownlink absoluut of naar niets | hard | `CLAUDE.md:42-43` |
| `code-language-check` | PostToolUse Edit/Write | Engelse namen/comments onder `code_language_paths` | hard (log op `light`) | `pack/core/hooks/hooks.json`, `docs/levels.md:29` |
| `level-check` | SessionStart | waarschuwt per kern-gate die niet `on` staat | zacht, nooit blok | `CLAUDE.md:22-23` |
| `telemetry-collect-check` | SessionStart | noteert versies, start `telemetry collect --since-last` detached | zacht, nooit blok | `CLAUDE.md:32-37` |
| `permission-check` | Notification | noteert permissieprompt in controller-run | zacht | `CLAUDE.md:44-47` |
| `usage-gate` | UserPromptSubmit, PostToolUse, SubagentStop, Stop | leest alarm van `lighthouse usage`: waarschuwt bij prompt, blokkeert één keer per venster | zacht-hard: eindigt altijd exit 0, onderbreekt via JSON | `CLAUDE.md:48-50`, `docs/usage-gate.md` (hook eindigt "altijd met exitcode 0") |

Niet-Claude-hooks in core: `secret-scan` (gitleaks in `.git/hooks/pre-push`) en `vuln-scan` (osv-scanner in dezelfde pre-push en in workflow `lighthouse-vuln-scan.yml`; blokkeert alleen wat er *bijkomt*) — `docs/levels.md:30-31`, `docs/vuln-scan.md:1-6`.

**Hooks in taalpacks** (`pack/<taal>/hooks/hooks.json`, bash rond de taaltool):

| Pack | Hook | Event | Gedrag |
|---|---|---|---|
| go | `gofmt-check` | PostToolUse | formatteert stil; blokkeert alleen bij onparseerbaar bestand (`pack/go/hooks/gofmt-check.sh:2-5`) |
| go | `go-lint-gate`, `go-imports-gate`, `go-complexity-gate` | Stop | exit 2 met bevindingen terug naar model (`pack/go/hooks/go-lint-gate.sh:2-5`) |
| node | `node-imports-gate`, `node-complexity-gate` | Stop | idem |
| python | `ruff-format-check` | PostToolUse | pass 1 stil, pass 2 blokkeert op 8 vaste regels (`pack/python/hooks/ruff-format-check.sh:2-6`) |
| python | `ty-gate`, `python-imports-gate` | Stop | blok |
| shell | `shell-lint-check` | PostToolUse | shellcheck; "NOT fail-open" (`pack/shell/hooks/shell-lint-check.sh:4-8`) |
| powershell | `powershell-lint-check` | PostToolUse | PSScriptAnalyzer; ontbrekende tool = exit 2 `COULD NOT CHECK` (`pack/powershell/hooks/powershell-lint-check.sh:4-7`) |

**Skills (19 in `pack/core/skills`, plus `go-standard`, `python-standard`, `shell-standard`, `refresh-expo-lockfiles`; 1 agent)** — omschrijvingen uit `docs/architecture/core.md:141-159` en de frontmatter:

| Skill | Doel in één regel |
|---|---|
| `start-issue` | werk aan een issue beginnen: worktree, bord, route uitvoeren |
| `route-issue` | read-only triage met vijf poorten (0 blocker, 1 bekend recept, 2 bug, 3 instructielaag, 4 hoe-vraag a/b/c), eerste treffer wint (`pack/core/skills/route-issue/SKILL.md:75-216`) |
| `write-issue` | issues en milestones schrijven; milestonebeschrijving = Shape-Up-pitch |
| `write-pr` | per acceptatiecriterium bewijs op de branch, PR-body met Evidence-tabel, lokale roborev-review (`pack/core/skills/write-pr/SKILL.md:9-11,51-53`) |
| `close-issue` | sluiten met AC/DoD-verificatie; ingang C controleert bewijs na merge en heropent zo nodig (`pack/core/skills/close-issue/claude/SKILL.md:3,30,76-77`) |
| `fix-pr` | rode PR, conflict of onverwerkte roborev-review repareren tot groen |
| `review-spec` / `review-plan` | adversariële review door andere modelfamilie (Codex, read-only, schone context), daarna alleen scoped verificatie |
| `test-standard` | wat een goede test is: welke productiewijziging hem rood maakt, classificatiezin, mutatiecheck (`pack/core/skills/test-standard/SKILL.md:3,93-104`) |
| `architecture-scan` | hotspots (commits per bestand) + vijf vragen + verwijdertest → verdiepingskandidaten (ondiep/diep module naar Ousterhout-termen) (`pack/core/skills/architecture-scan/SKILL.md:52-66,97-108`) |
| `place-instruction` | kiest de laag voor een nieuwe instructie (AGENTS.md, rule met `paths:`, skill, hook); "geen hook zonder tegenhanger" (`pack/core/skills/place-instruction/SKILL.md:80-139`) |
| `migrate-memory` | auto-memory verhuizen naar instructie, issue, doc of `host.toml` |
| `write-handoff` | startcommando voor de volgende sessie |
| `audit-worktrees` | worktrees/branches/PR's/sessies in één tabel met oordeel |
| `audit-agent-config` | `lighthouse agent-audit`: conflicten, overlap, always-loaded oppervlak |
| `security-sweep` | periodieke audit van staande toestand (refs, tokens, rechten) |
| `map-planned` | geplande issues op hun kaart zetten (geplande job) |
| `forge` | referentie GitHub vs GitLab |
| `upgrade` | repo naar nieuwe lighthouse-versie in een worktree |
| `<taal>-standard` | KPI-tabel met per rij een commando dat in de repo draait (`.claude/skills/lighthouse-go-standard/SKILL.md`) |
| agent `issue-impact-scout` | smalle read-only verkenning vóór ontwerp/plan, aangeroepen door `start-issue` (`pack/core/agents/issue-impact-scout.md`) |

**Mapping naar Pragmatic-Programmer-/Unix-ideeën (feitelijke aanwezigheid, niet oordeel)**

- *DRY / één bron*: uitgangspunt E "Eén bron boven een kopie die kan afdrijven" (`docs/developer/uitgangspunten.md:47-51`); check 3 spiegelbreuk `.claude/skills` ↔ `.agents/skills` (`pack/core/skills/place-instruction/SKILL.md:247`); architectuurdocs worden gegenereerd en getoetst (`docs/architecture/meta.md:111-113`); CI eist `No changes.` na `init --upgrade` (dogfood, `AGENTS.md:25-29`); rang van een milestone gelezen/geschreven door Go en SPA op dezelfde manier (`docs/priorities.md:55-64`).
- *Crash early / dead programs tell no lies*: uitgangspunt C "Luid 'kon niet controleren' boven stil groen" (`docs/developer/uitgangspunten.md:31-37`); invarianten "een gate die niet kan controleren zegt `COULD NOT CHECK` (exit 3)" met tests `TestUnknownHookExits3`, `TestPanickingHookExits3` (`docs/architecture/core.md:204-206`); "Een selector zonder zijn tool is unchecked, nooit groen" (`docs/architecture/packs.md:102-103`); `unchecked_exit_codes = [3]` (`lighthouse.toml`, `[test_gate]`).
- *Test your tests / ruthless testing*: canary per blokkerende regel, bijectie regel↔canary, `TestCanaryNeverSkips` (`docs/architecture/core.md:208-212`, `docs/architecture/packs.md:94-101`); mutatiecheck en 14 rode vlaggen in `test-standard` (`pack/core/skills/test-standard/SKILL.md:93-124`); beleid "Een test blijft alleen als een productiewijziging hem rood maakt" (`docs/developer/areas/meta.md:16-18`).
- *Design by contract / assertive programming*: elk architectuurdoc heeft een sectie *Invariants* waarin elke invariant een benoemde test heeft (`docs/architecture/core.md:202-220`, `docs/architecture/packs.md:92-104`); de forge-clients houden één contract (`docs/architecture/core.md:217`).
- *Broken windows*: complexiteit: harde grens (cyclomatisch 20, cognitief 25) plus teller die niet mag stijgen tegen `complexity-baseline.toml`; `//nolint` en `eslint-disable` werken bewust niet (`docs/complexity.md:17-27,128-138`); "Zo mag bestaande schuld blijven staan, maar groeit hij niet" (`docs/complexity.md:26-27`); vuln-scan blokkeert alleen wat er bijkomt (`docs/vuln-scan.md:3-5`); lint-configuratie versoepelen is "Bewust niet" N1 van area packs (`docs/developer/areas/packs.md:28`); "Een poort blokkeert op wat de beurt of de commit raakte, zodat oude schuld een repo niet stilzet" (`docs/developer/areas/packs.md:22`).
- *Ubiquitous automation / pragmatic starter kit*: uitgangspunt D "Een check boven een oordeel of een herinnering" (`docs/developer/uitgangspunten.md:39-45`); releases alleen via workflow (`AGENTS.md:30-31`); `lint check` controleert dat linter, pin en CI-stap echt aangesloten zijn (`docs/lint-check.md:1-6`).
- *Version control / small steps*: niets op `main`, worktrees, Conventional Commits, squash-merge, merge i.p.v. rebase na push (`AGENTS.md:14-19,49-53`).
- *Tracer bullets / passend gewicht per taak*: `route-issue` gate 4: a = direct uitvoeren, b = plan, c = brainstorm → spec; "There is no tie-break rule … A rule that always leans to the expensive side when in doubt costs more than that sentence" (`pack/core/skills/route-issue/SKILL.md:194-216`).
- *Orthogonaliteit / ontkoppeling*: per area een crux, leidend beleid en "Bewust niet"-punten met pijl naar de buur-area (`docs/richting.md:20-23`, `docs/developer/areas/*.md`); `architecture-scan` met *seam*, *locality*, *leverage*, *deletion test* (`pack/core/skills/architecture-scan/SKILL.md:52-66`); complexiteitsadvies "verberg een beslissing achter een eigen type of functie … Knip haar niet in stukken die alleen samen te begrijpen zijn" (`docs/complexity.md:241-242`).
- *Stone soup / good-enough / gradual adoption*: zie configuratiemodel hieronder.
- *Don't outrun your headlights*: `usage-gate` onderbreekt één keer per venster en dwingt een hervatbare afronding af (`docs/developer/areas/usage.md:15-17`); tick-rem met pauze, usage, geheugen, plekken (`slots`) en `max_software` (`docs/tick.md:1280-1289`).
- *Unix: één ding goed, tekst, composeerbaar*: uitgangspunt H "Elke handeling als CLI-commando boven een handeling die alleen de UI kent", API en CLI delen één Go-functie per handeling (`docs/developer/uitgangspunten.md:53-59`); skills roepen deterministische `lighthouse`-subcommando's aan i.p.v. shell (`docs/architecture/README.md:7-8`, `docs/architecture/core.md:174-176`); vaste uitvoervorm `pad:regel: melding` en exitcodes 0/1/2 (`docs/richting.md:93-101`), `complexity check` idem (`docs/complexity.md:36-41`); configuratie als platte tekst (TOML, markdown).

**Configuratiemodel en geleidelijke adoptie**

- Drie niveaus `light`, `standard`, `strict`; per component stand `off`, `log` of `on`; skills alleen `off`/`on` (`docs/levels.md:3-14`). Eerste `init` kiest `light` (`docs/install.md:79-88`).
- `log`: "de hook draait, blokkeert nooit, zegt niets in de chat en telt wat hij gemeld zou hebben"; `lighthouse level` toont de telling (`docs/levels.md:10-11`). Dit is het mechanisme om eerst te meten en dan aan te zetten.
- `light` zet o.a. `commit-test-gate`, `secret-scan`, `vuln-scan`, lint/format/complexiteit, `review-spec`/`review-plan` uit; `md-link-check`, `code-language-check`, `memory-gate` op `log` (`pack/core/levels.toml:48-64`, `docs/levels.md:20-42`). Motivatie in tabel, bijv. "Lint and format come after the way of working" (`docs/levels.md:32`), "At first the PR and its CI carry the quality" (`docs/levels.md:27`).
- Kern-gates altijd `on` op elk niveau: `main-commit-gate`, `worktree-check`, `memory-gate` (behalve log op light), `pr-create-gate`, `bash-write-check` en de keten-skills (`pack/core/levels.toml:17-32`). Imports-gates staan op elk niveau aan (`docs/levels.md:33`).
- Basiscomponenten nooit schakelbaar: `run.sh`, `blocking`, `usage-gate`, `permission-check`, `workflow-push-gate`, `level-check`, `telemetry-collect-check`, `no-verify-check` (`pack/core/levels.toml:6-15`).
- Overrides: `[components]` in `lighthouse.toml` zet één component op `off`/`log`/`on`; een kern-gate uitzetten geeft een waarschuwing in `init`, bij sessiestart (`level-check`) en in het beheerde blok van `AGENTS.md` (`docs/install.md:112-120`, `docs/levels.md:73-76`).
- Wanneer opschalen: naar `standard` "once your first PRs hurt without tracking issues or reviews", eerst controleren dat `lighthouse level` weinig meldingen toont; naar `strict` voor reviews door tweede modelfamilie (`docs/install.md:107-111`).
- `lighthouse history` leest de transcripten en adviseert een niveau vóór `init` (`docs/install.md:96-102`).
- Afhankelijkheden tussen skills zijn expliciet: een skill die `on` staat mag alleen skills aanroepen die `on` staan; `init` weigert anders (`pack/core/levels.toml:39-46`, `docs/install.md:116-117`).
- Optionele lagen per repo slaan stil over zonder sleutel: richtingsdocumenten (`docs/richting.md:8-9`), board (`pack/core/skills/write-issue/claude/SKILL.md:427-431`), "Wat projectafhankelijk is, is optioneel: zonder sleutel slaat een stap over en meldt dat" (`docs/developer/areas/init.md:22`).
- Lighthouse zelf draait op `level = "strict"` (`lighthouse.toml:1`).

### Inferences
- De Pragmatic-thema's *fail fast*, *test your tests*, *DRY*, *broken windows* en *automate* zijn niet alleen benoemd maar als hook/test/CI-stap gebouwd; een rapport hoeft ze niet als gat te presenteren.
- "Stone soup" (klein beginnen en anderen laten aanhaken) is concreet het niveau-model met `log`-stand; "good-enough" zit in route-gate 4a (direct uitvoeren) en in uitgangspunt G.

### Gaps
- Geen expliciete verwijzing naar *The Pragmatic Programmer*, DORA of de Unix-filosofie gevonden in docs, specs of skills (gegrept op "DORA", "lead time", "change failure": alleen een DORA-vermelding in `reports/Kwaliteitstelemetrie coding agents.md:170-176`, over andere tools).
- Niet nagegaan hoe vaak `log`-tellingen in praktijk tot opschaling leidden; daar is geen telemetrie voor gevonden.

## Waar heeft lighthouse expliciete uitgangspunten, en hoe zijn ze geformuleerd en afgedwongen?

### Takeaway
Er zijn drie lagen: (1) harde regels in `AGENTS.md`/`CLAUDE.md` en hooks, (2) acht *uitgangspunten* (tenets) A–H in "X boven Y"-vorm met bewijslinks en vaste voorrang, en (3) een strategie (Rumelt) plus area-documenten met "Bewust niet"-ID's. Een harde regel wint altijd van een uitgangspunt. De vorm van de richtingsdocumenten wordt gecontroleerd door `lighthouse direction check`; de inhoud wordt alleen door skills (write-issue, map-planned) gelezen als toets, niet afgedwongen.

### Cited Findings

**Uitgangspunten (`docs/developer/uitgangspunten.md`)** — volgorde = voorrang; letters liggen vast; een harde regel (`AGENTS.md`, hook, gate) wint altijd (`:7-9`):
- A. "De mens bepaalt intent en taste, de keten doet de rest op bewijs, boven de mens als ritueel goedkeurder" — "Vertrouwen geldt per soort wijziging en is intrekbaar" (`:16-22`).
- B. "Het doel van een praktijk boven zijn menselijke vorm" — "lighthouse is AI-native" (`:24-29`).
- C. "Luid 'kon niet controleren' boven stil groen" — "Ook in metingen: een eerlijk label boven een mooie metriek" (`:31-37`).
- D. "Een check boven een oordeel of een herinnering" — "Wat te controleren is, wordt een check, en een fout wordt er een" (`:39-45`).
- E. "Eén bron boven een kopie die kan afdrijven" (`:47-51`).
- H. "Elke handeling als CLI-commando boven een handeling die alleen de UI kent" (`:53-59`); staat bewust na E en boven F en G (`:12-14`).
- F. "Overzicht eerst, inzoomen waar nodig, boven alles tegelijk" — "aandacht is schaars" (`:61-65`).
- G. "Weinig onderdelen die bewezen iets toevoegen boven meer machinerie" — "geldt voor *wat* we bouwen, niet voor hoe grondig een gate controleert"; "elk onderdeel kost context, tokens en uitleg" (`:67-73`).

**Strategie (`docs/developer/strategie.md`)**, naar Rumelt:
- Diagnose: wat een engineer met agents begrenst is niet de code maar intent, taste, context, aandacht en telemetrie (`:8-19`).
- Leidend beleid: vertrouwen op gemeten, deterministisch bewijs zodat de keten doorloopt tot de merge; de mens houdt instructies, configuratie en promotie; het issue op de forge is de gedeelde staat; lighthouse levert het vermogen, elke repo past het toe (`:30-43`).
- Bewust niet S1–S9, o.a. S1 geen productmonitoring ("lighthouse meet zijn eigen leverproces"), S3 geen tweede database, S5 geen eigen sandbox, S6 geen automatische promotie van model/skill/config (`:45-72`).
- Roadmap = milestones in hun rangorde op de forge; geen lijst in het document (`:74-78`).

**Areas (`docs/developer/areas/*.md`, 8 bestanden)** met crux, leidend beleid en N-ID's. Voorbeelden: core-crux "Een gate moet onbemand te vertrouwen zijn: nooit stil groen, nooit te omzeilen" (`docs/developer/areas/core.md:3-9`); meta-beleid "Een regel in de instructies blijft alleen met een toetssteen: een hook die hem draagt, een feit dat het model niet kan afleiden, of een recente fout" (`docs/developer/areas/meta.md:19-22`); meta N1 "Richting of status in altijd-geladen context (`AGENTS.md`, `CLAUDE.md`)" (`docs/developer/areas/meta.md:29`); server "Wat niet meetbaar is, ziet er niet uit als 0%" (`docs/developer/areas/server.md:17`).

**Harde regels**: `AGENTS.md:10-38` (taal, worktrees, atomaire Conventional Commits, links, dogfood, releases, geen harness-memory, niets upstream uit eigen beweging) en het beheerde blok `AGENTS.md:47-71` (niets op `main`, elke wijziging via PR met squash-merge, nooit `--no-verify`, merge i.p.v. rebase na push, "Finish what you are already authorised to do; an offer to do it is not done" `:56`). `CLAUDE.md:7-51` beschrijft alleen de hooks.

**Afdwinging**:
- Vorm: `lighthouse direction check` toetst koppen, unieke ID's, de "X over Y"-vorm met bewijslinks, pijlen naar area-labels en relatieve links; "never whether the content is wise"; exit 0/1/2 (`docs/richting.md:87-103`).
- Gebruik: `write-issue` stap 3f toetst een issue tegen de uitgangspunten, het beleid en de no's van zijn area en de strategie en noemt het dragende ID; een milestone-pitch noemt de crux (`docs/richting.md:76-78`, `pack/core/skills/write-issue/claude/SKILL.md:397-402`); `map-planned` leest de area-bestanden (`docs/richting.md:82-83`).
- Elke harde regel hoort een hook als tegenhanger te hebben ("Hook and skill/rule are one rule at two moments"; "Deliver no hook without a counterpart") en `binding: hard` zonder geregistreerde hook is een fout in check 8 van `lighthouse check-instructions` (`pack/core/skills/place-instruction/SKILL.md:120-139,244-247`).
- Buiten Claude Code (Codex, OpenCode) draaien de hooks niet; daar zijn de regels in `AGENTS.md` de enige drager (`AGENTS.md:40-45`).
- Architectuurdocs dragen per area *Invariants* (met test), *Rejected approaches* (met verwijzing naar N-ID) en *Known pitfalls* (`docs/architecture/core.md:202-232`, `docs/architecture/packs.md:92-118`, `docs/architecture/meta.md:99-125`).

**Eerdere analyse "Impatient Programming" (`docs/developer/planning/specs/2026-11-22-issue-372-richting-verslag.md`, §8 en §10)** — al getrokken conclusies, niet herhalen:
- Bronnen: alle 34 openbare pagina's van impatientprogramming.org en de vijf tools (covenant, flinch, qualm, exhale, praxis) (`:191-195`).
- Overgenomen inzichten: XP-waarden plus luiheid/ongeduld/hoogmoed; het Contract bij de code; regel 7 aandachtsbudget, regel 9 abonnementslimieten, 26-29 alleen tests met unieke vangst, groen merget zichzelf, een bug betekent dat het Contract iets miste; guardrails zijn "Deterministic" of "Subjective"; "A Contract nobody checks drifts from the code within a week"; zelf mergen "only works when green means something" (`:197-212`).
- Cases: goedkeuringen veranderden "almost never" de uitkomst (Calabrese); verworpen aanpakken bijhouden (Salkini); "Include the derivation behind each decision" (Born at ZAR); een tikfout "had exited as a pass" (exhale) (`:214-232`).
- Tools: premisse zonder check telt als "(not machine-checkable)", "Nothing is silently fine"; qualm-bijectie verplichting↔test, exit 2 "couldn't decide"; praxis: "If you can write the check, write the check", "a gate that could not look is not a gate" (`:234-248`).
- Les §8: "Een richtingsdocument zonder check drijft af. Structuur controleert een test; een oordeel … hoort bij een model of een mens. Een premisse zonder check wordt geteld, niet stil goedgekeurd." (`:250-252`).
- Les §7 (bestanden voor agents): richting hoort niet in altijd-geladen context (ETH-onderzoek, Böckeler, BMAD, Claude Code-docs < 200 regels) (`:159-189`).
- §9: zes patronen uit 61 specs (de latere uitgangspunten C, E, G, D, A, F) en drie spanningen, o.a. "Lighthouse merget nooit" in oude No-Gos versus #294 (`:256-285`).
- §10: zeven lessen: richting zonder status; elk document heeft lezer en schrijver; kort, gerangschikt, citeerbaar (≤ 7 tenets); lezen bij een beslissing, niet altijd; toets als poort met menselijk oordeel; structuur wordt een check; "Bewust niet" als toets (`:287-300`).

### Inferences
- De uitgangspunten zijn uit eerdere beslissingen *afgeleid* (elk met ≥ 2 bewijslinks), niet vooraf gesteld; ze overlappen sterk met Pragmatic-thema's (C ≈ crash early, D ≈ automate, E ≈ DRY, G ≈ YAGNI/eenvoud, F ≈ informatiehiërarchie).
- Uitgangspunten worden alleen in vorm gecontroleerd; of een beslissing een uitgangspunt volgt, beoordeelt een skill of mens.

### Gaps
- Geen meting gevonden van hoe vaak `write-issue` stap 3f een uitgangspunt of N-ID daadwerkelijk citeert of een issue tegenhoudt.
- Acht uitgangspunten, terwijl het eigen richting-verslag "hoogstens zeven tenets" als les noemt (`docs/developer/planning/specs/2026-11-22-issue-372-richting-verslag.md:293-294`); de volgorde in het bestand is A, B, C, D, E, H, F, G (H later toegevoegd, letters liggen vast, `docs/developer/uitgangspunten.md:9-14`). Niet nagegaan of dat verschil ooit besproken is.

## Welke tekenen van groeiende complexiteit of overlap zijn er in het pack?

### Takeaway
Het pack is aanzienlijk: 23 skills (19 core), 14 core-hooks plus 11 taalpack-hooks, ~6000 regels geïnstalleerde skilltekst, 102 Go-packages onder `internal/`, 108 specs en 226 plannen in ruim twee maanden. Lighthouse meet zijn eigen instructieomvang (woordplafond 3000, beschrijvingsoppervlak, overlapcheck) en heeft eerder bewust onderdelen geschrapt en instructies ingekort. Er is kleine documentatie-drift zichtbaar.

### Cited Findings

**Omvang (gemeten 2026-12-11)**
- Skills: 19 in `pack/core/skills`, plus `go-standard`, `python-standard`, `shell-standard` en `refresh-expo-lockfiles` = 23; in deze repo geïnstalleerd 20 in `.claude/skills` (`ls .claude/skills`).
- Geïnstalleerde skilltekst: 5994 regels `SKILL.md` samen (`wc -l .claude/skills/*/SKILL.md`). Grootste: `close-issue` 946, `write-issue` 577, `review-spec` 546, `review-plan` 542, `write-pr` 431, `start-issue` 371, `write-handoff` 361. Kleinste: `forge` 59, `migrate-memory` 64.
- `review-spec` en `review-plan` hebben elk 6 bestanden (reviewer- en verifier-prompt, twee JSON-schema's) van ~1260 regels in de bron (`find pack/core/skills/review-*`).
- Meerdere skills bestaan in twee varianten `claude/` en `agents/` (close-issue, start-issue, write-issue, fix-pr, upgrade, go-standard, python-standard, shell-standard); start-issue verschilt 370 vs 377 regels, go-standard 187 vs 197 (`wc -l pack/*/skills/*/*/SKILL.md`).
- Always-loaded skillbeschrijvingen: 9390 tekens samen (~2350 tokens à 4 tekens/token), 257–685 tekens per skill; langste `fix-pr` 685, `test-standard` 639, `write-pr` 628 (frontmatter `description:` van `.claude/skills/*/SKILL.md`). Maximum dat `agent-audit` meldt: `description_max_chars = 1024` (`docs/agent-audit.md:93`).
- Instructies: `AGENTS.md` 71 regels, `CLAUDE.md` 51 regels; samen 1193 woorden (`wc -w`). Beheerde blok `AGENTS.md:47-71` (25 regels); bron `pack/core/instructions/AGENTS.md` 12 regels, go/node/python elk 3 regels.
- Woordplafond `project.instructions_word_ceiling`, standaard 3000, check 10 van `lighthouse check-instructions`; `init` meldt het budget vóór het schrijven (`pack/core/skills/place-instruction/SKILL.md:246`, `internal/checkinstr/size.go:11-40`).
- Overige omvang: 102 packages in `internal/`, 82 niet-test-bestanden in `internal/cli/`, 108 specs en 226 plannen in `docs/developer/planning/`, 7330 regels in `docs/*.md` (waarvan `docs/tick.md` 1712 en `docs/workplace.md` 645), 516 commits sinds 2026-10-01 (= de hele historie).

**Bestaande zorg en tegenmaatregelen**
- Uitgangspunt G met als reden "elk onderdeel kost context, tokens en uitleg" (`docs/developer/uitgangspunten.md:67-73`).
- `spec-adversary` opgeheven (#143): "Een onderdeel dat niets toevoegt maakt de keten moeilijker uit te leggen", op basis van gemeten gebruik in sessielogs (`docs/developer/planning/specs/2026-10-31-issue-143-spec-adversary-opheffen.md:5-15`).
- Beoordelingstabel #390: elke regel van het core-blok kreeg `houden`/`inkorten`/`verplaatsen`/`schrappen` met reden en toetssteen; vóórmeting core-blok 365 woorden, `AGENTS.md` 868 + `CLAUDE.md` 339 = 1207 woorden (`docs/developer/planning/specs/2026-11-21-issue-390-beoordelingstabel.md:1-25`). Nu: core-bron 12 regels, totaal 1193 woorden.
- `lighthouse check-instructions` controles: rule zonder `paths:` (check 7), `binding: hard` zonder hook (check 8), woordplafond (check 10), spiegelbreuk (check 3), persoonlijke skill die projectskill overschaduwt (check 5) (`pack/core/skills/place-instruction/SKILL.md:240-248`); overlap tussen beschrijvingen vanaf 5 gedeelde triggerwoorden zonder afbakenende zin (`internal/checkinstr/overlap.go:11-12,95-117`).
- `lighthouse agent-audit` meet het always-loaded oppervlak per bron (skills, commands, agents, tekens, ~tokens) (`docs/agent-audit.md:76-78`, `internal/agentaudit/surface.go:5-19`).
- Elke beschrijving draagt een "NOTE — not for …"-afbakening (zie descriptions in `.claude/skills/*/SKILL.md`; eis "A negative boundary in the description" in `pack/core/skills/place-instruction/SKILL.md:257`).
- Rejected approach: "Direction or status in always-loaded context" (`docs/architecture/meta.md:123`).

**Zichtbare overlap/drift (feitelijk)**
- `CLAUDE.md` somt de hooks op maar noemt `code-language-check` niet, terwijl die in `pack/core/hooks/hooks.json` geregistreerd is en in `pack/core/hooks/blocking` staat (`grep code-language-check CLAUDE.md` geeft niets).
- `docs/levels.md:45-46` en `docs/install.md:115-116` noemen zeven basiscomponenten zonder `telemetry-collect-check`; `pack/core/levels.toml:6-15` heeft er acht, inclusief `telemetry-collect-check`.
- Dezelfde regel "Before a commit, run `lighthouse imports check` next to `[test_gate] command`." staat zowel in het go- als het node-blok (`AGENTS.md:64,70`).
- Drie niveaus van "standaard"-kennis voor tests: `test-standard` (taalneutraal), `<taal>-standard` en daarnaast `superpowers:test-driven-development`; de beschrijving van `test-standard` bakent dat af ("Use it alongside superpowers:test-driven-development"; "not for the tooling of one language") (`pack/core/skills/test-standard/SKILL.md:3`).
- Reviewlagen naast elkaar: `review-spec`, `review-plan` (Codex), lokale roborev in `write-pr`, `superpowers:requesting-code-review`, SDD-taakreviews; de telemetrie kent `task_review`, `final_review`, `pr_review` als onderdelen zonder bron (`docs/telemetry-ui.md:33-35`).
- Eerder benoemde spanningen tussen specs (zie §9 richting-verslag), bijv. UI alleen-lezen versus UI die milestonerang schrijft; die laatste is nu vastgelegd als uitzondering in server N3 (`docs/developer/areas/server.md:36`).

### Inferences
- Lighthouse heeft zelf meetinstrumenten tegen instructie-entropie (plafond, oppervlak, overlap); de omvang van *skilltekst* (niet always-loaded, wel geladen bij aanroep) heeft geen plafond of KPI gevonden.
- De twee drift-gevallen tussen `CLAUDE.md`/docs en `levels.toml`/`hooks.json` laten zien dat niet elke opsomming door een check gedekt wordt — in strijd met de eigen uitgangspunten D en E.

### Gaps
- Geen plafond of meting gevonden voor de lengte van één `SKILL.md` of voor het totaal aan skilltekst.
- Niet gemeten hoeveel tokens een typische ketenrun (start-issue → close-issue) aan skilltekst laadt.
- Geen meting gevonden van welke skills zelden of nooit worden aangeroepen (alleen `internal/kpi` voor `start-issue` en `fix-pr`, `docs/architecture/meta.md:95-96`).

## Wat biedt lighthouse voor planning/schatten en voor de kwaliteit van agentwerk?

### Takeaway
Planning draait op prioriteit en afhankelijkheid, niet op schatting: milestone-rang (`Priority: N`), prio-gewicht via de blokkadegraaf, P0/P1/P2-override, status-kanban en een Shape-Up-pitch met *Appetite (timebox)* per milestone. Er is geen schatting per issue, geen velocity en geen expliciete WIP-limiet per persoon; wel capaciteitsremmen op agentruns (`slots`, `max_software`, usage). Kwaliteit van agentwerk wordt per *traject* (issue) gemeten: Found/Adopted van reviews, kosten, Recovered binnen 7 dagen na merge, mensvragen en wachttijd; DORA-metrieken worden niet berekend.

### Cited Findings

**Planning, schatten, WIP**
- Milestonebeschrijving = Shape-Up-pitch met zeven koppen: Problem/Opportunity, *Appetite (timebox)* "Small (1-2 days) | Medium (3-4 days) | Large (5-6 days)", Solution, Risks/Rabbit holes, DoD, No-gos, Nog niet besloten (`pack/core/skills/write-issue/claude/SKILL.md:503-535`).
- Snijregel: "the plan of a milestone splits it into at least about five issues. Fewer, and the work is one issue, or it belongs in another milestone" (`pack/core/skills/write-issue/claude/SKILL.md:393-394`); "a milestone without DoD text in its description does not exist"; de beschrijving is ook *gatekeeper* voor nieuw werk (`:403-407`); sub-issues alleen waar een taak natuurlijk uiteenvalt (`:423-425`).
- AC versus DoD expliciet onderscheiden (`pack/core/skills/write-issue/claude/SKILL.md:451-459`).
- Rangorde: `Priority: N` in de milestonebeschrijving, te wijzigen in de UI (`docs/priorities.md:55-64`); prio-gewicht = factor van de milestone plus, per wachtend issue, diens factor × 2^(k-1) (`docs/priorities.md:108-117`, `internal/prioweight`); tick start in volgorde Priority-band (P0 vóór alles, P2 achter alles), dan prio-gewicht (`docs/tick.md:1258-1266`).
- Statusmodel: needs mind, to do, active, needs hands, done, met blokkade als vlag; "bergop/bergaf" onderscheidt denkfase (brainstorming, spec-review, writing-plans, plan-review) van uitvoering (`docs/priorities.md:92-102,133-136`).
- Milestone "in shaping" als hij geen issues heeft of `Status: shaping` draagt (`docs/priorities.md:162-166`).
- Capaciteitsrem voor agentruns: pauze, usage (`halt_pct_session`, `halt_pct_week`), geheugen, plekken (`slots`), `max_software` (`docs/tick.md:1280-1289`). `slots` hoort bij de host, niet de repo (`docs/levels.md:70-71`).
- Routering vooraf: `lighthouse triage` doet per issue één read-only `claude -p`-oordeel en zet geschikte issues op `Controller` (`docs/triage.md:1-6`); `route-issue` kiest per issue één route (`pack/core/skills/route-issue/SKILL.md:75-91`).
- `lighthouse report`: per dag/week/maand gemergde PR's, gesloten issues (alleen `completed`), open PR's met status, nieuw op de roadmap (`docs/report.md:80-100`).
- Strategie: "De roadmap zijn de milestones in hun rangorde op de forge"; meta N2 "Een roadmapdocument" is bewust niet (`docs/developer/strategie.md:74-78`, `docs/developer/areas/meta.md:32`).
- Grep op "estimat", "schatting", "WIP", "work in progress", "slicing" in `pack/` en `docs/*.md`: geen treffer voor schatting per issue of WIP-limiet; treffers alleen in telemetriespecs over kostenschatting (`internal/telemetry/prices.go`, `docs/developer/planning/specs/2026-11-24-issue-375-inzet-kosten-tokens-design.md`).

**Kwaliteit van agentwerk (proces)**
- Bewijs per acceptatiecriterium in de PR (`write-pr`, Evidence-tabel; rijen via allowlist van `internal/evidence`) en `pr-create-gate` (`docs/architecture/core.md:191-195`).
- Na de merge: `close-issue` ingang C controleert het bewijs en heropent het issue als het niet houdt (`pack/core/skills/close-issue/claude/SKILL.md:3,76-77`).
- Adversariële reviews door andere modelfamilie op spec en plan, standaard aan op `strict` (`docs/levels.md:41,53-57`).
- Lokale roborev-review vóór `gh pr create`, met grootte-regel (`docs/architecture/core.md:129`).
- Tick merget alleen deterministisch: groene eigen PR, `MERGEABLE`, checks groen, roborev verwerkt, rem open; fix-pr-plafond 3 runs per PR (`docs/tick.md:430,437`).

**Kwaliteit van agentwerk (meting, `docs/telemetry-ui.md`, `reports/Kwaliteitstelemetrie coding agents.md`)**
- Eenheid is het *traject*: één issue van spec en plan tot zeven dagen na de merge (`reports/Kwaliteitstelemetrie coding agents.md:3`).
- Componentvergelijking voor `plan_review`, `spec_review`, `lane` (sdd vs native), `model`, `harness`, met *Found*, *Adopted*, *Cost* (mediaan), *Recovered*, *Recovery items*, *Questions*, *Active*, *Human wait* (`docs/telemetry-ui.md:13-24`).
- Elk blok draagt een label *Observed, not caused* of *Assigned by lighthouse* (explore/exploit); onder n = 5 kleurt een cel grijs (`docs/telemetry-ui.md:26-35`, `reports/Kwaliteitstelemetrie coding agents.md:23`).
- *Coverage* toont elk meetgat als aantal met reden; een week vóór de eerste meting is *not measured*, niet 0 (`docs/telemetry-ui.md:36-60`).
- Recovered = aandeel gesloten trajecten met een `fix:`-commit op dezelfde bestanden, een revert of een `bug`-issue dat de PR noemt binnen 7 dagen; "Recovered is in lighthouse een heuristiek", nooit gevalideerd tegen handmatig gelabelde PR's, alleen op GitHub, `measure-recovery` draait niet vanzelf (`reports/Kwaliteitstelemetrie coding agents.md:3,9-17`).
- Kosten = tokens × `prices.toml`; model zonder prijs → NULL, nooit een gok (`reports/Kwaliteitstelemetrie coding agents.md:9`).
- Gaten: `harness` heeft één gemeten waarde; reviewkosten (Codex) niet gemeten; `task_review`, `final_review`, `pr_review`, `test_gate` zonder bron; geen OTel-code; live database bij #584: 366 trajecten, 142 met plan (`reports/Kwaliteitstelemetrie coding agents.md:19-23`).
- DORA: het rapport noemt DORA alleen bij externe tools (DX, Apache DevLake) en neemt "definities" over, geen opslag; methodelessen: valideer fix-koppeling met kappa, normaliseer naar churn, groepeer per repository (`reports/Kwaliteitstelemetrie coding agents.md:170-176`). Strategie S1: lighthouse meet zijn eigen leverproces, geen productmonitoring (`docs/developer/strategie.md:47-50`).
- `internal/kpi` meet het gedrag van `start-issue` en `fix-pr` uit transcripten (`docs/architecture/meta.md:95-96`).
- Complexiteit als kwaliteitssignaal per functie (Go: gocyclo/gocognit; Node: eslint/sonarjs) met baseline die alleen omlaag mag (`docs/complexity.md:17-27,100-107`).

### Inferences
- Van de vier DORA-kernmetrieken zijn de bouwstenen deels aanwezig (merge-tijdstippen in `report`, Recovered als benadering van change failure rate, trajecttijdlijn met Active/Human wait als benadering van lead time), maar geen enkele wordt als zodanig berekend of getoond.
- Schatting is vervangen door *appetite* (vooraf gekozen tijdsbudget per milestone) en door routering naar het passende gewicht (gate 4 a/b/c); dat sluit aan bij Shape Up, niet bij klassieke schatting.

### Gaps
- Niet gevonden of *Appetite* ooit gecontroleerd wordt (bijv. werkelijke doorlooptijd van een milestone tegen het gekozen appetite); geen check of telemetrie daarop.
- Geen WIP-limiet voor menselijk werk (issues `In progress` per persoon) gevonden; alleen agentcapaciteit via `slots`/`max_software`.
- Geen deployment-frequency- of MTTR-achtige meting gevonden; lighthouse heeft geen deploy-begrip (alleen releases van zichzelf via workflow, `docs/releasing.md`).

### Mening (apart gelabeld, geen feit)
- De sterkste aansluiting met *The Pragmatic Programmer* ligt bij "crash early", "test your tests" en "broken windows"; daar heeft lighthouse meer dan het boek vraagt (canary-bijectie, mutatiecheck, niet-stijgende teller). Een nieuw rapport kan die beter als *bevestiging* dan als *les* brengen.
- De duidelijkste echte gaten voor een vervolgrapport lijken: (1) een feedbacklus op schatting/appetite (geen meting of een milestone binnen zijn appetite bleef), (2) DORA-achtige uitkomstmetrieken die nu alleen als bouwstenen bestaan, en (3) een plafond of KPI op skilltekst en ketenomvang, nu alleen op always-loaded instructies.
- De twee gevonden drift-gevallen (`code-language-check` ontbreekt in `CLAUDE.md`; `telemetry-collect-check` ontbreekt in de basislijst van `docs/levels.md` en `docs/install.md`) zijn klein, maar illustreren dat handgeschreven opsommingen van pack-onderdelen buiten de checks vallen.
