package designmetrics

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/designmetrics/designmetricstest"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const (
	scoreDupRatio  = "design.duplication.ratio"
	scoreDupLines  = "design.duplication.lines"
	scoreDupClones = "design.duplication.clones"
	dupFileA       = "a.txt"
	dupFileB       = "b.txt"
	dupFileC       = "c.txt"
)

// dupBlock is n distinct, long lines: each one is more than dupMinChars characters on its own.
func dupBlock(prefix string, n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "%s statement number %d does something quite distinct here\n", prefix, i)
	}
	return b.String()
}

func measureDuplication(t *testing.T, files map[string]string) Result {
	t.Helper()
	rig := designmetricstest.NewRig(t)
	rig.Commit(time.Date(2026, time.May, 1, 9, 0, 0, 0, time.UTC), "tree", files)
	g := NewGit(workplace.ExecRunner(), rig.Dir)
	tree, err := ResolveTree(context.Background(), g, designmetricstest.Branch)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Duplication{}.Measure(context.Background(), Options{Cfg: DefaultConfig(), Tree: tree, Git: g})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestDuplicationFindsKnownClone(t *testing.T) {
	block := dupBlock("shared", 8)
	res := measureDuplication(t, map[string]string{
		dupFileA: block + dupBlock("onlya", 4),
		dupFileB: dupBlock("onlyb", 4) + block,
	})
	if res.Axis != duplicationAxis || res.Status != StatusMeasured {
		t.Fatalf("axis/status = %q/%q", res.Axis, res.Status)
	}
	if got := scoreValue(t, res, scoreDupClones); got != 1 {
		t.Errorf("clones = %v, want 1", got)
	}
	if got := scoreValue(t, res, scoreDupLines); got != 8 {
		t.Errorf("lines = %v, want 8 (unique lines in a clone, not both copies)", got)
	}
	want := 8.0 / 24.0
	if got := scoreValue(t, res, scoreDupRatio); got != want || res.Head == nil || *res.Head != want {
		t.Errorf("ratio = %v, head = %v, want %v", got, res.Head, want)
	}
}

func TestDuplicationIgnoresBraceRows(t *testing.T) {
	rows := strings.Repeat("}\n", 10)
	res := measureDuplication(t, map[string]string{dupFileA: rows, dupFileB: strings.Repeat(");\n", 10)})
	if got := scoreValue(t, res, scoreDupLines); got != 0 {
		t.Errorf("lines = %v, want 0", got)
	}
	if got := scoreValue(t, res, scoreDupClones); got != 0 {
		t.Errorf("clones = %v, want 0", got)
	}
}

func TestDuplicationCloneGroupIsOneGroup(t *testing.T) {
	block := dupBlock("shared", 20)
	res := measureDuplication(t, map[string]string{dupFileA: block, dupFileB: block})
	if got := scoreValue(t, res, scoreDupClones); got != 1 {
		t.Errorf("clones = %v, want 1 (15 overlapping windows are one group)", got)
	}
	if got := scoreValue(t, res, scoreDupLines); got != 20 {
		t.Errorf("lines = %v, want 20", got)
	}
	if got := scoreValue(t, res, scoreDupRatio); got != 0.5 {
		t.Errorf("ratio = %v, want 0.5", got)
	}
}

func TestDuplicationCommentOnlyLinesDropped(t *testing.T) {
	block := dupBlock("shared", 6)
	commented := ""
	for _, l := range strings.SplitAfter(block, "\n") {
		if l != "" {
			commented += l + "// a comment that is not code at all\n"
		}
	}
	res := measureDuplication(t, map[string]string{dupFileA: block, dupFileB: commented})
	if got := scoreValue(t, res, scoreDupClones); got != 1 {
		t.Errorf("clones = %v, want 1: comment lines must not break the window", got)
	}
	if got := scoreValue(t, res, scoreDupRatio); got != 0.5 {
		t.Errorf("ratio = %v, want 0.5: comment lines are not in the denominator", got)
	}
}

func TestDuplicationEmptyTree(t *testing.T) {
	res := measureDuplication(t, map[string]string{"bin.dat": "a\x00b", dupFileC: "// only comment\n"})
	if res.Status != StatusMeasured || res.Head == nil || *res.Head != 0 {
		t.Errorf("status = %q, head = %v, want measured and 0", res.Status, res.Head)
	}
}

func TestDuplicationDetailShowsFileAndLine(t *testing.T) {
	block := dupBlock("shared", 7)
	res := measureDuplication(t, map[string]string{
		dupFileA: "// header\n" + block,
		dupFileB: dupBlock("onlyb", 2) + "\n\n" + block,
	})
	want := "a.txt:2 en b.txt:5  7 regels, 2 plekken"
	if len(res.Detail) != 1 || res.Detail[0] != want {
		t.Errorf("Detail = %q, want [%q]", res.Detail, want)
	}
}

func TestDuplicationDetailTopTenSorted(t *testing.T) {
	files := map[string]string{}
	for i := range 12 {
		block := dupBlock(fmt.Sprintf("g%02d", i), 6+i)
		files[fmt.Sprintf("a%02d.txt", i)] = block
		files[fmt.Sprintf("b%02d.txt", i)] = block
	}
	res := measureDuplication(t, files)
	if len(res.Detail) != 10 {
		t.Fatalf("Detail has %d lines, want 10", len(res.Detail))
	}
	if !strings.Contains(res.Detail[0], "17 regels") || !strings.Contains(res.Detail[9], "8 regels") {
		t.Errorf("Detail not sorted by lines descending: first %q last %q", res.Detail[0], res.Detail[9])
	}
}

func TestDuplicationIdenticalLinesCountPositionsNotTexts(t *testing.T) {
	res := measureDuplication(t, map[string]string{
		dupFileA: strings.Repeat("this one long line is repeated again and again\n", 10),
	})
	if got := scoreValue(t, res, scoreDupClones); got != 1 {
		t.Errorf("clones = %v, want 1", got)
	}
	if got := scoreValue(t, res, scoreDupLines); got != 6 {
		t.Errorf("lines = %v, want 6 line positions (the window), not 1 distinct text", got)
	}
}

func TestDuplicationNewCloneWithSeenLineTextsRaisesLines(t *testing.T) {
	rows := strings.Split(strings.TrimSuffix(dupBlock("shared", 6), "\n"), "\n")
	slices.Reverse(rows)
	reversed := strings.Join(rows, "\n") + "\n"
	block := dupBlock("shared", 6)
	res := measureDuplication(t, map[string]string{dupFileA: block, dupFileB: block, dupFileC: reversed, "d.txt": reversed})
	if got := scoreValue(t, res, scoreDupClones); got != 2 {
		t.Errorf("clones = %v, want 2", got)
	}
	if got := scoreValue(t, res, scoreDupLines); got != 12 {
		t.Errorf("lines = %v, want 12: the second clone reuses line texts but adds positions", got)
	}
}

func TestDuplicationThreePlaces(t *testing.T) {
	block := dupBlock("shared", 7)
	res := measureDuplication(t, map[string]string{dupFileA: block, dupFileB: block, dupFileC: block})
	if got := scoreValue(t, res, scoreDupClones); got != 1 {
		t.Errorf("clones = %v, want 1", got)
	}
	if len(res.Detail) != 1 || !strings.HasSuffix(res.Detail[0], "7 regels, 3 plekken") {
		t.Errorf("Detail = %q, want one line ending in 3 plekken", res.Detail)
	}
}

func TestDuplicationCloneInsideOneFile(t *testing.T) {
	block := dupBlock("shared", 7)
	res := measureDuplication(t, map[string]string{dupFileA: block + dupBlock("between", 3) + block})
	if got := scoreValue(t, res, scoreDupClones); got != 1 {
		t.Errorf("clones = %v, want 1", got)
	}
	if got := scoreValue(t, res, scoreDupLines); got != 7 {
		t.Errorf("lines = %v, want 7", got)
	}
	if want := "a.txt:1 en a.txt:11  7 regels, 2 plekken"; len(res.Detail) != 1 || res.Detail[0] != want {
		t.Errorf("Detail = %q, want [%q]", res.Detail, want)
	}
}

func TestDuplicationLocationSetChangesMidway(t *testing.T) {
	full := dupBlock("shared", 20)
	head := strings.Join(strings.SplitAfter(full, "\n")[:8], "")
	res := measureDuplication(t, map[string]string{dupFileA: full, dupFileB: full, dupFileC: head})
	if got := scoreValue(t, res, scoreDupClones); got != 2 {
		t.Errorf("clones = %v, want 2: the set {A,B,C} and the set {A,B} are two groups", got)
	}
	if got := scoreValue(t, res, scoreDupLines); got != 20 {
		t.Errorf("lines = %v, want 20 (positions in A, each once)", got)
	}
	if len(res.Detail) != 2 || !strings.HasSuffix(res.Detail[0], "17 regels, 2 plekken") || !strings.HasSuffix(res.Detail[1], "8 regels, 3 plekken") {
		t.Errorf("Detail = %q", res.Detail)
	}
}
