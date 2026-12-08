package runs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Failure is a failed scheduled run, or the failures of one schedule in one repo taken together.
// A failure is a scheduled run that ended failed, or an abandoned retry: a retry that is the only
// run of its slot while that slot can no longer get a second attempt (see failureQuery).
type Failure struct {
	Repo     string `json:"repo"`
	Schedule string `json:"schedule"`
	Slot     string `json:"slot"`
	Reason   string `json:"reason"`
	EndedAt  string `json:"ended_at"`
	RunID    int64  `json:"run_id"`
	Count    int    `json:"count"`
	SeenAt   string `json:"seen_at"` // "" without an earlier mark
}

// ErrNotAFailure: MarkSeen got a through that is not the ended_at of a failure of the schedule.
var ErrNotAFailure = errors.New("runs: through is not the end of a failure of this schedule")

// abandonedPrefix starts the reason of an abandoned retry; the reason of the retry row follows.
const abandonedPrefix = "slot abandoned after retry: "

// failureQuery selects every failure, oldest first, with the mark of its schedule. %s is an extra
// condition on r. The prefix of a trigger key is scheduled:<schedule>:; the slot is all of the
// rest. A retry is abandoned when no other run has its trigger key and its slot is skipped, or
// the schedule has a run or a skipped row in a later slot.
const failureQuery = `
SELECT r.id, r.repo, r.schedule, r.trigger_key, r.outcome, r.reason, r.ended_at,
	coalesce(ss.seen_through, ''), coalesce(ss.seen_at, '')
FROM runs r
LEFT JOIN scheduled_seen ss ON ss.repo = r.repo AND ss.schedule = r.schedule
WHERE r.schedule IS NOT NULL AND r.trigger = 'scheduled' AND r.ended_at IS NOT NULL AND (
	r.outcome = 'failed' OR (r.outcome = 'retry'
		AND substr(r.trigger_key, 1, length('scheduled:' || r.schedule || ':')) = 'scheduled:' || r.schedule || ':'
		AND NOT EXISTS (SELECT 1 FROM runs o WHERE o.repo = r.repo AND o.trigger_key = r.trigger_key AND o.id <> r.id)
		AND (EXISTS (SELECT 1 FROM schedule_slots s WHERE s.repo = r.repo AND s.schedule = r.schedule
				AND s.slot >= substr(r.trigger_key, length('scheduled:' || r.schedule || ':') + 1))
			OR EXISTS (SELECT 1 FROM runs l WHERE l.repo = r.repo AND l.schedule = r.schedule
				AND substr(l.trigger_key, 1, length('scheduled:' || r.schedule || ':')) = 'scheduled:' || r.schedule || ':'
				AND l.trigger_key > r.trigger_key)))
) AND %s
ORDER BY r.ended_at, r.id`

// failureRow is one failure with the mark of its schedule.
type failureRow struct {
	Failure
	seenThrough string
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// failures lists every failure that matches cond (a condition on r with args), oldest first,
// each with Count 1.
func failures(ctx context.Context, q querier, cond string, args ...any) ([]failureRow, error) {
	rows, err := q.QueryContext(ctx, fmt.Sprintf(failureQuery, cond), args...)
	if err != nil {
		return nil, fmt.Errorf("runs: scheduled failures: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []failureRow
	for rows.Next() {
		var f failureRow
		var key, outcome string
		if err := rows.Scan(&f.RunID, &f.Repo, &f.Schedule, &key, &outcome, &f.Reason, &f.EndedAt,
			&f.seenThrough, &f.SeenAt); err != nil {
			return nil, fmt.Errorf("runs: scan scheduled failure: %w", err)
		}
		f.Slot = slotOf(key, f.Schedule)
		if outcome == string(Retry) {
			f.Reason = abandonedPrefix + f.Reason
		}
		f.Count = 1
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("runs: scheduled failures: %w", err)
	}
	return out, nil
}

// slotOf returns the slot in the trigger key scheduled:<schedule>:<slot>, or "" for another key.
func slotOf(key, schedule string) string {
	slot, ok := strings.CutPrefix(key, TriggerScheduled+":"+schedule+":")
	if !ok {
		return ""
	}
	return slot
}

// Failures lists every failure of repo with ended_at in [since, until), oldest first, each on
// its own with Count 1, seen or not.
func Failures(ctx context.Context, db *sql.DB, repo, since, until string) ([]Failure, error) {
	rows, err := failures(ctx, db, `r.repo = ? AND r.ended_at >= ? AND r.ended_at < ?`, repo, since, until)
	if err != nil {
		return nil, err
	}
	out := make([]Failure, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Failure)
	}
	return out, nil
}

// Unseen lists, per repo and schedule, the failures that ended after the mark of the schedule:
// the last one with the number of them in Count and the earlier mark in SeenAt. repos nil is every
// repo, an empty non-nil repos none. The newest last failure comes first. The list is never nil.
func Unseen(ctx context.Context, db *sql.DB, repos []string) ([]Failure, error) {
	out := []Failure{}
	if repos != nil && len(repos) == 0 {
		return out, nil
	}
	cond, args := repoCondition(repos)
	rows, err := failures(ctx, db, cond, args...)
	if err != nil {
		return nil, err
	}
	return groupUnseen(rows), nil
}

// repoCondition is the WHERE part and its arguments for repos; nil is every repo.
func repoCondition(repos []string) (string, []any) {
	if repos == nil {
		return "1", []any{}
	}
	args := make([]any, 0, len(repos))
	for _, r := range repos {
		args = append(args, r)
	}
	return "r.repo IN (" + strings.TrimSuffix(strings.Repeat("?, ", len(repos)), ", ") + ")", args
}

// groupUnseen folds the rows after the mark of their schedule into one Failure per repo and
// schedule, newest last failure first.
func groupUnseen(rows []failureRow) []Failure {
	out := []Failure{}
	type key struct{ repo, schedule string }
	at := map[key]int{}
	for _, r := range rows {
		if r.EndedAt <= r.seenThrough {
			continue
		}
		k := key{r.Repo, r.Schedule}
		i, ok := at[k]
		if !ok {
			at[k] = len(out)
			out = append(out, r.Failure)
			continue
		}
		n := out[i].Count + 1
		out[i] = r.Failure // rows come oldest first: the later one is the last failure
		out[i].Count = n
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].EndedAt != out[j].EndedAt {
			return out[i].EndedAt > out[j].EndedAt
		}
		return out[i].RunID > out[j].RunID
	})
	return out
}

// MarkSeen marks the failures of schedule in repo up to and including through as seen at now.
// A through that is not the ended_at of a failure of this schedule is ErrNotAFailure, also when
// it is older than the mark; a valid through older than the mark leaves the mark as it is.
func MarkSeen(ctx context.Context, db *sql.DB, repo, schedule string, through, now time.Time) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("runs: mark seen: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := failures(ctx, tx, `r.repo = ? AND r.schedule = ? AND r.ended_at = ?`, repo, schedule, stamp(through))
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return fmt.Errorf("%w: %s %s through %s", ErrNotAFailure, repo, schedule, stamp(through))
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO scheduled_seen (repo, schedule, seen_through, seen_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (repo, schedule) DO UPDATE SET seen_through = excluded.seen_through, seen_at = excluded.seen_at
		WHERE excluded.seen_through > scheduled_seen.seen_through`,
		repo, schedule, stamp(through), stamp(now)); err != nil {
		return fmt.Errorf("runs: mark seen: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("runs: mark seen: commit: %w", err)
	}
	return nil
}
