package weakening

import "testing"

func TestIsTestFile(t *testing.T) {
	cases := map[string]bool{
		"internal/x/x_test.go": true,
		"test_x.py":            true,
		"pkg/test_x.py":        true,
		"pkg/x_test.py":        true,
		"web/a.test.ts":        true,
		"web/a.test.tsx":       true,
		"web/a.test.js":        true,
		"web/a.test.jsx":       true,
		"web/a.test.mjs":       true,
		"web/a.test.cjs":       true,
		"web/a.spec.ts":        true,
		"web/a.spec.tsx":       true,
		"web/a.spec.js":        true,
		"web/a.spec.jsx":       true,
		"web/a.spec.mjs":       true,
		"web/a.spec.cjs":       true,
		"t/x.bats":             true,
		"tests/helper.go":      true,
		"test/data.json":       true,
		"src/test/x.java":      true,
		"a/tests/b/c.txt":      true,
		"attest.go":            false,
		"internal/x/x.go":      false,
		"test.go":              false,
		"testing/x.go":         false,
		"latest/x.go":          false,
		"x_test.go.bak":        false,
		"a.test.ts.map":        false,
		"a.test.json":          false,
		"mytest_x.py":          false,
		"x.testx.js":           false,
		"notes/tests.md":       false,
		"README.md":            false,
		"":                     false,
	}
	for p, want := range cases {
		if got := IsTestFile(p); got != want {
			t.Errorf("IsTestFile(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestIsCodeFile(t *testing.T) {
	cases := map[string]bool{
		"a.go": true, "a.py": true, "a.js": true, "a.jsx": true, "a.ts": true, "a.tsx": true,
		"a.mjs": true, "a.cjs": true, "a.sh": true, "a.bash": true, "t/a.bats": true,
		"README.md": false, "a.txt": false, "a.toml": false, "Makefile": false, "go": false,
		"a.go.md": false, "": false,
	}
	for p, want := range cases {
		if got := IsCodeFile(p); got != want {
			t.Errorf("IsCodeFile(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestIsConfigFile(t *testing.T) {
	cases := map[string]bool{
		"complexity-baseline.toml": true,
		".golangci.yml":            true,
		".golangci.yaml":           true,
		".golangci.toml":           true,
		".golangci.json":           true,
		"ruff.toml":                true,
		".ruff.toml":               true,
		".flake8":                  true,
		"mypy.ini":                 true,
		".pylintrc":                true,
		".eslintrc":                true,
		".eslintrc.json":           true,
		".eslintrc.cjs":            true,
		"eslint.config.js":         true,
		"eslint.config.mjs":        true,
		"biome.json":               true,
		"biome.jsonc":              true,
		"web/biome.jsonc":          true,
		"pyproject.toml":           true,
		"setup.cfg":                true,
		"web/.eslintrc.json":       true,
		"sub/pyproject.toml":       true,
		"go.mod":                   false,
		"package.json":             false,
		"golangci.yml":             false,
		"eslint.config":            false,
		"a.go":                     false,
		"":                         false,
	}
	for p, want := range cases {
		if got := IsConfigFile(p); got != want {
			t.Errorf("IsConfigFile(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestExcludedTestdataAndManifest(t *testing.T) {
	manifest := map[string]bool{".claude/hooks/x.sh": true, "pack/y_test.go": true}
	cases := []struct {
		path string
		want bool
	}{
		{"testdata/a.go", true},
		{"internal/x/testdata/a_test.go", true},
		{"internal/x/testdata/deep/er/a.go", true},
		{".claude/hooks/x.sh", true},
		{"pack/y_test.go", true},
		{"internal/x/x_test.go", false},
		{"mytestdata/a.go", false},
		{"internal/testdata.go", false},
		{"a/testdata", false},
		{".claude/hooks/other.sh", false},
	}
	for _, c := range cases {
		if got := Excluded(c.path, manifest); got != c.want {
			t.Errorf("Excluded(%q) = %v, want %v", c.path, got, c.want)
		}
	}
	if Excluded("a/b.go", nil) {
		t.Error("a nil manifest must exclude nothing outside testdata")
	}
}
