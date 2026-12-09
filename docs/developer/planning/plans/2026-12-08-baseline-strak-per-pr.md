# Baseline strak per PR — implementatieplan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Doel:** `lighthouse complexity check --require-tight` maakt een gedaalde teller rood, en de CI van
lighthouse en de adopterdocs gebruiken die vlag.

**Architectuur:** Een bool `RequireTight` op `complexity.Options`. `Run` laat `counterHints`
melden of er een teller daalde en telt dat als rood wanneer de vlag staat. Alleen het subcommando
`check` kent de vlag. De rest is twee CI-regels, een pin-test, docs en een changelog-fragment.

**Tech stack:** Go, cobra, GitHub Actions-YAML.

**Spec:** [2026-12-08-baseline-strak-per-pr-design.md](../specs/2026-12-08-baseline-strak-per-pr-design.md)

## Globale eisen

- Vlagnaam precies `--require-tight`, alleen op `check`; `show` en `tighten` kennen hem niet.
- De drop-regel blijft letterlijk `<taal>.<as> dropped from <base> to <gemeten>: run lighthouse complexity tighten`.
- Exitcodes: `0` groen, `1` rood, `3` niet meetbaar (`gate.Unchecked`). Rood wint van `3`, zoals nu.
- Zonder de vlag verandert er niets: de Stop-hooks onder `pack/go/hooks/` en `pack/node/hooks/` blijven ongemoeid.
- Een ontbrekende baselinesectie blijft onder de vlag een hint (`no baseline for <taal>: …`), niet rood.
- Nieuwe Go-code blijft onder cyclomatisch 10 en cognitief 15 waar dat kan; de baseline mag niet stijgen.
- Voor elke commit: `lighthouse imports check`, en de `commit-test-gate` draait `[test_gate] command`.
- Artefacten (docs, commits, changelog) in het Nederlands, behalve het changelog-fragment: dat volgt de bestaande Engelse fragmenten.

## Review-focus

1. Een as die niet gemeten is (gedeeltelijke meting, 0 tegen 5) is onder de vlag geen drop en dus niet rood — test in taak 1.
2. Een gedaalde Go-teller met een onmeetbare Node-taal onder de vlag: exit `1`, en stderr noemt Node nog als `COULD NOT CHECK` — test in taak 1.
3. Een actieve taal zonder sectie onder de vlag: groen met de `--init`-hint — test in taak 1.
4. `show --require-tight` en `tighten --require-tight`: exit `3` als vlagfout, niet cobra's `1` — test in taak 1.
5. De Node-baseline van lighthouse is nu misschien niet strak; dan wordt de eigen PR rood zodra de vlag in `ci.yml` staat — stap in taak 2.

---

### Taak 1: `--require-tight` in `complexity` en de CLI

**Bestanden:**
- Wijzig: `internal/complexity/run.go` (`Options`, `counterHints`, `Run`)
- Wijzig: `internal/cli/complexity.go` (`newComplexityCommand`, `newComplexitySub`, `runComplexity`)
- Test: `internal/complexity/run_test.go`, `internal/cli/complexity_test.go`

**Interfaces:**
- Produceert: `complexity.Options.RequireTight bool`; `func (s session) counterHints(b Baseline) bool`
  (true als minstens één gemeten as onder zijn baseline zit; de sectieloze-taal-hint telt niet mee).
- CLI: `lighthouse complexity check [--lang go|node]... [--require-tight]`.

- [ ] **Stap 1: Schrijf de falende tests in `internal/complexity/run_test.go`**

Hergebruik `judge`, `rootWith`, `goOnly`, `goBaseline`, `cognitiveScores`, `goScore`, `hasLine`.

```go
func TestRunRequireTightDropIsRed(t *testing.T) {
	o := goOnly(cognitiveScores(2))
	o.RequireTight = true
	code, out, _ := judge(t, rootWith(t, goBaseline), o, Run)
	want := "go.cognitive_over_15 dropped from 3 to 2: run lighthouse complexity tighten"
	if code != 1 || !hasLine(out, want) {
		t.Errorf("exit %d, stdout %q; want 1 with %q", code, out, want)
	}
}

func TestRunRequireTightEqualIsGreen(t *testing.T) {
	o := goOnly(cognitiveScores(3))
	o.RequireTight = true
	if code, out, _ := judge(t, rootWith(t, goBaseline), o, Run); code != 0 || strings.Contains(out, "dropped") {
		t.Errorf("exit %d, stdout %q; want 0 without a drop line", code, out)
	}
}
```

