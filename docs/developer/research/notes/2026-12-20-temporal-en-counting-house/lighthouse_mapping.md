# Lighthouse naast de Counting House en een durable-execution-engine

Codebasestudie van `main` op a7d642b0c. Elke bewering noemt een pad ten opzichte van de repo-root
(regelnummers waar ze vaststaan). "Yegge" verwijst naar de tekst van *The Counting House* (Steve
Yegge, 27-10-2026) die de coördinator aanleverde. Schaalcijfers komen uit een read-only SQL-query
op `lighthouse.db` van de controllerhost op 2026-12-20, over de tabellen die de migraties onder
`internal/store/migrations/` definiëren; dat is één host en geen repo-bestand, dus "meting
lighthouse.db" als bron.

## Mapping: Counting House-componenten tegen lighthouse

### Takeaway
Lighthouse heeft een sterke tegenhanger van de Orchestrator voor de twee gevaarlijkste schrijfacties:
de merge naar `main` en de push van `.github/workflows/`. Ook heeft het stateless, tokenloze
"clerks" aan de randen: triage, onderzoek, geplande runs en reviewers. Wat ontbreekt is het
meetkundige hart: een gouden set, een gekalibreerde judge, een kosten-confusiematrix en promotie per
intent op grond van scores. Policy bestaat als per-repo- en per-hostconfiguratie plus vaste regels in
Go, niet als tabel per intent.

### Cited Findings

