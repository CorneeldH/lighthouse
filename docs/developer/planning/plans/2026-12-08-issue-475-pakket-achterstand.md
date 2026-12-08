# Pakketachterstand meldt een upgrade-issue (#475) Implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** De tick meldt per repo van `[dispatch] repos` met één rollend issue dat het pakket (`.lighthouse/manifest.toml`) minstens een minor achterloopt op de binary, en `/lighthouse-upgrade` werkt in een controller-run zonder vraag aan de mens.

**Architectuur:** Een nieuwe staartstap `proposePackUpgrades` in `runTickTail`, naast `proposeVersionChanges`, met hetzelfde ritme-patroon (tijdbestand per uur). De pakketversie komt uit `git show origin/<default>:.lighthouse/manifest.toml`. Een kleine helper vergelijkt op `major.minor`. De skill `upgrade` krijgt een controller-modus; het skillcontract pint die.

**Tech Stack:** Go (`internal/cli`, `internal/forge`, `internal/pins`, `internal/manifest`, `internal/packcontract`), skilltekst in `pack/core/skills/upgrade/{claude,agents}/SKILL.md`, docs in Markdown.

**Spec:** [2026-12-07-issue-475-pakket-achterstand-design.md](../specs/2026-12-07-issue-475-pakket-achterstand-design.md)

## Global Constraints

- Drempel: binary minstens één minor verder dan het manifest; vergelijk op `major.minor` zonder `v`; alleen-patch telt niet; prerelease-binary `v0.29.0-rc.1` telt als `0.29`.
- `version.String()` is `dev`: stap doet niets en schrijft geen logregel. Manifest `dev`, ontbrekend, zonder `version` of onparseerbaar: één logregel per repo, geen issue, andere repos gaan door.
- Pakketversie van de default branch van origin (`git fetch origin <default>`, `git show origin/<default>:.lighthouse/manifest.toml`), nooit de werkboom.
- Ritme: hooguit eens per uur, tijdbestand ook na een mislukte kijk.
- Eén rollend issue per repo, machineregels `<!-- lighthouse-pack-behind -->` en `<!-- lighthouse-pack-target: v0.22.0 -->`; `FindByMarker` zoekt op de eerste.
- Nieuw issue op bordstatus `To do` (nooit `Controller`), geen labels, geen milestone. Mislukt het bord: issue blijft, logregel, `failed`.
- Alleen een als *not planned* gesloten issue houdt een nieuw issue tegen (bij binary-minor niet hoger dan de hoogste doelversie van die issues). *completed* houdt niets tegen.
- Criteria in het issue noemen geen versie; kop via `heading:acceptance_criteria` (`lighthouse headings acceptance_criteria`, taal van de repo).
- Taal van issuetekst: `[project] language` (`nl`, anders Engels), zoals `versionIssueText`.
- De tick pusht niets, draait geen `init --upgrade`, merget niet.
- Code, namen, commentaar en tests in het Engels (`code_language = "en"` voor `internal/**`, `pack/**`); artefacten (docs, commits, issueteksten) in het Nederlands. Skill-/hooktekst in `pack/` is Engels.
- Dogfood: een wijziging onder `pack/` draait ook `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null` en commit de installed copy; CI eist `No changes.`
- Voor elke commit: `lighthouse imports check` naast `[test_gate] command`. Nooit `--no-verify`. Elke PR krijgt een fragment in `changelog.d/`.

## Review Focus

- Werkboom van `repo.Dir` loopt achter op origin na de merge van de upgrade-PR: mag geen nieuw issue geven (test in Task 3).
- `fetch` faalt (offline, geen origin): logregel, `failed`, geen issue, andere repos gaan door (Task 3).
- Open issue is al bijgewerkt of heeft een hogere doelversie dan binary: geen schrijfcall (Task 3).
- Marker `v0.2.0` is prefix van `v0.22.0`: volledige regel matchen tot ` -->`, zodat een issue voor `v0.2.0` er niet voor doorgaat (Task 2/3).
- Meerdere gesloten *not planned* issues met verschillende doelversies: de hoogste telt, niet de eerste (Task 3).

---

### Task 1: Vergelijkhelper op `major.minor`

