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
// the Question stays open. It never resumes a session. The action of an answer carries no
// CommentID: no 🚀 goes on the answer, so the first answer stays the first. The decisions-change
// point acts on nothing here.
func (c issueCtx) answerDecision(q *parsed) (planned, bool) {
	ans, answer, reason, ok := c.firstReadable(q.Comment.ID)
	pr, head, valid := decision.ParseObjectPR("pr:" + q.Header.Fields["pr"] + "@" + q.Header.Fields["head"])
	if !ok || !valid || !mergeQuestion(q.Header) {
		return planned{}, false
	}
	row, asked := c.askingMergeRow(decision.ObjectPR(pr, head), q.Time)
	if !asked {
		return c.returned("reason_answer_no_object", ""), true
	}
	d := *withAnswer(*askedOf(row, "", q, ans), answer)
	if answer == decision.AnswerYes {
		return c.mergeYes(pr, head, d, parseTime(ans.CreatedAt))
	}
	return c.mergeNo(pr, head, reason, d)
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

// askingMergeRow is the newest merge pusher row of the issue that closed on a workflow-merge
// Question about object and started before t: a row of the merge-pusher keys whose record names
// that point and object.
func (c issueCtx) askingMergeRow(object string, t time.Time) (runs.Row, bool) {
	var best runs.Row
	found := false
	for _, r := range c.repo.History {
		if !c.asksMerge(r, object) || !r.StartedAt.Before(t) || found && r.StartedAt.Before(best.StartedAt) {
			continue
		}
		best, found = r, true
	}
	return best, found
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
// that already holds the decision key gets nothing, nor does a PR that no longer stands open on
// head: a moved head is a new request. With the pusher off the issue goes back.
func (c issueCtx) mergeYes(pr int, head string, d decision.Decision, at time.Time) (planned, bool) {
	if c.spent(decision.Key(decision.PointWorkflowMerge, decision.ObjectPR(pr, head))) {
		return planned{}, false
	}
	i := slices.IndexFunc(c.it.PRs, func(p forge.PR) bool {
		return p.Number == pr && p.HeadSHA == head && p.State == "OPEN" && validBranch(p.HeadRef)
	})
	if i < 0 {
		return planned{}, false
	}
	if !c.repo.WorkflowPush {
		return c.returned("reason_pusher_off", ""), true
	}
	p := c.mergeRowPush(c.it.PRs[i], true, 1, at)
	p.Decision = &d
	return p, true
}

// mergeNo is the fix-pr start of a human no on PR pr at head, carrying d (decisionNoFix). A PR that
// is no longer open, or whose branch is not this repository's to work on, starts nothing: the
// issue goes back with the no and its reason.
func (c issueCtx) mergeNo(pr int, head, reason string, d decision.Decision) (planned, bool) {
	i := slices.IndexFunc(c.it.PRs, func(p forge.PR) bool {
		return p.Number == pr && p.State == "OPEN" && validBranch(p.HeadRef) && !p.CrossRepo
	})
	if i < 0 {
		p := c.returned("reason_decision_no", reason)
		p.Decision = &d
		return p, true
	}
	asked := c.it.PRs[i]
	asked.HeadSHA = head // the fix-pr key is of the head the no answered
	return c.decisionNoFix(asked, "", reason, d)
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
