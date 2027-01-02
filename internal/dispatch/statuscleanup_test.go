package dispatch

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// labelRepo is o/r in label mode, with the default status label names.
var labelRepo = repoconfig.Repo{Slug: "o/r", StatusMode: config.StatusModeLabels,
	Labels: repoconfig.Labels{StatusToDo: "to-do", StatusInProgress: "in-progress", StatusController: "controller"}}

// labelClient is a fake GitHub with issues, read through a client in label mode.
func labelClient(t *testing.T, issues map[int]map[string]any) (*forgetest.Server, *forge.GitHub) {
	t.Helper()
	srv := forgetest.New(t)
	srv.Issues = issues
	c := forge.New("o/r", "secret-token")
	c.BaseURL = srv.URL()
	c.LabelStatus = &labelRepo.Labels
	return srv, c
}

// recent is an updated_at inside the closed window of BoardItems, which reads the wall clock.
func recent() string { return time.Now().Add(-time.Hour).UTC().Format(time.RFC3339) }

// assertNoWrites fails when srv got any write: a REST write, a project item PATCH or a GraphQL
// mutation. The GraphQL reads are POSTs too, so those are left out.
func assertNoWrites(t *testing.T, srv *forgetest.Server) {
	t.Helper()
	for _, p := range srv.Posts {
		query, _ := p.Body["query"].(string)
		if p.Path != "/graphql" || strings.HasPrefix(strings.TrimSpace(query), "mutation") {
			t.Errorf("write %s %s; want none", p.Method, p.Path)
		}
	}
	if len(srv.StatusSets) != 0 {
		t.Errorf("status sets = %v; want none", srv.StatusSets)
	}
}