**Files:**
- Create: `internal/cli/tick_packbehind.go`
- Test: `internal/cli/tick_packbehind_test.go`

**Interfaces:**
- Produces: `func packBehind(manifestVersion, binaryVersion string) (behind bool, err error)` — beide met of zonder `v`; `dev` aan een kant geeft `false, nil`; onparseerbare versie geeft een fout. `func minorOf(v string) (pins.Version, error)` — geeft `Major.Minor` met `Patch=0`, zonder `Pre`/`Build`, voor de vergelijking.

- [ ] **Step 1: Schrijf de falende tabeltest `TestPackBehind`** met rijen (manifest, binary, behind): `v0.9.0,v0.22.0,true`; `v0.22.0,v0.22.0,false`; `v0.22.0,v0.22.3,false`; `v0.22.0,v0.23.0-rc.1,true`; `dev,v0.22.0,false`; `v0.22.0,dev,false`; `v0.23.0,v0.22.0,false`; `v0.9.0,v1.0.0,true`; `nonsense,v0.22.0` geeft err != nil.
- [ ] **Step 2: Draai** `go test ./internal/cli -run TestPackBehind -v`. Verwacht: FAIL (`undefined: packBehind`).
- [ ] **Step 3: Implementeer** `packBehind` en `minorOf` in `internal/cli/tick_packbehind.go` met `pins.ParseVersion` na het strippen van `v`; vergelijk de `major.minor`-versies met `Version.Compare`.
- [ ] **Step 4: Draai** dezelfde test. Verwacht: PASS.
- [ ] **Step 5: Commit** `feat(tick): vergelijk pakket- en binaryversie op major.minor (#475)`.

### Task 2: Tekst en marker van het issue, `StateReason` in `forge.Item`

**Files:**
- Modify: `internal/forge/write.go` (`Item`, GitHub `FindByMarker`), `internal/forge/gitlab_write.go` (GitLab `FindByMarker` blijft `StateReason == ""`; GitLab kent geen sluitreden)
- Modify: `internal/cli/tick_packbehind.go`
- Test: `internal/forge/write_test.go` (of het bestaande testbestand van `FindByMarker`), `internal/cli/tick_packbehind_test.go`

**Interfaces:**
- Produces: `forge.Item.StateReason string` ("completed", "not_planned", of "" onbekend/open). `const packBehindMarker = "<!-- lighthouse-pack-behind -->"`. `func packTargetMarker(v string) string` — `"<!-- lighthouse-pack-target: v0.22.0 -->"` (met `v`). `func packTargetOf(body string) (string, bool)` — haalt de doelversie uit een body. `func packIssueText(language, headingAC, manifestV, binaryV string) (title, body string)` — de titel en body per spec *Tekst*; `headingAC` is wat `lighthouse headings acceptance_criteria` voor die taal geeft, in de body als `### <headingAC>`.

- [ ] **Step 1: Schrijf falende tests.** (a) forge: `FindByMarker` vult `StateReason` uit een fake met `state_reason: "not_planned"`. (b) `TestPackIssueTextNL`: titel `Pakket loopt achter: v0.9.0 → v0.22.0`, body bevat beide versies, `### <headingAC>`, `Controller`, `/lighthouse-upgrade`, `packBehindMarker` en `packTargetMarker("v0.22.0")`, en de criteriasectie (vanaf de kop tot de eerste machineregel) bevat geen `v0.` of `0.22`. (c) `TestPackIssueTextEN`: titel `Pack is behind: v0.9.0 → v0.22.0`. (d) `TestPackTargetOf`: leest `v0.22.0` uit een body; `ok=false` zonder regel.
- [ ] **Step 2: Draai** `go test ./internal/forge ./internal/cli -run 'StateReason|PackIssueText|PackTargetOf' -v`. Verwacht: FAIL.
- [ ] **Step 3: Implementeer** de velden en functies. Body bevat: beide versies; één zin dat skills uit de repo komen met een link naar de release notes van beide versies (`https://github.com/CorneeldH/lighthouse/releases/tag/v<binary>`; de tag van het manifest erbij als tweede link); de vervolgstap (sleep naar `Controller`, of draai `/lighthouse-upgrade`/`lighthouse init --upgrade` zelf); de vier criteria van de spec als checkboxes zonder versie; beide machineregels aan het eind.
- [ ] **Step 4: Draai** dezelfde tests. Verwacht: PASS.
- [ ] **Step 5: Commit** `feat(tick): tekst en marker van het pakketachterstand-issue (#475)`.

