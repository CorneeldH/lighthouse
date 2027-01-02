package dispatch

import (
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/pins/lane"
)

// TestPRKindPrefixesMatchLanes pins the branch prefixes of decision.ClassifyPR (a leaf that
// cannot import the lanes) to the constants of the lanes that create those branches.
func TestPRKindPrefixesMatchLanes(t *testing.T) {
	t.Parallel()
	if got := ScheduledBranch("x", "s", 1); !strings.HasPrefix(got, decision.ScheduledBranchPrefix) {
		t.Errorf("ScheduledBranch = %q, want prefix %q", got, decision.ScheduledBranchPrefix)
	}
	if scheduledBranchPrefix != decision.ScheduledBranchPrefix {
		t.Errorf("scheduledBranchPrefix = %q, decision has %q", scheduledBranchPrefix, decision.ScheduledBranchPrefix)
	}
	if got := lane.BranchName("some/key"); !strings.HasPrefix(got, decision.PinsBranchPrefix) {
		t.Errorf("lane.BranchName = %q, want prefix %q", got, decision.PinsBranchPrefix)
	}
	// The release prefix has no Go constant: the branch is built in
	// .github/workflows/release-train.yml (head="release-bot/$version"). Pin the literal.
	if decision.ReleaseBranchPrefix != "release-bot/" {
		t.Errorf("ReleaseBranchPrefix = %q, want release-bot/", decision.ReleaseBranchPrefix)
	}
}
