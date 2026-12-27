package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/server"
)

// gitRepoDir is a git repository whose lighthouse.toml names slug.
func gitRepoDir(t *testing.T, slug string) string {
	t.Helper()
	dir := repoDir(t, "[forge]\nrepo = \""+slug+"\"\n")
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	return dir
}

// Fails when the reader drops a repo of [dispatch] repos, or reads another repo's log.
func TestLevelReaderFromDispatchRepos(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	first, second := gitRepoDir(t, "o/a"), gitRepoDir(t, "o/b")
	if err := levellog.Append(first, "main-commit-gate", "blocked", time.Now()); err != nil {
		t.Fatal(err)
	}
	r := newLevelReader(hostconfig.Dispatch{Repos: []string{first, second}}, "")
	want := []server.LevelRepo{{Repo: "o/a", Available: true}, {Repo: "o/b", Available: true}}
	if got := r.Repos(); !slices.Equal(got, want) {
		t.Fatalf("Repos() = %+v, want %+v", got, want)
	}
	entries, total, err := r.Log("o/a", levellog.Filter{})
	if lines := entryLines(entries); err != nil || total != 1 || !slices.Equal(lines, []string{"blocked"}) {
		t.Errorf("Log(o/a) = %v, %d, %v; want the one blocked line", lines, total, err)
	}
	if _, total, err = r.Log("o/b", levellog.Filter{}); err != nil || total != 0 {
		t.Errorf("Log(o/b) total = %d, err = %v; want 0 lines", total, err)
	}
}

func entryLines(entries []levellog.Entry) []string {
	var lines []string
	for _, e := range entries {
		lines = append(lines, e.Line)
	}
	return lines
}

// Fails when a repo that does not load is listed available, or one that loads twice stays available.
func TestLevelReaderSkipsBrokenRepos(t *testing.T) {
	good := gitRepoDir(t, "o/a")
	r := newLevelReader(hostconfig.Dispatch{Repos: []string{good, t.TempDir(), good}}, "")
	got := r.Repos()
	if len(got) != 3 {
		t.Fatalf("Repos() = %+v, want 3 entries, all listed", got)
	}
	for _, lr := range got {
		if lr.Available || lr.Reason == "" {
			t.Errorf("Repos() entry %+v, want unavailable with a reason: it does not load", lr)
		}
	}
}

// Fails when serve without [dispatch] repos pretends to have a checkout.
func TestLevelReaderBareRepoUnavailable(t *testing.T) {
	r := newLevelReader(hostconfig.Dispatch{}, "o/r")
	got := r.Repos()
	if len(got) != 1 || got[0].Repo != "o/r" || got[0].Available || !strings.Contains(got[0].Reason, "[dispatch] repos") {
		t.Fatalf("Repos() = %+v, want o/r unavailable naming [dispatch] repos", got)
	}
	if _, err := r.Report("o/r", time.Time{}); !errors.Is(err, server.ErrLevelUnavailable) {
		t.Errorf("Report err = %v, want ErrLevelUnavailable", err)
	}
	if _, _, err := r.Log("o/r", levellog.Filter{}); !errors.Is(err, server.ErrLevelUnavailable) {
		t.Errorf("Log err = %v, want ErrLevelUnavailable", err)
	}
}

// Fails when a checkout that disappeared after loading stays available or gives a plain error.
func TestLevelReaderMissingCheckout(t *testing.T) {
	dir := gitRepoDir(t, "o/a")
	r := newLevelReader(hostconfig.Dispatch{Repos: []string{dir}}, "")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	_, err := r.Report("o/a", time.Time{})
	if !errors.Is(err, server.ErrLevelUnavailable) || !strings.Contains(err.Error(), dir+": no git repository") {
		t.Errorf("Report err = %v, want ErrLevelUnavailable with %q", err, dir+": no git repository")
	}
	if got := r.Repos(); len(got) != 1 || got[0].Available || got[0].Reason != dir+": no git repository" {
		t.Errorf("Repos() = %+v, want o/a unavailable with the reason", got)
	}
}

// Fails when a slug outside Repos is treated as unavailable instead of unknown.
func TestLevelReaderUnknownRepo(t *testing.T) {
	r := newLevelReader(hostconfig.Dispatch{Repos: []string{gitRepoDir(t, "o/a")}}, "")
	if _, err := r.Report("x/y", time.Time{}); !errors.Is(err, server.ErrUnknownLevelRepo) {
		t.Errorf("Report err = %v, want ErrUnknownLevelRepo", err)
	}
	if _, _, err := r.Log("x/y", levellog.Filter{}); !errors.Is(err, server.ErrUnknownLevelRepo) {
		t.Errorf("Log err = %v, want ErrUnknownLevelRepo", err)
	}
}

