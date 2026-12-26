package dispatch

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// FullGatherAfter is the longest a tick may go without a full gather.
const FullGatherAfter = 30 * time.Minute

// TickState is what the precheck remembers of a repo between ticks.
type TickState struct {
	Fingerprint string
	FullAt      time.Time // last full gather
	// ToDo are the To do marks of the last precheck (Pre.ToDo), saved by SaveToDo whether the
	// tick was due or not: they are a memo of comments read, not a decision.
	ToDo map[int]ToDoMark
}

// toDoKey is the tick_state key of the To do marks, next to value and full_at.
const toDoKey = "todo"

// LoadTickState reads the state of repo; a repo without rows gives the zero value.
func LoadTickState(ctx context.Context, db *sql.DB, repo string) (TickState, error) {
	rows, err := db.QueryContext(ctx, `SELECT key, value FROM tick_state WHERE repo = ? AND kind = 'fingerprint'`, repo)
	if err != nil {
		return TickState{}, fmt.Errorf("dispatch: load tick state %s: %w", repo, err)
	}
	defer func() { _ = rows.Close() }()
	var s TickState
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return TickState{}, fmt.Errorf("dispatch: load tick state %s: %w", repo, err)
		}
		switch k {
		case "value":
			s.Fingerprint = v
		case "full_at":
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return TickState{}, fmt.Errorf("dispatch: tick state %s: full_at %q: %w", repo, v, err)
			}
			s.FullAt = t
		case toDoKey:
			if err := json.Unmarshal([]byte(v), &s.ToDo); err != nil {
				return TickState{}, fmt.Errorf("dispatch: tick state %s: todo: %w", repo, err)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return TickState{}, fmt.Errorf("dispatch: load tick state %s: %w", repo, err)
	}
	return s, nil
}

