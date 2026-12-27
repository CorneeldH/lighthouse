package dispatch

// This file writes the question scores of a human answer (#877): question.recommendation and
// question.answer per sub-question of the answered 🤖 Vraag, dimension its kind. Decide puts the
// labels on the resume (resumeAnswer); apply writes them after the claim, next to the answer
// event. The measurement is the only thing it does; it never decides and never fails an action.

import (
	"context"

	"github.com/CorneeldH/lighthouse/internal/questionstat"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// AnswerScores is the kind of an answered Vraag and the labels of its answered sub-questions.
type AnswerScores struct {
	Kind  questionstat.Kind        `json:"kind"`
	Items []questionstat.ItemScore `json:"items"`
}

// answerScores is the scores of the answer ans to Question q; nil when q's header names no
// single kind or ans names none of its sub-questions. Pure: it reads only the two comments.
func answerScores(q *parsed, ans Comment) *AnswerScores {
	kind, items := questionstat.AnsweredScores(q.Comment.ID, q.Comment.Body, ans.Body)
	if len(items) == 0 {
		return nil
	}
	return &AnswerScores{Kind: kind, Items: items}
}

// recordQuestionScores writes the scores a carries, once per sub-question and score: a second
// offering of the same source_id is no row. An error is a log line, never a failure.
func (ap applier) recordQuestionScores(ctx context.Context, a Action) {
	if a.Scores == nil {
		return
	}
	var recs []telemetry.ScoreRecord
	for _, s := range a.Scores.Items {
		recs = append(recs, s.Records(a.Repo, a.Scores.Kind, ap.env.Now())...)
	}
	if err := telemetry.RecordScores(ctx, ap.env.DB, recs); err != nil {
		ap.logf("%s#%d: question scores not recorded: %s", a.Repo, a.Issue, logLine(err.Error()))
	}
}
