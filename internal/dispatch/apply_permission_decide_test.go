package dispatch

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// permWt and permFile are the worktree of the seeded run and the file in it its session asks to
// edit; permRule is the allow rule for Edit on permFile (absolute paths take a double slash).
const (
	permWt   = "/w"
	permFile = "/w/x.go"
	permRule = "Edit(//w/x.go)"
)

// permissionJudgeCalls is a fake permission judge: it records every input and answers verdict, err.
type permissionJudgeCalls struct{ inputs []PermissionInput }

func (j *permissionJudgeCalls) judge(verdict PermissionVerdict, err error) func(context.Context, PermissionInput) (PermissionVerdict, error) {
	return func(_ context.Context, in PermissionInput) (PermissionVerdict, error) {
		j.inputs = append(j.inputs, in)
		return verdict, err
	}
}

// permissionHarness is a harness with run id of issue 7 open on oldSession in workspace ws-1, and
// a permission judge that answers verdict, err.
func permissionHarness(t *testing.T, verdict PermissionVerdict, err error) (*harness, *permissionJudgeCalls, int64) {
	t.Helper()
	h := newHarness(t)
	id := h.seedWorkplace(t, "ws-1", "key-1")
	j := &permissionJudgeCalls{}
	h.env.JudgePermission = j.judge(verdict, err)
	h.poster(applyRepo).issueBody = "the issue body"
	return h, j, id
}

// permissionTickInput is what a tick gathers while run id waits past max_wait on a prompt for Edit
// on permFile inside its worktree, with the agent deciding the permission point.
func permissionTickInput(t *testing.T, h *harness, id int64) Input {
	t.Helper()
	in := h.tickInput(t)
	in.MaxWait = Duration(10 * time.Minute)
	repo := &in.Repos[0]
	open, err := runs.Open(context.Background(), h.db, applyRepo)
	if err != nil {
		t.Fatal(err)
	}
	repo.Snapshot.OpenRuns = open
	repo.Deciders = map[string]decision.DeciderKind{decision.PointPermission: decision.KindAgent}
	repo.Runs = map[int64]RunState{id: {Permission: &Permission{At: applyNow.Add(-20 * time.Minute), Tool: "Edit",
		Path: permFile, Worktree: permWt, ResolvedPath: permFile, ResolvedWorktree: permWt}}}
	return in
}

// permissionTick is one Decide and Apply round on permissionTickInput.
func permissionTick(t *testing.T, h *harness, id int64) ([]Action, error) {
	t.Helper()
	actions := Decide(permissionTickInput(t, h, id))
	_, err := Apply(context.Background(), h.env, actions)
	return actions, err
}

// wantPermissionDecision is the agent's Decision on the prompt for Edit on permFile with answer.
func wantPermissionDecision(answer string) decision.Decision {
	return decision.Decision{Point: decision.PointPermission,
		Object: decision.ObjectPermissionOf(oldSession, "Edit", permFile), Answer: answer, Decider: decision.KindAgent}
}

// permKey is the decision key of the prompt for Edit on permFile on oldSession.
func permKey() string { return permissionKey(oldSession, "Edit", permFile) }

// (a) Verdict allow: tick N posts the agent's Decision before it stops the session, and closes the
// run as returned with the decision key, the allow rule and the resume prompt on the row; tick N+1
// resumes that session under permission:<id> with exactly that allow rule in its launch and the
// continue prompt (prompt_usage_resume). Red when the Decision comes after the stop, the rule is
// not on the row or not in the launch, or the resume meets ErrClaimed.
func TestPermissionDecideAllowThenResume(t *testing.T) {
	t.Parallel()
	h, j, id := permissionHarness(t, VerdictAllow, nil)
	actions, err := permissionTick(t, h, id)
	if err != nil || !slices.Equal(kinds(actions), []Kind{KindPermissionDecide}) {
		t.Fatalf("tick N: actions %q, err %v; want one permission_decide", kinds(actions), err)
	}
	want := PermissionInput{Repo: applyRepo, Issue: 7, Tool: "Edit", Path: permFile, Worktree: permWt, IssueBody: "the issue body"}
	if len(j.inputs) != 1 || j.inputs[0] != want {
		t.Errorf("judge inputs %+v, want [%+v]", j.inputs, want)
	}
	wantAllowClosed(t, h)
	wantAllowResume(t, h, id)
}

