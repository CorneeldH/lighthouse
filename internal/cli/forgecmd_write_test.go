package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// writeForge is a forge.Forge that records the write calls and answers from fields; every other
// method panics on the nil embedded interface.
type writeForge struct {
	forge.Forge
	kind      string
	err       error // returned by every write
	changeErr error // returned by CreateChange next to a created change

	created   []forge.NewIssue
	edits     map[int]forge.IssueEdit
	comments  map[int]string
	changes   []forge.NewPR
	blocks    [][2]int
	calls     []string // board calls in order
	statusSet string

	item       forge.BoardItem
	onBoard    bool
	boardItems []forge.BoardItem // answer of BoardItems
	boardErr   error             // error of BoardItems
	restBlocks []forge.Blocker   // answer of BlockedBy, shaped as the REST read: MergedPR false, Status ""
	milestones []forge.Milestone
	msEdits    []msEdit
	closed     map[int]string // CloseIssue: number -> comment
	reopened   map[int]string
	issue      forge.Issue      // answer of CreateIssue and EditIssue when its Number is set
	posted     protocol.Comment // answer of the comment calls when its URL is set
	change     forge.Change     // answer of CreateChange when its Number is set
	milestone  forge.Milestone  // answer of CreateMilestone and EditMilestone when its Number is set
}

type msEdit struct {
	number                    int
	title, description, state *string
}

func (w *writeForge) Kind() string { return cmp.Or(w.kind, "github") }

func (w *writeForge) CreateIssue(_ context.Context, in forge.NewIssue) (forge.Issue, error) {
	if w.err != nil {
		return forge.Issue{}, w.err
	}
	w.created = append(w.created, in)
	if w.issue.Number != 0 {
		return w.issue, nil
	}
	return forge.Issue{Number: 41, URL: "https://x/issues/41"}, nil
}
func (w *writeForge) EditIssue(_ context.Context, n int, e forge.IssueEdit) (forge.Issue, error) {
	if w.edits == nil {
		w.edits = map[int]forge.IssueEdit{}
	}
	w.edits[n] = e
	if w.issue.Number != 0 {
		return w.issue, w.err
	}
	return forge.Issue{Number: n}, w.err
}
func (w *writeForge) CreateComment(_ context.Context, n int, body string) (protocol.Comment, error) {
	if w.comments == nil {
		w.comments = map[int]string{}
	}
	w.comments[n] = body
	if w.posted.URL != "" {
		return w.posted, w.err
	}
	return protocol.Comment{URL: "https://x/c/1"}, w.err
}
func (w *writeForge) CreateChangeComment(ctx context.Context, n int, body string) (protocol.Comment, error) {
	return w.CreateComment(ctx, n, body)
}
func (w *writeForge) AddBlocker(_ context.Context, n, by int) error {
	w.blocks = append(w.blocks, [2]int{n, by})
	return w.err
}
func (w *writeForge) IssueItem(context.Context, int) (forge.BoardItem, bool, error) {
	w.calls = append(w.calls, "IssueItem")
	return w.item, w.onBoard, w.err
}
func (w *writeForge) BoardItems(context.Context) ([]forge.BoardItem, error) {
	w.calls = append(w.calls, "BoardItems")
	return w.boardItems, w.boardErr
}
func (w *writeForge) BlockedBy(context.Context, int) ([]forge.Blocker, error) {
	w.calls = append(w.calls, "BlockedBy")
	return w.restBlocks, nil
}
func (w *writeForge) AddToBoard(context.Context, int) (forge.BoardItem, error) {
	w.calls = append(w.calls, "AddToBoard")
	return forge.BoardItem{ItemID: "new"}, w.err
}
func (w *writeForge) SetStatus(_ context.Context, it forge.BoardItem, status string) error {
	w.calls = append(w.calls, "SetStatus:"+it.ItemID)
	w.statusSet = status
	return w.err
}
func (w *writeForge) CreateChange(_ context.Context, in forge.NewPR) (forge.Change, error) {
	w.changes = append(w.changes, in)
	c := forge.Change{Number: 12, URL: "https://x/pull/12"}
	if w.change.Number != 0 {
		c = w.change
	}
	if w.changeErr != nil {
		return c, w.changeErr
	}
	if w.err != nil {
		return forge.Change{}, w.err // a plain write error created nothing
	}
	return c, nil
}
func (w *writeForge) Milestones(context.Context, string) ([]forge.Milestone, error) {
	return w.milestones, w.err
}
func (w *writeForge) CreateMilestone(_ context.Context, title, desc string) (forge.Milestone, error) {
	if w.milestone.Number != 0 {
		return w.milestone, w.err
	}
	return forge.Milestone{Number: 5, Title: title, Description: desc}, w.err
}
func (w *writeForge) EditMilestone(_ context.Context, n int, title, desc, state *string) (forge.Milestone, error) {
	w.msEdits = append(w.msEdits, msEdit{n, title, desc, state})
	if w.milestone.Number != 0 {
		return w.milestone, w.err
	}
	return forge.Milestone{Number: n}, w.err
}

