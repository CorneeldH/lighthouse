package server

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CorneeldH/lighthouse/internal/overview"
)

// fakeBuild is a counting BuildFunc whose result can be set per call.
type fakeBuild struct {
	calls    atomic.Int32
	inFlight atomic.Int32
	maxSeen  atomic.Int32
	fn       func(ctx context.Context, call int) (overview.Overview, error)
}

func (f *fakeBuild) build(ctx context.Context) (overview.Overview, error) {
	n := int(f.calls.Add(1))
	cur := f.inFlight.Add(1)
	defer f.inFlight.Add(-1)
	for {
		m := f.maxSeen.Load()
		if cur <= m || f.maxSeen.CompareAndSwap(m, cur) {
			break
		}
	}
	return f.fn(ctx, n)
}

func ovWith(title string) overview.Overview {
	return overview.Overview{Returned: []overview.Returned{{Number: 1, Title: title}}}
}

func TestRefresherOverviewWaitsForFirstBuild(t *testing.T) {
	release := make(chan struct{})
	fb := &fakeBuild{fn: func(context.Context, int) (overview.Overview, error) {
		<-release
		return ovWith("first"), nil
	}}
	r := NewRefresher(fb.build, time.Hour, time.Hour, time.Minute)

	type res struct {
		ov  overview.Overview
		err error
	}
	got := make(chan res, 1)
	go func() {
		ov, err := r.Latest(context.Background())
		got <- res{ov, err}
	}()
	refreshed := make(chan struct{})
	go func() { r.refresh(context.Background()); close(refreshed) }()

	select {
	case <-got:
		t.Fatal("Overview returned before the first build finished")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case g := <-got:
		if g.err != nil {
			t.Fatalf("err = %v", g.err)
		}
		if len(g.ov.Returned) != 1 || g.ov.Returned[0].Title != "first" {
			t.Fatalf("overview = %+v", g.ov)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Overview did not return after the build was released")
	}
	<-refreshed
	if n := fb.calls.Load(); n != 1 {
		t.Fatalf("build calls = %d, want 1", n)
	}
}

func TestRefresherOverviewHonoursContextBeforeFirstBuild(t *testing.T) {
	r := NewRefresher(func(context.Context) (overview.Overview, error) {
		return ovWith("x"), nil
	}, time.Hour, time.Hour, time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ov, err := r.Latest(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if len(ov.Returned) != 0 || len(ov.Questions) != 0 {
		t.Fatalf("overview = %+v, want empty", ov)
	}
}

func TestRefresherServesStoredResultWithoutBuilding(t *testing.T) {
	fb := &fakeBuild{fn: func(context.Context, int) (overview.Overview, error) {
		return ovWith("stored"), nil
	}}
	r := NewRefresher(fb.build, time.Hour, time.Hour, time.Minute)
	r.refresh(context.Background())
	for i := 0; i < 3; i++ {
		ov, err := r.Latest(context.Background())
		if err != nil || ov.Returned[0].Title != "stored" {
			t.Fatalf("call %d: ov=%+v err=%v", i, ov, err)
		}
	}
	if n := fb.calls.Load(); n != 1 {
		t.Fatalf("build calls = %d, want 1", n)
	}
}

func TestRefresherFailureWinsOverOlderOverview(t *testing.T) {
	boom := errors.New("forge down")
	fb := &fakeBuild{fn: func(_ context.Context, call int) (overview.Overview, error) {
		if call == 2 {
			return overview.Overview{}, boom
		}
		return ovWith("ok"), nil
	}}
	r := NewRefresher(fb.build, time.Hour, time.Hour, time.Minute)
	ctx := context.Background()

	r.refresh(ctx)
	r.refresh(ctx)
	ov, err := r.Latest(ctx)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if len(ov.Returned) != 0 {
		t.Fatalf("old overview served next to the error: %+v", ov)
	}

	r.refresh(ctx)
	ov, err = r.Latest(ctx)
	if err != nil || ov.Returned[0].Title != "ok" {
		t.Fatalf("after recovery: ov=%+v err=%v", ov, err)
	}
}

func TestRefresherBuildTimeout(t *testing.T) {
	fb := &fakeBuild{fn: func(ctx context.Context, _ int) (overview.Overview, error) {
		<-ctx.Done()
		return overview.Overview{}, ctx.Err()
	}}
	r := NewRefresher(fb.build, time.Hour, time.Hour, 20*time.Millisecond)
	r.refresh(context.Background())
	_, err := r.Latest(context.Background())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want DeadlineExceeded", err)
	}
}

func TestRefresherRunRebuildsOnInterval(t *testing.T) {
	reached := make(chan struct{})
	var once sync.Once
	fb := &fakeBuild{fn: func(_ context.Context, call int) (overview.Overview, error) {
		if call >= 3 {
			once.Do(func() { close(reached) })
		}
		return ovWith("ok"), nil
	}}
	r := NewRefresher(fb.build, 10*time.Millisecond, time.Hour, time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()

	select {
	case <-reached:
	case <-time.After(5 * time.Second):
		t.Fatal("fewer than 3 builds within 5s")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not return after cancel")
	}
}

func TestRefresherRunRetriesSoonerAfterFailure(t *testing.T) {
	second := make(chan struct{})
	fb := &fakeBuild{fn: func(_ context.Context, call int) (overview.Overview, error) {
		if call == 1 {
			return overview.Overview{}, errors.New("first fails")
		}
		if call == 2 {
			defer close(second)
		}
		return ovWith("recovered"), nil
	}}
	r := NewRefresher(fb.build, time.Hour, 10*time.Millisecond, time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.Run(ctx)

	select {
	case <-second:
	case <-time.After(5 * time.Second):
		t.Fatal("no retry within 5s although interval is 1h")
	}
	ctxO, cancelO := context.WithTimeout(ctx, 5*time.Second)
	defer cancelO()
	// The second build's result is stored just after it returns; poll via Overview until it is ok.
	for {
		ov, err := r.Latest(ctxO)
		if err == nil {
			if ov.Returned[0].Title != "recovered" {
				t.Fatalf("ov = %+v", ov)
			}
			return
		}
		if ctxO.Err() != nil {
			t.Fatalf("never recovered: %v", err)
		}
		time.Sleep(time.Millisecond)
	}
}

// buildSpan is when one build started and ended.
type buildSpan struct{ start, end time.Time }

// sleepingBuild returns a BuildFunc that takes d per build and records its spans; the channel
// closes after n builds have ended.
func sleepingBuild(d time.Duration, n int) (*fakeBuild, func() []buildSpan, <-chan struct{}) {
	var mu sync.Mutex
	var spans []buildSpan
	enough := make(chan struct{})
	fb := &fakeBuild{fn: func(ctx context.Context, _ int) (overview.Overview, error) {
		start := time.Now()
		select {
		case <-time.After(d):
		case <-ctx.Done():
		}
		mu.Lock()
		defer mu.Unlock()
		spans = append(spans, buildSpan{start, time.Now()})
		if len(spans) == n {
			close(enough)
		}
		return ovWith("ok"), nil
	}}
	get := func() []buildSpan {
		mu.Lock()
		defer mu.Unlock()
		return append([]buildSpan(nil), spans...)
	}
	return fb, get, enough
}

func runUntil(t *testing.T, r *Refresher[overview.Overview], enough <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	select {
	case <-enough:
	case <-time.After(10 * time.Second):
		t.Fatal("not enough builds within 10s")
	}
	cancel()
	<-done
}

// A build shorter than the interval: the next one starts one interval after the START of the
// previous, not one interval after its end.
func TestRefresherRunMeasuresIntervalFromBuildStart(t *testing.T) {
	const interval, buildTime = 300 * time.Millisecond, 150 * time.Millisecond
	fb, spans, enough := sleepingBuild(buildTime, 2)
	r := NewRefresher(fb.build, interval, time.Hour, time.Minute)
	runUntil(t, r, enough)

	s := spans()
	gap := s[1].start.Sub(s[0].start)
	// Start to start is ~300ms; sleeping a full interval after the build would give ~450ms.
	if gap < interval-20*time.Millisecond || gap > interval+120*time.Millisecond {
		t.Fatalf("start-to-start gap = %v, want about %v", gap, interval)
	}
}

// A build slower than the interval: the next build starts right away, and never overlaps it.
func TestRefresherRunStartsNextBuildImmediatelyAfterOverrun(t *testing.T) {
	const interval, buildTime = 300 * time.Millisecond, 450 * time.Millisecond
	fb, spans, enough := sleepingBuild(buildTime, 2)
	r := NewRefresher(fb.build, interval, time.Hour, time.Minute)
	runUntil(t, r, enough)

	s := spans()
	gap := s[1].start.Sub(s[0].end)
	if gap < 0 {
		t.Fatalf("second build started %v before the first ended", -gap)
	}
	// Waiting a full interval after the build would give ~300ms.
	if gap > 150*time.Millisecond {
		t.Fatalf("gap between end and next start = %v, want near 0", gap)
	}
	if m := fb.maxSeen.Load(); m != 1 {
		t.Fatalf("max builds in flight = %d, want 1", m)
	}
}

// A failing Refresher[int] must not touch a succeeding Refresher[string]: each keeps its own
// stored result and error.
func TestRefresherTwoTypesDoNotShareFailure(t *testing.T) {
	boom := errors.New("boom")
	failing := NewRefresher(func(context.Context) (int, error) { return 0, boom }, time.Hour, time.Hour, time.Minute)
	working := NewRefresher(func(context.Context) (string, error) { return "ok", nil }, time.Hour, time.Hour, time.Minute)
	failing.refresh(context.Background())
	working.refresh(context.Background())

	if _, err := failing.Latest(context.Background()); !errors.Is(err, boom) {
		t.Errorf("failing Latest error = %v, want boom", err)
	}
	got, err := working.Latest(context.Background())
	if err != nil || got != "ok" {
		t.Errorf("working Latest = %q, %v; want ok, nil", got, err)
	}
}

func TestRefresherModifyAdjustsLatest(t *testing.T) {
	r := NewRefresher(func(context.Context) (int, error) { return 1, nil }, time.Hour, time.Hour, time.Minute)
	r.refresh(context.Background())

	if !r.Modify(func(v int) int { return v + 1 }) {
		t.Fatal("Modify = false after a successful build, want true")
	}
	got, err := r.Latest(context.Background())
	if err != nil || got != 2 {
		t.Errorf("Latest = %d, %v; want 2, nil", got, err)
	}
}

func TestRefresherModifyWorksAfterFailedBuild(t *testing.T) {
	boom := errors.New("boom")
	var call atomic.Int32
	r := NewRefresher(func(context.Context) (int, error) {
		if call.Add(1) == 1 {
			return 1, nil
		}
		return 7, boom
	}, time.Hour, time.Hour, time.Minute)
	r.refresh(context.Background())
	r.refresh(context.Background())

	if !r.Modify(func(v int) int { return v + 1 }) {
		t.Fatal("Modify = false after a failed build with a good value, want true")
	}
	if s := r.Snapshot(); s.Val != 2 || !errors.Is(s.Err, boom) {
		t.Errorf("Snapshot = %+v; want Val 2 and Err boom", s)
	}
	if got, err := r.Latest(context.Background()); !errors.Is(err, boom) || got != 0 {
		t.Errorf("Latest = %d, %v; want 0, boom", got, err)
	}
}

func TestRefresherModifyFalseWithoutGoodValue(t *testing.T) {
	r := NewRefresher(func(context.Context) (int, error) { return 7, errors.New("boom") }, time.Hour, time.Hour, time.Minute)
	r.refresh(context.Background())
	if r.Modify(func(v int) int { return v + 1 }) {
		t.Error("Modify = true while no build ever succeeded, want false")
	}
}

func TestRefresherModifyBeforeFirstBuild(t *testing.T) {
	r := NewRefresher(func(context.Context) (int, error) { return 1, nil }, time.Hour, time.Hour, time.Minute)
	if r.Modify(func(v int) int { return v + 1 }) {
		t.Error("Modify = true before the first build, want false")
	}
}

func TestRefresherModifyDuringBuildKeepsModified(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var call atomic.Int32
	r := NewRefresher(func(context.Context) (int, error) {
		if call.Add(1) == 1 {
			return 1, nil
		}
		close(started)
		<-release
		return 100, nil
	}, time.Hour, time.Hour, time.Minute)
	r.refresh(context.Background())

	done := make(chan bool, 1)
	go func() { done <- r.refresh(context.Background()) }()
	<-started
	if !r.Modify(func(v int) int { return v + 1 }) {
		t.Fatal("Modify = false during a build, want true")
	}
	close(release)
	if ok := <-done; !ok {
		t.Error("refresh of a discarded build = false, want true")
	}

	got, err := r.Latest(context.Background())
	if err != nil || got != 2 {
		t.Errorf("Latest = %d, %v; want the modified 2, nil", got, err)
	}
}

// errBoom is the failure the synctest builders below return.
var errBoom = errors.New("boom")

// countingBuild returns a BuildFunc that counts its calls, sleeps d (fake time inside a
// synctest bubble) and then returns fn of the call number.
func countingBuild(d time.Duration, fn func(call int) (int, error)) (BuildFunc[int], *atomic.Int32) {
	var calls atomic.Int32
	return func(ctx context.Context) (int, error) {
		n := int(calls.Add(1))
		select {
		case <-time.After(d):
		case <-ctx.Done():
			return 0, ctx.Err()
		}
		return fn(n)
	}, &calls
}

// okThenFail succeeds on the first call with value 1 and fails on every later one.
func okThenFail(call int) (int, error) {
	if call == 1 {
		return 1, nil
	}
	return 0, errBoom
}

func alwaysOK(call int) (int, error) { return call, nil }

func alwaysFail(int) (int, error) { return 0, errBoom }

// startRun runs r in the background until the test ends.
func startRun(t *testing.T, r *Refresher[int]) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
}

func wantCalls(t *testing.T, calls *atomic.Int32, want int32) {
	t.Helper()
	synctest.Wait()
	if n := calls.Load(); n != want {
		t.Fatalf("build calls = %d at %v, want %d", n, time.Now(), want)
	}
}

func TestRefresherKeepsLastGoodAfterFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		build, _ := countingBuild(0, okThenFail)
		r := NewRefresher(build, time.Hour, time.Hour, time.Minute)
		first := time.Now()
		r.refresh(context.Background())
		time.Sleep(5 * time.Second)
		failedAt := time.Now()
		r.refresh(context.Background())

		s := r.Snapshot()
		if !s.Has || s.Val != 1 || !s.BuiltAt.Equal(first) {
			t.Errorf("Snapshot = %+v; want the good value 1 built at %v", s, first)
		}
		if !errors.Is(s.Err, errBoom) || !s.ErrAt.Equal(failedAt) {
			t.Errorf("Snapshot error = %v at %v; want boom at %v", s.Err, s.ErrAt, failedAt)
		}
		if got, err := r.Latest(context.Background()); !errors.Is(err, errBoom) || got != 0 {
			t.Errorf("Latest = %d, %v; want 0, boom", got, err)
		}
	})
}

