package coconut_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const skillComp = "skill:start-issue"

var installedAt = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

// machine isolates HOME, the git config and the state directory; it returns the temp base.
func machine(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	if real, err := filepath.EvalSymlinks(base); err == nil {
		base = real
	}
	t.Setenv("HOME", filepath.Join(base, "home"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return base
}

func git(t *testing.T, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)
	if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// installedRepo is a git repo at dir with one commit and the skill start-issue installed on.
func installedRepo(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, "-C", dir, "init", "-q")
	git(t, "-C", dir, "commit", "-q", "--allow-empty", "-m", "init")
	t.Setenv("LIGHTHOUSE_REPO_ROOT", dir)
	in := &levels.Installed{
		Level: "light", Since: installedAt.Format(time.RFC3339),
		Components: map[string]levels.Stand{skillComp: levels.StandOn},
	}
	p := filepath.Join(dir, levels.InstalledPath)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, in.Marshal(), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// session writes a transcript in dir with one turn per stamp that loads lighthouse-start-issue.
func session(t *testing.T, dir string, stamps ...string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var body string
	for _, s := range stamps {
		body += `{"type":"user","timestamp":"` + s + `","message":{"content":"go"}}` + "\n" +
			`{"type":"assistant","timestamp":"` + s + `","message":{"content":[{"type":"tool_use","name":"Skill","input":{"skill":"lighthouse-start-issue"}}]}}` + "\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// projectDir is the Claude Code project directory of path under the test HOME.
func projectDir(path string) string {
	return filepath.Join(os.Getenv("HOME"), ".claude", "projects", nonAlnum.ReplaceAllString(path, "-"))
}

func build(t *testing.T, root string, opts coconut.Options) coconut.Report {
	t.Helper()
	r, err := coconut.Build(root, opts, now)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Class: io/filesystem. At risk: a missing transcript directory failing the audit, or the skill
// shown as measured.
func TestBuildMissingTranscriptDir(t *testing.T) {
	base := machine(t)
	root := installedRepo(t, filepath.Join(base, "code", "repo"))
	r := build(t, root, coconut.Options{TranscriptDir: filepath.Join(base, "absent")})
	p := part(t, r, skillComp)
	if got, want := unmeasured(t, p.Ran), "no transcript directory on this machine"; got != want {
		t.Errorf("ran reason = %q, want %q", got, want)
	}
}

// Class: io/filesystem. At risk: an unreadable transcript directory shown as "no transcript
// directory" instead of failing the audit.
func TestBuildReturnsUnreadableTranscriptDirError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a directory without permissions")
	}
	base := machine(t)
	root := installedRepo(t, filepath.Join(base, "code", "repo"))
	dir := filepath.Join(base, "transcripts")
	session(t, dir, "2026-12-10T10:00:00Z")
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	_, err := coconut.Build(root, coconut.Options{TranscriptDir: dir}, now)
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("err = %v, want a permission error", err)
	}
}

// Class: io/filesystem. At risk: loads before the period counted, or the install date ignored
// when no since is given.
func TestBuildPassesSinceToTranscripts(t *testing.T) {
	cases := []struct {
		name  string
		since time.Time
		want  int
	}{
		{"since given", time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC), 2},
		{"no since counts from the install", time.Time{}, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := machine(t)
			root := installedRepo(t, filepath.Join(base, "code", "repo"))
			dir := filepath.Join(base, "transcripts")
			session(t, dir, "2026-10-20T10:00:00Z", "2026-11-15T10:00:00Z", "2026-12-05T08:00:00Z", "2026-12-10T10:00:00Z")
			r := build(t, root, coconut.Options{Since: tc.since, TranscriptDir: dir})
			if got := value(t, part(t, r, skillComp).Ran); got != tc.want {
				t.Errorf("ran = %d, want %d", got, tc.want)
			}
		})
	}
}

