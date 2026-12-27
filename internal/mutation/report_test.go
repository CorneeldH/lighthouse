package mutation

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
)

const fixturePath = "testdata/gremlins-report.json"

func fixture(t *testing.T) Report {
	t.Helper()
	data, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParseReport(bytes.NewReader(data))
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
	want := map[string]int{StatusKilled: 4, StatusLived: 3}
	if !reflect.DeepEqual(counts, want) {
		t.Fatalf("counts = %v, want %v", counts, want)
	}
	if r.SchemaVersion != 1 || r.Module != "github.com/CorneeldH/lighthouse" {
		t.Fatalf("schema %d module %q", r.SchemaVersion, r.Module)
	}
	wantFirst := Mutant{File: "decide.go", Line: 24, Column: 46, Type: "ARITHMETIC_BASE", Status: StatusLived}
	if !reflect.DeepEqual(r.Mutants[0], wantFirst) {
		t.Fatalf("first mutant = %+v, want %+v", r.Mutants[0], wantFirst)
	}
}

func TestEfficacy_MatchesGremlinsTestEfficacy(t *testing.T) {
	r := fixture(t)
	r.Mutants = append(r.Mutants, Mutant{Status: StatusTimedOut}, Mutant{Status: StatusNotCovered})
	got, ok := r.Efficacy()
	if !ok {
		t.Fatal("ok = false")
	}
	data, err := os.ReadFile(fixturePath)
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
	r, err := ParseReport(strings.NewReader(`{"schema_version":1,"files":[],"x":0}`))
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
