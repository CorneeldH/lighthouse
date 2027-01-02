package architecture

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var genCfg = Config{Dir: "docs/architecture", AreasDir: "docs/areas", Repo: "o/r"}

func genFiles() map[string]string {
	return withFactory(map[string]string{
		"go.mod":                      fixtureGoMod,
		"a/a.go":                      "// Package a does A.\npackage a\n",
		"b/b.go":                      "// Package b does B | more.\npackage b\n\nimport _ \"example.com/fx/a\"\n",
		"c/d/d.go":                    "package d\n",
		"docs/areas/x.md":             "x\n",
		"docs/areas/y.md":             "y\n",
		"docs/areas/z.md":             "z\n",
		"docs/architecture/x.md":      "---\narea: x\nsummary: X does things.\npackages: [a]\n---\n# X\n",
		"docs/architecture/y.md":      "---\narea: y\nsummary: Y does things.\npackages: [b, c/...]\npaths:\n  - path: .github/workflows/w.yml\n    summary: Runs w.\n---\n# Y\n",
		"docs/architecture/README.md": "# System\n",
	})
}

func genDocs(t *testing.T, files map[string]string) (*Repo, *Doc, []*Doc) {
	t.Helper()
	root := fixtureRepo(t, files)
	r, err := Load(root, genCfg)
	if err != nil {
		t.Fatal(err)
	}
	sys, areas, _, err := ReadDocs(root, genCfg)
	if err != nil {
		t.Fatal(err)
	}
	return r, sys, areas
}

