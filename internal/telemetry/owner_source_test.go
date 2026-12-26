package telemetry

import (
	"context"
	"testing"
	"time"
)

func TestClaimOwner(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	sid, _, err := RecordSession(ctx, db, session("s1", Line{Branch: "issue-5-x"}))
	if err != nil {
		t.Fatal(err)
	}
	if err := InTransaction(ctx, db, func(tx *Tx) error {
		if _, _, err := tx.RecordUsage(ctx, UsageRecord{Origin: Origin{Source: "transcript", SourceID: "transcript:s1:opus", RecordedAt: t0},
			SessionID: sid, Model: "opus", InputTokens: 1}); err != nil {
			return err
		}
		if _, _, err := tx.RecordUsage(ctx, UsageRecord{Origin: Origin{Source: "otel", SourceID: "otel:s1:sonnet", RecordedAt: t0},
			SessionID: sid, Model: "sonnet", InputTokens: 2}); err != nil {
			return err
		}
		_, _, err := tx.RecordSetup(ctx, SetupRecord{Origin: Origin{Source: "transcript", SourceID: "setup:s1", RecordedAt: t0},
			SessionID: sid, Model: ptr("opus"),
			Switches: []SetupSwitch{{At: t0.Add(time.Minute), Field: "model", From: "opus", To: "sonnet"}}})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	owned := func(src string) bool {
		var ok bool
		if err := InTransaction(ctx, db, func(tx *Tx) error {
			var err error
			ok, err = tx.OwnedBySource(ctx, 0, sid, src)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !owned("transcript") || !owned("otel") {
		t.Fatal("both sources should own before the claim")
	}
	if err := InTransaction(ctx, db, func(tx *Tx) error { return tx.ClaimOwner(ctx, 0, sid, "otel") }); err != nil {
		t.Fatal(err)
	}
	if owned("transcript") || !owned("otel") {
		t.Errorf("after claim: transcript %v, otel %v; want false, true", owned("transcript"), owned("otel"))
	}
	if n := count(t, db, `SELECT count(*) FROM usage WHERE session_id = ?`, sid); n != 1 {
		t.Errorf("usage rows = %d, want 1 (the otel row)", n)
	}
	if n := count(t, db, `SELECT count(*) FROM usage WHERE source = 'otel'`); n != 1 {
		t.Errorf("otel usage rows = %d, want 1", n)
	}
	if n := count(t, db, `SELECT count(*) FROM setups WHERE session_id = ?`, sid); n != 1 {
		t.Errorf("setups = %d, want 1", n)
	}
	if n := count(t, db, `SELECT count(*) FROM setup_switches`); n != 1 {
		t.Errorf("setup_switches = %d, want 1", n)
	}
}
