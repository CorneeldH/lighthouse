# Scanner op kwetsbare dependencies — implementatieplan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Een push of PR die een nieuwe bekende kwetsbare dependency toevoegt, stopt; met
osv-scanner, per taalpack gedeclareerd, in `pre-push` en in CI.

**Architecture:** Een nieuw package `internal/vulnscan` met de pin, de scope (uit een
`vuln-scan.toml` per taalpack, ingelezen door `internal/packs`), de acceptlijst, het lezen van de
JSON van osv-scanner en het verschil basis/kop. Het verborgen subcommando `lighthouse vuln-scan`
(`internal/cli/vuln_scan.go`) roept dat aan vanuit het bestaande `pre-push`-blok en vanuit een
workflow-sjabloon. Het component `vuln-scan` in `pack/core` is eigenaar van die workflow.

**Tech Stack:** Go, cobra, BurntSushi/toml, osv-scanner v2 (extern binary), bash (pre-push-blok),
GitHub Actions.

**Spec:** [2026-12-08-issue-615-kwetsbare-dependencies-design.md](../specs/2026-12-08-issue-615-kwetsbare-dependencies-design.md)

**Afwijking van de spec (keuze van de ontwerper, gemeld aan de gebruiker):** de spec (5.8) laat de
workflow een basisunit blijven. `TestLevelsNameOnlyRealComponents` eist echter dat elk component
in een `levels.toml` een unit heeft. De workflow wordt daarom de unit van `vuln-scan`
(`[owners] "workflows/vuln-scan.yml" = "vuln-scan"`): op `light` installeert `init` hem niet. De
workflow hoeft zichzelf dus niet over te slaan, en de lint-check "workflow ontbreekt terwijl
`vuln-scan` aan staat" krijgt zijn volle betekenis. Taak 8 werkt de spec bij.

## Global Constraints

- Hookmeldingen, code, commentaar en namen zijn Engels; docs, spec, plan, commit- en PR-teksten
  Nederlands.
- Exit van `lighthouse vuln-scan`: `0` doorgaan, `10` geblokkeerd (nieuwe bevinding of `COULD NOT
  CHECK`). Elke andere code leest het blok als "binary kent het subcommando niet".
- `COULD NOT CHECK`-vorm op stderr: `pre-push: COULD NOT CHECK — <reden>; that is not a green light`
  (in `range`-modus het voorvoegsel `vuln-scan:` in plaats van `pre-push:`).
- Elke blokkerende melding eindigt met de tag `[vuln-scan/<reason-id>]`.
- Exitcodes van osv-scanner: `0` geen bevindingen, `1` bevindingen, `128` geen pakketbronnen
  (= geen bevindingen), `127`/`129`/`130` en elke andere: `COULD NOT CHECK`.
- Sleutel van een bevinding: (repo-relatief lockfilepad, pakketnaam, groep-ID). Groep-ID = het
  kleinste ID (lexicografisch) van `groups[].ids` van osv-scanner. Een acceptregel en een
  basisbevinding matchen op elk ID of elke alias van de groep.
- Pakket `stdlib` (ecosysteem `Go`) telt nooit.
- Een pad met een segment `testdata` valt altijd buiten de scope; `[vuln_scan] exclude` voegt
  fnmatch-globs toe op het repo-relatieve pad.
- De acceptlijst komt alleen uit `lighthouse.toml` op `<remote>/<default branch>` (pre-push) of de
  basisbranch-tip (CI); nooit uit de gepushte boom of de werkmap.
- osv-scanner krijgt altijd `--config=<tijdelijk leeg bestand>`.
- Component `vuln-scan`: `off` op `light`, `on` op `standard` en `strict`.
- Dogfood na elke wijziging onder `pack/`: `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null` en de geïnstalleerde kopie committen.
- Voor elke commit: `lighthouse imports check` naast de test-gate.

## Review Focus

1. **Push van een branch die niet HEAD is** (`git push origin other:other`): de scan moet de boom
   van de gepushte tip scannen, niet de werkmap. Test in taak 6: `TestScanUsesPushedTipNotWorktree`.
2. **Push zonder lockfilewijziging op een machine zonder osv-scanner**: moet exit 0 geven, zonder
   tool. Test in taak 7: `TestPrePushWithoutTriggerNeedsNoScanner`.
3. **Monorepo met twee `package-lock.json` en hetzelfde advisory in beide**: dezelfde bevinding in
   een *nieuwe* lockfile is nieuw. Test in taak 5: `TestSameAdvisoryInNewLockfileIsNew`.
4. **GHSA-ID in de acceptlijst, osv-scanner groepeert het onder een GO-ID**: de regel moet toch
   matchen via de aliassen. Test in taak 5: `TestAcceptMatchesAlias`.
5. **Lockfile die osv-scanner niet kan parsen, naast een andere met bevindingen (exit 1)**: moet
   `COULD NOT CHECK` zijn, niet "alleen de bevindingen". Test in taak 6:
   `TestUnparsedLockfileIsCouldNotCheck`.

