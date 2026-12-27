package weakening

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// configCommit loads testdata/config/<name>: change.diff plus the old/ and new/
// trees that serve as the parent and the commit.
func configCommit(t *testing.T, name string) Commit {
	t.Helper()
	dir := filepath.Join("testdata", "config", name)
	f, err := os.Open(filepath.Join(dir, "change.diff"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	diff, err := ParseDiff(f)
	if err != nil {
		t.Fatalf("ParseDiff(%s): %v", name, err)
	}
	read := func(tree string) func(string) (string, error) {
		return func(p string) (string, error) {
			b, err := os.ReadFile(filepath.Join(dir, tree, filepath.FromSlash(p)))
			return string(b), err
		}
	}
	return Commit{SHA: "abcdef0123456789", Diff: diff, Manifest: map[string]bool{}, Old: read("old"), New: read("new")}
}

func checkConfig(t *testing.T, name string, want []Finding) {
	t.Helper()
	got, err := Analyse(configCommit(t, name))
	if err != nil {
		t.Fatalf("Analyse(%s): %v", name, err)
	}
	if len(want) == 0 && len(got) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %+v\nwant %+v", name, got, want)
	}
}

func baselineFinding(names ...string) []Finding {
	return []Finding{{Case: "loosened-config", Path: "complexity-baseline.toml", Count: len(names), Names: names}}
}

func TestBaselineValueRises(t *testing.T) {
	checkConfig(t, "baseline-rise", baselineFinding("go.cognitive_over_15 549→560"))
}

func TestBaselineKeyRemoved(t *testing.T) {
	checkConfig(t, "baseline-keyremoved", baselineFinding("go.repeated_strings 4896→weg"))
}

func TestBaselineSectionRemoved(t *testing.T) {
	checkConfig(t, "baseline-sectionremoved", baselineFinding("node.cognitive_over_15 4→weg", "node.cyclomatic_over_10 18→weg"))
}

func TestBaselineNewKeyOrSectionIsTightening(t *testing.T) {
	checkConfig(t, "baseline-newkey", nil)
}

func TestBaselineLowerValueIsTightening(t *testing.T) {
	checkConfig(t, "baseline-lower", nil)
}

func lintFinding(path string, n int) []Finding {
	return []Finding{{Case: "loosened-config", Path: path, Count: n}}
}

func TestLintConfigLineRemoved(t *testing.T) {
	checkConfig(t, "lint-removed", lintFinding(".golangci.yml", 1))
}

func TestLintConfigAddedIgnore(t *testing.T) {
	// "disable:" counts; the added "- gosec" and "- errcheck" lines do not.
	checkConfig(t, "lint-addedignore", lintFinding(".golangci.yml", 1))
}

func TestPyprojectOnlyToolSections(t *testing.T) {
	t.Run("project section ignored", func(t *testing.T) { checkConfig(t, "pyproject-project", nil) })
	t.Run("ruff section counts", func(t *testing.T) { checkConfig(t, "pyproject-ruff", lintFinding("pyproject.toml", 1)) })
	t.Run("added exclude in other tool ignored", func(t *testing.T) { checkConfig(t, "pyproject-addedother", nil) })
}

func TestPyprojectWholeRuffSectionDeletedCounts(t *testing.T) {
	// Header, select and ignore lines go; the blank line does not count.
	checkConfig(t, "pyproject-ruffdeleted", lintFinding("pyproject.toml", 3))
}

func TestLintConfigFixtureInTestdataIgnored(t *testing.T) {
	checkConfig(t, "lint-testdata", nil)
}

func TestSectionKind(t *testing.T) {
	for header, want := range map[string]bool{
		"[tool.ruff.lint]": true, "[tool.mypy]": true, "[tool.pylint.main]": true, "[flake8]": true,
		"[mypy-foo.*]": true, "[pylint.messages_control]": true, "[tool.flake8]": true,
		"[project]": false, "[tool.black]": false, "[metadata]": false, "": false,
	} {
		if got := isLintSection(header); got != want {
			t.Errorf("isLintSection(%q) = %v, want %v", header, got, want)
		}
	}
}
