package pusher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/stubbin"
)

// deviatingMerge is a merge row whose squash brings a workflow in that is not what the pusher
// reviewed (the net change of E1): the merge step has to review it itself. The test sets
// workflow-merge, review and the reviewers itself.
func deviatingMerge(t *testing.T) (*mergeFix, string) {
	t.Helper()
	m := newMergeFix(t)
	m.cfg.Reviewers = nil
	m.recordPush(m.commitWorkflow("ci.yml", preMergeWF))
	head := m.commit(wfDir+"ci.yml", preMergeWF+"# more\n")
	m.originAt(head)
	m.startMerge(head)
	return m, head
}

// seeingReviewer makes the supply-chain reviewer keep its stdin, the diff it judges, in the
// returned file, and approve.
func (m *mergeFix) seeingReviewer() (stdin string) {
	m.t.Helper()
	stdin = filepath.Join(m.dir, "reviewer.stdin")
	stubScript(m.t, m.bin, "seeing", "the fake reviewer keeps its stdin",
		"#!/bin/sh\ncat > "+stubbin.Quote(stdin)+"\nprintf '%s' '"+approveJSON+"' > \"$1\"\n")
	return stdin
}

// stdinOf reads what the seeing reviewer was given.
func stdinOf(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the reviewer did not run: %v", err)
	}
	return string(text)
}

// A squash that brings in a workflow otherwise than reviewed is decided by the review, under
// workflow-merge: unset and rule act as agent in enforce and as human otherwise, agent and human
// as they are, and no reviewer always asks. A machine yes carries a Decision also without
// [decisions]. Fails when the merge asks without a review, when unset or rule do not follow the
// review mode, or when a yes of the machine is not posted as a Decision.
func TestMergeDeviationDeciders(t *testing.T) {
	approving := []hostconfig.Reviewer{rv("supply-chain", "approve"), rv("injection", "approve")}
	oneRejects := []hostconfig.Reviewer{rv("supply-chain", "approve"), rv("injection", "reject")}
	const (
		merges = "merges"
		asks   = "asks"
	)
	tests := []struct {
		name      string
		decider   decision.DeciderKind
		review    string
		reviewers []hostconfig.Reviewer
		want      string
		advice    string
	}{
		{"unset, enforce, all approve", "", hostconfig.ReviewEnforce, approving, merges, ""},
		{"rule, enforce, all approve", decision.KindRule, hostconfig.ReviewEnforce, approving, merges, ""},
		{"unset, enforce, one rejects", "", hostconfig.ReviewEnforce, oneRejects, asks, decision.AnswerNo},
		{"rule, enforce, one rejects", decision.KindRule, hostconfig.ReviewEnforce, oneRejects, asks, decision.AnswerNo},
		{"unset, shadow, all approve", "", hostconfig.ReviewShadow, approving, asks, decision.AnswerYes},
		{"rule, shadow, all approve", decision.KindRule, hostconfig.ReviewShadow, approving, asks, decision.AnswerYes},
		{"agent, shadow, all approve", decision.KindAgent, hostconfig.ReviewShadow, approving, merges, ""},
		{"agent, enforce, one rejects", decision.KindAgent, hostconfig.ReviewEnforce, oneRejects, asks, decision.AnswerNo},
		{"human, enforce, all approve", decision.KindHuman, hostconfig.ReviewEnforce, approving, asks, decision.AnswerYes},
		{"unset, enforce, no reviewers", "", hostconfig.ReviewEnforce, nil, asks, ""},
		{"agent, shadow, no reviewers", decision.KindAgent, hostconfig.ReviewShadow, nil, asks, ""},
		{"human, enforce, no reviewers", decision.KindHuman, hostconfig.ReviewEnforce, nil, asks, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, head := deviatingMerge(t)
			m.req.Decider, m.cfg.Review, m.cfg.Reviewers = tt.decider, tt.review, tt.reviewers
			var atMerge []string
			m.merger.onMerge = func() { atMerge = m.decisionComments() }
			m.merge(head)
			if tt.want == asks {
				m.mergeQuestion(head, tt.advice)
				return
			}
			m.mergedDone(head)
			if len(atMerge) != 1 {
				t.Fatalf("%d Decisions at the merge, want one before it", len(atMerge))
			}
			if !strings.Contains(atMerge[0], decision.PointWorkflowMerge) || !strings.Contains(atMerge[0], string(decision.KindAgent)) {
				t.Errorf("Decision is not the agent's yes to workflow-merge:\n%s", atMerge[0])
			}
		})
	}
}

