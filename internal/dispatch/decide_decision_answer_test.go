package dispatch

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

const (
	mergeQuestionURL = "https://github.com/o/r/issues/7#issuecomment-80"
	mergeNoReason    = "de workflow mag geen secrets lezen"
	mergeNoAnswer    = "nee, " + mergeNoReason
	mergeYesAnswer   = "ja"
	mergeFixKey      = "fixpr:12:abc123"
)

// mergeQuestionBody is the merge pusher's 🤖 Vraag on workflow-merge for PR #12 on abc123, with
// footer after it (a session footer, or "").
func mergeQuestionBody(point, footer string) string {
	return "🤖 Vraag · push-workflows\nneed: do\npoint: " + point + "\npr: 12\nhead: abc123\n" +
		"branch: issue-7-bouw-de-keten\n\nMag deze PR met workflow-wijzigingen naar main?" + footer
}

// mergeQuestionInput is run 5 handed to the merge pusher, the merge pusher's row 6 of PR #12 on
// abc123 closed on its merge Question (the record of a human, the reviewers' advice no), the
// Question in comment 80 and the answers after it, by owner.
func mergeQuestionInput(t *testing.T, answers ...string) Input {
	t.Helper()
	in := loadInput(t, "settle-green-pr-done")
	pushedPR(&in)
	closed := *row5(&in)
	closed.Open, closed.Outcome, closed.Reason = false, runs.Handoff, mergeKey12
	asked := failedPush(6, mergeKey12, onDay(11, 5))
	asked.Outcome, asked.Reason, asked.EndedAt = runs.Question, "merge: "+decision.PointWorkflowMerge, onDay(11, 10)
	asked.Decision = decision.Decision{Point: decision.PointWorkflowMerge, Object: decision.ObjectPR(12, "abc123"),
		Decider: decision.KindHuman, Advice: decision.AnswerNo}.JSON()
	in.Repos[0].History = []runs.Row{closed, asked}
	item7(&in).Comments = append(item7(&in).Comments, Comment{ID: 80, Author: "lh-bot",
		CreatedAt: "2026-10-31T11:10:00Z", URL: mergeQuestionURL, Body: mergeQuestionBody(decision.PointWorkflowMerge, "")})
	for i, body := range answers {
		item7(&in).Comments = append(item7(&in).Comments, Comment{ID: int64(81 + i), Author: "owner",
			CreatedAt: onDay(11, 30+i).Format(time.RFC3339), Body: body})
	}
	return in
}

// humanMerge is the Decision a human answer to the merge Question of PR #12 on abc123 carries.
func humanMerge(answer string) *decision.Decision {
	return &decision.Decision{Point: decision.PointWorkflowMerge, Object: decision.ObjectPR(12, "abc123"),
		Answer: answer, Decider: decision.KindHuman, By: "owner", Request: mergeQuestionURL, Advice: decision.AnswerNo}
}

// only is the one action of got, or fails.
func only(t *testing.T, got []Action) Action {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("got %+v, want one action", got)
	}
	return got[0]
}

// A human yes on the merge Question starts the merge pusher approved under the decision key,
// with the human yes as its Decision (the asking row's advice kept for the row). Red when answer()
// misroutes the merge Question (reason_answer_no_session), when the yes starts the pusher under
// merge:<pr>:<head> or unapproved, or when the Decision or its human decider is missing.
func TestMergeQuestionYesStartsApprovedMergeRow(t *testing.T) {
	t.Parallel()
	a := only(t, Decide(mergeQuestionInput(t, "ja")))
	want := Action{Kind: KindPush, Attempt: 1, Trigger: triggerDecision, TriggerKey: decisionKey12, PR: 12,
		HeadSHA: "abc123", Branch: "issue-7-bouw-de-keten", Command: cmdPush, Approved: true,
		Decider: string(decision.KindHuman)}
	view := Action{Kind: a.Kind, Attempt: a.Attempt, Trigger: a.Trigger, TriggerKey: a.TriggerKey, PR: a.PR,
		HeadSHA: a.HeadSHA, Branch: a.Branch, Command: a.Command, Approved: a.Approved, Decider: a.Decider}
	if !reflect.DeepEqual(view, want) {
		t.Errorf("push = %+v, want the approved merge pusher of PR 12 on abc123", view)
	}
	if a.Decision == nil || *a.Decision != *humanMerge(decision.AnswerYes) {
		t.Errorf("Decision = %+v, want %+v", a.Decision, humanMerge(decision.AnswerYes))
	}
}

