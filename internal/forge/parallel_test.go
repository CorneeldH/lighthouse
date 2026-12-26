package forge

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
)

// Classification: logic. Fails when parallel runs fn serially, skips an index, or drops the
// error of the first failure.
func TestParallelRunsAllAndReturnsFirstError(t *testing.T) {
	var ran atomic.Int32
	if err := parallel(t.Context(), 5, func(context.Context, int) error { ran.Add(1); return nil }); err != nil || ran.Load() != 5 {
		t.Fatalf("parallel = %v after %d runs, want nil after 5", err, ran.Load())
	}
	boom := errors.New("boom")
	err := parallel(t.Context(), 3, func(ctx context.Context, i int) error {
		if i == 1 {
			return boom
		}
		<-ctx.Done() // the failure of index 1 cancels the others
		return ctx.Err()
	})
	if !errors.Is(err, boom) {
		t.Errorf("parallel = %v, want the first error, boom", err)
	}
}
