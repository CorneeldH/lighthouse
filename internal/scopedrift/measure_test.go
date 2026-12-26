package scopedrift

import (
	"context"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

var fixedNow = time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)

func testTrajectory() Trajectory {
	return Trajectory{ID: 7, Repo: "o/r", Issue: 855, Branch: "issue-855-x"}
}

// fakeDeps is a fully measurable trajectory; a test breaks one dependency.
func fakeDeps() Deps {
	return Deps{
		Now:       func() time.Time { return fixedNow },
		PlanTexts: func(context.Context, Trajectory) ([]string, bool, error) { return []string{"change a.go"}, true, nil },
		PRFiles: func(context.Context, string) ([]string, int, bool, error) {
			return []string{"a.go", "b.go", "c.go"}, 12, true, nil
		},
		Signals: func(context.Context, Trajectory) ([]reading.ScopeSignals, int, int, error) {
			return []reading.ScopeSignals{{}}, 1, 1, nil
		},
		IsGenerated: func(string) bool { return false },
	}
}

func byName(recs []telemetry.ScoreRecord) map[string]telemetry.ScoreRecord {
	m := map[string]telemetry.ScoreRecord{}
	for _, r := range recs {
		m[r.Name] = r
	}
	return m
}

func wantUnmeasurable(t *testing.T, d Deps, tr Trajectory, label string) {
	t.Helper()
	recs, err := Measure(context.Background(), d, tr)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].Name != "scope.unmeasurable" || recs[0].Label != label || recs[0].Value != nil {
		t.Fatalf("want one scope.unmeasurable %q, got %+v", label, recs)
	}
}

func TestMeasureNoPlanIsUnmeasurableNotZero(t *testing.T) {
	d := fakeDeps()
	d.PlanTexts = func(context.Context, Trajectory) ([]string, bool, error) { return nil, false, nil }
	wantUnmeasurable(t, d, testTrajectory(), "no_plan")
}

func TestMeasureUnreadablePlan(t *testing.T) {
	d := fakeDeps()
	d.PlanTexts = func(context.Context, Trajectory) ([]string, bool, error) { return nil, false, nil }
	tr := testTrajectory()
	tr.PlanPath = ".lighthouse/work/plans/x.md"
	wantUnmeasurable(t, d, tr, "unreadable_plan")
}

func TestMeasureNoPR(t *testing.T) {
	d := fakeDeps()
	d.PRFiles = func(context.Context, string) ([]string, int, bool, error) { return nil, 0, false, nil }
	wantUnmeasurable(t, d, testTrajectory(), "no_pr")
}

func TestMeasureNoSession(t *testing.T) {
	d := fakeDeps()
	d.Signals = func(context.Context, Trajectory) ([]reading.ScopeSignals, int, int, error) { return nil, 0, 2, nil }
	wantUnmeasurable(t, d, testTrajectory(), "no_session")
}

func TestMeasureCountsOutsideFiles(t *testing.T) {
	recs, err := Measure(context.Background(), fakeDeps(), testTrajectory())
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 4 {
		t.Fatalf("want 4 records, got %+v", recs)
	}
	r := byName(recs)["scope.files_outside_plan"]
	if r.Value == nil || *r.Value != 2 {
		t.Fatalf("files_outside_plan = %v, want 2", r.Value)
	}
	if r.SubjectKind != telemetry.SubjectTrajectory || r.SubjectID != "7" || r.Annotator != telemetry.AnnotatorCode || r.Source != "scope" {
		t.Fatalf("wrong subject or origin: %+v", r)
	}
}

func ignoreCandidates(t *testing.T, sig []reading.ScopeSignals) float64 {
	t.Helper()
	d := fakeDeps()
	d.Signals = func(context.Context, Trajectory) ([]reading.ScopeSignals, int, int, error) {
		return sig, len(sig), len(sig), nil
	}
	recs, err := Measure(context.Background(), d, testTrajectory())
	if err != nil {
		t.Fatal(err)
	}
	return *byName(recs)["scope.ignore_candidates"].Value
}

func TestMeasureIgnoreOnlyWithoutHandoffOrIssue(t *testing.T) {
	if got := ignoreCandidates(t, []reading.ScopeSignals{{IgnoreMarks: 1, Handoffs: 1}}); got != 0 {
		t.Fatalf("marker with handoff = %v, want 0", got)
	}
	if got := ignoreCandidates(t, []reading.ScopeSignals{{IgnoreMarks: 1}}); got != 1 {
		t.Fatalf("marker alone = %v, want 1", got)
	}
}

func TestMeasureIgnorePerSession(t *testing.T) {
	got := ignoreCandidates(t, []reading.ScopeSignals{{Handoffs: 1}, {IgnoreMarks: 1}})
	if got != 1 {
		t.Fatalf("handoff in another session suppressed the marker: %v, want 1", got)
	}
}

func TestMeasureSumsHandoffsAndIssues(t *testing.T) {
	d := fakeDeps()
	d.Signals = func(context.Context, Trajectory) ([]reading.ScopeSignals, int, int, error) {
		return []reading.ScopeSignals{{Handoffs: 1, NewIssues: 2}, {Handoffs: 3}}, 2, 3, nil
	}
	r := byName(mustMeasure(t, d))
	if *r["scope.handoffs"].Value != 4 || *r["scope.new_issues"].Value != 2 {
		t.Fatalf("sums wrong: %+v", r)
	}
}

func mustMeasure(t *testing.T, d Deps) []telemetry.ScoreRecord {
	t.Helper()
	recs, err := Measure(context.Background(), d, testTrajectory())
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

func TestMeasureSourceIDStable(t *testing.T) {
	r := byName(mustMeasure(t, fakeDeps()))
	if got := r["scope.handoffs"].SourceID; got != "o/r:855:scope.handoffs" {
		t.Fatalf("source id = %q", got)
	}
	d := fakeDeps()
	d.PRFiles = func(context.Context, string) ([]string, int, bool, error) { return nil, 0, false, nil }
	if got := mustMeasure(t, d)[0].SourceID; got != "o/r:855:scope.unmeasurable:no_pr" {
		t.Fatalf("unmeasurable source id = %q", got)
	}
}
