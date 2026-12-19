package initcmd

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CorneeldH/lighthouse/internal/created"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/projectconfig"
)

const (
	glossaryAlt   = "notes/woordenlijst.md"
	glossaryTmpl  = "# Glossary\n\n| Term | Definition |\n"
	standardLevel = "standard"
)

var (
	glossaryRel = projectconfig.DefaultGlossaryPath
	glossaryKey = `glossary = "` + glossaryRel + `"`
)

// glossaryPacks is levelPacks with the glossary template, off at light like pack/core.
func glossaryPacks(tmpl string) fstest.MapFS {
	m := levelPacks()
	m["core/levels.toml"] = file(strings.Replace(levelsToml, "commit-test-gate = \"off\"", "commit-test-gate = \"off\"\nglossary = \"off\"", 1))
	m["core/templates/glossary.md"] = file(tmpl)
	return m
}

func glossaryRun(t *testing.T, root string, tmpl string, mods ...func(*Options)) result {
	t.Helper()
	return mustRun(t, root, all(append([]func(*Options){yes, withPacks(glossaryPacks(tmpl))}, mods...)...))
}

func tomlOf(t *testing.T, root string) string {
	t.Helper()
	return read(t, root, configPath)
}

func seedsOf(t *testing.T, root string) map[string]string {
	t.Helper()
	c, _, err := created.Read(root)
	if err != nil {
		t.Fatal(err)
	}
	return c.Seeds
}

// Red when init does not seed the template at standard, does not record its hash, or omits the key.
func TestInitSeedsGlossaryOnStandard(t *testing.T) {
	root := newRepo(t)
	glossaryRun(t, root, glossaryTmpl, level(standardLevel))
	if got := read(t, root, glossaryRel); got != glossaryTmpl {
		t.Errorf("glossary = %q", got)
	}
	if got := seedsOf(t, root)[glossaryRel]; got != manifest.Sum([]byte(glossaryTmpl)) {
		t.Errorf("seeds = %v", seedsOf(t, root))
	}
	if !strings.Contains(tomlOf(t, root), glossaryKey) {
		t.Errorf("lighthouse.toml has no glossary key:\n%s", tomlOf(t, root))
	}
	if strings.Contains(read(t, root, manifest.Path), glossaryRel) {
		t.Error("glossary is in the manifest")
	}
}

// Red when an existing glossary is overwritten, also with --force, or recorded as seeded.
func TestInitLeavesExistingGlossary(t *testing.T) {
	root := newRepo(t)
	const own = "# Mine\n"
	write(t, root, glossaryRel, own)
	r := glossaryRun(t, root, glossaryTmpl, level(standardLevel), force)
	if got := read(t, root, glossaryRel); got != own {
		t.Errorf("glossary = %q", got)
	}
	if want := "glossary: " + glossaryRel + " present\n"; !strings.Contains("\n"+r.err, "\n"+want) {
		t.Errorf("stderr = %q, want %q", r.err, want)
	}
	if len(seedsOf(t, root)) != 0 {
		t.Errorf("seeds = %v", seedsOf(t, root))
	}
}

// Red when the configured path is ignored for the default one.
func TestInitKeepsConfiguredGlossaryPath(t *testing.T) {
	root := newRepo(t)
	write(t, root, configPath, "[paths]\nglossary = \""+glossaryAlt+"\"\n")
	glossaryRun(t, root, glossaryTmpl, level(standardLevel))
	if !exists(root, glossaryAlt) || exists(root, glossaryRel) {
		t.Errorf("alt %v default %v", exists(root, glossaryAlt), exists(root, glossaryRel))
	}
}

// Red when light seeds the glossary or writes its key.
func TestInitLightSeedsNoGlossary(t *testing.T) {
	root := newRepo(t)
	glossaryRun(t, root, glossaryTmpl, level("light"))
	if exists(root, glossaryRel) || strings.Contains(tomlOf(t, root), "glossary") {
		t.Errorf("glossary seeded at light:\n%s", tomlOf(t, root))
	}
}

// Red when a component override leaves the key or the seed behind.
func TestInitComponentOverrideDisablesGlossary(t *testing.T) {
	root := newRepo(t)
	write(t, root, configPath, "[components]\nglossary = \"off\"\n")
	glossaryRun(t, root, glossaryTmpl, level(standardLevel))
	if exists(root, glossaryRel) || strings.Contains(tomlOf(t, root), glossaryKey) {
		t.Errorf("glossary seeded despite override:\n%s", tomlOf(t, root))
	}
}

// Red when --upgrade touches a glossary the project filled in.
func TestUpgradeDoesNotTouchFilledGlossary(t *testing.T) {
	root := newRepo(t)
	glossaryRun(t, root, glossaryTmpl, level(standardLevel))
	const own = "# Mine\n"
	write(t, root, glossaryRel, own)
	glossaryRun(t, root, glossaryTmpl+"more\n", upgrade)
	if got := read(t, root, glossaryRel); got != own {
		t.Errorf("glossary = %q", got)
	}
}

// Red when a deleted glossary is not seeded again with the hash of the newer template.
func TestUpgradeReseedsDeletedGlossaryWithNewHash(t *testing.T) {
	root := newRepo(t)
	glossaryRun(t, root, glossaryTmpl, level(standardLevel))
	if err := os.Remove(filepath.Join(root, glossaryRel)); err != nil {
		t.Fatal(err)
	}
	newer := glossaryTmpl + "| Order | x |\n"
	glossaryRun(t, root, newer, upgrade)
	if got := seedsOf(t, root)[glossaryRel]; got != manifest.Sum([]byte(newer)) {
		t.Errorf("seeds = %v", seedsOf(t, root))
	}
	if got := read(t, root, glossaryRel); got != newer {
		t.Errorf("glossary = %q", got)
	}
}

