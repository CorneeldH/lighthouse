package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// Classification: cli-output and io (forge). These tests fail when `lighthouse inbox` prints
// other lines than the two stacks, shows an empty stack on a failed overview or planning read,
// or exits with another code than 0, 1 or 2.

const (
	inboxSlug       = "o/r"
	inboxQuestionNr = 7
	inboxReturnedNr = 8
	inboxBlockedNr  = 9
)

// inboxFake is a forge with an open question on 7, a returned needs_action issue on 8 and a
// blocked needs_session issue on 9; empty serves no issue at all. overviewErr fails the issue
// list, planningErr only the planning.
type inboxFake struct {
	forge.Forge
	empty       bool
	ranked      bool // a ranked milestone, so the needs_session issue without one falls outside the focus
	overviewErr error
	planningErr error
}

func (f *inboxFake) OpenIssues(context.Context) ([]forge.Issue, error) {
	if f.overviewErr != nil {
		return nil, f.overviewErr
	}
	if f.empty {
		return nil, nil
	}
	l := repoconfig.DefaultLabels()
	return []forge.Issue{
		{Number: inboxQuestionNr, Title: "Pick one", URL: "https://h/7", Comments: 1},
		{Number: inboxReturnedNr, Title: "Too big", URL: "https://h/8", Comments: 1, Labels: []string{l.NeedsAction}},
		{Number: inboxBlockedNr, Title: "Blocked work", URL: "https://h/9", Labels: []string{l.NeedsSession}},
	}, nil
}

func (f *inboxFake) Comments(_ context.Context, nr int) ([]protocol.Comment, error) {
	body := questionBody
	if nr == inboxReturnedNr {
		body = returnedBody
	}
	return []protocol.Comment{{Body: body, CreatedAt: "2026-10-27T10:00:00Z", URL: "https://h/c"}}, nil
}

func (f *inboxFake) Planning(context.Context) (forge.Planning, error) {
	if f.planningErr != nil {
		return forge.Planning{}, f.planningErr
	}
	if f.empty {
		return forge.Planning{}, nil
	}
	l := repoconfig.DefaultLabels()
	var milestones []forge.MilestoneCount
	if f.ranked {
		milestones = []forge.MilestoneCount{{Milestone: forge.Milestone{Number: 1, Title: "Now", State: "open", Description: "Priority: 1"}, Closed: []forge.ClosedIssue{}}}
	}
	return forge.Planning{Milestones: milestones, Issues: []forge.PlanIssue{
		{Number: inboxReturnedNr, Title: "Too big", URL: "https://h/8", Labels: []string{l.NeedsAction}},
		{Number: inboxBlockedNr, Title: "Blocked work", URL: "https://h/9", Labels: []string{l.NeedsSession},
			BlockedBy: []forge.Blocker{{Repo: inboxSlug, Issue: 3, State: "OPEN"}}},
	}}, nil
}

// inboxSources serves f as the one repo, with the default labels.
func inboxSources(f forge.Forge) []overview.RepoSource {
	return []overview.RepoSource{{Slug: inboxSlug, Src: f, Labels: repoconfig.DefaultLabels()}}
}

// inboxTestEnv is an overview env whose sources are f instead of host.toml and --repo.
func inboxTestEnv(t *testing.T, f forge.Forge) overviewEnv {
	t.Helper()
	env := overviewTestEnv(t, "t")
	env.Sources = func(string, string, io.Writer) (serveForge, error) { return serveForge{sources: inboxSources(f)}, nil }
	return env
}

// runInbox runs `lighthouse inbox <args>` and returns stdout, stderr and the exit code.
func runInbox(env overviewEnv, args ...string) (string, string, int) {
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newInboxCommand(env))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"inbox"}, args...))
	code := execute(root, &errOut)
	return out.String(), errOut.String(), code
}

func TestInboxCommandText(t *testing.T) {
	cases := []struct {
		name string
		fake *inboxFake
		want string
	}{
		{"filled", &inboxFake{}, "Needs action (2)\n" +
			"o/r#7 Pick one ? A of B?\n" +
			"o/r#8 Too big returned: too big\n" +
			"Needs session (1)\n" +
			"o/r#9 Blocked work\n"},
		{"empty", &inboxFake{empty: true}, "Needs action (0)\nno items\nNeeds session (0)\nno items\n"},
		{"outside the milestone focus", &inboxFake{ranked: true}, "Needs action (2)\n" +
			"o/r#7 Pick one ? A of B?\n" +
			"o/r#8 Too big returned: too big\n" +
			"Needs session (0)\n" +
			"no items\n" +
			"not shown, outside the milestone focus: o/r (1)\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, errOut, code := runInbox(inboxTestEnv(t, c.fake))
			if code != 0 || out != c.want {
				t.Errorf("inbox = %d, %q (stderr %q); want 0, %q", code, out, errOut, c.want)
			}
		})
	}
}

func TestInboxCommandForgeErrorExit1(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name string
		fake *inboxFake
	}{
		{"overview", &inboxFake{overviewErr: boom}},
		{"planning only", &inboxFake{planningErr: boom}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, errOut, code := runInbox(inboxTestEnv(t, c.fake), "--json")
			if code != 1 || !bytes.Contains([]byte(errOut), []byte("boom")) {
				t.Errorf("inbox on a failing forge = %d, %q; want 1 naming the cause", code, errOut)
			}
			if out != "" {
				t.Errorf("inbox on a failing forge wrote stdout %q; want none, never an empty stack", out)
			}
		})
	}
}

func TestInboxCommandNotConfiguredExit1(t *testing.T) {
	_, errOut, code := runInbox(overviewTestEnv(t, "t"))
	if code != 1 || !bytes.Contains([]byte(errOut), []byte("forge not configured")) {
		t.Errorf("inbox without a repo = %d, %q; want 1 naming forge not configured", code, errOut)
	}
}

func TestInboxCommandUsageExit2(t *testing.T) {
	for _, args := range [][]string{{"extra"}, {"--nope"}} {
		if _, _, code := runInbox(inboxTestEnv(t, &inboxFake{}), args...); code != 2 {
			t.Errorf("inbox %v = %d, want 2", args, code)
		}
	}
}

// githubInbox is an inboxFake that says it is GitHub, as forRepo asks.
type githubInbox struct{ *inboxFake }

func (githubInbox) Kind() string { return "github" }

func TestInboxJSONHasSourcesWithUnopenableRepoAsFailed(t *testing.T) {
	broken := repoDir(t, "[forge")
	good := repoDir(t, "[forge]\nrepo = \""+inboxSlug+"\"\n")
	host := hostToml(t, broken, good)
	env := overviewTestEnv(t, "t")
	env.Sources = func(_, _ string, errOut io.Writer) (serveForge, error) {
		o := newForgeOpener(env.Getenv, "")
		o.open = func(forge.Config) (forge.Forge, error) { return githubInbox{&inboxFake{}}, nil }
		return servedReposWith(host, "", o, errOut)
	}
	before := time.Now()
	out, errOut, code := runInbox(env, "--json")
	after := time.Now()
	if code != 0 {
		t.Fatalf("inbox --json = %d, stderr %q; want 0 with the broken repo skipped", code, errOut)
	}
	if skip := "lighthouse: skip " + broken + ": "; !strings.HasPrefix(errOut, skip) {
		t.Errorf("stderr = %q, want the line %q…", errOut, skip)
	}
	requireSources(t, out, before, after,
		wantSource{broken, priorities.StateFailed, "lighthouse.toml"}, wantSource{inboxSlug, priorities.StateReady, ""})
}
