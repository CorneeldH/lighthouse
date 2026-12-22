package dispatch

import (
	"slices"
	"strconv"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// mergeQuestion reports whether h is the merge pusher's 🤖 Vraag on workflow-merge: it names the
// point, the PR and the head. A session in it changes nothing: an answer to it never resumes a
// session.
func mergeQuestion(h protocol.Header) bool { return pointQuestion(h, decision.PointWorkflowMerge) }

// decisionsQuestion reports whether h is the 🤖 Vraag on decisions-change: point, PR and head.
func decisionsQuestion(h protocol.Header) bool {
	return pointQuestion(h, decision.PointDecisionsChange)
}

// pointQuestion reports whether h is a 🤖 Vraag on point about a PR on a head.
func pointQuestion(h protocol.Header, point string) bool {
	return h.Kind == protocol.KindQuestion && h.Fields["point"] == point && h.Fields["pr"] != "" && h.Fields["head"] != ""
}

// answerDecision handles a yes or no to a merge or decisions-change Question. Only the first
// readable answer counts (decision.ParseAnswer over answersTo); without one nothing happens and
// the Question stays open. It never resumes a session. The answer binds to the row that asked
// exactly this point and object (askingRow): without one the issue goes back. The action of an
// answer carries no CommentID: no 🚀 goes on the answer, so the first answer stays the first.
func (c issueCtx) answerDecision(q *parsed) (planned, bool) {
	ans, answer, reason, ok := c.firstReadable(q.Comment.ID)
	pr, head, valid := decision.ParseObjectPR("pr:" + q.Header.Fields["pr"] + "@" + q.Header.Fields["head"])
	if !ok || !valid {
		return planned{}, false
	}
	row, asked := c.askingRow(q, pr, head)
	if !asked {
		return c.returned("reason_answer_no_object", ""), true
	}
	d := *withAnswer(*askedOf(row, "", q, ans), answer)
	p, ok := c.answerRoute(q, pr, head, reason, d, parseTime(ans.CreatedAt))
	p.AskingRunID = row.ID // the row a no with no executing row attaches its shadow verdict to
	return p, ok
}

// answerRoute is the plan of the human answer d to Question q about PR pr on head.
func (c issueCtx) answerRoute(q *parsed, pr int, head, reason string, d decision.Decision, at time.Time) (planned, bool) {
	switch {
	case decisionsQuestion(q.Header):
		return c.decisionsAnswer(pr, head, reason, d)
	case d.Answer == decision.AnswerYes:
		return c.mergeYes(pr, head, d, at)
	}
	return c.decisionNo(pr, head, "", reason, d)
}

// askingRow is the row that asked Question q about PR pr on head: the merge pusher's row for a
// merge Question, the closed run for a decisions-change Question.
func (c issueCtx) askingRow(q *parsed, pr int, head string) (runs.Row, bool) {
	if mergeQuestion(q.Header) {
		return c.newestAsking(q.Time, func(r runs.Row) bool { return c.asksMerge(r, decision.ObjectPR(pr, head)) })
	}
	return c.newestAsking(q.Time, func(r runs.Row) bool { return c.asksDecisions(r, pr, head) })
}

// firstReadable is the first human answer to the comment with id that reads as yes or no, with
// its answer and reason; ok false when none does. A comment of the token login is no human
// answer: a machine says yes only through its own decider.
func (c issueCtx) firstReadable(id int64) (ans Comment, answer, reason string, ok bool) {
	for _, com := range c.answersTo(id) {
		if com.Author == c.repo.Snapshot.TokenLogin {
			continue
		}
		if answer, reason, ok = decision.ParseAnswer(com.Body); ok {
			return com, answer, reason, true
		}
	}
	return Comment{}, "", "", false
}

// newestAsking is the newest row of the history that asks (asks) and started before t.
func (c issueCtx) newestAsking(t time.Time, asks func(runs.Row) bool) (runs.Row, bool) {
	var best runs.Row
	found := false
	for _, r := range c.repo.History {
		if !asks(r) || !r.StartedAt.Before(t) || found && r.StartedAt.Before(best.StartedAt) {
			continue
		}
		best, found = r, true
	}
	return best, found
}

// asksDecisions reports whether r is a run of this issue that closed on the decisions-change
// Question about PR pr on head: its close reason is decisionsArg and its record names that point
// and object. Any command can ask it: an agent run, a push row, a decision row.
func (c issueCtx) asksDecisions(r runs.Row, pr int, head string) bool {
	if r.Issue != c.it.Issue || r.Outcome != runs.Question || r.Reason != decisionsArg(pr, head) {
		return false
	}
	d, ok := decision.ParseRecord(r.Decision)
	return ok && d.Point == decision.PointDecisionsChange && d.Object == decision.ObjectPR(pr, head)
}

// asksMerge reports whether r is a merge pusher row of this issue that closed on the
// workflow-merge Question about object.
func (c issueCtx) asksMerge(r runs.Row, object string) bool {
	if r.Issue != c.it.Issue || !isPush(r) || r.Outcome != runs.Question {
		return false
	}
	if _, _, _, merge := mergeRowKey(r.TriggerKey); !merge {
		return false
	}
	d, ok := decision.ParseRecord(r.Decision)
	return ok && d.Point == decision.PointWorkflowMerge && d.Object == object
}

// mergeYes starts the merge pusher approved for a human yes on PR pr at head, carrying d. A row
// that already holds the decision key gets nothing, nor does a PR that no longer stands open. A PR
// open on another head merges nothing of the new head: the yes opens the processless decision row
// under the key of the asked head (claimDecision), which owns the PR and asks again for the new
// head on its way to a merge. With the pusher off the issue goes back.
func (c issueCtx) mergeYes(pr int, head string, d decision.Decision, at time.Time) (planned, bool) {
	key := decision.Key(decision.PointWorkflowMerge, decision.ObjectPR(pr, head))
	open, ok := c.openPR(pr)
	switch {
	case c.spent(key) || !ok:
		return planned{}, false
	case open.HeadSHA != head:
		return c.claimDecision(key, open, "", d), true
	case !c.repo.WorkflowPush:
		return c.returned("reason_pusher_off", ""), true
	}
	p := c.mergeRowPush(open, true, 1, at)
	p.Decision = &d
	return p, true
}

// decisionsAnswer is the yes or no of a human to the decisions-change Question about PR pr on head,
// carrying d, whose session is that of the run that asked it. A yes opens the processless decision
// row under the decision key with that session (once: a spent key gets nothing; a PR no longer
// open neither); a no is the fix-pr run of decisionNo, with that session.
func (c issueCtx) decisionsAnswer(pr int, head, reason string, d decision.Decision) (planned, bool) {
	if d.Answer != decision.AnswerYes {
		return c.decisionNo(pr, head, d.Session, reason, d)
	}
	key := decision.Key(decision.PointDecisionsChange, decision.ObjectPR(pr, head))
	open, ok := c.openPR(pr)
	if c.spent(key) || !ok {
		return planned{}, false
	}
	return c.claimDecision(key, open, d.Session, d), true
}

// openPR is the open PR number pr of the item, on a branch git may see.
func (c issueCtx) openPR(pr int) (forge.PR, bool) {
	i := slices.IndexFunc(c.it.PRs, func(p forge.PR) bool {
		return p.Number == pr && p.State == "OPEN" && validBranch(p.HeadRef)
	})
	if i < 0 {
		return forge.PR{}, false
	}
	return c.it.PRs[i], true
}

// claimDecision is the KindClaimDecision of a human yes d under key: apply posts d as the 🤖
// Decision and opens the decision row for session on the branch of pr, so the row owns the PR.
func (c issueCtx) claimDecision(key string, pr forge.PR, session string, d decision.Decision) planned {
	a := c.base
	a.Kind, a.Trigger, a.TriggerKey, a.Command, a.Branch = KindClaimDecision, triggerDecision, key, cmdDecision, pr.HeadRef
	a.SessionID, a.PR, a.HeadSHA, a.Decision = session, pr.Number, pr.HeadSHA, &d
	return planned{Action: a}
}

// decisionNo is the fix-pr start of a human no on PR pr at head, carrying d (decisionNoFix), with
// session as the session of a Returned. A PR that is no longer open, or whose branch is not this
// repository's to work on, starts nothing: the issue goes back with the no and its reason.
func (c issueCtx) decisionNo(pr int, head, session, reason string, d decision.Decision) (planned, bool) {
	i := slices.IndexFunc(c.it.PRs, func(p forge.PR) bool {
		return p.Number == pr && p.State == "OPEN" && validBranch(p.HeadRef) && !p.CrossRepo
	})
	if i < 0 {
		p := c.returned("reason_decision_no", reason)
		p.SessionID, p.Decision = session, &d
		return p, true
	}
	asked := c.it.PRs[i]
	asked.HeadSHA = head // the fix-pr key is of the head the no answered
	return c.decisionNoFix(asked, session, reason, d)
}

// decisionNoFix plans the fix-pr start for a human no on pr at pr.HeadSHA: reason_decision_no with
// the human reason as argument, carrying d (apply posts it as the 🤖 Decision first). session is
// the session of the Returned; a KindStart gets a new one (claimStart). At maxFixPRRuns fix-pr
// runs on the PR the issue goes back with reason_decision_no_ceiling; a fix-pr key a run already
// spent gives it back with reason_decision_no, as fixPR does; the ceiling wins when both hold.
func (c issueCtx) decisionNoFix(pr forge.PR, session, reason string, d decision.Decision) (planned, bool) {
	key := fixPRKey(pr.Number, pr.HeadSHA)
	var p planned
	switch {
	case fixPRRuns(c.repo.History, c.it.Issue, pr.Number) >= maxFixPRRuns:
		p = c.returned("reason_decision_no_ceiling", reason)
	case c.spent(key):
		p = c.returned("reason_decision_no", reason)
	default:
		p = c.decisionFixStart(pr, key, reason)
	}
	p.SessionID, p.Decision = session, &d
	return p, true
}

// decisionFixStart is the fix-pr start on pr under key for a human no with reason. It replaces no
// run that closes in this tick, so it takes a slot of its own.
func (c issueCtx) decisionFixStart(pr forge.PR, key, reason string) planned {
	a := c.fresh(triggerFixPR, key, cmdFixPR+" "+strconv.Itoa(pr.Number), pr.HeadRef)
	a.Reason, a.ReasonArg = "reason_decision_no", reason
	a.Cause = causeOf(a.Reason, reason)
	a.Prompt = c.fixPRPrompt(a.Command, a.Cause, earlierFixPRRuns(c.repo.History, c.it.Issue, pr.Number))
	return c.planned(a, c.now)
}
