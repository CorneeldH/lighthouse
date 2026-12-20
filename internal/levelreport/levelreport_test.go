package levelreport

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levels"
)

// repo is a git repository with the given components.toml and lighthouse.toml (either may be
// empty: then the file is absent). The state directory is private to the test.
func repo(t *testing.T, installed *levels.Installed, lighthouseTOML string) string {
	t.Helper()
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	t.Setenv("LIGHTHOUSE_REPO_ROOT", root)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if installed != nil {
		p := filepath.Join(root, levels.InstalledPath)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, installed.Marshal(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if lighthouseTOML != "" {
		if err := os.WriteFile(filepath.Join(root, "lighthouse.toml"), []byte(lighthouseTOML), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const (
	logName   = "md-link-check"
	lightName = "light"
	sinceText = "2026-03-01T10:00:00Z"
)

var since = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func lightInstalled() *levels.Installed {
	return &levels.Installed{
		Level: lightName,
		Since: since.Format(time.RFC3339),
		Components: map[string]levels.Stand{
			"commit-test-gate": levels.StandOn,
			logName:            levels.StandLog,
		},
	}
}

func appendAt(t *testing.T, root string, at time.Time) {
	t.Helper()
	if err := levellog.Append(root, logName, "broken link", at); err != nil {
		t.Fatal(err)
	}
}

func find(t *testing.T, r LevelReport, name string) Component {
	t.Helper()
	for _, c := range r.Components {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("component %q not in %+v", name, r.Components)
	return Component{}
}

// Class: io/filesystem. At risk: the count of a log component, or the moment it counts from.
func TestBuildCountsLogComponentsSinceInstalled(t *testing.T) {
	root := repo(t, lightInstalled(), "")
	appendAt(t, root, since.Add(-time.Hour))
	appendAt(t, root, since.Add(time.Hour))
	appendAt(t, root, since.Add(2*time.Hour))
	r, err := Build(root, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	c := find(t, r, logName)
	if c.Count == nil || *c.Count != 2 {
		t.Errorf("Count = %v, want 2", c.Count)
	}
	if r.CountedSince != sinceText || r.Since != sinceText {
		t.Errorf("Since %q CountedSince %q", r.Since, r.CountedSince)
	}
	if !r.Installed || r.Level != lightName || r.LevelSource != "installed" {
		t.Errorf("report = %+v", r)
	}
}

func TestBuildSinceOverridesInstalled(t *testing.T) {
	root := repo(t, lightInstalled(), "")
	appendAt(t, root, since.Add(time.Hour))
	appendAt(t, root, since.Add(3*time.Hour))
	r, err := Build(root, since.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if c := find(t, r, logName); c.Count == nil || *c.Count != 1 {
		t.Errorf("Count = %v, want 1", c.Count)
	}
	if r.CountedSince != "2026-03-01T12:00:00Z" {
		t.Errorf("CountedSince = %q", r.CountedSince)
	}
	if r.Since != sinceText {
		t.Errorf("Since = %q, want the installed moment", r.Since)
	}
}

func TestBuildListsOnComponentsToo(t *testing.T) {
	root := repo(t, lightInstalled(), "")
	r, err := Build(root, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	c := find(t, r, "commit-test-gate")
	if c.Stand != levels.StandOn || c.Count != nil {
		t.Errorf("component = %+v, want stand on without count", c)
	}
	for i := 1; i < len(r.Components); i++ {
		if r.Components[i-1].Name >= r.Components[i].Name {
			t.Fatalf("not sorted at %d: %q, %q", i, r.Components[i-1].Name, r.Components[i].Name)
		}
	}
	if r.ComponentsOn < 1 {
		t.Errorf("ComponentsOn = %d", r.ComponentsOn)
	}
}

func TestBuildNotInstalled(t *testing.T) {
	root := repo(t, nil, "level = \""+lightName+"\"\n")
	r, err := Build(root, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Installed || r.Level != lightName || r.LevelSource != "toml" {
		t.Errorf("report = %+v", r)
	}
	if r.Components == nil || len(r.Components) != 0 || r.Since != "" || r.CountedSince != "" {
		t.Errorf("report = %+v", r)
	}
}

func TestBuildNotInstalledDefaultsToStrict(t *testing.T) {
	root := repo(t, nil, "")
	r, err := Build(root, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Level != "strict" || r.LevelSource != "default" {
		t.Errorf("report = %+v", r)
	}
}

func TestBuildBogusLevelFails(t *testing.T) {
	root := repo(t, nil, "level = \"bogus\"\n")
	if _, err := Build(root, time.Time{}); err == nil {
		t.Fatal("want an error for an unknown level")
	}
}

func TestBuildJSONHasEmptyLists(t *testing.T) {
	root := repo(t, nil, "level = \""+lightName+"\"\n")
	r, err := Build(root, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	assertEmptyLists(t, r, `"components":[]`)

	strict := repo(t, &levels.Installed{Level: "strict", Since: since.Format(time.RFC3339)}, "")
	r, err = Build(strict, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	assertEmptyLists(t, r)
}

func assertEmptyLists(t *testing.T, r LevelReport, extra ...string) {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range append(extra, `"unmeasured":[]`, `"core_gate_warnings":[]`) {
		if !strings.Contains(string(b), want) {
			t.Errorf("%s lacks %s", b, want)
		}
	}
}

// Class: io/filesystem. At risk: an unreadable logbook failing a report that counts no log
// component, so plain `lighthouse level` breaks on a log it never reads.
func TestBuildSkipsLogbookWithoutLogComponent(t *testing.T) {
	in := lightInstalled()
	in.Components = map[string]levels.Stand{"commit-test-gate": levels.StandOn}
	root := repo(t, in, "")
	appendAt(t, root, since.Add(time.Hour))
	dir, err := levellog.Dir()
	if err != nil {
		t.Fatal(err)
	}
	// ReadDir, not Glob: a TMPDIR with a backslash is an escape to Glob and matches nothing.
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("logbook files = %v, %v", entries, err)
	}
	files := []string{filepath.Join(dir, entries[0].Name())}
	f, err := os.OpenFile(files[0], os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(strings.Repeat("x", 70*1024) + "\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if _, err := Build(root, time.Time{}); err != nil {
		t.Fatalf("Build with no log component: %v", err)
	}
}

func flagValue(t *testing.T, r LevelReport, name string) bool {
	t.Helper()
	for _, f := range r.Flags {
		if f.Name == name {
			return f.Value
		}
	}
	t.Fatalf("flag %q not in %+v", name, r.Flags)
	return false
}

// Class: pure. At risk: flags taken from the wrong level.
func TestBuildFlags(t *testing.T) {
	for level, want := range map[string]bool{"standard": true, lightName: false} {
		in := lightInstalled()
		in.Level = level
		r, err := Build(repo(t, in, ""), time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		if got := flagValue(t, r, "labels"); got != want {
			t.Errorf("level %s: labels = %v, want %v", level, got, want)
		}
		for i := 1; i < len(r.Flags); i++ {
			if r.Flags[i-1].Name >= r.Flags[i].Name {
				t.Fatalf("flags not sorted: %+v", r.Flags)
			}
		}
	}
}

func TestBuildPrevents(t *testing.T) {
	r, err := Build(repo(t, lightInstalled(), ""), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Prevents["main-commit-gate"] == "" {
		t.Errorf("Prevents = %v", r.Prevents)
	}
}

func TestBuildNotInstalledHasEmptyFlags(t *testing.T) {
	r, err := Build(repo(t, nil, ""), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Flags == nil || len(r.Flags) != 0 {
		t.Errorf("Flags = %#v, want []", r.Flags)
	}
}
