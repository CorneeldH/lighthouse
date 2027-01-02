package dispatch

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const orderClose12 = "close::fixpr:12:abc123:order"

// behind marks PR #12 as touching the ordered paths while the default branch has gained one the
// branch lacks.
func behind(in *Input) {
	pr12(in).OrderTouch = true
	pr12(in).OrderBehind = []string{"internal/store/migrations/0043_question_scores.sql"}
}

// A green PR that touches an ordered path while the default branch gained one the branch lacks
// does not merge, however green: it gets a fix-pr start that names the cause (#1242).
func TestOrderBehindStartsFixRunWithCause(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	behind(&in)
	got := Decide(in)
	want := []string{orderClose12, "start:reason_pr_order:internal/store/migrations/0043_question_scores.sql"}
	if s := summary(got); !reflect.DeepEqual(s, want) {
		t.Fatalf("summary = %q, want %q", s, want)
	}
	for _, a := range got {
		if a.Kind == KindStart && (a.TriggerKey != "fixpr:12:abc123:order" || a.Command != "/lighthouse-fix-pr 12") {
			t.Errorf("start = %+v, want the fix-pr start of PR 12 with the order key", a)
		}
	}
}

// The order cause is no fix-pr round: three earlier fix-pr runs do not stop it, and its own runs
// do not count towards the ceiling of the other causes.
func TestOrderBehindIsNotCountedTowardsCeiling(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	behind(&in)
	ceiling(&in)
	want := []string{orderClose12, "start:reason_pr_order:internal/store/migrations/0043_question_scores.sql"}
	if s := summary(Decide(in)); !reflect.DeepEqual(s, want) {
		t.Fatalf("with 3 earlier fix-pr runs: summary = %q, want %q", s, want)
	}

	in = loadInput(t, "settle-green-pr-done")
	conflict(&in)
	addRows(&in, fixRows("fixpr:12:s1:order", "fixpr:12:s2:order", "fixpr:12:s3:order", "fixpr:12:s4:order")...)
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{fixClose12, "start:reason_pr_conflict:"}) {
		t.Fatalf("a conflict after 4 order runs: summary = %q, want a fix-pr start", s)
	}
}

// An order run on this head that already ran hands the issue back with the cause.
func TestOrderBehindSpentKeyReturns(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	behind(&in)
	addRows(&in, fixRows("fixpr:12:abc123:order")...)
	want := []string{"return:reason_pr_order:internal/store/migrations/0043_question_scores.sql"}
	if s := summary(Decide(in)); !reflect.DeepEqual(s, want) {
		t.Fatalf("summary = %q, want %q", s, want)
	}
}

// A PR the tick could not measure (COULD NOT CHECK) is not merged and gets no fix run.
func TestOrderUnknownHoldsMerge(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	pr12(&in).OrderUnknown = true
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{}) {
		t.Fatalf("summary = %q, want no action", s)
	}
}

// A PR that touches ordered paths and is not behind merges as before.
func TestOrderTouchingButCurrentMerges(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	pr12(&in).OrderTouch = true
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{"merge::"}) {
		t.Fatalf("summary = %q, want merge", s)
	}
}

// secondOrderRun adds a second Done run with a green own PR #13 on issue 8 to the base input.
func secondOrderRun(t *testing.T, in *Input) {
	t.Helper()
	var it Item
	raw, err := json.Marshal(*item7(in))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &it); err != nil {
		t.Fatal(err)
	}
	row := *row5(in)
	row.ID, row.Issue, row.Branch, row.TriggerKey = 6, 8, "issue-8-tweede", "start:8"
	it.Issue, it.ItemID = 8, "I8"
	it.PRs[0].Number, it.PRs[0].HeadRef, it.PRs[0].HeadSHA = 13, row.Branch, "def456"
	it.PRs[0].URL = "https://github.com/o/r/pull/13"
	it.PRs[0].OrderTouch = true
	for i := range it.Comments {
		it.Comments[i].Body = strings.ReplaceAll(it.Comments[i].Body, "issue-7-bouw-de-keten", row.Branch)
	}
	repo := &in.Repos[0]
	repo.Snapshot.Items = append(repo.Snapshot.Items, it)
	repo.History = append(repo.History, row)
	repo.Stands[6] = workplace.Done
	for _, o := range repo.Snapshot.OpenRuns {
		if o.ID == 5 {
			o.ID = 6
			repo.Snapshot.OpenRuns = append(repo.Snapshot.OpenRuns, o)
			break
		}
	}
}

// Two green PRs that touch ordered paths in the same tick do not both merge: the second waits, its
// run stays open, and the next tick finds it behind.
func TestOrderTwoTouchingPRsMergeOnlyOne(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	pr12(&in).OrderTouch = true
	secondOrderRun(t, &in)
	merges := 0
	for _, a := range Decide(in) {
		if a.Kind == KindMerge {
			merges++
		}
	}
	if merges != 1 {
		t.Fatalf("merges = %d, want 1", merges)
	}

	// Without the paths a second PR still merges: no extra hold for PRs that touch none.
	in = loadInput(t, "settle-green-pr-done")
	secondOrderRun(t, &in)
	in.Repos[0].Snapshot.Items[1].PRs[0].OrderTouch = false
	merges = 0
	for _, a := range Decide(in) {
		if a.Kind == KindMerge {
			merges++
		}
	}
	if merges != 2 {
		t.Fatalf("merges of PRs outside the ordered paths = %d, want 2", merges)
	}
}

// A merge pusher that is still open for a PR on the ordered paths claims the tick: another such PR
// does not merge until it landed (the pusher runs as a process of its own).
func TestOrderOpenMergePusherHoldsOtherPR(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	secondOrderRun(t, &in)
	pr12(&in).OrderTouch = true
	row := *row5(&in)
	row.ID, row.Issue, row.Command, row.TriggerKey, row.Open = 9, 8, cmdPush, "merge:13:def456", true
	in.Repos[0].History = append(in.Repos[0].History, row)
	for _, a := range Decide(in) {
		if a.Kind == KindMerge && a.PR == 12 {
			t.Fatalf("PR #12 merges next to an open merge pusher of PR #13: %+v", a)
		}
	}
}

// A scheduled merge shares the claim of the tick, and waits while its PR is behind.
func TestOrderScheduledMergeWaitsWhenBehind(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	behind(&in)
	c := scheduledCtx{runCtx: runCtx{orderClaim: new(int)}}
	if c.orderClaimed(*pr12(&in)) {
		t.Fatal("a scheduled PR that is behind must not merge")
	}
	pr := *pr12(&in)
	pr.OrderBehind = nil
	if !c.orderClaimed(pr) {
		t.Fatal("a scheduled PR that touches but is current merges")
	}
	other := pr
	other.Number = 99
	if c.orderClaimed(other) {
		t.Fatal("a second PR on the ordered paths in the same tick must wait")
	}
}
