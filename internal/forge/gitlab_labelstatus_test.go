package forge_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/gitlabtest"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

const (
	lblController = "3-controller"
	lblToDo       = "3-to-do"
	lblInProgress = "3-in-progress"
	lblBug        = "bug"
	stController  = "Controller"
	stDone        = "Done"
	glOpened      = "opened"
	glProject     = "g/p"
	keyRemove     = "remove_labels"
)

// gitlabLabelsOn opens a label-mode client, with no [forge.board], on a fresh fake of g/p.
func gitlabLabelsOn(t *testing.T) (*gitlabtest.Server, forge.Forge) {
	t.Helper()
	srv := gitlabtest.New(t)
	srv.Login = "lh-bot"
	srv.Project = glProject
	names := &repoconfig.Labels{StatusToDo: lblToDo, StatusInProgress: lblInProgress, StatusController: lblController}
	f, err := forge.Open(forge.Config{Kind: "gitlab", Repo: srv.Project, Token: "secret-token", BaseURL: srv.URL(), LabelStatus: names})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return srv, f
}

func labelIssueOn(srv *gitlabtest.Server, n int, state string, labels ...string) {
	is := boardIssue(n, state, time.Now())
	is["labels"] = labels
	srv.AddIssue(is)
}

// Classification: io. Fails when the status still comes from the STATUS widget, or the board
// config is required in label mode.
func TestGitLabLabelBoardItemsStatusFromLabel(t *testing.T) {
	srv, f := gitlabLabelsOn(t)
	labelIssueOn(srv, 1, glOpened, lblController, lblBug)
	labelIssueOn(srv, 2, glOpened, lblBug)
	srv.SetStatuses(stDone)
	srv.SetWorkItemStatus(2, stDone) // the widget must be ignored
	items, err := f.BoardItems(t.Context())
	if err != nil {
		t.Fatalf("BoardItems: %v", err)
	}
	got := map[int][3]string{}
	for _, it := range items {
		got[it.Issue] = [3]string{it.Status, it.StatusName, it.Priority}
	}
	want := map[int][3]string{1: {stController, stController, ""}, 2: {"", "", ""}}
	if len(got) != 2 || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("status, name, priority per issue = %v; want %v", got, want)
	}
}

// Classification: io. Fails when a closed issue keeps its status label as status.
func TestGitLabLabelBoardItemsClosedIsDone(t *testing.T) {
	srv, f := gitlabLabelsOn(t)
	labelIssueOn(srv, 1, "closed", lblController)
	items, err := f.BoardItems(t.Context())
	if err != nil || len(items) != 1 {
		t.Fatalf("BoardItems = %v, %v; want one item", items, err)
	}
	if it := items[0]; it.Status != stDone || it.IssueState != "CLOSED" || it.ItemID != "1" {
		t.Errorf("item = %+v; want Done, CLOSED, ItemID 1", it)
	}
}

// Classification: io. Fails when two status labels read as one status.
func TestGitLabLabelBoardItemsTwoLabelsIsUnknown(t *testing.T) {
	srv, f := gitlabLabelsOn(t)
	labelIssueOn(srv, 1, glOpened, lblToDo, lblController)
	items, err := f.BoardItems(t.Context())
	if err != nil || len(items) != 1 {
		t.Fatalf("BoardItems = %v, %v; want one item", items, err)
	}
	if it := items[0]; it.Status != forge.UnknownStatusPrefix+"3-to-do, 3-controller" || it.StatusName != "3-to-do, 3-controller" {
		t.Errorf("Status, StatusName = %q, %q; want unknown with both names", it.Status, it.StatusName)
	}
}

