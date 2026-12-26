package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// realLabels gives every key a name unlike the key, so a mix-up of key and name turns a test red.
const (
	slug       = "o/r"
	keySession = "needs_session"
	keyAction  = "needs_action"
	needDecide = "decide"
	needDo     = "do"
)

var realLabels = map[string]repoconfig.Labels{slug: {
	BlockedIssue: "3-blocked-issue", BlockedExternal: "3-blocked-external",
	NeedsSession: "3-needs-session", NeedsAction: "3-needs-action",
}}

type fixtureCase struct {
	Name     string   `json:"name"`
	Closed   bool     `json:"closed"`
	Labels   []string `json:"labels"`
	Blockers []struct {
		Issue int    `json:"issue"`
		State string `json:"state"`
	} `json:"blockers"`
	OpenQuestion bool `json:"open_question"`
	Want         struct {
		State   string `json:"state"`
		Blocked bool   `json:"blocked"`
	} `json:"want"`
}

// Production change that turns it red: a state rule in Of that differs from issuestate.Of (a
// blocker check of its own, needs_session read from the planning flag instead of the label,
// a question read from the planning issue) puts a case on the wrong stack.
func TestOfMatchesIssueStateCases(t *testing.T) {
	var inAction, inSession int
	for _, c := range loadCases(t) {
		if c.Closed {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			got := caseBody(c)
			checkCase(t, c, got)
			inAction += len(got.NeedsAction)
			inSession += len(got.NeedsSession)
		})
	}
	if inAction == 0 || inSession == 0 {
		t.Fatalf("vacuous: %d items in NeedsAction, %d in NeedsSession", inAction, inSession)
	}
}

