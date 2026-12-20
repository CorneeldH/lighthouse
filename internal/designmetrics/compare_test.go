package designmetrics

import (
	"reflect"
	"testing"
)

const month08 = "2026-08"

func TestNotable(t *testing.T) {
	cases := []struct {
		name                       string
		base, cur, thresh, minimum float64
		want                       bool
	}{
		{"below threshold", 10000, 11000, 0.2, 500, false},
		{"at threshold and min_delta", 2500, 3000, 0.2, 500, true},
		{"above threshold under min_delta", 1000, 1400, 0.2, 500, false},
		{"base zero, under min_delta", 0, 499, 0.2, 500, false},
		{"base zero, at min_delta", 0, 500, 0.2, 500, true},
		{"decrease counts", 10000, 7000, 0.2, 500, true},
		{"no change", 10, 10, 0, 0, false},
		{"zero to zero without floors", 0, 0, 0, 0, false},
		{"base zero, any shift without floors", 0, 1, 0, 0, true},
		{"no change with a delta floor", 10, 10, 0, 1, false},
	}
	for _, c := range cases {
		if got := Notable(c.base, c.cur, c.thresh, c.minimum); got != c.want {
			t.Errorf("%s: Notable(%v, %v, %v, %v) = %v, want %v", c.name, c.base, c.cur, c.thresh, c.minimum, got, c.want)
		}
	}
}

// settledRound is a fresh scheduled round with decision niets and hotspots top10.
func settledRound(id string, top10 float64) Round {
	return Round{Subject: id, Fresh: true, Decision: DecisionNothing, Heads: map[string]float64{hotspotsAxis: top10}, Pairs: 1}
}

func hotspotsRound(top10 float64) RoundResult {
	return RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{hotspotsMeasured(top10, 1)}}
}