// The reviewers judge the combination that lands, M..T, not only the branch: a line main changed
// next to the branch's change is context of the diff. Fails when the reviewer gets the diff of the
// branch alone (merge-base..head).
func TestMergeReviewSeesCombination(t *testing.T) {
	m := newMergeFix(t)
	m.req.Decider, m.cfg.Review = decision.KindHuman, hostconfig.ReviewEnforce
	stdin := m.seeingReviewer()
	m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "seeing"), rv("injection", "approve")}
	m.mainEdit(wfDir+"ci.yml", preMergeWF)
	m.mergeMain()
	m.recordPush(m.commitWorkflow("ci.yml", strings.Replace(preMergeWF, "on: pull_request", "on: push", 1)))
	m.mainEdit(wfDir+"ci.yml", strings.Replace(preMergeWF, "contents: read", "contents: read # MAIN", 1))
	head := m.commit("fragments/396.md", "- fragment\n")
	m.originAt(head)
	m.startMerge(head)
	m.merge(head)
	m.mergeQuestion(head, decision.AnswerYes)
	got := stdinOf(t, stdin)
	if !strings.Contains(got, "\n   contents: read # MAIN\n") || strings.Contains(got, "\n   contents: read\n") {
		t.Errorf("the reviewer did not see the line main changed as context of M..T:\n%s", got)
	}
}

// A workflow the branch deletes is in the diff of the reviewer and of the Question, next to the
// one it changes. Fails when the diff keeps --diff-filter=d.
func TestMergeReviewSeesDeletions(t *testing.T) {
	m := newMergeFix(t)
	m.req.Decider, m.cfg.Review = decision.KindHuman, hostconfig.ReviewEnforce
	stdin := m.seeingReviewer()
	m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "seeing"), rv("injection", "approve")}
	m.mainEdit(wfDir+"other.yml", preMergeWF+"# other\n")
	m.mergeMain()
	m.recordPush(m.commitWorkflow("ci.yml", preMergeWF))
	tgit(t, m.wt, "rm", "-q", wfDir+"other.yml")
	write(t, filepath.Join(m.wt, wfDir, "ci.yml"), preMergeWF+"# more\n")
	tgit(t, m.wt, "add", wfDir+"ci.yml")
	tgit(t, m.wt, "commit", "-q", "-m", "change one, delete one")
	head := m.head()
	m.originAt(head)
	m.startMerge(head)
	m.merge(head)
	body := m.mergeQuestion(head, decision.AnswerYes)
	for name, text := range map[string]string{"reviewer": stdinOf(t, stdin), "Vraag": body} {
		for _, want := range []string{"+++ b/" + wfDir + "ci.yml", "--- a/" + wfDir + "other.yml"} {
			if !strings.Contains(text, want) {
				t.Errorf("the diff of the %s lacks %q:\n%s", name, want, text)
			}
		}
	}
}

// A red policy is a Question with advice no, and no reviewer runs. Fails when the reviewers run on
// a red floor or the advice is not no. What the Vraag shows of the red step is Task 5.
func TestMergeRedPolicyAsksWithAdviceNo(t *testing.T) {
	m := newMergeFix(t)
	m.req.Decider, m.cfg.Review = decision.KindAgent, hostconfig.ReviewEnforce
	m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
	m.recordPush(m.commitWorkflow("ci.yml", preMergeWF))
	head := m.commit(wfDir+"ci.yml", wf("pull_request", "contents: read", "actions/checkout@v4"))
	m.originAt(head)
	m.startMerge(head)
	m.merge(head)
	m.mergeQuestion(head, decision.AnswerNo)
	if m.reviewerRan() {
		t.Error("a reviewer ran on a red floor")
	}
	if len(m.decisionComments()) != 0 {
		t.Error("a Decision was posted on a red floor")
	}
}

