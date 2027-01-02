package questionstat

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

func byQuestion(t *testing.T, items []Item, q string) Item {
	t.Helper()
	for _, it := range items {
		if it.Question == q {
			return it
		}
	}
	t.Fatalf("no item for question %q", q)
	return Item{}
}

func answerIs(t *testing.T, it Item, want string) {
	t.Helper()
	if it.Answer == nil || *it.Answer != want {
		t.Errorf("%q: answer = %v, want %q", it.Question, it.Answer, want)
	}
}

func TestReadTranscriptsPairsUseAndResult(t *testing.T) {
	items, err := ReadTranscripts("testdata/projects")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 5 {
		t.Fatalf("got %d items, want 5", len(items))
	}
	colour := byQuestion(t, items, "Which colour?")
	if colour.Source != SourceTranscript || colour.Kind != KindUnknown {
		t.Errorf("source/kind = %q/%q", colour.Source, colour.Kind)
	}
	if !reflect.DeepEqual(colour.Options, []string{"Red", "Blue"}) || !reflect.DeepEqual(colour.Recommended, []string{"Red"}) {
		t.Errorf("options/recommended = %v/%v", colour.Options, colour.Recommended)
	}
	shape := byQuestion(t, items, "Which shape?")
	if !reflect.DeepEqual(shape.Recommended, []string{"Round"}) || colour.ID == shape.ID || colour.ID == "" {
		t.Errorf("shape = %+v, colour id %q", shape, colour.ID)
	}
	answerIs(t, colour, "Blue")
	answerIs(t, shape, "Round")
	answerIs(t, byQuestion(t, items, "Which size?"), "my own words")
}

func TestReadTranscriptsSkipsBrokenLines(t *testing.T) {
	items, err := ReadTranscripts("testdata/projects")
	if err != nil {
		t.Fatal(err)
	}
	// The unparsable line and the tool_result without toolUseResult do not crash; the question
	// stays, without an answer.
	if mode := byQuestion(t, items, "Which mode?"); mode.Answer != nil {
		t.Errorf("answer = %q, want nil", *mode.Answer)
	}
}

func TestReadTranscriptsNoRecommendedLabel(t *testing.T) {
	items, err := ReadTranscripts("testdata/projects")
	if err != nil {
		t.Fatal(err)
	}
	if size := byQuestion(t, items, "Which size?"); len(size.Recommended) != 0 {
		t.Errorf("none marked: recommended = %v", size.Recommended)
	}
	// Two labels marked: no recommendation either.
	speed := byQuestion(t, items, "Which speed?")
	if len(speed.Recommended) != 0 {
		t.Errorf("two marked: recommended = %v", speed.Recommended)
	}
	if speed.Answer == nil || *speed.Answer != "Fast" {
		t.Errorf("answer = %v, want Fast", speed.Answer)
	}
}

func question(t *testing.T, id int64, body string) protocol.Comment {
	t.Helper()
	return protocol.Comment{ID: id, Body: body}
}

func renderQ(t *testing.T, qs []protocol.Question) string {
	t.Helper()
	return protocol.RenderQuestion(protocol.QuestionMeta{Issue: 1, Session: "s"},
		protocol.QuestionFields{Phase: "p", Task: "t", Where: "w", What: "x", Questions: qs}, "en")
}

func TestReadControllerQuestionsAnswerBelowQuestion(t *testing.T) {
	qs := []protocol.Question{
		{Question: "First?", Options: []protocol.Option{{Text: "alpha", Recommended: true}, {Text: "beta"}}},
		{Question: "Second?", Options: []protocol.Option{{Text: "one"}, {Text: "two", Recommended: true}}},
	}
	comments := []protocol.Comment{
		{ID: 1, Body: "some chatter"},
		question(t, 2, renderQ(t, qs)),
		{ID: 3, Body: "1b, 2b"},
		question(t, 4, renderQ(t, qs[:1])),
		question(t, 5, renderQ(t, qs[1:])),
		{ID: 6, Body: "one"},
	}
	items := ReadControllerQuestions(comments)
	if len(items) != 4 {
		t.Fatalf("got %d items, want 4: %+v", len(items), items)
	}
	if items[0].Source != SourceController || !reflect.DeepEqual(items[0].Recommended, []string{"alpha"}) {
		t.Errorf("item 0 = %+v", items[0])
	}
	answerIs(t, items[0], "beta")
	answerIs(t, items[1], "two")
	if items[2].Answer != nil {
		t.Errorf("a question followed by another question has no answer, got %q", *items[2].Answer)
	}
	answerIs(t, items[3], "one")
	ids := map[string]bool{}
	for _, it := range items {
		ids[it.ID] = true
	}
	if len(ids) != len(items) {
		t.Errorf("ids not unique: %v", ids)
	}
}

