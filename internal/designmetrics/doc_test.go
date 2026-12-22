package designmetrics

import (
	"encoding/json"
	"strings"
	"testing"
)

// Classification: cli-output (exact JSON) over a fixed History. These tests fail if the report
// document drops or renames a field, shows a value the text does not (or the other way round),
// gives imports a percentage instead of an absolute difference, mixes the manual round into the
// scheduled comparison, or lets a nil list become null.

func docHistory() History {
	return History{
		Rounds: []Round{
			{Subject: "7", At: reportAt, Fresh: false, Heads: map[string]float64{duplicationAxis: 0.625, importsAxis: 5, hotspotsAxis: 18000},
				Dup: &DupCounts{Lines: 1912, Clones: 147}, Pairs: 12,
				Contracts: []ContractCount{{Name: "cli", Violations: 2}, {Name: "store", Violations: 3}}},
			{Subject: "6", At: reportAt.AddDate(0, 0, -7), Fresh: true, Decision: DecisionNothing,
				Heads: map[string]float64{duplicationAxis: 0.5, importsAxis: 3, hotspotsAxis: 16000}, Pairs: 11},
		},
		Manual: &Round{At: reportAt.AddDate(0, 0, 1), Fresh: true, Heads: map[string]float64{hotspotsAxis: 19000},
			Pairs: pairsNotMeasured, Statuses: map[string]Status{importsAxis: StatusNoContracts}},
		Months: []Month{
			{Month: "2026-11", N: 41, Mean: 4.8, Median: 3, P90: 12, ShareOver5: 0.25},
			{Month: "2026-10", N: 38, Mean: 4.1, Median: 3, P90: 8, ShareOver5: 0.5},
			{Month: "2026-09", N: 0},
		},
	}
}

func marshalDoc(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestReportDocAxisGolden(t *testing.T) {
	h := docHistory()
	want := `{"latest":{"date":"2026-12-14","fresh":false,"open":true},"axes":[` +
		`{"axis":"duplication","status":"gemeten","head":0.625,"previous":0.5,"diff":25,"diff_unit":"percent","lines":1912,"clones":147},` +
		`{"axis":"imports","status":"gemeten","head":5,"previous":3,"diff":2,"diff_unit":"absolute","contracts":[{"name":"cli","violations":2},{"name":"store","violations":3}]},` +
		`{"axis":"change_amp","status":"gemeten","head":12,"previous":8,"diff":50,"diff_unit":"percent","month":"2026-11","months":[` +
		`{"month":"2026-11","n":41,"mean":4.8,"median":3,"p90":12,"share_over_5":0.25},` +
		`{"month":"2026-10","n":38,"mean":4.1,"median":3,"p90":8,"share_over_5":0.5},` +
		`{"month":"2026-09","n":0,"mean":0,"median":0,"p90":0,"share_over_5":0}]},` +
		`{"axis":"hotspots","status":"gemeten","head":18000,"previous":16000,"diff":12.5,"diff_unit":"percent","pairs":12}],` +
		`"manual":{"date":"2026-12-15","fresh":true,"open":true,"axes":[` +
		`{"axis":"imports","status":"geen contracten","head":null},{"axis":"hotspots","status":"gemeten","head":19000}]}}`
	if got := marshalDoc(t, ReportDocAxis(h, "")); got != want {
		t.Errorf("ReportDocAxis =\n%s\nwant\n%s", got, want)
	}
	// The text of the same History shows the same values.
	text := FormatReport(h, nil, DefaultConfig())
	for _, line := range []string{
		"laatste geplande ronde  2026-12-14 (verouderd, open)",
		"duplicatie        ratio 0,625  (vorige 0,500, +25,0 %)   1 912 regels in 147 klonen",
		"importlagen       5 overtredingen (vorige 3, +2)   cli: 2 · store: 3",
		"change amp.       p90 12 (2026-11; vorige 8, +50,0 %)",
		"hotspots          top10 18 000 (vorige 16 000, +12,5 %) · 12 paren samen veranderend",
		"handmatig         2026-12-15 (open)  importlagen geen contracten  hotspots top10 19 000",
	} {
		if !strings.Contains(text, line+"\n") {
			t.Errorf("text = %q, want line %q", text, line)
		}
	}
}

func TestReportDocAxisEmptyAndOneAxis(t *testing.T) {
	if got, want := marshalDoc(t, ReportDocAxis(History{}, "")),
		`{"latest":null,"axes":[{"axis":"duplication","status":"niet gemeten","head":null},`+
			`{"axis":"imports","status":"niet gemeten","head":null},{"axis":"change_amp","status":"niet gemeten","head":null},`+
			`{"axis":"hotspots","status":"niet gemeten","head":null}],"manual":null}`; got != want {
		t.Errorf("empty = %s, want %s", got, want)
	}
	h := docHistory()
	h.Months = []Month{{Month: "2026-11"}}
	if got, want := marshalDoc(t, ReportDocAxis(h, changeAmpAxis)),
		`{"latest":{"date":"2026-12-14","fresh":false,"open":true},"axes":[{"axis":"change_amp","status":"gemeten","head":null,`+
			`"months":[{"month":"2026-11","n":0,"mean":0,"median":0,"p90":0,"share_over_5":0}]}],`+
			`"manual":{"date":"2026-12-15","fresh":true,"open":true,"axes":[]}}`; got != want {
		t.Errorf("change_amp without PRs = %s, want %s", got, want)
	}
}

func TestRoundDocGolden(t *testing.T) {
	head := 0.041
	rr := RoundResult{Results: []Result{
		{Axis: changeAmpAxis, Status: StatusNotMeasured, Reason: "git stuk"},
		{Axis: duplicationAxis, Status: StatusMeasured, Head: &head, Detail: []string{"a.go:1 en b.go:1"}},
	}}
	want := `{"axes":[{"axis":"change_amp","status":"niet gemeten","reason":"git stuk","head":null,"detail":[]},` +
		`{"axis":"duplication","status":"gemeten","reason":"","head":0.041,"detail":["a.go:1 en b.go:1"]}]}`
	if got := marshalDoc(t, rr.Doc()); got != want {
		t.Errorf("Doc = %s, want %s", got, want)
	}
}
