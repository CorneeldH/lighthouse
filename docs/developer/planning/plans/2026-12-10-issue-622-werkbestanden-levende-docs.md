# Werkbestanden en levende docs Implementatieplan (#622)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Spec en plan worden gitignored werkbestanden met het issue als archief, en `write-pr` toetst per geraakte area dat het levende doc in de PR is bijgewerkt.

**Architecture:** Eerst de schrijvers en lezers van artefacten zonder commit (`post-artefact`, reviewrecords, pusher, dispatcher), dan `lighthouse architecture affected` met de Docs-rij, dan de skills en `init`-defaults die ze aanzetten, dan de eenmalige omzettingen (bewijslinks, `AGENTS.md`). De defaults in de binary veranderen niet: pas `init --upgrade` zet een repo over.

**Tech Stack:** Go (cobra, yaml.v3), pack-skills (Markdown), `lighthouse.toml`.

**Spec:** [`../specs/2026-12-10-issue-622-werkbestanden-levende-docs-design.md`](../specs/2026-12-10-issue-622-werkbestanden-levende-docs-design.md)

## Global Constraints

- Defaults van `paths.specs` en `paths.plans` in `internal/config` en `internal/repoconfig` blijven `docs/developer/planning/{specs,plans}`; alleen `init --upgrade` zet `paths.specs = ".lighthouse/work/specs"` en `paths.plans = ".lighthouse/work/plans"` en de `.gitignore`-regel `.lighthouse/work/`. Een bestaande `paths.*` wordt niet overschreven.
- Werkbestand of gevolgd bestand beslist `git check-ignore`, niet de map. Gevolgd: oud gedrag (commit-eis, push, `commit` in metadata, sums via `git show`).
- Alleen comments van een auteur die door `dispatch.Trust` komt (`[dispatch] answer_permissions`) tellen in elke ketenlezer (`fetch`, dispatcher, pusher).
- De pusher leest nooit een bestand in de worktree van een run.
- Naamvorm blijft `<datum>-issue-<n>-<slug>[-design].md`. Artefacthash = eerste 12 hextekens van sha256 (`protocol.ArtefactHash`).
- Skills in het Engels, artefacten in het Nederlands, code/comments/tests Engels (`code_language = "en"`).
- Na elke wijziging onder `pack/`: `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null`, installed copies committen; CI eist `No changes.`
- Voor elke commit: `lighthouse imports check` en `[test_gate] command`; `lighthouse direction check` en `lighthouse architecture check` blijven groen. Nooit `--no-verify`.
- Verboden literal `developer/planning/` blijft verboden in skilltekst (`internal/packcontract/review_test.go`).
- Een fragment in `changelog.d/`; het noemt dat de minimale binary-versie voor ketens met werkbestanden de release van deze PR is, ook voor nodes (het nieuwe `File`-veld in het relocate-verzoek: een oudere node geeft 422 en de start wordt `start_failed`).
- `docs/developer/planning/` wordt niet verwijderd en niets weigert er een commit: dat is het slot-issue.

## Review Focus

- `architecture affected` met een diff die alleen `changelog.d/` raakt: exit 0, geen area geraakt. Test in Task 5.
- PR die alleen `pack/core/skills/write-pr/…` wijzigt: area `core` moet geraakt zijn (anders stil groen). Test in Task 5.
- Lege diff (HEAD = merge-base) zonder `--commit`: exit 2, nooit 0. Test in Task 5.
- Comment van een onvertrouwde auteur met `version: 99`: niet gekozen door `fetch`, dispatcher of pusher; genoemd in de uitvoer. Tests in Task 3 en 8.
- Twee ketens van dezelfde soort in het issue zonder `--file`: exit 1 met de namen. Test in Task 3.
- Bestaand werkbestand met andere hash bij `fetch`: niet overschreven, exit 1 met `artefact:`-regel. Test in Task 3.
- Oud comment mét `commit` blijft parseerbaar en geldig. Test in Task 1.

---