### Task 3: Staartstap `proposePackUpgrades`

**Files:**
- Modify: `internal/manifest/manifest.go` (`Parse`, test in `internal/manifest/manifest_test.go`), `internal/cli/tick_packbehind.go`, `internal/cli/tick.go` (`tickEnv.BinaryVersion func() string`, nil is `version.String`; aanroep in `runTickTail`)
- Test: `internal/cli/tick_packbehind_test.go`

**Interfaces:**
- Consumes: `packBehind`, `packTargetOf`, `packIssueText`, `packBehindMarker`, `packTargetMarker` (Task 1–2); `forge.Item.StateReason`; `readTimeFile`, `workplace.WriteFileAtomic`, `collect.StateDir`, `env.runner()`, `env.now()` zoals in `proposeVersionChanges`.
- Produces: `func proposePackUpgrades(ctx context.Context, env tickEnv, repos []repoconfig.Repo, ticked map[string]forge.Forge, errOut io.Writer) (failed bool)`; `const lastPackCheckFile = "last-pack-check"` (onder `<state>/telemetry`, het tijdbestand). `func originManifestVersion(ctx context.Context, run workplace.Runner, dir, defaultBranch string) (string, error)`: `git -C dir fetch origin <default>`, dan `git -C dir show origin/<default>:.lighthouse/manifest.toml`, geparsed met een nieuwe `manifest.Parse([]byte) (Manifest, error)` (de validatie van `Read` eruit gehaald, `Read` roept hem aan); geen manifest of lege `version` geeft een leesbare fout. Het fetchen wordt niet gedeeld met een andere tickstap.

Gedrag per repo (volgorde): geen forge in `ticked` → logregel + `failed`; versie ophalen faalt of `dev`/onparseerbaar → logregel, verder; niet achter → niets; open issue met marker (`FindByMarker(packBehindMarker)`, `State=="open"`): doelversie lager dan binary → `EditIssue` met nieuwe titel en body, anders niets; geen open: hoogste doelversie onder items met `State=="closed"` en `StateReason=="not_planned"` — op GitLab, dat geen sluitreden kent (`StateReason==""`), telt elk gesloten issue met de marker als *not planned* —, binary-minor niet hoger → niets; anders `CreateIssue`, `AddToBoard`, `SetStatus(…, "To do")`. De stap start met een `dev`-binary zonder logregel en zonder tijdbestand.

