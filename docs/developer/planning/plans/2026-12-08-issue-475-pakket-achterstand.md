# Pakketachterstand meldt een upgrade-issue (#475) Implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** De tick meldt per repo van `[dispatch] repos` met één rollend issue dat het pakket (`.lighthouse/manifest.toml`) minstens een minor achterloopt op de binary, en `/lighthouse-upgrade` werkt in een controller-run zonder vraag aan de mens.

**Architectuur:** Een nieuwe staartstap `proposePackUpgrades` in `runTickTail`, naast `proposeVersionChanges`, met hetzelfde ritme-patroon (tijdbestand per uur). De pakketversie komt uit `git show origin/<default>:.lighthouse/manifest.toml`. Een kleine helper vergelijkt op `major.minor`. Het afwijzingssignaal staat in drie machineregels van de issue-body (`pack-behind`, `pack-from`, `pack-target`), niet in een sluitreden: `forge.Item` blijft ongewijzigd. De skill `upgrade` krijgt een controller-modus; het skillcontract pint die.

**Tech Stack:** Go (`internal/cli`, `internal/manifest`, `internal/pins`, `internal/protocol`, `internal/packcontract`), skilltekst in `pack/core/skills/upgrade/{claude,agents}/SKILL.md`, docs in Markdown.

**Spec:** [2026-12-07-issue-475-pakket-achterstand-design.md](../specs/2026-12-07-issue-475-pakket-achterstand-design.md)

## Global Constraints

- Drempel: binary minstens één minor verder dan het manifest; vergelijk op `major.minor` zonder `v`; alleen-patch telt niet; prerelease-binary `v0.29.0-rc.1` telt als `0.29`.
- `version.String()` is `dev`: stap doet niets en schrijft geen logregel. Manifest `dev`, ontbrekend, zonder `version` of onparseerbaar: één logregel per repo, geen issue, geen `failed`, andere repos gaan door.
- Een repo zonder forge in `ticked` is wél een mislukking: logregel en `failed`, andere repos gaan door.
- Pakketversie van de default branch van origin (`git fetch origin <default>`, `git show origin/<default>:.lighthouse/manifest.toml`), nooit de werkboom.
- Ritme: hooguit eens per uur, tijdbestand ook na een mislukte kijk.
- Drie machineregels in de body, in deze volgorde: `<!-- lighthouse-pack-behind -->`, `<!-- lighthouse-pack-from: v0.9.0 -->`, `<!-- lighthouse-pack-target: v0.22.0 -->`. `FindByMarker` zoekt op de eerste (volledige regel tot en met ` -->`) en levert ook PR's: filter op `!IsPR`; van de open issues telt het hoogste nummer. `from` = manifestversie bij het aanmaken, verandert nooit; `target` = binaryversie en schuift mee.
- Open issue met lagere doelversie (op `major.minor`) dan de binary: `EditIssue` met nieuwe titel en body (versieregels en `target`; de criteriasectie en `from` blijven). Anders geen schrijfcall.
- Geen open issue: elk gesloten issue (`!IsPR`, welke sluitreden ook) met de marker houdt een nieuw issue tegen als manifest-minor op origin niet hoger is dan de `from`-minor ervan én binary-minor niet hoger dan de `target`-minor ervan. Ontbreekt `from` of `target` op zo'n issue, dan houdt het niets tegen.
- Nieuw issue (`CreateIssue`) → `AddToBoard` → `SetStatus(…, "To do")` (nooit `Controller`), geen labels, geen milestone. Mislukt het bord: issue blijft, logregel, `failed`, geen reparatie.
- Criteria in het issue noemen geen versie; er zijn er drie: manifest op hogere minor dan `from`, testgate groen (of niet ingesteld, en dat staat in de PR), `lighthouse check-instructions` groen. Geen criterium voor `No changes.`. Kop via `protocol.Heading("acceptance_criteria", repo.Language)`.
- Taal van issuetekst: `[project] language` (`nl`, anders Engels), zoals `versionIssueText`.
- De tick pusht niets, draait geen `init --upgrade`, merget niet. De run merget ook niet; de dispatcher merget de groene PR zoals voor elk issue op `Controller`.
- Code, namen, commentaar en tests in het Engels (`code_language = "en"` voor `internal/**`, `pack/**`); artefacten (docs, commits, issueteksten) in het Nederlands. Skill-/hooktekst in `pack/` is Engels.
- Dogfood: een wijziging onder `pack/` draait ook `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null` en commit de installed copy; CI eist `No changes.`
- Voor elke commit: `lighthouse imports check` naast `[test_gate] command`. Nooit `--no-verify`. Elke PR krijgt een fragment in `changelog.d/`.

