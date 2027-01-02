package direction

import (
	"path/filepath"
	"strings"
	"testing"
)

const (
	specFile   = "spec.md"
	tomlFile   = "lighthouse.toml"
	xBody      = "x\n"
	noFindings = "want no findings, got %q"
)

const refsStrategy = `# Strategie

## Diagnose

x

## Voor wie

x

## Leidend beleid

- x

## Bewust niet

- **S1** een
- **S2** twee

## Bewust open

- **O1** x

## Roadmap

x
`

const refsTenets = `# Uitgangspunten

## A. Een boven twee

*Bewijs*: [a](a.md), [b](a.md)

## B. Drie boven vier (vervallen)

x
`

const refsDispatcher = "# Dispatcher\n\n## Crux\n\nx\n\n## Leidend beleid\n\n- x\n\n## Bewust niet\n\n" +
	"- **N1** de controller merget de PR nooit\n- **N3** nog iets\n"

// refsFixture is a repo with strategy S1 S2, area dispatcher N1 N3 and tenets A and B (lapsed),
// plus spec.md with body.
func refsFixture(t *testing.T, body string, over map[string]string) string {
	t.Helper()
	files := map[string]string{
		tomlFile:                   validTOML,
		"docs/strategy.md":         refsStrategy,
		"docs/tenets.md":           refsTenets,
		"docs/areas/dispatcher.md": refsDispatcher,
		specFile:                   body,
	}
	for k, v := range over {
		files[k] = v
	}
	return fixture(t, files)
}

func refsOf(t *testing.T, root, file string) (findings, skipped []string) {
	t.Helper()
	f, s, err := CheckRefs(root, file)
	if err != nil {
		t.Fatalf("CheckRefs: %v", err)
	}
	return f, s
}

func TestCheckRefs_ExistingIDsGiveNothing(t *testing.T) {
	root := refsFixture(t, "zie dispatcher N3, strategie/S1 en uitgangspunt A\n", nil)
	if f, _ := refsOf(t, root, specFile); len(f) != 0 {
		t.Fatalf(noFindings, f)
	}
}

func TestCheckRefs_UnknownNIsError(t *testing.T) {
	root := refsFixture(t, "x\n\nzie dispatcher N9\n", nil)
	f, _ := refsOf(t, root, specFile)
	wantOne(t, f, specFile+":3", "N9")
}

func TestCheckRefs_LapsedTenetIsError(t *testing.T) {
	root := refsFixture(t, "uitgangspunt B\n", nil)
	f, _ := refsOf(t, root, specFile)
	wantOne(t, f, specFile+":1", "vervallen")
}

func TestCheckRefs_UnknownLetterAndStrategy(t *testing.T) {
	root := refsFixture(t, "uitgangspunt Z\nstrategie/S9\n", nil)
	f, _ := refsOf(t, root, specFile)
	if len(f) != 2 {
		t.Fatalf("want two findings, got %q", f)
	}
	if !strings.Contains(f[0], "Z") || !strings.Contains(f[0], "bestaat niet") || strings.Contains(f[0], "vervallen") {
		t.Errorf("letter finding %q", f[0])
	}
	if !strings.Contains(f[1], "S9") {
		t.Errorf("strategy finding %q", f[1])
	}
}

func TestCheckRefs_SlashFormAndUnknownArea(t *testing.T) {
	root := refsFixture(t, "dispatcher/N3\nfoo/N2\nversie N2\n", nil)
	f, _ := refsOf(t, root, specFile)
	wantOne(t, f, specFile+":2", "geen area")
}

func TestCheckRefs_CodeFenceIgnored(t *testing.T) {
	root := refsFixture(t, "```\ndispatcher N9\nuitgangspunt Z\n```\n", nil)
	if f, _ := refsOf(t, root, specFile); len(f) != 0 {
		t.Fatalf(noFindings, f)
	}
}

