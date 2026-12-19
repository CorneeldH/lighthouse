package review

// This file indexes review records into the telemetry database. Only paths,
// sums, names, severities and decisions go in; the record stays a file.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// reasonUnreadable starts the skip reason of a record that cannot be read or parsed.
const reasonUnreadable = "unreadable record: "

// linkedByRecord is the linked_by of a finding whose record carries its trajectory.
const linkedByRecord = "record"

// reviewDir is the directory of the records of kind in dataRoot.
func reviewDir(dataRoot, kind string) string { return filepath.Join(dataRoot, kind+"-review") }

// chainPrefixOf is the source-id prefix of the chain of kind.
func chainPrefixOf(kind, chain string) string { return kind + "/" + chain + "/" }

// IndexSource is the telemetry source of findings indexed from review records.
const IndexSource = "plan-review-record"

// FindingDecision translates a plan or spec record decision into a
// findings.decision value; no decision (or an unknown one) is "".
func FindingDecision(recordDecision string) string {
	switch recordDecision {
	case "accept", "spec", "minor_yes":
		return "adopted"
	case "reject", "minor_no":
		return "rejected"
	case "accepted_open", "defer":
		return "left_open"
	}
	return ""
}

// Skip is a record that was not indexed, with the reason.
type Skip struct{ Path, Reason string }

// IndexResult counts what one IndexRecords run did.
type IndexResult struct {
	New, Updated, Unchanged, Removed int
	// Runs counts the review_runs rows written new or updated.
	Runs    int
	Skipped []Skip
}

// IndexOptions says which route runs the index. WriteRoute is true right after a record is
// written (indexAfterWrite): an unlinked run row whose record did not change then keeps its
// stored reason, so the write route costs no git calls for old records.
type IndexOptions struct{ WriteRoute bool }

// IndexRecords walks <dataRoot>/{plan,spec,roborev}-review/<chain>/ and indexes the
// findings of the newest attempt of each chain. An attempt that is only
// staged (no record.json) counts as not succeeded: the findings of older
// attempts of that chain are removed and none are added. A record without trajectory is
// derived through repos (see derive); with nil repos nothing is derived and a stored link stays.
func IndexRecords(ctx context.Context, db *sql.DB, dataRoot string, _ func() time.Time, repos []ServedRepo, opts IndexOptions) (IndexResult, error) {
	var res IndexResult
	for _, kind := range []string{"plan", "spec"} {
		chains, err := os.ReadDir(reviewDir(dataRoot, kind))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			res.Skipped = append(res.Skipped, Skip{Path: reviewDir(dataRoot, kind), Reason: "unreadable directory: " + err.Error()})
			continue
		}
		for _, c := range chains {
			if !c.IsDir() {
				continue
			}
			if err := indexChain(ctx, db, dataRoot, kind, c.Name(), repos, opts, &res); err != nil {
				return res, err
			}
		}
	}
	return res, indexRoborev(ctx, db, dataRoot, &res)
}

// newestAttempt returns the greatest attempt name in chainDir and whether it
// has a finished (non-staging) directory.
func newestAttempt(chainDir string) (attempt string, finished bool, err error) {
	entries, err := os.ReadDir(chainDir)
	if err != nil {
		return "", false, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name, staging := e.Name(), false
		if strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".tmp") {
			name, staging = strings.TrimSuffix(strings.TrimPrefix(name, "."), ".tmp"), true
		}
		switch {
		case name > attempt:
			attempt, finished = name, !staging
		case name == attempt && !staging:
			finished = true
		}
	}
	return attempt, finished, nil
}

// reviewersOf derives who reviewed round 1 from the record's real composition: a fallback ran Opus
// alone (a Codex failure, or variant:…=opus recorded as fallback); a paired round 1 ran Codex and
// Opus; any other Codex round ran Codex alone (the agents skill, an Opus side that failed, or
// variant:…=codex that skipped it). A record without review_mode has no reviewers.
func reviewersOf(mode string, paired bool) []string {
	switch {
	case mode == "":
		return nil
	case mode == "fallback":
		return []string{"opus"}
	case paired:
		return []string{"codex", "opus"}
	}
	return []string{"codex"}
}

