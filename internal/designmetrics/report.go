package designmetrics

// This file formats rounds and the report for the CLI. All text is user-facing Dutch.

import (
	"fmt"
	"strings"
)

const (
	labelWidth     = 18
	textNoContract = "geen contracten"
	textNotMeasure = "niet gemeten"
	textNoPRs      = "geen PR's"
	textNoPrevious = "nog geen vorige ronde"
	textStale      = "verouderd"
	textOpen       = "open"
	textManual     = "handmatig"
	dateLayout     = "2006-01-02"
	detailIndent   = "  "
)

// axisLabels is the report label of each axis.
var axisLabels = map[string]string{changeAmpAxis: "change amp.", hotspotsAxis: "hotspots", duplicationAxis: "duplicatie",
	importsAxis: "importlagen"}

func axisLabel(axis string) string {
	if l, ok := axisLabels[axis]; ok {
		return l
	}
	return axis
}

// headText is the headline of an axis result in words.
func headText(axis string, v float64) string {
	switch axis {
	case changeAmpAxis:
		return "p90 " + formatNL(v, 0)
	case hotspotsAxis:
		return "top10 " + formatNL(v, 0)
	case duplicationAxis:
		return "ratio " + formatNL(v, headDecimals(axis))
	case importsAxis:
		return formatNL(v, 0) + " overtredingen"
	}
	return formatNL(v, 0)
}

// headDecimals is the number of decimals of the headline of axis: a ratio below 1 needs three,
// formatting it with 0 would print 0.
func headDecimals(axis string) int {
	if axis == duplicationAxis {
		return 3
	}
	return 0
}

// headDiff is the difference of cur against prev for the report of axis. Imports is a count of
// violations: its difference is an absolute whole number, never a percentage.
func headDiff(axis string, prev, cur float64) string {
	if axis == importsAxis {
		return signed(cur-prev, 0)
	}
	return diffDecimals(prev, cur, headDecimals(axis))
}

// headDiffValue is the unrounded value and unit behind headDiff.
func headDiffValue(axis string, prev, cur float64) (float64, string) {
	if axis == importsAxis {
		return cur - prev, DiffAbsolute
	}
	return diffValue(prev, cur)
}

// diffValue is the unrounded value and unit behind diffDecimals.
func diffValue(base, cur float64) (float64, string) {
	if base == 0 {
		return cur - base, DiffAbsolute
	}
	return (cur - base) / base * 100, DiffPercent
}

// headGap is the text between the headline and the parenthesis with the previous value.
func headGap(axis string) string {
	if axis == duplicationAxis {
		return "  "
	}
	return " "
}

// FormatRound prints one measured round: per axis its headline and detail lines, or
// `niet gemeten: <reason>` for an axis that could not measure.
func FormatRound(rr RoundResult) string {
	var b strings.Builder
	for _, res := range rr.Results {
		fmt.Fprintf(&b, "%-*s%s\n", labelWidth, axisLabel(res.Axis), resultLine(res))
		for _, d := range res.Detail {
			b.WriteString(strings.Repeat(" ", labelWidth) + detailIndent + d + "\n")
		}
	}
	return b.String()
}

func resultLine(res Result) string {
	switch {
	case res.Status == StatusMeasured && res.Head != nil:
		return headText(res.Axis, *res.Head)
	case res.Status == StatusMeasured:
		return textNoPRs
	case res.Reason == "":
		return string(res.Status)
	}
	return string(res.Status) + ": " + res.Reason
}

// diffText is the difference of cur against base: `+7,9 %`, or the absolute difference when base is 0.
func diffText(base, cur float64) string { return diffDecimals(base, cur, 0) }

// diffDecimals is diffText with the decimals of an absolute difference.
func diffDecimals(base, cur float64, decimals int) string {
	v, unit := diffValue(base, cur)
	if unit == DiffAbsolute {
		return signed(v, decimals)
	}
	return signed(v, 1) + " %"
}

func signed(v float64, decimals int) string {
	s := formatNL(v, decimals)
	if v > 0 {
		return "+" + s
	}
	return s
}