func (w *writeForge) CloseIssue(_ context.Context, n int, comment string) error {
	if w.closed == nil {
		w.closed = map[int]string{}
	}
	w.closed[n] = comment
	return w.err
}
func (w *writeForge) ReopenIssue(_ context.Context, n int, comment string) error {
	if w.reopened == nil {
		w.reopened = map[int]string{}
	}
	w.reopened[n] = comment
	return w.err
}

func writeEnv(f forge.Forge) *forgeEnv {
	return &forgeEnv{
		open:   func(context.Context) (forge.Forge, error) { return f, nil },
		getenv: func(string) string { return "" }, // never the real controller run of the test gate
		branch: func() (string, error) { return "issue-9-x", nil },
		repo: func() (repoconfig.Repo, error) {
			return repoconfig.Repo{DefaultBranch: "trunk", Board: &repoconfig.Board{
				StatusOptions: map[string]string{"To do": "a", "In progress": "b", "Done": "c"}}}, nil
		},
	}
}

func bodyFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "body.md")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestIssueCreatePrintsNumberAndURL(t *testing.T) {
	w := &writeForge{}
	code, out, errOut := runForgeEnv(writeEnv(w), "issue", "create", "--title", "T", "--body-file", bodyFile(t, "the body\n"),
		"--label", "bug", "--label", "ready", "--milestone", "M3")
	if code != 0 || errOut != "" {
		t.Fatalf("code %d err %q", code, errOut)
	}
	if out != "41\nhttps://x/issues/41\n" {
		t.Errorf("out = %q", out)
	}
	want := []forge.NewIssue{{Title: "T", Body: "the body\n", Labels: []string{"bug", "ready"}, Milestone: "M3"}}
	if !reflect.DeepEqual(w.created, want) {
		t.Errorf("created = %+v, want %+v", w.created, want)
	}
}

func TestIssueCreateMissingBodyFileExit2(t *testing.T) {
	empty := bodyFile(t, "")
	missing := filepath.Join(t.TempDir(), "nope.md")
	for name, args := range map[string][]string{
		"no flag":  {"issue", "create", "--title", "T"},
		"missing":  {"issue", "create", "--title", "T", "--body-file", missing},
		"empty":    {"issue", "create", "--title", "T", "--body-file", empty},
		"no title": {"issue", "create", "--body-file", bodyFile(t, "x")},
	} {
		t.Run(name, func(t *testing.T) {
			w := &writeForge{}
			code, _, errOut := runForgeEnv(writeEnv(w), args...)
			if code != 2 || errOut == "" {
				t.Errorf("code %d err %q, want 2 with a message", code, errOut)
			}
			if len(w.created) != 0 {
				t.Errorf("the forge got a call: %+v", w.created)
			}
		})
	}
}

func TestIssueEditLabelsAndMilestone(t *testing.T) {
	w := &writeForge{}
	code, _, errOut := runForgeEnv(writeEnv(w), "issue", "edit", "7", "--add-label", "a", "--add-label", "b",
		"--remove-label", "c", "--milestone", "M4", "--title", "New", "--body-file", bodyFile(t, "nb"))
	if code != 0 || errOut != "" {
		t.Fatalf("code %d err %q", code, errOut)
	}
	title, body, ms := "New", "nb", "M4"
	want := forge.IssueEdit{Title: &title, Body: &body, Milestone: &ms, AddLabels: []string{"a", "b"}, RemoveLabels: []string{"c"}}
	if !reflect.DeepEqual(w.edits[7], want) {
		t.Errorf("edit = %+v, want %+v", w.edits[7], want)
	}
	// An empty --milestone removes the milestone: a non-nil pointer to "".
	w = &writeForge{}
	if code, _, e := runForgeEnv(writeEnv(w), "issue", "edit", "7", "--milestone", ""); code != 0 {
		t.Fatalf("code %d err %q", code, e)
	}
	if got := w.edits[7].Milestone; got == nil || *got != "" {
		t.Errorf("milestone = %v, want pointer to an empty string", got)
	}
}

func TestIssueEditNothingExit2(t *testing.T) {
	w := &writeForge{}
	code, _, errOut := runForgeEnv(writeEnv(w), "issue", "edit", "7")
	if code != 2 || !strings.Contains(errOut, "nothing to change") {
		t.Errorf("code %d err %q", code, errOut)
	}
	if len(w.edits) != 0 {
		t.Error("the forge got an edit")
	}
}