func loadCases(t *testing.T) []fixtureCase {
	t.Helper()
	raw, err := os.ReadFile("../../tests/pack/fixtures/issue-state/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []fixtureCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

// caseBody builds the one planning issue of a fixture case and runs Of over it.
func caseBody(c fixtureCase) InboxBody {
	is := priorities.Issue{Number: 7, Title: "t", URL: "u", BlockedBy: []priorities.Blocker{}, Labels: []string{}}
	is.Labels = append(is.Labels, issuestate.Marks(c.Labels, repoconfig.Labels{
		BlockedIssue: "blocked_issue", BlockedExternal: "blocked_external",
		NeedsSession: keySession, NeedsAction: keyAction,
	})...)
	for _, b := range c.Blockers {
		if b.State == "OPEN" {
			is.BlockedBy = append(is.BlockedBy, priorities.Blocker{Repo: slug, Issue: b.Issue})
		}
	}
	var ov overview.Overview
	if c.OpenQuestion {
		ov.Questions = []overview.Question{{Repo: slug, Number: 7, Title: "t", URL: "u", Need: needDecide}}
	}
	return Of([]priorities.Repo{{Slug: slug, Issues: []priorities.Issue{is}}}, ov, realLabels)
}

// checkCase demands the item on exactly the stack the fixture names, with its Blocked flag.
func checkCase(t *testing.T, c fixtureCase, got InboxBody) {
	t.Helper()
	wantAction, wantSession := c.Want.State == keyAction, c.Want.State == keySession
	if (len(got.NeedsAction) == 1) != wantAction || (len(got.NeedsSession) == 1) != wantSession ||
		len(got.NeedsAction)+len(got.NeedsSession) > 1 {
		t.Fatalf("stacks = %+v, want state %s", got, c.Want.State)
	}
	if !wantAction && !wantSession {
		return
	}
	items := append(got.NeedsAction, got.NeedsSession...)
	if items[0].Blocked != c.Want.Blocked {
		t.Errorf("Blocked = %v, want %v", items[0].Blocked, c.Want.Blocked)
	}
}

func q(nr int, need string) overview.Question {
	return overview.Question{Repo: slug, Number: nr, Title: "q", URL: "u", Question: "why?", Need: need, AnswerURL: "a"}
}

// wantNums fails the test when the numbers of a stack differ from want.
func wantNums(t *testing.T, stack string, items []InboxItem, want []int) {
	t.Helper()
	if got := nums(items); !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %v, want %v", stack, got, want)
	}
}

func nums(items []InboxItem) []int {
	out := []int{}
	for _, it := range items {
		out = append(out, it.Number)
	}
	return out
}

// Production change that turns it red: dropping a sort key, reversing the weight, sorting
// Blocked before unblocked in NeedsSession, or sorting unstable on equal keys.
func TestOfOrder(t *testing.T) {
	repos := []priorities.Repo{
		{Slug: slug, Issues: []priorities.Issue{
			{Number: 1, PrioWeight: 5, Labels: []string{keyAction}},
			{Number: 2, PrioWeight: 1}, // decide, low weight
			{Number: 3, PrioWeight: 9}, // do
			{Number: 4, PrioWeight: 1}, // decide, low weight, higher number
			{Number: 5, PrioWeight: 7}, // decide, high weight
			{Number: 11, PrioWeight: 2, Labels: []string{keySession}, BlockedBy: []priorities.Blocker{{Repo: slug, Issue: 99}}},
			{Number: 12, PrioWeight: 1, Labels: []string{keySession}},
			{Number: 13, PrioWeight: 3, Labels: []string{keySession}},
			{Number: 14, PrioWeight: 3, Labels: []string{keySession}},
		}},
		{Slug: "a/z", Issues: []priorities.Issue{{Number: 20, PrioWeight: 1}}},
	}
	labels := map[string]repoconfig.Labels{slug: realLabels[slug], "a/z": realLabels[slug]}
	ov := overview.Overview{Questions: []overview.Question{
		q(2, needDecide), q(3, needDo), q(4, needDecide), q(5, needDecide),
		{Repo: "a/z", Number: 20, Need: needDecide},
	}}
	got := Of(repos, ov, labels)
	// decide: weight 7 (#5), then weight 1 in repo a/z (#20) before o/r, then o/r #2 before #4;
	// do (#3); the label-only needs_action (#1) last.
	wantNums(t, "NeedsAction", got.NeedsAction, []int{5, 20, 2, 4, 3, 1})
	// unblocked first: weight 3 (#13, #14 by number), then 1 (#12); blocked #11 last.
	wantNums(t, "NeedsSession", got.NeedsSession, []int{13, 14, 12, 11})
}

// Production change that turns it red: reading the question from the planning issue instead of
// the overview, or dropping the fallback for an issue the planning does not know.
func TestOfQuestionWithoutPlanningIssue(t *testing.T) {
	ov := overview.Overview{Questions: []overview.Question{
		{Repo: slug, Number: 99, Title: "From question", URL: "https://x/99", Question: "why?", Need: needDo, AnswerURL: "https://x/99#c"},
	}}
	got := Of(nil, ov, realLabels)
	if len(got.NeedsAction) != 1 || len(got.NeedsSession) != 0 {
		t.Fatalf("stacks = %+v", got)
	}
	want := InboxItem{Repo: slug, Number: 99, Title: "From question", URL: "https://x/99", Question: "why?",
		Need: needDo, AnswerURL: "https://x/99#c", BlockedBy: []priorities.Blocker{}, Options: [][]string{}}
	if !reflect.DeepEqual(got.NeedsAction[0], want) {
		t.Errorf("item = %+v, want %+v", got.NeedsAction[0], want)
	}
}

// Production change that turns it red: reading priorities.Issue.OpenQuestion as the question.
func TestOfQuestionComesFromOverviewNotPlanning(t *testing.T) {
	repos := []priorities.Repo{{Slug: slug, Issues: []priorities.Issue{{Number: 1, OpenQuestion: true, QuestionNeed: needDecide}}}}
	got := Of(repos, overview.Overview{}, realLabels)
	if len(got.NeedsAction) != 0 || len(got.NeedsSession) != 0 {
		t.Errorf("stacks = %+v, want empty", got)
	}
}

// Production change that turns it red: leaving the reason of ov.Returned off the item.
func TestOfReturnedReason(t *testing.T) {
	repos := []priorities.Repo{{Slug: slug, Issues: []priorities.Issue{{Number: 4, Title: "t", Labels: []string{keySession}}}}}
	ov := overview.Overview{Returned: []overview.Returned{{Repo: slug, Number: 4, Reason: "reason_permission", Needs: keySession}}}
	got := Of(repos, ov, realLabels)
	if len(got.NeedsSession) != 1 || got.NeedsSession[0].Returned != "reason_permission" {
		t.Fatalf("NeedsSession = %+v", got.NeedsSession)
	}
	if got.NeedsSession[0].Title != "t" {
		t.Errorf("Title = %q, want the planning title", got.NeedsSession[0].Title)
	}
}

// Production change that turns it red: reading only the planning labels for a returned issue.
func TestOfReturnedUnknownToPlanning(t *testing.T) {
	inPlanning := []priorities.Repo{{Slug: slug, Issues: []priorities.Issue{
		{Number: 1, Title: "one", Labels: []string{}}, {Number: 2, Title: "two", Labels: []string{}},
	}}}
	ov := overview.Overview{Returned: []overview.Returned{
		{Repo: slug, Number: 1, Reason: "r1", Needs: keySession},
		{Repo: slug, Number: 2, Reason: "r2", Needs: keyAction},
		{Repo: slug, Number: 3, Title: "three", URL: "u3", Reason: "r3", Needs: keySession},
		{Repo: slug, Number: 4, Title: "four", URL: "u4", Reason: "r4", Needs: keyAction},
	}}
	got := Of(inPlanning, ov, realLabels)
	wantNums(t, "NeedsSession", got.NeedsSession, []int{1, 3})
	wantNums(t, "NeedsAction", got.NeedsAction, []int{2, 4})
	three := got.NeedsSession[1]
	if three.Title != "three" || three.URL != "u3" || three.Returned != "r3" || three.BlockedBy == nil || len(three.BlockedBy) != 0 {
		t.Errorf("item from overview = %+v", three)
	}
}

// Production change that turns it red: putting every returned issue in a stack.
func TestOfReturnedWithoutNeedsIsInNoStack(t *testing.T) {
	repos := []priorities.Repo{{Slug: slug, Issues: []priorities.Issue{{Number: 1}}}}
	ov := overview.Overview{Returned: []overview.Returned{
		{Repo: slug, Number: 1, Reason: "r", Needs: ""}, {Repo: slug, Number: 2, Reason: "r", Needs: ""},
	}}
	got := Of(repos, ov, realLabels)
	if len(got.NeedsAction) != 0 || len(got.NeedsSession) != 0 {
		t.Errorf("stacks = %+v, want empty", got)
	}
}

// Production change that turns it red: dropping the blocker repo, deriving Blocked from the
// blocker list only (the label-only case), or the blocked flag in either stack.
func TestOfBlocked(t *testing.T) {
	repos := []priorities.Repo{{Slug: slug, Issues: []priorities.Issue{
		{Number: 1, Labels: []string{keySession}, BlockedBy: []priorities.Blocker{{Repo: "x/y", Issue: 8}}},
		{Number: 2, Labels: []string{keySession, "blocked_issue"}},
		{Number: 3, Labels: []string{}, BlockedBy: []priorities.Blocker{{Repo: slug, Issue: 9}}},
		{Number: 4, Labels: []string{keySession}},
	}}}
	ov := overview.Overview{Questions: []overview.Question{q(3, needDecide)}}
	got := Of(repos, ov, realLabels)
	by := map[int]InboxItem{}
	for _, it := range append(got.NeedsAction, got.NeedsSession...) {
		by[it.Number] = it
	}
	if len(by) != 4 {
		t.Fatalf("items = %v", by)
	}
	checkBlocked(t, by[1], true, []priorities.Blocker{{Repo: "x/y", Issue: 8}})
	checkBlocked(t, by[2], true, []priorities.Blocker{})                        // label only: never nil, never "#0"
	checkBlocked(t, by[3], false, []priorities.Blocker{{Repo: slug, Issue: 9}}) // needs_action shows no blockade flag
	checkBlocked(t, by[4], false, []priorities.Blocker{})
	if want := []int{3}; !reflect.DeepEqual(nums(got.NeedsAction), want) {
		t.Errorf("NeedsAction = %v, want %v (question + blocker)", nums(got.NeedsAction), want)
	}
}

func checkBlocked(t *testing.T, it InboxItem, blocked bool, by []priorities.Blocker) {
	t.Helper()
	if it.Blocked != blocked || !reflect.DeepEqual(it.BlockedBy, by) {
		t.Errorf("#%d: Blocked=%v BlockedBy=%v, want %v %v", it.Number, it.Blocked, it.BlockedBy, blocked, by)
	}
}

// Production change that turns it red: returning nil slices, which encode as null.
func TestOfEmptyListsAreNotNil(t *testing.T) {
	got := Of(nil, overview.Overview{}, nil)
	if got.NeedsAction == nil || got.NeedsSession == nil || got.NeedsSessionHidden == nil || got.EmptyMilestones == nil || got.Sources == nil ||
		got.Contradictions == nil || got.ContradictionsUnchecked == nil {
		t.Fatalf("nil list: %+v", got)
	}
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"needs_action":[],"needs_session":[],"needs_session_hidden":[],"empty_milestones":[],"sources":[],"contradictions":[],"contradictions_unchecked":[]}`; string(b) != want {
		t.Errorf("json = %s, want %s", b, want)
	}
}

// Production change that turns it red: swallowing an error into an empty body, reading the
// planning when the overview failed, passing another overview on, or dropping the error chain.
func TestLoadErrors(t *testing.T) {
	t.Run("overview error", testLoadOverviewError)
	t.Run("planning error", testLoadPlanningError)
	t.Run("planning gets the overview", testLoadPassesOverview)
}

func testLoadOverviewError(t *testing.T) {
	called := false
	got, err := Load(context.Background(), nil,
		func(context.Context) (overview.Overview, error) { return overview.Overview{}, forge.ErrNotConfigured },
		func(context.Context, overview.Overview) ([]priorities.Repo, error) { called = true; return nil, nil })
	if !errors.Is(err, forge.ErrNotConfigured) {
		t.Errorf("err = %v, want ErrNotConfigured", err)
	}
	if called {
		t.Error("readPriorities was called after an overview error")
	}
	if !reflect.DeepEqual(got, InboxBody{}) {
		t.Errorf("body = %+v, want zero", got)
	}
}

func testLoadPlanningError(t *testing.T) {
	boom := errors.New("boom")
	got, err := Load(context.Background(), nil, okOverview,
		func(context.Context, overview.Overview) ([]priorities.Repo, error) { return nil, boom })
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want boom", err)
	}
	if !reflect.DeepEqual(got, InboxBody{}) {
		t.Errorf("body = %+v, want zero", got)
	}
}

func testLoadPassesOverview(t *testing.T) {
	var seen overview.Overview
	got, err := Load(context.Background(), realLabels, okOverview,
		func(_ context.Context, o overview.Overview) ([]priorities.Repo, error) { seen = o; return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := okOverview(context.Background()); !reflect.DeepEqual(seen, want) {
		t.Errorf("readPriorities got %+v, want %+v", seen, want)
	}
	if len(got.NeedsAction) != 1 {
		t.Errorf("body = %+v, want the question", got)
	}
}

func okOverview(context.Context) (overview.Overview, error) {
	return overview.Overview{Questions: []overview.Question{q(1, needDecide)}}, nil
}

// Production change that turns it red: dropping the seen-check for issues only the overview
// knows, which lists an issue with a question and a give-back twice.
func TestOfQuestionAndReturnedOnceWhenUnknownToPlanning(t *testing.T) {
	ov := overview.Overview{
		Questions: []overview.Question{q(9, needDecide)},
		Returned:  []overview.Returned{{Repo: slug, Number: 9, Reason: "r", Needs: keySession}},
	}
	got := Of(nil, ov, realLabels)
	if want := []int{9}; !reflect.DeepEqual(nums(got.NeedsAction), want) || len(got.NeedsSession) != 0 {
		t.Fatalf("stacks = %+v, want #9 once in NeedsAction", got)
	}
	if got.NeedsAction[0].Returned != "r" || got.NeedsAction[0].Question != "why?" {
		t.Errorf("item = %+v, want question and reason joined", got.NeedsAction[0])
	}
}

// Production change that turns it red: guessing a needs label name for a repo without labels,
// which puts the issue on a stack the status model does not give it.
func TestOfReturnedWithoutRepoLabelsIsInNoStack(t *testing.T) {
	ov := overview.Overview{Returned: []overview.Returned{{Repo: "other/repo", Number: 1, Reason: "r", Needs: keySession}}}
	got := Of(nil, ov, realLabels)
	if len(got.NeedsAction) != 0 || len(got.NeedsSession) != 0 {
		t.Errorf("stacks = %+v, want empty", got)
	}
}

// The repos of the per-repo focus test, one per kind of focus.
const (
	repoRanked   = "z/ranked"
	repoPlain    = "a/plain"
	repoUnranked = "m/unranked"
)

func ms(nr int, desc string) priorities.Milestone {
	return priorities.Milestone{Number: nr, Title: "m", Description: desc, Closed: []priorities.ClosedIssue{}}
}

func inMs(nr, milestone int, labels ...string) priorities.Issue {
	is := priorities.Issue{Number: nr, BlockedBy: []priorities.Blocker{}, Labels: append([]string{}, labels...)}
	if milestone > 0 {
		is.Milestone = &priorities.MilestoneRef{Number: milestone, State: "open"}
	}
	return is
}

// Production change that turns it red: filtering needs_session on the milestones of all repos
// together instead of per repo, keeping an issue without a milestone where the repo ranks its
// milestones, dropping the fallback to every milestone or to every issue, filtering the
// needs_action stack too, or not counting what the filter hides.
func TestOfNeedsSessionFollowsMilestoneFocus(t *testing.T) {
	cases := []struct {
		name       string
		milestones []priorities.Milestone
		issues     []priorities.Issue
		wantShown  []int
		wantHidden []HiddenCount
	}{
		{
			name:       "ranked milestones: only their issues",
			milestones: []priorities.Milestone{ms(1, "Priority: 1"), ms(2, "no rank")},
			issues:     []priorities.Issue{inMs(10, 1, keySession), inMs(11, 2, keySession), inMs(12, 0, keySession)},
			wantShown:  []int{10},
			wantHidden: []HiddenCount{{Repo: slug, Count: 2}},
		},
		{
			name:       "milestones without a rank: issues of every open milestone",
			milestones: []priorities.Milestone{ms(1, ""), ms(2, "")},
			issues:     []priorities.Issue{inMs(10, 1, keySession), inMs(11, 2, keySession), inMs(12, 0, keySession), inMs(13, 9, keySession)},
			wantShown:  []int{10, 11},
			wantHidden: []HiddenCount{{Repo: slug, Count: 2}},
		},
		{
			name:       "no open milestones: every issue",
			milestones: []priorities.Milestone{},
			issues:     []priorities.Issue{inMs(10, 0, keySession), inMs(11, 9, keySession)},
			wantShown:  []int{10, 11},
			wantHidden: []HiddenCount{},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Of([]priorities.Repo{{Slug: slug, Issues: c.issues, Milestones: c.milestones}}, overview.Overview{}, realLabels)
			wantNums(t, "NeedsSession", got.NeedsSession, c.wantShown)
			if !reflect.DeepEqual(got.NeedsSessionHidden, c.wantHidden) {
				t.Errorf("NeedsSessionHidden = %+v, want %+v", got.NeedsSessionHidden, c.wantHidden)
			}
		})
	}
}

// Production change that turns it red: one focus for all repos, or a hidden count not per repo
// or not sorted by repo.
func TestOfNeedsSessionFocusPerRepo(t *testing.T) {
	repos := []priorities.Repo{
		{Slug: repoRanked, Milestones: []priorities.Milestone{ms(1, "Priority: 2")},
			Issues: []priorities.Issue{inMs(1, 1, keySession), inMs(2, 0, keySession), inMs(3, 0, keyAction)}},
		{Slug: repoPlain, Milestones: []priorities.Milestone{},
			Issues: []priorities.Issue{inMs(4, 0, keySession)}},
		{Slug: repoUnranked, Milestones: []priorities.Milestone{ms(5, "")},
			Issues: []priorities.Issue{inMs(5, 5, keySession), inMs(6, 0, keySession), inMs(7, 0, keySession)}},
	}
	labels := map[string]repoconfig.Labels{repoRanked: realLabels[slug], repoPlain: realLabels[slug], repoUnranked: realLabels[slug]}
	got := Of(repos, overview.Overview{}, labels)
	wantNums(t, "NeedsSession", got.NeedsSession, []int{4, 5, 1})
	// The needs_action label without a milestone stays: the focus only narrows needs_session.
	wantNums(t, "NeedsAction", got.NeedsAction, []int{3})
	want := []HiddenCount{{Repo: repoUnranked, Count: 2}, {Repo: repoRanked, Count: 1}}
	if !reflect.DeepEqual(got.NeedsSessionHidden, want) {
		t.Errorf("NeedsSessionHidden = %+v, want %+v", got.NeedsSessionHidden, want)
	}
}

// assembled runs priorities.Assemble for the Inbox on one wanted repo slug and builds the stacks.
func assembled(ov priorities.Part[overview.Overview], pl priorities.Part[priorities.Repo]) InboxBody {
	now := time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC)
	in := []priorities.RepoInput{{Slug: slug, Wanted: true, Overview: ov, Planning: pl}}
	repos, o, _ := priorities.Assemble(now, priorities.ForInbox, priorities.DefaultStaleAfter, in)
	return Of(repos, o, realLabels)
}

// Production change that turns it red: Assemble passing a planning without overview to Of,
// which would list its needs_session and needs_action issues.
func TestOfPlanningOnlyRepoGivesNoItems(t *testing.T) {
	pl := priorities.Part[priorities.Repo]{Has: true, Val: priorities.Repo{Slug: slug,
		Issues:     []priorities.Issue{inMs(1, 0, keySession), inMs(2, 0, keyAction)},
		Milestones: []priorities.Milestone{}}}
	got := assembled(priorities.Part[overview.Overview]{}, pl)
	wantNums(t, "NeedsSession", got.NeedsSession, []int{})
	wantNums(t, "NeedsAction", got.NeedsAction, []int{})
}

// Production change that turns it red: Assemble dropping the overview of a repo whose planning
// has no data yet, so its questions and returned issues vanish from the Inbox.
func TestOfOverviewOnlyRepoStillGivesQuestionsAndReturned(t *testing.T) {
	ov := priorities.Part[overview.Overview]{Has: true, Val: overview.Overview{
		Questions: []overview.Question{q(1, needDecide)},
		Returned:  []overview.Returned{{Repo: slug, Number: 2, Title: "two", Reason: "r", Needs: keySession}},
	}}
	got := assembled(ov, priorities.Part[priorities.Repo]{})
	wantNums(t, "NeedsAction", got.NeedsAction, []int{1})
	wantNums(t, "NeedsSession", got.NeedsSession, []int{2})
}

// Production change that turns it red: the question id, the option texts or the rights of the
// overview question not copied onto the item, or a Confirm set for a question without rights.
func TestOfCopiesQuestionIDOptionsAndConfirm(t *testing.T) {
	ov := overview.Overview{Questions: []overview.Question{
		{Repo: slug, Number: 1, ID: 501, Options: [][]string{{"Red", "Blue"}}},
		{Repo: slug, Number: 2, ID: 502, Options: [][]string{}, Rights: &overview.Rights{SHA: "abc123", PR: 12}},
	}}
	got := Of(nil, ov, realLabels)
	by := map[int]InboxItem{}
	for _, it := range got.NeedsAction {
		by[it.Number] = it
	}
	one, two := by[1], by[2]
	if one.QuestionID != 501 || !reflect.DeepEqual(one.Options, [][]string{{"Red", "Blue"}}) || one.Confirm != nil {
		t.Errorf("#1 = %+v, want id 501, options [[Red Blue]], no confirm", one)
	}
	if two.QuestionID != 502 || len(two.Options) != 0 || two.Confirm == nil || *two.Confirm != (InboxConfirm{SHA: "abc123", PR: 12}) {
		t.Errorf("#2 = %+v (confirm %v), want id 502, confirm abc123/12", two, two.Confirm)
	}
}