func TestRefresherModifyDiscardsRunningBuildAfterFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		build, _ := countingBuild(time.Second, func(call int) (int, error) {
			if call == 3 {
				return 100, nil
			}
			return okThenFail(call)
		})
		r := NewRefresher(build, time.Hour, time.Hour, time.Minute)
		r.refresh(context.Background())
		r.refresh(context.Background())

		done := make(chan struct{})
		go func() { r.refresh(context.Background()); close(done) }()
		synctest.Wait()
		if !r.Modify(func(v int) int { return v + 1 }) {
			t.Fatal("Modify = false during a build after a failure, want true")
		}
		<-done
		if s := r.Snapshot(); s.Val != 2 {
			t.Errorf("Snapshot.Val = %d; want the modified 2, the running build discarded", s.Val)
		}
	})
}

func TestRefresherOnDemandBuildsNothingWithoutWant(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		build, calls := countingBuild(0, alwaysOK)
		r := NewRefresher(build, 90*time.Second, 20*time.Second, time.Minute)
		r.OnDemand(10 * time.Minute)
		startRun(t, r)
		time.Sleep(time.Hour)
		wantCalls(t, calls, 0)
	})
}

func TestRefresherWantWakesStaleRepoAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		build, calls := countingBuild(0, alwaysOK)
		r := NewRefresher(build, 90*time.Second, 20*time.Second, time.Minute)
		r.OnDemand(time.Minute)
		startRun(t, r)
		r.Want()
		wantCalls(t, calls, 1)

		time.Sleep(200 * time.Second)
		wantCalls(t, calls, 1)
		before := time.Now()
		r.Want()
		wantCalls(t, calls, 2)
		if !time.Now().Equal(before) {
			t.Errorf("build started after %v, want within the same tick", time.Since(before))
		}
	})
}

