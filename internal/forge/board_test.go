package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

func TestEffectiveStatus(t *testing.T) {
	tests := []struct {
		name string
		item BoardItem
		want string
	}{
		{"listed status", BoardItem{Status: "Controller", StatusName: "Controller"}, "Controller"},
		{"unlisted status uses the board name", BoardItem{Status: UnknownStatusPrefix + "abc", StatusName: "On hold"}, "On hold"},
		{"no status", BoardItem{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.item.EffectiveStatus(); got != tt.want {
				t.Errorf("EffectiveStatus = %q, want %q", got, tt.want)
			}
		})
	}
}

// boardClient returns a forgetest server and a client pointed at it.
func boardClient(t *testing.T) (*forgetest.Server, *GitHub) {
	t.Helper()
	srv := forgetest.New(t)
	c := New("o/r", "secret-token")
	c.BaseURL = srv.URL()
	return srv, c
}

// restBoard is projectBoard with the Status and Priority options the REST board tests use.
func restBoard() *repoconfig.Board {
	b := projectBoard()
	b.StatusOptions = map[string]string{"Controller": "opt-ctrl"}
	b.PriorityOptions = map[string]string{"P1": "opt-p1"}
	return b
}

// restIssue is a board node of issue number of repo in GraphQL shape, as forgetest serves it
// translated to REST, with the closing PR nodes prs and the blocker nodes blockers.
func restIssue(id string, number int, repo string, prs, blockers []any) map[string]any {
	return map[string]any{
		"id": id, "updatedAt": "2026-10-30T09:00:00Z",
		"fieldValues": map[string]any{"nodes": []any{}},
		"content": map[string]any{
			"number": number, "title": fmt.Sprintf("Issue %d", number), "state": "OPEN", "updatedAt": "2026-10-30T10:00:00Z",
			"repository":                     map[string]any{"nameWithOwner": repo},
			"blockedBy":                      map[string]any{"nodes": blockers},
			"closedByPullRequestsReferences": map[string]any{"nodes": prs},
		},
	}
}

