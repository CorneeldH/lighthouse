package dispatch

// This file applies KindResumeDecide: the judge of the resume point says whether the work on an
// issue may continue without a human after its own 🤖 Investigated with needs_session. Only resume
// or human. The 🤖 Decision is posted before anything is executed (fail closed).

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// ResumeInput is what the judge of the resume point reads: the 🤖 Returned, the 🤖 Investigated and
// the last 🤖 Handoff before the Returned as posted ("" when there is none), the issue body, and the
// newest complete trusted spec and plan chain of the issue ("" when it has none).
type ResumeInput struct {
	Repo                            string
	Issue                           int
	Returned, Investigated, Handoff string
	IssueBody, Spec, Plan           string
}

// ResumeVerdict is the judge's verdict on the resume point: the work continues, or the human acts.
type ResumeVerdict string

const (
	VerdictResume      ResumeVerdict = "resume"
	VerdictResumeHuman ResumeVerdict = "human"
)

// resumeJudgeUnavailable is the prose of a human Besluit when the resume judge could not judge. The
// fault itself goes only to the log.
const resumeJudgeUnavailable = "COULD NOT CHECK: resume judge unavailable; the issue stays with the human."

// resumeDecide asks the judge about the own Investigated a.InvestigatedID and acts on its verdict.
// It prepares the start first (prepareStart: workspace and busy check), so a tick that cannot start
// posts nothing and the next one judges anew. Human posts the Decision and leaves a closed decision
// row under a.TriggerKey; the issue stays as the investigation left it. Resume posts the agent's
// Decision, then moves the item to Controller and takes needs_session off (takeBack), and only
// when all of that succeeded claims a fresh session with trigger resume under the key, with the Decision on the
// row, on the place of the run that gave the issue back.
func (ap applier) resumeDecide(ctx context.Context, a Action, res *Result) error {
	r, now := resumeStart(a), ap.env.Now()
	p, done, err := ap.prepareStart(ctx, r, res, now)
	if done {
		return err
	}
	in, err := ap.resumeInput(ctx, a)
	if err != nil {
		return err
	}
	if verdict, reason := ap.judgeResume(ctx, in); verdict != VerdictResume {
		return ap.leaveToHuman(ctx, a, resumeDecision(a, decision.AnswerHuman), reason)
	}
	d := resumeDecision(a, decision.AnswerResume)
	r.Decision = &d
	if err := ap.postDecision(ctx, r, &d); err != nil {
		return err
	}
	if err := ap.takeBack(ctx, r); err != nil {
		return err
	}
	return ap.claimAndLaunch(ctx, r, res, p, now)
}

// resumeStart is the start a resume verdict executes: a fresh session (KindStart) with trigger
// resume under the decision key, on a's branch and place, with a's prompt.
func resumeStart(a Action) Action {
	r := a
	r.Kind, r.Mode, r.Trigger, r.Attempt = KindStart, modeStart, triggerResume, 1
	return r
}

// resumeDecision is the agent's Decision on the Investigated of a with answer.
func resumeDecision(a Action, answer string) decision.Decision {
	return decision.Decision{Point: decision.PointResume, Object: decision.ObjectInvestigatedOf(a.InvestigatedID),
		Answer: answer, Decider: decision.KindAgent}
}

// takeBack takes the issue of a back from the human for the resume run: the board item to
// Controller, where every started run stands, then the needs_session label off. The board goes
// first, so every failure leaves a state the next tick recovers from: a failed board change leaves
// To do with needs_session (resumeDecide plans again), a failed label removal leaves Controller with
// needs_session, which controllerRule sends back to To do. The other order would strand a failed
// board change on To do without needs_session, where no rule plans anything.
func (ap applier) takeBack(ctx context.Context, a Action) error {
	if err := ap.setStatus(ctx, a, statusController); err != nil {
		return err
	}
	if err := removeLabel(ctx, ap.env.Forge(a.Repo), a.Issue, ap.env.Labels(a.Repo).NeedsSession); err != nil {
		return fmt.Errorf("%s#%d: label: %w", a.Repo, a.Issue, err)
	}
	return nil
}

// judgeResume is the verdict of Env.JudgeResume on in. A missing judge, an error or another verdict
// is human, with the fault in the log line and resumeJudgeUnavailable as reason; a deliberate human
// has no reason.
func (ap applier) judgeResume(ctx context.Context, in ResumeInput) (ResumeVerdict, string) {
	var verdict ResumeVerdict
	err := errors.New("no judge")
	if ap.env.JudgeResume != nil {
		verdict, err = ap.env.JudgeResume(ctx, in)
	}
	if err == nil && verdict != VerdictResume && verdict != VerdictResumeHuman {
		err = fmt.Errorf("unknown verdict %q", verdict)
	}
	if err != nil {
		ap.logf("%s#%d: COULD NOT CHECK: resume judge: %s", in.Repo, in.Issue, logLine(err.Error()))
		return VerdictResumeHuman, resumeJudgeUnavailable
	}
	return verdict, ""
}

// resumeInput gathers what the judge reads about a: the texts of resumeTexts, the issue body and
// the newest trusted chains. An Investigated that is no longer among the comments is an error.
func (ap applier) resumeInput(ctx context.Context, a Action) (ResumeInput, error) {
	comments, err := ap.env.Forge(a.Repo).Comments(ctx, a.Issue)
	if err != nil {
		return ResumeInput{}, fmt.Errorf("comments: %w", err)
	}
	in, ok := resumeTexts(comments, a.InvestigatedID)
	if !ok {
		return ResumeInput{}, fmt.Errorf("%s#%d: investigated comment %d not found", a.Repo, a.Issue, a.InvestigatedID)
	}
	ic, err := ap.issueContext(ctx, a)
	if err != nil {
		return ResumeInput{}, err
	}
	in.Repo, in.Issue, in.IssueBody, in.Spec, in.Plan = a.Repo, a.Issue, ic.body, ic.spec, ic.plan
	return in, nil
}

// resumeTexts is the Investigated investigated of comments, the last Returned before it by the same
// author (the token login that posted both) and the last Handoff before that Returned. ok is false
// when comments do not hold investigated.
func resumeTexts(comments []protocol.Comment, investigated int64) (in ResumeInput, ok bool) {
	at := slices.IndexFunc(comments, func(c protocol.Comment) bool { return c.ID == investigated })
	if at < 0 {
		return ResumeInput{}, false
	}
	inv := comments[at]
	handoff := ""
	for _, c := range comments[:at] {
		switch kindOf(c.Body) {
		case protocol.KindHandoff:
			handoff = c.Body
		case protocol.KindReturned:
			if c.Author == inv.Author {
				in.Returned, in.Handoff = c.Body, handoff
			}
		}
	}
	in.Investigated = inv.Body
	return in, true
}

// kindOf is the protocol kind of body, "" when it has no header.
func kindOf(body string) protocol.Kind {
	h, ok := protocol.ParseHeader(body)
	if !ok {
		return ""
	}
	return h.Kind
}
