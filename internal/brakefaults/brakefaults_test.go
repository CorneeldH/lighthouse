package brakefaults

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
)

var t0 = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

const th = 30 * time.Minute

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	s, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s.DB
}

func rec(t *testing.T, db *sql.DB, found []Detected, nodes []string, now time.Time) {
	t.Helper()
	if err := Record(context.Background(), db, found, nodes, th, now); err != nil {
		t.Fatalf("Record: %v", err)
	}
}

func vis(t *testing.T, db *sql.DB, threshold time.Duration, now time.Time) []Fault {
	t.Helper()
	f, err := Visible(context.Background(), db, threshold, map[string]string{"n1": "Node One"}, now)
	if err != nil {
		t.Fatalf("Visible: %v", err)
	}
	return f
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// insert writes a row directly, ended/seen "" meaning NULL.
func insert(t *testing.T, db *sql.DB, brake, node string, started, checked time.Time, ended, seen string) int64 {
	t.Helper()
	nul := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	res, err := db.Exec(`INSERT INTO brake_faults (brake, node, reason, started_at, checked_at, ended_at, seen_at)
		VALUES (?, ?, 'r', ?, ?, ?, ?)`, brake, node, ts(started), ts(checked), nul(ended), nul(seen))
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func count(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM brake_faults`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRecordThreeTicksOneRow(t *testing.T) {
	db := openDB(t)
	for i, r := range []string{"a", "b", "c"} {
		rec(t, db, []Detected{{Brake: "usage", Reason: r}}, nil, t0.Add(time.Duration(i)*time.Minute))
	}
	if n := count(t, db); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	var s, c, reason string
	var e sql.NullString
	if err := db.QueryRow(`SELECT started_at, checked_at, reason, ended_at FROM brake_faults`).Scan(&s, &c, &reason, &e); err != nil {
		t.Fatal(err)
	}
	if s != ts(t0) || c != ts(t0.Add(2*time.Minute)) || reason != "c" || e.Valid {
		t.Errorf("got %s %s %s %v", s, c, reason, e)
	}
}

func TestRecordClosesOnRecovery(t *testing.T) {
	db := openDB(t)
	rec(t, db, []Detected{{Brake: "usage", Reason: "x"}}, nil, t0)
	rec(t, db, nil, nil, t0.Add(5*time.Minute))
	var e string
	if err := db.QueryRow(`SELECT ended_at FROM brake_faults`).Scan(&e); err != nil {
		t.Fatal(err)
	}
	if e != ts(t0.Add(5*time.Minute)) {
		t.Errorf("ended_at = %s", e)
	}
}

func TestRecordTwoBrakesAtOnce(t *testing.T) {
	db := openDB(t)
	rec(t, db, []Detected{{Brake: "usage", Reason: "u"}, {Brake: "memory", Reason: "m"}}, nil, t0)
	if n := count(t, db); n != 2 {
		t.Errorf("rows = %d, want 2", n)
	}
}

func TestRecordPerNode(t *testing.T) {
	db := openDB(t)
	both := []Detected{{Brake: "markers", Node: "n1", Reason: "a"}, {Brake: "markers", Node: "n2", Reason: "b"}}
	rec(t, db, both, []string{"n1", "n2"}, t0)
	if n := count(t, db); n != 2 {
		t.Fatalf("rows = %d, want 2", n)
	}
	rec(t, db, both[:1], []string{"n1", "n2"}, t0.Add(time.Minute))
	var open string
	if err := db.QueryRow(`SELECT node FROM brake_faults WHERE ended_at IS NULL`).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if open != "n1" {
		t.Errorf("open node = %s, want n1", open)
	}
	var nOpen int
	if err := db.QueryRow(`SELECT COUNT(*) FROM brake_faults WHERE ended_at IS NULL`).Scan(&nOpen); err != nil || nOpen != 1 {
		t.Errorf("open rows = %d (%v), want 1", nOpen, err)
	}
	var n2End sql.NullString
	if err := db.QueryRow(`SELECT ended_at FROM brake_faults WHERE node = 'n2'`).Scan(&n2End); err != nil || !n2End.Valid {
		t.Errorf("n2 ended_at = %v (%v), want set", n2End, err)
	}
}

func TestRecordRemovedNode(t *testing.T) {
	db := openDB(t)
	rec(t, db, []Detected{{Brake: "markers", Node: "n1", Reason: "a"}}, []string{"n1"}, t0.Add(-2*time.Hour))
	rec(t, db, nil, []string{"n2"}, t0)
	var e, s sql.NullString
	if err := db.QueryRow(`SELECT ended_at, seen_at FROM brake_faults`).Scan(&e, &s); err != nil {
		t.Fatal(err)
	}
	if e.String != ts(t0) || s.String != ts(t0) {
		t.Errorf("ended_at=%v seen_at=%v, want both %s", e, s, ts(t0))
	}
	if got := vis(t, db, th, t0); len(got) != 0 {
		t.Errorf("visible = %v, want none", got)
	}
}

func TestRecordIgnoresDetectionOfRemovedNode(t *testing.T) {
	// A markers detection for a node that is not in nodes is ignored: no row is opened.
	db := openDB(t)
	rec(t, db, []Detected{{Brake: "markers", Node: "n1", Reason: "a"}}, []string{"n2"}, t0)
	if n := count(t, db); n != 0 {
		t.Errorf("rows = %d, want 0", n)
	}
}

func TestRecordCleanup(t *testing.T) {
	db := openDB(t)
	day := 24 * time.Hour
	old := t0.Add(-31 * day)
	long := func(b, n string, age time.Duration, seen string) int64 {
		s := t0.Add(-age)
		return insert(t, db, b, n, s, s.Add(time.Hour), ts(s.Add(time.Hour)), seen)
	}
	short := func(b string, age time.Duration) int64 {
		s := t0.Add(-age)
		return insert(t, db, b, "", s, s, ts(s.Add(10*time.Minute)), "")
	}
	seenOld := long("usage", "", 31*day+time.Hour, ts(old))
	shortOld := short("memory", 31*day+10*time.Minute)
	unseenOld := long("markers", "a", 31*day+time.Hour, "")
	recent := long("markers", "b", 29*day+time.Hour, ts(old))
	rec(t, db, nil, nil, t0)
	exists := func(id int64) bool {
		var n int
		_ = db.QueryRow(`SELECT COUNT(*) FROM brake_faults WHERE id = ?`, id).Scan(&n)
		return n == 1
	}
	if exists(seenOld) || exists(shortOld) {
		t.Error("seen or short old rows should be deleted")
	}
	if !exists(unseenOld) || !exists(recent) {
		t.Error("unseen long old row and recent row must stay")
	}
}

func TestVisibleThreshold(t *testing.T) {
	db := openDB(t)
	insert(t, db, "usage", "", t0.Add(-30*time.Minute+time.Second), t0, "", "")
	if got := vis(t, db, th, t0); len(got) != 0 {
		t.Fatalf("29m59s visible: %v", got)
	}
	if got := vis(t, db, th, t0.Add(time.Second)); len(got) != 1 {
		t.Fatalf("30m00s not visible: %v", got)
	} else if got[0].StartedAt != ts(t0.Add(-30*time.Minute+time.Second)) || got[0].Reason != "r" || got[0].EndedAt != "" {
		t.Errorf("fault = %+v", got[0])
	}
}

func TestVisibleRecovered(t *testing.T) {
	db := openDB(t)
	long := insert(t, db, "usage", "", t0.Add(-2*time.Hour), t0.Add(-time.Hour), ts(t0.Add(-time.Hour)), "")
	insert(t, db, "memory", "", t0.Add(-2*time.Hour), t0.Add(-2*time.Hour), ts(t0.Add(-2*time.Hour+10*time.Minute)), "")
	got := vis(t, db, th, t0)
	if len(got) != 1 || got[0].ID != long || got[0].EndedAt == "" {
		t.Fatalf("visible = %+v", got)
	}
	if err := MarkSeen(context.Background(), db, long, t0); err != nil {
		t.Fatal(err)
	}
	got = vis(t, db, th, t0)
	if got == nil || len(got) != 0 {
		t.Errorf("visible = %#v, want empty non-nil", got)
	}
}

func TestVisibleOrderAndNames(t *testing.T) {
	db := openDB(t)
	h := time.Hour
	r1 := insert(t, db, "usage", "", t0.Add(-5*h), t0.Add(-4*h), ts(t0.Add(-4*h)), "")
	r2 := insert(t, db, "markers", "n1", t0.Add(-5*h), t0.Add(-3*h), ts(t0.Add(-3*h)), "")
	o := insert(t, db, "markers", "n9", t0.Add(-1*h), t0, "", "")
	got := vis(t, db, th, t0)
	if len(got) != 3 || got[0].ID != o || got[1].ID != r2 || got[2].ID != r1 {
		t.Fatalf("order = %+v", got)
	}
	if got[0].NodeName != "n9" || got[1].NodeName != "Node One" || got[1].Node != "n1" || got[2].NodeName != "" {
		t.Errorf("names = %q %q %q", got[0].NodeName, got[1].NodeName, got[2].NodeName)
	}
}

func TestVisibleStale(t *testing.T) {
	db := openDB(t)
	insert(t, db, "usage", "", t0.Add(-3*time.Hour), t0.Add(-15*time.Minute), "", "")
	insert(t, db, "memory", "", t0.Add(-3*time.Hour), t0.Add(-14*time.Minute-59*time.Second), "", "")
	got := vis(t, db, th, t0)
	if len(got) != 2 {
		t.Fatalf("visible = %d, want 2", len(got))
	}
	for _, f := range got {
		if want := f.Brake == "usage"; f.Stale != want {
			t.Errorf("%s Stale = %v, want %v", f.Brake, f.Stale, want)
		}
	}
}

func TestVisibleThresholdChange(t *testing.T) {
	db := openDB(t)
	insert(t, db, "usage", "", t0.Add(-10*time.Minute), t0, "", "")
	insert(t, db, "memory", "", t0.Add(-4*time.Minute), t0, "", "")
	if got := vis(t, db, th, t0); len(got) != 0 {
		t.Fatalf("with 30m: %v", got)
	}
	got := vis(t, db, 5*time.Minute, t0)
	if len(got) != 1 || got[0].Brake != "usage" {
		t.Errorf("with 5m: %+v", got)
	}
	insert(t, db, "markers", "n1", t0.Add(-5*time.Minute), t0, "", "")
	if got := vis(t, db, 5*time.Minute, t0); len(got) != 2 {
		t.Errorf("boundary 5m not visible: %+v", got)
	}
}

func TestMarkSeenRecovered(t *testing.T) {
	db := openDB(t)
	id := insert(t, db, "usage", "", t0.Add(-2*time.Hour), t0.Add(-time.Hour), ts(t0.Add(-time.Hour)), "")
	if err := MarkSeen(context.Background(), db, id, t0); err != nil {
		t.Fatal(err)
	}
	if got := vis(t, db, th, t0); len(got) != 0 {
		t.Errorf("still visible: %v", got)
	}
	if err := MarkSeen(context.Background(), db, id, t0); !errors.Is(err, ErrUnknown) {
		t.Errorf("second MarkSeen = %v, want ErrUnknown", err)
	}
}

func TestMarkSeenOpenNotStale(t *testing.T) {
	db := openDB(t)
	id := insert(t, db, "usage", "", t0.Add(-2*time.Hour), t0.Add(-time.Minute), "", "")
	if err := MarkSeen(context.Background(), db, id, t0); !errors.Is(err, ErrStillOpen) {
		t.Fatalf("err = %v, want ErrStillOpen", err)
	}
	var e, s sql.NullString
	if err := db.QueryRow(`SELECT ended_at, seen_at FROM brake_faults WHERE id = ?`, id).Scan(&e, &s); err != nil {
		t.Fatal(err)
	}
	if e.Valid || s.Valid {
		t.Errorf("row changed: %v %v", e, s)
	}
}

func TestMarkSeenUnknown(t *testing.T) {
	db := openDB(t)
	if err := MarkSeen(context.Background(), db, 999, t0); !errors.Is(err, ErrUnknown) {
		t.Errorf("err = %v, want ErrUnknown", err)
	}
}

func TestMarkSeenStaleThenReopen(t *testing.T) {
	db := openDB(t)
	checked := t0.Add(-StaleAfter)
	id := insert(t, db, "usage", "", t0.Add(-3*time.Hour), checked, "", "")
	if err := MarkSeen(context.Background(), db, id, t0); err != nil {
		t.Fatal(err)
	}
	var e, s string
	if err := db.QueryRow(`SELECT ended_at, seen_at FROM brake_faults WHERE id = ?`, id).Scan(&e, &s); err != nil {
		t.Fatal(err)
	}
	if e != ts(checked) || s != ts(t0) {
		t.Errorf("ended_at=%s seen_at=%s", e, s)
	}
	rec(t, db, []Detected{{Brake: "usage", Reason: "again"}}, nil, t0.Add(time.Minute))
	var started string
	if err := db.QueryRow(`SELECT started_at FROM brake_faults WHERE ended_at IS NULL`).Scan(&started); err != nil {
		t.Fatal(err)
	}
	if started != ts(t0.Add(time.Minute)) || count(t, db) != 2 {
		t.Errorf("started_at=%s rows=%d", started, count(t, db))
	}
}

func TestVisibleRecoveredExactThreshold(t *testing.T) {
	db := openDB(t)
	insert(t, db, "usage", "", t0.Add(-2*time.Hour), t0.Add(-time.Hour), ts(t0.Add(-2*time.Hour+th)), "")
	if got := vis(t, db, th, t0); len(got) != 1 {
		t.Errorf("recovered at exactly threshold: visible = %d, want 1", len(got))
	}
}
