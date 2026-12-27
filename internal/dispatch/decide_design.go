package dispatch

import (
	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// KindDesignDecide decides the design point for a brainstorm Handoff (VerdictBrainstorm) when the
// agent decides it: apply starts a brainstorm run without a human (Brainstorm) under TriggerKey,
// the decision key of the issue, or gives the issue back as reason_needs_brainstorm does today.
// Decision nil asks the judge; a headless Decision is the one triage already posted at gate 4c,
// which apply executes without a second judge or Besluit; a human Decision is the ceiling, which
// apply posts and gives back without a judge.
const KindDesignDecide Kind = "design_decide"

// designCeilingReached is the prose of the human Besluit once the issue had its headless
// brainstorm run.
const designCeilingReached = "Ceiling reached: at most one brainstorm run without a human per issue; the issue goes to the human."

// designStartsFailed is the prose of the human Besluit once both starts of the issue's brainstorm run
// failed: its key is spent (runs.Take), so no headless run can start any more.
const designStartsFailed = "The brainstorm run without a human failed to start twice; the issue goes to the human."

// designByAgent reports whether the agent decides the design point: [decisions] names it agent
// and is readable this tick. Otherwise the brainstorm Handoff goes back as it always did.
func (c issueCtx) designByAgent() bool {
	return c.deciderOf(decision.PointDesign) == string(decision.KindAgent) && !c.decisionsDown()
}

// designDecide turns the start a of a brainstorm Handoff that passed the guards (handoffGuards)
// into a KindDesignDecide under the design key of the issue. Once the issue had its headless
// brainstorm run (DesignCeilingReached on the decoded rows of its started runs) it carries the
// human Decision of the ceiling and takes no slot, as it does once both starts under the key failed
// (ReasonArg then names that as its prose); a headless Besluit of triage without a started
// run comes along as the Decision apply executes; else apply asks the judge.
func (c issueCtx) designDecide(a Action, p *parsed) (planned, bool) {
	issue := decision.ObjectIssueOf(c.repo.Snapshot.Repo, c.it.Issue)
	a.Kind, a.TriggerKey, a.Decider = KindDesignDecide, decision.Key(decision.PointDesign, issue), string(decision.KindAgent)
	if prose, ok := DesignClosed(c.repo.History, c.repo.Snapshot.Repo, c.it.Issue); ok {
		a.Decision = &decision.Decision{Point: decision.PointDesign, Object: issue, Answer: decision.AnswerHuman,
			Decider: decision.KindAgent}
		a.ReasonArg = prose
		return planned{Action: a}, true
	}
	if d, ok := c.triageDesign(issue); ok {
		a.Decision = &d
	}
	return c.planned(a, p.Time), true
}

// triageDesign is the newest Besluit on the design point of issue that the token login posted
// (triage at gate 4c), when it is headless; false when there is none or the newest says human, so a
// later human Besluit overrules an earlier headless one.
func (c issueCtx) triageDesign(issue string) (decision.Decision, bool) {
	var out decision.Decision
	for _, p := range c.hs {
		if p.Header.Kind != protocol.KindDecision || p.Comment.Author != c.repo.Snapshot.TokenLogin {
			continue
		}
		if d, ok := decision.ParseComment(p.Header); ok && d.Point == decision.PointDesign && d.Object == issue {
			out = d
		}
	}
	return out, out.Answer == decision.AnswerHeadless && out.Decider == decision.KindAgent
}

// DesignClosed is the prose of the human Besluit when no headless brainstorm run may start any more
// for issue of repo, read from the run rows of history: one started (the ceiling), or both starts
// under its design key failed. false when one may. Triage reads it too, before it asks the judge.
func DesignClosed(history []runs.Row, repo string, issue int) (string, bool) {
	object := decision.ObjectIssueOf(repo, issue)
	key := decision.Key(decision.PointDesign, object)
	if decision.DesignCeilingReached(startedDecisions(history, issue, object, key), object) {
		return designCeilingReached, true
	}
	failed := 0
	for _, row := range history {
		if row.Issue == issue && row.TriggerKey == key && row.Outcome == runs.StartFailed {
			failed++
		}
	}
	return designStartsFailed, failed >= 2
}

// startedDecisions are the decisions of the runs of issue that started a session: neither a
// processless decision row (cmdDecision) nor a failed start counts. A row under the design key
// without a record (the second attempt of a failed start, secondAttempt) counts as the agent's
// headless decision on object.
func startedDecisions(history []runs.Row, issue int, object, key string) []decision.Decision {
	var out []decision.Decision
	for _, row := range history {
		if row.Issue != issue || row.Command == cmdDecision || row.Outcome == runs.StartFailed {
			continue
		}
		d, ok := decision.ParseRecord(row.Decision)
		if !ok && row.TriggerKey == key {
			d, ok = decision.Decision{Point: decision.PointDesign, Object: object, Answer: decision.AnswerHeadless,
				Decider: decision.KindAgent}, true
		}
		if ok {
			out = append(out, d)
		}
	}
	return out
}

// markBrainstorm sets Brainstorm on every start or resume of ps that continues a brainstorm run
// without a human: a resume of its session (the answer to its spec Question among them) or the
// second attempt under its key. Its instructions must keep the brainstorm appendix, which lifts
// the "Never brainstorming" rule of run.md.
func (c issueCtx) markBrainstorm(ps []planned) []planned {
	sessions, keys := c.brainstormRuns()
	for i := range ps {
		switch p := &ps[i]; p.Kind {
		case KindStart:
			p.Brainstorm = p.Brainstorm || keys[p.TriggerKey]
		case KindResume, KindQuestionDecide:
			p.Brainstorm = p.Brainstorm || sessions[p.SessionID]
		}
	}
	return ps
}

// brainstormRuns are the sessions and trigger keys of the issue's headless brainstorm runs: rows
// with a headless design record, and every row under the issue's design key (a second attempt,
// secondAttempt, carries no record).
func (c issueCtx) brainstormRuns() (sessions, keys map[string]bool) {
	sessions, keys = map[string]bool{}, map[string]bool{}
	designKey := decision.Key(decision.PointDesign, decision.ObjectIssueOf(c.repo.Snapshot.Repo, c.it.Issue))
	for _, row := range c.repo.History {
		if row.Issue != c.it.Issue || !headlessDesign(row) && row.TriggerKey != designKey {
			continue
		}
		sessions[row.SessionID], keys[row.TriggerKey] = row.SessionID != "", true
	}
	return sessions, keys
}

// headlessDesign reports whether row records a headless decision on the design point.
func headlessDesign(row runs.Row) bool {
	d, ok := decision.ParseRecord(row.Decision)
	return ok && d.Point == decision.PointDesign && d.Answer == decision.AnswerHeadless
}
