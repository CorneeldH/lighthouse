package hubsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

const (
	machineDesk   = "desk"
	sourceTest    = "test"
	sessA         = "sess-a"
	findingF1     = "f1"
	severityLow   = "low"
	severityHigh  = "high"
	attrRoute     = "route"
	repoCamel     = "CorneeldH/lighthouse"
	repoLower     = "corneeldh/lighthouse"
	assignmentStd = "standard"
	stampT0       = "2026-05-01T10:00:00Z"
	laptopF1      = "laptop:f1"
	colRecorded   = "recorded_at"
	tabOrigin     = "hub_origin"
	routeA        = "a"
	routeB        = "b"
)

var tNext = t0.Add(2 * time.Hour)

// wire exports db after seq as the sender puts it on the line: wire source ids, then through JSON.
func wire(t *testing.T, db *sql.DB, after int64) []Item {
	t.Helper()
	items := export(t, db, after, PathRoots{})
	scrubSourceIDs(items)
	return roundTrip(t, items)
}

func roundTrip(t *testing.T, items []Item) []Item {
	t.Helper()
	data, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	var out []Item
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func ingestReq(t *testing.T, db *sql.DB, machine string, items []Item, log []LogLine, now time.Time) {
	t.Helper()
	req := Request{Protocol: ProtocolVersion, Machine: machine, Items: items, Log: log}
	if resp, err := Ingest(context.Background(), db, machine, req, now); err != nil {
		t.Fatalf("Ingest: %v (rejected %+v)", err, resp.Rejected)
	}
}

func ingest(t *testing.T, db *sql.DB, machine string, items ...Item) {
	t.Helper()
	ingestReq(t, db, machine, items, nil, t0)
}

func countOf(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func text(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	var s sql.NullString
	if err := db.QueryRow(query, args...).Scan(&s); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return s.String
}

func trajRef(repo string, issue int) map[string]Ref {
	return map[string]Ref{"trajectory": {Table: tableTrajectories, Repo: repo, Issue: issue}}
}

// findingItem is a finding on the line, on trajectory (o/r, 5).
func findingItem(seq int64, id, severity string) Item {
	return Item{
		Seq: seq, Table: tabFindings, Source: sourceTest, SourceID: id,
		Fields: map[string]any{
			colRecorded: stampT0, "component": "plan_review", "finding_key": id, "severity": severity,
			"record_path": "", "record_sum": "sum",
		},
		Refs: trajRef(repoName, 5),
	}
}

func trajItem(seq int64, repo string, fields map[string]any) Item {
	f := map[string]any{"repo": repo, "issue": 5, "plan_tasks": nil, "plan_path": nil, attrRoute: nil, "area": nil}
	for k, v := range fields {
		f[k] = v
	}
	return Item{Seq: seq, Table: tableTrajectories, Fields: f}
}

func severityOf(t *testing.T, db *sql.DB, sourceID string) string {
	t.Helper()
	return text(t, db, `SELECT severity FROM findings WHERE source_id = ?`, sourceID)
}

var syncedCounts = []string{
	tabSessions, "setups", tabUsage, "trajectory_events", tabFindings, "review_runs", tableTrajectories, tabOrigin,
}

func tableCounts(t *testing.T, db *sql.DB) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, tbl := range syncedCounts {
		out[tbl] = countOf(t, db, `SELECT count(*) FROM `+tbl)
	}
	return out
}

func seedWork(t *testing.T) *sql.DB {
	t.Helper()
	work := openDB(t)
	sid := seedSession(t, work, keyA)
	seedUsage(t, work, sid, "u1", modelOpus)
	seedFinding(t, work, findingF1, severityLow, "")
	return work
}

func TestIngestIdempotent(t *testing.T) {
	hub := openDB(t)
	items := wire(t, seedWork(t), 0)
	want := map[string]int{
		tabSessions: 1, "setups": 0, tabUsage: 1, "trajectory_events": 0, tabFindings: 1, "review_runs": 0,
		tableTrajectories: 1, tabOrigin: 3,
	}
	for round := 1; round <= 2; round++ {
		ingest(t, hub, machineLaptop, items...)
		got := tableCounts(t, hub)
		for tbl, n := range want {
			if got[tbl] != n {
				t.Errorf("round %d: %s = %d, want %d", round, tbl, got[tbl], n)
			}
		}
	}
}

func TestIngestNewerWins(t *testing.T) {
	hub, work := openDB(t), openDB(t)
	seedFinding(t, work, findingF1, severityLow, "")
	ingest(t, hub, machineLaptop, wire(t, work, 0)...)
	after := maxSeq(t, work)
	seedFinding(t, work, findingF1, severityHigh, "")
	ingest(t, hub, machineLaptop, wire(t, work, after)...)
	if got := severityOf(t, hub, laptopF1); got != severityHigh {
		t.Errorf("severity = %q, want high", got)
	}
}

func TestIngestOlderSeqIgnored(t *testing.T) {
	hub := openDB(t)
	ingest(t, hub, machineLaptop, findingItem(5, findingF1, severityHigh))
	ingest(t, hub, machineLaptop, findingItem(3, findingF1, severityLow))
	ingest(t, hub, machineLaptop, findingItem(5, findingF1, severityLow))
	if got := severityOf(t, hub, laptopF1); got != severityHigh {
		t.Errorf("severity = %q, want high: a lower or equal seq must not overwrite", got)
	}
}

func deleteAndReinsert(t *testing.T, work *sql.DB, reinsert bool) {
	t.Helper()
	err := telemetry.InTransaction(context.Background(), work, func(tx *telemetry.Tx) error {
		if _, _, err := tx.DeleteChain(context.Background(), sourceTest, findingF1, ""); err != nil {
			return err
		}
		if !reinsert {
			return nil
		}
		_, _, err := tx.RecordFinding(context.Background(), telemetry.FindingRecord{
			Origin: origin(findingF1), Repo: repoName, Issue: 5, Component: "plan_review", FindingKey: findingF1,
			Severity: severityHigh, RecordSum: "sum",
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestIngestTombstoneLosesToHigherSeqUpsert(t *testing.T) {
	hub, work := openDB(t), openDB(t)
	seedFinding(t, work, findingF1, severityLow, "")
	ingest(t, hub, machineLaptop, wire(t, work, 0)...)
	after := maxSeq(t, work)
	deleteAndReinsert(t, work, true)
	items := wire(t, work, after)
	// Reverse the order, so the older tombstone arrives after the newer row.
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	ingest(t, hub, machineLaptop, items...)
	if got := severityOf(t, hub, laptopF1); got != severityHigh {
		t.Errorf("severity = %q, want the reinserted row (high)", got)
	}
}

func TestIngestTombstoneDeletes(t *testing.T) {
	hub, work := openDB(t), openDB(t)
	seedFinding(t, work, findingF1, severityLow, "")
	ingest(t, hub, machineLaptop, wire(t, work, 0)...)
	after := maxSeq(t, work)
	deleteAndReinsert(t, work, false)
	ingest(t, hub, machineLaptop, wire(t, work, after)...)
	if n := countOf(t, hub, `SELECT count(*) FROM findings`); n != 0 {
		t.Errorf("findings = %d, want 0", n)
	}
	if n := countOf(t, hub, `SELECT count(*) FROM hub_origin WHERE tbl = 'findings'`); n != 0 {
		t.Errorf("finding origins = %d, want 0", n)
	}
}

func TestIngestPrefixesSourceID(t *testing.T) {
	hub := openDB(t)
	ingest(t, hub, machineLaptop, findingItem(1, findingF1, severityLow))
	if n := countOf(t, hub, `SELECT count(*) FROM findings WHERE source = 'test' AND source_id = 'laptop:f1'`); n != 1 {
		t.Errorf("findings with source_id laptop:f1 = %d, want 1", n)
	}
}

func TestIngestSameSourceIDTwoMachinesNoCollision(t *testing.T) {
	hub := openDB(t)
	ingest(t, hub, machineLaptop, findingItem(1, findingF1, severityLow))
	ingest(t, hub, machineDesk, findingItem(1, findingF1, severityHigh))
	if got := severityOf(t, hub, laptopF1); got != severityLow {
		t.Errorf("laptop severity = %q, want low", got)
	}
	if got := severityOf(t, hub, "desk:f1"); got != severityHigh {
		t.Errorf("desk severity = %q, want high", got)
	}
}

func TestIngestResolvesSessionRefWithPrefix(t *testing.T) {
	hub := openDB(t)
	// The hub's own session has the same (source, source_id) as the machine's, without prefix.
	if _, _, err := telemetry.RecordSession(context.Background(), hub, telemetry.SessionRecord{
		Origin: origin(sessA), Repo: repoName, Harness: "claude-code", SessionKey: "hub-own",
		TranscriptPath: "/t.jsonl", DefaultBranch: "main", Lines: []telemetry.Line{{Branch: "main"}}, StartedAt: t0,
	}); err != nil {
		t.Fatal(err)
	}
	ingest(t, hub, machineLaptop, wire(t, seedWork(t), 0)...)
	got := text(t, hub, `SELECT s.source_id FROM usage u JOIN sessions s ON s.id = u.session_id`)
	if got != "laptop:sess-a" {
		t.Errorf("usage points at session %q, want laptop:sess-a", got)
	}
}

func TestIngestCreatesTrajectoryFromNaturalKey(t *testing.T) {
	hub := openDB(t)
	it := findingItem(1, findingF1, severityLow)
	it.Refs = trajRef(repoName, 7)
	ingest(t, hub, machineLaptop, roundTrip(t, []Item{it})...)
	got := text(t, hub, `SELECT t.repo || '#' || t.issue FROM findings f JOIN trajectories t ON t.id = f.trajectory_id`)
	if got != "o/r#7" {
		t.Errorf("finding trajectory = %q, want o/r#7", got)
	}
}

func TestIngestSessionInsertsEmptyTranscriptPath(t *testing.T) {
	hub := openDB(t)
	ingest(t, hub, machineLaptop, wire(t, seedWork(t), 0)...)
	if n := countOf(t, hub, `SELECT count(*) FROM sessions WHERE source_id = 'laptop:sess-a' AND transcript_path = ''`); n != 1 {
		t.Errorf("sessions with empty transcript_path = %d, want 1", n)
	}
}

func TestIngestRepoSpellingDifferentSameTrajectory(t *testing.T) {
	hub := openDB(t)
	if _, err := hub.Exec(`INSERT INTO trajectories (repo, issue, created_at) VALUES (?, 5, ?)`, repoCamel, stampT0); err != nil {
		t.Fatal(err)
	}
	it := findingItem(1, findingF1, severityLow)
	it.Refs = trajRef(repoLower, 5)
	ingest(t, hub, machineLaptop, trajItem(2, repoLower, map[string]any{attrRoute: "direct"}), it)
	if n := countOf(t, hub, `SELECT count(*) FROM trajectories`); n != 1 {
		t.Errorf("trajectories = %d, want 1", n)
	}
	got := text(t, hub, `SELECT t.repo || '|' || t.route FROM findings f JOIN trajectories t ON t.id = f.trajectory_id`)
	if got != repoCamel+"|direct" {
		t.Errorf("trajectory = %q, want %s|direct", got, repoCamel)
	}
}

func TestIngestParentBeforeChild(t *testing.T) {
	hub, work := openDB(t), openDB(t)
	sid := seedSession(t, work, keyA)
	after := maxSeq(t, work)
	seedUsage(t, work, sid, "u1", modelOpus)
	ingest(t, hub, machineLaptop, wire(t, work, after)...)
	got := text(t, hub, `SELECT s.source_id FROM usage u JOIN sessions s ON s.id = u.session_id`)
	if got != "laptop:sess-a" {
		t.Errorf("usage session = %q, want laptop:sess-a", got)
	}
}

// TestIngestParentFollowsSeqRule: a parent carries its state at its Seq. A stale parent (one
// released from the quarantine later) never overwrites a newer row; a newer one updates it and
// records its origin, so a later item with a Seq in between does not win.
func TestIngestParentFollowsSeqRule(t *testing.T) {
	hub := openDB(t)
	ingest(t, hub, machineLaptop, findingItem(9, findingF1, severityLow))
	stale := findingItem(3, findingF1, severityHigh)
	stale.Parent = true
	ingest(t, hub, machineLaptop, stale)
	if got := severityOf(t, hub, laptopF1); got != severityLow {
		t.Errorf("severity = %q, want low: a stale parent must not overwrite", got)
	}
	newer := findingItem(12, findingF1, severityHigh)
	newer.Parent = true
	ingest(t, hub, machineLaptop, newer)
	if got := severityOf(t, hub, laptopF1); got != severityHigh {
		t.Errorf("severity = %q, want high from the newer parent", got)
	}
	if n := countOf(t, hub, `SELECT seq FROM hub_origin WHERE tbl = 'findings'`); n != 12 {
		t.Errorf("origin seq = %d, want 12 from the newer parent", n)
	}
	ingest(t, hub, machineLaptop, findingItem(10, findingF1, severityLow))
	if got := severityOf(t, hub, laptopF1); got != severityHigh {
		t.Errorf("severity = %q, want high: seq 10 is older than the parent's 12", got)
	}
}

// attrStep is one trajectory route arriving on the hub; machine "" sets the hub's own value.
type attrStep struct {
	machine string
	seq     int64
	route   any
}

func TestIngestTrajAttrRules(t *testing.T) {
	cases := []struct {
		name  string
		steps []attrStep
		want  string
	}{
		{"machine value fills an empty attribute", []attrStep{{machineLaptop, 5, routeA}}, routeA},
		{"empty never overwrites non-empty", []attrStep{{machineLaptop, 5, routeA}, {machineLaptop, 9, ""}, {machineLaptop, 10, nil}}, routeA},
		{"hub's own value wins", []attrStep{{"", 0, "hub"}, {machineLaptop, 9, "x"}}, "hub"},
		{"same machine higher seq replaces", []attrStep{{machineLaptop, 5, routeA}, {machineLaptop, 9, routeB}}, routeB},
		{"same machine lower seq kept", []attrStep{{machineLaptop, 9, routeB}, {machineLaptop, 5, routeA}}, routeB},
		{"other machine last received wins", []attrStep{{machineLaptop, 9, routeA}, {machineDesk, 2, "c"}}, "c"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			hub := openDB(t)
			for _, s := range c.steps {
				applyAttrStep(t, hub, s)
			}
			if got := text(t, hub, `SELECT route FROM trajectories`); got != c.want {
				t.Errorf("route = %q, want %q", got, c.want)
			}
		})
	}
}

func applyAttrStep(t *testing.T, hub *sql.DB, s attrStep) {
	t.Helper()
	if s.machine == "" {
		if _, err := hub.Exec(`INSERT INTO trajectories (repo, issue, created_at, route) VALUES (?, 5, ?, ?)`, repoName, stampT0, s.route); err != nil {
			t.Fatal(err)
		}
		return
	}
	ingest(t, hub, s.machine, roundTrip(t, []Item{trajItem(s.seq, repoName, map[string]any{attrRoute: s.route})})...)
}

func TestIngestTrajPlanTasksNumber(t *testing.T) {
	hub := openDB(t)
	ingest(t, hub, machineLaptop, roundTrip(t, []Item{trajItem(1, repoName, map[string]any{"plan_tasks": 3})})...)
	if n := countOf(t, hub, `SELECT plan_tasks FROM trajectories WHERE typeof(plan_tasks) = 'integer'`); n != 3 {
		t.Errorf("plan_tasks = %d, want integer 3", n)
	}
}

func TestIngestNeverSetsAssignment(t *testing.T) {
	hub := openDB(t)
	items := wire(t, seedWork(t), 0)
	for i := range items {
		items[i].Fields["assignment"] = "variant:plan_review=codex"
		items[i].Fields["experiment_id"] = "exp-1"
	}
	ingest(t, hub, machineLaptop, items...)
	if n := countOf(t, hub, `SELECT count(*) FROM trajectories WHERE assignment = ? AND experiment_id IS NULL`, assignmentStd); n != 1 {
		t.Errorf("standard trajectories = %d, want 1", n)
	}
	if n := countOf(t, hub, `SELECT count(*) FROM sessions WHERE assignment = ?`, assignmentStd); n != 1 {
		t.Errorf("standard sessions = %d, want 1", n)
	}
}

func logLine(offset int64) LogLine {
	return LogLine{FileKey: fileKeyLog, Offset: offset, Repo: repoName, Component: componentWT, At: t0, Line: "x"}
}

func TestIngestLevellogDeduplicates(t *testing.T) {
	hub := openDB(t)
	lines := []LogLine{logLine(0), logLine(10), logLine(0)}
	ingestReq(t, hub, machineLaptop, nil, lines, t0)
	ingestReq(t, hub, machineLaptop, nil, lines, t0)
	ingestReq(t, hub, machineDesk, nil, lines[:1], t0)
	if n := countOf(t, hub, `SELECT count(*) FROM hub_levellog WHERE machine = ?`, machineLaptop); n != 2 {
		t.Errorf("laptop lines = %d, want 2", n)
	}
	if n := countOf(t, hub, `SELECT count(*) FROM hub_levellog WHERE machine = ?`, machineDesk); n != 1 {
		t.Errorf("desk lines = %d, want 1", n)
	}
	got := text(t, hub, `SELECT repo || '|' || component || '|' || at || '|' || line FROM hub_levellog WHERE machine = ? AND byte_offset = 10`, machineLaptop)
	if want := "o/r|worktree-check|2026-05-01T10:00:00Z|x"; got != want {
		t.Errorf("line = %q, want %q", got, want)
	}
}

func TestIngestUpdatesLastSent(t *testing.T) {
	hub := openDB(t)
	ingestReq(t, hub, machineLaptop, nil, nil, t0)
	ingestReq(t, hub, machineLaptop, nil, nil, tNext)
	if got := text(t, hub, `SELECT last_sent FROM hub_machines WHERE machine = ?`, machineLaptop); got != "2026-05-01T12:00:00Z" {
		t.Errorf("last_sent = %q, want 2026-05-01T12:00:00Z", got)
	}
}

func TestIngestRejectRollsBack(t *testing.T) {
	badCost := findingItem(2, "u-bad", "")
	badCost.Table, badCost.Refs = tabUsage, nil
	badCost.Fields = map[string]any{colRecorded: stampT0, "model": modelOpus, "cost": 1.5, "cost_kind": "bogus"}
	unknownSession := badCost
	unknownSession.Fields = map[string]any{colRecorded: stampT0, "model": modelOpus}
	unknownSession.Refs = map[string]Ref{"session": {Table: tabSessions, Source: sourceTest, SourceID: sessA}}
	cases := map[string]Item{"check constraint": badCost, "unknown session": unknownSession}
	for name, bad := range cases {
		t.Run(name, func(t *testing.T) {
			hub := openDB(t)
			req := Request{Protocol: ProtocolVersion, Machine: machineLaptop,
				Items: []Item{findingItem(1, findingF1, severityLow), bad}, Log: []LogLine{logLine(0)}}
			resp, err := Ingest(context.Background(), hub, machineLaptop, req, t0)
			if !errors.Is(err, ErrRejected) {
				t.Fatalf("err = %v, want ErrRejected", err)
			}
			if len(resp.Rejected) != 1 || resp.Rejected[0].Index != 1 || resp.Rejected[0].Reason == "" {
				t.Errorf("rejected = %+v, want index 1 with a reason", resp.Rejected)
			}
			for _, tbl := range []string{tabFindings, tableTrajectories, tabOrigin, "hub_levellog", "hub_machines"} {
				if n := countOf(t, hub, `SELECT count(*) FROM `+tbl); n != 0 {
					t.Errorf("%s = %d after a rejected batch, want 0", tbl, n)
				}
			}
		})
	}
}

// A usage row replaced by one with another source id for the same (session, model) travels as a
// tombstone plus an upsert in one request; the hub applies them in seq order and rejects neither.
func TestIngestUsageTombstoneThenReplacement(t *testing.T) {
	hub, work := openDB(t), openDB(t)
	sid := seedSession(t, work, keyA)
	seedUsage(t, work, sid, "u1", modelOpus)
	ingest(t, hub, machineLaptop, wire(t, work, 0)...)
	after := maxSeq(t, work)
	if _, err := work.Exec(`DELETE FROM usage WHERE source_id = ?`, "u1"); err != nil {
		t.Fatal(err)
	}
	seedUsage(t, work, sid, "u2", modelOpus)
	items := wire(t, work, after)
	ingest(t, hub, machineLaptop, items...)
	if got := text(t, hub, `SELECT group_concat(source_id) FROM usage`); got != "laptop:u2" {
		t.Errorf("usage on the hub = %q, want only the replacement", got)
	}
}
