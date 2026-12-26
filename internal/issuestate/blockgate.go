package issuestate

import (
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
)

// ActiveBlockers returns the blockers in bs that still block: open and without a merged PR, in
// input order, nil when there are none. A blocker closed without a merge has lapsed. This is the
// one definition of an active blocker; the tick and the status gate both use it.
func ActiveBlockers(bs []forge.Blocker) []forge.Blocker {
	var out []forge.Blocker
	for _, b := range bs {
		if b.State == "OPEN" && !b.MergedPR {
			out = append(out, b)
		}
	}
	return out
}

// SoleActive reports whether a lone active blocker may still let the item activate (the
// exception of #1004): the blocker is a controller or has an open run.
type SoleActive func(b forge.Blocker) bool

// SoleActiveIn is the exception of #1004 for an item of repo: the blocker is on Controller, or it
// is an issue of repo with an open run in openRuns (nil: no open run is known).
func SoleActiveIn(repo string, openRuns map[int]bool) SoleActive {
	return func(b forge.Blocker) bool {
		return b.Status == config.ControllerStatusOption || (b.Repo == repo && openRuns[b.Issue])
	}
}

// MayActivate reports whether an item with blockers bs may move to an active status. It may with
// no active blocker, or with exactly one for which soleActive (nil allowed) is true. Otherwise ok
// is false and blockers lists the active ones.
func MayActivate(bs []forge.Blocker, soleActive SoleActive) (ok bool, blockers []forge.Blocker) {
	active := ActiveBlockers(bs)
	switch {
	case len(active) == 0:
		return true, nil
	case len(active) == 1 && soleActive != nil && soleActive(active[0]):
		return true, nil
	}
	return false, active
}
