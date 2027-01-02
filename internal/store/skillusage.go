package store

import (
	"context"
	"database/sql"
	"time"
)

// SkillUsageSum is the tokens and cost of one skill over the runs and sessions of a repo; Skill ""
// is the rest, outside every skill.
type SkillUsageSum struct {
	Skill  string
	Tokens int64
	// CostUSD is nil when a row of the skill has no cost.
	CostUSD *float64
	// CostKind is "reported" when every row is reported, else "estimate"; "" when CostUSD is nil.
	CostKind string
}

// SkillUsageGaps is what the skill sums do not cover.
type SkillUsageGaps struct {
	// Sessions counts the runs and sessions with usage rows and without skill usage rows.
	Sessions int
}

// ownedByRepo joins a usage table aliased u to its run or session and selects those of one repo
// (the [forge] slug, in any case) that started at or after a time.
const ownedByRepo = ` u LEFT JOIN sessions se ON se.id = u.session_id LEFT JOIN runs r ON r.id = u.run_id
	WHERE coalesce(se.repo, r.repo) = ? COLLATE NOCASE AND coalesce(se.started_at, r.started_at) >= ?`

// SkillUsageSums sums the skill usage per skill of the runs and sessions of repoKey that started
// since since (the zero time counts all), ordered by skill, and what those sums do not cover.
func (s *Store) SkillUsageSums(ctx context.Context, repoKey string, since time.Time) ([]SkillUsageSum, SkillUsageGaps, error) {
	var gaps SkillUsageGaps
	from := since.UTC().Format(time.RFC3339)
	sums, err := s.skillSums(ctx, repoKey, from)
	if err != nil {
		return nil, gaps, err
	}
	err = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT DISTINCT u.run_id, u.session_id FROM usage`+
		ownedByRepo+` AND NOT EXISTS (SELECT 1 FROM skill_usage k
			WHERE k.run_id IS u.run_id AND k.session_id IS u.session_id))`, repoKey, from).Scan(&gaps.Sessions)
	if err != nil {
		return nil, gaps, err
	}
	return sums, gaps, nil
}

func (s *Store) skillSums(ctx context.Context, repoKey, from string) ([]SkillUsageSum, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT u.skill,
		sum(u.input_tokens + u.output_tokens + u.cache_read_tokens + u.cache_write_tokens),
		count(*), count(u.cost), total(u.cost), count(CASE WHEN u.cost_kind = 'reported' THEN 1 END)
		FROM skill_usage`+ownedByRepo+` GROUP BY u.skill ORDER BY u.skill`, repoKey, from)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var sums []SkillUsageSum
	for rows.Next() {
		sum, err := scanSkillSum(rows)
		if err != nil {
			return nil, err
		}
		sums = append(sums, sum)
	}
	return sums, rows.Err()
}

func scanSkillSum(rows *sql.Rows) (SkillUsageSum, error) {
	var sum SkillUsageSum
	var n, priced, reported int
	var cost float64
	if err := rows.Scan(&sum.Skill, &sum.Tokens, &n, &priced, &cost, &reported); err != nil {
		return sum, err
	}
	switch {
	case reported == n:
		sum.CostUSD, sum.CostKind = &cost, "reported"
	case priced == n:
		sum.CostUSD, sum.CostKind = &cost, "estimate"
	}
	return sum, nil
}