---

### Task 1: Pin met licentietoets

**Files:**
- Create: `internal/vulnscan/pin.go`
- Test: `internal/vulnscan/pin_test.go`

**Interfaces:**
- Produces: `const OSVScannerVersion string`; `func NormalizeVersion(out string) string`;
  `func CheckVersion(out string) error`; `const InstallURL = "https://google.github.io/osv-scanner/installation/"`.

- [ ] **Stap 1: Kies de release.** Neem de nieuwste stabiele v2-release van
  `github.com/google/osv-scanner` (GitHub releases). Lees de `LICENSE` van die tag en noteer de
  licentie (verwacht Apache-2.0). Draai `osv-scanner --version` lokaal en noteer de exacte
  uitvoer: `NormalizeVersion` moet daar de versie uit halen.
- [ ] **Stap 2: Schrijf de falende tests**

```go
func TestCheckVersionAcceptsThePin(t *testing.T)        // CheckVersion(<echte --version-uitvoer van de pin>) == nil
func TestCheckVersionRejectsAnother(t *testing.T)       // err != nil, err.Error() bevat OSVScannerVersion en InstallURL
func TestNormalizeVersionReadsRealOutput(t *testing.T)  // de uitvoer uit stap 1 -> OSVScannerVersion
```

- [ ] **Stap 3: Draai:** `go test ./internal/vulnscan/ -run 'Version' -v`. Verwacht: FAIL (package bestaat niet).
- [ ] **Stap 4: Implementeer** naar het voorbeeld van `internal/secretscan/pin.go`. Het
  doc-commentaar bij de constante noemt de licentie, waar die gelezen is (URL van `LICENSE` op de
  tag) en dat ze verenigbaar is met de licentie van lighthouse, zoals `internal/importcheck/pins.go`.
- [ ] **Stap 5: Draai** dezelfde test. Verwacht: PASS.
- [ ] **Stap 6: Commit** `feat(vulnscan): pin osv-scanner met licentietoets (#615)`.

### Task 2: Declaratie per taalpack

**Files:**
- Create: `pack/go/vuln-scan.toml`, `pack/python/vuln-scan.toml`, `pack/node/vuln-scan.toml`,
  `pack/expo/vuln-scan.toml`
- Modify: `internal/packs/packs.go` (bestandscommentaar bovenaan, `type Pack`, de `switch rel` rond
  r. 340), `pack/go/requires.toml`, `pack/python/requires.toml`, `pack/node/requires.toml`,
  `pack/expo/requires.toml`, `pack/SOURCES.toml`
- Test: `internal/packs/vulnscan_test.go`

**Interfaces:**
- Produces: in `internal/packs`:
  `type VulnScanDecl struct { Lockfiles, Triggers []string }` en het veld
  `Pack.VulnScan *VulnScanDecl` (nil zonder bestand). `Triggers` bevat alleen de *extra*
  triggerpaden; elke lockfile is ook een trigger.

Formaat van `vuln-scan.toml` (niet gekopieerd, net als `detect.toml`):

```toml
# What osv-scanner scans for this package and what makes a push worth a scan (spec #615, 5.2).
# Patterns match the base name of a path that git tracks, at any depth.
lockfiles = ["uv.lock", "poetry.lock", "pylock.toml", "pdm.lock", "Pipfile.lock", "requirements*.txt"]
triggers = ["pyproject.toml"]
```

Inhoud per pack: go `lockfiles = ["go.mod"]`, `triggers = []`; node en expo
`lockfiles = ["package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock"]`,
`triggers = ["package.json"]`; python zoals hierboven.

- [ ] **Stap 1: Schrijf de falende tests**

```go
func TestShippedLanguagePacksDeclareVulnScan(t *testing.T)
// voor go, python, node, expo uit pack.Files: Pack.VulnScan != nil, Lockfiles niet leeg;
// go.Lockfiles == []string{"go.mod"}; node en expo gelijk.
func TestVulnScanDeclRejectsUnknownKey(t *testing.T)   // "lockfile = [...]" (typo) -> Load geeft fout
func TestVulnScanDeclRejectsEmptyLockfiles(t *testing.T)
func TestLanguagePacksRequireOSVScanner(t *testing.T)  // Requires van elk van de vier noemt osv-scanner met NeededBy "vuln-scan"
```

- [ ] **Stap 2: Draai:** `go test ./internal/packs/ -run 'VulnScan|OSVScanner' -v`. Verwacht: FAIL.
- [ ] **Stap 3: Implementeer** `case "vuln-scan.toml":` in de loader, strikt gedecodeerd
  (`md.Undecoded()` niet leeg = fout, zoals `guards.go`). Zet in elk `requires.toml`:
  `osv-scanner = ["vuln-scan"]`. Voeg de vier bestanden toe aan `pack/SOURCES.toml` in de vorm van
  de bestaande entries.