## Review Focus

- Werkboom van `repo.Dir` loopt achter op origin na de merge van de upgrade-PR: mag geen nieuw issue geven (Task 3).
- `fetch` faalt (offline, geen origin): logregel, `failed`, geen issue, andere repos gaan door (Task 3).
- Marker `v0.2.0` is prefix van `v0.22.0`: marker en `from`/`target` volledig matchen tot ` -->` (Task 2/3).
- Een PR met de marker, of twee open markerissues (handwerk): PR telt niet, hoogste nummer wint (Task 3).
- Gesloten issue zonder `from`/`target` (handwerk): houdt niets tegen, geen paniek (Task 3).
- Open issue bijwerken laat aangevinkte criteria en `from` staan (Task 2/3).

---

### Task 1: Vergelijkhelper op `major.minor`

**Files:**
- Create: `internal/cli/tick_packbehind.go`
- Test: `internal/cli/tick_packbehind_test.go`

**Interfaces:**
- Produces: `func minorOf(v string) (pins.Version, error)` — strip `v`, `pins.ParseVersion`, geeft `Major.Minor` met `Patch=0`, zonder `Pre`/`Build`. `func packBehind(manifestVersion, binaryVersion string) (behind bool, err error)` — `dev` aan een kant geeft `false, nil`; onparseerbaar geeft een fout; anders `minorOf(binary).Compare(minorOf(manifest)) > 0`.

- [ ] **Step 1: Schrijf de falende tabeltest `TestPackBehind`** met rijen (manifest, binary, behind): `v0.9.0,v0.22.0,true`; `v0.22.0,v0.22.0,false`; `v0.22.0,v0.22.3,false`; `v0.22.0,v0.23.0-rc.1,true`; `dev,v0.22.0,false`; `v0.22.0,dev,false`; `v0.23.0,v0.22.0,false`; `v0.9.0,v1.0.0,true`; `nonsense,v0.22.0` geeft err != nil.
- [ ] **Step 2: Draai** `go test ./internal/cli -run TestPackBehind -v`. Verwacht: FAIL (`undefined: packBehind`).
- [ ] **Step 3: Implementeer** `minorOf` en `packBehind` in `internal/cli/tick_packbehind.go`.
- [ ] **Step 4: Draai** dezelfde test. Verwacht: PASS.
- [ ] **Step 5: Commit** `feat(tick): vergelijk pakket- en binaryversie op major.minor (#475)`.

### Task 2: Tekst en machineregels van het issue

**Files:**
- Modify: `internal/cli/tick_packbehind.go`
- Test: `internal/cli/tick_packbehind_test.go`

**Interfaces:**
- Consumes: `minorOf` (Task 1).
- Produces: `const packBehindMarker = "<!-- lighthouse-pack-behind -->"`. `func packFromMarker(v string) string` en `func packTargetMarker(v string) string` — `"<!-- lighthouse-pack-from: v0.9.0 -->"` / `"<!-- lighthouse-pack-target: v0.22.0 -->"`, versie altijd met `v`. `func packMarkerValue(body, name string) (string, bool)` — `name` is `from` of `target`; leest de waarde uit de regel, matcht tot en met ` -->`; `false` zonder regel. `func packIssueText(language, headingAC, from, target string) (title, body string)` — titel en body per spec *Tekst*; `headingAC` komt van de aanroeper, in de body als `### <headingAC>`. `func packRefresh(language, headingAC, body, target string) (title, newBody string)` — werkt een bestaande body bij naar doelversie `target`: titel opnieuw met `from` uit de body en `target`; de tekst vóór de criteriakop en de machineregels worden opnieuw geschreven (`from` blijft), de criteriasectie (van de kop tot de eerste machineregel) blijft letterlijk; ontbreekt de kop, dan wordt alleen de `target`-regel vervangen.