// unlinkedRepo is the repo of a review run that belongs to no trajectory:
// the row stores no repo, but RecordReviewRun wants a non-empty one.
const unlinkedRepo = "-"

// deleteChain removes, in one transaction, the rows of the chain outside keep
// ("" removes them all). Only findings count in Removed.
func deleteChain(ctx context.Context, db *sql.DB, chainPrefix, keep string, res *IndexResult) error {
	var removed int64
	err := telemetry.InTransaction(ctx, db, func(tx *telemetry.Tx) error {
		var err error
		removed, _, err = tx.DeleteChain(ctx, IndexSource, chainPrefix, keep)
		return err
	})
	if err == nil {
		res.Removed += int(removed)
	}
	return err
}

// NewestRecordPath returns the path of the record.json of the newest attempt of the chain in
// chainDir. ok is false when the chain has no attempt or its newest attempt is only staged (a
// `.<name>.tmp` directory): older attempts never stand in for it. The file itself is not read, so
// it may still be missing; the caller sees that on reading.
func NewestRecordPath(chainDir string) (path string, ok bool, err error) {
	attempt, finished, err := newestAttempt(chainDir)
	if err != nil || attempt == "" || !finished {
		return "", false, err
	}
	return filepath.Join(chainDir, attempt, "record.json"), true, nil
}

// gitShow returns the content of path at rev in the clone in dir. A var so that tests can replace
// the git call; a missing clone, ref or path is ok false, not an error.
var gitShow = func(dir, rev, path string) (string, bool) {
	out, err := Git(dir, "show", rev+":"+path)
	return string(out), err == nil
}

// planFile reads a plan as recorded: at finalSHA in the clone in dir, else on origin/<default
// branch> (main when empty). A var so that tests can replace it. No clone, no commit and no path
// is ok false: the plan size is then simply not filled.
var planFile = func(dir, finalSHA, defaultBranch, path string) (string, bool) {
	if dir == "" || path == "" {
		return "", false
	}
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	for _, rev := range []string{finalSHA, "origin/" + defaultBranch} {
		if rev == "" {
			continue
		}
		if text, ok := gitShow(dir, rev, path); ok {
			return text, true
		}
	}
	return "", false
}

func indexChain(ctx context.Context, db *sql.DB, dataRoot, kind, chain string, repos []ServedRepo, opts IndexOptions, res *IndexResult) error {
	chainDir := filepath.Join(reviewDir(dataRoot, kind), chain)
	chainPrefix := chainPrefixOf(kind, chain)
	// Data and read errors of one chain are skips, so that one bad chain does not
	// stop the others; only database errors are returned.
	recordPath, keep, data, ok := chainRecord(chainDir, chainPrefix, res)
	if !ok {
		return nil
	}
	if keep == "" {
		return deleteChain(ctx, db, chainPrefix, "", res)
	}
	doc, at, reason := parseChainRecord(data)
	if reason != "" {
		res.Skipped = append(res.Skipped, Skip{Path: recordPath, Reason: reason})
		return deleteChain(ctx, db, chainPrefix, keep, res)
	}
	w := chainWrite{
		kind: kind, chainPrefix: chainPrefix, keep: keep, recordPath: recordPath,
		runID: keep + "record.json", sum: Sum(data), at: at, doc: doc,
	}
	if err := w.link(ctx, db, repos, opts, res); err != nil {
		return err
	}
	if err := w.pendingFindings(ctx, db); err != nil {
		return err
	}
	var removed int64
	err := telemetry.InTransaction(ctx, db, func(tx *telemetry.Tx) error {
		var err error
		removed, err = w.write(ctx, tx)
		return err
	})
	if err != nil {
		return err // rolled back: nothing counts
	}
	w.count(res, removed)
	return nil
}