Plus, elk met `o.RequireTight = true`:
- `TestRunRequireTightUnmeasuredAxisIsNoDrop`: baseline `[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 5\n` (cyclomatic 0, anders daalt de gemeten as van 1 naar 0 en is de uitkomst rood), geen scores, `UncheckedError{Lang: LangGo, Axis: Cognitive, Reason: "no plugin"}` → exit `3`, stdout zonder `go.cognitive_over_15`.
- `TestRunRequireTightUncheckedOnlyStaysThree`: `goOnly(nil, UncheckedError{Lang: LangGo, Reason: "boom"})` → exit `3`, stdout zonder `dropped`.
- `TestRunRequireTightDropWinsOverUncheckedLang`: `Langs: {LangGo, LangNode}`, Go gemeten met `cognitiveScores(2)`, Node `UncheckedError{Lang: LangNode, Reason: "no node_modules"}`, baseline met `[go]` uit `goBaseline` en een `[node]`-sectie → exit `1`, de Go-drop-regel op stdout, `complexity: COULD NOT CHECK — node` op stderr.
- `TestRunRequireTightNoSectionIsGreen`: baseline zonder `[go]`-sectie maar geldig voor een andere taal (zie `TestRunNoSectionForActiveLang` voor de vorm) → exit `0`, regel `no baseline for go: run lighthouse complexity tighten --init`.

`TestRunCounterDropHints` blijft ongewijzigd: zonder vlag is een drop exit `0`.

- [ ] **Stap 2: Draai de tests en zie ze falen**

Run: `go test ./internal/complexity/ -run 'TestRunRequireTight' -v`
Verwacht: build-fout `o.RequireTight undefined`.

- [ ] **Stap 3: Implementeer**

`Options` krijgt `RequireTight bool` met een doc-regel. `counterHints` geeft `bool` terug. In `Run`:
`dropped := s.counterHints(b)` en `red = red || (o.RequireTight && dropped)`. Volgorde van de uitvoer
ongewijzigd: eerst de rises, dan de hints.

- [ ] **Stap 4: Draai de tests en zie ze slagen**

Run: `go test -race ./internal/complexity/`
Verwacht: `ok`.

- [ ] **Stap 5: Schrijf de falende CLI-tests in `internal/cli/complexity_test.go`**

Hergebruik `newImportsRepo`, `execComplexity`, `fakeGoMeasure`. Een gedaalde teller heeft een
baseline nodig in de repo van `newImportsRepo`: schrijf `complexity-baseline.toml` met
`[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 1\n` en meet nul scores.

- `TestComplexityCheckRequireTight`: `check --lang go` → code `0`; `check --lang go --require-tight` → code `1` en stdout bevat `go.cognitive_over_15 dropped from 1 to 0`.
- `TestComplexityRequireTightOnlyOnCheck`: `show --require-tight` en `tighten --require-tight` → elk code `3`, stderr bevat `unknown flag: --require-tight` (een vlagfout, geen ontbrekende baseline).

- [ ] **Stap 6: Draai en zie ze falen**

Run: `go test ./internal/cli/ -run 'TestComplexity(CheckRequireTight|RequireTightOnlyOnCheck)' -v`
Verwacht: `TestComplexityCheckRequireTight` faalt, `--require-tight` is een onbekende vlag (code 3 waar 1 verwacht). `TestComplexityRequireTightOnlyOnCheck` is een regressiepin en slaagt al.

- [ ] **Stap 7: Implementeer de vlag**

Alleen `check` registreert `--require-tight` (`"fail when a counter dropped below its baseline: run tighten in the same PR"`).
`runComplexity` zet `o.RequireTight` vóór `complexityTune`. De vorm van het doorgeven (een extra bool
of een klein struct naast `init`) is vrij; houd de functies onder de complexiteitsgrens.

- [ ] **Stap 8: Draai de tests en de eigen meting**

Run: `go test -race ./internal/complexity/ ./internal/cli/ && go run ./cmd/lighthouse complexity check --lang go --require-tight && lighthouse imports check`
Verwacht: `ok` voor beide packages, de check exit `0` zonder `dropped`, imports schoon. Daalde een teller door deze wijziging, draai dan `go run ./cmd/lighthouse complexity tighten --lang go` en neem `complexity-baseline.toml` mee in de commit.

- [ ] **Stap 9: Commit**

```bash
git add internal/complexity/run.go internal/complexity/run_test.go internal/cli/complexity.go internal/cli/complexity_test.go
git commit -m "feat(complexity): check --require-tight maakt een gedaalde teller rood (#761)"
```

