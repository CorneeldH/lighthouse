package mutation

import (
	"reflect"
	"strings"
	"testing"
)

const (
	mutantM1 = "m1"
	mutantM2 = "m2"
	testA    = "A"
	testB    = "B"
	testC    = "C"
	pkgTestA = "pkg.TestA"
	gotWant  = "got %v, want %v"
)

func TestBuild_FromKilledBy(t *testing.T) {
	r, err := ParseReport(strings.NewReader(`{"files":[{"file_name":"a.go","mutations":[
		{"type":"NEG","status":"KILLED","line":3,"column":5,"tests_run":["pkg.TestA","pkg.TestB"],"killed_by":["pkg.TestA"]},
		{"type":"NEG","status":"LIVED","line":9,"column":1,"tests_run":["pkg.TestC"],"killed_by":["pkg.TestD"]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	m := Build(r)
	want := KillMatrix{
		pkgTestA:    {"a.go:3:5:NEG": true},
		"pkg.TestB": {},
		"pkg.TestC": {},
	}
	if !reflect.DeepEqual(m, want) {
		t.Fatalf("matrix = %v, want %v", m, want)
	}
}

func TestBuild_Fixture(t *testing.T) {
	m := Build(fixture(t))
	row := m["github.com/CorneeldH/lighthouse/internal/pusher.TestDecidePushAgentNoAsks"]
	if !row["decide.go:56:83:CONDITIONALS_NEGATION"] {
		t.Fatalf("row = %v", row)
	}
	if _, ok := m["github.com/CorneeldH/lighthouse/internal/pusher.TestDecidePushAgentYes"]; !ok {
		t.Fatal("test from tests_run has no row")
	}
}

func TestWithoutOwnKill(t *testing.T) {
	m := KillMatrix{
		testA: {mutantM1: true, mutantM2: true},
		testB: {mutantM2: true},
		testC: {},
	}
	if got, want := m.WithoutOwnKill(), []string{testB, testC}; !reflect.DeepEqual(got, want) {
		t.Fatalf(gotWant, got, want)
	}
}

func TestWithoutOwnKill_Duplicate(t *testing.T) {
	m := KillMatrix{testA: {mutantM1: true}, testB: {mutantM1: true}}
	if got, want := m.WithoutOwnKill(), []string{testA, testB}; !reflect.DeepEqual(got, want) {
		t.Fatalf(gotWant, got, want)
	}
}

func TestMarkGuards(t *testing.T) {
	got := MarkGuards([]string{"floor_test.go", "merge_test.go"}, []string{"floor"})
	want := map[string]bool{"floor_test.go": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf(gotWant, got, want)
	}
}

func TestMarkGuards_EmptyPatternSkipped(t *testing.T) {
	got := MarkGuards([]string{"floor_test.go"}, []string{""})
	if len(got) != 0 {
		t.Fatalf("got %v, want no guard", got)
	}
}