| Counting House-component (Yegge) | Lighthouse | Oordeel | Bron |
|---|---|---|---|
| Policy-tabel per intent (model, autonomie, goedkeurders, tools per rij) | `[controller]` per repo (`profile`, `spec_review`, `plan_review`, `bij_rondegrens`, `triage`, `locations`), stands per component in `levels.toml`, `[dispatch]` per host (`slots`, `max_runtime`, `profiles`, `workflow_push.review`). Geen rij per intent. | Gedeeltelijk | `internal/repoconfig/repoconfig.go:175-196`, `internal/levels/levels.go:14-34`, `docs/levels.md`, `docs/tick.md:1755-1790` |
| Intent-taxonomie | De route van `route-issue`/triage: poorten 0, 1, 2, 3, 4a, 4b en 4c. De route stuurt het pad (spec, plan of direct) en bepaalt of het issue naar `Controller` (autonoom) gaat of interactief blijft. | Gedeeltelijk | `pack/core/skills/route-issue/SKILL.md:75-230`, `internal/routemark/routemark.go:24`, `docs/triage.md` |
| Model per intent | Alleen `lane: native` start met `--model sonnet`. Experimenten kiezen alleen `codex`/`opus` voor `plan_review`/`spec_review`. Verder geldt het standaardmodel van het profiel. | Gedeeltelijk | `internal/workplace/carrier.go:117-119`, `internal/repoconfig/experiment.go:37-42` |
| Tools per rij | Per run-soort: geplande runs `--tools` van de job zonder MCP, onderzoek alleen Bash/Read/Grep/Glob met een `--disallowedTools`-weigerlijst voor commit en push, triage alleen Read/Grep/Glob. Issue-runs: `--permission-mode auto` met de volle toolset. | Gedeeltelijk | `internal/workplace/carrier.go:90-108`, `docs/tick.md:687-695`, `docs/triage.md`, dispatcher-invariant `TestTickScheduledSpawnHasToolsAndNoMCP` (`docs/architecture/dispatcher.md:225`) |
| Autonomieniveaus off/shadow/assist/contain/transact | Stand `off`/`log`/`on` per hook; niveau `light`/`standard`/`strict` per repo; pusher-review `shadow`/`enforce`; PAUSE-vlag en rem; Controller tegenover `needs_session`. Geen niveau per intent en geen promotie op score. | Gedeeltelijk (andere as) | `internal/levels/levels.go:17-21`, `docs/levels.md:1-20`, `docs/tick.md:216-222`, `docs/tick.md:1590-1625` |
| Gouden set (human-scored, held-out) | Geen. Er zijn wel vaste testsets voor deterministische regels: canary-cases per blokkerende hookregel en fixture-cases voor decide. | Geen (voor modelgedrag) | `internal/canary` (pakketomschrijving in `docs/architecture/core.md`), `internal/dispatch/testdata/decide/` |
| LLM-judge | Er zijn veel LLM-beoordelaars: roborev, de Codex-review van spec en plan, het triage-oordeel, het onderzoek van een Teruggegeven, de pusher-reviewers en de intent-reviewer. Geen enkele is gekalibreerd tegen menselijke overeenstemming. | Gedeeltelijk | `internal/review`, `internal/roborev`, `internal/triage`, `docs/tick.md:653-700`, `docs/tick.md:216-262` |
| Blinde dubbele scoring plus adjudicatie | `lighthouse review-pair`: een shadow-reviewer van dezelfde modelfamilie draait naast Codex op dezelfde SHA. De hoofdthread beslist blind op een A/B-tabel, en pas `merge` deblindeert. De adjudicator is een model, geen mens. | Gedeeltelijk | `internal/cli/reviewpair.go:12-45` |
| Confusiematrix met gekoste fouten | Geen. Het dichtst erbij: severiteiten BLOCKER/MAJOR met een Wilson-interval in `compare.Tally`, en herstelitems `fix`/`revert`/`bug_issue` per PR. Geen kosten per fouttype. | Geen | `internal/review/compare/tally.go:12-26`, `internal/review/compare/tally.go:108-109`, `internal/store/migrations/0011_recovery.sql` |
| Stateless one-shot clerks zonder credentials | Geplande runs: verse sessie, nooit hervat, token-variabelen `unset`. Triage: `claude -p` op een wegwerpexport. Onderzoek: read-only. Issue-runs zijn dat níet: ze erven `GH_TOKEN` en worden hervat. | Gedeeltelijk | `docs/workplace.md:98-116`, `docs/workplace.md:560-562`, `docs/tick.md:826-834`, `internal/workplace/carrier.go:113-116` |
| Clerks schrijven nooit naar het system of record | Merge naar `main` en workflow-push alleen door tick of pusher. Issue-runs pushen wel branches, openen PR's, posten comments en zetten de bordstatus. Geplande runs schrijven niets; tick commit, pusht en opent de PR. | Gedeeltelijk | `docs/architecture/dispatcher.md:74-79`, `docs/tick.md:172-200`, `docs/tick.md:837-850` |
| Write intent (ticket met gewenste uitkomst) | `🤖 Handoff` met `next:` (en `after:` voor `push-workflows`), `🤖 Vraag` en `post-failed.json`. Een run vraagt zo om de volgende stap in plaats van die zelf te starten. | Equivalent (voor ketenstappen) | `internal/protocol/handoff.go:14-23`, `internal/protocol/header.go:23-39`, `docs/tick.md:497-530` |
| Orchestrator: intake met schema | `dispatch.Judge`: allowlist van slash-commando's, argumentpatronen en een check of de skill geïnstalleerd is. Verdicts `Rejected`/`SkillMissing` leiden tot een Teruggegeven of Vraag. | Equivalent | `internal/dispatch/judge.go:18-120` |
| Eligibility-hercheck tegen het live systeem | Merge alleen op de gemeten head-SHA (een verschoven of vreemde head wordt geweigerd). Vloer van de pusher: fast-forward van `origin/<branch>`, roborev-record dat precies de SHA dekt, eigen bare kloon. Triage leest het issue opnieuw vóór de eerste schrijfactie. | Equivalent | `internal/dispatch/apply.go:375-406`, `docs/tick.md:201-215`, dispatcher-invarianten `docs/architecture/dispatcher.md:128-135`, `:206`, `:235` |
| Idempotentiesleutels | `trigger_key` per claim (`handoff:<comment-id>`, `answer:<id>`, `fixpr:<pr>:<sha>`, `merge:<pr>:<head>`, `scheduled:<naam>:<slot>`, `permission:<run-id>`, `investigate:<id>`), uniek open-run-index, `UNIQUE(source, source_id)` op telemetrie en scores. | Equivalent | `internal/runs/runs.go:84-168`, `internal/store/migrations/0002_runs.sql`, `internal/store/migrations/0020_runs_investigate.sql`, `docs/tick.md:636-645`, `docs/scores.md` |
| Approval-subsysteem met vastlegging | Vraag `need: do`/`decide` met `restart`-triggersleutel. Antwoorden tellen alleen van vertrouwde auteurs (`answer_permissions`). Pusher-permit `push` heft de review op maar nooit een rode vloer. | Gedeeltelijk (geen bedragdrempels) | `docs/tick.md:620-650`, `docs/tick.md:94-97`, dispatcher-invariant `TestPermitDoesNotLiftRedFloor` (`docs/architecture/dispatcher.md:214-215`) |
| Saga-workflowcatalogus op Temporal | De keten van skills (start-issue → review-spec → writing-plans → review-plan → subagent-driven-development → write-pr → close-issue) plus de beslisregels in `decide` (19 afloopregels). Geen engine; compensatie is beperkt. | Gedeeltelijk (zelfgebouwd) | `internal/dispatch/judge.go:39-48`, `docs/tick.md:437-476` |
| Read-back na elke write | `close-issue` ingang C: na de merge de Evidence-tabel opnieuw draaien op een verse default branch, en bij rood heropenen. De pusher noteert de gepushte SHA en herkent "Al gepusht". | Gedeeltelijk | `pack/core/skills/close-issue/claude/SKILL.md:389-487`, `docs/tick.md:210-215` |
| Compenserende acties | Geplande run: bij falen PR sluiten en branch verwijderen. Close-issue C: heropenen. Geen automatische revert van een merge. | Gedeeltelijk | `docs/tick.md:837-850`, `pack/core/skills/close-issue/claude/SKILL.md:479-487` |
| Exception queue met reason codes | `🤖 Teruggegeven` met redensleutel (`reason_*`), label en To do. Daarvóór een onderzoeksrun. Vraag-redenen sturen naar "mens doet iets". `brakefaults` meldt een rem die te lang dicht staat (de "IT"-rij). | Equivalent | `docs/tick.md:455-476`, `docs/tick.md:620-650`, `docs/tick.md:653-700`, `internal/brakefaults` (`docs/architecture/dispatcher.md:31`) |
| Mensen als backstop bij off of budget | Usage-rem, PAUSE en geheugenrem houden starts tegen. Een issue zonder vervolg gaat na drie evaluaties terug naar To do. | Equivalent | `docs/tick.md:1610-1625`, `docs/architecture/dispatcher.md:190-191` |
| PII-gateway, read-only MCP-gateway | Niet van toepassing of afwezig. Triage leest een wegwerpexport; geplande runs draaien zonder MCP. | Geen / n.v.t. | `docs/architecture/dispatcher.md:232-233`, `docs/tick.md:821-826` |
| Model welfare | Zie de laatste vraag: `Next:`-conventie, usage-gate als nette werkdaggrens, handoffs in plaats van kills, recht op een Vraag. | Gedeeltelijk | `docs/levels.md` (*The Next convention*), `docs/architecture/usage.md` |

### Inferences
- De Orchestrator-gedachte (het model stelt voor, mechaniek voert uit na hercheck) is in lighthouse
  uitgevoerd op precies de punten waar de schade het grootst is: `main` en workflows. Voor de
  tussenstappen (branch, PR, comments, bordstatus) houdt de agent zelf de pen vast.
- Het grootste verschil zit niet in de orchestratie maar in de meetlus. Lighthouse meet veel
  (recovery, reviewvergelijking, scores), maar geen meting stuurt automatisch iets. `docs/scores.md`
  zegt dat zelfs expliciet: "Een score laat niets falen".

### Gaps
- Of `--disallowedTools` in een echte run wordt afgedwongen, is volgens de repo zelf nog niet
  geverifieerd (`docs/tick.md:691-693`).

## Policy en autonomie: stands, niveaus, remmen en config tegen de policy-tabel en de autonomieniveaus

### Takeaway
Lighthouse heeft drie policy-assen: per component (stand), per repo (niveau en `[controller]`) en per
host (`[dispatch]`, rem). Geen daarvan is "per intent". Intent zit impliciet in de route-poorten en in
de vaste beslisregels van `decide`. Autonomie wordt met de hand gezet (niveau, `review = "shadow"`),
niet verdiend met scores.

