package architecture

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	fxArchDir = "docs/architecture"
	fxReadme  = fxArchDir + "/README.md"
)

func loadFixture(t *testing.T, files map[string]string) *Repo {
	t.Helper()
	root := fixtureRepo(t, files)
	r, err := Load(root, Config{Dir: fxArchDir, AreasDir: "docs/areas"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func pkgByDir(t *testing.T, r *Repo, dir string) Package {
	t.Helper()
	for _, p := range r.Packages {
		if p.Dir == dir {
			return p
		}
	}
	t.Fatalf("package %q not in %v", dir, r.Packages)
	return Package{}
}

func TestReadConfigOff(t *testing.T) {
	root := fixtureRepo(t, map[string]string{"lighthouse.toml": "[project]\nlanguage = \"en\"\n"})
	cfg, err := ReadConfig(root)
	if err != nil || !reflect.DeepEqual(cfg, Config{}) {
		t.Fatalf("got %+v, %v", cfg, err)
	}
	cfg, err = ReadConfig(t.TempDir())
	if err != nil || !reflect.DeepEqual(cfg, Config{}) {
		t.Fatalf("missing file: got %+v, %v", cfg, err)
	}
}

func TestReadConfigSet(t *testing.T) {
	root := fixtureRepo(t, map[string]string{"lighthouse.toml": "[paths]\narchitecture = \"docs/architecture\"\nareas = \"docs/areas\"\n"})
	cfg, err := ReadConfig(root)
	if err != nil || !reflect.DeepEqual(cfg, Config{Dir: fxArchDir, AreasDir: "docs/areas"}) {
		t.Fatalf("got %+v, %v", cfg, err)
	}
}

func TestReadConfigUnparsable(t *testing.T) {
	root := fixtureRepo(t, map[string]string{"lighthouse.toml": "[paths\n"})
	if _, err := ReadConfig(root); err == nil {
		t.Fatal("want an error")
	}
}

func TestLoadPackages(t *testing.T) {
	r := loadFixture(t, map[string]string{
		"go.mod":          fixtureGoMod,
		"a/a.go":          "// Package a does A.\npackage a\n",
		"b/b.go":          "package b\n\nimport (\n\t_ \"fmt\"\n\t_ \"example.com/fx/a\"\n)\n",
		"b/b_test.go":     "package b\n\nimport _ \"example.com/fx/c\"\n",
		"c/c.go":          "package c\n",
		"docs/areas/x.md": "# x\n",
	})
	var dirs []string
	for _, p := range r.Packages {
		dirs = append(dirs, p.Dir)
	}
	if !reflect.DeepEqual(dirs, []string{"a", "b", "c"}) {
		t.Fatalf("dirs = %v", dirs)
	}
	if got := pkgByDir(t, r, "b").Imports; !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("imports = %v", got)
	}
	if got := pkgByDir(t, r, "a"); got.Doc != "Package a does A." || got.FirstFile != "a/a.go" {
		t.Fatalf("a = %+v", got)
	}
	if !reflect.DeepEqual(r.Areas, []string{"x"}) {
		t.Fatalf("areas = %v", r.Areas)
	}
	if !r.HasPath("a/a.go") {
		t.Fatal("tracked missing a/a.go")
	}
}

func TestLoadPackagesE2ETag(t *testing.T) {
	r := loadFixture(t, map[string]string{
		"go.mod":          fixtureGoMod,
		"t/t_test.go":     "//go:build e2e\n\n// Package t is the e2e suite.\npackage t\n",
		"docs/areas/x.md": "# x\n",
	})
	if got := pkgByDir(t, r, "t").Doc; got != "Package t is the e2e suite." {
		t.Fatalf("doc = %q", got)
	}
}

func TestListPackagesTestOnlyDoc(t *testing.T) {
	r := loadFixture(t, map[string]string{
		"go.mod":          fixtureGoMod,
		"x/x_test.go":     "// Package x tests X.\npackage x\n",
		"y/y_test.go":     "package y\n",
		"docs/areas/x.md": "# x\n",
	})
	if got := pkgByDir(t, r, "x").Doc; got != "Package x tests X." {
		t.Fatalf("x doc = %q", got)
	}
	y := pkgByDir(t, r, "y")
	if y.Doc != "" || y.FirstFile != "y/y_test.go" {
		t.Fatalf("y = %+v", y)
	}
}

func TestLoadSkills(t *testing.T) {
	r := loadFixture(t, map[string]string{
		"go.mod":                               fixtureGoMod,
		"pack/core/skills/one/SKILL.md":        "---\nname: one\ndescription: 'Does one. More.'\n---\nbody\n",
		"pack/core/skills/two/claude/SKILL.md": "---\nname: two\ndescription: >\n  Does two\n  across lines. More.\n---\n",
		"pack/core/skills/two/agents/SKILL.md": "---\nname: two\ndescription: other\n---\n",
		"pack/core/skills/three/notes.md":      "notes\n",
		"docs/areas/x.md":                      "# x\n",
	})
	by := map[string]Skill{}
	for _, s := range r.Skills {
		by[s.Dir] = s
	}
	if len(r.Skills) != 3 {
		t.Fatalf("skills = %+v", r.Skills)
	}
	if one := by["pack/core/skills/one"]; one.Doc != "Does one." || one.Source != "pack/core/skills/one/SKILL.md" {
		t.Fatalf("one = %+v", one)
	}
	two := by["pack/core/skills/two"]
	if !strings.HasSuffix(two.Source, "claude/SKILL.md") || two.Doc != "Does two across lines." {
		t.Fatalf("two = %+v", two)
	}
	if three := by["pack/core/skills/three"]; three.Source != "" || three.Doc != "" {
		t.Fatalf("three = %+v", three)
	}
}

func TestLoadGoListFails(t *testing.T) {
	root := fixtureRepo(t, map[string]string{
		"go.mod":          fixtureGoMod,
		"a/a.go":          "packag a\n",
		"docs/areas/x.md": "# x\n",
	})
	if _, err := Load(root, Config{Dir: fxArchDir, AreasDir: "docs/areas"}); err == nil {
		t.Fatal("want an error from go list")
	}
}

// Classification: file-read. Fails when a missing paths.areas is an error again, or the fallback
// lists README.md or factory.md as an area, or misses an area doc.
func TestLoadAreasFallbackToDocs(t *testing.T) {
	root := fixtureRepo(t, map[string]string{
		fxReadme:                       "# r\n",
		"docs/architecture/factory.md": "# f\n",
		"docs/architecture/alpha.md":   "# a\n",
		"docs/architecture/beta.md":    "# b\n",
	})
	r, err := Load(root, Config{Dir: fxArchDir})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Areas, []string{"alpha", "beta"}) {
		t.Fatalf("areas = %v", r.Areas)
	}
}

// Classification: file-read. Fails when a repo without go.mod runs go list, so needs go on PATH.
func TestLoadWithoutGoModHasNoPackages(t *testing.T) {
	root := fixtureRepo(t, map[string]string{fxReadme: "# r\n"})
	pathWithOnlyGit(t)
	r, err := Load(root, Config{Dir: fxArchDir})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Packages) != 0 {
		t.Fatalf("packages = %v", r.Packages)
	}
}

