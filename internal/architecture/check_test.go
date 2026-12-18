package architecture

import (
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
	return map[string]string{
		"go.mod":                      fixtureGoMod,
		"a/a.go":                      "// Package a does A.\npackage a\n",
		"web/index.html":              "<html></html>\n",
		"pack/core/skills/s/SKILL.md": "---\nname: s\ndescription: Does S. More.\n---\nBody\n",
		"docs/areas/x.md":             "x\n",
		"docs/areas/y.md":             "y\n",
		"docs/architecture/README.md": "# System\n",
		"docs/architecture/x.md": "---\narea: x\nsummary: X does things.\npackages:\n  - a\nskills:\n  - pack/core/skills/s\npaths:\n" +
			"  - path: web/index.html\n    summary: The page.\n---\n# X\n" + sixHeadings(),
	}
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
	res, err := Check(root, genCfg)
	if err != nil {
		t.Fatal(err)
	}
	return res.Findings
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
	wantFindings(t, checkFindings(t, root), [2]string{"docs/architecture/README.md:1", "b"})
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

func TestCheckAreaMismatch(t *testing.T) {
	files := checkFiles()
	files["docs/architecture/x.md"] = strings.Replace(files["docs/architecture/x.md"], "area: x", "area: y", 1)
	root := cleanRoot(t, files)
	wantFindings(t, checkFindings(t, root), [2]string{"docs/architecture/x.md:1", "area"})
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
	wantFindings(t, got, [2]string{"docs/architecture/x.md:" + strconv.Itoa(n), "lighthouse architecture generate"})
}

func TestCheckTooLong(t *testing.T) {
	for name, tc := range map[string]struct {
		extra int
		clean bool
	}{"300": {0, true}, "301": {1, false}} {
		t.Run(name, func(t *testing.T) {
			root := cleanRoot(t, checkFiles())
			content := readRel(t, root, "docs/architecture/x.md")
			pad := 300 - strings.Count(content, "\n") + tc.extra
			edit(t, root, "docs/architecture/x.md", content+strings.Repeat("filler\n", pad))
			got := checkFindings(t, root)
			if tc.clean {
				if len(got) != 0 {
					t.Fatalf("want none, got %v", got)
				}
				return
			}
			wantFindings(t, got, [2]string{"docs/architecture/x.md:1", "301"})
			if !strings.Contains(got[0], "300") {
				t.Errorf("limit missing: %q", got[0])
			}
		})
	}
}

func TestCheckTooLongCore(t *testing.T) {
	const doc = "docs/architecture/core.md"
	for name, tc := range map[string]struct {
		extra int
		clean bool
	}{"400": {0, true}, "401": {1, false}} {
		t.Run(name, func(t *testing.T) {
			files := checkFiles()
			for _, dir := range []string{"docs/areas/", "docs/architecture/"} {
				files[dir+"core.md"] = files[dir+"x.md"]
				delete(files, dir+"x.md")
			}
			files[doc] = strings.Replace(files[doc], "area: x\n", "area: core\n", 1)
			root := cleanRoot(t, files)
			content := readRel(t, root, doc)
			pad := 400 - strings.Count(content, "\n") + tc.extra
			edit(t, root, doc, content+strings.Repeat("filler\n", pad))
			got := checkFindings(t, root)
			if tc.clean {
				if len(got) != 0 {
					t.Fatalf("want none, got %v", got)
				}
				return
			}
			wantFindings(t, got, [2]string{"docs/architecture/core.md:1", "401"})
			if !strings.Contains(got[0], "400") {
				t.Errorf("limit missing: %q", got[0])
			}
		})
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
		[2]string{"docs/architecture/README.md:1", "z"})
}

func TestCheckFileUnderRetiredPlanningDir(t *testing.T) {
	root := cleanRoot(t, checkFiles())
	edit(t, root, "docs/developer/planning/plans/2020-01-01-x.md", "old plan\n")
	edit(t, root, "docs/developer/planning/specs/2020-01-01-x.md", "old spec\n")
	wantFindings(t, checkFindings(t, root),
		[2]string{"docs/developer/planning/plans/2020-01-01-x.md:1", "docs/developer/planning/"},
		[2]string{"docs/developer/planning/specs/2020-01-01-x.md:1", "docs/developer/planning/"})
}

func TestCheckPlanningDirLookalikeIsFine(t *testing.T) {
	root := cleanRoot(t, checkFiles())
	edit(t, root, "docs/developer/planning-notes.md", "not under the directory\n")
	if got := checkFindings(t, root); len(got) != 0 {
		t.Fatalf("want none, got:\n%s", strings.Join(got, "\n"))
	}
}
