package dependabotrepair_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/scheduled/dependabotrepair"
)

// Classification: io (the forge, faked in memory). These tests fail if the job opens an issue for
// a PR that is not a red same-repo Dependabot PR, opens a second issue for one PR, leaves the
// marker on an old head SHA, closes an issue while checks are pending or a run is open, or
// gates a slot without a red PR through.

const bot = "lh-bot"

// fakeForge is the part of forge.Forge the job touches, in memory.
type fakeForge struct {
	forge.Forge
	kind      string
	changes   []forge.Change
	prs       map[string][]forge.PR // by head branch
	checks    map[int][]forge.Check
	issues    []forge.Issue
	labels    []string
	board     map[int]string // issue number to status
	listErr   error
	created   []forge.NewIssue
	closed    map[int]string // issue number to comment
	edited    int
	nextIssue int
}

func newFake() *fakeForge {
	return &fakeForge{kind: "github", prs: map[string][]forge.PR{}, checks: map[int][]forge.Check{},
		board: map[int]string{}, closed: map[int]string{}, nextIssue: 100}
}

func (f *fakeForge) Kind() string                          { return f.kind }
func (f *fakeForge) Login(context.Context) (string, error) { return bot, nil }
func (f *fakeForge) ListChanges(context.Context, string) ([]forge.Change, error) {
	return f.changes, f.listErr
}
func (f *fakeForge) BranchPRs(_ context.Context, b string) ([]forge.PR, error) { return f.prs[b], nil }
func (f *fakeForge) Checks(_ context.Context, n int) ([]forge.Check, error)    { return f.checks[n], nil }
func (f *fakeForge) ListIssues(_ context.Context, fl forge.IssueFilter) ([]forge.Issue, error) {
	var out []forge.Issue
	for _, is := range f.issues {
		if is.State == fl.State && slices.Contains(is.Labels, fl.Label) {
			out = append(out, is)
		}
	}
	return out, nil
}
func (f *fakeForge) Labels(context.Context) ([]string, error) { return f.labels, nil }
func (f *fakeForge) CreateLabel(_ context.Context, name, _ string) error {
	f.labels = append(f.labels, name)
	return nil
}
func (f *fakeForge) CreateIssue(_ context.Context, in forge.NewIssue) (forge.Issue, error) {
	f.nextIssue++
	f.created = append(f.created, in)
	is := forge.Issue{Number: f.nextIssue, Title: in.Title, Body: in.Body, Labels: in.Labels, State: "open", Author: bot}
	f.issues = append(f.issues, is)
	return is, nil
}
func (f *fakeForge) EditIssue(_ context.Context, n int, e forge.IssueEdit) (forge.Issue, error) {
	f.edited++
	for i := range f.issues {
		if f.issues[i].Number == n && e.Body != nil {
			f.issues[i].Body = *e.Body
			return f.issues[i], nil
		}
	}
	return forge.Issue{}, errors.New("no such issue")
}
func (f *fakeForge) IssueItem(_ context.Context, n int) (forge.BoardItem, bool, error) {
	if _, ok := f.board[n]; !ok {
		return forge.BoardItem{}, false, nil
	}
	return forge.BoardItem{ItemID: "i"}, true, nil
}
func (f *fakeForge) AddToBoard(_ context.Context, n int) (forge.BoardItem, error) {
	f.board[n] = ""
	return forge.BoardItem{ItemID: "item", Issue: n}, nil
}
func (f *fakeForge) SetStatus(_ context.Context, it forge.BoardItem, s string) error {
	f.board[it.Issue] = s
	return nil
}
func (f *fakeForge) CloseIssue(_ context.Context, n int, c string) error {
	f.closed[n] = c
	for i := range f.issues {
		if f.issues[i].Number == n {
			f.issues[i].State = "closed"
		}
	}
	return nil
}

// addPR registers a Dependabot PR as the forge lists it.
func (f *fakeForge) addPR(n int, author, ref, sha, state, checks string, cross bool) {
	f.changes = append(f.changes, forge.Change{Number: n, Title: "Bump foo", Author: author, HeadRef: ref, State: "open"})
	f.prs[ref] = []forge.PR{{Number: n, State: state, HeadSHA: sha, HeadRef: ref, Checks: checks, CrossRepo: cross,
		URL: "https://example.test/pull/" + strconv.Itoa(n)}}
}

func job(t *testing.T) scheduled.Direct {
	t.Helper()
	j, ok := scheduled.Lookup(dependabotrepair.Name)
	if !ok {
		t.Fatal("dependabot-repair is not registered")
	}
	d, ok := j.(scheduled.Direct)
	if !ok {
		t.Fatalf("job %T is no scheduled.Direct", j)
	}
	return d
}

func env(f *fakeForge, locale string, history ...runs.Row) scheduled.Env {
	return scheduled.Env{Repo: repoconfig.Repo{Slug: "o/r", Language: locale}, Forge: f, Now: time.Now(), History: history}
}

