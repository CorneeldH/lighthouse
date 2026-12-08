package cli

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/store"
)

// Classification: cli-output and io (SQLite). These tests fail when `lighthouse brake` words a
// fault line, the empty list or the JSON differently, ignores the threshold of host.toml, marks
// a fault that may not be marked, writes on a refusal or exits with the wrong code.

var brakeNow = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

// brakeFixture is a database with: 1 open (usage), 2 open stale (memory), 3 recovered (markers
// on node n1), 4 recovered and already seen (hidden).
func brakeFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lighthouse.db")
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	defer func() { _ = st.Close() }()
	ts := func(d time.Duration) string { return brakeNow.Add(-d).Format(time.RFC3339) }
	insert := func(brake, node, reason, started, checked, ended, seen any) {
		t.Helper()
		if _, err := st.DB.Exec(`INSERT INTO brake_faults (brake, node, reason, started_at, checked_at, ended_at, seen_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, brake, node, reason, started, checked, ended, seen); err != nil {
			t.Fatal(err)
		}
	}
	insert("usage", "", "usage closed", ts(3*time.Hour), ts(time.Minute), nil, nil)
	insert("memory", "", "memory: MemAvailable not measured", ts(5*time.Hour), ts(time.Hour), nil, nil)
	insert("markers", "n1", "markers not readable: boom", ts(4*time.Hour), ts(2*time.Hour), ts(90*time.Minute), nil)
	insert("usage", "", "old", ts(10*time.Hour), ts(9*time.Hour), ts(8*time.Hour), ts(7*time.Hour))
	return path
}

func brakeTestEnv(path, hostToml string) brakeEnv {
	return brakeEnv{
		DBPath:   func() (string, error) { return path, nil },
		HostToml: hostToml,
		Now:      func() time.Time { return brakeNow },
	}
}

func runBrake(t *testing.T, env brakeEnv, args ...string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newBrakeCommand(env))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"brake"}, args...))
	code := execute(root, &errOut)
	return out.String(), errOut.String(), code
}

func hostTomlWith(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "host.toml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBrakeFaultsLines(t *testing.T) {
	path := brakeFixture(t)
	out, errOut, code := runBrake(t, brakeTestEnv(path, ""), "faults")
	want := "2 memory: closed since 2026-12-08T07:00:00Z, last checked 2026-12-08T11:00:00Z: memory: MemAvailable not measured; tick stalled\n" +
		"1 usage: closed since 2026-12-08T09:00:00Z, last checked 2026-12-08T11:59:00Z: usage closed\n" +
		"3 markers n1: recovered at 2026-12-08T10:30:00Z after 2h30m0s: markers not readable: boom\n"
	if code != 0 || out != want {
		t.Fatalf("faults = %d, %q (stderr %q); want 0, %q", code, out, errOut, want)
	}
}

func TestBrakeFaultsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	out, errOut, code := runBrake(t, brakeTestEnv(path, ""), "faults")
	if code != 0 || out != "no brake faults\n" {
		t.Fatalf("faults = %d, %q (stderr %q); want 0, no brake faults", code, out, errOut)
	}
}

func TestBrakeFaultsJSON(t *testing.T) {
	out, _, code := runBrake(t, brakeTestEnv(brakeFixture(t), ""), "faults", "--json")
	var list []map[string]any
	if err := json.Unmarshal([]byte(out), &list); err != nil || code != 0 || len(list) != 3 || list[0]["stale"] != true {
		t.Fatalf("json = %d, %q, %v", code, out, err)
	}
	out, _, _ = runBrake(t, brakeTestEnv(filepath.Join(t.TempDir(), "l.db"), ""), "faults", "--json")
	if strings.TrimSpace(out) != "[]" {
		t.Fatalf("empty json = %q, want []", out)
	}
}

func TestBrakeFaultsUsesConfigThreshold(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	s := brakeNow.Add(-40 * time.Minute).Format(time.RFC3339)
	if _, err := st.DB.Exec(`INSERT INTO brake_faults (brake, node, reason, started_at, checked_at) VALUES ('usage', '', 'r', ?, ?)`, s, s); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	host := hostTomlWith(t, "[dispatch]\nfault_alert_after = \"1h\"\n")
	if out, _, _ := runBrake(t, brakeTestEnv(path, host), "faults"); out != "no brake faults\n" {
		t.Fatalf("with 1h threshold: %q", out)
	}
	if out, _, _ := runBrake(t, brakeTestEnv(path, ""), "faults"); out == "no brake faults\n" {
		t.Fatalf("with default 30m threshold the 40m fault must show")
	}
}

func seenAt(t *testing.T, path string, id int) sql.NullString {
	t.Helper()
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	var s sql.NullString
	if err := st.DB.QueryRow(`SELECT seen_at FROM brake_faults WHERE id = ?`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestBrakeSeenRecovered(t *testing.T) {
	path := brakeFixture(t)
	env := brakeTestEnv(path, "")
	if _, errOut, code := runBrake(t, env, "seen", "3"); code != 0 {
		t.Fatalf("seen 3 = %d (%q), want 0", code, errOut)
	}
	out, _, _ := runBrake(t, env, "faults")
	if strings.Contains(out, "markers") {
		t.Fatalf("seen fault still listed: %q", out)
	}
}

func TestBrakeSeenStillOpen(t *testing.T) {
	path := brakeFixture(t)
	_, errOut, code := runBrake(t, brakeTestEnv(path, ""), "seen", "1")
	if code != 1 || !strings.Contains(errOut, "still open") {
		t.Fatalf("seen 1 = %d (%q), want 1 naming still open", code, errOut)
	}
	if s := seenAt(t, path, 1); s.Valid {
		t.Fatalf("seen_at written for a running tick: %v", s)
	}
}

func TestBrakeSeenUnknownAndBadArgs(t *testing.T) {
	env := brakeTestEnv(brakeFixture(t), "")
	if _, _, code := runBrake(t, env, "seen", "99"); code != 1 {
		t.Fatalf("unknown id = %d, want 1", code)
	}
	for _, args := range [][]string{{"seen"}, {"seen", "x"}, {"seen", "1", "2"}, {"faults", "extra"}, {}} {
		if _, _, code := runBrake(t, env, args...); code != 2 {
			t.Fatalf("args %v = %d, want 2", args, code)
		}
	}
}
