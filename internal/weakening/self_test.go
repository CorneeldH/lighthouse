package weakening

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOwnSourcesDoNotMatchOwnPatterns proves the package source holds no
// literal marker: the hook would otherwise flag its own commits.
func TestOwnSourcesDoNotMatchOwnPatterns(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("glob: %v (%d files)", err, len(files))
	}
	var diff []FileDiff
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		p := "x.go"
		if strings.HasSuffix(name, "_test.go") {
			p = "x_test.go"
		}
		lines := strings.Split(string(data), "\n")
		at := make([]int, len(lines))
		for i := range at {
			at[i] = i + 1
		}
		diff = append(diff, FileDiff{Path: p, Added: lines, AddedAt: at, Created: true})
	}
	got, err := Analyse(Commit{SHA: "abcdef0123456789", Diff: diff, Manifest: map[string]bool{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("own sources match own patterns: %+v", got)
	}
}
