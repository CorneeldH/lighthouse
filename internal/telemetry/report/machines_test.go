package report

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hubsync"
)

const (
	linkBranch     = "branch"
	colRepo        = "repo"
	harnessClaude  = "claude"
	viewTimeline   = "timeline"
	viewList       = "list"
	viewCoverage   = "coverage"
	viewComponents = "components"
	machineLaptop  = "laptop"
	machineDesk    = "desk"
	repoOR         = "o/r"
	tabSessions    = "sessions"
	tabReviewRuns  = "review_runs"
	tabFindings    = "findings"
	srcTranscript  = "transcript"
	compPlan       = "plan_review"
	colRecorded    = "recorded_at"
	colComponent   = "component"
	colRecordPath  = "record_path"
	colRecordSum   = "record_sum"
	refTraj        = "trajectory"
	refSession     = "session"
	sessionS1      = "s1"
	ledgerFinding  = "ledger"
)

func trajRef(issue int) hubsync.Ref {
	return hubsync.Ref{Table: "trajectories", Repo: repoOR, Issue: issue}
}

func sessionRef(id string) hubsync.Ref {
	return hubsync.Ref{Table: tabSessions, Source: srcTranscript, SourceID: id}
}

// foreignItems is one closed session with priced usage, a plan review and a ledger finding
// (no record path) of trajectory (o/r, issue) as machine m sends them.
func foreignItems(issue int, reviewPath string) []hubsync.Item {
	stamp := stampOf(t0)
	return []hubsync.Item{
		{Seq: 1, Table: "trajectories", Fields: map[string]any{colRepo: repoOR, "issue": issue, "plan_tasks": 2, "plan_path": nil, "route": nil, "area": nil}},
		{Seq: 2, Table: tabSessions, Source: srcTranscript, SourceID: sessionS1,
			Fields: map[string]any{colRecorded: stamp, colRepo: repoOR, "harness": harnessClaude, "session_key": "k", linkBranch: "b", "link_basis": linkBranch,
				"started_at": stamp, "ended_at": stampOf(at(10))},
			Refs: map[string]hubsync.Ref{refTraj: trajRef(issue)}},
		{Seq: 3, Table: "usage", Source: "fx", SourceID: "u1",
			Fields: map[string]any{colRecorded: stamp, "model": "opus", "input_tokens": 5, "output_tokens": 0, "cache_read_tokens": 0, "cache_write_tokens": 0, "cost": 3.0, "cost_kind": "estimate", "chain_part": ""},
			Refs:   map[string]hubsync.Ref{refSession: sessionRef(sessionS1)}},
		{Seq: 4, Table: tabReviewRuns, Source: "review-index", SourceID: "rr1",
			Fields: map[string]any{colRecorded: stamp, colComponent: compPlan, colRecordPath: reviewPath, colRecordSum: "s",
				"ran_at": stampOf(at(5)), "outcome": "converged", "finding_count": 1},
			Refs: map[string]hubsync.Ref{refTraj: trajRef(issue)}},
		{Seq: 5, Table: tabFindings, Source: "review-index", SourceID: ledgerFinding,
			Fields: map[string]any{colRecorded: stamp, colComponent: compPlan, "finding_key": ledgerFinding, "severity": "low",
				colRecordPath: "", colRecordSum: "s"},
			Refs: map[string]hubsync.Ref{refTraj: trajRef(issue)}},
	}
}

func ingestFrom(t *testing.T, db *sql.DB, machine string, items []hubsync.Item) {
	t.Helper()
	data, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	var wire []hubsync.Item
	if err := json.Unmarshal(data, &wire); err != nil {
		t.Fatal(err)
	}
	req := hubsync.Request{Protocol: hubsync.ProtocolVersion, Machine: machine, Items: wire}
	if resp, err := hubsync.Ingest(context.Background(), db, machine, req, t0); err != nil {
		t.Fatalf("Ingest: %v (rejected %+v)", err, resp.Rejected)
	}
}

