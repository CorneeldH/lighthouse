package report

// The cost of one trajectory, for the agent_cost clock: the same rule as the Cost of Load, read
// for one trajectory. It lives here and not in telemetry because report imports telemetry.

import (
	"context"
	"database/sql"
	"fmt"
)

// TrajectoryCost adds up usage.cost of the runs and sessions of the trajectory: nil without
// usage rows or with an unpriced row, as Trajectory.Cost.
func TrajectoryCost(ctx context.Context, db *sql.DB, trajectoryID int64) (*float64, error) {
	var rows, priced int
	var cost float64
	err := db.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(x.cost), TOTAL(x.cost)
		FROM usage x LEFT JOIN runs r ON r.id = x.run_id LEFT JOIN sessions s ON s.id = x.session_id
		WHERE `+ownerTrajectory+` = ?`, trajectoryID).Scan(&rows, &priced, &cost)
	if err != nil {
		return nil, fmt.Errorf("report: read cost: %w", err)
	}
	if rows == 0 || priced < rows {
		return nil, nil
	}
	return &cost, nil
}
