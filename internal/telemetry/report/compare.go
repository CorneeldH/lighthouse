package report

// The report that says whether the transcript parser can replace agentsview as the source of
// Claude Code sessions (#1086): how long and how many sessions were compared, and which
// differences are still unexplained.

import (
	"context"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

const (
	// compareWindowDays is both the time a comparison must cover and how long a resolved
	// unexplained difference keeps blocking.
	compareWindowDays = 14
	hoursPerDay       = 24
)

// CompareReport is the comparison of the parser with agentsview for one repo.
type CompareReport struct {
	Sessions int `json:"sessions"` // sessions compared at least once
	Open     int `json:"open"`     // differences that still exist
	// Unexplained counts open differences without explanation, and resolved ones that went
	// away within the window.
	Unexplained   int                    `json:"unexplained"`
	FirstCompared *time.Time             `json:"first_compared"`
	DaysCovered   int                    `json:"days_covered"`
	Diffs         []telemetry.SourceDiff `json:"diffs"`
	ReadyToSwitch bool                   `json:"ready_to_switch"`
}

// CompareView reads the comparison of repo as of now; Diffs is never nil.
func CompareView(ctx context.Context, s Source, repo string, now time.Time) (CompareReport, error) {
	diffs, sessions, first, err := s.Compare(ctx, repo)
	if err != nil {
		return CompareReport{}, err
	}
	rep := CompareReport{Sessions: sessions, FirstCompared: first, Diffs: orEmpty(diffs)}
	for _, d := range diffs {
		if d.ResolvedAt == nil {
			rep.Open++
		}
		if Blocks(d, now) {
			rep.Unexplained++
		}
	}
	if first != nil {
		rep.DaysCovered = int(now.Sub(*first).Hours() / hoursPerDay)
	}
	rep.ReadyToSwitch = rep.Unexplained == 0 && rep.DaysCovered >= compareWindowDays
	return rep, nil
}

// Blocks is whether d keeps the parser from replacing agentsview: an unexplained difference that
// is open (whatever its LastSeen: a finished session is not compared again) or that was resolved
// within the window.
func Blocks(d telemetry.SourceDiff, now time.Time) bool {
	if d.Explanation != "" {
		return false
	}
	return d.ResolvedAt == nil || !d.ResolvedAt.Before(now.AddDate(0, 0, -compareWindowDays))
}