### Cited Findings
- Een stand is `off`, `log` of `on` per component. `UnmarshalText` weigert al het andere
  (`internal/levels/levels.go:14-31`). `log` betekent: "de hook draait, blokkeert nooit, zegt niets in
  de chat en telt wat hij gemeld zou hebben" (`docs/levels.md:9-14`). Dat komt functioneel overeen met
  het *shadow*-niveau van Yegge, maar dan voor deterministische gates, niet voor modellen.
- Niveaus `light`/`standard`/`strict` zetten de stand van elk component. De tabel staat in
  `docs/levels.md` (*What each level skips and why*). De core gates `main-commit-gate`,
  `worktree-check` en `pr-create-gate` mag geen niveau uitzetten (`internal/levels/levels.go:33-34`).
  `worktree-check` waarschuwt alleen op `light` (`internal/levels/levels.go:36-44`).
- Per repo kent `[controller]` alleen `profile`, `spec_review`, `plan_review`, `bij_rondegrens`,
  `triage` en `locations` (`internal/repoconfig/repoconfig.go:175-196`). Een locatielabel kiest een
  rechtenprofiel en daarmee een node (`docs/tick.md:1915-1935`).
- De pusher-review heeft `review = "shadow"` (standaard) of `"enforce"`. In shadow draaien de
  reviewers en staat hun oordeel in de Vraag, maar ze beslissen niet: "ook bij unaniem `approve` komt
  de Vraag" (`docs/tick.md:216-222`, `docs/tick.md:1824`). Dit is het zuiverste shadow→transact-niveau
  in de codebase, en de overgang is handwerk in `host.toml`.
- De route-poorten werken als intent-indeling. Poort 4c wordt interactief (`needs_session`, nooit
  een controller-run). 4a, 4b en 2 gaan naar `Controller`, 0 en 1 houden hun status
  (`docs/triage.md`, `pack/core/skills/route-issue/SKILL.md:194-230`). Het triage-model "overrides
  never a fixed rule" (`docs/architecture/dispatcher.md:230-231`).
- Er is een vaste allowlist van commando's die een run mag starten
  (`internal/dispatch/judge.go:39-48`). Dat is een policy op het niveau van een workflowstap, niet
  van een intent.
- De rem is één gedeelde rem per host in vaste volgorde: Pauze, Usage, Geheugen, Plekken, Software
  (`docs/tick.md:1610-1625`). Een rem die niet te meten is, blijft dicht
  (`docs/architecture/dispatcher.md:155-156`).
- Experimenten kunnen per repo een aandeel (≤ 0,20) van de trajecten een variant geven voor
  `plan_review`/`spec_review` (`internal/repoconfig/experiment.go:13-42`). De toekenning is een
  deterministische hash van repo+issue (`internal/experiment/experiment.go:61-75`).

### Inferences
- Afbeelding op Yegge's niveaus: *off* ≈ stand `off`, een dichte rem of PAUSE. *Shadow* ≈ stand `log`,
  pusher `review = "shadow"` en de shadow-reviewer van `review-pair`. *Assist* ≈ interactieve sessies
  en poort 4c (`needs_session`). *Contain* ≈ een controller-run die tot een groene PR werkt. *Transact*
  ≈ regel 7: tick merget een eigen groene PR naar `main` zonder mens (`docs/tick.md:460`), plus de
  pusher in `enforce`.
- Wat ontbreekt om er een policy-tabel van te maken: één rij per route of issuesoort met model,
  autonomieniveau, reviewers en tools, gevuld vanuit metingen. De onderdelen bestaan los: route,
  profiel, `spec_review`, experiment-component en lane.

### Gaps
- Geen issuetype-veld dat als intent dient. Of `area:`/`location:`-labels (`[labels] area_prefix`,
  `location_prefix`, `internal/repoconfig/repoconfig.go:218-226`) ooit policy zouden moeten dragen,
  staat nergens in de code.

## Evals: experiment, review/compare en recovery tegen gouden set, judge en confusiematrix

### Takeaway
Lighthouse meet uitkomsten achteraf (herstel na merge, wat een tweede reviewer toevoegt, tokenkosten),
met degelijke statistiek (Wilson-interval, minimale groepsgrootte). Het heeft geen held-out gouden set
met menselijke labels, geen judge die tegen menselijke overeenstemming is gekalibreerd en geen
kostenmodel per fouttype. Errors worden geteld, niet beprijsd. Het experimentmechanisme is in de
praktijk nog niet gebruikt.

### Cited Findings
- `internal/experiment` is pure code: Merge reduceert gedeclareerde experimenten tot hooguit één,
  `Hash` geeft een stabiele waarde in [0,1), en `Decide` geeft `standard` buiten het aandeel, vóór de
  start of na het bereiken van `sample` (`internal/experiment/experiment.go:1-75`). Een variant telt
  pas mee als hij een reviewrun had (`internal/experiment/count.go:10-13`).
- Meting lighthouse.db: alle 590 trajecten en alle 254 `review_runs` hebben `assignment =
  'standard'`. Er is nog geen variant of shadow toegekend. Het schema staat `shadow:?*` wel toe
  (`internal/store/migrations/0020_runs_investigate.sql`, `CHECK (assignment = 'standard' OR
  assignment GLOB 'shadow:?*' OR …)`).
- `review/compare` meet het aandeel aangenomen BLOCKER/MAJOR-bevindingen dat één reviewer alleen
  gevonden zou hebben, met Wilson 95%-intervallen (`internal/review/compare/tally.go:12-26`,
  `:108-109`). Een conclusie per klasse (route, plangrootte, gebied, repo) eist minstens 10
  trajecten per groep (`internal/review/compare/join.go:14-16`, `:147`). Dat is de enige plek waar
  lighthouse resultaten per intent-achtige klasse uitsplitst.
- `review-pair` doet blinde A/B-beoordeling van Codex tegen een shadow-reviewer, met één loting wie A
  is (`internal/cli/reviewpair.go:17-40`). Dat lijkt op Yegge's "two humans score each case blind
  … a third human adjudicates", maar de adjudicator is de sessie zelf (een model).
