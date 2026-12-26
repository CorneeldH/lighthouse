package telemetry

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func setDiffs(t *testing.T, db *sql.DB, session string, diffs []SourceDiff, at time.Time) {
	t.Helper()
	ctx := context.Background()
	err := InTransaction(ctx, db, func(tx *Tx) error {
		return tx.SetSourceDiffs(ctx, "o/r", session, diffs, at)
	})
	if err != nil {
		t.Fatalf("SetSourceDiffs: %v", err)
	}
}

func TestSetSourceDiffsKeepsFirstSeenAndDropsResolved(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	setDiffs(t, db, "s1", []SourceDiff{
		{Field: "model_tokens", Parser: "10", Agentsview: "12", Explanation: "cache"},
		{Field: "branch", Parser: "main", Agentsview: "dev"},
	}, t0)
	setDiffs(t, db, "s1", []SourceDiff{{Field: "branch", Parser: "main", Agentsview: "dev2"}}, t0.Add(time.Hour))

	got, err := ReadSourceDiffs(ctx, db, "o/r")
	if err != nil {
		t.Fatalf("ReadSourceDiffs: %v", err)
	}
	by := map[string]SourceDiff{}
	for _, d := range got {
		by[d.Field] = d
	}
	if len(got) != 2 {
		t.Fatalf("rows = %d, want 2", len(got))
	}
	b := by["branch"]
	if !b.FirstSeen.Equal(t0) || !b.LastSeen.Equal(t0.Add(time.Hour)) || b.ResolvedAt != nil || b.Agentsview != "dev2" {
		t.Errorf("branch = %+v, want first %v last %v open", b, t0, t0.Add(time.Hour))
	}
	m := by["model_tokens"]
	if m.ResolvedAt == nil || !m.ResolvedAt.Equal(t0.Add(time.Hour)) || !m.LastSeen.Equal(t0) {
		t.Errorf("model_tokens = %+v, want resolved at %v", m, t0.Add(time.Hour))
	}

	setDiffs(t, db, "s1", []SourceDiff{{Field: "model_tokens", Parser: "10", Agentsview: "12"}}, t0.Add(2*time.Hour))
	got, _ = ReadSourceDiffs(ctx, db, "o/r")
	for _, d := range got {
		if d.Field == "model_tokens" && (d.ResolvedAt != nil || !d.FirstSeen.Equal(t0)) {
			t.Errorf("recurring model_tokens = %+v, want open with first %v", d, t0)
		}
	}
}

func TestSetSourceDiffsMarksSessionCompared(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	if n, first, err := ReadCompared(ctx, db, "o/r"); err != nil || n != 0 || first != nil {
		t.Fatalf("empty = %d, %v, %v", n, first, err)
	}
	setDiffs(t, db, "s1", nil, t0)
	setDiffs(t, db, "s1", nil, t0.Add(time.Hour))
	n, first, err := ReadCompared(ctx, db, "o/r")
	if err != nil || n != 1 || first == nil || !first.Equal(t0) {
		t.Fatalf("compared = %d, %v, %v; want 1, %v", n, first, err, t0)
	}
	if got, _ := ReadSourceDiffs(ctx, db, "o/r"); len(got) != 0 {
		t.Errorf("diffs = %v, want none", got)
	}
}

func TestSetSourceDiffsRejectsEmptyKey(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	for name, c := range map[string]struct {
		repo, session, field string
	}{"repo": {"", "s", "f"}, "session": {"o/r", "", "f"}, "field": {"o/r", "s", ""}} {
		err := InTransaction(ctx, db, func(tx *Tx) error {
			return tx.SetSourceDiffs(ctx, c.repo, c.session, []SourceDiff{{Field: c.field}}, t0)
		})
		if err == nil {
			t.Errorf("empty %s: no error", name)
		}
	}
}
