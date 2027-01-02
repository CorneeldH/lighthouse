package dispatch

import (
	"context"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/questionstat"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// questionScoreRow is one question score as the database holds it.
type questionScoreRow struct {
	Name, Subject, Label, Dimension, Source, SourceID, Annotator string
}

// questionScoreRows is every score on a question subject in h, in insert order.
func questionScoreRows(t *testing.T, h *harness) []questionScoreRow {
	t.Helper()
	rs, err := h.db.Query(`SELECT name, subject_id, label, dimension, source, source_id, annotator_kind
		FROM scores WHERE subject_kind = 'question' ORDER BY id`)
	if err != nil {
		t.Fatalf("query scores: %v", err)
	}
	defer func() { _ = rs.Close() }()
	var out []questionScoreRow
	for rs.Next() {
		var r questionScoreRow
		if err := rs.Scan(&r.Name, &r.Subject, &r.Label, &r.Dimension, &r.Source, &r.SourceID, &r.Annotator); err != nil {
			t.Fatalf("scan: %v", err)
		}
		out = append(out, r)
	}
	return out
}

// kindAnswerInput is the answer-resume fixture with its Vraag (63) rendered with header kind and
// one sub-question (Links recommended, Rechts), answered by answer (65); "" leaves no answer.
func kindAnswerInput(t *testing.T, kind, answer string) Input {
	t.Helper()
	in := decideFixtures(t)["answer-resume"].Input
	it := item7(&in)
	it.Comments[1].Body = protocol.RenderQuestion(
		protocol.QuestionMeta{Issue: 7, Session: "11111111-2222-4333-8444-555555555555", Kind: kind},
		protocol.QuestionFields{Phase: "p", Task: "t", Where: "w", What: "x", Questions: []protocol.Question{{
			Question: "Links of rechts?", Options: []protocol.Option{{Text: "Links", Recommended: true}, {Text: "Rechts"}},
		}}}, "nl")
	it.Comments = it.Comments[:3]
	if answer != "" {
		it.Comments = append(it.Comments, Comment{ID: 65, Author: "owner", Body: answer, CreatedAt: "2026-10-31T11:30:00Z"})
	}
	return in
}

// resumeOf is the one resume Decide plans for in.
func resumeOf(t *testing.T, in Input) Action {
	t.Helper()
	for _, a := range Decide(in) {
		if a.Kind == KindResume {
			return a
		}
	}
	t.Fatalf("no resume planned")
	return Action{}
}

// scoredResume is the apply fixture's resume carrying the Scores decide set on the answer.
func scoredResume(t *testing.T, kind, answer string) Action {
	t.Helper()
	a := resumeAction()
	a.Scores = resumeOf(t, kindAnswerInput(t, kind, answer)).Scores
	return a
}

// Decide stays pure: resumeAnswer only carries the kind and labels of the Vraag on the action.
// Red when resumeAnswer drops them, takes them from elsewhere than the header and the answer, or
// sets them for a Vraag without kind.
func TestResumeAnswerCarriesQuestionScores(t *testing.T) {
	t.Parallel()
	a := resumeOf(t, kindAnswerInput(t, "interaction", "b"))
	want := questionstat.ItemScore{ItemID: questionstat.ControllerItemID(63, 0), Recommendation: "a", Answer: "b"}
	if a.Scores == nil || a.Scores.Kind != questionstat.KindInteraction || len(a.Scores.Items) != 1 || a.Scores.Items[0] != want {
		t.Fatalf("Scores = %+v, want interaction with %+v", a.Scores, want)
	}
	if plain := resumeOf(t, decideFixtures(t)["answer-resume"].Input); plain.Scores != nil {
		t.Errorf("a Vraag without kind: Scores = %+v, want nil", plain.Scores)
	}
}

// A human answer to a Vraag with kind writes both scores on the claim of the resume: label of
// the recommendation and of the answer, dimension the kind of the header, the shared source and
// source_id of questionstat. Red when apply writes none, one, or another label, dimension,
// source, source_id, annotator or subject.
func TestQuestionScoreWrittenOnHumanAnswer(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.seed(t, 7, oldSession, "start:7", runs.Question)
	if _, err := Apply(context.Background(), h.env, []Action{scoredResume(t, "interaction", "b")}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	id := questionstat.ControllerItemID(63, 0)
	want := []questionScoreRow{
		{"question.recommendation", id, "a", "interaction", questionstat.ScoreSource, questionstat.ScoreSourceID(applyRepo, id, "question.recommendation"), "AGENT"},
		{"question.answer", id, "b", "interaction", questionstat.ScoreSource, questionstat.ScoreSourceID(applyRepo, id, "question.answer"), "HUMAN"},
	}
	got := questionScoreRows(t, h)
	if len(got) != len(want) {
		t.Fatalf("scores %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("score %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// A Vraag without kind in its header (every old Vraag) writes nothing; neither does a mixed one.
// Red when apply or decide scores a Question whose kind the header does not name.
func TestQuestionWithoutKindWritesNothing(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"", "mixed"} {
		h := newHarness(t)
		h.seed(t, 7, oldSession, "start:7", runs.Question)
		if _, err := Apply(context.Background(), h.env, []Action{scoredResume(t, kind, "b")}); err != nil {
			t.Fatalf("Apply: %v", err)
		}
		if got := questionScoreRows(t, h); len(got) != 0 {
			t.Errorf("kind %q: scores %+v, want none", kind, got)
		}
	}
}

// A second application of the same answer (a retry after a failed start) adds no rows. Red when
// the source_id is not stable per sub-question and score.
func TestQuestionScoreIdempotentOnReplay(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.seed(t, 7, oldSession, "start:7", runs.Question)
	a := scoredResume(t, "technical", "b")
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	rows := h.history(t)
	if err := runs.Release(context.Background(), h.db, rows[len(rows)-1].ID, runs.StartFailed, "x", applyNow); err != nil {
		t.Fatal(err)
	}
	a.Attempt = 2
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply retry: %v", err)
	}
	if got := questionScoreRows(t, h); len(got) != 2 {
		t.Errorf("scores after the retry %+v, want the two of the first application", got)
	}
}

// A score the database refuses (a label outside the registered ones) is one log line: the resume
// is claimed and spawned all the same. Red when apply returns the failure or logs nothing.
func TestQuestionScoreErrorNeverFailsAction(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.seed(t, 7, oldSession, "start:7", runs.Question)
	a := scoredResume(t, "technical", "b")
	a.Scores.Items[0].Answer = "maybe"
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v, want the action done", err)
	}
	if rows := h.history(t); !rows[len(rows)-1].Open || rows[len(rows)-1].TriggerKey != "answer:88" {
		t.Errorf("rows %+v, want the resume claimed and open", rows)
	}
	if got := questionScoreRows(t, h); len(got) != 0 {
		t.Errorf("scores %+v, want none", got)
	}
	if out := h.out.String(); !strings.Contains(out, "question scores not recorded") {
		t.Errorf("log %q, want a question scores not recorded line", out)
	}
}

// A Vraag with kind but no answer plans no resume and so no scores, and a resume without Scores
// (an answer handled outside resumeAnswer, such as the agent's own decision) writes nothing. Red
// when a score is written before the human answered, or without a human answer on the action.
func TestNoAnswerWritesNothing(t *testing.T) {
	t.Parallel()
	for _, a := range Decide(kindAnswerInput(t, "technical", "")) {
		if a.Scores != nil {
			t.Errorf("action %+v carries Scores without an answer", a)
		}
	}
	h := newHarness(t)
	h.seed(t, 7, oldSession, "start:7", runs.Question)
	if _, err := Apply(context.Background(), h.env, []Action{resumeAction()}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := questionScoreRows(t, h); len(got) != 0 {
		t.Errorf("a resume without Scores: scores %+v, want none", got)
	}
}
