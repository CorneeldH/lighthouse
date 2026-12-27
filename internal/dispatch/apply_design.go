package dispatch

// This file applies KindDesignDecide: the judge of the design point says whether a brainstorm run
// may work out the design of an issue without a human. Only headless or human. The 🤖 Decision is
// posted before anything is executed (fail closed).

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/CorneeldH/lighthouse/internal/decision"
)

// designJudgeUnavailable is the prose of a human Besluit when the design judge could not judge. The
// fault itself goes only to the log.
const designJudgeUnavailable = "COULD NOT CHECK: design judge unavailable; the issue goes to the human for its brainstorm."

// designDecide applies a KindDesignDecide. The ceiling's human Decision gives the issue back without
// a judge. Otherwise it prepares the start first (prepareStart: workspace and busy check), so a tick
// that cannot start posts nothing. A headless Decision of triage starts the brainstorm run as is;
// without one the judge decides: headless posts the agent's Besluit and then claims and launches the
// brainstorm run under the design key with the Besluit on the row, human (or a fault) posts the
// human Besluit with the advice and gives the issue back as reason_needs_brainstorm does.
func (ap applier) designDecide(ctx context.Context, a Action, res *Result) error {
	if a.Decision != nil && a.Decision.Answer == decision.AnswerHuman {
		return ap.designToHuman(ctx, a, *a.Decision, cmp.Or(a.ReasonArg, designCeilingReached), res)
	}
	r, now := designStart(a), ap.env.Now()
	p, done, err := ap.prepareStart(ctx, r, res, now)
	if done {
		return err
	}
	if a.Decision != nil {
		return ap.claimAndLaunch(ctx, r, res, p, now)
	}
	in, err := ap.designInput(ctx, a)
	if err != nil {
		return err
	}
	answer, reason := ap.judgeDesign(ctx, in)
	if answer != decision.AnswerHeadless {
		return ap.designToHuman(ctx, a, designDecision(a, decision.AnswerHuman), reason, res)
	}
	d := designDecision(a, decision.AnswerHeadless)
	r.Decision = &d
	if err := ap.postDesignDecision(ctx, a, d, reason); err != nil {
		return err
	}
	// A claim that fails after the Besluit is posted is left as is on purpose: the next tick finds
	// that headless Besluit without a started run and executes it as triage's, without a new judge.
	return ap.claimAndLaunch(ctx, r, res, p, now)
}

// designStart is the start a headless design decision executes: a fresh brainstorm session
// (KindStart, Brainstorm) under a's decision key, with a's command, branch and Decision.
func designStart(a Action) Action {
	r := a
	r.Kind, r.Mode, r.Trigger, r.Attempt, r.Brainstorm = KindStart, modeStart, triggerHandoff, 1, true
	return r
}

// designDecision is the agent's Decision on the issue of a with answer.
func designDecision(a Action, answer string) decision.Decision {
	return decision.Decision{Point: decision.PointDesign, Object: decision.ObjectIssueOf(a.Repo, a.Issue),
		Answer: answer, Decider: decision.KindAgent}
}

// postDesignDecision posts d as the 🤖 Decision on a's issue with reason as prose.
func (ap applier) postDesignDecision(ctx context.Context, a Action, d decision.Decision, reason string) error {
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, decision.RenderComment(d, reason, "", a.Language)); err != nil {
		return fmt.Errorf("%s#%d: post decision: %w", a.Repo, a.Issue, err)
	}
	return nil
}

// designToHuman posts the human Besluit d with advice as prose, then gives the issue back with the
// Returned of today (reason_needs_brainstorm, label needs_session). A failed post gives nothing back.
func (ap applier) designToHuman(ctx context.Context, a Action, d decision.Decision, advice string, res *Result) error {
	if err := ap.postDesignDecision(ctx, a, d, advice); err != nil {
		return err
	}
	ra := Action{Kind: KindReturn, Repo: a.Repo, Issue: a.Issue, Reason: "reason_needs_brainstorm", Language: a.Language}
	return ap.applyReturn(ctx, ra, res)
}

// designInput is what the judge reads about the issue of a: its title and body. The tick has no
// judgment questions of triage gate 4c.
func (ap applier) designInput(ctx context.Context, a Action) (DesignInput, error) {
	is, err := ap.env.Forge(a.Repo).Issue(ctx, a.Issue)
	if err != nil {
		return DesignInput{}, fmt.Errorf("%s#%d: issue: %w", a.Repo, a.Issue, err)
	}
	return DesignInput{Repo: a.Repo, Issue: a.Issue, Title: is.Title, Body: is.Body}, nil
}

// judgeDesign is the answer of Env.JudgeDesign on in and its reason. A missing judge, an error (a
// timeout among them) or another answer is human, with the fault in the log line and
// designJudgeUnavailable as reason.
func (ap applier) judgeDesign(ctx context.Context, in DesignInput) (answer, reason string) {
	var v DesignVerdict
	err := errors.New("no judge")
	if ap.env.JudgeDesign != nil {
		v, err = ap.env.JudgeDesign(ctx, in)
	}
	if err == nil && v.Answer != decision.AnswerHeadless && v.Answer != decision.AnswerHuman {
		err = fmt.Errorf("unknown answer %q", v.Answer)
	}
	if err != nil {
		ap.logf("%s#%d: COULD NOT CHECK: design judge: %s", in.Repo, in.Issue, logLine(err.Error()))
		return decision.AnswerHuman, designJudgeUnavailable
	}
	return v.Answer, v.Reason
}
