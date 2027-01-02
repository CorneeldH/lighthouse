package triage

import (
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// designJudgment is a gate 4c judgment of issue 7 with one design question.
func designJudgment() *Judgment {
	j := judged(4, "c", "#7 Poort 4c: brainstorming — richting open")
	j.Questions = []Question{{Text: "Welke kant?", Options: []string{"Links", "Rechts"}, Recommended: 0}}
	return j
}

// designTarget is outcomeTarget with the agent's design decision answer on issue o/r#7.
func designTarget(answer, reason string) Target {
	t := outcomeTarget
	t.Design = &decision.Decision{Point: decision.PointDesign, Object: decision.ObjectIssueOf("o/r", 7),
		Answer: answer, Decider: decision.KindAgent}
	t.DesignReason = reason
	return t
}

// waitsForSession reports whether o is the gate 4c of today: needs_session, no handoff, no Decision,
// not to Controller.
func waitsForSession(o Outcome) bool {
	return o.Row == RowDesign && o.Label == "needs_session" && o.Handoff == "" && o.Decision == "" && !ToController(o)
}

// Classification: contract. Red when RowDesign without a headless decision changes: no decider
// (Design nil) is today's outcome to the byte, and a human decision only adds its advice paragraph.
func TestChooseDesignHumanUnchanged(t *testing.T) {
	base := Choose(outcomeFacts(), nil, nil, designJudgment(), outcomeLabels, outcomeTarget)
	if !waitsForSession(base) {
		t.Fatalf("no decider: %+v; want RowDesign with needs_session and nothing else", base)
	}
	human := Choose(outcomeFacts(), nil, nil, designJudgment(), outcomeLabels, designTarget(decision.AnswerHuman, "smaak van @bob in #5"))
	if !waitsForSession(human) || !reflect.DeepEqual(human.Marker, base.Marker) {
		t.Fatalf("human: %+v; want the outcome of no decider", human)
	}
	advice := protocol.Heading("triage_design_advice", "nl") + " smaak van @\u200dbob in #\u200d5"
	if want := strings.Replace(base.Comment, "\n\n<sub>", "\n\n"+advice+"\n\n<sub>", 1); human.Comment != want {
		t.Errorf("human comment:\n%s\nwant:\n%s", human.Comment, want)
	}
}

// headless is the outcome of issue 7 at gate 4c with the agent's headless decision under target
// mod applied to designTarget.
func headless(mod func(*Target)) Outcome {
	t := designTarget(decision.AnswerHeadless, "uit de codebase te beantwoorden")
	mod(&t)
	return Choose(outcomeFacts(), nil, nil, designJudgment(), outcomeLabels, t)
}

// parsedHandoff is the handoff of body as the tick reads it.
func parsedHandoff(t *testing.T, body string) protocol.Handoff {
	t.Helper()
	h, _ := protocol.ParseHeader(body)
	ho, err := protocol.ParseHandoff(h)
	if err != nil {
		t.Fatalf("handoff does not parse: %v\n%s", err, body)
	}
	return ho
}

// Classification: contract. Red when a headless decision at gate 4c still asks a session: it must
// set no label, go to Controller, keep the design questions and say it went headless (AC2).
func TestChooseDesignHeadless(t *testing.T) {
	o := headless(func(*Target) {})
	if o.Row != RowDesign || o.Label != "" || !ToController(o) || !reflect.DeepEqual(o.Marker, protocol.TriageMarker{Gate: "4c"}) {
		t.Fatalf("Row %d, Label %q, Controller %v, Marker %+v; want RowDesign, no label, Controller, gate 4c without stop",
			o.Row, o.Label, ToController(o), o.Marker)
	}
	if !strings.Contains(o.Comment, "Welke kant?") || !strings.Contains(o.Comment, protocol.Heading("triage_design_headless", "nl")) {
		t.Errorf("comment lacks the questions or the headless note:\n%s", o.Comment)
	}
	if strings.Contains(o.Comment, protocol.Heading("triage_stop_note", "nl")) {
		t.Errorf("comment keeps the stop note:\n%s", o.Comment)
	}
}

// Classification: contract. Red when the handoff of a headless gate 4c is not a brainstorm the tick
// can start: it must parse (with a when field, also without the night), name
// /superpowers:brainstorming, which the tick judges VerdictBrainstorm, and carry the design questions.
func TestDesignHandoffForTick(t *testing.T) {
	o := headless(func(*Target) {})
	ho := parsedHandoff(t, o.Handoff)
	if want := (protocol.Handoff{Issue: 7, Worktree: "/r", Branch: "main", Next: "/superpowers:brainstorming", When: "night"}); ho != want {
		t.Errorf("handoff = %+v, want %+v", ho, want)
	}
	if v := dispatch.Judge(ho.Next, ho.Issue, ho.Lane, ho.After, nil).Verdict; v != dispatch.VerdictBrainstorm {
		t.Errorf("tick verdict = %v, want VerdictBrainstorm", v)
	}
	if !strings.Contains(o.Handoff, "Welke kant?") {
		t.Errorf("handoff lacks the design questions:\n%s", o.Handoff)
	}
	if now := parsedHandoff(t, headless(func(t *Target) { t.WaitForNight = false }).Handoff); now.When != "now" {
		t.Errorf("handoff without night: when = %q, want now", now.When)
	}
}

// Classification: contract. Red when a headless gate 4c carries no 🤖 Decision of the agent on
// point design for the issue, with the judge's reason as prose.
func TestDesignHeadlessDecision(t *testing.T) {
	o := headless(func(*Target) {})
	h, _ := protocol.ParseHeader(o.Decision)
	d, ok := decision.ParseComment(h)
	want := decision.Decision{Point: decision.PointDesign, Object: "issue:o/r#7", Answer: decision.AnswerHeadless, Decider: decision.KindAgent}
	if !ok || d != want || !strings.Contains(o.Decision, "uit de codebase te beantwoorden") {
		t.Errorf("Decision = %q, want the headless Decision %+v with its reason", o.Decision, want)
	}
}

// checkHeadlessGate asks Choose for f with a headless decision: a brainstorm when wantHeadless is set, else
// today's outcome for f.
func checkHeadlessGate(t *testing.T, f Facts, wantHeadless bool) {
	t.Helper()
	if got := DesignHeadlessOK(f, outcomeLabels, outcomeTarget); got != wantHeadless {
		t.Errorf("DesignHeadlessOK = %v, want %v", got, wantHeadless)
	}
	o := Choose(f, nil, nil, designJudgment(), outcomeLabels, designTarget(decision.AnswerHeadless, "x"))
	if wantHeadless {
		if !ToController(o) || o.Label != "" || o.Decision == "" {
			t.Errorf("Controller %v, Label %q, Decision %q; want a headless brainstorm", ToController(o), o.Label, o.Decision)
		}
		return
	}
	if today := Choose(f, nil, nil, designJudgment(), outcomeLabels, outcomeTarget); !reflect.DeepEqual(o, today) {
		t.Errorf("outcome = %+v\nwant today's %+v", o, today)
	}
}

// Classification: contract. Red when a headless decision overrides what keeps an issue from
// Controller: an open blocker MayActivate refuses, a needs_* label or an untrusted author keep
// today's RowDesign (needs_session, marker with the blockers) with no handoff and no Decision. A
// lone blocker already on Controller is the exception of #1004 and lets the brainstorm go.
func TestDesignHeadlessKeepsBlockers(t *testing.T) {
	open := outcomeFacts("3-blocked-issue")
	open.Blockers = []forge.Blocker{{Repo: "o/r", Issue: 5, State: "OPEN", Status: "To do"}}
	untrusted := outcomeFacts()
	untrusted.AuthorTrusted = false
	sole := outcomeFacts("3-blocked-issue")
	sole.Blockers = []forge.Blocker{{Repo: "o/r", Issue: 5, State: "OPEN", Status: "Controller"}}

	t.Run("open blocker", func(t *testing.T) { checkHeadlessGate(t, open, false) })
	t.Run("needs label", func(t *testing.T) { checkHeadlessGate(t, outcomeFacts("3-needs-session"), false) })
	t.Run("untrusted", func(t *testing.T) { checkHeadlessGate(t, untrusted, false) })
	t.Run("sole controller blocker", func(t *testing.T) { checkHeadlessGate(t, sole, true) })
	o := Choose(open, nil, nil, designJudgment(), outcomeLabels, designTarget(decision.AnswerHeadless, "x"))
	if want := []int{5}; !reflect.DeepEqual(o.Marker.Blockers, want) || o.Label != "needs_session" {
		t.Errorf("open blocker: Marker %+v, Label %q; want blockers %v and needs_session", o.Marker, o.Label, want)
	}
}

// Classification: contract. Red when RowOf drifts from the row Choose picks.
func TestRowOfMatchesChoose(t *testing.T) {
	devs := []Deviation{{Kind: "missing", Prefix: "area:"}}
	for _, c := range []struct {
		devs []Deviation
		j    *Judgment
	}{{nil, designJudgment()}, {nil, judged(4, "b", "#7 Poort 4b: x — y")}, {devs, nil}, {nil, judged(1, "", "#7 Poort 1: x")}} {
		want := Choose(outcomeFacts(), c.devs, nil, c.j, outcomeLabels, outcomeTarget).Row
		if got := RowOf(outcomeFacts(), c.devs, nil, c.j, outcomeLabels, outcomeTarget); got != want {
			t.Errorf("RowOf = %d, Choose = %d", got, want)
		}
	}
}
