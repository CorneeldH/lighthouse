// This file carries the forge side of the reopenings: one call per issue.

package telemetry

import (
	"context"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// ReopenLister is the part of a forge that ForgeReopens uses.
type ReopenLister interface {
	Reopens(ctx context.Context, number int) ([]forge.Reopen, error)
}

// ForgeReopens returns a reopening source for GitSource.ReopenList.
func ForgeReopens(f ReopenLister) func(ctx context.Context, issue int) ([]Reopen, error) {
	return func(ctx context.Context, issue int) ([]Reopen, error) {
		rs, err := f.Reopens(ctx, issue)
		if err != nil {
			return nil, err
		}
		out := make([]Reopen, len(rs))
		for i, r := range rs {
			out[i] = Reopen{At: r.At, Closer: r.Closer}
		}
		return out, nil
	}
}
