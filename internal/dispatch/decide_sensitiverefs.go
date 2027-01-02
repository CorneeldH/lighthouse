package dispatch

import "github.com/CorneeldH/lighthouse/internal/forge"

// reasonSensitiveRefs is the Returned reason of a run whose forge write the sensitive-reference
// check refused (#1170). It never carries a ReasonArg: its text is fixed words only.
const reasonSensitiveRefs = "reason_sensitive_refs"

// States of RepoInput.SensitiveRefs besides "" (component off).
const (
	SensitiveRefsOn      = "on"      // on, and the tick left a copy of the name list
	SensitiveRefsMissing = "missing" // on, and the tick could not copy the name list
)

// Literal reasons of the defers holdSensitiveRefs makes; English, like the other brake texts.
const (
	DeferSensitiveRefsMissing = "sensitive-refs: list missing"
	DeferSensitiveRefsNode    = "sensitive-refs: list not available on node"
)

// sensitiveRefs hands back a session that is Done without a PR, Handoff or Question while the
// forge guard of the run noted a refused write (its note from the run's start on): the run could
// not post what it meant to, so "no handoff or question" would be the wrong reason. A run that
// recovered and posted a valid Handoff is not handed back.
func (c runCtx) sensitiveRefs() (Action, bool) {
	anyPR := c.anyPR(func(forge.PR) bool { return true })
	return c.returned(reasonSensitiveRefs, ""),
		c.done() && !c.handoff && !anyPR && c.state.SensitiveRefs.OfRun(c.row.StartedAt)
}

// holdSensitiveRefs turns every start and resume of a repo whose sensitive-refs component is on
// into a defer when its run cannot check its forge writes: while the tick could not copy the name
// list, and for a run on a node, whose state directory never gets the copy (the node API carries
// no list). A push runs no session and passes; other actions pass untouched.
func holdSensitiveRefs(repos []RepoInput, ps []planned) []planned {
	state := map[string]string{}
	for _, r := range repos {
		if r.SensitiveRefs != "" {
			state[r.Snapshot.Repo] = r.SensitiveRefs
		}
	}
	if len(state) == 0 {
		return ps
	}
	for i, p := range ps {
		if p.group() != 2 || p.Kind == KindPush {
			continue
		}
		if reason := sensitiveRefsHeld(state[p.Repo], p.node); reason != "" {
			ps[i] = planned{Action: Action{Kind: KindDefer, Repo: p.Repo, Issue: p.Issue, Schedule: p.Schedule,
				Slot: p.Slot, Language: p.Language, Reason: reason}}
		}
	}
	return ps
}

// sensitiveRefsHeld is the defer reason of a run on node in a repo with sensitive-refs state, ""
// when it may start.
func sensitiveRefsHeld(state, node string) string {
	switch {
	case state == SensitiveRefsMissing:
		return DeferSensitiveRefsMissing
	case state == SensitiveRefsOn && node != "":
		return DeferSensitiveRefsNode
	}
	return ""
}
