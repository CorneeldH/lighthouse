package cli

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	tri "github.com/CorneeldH/lighthouse/internal/triage"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const marker4c = `<!-- lighthouse: {"kind":"triage","version":1,"gate":"4c"} -->`

// fakeDesignJudge answers every design judgment with v and err and records the inputs.
type fakeDesignJudge struct {
	v   dispatch.DesignVerdict
	err error
	ins []dispatch.DesignInput
}

func (j *fakeDesignJudge) judge(_ context.Context, in dispatch.DesignInput) (dispatch.DesignVerdict, error) {
	j.ins = append(j.ins, in)
	return j.v, j.err
}

// designFixture is triageFixture whose origin/main names the agent for point design (with the
// design judge in host.toml, which decision.Effective demands), read for real through git, and
// issue 8 on the board in To do with a gate 4c judgment and one design question. jd is the judge.
func designFixture(t *testing.T, jd *fakeDesignJudge) *triageFix {
	t.Helper()
	return designFixtureWith(t, jd, triageToml)
}

// designFixtureWith is designFixture on toml.
func designFixtureWith(t *testing.T, jd *fakeDesignJudge, toml string) *triageFix {
	t.Helper()
	fx := triageFixture(t, toml+"\n[decisions.design]\ndecider = \"agent\"\n")
	appendHostToml(t, fx.env.tickEnv, "\n[dispatch.judges.design]\nsettings = \"/x/judge.json\"\n")
	fx.env.Run = workplace.ExecRunner()
	fx.env.JudgeDesign = jd.judge
	fx.issue(8, "2-area:cli")
	fx.onBoard(8, "t1", nil)
	fx.judge.answers[8] = answerWith("#8 Poort 4c: brainstorming — richting open", 4, "c", map[string]any{
		"design_questions": []any{map[string]any{"question": "Welke kant?", "options": []any{"Links", "Rechts"}, "recommended": 0}}})
	return fx
}

// Classification: contract. Red when the 🤖 Decision comes after the handoff or the status (the
// tick reads the handoff as the last turn, and a Decision must stand before anything it allows),
// when gate 4c still sets needs_session, or when the judge does not get the design questions.
func TestApplyDesignHeadlessOrder(t *testing.T) {
	jd := &fakeDesignJudge{v: dispatch.DesignVerdict{Answer: decision.AnswerHeadless, Reason: "uit de codebase"}}
	fx := designFixture(t, jd)

	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, "comment 8: 🤖 Besluit", "comment 8: "+marker4c, "comment 8: "+robotHO, "SetStatus PVTI_8 c1")
	want := dispatch.DesignInput{Repo: "o/r", Issue: 8, Title: "Issue 8", Body: "Body.", Questions: []string{"Welke kant?"}}
	if len(jd.ins) != 1 || !reflect.DeepEqual(jd.ins[0], want) {
		t.Errorf("judge inputs = %+v, want one %+v", jd.ins, want)
	}
	b := bodies(fx.srv, 8)
	if len(b) != 3 {
		t.Fatalf("bodies = %q", b)
	}
	checkHeadlessDecision(t, b[0])
	if !strings.Contains(b[2], "next: /superpowers:brainstorming") || !strings.Contains(b[2], "Welke kant?") {
		t.Errorf("handoff = %q", b[2])
	}
	if errOut != summary(1, 1, 1, 0, 0, 0, 0, 0, 0) {
		t.Errorf("errOut = %q", errOut)
	}
}

// checkHeadlessDecision checks that body is the agent's headless 🤖 Decision on point design for
// o/r#8, under the key the tick looks it up by.
func checkHeadlessDecision(t *testing.T, body string) {
	t.Helper()
	h, _ := protocol.ParseHeader(body)
	d, ok := decision.ParseComment(h)
	want := decision.Decision{Point: decision.PointDesign, Object: "issue:o/r#8", Answer: decision.AnswerHeadless, Decider: decision.KindAgent}
	if !ok || d != want || decision.Key(d.Point, d.Object) != "decision:design:issue:o/r#8" {
		t.Errorf("Decision = %+v (%v), want %+v", d, ok, want)
	}
}

