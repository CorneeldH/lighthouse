package dispatch

import (
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// KindQuestionDecide asks the judge whether the recommended options answer the 🤖 Vraag
// QuestionID (Fields parsed) of session SessionID. Apply records the verdict under TriggerKey:
// recommended resumes the session with those options, human leaves the Vraag to the human.
const KindQuestionDecide Kind = "question_decide"

// questionCeiling is the most machine answers (recommended, by agent) one issue gets; the next
// Vraag goes to the human.
const questionCeiling = 10

// questionDecide plans the judge on the last turn when that is an unanswered Vraag of a run
// session, the question point is the agent's, the Vraag meets the floor (recommendedAnswer), its
// session has a run of this issue, its decision key is unspent and the issue is under the
// ceiling. It calls no forge: the applier calls the judge. The action carries the Vraag body as
// Prompt and is placed like a resume of the session (planned), so the brake counts it for the slot
// its resume takes.
func (c issueCtx) questionDecide() (planned, bool) {
	q, ok := c.judgeableQuestion()
	if !ok {
		return planned{}, false
	}
	f, ok := protocol.ParseQuestion(q.Comment.Body)
	if _, floor := recommendedAnswer(f); !ok || !floor {
		return planned{}, false
	}
	run, ok := lastRunOf(c.repo.History, c.it.Issue, q.Header.Session)
	key := decision.Key(decision.PointQuestion, decision.ObjectQuestionOf(q.Comment.ID))
	if !ok || c.spent(key) || machineAnswers(c.repo.History, c.it.Issue) >= questionCeiling {
		return planned{}, false
	}
	a := c.base
	a.Kind, a.TriggerKey, a.Decider = KindQuestionDecide, key, string(decision.KindAgent)
	a.QuestionID, a.Fields, a.QuestionURL, a.Prompt = q.Comment.ID, f, q.Comment.URL, q.Comment.Body
	a.SessionID, a.Command, a.Branch = q.Header.Session, run.Command, run.Branch
	return c.planned(a, q.Time), true
}

// judgeableQuestion is the last turn when the judge may take it: a session Vraag (sessionQuestion)
// without a human answer, with the agent deciding the question point and [decisions] readable.
func (c issueCtx) judgeableQuestion() (*parsed, bool) {
	q := lastTurn(c.hs)
	if q == nil || !sessionQuestion(q.Header) {
		return nil, false
	}
	if c.deciderOf(decision.PointQuestion) != string(decision.KindAgent) || c.decisionsDown() {
		return nil, false
	}
	if _, answered := c.answerTo(q.Comment.ID); answered {
		return nil, false
	}
	return q, true
}

// sessionQuestion reports whether h is a 🤖 Vraag a run session asked: with a session, without a
// controller reason, and none of the pusher's, the merge pusher's or the decisions-change one.
func sessionQuestion(h protocol.Header) bool {
	return h.Kind == protocol.KindQuestion && h.Session != "" && h.Fields["reason"] == "" &&
		!pusherQuestion(h) && !mergeQuestion(h) && !decisionsQuestion(h)
}

// machineAnswers counts the rows of issue whose decision is a recommended answer by agent on the
// question point. history is repo-wide; comments never count.
func machineAnswers(history []runs.Row, issue int) int {
	n := 0
	for _, row := range history {
		if row.Issue == issue && machineAnswer(row.Decision) {
			n++
		}
	}
	return n
}

func machineAnswer(record string) bool {
	d, ok := decision.ParseRecord(record)
	return ok && d.Point == decision.PointQuestion && d.Answer == decision.AnswerRecommended &&
		d.Decider == decision.KindAgent
}

// recommendedAnswer is the answer the recommended options give, one line per sub-question:
// "<n>. <question> → <option>". ok is false when f misses the floor: no sub-question, a
// sub-question without exactly one recommended option, commands to run, or need do.
func recommendedAnswer(f protocol.QuestionFields) (text string, ok bool) {
	if len(f.Questions) == 0 || len(f.Commands) > 0 || protocol.NeedOf(f) == protocol.NeedDo {
		return "", false
	}
	lines := make([]string, 0, len(f.Questions))
	for i, q := range f.Questions {
		opt, one := soleRecommended(q.Options)
		if !one {
			return "", false
		}
		lines = append(lines, strconv.Itoa(i+1)+". "+q.Question+" → "+opt)
	}
	return strings.Join(lines, "\n"), true
}

// soleRecommended is the text of the one recommended option; ok is false for zero or several.
func soleRecommended(opts []protocol.Option) (string, bool) {
	text, n := "", 0
	for _, o := range opts {
		if o.Recommended {
			text, n = o.Text, n+1
		}
	}
	return text, n == 1
}
