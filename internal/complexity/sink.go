package complexity

import "fmt"

// Sink keeps what Run and Show print, as data and without the maxHard cut-off of the text, for
// the JSON form of the CLI. A nil *Sink keeps nothing.
type Sink struct {
	Hard      []HardFinding
	Rises     []CounterFinding
	Drops     []CounterFinding
	Hints     []string
	Counters  []CounterRow
	Unchecked []string
}

// HardFinding is one function above the hard limit of its axis.
type HardFinding struct {
	Lang  Lang   `json:"lang"` // lighthouse: allow-language
	File  string `json:"file"`
	Line  int    `json:"line"`
	Func  string `json:"func"`
	Axis  Axis   `json:"axis"`
	Score int    `json:"score"`
	Limit int    `json:"limit"`
}

// CounterFinding is a counter that rose above or dropped below its baseline. Line is its line
// in BaselineFile; Repeated holds the repeated strings behind a rise of repeated_strings, as the
// text form prints them.
type CounterFinding struct {
	Counter  string
	Line     int
	Measured int
	Baseline int
	Repeated []string
}

// CounterRow is one counter of show; Baseline is nil when the baseline holds no value for it.
type CounterRow struct {
	Lang       Lang   `json:"lang"` // lighthouse: allow-language
	Counter    string `json:"counter"`
	Measured   int    `json:"measured"`
	Baseline   *int   `json:"baseline"`
	Measurable bool   `json:"measurable"`
}

func (k *Sink) addHard(hard []Score) {
	if k == nil {
		return
	}
	for _, sc := range hard {
		k.Hard = append(k.Hard, HardFinding{sc.Lang, sc.File, sc.Line, sc.Func, sc.Axis, sc.Score, hardLimit(sc.Axis)})
	}
}

func (k *Sink) addRise(f CounterFinding) {
	if k != nil {
		k.Rises = append(k.Rises, f)
	}
}

func (k *Sink) addDrop(f CounterFinding) {
	if k != nil {
		k.Drops = append(k.Drops, f)
	}
}

func (k *Sink) addHint(s string) {
	if k != nil {
		k.Hints = append(k.Hints, s)
	}
}

func (k *Sink) addCounter(r CounterRow) {
	if k != nil {
		k.Counters = append(k.Counters, r)
	}
}

func (k *Sink) addUnchecked(reason string) {
	if k != nil {
		k.Unchecked = append(k.Unchecked, reason)
	}
}

// hint writes one hint line to stdout and keeps it, without its newline.
func (s session) hint(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	_, _ = fmt.Fprintln(s.env.Stdout, line)
	s.env.Sink.addHint(line)
}

// counterFinding is the counter a of lang measured against its baseline.
func counterFinding(b Baseline, l Lang, a Axis, measured, base Counts) CounterFinding { // lighthouse: allow-language
	return CounterFinding{Counter: string(l) + "." + counterKey(a), Line: baselineLine(b, l, a),
		Measured: measured.get(a), Baseline: base.get(a)}
}

// counterRow is the counter a of lang as show prints it.
func (s session) counterRow(l Lang, a Axis, measured, base Counts, hasBase bool) CounterRow { // lighthouse: allow-language
	row := CounterRow{Lang: l, Counter: counterKey(a), Measured: measured.get(a), Measurable: !s.notMeasured(l, a)}
	if hasBase && base.has(a) {
		n := base.get(a)
		row.Baseline = &n
	}
	return row
}
