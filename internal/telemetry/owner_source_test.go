package telemetry

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func seedClaimOwner(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	ctx := context.Background()
	sid, _, err := RecordSession(ctx, db, session("s1", Line{Branch: "issue-5-x"}))
	if err != nil {
		t.Fatal(err)
	}
	err = InTransaction(ctx, db, func(tx *Tx) error {
		for _, u := range []UsageRecord{
			{Origin: Origin{Source: "transcript", SourceID: "transcript:s1:opus", RecordedAt: t0}, Model: "opus", InputTokens: 1},
			{Origin: Origin{Source: "otel", SourceID: "otel:s1:sonnet", RecordedAt: t0}, Model: "sonnet", InputTokens: 2},
		} {
			u.SessionID = sid
			if _, _, err := tx.RecordUsage(ctx, u); err != nil {
				return err
			}
		}
		_, _, err := tx.RecordSetup(ctx, SetupRecord{Origin: Origin{Source: "transcript", SourceID: "setup:s1", RecordedAt: t0},
			SessionID: sid, Model: ptr("opus"),
			Switches: []SetupSwitch{{At: t0.Add(time.Minute), Field: "model", From: "opus", To: "sonnet"}}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return sid
}

func ownedBy(t *testing.T, db *sql.DB, sid int64, src string) bool {
	t.Helper()
	ctx := context.Background()
	var ok bool
	err := InTransaction(ctx, db, func(tx *Tx) (err error) {
		ok, err = tx.OwnedBySource(ctx, 0, sid, src)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestClaimOwner(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	sid := seedClaimOwner(t, db)
	if !ownedBy(t, db, sid, "transcript") || !ownedBy(t, db, sid, "otel") {
		t.Fatal("both sources should own before the claim")
	}
	if err := InTransaction(ctx, db, func(tx *Tx) error { return tx.ClaimOwner(ctx, 0, sid, "otel") }); err != nil {
		t.Fatal(err)
	}
	if ownedBy(t, db, sid, "transcript") || !ownedBy(t, db, sid, "otel") {
		t.Error("after claim: want transcript false, otel true")
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM usage`:                       1,
		`SELECT count(*) FROM setups`:                      1,
		`SELECT count(*) FROM setup_switches`:              1,
		`SELECT count(*) FROM usage WHERE source = 'otel'`: 1,
	} {
		if n := count(t, db, q); n != want {
			t.Errorf("%s = %d, want %d", q, n, want)
		}
	}
}

func TestClaimOwnerDeleteTombstone(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	sid := seedClaimOwner(t, db)
	if err := InTransaction(ctx, db, func(tx *Tx) error { return tx.ClaimOwner(ctx, 0, sid, "otel") }); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM sync_tombstones WHERE tbl = 'usage' AND source = 'transcript' AND source_id = 'transcript:s1:opus'`); n != 1 {
		t.Errorf("%d usage tombstones of the removed transcript row, want 1", n)
	}
	if n := count(t, db, `SELECT count(*) FROM sync_tombstones WHERE source = 'otel'`); n != 0 {
		t.Errorf("%d tombstones of the kept otel row, want 0", n)
	}
}

func TestSetupSource(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	sid := seedClaimOwner(t, db)
	other, _, err := RecordSession(ctx, db, session("s2", Line{Branch: "main"}))
	if err != nil {
		t.Fatal(err)
	}
	for owner, want := range map[int64]string{sid: "transcript", other: ""} {
		var got string
		err := InTransaction(ctx, db, func(tx *Tx) (err error) {
			got, err = tx.SetupSource(ctx, 0, owner)
			return err
		})
		if err != nil || got != want {
			t.Errorf("SetupSource(session %d) = %q, %v; want %q", owner, got, err, want)
		}
	}
}

func TestSessionOwnedBySource(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	seedClaimOwner(t, db)
	h := session("s1", Line{}).Harness
	for _, c := range []struct {
		key, source string
		want        bool
	}{
		{"s1", "otel", true},
		{"s1", "agentsview", false},
		{"missing", "otel", false},
	} {
		var got bool
		err := InTransaction(ctx, db, func(tx *Tx) (err error) {
			got, err = tx.SessionOwnedBySource(ctx, h, c.key, c.source)
			return err
		})
		if err != nil || got != c.want {
			t.Errorf("SessionOwnedBySource(%s, %s) = %v, %v; want %v", c.key, c.source, got, err, c.want)
		}
	}
}
