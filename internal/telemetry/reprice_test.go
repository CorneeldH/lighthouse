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

// Red when a NULL cost of a skill_usage row stays NULL after its model got a price, so that the
// cost per skill differs from that in usage, or when an unknown model or a stored cost changes.
func TestRepriceSkillUsage(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	sid, _, err := RecordSession(ctx, db, session("s1", Line{Branch: "issue-5-x"}))
	if err != nil {
		t.Fatal(err)
	}
	m := int64(1_000_000)
	stored := 99.0
	row := func(id, model, skill string) SkillUsageRecord {
		return SkillUsageRecord{UsageRecord: UsageRecord{Origin: Origin{Source: "t", SourceID: id, RecordedAt: t0},
			SessionID: sid, Model: model, InputTokens: m, OutputTokens: m, CacheReadTokens: m, CacheWriteTokens: m}, Skill: skill}
	}
	kept := row("c", "claude-x", "kept")
	kept.Cost, kept.CostKind = &stored, "estimate"
	if err := InTransaction(ctx, db, func(tx *Tx) error {
		for _, u := range []SkillUsageRecord{row("a", "claude-x", ""), row("b", "claude-y", "s"), kept} {
			if _, _, err := tx.RecordSkillUsage(ctx, u); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repriceWith(ctx, db, testTable()); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, id := range []string{"a", "b", "c"} {
		var s string
		if err := db.QueryRow(`SELECT ifnull(cost, '-') || ' ' || ifnull(cost_kind, '-') FROM skill_usage
			WHERE source_id = ?`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		got[id] = s
	}
	want := map[string]string{"a": "11.0 estimate", "b": "- -", "c": "99.0 estimate"}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s: %q, want %q", id, got[id], w)
		}
	}
}
