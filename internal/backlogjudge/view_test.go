package backlogjudge

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// Classification: io (SQLite). These tests fail if View shows what is gone from the backlog or
// from the open milestones, loses the slot state, or gives a null list when nothing is stored.

func planningOf(backlog []int, milestones []int) forge.Planning {
	p := forge.Planning{Milestones: []forge.MilestoneCount{}}
	for _, n := range backlog {
		p.Issues = append(p.Issues, forge.PlanIssue{Number: n})
	}
	for _, n := range milestones {
		p.Milestones = append(p.Milestones, forge.MilestoneCount{Milestone: forge.Milestone{Number: n}})
	}
	return p
}

func TestViewFilters(t *testing.T) {
	db := openDB(t)
	ctx := context.Background()
	res := Result{
		Groups: []Group{{Title: "g", Issues: []int{1, 2}, Reason: "r"}},
		Fits:   []Fit{{Issue: 1, Milestone: 7, Reason: "r"}, {Issue: 2, Milestone: 8, Reason: "r"}},
	}
	payload, err := json.Marshal(nonNil(res))
	if err != nil {
		t.Fatal(err)
	}
	c := mustTake(t, db, t0)
	if err := Release(ctx, db, c, t0, "", &Stored{Repo: repo, GeneratedAt: stamp(t0), Model: "m", Payload: payload}); err != nil {
		t.Fatal(err)
	}
	rep, err := View(ctx, db, repo, planningOf([]int{1}, []int{7}), t0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Suggestions.Groups) != 0 {
		t.Errorf("groups = %v, want none: issue 2 left the backlog", rep.Suggestions.Groups)
	}
	if len(rep.Suggestions.Fits) != 1 || rep.Suggestions.Fits[0].Milestone != 7 {
		t.Errorf("fits = %v, want only the fit to open milestone 7", rep.Suggestions.Fits)
	}
	if rep.Repo != repo || rep.GeneratedAt != stamp(t0) || rep.Running {
		t.Errorf("report = %+v", rep)
	}
}

func TestViewEmpty(t *testing.T) {
	rep, err := View(context.Background(), openDB(t), repo, planningOf(nil, nil), t0)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(rep)
	want := `{"repo":"o/r","generated_at":"","running":false,"last_error":"","suggestions":{"groups":[],"fits":[],"new_milestones":[],"obsolete":[]}}`
	if string(b) != want {
		t.Errorf("json = %s\nwant %s", b, want)
	}
}

func TestViewRunning(t *testing.T) {
	db := openDB(t)
	mustTake(t, db, t0)
	rep, err := View(context.Background(), db, repo, planningOf(nil, nil), t0)
	if err != nil || !rep.Running {
		t.Errorf("report = %+v, %v; want running", rep, err)
	}
}
