package designmetrics

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/designmetrics/designmetricstest"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const (
	prSubject  = "feat: iets (#1)"
	scoreN     = "design.change_amp.n"
	scoreMean  = "design.change_amp.mean"
	scoreP90   = "design.change_amp.p90"
	scoreShare = "design.change_amp.share_over_5"
)

func TestFormatNL(t *testing.T) {
	cases := []struct {
		v        float64
		decimals int
		want     string
	}{
		{0.041, 3, "0,041"}, {18440, 0, "18 440"}, {4.8, 1, "4,8"}, {3, 0, "3"},
		{1234567.5, 1, "1 234 567,5"}, {-1500, 0, "-1 500"}, {999, 0, "999"},
	}
	for _, c := range cases {
		if got := formatNL(c.v, c.decimals); got != c.want {
			t.Errorf("formatNL(%v, %d) = %q, want %q", c.v, c.decimals, got, c.want)
		}
	}
}

func TestPercentileNearestRank(t *testing.T) {
	ten := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	cases := []struct {
		sorted []int
		p      float64
		want   float64
	}{
		{ten, 0.9, 9}, {ten, 0.5, 5}, {ten, 1, 10}, {ten, 0.01, 1},
		{[]int{7}, 0.9, 7}, {[]int{1, 2, 3}, 0.5, 2}, {nil, 0.9, 0},
	}
	for _, c := range cases {
		if got := percentileNearestRank(c.sorted, c.p); got != c.want {
			t.Errorf("percentile(%v, %v) = %v, want %v", c.sorted, c.p, got, c.want)
		}
	}
}

func utc(y int, m time.Month, d, h, mi int) time.Time {
	return time.Date(y, m, d, h, mi, 0, 0, time.UTC)
}

// files returns n distinct file names with the given prefix.
func files(prefix string, n int) map[string]string {
	m := make(map[string]string, n)
	for i := range n {
		m[prefix+string(rune('a'+i))+".txt"] = prefix
	}
	return m
}

func measure(t *testing.T, rig *designmetricstest.Rig, now time.Time) Result {
	t.Helper()
	g := NewGit(workplace.ExecRunner(), rig.Dir)
	tree, err := ResolveTree(context.Background(), g, designmetricstest.Branch)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ChangeAmp{}.Measure(context.Background(), Options{Cfg: DefaultConfig(), Now: now, Tree: tree, Git: g})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func scoreOf(t *testing.T, r Result, name, period string) (float64, bool) {
	t.Helper()
	for _, s := range r.Scores {
		if s.Name == name && s.Period == period {
			if s.Value == nil {
				t.Fatalf("score %s %s has a nil value", name, period)
			}
			return *s.Value, true
		}
	}
	return 0, false
}

func wantScore(t *testing.T, r Result, name, period string, want float64) {
	t.Helper()
	got, ok := scoreOf(t, r, name, period)
	if !ok || got != want {
		t.Errorf("%s %s = %v (present %v), want %v", name, period, got, ok, want)
	}
}

func TestChangeAmpName(t *testing.T) {
	if got := (ChangeAmp{}).Name(); got != "change_amp" {
		t.Errorf("Name() = %q", got)
	}
}

func TestChangeAmpKnownDistribution(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	sizes := []int{1, 1, 2, 2, 3, 4, 5, 6, 8, 12}
	for i, n := range sizes {
		rig.Commit(utc(2026, 11, 1+i, 12, 0), prSubject, files(string(rune('A'+i)), n))
	}
	rig.Commit(utc(2026, 10, 5, 12, 0), "fix: een (#2)", files("o1", 2))
	rig.Commit(utc(2026, 10, 6, 12, 0), "fix: twee (#3)", files("o2", 7))

	res := measure(t, rig, utc(2026, 12, 19, 10, 0))
	if res.Status != StatusMeasured || res.Axis != "change_amp" {
		t.Fatalf("status %q axis %q", res.Status, res.Axis)
	}
	wantScore(t, res, scoreN, "2026-11", 10)
	wantScore(t, res, scoreMean, "2026-11", 4.4)
	wantScore(t, res, "design.change_amp.median", "2026-11", 3)
	wantScore(t, res, scoreP90, "2026-11", 8)
	wantScore(t, res, scoreShare, "2026-11", 0.3)
	wantScore(t, res, scoreN, "2026-10", 2)
	wantScore(t, res, scoreShare, "2026-10", 0.5)
	if res.Head == nil || *res.Head != 8 {
		t.Errorf("Head = %v, want 8", res.Head)
	}
	if len(res.Detail) != 12 {
		t.Fatalf("detail has %d lines, want 12", len(res.Detail))
	}
	if want := "2026-11  n 10 · gem. 4,4 · med. 3 · p90 8 · >5: 30 %"; res.Detail[0] != want {
		t.Errorf("detail[0] = %q, want %q", res.Detail[0], want)
	}
	if want := "2026-09  geen PR's"; res.Detail[2] != want {
		t.Errorf("detail[2] = %q, want %q", res.Detail[2], want)
	}
}

func TestChangeAmpSkipsNonPRAndMergeCommits(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	rig.Commit(utc(2026, 11, 3, 12, 0), "chore: zonder nummer", files("a", 4))
	rig.Commit(utc(2026, 11, 4, 12, 0), "feat: wel (#9) en dan niet", files("b", 4))
	rig.Commit(utc(2026, 11, 5, 12, 0), prSubject, files("c", 2))
	runGit(t, rig.Dir, "checkout", "-q", "-b", "side")
	rig.Commit(utc(2026, 11, 6, 12, 0), "side werk", files("d", 3))
	runGit(t, rig.Dir, "checkout", "-q", "main")
	runGit(t, rig.Dir, "-c", "user.name=Rig", "-c", "user.email=rig@example.invalid", "merge", "--no-ff", "-q",
		"-m", "Merge pull request (#7)", "side")
	runGit(t, rig.Dir, "push", "-q", "origin", "main")

	res := measure(t, rig, utc(2026, 12, 19, 10, 0))
	wantScore(t, res, scoreN, "2026-11", 1)
	wantScore(t, res, scoreMean, "2026-11", 2)
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", args[0], err, out)
	}
}