// The judge reads the resolved worktree, as the path it reads is resolved: a note whose worktree
// is spelled through a link gives the judge the real root. Red when the action carries the
// worktree of the note unresolved.
func TestPermissionDecideJudgeReadsResolvedWorktree(t *testing.T) {
	t.Parallel()
	h, j, id := permissionHarness(t, VerdictAllow, nil)
	in := permissionTickInput(t, h, id)
	p := in.Repos[0].Runs[id].Permission
	p.Worktree = "/link/wt"
	if _, err := Apply(context.Background(), h.env, Decide(in)); err != nil {
		t.Fatal(err)
	}
	if len(j.inputs) != 1 || j.inputs[0].Worktree != permWt {
		t.Errorf("judge inputs %+v, want worktree %s", j.inputs, permWt)
	}
}

// wantAllowClosed checks tick N of an allow: the agent's Decision allow before the stop, and the
// row closed as returned with the key, the rule and the resume prompt.
func wantAllowClosed(t *testing.T, h *harness) {
	t.Helper()
	if got, want := postedDecision(t, h.poster(applyRepo).bodies), wantPermissionDecision(decision.AnswerAllow); got != want {
		t.Errorf("Decision %+v, want %+v", got, want)
	}
	if calls := h.log.all(); slices.Index(calls, "CreateComment") > slices.Index(calls, "Stop") || !slices.Contains(calls, "Stop") {
		t.Errorf("calls %q, want the Decision before the stop", calls)
	}
	r := h.history(t)[0]
	if r.Open || r.Outcome != runs.Returned || r.PermissionDecision != permKey() || r.AllowRule != permRule ||
		r.PermissionPrompt != protocol.Heading("prompt_usage_resume", "nl") {
		t.Errorf("row = %+v, want closed as returned with key, rule and the resume prompt", r)
	}
}

// wantAllowResume runs tick N+1 and checks the resume of oldSession with the allow rule.
func wantAllowResume(t *testing.T, h *harness, id int64) {
	t.Helper()
	actions, err := h.tick(t)
	if err != nil || len(actions) != 1 {
		t.Fatalf("tick N+1: actions %+v, err %v; want one resume", actions, err)
	}
	if a := actions[0]; a.Kind != KindResume || a.Mode != modeResume || !slices.Equal(a.Allow, []string{permRule}) {
		t.Errorf("resume %+v, want a resume with Allow [%s]", a, permRule)
	}
	if strings.Contains(h.out.String(), "not claimed") {
		t.Errorf("log %q, want the resume claimed", h.out.String())
	}
	wantPermissionResumed(t, h, id, protocol.Heading("prompt_usage_resume", "nl"))
	if got := h.wp.spawned[0].Allow; !slices.Equal(got, []string{permRule}) {
		t.Errorf("launch Allow %q, want [%s]", got, permRule)
	}
}

// (b) The allow rule rides only on the launch of the run it was decided for: a later launch on
// the same session gets none. Red when the rule outlives its launch (an Env-wide or remembered list).
func TestPermissionDecideAllowTouchesNoOtherRun(t *testing.T) {
	t.Parallel()
	h, _, id := permissionHarness(t, VerdictAllow, nil)
	if _, err := permissionTick(t, h, id); err != nil {
		t.Fatal(err)
	}
	wantAllowResume(t, h, id)
	h.closeOpenRun(t)
	if _, err := Apply(context.Background(), h.env, []Action{resumeAction()}); err != nil {
		t.Fatalf("Apply later resume: %v", err)
	}
	if len(h.wp.spawned) != 2 || h.wp.spawned[1].Allow != nil {
		t.Errorf("spawned %+v, want a second launch without Allow", h.wp.spawned)
	}
}

