package forge

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// applyWidgetOn decodes one widget from its GraphQL JSON and applies it to a fresh item.
func applyWidgetOn(t *testing.T, widget string) (BoardItem, error) {
	t.Helper()
	var wd gqlWidget
	if err := json.Unmarshal([]byte(widget), &wd); err != nil {
		t.Fatalf("widget %s: %v", widget, err)
	}
	b := &repoconfig.Board{
		StatusOptions:   map[string]string{"Controller": "To do"},
		PriorityOptions: map[string]string{"P1": "priority::P1"},
	}
	var it BoardItem
	err := (&GitLab{}).applyWidget(&it, wd, b)
	return it, err
}

func TestGitLabApplyWidgetFields(t *testing.T) {
	tests := []struct {
		name   string
		widget string
		want   BoardItem
	}{
		{"status", `{"type":"STATUS","status":{"name":"to do"}}`, BoardItem{Status: "Controller", StatusName: "to do"}},
		{"status without a name", `{"type":"STATUS","status":{"name":""}}`, BoardItem{}},
		{"status missing", `{"type":"STATUS"}`, BoardItem{}},
		{"labels", `{"type":"LABELS","labels":{"nodes":[{"title":"bug"},{"title":"priority::P1"}]}}`,
			BoardItem{Labels: []string{"bug", "priority::P1"}, Priority: "P1"}},
		{"labels missing", `{"type":"LABELS"}`, BoardItem{}},
		{"linked items skip a node without a work item", `{"type":"LINKED_ITEMS","linkedItems":{"nodes":[{"workItem":null},
			{"workItem":{"iid":"5","state":"closed","namespace":{"fullPath":"o/other"},"widgets":[{"type":"DEVELOPMENT",
			"closingMergeRequests":{"nodes":[{"mergeRequest":{"state":"merged"}}]}}]}}]}}`,
			BoardItem{BlockedBy: []Blocker{{Repo: "o/other", Issue: 5, State: "closed", MergedPR: true}}}},
		{"linked items missing", `{"type":"LINKED_ITEMS"}`, BoardItem{}},
		{"closing merge requests skip a node without a merge request", `{"type":"DEVELOPMENT","closingMergeRequests":{"nodes":[
			{"mergeRequest":null},{"mergeRequest":{"iid":"12","state":"opened","detailedMergeStatus":"MERGEABLE"}}]}}`,
			BoardItem{ClosingPRs: []PR{{Number: 12, State: "OPEN", Mergeable: "MERGEABLE", Closes: true}}}},
		{"development missing", `{"type":"DEVELOPMENT"}`, BoardItem{}},
		{"unknown type", `{"type":"ASSIGNEES"}`, BoardItem{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := applyWidgetOn(t, tc.widget)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("item = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestGitLabApplyWidgetErrors(t *testing.T) {
	tests := []struct {
		name, widget, want string
	}{
		{"labels cut off", `{"type":"LABELS","labels":{"pageInfo":{"hasNextPage":true},"nodes":[{"title":"a"}]}}`, "labels truncated at 1"},
		{"linked items cut off", `{"type":"LINKED_ITEMS","linkedItems":{"pageInfo":{"hasNextPage":true},"nodes":[]}}`, "linkedItems truncated at 0"},
		{"blocker iid", `{"type":"LINKED_ITEMS","linkedItems":{"nodes":[{"workItem":{"iid":"x"}}]}}`, `blocker iid "x"`},
		{"closing merge requests cut off", `{"type":"DEVELOPMENT","closingMergeRequests":{"pageInfo":{"hasNextPage":true},"nodes":[{}, {}]}}`, "closingMergeRequests truncated at 2"},
		{"merge request iid", `{"type":"DEVELOPMENT","closingMergeRequests":{"nodes":[{"mergeRequest":{"iid":"y"}}]}}`, `merge request iid "y"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := applyWidgetOn(t, tc.widget)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want one containing %q", err, tc.want)
			}
		})
	}
}
