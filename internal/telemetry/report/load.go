package report

// This file loads every trajectory of lighthouse.db into one Dataset: one
// query per table, grouped in Go by trajectory id. Only the timeline is read
// per trajectory, through telemetry.LoadTimeline, and only for closed
// trajectories with a run or session. Load only reads.

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// Dataset is everything the telemetry UI aggregates. Missing lists the tables
// that are absent (an unmigrated database); Trajectories is then empty.
type Dataset struct {
	Trajectories []Trajectory
	Now          time.Time
	Missing      []string
	// MissingOptional lists the absent optional tables (the score tables of
	// a database before migration 27); the rest loads and Scores is empty.
	MissingOptional []string
	// Scores is every score record, oldest first.
	Scores []Score
}

// Trajectory is one trajectory with what the UI measures of it. A nil pointer
// is not measured, never zero.
type Trajectory struct {
	ID        int64
	Repo      string
	Issue     int
	PlanTasks *int
	Route     *string
	Area      *string
	// PRSize is the class of the largest PR: PRBelow, PRAbove, or "" when
	// unknown.
	PRSize string
	// Lane is LaneOf the setups, Model the dominant model, Harness the one
	// harness of the setups and sessions ("mixed" for more than one),
	// Assignment AssignmentOf the runs and sessions.
	Lane, Model, Harness, Assignment string
	// Cost is the sum of usage.cost: nil without usage rows or with an
	// unpriced row. CostKind is "", estimate, quota, actual or mixed.
	Cost               *float64
	CostKind           string
	HasSetup, HasUsage bool
	// PartTokens and PartCost are the tokens and the cost of the usage rows per chain part
	// (spec_review, plan_review, lane); the empty part is left out. A part with an unpriced
	// row has tokens but no cost. Cost above already holds every part, once.
	PartTokens map[string]int64
	PartCost   map[string]float64
	Reviews    []Review
	Findings   []Finding
	Recoveries []Recovery
	CreatedAt  time.Time
	// Closed: at least one recovery and none open; ClosedAt is the last merge.
	Closed    bool
	ClosedAt  *time.Time
	Questions QuestionCounts
	// Active and HumanWait come from the timeline, only for a closed
	// trajectory with at least one run or session.
	Active, HumanWait *time.Duration
	Runs, Sessions    int
	// Scores are the records on this trajectory, on one of its runs,
	// sessions or findings, or on a PR its recoveries name in its repo.
	Scores []Score
}

// Review is one linked review_runs row.
type Review struct {
	Component    string
	RanAt        time.Time
	Outcome      string
	FindingCount int
}

// Finding is one findings row. ReviewRunID is the review_runs row of the same
// record, 0 when there is none (a ledger finding).
type Finding struct {
	Component, Key, Severity, Decision, RecordPath string
	ReviewRunID                                    int64
	ID                                             int64
	// Realized is the label of the newest adopted_realized score on this
	// finding, empty when there is none (or the scores tables are absent).
	Realized string
}

// RecoveryItem is one repair after a merge.
type RecoveryItem = telemetry.RecoveryItem

// Recovery is the recovery measurement of one PR. CodeLines nil: not measured.
type Recovery struct {
	PR        int
	Status    string
	MergedAt  time.Time
	Items     []RecoveryItem
	CodeLines *int
}

// QuestionCounts splits the questions of a trajectory by source: a run of the
// dispatcher or an interactive session.
type QuestionCounts struct {
	Dispatcher int `json:"dispatcher"`
	Transcript int `json:"transcript"`
}

// Cohorts holds, per repo and component, the ran_at of the first linked
// review_runs row of that component.
type Cohorts map[string]map[string]time.Time

// Placements of a trajectory for a review component.
const (
	PlaceWith         = "with"
	PlaceWithout      = "without"
	PlaceBeforeCohort = "before_cohort"
)

// Cohorts returns the cohort start of every repo and component.
func (d *Dataset) Cohorts() Cohorts {
	c := Cohorts{}
	for i := range d.Trajectories {
		t := &d.Trajectories[i]
		for _, r := range t.Reviews {
			if c[t.Repo] == nil {
				c[t.Repo] = map[string]time.Time{}
			}
			if start, ok := c[t.Repo][r.Component]; !ok || r.RanAt.Before(start) {
				c[t.Repo][r.Component] = r.RanAt
			}
		}
	}
	return c
}

