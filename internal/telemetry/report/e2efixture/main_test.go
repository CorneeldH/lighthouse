package main

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/brakefaults"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry/report"
)

// TestSeedFeedsTheTab checks that the seeded database gives what the e2e tests
// assert: a closed trajectory in the "with" group of plan_review under the
// correlation label, with a priced cost.
func TestSeedFeedsTheTab(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	var stderr bytes.Buffer
	if code := run([]string{path}, &stderr); code != 0 {
		t.Fatalf("run = %d, stderr %q", code, stderr.String())
	}

	ctx := context.Background()
	s, err := store.OpenReadOnly(ctx, path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	d, err := report.Load(ctx, s.DB, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(d.Trajectories) != 1 || !d.Trajectories[0].Closed {
		t.Fatalf("trajectories = %+v, want one closed", d.Trajectories)
	}

	r := report.Components(d, report.Filter{})
	var plan *report.Block
	for i := range r.Blocks {
		if r.Blocks[i].Name == "plan_review" {
			plan = &r.Blocks[i]
		}
	}
	if plan == nil {
		t.Fatal("no plan_review block")
	}
	if plan.Label != report.LabelCorrelation || plan.Reason != report.ReasonReviewCosts {
		t.Errorf("plan_review label %q reason %q", plan.Label, plan.Reason)
	}
	with := plan.Groups[0]
	if with.Name != report.PlaceWith || with.Reviews != 1 || with.Found.Value == nil || *with.Found.Value != 1 {
		t.Errorf("with group = %+v, want one review that found something", with)
	}
	if with.Cost.Value == nil || *with.Cost.Value != 1.25 || with.CostKind != "estimate" {
		t.Errorf("with cost = %+v %q, want 1.25 estimate", with.Cost, with.CostKind)
	}
}

// TestSeedFeedsTheController checks the Controller rows: a run in every stand, a parked and a queued
// one, no night, and one open brake fault that carries the SHA.
func TestSeedFeedsTheController(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	var stderr bytes.Buffer
	if code := run([]string{path}, &stderr); code != 0 {
		t.Fatalf("run = %d, stderr %q", code, stderr.String())
	}
	ctx := context.Background()
	s, err := store.OpenReadOnly(ctx, path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	views, deferred, _, err := dispatch.LoadView(ctx, s.DB, []string{ServeRepo})
	if err != nil {
		t.Fatalf("LoadView: %v", err)
	}
	checkRuns(t, views, deferred)

	faults, err := brakefaults.Visible(ctx, s.DB, 30*time.Minute, nil, time.Now())
	if err != nil || len(faults) != 1 || !strings.Contains(faults[0].Reason, SHA) {
		t.Errorf("faults = %+v, err %v, want one that names the SHA", faults, err)
	}
}

// checkRuns wants the open runs per stand (three of them progress runs on working, and the scheduled
// run among the not measured), one parked run, one queued start and the long title.
func checkRuns(t *testing.T, views []dispatch.RunView, deferred []dispatch.DeferredView) {
	t.Helper()
	stands := map[string]int{}
	for _, v := range views {
		stands[v.State+"/"+v.Stand]++
	}
	want := map[string]int{"open/working": 4, "open/waiting": 1, "open/done": 1, "open/": 2, "parked/": 1}
	for key, n := range want {
		if stands[key] != n {
			t.Errorf("runs %q = %d, want %d (all: %v)", key, stands[key], n, stands)
		}
	}
	if len(deferred) != 1 || deferred[0].Reason == "night" {
		t.Errorf("deferred = %+v, want one queued start", deferred)
	}
	if !slices.ContainsFunc(views, func(v dispatch.RunView) bool { return v.Title == LongTitle }) {
		t.Error("no run with the long title")
	}
}

func TestRunNeedsOneArgument(t *testing.T) {
	var stderr bytes.Buffer
	if code := run(nil, &stderr); code != 2 {
		t.Errorf("run() = %d, want 2", code)
	}
}

// TestSeedControllerCoversEveryRunState checks that the seed shows every state the Controller tab
// can draw: each stand, a parked run, each progress step, a scheduled run and a run without progress.
func TestSeedControllerCoversEveryRunState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	var stderr bytes.Buffer
	if code := run([]string{path}, &stderr); code != 0 {
		t.Fatalf("run = %d, stderr %q", code, stderr.String())
	}
	ctx := context.Background()
	s, err := store.OpenReadOnly(ctx, path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	views, _, _, err := dispatch.LoadView(ctx, s.DB, []string{ServeRepo})
	if err != nil {
		t.Fatalf("LoadView: %v", err)
	}

	has := func(what string, pred func(dispatch.RunView) bool) {
		t.Helper()
		if !slices.ContainsFunc(views, pred) {
			t.Errorf("no run with %s (all: %+v)", what, views)
		}
	}
	for _, stand := range []string{"working", "waiting", "done", ""} {
		has("stand "+stand, func(v dispatch.RunView) bool { return v.Stand == stand })
	}
	has("state parked", func(v dispatch.RunView) bool { return v.State == "parked" })
	for _, step := range []string{"build", "review", "final-review"} {
		has("step "+step, func(v dispatch.RunView) bool { return v.Step == step })
	}
	has("a schedule and no issue", func(v dispatch.RunView) bool { return v.Issue == 0 && v.Schedule != "" })
	has("no progress", func(v dispatch.RunView) bool { return v.Tasks == 0 })
}
