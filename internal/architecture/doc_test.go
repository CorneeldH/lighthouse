package architecture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const specDoc = `---
area: dispatcher
summary: Starts, resumes, merges and returns runs unattended, within the usage brake.
packages:
  - internal/dispatch
  - internal/runs/...
skills:
  - pack/core/skills/start-issue
paths:
  - path: .github/workflows/loop-roadmap.yml
    summary: Runs the roadmap loop on a schedule.
---
# Dispatcher
`

func TestParseDocFrontMatter(t *testing.T) {
	d, err := ParseDoc("docs/architecture/dispatcher.md", []byte(specDoc))
	if err != nil {
		t.Fatal(err)
	}
	f := d.Front
	if f.Area != "dispatcher" {
		t.Errorf("Area = %q", f.Area)
	}
	if f.Packages[1] != (Entry{"internal/runs/...", 6}) {
		t.Errorf("Packages[1] = %+v", f.Packages[1])
	}
	if f.Skills[0] != (Entry{"pack/core/skills/start-issue", 8}) {
		t.Errorf("Skills[0] = %+v", f.Skills[0])
	}
	if p := f.Paths[0]; p.Line != 10 || p.Path != ".github/workflows/loop-roadmap.yml" || p.Summary != "Runs the roadmap loop on a schedule." {
		t.Errorf("Paths[0] = %+v", p)
	}
	if f.SummaryLine != 3 || f.SummaryMultiline {
		t.Errorf("SummaryLine = %d, multiline = %v", f.SummaryLine, f.SummaryMultiline)
	}
	if d.BodyStart != 12 || d.Lines[d.BodyStart] != "# Dispatcher" {
		t.Errorf("BodyStart = %d", d.BodyStart)
	}
}

func TestParseDocSummaryMultiline(t *testing.T) {
	for name, src := range map[string]string{
		"folded": "---\narea: x\nsummary: >\n  one\n  two\n---\n",
		"plain":  "---\narea: x\nsummary: one\n  two\npackages: []\n---\n",
		"last":   "---\narea: x\nsummary: one\n  two\n---\n",
		"escape": "---\narea: x\nsummary: \"first\\nsecond\"\n---\n",
		"cr":     "---\narea: x\nsummary: \"first\\rsecond\"\n---\n",
	} {
		d, err := ParseDoc("x.md", []byte(src))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !d.Front.SummaryMultiline {
			t.Errorf("%s: SummaryMultiline = false", name)
		}
	}
}

func TestParseDocNoFrontMatter(t *testing.T) {
	d, err := ParseDoc("x.md", []byte("# T\n"))
	if err != nil || d.Front.SummaryLine != 0 || d.BodyStart != 0 {
		t.Fatalf("%+v %v", d, err)
	}
}

func TestParseDocUnknownKey(t *testing.T) {
	if _, err := ParseDoc("x.md", []byte("---\narea: x\nowner: x\n---\n")); err == nil {
		t.Error("want error for unknown key")
	}
	if _, err := ParseDoc("x.md", []byte("---\npaths:\n  - path: a\n    owner: b\n---\n")); err == nil {
		t.Error("want error for unknown paths key")
	}
	if _, err := ParseDoc("x.md", []byte("---\narea: [\n---\n")); err == nil {
		t.Error("want error for bad yaml")
	}
}

