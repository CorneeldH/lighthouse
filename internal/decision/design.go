package decision

import "fmt"

// DesignCeiling is the number of agent design decisions allowed per issue: one headless
// brainstorm run, after which a human decides.
const DesignCeiling = 1

// ObjectIssueOf names an issue of repo as the object of a decision.
func ObjectIssueOf(repo string, nr int) string { return fmt.Sprintf("issue:%s#%d", repo, nr) }

// DesignCeilingReached reports whether the agent has already decided a headless design run for
// issue (an ObjectIssueOf name). rows are the decoded runs.decision records; decision reads no
// database.
func DesignCeilingReached(rows []Decision, issue string) bool {
	n := 0
	for _, d := range rows {
		if d.Point == PointDesign && d.Answer == AnswerHeadless && d.Decider == KindAgent && d.Object == issue {
			n++
		}
	}
	return n >= DesignCeiling
}
