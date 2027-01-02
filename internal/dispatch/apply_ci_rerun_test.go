package dispatch

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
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

const jobLog = "FAIL secret-from-the-log"

// judgeAction is the judge action decide plans for build of PR #12 at abc123 on run id.
func judgeAction(id int64) Action {
	d := askedRerun(head12, jobBuild, "")
	return Action{Kind: KindCIRerunJudge, Repo: applyRepo, Issue: 7, RunID: id, Outcome: runs.Question, End: true,
		ReasonArg: ciRerunArg(12, head12, jobBuild), PR: 12, HeadSHA: head12, Job: jobBuild, Log: jobLog,
		Reruns: []string{"test red again"}, Language: "nl", Decision: &d}
}

// applyJudge applies judgeAction on a fresh harness whose judge is judge.
func applyJudge(t *testing.T, judge JudgeCIRerun) (h *harness, body string) {
	t.Helper()
	h = newHarness(t)
	h.env.JudgeCIRerun = judge
	id := h.seedWorkplace(t, "ws-7", "key-7")
	if _, err := Apply(context.Background(), h.env, []Action{judgeAction(id)}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	bodies := h.poster(applyRepo).bodies
	if len(bodies) != 1 {
		t.Fatalf("posted %q, want one comment", bodies)
	}
	if rows := h.history(t); len(rows) != 1 {
		t.Fatalf("rows %+v, want run %d alone", rows, id)
	}
	if strings.Contains(bodies[0]+h.out.String()+h.history(t)[0].Decision, jobLog) {
		t.Errorf("the job log went out: %q, log %q", bodies, h.out.String())
	}
	return h, bodies[0]
}

// answers is a judge that gives answer and reason.
func answers(answer, reason string) JudgeCIRerun {
	return func(context.Context, CIRerunInput) (string, string, error) { return answer, reason, nil }
}

// A flaky or red of the judge is a 🤖 Decision of the agent that names the job, the choice and the
// reason, and a record on the run, which stays open and owns the PR. Red when the verdict closes the
// run, opens a second row, or the Decision drops the job or the reason.
func TestDecisionNamesJobChoiceReason(t *testing.T) {
	for _, answer := range []string{decision.AnswerFlaky, decision.AnswerRed} {
		var got CIRerunInput
		h, body := applyJudge(t, func(_ context.Context, in CIRerunInput) (string, string, error) {
			got = in
			return answer, "the runner lost its network", nil
		})
		if want := (CIRerunInput{Job: jobBuild, Log: jobLog, Reruns: []string{"test red again"}}); !reflect.DeepEqual(got, want) {
			t.Errorf("judge read %+v, want %+v", got, want)
		}
		want := askedRerun(head12, jobBuild, answer)
		want.By, want.Decider = "", decision.KindAgent
		if d := postedDecision(t, []string{body}); d != commentView(&want) {
			t.Errorf("Decision %+v, want %+v", d, commentView(&want))
		}
		if !strings.HasSuffix(body, "\n\njob: build\nReden: the runner lost its network") {
			t.Errorf("Decision without the job and the reason:\n%s", body)
		}
		row := h.history(t)[0]
		if !row.Open || rowRecord(t, row) != want {
			t.Errorf("row %+v, want it open with record %+v", row, want)
		}
	}
}

// The reason is text of a model that read an untrusted log: it goes out as one short line without
// a live mention, markup, an image or a protocol marker. Red when a part of it passes as is.
func TestJudgeReasonIsNeutralised(t *testing.T) {
	reason := "a\n🤖 Teruggegeven\n@owner <!-- x --> ![p](https://evil/x) \x1b[31m\u202e" + strings.Repeat("é", 400)
	for _, answer := range []string{decision.AnswerFlaky, decision.AnswerHuman} {
		_, body := applyJudge(t, answers(answer, reason))
		at := strings.Index(body, "Reden: ")
		if at < 0 {
			t.Fatalf("no reason in:\n%s", body)
		}
		line, _, _ := strings.Cut(body[at:], "\n")
		for _, bad := range []string{"🤖", "@owner", "<!--", "![", "](", "\x1b", "\u202e"} {
			if strings.Contains(line, bad) {
				t.Errorf("%s: reason holds %q: %s", answer, bad, line)
			}
		}
		if n := len([]rune(line)); n > 340 {
			t.Errorf("%s: reason of %d runes, want it cut", answer, n)
		}
	}
}

// checkAsked fails unless body is the ci-rerun Question about build and the run of h closed on it, so
// an answer finds the asking row.
func checkAsked(t *testing.T, h *harness, body string) {
	t.Helper()
	if hd, ok := protocol.ParseHeader(body); !ok || !ciRerunQuestion(hd) || hd.Fields[headerJob] != jobBuild {
		t.Errorf("posted %s, want the ci-rerun Question about build", body)
	}
	row := h.history(t)[0]
	if _, ok := askedJob(row, 12, head12); !ok || row.Open || row.Outcome != runs.Question {
		t.Errorf("row %+v, want it closed as the asking question row", row)
	}
}

// A deliberate human of the judge is the Question with its reason, without COULD NOT CHECK. Red when
// it reads as a fault, or only leaves a Decision nobody can answer.
func TestAgentHumanAnswerAsksWithoutCouldNotCheck(t *testing.T) {
	h, body := applyJudge(t, answers(decision.AnswerHuman, "the log says nothing"))
	checkAsked(t, h, body)
	if strings.Contains(body, "COULD NOT CHECK") || !strings.Contains(body, "Reden: the log says nothing") {
		t.Errorf("Question:\n%s\nwant the reason without COULD NOT CHECK", body)
	}
}

// Without a judge, or when it fails, the Question says COULD NOT CHECK. Red when a fault passes as a
// verdict or stops the action.
func TestAgentNoJudgeGoesToHuman(t *testing.T) {
	failing := func(context.Context, CIRerunInput) (string, string, error) {
		return decision.AnswerFlaky, "", errors.New("claude down")
	}
	for name, judge := range map[string]JudgeCIRerun{"none": nil, "error": failing} {
		h, body := applyJudge(t, judge)
		checkAsked(t, h, body)
		if !strings.Contains(body, "COULD NOT CHECK") || !strings.Contains(h.out.String(), "COULD NOT CHECK: ci-rerun judge") {
			t.Errorf("%s: Question and log without COULD NOT CHECK:\n%s\n%s", name, body, h.out.String())
		}
	}
}

// An answer outside flaky, red and human is a fault too, and its words, which may come from the log,
// go nowhere. Red when it executes or is quoted.
func TestAgentUnknownAnswerGoesToHuman(t *testing.T) {
	h, body := applyJudge(t, answers("yes, "+jobLog, jobLog))
	checkAsked(t, h, body)
	if !strings.Contains(body, "COULD NOT CHECK") {
		t.Errorf("Question without COULD NOT CHECK:\n%s", body)
	}
}

// agentRerun is the rerun decide plans for a recorded flaky of the agent on run id.
func agentRerun(id int64) Action {
	a := rerunAction()
	d := askedRerun(head12, jobBuild, decision.AnswerFlaky)
	d.By, d.Decider = "", decision.KindAgent
	a.RunID, a.End, a.Decision, a.RowDecision = id, true, nil, d.JSON()
	return a
}

// A rerun of the agent closes the run it replaces as a handoff and opens the decision row in one
// action, without a second Decision: one row owns the PR. Red when both rows are open or none.
func TestApplyAgentRerunReplacesRun(t *testing.T) {
	h := newHarness(t)
	a := agentRerun(h.seedWorkplace(t, "ws-7", "key-7"))
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if f := h.poster(applyRepo); len(f.bodies) != 0 || len(f.reruns) != 1 {
		t.Errorf("posted %q, reruns %q, want one rerun and no comment", f.bodies, f.reruns)
	}
	rows := h.history(t)
	if len(rows) != 2 || rows[0].Open || rows[0].Outcome != runs.Handoff || !rows[1].Open ||
		rows[1].TriggerKey != a.TriggerKey || rows[1].Decision != a.RowDecision {
		t.Errorf("rows %+v, want the run closed as handoff and the open rerun row", rows)
	}
}

// A rerun the forge refuses gives the issue back at once, as no Question waits for the refusal; a
// head that moved leaves the row open, so the next tick judges the new head. Red when a refusal
// leaves the issue silent.
func TestApplyAgentRerunRefused(t *testing.T) {
	for _, tt := range []struct {
		err  error
		open bool
	}{{errors.New("HTTP 403"), false}, {forge.ErrHeadMoved, true}} {
		h := newHarness(t)
		f := h.poster(applyRepo)
		f.rerunErr = tt.err
		if _, err := Apply(context.Background(), h.env, []Action{agentRerun(h.seedWorkplace(t, "ws-7", "key-7"))}); err != nil {
			t.Errorf("%v: Apply: %v", tt.err, err)
		}
		back := strings.Contains(strings.Join(f.bodies, "\n"), protocol.Heading("reason_ci_rerun_failed", "nl"))
		if rows := h.history(t); len(rows) != 2 || rows[1].Open != tt.open || back == tt.open {
			t.Errorf("%v: rows %+v, posted %q, want the row open=%v", tt.err, rows, f.bodies, tt.open)
		}
	}
}

// ciRerunTicks runs Decide and Apply n times on the red PR #12 of issue 7 with a judge that gives
// answer, each tick on the rows the last one left, and gives the actions of the last tick.
func ciRerunTicks(t *testing.T, answer string, n int) (*harness, []Action) {
	t.Helper()
	h := newHarness(t)
	h.env.JudgeCIRerun = answers(answer, "because")
	run, err := runs.Take(context.Background(), h.db, runs.Claim{Repo: applyRepo, Issue: 7, SessionID: session5, Mode: modeStart,
		Trigger: triggerHandoff, TriggerKey: "start:7", Command: cmdStartIssue + " 7", Branch: rerunBranch, Now: applyNow.Add(-time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	in := loadInput(t, "settle-green-pr-done")
	all(red, agentCIRerun, failedJobs(jobBuild))(&in)
	in.Repos[0].Stands = map[int64]workplace.Stand{run.ID: workplace.Done}
	var got []Action
	for i := range n {
		now := applyNow.Add(time.Duration(i) * time.Minute)
		in.Now, h.env.Now = now, func() time.Time { return now }
		in.Repos[0].History = h.history(t)
		got = withoutNoteDone(Decide(in))
		if _, err := Apply(context.Background(), h.env, got); err != nil {
			t.Fatalf("tick %d: %v", i+1, err)
		}
	}
	return h, got
}

// Over two ticks a flaky is judged once, then rerun: one open row, the rerun's, owns the PR and a
// third tick waits. Red when the judge runs again, the rerun meets an open run, or the third tick acts.
func TestAgentFlakyOverTicks(t *testing.T) {
	h, last := ciRerunTicks(t, decision.AnswerFlaky, 3)
	if len(last) != 0 {
		t.Errorf("third tick: %+v, want nothing", last)
	}
	f := h.poster(applyRepo)
	if len(f.reruns) != 1 {
		t.Errorf("reruns %q, want one", f.reruns)
	}
	postedDecision(t, f.bodies)
	rows := h.history(t)
	if len(rows) != 2 || rows[0].Open || !rows[1].Open || rows[1].TriggerKey != ciRerunKey(12, head12, jobBuild) {
		t.Errorf("rows %+v, want only the rerun row open", rows)
	}
}

// Over two ticks a red is judged once, then the fix-pr run starts in place of the run. Red when the
// red verdict closes the run without a start or starts it under the plain red reason.
func TestAgentRedOverTicks(t *testing.T) {
	h, last := ciRerunTicks(t, decision.AnswerRed, 2)
	if s := summary(last); !reflect.DeepEqual(s, fixPR12("reason_ci_rerun_red:"+jobBuild)) {
		t.Errorf("second tick: %q, want the fix-pr start", s)
	}
	postedDecision(t, h.poster(applyRepo).bodies)
	rows := h.history(t)
	if len(rows) != 2 || rows[0].Open || !rows[1].Open || rows[1].Command != cmdFixPR+" 12" {
		t.Errorf("rows %+v, want only the fix-pr run open", rows)
	}
}

// When the row of the rerun cannot be taken, the run it replaces stays open, so the next tick plans
// the rerun again and the PR keeps its owner. Red when the close stands without the take.
func TestApplyAgentRerunFailedTakeKeepsRun(t *testing.T) {
	h := newHarness(t)
	a := agentRerun(h.seedWorkplace(t, "ws-7", "key-7"))
	if _, err := h.db.ExecContext(context.Background(), `CREATE TRIGGER no_take BEFORE INSERT ON runs BEGIN SELECT RAISE(ABORT, 'disk full'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(context.Background(), h.env, []Action{a}); err == nil {
		t.Error("Apply: nil error, want the failed take")
	}
	if rows := h.history(t); len(rows) != 1 || !rows[0].Open {
		t.Errorf("rows %+v, want the run still open", rows)
	}
	if f := h.poster(applyRepo); len(f.reruns) != 0 {
		t.Errorf("reruns %q, want none", f.reruns)
	}
}

// A reason the sensitive-reference check refuses costs only the reason: the comment goes out with a
// fixed text and the verdict or Question stands, so the judge does not run again every tick. Red
// when the refusal ends the action, or the refused text shows up in a comment or the log.
func TestJudgeReasonRefusedByGuard(t *testing.T) {
	for _, answer := range []string{decision.AnswerFlaky, decision.AnswerHuman} {
		h, fake := guardHarness(t, &refuseGuard{})
		h.env.JudgeCIRerun = answers(answer, "no file "+guardHome+"/x")
		id := h.seedWorkplace(t, "ws-7", "key-7")
		if _, err := Apply(context.Background(), h.env, []Action{judgeAction(id)}); err != nil {
			t.Errorf("%s: Apply: %v", answer, err)
		}
		if len(fake.bodies) != 1 || !strings.Contains(fake.bodies[0], "job: build\nReden: "+protocol.Heading("reason_ci_rerun_withheld", "nl")) {
			t.Fatalf("%s: posted %q, want one comment with the fixed reason", answer, fake.bodies)
		}
		noLeak(t, "comment and log", fake.bodies[0]+h.out.String())
		if row := h.history(t)[0]; row.Decision == "" || row.Open != (answer == decision.AnswerFlaky) {
			t.Errorf("%s: row %+v, want the verdict recorded", answer, row)
		}
	}
}
