package dispatch

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// Apply posts the ci-rerun Question, not the decisions-change one: point ci-rerun, pr, head and job
// in the header, the ci-rerun question and answer hint, no session; the row closes as question
// under ciRerunArg with the asked record. Red when decisionQuestion renders by Kind alone.
func TestApplyCIRerunQuestionBody(t *testing.T) {
	t.Parallel()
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

// rerunAction is the rerun decide plans for a flaky answer about build of PR #12 at abc123.
func rerunAction() Action {
	return Action{Kind: KindRerunJob, Repo: applyRepo, Issue: 7, Trigger: triggerDecision,
		TriggerKey: ciRerunKey(12, head12, jobBuild), Command: cmdDecision, Branch: rerunBranch, SessionID: session5,
		PR: 12, HeadSHA: head12, Job: jobBuild, Language: "nl", Decision: humanRerun(head12, decision.AnswerFlaky)}
}

// A rerun posts the 🤖 Decision first, then opens the decision row under the ci-rerun key, then
// reruns the job once on the head of the decision; the row stays open and owns the PR. Red when
// apply reruns before the post or without the row, or on another head or job.
func TestApplyRerunJobPostsDecisionThenReruns(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	a := rerunAction()
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	f := h.poster(applyRepo)
	if got, want := f.log.all(), []string{"CreateComment", "RerunJob"}; !reflect.DeepEqual(got, want) {
		t.Errorf("calls %q, want %q", got, want)
	}
	if want := []string{"12 " + head12 + " " + jobBuild}; !reflect.DeepEqual(f.reruns, want) {
		t.Errorf("reruns %q, want %q", f.reruns, want)
	}
	if d := postedDecision(t, f.bodies); d != commentView(a.Decision) {
		t.Errorf("Decision %+v, want %+v", d, commentView(a.Decision))
	}
	rows := h.history(t)
	if len(rows) != 1 || !rows[0].Open || rows[0].Command != cmdDecision || rows[0].TriggerKey != a.TriggerKey {
		t.Fatalf("rows %+v, want the open decision row under %s", rows, a.TriggerKey)
	}
}

// A failed Decision post reruns nothing and takes no row, so the next tick plans the answer
// again. Red when apply reruns or claims before the post.
func TestApplyRerunJobPostFailureSkipsRerun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	f := h.poster(applyRepo)
	f.postErr = errors.New("forge down")
	if _, err := Apply(context.Background(), h.env, []Action{rerunAction()}); err == nil {
		t.Error("Apply: nil error, want the failed Decision post")
	}
	if len(f.reruns) != 0 {
		t.Errorf("reruns %q, want none", f.reruns)
	}
	if rows := h.history(t); len(rows) != 0 {
		t.Errorf("rows %+v, want none", rows)
	}
}

// A rerun the forge refuses (a moved head, a 403) is no crash: the row closes as returned under
// rerunRefused, not as start_failed (which retry would read as a second start), so the next tick
// gives the issue back. Red when apply returns the error, leaves the row open, or closes it as
// start_failed.
func TestApplyRerunJobHeadMovedClosesRow(t *testing.T) {
	t.Parallel()
	for name, rerunErr := range map[string]error{"head moved": forge.ErrHeadMoved, "forbidden": errors.New("HTTP 403")} {
		h := newHarness(t)
		h.poster(applyRepo).rerunErr = rerunErr
		if _, err := Apply(context.Background(), h.env, []Action{rerunAction()}); err != nil {
			t.Errorf("%s: Apply: %v, want no error", name, err)
		}
		rows := h.history(t)
		if len(rows) != 1 || rows[0].Open || rows[0].Outcome != runs.Returned || !strings.HasPrefix(rows[0].Reason, rerunRefused) {
			t.Errorf("%s: rows %+v, want the decision row closed as returned under %q", name, rows, rerunRefused)
		}
	}
}
