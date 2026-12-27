package cli

// This file asks the decision on point design for gate 4c of triage, before Choose: whether a
// brainstorm run may work out the design without a human. The decision goes into tri.Target, so
// Choose stays pure.

import (
	"context"
	"errors"
	"fmt"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/runs"
	tri "github.com/CorneeldH/lighthouse/internal/triage"
)

// designNoHistory is the advice of gate 4c when the run history that holds the ceiling of point
// design does not read.
const designNoHistory = "COULD NOT CHECK: run history unreadable; the issue goes to the human for its brainstorm."

// target is where issue f is started from, with the decision on point design when Choose would
// pick RowDesign (designDecision).
func (r *round) target(ctx context.Context, g *repoGather, f tri.Facts, devs []tri.Deviation, g0 *tri.Gate0, j *tri.Judgment) (tri.Target, error) {
	repo := g.repo
	ids, err := openRunIssues(ctx, g)
	if err != nil {
		return tri.Target{}, err
	}
	t := tri.Target{Language: repo.Language, Worktree: repo.Dir, DefaultBranch: repo.DefaultBranch,
		WaitForNight: repo.Triage.WaitForNight, Repo: repo.Slug, OpenRunIssues: ids, Parked: parkedIssues(g, repo.Labels)}
	if tri.RowOf(f, devs, g0, j, repo.Labels, t) == tri.RowDesign {
		t.Design, t.DesignReason = r.designDecision(ctx, g, f, j, t)
	}
	return t, nil
}

// designDecision is the decision on point design for gate 4c of f with its reason. It is nil, and
// no judge runs, in a dry run, when the issue may not go headless (tri.DesignHeadlessOK: an open
// blocker, a needs_* label, an untrusted author) or when the agent does not decide the point.
// Past the ceiling (dispatch.DesignClosed), or when the run history does not read, it is human
// with that as reason; else the judge decides.
func (r *round) designDecision(ctx context.Context, g *repoGather, f tri.Facts, j *tri.Judgment, t tri.Target) (*decision.Decision, string) {
	if r.opts.DryRun || !tri.DesignHeadlessOK(f, g.repo.Labels, t) || !r.designByAgent(ctx, g) {
		return nil, ""
	}
	slug := g.repo.Slug
	d := &decision.Decision{Point: decision.PointDesign, Object: decision.ObjectIssueOf(slug, f.Number),
		Answer: decision.AnswerHuman, Decider: decision.KindAgent}
	history, err := runs.History(ctx, g.db, slug)
	if err != nil {
		_, _ = fmt.Fprintf(r.errOut, "lighthouse: triage %s#%d: COULD NOT CHECK: run history: %s\n", slug, f.Number, oneLine(err))
		return d, designNoHistory
	}
	if prose, closed := dispatch.DesignClosed(history, slug, f.Number); closed {
		return d, prose
	}
	in := dispatch.DesignInput{Repo: slug, Issue: f.Number, Title: f.Title, Body: f.Body}
	for _, q := range j.Questions {
		in.Questions = append(in.Questions, q.Text)
	}
	var reason string
	d.Answer, reason = r.judgeDesign(ctx, in)
	return d, reason
}

// designByAgent reports whether the agent decides point design for the repo of g: [decisions] of
// origin/<default_branch>, the revision every judgment of the round reads, through
// effectiveDeciders as in tick. It is read once per repo; a table that does not read is human,
// with a report line.
func (r *round) designByAgent(ctx context.Context, g *repoGather) bool {
	if g.designAgent != nil {
		return *g.designAgent
	}
	agent := false
	g.designAgent = &agent
	at := readDecisionSettings(ctx, r.env.runner(), g.repo.Dir, "origin/"+g.repo.DefaultBranch)
	if at.err != nil {
		_, _ = fmt.Fprintf(r.errOut, "lighthouse: decisions %s: %s: no decision this round\n", g.repo.Slug, oneLine(at.err))
		return false
	}
	agent = effectiveDeciders(at.settings, r.cfg, r.errOut, g.repo.Slug)[decision.PointDesign] == decision.KindAgent
	return agent
}

// judgeDesign is the answer of JudgeDesign on in and its reason. A missing judge, an error (a
// timeout among them) or another answer is human, with the fault in a report line and
// dispatch.DesignJudgeUnavailable as reason.
func (r *round) judgeDesign(ctx context.Context, in dispatch.DesignInput) (answer, reason string) {
	var v dispatch.DesignVerdict
	err := errors.New("no judge")
	if r.env.JudgeDesign != nil {
		v, err = r.env.JudgeDesign(ctx, in)
	}
	if err == nil && v.Answer != decision.AnswerHeadless && v.Answer != decision.AnswerHuman {
		err = fmt.Errorf("unknown answer %q", v.Answer)
	}
	if err != nil {
		_, _ = fmt.Fprintf(r.errOut, "lighthouse: triage %s#%d: COULD NOT CHECK: design judge: %s\n", in.Repo, in.Issue, oneLine(err))
		return decision.AnswerHuman, dispatch.DesignJudgeUnavailable
	}
	return v.Answer, v.Reason
}
