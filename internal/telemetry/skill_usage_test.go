package telemetry

import (
	"context"
	"testing"
)

func skillUsage(sid int64, skill string, in int64) SkillUsageRecord {
	return SkillUsageRecord{
		UsageRecord: UsageRecord{
			Origin:      Origin{Source: "transcript", SourceID: "skill:s1:opus:" + skill, RecordedAt: t0},
			SessionID:   sid,
			Model:       "opus",
			InputTokens: in,
		},
		Skill: skill,
	}
}

func TestRecordSkillUsageIdempotent(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	sid := seedClaimOwner(t, db)
	var firstID int64
	for i, wantNew := range []bool{true, false} {
		err := InTransaction(ctx, db, func(tx *Tx) error {
			id, isNew, err := tx.RecordSkillUsage(ctx, skillUsage(sid, "brainstorming", 7))
			if err != nil {
				return err
			}
			if isNew != wantNew {
				t.Errorf("write %d: changed = %v, want %v", i, isNew, wantNew)
			}
			if i == 0 {
				firstID = id
			} else if id != firstID {
				t.Errorf("second id = %d, want %d", id, firstID)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, db, `SELECT count(*) FROM skill_usage`); n != 1 {
		t.Errorf("rows = %d, want 1", n)
	}
}

func TestRecordSkillUsageUpdatesTokens(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	sid := seedClaimOwner(t, db)
	for _, in := range []int64{7, 11} {
		if err := InTransaction(ctx, db, func(tx *Tx) error {
			_, _, err := tx.RecordSkillUsage(ctx, skillUsage(sid, "brainstorming", in))
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, db, `SELECT input_tokens FROM skill_usage`); n != 11 {
		t.Errorf("input_tokens = %d, want 11", n)
	}
}

// The empty skill is the rest row: the tokens outside every skill window.
func TestRecordSkillUsageRestRow(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	sid := seedClaimOwner(t, db)
	if err := InTransaction(ctx, db, func(tx *Tx) error {
		_, _, err := tx.RecordSkillUsage(ctx, skillUsage(sid, "", 1))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM skill_usage WHERE skill = ''`); n != 1 {
		t.Errorf("rest rows = %d, want 1", n)
	}
}

func TestPruneSkillUsage(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	sid := seedClaimOwner(t, db)
	ids := map[string]int64{}
	err := InTransaction(ctx, db, func(tx *Tx) error {
		for _, s := range []string{"a", "b", "c"} {
			id, _, err := tx.RecordSkillUsage(ctx, skillUsage(sid, s, 1))
			if err != nil {
				return err
			}
			ids[s] = id
		}
		// A row of another source is never pruned.
		other := skillUsage(sid, "d", 1)
		other.Source, other.SourceID = "otel", "skill:s1:opus:d"
		_, _, err := tx.RecordSkillUsage(ctx, other)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := InTransaction(ctx, db, func(tx *Tx) error {
		return tx.PruneSkillUsage(ctx, 0, sid, "transcript", []int64{ids["a"]})
	}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM skill_usage WHERE skill = 'a'`); n != 1 {
		t.Errorf("kept row gone")
	}
	if n := count(t, db, `SELECT count(*) FROM skill_usage WHERE skill IN ('b', 'c')`); n != 0 {
		t.Errorf("pruned rows left: %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM skill_usage WHERE skill = 'd'`); n != 1 {
		t.Errorf("row of another source was pruned")
	}
	if err := InTransaction(ctx, db, func(tx *Tx) error {
		return tx.PruneSkillUsage(ctx, 0, sid, "transcript", nil)
	}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM skill_usage`); n != 1 {
		t.Errorf("rows after empty keep = %d, want 1 (the other source)", n)
	}
}
