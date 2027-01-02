package collect

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
	"github.com/CorneeldH/lighthouse/internal/telemetry/transcript"
)

const (
	defaultSource  = "transcript"
	defaultHarness = "claude-code"
	closeAfter     = time.Hour
	outcomeRun     = "run"
	outcomeSess    = "session"
	outcomeSkips   = "skipped"
)

// CloseAfter is how long a session stays still before a pass closes it (sets ended_at). A
// caller that lists sessions by activity looks back this far before its previous pass.
const CloseAfter = closeAfter

// Source is one session's transcript as the collector hands it over: Files for the transcript
// parser, or a Reading a source already made.
type Source struct {
	SessionID, TranscriptPath string
	Files                     []transcript.File
	// Reading, when set, is used as is and Files are not parsed.
	Reading *reading.Reading
	// Name is the source ("transcript" or "agentsview") and Harness the harness ("claude-code",
	// "codex", "opencode"); empty is "transcript" and "claude-code".
	Name, Harness string
	// Unlinked, when set, is the unlinked_reason of the session: it gets no trajectory, no plan
	// and no question events. A run with the same session id still takes the transcript.
	Unlinked string
	// KeepLink keeps the link of an existing session that already has a trajectory; ChainPart is
	// the chain part of the session. Both go to the session record as they are.
	KeepLink  bool
	ChainPart string
	// MTime is the newest mtime of the main and subagent files, or the last activity a source
	// reports; zero for raw bytes without an mtime (the rule for those is in Process).
	MTime time.Time
	// Recorded is the moment before the files were read; it becomes recorded_at.
	Recorded time.Time
}

func (s Source) name() string {
	if s.Name == "" {
		return defaultSource
	}
	return s.Name
}

func (s Source) harness() string {
	if s.Harness == "" {
		return defaultHarness
	}
	return s.Harness
}

// read gives the reading of the source: its own, or the parsed files.
func (s Source) read() (reading.Reading, error) {
	if s.Reading != nil {
		return *s.Reading, nil
	}
	rd, err := transcript.Parse(s.Files)
	if err != nil {
		return reading.Reading{}, fmt.Errorf("parse transcript %s: %w", s.SessionID, err)
	}
	return rd, nil
}

// Options are the repo facts and switches of one collection.
type Options struct {
	Repo, DefaultBranch, PlansDir, RepoDir, StateDir string
	Now                                              func() time.Time
	SinceLast                                        bool
	// DryRun parses and assigns but writes nothing: no transaction and no plan update. The
	// outcome carries the runs the transcript would go to; SessionID stays 0.
	DryRun bool
	// Reviews are the review records (LoadReviews) a run's setup takes its prompt hashes and
	// reviewer switches from; Controller is the [controller] of the repo as profile,
	// spec_review, plan_review and at_round_limit, nil without one. Both apply to runs only.
	Reviews    []Review
	Controller map[string]string
}

// Outcome says what Process did with a transcript: Kind is "run", "session" or "skipped".
type Outcome struct {
	Kind      string
	Reason    string
	SessionID int64
	RunIDs    []int64
}

// runInfo is a runs row with the trajectory it belongs to, when it has one.
type runInfo struct {
	RunRow
	repo  string
	issue int
	// setupAt is the recorded_at of the setups row of the run; zero when there is none.
	setupAt time.Time
}

// Process writes one transcript to the database in one transaction: to the runs that share its
// session id, else to an interactive session. See the design of #375.
func Process(ctx context.Context, db *sql.DB, src Source, opt Options) (Outcome, error) {
	now := time.Now()
	if opt.Now != nil {
		now = opt.Now()
	}
	if src.Recorded.IsZero() {
		src.Recorded = now
	}
	sid := src.SessionID
	runRows, err := runsOf(ctx, db, sid)
	if err != nil {
		return Outcome{}, err
	}
	if reason := skipReason(ctx, db, src, opt, now, runRows); reason != "" {
		return Outcome{Kind: outcomeSkips, Reason: reason}, nil
	}
	rd, err := src.read()
	if err != nil {
		return Outcome{}, err
	}
	started, ended := rd.Bounds()
	// A reading without entries and messages has nothing to store, even with bounds: an adapter
	// falls back on the session's own start time.
	if started.IsZero() || len(rd.Entries)+len(rd.Messages) == 0 {
		return Outcome{Kind: outcomeSkips, Reason: "transcript has no lines"}, nil
	}
	if len(runRows) > 0 {
		return writeRun(ctx, db, src, opt, rd, runRows)
	}
	return writeSession(ctx, db, src, opt, rd, now, ended)
}

