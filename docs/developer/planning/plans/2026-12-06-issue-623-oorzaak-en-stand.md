# Fix-pr-prompt en Teruggegeven dragen oorzaak en stand (#623) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** De prompt van een fix-pr-start noemt de oorzaak en de eerdere fix-pr-runs, en een 🤖 Teruggegeven uit de run-uitkomsten toont naast de laatste tekst ook de laatste toolaanroep, de git-stand, de permissie en (bij het roborev-plafond) de terugkerende roborev-bevindingen.

**Architecture:** Decide blijft puur. De oorzaak staat in een nieuwe kolom `runs.cause` en komt via `c.history` in decide. Decide vult gestructureerde delen op `Action` (`Detail` wordt een struct); apply leest als enige de git-stand (zelf lokaal, een node via de uitgebreide `PathGit`) en rendert het blok in één functie in `internal/dispatch/detail.go`. De laatste toolaanroep komt uit `scanWork`, de roborev-rondes uit de PR-comments die gather al leest.

**Tech Stack:** Go (stdlib, huma voor `nodeserve`), SQLite-migraties, golden fixtures in `internal/dispatch/testdata/decide/`, headings in `pack/core/headings.toml`.

**Spec:** [2026-12-06-issue-623-oorzaak-en-stand-design.md](../specs/2026-12-06-issue-623-oorzaak-en-stand-design.md)

## Global Constraints

- Artefacten (docs, commits, changelog) in het Nederlands; namen, comments en docstrings onder `internal/**` in het Engels (`code_language = "en"`). Geen Nederlandse literals in Go: labels en "niet te lezen" komen uit de headings.
- De prompt eindigt op `(issue #<nr>, controller-run)`; het command blijft letterlijk op de eerste regel (`apply.go` doet `strings.Replace(a.Prompt, a.Command, command, 1)`).
- `cause`-formaat: `<headings-sleutel>` of `<headings-sleutel>: <argument>`. Alleen een fix-pr-claim zet het; elke andere claim laat het leeg. Een lege of onbekende sleutel geeft `oorzaak niet te lezen`; `protocol.Heading` paniekt bij een onbekende sleutel, dus zoek hem op zonder paniek.
- Grenzen: `detailMaxRunes` 300 (laatste tekst), `detailFieldRunes` 160 (elk ander veld, ook het `MergeError`-argument), `detailRoborevRunes` 600, `detailTotalRunes` 1500 (alle vier de constanten komen in Taak 3 in `detail.go`). Het totaal kort eerst roborev in, dan de laatste tekst. Eén-regel-velden hebben witruimte samengevoegd vóór ze worden begrensd. Constanten in `internal/dispatch/detail.go` (hernoemd uit `lasttext.go`).
- Volgorde en labels van `detail`: laatste tekst, laatste tool, git status, laatste commit, permissie, roborev terug. Een veld dat niet gelezen kon worden: `niet te lezen`; gelezen maar leeg na `started_at`: veld weg.
- `LastTool`/`LastToolAt` en de nieuwe `GitState`-velden zijn optioneel (`omitempty`/`omitzero`): een oudere node blijft compatibel. Goldens van acties zonder `Return` veranderen niet; de goldens van een run-uitkomst-`Return` veranderen wel (`detail` wordt een object, `run_return`): Taak 5 werkt ze bij.
- `lastTextDetail`, de `started_at`-wacht van #624 en de permissiewacht (regel 16 in `docs/tick.md`) blijven zoals ze zijn.
- Teruggegeven buiten de run-uitkomsten (`reason_state_lost`, `reason_start_failed`, `returnOwnWork`, `returnStartFailed`, pusher-paden) houden `detail` leeg.
- Geen wijziging onder `pack/` behalve `pack/core/headings.toml`; die vraagt `go run ./cmd/lighthouse init --upgrade` en de geïnstalleerde kopie (`.lighthouse/headings.toml`) in dezelfde commit.
- Vóór elke commit: `lighthouse imports check` naast de test-gate. Nooit `--no-verify`.

## Review Focus

1. **`cause` met een sleutel die de binary niet kent** (hernoemd, of terugdraaiing): verwacht `oorzaak niet te lezen`, geen paniek. → test in Taak 3.
2. **Meerregelige `MergeError` of heredoc-`command`**: verwacht één regel, witruimte samengevoegd. → tests in Taak 3 en 5.
3. **Schone worktree versus oude serve**: `Measured` onderscheidt `schoon` van `niet te lezen`. → tests in Taak 6 en 7.
4. **Review-comment die `Classify` niet herkent bij het plafond**: verwacht `roborev-bevindingen niet te lezen`, niet een leeg veld. → test in Taak 8.
5. **Totaalgrens**: een blok boven 1500 runes laat roborev wijken vóór de laatste tekst, en blijft geldig UTF-8. → test in Taak 9.