### Taak 2: CI van lighthouse draait met `--require-tight`

**Bestanden:**
- Wijzig: `.github/workflows/ci.yml` (job `go`: de stap `complexity check --lang go`; job `web`: de stap `complexity check --lang node`, en het commentaar erboven)
- Test: `internal/repopins/workflows_test.go` (`TestCIChecksComplexityInGoAndWeb`)

**Interfaces:**
- Consumeert: de vlag uit taak 1.

- [ ] **Stap 1: Pas de pin-test aan**

In `TestCIChecksComplexityInGoAndWeb`: verwacht
`- run: go run ./cmd/lighthouse complexity check --lang go --require-tight` en
`- run: go run ./cmd/lighthouse complexity check --lang node --require-tight\n        working-directory: .\n`.
Werk de "A production change that fails this test"-zin bij: ook het weglaten van `--require-tight` breekt hem.
De `strings.Index`-check op `complexity check --lang node` blijft kloppen.

- [ ] **Stap 2: Draai en zie hem falen**

Run: `go test ./internal/repopins/ -run TestCIChecksComplexityInGoAndWeb -v`
Verwacht: FAIL, de nieuwe tekst ontbreekt in `ci.yml`.

- [ ] **Stap 3: Pas `ci.yml` aan**

Voeg `--require-tight` toe aan beide stappen. Het commentaar boven de Go-stap noemt dat een
gedaalde teller rood is (#761) en dat `ci.yml` alleen op `pull_request` draait, zodat `main` niet
rood wordt van twee PR's die allebei verlaagden.

- [ ] **Stap 4: Controleer dat de eigen baselines strak staan**

Run: `go test -race ./internal/repopins/ && (cd web && npm ci) && go run ./cmd/lighthouse complexity check --lang node --require-tight`
Verwacht: `ok`, en exit `0` zonder `dropped`. Exit `1` met een drop-regel: draai
`go run ./cmd/lighthouse complexity tighten --lang node` en commit `complexity-baseline.toml` mee.

- [ ] **Stap 5: Commit**

```bash
git add .github/workflows/ci.yml internal/repopins/workflows_test.go
# stond complexity-baseline.toml door Stap 4 gewijzigd (tighten), voeg die ook toe
git commit -m "ci(complexity): complexity check met --require-tight in go en web (#761)"
```

### Taak 3: docs en changelog

**Bestanden:**
- Wijzig: `docs/complexity.md`
- Maak: `changelog.d/complexiteit-require-tight.md`

- [ ] **Stap 1: `docs/complexity.md`**

- Regel 8, de gebruiksregel: `[--require-tight]` erbij, met de kanttekening dat alleen `check` hem kent.
- Sectie *De drie subcommando's*, deel `check`: met `--require-tight` is een teller onder zijn baseline rood (exit `1`) met de `dropped`-regel; zonder blijft het een hint. Een ontbrekende sectie blijft een hint.
- Sectie *Exitcodes*: de rij voor `1` noemt ook de gedaalde teller onder `--require-tight`.
- Regel 111 ("Je verlaagt de baseline met …"): in CI dwingt `--require-tight` dat af in de PR die de teller verlaagde.
- Sectie *De CI-stap voor een adopter*: het fragment wordt `- run: lighthouse complexity check --require-tight`, plus: draai de stap op `pull_request`, niet op een push naar `main`. Twee PR's die allebei verlagen laten de baseline te hoog; de volgende PR is dan rood en `lighthouse complexity tighten` plus een commit lost het op.
- Sectie *Beginnen met schuld*, stap 4: verwijs naar de vlag in CI.

- [ ] **Stap 2: Changelog-fragment**

```markdown
---
type: added
---
`lighthouse complexity check --require-tight` fails when a counter dropped below `complexity-baseline.toml`, so the PR that lowers the count also lowers the baseline with `lighthouse complexity tighten`. Lighthouse's own CI uses it; adopters add the flag to their CI step on `pull_request` (see `docs/complexity.md`).
```

- [ ] **Stap 3: Commit**

```bash
git add docs/complexity.md changelog.d/complexiteit-require-tight.md
git commit -m "docs(complexity): --require-tight in CI bij lighthouse en adopters (#761)"
```

- [ ] **Stap 4: Controleer het fragment zoals CI dat doet**

Run: `go run ./ci/changelog check --base origin/main --head HEAD`
Verwacht: exit `0`. De `md-link-check`-hook heeft de links in `docs/complexity.md` al bij de write gecontroleerd.