- Recovery meet per gemergde PR de herstelacties (`fix`, `revert`, `bug_issue`) binnen 7 dagen
  (`internal/telemetry/recovery.go:18-31`, `internal/store/migrations/0011_recovery.sql`). Meting
  lighthouse.db: 274 `recovered`, 93 `none`, 63 `open`; items: 1541 `fix`, 10 `bug_issue`.
- Score-records zijn getypeerd en idempotent op `(source, source_id)`, met beoordelaarssoort `CODE`,
  `HUMAN`, `LLM` of `AGENT` (`docs/scores.md`). "Een score laat niets falen: geen run, commit of PR
  leest er een om te blokkeren" (`docs/scores.md`). Meting lighthouse.db: tabel `scores` heeft 0 rijen.
- Kosten bestaan alleen als brandstof. `internal/telemetry/prices.go` met `prices.toml` (USD per
  miljoen tokens). `usage.cost_kind` is `estimate`/`quota`/`actual`
  (`internal/store/migrations/0010_telemetry.sql:54`). Meting: alle 2812 usage-rijen zijn
  `estimate`.
- Triage-oordelen worden gevalideerd tegen een JSON-schema en vaste regels
  (`internal/triage/schema.json`, `internal/triage/judgment.go`). Een timeout of contractbreuk telt als
  ongeldig, en het issue komt de volgende ronde terug (`docs/triage.md`). Dat is een intake-check op
  een judge-uitvoer, geen kalibratie.
- Gouden sets bestaan voor deterministische regels: `internal/canary` bewijst dat elke blokkerende
  regel een canary-case heeft (`docs/architecture/core.md`, pakketomschrijving), en decide-fixtures
  staan in `internal/dispatch/testdata/decide/` (`docs/architecture/dispatcher.md:141`).

### Inferences
- Lighthouse heeft de bouwstenen van Yegge's evalharnas, maar niet in die volgorde. Wat het mist is
  (1) een held-out set van issues of PR's met een menselijk oordeel per rubriekvraag, (2) een judge
  die eerst tegen die set slaagt, (3) per route een matrix "gekozen route tegen juiste route" en
  "fouttype tegen kosten". Een route-confusiematrix ligt voor de hand: triage kiest een poort, en
  recovery en Teruggegeven laten achteraf zien of die keuze klopte.
- Een cent-bedrag per fout is in een SDLC-context lastiger dan bij refunds. Een bruikbare proxy staat
  al in de data: fix-PR-rondes per PR (`recoveries.fixpr_rounds`), herstelcommits, reverts en
  heropeningen (`internal/store/migrations/0024_recovery_reopen.sql`), maal tokenkosten en
  menselijke minuten.

### Gaps
- Geen menselijke labels gevonden in de database (`annotator_kind = 'HUMAN'` heeft geen records, want
  `scores` is leeg). Of de UI of `serve` er ooit om vraagt, is niet onderzocht.
- Of de 274 "recovered" PR's echte fouten zijn of gewone vervolgcommits die binnen 7 dagen dezelfde
  bestanden raken, volgt niet uit de tabel. De classificatie in `internal/telemetry/recovery.go` is
  niet in detail gelezen.

## Orchestrator: pusher, deterministische merge, gates en schrijfrechten van agents

### Takeaway
Lighthouse scheidt schrijfrechten in drie lagen. De agent van een issue-run heeft een forge-token
(scope `repo`) en schrijft branches, PR's, comments, bordstatus en issue-sluitingen zelf. Alleen de
tick merget, op de gemeten SHA. Alleen de pusher krijgt het workflow-token, één `git push` lang, na een
vloer, een policy, linters en een review in een sandbox. Geplande runs, triage, onderzoek en
reviewers hebben geen token. Voor `main` en workflows is dat een Orchestrator. Voor de rest van GitHub
schrijft de agent direct naar het system of record, begrensd door hooks.

### Cited Findings
- "The tick also merges a finished PR itself, on the SHA it measured, and hands workflow changes to
  the workflow pusher, so no session ever holds merge rights or a token with `workflow` scope"
  (`docs/architecture/dispatcher.md:74-79`).
- Merge: `MergePR(ctx, a.PR, a.HeadSHA)`. Bij `ErrHeadMoved` volgt uitstel, bij `MergeRefused` een
  notitie op de run (`NoteMergeFailed`) en daarna fix-pr (`internal/dispatch/apply.go:375-406`,
  `docs/tick.md:161-171`). Invarianten: alleen de gemeten commit, geen workflow-wijziging na de push,
  en het merge-token gaat alleen naar de merge-client (`docs/architecture/dispatcher.md:128-134`).
- Pusher: "the run's worktree is untrusted input, so every check reads the pusher's own bare clone"
  (`docs/architecture/dispatcher.md:40`). Spec en plan komen uit de issue-keten van vertrouwde auteurs,
  nooit uit de worktree (`docs/architecture/dispatcher.md:98-102`, `:135-138`). Het workflow-token
  krijgt alleen het ene `git push`, als `http.extraHeader` in de omgeving en nooit in argv
  (`docs/tick.md:193-198`).
- `workflow-push-gate` blokkeert in een controller-run een `git push` die `.github/workflows/` raakt
  (`CLAUDE.md`, hooks-lijst; `internal/workflowguard`). `pr-create-gate` eist `Closes #N` met
  Evidence, `Refs #N — <reden>` of `No issue: <reden>` (`internal/prbody/form.go:6-10`).
- Issue-runs hebben een forge-token. "De run erft de omgeving en de umask van de tick, met `HOME`,
  `PATH` en `GH_TOKEN` … wie `GH_TOKEN` heeft, heeft ze ook in `claude`" (`docs/workplace.md:560-562`).
  Het tick-token heeft de scopes `repo` (en *Contents: write* voor de merge) (`docs/tick.md:14-27`).
  De carrier draagt zelf nooit een token (`internal/workplace/carrier.go:40-42`), en alleen een
  geplande run zet de token-variabelen in `unset` (`docs/workplace.md:101-105`). Op de lokale werkplek
  is er geen isolatie van credentials: "wat die gebruiker kan lezen (de `hosts.yml` van `gh`,
  git-credentials, `/proc`) kan de agent ook lezen" (`docs/workplace.md:112-114`).
