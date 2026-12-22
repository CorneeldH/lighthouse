package pusher

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// decisionOf is the decision recorded on the push row.
func (r *runFix) decisionOf() decision.Decision {
	r.t.Helper()
	d, ok := decision.ParseRecord(r.row().Decision)
	if !ok {
		r.t.Fatalf("row %d has no decision: %q", r.rowID, r.row().Decision)
	}
	return d
}

// wantAsked checks the record of a Question for head: workflow-push, by a human, no answer yet,
// with advice.
func (r *runFix) wantAsked(head, advice string) {
	r.t.Helper()
	d := r.decisionOf()
	want := decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(head),
		Decider: decision.KindHuman, Advice: advice}
	if d != want {
		r.t.Errorf("row decision %+v, want %+v", d, want)
	}
}

// decisionComments are the 🤖 Decision comments the pusher posted.
func (r *runFix) decisionComments() []string {
	r.forge.mu.Lock()
	defer r.forge.mu.Unlock()
	var out []string
	for _, body := range r.forge.posted {
		if strings.HasPrefix(body, protocol.Robot+" "+protocol.Heading("kind_decision", "nl")+"\n") {
			out = append(out, body)
		}
	}
	return out
}

func decisionQuestion() string { return protocol.Heading("decision_question_workflow_push", "nl") }

// An agent does not overrule the intent reviewer: its reject is the Question with advice no, and
// the security reviewers, which would approve, never run. Fails when decidePush runs Review after
// an intent reject, or pushes on it.
func TestDecidePushAgentIntentRejectAsks(t *testing.T) {
	r := newRunFix(t, hostconfig.ReviewEnforce, nil)
	r.req.Decider = decision.KindAgent
	r.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
	ran, _ := r.intentReviewer(rejectJSON)
	head := r.inClassChange()
	r.run()
	if got := r.remoteHead(); got != "" {
		t.Fatalf("pushed %s after an intent reject", got)
	}
	if !ran() || r.reviewerRan() {
		t.Errorf("intent ran %v, security reviewers ran %v; want true, false", ran(), r.reviewerRan())
	}
	question(t, r.forge.last(t), head, r.wt)
	r.wantAsked(head, decision.AnswerNo)
	wantClosed(t, r.row(), runs.Question)
}

// A human decider asks on an intent reject without the security review. Fails when decidePush
// takes the security review after an intent reject for a human.
func TestDecidePushHumanIntentRejectAsks(t *testing.T) {
	r := newRunFix(t, hostconfig.ReviewShadow, nil)
	r.req.Decider = decision.KindHuman
	r.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
	r.intentReviewer(rejectJSON)
	head := r.inClassChange()
	r.run()
	if r.reviewerRan() {
		t.Error("a security reviewer ran after an intent reject")
	}
	question(t, r.forge.last(t), head, r.wt)
	r.wantAsked(head, decision.AnswerNo)
}

// A reviewer that could not judge gives no advice, even next to one that approves. Fails when
// adviceOf ignores Failed and reads the failure as a no.
func TestDecidePushReviewerFailureEmptyAdvice(t *testing.T) {
	r := newRunFix(t, hostconfig.ReviewShadow, map[string]string{"broken": "#!/bin/sh\ncat >/dev/null\nexit 3\n"})
	r.req.Decider = decision.KindHuman
	r.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "approve"), rv("injection", "broken")}
	head := r.commitWorkflow("ci.yml", preMergeWF)
	r.run()
	question(t, r.forge.last(t), head, r.wt)
	r.wantAsked(head, "")
}

