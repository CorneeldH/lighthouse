package forgetest_test

import (
	"slices"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// Classification: io (fake against the real client). Fails when the labels PUT adds to the set
// instead of replacing it, or the LabelIssues list leaves out an open issue or lists a closed
// issue outside the window.
func TestLabelModeFake(t *testing.T) {
	srv := forgetest.New(t)
	now := time.Now().UTC().Format(time.RFC3339)
	old := time.Now().Add(-30 * 24 * time.Hour).UTC().Format(time.RFC3339)
	srv.Issues = map[int]map[string]any{
		1: labelIssue(1, "open", old, "to-do", "bug"),
		2: labelIssue(2, "closed", now),
		3: labelIssue(3, "closed", old),
	}
	c := forge.New("o/r", "secret-token")
	c.BaseURL = srv.URL()
	c.LabelStatus = &repoconfig.Labels{StatusToDo: "to-do", StatusInProgress: "in-progress", StatusController: "controller"}
	if err := c.SetStatus(t.Context(), forge.BoardItem{Issue: 1}, "Controller"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	items, err := c.BoardItems(t.Context())
	if err != nil {
		t.Fatalf("BoardItems: %v", err)
	}
	var got []int
	for _, it := range items {
		got = append(got, it.Issue)
		if it.Issue == 1 && (it.Status != "Controller" || !slices.Equal(it.Labels, []string{"bug", "controller"})) {
			t.Errorf("issue 1 = %+v; want Controller with labels bug, controller", it)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, []int{1, 2}) {
		t.Errorf("BoardItems issues = %v; want [1 2]", got)
	}
}

// labelIssue is the REST issue number n in state, updated at updated, with the labels names.
func labelIssue(n int, state, updated string, names ...string) map[string]any {
	labels := []any{}
	for _, name := range names {
		labels = append(labels, map[string]any{"name": name})
	}
	return map[string]any{"number": n, "title": "issue", "state": state, "updated_at": updated, "labels": labels}
}
