package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/secretscan"
	"github.com/CorneeldH/lighthouse/internal/sensitiverefs"
)

// srRepoName is the forge.repo of every test repository; its list file is srListFile.
const srRepoName = "example/widgets"

// srNotes and srNetFile are fixture files of the tests.
const (
	srNotes   = "notes.md"
	srNetFile = "docs/net.md"
)

// srName is the one name on the list of the tests; no output may ever hold it.
const srName = "Zyxcorp"

// srEnv is a committed repository with lighthouse.toml and a pattern config, the working
// directory of the test, and a host dir of its own; the list file is not written yet.
type srEnv struct {
	repo, hostDir string
}

func newSREnv(t *testing.T, files map[string]string) srEnv {
	t.Helper()
	repo := ckRepo(t)
	hostDir := t.TempDir()
	t.Setenv("LIGHTHOUSE_HOST_TOML", filepath.Join(hostDir, "host.toml"))
	t.Setenv("LIGHTHOUSE_SENSITIVE_REFS", "")
	all := map[string]string{
		"lighthouse.toml":      "[forge]\nkind = \"github\"\nrepo = \"" + srRepoName + "\"\n\n[project]\nlanguage = \"en\"\n",
		".sensitive-refs.toml": srPatterns,
	}
	for rel, content := range files {
		all[rel] = content
	}
	for rel, content := range all {
		srWrite(t, filepath.Join(repo, rel), content)
	}
	ckGit(t, repo, "add", ".")
	ckGit(t, repo, "commit", "-q", "-m", "fixture")
	return srEnv{repo: repo, hostDir: hostDir}
}

// srPatterns is a pattern config as the seed will hold: IPv4 and home paths, with the
// documentation range 192.0.2.x allowed.
const srPatterns = `title = "sensitive-refs test"

[[rules]]
id = "ipv4"
description = "IPv4 address"
regex = '''\b(?:\d{1,3}\.){3}\d{1,3}\b'''

[[rules.allowlists]]
regexes = ['''^192\.0\.2\.\d{1,3}$''']

[[rules]]
id = "home-path"
description = "Home directory path"
regex = '''/home/[a-z][a-z0-9_-]*'''
`

func srWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// list writes the list file of the test repository.
func (e srEnv) list(t *testing.T, content string) {
	t.Helper()
	srWrite(t, sensitiverefs.ListPath(e.hostDir, srRepoName), content)
}

