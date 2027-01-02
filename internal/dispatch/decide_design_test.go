package dispatch

import (
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// designObject7 and designKey7 name issue 7 of o/r on the design point.
var (
	designObject7 = decision.ObjectIssueOf("o/r", 7)
	designKey7    = decision.Key(decision.PointDesign, designObject7)
)

// designInput is handoff-brainstorm (run 5 ended with Handoff 63, next /superpowers:brainstorming)
// with the design point decided as decider says ("" leaves [decisions] without it).
func designInput(t *testing.T, decider decision.DeciderKind) Input {
	t.Helper()
	in := loadInput(t, "handoff-brainstorm")
	if decider != "" {
		in.Repos[0].Deciders = map[string]decision.DeciderKind{decision.PointDesign: decider}
	}
	return in
}

// brainstormRow is a closed run of issue 7 that started a headless brainstorm on the agent's
// design decision.
func brainstormRow(id int64, session string) runs.Row {
	return runs.Row{ID: id, Issue: 7, SessionID: session, Mode: modeStart, Trigger: triggerHandoff,
		TriggerKey: designKey7, Command: cmdBrainstorm, Branch: "issue-7-bouw-de-keten", StartedAt: onDay(11, 30),
		Outcome: runs.Question, Decision: decision.Decision{Point: decision.PointDesign, Object: designObject7,
			Answer: decision.AnswerHeadless, Decider: decision.KindAgent}.JSON()}
}

// triageDecisionComment is the Besluit triage posts at gate 4c for issue 7 with answer, by author.
func triageDecisionComment(author, answer string) Comment {
	d := decision.Decision{Point: decision.PointDesign, Object: designObject7, Answer: answer, Decider: decision.KindAgent}
	return Comment{ID: 60, Author: author, CreatedAt: "2026-10-31T09:00:00Z",
		Body: decision.RenderComment(d, "", "", "nl")}
}

// Without [decisions.design], or with human, the brainstorm Handoff goes back as it always did.
// Red when the default no longer returns reason_needs_brainstorm without argument.
func TestVerdictBrainstormHumanDefault(t *testing.T) {
	t.Parallel()
	want := []Action{{Kind: KindReturn, Repo: "o/r", Issue: 7, Reason: "reason_needs_brainstorm", Language: "nl"}}
	for _, decider := range []decision.DeciderKind{"", decision.KindHuman} {
		t.Run(string(decider), func(t *testing.T) {
			if got := Decide(designInput(t, decider)); !reflect.DeepEqual(got, want) {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
		})
	}
}

// The agent as decider plans one design_decide under the design key of the issue: the start of the
// brainstorm command on the handoff's branch, with the handoff's rocket, no Decision (apply asks
// the judge). Red when it still returns, or takes the handoff key.
func TestVerdictBrainstormAgentHeadlessStartsRun(t *testing.T) {
	t.Parallel()
	a := only(t, Decide(designInput(t, decision.KindAgent)))
	want := Action{Kind: KindDesignDecide, Repo: "o/r", Issue: 7, Mode: modeStart, Trigger: triggerHandoff,
		TriggerKey: designKey7, Attempt: 1, Command: cmdBrainstorm,
		Prompt: cmdBrainstorm + " (issue #7, controller-run)", Branch: "issue-7-bouw-de-keten", CommentID: 63,
		Language: "nl", Decider: string(decision.KindAgent)}
	if !reflect.DeepEqual(a, want) {
		t.Errorf("got  %+v\nwant %+v", a, want)
	}
}

// After one headless brainstorm run of the issue a new brainstorm Handoff goes to the human: the
// design_decide carries the human Decision of the ceiling. Red when the ceiling counts nothing.
func TestDesignCeiling(t *testing.T) {
	t.Parallel()
	in := designInput(t, decision.KindAgent)
	addRows(&in, brainstormRow(4, "44444444-2222-4333-8444-555555555555"))
	item7(&in).Comments = append([]Comment{triageDecisionComment("lh-bot", decision.AnswerHeadless)}, item7(&in).Comments...)
	a := only(t, Decide(in))
	want := decision.Decision{Point: decision.PointDesign, Object: designObject7, Answer: decision.AnswerHuman,
		Decider: decision.KindAgent}
	if a.Kind != KindDesignDecide || a.Decision == nil || *a.Decision != want {
		t.Fatalf("got %+v, want a design_decide with the ceiling's human Decision", a)
	}
}

// A processless decision row with a headless record started no run and spends no ceiling.
func TestDesignCeilingCountsStartedRuns(t *testing.T) {
	t.Parallel()
	in := designInput(t, decision.KindAgent)
	row := brainstormRow(4, "")
	row.Command = cmdDecision
	addRows(&in, row)
	if a := only(t, Decide(in)); a.Kind != KindDesignDecide || a.Decision != nil {
		t.Errorf("got %+v, want a design_decide that asks the judge", a)
	}
}

// Unreadable [decisions] is human for the design point too. Red when the agent decides while the
// table cannot be read.
func TestDesignDecisionsErrFallsBack(t *testing.T) {
	t.Parallel()
	in := designInput(t, decision.KindAgent)
	in.Repos[0].DecisionsErr = "decisions: bad toml"
	a := only(t, Decide(in))
	if a.Kind != KindReturn || a.Reason != "reason_needs_brainstorm" {
		t.Errorf("got %+v, want the return of today", a)
	}
}

// The guards of a handoff hold for the agent's brainstorm too: an active blocker parks, the night
// waits, a bad branch goes back. Red when designDecide is planned before handoffGuards.
func TestDesignRespectsGuards(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		mutate func(*Input)
		kind   Kind
		reason string
	}{
		{"active blocker", func(in *Input) {
			item7(in).BlockedBy = []forge.Blocker{{Repo: "o/r", Issue: 3, State: "OPEN"}}
		}, KindPark, ""},
		{"night", func(in *Input) {
			in.Night = "22:00-06:00"
			item7(in).Comments[1].Body = strings.Replace(item7(in).Comments[1].Body, "when: now", "when: night", 1)
		}, KindDefer, "night"},
		{"bad branch", func(in *Input) {
			item7(in).Comments[1].Body = strings.Replace(item7(in).Comments[1].Body,
				"branch: issue-7-bouw-de-keten", "branch: -x", 1)
		}, KindReturn, "reason_bad_handoff"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := designInput(t, decision.KindAgent)
			c.mutate(&in)
			a := only(t, Decide(in))
			if a.Kind != c.kind || a.Reason != c.reason {
				t.Errorf("got %+v, want %s %q", a, c.kind, c.reason)
			}
		})
	}
}

