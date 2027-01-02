package forge

import (
	"context"
	"reflect"
	"testing"
	"time"
)

// openNode is an open, mergeable PR node of OpenPullNodes on ref at head sha-<ref>, by author;
// extra overrides fields.
func openNode(n int, ref, author string, extra map[string]any) map[string]any {
	node := map[string]any{"number": n, "state": "OPEN", "mergeable": "MERGEABLE", "headRefOid": "sha-" + ref,
		"headRefName": ref, "author": author}
	for k, v := range extra {
		node[k] = v
	}
	return node
}

// Classification: io (fake forge). Fails when ListOpenPRs drops the author, or reads mergeable
// and checks of a draft or a fork PR (no route merges those, so the reads are only cost).
func TestListOpenPRs(t *testing.T) {
	srv, c := boardClient(t)
	const dep = "dependabot[bot]"
	srv.OpenPullNodes = []map[string]any{
		openNode(21, "dep", dep, map[string]any{"statusCheckRollup": map[string]any{"state": "SUCCESS"},
			"updatedAt": "2026-11-01T12:00:00Z"}),
		openNode(22, "wip", "alice", map[string]any{"isDraft": true}),
		openNode(23, "fork", dep, map[string]any{"isCrossRepository": true}),
	}
	got, err := c.ListOpenPRs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []PR{
		{Number: 21, State: "OPEN", Mergeable: "MERGEABLE", HeadSHA: "sha-dep", HeadRef: "dep", Checks: "SUCCESS", Author: dep,
			UpdatedAt: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)},
		{Number: 22, State: "OPEN", Draft: true, HeadSHA: "sha-wip", HeadRef: "wip", Author: "alice"},
		{Number: 23, State: "OPEN", HeadSHA: "sha-fork", HeadRef: "fork", CrossRepo: true, Author: dep},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListOpenPRs =\n%+v\nwant\n%+v", got, want)
	}
	for _, path := range []string{"/repos/o/r/pulls/22", "/repos/o/r/pulls/23", "/repos/o/r/commits/sha-wip/check-runs",
		"/repos/o/r/commits/sha-fork/check-runs"} {
		if n := srv.Count(path); n != 0 {
			t.Errorf("Count(%s) = %d, want 0 for a draft or fork PR", path, n)
		}
	}
}
