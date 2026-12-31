package pusher

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// StepDecision is the posting of the 🤖 Decision of a machine yes, before the push.
const StepDecision = "decision"

// ReasonDecisionPostFailed is the release reason of a push row whose 🤖 Decision could not be
// posted: nothing was pushed.
const ReasonDecisionPostFailed = "decision post failed"

// decisionPostWaits are the waits before each attempt to post a 🤖 Decision; a test shortens them.
var decisionPostWaits = []time.Duration{0, 2 * time.Second, 10 * time.Second}

// decider is who decides workflow-push for this run. Without --decider (an old tick, a manual
// call) it is the behaviour of before the decision points: the review decides in enforce (agent),
// the human in shadow. An unknown decider is human, never a machine.
func (p *push) decider() decision.DeciderKind {
	switch p.req.Decider {
	case decision.KindRule, decision.KindAgent, decision.KindHuman:
		return p.req.Decider
	case "":
		if p.req.Config.Review == hostconfig.ReviewEnforce {
			return decision.KindAgent
		}
	}
	return decision.KindHuman
}

// decidePush decides workflow-push for a pre-merge change without a permit. asked: q is the
// Question. Not asked, d is the machine yes to note (and post) before the push, and q.verdict the
// verdict it rests on (nil for rule).
//
// rule runs no reviewer at all. agent and human first take the intent reviewer: when it runs, its
// approve is a yes and its reject the Question, without the security review. Without it, agent
// takes the security review and pushes on a unanimous approve; human always asks, with the
// review's verdict as advice.
func (p *push) decidePush(ctx context.Context, c Checked, diff string) (q questionInput, d decision.Decision, asked bool) {
	kind := p.decider()
	d = decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(c.SHA),
		Answer: decision.AnswerYes, Decider: kind}
	if kind == decision.KindRule {
		return questionInput{}, d, false
	}
	q = questionInput{sha: c.SHA, diff: diff, hint: hintPermit, point: p.req.Decider != "",
		noReviewers: len(p.req.Config.Reviewers) == 0, noIntent: p.req.Config.Intent == nil}
	if r, ok := p.intent(ctx, c, diff); ok {
		// The intent reviewer decides in the class intent, for agent and human alike.
		return decideIntent(q, d, r)
	}
	v := Review(ctx, *p.req.Config, diff, p.scrub(), p.req.Guard)
	q.verdict, q.advice = &v, adviceOf(v.Results)
	if kind == decision.KindAgent && v.Approve {
		d.By = topicsOf(v.Results)
		return q, d, false
	}
	q.red = p.reviewRed(kind)
	return q, decision.Decision{}, true
}

// decideIntent is the decision on the verdict r of the intent reviewer: an approve is a yes by the
// agent intent, a reject the Question with that verdict.
func decideIntent(q questionInput, d decision.Decision, r ReviewerResult) (questionInput, decision.Decision, bool) {
	q.verdict, q.advice = &Verdict{Approve: r.Approve, Results: []ReviewerResult{r}}, adviceOf([]ReviewerResult{r})
	if r.Approve {
		d.Decider, d.By = decision.KindAgent, TopicIntent
		return q, d, false
	}
	q.red = Red{StepReview, "the intent reviewer does not approve"}
	return q, decision.Decision{}, true
}

// reviewRed is the red step of a Question after the security review.
func (p *push) reviewRed(kind decision.DeciderKind) Red {
	switch {
	case kind == decision.KindAgent:
		return Red{StepReview, "not every reviewer approves"}
	case p.req.Config.Review != hostconfig.ReviewEnforce:
		return Red{StepReview, protocol.Heading("question_push_shadow", p.req.Language)}
	}
	return Red{StepReview, "the decider of workflow-push is human: the review advises, you decide"}
}

// adviceOf is the advice of a verdict to the human: yes on a unanimous approve, no when a
// reviewer rejects on content, and none without reviewers or as soon as one could not judge.
func adviceOf(results []ReviewerResult) string {
	if len(results) == 0 {
		return ""
	}
	advice := decision.AnswerYes
	for _, r := range results {
		if r.Failed {
			return ""
		}
		if !r.Approve {
			advice = decision.AnswerNo
		}
	}
	return advice
}

