# Levende architectuurdocs: implementatieplan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `docs/architecture/` met een systeemdoc en een doc per area, waarvan de codeafgeleide delen
uit `lighthouse architecture generate` komen en `lighthouse architecture check` in CI faalt zodra docs
en code uit elkaar lopen.

**Architecture:** Een nieuw package `internal/architecture` laadt de repo (config, Go-packages via
`GOOS=linux go list -tags e2e -json ./...`, skills, `git ls-files`), parseert de docs (YAML front
matter, managed block, kopjes) en levert `Generate` en `Check`. `internal/cli/architecture.go` hangt
er twee subcommando's aan naar het voorbeeld van `lighthouse direction check`. CI draait de check in
de job `go`.

**Tech Stack:** Go 1.26, `gopkg.in/yaml.v3` (front matter), `go/doc` (synopsis), `go/parser`
(packagecomment van test-only packages), cobra, `internal/agentsmd` (markers), `internal/mdlinks`
(dode links), `internal/config` (koppentabel).

**Spec:** [2026-12-07-levende-architectuurdocs-design.md](../specs/2026-12-07-levende-architectuurdocs-design.md)

## Global Constraints

- Map uit `[paths] architecture`; lighthouse zet `docs/architecture`. Niet gezet: `generate` schrijft
  niets, `check` print één regel op stderr en eindigt met exit 0.
- Areas: precies de `*.md` in `[paths] areas` (`docs/developer/areas/`); geen tweede lijst.
- Een area zonder architectuurdoc is géén bevinding (spec §5.1 en §5.5, verduidelijkt na de
  planreview, r1-f4): een area zonder eenheden krijgt geen doc, en een area die eenheden zou
  bezitten zonder doc, valt op als "package/skill zonder area". Bevinding is alleen een
  architectuurdoc zonder richtingsdoc. Een `paths`-entry valt buiten de dekkingseis (§5.2), dus een
  verwijderde doc met alleen `paths` is niet te zien; dat is de keuze van de spec.
- Docs Engels; `docs/architecture/**` in `[project] code_language_paths`. Kopjes in de docs: de
  `en`-variant; lezen accepteert elke variant.
- Markers: `<!-- lighthouse:begin architecture -->` … `<!-- lighthouse:end architecture -->`
  (`agentsmd.Begin("architecture")`, `agentsmd.End("architecture")`). Buiten de markers raakt de
  generator niets aan.
- Go-packages altijd met `GOOS=linux go list -tags e2e`; testimports tellen niet mee.
- Uitvoer van `generate` deterministisch: gesorteerd, geen tijdstempel, slash-paden.
- `summary`: één regel, niet leeg, hoogstens 120 tekens (runes).
- Lengte: systeemdoc hoogstens 100 regels, area-doc hoogstens 300, blok meegeteld.
- `check`: elke bevinding als `path:line: message` op stdout. Exit 0 geen bevinding, 1 minstens één,
  2 `COULD NOT CHECK` (geen repo-root, `go list` of `git ls-files` faalt, front matter niet te
  parsen, `lighthouse.toml` of `headings.toml` niet te laden).