// Place puts t on a side of the comparison of a review component: with when
// it has a review of that component; without when it has none and was
// created at or after the cohort start of its repo; otherwise before_cohort.
// The population itself (a plan) is the caller's.
func (c Cohorts) Place(t *Trajectory, component string) string {
	if t.HasReview(component) {
		return PlaceWith
	}
	start, ok := c[t.Repo][component]
	if !ok || t.CreatedAt.Before(start) {
		return PlaceBeforeCohort
	}
	return PlaceWithout
}

// HasReview reports whether t has a linked review of component, or usage in the chain part
// of that name (an interactive review, placed by the window of its skill).
func (t *Trajectory) HasReview(component string) bool {
	if t.PartTokens[component] > 0 {
		return true
	}
	for _, r := range t.Reviews {
		if r.Component == component {
			return true
		}
	}
	return false
}

// tables are the tables Load reads.
var tables = []string{
	"trajectories", "runs", "sessions", "setups", "usage", "findings",
	"recoveries", "recovery_items", "trajectory_events", "review_runs", "hub_origin",
}

// optionalTables are the tables Load reads when all are present; their
// absence goes to MissingOptional and changes nothing else.
var optionalTables = []string{"scores", "score_configs", "score_config_labels", "score_config_subjects"}

// Load reads every trajectory at now. A missing table gives a Dataset with
// Missing set and no error; a missing optional table sets MissingOptional.
func Load(ctx context.Context, db *sql.DB, now time.Time) (*Dataset, error) {
	d := &Dataset{Now: now}
	have, err := tableSet(ctx, db)
	if err != nil {
		return nil, err
	}
	if d.Missing = absent(have, tables); len(d.Missing) > 0 {
		return d, nil
	}
	d.MissingOptional = absent(have, optionalTables)
	l := loader{ctx: ctx, db: db, byID: map[int64]*acc{}}
	steps := []func() error{
		l.trajectories, l.runs, l.sessions, l.setups, l.usage, l.reviews,
		l.findings, l.recoveries, l.questions,
	}
	if len(d.MissingOptional) == 0 {
		steps = append(steps, l.loadScores, l.realized)
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}
	d.Scores = l.scores
	if d.Trajectories, err = l.build(now); err != nil {
		return nil, err
	}
	return d, nil
}

// build finishes every trajectory, with its timeline when it is closed and
// has a run or session.
func (l *loader) build(now time.Time) ([]Trajectory, error) {
	out := make([]Trajectory, 0, len(l.order))
	for _, a := range l.order {
		a.finish()
		if a.t.Closed && a.t.Runs+a.t.Sessions > 0 {
			tl, err := telemetry.LoadTimeline(l.ctx, l.db, a.t.ID, *a.t.ClosedAt, now)
			if err != nil {
				return nil, err
			}
			active := tl.ByCause[telemetry.CauseActive].Duration
			human := tl.ByCause[telemetry.CauseHuman].Duration
			a.t.Active, a.t.HumanWait = &active, &human
		}
		out = append(out, a.t)
	}
	return out, nil
}

func missingTables(ctx context.Context, db *sql.DB) ([]string, error) {
	have, err := tableSet(ctx, db)
	if err != nil {
		return nil, err
	}
	return absent(have, tables), nil
}

// absent returns the names that are not in have, in their order.
func absent(have map[string]bool, names []string) []string {
	var missing []string
	for _, name := range names {
		if !have[name] {
			missing = append(missing, name)
		}
	}
	return missing
}

// tableSet returns the names of the tables of db.
func tableSet(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		return nil, fmt.Errorf("report: list tables: %w", err)
	}
	defer func() { _ = rows.Close() }()
	have := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("report: scan table: %w", err)
		}
		have[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("report: list tables: %w", err)
	}
	return have, nil
}

// acc gathers the rows of one trajectory before finish folds them.
type acc struct {
	t           Trajectory
	lanes       []string
	assignments []string
	harnesses   map[string]bool
	setupModels map[string]bool
	byModel     map[string]ModelUse
	unpriced    bool
	costSum     float64
	costKinds   map[string]bool
	// partUnpriced holds the chain parts with an unpriced usage row.
	partUnpriced map[string]bool
}

