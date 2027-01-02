package coconut

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
)

const (
	reasonNoHistory      = "no gate runs recorded yet (recording starts with #1344)"
	reasonHistoryRead    = "gate history not readable: "
	reasonNotMigrated    = "gate history database is not migrated yet"
	reasonNoOrigin       = "no origin: gate runs are recorded per repository origin"
	noteInteractiveOnly  = "interactive sessions only: commits of controller runs are not recorded"
	notePartialSampleFmt = "partial sample: %d skipped"
)

// historyReadReason is why the gate history could not be read: a database that is not migrated
// yet (no gate table) in words, any other error as it is.
func historyReadReason(err error) string {
	if strings.Contains(err.Error(), "no such table") {
		return reasonNotMigrated
	}
	return reasonHistoryRead + err.Error()
}

// testHistory reads the gate runs of the repo at root since since from lighthouse.db. It opens the
// database read-only and never migrates it: a missing one is the reason "nothing recorded yet", an
// unreadable or unmigrated one is a reason too, never an error of the audit.
func testHistory(ctx context.Context, root string, since time.Time) TestHistory {
	path, err := store.DefaultPath()
	if err != nil {
		return TestHistory{Unmeasured: reasonHistoryRead + err.Error()}
	}
	s, err := store.OpenReadOnly(ctx, path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return TestHistory{Unmeasured: reasonNoHistory}
	case err != nil:
		return TestHistory{Unmeasured: reasonHistoryRead + err.Error()}
	}
	defer func() { _ = s.Close() }()
	key := RepoKey(ctx, root)
	if key == "" {
		return TestHistory{Unmeasured: reasonNoOrigin}
	}
	runs, red, err := s.GateRunCounts(ctx, key, since)
	switch {
	case err != nil:
		return TestHistory{Unmeasured: historyReadReason(err)}
	case runs == 0:
		return TestHistory{Unmeasured: reasonNoHistory}
	}
	return TestHistory{Runs: runs, Red: red}
}