// Classification: contract. Red when a judge that says human, fails, times out or answers
// something else lets the issue go headless, or when its opinion is not advice in the comment.
func TestApplyDesignFallback(t *testing.T) {
	for _, c := range []struct {
		name   string
		jd     *fakeDesignJudge
		advice string
	}{
		{"human", &fakeDesignJudge{v: dispatch.DesignVerdict{Answer: decision.AnswerHuman, Reason: "smaak nodig"}}, "smaak nodig"},
		{"error", &fakeDesignJudge{err: errors.New("claude down")}, dispatch.DesignJudgeUnavailable},
		{"timeout", &fakeDesignJudge{err: context.DeadlineExceeded}, dispatch.DesignJudgeUnavailable},
		{"unknown answer", &fakeDesignJudge{v: dispatch.DesignVerdict{Answer: "maybe"}}, dispatch.DesignJudgeUnavailable},
	} {
		t.Run(c.name, func(t *testing.T) {
			fx := designFixture(t, c.jd)
			if _, errOut, err := fx.run(triageOpts{}); err != nil {
				t.Fatalf("triage = %v\n%s", err, errOut)
			}
			assertWrites(t, fx.srv, "comment 8: "+marker4c, "labels 8: add [3-needs-session]")
			b := bodies(fx.srv, 8)
			if len(b) != 1 || !strings.Contains(b[0], protocol.Heading("triage_design_advice", "nl")+" "+c.advice) {
				t.Errorf("comment = %q, want the advice %q", b, c.advice)
			}
		})
	}
}

// Classification: contract. Red when an open blocker no longer keeps gate 4c from going headless,
// or when the judge is still asked for it (Review Focus 5): the outcome is today's.
func TestTriageDesignHeadlessKeepsBlockers(t *testing.T) {
	jd := &fakeDesignJudge{v: dispatch.DesignVerdict{Answer: decision.AnswerHeadless}}
	fx := designFixture(t, jd)
	fx.srv.BoardNodes = nil
	fx.onBoard(8, "t1", map[string]any{"blockedBy": map[string]any{"nodes": []any{map[string]any{
		"number": 5, "state": "OPEN", "repository": map[string]any{"nameWithOwner": "o/r"},
	}}}})

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	assertWrites(t, fx.srv, `comment 8: <!-- lighthouse: {"kind":"triage","version":1,"gate":"4c","blockers":[5],"label":"3-needs-session"} -->`,
		"labels 8: add [3-needs-session]")
	if len(jd.ins) != 0 {
		t.Errorf("judge asked %d times, want none", len(jd.ins))
	}
}

// Classification: contract. Red when forwardGate lets a headless gate 4c past an active blocker.
func TestForwardGateDesign(t *testing.T) {
	f := tri.Facts{Number: 17, Blockers: []forge.Blocker{{Repo: "o/r", Issue: 5, State: "OPEN", Status: "To do"}}}
	o := tri.Outcome{Row: tri.RowDesign, Comment: "c", Handoff: "h", Decision: "d"}
	g := &repoGather{repo: repoconfig.Repo{Slug: "o/r"}}
	if _, step, err := (&round{}).apply(context.Background(), g, f, o, tri.Target{Repo: "o/r"}); !errors.Is(err, errBlocked) || step != "blocked" {
		t.Errorf("apply = %q, %v; want step blocked, errBlocked", step, err)
	}
	o.Handoff = ""
	if err := forwardGate(f, o, tri.Target{Repo: "o/r"}); err != nil {
		t.Errorf("forwardGate on the needs_session gate 4c = %v, want nil", err)
	}
}