// A yes on pr:12@abc123 while the PR stands on another head merges nothing: no merge pusher under
// a decision key (approved), no KindMerge. The processless decision row it opens instead
// (TestMergeQuestionYesOnMovedHeadOpensDecisionRow) is no push. Red when answerDecision starts the
// merge pusher on the PR's number alone, ignoring the head the Question asked about.
func TestMergeQuestionYesOnMovedHeadDoesNotMerge(t *testing.T) {
	t.Parallel()
	in := mergeQuestionInput(t, "ja")
	pr12(&in).HeadSHA = "def456"
	for _, a := range Decide(in) {
		_, _, approved, _ := mergeRowKey(a.TriggerKey)
		if a.Kind == KindPush && (approved || a.Approved) || a.Kind == KindMerge {
			t.Errorf("got %+v, want no merge of the moved head", a)
		}
	}
}

// A human no starts a fix-pr run on the PR under the fix-pr key of the asked head, with the human
// reason as its cause and the no as its Decision. Red when the no gives the issue back, resumes,
// or starts without the reason or the Decision.
func TestMergeQuestionNoStartsFixPR(t *testing.T) {
	t.Parallel()
	a := only(t, Decide(mergeQuestionInput(t, mergeNoAnswer)))
	want := Action{Kind: KindStart, Trigger: triggerFixPR, TriggerKey: "fixpr:12:abc123", Command: "/lighthouse-fix-pr 12",
		Branch: "issue-7-bouw-de-keten", Reason: "reason_decision_no", ReasonArg: mergeNoReason,
		Cause: "reason_decision_no: " + mergeNoReason}
	view := Action{Kind: a.Kind, Trigger: a.Trigger, TriggerKey: a.TriggerKey, Command: a.Command, Branch: a.Branch,
		Reason: a.Reason, ReasonArg: a.ReasonArg, Cause: a.Cause}
	if !reflect.DeepEqual(view, want) {
		t.Errorf("start = %+v, want the fix-pr start of PR 12 for the human no", view)
	}
	if a.Decision == nil || *a.Decision != *humanMerge(decision.AnswerNo) {
		t.Errorf("Decision = %+v, want %+v", a.Decision, humanMerge(decision.AnswerNo))
	}
}

// A no whose fix-pr key a run already spent gives the issue back with reason_decision_no and the
// human reason, as fixPR does for a spent key, still carrying the no. Red when the spent key starts
// nothing (silence) or a second fix-pr run.
func TestMergeQuestionNoSpentFixKeyReturns(t *testing.T) {
	t.Parallel()
	in := mergeQuestionInput(t, mergeNoAnswer)
	addRows(&in, fixRows("fixpr:12:abc123")...)
	got := Decide(in)
	if s := summary(got); !reflect.DeepEqual(s, []string{"return:reason_decision_no:" + mergeNoReason}) {
		t.Fatalf("summary = %q, want the issue back with the human reason", s)
	}
	if d := got[0].Decision; d == nil || *d != *humanMerge(decision.AnswerNo) {
		t.Errorf("Decision = %+v, want the human no", d)
	}
}

// At maxFixPRRuns fix-pr runs on the PR a no gives the issue back with the ceiling reason, also
// when the asked head has no fix-pr run yet. Red when decisionNoFix skips the ceiling.
func TestMergeQuestionNoCeiling(t *testing.T) {
	t.Parallel()
	in := mergeQuestionInput(t, mergeNoAnswer)
	addRows(&in, fixRows("fixpr:12:a1", "fixpr:12:a2", "fixpr:12:a3")...)
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{"return:reason_decision_no_ceiling:" + mergeNoReason}) {
		t.Errorf("summary = %q, want the issue back at the ceiling", s)
	}
}

// The action of a yes or a no carries no CommentID: apply puts no 🚀 on the answer, so the first
// answer stays the first answersTo reads. Red when answerDecision sets CommentID to the answer.
func TestDecisionAnswerCarriesNoCommentID(t *testing.T) {
	t.Parallel()
	for _, answer := range []string{"ja", mergeNoAnswer} {
		if a := only(t, Decide(mergeQuestionInput(t, answer))); a.CommentID != 0 {
			t.Errorf("%q: CommentID = %d, want 0", answer, a.CommentID)
		}
	}
}

