package architecture

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// checkFiles is a fixture that is clean after Generate: area x owns package a, the skill s and
// the path web/index.html; area y has a direction doc and no architecture doc.
func checkFiles() map[string]string {
	return withFactory(map[string]string{
		"go.mod":                      fixtureGoMod,
		"a/a.go":                      "// Package a does A.\npackage a\n",
		"web/index.html":              "<html></html>\n",
		"pack/core/skills/s/SKILL.md": "---\nname: s\ndescription: Does S. More.\n---\nBody\n",
		"docs/areas/x.md":             "x\n",
		"docs/areas/y.md":             "y\n",
		"docs/architecture/README.md": "# System\n",
		"docs/architecture/x.md": "---\narea: x\nsummary: X does things.\npackages:\n  - a\nskills:\n  - pack/core/skills/s\npaths:\n" +
			"  - path: web/index.html\n    summary: The page.\n---\n# X\n" + sixHeadings(),
	})
}

func cleanRoot(t *testing.T, files map[string]string) string {
	t.Helper()
	root := fixtureRepo(t, files)
	generateAll(t, root)
	return root
}

func generateAll(t *testing.T, root string) {
	t.Helper()
	if _, err := Generate(root, genCfg); err != nil {
		t.Fatal(err)
	}
}

// edit writes a file and stages it.
func edit(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", root, "add", "-A").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, out)
	}
}