// srReport is a gitleaks JSON report with one ipv4 finding on line 2. It is marshalled, not
// concatenated: the path may hold a backslash (a Windows path, the hostile TMPDIR of CI), and a
// symlinked TMPDIR is resolved.
func srReport(t *testing.T, file, secret string, withMatch bool) string {
	t.Helper()
	// gitleaks reports under the root it was given, and that is the symlink-free toplevel of git.
	dir, err := filepath.EvalSymlinks(filepath.Dir(file))
	if err != nil {
		t.Fatal(err)
	}
	file = filepath.Join(dir, filepath.Base(file))
	entry := map[string]any{"RuleID": "ipv4", "File": file, "StartLine": 2, "Secret": secret}
	if withMatch {
		entry["Match"] = secret
	}
	raw, err := json.Marshal([]any{entry})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// srFakeDeps is a gitleaks of the pinned version that writes report; git and the files are real.
func srFakeDeps(report string) sensitiverefs.Deps {
	d := sensitiverefs.DefaultDeps()
	d.LookGitleaks = func() (string, error) { return "/fake/gitleaks", nil }
	d.RunGitleaksVersion = func() (string, error) { return "v" + secretscan.GitleaksVersion + "\n", nil }
	d.RunGitleaks = func(argv []string) error {
		for i := range argv[:len(argv)-1] {
			if argv[i] == "--report-path" {
				return os.WriteFile(argv[i+1], []byte(report), 0o600)
			}
		}
		return nil
	}
	return d
}

// runSR runs `lighthouse sensitive-refs <args>` in-process with deps.
func runSR(t *testing.T, deps sensitiverefs.Deps, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.AddCommand(newSensitiveRefsCommandWith(deps))
	root.SetArgs(append([]string{"sensitive-refs"}, args...))
	code = execute(root, &errOut)
	return code, out.String(), errOut.String()
}

func wantSR(t *testing.T, code int, stdout, stderr string, wantCode int, wantOut string) {
	t.Helper()
	if code != wantCode || stdout != wantOut {
		t.Errorf("code %d stdout %q stderr %q; want %d and stdout %q", code, stdout, stderr, wantCode, wantOut)
	}
}

func TestCheck_PatternExit1(t *testing.T) {
	e := newSREnv(t, map[string]string{srNetFile: "intro\nserver\n"})
	e.list(t, "client: "+srName+"\n")
	report := srReport(t, filepath.Join(e.repo, "docs", "net.md"), "10.20.30.40", false)

	code, out, errOut := runSR(t, srFakeDeps(report), "check")

	wantSR(t, code, out, errOut, 1, "docs/net.md:2: ipv4\n")
	if strings.Contains(out+errOut, "10.20.30.40") {
		t.Errorf("output holds the value: %q %q", out, errOut)
	}
}

func TestCheck_NameExit1(t *testing.T) {
	e := newSREnv(t, map[string]string{srNotes: "a\nmet " + srName + " today\n"})
	e.list(t, "# names\nclient: "+srName+"\n")

	code, out, errOut := runSR(t, srFakeDeps("[]"), "check")

	wantSR(t, code, out, errOut, 1, "notes.md:2: client\n")
}

func TestCheck_ListMissingEmptyUnreadableExit3(t *testing.T) {
	for _, tc := range []struct {
		name string
		list func(t *testing.T, e srEnv)
	}{
		{"missing", func(*testing.T, srEnv) {}},
		{"empty", func(t *testing.T, e srEnv) { e.list(t, "# only a comment\n\n") }},
		{"unreadable", func(t *testing.T, e srEnv) { e.list(t, "client "+srName+"\n") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newSREnv(t, map[string]string{srNotes: srName + "\n"})
			tc.list(t, e)

			code, out, errOut := runSR(t, srFakeDeps("[]"), "check")

			wantSR(t, code, out, errOut, 3, "")
			if !strings.Contains(errOut, "COULD NOT CHECK") || strings.Contains(errOut, srName) {
				t.Errorf("stderr %q: want COULD NOT CHECK without the name", errOut)
			}
		})
	}
}

// Classification: the fork-PR case. CI has no list file and a fork gets no secret: the check
// must refuse, not pass.
func TestCheck_MissingSecretAndListIsExit3(t *testing.T) {
	newSREnv(t, map[string]string{srNotes: "clean\n"})

	code, out, errOut := runSR(t, srFakeDeps("[]"), "check")

	wantSR(t, code, out, errOut, 3, "")
	if !strings.Contains(errOut, "sensitive-refs: COULD NOT CHECK — ") || !strings.Contains(errOut, "LIGHTHOUSE_SENSITIVE_REFS") {
		t.Errorf("stderr %q: want COULD NOT CHECK naming the secret", errOut)
	}
}

func TestCheck_SecretWithoutListFileIsUsed(t *testing.T) {
	newSREnv(t, map[string]string{srNotes: srName + "\n"})
	t.Setenv("LIGHTHOUSE_SENSITIVE_REFS", "person: "+srName+"\n")

	code, out, errOut := runSR(t, srFakeDeps("[]"), "check")

	wantSR(t, code, out, errOut, 1, "notes.md:1: person\n")
}

func TestCheck_NoValueOnStdoutOrStderr(t *testing.T) {
	file := "clients/" + strings.ToLower(srName) + "/plan.md"
	e := newSREnv(t, map[string]string{file: "x\n" + srName + " and 10.1.2.3\n"})
	e.list(t, "client: "+srName+"\n")
	report := srReport(t, filepath.Join(e.repo, filepath.FromSlash(file)), "10.1.2.3", true)

	code, out, errOut := runSR(t, srFakeDeps(report), "check")

	wantSR(t, code, out, errOut, 1, "(path hidden):0: client\n(path hidden):2: client\n(path hidden):2: ipv4\n")
	for _, v := range []string{srName, strings.ToLower(srName), "10.1.2.3", "plan.md"} {
		if strings.Contains(out+errOut, v) {
			t.Errorf("output holds %q: stdout %q stderr %q", v, out, errOut)
		}
	}
}

// Classification: the check leaves no trace of a value in the state directory, where the level
// log and the telemetry sidecars live, also when the hit is in the file name. The test fails
// when the check starts to write a finding, a path or a line there.
func TestCheck_NoValueInStateDirOrTelemetry(t *testing.T) {
	file := "clients/" + strings.ToLower(srName) + "/plan.md"
	e := newSREnv(t, map[string]string{file: "x\n" + srName + " and 10.1.2.3\n"})
	e.list(t, "client: "+srName+"\n")
	state := t.TempDir()
	t.Setenv("LIGHTHOUSE_STATE_DIR", state)
	t.Setenv("LIGHTHOUSE_TELEMETRY_COLLECT", "off")
	report := srReport(t, filepath.Join(e.repo, filepath.FromSlash(file)), "10.1.2.3", true)

	code, out, errOut := runSR(t, srFakeDeps(report), "check")

	wantSR(t, code, out, errOut, 1, "(path hidden):0: client\n(path hidden):2: client\n(path hidden):2: ipv4\n")
	err := filepath.WalkDir(state, func(path string, d os.DirEntry, werr error) error {
		if werr != nil || d.IsDir() {
			return werr
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		for _, v := range []string{srName, strings.ToLower(srName), "10.1.2.3", "plan.md"} {
			if strings.Contains(path+string(data), v) {
				t.Errorf("state file %s holds %q", path, v)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCheck_ConfigMissingExit3(t *testing.T) {
	e := newSREnv(t, map[string]string{srNotes: "clean\n"})
	e.list(t, "client: "+srName+"\n")
	if err := os.Remove(filepath.Join(e.repo, ".sensitive-refs.toml")); err != nil {
		t.Fatal(err)
	}

	code, out, errOut := runSR(t, srFakeDeps("[]"), "check")

	wantSR(t, code, out, errOut, 3, "")
	if !strings.Contains(errOut, "COULD NOT CHECK — pattern config .sensitive-refs.toml not found") {
		t.Errorf("stderr %q", errOut)
	}
}

func TestCheck_IgnoreEntryForOwnRuleExit3(t *testing.T) {
	e := newSREnv(t, map[string]string{".gitleaksignore": srNotes + ":ipv4:1\n", srNotes: "clean\n"})
	e.list(t, "client: "+srName+"\n")

	code, out, errOut := runSR(t, srFakeDeps("[]"), "check")

	wantSR(t, code, out, errOut, 3, "")
	if !strings.Contains(errOut, "COULD NOT CHECK — .gitleaksignore line 1") {
		t.Errorf("stderr %q", errOut)
	}
}

func TestCheck_WrongGitleaksVersionExit3(t *testing.T) {
	e := newSREnv(t, map[string]string{srNotes: "clean\n"})
	e.list(t, "client: "+srName+"\n")
	deps := srFakeDeps("[]")
	deps.RunGitleaksVersion = func() (string, error) { return "v8.0.0\n", nil }

	code, out, errOut := runSR(t, deps, "check")

	wantSR(t, code, out, errOut, 3, "")
	if !strings.Contains(errOut, "COULD NOT CHECK") {
		t.Errorf("stderr %q", errOut)
	}
}

func TestCheck_RepoNotSetExit3(t *testing.T) {
	e := newSREnv(t, nil)
	srWrite(t, filepath.Join(e.repo, "lighthouse.toml"), "[project]\nlanguage = \"en\"\n")

	code, out, errOut := runSR(t, srFakeDeps("[]"), "check")

	wantSR(t, code, out, errOut, 3, "")
	if !strings.Contains(errOut, "COULD NOT CHECK — forge.repo") {
		t.Errorf("stderr %q", errOut)
	}
}

// Classification: [sensitive_refs] paths narrows the scan to its paths; a name outside them
// does not count.
func TestCheck_PathsLimitTheScan(t *testing.T) {
	e := newSREnv(t, map[string]string{"docs/a.md": srName + "\n", "other/b.md": srName + "\n"})
	srWrite(t, filepath.Join(e.repo, "lighthouse.toml"),
		"[forge]\nkind = \"github\"\nrepo = \""+srRepoName+"\"\n\n[project]\nlanguage = \"en\"\n\n[sensitive_refs]\npaths = [\"docs\"]\n")
	e.list(t, "client: "+srName+"\n")

	code, out, errOut := runSR(t, srFakeDeps("[]"), "check")

	wantSR(t, code, out, errOut, 1, "docs/a.md:1: client\n")
}

func TestCheck_StandOffDoesNothing(t *testing.T) {
	e := newSREnv(t, map[string]string{srNotes: srName + "\n"})
	srInstalled(t, e.repo, levels.StandOff)
	deps := srFakeDeps("[]")
	deps.LookGitleaks = func() (string, error) {
		t.Error("gitleaks was looked up while the stand is off")
		return "/fake/gitleaks", nil
	}

	// No list file and no secret: a run that did anything would be exit 3.
	code, out, errOut := runSR(t, deps, "check", "--pre-push")

	if code != 0 || out != "" || errOut != "" {
		t.Errorf("code %d stdout %q stderr %q; want 0 and nothing", code, out, errOut)
	}
}

func TestCheck_PrePushStandOnScans(t *testing.T) {
	e := newSREnv(t, map[string]string{srNotes: srName + "\n"})
	srInstalled(t, e.repo, levels.StandOn)
	e.list(t, "client: "+srName+"\n")

	code, out, errOut := runSR(t, srFakeDeps("[]"), "check", "--pre-push")

	wantSR(t, code, out, errOut, 1, "notes.md:1: client\n")
}

// Classification: without --pre-push the stand does not count; a call by hand or from CI scans.
func TestCheck_WithoutPrePushScansWhenOff(t *testing.T) {
	e := newSREnv(t, map[string]string{srNotes: srName + "\n"})
	srInstalled(t, e.repo, levels.StandOff)
	e.list(t, "client: "+srName+"\n")

	code, out, errOut := runSR(t, srFakeDeps("[]"), "check")

	wantSR(t, code, out, errOut, 1, "notes.md:1: client\n")
}

func srInstalled(t *testing.T, repo string, stand levels.Stand) {
	t.Helper()
	in := levels.Installed{Level: "light", Since: "2026-12-26T10:00:00Z",
		Components: map[string]levels.Stand{"sensitive-refs": stand}}
	srWrite(t, filepath.Join(repo, levels.InstalledPath), string(in.Marshal()))
}

func TestSensitiveRefsUsageIsExit3(t *testing.T) {
	newSREnv(t, nil)
	for _, args := range [][]string{{}, {"nope"}, {"check", "extra"}, {"check", "--bogus"}} {
		code, out, errOut := runSR(t, srFakeDeps("[]"), args...)
		if code != 3 || out != "" || !strings.Contains(errOut, "sensitive-refs: COULD NOT CHECK — ") {
			t.Errorf("%v: code %d stdout %q stderr %q; want 3 and COULD NOT CHECK", args, code, out, errOut)
		}
	}
}

// Classification: the hint for a missing list names its place with the home directory as ~,
// so no account name lands in a CI log or a transcript.
func TestCheck_ListHintShowsHomeAsTilde(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	newSREnv(t, map[string]string{srNotes: "clean\n"})
	t.Setenv("LIGHTHOUSE_HOST_TOML", filepath.Join(home, "cfg", "lighthouse", "host.toml"))

	code, _, errOut := runSR(t, srFakeDeps("[]"), "check")

	want := filepath.Join("~", "cfg", "lighthouse", "sensitive-refs", "example__widgets.txt")
	if code != 3 || !strings.Contains(errOut, want) || strings.Contains(errOut, home) {
		t.Errorf("code %d stderr %q: want %q without %q", code, errOut, want, home)
	}
}

// Classification: [sensitive_refs] paths that is not a list must refuse, not scan everything.
func TestCheck_PathsNotAListExit3(t *testing.T) {
	e := newSREnv(t, map[string]string{srNotes: "clean\n"})
	srWrite(t, filepath.Join(e.repo, "lighthouse.toml"),
		"[forge]\nkind = \"github\"\nrepo = \""+srRepoName+"\"\n\n[project]\nlanguage = \"en\"\n\n[sensitive_refs]\npaths = \"docs\"\n")
	e.list(t, "client: "+srName+"\n")

	code, out, errOut := runSR(t, srFakeDeps("[]"), "check")

	wantSR(t, code, out, errOut, 3, "")
}

// Classification: an empty [sensitive_refs] paths would pass `git ls-files --` no path and so
// scan everything; it must refuse instead.
func TestCheck_PathsEmptyExit3(t *testing.T) {
	e := newSREnv(t, map[string]string{srNotes: srName + "\n"})
	srWrite(t, filepath.Join(e.repo, "lighthouse.toml"),
		"[forge]\nkind = \"github\"\nrepo = \""+srRepoName+"\"\n\n[project]\nlanguage = \"en\"\n\n[sensitive_refs]\npaths = []\n")
	e.list(t, "client: "+srName+"\n")

	code, out, errOut := runSR(t, srFakeDeps("[]"), "check")

	wantSR(t, code, out, errOut, 3, "")
	if !strings.Contains(errOut, "COULD NOT CHECK") || !strings.Contains(errOut, "sensitive_refs.paths") {
		t.Errorf("stderr %q", errOut)
	}
}
