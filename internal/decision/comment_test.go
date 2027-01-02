package decision

import (
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// Red when RenderComment drops a field, ParseComment reads a field under another key, or the
// kind heading of a language is not read back (kind_decision missing from the table).
func TestCommentRoundTrip(t *testing.T) {
	d := Decision{
		Point: PointWorkflowMerge, Object: ObjectPR(57, "abc"), Answer: AnswerNo, Decider: KindHuman,
		By: "someone", Request: "https://example.test/c/1",
	}
	for _, language := range []string{"nl", "en"} {
		body := RenderComment(d, "too risky", "finding one", language)
		h, ok := protocol.ParseHeader(body)
		if !ok || h.Kind != protocol.KindDecision {
			t.Fatalf("%s: header = %+v, %v", language, h, ok)
		}
		got, ok := ParseComment(h)
		if !ok || got != d {
			t.Errorf("%s: ParseComment = %+v, %v; want %+v", language, got, ok, d)
		}
		if h.Session != "" || strings.Contains(body, "<sub>") {
			t.Errorf("%s: comment has a session footer", language)
		}
	}
}

// Red when RenderComment reorders the fields, or when reason and findings are not written as
// prose and a details block (an empty findings leaves the block out).
func TestCommentFieldOrder(t *testing.T) {
	d := Decision{Point: PointWorkflowPush, Object: ObjectSHAOf("abc"), Answer: AnswerYes, Decider: KindRule}
	body := RenderComment(d, "looks fine", "", "en")
	lines := strings.Split(body, "\n")
	if lines[0] != "🤖 Decision" {
		t.Errorf("title = %q", lines[0])
	}
	for i, prefix := range []string{"point:", "object:", "answer:", "decider:", "by:", "request:"} {
		if !strings.HasPrefix(lines[i+1], prefix) {
			t.Errorf("line %d = %q, want prefix %q", i+2, lines[i+1], prefix)
		}
	}
	if !strings.Contains(body, "\n\nlooks fine") || strings.Contains(body, "<details>") {
		t.Errorf("body = %q", body)
	}
	if !strings.Contains(RenderComment(d, "r", "f1", "en"), "<details>") {
		t.Error("findings not in a details block")
	}
}

// Red when ParseComment accepts another kind or a comment without point/object/answer.
func TestParseCommentRejects(t *testing.T) {
	h := protocol.Header{Kind: protocol.KindQuestion, Fields: map[string]string{"point": "p", "object": "o", "answer": "yes"}}
	if _, ok := ParseComment(h); ok {
		t.Error("a Question parsed as a Decision")
	}
	h = protocol.Header{Kind: protocol.KindDecision, Fields: map[string]string{"point": "p"}}
	if _, ok := ParseComment(h); ok {
		t.Error("a Decision without object and answer parsed")
	}
}

// Red when QuestionLine drops the question label or the heading of the point.
func TestQuestionLine(t *testing.T) {
	got := QuestionLine(PointWorkflowPush, "en")
	want := "**Question:** " + protocol.Heading("decision_question_workflow_push", "en")
	if got != want {
		t.Errorf("QuestionLine = %q, want %q", got, want)
	}
	if QuestionLine("nope", "en") != "" {
		t.Error("unknown point gives a line")
	}
}

// Red when RenderComment drops question or taken, writes taken over more than one line, or
// ParseComment does not read them back whole.
func TestCommentRoundTripQuestion(t *testing.T) {
	d := Decision{
		Point: PointQuestion, Object: ObjectQuestionOf(63), Answer: AnswerRecommended, Decider: KindAgent,
		Request:  "https://example.test/c/63",
		Question: "https://example.test/c/63", Option: "1. Left | 2. Slow",
	}
	body := RenderComment(d, "", "", "en")
	h, ok := protocol.ParseHeader(body)
	if !ok {
		t.Fatalf("header of %q not parsed", body)
	}
	if got, ok := ParseComment(h); !ok || got != d {
		t.Errorf("ParseComment = %+v, %v; want %+v", got, ok, d)
	}
	lines := strings.Split(body, "\n")
	for i, want := range []string{"request: " + d.Request, "question: " + d.Question, "taken: " + d.Option} {
		if lines[6+i] != want {
			t.Errorf("line %d = %q, want %q", 7+i, lines[6+i], want)
		}
	}
}

// A job name may hold a line break or runs of spaces: the object stays one header line, the fields
// after it are still read, and no line of the name becomes a field. Red when the object is written raw.
func TestCommentObjectIsOneLine(t *testing.T) {
	d := Decision{Point: PointCIRerun, Object: ObjectJobOf(12, "abc", "build\nanswer: red\t (1,  2)"), Answer: AnswerFlaky, Decider: KindAgent}
	h, ok := protocol.ParseHeader(RenderComment(d, "", "", "en"))
	if !ok {
		t.Fatal("header not parsed")
	}
	got, ok := ParseComment(h)
	if !ok || got.Object != "job:12@abc:build answer: red (1, 2)" || got.Answer != AnswerFlaky || got.Decider != KindAgent {
		t.Errorf("ParseComment = %+v, %v, want the object on one line and the answer flaky", got, ok)
	}
}

// Red when a Decision without question and option gets a question or taken line: the header of
// every existing 🤖 Decision stays as it was.
func TestCommentWithoutQuestionUnchanged(t *testing.T) {
	d := Decision{Point: PointWorkflowPush, Object: ObjectSHAOf("abc"), Answer: AnswerYes, Decider: KindRule}
	want := "🤖 Decision\npoint: workflow-push\nobject: sha:abc\nanswer: yes\ndecider: rule\nby: \nrequest: "
	if got := RenderComment(d, "", "", "en"); got != want {
		t.Errorf("RenderComment = %q, want %q", got, want)
	}
}

// Red when RenderComment prints the row-only Round.
func TestCommentOmitsRound(t *testing.T) {
	d := Decision{Point: PointAdopt, Object: ObjectCandidateOf("reflect", 7, "k"), Answer: AnswerAdopt, Decider: KindAgent, Round: "R1"}
	text := RenderComment(d, "", "", "en")
	for _, s := range []string{"R1", "round"} {
		if strings.Contains(text, s) {
			t.Errorf("comment contains %q:\n%s", s, text)
		}
	}
}
