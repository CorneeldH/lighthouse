# Oude reviewrecords aan trajecten koppelen — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** `review-index` koppelt oude reviewrecords zonder `trajectory`-veld eenduidig aan een traject (repo + issue), herstelt de relink-fout, vult de plangrootte van oude trajecten, en toont per reden de ongekoppelde runs in de dekking.

**Architectuur:** De afleiding (`derive`) komt als eigen functie in `internal/review` en wordt alleen door `indexChain` aangeroepen; `Trace` blijft ongewijzigd. Eén migratie voegt `linked_by` toe en verruimt de `CHECK` op `unlinked_reason`. `indexChain` beslist per record of run-rij en finding-rijen actueel zijn (hash + koppeling), en schrijft opnieuw als de koppeling verschilt.

**Tech Stack:** Go, SQLite (`internal/store/migrations`), cobra (`internal/cli`), `git` via `review.Git`.

**Spec:** [`../specs/2026-12-06-issue-574-oude-reviewrecords-koppelen-design.md`](../specs/2026-12-06-issue-574-oude-reviewrecords-koppelen-design.md)

## Global Constraints

- Code, namen, commentaar, testnamen in `internal/**`, `cmd/**`: Engels. Docs, commitberichten: Nederlands; changelog-fragment: Engels (`docs/releasing.md`).
- Atomaire commits, Conventional Commits (`feat(review): …`); geen `--no-verify`.
- Voor elke commit: `[test_gate] command` uit `lighthouse.toml` én `lighthouse imports check`.
- Originele `record.json`-bestanden worden nooit geschreven; de indexer leest alleen.
- `Trace`, `internal/review/compare/select.go` en `internal/telemetry/collect/reviews.go` blijven ongewijzigd qua gedrag.
- `source` blijft `plan-review-record` (`review.IndexSource`); geen tweede opslag.
- `unlinked_reason` ∈ `no_trajectory`, `no_repos`, `no_repo`, `no_issue`, `issue_conflict`.
- `linked_by`: `record`, of `<issuebron>+<repobron>` met issuebron ∈ `chain_key`, `issue_spec`, `commit_subject` en repobron ∈ `reviewed_sha`, `plan_path`.
- Kopregel-scan: de `#<n>` in de eerste 15 regels van het bestand op de toevoegcommit.
- Alleen `origin/<default branch>` (`repoconfig.Repo.DefaultBranch`, default `main`) voor de commit-onderwerp-bron.
- `Cohorts()` blijft ongewijzigd.

## Review Focus

1. Run-rij met gelijke hash maar nieuwe afleiding (de relink-fout zelf): rij wordt herschreven, niet overgeslagen → test in Task 3.
2. Finding verhuist of verdwijnt mee als de afleiding van zijn record verandert (traject → reden): findings weg, run blijft ongekoppeld → Task 3.
3. Geen bediende repos: bestaande koppeling blijft staan, ook bij gewijzigde hash (repo/issue uit opgeslagen traject) → Task 3.
4. Absoluut `plan`/`spec`-pad: doet niet mee in repo stap 2 en issue stap 2 → Task 2.
5. Een mislukte `git`-aanroep (kapotte clone, geen `origin/main`) mag nooit een gok of een crash worden: uitkomst `no_repo`/`no_issue` → Task 2.

---

### Task 1: Migratie 0019 en opslaglaag

**Files:**
- Create: `internal/store/migrations/0019_review_links.sql`
- Modify: `internal/telemetry/record_review_run.go`, `internal/telemetry/record.go` (`FindingRecord`, `recordFindingTx`), `internal/telemetry/tx.go`
- Test: `internal/store/migrate_test.go`, `internal/telemetry/record_review_run_test.go`, `internal/telemetry/record_test.go`