func TestOwnersSubtree(t *testing.T) {
	r, _, areas := genDocs(t, genFiles())
	got := Owners(r, areas)
	want := map[string][]string{"a": {"x"}, "b": {"y"}, "c/d": {"y"}, "cmd/lighthouse": {"zbin"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestAreaBlock(t *testing.T) {
	r, _, areas := genDocs(t, genFiles())
	got := AreaBlock(r, areas, areas[1])
	want := "| Unit | Description |\n|---|---|\n" +
		"| [b](../../b) | Package b does B \\| more. |\n" +
		"| [c/d](../../c/d) |  |\n" +
		"| [.github/workflows/w.yml](../../.github/workflows/w.yml) | Runs w. |\n" +
		"\n**Depends on:** [x](x.md)\n\n**Used by:** none\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSystemBlock(t *testing.T) {
	r, _, areas := genDocs(t, genFiles())
	got := SystemBlock(r, areas)
	for _, w := range []string{
		"| [x](x.md) | X does things. |",
		"| [z](../areas/z.md) | no code of its own |",
		"```mermaid\ngraph LR\n  x\n  y\n  z\n  zbin\n  y --> x\n  zbin --> x\n```\n",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in:\n%s", w, got)
		}
	}
}

func TestSetBlockInsertAfterH1(t *testing.T) {
	got, err := SetBlock([]byte("---\na: b\n---\n# Title\nRest\n"), "body\n")
	if err != nil {
		t.Fatal(err)
	}
	want := "---\na: b\n---\n# Title\n\n<!-- lighthouse:begin architecture -->\nbody\n<!-- lighthouse:end architecture -->\n\nRest\n"
	if string(got) != want {
		t.Fatalf("got %q", got)
	}
}

func TestSetBlockFrontMatterOnly(t *testing.T) {
	got, err := SetBlock([]byte("---\na: b\n---\n"), "body\n")
	if err != nil {
		t.Fatal(err)
	}
	want := "---\na: b\n---\n\n<!-- lighthouse:begin architecture -->\nbody\n<!-- lighthouse:end architecture -->\n"
	if string(got) != want {
		t.Fatalf("got %q", got)
	}
}

func TestSetBlockTop(t *testing.T) {
	got, err := SetBlock([]byte("text\n"), "body\n")
	if err != nil {
		t.Fatal(err)
	}
	want := "<!-- lighthouse:begin architecture -->\nbody\n<!-- lighthouse:end architecture -->\n\ntext\n"
	if string(got) != want {
		t.Fatalf("got %q", got)
	}
}

func TestGenerateIdempotent(t *testing.T) {
	files := genFiles()
	files["docs/architecture/x.md"] = strings.ReplaceAll("---\narea: x\nsummary: X does things.\npackages: [a]\n---\n# X\nrest", "\n", "\r\n")
	files["docs/architecture/y.md"] = files["docs/architecture/y.md"] + "no final newline"
	root := fixtureRepo(t, files)
	changed, err := Generate(root, genCfg)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"docs/architecture/README.md", fxFactoryDoc, "docs/architecture/x.md", "docs/architecture/y.md", "docs/architecture/zbin.md"}
	if !reflect.DeepEqual(changed, want) {
		t.Fatalf("first: %v", changed)
	}
	x, _ := os.ReadFile(filepath.Join(root, "docs/architecture/x.md"))
	if strings.Contains(strings.ReplaceAll(string(x), "\r\n", ""), "\n") {
		t.Errorf("CRLF not kept: %q", x)
	}
	changed, err = Generate(root, genCfg)
	if err != nil || len(changed) != 0 {
		t.Fatalf("second: %v, %v", changed, err)
	}
}

func TestGenerateDeterministic(t *testing.T) {
	var out [2]map[string][]byte
	for i := range out {
		root := fixtureRepo(t, genFiles())
		if _, err := Generate(root, genCfg); err != nil {
			t.Fatal(err)
		}
		out[i] = map[string][]byte{}
		for _, n := range []string{"README.md", "x.md", "y.md"} {
			b, _ := os.ReadFile(filepath.Join(root, "docs/architecture", n))
			out[i][n] = b
		}
	}
	if !reflect.DeepEqual(out[0], out[1]) {
		t.Fatal("differs")
	}
}

func TestGenerateRejectsConfigOutsideRepo(t *testing.T) {
	root := fixtureRepo(t, genFiles())
	for _, cfg := range []Config{
		{Dir: "../notes", AreasDir: "docs/areas"},
		{Dir: "docs/architecture", AreasDir: "/etc"},
	} {
		if _, err := Generate(root, cfg); err == nil {
			t.Errorf("%+v: want an error", cfg)
		}
	}
}

func TestGenerateRefusesSymlinkedDoc(t *testing.T) {
	root := fixtureRepo(t, genFiles())
	outside := filepath.Join(t.TempDir(), "x.md")
	if err := os.WriteFile(outside, []byte("# X\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "docs/architecture/x.md")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("no symlinks:", err)
	}
	if _, err := Generate(root, genCfg); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("want a symlink error, got %v", err)
	}
	if b, _ := os.ReadFile(outside); string(b) != "# X\n" {
		t.Errorf("target written: %q", b)
	}
}

const (
	noGoAreaDoc = "docs/architecture/x.md"
	noGoReadme  = "docs/architecture/README.md"
)

var noGoCfg = Config{Dir: "docs/architecture", Repo: "o/r"}

func genNoGoFiles() map[string]string {
	return map[string]string{
		noGoAreaDoc:      "---\narea: x\nsummary: X does things.\npaths:\n  - path: scripts/run.sh\n    summary: Runs it.\n---\n# X\n",
		noGoReadme:       "# System\n",
		"scripts/run.sh": "echo hi\n",
	}
}

// Classification: file-write. Fails when Generate writes a dependency graph or a Depends on line
// for a repo without Go packages, writes a bogus areas path, or asks for a factory.md.
func TestGenerateNoPackagesOmitsGraph(t *testing.T) {
	root := fixtureRepo(t, genNoGoFiles())
	if _, err := Generate(root, noGoCfg); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	area, _ := os.ReadFile(filepath.Join(root, noGoAreaDoc))
	readme, _ := os.ReadFile(filepath.Join(root, noGoReadme))
	if !strings.Contains(string(area), "| Unit | Description |") || !strings.Contains(string(area), "scripts/run.sh") {
		t.Errorf("area doc lacks the table: %q", area)
	}
	for _, bad := range []string{"Depends on", "Used by"} {
		if strings.Contains(string(area), bad) || strings.Contains(string(readme), bad) {
			t.Errorf("%q must be absent", bad)
		}
	}
	if !strings.Contains(string(readme), "| Area | Summary |") || strings.Contains(string(readme), "```mermaid") {
		t.Errorf("README wrong: %q", readme)
	}
	if strings.Contains(string(readme), "](/") {
		t.Errorf("README has a bogus absolute link: %q", readme)
	}
}

// Classification: file-write. Fails when a second Generate on a repo without Go still changes a file.
func TestGenerateIdempotentNoGo(t *testing.T) {
	root := fixtureRepo(t, genNoGoFiles())
	if _, err := Generate(root, noGoCfg); err != nil {
		t.Fatal(err)
	}
	changed, err := Generate(root, noGoCfg)
	if err != nil || len(changed) != 0 {
		t.Fatalf("second: %v, %v", changed, err)
	}
}

// Classification: pure. Fails when an area link falls back to a path under an empty AreasDir.
func TestAreaLinkWithoutAreasDir(t *testing.T) {
	r := &Repo{Config: noGoCfg}
	if got := areaLink(r, nil, "ghost"); strings.Contains(got, "(/") || strings.Contains(got, "../") {
		t.Errorf("bogus link %q", got)
	}
}
