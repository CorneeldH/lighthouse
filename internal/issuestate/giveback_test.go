package issuestate

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

func TestReturn(t *testing.T) {
	tests := []struct {
		name     string
		item     forge.BoardItem
		onBoard  bool
		board    bool
		want     Returned
		statuses []string
		items    int
	}{
		{"from Controller to To do", forge.BoardItem{ItemID: "I1", Status: "Controller", StatusName: "Controller"}, true, true,
			Returned{From: "Controller", OnBoard: true}, []string{"To do"}, 1},
		{"already To do", forge.BoardItem{ItemID: "I1", Status: "To do", StatusName: "To do"}, true, true,
			Returned{From: "To do", OnBoard: true}, nil, 1},
		{"no board configured", forge.BoardItem{ItemID: "I1", Status: "Controller"}, true, false,
			Returned{}, nil, 0},
		{"not on the board", forge.BoardItem{}, false, true,
			Returned{}, nil, 1},
		{"unknown status uses the board name", forge.BoardItem{ItemID: "I1", Status: forge.UnknownStatusPrefix + "x", StatusName: "On hold"}, true, true,
			Returned{From: "On hold", OnBoard: true}, []string{"To do"}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeForge{labels: []string{"blocked_external"}, item: tt.item, onBoard: tt.onBoard}
			got, err := Return(context.Background(), f, 7, "blocked_issue", keyLabels, tt.board)
			if err != nil {
				t.Fatal(err)
			}
			tt.want.Labeled = true
			tt.want.Label = LabelEdit{Add: []string{"blocked_issue"}, Remove: []string{"blocked_external"}}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Return = %#v, want %#v", got, tt.want)
			}
			if !reflect.DeepEqual(f.statuses, tt.statuses) {
				t.Errorf("SetStatus calls = %v, want %v", f.statuses, tt.statuses)
			}
			if f.itemCalls != tt.items {
				t.Errorf("IssueItem calls = %d, want %d", f.itemCalls, tt.items)
			}
		})
	}
}

func TestReturnStopsBeforeTheBoardOnAnEditError(t *testing.T) {
	f := &fakeForge{labels: []string{"needs_action"}, editErr: errors.New("boom"), onBoard: true,
		item: forge.BoardItem{ItemID: "I1", Status: "Controller"}}
	got, err := Return(context.Background(), f, 7, "needs_session", keyLabels, true)
	if err == nil {
		t.Fatal("Return gave no error")
	}
	if got.Labeled {
		t.Error("Labeled is true after a failed label edit")
	}
	if f.itemCalls != 0 || len(f.statuses) != 0 {
		t.Errorf("IssueItem calls %d, SetStatus calls %v; want none", f.itemCalls, f.statuses)
	}
}

func TestReturnReportsTheLabelBeforeABoardError(t *testing.T) {
	f := &fakeForge{labels: []string{"needs_action"}, onBoard: true, setErr: errors.New("board down"),
		item: forge.BoardItem{ItemID: "I1", Status: "Controller"}}
	got, err := Return(context.Background(), f, 7, "needs_session", keyLabels, true)
	if err == nil {
		t.Fatal("Return gave no error")
	}
	if !got.Labeled {
		t.Error("Labeled is false after a successful label edit")
	}
}

