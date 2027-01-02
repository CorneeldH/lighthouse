package cli

import (
	"bytes"
	"io"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/hook"
	"github.com/CorneeldH/lighthouse/internal/levellog"
)

// The pre-push gates that run outside run.sh, by the names the audit looks them up with.
const (
	gateSecretScan    = "secret-scan"
	gateVulnScan      = "vuln-scan"
	gateSensitiveRefs = "sensitive-refs"
)

// gateRecorder says how a scan goes to the run logbook. A nil recorder records nothing.
type gateRecorder struct {
	root, gate string
	blockCode  int
	skipped    bool
}

// newGateRecorder records gate for the work tree of the cwd; nil outside a work tree.
func newGateRecorder(gate string, blockCode int) *gateRecorder {
	out, err := ssGit(".", "rev-parse", "--show-toplevel")
	if err != nil || out == "" {
		return nil
	}
	return &gateRecorder{root: gitpath.Native(out), gate: gate, blockCode: blockCode}
}

// off marks a gate that is not on: it does nothing, so there is no run to record.
func (r *gateRecorder) off() {
	if r != nil {
		r.skipped = true
	}
}

// scanRun is one running scan. errOut is where the scan writes; said holds what it wrote.
type scanRun struct {
	rec     *gateRecorder
	start   time.Time
	errOut  io.Writer
	said    bytes.Buffer
	outcome levellog.Outcome
}

// start begins a run: its outcome is COULD NOT CHECK until result says otherwise.
func (r *gateRecorder) start(errOut io.Writer) *scanRun {
	run := &scanRun{rec: r, start: time.Now(), errOut: errOut, outcome: levellog.OutcomeCNC}
	if r != nil {
		run.errOut = io.MultiWriter(errOut, &run.said)
	}
	return run
}

// result takes what the scan returned. A scan that said COULD NOT CHECK did not check, also
// when it blocks.
func (g *scanRun) result(code int, err error) {
	if g.rec == nil || err != nil || strings.Contains(g.said.String(), "COULD NOT CHECK") {
		return
	}
	switch code {
	case 0:
		g.outcome = levellog.OutcomePassed
	case g.rec.blockCode:
		g.outcome = levellog.OutcomeBlocked
	}
}

// end writes the run line of a scan that was not off.
func (g *scanRun) end() {
	if g.rec != nil && !g.rec.skipped {
		recordGateRun(g.rec.root, g.rec.gate, g.start, g.outcome)
	}
}

// recordGateRun writes one run line. A failure changes nothing: the run logbook never speaks
// for a gate.
func recordGateRun(root, gate string, start time.Time, o levellog.Outcome) {
	_ = hook.AppendGateRun(root, levellog.RunEntry{
		Gate: gate, At: start, DurationUS: time.Since(start).Microseconds(), Outcome: o,
	})
}
