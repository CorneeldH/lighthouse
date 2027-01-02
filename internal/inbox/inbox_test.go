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
	return Of([]priorities.Repo{{Slug: slug, Issues: []priorities.Issue{is}}}, ov, realLabels, Options{})
}

// caseSizes is how many items each stack lists and counts for one fixture case.
type caseSizes struct{ action, session, actionBlocked, sessionBlocked int }

// caseWant is what a fixture case should give: on the stack its state names, or counted under it
// when a blockade keeps it off (blocked, and not an open question, which stays on Needs action).
func caseWant(c fixtureCase) caseSizes {
	action, session := b2i(c.Want.State == keyAction), b2i(c.Want.State == keySession)
	if c.Want.Blocked && (action == 0 || !c.OpenQuestion) {
		return caseSizes{actionBlocked: action, sessionBlocked: session}
	}
	return caseSizes{action: action, session: session}
}

// checkCase demands the item on exactly the stack the fixture names, with its Blocked flag, or
// the count of it under that stack (see caseWant).
func checkCase(t *testing.T, c fixtureCase, got InboxBody) {
	t.Helper()
	have := caseSizes{len(got.NeedsAction), len(got.NeedsSession), got.NeedsActionBlocked, got.NeedsSessionBlocked}
	if want := caseWant(c); have != want {
		t.Fatalf("stacks = %+v, sizes %+v, want %+v", got, have, want)
	}
	items := append(got.NeedsAction, got.NeedsSession...)
	if len(items) == 1 && items[0].Blocked != c.Want.Blocked {
		t.Errorf("Blocked = %v, want %v", items[0].Blocked, c.Want.Blocked)
	}
}

