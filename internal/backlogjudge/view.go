package backlogjudge

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// Report is what `lighthouse backlog suggestions` and the API show of one repo: the last valid
// judgment, filtered against the planning of now, and the state of the judgment slot.
type Report struct {
	Repo        string `json:"repo"`
	GeneratedAt string `json:"generated_at"`
	Running     bool   `json:"running"`
	LastError   string `json:"last_error"`
	Suggestions Result `json:"suggestions"`
}

// View reads the stored judgment and the slot of repo and filters the judgment against planning,
// so it names no issue that left the backlog and no milestone that closed. Without a stored
// judgment the suggestions are empty lists.
func View(ctx context.Context, db *sql.DB, repo string, planning forge.Planning, now time.Time) (Report, error) {
	state, err := ReadState(ctx, db, repo, now)
	if err != nil {
		return Report{}, err
	}
	rep := Report{Repo: repo, Running: state.Running, LastError: state.LastError, Suggestions: nonNil(Result{})}
	stored, ok, err := Load(ctx, db, repo)
	if err != nil {
		return Report{}, err
	}
	if !ok {
		return rep, nil
	}
	var res Result
	if err := json.Unmarshal(stored.Payload, &res); err != nil {
		return Report{}, fmt.Errorf("stored backlog suggestions of %s: %w", repo, err)
	}
	open := map[int]bool{}
	for _, m := range planning.Milestones {
		open[m.Number] = true
	}
	rep.GeneratedAt = stored.GeneratedAt
	rep.Suggestions = nonNil(Filter(res, BacklogNumbers(planning), open))
	return rep, nil
}
