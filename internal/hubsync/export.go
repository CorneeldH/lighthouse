package hubsync

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// tableTrajectories is the name of the trajectories table.
const tableTrajectories = "trajectories"

// PathRoots are the directories a stored path is made relative to: DataDir for review and finding
// records, RepoDir for a plan path.
type PathRoots struct {
	DataDir, RepoDir string
}

// Export returns every row and tombstone of the synced tables with sync_seq > after, in ascending
// Seq, read in one snapshot. Rows that belong to a run (run_id set) are left out. Before each item
// that points at a parent (session, trajectory) it places that parent, in its current state and
// marked Parent, once per batch. No local id travels: parents are named by natural key.
func Export(ctx context.Context, db *sql.DB, after int64, roots PathRoots) ([]Item, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("hubsync: begin export: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := querier{ctx: ctx, tx: tx, roots: roots}
	var items []Item
	for _, spec := range Tables {
		rows, err := q.rows(spec, "t.sync_seq > ?", after)
		if err != nil {
			return nil, err
		}
		items = append(items, rows...)
	}
	stones, err := q.tombstones(after)
	if err != nil {
		return nil, err
	}
	items = append(items, stones...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Seq < items[j].Seq })
	return q.withParents(items)
}

type querier struct {
	ctx   context.Context
	tx    *sql.Tx
	roots PathRoots
}

func specOf(name string) TableSpec {
	for _, s := range Tables {
		if s.Name == name {
			return s
		}
	}
	panic("hubsync: unknown table " + name)
}

// hasRunID reports whether the table has a run_id column. Every such table lists run_id in
// Excluded (the id never travels), so Excluded doubles as the marker; the rows of a run stay local.
func hasRunID(spec TableSpec) bool { return slices.Contains(spec.Excluded, "run_id") }

// selectSQL selects sync_seq, the key, the columns and the natural key of each ref's parent.
func selectSQL(spec TableSpec, where string) string {
	cols := []string{"t.sync_seq"}
	for _, c := range spec.Key {
		cols = append(cols, "t."+c)
	}
	for _, c := range spec.Columns {
		cols = append(cols, "t."+c)
	}
	var joins []string
	for i, r := range spec.Refs {
		alias := fmt.Sprintf("r%d", i)
		for _, c := range specOf(r.Table).Key {
			cols = append(cols, alias+"."+c)
		}
		joins = append(joins, fmt.Sprintf("LEFT JOIN %s %s ON %s.id = t.%s", r.Table, alias, alias, r.Column))
	}
	if hasRunID(spec) {
		where += " AND t.run_id IS NULL"
	}
	return "SELECT " + strings.Join(cols, ", ") + " FROM " + spec.Name + " t " + strings.Join(joins, " ") +
		" WHERE " + where + " ORDER BY t.sync_seq"
}

func (q querier) rows(spec TableSpec, where string, args ...any) ([]Item, error) {
	items, err := q.scanRows(spec, where, args)
	if err != nil {
		return nil, fmt.Errorf("hubsync: export %s: %w", spec.Name, err)
	}
	return items, nil
}

func (q querier) scanRows(spec TableSpec, where string, args []any) ([]Item, error) {
	rs, err := q.tx.QueryContext(q.ctx, selectSQL(spec, where), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	width := 1 + len(spec.Key) + len(spec.Columns)
	for _, r := range spec.Refs {
		width += len(specOf(r.Table).Key)
	}
	var items []Item
	for rs.Next() {
		vals := make([]any, width)
		ptrs := make([]any, width)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return nil, err
		}
		items = append(items, q.item(spec, vals))
	}
	return items, rs.Err()
}

// item builds an Item from one scanned row laid out as selectSQL selects it.
func (q querier) item(spec TableSpec, vals []any) Item {
	seq, _ := vals[0].(int64)
	it := Item{Seq: seq, Table: spec.Name, Fields: map[string]any{}}
	vals = vals[1:]
	key := vals[:len(spec.Key)]
	vals = vals[len(spec.Key):]
	if isSourceKey(spec) {
		it.Source, _ = key[0].(string)
		it.SourceID, _ = key[1].(string)
	} else {
		for i, c := range spec.Key {
			it.Fields[c] = key[i]
		}
	}
	for i, c := range spec.Columns {
		v := vals[i]
		if slices.Contains(spec.Paths, c) {
			p, _ := v.(string)
			v = RelPath(p, q.root(spec))
		}
		it.Fields[c] = v
	}
	vals = vals[len(spec.Columns):]
	for _, r := range spec.Refs {
		n := len(specOf(r.Table).Key)
		if ref, ok := makeRef(r.Table, vals[:n]); ok {
			if it.Refs == nil {
				it.Refs = map[string]Ref{}
			}
			it.Refs[r.Name] = ref
		}
		vals = vals[n:]
	}
	return it
}

