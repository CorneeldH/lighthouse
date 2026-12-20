package kpi

import "testing"

// Classification: fails when MarshalJSON changes key order, prints a pyFloat with a decimal
// point (1.0 is 1 in JSON), turns a nil list into null, escapes < and &, or loses nesting.
func TestTableMarshalJSON(t *testing.T) {
	table := Table{
		{"whole", pyFloat(1.0)},
		{"fraction", pyFloat(0.667)},
		{"count", 3},
		{"none", []string(nil)},
		{"list", []string{"a<b", "c&d"}},
		{"nested", object{{"n", 0}, {"median", nil}}},
	}
	got, err := table.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"whole":1,"fraction":0.667,"count":3,"none":[],"list":["a<b","c&d"],"nested":{"n":0,"median":null}}`
	if string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