func readRel(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func checkFindings(t *testing.T, root string) []string {
	t.Helper()
	return checkFindingsWith(t, root, genCfg)
}

func checkFindingsWith(t *testing.T, root string, cfg Config) []string {
	t.Helper()
	res, err := Check(root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return res.Findings
}

// retiredPlanningCfg is genCfg with the lighthouse repo's own retired directory.
func retiredPlanningCfg() Config {
	cfg := genCfg
	cfg.Retired = []string{"docs/developer/planning/"}
	return cfg
}

// wantFindings expects exactly the findings at the given "path:line" places, each containing
// the matching message part.
func wantFindings(t *testing.T, got []string, want ...[2]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d findings, want %d:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for i, w := range want {
		if !strings.HasPrefix(got[i], w[0]+": ") || !strings.Contains(got[i], w[1]) {
			t.Errorf("finding %d: got %q, want place %q with %q", i, got[i], w[0], w[1])
		}
	}
}

func TestCheckClean(t *testing.T) {
	root := cleanRoot(t, checkFiles())
	if got := checkFindings(t, root); len(got) != 0 {
		t.Fatalf("want none, got:\n%s", strings.Join(got, "\n"))
	}
}

func TestCheckAreaWithoutDocIsFine(t *testing.T) {
	// y has a direction doc, no architecture doc and no units: clean (TestCheckClean has it too).
	files := checkFiles()
	files["docs/areas/z.md"] = "z\n"
	root := cleanRoot(t, files)
	if got := checkFindings(t, root); len(got) != 0 {
		t.Fatalf("want none, got:\n%s", strings.Join(got, "\n"))
	}
}

func TestCheckUnitWithoutArea(t *testing.T) {
	root := cleanRoot(t, checkFiles())
	edit(t, root, "b/b.go", "// Package b does B.\npackage b\n")
	wantFindings(t, checkFindings(t, root), [2]string{"docs/architecture/README.md:1", "b"},
		[2]string{fxFactoryDoc + ":3", staleMsg})
}

func TestCheckSkillWithoutArea(t *testing.T) {
	root := cleanRoot(t, checkFiles())
	edit(t, root, "pack/core/skills/t/SKILL.md", "---\ndescription: T.\n---\n")
	wantFindings(t, checkFindings(t, root), [2]string{"docs/architecture/README.md:1", "pack/core/skills/t"})
}

func TestCheckUnitOwnedTwice(t *testing.T) {
	files := checkFiles()
	files["internal/runs/r.go"] = "// Package runs does R.\npackage runs\n"
	files["internal/runs/sub/s.go"] = "// Package sub does S.\npackage sub\n"
	files["docs/architecture/x.md"] = "---\narea: x\nsummary: X.\npackages:\n  - a\n  - internal/runs/...\nskills:\n  - pack/core/skills/s\n---\n# X\n" + sixHeadings()
	files["docs/architecture/y.md"] = "---\narea: y\nsummary: Y.\npackages:\n  - internal/runs/sub\n---\n# Y\n" + sixHeadings()
	root := cleanRoot(t, files)
	got := checkFindings(t, root)
	wantFindings(t, got,
		[2]string{"docs/architecture/x.md:6", "internal/runs/sub"},
		[2]string{"docs/architecture/y.md:5", "internal/runs/sub"})
}

func TestCheckDeadEntry(t *testing.T) {
	const head = "---\narea: x\nsummary: X.\n"
	for name, tc := range map[string]struct{ front, place, word string }{
		"package": {"packages:\n  - a\n  - nope\nskills:\n  - pack/core/skills/s\n", "docs/architecture/x.md:6", "nope"},
		"skill":   {"packages:\n  - a\nskills:\n  - pack/core/skills/s\n  - pack/core/skills/nope\n", "docs/architecture/x.md:8", "nope"},
		"path":    {"packages:\n  - a\nskills:\n  - pack/core/skills/s\npaths:\n  - path: web/nope.html\n    summary: Gone.\n", "docs/architecture/x.md:9", "web/nope.html"},
	} {
		t.Run(name, func(t *testing.T) {
			files := checkFiles()
			files["docs/architecture/x.md"] = head + tc.front + "---\n# X\n" + sixHeadings()
			root := cleanRoot(t, files)
			wantFindings(t, checkFindings(t, root), [2]string{tc.place, tc.word})
		})
	}
}

func TestCheckSkillForms(t *testing.T) {
	t.Run("no SKILL.md", func(t *testing.T) {
		files := checkFiles()
		files["pack/core/skills/s/notes.md"] = "n\n"
		delete(files, "pack/core/skills/s/SKILL.md")
		root := cleanRoot(t, files)
		wantFindings(t, checkFindings(t, root), [2]string{"pack/core/skills/s/SKILL.md:1", "SKILL.md"})
	})
	t.Run("one variant only", func(t *testing.T) {
		files := checkFiles()
		delete(files, "pack/core/skills/s/SKILL.md")
		files["pack/core/skills/s/claude/SKILL.md"] = "---\ndescription: S.\n---\n"
		root := cleanRoot(t, files)
		wantFindings(t, checkFindings(t, root), [2]string{"pack/core/skills/s/SKILL.md:1", "variants"})
	})
	t.Run("no description", func(t *testing.T) {
		files := checkFiles()
		files["pack/core/skills/s/SKILL.md"] = "---\nname: s\n---\nBody\n"
		root := cleanRoot(t, files)
		wantFindings(t, checkFindings(t, root), [2]string{"pack/core/skills/s/SKILL.md:1", "description"})
	})
}

func TestCheckSummary(t *testing.T) {
	doc := func(summary string) string {
		return "---\narea: x\n" + summary + "packages:\n  - a\nskills:\n  - pack/core/skills/s\n---\n# X\n" + sixHeadings()
	}
	for name, tc := range map[string]struct {
		front string
		line  int
		clean bool
	}{
		"missing":   {doc(""), 1, false},
		"empty":     {doc("summary: \"\"\n"), 3, false},
		"block":     {doc("summary: >\n  Long\n  text.\n"), 3, false},
		"121 runes": {doc("summary: " + strings.Repeat("é", 121) + "\n"), 3, false},
		"120 runes": {doc("summary: " + strings.Repeat("é", 120) + "\n"), 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			files := checkFiles()
			files["docs/architecture/x.md"] = tc.front
			root := cleanRoot(t, files)
			got := checkFindings(t, root)
			if tc.clean {
				if len(got) != 0 {
					t.Fatalf("want none, got %v", got)
				}
				return
			}
			wantFindings(t, got, [2]string{"docs/architecture/x.md:" + strconv.Itoa(tc.line), "summary"})
		})
	}
}

func TestCheckNoPackageComment(t *testing.T) {
	files := checkFiles()
	files["a/a.go"] = "package a\n"
	root := cleanRoot(t, files)
	wantFindings(t, checkFindings(t, root), [2]string{"a/a.go:1", "package comment"})
}

func TestCheckSystemDocMissing(t *testing.T) {
	files := checkFiles()
	delete(files, "docs/architecture/README.md")
	root := cleanRoot(t, files)
	wantFindings(t, checkFindings(t, root), [2]string{"docs/architecture/README.md:1", "system doc"})
}

func TestCheckAreaWithoutDirectionDoc(t *testing.T) {
	files := checkFiles()
	files["docs/architecture/w.md"] = "---\narea: w\nsummary: W.\npaths:\n  - path: web/index.html\n    summary: P.\n---\n# W\n" + sixHeadings()
	root := cleanRoot(t, files)
	wantFindings(t, checkFindings(t, root), [2]string{"docs/architecture/w.md:1", "direction doc"})
}

// A doc whose front matter area differs from its file name is a part doc of that other area.
func TestCheckAreaMismatchIsPart(t *testing.T) {
	files := checkFiles()
	files["docs/architecture/x.md"] = strings.Replace(files["docs/architecture/x.md"], "area: x", "area: y", 1)
	root := cleanRoot(t, files)
	wantFindings(t, checkFindings(t, root),
		[2]string{"docs/architecture/README.md:1", "package a has no area"},
		[2]string{"docs/architecture/README.md:1", "skill pack/core/skills/s has no area"},
		[2]string{mainPath + ":1", "part doc names area y, which has no doc"})
}

func TestCheckNoUnits(t *testing.T) {
	files := checkFiles()
	files["docs/architecture/y.md"] = "---\narea: y\nsummary: Y.\n---\n# Y\n" + sixHeadings()
	root := cleanRoot(t, files)
	wantFindings(t, checkFindings(t, root), [2]string{"docs/architecture/y.md:1", "unit"})
}

func TestCheckBlockMissing(t *testing.T) {
	root := cleanRoot(t, checkFiles())
	edit(t, root, "docs/architecture/x.md", checkFiles()["docs/architecture/x.md"])
	wantFindings(t, checkFindings(t, root), [2]string{"docs/architecture/x.md:1", "lighthouse architecture generate"})
}

func TestCheckBlockStale(t *testing.T) {
	root := cleanRoot(t, checkFiles())
	edit(t, root, "b/b.go", "// Package b does B.\npackage b\n")
	edit(t, root, "docs/architecture/x.md", strings.Replace(readRel(t, root, "docs/architecture/x.md"), "  - a\n", "  - a\n  - b\n", 1))
	got := checkFindings(t, root)
	line := strings.Index(readRel(t, root, "docs/architecture/x.md"), Begin())
	if line < 0 {
		t.Fatal("no begin marker")
	}
	n := 1 + strings.Count(readRel(t, root, "docs/architecture/x.md")[:line], "\n")
	wantFindings(t, got,
		[2]string{fxFactoryDoc + ":3", staleMsg},
		[2]string{"docs/architecture/x.md:" + strconv.Itoa(n), "lighthouse architecture generate"})
}

// wordPadding is n words of filler in paragraphs of at most 100 words, each followed by a blank line.
func wordPadding(n int) string {
	var b strings.Builder
	for n > 0 {
		k := min(n, 100)
		b.WriteString(strings.TrimSpace(strings.Repeat("filler ", k)) + "\n\n")
		n -= k
	}
	return b.String()
}

// padToWords appends filler to the doc so that it counts exactly want words.
func padToWords(t *testing.T, root, rel string, want int) {
	t.Helper()
	content := readRel(t, root, rel)
	d, err := ParseDoc(rel, []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	edit(t, root, rel, content+"\n"+wordPadding(want-d.Words()))
}

func TestCheckTooLong(t *testing.T) {
	for name, tc := range map[string]struct {
		words int
		clean bool
	}{"5000": {5000, true}, "5001": {5001, false}} {
		t.Run(name, func(t *testing.T) {
			root := cleanRoot(t, checkFiles())
			padToWords(t, root, "docs/architecture/x.md", tc.words)
			got := checkFindings(t, root)
			if tc.clean {
				if len(got) != 0 {
					t.Fatalf("want none, got %v", got)
				}
				return
			}
			wantFindings(t, got, [2]string{"docs/architecture/x.md:1", "5001 words"})
			wantLimitAdvice(t, got[0], "5000")
		})
	}
}

func TestCheckTooLongCore(t *testing.T) {
	const doc = "docs/architecture/core.md"
	for name, tc := range map[string]struct {
		words int
		clean bool
	}{"7500": {7500, true}, "7501": {7501, false}} {
		t.Run(name, func(t *testing.T) {
			files := checkFiles()
			for _, dir := range []string{"docs/areas/", "docs/architecture/"} {
				files[dir+"core.md"] = files[dir+"x.md"]
				delete(files, dir+"x.md")
			}
			files[doc] = strings.Replace(files[doc], "area: x\n", "area: core\n", 1)
			root := cleanRoot(t, files)
			padToWords(t, root, doc, tc.words)
			got := checkFindings(t, root)
			if tc.clean {
				if len(got) != 0 {
					t.Fatalf("want none, got %v", got)
				}
				return
			}
			wantFindings(t, got, [2]string{"docs/architecture/core.md:1", "7501 words"})
			wantLimitAdvice(t, got[0], "7500")
		})
	}
}

// Classification: behavioural. Fails when the limit counts lines again.
func TestCheckLinesDoNotCount(t *testing.T) {
	root := cleanRoot(t, checkFiles())
	content := readRel(t, root, "docs/architecture/x.md")
	edit(t, root, "docs/architecture/x.md", content+"\n"+strings.Repeat("filler\n\n", 2000))
	if got := checkFindings(t, root); len(got) != 0 {
		t.Fatalf("want none, got %v", got)
	}
}

// Classification: behavioural. Fails when a table, block, fence or front matter counts as a word.
func TestWordsSkipsTablesBlocksAndCode(t *testing.T) {
	src := "---\narea: x\nsummary: front matter words do not count.\n---\n# X\n\none two three\n\n" +
		"| a | b |\n|---|---|\n| c | d |\n\n```\ncode words here\n```\n\n" +
		Begin() + "\nblock words do not count\n" + End() + "\n\nfour five\n"
	d, err := ParseDoc("docs/architecture/x.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	// "# X" is two words, then five prose words.
	if got := d.Words(); got != 7 {
		t.Errorf("Words() = %d, want 7", got)
	}
}

// Classification: behavioural. Fails when a part doc is not held to the area limit.
func TestCheckTooLongPart(t *testing.T) {
	root := partRoot(t, "---\narea: x\n---\n# Extra\n", true)
	padToWords(t, root, partPath, 5001)
	got := checkFindings(t, root)
	wantFindings(t, got, [2]string{partPath + ":1", "5001 words"})
}

// Classification: behavioural. Fails when another repo gets a finding instead of a warning note.
func TestCheckTooLongOtherRepoWarns(t *testing.T) {
	files := checkFiles()
	delete(files, fixtureMainFile)
	delete(files, fxFactoryDoc)
	delete(files, "docs/areas/zbin.md")
	delete(files, "docs/architecture/zbin.md")
	root := cleanRoot(t, files)
	padToWords(t, root, "docs/architecture/x.md", 5001)
	res, err := Check(root, genCfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 0 {
		t.Fatalf("want no findings, got %v", res.Findings)
	}
	if len(res.Notes) != 1 || !strings.HasPrefix(res.Notes[0], "warning: docs/architecture/x.md:1: doc has 5001 words") {
		t.Errorf("notes = %v", res.Notes)
	}
}

func TestCheckSorted(t *testing.T) {
	files := checkFiles()
	files["a/a.go"] = "package a\n"
	root := cleanRoot(t, files)
	edit(t, root, "z/z.go", "// Package z.\npackage z\n")
	got := checkFindings(t, root)
	// a/a.go (no package comment) sorts before docs/architecture/README.md (z has no area).
	wantFindings(t, got,
		[2]string{"a/a.go:1", "no package comment"},
		[2]string{"docs/architecture/README.md:1", "z"},
		[2]string{fxFactoryDoc + ":3", staleMsg})
}

func TestCheckFileUnderRetiredPlanningDir(t *testing.T) {
	root := cleanRoot(t, checkFiles())
	edit(t, root, "docs/developer/planning/plans/2020-01-01-x.md", "old plan\n")
	edit(t, root, "docs/developer/planning/specs/2020-01-01-x.md", "old spec\n")
	wantFindings(t, checkFindingsWith(t, root, retiredPlanningCfg()),
		[2]string{"docs/developer/planning/plans/2020-01-01-x.md:1", "docs/developer/planning/"},
		[2]string{"docs/developer/planning/specs/2020-01-01-x.md:1", "docs/developer/planning/"})
}

func TestCheckPlanningDirLookalikeIsFine(t *testing.T) {
	root := cleanRoot(t, checkFiles())
	edit(t, root, "docs/developer/planning-notes.md", "not under the directory\n")
	if got := checkFindingsWith(t, root, retiredPlanningCfg()); len(got) != 0 {
		t.Fatalf("want none, got:\n%s", strings.Join(got, "\n"))
	}
}

const (
	fxBFile     = "b/b.go"
	fxBSource   = "// Package b does B.\npackage b\n"
	fxWorkBody  = "a: 1\n"
	staleMsg    = "generated block is out of date"
	factoryHead = "---\n"
	factoryTail = "---\n# Factory\n"
	wayItem     = "on_the_way:\n  - path: b\n    issue: 7\n    summary: B is coming.\n"
	repoItem    = "repo_only:\n  - path: b\n    reason: Kept.\n"
)

// factoryOnly is the findings about factory.md that are not about its generated block.
func factoryOnly(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	for _, f := range checkFindings(t, root) {
		if strings.HasPrefix(f, fxFactoryDoc+":") && !strings.Contains(f, staleMsg) && !strings.Contains(f, "no generated block") {
			out = append(out, f)
		}
	}
	return out
}

// frontRoot is a fixture whose factory.md has the given hand-list front matter, not generated.
func frontRoot(t *testing.T, front string) string {
	t.Helper()
	files := checkFiles()
	files[fxBFile] = fxBSource
	files[fxFactoryDoc] = factoryHead + front + factoryTail
	return fixtureRepo(t, files)
}

func hasFinding(fs []string, part string) bool {
	for _, f := range fs {
		if strings.Contains(f, part) {
			return true
		}
	}
	return false
}

// Classification: logic. Fails when a change that moves the factory block stops being reported.
func TestCheckFactoryBlockOutOfDate(t *testing.T) {
	base := checkFiles()
	base["m/n/p1/p.go"] = "package p1\n"
	base["m/n/p2/p.go"] = "package p2\n"
	for name, edits := range map[string]map[string]string{
		"new package":             {fxBFile: "// Package b.\npackage b\n"},
		"package under prefix":    {"m/n/p3/p.go": "package p3\n"},
		"pack workflow":           {fxPackWork: fxWorkBody},
		"workflow without prefix": {fxCIWork: fxWorkBody},
		"dogfood workflow":        {fxDogWork: fxWorkBody},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{}
			for p, c := range base {
				files[p] = c
			}
			root := cleanRoot(t, files)
			if hasFinding(checkFindings(t, root), fxFactoryDoc+":") {
				t.Fatalf("factory.md is not clean before the edit: %v", checkFindings(t, root))
			}
			for p, c := range edits {
				edit(t, root, p, c)
			}
			if !hasFinding(checkFindings(t, root), fxFactoryDoc+":3: "+staleMsg) {
				t.Errorf("no stale finding on factory.md: %v", checkFindings(t, root))
			}
		})
	}
}

func TestCheckFactoryPathMissing(t *testing.T) {
	root := frontRoot(t, "on_the_way:\n  - path: nope\n    issue: 7\n    summary: S.\n")
	wantFindings(t, factoryOnly(t, root), [2]string{fxFactoryDoc + ":3", "path nope does not exist"})
}

func TestCheckFactoryRequiredFields(t *testing.T) {
	for name, front := range map[string]string{
		"way no path":    "on_the_way:\n  - issue: 7\n    summary: S.\n",
		"way no issue":   "on_the_way:\n  - path: b\n    summary: S.\n",
		"way no summary": "on_the_way:\n  - path: b\n    issue: 7\n",
		"repo no path":   "repo_only:\n  - reason: R.\n",
		"repo no reason": "repo_only:\n  - path: b\n",
		"way issue abc":  "on_the_way:\n  - path: b\n    issue: abc\n    summary: S.\n",
		"way issue 0":    "on_the_way:\n  - path: b\n    issue: 0\n    summary: S.\n",
		"way issue -3":   "on_the_way:\n  - path: b\n    issue: -3\n    summary: S.\n",
		"repo issue abc": "repo_only:\n  - path: b\n    reason: R.\n    issue: abc\n",
	} {
		t.Run(name, func(t *testing.T) {
			if got := factoryOnly(t, frontRoot(t, front)); len(got) == 0 {
				t.Error("want a finding")
			}
		})
	}
	t.Run("repo without issue is fine", func(t *testing.T) {
		wantFindings(t, factoryOnly(t, frontRoot(t, repoItem)))
	})
}

func TestCheckFactoryOverlap(t *testing.T) {
	way := "on_the_way:\n  - path: b\n    issue: 7\n    summary: S.\n"
	for name, front := range map[string]string{
		"equal":        way + "  - path: b\n    issue: 8\n    summary: S.\n",
		"across lists": way + "repo_only:\n  - path: b\n    reason: R.\n",
		"slash":        way + "  - path: b/\n    issue: 8\n    summary: S.\n",
		"below":        way + "  - path: b/b.go\n    issue: 8\n    summary: S.\n",
	} {
		t.Run(name, func(t *testing.T) {
			if got := factoryOnly(t, frontRoot(t, front)); !hasFinding(got, "overlaps") {
				t.Errorf("want an overlap finding, got %v", got)
			}
		})
	}
}

func TestCheckFactoryMissingDoc(t *testing.T) {
	files := checkFiles()
	delete(files, fxFactoryDoc)
	root := fixtureRepo(t, files)
	if got := checkFindings(t, root); !hasFinding(got, fxFactoryDoc+":1: factory doc is missing") {
		t.Errorf("no missing-doc finding: %v", got)
	}
	changed, err := Generate(root, genCfg)
	if !errors.Is(err, ErrFactoryMissing) {
		t.Fatalf("want ErrFactoryMissing, got %v", err)
	}
	if _, serr := os.Stat(filepath.Join(root, fxFactoryDoc)); !os.IsNotExist(serr) {
		t.Errorf("generate created factory.md: %v", serr)
	}
	if !contains(changed, "docs/architecture/x.md") || !strings.Contains(readRel(t, root, "docs/architecture/x.md"), Begin()) {
		t.Errorf("the other blocks were not written: %v", changed)
	}
}

// Classification: logic. Fails when factory.md is demanded or read again in a repo without cmd/lighthouse.
func TestCheckFactoryNoBinary(t *testing.T) {
	// Deliberate reversal (#1163): without the binary there is no factory doc to check, so a
	// factory.md that is on disk is left alone instead of failing the run.
	files := checkFiles()
	delete(files, fixtureMainFile)
	delete(files, "docs/architecture/zbin.md")
	delete(files, "docs/areas/zbin.md")
	root := cleanRoot(t, files)
	before := readRel(t, root, fxFactoryDoc)
	if got := checkFindings(t, root); len(got) != 0 {
		t.Errorf("Check: want none, got:\n%s", strings.Join(got, "\n"))
	}
	if _, err := Generate(root, genCfg); err != nil {
		t.Errorf("Generate: %v", err)
	}
	if after := readRel(t, root, fxFactoryDoc); after != before {
		t.Errorf("Generate changed factory.md:\n%s", after)
	}
}

// noGoFiles is a repo without go.mod, factory doc and direction docs: one area doc over src/.
func noGoFiles() map[string]string {
	return map[string]string{
		"src/index.html":              "<html></html>\n",
		"docs/architecture/README.md": "# System\n",
		"docs/architecture/web.md": "---\narea: web\nsummary: Web does things.\npaths:\n  - path: src/\n    summary: The sources.\n---\n# Web\n" +
			sixHeadings(),
	}
}

var noAreasCfg = Config{Dir: "docs/architecture", Repo: "o/r"}

// Classification: logic. Fails when check demands factory.md, a direction doc or a Go package in a repo without Go.
func TestCheckNoGoNoFactoryNoAreas(t *testing.T) {
	root := fixtureRepo(t, noGoFiles())
	if _, err := Generate(root, noAreasCfg); err != nil {
		t.Fatal(err)
	}
	res, err := Check(root, noAreasCfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 0 {
		t.Fatalf("want none, got:\n%s", strings.Join(res.Findings, "\n"))
	}
}

// Classification: logic. Fails when the missing factory doc stops being a finding in the lighthouse repo.
func TestCheckMissingFactoryStaysFindingInLighthouse(t *testing.T) {
	files := checkFiles()
	delete(files, fxFactoryDoc)
	root := fixtureRepo(t, files)
	if got := checkFindings(t, root); !hasFinding(got, "factory doc is missing") {
		t.Errorf("no missing-doc finding: %v", got)
	}
}

// Classification: logic. Fails when the retired directory is reported without [paths] retired, or not reported with it.
func TestCheckRetiredDirFollowsConfig(t *testing.T) {
	const retired = "docs/developer/planning/x.md"
	root := cleanRoot(t, checkFiles())
	edit(t, root, retired, "old\n")
	if got := checkFindings(t, root); hasFinding(got, retired) {
		t.Errorf("without [paths] retired: want no finding, got %v", got)
	}
	if got := checkFindingsWith(t, root, retiredPlanningCfg()); !hasFinding(got, retired+":1") {
		t.Errorf("with [paths] retired: want a finding, got %v", got)
	}
}

// retiredRepo is a repo without go.mod and cmd/lighthouse, generated clean, with one tracked file under docs/specs/.
func retiredRepo(t *testing.T, withFile bool) (string, Config) {
	t.Helper()
	cfg := Config{Dir: "docs/architecture", Repo: "o/r", Retired: []string{"docs/specs/"}}
	root := fixtureRepo(t, noGoFiles())
	if _, err := Generate(root, cfg); err != nil {
		t.Fatal(err)
	}
	if withFile {
		edit(t, root, "docs/specs/a.md", "old\n")
	}
	return root, cfg
}

// Classification: logic. Fails when a repo without Go stops reporting a tracked file under a retired directory.
func TestRetiredDirReportsTrackedFileWithoutGoMod(t *testing.T) {
	root, cfg := retiredRepo(t, true)
	got := checkFindingsWith(t, root, cfg)
	wantFindings(t, got, [2]string{"docs/specs/a.md:1", "file under docs/specs/: the directory is retired (see [paths] retired in lighthouse.toml)"})
}

// Classification: logic. Fails when a clean repo with a retired directory gets a finding.
func TestRetiredDirCleanWithoutTrackedFile(t *testing.T) {
	root, cfg := retiredRepo(t, false)
	if got := checkFindingsWith(t, root, cfg); len(got) != 0 {
		t.Fatalf("want none, got %v", got)
	}
}

// Classification: logic. Fails when a retired entry matches a sibling directory with the same prefix.
func TestRetiredDirMatchesOnDirectoryBoundary(t *testing.T) {
	root, cfg := retiredRepo(t, false)
	cfg.Retired = []string{"docs/old"}
	edit(t, root, "docs/older/x.md", "x\n")
	if got := checkFindingsWith(t, root, cfg); len(got) != 0 {
		t.Fatalf("docs/older: want none, got %v", got)
	}
	edit(t, root, "docs/old/x.md", "x\n")
	wantFindings(t, checkFindingsWith(t, root, cfg), [2]string{"docs/old/x.md:1", "docs/old/"})
}

// Classification: logic. Fails when a backslash in a retired entry is read as a path separator on Unix.
func TestRetiredDirKeepsBackslashLiteral(t *testing.T) {
	if filepath.Separator == '\\' {
		t.Skip("a backslash is a separator here")
	}
	root, cfg := retiredRepo(t, false)
	cfg.Retired = []string{`docs\old`}
	edit(t, root, "docs/old/x.md", "x\n")
	if got := checkFindingsWith(t, root, cfg); len(got) != 0 {
		t.Fatalf("want none, got %v", got)
	}
}

// Classification: logic. Fails when a configured AreasDir stops requiring a direction doc per area.
func TestCheckAreaWithAreasDirStillNeedsDirectionDoc(t *testing.T) {
	files := noGoFiles()
	files["docs/areas/other.md"] = "other\n"
	root := fixtureRepo(t, files)
	if got := checkFindings0(t, root, Config{Dir: "docs/architecture", AreasDir: "docs/areas", Repo: "o/r"}); !hasFinding(got, "has no direction doc docs/areas/web.md") {
		t.Errorf("want the direction-doc finding, got %v", got)
	}
}

// checkFindings0 is the findings of Check with the given config.
func checkFindings0(t *testing.T, root string, cfg Config) []string {
	t.Helper()
	res, err := Check(root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return res.Findings
}

func TestCheckFactoryUnknownKey(t *testing.T) {
	root := frontRoot(t, "bogus: 1\n")
	if _, err := Check(root, genCfg); err == nil {
		t.Error("want an error for an unknown key")
	}
}

// Classification: logic. Fails when generate rewrites line endings or the hand list of factory.md.
func TestGenerateKeepsCRLFOfFactory(t *testing.T) {
	files := checkFiles()
	files[fxBFile] = fxBSource
	doc := strings.ReplaceAll(factoryHead+repoItem+factoryTail, "\n", "\r\n")
	files[fxFactoryDoc] = doc
	root := fixtureRepo(t, files)
	if _, err := Generate(root, genCfg); err != nil {
		t.Fatal(err)
	}
	got := readRel(t, root, fxFactoryDoc)
	if strings.Contains(strings.ReplaceAll(got, "\r\n", ""), "\n") {
		t.Errorf("CRLF not kept: %q", got)
	}
	if !strings.HasPrefix(got, strings.ReplaceAll(factoryHead+repoItem, "\n", "\r\n")) || !strings.Contains(got, Begin()) {
		t.Errorf("hand list changed or block missing: %q", got)
	}
	if got := factoryOnly(t, root); len(got) != 0 {
		t.Errorf("want none, got %v", got)
	}
}

// Classification: logic. Fails when lighthouse.toml of this repo stops listing docs/developer/planning/ in [paths] retired.
func TestLighthouseRepoRefusesRetiredPlanning(t *testing.T) {
	cfg, err := ReadConfig("../..")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range cfg.Retired {
		if d == "docs/developer/planning/" {
			found = true
		}
	}
	if !found {
		t.Fatalf("lighthouse.toml [paths] retired = %v, want docs/developer/planning/", cfg.Retired)
	}
	var got []string
	checkRetiredDir(&Repo{Config: cfg, Tracked: []string{"docs/developer/planning/x.md"}}, func(p string, line int, format string, args ...any) {
		got = append(got, p+":"+strconv.Itoa(line))
	})
	if len(got) != 1 || got[0] != "docs/developer/planning/x.md:1" {
		t.Errorf("findings = %v, want [docs/developer/planning/x.md:1]", got)
	}
}

// wantLimitAdvice checks that a length finding names the limit and says what to do.
func wantLimitAdvice(t *testing.T, finding, limit string) {
	t.Helper()
	want := "the limit is " + limit + ": shorten the doc or split it by topic (see docs/levende-docs.md)"
	if !strings.Contains(finding, want) {
		t.Errorf("advice missing: %q", finding)
	}
}

const (
	partPath = "docs/architecture/x-extra.md"
	mainPath = "docs/architecture/x.md"
)

// partFiles is checkFiles plus the part doc x-extra.md.
func partFiles() map[string]string {
	files := checkFiles()
	files[partPath] = "---\narea: x\n---\n# Extra\n"
	return files
}

// partRoot is a clean checkFiles repo in which x.md links to the part doc x-extra.md.
func partRoot(t *testing.T, part string, link bool) string {
	t.Helper()
	files := checkFiles()
	files[partPath] = part
	if link {
		files[mainPath] = strings.Replace(files[mainPath], "# X\n", "# X\n\nMore in [extra](x-extra.md).\n", 1)
	}
	return cleanRoot(t, files)
}

func wantFinding(t *testing.T, got []string, sub string) {
	t.Helper()
	for _, f := range got {
		if strings.Contains(f, sub) {
			return
		}
	}
	t.Errorf("no finding with %q in %q", sub, got)
}

func TestCheckPartOK(t *testing.T) {
	root := partRoot(t, "---\narea: x\n---\n# Extra\n\nText.\n", true)
	if got := checkFindings(t, root); len(got) != 0 {
		t.Errorf("findings = %q", got)
	}
}

func TestCheckPartNotLinked(t *testing.T) {
	root := partRoot(t, "---\narea: x\n---\n# Extra\n", false)
	got := checkFindings(t, root)
	wantFinding(t, got, partPath+":1: ")
	wantFinding(t, got, "not linked from x.md")
}

func TestCheckPartUnknownArea(t *testing.T) {
	root := partRoot(t, "---\narea: nope\n---\n# Extra\n", true)
	wantFinding(t, checkFindings(t, root), "names area nope, which has no doc")
}

func TestCheckPartHasUnits(t *testing.T) {
	root := partRoot(t, "---\narea: x\npackages:\n  - a\n---\n# Extra\n", true)
	wantFinding(t, checkFindings(t, root), "a part doc carries no units")
}

func TestCheckPartInvariantMissingTest(t *testing.T) {
	inv := "\n## Invariants\n\n- It holds. `a/a_test.go:TestNope`\n- Unproven. (no test yet)\n"
	root := partRoot(t, "---\narea: x\n---\n# Extra\n"+inv, true)
	wantFinding(t, checkFindings(t, root), "test file a/a_test.go is not tracked")
	res, err := Check(root, genCfg)
	if err != nil {
		t.Fatal(err)
	}
	wantFinding(t, res.Notes, "x-extra.md: 1 invariant(s) marked (no test yet)")
}

func TestCheckAreaMissingFrontArea(t *testing.T) {
	files := checkFiles()
	files[mainPath] = strings.Replace(files[mainPath], "area: x\n", "", 1)
	root := cleanRoot(t, files)
	wantFinding(t, checkFindings(t, root), "front matter area is missing")
}