// addPart adds one usage row of a chain part; the empty part is no part.
func (a *acc) addPart(part string, tokens int64, cost sql.NullFloat64) {
	if part == "" {
		return
	}
	a.t.PartTokens[part] += tokens
	if !cost.Valid {
		a.partUnpriced[part] = true
		return
	}
	a.t.PartCost[part] += cost.Float64
}

// addModel adds one usage row of the work to its model.
func (a *acc) addModel(model string, tokens int64, cost sql.NullFloat64) {
	u := a.byModel[model]
	u.Tokens += tokens
	if cost.Valid {
		c := cost.Float64
		if u.Cost != nil {
			c += *u.Cost
		}
		u.Cost = &c
	}
	a.byModel[model] = u
}

// finishParts drops the cost of a part with an unpriced row: that cost is not known.
func (a *acc) finishParts() {
	for part := range a.partUnpriced {
		delete(a.t.PartCost, part)
	}
}

func (a *acc) finish() {
	t := &a.t
	t.Lane = LaneOf(a.lanes)
	t.Assignment = AssignmentOf(a.assignments)
	a.finishHarness()
	a.finishModel()
	a.finishCost()
	a.finishParts()
	t.PRSize = prSize(t.Recoveries)
	closeFromRecoveries(t)
}

func (a *acc) finishHarness() {
	t := &a.t
	switch len(a.harnesses) {
	case 0:
	case 1:
		for h := range a.harnesses {
			t.Harness = h
		}
	default:
		t.Harness = "mixed"
	}
}

func (a *acc) finishModel() {
	t := &a.t
	if len(a.byModel) > 0 {
		t.Model = DominantModel(a.byModel)
	} else if len(a.setupModels) == 1 {
		for m := range a.setupModels {
			t.Model = m
		}
	}
}

func (a *acc) finishCost() {
	t := &a.t
	if !t.HasUsage || a.unpriced {
		return
	}
	sum := a.costSum
	t.Cost = &sum
	if len(a.costKinds) == 1 {
		for k := range a.costKinds {
			t.CostKind = k
		}
	} else {
		t.CostKind = "mixed"
	}
}

// closeFromRecoveries marks t closed when it has recoveries and none is open,
// at the latest merge.
func closeFromRecoveries(t *Trajectory) {
	if len(t.Recoveries) == 0 {
		return
	}
	t.Closed = true
	var last time.Time
	for _, r := range t.Recoveries {
		if r.Status == string(telemetry.RecoveryOpen) {
			t.Closed = false
		}
		if r.MergedAt.After(last) {
			last = r.MergedAt
		}
	}
	if t.Closed {
		t.ClosedAt = &last
	}
}

// prSize classes the largest PR. An unmeasured PR makes the class unknown,
// unless a measured PR is already above the threshold.
func prSize(recs []Recovery) string {
	largest, unknown := -1, false
	for _, r := range recs {
		if r.CodeLines == nil {
			unknown = true
			continue
		}
		largest = max(largest, *r.CodeLines)
	}
	if largest >= 0 && PRSizeClass(largest) == PRAbove {
		return PRAbove
	}
	if unknown || largest < 0 {
		return ""
	}
	return PRBelow
}

type loader struct {
	ctx    context.Context
	db     *sql.DB
	byID   map[int64]*acc
	order  []*acc
	scores []Score
}

// each runs query and calls scan per row.
func (l *loader) each(what, query string, scan func(*sql.Rows) error) error {
	rows, err := l.db.QueryContext(l.ctx, query)
	if err != nil {
		return fmt.Errorf("report: read %s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return fmt.Errorf("report: scan %s: %w", what, err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("report: read %s: %w", what, err)
	}
	return nil
}

// of returns the accumulator of trajectory id, nil for an unknown id.
func (l *loader) of(id sql.NullInt64) *acc {
	if !id.Valid {
		return nil
	}
	return l.byID[id.Int64]
}

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse time %q: %w", s, err)
	}
	return t, nil
}

