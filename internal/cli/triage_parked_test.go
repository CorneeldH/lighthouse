package cli

import (
	"maps"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// Classification: logic. Fails when parkedIssues returns an empty map: it must hold exactly the
// Controller items that carry the blocked_issue label, not those at another status or without it.
func TestParkedIssuesHoldsOnlyParkedControllerItems(t *testing.T) {
	const blocked = "blocked_issue"
	g := &repoGather{board: map[int]forge.BoardItem{
		1: {Issue: 1, Status: "Controller", Labels: []string{blocked}},
		2: {Issue: 2, Status: "To do", Labels: []string{blocked}},
		3: {Issue: 3, Status: "Controller", Labels: []string{"bug"}},
	}}
	got := parkedIssues(g, repoconfig.Labels{BlockedIssue: blocked})
	if want := map[int]bool{1: true}; !maps.Equal(got, want) {
		t.Errorf("parkedIssues = %v, want %v", got, want)
	}
}
