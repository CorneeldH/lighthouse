package repopins

import (
	"bytes"
	"go/build/constraint"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// runPlatformTests runs ci/platform-tests.sh and returns stdout, stderr and the exit code.
func runPlatformTests(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	needTools(t)
	root := repoRoot(t)
	cmd := exec.Command("bash", append([]string{filepath.Join(root, "ci", "platform-tests.sh")}, args...)...)
	cmd.Dir = root
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
	if err := cmd.Run(); err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("COULD NOT CHECK: bash ci/platform-tests.sh: %v", err)
		}
		code = ee.ExitCode()
	}
	return outBuf.String(), errBuf.String(), code
}

// platformList returns one of the lists of ci/platform-tests.sh: whole, targeted or tests.
func platformList(t *testing.T, kind string) []string {
	t.Helper()
	out, errOut, code := runPlatformTests(t, "--list", kind)
	if code != 0 {
		t.Fatalf("COULD NOT CHECK: platform-tests.sh --list %s: exit %d: %s", kind, code, errOut)
	}
	return strings.Fields(out)
}

var platformSuffix = regexp.MustCompile(`_(windows|darwin|unix)(_test)?\.go$`)

// platformSensitiveFile reports whether a Go file only builds on, or is written for, Windows,
// macOS or the unix family: by a name suffix, or by a first //go:build line that requires one of
// them. The line is read as a boolean expression: a negated term does not count, and a line that
// names linux does not count (Linux is covered by the normal CI).
func platformSensitiveFile(t *testing.T, path string) bool {
	t.Helper()
	if platformSuffix.MatchString(filepath.Base(path)) {
		return true
	}
	line := buildLine(t, path)
	if line == "" {
		return false
	}
	expr, err := constraint.Parse(line)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return requiresPlatform(expr)
}

// buildLine is the first //go:build line of a file, before its package clause, or "".
func buildLine(t *testing.T, path string) string {
	t.Helper()
	for _, line := range strings.Split(readFile(t, path), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "package ") {
			return ""
		}
		if constraint.IsGoBuild(line) {
			return line
		}
	}
	return ""
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func requiresPlatform(expr constraint.Expr) bool {
	if mentionsTag(expr, "linux") {
		return false
	}
	return slices.ContainsFunc([]string{"windows", "darwin", "unix"}, func(only string) bool {
		return evalPositive(expr, only)
	})
}

// evalPositive evaluates the expression with only the tag `only` true, and every negated term
// false: a line that merely allows a platform (`!windows`) does not require it.
func evalPositive(e constraint.Expr, only string) bool {
	switch x := e.(type) {
	case *constraint.TagExpr:
		return x.Tag == only
	case *constraint.AndExpr:
		return evalPositive(x.X, only) && evalPositive(x.Y, only)
	case *constraint.OrExpr:
		return evalPositive(x.X, only) || evalPositive(x.Y, only)
	}
	return false
}

func mentionsTag(e constraint.Expr, name string) bool {
	switch x := e.(type) {
	case *constraint.TagExpr:
		return x.Tag == name
	case *constraint.NotExpr:
		return mentionsTag(x.X, name)
	case *constraint.AndExpr:
		return mentionsTag(x.X, name) || mentionsTag(x.Y, name)
	case *constraint.OrExpr:
		return mentionsTag(x.X, name) || mentionsTag(x.Y, name)
	}
	return false
}

// packageDirs lists every directory under internal/ and cmd/ that holds Go files, relative to
// the repo root with forward slashes, with the files in it.
func packageDirs(t *testing.T) map[string][]string {
	t.Helper()
	root := repoRoot(t)
	dirs := map[string][]string{}
	for _, top := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") {
				return err
			}
			rel, err := filepath.Rel(root, filepath.Dir(p))
			dirs[filepath.ToSlash(rel)] = append(dirs[filepath.ToSlash(rel)], p)
			return err
		})
		if err != nil {
			t.Fatalf("COULD NOT CHECK: walk %s: %v", top, err)
		}
	}
	return dirs
}

func listed(t *testing.T) map[string]string {
	t.Helper()
	m := map[string]string{}
	for _, p := range platformList(t, "whole") {
		m[p] = "whole"
	}
	for _, p := range platformList(t, "targeted") {
		m[p] = "targeted"
	}
	return m
}

var testFunc = regexp.MustCompile(`(?m)^func (Test\w+)\(`)

func hasPrefixIn(name string, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(name, p) })
}

func isTestFile(f string) bool { return strings.HasSuffix(f, "_test.go") }

// testNames are the names of the Test functions in a file.
func testNames(t *testing.T, f string) []string {
	t.Helper()
	var names []string
	for _, m := range testFunc.FindAllStringSubmatch(readFile(t, f), -1) {
		names = append(names, m[1])
	}
	return names
}

// pkgDir turns a list item such as ./internal/cli/ into the key of packageDirs.
func pkgDir(pkg string) string {
	return strings.Trim(strings.TrimPrefix(pkg, "./"), "/")
}

// platformSource is the first non-test file of a package that is per platform by its name, or "".
func platformSource(files []string) string {
	for _, f := range files {
		base := filepath.Base(f)
		if !isTestFile(base) && platformSuffix.MatchString(base) {
			return base
		}
	}
	return ""
}