func (l *loader) trajectories() error {
	return l.each("trajectories", `SELECT id, repo, issue, plan_tasks, route, area, created_at
		FROM trajectories ORDER BY repo, issue, id`, func(rows *sql.Rows) error {
		var t Trajectory
		var plan sql.NullInt64
		var route, area sql.NullString
		var created string
		if err := rows.Scan(&t.ID, &t.Repo, &t.Issue, &plan, &route, &area, &created); err != nil {
			return err
		}
		if plan.Valid {
			n := int(plan.Int64)
			t.PlanTasks = &n
		}
		if route.Valid {
			t.Route = &route.String
		}
		if area.Valid {
			t.Area = &area.String
		}
		var err error
		if t.CreatedAt, err = parseTime(created); err != nil {
			return err
		}
		t.PartTokens, t.PartCost = map[string]int64{}, map[string]float64{}
		a := &acc{t: t, harnesses: map[string]bool{}, setupModels: map[string]bool{},
			byModel: map[string]ModelUse{}, costKinds: map[string]bool{}, partUnpriced: map[string]bool{}}
		l.byID[t.ID] = a
		l.order = append(l.order, a)
		return nil
	})
}

func (l *loader) runs() error {
	return l.each("runs", `SELECT trajectory_id, assignment FROM runs WHERE trajectory_id IS NOT NULL`,
		func(rows *sql.Rows) error {
			var tid sql.NullInt64
			var assignment string
			if err := rows.Scan(&tid, &assignment); err != nil {
				return err
			}
			if a := l.of(tid); a != nil {
				a.t.Runs++
				a.assignments = append(a.assignments, assignment)
			}
			return nil
		})
}

// codexReview is 1 for a session s that is only a plan or spec review through Codex (review-run,
// #824): a service to the trajectory, not its work. Its tokens and cost count, but it says nothing
// about the harness, model, setup or assignment. sessions.chain_part does not travel to the hub,
// so a session whose usage lies in review parts alone counts as well.
const codexReview = `COALESCE(s.harness = 'codex' AND (s.chain_part IN ('plan_review', 'spec_review')
	OR (SELECT min(u.chain_part IN ('plan_review', 'spec_review')) FROM usage u WHERE u.session_id = s.id) = 1), 0)`

func (l *loader) sessions() error {
	return l.each("sessions", `SELECT s.trajectory_id, s.assignment, s.harness, `+codexReview+`
		FROM sessions s WHERE s.trajectory_id IS NOT NULL`,
		func(rows *sql.Rows) error {
			var tid sql.NullInt64
			var assignment, harness string
			var review bool
			if err := rows.Scan(&tid, &assignment, &harness, &review); err != nil {
				return err
			}
			a := l.of(tid)
			if a == nil {
				return nil
			}
			a.t.Sessions++
			if review {
				return nil
			}
			a.assignments = append(a.assignments, assignment)
			if harness != "" {
				a.harnesses[harness] = true
			}
			return nil
		})
}

// ownerTrajectory is the trajectory of the run or session a row belongs to.
const ownerTrajectory = `COALESCE(r.trajectory_id, s.trajectory_id)`

func (l *loader) setups() error {
	return l.each("setups", `SELECT `+ownerTrajectory+`, x.lane, x.model, x.harness FROM setups x
		LEFT JOIN runs r ON r.id = x.run_id LEFT JOIN sessions s ON s.id = x.session_id
		WHERE NOT `+codexReview,
		func(rows *sql.Rows) error {
			var tid sql.NullInt64
			var lane, model, harness sql.NullString
			if err := rows.Scan(&tid, &lane, &model, &harness); err != nil {
				return err
			}
			a := l.of(tid)
			if a == nil {
				return nil
			}
			a.t.HasSetup = true
			a.lanes = append(a.lanes, lane.String)
			if model.String != "" {
				a.setupModels[model.String] = true
			}
			if harness.String != "" {
				a.harnesses[harness.String] = true
			}
			return nil
		})
}