// Classification: io. Fails when Prepare drops a closed issue that still carries a status label
// in label mode, keeps one without such a label, or makes it a dispatch item.
func TestPrepareKeepsClosedLabelledItemWithoutRun(t *testing.T) {
	t.Parallel()
	_, c := labelClient(t, map[int]map[string]any{
		1: forgetest.RESTIssue(1, "open", recent(), "controller"),
		3: forgetest.RESTIssue(3, "closed", recent(), "bug", "controller"),
		4: forgetest.RESTIssue(4, "closed", recent(), "bug"),
	})
	pre, err := Prepare(context.Background(), c, labelRepo, nil, nil, nil, ToDoProbe{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []ClosedItem{{Issue: 3, ItemID: "3", Labels: []string{"controller"}}}; !reflect.DeepEqual(pre.Closed, want) {
		t.Errorf("Closed = %+v; want %+v", pre.Closed, want)
	}
	if len(pre.Items) != 1 || pre.Items[0].Issue != 1 {
		t.Errorf("Items = %+v; want only issue 1", pre.Items)
	}
}

// Classification: io. Fails when Prepare keeps closed items in board mode, where the project
// automation moves a closed item to Done.
func TestPrepareBoardModeKeepsNoClosed(t *testing.T) {
	t.Parallel()
	srv, c := client(t)
	srv.BoardNodes = []map[string]any{
		node("I3", map[string]string{"F_status": "opt-done"}, issue("o/r", 3, map[string]any{"state": "CLOSED",
			"labels": map[string]any{"nodes": []any{map[string]any{"name": "controller"}}}})),
	}
	repo := testRepo
	repo.Labels = labelRepo.Labels
	pre, err := Prepare(context.Background(), c, repo, nil, nil, nil, ToDoProbe{})
	if err != nil {
		t.Fatal(err)
	}
	if pre.Closed != nil {
		t.Errorf("Closed = %+v; want none in board mode", pre.Closed)
	}
}

// Classification: io (Review Focus: gather stays read-only). Fails when Prepare writes anything
// to the forge for a closed issue with a status label in label mode: the cleanup is apply's.
func TestPrepareDoesNotWrite(t *testing.T) {
	t.Parallel()
	srv, c := labelClient(t, map[int]map[string]any{
		3: forgetest.RESTIssue(3, "closed", recent(), "controller"),
		5: forgetest.RESTIssue(5, "closed", recent(), "in-progress", "controller"),
	})
	pre, err := Prepare(context.Background(), c, labelRepo, nil, nil, nil, ToDoProbe{})
	if err != nil {
		t.Fatal(err)
	}
	if len(pre.Closed) != 2 {
		t.Errorf("Closed = %+v; want issues 3 and 5", pre.Closed)
	}
	assertNoWrites(t, srv)
	const key = "labels"
	if got := srv.Issues[3][key]; !reflect.DeepEqual(got, forgetest.RESTIssue(3, "closed", "", "controller")[key]) {
		t.Errorf("labels of issue 3 = %v; want controller untouched", got)
	}
}

// Classification: io + logic. Fails when a closed issue that a human closed by hand (no run)
// with 3-controller does not reach Decide as a status_cleanup through Prepare and Complete.
func TestGatherDecideCleansHandClosedIssue(t *testing.T) {
	t.Parallel()
	srv, c := labelClient(t, map[int]map[string]any{3: forgetest.RESTIssue(3, "closed", recent(), "controller")})
	pre, err := Prepare(context.Background(), c, labelRepo, nil, nil, nil, ToDoProbe{})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := Complete(context.Background(), c, pre, NewTrust(c, defaultAllowed), "lh-bot", io.Discard, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	got := Decide(Input{Now: time.Now(), Repos: []RepoInput{{Snapshot: snap, LabelStatus: true, Closed: pre.Closed}}})
	want := []Action{{Kind: KindStatusCleanup, Repo: "o/r", Issue: 3, ItemID: "3"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Decide = %+v; want %+v", got, want)
	}
	assertNoWrites(t, srv)
}

// Classification: logic. Fails when the label mode of one repo leaks to another: the cleanup is
// planned per repo, from RepoInput.LabelStatus.
func TestDecideStatusCleanupPerRepo(t *testing.T) {
	t.Parallel()
	closed := []ClosedItem{{Issue: 3, ItemID: "3", Labels: []string{"controller"}}}
	got := Decide(Input{Repos: []RepoInput{
		{Snapshot: Snapshot{Repo: "a/board"}, Closed: closed},
		{Snapshot: Snapshot{Repo: "b/labels"}, LabelStatus: true, Closed: closed},
	}})
	want := []Action{{Kind: KindStatusCleanup, Repo: "b/labels", Issue: 3, ItemID: "3"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Decide = %+v; want %+v", got, want)
	}
}

// Classification: logic. Fails when the fingerprint ignores a closed labelled item (a repo where
// only that changes would never be due), or when an empty Closed changes the hash of before.
func TestFingerprintChangesWithClosedLabelledItem(t *testing.T) {
	t.Parallel()
	base := Fingerprint(Pre{})
	if got := Fingerprint(Pre{Closed: []ClosedItem{}}); got != base {
		t.Errorf("empty Closed hashes %s; want %s as without it", got, base)
	}
	one := Fingerprint(Pre{Closed: []ClosedItem{{Issue: 3, ItemID: "3", Labels: []string{"controller"}}}})
	if one == base {
		t.Error("a closed labelled item does not change the fingerprint")
	}
	other := Fingerprint(Pre{Closed: []ClosedItem{{Issue: 3, ItemID: "3", Labels: []string{"in-progress"}}}})
	if other == one {
		t.Error("another status label on the closed item does not change the fingerprint")
	}
}

// Classification: io (fake forge). Fails when a status_cleanup does not remove the status labels
// (SetStatus Done), or when its error fails the tick instead of being logged and kept for retry.
func TestApplyStatusCleanupErrorDoesNotFailTick(t *testing.T) {
	t.Parallel()
	a := Action{Kind: KindStatusCleanup, Repo: applyRepo, Issue: 9, ItemID: "9"}
	t.Run("ok", func(t *testing.T) {
		h := newHarness(t)
		res, err := Apply(context.Background(), h.env, []Action{a})
		if err != nil {
			t.Fatalf("Apply: %v", err)
		}
		if got := h.poster(applyRepo).sets; !reflect.DeepEqual(got, []string{"9 Done"}) {
			t.Errorf("sets = %q; want [9 Done]", got)
		}
		if res.Retry[applyRepo] {
			t.Error("Retry set after a cleanup that worked")
		}
	})
	t.Run("error", func(t *testing.T) {
		h := newHarness(t)
		h.poster(applyRepo).setErr = errors.New("label not found")
		res, err := Apply(context.Background(), h.env, []Action{a})
		if err != nil {
			t.Fatalf("Apply = %v; want no error", err)
		}
		if len(res.Failed) != 0 {
			t.Errorf("Failed = %v; want none", res.Failed)
		}
		if !res.Retry[applyRepo] {
			t.Error("Retry not set: the next tick would not plan the cleanup again")
		}
		if want := "o/r#9: status label not removed: board: label not found\n"; h.out.String() != want {
			t.Errorf("log = %q; want %q", h.out.String(), want)
		}
	})
}

// mergeCase is one case of TestApplyMergeLabelModeSetsDone: whether the merge cleans the status
// (Action.CleanStatus), the error of SetStatus, and the calls, status sets and Retry it must give.
type mergeCase struct {
	name      string
	clean     bool
	setErr    error
	calls     []string
	wantSets  []string
	wantRetry bool
}

// run applies a merge of an open run under c and checks what it did.
func (c mergeCase) run(t *testing.T) {
	h := newHarness(t)
	h.poster(applyRepo).setErr = c.setErr
	id := h.seed(t, 7, oldSession, "start:7", "")
	a := mergeAction(id)
	a.CleanStatus = c.clean
	res, err := Apply(context.Background(), h.env, []Action{a})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := h.log.all(); !reflect.DeepEqual(got, c.calls) {
		t.Errorf("calls = %q; want %q", got, c.calls)
	}
	if got := h.poster(applyRepo).sets; !reflect.DeepEqual(got, c.wantSets) {
		t.Errorf("sets = %q; want %q", got, c.wantSets)
	}
	if got := res.Retry[applyRepo]; got != c.wantRetry {
		t.Errorf("Retry = %v; want %v", got, c.wantRetry)
	}
	if rows := h.history(t); rows[0].Open || rows[0].Outcome != runs.Done {
		t.Errorf("row = %+v; want closed as done", rows[0])
	}
}

// Classification: io (fake forge). Fails when a merge that cleans the status does not move the
// issue to Done (exactly one SetStatus, after the release and before the run closes), when one
// that does not clean sets a status, or when that SetStatus failing fails the merge.
func TestApplyMergeLabelModeSetsDone(t *testing.T) {
	t.Parallel()
	for _, c := range []mergeCase{
		{"no clean", false, nil, []string{"MergePR", "CreateComment", "Kill"}, nil, false},
		{"clean", true, nil, []string{"MergePR", "CreateComment", "Kill", "SetStatus"}, []string{" Done"}, false},
		{"clean failing", true, errors.New("boom"), []string{"MergePR", "CreateComment", "Kill", "SetStatus"}, nil, true},
	} {
		t.Run(c.name, c.run)
	}
}

// Classification: logic. Fails when decide marks a merge to clean the status of an issue the PR
// does not close (Refs #N: the issue stays open and close-issue must still find it), or in board
// mode, or leaves the mark off a closing merge in label mode.
func TestDecideMergeCleansStatusOnlyWhenClosing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name          string
		labels, close bool
		want          bool
	}{
		{"labels closes", true, true, true},
		{"labels refs", true, false, false},
		{"board closes", false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := decideFixtures(t)["settle-green-pr-done"].Input
			in.Repos[0].LabelStatus = tc.labels
			in.Repos[0].Snapshot.Items[0].PRs[0].Closes = tc.close
			var got []bool
			for _, a := range Decide(in) {
				if a.Kind == KindMerge {
					got = append(got, a.CleanStatus)
				}
			}
			if want := []bool{tc.want}; !reflect.DeepEqual(got, want) {
				t.Errorf("CleanStatus of the merges = %v; want %v", got, want)
			}
		})
	}
}

// Classification: logic. Fails when ClosedLabelled keeps an open issue, an issue of another
// repo, or a closed one without a status label, or does not sort by issue.
func TestClosedLabelled(t *testing.T) {
	t.Parallel()
	board := []forge.BoardItem{
		{Repo: "o/r", Issue: 5, ItemID: "5", Status: "Done", Labels: []string{"controller", "in-progress"}},
		{Repo: "o/r", Issue: 3, ItemID: "3", Status: "Done", Labels: []string{"bug", "to-do"}},
		{Repo: "o/r", Issue: 4, ItemID: "4", Status: "Done", Labels: []string{"bug"}},
		{Repo: "o/r", Issue: 6, ItemID: "6", Status: "Controller", Labels: []string{"controller"}},
		{Repo: "x/y", Issue: 7, ItemID: "7", Status: "Done", Labels: []string{"controller"}},
	}
	want := []ClosedItem{
		{Issue: 3, ItemID: "3", Labels: []string{"to-do"}},
		{Issue: 5, ItemID: "5", Labels: []string{"in-progress", "controller"}},
	}
	got := closedLabelled(board, labelRepo)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("closedLabelled = %+v; want %+v", got, want)
	}
}
