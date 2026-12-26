// Package contradiction reports open issues that contradict themselves, by fixed rules and
// without a model. It only reports: nothing here writes to an issue.
package contradiction

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// Issue is what the rules read of one open issue.
type Issue struct {
	Number int
	Labels []string
	// Status is the board Status, "" without one.
	Status string
	// Blockers are all blocked_by relations, closed ones too.
	Blockers []forge.Blocker
	// MilestoneState is "open", "closed" or "" without a milestone.
	MilestoneState string
	// ParkedByTick is set by Load for an issue on Controller with a block only.
	ParkedByTick bool
}

// Input is the open issues of one repo.
type Input struct {
	Repo   string
	Issues []Issue
	// OpenRunIssues holds the issues with an open run; nil when it could not be read.
	OpenRunIssues map[int]bool
	// Unmeasured maps a rule key to the reason it cannot be measured; set by Load.
	Unmeasured map[string]string
	// OffBoard holds the open issues the board reading does not show; their Status and
	// Blockers are unknown, so the board rules skip them. Set by Load.
	OffBoard []int
}

// RuleOffBoard is the Unchecked key for open issues that are not on the board.
const RuleOffBoard = "off-board"

// Finding is one contradiction in one issue.
type Finding struct {
	Rule   string `json:"rule"`
	Issue  int    `json:"issue"`
	Repo   string `json:"repo"`
	Reason string `json:"reason"`
	Fix    string `json:"fix"`
}

// Unchecked is a rule that could not be measured; one per rule, never per issue.
type Unchecked struct {
	Repo   string `json:"repo"`
	Rule   string `json:"rule"`
	Reason string `json:"reason"`
}

// Result holds the findings and the unmeasured rules; neither slice is ever nil.
type Result struct {
	Findings  []Finding   `json:"findings"`
	Unchecked []Unchecked `json:"unchecked"`
}

// Check returns the findings for the open issues of one repo, in issue-number then rule order.
// It reads nothing from the forge. A rule in in.Unmeasured gives one Unchecked and no Finding.
func Check(in Input, l repoconfig.Labels) Result {
	res := Result{Findings: []Finding{}, Unchecked: []Unchecked{}}
	unmeasured := withRunRules(in)
	offBoard := offBoardSet(in.OffBoard)
	if reason := offBoardReason(in.OffBoard); reason != "" {
		unmeasured[RuleOffBoard] = reason
	}
	keys := make([]string, 0, len(unmeasured))
	for k := range unmeasured {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		res.Unchecked = append(res.Unchecked, Unchecked{Repo: in.Repo, Rule: k, Reason: unmeasured[k]})
	}
	issues := append([]Issue(nil), in.Issues...)
	sort.SliceStable(issues, func(i, j int) bool { return issues[i].Number < issues[j].Number })
	inCycle := cycleMembers(in)
	for _, is := range issues {
		c := newCtx(in, is, l)
		c.cycle = inCycle[is.Number]
		for _, r := range rules {
			if _, off := unmeasured[r.key]; off || (offBoard[is.Number] && boardRules[r.key]) {
				continue
			}
			if f := r.check(is, c); f != nil {
				f.Rule, f.Issue, f.Repo = r.key, is.Number, in.Repo
				res.Findings = append(res.Findings, *f)
			}
		}
	}
	return res
}

// runRules are the rules that need to know the open runs.
var runRules = []string{"relation-without-label", "active-status-with-block"}

// withRunRules is in.Unmeasured plus the run rules when the open runs could not be read.
func withRunRules(in Input) map[string]string {
	out := make(map[string]string, len(in.Unmeasured)+len(runRules))
	for k, v := range in.Unmeasured {
		out[k] = v
	}
	if in.OpenRunIssues != nil {
		return out
	}
	for _, k := range runRules {
		if _, set := out[k]; !set {
			out[k] = "open runs niet te lezen"
		}
	}
	return out
}

// boardRules are the rules that read the board Status or the blockers of an issue, both unknown
// for an issue off the board. Label and milestone rules keep measuring.
var boardRules = map[string]bool{
	"blocked-without-relation": true,
	"blocked-lapsed":           true,
	"relation-without-label":   true,
	"active-status-with-block": true,
	"wait-cycle":               true,
}

func offBoardSet(nrs []int) map[int]bool {
	set := make(map[int]bool, len(nrs))
	for _, n := range nrs {
		set[n] = true
	}
	return set
}

// offBoardReason is the one Unchecked reason for all off-board issues, "" without any.
func offBoardReason(nrs []int) string {
	if len(nrs) == 0 {
		return ""
	}
	sorted := slices.Clone(nrs)
	slices.Sort(sorted)
	parts := make([]string, len(sorted))
	for i, n := range sorted {
		parts[i] = strconv.Itoa(n)
	}
	return fmt.Sprintf("%d open issues staan niet op het board: %s", len(sorted), strings.Join(parts, ", "))
}
