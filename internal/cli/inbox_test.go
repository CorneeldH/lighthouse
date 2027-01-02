package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/contradiction"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/inbox"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/server"
)

// Classification: cli-output and io (forge). These tests fail when `lighthouse inbox` prints
// other lines than the three groups, shows an empty stack on a failed overview or planning read,
// or exits with another code than 0, 1 or 2.

const inboxNoBoard = "niet gecontroleerd: active-status-with-block — geen board\n" +
	"niet gecontroleerd: blocked-lapsed — geen board\n" +
	"niet gecontroleerd: blocked-without-relation — geen board\n" +
	"niet gecontroleerd: relation-without-label — geen board\n" +
	"niet gecontroleerd: wait-cycle — geen board\n"

const (
	inboxSlug        = "o/r"
	inboxQuestionNr  = 7
	inboxReturnedNr  = 8
	inboxBlockedNr   = 9
	inboxMilestoneNr = 5
	inboxClosedNr    = 10 // the open issue in a closed milestone of inboxFake.contradict
	inboxSessionNr   = 11
)

// inboxFake is a forge with an open question on 7, a returned needs_action issue on 8, a
// blocked needs_session issue on 9 (counted, not listed) and an unblocked one on 11, and milestone #5 (Open 0, Done 1) served by Planning; empty
// serves no issue at all. overviewErr fails the issue
// list, planningErr only the planning.
type inboxFake struct {
	forge.Forge
	empty       bool
	contradict  bool // an open issue in a closed milestone, a finding of the stack Contradictions
	overviewErr error
	planningErr error
}

func (f *inboxFake) Kind() string { return "github" }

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
		{Number: inboxSessionNr, Title: "Shape it", URL: "https://h/11", Labels: []string{l.NeedsSession}},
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
	// Milestone #5 is open, unranked and has no open issue; the blocked issue 9 sits in it.
	empty := forge.MilestoneCount{
		Milestone: forge.Milestone{Number: inboxMilestoneNr, Title: "Pad B", URL: "https://h/m/5", State: "open",
			Description: "### Definition of Done\n- [ ] HR chain runs"},
		Open: 0, Done: 1, Closed: []forge.ClosedIssue{{Number: 1}},
	}
	milestones := []forge.MilestoneCount{empty}
	issues := []forge.PlanIssue{
		{Number: inboxReturnedNr, Title: "Too big", URL: "https://h/8", Labels: []string{l.NeedsAction}},
		{Number: inboxBlockedNr, Title: "Blocked work", URL: "https://h/9", Labels: []string{l.NeedsSession},
			Milestone: &forge.Milestone{Number: inboxMilestoneNr, Title: "Pad B", State: "open"},
			BlockedBy: []forge.Blocker{{Repo: inboxSlug, Issue: 3, State: "OPEN"}}},
		{Number: inboxSessionNr, Title: "Shape it", URL: "https://h/11", Labels: []string{l.NeedsSession}},
	}
	if f.contradict {
		issues = append(issues, forge.PlanIssue{Number: inboxClosedNr, Title: "Old", URL: "https://h/10",
			Milestone: &forge.Milestone{Number: 6, Title: "Done", State: "closed"}})
	}
	return forge.Planning{Milestones: milestones, Issues: issues}, nil
}

// inboxSources serves f as the one repo, with the default labels.
func inboxSources(f forge.Forge) []overview.RepoSource {
	return []overview.RepoSource{{Slug: inboxSlug, Src: f, Labels: repoconfig.DefaultLabels()}}
}