- [ ] **Stap 4: Draai** `go test ./internal/packs/ ./internal/repopins/ -v`. Verwacht: PASS
  (`sources_test.go` dekt `SOURCES.toml`).
- [ ] **Stap 5: Commit** `feat(packs): taalpacks declareren hun lockfiles voor vuln-scan (#615)`.

### Task 3: Scope

**Files:**
- Create: `internal/vulnscan/scope.go`
- Test: `internal/vulnscan/scope_test.go`

**Interfaces:**
- Consumes: `packs.Load(fsys fs.FS, name, version string) (packs.Pack, error)`, `pack.Files`,
  `manifest.Read(root) (manifest.Manifest, error)` (`.Packages`), `packs.VulnScanDecl`.
- Produces:
  - `type Scope struct { /* lockfiles, triggers, exclude []string */ }`
  - `func NewScope(decls []packs.VulnScanDecl, exclude []string) Scope`
  - `func ScopeFor(root string, exclude []string) (Scope, error)` — de declaraties van de packages
    in `.lighthouse/manifest.toml`, uit `pack.Files`.
  - `func (s Scope) IsLockfile(p string) bool`, `func (s Scope) IsTrigger(p string) bool` —
    `p` is repo-relatief met `/`.
  - `func (s Scope) Empty() bool`

- [ ] **Stap 1: Schrijf de falende tests**

```go
func TestScopeMatchesAtAnyDepth(t *testing.T)         // "web/package-lock.json" en "package-lock.json" -> IsLockfile
func TestScopeTriggerIncludesLockfiles(t *testing.T)  // IsTrigger("go.mod") en IsTrigger("pyproject.toml") (python-decl)
func TestScopeSkipsTestdata(t *testing.T)             // "internal/x/testdata/a/go.mod" -> !IsLockfile && !IsTrigger
func TestScopeHonoursExclude(t *testing.T)            // exclude ["vendor/*"]: "vendor/m/go.mod" -> !IsLockfile
func TestScopeRequirementsGlob(t *testing.T)          // "requirements-dev.txt" -> IsLockfile (python-decl)
func TestScopeForReadsManifestPackages(t *testing.T)  // temp root met manifest packages ["core","go"]: go.mod ja, package-lock.json nee
func TestScopeWithoutLanguagePackIsEmpty(t *testing.T)
```

- [ ] **Stap 2: Draai:** `go test ./internal/vulnscan/ -run Scope -v`. Verwacht: FAIL.
- [ ] **Stap 3: Implementeer.** Lockfile- en triggerpatronen matchen met `path.Match` op
  `path.Base(p)`. Exclude-globs matchen met fnmatch-semantiek op het hele pad (`*` matcht ook
  `/`), zoals `matchGlob` in `internal/codelang/check.go`. Kopieer die helper niet: verplaats hem
  naar een klein gedeeld package, of geef `codelang` een geëxporteerde variant, en laat
  `internal/codelang` hem gebruiken.
- [ ] **Stap 4: Draai** `go test ./internal/vulnscan/ ./internal/codelang/ -v`. Verwacht: PASS.
- [ ] **Stap 5: Commit** `feat(vulnscan): scope uit de packs van de repo (#615)`.

### Task 4: Config en acceptlijst

**Files:**
- Create: `internal/vulnscan/config.go`
- Test: `internal/vulnscan/config_test.go`

**Interfaces:**
- Produces:
  - `type Accept struct { ID, Reason string; Until time.Time }`
  - `type Config struct { Exclude []string; Accept []Accept }`
  - `func ParseConfig(lighthouseTOML []byte) (Config, error)` — leest alleen `[vuln_scan]`;
    ontbrekende tabel = lege Config.
  - `func ConfigAt(toplevel, ref string) (Config, error)` — `git show <ref>:lighthouse.toml`; een
    ref zonder dat bestand = lege Config; een ref die niet bestaat = fout.
  - `func (c Config) Active(today time.Time) []Accept` — regels met `Until` op of na `today`.

- [ ] **Stap 1: Schrijf de falende tests**

```go
func TestParseConfigReadsAcceptAndExclude(t *testing.T)    // het TOML-voorbeeld uit spec 5.5 -> 1 Accept, Until 2027-03-01, Exclude ["vendor/**"]
func TestParseConfigWithoutTableIsEmpty(t *testing.T)
func TestParseConfigRejectsMissingField(t *testing.T)      // accept zonder reason, zonder until, zonder id: elk een fout met de index van de regel
func TestParseConfigRejectsBadDate(t *testing.T)           // until = "maart" -> fout
func TestActiveDropsExpired(t *testing.T)                   // until 2026-12-07, today 2026-12-08 -> leeg; until 2026-12-08 -> blijft
func TestConfigAtReadsTheRefNotTheWorktree(t *testing.T)   // temp repo: commit A met accept X, werkmap met accept Y -> ConfigAt(A) heeft alleen X
func TestConfigAtWithoutFileIsEmpty(t *testing.T)
```

