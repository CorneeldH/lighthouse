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

// IndexRecords walks <dataRoot>/{plan,spec}-review/<chain>/ and indexes the
// findings of the newest attempt of each chain. An attempt that is only
// staged (no record.json) counts as not succeeded: the findings of older
// attempts of that chain are removed and none are added. A record without trajectory is
// derived through repos (see derive); with nil repos nothing is derived and a stored link stays.
func IndexRecords(ctx context.Context, db *sql.DB, dataRoot string, _ func() time.Time, repos []ServedRepo, opts IndexOptions) (IndexResult, error) {
	var res IndexResult
	for _, kind := range []string{"plan", "spec"} {
		chains, err := os.ReadDir(filepath.Join(dataRoot, kind+"-review"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			res.Skipped = append(res.Skipped, Skip{Path: filepath.Join(dataRoot, kind+"-review"), Reason: "unreadable directory: " + err.Error()})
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
	return res, nil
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
	chainDir := filepath.Join(dataRoot, kind+"-review", chain)
	// Data and read errors of one chain are skips, so that one bad chain does not
	// stop the others; only database errors are returned.
	recordPath, ok, err := NewestRecordPath(chainDir)
	if err != nil {
		res.Skipped = append(res.Skipped, Skip{Path: chainDir, Reason: "unreadable chain: " + err.Error()})
		return nil
	}
	chainPrefix := kind + "/" + chain + "/"
	keep := ""
	var data []byte
	if ok {
		if data, err = os.ReadFile(recordPath); err == nil {
			keep = chainPrefix + filepath.Base(filepath.Dir(recordPath)) + "/"
		} else if !errors.Is(err, fs.ErrNotExist) {
			res.Skipped = append(res.Skipped, Skip{Path: recordPath, Reason: "unreadable record: " + err.Error()})
			return nil
		}
	}
	if keep == "" {
		return deleteChain(ctx, db, chainPrefix, "", res)
	}
	skip := func(reason string) {
		res.Skipped = append(res.Skipped, Skip{Path: recordPath, Reason: reason})
	}
	var doc struct {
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
	if err := json.Unmarshal(data, &doc); err != nil {
		skip("unreadable record: " + err.Error())
		return deleteChain(ctx, db, chainPrefix, keep, res)
	}
	at, err := time.Parse(time.RFC3339, doc.WrittenAt)
	if err == nil && at.IsZero() {
		err = errors.New("the zero time " + doc.WrittenAt)
	}
	if err != nil {
		skip("bad written_at: " + err.Error())
		return deleteChain(ctx, db, chainPrefix, keep, res)
	}
	if doc.Assignment != "" && doc.Assignment != "standard" {
		if _, _, ok := repoconfig.ParseAssignment(doc.Assignment); !ok {
			skip(fmt.Sprintf("bad assignment %q: want standard or variant:<component>=<choice>", doc.Assignment))
			return deleteChain(ctx, db, chainPrefix, keep, res)
		}
	}
	sum := Sum(data)
	runID := keep + "record.json"
	stored, runFound, err := telemetry.ReviewRunLink(ctx, db, IndexSource, runID)
	if err != nil {
		return err
	}
	in := deriveInput{Kind: kind, ChainKey: doc.ChainKey, ReviewedSHA: doc.ReviewedSHA, DocPath: doc.Plan}
	if kind == "spec" {
		in.DocPath = doc.Spec
	}
	if doc.IssueSpec != nil {
		in.IssueSpec = &doc.IssueSpec.Issue
	}
	d := linkOf(doc.Trajectory, in, stored, runFound, runFound && stored.Sum == sum, repos, opts)
	linked := d.Reason == ""
	repo, issue := unlinkedRepo, 0
	var tid int64
	if linked {
		repo, issue = d.Trajectory.Repo, d.Trajectory.Issue
		if tid, _, err = telemetry.FindTrajectoryID(ctx, db, repo, issue); err != nil {
			return err
		}
	} else {
		skip(fmt.Sprintf("no trajectory in the record (schema %d): not linked to a repo and issue (%s)", doc.SchemaVersion, d.Reason))
	}
	runCurrent := runFound && stored.Sum == sum && stored.LinkedBy == d.LinkedBy
	if linked {
		runCurrent = runCurrent && tid != 0 && stored.TrajectoryID == tid
	} else {
		runCurrent = runCurrent && stored.TrajectoryID == 0 && stored.Reason == d.Reason
	}
	// Findings of an unlinked record are not written; the run row counts them anyway.
	type pending struct {
		sourceID, id, severity, decision string
		reviewer, sevCodex, sevFallback  string
		found                            bool
	}
	var todo []pending
	unchanged := 0
	if linked {
		for _, f := range doc.Findings {
			sourceID := keep + f.ID
			old, found, err := telemetry.FindingLink(ctx, db, IndexSource, sourceID)
			if err != nil {
				return err
			}
			if found && old.Sum == sum && tid != 0 && old.TrajectoryID == tid && old.LinkedBy == d.LinkedBy {
				unchanged++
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
			todo = append(todo, pending{sourceID, f.ID, f.Severity, decision, reviewer, f.SevBySrc.Codex, f.SevBySrc.Fallback, found})
		}
	}
	var removed int64
	err = telemetry.InTransaction(ctx, db, func(tx *telemetry.Tx) error {
		var err error
		if removed, _, err = tx.DeleteChain(ctx, IndexSource, chainPrefix, keep); err != nil {
			return err
		}
		// A finding cannot exist without a trajectory, and an old link left standing repeats the
		// relink bug; only no_repos derived nothing and leaves them.
		if !linked && d.Reason != "no_repos" {
			n, err := tx.DeleteFindingsOf(ctx, IndexSource, keep)
			if err != nil {
				return err
			}
			removed += n
		}
		if !runCurrent {
			if _, _, err := tx.RecordReviewRun(ctx, telemetry.ReviewRunRecord{
				Origin: telemetry.Origin{Source: IndexSource, SourceID: runID, RecordedAt: at},
				Repo:   repo, Issue: issue, Component: kind + "_review",
				RecordPath: recordPath, RecordSum: sum, RanAt: at,
				Outcome: doc.Outcome, FindingCount: len(doc.Findings),
				ReviewMode: doc.ReviewMode, Reviewers: reviewersOf(doc.ReviewMode, doc.Paired),
				Assignment: doc.Assignment, AssignmentApplied: doc.AssignmentApplied,
				LinkedBy: d.LinkedBy, UnlinkedReason: d.Reason,
			}); err != nil {
				return err
			}
		}
		if linked && d.ran && d.LinkedBy != "record" && kind == "plan" {
			if err := fillPlan(ctx, tx, d, doc.FinalSHA, doc.Plan); err != nil {
				return err
			}
		}
		for _, f := range todo {
			if _, _, err := tx.RecordFinding(ctx, telemetry.FindingRecord{
				Origin: telemetry.Origin{Source: IndexSource, SourceID: f.sourceID, RecordedAt: at},
				Repo:   repo, Issue: issue,
				Component: kind + "_review", FindingKey: f.id, Severity: f.severity, Decision: f.decision,
				RecordPath: recordPath, RecordSum: sum,
				ReviewerSource: f.reviewer, SeverityCodex: f.sevCodex, SeverityFallback: f.sevFallback,
				LinkedBy: d.LinkedBy,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err // rolled back: nothing counts
	}
	res.Removed += int(removed)
	if !runCurrent {
		res.Runs++
	}
	res.Unchanged += unchanged
	for _, f := range todo {
		if f.found {
			res.Updated++
		} else {
			res.New++
		}
	}
	return nil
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
		return Derivation{Trajectory: Trajectory{Repo: field.Repo, Issue: field.Issue}, LinkedBy: "record"}
	case storedLinked && sameHash && stored.LinkedBy != "":
		return keepStored
	case len(repos) == 0 && storedLinked:
		return keepStored
	case len(repos) == 0 && sameHash && stored.Reason != "" && stored.Reason != "no_trajectory":
		return Derivation{Reason: stored.Reason}
	case len(repos) == 0:
		return Derivation{Reason: "no_repos"}
	case opts.WriteRoute && sameHash && !storedLinked && stored.Reason != "" &&
		stored.Reason != "no_trajectory" && stored.Reason != "no_repos":
		return Derivation{Reason: stored.Reason}
	}
	d := derive(in, repos)
	d.ran = true
	return d
}

// fillPlan sets plan_tasks and plan_path of the trajectory d links to, from the plan as recorded,
// when the trajectory has no plan size yet: a size from `telemetry collect` is never overwritten.
// A plan that cannot be read fills nothing.
func fillPlan(ctx context.Context, tx *telemetry.Tx, d Derivation, finalSHA, plan string) error {
	hasTasks, found, err := tx.TrajectoryPlan(ctx, d.Trajectory.Repo, d.Trajectory.Issue)
	if err != nil || hasTasks || !found {
		return err
	}
	text, ok := planFile(d.Repo.Dir, finalSHA, d.Repo.DefaultBranch, plan)
	if !ok {
		return nil
	}
	n := telemetry.CountPlanTasks(text)
	return tx.SetPlan(ctx, d.Trajectory.Repo, d.Trajectory.Issue, &n, plan)
}
