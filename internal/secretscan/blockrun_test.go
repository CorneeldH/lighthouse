package secretscan

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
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

// logStub installs a checkout binary (stamp is HEAD) that appends "<arguments> <stdin>" to a log and
// exits with the code given per subcommand.
func (e *blockEnv) logStub(secretRC, vulnRC, sensitiveRC int) string {
	e.t.Helper()
	log := filepath.Join(e.t.TempDir(), "log")
	body := "#!/bin/sh\n" +
		"printf '%s <%s>\\n' \"$*\" \"$(cat)\" >> '" + log + "'\n" +
		"case \"$1\" in secret-scan) exit " + strconv.Itoa(secretRC) + " ;; vuln-scan) exit " + strconv.Itoa(vulnRC) +
		" ;; sensitive-refs) exit " + strconv.Itoa(sensitiveRC) + " ;; esac\n"
	p := filepath.Join(e.root, ".lighthouse/bin/lighthouse")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		e.t.Fatal(err)
	}
	e.write(".lighthouse/bin/stamp", e.git("rev-parse", "HEAD")+"\n")
	return log
}

// runWithRefs is run with ref lines on stdin.
func (e *blockEnv) runWithRefs(refs string) (stderr string, rc int) {
	e.t.Helper()
	tpl, err := Template()
	if err != nil {
		e.t.Fatal(err)
	}
	return e.runBlock(tpl, refs)
}

// runBlock runs tpl as the pre-push hook with ref lines on stdin.
func (e *blockEnv) runBlock(tpl, refs string) (stderr string, rc int) {
	e.t.Helper()
	hook := filepath.Join(e.t.TempDir(), "pre-push")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\n"+tpl), 0o755); err != nil {
		e.t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(e.tools, "sh"), hook, "origin", "url")
	cmd.Dir = e.root
	cmd.Env = []string{"PATH=" + e.tools, "HOME=" + e.root}
	cmd.Stdin = strings.NewReader(refs)
	var errb strings.Builder
	cmd.Stderr = &errb
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); ok {
		rc = ee.ExitCode()
	} else if err != nil {
		e.t.Fatal(err)
	}
	return errb.String(), rc
}

func readLog(t *testing.T, log string) string {
	t.Helper()
	b, _ := os.ReadFile(log)
	return string(b)
}

// Red when the block does not call vuln-scan after secret-scan and sensitive-refs check --pre-push after that, or
// hands the scans other ref lines or arguments.
func TestBlockRunsVulnScanAfterSecretScan(t *testing.T) {
	e := newBlockEnv(t)
	log := e.logStub(0, 0, 0)
	refs := "refs/heads/a aaa refs/heads/a bbb\n"
	if errs, rc := e.runWithRefs(refs); rc != 0 {
		t.Fatalf("rc %d stderr %q", rc, errs)
	}
	want := "secret-scan pre-push origin url <" + strings.TrimSpace(refs) + ">\n" +
		"vuln-scan pre-push origin url <" + strings.TrimSpace(refs) + ">\n" +
		"sensitive-refs check --pre-push <>\n"
	if got := readLog(t, log); got != want {
		t.Errorf("log %q; want %q", got, want)
	}
}

// Red when a vuln-scan exit 10 does not stop the push without a COULD NOT CHECK message.
func TestBlockStopsOnVulnScanExit10(t *testing.T) {
	e := newBlockEnv(t)
	e.logStub(0, 10, 0)
	errs, rc := e.runWithRefs("refs/heads/a aaa refs/heads/a bbb\n")
	if rc != 1 || strings.Contains(errs, "COULD NOT CHECK") {
		t.Errorf("rc %d stderr %q; want exit 1 without COULD NOT CHECK", rc, errs)
	}
}

// Red when any other vuln-scan exit does not refuse the push naming vuln-scan.
func TestBlockCouldNotCheckOnOtherVulnScanExit(t *testing.T) {
	e := newBlockEnv(t)
	e.logStub(0, 2, 0)
	errs, rc := e.runWithRefs("refs/heads/a aaa refs/heads/a bbb\n")
	if rc != 1 || !strings.Contains(errs, "pre-push: COULD NOT CHECK") || !strings.Contains(errs, "vuln-scan") {
		t.Errorf("rc %d stderr %q; want COULD NOT CHECK naming vuln-scan", rc, errs)
	}
}

// Red when the block rendered with sensitive-refs off still calls it: a repo with the component off keeps the
// two calls it had.
func TestBlockWithoutSensitiveRefsSectionMakesTwoCalls(t *testing.T) {
	e := newBlockEnv(t)
	log := e.logStub(0, 0, 3)
	tpl, err := Template()
	if err != nil {
		t.Fatal(err)
	}
	off, _ := Render(tpl, false)
	if errs, rc := e.runBlock(off, "r\n"); rc != 0 {
		t.Fatalf("rc %d stderr %q", rc, errs)
	}
	if got, want := readLog(t, log), "secret-scan pre-push origin url <r>\nvuln-scan pre-push origin url <r>\n"; got != want {
		t.Errorf("log %q; want %q", got, want)
	}
}

// Red when an exit of sensitive-refs check lands in the wrong arm: 0 pushes, 1 is a finding (BLOCKED, no version
// question), 3 is COULD NOT CHECK without one, any other code is COULD NOT CHECK with the version hint.
func TestBlockSensitiveRefsArms(t *testing.T) {
	const versionHint = "does this lighthouse know sensitive-refs?"
	for _, tc := range []struct {
		exit     int
		wantRC   int
		contains []string
		absent   []string
	}{
		{exit: 0, wantRC: 0, absent: []string{"BLOCKED", "COULD NOT CHECK"}},
		{exit: 1, wantRC: 1, contains: []string{"pre-push: BLOCKED", "sensitive-refs"}, absent: []string{"COULD NOT CHECK", versionHint}},
		{exit: 3, wantRC: 1, contains: []string{"pre-push: COULD NOT CHECK", "sensitive-refs"}, absent: []string{"BLOCKED", versionHint}},
		{exit: 2, wantRC: 1, contains: []string{"pre-push: COULD NOT CHECK", versionHint}, absent: []string{"BLOCKED"}},
	} {
		e := newBlockEnv(t)
		e.logStub(0, 0, tc.exit)
		errs, rc := e.runWithRefs("r\n")
		if rc != tc.wantRC {
			t.Errorf("exit %d: rc %d stderr %q; want rc %d", tc.exit, rc, errs, tc.wantRC)
		}
		assertStderr(t, tc.exit, errs, tc.contains, tc.absent)
	}
}

// assertStderr reports each of contains that errs lacks and each of absent that it holds.
func assertStderr(t *testing.T, exit int, errs string, contains, absent []string) {
	t.Helper()
	for _, s := range contains {
		if !strings.Contains(errs, s) {
			t.Errorf("exit %d: stderr %q lacks %q", exit, errs, s)
		}
	}
	for _, s := range absent {
		if strings.Contains(errs, s) {
			t.Errorf("exit %d: stderr %q holds %q", exit, errs, s)
		}
	}
}