### Task 1: `commit` optioneel in artefact-metadata

**Files:**
- Modify: `internal/protocol/artefact.go` (`ArtefactMeta`, `ParseArtefactMeta`, `RenderArtefactAt` met de kopregel op regel 348-351)
- Test: `internal/protocol/artefact_test.go`

**Interfaces:**
- Produces: `ArtefactMeta.Commit string` mag leeg zijn; render laat het veld weg en de kopregel noemt de bestandsnaam zonder bloblink. Parse accepteert comments met én zonder `commit`.

- [ ] **Step 1: Failing tests** `TestArtefactMetaWithoutCommitParses`, `TestArtefactMetaWithCommitStillParses` (oud comment uit bestaande fixtures), `TestRenderWithoutCommitHasNoBlobLink` (kopregel bevat `file`, geen `/blob/`).
- [ ] **Step 2: Run** `go test ./internal/protocol -run Artefact -v`; verwacht FAIL (metadata onbruikbaar zonder commit).
- [ ] **Step 3: Implement** de validatie van `commit` versoepelen tot optioneel en de kopregel vertakken op `Commit == ""`.
- [ ] **Step 4: Run** dezelfde tests plus `go test ./internal/protocol`; PASS (ook `legacy_twins_test.go`).
- [ ] **Step 5: Commit** `feat(protocol): commit is optioneel in artefact-metadata (#622)`

### Task 2: `post-artefact` voor een werkbestand

**Files:**
- Modify: `internal/postartefact/postartefact.go` (`run`, `committedSHA`, `ensureCommitOnForge`, `commitKnown`, `unchangedMeta`, `resolveFile`/`dirs`)
- Test: `internal/postartefact/postartefact_test.go`

**Interfaces:**
- Consumes: Task 1.
- Produces: `run` vertakt op `p.ignored(top, file) bool` (`git check-ignore -q -- <file>`). Genegeerd: geen `committedSHA`, geen `ensureCommitOnForge`, geen push, `Commit` leeg. Gevolgd: ongewijzigd. Beide mappen (`paths.*` en oude default) geldig; soort volgt uit de map. `commitKnown` blijft in `ensureCommitOnForge` voor een gevolgd bestand; alleen de aanroep in `unchangedMeta` (stap 5) vervalt, zodat stap 5 alleen de hash vergelijkt, voor elke versie.

- [ ] **Step 1: Failing tests**: `TestWorkFileIsPostedWithoutCommit` (genegeerd, niet-gecommit bestand → versie 1 gepost, `Commit` leeg, geen git-push-aanroep); `TestTrackedFileKeepsCommitBehaviour`; `TestUnchangedHashIsNotReposted` zonder `commitKnown`; `TestTrackedFileStillPushesUnknownCommit` (gevolgd bestand, commit onbekend op de forge → push zoals voorheen); `TestTrackedFileInOldDirStillAccepted`.
- [ ] **Step 2: Run** `go test ./internal/postartefact -v`; FAIL.
- [ ] **Step 3: Implement** `func (p *poster) ignored(top, file string) bool` en de vertakking in `run`; alleen de aanroep van `commitKnown` in `unchangedMeta` verwijderen (`ensureCommitOnForge` houdt hem).
- [ ] **Step 4: Run** `go test ./internal/postartefact`; PASS.
- [ ] **Step 5: Commit** `feat(postartefact): werkbestand posten zonder commit of push (#622)`

### Task 3: `post-artefact fetch` en de vertrouwde-ketenlezer

**Files:**
- Modify: `internal/protocol/artefact.go` (inverse van `RenderArtefactAt`: `ArtefactContent(parts)` haalt markering, kopregel en lege regel weg en voegt de delen samen)
- Create: `internal/postartefact/chain.go` (ketenlezer), `internal/postartefact/fetch.go`
- Modify: `internal/cli/postartefact.go` (subcommando `fetch`)
- Test: `internal/postartefact/fetch_test.go`

