package designmetrics

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/designmetrics/designmetricstest"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const (
	scoreTop10 = "design.hotspots.top10"
	scorePairs = "design.hotspots.pairs"
	deepCode   = "a\n\tb\n\t\tc\n"
	subjectHot = "wijzig"
	hsFileA    = "a.go"
	hsFileB    = "b.go"
	hsFileOld  = "old.go"
	hsFileHot  = "hot.go"
	hsFileCold = "cold.go"
)

func TestIndentComplexity(t *testing.T) {
	cases := []struct {
		name, content string
		want          int
	}{
		{"tabs", "func f() {\n\tif x {\n\t\ty()\n\t}\n}\n", 4},
		{"four spaces", "func f() {\n    if x {\n        y()\n    }\n}\n", 4},
		{"two spaces", "func f() {\n  if x {\n    y()\n  }\n}\n", 4},
		{"comments and blanks", "a\n\n\t// c\n    # c\n  -- c\n ; c\n /* c\n * c\n */\n\tb\n", 1},
		{"empty", "", 0},
	}
	for _, c := range cases {
		if got := indentComplexity(c.content); got != c.want {
			t.Errorf("%s: indentComplexity = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestIsCountable(t *testing.T) {
	if !isCountable("plain\n") || isCountable("a\x00b") || isCountable(strings.Repeat("x", maxCountableBytes+1)) {
		t.Error("isCountable: NUL byte or more than 1 MiB must not count")
	}
}

func measureHotspots(t *testing.T, rig *designmetricstest.Rig, now time.Time, dirs ...string) Result {
	t.Helper()
	g := NewGit(workplace.ExecRunner(), rig.Dir)
	tree, err := ResolveTree(context.Background(), g, designmetricstest.Branch)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Hotspots{}.Measure(context.Background(), Options{
		Cfg: DefaultConfig(), SearchDirs: dirs, Now: now, Tree: tree, Git: g})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// changeTimes commits files n times, one day apart from start, each time with new content.
func changeTimes(rig *designmetricstest.Rig, start time.Time, n int, files map[string]string) {
	for i := range n {
		next := make(map[string]string, len(files))
		for name, body := range files {
			next[name] = body + "// " + strconv.Itoa(i) + "\n"
		}
		rig.Commit(start.AddDate(0, 0, i), subjectHot, next)
	}
}

func scoreValue(t *testing.T, res Result, name string) float64 {
	t.Helper()
	for _, s := range res.Scores {
		if s.Name == name && s.Dimension == "" && s.Value != nil {
			return *s.Value
		}
	}
	t.Fatalf("no score %s in %+v", name, res.Scores)
	return 0
}

var hotNow = utc(2026, time.June, 30, 12, 0)

func TestHotspotsRankingAndWindow(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	rig.Commit(utc(2026, time.January, 5, 9, 0), "oud", map[string]string{hsFileOld: deepCode})
	changeTimes(rig, utc(2026, time.May, 1, 9, 0), 6, map[string]string{hsFileHot: deepCode})
	rig.Commit(utc(2026, time.May, 20, 9, 0), subjectHot, map[string]string{hsFileCold: deepCode, hsFileOld: deepCode + "x"})
	res := measureHotspots(t, rig, hotNow)
	// hot.go: 6 changes x complexity 3 = 18; cold.go: 1 x 3 = 3; old.go: 1 in-window change x 3 = 3.
	if got := scoreValue(t, res, scoreTop10); got != 24 {
		t.Errorf("top10 = %v, want 24", got)
	}
	if res.Head == nil || *res.Head != 24 {
		t.Errorf("Head = %v, want 24", res.Head)
	}
	if len(res.Detail) < 3 || !strings.HasPrefix(res.Detail[0], hsFileHot) ||
		!strings.HasPrefix(res.Detail[1], hsFileCold) || !strings.HasPrefix(res.Detail[2], hsFileOld) {
		t.Errorf("order of Detail wrong: %q", res.Detail)
	}
}

func TestHotspotsChangeOutsideWindowDoesNotCount(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	changeTimes(rig, utc(2026, time.January, 1, 9, 0), 6, map[string]string{hsFileOld: deepCode})
	rig.Commit(utc(2026, time.May, 20, 9, 0), subjectHot, map[string]string{"new.go": deepCode})
	res := measureHotspots(t, rig, hotNow)
	if got := scoreValue(t, res, scoreTop10); got != 3 {
		t.Errorf("top10 = %v, want 3 (only the change in the window)", got)
	}
}

func pairFiles() map[string]string { return map[string]string{hsFileA: deepCode, hsFileB: deepCode} }

func TestHotspotsPairThreshold(t *testing.T) {
	for _, c := range []struct {
		times int
		want  float64
	}{{5, 1}, {4, 0}} {
		rig := designmetricstest.NewRig(t)
		changeTimes(rig, utc(2026, time.May, 1, 9, 0), c.times, pairFiles())
		res := measureHotspots(t, rig, hotNow)
		if got := scoreValue(t, res, scorePairs); got != c.want {
			t.Errorf("%d joint changes: pairs = %v, want %v", c.times, got, c.want)
		}
		if c.want == 1 && !strings.Contains(strings.Join(res.Detail, "\n"), hsFileA+" + "+hsFileB+"  5× samen · koppeling 1,0") {
			t.Errorf("pair missing in Detail: %q", res.Detail)
		}
	}
}

func TestHotspotsLowCouplingIsNoPair(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	changeTimes(rig, utc(2026, time.May, 1, 9, 0), 5, pairFiles())
	changeTimes(rig, utc(2026, time.May, 10, 9, 0), 6, map[string]string{hsFileA: deepCode})
	// a.go changed 11 times, b.go 5 times, 5 together: 5/min(11, 5) = 1,0, a pair. Then b.go
	// changes 6 more times: 5/min(11, 11) is below 0,5.
	res := measureHotspots(t, rig, hotNow)
	if got := scoreValue(t, res, scorePairs); got != 1 {
		t.Fatalf("pairs = %v, want 1 (coupling relative to the rarer file)", got)
	}
	changeTimes(rig, utc(2026, time.June, 1, 9, 0), 6, map[string]string{hsFileB: deepCode})
	res = measureHotspots(t, rig, hotNow)
	if got := scoreValue(t, res, scorePairs); got != 0 {
		t.Errorf("pairs = %v, want 0 (shared 5 / min(11, 11) < 0,5)", got)
	}
}

func TestHotspotsBigCommitMakesNoPairs(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	big := make(map[string]string)
	for i := range maxPairFiles + 1 {
		big["f"+strconv.Itoa(i)+".go"] = deepCode
	}
	changeTimes(rig, utc(2026, time.May, 1, 9, 0), 5, big)
	if got := scoreValue(t, measureHotspots(t, rig, hotNow), scorePairs); got != 0 {
		t.Errorf("31 files per commit: pairs = %v, want 0", got)
	}
	small := make(map[string]string)
	for i := range maxPairFiles {
		small["g"+strconv.Itoa(i)+".go"] = deepCode
	}
	rig2 := designmetricstest.NewRig(t)
	changeTimes(rig2, utc(2026, time.May, 1, 9, 0), 5, small)
	if got := scoreValue(t, measureHotspots(t, rig2, hotNow), scorePairs); got != 30*29/2 {
		t.Errorf("30 files per commit: pairs = %v, want %d", got, 30*29/2)
	}
}

func TestHotspotsBinaryAndHugeFilesScoreZero(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	huge := strings.Repeat("\t\tx\n", maxCountableBytes/4+10)
	changeTimes(rig, utc(2026, time.May, 1, 9, 0), 2, map[string]string{"bin.dat": "\x00\x01\t\t\tx", "huge.txt": huge})
	res := measureHotspots(t, rig, hotNow)
	if got := scoreValue(t, res, scoreTop10); got != 0 {
		t.Errorf("top10 = %v, want 0", got)
	}
	if len(res.Detail) != 2 {
		t.Errorf("both files must still be listed: %q", res.Detail)
	}
}

func TestHotspotsOddFileNames(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	names := []string{"met spatie.go", "ünï/çödé.go", "nieuwe\nregel.go"}
	files := make(map[string]string, len(names))
	for _, n := range names {
		files[n] = deepCode
	}
	rig.Commit(utc(2026, time.May, 1, 9, 0), subjectHot, files)
	res := measureHotspots(t, rig, hotNow)
	if got := scoreValue(t, res, scoreTop10); got != 9 {
		t.Errorf("top10 = %v, want 9 (three files of 3)", got)
	}
	joined := strings.Join(res.Detail, "\x00")
	for _, n := range names {
		if !strings.Contains(joined, n+"  1× gewijzigd") {
			t.Errorf("file name %q not intact in %q", n, res.Detail)
		}
	}
}

func TestHotspotsDeletedFileDropsOut(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	changeTimes(rig, utc(2026, time.May, 1, 9, 0), 3, map[string]string{"gone.go": deepCode})
	if err := os.Remove(filepath.Join(rig.Dir, "gone.go")); err != nil {
		t.Fatal(err)
	}
	rig.Commit(utc(2026, time.May, 10, 9, 0), "verwijder", map[string]string{"kept.go": deepCode})
	res := measureHotspots(t, rig, hotNow)
	if got := scoreValue(t, res, scoreTop10); got != 3 {
		t.Errorf("top10 = %v, want 3 (kept.go only)", got)
	}
	if strings.Contains(strings.Join(res.Detail, "\n"), "gone.go") {
		t.Errorf("deleted file in Detail: %q", res.Detail)
	}
}

func TestHotspotsSearchDirsRestrictFiles(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	changeTimes(rig, utc(2026, time.May, 1, 9, 0), 2, map[string]string{"src/in.go": deepCode, "other/out.go": deepCode})
	res := measureHotspots(t, rig, hotNow, "src")
	if got := scoreValue(t, res, scoreTop10); got != 6 {
		t.Errorf("top10 = %v, want 6 (src only)", got)
	}
	if strings.Contains(strings.Join(res.Detail, "\n"), "other/out.go") {
		t.Errorf("file outside SearchDirs in Detail: %q", res.Detail)
	}
	if got := scoreValue(t, measureHotspots(t, rig, hotNow), scoreTop10); got != 12 {
		t.Errorf("without SearchDirs top10 = %v, want 12 (whole repo)", got)
	}
}

func TestHotspotsCouplingBoundaryIsAPair(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	changeTimes(rig, utc(2026, time.May, 1, 9, 0), 5, pairFiles())
	changeTimes(rig, utc(2026, time.May, 10, 9, 0), 5, map[string]string{hsFileA: deepCode})
	changeTimes(rig, utc(2026, time.June, 1, 9, 0), 5, map[string]string{hsFileB: deepCode})
	// shared 5, both files changed 10 times: coupling exactly 0,5.
	if got := scoreValue(t, measureHotspots(t, rig, hotNow), scorePairs); got != 1 {
		t.Errorf("pairs = %v, want 1 (coupling 0,5 counts)", got)
	}
}

func gitIn(t *testing.T, dir string, at time.Time, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Rig", "-c", "user.email=rig@example.invalid",
		"-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
	if !at.IsZero() {
		stamp := at.Format(time.RFC3339)
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", args[0], err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestHotspotsSubmoduleDoesNotFailTheAxis(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	changeTimes(rig, utc(2026, time.May, 1, 9, 0), 3, map[string]string{hsFileHot: deepCode})
	sha := gitIn(t, rig.Dir, time.Time{}, "rev-parse", "HEAD")
	// The gitlink commits bypass rig.Commit: its `add --all` would drop a gitlink without directory.
	for day := 10; day <= 11; day++ {
		at := utc(2026, time.May, day, 9, 0)
		gitIn(t, rig.Dir, at, "update-index", "--add", "--cacheinfo", "160000,"+sha+",sub")
		gitIn(t, rig.Dir, at, "commit", "--quiet", "--allow-empty", "-m", "submodule")
		sha = gitIn(t, rig.Dir, time.Time{}, "rev-parse", "HEAD")
	}
	gitIn(t, rig.Dir, time.Time{}, "push", "--quiet", "origin", "HEAD:refs/heads/"+designmetricstest.Branch)
	res := measureHotspots(t, rig, hotNow)
	if got := scoreValue(t, res, scoreTop10); got != 9 {
		t.Errorf("top10 = %v, want 9 (hot.go 3 changes x 3; the gitlink is no file)", got)
	}
	if strings.Contains(strings.Join(res.Detail, "\n"), "sub ") {
		t.Errorf("gitlink in Detail: %q", res.Detail)
	}
}
