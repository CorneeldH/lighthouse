package priorities

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/overview"
)

// Classification: concurrency (synctest). These tests fail when Build reads the planning of the
// repos one after the other, or reports a neighbour that was cancelled because of the failure
// instead of the failure itself.

// slowPlanning serves an empty planning after delay; with hang it waits until its ctx is done,
// and with err it fails at once. It always honours its ctx.
type slowPlanning struct {
	forge.Forge
	delay time.Duration
	hang  bool
	err   error
}

func (s *slowPlanning) Planning(ctx context.Context) (forge.Planning, error) {
	if s.err != nil {
		return forge.Planning{}, s.err
	}
	var wait <-chan time.Time // nil blocks forever: a hang
	if !s.hang {
		wait = time.After(s.delay)
	}
	select {
	case <-wait:
		return forge.Planning{}, nil
	case <-ctx.Done():
		return forge.Planning{}, ctx.Err()
	}
}

func TestBuildReadsReposInParallel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const delay = 20 * time.Second
		srcs := []Source{{Slug: "o/a", Src: &slowPlanning{delay: delay}}, {Slug: "o/b", Src: &slowPlanning{delay: delay}}}
		start := time.Now()
		got, err := Build(t.Context(), srcs, overview.Overview{})
		if err != nil || len(got) != 2 || got[0].Slug != "o/a" || got[1].Slug != "o/b" {
			t.Fatalf("Build = %+v, %v; want o/a and o/b in order", got, err)
		}
		if took := time.Since(start); took != delay {
			t.Errorf("two repos of %v took %v together, want %v", delay, took, delay)
		}
	})
}

func TestBuildReportsCauseNotCancelledNeighbour(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		notFound := errors.New("forge GET /repos/o/b/milestones: 404 Not Found")
		srcs := []Source{{Slug: "o/a", Src: &slowPlanning{hang: true}}, {Slug: "o/b", Src: &slowPlanning{err: notFound}}}
		_, err := Build(t.Context(), srcs, overview.Overview{})
		if !errors.Is(err, notFound) || !strings.HasPrefix(err.Error(), "o/b:") {
			t.Errorf("err = %v, want the 404 naming o/b", err)
		}
	})
}
