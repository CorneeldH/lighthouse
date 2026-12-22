package lane

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
)

// countingForge counts MergePR calls on top of any Forge.
type countingForge struct {
	forge.Forge
	merges atomic.Int32
}

func (c *countingForge) MergePR(ctx context.Context, n int, sha string) error {
	c.merges.Add(1)
	return c.Forge.MergePR(ctx, n, sha)
}

// laneBot is the login of the fake forge's token, so every item the lane creates in a test is
// authored by it; runEnv passes it as Env.BotLogin.
const laneBot = "lh-bot"

func newFake(t *testing.T) (*forgetest.Server, *countingForge) {
	t.Helper()
	srv := forgetest.New(t)
	srv.Login = laneBot
	c := forge.New("o/r", "secret-token")
	c.BaseURL = srv.URL()
	return srv, &countingForge{Forge: c}
}

// keyMarker is the substring that finds every item of key, whatever its kind or target.
func keyMarker(key string) string { return markerPrefix + escape(key) + " " }

func content(key string, kind ItemKind, target string) ItemContent {
	body := Marker(key, kind, target) + "\n\nbody"
	if kind == KindPR {
		body = "No issue: automatisch.\n\n" + body
	}
	return ItemContent{Title: "pin " + key + " " + target, Body: body, Branch: "pins/" + key, Base: "main"}
}

// run is one lane run for key: find, decide, apply.
func run(t *testing.T, a Applier, key string, out Outcome, c ItemContent) error {
	t.Helper()
	found, err := a.F.FindByMarker(context.Background(), keyMarker(key))
	if err != nil {
		t.Fatal(err)
	}
	return a.Apply(context.Background(), key, Decide(key, out, found), c)
}

