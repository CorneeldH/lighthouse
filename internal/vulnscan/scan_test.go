package vulnscan

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/packs"
	"github.com/CorneeldH/lighthouse/internal/stubbin"
)

func scanGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// repoWith commits files (path -> content) and returns the toplevel and the commit.
func repoWith(t *testing.T, files map[string]string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	scanGit(t, dir, "init", "-q")
	writeFiles(t, dir, files)
	scanGit(t, dir, "add", "-A")
	scanGit(t, dir, "commit", "-q", "-m", "x")
	return dir, scanGit(t, dir, "rev-parse", "HEAD")
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, c := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func goScope() Scope {
	return NewScope([]packs.VulnScanDecl{{Lockfiles: []string{"go.mod", "package-lock.json"}}}, nil)
}

// stubDeps puts an osv-scanner stub on disk; body is a shell script that sees the arguments.
func stubDeps(t *testing.T, body string) Deps {
	t.Helper()
	bin := stubbin.MakeScript(t, t.TempDir(), "osv-scanner", body)
	return Deps{
		LookPath: func(string) (string, error) { return bin, nil },
		Run:      DefaultDeps().Run,
	}
}

func oneLock(t *testing.T) (string, string) {
	return repoWith(t, map[string]string{"go.mod": "module a\n"})
}

func scan(t *testing.T, deps Deps, top, commit string, call bool) (Report, error) {
	t.Helper()
	return ScanTree(t.Context(), deps, top, commit, goScope(), call)
}

func TestScanTreeExit1IsFindings(t *testing.T) {
	top, c := oneLock(t)
	deps := stubDeps(t, `for a in "$@"; do case $a in --lockfile=*) L=${a#--lockfile=};; esac; done`+"\n"+
		`printf '{"results":[{"source":{"path":"%s"},"packages":[{"package":{"name":"p","version":"1","ecosystem":"Go"},"groups":[{"ids":["GO-1"]}]}]}]}' "$L"`+"\nexit 1\n")
	rep, err := scan(t, deps, top, c, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Findings) != 1 || rep.Findings[0].Lockfile != "go.mod" || rep.Findings[0].ID != "GO-1" {
		t.Fatalf("findings = %+v", rep.Findings)
	}
}

func TestScanTreeExit128IsEmpty(t *testing.T) {
	top, c := oneLock(t)
	rep, err := scan(t, stubDeps(t, "echo 'no packages' >&2\nexit 128\n"), top, c, true)
	if err != nil || len(rep.Findings) != 0 {
		t.Fatalf("rep=%+v err=%v", rep, err)
	}
}

func wantReason(t *testing.T, err error, reason string) {
	t.Helper()
	var cnc *CouldNotCheck
	if !errors.As(err, &cnc) || cnc.Reason != reason {
		t.Fatalf("err = %v, want CouldNotCheck %s", err, reason)
	}
}

func TestScanTreeExit129IsDatabaseUnreachable(t *testing.T) {
	top, c := oneLock(t)
	_, err := scan(t, stubDeps(t, "exit 129\n"), top, c, true)
	wantReason(t, err, ReasonDatabaseUnreachable)
}

func TestScanTreeOtherExitIsScanFailed(t *testing.T) {
	for _, code := range []string{"130", "2"} {
		top, c := oneLock(t)
		_, err := scan(t, stubDeps(t, "exit "+code+"\n"), top, c, true)
		wantReason(t, err, ReasonScanFailed)
	}
}

func TestScanTreeBadJSONIsScanFailed(t *testing.T) {
	top, c := oneLock(t)
	_, err := scan(t, stubDeps(t, "echo '{nope'\nexit 1\n"), top, c, true)
	wantReason(t, err, ReasonScanFailed)
	_, err = scan(t, stubDeps(t, "echo '{nope'\nexit 0\n"), top, c, true)
	wantReason(t, err, ReasonScanFailed)
}

const lockArg = `for a in "$@"; do case $a in --lockfile=*) L=${a#--lockfile=};; esac; done` + "\n"

func twoLocks(t *testing.T) (string, string) {
	return repoWith(t, map[string]string{"a/go.mod": "module a\n", "b/go.mod": "module b\n"})
}

func TestUnparsedLockfileIsCouldNotCheck(t *testing.T) {
	top, c := twoLocks(t)
	deps := stubDeps(t, lockArg+`case $L in */a/go.mod) printf '{"results":[{"source":{"path":"%s"},"packages":[{"package":{"name":"p","version":"1","ecosystem":"Go"},"groups":[{"ids":["GO-1"]}]}]}]}' "$L"; exit 1;; esac`+"\nexit 127\n")
	_, err := scan(t, deps, top, c, true)
	wantReason(t, err, ReasonLockfileUnread)
	var cnc *CouldNotCheck
	errors.As(err, &cnc)
	if !strings.Contains(cnc.Msg, "b/go.mod") || strings.Contains(cnc.Msg, "a/go.mod") {
		t.Fatalf("msg = %q", cnc.Msg)
	}
}

func TestCleanLockfileNextToVulnerableIsFine(t *testing.T) {
	top, c := twoLocks(t)
	deps := stubDeps(t, lockArg+`case $L in */b/go.mod) printf '{"results":[{"source":{"path":"%s"},"packages":[{"package":{"name":"p","version":"1","ecosystem":"Go"},"groups":[{"ids":["GO-2"]}]}]}]}' "$L"; exit 1;; esac`+"\necho '{\"results\":[]}'\nexit 0\n")
	rep, err := scan(t, deps, top, c, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Findings) != 1 || rep.Findings[0].Lockfile != "b/go.mod" {
		t.Fatalf("findings = %+v", rep.Findings)
	}
}

func logScript(log string) string {
	return `echo "$*" >> '` + log + `'` + "\n" + `echo '{"results":[]}'` + "\n"
}

func readLines(t *testing.T, p string) []string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestScanTreeRunsOncePerLockfile(t *testing.T) {
	top, c := twoLocks(t)
	log := filepath.Join(t.TempDir(), "log")
	if _, err := scan(t, stubDeps(t, logScript(log)), top, c, true); err != nil {
		t.Fatal(err)
	}
	lines := readLines(t, log)
	if len(lines) != 2 {
		t.Fatalf("calls = %v", lines)
	}
	for _, l := range lines {
		if strings.Count(l, "--lockfile=") != 1 {
			t.Fatalf("call %q lacks exactly one --lockfile", l)
		}
	}
	if lines[0] == lines[1] {
		t.Fatalf("both calls scan the same lockfile: %v", lines)
	}
}

func TestScanTreePassesEmptyConfig(t *testing.T) {
	top, c := oneLock(t)
	log := filepath.Join(t.TempDir(), "log")
	cfgCopy := filepath.Join(t.TempDir(), "cfg")
	body := logScript(log) + lockArg +
		`for a in "$@"; do case $a in --config=*) C=${a#--config=};; esac; done` + "\n" +
		`if [ -s "$C" ]; then echo nonempty > '` + cfgCopy + `'; else echo empty > '` + cfgCopy + `'; fi` + "\n"
	if _, err := scan(t, stubDeps(t, body), top, c, true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readLines(t, log)[0], "--config=") {
		t.Fatalf("no --config in %v", readLines(t, log))
	}
	if got := readLines(t, cfgCopy)[0]; got != "empty" {
		t.Fatalf("config file is %s, want empty", got)
	}
}

func TestRepoOSVConfigDoesNotFilter(t *testing.T) {
	top, c := repoWith(t, map[string]string{"go.mod": "module a\n", "osv-scanner.toml": "[[IgnoredVulns]]\nid = \"GO-1\"\n"})
	// Stub imitates osv-scanner: it ignores the advisory only when it reads the repo config.
	body := lockArg + `for a in "$@"; do case $a in --config=*) C=${a#--config=};; esac; done` + "\n" +
		`if grep -q GO-1 "$C" 2>/dev/null; then echo '{"results":[]}'; exit 0; fi` + "\n" +
		`printf '{"results":[{"source":{"path":"%s"},"packages":[{"package":{"name":"p","version":"1","ecosystem":"Go"},"groups":[{"ids":["GO-1"]}]}]}]}' "$L"; exit 1` + "\n"
	rep, err := scan(t, stubDeps(t, body), top, c, true)
	if err != nil || len(rep.Findings) != 1 {
		t.Fatalf("rep=%+v err=%v", rep, err)
	}
}

func TestScanUsesPushedTipNotWorktree(t *testing.T) {
	top, c := repoWith(t, map[string]string{"go.mod": "module committed\n"})
	writeFiles(t, top, map[string]string{"go.mod": "module worktree\n"})
	seen := filepath.Join(t.TempDir(), "seen")
	body := lockArg + `cat "$L" > '` + seen + `'` + "\n" + `echo '{"results":[]}'` + "\n"
	if _, err := scan(t, stubDeps(t, body), top, c, true); err != nil {
		t.Fatal(err)
	}
	if got := readLines(t, seen)[0]; got != "module committed" {
		t.Fatalf("scanner saw %q", got)
	}
}

func TestScanTreeWithoutCallAnalysisPassesNoCallFlag(t *testing.T) {
	for _, call := range []bool{false, true} {
		top, c := oneLock(t)
		log := filepath.Join(t.TempDir(), "log")
		if _, err := scan(t, stubDeps(t, logScript(log)), top, c, call); err != nil {
			t.Fatal(err)
		}
		line := readLines(t, log)[0]
		on := strings.Contains(line, " --call-analysis=go")
		off := strings.Contains(line, "--no-call-analysis=go")
		if on != call || off == call {
			t.Fatalf("callAnalysis=%v but args are %q", call, line)
		}
	}
}

func TestScanTreeWithoutCallAnalysisOnlyExtractsLockfiles(t *testing.T) {
	top, c := repoWith(t, map[string]string{"go.mod": "module a\n", "main.go": "package a\n"})
	for call, want := range map[bool]string{false: "absent", true: "present"} {
		seen := filepath.Join(t.TempDir(), "seen")
		body := lockArg + `if [ -e "$(dirname "$L")/main.go" ]; then echo present; else echo absent; fi > '` + seen + `'` + "\necho '{\"results\":[]}'\n"
		if _, err := scan(t, stubDeps(t, body), top, c, call); err != nil {
			t.Fatal(err)
		}
		if got := readLines(t, seen)[0]; got != want {
			t.Fatalf("callAnalysis=%v: main.go %s, want %s", call, got, want)
		}
	}
}

func TestScanTreeCleansTempDirs(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	top, c := oneLock(t)
	for _, body := range []string{"echo '{\"results\":[]}'\n", "exit 130\n"} {
		_, _ = scan(t, stubDeps(t, body), top, c, true)
		if ents, _ := os.ReadDir(tmp); len(ents) != 0 {
			t.Fatalf("temp dir left behind: %v", ents)
		}
	}
}

func TestScanTreeCancelled(t *testing.T) {
	top, c := oneLock(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := ScanTree(ctx, stubDeps(t, "sleep 5\n"), top, c, goScope(), true)
	if err == nil {
		t.Fatal("want an error on a cancelled context")
	}
	wantReason(t, err, ReasonScanFailed)
}

func TestLockfilesFiltersByScope(t *testing.T) {
	top, c := repoWith(t, map[string]string{"go.mod": "x", "a/package-lock.json": "{}", "main.go": "x", "testdata/go.mod": "x"})
	got, err := Lockfiles(top, c, goScope())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "a/package-lock.json,go.mod" {
		t.Fatalf("lockfiles = %v", got)
	}
}

func TestCheckScannerMissingAndWrongVersion(t *testing.T) {
	missing := Deps{LookPath: func(string) (string, error) { return "", errors.New("not found") }}
	wantReason(t, CheckScanner(missing), ReasonNoScanner)

	run := func(out string) Deps {
		return Deps{
			LookPath: func(string) (string, error) { return "/x/osv-scanner", nil },
			Run: func(_ context.Context, _ string, _ []string, _ string) ([]byte, int, error) {
				return []byte(out), 0, nil
			},
		}
	}
	wantReason(t, CheckScanner(run("osv-scanner version: 2.0.0\n")), ReasonWrongVersion)
	if err := CheckScanner(run("osv-scanner version: " + OSVScannerVersion + "\ncommit: x\n")); err != nil {
		t.Fatal(err)
	}
}

// Classification: a path-traversal guard; the surface is the error and the file system. It fails
// when an archive entry whose name leaves dest (a `..` segment, an absolute path) is written
// anyway: then a crafted archive writes outside the temporary directory.
func TestWriteEntryRefusesNonLocalNames(t *testing.T) {
	for _, name := range []string{"../escape.txt", "a/../../escape.txt", "/abs/escape.txt"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			dest := filepath.Join(root, "dest")
			var buf bytes.Buffer
			tw := tar.NewWriter(&buf)
			if err := tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: 1}); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write([]byte("x")); err != nil {
				t.Fatal(err)
			}
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			tr := tar.NewReader(&buf)
			hdr, err := tr.Next()
			if err != nil {
				t.Fatal(err)
			}

			err = writeEntry(tr, hdr, dest)

			if err == nil || !strings.Contains(err.Error(), "leaves the target directory") {
				t.Errorf("writeEntry(%q) = %v, want a refusal", name, err)
			}
			if _, statErr := os.Stat(filepath.Join(root, "escape.txt")); statErr == nil {
				t.Errorf("writeEntry(%q) wrote outside dest", name)
			}
		})
	}
}

// A name that is local but carries `..` inside a segment is an ordinary file.
func TestWriteEntryKeepsDotsInsideASegment(t *testing.T) {
	dest := t.TempDir()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "web/a..b.lock", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(&buf)
	hdr, err := tr.Next()
	if err != nil {
		t.Fatal(err)
	}

	if err := writeEntry(tr, hdr, dest); err != nil {
		t.Fatalf("writeEntry: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "web", "a..b.lock")); err != nil {
		t.Errorf("file not written: %v", err)
	}
}