---

### Task 1: Kolom `cause` in `runs`

**Files:**
- Modify: `internal/cli/tick_test.go` (pin `user_version`, regel 247)
- Create: `internal/store/migrations/0020_runs_cause.sql`
- Modify: `internal/runs/runs.go` (`Claim`, `OpenRun`, `Take`-insert, `openColumns`, `scanOpen`), `internal/runs/history.go` (`Row`, `rowColumns`, `scanRow`)
- Test: `internal/runs/runs_test.go`

**Interfaces:**
- Produces: `runs.Claim.Cause string`, `runs.Row.Cause string`, `runs.OpenRun.Cause string` (json `cause,omitempty`). Taak 3 leest `Row.Cause`, Taak 4 schrijft `Claim.Cause`.

- [ ] **Step 1: Schrijf de falende test** `TestTakeStoresCause` in `internal/runs/runs_test.go`: claim met `Cause: "reason_merge_failed: Required status check \"test\" is failing"`, lees terug via `History` en `Open`; assert beide gelijk aan de invoer. En `TestTakeWithoutCauseIsEmpty`: lege `Cause` geeft `""`.
- [ ] **Step 2: Run** `go test ./internal/runs -run 'TestTake.*Cause' -v`. Verwacht FAIL: `Cause` bestaat niet.
- [ ] **Step 3: Migratie** `0020_runs_cause.sql`: `ALTER TABLE runs ADD COLUMN cause TEXT NOT NULL DEFAULT '';` met een commentaarregel in het Engels. Voeg `Cause` toe aan de drie structs, `cause` aan de insert, `openColumns`, `rowColumns` en de twee scans.
- [ ] **Step 4: Run** `go test ./internal/runs ./internal/store -v`. Verwacht PASS (ook de migratietest die het aantal migraties pint; pas die aan als hij het getal 18 noemt) en `internal/cli/tick_test.go:247` (`user_version`, `want 18` wordt 19); draai ook `go test ./internal/cli -run 'UserVersion|Migrat' -v`.
- [ ] **Step 5: Commit** `feat(runs): kolom cause voor de oorzaak van een fix-pr-run (#623)`

### Task 2: Headings-sleutels

**Files:**
- Modify: `pack/core/headings.toml`, `.lighthouse/headings.toml` (via `go run ./cmd/lighthouse init --upgrade`)
- Test: `internal/config/headings_parity_test.go` (bestaand, moet groen blijven)

**Interfaces:**
- Produces (nl en en, namen vast): `prompt_cause` (`Oorzaak`/`Cause`), `prompt_earlier_runs` (`Eerdere fix-pr-runs op`/`Earlier fix-pr runs on`), `prompt_cause_unreadable` (`oorzaak niet te lezen`/`cause not readable`), `outcome_handoff`, `outcome_returned`, `outcome_question`, `outcome_parked`, `outcome_done`, `outcome_failed`, `outcome_retry` (de tekst van elk `runs.Outcome` behalve `start_failed`), `detail_last_text`, `detail_last_tool`, `detail_git_status`, `detail_last_commit`, `detail_permission`, `detail_roborev`, `detail_unreadable` (`niet te lezen`/`not readable`), `detail_git_clean` (`schoon`/`clean`), `detail_git_modified` (`gewijzigd`/`modified`), `detail_git_added` (`nieuw`/`new`), `detail_git_deleted` (`verwijderd`/`deleted`), `detail_git_untracked` (`ongevolgd`/`untracked`), `detail_roborev_rounds` (`rondes`/`rounds`), `detail_roborev_more` (`en {n} meer`-vorm: `en %d meer`/`and %d more`), `detail_roborev_unreadable` (`roborev-bevindingen niet te lezen`/`roborev findings not readable`).

- [ ] **Step 1:** Voeg de sleutels toe onder een kopje `# Prompt en detail van een fix-pr-start en een Teruggegeven (#623)`, elk met `nl` en `en`.
- [ ] **Step 2:** Run `go run ./cmd/lighthouse init --upgrade`, daarna `go run ./cmd/lighthouse init --upgrade` nogmaals; tweede run moet `No changes.` geven.
- [ ] **Step 3:** Run `go test ./internal/config ./internal/protocol ./internal/cli -run 'Heading' -v`. Verwacht PASS.
- [ ] **Step 4: Commit** `feat(headings): sleutels voor fix-pr-prompt en Teruggegeven-detail (#623)`

