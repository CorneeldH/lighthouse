package reflect

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Classification: io (real git with a bare origin, the fake forge, a real database). The
// regression surface is where the new window starts (the end of the last round, kept in a marker
// or in a run row), its floor and ceiling, the legacy document, and the double gate. Each test
// names the production change that makes it fail.

const (
	dateOct1  = "2026-10-01"
	dateOct20 = "2026-10-20"
	legacyDoc = "docs/developer/reflect/2026-10-19-skill-kandidaten.md"
	recent    = "2026-11-10T10:00:00Z"
	two       = int64(2)
)

var (
	floorNew = now.AddDate(0, 0, -14) // window_min_days: the newest a window may start
	ceilNew  = now.AddDate(0, 0, -90) // window_max_days: the oldest
)

// doneRun is a closed reflect run whose verdict says it looked up to until.
func doneRun(until string) runs.Row {
	v := scheduled.Verdict{RunID: "reflect-x", Window: &scheduled.Window{Until: until}}
	return runs.Row{Schedule: Name, Outcome: runs.Done, Verdict: scheduled.Record{Verdict: v}.Encode()}
}

func at(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.RFC3339, s)
	if err != nil {
		d, err = time.Parse(time.DateOnly, s)
	}
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestWindowNewFromMarkerUntil(t *testing.T) {
	// Fails if the start ignores the marker or the run row, takes the older of the two instead of
	// the later, takes an older issue than the youngest, or skips the floor or the ceiling.
	for name, tc := range map[string]struct {
		setup func(r *rig)
		want  time.Time
	}{
		"later of marker and run": {func(r *rig) {
			r.issue(7, "closed", "2026-10-21T05:00:00Z", dateOct20)
			r.history = []runs.Row{doneRun("2026-10-25T00:00:00Z")}
		}, at(t, "2026-10-25")},
		"marker alone":        {func(r *rig) { r.issue(7, "open", "2026-10-21T05:00:00Z", dateOct20) }, at(t, dateOct20)},
		"run alone, no issue": {func(r *rig) { r.history = []runs.Row{doneRun("2026-10-25T00:00:00Z")} }, at(t, "2026-10-25")},
		"youngest issue only": {func(r *rig) {
			r.issue(7, "closed", "2026-09-01T05:00:00Z", "2026-11-01")
			r.issue(8, "open", "2026-10-21T05:00:00Z", dateOct1)
		}, at(t, dateOct1)},
		"failed and open runs do not count": {func(r *rig) {
			failed := doneRun("2026-11-01T00:00:00Z")
			failed.Outcome = runs.Failed
			open := doneRun("2026-11-02T00:00:00Z")
			open.Open, open.Outcome = true, ""
			r.history = []runs.Row{failed, open}
		}, floorNew},
		"floor":       {func(r *rig) { r.issue(7, "open", "2026-11-16T05:00:00Z", "2026-11-15") }, floorNew},
		"ceiling":     {func(r *rig) { r.issue(7, "open", "2026-05-02T05:00:00Z", "2026-05-01") }, ceilNew},
		"nothing yet": {func(*rig) {}, floorNew},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			tc.setup(r)
			from, lookback, err := bind(t, nil).windows(context.Background(), r.env())
			if err != nil {
				t.Fatal(err)
			}
			if !from.Equal(tc.want) || !lookback.Equal(ceilNew) {
				t.Errorf("windows = %s, %s; want %s, %s", from, lookback, tc.want, ceilNew)
			}
		})
	}
}

func TestWindowLegacyDocOnce(t *testing.T) {
	// Fails if the old document is no start for a repo that never had a reflect issue, or still
	// counts once an issue exists.
	for name, tc := range map[string]struct {
		issue bool
		want  time.Time
	}{
		"without a reflect issue": {false, at(t, "2026-10-19")},
		"with a reflect issue":    {true, at(t, dateOct1)},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			put(t, r.repo, legacyDoc, "x\n")
			put(t, r.repo, "docs/developer/reflect/2026-09-01-skill-kandidaten.md", "x\n")
			r.commit("rounds")
			if tc.issue {
				r.issue(7, "closed", "2026-10-02T05:00:00Z", dateOct1)
			}
			from, _, err := bind(t, nil).windows(context.Background(), r.env())
			if err != nil || !from.Equal(tc.want) {
				t.Errorf("windows = %s, %v; want %s", from, err, tc.want)
			}
		})
	}
}

// findings seeds n findings of component in repo, recorded at recorded.
func (r *rig) findings(repo, component string, n int, recorded string) {
	r.t.Helper()
	r.seq++
	traj := trajectory(r.t, r.db, repo, r.seq)
	for i := range n {
		insertFinding(r.t, r.db, fRow{id: fmt.Sprintf("%s-%s-%d-%s", repo, component, i, recorded), comp: component,
			key: "f1", recorded: recorded, path: "none", traj: traj})
	}
}

func (r *rig) sessions(n int) {
	for i := range n {
		r.session(fmt.Sprintf("s%d", i), 1, "hello")
	}
}

var gateParams = map[string]any{"min_sessions": int64(3), "min_findings": two}

