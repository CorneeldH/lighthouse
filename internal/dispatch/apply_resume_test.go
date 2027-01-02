package dispatch

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const (
	resumeHandoff61 = "🤖 Handoff\nissue: #7\nworktree: /w\nbranch: issue-7-x\nanchor: 3f2a1bc\nnext: /lighthouse-start-issue 7\nwhen: now\n\n```\nDoel: de keten.\n```"
	resumeReturned  = "🤖 Teruggegeven\nreason: geen handoff of vraag\nsession: " + oldSession + "\n\n<sub>session " + oldSession + "</sub>"
	resumeInvest65  = "🤖 Onderzocht\nlabel: needs_session\ncause: de tests hingen op een race\nsession: s\n\nDe sessie kan verder."
	resumePrompt7   = "continue the work on issue #7 after its return (controller-run)"
)

// resumeDecideAction is the resume_decide decide plans for the own Onderzocht 65 of issue 7, whose
// Teruggegeven came from oldSession on branch issue-7-x.
func resumeDecideAction() Action {
	return Action{Kind: KindResumeDecide, Repo: applyRepo, Issue: 7, ItemID: "PVTI_7", TriggerKey: resumeKey65,
		Decider: string(decision.KindAgent), InvestigatedID: 65, SessionID: oldSession, Branch: "issue-7-x",
		Prompt: resumePrompt7, Language: "nl", Profile: "writing"}
}

// resumeJudgeCalls is a fake resume judge: it records every input and answers verdict, err.
type resumeJudgeCalls struct{ inputs []ResumeInput }

func (j *resumeJudgeCalls) judge(verdict ResumeVerdict, err error) func(context.Context, ResumeInput) (ResumeVerdict, error) {
	return func(_ context.Context, in ResumeInput) (ResumeVerdict, error) {
		j.inputs = append(j.inputs, in)
		return verdict, err
	}
}

// resumeHarness is a harness on issue 7 as the investigation left it: the Handoff, the
// Teruggegeven and the own Onderzocht 65 in its comments, label needs_session, board To do, and
// a judge that answers verdict, err.
func resumeHarness(t *testing.T, verdict ResumeVerdict, err error) (*harness, *resumeJudgeCalls) {
	t.Helper()
	return resumeHarnessOn(t, newHarness(t), verdict, err)
}

// resumeHarnessOn is resumeHarness on the harness h.
func resumeHarnessOn(t *testing.T, h *harness, verdict ResumeVerdict, err error) (*harness, *resumeJudgeCalls) {
	t.Helper()
	j := &resumeJudgeCalls{}
	h.env.JudgeResume = j.judge(verdict, err)
	p := h.poster(applyRepo)
	p.comments = []protocol.Comment{
		{ID: 61, Author: "lh-bot", Body: resumeHandoff61},
		{ID: 63, Author: "lh-bot", Body: resumeReturned},
		{ID: 64, Author: "mallory", Body: "🤖 Teruggegeven\nreason: vals"},
		{ID: 65, Author: "lh-bot", Body: resumeInvest65},
	}
	p.labels, p.status, p.issueBody = []string{"needs_session"}, issuestate.ToDo, "the issue body"
	return h, j
}

// wantResumeDecision is the agent's Besluit on Onderzocht 65 with answer.
func wantResumeDecision(answer string) decision.Decision {
	return decision.Decision{Point: decision.PointResume, Object: decision.ObjectInvestigatedOf(65), Answer: answer,
		Decider: decision.KindAgent}
}

