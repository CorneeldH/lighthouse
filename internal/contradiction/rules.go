package contradiction

import (
	"fmt"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// ctx bundles what every rule reads of one issue.
type ctx struct {
	repo   string
	labels repoconfig.Labels
	has    func(name string) bool
	all    []forge.Blocker
	active []forge.Blocker
	status string
	parked bool
	// soleActive is the exception of #1004: the blocker is a controller or has an open run.
	soleActive issuestate.SoleActive
	// cycle is the shortest wait cycle through the issue, nil outside one.
	cycle []int
	// blockersKnown is false when the blockers of the issue were not read (off the board, no
	// board, GitLab): all and active are then empty, not "no blocker".
	blockersKnown bool
}

func newCtx(in Input, is Issue, l repoconfig.Labels) ctx {
	return ctx{
		repo:   in.Repo,
		labels: l,
		// An empty label name is never present, as in issuestate.GateZero.
		has:    func(name string) bool { return name != "" && slices.Contains(is.Labels, name) },
		status: is.Status,
		parked: is.ParkedByTick,
		all:    is.Blockers,
		active: issuestate.ActiveBlockers(is.Blockers),
		// The same exception as triage.Target.SoleActive.
		soleActive: issuestate.SoleActiveIn(in.Repo, in.OpenRunIssues),
	}
}

const (
	statusController = "Controller"
	statusInProgress = "In progress"
)

// The rule keys; boardRules, runRules and blockerRules name rules by these.
const (
	keyBlockedWithoutRelation = "blocked-without-relation"
	keyBlockedLapsed          = "blocked-lapsed"
	keyRelationWithoutLabel   = "relation-without-label"
	keyTwoWaitLabels          = "two-wait-labels"
	keyActionWithBlock        = "action-with-block"
	keyActiveStatusWithBlock  = "active-status-with-block"
	keyClosedMilestone        = "closed-milestone"
	keyWaitCycle              = "wait-cycle"
)

// rules lists the rules in report order.
var rules = []struct {
	key   string
	check func(is Issue, c ctx) *Finding
}{
	{keyBlockedWithoutRelation, ruleBlockedWithoutRelation},
	{keyBlockedLapsed, ruleBlockedLapsed},
	{keyRelationWithoutLabel, ruleRelationWithoutLabel},
	{keyTwoWaitLabels, ruleTwoWaitLabels},
	{keyActionWithBlock, ruleActionWithBlock},
	{keyActiveStatusWithBlock, ruleActiveStatusWithBlock},
	{keyClosedMilestone, ruleClosedMilestone},
	{keyWaitCycle, ruleWaitCycle},
}

// RuleKeys are the keys of the fixed rules, in report order. The model job issue-contradictions
// lists them as the contradictions it must not report again.
func RuleKeys() []string {
	keys := make([]string, len(rules))
	for i, r := range rules {
		keys[i] = r.key
	}
	return keys
}

func removeWait(is Issue, c ctx) string {
	return fmt.Sprintf("lighthouse forge issue edit %d --remove-label %s", is.Number, c.labels.BlockedIssue)
}

func ruleBlockedWithoutRelation(is Issue, c ctx) *Finding {
	if !c.has(c.labels.BlockedIssue) || len(c.all) != 0 {
		return nil
	}
	return &Finding{
		Reason: fmt.Sprintf("Label %s, maar geen blocked_by-relatie.", c.labels.BlockedIssue),
		Fix:    removeWait(is, c),
	}
}

func ruleBlockedLapsed(is Issue, c ctx) *Finding {
	if !c.has(c.labels.BlockedIssue) || len(c.all) == 0 || len(c.active) != 0 {
		return nil
	}
	return &Finding{
		Reason: fmt.Sprintf("Label %s, maar elke blocker is gesloten of heeft een gemergde PR.", c.labels.BlockedIssue),
		Fix:    removeWait(is, c),
	}
}

func ruleRelationWithoutLabel(is Issue, c ctx) *Finding {
	if len(c.active) == 0 || c.has(c.labels.BlockedIssue) || c.has(c.labels.BlockedExternal) {
		return nil
	}
	if c.mayActivate() {
		return nil
	}
	return &Finding{
		Reason: fmt.Sprintf("Een open blocker, maar geen label %s of %s.", c.labels.BlockedIssue, c.labels.BlockedExternal),
		Fix:    fmt.Sprintf("lighthouse forge issue edit %d --add-label %s", is.Number, c.labels.BlockedIssue),
	}
}

func ruleTwoWaitLabels(is Issue, c ctx) *Finding {
	if !c.has(c.labels.BlockedIssue) || !c.has(c.labels.BlockedExternal) {
		return nil
	}
	// Which label goes depends on the blockers; unknown blockers give no fix.
	fix := ""
	switch {
	case !c.blockersKnown:
	case len(c.active) == 0:
		fix = removeWait(is, c)
	default:
		fix = fmt.Sprintf("lighthouse forge issue edit %d --add-label %s --remove-label %s",
			is.Number, c.labels.BlockedIssue, c.labels.BlockedExternal)
	}
	return &Finding{
		Reason: fmt.Sprintf("De labels %s en %s staan samen.", c.labels.BlockedIssue, c.labels.BlockedExternal),
		Fix:    fix,
	}
}

func ruleActionWithBlock(is Issue, c ctx) *Finding {
	if !c.has(c.labels.NeedsAction) || (!c.has(c.labels.BlockedIssue) && !c.has(c.labels.BlockedExternal)) {
		return nil
	}
	// `lighthouse state label` takes a key, not a label name: the key of the wait label present,
	// blocked_issue first, as the state command ranks them.
	key := issuestate.KeyBlockedIssue
	if !c.has(c.labels.BlockedIssue) {
		key = issuestate.KeyBlockedExternal
	}
	return &Finding{
		Reason: fmt.Sprintf("Label %s staat naast een blokkadelabel.", c.labels.NeedsAction),
		Fix:    fmt.Sprintf("lighthouse state label %d %s", is.Number, key),
	}
}

func ruleClosedMilestone(is Issue, c ctx) *Finding {
	if is.MilestoneState != "closed" {
		return nil
	}
	return &Finding{
		Reason: "Open issue in een gesloten milestone.",
		Fix:    fmt.Sprintf("lighthouse forge issue edit %d --milestone <open milestone>", is.Number),
	}
}

// ruleActiveStatusWithBlock reports an issue on an active status (Controller, In progress) that
// is blocked. A lone active blocker without a block label may stay on Controller (#1004), and an
// issue the tick parked is on Controller on purpose.
func ruleActiveStatusWithBlock(is Issue, c ctx) *Finding {
	if c.status != statusController && c.status != statusInProgress {
		return nil
	}
	labelled := c.has(c.labels.BlockedIssue) || c.has(c.labels.BlockedExternal)
	if !labelled && len(c.active) == 0 {
		return nil
	}
	if c.status == statusController && (c.parked || (!labelled && c.mayActivate())) {
		return nil
	}
	return &Finding{
		Reason: fmt.Sprintf("Status %s, maar het issue is geblokkeerd.", c.status),
		Fix:    fmt.Sprintf("lighthouse forge issue status %d \"To do\"", is.Number),
	}
}

func (c ctx) mayActivate() bool {
	ok, _ := issuestate.MayActivate(c.all, c.soleActive)
	return ok
}
