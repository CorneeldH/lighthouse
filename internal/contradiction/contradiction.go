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

const (
	// RuleAll is the Unchecked key for a repo whose whole stack is not read.
	RuleAll = "all"
	// ReasonReadFailed is the reason of a repo whose read failed or that does not open.
	ReasonReadFailed = "lezing mislukt"
)

// ReadFailed is the one Unchecked of a repo whose read failed, with cause behind the reason.
func ReadFailed(repo, cause string) Unchecked {
	return Unchecked{Repo: repo, Rule: RuleAll, Reason: ReasonReadFailed + ": " + cause}
}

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
	res.Unchecked = uncheckedOf(in.Repo, unmeasured)
	issues := append([]Issue(nil), in.Issues...)
	sort.SliceStable(issues, func(i, j int) bool { return issues[i].Number < issues[j].Number })
	inCycle := cycleMembers(in)
	blockersRead := !slices.ContainsFunc(blockerRules, func(k string) bool { _, off := unmeasured[k]; return off })
	for _, is := range issues {
		c := newCtx(in, is, l)
		c.cycle = inCycle[is.Number]
		c.blockersKnown = blockersRead && !offBoard[is.Number]
		res.Findings = append(res.Findings, checkIssue(is, c, unmeasured, offBoard[is.Number])...)
	}
	return res
}

// uncheckedOf is one Unchecked per key of unmeasured, in key order.
func uncheckedOf(repo string, unmeasured map[string]string) []Unchecked {
	keys := make([]string, 0, len(unmeasured))
	for k := range unmeasured {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]Unchecked, 0, len(keys))
	for _, k := range keys {
		out = append(out, Unchecked{Repo: repo, Rule: k, Reason: unmeasured[k]})
	}
	return out
}

// checkIssue runs every measured rule on is; an issue off the board skips the board rules.
func checkIssue(is Issue, c ctx, unmeasured map[string]string, offBoard bool) []Finding {
	var out []Finding
	for _, r := range rules {
		if _, off := unmeasured[r.key]; off || (offBoard && boardRules[r.key]) {
			continue
		}
		if f := r.check(is, c); f != nil {
			f.Rule, f.Issue, f.Repo = r.key, is.Number, c.repo
			out = append(out, *f)
		}
	}
	return out
}

// runRules are the rules that need to know the open runs.
var runRules = []string{keyRelationWithoutLabel, keyActiveStatusWithBlock}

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
	keyBlockedWithoutRelation: true,
	keyBlockedLapsed:          true,
	keyRelationWithoutLabel:   true,
	keyActiveStatusWithBlock:  true,
	keyWaitCycle:              true,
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
