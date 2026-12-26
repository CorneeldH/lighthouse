package runs

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Row is one run as the history shows it, open or closed.
type Row struct {
	ID         int64
	Issue      int    // 0 for a scheduled run
	Schedule   string // "" for an issue run
	SessionID  string
	Mode       string
	Trigger    string
	TriggerKey string
	Attempt    int
	Command    string
	Prompt     string
	Branch     string
	Profile    string
	Node       string // "" is self
	StartedAt  time.Time
	EndedAt    time.Time // zero while the run is open
	Open       bool
	Outcome    Outcome // "" while the run is open
	Reason     string
	MergeSHA   string // head sha of the last refused merge, "" if none
	MergeError string // GitHub's message for that refusal
	Cause      string // fix-pr run: what made the PR red
	PushedSHA  string // push row: the SHA the pusher pushed, "" while its push phase runs
	StartSHA   string
	Verdict    string    // opaque JSON of the scheduled job's verdict
	PRAt       time.Time // zero: no PR yet
	// The measure of an investigation run (trigger investigate), taken at its start: nil until set.
	MeasureDirty     *bool
	MeasureUnpushed  *bool
	MeasureRemoteSHA string // sha of origin/<branch> at the start, "" until set
	// PermissionPrompt is the resume prompt of a run stopped on its first permission prompt for a
	// missing path (ReleasePermission), "" for every other run.
	PermissionPrompt string
	// Decision is the JSON of the decision.Decision of the run, "" when it has none and
	// LegacyDecision on every row from before migration 0033.
	Decision string
	// PermissionDecision is the decision key of the permission point the agent judged for the
	// prompt the run stopped on (ReleasePermission), "" for every other run. AllowRule is the allow
	// rule the resume of its session launches with after an allow, "" otherwise.
	PermissionDecision string
	AllowRule          string
}

// LegacyDecision marks a run row from before migration 0033: no decision was taken for it.
const LegacyDecision = "-"

// History returns every run of repo, open and closed, ordered by id.
func History(ctx context.Context, db *sql.DB, repo string) ([]Row, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+rowColumns+` FROM runs WHERE repo = ? ORDER BY id`, repo)
	if err != nil {
		return nil, fmt.Errorf("runs: history: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Row
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("runs: history: %w", err)
	}
	return out, nil
}

// rowColumns are the runs columns scanRow reads, in order.
const rowColumns = `id, coalesce(issue, 0), coalesce(schedule, ''), session_id, mode, trigger, trigger_key, attempt,
	command, prompt, branch, profile, node, started_at, coalesce(ended_at, ''), ended_at IS NULL, coalesce(outcome, ''), coalesce(reason, ''),
	merge_sha, merge_error, pushed_sha, start_sha, verdict, coalesce(pr_at, ''),
	measure_dirty, measure_unpushed, coalesce(measure_remote_sha, ''), cause,
	coalesce(permission_prompt, ''), decision, coalesce(permission_decision, ''), coalesce(allow_rule, '')`

// scanRow reads a row selected with rowColumns, after any lead destinations
// for columns selected before them.
func scanRow(rows interface{ Scan(...any) error }, lead ...any) (Row, error) {
	var r Row
	var started, ended, outcome, prAt string
	var dirty, unpushed sql.NullBool
	dest := append(lead, &r.ID, &r.Issue, &r.Schedule, &r.SessionID, &r.Mode, &r.Trigger, &r.TriggerKey, &r.Attempt,
		&r.Command, &r.Prompt, &r.Branch, &r.Profile, &r.Node, &started, &ended, &r.Open, &outcome, &r.Reason, &r.MergeSHA, &r.MergeError, &r.PushedSHA,
		&r.StartSHA, &r.Verdict, &prAt, &dirty, &unpushed, &r.MeasureRemoteSHA, &r.Cause, &r.PermissionPrompt, &r.Decision,
		&r.PermissionDecision, &r.AllowRule)
	if err := rows.Scan(dest...); err != nil {
		return Row{}, fmt.Errorf("runs: scan history row: %w", err)
	}
	r.Outcome = Outcome(outcome)
	var err error
	if r.StartedAt, r.PRAt, err = parseTimes(r.ID, started, prAt); err != nil {
		return Row{}, err
	}
	if ended != "" {
		if r.EndedAt, err = time.Parse(time.RFC3339, ended); err != nil {
			return Row{}, fmt.Errorf("runs: run %d ended_at %q: %w", r.ID, ended, err)
		}
	}
	if dirty.Valid {
		r.MeasureDirty = &dirty.Bool
	}
	if unpushed.Valid {
		r.MeasureUnpushed = &unpushed.Bool
	}
	return r, nil
}
