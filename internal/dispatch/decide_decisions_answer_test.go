package dispatch

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

const decisionsQuestionURL = "https://github.com/o/r/issues/7#issuecomment-80"

// decisionsQuestionInput is settle-green-pr-done with PR #12 widening: run 5 closed on the
// decisions-change Question about PR #12 on abc123 (comment 80, as apply renders it, with footer
// after it), and the answers after it, by owner.
func decisionsQuestionInput(t *testing.T, footer string, answers ...string) Input {
	t.Helper()
	in := loadInput(t, "settle-green-pr-done")
	widening(&in)
	asked := *row5(&in)
	asked.Open, asked.Outcome, asked.Reason, asked.EndedAt = false, runs.Question, decArg12, onDay(11, 0)
	asked.Decision = askedChange("abc123", "").JSON()
	in.Repos[0].History = []runs.Row{asked}
	in.Repos[0].Stands = nil
	q := decisionQuestionAction(5)
	item7(&in).Comments = append(item7(&in).Comments, Comment{ID: 80, Author: "lh-bot",
		CreatedAt: "2026-10-31T11:00:00Z", URL: decisionsQuestionURL, Body: renderDecisionsQuestion(q) + footer})
	for i, body := range answers {
		item7(&in).Comments = append(item7(&in).Comments, Comment{ID: int64(81 + i), Author: "owner",
			CreatedAt: onDay(11, 30+i).Format(time.RFC3339), Body: body})
	}
	return in
}

// humanChange is the Decision a human answer to the decisions-change Question carries: the asked
// record (with the session of run 5) plus the answer, by owner, with the Question's URL.
func humanChange(answer string) *decision.Decision {
	d := askedChange("abc123", answer)
	d.Request = decisionsQuestionURL
	return &d
}

// A human yes to the decisions-change Question opens the processless decision row under the
// decision key, with the session of the run that asked and the yes as its Decision; nothing
// resumes, also when the Question carries a session footer. Red when answerDecision acts only on
// merge Questions, resumes a session, or loses the session, key, branch or Decision.
func TestDecisionsQuestionAnswerNeverResumes(t *testing.T) {
	t.Parallel()
	for name, footer := range map[string]string{"plain": "", "session footer": "\n\n<sub>session " + session5 + "</sub>"} {
		a := only(t, Decide(decisionsQuestionInput(t, footer, "ja")))
		want := Action{Kind: KindClaimDecision, Trigger: triggerDecision, TriggerKey: decKey12, Command: cmdDecision,
			Branch: "issue-7-bouw-de-keten", SessionID: session5, PR: 12, HeadSHA: "abc123"}
		view := Action{Kind: a.Kind, Trigger: a.Trigger, TriggerKey: a.TriggerKey, Command: a.Command, Branch: a.Branch,
			SessionID: a.SessionID, PR: a.PR, HeadSHA: a.HeadSHA}
		if !reflect.DeepEqual(view, want) {
			t.Errorf("%s: got %+v, want the decision claim of PR 12 on abc123", name, view)
		}
		if a.Decision == nil || *a.Decision != *humanChange(decision.AnswerYes) {
			t.Errorf("%s: Decision %+v, want %+v", name, a.Decision, humanChange(decision.AnswerYes))
		}
	}
}

// A human no starts the fix-pr run on the asked head with the human reason, carrying the no and the
// session of the run that asked (runs.decision). Red when the no misses the session of the record
// or starts without the reason.
func TestDecisionsNoStartsFixPR(t *testing.T) {
	t.Parallel()
	a := only(t, Decide(decisionsQuestionInput(t, "", mergeNoAnswer)))
	if a.Kind != KindStart || a.TriggerKey != "fixpr:12:abc123" || a.Reason != "reason_decision_no" ||
		a.ReasonArg != mergeNoReason || a.SessionID != session5 {
		t.Errorf("got %+v, want the fix-pr start of PR 12 with reason_decision_no and session %s", a, session5)
	}
	if a.Decision == nil || *a.Decision != *humanChange(decision.AnswerNo) {
		t.Errorf("Decision %+v, want %+v", a.Decision, humanChange(decision.AnswerNo))
	}
}