// A headless Besluit triage posted at gate 4c, with no brainstorm run started yet, comes along as
// the design_decide's Decision: apply starts without a second judge. A Besluit of another login or
// with answer human does not count. Red when the tick ignores the triage decision.
func TestDesignTriageDecisionNoSecondJudge(t *testing.T) {
	t.Parallel()
	headless := decision.Decision{Point: decision.PointDesign, Object: designObject7, Answer: decision.AnswerHeadless,
		Decider: decision.KindAgent}
	later := triageDecisionComment("lh-bot", decision.AnswerHuman)
	later.ID, later.CreatedAt = 61, "2026-10-31T09:30:00Z"
	cases := []struct {
		name     string
		comments []Comment
		want     *decision.Decision
	}{
		{"own headless", []Comment{triageDecisionComment("lh-bot", decision.AnswerHeadless)}, &headless},
		{"stranger's headless", []Comment{triageDecisionComment("mallory", decision.AnswerHeadless)}, nil},
		{"own human", []Comment{triageDecisionComment("lh-bot", decision.AnswerHuman)}, nil},
		{"headless overruled by a later human", []Comment{triageDecisionComment("lh-bot", decision.AnswerHeadless), later}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := designInput(t, decision.KindAgent)
			item7(&in).Comments = append(c.comments, item7(&in).Comments...)
			a := only(t, Decide(in))
			if a.Kind != KindDesignDecide || !reflect.DeepEqual(a.Decision, c.want) {
				t.Errorf("got %+v (Decision %+v), want design_decide with %+v", a, a.Decision, c.want)
			}
		})
	}
}

// A paused or usage-closed brake holds the design_decide back like any start: it judges and starts.
func TestDesignHeldByBrake(t *testing.T) {
	t.Parallel()
	for _, b := range []*Brake{{Paused: true}, {UsageMeasured: false}} {
		in := designInput(t, decision.KindAgent)
		in.Brake = b
		for _, a := range Decide(in) {
			if a.Kind == KindDesignDecide {
				t.Errorf("brake %+v let %+v through", b, a)
			}
		}
	}
}

