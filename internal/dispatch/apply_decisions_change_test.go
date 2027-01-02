package dispatch

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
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
	t.Parallel()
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
	t.Parallel()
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

// claimAction is the decision claim decide plans for a human yes to the decisions-change Question.
func claimAction() Action {
	return Action{Kind: KindClaimDecision, Repo: applyRepo, Issue: 7, Trigger: triggerDecision, TriggerKey: decKey12,
		Command: cmdDecision, Branch: "issue-7-x", SessionID: session5, PR: 12, HeadSHA: "abc123", Language: "nl",
		Decision: humanChange(decision.AnswerYes)}
}

// A yes posts the 🤖 Decision before the row exists, then opens the processless decision row:
// command decision, the session of the run that asked, the branch, the yes on the row; no
// workplace, no pusher, no agent. Red when apply opens the row without the Decision post, posts it
// after the claim, starts a process, or records another command, session or decision.
func TestDecisionsYesOpensProcesslessRow(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	rowsAtPost := -1
	h.poster(applyRepo).onPost = func() { rowsAtPost = len(h.history(t)) }
	h.env.StartPusher = func(context.Context, PusherSpec) error { t.Error("pusher started"); return nil }
	a := claimAction()
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if rowsAtPost != 0 {
		t.Errorf("rows at the post = %d, want 0: the Decision before the claim", rowsAtPost)
	}
	if d := postedDecision(t, h.poster(applyRepo).bodies); d != commentView(a.Decision) {
		t.Errorf("Decision %+v, want %+v", d, commentView(a.Decision))
	}
	checkDecisionRow(t, h.history(t), a)
	if len(h.places) != 0 || len(h.wp.spawned) != 0 {
		t.Errorf("workplace calls %q, spawned %d; want none", h.places, len(h.wp.spawned))
	}
}

// checkDecisionRow fails unless rows is the one open decision row of claim a: command decision,
// the session, key and branch of a, and its Decision without the request.
func checkDecisionRow(t *testing.T, rows []runs.Row, a Action) {
	t.Helper()
	if len(rows) != 1 {
		t.Fatalf("rows %+v, want one", rows)
	}
	r := rows[0]
	type view struct {
		open                          bool
		command, session, key, branch string
	}
	if got, want := (view{r.Open, r.Command, r.SessionID, r.TriggerKey, r.Branch}),
		(view{true, cmdDecision, a.SessionID, a.TriggerKey, a.Branch}); got != want {
		t.Errorf("row %+v, want %+v", got, want)
	}
	want := *a.Decision
	want.Request = ""
	if got := rowRecord(t, r); got != want {
		t.Errorf("record %+v, want %+v", got, want)
	}
}

// A Decision the forge refuses opens no row, so the next tick plans the yes again. Red when apply
// claims before the post or ignores its failure.
func TestDecisionsYesPostFailsClaimsNothing(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.poster(applyRepo).postErr = errors.New("forge down")
	if _, err := Apply(context.Background(), h.env, []Action{claimAction()}); err == nil {
		t.Error("Apply: nil error, want the failed Decision post")
	}
	if rows := h.history(t); len(rows) != 0 {
		t.Errorf("rows %+v, want none", rows)
	}
}
