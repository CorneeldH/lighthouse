package telemetry

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

const (
	diffRepo       = "o/r"
	diffSession    = "s1"
	fieldTokens    = "model_tokens"
	fieldBranch    = "branch"
	fieldA, fieldB = "a", "b"
)

func setDiffs(t *testing.T, db *sql.DB, session string, diffs []SourceDiff, at time.Time) {
	t.Helper()
	ctx := context.Background()
	err := InTransaction(ctx, db, func(tx *Tx) error {
		return tx.SetSourceDiffs(ctx, diffRepo, session, diffs, at)
	})
	if err != nil {
		t.Fatalf("SetSourceDiffs: %v", err)
	}
}

// diffsByField reads the diffs of o/r and keys them by field; it fails unless there are want.
func diffsByField(t *testing.T, db *sql.DB, want int) map[string]SourceDiff {
	t.Helper()
	got, err := ReadSourceDiffs(context.Background(), db, diffRepo)
	if err != nil {
		t.Fatalf("ReadSourceDiffs: %v", err)
	}
	if len(got) != want {
		t.Fatalf("rows = %d, want %d", len(got), want)
	}
	by := map[string]SourceDiff{}
	for _, d := range got {
		by[d.Field] = d
	}
	return by
}

// wantOpen fails unless d is open with the given first and last seen.
func wantOpen(t *testing.T, d SourceDiff, first, last time.Time) {
	t.Helper()
	if d.ResolvedAt != nil || !d.FirstSeen.Equal(first) || !d.LastSeen.Equal(last) {
		t.Errorf("%s = %+v, want open, first %v, last %v", d.Field, d, first, last)
	}
}

// wantResolved fails unless d is resolved at the given time.
func wantResolved(t *testing.T, d SourceDiff, at time.Time) {
	t.Helper()
	if d.ResolvedAt == nil || !d.ResolvedAt.Equal(at) {
		t.Errorf("%s = %+v, want resolved at %v", d.Field, d, at)
	}
}

func TestSetSourceDiffsKeepsFirstSeenAndDropsResolved(t *testing.T) {
	db := openDB(t)
	setDiffs(t, db, diffSession, []SourceDiff{
		{Field: fieldTokens, Parser: "10", Agentsview: "12", Explanation: "cache"},
		{Field: fieldBranch, Parser: "main", Agentsview: "dev"},
	}, t0)
	setDiffs(t, db, diffSession, []SourceDiff{{Field: fieldBranch, Parser: "main", Agentsview: "dev2"}}, t0.Add(time.Hour))

	by := diffsByField(t, db, 2)
	wantOpen(t, by[fieldBranch], t0, t0.Add(time.Hour))
	if by[fieldBranch].Agentsview != "dev2" {
		t.Errorf("branch value = %q, want dev2", by[fieldBranch].Agentsview)
	}
	wantResolved(t, by[fieldTokens], t0.Add(time.Hour))
	if !by[fieldTokens].LastSeen.Equal(t0) {
		t.Errorf("model_tokens last seen = %v, want %v", by[fieldTokens].LastSeen, t0)
	}

	setDiffs(t, db, diffSession, []SourceDiff{{Field: fieldTokens, Parser: "10", Agentsview: "12"}}, t0.Add(2*time.Hour))
	by = diffsByField(t, db, 2)
	wantOpen(t, by[fieldTokens], t0, t0.Add(2*time.Hour))
}

func TestSetSourceDiffsIdenticalPassAndResolvedStays(t *testing.T) {
	db := openDB(t)
	both := []SourceDiff{{Field: fieldA, Parser: "1", Agentsview: "2"}, {Field: fieldB, Parser: "3", Agentsview: "4"}}
	setDiffs(t, db, diffSession, both, t0)
	setDiffs(t, db, diffSession, both, t0.Add(time.Hour))
	by := diffsByField(t, db, 2)
	wantOpen(t, by[fieldA], t0, t0.Add(time.Hour))
	wantOpen(t, by[fieldB], t0, t0.Add(time.Hour))

	setDiffs(t, db, diffSession, both[:1], t0.Add(2*time.Hour))
	setDiffs(t, db, diffSession, both[:1], t0.Add(3*time.Hour))
	by = diffsByField(t, db, 2)
	wantResolved(t, by[fieldB], t0.Add(2*time.Hour))
	wantOpen(t, by[fieldA], t0, t0.Add(3*time.Hour))
}

func TestSetSourceDiffsRejectsEmptyKey(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	for name, c := range map[string]struct {
		repo, session, field string
	}{"repo": {"", "s", "f"}, "session": {diffRepo, "", "f"}, "field": {diffRepo, "s", ""}} {
		err := InTransaction(ctx, db, func(tx *Tx) error {
			return tx.SetSourceDiffs(ctx, c.repo, c.session, []SourceDiff{{Field: c.field}}, t0)
		})
		if err == nil {
			t.Errorf("empty %s: no error", name)
		}
	}
}
