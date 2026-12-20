package hubsync

import (
	"database/sql"
	"fmt"
)

// trajectory finds or creates the trajectory (repo, issue) and applies each attribute by
// takesAttr. A Parent trajectory follows the same rule: it carries its current Seq.
func (in ingestRun) trajectory(spec TableSpec, it Item) error {
	repo, _ := it.Fields["repo"].(string)
	issue, _ := sqlValue(it.Fields["issue"])
	n, _ := issue.(int64)
	id, err := in.ensureTrajectory(repo, int(n))
	if err != nil {
		return err
	}
	for _, attr := range spec.Columns {
		if err := in.trajAttr(id, attr, it.Fields[attr], it.Seq); err != nil {
			return err
		}
	}
	return nil
}

// attrOwner is who set a trajectory attribute on the hub: no row is the hub itself.
type attrOwner struct {
	machine sql.NullString
	seq     int64
}

// takesAttr is the rule for a non-empty attribute value of machine with seq over the current
// value cur: the hub's own non-empty value always wins (an empty one is filled), the same
// machine replaces its own value only with a higher seq, and another machine replaces a
// machine value (last received wins).
func takesAttr(cur any, owner attrOwner, machine string, seq int64) bool {
	switch {
	case !owner.machine.Valid:
		return isEmpty(cur)
	case owner.machine.String == machine:
		return seq > owner.seq
	default:
		return true
	}
}

func isEmpty(v any) bool { return v == nil || v == "" }

func (in ingestRun) trajAttr(id int64, attr string, raw any, seq int64) error {
	v, err := sqlValue(raw)
	if err != nil {
		return rejectf("%s.%s: %v", tableTrajectories, attr, err)
	}
	if isEmpty(v) {
		return nil
	}
	var cur any
	var owner attrOwner
	var ownerSeq sql.NullInt64
	err = in.tx.QueryRowContext(in.ctx, `SELECT t.`+attr+`, a.machine, a.seq FROM trajectories t
		LEFT JOIN hub_traj_attr a ON a.trajectory_id = t.id AND a.attr = ? WHERE t.id = ?`, attr, id).
		Scan(&cur, &owner.machine, &ownerSeq)
	if err != nil {
		return fmt.Errorf("hubsync: read trajectory %s: %w", attr, err)
	}
	owner.seq = ownerSeq.Int64
	if !takesAttr(cur, owner, in.machine, seq) {
		return nil
	}
	if _, err := in.tx.ExecContext(in.ctx, `UPDATE trajectories SET `+attr+` = ? WHERE id = ?`, v, id); err != nil {
		return fmt.Errorf("hubsync: set trajectory %s: %w", attr, err)
	}
	_, err = in.tx.ExecContext(in.ctx, `INSERT INTO hub_traj_attr (trajectory_id, attr, machine, seq) VALUES (?, ?, ?, ?)
		ON CONFLICT (trajectory_id, attr) DO UPDATE SET machine = excluded.machine, seq = excluded.seq`,
		id, attr, in.machine, seq)
	return err
}