func TestChangeAmpNoPRCommitsAtAll(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	rig.Commit(utc(2026, 11, 3, 12, 0), "chore: zonder nummer", files("a", 4))

	res := measure(t, rig, utc(2026, 12, 19, 10, 0))
	if res.Head != nil {
		t.Errorf("Head = %v, want nil", *res.Head)
	}
	n := 0
	for _, s := range res.Scores {
		switch s.Name {
		case scoreN:
			n++
			if *s.Value != 0 {
				t.Errorf("n of %s = %v", s.Period, *s.Value)
			}
		default:
			t.Errorf("unexpected score %s for n = 0", s.Name)
		}
	}
	if n != 12 || len(res.Detail) != 12 {
		t.Errorf("n scores %d, detail lines %d, want 12 each", n, len(res.Detail))
	}
	if res.Status != StatusMeasured {
		t.Errorf("status %q", res.Status)
	}
}

func TestChangeAmpCurrentMonthExcluded(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	rig.Commit(utc(2026, 12, 2, 12, 0), prSubject, files("a", 3))

	res := measure(t, rig, utc(2026, 12, 19, 10, 0))
	if _, ok := scoreOf(t, res, scoreN, "2026-12"); ok {
		t.Error("current month is in the result")
	}
	if res.Head != nil {
		t.Errorf("Head = %v, want nil", *res.Head)
	}
	if _, ok := scoreOf(t, res, scoreN, "2025-12"); !ok {
		t.Error("oldest month 2025-12 missing")
	}
}

func TestChangeAmpMonthBoundaryInUTC(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	// 2026-11-30 23:30 at UTC-02:00 is 2026-12-01 01:30 UTC: December, not closed.
	rig.Commit(time.Date(2026, 11, 30, 23, 30, 0, 0, time.FixedZone("x", -2*3600)), prSubject, files("a", 3))
	// 2026-11-01 01:00 at UTC+02:00 is 2026-10-31 23:00 UTC: October.
	rig.Commit(time.Date(2026, 11, 1, 1, 0, 0, 0, time.FixedZone("y", 2*3600)), "fix: x (#2)", files("b", 2))
	rig.Commit(utc(2026, 11, 30, 23, 59), "fix: y (#3)", files("c", 4))

	res := measure(t, rig, utc(2026, 12, 19, 10, 0))
	wantScore(t, res, scoreN, "2026-11", 1)
	wantScore(t, res, scoreMean, "2026-11", 4)
	wantScore(t, res, scoreN, "2026-10", 1)
	wantScore(t, res, scoreMean, "2026-10", 2)
}

func TestChangeAmpOddFileNamesCountOnce(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	rig.Commit(utc(2026, 11, 3, 12, 0), prSubject, map[string]string{
		"met spatie.txt": "x", "ünïcode/日本語.txt": "y", "gewoon.txt": "z",
	})
	res := measure(t, rig, utc(2026, 12, 19, 10, 0))
	wantScore(t, res, scoreN, "2026-11", 1)
	wantScore(t, res, scoreMean, "2026-11", 3)
	if !strings.Contains(res.Detail[0], "gem. 3") {
		t.Errorf("detail %q", res.Detail[0])
	}
}
