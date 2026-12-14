package dispatch

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// RunView is the tick_state row of one open or parked run, as the UI reads it.
type RunView struct {
	Repo        string    `json:"repo"`
	Issue       int       `json:"issue"`              // 0 for a scheduled run
	Schedule    string    `json:"schedule,omitempty"` // the schedule of a scheduled run; "" for an issue run
	Title       string    `json:"title"`              // "" for a scheduled run
	State       string    `json:"state"`              // "open" or "parked"
	Command     string    `json:"command"`
	Phase       string    `json:"phase"` // see Phase; "" for an empty command
	Task        int       `json:"task"`  // current plan task of a subagent-driven run; 0 without progress
	Tasks       int       `json:"tasks"` // number of tasks in that plan; 0 without progress
	Step        string    `json:"step"`  // "build", "review", "final-review"; "" without progress
	Trigger     string    `json:"trigger"`
	Profile     string    `json:"profile"`
	WorkspaceID string    `json:"workspace_id"`
	StartedAt   time.Time `json:"started_at"`
	Stand       string    `json:"stand"`          // "working", "waiting", "done"; "" not measured
	PRAt        time.Time `json:"pr_at,omitzero"` // scheduled run: when its PR was opened; absent without one
	At          time.Time `json:"at"`             // the tick that wrote it
}

// DeferredView is the tick_state row of one deferred start, as the UI reads it.
type DeferredView struct {
	Repo     string    `json:"repo"`
	Issue    int       `json:"issue"`              // 0 for a scheduled run
	Schedule string    `json:"schedule,omitempty"` // the schedule of a scheduled run; "" for an issue
	Title    string    `json:"title"`
	Reason   string    `json:"reason"`
	At       time.Time `json:"at"`
}

// RunViews turns the open and parked runs of one repo into views, sorted by issue (a scheduled
// run, issue 0, first) and then by schedule. An issue in both lists is shown once, as open; a
// scheduled run is never folded into another, so two open scheduled runs are two views. The phase comes from the command and the task progress from
// the plan and ledger of an sdd run, left zero when they cannot be read. The stand of an open run
// comes from pre.Stands and stays "" when the run was not measured; a parked run has none, also
// when apply parked it after the precheck measured it. A done with work after the Stop in pre.Runs
// is working, as runCtx.done counts it. At stays zero for SaveRunView to set.
func RunViews(pre Pre, open, parked []runs.Brief) []RunView {
	titles := make(map[int]string, len(pre.Items))
	for _, it := range pre.Items {
		titles[it.Issue] = it.Title
	}
	out := make([]RunView, 0, len(open)+len(parked))
	seen := make(map[int]bool, len(open))
	add := func(b runs.Brief, state string) {
		v := RunView{
			Repo: b.Repo, Issue: b.Issue, Schedule: b.Schedule, Title: titles[b.Issue], State: state,
			Command: b.Command, Trigger: b.Trigger, Profile: b.Profile,
			WorkspaceID: b.WorkspaceID, StartedAt: b.StartedAt, PRAt: b.PRAt, Phase: Phase(b.Command),
		}
		if p, ok := ReadProgress(b.Command); ok {
			v.Task, v.Tasks, v.Step = p.Task, p.Tasks, p.Step
		}
		if stand, ok := pre.Stands[b.ID]; ok && state == "open" {
			if stand == workplace.Done && workAfterStop(pre.Runs[b.ID].Transcript, pre.Runs[b.ID].TranscriptUnmeasurable) {
				stand = workplace.Working
			}
			v.Stand = stand.String()
		}
		out = append(out, v)
	}
	for _, b := range open {
		seen[b.Issue] = true
		add(b, "open")
	}
	for _, b := range parked {
		if b.Schedule != "" || !seen[b.Issue] {
			add(b, "parked")
		}
	}
	slices.SortStableFunc(out, compareRunViews)
	return out
}

// compareRunViews orders by issue, a scheduled run (issue 0) first, and then by schedule.
func compareRunViews(a, b RunView) int {
	if a.Issue != b.Issue {
		return a.Issue - b.Issue
	}
	return strings.Compare(a.Schedule, b.Schedule)
}

// viewKey is the tick_state key of a run or deferred row: the issue number, or
// scheduled:<name> for a scheduled run.
func viewKey(issue int, schedule string) string {
	if schedule != "" {
		return "scheduled:" + schedule
	}
	return strconv.Itoa(issue)
}

