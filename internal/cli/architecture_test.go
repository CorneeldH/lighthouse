package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	archGenerate = "generate"
	closesBody   = "Closes #891"
	archCheck    = "check"
	tomlFile     = "lighthouse.toml"
	readmeDoc    = "docs/architecture/README.md"
	readmeBody   = "# System\n"
	aSrc         = "a/a.go"
	errFmt       = "code %d err %q"
	outFmt       = "code %d out %q err %q"
)

const architectureTOML = "[project]\nlanguage = \"en\"\n\n[paths]\narchitecture = \"docs/architecture\"\nareas = \"docs/areas\"\n"

// architectureRepo is directionRepo with a Go module, one package and one area, all staged.
func architectureRepo(t *testing.T, toml, areaDoc string) {
	t.Helper()
	directionRepo(t, map[string]string{
		tomlFile:                 toml,
		"go.mod":                 "module example.com/fx\n\ngo 1.21\n",
		aSrc:                     "// Package a does A.\npackage a\n",
		"cmd/lighthouse/main.go": "// Command lighthouse is the binary.\npackage main\n\nimport _ \"example.com/fx/a\"\n\nfunc main() {}\n",
		"docs/areas/x.md":        "x\n",
		readmeDoc:                readmeBody,
		architectureFactory:      "# Factory\n",
		"docs/architecture/x.md": areaDoc,
	})
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	isolateGit(t)
	gitStageAll(t)
}

const architectureFactory = "docs/architecture/factory.md"

const architectureArea = "---\narea: x\nsummary: X does things.\npackages: [a, cmd/lighthouse]\n---\n# X\n" +
	"\n## What it does\n\n## Main flows\n\n## Invariants\n\n## Where to start reading\n\n## Rejected approaches\n\n## Known pitfalls\n"

func runArchitecture(t *testing.T, sub string) (code int, out, errOut string) {
	t.Helper()
	return runArchitectureArgs(t, sub)
}

func runArchitectureArgs(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	root := NewRoot(strings.NewReader(""), &o, &e)
	root.SetArgs(append([]string{"architecture"}, args...))
	code = execute(root, &e)
	return code, o.String(), e.String()
}

const architectureOff = "architecture check: off: [paths] architecture is not set in lighthouse.toml\n"

// Classification: cli-output. Fails when an unset [paths] architecture stops giving the one off
// line on stderr with exit 0 and no stdout.
func TestArchitectureCheckOff(t *testing.T) {
	architectureRepo(t, "[project]\nlanguage = \"en\"\n", architectureArea)
	code, out, errOut := runArchitecture(t, archCheck)
	if code != 0 || out != "" || errOut != architectureOff {
		t.Errorf(outFmt, code, out, errOut)
	}
}

// Classification: cli-output. Fails when generate output stops satisfying check (exit 0).
func TestArchitectureCheckClean(t *testing.T) {
	architectureRepo(t, architectureTOML, architectureArea)
	if code, out, errOut := runArchitecture(t, archGenerate); code != 0 {
		t.Fatalf("generate: "+outFmt, code, out, errOut)
	}
	if code, out, errOut := runArchitecture(t, archCheck); code != 0 || out != "" {
		t.Errorf(outFmt, code, out, errOut)
	}
}

// Classification: cli-output. Fails when a stale block stops giving exit 1 and path:line: on stdout.
func TestArchitectureCheckFinding(t *testing.T) {
	architectureRepo(t, architectureTOML, architectureArea)
	code, out, errOut := runArchitecture(t, archCheck)
	if code != 1 || !strings.HasPrefix(out, "docs/architecture/") {
		t.Errorf(outFmt, code, out, errOut)
	}
}

// Classification: cli-output. Fails when unparsable front matter stops giving exit 3 with COULD NOT CHECK.
func TestArchitectureCheckCouldNot(t *testing.T) {
	architectureRepo(t, architectureTOML, "---\narea: [x\n---\n# X\n")
	code, out, errOut := runArchitecture(t, archCheck)
	if code != 3 || out != "" || !strings.Contains(errOut, "architecture check: COULD NOT CHECK") {
		t.Errorf(outFmt, code, out, errOut)
	}
}

