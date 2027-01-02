package hook

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/levellog"
)

// outcomeOf is how a run of a hook ended. res is the result of the hook itself, before the
// notices of the runtime; ok is false for a hook that panicked. The order matters: a gate that
// could not check may block, and still did not check.
func outcomeOf(res Result, ok bool) levellog.Outcome {
	message, _ := res.Output["systemMessage"].(string)
	specific, _ := res.Output["hookSpecificOutput"].(map[string]any)
	reason, _ := specific["permissionDecisionReason"].(string)
	if !ok || res.Code == ExitUnknown {
		return levellog.OutcomeCNC
	}
	for _, s := range []string{res.Stderr, res.Text, message, reason} {
		if strings.Contains(s, couldNotCheck) {
			return levellog.OutcomeCNC
		}
	}
	switch {
	case res.Code == 2,
		res.Code == 0 && (specific["permissionDecision"] == "deny" || res.Output["decision"] == "block"):
		return levellog.OutcomeBlocked
	case res.Code == 0 && (len(res.Output) > 0 || res.Text != "" || res.Stderr != ""):
		return levellog.OutcomeNotice
	}
	return levellog.OutcomePassed
}

// recordRun writes the run line of hook name that started at start. A failure changes nothing:
// the run logbook never speaks for a gate.
func recordRun(env Env, name string, start time.Time, o levellog.Outcome) {
	_ = AppendGateRun(env.Root, levellog.RunEntry{
		Gate: name, At: start, DurationMS: time.Since(start).Milliseconds(), Outcome: o,
	})
}

// AppendGateRun writes one run line where a gate run of the repository at root belongs: in a
// controller run in its run directory, else in the run logbook of the repository. A controller
// run without a usable run directory records nothing.
func AppendGateRun(root string, e levellog.RunEntry) error {
	if path, ok := runRecordPath(); ok {
		return levellog.AppendRunFile(path, e)
	}
	if os.Getenv("LIGHTHOUSE_CONTROLLER_RUN") != "" {
		return nil
	}
	return levellog.AppendRun(root, e)
}

// runRecordPath is the run logbook file in the run directory of the controller run this process
// belongs to: next to the logbook of runLogPath, and not ok when that one is not.
func runRecordPath() (string, bool) {
	path, ok := runLogPath()
	if !ok {
		return "", false
	}
	return filepath.Join(filepath.Dir(path), levellog.RunsFileName), true
}
