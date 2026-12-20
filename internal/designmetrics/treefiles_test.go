package designmetrics

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/designmetrics/designmetricstest"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const (
	tfSmall = "a/x.go"
	tfOther = "b/y.go"
)

func treeRig(t *testing.T, dirs ...string) (Options, error) {
	t.Helper()
	rig := designmetricstest.NewRig(t)
	rig.Commit(time.Date(2026, time.May, 1, 9, 0, 0, 0, time.UTC), "tree", map[string]string{
		tfSmall:      "package a\n",
		"a/bin.dat":  "bin\x00ary",
		tfOther:      "package b\n",
		"a/big.txt":  strings.Repeat("x", maxCountableBytes+1),
		"a/skip.txt": "skip\n",
	})
	g := NewGit(workplace.ExecRunner(), rig.Dir)
	tree, err := ResolveTree(context.Background(), g, designmetricstest.Branch)
	return Options{SearchDirs: dirs, Tree: tree, Git: g}, err
}

func TestReadTreeFilesSkipsBinaryLargeAndOutsideSearchDirs(t *testing.T) {
	o, err := treeRig(t, "a")
	if err != nil {
		t.Fatal(err)
	}
	got, err := readTreeFiles(context.Background(), o, func(p string) bool { return p != "a/skip.txt" })
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{tfSmall: "package a\n"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("readTreeFiles = %v, want %v", got, want)
	}
}

func TestReadTreeFilesDotMeansWholeTree(t *testing.T) {
	for _, dirs := range [][]string{{"."}, nil} {
		o, err := treeRig(t, dirs...)
		if err != nil {
			t.Fatal(err)
		}
		got, err := readTreeFiles(context.Background(), o, func(p string) bool { return strings.HasSuffix(p, ".go") })
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[tfSmall] == "" || got[tfOther] == "" {
			t.Errorf("SearchDirs %v: readTreeFiles = %v, want a/x.go and b/y.go", dirs, got)
		}
	}
}

func TestNormalizedLines(t *testing.T) {
	got := normalizedLines("\n// comment\n   x := 1   \n/* c */\n")
	if want := []string{"x := 1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("normalizedLines = %q, want %q", got, want)
	}
}

func TestNumberedLinesKeepsSourceLineNumbers(t *testing.T) {
	got := numberedLines("\n// c\n  x\n\ny\n")
	want := []numberedLine{{n: 3, text: "x"}, {n: 5, text: "y"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("numberedLines = %v, want %v", got, want)
	}
}

func TestReadTreeFilesCancelledReadIsAnError(t *testing.T) {
	o, err := treeRig(t, "a")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	inner := workplace.ExecRunner()
	o.Git = NewGit(func(c context.Context, d time.Duration, name string, args ...string) (string, int, error) {
		for _, a := range args {
			if a == "show" {
				cancel()
				return "", 1, nil
			}
		}
		return inner(c, d, name, args...)
	}, o.Git.dir)
	got, err := readTreeFiles(ctx, o, nil)
	if err == nil || got != nil {
		t.Fatalf("readTreeFiles = %v, %v; want nil and an error", got, err)
	}
}
