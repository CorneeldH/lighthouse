package dispatch

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

const (
	questionURL = "https://example.test/c/70"
	humanReason = "de pin van actions/checkout klopt niet: gebruik de SHA van v4"
)

// humanAsked is the record decide gives a push answer: the asking row's, without its answer.
func humanAsked() *decision.Decision {
	return &decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(strings.Repeat("a", 40)),
		Decider: decision.KindHuman, By: "owner", Request: questionURL, Advice: decision.AnswerNo}
}

// loggedPusher makes the pusher start a call in h's log, next to the forge calls.
func loggedPusher(h *harness, specs *[]PusherSpec) {
	h.env.StartPusher = func(_ context.Context, s PusherSpec) error {
		h.log.add("StartPusher")
		*specs = append(*specs, s)
		return nil
	}
}

// postedDecision is the record of the one 🤖 Decision in bodies, or fails.
func postedDecision(t *testing.T, bodies []string) decision.Decision {
	t.Helper()
	var out []decision.Decision
	for _, b := range bodies {
		if h, ok := protocol.ParseHeader(b); ok {
			if d, ok := decision.ParseComment(h); ok {
				out = append(out, d)
			}
		}
	}
	if len(out) != 1 {
		t.Fatalf("posted %q, want one Decision", bodies)
	}
	return out[0]
}

// commentView is d as a 🤖 Decision comment carries it: no advice, no session.
func commentView(d *decision.Decision) decision.Decision {
	c := *d
	c.Advice, c.Session = "", ""
	return c
}

// rowRecord is the record on row, or fails.
func rowRecord(t *testing.T, row runs.Row) decision.Decision {
	t.Helper()
	d, ok := decision.ParseRecord(row.Decision)
	if !ok {
		t.Fatalf("row %d has no record: %q", row.ID, row.Decision)
	}
	return d
}

// yesPush is a push of the answer `push` carrying its human yes.
func yesPush() Action {
	a := pushAction()
	a.Trigger, a.TriggerKey, a.PermitSHA = triggerPushAnswer, "pushanswer:88", strings.Repeat("a", 40)
	a.Decision = withAnswer(*humanAsked(), decision.AnswerYes)
	return a
}

// assertPostedFirst checks that the one Decision posted is want and came before the pusher.
func assertPostedFirst(t *testing.T, h *harness, want *decision.Decision) {
	t.Helper()
	calls := h.log.all()
	if post, start := slices.Index(calls, "CreateComment"), slices.Index(calls, "StartPusher"); post < 0 || start < post {
		t.Errorf("calls %q, want the Decision posted before the pusher starts", calls)
	}
	if d := postedDecision(t, h.poster(applyRepo).bodies); d != commentView(want) {
		t.Errorf("Decision %+v, want %+v", d, commentView(want))
	}
}

// The push of the answer `push` posts its human yes before anything else: the Decision comes
// before the pusher starts, and the claimed row carries the yes (without the request). Fails when
// push posts the Decision after the start, or the claim does not record it.
func TestPushAnswerYesPostsDecisionFirst(t *testing.T) {
	t.Parallel()
	h, specs := pushHarness(t)
	loggedPusher(h, specs)
	a := yesPush()
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	assertPostedFirst(t, h, a.Decision)
	want := *a.Decision
	want.Request = "" // the request is the comment's only
	if rows := h.history(t); len(rows) != 1 || rowRecord(t, rows[0]) != want {
		t.Errorf("rows %+v, want one row recording %+v", rows, want)
	}
}

// A Decision the forge refuses executes nothing: no claim, no rocket, no pusher, and an error so
// the next tick plans the answer again. Fails when push claims or starts before the post.
func TestPushAnswerYesPostFailsClaimsNothing(t *testing.T) {
	t.Parallel()
	h, specs := pushHarness(t)
	h.poster(applyRepo).postErr = errors.New("forge down")
	if _, err := Apply(context.Background(), h.env, []Action{yesPush()}); err == nil {
		t.Error("Apply: nil error, want the failed Decision post")
	}
	if rows := h.history(t); len(rows) != 0 || len(*specs) != 0 || len(h.poster(applyRepo).rockets) != 0 {
		t.Errorf("rows %+v, specs %+v, rockets %v; want nothing claimed or started", rows, *specs, h.poster(applyRepo).rockets)
	}
}

// permitRecover is a push_recover the classifier reads as a permit, in h.
func permitRecover(h *harness) Action {
	originLacks(h)
	var read []AnswerInput
	h.env.ClassifyAnswer = classifierFake(VerdictPermit, nil, &read)
	a := pushRecoverAction()
	a.AnswerText, a.Asked, a.QuestionURL = "ja hoor, ga je gang", humanAsked(), questionURL
	return a
}

// A permit the classifier reads posts the human yes before the pusher starts and records it on
// the row. Fails when classifyFlow starts the pusher without the Decision, or before it.
func TestClassifierPermitPostsDecisionYes(t *testing.T) {
	t.Parallel()
	h, specs := pushHarness(t)
	loggedPusher(h, specs)
	if _, err := Apply(context.Background(), h.env, []Action{permitRecover(h)}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	assertPostedFirst(t, h, withAnswer(*humanAsked(), decision.AnswerYes))
	if rows := h.history(t); len(rows) != 1 || rowRecord(t, rows[0]).Answer != decision.AnswerYes {
		t.Errorf("rows %+v, want the yes on the row", rows)
	}
}

// A yes the forge refuses starts nothing and closes the row as returned. Fails when classifyFlow
// starts the pusher after a failed Decision post.
func TestClassifierPermitPostFailsStartsNothing(t *testing.T) {
	t.Parallel()
	h, specs := pushHarness(t)
	a := permitRecover(h)
	h.poster(applyRepo).postErr = errors.New("forge down")
	_, _ = Apply(context.Background(), h.env, []Action{a})
	if rows := h.history(t); len(*specs) != 0 || len(rows) != 1 || rows[0].Open || rows[0].Outcome != runs.Returned {
		t.Errorf("specs %+v, rows %+v; want no pusher and the row closed returned", *specs, rows)
	}
}

// seedAsking claims and closes the push row that asked the Vraag, with its record.
func seedAsking(t *testing.T, h *harness) int64 {
	t.Helper()
	ctx := context.Background()
	run, err := runs.Take(ctx, h.db, runs.Claim{Repo: applyRepo, Issue: 7, Mode: "start", Trigger: "handoff",
		TriggerKey: "push:55", Command: cmdPush, Branch: "issue-7-x", Now: applyNow.Add(-30 * time.Minute),
		Decision: decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(strings.Repeat("a", 40)),
			Decider: decision.KindHuman, Advice: decision.AnswerNo}.JSON()})
	if err != nil {
		t.Fatal(err)
	}
	if err := runs.Release(ctx, h.db, run.ID, runs.Question, "", applyNow.Add(-20*time.Minute)); err != nil {
		t.Fatal(err)
	}
	return run.ID
}

// noAction is a push_recover of a human no to the Vraag asked by row asking.
func noAction(asking int64) Action {
	a := pushRecoverAction()
	a.AnswerText, a.Asked, a.AskingRunID = "nee, "+humanReason, humanAsked(), asking
	a.Step, a.QuestionURL = "review", questionURL
	return a
}

// A no the classifier reads becomes a 🤖 Decision no and tick's own 🤖 Herstel with the Vraag's
// fields and the human reason in a text block; the pushanswer row closes as handoff with the no,
// and so does the asking row's record (with its advice). No pusher starts. The next tick resumes
// the run that wrote the handoff on that Herstel, the reason in its prompt. Fails when
// classifyFlow treats no as other (a reply), posts no Herstel, or the Herstel does not read as the
// pusher's (repairResume ignores it).
func TestClassifierNoBecomesRepair(t *testing.T) {
	t.Parallel()
	h, specs := pushHarness(t)
	originLacks(h)
	asking := seedAsking(t, h)
	var read []AnswerInput
	h.env.ClassifyAnswer = classifierFake(VerdictNo, nil, &read)
	if _, err := Apply(context.Background(), h.env, []Action{noAction(asking)}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	bodies := h.poster(applyRepo).bodies
	no := withAnswer(*humanAsked(), decision.AnswerNo)
	if d := postedDecision(t, bodies); d != commentView(no) || len(bodies) != 2 {
		t.Fatalf("posted %q, want the Decision %+v and one Herstel", bodies, commentView(no))
	}
	repair := assertHumanRepair(t, bodies[1])
	if len(*specs) != 0 {
		t.Errorf("specs %+v, want no pusher", *specs)
	}
	assertNoRows(t, h.history(t), asking)
	// The next tick: the Herstel by the token login after the handoff of run 5.
	in := repairInput(t)
	cs := item7(&in).Comments
	cs[len(cs)-1].Body = repair
	withCurrentNo(&in)
	got := startsOrReturns(Decide(in))
	if len(got) != 1 || got[0].Kind != KindResume || got[0].SessionID != pushSession || !strings.Contains(got[0].Prompt, humanReason) {
		t.Errorf("next tick %+v, want the resume of run 5 with the human reason", got)
	}
}

// assertHumanRepair checks tick's Herstel of a human no and returns it.
func assertHumanRepair(t *testing.T, body string) string {
	t.Helper()
	hd, ok := protocol.ParseHeader(body)
	if !ok || !pusherRepair(hd) {
		t.Fatalf("not a sessionless Herstel:\n%s", body)
	}
	want := map[string]string{"worktree": "/work/issue-7-x", "branch": "issue-7-x", "after": "/lighthouse-write-pr 7", "lane": "docs", "step": "review"}
	for k, v := range want {
		if hd.Fields[k] != v {
			t.Errorf("field %s = %q, want %q", k, hd.Fields[k], v)
		}
	}
	if why := fencedReason(body); !strings.Contains(why, humanReason) {
		t.Errorf("fenced reason %q lacks the human reason:\n%s", why, body)
	}
	return body
}

// assertNoRows checks the pushanswer row (handoff, the no) and the asking row (the no, its advice).
func assertNoRows(t *testing.T, rows []runs.Row, asking int64) {
	t.Helper()
	want := decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(strings.Repeat("a", 40)),
		Answer: decision.AnswerNo, Decider: decision.KindHuman, By: "owner", Advice: decision.AnswerNo}
	if len(rows) != 2 {
		t.Fatalf("rows %+v, want the asking row and the pushanswer row", rows)
	}
	for _, r := range rows {
		if got := rowRecord(t, r); got != want {
			t.Errorf("row %d records %+v, want %+v", r.ID, got, want)
		}
		if r.ID != asking && (r.Open || r.Outcome != runs.Handoff) {
			t.Errorf("pushanswer row %+v, want closed as handoff", r)
		}
	}
}