### Task 3: De fix-pr-prompt in decide

**Files:**
- Modify: `internal/dispatch/decide.go` (`fresh` blijft; fix-pr-pad rond regel 486; nieuwe `fixPRPrompt`), `internal/dispatch/decide.go` `Action` (veld `Cause string`, json `cause,omitempty`)
- Create: `internal/dispatch/prompt.go`
- Test: `internal/dispatch/prompt_test.go`; goldens `internal/dispatch/testdata/decide/*fixpr*.json` en wat `internal/cli/tick_test.go` pint

**Interfaces:**
- Consumes: `Row.Cause` (Taak 1), headings (Taak 2), `runs.Outcome`.
- Produces: `func fixPRPrompt(command string, issue int, language, cause string, earlier []earlierRun) string`; `type earlierRun struct{ N int; Cause, Outcome, Reason string }`; `func causeText(cause, language string) string` (leest `<sleutel>[: arg]`; onbekende sleutel of leeg geeft `prompt_cause_unreadable`, nooit een paniek; bestaanstest: `len(protocol.Variants(key)) > 0`; `Variants` geeft voor een onbekende sleutel een lege, niet-nil slice, dus nooit `!= nil`); `func causeOf(reason, arg string) string` (de opslagvorm). Het fix-pr-pad zet `a.Cause = causeOf(fix.reason, fix.arg)`.

- [ ] **Step 1: Falende tests** in `prompt_test.go`:
  - `TestFixPRPromptFirstRun`: `fixPRPrompt("/lighthouse-fix-pr 612", 598, "nl", "reason_merge_failed: Required status check \"test\" is failing", nil)` is exact `"/lighthouse-fix-pr 612\nOorzaak: merge mislukt — Required status check \"test\" is failing\n(issue #598, controller-run)"` (het scheidingsteken tussen sleuteltekst en argument is ` — `, zoals in de spec; gebruik `protocol.Heading` in de verwachting; de spec toont "merge geweigerd" als voorbeeld, de echte tekst is die van `reason_merge_failed`).
  - `TestFixPRPromptEarlierRuns`: twee eerdere runs geven de regels `Eerdere fix-pr-runs op #612:`, `- run 1: PR rood → handoff`, `- run 2: <oorzaak> — … → teruggegeven: <Reason>` (scheidingsteken ` — ` tussen oorzaak en argument); bij `Handoff` komt `fixpr:612:<sha>` er niet in.
  - `TestCauseTextUnknownKey`: `causeText("reason_bestaat_niet", "nl")` is `prompt_cause_unreadable`, geen paniek; `causeText("", "nl")` idem.
  - `TestFixPRPromptFlattensAndCapsArgument`: een `MergeError` van drie regels en 400 runes geeft één regel, argument ≤ `detailFieldRunes` (alle constanten staan al in `detail.go` sinds Taak 3), prompt < `protocol.PromptLimit`.
  - `TestDecideFixPRPromptAfterStartIssueRun`: history met alleen de `/lighthouse-start-issue`-run die sluit: de eerste fix-pr-prompt heeft geen `Eerdere fix-pr-runs`-blok.
  - `TestDecideSecondAttemptKeepsCause`: een `start_failed` fix-pr-rij met `Cause` geeft bij de tweede poging dezelfde `Action.Cause`.
  - `TestDecideFixPRPromptCountsClosingRun`: Decide-test met history van één gesloten fix-pr-run plus de open run die in dezelfde tick sluit: run 2 noemt de eerdere als `run 1` én de sluitende (`Handoff`) als regel; filter is `fixPRRuns`-gelijk (zelfde issue, `Command == "/lighthouse-fix-pr <pr>"`, geen `StartFailed`, volgorde `id`, begrensd op `maxFixPRRuns`).
