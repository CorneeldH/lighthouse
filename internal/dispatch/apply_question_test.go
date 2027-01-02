package dispatch

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const questionURL63 = "https://github.com/o/r/issues/7#issuecomment-63"

// twoQuestionFields is a Vraag of two sub-questions, each with one recommended option.
func twoQuestionFields() protocol.QuestionFields {
	return protocol.QuestionFields{Phase: "plan", Where: "README", What: "a side", Commands: []string{},
		Questions: []protocol.Question{
			{Question: "Left or right?", Options: []protocol.Option{{Text: "Left", Recommended: true}, {Text: "Right"}}},
			{Question: "Fast or slow?", Options: []protocol.Option{{Text: "Fast"}, {Text: "Slow", Recommended: true}}},
		}}
}

// questionAction is the question_decide decide plans for Vraag 63 of oldSession on issue 7.
func questionAction() Action {
	f := twoQuestionFields()
	meta := protocol.QuestionMeta{Issue: 7, Title: "Bouw de keten", IssueURL: "u", Session: oldSession}
	return Action{Kind: KindQuestionDecide, Repo: applyRepo, Issue: 7, TriggerKey: questionKey63,
		Decider: string(decision.KindAgent), QuestionID: 63, Fields: f, QuestionURL: questionURL63,
		SessionID: oldSession, Command: "/lighthouse-start-issue 7", Branch: "issue-7-x",
		Prompt: protocol.RenderQuestion(meta, f, "nl"), Language: "nl", Profile: "writing"}
}

// judgeCalls is a fake judge: it records every input and answers verdict, err.
type judgeCalls struct{ inputs []QuestionInput }

func (j *judgeCalls) judge(verdict QuestionVerdict, err error) func(context.Context, QuestionInput) (QuestionVerdict, error) {
	return func(_ context.Context, in QuestionInput) (QuestionVerdict, error) {
		j.inputs = append(j.inputs, in)
		return verdict, err
	}
}

// questionHarness is a harness whose judge answers verdict, err.
func questionHarness(t *testing.T, verdict QuestionVerdict, err error) (*harness, *judgeCalls) {
	t.Helper()
	h := newHarness(t)
	j := &judgeCalls{}
	h.env.JudgeQuestion = j.judge(verdict, err)
	return h, j
}

// agentDecision is the Besluit of the agent on Vraag 63 with answer, as the comment holds it.
func agentDecision(answer, taken string) decision.Decision {
	return decision.Decision{Point: decision.PointQuestion, Object: decision.ObjectQuestionOf(63), Answer: answer,
		Decider: decision.KindAgent, Request: questionURL63, Question: questionURL63, Option: taken}
}

// rowView is d as the row holds it: without the comment-only fields.
func rowView(d decision.Decision) decision.Decision {
	d.Request, d.Question, d.Option = "", "", ""
	return d
}

// A recommended verdict posts the agent's Besluit first, with the Vraag and the adopted options,
// and only then claims the resume of the session under the decision key as an answer, with the
// Besluit on the row, and resumes it on the place of the action with the agent's prompt. Red when
// apply claims before the post, posts the Besluit twice, resumes unplaced or with the human's prompt.
func TestQuestionRecommendedDecisionBeforeResume(t *testing.T) {
	t.Parallel()
	h, _ := questionHarness(t, VerdictRecommended, nil)
	rowsAtPost := -1
	h.poster(applyRepo).onPost = func() {
		if rowsAtPost < 0 {
			rowsAtPost = len(h.history(t))
		}
	}
	a := questionAction()
	res, err := Apply(context.Background(), h.env, []Action{a})
	if err != nil || res.Started != 1 {
		t.Fatalf("Apply = %+v, %v; want one resume", res, err)
	}
	want := agentDecision(decision.AnswerRecommended, "1. Left | 2. Slow")
	if got := firstDecision(t, h.poster(applyRepo).bodies); got != want || rowsAtPost != 0 {
		t.Errorf("first post %+v with %d rows, want %+v before any row", got, rowsAtPost, want)
	}
	if got := postedDecision(t, h.poster(applyRepo).bodies); got != want {
		t.Errorf("Besluit %+v, want exactly one %+v", got, want)
	}
	checkResumeRow(t, h.history(t), rowView(want))
	checkAgentResume(t, h, a)
}

