package sensitiverefs

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/secretscan"
)

// fakeScan is a repository in a temp dir plus fake Deps: the fake gitleaks writes report to
// the --report-path it is given, and ListFiles returns tracked.
type fakeScan struct {
	root    string
	cfg     string
	report  string
	tracked []string
	argv    []string
	ran     bool
}

func newFakeScan(t *testing.T, files map[string]string) *fakeScan {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		writeFile(t, filepath.Join(root, rel), content)
	}
	cfg := filepath.Join(root, ".sensitive-refs.toml")
	writeFile(t, cfg, "# patterns\n")
	s := &fakeScan{root: root, cfg: cfg, report: "[]"}
	for rel := range files {
		s.tracked = append(s.tracked, rel)
	}
	return s
}

// reportFor renders a one-finding gitleaks report; json.Marshal escapes the backslashes of a Windows path.
func reportFor(t *testing.T, rule, file string) string {
	t.Helper()
	b, err := json.Marshal([]map[string]any{{"RuleID": rule, "File": file, "StartLine": 1}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// outsideRoot is an absolute path on the platform that lies under no temp root: "/x" is relative on Windows.
func outsideRoot(parts ...string) string {
	return filepath.Join(append([]string{filepath.VolumeName(os.TempDir()) + string(filepath.Separator)}, parts...)...)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func argValue(argv []string, flag string) string {
	for i := range argv[:len(argv)-1] {
		if argv[i] == flag {
			return argv[i+1]
		}
	}
	return ""
}

func (s *fakeScan) deps() Deps {
	return Deps{
		LookGitleaks:       func() (string, error) { return "/bin/gitleaks", nil },
		RunGitleaksVersion: func() (string, error) { return "v" + secretscan.GitleaksVersion + "\n", nil },
		RunGitleaks: func(argv []string) error {
			s.ran, s.argv = true, argv
			return os.WriteFile(argValue(argv, "--report-path"), []byte(s.report), 0o600)
		},
		ListFiles: func(string, []string) ([]string, error) { return s.tracked, nil },
		ReadFile:  os.ReadFile,
	}
}

func (s *fakeScan) check(t *testing.T, names []Name) []Finding {
	t.Helper()
	got, err := Check(s.deps(), s.root, s.cfg, nil, names)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return got
}

func strs(fs []Finding) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.String()
	}
	return out
}

func wantFindings(t *testing.T, got []Finding, want ...string) {
	t.Helper()
	g := strs(got)
	if strings.Join(g, "\n") != strings.Join(want, "\n") {
		t.Errorf("findings:\n got %q\nwant %q", g, want)
	}
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com",
		"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestCheck_PatternHitInCommittedFile(t *testing.T) {
	s := newFakeScan(t, map[string]string{"docs/a.txt": "one\nhost 10.1.2.3\n"})
	gitRun(t, s.root, "init", "-q")
	gitRun(t, s.root, "add", "docs/a.txt")
	gitRun(t, s.root, "commit", "-q", "-m", "a")
	s.report = `[{"RuleID":"ipv4","File":"docs/a.txt","StartLine":2,"Secret":"10.1.2.3","Match":"host 10.1.2.3"}]`
	d := s.deps()
	d.ListFiles = DefaultDeps().ListFiles
	got, err := Check(d, s.root, s.cfg, []string{"."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantFindings(t, got, "docs/a.txt:2: ipv4")
	for _, want := range []string{"dir", s.root, "--config", s.cfg, "--no-banner", "--gitleaks-ignore-path", "--report-format", "json", "--exit-code", "1"} {
		if !containsStr(s.argv, want) {
			t.Errorf("argv %q lacks %q", s.argv, want)
		}
	}
}

func containsStr(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func TestCheck_AbsoluteReportPathMatchesTracked(t *testing.T) {
	s := newFakeScan(t, oneFile())
	s.report = reportFor(t, "ipv4", filepath.Join(s.root, "a.txt"))
	wantFindings(t, s.check(t, nil), "a.txt:1: ipv4")
}

func TestCheck_ReportPathOutsideRootIsError(t *testing.T) {
	s := newFakeScan(t, oneFile())
	s.report = reportFor(t, "ipv4", outsideRoot("elsewhere", "a.txt"))
	if _, err := Check(s.deps(), s.root, s.cfg, nil, nil); err == nil {
		t.Error("a report path outside root must be an error")
	}
}

func TestCheck_HomePathIsHit(t *testing.T) {
	s := newFakeScan(t, map[string]string{"notes.md": "see /home/someone/x\n"})
	s.report = `[{"RuleID":"home-path","File":"notes.md","StartLine":1}]`
	wantFindings(t, s.check(t, nil), "notes.md:1: home-path")
}

func TestCheck_UntrackedFindingsDropped(t *testing.T) {
	s := newFakeScan(t, map[string]string{"a.txt": "x\n", "b.txt": "Zyxcorp\n"})
	s.tracked = []string{"a.txt"}
	s.report = `[{"RuleID":"ipv4","File":"b.txt","StartLine":1},{"RuleID":"ipv4","File":"a.txt","StartLine":1}]`
	wantFindings(t, s.check(t, []Name{{"client", "Zyxcorp"}}), "a.txt:1: ipv4")
}

func TestCheck_NameInContentAndInFilename(t *testing.T) {
	s := newFakeScan(t, map[string]string{
		"notes.md":           "line\nmet zyxcorp today\n",
		"clients/Zyxcorp.md": "nothing here\n",
	})
	wantFindings(t, s.check(t, []Name{{"client", "Zyxcorp"}}),
		"(path hidden):0: client", "notes.md:2: client")
	for _, f := range s.check(t, []Name{{"client", "Zyxcorp"}}) {
		if f.Path == "clients/Zyxcorp.md" && !f.PathHidden {
			t.Errorf("filename hit must hide the path: %+v", f)
		}
	}
}

func TestCheck_NameInDirectoryHidesPathForAllFindings(t *testing.T) {
	s := newFakeScan(t, map[string]string{"zyxcorp/plan.md": "a\nZyxcorp again\n"})
	s.report = `[{"RuleID":"ipv4","File":"zyxcorp/plan.md","StartLine":1}]`
	got := s.check(t, []Name{{"client", "Zyxcorp"}})
	wantFindings(t, got, "(path hidden):0: client", "(path hidden):1: ipv4", "(path hidden):2: client")
	for _, line := range strs(got) {
		if strings.Contains(strings.ToLower(line), "zyxcorp") {
			t.Errorf("output holds the name: %q", line)
		}
	}
}

func TestCheck_EmptyNameValueIsError(t *testing.T) {
	s := newFakeScan(t, oneFile())
	if _, err := Check(s.deps(), s.root, s.cfg, nil, []Name{{"client", ""}}); err == nil {
		t.Error("an empty name value must be an error, not a match on every boundary")
	}
}

// TestCheck_ConfigMissingExit3 keeps the plan's name: Check returns an error, which the CLI
// (Task 3) turns into exit 3.
func TestCheck_ConfigMissingExit3(t *testing.T) {
	s := newFakeScan(t, oneFile())
	if err := os.Remove(s.cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(s.deps(), s.root, s.cfg, nil, nil); err == nil {
		t.Error("missing config must be an error")
	}
	if s.ran {
		t.Error("gitleaks ran without a config")
	}
}

func TestCheck_ReportMissingOrNotJSONArrayIsError(t *testing.T) {
	for _, report := range []string{"", "null", `{"a":1}`, "not json"} {
		s := newFakeScan(t, oneFile())
		s.report = report
		if _, err := Check(s.deps(), s.root, s.cfg, nil, nil); err == nil {
			t.Errorf("report %q: want error", report)
		}
	}
	s := newFakeScan(t, oneFile())
	d := s.deps()
	d.RunGitleaks = func([]string) error { return nil }
	if _, err := Check(d, s.root, s.cfg, nil, nil); err == nil {
		t.Error("missing report: want error")
	}
}

func TestCheck_GitleaksFailureIsError(t *testing.T) {
	s := newFakeScan(t, oneFile())
	d := s.deps()
	d.RunGitleaks = func([]string) error { return errors.New("exit status 2") }
	if _, err := Check(d, s.root, s.cfg, nil, nil); err == nil {
		t.Error("gitleaks failure: want error")
	}
}

func TestCheck_WrongGitleaksVersionIsError(t *testing.T) {
	cases := map[string]func(*Deps){
		"wrong version": func(d *Deps) { d.RunGitleaksVersion = func() (string, error) { return "8.0.0", nil } },
		"version fails": func(d *Deps) { d.RunGitleaksVersion = func() (string, error) { return "", errors.New("boom") } },
		"not installed": func(d *Deps) { d.LookGitleaks = func() (string, error) { return "", exec.ErrNotFound } },
	}
	for name, mutate := range cases {
		s := newFakeScan(t, oneFile())
		d := s.deps()
		mutate(&d)
		if _, err := Check(d, s.root, s.cfg, nil, nil); err == nil {
			t.Errorf("%s: want error", name)
		}
		if s.ran {
			t.Errorf("%s: gitleaks scanned anyway", name)
		}
	}
}

func TestCheck_OutputNeverHoldsValue(t *testing.T) {
	const secret = "Zyxcorp"
	files := map[string]string{"Zyxcorp/a.txt": "Zyxcorp here\n", "b.txt": "and zyxcorp\n"}
	var outputs []string
	s := newFakeScan(t, files)
	s.report = `[{"RuleID":"ipv4","File":"Zyxcorp/a.txt","StartLine":1,"Secret":"Zyxcorp","Match":"Zyxcorp here"}]`
	outputs = append(outputs, strs(s.check(t, []Name{{"client", secret}}))...)
	for i, mutate := range failingDeps(t, secret) {
		s := newFakeScan(t, files)
		d := s.deps()
		mutate(&d)
		_, err := Check(d, s.root, s.cfg, nil, []Name{{"client", secret}})
		if err == nil {
			t.Errorf("failing deps %d: want an error", i)
			continue
		}
		outputs = append(outputs, err.Error())
	}
	for _, out := range outputs {
		if strings.Contains(strings.ToLower(out), strings.ToLower(secret)) {
			t.Errorf("output holds the value: %q", out)
		}
	}
}

// failingDeps are Deps changes that make Check fail on a path or error text that holds secret.
func failingDeps(t *testing.T, secret string) []func(*Deps) {
	return []func(*Deps){
		func(d *Deps) {
			d.ReadFile = func(p string) ([]byte, error) { return nil, &os.PathError{Op: "open", Path: p, Err: os.ErrPermission} }
		},
		func(d *Deps) {
			d.RunGitleaks = func(argv []string) error {
				return os.WriteFile(argValue(argv, "--report-path"), []byte(reportFor(t, "x", outsideRoot(secret, "a"))), 0o600)
			}
		},
		func(d *Deps) {
			d.ListFiles = func(string, []string) ([]string, error) { return nil, errors.New("exit status 128") }
		},
		func(d *Deps) {
			d.RunGitleaks = func(argv []string) error {
				return os.WriteFile(argValue(argv, "--report-path"), []byte(secret), 0o600)
			}
		},
	}
}

// captureStdio points os.Stdout and os.Stderr at a temp file while fn runs and returns what landed there.
func captureStdio(t *testing.T, fn func()) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stdio")
	if err != nil {
		t.Fatal(err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = f, f
	fn()
	os.Stdout, os.Stderr = oldOut, oldErr
	_ = f.Close()
	raw, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestCheck_GitleaksStderrDiscarded keeps the plan's name: it runs the default RunGitleaks that
// Check uses, with a stand-in command, and asserts that nothing reaches stdout or stderr.
func TestCheck_GitleaksStderrDiscarded(t *testing.T) {
	run := DefaultDeps().RunGitleaks
	var err error
	out := captureStdio(t, func() { err = run([]string{"sh", "-c", "echo leaked; echo leaked >&2; exit 1"}) })
	if err != nil {
		t.Errorf("exit 1 (findings) must be ok: %v", err)
	}
	if out != "" {
		t.Errorf("gitleaks output passed through: %q", out)
	}
}

func TestDefaultRunGitleaks_ExitCodes(t *testing.T) {
	run := DefaultDeps().RunGitleaks
	if err := run([]string{"sh", "-c", "exit 0"}); err != nil {
		t.Errorf("exit 0: %v", err)
	}
	err := run([]string{"sh", "-c", "echo leaked >&2; exit 2"})
	if err == nil || strings.Contains(err.Error(), "leaked") {
		t.Errorf("exit 2: want an error without the output, got %v", err)
	}
}

// oneFile is a repository with one clean tracked file, a.txt.
func oneFile() map[string]string { return map[string]string{"a.txt": "x\n"} }

func TestCheck_PathHidingIsSubstring(t *testing.T) {
	cases := []string{"docs/zyxcorp_contract.md", "ZyxcorpReport.md", "my-ZYXCORPs/notes.md"}
	for _, rel := range cases {
		s := newFakeScan(t, map[string]string{rel: "host\n"})
		s.report = `[{"RuleID":"ipv4","File":"` + rel + `","StartLine":1}]`
		got := s.check(t, []Name{{"client", "Zyxcorp"}})
		wantFindings(t, got, "(path hidden):0: client", "(path hidden):1: ipv4")
		for _, f := range got {
			if !f.PathHidden {
				t.Errorf("%s: finding not hidden: %+v", rel, f)
			}
		}
	}
}

func TestCheck_ContentMatchStaysWholeWord(t *testing.T) {
	s := newFakeScan(t, map[string]string{"memo.md": "zyxcorp_contract and ZyxcorpReport\n"})
	wantFindings(t, s.check(t, []Name{{"client", "Zyxcorp"}}))
}

func TestCheck_IgnoreEntryForOwnRuleIsError(t *testing.T) {
	s := newFakeScan(t, map[string]string{"c.txt": "x\n", "zyxcorp.md": "y\n"})
	writeFile(t, s.cfg, "[[rules]]\nid = \"ipv4\"\nregex = \"x\"\n")
	writeFile(t, filepath.Join(s.root, ".gitleaksignore"), "# keep\nother:generic-api-key:1\nzyxcorp.md:ipv4:1\n")
	_, err := Check(s.deps(), s.root, s.cfg, nil, []Name{{"client", "Zyxcorp"}})
	if err == nil || !strings.Contains(err.Error(), "line 3") || strings.Contains(strings.ToLower(err.Error()), "zyxcorp") {
		t.Errorf("want an error naming line 3 without the name, got %v", err)
	}
	if s.ran {
		t.Error("gitleaks ran despite the ignore entry")
	}
}

func TestCheck_ConfigNotTOMLIsError(t *testing.T) {
	s := newFakeScan(t, oneFile())
	writeFile(t, s.cfg, "[[rules]\nid = 192.0.2.1\n")
	_, err := Check(s.deps(), s.root, s.cfg, nil, nil)
	if err == nil || strings.Contains(err.Error(), "192.0.2.1") {
		t.Errorf("want an error without the config text, got %v", err)
	}
}

// A gitlink (submodule) is tracked but is a directory, or absent, in the worktree; the
// content check skips it without an error.
func TestCheck_GitlinkIsSkipped(t *testing.T) {
	for _, withDir := range []bool{true, false} {
		s := newFakeScan(t, map[string]string{"readme.md": "plain\n"})
		gitRun(t, s.root, "init", "-q")
		gitRun(t, s.root, "add", "readme.md")
		gitRun(t, s.root, "commit", "-q", "-m", "a")
		gitRun(t, s.root, "update-index", "--add", "--cacheinfo", "160000,"+headSHA(t, s.root)+",sub")
		if withDir {
			if err := os.Mkdir(filepath.Join(s.root, "sub"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if files, err := DefaultDeps().ListFiles(s.root, nil); err != nil || !containsStr(files, "sub") {
			t.Fatalf("the gitlink is not tracked: %q, %v", files, err)
		}
		d := s.deps()
		d.ListFiles = DefaultDeps().ListFiles
		got, err := Check(d, s.root, s.cfg, nil, []Name{{"client", "Zyxcorp"}})
		if err != nil {
			t.Fatalf("dir %v: %v", withDir, err)
		}
		wantFindings(t, got)
	}
}

func headSHA(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// Two identical hits on one line, from a duplicate list entry and a duplicate report entry,
// give one finding each.
func TestCheck_IdenticalFindingsDeduped(t *testing.T) {
	s := newFakeScan(t, map[string]string{"memo.txt": "met zyxcorp\n"})
	s.report = `[{"RuleID":"ipv4","File":"memo.txt","StartLine":1},{"RuleID":"ipv4","File":"memo.txt","StartLine":1}]`
	got := s.check(t, []Name{{"client", "Zyxcorp"}, {"client", "zyxcorp"}})
	wantFindings(t, got, "memo.txt:1: client", "memo.txt:1: ipv4")
}
