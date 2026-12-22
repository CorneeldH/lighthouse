package dispatch

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// applyDecision is the last part of apply's dispatch on a.Kind: the actions of the decisions-change
// point.
func (ap applier) applyDecision(ctx context.Context, a Action) error {
	switch a.Kind {
	case KindDecisionQuestion:
		return ap.decisionQuestion(ctx, a)
	}
	return fmt.Errorf("unknown action kind %q", a.Kind)
}

// decisionQuestion records the asked decision on run a.RunID, posts the decisions-change Question
// and closes the run as question with a.ReasonArg as its reason, by which the answer finds it. A
// run another process closed already gets no Question. A failed post leaves the run open, so the
// next tick asks again.
func (ap applier) decisionQuestion(ctx context.Context, a Action) error {
	if a.Decision == nil {
		return fmt.Errorf("%s: decision question without a decision", subject(a))
	}
	err := runs.SetDecision(ctx, ap.env.DB, a.RunID, rowJSON(a.Decision))
	if errors.Is(err, runs.ErrNotOpen) {
		ap.logf("run %d: already closed: no decisions Question", a.RunID)
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, renderDecisionsQuestion(a)); err != nil {
		return fmt.Errorf("post: %w", err)
	}
	if err := ap.release(ctx, a); err != nil {
		return err
	}
	return ap.closeRun(ctx, a.RunID, runs.Question, a.ReasonArg)
}

// renderDecisionsQuestion is the 🤖 Question about decisions-change for PR a.PR on a.HeadSHA, a
// hands question (need: do): point, pr and head in the header, no sha and no session footer, so an
// answer resumes no session. The fixed question of the point and the answer hint follow, then the
// PR's link.
func renderDecisionsQuestion(a Action) string {
	h := func(key string) string { return protocol.Heading(key, a.Language) }
	lines := []string{
		protocol.Robot + " " + h("kind_question"),
		"need: " + protocol.NeedDo,
		"point: " + decision.PointDecisionsChange,
		"pr: " + strconv.Itoa(a.PR),
		"head: " + strings.Join(strings.Fields(a.HeadSHA), ""), "",
		decision.QuestionLine(decision.PointDecisionsChange, a.Language), "",
		h("decision_answer_hint"),
	}
	if a.PRURL != "" {
		lines = append(lines, "", a.PRURL)
	}
	return strings.Join(lines, "\n")
}
