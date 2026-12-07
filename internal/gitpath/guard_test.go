package gitpath

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gitpathImport = `"github.com/CorneeldH/lighthouse/internal/gitpath"`

// markers are the strings that show a file asks git for a path.
var markers = []string{
	`"--show-toplevel"`, `"--git-common-dir"`, `"--git-dir"`, `"--absolute-git-dir"`,
	`"worktree", "list"`,
}

// allowlist holds the files that name a git-path argument without reading a
// path back from git, with the reason. Keys are slash paths under internal/.
var allowlist = map[string]string{
	"levellog/levellog.go":     "hash key of existing logs; its own filepath.Clean already makes the path native",
	"worktreeaudit/collect.go": "reads only the raw porcelain; rows.go converts it and does import gitpath",
	"gitinvocations/find.go":   "parses the global options of a git command line; reads no path from git",
}

// verdict is what the guard concludes about one source file.
type verdict int

const (
	verdictClean   verdict = iota // no git-path marker, or it imports gitpath
	verdictAllowed                // names a marker, but the allowlist has it
	verdictViolation
)

// judgeSource decides whether the source at rel (a slash path under internal/)
// asks git for a path without importing internal/gitpath.
func judgeSource(rel, src string, allow map[string]string) verdict {
	hit := false
	for _, m := range markers {
		if strings.Contains(src, m) {
			hit = true
			break
		}
	}
	if !hit || strings.Contains(src, gitpathImport) {
		return verdictClean
	}
	if _, ok := allow[rel]; ok {
		return verdictAllowed
	}
	return verdictViolation
}

// isGuardedGoFile reports whether rel is a non-test Go file the guard checks.
func isGuardedGoFile(rel string) bool {
	return strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go")
}

// scanInternal walks root and returns the violations and the allowlist
// entries that were needed.
func scanInternal(root string, allow map[string]string) (violations []string, used map[string]bool, err error) {
	used = map[string]bool{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if d.Name() == "testdata" || rel == "gitpath" {
				return filepath.SkipDir
			}
			return nil
		}
		if !isGuardedGoFile(rel) {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		switch judgeSource(rel, string(b), allow) {
		case verdictAllowed:
			used[rel] = true
		case verdictViolation:
			violations = append(violations, rel)
		}
		return nil
	})
	return violations, used, err
}

// TestEveryGitPathReadUsesGitpath fails for a non-test file under internal/
// that asks git for a path but does not import internal/gitpath.
func TestEveryGitPathReadUsesGitpath(t *testing.T) {
	violations, used, err := scanInternal("..", allowlist)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range violations {
		t.Errorf("%s asks git for a path but does not import internal/gitpath; use gitpath.Native or add it to the allowlist with a reason", rel)
	}
	for rel, reason := range allowlist {
		if reason == "" {
			t.Errorf("allowlist entry %s has no reason", rel)
		}
		if !used[rel] {
			t.Errorf("allowlist entry %s is not needed: the file imports gitpath or no longer matches", rel)
		}
	}
}

// TestJudgeSource proves the guard catches a violation and passes clean source.
func TestJudgeSource(t *testing.T) {
	allow := map[string]string{"x/allowed.go": "reason"}
	cases := []struct {
		name string
		rel  string
		src  string
		want verdict
	}{
		{"toplevel without import", "x/a.go", `exec.Command("git", "rev-parse", "--show-toplevel")`, verdictViolation},
		{"git-common-dir without import", "x/a.go", `"--git-common-dir"`, verdictViolation},
		{"git-dir without import", "x/a.go", `"--git-dir"`, verdictViolation},
		{"absolute-git-dir without import", "x/a.go", `"--absolute-git-dir"`, verdictViolation},
		{"worktree list without import", "x/a.go", `"worktree", "list"`, verdictViolation},
		{"marker with import", "x/a.go", gitpathImport + "\n" + `"--show-toplevel"`, verdictClean},
		{"no marker", "x/a.go", `exec.Command("git", "status")`, verdictClean},
		{"allowlisted marker", "x/allowed.go", `"--show-toplevel"`, verdictAllowed},
		{"allowlisted without marker", "x/allowed.go", `package x`, verdictClean},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := judgeSource(c.rel, c.src, allow); got != c.want {
				t.Errorf("judgeSource(%q) = %d, want %d", c.rel, got, c.want)
			}
		})
	}
}

// TestIsGuardedGoFile pins which files the walk looks at.
func TestIsGuardedGoFile(t *testing.T) {
	for rel, want := range map[string]bool{
		"a/b.go": true, "a/b_test.go": false, "a/b.txt": false, "b.go": true,
	} {
		if got := isGuardedGoFile(rel); got != want {
			t.Errorf("isGuardedGoFile(%q) = %v, want %v", rel, got, want)
		}
	}
}
