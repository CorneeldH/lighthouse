package otel

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

const (
	modelPriced = "claude-sonnet-5-5"
	harnessCC   = "claude-code"
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	s, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s.DB
}

func f64(f float64) *float64 { return &f }

func ev(id, harness, key string, min int) Event {
	return Event{
		SourceID: id, Harness: harness, SessionKey: key, Model: modelPriced,
		At: t0.Add(time.Duration(min) * time.Minute), Tokens: telemetry.Tokens{Input: 10, Output: 5},
	}
}

func mustSave(t *testing.T, db *sql.DB, events []Event) []SessionRef {
	t.Helper()
	got, err := Save(context.Background(), db, events)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	return got
}

func TestSaveIsIdempotent(t *testing.T) {
	db := openDB(t)
	events := []Event{ev("a", harnessCC, "s1", 0), ev("b", harnessCC, "s1", 1)}
	if got := mustSave(t, db, events); len(got) != 1 {
		t.Fatalf("first Save touched %v, want one session", got)
	}
	if got := mustSave(t, db, events); len(got) != 0 {
		t.Fatalf("second Save touched %v, want none", got)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM otel_events`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("rows = %d (%v), want 2", n, err)
	}
}

func TestSaveReturnsTouchedSessions(t *testing.T) {
	db := openDB(t)
	mustSave(t, db, []Event{ev("a", harnessCC, "s1", 0)})
	got := mustSave(t, db, []Event{ev("a", harnessCC, "s1", 0), ev("b", harnessCC, "s2", 1), ev("c", "codex", "s2", 2), ev("d", harnessCC, "s2", 3)})
	want := []SessionRef{{harnessCC, "s2"}, {"codex", "s2"}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("touched = %v, want %v", got, want)
	}
}

func TestAllSessions(t *testing.T) {
	db := openDB(t)
	mustSave(t, db, []Event{ev("a", harnessCC, "s2", 0), ev("b", harnessCC, "s1", 1), ev("c", "codex", "s1", 2), ev("d", harnessCC, "s1", 3)})
	got, err := AllSessions(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	want := []SessionRef{{harnessCC, "s1"}, {harnessCC, "s2"}, {"codex", "s1"}}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("AllSessions = %v, want %v", got, want)
	}
}

func TestHasSession(t *testing.T) {
	db := openDB(t)
	mustSave(t, db, []Event{ev("a", harnessCC, "s1", 0)})
	for _, c := range []struct {
		harness, key string
		want         bool
	}{{harnessCC, "s1", true}, {"codex", "s1", false}, {harnessCC, "zz", false}} {
		got, err := HasSession(context.Background(), db, c.harness, c.key)
		if err != nil || got != c.want {
			t.Errorf("HasSession(%s,%s) = %v, %v; want %v", c.harness, c.key, got, err, c.want)
		}
	}
}

func TestFileStateRoundTrip(t *testing.T) {
	db := openDB(t)
	ctx := context.Background()
	if _, known, err := LoadFileState(ctx, db, "/x"); err != nil || known {
		t.Fatalf("unknown file: known=%v err=%v", known, err)
	}
	want := FileState{Inode: 7, Size: 100, Offset: 90, Untranslated: 3, Ignored: 4}
	if err := SaveFileState(ctx, db, "/x", want, t0); err != nil {
		t.Fatal(err)
	}
	want.Offset, want.Untranslated = 100, 5
	if err := SaveFileState(ctx, db, "/x", want, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, known, err := LoadFileState(ctx, db, "/x")
	if err != nil || !known || got != want {
		t.Fatalf("LoadFileState = %+v, %v, %v; want %+v", got, known, err, want)
	}
}

func readSession(t *testing.T, db *sql.DB, ref SessionRef) (r reading.Reading, usage map[string]float64, kinds map[string]string, attrs Attrs) {
	t.Helper()
	rd, a, err := Reading(context.Background(), db, ref)
	if err != nil {
		t.Fatal(err)
	}
	usage, kinds = map[string]float64{}, map[string]string{}
	for m, u := range rd.UsageBetween(time.Time{}, time.Time{}) {
		kinds[m] = u.CostKind
		if u.Cost != nil {
			usage[m] = *u.Cost
		}
	}
	return rd, usage, kinds, a
}

func TestReadingFromEvents(t *testing.T) {
	db := openDB(t)
	a, b := ev("a", harnessCC, "s1", 0), ev("b", harnessCC, "s1", 5)
	a.Cost, b.Cost = f64(0.25), f64(0.5)
	a.Issue, a.Version = 821, "2.1.0"
	b.ChainPart, b.Repo, b.RunID = "plan", "o/r", 9
	mustSave(t, db, []Event{a, b})
	rd, cost, kinds, attrs := readSession(t, db, SessionRef{harnessCC, "s1"})
	if kinds[modelPriced] != "reported" || cost[modelPriced] != 0.75 {
		t.Fatalf("kind %q cost %v, want reported 0.75", kinds[modelPriced], cost)
	}
	if s, e := rd.Bounds(); !s.Equal(t0) || !e.Equal(t0.Add(5*time.Minute)) {
		t.Fatalf("bounds %v %v", s, e)
	}
	if want := (Attrs{Issue: 821, RunID: 9, ChainPart: "plan", Repo: "o/r"}); attrs != want {
		t.Fatalf("attrs = %+v, want %+v", attrs, want)
	}
}

func TestReadingEntriesAndMessages(t *testing.T) {
	db := openDB(t)
	a := ev("a", harnessCC, "s1", 0)
	a.Issue, a.Version, a.Cost = 821, "2.1.0", f64(0.25)
	mustSave(t, db, []Event{a, ev("b", harnessCC, "s1", 1)})
	rd, _, err := Reading(context.Background(), db, SessionRef{harnessCC, "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if rd.Harness != harnessCC || len(rd.Entries) != 2 || len(rd.Messages) != 2 {
		t.Fatalf("reading = %+v", rd)
	}
	checkEntry(t, rd.Entries[0])
	checkMessage(t, rd.Messages[0], rd.Messages[1])
}

func checkEntry(t *testing.T, e reading.Entry) {
	t.Helper()
	if e.Issue != 821 || e.Version != "2.1.0" || e.SessionID != "s1" {
		t.Fatalf("entry = %+v", e)
	}
}

func checkMessage(t *testing.T, withCost, without reading.Message) {
	t.Helper()
	if withCost.Cost == nil || *withCost.Cost != 0.25 {
		t.Fatalf("message cost = %v, want 0.25", withCost.Cost)
	}
	if withCost.Tokens.Input != 10 || withCost.Model != modelPriced {
		t.Fatalf("message = %+v", withCost)
	}
	if without.Cost != nil {
		t.Fatalf("message without cost got %v", *without.Cost)
	}
}

func TestReadingMixedCostIsEstimate(t *testing.T) {
	db := openDB(t)
	a := ev("a", harnessCC, "s1", 0)
	a.Cost = f64(0.25)
	mustSave(t, db, []Event{a, ev("b", harnessCC, "s1", 1)})
	_, _, kinds, _ := readSession(t, db, SessionRef{harnessCC, "s1"})
	if kinds[modelPriced] != "estimate" {
		t.Fatalf("kind = %q, want estimate", kinds[modelPriced])
	}
}

// TestReadingCodexPriced uses a priced model id: no real Codex model is in prices.toml.
func TestReadingCodexPriced(t *testing.T) {
	db := openDB(t)
	mustSave(t, db, []Event{ev("a", "codex", "c1", 0)})
	_, cost, kinds, _ := readSession(t, db, SessionRef{"codex", "c1"})
	if _, ok := cost[modelPriced]; !ok || kinds[modelPriced] != "estimate" {
		t.Fatalf("kind %q cost %v, want estimate with a cost", kinds[modelPriced], cost)
	}
}

func TestReadingOrdersSubSecondEvents(t *testing.T) {
	db := openDB(t)
	late, early := ev("late", harnessCC, "s1", 0), ev("early", harnessCC, "s1", 0)
	late.At, late.Issue = t0.Add(500*time.Millisecond), 2
	early.At, early.Issue = t0, 1
	mustSave(t, db, []Event{late, early})
	rd, _, _, attrs := readSession(t, db, SessionRef{harnessCC, "s1"})
	if s, e := rd.Bounds(); !s.Equal(t0) || !e.Equal(late.At) {
		t.Fatalf("bounds %v %v, want %v %v", s, e, t0, late.At)
	}
	if rd.Entries[0].Issue != 1 || rd.Entries[1].Issue != 2 || attrs.Issue != 2 {
		t.Fatalf("entries out of time order: %+v, attrs %+v", rd.Entries, attrs)
	}
}