- [ ] **Step 1: Schrijf falende tests.** `TestPackIssueTextNL`: titel `Pakket loopt achter: v0.9.0 → v0.22.0`; body bevat beide versies, de zin over een oud pakket zonder controller-modus (`lighthouse init --upgrade` zelf draaien), `### <headingAC>`, `Controller`, `/lighthouse-upgrade`, `packBehindMarker`, `packFromMarker("v0.9.0")`, `packTargetMarker("v0.22.0")` in die volgorde, en de criteriasectie (vanaf de kop tot de eerste machineregel) bevat geen `v0.` en geen `0.22`; precies drie checkboxes. `TestPackIssueTextEN`: titel `Pack is behind: v0.9.0 → v0.22.0`. `TestPackMarkerValue`: leest `from` en `target`; `v0.2.0` in een regel `target: v0.22.0` wordt niet als prefix gevonden; `ok=false` zonder regel. `TestPackRefreshKeepsCriteriaAndFrom`: body van `packIssueText` met een aangevinkt criterium (`- [x]`), `packRefresh(…, "v0.23.0")` geeft titel `… v0.9.0 → v0.23.0`, de criteriasectie byte-gelijk, `from` ongewijzigd, `target` `v0.23.0`. `TestPackRefreshWithoutHeading`: handwerk-body zonder criteriakop met alleen de `target`-regel: alleen die regel en de titel veranderen.
- [ ] **Step 2: Draai** `go test ./internal/cli -run 'PackIssueText|PackMarkerValue|PackRefresh' -v`. Verwacht: FAIL.
- [ ] **Step 3: Implementeer** de functies. Body bevat: beide versies; één zin dat skills uit de repo komen, met een link naar de release notes van beide versies (`https://github.com/CorneeldH/lighthouse/releases/tag/<tag>`, tag met `v`); de vervolgstap (sleep naar `Controller`, of draai `/lighthouse-upgrade`/`lighthouse init --upgrade` zelf), met de aantekening dat een repo met een oud pakket de controller-modus van `/lighthouse-upgrade` (of de skill zelf) nog niet heeft: dan draait de mens `/lighthouse-upgrade` of `lighthouse init --upgrade` zelf in plaats van het issue naar `Controller` te slepen (de `from`-grens van die aantekening wordt niet gepind; de zin is tekst, geen controle); de drie criteria als checkboxes zonder versie (het eerste: `.lighthouse/manifest.toml` staat op een hogere minor dan de `from` in de machineregel); de drie machineregels aan het eind.
- [ ] **Step 4: Draai** dezelfde tests. Verwacht: PASS.
- [ ] **Step 5: Commit** `feat(tick): tekst en machineregels van het pakketachterstand-issue (#475)`.

### Task 3: Staartstap `proposePackUpgrades`

**Files:**
- Modify: `internal/manifest/manifest.go` (nieuwe `ParseVersion`, test in `internal/manifest/manifest_test.go`), `internal/cli/tick_packbehind.go`, `internal/cli/tick.go` (`tickEnv.BinaryVersion func() string`, nil is `version.String`; aanroep in `runTickTail`)
- Test: `internal/cli/tick_packbehind_test.go`

**Interfaces:**
- Consumes: `packBehind`, `minorOf`, `packMarkerValue`, `packIssueText`, `packRefresh`, `packBehindMarker` (Task 1–2); `readTimeFile`, `workplace.WriteFileAtomic`, `collect.StateDir`, `env.runner()`, `env.now()` zoals in `proposeVersionChanges`; `forge.Forge` (`FindByMarker`, `EditIssue`, `CreateIssue`, `AddToBoard`, `SetStatus`).
- Produces: `func proposePackUpgrades(ctx context.Context, env tickEnv, repos []repoconfig.Repo, ticked map[string]forge.Forge, errOut io.Writer) (failed bool)`; `const lastPackCheckFile = "last-pack-check"` (onder `<state>/telemetry`). `func originManifestVersion(ctx context.Context, run workplace.Runner, dir, defaultBranch string) (string, error)`: `git -C dir fetch origin <default>`, dan `git -C dir show origin/<default>:.lighthouse/manifest.toml`, daarvan wordt alleen het bovenste veld `version` gedecodeerd, met een nieuwe `manifest.ParseVersion([]byte) (string, error)` (een minimale struct met `toml.Decode`; géén `Undecoded`-controle, geen unitvalidatie, `Read` blijft ongewijzigd): een oud manifest met een onbekende sleutel of een niet meer geldig unitpad levert dus toch zijn versie. Geen manifest, onparseerbare TOML of lege `version` geeft een leesbare fout. `git fetch` en `git show` controleren beide `code != 0` (`workplace.Runner` geeft een niet-nul exitcode zonder `error`); een niet-nul `fetch` is een fetch-fout (sentinel `errFetchOrigin`, via `errors.Is`) die `failed` zet, een niet-nul `show` is "manifest ontbreekt" en slaat alleen over. Het fetchen wordt niet gedeeld met een andere tickstap.

