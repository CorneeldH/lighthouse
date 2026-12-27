package collect

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadSidecarMissing(t *testing.T) {
	obs, err := ReadSidecar(t.TempDir(), "s1")
	if err != nil || obs != nil {
		t.Fatalf("obs %v, err %v", obs, err)
	}
}

func TestAppendSidecarKeepsOrder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	a := Observation{At: at(1), LighthouseVersion: "1.0", PackVersion: "p1"}
	b := Observation{At: at(2), LighthouseVersion: "1.1", PackVersion: "p2"}
	for _, o := range []Observation{a, b} {
		if err := AppendSidecar(dir, "s1", o); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadSidecar(dir, "s1")
	if err != nil || len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("got %+v, err %v", got, err)
	}
	if other, _ := ReadSidecar(dir, "s2"); other != nil {
		t.Errorf("other session: %+v", other)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			t.Errorf("temp file left: %s", e.Name())
		}
	}
}

func TestReadSidecarCorrupt(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "s1.observations.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSidecar(dir, "s1"); err == nil {
		t.Fatal("want error")
	}
}

func TestSidecarRejectsPathSession(t *testing.T) {
	if err := AppendSidecar(t.TempDir(), "../x", Observation{}); err == nil {
		t.Fatal("want error")
	}
	if _, err := ReadSidecar(t.TempDir(), ""); err == nil {
		t.Fatal("want error")
	}
}

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestStateDirFallback(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
		err  bool
	}{
		{"override", map[string]string{"LIGHTHOUSE_STATE_DIR": "/o", "XDG_STATE_HOME": "/x"}, "/o", false},
		{"xdg absolute", map[string]string{"XDG_STATE_HOME": "/x"}, "/x/lighthouse/dispatch", false},
		{"xdg relative falls to home", map[string]string{"XDG_STATE_HOME": "x", "HOME": "/h"}, "/h/.local/state/lighthouse/dispatch", false},
		{"home only", map[string]string{"HOME": "/h"}, "/h/.local/state/lighthouse/dispatch", false},
		{"nothing", map[string]string{}, "", true},
	}
	for _, c := range cases {
		got, err := StateDir(env(c.env))
		if (err != nil) != c.err || got != c.want {
			t.Errorf("%s: %q, %v; want %q err=%v", c.name, got, err, c.want, c.err)
		}
	}
}

// Red when ReadSidecar skips the run sidecar, or returns the two files unsorted: PickObservation
// takes the first observation in a window, so file order would pick the wrong one.
func TestReadSidecarMergesRunSidecarByTime(t *testing.T) {
	dir := t.TempDir()
	top := Observation{At: at(2), LighthouseVersion: "1.1", PackVersion: "p2"}
	run := Observation{At: at(1), LighthouseVersion: "1.0", PackVersion: "p1"}
	if err := AppendSidecar(dir, "s1", top); err != nil {
		t.Fatal(err)
	}
	if err := AppendRunSidecar(dir, "s1", run); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "runs", "s1", "observations.json")); err != nil {
		t.Fatalf("run sidecar not at runs/s1/observations.json: %v", err)
	}
	got, err := ReadSidecar(dir, "s1")
	if err != nil || len(got) != 2 || got[0] != run || got[1] != top {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestAppendWindowRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	a := Window{At: at(1), Event: WindowSessionStart, Branch: "issue-1-x"}
	b := Window{At: at(2), Event: WindowSkill, Skill: "lighthouse-write-pr", Branch: "issue-1-x"}
	for _, w := range []Window{a, b} {
		if err := AppendWindow(dir, "s1", w); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadWindows(dir, "s1")
	if err != nil || len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("got %+v, err %v", got, err)
	}
	if other, _ := ReadWindows(dir, "s2"); other != nil {
		t.Errorf("other session: %+v", other)
	}
	if _, err := os.Stat(filepath.Join(dir, "s1.windows.json")); err != nil {
		t.Error(err)
	}
}

func TestReadWindowsMergesRunAndSession(t *testing.T) {
	dir := t.TempDir()
	late := Window{At: at(3), Event: WindowSkill, Skill: "b"}
	early := Window{At: at(1), Event: WindowSessionStart}
	if err := AppendWindow(dir, "s1", late); err != nil {
		t.Fatal(err)
	}
	if err := AppendRunWindow(dir, "s1", early); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(RunDir(dir, "s1"), "windows.json")); err != nil {
		t.Error(err)
	}
	got, err := ReadWindows(dir, "s1")
	if err != nil || len(got) != 2 || got[0] != early || got[1] != late {
		t.Fatalf("got %+v, err %v", got, err)
	}
	if none, err := ReadWindows(t.TempDir(), "s1"); err != nil || none != nil {
		t.Fatalf("missing: %v, %v", none, err)
	}
}

func TestWindowRejectsBadSessionID(t *testing.T) {
	if err := AppendWindow(t.TempDir(), "../x", Window{}); err == nil {
		t.Fatal("want error")
	}
	if err := AppendRunWindow(t.TempDir(), "../x", Window{}); err == nil {
		t.Fatal("want error")
	}
	if _, err := ReadWindows(t.TempDir(), "../x"); err == nil {
		t.Fatal("want error")
	}
}