- [ ] **Step 2: Run** `go test ./internal/dispatch -run 'FixPRPrompt|CauseText' -v`. Verwacht FAIL: niet gedefinieerd.
- [ ] **Step 3: Implementeer** `prompt.go` zoals de Interfaces. Het eerdere-runs-blok komt alleen als er minstens één eerdere run is. Hergebruik één helper `oneLine(s string, max int) string` (witruimte samenvoegen, begrenzen op runes met `…`); die staat in `detail.go` en wordt ook door Taak 5 en 9 gebruikt. Maak in `detail.go` `oneLine` en alle vier de constanten (`detailMaxRunes`, `detailFieldRunes = 160`, `detailRoborevRunes = 600`, `detailTotalRunes = 1500`) hier aan (hernoem `lasttext.go` naar `detail.go` met `git mv`, en `lasttext_test.go` naar `detail_test.go`).
- [ ] **Step 4:** Het fix-pr-pad in `decide.go`: `a.Prompt = fixPRPrompt(...)` met `earlier` uit `c.history` en `a.Cause`. `earlier` is `c.history` gefilterd met het `fixPRRuns`-predicaat (zelfde issue, `Command == "/lighthouse-fix-pr <pr>"`, geen `StartFailed`). `fixRow` staat al in `c.history` met `Open` en is vaak een `/lighthouse-start-issue`-run: dat filter laat hem dan weg. Is `fixRow` zelf een fix-pr-run, vervang dan zijn uitkomst door `runs.Handoff` zonder hem toe te voegen (geen dubbeltelling). Retry en hervatting dragen de oorzaak mee: `secondAttempt` (`a.Command, a.Prompt, a.Branch = row.Command, ...`) kopieert ook `row.Cause`, en `usageResume` zet `a.Cause = run.Cause` voor een hervatte fix-pr-run (`OpenRun.Cause`, Taak 1).
- [ ] **Step 5:** Pas `apply.go` `runs.Claim{...}` aan: `Cause: a.Cause`. Test: `TestApplyStartStoresCause` in `apply_test.go` (claim via `Action{Kind: KindStart, Cause: "reason_pr_red"}`, daarna `runs.History`).
- [ ] **Step 6:** Werk de fix-pr-goldens bij (handmatig, uit het `got`-verschil van `TestDecideFixtures`: er is geen update-vlag) en de pins in `internal/cli/tick_test.go`. Run `go test ./internal/dispatch ./internal/cli ./internal/packcontract -v`. Verwacht PASS. Het einde `(issue #<nr>, controller-run)` pint `TestFixPRPromptFirstRun` met een exacte string (de packcontract-tests lezen alleen skilltekst).
- [ ] **Step 7: Commit** `feat(dispatch): fix-pr-prompt noemt oorzaak en eerdere runs (#623)`

### Task 4: Laatste toolaanroep in het transcript

**Files:**
- Modify: `internal/workplace/transcript.go` (`Transcript`, `work`, `scanWork`, `workScan`, `workMarks`, `(*work).readText` of een nieuwe `readTool`)
- Create: fixtures onder `internal/workplace/testdata/transcript/last-tool/`, `last-tool-sidechain/`, `last-tool-other/`
- Test: `internal/workplace/transcript_test.go`

**Interfaces:**
- Produces: `Transcript.LastTool string` (json `last_tool,omitempty`), `Transcript.LastToolAt time.Time` (json `last_tool_at,omitzero`). Taak 9 leest ze.

- [ ] **Step 1: Falende tests**, per fixture één assert: `Bash` met `command` geeft `Bash — go test ./...`; `Read`/`Edit`/`Write` geven `file_path`; `Grep`/`Glob` `pattern`; `Skill` `skill`; `Agent` `description`; een andere tool (`TodoWrite`) geeft alleen `TodoWrite`; een sidechain-regel telt niet; de nieuwste `tool_use` wint; `LastToolAt` is de tijd van die regel. Een `tool_use`-regel zonder het kernveld geeft alleen de naam.
- [ ] **Step 2: Run** `go test ./internal/workplace -run LastTool -v`. Verwacht FAIL.
- [ ] **Step 3: Implementeer** in `scanWork`/`work` naast `readText`; voeg `"tool_use"` aan `workMarks` toe. De vorm is `<tool> — <kern>`; samenvoegen en begrenzen gebeurt in decide, niet hier (rauwe waarde, `command` volledig).
- [ ] **Step 4:** `ReadTranscript` kopieert de twee velden zoals bij `LastText` (regel ~140). Run `go test ./internal/workplace/... -v`. Verwacht PASS.
- [ ] **Step 5: Commit** `feat(workplace): laatste toolaanroep in het transcript (#623)`

### Task 5: Nieuwe `Detail`-delen op `Action` en de render-functie

**Files:**
- Modify: `internal/dispatch/decide.go` (`Action.Detail` string → `Action.Detail Detail`; `runCtx.returned`), `internal/dispatch/apply.go` (`KindReturn`), `internal/dispatch/detail.go`
- Test: `internal/dispatch/detail_test.go`, `internal/dispatch/apply_test.go`, `internal/dispatch/decide_returned_test.go` en `internal/dispatch/transcript_done_test.go` (zetten `Detail` nu als string), goldens