// chainRecord finds the record of the newest attempt of the chain in chainDir and reads it. keep
// is the source-id prefix of that attempt, empty when the chain has no record to keep (no
// attempt, only a staged one, or no record.json). ok is false when the chain or the record is
// unreadable: that is a skip in res and the chain is left as it is.
func chainRecord(chainDir, chainPrefix string, res *IndexResult) (recordPath, keep string, data []byte, ok bool) {
	recordPath, found, err := NewestRecordPath(chainDir)
	if err != nil {
		res.Skipped = append(res.Skipped, Skip{Path: chainDir, Reason: "unreadable chain: " + err.Error()})
		return "", "", nil, false
	}
	if !found {
		return recordPath, "", nil, true
	}
	data, err = os.ReadFile(recordPath)
	if err == nil {
		return recordPath, chainPrefix + filepath.Base(filepath.Dir(recordPath)) + "/", data, true
	}
	if !errors.Is(err, fs.ErrNotExist) {
		res.Skipped = append(res.Skipped, Skip{Path: recordPath, Reason: reasonUnreadable + err.Error()})
		return "", "", nil, false
	}
	return recordPath, "", data, true
}

// indexDoc is what the indexer reads from a record.json.
type indexDoc struct {
	SchemaVersion int    `json:"schema_version"`
	ChainKey      string `json:"chain_key"`
	ReviewedSHA   string `json:"reviewed_sha"`
	FinalSHA      string `json:"final_sha"`
	Plan          string `json:"plan"`
	Spec          string `json:"spec"`
	IssueSpec     *struct {
		Issue int `json:"issue"`
	} `json:"issue_spec"`
	Trajectory *Trajectory `json:"trajectory"`
	Findings   []struct {
		ID       string  `json:"finding_id"`
		Severity string  `json:"severity"`
		Decision *string `json:"decision"`
		Source   string  `json:"source"`
		SevBySrc struct {
			Codex    string `json:"codex"`
			Fallback string `json:"fallback"`
		} `json:"severity_by_source"`
	} `json:"findings"`
	Outcome           string `json:"outcome"`
	WrittenAt         string `json:"written_at"`
	ReviewMode        string `json:"review_mode"`
	Paired            bool   `json:"paired"`
	Assignment        string `json:"assignment"`
	AssignmentApplied *bool  `json:"assignment_applied"`
}

// parseChainRecord parses a record and its written_at; reason is why the record cannot be
// indexed (unparsable, a bad or zero written_at, a bad assignment), empty when it can.
func parseChainRecord(data []byte) (doc indexDoc, at time.Time, reason string) {
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, at, reasonUnreadable + err.Error()
	}
	at, err := time.Parse(time.RFC3339, doc.WrittenAt)
	if err == nil && at.IsZero() {
		err = errors.New("the zero time " + doc.WrittenAt)
	}
	if err != nil {
		return doc, at, "bad written_at: " + err.Error()
	}
	if doc.Assignment != "" && doc.Assignment != "standard" {
		if _, _, ok := repoconfig.ParseAssignment(doc.Assignment); !ok {
			return doc, at, fmt.Sprintf("bad assignment %q: want standard or variant:<component>=<choice>", doc.Assignment)
		}
	}
	return doc, at, ""
}

// deriveInput is what derive reads from the record of the review of kind.
func (doc *indexDoc) deriveInput(kind string) deriveInput {
	in := deriveInput{Kind: kind, ChainKey: doc.ChainKey, ReviewedSHA: doc.ReviewedSHA, DocPath: doc.Plan}
	if kind == "spec" {
		in.DocPath = doc.Spec
	}
	if doc.IssueSpec != nil {
		in.IssueSpec = &doc.IssueSpec.Issue
	}
	return in
}

// pendingFinding is a finding of the record that is new or changed.
type pendingFinding struct {
	sourceID, id, severity, decision string
	reviewer, sevCodex, sevFallback  string
	found                            bool
}

// chainWrite is the indexing of the record of one chain: what is read before the transaction,
// written in it, and counted after it.
type chainWrite struct {
	kind, chainPrefix, keep, recordPath, runID, sum string
	at                                              time.Time
	doc                                             indexDoc

	d          Derivation
	linked     bool
	repo       string
	issue      int
	tid        int64
	runCurrent bool
	// Findings of an unlinked record are not written; the run row counts them anyway.
	todo      []pendingFinding
	unchanged int
}