// A resume verdict posts the agent's Besluit, takes needs_session off, moves the item to
// Controller and starts a fresh session with trigger resume under the decision key, with the
// Besluit on the row, on the branch and place of the run that gave back and with the action's
// prompt. Red when apply resumes the old session, takes another trigger, leaves the label or the
// To do status, or starts without the Besluit on the row.
func TestResumeDecideVerdictResumeStartsRun(t *testing.T) {
	t.Parallel()
	h, _ := resumeHarness(t, VerdictResume, nil)
	res, err := Apply(context.Background(), h.env, []Action{resumeDecideAction()})
	if err != nil || res.Started != 1 {
		t.Fatalf("Apply = %+v, %v; want one start", res, err)
	}
	want := wantResumeDecision(decision.AnswerResume)
	if got := postedDecision(t, h.poster(applyRepo).bodies); got != want {
		t.Errorf("Besluit %+v, want %+v", got, want)
	}
	checkResumeStartRow(t, h.history(t), want)
	p := h.poster(applyRepo)
	if slices.Contains(p.labels, "needs_session") || !slices.Equal(p.sets, []string{"PVTI_7 " + statusController}) {
		t.Errorf("labels %q, board sets %q; want no needs_session and the item on Controller", p.labels, p.sets)
	}
	checkResumeSpawn(t, h)
}

// checkResumeSpawn fails unless h spawned one fresh session on profile writing on self with the
// action's prompt.
func checkResumeSpawn(t *testing.T, h *harness) {
	t.Helper()
	if len(h.places) == 0 || h.places[0] != applyRepo+"  writing" {
		t.Errorf("places %q, want the start on profile writing on self", h.places)
	}
	if len(h.wp.spawned) != 1 {
		t.Fatalf("spawned %d, want one", len(h.wp.spawned))
	}
	if s := h.wp.spawned[0]; s.Mode != modeStart || s.SessionID != freshSession || s.Prompt != resumePrompt7 {
		t.Errorf("spawn %+v, want a fresh start of %s with the action's prompt", s, freshSession)
	}
}

// checkResumeStartRow fails unless rows is the one open start row of a fresh session under the
// decision key with trigger resume on branch issue-7-x and record want.
func checkResumeStartRow(t *testing.T, rows []runs.Row, want decision.Decision) {
	t.Helper()
	if len(rows) != 1 {
		t.Fatalf("rows %+v, want one", rows)
	}
	r := rows[0]
	type view struct {
		open                                bool
		mode, trigger, key, session, branch string
	}
	if got, w := (view{r.Open, r.Mode, r.Trigger, r.TriggerKey, r.SessionID, r.Branch}),
		(view{true, modeStart, runs.TriggerResume, resumeKey65, freshSession, "issue-7-x"}); got != w {
		t.Errorf("row %+v, want %+v", got, w)
	}
	if got := rowRecord(t, r); got != want {
		t.Errorf("record %+v, want %+v", got, want)
	}
}