// Classification: file-read. Fails when a go.mod on disk that git does not track counts as a module.
func TestLoadUntrackedGoModIsNoModule(t *testing.T) {
	root := fixtureRepo(t, map[string]string{fxReadme: "# r\n"})
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(fixtureGoMod), 0o644); err != nil {
		t.Fatal(err)
	}
	pathWithOnlyGit(t)
	r, err := Load(root, Config{Dir: fxArchDir})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Packages) != 0 {
		t.Fatalf("packages = %v", r.Packages)
	}
}

// Classification: file-read. Fails when a missing architecture dir without paths.areas becomes an error.
func TestLoadAreasFallbackMissingDirIsEmpty(t *testing.T) {
	root := fixtureRepo(t, map[string]string{"README.md": "# r\n"})
	r, err := Load(root, Config{Dir: fxArchDir})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Areas) != 0 {
		t.Fatalf("areas = %v", r.Areas)
	}
}

// Classification: file-read. Fails when a go.mod in a subdirectory counts as the module of the repo root.
func TestLoadGoModOnlyInSubdirHasNoPackages(t *testing.T) {
	root := fixtureRepo(t, map[string]string{
		fxReadme:     "# r\n",
		"sub/go.mod": fixtureGoMod,
		"sub/a/a.go": "package a\n",
	})
	pathWithOnlyGit(t)
	r, err := Load(root, Config{Dir: fxArchDir})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Packages) != 0 {
		t.Fatalf("packages = %v", r.Packages)
	}
}

