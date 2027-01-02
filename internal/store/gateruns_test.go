package store

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/levellog"
)

const foldedGate = "main-commit-gate"

var gateRunsBase = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func gateRunsStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func recordRuns(t *testing.T, s *Store, repo string, es ...levellog.RunEntry) {
	t.Helper()
	if err := s.RecordGateRuns(context.Background(), repo, es); err != nil {
		t.Fatal(err)
	}
}

func totalsSince(t *testing.T, s *Store, repo string, since time.Time) map[string]GateRunTotal {
	t.Helper()
	got, err := s.GateRunTotals(context.Background(), repo, since)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func wantTotals(t *testing.T, got, want map[string]GateRunTotal) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("totals = %+v, want %+v", got, want)
	}
}

func singleRuns(t *testing.T, s *Store) int {
	t.Helper()
	var n int
	if err := s.DB.QueryRow(`SELECT count(*) FROM gate_runs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// oneOfEach is a run per outcome, a day apart from gateRunsBase back, and a run of another gate.
func oneOfEach() []levellog.RunEntry {
	day := func(n int) time.Time { return gateRunsBase.AddDate(0, 0, -n) }
	return []levellog.RunEntry{
		{ID: "a", Gate: foldedGate, At: day(0), DurationMS: 1, Outcome: levellog.OutcomePassed},
		{ID: "b", Gate: foldedGate, At: day(1), DurationMS: 2, Outcome: levellog.OutcomeNotice},
		{ID: "c", Gate: foldedGate, At: day(2), DurationMS: 4, Outcome: levellog.OutcomeBlocked},
		{ID: "d", Gate: foldedGate, At: day(2), DurationMS: 8, Outcome: levellog.OutcomeCNC},
		{ID: "e", Gate: "memory-gate", At: day(2), DurationMS: 16, Outcome: levellog.OutcomePassed},
	}
}

var allOfEach = map[string]GateRunTotal{
	foldedGate:    {Runs: 4, Passed: 1, Notices: 1, Blocked: 1, CNC: 1, DurationMS: 15},
	"memory-gate": {Runs: 1, Passed: 1, DurationMS: 16},
}

// Fails when an outcome lands in the wrong total, a run counts twice when it is recorded twice, or
// another repo is counted in.
func TestRecordGateRunsRoundTrip(t *testing.T) {
	s := gateRunsStore(t)
	recordRuns(t, s, gateTestRepo, oneOfEach()...)
	recordRuns(t, s, gateTestRepo, oneOfEach()...)
	recordRuns(t, s, "github.com/o/other", oneOfEach()[0])
	wantTotals(t, totalsSince(t, s, gateTestRepo, time.Time{}), allOfEach)
	wantTotals(t, totalsSince(t, s, gateTestRepo, gateRunsBase), map[string]GateRunTotal{
		foldedGate: {Runs: 1, Passed: 1, DurationMS: 1}})
	wantTotals(t, totalsSince(t, s, "github.com/o/none", time.Time{}), map[string]GateRunTotal{})
}

// Fails when the time and the outcome, not the id, make the identity of a run, or when two runs
// without an id collide on the empty one.
func TestRecordGateRunsKeepsTwoIdenticalLookingRunsInOneSecond(t *testing.T) {
	for name, ids := range map[string][2]string{"other id": {"a", "b"}, "no id": {}} {
		t.Run(name, func(t *testing.T) {
			s := gateRunsStore(t)
			first := levellog.RunEntry{ID: ids[0], Gate: foldedGate, At: gateRunsBase, DurationMS: 3, Outcome: levellog.OutcomePassed}
			second := first
			second.ID = ids[1]
			recordRuns(t, s, gateTestRepo, first, second)
			if n := singleRuns(t, s); n != 2 {
				t.Errorf("gate_runs holds %d rows, want 2", n)
			}
		})
	}
}

// Fails when summarizing loses or doubles a run, keeps an old row, or touches another repo.
func TestSummarizeGateRunsKeepsTotals(t *testing.T) {
	s := gateRunsStore(t)
	recordRuns(t, s, gateTestRepo, oneOfEach()...)
	recordRuns(t, s, "github.com/o/other", oneOfEach()[4])
	for _, pass := range []string{"first", "second"} {
		if err := s.SummarizeGateRuns(context.Background(), gateTestRepo, gateRunsBase.AddDate(0, 0, -1)); err != nil {
			t.Fatal(err)
		}
		wantTotals(t, totalsSince(t, s, gateTestRepo, time.Time{}), allOfEach)
		// The two runs from the border on, and the one of the other repo.
		if n := singleRuns(t, s); n != 3 {
			t.Errorf("%s pass: gate_runs holds %d rows, want 3", pass, n)
		}
	}
}

// Fails when a total leaves out the day rows or the single rows, when a second summary of the
// same day replaces the first, or when a day before since counts.
func TestGateRunTotalsMixesRowsAndDays(t *testing.T) {
	s := gateRunsStore(t)
	run := func(id string, at time.Time) levellog.RunEntry {
		return levellog.RunEntry{ID: id, Gate: foldedGate, At: at, DurationMS: 5, Outcome: levellog.OutcomeBlocked}
	}
	recordRuns(t, s, gateTestRepo, run("a", gateRunsBase.AddDate(0, 0, -3)), run("b", gateRunsBase), run("c", gateRunsBase.Add(time.Hour)),
		run("d", gateRunsBase.Add(2*time.Hour)))
	for h := 1; h <= 2; h++ {
		if err := s.SummarizeGateRuns(context.Background(), gateTestRepo, gateRunsBase.Add(time.Duration(h)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if n := singleRuns(t, s); n != 1 {
		t.Fatalf("gate_runs holds %d rows, want 1", n)
	}
	wantTotals(t, totalsSince(t, s, gateTestRepo, time.Time{}), map[string]GateRunTotal{foldedGate: {Runs: 4, Blocked: 4, DurationMS: 20}})
	wantTotals(t, totalsSince(t, s, gateTestRepo, gateRunsBase.Add(-time.Hour)), map[string]GateRunTotal{foldedGate: {Runs: 3, Blocked: 3, DurationMS: 15}})
}

// Fails when the first run is read from only one of the two tables, or from another repo.
func TestFirstGateRunSpansRunsAndDayTotals(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	first := func() time.Time {
		t.Helper()
		got, err := s.FirstGateRun(ctx, "r")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := first(); !got.IsZero() {
		t.Errorf("first without runs = %v, want zero", got)
	}
	old := time.Date(2026, 3, 2, 15, 0, 0, 0, time.UTC)
	recent := old.AddDate(0, 1, 0)
	record := func(repo string, at time.Time) {
		t.Helper()
		e := levellog.RunEntry{Gate: "g", At: at, Outcome: levellog.OutcomePassed}
		if err := s.RecordGateRuns(ctx, repo, []levellog.RunEntry{e}); err != nil {
			t.Fatal(err)
		}
	}
	record("other", old.AddDate(0, -1, 0))
	record("r", recent)
	if got := first(); !got.Equal(recent) {
		t.Errorf("first = %v, want %v", got, recent)
	}
	record("r", old)
	if err := s.SummarizeGateRuns(ctx, "r", old.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	if got, want := first(), time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("first = %v, want the day of the total %v", got, want)
	}
}