// SaveTickState upserts the state of repo in one transaction. Times are stored in UTC.
func SaveTickState(ctx context.Context, db *sql.DB, repo string, s TickState, now time.Time) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("dispatch: save tick state %s: %w", repo, err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	stamp := now.UTC().Format(time.RFC3339)
	for _, kv := range [][2]string{{"value", s.Fingerprint}, {"full_at", s.FullAt.UTC().Format(time.RFC3339)}} {
		if _, err = tx.ExecContext(ctx, `INSERT INTO tick_state (repo, kind, key, value, updated_at) VALUES (?, 'fingerprint', ?, ?, ?)
			ON CONFLICT (repo, kind, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
			repo, kv[0], kv[1], stamp); err != nil {
			return fmt.Errorf("dispatch: save tick state %s: %w", repo, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("dispatch: save tick state %s: %w", repo, err)
	}
	return nil
}

// SaveToDo upserts the To do marks of repo, the memo the next precheck reads (TickState.ToDo).
func SaveToDo(ctx context.Context, db *sql.DB, repo string, marks map[int]ToDoMark, now time.Time) error {
	value, err := json.Marshal(marks)
	if err != nil {
		return fmt.Errorf("dispatch: save to do marks %s: %w", repo, err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO tick_state (repo, kind, key, value, updated_at) VALUES (?, 'fingerprint', ?, ?, ?)
		ON CONFLICT (repo, kind, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		repo, toDoKey, string(value), now.UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("dispatch: save to do marks %s: %w", repo, err)
	}
	return nil
}

// SaveDeferred replaces the deferred starts of repo in tick_state with defers, in one
// transaction: key is the issue number, or scheduled:<name> for a scheduled run, value is
// {"issue", "schedule", "title", "reason", "at"} (schedule only for a scheduled run, whose title is
// empty). titles maps an issue number to its title; a missing issue gets an empty one. Without defers it leaves no row.
func SaveDeferred(ctx context.Context, db *sql.DB, repo string, defers []Action, titles map[int]string, now time.Time) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("dispatch: save deferred %s: %w", repo, err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if _, err = tx.ExecContext(ctx, `DELETE FROM tick_state WHERE repo = ? AND kind = 'deferred'`, repo); err != nil {
		return fmt.Errorf("dispatch: save deferred %s: %w", repo, err)
	}
	stamp := now.UTC().Format(time.RFC3339)
	for _, a := range defers {
		title := titles[a.Issue]
		if a.Schedule != "" {
			title = ""
		}
		value, merr := json.Marshal(struct {
			Issue    int    `json:"issue"`
			Schedule string `json:"schedule,omitempty"`
			Title    string `json:"title"`
			Reason   string `json:"reason"`
			At       string `json:"at"`
		}{a.Issue, a.Schedule, title, a.Reason, stamp})
		if merr != nil {
			return fmt.Errorf("dispatch: save deferred %s: %w", repo, merr)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO tick_state (repo, kind, key, value, updated_at) VALUES (?, 'deferred', ?, ?, ?)
			ON CONFLICT (repo, kind, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
			repo, viewKey(a.Issue, a.Schedule), string(value), stamp); err != nil {
			return fmt.Errorf("dispatch: save deferred %s: %w", repo, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("dispatch: save deferred %s: %w", repo, err)
	}
	return nil
}

// Boundaries are the moments a tick must look again even when nothing on the board changed:
// per open run the end of its time limit (runLimit) and MaxWait, MaxWait after its last activity (the last
// transcript event, or without a transcript the forge updated_at of its session) and after
// its permission prompt, per marker its reset_at, and the start of the night window today and
// yesterday, in the zone of now. Activity and prompts stay out of the fingerprint; these
// boundaries make the tick look when their MaxWait runs out. Decide counts silence from the
// later of the last activity and the run's start, so its moment is one of the two MaxWait
// boundaries; activity or a note from before the start only adds a wake that decides nothing.
// A push row runs no session: its one boundary is the push timeout (PushTimeout) after its start.
// It stays after the pusher marked the push: a pushed row without a PR goes back at that moment.
// A decision row runs no session either: its one boundary is the end of its time limit.
func Boundaries(d hostconfig.Dispatch, open []runs.OpenRun, states map[int64]RunState, markers []park.Marker, now time.Time) []time.Time {
	var out []time.Time
	for _, r := range open {
		if at, ok := processlessBoundary(d, r); ok {
			out = append(out, at)
			continue
		}
		out = append(out, sessionBoundaries(d, r, states[r.ID])...)
	}
	for _, m := range markers {
		if reset, ok := m.Reset(); ok {
			out = append(out, reset)
		}
	}
	if start, err := nightStart(d.Night); err == nil {
		y, m, day := now.Date()
		for _, back := range []int{0, 1} {
			out = append(out, time.Date(y, m, day-back, start.h, start.m, 0, 0, now.Location()))
		}
	}
	return out
}

// sessionBoundaries are the moments of one session run: its time limit, MaxWait after its start,
// its last activity and its permission prompt, and the end of the grace age of an inactive unit.
func sessionBoundaries(d hostconfig.Dispatch, r runs.OpenRun, s RunState) []time.Time {
	out := []time.Time{runLimit(d, r), r.StartedAt.Add(d.MaxWait)}
	switch {
	case s.Transcript != nil:
		out = append(out, s.Transcript.LastEvent.Add(d.MaxWait))
	case !s.SessionAt.IsZero():
		out = append(out, s.SessionAt.Add(d.MaxWait))
	}
	if s.Permission != nil {
		out = append(out, s.Permission.At.Add(d.MaxWait))
	}
	if s.Unit != nil && !s.Unit.Active {
		// An inactive unit measured within its first minute counts only after unitGraceAge.
		out = append(out, r.StartedAt.Add(unitGraceAge))
	}
	return out
}

// PushTimeout is [dispatch.workflow_push] timeout, or hostconfig.DefaultPushTimeout when the
// section is missing: a push row that outlives the section still times out.
func PushTimeout(d hostconfig.Dispatch) time.Duration {
	if d.WorkflowPush == nil || d.WorkflowPush.Timeout <= 0 {
		return hostconfig.DefaultPushTimeout
	}
	return d.WorkflowPush.Timeout
}

type clock struct{ h, m int }

// nightStart parses the HH:MM before the dash of an "HH:MM-HH:MM" window.
func nightStart(night string) (clock, error) {
	var c clock
	var eh, em int
	if n, err := fmt.Sscanf(night, "%d:%d-%d:%d", &c.h, &c.m, &eh, &em); err != nil || n != 4 {
		return clock{}, errors.New("dispatch: night window " + night)
	}
	return c, nil
}

// Due says whether the tick must do a full gather, and why.
func Due(prev TickState, fp string, now time.Time, boundaries []time.Time) (bool, string) {
	switch {
	case prev.Fingerprint == "":
		return true, "first"
	case fp != prev.Fingerprint:
		return true, "changed"
	case now.Sub(prev.FullAt) >= FullGatherAfter:
		return true, "stale"
	}
	for _, b := range boundaries {
		if prev.FullAt.Before(b) && !b.After(now) {
			return true, "boundary"
		}
	}
	return false, "unchanged"
}

// idleKey is the tick_state key of the idle counts (SaveIdle), next to value, full_at and todo:
// kind fingerprint, as the table's CHECK allows no kind of its own.
const idleKey = "idle"

// SaveIdle upserts the idle counts of repo, issue number to the evaluations in a row that found
// the issue without a next step; LoadIdle gives them to the next Decide (RepoInput.IdleTicks).
// An empty map clears them.
func SaveIdle(ctx context.Context, db *sql.DB, repo string, counts map[int]int, now time.Time) error {
	value, err := json.Marshal(counts)
	if err != nil {
		return fmt.Errorf("dispatch: save idle counts %s: %w", repo, err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO tick_state (repo, kind, key, value, updated_at) VALUES (?, 'fingerprint', ?, ?, ?)
		ON CONFLICT (repo, kind, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		repo, idleKey, string(value), now.UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("dispatch: save idle counts %s: %w", repo, err)
	}
	return nil
}

// LoadIdle reads the idle counts SaveIdle saved for repo; a repo without them gives an empty map.
func LoadIdle(ctx context.Context, db *sql.DB, repo string) (map[int]int, error) {
	var value string
	err := db.QueryRowContext(ctx, `SELECT value FROM tick_state WHERE repo = ? AND kind = 'fingerprint' AND key = ?`,
		repo, idleKey).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return map[int]int{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("dispatch: load idle counts %s: %w", repo, err)
	}
	counts := map[int]int{}
	if err := json.Unmarshal([]byte(value), &counts); err != nil {
		return nil, fmt.Errorf("dispatch: idle counts %s: %w", repo, err)
	}
	return counts, nil
}

// processlessBoundary is the one boundary of an open run that runs no session: the push timeout
// after the start of a push row, the end of the time limit of a decision row. ok is false for
// every other run.
func processlessBoundary(d hostconfig.Dispatch, r runs.OpenRun) (time.Time, bool) {
	switch r.Command {
	case cmdPush:
		return r.StartedAt.Add(PushTimeout(d)), true
	case cmdDecision:
		return runLimit(d, r), true
	}
	return time.Time{}, false
}
