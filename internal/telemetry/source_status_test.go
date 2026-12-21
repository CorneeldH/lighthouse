package telemetry

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func setSourceStatus(t *testing.T, db *sql.DB, state, detail string, at time.Time) {
	t.Helper()
	ctx := context.Background()
	err := InTransaction(ctx, db, func(tx *Tx) error {
		return tx.SetSourceStatus(ctx, SourceStatus{Repo: "o/r", Source: "agentsview", State: state, Detail: detail, CheckedAt: at})
	})
	if err != nil {
		t.Fatalf("SetSourceStatus %s: %v", state, err)
	}
}

func TestSourceStatusUpsert(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	if _, ok, err := ReadSourceStatus(ctx, db, "o/r", "agentsview"); err != nil || ok {
		t.Fatalf("empty read = ok %v, err %v; want not found", ok, err)
	}
	setSourceStatus(t, db, "unreachable", "connection refused", t0)
	setSourceStatus(t, db, "ok", "", t0.Add(time.Hour))
	if n := count(t, db, `SELECT count(*) FROM source_status`); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	got, ok, err := ReadSourceStatus(ctx, db, "o/r", "agentsview")
	if err != nil || !ok {
		t.Fatalf("read: ok %v, err %v", ok, err)
	}
	if !got.CheckedAt.Equal(t0.Add(time.Hour)) {
		t.Errorf("checked_at = %v, want %v", got.CheckedAt, t0.Add(time.Hour))
	}
	got.CheckedAt = time.Time{}
	if got != (SourceStatus{Repo: "o/r", Source: "agentsview", State: "ok"}) {
		t.Errorf("status = %+v, want the last one", got)
	}
}

func TestSourceStatusUnknownState(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	err := InTransaction(ctx, db, func(tx *Tx) error {
		return tx.SetSourceStatus(ctx, SourceStatus{Repo: "o/r", Source: "agentsview", State: "bogus", CheckedAt: t0})
	})
	if err == nil {
		t.Fatal("unknown state accepted")
	}
	if n := count(t, db, `SELECT count(*) FROM source_status`); n != 0 {
		t.Errorf("rows = %d, want 0", n)
	}
}
