package designmetrics

// This file formats rounds and the report for the CLI. All text is user-facing Dutch.

import (
	"fmt"
	"strings"
)

const (
	labelWidth     = 18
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
var axisLabels = map[string]string{changeAmpAxis: "change amp.", hotspotsAxis: "hotspots"}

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
	}
	return formatNL(v, 0)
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
func diffText(base, cur float64) string {
	if base == 0 {
		return signed(cur-base, 0)
	}
	return signed((cur-base)/base*100, 1) + " %"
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
	if axis == "" || axis == changeAmpAxis {
		b.WriteString(changeAmpReport(h.Months))
	}
	if axis == "" || axis == hotspotsAxis {
		b.WriteString(hotspotsReport(rounds))
	}
	if h.Manual != nil && (len(h.Rounds) == 0 || h.Manual.At.After(h.Rounds[0].At)) {
		b.WriteString(manualLine(*h.Manual, axis))
	}
	return b.String()
}

// roundOf turns a measured round into a Round without a time; the report calls it the current measurement.
func roundOf(rr RoundResult) Round {
	rd := Round{Fresh: rr.Tree.Fresh, Decision: DecisionNothing, Heads: map[string]float64{}, Pairs: pairsNotMeasured}
	for _, res := range rr.Results {
		if res.Axis == hotspotsAxis && res.Head != nil {
			rd.Heads[hotspotsAxis] = *res.Head
		}
		for _, s := range res.Scores {
			if s.Name == namePairs && s.Value != nil {
				rd.Pairs = *s.Value
			}
		}
	}
	return rd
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
	if v, ok := r.Heads[hotspotsAxis]; ok && (axis == "" || axis == hotspotsAxis) {
		line += "  " + axisLabel(hotspotsAxis) + " " + headText(hotspotsAxis, v) + pairsText(r.Pairs)
	}
	return line + "\n"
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

// hotspotsReport is the headline of the newest round against the round before it that measured it.
func hotspotsReport(rounds []Round) string {
	label := fmt.Sprintf("%-*s", labelWidth, axisLabel(hotspotsAxis))
	if len(rounds) == 0 {
		return label + textNotMeasure + "\n"
	}
	cur, ok := rounds[0].Heads[hotspotsAxis]
	if !ok {
		return label + textNotMeasure + "\n"
	}
	line := label + headText(hotspotsAxis, cur)
	prev, found := previousHead(rounds[1:], hotspotsAxis)
	if found {
		line += " (vorige " + formatNL(prev, 0) + ", " + diffText(prev, cur) + ")"
	} else {
		line += " (" + textNoPrevious + ")"
	}
	return line + pairsText(rounds[0].Pairs) + "\n"
}

func previousHead(rounds []Round, axis string) (float64, bool) {
	for _, r := range rounds {
		if v, ok := r.Heads[axis]; ok {
			return v, true
		}
	}
	return 0, false
}