Gedrag per repo (volgorde): geen forge in `ticked` → logregel + `failed`; versie ophalen faalt of `dev`/onparseerbaar → logregel, verder, geen `failed` — behalve een mislukte `fetch`, die wél `failed` zet; niet achter → niets; `FindByMarker(packBehindMarker)`, `IsPR` eruit; open issues: hoogste nummer, doelversie (`packMarkerValue(…,"target")`) op minor lager dan binary → `EditIssue` met `packRefresh`, anders niets; geen open: gesloten issues volgens de Global Constraints → niets; anders `CreateIssue`, `AddToBoard`, `SetStatus(…, "To do")`. De stap start met een `dev`-binary zonder logregel en zonder tijdbestand.

- [ ] **Step 1: Schrijf falende tests** met de fakes van `tick_versions_test.go` (`newProposeFixture`, `srv`, `f.now`) en `env.BinaryVersion`; `newProposeFixture` krijgt voor deze tests een `Board` met `status_options["To do"]`; een git-fixture (tijdelijke bare origin plus clone) of een `env.Run`-stub voor het manifest. Eén test per spec-regel *Tests → Staartstap*: `TestPackUpgradeCreatesIssue` (één `CreateIssue` met drie machineregels, `AddToBoard`, `SetStatus("To do")`); `TestPackUpgradeUpdatesLowerTarget` (titel en `target` bijgewerkt, aangevinkt criterium en `from` blijven, geen nieuw issue); `TestPackUpgradeSameTargetNoWrite`; `TestPackUpgradeClosedBlocks` (gesloten, geen sluitreden, manifest nog op `from`, `target` gelijk aan binary-minor: niets); `TestPackUpgradeClosedLowerTargetCreates`; `TestPackUpgradeClosedPartialUpgradeCreates` (manifest voorbij `from`, repo nog achter: nieuw issue); `TestPackUpgradeClosedWithoutMarkersBlocksNothing`; `TestPackUpgradeIgnoresPR` (PR met de marker telt niet); `TestPackUpgradeHighestOpenWins` (twee open markerissues: alleen het hoogste nummer wordt bijgewerkt); `TestPackUpgradeBodyCriteriaHaveNoVersion`; `TestPackUpgradeOncePerHour` (tweede tick binnen het uur: geen forge-call); `TestPackUpgradeSkipsBadManifest` (ontbreekt / `dev` / zonder `version` / onparseerbaar: logregel, geen `failed`, geen issue, tweede repo gaat door); `TestPackUpgradeOldStrictlyInvalidManifestStillCreates` (origin-manifest met een onbekende sleutel en een ongeldig unitpad maar `version = "0.9.0"`: toch een issue); in `internal/manifest/manifest_test.go` `TestParseVersionIgnoresInvalidUnits` met dezelfde invoer; `TestPackUpgradeFetchFails` (logregel, `failed`, andere repos gaan door); `TestPackUpgradeNoForgeFails`; `TestPackUpgradeReadsOriginNotWorktree` (werkboom `v0.9.0`, origin `v0.22.0`, binary `v0.22.0`: geen issue); `TestPackUpgradeDevBinaryIsSilent` (geen logregel, geen tijdbestand); `TestPackUpgradeBoardFailureKeepsIssue` (issue staat, `failed=true`, volgende kijk maakt geen tweede); `TestPackUpgradeIgnoresCwdLighthouseToml` (`t.Chdir(t.TempDir())`: kop komt uit `protocol.Heading`, niet uit de cwd); `TestRunTickTailProposesPackUpgrade` (`runTickTail` met `env.BinaryVersion` gezet: bewijst de bedrading; `version.String()` is `dev` in tests).
- [ ] **Step 2: Draai** `go test ./internal/cli -run TestPackUpgrade -v`. Verwacht: FAIL (`undefined: proposePackUpgrades`).
- [ ] **Step 3: Implementeer** `manifest.ParseVersion`, `originManifestVersion`, `proposePackUpgrades` en het veld `BinaryVersion`; roep in `runTickTail` na `proposeVersionChanges` aan met `loadedRepos(loaded)` en `g.ticked`; een `true` zet `failed`. Controleer dat `acceptance_criteria` in de ingebouwde headingtabel staat; zo niet, voeg hem daar toe. Controleer dat `CreateIssue` het nummer teruggeeft voor `AddToBoard`.
- [ ] **Step 4: Draai** `go test ./internal/cli ./internal/manifest -v` zonder `-run`, zodat ook `TestRunTickTailProposesPackUpgrade`, de Task 1/2-tests en de bestaande `TestPropose_*` meedraaien. Verwacht: PASS.
- [ ] **Step 5: Mutatiecheck.** Zet tijdelijk de drempel om naar vergelijking op patch, en laat de `from`-voorwaarde van de gesloten-issue-regel weg; elk moet minstens één test rood maken. Herstel daarna.
- [ ] **Step 6: Commit** `feat(tick): meld pakketachterstand als rollend issue (#475)`.