// link decides the trajectory of the record (a skip in res when it has none) and whether the
// stored review run is still current.
func (w *chainWrite) link(ctx context.Context, db *sql.DB, repos []ServedRepo, opts IndexOptions, res *IndexResult) error {
	stored, runFound, err := telemetry.ReviewRunLink(ctx, db, IndexSource, w.runID)
	if err != nil {
		return err
	}
	w.d = linkOf(w.doc.Trajectory, w.doc.deriveInput(w.kind), stored, runFound, runFound && stored.Sum == w.sum, repos, opts)
	w.linked = w.d.Reason == ""
	w.repo, w.issue = unlinkedRepo, 0
	if w.linked {
		w.repo, w.issue = w.d.Trajectory.Repo, w.d.Trajectory.Issue
		if w.tid, _, err = telemetry.FindTrajectoryID(ctx, db, w.repo, w.issue); err != nil {
			return err
		}
	} else {
		res.Skipped = append(res.Skipped, Skip{Path: w.recordPath, Reason: fmt.Sprintf("no trajectory in the record (schema %d): not linked to a repo and issue (%s)", w.doc.SchemaVersion, w.d.Reason)})
	}
	w.runCurrent = runFound && stored.Sum == w.sum && stored.LinkedBy == w.d.LinkedBy
	if w.linked {
		w.runCurrent = w.runCurrent && w.tid != 0 && stored.TrajectoryID == w.tid
	} else {
		w.runCurrent = w.runCurrent && stored.TrajectoryID == 0 && stored.Reason == w.d.Reason
	}
	return nil
}

// pendingFindings collects the findings of a linked record that are new or changed, and counts
// those that are unchanged.
func (w *chainWrite) pendingFindings(ctx context.Context, db *sql.DB) error {
	if !w.linked {
		return nil
	}
	for _, f := range w.doc.Findings {
		sourceID := w.keep + f.ID
		old, found, err := telemetry.FindingLink(ctx, db, IndexSource, sourceID)
		if err != nil {
			return err
		}
		if found && old.Sum == w.sum && w.tid != 0 && old.TrajectoryID == w.tid && old.LinkedBy == w.d.LinkedBy {
			w.unchanged++
			continue
		}
		decision := ""
		if f.Decision != nil {
			decision = FindingDecision(*f.Decision)
		}
		reviewer := ""
		if f.Source == "codex" || f.Source == "fallback" || f.Source == "both" {
			reviewer = f.Source
		}
		w.todo = append(w.todo, pendingFinding{sourceID, f.ID, f.Severity, decision, reviewer, f.SevBySrc.Codex, f.SevBySrc.Fallback, found})
	}
	return nil
}

// write writes the chain in tx: it removes the rows of older attempts (and the findings of an
// unlinked record), records the run unless current, fills the plan size and records the
// pending findings. removed is the number of findings removed.
func (w *chainWrite) write(ctx context.Context, tx *telemetry.Tx) (removed int64, err error) {
	if removed, _, err = tx.DeleteChain(ctx, IndexSource, w.chainPrefix, w.keep); err != nil {
		return removed, err
	}
	// A finding cannot exist without a trajectory, and an old link left standing repeats the
	// relink bug; only no_repos derived nothing and leaves them.
	if !w.linked && w.d.Reason != "no_repos" {
		n, err := tx.DeleteFindingsOf(ctx, IndexSource, w.keep)
		if err != nil {
			return removed, err
		}
		removed += n
	}
	if !w.runCurrent {
		if err := w.recordRun(ctx, tx); err != nil {
			return removed, err
		}
	}
	if w.linked && w.d.ran && w.d.LinkedBy != linkedByRecord && w.kind == "plan" {
		if err := fillPlan(ctx, tx, w.d, filepath.Dir(w.recordPath), w.doc.FinalSHA, w.doc.Plan); err != nil {
			return removed, err
		}
	}
	for _, f := range w.todo {
		if _, _, err := tx.RecordFinding(ctx, telemetry.FindingRecord{
			Origin: telemetry.Origin{Source: IndexSource, SourceID: f.sourceID, RecordedAt: w.at},
			Repo:   w.repo, Issue: w.issue,
			Component: w.kind + "_review", FindingKey: f.id, Severity: f.severity, Decision: f.decision,
			RecordPath: w.recordPath, RecordSum: w.sum,
			ReviewerSource: f.reviewer, SeverityCodex: f.sevCodex, SeverityFallback: f.sevFallback,
			LinkedBy: w.d.LinkedBy,
		}); err != nil {
			return removed, err
		}
	}
	return removed, nil
}