// Fails when a watched repo whose config is rejected, or whose components.toml is malformed,
// turns into a plain error (HTTP 500) instead of ErrLevelUnavailable, or drops out of Repos().
func TestLevelReaderRejectedConfigIsUnavailable(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	badLevel := repoDir(t, "level = \"bogus\"\n[forge]\nrepo = \"o/a\"\n")
	badComponents := repoDir(t, "[forge]\nrepo = \"o/b\"\n")
	for _, d := range []string{badLevel, badComponents} {
		if out, err := exec.Command("git", "init", "-q", d).CombinedOutput(); err != nil {
			t.Fatalf("git init: %v: %s", err, out)
		}
	}
	path := filepath.Join(badComponents, levels.InstalledPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("level = [broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := newLevelReader(hostconfig.Dispatch{Repos: []string{badLevel, badComponents}}, "")
	for _, slug := range []string{"o/a", "o/b"} {
		if _, err := r.Report(slug, time.Time{}); !errors.Is(err, server.ErrLevelUnavailable) {
			t.Errorf("Report(%s) err = %v, want ErrLevelUnavailable", slug, err)
		}
	}
	if got := r.Repos(); len(got) != 2 || !got[0].Available || !got[1].Available {
		t.Errorf("Repos() = %+v, want both listed available: the checkout is fine", got)
	}
}

// Fails when an unreadable logbook gives a plain error instead of ErrLevelUnavailable.
func TestLevelReaderUnreadableLogIsUnavailable(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	dir := gitRepoDir(t, "o/a")
	if err := levellog.Append(dir, "main-commit-gate", "blocked", time.Now()); err != nil {
		t.Fatal(err)
	}
	// ReadDir, not Glob: a TMPDIR with a backslash is an escape to Glob and matches nothing.
	logDir := filepath.Join(state, "lighthouse", "level-log")
	entries, _ := os.ReadDir(logDir)
	if len(entries) != 1 {
		t.Fatalf("logbook files = %v", entries)
	}
	files := []string{filepath.Join(logDir, entries[0].Name())}
	if err := os.WriteFile(files[0], []byte(strings.Repeat("x", 70*1024)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := newLevelReader(hostconfig.Dispatch{Repos: []string{dir}}, "")
	if _, _, err := r.Log("o/a", levellog.Filter{}); !errors.Is(err, server.ErrLevelUnavailable) {
		t.Errorf("Log err = %v, want ErrLevelUnavailable", err)
	}
}

// Classification: parity; the surface is levelReader.Steer, the report behind GET /api/steer. It
// fails when the route stops reading the own log and the forwarded counts of the hub database, is
// not the report `lighthouse steer` gives for that repo, or an unlisted or unreadable repo is not
// told apart.
func TestLevelReaderSteer(t *testing.T) {
	root := hubLevelRepo(t, 2)
	forwardLevel(t, hubRepoSlug, logComponent, 5)
	hub := hubWithMachines()
	db := hubSteerDB(t)
	r := newLevelReader(hostconfig.Dispatch{Repos: []string{root}}, "").withHub(hub, db)

	rep, err := r.Steer(context.Background(), hubRepoSlug)
	if err != nil {
		t.Fatal(err)
	}
	checkSteerCount(t, rep, defaultHubName, 2)
	checkSteerCount(t, rep, laptopName, 5)
	want, err := steerReport(context.Background(), root, hubRepoSlug, hub, nil, db, "")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Scope != want.Scope || len(rep.Rows) != len(want.Rows) || !slices.Equal(rep.Notes, want.Notes) {
		t.Errorf("route report differs from the CLI one: scope %q/%q rows %d/%d notes %q/%q",
			rep.Scope, want.Scope, len(rep.Rows), len(want.Rows), rep.Notes, want.Notes)
	}

	if _, err := r.Steer(context.Background(), "o/none"); !errors.Is(err, server.ErrUnknownLevelRepo) {
		t.Errorf("unlisted repo: err = %v, want ErrUnknownLevelRepo", err)
	}
	bare := newLevelReader(hostconfig.Dispatch{}, "o/r")
	if _, err := bare.Steer(context.Background(), "o/r"); !errors.Is(err, server.ErrLevelUnavailable) {
		t.Errorf("repo without checkout: err = %v, want ErrLevelUnavailable", err)
	}
}

// Classification: parity; the surface is levelReader.Steer on a checkout lighthouse cannot read.
// It fails when a rejected config or a malformed installed.toml is a server fault instead of
// ErrLevelUnavailable.
func TestLevelReaderSteerRejectedConfigIsUnavailable(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	badLevel := repoDir(t, "level = \"bogus\"\n[forge]\nrepo = \"o/a\"\n")
	badComponents := repoDir(t, "[forge]\nrepo = \"o/b\"\n")
	for _, d := range []string{badLevel, badComponents} {
		if out, err := exec.Command("git", "init", "-q", d).CombinedOutput(); err != nil {
			t.Fatalf("git init: %v: %s", err, out)
		}
	}
	path := filepath.Join(badComponents, levels.InstalledPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("level = [broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := newLevelReader(hostconfig.Dispatch{Repos: []string{badLevel, badComponents}}, "")
	for _, slug := range []string{"o/a", "o/b"} {
		if _, err := r.Steer(context.Background(), slug); !errors.Is(err, server.ErrLevelUnavailable) {
			t.Errorf("Steer(%s) err = %v, want ErrLevelUnavailable", slug, err)
		}
	}
}

// Fails when a repo whose lighthouse.toml does not load disappears from the list, or is listed
// available, or loses the load error as its reason.
func TestNewLevelReaderKeepsBrokenRepoUnavailable(t *testing.T) {
	dir := gitRepoDir(t, "o/a")
	toml := "[forge]\nrepo = \"o/a\"\n[controller]\nspec_reviw = true\n"
	if err := os.WriteFile(filepath.Join(dir, "lighthouse.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	r := newLevelReader(hostconfig.Dispatch{Repos: []string{dir}}, "")
	got := r.Repos()
	if len(got) != 1 || got[0].Repo != "o/a" || got[0].Available || !strings.Contains(got[0].Reason, "unknown key controller.spec_reviw") {
		t.Fatalf("Repos() = %+v, want o/a unavailable with the unknown-key error as reason", got)
	}
	if _, err := r.Report("o/a", time.Time{}); !errors.Is(err, server.ErrLevelUnavailable) || !strings.Contains(err.Error(), "spec_reviw") {
		t.Errorf("Report err = %v, want ErrLevelUnavailable naming the load error", err)
	}
}