// Every machine yes is on the row before the push: the token is read just before it. Fails when
// machineYes notes the decision after the push, or not at all.
func TestDecidePushMachineYesStoresDecision(t *testing.T) {
	for _, kind := range []decision.DeciderKind{decision.KindRule, decision.KindAgent} {
		t.Run(string(kind), func(t *testing.T) {
			r := newRunFix(t, hostconfig.ReviewShadow, nil)
			r.req.Decider = kind
			var atToken string
			r.deps.ReadToken = func(path string) (string, error) {
				atToken = r.row().Decision
				return ReadTokenFile(path)
			}
			head := r.commitWorkflow("ci.yml", preMergeWF)
			r.run()
			if got := r.remoteHead(); got != head {
				t.Fatalf("origin/%s = %q, want %s:\n%s", branch, got, head, r.forge.last(t))
			}
			d, ok := decision.ParseRecord(atToken)
			if !ok || d.Answer != decision.AnswerYes || d.Decider != kind || d.Object != decision.ObjectSHAOf(head) ||
				d.Point != decision.PointWorkflowPush {
				t.Errorf("decision before the push %q, want yes by %s for %s", atToken, kind, head)
			}
		})
	}
}

// A red step of a permitted push is a Question too: its row records the object an answer
// decides, without --decider, and the Question stays as before. Fails when ask notes no decision
// on a red Question, or puts the decision question in it.
func TestRedQuestionRowCarriesObject(t *testing.T) {
	r := newRunFix(t, hostconfig.ReviewShadow, map[string]string{"actionlint": "#!/bin/sh\nprintf '[]\\n'\n"})
	head := r.commitWorkflow("ci.yml", preMergeWF+"# ACTIONLINT\n")
	r.run()
	question(t, r.forge.last(t), head, r.wt)
	r.wantAsked(head, decision.AnswerYes)
	stubScript(t, r.bin, "actionlint", "the fake actionlint goes red on the permitted SHA", fakeActionlint)
	r.answerPush()
	r.req.Permit = head
	r.run()
	body := r.forge.last(t)
	question(t, body, head, r.wt)
	if !strings.Contains(body, StepLint) || !strings.Contains(body, retryLine()) || strings.Contains(body, decisionQuestion()) {
		t.Errorf("not the red lint Vraag of before:\n%s", body)
	}
	r.wantAsked(head, "")
	wantClosed(t, r.row(), runs.Question)
}

// A rule yes runs no reviewer, not even the intent reviewer, and the push note says the decision.
// Fails when decidePush runs a reviewer for rule, or pushed leaves the decision out.
func TestDecidePushRuleSkipsEveryReviewer(t *testing.T) {
	r := newRunFix(t, hostconfig.ReviewEnforce, nil)
	r.req.Decider = decision.KindRule
	r.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
	ran, _ := r.intentReviewer(approveJSON)
	head := r.inClassChange()
	r.run()
	if got := r.remoteHead(); got != head {
		t.Fatalf("origin/%s = %q, want %s:\n%s", branch, got, head, r.forge.last(t))
	}
	if ran() || r.reviewerRan() {
		t.Errorf("intent ran %v, security reviewers ran %v; want neither", ran(), r.reviewerRan())
	}
	body := r.forge.last(t)
	for _, want := range []string{"point: workflow-push", "object: sha:" + head, "answer: yes", "decider: rule"} {
		if !strings.Contains(body, want) {
			t.Errorf("push comment lacks %q:\n%s", want, body)
		}
	}
	if len(r.decisionComments()) != 0 {
		t.Errorf("a rule yes posted a Decision: %v", r.decisionComments())
	}
	wantClosed(t, r.row(), runs.Handoff)
}