**Interfaces:**
- Produces (hergebruikt door Task 7 en 8):
  - `trust` komt uit `hostconfig.LoadDispatch` (`answer_permissions`, default admin/maintain) en `dispatch.Trust` (roept `forge.Role` aan); `Env` krijgt een veld `Trust func(login string) (bool, error)` dat de CLI zo vult. Faalt `forge.Role` voor een auteur (geen rechten om rollen te lezen), dan geldt die auteur als onvertrouwd en staat hij in `Skipped` met de reden; nooit stilzwijgend ongefilterd.
  - `type Chain struct{ Kind, File string; Version int; Content []byte; Hash string; Skipped []string }`
  - `func Chains(ctx context.Context, f forge.Forge, nr int, kind string, trust func(login string) (bool, error)) ([]Chain, error)` — nieuwste *complete* versie per keten (soort + bestand), `Content` herbouwd met `protocol.ArtefactContent`; een keten waarvan de herbouwde bytes niet naar `meta.Hash` hashen geldt niet als complete versie; comments van onvertrouwde auteurs overgeslagen en in `Skipped` genoemd.
  - `func Fetch(ctx context.Context, env Env, nr int, kind, file string) (string, error)` — schrijft onder `paths.specs`/`paths.plans`; `file == ""` met meer dan één keten → exit 1 met de namen; bestaand bestand met andere hash → niet overschreven, exit 1 met `artefact:`-regel.
- CLI: `lighthouse post-artefact fetch <nr> --kind spec|plan [--file <naam>]` (subcommando, keuze van de bouwer vastgelegd).

- [ ] **Step 1: Failing tests**: `TestChainsSkipsUntrustedHigherVersion` (versie 99 van onvertrouwde auteur, nieuwste vertrouwde gekozen, `Skipped` noemt de auteur); `TestChainsLatestCompleteOnly` (versie met ontbrekend deel telt niet); `TestFetchTwoChainsNeedsFile` (exit 1, namen in uitvoer); `TestFetchDoesNotOverwriteDifferentHash`; `TestFetchWritesFileNamedFromMetadata`; `TestArtefactRoundTripHashesToMetaHash` (render → splits → `ArtefactContent` → hash gelijk, ook met en zonder afsluitende newline); `TestChainsRejectsHashMismatch`; `TestFetchRoleFailureSkipsAuthor`.
- [ ] **Step 2: Run** `go test ./internal/postartefact -run 'Chains|Fetch' -v`; FAIL.
- [ ] **Step 3: Implement** `Chains` met `protocol.CurrentArtefact` per keten; `Fetch` roept `Chains` aan en schrijft atomair.
- [ ] **Step 4: Run** `go test ./internal/postartefact ./internal/cli -run 'Artefact|Fetch'`; PASS.
- [ ] **Step 5: Commit** `feat(postartefact): fetch zet een keten terug als werkbestand (#622)`

### Task 4: `architecture`-front matter krijgt `affects: false`

**Files:**
- Modify: `internal/architecture/doc.go` (`PathEntry.Affects bool` default true; `pathEntry` leest en valideert de toegestane sleutels, rond regel 160-173)
- Modify: `docs/architecture/meta.md` (`affects: false` op `changelog.d/` en `docs/developer/`), `docs/architecture/packs.md` (op `tests/pack/`)
- Test: `internal/architecture/doc_test.go`

**Interfaces:**
- Produces: `PathEntry{Path, Summary string; Line int; Affects bool}`; ontbrekende sleutel = `true`.

- [ ] **Step 1: Failing tests** `TestPathEntryAffectsDefaultsTrue`, `TestPathEntryAffectsFalseParses`, `TestUnknownKeyStillRejected`.
- [ ] **Step 2: Run** `go test ./internal/architecture -v`; FAIL.
- [ ] **Step 3: Implement** parsing; voeg in `meta.md` en `packs.md` de entries toe als ze ontbreken (dat de `paths:`-entry bestaat, controleert `architecture check`; draai `go run ./cmd/lighthouse architecture check`).
- [ ] **Step 4: Run** tests plus `architecture check`; PASS.
- [ ] **Step 5: Commit** `feat(architecture): affects: false op een paths-entry (#622)`

