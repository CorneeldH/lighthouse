package designmetrics

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

// monthsMeasured is the number of closed calendar months a measurement covers.
const monthsMeasured = 12

// bigPR is the file count above which a PR counts as large.
const bigPR = 5

var prSubjectRe = regexp.MustCompile(`\(#\d+\)$`)

// ChangeAmp measures how many files a PR changes, per closed calendar month.
type ChangeAmp struct{}

// MonthStats is the change amplification of one calendar month. Only N is set when N is 0.
type MonthStats struct {
	Month                         string // 2026-11
	N                             int
	Mean, Median, P90, ShareOver5 float64
}

// Name returns the axis name.
func (ChangeAmp) Name() string { return changeAmpAxis }

// Measure reads the squash commits of o.Tree.SHA and groups their file counts per closed UTC month.
// A repository without such a commit gives twelve months with n = 0 and no headline.
func (ChangeAmp) Measure(ctx context.Context, o Options) (Result, error) {
	out, err := o.Git.Do(ctx, "log", "-z", "--no-renames", "--no-merges", "--name-only",
		"--format=%x01%H%x1f%cI%x1f%s", o.Tree.SHA)
	if err != nil {
		return Result{}, err
	}
	months := closedMonths(o.Now)
	stats := monthStats(months, parsePRCommits(out))
	return changeAmpResult(stats), nil
}

type prCommit struct {
	month string
	files int
}

// closedMonths lists the twelve closed UTC months before the month of now, oldest first.
func closedMonths(now time.Time) []string {
	now = now.UTC()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	months := make([]string, 0, monthsMeasured)
	for i := monthsMeasured; i >= 1; i-- {
		months = append(months, first.AddDate(0, -i, 0).Format("2006-01"))
	}
	return months
}

// parsePRCommits reads the `git log -z` output: records start with \x01, the header ends at the
// first NUL and the file names follow, NUL-separated. Records that do not parse are skipped.
func parsePRCommits(out string) []prCommit {
	var commits []prCommit
	for _, rec := range strings.Split(out, "\x01") {
		header, rest, _ := strings.Cut(rec, "\x00")
		parts := strings.SplitN(header, "\x1f", 3)
		if len(parts) != 3 || !prSubjectRe.MatchString(parts[2]) {
			continue
		}
		at, err := time.Parse(time.RFC3339, parts[1])
		if err != nil {
			continue
		}
		commits = append(commits, prCommit{month: at.UTC().Format("2006-01"), files: countNames(rest)})
	}
	return commits
}

func countNames(rest string) int {
	n := 0
	for _, name := range strings.Split(rest, "\x00") {
		if strings.Trim(name, "\n") != "" {
			n++
		}
	}
	return n
}

func monthStats(months []string, commits []prCommit) []MonthStats {
	per := make(map[string][]int, len(months))
	for _, c := range commits {
		per[c.month] = append(per[c.month], c.files)
	}
	stats := make([]MonthStats, 0, len(months))
	for _, m := range months {
		stats = append(stats, statsOf(m, per[m]))
	}
	return stats
}

func statsOf(month string, counts []int) MonthStats {
	s := MonthStats{Month: month, N: len(counts)}
	if s.N == 0 {
		return s
	}
	sorted := append([]int(nil), counts...)
	sort.Ints(sorted)
	sum, over := 0, 0
	for _, c := range sorted {
		sum += c
		if c > bigPR {
			over++
		}
	}
	s.Mean = float64(sum) / float64(s.N)
	s.Median = percentileNearestRank(sorted, 0.5)
	s.P90 = percentileNearestRank(sorted, 0.9)
	s.ShareOver5 = float64(over) / float64(s.N)
	return s
}

// percentileNearestRank returns the nearest-rank percentile p (0..1) of an ascending slice: the
// value at the 1-based rank ceil(p*n). An empty slice gives 0.
func percentileNearestRank(sorted []int, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	rank := int(math.Ceil(p * float64(len(sorted))))
	rank = min(max(rank, 1), len(sorted))
	return float64(sorted[rank-1])
}

func changeAmpResult(stats []MonthStats) Result {
	res := Result{Axis: ChangeAmp{}.Name(), Status: StatusMeasured}
	for _, s := range stats {
		res.Scores = append(res.Scores, monthScores(s)...)
		if s.N > 0 {
			p90 := s.P90
			res.Head = &p90 // later months overwrite: the head is the newest month with PRs
		}
	}
	for i := len(stats) - 1; i >= 0; i-- {
		res.Detail = append(res.Detail, monthDetail(stats[i]))
	}
	return res
}

func monthScores(s MonthStats) []Score {
	score := func(name string, v float64) Score {
		return Score{Name: "design.change_amp." + name, Period: s.Month, Value: &v}
	}
	scores := []Score{score("n", float64(s.N))}
	if s.N > 0 {
		scores = append(scores, score("mean", s.Mean), score("median", s.Median),
			score("p90", s.P90), score("share_over_5", s.ShareOver5))
	}
	return scores
}

func monthDetail(s MonthStats) string {
	if s.N == 0 {
		return s.Month + "  geen PR's"
	}
	return fmt.Sprintf("%s  n %d · gem. %s · med. %s · p90 %s · >5: %s %%", s.Month, s.N,
		formatNL(s.Mean, 1), formatNL(s.Median, 0), formatNL(s.P90, 0), formatNL(s.ShareOver5*100, 0))
}
