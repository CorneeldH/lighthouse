package vulnscan

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const testTree = "/work/tree"

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParseReportGo(t *testing.T) {
	r, err := ParseReport(readFixture(t, "report-go-called.json"), testTree)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 2 {
		t.Fatalf("findings = %d, want 2: %+v", len(r.Findings), r.Findings)
	}
	f := r.Findings[0]
	// GHSA-... sorts before GO-... : the group ID is the lexicographically smallest of ids.
	want := Finding{
		Lockfile: "go.mod", Ecosystem: "Go", Package: "golang.org/x/text", Version: "0.3.0",
		ID:      "GHSA-5rcv-m4m3-hfh7",
		Aliases: []string{"CVE-2020-14040", "GHSA-5rcv-m4m3-hfh7", "GO-2020-0015"},
		Call:    Called,
	}
	if !reflect.DeepEqual(f, want) {
		t.Errorf("finding = %+v, want %+v", f, want)
	}
}

func TestParseReportNpmKeepsSubdirectory(t *testing.T) {
	r, err := ParseReport(readFixture(t, "report-npm.json"), testTree)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) == 0 {
		t.Fatal("no findings")
	}
	f := r.Findings[0]
	if f.Lockfile != "web/package-lock.json" || f.Package != "minimist" || f.Call != CallUnknown {
		t.Errorf("finding = %+v", f)
	}
	if f.ID != "GHSA-vh95-rmgr-6w4m" {
		t.Errorf("ID = %q", f.ID)
	}
}

func TestParseReportDropsStdlib(t *testing.T) {
	r, err := ParseReport(readFixture(t, "report-stdlib.json"), testTree)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 0 {
		t.Errorf("findings = %+v, want none", r.Findings)
	}
}

func TestParseReportKeepsStdlibOfOtherEcosystem(t *testing.T) {
	data := []byte(`{"results":[{"source":{"path":"/work/tree/package-lock.json"},"packages":[{"package":{"name":"stdlib","version":"1","ecosystem":"npm"},"groups":[{"ids":["GHSA-x"],"aliases":["GHSA-x"]}]}]}]}`)
	r, err := ParseReport(data, testTree)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 1 {
		t.Errorf("findings = %+v, want 1", r.Findings)
	}
}

func TestParseReportCallStates(t *testing.T) {
	r, err := ParseReport(readFixture(t, "report-calls.json"), testTree)
	if err != nil {
		t.Fatal(err)
	}
	var got []Call
	for _, f := range r.Findings {
		got = append(got, f.Call)
	}
	want := []Call{Called, NotCalled, CallUnknown}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

func TestCallString(t *testing.T) {
	for c, want := range map[Call]string{CallUnknown: "call unknown", Called: "called", NotCalled: "not called"} {
		if c.String() != want {
			t.Errorf("%d.String() = %q, want %q", int(c), c.String(), want)
		}
	}
}

func TestParseReportRejectsGarbage(t *testing.T) {
	if _, err := ParseReport([]byte("{"), testTree); err == nil {
		t.Error("want an error for broken JSON")
	}
}

func TestParseReportRejectsPathOutsideTree(t *testing.T) {
	data := []byte(`{"results":[{"source":{"path":"/elsewhere/go.mod"},"packages":[{"package":{"name":"a","version":"1","ecosystem":"Go"},"groups":[{"ids":["X"],"aliases":["X"]}]}]}]}`)
	if _, err := ParseReport(data, testTree); err == nil {
		t.Error("want an error for a path outside the tree")
	}
	sibling := []byte(`{"results":[{"source":{"path":"/work/tree-other/go.mod"},"packages":[{"package":{"name":"a","version":"1","ecosystem":"Go"},"groups":[{"ids":["X"],"aliases":["X"]}]}]}]}`)
	if _, err := ParseReport(sibling, testTree); err == nil {
		t.Error("want an error for a sibling directory sharing the prefix")
	}
	parent := []byte(`{"results":[{"source":{"path":"/work"},"packages":[{"package":{"name":"a","version":"1","ecosystem":"Go"},"groups":[{"ids":["X"],"aliases":["X"]}]}]}]}`)
	if _, err := ParseReport(parent, testTree); err == nil {
		t.Error("want an error for the parent of the tree")
	}
}