func TestIssueCommentSendsBody(t *testing.T) {
	w := &writeForge{}
	code, out, _ := runForgeEnv(writeEnv(w), "issue", "comment", "7", "--body-file", bodyFile(t, "hello"))
	if code != 0 || out != "https://x/c/1\n" || w.comments[7] != "hello" {
		t.Errorf("code %d out %q comments %v", code, out, w.comments)
	}
}

func TestIssueBlockPassesAPIRefusal(t *testing.T) {
	w := &writeForge{err: errors.New("403 Forbidden: blocking links need GitLab Premium")}
	code, _, errOut := runForgeEnv(writeEnv(w), "issue", "block", "7", "--by", "3")
	if code != 1 || !strings.Contains(errOut, "GitLab Premium") {
		t.Errorf("code %d err %q", code, errOut)
	}
	if !reflect.DeepEqual(w.blocks, [][2]int{{7, 3}}) {
		t.Errorf("blocks = %v, want [[7 3]]", w.blocks)
	}
	if code, _, _ := runForgeEnv(writeEnv(&writeForge{}), "issue", "block", "7"); code != 2 {
		t.Errorf("without --by: code %d, want 2", code)
	}
}

func TestIssueStatusMovesBoardItem(t *testing.T) {
	// Not on the board: AddToBoard first, then SetStatus on the item it returned.
	w := &writeForge{onBoard: false}
	code, _, errOut := runForgeEnv(writeEnv(w), "issue", "status", "7", "In progress")
	if code != 0 || errOut != "" {
		t.Fatalf("code %d err %q", code, errOut)
	}
	if want := []string{"IssueItem", "AddToBoard", "BoardItems", "SetStatus:new"}; !reflect.DeepEqual(w.calls, want) || w.statusSet != "In progress" {
		t.Errorf("calls %v status %q, want %v", w.calls, w.statusSet, want)
	}
	// On the board: no AddToBoard.
	w = &writeForge{onBoard: true, item: forge.BoardItem{ItemID: "old"}}
	if code, _, _ = runForgeEnv(writeEnv(w), "issue", "status", "7", "Done"); code != 0 {
		t.Fatalf("code %d", code)
	}
	if want := []string{"IssueItem", "SetStatus:old"}; !reflect.DeepEqual(w.calls, want) {
		t.Errorf("calls %v, want %v", w.calls, want)
	}
	// An unknown name: exit 2 naming the valid ones, no board call.
	w = &writeForge{}
	code, _, errOut = runForgeEnv(writeEnv(w), "issue", "status", "7", "Doing")
	if code != 2 || !strings.Contains(errOut, "Done, In progress, To do") {
		t.Errorf("code %d err %q", code, errOut)
	}
	if len(w.calls) != 0 {
		t.Errorf("board calls %v", w.calls)
	}
}

// The names of the block gate cases: the own repo, a second repo, and the statuses.
const (
	gateOwnRepo    = "Owner/repo"
	gateLibRepo    = "Other/lib"
	gateController = "Controller"
	gateInProgress = "In progress"
	gateToDo       = "To do"
)

var (
	gateOpen12   = forge.Blocker{Repo: gateOwnRepo, Issue: 12, State: "OPEN"}
	gateOpenLib3 = forge.Blocker{Repo: gateLibRepo, Issue: 3, State: "OPEN"}
)

// blockGateEnv is writeEnv with Controller among the statuses, for the cases of the block gate.
func blockGateEnv(f forge.Forge) *forgeEnv {
	env := writeEnv(f)
	env.repo = func() (repoconfig.Repo, error) {
		return repoconfig.Repo{DefaultBranch: "trunk", Board: &repoconfig.Board{StatusOptions: map[string]string{
			gateToDo: "a", gateInProgress: "b", "Done": "c", gateController: "d"}}}, nil
	}
	return env
}

// blockedForge is a writeForge whose issue 7 of the own repo is on the board, blocked by bs.
// Each extra item is listed on the board next to it.
func blockedForge(bs []forge.Blocker, extra ...forge.BoardItem) *writeForge {
	own := forge.BoardItem{ItemID: "old", Repo: gateOwnRepo, Issue: 7, Status: gateToDo}
	listed := own
	listed.BlockedBy = bs
	return &writeForge{onBoard: true, item: own, boardItems: append([]forge.BoardItem{listed}, extra...)}
}

// moveTo runs `forge issue status 7 <status>` against w.
func moveTo(w *writeForge, status string) (code int, errOut string) {
	code, _, errOut = runForgeEnv(blockGateEnv(w), "issue", "status", "7", status)
	return code, errOut
}

