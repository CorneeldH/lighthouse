package validation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

var (
	base = time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	now  = time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	s, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s.DB
}

// seed records the recoveries of the PRs first..first+n-1 of repo, each on the
// issue with the PR's number, merged pr hours after base.
func seed(t *testing.T, db *sql.DB, repo string, first, n int, status telemetry.RecoveryStatus) {
	t.Helper()
	for pr := first; pr < first+n; pr++ {
		mergedAt := base.Add(time.Duration(pr) * time.Hour)
		rec := telemetry.Recovery{PR: pr, MergedAt: mergedAt, Status: status}
		if status == telemetry.RecoveryRecovered {
			rec.Items = []telemetry.RecoveryItem{{Kind: "fix", Ref: "abc", At: mergedAt.Add(time.Hour)}}
		}
		_, _, err := telemetry.RecordRecovery(context.Background(), db, telemetry.RecoveryRecord{
			Origin: telemetry.Origin{Source: "recovery", SourceID: fmt.Sprintf("%s#%d", repo, pr), RecordedAt: now},
			Repo:   repo, Issue: pr, Recovery: rec,
		})
		if err != nil {
			t.Fatalf("RecordRecovery %s#%d: %v", repo, pr, err)
		}
	}
}

func draw(t *testing.T, db *sql.DB, repo string, perClass int, randSeed int64) Sample {
	t.Helper()
	s, err := Draw(context.Background(), db, repo, DefaultSample, perClass, randSeed, now)
	if err != nil {
		t.Fatalf("Draw %s: %v", repo, err)
	}
	return s
}

func numbers(prs []PR) []int {
	out := order(prs)
	slices.Sort(out)
	return out
}

func strata(prs []PR) (recovered, none int) {
	for _, p := range prs {
		if p.Recovered {
			recovered++
		} else {
			none++
		}
	}
	return recovered, none
}

// PRs 1-40 are recovered, 41-100 none, 101-103 open.
func seedPopulation(t *testing.T, db *sql.DB, repo string) {
	t.Helper()
	seed(t, db, repo, 1, 40, telemetry.RecoveryRecovered)
	seed(t, db, repo, 41, 60, telemetry.RecoveryNone)
	seed(t, db, repo, 101, 3, telemetry.RecoveryOpen)
}

func TestDrawTakesEachStratumAndRecordsRouteAndPopulation(t *testing.T) {
	db := openDB(t)
	seedPopulation(t, db, "o/r")
	seedRoute(t, db, "o/r", 1, 100, "4b")
	drawn := draw(t, db, "o/r", DefaultPerClass, 7)
	loaded, err := Load(context.Background(), db, "o/r", DefaultSample)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	checkFirstDraw(t, drawn)
	checkFirstDraw(t, loaded)
	// Draw order comes from the hash, so the strata are mixed, not one block each.
	changes := 0
	for i := 1; i < len(drawn.PRs); i++ {
		if drawn.PRs[i].Recovered != drawn.PRs[i-1].Recovered {
			changes++
		}
	}
	if changes < 2 {
		t.Errorf("strata are not interleaved: %+v", drawn.PRs)
	}
	if !slices.Equal(drawn.PRs, loaded.PRs) {
		t.Errorf("Load order differs from Draw order:\n%v\n%v", drawn.PRs, loaded.PRs)
	}
}

func seedRoute(t *testing.T, db *sql.DB, repo string, first, last int, route string) {
	t.Helper()
	for issue := first; issue <= last; issue++ {
		if err := telemetry.RecordTraits(context.Background(), db, telemetry.Traits{Repo: repo, Issue: issue, Route: &route}); err != nil {
			t.Fatalf("RecordTraits: %v", err)
		}
	}
}

// checkFirstDraw checks the draw of 15 per stratum from seedPopulation with seed 7.
func checkFirstDraw(t *testing.T, s Sample) {
	t.Helper()
	if rec, none := strata(s.PRs); rec != 15 || none != 15 {
		t.Errorf("%d recovered, %d none; want 15, 15", rec, none)
	}
	// PR 100 is the newest closed one; the open PRs do not count.
	want := Sample{Repo: "o/r", Name: "829", Seed: 7, PopulationRecovered: 40, PopulationNone: 60,
		Cutoff: time.Date(2026, 9, 5, 16, 0, 0, 0, time.UTC), DrawnAt: now}
	got := s
	got.PRs = nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("header = %+v, want %+v", got, want)
	}
	for _, p := range s.PRs {
		wantPR := PR{PR: p.PR, Issue: p.PR, MergedAt: base.Add(time.Duration(p.PR) * time.Hour), Route: "4b", Recovered: p.PR <= 40}
		if p.PR > 100 || p != wantPR {
			t.Errorf("wrong PR %+v", p)
		}
	}
}