// Classification: io. Fails when SetStatus is more than one update, or sends a combined label set.
func TestGitLabLabelSetStatusSingleUpdate(t *testing.T) {
	srv, f := gitlabLabelsOn(t)
	labelIssueOn(srv, 7, glOpened, lblToDo, lblBug)
	item := forge.BoardItem{ItemID: "7", Repo: glProject, Issue: 7, Labels: []string{lblToDo}}
	if err := f.SetStatus(t.Context(), item, stController); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	w := srv.Writes()
	if len(w) != 1 || w[0].Method != http.MethodPut || !strings.HasSuffix(w[0].Path, "/issues/7") {
		t.Fatalf("writes = %+v; want one PUT on issue 7", w)
	}
	if w[0].Body["add_labels"] != lblController || w[0].Body[keyRemove] != lblToDo {
		t.Errorf("body = %v; want add_labels=3-controller and remove_labels=3-to-do", w[0].Body)
	}
}

// Classification: io. Fails when Done closes the issue or leaves a status label.
func TestGitLabLabelSetStatusDone(t *testing.T) {
	srv, f := gitlabLabelsOn(t)
	labelIssueOn(srv, 7, glOpened, lblController, lblBug)
	if err := f.SetStatus(t.Context(), forge.BoardItem{ItemID: "7", Repo: glProject, Issue: 7}, stDone); err != nil {
		t.Fatalf("SetStatus(Done): %v", err)
	}
	w := srv.Writes()
	if len(w) != 1 || w[0].Body[keyRemove] != lblController || w[0].Body["add_labels"] != nil || w[0].Body["state_event"] != nil {
		t.Errorf("writes = %+v; want one PUT that only removes 3-controller", w)
	}
}

// Classification: io. Fails when SetStatus trusts the Labels of the item: callers pass a bare one.
func TestGitLabLabelSetStatusBareItemReadsLabels(t *testing.T) {
	srv, f := gitlabLabelsOn(t)
	labelIssueOn(srv, 7, glOpened, lblToDo, lblInProgress)
	if err := f.SetStatus(t.Context(), forge.BoardItem{Issue: 7}, stController); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	w := srv.Writes()
	if len(w) != 1 {
		t.Fatalf("writes = %+v; want one", w)
	}
	got := strings.Split(w[0].Body[keyRemove].(string), ",")
	slices.Sort(got)
	if !slices.Equal(got, []string{lblInProgress, lblToDo}) {
		t.Errorf("remove_labels = %v; want both old status labels", got)
	}
}

// Classification: io. Fails when a status that is already set writes, or a name without label
// reaches the forge.
func TestGitLabLabelSetStatusNoopAndUnknownName(t *testing.T) {
	srv, f := gitlabLabelsOn(t)
	labelIssueOn(srv, 7, glOpened, lblController)
	if err := f.SetStatus(t.Context(), forge.BoardItem{Issue: 7}, stController); err != nil {
		t.Fatalf("SetStatus(Controller): %v", err)
	}
	if w := srv.Writes(); len(w) != 0 {
		t.Errorf("writes = %+v; want none for an unchanged status", w)
	}
	before := len(srv.Requests())
	for _, name := range []string{"On hold", "P1", ""} {
		if err := f.SetStatus(t.Context(), forge.BoardItem{Issue: 7}, name); err == nil {
			t.Errorf("SetStatus(%q) = nil; want an error", name)
		}
	}
	if len(srv.Requests()) != before {
		t.Errorf("requests = %q; want none for a status without label", srv.Requests()[before:])
	}
}

// Classification: io. Fails when an issue without status label is not on the board.
func TestGitLabLabelIssueItemOk(t *testing.T) {
	srv, f := gitlabLabelsOn(t)
	labelIssueOn(srv, 7, glOpened, lblBug)
	it, ok, err := f.IssueItem(t.Context(), 7)
	if err != nil || !ok || it.Status != "" || it.Issue != 7 {
		t.Errorf("IssueItem(7) = %+v, %v, %v; want ok, empty Status", it, ok, err)
	}
	if _, _, err := f.IssueItem(t.Context(), 8); err == nil {
		t.Error("IssueItem(8) = nil error; want ErrIssueNotFound")
	}
}
