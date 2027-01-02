package dispatch

import (
	"slices"
	"strconv"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

const (
	// KindDecisionQuestion posts the Question of Decision.Point about PR on HeadSHA (need: do, no
	// session): decisions-change, merge, or ci-rerun about Job. It closes run RunID as question, with
	// ReasonArg (askArg, ciRerunArg) as its reason and
	// Decision (the asked record, with the session of the run) on its row. End ends the claude of a
	// session run, as for any question close.
	KindDecisionQuestion Kind = "decision_question"
	// KindClaimDecision posts Decision, a human yes, as the 🤖 Decision and opens the processless
	// decision row (Command cmdDecision) under TriggerKey for SessionID on Branch: no workspace,
	// no process. A failed post claims nothing.
	KindClaimDecision Kind = "claim_decision"
	// KindRerunJob posts Decision, a human flaky, as the 🤖 Decision, opens the processless decision
	// row under TriggerKey for SessionID on Branch as KindClaimDecision does, and then runs the red
	// job Job of PR again, only while its head is still HeadSHA. A failed post reruns nothing; a
	// rerun the forge refuses closes the row as returned, its reason starting with rerunRefused. With
	// RunID (decider agent, replaceByRerun) it first closes that run, and without Decision it posts
	// nothing: RowDecision is then the record of a verdict posted before.
	KindRerunJob Kind = "rerun_job"
)

// decisionsArg is the close reason of a run that asked the decisions-change Question about PR pr
// on head: the answer finds the asking row by it.
func decisionsArg(pr int, head string) string {
	return "decisions:" + strconv.Itoa(pr) + ":" + head
}

// askArg is the close reason of a run that asked the Question of point about PR pr on head:
// decisionsArg for decisions-change, else the point's own.
func askArg(point string, pr int, head string) string {
	if point == decision.PointDecisionsChange {
		return decisionsArg(pr, head)
	}
	return "ask-" + point + ":" + strconv.Itoa(pr) + ":" + head
}

// isDecisionRow reports whether row is a processless decision row: opened on a human yes, it
// owns the PR of its branch until it merges, but runs no process.
func isDecisionRow(row runs.Row) bool { return row.Command == cmdDecision }

// processless reports whether row runs no agent session in a workplace: a push row or a decision
// row. Such a row has no done note, frees no slot when it closes, and hands no slot to the
// fix-pr start that replaces it.
func processless(row runs.Row) bool { return isPush(row) || isDecisionRow(row) }

// decided reports whether a human said yes to point for pr on its head: a row of that decision
// key exists whose record answers yes. A head that moved has no such row: a new decision.
func (c runCtx) decided(point string, pr forge.PR) bool {
	key := decision.Key(point, decision.ObjectPR(pr.Number, pr.HeadSHA))
	return slices.ContainsFunc(c.history, func(r runs.Row) bool {
		d, ok := decision.ParseRecord(r.Decision)
		return r.TriggerKey == key && ok && d.Point == point && d.Answer == decision.AnswerYes
	})
}

// mergeGate is what a decision point does to the merge of a PR this tick: the widening of
// [decisions] (decisions-change, wideningGate) or the decider of merge (mergeDeciderGate).
type mergeGate int

const (
	// gateOpen lets the merge go on: the point does not apply, or a human said yes on its head.
	gateOpen mergeGate = iota
	// gateHold holds the merge this tick without a Question: the tick could not measure the widening,
	// or could not read [decisions].
	gateHold
	// gateAsk holds the merge on the Question of the point: decisions-change or merge.
	gateAsk
)

// wideningGate is the gate of pr for a run: open once a human said yes to it on its head, else
// hold while its widening is unknown and ask while it widens [decisions].
func (c runCtx) wideningGate(pr forge.PR) mergeGate {
	switch {
	case !pr.WidensDecisions && !pr.WideningUnknown || c.decided(decision.PointDecisionsChange, pr):
		return gateOpen
	case pr.WideningUnknown:
		return gateHold
	}
	return gateAsk
}

// decisionsWait holds the merge of pr, which widens [decisions], until a human decides: the run
// closes on the decisions-change Question about pr on its head, which carries no session (an
// answer never resumes one). The row's record keeps the session of the run, for the fix-pr run
// of a no.
func (c runCtx) decisionsWait(pr forge.PR) (Action, bool, *fixPRStart) {
	return c.askPoint(decision.PointDecisionsChange, pr)
}

// mergeDeciderGate is the gate of the decision point merge for pr: a repo whose [decisions] cannot
// be read holds every merge (no point acts); a point whose decider is not human keeps its rule,
// and so does one a human said yes to on this head.
func (c runCtx) mergeDeciderGate(pr forge.PR) mergeGate {
	switch {
	case c.decisionsDown:
		return gateHold
	case c.deciders[decision.PointMerge] != decision.KindHuman || c.decided(decision.PointMerge, pr):
		return gateOpen
	}
	return gateAsk
}

// askPoint closes the run on the Question of point about pr on its head, which carries no session.
func (c runCtx) askPoint(point string, pr forge.PR) (Action, bool, *fixPRStart) {
	a := c.closed(runs.Question)
	a.Kind, a.ReasonArg = KindDecisionQuestion, askArg(point, pr.Number, pr.HeadSHA)
	a.PR, a.HeadSHA, a.PRURL = pr.Number, pr.HeadSHA, pr.URL
	a.Decision = &decision.Decision{Point: point,
		Object: decision.ObjectPR(pr.Number, pr.HeadSHA), Decider: decision.KindHuman, Session: c.row.SessionID}
	return a, true, nil
}

// decisionOutcome is outcome for a decision row, which runs no process and has no workplace or
// transcript: only merged, closedIssue, mergeReady, green, prClosed, fixPR and timeout hold. No
// action touches a session: Stop and End stay false.
func (c runCtx) decisionOutcome() (Action, bool, *fixPRStart) {
	for _, rule := range []func() (Action, bool, *fixPRStart){
		noStart(c.merged), noStart(c.closedIssue), c.mergeReady, noStart(c.green), noStart(c.prClosed), c.fixPR,
		noStart(c.timeout),
	} {
		if a, ok, fix := rule(); ok {
			a.Stop, a.End = false, false
			return a, true, fix
		}
	}
	return Action{}, false, nil
}
