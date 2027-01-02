package backlogjudge

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
)

const repo = "o/r"

var t0 = time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	s, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s.DB
}

func mustTake(t *testing.T, db *sql.DB, now time.Time) Claim {
	t.Helper()
	c, ok, err := TakeSlot(context.Background(), db, repo, now)
	if err != nil || !ok {
		t.Fatalf("TakeSlot = %v, %v, want a claim", ok, err)
	}
	return c
}

func TestClaimExclusive(t *testing.T) {
	db := openDB(t)
	var won atomic.Int32
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, ok, err := TakeSlot(context.Background(), db, repo, t0)
			if err != nil {
				t.Errorf("TakeSlot: %v", err)
			}
			if ok {
				won.Add(1)
			}
		}()
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Errorf("winners = %d, want 1", won.Load())
	}
}

func TestClaimTakesOverStale(t *testing.T) {
	db := openDB(t)
	mustTake(t, db, t0)
	if _, ok, err := TakeSlot(context.Background(), db, repo, t0.Add(time.Minute)); err != nil || ok {
		t.Errorf("take at +1m = %v, %v, want false", ok, err)
	}
	mustTake(t, db, t0.Add(StaleAfter+time.Second))
}

func TestClaimStaleBoundaryFractions(t *testing.T) {
	db := openDB(t)
	a := t0.Add(100 * time.Millisecond)
	mustTake(t, db, a)
	// Exactly StaleAfter later is not yet stale; 50ms more is.
	if _, ok, _ := TakeSlot(context.Background(), db, repo, a.Add(StaleAfter)); ok {
		t.Error("take at exactly StaleAfter succeeded, want held")
	}
	c := mustTake(t, db, a.Add(StaleAfter+50*time.Millisecond))
	if c.StartedAt != a.Add(StaleAfter+50*time.Millisecond).UTC().Format(timeFormat) {
		t.Errorf("token = %q", c.StartedAt)
	}
}

func TestClaimTokensDifferWithinSecond(t *testing.T) {
	db := openDB(t)
	a := mustTake(t, db, t0)
	if err := Release(context.Background(), db, a, t0, "", nil); err != nil {
		t.Fatal(err)
	}
	b := mustTake(t, db, t0.Add(time.Millisecond))
	if a.StartedAt == b.StartedAt {
		t.Errorf("tokens equal: %q", a.StartedAt)
	}
}

func TestReleaseClears(t *testing.T) {
	db := openDB(t)
	c := mustTake(t, db, t0)
	if err := Release(context.Background(), db, c, t0.Add(time.Minute), "boom", nil); err != nil {
		t.Fatalf("Release: %v", err)
	}
	st, err := ReadState(context.Background(), db, repo, t0.Add(2*time.Minute))
	if err != nil || st.Running || st.LastError != "boom" || st.FinishedAt == "" {
		t.Errorf("state = %+v, %v", st, err)
	}
	mustTake(t, db, t0.Add(3*time.Minute))
}

func assertLoaded(t *testing.T, db *sql.DB, generatedAt, model, payload string) {
	t.Helper()
	got, ok, err := Load(context.Background(), db, repo)
	if err != nil || !ok || got.GeneratedAt != generatedAt || got.Model != model || string(got.Payload) != payload {
		t.Fatalf("Load = %+v, %v, %v, want %s %s %s", got, ok, err, generatedAt, model, payload)
	}
}

func takeAndRelease(t *testing.T, db *sql.DB, at time.Time, lastErr string, save *Stored) {
	t.Helper()
	if err := Release(context.Background(), db, mustTake(t, db, at), at, lastErr, save); err != nil {
		t.Fatalf("Release: %v", err)
	}
}

func TestReleaseSaves(t *testing.T) {
	db := openDB(t)
	if _, ok, err := Load(context.Background(), db, repo); err != nil || ok {
		t.Fatalf("Load empty = %v, %v", ok, err)
	}
	takeAndRelease(t, db, t0, "", &Stored{Repo: repo, GeneratedAt: "g1", Model: "m1", Payload: []byte(`{"a":1}`)})
	assertLoaded(t, db, "g1", "m1", `{"a":1}`)
	takeAndRelease(t, db, t0.Add(time.Minute), "", &Stored{Repo: repo, GeneratedAt: "g2", Model: "m2", Payload: []byte(`{"a":2}`)})
	assertLoaded(t, db, "g2", "m2", `{"a":2}`)
	// A release without save keeps the saved suggestions.
	takeAndRelease(t, db, t0.Add(2*time.Minute), "bad", nil)
	assertLoaded(t, db, "g2", "m2", `{"a":2}`)
}

func TestReleaseRefusesOtherRepo(t *testing.T) {
	db := openDB(t)
	c := mustTake(t, db, t0)
	err := Release(context.Background(), db, c, t0, "", &Stored{Repo: "o/other", GeneratedAt: "g", Model: "m", Payload: []byte(`{}`)})
	if err == nil || errors.Is(err, ErrLostSlot) {
		t.Fatalf("Release = %v, want a repo mismatch error", err)
	}
	if _, ok, _ := Load(context.Background(), db, "o/other"); ok {
		t.Error("saved under the other repo")
	}
	if st, _ := ReadState(context.Background(), db, repo, t0.Add(time.Second)); !st.Running {
		t.Error("slot was freed by a refused release")
	}
}

func TestReleaseLostSlot(t *testing.T) {
	db := openDB(t)
	ctx := context.Background()
	a := mustTake(t, db, t0)
	later := t0.Add(StaleAfter + time.Second)
	mustTake(t, db, later)
	err := Release(ctx, db, a, later, "x", &Stored{Repo: repo, GeneratedAt: "g", Model: "m", Payload: []byte(`{}`)})
	if !errors.Is(err, ErrLostSlot) {
		t.Fatalf("Release = %v, want ErrLostSlot", err)
	}
	if _, ok, _ := Load(ctx, db, repo); ok {
		t.Error("a lost slot saved suggestions")
	}
	st, _ := ReadState(ctx, db, repo, later.Add(time.Second))
	if !st.Running || st.LastError != "" {
		t.Errorf("B's slot = %+v, want running", st)
	}
}

func TestReleaseSurvivesCancelledCtx(t *testing.T) {
	db := openDB(t)
	c := mustTake(t, db, t0)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Release(ctx, db, c, t0, "cancelled", nil); err != nil {
		t.Fatalf("Release: %v", err)
	}
	st, _ := ReadState(context.Background(), db, repo, t0.Add(time.Second))
	if st.Running {
		t.Error("slot still running")
	}
}

func TestReadStateStale(t *testing.T) {
	db := openDB(t)
	mustTake(t, db, t0)
	st, err := ReadState(context.Background(), db, repo, t0.Add(StaleAfter+time.Second))
	if err != nil || st.Running || st.LastError != "previous judgment did not finish" {
		t.Errorf("stale state = %+v, %v", st, err)
	}
	st, _ = ReadState(context.Background(), db, repo, t0.Add(time.Minute))
	if !st.Running || st.StartedAt == "" {
		t.Errorf("fresh state = %+v", st)
	}
	st, err = ReadState(context.Background(), db, "o/none", t0)
	if err != nil || st.Running {
		t.Errorf("unknown repo = %+v, %v", st, err)
	}
}