// issue3At lists issue 3 of repo on the board at status.
func issue3At(repo, status string) forge.BoardItem {
	return forge.BoardItem{ItemID: repo, Repo: repo, Issue: 3, Status: status}
}

// Classification: logic. Fails when the gate is dropped from `forge issue status` (SetStatus is
// called) or when the message leaves out a blocker or the repo of a cross-repo one.
func TestForgeIssueStatusRefusesBlocked(t *testing.T) {
	for _, status := range []string{gateController, gateInProgress} {
		w := blockedForge([]forge.Blocker{gateOpen12, gateOpenLib3})
		code, errOut := moveTo(w, status)
		if code != 1 || !strings.Contains(errOut, "#12") || !strings.Contains(errOut, gateLibRepo+"#3") {
			t.Errorf("%s: code %d err %q, want 1 naming #12 and Other/lib#3", status, code, errOut)
		}
		if slices.ContainsFunc(w.calls, func(c string) bool { return strings.HasPrefix(c, "SetStatus") }) || w.statusSet != "" {
			t.Errorf("%s: calls %v, want no SetStatus", status, w.calls)
		}
	}
}

// Classification: logic. Fails when the gate also guards To do: parking a blocked issue must
// always be possible.
func TestForgeIssueStatusAllowsToDo(t *testing.T) {
	w := blockedForge([]forge.Blocker{gateOpen12})
	if code, errOut := moveTo(w, gateToDo); code != 0 || w.statusSet != gateToDo {
		t.Errorf("code %d err %q status %q, want 0 and To do", code, errOut, w.statusSet)
	}
	if slices.Contains(w.calls, "BoardItems") {
		t.Errorf("calls %v: To do needs no board read", w.calls)
	}
}

// Classification: logic. Fails when the status of a blocker is looked up by number alone (issue
// 3 of the own repo sits at the other status) or when the #1004 exception is dropped.
func TestForgeIssueStatusSoleControllerBlockerAllowed(t *testing.T) {
	w := blockedForge([]forge.Blocker{gateOpenLib3}, issue3At(gateLibRepo, gateController), issue3At(gateOwnRepo, gateToDo))
	if code, errOut := moveTo(w, gateController); code != 0 || w.statusSet != gateController {
		t.Errorf("code %d err %q status %q, want 0 and Controller", code, errOut, w.statusSet)
	}
	// The same lone blocker at To do on the board refuses.
	w = blockedForge([]forge.Blocker{gateOpenLib3}, issue3At(gateLibRepo, gateToDo), issue3At(gateOwnRepo, gateController))
	if code, _ := moveTo(w, gateController); code != 1 || w.statusSet != "" {
		t.Errorf("blocker at To do: code %d status %q, want 1 and none", code, w.statusSet)
	}
}

// Classification: io. Fails when the gate reads the REST BlockedBy (MergedPR always false there)
// instead of the board read, which fills MergedPR from the merged linked PR of the blocker.
func TestForgeIssueStatusUsesBoardMergedPR(t *testing.T) {
	merged := gateOpen12
	merged.MergedPR = true
	w := blockedForge([]forge.Blocker{merged})
	w.restBlocks = []forge.Blocker{gateOpen12}
	if code, errOut := moveTo(w, gateInProgress); code != 0 || w.statusSet != gateInProgress {
		t.Errorf("code %d err %q status %q, want 0 and In progress", code, errOut, w.statusSet)
	}
}

// Classification: io. Fails when a failed board read blocks the move: the gate is fail-open on a
// read error, and says so on stderr.
func TestForgeIssueStatusBoardReadErrorFailsOpen(t *testing.T) {
	w := blockedForge(nil)
	w.boardErr = errors.New("board down")
	if code, errOut := moveTo(w, gateController); code != 0 || w.statusSet != gateController || !strings.Contains(errOut, "board down") {
		t.Errorf("code %d err %q status %q, want 0, Controller and a warning", code, errOut, w.statusSet)
	}
}

func TestPRCreateDefaultsHeadAndBase(t *testing.T) {
	w := &writeForge{}
	code, out, errOut := runForgeEnv(writeEnv(w), "pr", "create", "--title", "T", "--body-file", bodyFile(t, "pb"), "--milestone", "M1")
	if code != 0 {
		t.Fatalf("code %d err %q", code, errOut)
	}
	if out != "12\nhttps://x/pull/12\n" {
		t.Errorf("out = %q", out)
	}
	want := []forge.NewPR{{Title: "T", Body: "pb", Head: "issue-9-x", Base: "trunk", Milestone: "M1"}}
	if !reflect.DeepEqual(w.changes, want) {
		t.Errorf("changes = %+v, want %+v", w.changes, want)
	}
	w = &writeForge{}
	runForgeEnv(writeEnv(w), "pr", "create", "--title", "T", "--body-file", bodyFile(t, "pb"), "--head", "h", "--base", "b")
	if got := w.changes[0]; got.Head != "h" || got.Base != "b" {
		t.Errorf("explicit head/base lost: %+v", got)
	}
}