- [ ] **Stap 2: Draai:** `go test ./internal/vulnscan/ -run 'Config|Active' -v`. Verwacht: FAIL.
- [ ] **Stap 3: Implementeer.** `until` is een TOML-string `YYYY-MM-DD` (geen TOML-datum, zodat
  een typfout een leesbare fout geeft).
- [ ] **Stap 4: Draai** dezelfde test. Verwacht: PASS.
- [ ] **Stap 5: Commit** `feat(vulnscan): acceptlijst in lighthouse.toml (#615)`.

### Task 5: Rapport lezen en verschil basis/kop

**Files:**
- Create: `internal/vulnscan/report.go`, `internal/vulnscan/diff.go`
- Test: `internal/vulnscan/report_test.go`, `internal/vulnscan/diff_test.go`,
  `internal/vulnscan/testdata/report-*.json`

**Interfaces:**
- Produces:
  - `type Call int` met `CallUnknown`, `Called`, `NotCalled`; `func (c Call) String() string` →
    `"call unknown"`, `"called"`, `"not called"`.
  - `type Finding struct { Lockfile, Ecosystem, Package, Version, ID string; Aliases []string; Call Call }`
    (`ID` = groep-ID volgens Global Constraints; `Aliases` = alle IDs en aliassen van de groep).
  - `type Report struct { Findings []Finding; Sources []string }` (`Sources` = repo-relatieve
    paden van `results[].source.path`).
  - `func ParseReport(data []byte, treeRoot string) (Report, error)` — `treeRoot` is de map die
    van de absolute paden wordt afgehaald; een pad buiten `treeRoot` is een fout.
  - `type Verdict struct { New, Accepted []Finding; Existing int }`
  - `func Compare(base, head []Finding, accept []Accept) Verdict`

- [ ] **Stap 1: Leg fixtures vast.** Draai de gepinde osv-scanner één keer met `--format json` op
  een `go.mod` met een bekende kwetsbare module (bijvoorbeeld `golang.org/x/text v0.3.0`) en een
  `package-lock.json` met een kwetsbaar pakket; bewaar de uitvoer (ingekort tot `results` met
  `id` en `aliases` per vulnerability) als `testdata/report-go.json` en `testdata/report-npm.json`.
  Voeg met de hand `testdata/report-stdlib.json` toe (een pakket `stdlib`, ecosysteem `Go`).
- [ ] **Stap 2: Schrijf de falende tests**

```go
func TestParseReportGo(t *testing.T)            // Lockfile "go.mod", Package "golang.org/x/text", ID = kleinste van groups[].ids, Call uit experimentalAnalysis
func TestParseReportDropsStdlib(t *testing.T)   // report-stdlib.json -> geen Findings
func TestParseReportCallStates(t *testing.T)    // called:true -> Called; called:false -> NotCalled; geen analysis -> CallUnknown
func TestParseReportRejectsGarbage(t *testing.T) // "{" -> fout
func TestCompareOnlyNewBlocks(t *testing.T)     // base {A}, head {A,B} -> New {B}, Existing 1
func TestCompareUpgradeWithinSameAdvisory(t *testing.T) // zelfde lockfile+pakket+ID, andere Version -> niet New
func TestSameAdvisoryInNewLockfileIsNew(t *testing.T)   // base {web/package-lock.json:X:ID}, head ook {app/package-lock.json:X:ID} -> New 1
func TestAcceptMatchesAlias(t *testing.T)       // accept ID = een GHSA-alias van een GO-groep -> in Accepted, niet in New
func TestBaseMatchesOnAlias(t *testing.T)       // basis kent de groep onder een ander kleinste ID (andere aliasset) maar deelt een alias -> niet New
```

- [ ] **Stap 3: Draai:** `go test ./internal/vulnscan/ -run 'Report|Compare|Advisory|Alias' -v`. Verwacht: FAIL.
- [ ] **Stap 4: Implementeer.** `Compare` matcht een kopbevinding op een basisbevinding met
  hetzelfde `Lockfile` en `Package` en een gedeeld element van `Aliases`; een acceptregel matcht
  als `Accept.ID` in `Aliases` staat.
- [ ] **Stap 5: Draai** dezelfde test. Verwacht: PASS.
- [ ] **Stap 6: Commit** `feat(vulnscan): osv-rapport lezen en alleen nieuwe advisories tellen (#615)`.

### Task 6: Scan van een boom

**Files:**
- Create: `internal/vulnscan/scan.go`, `internal/vulnscan/reasons.go`
- Test: `internal/vulnscan/scan_test.go`

