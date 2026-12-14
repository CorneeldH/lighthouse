package dispatch

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

func openViewStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "lh.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestRunViews(t *testing.T) {
	skipOnWindows(t, "the controller does not run on native Windows: ReadProgress takes POSIX plan paths only")
	pre := Pre{
		Items:  []Item{{Issue: 3, Title: "Drie"}, {Issue: 5, Title: "Vijf"}},
		Stands: map[int64]workplace.Stand{10: workplace.Waiting},
	}
	_, _, sdd := sddWorktree(t, "Task 1: complete\nTask 2: complete\n")
	open := []runs.Brief{{ID: 10, Issue: 3, Command: sdd, Trigger: "board", Profile: "p", WorkspaceID: "w"}}
	// Run 7 was measured open in the precheck and parked by apply: a parked view has no stand.
	pre.Stands[7] = workplace.Done
	parked := []runs.Brief{{ID: 7, Issue: 5, Command: "/lighthouse-review-plan /x/y.md"}}
	got := RunViews(pre, open, parked)
	if len(got) != 2 {
		t.Fatalf("RunViews = %+v, want 2 views", got)
	}
	if v := got[0]; v.Issue != 3 || v.State != "open" || v.Title != "Drie" || v.Stand != "waiting" || v.Command != sdd || v.WorkspaceID != "w" ||
		v.Phase != "sdd" || v.Task != 3 || v.Tasks != 4 || v.Step != "build" {
		t.Errorf("view 0 = %+v", v)
	}
	if v := got[1]; v.Issue != 5 || v.State != "parked" || v.Title != "Vijf" || v.Stand != "" ||
		v.Phase != "plan-review" || v.Task != 0 || v.Tasks != 0 || v.Step != "" {
		t.Errorf("view 1 = %+v", v)
	}
}

// #309: a forge stand done with background work or an open turn in the transcript is not done
// for the tick (runCtx.done), so the view shows it as working.
func TestRunViewsDoneWithWorkAfterStop(t *testing.T) {
	cases := []struct {
		name       string
		transcript *workplace.Transcript
		measured   bool
		want       string
	}{
		{"background work", &workplace.Transcript{Background: 1}, true, "working"},
		{"open turn", &workplace.Transcript{TurnOpen: true}, true, "working"},
		{"settled transcript", &workplace.Transcript{}, true, "done"},
		{"transcript not measurable", nil, true, "done"},
		{"run not measured", nil, false, "done"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pre := Pre{Stands: map[int64]workplace.Stand{4: workplace.Done}}
			if tc.measured {
				pre.Runs = map[int64]RunState{4: {Transcript: tc.transcript}}
			}
			got := RunViews(pre, []runs.Brief{{ID: 4, Issue: 9}}, nil)
			if len(got) != 1 || got[0].Stand != tc.want {
				t.Errorf("RunViews = %+v, want one view with stand %q", got, tc.want)
			}
		})
	}
}

func TestRunViewsUnmeasured(t *testing.T) {
	got := RunViews(Pre{}, []runs.Brief{{ID: 1, Issue: 2}}, nil)
	if len(got) != 1 || got[0].Stand != "" || got[0].State != "open" {
		t.Errorf("RunViews = %+v, want one open view with stand \"\"", got)
	}
}

