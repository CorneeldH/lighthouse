package main

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"
)

const cfgSymbol = `{"config":{"scan_level":"symbol"}}` + "\n"

func osvLine(id, summary string) string {
	return `{"osv":{"id":"` + id + `","summary":"` + summary + `"}}` + "\n"
}

func TestParseScanKeepsOnlyReachable(t *testing.T) {
	in := cfgSymbol +
		osvLine("GO-1", "func level") + osvLine("GO-2", "package level") + osvLine("GO-3", "module level") +
		`{"finding":{"osv":"GO-1","fixed_version":"v1.2.4","trace":[{"module":"stdlib","version":"v1.2.3","package":"net/http","function":"F"}]}}` + "\n" +
		`{"finding":{"osv":"GO-2","fixed_version":"v1.2.4","trace":[{"module":"stdlib","version":"v1.2.3","package":"net/http"}]}}` + "\n" +
		`{"finding":{"osv":"GO-3","fixed_version":"v1.2.4","trace":[{"module":"stdlib","version":"v1.2.3"}]}}` + "\n"
	got, err := parseScan("main", strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "GO-1" || got[0].Target != "main" || got[0].Summary != "func level" {
		t.Fatalf("got %+v", got)
	}
	if got[0].Key() != "main:GO-1" {
		t.Errorf("key %q", got[0].Key())
	}
}

func TestParseScanMergesPackagesOfOneAdvisory(t *testing.T) {
	in := cfgSymbol + osvLine("GO-1", "s") +
		`{"finding":{"osv":"GO-1","trace":[{"module":"stdlib","version":"v1.2.3","package":"net/http","function":"A"}]}}` + "\n" +
		`{"finding":{"osv":"GO-1","trace":[{"module":"stdlib","version":"v1.2.3","package":"mime/multipart","function":"B"}]}}` + "\n" +
		`{"finding":{"osv":"GO-1","trace":[{"module":"stdlib","version":"v1.2.3","package":"net/http","function":"C"}]}}` + "\n"
	got, err := parseScan("release", strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	if want := []string{"mime/multipart", "net/http"}; !reflect.DeepEqual(got[0].Packages, want) {
		t.Errorf("packages %v, want %v", got[0].Packages, want)
	}
}

func TestParseScanStripsVersionPrefix(t *testing.T) {
	in := cfgSymbol + osvLine("GO-1", "s") +
		`{"finding":{"osv":"GO-1","fixed_version":"v1.26.12","trace":[{"module":"stdlib","version":"v1.26.10","package":"p","function":"F"}]}}` + "\n"
	got, err := parseScan("main", strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Found != "1.26.10" || got[0].Fixed != "1.26.12" {
		t.Errorf("found %q fixed %q", got[0].Found, got[0].Fixed)
	}
}

func TestParseScanWithoutFix(t *testing.T) {
	in := cfgSymbol + osvLine("GO-1", "s") +
		`{"finding":{"osv":"GO-1","trace":[{"module":"stdlib","version":"v1.26.10","package":"p","function":"F"}]}}` + "\n"
	got, err := parseScan("main", strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Fixed != "" {
		t.Errorf("fixed %q", got[0].Fixed)
	}
}

func TestParseScanEmptyIsError(t *testing.T) {
	_, err := parseScan("main", strings.NewReader(""))
	if err == nil || !strings.Contains(err.Error(), "no config") {
		t.Fatalf("err %v", err)
	}
}

func TestParseScanTruncatedIsError(t *testing.T) {
	_, err := parseScan("main", strings.NewReader(cfgSymbol+`{"finding":{"osv":"GO-1","tra`))
	if err == nil {
		t.Fatal("want error")
	}
}

func TestParseScanWrongLevelIsError(t *testing.T) {
	_, err := parseScan("main", strings.NewReader(`{"config":{"scan_level":"module"}}`+"\n"))
	if err == nil || !strings.Contains(err.Error(), "scan_level") {
		t.Fatalf("err %v", err)
	}
}

func TestParseScanRealBinaryOutput(t *testing.T) {
	data, err := os.ReadFile("testdata/binary-go1.26.10.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseScan("main", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	want := []Finding{{
		Target:   "main",
		ID:       "GO-2026-7052",
		Summary:  "Excessive CPU usage in ReverseProxy when forwarding many trailers in net/http/httputil",
		Packages: []string{"net/http"},
		Found:    "1.26.10",
		Fixed:    "1.26.12",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestMergeJoinsPlatforms(t *testing.T) {
	a := []Finding{{Target: "main", ID: "GO-2", Packages: []string{"x"}, Found: "1.0.0"}}
	b := []Finding{
		{Target: "main", ID: "GO-2", Packages: []string{"a"}, Found: "1.0.0"},
		{Target: "main", ID: "GO-1", Packages: []string{"z"}, Found: "1.0.0"},
	}
	got := merge(a, b)
	if len(got) != 2 || got[0].Key() != "main:GO-1" || got[1].Key() != "main:GO-2" {
		t.Fatalf("got %+v", got)
	}
	if want := []string{"a", "x"}; !reflect.DeepEqual(got[1].Packages, want) {
		t.Errorf("packages %v, want %v", got[1].Packages, want)
	}
}

func TestParseScanTwoConfigsIsError(t *testing.T) {
	_, err := parseScan("main", strings.NewReader(cfgSymbol+cfgSymbol))
	if err == nil || !strings.Contains(err.Error(), "config") {
		t.Fatalf("err %v", err)
	}
}

func TestParseScanSortsByID(t *testing.T) {
	in := cfgSymbol + osvLine("GO-2", "b") + osvLine("GO-1", "a") +
		`{"finding":{"osv":"GO-2","trace":[{"version":"v1.0.0","package":"p","function":"F"}]}}` + "\n" +
		`{"finding":{"osv":"GO-1","trace":[{"version":"v1.0.0","package":"p","function":"F"}]}}` + "\n"
	got, err := parseScan("main", strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "GO-1" || got[1].ID != "GO-2" {
		t.Fatalf("got %+v", got)
	}
}

func TestParseScanSkipsFindingWithoutOSV(t *testing.T) {
	in := cfgSymbol + `{"finding":{"trace":[{"version":"v1.0.0","package":"p","function":"F"}]}}` + "\n"
	got, err := parseScan("main", strings.NewReader(in))
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v, err %v", got, err)
	}
}