func TestPRCreatePrintsChangeBeforeFailing(t *testing.T) {
	w := &writeForge{changeErr: errors.New("PR #12 created (https://x/pull/12), but setting the milestone failed: boom")}
	code, out, errOut := runForgeEnv(writeEnv(w), "pr", "create", "--title", "T", "--body-file", bodyFile(t, "pb"))
	if code != 1 {
		t.Errorf("code = %d, want 1", code)
	}
	if out != "12\nhttps://x/pull/12\n" {
		t.Errorf("stdout = %q, want number and URL", out)
	}
	if !strings.Contains(errOut, "PR #12 created") {
		t.Errorf("stderr = %q, want the wrapped error", errOut)
	}
}

func TestPRCreateSaysMROnGitLab(t *testing.T) {
	args := []string{"pr", "create", "--title", "T", "--body-file", ""}
	args[5] = bodyFile(t, "pb")
	_, _, errOut := runForgeEnv(writeEnv(&writeForge{kind: "gitlab"}), args...)
	if !strings.Contains(errOut, "MR") || strings.Contains(errOut, "PR") {
		t.Errorf("gitlab text = %q, want MR", errOut)
	}
	_, _, errOut = runForgeEnv(writeEnv(&writeForge{}), args...)
	if !strings.Contains(errOut, "PR") || strings.Contains(errOut, "MR") {
		t.Errorf("github text = %q, want PR", errOut)
	}
}

func TestPRCommentSendsBody(t *testing.T) {
	w := &writeForge{}
	code, _, _ := runForgeEnv(writeEnv(w), "pr", "comment", "12", "--body-file", bodyFile(t, "lgtm"))
	if code != 0 || w.comments[12] != "lgtm" {
		t.Errorf("code %d comments %v", code, w.comments)
	}
}

func TestMilestoneCreateAndEdit(t *testing.T) {
	w := &writeForge{milestones: []forge.Milestone{{Number: 4, Title: "M4"}}}
	code, out, _ := runForgeEnv(writeEnv(w), "milestone", "create", "--title", "M5", "--description-file", bodyFile(t, "d"))
	if code != 0 || out != "5\n" {
		t.Errorf("create: code %d out %q", code, out)
	}
	code, _, errOut := runForgeEnv(writeEnv(w), "milestone", "edit", "M4", "--description-file", bodyFile(t, "new"))
	if code != 0 || len(w.msEdits) != 1 {
		t.Fatalf("edit: code %d err %q edits %v", code, errOut, w.msEdits)
	}
	if e := w.msEdits[0]; e.number != 4 || e.title != nil || e.description == nil || *e.description != "new" {
		t.Errorf("edit = %+v", e)
	}
	if code, _, _ = runForgeEnv(writeEnv(w), "milestone", "edit", "M4"); code != 2 {
		t.Errorf("edit nothing: code %d, want 2", code)
	}
}

func TestMilestoneEditGroupExit1(t *testing.T) {
	w := &writeForge{milestones: []forge.Milestone{{Number: 4, Title: "M4"}}, err: &forge.GroupMilestone{Number: 4}}
	code, _, errOut := runForgeEnv(writeEnv(w), "milestone", "edit", "M4", "--title", "N")
	if code != 1 || !strings.Contains(errOut, "lighthouse forge api") {
		t.Errorf("code %d err %q", code, errOut)
	}
}

func TestMilestoneAmbiguousExit2(t *testing.T) {
	amb := &forge.AmbiguousMilestone{Title: "M", Numbers: []int{3, 8}}
	code, _, errOut := runForgeEnv(writeEnv(&writeForge{err: amb}), "issue", "create", "--title", "T",
		"--body-file", bodyFile(t, "b"), "--milestone", "M")
	if code != 2 || !strings.Contains(errOut, "3") || !strings.Contains(errOut, "8") {
		t.Errorf("issue create: code %d err %q", code, errOut)
	}
	dup := &writeForge{milestones: []forge.Milestone{{Number: 3, Title: "M"}, {Number: 8, Title: "M"}}}
	code, _, errOut = runForgeEnv(writeEnv(dup), "milestone", "edit", "M", "--title", "N")
	if code != 2 || !strings.Contains(errOut, "3 and 8") || len(dup.msEdits) != 0 {
		t.Errorf("milestone edit: code %d err %q edits %v", code, errOut, dup.msEdits)
	}
}

