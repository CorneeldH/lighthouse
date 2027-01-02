package store

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
)

func samplePRDecision() PRDecision {
	return PRDecision{
		Repo:  "o/r",
		PR:    7,
		Head:  "abc123",
		Point: "merge-auto",
		Kind:  "dependabot",
		Decision: decision.Decision{
			Point:   "merge-auto",
			Object:  "o/r#7",
			Answer:  "yes",
			Decider: decision.DeciderKind("rule"),
			By:      "rule",
		},
		At: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC),
	}
}

func TestPRDecisionRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := openScoreDB(t)
	d := samplePRDecision()
	if err := PutPRDecision(ctx, db, d); err != nil {
		t.Fatalf("PutPRDecision: %v", err)
	}
	got, ok, err := GetPRDecision(ctx, db, d.Repo, d.PR, d.Head)
	if err != nil || !ok {
		t.Fatalf("GetPRDecision ok=%v err=%v", ok, err)
	}
	if !reflect.DeepEqual(got, d) {
		t.Errorf("got %+v, want %+v", got, d)
	}
	if _, ok, err := GetPRDecision(ctx, db, d.Repo, d.PR, "other-head"); err != nil || ok {
		t.Errorf("other head: ok=%v err=%v, want false, nil", ok, err)
	}
}

func TestPRDecisionUpsert(t *testing.T) {
	ctx := context.Background()
	db := openScoreDB(t)
	d := samplePRDecision()
	if err := PutPRDecision(ctx, db, d); err != nil {
		t.Fatalf("first put: %v", err)
	}
	d.Kind = "pins"
	d.Decision.Answer = "no"
	d.At = d.At.Add(time.Hour)
	if err := PutPRDecision(ctx, db, d); err != nil {
		t.Fatalf("second put: %v", err)
	}
	got, ok, err := GetPRDecision(ctx, db, d.Repo, d.PR, d.Head)
	if err != nil || !ok {
		t.Fatalf("get ok=%v err=%v", ok, err)
	}
	if !reflect.DeepEqual(got, d) {
		t.Errorf("got %+v, want %+v", got, d)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pr_decisions`).Scan(&n); err != nil || n != 1 {
		t.Errorf("rows = %d, err %v; want 1", n, err)
	}
}
