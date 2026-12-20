package designmetrics

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

const (
	repoA   = "o/r"
	repoB   = "p/q"
	treeSHA = "abc123"
	month11 = "2026-11"
	month10 = "2026-10"
	month09 = "2026-09"
)

var storeNow = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	s, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s.DB
}

// addScheduledRun inserts the ended runs row of a scheduled design-metrics run of repo and returns
// its id. Ended, so that a second run of the same schedule passes the one-open-run index.
func addScheduledRun(t *testing.T, db *sql.DB, repo string) string {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM runs`).Scan(&n); err != nil {
		t.Fatalf("count runs: %v", err)
	}
	key := "dm-" + strconv.Itoa(n)
	stamp := storeNow.Format(time.RFC3339)
	res, err := db.Exec(`INSERT INTO runs (repo, schedule, session_id, mode, trigger, trigger_key, attempt,
		started_at, ended_at, outcome) VALUES (?, 'design-metrics', ?, 'start', 'scheduled', ?, 1, ?, ?, 'done')`,
		repo, key, key, stamp, stamp)
	if err != nil {
		t.Fatalf("insert run: %v", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("last insert id: %v", err)
	}
	return strconv.FormatInt(id, 10)
}

func fp(v float64) *float64 { return &v }

// hotspotsMeasured is a measured hotspots result with top10 and pairs.
func hotspotsMeasured(top10, pairs float64) Result {
	return Result{Axis: "hotspots", Status: StatusMeasured, Head: fp(top10), Scores: []Score{
		{Name: "design.hotspots.top10", Value: fp(top10)},
		{Name: "design.hotspots.pairs", Value: fp(pairs)},
	}}
}

// changeAmpMeasured is a measured change amplification result: 2026-11 with PRs, 2026-10 without.
func changeAmpMeasured() Result {
	return Result{Axis: "change_amp", Status: StatusMeasured, Head: fp(6), Scores: []Score{
		{Name: "design.change_amp.n", Period: month10, Value: fp(0)},
		{Name: "design.change_amp.n", Period: month11, Value: fp(4)},
		{Name: "design.change_amp.mean", Period: month11, Value: fp(3.5)},
		{Name: "design.change_amp.median", Period: month11, Value: fp(3)},
		{Name: "design.change_amp.p90", Period: month11, Value: fp(6)},
		{Name: "design.change_amp.share_over_5", Period: month11, Value: fp(0.25)},
	}}
}

func sampleRound(fresh bool) RoundResult {
	return RoundResult{Tree: Tree{Ref: "origin/main", SHA: treeSHA, Fresh: fresh},
		Results: []Result{changeAmpMeasured(), hotspotsMeasured(1200, 3)}}
}

type row struct {
	sourceID, name, dimension, kind, subject string
	value                                    *float64
	label                                    string
}

func readRows(t *testing.T, db *sql.DB, kind string) []row {
	t.Helper()
	rows, err := db.Query(`SELECT source_id, name, dimension, subject_kind, subject_id, value, label, source, annotator_kind
		FROM scores WHERE subject_kind = ? ORDER BY source_id`, kind)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var out []row
	for rows.Next() {
		var r row
		var v sql.NullFloat64
		var l sql.NullString
		var source, annotator string
		if err := rows.Scan(&r.sourceID, &r.name, &r.dimension, &r.kind, &r.subject, &v, &l, &source, &annotator); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if source != "design-metrics" || annotator != "CODE" {
			t.Errorf("source %q annotator %q, want design-metrics CODE", source, annotator)
		}
		if v.Valid {
			r.value = &v.Float64
		}
		r.label = l.String
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	return out
}

func countScores(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM scores`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func TestWriteRoundScheduledWritesRunAndMonthRecords(t *testing.T) {
	db := openTestDB(t)
	id := addScheduledRun(t, db, repoA)
	if err := WriteRound(context.Background(), db, repoA, ScheduledSubject(id), storeNow, sampleRound(true), true); err != nil {
		t.Fatalf("WriteRound: %v", err)
	}
	p := "o/r:" + id + ":"
	want := []row{
		{p + "design.axis.status:change_amp", "design.axis.status", "change_amp", "run", id, nil, "gemeten"},
		{p + "design.axis.status:hotspots", "design.axis.status", "hotspots", "run", id, nil, "gemeten"},
		{p + "design.hotspots.pairs:", "design.hotspots.pairs", "", "run", id, fp(3), ""},
		{p + "design.hotspots.top10:", "design.hotspots.top10", "", "run", id, fp(1200), ""},
		{p + "design.round.tree:abc123", "design.round.tree", treeSHA, "run", id, nil, "vers"},
	}
	if got := readRows(t, db, "run"); !reflect.DeepEqual(got, want) {
		t.Errorf("run rows\n got %+v\nwant %+v", got, want)
	}
	wantMonths := []row{
		{"o/r:design.change_amp.mean:2026-11", "design.change_amp.mean", "", "period", month11, fp(3.5), ""},
		{"o/r:design.change_amp.median:2026-11", "design.change_amp.median", "", "period", month11, fp(3), ""},
		{"o/r:design.change_amp.n:2026-10", "design.change_amp.n", "", "period", month10, fp(0), ""},
		{"o/r:design.change_amp.n:2026-11", "design.change_amp.n", "", "period", month11, fp(4), ""},
		{"o/r:design.change_amp.p90:2026-11", "design.change_amp.p90", "", "period", month11, fp(6), ""},
		{"o/r:design.change_amp.share_over_5:2026-11", "design.change_amp.share_over_5", "", "period", month11, fp(0.25), ""},
	}
	if got := readRows(t, db, "period"); !reflect.DeepEqual(got, wantMonths) {
		t.Errorf("period rows\n got %+v\nwant %+v", got, wantMonths)
	}
}

func TestWriteRoundStaleTreeAndNotMeasuredAxis(t *testing.T) {
	db := openTestDB(t)
	id := addScheduledRun(t, db, repoA)
	rr := RoundResult{Tree: Tree{SHA: treeSHA, Fresh: false}, Results: []Result{
		{Axis: "hotspots", Status: StatusNotMeasured, Reason: "git log: exit code 128"}}}
	if err := WriteRound(context.Background(), db, repoA, ScheduledSubject(id), storeNow, rr, false); err != nil {
		t.Fatalf("WriteRound: %v", err)
	}
	p := "o/r:" + id + ":"
	want := []row{
		{p + "design.axis.status:hotspots", "design.axis.status", "hotspots", "run", id, nil, "niet gemeten"},
		{p + "design.round.tree:abc123", "design.round.tree", treeSHA, "run", id, nil, "verouderd"},
	}
	if got := readRows(t, db, "run"); !reflect.DeepEqual(got, want) {
		t.Errorf("run rows\n got %+v\nwant %+v", got, want)
	}
}

func TestWriteRoundTwiceIsIdempotent(t *testing.T) {
	db := openTestDB(t)
	sub := ScheduledSubject(addScheduledRun(t, db, repoA))
	ctx := context.Background()
	if err := WriteRound(ctx, db, repoA, sub, storeNow, sampleRound(true), true); err != nil {
		t.Fatalf("WriteRound: %v", err)
	}
	if n := countScores(t, db); n != 11 {
		t.Fatalf("after one write %d records, want 11", n)
	}
	if err := WriteRound(ctx, db, repoA, sub, storeNow.Add(time.Hour), sampleRound(true), true); err != nil {
		t.Fatalf("second WriteRound: %v", err)
	}
	if n := countScores(t, db); n != 11 {
		t.Errorf("after the second write %d records, want 11", n)
	}
}

func TestWriteRoundWithoutMonthsWritesNoPeriodRecords(t *testing.T) {
	db := openTestDB(t)
	sub := ScheduledSubject(addScheduledRun(t, db, repoA))
	if err := WriteRound(context.Background(), db, repoA, sub, storeNow, sampleRound(true), false); err != nil {
		t.Fatalf("WriteRound: %v", err)
	}
	if got := readRows(t, db, "period"); len(got) != 0 {
		t.Errorf("period rows %+v, want none", got)
	}
	if got := readRows(t, db, "run"); len(got) != 5 {
		t.Errorf("%d run rows, want 5", len(got))
	}
}

func TestScheduledAndManualSubject(t *testing.T) {
	if got, want := ScheduledSubject("42"), (Subject{Kind: telemetry.SubjectRun, ID: "42"}); got != want {
		t.Errorf("ScheduledSubject = %+v, want %+v", got, want)
	}
	at := time.Date(2026, 12, 3, 11, 4, 5, 0, time.FixedZone("CET", 3600))
	if got, want := ManualSubject(repoA, at), (Subject{Kind: telemetry.SubjectCLIRun, ID: "cli-o/r-2026-12-03T10:04:05Z"}); got != want {
		t.Errorf("ManualSubject = %+v, want %+v", got, want)
	}
}

func TestWriteRoundManualUnderCLIRun(t *testing.T) {
	db := openTestDB(t)
	sub := ManualSubject(repoA, storeNow)
	rr := RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{hotspotsMeasured(900, 2)}}
	if err := WriteRound(context.Background(), db, repoA, sub, storeNow, rr, false); err != nil {
		t.Fatalf("WriteRound: %v", err)
	}
	id := "cli-o/r-2026-12-03T10:00:00Z"
	p := "o/r:" + id + ":"
	want := []row{
		{p + "design.axis.status:hotspots", "design.axis.status", "hotspots", "cli_run", id, nil, "gemeten"},
		{p + "design.hotspots.pairs:", "design.hotspots.pairs", "", "cli_run", id, fp(2), ""},
		{p + "design.hotspots.top10:", "design.hotspots.top10", "", "cli_run", id, fp(900), ""},
		{p + "design.round.tree:abc123", "design.round.tree", treeSHA, "cli_run", id, nil, "vers"},
	}
	if got := readRows(t, db, "cli_run"); !reflect.DeepEqual(got, want) {
		t.Errorf("cli_run rows\n got %+v\nwant %+v", got, want)
	}
}