// SaveRunView replaces the run rows of repo in tick_state with views, in one transaction: key is
// the issue number, or scheduled:<name> for a scheduled run, value is the view as JSON with At set
// to now in UTC.
func SaveRunView(ctx context.Context, db *sql.DB, repo string, views []RunView, now time.Time) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("dispatch: save run view %s: %w", repo, err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if _, err = tx.ExecContext(ctx, `DELETE FROM tick_state WHERE repo = ? AND kind = 'run'`, repo); err != nil {
		return fmt.Errorf("dispatch: save run view %s: %w", repo, err)
	}
	at := now.UTC()
	stamp := at.Format(time.RFC3339)
	for _, v := range views {
		v.Repo, v.At = repo, at
		value, merr := json.Marshal(v)
		if merr != nil {
			return fmt.Errorf("dispatch: save run view %s: %w", repo, merr)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO tick_state (repo, kind, key, value, updated_at) VALUES (?, 'run', ?, ?, ?)
			ON CONFLICT (repo, kind, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
			repo, viewKey(v.Issue, v.Schedule), string(value), stamp); err != nil {
			return fmt.Errorf("dispatch: save run view %s: %w", repo, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("dispatch: save run view %s: %w", repo, err)
	}
	return nil
}

// loadRepoView reads and sorts the run and deferred rows of one repo.
func loadRepoView(ctx context.Context, db *sql.DB, repo string) ([]RunView, []DeferredView, error) {
	rows, err := db.QueryContext(ctx, `SELECT kind, key, value FROM tick_state WHERE repo = ? AND kind IN ('run', 'deferred')`, repo)
	if err != nil {
		return nil, nil, fmt.Errorf("dispatch: load view %s: %w", repo, err)
	}
	var rv []RunView
	var dv []DeferredView
	for rows.Next() {
		var kind, key, value string
		if err := rows.Scan(&kind, &key, &value); err != nil {
			_ = rows.Close()
			return nil, nil, fmt.Errorf("dispatch: load view %s: %w", repo, err)
		}
		var derr error
		if rv, dv, derr = decodeViewRow(repo, kind, value, rv, dv); derr != nil {
			_ = rows.Close()
			return nil, nil, fmt.Errorf("dispatch: load view %s: %s row %q: %w", repo, kind, key, derr)
		}
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, nil, fmt.Errorf("dispatch: load view %s: %w", repo, err)
	}
	slices.SortFunc(rv, compareRunViews)
	slices.SortFunc(dv, func(a, b DeferredView) int {
		if a.Issue != b.Issue {
			return a.Issue - b.Issue
		}
		return strings.Compare(a.Schedule, b.Schedule)
	})
	return rv, dv, nil
}

// decodeViewRow decodes one tick_state row of kind into rv (a run) or dv (anything else).
func decodeViewRow(repo, kind, value string, rv []RunView, dv []DeferredView) ([]RunView, []DeferredView, error) {
	dec := json.NewDecoder(strings.NewReader(value))
	if kind == "run" {
		var v RunView
		if err := dec.Decode(&v); err != nil {
			return rv, dv, err
		}
		v.Repo = repo
		return append(rv, v), dv, nil
	}
	var v DeferredView
	if err := dec.Decode(&v); err != nil {
		return rv, dv, err
	}
	v.Repo = repo
	return rv, append(dv, v), nil
}

// LoadView reads the run and deferred rows of repos, in the order of repos and then by issue
// number, a scheduled run (issue 0) first and by schedule. Both slices are non-nil. A value that does not parse gives an error naming repo and key.
func LoadView(ctx context.Context, db *sql.DB, repos []string) ([]RunView, []DeferredView, error) {
	runViews := []RunView{}
	deferred := []DeferredView{}
	for _, repo := range repos {
		rv, dv, err := loadRepoView(ctx, db, repo)
		if err != nil {
			return nil, nil, err
		}
		runViews = append(runViews, rv...)
		deferred = append(deferred, dv...)
	}
	return runViews, deferred, nil
}

// RunsDoc is the document of runs and deferred starts that GET /api/runs and the runs command
// share; both slices are never nil, so they marshal to [] and not null.
type RunsDoc struct {
	Runs         []RunView      `json:"runs"`
	Deferred     []DeferredView `json:"deferred"`
	WorkspaceURL string         `json:"workspace_url"`
	Night        string         `json:"night"`
}

// NewRunsDoc builds a RunsDoc, replacing a nil runs or deferred by an empty slice.
func NewRunsDoc(runs []RunView, deferred []DeferredView, workspaceURL, night string) RunsDoc {
	if runs == nil {
		runs = []RunView{}
	}
	if deferred == nil {
		deferred = []DeferredView{}
	}
	return RunsDoc{Runs: runs, Deferred: deferred, WorkspaceURL: workspaceURL, Night: night}
}

// LoadRunsDoc is LoadView wrapped in a RunsDoc; a LoadView error is returned unchanged.
func LoadRunsDoc(ctx context.Context, db *sql.DB, slugs []string, workspaceURL, night string) (RunsDoc, error) {
	runs, deferred, err := LoadView(ctx, db, slugs)
	if err != nil {
		return RunsDoc{}, err
	}
	return NewRunsDoc(runs, deferred, workspaceURL, night), nil
}
