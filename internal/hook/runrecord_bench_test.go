package hook

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/levels"
)

// BenchmarkRunPassThrough is one hook call that does nothing on stand on, run line included: the
// cost the runtime itself puts on every call.
func BenchmarkRunPassThrough(b *testing.B) {
	const name = "rr-bench"
	env := logEnv(b)
	env.Level = installedWith(name, levels.StandOn)
	register(b, name, okHook(""))
	var in bytes.Reader
	calls := 0
	for b.Loop() {
		in.Reset([]byte("{}"))
		if code := Run(context.Background(), name, "", &in, io.Discard, io.Discard, env); code != 0 {
			b.Fatalf("exit %d, want 0", code)
		}
		calls++
	}
	// Without its lines the benchmark measures a recorder that fails.
	if got := len(sharedRuns(b, env)); got != calls {
		b.Fatalf("run lines = %d, want %d", got, calls)
	}
}