func TestDrawUnmeasuredRouteIsEmpty(t *testing.T) {
	db := openDB(t)
	seed(t, db, "o/r", 1, 1, telemetry.RecoveryNone)
	if s := draw(t, db, "o/r", DefaultPerClass, 1); len(s.PRs) != 1 || s.PRs[0].Route != "" {
		t.Errorf("PRs = %+v, want one without a route", s.PRs)
	}
}

func TestDrawIsRepeatable(t *testing.T) {
	first := draw(t, openSeeded(t), "o/r", 15, 7)
	if same := draw(t, openSeeded(t), "o/r", 15, 7); !slices.Equal(first.PRs, same.PRs) {
		t.Errorf("same seed, different sample:\n%v\n%v", numbers(first.PRs), numbers(same.PRs))
	}
	if diff := draw(t, openSeeded(t), "o/r", 15, 8); slices.Equal(numbers(first.PRs), numbers(diff.PRs)) {
		t.Errorf("seed 8 drew the sample of seed 7: %v", numbers(diff.PRs))
	}
}

func TestDrawTopsUp(t *testing.T) {
	db := openSeeded(t)
	first := draw(t, db, "o/r", 15, 7)
	// Measured after the draw: 200-229 merged after the cutoff.
	seed(t, db, "o/r", 200, 30, telemetry.RecoveryRecovered)
	more, err := Draw(context.Background(), db, "o/r", DefaultSample, 20, 99, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("second Draw: %v", err)
	}
	if rec, none := strata(more.PRs); rec != 20 || none != 20 {
		t.Errorf("%d recovered, %d none; want 20, 20", rec, none)
	}
	for _, p := range first.PRs {
		if !slices.Contains(more.PRs, p) {
			t.Errorf("first draw's PR %+v is gone or rewritten", p)
		}
	}
	if highest := slices.Max(numbers(more.PRs)); highest > 100 {
		t.Errorf("PR %d was merged after the cutoff", highest)
	}
	got, want := more, first
	got.PRs, want.PRs = nil, nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("header changed: %+v, want %+v", got, want)
	}
	if less := draw(t, db, "o/r", 5, 7); len(less.PRs) != 40 {
		t.Errorf("smaller perClass left %d PRs, want 40", len(less.PRs))
	}
}

func openSeeded(t *testing.T) *sql.DB {
	t.Helper()
	db := openDB(t)
	seedPopulation(t, db, "o/r")
	return db
}

func TestDrawShortStratumTakesAll(t *testing.T) {
	db := openDB(t)
	seed(t, db, "o/r", 1, 4, telemetry.RecoveryRecovered)
	seed(t, db, "o/r", 41, 60, telemetry.RecoveryNone)
	s := draw(t, db, "o/r", 15, 7)
	if rec, none := strata(s.PRs); rec != 4 || none != 15 {
		t.Errorf("%d recovered, %d none; want 4, 15", rec, none)
	}
}

func TestDrawKeepsReposApart(t *testing.T) {
	db := openDB(t)
	seed(t, db, "o/a", 1, 3, telemetry.RecoveryRecovered)
	seed(t, db, "o/b", 10, 2, telemetry.RecoveryNone)
	a, b := draw(t, db, "o/a", 15, 7), draw(t, db, "o/b", 15, 7)
	if got := numbers(a.PRs); !slices.Equal(got, []int{1, 2, 3}) || a.PopulationNone != 0 {
		t.Errorf("o/a = %v, none %d", got, a.PopulationNone)
	}
	if got := numbers(b.PRs); !slices.Equal(got, []int{10, 11}) || b.PopulationRecovered != 0 {
		t.Errorf("o/b = %v, recovered %d", got, b.PopulationRecovered)
	}
}