**Interfaces:**
- Consumes: `Scope`, `ParseReport`, `CheckVersion`.
- Produces:
  - `reasons.go`: de blokkerende redenen als constanten en één lijst
    `var Reasons = []string{ReasonNewAdvisory, ReasonNoScanner, ReasonWrongVersion, ReasonDatabaseUnreachable, ReasonScanFailed, ReasonLockfileUnread, ReasonBadAccept}`
    met de waarden `"new-advisory"`, `"no-scanner"`, `"wrong-version"`, `"database-unreachable"`,
    `"scan-failed"`, `"lockfile-unread"`, `"bad-accept"`.
  - `type CouldNotCheck struct { Reason, Msg string }` (implementeert `error`).
  - `type Deps struct { LookPath func(string) (string, error); Run func(ctx context.Context, name string, args []string, dir string) (stdout []byte, exit int, err error) }`
    en `func DefaultDeps() Deps`.
  - `func CheckScanner(deps Deps) error` — `*CouldNotCheck` met `ReasonNoScanner` of `ReasonWrongVersion`.
  - `func ScanTree(ctx context.Context, deps Deps, toplevel, commit string, scope Scope, callAnalysis bool) (Report, error)`
    — zet de bestanden van `commit` uit met `git archive` in een tijdelijke map (bij
    `callAnalysis` de hele boom, anders alleen de lockfiles uit de scope), draait
    `osv-scanner scan source --format json --config=<leeg tmp-bestand> [--no-call-analysis=go] --lockfile=<pad>...`,
    en geeft een `*CouldNotCheck` terug volgens de Global Constraints.
  - `func Lockfiles(toplevel, commit string, scope Scope) ([]string, error)` — `git ls-tree -r --name-only <commit>`, gefilterd op `scope.IsLockfile`.

- [ ] **Stap 1: Schrijf de falende tests** met een osv-scanner-stub (`stubbin.MakeScript`) die
  vaste JSON en een vaste exitcode geeft en zijn argumenten logt.

```go
func TestScanTreeExit1IsFindings(t *testing.T)
func TestScanTreeExit128IsEmpty(t *testing.T)
func TestScanTreeExit129IsDatabaseUnreachable(t *testing.T) // errors.As -> CouldNotCheck.Reason == ReasonDatabaseUnreachable
func TestScanTreeOtherExitIsScanFailed(t *testing.T)        // 127, 130, 2
func TestScanTreeBadJSONIsScanFailed(t *testing.T)
func TestUnparsedLockfileIsCouldNotCheck(t *testing.T)      // twee lockfiles in scope, JSON noemt er één, exit 1 -> ReasonLockfileUnread
func TestScanTreePassesEmptyConfig(t *testing.T)            // log bevat --config=<pad>, en dat bestand is leeg
func TestRepoOSVConfigDoesNotFilter(t *testing.T)           // boom met osv-scanner.toml die het advisory negeert: de stub krijgt --config, de bevinding blijft
func TestScanUsesPushedTipNotWorktree(t *testing.T)         // werkmap heeft een andere go.mod dan commit: de stub ziet de go.mod van commit
func TestScanTreeWithoutCallAnalysisPassesNoCallFlag(t *testing.T) // callAnalysis=false -> --no-call-analysis=go in de args
func TestCheckScannerMissingAndWrongVersion(t *testing.T)
```

- [ ] **Stap 2: Draai:** `go test ./internal/vulnscan/ -run 'ScanTree|Lockfile|OSVConfig|PushedTip|CheckScanner' -v`. Verwacht: FAIL.
- [ ] **Stap 3: Implementeer.** "Niet gelezen" = een lockfile uit `Lockfiles(...)` die niet in
  `Report.Sources` staat. Gebruik `t.TempDir()`-veilige temp-mappen en ruim op bij elke uitkomst.
- [ ] **Stap 4: Draai** dezelfde test. Verwacht: PASS.
- [ ] **Stap 5: Commit** `feat(vulnscan): scan van een commit met osv-scanner (#615)`.

### Task 7: Het subcommando

**Files:**
- Create: `internal/cli/vuln_scan.go`, `internal/vulnscan/run.go`
- Modify: de registratie van verborgen commando's in `internal/cli` (waar `newSecretScanCommand()` wordt toegevoegd)
- Test: `internal/vulnscan/run_test.go`, `internal/cli/vuln_scan_test.go`

**Interfaces:**
- Consumes: alles uit taak 3–6; `secretscan.ParseRefLines`, `secretscan.Classify` (voor
  verwijderingen, entire-refs en de tips); `levels.ReadInstalled(root)` en `.Stand("vuln-scan")`;
  `config.Run([]string{"forge.default_branch"}, out, errOut)` voor de default branch.
- Produces:
  - `type Range struct { Base, Head string }` (Base leeg = geen basis).
  - `func Run(ctx context.Context, deps Deps, toplevel string, ranges []Range, acceptRef string, today time.Time, errOut io.Writer) (exit int)`
    — de stappen 4–8 van spec 5.4 over alle ranges; schrijft de meldingen; geeft 0 of 10.
  - CLI: `lighthouse vuln-scan pre-push <remote> <url>` (ref-regels op stdin) en
    `lighthouse vuln-scan range <base> <head>`; verborgen, `Long` noemt de exitcodes zoals
    `secret-scan`.

