package dispatch

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/runs"
)

const (
	otelTestRepo     = "o/r"
	otelTestSession  = "sess-823"
	otelTestEndpoint = "http://127.0.0.1:4318"
	otelAttrsKey     = "OTEL_RESOURCE_ATTRIBUTES"
	otelChainAttr    = "lighthouse.chain_part="
)

// otelFixture is a database with one claimed issue run and an Env that points at a temporary
// state dir and a user settings file that does not exist, so no test reads the real one.
type otelFixture struct {
	db    *sql.DB
	runID int64
	ap    applier
}

func newOtelFixture(t *testing.T, endpoint string, scheduled bool) otelFixture {
	t.Helper()
	db := openApplyDB(t, filepath.Join(t.TempDir(), "l.db"))
	claim := runs.Claim{Repo: otelTestRepo, Issue: 823, Mode: modeStart, Trigger: triggerHandoff,
		TriggerKey: "start:823", Now: applyNow}
	if scheduled {
		claim = runs.Claim{Repo: otelTestRepo, Schedule: "nightly", Mode: modeStart, Trigger: runs.TriggerScheduled,
			TriggerKey: runs.TriggerScheduled + ":nightly:1", Now: applyNow}
	}
	run, err := runs.Take(context.Background(), db, claim)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	env := Env{DB: db, StateDir: dir, OtelEndpoint: endpoint,
		UserClaudeSettings: filepath.Join(dir, "absent-settings.json"),
		Getenv:             func(string) string { return "" }}
	return otelFixture{db: db, runID: run.ID, ap: applier{env: env}}
}

func (f otelFixture) issueRun(prompt string) otelRun {
	return otelRun{RunID: f.runID, Session: otelTestSession, Repo: otelTestRepo, Issue: 823, Prompt: prompt}
}

// resourceAttrs returns OTEL_RESOURCE_ATTRIBUTES of the settings file at path.
func resourceAttrs(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return s.Env[otelAttrsKey]
}

