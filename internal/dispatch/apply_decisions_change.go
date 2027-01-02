package dispatch

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// applyDecision is the last part of apply's dispatch on a.Kind: the actions of the decisions-change,
// merge and ci-rerun points and the judges of the question, resume, permission, adopt and design
// points; then the actions of merge-auto (applyAutoPR).
func (ap applier) applyDecision(ctx context.Context, a Action, res *Result) error {
	switch a.Kind {
	case KindQuestionDecide:
		return ap.questionDecide(ctx, a, res)
	case KindResumeDecide:
		return ap.resumeDecide(ctx, a, res)
	case KindPermissionDecide:
		return ap.permissionDecide(ctx, a)
	case KindAdoptDecide:
		return ap.adoptDecide(ctx, a, res)
	case KindDesignDecide:
		return ap.designDecide(ctx, a, res)
	case KindDecisionQuestion:
		return ap.decisionQuestion(ctx, a)
	case KindClaimDecision:
		_, err := ap.claimDecision(ctx, a)
		return err
	case KindRerunJob:
		return ap.rerunJob(ctx, a, res)
	case KindCIRerunJudge:
		return ap.ciRerunJudge(ctx, a)
	}
	return ap.applyAutoPR(ctx, a, res)
}

// decisionQuestion records the asked decision on run a.RunID, posts the Question of its point (the
// ci-rerun one for ci-rerun, else renderDecisionsQuestion for decisions-change or merge) and closes
// the run as question with a.ReasonArg as its reason, by which the answer finds it. A run another process closed already gets no Question. A failed post leaves the run open, so the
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
	body := renderDecisionsQuestion(a)
	if a.Decision.Point == decision.PointCIRerun {
		body = renderCIRerunQuestion(a)
	}
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, body); err != nil {
		return fmt.Errorf("post: %w", err)
	}
	if err := ap.release(ctx, a); err != nil {
		return err
	}
	return ap.closeRun(ctx, a.RunID, runs.Question, a.ReasonArg)
}

// renderDecisionsQuestion is the 🤖 Question of point a.Decision.Point (decisions-change, merge or
// merge-auto) for PR a.PR on a.HeadSHA, a
// hands question (need: do): point, pr and head in the header, no sha and no session footer, so an
// answer resumes no session. The fixed question of the point and the answer hint follow, then the
// PR's link.
func renderDecisionsQuestion(a Action) string {
	h := func(key string) string { return protocol.Heading(key, a.Language) }
	lines := []string{
		protocol.Robot + " " + h("kind_question"),
		"need: " + protocol.NeedDo,
		"point: " + a.Decision.Point,
		"pr: " + strconv.Itoa(a.PR),
		"head: " + strings.Join(strings.Fields(a.HeadSHA), ""), "",
		decision.QuestionLine(a.Decision.Point, a.Language), "",
		h("decision_answer_hint"),
	}
	if a.PRURL != "" {
		lines = append(lines, "", a.PRURL)
	}
	return strings.Join(lines, "\n")
}

// claimDecision posts the human yes a.Decision as the 🤖 Decision, then opens the processless
// decision row: command decision, the session of the run that asked, the PR's branch and the
// decision on the row, no workspace and no process. runs knows no trigger decision, so the row
// takes handoff, as the merge pusher's decision row does; its key tells it. A failed post claims
// nothing, so the next tick plans the answer again; a key another run took is no error. id is the
// row it opened, 0 when it opened none.
func (ap applier) claimDecision(ctx context.Context, a Action) (id int64, err error) {
	if a.Decision == nil {
		return 0, fmt.Errorf("%s: decision claim without a decision", subject(a))
	}
	if err := ap.postDecision(ctx, a, a.Decision); err != nil {
		return 0, err
	}
	return ap.takeDecision(ctx, a, 0)
}

// takeDecision opens the decision row of a (claimDecision) with a.Decision, or without one
// a.RowDecision, as its record; id is 0 when another run holds the issue or the key. It closes run
// replaces, 0 for none, as a handoff to the key in the same transaction: when no row is opened, that
// run stays as it was (id 0 too when it was closed already).
func (ap applier) takeDecision(ctx context.Context, a Action, replaces int64) (id int64, err error) {
	run, err := runs.Take(ctx, ap.env.DB, runs.Claim{
		Repo: a.Repo, Issue: a.Issue, SessionID: a.SessionID, Mode: modeStart, Trigger: triggerHandoff,
		TriggerKey: a.TriggerKey, Command: cmdDecision, Branch: a.Branch, Now: ap.env.Now(),
		Decision: cmp.Or(rowJSON(a.Decision), a.RowDecision), Replaces: replaces,
	})
	if errors.Is(err, runs.ErrClaimed) || errors.Is(err, runs.ErrTriggerSpent) || errors.Is(err, runs.ErrNotOpen) {
		ap.logf("%s#%d: %s not claimed: %v", a.Repo, a.Issue, a.TriggerKey, err)
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	ap.shadowOf(ctx, a, a.Decision, run.ID)
	return run.ID, nil
}

// rerunJob claims the decision row of the flaky a.Decision as claimDecision does (the 🤖 Decision
// first: a failed post reruns nothing), then runs job a.Job of PR a.PR again, only while its head
// is still a.HeadSHA. A rerun the forge refuses (ErrHeadMoved, a 403, a 404) is a log line and
// closes the row as returned under rerunRefused (runs keeps failed for a scheduled run), not as
// start_failed, which retry reads as a second start; the next tick gives the issue back
// (answerCIRerun). The row of a rerun that went through stays open and
// owns the PR. A rerun that replaces run a.RunID goes by rerunInPlace.
func (ap applier) rerunJob(ctx context.Context, a Action, res *Result) error {
	if a.RunID != 0 {
		return ap.rerunInPlace(ctx, a, res)
	}
	id, err := ap.claimDecision(ctx, a)
	if err != nil || id == 0 {
		return err
	}
	if err := ap.env.Forge(a.Repo).RerunJob(ctx, a.PR, a.HeadSHA, a.Job); err != nil {
		ap.logf("%s#%d: rerun of %s on PR #%d at %s: %v", a.Repo, a.Issue, a.Job, a.PR, a.HeadSHA, err)
		return ap.closeRun(ctx, id, runs.Returned, rerunRefused+logLine(err.Error()))
	}
	return nil
}
