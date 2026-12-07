package secretscan

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// blockEnv is a dev checkout of lighthouse with fake lighthouse binaries, and a PATH holding only the
// tools the block needs.
type blockEnv struct {
	t     *testing.T
	root  string
	tools string
	path  string // directory with a fake lighthouse "path", added to PATH on demand
	mark  string
}

func newBlockEnv(t *testing.T) *blockEnv {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the block is a POSIX sh script")
	}
	e := &blockEnv{t: t, root: t.TempDir(), tools: t.TempDir(), path: t.TempDir()}
	e.mark = filepath.Join(t.TempDir(), "mark")
	for _, tool := range []string{"git", "cat", "grep", "mktemp", "rm", "sh"} {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Skipf("no %s on PATH", tool)
		}
		if err := os.Symlink(p, filepath.Join(e.tools, tool)); err != nil {
			t.Fatal(err)
		}
	}
	e.write("cmd/lighthouse/main.go", "package main\n")
	e.write(".lighthouse/manifest.toml", "version = \"dev\"\n")
	e.fake(filepath.Join(e.path, "lighthouse"), "path")
	e.git("init", "-q")
	e.git("-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x")
	return e
}

func (e *blockEnv) write(rel, content string) {
	e.t.Helper()
	p := filepath.Join(e.root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
		e.t.Fatal(err)
	}
}

func (e *blockEnv) fake(path, name string) {
	e.t.Helper()
	body := "#!/bin/sh\nprintf '%s' " + name + " > '" + e.mark + "'\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		e.t.Fatal(err)
	}
}

func (e *blockEnv) git(args ...string) string {
	e.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = e.root
	out, err := cmd.CombinedOutput()
	if err != nil {
		e.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// run executes the block and returns which fake ran, stderr and the exit code.
func (e *blockEnv) run(withPath bool) (ran, stderr string, rc int) {
	e.t.Helper()
	tpl, err := Template()
	if err != nil {
		e.t.Fatal(err)
	}
	hook := filepath.Join(e.t.TempDir(), "pre-push")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\n"+tpl), 0o755); err != nil {
		e.t.Fatal(err)
	}
	_ = os.Remove(e.mark)
	p := e.tools
	if withPath {
		p = e.path + string(os.PathListSeparator) + p
	}
	cmd := exec.Command(filepath.Join(e.tools, "sh"), hook, "origin", "url")
	cmd.Dir = e.root
	cmd.Env = []string{"PATH=" + p, "HOME=" + e.root}
	cmd.Stdin = strings.NewReader("")
	var errb strings.Builder
	cmd.Stderr = &errb
	err = cmd.Run()
	if ee, ok := err.(*exec.ExitError); ok {
		rc = ee.ExitCode()
	} else if err != nil {
		e.t.Fatal(err)
	}
	b, _ := os.ReadFile(e.mark)
	return string(b), errb.String(), rc
}

// Red when the block takes a checkout binary whose stamp is not HEAD, or ignores use-path, instead of the PATH binary.
func TestBlockPicksBinaryLikeRunSh(t *testing.T) {
	e := newBlockEnv(t)
	e.fake(filepath.Join(e.root, ".lighthouse/bin/lighthouse"), "bin")
	head := e.git("rev-parse", "HEAD")

	e.write(".lighthouse/bin/stamp", head+"\n")
	if ran, errs, rc := e.run(true); ran != "bin" || rc != 0 {
		t.Errorf("stamp is HEAD: ran %q rc %d %s; want the checkout binary", ran, rc, errs)
	}

	e.write(".lighthouse/bin/stamp", "0000\n")
	if ran, errs, rc := e.run(true); ran != "path" || rc != 0 {
		t.Errorf("stale stamp: ran %q rc %d %s; want the PATH binary", ran, rc, errs)
	}

	e.write(".lighthouse/bin/stamp", head+"\n")
	e.write(".lighthouse/bin/use-path", "")
	if ran, errs, rc := e.run(true); ran != "path" || rc != 0 {
		t.Errorf("use-path: ran %q rc %d %s; want the PATH binary", ran, rc, errs)
	}
}

// Red when a stale checkout binary is not the last resort, or its failure names no rebuild command.
func TestBlockStaleBinaryIsLastResortAndNamesRebuild(t *testing.T) {
	e := newBlockEnv(t)
	e.write(".lighthouse/bin/stamp", "0000\n")
	e.fake(filepath.Join(e.root, ".lighthouse/bin/lighthouse"), "bin")
	if ran, _, rc := e.run(false); ran != "bin" || rc != 0 {
		t.Errorf("no PATH binary: ran %q rc %d; want the stale checkout binary", ran, rc)
	}
	// A stale binary that does not know secret-scan exits 1.
	if err := os.WriteFile(filepath.Join(e.root, ".lighthouse/bin/lighthouse"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, errs, rc := e.run(false)
	if rc != 1 || !strings.Contains(errs, "COULD NOT CHECK") || !strings.Contains(errs, "go build -o .lighthouse/bin/lighthouse ./cmd/lighthouse") {
		t.Errorf("rc %d stderr %q; want COULD NOT CHECK naming the rebuild", rc, errs)
	}
}

// Red when use-path without a lighthouse on the PATH advises a rebuild or self-update, neither of which changes the choice.
func TestBlockUsePathWithoutPathBinaryAdvisesInstall(t *testing.T) {
	e := newBlockEnv(t)
	e.fake(filepath.Join(e.root, ".lighthouse/bin/lighthouse"), "bin")
	e.write(".lighthouse/bin/use-path", "")
	ran, errs, rc := e.run(false)
	if ran != "" || rc != 1 || !strings.Contains(errs, "remove .lighthouse/bin/use-path") || strings.Contains(errs, "self-update") {
		t.Errorf("ran %q rc %d stderr %q; want COULD NOT CHECK advising to install or drop use-path", ran, rc, errs)
	}
}