func TestDrawEmptyPopulation(t *testing.T) {
	db := openDB(t)
	seed(t, db, "o/r", 1, 2, telemetry.RecoveryOpen)
	_, err := Draw(context.Background(), db, "o/r", DefaultSample, 15, 7, now)
	if err == nil || !strings.Contains(err.Error(), "lighthouse measure-recovery --repo-dir <path> --days 90") {
		t.Fatalf("err = %v, want it to name measure-recovery", err)
	}
	if _, err := Load(context.Background(), db, "o/r", DefaultSample); !errors.Is(err, ErrNoSample) {
		t.Errorf("Load after a failed draw = %v, want ErrNoSample", err)
	}
}

func TestSampleRepoIgnoresCase(t *testing.T) {
	db := openDB(t)
	seed(t, db, "owner/repo", 1, 2, telemetry.RecoveryNone)
	draw(t, db, "Owner/Repo", 15, 7)
	s, err := Load(context.Background(), db, "owner/repo", DefaultSample)
	if err != nil || len(s.PRs) != 2 {
		t.Fatalf("Load = %d PRs, %v; want 2", len(s.PRs), err)
	}
}

func order(prs []PR) []int {
	var out []int
	for _, p := range prs {
		out = append(out, p.PR)
	}
	return out
}

// The draw order is the ascending SHA-256 of "<seed>:<repo in lowercase>:<pr>";
// the orders below are computed outside this package.
func TestDrawOrderHashesSeedRepoAndPR(t *testing.T) {
	db := openDB(t)
	seed(t, db, "o/r", 1, 6, telemetry.RecoveryNone)
	seed(t, db, "O/B", 1, 6, telemetry.RecoveryNone)
	if got, want := order(draw(t, db, "o/r", 15, 7).PRs), []int{3, 2, 5, 6, 1, 4}; !slices.Equal(got, want) {
		t.Errorf("o/r order = %v, want %v", got, want)
	}
	if got, want := order(draw(t, db, "O/B", 15, 7).PRs), []int{1, 4, 3, 6, 5, 2}; !slices.Equal(got, want) {
		t.Errorf("O/B order = %v, want %v", got, want)
	}
}

func TestDrawTakesPROfTwoIssuesOnce(t *testing.T) {
	db := openDB(t)
	seed(t, db, "o/r", 1, 1, telemetry.RecoveryNone)
	_, _, err := telemetry.RecordRecovery(context.Background(), db, telemetry.RecoveryRecord{
		Origin: telemetry.Origin{Source: "recovery", SourceID: "other", RecordedAt: now},
		Repo:   "o/r", Issue: 2, Recovery: telemetry.Recovery{PR: 1, MergedAt: base, Status: telemetry.RecoveryNone},
	})
	if err != nil {
		t.Fatalf("RecordRecovery: %v", err)
	}
	if got := order(draw(t, db, "o/r", 15, 7).PRs); !slices.Equal(got, []int{1}) {
		t.Errorf("PRs = %v, want [1]", got)
	}
}

func TestDrawCountsPROfDifferingStatusOnceAsRecovered(t *testing.T) {
	db := openDB(t)
	seed(t, db, "o/r", 1, 1, telemetry.RecoveryNone)
	// Issues 3 and 2 of the same PR are recovered; the lowest of them represents it.
	for _, issue := range []int{3, 2} {
		_, _, err := telemetry.RecordRecovery(context.Background(), db, telemetry.RecoveryRecord{
			Origin: telemetry.Origin{Source: "recovery", SourceID: fmt.Sprintf("o/r#1/%d", issue), RecordedAt: now},
			Repo:   "o/r", Issue: issue, Recovery: telemetry.Recovery{
				PR: 1, MergedAt: base.Add(time.Hour), Status: telemetry.RecoveryRecovered,
				Items: []telemetry.RecoveryItem{{Kind: "fix", Ref: "abc", At: base.Add(2 * time.Hour)}},
			},
		})
		if err != nil {
			t.Fatalf("RecordRecovery: %v", err)
		}
	}
	s := draw(t, db, "o/r", 15, 7)
	if s.PopulationRecovered != 1 || s.PopulationNone != 0 {
		t.Errorf("population = %d recovered, %d none; want 1, 0", s.PopulationRecovered, s.PopulationNone)
	}
	want := []PR{{PR: 1, Issue: 2, MergedAt: base.Add(time.Hour), Recovered: true}}
	if !slices.Equal(s.PRs, want) {
		t.Errorf("PRs = %+v, want %+v", s.PRs, want)
	}
}