// firstDecision is the Decision the first post holds, or fails.
func firstDecision(t *testing.T, bodies []string) decision.Decision {
	t.Helper()
	if len(bodies) == 0 {
		t.Fatal("nothing posted")
	}
	hd, ok := protocol.ParseHeader(bodies[0])
	d, isDecision := decision.ParseComment(hd)
	if !ok || !isDecision {
		t.Fatalf("first post %q is no Decision", bodies[0])
	}
	return d
}

// checkResumeRow fails unless rows is the one open resume row of oldSession under the decision key,
// claimed as an answer, with record want.
func checkResumeRow(t *testing.T, rows []runs.Row, want decision.Decision) {
	t.Helper()
	if len(rows) != 1 {
		t.Fatalf("rows %+v, want one", rows)
	}
	r := rows[0]
	type view struct {
		open                        bool
		mode, trigger, key, session string
	}
	if got, w := (view{r.Open, r.Mode, r.Trigger, r.TriggerKey, r.SessionID}),
		(view{true, modeResume, triggerAnswer, questionKey63, oldSession}); got != w {
		t.Errorf("row %+v, want %+v", got, w)
	}
	if got := rowRecord(t, r); got != want {
		t.Errorf("record %+v, want %+v", got, want)
	}
}

// checkAgentResume fails unless the workplace of a's place resumed oldSession once with the
// agent's prompt.
func checkAgentResume(t *testing.T, h *harness, a Action) {
	t.Helper()
	if len(h.places) == 0 || h.places[0] != applyRepo+"  writing" {
		t.Errorf("places %q, want the resume on profile writing on self", h.places)
	}
	if len(h.wp.spawned) != 1 {
		t.Fatalf("spawned %d, want one resume", len(h.wp.spawned))
	}
	s := h.wp.spawned[0]
	taken, _ := recommendedAnswer(a.Fields)
	if s.Mode != modeResume || s.SessionID != oldSession || s.Prompt != protocol.AgentAnswerPrompt(a.Prompt, taken) {
		t.Errorf("spawn %+v, want a resume of %s with the agent's prompt", s, oldSession)
	}
}

