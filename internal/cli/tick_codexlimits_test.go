package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/testpath"
	"github.com/CorneeldH/lighthouse/internal/usage"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// Classification: io (temp files) through syncCodexLimits and the tick. These tests fail if the
// tick stops writing the host limits to the state directory, leaves a stale file after the table
// is gone, or no longer writes the marker for a host.toml it cannot read.

const (
	codexBothKeys = "[codex_usage]\nreview_pct_session = 40\nreview_pct_week = 60\n"
	codexBroken   = "[codex_usage\n"
)

func codexEnv(t *testing.T, hostBody string) (tickEnv, string) {
	t.Helper()
	host := filepath.Join(t.TempDir(), "host.toml")
	if err := os.WriteFile(host, []byte(hostBody), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	return tickEnv{HostToml: host, StateDir: dir}, dir
}

func TestSyncCodexLimitsWritesTable(t *testing.T) {
	env, dir := codexEnv(t, codexBothKeys)
	var errOut bytes.Buffer
	if syncCodexLimits(env, &errOut) {
		t.Fatalf("failed: %q", errOut.String())
	}
	got, present, err := usage.ResolveHostLimits("", dir)
	if err != nil || !present || got.Session == nil || *got.Session != 40 || got.Week == nil || *got.Week != 60 {
		t.Errorf("ResolveHostLimits = %+v, %v, %v; want 40 and 60", got, present, err)
	}
	b, err := os.ReadFile(filepath.Join(dir, usage.CodexLimitsFile))
	if err != nil || string(b) != codexBothKeys {
		t.Errorf("file = %q, %v; want %q", b, err, codexBothKeys)
	}
}

func TestSyncCodexLimitsRemovesWhenTableGone(t *testing.T) {
	env, dir := codexEnv(t, "[dispatch]\nrepos = []\n")
	path := filepath.Join(dir, usage.CodexLimitsFile)
	if err := os.WriteFile(path, []byte(codexBothKeys), 0o600); err != nil {
		t.Fatal(err)
	}
	if syncCodexLimits(env, &bytes.Buffer{}) {
		t.Fatal("failed")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stale file stays: %v", err)
	}
}

func TestSyncCodexLimitsNoFileNoError(t *testing.T) {
	env, _ := codexEnv(t, "")
	var errOut bytes.Buffer
	if syncCodexLimits(env, &errOut) || errOut.Len() != 0 {
		t.Errorf("failed with %q", errOut.String())
	}
}

func TestSyncCodexLimitsUnreadableWritesMarker(t *testing.T) {
	env, dir := codexEnv(t, codexBroken)
	var errOut bytes.Buffer
	if !syncCodexLimits(env, &errOut) {
		t.Fatal("want failed")
	}
	if errOut.Len() == 0 || bytes.Count(errOut.Bytes(), []byte("\n")) != 1 {
		t.Errorf("errOut = %q, want one line", errOut.String())
	}
	if _, _, err := usage.ResolveHostLimits("", dir); err == nil {
		t.Error("ResolveHostLimits: want an error from the marker")
	}
}

func TestSyncCodexLimitsPathMatchesReader(t *testing.T) {
	// The run reads LIGHTHOUSE_STATE_DIR from its carrier; the tick must write there.
	state := testpath.Abs("state")
	env := tickEnv{StateDir: state}
	written, err := env.stateDir()
	if err != nil {
		t.Fatal(err)
	}
	c, err := workplace.NewCarrier(workplace.LaunchSpec{
		SessionID: "11111111-2222-4333-8444-555555555555", Mode: "start",
		InstructionsFile: testpath.Abs("i.md"), Prompt: "p",
	}, written, "", time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Env["LIGHTHOUSE_STATE_DIR"]; got != written {
		t.Errorf("carrier LIGHTHOUSE_STATE_DIR = %q, tick writes to %q", got, written)
	}
}

func TestRunTickBrokenHostTomlWritesCodexMarker(t *testing.T) {
	env, db := tickFixture(t)
	if err := os.WriteFile(env.HostToml, []byte(codexBroken), 0o600); err != nil {
		t.Fatal(err)
	}
	var errOut bytes.Buffer
	if err := tick(context.Background(), env, db, &errOut); err == nil {
		t.Fatal("tick: want the host.toml error")
	}
	if _, err := os.Stat(filepath.Join(env.StateDir, usage.CodexLimitsFile)); err != nil {
		t.Errorf("marker missing: %v", err)
	}
}
