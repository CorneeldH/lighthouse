package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

const (
	stateOpen   = "OPEN"
	stateClosed = "CLOSED"
)

// labelFake is a GitHub that serves the label-mode GraphQL query, one issue read and the labels
// PUT, and records every request.
type labelFake struct {
	mu       sync.Mutex
	requests []string                  // "METHOD path"
	gqlVars  []map[string]any          // variables of each GraphQL request
	pages    map[string][][]labelIssue // "OPEN" / "CLOSED": issue nodes per GraphQL page
	issues   map[int]issueItem         // REST issue by number
	puts     []struct {
		Labels []string `json:"labels"`
	} // decoded PUT bodies
	putCode int // 0: 200
}

func newLabelFake(t *testing.T) (*labelFake, *GitHub) {
	t.Helper()
	f := &labelFake{pages: map[string][][]labelIssue{}, issues: map[int]issueItem{}}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	c := New("o/r", "secret-token")
	c.BaseURL = srv.URL
	c.LabelStatus = labelNames()
	return f, c
}

func labelNames() *repoconfig.Labels {
	return &repoconfig.Labels{StatusToDo: "1-to-do", StatusInProgress: "2-in-progress", StatusController: "3-controller"}
}

func (f *labelFake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/graphql":
		f.graphql(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/repos/o/r/issues/"):
		var n int
		_, _ = fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/repos/o/r/issues/"), "%d", &n)
		it, ok := f.issues[n]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"message":"Not Found"}`)
			return
		}
		_ = json.NewEncoder(w).Encode(it)
	case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/labels"):
		var body struct {
			Labels []string `json:"labels"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.puts = append(f.puts, body)
		if f.putCode != 0 {
			w.WriteHeader(f.putCode)
			_, _ = io.WriteString(w, `{"message":"boom"}`)
			return
		}
		_, _ = io.WriteString(w, `[]`)
	default:
		w.WriteHeader(http.StatusTeapot)
	}
}

