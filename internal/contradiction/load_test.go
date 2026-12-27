package contradiction

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

const (
	kindGitHub = "github"
	kindGitLab = "gitlab"
)

var errBoom = errors.New("boom")

// loadFake is a forge with a board, a planning read and comments; it counts what is read.
type loadFake struct {
	forge.Forge
	kind        string
	board       []forge.BoardItem
	plan        forge.Planning
	comments    []protocol.Comment
	commentsErr error
	boardCalls  int
	commentCall int
}

func (f *loadFake) Kind() string { return f.kind }
func (f *loadFake) BoardItems(context.Context) ([]forge.BoardItem, error) {
	f.boardCalls++
	return f.board, nil
}
func (f *loadFake) Planning(context.Context) (forge.Planning, error) { return f.plan, nil }
func (f *loadFake) Comments(context.Context, int) ([]protocol.Comment, error) {
	f.commentCall++
	return f.comments, f.commentsErr
}

func planIssue(n int, labels ...string) forge.PlanIssue {
	return forge.PlanIssue{Number: n, Labels: append([]string{}, labels...)}
}

func boardItem(n int, status string, labels []string, blockers ...forge.Blocker) forge.BoardItem {
	return forge.BoardItem{
		Repo: testRepo, Issue: n, Status: status, IssueState: stateOpen, Labels: labels, BlockedBy: blockers,
		IssueUpdatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

func source(f *loadFake) Source {
	return Source{Slug: testRepo, Forge: f, Labels: testLabels, Board: true}
}

func uncheckedKeys(res Result) []string {
	var out []string
	for _, u := range res.Unchecked {
		out = append(out, u.Rule)
	}
	return out
}

func TestLoadBlockedLapsedComesFromBoardNotPlanning(t *testing.T) {
	f := &loadFake{
		kind: kindGitHub,
		plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(1, lblWait)}}, // Planning drops closed blockers
		board: []forge.BoardItem{
			boardItem(1, "To do", []string{lblWait}, forge.Blocker{Repo: testRepo, Issue: 9, State: "CLOSED", MergedPR: true}),
		},
	}
	res, err := Load(context.Background(), []Source{source(f)})
	if err != nil {
		t.Fatal(err)
	}
	if got := findingRules(res); !slices.Equal(got, []string{"blocked-lapsed"}) {
		t.Fatalf("findings = %v, want blocked-lapsed", got)
	}
}

func TestLoadMilestoneStateComesFromPlanning(t *testing.T) {
	pi := planIssue(1)
	pi.Milestone = &forge.Milestone{Number: 3, State: "closed"}
	f := &loadFake{kind: kindGitHub, plan: forge.Planning{Issues: []forge.PlanIssue{pi}}, board: []forge.BoardItem{boardItem(1, "To do", nil)}}
	res, err := LoadRepo(context.Background(), source(f))
	if err != nil {
		t.Fatal(err)
	}
	if got := findingRules(res); !slices.Equal(got, []string{"closed-milestone"}) {
		t.Fatalf("findings = %v, want closed-milestone", got)
	}
}

func TestLoadOffBoardIssueIsUnchecked(t *testing.T) {
	f := &loadFake{kind: kindGitHub, plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(7, lblWait)}}}
	res, err := LoadRepo(context.Background(), source(f))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 0 || !slices.Equal(uncheckedKeys(res), []string{RuleOffBoard}) {
		t.Fatalf("got %+v, want only an off-board Unchecked", res)
	}
}

func TestLoadSkipsOtherReposAndClosedItems(t *testing.T) {
	other := boardItem(1, "To do", []string{lblWait})
	other.Repo = "o/other"
	closedItem := boardItem(2, "To do", []string{lblWait})
	closedItem.IssueState = "CLOSED"
	f := &loadFake{
		kind:  kindGitHub,
		plan:  forge.Planning{Issues: []forge.PlanIssue{planIssue(1, lblWait), planIssue(2, lblWait)}},
		board: []forge.BoardItem{other, closedItem},
	}
	res, err := LoadRepo(context.Background(), source(f))
	if err != nil {
		t.Fatal(err)
	}
	// Both issues are open here but have no usable board item: off board, no finding.
	if len(res.Findings) != 0 || !strings.Contains(res.Unchecked[0].Reason, "1, 2") {
		t.Fatalf("got %+v, want both issues off board", res)
	}
}

func TestLoadClosedBoardIssueIsNotChecked(t *testing.T) {
	closedItem := boardItem(2, "To do", []string{lblWait})
	closedItem.IssueState = "CLOSED"
	f := &loadFake{kind: kindGitHub, board: []forge.BoardItem{closedItem}}
	res, err := LoadRepo(context.Background(), source(f))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 0 || len(res.Unchecked) != 0 {
		t.Fatalf("got %+v, want nothing", res)
	}
}

