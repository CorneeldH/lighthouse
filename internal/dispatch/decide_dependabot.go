package dispatch

import (
	"slices"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/scheduled/dependabotrepair"
)

// dependabotBranchPrefix starts the head branch of every Dependabot PR.
const dependabotBranchPrefix = "dependabot/"

// repairLabeled reports whether labels hold the label of the dependabot-repair job.
func repairLabeled(labels []string) bool { return slices.Contains(labels, dependabotrepair.Label) }

// noMerge reports whether the tick merges no PR of the item: a dependabot-repair issue, whose
// Dependabot PR a human merges.
func (c runCtx) noMerge() bool { return repairLabeled(c.it.Labels) }

// noMerge is the issueCtx form of runCtx.noMerge.
func (c issueCtx) noMerge() bool { return repairLabeled(c.it.Labels) }

// repairMarker is the marker of a dependabot-repair issue whose repair dependabotStart can
// start: the label, a readable marker on line 1 of the body and a Dependabot head branch that is
// safe to pass to git. Such an issue is dependabotStart's; newIssue leaves it alone.
func (c issueCtx) repairMarker() (dependabotrepair.Marker, bool) {
	if !c.noMerge() {
		return dependabotrepair.Marker{}, false
	}
	m, ok := dependabotrepair.ParseMarker(c.it.Body)
	if !ok || !strings.HasPrefix(m.Ref, dependabotBranchPrefix) || !validBranch(m.Ref) {
		return dependabotrepair.Marker{}, false
	}
	return m, true
}

// waitsForRepairJob reports whether the issue is a dependabot-repair issue dependabotStart
// claims (repairMarker): the job's Run closes it, so idle neither marks nor returns it.
func (c issueCtx) waitsForRepairJob() bool {
	_, ok := c.repairMarker()
	return ok
}

// dependabotStart is the first start of a dependabot-repair issue: /lighthouse-fix-pr on the
// head branch of the red Dependabot PR, with the key of the marker's PR and head SHA and the
// cause PR red. It fires once, for an issue without protocol comment, open run or spent key;
// every later red state is rule 13's.
func (c issueCtx) dependabotStart() (planned, bool) {
	m, ok := c.repairMarker()
	if !ok {
		return planned{}, false
	}
	key := fixPRKey(m.PR, m.SHA)
	if len(c.hs) > 0 || c.spent(key) || hasOpenRun(c.repo.History, c.it.Issue) {
		return planned{}, false
	}
	a := c.fresh(triggerFixPR, key, cmdFixPR+" "+strconv.Itoa(m.PR), m.Ref)
	a.Reason = "reason_pr_red"
	a.Cause = causeOf(a.Reason, "")
	a.Prompt = c.fixPRPrompt(a.Command, a.Cause, nil)
	return c.planned(a, c.now), true
}

// fixPRPrompt is fixPRPrompt for this issue; a dependabot-repair issue also gets the boundary
// line right before the controller-run line.
func (c issueCtx) fixPRPrompt(command, cause string, earlier []earlierRun) string {
	p := fixPRPrompt(command, c.it.Issue, c.repo.Language, cause, earlier)
	if !c.noMerge() {
		return p
	}
	i := strings.LastIndex(p, "\n") + 1
	return p[:i] + dependabotBoundary(c.repo.Language) + "\n" + p[i:]
}
