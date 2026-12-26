package overview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

type fakeSource struct {
	forge.Forge
	issues      []forge.Issue
	listErr     error
	comments    map[int][]protocol.Comment
	failNumbers map[int]error
	prs         []forge.OpenPR
	prsErr      error
	prsCalls    atomic.Int32

	mu     sync.Mutex
	called []int
}

func (f *fakeSource) OpenIssues(context.Context) ([]forge.Issue, error) {
	return f.issues, f.listErr
}

func (f *fakeSource) OpenPRs(context.Context) ([]forge.OpenPR, error) {
	f.prsCalls.Add(1)
	return f.prs, f.prsErr
}

func (f *fakeSource) Comments(_ context.Context, number int) ([]protocol.Comment, error) {
	f.mu.Lock()
	f.called = append(f.called, number)
	f.mu.Unlock()
	if err := f.failNumbers[number]; err != nil {
		return nil, err
	}
	return f.comments[number], nil
}

func issue(n int) forge.Issue {
	return forge.Issue{Number: n, Title: fmt.Sprintf("issue %d", n), URL: fmt.Sprintf("https://x/issues/%d", n), Comments: 1}
}

func question(url, at, text string) protocol.Comment {
	return protocol.Comment{Body: "🤖 Question\n\n" + text, CreatedAt: at, URL: url}
}

const (
	returnedBody = "🤖 Returned\nreason: too big"
	commentURL   = "https://x/c"
)

func returnedComment(at string) []protocol.Comment {
	return []protocol.Comment{{Body: returnedBody, CreatedAt: at, URL: commentURL}}
}

// answerBy is an answer comment of login, after a question of 2026-01-01.
func answerBy(login, at string) protocol.Comment {
	return protocol.Comment{Author: login, Body: "8080", CreatedAt: at}
}

// trustOnly trusts the listed logins and counts its calls, so a test sees a check per login.
func trustOnly(calls *[]string, logins ...string) Trusted {
	return func(_ context.Context, login string) (bool, error) {
		*calls = append(*calls, login)
		return slices.Contains(logins, login), nil
	}
}

func TestBuildUntrustedAnswerStaysQuestion(t *testing.T) {
	src := &fakeSource{
		issues: []forge.Issue{issue(1)},
		comments: map[int][]protocol.Comment{1: {
			question("https://x/c1", "2026-01-01T10:00:00Z", "Which port?"),
			answerBy("stranger", "2026-01-02T10:00:00Z"),
		}},
	}
	var calls []string
	got, err := Build(context.Background(), src, nil, nil, repoconfig.Labels{}, trustOnly(&calls, "owner"))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(got.Questions) != 1 || got.Questions[0].Number != 1 {
		t.Errorf("questions = %+v, want issue 1 still open: an answer of a stranger answers nothing", got.Questions)
	}
	if !slices.Equal(calls, []string{"stranger"}) {
		t.Errorf("trust asked about %q, want the author of the answer", calls)
	}
}

func TestBuildTrustedAnswerIsAnswered(t *testing.T) {
	src := &fakeSource{
		issues: []forge.Issue{issue(1), issue(2)},
		comments: map[int][]protocol.Comment{
			1: {
				question("https://x/c1", "2026-01-01T10:00:00Z", "Which port?"),
				answerBy("stranger", "2026-01-02T10:00:00Z"),
				answerBy("owner", "2026-01-03T10:00:00Z"),
			},
			2: {
				question("https://x/c2", "2026-01-01T10:00:00Z", "Which host?"),
				answerBy("owner", "2026-01-02T10:00:00Z"),
			},
		},
	}
	var calls []string
	got, err := Build(context.Background(), src, nil, nil, repoconfig.Labels{}, trustOnly(&calls, "owner"))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(got.Questions) != 0 {
		t.Errorf("questions = %+v, want none: a trusted author answered both", got.Questions)
	}
}

func TestBuildTrustFailureFailsBuild(t *testing.T) {
	src := &fakeSource{
		issues: []forge.Issue{issue(1)},
		comments: map[int][]protocol.Comment{1: {
			question("https://x/c1", "2026-01-01T10:00:00Z", "Which port?"),
			answerBy("owner", "2026-01-02T10:00:00Z"),
		}},
	}
	boom := errors.New("role lookup failed")
	_, err := Build(context.Background(), src, nil, nil, repoconfig.Labels{}, func(context.Context, string) (bool, error) { return false, boom })
	if !errors.Is(err, boom) {
		t.Errorf("Build err = %v, want %v", err, boom)
	}
}

