package telemetry

// The writer for review_runs: one row per review run of a plan or spec, kept
// even when it has no findings. Only paths, sums, names and counts are stored.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ReviewRunRecord is one review run of a plan or spec. Issue 0 means the run
// belongs to no trajectory. The record itself stays a file: only its path and
// sum are kept.
type ReviewRunRecord struct {
	Origin
	Repo         string
	Issue        int
	Component    string // plan_review or spec_review
	RecordPath   string
	RecordSum    string
	RanAt        time.Time
	Outcome      string
	FindingCount int
	ReviewMode   string   // fallback, codex, codex_same_family; empty when the record has none
	Reviewers    []string // who reviewed, e.g. ["codex","opus"]; empty stores NULL
	// Assignment is the experiment arm of the trajectory: "standard" (or empty), "shadow:..." or
	// "variant:<component>=<choice>". AssignmentApplied is nil when the record does not say.
	Assignment        string
	AssignmentApplied *bool
	// LinkedBy names the derivation step that found the trajectory; empty stores NULL.
	LinkedBy string
	// UnlinkedReason is why the run has no trajectory; used when Issue is 0. Empty means no_trajectory.
	UnlinkedReason string
}

var unlinkedReasons = map[string]bool{
	"no_trajectory": true, "no_repos": true, "no_repo": true, "no_issue": true, "issue_conflict": true,
}

func (r ReviewRunRecord) validate() error {
	if err := r.Origin.validate(); err != nil {
		return err
	}
	if r.Repo == "" {
		return errors.New("telemetry: review run needs a repo")
	}
	if r.Issue < 0 {
		return fmt.Errorf("telemetry: review run needs an issue of 0 or above; got %d", r.Issue)
	}
	if r.Component != "plan_review" && r.Component != "spec_review" {
		return fmt.Errorf("telemetry: review run needs component plan_review or spec_review; got %q", r.Component)
	}
	if r.RanAt.IsZero() {
		return errors.New("telemetry: review run needs a ran-at time")
	}
	if r.UnlinkedReason != "" && !unlinkedReasons[r.UnlinkedReason] {
		return fmt.Errorf("telemetry: review run has unknown unlinked reason %q", r.UnlinkedReason)
	}
	return nil
}

// RecordReviewRun records a review run. Issue 0 stores no trajectory and the
// reason no_trajectory. A second offering of the same origin updates record
// path, record sum, ran_at, outcome, finding count, review mode, reviewers,
// assignment, trajectory and recorded_at, and reports not new.
func recordReviewRunTx(ctx context.Context, tx *sql.Tx, r ReviewRunRecord) (int64, bool, error) {
	if err := r.validate(); err != nil {
		return 0, false, err
	}
	var trajectory, reason, reviewers, applied any
	if len(r.Reviewers) > 0 {
		b, err := json.Marshal(r.Reviewers)
		if err != nil {
			return 0, false, fmt.Errorf("telemetry: encode reviewers: %w", err)
		}
		reviewers = string(b)
	}
	if r.AssignmentApplied != nil {
		applied = 0
		if *r.AssignmentApplied {
			applied = 1
		}
	}
	assignment := r.Assignment
	if assignment == "" {
		assignment = "standard"
	}
	if r.Issue > 0 {
		repo, err := resolveRepo(ctx, tx, r.Repo)
		if err != nil {
			return 0, false, err
		}
		tid, err := ensureTrajectory(ctx, tx, repo, r.Issue, r.RecordedAt)
		if err != nil {
			return 0, false, err
		}
		trajectory = tid
	} else {
		reason = "no_trajectory"
		if r.UnlinkedReason != "" {
			reason = r.UnlinkedReason
		}
	}
	id, isNew, err := insertOrFind(ctx, tx, "review_runs", `INSERT INTO review_runs (source, source_id, recorded_at,
		trajectory_id, unlinked_reason, component, record_path, record_sum, ran_at, outcome, finding_count,
		review_mode, reviewers, assignment, assignment_applied, linked_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		[]any{r.Source, r.SourceID, stamp(r.RecordedAt), trajectory, reason, r.Component, r.RecordPath,
			r.RecordSum, stamp(r.RanAt), nullString(r.Outcome), r.FindingCount,
			nullString(r.ReviewMode), reviewers, assignment, applied, nullString(r.LinkedBy)},
		bySource(r.Origin))
	if err != nil || isNew {
		return id, isNew, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE review_runs SET record_path = ?, record_sum = ?, ran_at = ?,
		outcome = ?, finding_count = ?, trajectory_id = ?, unlinked_reason = ?, recorded_at = ?,
		review_mode = ?, reviewers = ?, assignment = ?, assignment_applied = ?, linked_by = ? WHERE id = ?`,
		r.RecordPath, r.RecordSum, stamp(r.RanAt), nullString(r.Outcome), r.FindingCount, trajectory, reason,
		stamp(r.RecordedAt), nullString(r.ReviewMode), reviewers, assignment, applied, nullString(r.LinkedBy), id); err != nil {
		return 0, false, fmt.Errorf("telemetry: update review run: %w", err)
	}
	return id, false, nil
}

// ReviewRunSum returns the record_sum stored for the review run with this origin.
func ReviewRunSum(ctx context.Context, db *sql.DB, source, sourceID string) (string, bool, error) {
	var sum string
	err := db.QueryRowContext(ctx, `SELECT record_sum FROM review_runs WHERE source = ? AND source_id = ?`,
		source, sourceID).Scan(&sum)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("telemetry: read review run sum: %w", err)
	}
	return sum, true, nil
}

// RunLink is how a stored review run is linked: Sum is its record sum, LinkedBy the derivation step
// (empty for NULL), Reason why it has no trajectory (empty when linked). Repo and Issue name the
// stored trajectory and are zero when there is none.
type RunLink struct {
	Sum, LinkedBy, Reason string
	TrajectoryID          int64
	Repo                  string
	Issue                 int
}

// ReviewRunLink returns the link state of the review run with this origin.
func ReviewRunLink(ctx context.Context, db *sql.DB, source, sourceID string) (RunLink, bool, error) {
	var l RunLink
	var by, reason, repo sql.NullString
	var tid, issue sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT r.record_sum, r.linked_by, r.unlinked_reason, r.trajectory_id, t.repo, t.issue
		FROM review_runs r LEFT JOIN trajectories t ON t.id = r.trajectory_id
		WHERE r.source = ? AND r.source_id = ?`, source, sourceID).Scan(&l.Sum, &by, &reason, &tid, &repo, &issue)
	if errors.Is(err, sql.ErrNoRows) {
		return RunLink{}, false, nil
	}
	if err != nil {
		return RunLink{}, false, fmt.Errorf("telemetry: read review run link: %w", err)
	}
	l.LinkedBy, l.Reason, l.TrajectoryID, l.Repo, l.Issue = by.String, reason.String, tid.Int64, repo.String, int(issue.Int64)
	return l, true, nil
}