func uninstallGlossary(t *testing.T, root string) result {
	t.Helper()
	r := runUninstall(t, root, withPacks(glossaryPacks(glossaryTmpl)))
	if r.code != 0 {
		t.Fatalf("uninstall: rc %d\n%s%s", r.code, r.out, r.err)
	}
	return r
}

// Red when uninstall leaves a seeded glossary the project never touched, or its empty directory.
func TestUninstallRemovesUntouchedGlossary(t *testing.T) {
	root := newRepo(t)
	glossaryRun(t, root, glossaryTmpl, level(standardLevel))
	uninstallGlossary(t, root)
	if exists(root, glossaryRel) || exists(root, path.Dir(glossaryRel)) {
		t.Errorf("glossary or its directory left: %v", treeSnapshot(t, root))
	}
}

// Red when uninstall removes a glossary the project filled in, or says nothing about it.
func TestUninstallKeepsFilledGlossary(t *testing.T) {
	root := newRepo(t)
	glossaryRun(t, root, glossaryTmpl, level(standardLevel))
	filled := glossaryTmpl + "| Order | a purchase |\n"
	write(t, root, glossaryRel, filled)
	r := uninstallGlossary(t, root)
	if got := read(t, root, glossaryRel); got != filled {
		t.Errorf("glossary = %q", got)
	}
	if !strings.Contains(r.err, "kept: "+glossaryRel) {
		t.Errorf("stderr = %q", r.err)
	}
}

// Red when line endings alone count as an edit.
func TestUninstallRemovesCRLFGlossary(t *testing.T) {
	root := newRepo(t)
	glossaryRun(t, root, glossaryTmpl, level(standardLevel))
	write(t, root, glossaryRel, strings.ReplaceAll(glossaryTmpl, "\n", "\r\n"))
	uninstallGlossary(t, root)
	if exists(root, glossaryRel) {
		t.Error("CRLF glossary left")
	}
}

// Red when uninstall removes a glossary that was there before init.
func TestUninstallKeepsPreexistingGlossary(t *testing.T) {
	root := newRepo(t)
	write(t, root, glossaryRel, glossaryTmpl)
	glossaryRun(t, root, glossaryTmpl, level(standardLevel))
	uninstallGlossary(t, root)
	if got := read(t, root, glossaryRel); got != glossaryTmpl {
		t.Errorf("glossary = %q", got)
	}
}

// Red when a changed seed whose path is no longer in [paths] glossary is skipped without a note,
// or reported twice.
func TestUninstallReportsChangedSeedOutsidePaths(t *testing.T) {
	root := newRepo(t)
	glossaryRun(t, root, glossaryTmpl, level(standardLevel))
	write(t, root, glossaryRel, "# Filled in\n")
	write(t, root, configPath, "[paths]\nglossary = \""+glossaryAlt+"\"\n")
	r := uninstallGlossary(t, root)
	if n := strings.Count(r.err, "kept: "+glossaryRel); n != 1 {
		t.Errorf("kept notes = %d, want 1\n%s", n, r.err)
	}
}

// Red when the real core pack at standard seeds a glossary that uninstall then leaves.
func TestUninstallRoundTripRealPackGlossary(t *testing.T) {
	root := newRepo(t)
	mustRun(t, root, all(yes, realPacks, level(standardLevel)))
	if !exists(root, glossaryRel) {
		t.Fatal("real pack seeded no glossary at standard")
	}
	r := runUninstall(t, root, realPacks)
	if r.code != 0 {
		t.Fatalf("uninstall: rc %d\n%s%s", r.code, r.out, r.err)
	}
	if exists(root, glossaryRel) {
		t.Error("glossary left")
	}
}

// Red when a seeds path outside the repository makes uninstall delete that file.
func TestUninstallIgnoresSeedPathOutsideRepo(t *testing.T) {
	root := newRepo(t)
	glossaryRun(t, root, glossaryTmpl, level(standardLevel))
	const outside = "outside.md"
	outPath := filepath.Join(filepath.Dir(root), outside)
	if err := os.WriteFile(outPath, []byte(glossaryTmpl), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outPath) })
	rel := "../" + outside
	f, err := os.OpenFile(filepath.Join(root, created.Path), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\"" + rel + "\" = \"" + manifest.Sum([]byte(glossaryTmpl)) + "\"\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	uninstallGlossary(t, root)
	if _, err := os.Stat(outPath); err != nil {
		t.Errorf("outside file touched: %v", err)
	}
}

// Red when the glossary path collides with a file this run plans and the template overwrites it.
func TestInitGlossaryPathCollisionLeavesPlannedFile(t *testing.T) {
	root := newRepo(t)
	write(t, root, configPath, "[paths]\nglossary = \"AGENTS.md\"\n")
	r := glossaryRun(t, root, glossaryTmpl, level(standardLevel))
	if strings.Contains(read(t, root, "AGENTS.md"), "# Glossary") {
		t.Error("AGENTS.md overwritten by the template")
	}
	if len(seedsOf(t, root)) != 0 || !strings.Contains("\n"+r.err, "\nglossary: AGENTS.md present\n") {
		t.Errorf("seeds %v stderr %q", seedsOf(t, root), r.err)
	}
}