func TestViewsCarryMachinesBlock(t *testing.T) {
	db, f := newFixture(t)
	f.exec(`INSERT INTO hub_machines (machine, last_sent) VALUES (?, ?)`, machineLaptop, stampOf(t0))
	src := NewReader(db, func() time.Time { return at(100000) })
	ctx := context.Background()
	tid := f.addTrajectory(repoOR, 1)
	views := map[string]func() ([]MachineSeen, error){
		viewComponents: func() ([]MachineSeen, error) { r, err := ComponentsView(ctx, src, Filter{}); return r.Machines, err },
		viewTimeline:   func() ([]MachineSeen, error) { r, err := TimelineView(ctx, src, ""); return r.Machines, err },
		viewCoverage:   func() ([]MachineSeen, error) { r, err := CoverageView(ctx, src, ""); return r.Machines, err },
		viewList:       func() ([]MachineSeen, error) { r, err := TrajectoriesView(ctx, src, Filter{}); return r.Machines, err },
		"detail":       func() ([]MachineSeen, error) { r, err := TrajectoryView(ctx, src, tid); return r.Machines, err },
	}
	for name, view := range views {
		got, err := view()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(got) != 1 || got[0].Machine != machineLaptop || got[0].LastSent == nil {
			t.Errorf("%s: machines = %+v, want laptop with a last_sent", name, got)
		}
	}
}

func TestMachinesEmptyWithoutHubRows(t *testing.T) {
	db, f := newFixture(t)
	tid := f.addTrajectory(repoOR, 1)
	src := NewReader(db, func() time.Time { return at(100000) })
	ctx := context.Background()
	comp, _ := ComponentsView(ctx, src, Filter{})
	tl, _ := TimelineView(ctx, src, "")
	cov, _ := CoverageView(ctx, src, "")
	list, _ := TrajectoriesView(ctx, src, Filter{})
	det, _ := TrajectoryView(ctx, src, tid)
	for name, v := range map[string]any{viewComponents: comp, viewTimeline: tl, viewCoverage: cov, viewList: list, "detail": det} {
		b, _ := json.Marshal(v)
		if !strings.Contains(string(b), `"machines":[]`) {
			t.Errorf("%s: JSON lacks \"machines\":[]: %s", name, b)
		}
	}
}

func TestReadersCountOtherMachineRows(t *testing.T) {
	db, f := newFixture(t)
	own := f.addTrajectory(repoOR, 1, withPlan(2))
	s := f.addSession(own, harnessClaude, "standard", at(0), at(10))
	f.addUsage(ofSession(s), "opus", 1, fp(2), "estimate")
	f.addReview(own, compPlan, at(5), 1)
	items := foreignItems(7, "rec/record.json")
	open := hubsync.Item{Seq: 6, Table: tabSessions, Source: srcTranscript, SourceID: "s-open",
		Fields: map[string]any{colRecorded: stampOf(t0), colRepo: repoOR, "harness": harnessClaude, "session_key": "k2", linkBranch: "b",
			"link_basis": linkBranch, "started_at": stampOf(t0), "ended_at": nil},
		Refs: map[string]hubsync.Ref{refTraj: trajRef(7)}}
	ingestFrom(t, db, machineLaptop, append(items, open))
	src := NewReader(db, func() time.Time { return at(100000) })

	t.Run(viewList, func(t *testing.T) { checkListCountsLaptop(t, src) })
	t.Run(viewTimeline, func(t *testing.T) { checkTimelineCost(t, src) })
	t.Run(viewComponents, func(t *testing.T) { checkPlanReviews(t, src) })
	t.Run(viewCoverage, func(t *testing.T) {
		cov, err := CoverageView(context.Background(), src, "")
		if err != nil {
			t.Fatal(err)
		}
		wantCount(t, cov, "questions_unlinked_or_open", 1) // the open session of laptop
	})
}