// (c) Verdict human, an error, an unknown verdict or no judge at all: the agent's Decision human
// (with COULD NOT CHECK unless the judge chose human; the fault only in the log), then the human
// question of rule 16, the session stopped and the row closed as question with the key and no
// allow rule. The next tick judges nothing again. Red when any of these allows, posts the fault,
// or plans a second judgment.
func TestPermissionDecideHumanAsksTheHuman(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		verdict PermissionVerdict
		err     error
		noJudge bool
		check   bool
	}{
		"human":   {verdict: VerdictPermissionHuman},
		"error":   {err: errors.New("judge exploded"), check: true},
		"unknown": {verdict: "maybe", check: true},
		"nil":     {noJudge: true, check: true},
	} {
		t.Run(name, func(t *testing.T) {
			h, j, id := permissionHarness(t, tc.verdict, tc.err)
			if tc.noJudge {
				h.env.JudgePermission = nil
			}
			if _, err := permissionTick(t, h, id); err != nil {
				t.Fatal(err)
			}
			wantHumanPermission(t, h, id, tc.check)
			if _, err := permissionTick(t, h, id); err != nil {
				t.Fatal(err)
			}
			if n := len(h.poster(applyRepo).bodies); n != 2 || len(j.inputs) > 1 {
				t.Errorf("second tick: %d posts, %d judgments; want nothing new", n, len(j.inputs))
			}
		})
	}
}

// wantHumanPermission checks the human Decision and the hands question of run id after one tick.
func wantHumanPermission(t *testing.T, h *harness, id int64, check bool) {
	t.Helper()
	bodies := h.poster(applyRepo).bodies
	if len(bodies) != 2 || !strings.Contains(bodies[1], "reason_permission") || !strings.Contains(bodies[1], permFile) {
		t.Fatalf("posted %q, want the Decision and the hands question naming the path", bodies)
	}
	wantHumanDecision(t, h, check)
	if len(h.wp.stopped) != 1 {
		t.Errorf("stopped %q, want the session stopped", h.wp.stopped)
	}
	r := h.history(t)[0]
	if r.ID != id || r.Open || r.Outcome != runs.Question || r.AllowRule != "" || r.PermissionDecision != permKey() {
		t.Errorf("row = %+v, want closed as question with the key and no allow rule", r)
	}
}

// wantHumanDecision checks the agent's Decision human: COULD NOT CHECK in it and in the log when
// check, and never the text of the fault.
func wantHumanDecision(t *testing.T, h *harness, check bool) {
	t.Helper()
	bodies := h.poster(applyRepo).bodies
	if got := postedDecision(t, bodies); got != wantPermissionDecision(decision.AnswerHuman) {
		t.Errorf("Decision %+v, want human", got)
	}
	if strings.Contains(bodies[0], "COULD NOT CHECK") != check || strings.Contains(bodies[0], "exploded") {
		t.Errorf("Decision %q, want COULD NOT CHECK %v and no fault text", bodies[0], check)
	}
	if check && !strings.Contains(h.out.String(), "COULD NOT CHECK") {
		t.Errorf("log %q, want COULD NOT CHECK", h.out.String())
	}
}