// Class: io/filesystem. At risk: sessions of removed worktrees lost, or another project counted.
func TestBuildReadsRemovedWorktreeTranscriptDirs(t *testing.T) {
	base := machine(t)
	root := installedRepo(t, filepath.Join(base, "code", "repo"))
	git(t, "-C", root, "worktree", "add", "-q", filepath.Join(base, "forge", "repo", "wt-live"))
	stamp := "2026-12-10T10:00:00Z"
	session(t, projectDir(root), stamp)
	session(t, projectDir(filepath.Join(root, ".claude", "worktrees", "gone")), stamp)
	session(t, projectDir(filepath.Join(base, "forge", "repo", "wt-gone")), stamp)
	session(t, projectDir(filepath.Join(base, "elsewhere", "project")), stamp)
	r := build(t, root, coconut.Options{})
	if got := value(t, part(t, r, skillComp).Ran); got != 3 {
		t.Errorf("ran = %d, want 3 (main, removed default-root worktree, removed forge worktree)", got)
	}
}

// Class: io/filesystem. At risk: a worktree next to the main checkout turning its parent into a
// prefix that counts every sibling repo.
func TestBuildSkipsSiblingRepoDirs(t *testing.T) {
	base := machine(t)
	root := installedRepo(t, filepath.Join(base, "code", "repo"))
	git(t, "-C", root, "worktree", "add", "-q", filepath.Join(base, "code", "side"))
	stamp := "2026-12-10T10:00:00Z"
	session(t, projectDir(root), stamp)
	session(t, projectDir(filepath.Join(base, "code", "other")), stamp)
	r := build(t, root, coconut.Options{})
	if got := value(t, part(t, r, skillComp).Ran); got != 1 {
		t.Errorf("ran = %d, want 1 (only the main checkout)", got)
	}
}

// stubForge is a forge that only lists merged PRs.
type stubForge struct {
	forge.Forge
	prs []forge.PRSummary
	err error
	got [2]time.Time
}

func (s *stubForge) MergedPRs(_ context.Context, since, until time.Time) ([]forge.PRSummary, error) {
	s.got = [2]time.Time{since, until}
	return s.prs, s.err
}
func (s *stubForge) Kind() string { return "gitlab" }

func sectionParts(rep coconut.Report) []coconut.Part {
	var out []coconut.Part
	for _, p := range rep.Parts {
		if p.Kind == coconut.KindSection {
			out = append(out, p)
		}
	}
	return out
}

// buildSections runs Build in a fresh installed repo with opts and returns its section parts; path
// sets up PATH once the repo exists (git is needed for that).
func buildSections(t *testing.T, opts coconut.Options, path func()) []coconut.Part {
	t.Helper()
	base := machine(t)
	root := installedRepo(t, filepath.Join(base, "repo"))
	opts.TranscriptDir = t.TempDir()
	path()
	rep, err := coconut.Build(root, opts, installedAt.AddDate(0, 0, 40))
	if err != nil {
		t.Fatal(err)
	}
	parts := sectionParts(rep)
	if len(parts) != 3 {
		t.Fatalf("got %d section parts, want 3", len(parts))
	}
	return parts
}

func wantAllUnmeasured(t *testing.T, parts []coconut.Part, reason string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(p.Ran.Unmeasured, reason) {
			t.Errorf("%s ran = %+v, want unmeasured containing %q", p.Name, p.Ran, reason)
		}
	}
}

// failingCodex is a path setup that puts a fake codex running script (a failing one) on PATH.
func failingCodex(t *testing.T, script string) func() {
	return func() { fakeCodex(t, script) }
}

func TestBuildSectionsNoForge(t *testing.T) {
	wantAllUnmeasured(t, buildSections(t, coconut.Options{}, func() { t.Setenv("PATH", t.TempDir()) }), "no forge access")
}

func TestBuildSectionsNoCodex(t *testing.T) {
	wantAllUnmeasured(t, buildSections(t, coconut.Options{Forge: &stubForge{}}, func() { t.Setenv("PATH", t.TempDir()) }), "codex")
}