func TestCompareHotspots(t *testing.T) {
	open := settledRound("3", 20000)
	open.Decision = ""
	stale := settledRound("4", 20000)
	stale.Fresh = false
	notMeasured := settledRound("5", 0)
	notMeasured.Heads = map[string]float64{}
	cases := []struct {
		name string
		h    History
		cur  float64
		want Verdict
	}{
		{"first round", History{}, 1000, Verdict{First: true}},
		{"only an open round is no base", History{Rounds: []Round{open}}, 20000, Verdict{First: true}},
		{"below threshold", History{Rounds: []Round{settledRound("1", 10000)}}, 11000, Verdict{}},
		{"above threshold under min_delta", History{Rounds: []Round{settledRound("1", 1000)}}, 1400, Verdict{}},
		{"base zero, min_delta decides", History{Rounds: []Round{settledRound("1", 0)}}, 600,
			Verdict{Notable: []Finding{{Axis: hotspotsAxis, Base: 0, Current: 600}}}},
		{"decrease counts", History{Rounds: []Round{settledRound("1", 10000)}}, 7000,
			Verdict{Notable: []Finding{{Axis: hotspotsAxis, Base: 10000, Current: 7000}}}},
		{"open round is skipped, the jump still stands out",
			History{Rounds: []Round{open, settledRound("1", 10000)}}, 20000,
			Verdict{Notable: []Finding{{Axis: hotspotsAxis, Base: 10000, Current: 20000}}}},
		{"stale round is skipped as base",
			History{Rounds: []Round{stale, settledRound("1", 10000)}}, 20000,
			Verdict{Notable: []Finding{{Axis: hotspotsAxis, Base: 10000, Current: 20000}}}},
		{"axis not measured in the base", History{Rounds: []Round{notMeasured, settledRound("1", 10000)}}, 20000, Verdict{}},
	}
	for _, c := range cases {
		if got := Compare(c.h, hotspotsRound(c.cur), DefaultConfig(), true); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
}

func TestCompareCurrentAxisNotMeasured(t *testing.T) {
	rr := RoundResult{Tree: Tree{Fresh: true}, Results: []Result{{Axis: hotspotsAxis, Status: StatusNotMeasured, Reason: "x"}}}
	h := History{Rounds: []Round{settledRound("1", 10000)}}
	if got := Compare(h, rr, DefaultConfig(), true); !reflect.DeepEqual(got, Verdict{}) {
		t.Errorf("Compare = %+v, want an empty verdict", got)
	}
}

func TestCompareStaleRoundIsEmpty(t *testing.T) {
	h := History{Rounds: []Round{settledRound("1", 10000), settledRound("2", 10000), settledRound("3", 10000)}}
	rr := RoundResult{Results: []Result{changeAmpOf(ms(month11, 5, 20), ms(month10, 5, 6)), hotspotsMeasured(30000, 1)}}
	if got := Compare(h, rr, DefaultConfig(), false); !reflect.DeepEqual(got, Verdict{}) {
		t.Errorf("Compare on a stale round = %+v, want an empty verdict", got)
	}
	if got := Compare(History{}, rr, DefaultConfig(), false); !reflect.DeepEqual(got, Verdict{}) {
		t.Errorf("first Compare on a stale round = %+v, want an empty verdict", got)
	}
}

func TestCompareHotspotsStable(t *testing.T) {
	stale := settledRound("9", 50000)
	stale.Fresh = false
	open := settledRound("8", 10100)
	open.Decision = ""
	cases := []struct {
		name   string
		rounds []Round
		cur    float64
		stable bool
	}{
		{"three earlier rounds within the threshold", []Round{open, settledRound("2", 9900), settledRound("1", 10000)}, 10050, true},
		{"only two earlier rounds", []Round{settledRound("2", 9900), settledRound("1", 10000)}, 10050, false},
		{"a stale round does not count", []Round{stale, settledRound("2", 9900), settledRound("1", 10000)}, 10050, false},
		{"a stale round is skipped", []Round{settledRound("3", 10100), stale, settledRound("2", 9900), settledRound("1", 10000)}, 10050, true},
		{"one round off the oldest", []Round{settledRound("3", 13000), settledRound("2", 9900), settledRound("1", 10000)}, 10050, false},
		{"open rounds only: first round, never stable", []Round{open, open, open}, 10050, false},
	}
	for _, c := range cases {
		got := Compare(History{Rounds: c.rounds}, hotspotsRound(c.cur), DefaultConfig(), true)
		if isStable := reflect.DeepEqual(got.Stable, []string{hotspotsAxis}); isStable != c.stable {
			t.Errorf("%s: Stable = %v, want stable %v", c.name, got.Stable, c.stable)
		}
	}
}

// ms is the stats of one month with n PRs and the given p90.
func ms(month string, n int, p90 float64) MonthStats {
	if n == 0 {
		return MonthStats{Month: month}
	}
	return MonthStats{Month: month, N: n, Mean: p90 / 2, Median: p90 / 2, P90: p90}
}

// changeAmpOf is a measured change amplification result over the months, newest first.
func changeAmpOf(months ...MonthStats) Result {
	res := Result{Axis: changeAmpAxis, Status: StatusMeasured}
	for i := len(months) - 1; i >= 0; i-- {
		res.Scores = append(res.Scores, monthScores(months[i])...)
	}
	return res
}

func changeAmpRound(months ...MonthStats) RoundResult {
	return RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{changeAmpOf(months...)}}
}