### Task 5: `lighthouse architecture affected`

**Files:**
- Create: `internal/architecture/affected.go`, `internal/architecture/affected_test.go`
- Modify: `internal/cli/architecture.go` (subcommando)

**Interfaces:**
- Consumes: Task 4, `ReadDocs`.
- Produces: `type AreaStatus struct{ Area, DocPath string; Touched bool }`; `func Affected(root string, cfg Config, changed []string, except []string) ([]AreaStatus, error)` (puur, toewijzing via `packages:`, `skills:`, `paths:` prefix-semantiek, `Affects == false` slaat over; bestand zonder area telt niet; een area in `except` valt uit de uitvoer en exitcode); `func ChangedFiles(root, defaultBranch, commit string) ([]string, error)` (diff `HEAD` tegen merge-base met `origin/<default>`, of de bestanden van `--commit`; lege lijst → error `empty diff`).
- CLI: `lighthouse architecture affected [--commit <sha>] [--except <area>]...`; regel per area `<area> <pad> touched|untouched`; exit 0/1/2; zonder `[paths] architecture`: `off`, exit 0 (hergebruik `architectureConfig`).

- [ ] **Step 1: Failing tests**: `TestAffectedSkillsAndPathsCount` (alleen `pack/core/skills/write-pr/SKILL.md` → `core` geraakt); `TestAffectedChangelogOnlyPlusCoreWithDocExits0`; `TestAffectedUntouchedExits1`; `TestAffectedExceptDropsArea`; `TestAffectedEmptyDiffExits2`; `TestAffectedOffWithoutArchitecturePath`; `TestAffectedCommitFlagUsesThatCommit` (git-fixture met `gitenv_test.go`).
- [ ] **Step 2: Run** `go test ./internal/architecture ./internal/cli -run Affected -v`; FAIL.
- [ ] **Step 3: Implement** zoals in Interfaces; toewijzing hergebruikt de eigenaarslogica van `check.go`.
- [ ] **Step 4: Run** tests, dan `go run ./cmd/lighthouse architecture affected` in deze worktree (verwacht exit 1 of 0, niet 2) en noteer welke gevolgde bestanden onder geen area vallen (`tests/`, `e2e/`, `cmd/`, `.claude/`); voeg alleen een `paths:`-entry toe waar dat een echte verantwoordelijkheid dekt.
- [ ] **Step 5: Commit** `feat(architecture): architecture affected leidt geraakte areas uit de diff af (#622)`

### Task 6: Evidence-allowlist

**Files:**
- Modify: `internal/evidence/allowlist.go`, `tests/pack/fixtures/evidence/allowlist.json`
- Test: `internal/evidence/*_test.go`

**Interfaces:**
- Consumes: Task 5. Produces: `lighthouse architecture affected` toegestaan zonder argumenten, met `--commit <sha>` en met `--except <area>` (herhaalbaar), en niet met andere opties.

- [ ] **Step 1: Failing tests**: de drie vormen zijn toegestaan; `architecture affected --bogus` is geweigerd met `option \`--bogus\` is not in the allowlist`.
- [ ] **Step 2: Run** `go test ./internal/evidence ./tests/pack/... -run Allowlist -v`; FAIL.
- [ ] **Step 3: Implement** de allowlist-entry volgens het patroon van `checkLighthouse` en de `forgeRead`-tabel (`internal/evidence/allowlist.go:541-563`); `allowlist.json` verandert alleen als de `Allowlist`-map verandert.
- [ ] **Step 4: Run** `go test ./internal/evidence`; PASS.
- [ ] **Step 5: Commit** `feat(evidence): architecture affected op de allowlist (#622)`

### Task 7: Reviewrecords zonder commit