func TestBuildSectionsForgeUnsupported(t *testing.T) {
	f := &stubForge{err: forge.ErrReportUnsupported}
	wantAllUnmeasured(t, buildSections(t, coconut.Options{Forge: f}, failingCodex(t, "exit 1\n")), "not supported on this forge")
}

func TestBuildSectionsForgeError(t *testing.T) {
	f := &stubForge{err: errors.New("boom")}
	wantAllUnmeasured(t, buildSections(t, coconut.Options{Forge: f}, failingCodex(t, "exit 1\n")), "boom")
}

// At risk: a search from the install that grows past 1000 results and fails for good.
func TestBuildSectionsWindowIsAQuarter(t *testing.T) {
	base := machine(t)
	root := installedRepo(t, filepath.Join(base, "repo"))
	fakeCodex(t, "exit 1\n")
	sf := &stubForge{}
	now := installedAt.AddDate(0, 0, 400)
	if _, err := coconut.Build(root, coconut.Options{TranscriptDir: t.TempDir(), Forge: sf}, now); err != nil {
		t.Fatal(err)
	}
	if want := now.AddDate(0, 0, -92); !sf.got[0].Equal(want) {
		t.Errorf("MergedPRs since = %v, want %v (92 days back)", sf.got[0], want)
	}
}

func TestBuildSectionsSinceIsInstallTime(t *testing.T) {
	base := machine(t)
	root := installedRepo(t, filepath.Join(base, "repo"))
	fakeCodex(t, "exit 1\n")
	sf := &stubForge{}
	now := installedAt.AddDate(0, 0, 40)
	if _, err := coconut.Build(root, coconut.Options{TranscriptDir: t.TempDir(), Forge: sf}, now); err != nil {
		t.Fatal(err)
	}
	if !sf.got[0].Equal(installedAt) || !sf.got[1].Equal(now) {
		t.Errorf("MergedPRs(%v, %v), want (%v, %v)", sf.got[0], sf.got[1], installedAt, now)
	}
}

// historyRepo is an installed repo with an origin, its history database under the test state
// directory, and rows written through the store under coconut.RepoKey, as the recorder does.
func historyRepo(t *testing.T) (root, key string) {
	t.Helper()
	base := machine(t)
	root = installedRepo(t, filepath.Join(base, "repo"))
	git(t, "-C", root, "remote", "add", "origin", "git@github.com:Acme/widgets.git")
	return root, coconut.RepoKey(context.Background(), root)
}

func writeRuns(t *testing.T, key string, runs ...gateRun) {
	t.Helper()
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	for _, r := range runs {
		if err := s.RecordGateRun(context.Background(), key, "post", r.red, r.at); err != nil {
			t.Fatal(err)
		}
	}
}

type gateRun struct {
	red bool
	at  time.Time
}

func testsPart(t *testing.T, rep coconut.Report) coconut.Part {
	t.Helper()
	for _, p := range rep.Parts {
		if p.Kind == coconut.KindTest {
			return p
		}
	}
	t.Fatal("no tests part")
	return coconut.Part{}
}

// Class: io/database. At risk: Build not reading the history (ran stays unmeasured), counting
// another repo's or pre-period runs, or the repo key of the reader differing from the writer's.
func TestBuildReadsGateHistory(t *testing.T) {
	root, key := historyRepo(t)
	at := installedAt.AddDate(0, 0, 10)
	writeRuns(t, key,
		gateRun{false, at}, gateRun{true, at}, gateRun{false, at}, gateRun{false, at},
		gateRun{true, installedAt.AddDate(0, 0, 1)}, // before --since
	)
	writeRuns(t, "github.com/other/repo", gateRun{true, at})
	since := installedAt.AddDate(0, 0, 5)
	p := testsPart(t, build(t, root, coconut.Options{Since: since, TranscriptDir: t.TempDir()}))
	if p.Ran.Value == nil || *p.Ran.Value != 4 || p.Caught.Value == nil || *p.Caught.Value != 1 {
		t.Errorf("ran %+v caught %+v, want 4 and 1", p.Ran, p.Caught)
	}
}

