package designmetrics

// This file writes the scores of a round to lighthouse.db through telemetry.RecordScores and reads
// them back as a History for Compare and the report. The names, types and subject kinds are
// registered by migrations 0030, 0031 and 0032; nothing here writes the scores table directly.

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/report"
)

// Decisions of a round (design.round.decision). A round without a decision record is open too.
const (
	DecisionPublished = "gepubliceerd"
	DecisionNothing   = "niets"
	DecisionOpen      = "open"
)

const (
	scoreSource          = "design-metrics"
	nameTree             = "design.round.tree"
	nameDecision         = "design.round.decision"
	nameAxisStatus       = "design.axis.status"
	nameCovered          = "design.change_amp.covered"
	nameTop10            = "design.hotspots.top10"
	nameDupRatio         = "design.duplication.ratio"
	nameDupLines         = "design.duplication.lines"
	nameDupClones        = "design.duplication.clones"
	nameImportViolations = "design.imports.violations"
	namePairs            = "design.hotspots.pairs"
	nameMonthN           = "design.change_amp.n"
	nameMonthMean        = "design.change_amp.mean"
	nameMonthMedian      = "design.change_amp.median"
	nameMonthP90         = "design.change_amp.p90"
	nameMonthShare       = "design.change_amp.share_over_5"
	treeFresh            = "vers"
	treeStale            = "verouderd"
	pairsNotMeasured     = -1
)

// Subject is the run a round writes its run-level scores under.
type Subject struct {
	Kind telemetry.SubjectKind
	ID   string
}

// ScheduledSubject is the subject of a scheduled round: the decimal id of its runs row.
func ScheduledSubject(runID string) Subject { return Subject{Kind: telemetry.SubjectRun, ID: runID} }

// ManualSubject is the subject of a manual round: cli-<repo-slug>-<RFC3339 in UTC>.
func ManualSubject(repoSlug string, at time.Time) Subject {
	return Subject{Kind: telemetry.SubjectCLIRun, ID: "cli-" + repoSlug + "-" + at.UTC().Format(time.RFC3339)}
}

// batch collects the score records of one write.
type batch struct {
	repo string
	sub  Subject
	now  time.Time
	recs []telemetry.ScoreRecord
}

func (b *batch) add(sourceID, name, dim string, kind telemetry.SubjectKind, id string, value *float64, label string) {
	b.recs = append(b.recs, telemetry.ScoreRecord{
		Origin: telemetry.Origin{Source: scoreSource, SourceID: sourceID, RecordedAt: b.now},
		Repo:   b.repo, Name: name, Dimension: dim, SubjectKind: kind, SubjectID: id,
		Value: value, Label: label, Annotator: telemetry.AnnotatorCode,
	})
}

// run adds a score of the round's subject; its source id is <repo>:<subject>:<name>:<dimension>.
func (b *batch) run(name, dim string, value *float64, label string) {
	b.add(b.repo+":"+b.sub.ID+":"+name+":"+dim, name, dim, b.sub.Kind, b.sub.ID, value, label)
}

// month adds a score of a calendar month; its source id <repo>:<name>:<YYYY-MM> writes a closed
// month once, whichever round offers it first.
func (b *batch) month(name, month string, value *float64) {
	b.add(b.repo+":"+name+":"+month, name, "", telemetry.SubjectPeriod, month, value, "")
}

func (b *batch) write(ctx context.Context, db *sql.DB, what string) error {
	if err := telemetry.RecordScores(ctx, db, b.recs); err != nil {
		return fmt.Errorf("designmetrics: write %s: %w", what, err)
	}
	return nil
}

func treeLabel(fresh bool) string {
	if fresh {
		return treeFresh
	}
	return treeStale
}

// WriteRound writes the round in one batch: design.round.tree with the sha as dimension, the
// status of every axis and its run-level scores. Month scores (subject period) are written only
// when writeMonths is set. Writing the same round again adds nothing.
func WriteRound(ctx context.Context, db *sql.DB, repo string, sub Subject, now time.Time, rr RoundResult, writeMonths bool) error {
	b := &batch{repo: repo, sub: sub, now: now}
	b.run(nameTree, rr.Tree.SHA, nil, treeLabel(rr.Tree.Fresh))
	for _, res := range rr.Results {
		b.run(nameAxisStatus, res.Axis, nil, string(res.Status))
		for _, s := range res.Scores {
			if s.Period == "" {
				b.run(s.Name, s.Dimension, s.Value, s.Label)
			} else if writeMonths {
				b.month(s.Name, s.Period, s.Value)
			}
		}
	}
	return b.write(ctx, db, "round")
}

