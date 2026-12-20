package hubsync

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
)

// MachineSeen is a work machine that sent to this hub and when it last did.
type MachineSeen = store.MachineSeen

// HubLevelReport is what the hub knows about the level log of one repo: the machines that sent and,
// per component, how many log lines each machine counted.
type HubLevelReport struct {
	Machines []MachineSeen             `json:"machines"`
	Counts   map[string]map[string]int `json:"counts"` // component -> machine -> count
}

// Level reads the forwarded log lines of repo (case-insensitive) at or after since, and adds the
// hub's own counts, own (component -> count), under ownName. lighthouse level and the hub's
// level endpoint call this same function.
func Level(ctx context.Context, db *sql.DB, repo string, since time.Time, own map[string]int, ownName string) (HubLevelReport, error) {
	machines, err := store.ListMachines(ctx, db)
	if err != nil {
		return HubLevelReport{}, err
	}
	rep := HubLevelReport{Machines: machines, Counts: map[string]map[string]int{}}
	rows, err := db.QueryContext(ctx, `SELECT component, machine, count(*) FROM hub_levellog
		WHERE repo = ? COLLATE NOCASE AND at >= ? GROUP BY component, machine`, repo, stamp(since))
	if err != nil {
		return HubLevelReport{}, fmt.Errorf("hubsync: read level log: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var component, machine string
		var n int
		if err := rows.Scan(&component, &machine, &n); err != nil {
			return HubLevelReport{}, fmt.Errorf("hubsync: scan level log: %w", err)
		}
		rep.add(component, machine, n)
	}
	if err := rows.Err(); err != nil {
		return HubLevelReport{}, err
	}
	for component, n := range own {
		rep.add(component, ownName, n)
	}
	return rep, nil
}

func (r HubLevelReport) add(component, machine string, n int) {
	if r.Counts[component] == nil {
		r.Counts[component] = map[string]int{}
	}
	r.Counts[component][machine] += n
}