**Interfaces:**
- Produces in `detail.go`:
  `type Detail struct { LastText, LastTool, Permission, Roborev string; TextUnreadable, Gone, RoborevUnreadable bool }` (json `omitzero` op het veld in `Action`; alle strings al samengevoegd en begrensd per veld),
  `type GitStand struct { Modified, Added, Deleted, Untracked int; LastCommit string; Measured bool }` (zelfde type als `workplace.GitStand`, Taak 6; gebruik dat),
  `func RenderDetail(d Detail, git *workplace.GitStand, runReturn bool, language string) string`: vaste volgorde, labels uit de headings. Met `runReturn == false` (push-rij, `reason_state_lost`, `issueCtx.returned`) rendert hij alleen de roborev-regel en is het resultaat leeg zonder `d.Roborev`/`d.RoborevUnreadable`: geen tekst-, tool-, git- of permissieregel. Met `runReturn == true`: `git == nil` of `!Measured` of `d.Gone` geeft `niet te lezen` voor `git status` én `laatste commit`; het totaal wordt begrensd op `detailTotalRunes` (Taak 9).
  `Action.RunReturn bool` (json `run_return,omitempty`): `runCtx.returned` zet het voor een rij met `SessionID != ""`.
- Consumes: `oneLine` (Taak 3), `LastTool` (Taak 4).

- [ ] **Step 1: Falende tests** in `detail_test.go`:
  - `TestRenderDetailOrder`: alle velden gevuld geeft precies de zes regels in de volgorde van de spec; `laatste tekst` houdt de #624-vorm (tweede regel met twee spaties ingesprongen).
  - `TestRenderDetailNoRunReturnOnlyRoborev`: `runReturn == false` met een lege `Detail` geeft `""`, met `Roborev` alleen de roborev-regel.
  - `TestRenderDetailUnreadable`: `Gone` of `TextUnreadable` geeft `laatste tekst: niet te lezen`; `git == nil` geeft beide git-regels `niet te lezen`.
  - `TestRenderDetailCleanVersusOldServe`: `GitStand{Measured: true}` geeft `git status: schoon`; `GitStand{}` (oude serve) geeft `niet te lezen`.
  - `TestRenderDetailGitCounts`: `{Modified:3, Added:1, Deleted:1, Measured:true}` geeft `3 gewijzigd, 1 nieuw, 1 verwijderd`; geen bestandsnamen.
  - `TestDecideReturnedDetailParts` (in `decide_test.go` of een golden): transcript met `LastTool` en `Permission` vult `Detail.LastTool = "Bash — go test ./..."` en `Detail.Permission = "Edit — internal/foo.go"`; een `LastToolAt` vóór `started_at` laat het veld leeg; `Transcript == nil` of `TranscriptUnmeasurable` zet `TextUnreadable`; een heredoc-`command` van vier regels wordt één regel ≤ 160 runes.
  - `TestDecidePushRowReturnedHasNoSessionParts`: een push-rij heeft `RunReturn == false` en geen transcript-, git- of permissiedelen.
- [ ] **Step 2: Run** `go test ./internal/dispatch -run 'RenderDetail|ReturnedDetailParts|PushRow' -v`. Verwacht FAIL.
- [ ] **Step 3: Implementeer** `RenderDetail` en de nieuwe `runCtx.returned`. `lastTextDetail` blijft ongewijzigd en wordt door `RenderDetail` aangeroepen. De permissie komt uit `RunState.Permission` met de wacht `!p.At.Before(c.row.StartedAt)`.
- [ ] **Step 4:** Apply: `body := protocol.RenderReturned(reasonText(a), a.SessionID, a.TranscriptURL, RenderDetail(a.Detail, git, a.RunReturn, a.Language), a.Language)`; `git` is voorlopig `nil` (Taak 7 vult het). Pas `apply_test.go` aan: het geval `nl with detail and transcript` gebruikt nu `Detail{LastText: "a ``` b <sub>x"}` en de verwachte body bevat de twee git-regels `niet te lezen` (met `RunReturn: true` in de `Action`); een `Action` zonder `RunReturn` en lege `Detail` houdt `detail` leeg.
- [ ] **Step 5:** Werk de decide-goldens bij waar `detail` verandert (`Detail` is nu een object). Run `go test ./internal/dispatch ./internal/cli -v`. Verwacht PASS.
- [ ] **Step 6: Commit** `feat(dispatch): Teruggegeven-detail met tool, permissie en vaste volgorde (#623)`

### Task 6: `GitStand` in `workplace` en `nodeapi`