func (l *loader) usage() error {
	return l.each("usage", `SELECT `+ownerTrajectory+`, x.model,
		x.input_tokens + x.output_tokens + x.cache_read_tokens + x.cache_write_tokens, x.cost, x.cost_kind, x.chain_part, `+codexReview+`
		FROM usage x LEFT JOIN runs r ON r.id = x.run_id LEFT JOIN sessions s ON s.id = x.session_id`,
		func(rows *sql.Rows) error {
			var tid sql.NullInt64
			var model, part string
			var tokens int64
			var cost sql.NullFloat64
			var kind sql.NullString
			var review bool
			if err := rows.Scan(&tid, &model, &tokens, &cost, &kind, &part, &review); err != nil {
				return err
			}
			a := l.of(tid)
			if a == nil {
				return nil
			}
			a.t.HasUsage = true
			a.addPart(part, tokens, cost)
			if cost.Valid {
				a.costSum += cost.Float64
				a.costKinds[kind.String] = true
			} else {
				a.unpriced = true
			}
			if !review {
				a.addModel(model, tokens, cost)
			}
			return nil
		})
}

func (l *loader) reviews() error {
	return l.each("review_runs", `SELECT trajectory_id, component, ran_at, outcome, finding_count
		FROM review_runs WHERE trajectory_id IS NOT NULL ORDER BY ran_at, id`, func(rows *sql.Rows) error {
		var tid sql.NullInt64
		var r Review
		var ranAt string
		var outcome sql.NullString
		if err := rows.Scan(&tid, &r.Component, &ranAt, &outcome, &r.FindingCount); err != nil {
			return err
		}
		a := l.of(tid)
		if a == nil {
			return nil
		}
		var err error
		if r.RanAt, err = parseTime(ranAt); err != nil {
			return err
		}
		r.Outcome = outcome.String
		a.t.Reviews = append(a.t.Reviews, r)
		return nil
	})
}

// sameRecord joins finding f to review run rr of the same record, from the same machine (two
// machines can hold the same relative path). A local row has no hub_origin row, so its machine
// is "". An empty path joins only between two local rows, as it always did; a hub row with a
// path outside the repo has an empty one and must not join other rows.
const sameRecord = `rr.record_path = f.record_path
	AND COALESCE((SELECT o.machine FROM hub_origin o WHERE o.tbl = 'review_runs' AND o.row_id = rr.id), '') =
		COALESCE((SELECT o.machine FROM hub_origin o WHERE o.tbl = 'findings' AND o.row_id = f.id), '')
	AND (f.record_path <> '' OR NOT EXISTS (SELECT 1 FROM hub_origin o WHERE o.tbl = 'findings' AND o.row_id = f.id))`

func (l *loader) findings() error {
	return l.each("findings", `SELECT f.trajectory_id, f.id, f.component, f.finding_key, f.severity, f.decision, f.record_path,
		(SELECT min(rr.id) FROM review_runs rr WHERE rr.trajectory_id = f.trajectory_id
			AND rr.component = f.component AND `+sameRecord+`)
		FROM findings f ORDER BY f.id`, func(rows *sql.Rows) error {
		var tid, run sql.NullInt64
		var f Finding
		var decision sql.NullString
		if err := rows.Scan(&tid, &f.ID, &f.Component, &f.Key, &f.Severity, &decision, &f.RecordPath, &run); err != nil {
			return err
		}
		if a := l.of(tid); a != nil {
			f.Decision, f.ReviewRunID = decision.String, run.Int64
			a.t.Findings = append(a.t.Findings, f)
		}
		return nil
	})
}

func (l *loader) recoveries() error {
	type key struct {
		tid int64
		idx int
	}
	byRecovery := map[int64]key{}
	err := l.each("recoveries", `SELECT id, trajectory_id, pr, status, merged_at, code_lines
		FROM recoveries ORDER BY merged_at, pr`, func(rows *sql.Rows) error {
		var id int64
		var tid sql.NullInt64
		var r Recovery
		var merged string
		var lines sql.NullInt64
		if err := rows.Scan(&id, &tid, &r.PR, &r.Status, &merged, &lines); err != nil {
			return err
		}
		a := l.of(tid)
		if a == nil {
			return nil
		}
		var err error
		if r.MergedAt, err = parseTime(merged); err != nil {
			return err
		}
		if lines.Valid {
			n := int(lines.Int64)
			r.CodeLines = &n
		}
		byRecovery[id] = key{tid.Int64, len(a.t.Recoveries)}
		a.t.Recoveries = append(a.t.Recoveries, r)
		return nil
	})
	if err != nil {
		return err
	}
	return l.each("recovery_items", `SELECT recovery_id, kind, ref, at FROM recovery_items ORDER BY at, id`,
		func(rows *sql.Rows) error {
			var rid int64
			var it RecoveryItem
			var when string
			if err := rows.Scan(&rid, &it.Kind, &it.Ref, &when); err != nil {
				return err
			}
			k, ok := byRecovery[rid]
			if !ok {
				return nil
			}
			var err error
			if it.At, err = parseTime(when); err != nil {
				return err
			}
			rec := &l.byID[k.tid].t.Recoveries[k.idx]
			rec.Items = append(rec.Items, it)
			return nil
		})
}