// A resume of the brainstorm run's session and a second attempt under its key keep the brainstorm
// instructions; another session does not. Red when the answer to its spec Question resumes it with
// plain run.md, which forbids brainstorming.
func TestBrainstormMarkedOnContinuation(t *testing.T) {
	t.Parallel()
	const brainSession = "44444444-2222-4333-8444-555555555555"
	c := issueCtx{repo: RepoInput{History: []runs.Row{brainstormRow(4, brainSession)}}, it: Item{Issue: 7}}
	ps := c.markBrainstorm([]planned{
		{Action: Action{Kind: KindResume, SessionID: brainSession}},
		{Action: Action{Kind: KindQuestionDecide, SessionID: brainSession}},
		{Action: Action{Kind: KindStart, TriggerKey: designKey7, Attempt: 2}},
		{Action: Action{Kind: KindResume, SessionID: "other"}},
		{Action: Action{Kind: KindStart, TriggerKey: "handoff:63"}},
	})
	var got []bool
	for _, p := range ps {
		got = append(got, p.Brainstorm)
	}
	if want := []bool{true, true, true, false, false}; !reflect.DeepEqual(got, want) {
		t.Errorf("Brainstorm %v, want %v", got, want)
	}
}

// Decide marks the second attempt of a brainstorm run whose start failed. Red when decideIssue
// leaves markBrainstorm out.
func TestBrainstormSecondAttemptMarked(t *testing.T) {
	t.Parallel()
	in := designInput(t, decision.KindAgent)
	row := brainstormRow(8, "44444444-2222-4333-8444-555555555555")
	row.Outcome, row.StartedAt = runs.StartFailed, onDay(11, 30)
	addRows(&in, row)
	a := only(t, Decide(in))
	if a.Kind != KindStart || a.Attempt != 2 || a.TriggerKey != designKey7 || !a.Brainstorm {
		t.Errorf("got %+v, want the second brainstorm attempt marked Brainstorm", a)
	}
}

// attempt2Row is the second attempt under the design key after a failed start: secondAttempt
// claims it without the design record.
func attempt2Row(id int64, session string) runs.Row {
	r := brainstormRow(id, session)
	r.Decision, r.Attempt = "", 2
	return r
}

// A resume of the session of a brainstorm's second attempt keeps the brainstorm instructions,
// although that row carries no design record. Red when markBrainstorm reads only the record.
func TestBrainstormAttempt2ResumeMarked(t *testing.T) {
	t.Parallel()
	const s2 = "55555555-2222-4333-8444-555555555555"
	c := issueCtx{repo: RepoInput{Snapshot: Snapshot{Repo: "o/r"}, History: []runs.Row{attempt2Row(9, s2)}}, it: Item{Issue: 7}}
	ps := c.markBrainstorm([]planned{{Action: Action{Kind: KindResume, SessionID: s2}}})
	if !ps[0].Brainstorm {
		t.Error("resume of the attempt-2 session not marked Brainstorm")
	}
}

// The ceiling counts started brainstorm runs: a failed start does not count, a second attempt
// without a record does, and two failed starts (the key spent) give back with their own prose.
func TestDesignCeilingStartedOnly(t *testing.T) {
	t.Parallel()
	failed := func(id int64) runs.Row {
		r := brainstormRow(id, "")
		r.Outcome = runs.StartFailed
		return r
	}
	cases := []struct {
		name  string
		rows  []runs.Row
		prose string // "" asks the judge
	}{
		{"one failed start", []runs.Row{failed(8)}, ""},
		{"two failed starts", []runs.Row{failed(8), failed(9)}, designStartsFailed},
		{"failed then started", []runs.Row{failed(8), attempt2Row(9, "s2")}, designCeilingReached},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := issueCtx{repo: RepoInput{Snapshot: Snapshot{Repo: "o/r"}, History: tc.rows}, it: Item{Issue: 7}}
			p, _ := c.designDecide(Action{Kind: KindStart}, &parsed{})
			switch {
			case tc.prose == "" && p.Decision != nil:
				t.Errorf("got Decision %+v, want the judge asked", p.Decision)
			case tc.prose != "" && (p.Decision == nil || p.Decision.Answer != decision.AnswerHuman || p.ReasonArg != tc.prose):
				t.Errorf("got %+v (Decision %+v), want human with prose %q", p.Action, p.Decision, tc.prose)
			}
		})
	}
}
