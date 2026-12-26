package mutation

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
)

func fixture(t *testing.T) Report {
	t.Helper()
	f, err := os.Open("testdata/gremlins-report.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := ParseReport(f)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestParseReport_Fixture(t *testing.T) {
	r := fixture(t)
	counts := map[string]int{}
	for _, m := range r.Mutants {
		counts[m.Status]++
	}
	if counts[StatusKilled] != 4 || counts[StatusLived] != 3 || len(r.Mutants) != 7 {
		t.Fatalf("counts = %v, want 4 KILLED 3 LIVED", counts)
	}
	if r.SchemaVersion != 1 || r.Module != "github.com/CorneeldH/lighthouse" {
		t.Fatalf("schema %d module %q", r.SchemaVersion, r.Module)
	}
	first := r.Mutants[0]
	if first.File != "decide.go" || first.Line != 24 || first.Column != 46 || first.Type != "ARITHMETIC_BASE" {
		t.Fatalf("first mutant = %+v", first)
	}
}

func TestEfficacy_MatchesGremlinsTestEfficacy(t *testing.T) {
	r := fixture(t)
	r.Mutants = append(r.Mutants, Mutant{Status: StatusTimedOut}, Mutant{Status: StatusNotCovered})
	got, ok := r.Efficacy()
	if !ok {
		t.Fatal("ok = false")
	}
	data, err := os.ReadFile("testdata/gremlins-report.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		TestEfficacy float64 `json:"test_efficacy"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	want := raw.TestEfficacy
	if math.Abs(got-want/100) > 1e-9 {
		t.Fatalf("efficacy = %v, want %v", got, want/100)
	}
}

func TestEfficacy_NothingMeasurable(t *testing.T) {
	r, err := ParseReport(strings.NewReader(`{"files":[{"file_name":"a.go","mutations":[{"type":"X","status":"NOT COVERED","line":1,"column":1}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Efficacy(); ok {
		t.Fatal("ok = true, want false")
	}
}

func TestEfficacy_EmptyReport(t *testing.T) {
	r, err := ParseReport(strings.NewReader(`{"schema_version":1,"files":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Efficacy(); ok {
		t.Fatal("ok = true, want false")
	}
}

func TestParseReport_UnknownFieldIgnored(t *testing.T) {
	r, err := ParseReport(strings.NewReader(`{"surprise":1,"files":[{"file_name":"a.go","new":true,"mutations":[{"type":"X","status":"KILLED","extra":"y"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Mutants) != 1 || r.Mutants[0].Status != StatusKilled {
		t.Fatalf("mutants = %+v", r.Mutants)
	}
}

func TestParseReport_Garbage(t *testing.T) {
	if _, err := ParseReport(strings.NewReader("not json {")); err == nil {
		t.Fatal("err = nil, want error")
	}
}
