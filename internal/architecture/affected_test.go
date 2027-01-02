package architecture

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fixtureFile is the one file of the fixture repos.
const fixtureFile = "f.txt"

const affectedAreaBody = "# X\n" // area docs here are only parsed, never checked

// affectedRoot is a repo with area core (skill write-pr, path hooks/, path notes.d/ with
// affects: false) and area usage (package a).
func affectedRoot(t *testing.T) string {
	t.Helper()
	front := func(area, rest string) string {
		return "---\narea: " + area + "\nsummary: S.\n" + rest + "---\n" + affectedAreaBody
	}
	return fixtureRepo(t, map[string]string{
		"go.mod":                             fixtureGoMod,
		"a/a.go":                             "// Package a does A.\npackage a\n",
		"a/testdata/x.txt":                   "x\n",
		"pack/core/skills/write-pr/SKILL.md": "---\nname: write-pr\ndescription: D.\n---\n",
		"pack/core/hooks/run.sh":             "#!/bin/sh\n",
		"notes.d/x.md":                       "x\n",
		"docs/areas/core.md":                 "c\n",
		"docs/areas/usage.md":                "u\n",
		"docs/architecture/README.md":        "# System\n",
		"docs/architecture/core.md":          front("core", "skills:\n  - pack/core/skills/write-pr\npaths:\n  - path: pack/core/hooks/\n    summary: H.\n  - path: notes.d/\n    summary: C.\n    affects: false\n"),
		"docs/architecture/usage.md":         front("usage", "packages:\n  - a\n"),
	})
}

var affectedCfg = Config{Dir: "docs/architecture", AreasDir: "docs/areas"}