func TestLoadGitLabMakesBlockerRulesUnchecked(t *testing.T) {
	f := &loadFake{kind: kindGitLab, plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(1, lblWait)}}, board: []forge.BoardItem{boardItem(1, "To do", []string{lblWait})}}
	res, err := LoadRepo(context.Background(), source(f))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"blocked-lapsed", "blocked-without-relation", "relation-without-label", "wait-cycle"}
	if got := uncheckedKeys(res); !slices.Equal(got, want) {
		t.Fatalf("unchecked = %v, want %v", got, want)
	}
	if res.Unchecked[0].Reason != gitlabReason || len(res.Findings) != 0 {
		t.Fatalf("got %+v", res)
	}
}

func TestLoadWithoutBoardReadsNoBoard(t *testing.T) {
	pi := planIssue(1, lblAction, lblWait)
	pi.Milestone = &forge.Milestone{State: "closed"}
	f := &loadFake{kind: kindGitHub, plan: forge.Planning{Issues: []forge.PlanIssue{pi}}}
	s := source(f)
	s.Board = false
	res, err := LoadRepo(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	if f.boardCalls != 0 {
		t.Fatalf("BoardItems called %d times", f.boardCalls)
	}
	if got := findingRules(res); !slices.Equal(got, []string{"action-with-block", "closed-milestone"}) {
		t.Fatalf("findings = %v", got)
	}
	for _, u := range res.Unchecked {
		if u.Reason != reasonNoBoard {
			t.Errorf("unchecked %+v, want reason %q", u, reasonNoBoard)
		}
	}
	if len(res.Unchecked) != len(boardRules) {
		t.Fatalf("unchecked = %v", uncheckedKeys(res))
	}
}

// parkedCase is one issue on Controller or another status, and whether OwnParked may be asked.
type parkedCase struct {
	name     string
	status   string
	labels   []string
	blockers []forge.Blocker
	calls    int
}

func TestLoadOwnParkedOnlyForControllerWithBlock(t *testing.T) {
	tests := []parkedCase{
		{"controller with label", "Controller", []string{lblWait}, nil, 1},
		{"controller with open blocker", "Controller", nil, []forge.Blocker{open(9)}, 1},
		{"controller without block", "Controller", nil, nil, 0},
		{"to do with block", "To do", []string{lblWait}, nil, 0},
		{"in progress with block", "In progress", []string{lblWait}, nil, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := &loadFake{kind: kindGitHub, plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(1, tc.labels...)}},
				board: []forge.BoardItem{boardItem(1, tc.status, tc.labels, tc.blockers...)}}
			s := source(f)
			calls := 0
			s.OpenRuns = func(context.Context) (map[int]bool, error) { return map[int]bool{}, nil }
			s.OwnParked = func(_ context.Context, issue int, at time.Time) (bool, error) {
				calls++
				if issue != 1 || at.IsZero() {
					t.Errorf("OwnParked(%d, %v)", issue, at)
				}
				return true, nil
			}
			if _, err := LoadRepo(context.Background(), s); err != nil {
				t.Fatal(err)
			}
			if calls != tc.calls {
				t.Fatalf("OwnParked calls = %d, want %d", calls, tc.calls)
			}
		})
	}
}

func TestLoadOwnParkedSuppressesFinding(t *testing.T) {
	f := &loadFake{kind: kindGitHub, plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(1, lblWait)}},
		board: []forge.BoardItem{boardItem(1, "Controller", []string{lblWait}, open(9))}}
	for parked, want := range map[bool][]string{true: nil, false: {ruleActive}} {
		s := source(f)
		s.OpenRuns = func(context.Context) (map[int]bool, error) { return map[int]bool{}, nil }
		s.OwnParked = func(context.Context, int, time.Time) (bool, error) { return parked, nil }
		res, err := LoadRepo(context.Background(), s)
		if err != nil {
			t.Fatal(err)
		}
		if got := findingRules(res); !slices.Equal(got, want) {
			t.Fatalf("parked=%v: findings = %v, want %v", parked, got, want)
		}
	}
}

func TestLoadCommentsErrorIsAnError(t *testing.T) {
	f := &loadFake{kind: kindGitHub, commentsErr: errBoom, plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(1, lblWait)}},
		board: []forge.BoardItem{boardItem(1, "Controller", []string{lblWait})}}
	s := source(f)
	s.OpenRuns = func(context.Context) (map[int]bool, error) { return map[int]bool{}, nil }
	s.OwnParked = func(ctx context.Context, issue int, _ time.Time) (bool, error) {
		return dispatch.OwnParked(ctx, f, issue, "bot", func(context.Context, string) (bool, error) { return true, nil })
	}
	res, err := Load(context.Background(), []Source{s})
	if !errors.Is(err, errBoom) || !strings.HasPrefix(err.Error(), testRepo+": ") {
		t.Fatalf("err = %v, want slug-prefixed boom", err)
	}
	if res.Findings != nil || res.Unchecked != nil {
		t.Fatalf("partial result %+v", res)
	}
}