// Classification: io (REST client against the fake). Fails when an item field, a closing PR
// field, the upper-casing of the issue state or the enrichment of the open PR goes missing.
func TestBoardItemsREST(t *testing.T) {
	srv, c := projectServer(t)
	srv.BoardNodes = []map[string]any{{
		"id":        "PVTI_1",
		"updatedAt": "2026-10-30T09:00:00Z",
		"fieldValues": map[string]any{"nodes": []any{
			map[string]any{"optionId": "opt-ctrl", "name": "Controller", "field": map[string]any{"id": "SF"}},
			map[string]any{"optionId": "opt-p1", "name": "P1", "field": map[string]any{"id": "PF"}},
			map[string]any{}, // a text field: no single-select value
		}},
		"content": map[string]any{
			"number": 7, "title": "Iets doen", "state": "OPEN", "updatedAt": "2026-10-30T10:00:00Z",
			"repository": map[string]any{"nameWithOwner": "o/r"},
			"labels":     map[string]any{"nodes": []any{map[string]any{"name": "1-loc:mac"}, map[string]any{"name": "bug"}}},
			"closedByPullRequestsReferences": map[string]any{"nodes": []any{
				map[string]any{"number": 12, "state": "OPEN", "isDraft": true, "mergeable": "MERGEABLE",
					"headRefOid": "abc", "headRefName": "issue-7-x", "baseRefName": "main",
					"url": "https://github.com/o/r/pull/12", "statusCheckRollup": map[string]any{"state": "SUCCESS"}},
				map[string]any{"number": 13, "state": "MERGED", "headRefOid": "def", "headRefName": "issue-7-y", "baseRefName": "main",
					"url": "https://github.com/o/r/pull/13", "mergedAt": "2026-10-30T12:00:00Z", "closedAt": "2026-10-30T12:00:05Z"},
			}},
		},
	}}
	c.Board = restBoard()
	got, err := c.BoardItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []BoardItem{{
		ItemID:         "PVTI_1",
		ItemUpdatedAt:  time.Date(2026, 10, 30, 9, 0, 0, 0, time.UTC),
		Status:         "Controller",
		StatusName:     "Controller",
		Priority:       "P1",
		Repo:           "o/r",
		Issue:          7,
		Title:          "Iets doen",
		IssueState:     "OPEN",
		IssueUpdatedAt: time.Date(2026, 10, 30, 10, 0, 0, 0, time.UTC),
		Labels:         []string{"1-loc:mac", "bug"},
		ClosingPRs: []PR{
			{Number: 12, State: "OPEN", Draft: true, Mergeable: "MERGEABLE", HeadSHA: "abc", HeadRef: "issue-7-x", BaseRef: "main",
				Checks: "SUCCESS", Closes: true, URL: "https://github.com/o/r/pull/12"},
			{Number: 13, State: "MERGED", Mergeable: "MERGEABLE", HeadSHA: "def", HeadRef: "issue-7-y", BaseRef: "main",
				Closes: true, URL: "https://github.com/o/r/pull/13",
				MergedAt: time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC), ClosedAt: time.Date(2026, 10, 30, 12, 0, 5, 0, time.UTC)},
		},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	if n := srv.Count("/repos/o/r/pulls/13"); n != 0 {
		t.Errorf("Count(pulls/13) = %d, want 0: a merged PR needs no enrichment", n)
	}
}

// Classification: pure mapping through the fake. Fails when an option status_options does not
// list loses its ID or its name, or an unknown priority is not "".
func TestBoardItemsUnknownOption(t *testing.T) {
	srv, c := projectServer(t)
	node := func(id string, values ...map[string]any) map[string]any {
		nodes := []any{}
		for _, v := range values {
			nodes = append(nodes, v)
		}
		return map[string]any{"id": id, "fieldValues": map[string]any{"nodes": nodes}, "content": map[string]any{}}
	}
	value := func(field, opt, name string) map[string]any {
		return map[string]any{"optionId": opt, "name": name, "field": map[string]any{"id": field}}
	}
	srv.BoardNodes = []map[string]any{
		node("A", value("SF", "zz", "In progress"), value("PF", "qq", "P9")),
		node("B"),
	}
	c.Board = restBoard()
	got, err := c.BoardItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	type sp struct{ status, name, priority string }
	var gotSP []sp
	for _, it := range got {
		gotSP = append(gotSP, sp{it.Status, it.StatusName, it.Priority})
	}
	want := []sp{{"unknown:zz", "In progress", ""}, {"", "", ""}}
	if !reflect.DeepEqual(gotSP, want) {
		t.Errorf("status, name, priority = %v, want %v", gotSP, want)
	}
}

// Classification: io. Fails when an item without issue content gets a Repo or Issue, or loses
// its ItemID, time or Status.
func TestBoardItemsNonIssueContent(t *testing.T) {
	srv, c := projectServer(t)
	status := map[string]any{"nodes": []any{map[string]any{"optionId": "opt-ctrl", "name": "Controller", "field": map[string]any{"id": "SF"}}}}
	srv.BoardNodes = []map[string]any{
		{"id": "draft", "updatedAt": "2026-10-30T09:00:00Z", "fieldValues": status, "content": map[string]any{"title": "a draft"}},
		{"id": "hidden", "updatedAt": "2026-10-30T09:00:00Z", "content": nil},
	}
	c.Board = restBoard()
	got, err := c.BoardItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 30, 9, 0, 0, 0, time.UTC)
	want := []BoardItem{
		{ItemID: "draft", ItemUpdatedAt: at, Status: "Controller", StatusName: "Controller"},
		{ItemID: "hidden", ItemUpdatedAt: at},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

// Classification: pure-logic. Fails when content of a project item whose content_type is not
// "Issue" is read as an issue, with or without a pull_request key on the content.
func TestRestItemNonIssueContent(t *testing.T) {
	const content = `"content": {"number": 12, "title": "a PR", "state": "open", "repository_url": "https://api.github.com/repos/o/r"`
	for name, raw := range map[string]string{
		"pull request with pull_request key": `{"id": 1, "node_id": "PVTI_pr", "updated_at": "2026-10-30T09:00:00Z", "content_type": "PullRequest",
			` + content + `, "pull_request": {"url": "https://api.github.com/repos/o/r/pulls/12"}}}`,
		"pull request content_type only": `{"id": 1, "node_id": "PVTI_pr", "updated_at": "2026-10-30T09:00:00Z", "content_type": "PullRequest",
			` + content + `}}`,
	} {
		t.Run(name, func(t *testing.T) {
			var r restItem
			if err := json.Unmarshal([]byte(raw), &r); err != nil {
				t.Fatal(err)
			}
			it, pulls := r.boardItem(project{status: 100}, restBoard())
			want := BoardItem{ItemID: "PVTI_pr", ItemUpdatedAt: time.Date(2026, 10, 30, 9, 0, 0, 0, time.UTC)}
			if !reflect.DeepEqual(it, want) || pulls != nil {
				t.Fatalf("boardItem = %+v, %v; want %+v and no pulls", it, pulls, want)
			}
		})
	}
}

// Classification: io. Fails when BoardItems lists an item with archived_at. GitHub's list gives
// none, so the fake lists it only with ListArchived.
func TestBoardItemsSkipsArchived(t *testing.T) {
	srv, c := projectServer(t)
	srv.ListArchived = true
	archived := restIssue("PVTI_old", 3, "o/r", nil, nil)
	archived["isArchived"] = true
	srv.BoardNodes = []map[string]any{archived, restIssue("PVTI_new", 4, "o/r", nil, nil)}
	c.Board = restBoard()
	got, err := c.BoardItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ItemID != "PVTI_new" {
		t.Fatalf("items = %+v, want only PVTI_new", got)
	}
}

// Classification: io. Fails when BoardItems stops after the first page.
func TestBoardItemsFollowsPages(t *testing.T) {
	srv, c := projectServer(t)
	for i := range 150 {
		srv.BoardNodes = append(srv.BoardNodes, map[string]any{"id": fmt.Sprintf("I%d", i), "content": map[string]any{}})
	}
	c.Board = restBoard()
	got, err := c.BoardItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 150 || got[0].ItemID != "I0" || got[149].ItemID != "I149" {
		t.Fatalf("got %d items; want 150 from I0 to I149", len(got))
	}
	if n := srv.Count("/users/o/projectsV2/1/items"); n != 2 {
		t.Fatalf("Count(items) = %d, want 2", n)
	}
}

// Classification: io. Fails when a page that fails after a good one gives the items read so far.
func TestBoardItemsLaterPageFails(t *testing.T) {
	srv, c := projectServer(t)
	for i := range 150 {
		srv.BoardNodes = append(srv.BoardNodes, map[string]any{"id": fmt.Sprintf("I%d", i), "content": map[string]any{}})
	}
	srv.FailPage = map[string]int{"GET /users/o/projectsV2/1/items?page=2": 502}
	c.Board = restBoard()
	got, err := c.BoardItems(context.Background())
	if err == nil || !strings.Contains(err.Error(), "status 502") || got != nil {
		t.Fatalf("BoardItems = %d items, %v; want a 502 error and nil", len(got), err)
	}
	if n := srv.Count("/users/o/projectsV2/1/items"); n != 3 {
		t.Fatalf("Count(items) = %d, want 3: page 1 read, page 2 failed twice", n)
	}
}

// Classification: io. Fails when MergedPR comes from anything but a merged linked PR of the
// blocker's own listed board item, when the state is not upper case, or when an item without
// blockers asks the dependencies route. The REST list leaves archived items out, so a blocker
// whose item is archived (#4) has no MergedPR, as on GitHub.
func TestBoardItemsBlockers(t *testing.T) {
	srv, c := projectServer(t)
	merged := []any{map[string]any{"number": 15, "state": "MERGED", "headRefName": "issue-5-x", "mergedAt": "2026-10-30T12:00:00Z"}}
	open := []any{map[string]any{"number": 16, "state": "CLOSED", "headRefName": "issue-6-x"}}
	blockers := []any{
		map[string]any{"number": 5, "state": "CLOSED", "repository": map[string]any{"nameWithOwner": "o/r"}},
		// off the board: the merged closing PR GraphQL showed is not looked up
		map[string]any{"number": 6, "state": "OPEN", "repository": map[string]any{"nameWithOwner": "o/x"},
			"closedByPullRequestsReferences": map[string]any{"nodes": []any{map[string]any{"merged": true}}}},
		map[string]any{"number": 4, "state": "OPEN", "repository": map[string]any{"nameWithOwner": "o/r"}},
		map[string]any{"number": 3, "state": "OPEN", "repository": map[string]any{"nameWithOwner": "o/r"}},
	}
	archived := restIssue("PVTI_4", 4, "o/r", merged, nil)
	archived["isArchived"] = true
	srv.BoardNodes = []map[string]any{
		restIssue("PVTI_7", 7, "o/r", nil, blockers),
		restIssue("PVTI_5", 5, "o/r", merged, nil),
		archived,
		restIssue("PVTI_3", 3, "o/r", open, nil),
		restIssue("PVTI_8", 8, "o/r", nil, nil),
	}
	c.Board = restBoard()
	got, err := c.BoardItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []Blocker{
		{Repo: "o/r", Issue: 5, State: "CLOSED", MergedPR: true},
		{Repo: "o/x", Issue: 6, State: "OPEN"},
		{Repo: "o/r", Issue: 4, State: "OPEN"},
		{Repo: "o/r", Issue: 3, State: "OPEN"},
	}
	if got[0].Issue != 7 || !reflect.DeepEqual(got[0].BlockedBy, want) {
		t.Fatalf("item %d BlockedBy = %+v\nwant %+v", got[0].Issue, got[0].BlockedBy, want)
	}
	if n := srv.Count("/repos/o/r/issues/7/dependencies/blocked_by"); n != 1 {
		t.Errorf("Count(blocked_by of 7) = %d, want 1", n)
	}
	for _, n := range []int{5, 3, 8} {
		if k := srv.Count(fmt.Sprintf("/repos/o/r/issues/%d/dependencies/blocked_by", n)); k != 0 {
			t.Errorf("Count(blocked_by of %d) = %d, want 0: total_blocked_by is 0", n, k)
		}
	}
}

// Classification: io. Fails when BoardItems reads the dependencies route of a closed issue
// (it starts or resumes no run), or stops reading it for an open issue with blockers.
func TestBoardItemsClosedIssueSkipsBlockedBy(t *testing.T) {
	srv, c := projectServer(t)
	blockers := []any{map[string]any{"number": 4, "state": "OPEN", "repository": map[string]any{"nameWithOwner": "o/r"}}}
	closed := restIssue("PVTI_5", 5, "o/r", nil, blockers)
	closed["content"].(map[string]any)["state"] = "CLOSED"
	srv.BoardNodes = []map[string]any{closed, restIssue("PVTI_7", 7, "o/r", nil, blockers)}
	c.Board = restBoard()
	got, err := c.BoardItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n := srv.Count("/repos/o/r/issues/5/dependencies/blocked_by"); n != 0 {
		t.Errorf("Count(blocked_by of closed 5) = %d, want 0", n)
	}
	if n := srv.Count("/repos/o/r/issues/7/dependencies/blocked_by"); n != 1 {
		t.Errorf("Count(blocked_by of open 7) = %d, want 1", n)
	}
	if got[0].Issue != 5 || got[0].BlockedBy != nil {
		t.Errorf("closed item = %d, BlockedBy %+v, want 5 and nil", got[0].Issue, got[0].BlockedBy)
	}
}

// Classification: io. Fails when a 403 or 404 on an extra call of an item in another repo
// breaks the board, or when one on an item of the repo itself, or another status, is ignored.
func TestBoardItemsOtherRepoNotVisible(t *testing.T) {
	cases := []struct {
		name, repo, path string
		status           int
		message          string
		ok               bool
	}{
		{"other repo, pull 404", "x/y", "pulls/21", 404, "", true},
		{"other repo, pull 403", "x/y", "pulls/21", 403, "", true},
		{"other repo, checks 404", "x/y", "commits/sha21/check-runs", 404, "", true},
		{"other repo, blockers 404", "x/y", "issues/9/dependencies/blocked_by", 404, "", true},
		{"other repo, blockers 403", "x/y", "issues/9/dependencies/blocked_by", 403, "", true},
		{"other repo, pull 403 rate limit", "x/y", "pulls/21", 403, "API rate limit exceeded", false},
		{"other repo, pull 500", "x/y", "pulls/21", 500, "", false},
		{"own repo, pull 404", "o/r", "pulls/21", 404, "", false},
		{"own repo, blockers 404", "o/r", "issues/9/dependencies/blocked_by", 404, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, c := projectServer(t)
			pr := map[string]any{"number": 21, "state": "OPEN", "mergeable": "MERGEABLE", "headRefOid": "sha21",
				"headRefName": "issue-9-x", "statusCheckRollup": map[string]any{"state": "SUCCESS"}}
			blocker := map[string]any{"number": 2, "state": "OPEN", "repository": map[string]any{"nameWithOwner": tc.repo}}
			srv.BoardNodes = []map[string]any{restIssue("PVTI_9", 9, tc.repo, []any{pr}, []any{blocker})}
			key := "GET /repos/" + tc.repo + "/" + tc.path
			srv.Fail = map[string]int{key: tc.status}
			if tc.message != "" {
				srv.FailMessage = map[string]string{key: tc.message}
			}
			c.Board = restBoard()
			got, err := c.BoardItems(context.Background())
			if !tc.ok {
				checkOtherRepoStatusError(t, got, err, tc.status)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(tc.path, "blocked_by") {
				checkOtherRepoBlockersSkipped(t, got[0])
				return
			}
			checkOtherRepoPullSkipped(t, got[0])
		})
	}
}

// checkOtherRepoStatusError fails unless BoardItems returned the status as an error and nil.
func checkOtherRepoStatusError(t *testing.T, got []BoardItem, err error, status int) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("status %d", status)) || got != nil {
		t.Fatalf("BoardItems = %+v, %v; want the %d as an error and nil", got, err, status)
	}
}

