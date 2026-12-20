package designmetrics

import (
	"strings"
	"testing"
	"time"
)

// Classification: cli-output (exact text) over a fixed History. These tests fail if the report
// stops showing n = 0 as "geen PR's", drops the previous round or the difference, prints a stale or
// open round without its addition, or mixes the manual round into the scheduled comparison.

var reportAt = time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)

func reportHistory() History {
	return History{
		Rounds: []Round{
			{Subject: "7", At: reportAt, Fresh: true, Decision: DecisionNothing, Heads: map[string]float64{hotspotsAxis: 18440}, Pairs: 12},
			{Subject: "6", At: reportAt.AddDate(0, 0, -7), Fresh: true, Decision: DecisionNothing, Heads: map[string]float64{hotspotsAxis: 17900}, Pairs: 11},
		},
		Months: []Month{
			{Month: "2026-11", N: 41, Mean: 4.8, Median: 3, P90: 11, ShareOver5: 0.24},
			{Month: "2026-10", N: 38, Mean: 4.1, Median: 3, P90: 9, ShareOver5: 0.2},
			{Month: "2026-09", N: 0},
		},
	}
}

func TestFormatReportExact(t *testing.T) {
	want := strings.Join([]string{
		"laatste geplande ronde  2026-12-14",
		"duplicatie        niet gemeten",
		"importlagen       niet gemeten",
		"change amp.       p90 11 (2026-11; vorige 9, +22,2 %)",
		"                  2026-11  n 41 · gem. 4,8 · med. 3 · p90 11 · >5: 24 %",
		"                  2026-10  n 38 · gem. 4,1 · med. 3 · p90 9 · >5: 20 %",
		"                  2026-09  geen PR's",
		"hotspots          top10 18 440 (vorige 17 900, +3,0 %) · 12 paren samen veranderend",
		"",
	}, "\n")
	if got := FormatReport(reportHistory(), nil, DefaultConfig()); got != want {
		t.Errorf("report =\n%s\nwant\n%s", got, want)
	}
}

func TestFormatReportMonthWithoutPRsIsNotZero(t *testing.T) {
	h := History{Months: []Month{{Month: "2026-11"}}}
	got := FormatReport(h, nil, DefaultConfig())
	if !strings.Contains(got, "change amp.       geen PR's\n") || strings.Contains(got, "p90 0") {
		t.Errorf("report = %q, want geen PR's and no p90 0", got)
	}
}

func TestFormatReportStaleAndOpenRound(t *testing.T) {
	h := reportHistory()
	h.Rounds[0].Fresh, h.Rounds[0].Decision = false, ""
	got := FormatReport(h, nil, DefaultConfig())
	if !strings.Contains(got, "laatste geplande ronde  2026-12-14 (verouderd, open)\n") {
		t.Errorf("report = %q, want verouderd and open on the round line", got)
	}
}

func TestFormatReportNoPreviousRound(t *testing.T) {
	h := reportHistory()
	h.Rounds = h.Rounds[:1]
	h.Months = h.Months[:1]
	got := FormatReport(h, nil, DefaultConfig())
	for _, want := range []string{"(2026-11; nog geen vorige ronde)", "top10 18 440 (nog geen vorige ronde) · 12 paren"} {
		if !strings.Contains(got, want) {
			t.Errorf("report = %q, want %q", got, want)
		}
	}
}

func TestFormatReportManualRoundOnOwnLine(t *testing.T) {
	h := reportHistory()
	h.Manual = &Round{Subject: "cli-o/r-x", At: reportAt.AddDate(0, 0, 1), Fresh: true, Decision: "",
		Heads: map[string]float64{hotspotsAxis: 20000}, Pairs: 13}
	got := FormatReport(h, nil, DefaultConfig())
	if want := "handmatig         2026-12-15 (open)  hotspots top10 20 000 · 13 paren samen veranderend\n"; !strings.HasSuffix(got, want) {
		t.Errorf("report = %q, want suffix %q", got, want)
	}
	if !strings.Contains(got, "top10 18 440 (vorige 17 900") {
		t.Errorf("report = %q: the scheduled comparison must not use the manual round", got)
	}
}

func TestFormatReportOlderManualRoundIsHidden(t *testing.T) {
	h := reportHistory()
	h.Manual = &Round{At: reportAt.AddDate(0, 0, -1), Heads: map[string]float64{hotspotsAxis: 1}}
	if got := FormatReport(h, nil, DefaultConfig()); strings.Contains(got, "handmatig") {
		t.Errorf("report = %q, an older manual round has no line", got)
	}
}

func TestFormatReportOneAxis(t *testing.T) {
	got := FormatReportAxis(reportHistory(), nil, DefaultConfig(), hotspotsAxis)
	if strings.Contains(got, "change amp.") || !strings.Contains(got, "hotspots") {
		t.Errorf("report = %q, want only hotspots", got)
	}
}