- [ ] **Step 1: Schrijf falende tests** met de fakes van `tick_versions_test.go` (`newProposeFixture`, `srv`, `f.now`) en `env.BinaryVersion`; `newProposeFixture` krijgt voor deze tests een `Board` met `status_options["To do"]` (de fixture heeft er nu geen, `AddToBoard`/`SetStatus` falen dan); een git-fixture (tijdelijke bare origin plus clone) of een `env.Run`-stub voor het manifest. Eén test per spec-regel *Tests → Staartstap*: `TestPackUpgradeCreatesIssue` (één `CreateIssue` met beide machineregels, `AddToBoard`, `SetStatus("To do")`), `TestPackUpgradeUpdatesLowerTarget`, `TestPackUpgradeSameTargetNoWrite`, `TestPackUpgradeNotPlannedBlocks`, `TestPackUpgradeNotPlannedLowerTargetCreates`, `TestPackUpgradeNotPlannedHighestWins`, `TestPackUpgradeGitLabClosedBlocks` (gesloten issue zonder reden op een GitLab-repo houdt tegen bij dezelfde minor), `TestPackUpgradeCompletedStillBehindCreates`, `TestPackUpgradeBodyCriteriaHaveNoVersion`, `TestPackUpgradeOncePerHour` (tweede tick binnen het uur: geen forge-call, `f.srv` telt 0), `TestPackUpgradeSkipsBadManifest` (ontbreekt / `dev` / onparseerbaar: logregel, geen issue, tweede repo gaat door), `TestPackUpgradeFetchFails`, `TestPackUpgradeReadsOriginNotWorktree` (werkboom `v0.9.0`, origin `v0.22.0`, binary `v0.22.0`: geen issue), `TestPackUpgradeDevBinaryIsSilent` (geen logregel, geen tijdbestand), `TestPackUpgradeBoardFailureKeepsIssue` (issue staat, `failed=true`, volgende kijk maakt geen tweede), `TestRunTickTailProposesPackUpgrade` (`runTickTail` met `env.BinaryVersion` gezet: bewijst de bedrading; `version.String()` is `dev` in tests, dus `TestTick` raakt de aanroep niet).
- [ ] **Step 2: Draai** `go test ./internal/cli -run TestPackUpgrade -v`. Verwacht: FAIL (`undefined: proposePackUpgrades`).
- [ ] **Step 3: Implementeer** `proposePackUpgrades`, `originManifestVersion` en het veld `BinaryVersion`; roep in `runTickTail` na `proposeVersionChanges` aan met `loadedRepos(loaded)` en `g.ticked`; een `true` zet `failed`. De kop komt per repo uit de ingebouwde tabel: `protocol.Heading("acceptance_criteria", repo.Language)` (`internal/protocol/heading.go`), nooit `config.Heading`, dat de cwd en het `lighthouse.toml` van de cwd leest en in de tick (cwd buiten `repo.Dir`) faalt of een andere repo leest. Controleer eerst dat de sleutel in de ingebouwde tabel staat; zo niet, voeg hem daar toe. Een test draait `proposePackUpgrades` met een cwd buiten elke repo (`t.Chdir(t.TempDir())`).
- [ ] **Step 4: Draai** `go test ./internal/cli -run 'TestPackUpgrade|TestTick' -v`. Verwacht: PASS.
- [ ] **Step 5: Mutatiecheck.** Zet tijdelijk de drempel om naar vergelijking op patch (`>=`), en laat de not-planned-regel weg; elk moet minstens één test rood maken. Herstel daarna.
- [ ] **Step 6: Commit** `feat(tick): meld pakketachterstand als rollend issue (#475)`.

### Task 4: Controller-modus van `/lighthouse-upgrade`

**Files:**
- Modify: `pack/core/skills/upgrade/claude/SKILL.md`, `pack/core/skills/upgrade/agents/SKILL.md` (beide varianten gelijk, behalve de bestaande harnessverschillen)
- Modify: installed copy via `init --upgrade` (dogfood)
- Test: `internal/packcontract/upgrade_test.go`

**Interfaces:**
- Consumes: de stapindeling `### 1.` … `### 7.` van de skill en `upgradeStep(t, body, n)`.

- [ ] **Step 1: Schrijf falende test `TestUpgradeControllerMode`** (per variant, `variants(t, upgrade)`), met `wantAll` op de tekst van de sectie `## Controller run` (niet op de stappen; `upgradeStep` knipt de stappen, de controllerregels staan in die aparte sectie): de herkenning `(issue #<nr>, controller-run)`; stap 2 zegt dat `lighthouse self-update` in die modus nooit voorgesteld wordt; stap 2 stopt (zonder handoff: de reden "the binary of the run is not newer than the package" staat in een gewone issue-comment via `lighthouse forge issue comment`; de controller geeft het issue terug via regel 14, `🤖 Teruggegeven` post de run nooit zelf) als `B` op `major.minor` niet hoger is dan `M`; stap 5 `init --upgrade --yes` met `env -u GH_TOKEN -u GITHUB_TOKEN GH_CONFIG_DIR=$(mktemp -d)`; `refused:` is een stop; stap 7 `/lighthouse-write-pr` met `Refs #<nr>` en de `push-workflows`-handoff bij een diff op `.github/workflows/`. Classificatie: faalt als de controller-modus een van deze regels verliest.
- [ ] **Step 2: Draai** `go test ./internal/packcontract -run TestUpgradeControllerMode -v`. Verwacht: FAIL.
- [ ] **Step 3: Schrijf in beide SKILL.md's een sectie `## Controller run`** (Engels) met de tabel van spec § 3: per stap wat in de controller-run afwijkt (elke stop = geen handoff, reden als issue-comment, nooit zelf een `🤖 Teruggegeven` posten; stap 1 stop idem; stap 2 nooit `self-update`, werk met `B`, stop bij `B` ≤ `M` op minor, `B` tussen `M` en doelversie van het issue is een deels-upgrade die de PR noemt; stap 3 release notes samengevat in de PR-body, een mislukte fetch staat daar en stopt niet; stap 4 de bestaande `issue-<nr>-…`-worktree; stap 5 diff lezen, `--yes` met token verborgen; stap 6 rood is een stop; stap 7 commit, dan `/lighthouse-write-pr`). Verwijs naar de bestaande secties in plaats van ze te herhalen. Houd de interactieve stappen ongewijzigd.
- [ ] **Step 4: Draai** `go test ./internal/packcontract/... ./pack/...`. Verwacht: PASS.
- [ ] **Step 5: Dogfood.** Draai `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null`, dan hetzelfde nogmaals; verwacht `No changes.` Controleer met `lighthouse check-instructions`.
- [ ] **Step 6: Commit** `feat(pack): /lighthouse-upgrade in een controller-run (#475)`, inclusief de installed copy.