// Class: io/database. At risk: a missing database failing the audit or reading as a measured zero.
func TestBuildNoDatabaseIsAReason(t *testing.T) {
	root, _ := historyRepo(t)
	p := testsPart(t, build(t, root, coconut.Options{TranscriptDir: t.TempDir()}))
	want := "no gate runs recorded yet (recording starts with #1344)"
	if !strings.Contains(p.Ran.Unmeasured, want) {
		t.Errorf("ran = %+v, want reason %q", p.Ran, want)
	}
}

// Class: io/database. At risk: a database without rows reading as a measured zero.
func TestBuildEmptyHistoryIsAReason(t *testing.T) {
	root, _ := historyRepo(t)
	writeRuns(t, "github.com/other/repo", gateRun{true, installedAt.AddDate(0, 0, 10)})
	p := testsPart(t, build(t, root, coconut.Options{TranscriptDir: t.TempDir()}))
	if !strings.Contains(p.Ran.Unmeasured, "no gate runs recorded yet") {
		t.Errorf("ran = %+v, want the no-runs reason", p.Ran)
	}
}

// Class: io/database. At risk: a database that is not migrated (or not a database) failing the
// whole audit instead of marking the tests unmeasured.
func TestBuildUnreadableDatabaseDoesNotFail(t *testing.T) {
	for name, content := range map[string]string{"empty": "", "garbage": "not a database at all, not even close"} {
		t.Run(name, func(t *testing.T) {
			root, _ := historyRepo(t)
			path, err := store.DefaultPath()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			p := testsPart(t, build(t, root, coconut.Options{TranscriptDir: t.TempDir()}))
			want := map[string]string{"empty": "gate history database is not migrated yet", "garbage": "gate history not readable"}[name]
			if !strings.Contains(p.Ran.Unmeasured, want) {
				t.Errorf("ran = %+v, want %q", p.Ran, want)
			}
		})
	}
}

// Class: error path. At risk: the forge-open error swallowed, so "no forge access" hides why.
func TestBuildSectionsNoForgeKeepsCause(t *testing.T) {
	opts := coconut.Options{ForgeErr: errors.New("token_env GITHUB_TOKEN is empty")}
	wantAllUnmeasured(t, buildSections(t, opts, func() { t.Setenv("PATH", t.TempDir()) }), "no forge access: token_env GITHUB_TOKEN is empty")
}

// Class: process environment. At risk: Build deriving the transcript directory of the checkout
// from the working directory instead of from root, so the scheduled job, which runs in the
// controller process outside any repo, fails with "repository root not found".
func TestBuildOutsideRepoCwd(t *testing.T) {
	base := machine(t)
	root := installedRepo(t, filepath.Join(base, "code", "repo"))
	t.Setenv("LIGHTHOUSE_REPO_ROOT", "")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(outside)
	session(t, projectDir(root), "2026-12-10T10:00:00Z")
	r := build(t, root, coconut.Options{})
	if got := value(t, part(t, r, skillComp).Ran); got != 1 {
		t.Errorf("ran = %d, want 1 (the session of the checkout)", got)
	}
}

const scanGate = "secret-scan" // recorded by its own command, also in a test binary without hooks

const otherScanGate = "vuln-scan"

