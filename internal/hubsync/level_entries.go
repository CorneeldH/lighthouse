package hubsync

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// HubEntry is one forwarded log line of a component and the machine that sent it.
type HubEntry struct {
	Component string    `json:"component"`
	Machine   string    `json:"machine"`
	At        time.Time `json:"at"`
	Line      string    `json:"line"`
}

// LevelEntries returns, per component, the newest perComponent lines of repo (case-insensitive)
// at or after since, newest first, over all machines.
func LevelEntries(ctx context.Context, db *sql.DB, repo string, since time.Time, perComponent int) (map[string][]HubEntry, error) {
	rows, err := db.QueryContext(ctx, `SELECT component, machine, at, line FROM (
		SELECT component, machine, at, line,
			ROW_NUMBER() OVER (PARTITION BY component ORDER BY at DESC, machine, byte_offset DESC) AS n
		FROM hub_levellog WHERE repo = ? COLLATE NOCASE AND at >= ?)
		WHERE n <= ? ORDER BY component, n`, repo, stamp(since), perComponent)
	if err != nil {
		return nil, fmt.Errorf("hubsync: read level entries: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string][]HubEntry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out[e.Component] = append(out[e.Component], e)
	}
	return out, rows.Err()
}

func scanEntry(rows *sql.Rows) (HubEntry, error) {
	var e HubEntry
	var at string
	if err := rows.Scan(&e.Component, &e.Machine, &at, &e.Line); err != nil {
		return HubEntry{}, fmt.Errorf("hubsync: scan level entry: %w", err)
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return HubEntry{}, fmt.Errorf("hubsync: parse level entry time %q: %w", at, err)
	}
	e.At = t
	return e, nil
}