### Task 4: Controller-modus van `/lighthouse-upgrade`

**Files:**
- Modify: `pack/core/skills/upgrade/claude/SKILL.md`, `pack/core/skills/upgrade/agents/SKILL.md` (beide varianten gelijk, behalve de bestaande harnessverschillen)
- Modify: installed copy via `init --upgrade` (dogfood)
- Test: `internal/packcontract/upgrade_test.go`

**Interfaces:**
- Consumes: de stapindeling `### 1.` … `### 7.` van de skill en `upgradeStep(t, body, n)`.

- [ ] **Step 1: Schrijf falende test `TestUpgradeControllerMode`** (per variant, `variants(t, upgrade)`), met `wantAll` op de tekst van de sectie die begint met de kop-prefix `## Controller run` (`upgradeStep` knipt de stappen; de controllerregels staan in die aparte sectie): de herkenning `(issue #<nr>, controller-run)`; stap 2 zegt dat `lighthouse self-update` in die modus nooit voorgesteld wordt; elke stop eindigt in een handoff met de reden in het notitieveld en `next: /superpowers:executing-plans <nr>`; stap 2 stopt met die handoff als `B` op `major.minor` niet hoger is dan `M`, reden "the binary of the run is not newer than the package"; stap 5 `init --upgrade --yes` met `env -u GH_TOKEN -u GITHUB_TOKEN GH_CONFIG_DIR=$(mktemp -d)`; `refused:` is een stop; stap 7 `/lighthouse-write-pr` met `Refs #<nr>` en de `push-workflows`-handoff bij een diff op `.github/workflows/`. Classificatie: faalt als de controller-modus een van deze regels verliest.
- [ ] **Step 2: Draai** `go test ./internal/packcontract -run TestUpgradeControllerMode -v`. Verwacht: FAIL.
- [ ] **Step 3: Schrijf in beide SKILL.md's een sectie `## Controller run (only if present)`** (Engels; de kop en de herkenningsalinea noemen `[controller]` en "if present", anders keurt `TestOptionalStepsGuarded` (`internal/packcontract/skills_test.go:339`) haar af; volg `pack/core/skills/review-spec/claude/SKILL.md:48`), geplaatst vóór `## Workflow`, met de tabel van spec § 3: per stap wat in de controller-run afwijkt (stap 1 elke stop is een handoff met reden en `next: /superpowers:executing-plans <nr>`; stap 2 nooit `self-update`, werk met `B`, stop bij `B` ≤ `M` op minor, `B` tussen `M` en de doelversie van het issue is een deels-upgrade die de PR noemt; stap 3 release notes samengevat in de PR-body, een mislukte fetch staat daar en stopt niet; stap 4 de bestaande `issue-<nr>-…`-worktree; stap 5 diff lezen, `--yes` met token verborgen (plus `forge.token_env`); stap 6 rood is een stop; stap 7 commit, dan `/lighthouse-write-pr`). Verwijs naar de bestaande secties in plaats van ze te herhalen. Houd de interactieve stappen ongewijzigd, maar beperk in `## Non-negotiable` de twee regels over `self-update` na toestemming en `--yes` na instemming van de gebruiker tot de interactieve modus ("outside a controller run"), zodat ze de controller-modus niet tegenspreken.
- [ ] **Step 4: Draai** `go test ./internal/packcontract/... ./pack/...`. Verwacht: PASS.
- [ ] **Step 5: Dogfood.** Pas de installed copy toe met `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade --yes </dev/null` (zonder `--yes` en met lege stdin weigert `init` en schrijft niets: `internal/initcmd/initcmd.go:436`, `:159`); draai daarna dezelfde regel zonder `--yes`; verwacht exact `No changes.` Controleer met `lighthouse check-instructions`.
- [ ] **Step 6: Commit** `feat(pack): /lighthouse-upgrade in een controller-run (#475)`, inclusief de installed copy.

