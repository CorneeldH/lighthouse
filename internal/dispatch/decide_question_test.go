package dispatch

import (
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// questionKey63 is the decision key of the question point about Vraag 63.
var questionKey63 = decision.Key(decision.PointQuestion, decision.ObjectQuestionOf(63))

// judgeFields is one sub-question with exactly one recommended option: the floor holds.
func judgeFields() protocol.QuestionFields {
	return protocol.QuestionFields{Phase: "plan", Where: "README", What: "a side", Commands: []string{},
		Questions: []protocol.Question{{Question: "Left or right?", Options: []protocol.Option{
			{Text: "Left", Recommended: true}, {Text: "Right"}}}}}
}

// questionInput is answer-resume without its answers: run 5 (session5) closed as question on the
// Vraag 63 that f and meta render, with extra header lines after its first line, and the question
// point decided by agent. meta.Session "" renders a Vraag without a session.
func questionInput(t *testing.T, f protocol.QuestionFields, meta protocol.QuestionMeta, extraHeader string) Input {
	t.Helper()
	in := loadInput(t, "answer-resume")
	body := protocol.RenderQuestion(meta, f, "nl")
	if extraHeader != "" {
		top, rest, _ := strings.Cut(body, "\n")
		body = top + "\n" + extraHeader + "\n" + rest
	}
	it := item7(&in)
	it.Comments = it.Comments[:2]
	it.Comments[1].Body = body
	in.Repos[0].Deciders = map[string]decision.DeciderKind{decision.PointQuestion: decision.KindAgent}
	return in
}

func meta7() protocol.QuestionMeta {
	return protocol.QuestionMeta{Issue: 7, Title: "Bouw de keten", IssueURL: "https://github.com/o/r/issues/7", Session: session5}
}

// machineRow is a closed row of issue whose Decision is a recommended answer by agent on Vraag id.
func machineRow(id int64, issue int) runs.Row {
	obj := decision.ObjectQuestionOf(id)
	return runs.Row{ID: 100 + id, Issue: issue, SessionID: "99999999-2222-4333-8444-555555555555",
		TriggerKey: decision.Key(decision.PointQuestion, obj), Command: "/lighthouse-start-issue 7",
		StartedAt: onDay(9, 0), Outcome: runs.Done,
		Decision: decision.Decision{Point: decision.PointQuestion, Object: obj, Answer: decision.AnswerRecommended,
			Decider: decision.KindAgent}.JSON()}
}

func questionDecides(got []Action) (Action, bool) {
	for _, a := range got {
		if a.Kind == KindQuestionDecide {
			return a, true
		}
	}
	return Action{}, false
}

// An unanswered Vraag with a session, one recommended option and the agent as decider plans one
// question_decide for that Vraag, under the question decision key, with the session's run. Red
// when the rule is missing from next, or takes another comment, key or run.
func TestQuestionDecidePlansJudge(t *testing.T) {
	t.Parallel()
	a := only(t, Decide(questionInput(t, judgeFields(), meta7(), "")))
	if a.Kind != KindQuestionDecide || a.QuestionID != 63 || a.TriggerKey != questionKey63 ||
		a.SessionID != session5 || a.Command != "/lighthouse-start-issue 7" || a.Branch != "issue-7-bouw-de-keten" {
		t.Fatalf("got %+v, want question_decide on Vraag 63 under %s", a, questionKey63)
	}
	if len(a.Fields.Questions) != 1 || a.Fields.Questions[0].Question != "Left or right?" {
		t.Errorf("Fields %+v, want the parsed Vraag", a.Fields)
	}
}

// Every case keeps the judge away: no question_decide is planned. Red when the rule drops the
// guard the case names.
func TestQuestionDecideNotPlanned(t *testing.T) {
	t.Parallel()
	two := judgeFields()
	two.Questions[0].Options[1].Recommended = true
	none := judgeFields()
	none.Questions[0].Options[0].Recommended = false
	cmds := judgeFields()
	cmds.Commands = []string{"make test"}
	noSession := meta7()
	noSession.Session = ""
	hands := meta7()
	hands.Need = protocol.NeedDo
	reason := meta7()
	reason.Reason = "reason_x"
	for name, mutate := range map[string]func(*Input){
		"no decider": func(in *Input) { in.Repos[0].Deciders = nil },
		"human decider": func(in *Input) {
			in.Repos[0].Deciders = map[string]decision.DeciderKind{decision.PointQuestion: decision.KindHuman}
		},
		"no recommended":  func(in *Input) { *in = questionInput(t, none, meta7(), "") },
		"two recommended": func(in *Input) { *in = questionInput(t, two, meta7(), "") },
		"commands":        func(in *Input) { *in = questionInput(t, cmds, meta7(), "") },
		"need do":         func(in *Input) { *in = questionInput(t, judgeFields(), hands, "") },
		"reason":          func(in *Input) { *in = questionInput(t, judgeFields(), reason, "") },
		"no session":      func(in *Input) { *in = questionInput(t, judgeFields(), noSession, "") },
		"pusher":          func(in *Input) { *in = questionInput(t, judgeFields(), noSession, "sha: abc123") },
		"merge": func(in *Input) {
			*in = questionInput(t, judgeFields(), meta7(), "point: workflow-merge\npr: 12\nhead: abc123")
		},
		"decisions": func(in *Input) {
			*in = questionInput(t, judgeFields(), meta7(), "point: decisions-change\npr: 12\nhead: abc123")
		},
		"human answer": func(in *Input) {
			item7(in).Comments = append(item7(in).Comments, Comment{ID: 64, Author: "owner",
				CreatedAt: onDay(11, 30).Format(time.RFC3339), Body: "Links."})
		},
		"decisions down": func(in *Input) { in.Repos[0].DecisionsErr = "bad toml" },
		"no run of session": func(in *Input) {
			in.Repos[0].History[0].SessionID = "99999999-2222-4333-8444-555555555555"
		},
		"human decision row": func(in *Input) {
			in.Repos[0].History = append(in.Repos[0].History, runs.Row{ID: 6, Issue: 7, SessionID: session5,
				TriggerKey: questionKey63, Command: cmdDecision, StartedAt: onDay(11, 5), Outcome: runs.Done,
				Decision: decision.Decision{Point: decision.PointQuestion, Object: decision.ObjectQuestionOf(63),
					Answer: decision.AnswerHuman, Decider: decision.KindAgent}.JSON()})
		},
		"resume row": func(in *Input) {
			in.Repos[0].History = append(in.Repos[0].History, runs.Row{ID: 6, Issue: 7, SessionID: session5,
				TriggerKey: questionKey63, Command: "/lighthouse-start-issue 7", StartedAt: onDay(11, 5), Open: true})
		},
	} {
		in := questionInput(t, judgeFields(), meta7(), "")
		mutate(&in)
		if a, ok := questionDecides(Decide(in)); ok {
			t.Errorf("%s: got %+v, want no question_decide", name, a)
		}
	}
}

// The ceiling counts the machine answers of this issue only: ten of them send the eleventh Vraag
// to the human, nine let the tenth go to the judge, and ten of another issue count for nothing.
// Red when machineAnswers counts repo-wide, or the ceiling is off by one.
func TestQuestionDecideCeiling(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		own, other int
		want       bool
	}{
		"ten own":     {own: 10, want: false},
		"nine own":    {own: 9, want: true},
		"ten other":   {other: 10, want: true},
		"nine, other": {own: 9, other: 10, want: true},
	} {
		in := questionInput(t, judgeFields(), meta7(), "")
		for i := range tc.own {
			in.Repos[0].History = append([]runs.Row{machineRow(int64(i+1), 7)}, in.Repos[0].History...)
		}
		for i := range tc.other {
			in.Repos[0].History = append([]runs.Row{machineRow(int64(i+20), 8)}, in.Repos[0].History...)
		}
		if _, ok := questionDecides(Decide(in)); ok != tc.want {
			t.Errorf("%s: question_decide planned %v, want %v", name, ok, tc.want)
		}
	}
}

