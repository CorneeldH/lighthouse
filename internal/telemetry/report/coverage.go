package report

// This file lists the coverage gaps of spec §8: one line per gap, each a
// count with its reason. A line that is not measured has no count (never 0)
// and says why in its note. The trajectory lines count over d with the same
// rules Load and Components use; the session, review-run and ledger lines
// read db, because Load keeps no unlinked rows.

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// CoverageLine is one gap. Count nil: not measured, Note says why.
type CoverageLine struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
	Count  *int   `json:"count"`
	Note   string `json:"note"`
}

// CoverageReport is every gap. NotMigrated: the database lacks tables and
// Lines holds only the not_migrated line. AgentsviewSessions are the sessions
// with agentsview signals, absent when there are none.
type CoverageReport struct {
	Lines              []CoverageLine      `json:"lines"`
	NotMigrated        bool                `json:"not_migrated"`
	Machines           []MachineSeen       `json:"machines"`
	AgentsviewSessions []AgentsviewSession `json:"agentsview_sessions,omitempty"`
}

// Notes of the lines that are not measured.
const (
	NoteNotMeasured      = "not measured"
	ReasonNotMigrated    = "database not migrated"
	noteReviewRunsNoRepo = "review_runs stores no repo: counted over every repo"
	// An unlinked review leaves its trajectory in the group without: Cohorts()
	// starts the comparison at the first linked review run.
	noteReviewRunsPollute = "unlinked reviews can pollute the group without"
)

// reviewRunUnlinkedReasons are the values of review_runs.unlinked_reason.
var reviewRunUnlinkedReasons = []struct{ value, reason string }{
	{"no_trajectory", "review records without a trajectory: review records not re-derived since the migration (run lighthouse review-index)"},
	{"no_repos", "review records without a trajectory: no repo clones to look in"},
	{"no_repo", "review records without a trajectory: no single repo derivable"},
	{"no_issue", "review records without a trajectory: no issue found"},
	{"issue_conflict", "review records without a trajectory: issue numbers conflict"},
}

// sessionUnlinkedReasons are the values of sessions.unlinked_reason.
var sessionUnlinkedReasons = []struct{ value, reason string }{
	{"main_only", "sessions without a trajectory: only on the main branch"},
	{"no_issue_branch", "sessions without a trajectory: no issue branch"},
	{"no_issue_number", "sessions without a trajectory: no issue number in the branch"},
	{"harness_not_linked", "sessions without a trajectory: harness not linked (Codex/OpenCode read through agentsview; only an OTel session links, by lighthouse.issue)"},
}

// sessionNoChainSkill is the key and the reason of the OTel sessions on a trajectory without
// usage in any chain part: no window of a chain skill placed them, so Components counts them only
// at their trajectory, never in a review block.
var sessionNoChainSkill = struct{ key, reason string }{
	"sessions_no_chain_skill",
	"sessions counted at their trajectory without a chain part: no chain skill recorded in the session",
}

