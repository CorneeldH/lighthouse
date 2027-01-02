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

// gateRuns reads the totals per gate of the runs of the repo at root since since from
// lighthouse.db, opened read-only. A non-empty reason says why nothing is measured: no run was
// ever recorded for this repo, or the history cannot be read. It is never an error of the audit.
func gateRuns(ctx context.Context, root string, since time.Time) (map[string]store.GateRunTotal, string) {
	path, err := store.DefaultPath()
	if err != nil {
		return nil, reasonRunsUnreadable + err.Error()
	}
	s, err := store.OpenReadOnly(ctx, path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, reasonNoRunHistory
	case err != nil:
		return nil, reasonRunsUnreadable + err.Error()
	}
	defer func() { _ = s.Close() }()
	key := RepoKey(ctx, root)
	if key == "" {
		return nil, reasonNoOrigin
	}
	return readGateRuns(ctx, s, key, since)
}

// readGateRuns is the totals of repo since since. A period without runs is a measured zero only
// when the repo has runs outside it.
func readGateRuns(ctx context.Context, s *store.Store, repo string, since time.Time) (map[string]store.GateRunTotal, string) {
	totals, err := s.GateRunTotals(ctx, repo, since)
	if err != nil {
		return nil, reasonRunsUnreadable + err.Error()
	}
	if len(totals) > 0 {
		return totals, ""
	}
	ever, err := s.GateRunTotals(ctx, repo, time.Time{})
	if err != nil {
		return nil, reasonRunsUnreadable + err.Error()
	}
	if len(ever) == 0 {
		return nil, reasonNoRunHistory
	}
	return totals, ""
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
	p.Cost, p.CostUnit = measured(int(t.DurationMS)), costUnitMS
}