// runsOf returns the runs that carry the session id, in start order.
func runsOf(ctx context.Context, db *sql.DB, sid string) ([]runInfo, error) {
	if sid == "" {
		return nil, errors.New("transcript has no session id")
	}
	rows, err := db.QueryContext(ctx, `SELECT r.id, r.started_at, r.ended_at, t.repo, t.issue,
			(SELECT recorded_at FROM setups WHERE run_id = r.id)
		FROM runs r LEFT JOIN trajectories t ON t.id = r.trajectory_id
		WHERE r.session_id = ? ORDER BY r.started_at, r.id`, sid)
	if err != nil {
		return nil, fmt.Errorf("runs of session %s: %w", sid, err)
	}
	defer func() { _ = rows.Close() }()
	var out []runInfo
	for rows.Next() {
		var ri runInfo
		var started string
		var ended, repo, setup sql.NullString
		var issue sql.NullInt64
		if err := rows.Scan(&ri.ID, &started, &ended, &repo, &issue, &setup); err != nil {
			return nil, fmt.Errorf("runs of session %s: %w", sid, err)
		}
		if ri.Started, err = time.Parse(time.RFC3339Nano, started); err != nil {
			return nil, fmt.Errorf("run %d started_at: %w", ri.ID, err)
		}
		if ended.Valid {
			t, err := time.Parse(time.RFC3339Nano, ended.String)
			if err != nil {
				return nil, fmt.Errorf("run %d ended_at: %w", ri.ID, err)
			}
			ri.Ended = &t
		}
		if setup.Valid {
			if ri.setupAt, err = time.Parse(time.RFC3339Nano, setup.String); err != nil {
				return nil, fmt.Errorf("run %d setup recorded_at: %w", ri.ID, err)
			}
		}
		ri.repo, ri.issue = repo.String, int(issue.Int64)
		out = append(out, ri)
	}
	return out, rows.Err()
}

// skipReason is the reason --since-last leaves the transcript alone, or "" to process it.
func skipReason(ctx context.Context, db *sql.DB, src Source, opt Options, now time.Time, runRows []runInfo) string {
	if !opt.SinceLast {
		return ""
	}
	if len(runRows) > 0 {
		return skipRuns(src, runRows)
	}
	if src.MTime.IsZero() {
		return ""
	}
	var recorded string
	var ended sql.NullString
	err := db.QueryRowContext(ctx, `SELECT recorded_at, ended_at FROM sessions WHERE harness = ? AND session_key = ?`,
		src.harness(), src.SessionID).Scan(&recorded, &ended)
	if err != nil {
		return "" // no row yet, or a read error: process, the write reports a real failure
	}
	at, err := time.Parse(time.RFC3339Nano, recorded)
	if err != nil || at.Before(src.MTime) {
		return ""
	}
	if !ended.Valid && now.Sub(src.MTime) >= closeAfter {
		return "" // an open session is revisited once it has been still for an hour
	}
	return "unchanged since the last pass"
}

// skipRuns decides --since-last for the runs of a session. With an mtime, every run needs a
// setups row at or after it. Raw bytes carry no mtime: a run is then settled only when it has
// ended and its setups row was recorded at or after that end.
func skipRuns(src Source, runRows []runInfo) string {
	for _, r := range runRows {
		switch {
		case r.setupAt.IsZero():
			return ""
		case src.MTime.IsZero() && (r.Ended == nil || r.setupAt.Before(*r.Ended)):
			return ""
		case !src.MTime.IsZero() && r.setupAt.Before(src.MTime):
			return ""
		}
	}
	return "unchanged since the last pass"
}

// segment is the stretch of the transcript that one run gets, and the run's own window.
type segment struct {
	run      runInfo
	window   RunWindow
	from, to time.Time // lines with from <= at < to belong to the run; zero is open
}