func TestLoadOpenRunsOnlyWhenNeeded(t *testing.T) {
	quiet := &loadFake{kind: kindGitHub, plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(1)}}, board: []forge.BoardItem{boardItem(1, "To do", nil)}}
	blocked := &loadFake{kind: kindGitHub, plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(1)}}, board: []forge.BoardItem{boardItem(1, "Controller", nil, open(9))}}
	for f, want := range map[*loadFake]int{quiet: 0, blocked: 1} {
		calls := 0
		s := source(f)
		s.OpenRuns = func(context.Context) (map[int]bool, error) { calls++; return map[int]bool{}, nil }
		if _, err := LoadRepo(context.Background(), s); err != nil {
			t.Fatal(err)
		}
		if calls != want {
			t.Fatalf("OpenRuns calls = %d, want %d", calls, want)
		}
	}
}

func TestLoadWithoutOpenRunsReaderMarksRunRulesUnchecked(t *testing.T) {
	f := &loadFake{kind: kindGitHub, plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(1)}}, board: []forge.BoardItem{boardItem(1, "To do", nil, open(9))}}
	res, err := LoadRepo(context.Background(), source(f))
	if err != nil {
		t.Fatal(err)
	}
	if got := uncheckedKeys(res); !slices.Equal(got, []string{ruleActive, "relation-without-label"}) {
		t.Fatalf("unchecked = %v", got)
	}
}

func TestLoadSeveralReposMergesAndFailsWhole(t *testing.T) {
	a := &loadFake{kind: kindGitHub, plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(1, lblWait)}}, board: []forge.BoardItem{boardItem(1, "To do", []string{lblWait})}}
	b := &loadFake{kind: kindGitHub, plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(2, lblWait)}}, board: []forge.BoardItem{boardItem(2, "To do", []string{lblWait})}}
	sb := source(b)
	sb.Slug = "o/b"
	b.board[0].Repo = "o/b"
	res, err := Load(context.Background(), []Source{source(a), sb})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 2 || res.Findings[0].Repo != testRepo || res.Findings[1].Repo != "o/b" {
		t.Fatalf("findings = %+v", res.Findings)
	}
	empty, err := Load(context.Background(), nil)
	if err != nil || empty.Findings == nil || empty.Unchecked == nil {
		t.Fatalf("empty = %+v, %v", empty, err)
	}
}

// blockerOnBoard is issue 1 on Controller without a wait label, blocked by open issue 9 of repo,
// whose own board item has status.
func blockerOnBoard(repo, status string) *loadFake {
	blocker := boardItem(9, status, nil)
	blocker.Repo = repo
	return &loadFake{kind: kindGitHub, plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(1)}},
		board: []forge.BoardItem{boardItem(1, statusController, nil, forge.Blocker{Repo: repo, Issue: 9, State: stateOpen}), blocker}}
}

// The board read leaves Blocker.Status empty; Load fills it from the item of the blocker, of any
// repo, so a lone blocker on Controller is the exception of #1004 and no contradiction.
func TestLoadBlockerStatusFromBoard(t *testing.T) {
	const other, toDo = "o/other", "To do"
	both := []string{keyRelationWithoutLabel, ruleActive}
	tests := []struct {
		name, repo, status string
		want               []string
	}{
		{"same repo on Controller", testRepo, statusController, nil},
		{"other repo on Controller", other, statusController, nil},
		{"same repo on To do", testRepo, toDo, both},
		{"other repo on To do", other, toDo, both},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := source(blockerOnBoard(tc.repo, tc.status))
			s.OpenRuns = func(context.Context) (map[int]bool, error) { return map[int]bool{}, nil }
			res, err := LoadRepo(context.Background(), s)
			if err != nil {
				t.Fatal(err)
			}
			if got := findingRules(res); !slices.Equal(got, tc.want) {
				t.Fatalf("findings = %v, want %v", got, tc.want)
			}
		})
	}
}

// The real dispatch.OwnParked sees a new Parked (stays: controller) on a Controller issue with a
// blocker: ParkedByTick is true and the finding "Controller but blocked" stays away.
func TestLoadNewParkedSuppressesFindingWithRealOwnParked(t *testing.T) {
	f := &loadFake{kind: kindGitHub, plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(1, lblWait)}},
		board:    []forge.BoardItem{boardItem(1, "Controller", []string{lblWait}, open(9))},
		comments: []protocol.Comment{{ID: 1, Author: "bot", Body: "🤖 Geparkeerd\nblocked_by: o/r#9\nstays: controller"}}}
	s := source(f)
	s.OpenRuns = func(context.Context) (map[int]bool, error) { return map[int]bool{}, nil }
	s.OwnParked = func(ctx context.Context, issue int, _ time.Time) (bool, error) {
		return dispatch.OwnParked(ctx, f, issue, "bot", func(context.Context, string) (bool, error) { return true, nil })
	}
	res, err := LoadRepo(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	if got := findingRules(res); len(got) != 0 {
		t.Fatalf("findings = %v, want none", got)
	}
}
