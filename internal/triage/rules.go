package triage

import (
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// Gate0 is a fixed stop of route-issue gate 0: a blocked_external label, or a blocked_issue
// without an open relation. An open blocker alone is no stop; it only keeps the issue off
// Controller.
type Gate0 struct {
	Blockers []int  // open blocked_by numbers (only with blocked_external)
	Label    string // labels.blocked_issue or labels.blocked_external
}

// FixedGate0 reports the fixed gate 0 stop: blocked_external, or blocked_issue without an open
// blocked_by. An open blocker alone does not stop, and an issue with needs_session never stops
// here: it routes on to 4c. The rule is issuestate.GateZero.
func FixedGate0(f Facts, l repoconfig.Labels) (Gate0, bool) {
	s, ok := issuestate.GateZero(f.Labels, f.Blockers, l)
	if !ok {
		return Gate0{}, false
	}
	return Gate0{Blockers: s.Blockers, Label: s.Label}, true
}

// Deviation is one way an issue breaks the label invariant.
type Deviation struct {
	Kind   string   // "missing", "many" or "blocking"
	Prefix string   // for missing and many
	Found  []string // the labels that broke it
}

// Invariant lists how the labels break the invariant of lighthouse-write-issue step 3a/3b: one
// label per configured prefix, at most one blocking label. A key the repo lacks is no demand.
func Invariant(labels []string, l repoconfig.Labels) []Deviation {
	var out []Deviation
	for _, prefix := range []string{l.LocationPrefix, l.AreaPrefix} {
		if prefix == "" {
			continue
		}
		var found []string
		for _, name := range labels {
			if strings.HasPrefix(name, prefix) {
				found = append(found, name)
			}
		}
		switch {
		case len(found) == 0:
			out = append(out, Deviation{Kind: "missing", Prefix: prefix})
		case len(found) > 1:
			out = append(out, Deviation{Kind: "many", Prefix: prefix, Found: found})
		}
	}
	// The blocking axis: blocked_issue and blocked_external together are the only deviation.
	// needs_session and needs_action are the human axis and count for nothing here.
	var blocking []string
	for _, name := range []string{l.BlockedIssue, l.BlockedExternal} {
		if name != "" && slices.Contains(labels, name) {
			blocking = append(blocking, name)
		}
	}
	if len(blocking) > 1 {
		out = append(out, Deviation{Kind: "blocking", Found: blocking})
	}
	return out
}
