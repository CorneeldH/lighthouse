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
		// Same expression as triage.Target.SoleActive (internal/triage/outcome.go:207-209).
		soleActive: func(b forge.Blocker) bool {
			return b.Status == statusController || (b.Repo == in.Repo && in.OpenRunIssues[b.Issue])
		},
	}
}

const (
	statusController = "Controller"
	statusInProgress = "In progress"
)

// rules lists the rules in report order.
var rules = []struct {
	key   string
	check func(is Issue, c ctx) *Finding
}{
	{"blocked-without-relation", ruleBlockedWithoutRelation},
	{"blocked-lapsed", ruleBlockedLapsed},
	{"relation-without-label", ruleRelationWithoutLabel},
	{"two-wait-labels", ruleTwoWaitLabels},
	{"action-with-block", ruleActionWithBlock},
	{"active-status-with-block", ruleActiveStatusWithBlock},
	{"closed-milestone", ruleClosedMilestone},
	{"wait-cycle", ruleWaitCycle},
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
	fix := removeWait(is, c)
	if len(c.active) > 0 {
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
	// The fix names blocked_issue, else blocked_external (the wait key of the repo).
	key := c.labels.BlockedIssue
	if key == "" {
		key = c.labels.BlockedExternal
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