func TestFormatReportEmptyHistoryIsNotMeasured(t *testing.T) {
	got := FormatReport(History{}, nil, DefaultConfig())
	if got != "duplicatie        niet gemeten\nimportlagen       niet gemeten\nchange amp.       niet gemeten\nhotspots          niet gemeten\n" {
		t.Errorf("report = %q", got)
	}
}

func TestFormatRoundShowsHeadDetailAndReason(t *testing.T) {
	head := 11.0
	rr := RoundResult{Results: []Result{
		{Axis: changeAmpAxis, Status: StatusMeasured, Head: &head, Detail: []string{"2026-11  n 4"}},
		{Axis: hotspotsAxis, Status: StatusNotMeasured, Reason: "git stuk"},
	}}
	want := "change amp.       p90 11\n                    2026-11  n 4\nhotspots          niet gemeten: git stuk\n"
	if got := FormatRound(rr); got != want {
		t.Errorf("round =\n%q\nwant\n%q", got, want)
	}
}

func TestFormatRoundNoPRsHasNoHead(t *testing.T) {
	rr := RoundResult{Results: []Result{{Axis: changeAmpAxis, Status: StatusMeasured}}}
	if got := FormatRound(rr); got != "change amp.       geen PR's\n" {
		t.Errorf("round = %q", got)
	}
}

func TestDiffTextFromZeroIsAbsolute(t *testing.T) {
	if got := diffText(0, 3); got != "+3" {
		t.Errorf("diff = %q, want +3", got)
	}
}

// Classification: formatting. Fails if the absolute difference from a base of 0 ignores the
// decimals of the axis, so a ratio step 0 -> 0,041 reads +0.
func TestDiffDecimalsFromZeroKeepsDecimals(t *testing.T) {
	if got := diffDecimals(0, 0.041, headDecimals(duplicationAxis)); got != "+0,041" {
		t.Errorf("diff = %q, want +0,041", got)
	}
}

func TestFormatReportUnstoredRoundIsCurrent(t *testing.T) {
	head, pairs := 20000.0, 9.0
	rr := RoundResult{Tree: Tree{Fresh: false}, Results: []Result{{Axis: hotspotsAxis, Status: StatusMeasured, Head: &head,
		Scores: []Score{{Name: namePairs, Value: &pairs}}}}}
	got := FormatReport(reportHistory(), &rr, DefaultConfig())
	for _, want := range []string{"laatste geplande ronde  huidige meting (verouderd)\n",
		"top10 20 000 (vorige 18 440, +8,5 %) · 9 paren samen veranderend\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("report = %q, want %q", got, want)
		}
	}
}

func dupRound(subject string, ratio float64, d *DupCounts) Round {
	return Round{Subject: subject, At: reportAt, Fresh: true, Decision: DecisionNothing,
		Heads: map[string]float64{duplicationAxis: ratio}, Dup: d, Pairs: pairsNotMeasured}
}

func TestReportDuplicationLine(t *testing.T) {
	h := History{Rounds: []Round{dupRound("2", 0.041, &DupCounts{Lines: 1912, Clones: 147}), dupRound("1", 0.038, nil)}}
	want := "duplicatie        ratio 0,041  (vorige 0,038, +7,9 %)   1 912 regels in 147 klonen\n"
	if got := FormatReportAxis(h, nil, DefaultConfig(), duplicationAxis); !strings.HasSuffix(got, want) {
		t.Errorf("report = %q, want suffix %q", got, want)
	}
	h.Rounds = h.Rounds[:1]
	want = "duplicatie        ratio 0,041  (nog geen vorige ronde)   1 912 regels in 147 klonen\n"
	if got := FormatReportAxis(h, nil, DefaultConfig(), duplicationAxis); !strings.HasSuffix(got, want) {
		t.Errorf("report = %q, want suffix %q", got, want)
	}
	if got := FormatReportAxis(History{}, nil, DefaultConfig(), duplicationAxis); got != "duplicatie        niet gemeten\n" {
		t.Errorf("report = %q", got)
	}
}

func TestReportDuplicationOrderAndManual(t *testing.T) {
	h := reportHistory()
	h.Rounds[0].Heads[duplicationAxis] = 0.041
	got := FormatReport(h, nil, DefaultConfig())
	if i, j := strings.Index(got, "hotspots "), strings.Index(got, "duplicatie "); j < 0 || i < j {
		t.Errorf("report = %q, want duplicatie before hotspots", got)
	}
	h.Manual = &Round{At: reportAt.AddDate(0, 0, 1), Fresh: true, Heads: map[string]float64{duplicationAxis: 0.05}, Pairs: pairsNotMeasured}
	if got := FormatReport(h, nil, DefaultConfig()); !strings.Contains(got, "handmatig         2026-12-15 (open)  duplicatie ratio 0,050\n") {
		t.Errorf("report = %q, want manual duplication", got)
	}
}