// An agent yes posts its 🤖 Decision before the push, by the topics that approved, and then pushes
// and hands on. Fails when machineYes posts no Decision, posts it after the push, or names the
// wrong reviewers.
func TestDecidePushAgentYes(t *testing.T) {
	r := newRunFix(t, hostconfig.ReviewShadow, nil)
	r.req.Decider = decision.KindAgent
	originAtPost := "unset"
	r.forge.refuse = func(body string) bool {
		if strings.HasPrefix(body, protocol.Robot+" "+protocol.Heading("kind_decision", "nl")) {
			originAtPost = r.remoteHead()
		}
		return false
	}
	head := r.commitWorkflow("ci.yml", preMergeWF)
	r.run()
	if got := r.remoteHead(); got != head {
		t.Fatalf("origin/%s = %q, want %s:\n%s", branch, got, head, r.forge.last(t))
	}
	if originAtPost != "" {
		t.Errorf("origin at the Decision post = %q, want the branch not yet pushed", originAtPost)
	}
	bs := r.decisionComments()
	if len(bs) != 1 {
		t.Fatalf("%d Decisions, want 1", len(bs))
	}
	h, _ := protocol.ParseHeader(bs[0])
	d, ok := decision.ParseComment(h)
	want := decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(head), Answer: decision.AnswerYes,
		Decider: decision.KindAgent, By: "supply-chain,injection"}
	if !ok || d != want {
		t.Errorf("Decision %+v, want %+v:\n%s", d, want, bs[0])
	}
	wantClosed(t, r.row(), runs.Handoff)
}

// An agent that does not get a unanimous approve asks, with advice no and no answer. Fails when
// decidePush pushes on a reject for agent, or records a wrong advice.
func TestDecidePushAgentNoAsks(t *testing.T) {
	r := newRunFix(t, hostconfig.ReviewShadow, nil)
	r.req.Decider = decision.KindAgent
	r.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "approve"), rv("injection", "reject")}
	head := r.commitWorkflow("ci.yml", preMergeWF)
	r.run()
	if got := r.remoteHead(); got != "" {
		t.Fatalf("pushed %s on a reject", got)
	}
	body := r.forge.last(t)
	question(t, body, head, r.wt)
	if !strings.Contains(body, decisionQuestion()) {
		t.Errorf("the Vraag lacks the question of the point:\n%s", body)
	}
	r.wantAsked(head, decision.AnswerNo)
	if len(r.decisionComments()) != 0 {
		t.Errorf("a reject posted a Decision")
	}
}

// A human decider asks even on a unanimous approve in enforce, with advice yes, and the Question
// opens with the fixed question of workflow-push. Fails when decidePush lets a human decider push
// on the review, or renderQuestion leaves the question of the point out.
func TestDecidePushHumanAsksWithAdvice(t *testing.T) {
	r := newRunFix(t, hostconfig.ReviewEnforce, nil)
	r.req.Decider = decision.KindHuman
	head := r.commitWorkflow("ci.yml", preMergeWF)
	r.run()
	if got := r.remoteHead(); got != "" {
		t.Fatalf("a human decider pushed %s", got)
	}
	body := r.forge.last(t)
	question(t, body, head, r.wt)
	r.wantAsked(head, decision.AnswerYes)
	_, rest, _ := strings.Cut(body, "\n\n")
	if first, _, _ := strings.Cut(rest, "\n"); first != decision.QuestionLine(decision.PointWorkflowPush, "nl") {
		t.Errorf("first line after the header %q, want the question of the point:\n%s", first, body)
	}
	if !strings.HasPrefix(protocol.QuestionText(body), decisionQuestion()) || !strings.Contains(body, permitLine()) {
		t.Errorf("QuestionText %q does not open with the question, or the permit hint is gone", protocol.QuestionText(body))
	}
	wantClosed(t, r.row(), runs.Question)
}

// The intent reviewer's approve is a yes for a human decider too: pushed, no Question, recorded
// as a yes by the agent intent. Fails when decidePush asks a human after an intent approve.
func TestDecidePushHumanIntentApproves(t *testing.T) {
	r := newRunFix(t, hostconfig.ReviewShadow, nil)
	r.req.Decider = decision.KindHuman
	r.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
	r.intentReviewer(approveJSON)
	head := r.inClassChange()
	r.run()
	if got := r.remoteHead(); got != head {
		t.Fatalf("origin/%s = %q, want %s:\n%s", branch, got, head, r.forge.last(t))
	}
	if r.reviewerRan() || strings.Contains(r.forge.last(t), "🤖 Vraag") {
		t.Errorf("a security reviewer ran or a Vraag was posted after an intent approve")
	}
	if d := r.decisionOf(); d.Answer != decision.AnswerYes || d.Decider != decision.KindAgent || d.By != TopicIntent {
		t.Errorf("row decision %+v, want yes by agent intent", d)
	}
	if len(r.decisionComments()) != 1 {
		t.Errorf("%d Decisions after an intent yes under --decider, want 1", len(r.decisionComments()))
	}
}