func TestIssueCloseAndReopen(t *testing.T) {
	w := &writeForge{}
	if code, out, errOut := runForgeEnv(writeEnv(w), "issue", "close", "7"); code != 0 || out != "" {
		t.Fatalf("close: code %d out %q err %q", code, out, errOut)
	}
	if c, ok := w.closed[7]; !ok || c != "" {
		t.Errorf("closed = %v, want 7 with no comment", w.closed)
	}
	if code, _, _ := runForgeEnv(writeEnv(w), "issue", "close", "8", "--body-file", bodyFile(t, "klaar")); code != 0 || w.closed[8] != "klaar" {
		t.Errorf("close with body: code %d closed %v", code, w.closed)
	}
	if code, _, _ := runForgeEnv(writeEnv(w), "issue", "reopen", "7", "--body-file", bodyFile(t, "toch niet")); code != 0 || w.reopened[7] != "toch niet" {
		t.Errorf("reopen with body: code %d reopened %v", code, w.reopened)
	}
	if code, _, _ := runForgeEnv(writeEnv(w), "issue", "reopen", "9"); code != 0 || len(w.reopened) != 2 || w.reopened[9] != "" {
		t.Errorf("reopen: code %d reopened %v", code, w.reopened)
	}
	if code, _, _ := runForgeEnv(writeEnv(w), "issue", "close", "7", "--body-file", "/nonexistent"); code != 2 {
		t.Errorf("missing body file: code %d, want 2", code)
	}
	if code, _, _ := runForgeEnv(writeEnv(&writeForge{err: errors.New("boom")}), "issue", "close", "7"); code != 1 {
		t.Errorf("forge error: code %d, want 1", code)
	}
}

func TestMilestoneEditState(t *testing.T) {
	w := &writeForge{milestones: []forge.Milestone{{Number: 4, Title: "M4"}}}
	code, _, errOut := runForgeEnv(writeEnv(w), "milestone", "edit", "M4", "--state", "closed")
	if code != 0 || len(w.msEdits) != 1 {
		t.Fatalf("code %d err %q edits %v", code, errOut, w.msEdits)
	}
	if e := w.msEdits[0]; e.number != 4 || e.title != nil || e.state == nil || *e.state != "closed" {
		t.Errorf("edit = %+v", e)
	}
	if code, _, errOut = runForgeEnv(writeEnv(w), "milestone", "edit", "M4", "--state", "weird"); code != 2 || !strings.Contains(errOut, "weird") || len(w.msEdits) != 1 {
		t.Errorf("bad state: code %d err %q edits %d", code, errOut, len(w.msEdits))
	}
}

func TestForgeIssueStatusReadFailsOnBrokenConfig(t *testing.T) {
	w := &writeForge{}
	e := writeEnv(w)
	e.repo = func() (repoconfig.Repo, error) { return repoconfig.Repo{}, errors.New("bad lighthouse.toml") }
	code, out, errOut := runForgeEnv(e, "issue", "status", "7")
	if code != forgeExitUsage || out != "" || !strings.Contains(errOut, "bad lighthouse.toml") {
		t.Errorf("code %d out %q err %q", code, out, errOut)
	}
	if len(w.calls) != 0 {
		t.Errorf("calls %v, want none", w.calls)
	}
}

func TestForgeIssueStatusReads(t *testing.T) {
	noBoard := func(f forge.Forge) *forgeEnv {
		e := writeEnv(f)
		e.repo = func() (repoconfig.Repo, error) { return repoconfig.Repo{DefaultBranch: "trunk"}, nil }
		return e
	}
	tests := []struct {
		name      string
		w         *writeForge
		env       func(forge.Forge) *forgeEnv
		want      map[string]any
		wantCalls []string
	}{
		{"on the board", &writeForge{onBoard: true, item: forge.BoardItem{Status: "In progress"}}, writeEnv,
			map[string]any{"board": true, "on_board": true, "status": "In progress"}, []string{"IssueItem"}},
		{"not on the board", &writeForge{}, writeEnv,
			map[string]any{"board": true, "on_board": false, "status": nil}, []string{"IssueItem"}},
		{"on the board without status", &writeForge{onBoard: true}, writeEnv,
			map[string]any{"board": true, "on_board": true, "status": nil}, []string{"IssueItem"}},
		{"no board configured", &writeForge{}, noBoard,
			map[string]any{"board": false, "on_board": false, "status": nil}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errOut := runForgeEnv(tc.env(tc.w), "issue", "status", "7")
			if code != 0 || errOut != "" {
				t.Fatalf("code %d err %q", code, errOut)
			}
			var got map[string]any
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("out %q: %v", out, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
			if !reflect.DeepEqual(tc.w.calls, tc.wantCalls) {
				t.Errorf("calls %v, want %v", tc.w.calls, tc.wantCalls)
			}
		})
	}
}

