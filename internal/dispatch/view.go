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

	"github.com/CorneeldH/lighthouse/internal/issuestate"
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

// WaitingView is the tick_state row of one issue that waits on something, as the UI reads it.
type WaitingView struct {
	Repo    string    `json:"repo"`
	Issue   int       `json:"issue"`
	Title   string    `json:"title"`
	On      string    `json:"on"`      // what it waits on: "issue" (only kind written for now) or "pr"
	Numbers []int     `json:"numbers"` // the numbers of the issues or PRs it waits on
	At      time.Time `json:"at"`      // the tick that wrote it
}

// WaitingViews lists the issues of pre that wait on another issue and have no open run, sorted by
// issue. An issue with an open run is never listed: the run is the report. An issue waits on an
// issue when it has an active blocker (issuestate.ActiveBlockers) and either stands in Controller
// with the blocked_issue label, which the tick put there when it parked the issue, or stands on
// To do with the tick's own Parked as last protocol comment (Pre.ToDo, the legacy park). Pre.Items
// has no comments, so a Controller issue is recognised by its label and never by OwnParked.
//
// On is always "issue". A wait on a PR cannot be told without Decide: the only held merge that is
// no wait on an issue is the paused brake or a dependabot-repair issue (mergeHeld), which depend
// on Input.Brake and say nothing about a PR to wait on. At stays zero for SaveWaiting to set.
func WaitingViews(pre Pre, open []runs.Brief) []WaitingView {
	hasRun := make(map[int]bool, len(open))
	for _, b := range open {
		hasRun[b.Issue] = true
	}
	out := []WaitingView{}
	for _, it := range pre.Items {
		if hasRun[it.Issue] {
			continue
		}
		active := issuestate.ActiveBlockers(it.BlockedBy)
		if len(active) == 0 {
			continue
		}
		if !parkedByTick(pre, it) {
			continue
		}
		numbers := make([]int, len(active))
		for i, b := range active {
			numbers[i] = b.Issue
		}
		out = append(out, WaitingView{Repo: pre.Repo.Slug, Issue: it.Issue, Title: it.Title, On: "issue", Numbers: numbers})
	}
	slices.SortStableFunc(out, func(a, b WaitingView) int { return a.Issue - b.Issue })
	return out
}

