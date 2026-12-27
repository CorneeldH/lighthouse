package dispatch

// This file applies KindQuestionDecide: the judge of the question point says whether the
// recommended options of a 🤖 Question may answer it. Only recommended or human: the judge never
// picks another option. The 🤖 Decision is posted before any row is claimed (fail closed).

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/postartefact"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// QuestionInput is what the judge of a 🤖 Question reads: the Question as posted, the issue body,
// and the newest complete trusted spec and plan chain of the issue ("" when it has none).
type QuestionInput struct {
	Repo      string
	Issue     int
	Question  string
	IssueBody string
	Spec      string
	Plan      string
}

// QuestionVerdict is the judge's verdict: the recommended options answer the Question, or the
// human does.
type QuestionVerdict string

const (
	VerdictRecommended QuestionVerdict = "recommended"
	VerdictHuman       QuestionVerdict = "human"
)

// judgeUnavailable is the prose of a human Besluit when the judge could not judge. The fault itself
// goes only to the log: a judge's error may carry its stderr or a settings path.
const judgeUnavailable = "COULD NOT CHECK: question judge unavailable; the question stays with the human."

// questionDecide asks the judge about the Question a.QuestionID (Fields, body in Prompt) and acts
// on its verdict. It prepares the resume first (prepareStart: workspace and busy check): a busy or
// failing workplace defers or fails before the judge is asked and before any Decision, so a tick
// that cannot resume posts nothing and the next one judges anew. Recommended then posts the agent's
// Decision and, only when that post succeeded, claims the resume as an answer under a.TriggerKey
// with the Decision on the row. Human posts the Decision and leaves a closed decision row under the
// key. A Question below the floor goes to the human unjudged.
func (ap applier) questionDecide(ctx context.Context, a Action, res *Result) error {
	taken, floor := recommendedAnswer(a.Fields)
	if !floor {
		return ap.leaveToHuman(ctx, a, questionDecision(a, decision.AnswerHuman, ""), "")
	}
	r, now := agentResume(a, taken), ap.env.Now()
	p, done, err := ap.prepareStart(ctx, r, res, now)
	if done {
		return err
	}
	in, err := ap.questionInput(ctx, a)
	if err != nil {
		return err
	}
	verdict, reason := ap.judgeQuestion(ctx, in)
	if verdict != VerdictRecommended {
		return ap.leaveToHuman(ctx, a, questionDecision(a, decision.AnswerHuman, ""), reason)
	}
	d := questionDecision(a, decision.AnswerRecommended, takenOptions(a.Fields))
	r.Decision = &d
	if err := ap.postDecision(ctx, r, &d); err != nil {
		return err
	}
	return ap.claimAndLaunch(ctx, r, res, p, now)
}

// judgeQuestion is the verdict of Env.JudgeQuestion on in. A missing judge, an error or another
// verdict is human, with the fault in the log line and judgeUnavailable as reason; a deliberate
// human has no reason.
func (ap applier) judgeQuestion(ctx context.Context, in QuestionInput) (QuestionVerdict, string) {
	var verdict QuestionVerdict
	err := errors.New("no judge")
	if ap.env.JudgeQuestion != nil {
		verdict, err = ap.env.JudgeQuestion(ctx, in)
	}
	if err == nil && verdict != VerdictRecommended && verdict != VerdictHuman {
		err = fmt.Errorf("unknown verdict %q", verdict)
	}
	if err != nil {
		ap.logf("%s#%d: COULD NOT CHECK: question judge: %s", in.Repo, in.Issue, logLine(err.Error()))
		return VerdictHuman, judgeUnavailable
	}
	return verdict, ""
}

// questionInput gathers what the judge reads about a: the issue body and the newest trusted chains.
func (ap applier) questionInput(ctx context.Context, a Action) (QuestionInput, error) {
	ic, err := ap.issueContext(ctx, a)
	if err != nil {
		return QuestionInput{}, err
	}
	return QuestionInput{Repo: a.Repo, Issue: a.Issue, Question: a.Prompt, IssueBody: ic.body,
		Spec: ic.spec, Plan: ic.plan}, nil
}

// judgeContext is what every judge reads of an issue: its body and the content of its newest
// complete trusted spec and plan chain ("" when it has none).
type judgeContext struct{ body, spec, plan string }

