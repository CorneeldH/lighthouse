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
	if got != "change amp.       niet gemeten\nhotspots          niet gemeten\n" {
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