func gate(t *testing.T, r *rig) scheduled.Verdict {
	t.Helper()
	v, err := bind(t, gateParams).Gate(context.Background(), r.env())
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestGateRunsOnFindingsAlone(t *testing.T) {
	// Fails if the gate demands the sessions as well as the findings (`and` instead of `of`).
	r := newRig(t)
	r.findings("o/r", compPR, 2, recent)
	if v := gate(t, r); v.Skip != "" {
		t.Errorf("Skip = %q, want a run on 2 findings and no sessions", v.Skip)
	}
}

func TestGateRunsOnSessionsAlone(t *testing.T) {
	// Fails if the gate demands the findings as well as the sessions.
	r := newRig(t)
	r.sessions(3)
	if v := gate(t, r); v.Skip != "" {
		t.Errorf("Skip = %q, want a run on 3 sessions and no findings", v.Skip)
	}
}

func TestGateSkipNamesBothCounts(t *testing.T) {
	// Fails if the reason names one count, drops a minimum or the number of days.
	r := newRig(t)
	r.sessions(2)
	r.findings("o/r", compPlan, 1, recent)
	v := gate(t, r)
	want := "2 new sessions (min 3), 1 new findings (min 2) in the last 14 days"
	if v.Skip != want {
		t.Errorf("Skip = %q, want %q", v.Skip, want)
	}
}

func TestGateIgnoresScheduledSessionsAndThoseBeforeTheNewWindow(t *testing.T) {
	// Fails if a reflect round's own session counts as new material, or the window is not applied.
	r := newRig(t)
	r.history = []runs.Row{{SessionID: "own", Trigger: runs.TriggerScheduled, Schedule: Name}}
	r.session("own", 1, "x")
	r.session("old", 40, "x")
	r.session("a", 2, "x")
	r.session("b", 3, "x")
	if v := gate(t, r); v.Skip == "" || !strings.HasPrefix(v.Skip, "2 new sessions") {
		t.Fatalf("Skip = %q, want a skip on 2 sessions", v.Skip)
	}
}

func TestGateCountsOnlyCorpusComponents(t *testing.T) {
	// Fails if a task review, a finding of another repo or one before the new window counts.
	r := newRig(t)
	r.findings("o/r", compTask, 5, recent)
	r.findings("o/other", compPR, 5, recent)
	r.findings("o/r", compPR, 5, "2026-10-01T10:00:00Z")
	if v := gate(t, r); !strings.Contains(v.Skip, "0 new findings") {
		t.Errorf("Skip = %q, want 0 new findings", v.Skip)
	}
}

func TestGateReturnsRunIDAndWindow(t *testing.T) {
	// Fails if the verdict lacks the run id or the window, or loses them in the run row, which is
	// the only place Check and the next window read them from.
	r := newRig(t)
	r.sessions(3)
	v := gate(t, r)
	rec, err := scheduled.DecodeRecord(scheduled.Record{Verdict: v}.Encode())
	if err != nil {
		t.Fatal(err)
	}
	got := rec.Verdict
	if got.RunID != "reflect-20261118T0400" || got.Window == nil {
		t.Fatalf("verdict = %+v, want RunID reflect-20261118T0400 and a window", got)
	}
	w := *got.Window
	want := scheduled.Window{NewFrom: floorNew.Format(time.RFC3339), LookbackFrom: ceilNew.Format(time.RFC3339), Until: now.Format(time.RFC3339)}
	if w != want {
		t.Errorf("window = %+v, want %+v", w, want)
	}
}

func TestGateMissingSkillIsErrorNotSkip(t *testing.T) {
	// Review focus 7. Fails if a repo on an older pack gets a skip (and so never an upgrade hint)
	// instead of an error.
	r := newRig(t)
	gitIn(t, r.repo, "rm", "-q", skillPath)
	r.commit("older pack")
	v, err := bind(t, gateParams).Gate(context.Background(), r.env())
	if err == nil || !strings.Contains(err.Error(), "COULD NOT CHECK: /lighthouse-reflect is not installed") || v.Skip != "" {
		t.Errorf("Gate = %+v, %v; want a COULD NOT CHECK error and no skip", v, err)
	}
}

func TestGateWithoutAForgeIsAnError(t *testing.T) {
	r := newRig(t)
	r.noForge = true
	if _, err := bind(t, gateParams).Gate(context.Background(), r.env()); err == nil {
		t.Error("Gate without a forge: want an error, the window needs the issues")
	}
}

func TestLaunchCarriesCorpusAndResultPathAndNoBash(t *testing.T) {
	r := newRig(t)
	plan, err := bind(t, nil).Launch(scheduled.Verdict{}, r.env())
	if err != nil {
		t.Fatal(err)
	}
	want := "/lighthouse-reflect --corpus .lighthouse/run/reflect-corpus.json --out reflect-result.md"
	if plan.Command != want {
		t.Errorf("Command = %q, want %q", plan.Command, want)
	}
	if slices.Contains(plan.Tools, "Bash") || plan.MaxRuntime != time.Hour {
		t.Errorf("plan = %+v: no Bash, one hour", plan)
	}
	if !strings.Contains(plan.Instructions, "only `reflect-result.md`") || !strings.Contains(plan.Instructions, "Do NOT create a git commit") {
		t.Errorf("instructions lack the result path or the unattended rules: %q", plan.Instructions)
	}
}
