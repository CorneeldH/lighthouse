package dispatch

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// The decision answer yes to a pusher Question permits the push as `push` does, without the
// classifier: a KindPush with the human yes as its Decision. Red when pushAnswerNow accepts only
// `push` (permitsPush drops ParseAnswer), so yes would go to the classifier as a push_recover.
func TestPushQuestionYesPermitsLikePush(t *testing.T) {
	t.Parallel()
	for _, answer := range []string{"yes", "Ja.", "yes, ga je gang"} {
		got := Decide(pushQuestion(t, answer))
		if s := summary(got); !reflect.DeepEqual(s, []string{"push::"}) {
			t.Fatalf("%q: summary = %q, want one push", answer, s)
		}
		if d := got[0].Decision; d == nil || d.Answer != decision.AnswerYes || d.Decider != decision.KindHuman {
			t.Errorf("%q: Decision = %+v, want the human yes", answer, d)
		}
	}
}

// A failed start of a push the answer yes permitted is tried again as a push, as for `push`. Red
// when pushTargetOf still accepts only `push`: the retry would give the issue back.
func TestPushQuestionYesRetriesAsPush(t *testing.T) {
	t.Parallel()
	in := pushQuestion(t, "yes")
	item7(&in).Comments[2].Rocket = true
	addRows(&in, runs.Row{ID: 9, Issue: 7, TriggerKey: "pushanswer:71", Command: "push-workflows", Outcome: runs.StartFailed})
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{"push::"}) {
		t.Errorf("summary = %q, want the push tried again", s)
	}
}

// answerVerdict reads the decision answers by their words: yes permits, no with a reason is a no,
// a bare no is readable but no verdict, anything else is left to the classifier. Red when a bare
// no becomes a no (a Herstel without a reason) or yes and no <reason> wait on the classifier.
func TestAnswerVerdict(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]struct {
		v               AnswerVerdict
		readable, known bool
	}{
		"yes":                 {VerdictPermit, true, true},
		"ja!":                 {VerdictPermit, true, true},
		"nee, " + humanReason: {VerdictNo, true, true},
		"no":                  {VerdictOther, true, true},
		"Nee.":                {VerdictOther, true, true},
		"prima, push maar":    {"", false, false},
	} {
		v, readable, known := answerVerdict(body)
		if v != want.v || readable != want.readable || known != want.known {
			t.Errorf("answerVerdict(%q) = %q, %v, %v; want %+v", body, v, readable, known, want)
		}
	}
}

// A no with a reason becomes the Herstel without a classifier: none is configured here. Red when
// classifyFlow asks the classifier first (a missing one reads every answer as unreadable).
func TestPushQuestionNoWithReasonNeedsNoClassifier(t *testing.T) {
	t.Parallel()
	h, specs := pushHarness(t)
	originLacks(h)
	asking := seedAsking(t, h)
	h.env.ClassifyAnswer = nil
	if _, err := Apply(context.Background(), h.env, []Action{noAction(asking)}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	bodies := h.poster(applyRepo).bodies
	if len(bodies) != 2 {
		t.Fatalf("posted %q, want the Decision and the Herstel", bodies)
	}
	assertHumanRepair(t, bodies[1])
	if len(*specs) != 0 {
		t.Errorf("specs %+v, want no pusher", *specs)
	}
}

// A bare no starts no Herstel, also when the classifier reads it as no: the run would repair
// without a reason. Tick replies instead and the Question stays open. Red when classifyFlow leaves
// a bare no to the classifier (answerVerdict known false) or maps it to VerdictNo.
func TestPushQuestionBareNoStartsNoRepair(t *testing.T) {
	t.Parallel()
	h, _ := pushHarness(t)
	originLacks(h)
	asking := seedAsking(t, h)
	var read []AnswerInput
	h.env.ClassifyAnswer = classifierFake(VerdictNo, nil, &read)
	a := noAction(asking)
	a.AnswerText = "nee"
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	bodies := h.poster(applyRepo).bodies
	if len(bodies) != 1 || !strings.Contains(bodies[0], protocol.Heading("reply_push_not_permit", "nl")) {
		t.Fatalf("posted %q, want one reply that the answer did not permit", bodies)
	}
	if hd, ok := protocol.ParseHeader(bodies[0]); ok && pusherRepair(hd) {
		t.Errorf("a bare no posted a Herstel:\n%s", bodies[0])
	}
	if len(read) != 0 {
		t.Errorf("classifier read %+v, want nothing for a bare no", read)
	}
}