func TestParseAnswerForms(t *testing.T) {
	two := [][]string{{"alpha", "beta"}, {"one", "two"}}
	one := [][]string{{"alpha", "beta"}}
	opt := func(i int) Choice { return Choice{Kind: ChoiceOption, Index: i} }
	own := Choice{Kind: ChoiceOwnText}
	none := Choice{Kind: ChoiceNone}
	cases := []struct {
		name string
		text string
		opts [][]string
		want []Choice
	}{
		{"ui form", "1. First? → beta\n2. Second? → one", two, []Choice{opt(1), opt(0)}},
		{"ui form single", "1. First? → alpha", one, []Choice{opt(0)}},
		{"bare option text", "Beta", one, []Choice{opt(1)}},
		{"bare letter", "b", one, []Choice{opt(1)}},
		{"number letter", "1b", one, []Choice{opt(1)}},
		{"two number letters", "1b, 2a", two, []Choice{opt(1), opt(0)}},
		{"partial answer", "2a", two, []Choice{none, opt(0)}},
		{"free text", "let us do something else", one, []Choice{own}},
		{"letter out of range", "z", one, []Choice{own}},
		{"ui form unknown option", "1. First? → gamma", one, []Choice{own}},
		{"bare text with several sub-questions", "alpha", two, []Choice{own, own}},
		{"empty", "  ", one, []Choice{none}},
		{"letter with paren", "a) ja, want dat is het eenvoudigst", one, []Choice{opt(0)}},
		{"bold letter with paren", "**a)** ja, want dat is het eenvoudigst", one, []Choice{opt(0)}},
		{"letter with colon", "a: toelichting", one, []Choice{opt(0)}},
		{"numbered letter with explanation", "2b) want sneller", two, []Choice{none, opt(1)}},
		{"bundled answers with explanation", "1a) want eenvoudiger\n2b) want sneller", two, []Choice{opt(0), opt(1)}},
		{"one-letter word is no choice", "a lot of work", one, []Choice{own}},
		{"letter that is no option", "g) toch niet", one, []Choice{own}},
		{"letter without number on several sub-questions", "a) ja", two, []Choice{own, own}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ParseAnswer(c.text, c.opts)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("ParseAnswer(%q) = %v, want %v", c.text, got, c.want)
			}
		})
	}
}

func TestChatSampleDeterministic(t *testing.T) {
	var items []Item
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		items = append(items, Item{ID: id})
	}
	got := ChatSample(items, 3, 7)
	if len(got) != 3 || !reflect.DeepEqual(got, ChatSample(items, 3, 7)) {
		t.Fatalf("sample not stable: %v", got)
	}
	if all := ChatSample(items, 10, 7); len(all) != 6 {
		t.Errorf("n above len gives %d items, want 6", len(all))
	}
	if len(items) != 6 || items[0].ID != "a" {
		t.Errorf("input changed")
	}
}

