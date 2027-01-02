package report

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/validation"
)

// validationFixture returns a database with two recovered and two unrecovered
// PRs in o/r and one PR in o/s, and a Reader on a read-only handle.
func validationFixture(t *testing.T) (*sql.DB, *Reader) {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "l.db")
	rw, err := store.OpenShared(ctx, path)
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	t.Cleanup(func() { _ = rw.Close() })
	f := &fixture{t: t, db: rw.DB}
	for pr, status := range map[int]string{1: "recovered", 2: "recovered", 3: "none", 4: "none"} {
		f.addRecovery(f.addTrajectory("o/r", pr), pr, status, at(pr), nil)
	}
	f.addRecovery(f.addTrajectory("o/s", 9), 9, "none", at(9), nil)
	ro, err := store.OpenReadOnlyLive(ctx, path)
	if err != nil {
		t.Fatalf("OpenReadOnlyLive: %v", err)
	}
	t.Cleanup(func() { _ = ro.Close() })
	return rw.DB, NewReader(ro.DB, func() time.Time { return at(100) })
}

func wantValidation(t *testing.T, r *Reader, f Filter, want []Validation) {
	t.Helper()
	rep, err := r.Components(context.Background(), f)
	if err != nil {
		t.Fatalf("Components: %v", err)
	}
	if !reflect.DeepEqual(rep.Validation, want) {
		t.Errorf("Validation of %+v = %+v; want %+v", f, rep.Validation, want)
	}
}

func TestComponentsValidationState(t *testing.T) {
	db, r := validationFixture(t)
	ctx := context.Background()
	none := []Validation{{Repo: "o/r"}, {Repo: "o/s"}}
	wantValidation(t, r, Filter{}, none)

	if _, err := validation.Draw(ctx, db, "o/r", validation.DefaultSample, 2, 7, at(50)); err != nil {
		t.Fatalf("Draw: %v", err)
	}
	label := func(pr int, k validation.Kind) {
		when := time.Date(2026, 4, pr, 12, 0, 0, 0, time.UTC)
		if err := validation.RecordLabel(ctx, db, "o/r", validation.DefaultSample, pr, k, telemetry.AnnotatorHuman, when); err != nil {
			t.Fatalf("RecordLabel %d: %v", pr, err)
		}
	}
	label(1, validation.KindFix)
	wantValidation(t, r, Filter{Repo: "o/r"}, []Validation{{Repo: "o/r", Date: "2026-04-01", Labeled: 1, Total: 4}})

	label(2, validation.KindFix)
	label(3, validation.KindNone)
	label(4, validation.KindNone)
	kappa := 1.0
	done := Validation{Repo: "o/r", Kappa: &kappa, Date: "2026-04-04", Labeled: 4, Total: 4}
	wantValidation(t, r, Filter{}, []Validation{done, {Repo: "o/s"}})
	wantValidation(t, r, Filter{Repo: "o/s"}, []Validation{{Repo: "o/s"}})
	wantValidation(t, r, Filter{Repo: "o/absent"}, []Validation{})
}

func TestComponentsValidationWithoutSampleTables(t *testing.T) {
	db, r := validationFixture(t)
	for _, table := range []string{"recovery_sample_prs", "recovery_samples"} {
		if _, err := db.Exec(`DROP TABLE ` + table); err != nil {
			t.Fatalf("drop %s: %v", table, err)
		}
	}
	wantValidation(t, r, Filter{}, []Validation{{Repo: "o/r"}, {Repo: "o/s"}})
}
