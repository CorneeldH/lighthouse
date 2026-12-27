package settingspr

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/flock"
)

const hostText = "# my host\n[dispatch]\nslots = 2 # two\nnight = \"21:00-08:00\"\n"

func writeHost(t *testing.T, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "host.toml")
	if err := os.WriteFile(path, []byte(hostText), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".lock") {
			names = append(names, e.Name())
		}
	}
	return names
}

func TestSetHostWritesKeepingComments(t *testing.T) {
	cases := []struct {
		key   string
		value any
		unset bool
		want  string
	}{
		{"dispatch.slots", float64(3), false, "# my host\n[dispatch]\nslots = 3 # two\nnight = \"21:00-08:00\"\n"},
		{"dispatch.night", "22:00-07:00", false, "# my host\n[dispatch]\nslots = 2 # two\nnight = \"22:00-07:00\"\n"},
		{"dispatch.max_wait", "2h", false, "# my host\n[dispatch]\nslots = 2 # two\nnight = \"21:00-08:00\"\nmax_wait = \"2h\"\n"},
		{"agentsview.enabled", false, false, hostText + "\n[agentsview]\nenabled = false\n"},
		{"dispatch.slots", nil, true, "# my host\n[dispatch]\nnight = \"21:00-08:00\"\n"},
	}
	for _, c := range cases {
		path := writeHost(t, 0o644)
		if err := SetHost(path, c.key, c.value, c.unset); err != nil {
			t.Fatalf("SetHost(%s, %v): %v", c.key, c.value, err)
		}
		if got := readFile(t, path); got != c.want {
			t.Errorf("SetHost(%s, %v):\n got  %q\n want %q", c.key, c.value, got, c.want)
		}
	}
}

func TestSetHostCreatesMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host.toml")
	if err := SetHost(path, "dispatch.slots", 3, false); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != "[dispatch]\nslots = 3\n" {
		t.Errorf("new host.toml = %q", got)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("new host.toml mode = %o, want 600", st.Mode().Perm())
	}
}

func TestSetHostRejectsInvalidAndKeepsFile(t *testing.T) {
	cases := []struct {
		key   string
		value any
		unset bool
	}{
		{"dispatch.slots", 0, false},             // LoadDispatch: at least 1
		{"dispatch.night", "late", false},        // LoadDispatch: not HH:MM-HH:MM
		{"dispatch.slots", "three", false},       // decode: not an int
		{"dispatch.max_runtime", "soon", false},  // LoadDispatch: not a duration
		{"host.gate_slots", 0, false},            // config.LoadHost: at least 1 (needs host.name too)
		{"hub.url", "http://x", false},           // never editable
		{"dispatch.profiles", "x", false},        // a table
		{"spare.key", 1, false},                  // no reader
		{"dispatch.max_wait", nil, true},         // unset without a match
		{"agentsview.enabled", true, false},      // LoadAgentsView: enabled needs a url
		{"telemetry.proposals_repo", "x", false}, // LoadTelemetry: not owner/name
		{"usage.halt_pct_session", 500, false},   // usage: 1-100
		{"usage.halt_pct_week", 0, false},        // usage: 1-100
		{"usage.cache_ttl_seconds", -5, false},   // usage: at least 0
		{"dispatch.forge.token_file", "/t", false},
		{"dispatch.workflow_push.intent.command", []string{"x"}, false},
		{"dispatch.answer_permissions", []string{"write"}, false},
		{"dispatch.forge.url", "http://x", false},
		{"Hub.url", "http://x", false},
		{`hub."url"`, "http://x", false},
	}
	for _, c := range cases {
		path := writeHost(t, 0o644)
		err := SetHost(path, c.key, c.value, c.unset)
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("SetHost(%s, %v) = %v, want ErrInvalid", c.key, c.value, err)
		}
		if got := readFile(t, path); got != hostText {
			t.Errorf("SetHost(%s, %v) changed the file to %q", c.key, c.value, got)
		}
		if names := dirNames(t, filepath.Dir(path)); len(names) != 1 {
			t.Errorf("SetHost(%s, %v) left files behind: %v", c.key, c.value, names)
		}
	}
}

func TestSetHostKeepsModeAndFollowsSymlink(t *testing.T) {
	target := writeHost(t, 0o600)
	link := filepath.Join(t.TempDir(), "host.toml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := SetHost(link, "dispatch.slots", 5, false); err != nil {
		t.Fatal(err)
	}
	st, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("host.toml is no longer a symlink: %v", st.Mode())
	}
	if dest, _ := os.Readlink(link); dest != target {
		t.Errorf("link points to %s, want %s", dest, target)
	}
	if got := readFile(t, target); !strings.Contains(got, "slots = 5 # two") {
		t.Errorf("target = %q, want slots = 5", got)
	}
	tst, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if tst.Mode().Perm() != 0o600 {
		t.Errorf("target mode = %o, want 600", tst.Mode().Perm())
	}
}

func TestSetHostLockBusy(t *testing.T) {
	path := writeHost(t, 0o644)
	held, err := flock.TryLock(hostLockPath(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	if err := SetHost(path, "dispatch.slots", 3, false); !errors.Is(err, ErrBusy) {
		t.Errorf("SetHost under a held lock = %v, want ErrBusy", err)
	}
	if got := readFile(t, path); got != hostText {
		t.Errorf("file changed under a held lock: %q", got)
	}
	_ = held.Close()
	if err := SetHost(path, "dispatch.slots", 3, false); err != nil {
		t.Errorf("SetHost after release: %v", err)
	}
}

// A temporary file starts at 0600; a host.toml of 0640 must keep 0640 after the rename.
func TestSetHostKeepsWiderMode(t *testing.T) {
	path := writeHost(t, 0o640)
	if err := SetHost(path, "dispatch.slots", 3, false); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o640 {
		t.Errorf("mode = %o, want 640", st.Mode().Perm())
	}
}

// The usage thresholds take their whole range: the edges are written.
func TestSetHostAcceptsUsageEdges(t *testing.T) {
	for key, v := range map[string]int{"usage.halt_pct_session": 100, "usage.halt_pct_week": 1, "usage.cache_ttl_seconds": 0} {
		path := writeHost(t, 0o644)
		if err := SetHost(path, key, v, false); err != nil {
			t.Errorf("SetHost(%s, %d) = %v, want nil", key, v, err)
		}
	}
}