func TestParseDocMarkers(t *testing.T) {
	d, err := ParseDoc("x.md", []byte("# T\n\ntext\n\n<!-- lighthouse:begin architecture -->\na\nb\nc\n<!-- lighthouse:end architecture -->\n"))
	if err != nil || d.BlockBegin != 5 || d.BlockEnd != 9 {
		t.Fatalf("%+v %v", d, err)
	}
	d, err = ParseDoc("x.md", []byte("# T\n"))
	if err != nil || d.BlockBegin != 0 || d.BlockEnd != 0 {
		t.Fatalf("%+v %v", d, err)
	}
	b, e := "<!-- lighthouse:begin architecture -->", "<!-- lighthouse:end architecture -->"
	for name, src := range map[string]string{
		"doubled":    b + "\n" + b + "\n" + e + "\n",
		"unclosed":   b + "\n",
		"no begin":   e + "\n",
		"reversed":   e + "\n" + b + "\n",
		"two ends":   b + "\n" + e + "\n" + e + "\n",
		"two blocks": b + "\n" + e + "\n" + b + "\n" + e + "\n",
	} {
		if _, err := ParseDoc("x.md", []byte(src)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

const bodyDoc = "# T\n\n## Inside before\n<!-- lighthouse:begin architecture -->\n## X\n<!-- lighthouse:end architecture -->\n```\n## Fenced\n```\n## What it does\n\n- one\n  more\n- two\n\ntext\n## Next\n"

func TestHeadingsSkipBlockAndFence(t *testing.T) {
	d, err := ParseDoc("x.md", []byte(bodyDoc))
	if err != nil {
		t.Fatal(err)
	}
	got := d.Headings()
	want := []Heading{{"Inside before", 3}, {"What it does", 10}, {"Next", 17}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %+v", i, got[i])
		}
	}
}

func TestSectionBulletsProse(t *testing.T) {
	d, _ := ParseDoc("x.md", []byte(bodyDoc))
	from, to, ok := d.Section([]string{"Wat het doet", "What it does"})
	if !ok || from != 11 || to != 16 {
		t.Fatalf("%d %d %v", from, to, ok)
	}
	if _, _, ok := d.Section([]string{"Nope"}); ok {
		t.Error("want !ok")
	}
	b := d.Bullets(from, to)
	if len(b) != 2 || b[0] != (Heading{"one more", 12}) || b[1] != (Heading{"two", 14}) {
		t.Errorf("%+v", b)
	}
	var lines []int
	d.ProseLines(func(l int, _ string) { lines = append(lines, l) })
	for _, l := range lines {
		// 4-6 are the block, 7-9 the fence
		if l >= 4 && l <= 9 {
			t.Errorf("prose line %d should be skipped", l)
		}
	}
}

func TestParseDocCRLF(t *testing.T) {
	a, err := ParseDoc("x.md", []byte(specDoc+bodyDoc))
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseDoc("x.md", []byte(strings.ReplaceAll(specDoc+bodyDoc, "\n", "\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(a.Lines, "\n") != strings.Join(b.Lines, "\n") || a.Front.SummaryLine != b.Front.SummaryLine || a.BlockBegin != b.BlockBegin {
		t.Error("CRLF differs")
	}
}

func TestReadDocs(t *testing.T) {
	root := t.TempDir()
	write := func(p, s string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := Config{Dir: "docs/architecture"}
	sys, areas, _, err := ReadDocs(root, cfg)
	if err != nil || sys != nil || len(areas) != 0 {
		t.Fatalf("empty: %v %v %v", sys, areas, err)
	}
	write("docs/architecture/README.md", "# S\n")
	write("docs/architecture/b.md", "# B\n")
	write("docs/architecture/a.md", "# A\n")
	write("docs/architecture/notes.txt", "x")
	sys, areas, _, err = ReadDocs(root, cfg)
	if err != nil || sys == nil || sys.Path != "docs/architecture/README.md" || len(areas) != 2 || areas[0].Path != "docs/architecture/a.md" || areas[1].Path != "docs/architecture/b.md" {
		t.Fatalf("%+v %v %v", sys, areas, err)
	}
}

func TestProseFenceCharAndLength(t *testing.T) {
	for name, src := range map[string]string{
		"long fence holds short":  "# T\n````\n```\n## Hidden\n```\n````\n## Seen\n",
		"tilde fence holds ticks": "# T\n~~~\n```\n## Hidden\n```\n~~~\n## Seen\n",
		"closing has no info":     "# T\n```\n```go\n## Hidden\n```\n## Seen\n",
		"longer closing is valid": "# T\n```\n## Hidden\n`````\n## Seen\n",
	} {
		d, err := ParseDoc("x.md", []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		hs := d.Headings()
		if len(hs) != 1 || hs[0].Text != "Seen" {
			t.Errorf("%s: %+v", name, hs)
		}
	}
}

func TestPathEntryAffectsDefaultsTrue(t *testing.T) {
	d, err := ParseDoc("x.md", []byte("---\npaths:\n  - path: a/\n    summary: s\n---\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !d.Front.Paths[0].Affects {
		t.Error("Affects = false, want true when the key is absent")
	}
}

func TestPathEntryAffectsFalseParses(t *testing.T) {
	d, err := ParseDoc("x.md", []byte("---\npaths:\n  - path: a/\n    summary: s\n    affects: false\n  - path: b/\n    affects: true\n---\n"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Front.Paths[0].Affects {
		t.Error("Paths[0].Affects = true, want false")
	}
	if !d.Front.Paths[1].Affects {
		t.Error("Paths[1].Affects = false, want true")
	}
	if _, err := ParseDoc("x.md", []byte("---\npaths:\n  - path: a/\n    affects: maybe\n---\n")); err == nil {
		t.Error("want error for a non-boolean affects")
	}
}

func TestUnknownKeyStillRejected(t *testing.T) {
	if _, err := ParseDoc("x.md", []byte("---\npaths:\n  - path: a/\n    affects: false\n    owner: b\n---\n")); err == nil {
		t.Error("want error for unknown paths key next to affects")
	}
}

const (
	archDir     = "docs/architecture"
	factoryPath = archDir + "/factory.md"
	areaPath    = archDir + "/x.md"
	readmePath  = archDir + "/README.md"
)

const factoryDoc = `---
on_the_way:
  - path: internal/new/
    issue: 891
    summary: A thing that is coming.
repo_only:
  - path: internal/own/
    reason: Only for this repo.
---
# Factory
`

func TestParseDocFactoryLists(t *testing.T) {
	d, err := ParseDoc(factoryPath, []byte(factoryDoc))
	if err != nil {
		t.Fatal(err)
	}
	if want := (FactoryEntry{Path: "internal/new/", Issue: "891", Text: "A thing that is coming.", Line: 3}); len(d.Front.OnTheWay) != 1 || d.Front.OnTheWay[0] != want {
		t.Errorf("OnTheWay = %+v, want [%+v]", d.Front.OnTheWay, want)
	}
	if want := (FactoryEntry{Path: "internal/own/", Text: "Only for this repo.", Line: 7}); len(d.Front.RepoOnly) != 1 || d.Front.RepoOnly[0] != want {
		t.Errorf("RepoOnly = %+v, want [%+v]", d.Front.RepoOnly, want)
	}
	if d.Front.RepoOnly[0].Issue != "" {
		t.Errorf("absent issue = %q, want empty", d.Front.RepoOnly[0].Issue)
	}
}

func TestParseDocFactoryUnknownKeys(t *testing.T) {
	for name, src := range map[string]string{
		"on_the_way key": "---\non_the_way:\n  - path: a/\n    issue: 1\n    sumary: x\n---\n",
		"repo_only key":  "---\nrepo_only:\n  - path: a/\n    isue: 1\n    reason: x\n---\n",
		"top-level key":  "---\nunknown_list: []\n---\n",
		"wrong text key": "---\non_the_way:\n  - path: a/\n    reason: x\n---\n",
	} {
		_, err := ParseDoc("x.md", []byte(src))
		if err == nil || !strings.Contains(err.Error(), "unknown") {
			t.Errorf("%s: err = %v, want an unknown-key error", name, err)
		}
	}
}

func writeFactoryFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for p, body := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestReadDocsSkipsFactory(t *testing.T) {
	root := writeFactoryFixture(t, map[string]string{
		readmePath:  "# S\n",
		areaPath:    "# X\n",
		factoryPath: factoryDoc,
	})
	_, areas, _, err := ReadDocs(root, Config{Dir: archDir})
	if err != nil || len(areas) != 1 || areas[0].Path != areaPath {
		t.Fatalf("areas = %+v, %v", areas, err)
	}
}

func TestReadFactory(t *testing.T) {
	cfg := Config{Dir: archDir}
	root := writeFactoryFixture(t, map[string]string{factoryPath: factoryDoc})
	f, err := ReadFactory(root, cfg)
	if err != nil || f == nil || f.Path != factoryPath || len(f.Front.OnTheWay) != 1 {
		t.Fatalf("factory = %+v, %v", f, err)
	}
	for name, c := range map[string]struct {
		root string
		cfg  Config
	}{"no file": {t.TempDir(), cfg}, "dir off": {root, Config{}}} {
		if f, err := ReadFactory(c.root, c.cfg); f != nil || err != nil {
			t.Errorf("%s: %v %v", name, f, err)
		}
	}
}