// Coverage lists the gaps of d and db for repo ("" is every repo).
func Coverage(ctx context.Context, d *Dataset, db *sql.DB, repo string) (CoverageReport, error) {
	if len(d.Missing) > 0 {
		return CoverageReport{NotMigrated: true, Lines: []CoverageLine{{
			Key: "not_migrated", Reason: ReasonNotMigrated,
			Note: "missing tables: " + strings.Join(d.Missing, ", "),
		}}}, nil
	}
	var lines []CoverageLine
	add := func(key, reason string, n int) {
		lines = append(lines, CoverageLine{Key: key, Reason: reason, Count: &n})
	}
	q := querier{ctx: ctx, db: db}

	for _, r := range sessionUnlinkedReasons {
		n := q.count(`SELECT count(*) FROM sessions WHERE trajectory_id IS NULL AND unlinked_reason = ?
			AND (? = '' OR repo = ?)`, r.value, repo, repo)
		add("sessions_unlinked_"+r.value, r.reason, n)
	}
	add(sessionNoChainSkill.key, sessionNoChainSkill.reason, q.count(`SELECT count(*) FROM sessions s
		WHERE s.trajectory_id IS NOT NULL AND (? = '' OR s.repo = ?)
		AND EXISTS (SELECT 1 FROM usage u WHERE u.session_id = s.id AND u.source = 'otel')
		AND NOT EXISTS (SELECT 1 FROM usage u WHERE u.session_id = s.id AND u.chain_part <> '')`, repo, repo))
	for _, r := range reviewRunUnlinkedReasons {
		n := q.count(`SELECT count(*) FROM review_runs WHERE trajectory_id IS NULL AND unlinked_reason = ?`, r.value)
		add("review_runs_unlinked_"+r.value, r.reason, n)
		note := noteReviewRunsPollute
		if repo != "" {
			note = noteReviewRunsNoRepo + "; " + noteReviewRunsPollute
		}
		lines[len(lines)-1].Note = note
	}

	var in []*Trajectory
	for i := range d.Trajectories {
		if repo == "" || d.Trajectories[i].Repo == repo {
			in = append(in, &d.Trajectories[i])
		}
	}
	cohorts := d.Cohorts()
	for _, c := range []string{"plan_review", "spec_review"} {
		add("before_cohort_"+c, "plans before the linking of "+c+" records (cohort)", countOf(in, func(t *Trajectory) bool {
			return t.PlanTasks != nil && cohorts.Place(t, c) == PlaceBeforeCohort
		}))
	}
	counts := []struct {
		key, reason string
		match       func(*Trajectory) bool
	}{
		{"no_setup", "trajectories without a setup", func(t *Trajectory) bool { return !t.HasSetup }},
		{"no_usage", "trajectories without usage: no cost", func(t *Trajectory) bool { return !t.HasUsage }},
		{"unpriced_usage", "trajectories with unpriced usage (cost IS NULL): no cost",
			func(t *Trajectory) bool { return t.HasUsage && t.Cost == nil }},
		{"no_route", "trajectories without a route", func(t *Trajectory) bool { return t.Route == nil }},
		{"no_area", "trajectories without an area", func(t *Trajectory) bool { return t.Area == nil }},
		{"no_pr_size", "trajectories without a PR size", func(t *Trajectory) bool { return t.PRSize == "" }},
		{"running", "trajectories outside the outcome: recovery window still open",
			func(t *Trajectory) bool { return !t.Closed && len(t.Recoveries) > 0 }},
		{"no_recovery_measurement", "trajectories outside the outcome: no recovery measurement (never merged, closed without a PR, or measure-recovery did not run)",
			func(t *Trajectory) bool { return len(t.Recoveries) == 0 }},
		{"no_lane", "trajectories outside the lane comparison: no lane", func(t *Trajectory) bool {
			return t.Lane != "sdd" && t.Lane != "native" && t.Lane != "mixed"
		}},
		{"mixed_lane", "trajectories outside the lane comparison: mixed lane",
			func(t *Trajectory) bool { return t.Lane == "mixed" }},
		{"no_model", "trajectories outside the model comparison: no model", func(t *Trajectory) bool { return t.Model == "" }},
		{"no_harness", "trajectories outside the harness comparison: no harness",
			func(t *Trajectory) bool { return t.Harness == "" }},
		{"harness_mixed", "trajectories outside the harness comparison: more than one harness",
			func(t *Trajectory) bool { return t.Harness == "mixed" }},
	}
	for _, c := range counts {
		add(c.key, c.reason, countOf(in, c.match))
	}
	for i := range lines {
		if lines[i].Key == "unpriced_usage" {
			lines[i].Note = q.unpricedModels(repo)
		}
	}

	n := q.count(`SELECT count(*) FROM runs r WHERE r.ended_at IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM setups s WHERE s.run_id = r.id) AND (? = '' OR r.repo = ?)`, repo, repo)
	add("runs_no_setup", "ended runs without a setup: their transcript was not reachable on this host, or had no line in the run's window", n)

	n = q.count(`SELECT count(*) FROM sessions WHERE (trajectory_id IS NULL OR ended_at IS NULL)
		AND (? = '' OR repo = ?)`, repo, repo)
	add("questions_unlinked_or_open", "sessions open or without a trajectory: collect records their questions only once closed and linked", n)

	ledger := q.count(`SELECT count(*) FROM findings f JOIN trajectories t ON t.id = f.trajectory_id
		WHERE f.component = 'task_review' AND (? = '' OR t.repo = ?)`, repo, repo)
	prReview := q.count(`SELECT count(*) FROM findings f JOIN trajectories t ON t.id = f.trajectory_id
		WHERE f.component = ? AND (? = '' OR t.repo = ?)`, componentPRReview, repo, repo)
	if q.err != nil {
		return CoverageReport{}, q.err
	}
	add(componentPRReview, componentPRReview+": roborev findings indexed", prReview)
	lines = append(lines, reviewCostsLine(&q, repo))
	unmeasured := []CoverageLine{
		{Key: "task_review", Reason: "task_review: " + ReasonTaskReview,
			Note: fmt.Sprintf("%s; %d indexed ledger findings", NoteNotMeasured, ledger)},
		{Key: "final_review", Reason: "final_review: " + ReasonNoSource, Note: NoteNotMeasured},
		{Key: "test_gate", Reason: "test_gate: " + ReasonNoSource, Note: NoteNotMeasured},
	}
	sourced, err := sourceCoverage(ctx, db, &q, repo)
	if err != nil {
		return CoverageReport{}, err
	}
	signals, err := agentsviewSessions(ctx, d, db, repo)
	if err != nil {
		return CoverageReport{}, err
	}
	return CoverageReport{Lines: append(append(lines, unmeasured...), sourced...), AgentsviewSessions: signals}, nil
}

