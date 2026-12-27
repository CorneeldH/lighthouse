package overview

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// Classification: concurrency (synctest). These tests fail when BuildAll reads the repos one
// after the other, gives a repo no deadline of its own, or reports a neighbour that was
// cancelled because of the failure instead of the failure itself.

const (
	slugA = "o/a"
	slugB = "o/b"
	slugC = "o/c"
)

// slowSource lists no issue after delay; with hang it waits until its ctx is done, and with err
// it fails at once. It always honours its ctx.
type slowSource struct {
	forge.Forge
	delay time.Duration
	hang  bool
	err   error
}

func (s *slowSource) OpenIssues(ctx context.Context) ([]forge.Issue, error) {
	if s.err != nil {
		return nil, s.err
	}
	var wait <-chan time.Time // nil blocks forever: a hang
	if !s.hang {
		wait = time.After(s.delay)
	}
	select {
	case <-wait:
		return nil, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestBuildAllReadsReposInParallel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const delay = 20 * time.Second
		repos := []RepoSource{
			{Slug: slugA, Src: &slowSource{delay: delay}},
			{Slug: slugB, Src: &slowSource{delay: delay}},
			{Slug: slugC, Src: &slowSource{delay: delay}},
		}
		start := time.Now()
		if _, err := BuildAll(t.Context(), repos); err != nil {
			t.Fatalf("BuildAll: %v", err)
		}
		if took := time.Since(start); took != delay {
			t.Errorf("three repos of %v took %v together, want %v", delay, took, delay)
		}
	})
}

func TestBuildAllReportsCauseNotCancelledNeighbour(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		notFound := errors.New("forge GET /repos/o/b/issues: 404 Not Found")
		repos := []RepoSource{
			{Slug: slugA, Src: &slowSource{hang: true}},
			{Slug: slugB, Src: &slowSource{err: notFound}},
		}
		start := time.Now()
		_, err := BuildAll(t.Context(), repos)
		if !errors.Is(err, notFound) || !strings.HasPrefix(err.Error(), slugB+":") {
			t.Fatalf("err = %v, want the 404 naming %s", err, slugB)
		}
		if strings.Contains(err.Error(), slugA) {
			t.Errorf("err = %v names the cancelled neighbour %s", err, slugA)
		}
		if took := time.Since(start); took != 0 {
			t.Errorf("BuildAll took %v, want the failure to cancel the hanging repo at once", took)
		}
	})
}

func TestBuildAllEachRepoHasOwnDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repos := []RepoSource{
			{Slug: slugA, Src: &slowSource{delay: time.Second}},
			{Slug: slugB, Src: &slowSource{hang: true}},
		}
		start := time.Now()
		_, err := BuildAll(t.Context(), repos)
		if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), slugB+":") {
			t.Fatalf("err = %v, want the deadline naming %s", err, slugB)
		}
		if took := time.Since(start); took != RepoTimeout {
			t.Errorf("BuildAll failed after %v, want after %v", took, RepoTimeout)
		}
	})
}
