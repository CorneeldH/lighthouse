package dispatch

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
)

func TestDue(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	prev := func(full time.Duration) TickState { return TickState{Fingerprint: "a", FullAt: now.Add(-full)} }
	tests := []struct {
		name       string
		prev       TickState
		fp         string
		boundaries []time.Time
		due        bool
		reason     string
	}{
		{"unchanged", prev(10 * time.Minute), "a", nil, false, "unchanged"},
		{"just before stale", prev(29*time.Minute + 59*time.Second), "a", nil, false, "unchanged"},
		{"stale", prev(30 * time.Minute), "a", nil, true, "stale"},
		{"boundary passed", prev(10 * time.Minute), "a", []time.Time{now.Add(-5 * time.Minute)}, true, "boundary"},
		{"boundary before last full", prev(10 * time.Minute), "a", []time.Time{now.Add(-11 * time.Minute)}, false, "unchanged"},
		{"boundary in future", prev(10 * time.Minute), "a", []time.Time{now.Add(time.Minute)}, false, "unchanged"},
		{"changed", prev(10 * time.Minute), "b", nil, true, "changed"},
		{"first", TickState{}, "a", nil, true, "first"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			due, reason := Due(tc.prev, tc.fp, now, tc.boundaries)
			if due != tc.due || reason != tc.reason {
				t.Errorf("Due = %v, %q; want %v, %q", due, reason, tc.due, tc.reason)
			}
		})
	}
}

func TestBoundaries(t *testing.T) {
	t.Parallel()
	d := hostconfig.Dispatch{Night: "21:00-08:00", MaxRuntime: 8 * time.Hour, MaxWait: time.Hour}
	started := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	open := []runs.OpenRun{{ID: 1, Issue: 1, StartedAt: started}}

	t.Run("utc", func(t *testing.T) {
		now := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
		got := Boundaries(d, open, nil, nil, now)
		for _, w := range []time.Time{
			time.Date(2026, 10, 31, 18, 0, 0, 0, time.UTC),
			time.Date(2026, 10, 31, 11, 0, 0, 0, time.UTC),
			time.Date(2026, 10, 31, 21, 0, 0, 0, time.UTC),
			time.Date(2026, 10, 30, 21, 0, 0, 0, time.UTC),
		} {
			if !containsTime(got, w) {
				t.Errorf("missing %v in %v", w, got)
			}
		}
	})
	t.Run("night follows the zone of now", func(t *testing.T) {
		cet := time.FixedZone("CET", 3600)
		now := time.Date(2026, 10, 31, 12, 0, 0, 0, cet)
		got := Boundaries(d, nil, nil, nil, now)
		for _, w := range []time.Time{
			time.Date(2026, 10, 31, 20, 0, 0, 0, time.UTC),
			time.Date(2026, 10, 30, 20, 0, 0, 0, time.UTC),
		} {
			if !containsTime(got, w) {
				t.Errorf("missing %v in %v", w, got)
			}
		}
		if containsTime(got, time.Date(2026, 10, 31, 21, 0, 0, 0, time.UTC)) {
			t.Errorf("night boundary built in UTC: %v", got)
		}
	})
}

func containsTime(ts []time.Time, w time.Time) bool {
	for _, x := range ts {
		if x.Equal(w) {
			return true
		}
	}
	return false
}

func TestTickStateRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, err := store.OpenShared(ctx, filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	got, err := LoadTickState(ctx, st.DB, "o/r")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Fingerprint != "" || !got.FullAt.IsZero() {
		t.Fatalf("empty Load = %+v, want zero", got)
	}

	cet := time.FixedZone("CET", 3600)
	full := time.Date(2026, 10, 31, 12, 0, 0, 0, cet)
	want := TickState{Fingerprint: "abc", FullAt: full}
	if err := SaveTickState(ctx, st.DB, "o/r", want, full); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err = LoadTickState(ctx, st.DB, "o/r")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Fingerprint != "abc" || !got.FullAt.Equal(full) {
		t.Fatalf("Load = %+v, want %+v", got, want)
	}
	var raw string
	if err := st.DB.QueryRowContext(ctx, `SELECT value FROM tick_state WHERE repo='o/r' AND kind='fingerprint' AND key='full_at'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw[len(raw)-1] != 'Z' {
		t.Errorf("raw full_at %q does not end in Z", raw)
	}

	want2 := TickState{Fingerprint: "def", FullAt: full.Add(time.Hour)}
	if err := SaveTickState(ctx, st.DB, "o/r", want2, full); err != nil {
		t.Fatal(err)
	}
	got, _ = LoadTickState(ctx, st.DB, "o/r")
	if got.Fingerprint != "def" || !got.FullAt.Equal(want2.FullAt) {
		t.Fatalf("overwrite Load = %+v, want %+v", got, want2)
	}
}

// The To do marks survive a save and a load next to the fingerprint, and a later
// SaveTickState leaves them alone: the precheck saves them on its own, also when the tick was
// not due. Dropping the todo case in LoadTickState turns this red.
func TestToDoMarksRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, err := store.OpenShared(ctx, filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	at := time.Date(2026, 10, 31, 12, 0, 0, 0, time.FixedZone("CET", 3600))
	marks := map[int]ToDoMark{7: {IssueUpdatedAt: at, OwnParked: true}, 8: {IssueUpdatedAt: at.Add(time.Hour)}}
	if err := SaveToDo(ctx, st.DB, "o/r", marks, at); err != nil {
		t.Fatalf("SaveToDo: %v", err)
	}
	if err := SaveTickState(ctx, st.DB, "o/r", TickState{Fingerprint: "abc", FullAt: at}, at); err != nil {
		t.Fatalf("SaveTickState: %v", err)
	}
	got, err := LoadTickState(ctx, st.DB, "o/r")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Fingerprint != "abc" || !SameToDo(got.ToDo, marks) {
		t.Errorf("Load = %+v, want fingerprint abc and marks %+v", got, marks)
	}
	if other, _ := LoadTickState(ctx, st.DB, "o/s"); other.ToDo != nil {
		t.Errorf("marks of o/s = %+v, want none", other.ToDo)
	}
}

func TestBoundariesIncludeMarkerReset(t *testing.T) {
	t.Parallel()
	d := hostconfig.Dispatch{Night: "21:00-08:00", MaxRuntime: 8 * time.Hour, MaxWait: time.Hour}
	now := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	reset := time.Date(2026, 10, 31, 15, 30, 0, 0, time.FixedZone("CET", 3600))
	m := park.Marker{SessionID: "s", Controller: true, CreatedAt: "2026-10-31T10:00:00Z", ResetAt: reset.Format(time.RFC3339)}
	if got := Boundaries(d, nil, nil, []park.Marker{m}, now); !containsTime(got, reset) {
		t.Errorf("Boundaries = %v, want the reset_at %v of the marker", got, reset)
	}
}

func TestSaveDeferredReplacesRowsOfRepo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, err := store.OpenShared(ctx, filepath.Join(t.TempDir(), "lh.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	now := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	read := func(repo string) map[string]string {
		rows, err := st.DB.QueryContext(ctx, `SELECT key, value FROM tick_state WHERE repo = ? AND kind = 'deferred'`, repo)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		out := map[string]string{}
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				t.Fatal(err)
			}
			out[k] = v
		}
		return out
	}
	d := func(issue int, reason string) Action {
		return Action{Kind: KindDefer, Repo: "o/r", Issue: issue, Reason: reason}
	}
	if err := SaveDeferred(ctx, st.DB, "o/s", []Action{d(1, "other repo")}, nil, now); err != nil {
		t.Fatal(err)
	}
	if err := SaveDeferred(ctx, st.DB, "o/r", []Action{d(7, "usage: not measured"), d(8, "night")}, nil, now); err != nil {
		t.Fatal(err)
	}
	got := read("o/r")
	if len(got) != 2 || got["7"] != `{"issue":7,"title":"","reason":"usage: not measured","at":"2026-10-31T12:00:00Z"}` {
		t.Errorf("rows after the first save = %v", got)
	}
	if err := SaveDeferred(ctx, st.DB, "o/r", []Action{d(8, "night")}, nil, now); err != nil {
		t.Fatal(err)
	}
	if got := read("o/r"); len(got) != 1 || got["8"] == "" {
		t.Errorf("rows after the second save = %v, want only issue 8", got)
	}
	if got := read("o/s"); len(got) != 1 {
		t.Errorf("rows of o/s = %v, want the other repo untouched", got)
	}
	if err := SaveDeferred(ctx, st.DB, "o/r", nil, nil, now); err != nil {
		t.Fatal(err)
	}
	if got := read("o/r"); len(got) != 0 {
		t.Errorf("rows after an empty save = %v, want none", got)
	}
}

// An open push row wakes the tick at its start plus the push timeout, the configured one or
// the default of 30 minutes, also after the pusher marked the push: a pushed row without a PR
// goes back at that moment (pushedAlone).
func TestPushRowBoundaryAtTimeout(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	now := started.Add(time.Minute)
	d := hostconfig.Dispatch{MaxRuntime: 8 * time.Hour, MaxWait: time.Hour,
		WorkflowPush: &hostconfig.WorkflowPush{Timeout: 20 * time.Minute}}
	push := runs.OpenRun{ID: 1, Issue: 1, Command: "push-workflows", StartedAt: started}

	got := Boundaries(d, []runs.OpenRun{push}, nil, nil, now)
	if !containsTime(got, started.Add(20*time.Minute)) {
		t.Errorf("missing the push timeout %v in %v", started.Add(20*time.Minute), got)
	}
	d.WorkflowPush = nil
	if got := Boundaries(d, []runs.OpenRun{push}, nil, nil, now); !containsTime(got, started.Add(30*time.Minute)) {
		t.Errorf("missing the default push timeout %v in %v", started.Add(30*time.Minute), got)
	}
	push.PushedSHA = "3f2a1bc"
	if got := Boundaries(d, []runs.OpenRun{push}, nil, nil, now); len(got) != 1 || !got[0].Equal(started.Add(30*time.Minute)) {
		t.Errorf("a pushed push row wakes the tick at its push timeout only, got boundaries %v", got)
	}
}

// The idle counts survive a save and a load per repo, an empty map clears them, and the other
// tick state rows stay: they share kind fingerprint under their own key.
func TestSaveLoadIdleRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, err := store.OpenShared(ctx, filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	now := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)

	if got, err := LoadIdle(ctx, st.DB, "o/r"); err != nil || len(got) != 0 {
		t.Fatalf("empty LoadIdle = %v, %v; want empty", got, err)
	}
	if err := SaveTickState(ctx, st.DB, "o/r", TickState{Fingerprint: "abc", FullAt: now}, now); err != nil {
		t.Fatal(err)
	}
	if err := SaveIdle(ctx, st.DB, "o/r", map[int]int{7: 2, 9: 1}, now); err != nil {
		t.Fatalf("SaveIdle: %v", err)
	}
	if err := SaveIdle(ctx, st.DB, "o/other", map[int]int{7: 1}, now); err != nil {
		t.Fatal(err)
	}
	got, err := LoadIdle(ctx, st.DB, "o/r")
	if err != nil {
		t.Fatalf("LoadIdle: %v", err)
	}
	if want := map[int]int{7: 2, 9: 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("LoadIdle = %v, want %v", got, want)
	}
	if s, err := LoadTickState(ctx, st.DB, "o/r"); err != nil || s.Fingerprint != "abc" {
		t.Errorf("tick state after SaveIdle = %+v, %v; want fingerprint abc", s, err)
	}

	if err := SaveIdle(ctx, st.DB, "o/r", map[int]int{}, now); err != nil {
		t.Fatalf("SaveIdle empty: %v", err)
	}
	if got, err := LoadIdle(ctx, st.DB, "o/r"); err != nil || len(got) != 0 {
		t.Errorf("LoadIdle after clearing = %v, %v; want empty", got, err)
	}
	if got, _ := LoadIdle(ctx, st.DB, "o/other"); !reflect.DeepEqual(got, map[int]int{7: 1}) {
		t.Errorf("LoadIdle o/other = %v, want map[7:1]", got)
	}
}