// issueContext reads the judgeContext of a's issue.
func (ap applier) issueContext(ctx context.Context, a Action) (judgeContext, error) {
	f := ap.env.Forge(a.Repo)
	issue, err := f.Issue(ctx, a.Issue)
	if err != nil {
		return judgeContext{}, fmt.Errorf("issue: %w", err)
	}
	chains, _, err := postartefact.Chains(ctx, f, a.Issue, "", ap.trustOf(ctx, a.Repo))
	if err != nil {
		return judgeContext{}, fmt.Errorf("chains: %w", err)
	}
	return judgeContext{body: issue.Body, spec: newestChain(chains, "spec"), plan: newestChain(chains, "plan")}, nil
}

// trustOf is the trust of repo as Chains asks it; without Env.Trust (or with a nil one) nobody is
// trusted, so no chain reaches the judge.
func (ap applier) trustOf(ctx context.Context, repo string) func(string) (bool, error) {
	var t *Trust
	if ap.env.Trust != nil {
		t = ap.env.Trust(repo)
	}
	return func(login string) (bool, error) {
		if t == nil {
			return false, nil
		}
		return t.Trusted(ctx, login)
	}
}

// newestChain is the content of the chain of kind with the highest version, "" when there is none.
func newestChain(chains []postartefact.Chain, kind string) string {
	var best *postartefact.Chain
	for i := range chains {
		if c := &chains[i]; c.Kind == kind && (best == nil || c.Version >= best.Version) {
			best = c
		}
	}
	if best == nil {
		return ""
	}
	return string(best.Content)
}

// questionDecision is the agent's Decision on the Question of a with answer and the adopted
// options taken ("" for none).
func questionDecision(a Action, answer, taken string) decision.Decision {
	return decision.Decision{Point: decision.PointQuestion, Object: decision.ObjectQuestionOf(a.QuestionID),
		Answer: answer, Decider: decision.KindAgent, Request: a.QuestionURL,
		Question: cmp.Or(a.QuestionURL, strconv.FormatInt(a.QuestionID, 10)), Option: taken}
}

// takenOptions is the recommended option of every sub-question of f on one line:
// "<n>. <option>", joined with " | ".
func takenOptions(f protocol.QuestionFields) string {
	parts := make([]string, 0, len(f.Questions))
	for i, q := range f.Questions {
		opt, _ := soleRecommended(q.Options)
		parts = append(parts, strconv.Itoa(i+1)+". "+opt)
	}
	return strings.Join(parts, " | ")
}

// agentResume is the resume of a's session on the agent's Decision, shaped as resumeAnswer shapes
// the resume on a human answer: an answer under the decision key, on a's place, with the prompt
// that names the Decision as the answer (taken is the answer text). questionDecide sets Decision.
func agentResume(a Action, taken string) Action {
	r := a
	r.Kind, r.Mode, r.Trigger, r.Attempt = KindResume, modeResume, triggerAnswer, 1
	r.Prompt = protocol.AgentAnswerPrompt(a.Prompt, taken)
	return r
}

// leaveToHuman posts the human Decision d with reason as its prose, then claims a processless
// decision row under a.TriggerKey with d on it, as claimDecision does, and closes it at once: an
// open decision row would hold the issue until runLimit, and the human's answer would meet
// ErrClaimed. A failed post claims nothing; a key another run took is no error.
func (ap applier) leaveToHuman(ctx context.Context, a Action, d decision.Decision, reason string) error {
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, decision.RenderComment(d, reason, "", a.Language)); err != nil {
		return fmt.Errorf("%s#%d: post decision: %w", a.Repo, a.Issue, err)
	}
	now := ap.env.Now()
	run, err := runs.Take(ctx, ap.env.DB, runs.Claim{
		Repo: a.Repo, Issue: a.Issue, SessionID: a.SessionID, Mode: modeStart, Trigger: triggerHandoff,
		TriggerKey: a.TriggerKey, Command: cmdDecision, Branch: a.Branch, Now: now, Decision: rowJSON(&d),
	})
	if errors.Is(err, runs.ErrClaimed) || errors.Is(err, runs.ErrTriggerSpent) {
		ap.logf("%s#%d: %s not claimed: %v", a.Repo, a.Issue, a.TriggerKey, err)
		return nil
	}
	if err != nil {
		return err
	}
	return runs.Release(ctx, ap.env.DB, run.ID, runs.Question, decision.AnswerHuman, now)
}