// parkedByTick reports whether the tick parked it: Controller with the blocked_issue label, or To
// do with the tick's own Parked as last protocol comment (the legacy park).
func parkedByTick(pre Pre, it Item) bool {
	label := pre.Repo.Labels.BlockedIssue
	if it.Status == statusController {
		return label != "" && slices.Contains(it.Labels, label)
	}
	return it.Status == statusToDo && pre.ToDo[it.Issue].OwnParked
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

// SaveWaiting replaces the waiting rows of repo in tick_state with views, in one transaction: key
// is the issue number, value is the view as JSON with Repo and At set. Without views it leaves no
// row. A row of kind waiting is no deferred start, so it stays out of the fingerprint.
func SaveWaiting(ctx context.Context, db *sql.DB, repo string, views []WaitingView, now time.Time) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("dispatch: save waiting %s: %w", repo, err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if _, err = tx.ExecContext(ctx, `DELETE FROM tick_state WHERE repo = ? AND kind = 'waiting'`, repo); err != nil {
		return fmt.Errorf("dispatch: save waiting %s: %w", repo, err)
	}
	at := now.UTC()
	stamp := at.Format(time.RFC3339)
	for _, v := range views {
		v.Repo, v.At = repo, at
		if v.Numbers == nil {
			v.Numbers = []int{}
		}
		value, merr := json.Marshal(v)
		if merr != nil {
			return fmt.Errorf("dispatch: save waiting %s: %w", repo, merr)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO tick_state (repo, kind, key, value, updated_at) VALUES (?, 'waiting', ?, ?, ?)
			ON CONFLICT (repo, kind, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
			repo, strconv.Itoa(v.Issue), string(value), stamp); err != nil {
			return fmt.Errorf("dispatch: save waiting %s: %w", repo, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("dispatch: save waiting %s: %w", repo, err)
	}
	return nil
}

// repoView is the decoded tick_state rows of one repo.
type repoView struct {
	runs     []RunView
	deferred []DeferredView
	waiting  []WaitingView
}

// loadRepoView reads and sorts the run, deferred and waiting rows of one repo.
func loadRepoView(ctx context.Context, db *sql.DB, repo string) (repoView, error) {
	rows, err := db.QueryContext(ctx, `SELECT kind, key, value FROM tick_state WHERE repo = ? AND kind IN ('run', 'deferred', 'waiting')`, repo)
	if err != nil {
		return repoView{}, fmt.Errorf("dispatch: load view %s: %w", repo, err)
	}
	var rv repoView
	for rows.Next() {
		var kind, key, value string
		if err := rows.Scan(&kind, &key, &value); err != nil {
			_ = rows.Close()
			return repoView{}, fmt.Errorf("dispatch: load view %s: %w", repo, err)
		}
		if derr := rv.decode(repo, kind, value); derr != nil {
			_ = rows.Close()
			return repoView{}, fmt.Errorf("dispatch: load view %s: %s row %q: %w", repo, kind, key, derr)
		}
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return repoView{}, fmt.Errorf("dispatch: load view %s: %w", repo, err)
	}
	slices.SortFunc(rv.runs, compareRunViews)
	slices.SortFunc(rv.deferred, func(a, b DeferredView) int {
		if a.Issue != b.Issue {
			return a.Issue - b.Issue
		}
		return strings.Compare(a.Schedule, b.Schedule)
	})
	slices.SortFunc(rv.waiting, func(a, b WaitingView) int { return a.Issue - b.Issue })
	return rv, nil
}

// decode decodes one tick_state row of kind into the matching slice of rv.
func (rv *repoView) decode(repo, kind, value string) error {
	dec := json.NewDecoder(strings.NewReader(value))
	switch kind {
	case "run":
		var v RunView
		if err := dec.Decode(&v); err != nil {
			return err
		}
		v.Repo = repo
		rv.runs = append(rv.runs, v)
	case "waiting":
		var v WaitingView
		if err := dec.Decode(&v); err != nil {
			return err
		}
		v.Repo = repo
		if v.Numbers == nil {
			v.Numbers = []int{}
		}
		rv.waiting = append(rv.waiting, v)
	default:
		var v DeferredView
		if err := dec.Decode(&v); err != nil {
			return err
		}
		v.Repo = repo
		rv.deferred = append(rv.deferred, v)
	}
	return nil
}

// LoadView reads the run, deferred and waiting rows of repos, in the order of repos and then by
// issue number (runs: a scheduled run, issue 0, first, then by schedule). All slices are non-nil.
// A value that does not parse gives an error naming repo and key.
func LoadView(ctx context.Context, db *sql.DB, repos []string) ([]RunView, []DeferredView, []WaitingView, error) {
	runViews := []RunView{}
	deferred := []DeferredView{}
	waiting := []WaitingView{}
	for _, repo := range repos {
		rv, err := loadRepoView(ctx, db, repo)
		if err != nil {
			return nil, nil, nil, err
		}
		runViews = append(runViews, rv.runs...)
		deferred = append(deferred, rv.deferred...)
		waiting = append(waiting, rv.waiting...)
	}
	return runViews, deferred, waiting, nil
}

// RunsDoc is the document of runs, deferred starts and waiting issues that GET /api/runs and the
// runs command share; the slices are never nil, so they marshal to [] and not null.
type RunsDoc struct {
	Runs         []RunView      `json:"runs"`
	Deferred     []DeferredView `json:"deferred"`
	Waiting      []WaitingView  `json:"waiting"`
	WorkspaceURL string         `json:"workspace_url"`
	Night        string         `json:"night"`
}

// NewRunsDoc builds a RunsDoc, replacing a nil slice by an empty one.
func NewRunsDoc(runs []RunView, deferred []DeferredView, waiting []WaitingView, workspaceURL, night string) RunsDoc {
	if runs == nil {
		runs = []RunView{}
	}
	if deferred == nil {
		deferred = []DeferredView{}
	}
	if waiting == nil {
		waiting = []WaitingView{}
	}
	return RunsDoc{Runs: runs, Deferred: deferred, Waiting: waiting, WorkspaceURL: workspaceURL, Night: night}
}

// LoadRunsDoc is LoadView wrapped in a RunsDoc; a LoadView error is returned unchanged.
func LoadRunsDoc(ctx context.Context, db *sql.DB, slugs []string, workspaceURL, night string) (RunsDoc, error) {
	runs, deferred, waiting, err := LoadView(ctx, db, slugs)
	if err != nil {
		return RunsDoc{}, err
	}
	return NewRunsDoc(runs, deferred, waiting, workspaceURL, night), nil
}