// machineAnswers counts only recommended answers by agent on the question point of the issue.
// Red when it counts a human verdict, another point, or another issue.
func TestMachineAnswers(t *testing.T) {
	t.Parallel()
	human := machineRow(2, 7)
	human.Decision = decision.Decision{Point: decision.PointQuestion, Object: "question:2",
		Answer: decision.AnswerHuman, Decider: decision.KindAgent}.JSON()
	push := machineRow(3, 7)
	push.Decision = decision.Decision{Point: decision.PointWorkflowPush, Object: "sha:abc",
		Answer: decision.AnswerRecommended, Decider: decision.KindAgent}.JSON()
	byHuman := machineRow(4, 7)
	byHuman.Decision = decision.Decision{Point: decision.PointQuestion, Object: "question:4",
		Answer: decision.AnswerRecommended, Decider: decision.KindHuman}.JSON()
	rows := []runs.Row{machineRow(1, 7), human, push, byHuman, machineRow(5, 8), {Issue: 7, Decision: runs.LegacyDecision}}
	if got := machineAnswers(rows, 7); got != 1 {
		t.Errorf("machineAnswers = %d, want 1", got)
	}
}

// recommendedAnswer gives one line per sub-question with its recommended option, and refuses a
// Vraag that misses the floor. Red when it accepts zero or two recommended options in any
// sub-question, commands, or need do.
func TestRecommendedAnswer(t *testing.T) {
	t.Parallel()
	f := judgeFields()
	f.Questions = append(f.Questions, protocol.Question{Question: "Fast or slow?", Options: []protocol.Option{
		{Text: "Fast"}, {Text: "Slow", Recommended: true}}})
	text, ok := recommendedAnswer(f)
	if want := "1. Left or right? → Left\n2. Fast or slow? → Slow"; !ok || text != want {
		t.Errorf("recommendedAnswer = %q, %v; want %q", text, ok, want)
	}
	second := f
	second.Questions = []protocol.Question{f.Questions[0], {Question: "Fast or slow?", Options: []protocol.Option{{Text: "Fast"}}}}
	cmds := judgeFields()
	cmds.Commands = []string{"make"}
	do := judgeFields()
	do.Need = "hands"
	for name, g := range map[string]protocol.QuestionFields{
		"second without recommended": second, "commands": cmds, "legacy hands": do, "no questions": {},
	} {
		if _, ok := recommendedAnswer(g); ok {
			t.Errorf("%s: recommendedAnswer ok, want the floor to refuse", name)
		}
	}
}