// Classification: cli-output. Fails when a missing factory.md stops giving exit 1 with a message that
// names the doc, or when generate creates it.
func TestArchitectureGenerateMissingFactoryExitsOne(t *testing.T) {
	architectureRepo(t, architectureTOML, architectureArea)
	if err := os.Remove(architectureFactory); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runArchitecture(t, archGenerate)
	if code != 1 || !strings.Contains(errOut, "factory.md") {
		t.Errorf(errFmt, code, errOut)
	}
	if _, err := os.Stat(architectureFactory); !os.IsNotExist(err) {
		t.Errorf("generate created factory.md: %v", err)
	}
}

// Classification: cli-output. Fails when generate writes with [paths] architecture unset.
func TestArchitectureGenerateOff(t *testing.T) {
	architectureRepo(t, "[project]\nlanguage = \"en\"\n", architectureArea)
	code, out, errOut := runArchitecture(t, archGenerate)
	if code != 0 || out != "" || errOut != strings.Replace(architectureOff, "check", archGenerate, 1) {
		t.Errorf(outFmt, code, out, errOut)
	}
	if b, err := os.ReadFile("docs/architecture/x.md"); err != nil || string(b) != architectureArea {
		t.Errorf("doc changed or unreadable: %v %q", err, b)
	}
}