func (f *fakeForge) addRed(n int, sha string) {
	f.addPR(n, "dependabot[bot]", "dependabot/go_modules/foo-1.2", sha, "OPEN", "FAILURE", false)
	f.checks[n] = []forge.Check{{Name: "test", Bucket: "fail"}, {Name: "lint", Bucket: "pass"}}
}

func TestGateSkipsWithoutRedPR(t *testing.T) {
	f := newFake()
	f.addPR(1, "dependabot[bot]", "dependabot/npm/a", "s1", "OPEN", "SUCCESS", false)
	f.addPR(2, "octocat", "feature/x", "s2", "OPEN", "FAILURE", false)
	v, err := job(t).Gate(context.Background(), env(f, "nl"))
	if err != nil || v.Skip != "no red dependabot PR" {
		t.Fatalf("Gate = %+v, %v; want skip no red dependabot PR", v, err)
	}
	if len(f.created) != 0 {
		t.Errorf("created %d issues, want 0", len(f.created))
	}
}

func TestGateSkipsOnGitLab(t *testing.T) {
	f := newFake()
	f.kind = "gitlab"
	v, err := job(t).Gate(context.Background(), env(f, "nl"))
	if err != nil || v.Skip != "no dependabot on gitlab" {
		t.Fatalf("Gate = %+v, %v; want skip no dependabot on gitlab", v, err)
	}
}

func TestGateErrorsWhenForgeFails(t *testing.T) {
	f := newFake()
	f.listErr = errors.New("boom")
	v, err := job(t).Gate(context.Background(), env(f, "nl"))
	if err == nil || v.Skip != "" {
		t.Fatalf("Gate = %+v, %v; want an error and no skip", v, err)
	}
}

func TestGateRunsForRedPR(t *testing.T) {
	f := newFake()
	f.addRed(7, "sha1")
	v, err := job(t).Gate(context.Background(), env(f, "nl"))
	if err != nil || v.Skip != "" {
		t.Fatalf("Gate = %+v, %v; want a run", v, err)
	}
}

func TestRunCreatesIssueForRedPR(t *testing.T) {
	for _, locale := range []string{"nl", "en"} {
		f := newFake()
		f.addRed(7, "sha1")
		if err := job(t).Run(context.Background(), nil, env(f, locale)); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if len(f.created) != 1 {
			t.Fatalf("%s: created %d issues, want 1", locale, len(f.created))
		}
		in := f.created[0]
		wantTitle := map[string]string{"nl": "Dependabot-PR #7 is rood", "en": "Dependabot PR #7 is red"}[locale]
		if !strings.HasPrefix(in.Title, wantTitle) || !slices.Equal(in.Labels, []string{"dependabot-repair"}) {
			t.Errorf("%s: title %q labels %v", locale, in.Title, in.Labels)
		}
		m, ok := dependabotrepair.ParseMarker(in.Body)
		if !ok || m.PR != 7 || m.SHA != "sha1" || m.Ref != "dependabot/go_modules/foo-1.2" {
			t.Errorf("%s: marker %+v ok=%v", locale, m, ok)
		}
		if !strings.Contains(in.Body, "[dependabot skip]") || !strings.Contains(in.Body, "https://example.test/pull/7") ||
			!strings.Contains(in.Body, "Bump foo") || !strings.Contains(in.Body, "test") {
			t.Errorf("%s: body lacks link, title, failing check or the dependabot-skip rule:\n%s", locale, in.Body)
		}
		if locale == "nl" && !strings.Contains(in.Body, "Gebruik geen [dependabot skip] in een commit.") {
			t.Errorf("nl body lacks the forbidding sentence:\n%s", in.Body)
		}
		if locale == "en" && !strings.Contains(in.Body, "Do not use [dependabot skip] in a commit.") {
			t.Errorf("en body lacks the forbidding sentence:\n%s", in.Body)
		}
		if !strings.Contains(in.Body, "🤖") {
			t.Errorf("%s: body lacks the question marker", locale)
		}
		if f.board[101] != "Controller" {
			t.Errorf("%s: board status = %q, want Controller", locale, f.board[101])
		}
		if !slices.Contains(f.labels, "dependabot-repair") {
			t.Errorf("%s: label not created", locale)
		}
	}
}

func TestRunIgnoresForkAndOtherAuthor(t *testing.T) {
	f := newFake()
	f.addPR(1, "dependabot[bot]", "dependabot/npm/fork", "s1", "OPEN", "FAILURE", true)
	f.addPR(2, "octocat", "dependabot/npm/other", "s2", "OPEN", "FAILURE", false)
	if err := job(t).Run(context.Background(), nil, env(f, "nl")); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 0 {
		t.Errorf("created %d issues, want 0", len(f.created))
	}
}

func TestRunTwiceMakesOneIssue(t *testing.T) {
	f := newFake()
	f.addRed(7, "sha1")
	for range 2 {
		if err := job(t).Run(context.Background(), nil, env(f, "nl")); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.created) != 1 {
		t.Errorf("created %d issues, want 1", len(f.created))
	}
}