// A human verdict spends the key too: when the human resumed the session and the same prompt comes
// back, rule 16 asks the human and the judge is not asked again. Red when the human close leaves
// the decision key off the row.
func TestPermissionDecideHumanSpendsTheKey(t *testing.T) {
	t.Parallel()
	h, j, id := permissionHarness(t, VerdictPermissionHuman, nil)
	if _, err := permissionTick(t, h, id); err != nil {
		t.Fatal(err)
	}
	again, err := runs.Take(context.Background(), h.db, runs.Claim{Repo: applyRepo, Issue: 7, SessionID: oldSession,
		Mode: modeResume, Trigger: triggerAnswer, TriggerKey: "answer:99", Command: "/lighthouse-start-issue 7",
		Branch: "issue-7-x", Now: applyNow.Add(-30 * time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if err := runs.SetWorkplace(context.Background(), h.db, again.ID, "ws-1", "issue-7-x"); err != nil {
		t.Fatal(err)
	}
	if err := runs.SetSession(context.Background(), h.db, again.ID, "key-2"); err != nil {
		t.Fatal(err)
	}
	in := permissionTickInput(t, h, again.ID)
	// The human answered: the question no longer closes the resumed run.
	in.Repos[0].Snapshot.Items[0].Comments = nil
	actions := Decide(in)
	if !slices.Equal(kinds(actions), []Kind{KindHandsQuestion}) || len(j.inputs) != 1 {
		t.Errorf("actions %+v after %d judgments, want the hands question without a second judgment", actions, len(j.inputs))
	}
}

// (d) A Decision that fails to post stops nothing and closes nothing: the run stays open, so no
// resume follows. Red when apply stops or closes before the Decision stands.
func TestPermissionDecidePostFailsStopsNothing(t *testing.T) {
	t.Parallel()
	for _, verdict := range []PermissionVerdict{VerdictAllow, VerdictPermissionHuman} {
		h, _, id := permissionHarness(t, verdict, nil)
		h.poster(applyRepo).postErr = errors.New("forge down")
		if _, err := permissionTick(t, h, id); err == nil {
			t.Errorf("%s: no error, want the failed post", verdict)
		}
		if r := h.history(t)[0]; !r.Open || len(h.wp.stopped) != 0 {
			t.Errorf("%s: row %+v, stopped %q; want the run open and running", verdict, r, h.wp.stopped)
		}
		actions, _ := h.tick(t)
		if slices.Contains(kinds(actions), KindResume) || len(h.wp.spawned) != 0 {
			t.Errorf("%s: next tick %q, want no resume", verdict, kinds(actions))
		}
	}
}

// An allow verdict for a prompt no narrow rule can carry goes to the human without asking the judge.
func TestPermissionDecideNoRuleAsksTheHuman(t *testing.T) {
	t.Parallel()
	h, j, id := permissionHarness(t, VerdictAllow, nil)
	in := permissionTickInput(t, h, id)
	p := in.Repos[0].Runs[id].Permission
	p.Path, p.ResolvedPath = `/w/a\b.go`, `/w/a\b.go`
	if _, err := Apply(context.Background(), h.env, Decide(in)); err != nil {
		t.Fatal(err)
	}
	bodies := h.poster(applyRepo).bodies
	if len(j.inputs) != 0 || len(bodies) != 2 || !strings.Contains(bodies[0], "answer: human") {
		t.Errorf("judged %d, posted %q; want a human Decision without a judgment", len(j.inputs), bodies)
	}
	if r := h.history(t)[0]; r.AllowRule != "" || r.Outcome != runs.Question {
		t.Errorf("row = %+v, want the human question without a rule", r)
	}
}

// allowRule gives Edit (also for Write) or Read on one absolute, clean path with the double slash
// the CLI takes for an absolute path, and "" for any other tool or for a path a pattern character,
// a relative form or a trailing slash would widen. Red when a widening path gets a rule.
func TestAllowRule(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ tool, path, want string }{
		{"Edit", "/w/x.go", "Edit(//w/x.go)"},
		{"Write", "/w/new.go", "Edit(//w/new.go)"},
		{"Read", "/w/a b.md", "Read(//w/a b.md)"},
		{"Bash", "/w/x.go", ""},
		{"MultiEdit", "/w/x.go", ""},
		{"Edit", "w/x.go", ""},
		{"Edit", "", ""},
		{"Edit", "/w/", ""},
		{"Edit", "/w/../x.go", ""},
		{"Edit", "/w/*.go", ""},
		{"Edit", "/w/?.go", ""},
		{"Edit", "/w/[a].go", ""},
		{"Edit", "/w/{a,b}.go", ""},
		{"Edit", "/w/a,b.go", ""},
		{"Edit", "/w/(x).go", ""},
		{"Edit", "/w/a\\b.go", ""},
		{"Edit", "/w/a\nb.go", ""},
		{"Edit", "/w/x.go ", ""},
		{"Edit", "/w/ x.go", ""},
		{"Edit", "/w /x.go", ""},
		{"Edit", "/w/\tx.go", ""},
		{"Edit", "/w/a b/c d.go", "Edit(//w/a b/c d.go)"},
	} {
		if got := allowRule(c.tool, c.path); got != c.want {
			t.Errorf("allowRule(%q, %q) = %q, want %q", c.tool, c.path, got, c.want)
		}
	}
}

// A permission_decide closes its run in this tick, whatever the verdict: it frees the slot, like
// the human question it replaces. Red when freesSlot leaves the kind out.
func TestFreesSlotPermissionDecide(t *testing.T) {
	t.Parallel()
	if !freesSlot(Action{Kind: KindPermissionDecide, RunID: 5, Outcome: runs.Returned}) {
		t.Error("a permission_decide must free the slot of its run")
	}
}

// decisions is the number of 🤖 Decision comments among bodies.
func decisions(bodies []string) int {
	n := 0
	for _, b := range bodies {
		if h, ok := protocol.ParseHeader(b); ok && h.Kind == protocol.KindDecision {
			n++
		}
	}
	return n
}

// failSecondPost makes every post of h after the first fail.
func failSecondPost(h *harness) {
	p := h.poster(applyRepo)
	n := 0
	p.onPost = func() {
		if n++; n > 1 {
			p.postErr = errors.New("forge down")
		}
	}
}

// A posted human Decision whose hands question fails to post leaves the run open with the decision
// key already on it: the next tick asks the human through rule 16 without judging again and
// without a second Decision. Red when the key waits for the close (the next tick judges anew).
func TestPermissionDecideQuestionFailsNoSecondJudgment(t *testing.T) {
	t.Parallel()
	h, j, id := permissionHarness(t, VerdictPermissionHuman, nil)
	failSecondPost(h)
	if _, err := permissionTick(t, h, id); err == nil {
		t.Fatal("tick N: no error, want the failed question")
	}
	if r := h.history(t)[0]; !r.Open || r.PermissionDecision != permKey() {
		t.Fatalf("row = %+v, want open with the key", r)
	}
	p := h.poster(applyRepo)
	p.onPost, p.postErr = nil, nil
	actions, err := permissionTick(t, h, id)
	if err != nil || !slices.Equal(kinds(actions), []Kind{KindHandsQuestion}) {
		t.Fatalf("tick N+1: %q, %v; want the hands question", kinds(actions), err)
	}
	if len(j.inputs) != 1 || decisions(p.bodies) != 1 {
		t.Errorf("%d judgments, %d Decisions; want one each", len(j.inputs), decisions(p.bodies))
	}
}

// A posted allow Decision whose stop fails leaves the run open with the key on it. The allow is not
// completed later: fail closed, the next tick asks the human (rule 16) without a new judgment, and
// no tick resumes the session with the rule. Red when the next tick judges again or a resume
// carries Allow.
func TestPermissionDecideAllowStopFailsGoesToHuman(t *testing.T) {
	t.Parallel()
	h, j, id := permissionHarness(t, VerdictAllow, nil)
	h.wp.stopErr = errors.New("workplace down")
	if _, err := permissionTick(t, h, id); err == nil {
		t.Fatal("tick N: no error, want the failed stop")
	}
	if r := h.history(t)[0]; !r.Open || r.PermissionDecision != permKey() || r.AllowRule != "" {
		t.Fatalf("row = %+v, want open with the key and no rule", r)
	}
	h.wp.stopErr = nil
	actions, err := permissionTick(t, h, id)
	if err != nil || !slices.Equal(kinds(actions), []Kind{KindHandsQuestion}) {
		t.Fatalf("tick N+1: %q, %v; want the hands question", kinds(actions), err)
	}
	wantNoAllowLater(t, h, j)
}

// wantNoAllowLater checks that the run closed as question without a rule and that one more tick
// neither judges, posts a Decision nor launches anything.
func wantNoAllowLater(t *testing.T, h *harness, j *permissionJudgeCalls) {
	t.Helper()
	if r := h.history(t)[0]; r.Open || r.Outcome != runs.Question || r.AllowRule != "" {
		t.Errorf("row = %+v, want closed as question without a rule", r)
	}
	if _, err := h.tick(t); err != nil {
		t.Fatal(err)
	}
	if len(j.inputs) != 1 || decisions(h.poster(applyRepo).bodies) != 1 || len(h.wp.spawned) != 0 {
		t.Errorf("%d judgments, %d Decisions, spawned %+v; want one, one, none", len(j.inputs),
			decisions(h.poster(applyRepo).bodies), h.wp.spawned)
	}
}