// checkOtherRepoBlockersSkipped fails unless the item has no blockers and its PR is enriched.
func checkOtherRepoBlockersSkipped(t *testing.T, it BoardItem) {
	t.Helper()
	if it.BlockedBy != nil || it.ClosingPRs[0].Mergeable != "MERGEABLE" || it.ClosingPRs[0].Checks != "SUCCESS" {
		t.Fatalf("item = %+v; want no blockers and the PR enriched", it)
	}
}

// checkOtherRepoPullSkipped fails unless the PR stays unenriched and the blocker is kept.
func checkOtherRepoPullSkipped(t *testing.T, it BoardItem) {
	t.Helper()
	if pr := it.ClosingPRs[0]; pr.Mergeable != "UNKNOWN" || pr.Checks != "" || pr.Number != 21 || pr.State != "OPEN" {
		t.Fatalf("PR = %+v; want #21 OPEN with Mergeable UNKNOWN and Checks \"\"", pr)
	}
	if !reflect.DeepEqual(it.BlockedBy, []Blocker{{Repo: "x/y", Issue: 2, State: "OPEN"}}) {
		t.Fatalf("BlockedBy = %+v; want x/y#2", it.BlockedBy)
	}
}

// cachedBoardClient is a client through Open with cache, on srv's board restBoard.
func cachedBoardClient(t *testing.T, srv *forgetest.Server, cache CacheStore) Forge {
	t.Helper()
	f, err := Open(Config{Repo: "o/r", Token: "secret-token", BaseURL: srv.URL(), Board: restBoard(), Cache: cache})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// Classification: io. Fails when a 304 on a page loses its Link, so the second read stops at
// page 1, or when the cache is not asked at all.
func TestBoardItems304FirstOfTwoPages(t *testing.T) {
	srv := forgetest.New(t)
	srv.ProjectID = "PVT_1"
	for i := range 150 {
		srv.BoardNodes = append(srv.BoardNodes, map[string]any{"id": fmt.Sprintf("I%d", i), "content": map[string]any{}})
	}
	f := cachedBoardClient(t, srv, NewMemoryCache())
	const items = "/users/o/projectsV2/1/items"
	for round := 1; round <= 2; round++ {
		got, err := f.BoardItems(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 150 || got[149].ItemID != "I149" {
			t.Fatalf("round %d: got %d items, want 150 up to I149", round, len(got))
		}
	}
	if n, nm := srv.Count(items), srv.NotModified(items); n != 4 || nm != 2 {
		t.Fatalf("items: %d requests, %d answered 304; want 4 and 2 (both pages of round 2)", n, nm)
	}
}

// Classification: io. Fails when a second client on the same store asks anything without
// If-None-Match, or reads other items from the stored answers.
func TestBoardItemsSecondClientSameStore(t *testing.T) {
	srv := forgetest.New(t)
	srv.ProjectID = "PVT_1"
	pr := map[string]any{"number": 12, "state": "OPEN", "mergeable": "MERGEABLE", "headRefOid": "abc",
		"headRefName": "issue-7-x", "statusCheckRollup": map[string]any{"state": "SUCCESS"}}
	blocker := map[string]any{"number": 5, "state": "OPEN", "repository": map[string]any{"nameWithOwner": "o/r"}}
	srv.BoardNodes = []map[string]any{restIssue("PVTI_7", 7, "o/r", []any{pr}, []any{blocker})}
	cache := NewMemoryCache()
	first, err := cachedBoardClient(t, srv, cache).BoardItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{
		"/users/o/projectsV2/1", "/users/o/projectsV2/1/fields", "/users/o/projectsV2/1/items",
		"/repos/o/r/issues/7/dependencies/blocked_by", "/repos/o/r/pulls/12",
		"/repos/o/r/commits/abc/check-runs", "/repos/o/r/commits/abc/status", "/repos/o/r/commits/abc/check-suites",
	}
	before := map[string]int{}
	for _, p := range paths {
		if srv.Count(p) != 1 || srv.NotModified(p) != 0 {
			t.Fatalf("first client: %s %d requests, %d 304; want 1 and 0", p, srv.Count(p), srv.NotModified(p))
		}
		before[p] = srv.Count(p)
	}
	second, err := cachedBoardClient(t, srv, cache).BoardItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if n, nm := srv.Count(p)-before[p], srv.NotModified(p); n != 1 || nm != 1 {
			t.Errorf("second client: %s %d requests, %d 304; want 1 and 1", p, n, nm)
		}
	}
	if !reflect.DeepEqual(first, second) || len(second) != 1 || second[0].ClosingPRs[0].Checks != "SUCCESS" {
		t.Fatalf("second = %+v\nfirst  = %+v; want the same item with its enriched PR", second, first)
	}
}

// statusIssue is restIssue of issue number of o/r with Status option opt, named "Option <opt>"
// on the board, and the label "bug".
func statusIssue(id string, number int, opt string) map[string]any {
	n := restIssue(id, number, "o/r", nil, nil)
	n["fieldValues"] = map[string]any{"nodes": []any{
		map[string]any{"optionId": opt, "name": "Option " + opt, "field": map[string]any{"id": "SF"}},
	}}
	n["content"].(map[string]any)["labels"] = map[string]any{"nodes": []any{map[string]any{"name": "bug"}}}
	return n
}

// Classification: io. Fails when IssueItem loses Status, StatusName, Repo or Issue of an item
// on the board, or reads an unlisted option as anything but unknown:<id>.
func TestIssueItem(t *testing.T) {
	srv, c := projectServer(t)
	srv.BoardNodes = []map[string]any{statusIssue("PVTI_7", 7, "opt-ctrl"), statusIssue("PVTI_9", 9, "opt-other")}
	c.Board = restBoard()
	ctx := context.Background()

	got, ok, err := c.IssueItem(ctx, 7)
	if err != nil || !ok {
		t.Fatalf("IssueItem(7) = %v, %v, %v; want the item", got, ok, err)
	}
	if got.ItemID != "PVTI_7" || got.Status != "Controller" || got.StatusName != "Option opt-ctrl" ||
		got.Issue != 7 || got.Repo != "o/r" || got.Archived || !reflect.DeepEqual(got.Labels, []string{"bug"}) {
		t.Errorf("item = %+v; want PVTI_7, Status Controller, StatusName Option opt-ctrl, issue 7 of o/r, label bug", got)
	}
	got, ok, err = c.IssueItem(ctx, 9)
	if err != nil || !ok || got.Status != "unknown:opt-other" || got.StatusName != "Option opt-other" {
		t.Errorf("IssueItem(9) = %+v, %v, %v; want Status unknown:opt-other, StatusName Option opt-other", got, ok, err)
	}
}

// Classification: io. Fails when IssueItem makes a GraphQL request for an item on the board.
func TestIssueItemNoGraphQL(t *testing.T) {
	srv, c := projectServer(t)
	srv.BoardNodes = []map[string]any{statusIssue("PVTI_7", 7, "opt-ctrl")}
	c.Board = restBoard()
	if _, ok, err := c.IssueItem(context.Background(), 7); err != nil || !ok {
		t.Fatalf("IssueItem(7) ok=%v err=%v; want the item", ok, err)
	}
	if n := srv.GraphQLCount(); n != 0 {
		t.Errorf("IssueItem made %d GraphQL requests, want 0", n)
	}
}

// Classification: io. Fails when a new process (a client with an empty table, sharing the
// cache) no longer finds an item that an earlier board read saw and that was archived since:
// the REST list leaves archived items out, so only the saved table knows its ID.
func TestIssueItemArchivedInNewProcess(t *testing.T) {
	srv := forgetest.New(t)
	srv.ProjectID = "PVT_1"
	srv.BoardNodes = []map[string]any{statusIssue("PVTI_7", 7, "opt-ctrl"), statusIssue("PVTI_9", 9, "opt-ctrl")}
	cache := NewMemoryCache()
	ctx := context.Background()
	if _, err := cachedBoardClient(t, srv, cache).BoardItems(ctx); err != nil {
		t.Fatal(err)
	}
	srv.BoardNodes[0]["isArchived"] = true

	got, ok, err := cachedBoardClient(t, srv, cache).IssueItem(ctx, 7)
	if err != nil || !ok {
		t.Fatalf("IssueItem(7) in a new process = %+v, %v, %v; want the archived item", got, ok, err)
	}
	if !got.Archived || got.ItemID != "PVTI_7" || got.Status != "Controller" || got.Repo != "o/r" || got.Issue != 7 ||
		!reflect.DeepEqual(got.Labels, []string{"bug"}) {
		t.Errorf("item = %+v; want PVTI_7, archived, Status Controller, issue 7 of o/r, label bug", got)
	}
}

// Classification: io. Fails when an issue that exists but is on no board is an error, or
// IssueItem gives an item for it.
func TestIssueItemNeverOnBoard(t *testing.T) {
	srv, c := projectServer(t)
	srv.BoardNodes = []map[string]any{statusIssue("PVTI_7", 7, "opt-ctrl")}
	srv.Issues = map[int]map[string]any{8: {"number": 8}}
	c.Board = restBoard()
	if it, ok, err := c.IssueItem(context.Background(), 8); ok || err != nil {
		t.Errorf("IssueItem(8) = %+v, %v, %v; want not on the board and no error", it, ok, err)
	}
	if n := srv.Count("/repos/o/r/issues/8"); n != 1 {
		t.Errorf("Count(issue 8) = %d, want 1", n)
	}
}

// Classification: io. Fails when a deleted issue (404 or 410) is not ErrIssueNotFound, when
// another failure of the issue read becomes ErrIssueNotFound or ok=false, or when a deleted
// item (404 on its own route) is an error instead of ok=false.
func TestIssueItemDeletedIssue(t *testing.T) {
	for _, code := range []int{404, 410} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			srv, c := projectServer(t)
			c.Board = restBoard()
			if code != 404 {
				srv.Issues = map[int]map[string]any{99: {"number": 99}}
				srv.Fail = map[string]int{"GET /repos/o/r/issues/99": code}
			}
			_, ok, err := c.IssueItem(context.Background(), 99)
			if ok || !errors.Is(err, ErrIssueNotFound) || !strings.Contains(err.Error(), "o/r#99") {
				t.Errorf("IssueItem(99) ok=%v err=%v; want an error wrapping ErrIssueNotFound naming o/r#99", ok, err)
			}
		})
	}
	t.Run("other error", func(t *testing.T) {
		srv, c := projectServer(t)
		c.Board = restBoard()
		srv.Fail = map[string]int{"GET /repos/o/r/issues/99": 502}
		_, ok, err := c.IssueItem(context.Background(), 99)
		if ok || err == nil || errors.Is(err, ErrIssueNotFound) || !strings.Contains(err.Error(), "status 502") {
			t.Errorf("IssueItem(99) ok=%v err=%v; want the 502, not ErrIssueNotFound", ok, err)
		}
	})
	t.Run("deleted item", func(t *testing.T) {
		srv, c := projectServer(t)
		c.Board = restBoard()
		srv.BoardNodes = []map[string]any{statusIssue("PVTI_7", 7, "opt-ctrl")}
		srv.Issues = map[int]map[string]any{7: {"number": 7}}
		srv.Fail = map[string]int{"GET /users/o/projectsV2/1/items/5000": 404}
		if it, ok, err := c.IssueItem(context.Background(), 7); ok || err != nil {
			t.Errorf("IssueItem(7) = %+v, %v, %v; want ok=false and no error for a deleted item", it, ok, err)
		}
	})
	// The item ID is known, but the item and the issue are both gone: a deleted issue stays
	// ErrIssueNotFound, also when the item read answers 404 first.
	t.Run("deleted item and issue", func(t *testing.T) {
		srv, c := projectServer(t)
		c.Board = restBoard()
		srv.BoardNodes = []map[string]any{statusIssue("PVTI_7", 7, "opt-ctrl")}
		srv.Fail = map[string]int{"GET /users/o/projectsV2/1/items/5000": 404}
		_, ok, err := c.IssueItem(context.Background(), 7)
		if ok || !errors.Is(err, ErrIssueNotFound) || !strings.Contains(err.Error(), "o/r#7") {
			t.Errorf("IssueItem(7) ok=%v err=%v; want an error wrapping ErrIssueNotFound naming o/r#7", ok, err)
		}
		if n := srv.Count("/users/o/projectsV2/1/items/5000"); n != 1 {
			t.Errorf("item reads = %d, want 1", n)
		}
	})
}