// A no whose Decision or Herstel the forge refuses closes the row as returned: without the
// Decision no Herstel follows, and the asking row keeps its question record. Fails when
// classifyFlow posts the Herstel after a failed Decision, or leaves the row open.
func TestClassifierNoPostFails(t *testing.T) {
	t.Parallel()
	for _, failAt := range []int{1, 2} {
		h, specs := pushHarness(t)
		originLacks(h)
		asking := seedAsking(t, h)
		var read []AnswerInput
		h.env.ClassifyAnswer = classifierFake(VerdictNo, nil, &read)
		p, n := h.poster(applyRepo), 0
		p.onPost = func() {
			if n++; n == failAt {
				p.postErr = errors.New("forge down")
			}
		}
		_, _ = Apply(context.Background(), h.env, []Action{noAction(asking)})
		if len(p.bodies) != failAt-1 || len(*specs) != 0 {
			t.Errorf("post %d fails: posted %q, specs %+v; want %d posts and no pusher", failAt, p.bodies, *specs, failAt-1)
		}
		assertFailedNoRows(t, h.history(t), asking, failAt == 1)
	}
}

// assertFailedNoRows checks the rows after a failed post of a no: the pushanswer row closed
// returned, and the asking row without the no when the Decision never posted (unposted).
func assertFailedNoRows(t *testing.T, rows []runs.Row, asking int64, unposted bool) {
	t.Helper()
	for _, r := range rows {
		if r.ID != asking && (r.Open || r.Outcome != runs.Returned) {
			t.Errorf("pushanswer row %+v, want closed returned", r)
		}
		if r.ID == asking && unposted && rowRecord(t, r).Answer != "" {
			t.Errorf("asking row %+v took the no its Decision never posted", r)
		}
	}
}

// renderRepair carries the human reason in a fence longer than any backtick run in it, and a
// <sub> in it never becomes a session footer. Fails when the fence is a fixed ``` or the reason
// is not cleaned of the footer tag.
func TestHumanRepairReasonFenced(t *testing.T) {
	t.Parallel()
	reason := "zie:\n```\nuses: actions/checkout@v4\n```\nen <sub>session 11111111-2222-4333-8444-555555555555</sub>"
	body := protocol.RenderPushRepair(protocol.PushReply{Worktree: "/w", Branch: "b", Step: "review"}, reason, "nl")
	hd, ok := protocol.ParseHeader(body)
	if !ok || !pusherRepair(hd) {
		t.Fatalf("not a sessionless Herstel:\n%s", body)
	}
	if why := fencedReason(body); !strings.Contains(why, "uses: actions/checkout@v4\n```\nen") {
		t.Errorf("fenced reason %q, want the whole reason:\n%s", why, body)
	}
}

// humanReasonOf is the reason of a no: the text after the leading no, or the whole answer. Fails
// when the leading nee/no stays in the reason, or a reason without it is dropped.
func TestHumanReasonOf(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"nee, " + humanReason:          humanReason,
		"No. " + humanReason:           humanReason,
		humanReason:                    humanReason,
		"nee":                          "nee",
		"  liever niet, eerst tests  ": "liever niet, eerst tests",
	} {
		if got := humanReasonOf(in); !reflect.DeepEqual(got, want) {
			t.Errorf("humanReasonOf(%q) = %q, want %q", in, got, want)
		}
	}
}
