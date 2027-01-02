package hooks

import (
	"context"
	"os"
	"time"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/commitgate"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// gateRecordBusy is how long the recorder waits on a busy database: the history is never worth a
// slower gate.
const gateRecordBusy = 200 * time.Millisecond

// gateRecordBudget bounds the whole write, open included.
const gateRecordBudget = time.Second

// newGateRecorder notes a gate run in the database at dbPath for the coconut audit. It is
// fail-open: a database that is missing or not migrated, a locked one, a repository without an
// origin and every other error end in silence. In a controller run it does not try at all: the
// state directory is read-only in its devcontainer, and a failed write would make `ran` wrong.
func newGateRecorder(dbPath string) commitgate.RunRecorder {
	return func(root, mode string, red bool) {
		if os.Getenv("LIGHTHOUSE_CONTROLLER_RUN") != "" {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), gateRecordBudget)
		defer cancel()
		s, err := store.OpenForRecord(ctx, dbPath, gateRecordBusy)
		if err != nil {
			return
		}
		defer func() { _ = s.Close() }()
		if key := coconut.RepoKey(ctx, root); key != "" {
			_ = s.RecordGateRun(ctx, key, mode, red, time.Now())
		}
	}
}

// defaultGateRecorder is the recorder on the default database, or nil when its path is unknown.
func defaultGateRecorder() commitgate.RunRecorder {
	path, err := store.DefaultPath()
	if err != nil {
		return nil
	}
	return newGateRecorder(path)
}