// graphql answers page "cursor-N" of the state in the variables: the nodes of f.pages[state][N].
func (f *labelFake) graphql(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Variables map[string]any `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	f.gqlVars = append(f.gqlVars, req.Variables)
	state := strings.Trim(fmt.Sprint(req.Variables["states"]), "[]")
	idx := 0
	if after, ok := req.Variables["after"].(string); ok {
		_, _ = fmt.Sscanf(after, "cursor-%d", &idx)
	}
	pages := f.pages[state]
	var nodes []labelIssue
	if idx < len(pages) {
		nodes = pages[idx]
	}
	var out struct {
		Data struct {
			Repository struct {
				Issues struct {
					PageInfo pageInfo     `json:"pageInfo"`
					Nodes    []labelIssue `json:"nodes"`
				} `json:"issues"`
			} `json:"repository"`
		} `json:"data"`
	}
	out.Data.Repository.Issues.PageInfo = pageInfo{HasNextPage: idx+1 < len(pages), EndCursor: fmt.Sprintf("cursor-%d", idx+1)}
	out.Data.Repository.Issues.Nodes = nodes
	_ = json.NewEncoder(w).Encode(out)
}

func (f *labelFake) writes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, r := range f.requests {
		if !strings.HasPrefix(r, "GET ") && r != "POST /graphql" {
			out = append(out, r)
		}
	}
	return out
}

// gqlIssue is an issue node of the label query.
func gqlIssue(number int, state string, updated time.Time, labels ...string) labelIssue {
	is := labelIssue{Number: number, Title: fmt.Sprintf("Issue %d", number), State: state, UpdatedAt: updated}
	for _, l := range labels {
		is.Labels.Nodes = append(is.Labels.Nodes, struct {
			Name string `json:"name"`
		}{l})
	}
	return is
}

// restLabelIssue is the REST shape of an issue with labels.
func restLabelIssue(number int, state string, labels ...string) issueItem {
	it := issueItem{Number: number, Title: "t", State: state, UpdatedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	for _, l := range labels {
		it.Labels = append(it.Labels, struct {
			Name string `json:"name"`
		}{l})
	}
	return it
}

// Classification: io (REST/GraphQL client against a fake). Fails when the open query stops
// paging, a closed issue outside the window stays, or the status of an item is not derived from
// its labels (closed is Done, no label is "", ItemID is the number, Priority stays empty).
func TestLabelBoardItemsListsOpenAndRecentClosed(t *testing.T) {
	f, c := newLabelFake(t)
	now := time.Now()
	f.pages[stateOpen] = [][]labelIssue{
		{gqlIssue(1, "OPEN", now, "3-controller", "bug")},
		{gqlIssue(2, "OPEN", now, "1-to-do"), gqlIssue(3, "OPEN", now)},
	}
	f.pages[stateClosed] = [][]labelIssue{{
		gqlIssue(4, "CLOSED", now.Add(-time.Hour), "3-controller"),
		gqlIssue(5, "CLOSED", now.Add(-30*24*time.Hour)),
	}}
	got, err := c.BoardItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byIssue := map[int]BoardItem{}
	for _, it := range got {
		byIssue[it.Issue] = it
	}
	if _, ok := byIssue[5]; ok || len(got) != 4 {
		t.Fatalf("got %d items %v, want issues 1-4 without 5", len(got), byIssue)
	}
	for n, want := range map[int]string{1: "Controller", 2: "To do", 3: "", 4: "Done"} {
		checkLabelItem(t, byIssue[n], n, want)
	}
	if it := byIssue[4]; it.IssueState != "CLOSED" || it.StatusName != "Done" {
		t.Errorf("closed issue = %+v", it)
	}
	if !slices.Equal(byIssue[1].Labels, []string{"3-controller", "bug"}) {
		t.Errorf("labels = %v", byIssue[1].Labels)
	}
}

func checkLabelItem(t *testing.T, it BoardItem, n int, status string) {
	t.Helper()
	if it.Status != status || it.ItemID != fmt.Sprint(n) || it.Priority != "" || it.Repo != "o/r" {
		t.Errorf("issue %d: %+v, want status %q, ItemID %d, no priority", n, it, status, n)
	}
}

// Classification: io. Fails when the OPEN request carries a since filter (it would hide an old
// open issue with a status label) or the CLOSED request lacks one.
func TestLabelBoardItemsQueryVariables(t *testing.T) {
	f, c := newLabelFake(t)
	before := time.Now()
	if _, err := c.BoardItems(context.Background()); err != nil {
		t.Fatal(err)
	}
	var open, closed map[string]any
	for _, v := range f.gqlVars {
		if fmt.Sprint(v["states"]) == "[OPEN]" {
			open = v
		} else {
			closed = v
		}
	}
	if _, ok := open["since"]; ok || open == nil {
		t.Errorf("open variables = %v, want no since", open)
	}
	raw := closed["since"]
	since, err := time.Parse(time.RFC3339, fmt.Sprint(raw))
	if err != nil {
		t.Fatalf("closed since = %v: %v", raw, err)
	}
	if d := since.Sub(before.Add(-closedWindow)); d < -time.Minute || d > time.Minute {
		t.Errorf("since = %v, want about now-closedWindow", since)
	}
}

// Classification: io. Fails when two status labels are read as one status.
func TestLabelBoardItemsTwoStatusLabelsIsUnknown(t *testing.T) {
	f, c := newLabelFake(t)
	f.pages[stateOpen] = [][]labelIssue{{gqlIssue(1, "OPEN", time.Now(), "1-to-do", "3-controller")}}
	got, err := c.BoardItems(context.Background())
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	it := got[0]
	if !strings.HasPrefix(it.Status, UnknownStatusPrefix) {
		t.Errorf("Status = %q, want the unknown prefix", it.Status)
	}
	if it.EffectiveStatus() != "1-to-do, 3-controller" {
		t.Errorf("EffectiveStatus = %q", it.EffectiveStatus())
	}
}

// Classification: io. Fails when a nested list that does not fit in its page gives items: a
// missing closing PR or label would change what the dispatcher decides.
func TestLabelBoardItemsTruncatedNestedListIsError(t *testing.T) {
	cuts := map[string]func(*labelIssue){
		"closedBy": func(is *labelIssue) { is.ClosedBy.PageInfo.HasNextPage = true },
		"labels":   func(is *labelIssue) { is.Labels.PageInfo.HasNextPage = true },
	}
	for name, cut := range cuts {
		t.Run(name, func(t *testing.T) {
			f, c := newLabelFake(t)
			n := gqlIssue(1, "OPEN", time.Now(), "3-controller")
			cut(&n)
			f.pages[stateOpen] = [][]labelIssue{{n}}
			got, err := c.BoardItems(context.Background())
			if err == nil || !strings.Contains(err.Error(), "truncated") || len(got) != 0 {
				t.Errorf("got %v, %v, want a truncated error and no items", got, err)
			}
		})
	}
}

// Classification: io. Fails when the closing PR nodes of GraphQL are not read into ClosingPRs
// (state, merge time, head).
func TestLabelBoardItemsClosingPRs(t *testing.T) {
	f, c := newLabelFake(t)
	n := gqlIssue(1, "OPEN", time.Now(), "3-controller")
	merged := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	n.ClosedBy.Nodes = []labelPullQL{{Number: 9, State: "MERGED", MergedAt: merged, ClosedAt: merged, URL: "https://x/pull/9",
		HeadRefName: "issue-1-x", HeadRefOid: "abc", BaseRefName: "main", BaseRepository: &struct {
			NameWithOwner string `json:"nameWithOwner"`
		}{"o/r"}}}
	f.pages[stateOpen] = [][]labelIssue{{n}}
	got, err := c.BoardItems(context.Background())
	if err != nil || len(got) != 1 || len(got[0].ClosingPRs) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
	pr := got[0].ClosingPRs[0]
	want := PR{Number: 9, State: "MERGED", Mergeable: "MERGEABLE", Closes: true, HeadRef: "issue-1-x", HeadSHA: "abc",
		BaseRef: "main", URL: "https://x/pull/9", MergedAt: merged, ClosedAt: merged}
	if !reflect.DeepEqual(pr, want) {
		t.Errorf("pr = %+v, want %+v", pr, want)
	}
}

// Classification: io. Fails when an issue without any status label is "not on the board".
func TestLabelIssueItemOkForAnyExistingIssue(t *testing.T) {
	f, c := newLabelFake(t)
	f.issues[7] = restLabelIssue(7, "open", "bug")
	f.issues[8] = restLabelIssue(8, "closed", "3-controller")
	it, ok, err := c.IssueItem(context.Background(), 7)
	if err != nil || !ok || it.Status != "" || it.ItemID != "7" || it.Issue != 7 || it.Repo != "o/r" {
		t.Errorf("IssueItem(7) = %+v, %v, %v", it, ok, err)
	}
	it, ok, err = c.IssueItem(context.Background(), 8)
	if err != nil || !ok || it.Status != "Done" {
		t.Errorf("IssueItem(8) = %+v, %v, %v, want Done", it, ok, err)
	}
}

// Classification: io. Fails when a deleted issue is "ok false" instead of ErrIssueNotFound.
func TestLabelIssueItemMissingIssueIsErrIssueNotFound(t *testing.T) {
	_, c := newLabelFake(t)
	_, ok, err := c.IssueItem(context.Background(), 99)
	if ok || !errors.Is(err, ErrIssueNotFound) {
		t.Errorf("ok = %v, err = %v, want ErrIssueNotFound", ok, err)
	}
}

// Classification: io. Fails when AddToBoard writes anything in label mode.
func TestLabelAddToBoardWritesNothing(t *testing.T) {
	f, c := newLabelFake(t)
	f.issues[7] = restLabelIssue(7, "open", "1-to-do")
	it, err := c.AddToBoard(context.Background(), 7)
	if err != nil || it.ItemID != "7" || it.Issue != 7 || it.Status != "To do" {
		t.Errorf("AddToBoard = %+v, %v", it, err)
	}
	if w := f.writes(); len(w) != 0 {
		t.Errorf("writes = %v, want none", w)
	}
}

func labelItem(n int) BoardItem { return BoardItem{ItemID: fmt.Sprint(n), Repo: "o/r", Issue: n} }

// Classification: io. Fails when the status change is more than one PUT with the whole set, or
// drops an unrelated label.
func TestLabelSetStatusSinglePut(t *testing.T) {
	f, c := newLabelFake(t)
	f.issues[7] = restLabelIssue(7, "open", "3-to-do-other", "1-to-do", "bug")
	if err := c.SetStatus(context.Background(), labelItem(7), "Controller"); err != nil {
		t.Fatal(err)
	}
	if w := f.writes(); !slices.Equal(w, []string{"PUT /repos/o/r/issues/7/labels"}) {
		t.Fatalf("writes = %v, want one PUT", w)
	}
	got := slices.Clone(f.puts[0].Labels)
	slices.Sort(got)
	if want := []string{"3-controller", "3-to-do-other", "bug"}; !slices.Equal(got, want) {
		t.Errorf("labels = %v, want %v", got, want)
	}
}

// Classification: io. Fails when Done closes the issue or leaves a status label.
func TestLabelSetStatusDoneRemovesAllAndDoesNotClose(t *testing.T) {
	f, c := newLabelFake(t)
	f.issues[7] = restLabelIssue(7, "open", "3-controller", "bug")
	if err := c.SetStatus(context.Background(), labelItem(7), "Done"); err != nil {
		t.Fatal(err)
	}
	if w := f.writes(); !slices.Equal(w, []string{"PUT /repos/o/r/issues/7/labels"}) {
		t.Fatalf("writes = %v, want one PUT and no PATCH", w)
	}
	if got := f.puts[0].Labels; !slices.Equal(got, []string{"bug"}) {
		t.Errorf("labels = %v, want [bug]", got)
	}
}

// Classification: io. Fails when a name with no label is sent to the forge.
func TestLabelSetStatusUnknownNameFailsBeforeAnyRequest(t *testing.T) {
	f, c := newLabelFake(t)
	f.issues[7] = restLabelIssue(7, "open")
	for _, name := range []string{"On hold", "P1", ""} {
		if err := c.SetStatus(context.Background(), labelItem(7), name); err == nil {
			t.Errorf("SetStatus(%q) = nil, want an error", name)
		}
	}
	if len(f.requests) != 0 {
		t.Errorf("requests = %v, want none", f.requests)
	}
}

// Classification: io. Fails when a failing PUT (a label that does not exist) is swallowed.
func TestLabelSetStatusPutFailureIsError(t *testing.T) {
	f, c := newLabelFake(t)
	f.issues[7] = restLabelIssue(7, "open")
	f.putCode = http.StatusUnprocessableEntity
	if err := c.SetStatus(context.Background(), labelItem(7), "To do"); err == nil {
		t.Error("SetStatus = nil, want the PUT error")
	}
}

// Classification: io. Fails when a status that is already set still writes the label set.
func TestLabelSetStatusNothingToChangeWritesNothing(t *testing.T) {
	f, c := newLabelFake(t)
	f.issues[7] = restLabelIssue(7, "open", labelNames().StatusController)
	if err := c.SetStatus(context.Background(), labelItem(7), "Controller"); err != nil {
		t.Fatal(err)
	}
	if w := f.writes(); len(w) != 0 {
		t.Errorf("writes = %v, want none", w)
	}
}

// Classification: io. Fails when a label that differs only in case is not the status label, or is
// added again.
func TestLabelStatusMatchesCaseInsensitively(t *testing.T) {
	f, c := newLabelFake(t)
	c.LabelStatus = &repoconfig.Labels{StatusToDo: "to-do", StatusInProgress: "in-progress", StatusController: "controller"}
	if s, n := c.labelStatus("open", []string{"Controller"}); s != "Controller" || n != "Controller" {
		t.Errorf("labelStatus = %q, %q, want Controller", s, n)
	}
	f.issues[7] = restLabelIssue(7, "open", "Controller", "To-Do")
	if err := c.SetStatus(context.Background(), labelItem(7), "Controller"); err != nil {
		t.Fatal(err)
	}
	if len(f.puts) != 1 || !slices.Equal(f.puts[0].Labels, []string{"Controller"}) {
		t.Errorf("puts = %v, want one PUT with Controller only", f.puts)
	}
	f.issues[8] = restLabelIssue(8, "open", "Controller")
	before := len(f.writes())
	if err := c.SetStatus(context.Background(), labelItem(8), "Controller"); err != nil {
		t.Fatal(err)
	}
	if len(f.writes()) != before {
		t.Errorf("SetStatus to the present status wrote %v", f.writes())
	}
}

// Classification: io. Fails when BoardStatuses makes a request beyond the two GraphQL lists (a
// call per item for blockers or the open closing PR), or lists other issues or statuses than
// BoardItems. The fake serves no REST route for them, so a call per item would also be an error.
func TestLabelBoardStatusesMakesNoPerItemCalls(t *testing.T) {
	f, c := newLabelFake(t)
	n := gqlIssue(1, "OPEN", time.Now(), "3-controller")
	n.BlockedBy.TotalCount = 2
	n.ClosedBy.Nodes = []labelPullQL{{Number: 9, State: "OPEN", HeadRefName: "issue-1-x", HeadRefOid: "abc", BaseRefName: "main"}}
	f.pages[stateOpen] = [][]labelIssue{{n, gqlIssue(2, "OPEN", time.Now(), "1-to-do")}}
	f.pages[stateClosed] = [][]labelIssue{{gqlIssue(3, "CLOSED", time.Now())}}
	got, err := c.BoardStatuses(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range f.requests {
		if r != "POST /graphql" {
			t.Errorf("request %q, want only GraphQL", r)
		}
	}
	want := map[int]string{1: "Controller", 2: "To do", 3: "Done"}
	if len(got) != len(want) {
		t.Fatalf("got %d items, want %d", len(got), len(want))
	}
	for _, it := range got {
		if it.Repo != "o/r" || it.Status != want[it.Issue] {
			t.Errorf("item %+v, want status %q", it, want[it.Issue])
		}
	}
}