// Classification: io. Fails when a client without a cache errs, or loses an item that its own
// earlier list saw once a later list no longer shows it.
func TestIssueItemWithoutCache(t *testing.T) {
	srv, c := projectServer(t)
	srv.BoardNodes = []map[string]any{statusIssue("PVTI_7", 7, "opt-ctrl")}
	srv.Issues = map[int]map[string]any{7: {"number": 7}}
	c.Board = restBoard()
	ctx := context.Background()
	if _, err := c.BoardItems(ctx); err != nil {
		t.Fatal(err)
	}
	srv.BoardNodes[0]["isArchived"] = true
	if _, err := c.BoardItems(ctx); err != nil {
		t.Fatal(err)
	}
	got, ok, err := c.IssueItem(ctx, 7)
	if err != nil || !ok || !got.Archived || got.ItemID != "PVTI_7" {
		t.Errorf("IssueItem(7) = %+v, %v, %v; want the archived item from this process's table", got, ok, err)
	}
	fresh := New("o/r", "secret-token")
	fresh.BaseURL, fresh.Board = srv.URL(), restBoard()
	if it, ok, err := fresh.IssueItem(ctx, 7); ok || err != nil {
		t.Errorf("IssueItem(7) in a new process without cache = %+v, %v, %v; want ok=false, no error", it, ok, err)
	}
}