// Classification: contract. Red when triage asks the judge without the agent as decider ([decisions]
// absent, or unreadable), or in a dry run: the outcome stays today's.
func TestTriageDesignNoJudgeWithoutAgent(t *testing.T) {
	for _, c := range []struct {
		name string
		mod  func(*triageFix)
		opts triageOpts
	}{
		{"no decisions", func(fx *triageFix) { fx.env.Run = decisionsRunner() }, triageOpts{}},
		{"decisions unreadable", func(fx *triageFix) {
			fx.env.Run = func(context.Context, time.Duration, string, ...string) (string, int, error) {
				return "", 128, nil
			}
		}, triageOpts{}},
		{"dry run", func(*triageFix) {}, triageOpts{DryRun: true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			jd := &fakeDesignJudge{v: dispatch.DesignVerdict{Answer: decision.AnswerHeadless}}
			fx := designFixture(t, jd)
			c.mod(fx)
			if _, errOut, err := fx.run(c.opts); err != nil {
				t.Fatalf("triage = %v\n%s", err, errOut)
			}
			if len(jd.ins) != 0 {
				t.Errorf("judge asked %d times, want none", len(jd.ins))
			}
			if c.opts.DryRun {
				return
			}
			assertWrites(t, fx.srv, "comment 8: "+marker4c, "labels 8: add [3-needs-session]")
			if b := bodies(fx.srv, 8); len(b) != 1 || strings.Contains(b[0], protocol.Heading("triage_design_advice", "nl")) {
				t.Errorf("comment = %q, want today's without advice", b)
			}
		})
	}
}

// Classification: contract. Red when triage ignores the ceiling: once the issue had its started
// headless brainstorm run, no judge runs and the ceiling is the advice.
func TestTriageDesignCeiling(t *testing.T) {
	jd := &fakeDesignJudge{v: dispatch.DesignVerdict{Answer: decision.AnswerHeadless}}
	fx := designFixture(t, jd)
	db := openStore(t, fx.db)
	rec := decision.Decision{Point: decision.PointDesign, Object: "issue:o/r#8", Answer: decision.AnswerHeadless, Decider: decision.KindAgent}
	now := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	run, err := runs.Take(context.Background(), db, runs.Claim{Repo: "o/r", Issue: 8,
		SessionID: "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee", Mode: "start", Trigger: "handoff", TriggerKey: "decision:design:issue:o/r#8",
		Command: "/superpowers:brainstorming", Decision: rec.JSON(), Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if err := runs.Release(context.Background(), db, run.ID, runs.Done, "", now); err != nil {
		t.Fatal(err)
	}

	if _, errOut, err := fx.run(triageOpts{}); err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	if len(jd.ins) != 0 {
		t.Errorf("judge asked %d times, want none past the ceiling", len(jd.ins))
	}
	assertWrites(t, fx.srv, "comment 8: "+marker4c, "labels 8: add [3-needs-session]")
	if b := bodies(fx.srv, 8); len(b) != 1 || !strings.Contains(b[0], "Ceiling reached") {
		t.Errorf("comment = %q, want the ceiling as advice", b)
	}
}

// Classification: contract. Red when a headless gate 4c, which goes to Controller, does not count
// toward max_forwarded: with max_forwarded = 1 the round stops after the first one.
func TestTriageMaxForwardedCapsHeadlessDesign(t *testing.T) {
	jd := &fakeDesignJudge{v: dispatch.DesignVerdict{Answer: decision.AnswerHeadless}}
	fx := designFixtureWith(t, jd, withTriage("max_forwarded = 1\n"))
	fx.issue(9, "2-area:cli")
	fx.onBoard(9, "t1", nil)
	fx.judge.answers[9] = answerWith("#9 Poort 4c: brainstorming — richting open", 4, "c", map[string]any{
		"design_questions": []any{map[string]any{"question": "Welke kant?", "options": []any{"Links", "Rechts"}, "recommended": 0}}})

	_, errOut, err := fx.run(triageOpts{})
	if err != nil {
		t.Fatalf("triage = %v\n%s", err, errOut)
	}
	if c := fx.judge.called(); len(c) != 1 || len(jd.ins) != 1 {
		t.Errorf("judged %v, design judge %d times; want one issue each", c, len(jd.ins))
	}
	if !strings.HasSuffix(errOut, summary(2, 1, 1, 0, 0, 0, 0, 0, 0)) {
		t.Errorf("errOut = %q", errOut)
	}
}