// A production change that fails this test: a package with Windows, macOS or unix code that is in
// neither list, so the platform jobs never run its tests.
func TestPlatformTestsCoverTaggedPackages(t *testing.T) {
	in := listed(t)
	for dir, files := range packageDirs(t) {
		base := platformSource(files)
		if _, ok := in["./"+dir+"/"]; base != "" && !ok {
			t.Errorf("./%s/ is in no platform-tests.sh list, but has %s", dir, base)
		}
	}
}

// A production change that fails this test: a test renamed or removed while its name stays in the
// targeted list, so the -run filter selects nothing there.
func TestPlatformTestNamesExist(t *testing.T) {
	var all []string
	dirs := packageDirs(t)
	for _, pkg := range platformList(t, "targeted") {
		for _, f := range dirs[pkgDir(pkg)] {
			if isTestFile(f) {
				all = append(all, testNames(t, f)...)
			}
		}
	}
	for _, name := range platformList(t, "tests") {
		if !slices.ContainsFunc(all, func(have string) bool { return strings.HasPrefix(have, name) }) {
			t.Errorf("platform test name %s matches no test in the targeted packages", name)
		}
	}
}

// selectedTests checks the platform-sensitive test files of one targeted package: every Test in
// them must be selected by a name. It returns how many are, and reports the rest.
func selectedTests(t *testing.T, files, names []string) int {
	t.Helper()
	selected := 0
	for _, f := range files {
		for _, name := range testNames(t, f) {
			if hasPrefixIn(name, names) {
				selected++
			} else {
				t.Errorf("%s: %s is not selected by any name in platform-tests.sh --list tests", filepath.Base(f), name)
			}
		}
	}
	return selected
}

// sensitiveTestFiles are the platform-sensitive test files among files.
func sensitiveTestFiles(t *testing.T, files []string) []string {
	t.Helper()
	var out []string
	for _, f := range files {
		if isTestFile(f) && platformSensitiveFile(t, f) {
			out = append(out, f)
		}
	}
	return out
}

func checkPackageSelection(t *testing.T, dir, kind string, files, names []string) {
	t.Helper()
	sensitive := sensitiveTestFiles(t, files)
	if len(sensitive) == 0 {
		return
	}
	switch kind {
	case "":
		for _, f := range sensitive {
			t.Errorf("%s is platform-sensitive but ./%s/ is in no platform-tests.sh list", filepath.Base(f), dir)
		}
	case "targeted":
		if selectedTests(t, sensitive, names) == 0 {
			t.Errorf("./%s/ is targeted but no test of %s is selected", dir, filepath.Base(sensitive[0]))
		}
	}
}

// A production change that fails this test: a platform-tagged test file whose tests no platform
// job selects, because its package is not listed or its test names are missing from `tests`.
func TestPlatformTaggedTestsAreSelected(t *testing.T) {
	in := listed(t)
	names := platformList(t, "tests")
	for dir, files := range packageDirs(t) {
		checkPackageSelection(t, dir, in["./"+dir+"/"], files, names)
	}
}

// A production change that fails this test: a list item that names a deleted or renamed package, or a package in both lists, so the
// platform jobs run nothing there or run it twice.
func TestPlatformTestsPackagesExist(t *testing.T) {
	root := repoRoot(t)
	whole := platformList(t, "whole")
	targeted := platformList(t, "targeted")
	for _, p := range slices.Concat(whole, targeted) {
		matches, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(pkgDir(p)), "*_test.go"))
		if len(matches) == 0 {
			t.Errorf("%s has no directory with a _test.go file", p)
		}
	}
	for _, p := range whole {
		if slices.Contains(targeted, p) {
			t.Errorf("%s is in both whole and targeted", p)
		}
	}
}

// scriptCode is the script text without its comment lines.
func scriptCode(t *testing.T) string {
	t.Helper()
	var code []string
	for _, line := range strings.Split(read(t, "ci", "platform-tests.sh"), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			code = append(code, line)
		}
	}
	return strings.Join(code, "\n")
}

// A production change that fails this test: adding -race to the script, which makes the slow platform jobs slower for what Linux
// already proves, or dropping -shuffle=on, which hides tests that depend on order.
func TestPlatformTestsRunsWithoutRace(t *testing.T) {
	text := scriptCode(t)
	if strings.Contains(text, "-race") {
		t.Error("ci/platform-tests.sh uses -race: the platform jobs run without it")
	}
	if !strings.Contains(text, "-shuffle=on") {
		t.Error("ci/platform-tests.sh does not use -shuffle=on")
	}
}

// A production change that fails this test: committing ci/platform-tests.sh without its executable bit, so the workflow step
// that runs it directly fails on the platform jobs.
func TestPlatformTestsScriptIsTrackedExecutable(t *testing.T) {
	assertTrackedExecutable(t, "ci/platform-tests.sh")
}

// A production change that fails this test: a --list with an unknown kind that exits 0 or stays silent, so a typo in a caller reads
// as an empty list.
func TestPlatformTestsListRejectsUnknownKind(t *testing.T) {
	_, errOut, code := runPlatformTests(t, "--list", "nope")
	if code == 0 {
		t.Error("--list nope exited 0")
	}
	if !strings.Contains(errOut, "nope") {
		t.Errorf("stderr does not name the unknown kind: %q", errOut)
	}
}
