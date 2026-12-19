package mapreview

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Classification: io/filesystem (a real git clone of a bare origin). The regression surface is
// which catalog IDs the gate finds due: from the refs a change touched since the last review, or
// all of them without one; the cap on one run; and the remainder that a run hands to the next,
// read from the history as a scheduled.Record. Each test names the production change it guards.

// gate runs the gate of the job bound with params, failing the test on an error.
func gate(t *testing.T, env scheduled.Env, params map[string]any) scheduled.Verdict {
	t.Helper()
	v, err := bind(t, params).Gate(context.Background(), env)
	if err != nil {
		t.Fatalf("Gate: %v", err)
	}
	return v
}

// doneRow is a closed, done run row of the schedule whose record carries v.
func doneRow(id int64, v scheduled.Verdict) runs.Row {
	return runs.Row{ID: id, Schedule: Name, Trigger: runs.TriggerScheduled, Outcome: runs.Done,
		Verdict: scheduled.Record{Verdict: v}.Encode()}
}

func TestGateSkip(t *testing.T) {
	// Fails if a change outside every ref makes an item due, or if a path that only starts like
	// a ref directory ("internal/ab" against "internal/a") counts as under it.
	r := newRig(t)
	r.catalog(item("job:a", "internal/a"), item("job:b", "internal/b/b.go"))
	base := r.marker()
	r.change("README.md", "internal/ab/x.go")
	v := gate(t, r.env(), nil)
	if want := "no ref changed since " + base[:8]; v.Skip != want {
		t.Errorf("Skip = %q, want %q (verdict %+v)", v.Skip, want, v)
	}
}

func TestGateItems(t *testing.T) {
	// Fails if a changed file under a ref directory, or the ref file itself, does not make its
	// item due, if an untouched item is due anyway, or if the IDs are not sorted and counted.
	r := newRig(t)
	r.catalog(item("job:z", "internal/z"), item("job:b", "internal/b/b.go"), item("job:c", "internal/c"),
		blobItem("job:a", "https://github.com/o/r/blob/main/internal/a"))
	r.marker()
	r.change("internal/z/deep/x.go", "internal/b/b.go", "internal/a/a.go")
	v := gate(t, r.env(), nil)
	if v.Skip != "" || v.Mode != modeReview || v.Args != "job:a,job:b,job:z" || v.Score != 3 || v.Rest != "" {
		t.Errorf("verdict = %+v, want review of job:a,job:b,job:z", v)
	}
	if v.Head != r.head() || !strings.HasPrefix(v.RunID, "review-") {
		t.Errorf("Head = %q, RunID = %q; want origin/main %s and a run id", v.Head, v.RunID, r.head())
	}
}

func TestGateNoBase(t *testing.T) {
	// Fails if a repo that was never reviewed gets only the changed items, or an item without a
	// ref (planned work) is reviewed.
	r := newRig(t)
	r.catalog(item("job:b", "internal/b"), item("job:a", "internal/a"), planned("job:p"))
	v := gate(t, r.env(), nil)
	if v.Args != "job:a,job:b" || v.Score != 2 {
		t.Errorf("verdict = %+v, want every item with a ref", v)
	}
}

func TestGateNoRefAtAll(t *testing.T) {
	// Fails if a catalog without a single ref starts an empty run.
	r := newRig(t)
	r.catalog(planned("job:p"))
	if v := gate(t, r.env(), nil); v.Skip != "no catalog item has a ref" {
		t.Errorf("verdict = %+v, want a skip", v)
	}
}

// thirty is a catalog of 30 items, job:i00 to job:i29, each with its own ref.
func thirty() []string {
	var items []string
	for i := range 30 {
		items = append(items, item(fmt.Sprintf("job:i%02d", i), fmt.Sprintf("internal/i%02d", i)))
	}
	return items
}

func TestGateCaps(t *testing.T) {
	// Fails if the cap of max_items is not applied, if the remainder is dropped instead of going
	// into Rest, or if the split is not on the sorted IDs.
	r := newRig(t)
	r.catalog(thirty()...)
	v := gate(t, r.env(), nil)
	args, rest := strings.Split(v.Args, ","), strings.Split(v.Rest, ",")
	if len(args) != 20 || len(rest) != 10 || v.Score != 20 {
		t.Fatalf("Args %d, Rest %d, Score %d; want 20, 10, 20", len(args), len(rest), v.Score)
	}
	if args[0] != "job:i00" || args[19] != "job:i19" || rest[0] != "job:i20" || rest[9] != "job:i29" {
		t.Errorf("Args = %s, Rest = %s; want the sorted split at 20", v.Args, v.Rest)
	}
	if v := gate(t, r.env(), map[string]any{"max_items": int64(25)}); len(strings.Split(v.Rest, ",")) != 5 {
		t.Errorf("max_items 25: Rest = %q, want 5 IDs", v.Rest)
	}
}