func find(t *testing.T, a Applier, key string) []forge.Item {
	t.Helper()
	items, err := a.F.FindByMarker(context.Background(), keyMarker(key))
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// titleForge records UpdatePRTitle calls and can fail CloseIssue.
type titleForge struct {
	forge.Forge
	titles     []string
	failTitle  bool
	failClose  bool
	closeCalls []string
}

func (f *titleForge) UpdatePRTitle(ctx context.Context, n int, title string) error {
	f.titles = append(f.titles, title)
	if f.failTitle {
		return errors.New("title failed")
	}
	return f.Forge.UpdatePRTitle(ctx, n, title)
}

func (f *titleForge) CloseIssue(ctx context.Context, n int, comment string) error {
	f.closeCalls = append(f.closeCalls, comment)
	if f.failClose {
		return errors.New("close failed")
	}
	return f.Forge.CloseIssue(ctx, n, comment)
}

func TestApplyCloseNamesTheNewItem(t *testing.T) {
	srv, f := newFake(t)
	tf := &titleForge{Forge: f}
	a := Applier{F: tf}
	if err := run(t, a, testKey, Outcome{Kind: KindBehind, Target: "1", Measurable: true}, content(testKey, KindBehind, "1")); err != nil {
		t.Fatal(err)
	}
	out := Outcome{Kind: KindPR, Target: "2", Measurable: true}
	if err := run(t, a, testKey, out, content(testKey, KindPR, "2")); err != nil {
		t.Fatal(err)
	}
	if len(tf.closeCalls) != 1 || !strings.Contains(tf.closeCalls[0], "Opgevolgd door #"+fmt.Sprint(srv.Pulls[0]["number"])+".") {
		t.Fatalf("close comments = %q, want one naming the new PR", tf.closeCalls)
	}

	// A failing Create closes nothing and names the pin.
	srv2, f2 := newFake(t)
	tf2 := &titleForge{Forge: f2}
	a2 := Applier{F: tf2}
	if err := run(t, a2, testKey, Outcome{Kind: KindBehind, Target: "1", Measurable: true}, content(testKey, KindBehind, "1")); err != nil {
		t.Fatal(err)
	}
	srv2.Fail = map[string]int{"POST /repos/o/r/pulls": 500}
	err := run(t, a2, testKey, out, content(testKey, KindPR, "2"))
	if err == nil || !strings.Contains(err.Error(), testKey) {
		t.Fatalf("err = %v, want one naming the pin", err)
	}
	if len(tf2.closeCalls) != 0 {
		t.Errorf("CloseIssue called %d times after a failed Create", len(tf2.closeCalls))
	}
}

func TestApplyRecoversWhenCloseFailedEarlier(t *testing.T) {
	srv, f := newFake(t)
	tf := &titleForge{Forge: f}
	a := Applier{F: tf}
	if err := run(t, a, testKey, Outcome{Kind: KindBehind, Target: "1", Measurable: true}, content(testKey, KindBehind, "1")); err != nil {
		t.Fatal(err)
	}
	out := Outcome{Kind: KindPR, Target: "2", Measurable: true}
	tf.failClose = true
	err := run(t, a, testKey, out, content(testKey, KindPR, "2"))
	if err == nil || !strings.Contains(err.Error(), testKey) {
		t.Fatalf("err = %v, want the close failure naming the pin", err)
	}
	tf.failClose = false
	tf.closeCalls = nil
	if err := run(t, a, testKey, out, content(testKey, KindPR, "2")); err != nil {
		t.Fatal(err)
	}
	if len(srv.Pulls) != 1 {
		t.Errorf("pulls = %d, want 1: no second PR", len(srv.Pulls))
	}
	if len(tf.closeCalls) != 1 || !strings.Contains(tf.closeCalls[0], fmt.Sprintf("#%v", srv.Pulls[0]["number"])) {
		t.Fatalf("close comments = %q, want the issue closed with a reference to the PR", tf.closeCalls)
	}
	for _, it := range find(t, a, testKey) {
		if !it.IsPR && it.State != "closed" {
			t.Errorf("issue #%d still %s", it.Number, it.State)
		}
	}
}

func TestApplyUpdatesPRTitle(t *testing.T) {
	_, f := newFake(t)
	tf := &titleForge{Forge: f}
	a := Applier{F: tf}
	out := Outcome{Kind: KindPR, Target: "1", Measurable: true}
	if err := run(t, a, testKey, out, content(testKey, KindPR, "1")); err != nil {
		t.Fatal(err)
	}
	out.Target = "2"
	c := content(testKey, KindPR, "2")
	if err := run(t, a, testKey, out, c); err != nil {
		t.Fatal(err)
	}
	if len(tf.titles) != 1 || tf.titles[0] != c.Title {
		t.Fatalf("UpdatePRTitle calls = %q, want one with %q", tf.titles, c.Title)
	}
	if got := find(t, a, testKey)[0]; got.Title != c.Title || !strings.Contains(got.Body, "2") {
		t.Errorf("item = %+v, want new title and body", got)
	}
	// Same title: only the body is written.
	tf.titles = nil
	items := find(t, a, testKey)
	if err := a.Apply(context.Background(), testKey, []Action{{Op: Update, Item: items[0], Kind: KindPR, Target: "2"}}, c); err != nil {
		t.Fatal(err)
	}
	if len(tf.titles) != 0 {
		t.Errorf("UpdatePRTitle called for an equal title: %q", tf.titles)
	}
}

func TestApplyFailedTitleLeavesBodyForRetry(t *testing.T) {
	_, f := newFake(t)
	tf := &titleForge{Forge: f}
	a := Applier{F: tf}
	if err := run(t, a, testKey, Outcome{Kind: KindPR, Target: "1", Measurable: true}, content(testKey, KindPR, "1")); err != nil {
		t.Fatal(err)
	}
	old := find(t, a, testKey)[0]
	tf.failTitle = true
	out := Outcome{Kind: KindPR, Target: "2", Measurable: true}
	if err := run(t, a, testKey, out, content(testKey, KindPR, "2")); err == nil {
		t.Fatal("want the title failure reported")
	}
	// The marker still names the old target, so the next run plans the Update again.
	if got := find(t, a, testKey)[0]; got.Body != old.Body {
		t.Errorf("body written after a failed title:\n%s", got.Body)
	}
	tf.failTitle = false
	if err := run(t, a, testKey, out, content(testKey, KindPR, "2")); err != nil {
		t.Fatal(err)
	}
	if got := find(t, a, testKey)[0]; got.Title != content(testKey, KindPR, "2").Title {
		t.Errorf("title = %q after the retry", got.Title)
	}
}

func TestApply_twoRunsOneIssue(t *testing.T) {
	_, f := newFake(t)
	a := Applier{F: f}
	out := Outcome{Kind: KindBehind, Target: "1.1", Measurable: true}
	for i := 0; i < 2; i++ {
		if err := run(t, a, testKey, out, content(testKey, KindBehind, "1.1")); err != nil {
			t.Fatal(err)
		}
	}
	if items := find(t, a, testKey); len(items) != 1 {
		t.Fatalf("after two identical runs: %d items, want 1", len(items))
	}

	out.Target = "1.2"
	if err := run(t, a, testKey, out, content(testKey, KindBehind, "1.2")); err != nil {
		t.Fatal(err)
	}
	items := find(t, a, testKey)
	if len(items) != 1 {
		t.Fatalf("after a newer release: %d items, want 1 (no second issue)", len(items))
	}
	if _, _, target, _ := ParseMarker(items[0].Body); target != "1.2" || items[0].State != "open" {
		t.Errorf("item = %+v, want open with target 1.2", items[0])
	}
}

func TestApply_closeWritesLaneMarkerInBody(t *testing.T) {
	_, f := newFake(t)
	a := Applier{F: f}
	if err := run(t, a, testKey, errOut, content(testKey, KindError, "boom")); err != nil {
		t.Fatal(err)
	}
	// The pin is measurable again: the error issue is closed by the lane.
	cur := Outcome{Measurable: true}
	if err := run(t, a, testKey, cur, ItemContent{}); err != nil {
		t.Fatal(err)
	}
	items := find(t, a, testKey)
	if len(items) != 1 || items[0].State != "closed" {
		t.Fatalf("items = %+v, want one closed", items)
	}
	if !strings.Contains(items[0].Body, LaneClosedMarker) {
		t.Errorf("body %q lacks the lane marker", items[0].Body)
	}
	if !strings.Contains(items[0].Body, Marker(testKey, KindError, "boom")) {
		t.Errorf("body %q lost the pin marker", items[0].Body)
	}
	// Decide must now see the lane closure: a second run does nothing.
	if err := run(t, a, testKey, cur, ItemContent{}); err != nil {
		t.Fatal(err)
	}
	if len(find(t, a, testKey)) != 1 {
		t.Error("a second run changed the items")
	}
}

func TestApply_prConflictPrCycleViaFindByMarker(t *testing.T) {
	_, f := newFake(t)
	a := Applier{F: f}
	const x = "abc123"
	step := func(kind ItemKind) {
		t.Helper()
		out := Outcome{Kind: kind, Target: x, Measurable: true}
		if err := run(t, a, testKey, out, content(testKey, kind, x)); err != nil {
			t.Fatal(err)
		}
	}
	open := func() (kinds []ItemKind, prs int) {
		for _, it := range find(t, a, testKey) {
			if it.State != "open" {
				continue
			}
			_, k, _, _ := ParseMarker(it.Body)
			kinds = append(kinds, k)
			if it.IsPR {
				prs++
			}
		}
		return
	}
	step(KindPR)
	if k, prs := open(); len(k) != 1 || k[0] != KindPR || prs != 1 {
		t.Fatalf("after pr: open %v prs %d", k, prs)
	}
	step(KindConflict)
	if k, prs := open(); len(k) != 1 || k[0] != KindConflict || prs != 0 {
		t.Fatalf("after conflict: open %v prs %d, want one conflict issue and the PR closed", k, prs)
	}
	step(KindPR)
	k, prs := open()
	if len(k) != 1 || k[0] != KindPR || prs != 1 {
		t.Fatalf("after second pr: open %v prs %d, want the PR created again", k, prs)
	}
	var lane int
	for _, it := range find(t, a, testKey) {
		if it.State == "closed" && strings.Contains(it.Body, LaneClosedMarker) {
			lane++
		}
	}
	if lane != 2 {
		t.Errorf("lane-closed items = %d, want 2 (first PR, conflict issue)", lane)
	}
}

func TestApply_failureForOnePinContinuesWithNext(t *testing.T) {
	srv, f := newFake(t)
	srv.FailFirst = map[string]int{"POST /repos/o/r/issues": 500}
	a := Applier{F: f}
	const keyA, keyB = "core/skills/a", "core/skills/b"
	out := Outcome{Kind: KindBehind, Target: "1", Measurable: true}

	errA := run(t, a, keyA, out, content(keyA, KindBehind, "1"))
	errB := run(t, a, keyB, out, content(keyB, KindBehind, "1"))
	if errA == nil || !strings.Contains(errA.Error(), keyA) {
		t.Errorf("error for A = %v, want one naming %s", errA, keyA)
	}
	if errB != nil {
		t.Errorf("error for B = %v", errB)
	}
	if len(find(t, a, keyA)) != 0 || len(find(t, a, keyB)) != 1 {
		t.Error("want no issue for A and one for B")
	}
}

func TestApply_failedActionDoesNotSkipTheRestOfOnePin(t *testing.T) {
	srv, f := newFake(t)
	a := Applier{F: f}
	if err := run(t, a, testKey, Outcome{Kind: KindPR, Target: "x", Measurable: true}, content(testKey, KindPR, "x")); err != nil {
		t.Fatal(err)
	}
	// Closing the PR fails; the new conflict issue must still be created, and the error returned.
	for n := range srv.Issues {
		srv.Fail = map[string]int{fmt.Sprintf("PATCH /repos/o/r/pulls/%d", n): 500}
	}
	err := run(t, a, testKey, Outcome{Kind: KindConflict, Target: "x", Measurable: true}, content(testKey, KindConflict, "x"))
	if err == nil {
		t.Fatal("want the close failure reported")
	}
	var conflicts int
	for _, it := range find(t, a, testKey) {
		if _, k, _, _ := ParseMarker(it.Body); k == KindConflict {
			conflicts++
		}
	}
	if conflicts != 1 {
		t.Errorf("conflict issues = %d, want 1 despite the failed close", conflicts)
	}
	for _, it := range find(t, a, testKey) {
		if it.IsPR && it.State != "open" {
			t.Error("the PR was closed although its body write failed")
		}
	}
}

func TestApply_neverCallsMergePR(t *testing.T) {
	_, f := newFake(t)
	a := Applier{F: f}
	steps := []Outcome{
		{Kind: KindPR, Target: "a", Measurable: true},
		{Kind: KindPR, Target: "b", Measurable: true},
		{Kind: KindConflict, Target: "b", Measurable: true},
		{Kind: KindPR, Target: "b", Measurable: true},
		errOut,
		{Measurable: true},
	}
	for _, out := range steps {
		kind := out.Kind
		if !out.Measurable {
			kind = KindError
		}
		if err := run(t, a, testKey, out, content(testKey, kind, out.Target)); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.merges.Load(); n != 0 {
		t.Errorf("MergePR called %d times, want 0", n)
	}
}

func TestApply_laneItemsHaveNoMilestoneNoBoardNoCloses(t *testing.T) {
	srv, f := newFake(t)
	a := Applier{F: f}
	if err := run(t, a, testKey, Outcome{Kind: KindPR, Target: "x", Measurable: true}, content(testKey, KindPR, "x")); err != nil {
		t.Fatal(err)
	}
	if err := run(t, a, "core/skills/y", Outcome{Kind: KindBehind, Target: "1", Measurable: true}, content("core/skills/y", KindBehind, "1")); err != nil {
		t.Fatal(err)
	}
	if len(srv.Pulls) != 1 || srv.Pulls[0]["draft"] != true {
		t.Fatalf("pulls = %+v, want one draft", srv.Pulls)
	}
	if head := srv.Pulls[0]["head"].(map[string]any)["ref"]; head != "pins/"+testKey {
		t.Errorf("head = %v", head)
	}
	if body, _ := srv.Pulls[0]["body"].(string); !strings.HasPrefix(body, "No issue:") {
		t.Errorf("PR body %q does not start with No issue:", body)
	}
	for n, it := range srv.Issues {
		if it["milestone"] != nil {
			t.Errorf("item %d has a milestone", n)
		}
		if body, _ := it["body"].(string); strings.Contains(strings.ToLower(body), "closes #") {
			t.Errorf("item %d body has a closing keyword", n)
		}
	}
	for _, p := range srv.Posts {
		if strings.Contains(p.Path, "projects") || strings.Contains(p.Path, "milestone") {
			t.Errorf("unexpected board/milestone request %s", p.Path)
		}
	}
	if srv.Count("/graphql") != 0 {
		t.Error("the lane used GraphQL, which only the board needs")
	}
}

// bodyFailForge fails every body write, so a close that writes the marker first cannot proceed.
type bodyFailForge struct{ forge.Forge }

func (bodyFailForge) UpdateIssueBody(context.Context, int, string) error {
	return errors.New("body write failed")
}
func (bodyFailForge) UpdatePRBody(context.Context, int, string) error {
	return errors.New("body write failed")
}

func TestApply_closeLeavesItemOpenWhenMarkerWriteFails(t *testing.T) {
	for kind, next := range map[ItemKind]ItemKind{KindPR: KindConflict, KindBehind: KindPR} {
		t.Run(string(kind), func(t *testing.T) {
			_, f := newFake(t)
			a := Applier{F: f}
			if err := run(t, a, testKey, Outcome{Kind: kind, Target: "x", Measurable: true}, content(testKey, kind, "x")); err != nil {
				t.Fatal(err)
			}
			broken := Applier{F: bodyFailForge{f}}
			err := run(t, broken, testKey, Outcome{Kind: next, Target: "x", Measurable: true}, content(testKey, next, "x"))
			if err == nil {
				t.Fatal("want the failed marker write reported")
			}
			for _, it := range find(t, a, testKey) {
				if _, k, _, _ := ParseMarker(it.Body); k == kind && it.State != "open" {
					t.Errorf("%s item closed without the lane marker in its body", kind)
				}
			}
		})
	}
}

func TestApply_closeKeepsOneLaneMarker(t *testing.T) {
	_, f := newFake(t)
	a := Applier{F: f}
	if err := run(t, a, testKey, errOut, content(testKey, KindError, "e")); err != nil {
		t.Fatal(err)
	}
	items := find(t, a, testKey)
	items[0].Body += "\n" + LaneClosedMarker
	if err := a.Apply(context.Background(), testKey, []Action{{Op: CloseByLane, Item: items[0]}}, ItemContent{}); err != nil {
		t.Fatal(err)
	}
	got := find(t, a, testKey)[0].Body
	if n := strings.Count(got, LaneClosedMarker); n != 1 {
		t.Errorf("lane marker count = %d, want 1", n)
	}
}

func TestApply_refusesBodyWithoutPinMarker(t *testing.T) {
	_, f := newFake(t)
	a := Applier{F: f}
	if err := run(t, a, testKey, errOut, content(testKey, KindError, "e")); err != nil {
		t.Fatal(err)
	}
	item := find(t, a, testKey)[0]
	cases := map[string]Action{
		"update": {Op: Update, Item: item, Kind: KindError, Target: "e2"},
		"create": {Op: Create, Kind: KindBehind, Target: "1"},
	}
	for name, act := range cases {
		for _, body := range []string{"no marker here", Marker("other/key", KindError, "e")} {
			err := a.Apply(context.Background(), testKey, []Action{act}, ItemContent{Title: "t", Body: body})
			if err == nil {
				t.Errorf("%s with body %q: want an error", name, body)
			}
		}
	}
	if got := find(t, a, testKey); len(got) != 1 || !strings.Contains(got[0].Body, Marker(testKey, KindError, "e")) {
		t.Errorf("items = %+v, want the original untouched", got)
	}
}

// editForge counts the issue writes Applier.update chooses between.
type editForge struct {
	forge.Forge
	edits, bodies int
}

func (f *editForge) EditIssue(ctx context.Context, n int, e forge.IssueEdit) (forge.Issue, error) {
	f.edits++
	return f.Forge.EditIssue(ctx, n, e)
}

func (f *editForge) UpdateIssueBody(ctx context.Context, n int, body string) error {
	f.bodies++
	return f.Forge.UpdateIssueBody(ctx, n, body)
}

// Fails when a check issue keeps a stale title after an Update, or when an issue of another kind
// (behind, conflict, error) gets its title reset: those only ever had their body rewritten.
func TestApply_updateIssueTitleOnlyForCheck(t *testing.T) {
	for _, kind := range []ItemKind{KindCheck, KindBehind, KindConflict, KindError} {
		t.Run(string(kind), func(t *testing.T) { wantTitleUpdate(t, kind) })
	}
}

// wantTitleUpdate updates an issue of kind with a new title and body, and checks which write
// Applier.update chose.
func wantTitleUpdate(t *testing.T, kind ItemKind) {
	_, f := newFake(t)
	ef := &editForge{Forge: f}
	a := Applier{F: ef}
	ctx := context.Background()
	old, item := createTitled(t, a, kind)
	c := ItemContent{Title: "new title", Body: titledBody(kind, "2")}
	if err := a.Apply(ctx, testKey, []Action{{Op: Update, Item: item, Kind: kind, Target: "2"}}, c); err != nil {
		t.Fatal(err)
	}
	want := map[bool]struct {
		edits, bodies int
		title         string
	}{true: {1, 0, c.Title}, false: {0, 1, old.Title}}[kind == KindCheck]
	if ef.edits != want.edits || ef.bodies != want.bodies {
		t.Errorf("EditIssue %d, UpdateIssueBody %d; want %d and %d", ef.edits, ef.bodies, want.edits, want.bodies)
	}
	got, err := f.Issue(ctx, item.Number)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != want.title || got.Body != c.Body {
		t.Errorf("issue title %q body %q, want title %q and the new body", got.Title, got.Body, want.title)
	}
}

// titledBody is a body of kind for target, with the marker that kind carries.
func titledBody(kind ItemKind, target string) string {
	if kind == KindCheck {
		return CheckMarker(testKey, "0", target) + "\n\nbody " + target
	}
	return Marker(testKey, kind, target) + "\n\nbody " + target
}

// createTitled creates an issue of kind titled "old title" and returns its content and item.
func createTitled(t *testing.T, a Applier, kind ItemKind) (ItemContent, forge.Item) {
	t.Helper()
	old := ItemContent{Title: "old title", Body: titledBody(kind, "1")}
	if _, err := a.ApplyCreated(context.Background(), testKey, []Action{{Op: Create, Kind: kind, Target: "1"}}, old); err != nil {
		t.Fatal(err)
	}
	if kind == KindCheck {
		return old, findCheckItems(t, a, testKey)[0]
	}
	return old, find(t, a, testKey)[0]
}

func findCheckItems(t *testing.T, a Applier, key string) []forge.Item {
	t.Helper()
	items, err := a.F.FindByMarker(context.Background(), checkFindPrefix(key))
	if err != nil || len(items) != 1 {
		t.Fatalf("check items %+v, %v; want one", items, err)
	}
	return items
}

func TestApply_updateIssueSameTitleOnlyBody(t *testing.T) {
	_, f := newFake(t)
	ef := &editForge{Forge: f}
	a := Applier{F: ef}
	c := content(testKey, KindBehind, "1")
	if err := run(t, a, testKey, Outcome{Kind: KindBehind, Target: "1", Measurable: true}, c); err != nil {
		t.Fatal(err)
	}
	item := find(t, a, testKey)[0]
	if err := a.Apply(context.Background(), testKey, []Action{{Op: Update, Item: item, Kind: KindBehind, Target: "1"}}, c); err != nil {
		t.Fatal(err)
	}
	if ef.edits != 0 || ef.bodies != 1 {
		t.Errorf("EditIssue %d, UpdateIssueBody %d; want 0 and 1", ef.edits, ef.bodies)
	}
}

func TestApplyCreated_returnsItem(t *testing.T) {
	_, f := newFake(t)
	a := Applier{F: f}
	ctx := context.Background()
	it, err := a.ApplyCreated(ctx, testKey, []Action{{Op: Create, Kind: KindPR, Target: "2"}}, content(testKey, KindPR, "2"))
	if err != nil || it == nil || it.Number == 0 || !it.IsPR {
		t.Fatalf("ApplyCreated = %+v, %v; want a PR item", it, err)
	}
	it, err = a.ApplyCreated(ctx, testKey, []Action{{Op: Create, Kind: KindBehind, Target: "2"}}, content(testKey, KindBehind, "2"))
	if err != nil || it == nil || it.IsPR {
		t.Fatalf("ApplyCreated = %+v, %v; want an issue item", it, err)
	}
	it, err = a.ApplyCreated(ctx, testKey, nil, ItemContent{})
	if err != nil || it != nil {
		t.Fatalf("ApplyCreated without Create = %+v, %v; want nil", it, err)
	}
}

func TestApply_acceptsCheckMarker(t *testing.T) {
	_, f := newFake(t)
	a := Applier{F: f}
	c := ItemContent{Title: "check", Body: CheckMarker(testKey, "1", "2") + "\n\nbody"}
	it, err := a.ApplyCreated(context.Background(), testKey, []Action{{Op: Create, Kind: KindCheck, Target: "2"}}, c)
	if err != nil || it == nil || it.IsPR {
		t.Fatalf("ApplyCreated = %+v, %v; want a check issue", it, err)
	}
	bad := ItemContent{Title: "check", Body: CheckMarker("other/key", "1", "2")}
	if _, err := a.ApplyCreated(context.Background(), testKey, []Action{{Op: Create, Kind: KindCheck, Target: "2"}}, bad); err == nil {
		t.Error("a check marker of another key was accepted")
	}
}
