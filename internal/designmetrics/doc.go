package designmetrics

// This file builds the machine-readable form of a round and of the report: the same values that
// FormatRound and FormatReportAxis print, read from the same RoundResult and History.

// Diff units: a difference is a percentage of the previous value, or an absolute difference when
// the axis counts (imports) or the previous value is 0.
const (
	DiffPercent  = "percent"
	DiffAbsolute = "absolute"
)

// RoundDoc is one measured round as `design-metrics measure --json` prints it. Empty lists are
// empty, never nil.
type RoundDoc struct {
	Axes []ResultDoc `json:"axes"`
}

// ResultDoc is what one axis found: its status, the reason it could not measure, its headline
// (nil when it has none, as for change amplification without PRs) and its detail lines.
type ResultDoc struct {
	Axis   string   `json:"axis"`
	Status Status   `json:"status"`
	Reason string   `json:"reason"`
	Head   *float64 `json:"head"`
	Detail []string `json:"detail"`
}

// ReportDoc is the report as `design-metrics report --json` prints it. Latest is the newest
// scheduled round, nil without one; Manual is the newest manual round, only when it is newer than
// Latest, as the text shows it.
type ReportDoc struct {
	Latest *RoundRefDoc    `json:"latest"`
	Axes   []AxisReportDoc `json:"axes"`
	Manual *ManualDoc      `json:"manual"`
}

// RoundRefDoc is the date of a stored round and what is wrong with it: not fresh (frozen tree)
// and open (no decision yet).
type RoundRefDoc struct {
	Date  string `json:"date"`
	Fresh bool   `json:"fresh"`
	Open  bool   `json:"open"`
}

// ManualDoc is the newest manual round with the axes the text names for it.
type ManualDoc struct {
	RoundRefDoc
	Axes []AxisReportDoc `json:"axes"`
}

// AxisReportDoc is the report of one axis. Status is StatusMeasured, StatusNotMeasured or
// StatusNoContracts; Head, Previous and Diff are nil when the text shows no value. The other fields belong to one
// axis each: Lines and Clones to duplication, Contracts to imports, Month and Months to change
// amplification, Pairs to hotspots.
type AxisReportDoc struct {
	Axis      string          `json:"axis"`
	Status    Status          `json:"status"`
	Head      *float64        `json:"head"`
	Previous  *float64        `json:"previous,omitempty"`
	Diff      *float64        `json:"diff,omitempty"`
	DiffUnit  string          `json:"diff_unit,omitempty"`
	Lines     *float64        `json:"lines,omitempty"`
	Clones    *float64        `json:"clones,omitempty"`
	Contracts []ContractDoc   `json:"contracts,omitempty"`
	Pairs     *float64        `json:"pairs,omitempty"`
	Month     string          `json:"month,omitempty"`
	Months    []MonthStatsDoc `json:"months,omitempty"`
}

// ContractDoc is the number of imports that break one contract.
type ContractDoc struct {
	Name       string  `json:"name"`
	Violations float64 `json:"violations"`
}

// MonthStatsDoc is the change amplification of one month; only N is set when N is 0.
type MonthStatsDoc struct {
	Month      string  `json:"month"`
	N          int     `json:"n"`
	Mean       float64 `json:"mean"`
	Median     float64 `json:"median"`
	P90        float64 `json:"p90"`
	ShareOver5 float64 `json:"share_over_5"`
}

// Doc is the machine-readable form of rr: per axis what FormatRound prints.
func (rr RoundResult) Doc() RoundDoc {
	doc := RoundDoc{Axes: make([]ResultDoc, 0, len(rr.Results))}
	for _, res := range rr.Results {
		detail := res.Detail
		if detail == nil {
			detail = []string{}
		}
		doc.Axes = append(doc.Axes, ResultDoc{Axis: res.Axis, Status: res.Status, Reason: res.Reason,
			Head: res.Head, Detail: detail})
	}
	return doc
}