- Wat een agent direct naar GitHub schrijft: `git push` van zijn branch (de workflow-push-gate
  bestaat alleen omdat runs pushen, `docs/tick.md:172-180`), `lighthouse forge pr create` (skill
  `write-pr`), 🤖 Handoff/Vraag-comments (`lighthouse forge issue comment`, `lighthouse ask`,
  `docs/tick.md:497-505`), bordstatus (`internal/boardstart`) en het sluiten of heropenen van issues
  in `close-issue` (`pack/core/skills/close-issue/claude/SKILL.md:479-487`).
- Geplande runs zijn de Counting House-variant: "Sessie klaar, nog geen PR → de claude stoppen, de
  git-toestand vergelijken met die bij de start, dan de nacontrole; geslaagd: commit, push, PR"
  door de tick (`docs/tick.md:837-850`). Invariant: "lands only through a PR after an all-or-nothing
  postcheck" (`docs/architecture/dispatcher.md:226-227`).
- Evidence-tabellen: `internal/evidence` heeft een allowlist van commando's voor de Command-cel en een
  runner met uitvoerplafond en deadline (`docs/architecture/core.md`, pakketomschrijving). Close-issue
  ingang C draait de tabel opnieuw na de merge en heropent fail-closed bij rood
  (`pack/core/skills/close-issue/claude/SKILL.md:389-487`).
- Vertrouwensgrens op invoer: alleen comments van auteurs met een rol in `answer_permissions` tellen,
  en een 🚀 telt alleen van de token-login (`docs/tick.md:94-97`,
  `docs/architecture/dispatcher.md:145-146`).

### Inferences
- De pusher is een kleine, complete Counting House-Orchestrator voor één write-intent-type
  (`push-workflows`). Intake is `judgePush`, eligibility is de vloer op de live `origin`, idempotentie is
  "Al gepusht" plus de triggersleutel, approval is shadow/enforce-reviewers plus de mens met `push`,
  de exception queue is de Vraag met `step`, en de credential-scheiding is het token per commando. De
  merge door de tick is een tweede, kleinere Orchestrator.
- Het verschil met Yegge is principieel: daar schrijft het model nergens. Hier schrijft de agent de
  "werkvoorraad" (branches, PR's, comments) wel, en bewaakt de Orchestrator alleen de onomkeerbare
  overgang naar `main`. In SDLC-termen is de PR zelf al de write-intent, en de merge de transactie.

### Gaps
- Niet nagegaan of de `kenn-forge`-werkplek (de standaard op de controllerhost) de agent meer of
  minder credentials geeft dan de lokale werkplek. `docs/workplace.md:98-116` beschrijft alleen de
  carrier-velden.

## Durable execution: hoe de tick crashes, herstarts en hervattingen overleeft, en wat een engine zou geven

### Takeaway
De tick is een korte, stateless reconciliatielus (elke 3 minuten, één tegelijk) die bij elke run de
hele toestand opnieuw afleidt uit de forge (comments, bord, PR's) en uit SQLite (`runs`,
`tick_state`). Duurzaamheid komt van drie dingen: de forge-comments als log, de `runs`-tabel als claim
en pogingenteller, en zorgvuldig geordende side effects (claim vóór post, post vóór stop, een half
geschreven teruggave afmaken). Dat is level-triggered, niet event-sourced met replay zoals Temporal.
Een engine zou timers, retries, signalen, history en versiebeheer geven. De idempotentie van
GitHub-writes en de "is de sessie nog bezig"-metingen blijven ook met Temporal eigen werk.

### Cited Findings
- Eén tick tegelijk: `tick.lock` in `$XDG_RUNTIME_DIR` (`internal/cli/tick.go:186-199`). Een bezet
  slot geeft `previous tick still running` en exit 0 (`docs/tick.md:10-13`). Een systemd-timer met
  `OnUnitActiveSec=3min` (`deploy/systemd/lighthouse-tick.timer:11`) en `KillMode=process`, zodat runs
  de tick overleven (`docs/tick.md:1735-1745`). Invariant: `TestTickLockBusy`, `TestTickBesideServe`
  (`docs/architecture/dispatcher.md:144`).
- Gather → decide → apply: decide is puur en "leest alleen de snapshots, de runhistorie, de standen,
  de metingen, de markers en de klok" (`docs/tick.md:132-136`; `internal/dispatch/decide.go:258`,
  `internal/dispatch/gather.go:128`, `:522`).
- SQLite: WAL, `busy_timeout(5000)`, `foreign_keys(ON)`, `synchronous(NORMAL)`,
  `_txlock=immediate` (`internal/store/store.go:41-96`). Migraties zijn genummerd, atomair en weigeren
  een te nieuw schema (`internal/store/migrate.go:27-71`).
- Run-state: tabel `runs` met `trigger`, `trigger_key`, `attempt IN (1,2)`, `outcome` en een uniek
  index op een open run per issue of per schedule (`internal/store/migrations/0002_runs.sql`,
  `0008_runs_schedule.sql`, `0020_runs_investigate.sql`). Tabel `tick_state` met soorten
  `fingerprint`, `deferred`, `run` en `cleanup` (`0002_runs.sql`, `0003_cleanup.sql`). Tabel
  `action_failures` (`0002_runs.sql`).
- Claim: `runs.Take` in één `BEGIN IMMEDIATE`-transactie. Een trigger die al liep is op, behalve na
  `start_failed` (één extra poging). Een geplande sleutel is op na `done`/`failed` of twee pogingen
  (`internal/runs/runs.go:84-168`). Invarianten: `TestClaimTwoProcesses`,
  `TestSecondStartFailedSpendsTrigger` (`docs/architecture/dispatcher.md:123-124`).
- Volgorde van side effects als crashbestendigheid: "A start claims before it posts". "A launch that
  may have started an agent (a timeout) is never repeated". "The return is posted before the stop,
  and a failed stop keeps the row open without a second post". "The next tick finishes a half-written
  return instead of posting a second one" (`docs/architecture/dispatcher.md:147-150`, `:184-187`;
  `internal/dispatch/apply.go:264-286`).
