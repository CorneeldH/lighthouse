package questionstat

import (
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// kindQuestion is a rendered controller Question with header kind and the sub-questions qs.
func kindQuestion(kind string, qs ...protocol.Question) string {
	return protocol.RenderQuestion(protocol.QuestionMeta{Issue: 7, Session: "s", Kind: kind},
		protocol.QuestionFields{Phase: "p", Task: "t", Where: "w", What: "x", Questions: qs}, "en")
}

var (
	recAB = protocol.Question{Question: "One?", Options: []protocol.Option{{Text: "Alpha", Recommended: true}, {Text: "Beta"}}}
	noRec = protocol.Question{Question: "Two?", Options: []protocol.Option{{Text: "Up"}, {Text: "Down"}}}
)

// Red when the labels of an answered sub-question differ from the batch rules (letter, none,
// own_text), a sub-question the answer does not name is scored, or the id is not canonical.
func TestAnsweredScoresPerSubQuestion(t *testing.T) {
	body := kindQuestion("technical", recAB, noRec, protocol.Question{Question: "Three?", Options: []protocol.Option{{Text: "X"}, {Text: "Y"}}})
	kind, got := AnsweredScores(42, body, "1b, 2a")
	want := []ItemScore{
		{ItemID: ControllerItemID(42, 0), Recommendation: "a", Answer: "b"},
		{ItemID: ControllerItemID(42, 1), Recommendation: "none", Answer: "a"},
	}
	if kind != KindTechnical || !reflect.DeepEqual(got, want) {
		t.Errorf("AnsweredScores = %q %+v, want technical %+v", kind, got, want)
	}
	if _, own := AnsweredScores(42, kindQuestion("model", recAB), "neither, something else"); len(own) != 1 || own[0].Answer != "own_text" {
		t.Errorf("own text: %+v, want one own_text answer", own)
	}
}

// Red when a Question without a single valid kind in its header, or without an answer, gives
// scores: a header cannot tell the kind of each sub-question of a mixed Question.
func TestAnsweredScoresNeedKindAndAnswer(t *testing.T) {
	for name, tc := range map[string]struct{ body, answer string }{
		"no kind":     {kindQuestion("", recAB), "1a"},
		"mixed":       {kindQuestion("mixed", recAB), "1a"},
		"bogus kind":  {kindQuestion("weather", recAB), "1a"},
		"no answer":   {kindQuestion("technical", recAB), ""},
		"no question": {"Links.", "1a"},
	} {
		if kind, got := AnsweredScores(42, tc.body, tc.answer); len(got) != 0 {
			t.Errorf("%s: AnsweredScores = %q %+v, want none", name, kind, got)
		}
	}
}

// Red when the two records of an ItemScore lose the shared source, source_id, subject or
// annotator: dispatch and the batch must write the same row for the same sub-question.
func TestItemScoreRecords(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	got := ItemScore{ItemID: "c:42:0", Recommendation: "a", Answer: "b"}.Records("o/r", KindModel, now)
	mk := func(name, label string, a telemetry.AnnotatorKind) telemetry.ScoreRecord {
		return telemetry.ScoreRecord{
			Origin: telemetry.Origin{Source: ScoreSource, SourceID: ScoreSourceID("o/r", "c:42:0", name), RecordedAt: now},
			Repo:   "o/r", Name: name, Dimension: "model", Label: label,
			SubjectKind: telemetry.SubjectQuestion, SubjectID: "c:42:0", Annotator: a,
		}
	}
	want := []telemetry.ScoreRecord{
		mk("question.recommendation", "a", telemetry.AnnotatorAgent),
		mk("question.answer", "b", telemetry.AnnotatorHuman),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Records = %+v, want %+v", got, want)
	}
}