**Interfaces:**
- Consumes: bestaande `ReviewRunRecord`, `FindingRecord`, `Tx`.
- Produces:
  - `ReviewRunRecord.LinkedBy string` (leeg → NULL) en `ReviewRunRecord.UnlinkedReason string` (gebruikt als `Issue == 0`; leeg → `no_trajectory`).
  - `FindingRecord.LinkedBy string` (leeg → NULL).
  - `recordFindingTx` UPDATE zet ook `trajectory_id` en `linked_by`.
  - `telemetry.ReviewRunLink(ctx, db *sql.DB, source, sourceID string) (RunLink, bool, error)` met `type RunLink struct{ Sum, LinkedBy, Reason string; TrajectoryID int64 }` (`Reason` leeg als gekoppeld, `LinkedBy` leeg als NULL).
  - `telemetry.FindingLink(ctx, db, source, sourceID string) (FindingLinkRow, bool, error)` met `type FindingLinkRow struct{ Sum, LinkedBy string; TrajectoryID int64 }`.
  - `(*Tx).DeleteFindingsOf(ctx, source, prefix string) (int64, error)`: verwijdert alle findings van `source` met `source_id` onder `prefix` (substr-vergelijking, geen LIKE).
  - `(*Tx).TrajectoryPlan(ctx, repo string, issue int) (hasTasks bool, ok bool, err error)`: of het traject bestaat en `plan_tasks IS NOT NULL`.
  - Bestaande rij in `review_runs` met `no_trajectory` blijft geldig.

- [ ] **Step 1: Failende migratietest** in `internal/store/migrate_test.go`: `TestMigration0019ReviewLinks`. Open store; assert kolommen `review_runs.linked_by` en `findings.linked_by` bestaan (`pragma_table_info`); insert met `unlinked_reason` in elk van de vijf toegestane waarden slaagt, `'bogus'` faalt; een insert zonder traject en zonder reden faalt nog (CHECK `(trajectory_id IS NULL) = (unlinked_reason IS NOT NULL)`). Tweede test `TestMigration0019KeepsRows`: migreer tot 0018 (`embeddedUpTo`), insert een gekoppelde en een `no_trajectory`-rij, migreer naar 0019, assert beide rijen en hun `id`s bewaard, UNIQUE (source, source_id) en index `review_runs_trajectory` bestaan.
- [ ] **Step 2:** `go test ./internal/store -run 'TestMigration0019' -v` → FAIL (geen kolom).
- [ ] **Step 3: `0019_review_links.sql`**: `ALTER TABLE findings ADD COLUMN linked_by TEXT;` en `review_runs` opnieuw opbouwen (`review_runs_new` met alle kolommen van 0014 + 0016 incl. `assignment`-CHECKs, nieuwe `linked_by TEXT`, nieuwe `CHECK` op `unlinked_reason`; kopieer rijen met `INSERT … SELECT` met behoud van `id`; `DROP TABLE review_runs; ALTER TABLE review_runs_new RENAME TO review_runs;` en `CREATE INDEX review_runs_trajectory` opnieuw). Patroon: `0013_deployment.sql`. Controleer de volledige kolomlijst met een Go-test die op een gemigreerde test-db `pragma_table_info('review_runs')` vergelijkt met de verwachte kolommen (de `sqlite3`-CLI is er niet).
- [ ] **Step 4:** testen uit step 1 → PASS; draai ook `go test ./internal/store`.
- [ ] **Step 5: Failende telemetrytests**: in `record_review_run_test.go` `TestRecordReviewRunLinkedByAndReason` (Issue 0 + `UnlinkedReason: "no_issue"` → rij heeft die reden en `linked_by`; lege reden → `no_trajectory`; tweede aanbod met Issue>0 en `LinkedBy: "chain_key+reviewed_sha"` zet `trajectory_id`, wist de reden, zet `linked_by`; en andersom wist `trajectory_id`). In `record_test.go` `TestRecordFindingUpdateMovesTrajectory` (zelfde origin, ander issue → `trajectory_id` en `linked_by` volgen) en `TestDeleteFindingsOfPrefix` (`_`/`%` in prefix zijn geen wildcards; andere source blijft). `TestReviewRunLinkAndFindingLink` voor de twee lezers.
- [ ] **Step 6:** `go test ./internal/telemetry -run 'LinkedBy|MovesTrajectory|DeleteFindingsOf|Link' -v` → FAIL.
- [ ] **Step 7: Implementeer** de producten uit het Interfaces-blok. `recordReviewRunTx` schrijft `unlinked_reason` en `linked_by` in INSERT en UPDATE; `validate` accepteert alleen de vijf redenen. `recordFindingTx` UPDATE uitbreiden met `trajectory_id = ?, linked_by = ?`. `FindingSum`/`ReviewRunSum` blijven bestaan.
- [ ] **Step 8:** `go test ./internal/telemetry ./internal/store` → PASS.
- [ ] **Step 9: Commit** `feat(telemetry): linked_by en precieze reden voor ongekoppelde reviewruns (#574)`.