func TestCompareChangeAmp(t *testing.T) {
	base := []Round{settledRound("1", 10000)}
	jump := []MonthStats{ms(month11, 5, 10), ms(month10, 5, 6), ms(month09, 5, 6)}
	cases := []struct {
		name   string
		h      History
		months []MonthStats
		want   Verdict
	}{
		{"first round covers the newest closed month", History{}, jump,
			Verdict{First: true, CoverMonth: month11}},
		{"uncovered month is compared with the month before",
			History{Rounds: base, Covered: map[string]bool{month10: true}}, jump,
			Verdict{Notable: []Finding{{Axis: changeAmpAxis, Month: month11, Base: 6, Current: 10}}, CoverMonth: month11}},
		{"no covered month at all", History{Rounds: base}, jump,
			Verdict{Notable: []Finding{{Axis: changeAmpAxis, Month: month11, Base: 6, Current: 10}}, CoverMonth: month11}},
		{"weekly rhythm: newest month covered compares nothing, not an older month",
			History{Rounds: base, Covered: map[string]bool{month11: true}}, jump, Verdict{}},
		{"a shift under min_delta", History{Rounds: base},
			[]MonthStats{ms(month11, 5, 7), ms(month10, 5, 6)}, Verdict{CoverMonth: month11}},
		{"newest month without PRs is covered, never notable", History{Rounds: base},
			[]MonthStats{ms(month11, 0, 0), ms(month10, 5, 6)}, Verdict{CoverMonth: month11}},
		{"month before without PRs", History{Rounds: base},
			[]MonthStats{ms(month11, 5, 20), ms(month10, 0, 0)}, Verdict{CoverMonth: month11}},
		{"an open round leaves the month uncovered: compared again",
			History{Rounds: append([]Round{{Subject: "2", Fresh: true, Heads: map[string]float64{}}}, base...)}, jump,
			Verdict{Notable: []Finding{{Axis: changeAmpAxis, Month: month11, Base: 6, Current: 10}}, CoverMonth: month11}},
	}
	for _, c := range cases {
		if got := Compare(c.h, changeAmpRound(c.months...), DefaultConfig(), true); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
}

func TestCompareChangeAmpNotMeasuredCoversNothing(t *testing.T) {
	rr := RoundResult{Tree: Tree{Fresh: true}, Results: []Result{{Axis: changeAmpAxis, Status: StatusNotMeasured}}}
	if got := Compare(History{}, rr, DefaultConfig(), true); !reflect.DeepEqual(got, Verdict{First: true}) {
		t.Errorf("Compare = %+v, want First without a cover month", got)
	}
}

func TestCompareChangeAmpStable(t *testing.T) {
	base := []Round{settledRound("1", 10000)}
	covered := map[string]bool{month11: true}
	cases := []struct {
		name   string
		h      History
		months []MonthStats
		stable bool
	}{
		{"four months within the threshold",
			History{Rounds: base, Covered: covered},
			[]MonthStats{ms(month11, 5, 6), ms(month10, 4, 6), ms(month09, 6, 7), ms(month08, 5, 6)}, true},
		{"three months is not enough",
			History{Rounds: base, Covered: covered},
			[]MonthStats{ms(month11, 5, 6), ms(month10, 4, 6), ms(month09, 6, 7)}, false},
		{"the fourth month comes from the history",
			History{Rounds: base, Covered: covered, Months: []Month{{Month: month08, N: 5, P90: 6}}},
			[]MonthStats{ms(month11, 5, 6), ms(month10, 4, 6), ms(month09, 6, 7)}, true},
		{"a month without PRs blocks stable",
			History{Rounds: base, Covered: covered},
			[]MonthStats{ms(month11, 5, 6), ms(month10, 0, 0), ms(month09, 6, 7), ms(month08, 5, 6)}, false},
		{"a month without PRs blocks stable, also when the values are close",
			History{Rounds: base, Covered: covered},
			[]MonthStats{ms(month11, 5, 1), ms(month10, 0, 0), ms(month09, 6, 1), ms(month08, 5, 1)}, false},
		{"one month off the oldest",
			History{Rounds: base, Covered: covered},
			[]MonthStats{ms(month11, 5, 12), ms(month10, 4, 6), ms(month09, 6, 7), ms(month08, 5, 6)}, false},
		{"never stable in the first round",
			History{},
			[]MonthStats{ms(month11, 5, 6), ms(month10, 4, 6), ms(month09, 6, 7), ms(month08, 5, 6)}, false},
	}
	for _, c := range cases {
		got := Compare(c.h, changeAmpRound(c.months...), DefaultConfig(), true)
		if isStable := reflect.DeepEqual(got.Stable, []string{changeAmpAxis}); isStable != c.stable {
			t.Errorf("%s: Stable = %v, want stable %v", c.name, got.Stable, c.stable)
		}
	}
}

func TestMinDeltaForDuplication(t *testing.T) {
	cfg := DefaultConfig()
	if got := minDeltaFor(cfg, duplicationAxis); got != cfg.MinDelta.Duplication {
		t.Fatalf("minDeltaFor = %v, want %v", got, cfg.MinDelta.Duplication)
	}
	if Notable(0.038, 0.041, cfg.Threshold, minDeltaFor(cfg, duplicationAxis)) {
		t.Errorf("0,038 -> 0,041 must not stand out")
	}
	if !Notable(0.05, 0.08, cfg.Threshold, minDeltaFor(cfg, duplicationAxis)) {
		t.Errorf("0,05 -> 0,08 must stand out")
	}
}

// importsRound is a fresh settled round with an imports head.
func importsRound(id string, violations float64) Round {
	return Round{Subject: id, Fresh: true, Decision: DecisionNothing, Heads: map[string]float64{importsAxis: violations}, Pairs: pairsNotMeasured}
}

// noContractsRound is a fresh settled round whose imports axis had no contracts.
func noContractsRound(id string) Round {
	return Round{Subject: id, Fresh: true, Decision: DecisionNothing, Heads: map[string]float64{},
		Statuses: map[string]Status{importsAxis: StatusNoContracts}, Pairs: pairsNotMeasured}
}

// Classification: comparison. Fails if a round without contracts is read as 0 violations: then the
// drop from 10 stands out, or four such rounds count as stable.
func TestImportsNoContractsNeverNotable(t *testing.T) {
	noContracts := RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{{Axis: importsAxis, Status: StatusNoContracts}}}
	h := History{Rounds: []Round{importsRound("3", 10), importsRound("2", 10), importsRound("1", 10)}}
	if got := Compare(h, noContracts, DefaultConfig(), true); !reflect.DeepEqual(got, Verdict{}) {
		t.Errorf("Compare without contracts = %+v, want an empty verdict", got)
	}
	h = History{Rounds: []Round{noContractsRound("3"), noContractsRound("2"), noContractsRound("1")}}
	if got := Compare(h, noContracts, DefaultConfig(), true); !reflect.DeepEqual(got, Verdict{}) {
		t.Errorf("Compare of rounds without contracts = %+v, want an empty verdict", got)
	}
	measured := RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{importsMeasured(ContractCount{Name: contractCLI, Violations: 0})}}
	if got := Compare(h, measured, DefaultConfig(), true); len(got.Stable) != 0 || len(got.Notable) != 0 {
		t.Errorf("Compare after rounds without contracts = %+v, want nothing stable or notable", got)
	}
}

func TestCompareImports(t *testing.T) {
	cfg := DefaultConfig()
	if got := minDeltaFor(cfg, importsAxis); got != cfg.MinDelta.Imports {
		t.Fatalf("minDeltaFor = %v, want %v", got, cfg.MinDelta.Imports)
	}
	h := History{Rounds: []Round{importsRound("1", 3)}}
	jump := RoundResult{Tree: Tree{SHA: treeSHA, Fresh: true}, Results: []Result{importsMeasured(ContractCount{Name: contractCLI, Violations: 6})}}
	want := []Finding{{Axis: importsAxis, Base: 3, Current: 6}}
	if got := Compare(h, jump, cfg, true); !reflect.DeepEqual(got.Notable, want) {
		t.Errorf("Notable = %+v, want %+v", got.Notable, want)
	}
}