func TestGateRestSurvivesNewBase(t *testing.T) {
	// Fails if the remainder of the last done run is read only while the base stays put: a run
	// that changed the catalog lands a new marker commit, and its remainder must still come in
	// the next run. Both with the head the last run measured and without one (an older record).
	for _, withHead := range []bool{true, false} {
		t.Run(fmt.Sprintf("head %v", withHead), func(t *testing.T) {
			r := newRig(t)
			r.catalog(item("job:a", "internal/a"), item("job:b", "internal/b"), item("job:c", "internal/c"))
			prev := scheduled.Verdict{Mode: modeReview, Args: "job:a", Rest: "job:b,job:c"}
			if withHead {
				prev.Head = r.head()
			}
			r.marker() // the PR of that run lands: a new base
			env := r.env()
			env.History = []runs.Row{doneRow(1, prev)}
			v := gate(t, env, nil)
			if v.Args != "job:b,job:c" || v.Rest != "" {
				t.Errorf("verdict = %+v, want the remainder job:b,job:c", v)
			}
		})
	}
}

func TestGateNoRepeat(t *testing.T) {
	// Fails if a run that changed nothing (no PR, so no marker) is repeated: the next gate
	// measures from the head the last done run saw, not from the older marker.
	r := newRig(t)
	r.catalog(item("job:a", "internal/a"))
	r.marker()
	r.change("internal/a/a.go")
	env := r.env()
	env.History = []runs.Row{doneRow(1, scheduled.Verdict{Mode: modeReview, Args: "job:a", Head: r.head()})}
	if v := gate(t, env, nil); !strings.HasPrefix(v.Skip, "no ref changed since "+r.head()[:8]) {
		t.Errorf("verdict = %+v, want a skip since the last review", v)
	}
	r.change("internal/a/b.go")
	if v := gate(t, env, nil); v.Args != "job:a" {
		t.Errorf("after a new change: verdict = %+v, want job:a", v)
	}
}

func TestGateRowShape(t *testing.T) {
	// Fails if the gate reads Row.Verdict as a bare scheduled.Verdict (it is a scheduled.Record:
	// the Rest would decode empty), or takes the remainder of an open, failed or other
	// schedule's row instead of the last done run of this schedule.
	r := newRig(t)
	r.catalog(item("job:a", "internal/a"), item("job:b", "internal/b"), item("job:c", "internal/c"), item("job:d", "internal/d"))
	head := r.head()
	env := r.env()
	failed := doneRow(3, scheduled.Verdict{Args: "job:x", Head: head})
	failed.Outcome = runs.Failed
	open := doneRow(4, scheduled.Verdict{Rest: "job:d", Head: head})
	open.Open, open.Outcome = true, ""
	other := doneRow(5, scheduled.Verdict{Rest: "job:c", Head: head})
	other.Schedule = "other"
	env.History = []runs.Row{doneRow(2, scheduled.Verdict{Rest: "job:b,job:gone", Head: head}), failed, open, other}
	v := gate(t, env, nil)
	if v.Args != "job:b" || v.Rest != "" {
		t.Errorf("verdict = %+v, want only job:b (job:gone is no longer in the catalog)", v)
	}
}

func TestGateUndecodableRow(t *testing.T) {
	// Fails if a row whose verdict does not decode stops the gate, or counts as the last done
	// run (its empty remainder would drop the one before it).
	r := newRig(t)
	r.catalog(item("job:a", "internal/a"), item("job:b", "internal/b"))
	env := r.env()
	bad := doneRow(2, scheduled.Verdict{})
	bad.Verdict = "{not json"
	env.History = []runs.Row{doneRow(1, scheduled.Verdict{Rest: "job:b", Head: r.head()}), bad}
	wantArgs(t, gate(t, env, nil), "job:b")
}

func TestGateMissingHeadFallsBack(t *testing.T) {
	// Fails if a head the history names but origin no longer has (a rewritten branch) stops the
	// gate for good instead of falling back to the marker.
	r := newRig(t)
	r.catalog(item("job:a", "internal/a"), item("job:b", "internal/b"))
	r.marker()
	r.change("internal/b/x.go")
	env := r.env()
	env.History = []runs.Row{doneRow(1, scheduled.Verdict{Head: strings.Repeat("ab", 20)})}
	wantArgs(t, gate(t, env, nil), "job:b")
}

func TestGateMarkerOfThisSchedule(t *testing.T) {
	// Fails if the marker grep matches the commit of another schedule whose name only starts
	// with this one ("map-review-extra").
	r := newRig(t)
	r.catalog(item("job:a", "internal/a"))
	r.marker()
	r.change("internal/a/x.go")
	r.commitMsg("chore: geplande run map-review-extra (20261201T0400)")
	if v := gate(t, r.env(), nil); v.Args != "job:a" {
		t.Errorf("verdict = %+v, want job:a: the marker of another schedule is no base", v)
	}
}

func TestGateUnbound(t *testing.T) {
	// Fails if the registered, unconfigured instance runs a gate.
	if _, err := New().Gate(context.Background(), scheduled.Env{Schedule: repoconfig.Schedule{Name: Name}}); err == nil {
		t.Error("want an error from the unbound job")
	}
}

// wantArgs fails the test unless v reviews exactly the IDs args.
func wantArgs(t *testing.T, v scheduled.Verdict, args string) {
	t.Helper()
	if v.Skip != "" || v.Args != args {
		t.Errorf("verdict = %+v, want a review of %s", v, args)
	}
}
