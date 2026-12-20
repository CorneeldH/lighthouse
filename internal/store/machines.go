package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// MachineSeen is a work machine that sent to this hub and when it last did.
type MachineSeen struct {
	Machine  string     `json:"machine"`
	LastSent *time.Time `json:"last_sent"`
}

// ListMachines returns the machines that sent to the hub, by name. It is never nil.
func ListMachines(ctx context.Context, db *sql.DB) ([]MachineSeen, error) {
	rows, err := db.QueryContext(ctx, `SELECT machine, last_sent FROM hub_machines ORDER BY machine`)
	if err != nil {
		return nil, fmt.Errorf("store: list machines: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []MachineSeen{}
	for rows.Next() {
		var m MachineSeen
		var last string
		if err := rows.Scan(&m.Machine, &last); err != nil {
			return nil, fmt.Errorf("store: scan machine: %w", err)
		}
		if t, err := time.Parse(time.RFC3339, last); err == nil {
			m.LastSent = &t
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
