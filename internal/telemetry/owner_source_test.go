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

// TestRecordUsagePerChainPart proves one row per (owner, model, chain part): two parts of one model
// are two rows, and an offering of a part under another source id finds the row of that part.
func TestRecordUsagePerChainPart(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	sid := seedClaimOwner(t, db)
	rec := func(sourceID, part string, in int64) int64 {
		t.Helper()
		id, _, err := RecordUsage(ctx, db, UsageRecord{Origin: Origin{Source: "otel", SourceID: sourceID, RecordedAt: t0},
			SessionID: sid, Model: "sonnet", ChainPart: part, InputTokens: in})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	review := rec("otel:s1:sonnet:spec_review", "spec_review", 5)
	if again := rec("otel:s1:sonnet:spec_review:other", "spec_review", 6); again != review {
		t.Errorf("second offering of spec_review: id %d, want %d", again, review)
	}
	got := count(t, db, `SELECT count(*) FROM usage WHERE session_id = ? AND model = 'sonnet'`, sid)
	if got != 2 {
		t.Errorf("%d sonnet rows, want 2 (part '' and spec_review)", got)
	}
	if n := count(t, db, `SELECT input_tokens FROM usage WHERE chain_part = 'spec_review'`); n != 6 {
		t.Errorf("spec_review input = %d, want 6", n)
	}
}

// TestPruneUsage proves that PruneUsage removes the rows of the owner and source that are not kept,
// and leaves the kept rows and the rows of another source alone.
func TestPruneUsage(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	sid := seedClaimOwner(t, db)
	keep, _, err := RecordUsage(ctx, db, UsageRecord{Origin: Origin{Source: "otel", SourceID: "otel:s1:sonnet:lane", RecordedAt: t0},
		SessionID: sid, Model: "sonnet", ChainPart: "lane", InputTokens: 3})
	if err != nil {
		t.Fatal(err)
	}
	if err := InTransaction(ctx, db, func(tx *Tx) error { return tx.PruneUsage(ctx, 0, sid, "otel", []int64{keep}) }); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM usage WHERE source = 'otel'`:                         1,
		`SELECT count(*) FROM usage WHERE source = 'otel' AND chain_part = 'lane'`: 1,
		`SELECT count(*) FROM usage WHERE source = 'transcript'`:                   1,
	} {
		if n := count(t, db, q); n != want {
			t.Errorf("%s = %d, want %d", q, n, want)
		}
	}
}

func TestSessionHasTrajectory(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	const onMain = "s2"
	linked := session("s1", Line{}).SessionKey
	seedClaimOwner(t, db) // that session is on an issue branch
	if _, _, err := RecordSession(ctx, db, session(onMain, Line{Branch: "main"})); err != nil {
		t.Fatal(err)
	}
	h := session("s1", Line{}).Harness
	for key, want := range map[string]bool{linked: true, onMain: false, "missing": false} {
		var got bool
		err := InTransaction(ctx, db, func(tx *Tx) (err error) {
			got, err = tx.SessionHasTrajectory(ctx, h, key)
			return err
		})
		if err != nil || got != want {
			t.Errorf("SessionHasTrajectory(%s) = %v, %v; want %v", key, got, err, want)
		}
	}
}
