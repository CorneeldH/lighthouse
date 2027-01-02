package dispatch

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// Values the test guard refuses: a home path and a listed name.
const (
	guardHome = "/home/ann"
	guardName = "Acmecorp"
)

// refuseGuard refuses, like the real guard, a line that holds the home path (home, "" is
// guardHome) unless the value after its "key: " is one of the exempt values, and a line that
// holds guardName always; the refusal is field:line: kind lines. It counts its CreateComment calls.
type refuseGuard struct {
	calls int
	home  string
}

func (g *refuseGuard) Check(_ context.Context, c forge.GuardCtx, fields []forge.GuardField) error {
	if c.Method == "CreateComment" {
		g.calls++
	}
	var hits []string
	for _, f := range fields {
		for i, line := range strings.Split(f.Text, "\n") {
			for _, kind := range g.kinds(line, c.ExemptValues) {
				hits = append(hits, fmt.Sprintf("%s:%d: %s", f.Name, i+1, kind))
			}
		}
	}
	if hits == nil {
		return nil
	}
	return &forge.RefusedError{Detail: strings.Join(hits, "\n")}
}

func (g *refuseGuard) kinds(line string, exempt []string) []string {
	var out []string
	_, value, ok := strings.Cut(line, ": ")
	exemptLine := ok && slices.Contains(exempt, value)
	if strings.Contains(line, cmp.Or(g.home, guardHome)) && !exemptLine {
		out = append(out, "home-path")
	}
	if strings.Contains(line, guardName) {
		out = append(out, "client")
	}
	return out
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
	t.Parallel()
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

// Classification: logic. Fails when a Returned whose reason argument holds a refused value is
// not posted a third time with the fixed reason reason_sensitive_refs and no argument, is tried
// more than three times, leaves the run open (so the next tick plans the same return again), or
// shows the refused value in the body, the run's reason or the log.
func TestApplyReturnRefusedTwicePostsFixedReason(t *testing.T) {
	t.Parallel()
	g := &refuseGuard{}
	h, fake := guardHarness(t, g)
	id := h.seedWorkplace(t, "ws-1", "key-1")
	a := returnRun(id)
	a.Reason, a.ReasonArg = "reason_not_allowed", guardHome+"/"+guardName
	a.RunReturn = true
	a.Detail = Detail{LastText: guardName}
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(fake.bodies) != 1 || g.calls != 3 {
		t.Fatalf("posted %q after %d checks, want one Returned after three", fake.bodies, g.calls)
	}
	want := "reason: " + protocol.Heading(reasonSensitiveRefs, a.Language) + "\n"
	if !strings.Contains(fake.bodies[0], want) {
		t.Errorf("body lacks %q:\n%s", want, fake.bodies[0])
	}
	noLeak(t, "body", fake.bodies[0])
	rows := h.history(t)
	if rows[0].Open || rows[0].Outcome != runs.Returned {
		t.Errorf("row = %+v, want closed as returned", rows[0])
	}
	noLeak(t, "run reason", rows[0].Reason)
	noLeak(t, "log", h.out.String())
}

// Classification: logic. Fails when a Returned without an argument whose transcript link holds a
// name (names are checked also on an exempt line) is not posted a last time without that link, or
// leaves the run open, so the next tick plans it again.
func TestApplyReturnNameInTranscriptPostsWithoutLink(t *testing.T) {
	t.Parallel()
	g := &refuseGuard{}
	h, fake := guardHarness(t, g)
	id := h.seedWorkplace(t, "ws-1", "key-1")
	a := returnRun(id)
	a.RunReturn = true
	a.TranscriptURL = "http://av.test/s?dir=/srv/" + guardName
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(fake.bodies) != 1 || g.calls != 3 {
		t.Fatalf("posted %q after %d checks, want one Returned after three", fake.bodies, g.calls)
	}
	noLeak(t, "body", fake.bodies[0])
	if !strings.Contains(fake.bodies[0], protocol.Heading(reasonSensitiveRefs, a.Language)) || strings.Contains(fake.bodies[0], "transcript:") {
		t.Errorf("body = %q, want the fixed reason and no transcript line", fake.bodies[0])
	}
	if rows := h.history(t); rows[0].Open {
		t.Errorf("row = %+v, want closed", rows[0])
	}
}

// refuseAll refuses every write, as the guard does when it cannot check.
type refuseAll struct{ calls int }

func (g *refuseAll) Check(context.Context, forge.GuardCtx, []forge.GuardField) error {
	g.calls++
	return &forge.RefusedError{Detail: "COULD NOT CHECK — name list missing"}
}

// Classification: logic. Fails when a Returned the guard cannot check is posted, closes the run,
// or is tried more often than its distinct bodies (with detail, without, with the fixed reason).
func TestApplyReturnCouldNotCheckKeepsRunOpen(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, reason, arg string
		calls             int
	}{
		{"without argument", "reason_not_allowed", "", 3},
		{"with argument", "reason_not_allowed", "x", 3},
		{"already the fixed reason", reasonSensitiveRefs, "", 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := &refuseAll{}
			h, fake := guardHarness(t, g)
			id := h.seedWorkplace(t, "ws-1", "key-1")
			a := returnRun(id)
			a.Reason, a.ReasonArg = c.reason, c.arg
			a.RunReturn = true
			a.Detail = Detail{LastText: "done"}
			if _, err := Apply(context.Background(), h.env, []Action{a}); err == nil {
				t.Fatal("Apply: want an error")
			}
			if len(fake.bodies) != 0 || g.calls != c.calls {
				t.Errorf("posted %q after %d checks, want nothing after %d", fake.bodies, g.calls, c.calls)
			}
			if rows := h.history(t); !rows[0].Open {
				t.Errorf("row = %+v, want still open", rows[0])
			}
		})
	}
}

