package telemetry

import (
	"context"
	"database/sql"
	"testing"
)

// Red when a NULL cost of a now-priced model stays NULL, when the price ignores a token kind
// (cache writes at the 1h rate), when an unknown model gets a cost, or when a stored cost moves.
func TestRepriceUsage(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	sid, _, err := RecordSession(ctx, db, session("s1", Line{Branch: "issue-5-x"}))
	if err != nil {
		t.Fatal(err)
	}
	m := int64(1_000_000)
	stored := 99.0
	for _, u := range []UsageRecord{
		{Origin: Origin{Source: "t", SourceID: "a", RecordedAt: t0}, SessionID: sid, Model: "claude-x",
			InputTokens: m, OutputTokens: m, CacheReadTokens: m, CacheWriteTokens: m},
		{Origin: Origin{Source: "t", SourceID: "b", RecordedAt: t0}, SessionID: sid, Model: "claude-y", InputTokens: m},
	} {
		if _, _, err := RecordUsage(ctx, db, u); err != nil {
			t.Fatal(err)
		}
	}
	sid2, _, err := RecordSession(ctx, db, session("s2", Line{Branch: "issue-5-x"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := RecordUsage(ctx, db, UsageRecord{Origin: Origin{Source: "t", SourceID: "c", RecordedAt: t0},
		SessionID: sid2, Model: "claude-x", InputTokens: m, Cost: &stored, CostKind: "estimate"}); err != nil {
		t.Fatal(err)
	}

	n, err := repriceWith(ctx, db, testTable())
	if err != nil || n != 1 {
		t.Fatalf("repriced %d, err %v; want 1", n, err)
	}
	cases := []struct {
		sourceID string
		cost     sql.NullFloat64
		kind     sql.NullString
	}{
		{"a", sql.NullFloat64{Float64: 11, Valid: true}, sql.NullString{String: "estimate", Valid: true}},
		{"b", sql.NullFloat64{}, sql.NullString{}},
		{"c", sql.NullFloat64{Float64: 99, Valid: true}, sql.NullString{String: "estimate", Valid: true}},
	}
	for _, c := range cases {
		var cost sql.NullFloat64
		var kind sql.NullString
		if err := db.QueryRow(`SELECT cost, cost_kind FROM usage WHERE source_id = ?`, c.sourceID).Scan(&cost, &kind); err != nil {
			t.Fatal(err)
		}
		if cost.Valid != c.cost.Valid || !near(cost.Float64, c.cost.Float64) || kind != c.kind {
			t.Errorf("%s: cost %v kind %v, want %v %v", c.sourceID, cost, kind, c.cost, c.kind)
		}
	}
}