// A second answer never acts again: the first readable answer decides, and once a row holds its
// decision key nothing new follows. Red when answerDecision reads the last answer (the no would
// start a fix-pr run) or ignores the spent decision key (a second merge row).
func TestMergeQuestionSecondAnswerActsOnce(t *testing.T) {
	t.Parallel()
	for _, answers := range [][]string{{"ja", mergeNoAnswer}, {"ja", "ja"}} {
		in := mergeQuestionInput(t, answers...)
		in.Repos[0].History = append(in.Repos[0].History, failedPush(7, decisionKey12, onDay(11, 31)))
		in.Repos[0].History[2].Outcome = runs.Handoff
		if got := Decide(in); len(got) != 0 {
			t.Errorf("%q: got %+v, want nothing new", answers, got)
		}
	}
	// Control: without the row the yes acts, and the later no does not.
	if a := only(t, Decide(mergeQuestionInput(t, "ja", mergeNoAnswer))); a.TriggerKey != decisionKey12 {
		t.Errorf("first answer: got %+v, want the merge pusher of the yes", a)
	}
}

// A merge Question that carries a session by mistake still goes to answerDecision: never a
// resume of that session. Red when answer() tests the session branch before the merge Question.
func TestMergeQuestionNeverResumes(t *testing.T) {
	t.Parallel()
	in := mergeQuestionInput(t, "ja")
	q := &item7(&in).Comments[1]
	q.Body = mergeQuestionBody(decision.PointWorkflowMerge, "\n\n<sub>session "+pushSession+"</sub>")
	if a := only(t, Decide(in)); a.Kind != KindPush || a.TriggerKey != decisionKey12 {
		t.Errorf("got %+v, want the merge pusher of the yes, no resume", a)
	}
}

// An answer that is neither yes nor no to a merge or decisions-change Question does nothing: no
// return, no resume, the Question stays open. Red when answer() lets such a Question reach the
// session branch (a resume or reason_answer_no_session) or answerDecision acts on it.
func TestDecisionsQuestionUnreadableAnswerDoesNothing(t *testing.T) {
	t.Parallel()
	for _, point := range []string{decision.PointWorkflowMerge, decision.PointDecisionsChange} {
		for _, answer := range []string{"misschien", "ok"} {
			for _, footer := range []string{"", "\n\n<sub>session " + pushSession + "</sub>"} {
				in := mergeQuestionInput(t, answer)
				item7(&in).Comments[1].Body = mergeQuestionBody(point, footer)
				if got := Decide(in); len(got) != 0 {
					t.Errorf("%s %q footer %q: got %+v, want nothing", point, answer, footer, got)
				}
			}
		}
	}
}

// An answer to a merge Question no merge pusher row asked (no row records workflow-merge on its
// pr@head) acts on nothing and gives the issue back once. Red when answerDecision trusts the
// Question's fields without the asking row.
func TestMergeQuestionWithoutAskingRowReturns(t *testing.T) {
	t.Parallel()
	for _, mutate := range []func(*runs.Row){
		func(r *runs.Row) { r.Decision = "" },
		func(r *runs.Row) {
			r.Decision = decision.Decision{Point: decision.PointWorkflowMerge, Object: decision.ObjectPR(12, "def456"),
				Decider: decision.KindHuman}.JSON()
		},
		func(r *runs.Row) { r.TriggerKey = "push:63" },
	} {
		in := mergeQuestionInput(t, "ja")
		mutate(&in.Repos[0].History[1])
		if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{"return:reason_answer_no_object:"}) {
			t.Errorf("summary = %q, want the issue back with reason_answer_no_object", s)
		}
	}
}

// With the pusher off a yes cannot merge through the merge pusher: the issue goes back with
// reason_pusher_off, as pushAgain does for a decision key. Red when the yes starts the pusher
// regardless.
func TestMergeQuestionYesPusherOffReturns(t *testing.T) {
	t.Parallel()
	in := mergeQuestionInput(t, "ja")
	in.Repos[0].WorkflowPush = false
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{"return:reason_pusher_off:"}) {
		t.Errorf("summary = %q, want the issue back with reason_pusher_off", s)
	}
}

