package mutation

import (
	"reflect"
	"strings"
	"testing"
)

func TestBuild_FromKilledBy(t *testing.T) {
	r, err := ParseReport(strings.NewReader(`{"files":[{"file_name":"a.go","mutations":[
		{"type":"NEG","status":"KILLED","line":3,"column":5,"tests_run":["pkg.TestA","pkg.TestB"],"killed_by":["pkg.TestA"]},
		{"type":"NEG","status":"LIVED","line":9,"column":1,"tests_run":["pkg.TestC"]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	m := Build(r)
	want := KillMatrix{
		"pkg.TestA": {"a.go:3:5:NEG": true},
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
		"A": {"m1": true, "m2": true},
		"B": {"m2": true},
		"C": {},
	}
	if got, want := m.WithoutOwnKill(), []string{"B", "C"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestWithoutOwnKill_Duplicate(t *testing.T) {
	m := KillMatrix{"A": {"m1": true}, "B": {"m1": true}}
	if got, want := m.WithoutOwnKill(), []string{"A", "B"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMarkGuards(t *testing.T) {
	got := MarkGuards([]string{"floor_test.go", "merge_test.go"}, []string{"floor"})
	want := map[string]bool{"floor_test.go": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
