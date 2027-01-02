package coconut

import (
	"context"
	"errors"
	"io/fs"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hook"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const (
	reasonNoRunHistory   = "no gate runs recorded yet: the hook records from this version on"
	reasonRunsUnreadable = "gate run history not readable: "
	reasonNotRecorded    = "runs outside the hook runtime: not recorded"
	reasonNoBlocks       = "blocks and notices are only counted per gate"
)

const costUnitMS = "ms"

// scanGates are the gates of the pre-push block: they record their runs themselves, outside the
// hook registry.
var scanGates = []string{"secret-scan", "vuln-scan", "sensitive-refs"}

// recordedGates are the components that record a run: the registered hooks and the scan gates.
func recordedGates() map[string]bool {
	names := map[string]bool{}
	for _, n := range append(hook.Names(), scanGates...) {
		names[n] = true
	}
	return names
}

// runHistory is what the recorded gate runs say about a period.
type runHistory struct {
	totals     map[string]store.GateRunTotal
	since      time.Time // the first recorded run of the repo, in or before the period
	unmeasured string    // non-empty: nothing is measured, the reason
}

// gateRuns reads the totals per gate of the runs of the repo at root since since from
// lighthouse.db, opened read-only. No run ever recorded for this repo, or a history that cannot
// be read, is a reason and never an error of the audit.
func gateRuns(ctx context.Context, root string, since time.Time) runHistory {
	path, err := store.DefaultPath()
	if err != nil {
		return runHistory{unmeasured: reasonRunsUnreadable + err.Error()}
	}
	s, err := store.OpenReadOnly(ctx, path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return runHistory{unmeasured: reasonNoRunHistory}
	case err != nil:
		return runHistory{unmeasured: reasonRunsUnreadable + err.Error()}
	}
	defer func() { _ = s.Close() }()
	key := RepoKey(ctx, root)
	if key == "" {
		return runHistory{unmeasured: reasonNoOrigin}
	}
	return readGateRuns(ctx, s, key, since)
}

// readGateRuns is the history of repo since since. A period without runs is a measured zero only
// when the repo has runs outside it.
func readGateRuns(ctx context.Context, s *store.Store, repo string, since time.Time) runHistory {
	first, err := s.FirstGateRun(ctx, repo)
	if err != nil {
		return runHistory{unmeasured: runsReadReason(err)}
	}
	if first.IsZero() {
		return runHistory{unmeasured: reasonNoRunHistory}
	}
	totals, err := s.GateRunTotals(ctx, repo, since)
	if err != nil {
		return runHistory{unmeasured: runsReadReason(err)}
	}
	return runHistory{totals: totals, since: first}
}

// runsReadReason is why the run history could not be read: the wording of historyReadReason for
// a database that is not migrated yet, else the error.
func runsReadReason(err error) string {
	if reason := historyReadReason(err); reason == reasonNotMigrated {
		return reason
	}
	return reasonRunsUnreadable + err.Error()
}

// assessRuns fills ran, blocked, notices and cost of the gate p from the recorded runs; a gate
// that cannot be measured gets the reason.
func assessRuns(p *Part, in Inputs) {
	reason := in.GateRunsUnmeasured
	if !in.Recorded[p.Name] {
		reason = reasonNotRecorded
	}
	if reason != "" {
		p.Ran, p.Blocked, p.Notices, p.Cost = unmeasured(reason), unmeasured(reason), unmeasured(reason), unmeasured(reason)
		return
	}
	t := in.GateRuns[p.Name]
	p.Ran, p.Blocked, p.Notices = measured(t.Runs), measured(t.Blocked), measured(t.Notices)
	p.Cost, p.CostUnit = measured(ceilMS(t.DurationUS)), costUnitMS
}

// ceilMS is us microseconds in whole milliseconds, rounded up: a total that is not zero never
// shows as 0.
func ceilMS(us int64) int { return int((us + 999) / 1000) }