func TestRunUpdatesMarkerOnNewSHA(t *testing.T) {
	f := newFake()
	f.addRed(7, "sha1")
	if err := job(t).Run(context.Background(), nil, env(f, "nl")); err != nil {
		t.Fatal(err)
	}
	f.prs["dependabot/go_modules/foo-1.2"][0].HeadSHA = "sha2"
	if err := job(t).Run(context.Background(), nil, env(f, "nl")); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 1 || f.edited != 1 {
		t.Fatalf("created %d, edited %d; want 1 and 1", len(f.created), f.edited)
	}
	m, ok := dependabotrepair.ParseMarker(f.issues[0].Body)
	if !ok || m.SHA != "sha2" || m.PR != 7 {
		t.Errorf("marker after update = %+v ok=%v", m, ok)
	}
	if !strings.Contains(f.issues[0].Body, "[dependabot skip]") {
		t.Error("the rest of the body was lost in the update")
	}
}

func TestRunPutsIssueOffBoardBackOnBoard(t *testing.T) {
	f := newFake()
	f.addRed(7, "sha1")
	if err := job(t).Run(context.Background(), nil, env(f, "nl")); err != nil {
		t.Fatal(err)
	}
	delete(f.board, 101)
	if err := job(t).Run(context.Background(), nil, env(f, "nl")); err != nil {
		t.Fatal(err)
	}
	if f.board[101] != "Controller" {
		t.Errorf("board status = %q, want Controller", f.board[101])
	}
}

// settle makes a red run, then flips the PR to state and checks, with history for the run.
func settle(t *testing.T, state, checks string, history ...runs.Row) *fakeForge {
	t.Helper()
	f := newFake()
	f.addRed(7, "sha1")
	if err := job(t).Run(context.Background(), nil, env(f, "nl")); err != nil {
		t.Fatal(err)
	}
	f.prs["dependabot/go_modules/foo-1.2"][0].State = state
	f.prs["dependabot/go_modules/foo-1.2"][0].Checks = checks
	if err := job(t).Run(context.Background(), nil, env(f, "nl", history...)); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestRunClosesIssueOfMergedPR(t *testing.T) {
	f := settle(t, "MERGED", "SUCCESS")
	if c, ok := f.closed[101]; !ok || c == "" {
		t.Errorf("closed = %v, want issue 101 closed with a comment", f.closed)
	}
}

func TestRunClosesIssueOfClosedPR(t *testing.T) {
	f := settle(t, "CLOSED", "FAILURE")
	if c, ok := f.closed[101]; !ok || c == "" {
		t.Errorf("closed = %v, want issue 101 closed with a comment", f.closed)
	}
}

func TestRunClosesIssueOfGreenPR(t *testing.T) {
	f := settle(t, "OPEN", "SUCCESS")
	if c, ok := f.closed[101]; !ok || c == "" {
		t.Errorf("closed = %v, want issue 101 closed with a comment", f.closed)
	}
}

func TestRunKeepsIssueWhileChecksPending(t *testing.T) {
	for _, checks := range []string{"PENDING", "UNKNOWN", ""} {
		if f := settle(t, "OPEN", checks); len(f.closed) != 0 {
			t.Errorf("checks %q: closed %v, want none", checks, f.closed)
		}
	}
}

func TestRunKeepsIssueWithOpenRun(t *testing.T) {
	f := settle(t, "MERGED", "SUCCESS", runs.Row{Issue: 101, Open: true})
	if len(f.closed) != 0 {
		t.Errorf("closed %v, want none while a run is open", f.closed)
	}
}

func TestGateRunsToCloseSettledIssue(t *testing.T) {
	f := settle(t, "MERGED", "SUCCESS", runs.Row{Issue: 101, Open: true})
	v, err := job(t).Gate(context.Background(), env(f, "nl"))
	if err != nil || v.Skip != "" {
		t.Fatalf("Gate = %+v, %v; want a run for the settled issue", v, err)
	}
}

func TestParseMarkerRejects(t *testing.T) {
	good := dependabotrepair.Marker{Kind: "dependabot-repair", Version: 1, PR: 7, SHA: "s", Ref: "dependabot/x"}
	if m, ok := dependabotrepair.ParseMarker(good.String() + "\n\ntext"); !ok || m != good {
		t.Fatalf("round trip = %+v ok=%v", m, ok)
	}
	for name, body := range map[string]string{
		"no ref":     dependabotrepair.Marker{Kind: "dependabot-repair", Version: 1, PR: 7, SHA: "s"}.String(),
		"no sha":     dependabotrepair.Marker{Kind: "dependabot-repair", Version: 1, PR: 7, Ref: "r"}.String(),
		"no pr":      dependabotrepair.Marker{Kind: "dependabot-repair", Version: 1, SHA: "s", Ref: "r"}.String(),
		"other kind": dependabotrepair.Marker{Kind: "architecture-scan", Version: 1, PR: 7, SHA: "s", Ref: "r"}.String(),
		"line 2":     "intro\n" + good.String(),
		"garbage":    "<!-- lighthouse: {nope -->",
	} {
		if _, ok := dependabotrepair.ParseMarker(body); ok {
			t.Errorf("%s: parsed, want rejected", name)
		}
	}
}
