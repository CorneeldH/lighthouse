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
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "package ") {
			return false
		}
		if !constraint.IsGoBuild(line) {
			continue
		}
		expr, err := constraint.Parse(line)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		if mentionsTag(expr, "linux") {
			return false
		}
		for _, only := range []string{"windows", "darwin", "unix"} {
			if evalPositive(expr, only) {
				return true
			}
		}
		return false
	}
	return false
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
// the repo root with forward slashes.
func packageDirs(t *testing.T) map[string][]string {
	t.Helper()
	root := repoRoot(t)
	dirs := map[string][]string{}
	for _, top := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(p, ".go") {
				return nil
			}
			rel, err := filepath.Rel(root, filepath.Dir(p))
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			dirs[rel] = append(dirs[rel], p)
			return nil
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
	for _, p := range prefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// A production change that fails this test: a package with Windows, macOS or unix code that is in
// neither list, so the platform jobs never run its tests.
func TestPlatformTestsCoverTaggedPackages(t *testing.T) {
	in := listed(t)
	for dir, files := range packageDirs(t) {
		for _, f := range files {
			base := filepath.Base(f)
			if strings.HasSuffix(base, "_test.go") || !platformSuffix.MatchString(base) {
				continue
			}
			if _, ok := in["./"+dir+"/"]; !ok {
				t.Errorf("./%s/ is in no platform-tests.sh list, but has %s", dir, base)
			}
			break
		}
	}
}

// A production change that fails this test: a test renamed or removed while its name stays in the
// targeted list, so the -run filter selects nothing there.
func TestPlatformTestNamesExist(t *testing.T) {
	var all []string
	dirs := packageDirs(t)
	for _, pkg := range platformList(t, "targeted") {
		for _, f := range dirs[strings.Trim(strings.TrimPrefix(pkg, "./"), "/")] {
			if !strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatalf("read %s: %v", f, err)
			}
			for _, m := range testFunc.FindAllStringSubmatch(string(b), -1) {
				all = append(all, m[1])
			}
		}
	}
	for _, name := range platformList(t, "tests") {
		found := false
		for _, have := range all {
			if strings.HasPrefix(have, name) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("platform test name %s matches no test in the targeted packages", name)
		}
	}
}

// A production change that fails this test: a platform-tagged test file whose tests no platform
// job selects, because its package is not listed or its test names are missing from `tests`.
func TestPlatformTaggedTestsAreSelected(t *testing.T) {
	in := listed(t)
	names := platformList(t, "tests")
	for dir, files := range packageDirs(t) {
		kind := in["./"+dir+"/"]
		selected := 0
		var sensitive []string
		for _, f := range files {
			if !strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatalf("read %s: %v", f, err)
			}
			funcs := testFunc.FindAllStringSubmatch(string(b), -1)
			if platformSensitiveFile(t, f) {
				sensitive = append(sensitive, f)
				if kind == "targeted" {
					for _, m := range funcs {
						if !hasPrefixIn(m[1], names) {
							t.Errorf("%s: %s is not selected by any name in platform-tests.sh --list tests", filepath.Base(f), m[1])
						} else {
							selected++
						}
					}
				}
			}
		}
		for _, f := range sensitive {
			if kind == "" {
				t.Errorf("%s is platform-sensitive but ./%s/ is in no platform-tests.sh list", filepath.Base(f), dir)
			}
		}
		if kind == "targeted" && len(sensitive) > 0 && selected == 0 {
			t.Errorf("./%s/ is targeted but no test of %s is selected", dir, filepath.Base(sensitive[0]))
		}
	}
}

func TestPlatformTestsPackagesExist(t *testing.T) {
	root := repoRoot(t)
	whole := platformList(t, "whole")
	targeted := platformList(t, "targeted")
	for _, p := range slices.Concat(whole, targeted) {
		dir := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(p, "./")))
		matches, _ := filepath.Glob(filepath.Join(dir, "*_test.go"))
		if len(matches) == 0 {
			t.Errorf("%s has no directory with a _test.go file", p)
		}
		if slices.Contains(whole, p) && slices.Contains(targeted, p) {
			t.Errorf("%s is in both whole and targeted", p)
		}
	}
}

func TestPlatformTestsRunsWithoutRace(t *testing.T) {
	var code []string
	for _, line := range strings.Split(read(t, "ci", "platform-tests.sh"), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			code = append(code, line)
		}
	}
	text := strings.Join(code, "\n")
	if strings.Contains(text, "-race") {
		t.Error("ci/platform-tests.sh uses -race: the platform jobs run without it")
	}
	if !strings.Contains(text, "-shuffle=on") {
		t.Error("ci/platform-tests.sh does not use -shuffle=on")
	}
}

func TestPlatformTestsScriptIsTrackedExecutable(t *testing.T) {
	assertTrackedExecutable(t, "ci/platform-tests.sh")
}

func TestPlatformTestsListRejectsUnknownKind(t *testing.T) {
	_, errOut, code := runPlatformTests(t, "--list", "nope")
	if code == 0 {
		t.Error("--list nope exited 0")
	}
	if !strings.Contains(errOut, "nope") {
		t.Errorf("stderr does not name the unknown kind: %q", errOut)
	}
}