// advisoryForge records the private reports it was asked to file and answers from fields.
type advisoryForge struct {
	forge.Forge
	filed      []forge.NewAdvisory
	advisory   forge.Advisory
	visibility string
	err        error
}

func (a *advisoryForge) CreateAdvisory(_ context.Context, in forge.NewAdvisory) (forge.Advisory, error) {
	a.filed = append(a.filed, in)
	return a.advisory, a.err
}

func (a *advisoryForge) Visibility(context.Context) (string, error) { return a.visibility, a.err }

func TestAdvisoryCreatePrintsIDAndURL(t *testing.T) {
	a := &advisoryForge{advisory: forge.Advisory{ID: "GHSA-1", URL: "https://x/advisories/GHSA-1"}}
	code, out, errOut := runForgeEnv(writeEnv(a), "advisory", "create", "--title", "T", "--body-file", bodyFile(t, "the body\n"), "--severity", "high")
	if code != 0 || errOut != "" {
		t.Fatalf("code %d err %q", code, errOut)
	}
	if out != "GHSA-1\nhttps://x/advisories/GHSA-1\n" {
		t.Errorf("out = %q", out)
	}
	want := []forge.NewAdvisory{{Title: "T", Body: "the body\n", Severity: "high"}}
	if !reflect.DeepEqual(a.filed, want) {
		t.Errorf("filed = %+v, want %+v", a.filed, want)
	}
}

func TestAdvisoryCreateUsageErrorsMakeNoRequest(t *testing.T) {
	body := bodyFile(t, "x")
	for name, args := range map[string][]string{
		"bad severity":    {"advisory", "create", "--title", "T", "--body-file", body, "--severity", "bogus"},
		"no severity":     {"advisory", "create", "--title", "T", "--body-file", body},
		"no body file":    {"advisory", "create", "--title", "T", "--severity", "low"},
		"empty body file": {"advisory", "create", "--title", "T", "--body-file", bodyFile(t, ""), "--severity", "low"},
		"no title":        {"advisory", "create", "--body-file", body, "--severity", "low"},
	} {
		t.Run(name, func(t *testing.T) {
			a := &advisoryForge{}
			code, out, errOut := runForgeEnv(writeEnv(a), args...)
			if code != 2 || errOut == "" || out != "" {
				t.Errorf("code %d out %q err %q, want 2 with a message", code, out, errOut)
			}
			if len(a.filed) != 0 {
				t.Errorf("the forge got a call: %+v", a.filed)
			}
		})
	}
}

func TestAdvisoryCreateDeniedFailsWithoutOutput(t *testing.T) {
	a := &advisoryForge{err: fmt.Errorf("%w: no", forge.ErrAdvisoryDenied)}
	code, out, errOut := runForgeEnv(writeEnv(a), "advisory", "create", "--title", "T", "--body-file", bodyFile(t, "x"), "--severity", "low")
	if code == 0 || out != "" || errOut == "" {
		t.Errorf("code %d out %q err %q, want a failure with a message and no stdout", code, out, errOut)
	}
}

func TestForgeVisibility(t *testing.T) {
	for _, v := range []string{"public", "internal", "private"} {
		code, out, errOut := runForgeEnv(writeEnv(&advisoryForge{visibility: v}), "visibility")
		if code != 0 || errOut != "" || out != v+"\n" {
			t.Errorf("%s: code %d out %q err %q", v, code, out, errOut)
		}
	}
	code, out, errOut := runForgeEnv(writeEnv(&advisoryForge{err: errors.New("boom")}), "visibility")
	if code == 0 || out != "" || errOut == "" {
		t.Errorf("error: code %d out %q err %q", code, out, errOut)
	}
}

// labelEnv is writeEnv for a repo in label mode: no [forge.board], forge.status = "labels".
func labelEnv(f forge.Forge) *forgeEnv {
	e := writeEnv(f)
	e.repo = func() (repoconfig.Repo, error) {
		return repoconfig.Repo{DefaultBranch: "trunk", StatusMode: "labels"}, nil
	}
	return e
}

// statusCmd runs `issue status <args>` on env.
func statusCmd(e *forgeEnv, args ...string) (int, string, string) {
	return runForgeEnv(e, append([]string{"issue", "status"}, args...)...)
}

// Classification: logic. Fails when label mode keeps the board's names or rejects its own.
func TestIssueStatusLabelModeValidNames(t *testing.T) {
	w := &writeForge{}
	code, _, errOut := statusCmd(labelEnv(w), "7", "Doing")
	if code != 2 || !strings.Contains(errOut, "Controller, Done, In progress, To do") {
		t.Errorf("code %d err %q", code, errOut)
	}
	if code, _, _ = statusCmd(labelEnv(w), "7", "Controller"); code != 0 {
		t.Errorf("Controller: code %d", code)
	}
}