func checkListCountsLaptop(t *testing.T, src Source) {
	t.Helper()
	list, err := TrajectoriesView(context.Background(), src, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range list.Trajectories {
		if r.Issue == 7 && r.Cost != nil && *r.Cost == 3 && len(r.Components) > 0 {
			return
		}
	}
	t.Fatalf("list = %+v, want issue 7 with cost 3 and a plan_review", list.Trajectories)
}

func checkTimelineCost(t *testing.T, src Source) {
	t.Helper()
	tl, err := TimelineView(context.Background(), src, repoOR)
	if err != nil {
		t.Fatal(err)
	}
	var total float64
	for _, w := range tl.Weeks {
		if w.Cost != nil {
			total += *w.Cost
		}
	}
	if total != 5 {
		t.Errorf("timeline cost = %v, want 5 (own 2 + laptop 3)", total)
	}
}

func checkPlanReviews(t *testing.T, src Source) {
	t.Helper()
	comp, err := ComponentsView(context.Background(), src, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	reviews := 0
	for _, b := range comp.Blocks {
		if b.Name != compPlan {
			continue
		}
		for _, g := range b.Groups {
			reviews += g.Reviews
		}
	}
	if reviews != 2 {
		t.Errorf("plan_review reviews = %d, want 2 (own + laptop)", reviews)
	}
}

// A ledger finding of one machine must not nest under a review run of another machine that
// has the same (trajectory, component) and an empty record path.
func TestForeignEmptyRecordPathsDoNotJoin(t *testing.T) {
	db, _ := newFixture(t)
	ingestFrom(t, db, machineLaptop, foreignItems(7, ""))
	items := foreignItems(7, "")
	ingestFrom(t, db, machineDesk, []hubsync.Item{items[0], items[3]})

	var id int64
	if err := db.QueryRow(`SELECT id FROM trajectories WHERE issue = 7`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	d, err := TrajectoryView(context.Background(), NewReader(db, func() time.Time { return at(100000) }), id)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range d.Reviews {
		if len(r.Findings) != 0 {
			t.Errorf("review %d holds findings %+v; a finding of another machine joined it", r.ID, r.Findings)
		}
	}
	if len(d.Findings) != 1 {
		t.Errorf("ledger findings = %+v, want the one of laptop", d.Findings)
	}
}

// Two machines can hold the same relative record path: a finding nests under the review run
// of its own machine only.
func TestFindingJoinsReviewOfItsOwnMachine(t *testing.T) {
	db, _ := newFixture(t)
	const path = "rec/record.json"
	desk := foreignItems(7, path)
	desk[4].Fields[colRecordPath] = path
	ingestFrom(t, db, machineDesk, []hubsync.Item{desk[0], desk[3]})
	laptop := foreignItems(7, path)
	laptop[4].Fields[colRecordPath] = path
	ingestFrom(t, db, machineLaptop, laptop)

	var id int64
	if err := db.QueryRow(`SELECT id FROM trajectories WHERE issue = 7`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	d, err := TrajectoryView(context.Background(), NewReader(db, func() time.Time { return at(100000) }), id)
	if err != nil {
		t.Fatal(err)
	}
	var nested []int64
	for _, r := range d.Reviews {
		if len(r.Findings) > 0 {
			nested = append(nested, r.ID)
		}
	}
	var laptopRun int64
	if err := db.QueryRow(`SELECT row_id FROM hub_origin WHERE tbl = 'review_runs' AND machine = ?`, machineLaptop).Scan(&laptopRun); err != nil {
		t.Fatal(err)
	}
	if len(nested) != 1 || nested[0] != laptopRun {
		t.Errorf("finding nested under reviews %v, want only the laptop review %d", nested, laptopRun)
	}
}

// Local rows keep joining on an empty record path: a database without hub rows reads as before.
func TestLocalEmptyRecordPathStillJoins(t *testing.T) {
	db, f := newFixture(t)
	tid := f.addTrajectory(repoOR, 1)
	run := f.exec(`INSERT INTO review_runs (source, source_id, recorded_at, trajectory_id, component,
		record_path, record_sum, ran_at, outcome, finding_count)
		VALUES ('review-index', 'rr-empty', ?, ?, ?, '', 'sum', ?, 'converged', 1)`, stampOf(t0), tid, compPlan, stampOf(at(5)))
	f.addFinding(tid, compPlan, "k", "low", "", "")
	d, err := TrajectoryView(context.Background(), NewReader(db, func() time.Time { return at(100000) }), tid)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Reviews) != 1 || d.Reviews[0].ID != run || len(d.Reviews[0].Findings) != 1 || len(d.Findings) != 0 {
		t.Errorf("detail = %+v, want the local finding nested under the local review with an empty path", d)
	}
}