**Files:**
- Modify: `internal/workplace/workplace.go` (`GitMeter`), `internal/workplace/git.go`, `internal/workplace/lifecycle.go` (`localGit`), `internal/nodeapi/nodeapi.go` (`GitState`), `internal/nodeserve/gitroutes.go`, `internal/workplace/kennforge/nodeclient.go` (`Git`), `internal/workplace/kennforge/node.go`
- Test: `internal/workplace/git_test.go`, `internal/nodeserve/gitroutes_test.go`, `internal/workplace/kennforge/nodeclient_test.go`, `internal/workplace/kennforge/adapter_test.go`; de fakes `lifecycle_test.go` (`meterWP`)

**Interfaces:**
- Produces:
  `type GitStand struct { Modified, Added, Deleted, Untracked int; LastCommit string; Measured bool }` in `workplace`;
  `func ReadGitStand(ctx context.Context, run Runner, path string) (GitStand, error)` in `git.go` (niet `Stand`: `workplace.Stand` is al het sessie-type, `workplace.go:30`) (`git --no-optional-locks -C <path> status --porcelain` telt `??` als Untracked, `A` in de eerste kolom als Added, `D` in een kolom als Deleted, de rest als Modified; `git -C <path> log -1 --format=%h %s` geeft `LastCommit`; `Measured` is waar zodra de statusaanroep slaagde; een repo zonder commit geeft `LastCommit == ""` zonder fout: `git log -1` eindigt daar met exit 128, dus controleer eerst met `git rev-parse --verify -q HEAD` en sla `log` over als die faalt);
  `GitMeter.Stand(ctx context.Context, workspaceID string) (GitStand, error)`;
  `nodeapi.GitState` krijgt `Modified, Added, Deleted, Untracked int`, `LastCommit string`, `Measured bool`, allemaal `omitempty`.
  `NodeClient.Git` blijft zijn signatuur houden; voeg `NodeClient.Stand(ctx, id) (nodeapi.GitState, error)` toe.

- [ ] **Step 1: Falende tests**: `TestStandCounts` met een fake `Runner` die porcelain-uitvoer ` M a\nA  b\n D c\n?? d\n` levert en `abc1234 feat: x` voor log (assert tellingen 1/1/1/1); `TestStandCleanIsMeasured` (lege uitvoer geeft `Measured == true`, alles 0); `TestStandGitErrorIsError`; `TestStandNoCommitHasEmptyLastCommit`; in `gitroutes_test.go` `TestGitRouteReturnsStand` (de route vult de nieuwe velden); in `nodeclient_test.go` `TestNodeClientStandOldServe` (antwoord zonder de velden geeft `Measured == false`); in `adapter_test.go` `TestAdapterStandOnSelfIsNotMeasurable` (`ErrNotMeasurable`, net als `Dirty`).
- [ ] **Step 2: Run** `go test ./internal/workplace/... ./internal/nodeserve ./internal/nodeapi -run 'Stand|GitRoute' -v`. Verwacht FAIL.
- [ ] **Step 3: Implementeer** de signaturen hierboven. `localGit.Stand` roept `ReadGitStand(ctx, l.run, l.path)` aan. De route roept `workplace.ReadGitStand` aan náást `Dirty` en `Unpushed`; een fout van `Stand` is voor de route geen reden om `Dirty` te weigeren: laat `Measured` uit en vul niets bij een fout van alleen `Stand`. Voeg `Stand` toe aan elke `GitMeter`-fake (`meterWP`).
- [ ] **Step 4: Run** `go test ./internal/workplace/... ./internal/nodeserve ./internal/nodeapi -v`. Verwacht PASS.
- [ ] **Step 5: Commit** `feat(workplace): git-stand van een worktree, ook via serve (#623)`

### Task 7: Apply leest de git-stand

**Files:**
- Modify: `internal/dispatch/apply.go` (`KindReturn`; nieuw veld `Env.Run workplace.Runner`, nil = `workplace.ExecRunner`), `internal/cli/tick.go` (zet `Env.Run` uit de runner van `tickEnv`), nieuwe helper `ap.gitStand(ctx, a) *workplace.GitStand`
- Test: `internal/dispatch/apply_test.go`

**Interfaces:**
- Consumes: `Action.RunReturn` (Taak 5), `GitMeter.Stand` (Taak 6), `Env.Workplace(repo, node, profile)`.
- Produces: `func (ap applier) gitStand(ctx context.Context, a Action) *workplace.GitStand`. Nil bij: `!a.RunReturn`, `a.Detail.Gone`, een open run zonder workspace, geen `GitMeter` op een node, of een fout (log één regel, nooit een fout die de post tegenhoudt). Voor self gebruikt hij `workplace.ReadGitStand` met `ap.env.Run` en het workspace-pad; zoek het pad op zoals `release` de open rij zoekt (`runs.Open`, daarna `Lookup` op het workplace).