// A policy or lint step that cannot run is a failure, not a verdict: the row closes as
// start_failed without a comment, on the ordinary route and after a yes. Fails when the floor
// turns COULD NOT CHECK into a Question or a Returned.
func TestMergeFloorCouldNotCheckIsStartFailed(t *testing.T) {
	t.Run("lint tool missing", func(t *testing.T) {
		m, head := deviatingMerge(t)
		m.req.Decider, m.cfg.Review = decision.KindAgent, hostconfig.ReviewEnforce
		if err := os.Remove(filepath.Join(m.bin, "actionlint")); err != nil {
			t.Fatal(err)
		}
		m.merge(head)
		m.failed("actionlint")
	})
	t.Run("after a yes", func(t *testing.T) {
		m := newMergeFix(t)
		m.recordPush(m.commitWorkflow("ci.yml", preMergeWF))
		head := m.commit(wfDir+"ci.yml", preMergeWF+"# more\n")
		m.originAt(head)
		m.forge.prs = []forge.PR{{Number: 12, State: "OPEN", HeadRef: branch, BaseRef: "main", HeadSHA: head, URL: prURL}}
		m.claim("answer", decision.Key(decision.PointWorkflowMerge, decision.ObjectPR(12, head)), time.Now())
		m.req.Worktree, m.req.Approved, m.req.Decider = "", true, decision.KindHuman
		if err := os.Remove(filepath.Join(m.bin, "actionlint")); err != nil {
			t.Fatal(err)
		}
		m.merge(head)
		m.failed("actionlint")
	})
}

// A changed script under .github/workflows/ that is no .yml is pre-merge: Policy skips it, the
// review does not. Fails when the class is taken from Policy alone.
func TestMergeScriptGetsReview(t *testing.T) {
	m := newMergeFix(t)
	m.req.Decider, m.cfg.Review = "", hostconfig.ReviewEnforce
	m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
	m.recordPush(m.commitWorkflow("ci.yml", preMergeWF))
	head := m.commit(wfDir+"run.sh", "#!/bin/sh\necho hi\n")
	m.originAt(head)
	m.startMerge(head)
	m.merge(head)
	m.mergedDone(head)
	if !m.reviewerRan() || len(m.decisionComments()) != 1 {
		t.Errorf("reviewer ran %v, Decisions %d; want the review and one Decision", m.reviewerRan(), len(m.decisionComments()))
	}
}

// A squash whose every deviating workflow runs only post-merge needs no review: the merge goes on
// without a reviewer and without a Decision. Fails when the review runs for a post-merge change.
func TestMergePostMergeOnlySkipsReview(t *testing.T) {
	m := newMergeFix(t)
	m.req.Decider, m.cfg.Review = "", hostconfig.ReviewEnforce
	m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
	m.recordPush(m.commitWorkflow("ci.yml", scheduleWF))
	head := m.commit(wfDir+"ci.yml", scheduleWF+"# more\n")
	m.originAt(head)
	m.startMerge(head)
	m.merge(head)
	m.mergedDone(head)
	if m.reviewerRan() || len(m.decisionComments()) != 0 {
		t.Errorf("reviewer ran %v, Decisions %d; want neither", m.reviewerRan(), len(m.decisionComments()))
	}
}

// Without reviewers a deviation is always a Question, for every decider, and with no advice.
// Fails when a missing reviewer panel counts as an approve.
func TestMergeWithoutReviewersAlwaysAsks(t *testing.T) {
	for _, kind := range []decision.DeciderKind{"", decision.KindRule, decision.KindAgent, decision.KindHuman} {
		t.Run("decider "+string(kind), func(t *testing.T) {
			m, head := deviatingMerge(t)
			m.req.Decider, m.cfg.Review = kind, hostconfig.ReviewEnforce
			m.merge(head)
			m.mergeQuestion(head, "")
		})
	}
}

// A deviating path that is gone in T needs no review: the squash removes a workflow the pusher
// reviewed. Fails when a deleted path counts as pre-merge.
func TestMergeDeletedPathSkipsReview(t *testing.T) {
	m := newMergeFix(t)
	m.req.Decider, m.cfg.Review = "", hostconfig.ReviewEnforce
	m.cfg.Reviewers = []hostconfig.Reviewer{rv("supply-chain", "never"), rv("injection", "never")}
	m.mainEdit(wfDir+"other.yml", preMergeWF+"# other\n")
	m.mergeMain()
	m.recordPush(m.commitWorkflow("ci.yml", preMergeWF))
	tgit(t, m.wt, "rm", "-q", wfDir+"other.yml")
	tgit(t, m.wt, "commit", "-q", "-m", "drop other")
	head := m.head()
	m.originAt(head)
	m.startMerge(head)
	m.merge(head)
	m.mergedDone(head)
	if m.reviewerRan() || len(m.decisionComments()) != 0 {
		t.Errorf("reviewer ran %v, Decisions %d; want neither", m.reviewerRan(), len(m.decisionComments()))
	}
}