func (f otelFixture) storedTraceID(t *testing.T) string {
	t.Helper()
	id, err := runs.TraceID(context.Background(), f.db, f.runID)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOtelForDisabled(t *testing.T) {
	t.Parallel()
	f := newOtelFixture(t, "", false)
	file, tp, err := f.ap.otelFor(context.Background(), f.issueRun("/lighthouse-start-issue 823"))
	if err != nil || file != "" || tp != "" {
		t.Fatalf("got %q %q %v, want empty", file, tp, err)
	}
	if _, err := os.Stat(filepath.Join(f.ap.env.StateDir, "runs", otelTestSession, "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("settings file written while disabled: %v", err)
	}
	if id := f.storedTraceID(t); id != "" {
		t.Fatalf("trace id %q recorded while disabled", id)
	}
}

func TestOtelForWritesSettings(t *testing.T) {
	t.Parallel()
	f := newOtelFixture(t, otelTestEndpoint, false)
	file, tp, err := f.ap.otelFor(context.Background(), f.issueRun("/lighthouse-start-issue 823"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want 0600", info.Mode().Perm())
	}
	attrs := resourceAttrs(t, file)
	for _, want := range []string{"lighthouse.run_id=" + strconv.FormatInt(f.runID, 10), "lighthouse.issue=823",
		"lighthouse.lane=standard", "lighthouse.repo=" + otelTestRepo} {
		if !strings.Contains(attrs, want) {
			t.Errorf("attributes %q miss %q", attrs, want)
		}
	}
	id := f.storedTraceID(t)
	if len(id) != 32 || !strings.HasPrefix(tp, "00-"+id+"-") {
		t.Fatalf("traceparent %q does not carry stored trace id %q", tp, id)
	}
}

func TestOtelForSettingsOutsideOtelDir(t *testing.T) {
	t.Parallel()
	f := newOtelFixture(t, otelTestEndpoint, false)
	file, _, err := f.ap.otelFor(context.Background(), f.issueRun(""))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(f.ap.env.StateDir, "runs", otelTestSession, "settings.json"); file != want {
		t.Fatalf("settings file %q, want %q", file, want)
	}
	otelDir := filepath.Join(f.ap.env.StateDir, "otel")
	if rel, err := filepath.Rel(otelDir, file); err == nil && !strings.HasPrefix(rel, "..") {
		t.Fatalf("settings file %q lies under the otel dir %q", file, otelDir)
	}
}

func TestOtelForChainPart(t *testing.T) {
	t.Parallel()
	cases := []struct {
		prompt string
		want   string // "" is: no chain_part attribute
	}{
		{"/superpowers:executing-plans 5", otelChainAttr + "lane"},
		{"/lighthouse-start-issue 5", ""},
		{"", ""},
		{"/", ""},
	}
	for _, c := range cases {
		t.Run(c.prompt, func(t *testing.T) {
			f := newOtelFixture(t, otelTestEndpoint, false)
			file, _, err := f.ap.otelFor(context.Background(), f.issueRun(c.prompt))
			if err != nil {
				t.Fatal(err)
			}
			attrs := resourceAttrs(t, file)
			if c.want == "" && strings.Contains(attrs, otelChainAttr) {
				t.Fatalf("attributes %q carry a chain part", attrs)
			}
			if c.want != "" && !strings.Contains(attrs, c.want) {
				t.Fatalf("attributes %q miss %q", attrs, c.want)
			}
		})
	}
}

func TestOtelForNativeLane(t *testing.T) {
	t.Parallel()
	f := newOtelFixture(t, otelTestEndpoint, false)
	r := f.issueRun("")
	r.Native = true
	file, _, err := f.ap.otelFor(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if attrs := resourceAttrs(t, file); !strings.Contains(attrs, "lighthouse.lane=native") {
		t.Fatalf("attributes %q miss the native lane", attrs)
	}
}

func TestOtelForScheduledLane(t *testing.T) {
	t.Parallel()
	f := newOtelFixture(t, otelTestEndpoint, true)
	file, _, err := f.ap.otelFor(context.Background(),
		otelRun{RunID: f.runID, Session: otelTestSession, Repo: otelTestRepo, Scheduled: true})
	if err != nil {
		t.Fatal(err)
	}
	attrs := resourceAttrs(t, file)
	if !strings.Contains(attrs, "lighthouse.lane=scheduled") || strings.Contains(attrs, "lighthouse.issue=") {
		t.Fatalf("attributes %q: want lane scheduled and no issue", attrs)
	}
}

func TestOtelForKeepsUserAttrs(t *testing.T) {
	t.Parallel()
	f := newOtelFixture(t, otelTestEndpoint, false)
	user := `{"env":{"OTEL_RESOURCE_ATTRIBUTES":"team=core,lighthouse.lane=spoofed"}}`
	if err := os.WriteFile(f.ap.env.UserClaudeSettings, []byte(user), 0o600); err != nil {
		t.Fatal(err)
	}
	file, _, err := f.ap.otelFor(context.Background(), f.issueRun(""))
	if err != nil {
		t.Fatal(err)
	}
	attrs := resourceAttrs(t, file)
	if !strings.HasPrefix(attrs, "team=core,") || strings.Contains(attrs, "spoofed") {
		t.Fatalf("attributes %q: want the user's team kept and our lane winning", attrs)
	}
}

func TestUserClaudeSettingsHonoursConfigDir(t *testing.T) {
	t.Parallel()
	const home, configDir = "/home/u", "/cfg/claude"
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"config dir", map[string]string{"HOME": home, "CLAUDE_CONFIG_DIR": configDir}, filepath.Join(configDir, "settings.json")},
		{"home", map[string]string{"HOME": home}, filepath.Join(home, ".claude", "settings.json")},
		{"neither", map[string]string{}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ap := applier{env: Env{Getenv: func(k string) string { return c.env[k] }}}
			if got := ap.userClaudeSettings(); got != c.want {
				t.Fatalf("userClaudeSettings = %q, want %q", got, c.want)
			}
		})
	}
}

func TestOtelForSkipsNonLocal(t *testing.T) {
	t.Parallel()
	f := newOtelFixture(t, otelTestEndpoint, false)
	r := f.issueRun("")
	r.Node = "node-b"
	file, tp, err := f.ap.otelFor(context.Background(), r)
	if err != nil || file != "" || tp != "" {
		t.Fatalf("got %q %q %v, want empty for a run on another node", file, tp, err)
	}
	if id := f.storedTraceID(t); id != "" {
		t.Fatalf("trace id %q recorded for a run on another node", id)
	}
}

func TestOtelForWriteFailureRecordsNoTraceID(t *testing.T) {
	t.Parallel()
	f := newOtelFixture(t, otelTestEndpoint, false)
	// A directory where the settings file goes makes the write fail.
	if err := os.MkdirAll(filepath.Join(f.ap.env.StateDir, "runs", otelTestSession, "settings.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.ap.otelFor(context.Background(), f.issueRun("")); err == nil {
		t.Fatal("otelFor succeeded with a directory in place of the settings file")
	}
	if id := f.storedTraceID(t); id != "" {
		t.Fatalf("trace id %q recorded for a run that starts without OTel", id)
	}
}

func TestOtelForReusesTraceID(t *testing.T) {
	t.Parallel()
	f := newOtelFixture(t, otelTestEndpoint, false)
	_, first, err := f.ap.otelFor(context.Background(), f.issueRun(""))
	if err != nil {
		t.Fatal(err)
	}
	_, second, err := f.ap.otelFor(context.Background(), f.issueRun(""))
	if err != nil {
		t.Fatal(err)
	}
	id := f.storedTraceID(t)
	if !strings.HasPrefix(first, "00-"+id+"-") || !strings.HasPrefix(second, "00-"+id+"-") {
		t.Fatalf("restart changed the trace: %q then %q, stored %q", first, second, id)
	}
}

func TestApplyStartCarriesOtel(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.env.OtelEndpoint = otelTestEndpoint
	h.env.UserClaudeSettings = filepath.Join(h.env.StateDir, "absent-settings.json")
	if _, err := Apply(context.Background(), h.env, []Action{startAction()}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(h.wp.spawned) != 1 {
		t.Fatalf("spawned %d, want 1", len(h.wp.spawned))
	}
	spec := h.wp.spawned[0]
	if spec.SettingsFile != filepath.Join(h.env.StateDir, "runs", freshSession, "settings.json") || spec.Traceparent == "" {
		t.Fatalf("spec settings %q traceparent %q: want both set", spec.SettingsFile, spec.Traceparent)
	}
}

func TestApplyStartOtelErrorStartsWithout(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.env.OtelEndpoint = otelTestEndpoint
	h.env.UserClaudeSettings = filepath.Join(h.env.StateDir, "absent-settings.json")
	// A directory where the settings file goes makes only the OTel write fail.
	if err := os.MkdirAll(filepath.Join(h.env.StateDir, "runs", freshSession, "settings.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	res, err := Apply(context.Background(), h.env, []Action{startAction()})
	if err != nil || res.Started != 1 || len(h.wp.spawned) != 1 {
		t.Fatalf("Apply: %v, started %d, spawned %d: want a start without OTel", err, res.Started, len(h.wp.spawned))
	}
	if spec := h.wp.spawned[0]; spec.SettingsFile != "" || spec.Traceparent != "" {
		t.Fatalf("spec carries OTel after an error: %q %q", spec.SettingsFile, spec.Traceparent)
	}
	if !strings.Contains(h.out.String(), "start without OTel") {
		t.Fatalf("log %q misses the OTel line", h.out.String())
	}
}

func TestApplyScheduledStartCarriesOtel(t *testing.T) {
	t.Parallel()
	h, _, _ := scheduledHarness(t)
	h.env.OtelEndpoint = otelTestEndpoint
	h.env.UserClaudeSettings = filepath.Join(h.env.StateDir, "absent-settings.json")
	if _, err := Apply(context.Background(), h.env, []Action{scheduledStart()}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(h.wp.spawned) != 1 {
		t.Fatalf("spawned %d, want 1", len(h.wp.spawned))
	}
	spec := h.wp.spawned[0]
	if spec.SettingsFile == "" || spec.Traceparent == "" {
		t.Fatalf("spec settings %q traceparent %q: want both set", spec.SettingsFile, spec.Traceparent)
	}
	if attrs := resourceAttrs(t, spec.SettingsFile); !strings.Contains(attrs, "lighthouse.lane=scheduled") {
		t.Fatalf("attributes %q miss the scheduled lane", attrs)
	}
}