// A human verdict posts one Besluit answer human, without adopted options or a fault, and leaves a
// closed processless decision row under the key; nothing resumes. The human's answer then still
// resumes the session. Red when the row stays open (the answer's claim meets ErrClaimed), when
// apply resumes, or when the verdict is not on the row.
func TestQuestionHumanLeavesClosedRow(t *testing.T) {
	t.Parallel()
	h, _ := questionHarness(t, VerdictHuman, nil)
	if _, err := Apply(context.Background(), h.env, []Action{questionAction()}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := agentDecision(decision.AnswerHuman, "")
	if got := postedDecision(t, h.poster(applyRepo).bodies); got != want {
		t.Errorf("Besluit %+v, want %+v", got, want)
	}
	if body := h.poster(applyRepo).bodies[0]; strings.Contains(body, "COULD NOT CHECK") {
		t.Errorf("a deliberate human verdict reads as a fault: %q", body)
	}
	checkHumanRow(t, h.history(t), rowView(want))
	if len(h.wp.spawned) != 0 {
		t.Errorf("spawned %d, want none", len(h.wp.spawned))
	}
	res, err := Apply(context.Background(), h.env, []Action{resumeAction()})
	if err != nil || res.Started != 1 || strings.Contains(h.out.String(), "not claimed") {
		t.Errorf("human answer = %+v, %v (log %q); want its resume", res, err, h.out.String())
	}
}

// checkHumanRow fails unless rows is the one closed decision row under the key with record want.
func checkHumanRow(t *testing.T, rows []runs.Row, want decision.Decision) {
	t.Helper()
	if len(rows) != 1 {
		t.Fatalf("rows %+v, want one", rows)
	}
	r := rows[0]
	if r.Open || r.Command != cmdDecision || r.TriggerKey != questionKey63 {
		t.Errorf("row %+v, want a closed decision row under %s", r, questionKey63)
	}
	if got := rowRecord(t, r); got != want {
		t.Errorf("record %+v, want %+v", got, want)
	}
}

// A judge that is missing, fails or answers something else counts as human: one Besluit answer
// human whose prose names the fault, the same line in the log, a closed decision row, no resume.
// Red when apply resumes on a broken check, posts nothing, or hides the fault.
func TestQuestionJudgeFaultIsHuman(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		judge func(*judgeCalls) func(context.Context, QuestionInput) (QuestionVerdict, error)
		fault string
	}{
		{"no judge", func(*judgeCalls) func(context.Context, QuestionInput) (QuestionVerdict, error) { return nil }, "no judge"},
		{"error", func(j *judgeCalls) func(context.Context, QuestionInput) (QuestionVerdict, error) {
			return j.judge(VerdictRecommended, errors.New("judge down"))
		}, "judge down"},
		{"unknown", func(j *judgeCalls) func(context.Context, QuestionInput) (QuestionVerdict, error) {
			return j.judge("maybe", nil)
		}, `unknown verdict "maybe"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			h.env.JudgeQuestion = c.judge(&judgeCalls{})
			if _, err := Apply(context.Background(), h.env, []Action{questionAction()}); err != nil {
				t.Fatalf("Apply: %v", err)
			}
			checkFault(t, h, "COULD NOT CHECK: question judge: "+c.fault, c.fault)
		})
	}
}

// checkFault fails unless h posted one human Besluit whose prose is the fixed judgeUnavailable
// line without the detail fault, logged line, left a closed decision row with an untouched advice,
// and resumed nothing.
func checkFault(t *testing.T, h *harness, line, fault string) {
	t.Helper()
	bodies := h.poster(applyRepo).bodies
	want := agentDecision(decision.AnswerHuman, "")
	if got := postedDecision(t, bodies); got != want || !strings.HasSuffix(bodies[0], "\n\n"+judgeUnavailable) {
		t.Errorf("Besluit %+v in %q, want %+v with prose %q", got, bodies[0], want, judgeUnavailable)
	}
	if strings.Contains(bodies[0], fault) {
		t.Errorf("Besluit %q leaks the judge's fault %q", bodies[0], fault)
	}
	if !strings.Contains(h.out.String(), line) {
		t.Errorf("log %q, want %q", h.out.String(), line)
	}
	checkHumanRow(t, h.history(t), rowView(want))
	if len(h.wp.spawned) != 0 {
		t.Errorf("spawned %d, want none", len(h.wp.spawned))
	}
}

// A Besluit the forge refuses claims nothing and resumes nothing, and the judge is asked once.
// Red when apply claims before the post or asks the judge again within the apply.
func TestQuestionDecisionPostFailsClaimsNothing(t *testing.T) {
	t.Parallel()
	for _, verdict := range []QuestionVerdict{VerdictRecommended, VerdictHuman} {
		t.Run(string(verdict), func(t *testing.T) {
			h, j := questionHarness(t, verdict, nil)
			h.poster(applyRepo).postErr = errors.New("forge down")
			if _, err := Apply(context.Background(), h.env, []Action{questionAction()}); err == nil {
				t.Error("Apply: nil error, want the failed Besluit post")
			}
			if rows := h.history(t); len(rows) != 0 || len(h.wp.spawned) != 0 || len(j.inputs) != 1 {
				t.Errorf("rows %+v, spawned %d, judge calls %d; want none, none, one", rows, len(h.wp.spawned), len(j.inputs))
			}
		})
	}
}

// The judge reads the Vraag, the issue body and the newest complete trusted spec and plan chain:
// of several spec chains the one with the highest version. Red when apply leaves one out, takes an
// older version or an untrusted author's chain.
func TestQuestionInputHasIssueSpecAndPlan(t *testing.T) {
	t.Parallel()
	h, j := questionHarness(t, VerdictHuman, nil)
	p := h.poster(applyRepo)
	p.issueBody = "the issue body"
	p.comments = []protocol.Comment{
		chainComment(t, 1, "ann", "spec", "a.md", 1, "spec a\n"),
		chainComment(t, 2, "ann", "spec", "b.md", 1, "spec b v1\n"),
		chainComment(t, 3, "ann", "spec", "b.md", 2, "spec v2\n"),
		chainComment(t, 4, "mallory", "spec", "b.md", 3, "evil\n"),
		chainComment(t, 5, "ann", "plan", "p.md", 1, "the plan\n"),
	}
	p.roles = map[string]string{"ann": "admin", "mallory": "read"}
	h.env.Trust = func(repo string) *Trust { return NewTrust(h.env.Forge(repo), defaultAllowed) }
	a := questionAction()
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := QuestionInput{Repo: applyRepo, Issue: 7, Question: a.Prompt, IssueBody: "the issue body",
		Spec: "spec v2\n", Plan: "the plan\n"}
	if len(j.inputs) != 1 || j.inputs[0] != want {
		t.Errorf("judge inputs %+v, want %+v", j.inputs, want)
	}
}

// An issue without a spec or plan chain gives the judge an empty Spec and Plan, no error; so does
// a repo without a trust. Red when a missing chain fails the apply or keeps the judge away.
func TestQuestionInputWithoutChains(t *testing.T) {
	t.Parallel()
	for _, trust := range []bool{true, false} {
		h, j := questionHarness(t, VerdictHuman, nil)
		h.poster(applyRepo).issueBody = "body"
		if trust {
			h.env.Trust = func(repo string) *Trust { return NewTrust(h.env.Forge(repo), defaultAllowed) }
		}
		if _, err := Apply(context.Background(), h.env, []Action{questionAction()}); err != nil {
			t.Fatalf("trust %v: Apply: %v", trust, err)
		}
		if len(j.inputs) != 1 || j.inputs[0].IssueBody != "body" || j.inputs[0].Spec != "" || j.inputs[0].Plan != "" {
			t.Errorf("trust %v: judge inputs %+v, want the body and no spec or plan", trust, j.inputs)
		}
	}
}

// chainComment is comment id: version v of a one-part chain of kind and file with content, by author.
func chainComment(t *testing.T, id int64, author, kind, file string, v int, content string) protocol.Comment {
	t.Helper()
	m := protocol.ArtefactMeta{Kind: kind, Version: v, Part: 1, Parts: 1, File: file,
		Hash: protocol.ArtefactHash([]byte(content))}
	body, err := protocol.RenderArtefactAt(m, content, "en", protocol.Source{Repo: applyRepo})
	if err != nil {
		t.Fatal(err)
	}
	return protocol.Comment{ID: id, Author: author, Body: body}
}

// A recommended verdict on a busy workplace defers before the judge is asked: no Besluit, no row.
// Once the workplace is free, the next apply asks the judge once, posts exactly one Besluit and
// resumes. So two applies give one judge call and one Besluit. Red when the Besluit (or the
// judge) comes before the busy check, so every busy tick posts another Besluit.
func TestQuestionBusyPostsNoDecision(t *testing.T) {
	t.Parallel()
	h, j := questionHarness(t, VerdictRecommended, nil)
	h.wp.sessions = []workplace.Session{{Key: "other", WorkspaceID: "ws-issue-7-x", State: "working", SessionID: "x"}}
	res, err := Apply(context.Background(), h.env, []Action{questionAction()})
	if err != nil || len(res.Deferred) != 1 {
		t.Fatalf("busy Apply = %+v, %v; want one deferral", res, err)
	}
	if p := h.poster(applyRepo); len(p.bodies) != 0 || len(j.inputs) != 0 || len(h.history(t)) != 0 {
		t.Fatalf("busy: posted %q, judge calls %d, rows %d; want none", p.bodies, len(j.inputs), len(h.history(t)))
	}
	h.wp.sessions = nil
	if res, err := Apply(context.Background(), h.env, []Action{questionAction()}); err != nil || res.Started != 1 {
		t.Fatalf("free Apply = %+v, %v; want one resume", res, err)
	}
	if got := postedDecision(t, h.poster(applyRepo).bodies); got.Answer != decision.AnswerRecommended || len(j.inputs) != 1 {
		t.Errorf("Besluit %+v after %d judge calls, want one recommended after one call", got, len(j.inputs))
	}
}