// ReportDocAxis is the machine-readable form of FormatReportAxis for the stored rounds of h, for
// one axis or for all when axis is "".
func ReportDocAxis(h History, axis string) ReportDoc {
	doc := ReportDoc{Axes: []AxisReportDoc{}}
	if len(h.Rounds) > 0 {
		ref := roundRef(h.Rounds[0])
		doc.Latest = &ref
	}
	want := func(name string) bool { return axis == "" || axis == name }
	for _, name := range []string{duplicationAxis, importsAxis, changeAmpAxis, hotspotsAxis} {
		if !want(name) {
			continue
		}
		if name == changeAmpAxis {
			doc.Axes = append(doc.Axes, changeAmpDoc(h.Months))
			continue
		}
		doc.Axes = append(doc.Axes, headReportDoc(name, h.Rounds))
	}
	if h.Manual != nil && (len(h.Rounds) == 0 || h.Manual.At.After(h.Rounds[0].At)) {
		doc.Manual = manualDoc(*h.Manual, axis)
	}
	return doc
}

func roundRef(r Round) RoundRefDoc {
	return RoundRefDoc{Date: r.At.UTC().Format(dateLayout), Fresh: r.Fresh,
		Open: r.Decision == "" || r.Decision == DecisionOpen}
}

// headReportDoc is headReport as a document: the headline of axis in the newest round against the
// round before it that measured it, with the values behind it.
func headReportDoc(axis string, rounds []Round) AxisReportDoc {
	d := AxisReportDoc{Axis: axis, Status: StatusNotMeasured}
	if len(rounds) == 0 {
		return d
	}
	cur, ok := rounds[0].Heads[axis]
	if !ok {
		if rounds[0].Statuses[axis] == StatusNoContracts {
			d.Status = StatusNoContracts
		}
		return d
	}
	d.Status, d.Head = StatusMeasured, &cur
	if prev, found := previousHead(rounds[1:], axis); found {
		diff, unit := headDiffValue(axis, prev, cur)
		d.Previous, d.Diff, d.DiffUnit = &prev, &diff, unit
	}
	addAxisExtras(&d, rounds[0])
	return d
}

// addAxisExtras adds the values the text shows after the headline of d.Axis in round r.
func addAxisExtras(d *AxisReportDoc, r Round) {
	switch d.Axis {
	case duplicationAxis:
		if r.Dup != nil {
			lines, clones := r.Dup.Lines, r.Dup.Clones
			d.Lines, d.Clones = &lines, &clones
		}
	case importsAxis:
		for _, c := range r.Contracts {
			d.Contracts = append(d.Contracts, ContractDoc(c))
		}
	case hotspotsAxis:
		if r.Pairs >= 0 {
			pairs := r.Pairs
			d.Pairs = &pairs
		}
	}
}

// changeAmpDoc is changeAmpReport as a document: the p90 of the newest month with PRs against the
// month with PRs before it, and the table per month.
func changeAmpDoc(months []Month) AxisReportDoc {
	d := AxisReportDoc{Axis: changeAmpAxis, Status: StatusNotMeasured}
	if len(months) == 0 {
		return d
	}
	d.Status = StatusMeasured
	var withPRs []Month
	for _, m := range months {
		d.Months = append(d.Months, MonthStatsDoc(m))
		if m.N > 0 {
			withPRs = append(withPRs, m)
		}
	}
	if len(withPRs) == 0 {
		return d
	}
	head := withPRs[0].P90
	d.Head, d.Month = &head, withPRs[0].Month
	if len(withPRs) > 1 {
		prev := withPRs[1].P90
		diff, unit := diffValue(prev, head)
		d.Previous, d.Diff, d.DiffUnit = &prev, &diff, unit
	}
	return d
}

// manualDoc is manualLine as a document: the axes with a headline in the manual round, or with
// StatusNoContracts.
func manualDoc(r Round, axis string) *ManualDoc {
	m := &ManualDoc{RoundRefDoc: roundRef(r), Axes: []AxisReportDoc{}}
	for _, name := range []string{duplicationAxis, importsAxis, hotspotsAxis} {
		if axis != "" && axis != name {
			continue
		}
		if v, ok := r.Heads[name]; ok {
			d := AxisReportDoc{Axis: name, Status: StatusMeasured, Head: &v}
			addAxisExtras(&d, r)
			m.Axes = append(m.Axes, d)
		} else if r.Statuses[name] == StatusNoContracts {
			m.Axes = append(m.Axes, AxisReportDoc{Axis: name, Status: StatusNoContracts})
		}
	}
	return m
}