// WriteDecision writes design.round.decision of the round.
func WriteDecision(ctx context.Context, db *sql.DB, repo string, sub Subject, now time.Time, decision string) error {
	b := &batch{repo: repo, sub: sub, now: now}
	b.run(nameDecision, "", nil, decision)
	return b.write(ctx, db, "decision")
}

// WriteCovered writes that the round compared month (design.change_amp.covered = 1).
func WriteCovered(ctx context.Context, db *sql.DB, repo string, sub Subject, now time.Time, month string) error {
	one := 1.0
	b := &batch{repo: repo, sub: sub, now: now}
	b.run(nameCovered, month, &one, "")
	return b.write(ctx, db, "covered")
}

// Round is one stored round.
type Round struct {
	Subject  string
	At       time.Time
	Fresh    bool
	Decision string             // "" = open: no decision record
	Heads    map[string]float64 // per axis with a stored run-level headline (hotspots: top10, duplication: ratio)
	Dup      *DupCounts         // design.duplication.lines and .clones, nil = not stored
	Pairs    float64            // design.hotspots.pairs, -1 = not measured
	// Contracts is design.imports.violations per contract, in the order the round wrote them.
	Contracts []ContractCount
	// Statuses is design.axis.status per axis; an axis without a record is absent.
	Statuses map[string]Status
}

// ContractCount is the number of imports that break one contract.
type ContractCount struct {
	Name       string
	Violations float64
}

// DupCounts is what a duplication round stores next to its ratio.
type DupCounts struct{ Lines, Clones float64 }

// Month is the stored change amplification of one calendar month. Only N is set when N is 0.
type Month struct {
	Month                         string
	N                             int
	Mean, Median, P90, ShareOver5 float64
}

// History is what the db holds of earlier rounds of one repo.
type History struct {
	Rounds  []Round // newest first, scheduled only
	Manual  *Round  // the newest cli_run round, nil without one
	Months  []Month // newest first
	Covered map[string]bool
}

// seriesReader reads score series of one repo and keeps the first error.
type seriesReader struct {
	ctx  context.Context
	db   *sql.DB
	repo string
	err  error
}

func (r *seriesReader) read(name string, kind telemetry.SubjectKind, limit int) []report.Score {
	if r.err != nil {
		return nil
	}
	s, err := report.ScoreSeries(r.ctx, r.db, r.repo, name, kind, limit)
	if err != nil {
		r.err = fmt.Errorf("designmetrics: read %s: %w", name, err)
	}
	return s
}

// subject reads every record of one subject. Names with a dimension per contract or axis read per
// subject, so that a record limit never cuts off a round with many contracts.
func (r *seriesReader) subject(kind telemetry.SubjectKind, id string) []report.Score {
	if r.err != nil {
		return nil
	}
	s, err := report.ScoresFor(r.ctx, r.db, r.repo, kind, id)
	if err != nil {
		r.err = fmt.Errorf("designmetrics: read subject %s: %w", id, err)
	}
	return s
}

// ReadHistory reads the last limit scheduled rounds of repo, its newest manual round, its stored
// months (at least the twelve a round measures) and the months that rounds covered.
func ReadHistory(ctx context.Context, db *sql.DB, repo string, limit int) (History, error) {
	if limit < 1 {
		return History{}, fmt.Errorf("designmetrics: history limit %d is below 1", limit)
	}
	r := &seriesReader{ctx: ctx, db: db, repo: repo}
	h := History{Rounds: readRounds(r, telemetry.SubjectRun, limit)}
	decisions := labelsBySubject(r.read(nameDecision, telemetry.SubjectRun, limit))
	for i := range h.Rounds {
		h.Rounds[i].Decision = decisions[h.Rounds[i].Subject]
	}
	if manual := readRounds(r, telemetry.SubjectCLIRun, 1); len(manual) > 0 {
		h.Manual = &manual[0]
	}
	h.Months = readMonths(r, max(limit, monthsMeasured))
	h.Covered = readCovered(r, limit)
	if r.err != nil {
		return History{}, r.err
	}
	return h, nil
}