Gedrag dat de tests vastleggen:

- `vuln-scan` uit in `.lighthouse/components.toml`: exit 0, zonder osv-scanner, zonder uitvoer.
- Basis per tip in pre-push: `git merge-base <tip> <remote-sha>` als de remote-sha lokaal bestaat,
  anders `git merge-base <tip> <remote>/<default>`; geen van beide: geen basis. In `range`:
  `git merge-base <base> <head>`.
- Geen basis: scan de kop, schrijf de meetregel, exit 0.
- Geen triggerpad in `git diff --name-only <basis> <kop>` (na scope): exit 0 zonder tool.
- `acceptRef` = `<remote>/<default>` (pre-push) of `<base>` (range); `ConfigAt(acceptRef)` faalt
  of geeft een parsefout: `COULD NOT CHECK` met `ReasonBadAccept`.
- Meldingsvorm per nieuwe bevinding (stderr, één regel elk):
  `pre-push: BLOCKED — <lockfile>: <package> <version>: <ID> (<call>) [vuln-scan/new-advisory]`,
  dan één regel remedie: `          choose a version without this advisory, or accept it in [vuln_scan] of lighthouse.toml through a merged PR`.
- Meetregel (altijd als er gescand is): `vuln-scan: <n> existing advisory(ies) not blocking; <m> accepted (<ID> until <date>, ...)`.

- [ ] **Stap 1: Schrijf de falende tests** (temp-repo's met een bare remote, osv-scanner-stub
  die per boom JSON kiest op basis van de inhoud van de lockfile):

```go
func TestPrePushBlocksNewAdvisory(t *testing.T)            // exit 10, stderr bevat pakket, versie, ID en "[vuln-scan/new-advisory]"
func TestPrePushPassesExistingAdvisory(t *testing.T)       // advisory al op origin/main -> exit 0, meetregel "1 existing"
func TestPrePushWithoutTriggerNeedsNoScanner(t *testing.T) // alleen README gewijzigd, geen osv-scanner op PATH -> exit 0
func TestPrePushMissingScannerWithTriggerBlocks(t *testing.T) // "[vuln-scan/no-scanner]", "that is not a green light"
func TestPrePushComponentOffIsSilent(t *testing.T)
func TestPrePushNewBranchUsesMergeBaseWithDefault(t *testing.T)
func TestPrePushFirstPushOnlyMeasures(t *testing.T)        // remote zonder default branch -> exit 0
func TestAcceptOnlyFromDefaultBranch(t *testing.T)         // accept in de gepushte commit, niet op origin/main -> exit 10
func TestAcceptFromDefaultBranchPasses(t *testing.T)       // accept op origin/main -> exit 0, meetregel noemt het ID
func TestExpiredAcceptBlocks(t *testing.T)                 // until gisteren -> exit 10
func TestNotCalledStillBlocks(t *testing.T)                // stub: called:false -> exit 10, regel bevat "(not called)"
func TestRangeUsesMergeBase(t *testing.T)                  // main kreeg na de afsplitsing een upgrade uit het advisory; branch niet -> exit 0
func TestCLIExitCodes(t *testing.T)                        // onbekend subcommando en verkeerd aantal args -> exit 10 met COULD NOT CHECK
```

- [ ] **Stap 2: Draai:** `go test ./internal/vulnscan/ ./internal/cli/ -run 'PrePush|Accept|Range|NotCalled|CLIExit' -v`. Verwacht: FAIL.
- [ ] **Stap 3: Implementeer** `Run` en de CLI naar het patroon van `internal/cli/secret_scan.go`
  (`ssRun`-achtige recover → `COULD NOT CHECK`, exit 10). Deel de helpers niet met
  `secret_scan.go` door te kopiëren: als een helper (`ssRun`, `ssCommand`) zonder wijziging past,
  maak hem generiek en gebruik hem in beide.
- [ ] **Stap 4: Draai** dezelfde test, daarna `go test -race ./internal/...`. Verwacht: PASS.
- [ ] **Stap 5: Commit** `feat(cli): verborgen subcommando vuln-scan voor pre-push en CI (#615)`.

### Task 8: Component, pre-push-blok, init en level-check

**Files:**
- Modify: `pack/core/levels.toml`, `internal/packs/component.go` (`fileComponent`),
  `pack/core/scripts/secret-scan-block.sh`, `internal/initcmd/prepushhook.go`,
  `internal/hooks/levelcheck.go`, `internal/packs/component_test.go`
  (`TestCoreLevelsTable`, en een nieuwe rij voor de workflow-owner), de spec (5.8)
- Test: `internal/packs/component_test.go`, `internal/initcmd/prepushhook_test.go` (of het
  bestaande testbestand van `reconcilePrePush`), `internal/hooks/levelcheck_test.go`,
  `internal/secretscan/blockrun_test.go`

