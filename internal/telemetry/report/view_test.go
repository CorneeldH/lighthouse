package report

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// fakeSource returns zero values (nil slices, nil ByCause) unless set.
type fakeSource struct {
	diffs    []telemetry.SourceDiff
	sessions int
	first    *time.Time
	rows     []ListRow
	detail   Detail
	found    bool
	err      error
}

func (f fakeSource) Components(context.Context, Filter) (ComponentsReport, error) {
	return ComponentsReport{}, f.err
}
func (f fakeSource) Timeline(context.Context, Filter) (TimelineReport, error) {
	return TimelineReport{}, f.err
}
func (f fakeSource) Trajectories(context.Context, Filter) ([]ListRow, error) { return f.rows, f.err }
func (f fakeSource) Detail(context.Context, int64) (Detail, bool, error) {
	return f.detail, f.found, f.err
}
func (f fakeSource) Coverage(context.Context, string) (CoverageReport, error) {
	return CoverageReport{}, f.err
}

func (f fakeSource) Compare(context.Context, string) ([]telemetry.SourceDiff, int, *time.Time, error) {
	return f.diffs, f.sessions, f.first, f.err
}

func (f fakeSource) Machines(context.Context) ([]MachineSeen, error) { return nil, f.err }

func noNull(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "null") {
		t.Fatalf("JSON has null: %s", b)
	}
	return string(b)
}

func TestComponentsViewNormalisesNil(t *testing.T) {
	rep, err := ComponentsView(context.Background(), fakeSource{}, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	o := rep.Options
	for name, isNil := range map[string]bool{
		"Blocks": rep.Blocks == nil, "Repos": o.Repos == nil, "Routes": o.Routes == nil,
		"Sizes": o.Sizes == nil, "PRSizes": o.PRSizes == nil, "Areas": o.Areas == nil,
		"Models": o.Models == nil, "Harnesses": o.Harnesses == nil,
	} {
		if isNil {
			t.Errorf("%s is nil", name)
		}
	}
	noNull(t, rep)
}

func TestTimelineViewNormalisesNil(t *testing.T) {
	rep, err := TimelineView(context.Background(), fakeSource{}, "o/r")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Weeks == nil || rep.Markers == nil {
		t.Fatalf("nil list left: %+v", rep)
	}
	noNull(t, rep)
}

func TestTrajectoriesViewNormalisesNil(t *testing.T) {
	empty, err := TrajectoriesView(context.Background(), fakeSource{}, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if empty.Trajectories == nil {
		t.Fatal("nil trajectories")
	}
	noNull(t, empty)
	rep, err := TrajectoriesView(context.Background(), fakeSource{rows: []ListRow{{}}}, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Trajectories[0].Components == nil {
		t.Fatal("nil components in row")
	}
	b, _ := json.Marshal(rep)
	if !strings.Contains(string(b), `"components":[]`) {
		t.Fatalf("components not []: %s", b)
	}
}

func TestTrajectoryViewNormalisesNilAndMapsNotFound(t *testing.T) {
	d, err := TrajectoryView(context.Background(), fakeSource{found: true}, 1)
	if err != nil {
		t.Fatal(err)
	}
	for name, isNil := range map[string]bool{
		"Runs": d.Runs == nil, "Sessions": d.Sessions == nil, "Reviews": d.Reviews == nil,
		"Findings": d.Findings == nil, "Recoveries": d.Recoveries == nil,
		"Events": d.Events == nil, "ByCause": d.ByCause == nil,
	} {
		if isNil {
			t.Errorf("%s is nil", name)
		}
	}
	if b, _ := json.Marshal(d.ByCause); string(b) != "{}" {
		t.Fatalf("ByCause = %s, want {}", b)
	}
	_, err = TrajectoryView(context.Background(), fakeSource{found: false}, 1)
	if !errors.Is(err, ErrTrajectoryNotFound) {
		t.Fatalf("err = %v, want ErrTrajectoryNotFound", err)
	}
}

func TestCoverageViewNormalisesNil(t *testing.T) {
	rep, err := CoverageView(context.Background(), fakeSource{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Lines == nil {
		t.Fatal("nil lines")
	}
	noNull(t, rep)
}

func TestViewPassesReaderError(t *testing.T) {
	boom := errors.New("boom")
	s := fakeSource{err: boom, found: true}
	ctx := context.Background()
	_, e1 := ComponentsView(ctx, s, Filter{})
	_, e2 := TimelineView(ctx, s, "")
	_, e3 := TrajectoriesView(ctx, s, Filter{})
	_, e4 := TrajectoryView(ctx, s, 1)
	_, e5 := CoverageView(ctx, s, "")
	for i, e := range []error{e1, e2, e3, e4, e5} {
		if e != boom || errors.Is(e, ErrTrajectoryNotFound) {
			t.Fatalf("view %d: err = %v, want the source error unchanged", i, e)
		}
	}
}
