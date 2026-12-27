package hubsync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// ErrRejected is the hub refusing records of a request; Response.Rejected names them.
var ErrRejected = errors.New("hub rejects records")

// listSep separates the items of an SQL list.
const listSep = ", "

// tombstoneTables are the tables whose deletes travel as tombstones.
var tombstoneTables = []string{"findings", "review_runs", "usage"}

// insertDefaults are NOT NULL columns that never travel, with the value a new hub row gets.
var insertDefaults = map[string]map[string]string{
	"sessions": {"transcript_path": "''"},
}

// recordError is a fault of one record: it is rejected, not a server failure.
type recordError struct{ reason string }

func (e recordError) Error() string { return e.reason }

func rejectf(format string, args ...any) error { return recordError{fmt.Sprintf(format, args...)} }

// Ingest stores one request of machine in one transaction (BEGIN IMMEDIATE). Each item's source
// id, and every reference to a session or review run, gets the prefix "<machine>:", so two
// machines never collide. A row, also as a Parent, is only overwritten by an item of the same
// machine with a higher Seq than the one it came with, and keeps that machine and Seq as its origin.
// Trajectories are found or created by (repo, issue) and their attributes follow the rule of
// takesAttr. Log lines are kept once per (machine, file key, offset), and the machine's last_sent
// becomes now. The first item the hub cannot store is named in Response.Rejected, the whole
// request is rolled back and the error is ErrRejected.
func Ingest(ctx context.Context, db *sql.DB, machine string, req Request, now time.Time) (Response, error) {
	resp := Response{Protocol: ProtocolVersion}
	if machine == "" {
		return resp, errors.New("hubsync: ingest needs a machine")
	}
	tx, err := db.BeginTx(ctx, nil) // _txlock=immediate: BEGIN IMMEDIATE
	if err != nil {
		return resp, fmt.Errorf("hubsync: begin ingest: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	in := ingestRun{ctx: ctx, tx: tx, machine: machine, now: now}
	for i, it := range req.Items {
		err := in.item(it)
		if reason, ok := rejection(err); ok {
			resp.Rejected = []Rejected{{Index: i, Reason: reason}}
			return resp, ErrRejected
		}
		if err != nil {
			return resp, err
		}
	}
	if err := in.finish(req.Log); err != nil {
		return resp, err
	}
	if err := tx.Commit(); err != nil {
		return resp, fmt.Errorf("hubsync: commit ingest: %w", err)
	}
	return resp, nil
}

// rejection reports whether err is a fault of the record: a check of its own or a database
// constraint. Any other error is the hub's.
func rejection(err error) (string, bool) {
	var re recordError
	if errors.As(err, &re) {
		return re.reason, true
	}
	var se *sqlite.Error
	if errors.As(err, &se) && se.Code()&0xff == sqlite3.SQLITE_CONSTRAINT {
		return err.Error(), true
	}
	return "", false
}

// ingestRun is one Ingest in progress.
type ingestRun struct {
	ctx     context.Context
	tx      *sql.Tx
	machine string
	now     time.Time
}

// sourceKey is a row's natural key on the hub, the source id already prefixed.
type sourceKey struct{ source, id string }

func (in ingestRun) key(source, id string) sourceKey {
	return sourceKey{source: source, id: in.machine + ":" + id}
}

func lookupSpec(name string) (TableSpec, bool) {
	for _, s := range Tables {
		if s.Name == name {
			return s, true
		}
	}
	return TableSpec{}, false
}

func (in ingestRun) item(it Item) error {
	spec, ok := lookupSpec(it.Table)
	if !ok {
		return rejectf("unknown table %q", it.Table)
	}
	if spec.Name == tableTrajectories {
		return in.trajectory(spec, it)
	}
	if it.Source == "" || it.SourceID == "" {
		return rejectf("%s item without source or source id", it.Table)
	}
	key := in.key(it.Source, it.SourceID)
	if it.Deleted {
		return in.tombstone(spec, key, it.Seq)
	}
	return in.upsert(spec, key, it)
}

// stored is what the hub holds for a natural key: the row and the origin it came with.
type stored struct {
	id      int64
	found   bool
	machine sql.NullString
	seq     sql.NullInt64
}

// holds reports whether the stored row came from machine with a Seq of at least seq: an item of
// that machine with seq is then not newer.
func (s stored) holds(machine string, seq int64) bool {
	return s.found && s.machine.Valid && s.machine.String == machine && s.seq.Int64 >= seq
}

func (in ingestRun) existing(table string, key sourceKey) (stored, error) {
	var s stored
	err := in.tx.QueryRowContext(in.ctx, `SELECT t.id, o.machine, o.seq FROM `+table+` t
		LEFT JOIN hub_origin o ON o.tbl = ? AND o.row_id = t.id
		WHERE t.source = ? AND t.source_id = ?`, table, key.source, key.id).Scan(&s.id, &s.machine, &s.seq)
	if errors.Is(err, sql.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return s, fmt.Errorf("hubsync: find %s: %w", table, err)
	}
	s.found = true
	return s, nil
}

// tombstone deletes the row unless it came from this machine with a higher Seq.
func (in ingestRun) tombstone(spec TableSpec, key sourceKey, seq int64) error {
	if !slices.Contains(tombstoneTables, spec.Name) {
		return rejectf("tombstone for %s, which has none", spec.Name)
	}
	row, err := in.existing(spec.Name, key)
	if err != nil || !row.found || row.holds(in.machine, seq) {
		return err
	}
	if _, err := in.tx.ExecContext(in.ctx, `DELETE FROM `+spec.Name+` WHERE id = ?`, row.id); err != nil {
		return fmt.Errorf("hubsync: delete %s: %w", spec.Name, err)
	}
	_, err = in.tx.ExecContext(in.ctx, `DELETE FROM hub_origin WHERE tbl = ? AND row_id = ?`, spec.Name, row.id)
	return err
}

// upsert writes the item's row and its origin; an item that is not newer than the row is ignored.
// A parent follows the same rule: it carries its state at its Seq, and one released from the
// quarantine later may be older than what the hub holds.
func (in ingestRun) upsert(spec TableSpec, key sourceKey, it Item) error {
	row, err := in.existing(spec.Name, key)
	if err != nil || row.holds(in.machine, it.Seq) {
		return err
	}
	args, err := in.values(spec, it)
	if err != nil {
		return err
	}
	var id int64
	args = append([]any{key.source, key.id}, args...)
	if err := in.tx.QueryRowContext(in.ctx, upsertSQL(spec), args...).Scan(&id); err != nil {
		return fmt.Errorf("hubsync: upsert %s: %w", spec.Name, err)
	}
	_, err = in.tx.ExecContext(in.ctx, `INSERT INTO hub_origin (tbl, row_id, machine, seq) VALUES (?, ?, ?, ?)
		ON CONFLICT (tbl, row_id) DO UPDATE SET machine = excluded.machine, seq = excluded.seq`,
		spec.Name, id, in.machine, it.Seq)
	return err
}

func refColumns(spec TableSpec) []string {
	cols := make([]string, 0, len(spec.Refs))
	for _, r := range spec.Refs {
		cols = append(cols, r.Column)
	}
	return cols
}

// upsertSQL inserts or updates a row by (source, source_id): the key, the columns, the ref
// columns, and on insert the defaults of insertDefaults. It returns the row id.
func upsertSQL(spec TableSpec) string {
	cols := slices.Concat(srcKey, spec.Columns, refColumns(spec))
	vals := make([]string, len(cols))
	sets := make([]string, 0, len(cols))
	for i, c := range cols {
		vals[i] = "?"
		if i >= len(srcKey) {
			sets = append(sets, c+" = excluded."+c)
		}
	}
	for c, v := range insertDefaults[spec.Name] {
		cols = append(cols, c)
		vals = append(vals, v)
	}
	return "INSERT INTO " + spec.Name + " (" + strings.Join(cols, listSep) + ") VALUES (" + strings.Join(vals, listSep) +
		") ON CONFLICT (source, source_id) DO UPDATE SET " + strings.Join(sets, listSep) + " RETURNING id"
}

// values are the item's column values and its resolved ref ids, in upsertSQL order.
func (in ingestRun) values(spec TableSpec, it Item) ([]any, error) {
	out := make([]any, 0, len(spec.Columns)+len(spec.Refs))
	for _, c := range spec.Columns {
		v, err := sqlValue(it.Fields[c])
		if err != nil {
			return nil, rejectf("%s.%s: %v", spec.Name, c, err)
		}
		out = append(out, v)
	}
	for _, r := range spec.Refs {
		ref, ok := it.Refs[r.Name]
		if !ok {
			out = append(out, nil)
			continue
		}
		id, err := in.resolve(r, ref)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

// resolve finds the hub id of the parent a Ref names; a trajectory is created when missing.
func (in ingestRun) resolve(spec RefSpec, ref Ref) (int64, error) {
	if ref.Table != spec.Table {
		return 0, rejectf("ref %s names table %q, want %s", spec.Name, ref.Table, spec.Table)
	}
	if spec.Table == tableTrajectories {
		return in.ensureTrajectory(ref.Repo, ref.Issue)
	}
	key := in.key(ref.Source, ref.SourceID)
	row, err := in.existing(spec.Table, key)
	if err != nil {
		return 0, err
	}
	if !row.found {
		return 0, rejectf("unknown %s %s/%s", spec.Table, key.source, key.id)
	}
	return row.id, nil
}

func (in ingestRun) ensureTrajectory(repo string, issue int) (int64, error) {
	if repo == "" || issue < 1 {
		return 0, rejectf("trajectory needs a repo and an issue above 0; got %q, %d", repo, issue)
	}
	return telemetry.EnsureTrajectoryTx(in.ctx, in.tx, repo, issue, in.now)
}

// sqlValue turns a JSON-decoded field into a value for the driver: a whole number becomes an
// int64. An object or array is a fault of the record.
func sqlValue(v any) (any, error) {
	switch x := v.(type) {
	case nil, string, bool, int64:
		return v, nil
	case int:
		return int64(x), nil
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1<<53 {
			return int64(x), nil
		}
		return x, nil
	default:
		return nil, fmt.Errorf("unsupported value of type %T", v)
	}
}

// finish stores the log lines and the machine's last_sent.
func (in ingestRun) finish(lines []LogLine) error {
	for _, l := range lines {
		if _, err := in.tx.ExecContext(in.ctx, `INSERT OR IGNORE INTO hub_levellog
			(machine, repo, file_key, byte_offset, component, at, line) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			in.machine, l.Repo, l.FileKey, l.Offset, l.Component, stamp(l.At), l.Line); err != nil {
			return fmt.Errorf("hubsync: store log line: %w", err)
		}
	}
	_, err := in.tx.ExecContext(in.ctx, `INSERT INTO hub_machines (machine, last_sent) VALUES (?, ?)
		ON CONFLICT (machine) DO UPDATE SET last_sent = excluded.last_sent`, in.machine, stamp(in.now))
	if err != nil {
		return fmt.Errorf("hubsync: store last_sent: %w", err)
	}
	return nil
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }
