package protocol

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

type questionCase struct {
	Name     string          `json:"name"`
	Meta     QuestionMeta    `json:"meta"`
	Fields   QuestionFields  `json:"fields"`
	Language string          `json:"language"`
	Body     string          `json:"body"`
	Parsed   *QuestionFields `json:"parsed"`
}

// twin of test_question_shared_fixture: the fixture is the one pack/core/lib/protocol.py rendered
// and parsed before it was removed.
func TestQuestionSharedFixture(t *testing.T) {
	raw, err := os.ReadFile("../../tests/pack/fixtures/protocol/questions.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []questionCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("fixture has no cases")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			if got := RenderQuestion(c.Meta, c.Fields, c.Language); got != c.Body {
				t.Fatalf("RenderQuestion =\n%s\nwant\n%s", got, c.Body)
			}
			want := c.Fields
			if c.Parsed != nil {
				want = *c.Parsed
			}
			if got := CleanFields(c.Fields); !reflect.DeepEqual(got, CleanFields(want)) {
				t.Errorf("CleanFields = %+v, want %+v", got, want)
			}
			got, ok := ParseQuestion(c.Body)
			if !ok {
				t.Fatal("ParseQuestion found no question")
			}
			if !reflect.DeepEqual(got, CleanFields(want)) {
				t.Errorf("ParseQuestion = %+v, want %+v", got, want)
			}
		})
	}
}

func TestParseQuestionNotAQuestion(t *testing.T) {
	for _, body := range []string{"", "plain", "🤖 Handoff\nissue: #1", "🤖 Klaar"} {
		if got, ok := ParseQuestion(body); ok {
			t.Errorf("ParseQuestion(%q) = %+v, want false", body, got)
		}
	}
}

// A command that looks like an option or holds backticks must come back literally.
func TestParseQuestionKeepsCommandsLiteral(t *testing.T) {
	f := QuestionFields{
		Phase: "plan", Where: "w", What: "x",
		Commands:  []string{"- **a)** not an option", "echo ````x````"},
		Questions: []Question{{Question: "q?", Options: []Option{{Text: "o"}}}},
	}
	got, ok := ParseQuestion(RenderQuestion(QuestionMeta{Issue: 1, Session: "s"}, f, "en"))
	if !ok || !reflect.DeepEqual(got, CleanFields(f)) {
		t.Fatalf("round trip = %+v (%v), want %+v", got, ok, CleanFields(f))
	}
}

func TestAnswerPromptDropsFooterAndClose(t *testing.T) {
	for _, language := range []string{"nl", "en"} {
		meta := QuestionMeta{Issue: 3, Title: "T", IssueURL: "u", Session: "s", Worktree: "w"}
		fields := QuestionFields{Phase: "plan", Where: "here", What: "there", Questions: []Question{
			{Question: "one?", Options: []Option{{Text: "x", Recommended: true}}},
			{Question: "two?", Options: []Option{{Text: "y"}}},
		}}
		posted := RenderQuestion(meta, fields, language)
		got := AnswerPrompt(posted, "  1a, 2a \n", "u")
		if strings.Contains(got, "<sub>") {
			t.Errorf("%s: footer left in %q", language, got)
		}
		for _, drop := range append(Variants("question_close"), Variants("question_bundle_hint")...) {
			if strings.Contains(got, drop) {
				t.Errorf("%s: %q left in %q", language, drop, got)
			}
		}
		for _, keep := range []string{"**" + Heading("question_label", language) + " 1:** one?", "- **1a)** x"} {
			if !strings.Contains(got, keep) {
				t.Errorf("%s: %q missing from %q", language, keep, got)
			}
		}
		if !strings.HasSuffix(got, "\n\nThe user's answer:\n\n1a, 2a") {
			t.Errorf("%s: answer not literal at the end: %q", language, got)
		}
		if !strings.HasPrefix(got, "Your question stands on the issue like this; the controller added the option letters:\n\n"+Robot) {
			t.Errorf("%s: prefix wrong: %q", language, got)
		}
	}
}

// The block runs to the LAST close line: a close line quoted in free text does not cut it short.
func TestParseQuestionRunsToLastClose(t *testing.T) {
	f := QuestionFields{Phase: "p", Where: "w", What: "before\n" + Heading("question_close", "en") + "\nafter",
		Questions: []Question{{Question: "q?", Options: []Option{{Text: "o"}}}}}
	got, ok := ParseQuestion(RenderQuestion(QuestionMeta{Issue: 1, Session: "s"}, f, "en"))
	if !ok || !reflect.DeepEqual(got, CleanFields(f)) || got.Questions[0].Question != "q?" {
		t.Fatalf("got %+v (%v), want %+v", got, ok, CleanFields(f))
	}
}

func TestRenderQuestionLimits(t *testing.T) {
	var f QuestionFields
	for i := 0; i < MaxQuestions+1; i++ {
		q := Question{Question: "q?"}
		for j := 0; j < len(Letters)+1; j++ {
			q.Options = append(q.Options, Option{Text: "o"})
		}
		f.Questions = append(f.Questions, q)
	}
	body := RenderQuestion(QuestionMeta{Issue: 1, Session: "s"}, f, "en")
	if strings.Contains(body, "5:**") || strings.Contains(body, "1g)") {
		t.Errorf("limits not applied:\n%s", body)
	}
	got, _ := ParseQuestion(body)
	if len(got.Questions) != MaxQuestions || len(got.Questions[0].Options) != len(Letters) {
		t.Errorf("parsed %d questions, %d options", len(got.Questions), len(got.Questions[0].Options))
	}
}

// A short answer stays literal; one of 140.000 characters (the journalctl paste of #427) goes in as
// its begin plus a pointer to the comment, and the prompt stays under PromptLimit.
func TestAnswerPromptTooLargeAnswerPointsToComment(t *testing.T) {
	posted := RenderQuestion(QuestionMeta{Issue: 3, Session: "s"}, QuestionFields{Phase: "p", Where: "w", What: "x",
		Questions: []Question{{Question: "q?", Options: []Option{{Text: "o"}}}}}, "en")
	const ref = "https://github.com/o/r/issues/3#issuecomment-1"

	if got := AnswerPrompt(posted, "1a", ref); !strings.HasSuffix(got, "\n\n1a") || strings.Contains(got, ref) {
		t.Errorf("short answer not literal: %q", got)
	}

	big := strings.Repeat("é journal line\n", 10000) // 140.000 characters, more bytes
	got := AnswerPrompt(posted, big, ref)
	if len(got) > PromptLimit {
		t.Errorf("prompt is %d bytes, over %d", len(got), PromptLimit)
	}
	if !strings.Contains(got, ref) || !strings.Contains(got, "é journal line") {
		t.Errorf("pointer or begin of the answer missing: %q", got[len(got)-300:])
	}
	if !utf8.ValidString(got) {
		t.Error("prompt is not valid UTF-8: a rune was cut")
	}
	if strings.Contains(got, strings.Repeat("é journal line\n", 500)) {
		t.Error("answer not cut")
	}
}

func TestQuestionNeedRoundTrip(t *testing.T) {
	meta := QuestionMeta{
		Issue: 7, Title: "T", IssueURL: "https://x/7", Session: "3f2b8c1e-5d4a-4e7b-9c10-0a1b2c3d4e5f",
		Worktree: "/w", Need: NeedDo, Reason: "reason_permission", Restart: "handoff:42",
	}
	fields := QuestionFields{Phase: "p", Where: "w", What: "x", Questions: []Question{
		{Question: "Q", Options: []Option{{Text: "A", Recommended: true}, {Text: "B"}}},
	}}
	got, ok := ParseQuestion(RenderQuestion(meta, fields, "en"))
	if !ok {
		t.Fatal("not a question")
	}
	if got.Need != "do" || got.Reason != "reason_permission" || got.Restart != "handoff:42" {
		t.Errorf("need/reason/restart = %q/%q/%q", got.Need, got.Reason, got.Restart)
	}
	if NeedOf(got) != NeedDo {
		t.Errorf("NeedOf = %q, want do", NeedOf(got))
	}
}

func TestQuestionWithoutNeedIsMind(t *testing.T) {
	meta := QuestionMeta{Issue: 7, Title: "T", IssueURL: "https://x/7", Session: "3f2b8c1e-5d4a-4e7b-9c10-0a1b2c3d4e5f", Worktree: "/w"}
	fields := QuestionFields{Phase: "p", Where: "w", What: "x", Questions: []Question{
		{Question: "Q", Options: []Option{{Text: "A", Recommended: true}, {Text: "B"}}},
	}}
	body := RenderQuestion(meta, fields, "en")
	if strings.Contains(body, "need:") || strings.Contains(body, "reason:") || strings.Contains(body, "restart:") {
		t.Errorf("unset fields rendered:\n%s", body)
	}
	got, _ := ParseQuestion(body)
	if NeedOf(got) != NeedDecide {
		t.Errorf("NeedOf = %q, want decide", NeedOf(got))
	}
	meta.Need = NeedDecide
	if RenderQuestion(meta, fields, "en") != body {
		t.Error("an explicit decide must render like none")
	}
	for _, v := range []string{"", "foo"} {
		if NeedOf(QuestionFields{Need: v}) != NeedDecide {
			t.Errorf("NeedOf(%q) is not decide", v)
		}
	}
}

// A question without a session (a hands question that restarts by key) has no session footer:
// the header, not a footer, makes it the controller's, and decide tells it from a run's question.
func TestQuestionWithoutSessionHasNoFooter(t *testing.T) {
	meta := QuestionMeta{Issue: 7, Title: "T", IssueURL: "https://x/7", Need: NeedDo, Reason: "reason_pusher_off", Restart: "push:63"}
	fields := QuestionFields{Phase: "p", Where: "w", What: "x", Questions: []Question{
		{Question: "Q", Options: []Option{{Text: "A", Recommended: true}, {Text: "B"}}},
	}}
	body := RenderQuestion(meta, fields, "en")
	if strings.Contains(body, "<sub>") {
		t.Errorf("footer rendered without a session:\n%s", body)
	}
	h, ok := ParseHeader(body)
	if !ok || h.Session != "" || h.Fields["restart"] != "push:63" {
		t.Errorf("header = %+v ok %v, want no session and restart push:63", h, ok)
	}
}

// An old Question on the forge keeps its meaning: need: mind reads as decide, need: hands as do.
// A parser that passes the old value through, or maps it the wrong way, turns a case red.
func TestParseQuestionLegacyNeed(t *testing.T) {
	for _, c := range []struct{ need, want string }{
		{"mind", NeedDecide}, {"hands", NeedDo}, {"decide", NeedDecide}, {"do", NeedDo}, {"", NeedDecide}, {"foo", NeedDecide},
	} {
		body := "🤖 Question · #7 T ([link](https://x/7)) · phase p\nneed: " + c.need + "\n\n**Where:** w\n\n**What:** x\n\n" +
			"**Question 1:** Q\n- a) A (recommended)\n- b) B"
		got, ok := ParseQuestion(body)
		if !ok {
			t.Fatalf("need %q: not a question", c.need)
		}
		if NeedOf(got) != c.want {
			t.Errorf("need %q: NeedOf = %q, want %q", c.need, NeedOf(got), c.want)
		}
		if got.Need == "mind" || got.Need == "hands" {
			t.Errorf("need %q: parsed Need = %q, an old value passed through", c.need, got.Need)
		}
	}
}

// Render writes only the new value: do as need: do, decide and an empty need nothing.
func TestRenderQuestionNeed(t *testing.T) {
	meta := QuestionMeta{Issue: 7, Title: "T", IssueURL: "https://x/7", Session: "3f2b8c1e-5d4a-4e7b-9c10-0a1b2c3d4e5f", Worktree: "/w"}
	fields := QuestionFields{Phase: "p", Where: "w", What: "x", Questions: []Question{
		{Question: "Q", Options: []Option{{Text: "A", Recommended: true}, {Text: "B"}}},
	}}
	meta.Need = NeedDo
	if body := RenderQuestion(meta, fields, "en"); !strings.Contains(body, "\nneed: do\n") {
		t.Errorf("do: no need: do line\n%s", body)
	}
	for _, need := range []string{NeedDecide, ""} {
		meta.Need = need
		if body := RenderQuestion(meta, fields, "en"); strings.Contains(body, "need:") {
			t.Errorf("need %q rendered a need line\n%s", need, body)
		}
	}
}

// Red when the agent's resume prompt keeps the footer or the human's answer label, drops the
// question, or does not name the 🤖 Decision of the agent as the answer with the adopted options.
func TestAgentAnswerPromptNamesTheDecision(t *testing.T) {
	meta := QuestionMeta{Issue: 3, Title: "T", IssueURL: "u", Session: "s", Worktree: "w"}
	fields := QuestionFields{Phase: "plan", Where: "here", What: "there", Questions: []Question{
		{Question: "one?", Options: []Option{{Text: "x", Recommended: true}, {Text: "y"}}},
	}}
	posted := RenderQuestion(meta, fields, "nl")
	got := AgentAnswerPrompt(posted, "1. one? → x")
	wantEnd := "\n\nNo human answered it. The controller's agent adopted the recommended option of every " +
		"sub-question, in a 🤖 Decision on the issue (answer: recommended). That Decision is your answer:\n\n1. one? → x"
	if !strings.HasPrefix(got, "Your question stands on the issue like this") || !strings.HasSuffix(got, wantEnd) {
		t.Errorf("AgentAnswerPrompt = %q, want the posted question and then %q", got, wantEnd)
	}
	if !strings.Contains(got, "- **a)** x") {
		t.Errorf("question missing from %q", got)
	}
	if strings.Contains(got, "<sub>") || strings.Contains(got, "The user's answer:") {
		t.Errorf("footer or human label left in %q", got)
	}
}

func answerFields() QuestionFields {
	return QuestionFields{Questions: []Question{
		{Question: "Which db?", Options: []Option{{Text: "sqlite"}, {Text: "postgres"}}},
		{Question: "Ship it?", Options: []Option{{Text: "yes"}, {Text: "no"}}},
	}}
}

func TestRenderAnswerFixed(t *testing.T) {
	got, err := RenderAnswer(answerFields(), []int{0, 1}, "")
	if err != nil {
		t.Fatal(err)
	}
	want := "1. Which db? → sqlite\n2. Ship it? → no"
	if got != want {
		t.Fatalf("RenderAnswer = %q, want %q", got, want)
	}
}

// Classification: logic. Red when a single sub-question is answered in the numbered form, which
// tick does not read as the option of a hands Question ("geef terug" would count as done).
func TestRenderAnswerSingleIsBareOption(t *testing.T) {
	f := QuestionFields{Questions: []Question{{Question: "Pusher aan?", Options: []Option{{Text: "gedaan"}, {Text: "geef terug"}}}}}
	got, err := RenderAnswer(f, []int{1}, "")
	if err != nil || got != "geef terug" {
		t.Fatalf("RenderAnswer = %q, %v; want %q", got, err, "geef terug")
	}
}

func TestRenderAnswerRejects(t *testing.T) {
	noOptions := QuestionFields{Questions: []Question{{Question: "Why?"}}}
	cases := map[string]struct {
		f      QuestionFields
		choice []int
		free   string
	}{
		"choice too high": {answerFields(), []int{0, 2}, ""},
		"choice negative": {answerFields(), []int{-1, 0}, ""},
		"too few choices": {answerFields(), []int{0}, ""},
		"empty free":      {noOptions, nil, "  "},
		"robot free":      {noOptions, nil, Robot + " Decision"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got, err := RenderAnswer(c.f, c.choice, c.free); err == nil {
				t.Fatalf("RenderAnswer = %q, want an error", got)
			}
		})
	}
}

func TestRenderAnswerFree(t *testing.T) {
	f := QuestionFields{Questions: []Question{{Question: "Continue?"}}}
	got, err := RenderAnswer(f, nil, "ja, door")
	if err != nil || got != "ja, door" {
		t.Fatalf("RenderAnswer = %q, %v; want %q", got, err, "ja, door")
	}
}

// questionHeader is a 🤖 Question header with the given session and fields.
func questionHeader(session string, fields map[string]string) Header {
	return Header{Kind: KindQuestion, Session: session, Fields: fields}
}

// onPoint is the fields of a Question on point about PR 1 on head abc, plus extra.
func onPoint(point string, extra map[string]string) map[string]string {
	f := map[string]string{"point": point, "pr": "1", "head": "abc"}
	for k, v := range extra {
		f[k] = v
	}
	return f
}

func TestGrantsRights(t *testing.T) {
	sha := map[string]string{"sha": "abc"}
	cases := map[string]struct {
		h    Header
		want bool
	}{
		"pusher sha no session": {questionHeader("", sha), true},
		"merge point":           {questionHeader("", onPoint(PointWorkflowMerge, nil)), true},
		"decisions point":       {questionHeader("", onPoint(PointDecisionsChange, nil)), true},
		"ci-rerun point":        {questionHeader("", onPoint(PointCIRerun, map[string]string{"job": "build"})), false},
		"plain session":         {questionHeader("s1", nil), false},
		"sha with session":      {questionHeader("s1", sha), false},
		"merge without pr":      {questionHeader("", map[string]string{"point": PointWorkflowMerge}), false},
		"not a question":        {Header{Kind: KindDecision, Fields: sha}, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := GrantsRights(c.h); got != c.want {
				t.Fatalf("GrantsRights = %v, want %v", got, c.want)
			}
		})
	}
}

func TestIsPointQuestion(t *testing.T) {
	cases := map[string]struct {
		fields map[string]string
		want   bool
	}{
		"merge":                {onPoint(PointWorkflowMerge, nil), true},
		"decisions":            {onPoint(PointDecisionsChange, nil), true},
		"ci-rerun with job":    {onPoint(PointCIRerun, map[string]string{"job": "build"}), true},
		"ci-rerun without job": {onPoint(PointCIRerun, nil), false},
		"pusher":               {map[string]string{"sha": "abc"}, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := IsPointQuestion(questionHeader("", c.fields)); got != c.want {
				t.Fatalf("IsPointQuestion = %v, want %v", got, c.want)
			}
		})
	}
}

func TestQuestionKindRoundTrip(t *testing.T) {
	meta := QuestionMeta{Issue: 7, Title: "T", IssueURL: "https://x/7", Session: "3f2b8c1e-5d4a-4e7b-9c10-0a1b2c3d4e5f", Worktree: "/w"}
	fields := QuestionFields{Phase: "p", Where: "w", What: "x", Questions: []Question{
		{Question: "Q", Options: []Option{{Text: "A", Recommended: true}, {Text: "B"}}},
	}}
	plain := RenderQuestion(meta, fields, "en")
	if strings.Contains(plain, "kind:") {
		t.Errorf("an empty kind rendered:\n%s", plain)
	}
	if got, _ := ParseQuestion(plain); got.Kind != "" {
		t.Errorf("Kind = %q, want empty", got.Kind)
	}
	for _, kind := range []string{"technical", "interaction", "model", "mixed"} {
		meta.Kind = kind
		body := RenderQuestion(meta, fields, "en")
		if !strings.Contains(body, "\nkind: "+kind+"\n") {
			t.Errorf("%s: header lacks the kind line:\n%s", kind, body)
		}
		got, ok := ParseQuestion(body)
		if !ok || got.Kind != kind {
			t.Errorf("%s: parsed Kind = %q (ok %v)", kind, got.Kind, ok)
		}
	}
}