**Interfaces:**
- Consumes: `lighthouse vuln-scan pre-push` (taak 7).
- Produces: component `vuln-scan` (eigenaar van `workflows/vuln-scan.yml`, taak 9); het blok
  roept beide subcommando's aan.

- [ ] **Stap 1: Schrijf de falende tests**

```go
func TestWorkflowWithOwnerHasThatComponent(t *testing.T) // fileComponent(".github/workflows/lighthouse-vuln-scan.yml") -> "vuln-scan"; zonder owner -> base
// TestCoreLevelsTable: light vuln-scan == off; standard en strict noemen hem niet.
func TestPrePushBlockInstalledWhenOnlyVulnScanOn(t *testing.T)   // secret-scan off, vuln-scan on -> blok staat er
func TestPrePushBlockRemovedWhenBothOff(t *testing.T)
func TestLevelCheckWarnsForVulnScanWithoutBlock(t *testing.T)    // "lighthouse: vuln-scan is on but .git/hooks/pre-push has no ... block — run lighthouse init --upgrade"
func TestBlockRunsVulnScanAfterSecretScan(t *testing.T)          // stub-binary logt: eerst secret-scan, dan vuln-scan, beide met dezelfde ref-regels op stdin
func TestBlockStopsOnVulnScanExit10(t *testing.T)
func TestBlockCouldNotCheckOnOtherVulnScanExit(t *testing.T)     // exit 2 -> "pre-push: COULD NOT CHECK — ... vuln-scan ..."
```

- [ ] **Stap 2: Draai:** `go test ./internal/packs/ ./internal/initcmd/ ./internal/hooks/ ./internal/secretscan/ -run 'Workflow|CoreLevels|PrePushBlock|LevelCheck|Block' -v`. Verwacht: FAIL.
- [ ] **Stap 3: Implementeer.**
  - `levels.toml`: `[owners] "workflows/vuln-scan.yml" = "vuln-scan"`, `[light.components] vuln-scan = "off"`.
  - `fileComponent`: een pad onder `WorkflowPrefix` met een `[owners]`-regel
    `workflows/<naam>.yml` krijgt die eigenaar; zonder regel blijft het base.
  - Het blok: na de `secret-scan`-aanroep (en vóór `exec < "$_lh_refs"`) een tweede aanroep
    `"$_lh_bin" vuln-scan pre-push "$@" < "$_lh_refs"`, met hetzelfde `case`. Elk subcommando
    controleert zijn eigen component, dus het blok roept beide altijd aan. De markers blijven.
  - `secretScanSetup`/`reconcilePrePush`: het blok staat er als `secret-scan` *of* `vuln-scan` op
    `on` staat. Werk de stderr-regels niet om: ze blijven `secret-scan block …`.
  - `levelcheck.go`: dezelfde controle als voor `secret-scan`, ook voor `vuln-scan`; één regel per
    component dat aan staat zonder blok.
  - Spec 5.8: vervang de alinea over de basisunit door de afwijking uit de kop van dit plan.
- [ ] **Stap 4: Draai** dezelfde test en `go test ./internal/packs/ ./internal/initcmd/ ./internal/levels/`. Verwacht: PASS.
- [ ] **Stap 5: Commit** `feat(core): component vuln-scan in het pre-push-blok (#615)`.

### Task 9: Workflow-sjabloon en de CI-check

**Files:**
- Create: `pack/core/workflows/vuln-scan.yml`, `internal/vulnscan/cicheck.go`,
  `internal/packcontract/workflowvulnscan_test.go`
- Modify: `internal/cli/lint.go` (na `lintcheck.Run`), `pack/SOURCES.toml`
- Test: `internal/vulnscan/cicheck_test.go`

**Interfaces:**
- Consumes: `OSVScannerVersion`; `levels.ReadInstalled`.
- Produces: `func CheckCI(root string) (findings []string, err error)` — leeg als `vuln-scan` uit
  staat; anders een bevinding als `.github/workflows/lighthouse-vuln-scan.yml` ontbreekt of zijn
  `VERSION` niet gelijk is aan `OSVScannerVersion`. `lint check` telt een bevinding als exit 1 en
  een `err` als `COULD NOT CHECK` (exit 3), met de bestaande voorrang 1 boven 3 boven 0.

De workflow: `on: pull_request, push`, `permissions: contents: read`, `actions/checkout` en
`actions/setup-go` gepind op dezelfde SHA als in `secret-scan.yml`, `fetch-depth: 0`,
`persist-credentials: false`. Stappen: osv-scanner installeren (`VERSION`, `SHA256` van het
linux-amd64-binary, `sha256sum -c`), de lighthouse-binary ophalen zoals
`unblock-dependents.yml` (r. 85–110: `gh release download`, of `go build` bij versie `dev`), dan
`lighthouse vuln-scan range "$BASE" "$HEAD"` met `BASE`/`HEAD` via `env`: bij `pull_request`
`github.event.pull_request.base.sha` en `github.event.pull_request.head.sha`, bij `push`
`github.event.before` (alle nullen: de default branch) en `github.sha`.