// AC5: the Besluit is posted before anything is executed: before the label, the board, the claim
// and the spawn. Red when apply moves the issue or claims the run before it posted the Besluit.
func TestResumeDecisionBeforeExecution(t *testing.T) {
	t.Parallel()
	h, _ := resumeHarness(t, VerdictResume, nil)
	rowsAtPost := -1
	h.poster(applyRepo).onPost = func() {
		if rowsAtPost < 0 {
			rowsAtPost = len(h.history(t))
		}
	}
	if _, err := Apply(context.Background(), h.env, []Action{resumeDecideAction()}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	calls := h.log.all()
	post := slices.Index(calls, "CreateComment")
	for _, later := range []string{"EditIssue", "SetStatus", "Spawn"} {
		if i := slices.Index(calls, later); i < 0 || post < 0 || i < post {
			t.Errorf("calls %q: %s at %d, want it after the Besluit post at %d", calls, later, i, post)
		}
	}
	if rowsAtPost != 0 {
		t.Errorf("%d rows at the Besluit post, want none", rowsAtPost)
	}
	if first := firstDecision(t, h.poster(applyRepo).bodies); first != wantResumeDecision(decision.AnswerResume) {
		t.Errorf("first post %+v, want the Besluit", first)
	}
}

// A human verdict posts the Besluit answer human without a fault and leaves a closed decision row
// under the key; nothing starts and the issue stays as the investigation left it. Red when apply
// starts, keeps the row open, or touches the label or the board.
func TestResumeDecideVerdictHumanLeavesToHuman(t *testing.T) {
	t.Parallel()
	h, _ := resumeHarness(t, VerdictResumeHuman, nil)
	if _, err := Apply(context.Background(), h.env, []Action{resumeDecideAction()}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	bodies := h.poster(applyRepo).bodies
	if got := postedDecision(t, bodies); got != wantResumeDecision(decision.AnswerHuman) {
		t.Errorf("Besluit %+v, want human", got)
	}
	if strings.Contains(bodies[0], "COULD NOT CHECK") {
		t.Errorf("a deliberate human verdict reads as a fault: %q", bodies[0])
	}
	checkResumeLeftToHuman(t, h)
}

// checkResumeLeftToHuman fails unless h left one closed decision row under the resume key with the
// human Besluit, spawned nothing and left label and board alone.
func checkResumeLeftToHuman(t *testing.T, h *harness) {
	t.Helper()
	rows := h.history(t)
	if len(rows) != 1 {
		t.Fatalf("rows %+v, want one", rows)
	}
	if r := rows[0]; r.Open || r.Command != cmdDecision || r.TriggerKey != resumeKey65 ||
		rowRecord(t, r) != wantResumeDecision(decision.AnswerHuman) {
		t.Errorf("row %+v, want a closed human decision row under %s", r, resumeKey65)
	}
	p := h.poster(applyRepo)
	if len(h.wp.spawned) != 0 || !slices.Contains(p.labels, "needs_session") || len(p.sets) != 0 {
		t.Errorf("spawned %d, labels %q, sets %q; want none, needs_session, none", len(h.wp.spawned), p.labels, p.sets)
	}
}

// A judge that fails or answers something else counts as human: the Besluit answer human with the
// fixed resumeJudgeUnavailable prose, the fault only in the log. Red when apply starts on a broken
// check or leaks the fault into the comment.
func TestResumeDecideJudgeErrorLeavesToHuman(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		verdict ResumeVerdict
		err     error
		fault   string
	}{
		{"error", VerdictResume, errors.New("judge down"), "judge down"},
		{"unknown", "maybe", nil, `unknown verdict "maybe"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, _ := resumeHarness(t, c.verdict, c.err)
			if _, err := Apply(context.Background(), h.env, []Action{resumeDecideAction()}); err != nil {
				t.Fatalf("Apply: %v", err)
			}
			checkResumeFault(t, h, c.fault)
		})
	}
}

// Without a judge the issue stays with the human the same way. Red when a repo without
// [dispatch.question_judge] starts a run on the resume point.
func TestResumeDecideNoJudgeLeavesToHuman(t *testing.T) {
	t.Parallel()
	h, _ := resumeHarness(t, VerdictResume, nil)
	h.env.JudgeResume = nil
	if _, err := Apply(context.Background(), h.env, []Action{resumeDecideAction()}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	checkResumeFault(t, h, "no judge")
}

// checkResumeFault fails unless h posted one human Besluit with prose resumeJudgeUnavailable and
// without fault, logged the fault, and left the issue to the human.
func checkResumeFault(t *testing.T, h *harness, fault string) {
	t.Helper()
	bodies := h.poster(applyRepo).bodies
	if got := postedDecision(t, bodies); got != wantResumeDecision(decision.AnswerHuman) ||
		!strings.HasSuffix(bodies[0], "\n\n"+resumeJudgeUnavailable) {
		t.Errorf("Besluit %q, want human with prose %q", bodies[0], resumeJudgeUnavailable)
	}
	if strings.Contains(bodies[0], fault) {
		t.Errorf("Besluit %q leaks the judge's fault %q", bodies[0], fault)
	}
	if line := "COULD NOT CHECK: resume judge: " + fault; !strings.Contains(h.out.String(), line) {
		t.Errorf("log %q, want %q", h.out.String(), line)
	}
	checkResumeLeftToHuman(t, h)
}

// A Besluit the forge refuses claims nothing, starts nothing and leaves label and board alone.
// Red when apply executes before the post succeeded.
func TestResumeDecidePostFailureClaimsNothing(t *testing.T) {
	t.Parallel()
	for _, verdict := range []ResumeVerdict{VerdictResume, VerdictResumeHuman} {
		t.Run(string(verdict), func(t *testing.T) {
			h, j := resumeHarness(t, verdict, nil)
			p := h.poster(applyRepo)
			p.postErr = errors.New("forge down")
			if _, err := Apply(context.Background(), h.env, []Action{resumeDecideAction()}); err == nil {
				t.Error("Apply: nil error, want the failed Besluit post")
			}
			if rows := h.history(t); len(rows) != 0 || len(h.wp.spawned) != 0 || len(j.inputs) != 1 {
				t.Errorf("rows %+v, spawned %d, judge calls %d; want none, none, one", rows, len(h.wp.spawned), len(j.inputs))
			}
			if !slices.Contains(p.labels, "needs_session") || len(p.sets) != 0 {
				t.Errorf("labels %q, sets %q; want the issue untouched", p.labels, p.sets)
			}
		})
	}
}

// A board or label change that fails after the Besluit claims nothing and starts nothing (fail
// closed), and leaves a state the next tick recovers from: the board goes first, so a failed board
// change leaves To do with needs_session (resumeDecide plans again), and a failed label removal
// leaves Controller with needs_session (controllerRule sends it back to To do). Red when the label
// goes first, so a failed board change strands the issue on To do without needs_session.
func TestResumeDecideBoardFailureClaimsNothing(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		fail     func(*fakeForge)
		wantSets []string
	}{
		{"board", func(p *fakeForge) { p.setErr = errors.New("board down") }, nil},
		{"label", func(p *fakeForge) { p.editErr = errors.New("labels down") }, []string{"PVTI_7 " + statusController}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, _ := resumeHarness(t, VerdictResume, nil)
			p := h.poster(applyRepo)
			c.fail(p)
			if _, err := Apply(context.Background(), h.env, []Action{resumeDecideAction()}); err == nil {
				t.Error("Apply: nil error, want the failed take-back")
			}
			if rows := h.history(t); len(rows) != 0 || len(h.wp.spawned) != 0 {
				t.Errorf("rows %+v, spawned %d; want none", rows, len(h.wp.spawned))
			}
			if !slices.Contains(p.labels, "needs_session") || !slices.Equal(p.sets, c.wantSets) {
				t.Errorf("labels %q, sets %q; want needs_session kept and sets %q", p.labels, p.sets, c.wantSets)
			}
		})
	}
}

// A busy workplace defers before the judge is asked: no Besluit, no row, no judge call. Red when
// every busy tick posts another Besluit.
func TestResumeDecideBusyWorkplaceDefers(t *testing.T) {
	t.Parallel()
	h, j := resumeHarness(t, VerdictResume, nil)
	h.wp.sessions = []workplace.Session{{Key: "other", WorkspaceID: "ws-issue-7-x", State: "working", SessionID: "x"}}
	res, err := Apply(context.Background(), h.env, []Action{resumeDecideAction()})
	if err != nil || len(res.Deferred) != 1 {
		t.Fatalf("Apply = %+v, %v; want one deferral", res, err)
	}
	if p := h.poster(applyRepo); len(p.bodies) != 0 || len(j.inputs) != 0 || len(h.history(t)) != 0 || len(p.sets) != 0 {
		t.Errorf("posted %q, judge calls %d, rows %d, sets %q; want none", p.bodies, len(j.inputs), len(h.history(t)), p.sets)
	}
}

// The own work the returning session left in its workspace is what the resume continues on: it
// starts there instead of asking for hands. Red when a resume start hands back its own work.
func TestResumeDecideContinuesOnOwnWork(t *testing.T) {
	t.Parallel()
	h, _ := resumeHarness(t, VerdictResume, nil)
	ws := workplace.Workspace{ID: "ws-issue-7-x", Path: "/forge/issue-7-x", Branch: "issue-7-x"}
	h.wp.prepareErr = &workplace.OwnWorkError{Workspace: ws, Commits: 2}
	res, err := Apply(context.Background(), h.env, []Action{resumeDecideAction()})
	if err != nil || res.Started != 1 || len(h.wp.spawned) != 1 {
		t.Fatalf("Apply = %+v, %v, spawned %d; want one start on the own work", res, err, len(h.wp.spawned))
	}
}

// The judge reads the own Teruggegeven before the Onderzocht (not a stranger's), the Onderzocht,
// the last Handoff before the Teruggegeven, the issue body and the trusted chains. Red when apply
// gives it a stranger's return, leaves a text out or takes a later Handoff (one between the
// Teruggegeven and the Onderzocht, or one after the Onderzocht).
func TestResumeInputHasReturnedInvestigatedHandoff(t *testing.T) {
	t.Parallel()
	h, j := resumeHarness(t, VerdictResumeHuman, nil)
	p := h.poster(applyRepo)
	p.comments = slices.Insert(p.comments, 3, protocol.Comment{ID: 70, Author: "lh-bot", Body: "🤖 Handoff\nissue: #7\nnext: between"})
	p.comments = append(p.comments, protocol.Comment{ID: 66, Author: "lh-bot", Body: "🤖 Handoff\nissue: #7\nnext: later"})
	p.comments = append(p.comments, chainComment(t, 67, "ann", "plan", "p.md", 1, "the plan\n"))
	p.roles = map[string]string{"ann": "admin"}
	h.env.Trust = func(repo string) *Trust { return NewTrust(h.env.Forge(repo), defaultAllowed) }
	if _, err := Apply(context.Background(), h.env, []Action{resumeDecideAction()}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := ResumeInput{Repo: applyRepo, Issue: 7, Returned: resumeReturned, Investigated: resumeInvest65,
		Handoff: resumeHandoff61, IssueBody: "the issue body", Plan: "the plan\n"}
	if len(j.inputs) != 1 || j.inputs[0] != want {
		t.Errorf("judge inputs %+v, want %+v", j.inputs, want)
	}
}

// An Onderzocht that is no longer among the comments is an action error: nothing is posted,
// claimed or started. Red when apply judges without the texts it decides on.
func TestResumeDecideInvestigatedGone(t *testing.T) {
	t.Parallel()
	h, j := resumeHarness(t, VerdictResume, nil)
	p := h.poster(applyRepo)
	p.comments = p.comments[:3]
	if _, err := Apply(context.Background(), h.env, []Action{resumeDecideAction()}); err == nil {
		t.Error("Apply: nil error, want the missing Onderzocht")
	}
	if len(p.bodies) != 0 || len(j.inputs) != 0 || len(h.history(t)) != 0 {
		t.Errorf("posted %q, judge calls %d, rows %d; want none", p.bodies, len(j.inputs), len(h.history(t)))
	}
}

// resumeRound is one decide/apply round of the resume point on db, about the own Onderzocht inv:
// decide reads the fixture of resumeInput with that Onderzocht and the rows apply wrote so far
// (PR 12 merged on the item). When decide plans the resume_decide, apply judges it resume, which
// must start one run with session; that run then ends with a Handoff. planned is whether decide
// planned it.
func resumeRound(t *testing.T, db *sql.DB, inv int64, session string) (planned bool) {
	t.Helper()
	h, _ := resumeHarnessOn(t, newHarnessOn(t, db), VerdictResume, nil)
	h.poster(applyRepo).comments[3].ID = inv
	h.env.NewSession = func() string { return session }
	in := resumeInput(t)
	investigated65(&in).ID = inv
	in.Repos[0].History = append(in.Repos[0].History, h.history(t)...)
	addPR(&in, merged12[0])
	a, ok := resumeDecides(Decide(in))
	if !ok {
		return false
	}
	ctx := context.Background()
	if res, err := Apply(ctx, h.env, []Action{a}); err != nil || res.Started != 1 {
		t.Fatalf("Onderzocht %d: Apply = %+v, %v; want one start", inv, res, err)
	}
	rows := h.history(t)
	last := rows[len(rows)-1]
	if last.Trigger != runs.TriggerResume || last.SessionID != session {
		t.Fatalf("Onderzocht %d: last row %+v, want the resume run of %s", inv, last, session)
	}
	if err := runs.Release(ctx, db, last.ID, runs.Handoff, "", applyNow); err != nil {
		t.Fatal(err)
	}
	return true
}

// roundSession is the fresh session of resume round n.
func roundSession(n int) string { return fmt.Sprintf("%08d-1111-4111-8111-111111111111", n) }

// claimClosed writes the closed row c with outcome o, as apply claims and the run ends.
func claimClosed(t *testing.T, db *sql.DB, c runs.Claim, o runs.Outcome) {
	t.Helper()
	c.Repo, c.Issue, c.Branch, c.Now = applyRepo, 7, "issue-7-bouw-de-keten", applyNow
	run, err := runs.Take(context.Background(), db, c)
	if err != nil {
		t.Fatalf("Take %+v: %v", c, err)
	}
	if err := runs.Release(context.Background(), db, run.ID, o, "", applyNow); err != nil {
		t.Fatal(err)
	}
}

// AC4 end to end: the first and the second Onderzocht with needs_session, judged resume, each
// start a run; the third, without a human answer or a merge between, never reaches the judge. A
// human answer row (trigger answer, key answer:<id>, as rowTrigger writes it) or a merge pusher row
// that merged lets the next decision through; a repair, permission, pushed or push-answer row,
// which takes trigger answer too, and a merge row whose PR did not merge do not. Red when the
// ceiling counts per Onderzocht instead of per issue, or a row of another kind resets it.
func TestResumeCeilingEndToEnd(t *testing.T) {
	t.Parallel()
	answer := func(trigger, key, command string) runs.Claim {
		return runs.Claim{SessionID: oldSession, Mode: modeResume, Trigger: rowTrigger(trigger), TriggerKey: key,
			Command: command}
	}
	pushed := func(key string) runs.Claim {
		return runs.Claim{Mode: modeStart, Trigger: triggerAnswer, TriggerKey: key, Command: cmdPush}
	}
	merge := func(key string) runs.Claim {
		return runs.Claim{Mode: modeStart, Trigger: triggerHandoff, TriggerKey: key, Command: cmdPush}
	}
	for name, tc := range map[string]struct {
		reset   runs.Claim
		outcome runs.Outcome
		want    bool
	}{
		"human answer":    {reset: answer(triggerAnswer, "answer:90", "/lighthouse-start-issue 7"), outcome: runs.Handoff, want: true},
		"merge":           {reset: merge("merge:12:abc123"), outcome: runs.Done, want: true},
		"approved merge":  {reset: merge("decision:workflow-merge:pr:12@abc123"), outcome: runs.Done, want: true},
		"repair":          {reset: answer(triggerRepair, "repair:91", "/lighthouse-fix-pr 12"), outcome: runs.Handoff},
		"permission":      {reset: answer(triggerPermission, "permission:92", "/lighthouse-start-issue 7"), outcome: runs.Handoff},
		"pushed by hand":  {reset: pushed("pushed:93"), outcome: runs.Handoff},
		"push answer":     {reset: pushed("pushanswer:94"), outcome: runs.Handoff},
		"merge unmerged":  {reset: merge("merge:13:abc123"), outcome: runs.Done},
		"merge went back": {reset: merge("merge:12:abc123"), outcome: runs.Returned},
	} {
		t.Run(name, func(t *testing.T) {
			db := openApplyDB(t, filepath.Join(t.TempDir(), "l.db"))
			checkResumeRounds(t, db, 65, true, true, false)
			claimClosed(t, db, tc.reset, tc.outcome)
			checkResumeRounds(t, db, 95, tc.want)
		})
	}
}

// checkResumeRounds runs one resumeRound per want, on the Onderzocht ids from first in steps of
// ten, and fails where decide planned otherwise.
func checkResumeRounds(t *testing.T, db *sql.DB, first int64, want ...bool) {
	t.Helper()
	for i, w := range want {
		inv := first + int64(10*i)
		if got := resumeRound(t, db, inv, roundSession(int(inv))); got != w {
			t.Fatalf("Onderzocht %d: resume_decide planned %v, want %v", inv, got, w)
		}
	}
}