func TestParseSampleFile(t *testing.T) {
	in := "# comment\n\nt:x:1\tagree\nc:5:0\tdisagree\n"
	got, err := ParseSampleFile(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"t:x:1": true, "c:5:0": false}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	for _, bad := range []string{"id only\n", "id\tmaybe\n", "a\tagree\na\tdisagree\n"} {
		if _, err := ParseSampleFile(strings.NewReader(bad)); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

func TestReadControllerQuestionsKeepsNumberingWithOptionlessSubQuestion(t *testing.T) {
	qs := []protocol.Question{
		{Question: "First?", Options: []protocol.Option{{Text: "alpha"}, {Text: "beta"}}},
		{Question: "Free one?"},
		{Question: "Third?", Options: []protocol.Option{{Text: "one"}, {Text: "two"}}},
	}
	for _, answer := range []string{"1a, 3b", "1. First? → alpha\n3. Third? → two"} {
		comments := []protocol.Comment{question(t, 1, renderQ(t, qs)), {ID: 2, Body: answer}}
		items := ReadControllerQuestions(comments)
		if len(items) != 2 {
			t.Fatalf("answer %q: got %d items, want 2", answer, len(items))
		}
		if items[0].Answer == nil || *items[0].Answer != "alpha" {
			t.Errorf("answer %q: first = %v, want alpha", answer, items[0].Answer)
		}
		if items[1].Question != "Third?" || items[1].Answer == nil || *items[1].Answer != "two" {
			t.Errorf("answer %q: third = %+v, want two", answer, items[1])
		}
	}
}

// Red when the id of a controller Item differs from ControllerItemID: other writers of a
// question score rely on it.
func TestControllerItemIDMatchesItems(t *testing.T) {
	qs := []protocol.Question{
		{Question: "A?", Options: []protocol.Option{{Text: "x"}}},
		{Question: "B?"},
		{Question: "C?", Options: []protocol.Option{{Text: "y"}}},
	}
	items := ReadControllerQuestions([]protocol.Comment{question(t, 42, renderQ(t, qs))})
	if len(items) != 2 || items[0].ID != ControllerItemID(42, 0) || items[1].ID != ControllerItemID(42, 2) {
		t.Errorf("ids = %+v", items)
	}
	if got := ScoreSourceID("o/r", "c:42:0", "question.answer"); got != "o/r:c:42:0:question.answer" {
		t.Errorf("ScoreSourceID = %q", got)
	}
}

func askLine(id, q string) string {
	return `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"` + id +
		`","name":"AskUserQuestion","input":{"questions":[{"question":"` + q + `","options":[{"label":"A"},{"label":"B"}]}]}}]}}` + "\n"
}

func TestReadTranscriptsKeepsFirstOccurrencePerToolUseID(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(root, "p", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// the same id twice in one file, and again in a resumed session file
	write("a.jsonl", askLine("toolu_X", "Q one?")+askLine("toolu_X", "Q one?")+askLine("toolu_Y", "Q two?"))
	write("b.jsonl", askLine("toolu_X", "Q one?")+askLine("toolu_Z", "Q three?"))
	items, err := ReadTranscripts(root)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	want := []string{"t:a:toolu_X:0", "t:a:toolu_Y:0", "t:b:toolu_Z:0"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
}

// Red when a root with glob syntax in its name (a CI TMPDIR such as `lh link\x`) finds no transcript.
func TestReadTranscriptsRootWithGlobSyntax(t *testing.T) {
	root := filepath.Join(t.TempDir(), `lh [link]\x*`)
	if err := os.MkdirAll(filepath.Join(root, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "p", "a.jsonl"), []byte(askLine("toolu_X", "Q?")), 0o600); err != nil {
		t.Fatal(err)
	}
	items, err := ReadTranscripts(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1", len(items))
	}
}

func TestMeasureAndDispatcherReadTheSameAnswer(t *testing.T) {
	body := renderQ(t, []protocol.Question{{Question: "Which?", Options: []protocol.Option{{Text: "alpha", Recommended: true}, {Text: "beta"}}}})
	body = "🤖 Vraag\nkind: technical\n\n" + body
	answer := "**a)** ja, want het is het eenvoudigst"
	items := ReadControllerQuestions([]protocol.Comment{{ID: 1, Body: body}, {ID: 2, Body: answer}})
	if len(items) != 1 || items[0].Answer == nil || *items[0].Answer != "alpha" {
		t.Fatalf("measure items = %+v, want answer alpha", items)
	}
	_, scores := AnsweredScores(1, body, answer)
	if len(scores) != 1 || scores[0].Answer != "a" {
		t.Errorf("dispatcher scores = %+v, want answer a", scores)
	}
}

func TestAgentAnswerIsSeparateAndNoHumanChoice(t *testing.T) {
	body := "🤖 Vraag\nkind: technical\n\n" + renderQ(t, []protocol.Question{{Question: "Which?", Options: []protocol.Option{{Text: "alpha", Recommended: true}, {Text: "beta"}}}})
	agent := "a) ja\n\n<sub>session 9d9a8198-e014-4550-879e-4b07882d71e9</sub>"
	items := ReadControllerQuestions([]protocol.Comment{{ID: 1, Body: body}, {ID: 2, Body: agent}})
	if len(items) != 1 || !items[0].ByAgent || items[0].Answer != nil {
		t.Fatalf("items = %+v, want ByAgent without human answer", items)
	}
	if got := outcomeOf(items[0]); got != OutcomeAgentAnswer {
		t.Errorf("outcome = %q, want agent_answer", got)
	}
	if _, scores := AnsweredScores(1, body, agent); len(scores) != 0 {
		t.Errorf("agent answer gave scores %+v", scores)
	}
	r := Aggregate(items, nil, nil)
	kr := r.Kinds[KindUnknown]
	if kr.Counts[OutcomeAgentAnswer] != 1 || kr.Total() != 0 || kr.Agreed != 0 {
		t.Errorf("report = %+v, want agent_answer=1, total 0", kr)
	}
}
