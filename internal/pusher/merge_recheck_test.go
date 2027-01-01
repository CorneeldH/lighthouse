package pusher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/stubbin"
)

// shiftMain is a shell snippet that, once, puts text as file on the default branch of origin: main
// moves while the stub that runs it is busy.
func (m *mergeFix) shiftMain(file, text string) string {
	m.t.Helper()
	src := filepath.Join(m.dir, "shift.txt")
	if err := os.WriteFile(src, []byte(text), 0o600); err != nil {
		m.t.Fatal(err)
	}
	once := stubbin.Quote(filepath.Join(m.dir, "shifted"))
	return "if mkdir " + once + " 2>/dev/null; then (cd " + stubbin.Quote(m.main) + " && cp " + stubbin.Quote(src) + " " +
		stubbin.Quote(file) + " && git add " + stubbin.Quote(file) +
		" && git -c user.name=T -c user.email=t@example.invalid -c commit.gpgsign=false commit -q -m shift" +
		" && git push -q origin main) >/dev/null 2>&1; fi\n"
}

// shifted is whether the stub moved main.
func (m *mergeFix) shifted() bool {
	_, err := os.Stat(filepath.Join(m.dir, "shifted"))
	return err == nil
}

// shiftingReviewer makes the reviewers named shifter move main (file becomes text) and approve.
func (m *mergeFix) shiftingReviewer(file, text string) {
	m.t.Helper()
	stubScript(m.t, m.bin, "shifter", "the fake reviewer moves main while it runs",
		"#!/bin/sh\n"+m.shiftMain(file, text)+strings.TrimPrefix(answer(approveJSON), "#!/bin/sh\n"))
	m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "shifter"), rv("injection", "shifter")}
}

// shiftingLint makes actionlint move main while it lints.
func (m *mergeFix) shiftingLint(file, text string) {
	m.t.Helper()
	stubScript(m.t, m.bin, "actionlint", "the fake actionlint moves main while it runs",
		"#!/bin/sh\n"+m.shiftMain(file, text)+strings.TrimPrefix(fakeActionlint, "#!/bin/sh\n"))
}

// movedWhileChecking checks that the merge stopped before any Besluit or merge, on a shifted main:
// the row is start_failed and nothing was posted.
func (m *mergeFix) movedWhileChecking() {
	m.t.Helper()
	if !m.shifted() {
		m.t.Fatal("the stub never moved main")
	}
	m.failed("main")
}

// deviatingBranch is the B scenario of the scenarios: main and the branch both changed ci.yml,
// merged without a conflict. It returns the head.
func deviatingBranch(t *testing.T) (*mergeFix, string) {
	m, head, _ := questionedMerge(t)
	m.startMerge(head)
	return m, head
}

// Main moves a workflow that lands while the reviewers run: nothing is decided or merged, the row
// closes as start_failed. Fails when Merge decides on the main it measured before the review.
func TestMergeMainMovesDuringReview(t *testing.T) {
	m, head := deviatingBranch(t)
	m.req.Decider = decision.KindAgent
	m.shiftingReviewer(wfDir+"ci.yml", doc("a", "H"))
	m.merge(head)
	m.movedWhileChecking()
}

// Main moves a landing workflow while lint runs for a yes: same, and the yes does not stand in for
// the check. Fails when the recheck is skipped for a yes.
func TestMergeMainMovesDuringLintOnYes(t *testing.T) {
	m, head, base := questionedMerge(t)
	m.yesRow(head, base)
	m.shiftingLint(wfDir+"ci.yml", doc("a", "H"))
	m.merge(head)
	m.movedWhileChecking()
}

// Main moves a landing workflow while lint runs on a deviation that runs only post-merge, where no
// reviewer runs: same. Fails when the recheck waits for a review.
func TestMergeMainMovesDuringLintPostMergeOnly(t *testing.T) {
	pm := func(first, last string) string { return "# " + first + "\n" + scheduleWF + "# " + last + "\n" }
	m := newMergeFix(t)
	m.mainEdit(wfDir+"ci.yml", pm("a", "g"))
	m.mergeMain()
	m.recordPush(m.commitWorkflow("ci.yml", pm("A", "g")))
	head := m.commit(wfDir+"ci.yml", pm("B", "g"))
	m.originAt(head)
	m.startMerge(head)
	m.shiftingLint(wfDir+"ci.yml", pm("a", "G"))
	m.merge(head)
	m.movedWhileChecking()
}

// Main moves a workflow that lands nowhere while the reviewers run: the merge goes on. Fails when
// any move of main stops the merge.
func TestMergeMainMovesOtherPath(t *testing.T) {
	m, head := deviatingBranch(t)
	m.req.Decider = decision.KindAgent
	m.shiftingReviewer(wfDir+"other.yml", preMergeWF+"# other\n")
	m.merge(head)
	if !m.shifted() {
		t.Fatal("the stub never moved main")
	}
	m.mergedDone(head)
}

// The forge says the base moved and main changed a landing workflow meanwhile: the second try is
// not made and the row is Returned. Fails when the second try does not measure again, or reads no
// PR. The Besluit may be on the issue already, so a Returned, not a failure.
func TestMergeRecheckAfterErrHeadMoved(t *testing.T) {
	setup := func(t *testing.T) (*mergeFix, string) {
		m, head := deviatingBranch(t)
		m.req.Decider = decision.KindAgent
		m.merger.errs = []error{forge.ErrHeadMoved}
		return m, head
	}
	// onFirst runs f at the first MergePR only.
	onFirst := func(m *mergeFix, f func()) {
		m.merger.onMerge = func() {
			if len(m.merger.calls) == 1 {
				f()
			}
		}
	}
	check := func(t *testing.T, m *mergeFix) {
		t.Helper()
		if len(m.merger.calls) != 1 {
			t.Errorf("merges = %v, want the first attempt only", m.merger.calls)
		}
		wantClosed(t, m.row(), runs.Returned)
	}
	t.Run("main changed a landing path", func(t *testing.T) {
		m, head := setup(t)
		onFirst(m, func() { m.mainEdit(wfDir+"ci.yml", doc("a", "H")) })
		m.merge(head)
		check(t, m)
	})
	t.Run("the base of the PR changed", func(t *testing.T) {
		m, head := setup(t)
		onFirst(m, func() { m.forge.prs[0].BaseRef = "release" })
		m.merge(head)
		check(t, m)
	})
	t.Run("main changed another path", func(t *testing.T) {
		m, head := setup(t)
		onFirst(m, func() { m.mainEdit(wfDir+"other.yml", preMergeWF+"# other\n") })
		m.merge(head)
		if len(m.merger.calls) != 2 {
			t.Errorf("merges = %v, want the second try", m.merger.calls)
		}
		wantClosed(t, m.row(), runs.Done)
	})
}

// A yes whose first attempt failed because main moved is tried again against the base of the
// Question: the second attempt sees the moved workflow and gives it back. Fails when the second
// attempt forgets base.
func TestMergeSecondAttemptComparesBase(t *testing.T) {
	m, head, base := questionedMerge(t)
	m.yesRow(head, base)
	m.shiftingLint(wfDir+"ci.yml", doc("a", "H"))
	m.merge(head)
	m.movedWhileChecking()
	m.forge.posted = nil
	m.yesRow(head, base)
	m.merge(head)
	m.refused(StepChanged, wfDir+"ci.yml")
}