// assignRuns splits the transcript over the runs that started before its last line. The first
// run takes everything before the second one starts, a later run everything up to the next start;
// a line in a gap, or after an ended run's end, stays with the run that started before it.
func assignRuns(runRows []runInfo, readingEnd time.Time) []segment {
	rows := make([]RunRow, len(runRows))
	byID := map[int64]runInfo{}
	for i, r := range runRows {
		rows[i] = r.RunRow
		byID[r.ID] = r
	}
	ws := Windows(rows, readingEnd)
	segs := make([]segment, len(ws))
	for i, w := range ws {
		s := segment{run: byID[w.RunID], window: w}
		if i > 0 {
			s.from = w.From
		}
		if i+1 < len(ws) {
			s.to = ws[i+1].From
		}
		segs[i] = s
	}
	return segs
}

func writeRun(ctx context.Context, db *sql.DB, src Source, opt Options, rd reading.Reading, runRows []runInfo) (Outcome, error) {
	_, ended := rd.Bounds()
	segs := assignRuns(runRows, ended)
	if len(segs) == 0 {
		return Outcome{Kind: outcomeSkips, Reason: "every run started after the last line of the transcript"}, nil
	}
	obs, err := ReadSidecar(opt.StateDir, src.SessionID)
	if err != nil {
		return Outcome{}, err
	}
	plans, err := plansFor(ctx, db, opt, rd, runTrajectories(runRows))
	if err != nil {
		return Outcome{}, err
	}
	reviews := make([][]Review, len(segs))
	for i, s := range segs {
		if reviews[i], err = reviewsOfRun(ctx, db, s.run, opt.Reviews); err != nil {
			return Outcome{}, err
		}
	}
	out := Outcome{Kind: outcomeRun}
	if opt.DryRun {
		for _, s := range segs {
			out.RunIDs = append(out.RunIDs, s.run.ID)
		}
		return out, nil
	}
	err = telemetry.InTransaction(ctx, db, func(tx *telemetry.Tx) error {
		out.RunIDs = nil
		for i, s := range segs {
			suffix := ""
			if len(runRows) > 1 {
				suffix = fmt.Sprintf(":%d", s.run.ID)
			}
			// Ordering assumption: runs are claimed before the transcript size is measured, so a
			// later pass never moves a model's usage wholly to a later run; a usage row therefore
			// never goes stale in the earlier run.
			w := writing{
				source: src.name(), sid: src.SessionID, suffix: suffix, recorded: src.Recorded, runID: s.run.ID,
				setup: rd.SetupBetween(s.from, s.to), usage: rd.UsageByPartBetween(s.from, s.to),
				skills: rd.SkillUsageBetween(s.from, s.to), obs: PickObservation(obs, s.window), controller: opt.Controller,
			}
			w.promptHashes, w.switches = deploymentOf(reviews[i])
			if err := writeSetupAndUsage(ctx, tx, w); err != nil {
				return err
			}
			out.RunIDs = append(out.RunIDs, s.run.ID)
		}
		return setPlans(ctx, tx, opt.Repo, plans)
	})
	return out, err
}

func writeSession(ctx context.Context, db *sql.DB, src Source, opt Options, rd reading.Reading, now, readingEnd time.Time) (Outcome, error) {
	started, _ := rd.Bounds()
	var endedAt *time.Time
	if !src.MTime.IsZero() && now.Sub(src.MTime) >= closeAfter {
		endedAt = &readingEnd
	}
	obs, err := ReadSidecar(opt.StateDir, src.SessionID)
	if err != nil {
		return Outcome{}, err
	}
	lines := rd.Lines()
	issue := sessionIssue(src, opt, lines)
	plans, err := sessionPlans(ctx, db, opt, rd, issue)
	if err != nil {
		return Outcome{}, err
	}
	out := Outcome{Kind: outcomeSess}
	if opt.DryRun {
		return out, nil
	}
	err = telemetry.InTransaction(ctx, db, func(tx *telemetry.Tx) error {
		keep, err := keepsLink(ctx, tx, src)
		if err != nil {
			return err
		}
		id, _, err := tx.RecordSession(ctx, telemetry.SessionRecord{
			Origin: telemetry.Origin{Source: src.name(), SourceID: src.name() + ":" + src.SessionID, RecordedAt: src.Recorded},
			Repo:   opt.Repo, Harness: src.harness(), SessionKey: src.SessionID, TranscriptPath: src.TranscriptPath,
			DefaultBranch: opt.DefaultBranch, Lines: lines, StartedAt: started, EndedAt: endedAt,
			Unlinked: src.Unlinked, KeepLink: keep, ChainPart: src.ChainPart,
		})
		if err != nil {
			return err
		}
		out.SessionID = id
		w := writing{
			source: src.name(), sid: src.SessionID, recorded: src.Recorded, sessionID: id,
			setup: rd.SetupBetween(time.Time{}, time.Time{}), usage: rd.UsageByPartBetween(time.Time{}, time.Time{}),
			skills: rd.SkillUsageBetween(time.Time{}, time.Time{}), obs: PickObservation(obs, RunWindow{}),
		}
		if err := writeSetupAndUsage(ctx, tx, w); err != nil {
			return err
		}
		if endedAt != nil {
			if err := writeQuestions(ctx, tx, src, opt, rd, id, issue); err != nil {
				return err
			}
		}
		return setPlans(ctx, tx, opt.Repo, plans)
	})
	if errors.Is(err, telemetry.ErrSessionHasFindings) || errors.Is(err, telemetry.ErrSessionHasEvents) {
		// The session keeps its link; the transaction rolled back, so nothing of this pass is stored.
		return Outcome{Kind: outcomeSkips, Reason: "session keeps its trajectory: " + err.Error()}, nil
	}
	return out, err
}