// readRounds reads the last limit rounds of kind, joined to their headline and pair count.
func readRounds(r *seriesReader, kind telemetry.SubjectKind, limit int) []Round {
	trees := r.read(nameTree, kind, limit)
	top := valuesBySubject(r.read(nameTop10, kind, limit))
	pairs := valuesBySubject(r.read(namePairs, kind, limit))
	ratio := valuesBySubject(r.read(nameDupRatio, kind, limit))
	dupLines := valuesBySubject(r.read(nameDupLines, kind, limit))
	dupClones := valuesBySubject(r.read(nameDupClones, kind, limit))
	rounds := make([]Round, 0, len(trees))
	for _, t := range trees {
		rd := Round{Subject: t.SubjectID, At: t.RecordedAt, Fresh: t.Label == treeFresh,
			Heads: map[string]float64{}, Pairs: pairsNotMeasured}
		if v, ok := top[t.SubjectID]; ok {
			rd.Heads[hotspotsAxis] = v
		}
		if v, ok := pairs[t.SubjectID]; ok {
			rd.Pairs = v
		}
		if v, ok := ratio[t.SubjectID]; ok {
			rd.Heads[duplicationAxis] = v
		}
		rd.Dup = dupCounts(dupLines, dupClones, t.SubjectID)
		addSubjectScores(&rd, r.subject(kind, t.SubjectID))
		rounds = append(rounds, rd)
	}
	return rounds
}

// addSubjectScores sets the axis statuses, the contracts and the imports headline of rd from the
// records of its subject (oldest first, so a later record of the same dimension wins). The imports
// headline is the sum over the contracts; a round without a violations record has none.
func addSubjectScores(rd *Round, scores []report.Score) {
	rd.Statuses = map[string]Status{}
	byName := map[string]int{}
	for _, s := range scores {
		switch {
		case s.Name == nameAxisStatus:
			rd.Statuses[s.Dimension] = Status(s.Label)
		case s.Name == nameImportViolations && s.Value != nil:
			if i, seen := byName[s.Dimension]; seen {
				rd.Contracts[i].Violations = *s.Value
				continue
			}
			byName[s.Dimension] = len(rd.Contracts)
			rd.Contracts = append(rd.Contracts, ContractCount{Name: s.Dimension, Violations: *s.Value})
		}
	}
	if len(rd.Contracts) > 0 {
		rd.Heads[importsAxis] = sumViolations(rd.Contracts)
	}
}

func sumViolations(contracts []ContractCount) float64 {
	total := 0.0
	for _, c := range contracts {
		total += c.Violations
	}
	return total
}

// dupCounts joins the stored lines and clones of one subject; nil when either is missing.
func dupCounts(lines, clones map[string]float64, subject string) *DupCounts {
	l, okL := lines[subject]
	c, okC := clones[subject]
	if !okL || !okC {
		return nil
	}
	return &DupCounts{Lines: l, Clones: c}
}

// valuesBySubject maps each subject to the value of its newest record in the series.
func valuesBySubject(series []report.Score) map[string]float64 {
	out := make(map[string]float64, len(series))
	for _, s := range series {
		if _, seen := out[s.SubjectID]; !seen && s.Value != nil {
			out[s.SubjectID] = *s.Value
		}
	}
	return out
}

// labelsBySubject maps each subject to the label of its newest record in the series.
func labelsBySubject(series []report.Score) map[string]string {
	out := make(map[string]string, len(series))
	for _, s := range series {
		if _, seen := out[s.SubjectID]; !seen {
			out[s.SubjectID] = s.Label
		}
	}
	return out
}

// monthFields sets one field of a Month from the series of its name.
var monthFields = map[string]func(*Month, float64){
	nameMonthMean:   func(m *Month, v float64) { m.Mean = v },
	nameMonthMedian: func(m *Month, v float64) { m.Median = v },
	nameMonthP90:    func(m *Month, v float64) { m.P90 = v },
	nameMonthShare:  func(m *Month, v float64) { m.ShareOver5 = v },
}

// readMonths reads the last limit months with an n record, newest first, with their other values.
func readMonths(r *seriesReader, limit int) []Month {
	var order []string
	byMonth := map[string]*Month{}
	for _, s := range r.read(nameMonthN, telemetry.SubjectPeriod, limit) {
		if _, seen := byMonth[s.SubjectID]; seen || s.Value == nil {
			continue
		}
		byMonth[s.SubjectID] = &Month{Month: s.SubjectID, N: int(*s.Value)}
		order = append(order, s.SubjectID)
	}
	for name, set := range monthFields {
		for month, v := range valuesBySubject(r.read(name, telemetry.SubjectPeriod, limit)) {
			if m, ok := byMonth[month]; ok {
				set(m, v)
			}
		}
	}
	months := make([]Month, 0, len(order))
	for _, m := range order {
		months = append(months, *byMonth[m])
	}
	return months
}

// readCovered reads the months that the last limit covered records name.
func readCovered(r *seriesReader, limit int) map[string]bool {
	covered := map[string]bool{}
	for _, s := range r.read(nameCovered, telemetry.SubjectRun, limit) {
		if s.Value != nil && *s.Value == 1 {
			covered[s.Dimension] = true
		}
	}
	return covered
}
