package telemetry

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// repriceQueries are the statements that reprice one table with usage rows.
type repriceQueries struct{ table, unpriced, price string }

var (
	usageQueries = repriceQueries{
		table: "usage",
		unpriced: `SELECT id, model, recorded_at, input_tokens, output_tokens,
			cache_read_tokens, cache_write_tokens FROM usage WHERE cost IS NULL`,
		price: `UPDATE usage SET cost = ?, cost_kind = 'estimate' WHERE id = ? AND cost IS NULL`,
	}
	skillUsageQueries = repriceQueries{
		table: "skill_usage",
		unpriced: `SELECT id, model, recorded_at, input_tokens, output_tokens,
			cache_read_tokens, cache_write_tokens FROM skill_usage WHERE cost IS NULL`,
		price: `UPDATE skill_usage SET cost = ?, cost_kind = 'estimate' WHERE id = ? AND cost IS NULL`,
	}
)

// RepriceUsage prices every usage and skill_usage row whose cost is NULL and whose model the price
// table now knows, at the rate valid at its recorded_at, as an estimate. It returns how many usage
// rows got a cost; skill_usage rows follow the same rules and are not counted. A row keeps no
// split of its cache writes, so they are priced at the 1h rate: an upper bound. A model still
// missing from the table stays NULL.
func RepriceUsage(ctx context.Context, db *sql.DB) (int, error) {
	return repriceWith(ctx, db, embeddedPrices)
}

func repriceWith(ctx context.Context, db *sql.DB, table priceTable) (int, error) {
	n, err := repriceTable(ctx, db, table, usageQueries)
	if err != nil {
		return n, err
	}
	_, err = repriceTable(ctx, db, table, skillUsageQueries)
	return n, err
}

// unpricedRow is a row without a cost.
type unpricedRow struct {
	id       int64
	model    string
	recorded string
	tokens   Tokens
}

func unpricedRows(ctx context.Context, db *sql.DB, query string) ([]unpricedRow, error) {
	rs, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var out []unpricedRow
	for rs.Next() {
		var r unpricedRow
		if err := rs.Scan(&r.id, &r.model, &r.recorded, &r.tokens.Input, &r.tokens.Output,
			&r.tokens.CacheRead, &r.tokens.CacheWrite1h); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

func repriceTable(ctx context.Context, db *sql.DB, table priceTable, q repriceQueries) (int, error) {
	todo, err := unpricedRows(ctx, db, q.unpriced)
	if err != nil {
		return 0, fmt.Errorf("telemetry: reprice %s: %w", q.table, err)
	}
	n := 0
	for _, r := range todo {
		at, err := time.Parse(time.RFC3339Nano, r.recorded)
		if err != nil {
			return n, fmt.Errorf("telemetry: reprice %s %d: recorded_at %q: %w", q.table, r.id, r.recorded, err)
		}
		cost, ok := estimateWith(table, r.model, at, r.tokens)
		if !ok {
			continue
		}
		res, err := db.ExecContext(ctx, q.price, cost, r.id)
		if err != nil {
			return n, fmt.Errorf("telemetry: reprice %s %d: %w", q.table, r.id, err)
		}
		if k, err := res.RowsAffected(); err == nil && k == 1 {
			n++
		}
	}
	return n, nil
}
