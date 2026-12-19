package hubsync

import (
	"encoding/json"
	"fmt"
	"slices"
)

// unit is one thing a request carries: an exported item, a released quarantine entry, or a log
// line. Parents are not units: each batch places the parents its items need (see outbox).
type unit struct {
	item     Item
	isItem   bool
	released *Quarantined // set for an item taken back out of the quarantine
	line     LogLine
	end      int64 // for a log line: the offset after it
	size     int   // JSON bytes it adds to a request, comma included
}

func itemUnit(it Item, released *Quarantined) unit {
	return unit{item: it, isItem: true, released: released, size: encodedSize(it)}
}

func logUnit(l LogLine, end int64) unit {
	return unit{line: l, end: end, size: encodedSize(l)}
}

func encodedSize(v any) int {
	b, _ := json.Marshal(v) // plain data: Marshal cannot fail
	return len(b) + 1
}

// exported reports whether the unit is an item of this export, the only kind that moves the rows
// cursor.
func (u unit) exported() bool { return u.isItem && u.released == nil }

// batch is the units of one request, in export order. A probe is sent even without units, to hear
// the hub's version.
type batch struct {
	units []unit
	probe bool
}

// halves splits b for a 413.
func (b batch) halves() (batch, batch) {
	m := len(b.units) / 2
	return batch{units: slices.Clone(b.units[:m])}, batch{units: slices.Clone(b.units[m:])}
}

// rowsTracker holds the rows cursor below every exported Seq that is neither confirmed nor set
// aside (quarantined). Parents are not in Seq order, so the cursor is the end of the settled
// prefix, not the highest confirmed Seq.
type rowsTracker struct {
	seqs    []int64 // every Seq of the export range, ascending
	settled map[int64]bool
	next    int // seqs[:next] are all settled
}

func newRowsTracker(seqs []int64) *rowsTracker {
	slices.Sort(seqs)
	return &rowsTracker{seqs: seqs, settled: map[int64]bool{}}
}

func (t *rowsTracker) settle(seq int64) { t.settled[seq] = true }

// cursor is the highest Seq with every Seq up to it settled, or 0 when the first is not.
func (t *rowsTracker) cursor() int64 {
	for t.next < len(t.seqs) && t.settled[t.seqs[t.next]] {
		t.next++
	}
	if t.next == 0 {
		return 0
	}
	return t.seqs[t.next-1]
}

// entryKey identifies one version of a row: its natural key and its Seq.
func entryKey(it Item) string { return fmt.Sprintf("%s@%d", itemKey(it), it.Seq) }

// outbox holds the parents the exported items may need, by key, and the parents set aside.
type outbox struct {
	parents map[string]Item
	skip    map[string]bool
}

func newOutbox(items []Item) *outbox {
	o := &outbox{parents: map[string]Item{}, skip: map[string]bool{}}
	for _, it := range items {
		if it.Parent {
			o.parents[itemKey(it)] = it
		}
	}
	return o
}

// needed returns the parents of u not in done, each before the items that point at it.
func (o *outbox) needed(u unit, done map[string]bool) []Item {
	if !u.isItem {
		return nil
	}
	var out []Item
	o.collect(u.item, done, map[string]bool{}, &out)
	return out
}

func (o *outbox) collect(it Item, done, local map[string]bool, out *[]Item) {
	for _, name := range sortedRefNames(it.Refs) {
		k := refKey(it.Refs[name])
		p, ok := o.parents[k]
		if !ok || done[k] || local[k] || o.skip[k] {
			continue
		}
		local[k] = true
		o.collect(p, done, local, out)
		*out = append(*out, p)
	}
}

// expand lays out the items of b with their parents. from[i] is the unit index of items[i], or
// -1 for a parent placed as context. A parent that is a unit itself is placed once, as the unit.
func (o *outbox) expand(b batch) (items []Item, from []int) {
	items, from = []Item{}, []int{}
	done := map[string]bool{}
	for i, u := range b.units {
		if !u.isItem {
			continue
		}
		for _, p := range o.needed(u, done) {
			done[itemKey(p)] = true
			items, from = append(items, p), append(from, -1)
		}
		done[itemKey(u.item)] = true
		items, from = append(items, u.item), append(from, i)
	}
	return items, from
}

// logLines lists the log lines of b.
func logLines(b batch) []LogLine {
	lines := []LogLine{}
	for _, u := range b.units {
		if !u.isItem {
			lines = append(lines, u.line)
		}
	}
	return lines
}

// packer fills batches up to MaxRequestBytes, parents included.
type packer struct {
	o        *outbox
	overhead int
	out      []batch
	cur      batch
	size     int
	done     map[string]bool
}

func newPacker(o *outbox, overhead int) *packer {
	return &packer{o: o, overhead: overhead, size: overhead, done: map[string]bool{}}
}

// add puts u in the current batch, or starts a new one when it does not fit. A unit too large on
// its own still gets a batch: the hub's 413 then quarantines it.
func (p *packer) add(u unit) {
	parents := p.o.needed(u, p.done)
	if len(p.cur.units) > 0 && p.size+u.size+sizeOf(parents) > MaxRequestBytes {
		p.flush()
		parents = p.o.needed(u, p.done)
	}
	for _, it := range parents {
		p.done[itemKey(it)] = true
	}
	if u.isItem {
		p.done[itemKey(u.item)] = true
	}
	p.cur.units = append(p.cur.units, u)
	p.size += u.size + sizeOf(parents)
}

func (p *packer) flush() {
	if len(p.cur.units) > 0 {
		p.out = append(p.out, p.cur)
	}
	p.cur, p.size, p.done = batch{}, p.overhead, map[string]bool{}
}

// batches closes the current batch and returns them all.
func (p *packer) batches() []batch {
	p.flush()
	return p.out
}

func sizeOf(items []Item) int {
	n := 0
	for _, it := range items {
		n += encodedSize(it)
	}
	return n
}