// reviewCostsLine is measured (Count set to the rows) when usage holds a priced plan_review or
// spec_review row of a Codex session in repo ("" is every repo); otherwise it is not measured.
func reviewCostsLine(q *querier, repo string) CoverageLine {
	n := q.count(`SELECT count(*) FROM usage u
		JOIN sessions s ON s.id = u.session_id
		LEFT JOIN runs r ON r.id = u.run_id
		WHERE u.chain_part IN ('plan_review', 'spec_review') AND u.cost IS NOT NULL
		AND s.harness = 'codex' AND (? = '' OR coalesce(r.repo, s.repo) = ?)`, repo, repo)
	if n > 0 {
		return CoverageLine{Key: "review_costs", Reason: "review costs: priced Codex review usage rows", Count: &n}
	}
	return CoverageLine{Key: "review_costs", Reason: "review costs: not recorded", Note: NoteNotMeasured}
}

// sourceCoverage gives the harness lines and then the origin lines of repo.
func sourceCoverage(ctx context.Context, db *sql.DB, q *querier, repo string) ([]CoverageLine, error) {
	harness, err := harnessCoverage(ctx, db, q, repo)
	if err != nil {
		return nil, err
	}
	if q.err != nil {
		return nil, q.err
	}
	origin, err := originCoverage(ctx, db, q, repo)
	if err != nil {
		return nil, err
	}
	return append(harness, origin...), nil
}

func countOf(ts []*Trajectory, match func(*Trajectory) bool) int {
	n := 0
	for _, t := range ts {
		if match(t) {
			n++
		}
	}
	return n
}

// querier runs count queries and keeps the first error.
type querier struct {
	ctx context.Context
	db  *sql.DB
	err error
}

// unpricedModels names the models of the usage rows with a NULL cost in repo ("" is every
// repo), with their row count, as "models without a price: a (1), b (2)"; "" when there are none.
func (q *querier) unpricedModels(repo string) string {
	if q.err != nil {
		return ""
	}
	rows, err := q.db.QueryContext(q.ctx, `SELECT u.model, count(*) FROM usage u
		LEFT JOIN runs r ON r.id = u.run_id LEFT JOIN sessions s ON s.id = u.session_id
		WHERE u.cost IS NULL AND (? = '' OR coalesce(r.repo, s.repo) = ?)
		GROUP BY u.model ORDER BY u.model`, repo, repo)
	if err != nil {
		q.err = fmt.Errorf("report: coverage: %w", err)
		return ""
	}
	defer func() { _ = rows.Close() }()
	var parts []string
	for rows.Next() {
		var model string
		var n int
		if err := rows.Scan(&model, &n); err != nil {
			q.err = fmt.Errorf("report: coverage: %w", err)
			return ""
		}
		parts = append(parts, fmt.Sprintf("%s (%d)", model, n))
	}
	if err := rows.Err(); err != nil {
		q.err = fmt.Errorf("report: coverage: %w", err)
		return ""
	}
	if len(parts) == 0 {
		return ""
	}
	return "models without a price: " + strings.Join(parts, ", ")
}

// rows reads a two-column result (a key and a count) into a map; nil after an error.
func (q *querier) rows(query string, args ...any) map[string]int {
	if q.err != nil {
		return nil
	}
	rows, err := q.db.QueryContext(q.ctx, query, args...)
	if err != nil {
		q.err = fmt.Errorf("report: coverage: %w", err)
		return nil
	}
	defer func() { _ = rows.Close() }()
	m := map[string]int{}
	for rows.Next() {
		var key string
		var n int
		if err := rows.Scan(&key, &n); err != nil {
			q.err = fmt.Errorf("report: coverage: %w", err)
			return nil
		}
		m[key] = n
	}
	if err := rows.Err(); err != nil {
		q.err = fmt.Errorf("report: coverage: %w", err)
		return nil
	}
	return m
}

func (q *querier) count(query string, args ...any) int {
	if q.err != nil {
		return 0
	}
	var n int
	if err := q.db.QueryRowContext(q.ctx, query, args...).Scan(&n); err != nil {
		q.err = fmt.Errorf("report: coverage: %w", err)
	}
	return n
}