### Task 5: Documentatie en changelog

**Files:**
- Modify: `docs/tick.md` (nieuwe sectie `## Pakketachterstand` na `## Versiewissel`), `docs/releasing.md` (*Upgrading* stap 3)
- Create: `changelog.d/issue-475-pakket-achterstand.md` (Engels, zoals de andere fragmenten en `docs/releasing.md`)
- Modify (buiten de repo): milestone 23 en issue #475, zie Step 4

- [ ] **Step 1: Schrijf `## Pakketachterstand` in `docs/tick.md`**: ritme (eens per uur, tijdbestand `telemetry/last-pack-check`, ook na een mislukte kijk), bron van de versie (manifest op de default branch van origin, niet de werkboom), drempel (besluit 4 van de spec), het rollende issue met beide machineregels, de regel voor gesloten issues (*not planned* houdt tegen, *completed* niet), status `To do` en dat de mens het naar `Controller` sleept, en dat de tick niets installeert of pusht. Relatieve links naar de spec.
- [ ] **Step 2: Pas `docs/releasing.md` *Upgrading* stap 3 aan**: de tick opent het issue; sleep het naar `Controller` of draai `/lighthouse-upgrade` zelf.
- [ ] **Step 3: Schrijf `changelog.d/issue-475-pakket-achterstand.md` (naam en taal volgens `docs/releasing.md`; controleer daar de fragmentnaam)** met frontmatter `type: added` en één zin over het upgrade-issue van de tick en de controller-modus van `/lighthouse-upgrade`.
- [ ] **Step 4: Milestone en issue.** Pas milestone 23 aan (Risks-regel #475, *Nog niet vastgelegd* `→ #475` (tick)) en plaats op #475 een comment dat het besluit van 2026-11-22 herzien is, met een link naar de spec, via `lighthouse forge`-subcommando's. Dit is een buitenwaarts schrijven op de eigen repo en hoort bij het openen van de PR, niet bij de bouw: de bouwer slaat deze stap over en zet hem als open punt in de handoff naar `/lighthouse-write-pr`, die het doet nadat de PR staat.
- [ ] **Step 5: Controleer** `go test ./...` (bevat de md-link-test) en `lighthouse imports check`. Verwacht: groen.
- [ ] **Step 6: Commit** `docs(tick): pakketachterstand-issue en upgrade in een controller-run (#475)`.

## Zelfreview

- **Spec-dekking:** § 1 staartstap → Task 3; § 2 issue en tekst → Task 2–3; § 3 skill → Task 4; § 4 docs, milestone, comment → Task 5; *Tests* en mutatiecheck → Task 1, 3, 4. *Aan de bouwer*: origin-bron gekozen (fetch + `git show`), tijdbestand `last-pack-check`, helper `packBehind`/`minorOf`, teksten in Task 2, fetch niet gedeeld.
- **Typeconsistentie:** `packBehind`, `packTargetOf`, `packIssueText`, `packBehindMarker`, `packTargetMarker`, `originManifestVersion` en `proposePackUpgrades` heten overal gelijk.
- **Aanname om te controleren in Task 3:** `CreateIssue` geeft het issuenummer terug voor `AddToBoard`; zo niet, zoek het via `FindByMarker`.