func TestRefresherWantDuringBuildStartsNoSecondBuild(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		build, calls := countingBuild(30*time.Second, alwaysOK)
		r := NewRefresher(build, 90*time.Second, 20*time.Second, time.Minute)
		r.OnDemand(10 * time.Minute)
		startRun(t, r)
		r.Want()
		for range 14 {
			time.Sleep(2 * time.Second)
			r.Want()
		}
		wantCalls(t, calls, 1)
	})
}

func TestRefresherWantAfterFailureWaitsForRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		build, calls := countingBuild(0, alwaysFail)
		r := NewRefresher(build, 90*time.Second, 20*time.Second, time.Minute)
		r.OnDemand(10 * time.Minute)
		startRun(t, r)
		r.Want()
		for range 9 {
			time.Sleep(2 * time.Second)
			r.Want()
		}
		wantCalls(t, calls, 1)
		time.Sleep(2 * time.Second)
		wantCalls(t, calls, 2)
	})
}

func TestRefresherSleepsAfterWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		build, calls := countingBuild(0, alwaysOK)
		r := NewRefresher(build, 90*time.Second, 20*time.Second, time.Minute)
		r.OnDemand(10 * time.Minute)
		startRun(t, r)
		r.Want()
		time.Sleep(11 * time.Minute)
		synctest.Wait()
		asleep := calls.Load()
		if asleep < 2 {
			t.Fatalf("build calls = %d within the window, want the interval to rebuild", asleep)
		}
		time.Sleep(time.Hour)
		wantCalls(t, calls, asleep)
		r.Want()
		wantCalls(t, calls, asleep+1)
	})
}