func TestFormatRoundDuplicationHeadKeepsDecimals(t *testing.T) {
	rr := RoundResult{Results: []Result{duplicationMeasured(0.041, 1912, 147)}}
	if got := FormatRound(rr); !strings.HasPrefix(got, "duplicatie        ratio 0,041\n") {
		t.Errorf("round = %q", got)
	}
}

func TestDupOfScoresNeedsLinesAndClones(t *testing.T) {
	v := 5.0
	for name, scores := range map[string][]Score{
		"geen scores":         nil,
		"alleen lines":        {{Name: nameDupLines, Value: &v}},
		"alleen clones":       {{Name: nameDupClones, Value: &v}},
		"lines zonder waarde": {{Name: nameDupLines}, {Name: nameDupClones, Value: &v}},
	} {
		if got := dupOfScores(scores); got != nil {
			t.Errorf("%s: dupOfScores = %+v, want nil", name, got)
		}
	}
	got := dupOfScores([]Score{{Name: nameDupLines, Value: &v}, {Name: nameDupClones, Value: &v}})
	if got == nil || got.Lines != 5 || got.Clones != 5 {
		t.Errorf("dupOfScores = %+v", got)
	}
}

func importsReportRound(subject string, counts ...ContractCount) Round {
	rd := Round{Subject: subject, At: reportAt, Fresh: true, Decision: DecisionNothing, Heads: map[string]float64{}, Pairs: pairsNotMeasured}
	addResult(&rd, importsMeasured(counts...))
	return rd
}

// Classification: formatting. Fails if the imports line loses its contract summary, prints the
// difference as a percentage, or shows a round without contracts as 0.
func TestReportImportsLine(t *testing.T) {
	cur := importsReportRound("2", ContractCount{Name: contractCLI, Violations: 3}, ContractCount{Name: contractStore, Violations: 0})
	h := History{Rounds: []Round{cur, importsReportRound("1", ContractCount{Name: contractCLI, Violations: 3})}}
	want := "importlagen       3 overtredingen (vorige 3, 0)   cli boven de kern: 3 · store kent de forge niet: 0\n"
	if got := FormatReportAxis(h, nil, DefaultConfig(), importsAxis); !strings.HasSuffix(got, want) {
		t.Errorf("report = %q, want suffix %q", got, want)
	}
	h.Rounds[1] = importsReportRound("1", ContractCount{Name: contractCLI, Violations: 2})
	want = "importlagen       3 overtredingen (vorige 2, +1)   cli boven de kern: 3 · store kent de forge niet: 0\n"
	if got := FormatReportAxis(h, nil, DefaultConfig(), importsAxis); !strings.HasSuffix(got, want) {
		t.Errorf("report = %q, want suffix %q", got, want)
	}
	h.Rounds = []Round{noContractsRound("3"), cur}
	if got := FormatReportAxis(h, nil, DefaultConfig(), importsAxis); !strings.HasSuffix(got, "importlagen       geen contracten\n") {
		t.Errorf("report = %q, want geen contracten", got)
	}
}

func TestReportImportsCurrentRoundWithoutContracts(t *testing.T) {
	rr := RoundResult{Tree: Tree{Fresh: true}, Results: []Result{{Axis: importsAxis, Status: StatusNoContracts}}}
	got := FormatReportAxis(History{}, &rr, DefaultConfig(), importsAxis)
	if !strings.HasSuffix(got, "importlagen       geen contracten\n") || strings.Contains(got, "0 overtredingen") {
		t.Errorf("report = %q, want geen contracten", got)
	}
	if got := FormatRound(rr); got != "importlagen       geen contracten\n" {
		t.Errorf("round = %q", got)
	}
}

func TestReportImportsManual(t *testing.T) {
	h := History{Manual: &Round{At: reportAt, Fresh: true, Heads: map[string]float64{importsAxis: 3},
		Contracts: []ContractCount{{Name: contractCLI, Violations: 3}}, Pairs: pairsNotMeasured}}
	want := "handmatig         2026-12-14 (open)  importlagen 3 overtredingen   cli boven de kern: 3\n"
	if got := FormatReport(h, nil, DefaultConfig()); !strings.HasSuffix(got, want) {
		t.Errorf("report = %q, want suffix %q", got, want)
	}
}

func TestReportManualWithoutContracts(t *testing.T) {
	r := noContractsRound("m")
	r.At, r.Decision = reportAt, ""
	want := "handmatig         2026-12-14 (open)  importlagen geen contracten\n"
	if got := FormatReport(History{Manual: &r}, nil, DefaultConfig()); !strings.HasSuffix(got, want) {
		t.Errorf("report = %q, want suffix %q", got, want)
	}
}