func (l *loader) questions() error {
	return l.each("trajectory_events", `SELECT trajectory_id, run_id IS NOT NULL FROM trajectory_events
		WHERE kind = 'question'`, func(rows *sql.Rows) error {
		var tid sql.NullInt64
		var dispatcher bool
		if err := rows.Scan(&tid, &dispatcher); err != nil {
			return err
		}
		if a := l.of(tid); a != nil {
			if dispatcher {
				a.t.Questions.Dispatcher++
			} else {
				a.t.Questions.Transcript++
			}
		}
		return nil
	})
}

// scoreOwners maps a subject to the trajectory it hangs on: a trajectory, or
// the trajectory of a run, session or finding; a PR through the recoveries of
// a trajectory in the same repo (repo is NULL where the id alone decides).
const scoreOwners = `WITH owner (kind, sid, repo, tid) AS (
		SELECT 'trajectory', CAST(id AS TEXT), NULL, id FROM trajectories
		UNION ALL SELECT 'run', CAST(id AS TEXT), NULL, trajectory_id FROM runs WHERE trajectory_id IS NOT NULL
		UNION ALL SELECT 'session', CAST(id AS TEXT), NULL, trajectory_id FROM sessions WHERE trajectory_id IS NOT NULL
		UNION ALL SELECT 'finding', CAST(id AS TEXT), NULL, trajectory_id FROM findings WHERE trajectory_id IS NOT NULL
		UNION ALL SELECT DISTINCT 'pr', CAST(r.pr AS TEXT), t.repo, r.trajectory_id
			FROM recoveries r JOIN trajectories t ON t.id = r.trajectory_id)
	`

// loadScores reads every score record into l.scores and onto the trajectories
// it hangs on. A record on several trajectories (a PR) gives one row each.
func (l *loader) loadScores() error {
	return l.each("scores", scoreOwners+`SELECT `+scoreColumns+`, o.tid`+scoreFrom+`
		LEFT JOIN owner o ON o.kind = s.subject_kind AND o.sid = s.subject_id AND (o.repo IS NULL OR o.repo = s.repo)
		ORDER BY s.recorded_at, s.id, o.tid`, func(rows *sql.Rows) error {
		var tid sql.NullInt64
		sc, err := scanScore(rows, &tid)
		if err != nil {
			return err
		}
		if n := len(l.scores); n == 0 || l.scores[n-1].ID != sc.ID {
			l.scores = append(l.scores, sc)
		}
		if a := l.of(tid); a != nil {
			a.t.Scores = append(a.t.Scores, sc)
		}
		return nil
	})
}

// realized sets Finding.Realized from the newest adopted_realized score of each finding.
func (l *loader) realized() error {
	byID := map[int64]*Finding{}
	for _, a := range l.byID {
		for i := range a.t.Findings {
			byID[a.t.Findings[i].ID] = &a.t.Findings[i]
		}
	}
	return l.each("realized", `SELECT CAST(subject_id AS INTEGER), label FROM scores
		WHERE name = 'adopted_realized' AND subject_kind = 'finding' AND label IS NOT NULL
		ORDER BY recorded_at, id`, func(rows *sql.Rows) error {
		var id int64
		var label string
		if err := rows.Scan(&id, &label); err != nil {
			return err
		}
		if f := byID[id]; f != nil {
			f.Realized = label
		}
		return nil
	})
}
