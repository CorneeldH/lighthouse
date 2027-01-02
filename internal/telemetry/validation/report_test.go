package validation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// labelSample labels the sampled PRs of each stratum in draw order: the first
// recFix heuristic positives and the first noneFix negatives fix, the rest none.
func labelSample(t *testing.T, db *sql.DB, s Sample, recFix, noneFix int) {
	t.Helper()
	left := map[bool]int{true: recFix, false: noneFix}
	for _, p := range s.PRs {
		k := KindNone
		if left[p.Recovered] > 0 {
			k = KindFix
			left[p.Recovered]--
		}
		label(t, db, s.Repo, p.PR, k, telemetry.AnnotatorHuman, now)
	}
}

func report(t *testing.T, db *sql.DB, repo string) Report {
	t.Helper()
	r, err := BuildReport(context.Background(), db, repo, DefaultSample)
	if err != nil {
		t.Fatalf("BuildReport %s: %v", repo, err)
	}
	return r
}

// weighted draws 10 + 10 PRs from 100 recovered and 300 none.
func weighted(t *testing.T) (*sql.DB, Sample) {
	t.Helper()
	db := openDB(t)
	seed(t, db, "o/r", 1, 100, telemetry.RecoveryRecovered)
	seed(t, db, "o/r", 101, 300, telemetry.RecoveryNone)
	return db, draw(t, db, "o/r", 10, 7)
}

// checkWeighted checks the header and the cells of the fully labelled sample of
// TestReportWeighsStrata.
func checkWeighted(t *testing.T, r Report) {
	t.Helper()
	got := r
	got.Counts, got.Weighted, got.Kappa, got.Low, got.High, got.Kinds, got.Routes = Cells{}, Cells{}, nil, nil, nil, nil, nil
	want := Report{Repo: "o/r", Sample: "829", Total: 20, Labeled: 20, Validated: true,
		Date: "2027-01-02", Verdict: "undecided", ExtraLabels: got.ExtraLabels}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("report = %+v, want %+v", got, want)
	}
	if want := (Cells{TP: 8, FP: 2, FN: 1, TN: 9}); r.Counts != want {
		t.Errorf("Counts = %+v, want %+v", r.Counts, want)
	}
	if want := (Cells{TP: 80, FP: 20, FN: 30, TN: 270}); r.Weighted != want {
		t.Errorf("Weighted = %+v, want %+v", r.Weighted, want)
	}
}

func TestReportWeighsStrata(t *testing.T) {
	db, s := weighted(t)
	labelSample(t, db, s, 8, 1)
	r := report(t, db, "o/r")
	checkWeighted(t, r)
	if r.Kappa == nil || r.Low == nil || r.High == nil {
		t.Fatalf("no kappa or interval: %+v", r)
	}
	if math.Abs(*r.Kappa-0.677419) > 1e-6 || *r.Low >= *r.Kappa || *r.High <= *r.Kappa {
		t.Errorf("kappa %v, interval %v-%v", *r.Kappa, *r.Low, *r.High)
	}
	if r.ExtraLabels < 1 {
		t.Errorf("ExtraLabels = %d, want an estimate", r.ExtraLabels)
	}
	again := report(t, db, "o/r")
	if *again.Low != *r.Low || *again.High != *r.High {
		t.Errorf("interval %v-%v, then %v-%v", *r.Low, *r.High, *again.Low, *again.High)
	}
}

func checkNotValidated(t *testing.T, r Report) {
	t.Helper()
	if r.Validated || r.Kappa != nil || r.Low != nil || r.High != nil || r.Verdict != "not_validated" {
		t.Errorf("want not validated without kappa: %+v", r)
	}
}

func TestReportPartialIsNotValidated(t *testing.T) {
	db, s := weighted(t)
	for _, p := range s.PRs[1:] {
		label(t, db, "o/r", p.PR, KindNone, telemetry.AnnotatorHuman, now)
	}
	r := report(t, db, "o/r")
	checkNotValidated(t, r)
	if r.Labeled != 19 || r.Total != 20 {
		t.Errorf("%d/%d, want 19/20", r.Labeled, r.Total)
	}
}

// A labeller who reads the report between sessions must not learn the heuristic
// outcome of the PRs just judged.
func TestReportPartialHidesTheHeuristic(t *testing.T) {
	db, s := weighted(t)
	for _, p := range s.PRs[:10] {
		label(t, db, "o/r", p.PR, KindFix, telemetry.AnnotatorHuman, now)
	}
	want := Report{Repo: "o/r", Sample: "829", Total: 20, Labeled: 10, Date: "2027-01-02",
		Verdict: "not_validated", Kinds: map[Kind]int{}, Routes: map[string]Cells{}}
	if got := report(t, db, "o/r"); !reflect.DeepEqual(got, want) {
		t.Errorf("report = %+v, want %+v", got, want)
	}
}