- [ ] **Step 1: Falende tests**: `TestApplyReturnedReadsGitStand` (fake workplace-`GitMeter` geeft `{Modified:3, Added:1, Measured:true, LastCommit:"abc1234 feat: x"}`; de gepost comment bevat `3 gewijzigd, 1 nieuw` en `abc1234 feat: x`); `TestApplyReturnedGitErrorPostsAnyway` (fout van `Stand` geeft `niet te lezen`, de comment komt er toch); `TestApplyReturnedNoRunReturnReadsNoGit` (een `reason_state_lost`-actie roept `Stand` niet aan en heeft geen `detail`); `TestApplyReturnedGoneReadsNoGit`; `TestApplyReturnedSelfReadsGitStandViaEnvRun` (self-run met een fake `Env.Run`: de GitMeter van de adapter is op self `ErrNotMeasurable`, dus self gaat altijd via `Env.Run`).
- [ ] **Step 2: Run** `go test ./internal/dispatch -run 'ApplyReturned' -v`. Verwacht FAIL.
- [ ] **Step 3: Implementeer** `gitStand` en roep hem vlak vóór `RenderDetail` aan in `KindReturn`.
- [ ] **Step 4: Run** `go test ./internal/dispatch -v`. Verwacht PASS.
- [ ] **Step 5: Commit** `feat(dispatch): apply leest de git-stand bij een Teruggegeven (#623)`

### Task 8: Roborev-rondes in gather en decide

**Files:**
- Modify: `internal/forge/board.go` (`PR.RoborevRounds`, types), `internal/dispatch/roborev.go` (`roborevRounds`), `internal/dispatch/gather.go` (rond regel 438), `internal/dispatch/decide.go` (`runCtx.returned` voor `reason_pr_roborev_ceiling`)
- Test: `internal/dispatch/roborev_test.go`, `internal/dispatch/gather_test.go`, decide-golden

**Interfaces:**
- Produces: `forge.RoborevRound{SHA string; Findings []RoborevFinding}`, `forge.RoborevFinding{Path, Severity, Text string}`, `forge.PR.RoborevRounds []RoborevRound` (json `roborev_rounds,omitempty`) en `forge.PR.RoborevUnreadable bool` (json `roborev_unreadable,omitempty`; gather zet het als `roborevRounds` `readable == false` geeft; decide zet dan `Detail.RoborevUnreadable`); `func roborevRounds(comments []protocol.Comment) (rounds []forge.RoborevRound, readable bool)` in `roborev.go` (elk roborev-bot-comment met `roborev-pr-comment` dat `roborev.Classify` tot `done` parseert is één ronde, dezelfde SHA is één ronde, een comment die Classify niet als review herkent geeft `readable == false`); `func repeatedFindings(rounds []forge.RoborevRound, language string) (lines string, unreadable bool)`: bestanden met een bevinding in meer dan één ronde (een bevinding zonder path telt niet), per bestand één regel `<path> (<n> rondes): <severity> — <tekst>` met de eerste bevinding uit de laatste ronde waarin dat bestand er een had; samengevoegd, begrensd op `detailRoborevRunes`, met `… en <k> meer` als er meer zijn.
- Consumes: `internal/roborev.Classify`, `Detail.Roborev` en `Detail.RoborevUnreadable` (Taak 5).

- [ ] **Step 1: Falende tests**: `TestRoborevRoundsParsesEachReview`; `TestRoborevRoundsSameSHAIsOneRound`; `TestRoborevRoundsUnrecognisedReviewIsUnreadable` (Review Focus 4); `TestRepeatedFindingsCountsRoundsWithFindingInFile` (a.go in ronde 1, 2 en 4: `3 rondes`, tekst van ronde 4); `TestRepeatedFindingsIgnoresTextAndLine`; `TestRepeatedFindingsIgnoresPathless`; `TestRepeatedFindingsMoreThanFit` (`… en 2 meer`); `TestGatherFillsRoborevRounds` (ook: een onherkenbare review zet `PR.RoborevUnreadable`; alleen voor een `mergeCandidate`-PR op GitHub, zoals bij `roborevState`: geen extra `Comments`-aanroep); `TestDecideRoborevCeilingDetail` (golden; `PR.RoborevUnreadable` geeft `Detail.RoborevUnreadable`: `reason_pr_roborev_ceiling` zet `Detail.Roborev`, een andere reden niet); `TestDecidePushRowCeilingHasOnlyRoborev` (een push-rij die via `pushOutcome` → `c.fixPR` het plafond raakt, krijgt alleen `Detail.Roborev`).
- [ ] **Step 2: Run** `go test ./internal/dispatch ./internal/forge -run 'Roborev|Repeated' -v`. Verwacht FAIL.
- [ ] **Step 3: Implementeer** de signaturen. Gather hergebruikt `prc` uit dezelfde `f.Comments`-aanroep als `roborevState`.
- [ ] **Step 4:** Werk de golden-fixtures bij waar `PR` een `roborev_rounds` krijgt. Run `go test ./internal/dispatch ./internal/forge ./internal/cli -v`. Verwacht PASS.
- [ ] **Step 5: Commit** `feat(dispatch): terugkerende roborev-bevindingen in de Teruggegeven bij het plafond (#623)`