func statuses(t *testing.T, root string, changed, except []string) []AreaStatus {
	t.Helper()
	got, err := Affected(root, affectedCfg, changed, except)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Classification: pure-function. Fails when a change under a skill or a paths: entry stops
// counting for its area (a silent green for a pack-only PR).
func TestAffectedSkillsAndPathsCount(t *testing.T) {
	root := affectedRoot(t)
	want := []AreaStatus{{Area: "core", DocPath: "docs/architecture/core.md"}}
	if got := statuses(t, root, []string{"pack/core/skills/write-pr/SKILL.md"}, nil); !reflect.DeepEqual(got, want) {
		t.Errorf("skill: got %+v", got)
	}
	if got := statuses(t, root, []string{"pack/core/hooks/run.sh"}, nil); !reflect.DeepEqual(got, want) {
		t.Errorf("path: got %+v", got)
	}
	usage := []AreaStatus{{Area: "usage", DocPath: "docs/architecture/usage.md"}}
	if got := statuses(t, root, []string{"a/testdata/x.txt"}, nil); !reflect.DeepEqual(got, usage) {
		t.Errorf("package subtree: got %+v", got)
	}
}

// Classification: pure-function. Fails when affects: false stops excluding a path, or the doc
// change stops marking the area touched.
func TestAffectedChangelogOnlyPlusCoreWithDocExits0(t *testing.T) {
	root := affectedRoot(t)
	if got := statuses(t, root, []string{"notes.d/x.md"}, nil); len(got) != 0 {
		t.Errorf("notes only: %+v", got)
	}
	got := statuses(t, root, []string{"notes.d/x.md", "pack/core/hooks/run.sh", "docs/architecture/core.md"}, nil)
	want := []AreaStatus{{Area: "core", DocPath: "docs/architecture/core.md", Touched: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

// Classification: pure-function. Fails when an area without a doc change stops being untouched,
// or a file under no area starts to count.
func TestAffectedUntouchedExits1(t *testing.T) {
	root := affectedRoot(t)
	got := statuses(t, root, []string{"a/a.go", "docs/architecture/core.md", "nowhere/f.txt"}, nil)
	want := []AreaStatus{{Area: "usage", DocPath: "docs/architecture/usage.md"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

// Classification: pure-function. Fails when --except stops dropping the area, or accepts an area that does not exist.
func TestAffectedExceptDropsArea(t *testing.T) {
	root := affectedRoot(t)
	if got := statuses(t, root, []string{"a/a.go"}, []string{"usage"}); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
	if _, err := Affected(root, affectedCfg, []string{"a/a.go"}, []string{"nope"}); err == nil {
		t.Error("unknown area in except: want an error")
	}
}

// commitAll commits the staged files as the given message with a fixed identity.
func commitAll(t *testing.T, root, msg string) {
	t.Helper()
	runGit(t, root, "add", "-A")
	runGit(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", msg)
}

func runGit(t *testing.T, root string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Classification: git-fixture. Fails when HEAD equal to the merge-base stops being ErrEmptyDiff.
func TestAffectedEmptyDiffIsErrEmptyDiff(t *testing.T) {
	root := fixtureRepo(t, map[string]string{fixtureFile: "1\n"})
	commitAll(t, root, "base")
	runGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	if _, err := ChangedFiles(root, "main", ""); !errors.Is(err, ErrEmptyDiff) {
		t.Errorf("want ErrEmptyDiff, got %v", err)
	}
}

// Classification: git-fixture. Fails when --commit stops using that commit instead of the
// merge-base diff, or the merge-base diff stops excluding what origin/<default> already has.
func TestAffectedCommitFlagUsesThatCommit(t *testing.T) {
	root := fixtureRepo(t, map[string]string{fixtureFile: "1\n"})
	commitAll(t, root, "base")
	runGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	writeFile(t, root, "one.txt", "1\n")
	commitAll(t, root, "one")
	one := strings.TrimSpace(gitOutT(t, root, "rev-parse", "HEAD"))
	writeFile(t, root, "two.txt", "2\n")
	commitAll(t, root, "two")

	got, err := ChangedFiles(root, "main", "")
	if want := []string{"one.txt", "two.txt"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("merge-base diff: %v %v", got, err)
	}
	got, err = ChangedFiles(root, "main", one)
	if want := []string{"one.txt"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("--commit: %v %v", got, err)
	}
	// the first commit of a repo has no parent: --root keeps it from being empty
	first := strings.TrimSpace(gitOutT(t, root, "rev-list", "--max-parents=0", "HEAD"))
	if got, err = ChangedFiles(root, "main", first); err != nil || len(got) == 0 {
		t.Errorf("root commit: %v %v", got, err)
	}
}

func gitOutT(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, err := gitOut(root, args...)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// Classification: git-fixture. Fails when ChangedFiles stops listing the old path of a moved file:
// without --no-renames git diff shows only the new path, and the area the file left is never asked
// for its doc.
func TestChangedFilesListsBothSidesOfAMove(t *testing.T) {
	root := fixtureRepo(t, map[string]string{
		"a/moved.go": "package a\n\n// long enough to be found as a rename\n", "b/keep.txt": "b\n"})
	commitAll(t, root, "base")
	runGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	runGit(t, root, "mv", "a/moved.go", "b/moved.go")
	commitAll(t, root, "move")
	want := []string{"a/moved.go", "b/moved.go"}
	got, err := ChangedFiles(root, "main", "")
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("merge-base diff: %v %v, want %v", got, err, want)
	}
	got, err = ChangedFiles(root, "main", "HEAD")
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("--commit: %v %v, want %v", got, err, want)
	}
}

// Classification: git-fixture. Fails when a commit value that starts with '-' reaches git as an
// option: `--output=<file>` would make diff-tree create the file.
func TestChangedFilesRefusesOptionAsCommit(t *testing.T) {
	root := fixtureRepo(t, map[string]string{fixtureFile: "1\n"})
	commitAll(t, root, "base")
	target := filepath.Join(t.TempDir(), "out")
	if got, err := ChangedFiles(root, "main", "--output="+target); err == nil {
		t.Errorf("ChangedFiles = %v, want an error", got)
	}
	if _, err := os.Stat(target); err == nil {
		t.Errorf("%s was created: the commit value reached git as an option", target)
	}
}

// Classification: pure-function. Fails when a changed part doc stops marking its area touched.
func TestAffectedPartTouched(t *testing.T) {
	root := fixtureRepo(t, map[string]string{
		"go.mod":                       fixtureGoMod,
		"a/a.go":                       "// Package a does A.\npackage a\n",
		"docs/areas/x.md":              "x\n",
		"docs/architecture/README.md":  "# System\n",
		"docs/architecture/x.md":       "---\narea: x\nsummary: S.\npackages:\n  - a\n---\n# X\n",
		"docs/architecture/x-extra.md": "---\narea: x\n---\n# Extra\n",
	})
	want := []AreaStatus{{Area: "x", DocPath: "docs/architecture/x.md", Touched: true}}
	got := statuses(t, root, []string{"a/a.go", "docs/architecture/x-extra.md"}, nil)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}