// Classification: logic. Fails when label mode reports no board.
func TestIssueStatusLabelModeReadShape(t *testing.T) {
	w := &writeForge{onBoard: true, item: forge.BoardItem{Status: "Controller"}}
	code, out, errOut := statusCmd(labelEnv(w), "7")
	if code != 0 || errOut != "" {
		t.Fatalf("code %d err %q", code, errOut)
	}
	var got, want map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"board": true, "on_board": true, "status": "Controller"}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Classification: io. Fails when SetStatus adds the new label next to the old one (the
// GitHub client PUTs the whole set), or when two status labels are not read as unknown.
func TestIssueStatusLabelModeSetReplacesLabel(t *testing.T) {
	srv := forgetest.New(t)
	srv.Issues = map[int]map[string]any{3: forgetest.RESTIssue(3, "open", "2026-10-30T10:00:00Z", "to-do", "controller")}
	labels := repoconfig.Labels{StatusToDo: "to-do", StatusInProgress: "in-progress", StatusController: "controller"}
	c := forge.New("o/r", "t")
	c.BaseURL = srv.URL()
	c.LabelStatus = &labels
	code, out, errOut := statusCmd(labelEnv(c), "3")
	if code != 0 || errOut != "" || !strings.Contains(out, "unknown:") {
		t.Fatalf("read: code %d out %q err %q; want an unknown: status", code, out, errOut)
	}
	if code, _, errOut = statusCmd(labelEnv(c), "3", "In progress"); code != 0 {
		t.Fatalf("set: code %d err %q", code, errOut)
	}
	is, err := c.Issue(context.Background(), 3)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(is.Labels, []string{"in-progress"}) {
		t.Errorf("labels = %v; want only in-progress", is.Labels)
	}
}

// blockedEnv is writeEnv with the blocking labels configured, or with no lighthouse.toml.
func blockedEnv(w *writeForge, noConfig bool) *forgeEnv {
	e := writeEnv(w)
	if noConfig {
		e.repo = func() (repoconfig.Repo, error) { return repoconfig.Repo{}, errors.New("no lighthouse.toml") }
		return e
	}
	base := e.repo
	e.repo = func() (repoconfig.Repo, error) {
		r, err := base()
		r.Labels = repoconfig.Labels{BlockedIssue: "blocked_issue"}
		return r, err
	}
	return e
}

// Classification: logic. Fails when `issue edit --add-label` of the blocked_issue label leaves an
// In progress issue at In progress; and when another label, or a missing lighthouse.toml, moves it.
func TestForgeIssueEditAddBlockedLabelDemotes(t *testing.T) {
	tests := []struct {
		name     string
		label    string
		status   string
		noConfig bool
		want     string
	}{
		{"blocked_issue at In progress", "blocked_issue", "In progress", false, "To do"},
		{"blocked_issue at Controller", "blocked_issue", "Controller", false, ""},
		{"another label", "bug", "In progress", false, ""},
		{"no lighthouse.toml", "blocked_issue", "In progress", true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &writeForge{onBoard: true, item: forge.BoardItem{ItemID: "I1", Status: tt.status}}
			code, out, errOut := runForgeEnv(blockedEnv(w, tt.noConfig), "issue", "edit", "7", "--add-label", tt.label)
			if code != 0 || out != "" {
				t.Fatalf("code %d out %q err %q", code, out, errOut)
			}
			if w.statusSet != tt.want {
				t.Errorf("status set = %q, want %q", w.statusSet, tt.want)
			}
			// The move is told on stderr, like `state label` tells it, and only when it happened.
			wantErr := ""
			if tt.want != "" {
				wantErr = "board: #7 In progress → To do\n"
			}
			if errOut != wantErr {
				t.Errorf("stderr = %q, want %q", errOut, wantErr)
			}
		})
	}
}

// Classification: contract. Fails when the board line of a demotion lands on stdout: with --json
// stdout must stay one JSON document.
func TestForgeIssueEditDemoteKeepsJSONClean(t *testing.T) {
	w := &writeForge{onBoard: true, item: forge.BoardItem{ItemID: "I1", Status: "In progress"}}
	code, out, errOut := runForgeEnv(blockedEnv(w, false), "issue", "edit", "7", "--add-label", "blocked_issue", "--json")
	if code != 0 || strings.Contains(out, "board:") || !strings.Contains(errOut, "board: #7 In progress → To do") {
		t.Errorf("code %d out %q err %q", code, out, errOut)
	}
}