### Task 5: Documentatie en changelog

**Files:**
- Modify: `docs/tick.md` (nieuwe sectie `## Pakketachterstand` na `## Versiewissel`), `docs/releasing.md` (*Upgrading* stap 3)
- Create: `changelog.d/issue-475-een-repo-op-een-oude-pakketversie-krijgt.md` (Engels; de naam is `<branch>.md` volgens `docs/releasing.md`; bestaat er al een fragment van deze branch, schrijf dan niet een tweede)
- Modify (buiten de repo): milestone 23 en issue #475, zie Step 4

- [ ] **Step 1: Schrijf `## Pakketachterstand` in `docs/tick.md`**: ritme (eens per uur, tijdbestand `telemetry/last-pack-check`, ook na een mislukte kijk), bron van de versie (manifest op de default branch van origin, niet de werkboom), drempel (besluit 4 van de spec), het rollende issue met de drie machineregels, de regel voor gesloten issues (`from`/`target`, geen sluitreden), status `To do` en dat de mens het naar `Controller` sleept, dat de dispatcher de groene PR daarna merget, en dat de tick niets installeert of pusht. Relatieve links naar de spec.
- [ ] **Step 2: Pas `docs/releasing.md` *Upgrading* stap 3 aan**: de tick opent het issue; sleep het naar `Controller` of draai `/lighthouse-upgrade` zelf.
- [ ] **Step 3: Schrijf het fragment (zie Files)** met frontmatter `type: added` en één zin over het upgrade-issue van de tick en de controller-modus van `/lighthouse-upgrade`.
- [ ] **Step 4: Milestone en issue.** Pas milestone 23 aan (Risks-regel "#475 meldt alleen; de upgrade blijft die skill" wordt "#475 meldt met een issue; de upgrade blijft die skill, ook in een controller-run"; onder *Nog niet vastgelegd* de #475-vraag `→ #475` (tick); de No-Go "Geen automatische `init --upgrade` in een projectrepo" blijft, met de toevoeging dat de mens de run start door het issue naar `Controller` te slepen en de dispatcher daarna de groene PR merget) en plaats op #475 een comment dat het besluit van 2026-11-22 herzien is, met een link naar de spec, via `lighthouse forge`-subcommando's. Dit is buitenwaarts schrijven op de eigen repo en hoort bij het openen van de PR: de bouwer slaat deze stap over en zet hem als open punt in de handoff naar `/lighthouse-write-pr`, die het doet nadat de PR staat.
- [ ] **Step 5: Controleer** `go test ./...` (bevat de md-link-test) en `lighthouse imports check`. Verwacht: groen.
- [ ] **Step 6: Commit** `docs(tick): pakketachterstand-issue en upgrade in een controller-run (#475)`.

## Zelfreview

- **Spec-dekking:** § 1 staartstap → Task 3; § 2 issue, machineregels, bijwerken en tekst → Task 2–3; § 3 skill → Task 4; § 4 docs, milestone, comment → Task 5; *Tests* en mutatiecheck → Task 1, 3, 4. *Aan de bouwer*: origin-bron gekozen (fetch + `git show`), tijdbestand `last-pack-check`, helpers `packBehind`/`minorOf`, teksten in Task 2, fetch niet gedeeld.
- **Gekozen waar de spec open liet:** "doelversie lager dan binary" vergelijkt op `major.minor` (een patchrelease herschrijft het issue niet elk uur); gesloten issue zonder `from`/`target` houdt niets tegen; een mislukte `fetch` zet `failed`, een slecht manifest niet.
- **Typeconsistentie:** `packBehind`, `minorOf`, `packMarkerValue`, `packIssueText`, `packRefresh`, `packBehindMarker`, `packFromMarker`, `packTargetMarker`, `originManifestVersion` en `proposePackUpgrades` heten overal gelijk.
