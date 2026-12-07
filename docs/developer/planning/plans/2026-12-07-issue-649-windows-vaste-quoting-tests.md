# Windows-vaste quoting-tests (#649, AC3) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** De drie `stubbin.RequirePOSIX`-skips van de quoting-tests (#649, AC3) vervangen door tests die ook op Windows draaien, zodat de shell-quoting daar bewezen wordt in plaats van overgeslagen.

**Architecture:** Een pad met `\` of `"` is op Windows geen bestandsnaam (`\` scheidt, `"` is verboden). Eén helper `stubbin.HostileName()` geeft op POSIX de volledige vijandige naam (spatie, `\`, `"`, `'`) en op Windows de naam die daar wél bestaat (spatie en `'`). De drie tests gebruiken die naam en vergelijken `basename "$PWD"` in plaats van `pwd`, want Git-bash toont een Windows-pad als `/c/...`. De quoting van het `\` en `"` zelf blijft bewezen door POSIX-runs plus een string-assert op `shellWord` die op elk OS draait.

**Tech Stack:** Go, `internal/stubbin`, `bash -c`.

**Spec:** `docs/developer/planning/specs/2026-12-06-vijandige-tmpdir-design.md`, §3 en *Volgorde: vier PR's*. Issue #649, criterium 3: "Geen `t.Skip` en geen gewone `TMPDIR` voor één test".

## Global Constraints

- Geen `t.Skip` en geen `stubbin.RequirePOSIX` in de drie tests; ook geen gewone `TMPDIR` voor één test.
- Productiecode verandert niet: `pushCommand`, `shellWord` en de fix-hints zijn al gequote (#693, #733).
- Artefacten, commit-berichten en changelog-fragment in het Nederlands; code en commentaar volgens `[project] code_language`.
- Voor elke commit: `[test_gate] command` en `lighthouse imports check`.

## Review Focus

- Windows: `bash` op het PATH is Git-bash, niet WSL-bash; een WSL-`bash` ziet het pad anders. Check in `windows-measure.yml` welke `bash` er draait, en noem het in het commentaar van de helper als er een aanname in zit.
- Een test die op Windows groen is omdat de vijandige tekens ontbreken: de POSIX-run moet dezelfde test zijn, met de volledige naam, zodat de dekking op Linux niet daalt.
- `basename "$PWD"` moet een naam met spatie en `'` heel teruggeven (dus gequote gebruikt).

---

### Task 1: `stubbin.HostileName`

**Files:**
- Modify: `internal/stubbin/stubbin.go` (naast `RequirePOSIX`)
- Test: `internal/stubbin/stubbin_test.go`

**Interfaces:**
- Produces: `func HostileName() string` — op POSIX `lh link\x "q" it's`, op Windows `lh link x it's`. Altijd één pad-element (geen `/`).

- [ ] **Step 1: Schrijf de falende test** `TestHostileNameIsOneValidElement` in `stubbin_test.go`: `n := HostileName()`; maak `os.Mkdir(filepath.Join(t.TempDir(), n))` zonder fout; assert `!strings.ContainsAny(n, "/")`, `strings.Contains(n, " ")` en `strings.Contains(n, "'")`; op POSIX (`runtime.GOOS != "windows"`) ook `strings.ContainsAny(n, "\\\"")`.
- [ ] **Step 2: Draai** `go test ./internal/stubbin -run TestHostileName` — verwacht FAIL (`undefined: HostileName`).
- [ ] **Step 3: Implementeer** `HostileName` in `stubbin.go` met een `runtime.GOOS`-keuze tussen de twee constanten; commentaar in het Engels legt uit waarom Windows zonder `\` en `"` werkt.
- [ ] **Step 4: Draai** dezelfde test — verwacht PASS.
- [ ] **Step 5: Commit** `test(stubbin): HostileName, de vijandige padnaam die op elk OS bestaat (#649)`.

### Task 2: de drie tests

**Files:**
- Modify: `internal/dispatch/decide_test.go:2088-2105` (`TestPushCommandQuotesTheWorktree`)
- Modify: `internal/gate/node_test.go:365-392` (`TestNodeMissingModulesHintQuotesTheDir`)
- Modify: `internal/workplace/kennforge/orphan_test.go:165-190` (`TestCheckCloneRepairHintRunsInBash`)

**Interfaces:**
- Consumes: `stubbin.HostileName() string` uit Task 1.

- [ ] **Step 1: dispatch.** Verwijder de `RequirePOSIX`-regel. `dir := filepath.Join(t.TempDir(), stubbin.HostileName())`. Vervang ` && pwd` door ` && basename "$PWD"` en assert dat de uitvoer `stubbin.HostileName()` is. Voeg `TestShellWordHostileRoundTrip` toe, zonder bestandssysteem: `bash -c "printf %s " + shellWord(stubbin.HostileName())` geeft de naam terug (draait ook op Windows).
- [ ] **Step 2: gate.** Verwijder de `RequirePOSIX`-regel. `dir := stubbin.HostileName()` in plaats van de letterlijke naam. Vervang ` && pwd` door ` && basename "$PWD"` en vergelijk met `dir`.
- [ ] **Step 3: kennforge.** Verwijder de `RequirePOSIX`-regel. `cloneFixtureNamed(t, "odd dir"+string(filepath.Separator)+stubbin.HostileName()+"/lighthouse.git")` blijft een geneste naam; de rest van de test blijft staan (`git -C` neemt een Windows-pad).
- [ ] **Step 4: Draai** `go test ./internal/dispatch ./internal/gate ./internal/workplace/kennforge ./internal/stubbin` — verwacht PASS; en onder de vijandige map: `TMPDIR='/tmp/hos tile\dir' go test` van dezelfde pakketten — verwacht PASS.
- [ ] **Step 5: Controleer Windows:** `GOOS=windows go vet ./internal/dispatch ./internal/gate ./internal/workplace/kennforge ./internal/stubbin` — verwacht geen uitvoer. `grep -n RequirePOSIX` in de drie bestanden — verwacht geen treffers.
- [ ] **Step 6: Mutatiecheck:** haal tijdelijk de quoting uit `shellWord` (dispatch) weg; verwacht dat `TestPushCommandQuotesTheWorktree` en `TestShellWordHostileRoundTrip` falen; zet terug.
- [ ] **Step 7: Commit** `test: de drie quoting-tests draaien ook op Windows, zonder skip (#649)`.

### Task 3: changelog en afronden

**Files:**
- Create: `changelog.d/quoting-tests-windows.md`

- [ ] **Step 1:** Fragment in de vorm van de andere fragmenten (`type: changed`, Nederlandse zin): de drie quoting-tests draaien ook op Windows.
- [ ] **Step 2:** `lighthouse imports check` en `[test_gate] command` — verwacht groen.
- [ ] **Step 3: Commit** `docs(changelog): fragment voor Windows-vaste quoting-tests (#649)`.