// recordRun records the review run of the record in tx.
func (w *chainWrite) recordRun(ctx context.Context, tx *telemetry.Tx) error {
	doc := &w.doc
	_, _, err := tx.RecordReviewRun(ctx, telemetry.ReviewRunRecord{
		Origin: telemetry.Origin{Source: IndexSource, SourceID: w.runID, RecordedAt: w.at},
		Repo:   w.repo, Issue: w.issue, Component: w.kind + "_review",
		RecordPath: w.recordPath, RecordSum: w.sum, RanAt: w.at,
		Outcome: doc.Outcome, FindingCount: len(doc.Findings),
		ReviewMode: doc.ReviewMode, Reviewers: reviewersOf(doc.ReviewMode, doc.Paired),
		Assignment: doc.Assignment, AssignmentApplied: doc.AssignmentApplied,
		LinkedBy: w.d.LinkedBy, UnlinkedReason: w.d.Reason,
	})
	return err
}

// count adds the written chain to res, after the transaction committed.
func (w *chainWrite) count(res *IndexResult, removed int64) {
	res.Removed += int(removed)
	if !w.runCurrent {
		res.Runs++
	}
	res.Unchanged += w.unchanged
	for _, f := range w.todo {
		if f.found {
			res.Updated++
		} else {
			res.New++
		}
	}
}

// linkOf decides the trajectory of a record, or the reason it has none, following the cost rules
// of the spec of #574 (section 2): a trajectory field is "record"; a linked row with linked_by and
// the same hash keeps its link; without served repos nothing is derived and no stored link is
// lowered; the write route keeps the stored reason of an unchanged unlinked row (except
// no_trajectory and no_repos); everything else is derived from in. found says there is a stored
// row; sameHash that it has the record's current sum.
func linkOf(field *Trajectory, in deriveInput, stored telemetry.RunLink, found, sameHash bool, repos []ServedRepo, opts IndexOptions) Derivation {
	storedLinked := found && stored.TrajectoryID != 0
	keepStored := Derivation{Trajectory: Trajectory{Repo: stored.Repo, Issue: stored.Issue}, LinkedBy: stored.LinkedBy}
	switch {
	case field != nil && field.Repo != "" && field.Issue >= 1:
		return Derivation{Trajectory: Trajectory{Repo: field.Repo, Issue: field.Issue}, LinkedBy: linkedByRecord}
	case storedLinked && sameHash && stored.LinkedBy != "":
		return keepStored
	case len(repos) == 0:
		return linkWithoutRepos(stored, storedLinked, sameHash, keepStored)
	case opts.WriteRoute && sameHash && !storedLinked && stored.Reason != "" &&
		stored.Reason != "no_trajectory" && stored.Reason != "no_repos":
		return Derivation{Reason: stored.Reason}
	}
	d := derive(in, repos)
	d.ran = true
	return d
}

// linkWithoutRepos is linkOf without served repos, where nothing is derived: a stored link stays
// (keepStored), a stored reason of the same hash stays (except no_trajectory), else no_repos.
func linkWithoutRepos(stored telemetry.RunLink, storedLinked, sameHash bool, keepStored Derivation) Derivation {
	switch {
	case storedLinked:
		return keepStored
	case sameHash && stored.Reason != "" && stored.Reason != "no_trajectory":
		return Derivation{Reason: stored.Reason}
	}
	return Derivation{Reason: "no_repos"}
}

