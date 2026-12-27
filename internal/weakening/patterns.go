package weakening

import (
	"path"
	"regexp"
)

// The markers below are written with a character class or an escape so that
// this source does not contain a marker literally; the self-test of the hook
// scans the repository for them.

// testDecl finds the name of a test a line declares; the name is group 1.
var testDecl = map[string]*regexp.Regexp{
	".go":   regexp.MustCompile(`^\s*func\s+((?:Test|Fuzz)\w+)\(`),
	".py":   regexp.MustCompile(`def\s+(test_\w+)`),
	".bats": regexp.MustCompile(`@test\s+"([^"]+)"`),
}

// jsDecl does not match a method call such as `.test(` of a regular expression: the declaration
// is not preceded by a dot, a word character or a dollar sign.
var jsDecl = regexp.MustCompile("(?:^|[^.\\w$])(?:it|test)\\(\\s*['\"`]([^'\"`]+)")

// skipMarker finds a skip in a test file by extension.
var skipMarker = map[string]*regexp.Regexp{
	".go":   regexp.MustCompile(`\.Skip(?:f|Now)?\(`),
	".py":   regexp.MustCompile(`@pytest\.mark\.skip|pytest\.skip\(|@unittest\.skip|self\.skipTest\(`),
	".bats": regexp.MustCompile(`^\s*skip\b`),
}

var jsSkip = regexp.MustCompile(`\b(?:it|test|describe)\.skip\(|\b(?:xit|xdescribe|xtest)\(`)

// suppressMarker finds an inline suppression of a linter or type checker.
var suppressMarker = regexp.MustCompile(
	`\/\/nolin[t]|# noq[a]|# type: ignor[e]|# pylint: disabl[e]|eslint-disabl[e]|biome-ignor[e]|` +
		`@ts-ignor[e]|@ts-expect-erro[r]|# shellcheck disable[=]`)

// jsExts are the extensions that share the JS/TS patterns.
var jsExts = map[string]bool{".js": true, ".jsx": true, ".ts": true, ".tsx": true, ".mjs": true, ".cjs": true}

// declFor returns the test declaration pattern for a path, or nil.
func declFor(p string) *regexp.Regexp {
	ext := path.Ext(p)
	if jsExts[ext] {
		return jsDecl
	}
	return testDecl[ext]
}

// skipFor returns the skip pattern for a path, or nil.
func skipFor(p string) *regexp.Regexp {
	ext := path.Ext(p)
	if jsExts[ext] {
		return jsSkip
	}
	return skipMarker[ext]
}
