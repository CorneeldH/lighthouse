package triage

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
)

const storeRepo = "o/r"

func sizedEstimate(dev, agent, lead Size) Estimate {
	sizes := []Size{dev, agent, lead}
	e := make(Estimate, len(ClockKinds))
	for i, k := range ClockKinds {
		e[i] = ClockEstimate{Clock: k, Size: sizes[i]}
		if sizes[i] == SizeUnknown {
			e[i].Reason = "no facts"
		}
	}
	return e
}

func TestRecordEstimateVersions(t *testing.T) {
	ctx := context.Background()
	s, err := store.OpenShared(ctx, filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	at := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	first := sizedEstimate(SizeS, SizeUnknown, SizeM)
	second := sizedEstimate(SizeL, SizeL, SizeXL)
	for i, c := range []struct {
		issue int
		e     Estimate
		want  int
	}{{1, first, 1}, {1, second, 2}, {2, first, 1}} {
		v, err := RecordEstimate(ctx, s.DB, storeRepo, c.issue, c.e, at)
		if err != nil || v != c.want {
			t.Fatalf("record %d: version %d, err %v, want %d", i, v, err, c.want)
		}
	}
	assertStoredEstimates(t, s.DB, at, first, second)
}

// assertOtherIssue reads issue 2 back: it has its own version 1.
func assertOtherIssue(t *testing.T, db *sql.DB, first Estimate) {
	t.Helper()
	other, err := LoadEstimates(context.Background(), db, storeRepo, 2)
	if err != nil || len(other) != 1 || other[0].Version != 1 || !slices.Equal(other[0].Estimate, first) {
		t.Errorf("issue 2 = %+v, %v", other, err)
	}
}

func assertStoredEstimates(t *testing.T, db *sql.DB, at time.Time, first, second Estimate) {
	t.Helper()
	got, err := LoadEstimates(context.Background(), db, storeRepo, 1)
	if err != nil || len(got) != 2 {
		t.Fatalf("load: %v, %v", got, err)
	}
	if got[0].Version != 1 || got[1].Version != 2 {
		t.Errorf("versions = %d, %d", got[0].Version, got[1].Version)
	}
	if !slices.Equal(got[0].Estimate, first) || !slices.Equal(got[1].Estimate, second) {
		t.Errorf("estimates changed: %+v", got)
	}
	assertOtherIssue(t, db, first)
	if got[0].Model != Model || got[0].TriageVersion != Version || !got[0].EstimatedAt.Equal(at) {
		t.Errorf("metadata = %+v", got[0])
	}
}

func TestRecordEstimateRejectsWrongClockCount(t *testing.T) {
	ctx := context.Background()
	s, err := store.OpenShared(ctx, filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := RecordEstimate(ctx, s.DB, storeRepo, 1, sizedEstimate(SizeS, SizeS, SizeS)[:2], time.Now()); err == nil {
		t.Error("two clocks: want an error")
	}
	if got, err := LoadEstimates(ctx, s.DB, storeRepo, 1); err != nil || len(got) != 0 {
		t.Errorf("stored after a rejected estimate: %v, %v", got, err)
	}
}

func TestLoadEstimatesCorruptStamp(t *testing.T) {
	ctx := context.Background()
	s, err := store.OpenShared(ctx, filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := RecordEstimate(ctx, s.DB, storeRepo, 1, sizedEstimate(SizeS, SizeS, SizeS), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`UPDATE triage_estimates SET estimated_at = 'not a time'`); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadEstimates(ctx, s.DB, storeRepo, 1); err == nil {
		t.Error("corrupt estimated_at: want an error")
	}
}