// recordCopy reads the plan that Write copied next to record.json (a plan that was a work file
// is in no commit); ok is false without such a copy.
func recordCopy(recordDir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(recordDir, "plan.md"))
	return string(data), err == nil
}

// fillPlan sets plan_tasks and plan_path of the trajectory d links to, from the plan as recorded,
// (the copy next to the record first, else git) when the trajectory has no plan size yet: a size from `telemetry collect` is never overwritten.
// A plan that cannot be read fills nothing.
func fillPlan(ctx context.Context, tx *telemetry.Tx, d Derivation, recordDir, finalSHA, plan string) error {
	hasTasks, found, err := tx.TrajectoryPlan(ctx, d.Trajectory.Repo, d.Trajectory.Issue)
	if err != nil || hasTasks || !found {
		return err
	}
	text, ok := recordCopy(recordDir)
	if !ok {
		text, ok = planFile(d.Repo.Dir, finalSHA, d.Repo.DefaultBranch, plan)
	}
	if !ok {
		return nil
	}
	n := telemetry.CountPlanTasks(text)
	return tx.SetPlan(ctx, d.Trajectory.Repo, d.Trajectory.Issue, &n, plan)
}

// roborevKind is the record kind (directory prefix) of a roborev review record.
const roborevKind = "roborev"

// roborevDoc is what the indexer reads from the record.json of a roborev review. Its chain_key is
// an object, unlike the string of a plan or spec record, so it has its own shape.
type roborevDoc struct {
	SchemaVersion int              `json:"schema_version"`
	Trajectory    *Trajectory      `json:"trajectory"`
	WrittenAt     string           `json:"written_at"`
	Findings      []roborevFinding `json:"findings"`
}

// roborevFinding is one finding of a roborev record.
type roborevFinding struct {
	ID       string `json:"finding_id"`
	Severity string `json:"severity"`
	Decision string `json:"decision"`
}

// roborevDecisions are the decisions a roborev record may carry.
var roborevDecisions = map[string]bool{"adopted": true, "rejected": true, "left_open": true}

// indexRoborev walks <dataRoot>/roborev-review/<chain>/. Same as for plan and spec, the newest
// attempt of a chain counts, and a chain that is only staged loses its findings.
func indexRoborev(ctx context.Context, db *sql.DB, dataRoot string, res *IndexResult) error {
	dir := reviewDir(dataRoot, roborevKind)
	chains, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		res.Skipped = append(res.Skipped, Skip{Path: dir, Reason: "unreadable directory: " + err.Error()})
		return nil
	}
	for _, c := range chains {
		if !c.IsDir() {
			continue
		}
		if err := indexRoborevChain(ctx, db, filepath.Join(dir, c.Name()), chainPrefixOf(roborevKind, c.Name()), res); err != nil {
			return err
		}
	}
	return nil
}

// roborevComponent and roborevReviewer are the findings columns of a roborev finding.
const (
	roborevComponent = "pr_review"
	roborevReviewer  = "roborev"
	roborevLinkedBy  = linkedByRecord
)

// parseRoborevRecord parses and validates a roborev record; reason is why it cannot be indexed,
// empty when it can. A bad record is a skip, never a database error.
func parseRoborevRecord(data []byte) (doc roborevDoc, at time.Time, reason string) {
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, at, reasonUnreadable + err.Error()
	}
	at, err := time.Parse(time.RFC3339, doc.WrittenAt)
	if err != nil {
		return doc, at, "bad written_at: " + err.Error()
	}
	if doc.Trajectory == nil || doc.Trajectory.Repo == "" || doc.Trajectory.Issue < 1 {
		return doc, at, fmt.Sprintf("no trajectory in the record (schema %d)", doc.SchemaVersion)
	}
	return doc, at, roborevFindingsReason(doc.Findings)
}

// roborevFindingsReason is why the findings of a roborev record are bad (an empty or repeated
// finding_id, a decision outside adopted, rejected and left_open), empty when they are good.
func roborevFindingsReason(findings []roborevFinding) string {
	seen := map[string]bool{}
	for _, f := range findings {
		switch {
		case f.ID == "":
			return "finding without finding_id"
		case seen[f.ID]:
			return fmt.Sprintf("duplicate finding_id %q", f.ID)
		case !roborevDecisions[f.Decision]:
			return fmt.Sprintf("finding %q has bad decision %q: want adopted, rejected or left_open", f.ID, f.Decision)
		}
		seen[f.ID] = true
	}
	return ""
}