// keepsLink says that the pass keeps the link of an existing session: the source asks for it, or
// it is not OTel and the session already has OTel usage, whose link a later pass must not wipe.
func keepsLink(ctx context.Context, tx *telemetry.Tx, src Source) (bool, error) {
	if src.KeepLink || src.name() == otelSource {
		return src.KeepLink, nil
	}
	return tx.SessionOwnedBySource(ctx, src.harness(), src.SessionID, otelSource)
}

// sessionIssue is the issue a session links to by its lines; 0 for none or an unlinked source.
func sessionIssue(src Source, opt Options, lines []telemetry.Line) int {
	if src.Unlinked != "" {
		return 0
	}
	return telemetry.Link(opt.DefaultBranch, lines).Issue
}

// sessionPlans finds the plan of the session's trajectory; none without an issue.
func sessionPlans(ctx context.Context, db *sql.DB, opt Options, rd reading.Reading, issue int) ([]plan, error) {
	if issue == 0 {
		return nil, nil
	}
	return plansFor(ctx, db, opt, rd, []trajectory{{repo: opt.Repo, issue: issue}})
}

// writeQuestions records the questions and answers of a closed session as trajectory events.
// A session without a trajectory (issue 0) has nothing to attach them to. The ref carries the
// session id because transcripts reuse tool-use ids across sessions.
func writeQuestions(ctx context.Context, tx *telemetry.Tx, src Source, opt Options, rd reading.Reading, sessionRowID int64, issue int) error {
	if issue == 0 {
		return nil
	}
	for _, q := range rd.Questions() {
		ref := src.SessionID + ":" + q.ToolUseID
		ev := telemetry.EventRecord{
			Origin: telemetry.Origin{Source: src.name(), SourceID: src.name() + ":" + ref + ":question", RecordedAt: src.Recorded},
			Repo:   opt.Repo, Issue: issue, SessionID: sessionRowID, Kind: telemetry.EventQuestion, Ref: ref, At: q.Asked,
		}
		if _, _, err := tx.RecordEvent(ctx, ev); err != nil {
			return err
		}
		if q.Answered == nil {
			continue
		}
		ev.SourceID, ev.Kind, ev.At = src.name()+":"+ref+":answer", telemetry.EventAnswer, *q.Answered
		if _, _, err := tx.RecordEvent(ctx, ev); err != nil {
			return err
		}
	}
	return nil
}

// writing is what one run or session gets written: its setup, usage per model and chain part, and the
// observation of the versions. Exactly one of runID and sessionID is set.
type writing struct {
	source    string // the source name, also the prefix of every source_id
	sid       string
	suffix    string // ":<run id>" when the transcript is divided over runs
	recorded  time.Time
	runID     int64
	sessionID int64
	setup     reading.Setup
	usage     map[reading.UsageKey]reading.ModelUsage
	skills    map[reading.SkillKey]reading.ModelUsage
	obs       *Observation
	// Of a run only: see Options.Reviews and Options.Controller.
	promptHashes, controller map[string]string
	switches                 []telemetry.SetupSwitch
}

// otelSource is the source name of the OTel pass: the source that owns the usage of a session or
// run it has events of.
const otelSource = "otel"

