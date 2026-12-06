package telemetry

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// RepriceUsage prices every usage row whose cost is NULL and whose model the price table now
// knows, at the rate valid at its recorded_at, as an estimate. It returns how many rows got a
// cost. A row keeps no split of its cache writes, so they are priced at the 1h rate: an upper
// bound. A model still missing from the table stays NULL.
func RepriceUsage(ctx context.Context, db *sql.DB) (int, error) {
	return repriceWith(ctx, db, embeddedPrices)
}

func repriceWith(ctx context.Context, db *sql.DB, table priceTable) (int, error) {
	type row struct {
		id       int64
		model    string
		recorded string
		tokens   Tokens
	}
	rs, err := db.QueryContext(ctx, `SELECT id, model, recorded_at, input_tokens, output_tokens,
		cache_read_tokens, cache_write_tokens FROM usage WHERE cost IS NULL`)
	if err != nil {
		return 0, fmt.Errorf("telemetry: reprice: %w", err)
	}
	var todo []row
	for rs.Next() {
		var r row
		if err := rs.Scan(&r.id, &r.model, &r.recorded, &r.tokens.Input, &r.tokens.Output,
			&r.tokens.CacheRead, &r.tokens.CacheWrite1h); err != nil {
			_ = rs.Close()
			return 0, fmt.Errorf("telemetry: reprice: %w", err)
		}
		todo = append(todo, r)
	}
	if err := rs.Close(); err != nil {
		return 0, fmt.Errorf("telemetry: reprice: %w", err)
	}
	if err := rs.Err(); err != nil {
		return 0, fmt.Errorf("telemetry: reprice: %w", err)
	}
	n := 0
	for _, r := range todo {
		at, err := time.Parse(time.RFC3339Nano, r.recorded)
		if err != nil {
			return n, fmt.Errorf("telemetry: reprice usage %d: recorded_at %q: %w", r.id, r.recorded, err)
		}
		cost, ok := estimateWith(table, r.model, at, r.tokens)
		if !ok {
			continue
		}
		res, err := db.ExecContext(ctx, `UPDATE usage SET cost = ?, cost_kind = 'estimate' WHERE id = ? AND cost IS NULL`, cost, r.id)
		if err != nil {
			return n, fmt.Errorf("telemetry: reprice usage %d: %w", r.id, err)
		}
		if k, err := res.RowsAffected(); err == nil && k == 1 {
			n++
		}
	}
	return n, nil
}