- [ ] **Stap 1: Schrijf de falende tests**

```go
func TestVulnScanWorkflowPinMatchesBinary(t *testing.T)   // VERSION in pack/core/workflows/vuln-scan.yml == OSVScannerVersion
func TestVulnScanWorkflowPassesValuesThroughEnv(t *testing.T) // geen ${{ ... }} in een run:-regel
func TestCheckCIOffIsEmpty(t *testing.T)
func TestCheckCIMissingWorkflow(t *testing.T)
func TestCheckCIVersionMismatch(t *testing.T)
func TestLintCheckReportsMissingVulnScanWorkflow(t *testing.T) // via lintRun: exit 1
```

- [ ] **Stap 2: Draai:** `go test ./internal/vulnscan/ ./internal/packcontract/ ./internal/cli/ -run 'VulnScanWorkflow|CheckCI|LintCheckReports' -v`. Verwacht: FAIL.
- [ ] **Stap 3: Implementeer.** Haal de SHA256 van het release-asset uit de checksums-file van de
  release van taak 1. Voeg het sjabloon toe aan `pack/SOURCES.toml`.
- [ ] **Stap 4: Draai** dezelfde test en `go run ./cmd/lighthouse lint check`. Verwacht: PASS;
  `lint check` geeft nog een bevinding tot taak 11 de workflow installeert, en dat is de bedoeling.
- [ ] **Stap 5: Commit** `feat(core): workflow vuln-scan en de CI-check in lint check (#615)`.

### Task 10: Canary per blokkerende reden

**Files:**
- Create: `internal/vulnscan/canary_test.go`

**Interfaces:**
- Consumes: `Reasons` (taak 6), `Run` (taak 7).

- [ ] **Stap 1: Schrijf de test.** Eén tabel `canaries map[string]func(t *testing.T) (exit int, stderr string)`
  met een geval per reden uit `Reasons`. Per geval moet `exit == 10` en moet stderr
  `[vuln-scan/<reason>]` bevatten. Daarnaast:

```go
func TestEveryReasonHasACanary(t *testing.T)  // keys(canaries) == Reasons, in beide richtingen
func TestCanaries(t *testing.T)               // draait elk geval
```

- [ ] **Stap 2: Draai:** `go test ./internal/vulnscan/ -run 'Canar' -v`. Verwacht: PASS als taak
  6–7 elke reden al taggen; anders FAIL op de ontbrekende tag. Herstel dan de melding, niet de test.
- [ ] **Stap 3: Mutatiecontrole.** Haal tijdelijk één reden uit de `Reasons`-lijst: de test moet
  rood worden. Zet hem terug.
- [ ] **Stap 4: Commit** `test(vulnscan): canary per blokkerende reden (#615)`.

### Task 11: Docs, changelog, dogfood

**Files:**
- Create: `docs/vuln-scan.md`, `changelog.d/<volgnummer>-vuln-scan.md` (vorm van de bestaande fragmenten)
- Modify: `docs/levels.md`, `docs/architecture/packs.md`, `docs/lint-check.md`,
  `docs/secret-scan.md` (één zin: het blok roept nu ook `vuln-scan` aan), `e2e/dogfood_test.go`
  (de workflow is geregistreerd), de geïnstalleerde kopie (`.github/workflows/lighthouse-vuln-scan.yml`,
  `.lighthouse/manifest.toml`, `.lighthouse/scripts/secret-scan-block.sh`, …)

- [ ] **Stap 1: Schrijf `docs/vuln-scan.md`** (Nederlands, naar `docs/secret-scan.md`): het blok,
  het subcommando en zijn volgorde, de scope en `[vuln_scan]`, de acceptlijst met het voorbeeld uit
  spec 5.5, de stand, de pin en hoe je hem ophoogt (constante + workflow in één PR), de workflow.
- [ ] **Stap 2: Dogfood:** `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null`, dan nogmaals. Verwacht bij de tweede: `No changes.`
- [ ] **Stap 3: Echte scan op lighthouse zelf** (met de gepinde osv-scanner op `PATH`):
  `go run ./cmd/lighthouse vuln-scan range origin/main HEAD`. Verwacht: exit 0, een meetregel. Een
  exit 10 op een advisory dat al op `origin/main` stond, is een bug in `Compare`.
- [ ] **Stap 4: Volledige verificatie:** `go test -race ./...`, `lighthouse imports check`,
  `go run ./cmd/lighthouse lint check` (nu groen), `go test -tags canary ./internal/canary/`.
  Verwacht: alles PASS.
- [ ] **Stap 5: Commit** `docs(vuln-scan): documentatie, changelog en dogfood (#615)`.