### Task 2: De afleiding (`derive`)

**Files:**
- Create: `internal/review/derive.go`
- Test: `internal/review/derive_test.go`

**Interfaces:**
- Consumes: `ServedRepo`, `hasCommit` (package-var), `Git` (`record.go`), `chainIssueRe` (`trace.go`).
- Produces:
  - `type ServedRepo` krijgt een extra veld `DefaultBranch string` (leeg → `main`); `servedRepos` in `internal/cli/reviewindex.go` vult het uit `l.Repo.DefaultBranch`.
  - `type Derivation struct { Trajectory Trajectory; Repo ServedRepo; LinkedBy string; Reason string }` (`Repo` geeft `Dir` en `DefaultBranch` aan de vulling van Task 4); `Reason != ""` ⇒ ongekoppeld (en `Trajectory` leeg), anders gekoppeld.
  - `var derive = func(in deriveInput, repos []ServedRepo) Derivation` met `type deriveInput struct { Kind, ChainKey, ReviewedSHA, DocPath string; IssueSpec *int }` (`DocPath` is `plan` of `spec` uit het record, leeg bij geen).
  - Package-vars voor tests: `var pathInHistory = func(dir, path string) bool` (`git log --all --format=%H -n1 -- <path>` niet leeg) en `var addCommit = func(dir, defaultBranch, path string) (subject, headNumbers string, ok bool)` (zoekt de oudste add-commit via `git log --first-parent --diff-filter=A --reverse --format='%H %s' origin/<default> -- <path>`, eerste regel; `headNumbers` = de `#<n>`-nummers uit de eerste 15 regels van `git show <commit>:<path>`).
  - Hulp: `var subjectIssueRe = regexp.MustCompile(`\(#(\d+)\) \(#\d+\)$`)`.

- [ ] **Step 1: Failende tabeltest** `TestDerive` (nep `hasCommit`, `pathInHistory`, `addCommit`), met deze gevallen en verwachte `Derivation`:
  - `chain_key` `issue-12-x`, sha in één clone → `{repo, 12}`, `chain_key+reviewed_sha`.
  - `chain_key` zonder issue, `issue_spec` 7 → `issue_spec+reviewed_sha`.
  - `chain_key` 12 en `issue_spec` 13 → `issue_conflict`.
  - Twee verschillende `issue-<n>` in `chain_key` → `issue_conflict`; `issue-5bar` telt niet.
  - Sha in twee clones → `no_repo`; sha in geen clone, pad in één historie → repo via `plan_path`; pad in twee historieën → `no_repo`.
  - Absoluut `DocPath` (`/abs/plan.md`) en sha onbekend → `no_repo`, en geen aanroep van `pathInHistory`/`addCommit` (teller in de nep).
  - Geen issue in record, onderwerp `… (#574) (#650)` → issue 574, `commit_subject+plan_path` (of `…+reviewed_sha`); kop noemt `#574` → ok; kop noemt alleen `#999` → `issue_conflict`; kop noemt niets → ok; onderwerp zonder `(#a) (#b)`-staart → `no_issue`; `addCommit` ok=false → `no_issue`.
  - Issue uit `chain_key` bepaald → `addCommit` wordt niet geroepen (kruiscontrole alleen bij geraadpleegde bronnen).
  - `repos` leeg → `no_repos`.
  - Default branch uit `ServedRepo.DefaultBranch` komt door in de `addCommit`-aanroep (leeg → `main`).
- [ ] **Step 2:** `go test ./internal/review -run TestDerive -v` → FAIL (undefined).
- [ ] **Step 3: Implementeer** `derive` en de package-vars in `internal/review/derive.go` volgens spec §2: eerst repo (stap 1 sha, stap 2 pad, anders `no_repo`), dan issue (stap 1 `chain_key` en `issue_spec`, gelijk of `issue_conflict`; stap 2 commit-onderwerp met kopcontrole; anders `no_issue`). Hergebruik de `chain_key`-parse van `Trace` door die in een kleine ongeëxporteerde hulp `chainIssue(chainKey string) (n int, conflict bool)` te trekken die `Trace` óók gebruikt (gedrag van `Trace` ongewijzigd; `trace_test.go` blijft groen). Git-fouten → `ok=false`/`false`, nooit panic.
- [ ] **Step 4:** `go test ./internal/review -run 'TestDerive|TestTrace' -v` → PASS.
- [ ] **Step 5: Integratietest met echte git** `TestDeriveWithRealGit`: temp-repo met bare `origin`, een plan toegevoegd via squash-commit met onderwerp `docs: plan (#574) (#650)` op `origin/main`; `derive` geeft issue 574 via `commit_subject`. (Gebruik `gitenv_test.go` voor een schone git-omgeving.)
- [ ] **Step 6:** `go test ./internal/review` → PASS.
- [ ] **Step 7: Commit** `feat(review): oude reviewrecords aan repo en issue afleiden (#574)`.

### Task 3: `indexChain` met relink, behoud en kostenregels

**Files:**
- Modify: `internal/review/index.go`, `internal/cli/reviewindex.go`, `internal/cli/planreviewrecord.go`
- Test: `internal/review/index_test.go`, `internal/cli/reviewindex_test.go`

**Interfaces:**
- Consumes: `derive`/`Derivation` (Task 2), `ReviewRunLink`, `FindingLink`, `DeleteFindingsOf`, `LinkedBy`/`UnlinkedReason` (Task 1).
- Produces:
  - `func IndexRecords(ctx, db, dataRoot string, now func() time.Time, repos []ServedRepo, opts IndexOptions) (IndexResult, error)` met `type IndexOptions struct{ WriteRoute bool }`. `WriteRoute` is `true` vanuit `indexAfterWrite`, `false` vanuit `review-index`; `indexDataRoot(ctx, db, writeRoute bool)`.
  - `review-index` drukt `indexed: new=%d updated=%d unchanged=%d removed=%d runs=%d`.

- [ ] **Step 1: Failende tests** in `index_test.go` (nep `hasCommit`/`derive`-vars uit Task 2), elk met hun eigen assert op `review_runs`/`findings`-rijen:
  - `TestIndexRelinksRunWithSameHash`: run 1 zonder repos (`no_repos`, geen findings); run 2 met repos waar het record te koppelen is, **zelfde bestand** → run-rij gekoppeld, `linked_by` gezet, findings aanwezig, `res.Runs == 1`.
  - `TestIndexLinkedRowsStayWithoutRepos`: eerst gekoppeld; daarna `repos == nil` met gewijzigde hash → rij blijft gekoppeld, findings bijgewerkt op het opgeslagen traject; zelfde hash → niets verandert.
  - `TestIndexDerivationChangeRemovesFindings`: gekoppeld, daarna geeft de afleiding `issue_conflict` → findings van het record weg (`res.Removed`), run blijft met reden en `finding_count`.
  - `TestIndexFindingMovesWithRecord`: afleiding geeft ander issue → finding-rijen krijgen nieuw `trajectory_id`/`linked_by`, geen duplicaten.
  - `TestIndexSecondRunChangesNothing`: twee runs achter elkaar; tweede heeft `New=Updated=Removed=Runs=0`.
  - `TestIndexUnlinkedRederivedOnReviewIndex`: ongekoppelde rij (`no_issue`) met dezelfde hash wordt bij `WriteRoute=false` opnieuw afgeleid (teller op `derive`-nep = 1) en nu gekoppeld; bij `WriteRoute=true` met `no_issue` blijft de rij, 0 aanroepen; bij `WriteRoute=true` met `no_trajectory`/`no_repos` wél opnieuw afgeleid.
  - `TestIndexLinkedSameHashSkipsDerivation`: gekoppelde rij met `linked_by` en dezelfde hash → 0 aanroepen op beide routes.
  - `TestIndexRecordWithTrajectoryFieldIsRecordLinkedBy`: `linked_by = record`, geen afleiding.
  - `TestIndexNoSkipLineForDerivedRecord`: de `skipped`-regel "no trajectory in the record" verschijnt alleen als het record ongekoppeld blijft; de tekst noemt de reden.
- [ ] **Step 2:** `go test ./internal/review -run 'TestIndex' -v` → FAIL.
  Pas ook de bestaande tests aan die het oude gedrag vastleggen: `index_test.go:273` en `:597` (`no_trajectory` → `no_repos` bij `repos == nil`, `no_repo` bij een dubbelzinnige sha), `:594` (skip-tekst), en alle `IndexRecords(ctx, db, root, fixedNow, nil)`-aanroepen voor de nieuwe parameter.
- [ ] **Step 3: Pas `indexChain` aan** volgens spec §1 en §2 (kostenregels): bepaal `Derivation` (record-trajectory → `record`; anders uit de opgeslagen `RunLink` volgens de drie kostenregels; anders `derive`; `no_repos` bij lege `repos` én geen opgeslagen koppeling; bij lege `repos` en wél opgeslagen koppeling: neem repo en issue van het opgeslagen traject, `linked_by` ongewijzigd). `runCurrent` = hash én (trajectory_id, reden, `linked_by`) gelijk aan de afleiding. Een finding is actueel bij gelijke hash, traject en `linked_by` (`FindingLink`). Bij een reden: `DeleteFindingsOf(source, keep)` in dezelfde transactie, behalve bij `no_repos`. `res.Runs++` alleen bij herschreven rij. Voor het opgeslagen traject: laat `RunLink` ook `Repo` en `Issue` teruggeven (join op `trajectories`) en pas Task 1's `RunLink` daarvoor aan.
- [ ] **Step 4:** `go test ./internal/review` → PASS.
- [ ] **Step 5: CLI**: voeg `IndexOptions` toe aan `indexDataRoot`; `indexAfterWrite` geeft `true`; `review-index` print `runs=`. Zet `ServedRepo.DefaultBranch` in `servedRepos`. Test in `reviewindex_test.go`: `TestReviewIndexPrintsRuns` (eerste run `runs=1`, tweede `new=0 updated=0 unchanged=… removed=0 runs=0`); pas bestaande verwachte uitvoer aan.
- [ ] **Step 6:** `go test ./internal/cli ./internal/review` → PASS.
- [ ] **Step 7: Commit** `fix(review): relink van reviewruns en findings als de afleiding verandert (#574)`.

### Task 4: Plangrootte van oude trajecten

**Files:**
- Move: `CountPlanTasks` (en `taskHeadingRe`, `fenceRe`) van `internal/telemetry/collect/plan.go` naar `internal/telemetry/plantasks.go`; test mee naar `internal/telemetry/plantasks_test.go`.
- Modify: `internal/telemetry/collect/process.go` (roept `telemetry.CountPlanTasks` aan), `internal/review/index.go`
- Test: `internal/review/index_test.go`

**Interfaces:**
- Consumes: `(*Tx).TrajectoryPlan`, `(*Tx).SetPlan`, `Derivation` (Tasks 1–3).
- Produces: `telemetry.CountPlanTasks(markdown string) int` (zelfde gedrag); `var planFile = func(dir, finalSHA, defaultBranch, path string) (text string, ok bool)` in `internal/review` (probeert `git show <final_sha>:<path>`, dan `git show origin/<default>:<path>`); `final_sha` uit het record (`final_sha`-veld; voeg toe aan `doc`).

- [ ] **Step 1:** verplaats `CountPlanTasks` en zijn test; `go build ./... && go test ./internal/telemetry/...` → PASS (gedrag ongewijzigd).
- [ ] **Step 2: Failende tests** in `index_test.go` (nep `planFile`): `TestIndexFillsPlanTasks` (plan-record, `linked_by` ≠ `record`, traject zonder `plan_tasks` → `plan_tasks` en `plan_path` gezet); `TestIndexNeverOverwritesPlanTasks` (bestaande waarde uit collect blijft); `TestIndexSpecFillsNothing`; `TestIndexRecordLinkedFillsNothing` (`linked_by = record`); `TestIndexPlanFallbackToOriginDefault` (`final_sha` onbekend → tweede bron); `TestIndexFailedFillNotRetriedOnLinkedRow` (`planFile` ok=false: de rij is gekoppeld met dezelfde hash, dus de afleiding en daarmee de vulling slaan over: tweede aanroep 0 pogingen op `WriteRoute=true` én `false`; een nieuwe poging komt pas bij een herafleiding, bv. gewijzigde hash). Een afwezige repo-clone of ontbrekend pad is geen fout: vulling slaat over.
- [ ] **Step 3:** `go test ./internal/review -run PlanTasks -v` → FAIL.
- [ ] **Step 4: Implementeer** de vulling in `indexChain` na een echt gedraaide afleiding (niet bij een behouden koppeling of `record`), in dezelfde transactie via `tx.TrajectoryPlan` en `tx.SetPlan`.
- [ ] **Step 5:** `go test ./internal/review ./internal/telemetry/...` → PASS.
- [ ] **Step 6: Commit** `feat(review): plangrootte van oude trajecten uit het vastgelegde plan (#574)`.

### Task 5: Dekking per reden

**Files:**
- Modify: `internal/telemetry/report/coverage.go`
- Test: `internal/telemetry/report/coverage_test.go`

**Interfaces:**
- Produces: `reviewRunUnlinkedReasons = []struct{ value, reason string }` voor de vijf redenen; Coverage-sleutels `review_runs_unlinked_<reden>`, altijd aanwezig (ook 0), vervangt `review_runs_unlinked`.

- [ ] **Step 1: Pas `coverage_test.go` aan** (failend): `wantCount` per reden (`no_trajectory` 2 → verdeel fixture over redenen); `TestCoverageListsEveryReviewRunReasonEvenAtZero`; onder repo-filter dragen de regels `noteReviewRunsNoRepo` en de notitie dat ongekoppelde reviews de groep *zonder* kunnen vervuilen (§6); de oude sleutel `review_runs_unlinked` bestaat niet meer.
- [ ] **Step 2:** `go test ./internal/telemetry/report -run Coverage -v` → FAIL.
- [ ] **Step 3: Implementeer** naar voorbeeld van `sessionUnlinkedReasons`; leesbare Engelse redenen (bijv. `review records without a trajectory: no issue found`). Zoek andere verwijzingen met `grep -rn review_runs_unlinked` (web/UI, docs) en werk ze bij.
- [ ] **Step 4:** `go test ./internal/telemetry/... ./internal/web/...` → PASS.
- [ ] **Step 5: Commit** `feat(telemetry): dekking toont ongekoppelde reviewruns per reden (#574)`.

### Task 6: `review-index --dry-run`

**Files:**
- Modify: `internal/review/index.go` (of nieuw `internal/review/inventory.go`), `internal/cli/reviewindex.go`
- Test: `internal/review/inventory_test.go`, `internal/cli/reviewindex_test.go`

**Interfaces:**
- Consumes: `derive`, `NewestRecordPath`, `ServedRepo`.
- Produces: `func Inventory(dataRoot string, repos []ServedRepo, w io.Writer) error` — leest alleen; opent geen database; flag `--dry-run` op `review-index` roept dit aan en doet niets anders (geen `--ledger` in combinatie → usage-fout, exit 2).

- [ ] **Step 1: Failende tests**: `TestInventoryLines` (fixture met een record met `trajectory`, een afgeleid record, een ongekoppeld; verwacht exact `plan/<chain>/<attempt> schema=4 → CorneeldH/x#12 (chain_key+reviewed_sha)` en `spec/<chain>/<attempt> schema=5 → ongekoppeld: no_issue`); `TestInventoryTable` (aantallen per soort × `schema_version` × uitkomst, plus regels voor oudere attempts, attempts zonder `record.json`, en `SDD-ledgers: 0 (niet bewaard)`); `TestInventoryWritesNothing` (geen DB-bestand ontstaat; datamap onveranderd); CLI-test `TestReviewIndexDryRun` en `TestReviewIndexDryRunWithLedgerIsUsageError`.
- [ ] **Step 2:** `go test ./internal/review ./internal/cli -run 'Inventory|DryRun' -v` → FAIL.
- [ ] **Step 3: Implementeer** `Inventory` met dezelfde `derive`-aanroep als de indexer (geen kostenregels, geen opgeslagen koppelingen); `--dry-run` slaat `store.OpenShared` over.
- [ ] **Step 4:** `go test ./internal/review ./internal/cli` → PASS.
- [ ] **Step 5: Commit** `feat(review): review-index --dry-run drukt de inventaris (#574)`.

### Task 7: Docs, changelog en dogfood

**Files:**
- Modify: `docs/review-index.md`, `docs/telemetry-ui.md`
- Create: `changelog.d/review-oude-records-koppelen.md`

- [ ] **Step 1:** Werk `docs/review-index.md` bij: sectie *Traject herleiden* (repo stap 1–3, issue stap 1–3, kopcontrole, `linked_by`-waarden, de vijf redenen), kostenregels, `--dry-run` en `runs=<n>` in de uitvoerregel, plangrootte (§5), dat `no_trajectory` alleen nog bestaande rijen is tot de eerste indexrun. Werk `docs/telemetry-ui.md` bij: dekkingsregels per reden en de §6-notitie (startpunt verschuift; *met* reikt verder terug dan *zonder*).
- [ ] **Step 2:** Fragment `changelog.d/review-oude-records-koppelen.md` met frontmatter `type: added`, Engelse tekst (zo eist `docs/releasing.md` het; dit wijkt af van de Nederlandse docs), naar het formaat van `changelog.d/fix-milestone-todo-regel.md`.
- [ ] **Step 3: Dogfood**: `go run ./cmd/lighthouse init --upgrade`; verwacht `No changes.` (of commit de installatiekopie als het `pack/` raakt; hier niet).
- [ ] **Step 4:** volledige verificatie: `[test_gate] command` uit `lighthouse.toml`, `lighthouse imports check`, `go vet ./...`, `go test -race ./internal/review/... ./internal/telemetry/... ./internal/store/... ./internal/cli/...` → alles groen.
- [ ] **Step 5: Commit** `docs(review): oude reviewrecords koppelen, dry-run en dekking per reden (#574)`.

### Task 8: Eenmalige run op de host (na de merge, niet in de PR)

Geen codewijziging; uitvoerder is de gebruiker of een volgende run na de merge.

- [ ] Eerst `git fetch origin` in elke bediende clone en controleer dat `origin/<default branch>` het nieuwste squash-commit bevat; stop anders. Daarna `lighthouse review-index --dry-run` → inventaris telt 240 records.
- [ ] `lighthouse review-index` twee keer; de tweede drukt `new=0 updated=0 unchanged=<n> removed=0 runs=0`.
- [ ] Controle: `review_runs` met gekoppelde findings maar zonder traject = 0; meer dan 40 gekoppelde trajecten met `plan_tasks`.
- [ ] Comment op #574 met per onderdeel: gekoppelde runs, hoe vaak iets gevonden, hoe vaak overgenomen (`decision`), per plangrootteklasse waar `plan_tasks` bekend is, gemarkeerd als correlatie; cijfers uit de aggregaten van `internal/telemetry/report`, niet uit losse SQL.

## Zelfreview

- Spec §1 → Task 1 + 3; §2 → Task 2 + 3; §3 → Task 1; §4 → Task 5; §5 → Task 4; §6 → Task 5 (notitie, `Cohorts` ongewijzigd); §7 → Task 6; §8 → Task 3 (`runs=`) + Task 8; docs/changelog → Task 7.
- Typen: `Derivation`, `RunLink`, `IndexOptions`, `planFile` worden in één taak gedefinieerd en daarna alleen gebruikt. Task 3 breidt `RunLink` uit met `Repo` en `Issue`; de uitvoerder past Task 1's definitie daarvoor aan in dezelfde commit-reeks.