// Without --decider the comments are those of before the decision points: the shadow Vraag opens
// with the permit hint, and an enforce approve posts no Decision and a push comment without
// decision fields. Fails when the question line, a Decision or the decision block leaks into a
// run without --decider.
func TestDecidePushNoDeciderKeepsToday(t *testing.T) {
	t.Run("shadow", func(t *testing.T) {
		r := newRunFix(t, hostconfig.ReviewShadow, nil)
		head := r.commitWorkflow("ci.yml", preMergeWF)
		r.run()
		body := r.forge.last(t)
		question(t, body, head, r.wt)
		if !strings.Contains(body, "\n\n**"+protocol.Heading("question_label", "nl")+":** "+permitLine()+"\n\n") ||
			strings.Contains(body, decisionQuestion()) {
			t.Errorf("not the Vraag of before:\n%s", body)
		}
		r.wantAsked(head, decision.AnswerYes)
	})
	t.Run("enforce", func(t *testing.T) {
		r := newRunFix(t, hostconfig.ReviewEnforce, nil)
		head := r.commitWorkflow("ci.yml", preMergeWF)
		r.run()
		if got := r.remoteHead(); got != head {
			t.Fatalf("origin/%s = %q, want %s", branch, got, head)
		}
		if len(r.decisionComments()) != 0 || strings.Contains(r.forge.last(t), "decider:") {
			t.Errorf("a decision reached a comment without --decider:\n%s", r.forge.last(t))
		}
		if d := r.decisionOf(); d.Answer != decision.AnswerYes || d.Decider != decision.KindAgent {
			t.Errorf("row decision %+v, want the yes of the agent", d)
		}
	})
}

// A 🤖 Decision the forge never takes stops the push: the row closes as returned with the fixed
// reason, after every retry. Fails when postDecision pushes anyway, gives up without a retry, or
// leaves the row open.
func TestDecisionPostFailsReleasesReturned(t *testing.T) {
	old := decisionPostWaits
	decisionPostWaits = []time.Duration{0, time.Millisecond, time.Millisecond}
	t.Cleanup(func() { decisionPostWaits = old })
	r := newRunFix(t, hostconfig.ReviewShadow, nil)
	r.req.Decider = decision.KindAgent
	attempts := 0
	r.forge.refuse = func(body string) bool {
		if strings.HasPrefix(body, protocol.Robot+" "+protocol.Heading("kind_decision", "nl")) {
			attempts++
		}
		return true
	}
	r.commitWorkflow("ci.yml", preMergeWF)
	if err := Run(context.Background(), r.deps, r.req); err == nil {
		t.Error("Run reported no error for a Decision it could not post")
	}
	if got := r.remoteHead(); got != "" {
		t.Fatalf("pushed %s without a posted Decision", got)
	}
	if attempts != len(decisionPostWaits) {
		t.Errorf("%d attempts, want %d", attempts, len(decisionPostWaits))
	}
	row := r.row()
	wantClosed(t, row, runs.Returned)
	if row.Reason != "decision post failed" {
		t.Errorf("reason %q, want %q", row.Reason, "decision post failed")
	}
}