// #945: four done runs and no open or parked one give no Running runs card, so the issue is
// not shown as running or waiting once it left Controller.
func TestRunViewsNoRunNoView(t *testing.T) {
	ctx := context.Background()
	db := openViewStore(t).DB
	for _, key := range []string{"start:945", "answer:1", "answer:2", "handoff:3"} {
		r, err := runs.Take(ctx, db, runs.Claim{Repo: "o/r", Issue: 945, SessionID: runs.NewSessionID(), Mode: "start",
			Trigger: "handoff", TriggerKey: key, Now: time.Date(2026, 10, 31, 9, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		if err := runs.SetWorkplace(ctx, db, r.ID, "d7c0b0ea0de54804", "work-issue-945-immich-smart-search-191b7750"); err != nil {
			t.Fatal(err)
		}
		if err := runs.Release(ctx, db, r.ID, runs.Done, "", time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	open, err := runs.OpenBriefs(ctx, db, "o/r")
	if err != nil {
		t.Fatal(err)
	}
	if got := RunViews(Pre{}, open, nil); got == nil || len(got) != 0 {
		t.Errorf("RunViews = %#v, want an empty list", got)
	}
}

func TestRunViewsOpenWinsOverParked(t *testing.T) {
	got := RunViews(Pre{}, []runs.Brief{{ID: 1, Issue: 3}}, []runs.Brief{{ID: 2, Issue: 3}})
	if len(got) != 1 || got[0].State != "open" {
		t.Errorf("RunViews = %+v, want one open view", got)
	}
}

func TestSaveRunViewRoundTrip(t *testing.T) {
	ctx := context.Background()
	st := openViewStore(t)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.FixedZone("CET", 3600))
	if err := SaveRunView(ctx, st.DB, "o/a", []RunView{{Issue: 10, State: "open", Phase: "sdd", Task: 3, Tasks: 4, Step: "review"}, {Issue: 9, State: "parked"}}, now); err != nil {
		t.Fatal(err)
	}
	if err := SaveRunView(ctx, st.DB, "o/b", []RunView{{Issue: 1, State: "open"}}, now); err != nil {
		t.Fatal(err)
	}
	got, _, err := LoadView(ctx, st.DB, []string{"o/b", "o/a"})
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		repo  string
		issue int
	}{{"o/b", 1}, {"o/a", 9}, {"o/a", 10}}
	if len(got) != len(want) {
		t.Fatalf("LoadView = %+v, want %d views", got, len(want))
	}
	for i, w := range want {
		if got[i].Repo != w.repo || got[i].Issue != w.issue || !got[i].At.Equal(now.UTC()) {
			t.Errorf("view %d = %+v, want %s #%d at %v", i, got[i], w.repo, w.issue, now.UTC())
		}
	}
	got, _, err = LoadView(ctx, st.DB, []string{"o/a"})
	if err == nil && len(got) == 2 {
		if v := got[1]; v.Phase != "sdd" || v.Task != 3 || v.Tasks != 4 || v.Step != "review" {
			t.Errorf("progress did not round-trip: %+v", v)
		}
	}
	if err != nil || len(got) != 2 {
		t.Errorf("LoadView(o/a) = %+v, %v, want only o/a", got, err)
	}
}

func TestSaveRunViewEmptyClears(t *testing.T) {
	ctx := context.Background()
	st := openViewStore(t)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	if err := SaveRunView(ctx, st.DB, "o/a", []RunView{{Issue: 1, State: "open"}}, now); err != nil {
		t.Fatal(err)
	}
	if err := SaveRunView(ctx, st.DB, "o/a", nil, now); err != nil {
		t.Fatal(err)
	}
	r, d, err := LoadView(ctx, st.DB, []string{"o/a"})
	if err != nil || r == nil || d == nil || len(r) != 0 || len(d) != 0 {
		t.Errorf("LoadView = %#v, %#v, %v, want empty non-nil slices", r, d, err)
	}
}

func TestLoadViewDeferred(t *testing.T) {
	ctx := context.Background()
	st := openViewStore(t)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	act := Action{Kind: KindDefer, Repo: "o/a", Issue: 4, Reason: "slots full"}
	if err := SaveDeferred(ctx, st.DB, "o/a", []Action{act}, map[int]string{4: "Vier"}, now); err != nil {
		t.Fatal(err)
	}
	_, d, err := LoadView(ctx, st.DB, []string{"o/a"})
	if err != nil {
		t.Fatal(err)
	}
	want := DeferredView{Repo: "o/a", Issue: 4, Title: "Vier", Reason: "slots full", At: now}
	if len(d) != 1 || d[0] != want {
		t.Errorf("deferred = %+v, want [%+v]", d, want)
	}
}

func TestLoadViewBadValue(t *testing.T) {
	ctx := context.Background()
	st := openViewStore(t)
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO tick_state (repo, kind, key, value, updated_at) VALUES ('o/a', 'run', '12', '{', '2026-11-01T12:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	_, _, err := LoadView(ctx, st.DB, []string{"o/a"})
	if err == nil || !strings.Contains(err.Error(), "o/a") || !strings.Contains(err.Error(), "12") {
		t.Errorf("err = %v, want one naming o/a and key 12", err)
	}
}

// AC 4 (#121): two open scheduled runs of one repo are two views, each with its schedule and no
// issue or title, before the issue runs; a parked issue run still yields to its open one.
func TestRunViewsScheduledRuns(t *testing.T) {
	prAt := time.Date(2026, 11, 16, 4, 40, 0, 0, time.UTC)
	pre := Pre{Items: []Item{{Issue: 3, Title: "Drie"}}, Stands: map[int64]workplace.Stand{21: workplace.Working}}
	open := []runs.Brief{
		{ID: 20, Issue: 3, Trigger: "board"},
		{ID: 21, Schedule: "reflect", Trigger: runs.TriggerScheduled, WorkspaceID: "ws-r"},
		{ID: 22, Schedule: "codebase-map", Trigger: runs.TriggerScheduled, WorkspaceID: "ws-c", PRAt: prAt},
	}
	got := RunViews(pre, open, []runs.Brief{{ID: 5, Issue: 3}})
	if len(got) != 3 {
		t.Fatalf("RunViews = %+v, want 3 views", got)
	}
	if v := got[0]; v.Schedule != "codebase-map" || v.Issue != 0 || v.Title != "" || v.State != "open" || !v.PRAt.Equal(prAt) || v.WorkspaceID != "ws-c" {
		t.Errorf("view 0 = %+v, want codebase-map with its pr_at", v)
	}
	if v := got[1]; v.Schedule != "reflect" || v.Issue != 0 || v.Stand != "working" || !v.PRAt.IsZero() {
		t.Errorf("view 1 = %+v, want reflect, working, no pr_at", v)
	}
	if v := got[2]; v.Issue != 3 || v.Schedule != "" || v.State != "open" || v.Title != "Drie" {
		t.Errorf("view 2 = %+v, want issue 3 open", v)
	}
}

// AC 4 (#121): SaveRunView keeps both open scheduled runs of one repo, under scheduled:<name>,
// and LoadView returns them, the scheduled runs first and by name.
func TestSaveRunViewScheduledRuns(t *testing.T) {
	ctx := context.Background()
	st := openViewStore(t)
	now := time.Date(2026, 11, 16, 5, 0, 0, 0, time.UTC)
	prAt := time.Date(2026, 11, 16, 4, 40, 0, 0, time.UTC)
	views := []RunView{{Issue: 3, State: "open"}, {Schedule: "reflect", State: "open"}, {Schedule: "codebase-map", State: "open", PRAt: prAt}}
	if err := SaveRunView(ctx, st.DB, "o/a", views, now); err != nil {
		t.Fatal(err)
	}
	var keys []string
	rows, err := st.DB.QueryContext(ctx, `SELECT key FROM tick_state WHERE repo = 'o/a' AND kind = 'run' ORDER BY key`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	_ = rows.Close()
	if want := []string{"3", "scheduled:codebase-map", "scheduled:reflect"}; !slices.Equal(keys, want) {
		t.Errorf("run keys = %q, want %q", keys, want)
	}
	got, _, err := LoadView(ctx, st.DB, []string{"o/a"})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, v := range got {
		names = append(names, fmt.Sprintf("%s#%d", v.Schedule, v.Issue))
	}
	if want := []string{"codebase-map#0", "reflect#0", "#3"}; !slices.Equal(names, want) {
		t.Errorf("LoadView = %q, want %q", names, want)
	}
	if len(got) == 3 && !got[0].PRAt.Equal(prAt) {
		t.Errorf("pr_at did not round-trip: %+v", got[0])
	}
}

// A brake defer of a scheduled run is saved under scheduled:<name> and read back with its schedule.
func TestLoadViewDeferredScheduled(t *testing.T) {
	ctx := context.Background()
	st := openViewStore(t)
	now := time.Date(2026, 11, 16, 4, 0, 0, 0, time.UTC)
	acts := []Action{
		{Kind: KindDefer, Repo: "o/a", Issue: 4, Reason: "slots full"},
		{Kind: KindDefer, Repo: "o/a", Schedule: "nightly", Slot: "20261116T0400", Reason: "usage: 95% of 5h"},
	}
	if err := SaveDeferred(ctx, st.DB, "o/a", acts, map[int]string{4: "Vier"}, now); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := st.DB.QueryRowContext(ctx, `SELECT count(*) FROM tick_state WHERE repo = 'o/a' AND kind = 'deferred' AND key = 'scheduled:nightly'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("deferred rows keyed scheduled:nightly = %d, %v; want 1", n, err)
	}
	_, d, err := LoadView(ctx, st.DB, []string{"o/a"})
	if err != nil {
		t.Fatal(err)
	}
	want := []DeferredView{
		{Repo: "o/a", Schedule: "nightly", Reason: "usage: 95% of 5h", At: now},
		{Repo: "o/a", Issue: 4, Title: "Vier", Reason: "slots full", At: now},
	}
	if !slices.Equal(d, want) {
		t.Errorf("deferred = %+v, want %+v", d, want)
	}
}

// RunViews folds only issue runs: a parked scheduled run beside an open one of another schedule
// stays a view of its own.
func TestRunViewsFoldsOnlyIssueRuns(t *testing.T) {
	got := RunViews(Pre{}, []runs.Brief{{ID: 1, Schedule: "a"}}, []runs.Brief{{ID: 2, Schedule: "b"}})
	if len(got) != 2 || got[0].Schedule != "a" || got[0].State != "open" || got[1].Schedule != "b" || got[1].State != "parked" {
		t.Errorf("RunViews = %+v, want a open and b parked", got)
	}
}

func TestNewRunsDocNilListsAreEmpty(t *testing.T) {
	b, err := json.Marshal(NewRunsDoc(nil, nil, "", ""))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"runs":[],"deferred":[],"workspace_url":"","night":""}`
	if string(b) != want {
		t.Errorf("NewRunsDoc(nil, nil) = %s, want %s", b, want)
	}
}

func TestLoadRunsDocMatchesLoadView(t *testing.T) {
	ctx := context.Background()
	st := openViewStore(t)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	if err := SaveRunView(ctx, st.DB, "o/a", []RunView{{Issue: 10, State: "open"}}, now); err != nil {
		t.Fatal(err)
	}
	act := Action{Kind: KindDefer, Repo: "o/a", Issue: 4, Reason: "slots full"}
	if err := SaveDeferred(ctx, st.DB, "o/a", []Action{act}, map[int]string{4: "Vier"}, now); err != nil {
		t.Fatal(err)
	}
	slugs := []string{"o/a"}
	wantRuns, wantDeferred, err := LoadView(ctx, st.DB, slugs)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := LoadRunsDoc(ctx, st.DB, slugs, "u", "n")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Runs) != 1 || !slices.Equal(doc.Runs, wantRuns) || !slices.Equal(doc.Deferred, wantDeferred) || len(doc.Deferred) != 1 {
		t.Errorf("doc = %+v, want runs %+v and deferred %+v", doc, wantRuns, wantDeferred)
	}
	if doc.WorkspaceURL != "u" || doc.Night != "n" {
		t.Errorf("WorkspaceURL, Night = %q, %q, want u, n", doc.WorkspaceURL, doc.Night)
	}
}