// A no to a PR that is no longer open starts no fix-pr run: the issue goes back with the human
// reason. Red when decisionNoFix starts fix-pr on a merged or closed PR.
func TestMergeQuestionNoOnClosedPRReturns(t *testing.T) {
	t.Parallel()
	in := mergeQuestionInput(t, mergeNoAnswer)
	pr12(&in).State = "CLOSED"
	got := Decide(in)
	if !slices.Contains(summary(got), "return:reason_decision_no:"+mergeNoReason) ||
		slices.ContainsFunc(got, func(a Action) bool { return a.Kind == KindStart }) {
		t.Errorf("summary = %q, want the issue back with the human reason and no start", summary(got))
	}
}

// A no on pr:12@abc123 while the PR moved on starts fix-pr under the key of the head the no
// answered, so a later move of the head starts no second run for the same no. Red when
// decisionNoFix keys the start on the PR's current head.
func TestMergeQuestionNoOnMovedHeadKeysAskedHead(t *testing.T) {
	t.Parallel()
	in := mergeQuestionInput(t, mergeNoAnswer)
	pr12(&in).HeadSHA = "def456"
	if a := only(t, Decide(in)); a.Kind != KindStart || a.TriggerKey != "fixpr:12:abc123" {
		t.Errorf("got %+v, want the fix-pr start under fixpr:12:abc123", a)
	}
}

// The Returned of a human no goes back to the human, never to an investigation run: a human
// decided it. Red when reason_decision_no or reason_decision_no_ceiling leaves notInvestigated.
func TestDecisionNoReturnAwaitsNoInvestigation(t *testing.T) {
	t.Parallel()
	for _, keys := range [][]string{{"fixpr:12:abc123"}, {"fixpr:12:a1", "fixpr:12:a2", "fixpr:12:a3"}} {
		in := mergeQuestionInput(t, mergeNoAnswer)
		addRows(&in, fixRows(keys...)...)
		if a := only(t, Decide(in)); a.Kind != KindReturn || a.AwaitInvestigation {
			t.Errorf("%q: got %+v, want a Returned that awaits no investigation", keys, a)
		}
	}
}

// An answer the token login wrote is no human answer: a plain "ja" by the bot on a merge Question
// approves nothing (a machine says yes only through its own decider). Red when firstReadable
// reads comments of the token login.
func TestMergeQuestionIgnoresTokenAnswer(t *testing.T) {
	t.Parallel()
	in := mergeQuestionInput(t, "ja")
	item7(&in).Comments[2].Author = in.Repos[0].Snapshot.TokenLogin
	if got := Decide(in); len(got) != 0 {
		t.Errorf("got %+v, want nothing for the token's own yes", got)
	}
	// Control: a human no after the token's yes is the first answer that counts.
	item7(&in).Comments = append(item7(&in).Comments, Comment{ID: 90, Author: "owner",
		CreatedAt: onDay(11, 40).Format(time.RFC3339), Body: mergeNoAnswer})
	if a := only(t, Decide(in)); a.Kind != KindStart || a.TriggerKey != "fixpr:12:abc123" {
		t.Errorf("got %+v, want the fix-pr start of the human no", a)
	}
}

// sameSecond moves the Question of mergeQuestionInput to the second its asking row started in.
func sameSecond(in *Input) {
	in.Repos[0].History[1].StartedAt = onDay(11, 10)
}

// A yes or a no to the merge Question finds the asking row also when the row started in the same
// second as the Question (the Question is posted in the second the pusher closes on it, and a
// start second can equal a comment second). Red when askingRow demands StartedAt before the
// Question for the merge Question: the answer then gives the issue back (reason_answer_no_object).
func TestMergeAnswerSameSecondAsRow(t *testing.T) {
	t.Parallel()
	yes := mergeQuestionInput(t, mergeYesAnswer)
	sameSecond(&yes)
	if a := only(t, Decide(yes)); a.Kind != KindPush || !a.Approved || a.TriggerKey != decisionKey12 {
		t.Errorf("yes = %+v, want the approved merge pusher of PR 12", a)
	}
	no := mergeQuestionInput(t, mergeNoAnswer)
	sameSecond(&no)
	if a := only(t, Decide(no)); a.Kind != KindStart || a.TriggerKey != mergeFixKey {
		t.Errorf("no = %+v, want the fix-pr start of PR 12", a)
	}
}