// writeSetupAndUsage is the part the run path and the session path share. One source owns the
// usage of an owner: OTel wins, so an owner with OTel usage gets no usage of another source, and
// an OTel pass first removes the usage of the others. The setup stays a single row: the first
// source that writes one owns it and refreshes it on later passes; another source leaves it alone.
// Skill usage has its own rule, see writeSkillUsage.
func writeSetupAndUsage(ctx context.Context, tx *telemetry.Tx, w writing) error {
	setup, usage, err := w.decide(ctx, tx)
	if err != nil {
		return err
	}
	if setup {
		if err := writeSetup(ctx, tx, w); err != nil {
			return err
		}
	}
	if err := writeSkillUsage(ctx, tx, w); err != nil {
		return err
	}
	if !usage {
		return nil
	}
	return writeUsage(ctx, tx, w)
}

// decide says what the source writes for the owner: its setup when the owner has none or the
// setup is its own, and its usage. An OTel pass claims the usage of the owner; any other source
// leaves the usage of an owner that OTel owns alone.
func (w writing) decide(ctx context.Context, tx *telemetry.Tx) (setup, usage bool, err error) {
	setupSrc, err := tx.SetupSource(ctx, w.runID, w.sessionID)
	if err != nil {
		return false, false, err
	}
	setup = setupSrc == "" || setupSrc == w.source
	if w.source == otelSource {
		return setup, true, tx.ClaimOwner(ctx, w.runID, w.sessionID, otelSource)
	}
	owned, err := tx.OwnedBySource(ctx, w.runID, w.sessionID, otelSource)
	if err != nil {
		return false, false, err
	}
	return setup, !owned, nil
}

func writeSetup(ctx context.Context, tx *telemetry.Tx, w writing) error {
	rec := telemetry.SetupRecord{
		Origin: telemetry.Origin{Source: w.source, SourceID: w.source + ":" + w.sid + w.suffix, RecordedAt: w.recorded},
		RunID:  w.runID, SessionID: w.sessionID,
		Model: w.setup.Model, Effort: w.setup.Effort, Harness: w.setup.Harness, HarnessVersion: w.setup.HarnessVersion,
		SuperpowersVersion: w.setup.SuperpowersVersion, SkillsHash: w.setup.SkillsHash, Lane: w.setup.Lane,
		PromptHashes: w.promptHashes, ControllerSettings: w.controller, Switches: w.switches,
	}
	if w.obs != nil {
		rec.LighthouseVersion, rec.PackVersion = nonEmpty(w.obs.LighthouseVersion), nonEmpty(w.obs.PackVersion)
	}
	_, _, err := tx.RecordSetup(ctx, rec)
	return err
}

// writeUsage writes one row per (model, chain part) and then removes the rows of the source that
// this pass did not write: a part whose messages a later window moved elsewhere. A pass without
// usage removes nothing.
func writeUsage(ctx context.Context, tx *telemetry.Tx, w writing) error {
	keys := make([]reading.UsageKey, 0, len(w.usage))
	for k := range w.usage {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return usageKeyLess(keys[i], keys[j]) })
	kept := make([]int64, 0, len(keys))
	for _, k := range keys {
		id, _, err := tx.RecordUsage(ctx, w.usageRecord(k))
		if err != nil {
			return err
		}
		kept = append(kept, id)
	}
	if len(kept) == 0 {
		return nil
	}
	return tx.PruneUsage(ctx, w.runID, w.sessionID, w.source, kept)
}

// writeSkillUsage writes one row per (model, skill) and prunes like writeUsage. Only the
// transcript source writes them, also for an owner whose usage OTel has: it is the one source that
// marks skills. Another source knows only the rest, which would overwrite the transcript's rest
// row and stand next to its skill rows, so those tokens would count twice.
func writeSkillUsage(ctx context.Context, tx *telemetry.Tx, w writing) error {
	if w.source != defaultSource {
		return nil
	}
	keys := make([]reading.SkillKey, 0, len(w.skills))
	for k := range w.skills {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return skillKeyLess(keys[i], keys[j]) })
	kept := make([]int64, 0, len(keys))
	for _, k := range keys {
		id, _, err := tx.RecordSkillUsage(ctx, w.skillUsageRecord(k))
		if err != nil {
			return err
		}
		kept = append(kept, id)
	}
	if len(kept) == 0 {
		return nil
	}
	return tx.PruneSkillUsage(ctx, w.runID, w.sessionID, w.source, kept)
}

