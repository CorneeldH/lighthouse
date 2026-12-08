# Vijandige TMPDIR — implementatieplan (#648)

> **Voor agents:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkboxen (`- [ ]`).

**Doel:** de Go-tests op Linux draaien met `TMPDIR` en `GOTMPDIR` op een symlink met een spatie en een backslash in de naam, zodat macOS- en Windows-padfouten rood worden op de PR die ze veroorzaakt.

**Architectuur:** vier PR's, een per foutsoort, de CI-stap als laatste. Twee kleine hulpmiddelen: `dirglob.Glob` (nieuw package, een glob met een letterlijke basismap) voor code en tests die nu `filepath.Glob` op een samengesteld pad doen, en `testpath.RealTempDir` voor tests die een opgelost pad verwachten. Quoting wordt gerepareerd waar de code of de test een pad ongequote doorgeeft.

**Tech stack:** Go (stdlib: `io/fs`, `os.DirFS`), GitHub Actions, de pack-skill `go-standard`.

**Spec:** [2026-12-06-vijandige-tmpdir-design.md](../specs/2026-12-06-vijandige-tmpdir-design.md)

## Algemene randvoorwaarden

- Dit plan beslaat vier PR's. Elke PR is een eigen branch vanaf de dan actuele `main`: PR 1 is branch `fix-vijandige-tmpdir` (het plan zelf reist daarin mee), PR 2 tot 4 starten pas na de merge van de vorige (`fix-vijandige-tmpdir-quoting`, `-symlinks`, `-ci`). PR 3 draait in afwijking daarvan op branch `issue-650-opgeloste-tempdir-in-tests-zodat-paden` (issue #650), waarop ook de bijgewerkte spec en dit deel van het plan staan: maak geen nieuwe branch. Een run voert één deel uit en stopt met de overdracht naar het volgende. *(keuze: de spec, §Volgorde, wil elke PR op zich te mergen en PR 3 en 4 meten op de dan actuele `main`.)*
- Geen `t.Skip` en geen gewone `TMPDIR` voor één test om groen te worden. Weigert een extern hulpmiddel (git, gitleaks, een script) zelf een spatie of backslash en is het niet te omzeilen: stop en vraag het de gebruiker (`lighthouse ask`).
- De `go test`-regels in `ci.yml` blijven letterlijk gelijk (`go test -race -shuffle=on ./...` en `go test -race -shuffle=on ./internal/checkpointscan/... ./internal/cli/ ./internal/secretscan/...`, `ci.yml:128`); `internal/repopins/workflows_test.go` pint ze.
- Buiten bereik: de e2e-tests (`-tags e2e`, behalve taak 8b: spec §5), pytest en de lokale test-gate; Windows-scheidingstekens (#568), de macOS-timeout (#571), #569, #578.
- Vóór elke commit met Go: `lighthouse imports check` naast `[test_gate] command`. Commits als Conventional Commits, in het Nederlands, met de trailer `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`. Nooit `--no-verify`.
- Elke PR krijgt een fragment in `changelog.d/` (Engels, `docs/releasing.md`).
- Een wijziging onder `pack/`: daarna `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade --yes </dev/null` (de token verborgen, zie `AGENTS.md`, *Dogfood*) en de geïnstalleerde kopieën plus `.lighthouse/manifest.toml` meecommitten.

**HOSTILE** heet hieronder de omgeving voor lokale verificatie. `$H` ligt buiten een git-checkout:

```bash
H=$(mktemp -d); mkdir "$H/real"; ln -s real "$H/lh link\\x"
export TMPDIR="$H/lh link\\x" GOTMPDIR="$H/lh link\\x"
case "$GOTMPDIR" in *'lh link\x') ;; *) echo "HOSTILE niet actief" >&2; exit 1;; esac
case "$TMPDIR" in *'lh link\x') ;; *) echo "HOSTILE niet actief" >&2; exit 1;; esac
```

Beide variabelen op de symlink: met `GOTMPDIR` op een gewone map meet je niets. Een omgevingsvariabele overleeft geen nieuwe shell-aanroep, en een subagent ziet hem nooit: zet dit blok **in dezelfde aanroep** vóór elke meting "onder HOSTILE" (`<HOSTILE-blok>; go test …`). Een meting zonder de twee `case`-regels ervoor telt niet: zonder HOSTILE zijn de tests ook groen.

**Meting** (herhaal aan het begin van elke PR, op de dan actuele `main`):

```bash
go test -count=1 -json ./... > "$H/out.json" 2>/dev/null
```

Filter daaruit de mislukte tests zonder `/` in de naam (top-level tests). Op `main` van 2026-12-06 geeft dat **89 rode tests in 26 packages** (zie [Bijlage](#bijlage-meting-van-2026-12-06)).

## Review focus

Ingangen die de spec impliceert maar geen taak-test vanzelf raakt; elke regel heeft zijn test in de genoemde taak.

1. Een basismap met `[`, `*`, `?`, `\` of een spatie in de naam: `dirglob.Glob` vindt de bestanden toch (taak 1, `TestGlobBaseWithMetaCharacters`).
2. Een ontbrekende, onleesbare of niet-map-basis: nul matches, geen fout; `workplace/transcript.go` rekent daarop (taak 1, `TestGlobMissingOrNotADirBase`).
3. Een sessie zonder `subagents/`-map geeft een lege lijst, geen fout, in `workplace.ReadDelta` en de mirror (taak 2, `TestReadDeltaWithoutSubagentsDir`).
4. Een skill die als symlink naar een map is geïnstalleerd (`skills/*/SKILL.md`) wordt gevonden (taak 1, `TestGlobWildcardInMiddleSegmentFollowsDirSymlink`).
5. Een pad in gitconfig of JSON met een `\` of `"` erin round-tript door de schrijver heen (taak 5, `TestGitconfigPathRoundTrips`).
6. Een ontwikkelaar of controller-run met `CODEX_HOME` in de omgeving: geen e2e-test leest die echte Codex-home (taak 8b, `TestCleanEnvDropsCodexHome`).

---

# Deel 1 — PR 1: glob

### Taak 1: package `dirglob`

**Files:**
- Create: `internal/dirglob/dirglob.go`
- Test: `internal/dirglob/dirglob_test.go`

**Interfaces:**
- Produces: `func Glob(base, pattern string) ([]string, error)`. `base` is een letterlijk pad (nooit patroon); `pattern` is relatief, met `/` als scheidingsteken, en matcht per segment. De resultaten staan onder `base` (`filepath.Join(base, filepath.FromSlash(match))`), gesorteerd.
- Produces: `func QuoteMeta(name string) string` — backslash-escape van `*`, `?`, `[` en `\` in een bestands- of mapnaam die als segment in `pattern` komt (`id`, `sessionID`, een vaste prefix). `path.Match` leest `\` op elk besturingssysteem als escape, dus `QuoteMeta` werkt overal hetzelfde; op Windows is `/` het scheidingsteken van het patroon, en de tests hieronder gebruiken daarom alleen `/`.
- Semantiek van `filepath.Glob`: een ontbrekende, onleesbare of niet-map-basis geeft `nil, nil`; alleen een ongeldig patroon geeft `filepath.ErrBadPattern`.

- [ ] **Stap 1: schrijf de falende tests**, in `package dirglob`, met `t.TempDir()` en `os.MkdirAll`/`os.WriteFile`:
  - `TestGlobBaseWithMetaCharacters`: basis `filepath.Join(t.TempDir(), "a[b]*c ?")` (op Windows zonder `*` en `?`: `testpath.SkipOnWindowsPOSIXAbs` is hier niet nodig, sla alleen de tekens over die Windows niet toestaat), daarin `x/s1.jsonl` en `x/s2.jsonl`; `Glob(base, "x/*.jsonl")` geeft beide, onder `base`, gesorteerd. Dezelfde aanroep met `filepath.Glob(filepath.Join(base, "x", "*.jsonl"))` geeft niet beide (bewijst dat de test iets meet).
  - `TestGlobMissingOrNotADirBase`: basis die niet bestaat, en basis die een gewoon bestand is: beide `nil, nil`.
  - `TestGlobBadPattern`: `Glob(t.TempDir(), "[")` geeft `errors.Is(err, filepath.ErrBadPattern)`.
  - `TestGlobWildcardInMiddleSegmentFollowsDirSymlink`: `skills/a/SKILL.md` echt en `skills/b` als symlink naar een map met `SKILL.md`; `Glob(base, "skills/*/SKILL.md")` geeft beide. Sla de symlink-helft over waar `os.Symlink` faalt (Windows) met `t.Skip` op die ene `os.Symlink`-fout.
  - `TestQuoteMetaRoundTrips`: voor de namen `a[1]`, `a*b`, `a?b` en `a b` vindt `Glob(base, QuoteMeta(name))` precies de entry met die naam.
  - `TestGlobNoMatchIsEmpty`: patroon zonder treffer geeft een lege uitkomst en `err == nil`.
- [ ] **Stap 2: draai ze** — `go test ./internal/dirglob/` — Verwacht: FAIL, `undefined: Glob`.
- [ ] **Stap 3: implementeer `Glob` en `QuoteMeta`** met `fs.Glob(os.DirFS(base), pattern)`; zet de treffers terug onder `base` en sorteer. `fs.Glob` geeft `path.ErrBadPattern`, een andere waarde dan `filepath.ErrBadPattern`: vertaal `errors.Is(err, path.ErrBadPattern)` naar `filepath.ErrBadPattern`, zodat `TestGlobBadPattern` het contract meet. `fs.Glob` negeert leesfouten van mappen, zoals `filepath.Glob`; controleer dat met de tests van stap 1.
- [ ] **Stap 4: draai ze** — `go test -race ./internal/dirglob/` — Verwacht: PASS.
- [ ] **Stap 5: commit** — `feat(dirglob): glob met een letterlijke basismap`.

### Taak 2: de negen productieplekken

**Files:**
- Modify: `internal/transcripts/transcripts.go:61`, `internal/hooks/permissioncheck.go:110`, `internal/workplace/transcriptdelta.go:52`, `internal/workplace/transcript.go:110`, `internal/workplace/kennforge/mirror.go:147`, `internal/triage/judgment.go:111` en `:127`, `internal/pins/sources.go:63`, `internal/usageguard/decide.go:150`
- Test: de bestaande tests van die packages, plus `internal/workplace/transcriptdelta_test.go`

**Interfaces:**
- Consumes: `dirglob.Glob(base, pattern string) ([]string, error)` uit taak 1.

Per plek wordt `filepath.Glob(filepath.Join(<map>, <rest>...))` tot `dirglob.Glob(<map>, "<rest met />")`:

| Plek | Basis | Patroon |
|---|---|---|
| `transcripts.Find` | `dir` | `id + "/subagents/*.jsonl"` |
| `permissioncheck` | `stem` | `"subagents/*.jsonl"` |
| `transcriptdelta`, `transcript`, `kennforge/mirror` | `dir` | `sessionID + "/subagents/*.jsonl"` |
| `triage/judgment.go:111` | `skillDir` | `".claude/skills/*/SKILL.md"` |
| `triage/judgment.go:127` | `install` | `"skills/*/SKILL.md"` |
| `pins/sources.go` | `packDir` | `"*/skills"` |
| `usageguard/decide.go` | `d.State` | `"*.done"` |

`id`, `sessionID` en andere namen die als segment in het patroon komen gaan door `dirglob.QuoteMeta`.

- [ ] **Stap 1: schrijf de bewakingstest** `TestReadDeltaWithoutSubagentsDir` (workplace; hij is al groen op de huidige code en moet groen blijven voor en na stap 3, hij bewaakt de dirglob-versie): een sessie met `<id>.jsonl` en zonder `<id>/subagents/`, in een map `a[b] c`; `ReadDelta` geeft de hoofdlijn en geen fout.
- [ ] **Stap 2: meet de rode tests van deze packages** onder HOSTILE: `go test -count=1 ./internal/transcripts/ ./internal/hooks/ ./internal/workplace/... ./internal/triage/ ./internal/pins/ ./internal/usageguard/ ./internal/nodeserve/ ./internal/telemetry/...` — Verwacht: de glob-tests uit de Bijlage zijn rood.
- [ ] **Stap 3: zet de negen plekken over** volgens de tabel.
- [ ] **Stap 4: draai dezelfde meting** — Verwacht: de glob-tests zijn groen. Draai daarna `go test -race ./...` zonder HOSTILE — Verwacht: PASS.
- [ ] **Stap 5: commit** — `fix(glob): letterlijke basismap bij de negen globs in de productiecode`.

### Taak 3: tests die zelf een tempdir-pad globben

**Files:**
- Modify: `internal/usageguard/helpers_test.go:80` (`doneKeys`), `internal/usageguard/decide_test.go:527,545`, `internal/codelang/llm_state_unix_test.go:19`, `internal/codelang/check_test.go:315`, `internal/bashwrites/scenario_test.go:298`, `internal/cli/triage_test.go:1130`, `internal/cli/triage_export_test.go:136`, `internal/roborev/agent_test.go:124`, `internal/pusher/review_test.go:110`, `internal/workplace/atomic_test.go:26`, `internal/importcheck/fakeenv_test.go:137`, `internal/telemetry/collect/process_test.go:850` (`setAssignment`: basis `data`, patroon `kind+"-review/"+chain+"/*/record.json"`)

**Interfaces:**
- Consumes: `dirglob.Glob`, `dirglob.QuoteMeta`.

- [ ] **Stap 1: meet** onder HOSTILE de tests van deze packages — Verwacht: o.a. `codelang.TestMarkerOldIsNotQuiet`, `TestMarkerRemovedAfterSuccess`, `TestStateDirNewIsPrivate`, `bashwrites.TestGateOnLogRunsAndStaysQuiet` en de `usageguard`-tests rood op `markers []` of `keys = []`.
- [ ] **Stap 2: zet de regels over** naar `dirglob.Glob(<tempdir>, "<patroon>")`. Een patroon met een vaste prefix in de bestandsnaam (`lighthouse-triage-*`, `layer2-failed-*`, `e.log + ".*"`) wordt `dirglob.Glob(filepath.Dir(p), QuoteMeta(filepath.Base(p)) + ".*")`. Globs op `testdata/…` en `repoRoot` blijven staan: die mappen zijn vast en bevatten geen vijandige tekens.
- [ ] **Stap 3: draai de meting opnieuw** — Verwacht: die tests groen onder HOSTILE.
- [ ] **Stap 4: commit** — `fix(tests): tempdir-globs met een letterlijke basismap`.

### Taak 4: afsluiting PR 1

- [ ] **Stap 1:** meet de volledige suite onder HOSTILE. Verwacht: alle glob-tests uit de Bijlage zijn groen; wat nog rood is hoort bij PR 2 of 3. Noteer in de PR-body per nog rode test de PR die hem oplost.
- [ ] **Stap 2:** `grep -rn "filepath.Glob" internal --include=*.go | grep -v _test.go` — Verwacht: alleen `internal/turnroots/transcript.go:202` (een commentaar) en eventuele commentaarregels in `internal/dirglob/`. Een treffer op een samengesteld pad is een gemiste plek.
- [ ] **Stap 3:** fragment `changelog.d/fix-vijandige-tmpdir-glob.md` (`type: fixed`): subagent-transcripts, skills en usage-markers worden ook gevonden als de map een `[`, `*` of `\` bevat.
- [ ] **Stap 4:** `go test -race -shuffle=on ./...` zonder HOSTILE: PASS. Commit het fragment (`docs(changelog): glob met een letterlijke basismap`). Push niet zelf: `/lighthouse-write-pr` volgt.

---

# Deel 2 — PR 2: quoting

Start vanaf de gemerge `main`; meet opnieuw. De indeling hieronder is een eerste lezing van de eerste foutregel; de bouwer stelt per test de oorzaak vast.

### Taak 5: productiecode die een pad ongequote doorgeeft

**Files:** de bron van de volgende fouten (zoek de schrijver van het pad):
- `commitgate.TestMovedReadsAPythonWrittenMarker` en `usageguard.TestSpeechFixtures`: `invalid character 'x' in string escape code` — een pad in JSON zonder escaping. Schrijf via `json.Marshal`.
- `pins.TestMeasureSource_neverRunsUpstreamHooks` en `pins/lane.TestPrepareBranch_commitIdentityIsGithubActionsBot`: `bad config line` — een pad in een gitconfig-waarde zonder quoting. Quote volgens het gitconfig-formaat (dubbele quotes, `\` en `"` met een backslash).
- `commitgate.TestPre*`/`TestPost*`: `'…/lh' does not exist yet` — een pad dat in een shell-regel of `strings.Fields` splitst op de spatie.
- `checkpointscan.TestScanBlobsCallsGitleaksDirWithTheOriginalFlags`: `strings.Fields` op de args.

Of de fout in de productiecode of in de test zit, beslist de eerste leesbeurt van de code die het pad schrijft: schrijft de productiecode een pad ongequote in een shell-regel, JSON of config, dan is dat de fout (ook op macOS of Windows met een spatie in de gebruikersnaam).

- [ ] **Stap 1: schrijf per productiefout een test die faalt zonder HOSTILE**, met een pad dat een spatie, een `\` en een `"` bevat, bv. `TestGitconfigPathRoundTrips`: schrijf het pad via de productiefunctie, lees het met `git config --get` terug en vergelijk (review focus 5). Idem een JSON-variant voor `commitgate` en `usageguard`.
- [ ] **Stap 2: draai ze** — Verwacht: FAIL (`bad config line` of `invalid character`).
- [ ] **Stap 3: repareer de schrijver** met `json.Marshal`, of een kleine `quoteGitconfigValue(s string) string` naast de schrijver; hergebruik `commitgate.shellQuote` (`internal/commitgate/message.go:21`) voor shell-regels waar die al in het package zit.
- [ ] **Stap 4: draai ze en de package-tests onder HOSTILE** — Verwacht: PASS.
- [ ] **Stap 5: commit** per package — `fix(<package>): quote het pad in <json|gitconfig|shell>`.

### Taak 6: tests die een pad ongequote in een stub of fixture zetten

**Files:** de tests van `cli` (`TestClassifyAnswer*`, `TestExecJudge*`), `pusher` (negen tests, stubs die naar `$DIR/stdin`, `args`, `env.txt`, `where`, `child.pid` schrijven), `scheduled` (2), `deadline` (2, `no pid written`), `review.TestBudgetSeamAnswer` (`exit 127`), `hooks.TestUsageGateRefreshIsDetached`, `hooks.TestMainCommitGateTargetWithoutARepository`, `evidence.TestRunCouldNotCheck`.

**Interfaces:**
- Produces (alleen als er nog geen is): `func Quote(path string) string` in `internal/stubbin`, het POSIX-shell-quoting van één pad (enkele quotes, `'` als `'\''`), voor stubs die een pad in hun script zetten. Test `TestQuoteHandlesSpaceBackslashAndQuote` met een pad `a b\c'd` dat een stub teruggeeft via `printf %s`.

- [ ] **Stap 1: schrijf `stubbin.Quote` met zijn test**; draai — Verwacht eerst FAIL, dan PASS.
- [ ] **Stap 2:** per falende test: zet elke `$DIR`-, `%s`- of `+ dir +`-interpolatie in een stubscript om naar `stubbin.Quote(dir)`. De assertie zelf verandert niet. Bij `hooks.TestMainCommitGateTargetWithoutARepository` en `evidence.TestRunCouldNotCheck` (geen stub): lees eerst de eerste foutregel; is het pad niet gequote in de test, repareer de test; vergelijkt de productiecode een niet-opgelost pad, dan hoort de test bij PR 3.
- [ ] **Stap 3: meet** — Verwacht: de tests van deze taak groen onder HOSTILE; `go test -race ./...` zonder HOSTILE: PASS.
- [ ] **Stap 4: commit** per package — `fix(<package>): quote het tempdir-pad in de teststub`.

### Taak 7: afsluiting PR 2

- [ ] **Stap 1:** meet de suite onder HOSTILE; noteer wat nog rood is (PR 3).
- [ ] **Stap 2:** fragment `changelog.d/fix-vijandige-tmpdir-quoting.md` (`type: fixed`): paden met een spatie of backslash worden gequote in JSON, gitconfig en shell. Commit; geen eigen push (`/lighthouse-write-pr`).

---

# Deel 3 — PR 3: symlinks en de rest

### Taak 8: `testpath.RealTempDir` en de twee lokale kopieën

**Files:**
- Modify: `internal/testpath/testpath.go`, `internal/testpath/testpath_test.go`, `internal/agentaudit/sources_test.go:137`, `internal/checkpointscan/ledger_test.go:53`, `internal/checkpointscan/bounded_test.go`, `internal/checkpointscan/scanfx_unix_test.go`
- Test: `internal/testpath/testpath_test.go`

**Interfaces:**
- Produces: `func RealTempDir(t testing.TB) string` — `t.TempDir()` met `filepath.EvalSymlinks` toegepast; faalt de test bij een fout.

- [ ] **Stap 1: falende test** `TestRealTempDirResolvesSymlinks`: in een `t.Run`-subtest (die krijgt een verse tempdir-ouder: `testing` cachet de ouder per test en maakt die onder `GOTMPDIR` vóór `TMPDIR`) met `t.Setenv("TMPDIR", link)` en `t.Setenv("GOTMPDIR", link)`, met `link` een symlink naar een map uit `os.MkdirTemp` in de buitentest (+ `os.Symlink`, overslaan als `os.Symlink` faalt) heeft `RealTempDir(t)` `filepath.EvalSymlinks(link)` als pad-prefix (`t.TempDir()` ligt twee niveaus dieper: `<GOTMPDIR>/<Naam><rand>/001`), en niet `link`.
- [ ] **Stap 2:** `go test ./internal/testpath/ -run TestRealTempDir` — Verwacht: FAIL, `undefined: RealTempDir`.
- [ ] **Stap 3:** implementeer `RealTempDir`; verwijder `resolvedTempDir` en `realTempDir` en vervang hun aanroepen.
- [ ] **Stap 4:** draai `go test -race ./internal/testpath/ ./internal/agentaudit/ ./internal/checkpointscan/` — Verwacht: PASS.
- [ ] **Stap 5: commit** — `refactor(testpath): RealTempDir vervangt twee lokale kopieën`.

### Taak 8b: `CODEX_HOME` uit `cleanEnv()` (spec §5)

**Files:**
- Modify: `e2e/e2e_test.go` (`cleanEnv`, regel 52)
- Test: `e2e/e2e_test.go` (of een nieuw `e2e/cleanenv_test.go`, met `//go:build e2e`)

**Interfaces:**
- Produces: `cleanEnv()` houdt zijn signatuur (`func cleanEnv() []string`); de uitvoer bevat geen `CODEX_HOME=` meer.

- [ ] **Stap 1: falende test** `TestCleanEnvDropsCodexHome`: `t.Setenv("CODEX_HOME", t.TempDir())`; geen element van `cleanEnv()` begint met `CODEX_HOME=`. Commentaar in de stijl van de repo: "A production change that fails this test: cleanEnv passing CODEX_HOME through again."
- [ ] **Stap 2:** `go test -count=1 -tags e2e ./e2e/ -run TestCleanEnvDropsCodexHome` — Verwacht: FAIL.
- [ ] **Stap 3:** voeg `CODEX_HOME=` toe aan de prefixen die `cleanEnv()` weglaat; werk het commentaar bij `cleanEnv` bij (waarom: `NewCodexReader` leest bij een gezette `CODEX_HOME` alleen die home en negeert de `HOME` van de test).
- [ ] **Stap 4:** `CODEX_HOME=$HOME/.codex go test -count=1 -tags e2e ./e2e/ -run 'TestCleanEnvDropsCodexHome|TestServeUsageE2E|TestUsageCodexNotMeasurableE2E'` — Verwacht: PASS (vóór stap 3 gaven de twee laatste `codex.session.state = "stale", want not_measurable` en `err = <nil>, want exit 1`; de map `$HOME/.codex` moet bestaan, anders een andere niet-lege map met Codex-data).
- [ ] **Stap 5: commit** — `fix(e2e): cleanEnv laat CODEX_HOME van de ontwikkelaar niet door`.

### Taak 9: eindmeting en afsluiting PR 3

Een meting op `de2e3758a` (2026-12-08) onder HOSTILE gaf al groen voor `go test ./...`, de gitleaks-tests en `-tags e2e ./e2e/`: de symlinkgevallen uit de bijlage zijn tussen PR 2 en nu opgelost. Wat nog rood is op de dan actuele `main`, hoort hier.

- [ ] **Stap 1:** meet onder HOSTILE (het blok met de `case`-regels in dezelfde aanroep), met `unset CODEX_HOME`: `go test -count=1 ./...`, `LIGHTHOUSE_REQUIRE_GITLEAKS=1 go test -count=1 -race -shuffle=on ./internal/checkpointscan/... ./internal/cli/ ./internal/secretscan/...` en `go test -count=1 -tags e2e ./e2e/` — Verwacht: alle drie PASS. Is een test rood: repareer volgens de spec (§3: `testpath.RealTempDir` als de test een niet-opgelost pad verwacht; de vergelijkingsfunctie in de productiecode als die opgeloste en niet-opgeloste paden mengt), commit per package (`fix(<package>): …`). Geen skip, geen uitzondering; weigert git of gitleaks zelf de naam: vraag het de gebruiker.
- [ ] **Stap 2:** `grep -rn "func resolvedTempDir\|func realTempDir" internal` — Verwacht: leeg.
- [ ] **Stap 3:** fragment `changelog.d/fix-vijandige-tmpdir-symlinks.md` (`type: internal`, Engels, zie `docs/releasing.md`): `testpath.RealTempDir` en de e2e-tests geïsoleerd van `CODEX_HOME`. Commit; geen eigen push (`/lighthouse-write-pr`, met de oorzaak uit spec §5 in de PR-body).

---

# Deel 4 — PR 4: het net dicht

Issue #651, branch `issue-651-vijandige-tmpdir-ci` (niet `fix-vijandige-tmpdir-ci`): maak geen nieuwe branch. Het issue vult de spec aan met twee punten, en die gaan voor de randvoorwaarde *Buiten bereik: de e2e-tests*: ook de job `go-e2e` krijgt de vijandige `TMPDIR` en `GOTMPDIR` op zijn `go test`-stap, en `pack/shell/skills/shell-standard` krijgt één valkuil. De `go test`-regel van `go-e2e` blijft letterlijk gelijk, net als de andere twee (`TestCIGoLintGatesStayInGoJobs` pint `- run: go test -race -shuffle=on -tags e2e ./e2e/ -skip `).

### Taak 10: CI-stappen

**Files:**
- Modify: `.github/workflows/ci.yml` (jobs `go-test`, `secret-scan` en `go-e2e`)
- Test: `internal/repopins/workflows_test.go`

- [ ] **Stap 1: falende test** `TestCIGoTestStepsRunUnderAHostileTmpdir` in `workflows_test.go`, in de stijl van `TestCIGoLintGatesStayInGoJobs` (inclusief het commentaar "A production change that fails this test: …", met de helpers uit hetzelfde bestand). Voor drie stappen bevat de `env:` van de stap `TMPDIR` en `GOTMPDIR` met de waarde `'${{ runner.temp }}/lh link\x'`: de stap met `go test -race -shuffle=on ./...` in `go-test`, de `go test`-stap zonder `-tags e2e` in `secret-scan` (`ci.yml:128`, behoudt ook `LIGHTHOUSE_REQUIRE_GITLEAKS: "1"`) en de stap met `go test -race -shuffle=on -tags e2e ./e2e/ -skip ` in `go-e2e`. De e2e-stap in `secret-scan` (`-run 'TestPrePushScan|TestSecretScan'`) heeft die variabelen niet. Elk van de drie jobs heeft vóór die stap een stap die `"$RUNNER_TEMP/lh link\\x"` maakt. De test controleert de exacte `run`-regel (`mkdir "$RUNNER_TEMP/real" && ln -s real "$RUNNER_TEMP/lh link\\x"`) en de exacte `env:`-waarden, zodat een verschil tussen link en `TMPDIR` rood wordt.
- [ ] **Stap 2:** `go test ./internal/repopins/ -run TestCIGoTestStepsRunUnderAHostileTmpdir` — Verwacht: FAIL.
- [ ] **Stap 3: pas `ci.yml` aan.** Per job een stap vóór `go test`, `name: hostile TMPDIR`, met `run: mkdir "$RUNNER_TEMP/real" && ln -s real "$RUNNER_TEMP/lh link\\x"` (in bash-dubbele-quotes is `\\` één backslash). Die stap bevat geen `go test`: `TestEveryCIGoTestHasGateFlags` telt de `go test`-stappen (`assertGateFlags(t,"ci.yml",8)`). Op de `go test`-stap zelf blijft de vorm `- run: go test …` met `env:` op de regels eronder, met `TMPDIR: '${{ runner.temp }}/lh link\x'` en `GOTMPDIR` idem (enkele YAML-quotes: in dubbele is `\x` een escape; een `env:`-waarde expandeert geen shellvariabelen). Een commentaar bij de eerste stap noemt waarom de naam zo is en verwijst naar de spec; het bestaande commentaar boven de stap in `go-test` blijft staan.
- [ ] **Stap 4:** draai de test — Verwacht: PASS. Draai `go test -race -shuffle=on ./internal/repopins/` — Verwacht: PASS.
- [ ] **Stap 5: commit** — `ci(go-test): vijandige TMPDIR en GOTMPDIR in go-test, secret-scan en go-e2e`.

### Taak 11: valkuilen in go-standard en shell-standard

**Files:**
- Modify: `pack/go/skills/go-standard/claude/SKILL.md`, `pack/go/skills/go-standard/agents/SKILL.md` (sectie *Known pitfalls*, achteraan)
- Modify: `pack/shell/skills/shell-standard/claude/SKILL.md`, `pack/shell/skills/shell-standard/agents/SKILL.md` (sectie *Known pitfalls*, achteraan, vóór `## macOS`)
- Modify (door `init --upgrade`): `.claude/skills/lighthouse-go-standard/SKILL.md`, `.agents/skills/lighthouse-go-standard/SKILL.md`, `.lighthouse/manifest.toml`. Deze repo installeert de shell-pack niet: shell-standard heeft hier geen geïnstalleerde kopie.

- [ ] **Stap 1:** voeg in beide varianten van go-standard drie bullets toe, in het Engels, in de stijl van de bestaande (vetgedrukte kop, één of twee zinnen), met de inhoud van spec §4: macOS-`/var`-symlink en `filepath.EvalSymlinks`; pad in shell of JSON quoten (spatie, Windows-backslashes); `filepath.Glob` leest ook het mapdeel als patroon, houd het mapdeel letterlijk. Geen naam van een lighthouse-helper of -job. De tekst is in beide varianten gelijk.
- [ ] **Stap 2:** voeg in beide varianten van shell-standard één bullet toe, zelfde stijl: een pad in een script kan een spatie of een backslash bevatten; quote elke expansie, ook in een allowlist-vergelijking (bv. `case "$path" in` en `[ "$a" = "$b" ]`). Geen lighthouse-namen.
- [ ] **Stap 3:** `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade --yes </dev/null`; daarna dezelfde regel zonder `--yes` — Verwacht: `No changes.` `git status` toont alleen de pack-bronnen, de twee go-standard-kopieën en `.lighthouse/manifest.toml`.
- [ ] **Stap 4:** `go test -race ./internal/packcontract/ ./internal/repopins/` — Verwacht: PASS.
- [ ] **Stap 5: commit** — `docs(pack): padvalkuilen in go-standard en shell-standard` (pack, installatiekopieën en manifest samen).

### Taak 12: bewijs en afsluiting PR 4

- [ ] **Stap 1:** meet onder HOSTILE (het blok met de `case`-regels in dezelfde aanroep), met `unset CODEX_HOME`, op de actuele `main` plus deze branch: `go test -count=1 -race -shuffle=on ./...`, `LIGHTHOUSE_REQUIRE_GITLEAKS=1 go test -count=1 -race -shuffle=on ./internal/checkpointscan/... ./internal/cli/ ./internal/secretscan/...` en `go test -count=1 -race -shuffle=on -tags e2e ./e2e/ -skip 'TestRedTestBlocksCommit|TestRedCommitComesBackAfter|TestDefaultCommandWithoutPytest'` — Verwacht: alle drie PASS. Een rode test van na PR 3 hoort bij deze PR (repareer volgens de regels van Deel 2 en 3, commit per package). Faalt `TestServeUsageE2E` of `TestUsageCodexNotMeasurableE2E` nog, dan is de open vraag uit de milestone niet door #788 beantwoord: stop en meld het.
- [ ] **Stap 1b: tests die lokaal overslaan.** Draai de eerste meting van stap 1 ook met `-json` (uitvoer naar de scratchpad) en lijst de tests die SKIPpen om een ontbrekend hulpmiddel (`pwsh`, `shellcheck`, systemd, bwrap): CI draait die wel en een hostile-gevoelige test blijft anders tot de PR-run onbemeten. Lees elk van die tests op een pad dat zonder quoting of escaping in shell, TOML of JSON komt, en repareer dat nu. Bekend geval: `internal/commitgate/pwsh_test.go` (`pwshGate`) zet `filepath.ToSlash(script)` in een TOML-basisstring (`command = \"…\"`); `\x` uit `lh link\x` is een ongeldige TOML-escape en `TestPowerShellCommandRuns` en `TestPowerShellCommandRedBlocks` falen op `ubuntu-latest`, waar `pwsh` staat. Repareer door het pad voor TOML te escapen (`\` en `"`) of een TOML-letterlijke string te gebruiken, en toets met een nep-`pwsh` op `PATH` onder HOSTILE. Commit als `fix(commitgate): pad in pwsh_test voor TOML ge-escaped`. Draai het e2e-deel van stap 1 ook met `CI=1`.
- [ ] **Stap 2: bewijs voor de PR-body**, met een wegwerptest buiten de repo-commit (`internal/testpath/zz_proof_test.go`, daarna `rm`): `TestProofTempDirVsGit` bewaart `dir := t.TempDir()` één keer (een tweede aanroep geeft een nieuwe map), doet `git init` in `dir` en vergelijkt `dir` met `git rev-parse --show-toplevel`. Draai hem zonder HOSTILE (PASS) en met HOSTILE (FAIL, met `lh link\x` in het pad); bewaar beide uitvoeringen voor de PR-body. Verwijder het bestand; `git status` is schoon.
- [ ] **Stap 3:** fragment `changelog.d/issue-651-vijandige-tmpdir-ci.md` (`type: internal`, Engels, `docs/releasing.md`: de naam volgt de branch). Commit; geen eigen push (`/lighthouse-write-pr`, met het bewijs uit stap 2).
- [ ] **Stap 4:** controleer "Klaar wanneer" uit de spec en de AC van #651: `grep -rn "resolvedTempDir\|realTempDir" internal` leeg; `ci.yml` toont de drie jobs met de `env:` en de e2e-stap van `secret-scan` zonder; go-standard bevat de drie valkuilen en shell-standard de ene, in beide varianten; de groene CI-run op `go-test`, `secret-scan` en `go-e2e` is pas na de push te controleren (de PR bestaat dan nog niet; `ci.yml` gaat in een controller-run via de workflow-pusher): dit is geen lokale controle, de controller beoordeelt de run en start zo nodig `/lighthouse-fix-pr`. Vink dit punt hier niet af.

---

## Bijlage: meting van 2026-12-06

`go test -count=1 -json ./...` onder HOSTILE gaf **89 rode top-level tests in 26 packages**. Eerste indeling op de eerste foutregel; de bouwer bevestigt per test.

| PR | Packages en tests |
|---|---|
| 1 glob | `transcripts` (1), `workplace` (`TestReadDeltaFromOffset`), `workplace/kennforge` (5, `TestRawTranscriptHostIsReadDeltaWithoutOffsets`, mirror), `workplace/local` (1), `nodeserve` (1), `pins` (`TestFindSourcePins_*`, 5), `triage.TestCatalog`, `cli.TestTriageJudgesInExport`, `usageguard` (`TestPauseParksOnce`, `TestUnreadablePayload`, `TestStopPrunesOldKeys`, `TestThreeRunsEachOnce`, `TestWithoutSessionIDRunIDIsSession`), `hooks.TestPermissionNewestToolUse`, `codelang` (3), `bashwrites.TestGateOnLogRunsAndStaysQuiet`, `telemetry/collect` (1: de glob in `setAssignment`, taak 3) |
| 2 quoting | `cli` (`TestClassifyAnswer*` 5, `TestExecJudge*` 6), `pusher` (9), `scheduled` (2), `deadline` (2), `commitgate` (6), `checkpointscan` (1), `usageguard.TestSpeechFixtures`, `pins.TestMeasureSource_neverRunsUpstreamHooks`, `pins/lane` (1), `review.TestBudgetSeamAnswer`, `hooks.TestUsageGateRefreshIsDetached` |
| 3 symlinks en rest | `agentaudit` (6), `bashwrites.TestFixtures`, `checkinstr` (1), `gitinvocations` (1), `history` (1), `cli` (`TestCollect*` 2, `TestHistory_*` 2, `TestLevelNotes*` 3, `TestServedRepos`), `dispatch` (7), `evidence` (1), `hooks.TestMainCommitGateTargetWithoutARepository` |