**Files:**
- Modify: `internal/review/record.go` (`Start`, `setDocSums`, `write`), `internal/review/index.go` (`planFile`), `internal/review/openpoints.go`
- Test: `internal/review/*_test.go`

**Interfaces:**
- Produces: voor een genegeerd document: `Start` eist geen commit; `reviewed_sha`/`final_sha` = `HEAD` van de branch; `attempt.json` bevat `<kind>_sha256_reviewed` en de artefacthash uit de bytes van ronde 1; elke ronde legt de artefacthash van `round-<n>.snapshot.md` vast; `write` neemt `_sha256_final` en `specs[].sha256` uit het werkbestand en kopieert het naar `<recordmap>/<kind>.md`; `planFile` leest daar als het niet in git staat. Gevolgd document: ongewijzigd. `openpoints.go` zoekt eerst onder `paths.*`, dan de oude map.

- [ ] **Step 1: Failing tests**: `TestStartIgnoredDocNeedsNoCommit`; `TestStartTrackedDocStillNeedsCommit`; `TestRoundRecordsSnapshotArtefactHash`; `TestWriteCopiesWorkFileIntoRecordDir`; `TestPlanFileReadsRecordCopy`; `TestFinalSumDiffersWhenTextChangedAfterRound1`; `TestOpenPointsFallsBackToOldDir`.
- [ ] **Step 2: Run** `go test ./internal/review -v`; FAIL.
- [ ] **Step 3: Implement** de vertakking op `git check-ignore` (zelfde helper als Task 2: verplaats naar een gedeeld package alleen als beide hem nodig hebben, anders dupliceren vermijden via `internal/gitpath` als dat bestaat).
- [ ] **Step 4: Run** `go test ./internal/review ./internal/telemetry/...`; PASS.
- [ ] **Step 5: Commit** `feat(review): reviewrecords zonder commit voor werkbestanden (#622)`

### Task 8: Pusher leest spec en plan uit het issue

**Files:**
- Modify: `internal/pusher/pusher.go` (`intentDocs`), `internal/pusher/intent.go`
- Test: `internal/pusher/intent_test.go`

**Interfaces:**
- Consumes: `postartefact.Chains` (Task 3) met `dispatch.Trust`. Produces: `intentDocs` geeft de nieuwste complete versie van elke spec- en planketen uit het issue als `[]IntentDoc` (data, nooit uitgevoerd); een bestand onder de oude map in de branch-commit blijft een bron; geen van beide → de intent-review draait zonder en zegt dat in zijn uitvoer.

- [ ] **Step 1: Failing tests**: `TestIntentDocsFromIssueChain`; `TestIntentDocsIgnoresUntrustedAuthor`; `TestIntentDocsAllChainsIncluded`; `TestIntentDocsOldDirInCommitStillSource`; `TestIntentDocsNoneSaysSo`; `TestIntentDocsNeverReadsWorktreeFile`.
- [ ] **Step 2: Run** `go test ./internal/pusher -run Intent -v`; FAIL.
- [ ] **Step 3: Implement** zoals in Interfaces.
- [ ] **Step 4: Run** `go test ./internal/pusher`; PASS.
- [ ] **Step 5: Commit** `feat(pusher): intent-review leest spec en plan uit het issue (#622)`

### Task 9: Dispatcher zet het werkbestand terug vóór de start

**Files:**
- Modify: `internal/dispatch/relocate.go`, `internal/dispatch/apply.go` (`claimStart`/relocate-pad roept `EnsureWorkFile` aan; `dispatch.Env` krijgt `Trust` en de `paths` van de repo), `internal/workplace/workplace.go` (`Relocator.Relocate` krijgt een `*workplace.File`-parameter; het type `workplace.File{Name string; Content []byte}` staat in `internal/workplace` omdat `nodeapi` al `workplace` importeert, en het relocate-verzoek in `nodeapi` hergebruikt het), `internal/nodeapi` (optioneel veld `workplace.File` in het relocate-verzoek), `internal/nodeserve` (schrijft het bestand als het ontbreekt, vóór `Relocate`), `internal/workplace/kennforge/nodeclient.go` (geeft `File` door)
- Test: `internal/dispatch/relocate_test.go`, `internal/nodeserve/*_test.go`