// FormatReport prints per axis the headline, the previous scheduled round and the difference. rr is
// a round that is measured but not stored; nil reads the newest stored scheduled round. A manual
// round newer than the scheduled ones has a line of its own.
func FormatReport(h History, rr *RoundResult, cfg Config) string {
	return FormatReportAxis(h, rr, cfg, "")
}

// FormatReportAxis is FormatReport for one axis, or for all when axis is "".
// cfg is reserved: a later axis may mark a difference above cfg.Threshold.
func FormatReportAxis(h History, rr *RoundResult, _ Config, axis string) string {
	rounds := h.Rounds
	if rr != nil {
		rounds = append([]Round{roundOf(*rr)}, rounds...)
	}
	var b strings.Builder
	if len(rounds) > 0 {
		b.WriteString("laatste geplande ronde  " + roundTitle(rounds[0]) + "\n")
	}
	b.WriteString(axisReports(h, rounds, axis))
	if h.Manual != nil && (len(h.Rounds) == 0 || h.Manual.At.After(h.Rounds[0].At)) {
		b.WriteString(manualLine(*h.Manual, axis))
	}
	return b.String()
}

// axisReports is the report of each axis in report order, or of axis alone when it is set.
func axisReports(h History, rounds []Round, axis string) string {
	var b strings.Builder
	want := func(name string) bool { return axis == "" || axis == name }
	if want(duplicationAxis) {
		b.WriteString(headReport(duplicationAxis, rounds, dupText))
	}
	if want(importsAxis) {
		b.WriteString(headReport(importsAxis, rounds, contractsText))
	}
	if want(changeAmpAxis) {
		b.WriteString(changeAmpReport(h.Months))
	}
	if want(hotspotsAxis) {
		b.WriteString(headReport(hotspotsAxis, rounds, func(r Round) string { return pairsText(r.Pairs) }))
	}
	return b.String()
}

// roundOf turns a measured round into a Round without a time; the report calls it the current measurement.
func roundOf(rr RoundResult) Round {
	rd := Round{Fresh: rr.Tree.Fresh, Decision: DecisionNothing, Heads: map[string]float64{},
		Statuses: map[string]Status{}, Pairs: pairsNotMeasured}
	for _, res := range rr.Results {
		addResult(&rd, res)
	}
	return rd
}

// addResult copies the stored-round fields of one axis result into rd.
func addResult(rd *Round, res Result) {
	if rd.Statuses != nil {
		rd.Statuses[res.Axis] = res.Status
	}
	if res.Head != nil && res.Axis != changeAmpAxis {
		rd.Heads[res.Axis] = *res.Head
	}
	if res.Axis == duplicationAxis {
		rd.Dup = dupOfScores(res.Scores)
	}
	for _, s := range res.Scores {
		switch {
		case s.Value == nil:
		case s.Name == namePairs:
			rd.Pairs = *s.Value
		case s.Name == nameImportViolations:
			rd.Contracts = append(rd.Contracts, ContractCount{Name: s.Dimension, Violations: *s.Value})
		}
	}
}

// dupOfScores reads lines and clones from the scores of a duplication result; nil when either is missing.
func dupOfScores(scores []Score) *DupCounts {
	vals := map[string]float64{}
	for _, s := range scores {
		if s.Value != nil {
			vals[s.Name] = *s.Value
		}
	}
	l, okL := vals[nameDupLines]
	c, okC := vals[nameDupClones]
	if !okL || !okC {
		return nil
	}
	return &DupCounts{Lines: l, Clones: c}
}

// roundTitle is the date of a round and what is wrong with it: verouderd (frozen tree) and open
// (no decision yet).
func roundTitle(r Round) string {
	title := "huidige meting"
	if !r.At.IsZero() {
		title = r.At.UTC().Format(dateLayout)
	}
	var notes []string
	if !r.Fresh {
		notes = append(notes, textStale)
	}
	if r.Decision == "" || r.Decision == DecisionOpen {
		notes = append(notes, textOpen)
	}
	if len(notes) > 0 {
		title += " (" + strings.Join(notes, ", ") + ")"
	}
	return title
}

