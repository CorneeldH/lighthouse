package telemetry

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// SkillUsageRecord is the tokens and cost of one model under one skill in one run or session
// (#1265); Skill "" is the rest, outside every skill. The table is local: it never goes to the hub.
type SkillUsageRecord struct {
	UsageRecord
	Skill string
}

// RecordSkillUsage records one (owner, model, skill) row. A second offering for the same owner,
// model and skill updates tokens, cost, cost kind and recorded_at and reports not new; a
// (source, source_id) already in use returns that row's id and changes nothing.
func (t *Tx) RecordSkillUsage(ctx context.Context, u SkillUsageRecord) (int64, bool, error) {
	return recordSkillUsageTx(ctx, t.tx, u)
}

func recordSkillUsageTx(ctx context.Context, tx *sql.Tx, u SkillUsageRecord) (int64, bool, error) {
	if err := u.validate(); err != nil {
		return 0, false, err
	}
	if err := oneOwner(u.RunID, u.SessionID); err != nil {
		return 0, false, err
	}
	if u.Model == "" {
		return 0, false, errors.New("telemetry: skill usage needs a model")
	}
	if (u.Cost == nil) != (u.CostKind == "") {
		return 0, false, fmt.Errorf("telemetry: skill usage needs a cost and a cost kind together, or neither; got kind %q", u.CostKind)
	}
	var cost any
	if u.Cost != nil {
		cost = *u.Cost
	}
	owner := byOwner(u.RunID, u.SessionID, " AND model = ? AND skill = ?", u.Model, u.Skill)
	id, isNew, err := insertOrFind(ctx, tx, "skill_usage", `INSERT INTO skill_usage (source, source_id, recorded_at,
		run_id, session_id, model, skill, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost, cost_kind)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		[]any{u.Source, u.SourceID, stamp(u.RecordedAt), nullID(u.RunID), nullID(u.SessionID), u.Model, u.Skill,
			u.InputTokens, u.OutputTokens, u.CacheReadTokens, u.CacheWriteTokens, cost, nullString(u.CostKind)},
		bySource(u.Origin), owner)
	if err != nil || isNew {
		return id, isNew, err
	}
	upd := []any{u.InputTokens, u.OutputTokens, u.CacheReadTokens, u.CacheWriteTokens, cost,
		nullString(u.CostKind), stamp(u.RecordedAt), id}
	upd = append(upd, owner.args...)
	if _, err := tx.ExecContext(ctx, `UPDATE skill_usage SET input_tokens = ?, output_tokens = ?, cache_read_tokens = ?,
		cache_write_tokens = ?, cost = ?, cost_kind = ?, recorded_at = ? WHERE id = ? AND `+owner.where, upd...); err != nil {
		return 0, false, fmt.Errorf("telemetry: update skill usage: %w", err)
	}
	return id, false, nil
}

// PruneSkillUsage deletes the skill usage rows of the run or session from source whose id is not
// in keep: a skill or model a later pass no longer finds, so its tokens never count twice.
func (t *Tx) PruneSkillUsage(ctx context.Context, runID, sessionID int64, source string, keep []int64) error {
	o := byOwner(runID, sessionID, " AND source = ?", source)
	where, args := o.where, o.args
	if len(keep) > 0 {
		where += " AND id NOT IN (?" + strings.Repeat(", ?", len(keep)-1) + ")"
		for _, id := range keep {
			args = append(args, id)
		}
	}
	if _, err := t.tx.ExecContext(ctx, `DELETE FROM skill_usage WHERE `+where, args...); err != nil {
		return fmt.Errorf("telemetry: prune skill usage: %w", err)
	}
	return nil
}