- `(no test yet)` maakt niet rood; het aantal per doc gaat naar stderr.
- Meldingen van de CLI zijn Engels (zoals `agent-audit` sinds #688).
- Niet in de commit-test-gate; wel een stap in `.github/workflows/ci.yml`, job `go`.
- Generiek maken in `pack/core` is een niet-doel: `init` seedt niets.

## Review Focus

1. **Test-only package** (`e2e`, `internal/canary`, `internal/repopins`): `go list` geeft geen
   `.Doc`; de comment komt uit de testbestanden. `e2e` en `internal/repopins` hebben er een en zijn
   dus geen bevinding; `internal/canary` wel tot taak 8. Test in taak 2 (`TestListPackagesTestOnlyDoc`).
2. **Overlappende patronen in twee areas** (`internal/runs/...` in A, `internal/runs/x` in B): een
   dubbele eigenaar is een bevinding bij beide entries, niet stil "de specifiekste wint". Test in
   taak 5 (`TestCheckUnitOwnedTwice`).
3. **Generate twee keer**: de tweede run verandert niets, ook bij een doc met CRLF of zonder slot-newline.
   Test in taak 4 (`TestGenerateIdempotent`).
4. **Repopad met slash aan het eind of met regelnummer** (`internal/dispatch/`,
   `internal/x.go:12`): een slash aan het eind is een bestaande map; een `:` maakt de span geen
   repopad (geen vals rood). Test in taak 6 (`TestCheckRepoPathForms`).
5. **Doc zonder markers**: `generate` voegt het blok in na de H1 (of na de front matter), en `check`
   meldt dat het blok ontbreekt in plaats van een crash. Tests in taak 4 en 5.

---

## Bestandsstructuur

| Bestand | Verantwoordelijkheid |
|---|---|
| `internal/architecture/repo.go` | `Config`, `Repo`, `Load`: config, packages, skills, tracked files |
| `internal/architecture/doc.go` | `Doc`, `ParseDoc`, `ReadDocs`: front matter, blok, kopjes, secties |
| `internal/architecture/generate.go` | eigenaarschap, blokken renderen, `SetBlock`, `Generate` |
| `internal/architecture/check.go` | `Check`: de structuurbevindingen (taak 5) |
| `internal/architecture/prose.go` | de prozabevindingen (taak 6), aangeroepen uit `Check` |
| `internal/architecture/fixture_test.go` | `fixtureRepo(t, files)`: git-repo met mini-module voor alle tests |
| `internal/cli/architecture.go` | `lighthouse architecture generate|check` |
| `internal/config/config.go` + `tests/pack/fixtures/config-schema.json` | sleutel `paths.architecture` |
| `pack/core/headings.toml` (+ geïnstalleerde `.lighthouse/headings.toml`) | zes kop-sleutels |
| `docs/architecture/README.md`, `docs/architecture/<area>.md` | de docs zelf |
| `ci/domains/domains.go`, `.github/workflows/ci.yml`, `AGENTS.md`, `lighthouse.toml`, `changelog.d/` | inbedding |

---

### Task 1: Configsleutel en kop-sleutels

**Files:**
- Modify: `internal/config/config.go:84-86` (schema), `tests/pack/fixtures/config-schema.json`
- Modify: `pack/core/headings.toml` (na de sectie `# Architecture scan`), daarna dogfood-init
- Test: `internal/config/config_test.go`, `internal/config/headings_parity_test.go`

**Interfaces:**
- Produces: configsleutel `paths.architecture` (kStr, geen default); kop-sleutels `arch_what_it_does`,
  `arch_main_flows`, `arch_invariants`, `arch_start_reading`, `arch_rejected`, `arch_pitfalls`.

- [ ] **Step 1: Schrijf de falende test** `TestParseHeadingsArchitectureKeys` in
  `headings_parity_test.go`: `ParseHeadings` op `../../pack/core/headings.toml`, en voor elke sleutel
  `table.Heading(key, "en")` gelijk aan respectievelijk `What it does`, `Main flows`, `Invariants`,
  `Where to start reading`, `Rejected approaches`, `Known pitfalls`; `nl` gelijk aan `Wat het doet`,
  `Hoofdstromen`, `Invarianten`, `Waar je begint met lezen`, `Afgewezen aanpakken`,
  `Bekende valkuilen`.
- [ ] **Step 2:** `go test ./internal/config/ -run 'TestParseHeadingsArchitectureKeys'` → FAIL (onbekende sleutel).
- [ ] **Step 3:** Voeg de zes tabellen toe onder een kop `# Architecture docs` in
  `pack/core/headings.toml`. Voeg `{"paths.architecture", kStr}` toe na `paths.strategy` in `schema`,
  en `"paths.architecture"` op dezelfde plek in `config-schema.json` (met het type zoals de
  buren).
- [ ] **Step 4:** `go test ./internal/config/` → PASS (ook `TestSchemaMatchesSnapshot`).
- [ ] **Step 5:** Dogfood:
  `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null`,
  accepteer de diff van `.lighthouse/headings.toml`; daarna geeft dezelfde run zonder wijziging
  `No changes.`.
- [ ] **Step 6: Commit** `feat(config): paths.architecture en kop-sleutels voor architectuurdocs (#726)`.

### Task 2: Repo laden: config, packages, skills, tracked files

**Files:**
- Create: `internal/architecture/repo.go`, `internal/architecture/fixture_test.go`,
  `internal/architecture/repo_test.go`

**Interfaces:**
- Produces:

```go
// Package architecture generates and checks the architecture docs: one system doc and one doc
// per area, whose code-derived parts come from the code itself.
package architecture

type Config struct {
	Dir      string // [paths] architecture, slash-separated, relative to root; "" means off
	AreasDir string // [paths] areas
}
func ReadConfig(root string) (Config, error) // error only for an unparsable lighthouse.toml

type Package struct {
	Dir       string   // relative to root, slash-separated: "internal/dispatch"
	Doc       string   // synopsis of the package comment; "" when there is none
	Imports   []string // Dirs of non-test imports inside the module, sorted, deduplicated
	FirstFile string   // first Go file (GoFiles, else TestGoFiles, else XTestGoFiles), relative
}
type Skill struct {
	Dir    string // "pack/core/skills/start-issue"
	Source string // SKILL.md that carries the description; "" when neither form exists
	Doc    string // synopsis of the description; "" when missing
}
type Repo struct {
	Root     string
	Config   Config
	Areas    []string // names of the *.md in AreasDir, sorted
	Packages []Package // sorted by Dir
	Skills   []Skill   // sorted by Dir
	Tracked  []string  // git ls-files, sorted
}
// Load fills Repo; every error means COULD NOT CHECK. Call only with Config.Dir set.
func Load(root string, cfg Config) (*Repo, error)
// HasPath is whether git tracks p as a file, or tracks a file under p ("p/" allowed).
func (r *Repo) HasPath(p string) bool
```

- Fixture-helper (test-only, gebruikt door taak 3–7):
  `func fixtureRepo(t *testing.T, files map[string]string) string` maakt een git-repo in
  `t.TempDir()` (git-env geïsoleerd zoals `directionRepo` in `internal/cli/direction_test.go`),
  schrijft `files`, kopieert `../../pack/core/headings.toml` naar `.lighthouse/headings.toml`, doet
  `git add -A`, en geeft de root terug. `const fixtureGoMod = "module example.com/fx\n\ngo 1.21\n"`.
  Zet in de helper `t.Setenv("GOWORK", "off")` en `t.Setenv("GOFLAGS", "")`.

- [ ] **Step 1: Schrijf de falende tests** in `repo_test.go`:
  - `TestReadConfigOff`: zonder `[paths] architecture` → `Config{Dir: ""}`, geen fout.
  - `TestLoadPackages`: fixture met `a/a.go` (`// Package a does A.`), `b/b.go` dat `example.com/fx/a`
    en `fmt` importeert, en `b/b_test.go` dat `example.com/fx/c` importeert; `c/c.go`. Verwacht
    `Packages` = `a`, `b`, `c` met `b.Imports == []string{"a"}` (testimport `c` telt niet) en
    `a.Doc == "Package a does A."`.
  - `TestLoadPackagesE2ETag`: `t/t_test.go` met `//go:build e2e` en een packagecomment → package `t`
    staat in `Packages`.
  - `TestListPackagesTestOnlyDoc`: test-only package met comment in `x_test.go` → `Doc` gevuld;
    zonder comment → `Doc == ""` en `FirstFile == "y/y_test.go"`.
  - `TestLoadSkills`: `pack/core/skills/one/SKILL.md` met `description: 'Does one. More.'`,
    `pack/core/skills/two/claude/SKILL.md` + `agents/SKILL.md` met een folded `description: >`,
    `pack/core/skills/three/notes.md` → `one.Doc == "Does one."`, `two.Source` eindigt op
    `claude/SKILL.md`, `three.Source == ""`.
  - `TestLoadGoListFails`: `a/a.go` met `packag a` (fout in de packageclausule) → `Load` geeft een
    fout. Een fout in een functiebody is niet genoeg: `go list` leest alleen clausule en imports.
  - `TestHasPath`: getrackt `docs/x.md` → `HasPath("docs")`, `HasPath("docs/")`,
    `HasPath("docs/x.md")` waar; `HasPath("doc")` onwaar.
- [ ] **Step 2:** `go test ./internal/architecture/` → FAIL (package bestaat niet).
- [ ] **Step 3: Implementeer** `ReadConfig` (eigen `toml.DecodeFile` op `[paths]`, zoals
  `direction.readPaths`; ontbrekend bestand is lege config) en `Load`:
  - `go list`: `exec.Command("go", "list", "-tags", "e2e", "-json", "./...")`, `Dir = root`,
    `Env = append(os.Environ(), "GOOS=linux")`; decodeer de JSON-stroom zoals `gate.goList`. Neem de
    modulepath uit `Module.Path`; `Dir` = importpath zonder `modulepath + "/"`.
  - `Doc`: `.Doc` van `go list`; is die leeg en `GoFiles` leeg, dan `go/parser.ParseFile` met
    `PackageClauseOnly|ParseComments` op elk testbestand tot er een `f.Doc` is, en daarvan
    `new(doc.Package).Synopsis(f.Doc.Text())`.
  - Skills: unieke `pack/<p>/skills/<name>`-prefixen uit `Tracked`. Bron: `SKILL.md` als die getrackt
    is, anders `claude/SKILL.md` als zowel `claude/SKILL.md` als `agents/SKILL.md` getrackt zijn,
    anders `""`. Beschrijving: front matter met `yaml.v3` in een `struct{ Description string }`,
    dan `new(doc.Package).Synopsis(desc)`.
  - `Tracked`: `git -C root ls-files -z`.
  - `Areas`: `os.ReadDir(root/AreasDir)`, `*.md`, zonder extensie; `AreasDir` leeg is een fout.
- [ ] **Step 4:** `go test ./internal/architecture/` → PASS.
- [ ] **Step 5: Commit** `feat(architecture): repo laden voor de architectuurdocs (#726)`.

### Task 3: Docs parseren

**Files:**
- Create: `internal/architecture/doc.go`, `internal/architecture/doc_test.go`

**Interfaces:**
- Consumes: `Config` (taak 2).
- Produces:

```go
type Entry struct {
	Value string
	Line  int // 1-based line in the file
}
type PathEntry struct {
	Path, Summary string
	Line          int
}
type FrontMatter struct {
	Area             string
	Summary          string
	SummaryLine      int  // 0 when the key is absent
	SummaryMultiline bool // literal/folded style, or the value takes more than its own line
	Packages, Skills []Entry
	Paths            []PathEntry
}
type Doc struct {
	Path       string   // relative to root, slash-separated
	Lines      []string // the file split on "\n", "\r" trimmed, no trailing empty line
	Front      FrontMatter
	BodyStart  int // index in Lines of the first line after the front matter
	BlockBegin int // 1-based line of the begin marker; 0 when absent
	BlockEnd   int // 1-based line of the end marker; 0 when absent
}
// ParseDoc parses one doc; the error (COULD NOT CHECK) is unparsable YAML, an unknown front
// matter key, or markers that are unbalanced, nested or doubled.
func ParseDoc(rel string, content []byte) (*Doc, error)
// ReadDocs reads <Dir>/README.md (nil when absent) and every other <Dir>/*.md, sorted by Path.
func ReadDocs(root string, cfg Config) (system *Doc, areas []*Doc, err error)
type Heading struct {
	Text string
	Line int
}
// Headings is every "## " line outside the front matter, the block and fenced code.
func (d *Doc) Headings() []Heading
// Bullets is every top-level "- " bullet between two 1-based lines; Text is the bullet with its
// continuation lines joined by a space, Line its first line.
func (d *Doc) Bullets(from, to int) []Heading
// Section is the 1-based line range after the "## " heading that matches one of variants, up
// to the next "## " heading; ok is false when there is none.
func (d *Doc) Section(variants []string) (from, to int, ok bool)
// ProseLines reports each line outside the front matter, the block and fenced code, 1-based.
func (d *Doc) ProseLines(fn func(line int, text string))
```

- [ ] **Step 1: Schrijf de falende tests** in `doc_test.go`:
  - `TestParseDocFrontMatter`: het YAML-voorbeeld uit spec §5.2 → `Area == "dispatcher"`,
    `Packages[1] == Entry{"internal/runs/...", 6}`, `Paths[0].Line == 10`, `SummaryLine == 3`,
    `SummaryMultiline == false`.
  - `TestParseDocSummaryMultiline`: `summary: >` met twee regels, en een plain scalar die op de
    volgende regel doorloopt → beide `SummaryMultiline == true`.
  - `TestParseDocUnknownKey`: `owner: x` in de front matter → fout.
  - `TestParseDocMarkers`: blok op regel 5–9 → `BlockBegin == 5`, `BlockEnd == 9`; geen markers →
    beide 0; twee begin-markers → fout.
  - `TestHeadingsSkipBlockAndFence`: `## X` binnen het blok en binnen een ```-fence telt niet;
    `## What it does` erbuiten wel, met regelnummer.
  - `TestParseDocCRLF`: dezelfde doc met `\r\n` geeft dezelfde `Lines` en regelnummers.
- [ ] **Step 2:** `go test ./internal/architecture/ -run 'TestParseDoc|TestHeadings'` → FAIL.
- [ ] **Step 3: Implementeer.** Front matter: begint `Lines[0] == "---"`, eindigt bij de volgende
  `---`; decodeer met `yaml.v3` in een `yaml.Node` en loop de mapping af voor waarden en regels
  (`node.Line` + 1 voor de openingsregel). Onbekende sleutel (anders dan `area`, `summary`,
  `packages`, `skills`, `paths`; in `paths` anders dan `path`, `summary`) is een fout.
  `SummaryMultiline`: `Style` is `LiteralStyle` of `FoldedStyle`, of de volgende sleutel (of de
  sluitende `---`) staat niet op `SummaryLine + 1`. Markers: vergelijk getrimde regels met
  `agentsmd.Begin("architecture")` en `agentsmd.End("architecture")`.
- [ ] **Step 4:** `go test ./internal/architecture/` → PASS.
- [ ] **Step 5: Commit** `feat(architecture): docs parseren (#726)`.

### Task 4: Generator

**Files:**
- Create: `internal/architecture/generate.go`, `internal/architecture/generate_test.go`

**Interfaces:**
- Consumes: `Repo`, `Load`, `ReadConfig` (taak 2); `Doc`, `ReadDocs` (taak 3).
- Produces:

```go
// Owners maps each package Dir and skill Dir to the areas whose front matter claims it, in
// area order. "x/..." claims x and every package below it.
func Owners(r *Repo, areas []*Doc) map[string][]string
// AreaBlock is the body between the markers of the area doc d.
func AreaBlock(r *Repo, areas []*Doc, d *Doc) string
// SystemBlock is the body between the markers of the system doc.
func SystemBlock(r *Repo, areas []*Doc) string
// SetBlock replaces the block of content by body, or inserts it after the first "# " line
// (else after the front matter, else at the top) with one blank line around it. It keeps CRLF.
func SetBlock(content []byte, body string) ([]byte, error)
// Generate writes every block that differs and returns the paths it changed, sorted.
func Generate(root string, cfg Config) ([]string, error)
```

- Vorm van het area-blok (links relatief aan `cfg.Dir`, `|` in tekst als `\|`; een area-link wijst
  naar `<area>.md` als die doc bestaat, anders naar het richtingsdoc; lege lijst is `none`):

```markdown
| Unit | Description |
|---|---|
| [internal/dispatch](../../internal/dispatch) | Package dispatch starts runs. |
| [pack/core/skills/start-issue](../../pack/core/skills/start-issue) | Use when starting work on an issue. |
| [.github/workflows/loop-roadmap.yml](../../.github/workflows/loop-roadmap.yml) | Runs the roadmap loop on a schedule. |

**Depends on:** [core](core.md), [usage](usage.md)

**Used by:** none
```

  Rijen: eerst packages (patronen uitgevouwen, gesorteerd), dan skills, dan `paths` in volgorde van
  de front matter. Een package zonder `Doc` krijgt een lege beschrijving.
- Vorm van het systeemblok: tabel `| Area | Summary |` met per area uit `Repo.Areas` een rij
  `[<area>](<area>.md) | <summary>`, of `[<area>](<rel naar richtingsdoc>) | no code of its own`
  zonder doc; daarna een `mermaid`-fence met `graph LR`, per area een regel `  <area>` en per
  afhankelijkheid gesorteerd `  <from> --> <to>`.
- Afhankelijkheid: area A hangt af van B (A ≠ B) als een package van A een package van B importeert.
  Een package zonder of met twee eigenaren telt niet mee.

- [ ] **Step 1: Schrijf de falende tests** in `generate_test.go` (fixture: packages `a`, `b`
  (importeert `a`), `c/d`; areas `x`, `y`, `z` als richtingsdocs; docs `x.md` met `packages: [a]`,
  `y.md` met `packages: [b, c/...]`):
  - `TestOwnersSubtree`: `Owners` → `a: [x]`, `b: [y]`, `c/d: [y]`.
  - `TestAreaBlock`: blok van `y.md` is exact de verwachte string met `**Depends on:** [x](x.md)` en
    `**Used by:** none`.
  - `TestSystemBlock`: rij `z` linkt naar het richtingsdoc met `no code of its own`; het diagram
    bevat `  y --> x`.
  - `TestSetBlockInsertAfterH1`: doc zonder markers → blok staat direct na `# Title` en een lege
    regel; de rest is onveranderd.
  - `TestGenerateIdempotent`: `Generate` twee keer → tweede keer `changed` leeg; ook voor een doc met
    CRLF en een doc zonder slot-newline.
  - `TestGenerateDeterministic`: `Generate` op twee kopieën van dezelfde fixture geeft byte-gelijke
    bestanden.
- [ ] **Step 2:** `go test ./internal/architecture/ -run 'TestOwners|TestAreaBlock|TestSystemBlock|TestSetBlock|TestGenerate'` → FAIL.
- [ ] **Step 3: Implementeer** de vijf functies. `Generate` slaat de systeemdoc over als die
  ontbreekt (taak 5 meldt het).
- [ ] **Step 4:** `go test ./internal/architecture/` → PASS.
- [ ] **Step 5: Commit** `feat(architecture): generator voor de blokken (#726)`.

### Task 5: Check, structuurbevindingen

**Files:**
- Create: `internal/architecture/check.go`, `internal/architecture/check_test.go`

**Interfaces:**
- Consumes: taak 2–4.
- Produces:

```go
type Result struct {
	Findings []string // "path:line: message", sorted by path, then line
	Notes    []string // lines for stderr: the (no test yet) counts
}
// Check never writes. The error means COULD NOT CHECK.
func Check(root string, cfg Config) (Result, error)
```

Bevindingen in deze taak, met hun plaats (`<dir>` is `cfg.Dir`):

| Bevinding | Plaats |
|---|---|
| package of skill zonder area | `<dir>/README.md:1` |
| package of skill bij twee of meer areas | elke claimende entry (`doc:Line`) |
| entry in `packages` zonder package, in `skills` zonder skillmap, `paths` die `HasPath` niet kent | de entry |
| skill zonder `SKILL.md` of zonder beide varianten | `<skill dir>/SKILL.md:1` |
| skill zonder `description` | `<Source>:1` |
| `summary` ontbreekt, leeg, `SummaryMultiline`, of meer dan 120 runes | `SummaryLine`, anders 1 |
| package zonder packagecomment | `FirstFile:1` |
| systeemdoc ontbreekt | `<dir>/README.md:1` |
| area-doc zonder richtingsdoc met dezelfde naam | de doc, regel 1 |
| `area:` in de front matter wijkt af van de bestandsnaam | de doc, regel 1 |
| area-doc zonder één entry in `packages`, `skills` of `paths` | de doc, regel 1 |
| geen blok | de doc, regel 1, met `run lighthouse architecture generate` |
| blok wijkt af van `AreaBlock`/`SystemBlock` | `BlockBegin`, met `run lighthouse architecture generate` |
| meer dan 100 (systeem) of 300 (area) regels | de doc, regel 1, met het aantal en de grens |

- [ ] **Step 1: Schrijf de falende tests** in `check_test.go`, op een fixture die na `Generate`
  schoon is (`TestCheckClean`: `Findings` leeg). Elke volgende test wijzigt één ding en verwacht
  precies één bevinding met het genoemde pad en regelnummer:
  `TestCheckUnitWithoutArea`, `TestCheckUnitOwnedTwice` (`internal/runs/...` in `x.md` en
  `internal/runs/sub` in `y.md`: twee bevindingen, één per entry), `TestCheckDeadEntry` (drie
  subtests: package, skill, path), `TestCheckSkillForms`, `TestCheckSummary` (vier subtests: ontbreekt,
  leeg, `>`-blok, 121 runes; 120 runes is schoon), `TestCheckNoPackageComment`,
  `TestCheckSystemDocMissing`, `TestCheckAreaWithoutDirectionDoc`, `TestCheckAreaMismatch`,
  `TestCheckNoUnits`, `TestCheckBlockMissing`, `TestCheckBlockStale` (een package toevoegen na
  `Generate`), `TestCheckTooLong` (301 regels; 300 is schoon).
  Plus `TestCheckAreaWithoutDocIsFine`: een area zonder doc en zonder eenheden geeft geen bevinding.
- [ ] **Step 2:** `go test ./internal/architecture/ -run TestCheck` → FAIL.
- [ ] **Step 3: Implementeer `Check`**: `Load`, `ReadDocs`, `Owners`, dan de regels uit de tabel.
  Sorteer zoals `direction.render`.
- [ ] **Step 4:** `go test ./internal/architecture/` → PASS.
- [ ] **Step 5: Commit** `feat(architecture): check op eenheden, blokken en lengte (#726)`.

### Task 6: Check, prozabevindingen

**Files:**
- Create: `internal/architecture/prose.go`, `internal/architecture/prose_test.go`
- Modify: `internal/architecture/check.go` (roep `checkProse` aan)

**Interfaces:**
- Consumes: `Doc.Headings`, `Doc.Section`, `Doc.Bullets`, `Doc.ProseLines` (taak 3), `Repo.HasPath`,
  `Repo.Tracked` (taak 2), `config.LoadHeadingsFile`, `mdlinks.FindProblems`.
- Produces: `func checkProse(r *Repo, system *Doc, areas []*Doc, add func(path string, line int, msg string)) (notes []string, err error)`;
  `err` alleen als `.lighthouse/headings.toml` niet laadt of een sleutel mist.

Regels:

- **Kopjes** (area-docs): de `## `-kopjes buiten blok en fence zijn precies `arch_what_it_does`,
  `arch_main_flows`, `arch_invariants`, `arch_start_reading`, `arch_rejected`, `arch_pitfalls`, in
  die volgorde, elk in een variant; dezelfde meldingen als `direction.checkHeadings`, in het Engels
  (`heading ## X missing`, `heading ## X where ## Y is expected`, `extra heading ## X`).
- **Invarianten** (sectie `arch_invariants`): elke bullet heeft een testverwijzing of de letterlijke
  tekst `(no test yet)`. Een testverwijzing is een inline-codespan `<pad>` of `<pad>:<Naam>`, met
  `Naam` volgens `[A-Za-z_][A-Za-z0-9_]*` en een basisnaam van `<pad>` die eindigt op `_test.go`,
  `_test.py`, `.test.js`, `.test.mjs`, `.test.ts` of `.test.tsx` (zoals `web/src/App.test.tsx`), of
  begint met `test_` en eindigt op `.py`. Bevindingen:
  `<pad>` niet getrackt; `Naam` ontbreekt als `func <Naam>(` (Go) of `def <Naam>(` (Python);
  `:<Naam>` bij een ander bestandstype (`test names are checked in Go and Python only`). Note per doc
  met minstens één `(no test yet)`: `<doc>: <n> invariant(s) marked (no test yet)`.
- **Repopaden** (alle docs, `ProseLines`, inline-codespans): een span is een repopad als hij matcht
  `^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]*)+$` en zijn eerste segment het eerste segment van een
  getrackt bestand is. Bestaat niet volgens `HasPath` → bevinding. Een span met spatie, `<`, `*`,
  `...` of `:` valt buiten de regex en is geen repopad; testverwijzingen in de invariantensectie
  slaat deze regel over.
- **Links** (alle docs): elke `mdlinks.Problem` met `Kind == "dead"`; regelnummer is de eerste regel
  die `(` + `Target` bevat, anders 1.

- [ ] **Step 1: Schrijf de falende tests** in `prose_test.go`, elk met één bevinding of nul:
  `TestCheckHeadingsOrder` (verwisseld, ontbrekend, extra; `nl`-varianten zijn schoon),
  `TestCheckInvariantNoTest`, `TestCheckInvariantNoTestYetIsNote` (geen bevinding, één note),
  `TestCheckTestRefMissingFile`, `TestCheckTestRefRenamed` (`a/a_test.go:TestGone` terwijl het bestand
  `func TestA(` heeft), `TestCheckTestRefPython`, `TestCheckTestRefTSX` (`` `web/x/App.test.tsx` `` schoon,
  `` `web/x/App.test.tsx:Foo` `` één bevinding `test names are checked in Go and Python only`), `TestCheckRepoPathForms` (`` `a/` `` en `` `a/a.go` ``
  schoon; `` `a/gone.go` `` rood; `` `a/a.go:12` ``, `` `internal/<name>/` ``, `` `x/...` `` en
  `` `go test ./...` `` schoon; een span in een fence schoon), `TestCheckDeadLink`.
- [ ] **Step 2:** `go test ./internal/architecture/ -run 'TestCheckHeadings|TestCheckInvariant|TestCheckTestRef|TestCheckRepoPath|TestCheckDeadLink'` → FAIL.
- [ ] **Step 3: Implementeer `checkProse`** en roep hem aan uit `Check`; `Notes` uit zijn
  teruggave.
- [ ] **Step 4:** `go test ./internal/architecture/` → PASS.
- [ ] **Step 5: Commit** `feat(architecture): check op kopjes, invarianten, paden en links (#726)`.

### Task 7: CLI `lighthouse architecture`

**Files:**
- Create: `internal/cli/architecture.go`, `internal/cli/architecture_test.go`
- Modify: `internal/cli/root.go:127` (`root.AddCommand(newArchitectureCommand())`)

**Interfaces:**
- Consumes: `architecture.ReadConfig`, `Generate`, `Check`, `config.RepoRoot`, `scriptCommand`,
  `exitError` (bestaand in `internal/cli`).
- Produces: `func newArchitectureCommand() *cobra.Command` met `generate` en `check`.

Vaste tekst:

- Uit: `architecture <sub>: off: [paths] architecture is not set in lighthouse.toml` op stderr, exit 0.
- Kan niet: `architecture <sub>: COULD NOT CHECK — <reason>` op stderr, exit 2.
- `generate` print elk gewijzigd pad op stdout, exit 0.
- `check` print bevindingen op stdout en notes op stderr; exit 1 bij minstens één bevinding.

- [ ] **Step 1: Schrijf de falende tests** in `architecture_test.go`, met een repo zoals
  `directionRepo` maar met een `go.mod` en een package, en een runner zoals `runDirectionCheck`:
  `TestArchitectureCheckOff` (exit 0, stdout leeg, stderr precies de uit-regel),
  `TestArchitectureCheckClean` (na `generate`: exit 0),
  `TestArchitectureCheckFinding` (exit 1, stdout begint met `docs/architecture/`),
  `TestArchitectureCheckCouldNot` (kapotte front matter: exit 2, stderr bevat `COULD NOT CHECK`),
  `TestArchitectureGenerateOff` (niets geschreven, exit 0).
- [ ] **Step 2:** `go test ./internal/cli/ -run TestArchitecture` → FAIL.
- [ ] **Step 3: Implementeer** naar het voorbeeld van `internal/cli/direction.go`; `Long` noemt de
  exitcodes zoals daar.
- [ ] **Step 4:** `go test ./internal/cli/ -run TestArchitecture` → PASS; `go vet ./...` schoon.
- [ ] **Step 5: Commit** `feat(cli): lighthouse architecture generate en check (#726)`.

### Task 8: Eerste vulling

**Files:**
- Modify: `lighthouse.toml` (`[paths] architecture = "docs/architecture"`;
  `"docs/architecture/**"` in `code_language_paths`)
- Modify: één testbestand in `internal/canary/`: een `// Package …`-comment (`internal/repopins`
  heeft er al een, in `repo_test.go`)
- Create: `docs/architecture/README.md`, `docs/architecture/<area>.md` per area die eenheden bezit

**Interfaces:**
- Consumes: de CLI (taak 7).

- [ ] **Step 1:** Zet de sleutels in `lighthouse.toml`. `go run ./cmd/lighthouse architecture check`
  → exit 1 met o.a. "system doc missing" en een bevinding per package zonder area: het rode
  vertrekpunt.
- [ ] **Step 2:** Packagecomment voor `internal/canary` (Engels, één zin die zegt wat de tests
  bewaken; lees de testbestanden).
- [ ] **Step 3:** Deel de 126 packages en 22 skills in over de areas, met de omschrijvingen in
  `docs/developer/labels.md` (§ `2-area:`) en de richtingsdocs als leidraad; gebruik `/...` waar een
  subboom bij één area hoort. `product` en `meta` krijgen alleen een doc als ze iets bezitten (bijv.
  `docs/site/` of `.github/workflows/` als `paths`-entry).
- [ ] **Step 4:** Schrijf per area-doc front matter, `# <Area>`-titel en de zes kopjes uit §5.4 met
  echte proza uit de code en het richtingsdoc; invarianten met een bestaande test, anders
  `(no test yet)`; *Rejected approaches* en *Known pitfalls* mogen `None recorded yet.` zijn.
  Schrijf `README.md` met `# Architecture` en één alinea over hoe lighthouse als geheel draait
  (binary, hooks, packs, `serve`, `tick`).
- [ ] **Step 5:** `go run ./cmd/lighthouse architecture generate`, daarna
  `go run ./cmd/lighthouse architecture check` → exit 0. Stel een lengtegrens alleen bij met de
  reden in de PR (spec §5.4).
- [ ] **Step 6:** Schrijf de docs met Edit/Write, zodat de hook `code-language-check`
  (`internal/codelang`) ze na stap 1 als Engels toetst; geen melding van die hook.
  `[test_gate] command` en `lighthouse imports check` groen.
- [ ] **Step 7: Commit** in twee commits: `docs(canary): packagecomment (#726)`
  en `docs(architecture): eerste vulling van systeem- en area-docs (#726)`.

### Task 9: CI, domein, ingang en changelog

**Files:**
- Modify: `ci/domains/domains.go:40`, `ci/domains/domains_test.go:82-84`
- Modify: `.github/workflows/ci.yml` (na de stap `installed pack/core matches pack/`)
- Modify: `AGENTS.md` (sectie `## Rules`, buiten het managed block)
- Create: `changelog.d/architecture-docs.md`

- [ ] **Step 1: Schrijf de falende test:** in de tabel van `domains_test.go` de rij
  `{[]string{"docs/architecture/core.md"}, set("go")}`.
- [ ] **Step 2:** `go test ./ci/domains/` → FAIL.
- [ ] **Step 3:** `goDocPrefixes = []string{"docs/developer/areas/", "docs/architecture/"}` → PASS.
- [ ] **Step 4:** CI-stap:

```yaml
      # The architecture docs must match the code (docs/architecture/, #726).
      - name: architecture docs match the code
        run: go run ./cmd/lighthouse architecture check
```

- [ ] **Step 5:** `AGENTS.md`, onder `## Rules`, één bullet met deze tekst, waarin `<link>` een
  Markdown-link met tekst en doel `docs/architecture/README.md` is:
  `**Architecture.** Start at <link> and zoom into the area doc from there.`
- [ ] **Step 6:** Changelogfragment met `type: added`, één zin: `lighthouse architecture generate`
  en `check`, en de docs in `docs/architecture/`.
- [ ] **Step 7:** `go test ./ci/domains/ ./internal/architecture/ ./internal/cli/` groen;
  dogfood-init geeft `No changes.`.
- [ ] **Step 8: Commit** in drie commits: `ci(domains): docs/architecture in het go-domein (#726)`,
  `ci: architecture check in de job go (#726)`, `docs(agents): ingang via docs/architecture (#726)`
  (changelogfragment in de laatste).