// Classification: pure-function. Fails when IsLighthouse stops keying on the cmd/lighthouse package.
func TestIsLighthouse(t *testing.T) {
	if (&Repo{Packages: []Package{{Dir: "a"}}}).IsLighthouse() {
		t.Fatal("repo without cmd/lighthouse")
	}
	if !(&Repo{Packages: []Package{{Dir: "a"}, {Dir: "cmd/lighthouse"}}}).IsLighthouse() {
		t.Fatal("repo with cmd/lighthouse")
	}
}

func TestHasPath(t *testing.T) {
	r := &Repo{Tracked: []string{"docs/x.md"}}
	for p, want := range map[string]bool{"docs": true, "docs/": true, "docs/x.md": true, "doc": false, "docs/x": false} {
		if got := r.HasPath(p); got != want {
			t.Errorf("HasPath(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestReadConfigRejectsPathsOutsideRepo(t *testing.T) {
	for _, p := range []string{"../notes", "/etc", "a/../..", "..", ".", ""} {
		for _, key := range []string{"architecture", "areas"} {
			if p == "" {
				continue
			}
			toml := "[paths]\narchitecture = \"docs/architecture\"\nareas = \"docs/areas\"\n"
			toml = strings.Replace(toml, key+" = ", key+" = \""+p+"\"\n#", 1)
			root := fixtureRepo(t, map[string]string{"lighthouse.toml": toml})
			if _, err := ReadConfig(root); err == nil {
				t.Errorf("%s = %q: want an error", key, p)
			}
		}
	}
}

func TestReadConfigReadsForgeRepo(t *testing.T) {
	const tomlFile = "lighthouse.toml"
	root := fixtureRepo(t, map[string]string{tomlFile: "[forge]\nrepo = \"o/r\"\n"})
	cfg, err := ReadConfig(root)
	if err != nil || cfg.Repo != "o/r" {
		t.Fatalf("got %+v, %v", cfg, err)
	}
}

// Classification: logic. Fails when ReadConfig stops reading [paths] retired.
func TestReadConfigRetired(t *testing.T) {
	root := t.TempDir()
	toml := "[paths]\narchitecture = \"docs/architecture\"\nretired = [\"docs/specs/\", \"old\"]\n"
	if err := os.WriteFile(filepath.Join(root, "lighthouse.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := ReadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cfg.Retired, ","); got != "docs/specs/,old" {
		t.Errorf("Retired = %q", got)
	}
}

// Classification: logic. Fails when an absolute or escaping [paths] retired entry is accepted.
func TestRetiredRejectsAbsoluteAndEscapingPaths(t *testing.T) {
	for _, bad := range []string{"/etc", "../x"} {
		root := t.TempDir()
		toml := "[paths]\nretired = [\"" + bad + "\"]\n"
		if err := os.WriteFile(filepath.Join(root, "lighthouse.toml"), []byte(toml), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadConfig(root); err == nil || !strings.Contains(err.Error(), "[paths] retired") {
			t.Errorf("%s: err = %v", bad, err)
		}
	}
}

func TestReadAreasSkipsParts(t *testing.T) {
	root := fixtureRepo(t, map[string]string{
		"go.mod":                       fixtureGoMod,
		"docs/architecture/README.md":  "# System\n",
		"docs/architecture/x.md":       "---\narea: x\n---\n# X\n",
		"docs/architecture/x-extra.md": "---\narea: x\n---\n# Extra\n",
	})
	r, err := Load(root, Config{Dir: fxArchDir})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Areas, []string{"x"}) {
		t.Errorf("Areas = %v", r.Areas)
	}
}
