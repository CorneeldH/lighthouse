package server

import (
	"context"
	"sync"
	"time"
)

const (
	// RefreshInterval is the time from the start of one build to the start of the next.
	// A new comment reaches the page at worst RefreshInterval + BuildTimeout + the page poll
	// (QUESTIONS_INTERVAL_MS) after it is posted; that sum stays within the 3-minute tick
	// interval (#307, TestNewCommentOnPageWithinTickInterval).
	RefreshInterval = 90 * time.Second
	// RefreshRetry is the wait after a failed build, measured from its start.
	RefreshRetry = 20 * time.Second
	// BuildTimeout bounds a single build: three times the 16–20 s of a live build, for a slow
	// GitHub. Builds read repositories one after the other, so more repositories need more.
	BuildTimeout = 60 * time.Second
	// PrioritiesInterval is the time from the start of one prioritisation build to the next:
	// slower than the overview, as the planning reads are heavier and change less often.
	PrioritiesInterval = 300 * time.Second
	// PrioritiesRetry is the wait after a failed prioritisation build: longer than RefreshRetry,
	// as every retry repeats the planning reads, which cost API points.
	PrioritiesRetry = 60 * time.Second
)

// BuildFunc builds one value of type T once.
type BuildFunc[T any] func(ctx context.Context) (T, error)

// Snapshot is what a Refresher holds at one moment. Val and BuiltAt belong to the last
// good build (BuiltAt is when that build started); Has says whether there was one. Err and
// ErrAt belong to the last build when it failed, and are zero when it succeeded.
type Snapshot[T any] struct {
	Val     T
	Has     bool
	BuiltAt time.Time
	Err     error
	ErrAt   time.Time
}

// Refresher keeps the last good value in memory and rebuilds it in the background.
// Builds never overlap: Run builds, waits, builds again. With OnDemand it builds only
// while Want keeps it awake.
type Refresher[T any] struct {
	build    BuildFunc[T]
	interval time.Duration
	retry    time.Duration
	timeout  time.Duration

	ready     chan struct{}
	readyOnce sync.Once
	wake      chan struct{} // capacity 1: Want wakes a waiting Run
	window    time.Duration // zero: always awake

	mu        sync.RWMutex
	snap      Snapshot[T]
	gen       uint64        // bumped by Modify; a build that started before a bump is discarded
	built     chan struct{} // closed and replaced after every completed build
	building  bool
	started   bool      // a build has ever started
	lastStart time.Time // start of the last build
	lastOK    bool      // the last build succeeded (or was discarded by Modify)
	awakeTill time.Time // end of the wake window, extended by Want
}

// NewRefresher returns a Refresher that has not built anything yet.
func NewRefresher[T any](build BuildFunc[T], interval, retry, timeout time.Duration) *Refresher[T] {
	return &Refresher[T]{
		build:    build,
		interval: interval,
		retry:    retry,
		timeout:  timeout,
		ready:    make(chan struct{}),
		wake:     make(chan struct{}, 1),
		built:    make(chan struct{}),
	}
}

// OnDemand makes the Refresher build only while Want was called within the last window.
// Call it before Run.
func (r *Refresher[T]) OnDemand(window time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.window = window
}

// Want keeps the Refresher awake for another window. It wakes Run only when no build is
// running and the next planned start has passed (or nothing was ever built); during a
// build or during the wait after one it starts nothing.
func (r *Refresher[T]) Want() {
	r.mu.Lock()
	r.awakeTill = time.Now().Add(r.window)
	due := !r.building && !time.Now().Before(r.nextStart())
	r.mu.Unlock()
	if due {
		select {
		case r.wake <- struct{}{}:
		default:
		}
	}
}

// Snapshot returns what the Refresher holds now, without waiting.
func (r *Refresher[T]) Snapshot() Snapshot[T] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.snap
}

