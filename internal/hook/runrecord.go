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
// could not check may block, and still did not check. A block with a declared reason is a block,
// also when it quotes the token of such a gate, for example in test output.
func outcomeOf(res Result, ok bool) levellog.Outcome {
	switch {
	case !ok:
		return levellog.OutcomeCNC
	case res.Code == 2 && reasonLeads(res.Stderr):
		return levellog.OutcomeBlocked
	case uncheckable(res):
		return levellog.OutcomeCNC
	case blocks(res):
		return levellog.OutcomeBlocked
	case res.Code == 0 && (len(res.Output) > 0 || res.Text != "" || res.Stderr != ""):
		return levellog.OutcomeNotice
	}
	return levellog.OutcomePassed
}

// reasonLeads reports whether a declared reason tag comes before the COULD NOT CHECK token in
// stderr. Block puts its tag in front, and CouldNotCheck its token: what follows may be quoted.
func reasonLeads(stderr string) bool {
	said, _, _ := strings.Cut(stderr, couldNotCheck)
	return hasReasonTag(said)
}

// uncheckable reports whether res says that the hook could not check.
func uncheckable(res Result) bool {
	message, _ := res.Output["systemMessage"].(string)
	specific, _ := res.Output["hookSpecificOutput"].(map[string]any)
	reason, _ := specific["permissionDecisionReason"].(string)
	said := strings.Join([]string{res.Stderr, res.Text, message, reason}, "\n")
	return res.Code == ExitUnknown || strings.Contains(said, couldNotCheck)
}

// blocks reports whether res stops the harness: by its exit code, or by its output on exit 0.
func blocks(res Result) bool {
	if res.Code != 0 {
		return res.Code == 2
	}
	specific, _ := res.Output["hookSpecificOutput"].(map[string]any)
	return specific["permissionDecision"] == "deny" || res.Output["decision"] == "block"
}

// recordRun writes the run line of hook name that started at start. A failure changes nothing:
// the run logbook never speaks for a gate.
func recordRun(env Env, name string, start time.Time, o levellog.Outcome) {
	_ = AppendGateRun(env.Root, levellog.RunEntry{
		Gate: name, At: start, DurationUS: time.Since(start).Microseconds(), Outcome: o,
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