// The judge's action carries what its resume needs: the Vraag body as Prompt, and the place of the
// session's run (profile and node), as a resume of that session gets it. Red when the rule plans
// it unplaced or without the Vraag.
func TestQuestionDecidePlacedLikeResume(t *testing.T) {
	t.Parallel()
	in := questionInput(t, judgeFields(), meta7(), "")
	in.Repos[0].History[0].Profile, in.Repos[0].History[0].Node = "writing", "node-mac"
	a := only(t, Decide(in))
	if a.Kind != KindQuestionDecide || a.Profile != "writing" || a.Node != "node-mac" {
		t.Fatalf("got %+v, want question_decide on profile writing, node node-mac", a)
	}
	if a.Prompt != item7(&in).Comments[1].Body {
		t.Errorf("Prompt %q, want the Vraag body", a.Prompt)
	}
}

// A recommended verdict resumes a session, so the judge's action takes a slot like a resume: with
// every slot in use it defers and the judge is not asked. Red when the brake lets it pass
// uncounted.
func TestQuestionDecideCountsForTheBrake(t *testing.T) {
	t.Parallel()
	in := questionInput(t, judgeFields(), meta7(), "")
	in.Brake = openBrake()
	in.Brake.InUse = in.Brake.Slots
	got := Decide(in)
	if _, ok := questionDecides(got); ok {
		t.Fatalf("got %+v, want no question_decide with every slot in use", got)
	}
	if a := only(t, got); a.Kind != KindDefer || !strings.HasPrefix(a.Reason, "slots:") {
		t.Errorf("got %+v, want a slots defer", a)
	}
	in.Brake.InUse = 0
	if _, ok := questionDecides(Decide(in)); !ok {
		t.Error("no question_decide with a free slot")
	}
}
