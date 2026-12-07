package complexity

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Expected values come from golangci-lint v2.15.0 (gocyclo, gocognit, min-complexity 0)
// run on testdata/go/sample.
const (
	flatCyclo, flatCognit         = 1, 0
	nestedCyclo, nestedCognit     = 5, 10
	overHardCyclo, overHardCognit = 34, 31
)

const samplePath = "testdata/go/sample/sample.go"

func measureSample(t *testing.T) map[string]map[Axis]int {
	t.Helper()
	scores, err := MeasureGo(".", []string{samplePath})
	if err != nil {
		t.Fatalf("MeasureGo: %v", err)
	}
	got := map[string]map[Axis]int{}
	for _, s := range scores {
		if s.Lang != LangGo || s.File != samplePath || s.Line == 0 {
			t.Errorf("unexpected score metadata: %+v", s)
		}
		if got[s.Func] == nil {
			got[s.Func] = map[Axis]int{}
		}
		got[s.Func][s.Axis] = s.Score
	}
	return got
}

func TestMeasureGoMatchesGolangci(t *testing.T) {
	got := measureSample(t)
	want := map[string]map[Axis]int{
		"Flat":     {Cyclomatic: flatCyclo, Cognitive: flatCognit},
		"Nested":   {Cyclomatic: nestedCyclo, Cognitive: nestedCognit},
		"OverHard": {Cyclomatic: overHardCyclo, Cognitive: overHardCognit},
	}
	for fn, axes := range want {
		if !reflect.DeepEqual(got[fn], axes) {
			t.Errorf("%s = %v, want %v", fn, got[fn], axes)
		}
	}
}

func TestMeasureGoIgnoresDirectives(t *testing.T) {
	got := measureSample(t)
	want := map[Axis]int{Cyclomatic: nestedCyclo, Cognitive: nestedCognit}
	if !reflect.DeepEqual(got["Ignored"], want) {
		t.Errorf("Ignored = %v, want %v", got["Ignored"], want)
	}
}

func TestGoFilesSkipsTestdataVendorNodeModules(t *testing.T) {
	in := []string{"a.go", "x/testdata/b.go", "vendor/c.go", "web/node_modules/d.go", "e.txt", "f_test.go"}
	want := []string{"a.go", "f_test.go"}
	if got := GoFiles(in); !reflect.DeepEqual(got, want) {
		t.Errorf("GoFiles = %v, want %v", got, want)
	}
}

func TestMeasureGoBuildTagFileCounts(t *testing.T) {
	root := t.TempDir()
	src := "//go:build e2e\n\npackage x\n\nfunc Tagged(n int) int {\n\tif n > 0 {\n\t\treturn 1\n\t}\n\treturn 0\n}\n"
	if err := os.WriteFile(filepath.Join(root, "tagged.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	scores, err := MeasureGo(root, []string{"tagged.go"})
	if err != nil {
		t.Fatalf("MeasureGo: %v", err)
	}
	want := map[Axis]int{Cyclomatic: 2, Cognitive: 1}
	got := map[Axis]int{}
	for _, s := range scores {
		if s.Func == "Tagged" {
			got[s.Axis] = s.Score
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Tagged = %v, want %v", got, want)
	}
}