func checkEncodes(t *testing.T, r Report) {
	t.Helper()
	for _, c := range []Cells{r.Counts, r.Weighted} {
		for _, v := range []float64{c.TP, c.FP, c.FN, c.TN} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Errorf("cell %v in %+v", v, r)
			}
		}
	}
	if _, err := json.Marshal(r); err != nil {
		t.Errorf("Marshal: %v", err)
	}
}

func TestReportNoLabelsOrEmptyStratumEncodes(t *testing.T) {
	db, _ := weighted(t)
	fresh := report(t, db, "o/r")
	checkEncodes(t, fresh)
	checkNotValidated(t, fresh)
	if fresh.Labeled != 0 || fresh.Total != 20 || fresh.Date != "" || fresh.Weighted != (Cells{}) {
		t.Errorf("fresh report = %+v", fresh)
	}

	seed(t, db, "o/none", 500, 5, telemetry.RecoveryNone)
	s := draw(t, db, "o/none", 10, 7)
	labelSample(t, db, s, 0, 1)
	r := report(t, db, "o/none")
	checkEncodes(t, r)
	if want := (Cells{FN: 1, TN: 4}); !r.Validated || r.Weighted != want {
		t.Errorf("empty recovered stratum: %+v, want weighted %+v", r, want)
	}
}

func TestReportAllNoneIsUndefined(t *testing.T) {
	db := openDB(t)
	seed(t, db, "o/r", 1, 5, telemetry.RecoveryNone)
	labelSample(t, db, draw(t, db, "o/r", 10, 7), 0, 0)
	r := report(t, db, "o/r")
	checkEncodes(t, r)
	if !r.Validated || r.Kappa != nil || r.Low != nil || r.High != nil || r.Verdict != "undefined" {
		t.Errorf("report = %+v, want validated and undefined", r)
	}
}

func TestNewestLabelWinsAndLLMDoesNotCount(t *testing.T) {
	db := openDB(t)
	seed(t, db, "o/r", 1, 2, telemetry.RecoveryNone)
	draw(t, db, "o/r", 10, 7)
	label(t, db, "o/r", 1, KindFix, telemetry.AnnotatorHuman, now)
	label(t, db, "o/r", 1, KindNone, telemetry.AnnotatorHuman, now.Add(24*time.Hour))
	label(t, db, "o/r", 2, KindNone, telemetry.AnnotatorHuman, now)
	label(t, db, "o/r", 2, KindFix, telemetry.AnnotatorLLM, now.Add(48*time.Hour))
	r := report(t, db, "o/r")
	if r.Labeled != 2 || r.Counts != (Cells{TN: 2}) || r.Date != "2027-01-03" {
		t.Errorf("report = %+v, want two human labels none, the newest of 2027-01-03", r)
	}
}

func TestReportCountsPerRouteAndKind(t *testing.T) {
	db := openDB(t)
	seed(t, db, "o/r", 1, 2, telemetry.RecoveryRecovered)
	seed(t, db, "o/r", 3, 2, telemetry.RecoveryNone)
	seedRoute(t, db, "o/r", 1, 1, "4b")
	seedRoute(t, db, "o/r", 3, 3, "4b")
	draw(t, db, "o/r", 10, 7)
	for pr, k := range map[int]Kind{1: KindRevert, 2: KindNone, 3: KindReopen, 4: KindNone} {
		label(t, db, "o/r", pr, k, telemetry.AnnotatorHuman, now)
	}
	r := report(t, db, "o/r")
	if want := map[Kind]int{KindNone: 2, KindRevert: 1, KindReopen: 1}; !maps.Equal(r.Kinds, want) {
		t.Errorf("Kinds = %v, want %v", r.Kinds, want)
	}
	want := map[string]Cells{"4b": {TP: 1, FN: 1}, "unknown": {FP: 1, TN: 1}}
	if !maps.Equal(r.Routes, want) {
		t.Errorf("Routes = %+v, want %+v", r.Routes, want)
	}
}

func TestReportsEveryRepoOfTheSample(t *testing.T) {
	db := openDB(t)
	seed(t, db, "o/b", 1, 1, telemetry.RecoveryNone)
	seed(t, db, "o/a", 2, 2, telemetry.RecoveryNone)
	seed(t, db, "o/c", 4, 1, telemetry.RecoveryNone)
	draw(t, db, "o/b", 10, 7)
	draw(t, db, "o/a", 10, 7)
	if _, err := Draw(context.Background(), db, "o/c", "other", 10, 7, now); err != nil {
		t.Fatalf("Draw: %v", err)
	}
	got, err := Reports(context.Background(), db, DefaultSample)
	if err != nil {
		t.Fatalf("Reports: %v", err)
	}
	if len(got) != 2 || got[0].Repo != "o/a" || got[0].Total != 2 || got[1].Repo != "o/b" || got[1].Total != 1 {
		t.Errorf("Reports = %+v, want o/a and o/b", got)
	}
	if _, err := BuildReport(context.Background(), db, "o/c", DefaultSample); !errors.Is(err, ErrNoSample) {
		t.Errorf("BuildReport without a sample = %v, want ErrNoSample", err)
	}
}
