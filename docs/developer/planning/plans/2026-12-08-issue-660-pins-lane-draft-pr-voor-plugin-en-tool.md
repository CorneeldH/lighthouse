# Pins-lane: draft-PR per plugin- of toolpin — implementatieplan

> **Voor uitvoerders:** verplichte sub-skill: `superpowers:subagent-driven-development` (aanbevolen) of `superpowers:executing-plans`. Stappen gebruiken checkboxes (`- [ ]`).

**Doel:** een plugin- of toolpin die achterloopt geeft een draft-PR `pins: <naam> <versie> naar <doelversie>` op `pins/<naam>` in plaats van een issue (#660).

**Architectuur:** `runner.release` volgt het pad van `runner.source` (Decide → sparePR → branch pushen → `ItemContent` → `applyActions`), met een kleinere branch-bouwer die alleen `version` in `[pins.<naam>]` ophoogt en een fragment schrijft. De PR draagt marker-kind `KindPR`; een open behind-issue (`KindBehind`) van dezelfde pin sluit Decide al, nu ná het aanmaken van de PR en met een verwijzing ernaar.

**Tech stack:** Go (`internal/pins/lane`, `internal/forge`), `go test -race`, forgetest-server en een echte lokale git-origin.

**Spec:** geen; de acceptatiecriteria van #660 en het besluit van 2026-12-06 leggen het HOW vast (per pin één draft-PR, geen bundel, geen controller-issue).

## Globale randvoorwaarden

- Titel `pins: <naam> <versie> naar <doelversie>`, branch `pins/<naam>` (`BranchName`), body begint met `No issue:`, geen `Closes`, geen board-item, geen milestone.
- Releasenotes alleen in een `Fence`, elk afgekapt met `cut`/`excerpt`; body binnen `MaxBody`; vergelijklink via `safeURL`.
- Alleen `lighthouse.toml` en één fragment in `changelog.d/` veranderen; geen `init --upgrade` voor een toolpin.
- `KindBehind` blijft een geldige marker (de gesloten issues #637, #638, #639 dragen hem, en een open behind-issue moet nog gesloten kunnen worden); de lane schrijft hem niet meer.
- Code, namen en commentaar in het Engels; commitberichten, docs, PR- en issuetekst in het Nederlands; changelog-fragment in het Engels (`docs/releasing.md`).
- Voor elke commit: `[test_gate] command` uit `lighthouse.toml` en `lighthouse imports check`.

## Review Focus

- Titel veroudert: `Applier.update` werkt alleen de body bij; bij een nieuwe doelversie moet ook de titel mee (Task 1, 2).
- Behind-issue gesloten vóór de PR bestaat: faalt `CreatePR`, dan mag het issue niet gesloten zijn; daarom eerst Create, dan Close (Task 2).
- Iemand voegt een commit toe aan `pins/<naam>`: geen force-push, geen nieuwe body (hergebruik `sparePR`; Task 5).
- Mens sluit de PR zonder merge: dezelfde doelversie krijgt geen nieuwe PR, een nieuwere wel (Task 5).
- Tweede run zonder verandering: geen POST, geen push, geen PATCH (Task 5).
- `version` komt ook voor in een ander `[pins.*]`-blok of in commentaar: alleen het blok van de eigen pin verandert (Task 3).

---

## Task 1: `UpdatePRTitle` in de forge

**Files:**
- Modify: `internal/forge/write.go:91-99` (`forge.Item` krijgt `Title string`) en beide `FindByMarker`-implementaties (`write.go:~218-229`, `gitlab_write.go:~687-704`: vul `Title`; op GitLab zonder het `Draft: `-voorvoegsel, zodat de vergelijking in Task 2 klopt)
- Modify: `internal/forge/forge.go:151-155` (interface `Forge`), `internal/forge/write.go` (GitHub, naast `UpdatePRBody` :117), `internal/forge/gitlab_write.go` (naast `UpdatePRBody` :643; behoud het `Draft: `-voorvoegsel)
- Modify: elke andere implementatie van `UpdatePRBody` (zoek met `grep -rn "UpdatePRBody" internal/ --include=*.go`: fakes en de `countingForge` in `internal/pins/lane/lane_test.go`)
- Test: `internal/forge/write_test.go` (en het GitLab-equivalent)

**Interfaces:**
- Produces: `UpdatePRTitle(ctx context.Context, number int, title string) error` op `forge.Forge`; `forge.Item.Title` (gevuld door beide `FindByMarker`-implementaties, op GitLab zonder `Draft: `).

- [ ] **Stap 1: Schrijf de falende tests** `TestGitHubUpdatePRTitle` (PATCH `/repos/o/r/pulls/<n>` met `{"title": …}`) en `TestGitLabUpdatePRTitleKeepsDraftPrefix` (de MR die als draft is aangemaakt houdt `Draft: ` voor de nieuwe titel). Voeg tests toe dat `FindByMarker` `Title` vult (GitHub, en GitLab zonder `Draft: `). Patroon: `internal/forge/write_test.go:258` voor GitHub; voor GitLab `gitlabtest` (`internal/forge/gitlabtest/server.go:117-118`) en `forgesuite/suite.go` (`prLifecycleUpdateClose`).
- [ ] **Stap 2:** draai `go test ./internal/forge/ -run UpdatePRTitle`. Verwacht: FAIL, methode niet gedefinieerd.
- [ ] **Stap 3:** voeg `Item.Title` toe en vul het in beide `FindByMarker`-implementaties; voeg de methode toe aan interface, GitHub, GitLab en alle fakes; GitHub patcht de pulls-resource, GitLab leest eerst de huidige titel en behoudt het `Draft: `-voorvoegsel.
- [ ] **Stap 4:** draai `go build ./... && go test ./internal/forge/...`. Verwacht: PASS.
- [ ] **Stap 5: Commit** — `feat(forge): UpdatePRTitle en Item.Title voor GitHub en GitLab (#660)`.

## Task 2: Applier werkt de PR-titel bij, en sluit na het aanmaken met verwijzing

**Files:**
- Modify: `internal/pins/lane/apply.go:32-99` (`Apply`, `update`, `closeByLane`), `internal/pins/lane/decide.go:84-87` (volgorde)
- Test: `internal/pins/lane/apply_test.go`, `internal/pins/lane/decide_test.go`

**Interfaces:**
- Consumes: `forge.Forge.UpdatePRTitle` (Task 1); `forge.Forge.CreatePR` geeft `forge.PR` met `Number` terug.
- Produces: `Decide` geeft bij een open item van een ander kind `[Create, CloseByLane]` (in die volgorde); `Applier.Apply` sluit dan met `laneCloseComment + " Opgevolgd door <ref>."` waar `<ref>` het zojuist gemaakte (of, bij herstel, het behouden) item is: `#<n>` op GitHub, `!<n>` voor een MR op GitLab; bij een mislukte Create sluit het niets. `Applier.update` werkt voor een PR met niet-lege `ItemContent.Title` de titel bij (alleen als hij verschilt van wat de forge kent: vergelijk via `act.Item.Title`, dat Task 1 vult). `Decide` sluit bij een open item van `out.Kind` ook elk ander open item van een ander kind van dezelfde pin (`CloseByLane`, met in de comment het nummer van het behouden item): zo herstelt een run waarin de PR bestond maar het sluiten van het oude issue mislukte zich de volgende run. Kiest `Decide` tussen meerdere open items, dan wint het item van `out.Kind`.

- [ ] **Stap 1: Schrijf de falende tests**
  - `TestDecideKindChangeCreatesBeforeClosing`: open item `KindBehind`, uitkomst `KindPR` → acties `[Create(KindPR), CloseByLane(item)]`.
  - `TestApplyCloseNamesTheNewItem`: na Create van PR #7 bevat de sluitcomment `#7`; faalt Create, dan wordt het issue niet gesloten (geen `CloseIssue`-aanroep) en bevat de fout de pin.
  - `TestDecideClosesStaleItemOfOtherKindAlongsideExisting`: open PR (`KindPR`, zelfde doelversie) én open issue (`KindBehind`) → acties `[CloseByLane(issue)]` met verwijzing naar de PR, ongeacht de volgorde in `found`.
  - `TestApplyRecoversWhenCloseFailedEarlier`: CreatePR slaagt, CloseIssue faalt (fout met de pin); een tweede run sluit het issue alsnog en maakt geen tweede PR.
  - `TestApplyUpdatesPRTitle`: Update op een PR met andere titel roept `UpdatePRTitle` en `UpdatePRBody`; met gelijke titel alleen de body.
- [ ] **Stap 2:** draai `go test ./internal/pins/lane/ -run 'Decide|Apply'`. Verwacht: FAIL op de vijf nieuwe tests; pas bestaande `decide_test.go`-verwachtingen over de volgorde aan.
- [ ] **Stap 3:** wissel in `Decide` de twee acties om; laat `Apply` het nummer van de laatst gemaakte item onthouden en `closeByLane` een extra zin meegeven; breid `update` uit zoals bij Interfaces.
- [ ] **Stap 4:** draai `go test ./internal/pins/lane/`. Verwacht: PASS (de lane-tests over sourcepins blijven groen: conflict → PR-overgang sluit nu na het maken).
- [ ] **Stap 5: Commit** — `feat(pins): lane sluit een vervangen item ná het nieuwe en noemt dat, en werkt PR-titels bij (#660)`.

## Task 3: PR-body voor een plugin- of toolpin

**Files:**
- Modify: `internal/pins/lane/body.go` (nieuw naast `RenderBehindBody` en `behindSteps` :151-184, die blijven tot Task 5; factor het releaseblok-lus uit in `writeReleases(b *strings.Builder, link string, rels []forge.Release)`)
- Test: `internal/pins/lane/body_test.go` (`behindSteps`-test :319 wordt de test voor de nieuwe stappen)

**Interfaces:**
- Produces: `RenderToolPRBody(marker, name, from, to string, rels []forge.Release, compareURL string) string`, en de constante `toolSteps` (korte versie van *Een pin ophogen, plugin of tool*).

- [ ] **Stap 1: Schrijf de falende tests**
  - `TestToolPRBodyShape`: body begint met `No issue:`, bevat de marker, een `- [ ]`-regel met het woord `lokaal`, de vergelijklink, elke releasetekst binnen een fence, en geen `Closes`/`Fixes`.
  - `TestToolPRBodyFencesHostileRelease`: een release met ``` ``` ``` en `Closes #1` blijft binnen een langere fence.
  - `TestToolPRBodyTruncates`: bij meer dan `maxReleases` releases of voorbij `MaxBody-reserve` volgt `nog N releases, zie <link>`; `len(body) <= MaxBody`.
- [ ] **Stap 2:** draai `go test ./internal/pins/lane/ -run ToolPRBody`. Verwacht: FAIL.
- [ ] **Stap 3:** implementeer `RenderToolPRBody` met de stappen: lees releasenotes → probeer lokaal (het vinkje) → zet de PR op ready → merge zelf; "past niet: sluit de PR met een reden, voor die versie komt er geen nieuwe".
- [ ] **Stap 4:** draai `go test ./internal/pins/lane/ -run Body`. Verwacht: PASS. Verwijder `RenderBehindBody`/`behindSteps` pas in Task 5, zodra `lane.go` ze niet meer aanroept.
- [ ] **Stap 5: Commit** — `feat(pins): PR-body voor plugin- en toolpins met vinkje voor de lokale proef (#660)`.

## Task 4: Branch bouwen voor een plugin- of toolpin

**Files:**
- Modify: `internal/pins/lane/branch.go` (haal de gedeelde delen van `PrepareBranch` :52-101 uit: worktree maken en opruimen, workflows-controle, commit als bot, force-push, naar `commitAndPush(ctx, root, key, msg string, change func(wt string) error) (string, error)`; `PrepareBranch` roept die aan en gedraagt zich ongewijzigd)
- Modify: `internal/pins/lane/branch.go` — nieuw: `PrepareToolBranch`, `raiseToolVersion`, `writeToolFragment`
- Test: `internal/pins/lane/branch_test.go`

**Interfaces:**
- Produces: `PrepareToolBranch(ctx context.Context, root string, p pins.Pin, target string) (string, error)` — zet origin `pins/<p.Name>` op één commit van de bot op de default branch met `version = "<target>"` in `[pins.<p.Name>]` van `lighthouse.toml` en `changelog.d/pins-<naam>-<doelversie>.md` (per doelversie: een eerder gemerged fragment `pins-<naam>-<oude doelversie>.md` blijft op main tot de release en mag niet worden overschreven: `docs/releasing.md:138-145` eist een door de PR toegevoegd fragment); geeft de branchnaam. `raiseToolVersion(text, name, old, to string) (string, error)` — pure tekstbewerking; fout als het blok of `version = "<old>"` ontbreekt.

- [ ] **Stap 1: Schrijf de falende tests**
  - `TestRaiseToolVersion`: tabel met twee pins met dezelfde versie (alleen het eigen blok verandert), een `# version = "…"`-commentaarregel (blijft staan), en geen blok → fout.
  - `TestPrepareToolBranch`: tegen een lokale origin: branch `pins/mytool` bestaat, één commit van `botEmail`, diff = `lighthouse.toml` + `changelog.d/pins-mytool-<doelversie>.md` (frontmatter `type: changed`), en een al bestaand `changelog.d/pins-mytool-<oude doelversie>.md` op de default branch blijft ongewijzigd, tweede aanroep met een andere doelversie pusht met `--force` zonder fout; een target dat `.github/workflows/` raakt bestaat hier niet, maar de gedeelde controle blijft getest via de bestaande `PrepareBranch`-tests.
- [ ] **Stap 2:** draai `go test ./internal/pins/lane/ -run 'ToolBranch|RaiseToolVersion'`. Verwacht: FAIL.
- [ ] **Stap 3:** doe de extractie zonder gedragswijziging, daarna de nieuwe functies; `raiseToolVersion` werkt regelgebaseerd binnen het `[pins.<naam>]`-blok (zoals `raiseSourceSHA` op chunks), niet met een TOML-roundtrip, zodat commentaar en opmaak blijven.
- [ ] **Stap 4:** draai `go test ./internal/pins/lane/`. Verwacht: PASS, bestaande `PrepareBranch`-tests ongewijzigd groen.
- [ ] **Stap 5: Commit** — `refactor(pins): gedeelde branch-bouwer, plus PrepareToolBranch (#660)` (twee commits als de extractie los groen is).

## Task 5: De lane opent de draft-PR

**Files:**
- Modify: `internal/pins/lane/lane.go:32-36` (doccomment van `Run`), `:111-119` (`release`), `:222-241` (`sparePR`: neem `key string` in plaats van `pins.SourcePin`; pas de aanroep in `source` aan)
- Modify: `internal/pins/lane/body.go` (verwijder `RenderBehindBody`, `behindSteps`), `internal/pins/lane/body_test.go` (verwijder de tests ervan)
- Test: `internal/pins/lane/lane_test.go` (`TestRun_ignoresMarkersOfOtherAuthors`/`wantOwnItemsOnly` :419-461, `wantClashAndToolIssues` :215-229, `wantTitlesWithoutTarget` :233-243, `wantQuietSecondRun` :253)

**Interfaces:**
- Consumes: `Decide`, `Applier` (Task 2), `RenderToolPRBody` (Task 3), `PrepareToolBranch` (Task 4), `runner.find/diffStat/defaultBranch/applyActions`.
- Produces: `runner.release(ctx, p pins.Pin, res pins.Result) error` — Outcome `KindPR`; titel `pins: <naam> <versie> naar <doelversie>`; `ItemContent{Title, Body, Branch, Base}`; bij `ErrTouchesWorkflows` of een andere branchfout `r.fail`.

- [ ] **Stap 1: Pas de tests aan en breid ze uit (ze moeten eerst falen)**
  - `wantClashAndToolIssues` → `wantClashAndToolPR`: `mytool` is een PR (`IsPR`, draft, kind `KindPR`, target `1.1.0`, body begint met `No issue:` en bevat `v1.1.0`); branches op origin zijn `pins/core-skills-demo` en `pins/mytool`. Dit is de test die faalt als een achterlopende toolpin weer een issue geeft (AC 6).
  - `wantTitlesWithoutTarget`: sluit de toolpin-PR uit; nieuwe test `TestToolTitleFollowsTarget`: na een tweede run met doelversie `1.2.0` is de titel `pins: mytool 1.0.0 naar 1.2.0`, de body bijgewerkt, en er is nog steeds één open PR.
  - `TestToolBehindIssueClosedByPR`: vooraf een open behind-issue (`KindBehind`, bot als auteur) voor `mytool`; na de run is het gesloten, bevat de sluitcomment het PR-nummer, en er is één open PR.
  - `TestToolHumanClosedPRMutesTarget`: PR gesloten door een mens voor `1.1.0` → geen nieuwe PR bij de volgende run; bij `1.2.0` wel.
  - `TestRun_ignoresMarkersOfOtherAuthors`: de verwachting wordt een open lane-PR (`KindPR`, `1.1.0`) naast het vervalste gesloten item van mallory (:419); de bescherming tegen een vervalst gesloten item blijft getest.
  - `TestToolPRWithForeignCommitIsLeftAlone`: extra commit van een ander op `pins/mytool`, daarná een run met een `releaseStub` die `v1.2.0` bevat (anders geeft `Decide` geen Update en wordt `sparePR` nooit geraadpleegd, `lane.go:143-154`, `decide.go:83-86`) → tip van `pins/mytool` ongewijzigd, geen PATCH op `/pulls/<n>`, titel en body houden doel `1.1.0`, run groen, logregel noemt de PR.
  - `wantQuietSecondRun`: de toolpin telt als PR; tweede run geeft geen POST, geen PATCH op de PR en geen push; verwijder vóór de tweede run ook `refs/heads/pins/mytool` (naast `pins/core-skills-demo`, `lane_test.go:170`), anders faalt de eis "geen `pins/*` op origin" (:271-273) terwijl de lane stil is.
- [ ] **Stap 2:** draai `go test ./internal/pins/lane/ -run Lane`. Verwacht: FAIL (nog issue-gedrag).
- [ ] **Stap 3:** herschrijf `release` naar het pad van `source`: `find` → `Decide` met `KindPR` → `writesPR`/`updatedPR` → `sparePR(key)` → `PrepareToolBranch` → `diffStat` → `defaultBranch` → `RenderToolPRBody` met `compare := https://github.com/<repo>/compare/<prefix><version>...<prefix><target>` → `applyActions`. Voeg niets toe dat `source` al doet; extraheer alleen wat letterlijk dubbel is (de `sparePR`-afhandeling) naar één helper. Werk de doccomment van `Run` bij en verwijder de nu ongebruikte `RenderBehindBody`.
- [ ] **Stap 4:** draai `go test -race ./internal/pins/... ./internal/cli/...` en `go run ./cmd/lighthouse imports check`. Verwacht: PASS. Draai ook `go vet ./...`.
- [ ] **Stap 5: Commit** — `feat(pins): lane opent een draft-PR per plugin- of toolpin die achterloopt (#660)`.

## Task 6: Docs, fragment en dogfood

**Files:**
- Modify: `docs/pins.md` (tabel *De lane* :109 → draft-PR `pins: <naam> <versie> naar <doelversie>` op `pins/<naam>`; *Geen dubbel werk* :131-154 noemt dat PR-regels ook voor plugin en tool gelden; sectie *Plugin of tool: een issue* :198-214 → *Plugin of tool: een draft-PR*: lees de releasenotes in de PR, probeer lokaal en vink af, zet op ready en merge zelf; past de versie niet, sluit de PR met een reden en voor die versie komt er niets meer; een tussenversie laat je niet door `Closes` verstommen, want er is geen issue meer)
- Modify: `docs/architecture/meta.md:44,80` en het doccomment waaruit het wordt gegenereerd (`internal/pins/lane/body.go:1`); draai `go run ./cmd/lighthouse architecture generate` en daarna `go run ./cmd/lighthouse architecture check` (`internal/cli/architecture.go:47,73`; README.md bevat alleen het gegenereerde blok)
- Create: `changelog.d/issue-660-pins-lane-opent-een-draft-pr-per-plugin.md` (`---\ntype: changed\n---\nThe pins lane now opens a draft PR per plugin or tool pin that is behind upstream, instead of an issue.`)

- [ ] **Stap 1:** werk de docs bij zoals hierboven; de overgang (een open behind-issue van dezelfde pin wordt gesloten met een verwijzing naar de PR) staat generiek in één alinea in *De lane*; noem #637, #638 en #639 niet: ze zijn op 2026-12-06 met de hand gesloten en hun doelversies zijn ingehaald. Het deel van AC 4 dat hen noemt meldt de PR-body als achterhaald, met die reden.
- [ ] **Stap 2:** draai de architectuurgenerator en -check; verwacht: geen diff meer na de tweede run.
- [ ] **Stap 3:** draai `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null`. Verwacht: `No changes.` Zo niet, commit de installed copy mee.
- [ ] **Stap 4:** draai `[test_gate] command` uit `lighthouse.toml` en `lighthouse imports check`; verwacht: groen.
- [ ] **Stap 5: Commit** — `docs(pins): draft-PR voor plugin en tool, met fragment (#660)`.

---

## Zelfcontrole

- AC 1 → Task 4, 5 · AC 2 → Task 3 · AC 3 → Task 5 (Decide, sparePR, mens-gesloten) · AC 4 → Task 2, 5 · AC 5 → Task 6 · AC 6 → Task 5.
- Open vraag voor de uitvoerder, geen blokkade: bestaat `UpdatePRTitle` ergens al onder een andere naam (`grep -rn "title" internal/forge/write.go`)? Zo ja, hergebruik die in Task 1.