func manualLine(r Round, axis string) string {
	line := fmt.Sprintf("%-*s%s", labelWidth, textManual, roundTitle(r))
	for _, m := range []struct {
		axis  string
		extra func(Round) string
	}{
		{duplicationAxis, dupText},
		{importsAxis, contractsText},
		{hotspotsAxis, func(r Round) string { return pairsText(r.Pairs) }},
	} {
		if axis != "" && axis != m.axis {
			continue
		}
		if v, ok := r.Heads[m.axis]; ok {
			line += "  " + axisLabel(m.axis) + " " + headText(m.axis, v) + m.extra(r)
		} else if r.Statuses[m.axis] == StatusNoContracts {
			line += "  " + axisLabel(m.axis) + " " + textNoContract
		}
	}
	return line + "\n"
}

// dupText is the counts behind the duplication ratio, or nothing when the round stored none.
func dupText(r Round) string {
	if r.Dup == nil {
		return ""
	}
	return "   " + formatNL(r.Dup.Lines, 0) + " regels in " + formatNL(r.Dup.Clones, 0) + " klonen"
}

// contractsText is the violations per contract behind the imports headline.
func contractsText(r Round) string {
	if len(r.Contracts) == 0 {
		return ""
	}
	parts := make([]string, 0, len(r.Contracts))
	for _, c := range r.Contracts {
		parts = append(parts, c.Name+": "+formatNL(c.Violations, 0))
	}
	return "   " + strings.Join(parts, " · ")
}

func pairsText(pairs float64) string {
	if pairs < 0 {
		return ""
	}
	return " · " + formatNL(pairs, 0) + " paren samen veranderend"
}

// changeAmpReport is the headline of the newest month with PRs against the month before it, and the
// table per month.
func changeAmpReport(months []Month) string {
	label := fmt.Sprintf("%-*s", labelWidth, axisLabel(changeAmpAxis))
	if len(months) == 0 {
		return label + textNotMeasure + "\n"
	}
	var withPRs []Month
	for _, m := range months {
		if m.N > 0 {
			withPRs = append(withPRs, m)
		}
	}
	if len(withPRs) == 0 {
		return label + textNoPRs + "\n" + monthLines(months)
	}
	line := label + headText(changeAmpAxis, withPRs[0].P90) + " (" + withPRs[0].Month
	if len(withPRs) > 1 {
		line += "; vorige " + formatNL(withPRs[1].P90, 0) + ", " + diffText(withPRs[1].P90, withPRs[0].P90)
	} else {
		line += "; " + textNoPrevious
	}
	return line + ")\n" + monthLines(months)
}

func monthLines(months []Month) string {
	var b strings.Builder
	for _, m := range months {
		b.WriteString(strings.Repeat(" ", labelWidth) + monthDetail(MonthStats(m)) + "\n")
	}
	return b.String()
}

// headReport is the headline of axis in the newest round against the round before it that measured
// it; extra adds the text after it.
func headReport(axis string, rounds []Round, extra func(Round) string) string {
	label := fmt.Sprintf("%-*s", labelWidth, axisLabel(axis))
	if len(rounds) == 0 {
		return label + textNotMeasure + "\n"
	}
	cur, ok := rounds[0].Heads[axis]
	if !ok && rounds[0].Statuses[axis] == StatusNoContracts {
		return label + textNoContract + "\n"
	}
	if !ok {
		return label + textNotMeasure + "\n"
	}
	line := label + headText(axis, cur) + headGap(axis)
	if prev, found := previousHead(rounds[1:], axis); found {
		line += "(vorige " + formatNL(prev, headDecimals(axis)) + ", " + headDiff(axis, prev, cur) + ")"
	} else {
		line += "(" + textNoPrevious + ")"
	}
	return line + extra(rounds[0]) + "\n"
}

func previousHead(rounds []Round, axis string) (float64, bool) {
	for _, r := range rounds {
		if v, ok := r.Heads[axis]; ok {
			return v, true
		}
	}
	return 0, false
}
