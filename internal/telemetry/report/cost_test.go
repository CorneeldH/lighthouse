package report

import (
	"context"
	"testing"
)

// TrajectoryCost agrees with the Cost of Load: the usage of the runs and sessions of the one
// trajectory, nil without usage or with an unpriced row, and nothing of another trajectory.
func TestTrajectoryCost(t *testing.T) {
	db, f := newFixture(t)
	unpriced := f.addTrajectory("o/r", 1)
	r := f.addRun(unpriced, "standard", at(0), at(10))
	f.addUsage(ofRun(r), "opus", 100, fp(2.5), "estimate")
	s := f.addSession(unpriced, "claude-code", "standard", at(0), at(10))
	f.addUsage(ofSession(s), "sonnet", 100, nil, "")

	priced := f.addTrajectory("o/r", 2)
	r2 := f.addRun(priced, "standard", at(0), at(10))
	f.addUsage(ofRun(r2), "opus", 100, fp(1.5), "estimate")
	s2 := f.addSession(priced, "claude-code", "standard", at(0), at(10))
	f.addUsage(ofSession(s2), "sonnet", 100, fp(1), "actual")

	none := f.addTrajectory("o/r", 3)

	ctx := context.Background()
	for _, tc := range []struct {
		name string
		tid  int64
		want *float64
	}{{"unpriced", unpriced, nil}, {"priced", priced, fp(2.5)}, {"no usage", none, nil}} {
		got, err := TrajectoryCost(ctx, db, tc.tid)
		if err != nil {
			t.Fatalf("%s: TrajectoryCost: %v", tc.name, err)
		}
		if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
			t.Errorf("%s: cost = %v; want %v", tc.name, costOf(got), costOf(tc.want))
		}
	}
}

func costOf(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}
