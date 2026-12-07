# Complexiteitsschuld 4/6 — implementatieplan

> **Voor agentic workers:** gebruik `superpowers:subagent-driven-development` (aanbevolen) of `superpowers:executing-plans`. Stappen gebruiken checkboxes (`- [ ]`).

**Doel:** 44 gocognit-functies uit het issue plus 5 gocyclo-functies die het issue-meetcommando óók meldt (49 bevindingen in totaal) in tien packages onder gocyclo ≤ 20 en gocognit ≤ 25 brengen, zonder gedragswijziging.

**Architectuur:** pure refactor per functie: een beslissing verhuist achter een kleine helper in hetzelfde package (zie `lighthouse-go-standard`, *deepen, don't split*: geen ketens `step1(a,b,c)`/`step2(...)` die lokale state doorgeven). Tests blijven ongewijzigd; bij testfuncties verhuist alleen de lus-inhoud naar helpers of `t.Run`-tabellen, met behoud van subtest-namen en asserts.

**Stack:** Go, golangci-lint v2.15.0 (gocyclo, gocognit), `go test -race`.

**Spec:** [issue #665](https://github.com/CorneeldH/lighthouse/issues/665), de AC gelden als spec.

## Globale randvoorwaarden

- Alleen de packages `internal/bashwrites`, `commitgate`, `hooks`, `importcheck`, `lintcheck`, `packcontract`, `packs`, `pins`, `pins/lane`, `repopins` aanraken (plus `changelog.d/`). Nieuwe helpers staan in hetzelfde package.
- Geen `//nolint`, geen build-tag, geen wijziging in `.golangci.yml`. Geen test afzwakken, overslaan of verwijderen.
- Foutmeldingen letterlijk gelijk (tests en docs pinnen ze, o.a. `repopins.TestAgentGuideFailureMessagesArePrinted`).
- Volgorde van `p.Units` in `packs.Load` en de voorrang van takken in `(*lexer).run` blijven gelijk.
- Nieuwe pure helper met eigen beslislogica krijgt een table-driven test; een puur verplaatste testlus niet.
- Artefacten (commits) in het Nederlands; het changelog-fragment is Engels (`docs/releasing.md`), Conventional Commits, één commit per taak.

## Review Focus

- `packs.Load`: volgorde van `Units` en exacte foutteksten ("unknown file", "unknown directory", "a workflow is workflows/<name>.yml").
- `(*lexer).run`: `&&` vóór `&>` vóór `&`, `||` vóór `|`, `;;` vóór `;`.
- `bashwrites.TestFixtures`: vroege `return` bij `"raises"` en de `default`-tak met `t.Fatalf("unknown kind")`.
- Subtest-namen (`c.Name`) van fixture-tests blijven gelijk.
- Foutmeldingen in `internal/` die docs aanhalen blijven verbatim in de niet-testbron.

## Meten (voor elke taak)

Eenmalig configbestand buiten de repo (scratchpad of `/tmp`), inhoud uit het issue (gocyclo 20, gocognit 25, `build-tags: [e2e, canary]`, `max-issues-per-linter: 0`, `max-same-issues: 0`):

```bash
golangci-lint run -c /tmp/complexity.yml ./internal/bashwrites/... ./internal/commitgate/... ./internal/hooks/... ./internal/importcheck/... ./internal/lintcheck/... ./internal/packcontract/... ./internal/packs/... ./internal/pins/... ./internal/repopins/...
```

Elke taak: meten (rood voor haar functies), refactoren, `go test -race ./internal/<pkg>/...`, meten (groen voor haar functies), `lighthouse imports check`, commit.

## Taak 0: nulmeting

- [ ] Schrijf `/tmp/complexity.yml`, draai het meetcommando; verwacht 49 bevindingen: 44 gocognit (de lijst uit het issue) plus 5 gocyclo die het issue niet noemt: `commitgate/pre.go:63 Pre` (21), `lintcheck/ciflags.go:364 scriptRun` (28), `lintcheck/ciflags.go:463 unwrap` (51), `lintcheck/ciflags.go:904 lockfileInstall` (23), `pins/lane/lane_test.go:376 TestRun_ignoresMarkersOfOtherAuthors` (21). Taken 3, 6 en 9 dekken die vijf mee. Draai `go test -race` op de tien packages als groene uitgangssituatie.

## Taak 1: `internal/packs/packs.go` (5 functies)

**Bestanden:** wijzig `packs.go` (`Load` 105, `skillUnits` 37, `parseHooks` 41, `parseRequires` 27, `IsInstallPath` 26).

- [ ] **Stap 1:** `Load`: haal de top-level-bestandentak (if-keten op `rel` binnen `if !nested`: requires/permissions/detect/guards/levels/fragment/headings) en de `switch top`-tak (templates/workflows/agents/instructions) uit de `WalkDir`-closure naar kleine methodes of functies per tak, in stijl van bestaande `collectSkill` en `fileUnit`. Directory-validatie krijgt een eigen helper. Visiteervolgorde en foutteksten ongewijzigd.
- [ ] **Stap 2:** `skillUnits`, `parseHooks`, `parseRequires`, `IsInstallPath`: per functie de herhaalde of geneste beslissing achter een helper (lees eerst de body; kies de splitsing per beslissing, geen stappenketens).
- [ ] **Stap 3:** meten + `go test -race ./internal/packs/... ./internal/initcmd/... ./internal/manifest/...`; `go run ./cmd/lighthouse init --upgrade` moet `No changes.` geven (`Load` voedt `init`).
- [ ] **Stap 4:** commit `refactor(packs): Load en parsers onder de complexiteitsgrens (#665)`.

## Taak 2: `internal/packs` testfuncties

**Bestanden:** `calls_test.go` (`TestHardReferencesToOffSkillsAreConditional` 29), `core_test.go` (`TestLanguagePacks` 36). Bestaande helpernamen: `loadAllPacks`, `resolveEveryLevel`, `skillTexts`, `allCalls`, `containsString`.

- [ ] Verplaats lusinhoud naar helpers (of `t.Run` per geval met dezelfde asserts); meten, `go test -race ./internal/packs/...`, commit `refactor(packs): testfuncties onder de complexiteitsgrens (#665)`.

## Taak 3: `internal/lintcheck` (7 + 3 gocyclo-functies)

**Bestanden:** `ciexit.go` (`(*lexer).run` 45), `ciflags.go` (`actionCalls` 26, `judgeRuff` 33, `judgeGolangci` 27, `judgeShellcheck` 34), `lintcheck.go` (`Run` 34), `shell.go` (`rcDisabled` 30); extra gocyclo in `ciflags.go`: `scriptRun` (28), `unwrap` (51, groot: per wrapper-soort een helper, tabel of `switch` met één functie per tak), `lockfileInstall` (23). Meet gocyclo én gocognit.

- [ ] **Stap 1:** `(*lexer).run`: per tekenklasse een methode (quote, backslash, `$`, backtick, `&`, `|`, `;`, redirect) naast bestaande `doubleQuoted`/`substitution`; `run` blijft een dunne `switch`. Voorrang `&&`/`&>`/`&`, `||`/`|`, `;;`/`;` blijft.
- [ ] **Stap 2:** `judge*` delen signatuur `(args []string, dir string) (Verdict, string)`; extraheer wat ze delen naar één helper in `ciflags.go`, met table-driven test als die beslislogica bevat. `actionCalls`, `Run`, `rcDisabled`: per beslissing een helper.
- [ ] **Stap 3:** meten, `go test -race ./internal/lintcheck/...`, commit `refactor(lintcheck): functies onder de complexiteitsgrens (#665)`.

## Taak 4: `internal/bashwrites` productie (4 functies)

**Bestanden:** `dispatch.go` (`dispatch` 35), `pool.go` (`rootPool` 38), `pre.go` (`runPre` 38), `roots.go` (`DeriveRoots` 32). Alle bestaande functienamen in deze bestanden zijn bezet; kies unieke namen. Helpers die `*Outcome` meekrijgen: patroon `reportVerdict`/`cannotLeft`/`vanished`.

- [ ] Lees elke body, extraheer per beslissing een helper; meten; `go test -race ./internal/bashwrites/...`; commit `refactor(bashwrites): dispatch, pool, pre en roots onder de grens (#665)`.

## Taak 5: `internal/bashwrites/fixtures_test.go`

- [ ] `TestFixtures` (78): per `c.Kind` (porcelain/diff_tree, reflog, commits, classify, marker_key, derive_roots, project_filter) een `run<Kind>Case(t, c)`-helper of een `map[string]func`; de `default`-tak met `t.Fatalf("unknown kind")`, de vroege `return` bij `"raises"` en de subtest-namen blijven. Testnamen niet botsen met `sortedKeys`, `sortedCopy`, `mustJSON`, `soon`, `eq`, `writeManifest`, `mergeConflict`.
- [ ] Meten, test (`!windows`-bestand, alleen Linux lokaal), commit `refactor(bashwrites): TestFixtures per kind opgesplitst (#665)`.

## Taak 6: `internal/commitgate` (5 + 1 gocyclo-functie)

**Bestanden:** `base.go` (`readHeads` 35), `imports.go` (`(*Gate).runImports` 29), `fixtures_test.go` (`runBaseCase` 40, `TestFixtures` 58); extra gocyclo: `pre.go` `Pre` (21). Bestaand: `readCases`, `fillAll`, `sameStrings`.

- [ ] Extraheer helpers; meten; `go test -race ./internal/commitgate/...`; commit `refactor(commitgate): functies onder de complexiteitsgrens (#665)`.

## Taak 7: `internal/hooks` (4 functies)

**Bestanden:** `mdlinkcheck.go` (`mdLinkCheck` 28), `workflowpushgate.go` (`WorkflowPushGate` 30, `checkPush` 28, `pushSpecs` 28).

- [ ] Extraheer helpers per beslissing; meten; `go test -race ./internal/hooks/...`; commit `refactor(hooks): mdlinkcheck en workflowpushgate onder de grens (#665)`.

## Taak 8: `internal/importcheck` (4 functies)

**Bestanden:** `golang.go` (`goImports` 26, `parseTidyDiff` 35), `importcheck.go` (`Run` 27), `golang_test.go` (`TestGoCheckerLocatesImports` 26). Testhelpers bezet: `goEnv`, `writeTree`, `run`.

- [ ] Extraheer helpers; meten; `go test -race ./internal/importcheck/...`; commit `refactor(importcheck): functies onder de complexiteitsgrens (#665)`.

## Taak 9: `internal/pins` en `internal/pins/lane` (6 + 1 gocyclo-functie)

**Bestanden:** `pins/localplugin.go` (`MeasurePlugin` 26), `pins/sources_test.go` (`TestFindSourcePins_missingOrInvalidFieldIsError` 26), `lane/branch.go` (`applyChange` 27), `lane/lane.go` (`(*runner).source` 26), `lane/merge.go` (`MergeSource` 36), `lane/lane_test.go` (`TestRun_endToEndFixtures` 36); extra gocyclo: `lane_test.go` `TestRun_ignoresMarkersOfOtherAuthors` (21). Bestaande testhelpers: `writeFile`, `skillDoc`, `upstreamMeta`, `fixtureSources`, `e2eRepo`, `runEnv`, `items`, `only`, `pull`, `issueTitle`, `forgeItem`, `onlyPosts`, `fileURL`.

- [ ] Extraheer helpers; meten; `go test -race ./internal/pins/...`; commit `refactor(pins): functies onder de complexiteitsgrens (#665)`.

## Taak 10: `internal/packcontract/skills_test.go` (6 testfuncties)

`TestReferencedFilesExist` 36, `TestSkillLinksResolve` 57, `TestOptionalStepsGuarded` 33, `TestEveryWritingGhCommandNamesTheRepo` 30, `TestChainSkillsDoNotCallGhForForgeOperations` 39, `TestForgeReferenceMentionsNoGlabCommand` 28. Het package heeft veel helpernamen (`units`, `packOf`, `visible`, `sortedTexts`, `joinedText`, `guarded`, `isFile`, `paragraphs`, `installSkills`, `requires`, `h2OutsideFences`, plus `helpers_test.go`); één taak, unieke namen.

- [ ] Extraheer per test de gecontroleerde regel naar een helper; meten; `go test -race ./internal/packcontract/...`; commit `refactor(packcontract): skills-tests onder de complexiteitsgrens (#665)`.

## Taak 11: `internal/repopins/docs_test.go`

- [ ] `TestAgentGuideFailureMessagesArePrinted` (27): helper voor de binnenlus; bestaande: `section`, `codeSpans`, `fencedBlocks`, `sortedKeys`, `read`, `agentSection`, `failureMessages`, `nonTestGoSource`. Meten, `go test -race ./internal/repopins/...`, commit `refactor(repopins): doc-test onder de complexiteitsgrens (#665)`.

## Taak 12: afronding

- [ ] Meetcommando uit het issue: nul bevindingen. `golangci-lint run ./...` met bestaande `.golangci.yml`: nul. `go test -race ./...` groen. `go run ./cmd/lighthouse init --upgrade`: `No changes.` `git diff --stat origin/main` raakt alleen de tien packages, dit plan en `changelog.d/`.
- [ ] Voeg `changelog.d/issue-665-complexiteitsschuld-4-6-internal-packs.md` toe (naam = branch, `docs/releasing.md`; front matter `type: internal`, één Engelse zin); commit `docs(changelog): fragment voor #665`.