### Task 9: Totaalgrens en inkorting

**Files:**
- Modify: `internal/dispatch/detail.go` (`RenderDetail`, constanten)
- Test: `internal/dispatch/detail_test.go`

**Interfaces:**
- Consumes: `RenderDetail` (Taak 5). Produces: niets nieuws aan constanten (die staan sinds Taak 3 in `detail.go`); de inkorting zelf.

- [ ] **Step 1: Falende tests**: `TestRenderDetailTotalCapShrinksRoborevFirst` (velden op hun maximum: laatste tekst 300, `LastTool` en permissie 160 elk, laatste commit 160, roborev 600, plus de labels; **bereken in de test eerst dat het ongekorte blok > 1500 runes is** en assert dan dat het resultaat ≤ 1500 is, de laatste tekst volledig staat en roborev met `…` is ingekort; een verkort cap-getal om de test groen te krijgen is niet toegestaan); `TestRenderDetailTotalCapThenLastText` (roborev helemaal weg en het blok nog te lang: de laatste tekst wordt ingekort); `TestRenderDetailMultibyteStaysValidUTF8` (Review Focus 5, meerbytetekens rond de grens, `utf8.ValidString`).
- [ ] **Step 2: Run** `go test ./internal/dispatch -run 'RenderDetailTotal|Multibyte' -v`. Verwacht FAIL.
- [ ] **Step 3: Implementeer** de inkorting in `RenderDetail`: eerst het roborev-veld, dan de laatste tekst, op runes, met `…`.
- [ ] **Step 4: Run** `go test ./internal/dispatch -v`. Verwacht PASS.
- [ ] **Step 5: Commit** `feat(dispatch): totaalgrens op het Teruggegeven-detail (#623)`

### Task 10: Docs en changelog

**Files:**
- Modify: `docs/tick.md` (fix-pr-regel 13 rond regel 435: vorm van de prompt; *Afloop* rond regel 501: velden, volgorde, grenzen en `niet te lezen`; waar de `runs`-kolommen staan, of bij de fix-pr-claim, de kolom `cause`), `docs/workplace.md` (*Transcripten*: `LastTool`, `GitStand`)
- Create: `changelog.d/issue-623-fix-pr-prompt-detail.md` (kopieer het front-matter-formaat van `changelog.d/fix-milestone-todo-regel.md`, `type: changed`, tekst in het Engels, zoals `docs/releasing.md` voorschrijft)

- [ ] **Step 1:** Schrijf de docs en het fragment. Links in `.md` zijn relatief naar bestaande doelen.
- [ ] **Step 2: Run** `go test ./... 2>&1 | tail -20`, `lighthouse imports check` en `go run ./cmd/lighthouse init --upgrade` (moet `No changes.` geven). Verwacht alles groen.
- [ ] **Step 3: Commit** `docs(tick): prompt en detail van een fix-pr-start en een Teruggegeven (#623)`

## Zelfreview

- **Spec-dekking:** kolom `cause` en onbekende sleutel (T1, T3); prompt met eerdere runs en sluitende run (T3); laatste tool (T4); permissie, volgorde, "niet te lezen", push-rij (T5); git-stand lokaal en node, `Measured` (T6, T7); roborev per ronde (T8); grenzen (T3, T5, T9); docs en changelog (T10). De "Open voor het plan"-punten (skilltekst in `pack/`, publieke blootstelling van `command` en pad) blijven buiten scope: een eigen issue voor de skill, en de blootstelling is gedocumenteerd in `docs/tick.md` (T10).
- **Types:** `Detail`, `GitStand`, `RunReturn`, `oneLine` en de constanten hebben één definitie (T3, T5, T6, T9) en dezelfde naam in de latere taken. `Action.Detail` verandert van type in T5; alle plekken die `Detail` als string zetten gaan mee in die taak.
- **Volgorde:** T1 en T2 zijn onafhankelijk; T3 hangt van beide af; T5 van T3 (`oneLine`) en T4; T7 van T5 en T6; T8 van T5; T9 van T5.