func TestBuildAllNewTrustedPerBuild(t *testing.T) {
	src := &fakeSource{
		issues: []forge.Issue{issue(1)},
		comments: map[int][]protocol.Comment{1: {
			question("https://x/c1", "2026-01-01T10:00:00Z", "Which port?"),
			answerBy("stranger", "2026-01-02T10:00:00Z"),
		}},
	}
	made := 0
	repos := []RepoSource{{Slug: "o/a", Src: src, NewTrusted: func() Trusted {
		made++
		return func(context.Context, string) (bool, error) { return false, nil }
	}}}
	for range 2 {
		got, err := BuildAll(context.Background(), repos)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Questions) != 1 || got.Questions[0].Repo != "o/a" {
			t.Errorf("questions = %+v, want the untrusted-answered question of o/a", got.Questions)
		}
	}
	if made != 2 {
		t.Errorf("NewTrusted called %d times, want once per BuildAll", made)
	}
}

func TestBuild(t *testing.T) {
	noComments := issue(4)
	noComments.Comments = 0
	src := &fakeSource{
		issues: []forge.Issue{issue(1), issue(2), issue(3), noComments},
		comments: map[int][]protocol.Comment{
			1: {question("https://x/c1", "2026-01-01T10:00:00Z", "Which database?")},
			2: {
				question("https://x/c2", "2026-01-01T10:00:00Z", "Which port?"),
				{Body: "8080", CreatedAt: "2026-01-02T10:00:00Z"},
			},
			3: returnedComment("2026-01-03T10:00:00Z"),
		},
	}

	got, err := Build(context.Background(), src, nil, nil, repoconfig.Labels{}, nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(got.Questions) != 1 {
		t.Fatalf("questions = %+v, want one", got.Questions)
	}
	q := got.Questions[0]
	want := protocol.QuestionText(src.comments[1][0].Body)
	if want == "" {
		t.Fatal("fixture question text is empty")
	}
	if q.Number != 1 || q.Title != "issue 1" || q.URL != "https://x/issues/1" ||
		q.Question != want || q.AnswerURL != "https://x/c1" {
		t.Errorf("question = %+v", q)
	}
	if len(got.Returned) != 1 {
		t.Fatalf("returned = %+v, want one", got.Returned)
	}
	if r := got.Returned[0]; r.Number != 3 || r.Reason != "too big" || r.URL != "https://x/issues/3" || r.Title != "issue 3" {
		t.Errorf("returned = %+v", r)
	}
	for _, n := range src.called {
		if n == 4 {
			t.Error("Comments called for the issue with Comments == 0")
		}
	}
}

func TestBuildAnswerURLFallsBackToIssue(t *testing.T) {
	src := &fakeSource{
		issues:   []forge.Issue{issue(1)},
		comments: map[int][]protocol.Comment{1: {question("", "2026-01-01T10:00:00Z", "Why?")}},
	}
	got, err := Build(context.Background(), src, nil, nil, repoconfig.Labels{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Questions[0].AnswerURL != "https://x/issues/1" {
		t.Errorf("AnswerURL = %q", got.Questions[0].AnswerURL)
	}
}

func TestBuildOrder(t *testing.T) {
	src := &fakeSource{
		issues: []forge.Issue{issue(5), issue(3), issue(9), issue(7), issue(2), issue(8)},
		comments: map[int][]protocol.Comment{
			5: {question("c5", "2026-02-01T00:00:00Z", "a")},
			3: {question("c3", "2026-02-01T00:00:00Z", "b")},
			9: {question("c9", "2026-01-01T00:00:00Z", "c")},
			7: returnedComment("2026-03-01T00:00:00Z"),
			2: returnedComment("2026-03-01T00:00:00Z"),
			8: returnedComment("2026-01-01T00:00:00Z"),
		},
	}

	got, err := Build(context.Background(), src, nil, nil, repoconfig.Labels{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var qs, rs []int
	for _, q := range got.Questions {
		qs = append(qs, q.Number)
	}
	for _, r := range got.Returned {
		rs = append(rs, r.Number)
	}
	if fmt.Sprint(qs) != "[9 3 5]" {
		t.Errorf("question order = %v, want [9 3 5]", qs)
	}
	if fmt.Sprint(rs) != "[8 2 7]" {
		t.Errorf("returned order = %v, want [8 2 7]", rs)
	}
}

func TestBuildFailsWhole(t *testing.T) {
	boom := errors.New("boom")
	src := &fakeSource{comments: map[int][]protocol.Comment{}, failNumbers: map[int]error{37: boom}}
	for n := 1; n <= 50; n++ {
		src.issues = append(src.issues, issue(n))
		src.comments[n] = []protocol.Comment{question("c", "2026-01-01T00:00:00Z", "q")}
	}
	got, err := Build(context.Background(), src, nil, nil, repoconfig.Labels{}, nil)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if got.Questions != nil || got.Returned != nil {
		t.Errorf("overview = %+v, want empty", got)
	}
}

func TestBuildListFails(t *testing.T) {
	boom := errors.New("list down")
	got, err := Build(context.Background(), &fakeSource{listErr: boom}, nil, nil, repoconfig.Labels{}, nil)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want list down", err)
	}
	if got.Questions != nil || got.Returned != nil {
		t.Errorf("overview = %+v, want empty", got)
	}
}

func TestBuildEmptyIsNotNil(t *testing.T) {
	got, err := Build(context.Background(), &fakeSource{}, nil, nil, repoconfig.Labels{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Questions == nil || got.Returned == nil {
		t.Errorf("overview = %+v, want non-nil slices", got)
	}
	if len(got.Questions)+len(got.Returned) != 0 {
		t.Errorf("overview = %+v, want empty", got)
	}
}

func TestBuildOnlyController(t *testing.T) {
	// 945 is paia#945 on 2026-10-26: a run that asks an open question outside Controller.
	src := &fakeSource{
		issues: []forge.Issue{issue(945), issue(12), issue(13)},
		comments: map[int][]protocol.Comment{
			945: {question("c945", "2026-10-26T10:00:00Z", "A of B?")},
			12:  returnedComment("2026-10-26T11:00:00Z"),
			13:  {question("c13", "2026-10-26T12:00:00Z", "Welke poort?")},
		},
	}
	got, err := Build(context.Background(), src, map[int]bool{12: true, 13: true}, nil, repoconfig.Labels{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Questions) != 1 || got.Questions[0].Number != 13 {
		t.Errorf("questions = %+v, want only 13", got.Questions)
	}
	if len(got.Returned) != 1 || got.Returned[0].Number != 12 {
		t.Errorf("returned = %+v, want only 12", got.Returned)
	}
	for _, n := range src.called {
		if n == 945 {
			t.Error("Comments called for 945, which is not in Controller")
		}
	}
}

// fakeBoard is a forge whose board read is counted; items and err are what it returns.
type fakeBoard struct {
	forge.Forge
	items []forge.BoardItem
	err   error
	calls atomic.Int32
}

func (f *fakeBoard) BoardItems(_ context.Context) ([]forge.BoardItem, error) {
	f.calls.Add(1)
	return f.items, f.err
}

// BoardStatuses is what the overview reads; it counts as the one board read.
func (f *fakeBoard) BoardStatuses(ctx context.Context) ([]forge.BoardItem, error) {
	return f.BoardItems(ctx)
}

// boardSource is a fakeSource that also serves a board.
type boardSource struct {
	*fakeSource
	board *fakeBoard
}

func (b boardSource) BoardItems(ctx context.Context) ([]forge.BoardItem, error) {
	return b.board.BoardItems(ctx)
}

func (b boardSource) BoardStatuses(ctx context.Context) ([]forge.BoardItem, error) {
	return b.board.BoardStatuses(ctx)
}

// statusesOnlySource is a boardSource whose BoardItems fails the test: the overview needs no
// blockers or PR details, so it must read BoardStatuses.
type statusesOnlySource struct {
	boardSource
	t *testing.T
}

func (s statusesOnlySource) BoardItems(context.Context) ([]forge.BoardItem, error) {
	s.t.Error("BoardItems called; the overview must read BoardStatuses")
	return nil, nil
}

// threeIssues has an open question on each of 1, 2 and 3.
func threeIssues() *fakeSource {
	c := func(n int) []protocol.Comment {
		return []protocol.Comment{question(fmt.Sprintf("c%d", n), "2026-01-01T10:00:00Z", "q")}
	}
	return &fakeSource{
		issues:   []forge.Issue{issue(1), issue(2), issue(3)},
		comments: map[int][]protocol.Comment{1: c(1), 2: c(2), 3: c(3)},
	}
}

func threeItems() []forge.BoardItem {
	return []forge.BoardItem{
		{Repo: "o/r", Issue: 1, Status: "Controller"},
		{Repo: "o/r", Issue: 2, Status: "In progress"},
		{Repo: "o/r", Issue: 3, Status: ""},
		{Repo: "x/y", Issue: 1, Status: "Controller"},
	}
}

func TestBuildAllReadsBoardOncePerRepo(t *testing.T) {
	board := &fakeBoard{items: threeItems()}
	got, err := BuildAll(context.Background(), []RepoSource{
		{Slug: "o/r", Src: boardSource{threeIssues(), board}, Board: true, Controller: true}})
	if err != nil {
		t.Fatal(err)
	}
	if n := board.calls.Load(); n != 1 {
		t.Errorf("BoardItems calls = %d, want 1", n)
	}
	if len(got.Questions) != 1 || got.Questions[0].Number != 1 {
		t.Errorf("questions = %+v, want only 1", got.Questions)
	}
	want := []IssueStatus{{Repo: "o/r", Issue: 1, Status: "Controller"}, {Repo: "o/r", Issue: 2, Status: "In progress"}, {Repo: "o/r", Issue: 3}}
	if !slices.Equal(got.Statuses, want) {
		t.Errorf("statuses = %+v, want %+v", got.Statuses, want)
	}
}

func TestBuildAllNoBoardNoBoardItemsCall(t *testing.T) {
	board := &fakeBoard{items: threeItems()}
	got, err := BuildAll(context.Background(), []RepoSource{
		{Slug: "o/r", Src: boardSource{threeIssues(), board}}})
	if err != nil {
		t.Fatal(err)
	}
	if n := board.calls.Load(); n != 0 {
		t.Errorf("BoardItems calls = %d, want 0", n)
	}
	if got.Statuses == nil || len(got.Statuses) != 0 {
		t.Errorf("statuses = %#v, want empty non-nil", got.Statuses)
	}
	if len(got.Questions) != 3 {
		t.Errorf("questions = %+v, want all three", got.Questions)
	}
}

func TestBuildAllBoardWithoutControllerOptionShowsEveryIssue(t *testing.T) {
	board := &fakeBoard{items: threeItems()}
	got, err := BuildAll(context.Background(), []RepoSource{
		{Slug: "o/r", Src: boardSource{threeIssues(), board}, Board: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Questions) != 3 {
		t.Errorf("questions = %+v, want all three", got.Questions)
	}
	if len(got.Statuses) != 3 {
		t.Errorf("statuses = %+v, want three", got.Statuses)
	}
}

func TestBuildAllBoardErrorWithoutControllerOptionKeepsOverview(t *testing.T) {
	board := &fakeBoard{err: errors.New("graphql down")}
	got, err := BuildAll(context.Background(), []RepoSource{
		{Slug: "o/r", Src: boardSource{threeIssues(), board}, Board: true}})
	if err != nil {
		t.Fatalf("err = %v, want the overview without statuses", err)
	}
	if len(got.Questions) != 3 || got.Statuses == nil || len(got.Statuses) != 0 {
		t.Errorf("overview = %+v, want three questions and empty statuses", got)
	}
}

func TestBuildAllBoardErrorWithControllerFails(t *testing.T) {
	boom := errors.New("graphql down")
	board := &fakeBoard{err: boom}
	got, err := BuildAll(context.Background(), []RepoSource{
		{Slug: "o/r", Src: boardSource{threeIssues(), board}, Board: true, Controller: true}})
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "o/r") {
		t.Fatalf("err = %v, want o/r: graphql down", err)
	}
	if got.Questions != nil || got.Returned != nil {
		t.Errorf("overview = %+v, want empty", got)
	}
}

// TestBuildAllReturnedOnToDo is #605: since #448 a returned issue moves to To do with a needs_*
// label, so the Returned list must read it there too. 379 is returned on To do with
// 3-needs-action; 20 is on To do with an open question and a needs_* label (not a returned
// issue, so no question either); 21 is on To do without a needs_* label (a human's own work,
// whose comments are never read); 22 is returned and still on Controller (board write failed).
func TestBuildAllReturnedOnToDo(t *testing.T) {
	l := repoconfig.DefaultLabels()
	withLabel := func(n int, labels ...string) forge.Issue {
		is := issue(n)
		is.Labels = labels
		return is
	}
	src := &fakeSource{
		issues: []forge.Issue{withLabel(379, l.NeedsAction), withLabel(20, l.NeedsSession), withLabel(21), withLabel(22, l.NeedsAction)},
		comments: map[int][]protocol.Comment{
			379: returnedComment("2026-11-25T08:00:00Z"),
			20:  {question("c20", "2026-11-25T09:00:00Z", "A of B?")},
			21:  returnedComment("2026-11-25T10:00:00Z"),
			22:  returnedComment("2026-11-25T11:00:00Z"),
		},
	}
	board := &fakeBoard{items: []forge.BoardItem{
		{Repo: "o/r", Issue: 379, Status: "To do"},
		{Repo: "o/r", Issue: 20, Status: "To do"},
		{Repo: "o/r", Issue: 21, Status: "To do"},
		{Repo: "o/r", Issue: 22, Status: "Controller"},
	}}
	got, err := BuildAll(context.Background(), []RepoSource{
		{Slug: "o/r", Src: boardSource{src, board}, Board: true, Controller: true, Labels: l}})
	if err != nil {
		t.Fatal(err)
	}
	var nums []int
	for _, r := range got.Returned {
		nums = append(nums, r.Number)
	}
	if !slices.Equal(nums, []int{379, 22}) {
		t.Errorf("returned = %v, want [379 22]", nums)
	}
	if len(got.Questions) != 0 {
		t.Errorf("questions = %+v, want none: 20 is not in Controller", got.Questions)
	}
	if slices.Contains(src.called, 21) {
		t.Error("Comments called for 21, on To do without a needs_* label")
	}
}

func questionSource(n int) *fakeSource {
	return &fakeSource{
		issues:   []forge.Issue{issue(n)},
		comments: map[int][]protocol.Comment{n: {question("c", "2026-01-01T10:00:00Z", "Why?")}},
	}
}

func TestBuildAllSetsRepo(t *testing.T) {
	got, err := BuildAll(context.Background(), []RepoSource{
		{Slug: "o/a", Src: questionSource(1)},
		{Slug: "o/b", Src: questionSource(2)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Questions) != 2 {
		t.Fatalf("questions = %+v, want two", got.Questions)
	}
	if q := got.Questions[0]; q.Repo != "o/a" || q.Number != 1 {
		t.Errorf("Questions[0] = %+v", q)
	}
	if q := got.Questions[1]; q.Repo != "o/b" || q.Number != 2 {
		t.Errorf("Questions[1] = %+v", q)
	}
}

func TestBuildAllSetsRepoOnReturned(t *testing.T) {
	src := &fakeSource{
		issues:   []forge.Issue{issue(3)},
		comments: map[int][]protocol.Comment{3: returnedComment("2026-01-03T10:00:00Z")},
	}
	got, err := BuildAll(context.Background(), []RepoSource{{Slug: "o/a", Src: src}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Returned) != 1 || got.Returned[0].Repo != "o/a" {
		t.Errorf("returned = %+v", got.Returned)
	}
}

func TestBuildAllFailsWhole(t *testing.T) {
	boom := errors.New("boom")
	got, err := BuildAll(context.Background(), []RepoSource{
		{Slug: "o/a", Src: questionSource(1)},
		{Slug: "o/b", Src: &fakeSource{listErr: boom}},
	})
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "o/b") {
		t.Fatalf("err = %v, want boom naming o/b", err)
	}
	if got.Questions != nil || got.Returned != nil {
		t.Errorf("overview = %+v, want empty", got)
	}
}

func TestBuildAllNoRepos(t *testing.T) {
	_, err := BuildAll(context.Background(), nil)
	if !errors.Is(err, forge.ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
}

// Classification: unit; guards each outcome of the keep and trust decisions of Build together:
// an issue in `in` counts for both lists, one only in `back` with a needs_* label counts for
// the returned list alone and is never asked about trust, one in neither is dropped.
// A change that moves one of these decisions to the wrong side fails it.
func TestBuildKeepAndTrustDecisions(t *testing.T) {
	l := repoconfig.DefaultLabels()
	labeled := func(n int) forge.Issue {
		is := issue(n)
		is.Labels = []string{l.NeedsSession}
		return is
	}
	q := func(n int) protocol.Comment {
		return question(fmt.Sprintf("c%d", n), "2026-01-01T10:00:00Z", "q")
	}
	src := &fakeSource{
		issues: []forge.Issue{issue(1), labeled(2), labeled(3), labeled(4), issue(5)},
		comments: map[int][]protocol.Comment{
			1: {q(1), answerBy("stranger", "2026-01-02T10:00:00Z")},
			2: returnedComment("2026-01-02T10:00:00Z"),
			3: {q(3)},
			4: {q(4), answerBy("stranger", "2026-01-02T10:00:00Z")},
			5: returnedComment("2026-01-02T10:00:00Z"),
		},
	}
	var calls []string
	got, err := Build(context.Background(), src, map[int]bool{1: true}, map[int]bool{2: true, 3: true, 4: true}, l, trustOnly(&calls, "owner"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Questions) != 1 || got.Questions[0].Number != 1 {
		t.Errorf("questions = %+v, want only issue 1", got.Questions)
	}
	if len(got.Returned) != 1 || got.Returned[0].Number != 2 {
		t.Errorf("returned = %+v, want only issue 2", got.Returned)
	}
	if !slices.Equal(calls, []string{"stranger"}) {
		t.Errorf("trust asked about %q, want one check, for issue 1", calls)
	}
	if slices.Contains(src.called, 5) {
		t.Error("Comments called for 5, which is in neither map")
	}
}

// Classification: unit; guards the order of BuildAll over repos: lists in the order of the
// repos, statuses in the order of the board items of each repo, only that repo's own items.
// A change that reorders repos or lets another repo's items through fails it.
func TestBuildAllOrderOverReposWithBoard(t *testing.T) {
	board := &fakeBoard{items: []forge.BoardItem{
		{Repo: "o/b", Issue: 2, Status: "Controller"},
		{Repo: "o/a", Issue: 1, Status: "Controller"},
		{Repo: "o/a", Issue: 7, Status: "To do"},
		{Repo: "o/b", Issue: 9, Status: ""},
	}}
	got, err := BuildAll(context.Background(), []RepoSource{
		{Slug: "o/a", Src: boardSource{questionSource(1), board}, Board: true, Controller: true},
		{Slug: "o/b", Src: boardSource{questionSource(2), board}, Board: true, Controller: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantStatuses := []IssueStatus{
		{Repo: "o/a", Issue: 1, Status: "Controller"},
		{Repo: "o/a", Issue: 7, Status: "To do"},
		{Repo: "o/b", Issue: 2, Status: "Controller"},
		{Repo: "o/b", Issue: 9, Status: ""},
	}
	if !slices.Equal(got.Statuses, wantStatuses) {
		t.Errorf("statuses = %+v, want %+v", got.Statuses, wantStatuses)
	}
	if len(got.Questions) != 2 || got.Questions[0].Repo != "o/a" || got.Questions[1].Repo != "o/b" {
		t.Errorf("questions = %+v, want o/a then o/b", got.Questions)
	}
}

func TestBuildQuestionNeed(t *testing.T) {
	src := &fakeSource{
		issues: []forge.Issue{issue(1), issue(2), issue(3)},
		comments: map[int][]protocol.Comment{
			1: {{Body: "🤖 Question\nneed: do\n\nRun the migration", CreatedAt: "2026-01-01T10:00:00Z", URL: "https://x/c1"}},
			2: {question("https://x/c2", "2026-01-01T10:00:00Z", "Which port?")},
			3: {{Body: "🤖 Question\nneed: bogus\n\nWhat?", CreatedAt: "2026-01-01T10:00:00Z", URL: "https://x/c3"}},
		},
	}
	got, err := Build(context.Background(), src, nil, nil, repoconfig.Labels{}, nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	need := map[int]string{}
	for _, q := range got.Questions {
		need[q.Number] = q.Need
	}
	want := map[int]string{1: "do", 2: "decide", 3: "decide"}
	if !maps.Equal(need, want) {
		t.Errorf("need per question = %v, want %v (no or unknown need: is decide)", need, want)
	}
}

func TestReadQuestionsEmptyIsEmptySlice(t *testing.T) {
	body, err := ReadQuestions(context.Background(), []RepoSource{{Slug: "o/a", Src: &fakeSource{}}})
	if err != nil {
		t.Fatal(err)
	}
	if body.Questions == nil || len(body.Questions) != 0 {
		t.Fatalf("questions = %#v, want empty non-nil", body.Questions)
	}
	b, _ := json.Marshal(body)
	if !strings.Contains(string(b), `"questions":[]`) {
		t.Errorf("json = %s, want \"questions\":[]", b)
	}
}

func TestReadReturnedEmptyIsEmptySlice(t *testing.T) {
	body, err := ReadReturned(context.Background(), []RepoSource{{Slug: "o/a", Src: &fakeSource{}}})
	if err != nil {
		t.Fatal(err)
	}
	if body.Returned == nil || len(body.Returned) != 0 {
		t.Fatalf("returned = %#v, want empty non-nil", body.Returned)
	}
	b, _ := json.Marshal(body)
	if !strings.Contains(string(b), `"returned":[]`) {
		t.Errorf("json = %s, want \"returned\":[]", b)
	}
}

func TestReadQuestionsNoReposIsNotConfigured(t *testing.T) {
	if _, err := ReadQuestions(context.Background(), nil); !errors.Is(err, forge.ErrNotConfigured) {
		t.Errorf("err = %v, want forge.ErrNotConfigured", err)
	}
	if _, err := ReadReturned(context.Background(), nil); !errors.Is(err, forge.ErrNotConfigured) {
		t.Errorf("err = %v, want forge.ErrNotConfigured", err)
	}
}

func TestQuestionsOfNilBecomesEmpty(t *testing.T) {
	body := QuestionsOf(Overview{})
	if body.Questions == nil || len(body.Questions) != 0 {
		t.Errorf("questions = %#v, want empty non-nil", body.Questions)
	}
}

func TestReturnedOfNilBecomesEmpty(t *testing.T) {
	body := ReturnedOf(Overview{})
	if body.Returned == nil || len(body.Returned) != 0 {
		t.Errorf("returned = %#v, want empty non-nil", body.Returned)
	}
}

func handledBy(login, at string) protocol.Comment {
	return protocol.Comment{Author: login, Body: protocol.RenderHandled(commentURL, "", "", "nl"), CreatedAt: at}
}

func returnedAt(at string) protocol.Comment {
	return protocol.Comment{Author: "bot", Body: returnedBody, CreatedAt: at, URL: commentURL}
}

// Classification: unit; guards that a Handled settles a return only when its author is trusted,
// on both the question path (in) and the returned-only path (back), and that a newer Returned
// counts again. A change that trusts any Handled, or drops the newer Returned, fails it.
func TestBuildHandledTrust(t *testing.T) {
	l := repoconfig.DefaultLabels()
	const t1, t2, t3 = "2026-02-01T10:00:00Z", "2026-02-02T10:00:00Z", "2026-02-03T10:00:00Z"
	const owner, stranger = "owner", "stranger"
	handled := []protocol.Comment{returnedAt(t1), handledBy(owner, t2)}
	strangerHandled := []protocol.Comment{returnedAt(t1), handledBy(stranger, t2)}
	tests := []struct {
		name     string
		comments []protocol.Comment
		in       map[int]bool
		noTrust  bool // a nil Trusted trusts everyone
		want     int
		calls    int // trust lookups: one per Handled looked at
	}{
		{"trusted handled settles", handled, map[int]bool{}, false, 0, 1},
		{"untrusted handled is ignored", strangerHandled, map[int]bool{}, false, 1, 1},
		{"newer returned counts again", []protocol.Comment{returnedAt(t1), handledBy(owner, t2), returnedAt(t3)}, map[int]bool{}, false, 1, 0},
		{"untrusted newer handled falls back to trusted one", []protocol.Comment{returnedAt(t1), handledBy(owner, t2), handledBy(stranger, t3)}, map[int]bool{}, false, 0, 2},
		{"returned-only path, trusted", handled, map[int]bool{9: true}, false, 0, 1},
		{"returned-only path, untrusted", strangerHandled, map[int]bool{9: true}, false, 1, 1},
		{"question path, trusted", handled, map[int]bool{1: true}, false, 0, 1},
		{"question path, untrusted", strangerHandled, map[int]bool{1: true}, false, 1, 1},
		{"nil trusted keeps a handled in effect", strangerHandled, map[int]bool{}, true, 0, 0},
		{"no handled asks no trust", returnedComment(t1), map[int]bool{}, false, 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := issue(1)
			is.Labels = []string{l.NeedsSession}
			src := &fakeSource{issues: []forge.Issue{is}, comments: map[int][]protocol.Comment{1: tt.comments}}
			var calls []string
			trusted := trustOnly(&calls, owner)
			if tt.noTrust {
				trusted = nil
			}
			got, err := Build(context.Background(), src, tt.in, map[int]bool{1: true}, l, trusted)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Returned) != tt.want {
				t.Errorf("returned = %+v, want %d", got.Returned, tt.want)
			}
			if len(calls) != tt.calls {
				t.Errorf("trust asked %q, want %d lookups", calls, tt.calls)
			}
		})
	}
}

func TestReturnedCarriesNeedsKey(t *testing.T) {
	l := repoconfig.DefaultLabels()
	withLabel := func(n int, labels ...string) forge.Issue {
		is := issue(n)
		is.Labels = labels
		return is
	}
	src := &fakeSource{
		issues: []forge.Issue{withLabel(1, l.NeedsSession), withLabel(2, l.NeedsAction), withLabel(3), withLabel(4, l.NeedsAction, l.NeedsSession)},
		comments: map[int][]protocol.Comment{
			1: returnedComment("2026-01-01T10:00:00Z"),
			2: returnedComment("2026-01-02T10:00:00Z"),
			3: returnedComment("2026-01-03T10:00:00Z"),
			4: returnedComment("2026-01-04T10:00:00Z"),
		},
	}
	got, err := Build(context.Background(), src, nil, nil, l, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]string{1: "needs_session", 2: "needs_action", 3: "", 4: "needs_session"}
	if len(got.Returned) != len(want) {
		t.Fatalf("returned = %+v, want %d", got.Returned, len(want))
	}
	for _, r := range got.Returned {
		if r.Needs != want[r.Number] {
			t.Errorf("issue %d: Needs = %q, want %q", r.Number, r.Needs, want[r.Number])
		}
	}
}

// Classification: pure (fake forge). Fails when readBoard reads BoardItems instead of BoardStatuses.
func TestBuildAllReadsBoardStatusesNotBoardItems(t *testing.T) {
	board := &fakeBoard{items: threeItems()}
	got, err := BuildAll(context.Background(), []RepoSource{
		{Slug: "o/r", Src: statusesOnlySource{boardSource{threeIssues(), board}, t}, Board: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Statuses) != 3 {
		t.Errorf("statuses = %+v, want 3", got.Statuses)
	}
}

func TestBuildRepoSetsRepoOnItems(t *testing.T) {
	got, err := BuildRepo(context.Background(), RepoSource{Slug: "o/single", Src: questionSource(1)})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Questions) != 1 || got.Questions[0].Repo != "o/single" || got.Questions[0].Number != 1 {
		t.Errorf("Questions = %+v, want one of o/a#1", got.Questions)
	}
}

// Production change that turns it red: the question id not taken from the comment, the option
// texts dropped or put in the wrong sub-question, or Rights set for a question that grants none.
func TestBuildQuestionIDOptionsAndRights(t *testing.T) {
	const (
		choice = "🤖 Question\n\n**Question 1:** Which colour?\n- **1a)** Red\n- **1b)** Blue\n\n" +
			"**Question 2:** Which size?\n- **2a)** Small\n- **2b)** Large"
		pusher = "🤖 Question\nneed: do\nsha: abc123\n\nMay the workflow go along?"
		merge  = "🤖 Question\npoint: workflow-merge\npr: 12\nhead: def456\n\nMerge the workflow?"
	)
	at := "2026-01-01T10:00:00Z"
	src := &fakeSource{
		issues: []forge.Issue{issue(1), issue(2), issue(3), issue(4)},
		comments: map[int][]protocol.Comment{
			1: {{ID: 101, Body: choice, CreatedAt: at}},
			2: {{ID: 102, Body: pusher, CreatedAt: at}},
			3: {{ID: 103, Body: merge, CreatedAt: at}},
			4: {{ID: 104, Body: "🤖 Question\n\nWhy?", CreatedAt: at}},
		},
	}
	got, err := Build(context.Background(), src, nil, nil, repoconfig.Labels{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	type view struct {
		ID      int64
		Options string
		Rights  string
	}
	want := map[int]view{
		1: {101, `[["Red","Blue"],["Small","Large"]]`, "null"},
		2: {102, `[]`, `{"sha":"abc123","pr":0}`},
		3: {103, `[]`, `{"sha":"def456","pr":12}`},
		4: {104, `[]`, "null"},
	}
	if len(got.Questions) != len(want) {
		t.Fatalf("questions = %+v, want %d", got.Questions, len(want))
	}
	for _, q := range got.Questions {
		opts, _ := json.Marshal(q.Options)
		rights, _ := json.Marshal(q.Rights)
		if v := (view{q.ID, string(opts), string(rights)}); v != want[q.Number] {
			t.Errorf("#%d = %+v, want %+v", q.Number, v, want[q.Number])
		}
	}
}

// controllerItems has the issues 7, 70 and 8 on Controller.
func controllerItems() []forge.BoardItem {
	return []forge.BoardItem{
		{Repo: "o/r", Issue: 7, Status: "Controller"},
		{Repo: "o/r", Issue: 70, Status: "Controller"},
		{Repo: "o/r", Issue: 8, Status: "Controller"},
	}
}

func openPRStatuses(t *testing.T, src *fakeSource) map[int]bool {
	t.Helper()
	got, err := BuildAll(context.Background(), []RepoSource{
		{Slug: "o/r", Src: boardSource{src, &fakeBoard{items: controllerItems()}}, Board: true, Controller: true}})
	if err != nil {
		t.Fatal(err)
	}
	open := map[int]bool{}
	for _, s := range got.Statuses {
		open[s.Issue] = s.OpenPR
	}
	return open
}

// Classification: pure (fake forge). Fails when the match is a plain prefix: #7 would match
// issue-70-y, and #70 would not match its own branch.
func TestBuildAllOpenPRMatchesIssueBranchOnly(t *testing.T) {
	src := &fakeSource{prs: []forge.OpenPR{{Number: 1, HeadRef: "issue-7-x"}, {Number: 2, HeadRef: "fix-z"}, {Number: 3, HeadRef: "issue-8"}}}
	got := openPRStatuses(t, src)
	want := map[int]bool{7: true, 70: false, 8: true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("open_pr = %v, want %v", got, want)
	}
}

// Classification: pure (fake forge). Fails when a failing OpenPRs breaks the list or marks a PR.
func TestBuildAllOpenPRsErrorKeepsStatuses(t *testing.T) {
	src := &fakeSource{prsErr: errors.New("forge down")}
	got := openPRStatuses(t, src)
	if len(got) != 3 || got[7] || got[70] || got[8] {
		t.Errorf("open_pr = %v, want three statuses, none with an open PR", got)
	}
}

// Classification: pure (fake forge). Fails when OpenPRs is read for a repo without Controller items.
func TestBuildAllNoControllerItemsNoOpenPRsRead(t *testing.T) {
	src := &fakeSource{}
	got, err := BuildAll(context.Background(), []RepoSource{
		{Slug: "o/r", Src: boardSource{src, &fakeBoard{items: []forge.BoardItem{{Repo: "o/r", Issue: 1, Status: "Ready"}}}}, Board: true}})
	if err != nil || len(got.Statuses) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if n := src.prsCalls.Load(); n != 0 {
		t.Errorf("OpenPRs calls = %d, want 0", n)
	}
}
