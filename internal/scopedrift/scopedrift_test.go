package scopedrift

import (
	"reflect"
	"testing"
)

func TestPlanPathsNormalises(t *testing.T) {
	got := PlanPaths("edit ./a/b.go and `a/c.go:12` plus d/e\\f.md, then prose. See a/r.go:12-14, x.go and a/l.go:12:3.")
	want := []string{"a/b.go", "a/c.go", "a/l.go", "a/r.go", "d/e/f.md", "x.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("PlanPaths = %v, want %v", got, want)
	}
}

func TestPlanPathsKeepsDirPrefix(t *testing.T) {
	got := PlanPaths("everything under `internal/foo/` changes")
	want := []string{"internal/foo/"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("PlanPaths = %v, want %v", got, want)
	}
}

func TestOutsideNamedFileIsInside(t *testing.T) {
	got := Outside([]string{"a/b.go"}, []string{"a/b.go"}, Options{})
	if len(got) != 0 {
		t.Fatalf("Outside = %v, want none", got)
	}
}

func TestOutsideDirPrefix(t *testing.T) {
	got := Outside([]string{"internal/foo/x.go", "internal/foobar/y.go"}, []string{"internal/foo/"}, Options{})
	want := []string{"internal/foobar/y.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Outside = %v, want %v", got, want)
	}
}

func TestOutsideDirectTestSibling(t *testing.T) {
	diff := []string{"a/x_test.go", "a/test_y.py", "a/z.test.ts", "a/w.test.tsx", "a/other_test.go"}
	named := []string{"a/x.go", "a/y.py", "a/z.ts", "a/w.tsx"}
	got := Outside(diff, named, Options{})
	want := []string{"a/other_test.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Outside = %v, want %v", got, want)
	}
}

func TestOutsideGeneratedIsInside(t *testing.T) {
	o := Options{IsGenerated: func(p string) bool { return p == "web/src/api/gen.ts" }}
	got := Outside([]string{"web/src/api/gen.ts", "web/src/api/hand.ts"}, nil, o)
	want := []string{"web/src/api/hand.ts"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Outside = %v, want %v", got, want)
	}
}

func TestOutsideByproductsNeverCount(t *testing.T) {
	diff := []string{"changelog.d/855.md", "docs/architecture/x.md", ".claude/skills/y/SKILL.md", ".agents/skills/y/SKILL.md", ".lighthouse/manifest.toml"}
	if got := Outside(diff, nil, Options{}); len(got) != 0 {
		t.Fatalf("Outside = %v, want none", got)
	}
}

func TestOutsideUnnamedFileCounts(t *testing.T) {
	diff := []string{"z/last.go", "a/named.go", "m/other.go", "changelog.d/1.md"}
	got := Outside(diff, []string{"a/named.go"}, Options{})
	want := []string{"m/other.go", "z/last.go"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Outside = %v, want %v", got, want)
	}
}
