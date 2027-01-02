package priorities

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

// fakeForge serves one Planning; the embedded nil Forge panics on any other call, and
// BoardItems must never be called.
type fakeForge struct {
	forge.Forge
	t        *testing.T
	planning forge.Planning
	err      error
}

func (f *fakeForge) Planning(context.Context) (forge.Planning, error) {
	return f.planning, f.err
}

func (f *fakeForge) BoardItems(context.Context) ([]forge.BoardItem, error) {
	f.t.Fatal("Build must not read the board")
	return nil, nil
}

func (f *fakeForge) BoardStatuses(ctx context.Context) ([]forge.BoardItem, error) {
	return f.BoardItems(ctx)
}

func TestBuildJoinsStatusInMemory(t *testing.T) {
	src := &fakeForge{t: t, planning: forge.Planning{
		Issues: []forge.PlanIssue{
			{Number: 1, Title: "one", URL: "u1", Milestone: &forge.Milestone{Number: 7, Title: "M", State: "open", URL: "<fake-url>"}},
			{Number: 2, Title: "two", URL: "u2"},
			{Number: 3, Title: "three", URL: "u3", Milestone: &forge.Milestone{Number: 8, Title: "Old", State: "closed"}},
		},
		Milestones: []forge.MilestoneCount{{Milestone: forge.Milestone{Number: 7, Title: "M", Description: "d", URL: "<fake-url>"}, Open: 3, Done: 4}},
	}}
	statuses := []overview.IssueStatus{{Repo: "o/a", Issue: 1, Status: "Controller"}, {Repo: "o/b", Issue: 2, Status: "Other"}}

	got, err := Build(context.Background(), []Source{{Slug: "o/a", Src: src}}, overview.Overview{Statuses: statuses})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(got) != 1 || got[0].Slug != "o/a" || len(got[0].Issues) != 3 {
		t.Fatalf("Build = %+v", got)
	}
	i1, i2 := got[0].Issues[0], got[0].Issues[1]
	if i1.Status != "Controller" {
		t.Errorf("issue 1 status = %q, want Controller", i1.Status)
	}
	if i2.Status != "" {
		t.Errorf("issue 2 (status only in another repo) = %q, want empty", i2.Status)
	}
	if i1.Milestone == nil || *i1.Milestone != (MilestoneRef{Number: 7, Title: "M", State: "open", URL: "<fake-url>"}) || i2.Milestone != nil {
		t.Errorf("milestones = %+v, %+v", i1.Milestone, i2.Milestone)
	}
	if i3 := got[0].Issues[2]; i3.Milestone == nil || i3.Milestone.URL != "" {
		t.Errorf("issue 3 milestone without URL = %+v, want URL empty", i3.Milestone)
	}
	if want := (Milestone{Number: 7, Title: "M", Description: "d", URL: "<fake-url>", Open: 3, Done: 4, Closed: []ClosedIssue{}}); len(got[0].Milestones) != 1 || !reflect.DeepEqual(got[0].Milestones[0], want) {
		t.Errorf("milestones = %+v, want %+v", got[0].Milestones, want)
	}
}

func TestBuildNeverCallsBoardItems(t *testing.T) {
	src := &fakeForge{t: t}
	if _, err := Build(context.Background(), []Source{{Slug: "o/a", Src: src}}, overview.Overview{}); err != nil {
		t.Fatalf("Build: %v", err)
	}
}

func TestBuildFailsNamingTheRepoWhenOneRepoFails(t *testing.T) {
	boom := errors.New("boom")
	ok := &fakeForge{t: t}
	bad := &fakeForge{t: t, err: boom}
	got, err := Build(context.Background(), []Source{{Slug: "o/ok", Src: ok}, {Slug: "o/bad", Src: bad}}, overview.Overview{})
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "o/bad") {
		t.Errorf("err = %v, want boom naming o/bad", err)
	}
	if got != nil {
		t.Errorf("partial result = %+v, want none", got)
	}
}