// A yes whose decision key a row already took acts no more: a second answer, or a later tick on
// the same answer, opens no second row. Red when decisionsAnswer ignores the spent key.
func TestDecisionsSecondAnswerActsOnce(t *testing.T) {
	t.Parallel()
	in := decisionsQuestionInput(t, "", "ja", "ja")
	in.Repos[0].History = append(in.Repos[0].History, runs.Row{ID: 6, Issue: 7, TriggerKey: decKey12,
		Command: cmdDecision, StartedAt: onDay(11, 40), Outcome: runs.Done, Decision: askedChange("abc123", decision.AnswerYes).JSON()})
	if got := Decide(in); len(got) != 0 {
		t.Errorf("got %+v, want nothing for a decided head", got)
	}
}

// An answer to a decisions-change Question that no run of the issue asked (another reason, another
// object, another point) binds to nothing: the issue goes back. Red when asksDecisions drops a
// check, so a forged Question plus a yes opens a decision row.
func TestDecisionsAnswerWithoutAskingRowReturns(t *testing.T) {
	t.Parallel()
	for name, mutate := range map[string]func(*runs.Row){
		"other reason": func(r *runs.Row) { r.Reason = "decisions:12:def456" },
		"other object": func(r *runs.Row) { r.Decision = askedChange("def456", "").JSON() },
		"other point": func(r *runs.Row) {
			r.Decision = decision.Decision{Point: decision.PointWorkflowMerge, Object: "pr:12@abc123"}.JSON()
		},
		"not a question": func(r *runs.Row) { r.Outcome = runs.Handoff },
	} {
		in := decisionsQuestionInput(t, "", "ja")
		mutate(&in.Repos[0].History[0])
		if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{"return:reason_answer_no_object:"}) {
			t.Errorf("%s: summary %q, want the issue back", name, s)
		}
	}
}

// A yes on the merge Question for pr:12@abc123 while the PR moved to def456 opens the decision row
// under the key of the asked head, without a session (the merge pusher's row has none); on the
// next tick that row hands the new head to the merge pusher, which asks again. Red when mergeYes
// drops the moved head, or the decision row does not own the PR.
func TestMergeQuestionYesOnMovedHeadOpensDecisionRow(t *testing.T) {
	t.Parallel()
	in := mergeQuestionInput(t, "ja")
	pr12(&in).HeadSHA = "def456"
	a := only(t, Decide(in))
	type claim struct {
		kind                 Kind
		key, session, branch string
		yes                  bool
	}
	asked := claim{a.Kind, a.TriggerKey, a.SessionID, a.Branch, a.Decision != nil && a.Decision.Answer == decision.AnswerYes}
	if want := (claim{KindClaimDecision, decisionKey12, "", "issue-7-bouw-de-keten", true}); asked != want {
		t.Fatalf("got %+v, want the decision claim under %s with a yes", a, decisionKey12)
	}
	in.Repos[0].History = append(in.Repos[0].History, runs.Row{ID: 7, Issue: 7, TriggerKey: a.TriggerKey,
		Trigger: "handoff", Command: cmdDecision, Branch: a.Branch, StartedAt: onDay(11, 45), Open: true,
		Decision: a.Decision.JSON()})
	got := Decide(in)
	if s := summary(got); !reflect.DeepEqual(s, []string{"close::merge:12:def456", "push::"}) {
		t.Fatalf("next tick: summary %q, want row 7 handed to the merge pusher for def456", s)
	}
	if got[1].TriggerKey != "merge:12:def456" || got[1].Approved || !strings.HasPrefix(got[1].Command, cmdPush) {
		t.Errorf("push %+v, want the unapproved merge pusher on def456", got[1])
	}
}

// A no on a PR that is no longer open starts nothing: the issue goes back with the no, its reason
// and the session of the run that asked, as decisionNoFix gives its Returneds. Red when decisionNo
// drops the session on that path.
func TestDecisionsNoOnClosedPRReturnsWithSession(t *testing.T) {
	t.Parallel()
	in := decisionsQuestionInput(t, "", mergeNoAnswer)
	pr12(&in).State = "CLOSED"
	a := only(t, Decide(in))
	if a.Kind != KindReturn || a.Reason != "reason_decision_no" || a.ReasonArg != mergeNoReason || a.SessionID != session5 ||
		a.Decision == nil {
		t.Errorf("got %+v, want the issue back with the no and session %s", a, session5)
	}
}