func b2i(v bool) int {
	if v {
		return 1
	}
	return 0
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

// Production change that turns it red: reading the question from the planning issue instead of
// the overview, or dropping the fallback for an issue the planning does not know.
func TestOfQuestionWithoutPlanningIssue(t *testing.T) {
	ov := overview.Overview{Questions: []overview.Question{
		{Repo: slug, Number: 99, Title: "From question", URL: "https://x/99", Question: "why?", Need: needDo, AnswerURL: "https://x/99#c"},
	}}
	got := Of(nil, ov, realLabels, Options{})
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
	got := Of(repos, overview.Overview{}, realLabels, Options{})
	if len(got.NeedsAction) != 0 || len(got.NeedsSession) != 0 {
		t.Errorf("stacks = %+v, want empty", got)
	}
}

// Production change that turns it red: leaving the reason of ov.Returned off the item.
func TestOfReturnedReason(t *testing.T) {
	repos := []priorities.Repo{{Slug: slug, Issues: []priorities.Issue{{Number: 4, Title: "t", Labels: []string{keySession}}}}}
	ov := overview.Overview{Returned: []overview.Returned{{Repo: slug, Number: 4, Reason: "reason_permission", Needs: keySession}}}
	got := Of(repos, ov, realLabels, Options{})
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
	got := Of(inPlanning, ov, realLabels, Options{})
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
	got := Of(repos, ov, realLabels, Options{})
	if len(got.NeedsAction) != 0 || len(got.NeedsSession) != 0 {
		t.Errorf("stacks = %+v, want empty", got)
	}
}

// Production change that turns it red: dropping the blocker repo, deriving Blocked from the
// blocker list only (the label-only case), or the blocked flag of a shown item.
func TestOfBlocked(t *testing.T) {
	repos := []priorities.Repo{{Slug: slug, Issues: []priorities.Issue{
		{Number: 1, Labels: []string{keySession}, BlockedBy: []priorities.Blocker{{Repo: "x/y", Issue: 8}}},
		{Number: 2, Labels: []string{"blocked_issue"}},
		{Number: 3, Labels: []string{}, BlockedBy: []priorities.Blocker{{Repo: "x/y", Issue: 9}}},
		{Number: 4, Labels: []string{keySession}},
	}}}
	ov := overview.Overview{Questions: []overview.Question{q(2, needDecide), q(3, needDecide)}}
	got := Of(repos, ov, realLabels, Options{})
	by := map[int]InboxItem{}
	for _, it := range append(got.NeedsAction, got.NeedsSession...) {
		by[it.Number] = it
	}
	if len(by) != 3 {
		t.Fatalf("items = %v, want #2, #3 and #4", by)
	}
	checkBlocked(t, by[2], true, []priorities.Blocker{})                         // label only: never nil, never "#0"
	checkBlocked(t, by[3], false, []priorities.Blocker{{Repo: "x/y", Issue: 9}}) // needs_action shows no blockade flag
	checkBlocked(t, by[4], false, []priorities.Blocker{})
	if got.NeedsSessionBlocked != 1 {
		t.Errorf("NeedsSessionBlocked = %d, want 1 (#1)", got.NeedsSessionBlocked)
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
	got := Of(nil, overview.Overview{}, nil, Options{})
	if got.NeedsAction == nil || got.NeedsSession == nil || got.EmptyMilestones == nil || got.Sources == nil ||
		got.Contradictions == nil || got.ContradictionsUnchecked == nil {
		t.Fatalf("nil list: %+v", got)
	}
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"needs_action":[],"needs_session":[],"needs_action_blocked":0,"needs_session_blocked":0,"empty_milestones":[],"sources":[],"contradictions":[],"contradictions_unchecked":[]}`; string(b) != want {
		t.Errorf("json = %s, want %s", b, want)
	}
}

// Production change that turns it red: swallowing an error into an empty body, reading the
// planning when the overview failed, passing another overview on, or dropping the error chain.
func TestLoadErrors(t *testing.T) {
	t.Run("overview error", testLoadOverviewError)
	t.Run("planning error", testLoadPlanningError)
	t.Run("planning gets the overview", testLoadPassesOverview)
	t.Run("options reach Of", testLoadPassesOptions)
}

func testLoadOverviewError(t *testing.T) {
	called := false
	got, err := Load(context.Background(), nil, Options{},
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
	got, err := Load(context.Background(), nil, Options{}, okOverview,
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
	got, err := Load(context.Background(), realLabels, Options{}, okOverview,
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

func testLoadPassesOptions(t *testing.T) {
	got, err := Load(context.Background(), realLabels, Options{Filter: Filter{Priority: Yes}}, okOverview,
		func(context.Context, overview.Overview) ([]priorities.Repo, error) { return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(got.NeedsAction) != 0 {
		t.Errorf("NeedsAction = %+v, want none: the question has weight 0", got.NeedsAction)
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
	got := Of(nil, ov, realLabels, Options{})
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
	got := Of(nil, ov, realLabels, Options{})
	if len(got.NeedsAction) != 0 || len(got.NeedsSession) != 0 {
		t.Errorf("stacks = %+v, want empty", got)
	}
}

// assembled runs priorities.Assemble for the Inbox on one wanted repo slug and builds the stacks.
func assembled(ov priorities.Part[overview.Overview], pl priorities.Part[priorities.Repo]) InboxBody {
	now := time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC)
	in := []priorities.RepoInput{{Slug: slug, Wanted: true, Overview: ov, Planning: pl}}
	repos, o, _ := priorities.Assemble(now, priorities.ForInbox, priorities.DefaultStaleAfter, in)
	return Of(repos, o, realLabels, Options{})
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
	got := Of(nil, ov, realLabels, Options{})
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

// today is the date the tests of the check_on rule run on.
const today = "2027-01-02"

func inMs(nr, milestone int, labels ...string) priorities.Issue {
	is := priorities.Issue{Number: nr, BlockedBy: []priorities.Blocker{}, Labels: append([]string{}, labels...)}
	if milestone > 0 {
		is.Milestone = &priorities.MilestoneRef{Number: milestone, State: "open"}
	}
	return is
}

// ofOne runs Of over the planning issues of one repo with opt.
func ofOne(ov overview.Overview, opt Options, issues ...priorities.Issue) InboxBody {
	return Of([]priorities.Repo{{Slug: slug, Issues: issues}}, ov, realLabels, opt)
}

// Production change that turns it red: listing a needs_action issue with a block label, or not
// counting it, or hiding the same issue without the label.
func TestNeedsActionBlockedIsHiddenAndCounted(t *testing.T) {
	for _, label := range []string{"blocked_issue", "blocked_external"} {
		t.Run(label, func(t *testing.T) {
			got := ofOne(overview.Overview{}, Options{Today: today}, inMs(1, 0, keyAction, label), inMs(2, 0, keyAction))
			wantNums(t, "NeedsAction", got.NeedsAction, []int{2})
			if got.NeedsActionBlocked != 1 || got.NeedsSessionBlocked != 0 {
				t.Errorf("blocked counts = %d/%d, want 1/0", got.NeedsActionBlocked, got.NeedsSessionBlocked)
			}
		})
	}
}

// Production change that turns it red: listing a blocked needs_session issue, reading only the
// label (the open blocker case), or counting it under the other stack.
func TestNeedsSessionBlockedByLabelOrBlockerIsHidden(t *testing.T) {
	blocker := inMs(3, 0, keySession)
	blocker.BlockedBy = []priorities.Blocker{{Repo: "x/y", Issue: 8}}
	got := ofOne(overview.Overview{}, Options{Today: today},
		inMs(1, 0, keySession, "blocked_issue"), inMs(2, 0, keySession, "blocked_external"), blocker, inMs(4, 0, keySession))
	wantNums(t, "NeedsSession", got.NeedsSession, []int{4})
	if got.NeedsSessionBlocked != 3 || got.NeedsActionBlocked != 0 {
		t.Errorf("blocked counts = %d/%d, want 0/3", got.NeedsActionBlocked, got.NeedsSessionBlocked)
	}
}

// Production change that turns it red: hiding an open question because its issue carries a
// block label.
func TestOpenQuestionOnBlockedIssueStays(t *testing.T) {
	ov := overview.Overview{Questions: []overview.Question{q(1, needDo)}}
	for _, label := range []string{"blocked_issue", "blocked_external"} {
		t.Run(label, func(t *testing.T) {
			got := ofOne(ov, Options{Today: today}, inMs(1, 0, keyAction, label))
			if len(got.NeedsAction) != 1 || got.NeedsAction[0].Number != 1 {
				t.Fatalf("NeedsAction = %v, want [1] once", nums(got.NeedsAction))
			}
			if !got.NeedsAction[0].Blocked || got.NeedsActionBlocked != 0 {
				t.Errorf("item = %+v, count %d: want shown, blocked, not counted", got.NeedsAction[0], got.NeedsActionBlocked)
			}
		})
	}
}

// Production change that turns it red: hiding a needs_action issue for an open blocker alone.
func TestNeedsActionWithOnlyOpenBlockerStays(t *testing.T) {
	is := inMs(1, 0, keyAction)
	is.BlockedBy = []priorities.Blocker{{Repo: "x/y", Issue: 8}}
	got := ofOne(overview.Overview{}, Options{Today: today}, is)
	wantNums(t, "NeedsAction", got.NeedsAction, []int{1})
	if got.NeedsActionBlocked != 0 {
		t.Errorf("NeedsActionBlocked = %d, want 0", got.NeedsActionBlocked)
	}
}

// Production change that turns it red: ignoring the wait date, comparing the wrong way round,
// showing on the day before, letting the until form count as now, or reading the date in one
// stack only.
func TestCheckOnReachedShowsIssue(t *testing.T) {
	cases := []struct {
		name  string
		wait  *priorities.Wait
		shown bool
	}{
		{"check_on yesterday", &priorities.Wait{Form: "check_on", Date: "2027-01-01"}, true},
		{"check_on today", &priorities.Wait{Form: "check_on", Date: today}, true},
		{"check_on tomorrow", &priorities.Wait{Form: "check_on", Date: "2027-01-03"}, false},
		{"until yesterday", &priorities.Wait{Form: "until", Date: "2027-01-01"}, false},
		{"no wait date", nil, false},
	}
	for _, stack := range []string{keyAction, keySession} {
		for _, c := range cases {
			t.Run(stack+"/"+c.name, func(t *testing.T) {
				is := inMs(1, 0, stack, "blocked_external")
				is.Wait = c.wait
				got := ofOne(overview.Overview{}, Options{Today: today}, is)
				items, blocked := got.NeedsAction, got.NeedsActionBlocked
				if stack == keySession {
					items, blocked = got.NeedsSession, got.NeedsSessionBlocked
				}
				if shown := len(items) == 1; shown != c.shown || blocked != b2i(!c.shown) {
					t.Errorf("shown %v, counted %d; want shown %v", shown, blocked, c.shown)
				}
			})
		}
	}
}

// Production change that turns it red: sorting by kind of question first, reversing the weight,
// dropping the repo or number key, or sorting one stack another way.
func TestBothStacksSortByPrioWeightAcrossRepos(t *testing.T) {
	const other = "a/z"
	weighted := func(nr int, w float64, labels ...string) priorities.Issue {
		is := inMs(nr, 0, labels...)
		is.PrioWeight = w
		return is
	}
	repos := []priorities.Repo{
		{Slug: slug, Issues: []priorities.Issue{weighted(1, 5), weighted(2, 9), weighted(11, 5, keySession), weighted(12, 9, keySession)}},
		{Slug: other, Issues: []priorities.Issue{weighted(3, 2), weighted(4, 5), weighted(13, 2, keySession), weighted(14, 5, keySession)}},
	}
	ov := overview.Overview{Questions: []overview.Question{
		q(1, needDecide), q(2, needDo), {Repo: other, Number: 3, Need: needDecide}, {Repo: other, Number: 4, Need: needDo},
	}}
	labels := map[string]repoconfig.Labels{slug: realLabels[slug], other: realLabels[slug]}
	got := Of(repos, ov, labels, Options{Today: today})
	// Weight 9, then weight 5 with a/z before o/r, then weight 2; the kind of question plays no part.
	wantNums(t, "NeedsAction", got.NeedsAction, []int{2, 4, 1, 3})
	wantNums(t, "NeedsSession", got.NeedsSession, []int{12, 14, 11, 13})
}

// Production change that turns it red: a filter that reads the wrong field, applies to one stack
// only, lets a filtered issue count as blocked, or inverts yes and no.
func TestFilterMilestoneAndPriority(t *testing.T) {
	withWeight := func(is priorities.Issue) priorities.Issue { is.PrioWeight = 3; return is }
	issues := []priorities.Issue{
		withWeight(inMs(1, 7, keyAction)), inMs(2, 0, keyAction),
		withWeight(inMs(3, 7, keyAction, "blocked_issue")), inMs(4, 0, keyAction, "blocked_issue"),
		withWeight(inMs(11, 7, keySession)), inMs(12, 0, keySession),
		withWeight(inMs(13, 7, keySession, "blocked_issue")), inMs(14, 0, keySession, "blocked_issue"),
	}
	cases := []struct {
		name            string
		filter          Filter
		action, session []int
		blocked         int // per stack
	}{
		{"any", Filter{}, []int{1, 2}, []int{11, 12}, 2},
		{"milestone yes", Filter{Milestone: Yes}, []int{1}, []int{11}, 1},
		{"milestone no", Filter{Milestone: No}, []int{2}, []int{12}, 1},
		{"priority yes", Filter{Priority: Yes}, []int{1}, []int{11}, 1},
		{"priority no", Filter{Priority: No}, []int{2}, []int{12}, 1},
		{"milestone yes, priority no", Filter{Milestone: Yes, Priority: No}, []int{}, []int{}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ofOne(overview.Overview{}, Options{Today: today, Filter: c.filter}, issues...)
			wantNums(t, "NeedsAction", got.NeedsAction, c.action)
			wantNums(t, "NeedsSession", got.NeedsSession, c.session)
			if got.NeedsActionBlocked != c.blocked || got.NeedsSessionBlocked != c.blocked {
				t.Errorf("blocked counts = %d/%d, want %d each", got.NeedsActionBlocked, got.NeedsSessionBlocked, c.blocked)
			}
		})
	}
}

// Production change that turns it red: leaving HasMilestone off the item, or setting it for an
// issue only the overview knows.
func TestItemCarriesHasMilestone(t *testing.T) {
	ov := overview.Overview{Questions: []overview.Question{q(1, needDo), q(9, needDo)}}
	got := ofOne(ov, Options{Today: today}, inMs(1, 7), inMs(2, 0, keyAction))
	by := map[int]bool{}
	for _, it := range got.NeedsAction {
		by[it.Number] = it.HasMilestone
	}
	if want := map[int]bool{1: true, 2: false, 9: false}; !reflect.DeepEqual(by, want) {
		t.Errorf("HasMilestone = %v, want %v", by, want)
	}
}

// Production change that turns it red: accepting another value than yes or no, or mapping them
// the wrong way round.
func TestParseTri(t *testing.T) {
	for in, want := range map[string]Tri{"": Any, "yes": Yes, "no": No} {
		if got, err := ParseTri(in); err != nil || got != want {
			t.Errorf("ParseTri(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"Yes", "any", "1", " no"} {
		if _, err := ParseTri(in); err == nil {
			t.Errorf("ParseTri(%q) = nil error, want one", in)
		}
	}
}