func TestBuildNoSourcesIsErrNotConfigured(t *testing.T) {
	if _, err := Build(context.Background(), nil, overview.Overview{}); !errors.Is(err, forge.ErrNotConfigured) {
		t.Errorf("err = %v, want ErrNotConfigured", err)
	}
}

func TestBuildOpenBlockerInOtherRepoKeepsItsRepo(t *testing.T) {
	src := &fakeForge{t: t, planning: forge.Planning{Issues: []forge.PlanIssue{
		{Number: 1, BlockedBy: []forge.Blocker{{Repo: "o/other", Issue: 9, State: "OPEN"}}},
	}}}
	got, err := Build(context.Background(), []Source{{Slug: "o/a", Src: src}}, overview.Overview{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if b := got[0].Issues[0].BlockedBy; len(b) != 1 || b[0] != (Blocker{Repo: "o/other", Issue: 9}) {
		t.Errorf("BlockedBy = %+v, want o/other#9", b)
	}
}

func TestBuildLabelKeyOpenQuestionAndClosed(t *testing.T) {
	labels := repoconfig.Labels{NeedsSession: "needs-session", BlockedIssue: "blocked"}
	src := &fakeForge{t: t, planning: forge.Planning{
		Issues: []forge.PlanIssue{
			{Number: 1, Labels: []string{"needs-session"}},
			{Number: 2, Labels: []string{"blocked", "needs-session"}}, // Keys order: needs_session first
			{Number: 3, Labels: []string{"unrelated"}},
			{Number: 4, Labels: []string{""}},
			{Number: 5},
		},
		Milestones: []forge.MilestoneCount{{Milestone: forge.Milestone{Number: 7, Title: "M"}, Done: 1,
			Closed: []forge.ClosedIssue{{Number: 9, Title: "nine", URL: "u9"}}}},
	}}
	ov := overview.Overview{Questions: []overview.Question{{Repo: "o/a", Number: 5, Need: "do"}, {Repo: "o/other", Number: 1, Need: "decide"}}}

	got, err := Build(context.Background(), []Source{{Slug: "o/a", Src: src, Labels: labels}}, ov)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	var keys [][]string
	var questions []bool
	var needs []string
	for _, i := range got[0].Issues {
		keys = append(keys, i.Labels)
		questions = append(questions, i.OpenQuestion)
		needs = append(needs, i.QuestionNeed)
	}
	// Never nil, so the JSON holds [] and not null.
	if want := [][]string{{"needs_session"}, {"needs_session", "blocked_issue"}, {}, {}, {}}; !reflect.DeepEqual(keys, want) {
		t.Errorf("labels = %#v, want %#v", keys, want)
	}
	if want := []bool{false, false, false, false, true}; !reflect.DeepEqual(questions, want) {
		t.Errorf("open questions = %v, want %v (only o/a#5; o/other#1 is another repo)", questions, want)
	}
	if want := []string{"", "", "", "", "do"}; !reflect.DeepEqual(needs, want) {
		t.Errorf("question needs = %q, want %q (only o/a#5 asks, for do)", needs, want)
	}
	if want := []ClosedIssue{{Number: 9, Title: "nine", URL: "u9"}}; !reflect.DeepEqual(got[0].Milestones[0].Closed, want) {
		t.Errorf("Closed = %+v, want %+v", got[0].Milestones[0].Closed, want)
	}
}

// Every axis shows: a blockade next to needs_session does not hide the needs_session key.
func TestBuildLabelsNeedsSessionBesideBlockedExternal(t *testing.T) {
	labels := repoconfig.Labels{NeedsSession: "needs-session", BlockedExternal: "blocked-external"}
	src := &waitForge{planning: forge.Planning{Issues: []forge.PlanIssue{
		{Number: 1, Labels: []string{"needs-session", "blocked-external"}},
	}}}
	got, err := Build(context.Background(), []Source{{Slug: "o/a", Src: src, Labels: labels}}, overview.Overview{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if want := []string{"needs_session", "blocked_external"}; !reflect.DeepEqual(got[0].Issues[0].Labels, want) {
		t.Errorf("labels = %v, want %v", got[0].Issues[0].Labels, want)
	}
}

func TestBuildEmptyLabelNameNeverMatches(t *testing.T) {
	src := &fakeForge{t: t, planning: forge.Planning{Issues: []forge.PlanIssue{{Number: 1, Labels: []string{""}}}}}
	got, err := Build(context.Background(), []Source{{Slug: "o/a", Src: src}}, overview.Overview{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if l := got[0].Issues[0].Labels; l == nil || len(l) != 0 {
		t.Errorf("labels = %#v, want empty non-nil: an empty configured name matches nothing", l)
	}
}

// A closed issue (Review Focus 5) reaches the API only as a ClosedIssue of a milestone, which
// carries no labels and no blocked_by, whatever labels the closed issue had.
func TestBuildClosedIssueCarriesNoLabels(t *testing.T) {
	src := &fakeForge{t: t, planning: forge.Planning{
		Milestones: []forge.MilestoneCount{{Milestone: forge.Milestone{Number: 7, Title: "M"}, Done: 1,
			Closed: []forge.ClosedIssue{{Number: 9, Title: "nine", URL: "u9"}}}},
	}}
	labels := repoconfig.Labels{BlockedIssue: "blocked"}
	got, err := Build(context.Background(), []Source{{Slug: "o/a", Src: src, Labels: labels}}, overview.Overview{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	raw, err := json.Marshal(got[0].Milestones[0].Closed)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "labels") || strings.Contains(string(raw), "blocked_by") {
		t.Errorf("closed = %s, want no labels and no blocked_by", raw)
	}
}

const (
	planRepo   = "o/a"
	planStatus = "Controller"
)

func planFixture(t *testing.T) *fakeForge {
	return &fakeForge{t: t, planning: forge.Planning{Issues: []forge.PlanIssue{
		{Number: 1, Title: "one"}, {Number: 2, Title: "two"},
	}}}
}

func TestPlanLeavesStatusEmpty(t *testing.T) {
	got, err := Plan(context.Background(), Source{Slug: planRepo, Src: planFixture(t)})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if got.Slug != planRepo || len(got.Issues) != 2 {
		t.Fatalf("Plan = %+v", got)
	}
	for _, i := range got.Issues {
		if i.Status != "" || i.OpenQuestion || i.QuestionNeed != "" {
			t.Errorf("issue %d = %+v, want no status or question", i.Number, i)
		}
	}
}

func TestJoinSetsStatusAndQuestionOfOwnRepoOnly(t *testing.T) {
	r, _ := Plan(context.Background(), Source{Slug: planRepo, Src: planFixture(t)})
	ov := overview.Overview{
		Statuses:  []overview.IssueStatus{{Repo: planRepo, Issue: 1, Status: planStatus}, {Repo: "o/b", Issue: 2, Status: "Other"}},
		Questions: []overview.Question{{Repo: planRepo, Number: 2, Need: "do"}, {Repo: "o/b", Number: 1, Need: "decide"}},
	}
	got := Join(r, ov)
	i1, i2 := got.Issues[0], got.Issues[1]
	if i1.Status != planStatus || i1.OpenQuestion {
		t.Errorf("issue 1 = %+v, want status Controller, no question", i1)
	}
	if i2.Status != "" || !i2.OpenQuestion || i2.QuestionNeed != "do" {
		t.Errorf("issue 2 = %+v, want no status, question do", i2)
	}
}

func TestJoinDoesNotMutateInput(t *testing.T) {
	r, _ := Plan(context.Background(), Source{Slug: planRepo, Src: planFixture(t)})
	Join(r, overview.Overview{Statuses: []overview.IssueStatus{{Repo: planRepo, Issue: 1, Status: planStatus}}})
	if r.Issues[0].Status != "" {
		t.Errorf("input issue status = %q, want empty", r.Issues[0].Status)
	}
}

// Classification: pure-logic. Fails when applyWeights ignores the blocked_external key: #3 waits
// on #1 (ordinary) and #2 (stuck), so #2 gets all of its value and #1 nothing (same table as
// dispatch TestWeightsExternalTable, with the configured label name).
func TestBuildWeightsStuckWork(t *testing.T) {
	ms := &forge.Milestone{Number: 10, Title: "M", State: "open", Description: "Priority: 1"}
	blocker := func(n int) forge.Blocker { return forge.Blocker{Repo: "o/a", Issue: n, State: "OPEN"} }
	src := &waitForge{planning: forge.Planning{
		Milestones: []forge.MilestoneCount{{Milestone: *ms}},
		Issues: []forge.PlanIssue{
			{Number: 1, Milestone: ms},
			{Number: 2, Milestone: ms, Labels: []string{"stuck-elsewhere"}},
			{Number: 3, Milestone: ms, BlockedBy: []forge.Blocker{blocker(1), blocker(2)}},
			{Number: 4, Milestone: ms, BlockedBy: []forge.Blocker{blocker(1)}},
		}}}
	labels := repoconfig.Labels{BlockedExternal: "stuck-elsewhere"}
	got, err := Build(context.Background(), []Source{{Slug: "o/a", Src: src, Labels: labels}}, overview.Overview{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	weights := map[int]float64{}
	for _, i := range got[0].Issues {
		weights[i.Number] = i.PrioWeight
	}
	if want := map[int]float64{1: 2, 2: 2, 3: 1, 4: 1}; !reflect.DeepEqual(weights, want) {
		t.Errorf("weights = %v, want %v", weights, want)
	}
}

// Classification: pure-logic. Fails when Join drops OpenPR or takes it from another repo.
func TestJoinSetsOpenPROfOwnRepoOnly(t *testing.T) {
	r, _ := Plan(context.Background(), Source{Slug: planRepo, Src: planFixture(t)})
	ov := overview.Overview{Statuses: []overview.IssueStatus{
		{Repo: planRepo, Issue: 1, Status: planStatus, OpenPR: true}, {Repo: "o/b", Issue: 2, OpenPR: true}}}
	got := Join(r, ov)
	if !got.Issues[0].OpenPR || got.Issues[1].OpenPR {
		t.Errorf("open_pr = %v, %v; want true, false", got.Issues[0].OpenPR, got.Issues[1].OpenPR)
	}
}

// waitForge serves Planning, Comments and Role for the wait date tests and counts the Comments calls.
type waitForge struct {
	forge.Forge
	planning forge.Planning
	comments map[int][]protocol.Comment
	roles    map[string]string
	roleErr  error
	// commentsErr is the error of Comments per issue number.
	commentsErr map[int]error
	calls       []int
}

func (f *waitForge) Planning(context.Context) (forge.Planning, error) { return f.planning, nil }

func (f *waitForge) Comments(_ context.Context, nr int) ([]protocol.Comment, error) {
	f.calls = append(f.calls, nr)
	if err := f.commentsErr[nr]; err != nil {
		return nil, err
	}
	return f.comments[nr], nil
}

func (f *waitForge) Role(_ context.Context, user string) (string, error) {
	return f.roles[user], f.roleErr
}

func waitComment(author, body string) protocol.Comment {
	return protocol.Comment{Author: author, Body: body}
}

var checkOnMarker = waitdate.Render(waitdate.Wait{Form: waitdate.FormCheckOn, Date: "2027-02-01"})

func buildWait(t *testing.T, f *waitForge) []Issue {
	t.Helper()
	labels := repoconfig.Labels{BlockedExternal: "blocked-external"}
	got, err := Build(context.Background(), []Source{{Slug: "o/a", Src: f, Labels: labels}}, overview.Overview{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return got[0].Issues
}

func TestPlanFillsWaitOfBlockedExternalIssue(t *testing.T) {
	f := &waitForge{
		planning: forge.Planning{Issues: []forge.PlanIssue{
			{Number: 1, Labels: []string{"blocked-external"}},
			{Number: 2},
			{Number: 3, Labels: []string{"blocked-external"}},
		}},
		comments: map[int][]protocol.Comment{
			1: {waitComment("maint", checkOnMarker)},
			3: {waitComment("stranger", checkOnMarker)},
		},
		roles: map[string]string{"maint": "write", "stranger": "read"},
	}
	issues := buildWait(t, f)
	if w := issues[0].Wait; w == nil || *w != (Wait{Form: "check_on", Date: "2027-02-01"}) {
		t.Errorf("issue 1 wait = %+v, want check_on 2027-02-01", w)
	}
	if issues[1].Wait != nil {
		t.Errorf("issue 2 wait = %+v, want nil", issues[1].Wait)
	}
	if issues[2].Wait != nil {
		t.Errorf("issue 3 wait = %+v, want nil: untrusted marker", issues[2].Wait)
	}
	if want := []int{1, 3}; !reflect.DeepEqual(f.calls, want) {
		t.Errorf("Comments called for %v, want %v: none for an issue without the label", f.calls, want)
	}
}

func TestPlanRoleErrorDegradesToNoWait(t *testing.T) {
	f := &waitForge{
		planning: forge.Planning{Issues: []forge.PlanIssue{{Number: 1, Labels: []string{"blocked-external"}}}},
		comments: map[int][]protocol.Comment{1: {waitComment("maint", checkOnMarker)}},
		roleErr:  errors.New("403"),
	}
	issues := buildWait(t, f)
	if issues[0].Wait != nil {
		t.Errorf("wait = %+v, want nil after a Role error", issues[0].Wait)
	}
}

// Red when a failed Comments read fails the build or stops the next issue's wait date.
func TestPlanCommentsErrorDegradesToNoWait(t *testing.T) {
	f := &waitForge{
		planning: forge.Planning{Issues: []forge.PlanIssue{
			{Number: 1, Labels: []string{"blocked-external"}},
			{Number: 2, Labels: []string{"blocked-external"}},
		}},
		comments:    map[int][]protocol.Comment{2: {waitComment("maint", checkOnMarker)}},
		roles:       map[string]string{"maint": "write"},
		commentsErr: map[int]error{1: errors.New("502")},
	}
	issues := buildWait(t, f)
	if issues[0].Wait != nil {
		t.Errorf("issue 1 wait = %+v, want nil after a Comments error", issues[0].Wait)
	}
	if issues[1].Wait == nil {
		t.Error("issue 2 wait = nil, want the check_on date: one error must not stop the next")
	}
}

func TestIssueJSONOmitsWaitWithoutMarker(t *testing.T) {
	b, err := json.Marshal(Issue{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"wait"`) {
		t.Errorf("json = %s, want no wait key", b)
	}
	b, _ = json.Marshal(Issue{Wait: &Wait{Form: "until", Date: "2027-01-01"}})
	if !strings.Contains(string(b), `"wait":{"form":"until","date":"2027-01-01"}`) {
		t.Errorf("json = %s", b)
	}
}

// searchForge is a fakeForge that also links to the issue search of the forge.
type searchForge struct {
	*fakeForge
}

func (searchForge) SearchURL() string { return "https://example.test/o/r/issues?q={q}" }

func TestPlanSetsLabelNamesAndSearchURL(t *testing.T) {
	f := &fakeForge{t: t, planning: forge.Planning{Issues: []forge.PlanIssue{
		{Number: 1, Labels: []string{"bug", "2-area:server"}},
	}}}
	r, err := Plan(context.Background(), Source{Slug: "o/r", Src: searchForge{f}})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Issues[0].LabelNames; !slices.Equal(got, []string{"bug", "2-area:server"}) {
		t.Errorf("LabelNames = %v", got)
	}
	if r.SearchURL != "https://example.test/o/r/issues?q={q}" {
		t.Errorf("SearchURL = %q", r.SearchURL)
	}
}

func TestPlanWithoutSearchLinkerHasEmptySearchURL(t *testing.T) {
	f := &fakeForge{t: t, planning: forge.Planning{Issues: []forge.PlanIssue{{Number: 1}}}}
	r, err := Plan(context.Background(), Source{Slug: "o/r", Src: f})
	if err != nil {
		t.Fatal(err)
	}
	if r.SearchURL != "" {
		t.Errorf("SearchURL = %q, want empty", r.SearchURL)
	}
	if r.Issues[0].LabelNames == nil {
		t.Error("LabelNames is nil, want empty slice")
	}
}
