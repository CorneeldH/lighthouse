package main

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The dev-build workflow has its own regex for the fragment types that start a build.
const devBuildWorkflow = "../../.github/workflows/dev-build.yml"

var devBuildTypeRe = regexp.MustCompile(`grep -Eq '\^type:\[\[:space:\]\]\*\(([^)]*)\)`)

// Classification: fails when the type alternation in dev-build.yml drifts from releasable.
func TestDevBuildRegexMatchesReleasable(t *testing.T) {
	raw, err := os.ReadFile(devBuildWorkflow)
	if err != nil {
		t.Fatal(err)
	}
	m := devBuildTypeRe.FindStringSubmatch(string(raw))
	if m == nil {
		t.Fatal("no grep -Eq '^type:...' line with a type alternation in dev-build.yml")
	}
	got := strings.Split(m[1], "|")
	want := append([]string(nil), releasable...)
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("dev-build.yml types %v, releasable %v", got, want)
	}
}