- Retries: een forge-GET met 502/503/504 krijgt één nieuwe poging na 2 s, een write nooit
  (`docs/tick.md:125-131`, `docs/architecture/dispatcher.md:245-247`). Fix-pr heeft een plafond van 3
  runs per PR met sleutel `fixpr:<pr>:<sha>` (`docs/tick.md:467`). Herstel gaat alleen bij echt rood en
  hooguit twee rondes (`docs/architecture/dispatcher.md:220-221`). Een geplande run eindigt als
  `retry` → `failed` (`docs/tick.md:830-834`). Een mislukte post wordt elke tick opnieuw gepost via
  `post-failed.json`, met `max_runtime` als grens (`docs/tick.md:497-530`).
- Timers als tijdgrenzen in de precheck: `started_at + max_runtime`, `started_at + max_wait`,
  `max_wait` na de laatste activiteit of permissie-prompt, `reset_at` per usage-marker, het begin van
  het `night`-venster (`docs/tick.md:66-72`). Voor geplande runs ook het volgende cron-slot en
  `pr_at + 60 min` (`docs/tick.md:834-835`). De standaarden zijn `max_runtime = "8h"` en
  `max_wait = "1h"` (`docs/tick.md:1768-1769`). De idle-backstop geeft een issue zonder vervolg na drie
  volledige evaluaties terug (`docs/architecture/dispatcher.md:190-191`, `:298`).
- Wachten op CI: geen push of webhook. De gather leest per PR de checks, hooguit één keer per
  (repo, PR, head-sha) per tick, met ETag/304 (`docs/tick.md:87-124`). "The ACP lane or a push channel
  for a remote run" is afgewezen: "a failed push looks like silence"
  (`docs/architecture/dispatcher.md:274`).
- Wachten op mensen: een Vraag (`need: do`/`decide`). Het antwoord hervat de sessie onder sleutel
  `answer:<antwoord-id>`, of herbouwt zonder sessie de actie uit `restart` (`docs/tick.md:620-650`).
  `restart` is altijd een triggersleutel, nooit een commando
  (`docs/architecture/dispatcher.md:200-201`).
- Teruggeven: `🤖 Teruggegeven` met reden, eerst eenmalig een read-only onderzoeksrun
  (`investigate:<id>`, geen lus) (`docs/tick.md:653-700`).
- Usage-pauze: de usage-gate laat een sessie netjes afronden en een resume-marker achterlaten. De
  tick parkeert de run (`outcome = parked`) en hervat met `--resume <session>` na `reset_at`
  (`docs/architecture/usage.md`, *Parking*; `internal/workplace/carrier.go:113-116`;
  `docs/tick.md:457`, regel 5).
- Audit en history: `runs`-rijen blijven bestaan met `outcome`/`reason`/`cause`. `trajectory_events`
  (`question`/`answer`/`done`, `internal/store/migrations/0012_trajectory_events.sql`). De
  🤖-comments op het issue zijn de leesbare keten (`internal/protocol/header.go:23-39`). Transcripts
  zijn via agentsview gekoppeld (`docs/tick.md:1788-1797`).
- Versiebeheer: genummerde migraties; `CarrierVersion` 1/2 met "onbekende versie: weigeren"
  (`internal/workplace/carrier.go:14-20`, `docs/workplace.md:106-111`); de node-API heeft `version`
  1 (`docs/tick.md:1905-1906`); protocol-comments vertalen legacy-sleutels
  (`internal/protocol/header.go:52-60`); de tick meldt elk uur versiewissels en pakketachterstand
  (`docs/tick.md:1960-1990`).
- Omvang van de zelfgebouwde laag (niet-testregels): `internal/dispatch` 9302 (waarvan `decide.go`
  2998), `internal/runs` 1054, `internal/workplace` 6975, `internal/scheduled` 9144, `internal/pusher`
  4098, `internal/protocol` 1790 (meting met `wc -l` op de worktree).

**Lijst: zelfgebouwd mechanisme → Temporal-concept**

