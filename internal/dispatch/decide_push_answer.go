package dispatch

import (
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// endOfTime bounds a window that has no end yet: the answers to the newest push row.
var endOfTime = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)

// askingPushRow is the newest push row of the issue with Outcome == runs.Question and StartedAt
// before t (the Question's time). Not EndedAt: the pusher posts its Question first and closes its
// row afterwards. A merge-pusher row, which also closes as question, never asks a push Question,
// nor does a row whose record names another point.
func (c issueCtx) askingPushRow(t time.Time) (runs.Row, bool) {
	var best runs.Row
	found := false
	for _, r := range c.repo.History {
		if !c.asksPush(r) || !r.StartedAt.Before(t) || found && r.StartedAt.Before(best.StartedAt) {
			continue
		}
		best, found = r, true
	}
	return best, found
}

// asksPush reports whether r is a push row of this issue that closed on a workflow-push Question:
// no merge-pusher key, and a record of workflow-push, a legacy one or none.
func (c issueCtx) asksPush(r runs.Row) bool {
	if r.Issue != c.it.Issue || !isPush(r) || r.Outcome != runs.Question {
		return false
	}
	if _, _, _, merge := mergeRowKey(r.TriggerKey); merge {
		return false
	}
	d, ok := decision.ParseRecord(r.Decision)
	return !ok || d.Point == decision.PointWorkflowPush
}

// permitSHA is the SHA a yes to Question q permits: the object of the asking row; q.Fields["sha"]
// only when that row carries runs.LegacyDecision (it closed before migration 0033). A
// post-migration asking row without an object permits nothing (ok false), nor does a Question no
// row asked; pushAnswer then gives the issue back with reason_answer_no_object, never silence.
func (c issueCtx) permitSHA(q protocol.Header, at time.Time) (string, bool) {
	row, ok := c.askingPushRow(at)
	if !ok {
		return "", false
	}
	return rowPermit(row, q)
}

// rowPermit is the SHA asking row permits for Question q (see permitSHA).
func rowPermit(row runs.Row, q protocol.Header) (string, bool) {
	sha := q.Fields["sha"]
	if row.Decision != runs.LegacyDecision {
		d, _ := decision.ParseRecord(row.Decision)
		sha, _ = strings.CutPrefix(d.Object, "sha:")
	}
	return sha, shaField.MatchString(sha)
}

// askedOf is the record of Question q of asking row for the answer ans, without its answer: the
// row's point, object and advice (a legacy row: workflow-push on sha), a human as decider, the
// answer's author and the Question's URL as request.
func askedOf(row runs.Row, sha string, q *parsed, ans Comment) *decision.Decision {
	d, ok := decision.ParseRecord(row.Decision)
	if !ok {
		d = decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(sha)}
	}
	d.Answer, d.Decider, d.By, d.Request = "", decision.KindHuman, ans.Author, q.Comment.URL
	return &d
}

// withAnswer is d with answer filled in.
func withAnswer(d decision.Decision, answer string) *decision.Decision {
	d.Answer = answer
	return &d
}

// repairRound reports whether push row (push:<id> or pushed:<id>), closed, is a round of the
// repair count: it closed as handoff without a pushed SHA (it ended in a Herstel), or it closed as
// question and a human answered no (humanNo). until is the start of the next push row, the end of
// the window in which its answers stand.
func (c issueCtx) repairRound(row runs.Row, until time.Time) bool {
	switch row.Outcome {
	case runs.Handoff:
		return row.PushedSHA == ""
	case runs.Question:
		return c.humanNo(row, until)
	}
	return false
}

// humanNo reports whether a human answered no to the Question of push row: the no stands on the
// row itself (runs.SetDecisionClosed), or is the last answer recorded on a pushanswer row that
// started after it and before until. A yes after the no, or a pushed SHA, is no no.
func (c issueCtx) humanNo(row runs.Row, until time.Time) bool {
	if d, ok := decision.ParseRecord(row.Decision); ok && d.Answer == decision.AnswerNo {
		return true
	}
	return c.lastAnswer(row.StartedAt, until) == decision.AnswerNo
}

// lastAnswer is the answer of the newest pushanswer row of the issue that started after from and
// before until and records one; "" when none does.
func (c issueCtx) lastAnswer(from, until time.Time) string {
	last, lastAt := "", time.Time{}
	for _, r := range c.repo.History {
		if a := answerOf(r); a != "" && c.answerBetween(r, from, until) && !r.StartedAt.Before(lastAt) {
			last, lastAt = a, r.StartedAt
		}
	}
	return last
}

// answerBetween reports whether r is a pushanswer row of the issue that started after from and
// before until.
func (c issueCtx) answerBetween(r runs.Row, from, until time.Time) bool {
	return r.Issue == c.it.Issue && strings.HasPrefix(r.TriggerKey, triggerPushAnswer+":") &&
		r.StartedAt.After(from) && r.StartedAt.Before(until)
}

// answerOf is the answer recorded on r: yes for a pushed SHA, else the answer of its record.
func answerOf(r runs.Row) string {
	if r.PushedSHA != "" {
		return decision.AnswerYes
	}
	d, _ := decision.ParseRecord(r.Decision)
	return d.Answer
}

// humanReasonOf is the reason of a human no: the text after a leading no or nee, or the whole
// answer when it has none or nothing follows it.
func humanReasonOf(answer string) string {
	if a, reason, ok := decision.ParseAnswer(answer); ok && a == decision.AnswerNo && reason != "" {
		return reason
	}
	return strings.TrimSpace(answer)
}

// permitsPush reports whether body permits the push of a pusher Question by its words alone: `push`
// (permitAnswer) or the decision answer `yes`. Neither needs the classifier.
func permitsPush(body string) bool {
	answer, _, ok := decision.ParseAnswer(body)
	return permitAnswer(body) || ok && answer == decision.AnswerYes
}

// answerVerdict is the verdict of a decision answer to a pusher Question, read by its words before
// any classifier: `yes` permits, `no <reason>` is a no, and a bare `no` is readable but no verdict
// (other): a Herstel needs the reason the run is to repair. known is false for any other answer,
// which the classifier reads.
func answerVerdict(body string) (v AnswerVerdict, readable, known bool) {
	answer, reason, ok := decision.ParseAnswer(body)
	switch {
	case !ok:
		return "", false, false
	case answer == decision.AnswerYes:
		return VerdictPermit, true, true
	case reason == "":
		return VerdictOther, true, true
	}
	return VerdictNo, true, true
}
