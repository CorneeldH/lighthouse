package weakening

import (
	"path"
	"regexp"
	"strings"
)

var (
	testNameRe = regexp.MustCompile(`^(test_.+\.py|.+_test\.py|.+_test\.go|.+\.(test|spec)\.(js|jsx|ts|tsx|mjs|cjs)|.+\.bats)$`)
	// eslintRe matches .eslintrc and .eslintrc.<ext>, eslint.config.<ext>.
	eslintRe = regexp.MustCompile(`^(\.eslintrc(\..+)?|eslint\.config\..+)$`)

	codeExts = map[string]bool{
		".go": true, ".py": true, ".js": true, ".jsx": true, ".ts": true, ".tsx": true,
		".mjs": true, ".cjs": true, ".sh": true, ".bash": true, ".bats": true,
	}
	configNames = map[string]bool{
		"complexity-baseline.toml": true,
		".golangci.yml":            true, ".golangci.yaml": true, ".golangci.toml": true, ".golangci.json": true,
		"ruff.toml": true, ".ruff.toml": true, ".flake8": true, "mypy.ini": true, ".pylintrc": true,
		"biome.json": true, "biome.jsonc": true,
		// Only the sections of ruff, mypy, pylint and flake8 count; the caller checks the section.
		"pyproject.toml": true, "setup.cfg": true,
	}
)

// IsTestFile reports whether a repository-relative slash path is a test file:
// a test file name, or a path inside a directory named test or tests.
func IsTestFile(p string) bool {
	if p == "" {
		return false
	}
	dir, base := path.Split(p)
	if testNameRe.MatchString(base) {
		return true
	}
	for _, part := range strings.Split(dir, "/") {
		if part == "test" || part == "tests" {
			return true
		}
	}
	return false
}

// IsCodeFile reports whether the path has a code extension that can carry an
// inline suppression.
func IsCodeFile(p string) bool {
	return codeExts[path.Ext(p)]
}

// IsConfigFile reports whether the path is a lint or complexity configuration
// file. pyproject.toml and setup.cfg count only inside a tool section; the
// caller checks the section.
func IsConfigFile(p string) bool {
	base := path.Base(p)
	if p == "" {
		return false
	}
	return configNames[base] || eslintRe.MatchString(base)
}

// Excluded reports whether the path is left out of the weakening cases: under
// a testdata directory, or installed by lighthouse (listed in the manifest).
func Excluded(p string, manifest map[string]bool) bool {
	if manifest[p] {
		return true
	}
	return underTestdata(p)
}

// underTestdata reports whether the path lies in a directory named testdata.
func underTestdata(p string) bool {
	dir, _ := path.Split(p)
	for _, part := range strings.Split(dir, "/") {
		if part == "testdata" {
			return true
		}
	}
	return false
}