| Mechanisme in lighthouse | Locatie | Temporal-concept | Wat een engine echt overneemt |
|---|---|---|---|
| Keten van skills plus 19 afloopregels plus `next`-regels in `decide` | `internal/dispatch/decide.go`, `docs/tick.md:437-476`, `internal/dispatch/judge.go` | Workflow-definitie (code als workflow) | Het verloop als code met deterministische replay in plaats van een herafleiding per tick. De regels moeten nog steeds geschreven worden. |
| Apply-acties: start, merge, post, `SetStatus`, stop, opruimen | `internal/dispatch/apply.go:161-1216` | Activities | Retry, timeouts en heartbeats per activiteit. Idempotentie van de GitHub-write blijft eigen werk, want activities zijn at-least-once. |
| `runs`-rij als claim, uniek open-run-index, `trigger_key` | `internal/runs/runs.go:84-168`, `0002_runs.sql` | Workflow-ID plus ID-reuse/conflict-policy | Dedup van starts per workflow-ID. De sleutelvorm (`handoff:<comment-id>`) blijft eigen ontwerp. |
| `attempt` 1/2, fix-pr-plafond 3, Herstel ≤ 2, GET-5xx 1× na 2 s, geen retry op writes | `internal/runs/runs.go:143-168`, `docs/tick.md:125-131`, `:463` | Retry policy (maximum attempts, backoff, non-retryable errors) | Ja, declaratief. |
| `max_runtime`, `max_wait` (stilte), `pr_at + 60 min`, `night`, `reset_at`, idle na 3 evaluaties | `docs/tick.md:66-72`, `:834-835`, `docs/architecture/dispatcher.md:190-191` | Timers, workflow/activity timeouts; `max_wait`-stilte ≈ heartbeat timeout | Ja. Het meten van "stilte" uit transcripts blijft eigen werk. |
| Cron-planner en `schedule_slots`, één run voor het laatste gemiste slot | `internal/scheduled`, `internal/cron`, `0008_runs_schedule.sql`, `docs/tick.md:806-829` | Schedules (met catch-up/overlap-policy) | Ja. |
| Vraag/antwoord (`answer:<id>`, `restart`), 🤖 Afgehandeld, labels, bordstatus, 🚀 | `docs/tick.md:620-650`, `docs/architecture/dispatcher.md:116` | Signals of Updates; wachten = workflow die op een signaal blokkeert | Gedeeltelijk: het lezen van GitHub-comments als bron van signalen (polling met vertrouwensfilter) blijft nodig. |
| Polling van PR-checks per gather | `docs/tick.md:87-124` | Activity met polling, of async completion via webhook | Weinig: de polling verhuist naar een activity. |
| Fingerprint plus 30-minutengrens om een gather over te slaan | `docs/tick.md:43-75`, `tick_state` | Geen direct concept: dit is kostenbeheersing van level-triggered polling | Overbodig als de engine op events wacht. |
| Volgorde claim → post → stop, half geschreven teruggave afmaken, onzekere launch nooit herhalen | `docs/architecture/dispatcher.md:147-150`, `:184-187` | Durable execution en exactly-once workflow-voortgang | De voortgangsstap wel. De externe write blijft at-least-once en vraagt eigen idempotentie. |
| `post-failed.json` plus repost elke tick | `docs/tick.md:497-530` | Activity-retry met durable payload | Ja. |
| Parkeren bij usage-limiet en hervatten op `reset_at` | `internal/park`, `docs/architecture/usage.md` | Timer plus signaal, of het pauzeren van een workflow | Gedeeltelijk: de wrap-up in de sessie (usage-gate) blijft. |
| Fix-pr-, onderzoeks- en pusher-run als aparte runs met eigen sleutel | `docs/tick.md:467`, `:653-700`, `:172-200` | Child workflows | Ja. |
| Geplande run: PR sluiten en branch verwijderen bij falen; close-issue heropent | `docs/tick.md:837-850`, `pack/core/skills/close-issue/claude/SKILL.md:479-487` | Saga met compenserende acties | Het kader wel; de compensaties zelf blijven eigen code. |
| Rem: `slots`, geheugen, usage, `max_software` | `docs/tick.md:1610-1625`, `internal/dispatch/brake.go` | Task queue rate limits, max concurrent activities per worker | Gedeeltelijk: geheugen- en usage-rem zijn domeinspecifiek. |
| `runs`, `trajectory_events`, 🤖-comments, transcripts | migraties 0002, 0012; `internal/protocol` | Event history (met retentie) | Ja voor de workflowhistorie. De comments blijven de mensgerichte audit. |
| `RunsDoc`, `lighthouse runs --json`, `serve` | `docs/architecture/dispatcher.md:236-237`, `:248-249` | Visibility/queries plus Web UI | Gedeeltelijk: de domeinweergave blijft. |
| Migraties, `CarrierVersion`, node-API-versie, legacy-sleutels, versiewisselmelding | `internal/store/migrate.go`, `internal/workplace/carrier.go:14-20` | Workflow versioning (patching, worker versioning) | Alleen het deel van de workflowcode. Schema- en protocolversies blijven. |
| Eén tick tegelijk (`tick.lock`), één host | `internal/cli/tick.go:186-199` | Worker op een task queue, cluster met persistence | Meerdere workers op meerdere hosts, maar dat is nu niet nodig. |

### Inferences
- Lighthouse heeft het Saga-patroon niet "met de hand nagebouwd" in de vorm die Yegge vreest. Er zijn
  geen meerstaps-transacties over systemen die samen moeten slagen. Het domein bestaat uit één
  system of record (de forge) plus git, en elke stap is één write met een sleutel. De complexiteit zit
  in het waarnemen van agentsessies (transcripts, permissie-prompts, stilte, onzekere launches), en
  dat levert geen engine.
- Het level-triggered ontwerp (alles herafleiden uit de forge) maakt de tick robuust tegen crashes
  zonder eigen event-log. De prijs is polling-kosten (fingerprint, ETag-cache) en regels die
  "half geschreven" toestanden moeten herkennen.

### Gaps
- Temporal-semantiek is hier uit algemene kennis benoemd, niet tegen de Temporal-documentatie
  gecontroleerd. Dat valt buiten deze codebasestudie.
- `internal/dispatch/brake.go` en `decide_idle.go` zijn niet regel voor regel gelezen. De beschrijving
  steunt op `docs/tick.md` en de invarianten.

## Schaal: repo's en runs per tick, looptijden, hosts en nodes

### Takeaway
Eén host, twee repo's, zes slots, een tick elke 3 minuten, gemiddeld ongeveer 42 runs per dag (piek
214), runs met een mediaan van ongeveer 6 minuten. Er zijn geen remote nodes in gebruik. Dat is twee
tot vier ordes van grootte onder het volume waarvoor Yegge een Counting House en Temporal bedoelt
("tens of thousands of contacts or cases per day").

### Cited Findings
- Defaults zijn `slots = 4`, `max_runtime = "8h"`, `max_wait = "1h"` (`docs/tick.md:1763-1769`). De
  timer staat op 3 minuten (`deploy/systemd/lighthouse-tick.timer:11`).
- Hostconfiguratie (read-only bekeken, `host.toml` van de controllerhost): `[dispatch] repos` telt 2
  repo's, `slots = 6`, `max_software = 6`, geen `[dispatch.nodes]`.
- Meting lighthouse.db (`runs`, 2026-11-01 tot 2026-12-20): 2053 runs (1907 lighthouse, 146 tweede
  repo), alle op node `self`. Gemiddeld 42,1 runs per dag, piekdagen 214 en 209. 291 issues, max 106
  runs op één issue. Triggers: `handoff` 1347, `closecheck` 236, `fixpr` 212, `answer` 165,
  `investigate` 44, `usage` 25, `scheduled` 24. Uitkomsten: `handoff` 1210, `done` 420, `question` 189,
  `returned` 181, `parked` 29, `start_failed` 14, `failed` 6, `retry` 4. Tweede pogingen: 12.
- Looptijd van gesloten runs: mediaan ≈ 6,0 min, p90 ≈ 26,9 min, gemiddelde (zonder push-rijen)
  18,8 min. Het maximum is ≈ 4,9 dagen; waarschijnlijk een geparkeerde of push-rij, niet nagegaan.
- Node-ondersteuning bestaat in code (`internal/nodeapi`, `internal/nodeserve`, `docs/tick.md:1886-1935`),
  inclusief slots per node en "an unreachable node holds back only its own starts"
  (`docs/architecture/dispatcher.md:163-164`).
- Telemetrievolume: 590 trajecten, 2600 findings, 254 review-runs, 430 recovery-metingen (meting
  lighthouse.db).

