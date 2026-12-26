package forge

import (
	"context"
	"sync"
)

// parallel runs fn(0..n-1) at once. The first error cancels the ctx of the others and is the
// result; fn writes its output at its own index, so the order of the output stays that of the
// input.
func parallel(ctx context.Context, n int, fn func(ctx context.Context, i int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var (
		wg    sync.WaitGroup
		first sync.Once
		err   error
	)
	for i := range n {
		wg.Go(func() {
			if e := fn(ctx, i); e != nil {
				first.Do(func() { err = e; cancel(e) })
			}
		})
	}
	wg.Wait()
	return err
}
