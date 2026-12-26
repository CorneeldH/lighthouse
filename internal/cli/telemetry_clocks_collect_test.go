package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

const clocksHeading = "Clocks"

// clockLines returns the lines after the Clocks heading.
func clockLines(t *testing.T, out string) []string {
	t.Helper()
	_, after, ok := strings.Cut(out, "\n"+clocksHeading)
	if !ok {
		t.Fatalf("output lacks a %q heading:\n%s", clocksHeading, out)
	}
	lines := strings.Split(strings.TrimRight(after, "\n"), "\n")
	return lines[1:]
}

func TestTrajectoryShowsClocks(t *testing.T) {
	r := newTRRig(t, true)
	code, out, errOut := r.run(r.base("7")...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	lines := clockLines(t, out)
	if len(lines) != 8 {
		t.Fatalf("clock lines = %d, want 8:\n%s", len(lines), out)
	}
	for _, want := range []string{"dev_interventions 1 intervention measured", "agent_cost not_measurable no_usage",
		"dev_verification not_measurable no_source"} {
		if !strings.Contains(out, want+"\n") {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	for _, banned := range []string{"total", "sum"} {
		if strings.Contains(strings.ToLower(out), banned) {
			t.Errorf("output holds %q:\n%s", banned, out)
		}
	}
	if n := clockRows(t, r, 7); n != 8 {
		t.Errorf("stored clock rows = %d; want 8", n)
	}
}

func TestTrajectoryJSONHasEightClocks(t *testing.T) {
	r := newTRRig(t, true)
	code, out, errOut := r.run(append(r.base("7"), "--json")...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	var clocks []map[string]any
	if err := json.Unmarshal(doc["clocks"], &clocks); err != nil || len(clocks) != 8 {
		t.Fatalf("clocks = %s (%v); want eight elements", doc["clocks"], err)
	}
	for k := range doc {
		if strings.Contains(k, "total") || strings.Contains(k, "sum") {
			t.Errorf("JSON key %q adds clocks up", k)
		}
	}
}

// A reopened issue: the forge reports its last close, and lead_from_created runs to that close.
func TestTrajectoryClocksUseForgeLastClose(t *testing.T) {
	r := newTRRig(t, true)
	r.fake.issue = forge.Issue{Number: 7, State: "closed", CreatedAt: trAt(-60), ClosedAt: trAt(150)}
	if code, _, errOut := r.run(r.base("7")...); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	c := storedClock(t, r, 7, telemetry.ClockLeadFromCreated)
	if c.State != telemetry.ClockMeasured || c.Value != 210*60 {
		t.Errorf("lead_from_created = %+v; want measured 12600 (created -60 to the last close at 150)", c)
	}
}

// The first add of the in-progress label starts lead_from_todo, before the run fallback.
func TestTrajectoryClocksTodoFromLabel(t *testing.T) {
	r := newTRRig(t, true)
	repo, err := repoconfig.Load(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	r.fake.labels = []forge.LabelEvent{{Label: repo.Labels.StatusInProgress, Added: true, At: trAt(-30)}}
	if code, _, errOut := r.run(r.base("7")...); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if c := storedClock(t, r, 7, telemetry.ClockLeadFromTodo); c.Value != 230*60 {
		t.Errorf("lead_from_todo = %+v; want 13800 (label at -30 to now at 200)", c)
	}
}

func clockRows(t *testing.T, r *trRig, issue int) int {
	t.Helper()
	return len(storedClocks(t, r, issue))
}

func storedClock(t *testing.T, r *trRig, issue int, name telemetry.ClockName) telemetry.Clock {
	t.Helper()
	for _, c := range storedClocks(t, r, issue) {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no stored clock %s for issue %d", name, issue)
	return telemetry.Clock{}
}

func storedClocks(t *testing.T, r *trRig, issue int) []telemetry.Clock {
	t.Helper()
	ctx := context.Background()
	st, err := store.OpenShared(ctx, r.db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	tid, ok, err := telemetry.FindTrajectoryID(ctx, st.DB, "o/r", issue)
	if err != nil || !ok {
		t.Fatalf("FindTrajectoryID %d = %v, %v", issue, ok, err)
	}
	clocks, err := telemetry.LoadClocks(ctx, st.DB, tid)
	if err != nil {
		t.Fatal(err)
	}
	return clocks
}

// addTrajectory gives the rig a released run on issue in repo, which creates its trajectory.
func (r *trRig) addTrajectory(repo string, issue int) {
	r.t.Helper()
	ctx := context.Background()
	st, err := store.OpenShared(ctx, r.db)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	run, err := runs.Take(ctx, st.DB, runs.Claim{Repo: repo, Issue: issue, SessionID: runs.NewSessionID(),
		Mode: "resume", Trigger: "handoff", TriggerKey: "start:x", Now: trAt(0)})
	if err != nil {
		r.t.Fatal(err)
	}
	if err := runs.Release(ctx, st.DB, run.ID, runs.Done, "", trAt(20)); err != nil {
		r.t.Fatal(err)
	}
}

func (r *trRig) collectClocks() (int, string, string) {
	r.t.Helper()
	tel := &cobra.Command{Use: "telemetry"}
	tel.AddCommand(newTelemetryClocksCommand(r.env()))
	return r.exec(tel, []string{"telemetry", "clocks", "collect", "--repo-dir", r.dir, "--db", r.db})
}

// Two trajectories of the repo get eight clocks each; a second pass adds no row, and a
// trajectory of another repo is left alone.
func TestClocksCollectFillsAll(t *testing.T) {
	r := newTRRig(t, true)
	r.addTrajectory("o/r", 8)
	r.addTrajectory("x/y", 9)
	for pass := 1; pass <= 2; pass++ {
		if code, out, errOut := r.collectClocks(); code != 0 || !strings.Contains(out, "clocks: 2 measured, 0 skipped") {
			t.Fatalf("pass %d: exit %d, stdout %q, stderr %q", pass, code, out, errOut)
		}
		if n := allClockRows(t, r); n != 16 {
			t.Errorf("pass %d: rows = %d; want 16", pass, n)
		}
	}
}

// A forge error on one issue skips that issue with a stderr line and measures the rest.
func TestClocksCollectSkipsFailingIssue(t *testing.T) {
	r := newTRRig(t, true)
	r.addTrajectory("o/r", 8)
	r.fake.failIssue = 7
	code, out, errOut := r.collectClocks()
	if code != 0 || !strings.Contains(out, "clocks: 1 measured, 1 skipped") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if !strings.Contains(errOut, "skip issue 7") || !strings.Contains(errOut, "forge down") {
		t.Errorf("stderr %q; want the skip of issue 7 with its reason", errOut)
	}
	if clockRows(t, r, 8) != 8 || allClockRows(t, r) != 8 {
		t.Errorf("want 8 rows, all of issue 8")
	}
}

func allClockRows(t *testing.T, r *trRig) int {
	t.Helper()
	st, err := store.OpenShared(context.Background(), r.db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	var n int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM trajectory_clocks`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