func gitCLI(t *testing.T, args ...string) string {
	t.Helper()
	full := append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
	out, err := exec.Command("git", full...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func gitStageAll(t *testing.T) {
	t.Helper()
	gitCLI(t, "add", "-A")
}

// commitAsOrigin commits the staged files and makes that commit origin/main.
func commitAsOrigin(t *testing.T) {
	t.Helper()
	gitCLI(t, "commit", "-q", "-m", "base")
	gitCLI(t, "update-ref", "refs/remotes/origin/main", "HEAD")
}

// affectedRepo commits the architectureRepo files as origin/main; with change it then commits an
// edit of a/a.go on top, with nothing it leaves HEAD at the merge-base.
func affectedRepo(t *testing.T, toml string, change bool) {
	t.Helper()
	architectureRepo(t, toml, architectureArea)
	commitAsOrigin(t)
	if change {
		if err := os.WriteFile(aSrc, []byte("// Package a does A.\npackage a\n\nconst X = 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gitCLI(t, "commit", "-q", "-am", "change a")
	}
}

func runAffected(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	root := NewRoot(strings.NewReader(""), &o, &e)
	root.SetArgs(append([]string{"architecture", "affected"}, args...))
	code = execute(root, &e)
	return code, o.String(), e.String()
}

// Classification: cli-output. Fails when an affected area without a doc change stops giving exit 1 and its line.
func TestAffectedUntouchedExits1(t *testing.T) {
	affectedRepo(t, architectureTOML, true)
	code, out, errOut := runAffected(t)
	if code != 1 || out != "x docs/architecture/x.md untouched\n" {
		t.Errorf(outFmt, code, out, errOut)
	}
}

// Classification: cli-output. Fails when --except stops removing the area from the output and the exit code.
func TestAffectedExceptDropsArea(t *testing.T) {
	affectedRepo(t, architectureTOML, true)
	code, out, errOut := runAffected(t, "--except", "x")
	if code != 0 || out != "" {
		t.Errorf(outFmt, code, out, errOut)
	}
}

// Classification: cli-output. Fails when HEAD at the merge-base stops giving exit 3 (a silent green).
func TestAffectedEmptyDiffExits3(t *testing.T) {
	affectedRepo(t, architectureTOML, false)
	code, out, errOut := runAffected(t)
	if code != 3 || out != "" || !strings.Contains(errOut, "COULD NOT CHECK — empty diff") {
		t.Errorf(outFmt, code, out, errOut)
	}
}

// Classification: cli-output. Fails when an unset [paths] architecture stops giving the off line with exit 0.
func TestAffectedOffWithoutArchitecturePath(t *testing.T) {
	affectedRepo(t, "[project]\nlanguage = \"en\"\n", true)
	code, out, errOut := runAffected(t)
	if code != 0 || out != "" || errOut != strings.Replace(architectureOff, "check", "affected", 1) {
		t.Errorf(outFmt, code, out, errOut)
	}
}

// Classification: cli-output. Fails when --commit stops reading the files of that commit: HEAD is
// at the merge-base here, so only that commit has a change.
func TestAffectedCommitFlagUsesThatCommit(t *testing.T) {
	affectedRepo(t, architectureTOML, true)
	sha := strings.TrimSpace(gitCLI(t, "rev-parse", "HEAD"))
	gitCLI(t, "update-ref", "refs/remotes/origin/main", "HEAD")
	if code, _, _ := runAffected(t); code != 3 {
		t.Fatalf("without --commit: code %d, want 3", code)
	}
	code, out, errOut := runAffected(t, "--commit", sha)
	if code != 1 || out != "x docs/architecture/x.md untouched\n" {
		t.Errorf(outFmt, code, out, errOut)
	}
}

// Classification: cli-output. Fails when an empty --commit (here an empty commit; a merge commit
// reads the same) gets the hint to pass --commit, which was already passed.
func TestAffectedEmptyCommitNamesTheCommit(t *testing.T) {
	affectedRepo(t, architectureTOML, false)
	gitCLI(t, "commit", "-q", "--allow-empty", "-m", "empty")
	sha := strings.TrimSpace(gitCLI(t, "rev-parse", "HEAD"))
	code, out, errOut := runAffected(t, "--commit", sha)
	if code != 3 || out != "" || !strings.Contains(errOut, "commit "+sha+" has no changed files") ||
		strings.Contains(errOut, "pass --commit") {
		t.Errorf(outFmt, code, out, errOut)
	}
}

// Classification: cli-output. Fails when a --commit that starts with '-' is not a usage error, or
// reaches git as an option (`--output=<file>` would create the file).
func TestAffectedRefusesOptionAsCommit(t *testing.T) {
	affectedRepo(t, architectureTOML, true)
	target := filepath.Join(t.TempDir(), "out")
	code, out, errOut := runAffected(t, "--commit=--output="+target)
	if code != 2 || out != "" || !strings.Contains(errOut, "is not a commit") {
		t.Errorf(outFmt, code, out, errOut)
	}
	if _, err := os.Stat(target); err == nil {
		t.Errorf("%s was created", target)
	}
}

// Classification: cli-output. Fails when architecture stops running generate and check (exit 0,
// empty stdout) in a repo with Go.
func TestArchitectureStillRuns(t *testing.T) {
	architectureRepo(t, architectureTOML, architectureArea)
	if code, out, errOut := runArchitecture(t, archGenerate); code != 0 {
		t.Fatalf("generate: "+outFmt, code, out, errOut)
	}
	if code, out, errOut := runArchitecture(t, archCheck); code != 0 || out != "" {
		t.Errorf("check: "+outFmt, code, out, errOut)
	}
}

const (
	noGoTOML = "[paths]\narchitecture = \"docs/architecture\"\n"
	noGoDoc  = "---\narea: web\nsummary: Web.\npaths:\n  - path: src/\n    summary: Web\n---\n# Web\n" +
		"\n## What it does\n\n## Main flows\n\n## Invariants\n\n## Where to start reading\n\n## Rejected approaches\n\n## Known pitfalls\n"
	noGoWebDoc = "docs/architecture/web.md"
	noGoAppSrc = "src/app.py"
)

// pathWithOnlyGit sets PATH to a temp dir holding only git, so go is not found.
func pathWithOnlyGit(t *testing.T) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(git, filepath.Join(dir, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

// noGoRepo is a committed repo without go.mod: one area (web) with a paths entry, as origin/main.
func noGoRepo(t *testing.T) {
	t.Helper()
	directionRepo(t, map[string]string{
		tomlFile:   noGoTOML,
		readmeDoc:  readmeBody,
		noGoWebDoc: noGoDoc,
		noGoAppSrc: "print('hi')\n",
	})
	isolateGit(t)
	gitStageAll(t)
	commitAsOrigin(t)
	pathWithOnlyGit(t)
}

// Classification: cli-output. Fails when a repo without Go stops giving untouched (exit 1) for a
// source change without its doc, or touched (exit 0) with it.
func TestArchitectureAffectedNoGo(t *testing.T) {
	noGoRepo(t)
	if err := os.WriteFile(noGoAppSrc, []byte("print('changed')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCLI(t, "commit", "-q", "-am", "change app")
	code, out, errOut := runAffected(t)
	if code != 1 || !strings.Contains(out, "web docs/architecture/web.md untouched") {
		t.Errorf("untouched: code %d out %q err %q", code, out, errOut)
	}
	if err := os.WriteFile(noGoWebDoc, []byte(noGoDoc+"\nmore\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCLI(t, "commit", "-q", "-am", "doc")
	code, out, errOut = runAffected(t)
	if code != 0 || !strings.Contains(out, "web docs/architecture/web.md touched") {
		t.Errorf("touched: code %d out %q err %q", code, out, errOut)
	}
}

// Classification: cli-output. Fails when generate in a repo without Go stops being idempotent, check
// stops passing after it, or the docs get a Depends on, Used by or mermaid block.
func TestArchitectureGenerateCheckNoGo(t *testing.T) {
	noGoRepo(t)
	if code, out, errOut := runArchitecture(t, archGenerate); code != 0 {
		t.Fatalf("generate: "+outFmt, code, out, errOut)
	}
	if code, out, errOut := runArchitecture(t, archGenerate); code != 0 || out != "" {
		t.Errorf("second generate: code %d out %q err %q", code, out, errOut)
	}
	if code, out, errOut := runArchitecture(t, archCheck); code != 0 {
		t.Errorf("check: "+outFmt, code, out, errOut)
	}
	for _, f := range []string{noGoWebDoc, readmeDoc} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"Depends on", "Used by", "mermaid"} {
			if strings.Contains(string(b), bad) {
				t.Errorf("%s contains %q", f, bad)
			}
		}
	}
}

// Classification: cli-output. Fails when a go list failure in a repo with go.mod stops giving exit 3
// with COULD NOT CHECK.
func TestArchitectureGoListFailsExitsThree(t *testing.T) {
	directionRepo(t, map[string]string{
		tomlFile:  noGoTOML,
		"go.mod":  "this is not a go.mod\n",
		aSrc:      "package a\n",
		readmeDoc: readmeBody,
	})
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	isolateGit(t)
	gitStageAll(t)
	code, _, errOut := runArchitecture(t, archCheck)
	if code != 3 || !strings.Contains(errOut, "COULD NOT CHECK") {
		t.Errorf(errFmt, code, errOut)
	}
}

const closesFactory = "---\non_the_way:\n  - path: b/\n    issue: 891\n    summary: B is coming.\nrepo_only:\n  - path: c/\n    issue: 893\n    reason: C is local.\n---\n# Factory\n"

func runCloses(t *testing.T, stdin string, flags ...string) (code int, out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	root := NewRoot(strings.NewReader(stdin), &o, &e)
	root.SetArgs(append([]string{"architecture", "closes"}, flags...))
	code = execute(root, &e)
	return code, o.String(), e.String()
}

// closesRepo is an architecture repo whose factory.md has one on_the_way and one repo_only line.
func closesRepo(t *testing.T) {
	t.Helper()
	architectureRepo(t, architectureTOML, architectureArea)
	if err := os.WriteFile(architectureFactory, []byte(closesFactory), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Classification: cli-output. Fails when a body that closes an on_the_way issue stops giving exit 1
// with the line and its remedy.
func TestArchitectureClosesHit(t *testing.T) {
	closesRepo(t)
	code, out, errOut := runCloses(t, closesBody)
	want := "#891 is still on the way in: remove the line for b/ from docs/architecture/factory.md"
	if code != 1 || !strings.HasPrefix(out, want) || !strings.Contains(out, "push a new commit") || !strings.Contains(out, "names the wrong issue") {
		t.Errorf(outFmt, code, out, errOut)
	}
}

// Classification: cli-output. Fails when repo_only, a longer number or an empty body stops giving
// exit 0 with no output.
func TestArchitectureClosesNoHit(t *testing.T) {
	closesRepo(t)
	for _, body := range []string{"Closes #893", "", "Closes #8910"} {
		if code, out, errOut := runCloses(t, body); code != 0 || out != "" {
			t.Errorf("%q: code %d out %q err %q", body, code, out, errOut)
		}
	}
}

// Classification: cli-output. Fails when a missing factory.md stops giving exit 3 with COULD NOT CHECK.
func TestArchitectureClosesCouldNot(t *testing.T) {
	closesRepo(t)
	if err := os.Remove(architectureFactory); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runCloses(t, closesBody)
	if code != 3 || !strings.Contains(errOut, "architecture closes: COULD NOT CHECK") {
		t.Errorf(errFmt, code, errOut)
	}
}

// Classification: cli-output. Fails when an unparsable lighthouse.toml (the shared config helper of
// every architecture subcommand) stops giving exit 3 with COULD NOT CHECK on generate or closes.
func TestArchitectureBrokenTOMLExits3(t *testing.T) {
	architectureRepo(t, "[paths\n", architectureArea)
	if code, _, errOut := runArchitecture(t, archGenerate); code != 3 || !strings.Contains(errOut, "architecture generate: COULD NOT CHECK") {
		t.Errorf("generate: code %d err %q", code, errOut)
	}
	if code, _, errOut := runCloses(t, closesBody); code != 3 || !strings.Contains(errOut, "architecture closes: COULD NOT CHECK") {
		t.Errorf("closes: code %d err %q", code, errOut)
	}
}

// Classification: cli-output. Fails when closes in a repo without cmd/lighthouse stops giving exit 0
// with an empty stdout and the skip line on stderr.
func TestArchitectureClosesNoLighthouseExitsZero(t *testing.T) {
	noGoRepo(t)
	code, out, errOut := runCloses(t, "Closes #5")
	if code != 0 || out != "" || !strings.Contains(errOut, "architecture closes:") || !strings.Contains(errOut, "not the lighthouse repo") {
		t.Errorf(outFmt, code, out, errOut)
	}
}

// Classification: cli-output. Fails when a lighthouse repo (cmd/lighthouse) without factory.md stops
// giving exit 3 on closes.
func TestArchitectureClosesMissingFactoryInLighthouse(t *testing.T) {
	TestArchitectureClosesCouldNot(t)
}

// Classification: cli-output. Fails when a tracked file under [paths] retired stops giving exit 1 with
// path:1: on stdout in a repo without go.mod, or a repo without such a file stops giving exit 0.
func TestArchitectureCheckRetiredWithoutGoMod(t *testing.T) {
	toml := "[project]\nlanguage = \"en\"\n\n[paths]\narchitecture = \"docs/architecture\"\nretired = [\"docs/specs/\"]\n"
	directionRepo(t, map[string]string{
		tomlFile:          toml,
		readmeDoc:         readmeBody,
		"docs/specs/a.md": "old\n",
	})
	isolateGit(t)
	gitStageAll(t)
	code, out, errOut := runArchitecture(t, archCheck)
	if code != 1 || !strings.Contains(out, "docs/specs/a.md:1: ") {
		t.Errorf(outFmt, code, out, errOut)
	}
	if err := os.Remove("docs/specs/a.md"); err != nil {
		t.Fatal(err)
	}
	gitStageAll(t)
	if code, out, errOut := runArchitecture(t, archGenerate); code != 0 {
		t.Fatalf("generate: "+outFmt, code, out, errOut)
	}
	if code, out, errOut := runArchitecture(t, archCheck); code != 0 || out != "" {
		t.Errorf(outFmt, code, out, errOut)
	}
}
