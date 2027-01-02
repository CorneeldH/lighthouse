package dispatch

// This file applies KindCIRerunJudge: the judge of ci-rerun says whether a red job is flaky, really
// red, or for a human; and the rerun that replaces a run (KindRerunJob with a RunID).

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// ciRerunJudge asks the judge about job a.Job. A flaky or red is posted as the 🤖 Decision and then
// recorded on run a.RunID, which stays open and owns the PR: the next tick carries it out
// (ciRerunVerdict), a red under the brake like any fix-pr start. A human is the Question, which
// closes the run. A failed post records nothing, so the next tick judges again; one the
// sensitive-reference check refuses goes out once more with a fixed text for the judge's reason, as
// the next reason may well be refused too.
func (ap applier) ciRerunJudge(ctx context.Context, a Action) error {
	if a.Decision == nil {
		return fmt.Errorf("%s: ci-rerun judge without a decision", subject(a))
	}
	answer, note := ap.judgeCIRerun(ctx, a)
	a.Note = note
	err := ap.carryVerdict(ctx, a, answer)
	refused := refusal(err)
	if refused == nil {
		return err
	}
	ap.logf("%s: ci-rerun comment refused by the sensitive-reference check (%s); one more attempt without the judge's reason",
		subject(a), oneLineDetail(refused))
	a.Note = ciRerunReason(a.Job, protocol.Heading("reason_ci_rerun_withheld", a.Language), a.Language)
	return ap.carryVerdict(ctx, a, answer)
}

// carryVerdict posts answer with a.Note as its prose and records it (ciRerunJudge).
func (ap applier) carryVerdict(ctx context.Context, a Action, answer string) error {
	if answer == decision.AnswerHuman {
		return ap.decisionQuestion(ctx, a)
	}
	d := *a.Decision
	d.Answer, d.Decider = answer, decision.KindAgent
	if err := ap.postDecision(ctx, a, &d); err != nil {
		return err
	}
	err := runs.SetDecision(ctx, ap.env.DB, a.RunID, rowJSON(&d))
	if errors.Is(err, runs.ErrNotOpen) {
		ap.logf("run %d: already closed: the ci-rerun verdict is not recorded", a.RunID)
		return nil
	}
	return err
}

// judgeCIRerun is the answer of Env.JudgeCIRerun about a, and the prose to post with it. A missing
// judge, an error or an unknown answer is human with a COULD NOT CHECK; the log line never quotes
// an unknown answer, as its words may come from the job log.
func (ap applier) judgeCIRerun(ctx context.Context, a Action) (answer, note string) {
	var reason string
	err := errors.New("no judge")
	if ap.env.JudgeCIRerun != nil {
		answer, reason, err = ap.env.JudgeCIRerun(ctx, CIRerunInput{Job: a.Job, Log: a.Log, Reruns: a.Reruns, Fixes: a.Fixes})
	}
	if err == nil {
		switch answer {
		case decision.AnswerFlaky, decision.AnswerRed, decision.AnswerHuman:
			return answer, ciRerunReason(a.Job, reason, a.Language)
		}
		err = errors.New("unknown answer")
	}
	ap.logf("%s: COULD NOT CHECK: ci-rerun judge: %s", subject(a), logLine(err.Error()))
	return decision.AnswerHuman, protocol.Heading("reason_ci_rerun_judge", a.Language)
}

// ciRerunReason is the prose of a ci-rerun decision about job: the job, and reason when there is one.
func ciRerunReason(job, reason, language string) string {
	note := headerJob + ": " + plainLine(job)
	if reason = plainLine(reason); reason != "" {
		note += "\n" + protocol.Heading("decision_reason_ci_rerun", language) + ": " + reason
	}
	return note
}

// plainLineRunes is the most runes plainLine keeps.
const plainLineRunes = 300

// liveMarkup breaks what a forge comment or the protocol reads in a line: a tag or HTML comment, a
// mention, a link or image, and the robot that starts a protocol header.
var liveMarkup = strings.NewReplacer("<", "&lt;", "@", "@\u200b", "![", "! [", "](", "] (", protocol.Robot, "")

// plainLine is s, text from a model or a workflow, as one line that may stand in a comment: cut to
// plainLineRunes, without control or invisible format characters and without live markup.
func plainLine(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.In(r, unicode.Cc, unicode.Cf):
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(liveMarkup.Replace(oneLine(s, plainLineRunes)))
}

// rerunInPlace reruns job a.Job in place of run a.RunID: it posts a.Decision when there is one, closes
// the run as a handoff to the rerun's key and opens the decision row in one transaction, and runs
// the job again. Without that row the run stays open: a closed run with an open PR and no successor
// is one no later tick plans anything for. A rerun the forge refuses gives the issue
// back at once, as no Question waits for it; when only the head moved, the row stays open and the
// next tick judges the new head.
func (ap applier) rerunInPlace(ctx context.Context, a Action, res *Result) error {
	if a.Decision == nil && a.RowDecision == "" {
		return fmt.Errorf("%s: rerun without a decision", subject(a))
	}
	if err := ap.postDecision(ctx, a, a.Decision); err != nil {
		return err
	}
	if err := ap.release(ctx, a); err != nil {
		return err
	}
	id, err := ap.takeDecision(ctx, a, a.RunID)
	if err != nil || id == 0 {
		return err
	}
	err = ap.env.Forge(a.Repo).RerunJob(ctx, a.PR, a.HeadSHA, a.Job)
	if err == nil {
		return nil
	}
	ap.logf("%s#%d: rerun of %s on PR #%d at %s: %v", a.Repo, a.Issue, a.Job, a.PR, a.HeadSHA, err)
	if errors.Is(err, forge.ErrHeadMoved) {
		return nil
	}
	return ap.applyReturn(ctx, Action{Kind: KindReturn, Repo: a.Repo, Issue: a.Issue, RunID: id, SessionID: a.SessionID,
		Reason: "reason_ci_rerun_failed", Language: a.Language}, res)
}
