package overview

import (
	"context"
	"sync"
	"time"
)

// RepoTimeout is the deadline of the read of one repo by EachRepo, and so by BuildAll.
const RepoTimeout = 60 * time.Second

// EachRepo runs read for every item at once, each with its own deadline of RepoTimeout, and
// returns the results in the order of items. The first error in time is the cause: it is
// returned and cancels the other reads, whose errors (only this cancellation) do not count. On
// an error there is no result.
func EachRepo[S, T any](ctx context.Context, items []S, read func(context.Context, S) (T, error)) ([]T, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	out := make([]T, len(items))
	var (
		once  sync.Once
		cause error
		wg    sync.WaitGroup
	)
	for i, it := range items {
		wg.Go(func() {
			rctx, rcancel := context.WithTimeout(ctx, RepoTimeout)
			defer rcancel()
			v, err := read(rctx, it)
			if err != nil {
				// The first error cancels ctx; every later one comes after it, so once keeps the cause.
				once.Do(func() { cause = err; cancel() })
				return
			}
			out[i] = v
		})
	}
	wg.Wait()
	if cause != nil {
		return nil, cause
	}
	return out, nil
}