// closedEnv is an Env over a closed issue 7 in a repo without a board; only Issue may be read.
func closedEnv(t *testing.T, f *fakeForge) Env {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lighthouse.toml")
	if err := os.WriteFile(path, []byte("[forge]\nrepo = \"Owner/repo\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return Env{
		Config: func() (*config.Config, error) { return &config.Config{Path: path, Repo: "Owner/repo"}, nil },
		Forge:  func(context.Context) (forge.Forge, error) { return f, nil },
	}
}

// Red when GiveBack or Label stops checking the issue state before Return/Apply: the edit then lands.
func TestGiveBackRefusesClosedIssue(t *testing.T) {
	f := &fakeForge{labels: []string{"needs_action"}, closed: true}
	var out bytes.Buffer
	code := GiveBack(context.Background(), closedEnv(t, f), "7", "needs_session", &out)
	if code != 1 || !strings.Contains(out.String(), "closed") {
		t.Errorf("GiveBack = %d, %q; want 1 and a line that says closed", code, out.String())
	}
	if len(f.edits) != 0 || len(f.statuses) != 0 {
		t.Errorf("edits %v, statuses %v; want none", f.edits, f.statuses)
	}
}

func TestLabelRefusesClosedIssue(t *testing.T) {
	f := &fakeForge{labels: []string{"needs_action"}, closed: true}
	var out bytes.Buffer
	code := Label(context.Background(), closedEnv(t, f), "7", "needs_session", LabelOptions{}, &out)
	if code != 1 || !strings.Contains(out.String(), "closed") {
		t.Errorf("Label = %d, %q; want 1 and a line that says closed", code, out.String())
	}
	if len(f.edits) != 0 {
		t.Errorf("edits %v; want none", f.edits)
	}
}

// Red when open stops mapping a *forge.TokenError to exit 2.
func TestOpenMapsATokenErrorToExit2(t *testing.T) {
	env := closedEnv(t, &fakeForge{})
	env.Forge = func(context.Context) (forge.Forge, error) {
		return nil, &forge.TokenError{Kind: "github", Vars: []string{"GH_TOKEN"}}
	}
	var out bytes.Buffer
	if code := Show(context.Background(), env, "7", &out, nil); code != 2 || !strings.Contains(out.String(), "token") {
		t.Errorf("Show = %d, %q; want 2 and a token line", code, out.String())
	}
}

// labelModeEnv is an Env of a repo in label mode: no board, forge.status = "labels".
func labelModeEnv(t *testing.T, f forge.Forge) Env {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lighthouse.toml")
	if err := os.WriteFile(path, []byte("[forge]\nrepo = \"Owner/repo\"\nstatus = \"labels\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return Env{
		Config: func() (*config.Config, error) {
			return &config.Config{Path: path, Repo: "Owner/repo", StatusMode: config.StatusModeLabels}, nil
		},
		Forge: func(context.Context) (forge.Forge, error) { return f, nil },
		Run:   func(context.Context, string, int) (string, error) { return "", nil },
	}
}

// inputForge adds the reads input makes besides Issue and IssueItem.
type inputForge struct{ *fakeForge }

func (inputForge) BlockedBy(context.Context, int) ([]forge.Blocker, error)   { return nil, nil }
func (inputForge) Comments(context.Context, int) ([]protocol.Comment, error) { return nil, nil }

// Classification: logic. Fails when input reads no status in label mode: the state is then
// computed without the status label.
func TestInputLabelModeReadsStatusFromLabel(t *testing.T) {
	f := inputForge{&fakeForge{item: forge.BoardItem{Status: "In progress", StatusName: "In progress"}, onBoard: true}}
	env := labelModeEnv(t, f)
	var out bytes.Buffer
	tg, code := open(context.Background(), env, &out)
	if code != 0 {
		t.Fatalf("open = %d, %q", code, out.String())
	}
	in, _, err := tg.input(context.Background(), env, 7)
	if err != nil {
		t.Fatal(err)
	}
	if in.Status != "In progress" || f.itemCalls != 1 {
		t.Errorf("Status = %q after %d IssueItem calls; want In progress after 1", in.Status, f.itemCalls)
	}
}

// Classification: logic. Fails when GiveBack skips the status in label mode.
func TestGiveBackLabelMode(t *testing.T) {
	f := &fakeForge{labels: []string{"needs_action"}, onBoard: true, item: forge.BoardItem{ItemID: "I1", Status: "Controller", StatusName: "Controller"}}
	var out bytes.Buffer
	code := GiveBack(context.Background(), labelModeEnv(t, f), "7", "needs_session", &out)
	if code != 0 || !strings.Contains(out.String(), "board: #7 Controller → To do") {
		t.Errorf("GiveBack = %d, %q", code, out.String())
	}
	if !reflect.DeepEqual(f.statuses, []string{"To do"}) {
		t.Errorf("SetStatus calls = %v; want [To do]", f.statuses)
	}
}

// labelWithStatus runs Label key on issue 7 in a label-mode repo whose issue has the given status.
func labelWithStatus(t *testing.T, key, status string, onBoard bool) (*fakeForge, int, string) {
	t.Helper()
	f := &fakeForge{labels: []string{"2-area:x"}, onBoard: onBoard,
		item: forge.BoardItem{ItemID: "I1", Status: status, StatusName: status}}
	var out bytes.Buffer
	code := Label(context.Background(), labelModeEnv(t, f), "7", key, LabelOptions{}, &out)
	return f, code, out.String()
}

// Classification: logic. Fails when Label stops moving an In progress issue to To do after
// blocked_issue: the issue then stays at In progress with an active blocker.
func TestLabelBlockedIssueDemotesInProgress(t *testing.T) {
	f, code, out := labelWithStatus(t, "blocked_issue", "In progress", true)
	if code != 0 {
		t.Fatalf("Label = %d, %q", code, out)
	}
	if !reflect.DeepEqual(f.statuses, []string{ToDo}) {
		t.Errorf("SetStatus calls = %v, want [To do]", f.statuses)
	}
	if len(f.edits) != 1 || !strings.Contains(out, "In progress") {
		t.Errorf("edits %v, out %q; want one label edit and a line that names the move", f.edits, out)
	}
}

// Red when Label demotes Controller: the controller hand-off of #1156 then breaks.
func TestLabelBlockedIssueKeepsController(t *testing.T) {
	f, code, out := labelWithStatus(t, "blocked_issue", "Controller", true)
	if code != 0 || len(f.statuses) != 0 {
		t.Errorf("Label = %d, %q, SetStatus %v; want 0 and no SetStatus", code, out, f.statuses)
	}
}

// Red when a needs_* label demotes: only blocked_issue does.
func TestLabelNeedsSessionKeepsInProgress(t *testing.T) {
	for _, key := range []string{"needs_session", "needs_action", "blocked_external"} {
		f, code, out := labelWithStatus(t, key, "In progress", true)
		if code != 0 || len(f.statuses) != 0 {
			t.Errorf("Label %s = %d, %q, SetStatus %v; want 0 and no SetStatus", key, code, out, f.statuses)
		}
	}
}

func TestLabelBlockedIssueNotOnBoard(t *testing.T) {
	f, code, out := labelWithStatus(t, "blocked_issue", "In progress", false)
	if code != 0 || len(f.statuses) != 0 || len(f.edits) != 1 {
		t.Errorf("Label = %d, %q, SetStatus %v, edits %v; want 0, the label edit and no SetStatus", code, out, f.statuses, f.edits)
	}
}

// Red when a failed SetStatus rolls back or hides the label: the label stays, the error shows.
func TestLabelBlockedIssueStatusFailureKeepsLabel(t *testing.T) {
	f := &fakeForge{labels: nil, onBoard: true, setErr: errors.New("board down"),
		item: forge.BoardItem{ItemID: "I1", Status: "In progress"}}
	var out bytes.Buffer
	code := Label(context.Background(), labelModeEnv(t, f), "7", "blocked_issue", LabelOptions{}, &out)
	if code == 0 || !strings.Contains(out.String(), "board down") || !slices.Contains(f.labels, "blocked-issue") {
		t.Errorf("Label = %d, %q, labels %v; want an error and the label kept", code, out.String(), f.labels)
	}
}

func TestDemoteIfInProgressWithoutBoard(t *testing.T) {
	f := &fakeForge{onBoard: true, item: forge.BoardItem{ItemID: "I1", Status: "In progress"}}
	moved, err := DemoteIfInProgress(context.Background(), f, 7, "blocked_issue", keyLabels, false)
	if moved || err != nil || f.itemCalls != 0 {
		t.Errorf("moved %v, err %v, IssueItem calls %d; want false, nil, 0", moved, err, f.itemCalls)
	}
}

// Red when state return removes needs_action for a block or a block for needs_action (#1298):
// both orders keep both labels, one edit, no comment.
func TestReturnKeepsNeedsActionAndBlock(t *testing.T) {
	for _, block := range []string{"blocked_issue", "blocked_external"} {
		for _, first := range []string{"needs_action", block} {
			second := "needs_action"
			if first == "needs_action" {
				second = block
			}
			f := &fakeForge{labels: []string{first}}
			if _, err := Return(context.Background(), f, 7, second, keyLabels, false); err != nil {
				t.Fatal(err)
			}
			if len(f.edits) != 1 || len(f.comments) != 0 || len(f.labels) != 2 {
				t.Errorf("%s then %s: edits %d, comments %d, labels %v; want 1, 0, both", first, second, len(f.edits), len(f.comments), f.labels)
			}
		}
	}
}