// inboxTestEnv is an overview env whose sources are f instead of host.toml and --repo.
func inboxTestEnv(t *testing.T, f forge.Forge) overviewEnv {
	t.Helper()
	env := overviewTestEnv(t, "t")
	t.Setenv("XDG_STATE_HOME", t.TempDir()) // no runs database: the inbox reads the default path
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
		{"filled", &inboxFake{}, "Needs action now (2)\n" +
			"o/r#7 Pick one ? A of B?\n" +
			"o/r#8 Too big returned: too big\n" +
			"0 verborgen door een blokkade\n" +
			"Needs session now (1)\n" +
			"o/r#11 Shape it\n" +
			"1 verborgen door een blokkade\n" +
			"Milestones without open issues (1)\n" +
			"o/r milestone #5 Pad B https://h/m/5\n" +
			"  - HR chain runs\n" + inboxNoBoard},
		{"empty", &inboxFake{empty: true}, "Needs action now (0)\nno items\n0 verborgen door een blokkade\nNeeds session now (0)\nno items\n0 verborgen door een blokkade\nMilestones without open issues (0)\nno items\n" + inboxNoBoard},
		{"stack Contradictions", &inboxFake{contradict: true}, "Needs action now (2)\n" +
			"o/r#7 Pick one ? A of B?\n" +
			"o/r#8 Too big returned: too big\n" +
			"0 verborgen door een blokkade\n" +
			"Needs session now (1)\n" +
			"o/r#11 Shape it\n" +
			"1 verborgen door een blokkade\n" +
			"Milestones without open issues (1)\n" +
			"o/r milestone #5 Pad B https://h/m/5\n" +
			"  - HR chain runs\n" +
			"Contradictions (1)\n" +
			"#10  closed-milestone  Open issue in een gesloten milestone.\n" +
			"       herstel: lighthouse forge issue edit 10 --milestone <open milestone>\n" + inboxNoBoard},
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

// Production change that turns it red: an empty stack with a hidden count printing "no items"
// instead of the blockade line, or the text view printing the old headings or the old focus line.
func TestWriteStackEmptyWithBlocked(t *testing.T) {
	var out bytes.Buffer
	if err := writeStack(&out, "Needs action now", nil, 3); err != nil {
		t.Fatal(err)
	}
	if want := "Needs action now (0)\n3 verborgen door een blokkade\n"; out.String() != want {
		t.Errorf("writeStack = %q, want %q", out.String(), want)
	}
}

// Production change that turns it red: a flag value other than yes or no accepted, or passed on
// as Any, or the flag not registered.
func TestInboxCommandFilterFlagValidation(t *testing.T) {
	for _, args := range [][]string{{"--milestone", "maybe"}, {"--priority", "1"}, {"--milestone", "Yes"}} {
		_, errOut, code := runInbox(inboxTestEnv(t, &inboxFake{}), args...)
		if code != 1 || !strings.Contains(errOut, "usage: lighthouse inbox") {
			t.Errorf("inbox %v = %d, %q; want 1 with a usage line", args, code, errOut)
		}
	}
	for _, args := range [][]string{{"--milestone", "yes"}, {"--milestone", "no"}, {"--priority", "yes"}, {"--priority", "no"}} {
		if _, errOut, code := runInbox(inboxTestEnv(t, &inboxFake{}), args...); code != 0 {
			t.Errorf("inbox %v = %d, %q; want 0", args, code, errOut)
		}
	}
}

// Production change that turns it red: the text view dropping the unchecked rules, or printing
// the contradictions heading without a finding.
func TestWriteContradictionsStackUnchecked(t *testing.T) {
	unchecked := []contradiction.Unchecked{{Repo: "o/a", Rule: "r3", Reason: "no"}}
	findings := []contradiction.Finding{{Rule: "r1", Issue: 5, Repo: "o/a", Reason: "why", Fix: "do it"}}
	cases := []struct {
		name     string
		findings []contradiction.Finding
		want     string
	}{
		{"unchecked only", nil, "niet gecontroleerd: r3 — no\n"},
		{"both", findings, "Contradictions (1)\n#5  r1  why\n       herstel: do it\nniet gecontroleerd: r3 — no\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := writeContradictionsStack(&out, c.findings, unchecked); err != nil {
				t.Fatal(err)
			}
			if out.String() != c.want {
				t.Errorf("text = %q, want %q", out.String(), c.want)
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

func TestWriteInboxMilestones(t *testing.T) {
	filled := inbox.InboxBody{EmptyMilestones: []inbox.InboxMilestone{
		{Repo: "o/r", Number: 7, Title: "Pad B", URL: "https://x/7", DoD: []string{"HR chain runs"}}}}
	var out bytes.Buffer
	if err := writeInbox(&out, filled); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Milestones without open issues (1)\n", "o/r milestone #7 Pad B https://x/7\n", "  - HR chain runs\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output %q lacks %q", out.String(), want)
		}
	}
	out.Reset()
	if err := writeInbox(&out, inbox.InboxBody{}); err != nil {
		t.Fatal(err)
	}
	if want := "Milestones without open issues (0)\nno items\n"; !strings.HasSuffix(out.String(), want) {
		t.Errorf("empty output %q lacks suffix %q", out.String(), want)
	}
}

func TestInboxCommandJSONHasEmptyMilestones(t *testing.T) {
	out, errOut, code := runInbox(inboxTestEnv(t, &inboxFake{}), "--json")
	if code != 0 {
		t.Fatalf("inbox --json = %d, %q (stderr %q)", code, out, errOut)
	}
	var body inbox.InboxBody
	if err := json.Unmarshal([]byte(out), &body); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	if len(body.EmptyMilestones) != 1 {
		t.Fatalf("empty_milestones = %+v, want one", body.EmptyMilestones)
	}
	m := body.EmptyMilestones[0]
	if m.Number != inboxMilestoneNr || m.Title != "Pad B" || !slices.Equal(m.DoD, []string{"HR chain runs"}) {
		t.Errorf("milestone = %+v, want #5 Pad B with dod [HR chain runs]", m)
	}
}

// activeBlockerFake is a contrFake whose issue has an open blocker, so the run rules need the open
// runs, and a closed milestone, a finding without them.
type activeBlockerFake struct{ contrFake }

func (f *activeBlockerFake) Planning(context.Context) (forge.Planning, error) {
	l := repoconfig.DefaultLabels()
	return forge.Planning{Issues: []forge.PlanIssue{{Number: contrIssue, Labels: []string{l.BlockedIssue}, Milestone: &forge.Milestone{State: "closed"}}}}, nil
}

func (f *activeBlockerFake) BoardItems(context.Context) ([]forge.BoardItem, error) {
	const open = "OPEN"
	return []forge.BoardItem{{Repo: contrSlug, Issue: contrIssue, IssueState: open, Status: "To do",
		BlockedBy: []forge.Blocker{{Repo: contrSlug, Issue: 3, State: open}}}}, nil
}

// The inbox degrades like the server: a repo whose contradictions read fails is one Unchecked
// "all", a repo that did not open too, and an unreadable runs database only leaves the run rules
// unchecked; the other repo still reports.
func TestInboxContradictionsDegradePerRepo(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	dbPath := filepath.Join(state, "lighthouse", "lighthouse.db")
	if err := os.MkdirAll(dbPath, 0o755); err != nil { // a directory: no database can open there
		t.Fatal(err)
	}
	l := repoconfig.DefaultLabels()
	served := serveForge{
		sources: []overview.RepoSource{
			{Slug: "o/bad", Src: &contrFake{planningErr: errors.New("boom")}, Board: true, Labels: l},
			{Slug: contrSlug, Src: &activeBlockerFake{}, Board: true, Labels: l},
		},
		unopenable: []server.Unopenable{{Slug: "o/gone", Reason: "bad toml"}},
	}
	body := withContradictions(context.Background(), served, inbox.InboxBody{})
	if len(body.Contradictions) != 1 || body.Contradictions[0].Rule != "closed-milestone" {
		t.Fatalf("findings = %+v, want the one of %s", body.Contradictions, contrSlug)
	}
	want := []contradiction.Unchecked{
		{Repo: "o/bad", Rule: contradiction.RuleAll, Reason: "lezing mislukt: o/bad: boom"},
		{Repo: contrSlug, Rule: "active-status-with-block", Reason: "open runs niet te lezen"},
		{Repo: contrSlug, Rule: "relation-without-label", Reason: "open runs niet te lezen"},
		{Repo: "o/gone", Rule: contradiction.RuleAll, Reason: "lezing mislukt: bad toml"},
	}
	if !slices.Equal(body.ContradictionsUnchecked, want) {
		t.Fatalf("unchecked = %+v, want %+v", body.ContradictionsUnchecked, want)
	}
}

// Production change that turns it red: loadInbox dropping the filter, so the flags validate but
// change nothing.
func TestInboxCommandFilterChangesOutput(t *testing.T) {
	cases := []struct {
		args []string
		want []string
		not  []string
	}{
		{[]string{"--milestone", "yes"}, []string{"Needs action now (0)\nno items\n0 verborgen", "Needs session now (0)\n1 verborgen"}, []string{"o/r#11", "o/r#7"}},
		{[]string{"--milestone", "no"}, []string{"Needs action now (2)", "Needs session now (1)\no/r#11 Shape it\n0 verborgen"}, nil},
		{[]string{"--priority", "yes"}, []string{"Needs action now (0)", "Needs session now (0)"}, []string{"o/r#11", "o/r#7"}},
	}
	for _, c := range cases {
		out, errOut, code := runInbox(inboxTestEnv(t, &inboxFake{}), c.args...)
		if code != 0 {
			t.Fatalf("inbox %v = %d, %q", c.args, code, errOut)
		}
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("inbox %v output lacks %q:\n%s", c.args, w, out)
			}
		}
		for _, n := range c.not {
			if strings.Contains(out, n) {
				t.Errorf("inbox %v output has %q:\n%s", c.args, n, out)
			}
		}
	}
}