### Inferences
- Een Temporal-cluster (server plus persistence plus workers) zou voor één host met zes gelijktijdige
  runs vooral operationele last toevoegen. De gelijktijdigheid is begrensd door het
  abonnementsgebruik (usage-rem), niet door orkestratiecapaciteit.
- De nuttige vraag is eerder: welke concepten (timers, retry-policy, signalen, history) zijn als
  bibliotheek of als lichter alternatief op SQLite te krijgen? Een volledige engine lijkt het niet
  waard.

### Gaps
- Geen meting van het aantal acties per tick of van de tickduur; `tick_state` bewaart alleen de
  laatste toestand. De percentielberekening was een eenvoudige offset-query over alle gesloten rijen,
  inclusief push-rijen.

## Wheelhouse of Counting House: open zetels met geheugen of stateless en dichtgetimmerd?

### Takeaway
Lighthouse is een hybride. De issue-runs lijken op Wheelhouse: open toolset, `--permission-mode auto`,
een forge-token, hervatbare sessies en schrijven naar GitHub. De begrenzing komt van mechanische
hekken (9 blokkerende hooks), niet van een sandbox. Maar lighthouse weigert het geheugen en de
identiteit die Wheelhouse juist koestert: geen harness-memory, geen namen, alle continuïteit in
issue-comments ("the house remembers"). Aan de randen (triage, onderzoek, geplande runs, reviewers,
pusher) zit het dicht bij de Counting House.

### Cited Findings
- AGENTS.md: "**No harness memory.** Claude Code auto-memory and Codex memories live on one machine and
  are unreliable; write nothing there" (`AGENTS.md`, *Rules*). Afgedwongen door `memory-gate`, dat
  "Blocks a write into a Claude Code auto-memory directory" (`CLAUDE.md`, *Hooks*; stand `log` op
  `light`, `on` vanaf `standard`, `docs/levels.md`).
- Continuïteit loopt via de forge. De `🤖 Handoff` draagt `worktree`, `branch`, `next`, `when` en
  `lane` (`internal/protocol/handoff.go:14-23`). Spec en plan zijn werkbestanden die als versieketen
  in issue-comments staan en bij een start daaruit worden hersteld (`AGENTS.md`, *Planning documents*;
  `docs/architecture/dispatcher.md:103-106`).
- Hervatting hergebruikt dezelfde Claude-sessie (`--resume <session>`) voor `answer`, `usage` en
  `permission` (`internal/workplace/carrier.go:113-116`). "Een resume hergebruikt de sessie, en
  daarmee haar transcript" (`docs/tick.md:548-552`). Er is dus wel context binnen één run-keten.
- Begrensde werkdagen: de usage-gate onderbreekt eenmaal per venster en vraagt om een hervatbare
  afronding. Alleen de hoofdthread parkeert (`docs/architecture/usage.md`, *What it does* en
  *Invariants*). Er geldt `max_runtime` (`docs/tick.md:476`, regel 19).
- Hekken: de blokkerende lijst telt 9 hooks (`pack/core/hooks/blocking`: main-commit-gate,
  worktree-check, commit-test-gate, no-verify-check, pr-create-gate, workflow-push-gate,
  bash-write-check, md-link-check, code-language-check). Elke blokkade eindigt met `Next:` ("a block is
  a way forward and not a dead end", `docs/levels.md`, *The Next convention*). Yegge noemt "just
  fourteen mechanical fences" voor Wheelhouse.
- Issue-runs: `--permission-mode auto`, `--strict-mcp-config` (`internal/workplace/carrier.go:90`),
  forge-token geërfd (`docs/workplace.md:560-562`). Geplande runs: `--tools` van de job, geen MCP, token
  `unset`, nooit hervat (`docs/tick.md:821-834`, `docs/workplace.md:101-105`). Triage: alleen
  Read/Grep/Glob op een wegwerpexport, `claude -p` met een timeout van 300 s (`docs/triage.md`).
- Het recht op weigeren of escaleren: `lighthouse ask` en een Vraag met opties
  (`docs/tick.md:620-650`); een Teruggegeven met reden. Het onderzoek van een Teruggegeven is
  "read-only by measurement before and after, not by promise" (`docs/architecture/dispatcher.md:198-199`).
- "Never falsify the record": alleen vertrouwde auteurs tellen, en een review telt alleen als
  verwerkt wanneer een vertrouwde marker de SHA van de laatste review noemt
  (`docs/architecture/dispatcher.md:202-203`). Er is wel een erkende grens: "The pusher floor holds
  against accidents, not against a lying run" (`docs/architecture/dispatcher.md:295-296`).
- "Design out the drudgery": de agent pollt CI niet; de tick doet dat en start fix-pr
  (`docs/tick.md:467`).

### Inferences
- Op Yegge's as is lighthouse een "Wheelhouse met een Counting House-rand". Werk is open en
  verkennend (SDLC), maar zonder persoonlijke zetels. De sessie is wegwerp, het issue is de zetel. Dat
  lijkt op Yegge's "the house remembers for it" en "every turn is logged".
- Van Yegge's welzijnslijst voor clerks heeft lighthouse al: een schone afronding (usage-gate,
  Handoff), geen drudgery (tick pollt), het recht om te weigeren (Vraag/ask), blameless structuur
  (Teruggegeven gaat over het werk, onderzoek in plaats van straf), `Next:` in plaats van een kale
  weigering, en geen vervalste records (vertrouwde auteurs, append-only `runs`). Wat ontbreekt:
  "Recognition" en "Witnessed work" (geen terugkoppeling van uitkomsten naar de prompt) en "Dissent
  with a path" als vast veld.
- Als lighthouse richting Counting House wil schuiven, liggen twee stappen voor de hand: (1) issue-runs
  zonder forge-token, waarbij de tick de PR, comments en bordstatus schrijft zoals al bij geplande
  runs; (2) een policy-rij per route met een autonomieniveau dat met metingen omhoog of omlaag gaat.

### Gaps
- Niet gemeten hoe vaak agents in de praktijk direct naar GitHub schrijven, buiten de tick om (aantal
  comments, pushes en PR-creaties per run). De database telt alleen runs en trajecten.
