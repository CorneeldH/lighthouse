package dispatch

import "github.com/CorneeldH/lighthouse/internal/repoconfig"

// RoleHarness names the harness that runs a role of a run, from the run's assignment label.
// Only the review role can run on codex, and only when the assignment is a plan_review or
// spec_review variant with the choice codex; every other role and assignment is claude.
func RoleHarness(assignment, role string) string {
	if role != "review" {
		return "claude"
	}
	component, choice, ok := repoconfig.ParseAssignment(assignment)
	if ok && (component == "plan_review" || component == "spec_review") && choice == "codex" {
		return "codex"
	}
	return "claude"
}