**Interfaces:**
- Consumes: `postartefact.Chains` met `Trust`. Produces: `func EnsureWorkFile(ctx, f forge.Forge, trust *Trust, nr int, handoffPath, worktree string, paths config.Paths) (*workplace.File, error)` — valt het pad onder `paths.specs`/`paths.plans`, haalt de keten met de bestandsnaam van het pad (`--file`-gedrag), schrijft lokaal als het ontbreekt, geeft bij een node de `File` terug voor het verzoek; geen vertrouwde keten → fout die `start_failed` wordt. `Relocate` laat een pad dat al onder de worktree ligt ongecontroleerd door, maar `EnsureWorkFile` draait ervoor.

- [ ] **Step 1: Failing tests**: `TestEnsureWorkFileWritesMissingFileLocally`; `TestEnsureWorkFileKeepsExisting`; `TestEnsureWorkFilePicksChainByFileName`; `TestEnsureWorkFileUntrustedOnlyFails`; `TestNodeRelocateWritesFileBeforeRelocate`; `TestEnsureWorkFileIgnoresNonPlanningPath`; `TestApplierStartCallsEnsureWorkFile` (start met ontbrekend werkbestand: lokaal geschreven, of bij een node `File` in het relocate-verzoek; start zonder vertrouwde keten → `start_failed`).
- [ ] **Step 2: Run** `go test ./internal/dispatch ./internal/nodeserve ./internal/nodeapi -v`; FAIL.
- [ ] **Step 3: Implement** zoals in Interfaces, en in `kennforge` het veld doorgeven.
- [ ] **Step 4: Run** dezelfde packages; PASS.
- [ ] **Step 5: Commit** `feat(dispatch): werkbestand terugzetten in een verse worktree (#622)`

### Task 10: Overige lezers van de oude paden

**Files:**
- Modify: `internal/telemetry/collect/plan.go` (`findWrittenPlan`: recordkopie → `paths.*` → oude plekken), `internal/kpi/startissue.go` en `docs/site/data/config.json` (KPI `paths` telt `Write`-aanroepen in het transcript op een pad onder `paths.*` als goed, zoals `worktree-first`), `internal/cli/tick_versions.go` (`versionSpec` → link naar het issue)
- Test: `internal/telemetry/collect/plan_test.go`, `internal/kpi/startissue_test.go`, `internal/cli/tick_versions_test.go`

- [ ] **Step 1: Failing tests**: `TestFindWrittenPlanPrefersRecordCopy`; `TestKPIPathsCountsWriteOnWorkPath`; `TestVersionSpecLinksIssue`.
- [ ] **Step 2: Run** `go test ./internal/telemetry/collect ./internal/kpi ./internal/cli -v`; FAIL.
- [ ] **Step 3: Implement**; fixtures met oude gecommitte paden blijven staan.
- [ ] **Step 4: Run** dezelfde packages; PASS.
- [ ] **Step 5: Commit** `feat(telemetry): lees het werkbestand op het nieuwe pad (#622)`

### Task 11: `init` zet de werkplek aan

**Files:**
- Modify: `internal/initcmd/initcmd.go` (rond regel 879), `internal/initcmd/gitignore.go`
- Test: `internal/initcmd/*_test.go`

**Interfaces:**
- Produces: `init --upgrade` schrijft in één run de regel `/.lighthouse/work/` (via `ensureGitignore`), `paths.specs`/`paths.plans` in `lighthouse.toml` zonder de rest te raken, en een bestaande waarde blijft staan.