// A failed Decision leaves a pusher 🤖 Returned for the step decision, so tick gives the issue back
// at once (finishReturn), with the note as the red text; the release reason stays literal. Fails
// when decisionPostFailed posts no Returned, or another kind, or changes the release reason.
func TestDecisionPostFailedPostsReturned(t *testing.T) {
	old := decisionPostWaits
	decisionPostWaits = []time.Duration{0}
	t.Cleanup(func() { decisionPostWaits = old })
	r := newRunFix(t, hostconfig.ReviewShadow, nil)
	r.req.Decider = decision.KindAgent
	r.forge.refuse = func(body string) bool {
		return strings.HasPrefix(body, protocol.Robot+" "+protocol.Heading("kind_decision", "nl"))
	}
	r.commitWorkflow("ci.yml", preMergeWF)
	_ = Run(context.Background(), r.deps, r.req)
	body := r.forge.last(t)
	returned(t, body, StepDecision, r.wt)
	if !strings.Contains(body, protocol.Heading("note_decision_post_failed", "nl")) {
		t.Errorf("the Returned lacks the note of the failed Decision:\n%s", body)
	}
	row := r.row()
	wantClosed(t, row, runs.Returned)
	if row.Reason != "decision post failed" {
		t.Errorf("reason %q, want %q", row.Reason, "decision post failed")
	}
}

// A Question without a full SHA names no object: noteQuestion records nothing rather than
// "sha:". Fails when noteQuestion drops its SHA guard.
func TestNoteQuestionWithoutSHARecordsNothing(t *testing.T) {
	r := newRunFix(t, hostconfig.ReviewShadow, nil)
	p := &push{deps: r.deps, req: r.req}
	for _, sha := range []string{"", noSHA} {
		if err := p.noteQuestion(context.Background(), questionInput{sha: sha}); err != nil {
			t.Fatal(err)
		}
		if got := r.row().Decision; got != "" {
			t.Errorf("sha %q: row decision %q, want none", sha, got)
		}
	}
}

// Without --decider a shadow Question is the Question of before, byte for byte up to its red
// step, and its row still records the object an answer decides. Fails when the Question without
// a decider gains the question of the point or the answer hint, or ask stops noting the object.
func TestQuestionRowCarriesObjectWithoutDecider(t *testing.T) {
	r := newRunFix(t, hostconfig.ReviewShadow, nil)
	head := r.commitWorkflow("ci.yml", preMergeWF)
	r.run()
	h := func(key string) string { return protocol.Heading(key, "nl") }
	want := "🤖 Vraag · push-workflows\nneed: do\nsha: " + head + "\nworktree: " + r.wt + "\nbranch: " + branch +
		"\nafter: /lighthouse-write-pr 1\nstep: review\n\n**Vraag:** " + permitLine() + "\n\n" + h("question_close") +
		"\n\n**Rode stap:** review\n```text\n" + h("question_push_shadow") + "\n```\n"
	if body := r.forge.last(t); !strings.HasPrefix(body, want) {
		t.Errorf("Question changed without --decider:\n%s\nwant it to start with:\n%s", body, want)
	}
	r.wantAsked(head, decision.AnswerYes)
}

// Under --decider the Question names the answers of the point, yes or no with a reason, below the
// permit hint and above the close line: a no becomes a Herstel. Fails when questionLines leaves
// decision_answer_hint out of a decision-point Question, or puts it after the close line.
func TestDecidePushQuestionShowsAnswerHint(t *testing.T) {
	r := newRunFix(t, hostconfig.ReviewShadow, nil)
	r.req.Decider = decision.KindHuman
	r.commitWorkflow("ci.yml", preMergeWF)
	r.run()
	body := r.forge.last(t)
	hint := strings.Index(body, protocol.Heading("decision_answer_hint", "nl"))
	permit, closeLine := strings.Index(body, permitLine()), strings.Index(body, protocol.Heading("question_close", "nl"))
	if hint < 0 || hint < permit || hint > closeLine {
		t.Errorf("answer hint at %d, permit hint at %d, close line at %d; want the hint between them:\n%s", hint, permit, closeLine, body)
	}
}
