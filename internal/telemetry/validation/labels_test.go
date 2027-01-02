package validation

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

func label(t *testing.T, db *sql.DB, repo string, pr int, k Kind, by telemetry.AnnotatorKind, at time.Time) {
	t.Helper()
	if err := RecordLabel(context.Background(), db, repo, DefaultSample, pr, k, by, at); err != nil {
		t.Fatalf("RecordLabel %s#%d %s: %v", repo, pr, k, err)
	}
}

func TestLabelsNewestPerPRAndAnnotatorIgnoringCase(t *testing.T) {
	db := openDB(t)
	seed(t, db, "owner/repo", 1, 2, telemetry.RecoveryNone)
	label(t, db, "Owner/Repo", 1, KindFix, telemetry.AnnotatorHuman, now)
	// Same second: the later record wins.
	label(t, db, "owner/repo", 1, KindRevert, telemetry.AnnotatorHuman, now.Add(time.Nanosecond))
	label(t, db, "owner/repo", 1, KindNone, telemetry.AnnotatorLLM, now.Add(time.Hour))
	label(t, db, "owner/repo", 2, KindReopen, telemetry.AnnotatorLLM, now)
	got, err := Labels(context.Background(), db, "OWNER/REPO", telemetry.AnnotatorHuman)
	if err != nil {
		t.Fatalf("Labels: %v", err)
	}
	want := Label{Kind: KindRevert, At: time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)}
	if len(got) != 1 || got[1] != want {
		t.Errorf("Labels = %+v, want {1: %+v}", got, want)
	}
}

func TestRecordLabelRefusesUnknownKind(t *testing.T) {
	db := openDB(t)
	seed(t, db, "o/r", 1, 1, telemetry.RecoveryNone)
	if err := RecordLabel(context.Background(), db, "o/r", DefaultSample, 1, "maybe", telemetry.AnnotatorHuman, now); err == nil {
		t.Error("RecordLabel accepted kind maybe")
	}
}