- [ ] **Step 1: Failing tests**: `TestInitSetsWorkPathsAndIgnoreRule`; `TestInitKeepsExistingPathsValues`; `TestInitIsIdempotent`; `TestInitLeavesRestOfLighthouseDirTracked` (`git check-ignore` zegt nee voor `.lighthouse/headings.toml`).
- [ ] **Step 2: Run** `go test ./internal/initcmd -v`; FAIL.
- [ ] **Step 3: Implement** door het patroon van `worktreeIgnoreRule` te volgen voor een vaste regel.
- [ ] **Step 4: Run** `go test ./internal/initcmd`; PASS.
- [ ] **Step 5: Commit** `feat(init): werkbestand-regel en paths.* bij init --upgrade (#622)`

### Task 12: Skills

**Files:**
- Modify: `pack/core/skills/{write-handoff,write-pr}/SKILL.md` en van `{review-spec,review-plan,start-issue,close-issue}` beide varianten (`agents/SKILL.md` en `claude/SKILL.md`), plus hun referentiebestanden, tabel van toegestane Evidence-commando's in `write-pr` en `close-issue`
- Test: `internal/packcontract/*_test.go`, `tests/pack/`

**Interfaces:**
- Consumes: Tasks 2, 3, 5, 6.

- [ ] **Step 1: Failing test** in `internal/packcontract`: elke SKILL.md-variant van de zes skills noemt `git check-ignore -q`; `write-pr` noemt `lighthouse architecture affected` en `--except`; `close-issue` noemt `--commit` voor de `Docs`-rij; `start-issue` noemt `post-artefact fetch`; geen skill bevat `developer/planning/`.
- [ ] **Step 2: Run** `go test ./internal/packcontract -v`; FAIL.
- [ ] **Step 3: Edit de skills** volgens spec *Skills* en *Docs-rij*: review-skills vertakken op `git check-ignore` (genegeerd: geen commit, na elke ronde `post-artefact`; gevolgd: "commit eerst" blijft); `write-handoff` post zonder commit voor een werkbestand; `start-issue` haalt in stap 3 het werkbestand op en wijst `writing-plans` aan op een taak "Docs bijwerken"; `write-pr` zoekt de documenten voor `pr-open-points` niet meer met `git diff … -- '<paths.specs>/*.md'` (een genegeerd bestand staat daar nooit in) maar noemt de bestanden onder `paths.specs` en `paths.plans` in de worktree met het deel `-issue-<n>-` in de naam (glob `*-issue-<n>-*.md`; de naam begint met de datum), gevolgde oude paden uit de diff erbij (packcontract-assertie op die tekst); `write-pr` V2: Docs-criterium (exit 0 / 1 → eigen `docs(architecture): …` commit / `--except` met reden in de AC-cel / 2 → `niet meetbaar`) en post vóór de PR de laatste versie van spec en plan; `close-issue` voegt per `Docs`-rij `--commit <squash-sha van die PR>` toe, behoudt `--except`, beoordeelt de reden, wijzigt zelf geen docs.
- [ ] **Step 4: Run** `go test ./internal/packcontract ./tests/pack/...`; PASS.
- [ ] **Step 5: Dogfood** de upgrade-opdracht uit *Global Constraints*; commit de geïnstalleerde kopieën, `lighthouse.toml` en `.gitignore` samen met de skills: `feat(skills): werkbestanden en Docs-rij in de ketenskills (#622)`

### Task 13: Bewijslinks in de richtingsdocs

**Files:**
- Modify: `docs/developer/strategie.md`, `docs/developer/uitgangspunten.md`, `docs/developer/areas/*.md`; `internal/direction` indien `direction check` een link naar `planning/` bevinding moet maken
- Test: `internal/direction/*_test.go`, plus de wegwerp-helper (`tools/` of scriptmap in de scratchpad, niet in de repo)

**Interfaces:**
- Produces: omzetting per spec *Bewijslinks*: `issue-<n>` → issue-URL; zonder nummer → PR uit `git log --diff-filter=A` (laatste `(#n)`, via forge als PR bevestigd, anders issue `n`, anders commit); anker valt weg, linktekst blijft.

