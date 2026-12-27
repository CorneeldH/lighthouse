package decision

import "testing"

// Red when DesignCeilingReached counts a row of another issue, a human answer or a human decider,
// or does not reach the ceiling on one agent headless row.
func TestDesignCeilingReached(t *testing.T) {
	obj := ObjectIssueOf("owner/repo", 7)
	row := Decision{Point: PointDesign, Answer: AnswerHeadless, Decider: KindAgent, Object: obj}
	if !DesignCeilingReached([]Decision{row}, obj) {
		t.Error("one agent headless row: ceiling not reached")
	}
	other := row
	other.Object = ObjectIssueOf("owner/repo", 8)
	human := row
	human.Answer = AnswerHuman
	byHuman := row
	byHuman.Decider = KindHuman
	if DesignCeilingReached([]Decision{other, human, byHuman}, obj) {
		t.Error("other issue, human answer or human decider reached the ceiling")
	}
	if DesignCeilingReached(nil, obj) {
		t.Error("no rows reached the ceiling")
	}
}

// Red when ObjectIssueOf changes its shape.
func TestObjectIssueOf(t *testing.T) {
	if got := ObjectIssueOf("owner/repo", 7); got != "issue:owner/repo#7" {
		t.Errorf("ObjectIssueOf = %q", got)
	}
}
