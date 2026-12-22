package dispatch

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// decisionQuestionAction is the decisions-change Question decide plans for run id on PR #12 at
// abc123.
func decisionQuestionAction(id int64) Action {
	d := askedChange("abc123", "")
	return Action{Kind: KindDecisionQuestion, Repo: applyRepo, Issue: 7, RunID: id, Outcome: runs.Question, End: true,
		ReasonArg: decArg12, PR: 12, HeadSHA: "abc123", PRURL: "https://github.com/o/r/pull/12", Language: "nl",
		Decision: &d}
}

// Apply posts the decisions-change Question as a hands question without a session or the hands
// options: point, pr and head in the header, which decide reads back as a decisions Question. The
// row records the asked decision with its session and closes as question under the decisions
// reason, after its claude ended. Red when apply posts it as a hands Question (choice_done, a
// session footer), drops a header field, or closes the row without the reason or the record.
func TestDecisionsQuestionNotHandsQuestion(t *testing.T) {
	h := newHarness(t)
	id := h.seedWorkplace(t, "ws-7", "key-7")
	a := decisionQuestionAction(id)
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	bodies := h.poster(applyRepo).bodies
	if len(bodies) != 1 {
		t.Fatalf("posted %q, want one Question", bodies)
	}
	checkDecisionsQuestion(t, bodies[0])
	rows := h.history(t)
	if len(rows) != 1 || rows[0].Open || rows[0].Outcome != runs.Question || rows[0].Reason != decArg12 {
		t.Fatalf("rows %+v, want run %d closed as question with reason %s", rows, id, decArg12)
	}
	if got := rowRecord(t, rows[0]); got != *a.Decision {
		t.Errorf("record %+v, want %+v", got, *a.Decision)
	}
	if len(h.wp.killed) != 1 {
		t.Errorf("killed %q, want the claude of the run ended", h.wp.killed)
	}
}

// checkDecisionsQuestion fails unless body is the decisions-change Question on PR 12 at abc123: a
// need-do Question decide reads as one, without session or sha, with the answer hint and without
// the hands options.
func checkDecisionsQuestion(t *testing.T, body string) {
	t.Helper()
	hd, ok := protocol.ParseHeader(body)
	type view struct {
		ok, decisions       bool
		need, pr, head, sha string
		session             string
		hint, handsOptions  bool
	}
	got := view{ok, decisionsQuestion(hd), hd.Fields["need"], hd.Fields["pr"], hd.Fields["head"], hd.Fields["sha"],
		hd.Session, strings.Contains(body, protocol.Heading("decision_answer_hint", "nl")),
		strings.Contains(body, protocol.Heading("choice_done", "nl"))}
	want := view{ok: true, decisions: true, need: protocol.NeedDo, pr: "12", head: "abc123", hint: true}
	if got != want {
		t.Errorf("Question %+v, want %+v\n%s", got, want, body)
	}
}

// A Question the forge refuses leaves the run open, so the next tick asks again. Red when apply
// closes the row before the post succeeded.
func TestDecisionsQuestionPostFailsKeepsRunOpen(t *testing.T) {
	h := newHarness(t)
	id := h.seedWorkplace(t, "ws-7", "key-7")
	h.poster(applyRepo).postErr = errors.New("forge down")
	if _, err := Apply(context.Background(), h.env, []Action{decisionQuestionAction(id)}); err == nil {
		t.Error("Apply: nil error, want the failed post")
	}
	if rows := h.history(t); len(rows) != 1 || !rows[0].Open {
		t.Errorf("rows %+v, want run %d open", rows, id)
	}
}
