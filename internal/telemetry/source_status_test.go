package telemetry

import (
	"context"
	"testing"
	"time"
)

func TestSourceStatusUpsert(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	set := func(state, detail string, at time.Time) {
		t.Helper()
		err := InTransaction(ctx, db, func(tx *Tx) error {
			return tx.SetSourceStatus(ctx, SourceStatus{Repo: "o/r", Source: "agentsview", State: state, Detail: detail, CheckedAt: at})
		})
		if err != nil {
			t.Fatalf("SetSourceStatus %s: %v", state, err)
		}
	}
	if _, ok, err := ReadSourceStatus(ctx, db, "o/r", "agentsview"); err != nil || ok {
		t.Fatalf("empty read = ok %v, err %v; want not found", ok, err)
	}
	set("unreachable", "connection refused", t0)
	set("ok", "", t0.Add(time.Hour))
	if n := count(t, db, `SELECT count(*) FROM source_status`); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	got, ok, err := ReadSourceStatus(ctx, db, "o/r", "agentsview")
	if err != nil || !ok {
		t.Fatalf("read: ok %v, err %v", ok, err)
	}
	if got.State != "ok" || got.Detail != "" || !got.CheckedAt.Equal(t0.Add(time.Hour)) || got.Repo != "o/r" || got.Source != "agentsview" {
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
