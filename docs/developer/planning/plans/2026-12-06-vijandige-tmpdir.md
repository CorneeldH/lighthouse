# Vijandige TMPDIR — implementatieplan

> **Voor agents:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkboxen (`- [ ]`).

**Doel:** de Go-tests op Linux draaien met een `TMPDIR` via een symlink met een spatie en een backslash in de naam, zodat macOS- en Windows-padfouten rood worden op de PR die ze veroorzaakt.

**Architectuur:** CI zet de vijandige `TMPDIR` per stap in de jobs `go-test` en `secret-scan`. De reparaties gaan via twee kleine hulpmiddelen: `testpath.RealTempDir` voor tests en een nieuw package `dirglob` voor productiecode die nu `filepath.Glob` op een samengesteld pad doet. De go-standard-skill in de pack krijgt drie valkuilen.

**Tech stack:** Go (stdlib), GitHub Actions, de pack-skill `go-standard`.

**Spec:** [2026-12-06-vijandige-tmpdir-design.md](../specs/2026-12-06-vijandige-tmpdir-design.md)

## Algemene randvoorwaarden

- Worktree: `/home/corneel/repositories/lighthouse/.claude/worktrees/fix-vijandige-tmpdir`, branch `fix-vijandige-tmpdir`. Elk shellcommando begint met `cd` daarheen.
- Geen `t.Skip` en geen gewone `TMPDIR` voor één test om groen te worden. Weigert een extern hulpmiddel zelf een spatie of backslash: stop en vraag het de gebruiker.
- De `go test`-regels in `ci.yml` blijven letterlijk gelijk (`go test -race -shuffle=on ./...` en `go test -race -shuffle=on ./internal/checkpointscan/... ./internal/cli/`); `internal/repopins/workflows_test.go` pint ze.
- De e2e-tests (`-tags e2e`), pytest en de lokale test-gate krijgen geen vijandige `TMPDIR`.
- Vóór elke commit met Go: `lighthouse imports check` (naast de test-gate).
- Commits als Conventional Commits, in het Nederlands, met `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Nooit `--no-verify`.
- Een wijziging onder `pack/`: daarna `go run ./cmd/lighthouse init --upgrade` en de geïnstalleerde kopie meecommitten.

De vijandige omgeving voor lokale verificatie heet hieronder **HOSTILE**:

```bash
H=$(mktemp -d); mkdir "$H/real" "$H/gotmp"; ln -s real "$H/lh link\\x"
export TMPDIR="$H/lh link\\x" GOTMPDIR="$H/gotmp"
```

`$H` moet buiten een git-checkout liggen (`mktemp -d` onder `/tmp` is goed).

## Aandachtspunten voor de review

1. Een map met een glob-teken (`[`, `*`, `?`, `\`) of een spatie in het pad: `dirglob.Glob` vindt de entries toch (test in taak 2).
2. Een map die niet bestaat of niet leesbaar is: `dirglob.Glob` geeft `nil, nil`, zoals `filepath.Glob` (test in taak 2).
3. Een entry die een symlink naar een map is (een skill die als symlink geïnstalleerd is): `Glob(dir, "*", "SKILL.md")` vindt hem, zoals `filepath.Glob` deed (test in taak 2).
4. De e2e-stap in `secret-scan` draait ná de Go-stap: hij mag de vijandige `TMPDIR` niet erven (env op stapniveau, niet via `$GITHUB_ENV`; controle in taak 4).
5. Op Windows is `\` een scheidingsteken: `dirglob` mag het patroon nooit op het hele pad toepassen, alleen op de naam (volgt uit het ontwerp van taak 2; Windows-meting na de merge).

---

### Taak 1: `testpath.RealTempDir` en de lokale kopieën weg

**Bestanden:**
- Wijzig: `internal/testpath/testpath.go`
- Test: `internal/testpath/testpath_test.go`
- Wijzig: `internal/agentaudit/sources_test.go:137-145` (verwijder `resolvedTempDir`, aanroepen naar `testpath.RealTempDir`)
- Wijzig: `internal/checkpointscan/ledger_test.go:53-60` (verwijder `realTempDir`, aanroepen naar `testpath.RealTempDir`)

**Interfaces:**
- Levert: `func RealTempDir(t testing.TB) string` in package `testpath`.

- [ ] **Stap 1: Schrijf de falende test** `TestRealTempDirResolvesSymlinks` in `internal/testpath/testpath_test.go`: maak een echte map `real` en een symlink `link` ernaar onder een `t.TempDir()`, `t.Setenv("TMPDIR", link)`, roep in een subtest `RealTempDir(t)` aan. Asserties: het resultaat begint met `filepath.EvalSymlinks(real)` + scheidingsteken, en `filepath.EvalSymlinks(got) == got`. Op Windows slaat de test over met de reden "TMPDIR wordt op Windows niet gelezen" (`os.TempDir` leest daar `TMP`/`TEMP`).
- [ ] **Stap 2: Draai hem en zie hem falen**
  Run: `go test ./internal/testpath/ -run TestRealTempDirResolvesSymlinks`
  Verwacht: FAIL, `undefined: RealTempDir`.
- [ ] **Stap 3: Implementeer `RealTempDir(t testing.TB) string`**: `filepath.EvalSymlinks(t.TempDir())`, `t.Fatal` bij een fout. Doc-comment: op macOS ligt `t.TempDir()` onder de symlink `/var` → `/private/var`; gebruik hem als de test een pad vergelijkt met wat `git` of de code teruggeeft.
- [ ] **Stap 4: Vervang `resolvedTempDir` en `realTempDir`** door `testpath.RealTempDir` en verwijder beide functies.
- [ ] **Stap 5: Draai de tests**
  Run: `go test -race ./internal/testpath/ ./internal/agentaudit/ ./internal/checkpointscan/...`
  Verwacht: `ok` voor alle drie.
- [ ] **Stap 6: Commit**: `test(testpath): RealTempDir als gedeelde opgeloste tempdir`

### Taak 2: package `dirglob` en de negen glob-plekken

**Bestanden:**
- Maak: `internal/dirglob/dirglob.go`
- Test: `internal/dirglob/dirglob_test.go`
- Wijzig: `internal/triage/judgment.go:111` en `:127`, `internal/transcripts/transcripts.go:61`, `internal/hooks/permissioncheck.go:110`, `internal/pins/sources.go:63`, `internal/workplace/transcriptdelta.go:52`, `internal/workplace/transcript.go:104`, `internal/workplace/kennforge/mirror.go:147`, `internal/usageguard/decide.go:150`

**Interfaces:**
- Levert: `func Glob(dir, pattern string, tail ...string) ([]string, error)` in package `dirglob`. Leest de entries van `dir`; voor elke naam die `filepath.Match(pattern, naam)` matcht het pad `filepath.Join(dir, naam, tail...)`, alleen als dat pad bestaat (`os.Lstat`). Gesorteerd. Een leesfout op `dir` (ook: bestaat niet) geeft `nil, nil`; een ongeldig patroon geeft `filepath.ErrBadPattern`. `pattern` bevat geen scheidingsteken. Package-comment: waarom niet `filepath.Glob` (het mapdeel wordt als patroon gelezen; `\`, `[`, `*` in de map breken de match).

- [ ] **Stap 1: Schrijf de falende tests** in `internal/dirglob/dirglob_test.go`, elk met een basis `base := t.TempDir()` en daaronder een map `filepath.Join(base, "a [b] *c\\d")` (op Windows zonder `\`):
  - `TestGlobMatchesNamesUnderAMetaDir`: bestanden `x.jsonl`, `y.jsonl`, `z.txt` → `Glob(dir, "*.jsonl")` == `[dir/x.jsonl, dir/y.jsonl]`.
  - `TestGlobTailMustExist`: submappen `s1/SKILL.md`, `s2/` (leeg) → `Glob(dir, "*", "SKILL.md")` == `[dir/s1/SKILL.md]`.
  - `TestGlobFollowsASymlinkedEntry`: `s3` is een symlink naar een map met `SKILL.md` → zit in het resultaat van `Glob(dir, "*", "SKILL.md")` (overslaan op Windows).
  - `TestGlobMissingDirIsEmpty`: `Glob(filepath.Join(base, "nope"), "*")` == `nil, nil`.
  - `TestGlobBadPattern`: `Glob(dir, "[")` geeft `filepath.ErrBadPattern` (`errors.Is`).
- [ ] **Stap 2: Draai ze en zie ze falen**
  Run: `go test ./internal/dirglob/`
  Verwacht: FAIL, package bestaat niet of `undefined: Glob`.
- [ ] **Stap 3: Implementeer `Glob`** met `os.ReadDir` (al gesorteerd), `filepath.Match` per naam, `os.Lstat` op het samengestelde pad. Controleer het patroon één keer vooraf (`filepath.Match(pattern, "")`), zodat een ongeldig patroon ook bij een lege map een fout geeft.
- [ ] **Stap 4: Draai de tests**
  Run: `go test -race ./internal/dirglob/`
  Verwacht: `ok`.
- [ ] **Stap 5: Vervang de negen aanroepen.** Per plek de vertaling:
  - `filepath.Glob(filepath.Join(X, "subagents", "*.jsonl"))` → `dirglob.Glob(filepath.Join(X, "subagents"), "*.jsonl")` (transcripts, permissioncheck, transcriptdelta, transcript, mirror).
  - `filepath.Glob(filepath.Join(skillDir, ".claude", "skills", "*", "SKILL.md"))` → `dirglob.Glob(filepath.Join(skillDir, ".claude", "skills"), "*", "SKILL.md")`; idem voor `install, "skills"`.
  - `filepath.Glob(filepath.Join(packDir, "*", "skills"))` → `dirglob.Glob(packDir, "*", "skills")`.
  - `filepath.Glob(filepath.Join(d.State, "*.done"))` → `dirglob.Glob(d.State, "*.done")`.
  Foutafhandeling en genegeerde fouten blijven zoals ze zijn.
- [ ] **Stap 6: Bewijs met HOSTILE dat de twee gevonden fouten weg zijn**
  Run (in HOSTILE): `go test ./internal/cli/ -run TestTriageJudgesInExport && go test ./internal/workplace/kennforge/ -run TestTranscriptSoftwareFromTheContainer`
  Verwacht: twee keer `ok` (zonder deze taak: FAIL).
- [ ] **Stap 7: Draai de geraakte packages normaal**
  Run: `go test -race ./internal/dirglob/ ./internal/triage/ ./internal/transcripts/ ./internal/hooks/ ./internal/pins/ ./internal/workplace/... ./internal/usageguard/ ./internal/cli/`
  Verwacht: alles `ok`.
- [ ] **Stap 8: Commit**: `fix(dirglob): glob alleen de naam, niet het mapdeel van het pad`

### Taak 3: de gitleaks-stub logt zijn argumenten per regel

**Bestanden:**
- Wijzig: `internal/checkpointscan/scanfx_unix_test.go:32`
- Wijzig: `internal/checkpointscan/scan_test.go:441-447` (`TestScanBlobsCallsGitleaksDirWithTheOriginalFlags`)

**Interfaces:** geen.

- [ ] **Stap 1: Zie de test falen in HOSTILE** (gitleaks moet op het `PATH` staan, anders slaat hij over)
  Run (in HOSTILE): `LIGHTHOUSE_REQUIRE_GITLEAKS=1 go test ./internal/checkpointscan/ -run TestScanBlobsCallsGitleaksDirWithTheOriginalFlags`
  Verwacht: FAIL; het rapportpad valt in stukken op de spatie.
- [ ] **Stap 2: Laat de stub één argument per regel schrijven**: `printf '%s\n' "$@" > "$FAKE_GITLEAKS_LOG.args"`, en splits in de test op `"\n"` (laatste lege regel weg) in plaats van `strings.Fields`. De verwachte waarden blijven letterlijk gelijk.
- [ ] **Stap 3: Draai de test in HOSTILE en normaal**
  Run: dezelfde regel als stap 1, daarna zonder HOSTILE.
  Verwacht: twee keer `ok`.
- [ ] **Stap 4: Commit**: `test(checkpointscan): gitleaks-stub logt een argument per regel`

### Taak 4: de vijandige `TMPDIR` in CI

**Bestanden:**
- Wijzig: `.github/workflows/ci.yml` (jobs `go-test` en `secret-scan`)
- Maak: `changelog.d/fix-vijandige-tmpdir.md`

**Interfaces:**
- Gebruikt: taken 1–3 moeten gecommit zijn; anders is deze job rood.

- [ ] **Stap 1: Bewijs vooraf dat de hele suite groen is in HOSTILE**
  Run (in HOSTILE, met gitleaks op het `PATH`): `go test -race -shuffle=on ./... && LIGHTHOUSE_REQUIRE_GITLEAKS=1 go test -race -shuffle=on ./internal/checkpointscan/... ./internal/cli/`
  Verwacht: alles `ok`. Een nieuwe rode test: herstel volgens de spec (§3) in een eigen commit, of stop bij een extern hulpmiddel.
- [ ] **Stap 2: Voeg in beide jobs een stap toe** vlak vóór de `go test`-stap: maak `$RUNNER_TEMP/real` en `$RUNNER_TEMP/gotmp` en de symlink `$RUNNER_TEMP/lh link\x` → `real`. Zet op de `go test`-stap zelf `env:` met `TMPDIR: ${{ runner.temp }}/lh link\x` en `GOTMPDIR: ${{ runner.temp }}/gotmp` (YAML in enkele quotes, zodat `\x` letterlijk blijft). Niet via `$GITHUB_ENV`: de e2e-stap in `secret-scan` mag het niet erven. Een commentaar bij de stap: waarom een symlink (macOS `/var`), een spatie en een backslash (ongequote paden, glob), met een verwijzing naar de spec.
- [ ] **Stap 3: Draai de workflow-pins**
  Run: `go test ./internal/repopins/`
  Verwacht: `ok`.
- [ ] **Stap 4: Schrijf het changelog-fragment** `changelog.d/fix-vijandige-tmpdir.md` met `type: fixed`: `filepath.Glob` op een map met `\`, `[` of `*` in het pad vond geen bestanden meer (triage-catalogus, subagent-transcripten); CI test nu met zo'n `TMPDIR`.
- [ ] **Stap 5: Commit**: `ci(go-test): vijandige TMPDIR via symlink met spatie en backslash`
- [ ] **Stap 6: Bewijs dat de job de foutsoort vangt** (niet in de repo): een wegwerptest die `t.TempDir()` vergelijkt met `git rev-parse --show-toplevel` op een `git init` erin, lokaal in HOSTILE. Verwacht: FAIL. Daarna zonder HOSTILE: `ok`. Zet beide uitkomsten in de PR-body; de test wordt niet gecommit.

### Taak 5: drie valkuilen in go-standard

**Bestanden:**
- Wijzig: `pack/go/skills/go-standard/claude/SKILL.md` en `pack/go/skills/go-standard/agents/SKILL.md` (sectie `## Known pitfalls`, achteraan)
- Gegenereerd: `.claude/skills/lighthouse-go-standard/SKILL.md` en de andere installatiekopie die `init --upgrade` schrijft

**Interfaces:** geen.

- [ ] **Stap 1: Voeg in beide varianten drie bullets toe**, in het Engels, in de stijl van de bestaande (vet begin, één of twee zinnen), zonder naam van een lighthouse-helper of -job:
  - **`t.TempDir()` on macOS lies under a symlink.** `/var` points to `/private/var`; resolve with `filepath.EvalSymlinks` before you compare it with a path `git` or the code returns.
  - **A path in a shell command or JSON needs quoting.** It can hold a space, or backslashes on Windows; build it with `strconv.Quote`, `json.Marshal` or an argv, never by string concatenation.
  - **`filepath.Glob` reads the whole string as a pattern, the directory too.** A `\`, `[` or `*` in the directory changes the match; read the directory with `os.ReadDir` and match only the name.
- [ ] **Stap 2: Installeer de pack opnieuw**
  Run: `go run ./cmd/lighthouse init --upgrade`
  Verwacht: alleen de go-standard-kopieën veranderen (`git status`).
- [ ] **Stap 3: Controleer dat de installatie klopt**
  Run: `go run ./cmd/lighthouse init --upgrade` nogmaals, en `go test ./pack/ ./internal/packs/ ./internal/packcontract/`
  Verwacht: `No changes.` en `ok`.
- [ ] **Stap 4: Commit**: `docs(go-standard): valkuilen voor tempdir-symlink, ongequote paden en filepath.Glob`
