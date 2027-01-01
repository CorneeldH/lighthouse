package pusher

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// yesRow makes the row tick claims for a human yes to the merge of PR 12 on head: the Question's
// decision with base on it, and --approved. base "" is a Question from before the field existed.
func (m *mergeFix) yesRow(head, base string) {
	m.t.Helper()
	m.forge.prs = []forge.PR{{Number: 12, State: "OPEN", HeadRef: branch, BaseRef: "main", HeadSHA: head, URL: prURL}}
	m.claim("answer", decision.Key(decision.PointWorkflowMerge, decision.ObjectPR(12, head)), time.Now())
	d := decision.Decision{Point: decision.PointWorkflowMerge, Object: decision.ObjectPR(12, head),
		Decider: decision.KindHuman, Base: base}
	if err := runs.SetDecision(context.Background(), m.db, m.rowID, d.JSON()); err != nil {
		m.t.Fatal(err)
	}
	m.req.Worktree, m.req.Approved, m.req.Decider = "", true, decision.KindHuman
}

// questionedMerge is a merge whose workflow deviates (B: both changed ci.yml) as the Question saw
// it: it returns the head and M, the main the Question showed.
func questionedMerge(t *testing.T) (m *mergeFix, head, base string) {
	m = newMergeFix(t)
	m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
	m.reviewedBase(doc("A", "g"))
	m.mainEdit(wfDir+"ci.yml", doc("a", "G"))
	head = m.mergeMain()
	m.originAt(head)
	return m, head, tgit(t, m.main, "rev-parse", "HEAD")
}

// A yes covers a deviation that main did not touch after the Question: it merges, and no reviewer
// runs. Fails when a yes on a deviation is refused whatever main did.
func TestMergeYesCoveredMerges(t *testing.T) {
	m, head, base := questionedMerge(t)
	m.yesRow(head, base)
	m.merge(head)
	m.mergedDone(head)
	if m.reviewerRan() {
		t.Error("a reviewer ran for a yes")
	}
}

// A yes does policy and lint again: a red step is a Returned with that step and the merge command,
// whatever the yes says. Fails when a yes lifts the floor.
func TestMergeYesRechecksFloor(t *testing.T) {
	m := newMergeFix(t)
	m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
	m.recordPush(m.commitWorkflow("ci.yml", preMergeWF))
	head := m.commit(wfDir+"ci.yml", wf("pull_request", "contents: read", "actions/checkout@v4"))
	m.originAt(head)
	m.yesRow(head, tgit(t, m.main, "rev-parse", "HEAD"))
	m.merge(head)
	m.refused(StepPolicy, "gh pr merge 12 --squash --match-head-commit "+head)
}

// Main changed the workflow the Question showed: the yes covers what it saw, not this. Fails when
// covered ignores the path or its versions in M and T.
func TestMergeYesAfterMainChangedShownWorkflow(t *testing.T) {
	m, head, base := questionedMerge(t)
	m.mainEdit(wfDir+"ci.yml", doc("a", "H"))
	m.yesRow(head, base)
	m.merge(head)
	body := m.refused(StepChanged, "main wijzigde deze workflows na de Vraag")
	if !strings.Contains(body, wfDir+"ci.yml") {
		t.Errorf("the Returned does not name the workflow:\n%s", body)
	}
}

// Main changed a workflow that lands nowhere (it is in M and in T alike): the yes still covers what
// the Question showed. Fails when any change of main after the Question is refused.
func TestMergeYesAfterMainChangedOtherPath(t *testing.T) {
	m, head, base := questionedMerge(t)
	m.mainEdit(wfDir+"other.yml", preMergeWF+"# other\n")
	m.yesRow(head, base)
	m.merge(head)
	m.mergedDone(head)
}

// A row from before the Question recorded its base, or one whose base this clone does not know,
// merges only without a deviation. Fails when a missing base counts as covered.
func TestMergeYesWithoutBase(t *testing.T) {
	for name, base := range map[string]string{"empty": "", "unknown": strings.Repeat("e", 40), "refname": "refs/remotes/origin/main"} {
		t.Run(name, func(t *testing.T) {
			m, head, _ := questionedMerge(t)
			m.yesRow(head, base)
			m.merge(head)
			m.refused(StepChanged, "bewaarde geen main")
		})
	}
	t.Run("post-merge only deviation", func(t *testing.T) {
		m := newMergeFix(t)
		m.recordPush(m.commitWorkflow("ci.yml", scheduleWF))
		head := m.commit(wfDir+"ci.yml", scheduleWF+"# more\n")
		m.originAt(head)
		m.yesRow(head, "")
		m.merge(head)
		m.refused(StepChanged, "bewaarde geen main")
	})
	t.Run("no deviation", func(t *testing.T) {
		m := newMergeFix(t)
		m.recordPush(m.commitWorkflow("ci.yml", preMergeWF))
		head := m.commit("fragments/396.md", "- fragment\n")
		m.originAt(head)
		m.yesRow(head, "")
		m.merge(head)
		m.mergedDone(head)
	})
}

// Main changed a post-merge-only workflow the Question showed: the yes does not cover it, though no
// review applies. Fails when covered is skipped for a deviation that needs no review.
func TestMergeYesAfterMainChangedPostMergeOnly(t *testing.T) {
	pm := func(first, last string) string { return "# " + first + "\n" + scheduleWF + "# " + last + "\n" }
	m := newMergeFix(t)
	m.mainEdit(wfDir+"ci.yml", pm("a", "g"))
	m.mergeMain()
	m.recordPush(m.commitWorkflow("ci.yml", pm("A", "g")))
	head := m.commit(wfDir+"ci.yml", pm("B", "g"))
	m.originAt(head)
	base := tgit(t, m.main, "rev-parse", "HEAD")
	m.mainEdit(wfDir+"ci.yml", pm("a", "G"))
	m.yesRow(head, base)
	m.merge(head)
	body := m.refused(StepChanged, "main wijzigde deze workflows na de Vraag")
	if !strings.Contains(body, wfDir+"ci.yml") {
		t.Errorf("the Returned does not name the workflow:\n%s", body)
	}
}

// A yes skips only the reviewers: the reviewers do not run, also on a red floor, where the floor
// still decides. Fails when the reviewers run for a yes, or when skipping them skips the floor.
func TestMergeYesSkipsOnlyReview(t *testing.T) {
	red := newMergeFix(t)
	red.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
	red.recordPush(red.commitWorkflow("ci.yml", preMergeWF))
	bad := red.commit(wfDir+"ci.yml", wf("pull_request", "contents: read", "actions/checkout@v4"))
	red.originAt(bad)
	red.yesRow(bad, tgit(t, red.main, "rev-parse", "HEAD"))
	red.merge(bad)
	red.refused(StepPolicy, "gh pr merge")
	if red.reviewerRan() {
		t.Error("a reviewer ran for a yes on a red floor")
	}
}
