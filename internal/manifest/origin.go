package manifest

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// gitTimeout bounds each git call of OriginVersion.
const gitTimeout = time.Minute

// ErrFetchOrigin marks a failed `git fetch origin`: unlike a missing or unreadable manifest,
// it is a failure of the caller.
var ErrFetchOrigin = errors.New("git fetch origin failed")

// OriginVersion is the version of .lighthouse/manifest.toml on origin/<defaultBranch>
// of the clone at dir, after a fetch of that branch; the worktree is never read. A failed fetch
// wraps ErrFetchOrigin; a missing manifest, invalid TOML or no version is another error.
func OriginVersion(ctx context.Context, run workplace.Runner, dir, defaultBranch string) (string, error) {
	_, code, err := run(ctx, gitTimeout, "git", "-C", dir, "fetch", "-q", "origin", defaultBranch)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrFetchOrigin, err)
	}
	if code != 0 {
		return "", fmt.Errorf("%w: %s exited %d", ErrFetchOrigin, defaultBranch, code)
	}
	ref := "origin/" + defaultBranch + ":" + Path
	out, code, err := run(ctx, gitTimeout, "git", "-C", dir, "show", ref)
	if err != nil {
		return "", fmt.Errorf("git show %s: %w", ref, err)
	}
	if code != 0 {
		return "", fmt.Errorf("no %s on origin/%s", Path, defaultBranch)
	}
	return ParseVersion([]byte(out))
}
