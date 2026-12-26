// Package contradiction reports open issues that contradict themselves, by fixed rules and
// without a model. It only reports: nothing here writes to an issue.
package contradiction

import (
	"sort"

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
	keys := make([]string, 0, len(in.Unmeasured))
	for k := range in.Unmeasured {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		res.Unchecked = append(res.Unchecked, Unchecked{Repo: in.Repo, Rule: k, Reason: in.Unmeasured[k]})
	}
	issues := append([]Issue(nil), in.Issues...)
	sort.SliceStable(issues, func(i, j int) bool { return issues[i].Number < issues[j].Number })
	for _, is := range issues {
		c := newCtx(in, is, l)
		for _, r := range rules {
			if _, off := in.Unmeasured[r.key]; off {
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