// Classification: logic. Fails when the tick does not mark the worktree path of its Started as
// exempt, so a workspace under a home directory refuses every start.
func TestApplyStartedWorktreeUnderHomeIsExempt(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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

// handoffStart is a start whose handoff file lies in its workspace under root, so Relocate moves
// the command into that workspace.
func handoffStart(t *testing.T, h *harness, root string) Action {
	t.Helper()
	h.wp.root = root
	ws := root + "/forge/issue-7-x"
	if err := os.MkdirAll(filepath.Join(ws, "issue-7-x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "issue-7-x", "spec.md"), []byte("# Spec\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return startAction()
}

// Classification: logic. Fails when the command line of a handoff start, which Relocate moved
// into the workspace under a home directory, is not exempt: then every handoff start is refused.
func TestApplyStartedHandoffCommandInWorkspaceIsExempt(t *testing.T) {
	t.Parallel()
	// A handoff command is "<verb> <path>": HandoffPath reads a path with a space as no handoff, so
	// the root must not come from the hostile TMPDIR of CI (a space and a backslash).
	root, err := os.MkdirTemp("/tmp", "lh-handoff-")
	if err != nil {
		t.Skipf("no temp dir without a space: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	g := &refuseGuard{home: root}
	h, fake := guardHarness(t, g)
	res, err := Apply(context.Background(), h.env, []Action{handoffStart(t, h, root)})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := "command: /lighthouse-review-spec " + root + "/forge/issue-7-x/issue-7-x/spec.md"
	if res.Started != 1 || len(fake.bodies) != 1 || !strings.Contains(fake.bodies[0], want) {
		t.Errorf("Started = %d, posted %q; want the Started with %q", res.Started, fake.bodies, want)
	}
}

// Classification: logic. Fails when the exempt values of a Started reach beyond the worktree and
// a command whose handoff path lies in that worktree.
func TestStartExempt(t *testing.T) {
	t.Parallel()
	ws := workplace.Workspace{Path: "/home/ann/wt/issue-7-x"}
	cases := []struct {
		name, command string
		want          []string
	}{
		{"in the workspace", "/v /home/ann/wt/issue-7-x/spec.md", []string{ws.Path, "/v /home/ann/wt/issue-7-x/spec.md"}},
		{"outside", "/v /home/ann/other/spec.md", []string{ws.Path}},
		{"prefix only", "/v /home/ann/wt/issue-7-xy/spec.md", []string{ws.Path}},
		{"escapes by ..", "/v /home/ann/wt/issue-7-x/../x/spec.md", []string{ws.Path}},
		{"no path", "/lighthouse-start-issue 7", []string{ws.Path}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := startExempt(Action{Command: tc.command}, ws); !slices.Equal(got, tc.want) {
				t.Errorf("startExempt = %q, want %q", got, tc.want)
			}
		})
	}
}
