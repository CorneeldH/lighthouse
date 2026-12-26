package questionstat

import (
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

func strp(s string) *string { return &s }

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
	if !reflect.DeepEqual(colour.Options, []string{"Red", "Blue"}) {
		t.Errorf("options = %v", colour.Options)
	}
	if !reflect.DeepEqual(colour.Recommended, []string{"Red"}) {
		t.Errorf("recommended = %v", colour.Recommended)
	}
	if colour.Answer == nil || *colour.Answer != "Blue" {
		t.Errorf("answer = %v, want Blue", colour.Answer)
	}
	shape := byQuestion(t, items, "Which shape?")
	if shape.Answer == nil || *shape.Answer != "Round" || !reflect.DeepEqual(shape.Recommended, []string{"Round"}) {
		t.Errorf("shape = %+v", shape)
	}
	if colour.ID == shape.ID || colour.ID == "" {
		t.Errorf("ids must be unique and set: %q %q", colour.ID, shape.ID)
	}
	if own := byQuestion(t, items, "Which size?"); own.Answer == nil || *own.Answer != "my own words" {
		t.Errorf("own text answer = %v", own.Answer)
	}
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
	if items[0].Source != SourceController || items[0].Question != "First?" ||
		!reflect.DeepEqual(items[0].Recommended, []string{"alpha"}) || items[0].Answer == nil || *items[0].Answer != "beta" {
		t.Errorf("item 0 = %+v", items[0])
	}
	if items[1].Answer == nil || *items[1].Answer != "two" {
		t.Errorf("item 1 answer = %v", items[1].Answer)
	}
	if items[2].Answer != nil {
		t.Errorf("a question followed by another question has no answer, got %q", *items[2].Answer)
	}
	if items[3].Answer == nil || *items[3].Answer != "one" {
		t.Errorf("item 3 answer = %v", items[3].Answer)
	}
	seen := map[string]bool{}
	for _, it := range items {
		if seen[it.ID] {
			t.Errorf("duplicate id %q", it.ID)
		}
		seen[it.ID] = true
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
