package dispatch

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// Values the test guard refuses: a home path and a listed name.
const (
	guardHome = "/home/ann"
	guardName = "Acmecorp"
)

// refuseGuard refuses a text that holds guardHome or guardName once its exempt values are taken
// out, with field:line: kind lines as the real guard gives. It counts its calls.
type refuseGuard struct{ calls int }

func (g *refuseGuard) Check(_ context.Context, c forge.GuardCtx, fields []forge.GuardField) error {
	if c.Method == "CreateComment" {
		g.calls++
	}
	var hits []string
	for _, f := range fields {
		for i, line := range strings.Split(f.Text, "\n") {
			for _, v := range c.ExemptValues {
				line = strings.ReplaceAll(line, v, "")
			}
			if strings.Contains(line, guardHome) {
				hits = append(hits, fmt.Sprintf("%s:%d: home-path", f.Name, i+1))
			}
			if strings.Contains(line, guardName) {
				hits = append(hits, fmt.Sprintf("%s:%d: client", f.Name, i+1))
			}
		}
	}
	if hits == nil {
		return nil
	}
	return &forge.RefusedError{Detail: strings.Join(hits, "\n")}
}

// guardHarness is a harness whose forge of applyRepo goes through g.
func guardHarness(t *testing.T, g forge.Guard) (*harness, *fakeForge) {
	t.Helper()
	h := newHarness(t)
	fake := &fakeForge{log: h.log}
	h.env.Forge = func(string) forge.Forge { return forge.Guarded(fake, g) }
	return h, fake
}

// noLeak fails when text holds a refused value.
func noLeak(t *testing.T, what, text string) {
	t.Helper()
	for _, v := range []string{guardHome, guardName} {
		if strings.Contains(text, v) {
			t.Errorf("%s shows %q: %q", what, v, text)
		}
	}
}

// Classification: logic. Fails when a Returned whose detail holds a home path and a name is not
// posted at all, is posted with that detail, needs more than one post, or loses the transcript
// line the tick rendered itself.
func TestApplyReturnRefusedDetailPostsWithoutDetail(t *testing.T) {
	g := &refuseGuard{}
	h, fake := guardHarness(t, g)
	id := h.seedWorkplace(t, "ws-1", "key-1")
	a := returnRun(id)
	a.RunReturn = true
	a.Detail = Detail{LastText: "read " + guardHome + "/notes for " + guardName}
	a.TranscriptURL = "http://av.test/s?dir=" + guardHome + "/abc"
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(fake.bodies) != 1 || g.calls != 2 {
		t.Fatalf("posted %q after %d checks, want one Returned after two", fake.bodies, g.calls)
	}
	if got := h.log.all(); strings.Count(strings.Join(got, " "), "CreateComment") != 1 {
		t.Errorf("calls = %q, want exactly one CreateComment", got)
	}
	body := fake.bodies[0]
	if !strings.Contains(body, "transcript: "+a.TranscriptURL) || !strings.Contains(body, "session: "+oldSession) {
		t.Errorf("body lacks the fixed fields:\n%s", body)
	}
	if strings.Contains(body, "```") {
		t.Errorf("body keeps the detail:\n%s", body)
	}
	noLeak(t, "body", strings.ReplaceAll(body, a.TranscriptURL, ""))
	if rows := h.history(t); rows[0].Open || rows[0].Outcome != runs.Returned {
		t.Errorf("row = %+v, want closed as returned", rows[0])
	}
	noLeak(t, "log", strings.ReplaceAll(h.out.String(), a.TranscriptURL, ""))
}

// Classification: logic. Fails when a Returned refused also without its detail is posted, tried
// more than twice, leaves the run closed, or shows the refused value in the error or the log.
func TestApplyReturnRefusedTwiceKeepsRunOpen(t *testing.T) {
	g := &refuseGuard{}
	h, fake := guardHarness(t, g)
	id := h.seedWorkplace(t, "ws-1", "key-1")
	a := returnRun(id)
	a.Reason, a.ReasonArg = "reason_not_allowed", guardHome+"/"+guardName
	a.RunReturn = true
	a.Detail = Detail{LastText: guardName}
	_, err := Apply(context.Background(), h.env, []Action{a})
	if err == nil {
		t.Fatal("Apply: want an error")
	}
	if len(fake.bodies) != 0 || g.calls != 2 {
		t.Errorf("posted %q after %d checks, want nothing after two", fake.bodies, g.calls)
	}
	if rows := h.history(t); !rows[0].Open {
		t.Errorf("row = %+v, want still open", rows[0])
	}
	noLeak(t, "error", err.Error())
	noLeak(t, "log", h.out.String())
}

// Classification: logic. Fails when the tick does not mark the worktree path of its Started as
// exempt, so a workspace under a home directory refuses every start.
func TestApplyStartedWorktreeUnderHomeIsExempt(t *testing.T) {
	g := &refuseGuard{}
	h, fake := guardHarness(t, g)
	h.wp.root = guardHome + "/.kenn/forge/worktrees"
	a := startAction()
	// No handoff path: that would lie outside the moved workspace.
	a.Trigger, a.TriggerKey, a.Command, a.Prompt = "manual", "manual:1", "/lighthouse-start-issue 7", "/lighthouse-start-issue 7"
	res, err := Apply(context.Background(), h.env, []Action{a})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if res.Started != 1 || len(fake.bodies) != 1 || !strings.Contains(fake.bodies[0], "worktree: "+h.wp.root) {
		t.Errorf("Started = %d, posted %q; want the Started with the worktree", res.Started, fake.bodies)
	}
}

// Classification: logic. Fails when a refused Started does not fail the start, or when the
// reason the run keeps (runs.cause) or the log shows the refused value.
func TestApplyStartedRefusedFailsStart(t *testing.T) {
	g := &refuseGuard{}
	h, fake := guardHarness(t, g)
	a := startAction()
	a.Command = "/lighthouse-start-issue 7 " + guardName
	res, err := Apply(context.Background(), h.env, []Action{a})
	if err == nil {
		t.Fatal("Apply: want an error")
	}
	if res.Started != 0 || len(fake.bodies) != 0 {
		t.Errorf("Started = %d, posted %q; want no start and no post", res.Started, fake.bodies)
	}
	rows := h.history(t)
	want := "post: the Started was refused by the sensitive-reference check: comment:4: client"
	if len(rows) != 1 || rows[0].Open || rows[0].Outcome != runs.StartFailed || rows[0].Reason != want {
		t.Errorf("rows = %+v, want one closed start_failed with reason %q", rows, want)
	}
	noLeak(t, "error", err.Error())
	noLeak(t, "log", h.out.String())
}
