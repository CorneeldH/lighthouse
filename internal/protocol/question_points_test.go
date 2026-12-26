package protocol_test

import (
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// The point names live twice, in decision (the owner) and in protocol (which cannot import it).
func TestPointNamesMatchDecision(t *testing.T) {
	for _, c := range []struct{ name, got, want string }{
		{"workflow-merge", protocol.PointWorkflowMerge, decision.PointWorkflowMerge},
		{"decisions-change", protocol.PointDecisionsChange, decision.PointDecisionsChange},
		{"ci-rerun", protocol.PointCIRerun, decision.PointCIRerun},
	} {
		if c.got != c.want {
			t.Errorf("%s: protocol has %q, decision has %q", c.name, c.got, c.want)
		}
	}
}