func skillKeyLess(a, b reading.SkillKey) bool {
	if a.Model != b.Model {
		return a.Model < b.Model
	}
	return a.Skill < b.Skill
}

// skillUsageRecord is the skill usage row of key k.
func (w writing) skillUsageRecord(k reading.SkillKey) telemetry.SkillUsageRecord {
	id := w.source + ":" + w.sid + ":" + k.Model + ":skill:" + k.Skill
	return telemetry.SkillUsageRecord{UsageRecord: w.record(id, k.Model, w.skills[k]), Skill: k.Skill}
}

func usageKeyLess(a, b reading.UsageKey) bool {
	if a.Model != b.Model {
		return a.Model < b.Model
	}
	return a.ChainPart < b.ChainPart
}

// usageRecord is the row of key k. The source id of the empty part is the one from before chain
// parts existed, so a stored row keeps its id; a part adds ":<part>" after the model.
func (w writing) usageRecord(k reading.UsageKey) telemetry.UsageRecord {
	id := w.source + ":" + w.sid + ":" + k.Model
	if k.ChainPart != "" {
		id += ":" + k.ChainPart
	}
	ur := w.record(id, k.Model, w.usage[k])
	ur.ChainPart = k.ChainPart
	return ur
}

// record is the usage u of model under source id id (before the run suffix).
func (w writing) record(id, model string, u reading.ModelUsage) telemetry.UsageRecord {
	ur := telemetry.UsageRecord{
		Origin: telemetry.Origin{Source: w.source, SourceID: id + w.suffix, RecordedAt: w.recorded},
		RunID:  w.runID, SessionID: w.sessionID, Model: model,
		InputTokens: u.Tokens.Input, OutputTokens: u.Tokens.Output,
		CacheReadTokens: u.Tokens.CacheRead, CacheWriteTokens: u.Tokens.CacheWrite(),
		Cost: u.Cost,
	}
	if u.Cost != nil {
		ur.CostKind = u.CostKind
	}
	return ur
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// trajectory names the issue trajectory a plan belongs to.
type trajectory struct {
	repo  string
	issue int
}

// plan is the plan found for one trajectory; file is nil when there is none.
type plan struct {
	trajectory
	file *planFile
}

// runTrajectories lists the distinct trajectories of the runs; a run without one has no plan.
func runTrajectories(runRows []runInfo) []trajectory {
	var out []trajectory
	seen := map[trajectory]bool{}
	for _, r := range runRows {
		t := trajectory{r.repo, r.issue}
		if r.issue == 0 || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// plansFor finds the plan of each trajectory (planFor of the design), before the transaction
// opens. A plan the transcript itself wrote always counts. The name fallback only applies to a
// trajectory without a plan_path: a plan another transcript of the trajectory wrote stays, so the
// result does not depend on the order the transcripts are collected in. A trajectory that has a
// plan and for which this transcript found none is left alone.
func plansFor(ctx context.Context, db *sql.DB, opt Options, rd reading.Reading, ts []trajectory) ([]plan, error) {
	var out []plan
	written := rd.WrittenFiles()
	for _, t := range ts {
		f, err := findWrittenPlan(ctx, opt, written, t)
		if err != nil {
			return nil, err
		}
		if f == nil {
			has, err := hasPlan(ctx, db, t)
			if err != nil {
				return nil, err
			}
			if has {
				continue
			}
			if f, err = findNamedPlan(ctx, opt, t.issue); err != nil {
				return nil, err
			}
		}
		out = append(out, plan{trajectory: t, file: f})
	}
	return out, nil
}

// hasPlan reports whether the trajectory already has a plan_path. A trajectory that does not
// exist yet has none.
func hasPlan(ctx context.Context, db *sql.DB, t trajectory) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT count(*) FROM trajectories WHERE repo = ? COLLATE NOCASE AND issue = ?
		AND plan_path IS NOT NULL`, t.repo, t.issue).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("plan of %s#%d: %w", t.repo, t.issue, err)
	}
	return n > 0, nil
}

func setPlans(ctx context.Context, tx *telemetry.Tx, repo string, plans []plan) error {
	for _, p := range plans {
		var tasks *int
		path := ""
		if p.file != nil {
			n := telemetry.CountPlanTasks(p.file.Text)
			tasks, path = &n, p.file.Rel
		}
		if err := tx.SetPlan(ctx, p.repo, p.issue, tasks, path); err != nil {
			return err
		}
	}
	return nil
}