// topicsOf are the topics of the reviewers, comma-separated.
func topicsOf(results []ReviewerResult) string {
	topics := make([]string, len(results))
	for i, r := range results {
		topics[i] = r.Topic
	}
	return strings.Join(topics, ",")
}

// returnedFor renders the 🤖 Returned of a red step: the push's (fitQuestion with hintManual)
// or the merge's (renderMergeReturned).
type returnedFor func(Red) string

// machineYes notes the yes d on the row before the push or merge. With --decider, an agent yes is
// posted as a 🤖 Decision first and a rule yes goes into the push or merge comment; without it
// nothing is posted, as before the decision points, unless force: the merge of a deviation always
// posts its Decision. returned renders the 🤖 Returned when the Decision cannot be posted.
func (p *push) machineYes(ctx context.Context, d decision.Decision, v *Verdict, returned returnedFor, force bool) error {
	if err := runs.SetDecision(ctx, p.deps.DB, p.req.RunID, d.JSON()); err != nil {
		return fmt.Errorf("pusher: note the decision of run %d: %w", p.req.RunID, err)
	}
	switch {
	case p.req.Decider == "" && !force:
		return nil
	case d.Decider == decision.KindRule:
		p.decided = &d
		return nil
	}
	reason := "every reviewer approves"
	if d.By == TopicIntent {
		reason = "the intent reviewer approves"
	}
	var findings string
	if v != nil {
		findings = strings.Join(verdictLines(*v), "\n")
	}
	return p.postDecision(ctx, d, reason, findings, returned)
}

// postDecision posts the 🤖 Decision d, scrubbed, and retries inside the work deadline of ctx. A
// row tick already handed back gets nothing. On the final failure the row closes as returned with
// ReasonDecisionPostFailed, after the 🤖 Returned of returned when the forge takes it, and nothing
// is pushed or merged.
func (p *push) postDecision(ctx context.Context, d decision.Decision, reason, findings string, returned returnedFor) error {
	if p.handedBack(ctx) {
		return fmt.Errorf("pusher: run %d was handed back: no decision posted", p.req.RunID)
	}
	scrub := scrubList(p.scrub())
	body := scrubText(decision.RenderComment(d, reason, findings, p.req.Language), scrub)
	var err error
	for _, wait := range decisionPostWaits {
		if err = sleepCtx(ctx, wait); err != nil {
			break
		}
		if _, err = p.deps.Forge.CreateComment(ctx, p.req.Issue, body); err == nil {
			return nil
		}
	}
	return p.decisionPostFailed(ctx, err, returned)
}

// decisionPostFailed closes the row as returned after a 🤖 Decision that could not be posted. It
// first posts, best effort, the pusher's 🤖 Returned (returned) for the step decision, with the
// note and the cause as the red text, so the next tick gives the issue back at once
// (finishReturn) and not only after the idle limit; that post may fail as the Decision did. The
// release reason stays ReasonDecisionPostFailed either way.
func (p *push) decisionPostFailed(ctx context.Context, cause error, returned returnedFor) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), postTimeout)
	defer cancel()
	err := fmt.Errorf("pusher: post the decision on #%d: %w", p.req.Issue, cause)
	red := Red{StepDecision, protocol.Heading("note_decision_post_failed", p.req.Language) + "\n" + err.Error()}
	_, _ = p.deps.Forge.CreateComment(ctx, p.req.Issue, scrubText(returned(red), scrubList(p.scrub()))) // best effort: the forge just refused
	return errors.Join(err, runs.Release(ctx, p.deps.DB, p.req.RunID, runs.Returned, ReasonDecisionPostFailed, p.deps.Now()))
}

// pushReturned is the push's 🤖 Returned for red: the fields of the push and the push by hand.
func (p *push) pushReturned(red Red) string {
	q := questionInput{red: red, hint: hintManual, worktree: p.req.Worktree, branch: p.req.Branch, after: p.after, lane: p.lane}
	return fitQuestion(q, p.req.Language, scrubList(p.scrub()), func(string) (string, error) { return "", errors.New("no diff") })
}

// sleepCtx waits d, or returns the error of ctx when it ends first.
func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