func TestCheckRefs_LinkURLAndBackticks(t *testing.T) {
	body := "[bron](https://x.test/dispatcher/N9)\n" +
		"`dispatcher` N9\n" +
		"[dispatcher](../areas/dispatcher.md) N9\n" +
		"`dispatcher` N3\n"
	root := refsFixture(t, body, nil)
	f, _ := refsOf(t, root, specFile)
	if len(f) != 2 || !strings.Contains(f[0], specFile+":2") || !strings.Contains(f[1], specFile+":3") {
		t.Fatalf("want findings on lines 2 and 3, got %q", f)
	}
}

func TestCheckRefs_AbsolutePath(t *testing.T) {
	root := refsFixture(t, "dispatcher N9\n", nil)
	f, _, err := CheckRefs(root, filepath.Join(root, specFile))
	if err != nil {
		t.Fatal(err)
	}
	wantOne(t, f, specFile+":1", "N9")
	other := refsFixture(t, xBody, nil)
	if _, _, err := CheckRefs(root, filepath.Join(other, specFile)); err == nil {
		t.Error("want error for a path outside root")
	}
}

func TestCheckRefs_UnreadableFileOrConfig(t *testing.T) {
	root := refsFixture(t, xBody, nil)
	if _, _, err := CheckRefs(root, "ontbreekt.md"); err == nil {
		t.Error("want error for a missing file")
	}
	bad := refsFixture(t, xBody, map[string]string{tomlFile: "[paths\n"})
	if _, _, err := CheckRefs(bad, specFile); err == nil {
		t.Error("want error for an unparsable lighthouse.toml")
	}
}

func TestCheckRefs_PathsMissing(t *testing.T) {
	root := refsFixture(t, "dispatcher N9\nuitgangspunt Z\n", map[string]string{tomlFile: "[project]\nlanguage = \"nl\"\n"})
	f, s := refsOf(t, root, specFile)
	if len(f) != 0 || len(s) != 3 {
		t.Fatalf("want 0 findings and 3 skipped, got %q / %q", f, s)
	}
	only := refsFixture(t, "dispatcher N9\nstrategie/S9\nuitgangspunt Z\n",
		map[string]string{tomlFile: "[paths]\ntenets = \"docs/tenets.md\"\n"})
	f, s = refsOf(t, only, specFile)
	wantOne(t, f, specFile+":3", "Z")
	if len(s) != 2 {
		t.Errorf("want 2 skipped, got %q", s)
	}
}

func TestCheckRefs_Issue475Regression(t *testing.T) {
	root := refsFixture(t, "De controller merget de PR nooit (dispatcher N3)\n", nil)
	if f, _ := refsOf(t, root, specFile); len(f) != 0 {
		t.Fatalf(noFindings, f)
	}
}

func TestCheckRefs_CombinedIDsAndBareURLs(t *testing.T) {
	body := "S1/N3 en S9/N5 en N1/N2\n" +
		"zie https://x.test/foo/N2\n" +
		"<https://x.test/foo/N3>\n"
	root := refsFixture(t, body, nil)
	if f, _ := refsOf(t, root, specFile); len(f) != 0 {
		t.Fatalf(noFindings, f)
	}
}

func TestCheckRefs_AreaNameWithUnderscore(t *testing.T) {
	area := "# Web\n\n## Crux\n\nx\n\n## Leidend beleid\n\n- x\n\n## Bewust niet\n\n- **N3** iets\n"
	root := refsFixture(t, "web_ui N9\nweb_ui N3\n", map[string]string{"docs/areas/web_ui.md": area})
	f, _ := refsOf(t, root, specFile)
	wantOne(t, f, specFile+":1", "web_ui N9")
}

// Classification: unit; guards that a column field on a strategy bullet does not hide its ID from refs.
// A change that reads the ID only at the start of the bullet text after the field fails it.
func TestRefsStrategyBulletWithColumnField(t *testing.T) {
	strategy := strings.Replace(refsStrategy, "- **S1** een", "- **S1** *Kolom: intent* een", 1)
	root := refsFixture(t, "Zie strategie/S1.\n", map[string]string{"docs/strategy.md": strategy})
	if got, _ := refsOf(t, root, specFile); len(got) != 0 {
		t.Fatalf(noFindings, got)
	}
}
