package dispatch

import (
	"context"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// Apply posts the ci-rerun Question, not the decisions-change one: point ci-rerun, pr, head and job
// in the header, the ci-rerun question and answer hint, no session; the row closes as question
// under ciRerunArg with the asked record. Red when decisionQuestion renders by Kind alone.
func TestApplyCIRerunQuestionBody(t *testing.T) {
	h := newHarness(t)
	id := h.seedWorkplace(t, "ws-7", "key-7")
	d := decision.Decision{Point: decision.PointCIRerun, Object: decision.ObjectJobOf(12, head12, jobBuild),
		Decider: decision.KindHuman, Session: session5}
	arg := ciRerunArg(12, head12, jobBuild)
	a := Action{Kind: KindDecisionQuestion, Repo: applyRepo, Issue: 7, RunID: id, Outcome: runs.Question, End: true,
		ReasonArg: arg, PR: 12, HeadSHA: head12, Job: jobBuild, PRURL: "https://github.com/o/r/pull/12",
		Language: "nl", Decision: &d}
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	bodies := h.poster(applyRepo).bodies
	if len(bodies) != 1 {
		t.Fatalf("posted %q, want one Question", bodies)
	}
	body := bodies[0]
	hd, ok := protocol.ParseHeader(body)
	type view struct {
		ok, decisions               bool
		need, point, pr, head, job  string
		session                     string
		hint, question, changeAsked bool
	}
	got := view{ok, decisionsQuestion(hd), hd.Fields["need"], hd.Fields["point"], hd.Fields["pr"], hd.Fields["head"],
		hd.Fields[headerJob], hd.Session,
		strings.Contains(body, protocol.Heading("decision_answer_hint_ci_rerun", "nl")),
		strings.Contains(body, decision.QuestionLine(decision.PointCIRerun, "nl")),
		strings.Contains(body, decision.QuestionLine(decision.PointDecisionsChange, "nl"))}
	want := view{ok: true, need: protocol.NeedDo, point: decision.PointCIRerun, pr: "12", head: head12, job: jobBuild,
		hint: true, question: true}
	if got != want {
		t.Errorf("Question %+v, want %+v\n%s", got, want, body)
	}
	rows := h.history(t)
	if len(rows) != 1 || rows[0].Open || rows[0].Outcome != runs.Question || rows[0].Reason != arg {
		t.Fatalf("rows %+v, want run %d closed as question with reason %s", rows, id, arg)
	}
	if rec := rowRecord(t, rows[0]); rec != d {
		t.Errorf("record %+v, want %+v", rec, d)
	}
}
