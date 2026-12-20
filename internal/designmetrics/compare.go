package designmetrics

// This file decides which axes of a round stand out against the basis and which are stable
// (spec §5.3, §7). It is a pure function of the history, the round and the config.

import (
	"math"
	"sort"
)

// Finding is one axis that stands out. Month is set for change amplification: the month that was
// compared with the month before it.
type Finding struct {
	Axis, Month   string
	Base, Current float64
}

// Verdict is the outcome of Compare. First says that there is no basis round yet; CoverMonth is the
// month this round compared (or, in the first round, the newest closed month), "" when none.
type Verdict struct {
	First      bool
	Notable    []Finding
	Stable     []string
	CoverMonth string
}

// Notable reports whether cur stands out against base: a nonzero absolute shift of at least
// minDelta and, unless base is 0, a relative shift of at least threshold. Both directions count;
// no shift never stands out, also with min_delta and threshold 0.
func Notable(base, cur, threshold, minDelta float64) bool {
	d := math.Abs(cur - base)
	if d == 0 || d < minDelta {
		return false
	}
	return base == 0 || d/math.Abs(base) >= threshold
}

// Compare holds the round rr against the history. A stale round (fresh false) gives an empty
// Verdict: a frozen measurement never stands out, is never stable and covers no month. The basis
// is the newest scheduled round that is fresh and settled (decision gepubliceerd or niets); an open
// round is never the basis, so a jump it saw stands out again. Without a basis the round is First:
// nothing stands out, nothing is stable, and change amplification covers its newest closed month.
func Compare(h History, rr RoundResult, cfg Config, fresh bool) Verdict {
	if !fresh {
		return Verdict{}
	}
	base, hasBase := basisRound(h.Rounds)
	c := comparison{h: h, cfg: cfg, base: base, v: Verdict{First: !hasBase}}
	for _, res := range rr.Results {
		if res.Status != StatusMeasured {
			continue // an axis not measured now never stands out and is never stable
		}
		if res.Axis == changeAmpAxis {
			c.months(res)
		} else {
			c.head(res)
		}
	}
	return c.v
}

// basisRound returns the newest fresh, settled round.
func basisRound(rounds []Round) (Round, bool) {
	for _, r := range rounds {
		if r.Fresh && (r.Decision == DecisionPublished || r.Decision == DecisionNothing) {
			return r, true
		}
	}
	return Round{}, false
}

// minDeltaFor returns the absolute lower bound of axis.
func minDeltaFor(cfg Config, axis string) float64 {
	switch axis {
	case changeAmpAxis:
		return cfg.MinDelta.ChangeAmp
	case hotspotsAxis:
		return cfg.MinDelta.Hotspots
	case duplicationAxis:
		return cfg.MinDelta.Duplication
	case importsAxis:
		return cfg.MinDelta.Imports
	}
	return 0
}

type comparison struct {
	h    History
	cfg  Config
	base Round
	v    Verdict
}

func (c *comparison) notable(axis string, base, cur float64) bool {
	return Notable(base, cur, c.cfg.Threshold, minDeltaFor(c.cfg, axis))
}

// head compares an axis with a run-level headline against the basis round. An axis the basis did
// not measure does not stand out: a jump is never silently taken as the new level.
func (c *comparison) head(res Result) {
	if res.Head == nil || c.v.First {
		return
	}
	cur := *res.Head
	if b, ok := c.base.Heads[res.Axis]; ok && c.notable(res.Axis, b, cur) {
		c.v.Notable = append(c.v.Notable, Finding{Axis: res.Axis, Base: b, Current: cur})
	}
	values := []float64{cur}
	for _, r := range c.h.Rounds {
		if v, ok := r.Heads[res.Axis]; ok && r.Fresh && len(values) < c.cfg.StableRounds {
			values = append(values, v)
		}
	}
	if c.withinOldest(res.Axis, values) {
		c.v.Stable = append(c.v.Stable, res.Axis)
	}
}

// withinOldest reports whether values (newest first) hold StableRounds values that all lie within
// the threshold of the oldest.
func (c *comparison) withinOldest(axis string, values []float64) bool {
	if len(values) < c.cfg.StableRounds {
		return false
	}
	oldest := values[len(values)-1]
	for _, v := range values[:len(values)-1] {
		if c.notable(axis, oldest, v) {
			return false
		}
	}
	return true
}

// months compares change amplification per month: the newest closed month, when it is newer than
// every covered month, against the month before it (both with PRs). Only the newest month is a
// candidate, so a weekly rhythm never walks back to older uncovered months.
func (c *comparison) months(res Result) {
	cur := monthsOf(res)
	if len(cur) == 0 {
		return
	}
	newest := cur[0]
	if c.v.First {
		c.v.CoverMonth = newest.Month
		return
	}
	if newerThanCovered(newest.Month, c.h.Covered) {
		c.v.CoverMonth = newest.Month
		if len(cur) > 1 && newest.N > 0 && cur[1].N > 0 && c.notable(changeAmpAxis, cur[1].P90, newest.P90) {
			c.v.Notable = append(c.v.Notable, Finding{Axis: changeAmpAxis, Month: newest.Month, Base: cur[1].P90, Current: newest.P90})
		}
	}
	if c.monthsStable(mergeMonths(cur, c.h.Months)) {
		c.v.Stable = append(c.v.Stable, changeAmpAxis)
	}
}

// monthsStable reports whether the newest StableRounds months all have PRs and lie within the
// threshold of the oldest of them. A month without PRs counts as not measured.
func (c *comparison) monthsStable(months []MonthStats) bool {
	if len(months) < c.cfg.StableRounds {
		return false
	}
	values := make([]float64, 0, c.cfg.StableRounds)
	for _, m := range months[:c.cfg.StableRounds] {
		if m.N == 0 {
			return false
		}
		values = append(values, m.P90)
	}
	return c.withinOldest(changeAmpAxis, values)
}

func newerThanCovered(month string, covered map[string]bool) bool {
	for m := range covered {
		if m >= month {
			return false
		}
	}
	return true
}

// monthsOf reads N and P90 per month from the scores of a change amplification result, newest first.
func monthsOf(res Result) []MonthStats {
	byMonth := map[string]*MonthStats{}
	for _, s := range res.Scores {
		if s.Period == "" || s.Value == nil {
			continue
		}
		m, ok := byMonth[s.Period]
		if !ok {
			m = &MonthStats{Month: s.Period}
			byMonth[s.Period] = m
		}
		switch s.Name {
		case nameMonthN:
			m.N = int(*s.Value)
		case nameMonthP90:
			m.P90 = *s.Value
		}
	}
	out := make([]MonthStats, 0, len(byMonth))
	for _, m := range byMonth {
		out = append(out, *m)
	}
	return sortNewestFirst(out)
}

// mergeMonths adds the stored months that the round does not hold, newest first.
func mergeMonths(cur []MonthStats, stored []Month) []MonthStats {
	seen := make(map[string]bool, len(cur))
	out := append([]MonthStats(nil), cur...)
	for _, m := range cur {
		seen[m.Month] = true
	}
	for _, m := range stored {
		if !seen[m.Month] {
			out = append(out, MonthStats{Month: m.Month, N: m.N, P90: m.P90})
		}
	}
	return sortNewestFirst(out)
}

func sortNewestFirst(ms []MonthStats) []MonthStats {
	sort.Slice(ms, func(i, j int) bool { return ms[i].Month > ms[j].Month })
	return ms
}
