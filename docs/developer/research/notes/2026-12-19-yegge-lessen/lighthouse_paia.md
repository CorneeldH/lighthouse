# Stand van lighthouse en paia per thema

Gelezen op 2026-12-19. Lighthouse-paden zijn relatief tot de worktree. Paia-paden zijn absoluut. `#nr` is een issue van lighthouse, `paia#nr` een issue van paia.

## 1. Toezicht: de timer kijkt, modellen handelen

**Lighthouse**
- `lighthouse tick` is een kort proces, geen daemon. De unit `deploy/systemd/lighthouse-tick.timer` start het elke 3 minuten (`docs/tick.md`, *De tick onder systemd of cron*). Eén `tick.lock`, en de tick draait naast `serve` op dezelfde db.
- Elke tick volgt dezelfde lus: gather, decide, apply. De regels zijn puur Go (`internal/dispatch/decide.go`), en het model beslist niet mee (`docs/architecture/dispatcher.md`, *Main flows*). De tick start, hervat, merget en geeft terug.
- Wie een sessie start: alleen de tick. Daarvoor zijn er vier ingangen.
  - Een mens zet een issue op `Controller` met een `🤖 Handoff` (`pack/core/skills/write-handoff/SKILL.md`).
  - `lighthouse triage` routeert vooraf met een read-only `claude -p` (alleen `Read`, `Grep` en `Glob`) en zet zelf `Controller` (`docs/triage.md`).
  - Geplande jobs starten via `[[schedule]]`: `reflect`, `map-planned`, `architecture-scan`, `measure-recovery` en `map-review` (`lighthouse.toml`).
  - Een red/conflict-PR start `fix-pr` (#294).
- Waar de tick een model laat oordelen, is dat altijd begrensd. Een Teruggegeven krijgt eerst een read-only onderzoek (#546, `docs/tick.md`, *Het onderzoek van een Teruggegeven*). Dat het onderzoek read-only bleef, wordt gemeten, niet beloofd (invariant in `docs/architecture/dispatcher.md`).
- Een run vraagt zelf om een mens met `lighthouse ask`: één `🤖 Vraag`, daarna stopt de run. De tick hervat met het antwoord (`docs/ask.md`).
- Een stille of vastgelopen run wordt opgevangen door vaste regels:
  - een idle-teller die na drie volle evaluaties teruggeeft;
  - `permission-check` met `permission.json` (#759, #942);
  - een time-out via `max_runtime`.

**Paia**
- Paia heeft eigen headless lanes onder systemd-units, bijvoorbeeld `personal-ai-agent-capture-promote.service` (`/home/corneel/repositories/personal_ai_agent/deploy/beelink/capture-promote-hardening-verification.md`).
- Daarnaast zijn er twee OpenCode-codebanen (`/home/corneel/repositories/personal_ai_agent/docs/developer/lanes.md`). Hun milestones staan op ON-HOLD.

## 2. Regels die verharden: van gewoonte naar mechanisme

**Lighthouse**
- Er zijn vier lagen.
  - **Gewoonte en advies**: richtingsdocs (strategie, tenets, areas). Een hook wint altijd van een tenet (`docs/richting.md`).
  - **Geschreven regel**: `AGENTS.md` en `CLAUDE.md`, en het managed block dat `init` schrijft.
  - **Mechanisch**: hooks in Go achter `lighthouse hook <name>`.
  - **Bewezen mechanisch**: een canary per blokkerende regel (`docs/architecture/core.md`, *Invariants*).
- Er zijn drie niveaus: `light`, `standard` en `strict`. Per component is de stand `off`, `log` of `on` (`docs/levels.md`).
  - `log` telt wat een hook zou blokkeren, zonder te blokkeren. Zo verhardt een regel met data: eerst tellen, dan aanzetten.
  - Lighthouse zelf draait op `strict` (`.lighthouse/components.toml`).
- `/lighthouse-place-instruction` kiest de laag voor een nieuwe regel (`pack/core/skills/place-instruction/SKILL.md`).
  - Stap 2 is een herkomstpoort: zonder gemeten bron komt er geen instructie.
  - Stap 4 is de koppelregel: geen hook zonder skill of regel ernaast, en `binding: hard` alleen met een hook.
- Elke blokkade eindigt in een `Next:`-alinea. `COULD NOT CHECK` (exit 3) laat nooit door (`docs/levels.md`, *The Next convention*).
- Een niveau verandert nooit vanzelf. De mens kiest, en automatische promotie is uitgesloten (`docs/developer/strategie.md`, S6). In de Lore-studie is de trust-ladder om die reden afgewezen (`docs/developer/research/2026-12-19-lore-lessen.md`).

**Paia**
- Paia gebruikt dezelfde gelaagdheid en past de poorten van lighthouse toe. De milestone "paia: kwaliteitspoorten toepassen" staat op ON-HOLD: het vermogen zit nu in lighthouse.

## 3. Lus van incident of bevinding naar een nieuwe regel

**Lighthouse**
- #723 is gesloten: zes van de zeven AC's zijn af, de doc-AC staat nog open.
  - Roborev-bevindingen komen in `findings` met `reviewer_source = roborev`, via `review-index` (`docs/architecture/core.md`, *Review findings*).
  - De scheduled job `reflect` leest prompts en terugkerende bevindingen en draait elke maandag om 07:00 (`lighthouse.toml`).
  - Elke les krijgt één bestemming: test/lint, hook, instructie of area-doc. Een les telt pas vanaf `min_trajectories` trajecten.
  - De uitkomst is één beslisissue per ronde, zonder commit en zonder tweede opslag (`docs/architecture/dispatcher.md`, *Reflect*).
- De mens beslist over de les. Er volgt geen automatische wijziging (S6).
- Bekende zwakte: een les die twee rondes terug is afgewezen, komt terug als nieuw (*Known pitfalls* in `docs/architecture/dispatcher.md`).
- Over "Elk onderdeel laat zien wat het vangt" (milestone *Bewezen waarde*, shaping): het risico van vormcontrole is cargo-cult (de agent levert vorm in plaats van bewijs).
- `findings` en score-records staan in `lighthouse.db` (`docs/scores.md`).

**Paia**
- Paia heeft dezelfde lus handmatig gedraaid, als experimenten. `roborev-retro` (paia#1015) leidde tot de conclusie: geen cross-family review per commit (`/home/corneel/repositories/personal_ai_agent/experiments/roborev-retro/REPORT.md`).
- `lekmeting-keten` meet lekken per fase (`/home/corneel/repositories/personal_ai_agent/experiments/lekmeting-keten/REPORT.md`).

## 4. Isolatie: devcontainer, credentials, wie praat met buiten

**Lighthouse**
- Runs met profiel `software` draaien in één gedeelde rootless podman-devcontainer (`docs/workplace.md`).
- De milestone *Isolatie* is in shaping. Wat de pitch zegt:
  - de mounts zijn niet nagelopen;
  - of een run het `gh`-keyring-token met scope `workflow` kan lezen, "weet niemand";
  - een run ziet de worktrees van andere runs.
- Wat er wel al is:
  - De drager van een run heeft nooit een token-veld. Een geplande run krijgt `unset` van `GH_TOKEN` en verwante variabelen.
  - Op de lokale werkplek is er geen echte isolatie: dezelfde UID (`docs/workplace.md`, *Het dragercontract*).
  - S5: geen eigen sandbox; podman, systemd en Unix-rechten volstaan.
- Credentials met verhoogde rechten zitten buiten de run (`docs/architecture/dispatcher.md`, *Invariants*):
  - Alleen de tick merget, op de gemeten SHA, met het merge-token alleen voor de merge-client.
  - Workflow-wijzigingen gaan via de workflow-pusher (`internal/pusher`). Die werkt op een eigen bare clone en ziet de worktree als onbetrouwbare invoer.
  - `workflow-push-gate` blokkeert een push naar `.github/workflows/` in een controller-run.
  - Een reviewer van de pusher ziet nooit een token.
- Wie met mensen praat:
  - de run alleen via `lighthouse ask` (een `🤖 Vraag` op het issue);
  - de tick via `🤖`-comments (`internal/protocol`).
- Wie met buiten praat:
  - `pr-create-gate` eist `Closes #N`, `Refs #N —` of `No issue:`;
  - "Nothing upstream on your own initiative" (`AGENTS.md`, S9).
- Spec en plan komen alleen van vertrouwde auteurs uit de issueketen, nooit uit een bestand in de worktree.

**Paia**
- De headless save-article-promotielane is het sterkste voorbeeld van een klerk zonder credentials (`/home/corneel/repositories/personal_ai_agent/deploy/beelink/capture-promote-hardening-verification.md`):
  - geen `Bash` en geen `WebFetch` (paia#564); de worker fetcht zelf;
  - een schrijfscope-hook;
  - een systemd-sandbox (`ProtectHome=read-only`, met `~/.ssh`, `~/.config/gh` en de keyrings onbereikbaar);
  - een canary-token in de systeemprompt.
- De devcontainer-config van lighthouse-runs staat in paia (risico in de pitch van *Isolatie*).

## 5. CI, review en merge

**Lighthouse**
- De test-gate `[test_gate] command` draait na elke commit op de geraakte bestanden (`commit-test-gate`; `docs/test-gate.md`). `--no-verify` is altijd geblokkeerd.
- CI draait alleen de domeinen die een wijziging raakt (`docs/architecture/meta.md`).
- Dogfood: CI eist `No changes.` van `init --upgrade`.
- Review gebeurt in stappen:
  - roborev lokaal in `write-pr`, vóór de PR (`[review] roborev = "local"`, met security-paden);
  - Codex reviewt spec en plan (`review-spec`, `review-plan`), alleen op `strict` (`docs/levels.md`, *Controller knobs*).
  - Bij een onleesbaar Codex-budget valt de roborev-review weg. Alleen een gemeten `fallback` schakelt naar Claude.
- Groen merget zichzelf: #294 is gesloten. De tick squash-merget een eigen PR als die aan alles voldoet:
  - groen, `MERGEABLE`, de sessie klaar;
  - geen onverwerkte roborev-review (geen `roborev-verwerkt`-marker op de laatste SHA).
- Anders start `fix-pr`, met sleutel `fixpr:<pr>:<sha>` en hoogstens 3 runs. Een Herstel gaat hoogstens twee rondes.
- In de Lore-studie is dit een bewuste keuze tegen de 24-uurswacht van Lore. Strenger maken kan later als instelling van het beslispunt (#811, #969).

**Paia**
- `/home/corneel/repositories/personal_ai_agent/experiments/codex-fallback-paren/REPORT.md` (paia#988): Codex en Opus draaien allebei in ronde 1 van plan- en specreview.
- `/home/corneel/repositories/personal_ai_agent/experiments/spec-review-levels/REPORT.md`: `high` is de standaard, `max` een bewuste escalatie.

## 6. Rollen per model

**Lighthouse**
- Er is één harness voor runs: Claude Code. Codex is alleen reviewer (S4, en *Rejected approaches* in `docs/architecture/dispatcher.md`).
- De lane `native` draait op Sonnet.
  - De drager krijgt `--model sonnet`, alleen op de native lane (`docs/workplace.md`, args 7, en `internal/dispatch/judge.go`).
  - De lane is alleen mogelijk na een expliciete keuze van de gebruiker *Yes, native*, voor een plan van hoogstens vier taken met weinig interfaces (`pack/core/skills/write-handoff/SKILL.md`).
  - De standaard is `subagent-driven-development` op het standaardmodel.
- Triage en het onderzoek van een Teruggegeven gebruiken read-only `claude -p`.
- De telemetrie vergelijkt `lane` (`sdd` tegen `native`), `model` en `harness` (`docs/telemetry-ui.md`).
- De milestone *Registratie* (shaping) laat ook Codex en OpenCode meten via OTel, maar start ze niet als runs.

**Paia**
- De LLM-laag gebruikt meerdere providers: Ollama lokaal, Foundry, SURF en LiteLLM-aliassen (`/home/corneel/repositories/personal_ai_agent/config.yaml`).
- De e-mailprivacyfilter draait altijd lokaal (`qwen3:8b`).
- In de OpenCode-lanes voert qwen3-coder uit en reviewt Codex (`/home/corneel/repositories/personal_ai_agent/evals/review-fix-loop/README.md`).

## 7. Kosten en usage

**Lighthouse**
- Interactieve sessies en controller-runs delen één abonnement (`docs/architecture/usage.md`).
- De meter leest de vensters van de Claude CLI en de Codex app-server. Hij schrijft één alarm.
- De usage-gate vraagt één keer per venster een hervatbare afronding: commit, handoff, stop (`docs/usage-gate.md`).
- De rem van de tick houdt starts tegen bij `halt_pct_session` 85 of `halt_pct_week` 95 (`docs/usage-venster.md`).
  - Niet gemeten betekent dat de rem dicht blijft (`docs/tick.md`, *De rem*).
  - Ook pauze, geheugen, slots en `max_software` houden starts tegen.
- Prioriteit: P-band, dan het milestone-gewicht, dan het tijdstip.

**Paia**
- `scripts/codex_usage.py gate --wacht-week` bewaakt het Codex-budget in de bulkruns (`/home/corneel/repositories/personal_ai_agent/experiments/roborev-retro/README.md`).
- Kosten worden in procentpunten van het weekvenster uitgedrukt: één ontsnapte `high`-vangst kostte ongeveer 10 pp.

## 8. Meten

**Lighthouse**
- Telemetrie in `lighthouse.db` per traject: sessies, inzet, verbruik, bevindingen en herstel na merge (`docs/architecture/dispatcher.md`, *Measuring*).
- Het tabblad *Telemetry* toont per onderdeel Found, Adopted, Cost en Recovered (`docs/telemetry-ui.md`).
- Score-records: getypeerd, idempotent, met beoordelaarssoort `CODE`, `HUMAN`, `LLM` of `AGENT`. Een score blokkeert nooit (`docs/scores.md`).
- De milestone *Scores* (shaping) zegt dat Recovered en Adopted meer beloven dan ze meten. Recovered is een ongevalideerde heuristiek.
- De milestone *Registratie* (shaping) wil OTel voor elke harness.
- Explore/exploit (#388, #643) besluit op herstel na merge.
- Factory tegenover product:
  - S1: lighthouse meet zijn eigen leverproces, niet het gebruik van het product;
  - `docs/architecture/factory.md` scheidt wat in de binary zit, wat alleen in deze repo zit en wat onderweg is.

**Paia**
- Er zijn vaste meetlatten met een regressieset, zie thema 11.

## 9. Geheugen en handoffs

**Lighthouse**
- Er is geen harness-geheugen (`AGENTS.md`). `memory-gate` blokkeert schrijven naar auto-memory (`log` op `light`). `migrate-memory` haalt bestaand geheugen naar de repo.
- Het geheugen zit in de artefacten:
  - levende architectuurdocs, bijgewerkt in dezelfde PR (milestone *Levende docs*: 29 dicht, 0 open);
  - de `Docs`-rij met `lighthouse architecture affected`;
  - de versieketen van spec en plan in de issue-comments (werkbestanden zijn gitignored);
  - de woordenlijst;
  - `findings`.
- De handoff: `/lighthouse-write-handoff` schrijft een `🤖 Handoff` met `next:`, `when:` en eventueel `lane:`. De usage-gate laat een `.handoff.md` als pauze schrijven, met resume-markers.
- Bij de start herstelt de tick het werkbestand uit de keten (`EnsureWorkFile`, alleen vertrouwde auteurs).

**Paia**
- Milestone "meta: kennis uit het archief naar living docs" (2 open, 4 dicht).
- Experiment `claude-mem` (`/home/corneel/repositories/personal_ai_agent/docs/developer/claude-mem-injection-evaluation.md`).

## 10. Werkgraaf en ledger

**Lighthouse**
- Het issue op de forge is de gedeelde staat: board, labels en comments (strategie, leidend beleid).
- Het board heeft de statussen `To do`, `In progress`, `Controller`, `On hold` en `Done`. Labelmodus is het alternatief zonder board (#696; `docs/woordenlijst.md`, *labelstatus*).
- Blokkades komen uit de `BlockedBy` van het board.
  - Een actieve voorganger parkeert een uitvoerend issue met `🤖 Geparkeerd`, `blocked_by:` en het label `blocked_issue` (`docs/tick.md`, *Blokkades*).
  - Een GitHub App haalt de blokkade weg na een close (`lighthouse-unblock-dependents.yml`).
- Prio-gewicht: de milestone-rang plus de wachtenden met factor 2^(k-1) (`docs/priorities.md`).
- De claim staat in de tabel `runs`. Een open rij is de claim. Er is geen eigen administratie naast de forge (S3).

**Paia**
- `/home/corneel/repositories/personal_ai_agent/docs/developer/github-silver-ledger.md`: `forge.db` (kenn-forge) is de bronze-laag van repo's, issues en PR's. De silver-ledger voegt "welk issue sluit deze PR" en de milestone toe.

## 11. Paia: evals, historie, atlas, autonomie, klerken

**Gold sets en evals**
- `/home/corneel/repositories/personal_ai_agent/evals/review-fix-loop/`: een vast corpus van scenario's met één bewust defect elk, plus `manifest.yaml`, `PROTOCOL.md` en `score.py`. Het bewijst de fix-helft van de OpenCode-lus.
- `/home/corneel/repositories/personal_ai_agent/experiments/transcript-kwaliteit/`: vier metrieken tussen 0 en 1, drempels, `regressieset.json` (elf opnames) en `baseline-archief.json`. Dat is het dichtst bij een gold set.
- Een experiment draait met een bevroren prompt (`reviewer-prompt.frozen.md`, `labeler-prompt.frozen.md`), een codeboek en menselijk labelen (`spec-review-levels`, `lekmeting-keten`).
- Let op: "gold" in paia is de medaillonlaag (bronze, silver, gold), geen evalset. De milestone "nexus: kennislaag en efforts" vraagt of de wiki gold wordt.

**Historische items scoren**
- `baseline-archief.json` scoort het hele transcriptarchief.
- `roborev-retro` reviewt 70 historische commits achteraf.
- De web-backfill (paia#862) bracht 34 van de 162 artikelnotes naar bronze; 125 hebben geen URL (`/home/corneel/repositories/personal_ai_agent/docs/developer/web-backfill-dekking.md`).
- Een vaste herscoring van alles wat binnenkwam, bij elke wijziging, is er niet.

**Atlas**
- De vault-map `~/repositories/notes/obsidian/atlas/` heeft `articles` (340), `people` (340), `books` (133), `concepts` (104), `organizations` (60), `courses` (30), `papers` (22), `tools` (22), `dictations` (8) en `mocs` (8). Er staan ook losse notes met een `.entity_extraction.processed`-marker in.
- Het overzicht van alles wat binnenkomt is de intake-verkenner: `/home/corneel/repositories/personal_ai_agent/docs/systeem/intake.yaml` (1927 regels, routes met `status`). Op het dashboard staat de pagina *Intake-bronnen* (`/home/corneel/repositories/personal_ai_agent/README.md`).
- De routes zijn save-article, Miniflux (deterministisch, zonder LLM: `src/capture_api/processors/rss.py`), msgvault (lokale privacyfilter) en Immich.

**Autonomietreden (off/shadow/assist/contain/transact)**
- Die bestaan in paia niet als begrip; ze komen in geen enkele doc of config voor.
- Wat er het dichtst bij komt:
  - de standen `off`, `log` en `on` van lighthouse;
  - `shadow` en `enforce` van de pusher-reviewers (milestone *Beslispunten*);
  - de schaduwrun van Codex in paia#988, die standaard werd.

**Stateless klerken zonder credentials**
- De save-article-lane, zie thema 4.
- De open vragen staan in `/home/corneel/repositories/personal_ai_agent/deploy/beelink/capture-promote-hardening-verification.md`, *Wat open blijft*:
  - de tweede-orde-lezing door `entity_extraction` is onomhuld;
  - de kernelgrens onder de repo (paia#635).