- [ ] **Step 1: Tel** met `grep -o "planning/[a-z]*/[^) ]*" docs/developer/strategie.md docs/developer/uitgangspunten.md docs/developer/areas/*.md | wc -l` (126 bij het plan) en leg het aantal vast.
- [ ] **Step 2: Failing test** op de helper met drie voorbeelden (met issuenummer, zonder nummer, met anker).
- [ ] **Step 3: Implement** de helper, draai hem, controleer met `grep -rE '\]\([^)]*planning/' docs/developer/strategie.md docs/developer/uitgangspunten.md docs/developer/areas` dat niets overblijft (de links zijn relatief, `planning/…` of `../planning/…`; `developer/planning` komt er niet in voor).
- [ ] **Step 4: Run** `go run ./cmd/lighthouse direction check`; groen (twee-bewijslinkeis blijft gehaald).
- [ ] **Step 5: Commit** (los te reviewen) `docs(direction): bewijslinks wijzen naar issue of PR (#622)`

### Task 14: Docs bijwerken, `AGENTS.md`, changelog

**Files:**
- Modify: `AGENTS.md` (regel *Planning documents* uit de spec, letterlijk), `docs/architecture/meta.md` (stroom werkbestand → issue-comment → area-doc), `docs/architecture/core.md` (`post-artefact`, reviewrecords, `architecture affected`, Docs-rij), `docs/architecture/dispatcher.md` (werkbestand terugzetten, pusher-bron), `docs/architecture/init.md` (nieuwe schrijfacties), `docs/architecture/product.md` (de subcommando's `post-artefact fetch` en `architecture affected` in `internal/cli`; anders staat `product` als ongeraakt in Step 3), elk met een *Invariants*-regel (vertrouwde auteurs; pusher leest geen worktree-bestand) en *Rejected approaches* (de afgewezen opties uit de spec); `changelog.d/<fragment>.md`

- [ ] **Step 1: Write** de wijzigingen; `meta` geldt als de Task-"Docs bijwerken" van dit plan.
- [ ] **Step 2: Run** `go run ./cmd/lighthouse architecture generate && go run ./cmd/lighthouse architecture check`; groen.
- [ ] **Step 3: Run** `go run ./cmd/lighthouse architecture affected`; exit 0.
- [ ] **Step 4: Commit** `docs(architecture): werkbestanden en levende docs (#622)`

### Task 15: Vervolgissues en body van #622

**Files:** geen; acties op de forge.

- [ ] **Step 1:** Maak met `/lighthouse-write-issue` op milestone 24 acht area-issues (`core`, `dispatcher`, `init`, `meta`, `packs`, `product`, `server`, `usage`) en één slot-issue dat door de acht wordt geblokkeerd, met de tekst uit spec *Vervolgissues*.
- [ ] **Step 2:** Pas de body van #622 aan: AC 7 en de regel over een commit onder `docs/developer/planning/` verhuizen naar het slot-issue, met een link.
- [ ] **Step 3:** Controleer met `gh issue list --milestone 24` dat negen issues staan en de blokkades kloppen.

---

## Self-review

- **Dekking:** werkbestanden/defaults (T11, 12), `post-artefact` zonder commit + `fetch` + vertrouwen (T1–3), overgang twee mappen (T2, 7, 8, 10), reviewrecords (T7), pusher (T8), controller (T9), skills (T12), `affected` + `affects: false` (T4–5), Docs-rij + allowlist (T6, 12), bewijslinks (T13), `AGENTS.md`/`meta.md` (T14), vervolgissues (T15), lezers van oude paden (T10).
- **Volgorde** volgt *Open voor het plan*: schrijvers eerst, dan defaults en skills; T11 en T12 staan pas ná de code die ze aanzet, zodat geen tussenstand een gitignored bestand probeert te posten. Bewijslinks als eigen commit.
- **Typeconsistentie:** `Chains`/`Chain` uit T3 gebruikt in T8 en T9; `PathEntry.Affects` uit T4 in T5.