func (q querier) root(spec TableSpec) string {
	if spec.Name == tableTrajectories {
		return q.roots.RepoDir
	}
	return q.roots.DataDir
}

func isSourceKey(spec TableSpec) bool { return slices.Equal(spec.Key, srcKey) }

// makeRef builds the Ref for a parent table from its natural-key values; false when they are NULL.
func makeRef(table string, key []any) (Ref, bool) {
	if key[0] == nil {
		return Ref{}, false
	}
	if isSourceKey(specOf(table)) {
		s, _ := key[0].(string)
		id, _ := key[1].(string)
		return Ref{Table: table, Source: s, SourceID: id}, true
	}
	repo, _ := key[0].(string)
	issue, _ := key[1].(int64)
	return Ref{Table: table, Repo: repo, Issue: int(issue)}, true
}

func (q querier) tombstones(after int64) ([]Item, error) {
	items, err := q.scanTombstones(after)
	if err != nil {
		return nil, fmt.Errorf("hubsync: export tombstones: %w", err)
	}
	return items, nil
}

func (q querier) scanTombstones(after int64) ([]Item, error) {
	rs, err := q.tx.QueryContext(q.ctx, `SELECT seq, tbl, source, source_id FROM sync_tombstones WHERE seq > ? ORDER BY seq`, after)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rs.Close() }()
	var items []Item
	for rs.Next() {
		it := Item{Deleted: true}
		if err := rs.Scan(&it.Seq, &it.Table, &it.Source, &it.SourceID); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rs.Err()
}

// itemKey identifies a row (or a tombstone) on the line by its natural key.
func itemKey(it Item) string {
	if it.Deleted {
		return "del|" + it.Table + "|" + it.Source + "|" + it.SourceID
	}
	if it.Table == tableTrajectories {
		return fmt.Sprintf("%s|%v|%v", it.Table, it.Fields["repo"], it.Fields["issue"])
	}
	return it.Table + "|" + it.Source + "|" + it.SourceID
}

func refKey(r Ref) string {
	if r.Table == tableTrajectories {
		return fmt.Sprintf("%s|%v|%v", r.Table, r.Repo, int64(r.Issue))
	}
	return r.Table + "|" + r.Source + "|" + r.SourceID
}

// parentWhere finds the row a Ref names.
func parentWhere(r Ref) (string, []any) {
	if r.Table == tableTrajectories {
		return "t.repo = ? AND t.issue = ?", []any{r.Repo, r.Issue}
	}
	return "t.source = ? AND t.source_id = ?", []any{r.Source, r.SourceID}
}

// withParents places each item's parents (current state, Parent set) before it, once per batch.
// A parent that is also a batch item is sent once, as the parent.
func (q querier) withParents(items []Item) ([]Item, error) {
	e := &expander{q: q, done: map[string]bool{}, out: make([]Item, 0, len(items))}
	for _, it := range items {
		if e.done[itemKey(it)] {
			continue
		}
		e.done[itemKey(it)] = true
		if err := e.place(it); err != nil {
			return nil, err
		}
	}
	return e.out, nil
}

type expander struct {
	q    querier
	done map[string]bool
	out  []Item
}

// place appends it after its not yet placed parents.
func (e *expander) place(it Item) error {
	for _, name := range sortedRefNames(it.Refs) {
		if err := e.placeParent(it.Refs[name]); err != nil {
			return err
		}
	}
	e.out = append(e.out, it)
	return nil
}

func (e *expander) placeParent(ref Ref) error {
	if e.done[refKey(ref)] {
		return nil
	}
	where, args := parentWhere(ref)
	rows, err := e.q.rows(specOf(ref.Table), where, args...)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return fmt.Errorf("hubsync: export: %s %s has no row", ref.Table, refKey(ref))
	}
	parent := rows[0]
	parent.Parent = true
	e.done[refKey(ref)] = true
	return e.place(parent)
}

func sortedRefNames(m map[string]Ref) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