// roborevPending is a finding of a roborev record that is new or changed.
type roborevPending struct {
	sourceID, id, severity, decision string
	found                            bool
}

// roborevUnchanged says whether the stored finding link is the one this record would write.
func roborevUnchanged(old telemetry.FindingLinkRow, sum string, tid int64) bool {
	return old.Sum == sum && tid != 0 && old.TrajectoryID == tid && old.LinkedBy == roborevLinkedBy
}

// roborevTodo lists the findings of doc that are new or changed, and counts the unchanged ones.
func roborevTodo(ctx context.Context, db *sql.DB, doc *roborevDoc, keep, sum string, res *IndexResult) ([]roborevPending, error) {
	tid, _, err := telemetry.FindTrajectoryID(ctx, db, doc.Trajectory.Repo, doc.Trajectory.Issue)
	if err != nil {
		return nil, err
	}
	var todo []roborevPending
	for _, f := range doc.Findings {
		sourceID := keep + f.ID
		old, found, err := telemetry.FindingLink(ctx, db, IndexSource, sourceID)
		if err != nil {
			return nil, err
		}
		if found && roborevUnchanged(old, sum, tid) {
			res.Unchanged++
			continue
		}
		todo = append(todo, roborevPending{sourceID, f.ID, f.Severity, f.Decision, found})
	}
	return todo, nil
}

// writeRoborev replaces the chain rows outside keep and records todo in one transaction; it
// returns the number of findings removed.
func writeRoborev(ctx context.Context, db *sql.DB, doc *roborevDoc, at time.Time, chainPrefix, keep, recordPath, sum string, todo []roborevPending) (removed int64, err error) {
	err = telemetry.InTransaction(ctx, db, func(tx *telemetry.Tx) error {
		var err error
		if removed, _, err = tx.DeleteChain(ctx, IndexSource, chainPrefix, keep); err != nil {
			return err
		}
		for _, f := range todo {
			if _, _, err := tx.RecordFinding(ctx, telemetry.FindingRecord{
				Origin: telemetry.Origin{Source: IndexSource, SourceID: f.sourceID, RecordedAt: at},
				Repo:   doc.Trajectory.Repo, Issue: doc.Trajectory.Issue,
				Component: roborevComponent, FindingKey: f.id, Severity: f.severity, Decision: f.decision,
				RecordPath: recordPath, RecordSum: sum, ReviewerSource: roborevReviewer, LinkedBy: roborevLinkedBy,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	return removed, err
}

// indexRoborevChain indexes the findings of the newest attempt of one roborev chain. A roborev
// record writes no review_runs row and needs no derivation: it carries its trajectory itself,
// and a record that cannot be indexed is skipped with a reason.
func indexRoborevChain(ctx context.Context, db *sql.DB, chainDir, chainPrefix string, res *IndexResult) error {
	recordPath, keep, data, ok := chainRecord(chainDir, chainPrefix, res)
	if !ok {
		return nil
	}
	if keep == "" {
		return deleteChain(ctx, db, chainPrefix, "", res)
	}
	doc, at, reason := parseRoborevRecord(data)
	if reason != "" {
		res.Skipped = append(res.Skipped, Skip{Path: recordPath, Reason: reason})
		return deleteChain(ctx, db, chainPrefix, keep, res)
	}
	sum := Sum(data)
	todo, err := roborevTodo(ctx, db, &doc, keep, sum, res)
	if err != nil {
		return err
	}
	removed, err := writeRoborev(ctx, db, &doc, at, chainPrefix, keep, recordPath, sum, todo)
	if err != nil {
		return err
	}
	res.Removed += int(removed)
	for _, f := range todo {
		if f.found {
			res.Updated++
		} else {
			res.New++
		}
	}
	return nil
}