func TestManualRoundsOfTwoReposInOneSecondDoNotCollide(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	rr := RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{hotspotsMeasured(900, 2)}}
	for _, repo := range []string{repoA, repoB} {
		if err := WriteRound(ctx, db, repo, ManualSubject(repo, storeNow), storeNow, rr, false); err != nil {
			t.Fatalf("WriteRound %s: %v", repo, err)
		}
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM scores WHERE repo = ?`, repoB).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Errorf("%s has %d records, want 4", repoB, n)
	}
}

func TestWriteRoundRefusesAWrongRunSubject(t *testing.T) {
	db := openTestDB(t)
	id := addScheduledRun(t, db, repoB)
	err := WriteRound(context.Background(), db, repoA, ScheduledSubject(id), storeNow, sampleRound(true), true)
	if err == nil {
		t.Fatal("WriteRound on a run of another repo gave no error")
	}
	if n := countScores(t, db); n != 0 {
		t.Errorf("%d records after a refused batch, want 0", n)
	}
}

func TestWriteDecisionAndCovered(t *testing.T) {
	db := openTestDB(t)
	id := addScheduledRun(t, db, repoA)
	sub := ScheduledSubject(id)
	ctx := context.Background()
	if err := WriteDecision(ctx, db, repoA, sub, storeNow, DecisionNothing); err != nil {
		t.Fatalf("WriteDecision: %v", err)
	}
	if err := WriteCovered(ctx, db, repoA, sub, storeNow, month11); err != nil {
		t.Fatalf("WriteCovered: %v", err)
	}
	p := "o/r:" + id + ":"
	want := []row{
		{p + "design.change_amp.covered:2026-11", "design.change_amp.covered", month11, "run", id, fp(1), ""},
		{p + "design.round.decision:", "design.round.decision", "", "run", id, nil, "niets"},
	}
	if got := readRows(t, db, "run"); !reflect.DeepEqual(got, want) {
		t.Errorf("run rows\n got %+v\nwant %+v", got, want)
	}
	if err := WriteDecision(ctx, db, repoA, sub, storeNow, "misschien"); err == nil {
		t.Error("WriteDecision with an unregistered label gave no error")
	}
}

// historyFixture writes, for repoA: round 1 (fresh, hotspots 1000/4, months, decision niets, covered
// 2026-11), round 2 (stale, hotspots not measured, no decision) and a later manual round.
func historyFixture(t *testing.T) (*sql.DB, string, string) {
	t.Helper()
	db := openTestDB(t)
	ctx := context.Background()
	first, second := addScheduledRun(t, db, repoA), addScheduledRun(t, db, repoA)
	r1 := RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{changeAmpMeasured(), hotspotsMeasured(1000, 4)}}
	mustNil(t, WriteRound(ctx, db, repoA, ScheduledSubject(first), storeNow, r1, true))
	mustNil(t, WriteDecision(ctx, db, repoA, ScheduledSubject(first), storeNow, DecisionNothing))
	mustNil(t, WriteCovered(ctx, db, repoA, ScheduledSubject(first), storeNow, month11))
	r2 := RoundResult{Tree: Tree{SHA: "def456", Fresh: false}, Results: []Result{
		{Axis: "hotspots", Status: StatusNotMeasured, Reason: "boom"}}}
	mustNil(t, WriteRound(ctx, db, repoA, ScheduledSubject(second), storeNow.Add(time.Hour), r2, false))
	manual := RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{hotspotsMeasured(1100, 5)}}
	mustNil(t, WriteRound(ctx, db, repoA, ManualSubject(repoA, storeNow.Add(2*time.Hour)), storeNow.Add(2*time.Hour), manual, false))
	return db, first, second
}

func mustNil(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestReadHistoryRounds(t *testing.T) {
	db, first, second := historyFixture(t)
	h, err := ReadHistory(context.Background(), db, repoA, 10)
	if err != nil {
		t.Fatalf("ReadHistory: %v", err)
	}
	want := []Round{
		{Subject: second, At: storeNow.Add(time.Hour), Fresh: false, Decision: "", Heads: map[string]float64{}, Pairs: -1,
			Statuses: map[string]Status{hotspotsAxis: StatusNotMeasured}},
		{Subject: first, At: storeNow, Fresh: true, Decision: "niets", Heads: map[string]float64{hotspotsAxis: 1000}, Pairs: 4,
			Statuses: map[string]Status{changeAmpAxis: StatusMeasured, hotspotsAxis: StatusMeasured}},
	}
	if !reflect.DeepEqual(h.Rounds, want) {
		t.Errorf("Rounds\n got %+v\nwant %+v", h.Rounds, want)
	}
	wantManual := &Round{Subject: "cli-o/r-2026-12-03T12:00:00Z", At: storeNow.Add(2 * time.Hour), Fresh: true,
		Heads: map[string]float64{hotspotsAxis: 1100}, Pairs: 5, Statuses: map[string]Status{hotspotsAxis: StatusMeasured}}
	if !reflect.DeepEqual(h.Manual, wantManual) {
		t.Errorf("Manual\n got %+v\nwant %+v", h.Manual, wantManual)
	}
	if want := map[string]bool{month11: true}; !reflect.DeepEqual(h.Covered, want) {
		t.Errorf("Covered = %v, want %v", h.Covered, want)
	}
}

func TestReadHistoryMonths(t *testing.T) {
	db, _, _ := historyFixture(t)
	h, err := ReadHistory(context.Background(), db, repoA, 10)
	if err != nil {
		t.Fatalf("ReadHistory: %v", err)
	}
	want := []Month{
		{Month: month11, N: 4, Mean: 3.5, Median: 3, P90: 6, ShareOver5: 0.25},
		{Month: month10, N: 0},
	}
	if !reflect.DeepEqual(h.Months, want) {
		t.Errorf("Months\n got %+v\nwant %+v", h.Months, want)
	}
}

func TestReadHistoryLimitKeepsNewestRounds(t *testing.T) {
	db, _, second := historyFixture(t)
	h, err := ReadHistory(context.Background(), db, repoA, 1)
	if err != nil {
		t.Fatalf("ReadHistory: %v", err)
	}
	if len(h.Rounds) != 1 || h.Rounds[0].Subject != second {
		t.Errorf("Rounds = %+v, want only round %s", h.Rounds, second)
	}
}

func TestReadHistoryEmpty(t *testing.T) {
	db := openTestDB(t)
	h, err := ReadHistory(context.Background(), db, repoA, 10)
	if err != nil {
		t.Fatalf("ReadHistory: %v", err)
	}
	if len(h.Rounds) != 0 || h.Manual != nil || len(h.Months) != 0 || len(h.Covered) != 0 {
		t.Errorf("History of an empty db = %+v, want empty", h)
	}
	if _, err := ReadHistory(context.Background(), db, repoA, 0); err == nil {
		t.Error("ReadHistory with limit 0 gave no error")
	}
}

type fakeAxis struct {
	name string
	res  Result
	err  error
}

func (f fakeAxis) Name() string { return f.name }

func (f fakeAxis) Measure(context.Context, Options) (Result, error) { return f.res, f.err }

func TestRunRoundAxisErrorIsNotMeasured(t *testing.T) {
	tree := Tree{SHA: treeSHA, Fresh: true}
	good := hotspotsMeasured(10, 1)
	rr := RunRound(context.Background(), Options{Tree: tree}, []Axis{
		fakeAxis{name: "change_amp", err: errors.New("git log: exit code 128")},
		fakeAxis{name: "hotspots", res: good},
	})
	want := RoundResult{Tree: tree, Results: []Result{
		{Axis: "change_amp", Status: StatusNotMeasured, Reason: "git log: exit code 128"},
		good,
	}}
	if !reflect.DeepEqual(rr, want) {
		t.Errorf("RunRound\n got %+v\nwant %+v", rr, want)
	}
}

func TestDefaultAxes(t *testing.T) {
	var names []string
	for _, a := range DefaultAxes() {
		names = append(names, a.Name())
	}
	if want := []string{"duplication", "imports", "change_amp", "hotspots"}; !reflect.DeepEqual(names, want) {
		t.Errorf("DefaultAxes = %v, want %v", names, want)
	}
}

func duplicationMeasured(ratio, lines, clones float64) Result {
	return Result{Axis: duplicationAxis, Status: StatusMeasured, Head: fp(ratio), Scores: []Score{
		{Name: "design.duplication.ratio", Value: fp(ratio)},
		{Name: "design.duplication.lines", Value: fp(lines)},
		{Name: "design.duplication.clones", Value: fp(clones)},
	}}
}

func TestWriteReadRoundDuplication(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	id := addScheduledRun(t, db, repoA)
	rr := RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{duplicationMeasured(0.041, 1912, 147)}}
	mustNil(t, WriteRound(ctx, db, repoA, ScheduledSubject(id), storeNow, rr, false))
	manual := RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{duplicationMeasured(0.05, 10, 2)}}
	mustNil(t, WriteRound(ctx, db, repoA, ManualSubject(repoA, storeNow), storeNow, manual, false))
	h, err := ReadHistory(ctx, db, repoA, 10)
	mustNil(t, err)
	if len(h.Rounds) != 1 || h.Rounds[0].Heads[duplicationAxis] != 0.041 {
		t.Fatalf("Rounds = %+v, want head duplication 0.041", h.Rounds)
	}
	if want := (&DupCounts{Lines: 1912, Clones: 147}); !reflect.DeepEqual(h.Rounds[0].Dup, want) {
		t.Errorf("Dup = %+v, want %+v", h.Rounds[0].Dup, want)
	}
	if h.Manual == nil || h.Manual.Heads[duplicationAxis] != 0.05 || h.Manual.Dup == nil || h.Manual.Dup.Clones != 2 {
		t.Errorf("Manual = %+v, want duplication 0.05 with 2 clones", h.Manual)
	}
}

const (
	contractCLI   = "cli boven de kern"
	contractStore = "store kent de forge niet"
)

// importsMeasured is a measured imports result with one violations score per contract.
func importsMeasured(counts ...ContractCount) Result {
	total := 0.0
	res := Result{Axis: importsAxis, Status: StatusMeasured}
	for _, c := range counts {
		total += c.Violations
		res.Scores = append(res.Scores, Score{Name: nameImportViolations, Dimension: c.Name, Value: fp(c.Violations)})
	}
	res.Head = fp(total)
	return res
}

// Classification: storage round trip. Fails if readRounds does not sum the violations of a subject
// over its contracts, or drops the contracts with their names and order.
func TestWriteReadRoundImports(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	id := addScheduledRun(t, db, repoA)
	counts := []ContractCount{{Name: contractCLI, Violations: 3}, {Name: contractStore, Violations: 0}}
	rr := RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{importsMeasured(counts...)}}
	mustNil(t, WriteRound(ctx, db, repoA, ScheduledSubject(id), storeNow, rr, false))
	h, err := ReadHistory(ctx, db, repoA, 10)
	mustNil(t, err)
	if len(h.Rounds) != 1 {
		t.Fatalf("Rounds = %+v, want 1", h.Rounds)
	}
	if got, ok := h.Rounds[0].Heads[importsAxis]; !ok || got != 3 {
		t.Errorf("Heads[imports] = %v (%v), want 3", got, ok)
	}
	if !reflect.DeepEqual(h.Rounds[0].Contracts, counts) {
		t.Errorf("Contracts = %+v, want %+v", h.Rounds[0].Contracts, counts)
	}
}

// Classification: storage, the no-contracts status. Fails if a round without contracts reads back
// with an imports head of 0, or loses its status.
func TestWriteReadRoundImportsNoContracts(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	id := addScheduledRun(t, db, repoA)
	rr := RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{{Axis: importsAxis, Status: StatusNoContracts}}}
	mustNil(t, WriteRound(ctx, db, repoA, ScheduledSubject(id), storeNow, rr, false))
	h, err := ReadHistory(ctx, db, repoA, 10)
	mustNil(t, err)
	if len(h.Rounds) != 1 {
		t.Fatalf("Rounds = %+v, want 1", h.Rounds)
	}
	if v, ok := h.Rounds[0].Heads[importsAxis]; ok {
		t.Errorf("Heads[imports] = %v, want none", v)
	}
	if got := h.Rounds[0].Statuses[importsAxis]; got != StatusNoContracts {
		t.Errorf("Statuses[imports] = %q, want %q", got, StatusNoContracts)
	}
}

// Classification: storage, read limit. Fails if the limit of ReadHistory counts score records rather
// than rounds, so that many contracts per round cut off the older rounds' violations.
func TestReadRoundsManyContractsNotTruncated(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	const rounds, contracts = 3, 7
	for i := range rounds {
		id := addScheduledRun(t, db, repoA)
		var counts []ContractCount
		for c := range contracts {
			counts = append(counts, ContractCount{Name: "c" + strconv.Itoa(c), Violations: 1})
		}
		rr := RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{importsMeasured(counts...)}}
		mustNil(t, WriteRound(ctx, db, repoA, ScheduledSubject(id), storeNow.Add(time.Duration(i)*time.Hour), rr, false))
	}
	h, err := ReadHistory(ctx, db, repoA, rounds)
	mustNil(t, err)
	if len(h.Rounds) != rounds {
		t.Fatalf("Rounds = %d, want %d", len(h.Rounds), rounds)
	}
	for i, r := range h.Rounds {
		if r.Heads[importsAxis] != contracts || len(r.Contracts) != contracts {
			t.Errorf("round %d: head %v with %d contracts, want %d", i, r.Heads[importsAxis], len(r.Contracts), contracts)
		}
	}
}