// Fresh calls Want and returns a value no older than maxAge. A failed last build returns
// its error at once, never an older value. Without data, or with data older than maxAge,
// it waits for the next completed build and returns that result.
func (r *Refresher[T]) Fresh(ctx context.Context, maxAge time.Duration) (T, error) {
	r.Want()
	r.mu.RLock()
	s, built := r.snap, r.built
	r.mu.RUnlock()
	if s.Err != nil || (s.Has && time.Since(s.BuiltAt) <= maxAge) {
		return result(s)
	}
	select {
	case <-built:
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
	return result(r.Snapshot())
}

// result is the value of s, or its error with the zero value.
func result[T any](s Snapshot[T]) (T, error) {
	if s.Err != nil {
		var zero T
		return zero, s.Err
	}
	return s.Val, nil
}

// Latest returns the result of the last build, waiting for the first one. A failed last
// build returns its error, not an older value.
func (r *Refresher[T]) Latest(ctx context.Context) (T, error) {
	select {
	case <-r.ready:
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
	return result(r.Snapshot())
}

// Modify applies fn to the last good value under the lock, so a change that is already
// known shows at once instead of after the next build; that holds also when the last build
// failed. It does nothing and returns false while there is no good value. A build that was
// running during the call is discarded, as it may predate the change.
func (r *Refresher[T]) Modify(fn func(T) T) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.snap.Has {
		return false
	}
	r.snap.Val = fn(r.snap.Val)
	r.gen++
	return true
}

// Run builds now and then on the interval (sooner after a failure) until ctx is done.
// With OnDemand it builds only while awake.
func (r *Refresher[T]) Run(ctx context.Context) {
	for r.waitTurn(ctx) {
		r.refresh(ctx)
		if ctx.Err() != nil {
			return
		}
	}
}

// waitTurn waits until the next build is due and the Refresher is awake. It reports false
// when ctx ended first.
func (r *Refresher[T]) waitTurn(ctx context.Context) bool {
	for {
		r.mu.RLock()
		next, awake := r.nextStart(), r.awake()
		r.mu.RUnlock()
		wait := time.Until(next)
		if awake && wait <= 0 {
			return true
		}
		if !r.sleep(ctx, wait) {
			return false
		}
	}
}

// sleep waits for wait (forever when it is not positive), a Want or the end of ctx. It
// reports false when ctx ended.
func (r *Refresher[T]) sleep(ctx context.Context, wait time.Duration) bool {
	var timeout <-chan time.Time
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case <-ctx.Done():
		return false
	case <-r.wake:
	case <-timeout:
	}
	return true
}

// nextStart is when the next build may start: one interval after the start of the last
// build, one retry after a failed one, or at once before the first. Callers hold mu.
func (r *Refresher[T]) nextStart() time.Time {
	if !r.started {
		return time.Time{}
	}
	if r.lastOK {
		return r.lastStart.Add(r.interval)
	}
	return r.lastStart.Add(r.retry)
}

// awake reports whether the Refresher may build now. Callers hold mu.
func (r *Refresher[T]) awake() bool {
	return r.window == 0 || time.Now().Before(r.awakeTill)
}

// refresh does exactly one build and stores its result. It reports whether the build
// succeeded. A build cut short because ctx ended stores nothing, and neither does one
// overtaken by Modify; that counts as success so the normal interval follows.
func (r *Refresher[T]) refresh(ctx context.Context) bool {
	bctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	start := time.Now()
	r.mu.Lock()
	gen := r.gen
	r.building, r.started, r.lastStart = true, true, start
	r.mu.Unlock()
	val, err := r.build(bctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.building = false
	if ctx.Err() != nil {
		r.lastOK = false
		return false
	}
	ok := r.store(gen, start, val, err)
	r.lastOK = ok
	close(r.built)
	r.built = make(chan struct{})
	r.readyOnce.Do(func() { close(r.ready) })
	return ok
}

// store keeps the result of a build that started at start with generation gen: a success
// replaces the good value, a failure only sets the error. A build overtaken by Modify
// stores nothing and counts as success. Callers hold mu.
func (r *Refresher[T]) store(gen uint64, start time.Time, val T, err error) bool {
	if r.gen != gen {
		return true
	}
	if err != nil {
		r.snap.Err, r.snap.ErrAt = err, time.Now()
		return false
	}
	r.snap = Snapshot[T]{Val: val, Has: true, BuiltAt: start}
	return true
}