// gateRepo is historyRepo with the gate secret-scan installed on.
func gateRepo(t *testing.T) (root, key string) {
	t.Helper()
	root, key = historyRepo(t)
	in := &levels.Installed{
		Level: "light", Since: installedAt.Format(time.RFC3339),
		Components: map[string]levels.Stand{scanGate: levels.StandOn},
	}
	if err := os.WriteFile(filepath.Join(root, levels.InstalledPath), in.Marshal(), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, key
}

// writeGateRuns records one blocked run of 6.5 ms of secret-scan under key, at at.
func writeGateRuns(t *testing.T, key string, at time.Time) string {
	t.Helper()
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	run := levellog.RunEntry{Gate: scanGate, At: at, DurationUS: 6500, Outcome: levellog.OutcomeBlocked}
	if err := s.RecordGateRuns(context.Background(), key, []levellog.RunEntry{run}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func gatePart(t *testing.T, root string, since time.Time) coconut.Part {
	t.Helper()
	return part(t, build(t, root, coconut.Options{Since: since, TranscriptDir: t.TempDir()}), scanGate)
}

// Class: io/database. At risk: Build not reading the runs, ignoring --since, reading another key
// than the fold writes, or writing to the database.
func TestBuildReadsRunsFromDatabaseReadOnly(t *testing.T) {
	root, key := gateRepo(t)
	path := writeGateRuns(t, key, installedAt.AddDate(0, 0, 10))
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p := gatePart(t, root, time.Time{})
	wantRunValues(t, p, map[string]int{mRan: 1, mBlocked: 1, mCost: 7})
	rep := build(t, root, coconut.Options{TranscriptDir: t.TempDir()})
	if want := installedAt.AddDate(0, 0, 10).Format(time.RFC3339); rep.RunsRecordedSince != want {
		t.Errorf("runs recorded since = %q, want %q", rep.RunsRecordedSince, want)
	}
	// A period without runs, with history before it, is a measured zero.
	wantRunValues(t, gatePart(t, root, installedAt.AddDate(0, 0, 20)), map[string]int{})
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("the audit wrote to the database")
	}
}

// Class: io/database. At risk: a database that is missing, lacks the table or is no database
// failing the audit, or reading as a measured zero.
func TestBuildUnreadableDatabaseGivesReasonNotError(t *testing.T) {
	const noHistory = "no gate runs recorded yet: the hook records from this version on"
	const unreadable = "gate run history not readable: "
	cases := map[string]struct {
		content *string
		want    string
	}{
		"missing":      {nil, noHistory},
		"not migrated": {new(string), "gate history database is not migrated yet"},
		"no database":  {ptr("not a database at all, not even close"), unreadable},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root, _ := gateRepo(t)
			if tc.content != nil {
				writeDatabase(t, *tc.content)
			}
			for label, m := range runMeasures(gatePart(t, root, time.Time{})) {
				if got := unmeasured(t, m); !strings.HasPrefix(got, tc.want) {
					t.Errorf("%s reason = %q, want %q", label, got, tc.want)
				}
			}
		})
	}
}

// Class: io/database. At risk: runs of another repo counting as history of this one.
func TestBuildHistoryOfOtherRepoIsNoHistory(t *testing.T) {
	root, _ := gateRepo(t)
	writeGateRuns(t, "github.com/other/repo", installedAt.AddDate(0, 0, 10))
	got := unmeasured(t, gatePart(t, root, time.Time{}).Ran)
	if !strings.HasPrefix(got, "no gate runs recorded yet") {
		t.Errorf("reason = %q", got)
	}
}

// Class: io/database. At risk: the history of one gate making another gate of the repo measured.
func TestBuildHistoryOfOtherGateIsNoHistory(t *testing.T) {
	root, key := gateRepo(t)
	in := &levels.Installed{
		Level: "light", Since: installedAt.Format(time.RFC3339),
		Components: map[string]levels.Stand{scanGate: levels.StandOn, otherScanGate: levels.StandOn},
	}
	if err := os.WriteFile(filepath.Join(root, levels.InstalledPath), in.Marshal(), 0o644); err != nil {
		t.Fatal(err)
	}
	writeGateRuns(t, key, installedAt.AddDate(0, 0, 10))
	rep := build(t, root, coconut.Options{TranscriptDir: t.TempDir()})
	wantReason(t, part(t, rep, otherScanGate), neverRan)
	wantRunValues(t, part(t, rep, scanGate), map[string]int{mRan: 1, mBlocked: 1, mCost: 7})
}

func ptr(s string) *string { return &s }

func writeDatabase(t *testing.T, content string) {
	t.Helper()
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
