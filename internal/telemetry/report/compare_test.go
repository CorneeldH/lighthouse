package report

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

const (
	cmpRepo   = "o/r"
	cmpNoteOK = "agentsview counts the sidechain"
)

var errFake = errors.New("boom")

var cmpNow = time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)

func daysAgo(n int) time.Time { return cmpNow.AddDate(0, 0, -n) }

func ptr(t time.Time) *time.Time { return &t }

// diffRow is one difference seen days ago; explanation "" is an unexplained one; resolved nil is open.
func diffRow(field, explanation string, seenDaysAgo int, resolved *time.Time) telemetry.SourceDiff {
	seen := daysAgo(seenDaysAgo)
	return telemetry.SourceDiff{Repo: cmpRepo, SessionKey: "s1", Field: field, Parser: "1", Agentsview: "2",
		Explanation: explanation, FirstSeen: seen, LastSeen: seen, ResolvedAt: resolved}
}

func compareOf(t *testing.T, src fakeSource) CompareReport {
	t.Helper()
	rep, err := CompareView(context.Background(), src, cmpRepo, cmpNow)
	if err != nil {
		t.Fatalf("CompareView: %v", err)
	}
	return rep
}

func TestCompareViewCountsUnexplained(t *testing.T) {
	rep := compareOf(t, fakeSource{sessions: 3, first: ptr(daysAgo(3)), diffs: []telemetry.SourceDiff{
		diffRow("a", "", 1, nil),
		diffRow("b", cmpNoteOK, 1, nil),
		diffRow("c", "", 1, nil),
	}})
	if rep.Unexplained != 2 || rep.Open != 3 || rep.Sessions != 3 || rep.DaysCovered != 3 {
		t.Errorf("got unexplained %d open %d sessions %d days %d, want 2 3 3 3", rep.Unexplained, rep.Open, rep.Sessions, rep.DaysCovered)
	}
}

func TestCompareViewNotReadyBefore14Days(t *testing.T) {
	rep := compareOf(t, fakeSource{sessions: 5, first: ptr(daysAgo(13)), diffs: []telemetry.SourceDiff{diffRow("b", cmpNoteOK, 1, nil)}})
	if rep.ReadyToSwitch || rep.Unexplained != 0 {
		t.Errorf("ready %v unexplained %d, want not ready at 13 days", rep.ReadyToSwitch, rep.Unexplained)
	}
}

func TestCompareViewReadyAfter14DaysWithoutUnexplained(t *testing.T) {
	rep := compareOf(t, fakeSource{sessions: 5, first: ptr(daysAgo(14)), diffs: []telemetry.SourceDiff{diffRow("b", cmpNoteOK, 1, nil)}})
	if !rep.ReadyToSwitch || rep.DaysCovered != 14 {
		t.Errorf("ready %v days %d, want ready at 14 days", rep.ReadyToSwitch, rep.DaysCovered)
	}
}

func TestCompareViewFullAgreementCountsDays(t *testing.T) {
	rep := compareOf(t, fakeSource{sessions: 4, first: ptr(daysAgo(20))})
	if rep.Sessions != 4 || rep.DaysCovered != 20 || !rep.ReadyToSwitch {
		t.Errorf("sessions %d days %d ready %v, want 4 20 true", rep.Sessions, rep.DaysCovered, rep.ReadyToSwitch)
	}
	if rep.Diffs == nil {
		t.Error("Diffs is nil, want an empty list")
	}
}

func TestCompareViewNothingComparedIsNotReady(t *testing.T) {
	rep := compareOf(t, fakeSource{})
	if rep.ReadyToSwitch || rep.DaysCovered != 0 || rep.FirstCompared != nil {
		t.Errorf("got %+v, want nothing covered and not ready", rep)
	}
}

func TestCompareViewResolvedUnexplainedStillBlocks(t *testing.T) {
	rep := compareOf(t, fakeSource{sessions: 2, first: ptr(daysAgo(30)), diffs: []telemetry.SourceDiff{
		diffRow("a", "", 10, ptr(daysAgo(5))),
	}})
	if rep.Unexplained != 1 || rep.Open != 0 || rep.ReadyToSwitch {
		t.Errorf("unexplained %d open %d ready %v, want 1 0 false", rep.Unexplained, rep.Open, rep.ReadyToSwitch)
	}
}

func TestCompareViewResolvedUnexplainedOutsideWindowIsForgotten(t *testing.T) {
	rep := compareOf(t, fakeSource{sessions: 2, first: ptr(daysAgo(30)), diffs: []telemetry.SourceDiff{
		diffRow("a", "", 25, ptr(daysAgo(15))),
	}})
	if rep.Unexplained != 0 || !rep.ReadyToSwitch {
		t.Errorf("unexplained %d ready %v, want 0 true", rep.Unexplained, rep.ReadyToSwitch)
	}
}

func TestCompareViewOldOpenUnexplainedStillBlocks(t *testing.T) {
	// A finished session is not compared again: its LastSeen stays old and the row stays open.
	rep := compareOf(t, fakeSource{sessions: 2, first: ptr(daysAgo(30)), diffs: []telemetry.SourceDiff{
		diffRow("a", "", 20, nil),
	}})
	if rep.Unexplained != 1 || rep.ReadyToSwitch {
		t.Errorf("unexplained %d ready %v, want 1 false", rep.Unexplained, rep.ReadyToSwitch)
	}
}

func TestCompareViewSourceError(t *testing.T) {
	_, err := CompareView(context.Background(), fakeSource{err: errFake}, cmpRepo, cmpNow)
	if err == nil {
		t.Error("want the source error")
	}
}

func TestReaderCompareReadsDiffsAndSessions(t *testing.T) {
	db, _ := newFixture(t)
	ctx := context.Background()
	err := telemetry.InTransaction(ctx, db, func(tx *telemetry.Tx) error {
		return tx.SetSourceDiffs(ctx, cmpRepo, "s1", []telemetry.SourceDiff{{Field: "f", Parser: "1", Agentsview: "2"}}, daysAgo(2))
	})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := CompareView(ctx, NewReader(db, func() time.Time { return cmpNow }), cmpRepo, cmpNow)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Sessions != 1 || rep.Open != 1 || rep.Unexplained != 1 || rep.DaysCovered != 2 || len(rep.Diffs) != 1 {
		t.Errorf("got %+v", rep)
	}
}