// Class: io. At risk: the item AddToBoard created is not the item IssueItem finds for the issue.
func TestAddToBoardThenIssueItem(t *testing.T) {
	srv, c := projectServer(t)
	srv.Issues = map[int]map[string]any{7: {"number": 7, "node_id": "I_kw7"}}
	ctx := context.Background()
	c.Board = restBoard()
	item, err := c.AddToBoard(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := c.IssueItem(ctx, 7)
	if err != nil || !ok || got.ItemID != item.ItemID {
		t.Fatalf("IssueItem after AddToBoard = %+v, %v, %v; want %s", got, ok, err, item.ItemID)
	}
}

// Class: io. At risk: a controller path (the board read, the branch PRs, SetStatus, AddToBoard)
// (and Planning) falls back to GraphQL, so an exhausted GraphQL limit stops a tick again.
func TestControllerPathsUseNoGraphQL(t *testing.T) {
	srv, c := projectServer(t)
	c.Board = restBoard()
	srv.Issues = map[int]map[string]any{7: {"number": 7, "node_id": "I_kw7"}}
	srv.BoardNodes = []map[string]any{restIssue("PVTI_a", 6, "o/r", []any{
		map[string]any{"number": 11, "state": "OPEN", "isDraft": false, "mergeable": "MERGEABLE", "headRefOid": "sha-open",
			"headRefName": "issue-6-x", "baseRefName": "main", "url": "https://github.com/o/r/pull/11",
			"statusCheckRollup": map[string]any{"state": "SUCCESS"}},
	}, nil)}
	srv.Branches = map[string][]map[string]any{"issue-6-x": {
		{"number": 11, "state": "OPEN", "isDraft": false, "mergeable": "MERGEABLE", "headRefOid": "sha-open",
			"headRefName": "issue-6-x", "baseRefName": "main", "url": "https://github.com/o/r/pull/11",
			"statusCheckRollup": map[string]any{"state": "SUCCESS"}},
	}}
	ctx := context.Background()
	items, err := c.BoardItems(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("BoardItems = %+v, %v; want one item", items, err)
	}
	if prs, err := c.BranchPRs(ctx, "issue-6-x"); err != nil || len(prs) != 1 {
		t.Fatalf("BranchPRs = %+v, %v; want one PR", prs, err)
	}
	if err := c.SetStatus(ctx, items[0], "Controller"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if _, err := c.AddToBoard(ctx, 7); err != nil {
		t.Fatalf("AddToBoard: %v", err)
	}
	if _, err := c.Planning(ctx); err != nil {
		t.Fatalf("Planning: %v", err)
	}
	if n := srv.Count("/graphql"); n != 0 {
		t.Fatalf("controller paths made %d GraphQL requests, want 0", n)
	}
	if _, err := c.OpenPRsWithStatus(ctx); err != nil {
		t.Fatalf("OpenPRsWithStatus: %v", err)
	}
	if srv.Count("/graphql") == 0 {
		t.Error("OpenPRsWithStatus made no GraphQL request; the test no longer tells REST from GraphQL")
	}
}

// memoServer is a board with issue 6 of o/r, whose open closing PR #11 is also the PR of the
// run branch issue-6-x, on a client with EnrichMemo set to memo.
func memoServer(t *testing.T, memo bool) (*forgetest.Server, *GitHub) {
	t.Helper()
	srv, c := projectServer(t)
	c.Board = restBoard()
	c.EnrichMemo = memo
	pr := map[string]any{"number": 11, "state": "OPEN", "isDraft": false, "mergeable": "MERGEABLE", "headRefOid": "sha-open",
		"headRefName": "issue-6-x", "baseRefName": "main", "url": "https://github.com/o/r/pull/11",
		"statusCheckRollup": map[string]any{"state": "SUCCESS"}}
	srv.BoardNodes = []map[string]any{restIssue("PVTI_a", 6, "o/r", []any{pr}, nil)}
	srv.Branches = map[string][]map[string]any{"issue-6-x": {pr}}
	return srv, c
}

// boardThenBranch reads the board and then the PRs of the run branch, and returns the closing
// PR of the board item and the branch PR.
func boardThenBranch(t *testing.T, c *GitHub) (PR, PR) {
	t.Helper()
	ctx := context.Background()
	items, err := c.BoardItems(ctx)
	if err != nil || len(items) != 1 || len(items[0].ClosingPRs) != 1 {
		t.Fatalf("BoardItems = %+v, %v; want one item with one closing PR", items, err)
	}
	prs, err := c.BranchPRs(ctx, "issue-6-x")
	if err != nil || len(prs) != 1 {
		t.Fatalf("BranchPRs = %+v, %v; want one PR", prs, err)
	}
	return items[0].ClosingPRs[0], prs[0]
}

// Classification: io. Fails when a client with EnrichMemo asks the pull request or its checks
// a second time for the same (repo, PR, head) within its life, or when the remembered
// enrichment differs from the first.
func TestBoardItemsAndBranchPRsEnrichOnce(t *testing.T) {
	srv, c := memoServer(t, true)
	board, branch := boardThenBranch(t, c)
	for _, p := range []string{"/repos/o/r/pulls/11", "/repos/o/r/commits/sha-open/check-runs"} {
		if n := srv.Count(p); n != 1 {
			t.Errorf("%s: %d requests, want 1", p, n)
		}
	}
	if board.Mergeable != "MERGEABLE" || board.Checks != "SUCCESS" ||
		branch.Mergeable != board.Mergeable || branch.Checks != board.Checks {
		t.Fatalf("board PR %s/%s, branch PR %s/%s; want MERGEABLE/SUCCESS on both",
			board.Mergeable, board.Checks, branch.Mergeable, branch.Checks)
	}
}

// Classification: io. Fails when a client without EnrichMemo remembers an enrichment, so the
// pusher would act on a stale mergeable.
func TestEnrichWithoutMemoRepeats(t *testing.T) {
	srv, c := memoServer(t, false)
	boardThenBranch(t, c)
	if n := srv.Count("/repos/o/r/pulls/11"); n != 2 {
		t.Fatalf("/repos/o/r/pulls/11: %d requests, want 2", n)
	}
}

// Classification: io. Fails when an enrichment that failed (a hidden 404 of another repo) is
// remembered, so a second read keeps the UNKNOWN without asking again.
func TestEnrichHiddenErrorNotMemoized(t *testing.T) {
	srv, c := projectServer(t)
	c.Board = restBoard()
	c.EnrichMemo = true
	pr := map[string]any{"number": 21, "state": "OPEN", "mergeable": "MERGEABLE", "headRefOid": "sha21",
		"headRefName": "issue-9-x", "statusCheckRollup": map[string]any{"state": "SUCCESS"}}
	srv.BoardNodes = []map[string]any{restIssue("PVTI_9", 9, "x/y", []any{pr}, nil)}
	srv.Fail = map[string]int{"GET /repos/x/y/pulls/21": 404}
	for round := 1; round <= 2; round++ {
		got, err := c.BoardItems(context.Background())
		if err != nil || len(got) != 1 || got[0].ClosingPRs[0].Mergeable != "UNKNOWN" {
			t.Fatalf("round %d: BoardItems = %+v, %v; want the PR with Mergeable UNKNOWN", round, got, err)
		}
	}
	if n := srv.Count("/repos/x/y/pulls/21"); n != 2 {
		t.Fatalf("/repos/x/y/pulls/21: %d requests, want 2", n)
	}
}

// Classification: io. Fails when the memo forgets the head in its key, so checks of an old
// head are given to a PR that was pushed since.
func TestEnrichNewHeadAsksAgain(t *testing.T) {
	srv, c := memoServer(t, true)
	moved := maps.Clone(srv.Branches["issue-6-x"][0])
	moved["headRefOid"], moved["statusCheckRollup"] = "sha-new", map[string]any{"state": "PENDING"}
	srv.Branches["issue-6-x"] = []map[string]any{moved}
	_, branch := boardThenBranch(t, c)
	if n := srv.Count("/repos/o/r/pulls/11"); n != 2 {
		t.Errorf("/repos/o/r/pulls/11: %d requests, want 2", n)
	}
	if branch.HeadSHA != "sha-new" || branch.Checks != "PENDING" {
		t.Fatalf("branch PR head %s checks %s; want sha-new with PENDING", branch.HeadSHA, branch.Checks)
	}
}

// Classification: io. Fails when BoardStatuses reads the dependencies route of an item with
// blockers or the pull request of an open closing PR (a call per item), or lists other issues or
// statuses than BoardItems.
func TestBoardStatusesMakesNoPerItemCalls(t *testing.T) {
	srv, c := projectServer(t)
	blockers := jsonList(t, `[
		{"number": 4, "state": "OPEN", "repository": {"nameWithOwner": "o/r"}},
		{"number": 3, "state": "OPEN", "repository": {"nameWithOwner": "o/r"}}]`)
	open := jsonList(t, `[{"number": 16, "state": "OPEN", "headRefName": "issue-7-x", "headRefOid": "abc", "mergeable": "MERGEABLE"}]`)
	srv.BoardNodes = []map[string]any{
		restIssue("PVTI_7", 7, "o/r", open, blockers),
		restIssue("PVTI_8", 8, "o/r", nil, nil),
	}
	c.Board = restBoard()
	ctx := context.Background()
	statuses, err := c.BoardStatuses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n := srv.Count("/repos/o/r/issues/7/dependencies/blocked_by"); n != 0 {
		t.Errorf("Count(blocked_by of 7) = %d, want 0", n)
	}
	if n := srv.Count("/repos/o/r/pulls/16"); n != 0 {
		t.Errorf("Count(pulls/16) = %d, want 0", n)
	}
	items, err := c.BoardItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 2 || len(items) != 2 {
		t.Fatalf("statuses = %d, items = %d, want 2 each", len(statuses), len(items))
	}
	for i := range items {
		if statuses[i].Repo != items[i].Repo || statuses[i].Issue != items[i].Issue || statuses[i].Status != items[i].Status {
			t.Errorf("item %d: statuses %+v, items %+v", i, statuses[i], items[i])
		}
	}
}

// jsonList decodes a JSON array literal of a test fixture.
func jsonList(t *testing.T, doc string) []any {
	t.Helper()
	var out []any
	if err := json.Unmarshal([]byte(doc), &out); err != nil {
		t.Fatal(err)
	}
	return out
}