func TestFreshWaitsForNewBuildWhenStale(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		build, _ := countingBuild(5*time.Second, alwaysOK)
		r := NewRefresher(build, 90*time.Second, 20*time.Second, time.Minute)
		r.OnDemand(time.Minute)
		startRun(t, r)
		r.Want()
		time.Sleep(200 * time.Second)

		before := time.Now()
		got, err := r.Fresh(context.Background(), 90*time.Second)
		if err != nil || got != 2 {
			t.Fatalf("Fresh = %d, %v; want the new build 2", got, err)
		}
		if waited := time.Since(before); waited != 5*time.Second {
			t.Errorf("Fresh waited %v, want the 5s of the new build", waited)
		}
		before = time.Now()
		if got, err := r.Fresh(context.Background(), 90*time.Second); err != nil || got != 2 || !time.Now().Equal(before) {
			t.Errorf("Fresh on fresh data = %d, %v after %v; want 2 at once", got, err, time.Since(before))
		}
	})
}

func TestFreshReturnsErrorNotOldValue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		build, _ := countingBuild(0, okThenFail)
		r := NewRefresher(build, 90*time.Second, 20*time.Second, time.Minute)
		r.refresh(context.Background())
		time.Sleep(time.Second)
		r.refresh(context.Background())
		time.Sleep(time.Second)

		// The good value is now stale and no Run is building: only the error can come back.
		before := time.Now()
		got, err := r.Fresh(context.Background(), 0)
		if !errors.Is(err, errBoom) || got != 0 {
			t.Errorf("Fresh = %d, %v; want 0, boom", got, err)
		}
		if !time.Now().Equal(before) {
			t.Errorf("Fresh waited %v, want the error at once", time.Since(before))
		}
	})
}
