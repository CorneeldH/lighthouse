package dispatch

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// KindResumeDecide asks the judge whether the work on the issue can continue without a human
// after the own 🤖 Investigated InvestigatedID with label needs_session. Apply records the verdict
// under TriggerKey: resume starts a fresh session with Prompt on the place of the run that gave
// the issue back (SessionID, Branch) and moves the board item ItemID to Controller, human leaves the
// issue as the investigation left it.
const KindResumeDecide Kind = "resume_decide"

// triggerResume is the trigger of the run a resume decision starts.
const triggerResume = runs.TriggerResume

// resumeDecide plans the judge of the resume point on an open To do item without an open run whose
// last protocol comment is its own 🤖 Investigated asking for needs_session, with that label on the
// item, after a Returned of the token login with a run row of the issue on a usable branch
// (investigationOf; without any row there is no place to continue on): the state
// applyFinishInvestigated leaves. The resume point must be the agent's with [decisions] readable,
// its key unspent and the ceiling of agent resumes not reached. It calls no forge. The action is
// placed like a resume of the run that gave back, so the brake counts it for the slot its run takes.
func (c issueCtx) resumeDecide() (planned, bool) {
	inv, ok := c.resumableInvestigated()
	if !ok {
		return planned{}, false
	}
	key := decision.Key(decision.PointResume, decision.ObjectInvestigatedOf(inv.Comment.ID))
	if c.spent(key) || decision.ResumeCeilingReached(resumeEvents(c.repo.History, c.it.Issue, c.it.PRs)) {
		return planned{}, false
	}
	ret := c.returnedBefore(inv)
	if ret == nil {
		return planned{}, false
	}
	where, ok := c.investigationOf(ret)
	if !ok || !where.hasRow {
		return planned{}, false
	}
	handoff := ""
	if h := c.handoffBefore(ret); h != nil {
		handoff = h.Comment.Body
	}
	a := c.base
	a.Kind, a.TriggerKey, a.Decider, a.InvestigatedID = KindResumeDecide, key, string(decision.KindAgent), inv.Comment.ID
	a.SessionID, a.Branch, a.ItemID = where.row.SessionID, where.branch, c.it.ItemID
	a.Prompt = resumePrompt(c.it.Issue, ret, inv, handoff)
	return c.planned(a, inv.Time), true
}

// resumableInvestigated is the last protocol comment when the resume point may take it: the own
// Investigated with label needs_session on an open item that carries that label and has no open
// run, the agent deciding the resume point and [decisions] readable.
func (c issueCtx) resumableInvestigated() (*parsed, bool) {
	if c.deciderOf(decision.PointResume) != string(decision.KindAgent) || c.decisionsDown() {
		return nil, false
	}
	if c.it.State != "OPEN" || !c.heldForSession() || hasOpenRun(c.repo.History, c.it.Issue) {
		return nil, false
	}
	last := lastProtocol(c.hs)
	if last == nil || !c.ownInvestigatedComment(last) || investigatedLabel(last.Header.Fields["label"]) != "needs_session" {
		return nil, false
	}
	return last, true
}

// heldForSession reports whether the item carries the needs_session label and not needs_action: the
// label the finish of an investigation with needs_session set, which a human did not change.
func (c issueCtx) heldForSession() bool {
	l := c.repo.Labels
	has := func(name string) bool { return name != "" && slices.Contains(c.it.Labels, name) }
	return has(l.NeedsSession) && !has(l.NeedsAction)
}

// returnedBefore is the last 🤖 Returned of the token login before p, nil when there is none.
func (c issueCtx) returnedBefore(p *parsed) *parsed {
	var ret *parsed
	for i := range c.hs {
		if c.hs[i].Comment.ID == p.Comment.ID {
			break
		}
		if h := &c.hs[i]; h.Header.Kind == protocol.KindReturned && h.Comment.Author == c.repo.Snapshot.TokenLogin {
			ret = h
		}
	}
	return ret
}

// resumeEvents is the decision history of issue for the resume ceiling, one event per row in
// history order. Human marks an answer row on a human comment (key answer:<id>, no agent decider);
// a repair, permission or pushed row takes trigger answer too but never counts. Merge marks a
// merge pusher row (key merge:<pr>:<head> or decision:workflow-merge:…) that merged: closed done
// with its PR merged on that head among prs.
func resumeEvents(history []runs.Row, issue int, prs []forge.PR) []decision.Event {
	var out []decision.Event
	for _, row := range history {
		if row.Issue != issue {
			continue
		}
		out = append(out, decision.Event{Decision: row.Decision, Human: humanAnswer(row), Merge: mergedByPusher(row, prs)})
	}
	return out
}

// humanAnswer reports whether row resumed or started on a human's answer: trigger answer under the
// key answer:<comment id>, without a decision by agent.
func humanAnswer(row runs.Row) bool {
	if row.Trigger != triggerAnswer || !strings.HasPrefix(row.TriggerKey, triggerAnswer+":") {
		return false
	}
	d, ok := decision.ParseRecord(row.Decision)
	return !ok || d.Decider != decision.KindAgent
}

// mergedByPusher reports whether row is a merge pusher row (command push, a merge key) that
// closed as done while prs show its PR merged on the row's head. Done alone is no proof: a tick
// rule can close a push row done without a merge (closedIssue, green on a noMerge issue).
func mergedByPusher(row runs.Row, prs []forge.PR) bool {
	pr, head, _, ok := mergeRowKey(row.TriggerKey)
	if !ok || !isPush(row) || row.Open || row.Outcome != runs.Done {
		return false
	}
	return slices.ContainsFunc(prs, func(p forge.PR) bool {
		return p.Number == pr && p.HeadSHA == head && p.State == "MERGED"
	})
}

// resumePrompt is the prompt of the session a resume decision starts on issue: the Returned and
// its reason, the cause of the Investigated, and the last Handoff before the return ("" none).
func resumePrompt(issue int, returned, investigated *parsed, handoff string) string {
	lines := []string{
		"continue the work on issue #" + strconv.Itoa(issue) + " after its return (controller-run)",
		"returned: " + cmp.Or(returned.Comment.URL, strconv.FormatInt(returned.Comment.ID, 10)),
		"reason: " + returned.Header.Fields["reason"],
		"investigated: " + cmp.Or(investigated.Comment.URL, strconv.FormatInt(investigated.Comment.ID, 10)),
		"cause: " + investigated.Header.Fields["cause"],
	}
	if handoff != "" {
		lines = append(lines, "last handoff:", handoff)
	}
	return strings.Join(lines, "\n")
}
