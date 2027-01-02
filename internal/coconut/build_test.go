package coconut_test

import (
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
	"github.com/CorneeldH/lighthouse/internal/levels"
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

func TestBuildSectionsNeedForgeAndCodex(t *testing.T) {
	cases := map[string]struct {
		forge  forge.Forge
		codex  bool
		reason string
	}{
		"no forge":    {nil, true, "no forge access"},
		"no codex":    {&stubForge{}, false, "codex"},
		"unsupported": {&stubForge{err: forge.ErrReportUnsupported}, true, "not supported on this forge"},
		"forge error": {&stubForge{err: errors.New("boom")}, true, "boom"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			base := machine(t)
			root := installedRepo(t, filepath.Join(base, "repo"))
			if c.codex {
				fakeCodex(t, "exit 1\n")
			} else {
				t.Setenv("PATH", t.TempDir())
			}
			rep, err := coconut.Build(root, coconut.Options{TranscriptDir: t.TempDir(), Forge: c.forge}, installedAt.AddDate(0, 0, 40))
			if err != nil {
				t.Fatal(err)
			}
			parts := sectionParts(rep)
			if len(parts) != 3 {
				t.Fatalf("got %d section parts, want 3", len(parts))
			}
			for _, p := range parts {
				if !strings.Contains(p.Ran.Unmeasured, c.reason) {
					t.Errorf("%s ran = %+v, want unmeasured containing %q", p.Name, p.Ran, c.reason)
				}
			}
		})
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
