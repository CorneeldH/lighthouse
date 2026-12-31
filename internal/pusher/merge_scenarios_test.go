package pusher

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

const wfDir = ".github/workflows/"

// doc is a workflow-like file of eight lines whose first and last line vary, so two edits of it
// merge without a conflict and git still sees one file when it is renamed.
func doc(first, last string) string {
	return first + "\nl2\nl3\nl4\nl5\nl6\nl7\n" + last + "\n"
}

// mainEdit commits a change of file on the default branch, in the checkout that pushes to origin.
func (m *mergeFix) mainEdit(file, text string) {
	m.t.Helper()
	write(m.t, filepath.Join(m.main, file), text)
	tgit(m.t, m.main, "add", file)
	tgit(m.t, m.main, "commit", "-q", "-m", "main edits "+file)
	tgit(m.t, m.main, "push", "-q", "origin", "main")
}

// mergeMain merges the default branch into the branch, as a run does, and returns the new head.
func (m *mergeFix) mergeMain() string {
	m.t.Helper()
	tgit(m.t, m.wt, "merge", "-q", "--no-edit", "main")
	return m.head()
}

// mergeMainResolved merges the default branch into the branch where file conflicts, and resolves
// the conflict with text.
func (m *mergeFix) mergeMainResolved(file, text string) string {
	m.t.Helper()
	// The merge stops on the conflict, which is what this helper is for.
	out, err := exec.Command("git", "-C", m.wt, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "merge", "--no-edit", "main").CombinedOutput()
	m.t.Logf("conflicted merge: %v %s", err, out)
	write(m.t, filepath.Join(m.wt, file), text)
	tgit(m.t, m.wt, "add", file)
	tgit(m.t, m.wt, "commit", "-q", "-m", "resolve")
	return m.head()
}

// reviewedBase puts the file of the scenarios on main, brings it into the branch and commits and
// records an edit of it on the branch: the version the pusher reviewed.
func (m *mergeFix) reviewedBase(reviewed string) {
	m.t.Helper()
	m.mainEdit(wfDir+"ci.yml", doc("a", "g"))
	m.mergeMain()
	m.recordPush(m.commitWorkflow("ci.yml", reviewed))
}

// scenarioWant is what Merge should do in a scenario.
type scenarioWant int

const (
	wantMerge scenarioWant = iota
	wantQuestion
	wantQuestionRed // a Question whose floor is red: the scenario's file is no workflow, advice no
	wantReturned
)

// A scenario through Merge: what the squash changes in main against what the pusher reviewed, on
// real git repos, with workflow-merge unset and no reviewers. Fails when the merge step compares
// the wrong thing: the range pushed..head, a hunk, or the branch without main.
func TestMergeScenarios(t *testing.T) {
	pushWF := func(m *mergeFix) string { // a reviewed ci.yml, pushed
		r := m.commitWorkflow("ci.yml", preMergeWF)
		m.recordPush(r)
		return r
	}
	long := func(last string) string {
		var b strings.Builder
		for i := 1; i < 20; i++ {
			b.WriteString("line " + strings.Repeat("x", i) + "\n")
		}
		return b.String() + last + "\n"
	}
	tests := []struct {
		name  string
		setup func(m *mergeFix) string // returns the head
		want  scenarioWant
	}{
		{"A: main's workflows come in by a merge", func(m *mergeFix) string {
			pushWF(m)
			m.mainEdit(wfDir+"other.yml", preMergeWF+"# other\n")
			return m.mergeMain()
		}, wantMerge},
		{"B: both change one file, merged without conflict", func(m *mergeFix) string {
			m.reviewedBase(doc("A", "g"))
			m.mainEdit(wfDir+"ci.yml", doc("a", "G"))
			return m.mergeMain()
		}, wantQuestionRed},
		{"B': main changed a file the branch changes, after the last merge", func(m *mergeFix) string {
			m.reviewedBase(doc("A", "g"))
			m.mainEdit(wfDir+"ci.yml", doc("a", "G"))
			return m.commit("fragments/396.md", "- fragment\n")
		}, wantQuestionRed},
		{"C: conflict resolved by hand", func(m *mergeFix) string {
			m.reviewedBase(doc("X", "g"))
			m.mainEdit(wfDir+"ci.yml", doc("Y", "g"))
			return m.mergeMainResolved(wfDir+"ci.yml", doc("Z", "g"))
		}, wantQuestionRed},
		{"C2: conflict resolved with the reviewed version", func(m *mergeFix) string {
			m.reviewedBase(doc("X", "g"))
			m.mainEdit(wfDir+"ci.yml", doc("Y", "g"))
			return m.mergeMainResolved(wfDir+"ci.yml", doc("X", "g"))
		}, wantQuestionRed},
		{"C3: conflict resolved with main's version", func(m *mergeFix) string {
			m.reviewedBase(doc("X", "g"))
			m.mainEdit(wfDir+"ci.yml", doc("Y", "g"))
			return m.mergeMainResolved(wfDir+"ci.yml", doc("Y", "g"))
		}, wantMerge},
		{"D: a fix outside the workflows", func(m *mergeFix) string {
			pushWF(m)
			return m.commit("fragments/396.md", "- fragment\n")
		}, wantMerge},
		{"E1: a workflow is net different from reviewed", func(m *mergeFix) string {
			pushWF(m)
			return m.commit(wfDir+"ci.yml", preMergeWF+"# more\n")
		}, wantQuestion},
		{"E2: changed and put back", func(m *mergeFix) string {
			pushWF(m)
			m.commit(wfDir+"ci.yml", preMergeWF+"# more\n")
			return m.commit(wfDir+"ci.yml", preMergeWF)
		}, wantMerge},
		{"E3: the branch drops its workflow change", func(m *mergeFix) string {
			pushWF(m)
			tgit(m.t, m.wt, "rm", "-q", wfDir+"ci.yml")
			tgit(m.t, m.wt, "commit", "-q", "-m", "rm")
			return m.head()
		}, wantMerge},
		{"F: the pushed SHA is no ancestor", func(m *mergeFix) string {
			pushWF(m)
			tgit(m.t, m.wt, "reset", "-q", "--hard", "HEAD~1")
			return m.commit("other.txt", "other\n")
		}, wantReturned},
		{"G: main moves on without overlap", func(m *mergeFix) string {
			pushWF(m)
			m.mainEdit(wfDir+"other.yml", preMergeWF+"# other\n")
			m.mainEdit("other.txt", "other\n")
			return m.commit("fragments/396.md", "- fragment\n")
		}, wantMerge},
		{"H: #762, ci.yml of main by a merge, two own workflows untouched", func(m *mergeFix) string {
			m.commitWorkflow("own1.yml", preMergeWF)
			m.recordPush(m.commitWorkflow("own2.yml", preMergeWF))
			m.mainEdit(wfDir+"ci.yml", preMergeWF+"# main\n")
			return m.mergeMain()
		}, wantMerge},
		{"N1: main renames and changes a workflow the branch changes", func(m *mergeFix) string {
			m.mainEdit(wfDir+"w.yml", long("end"))
			m.mergeMain()
			r := m.commitWorkflow("w.yml", "first changed\n"+strings.SplitN(long("end"), "\n", 2)[1])
			m.recordPush(r)
			tgit(m.t, m.main, "mv", wfDir+"w.yml", wfDir+"v.yml")
			write(m.t, filepath.Join(m.main, wfDir, "v.yml"), long("END"))
			tgit(m.t, m.main, "add", wfDir+"v.yml")
			tgit(m.t, m.main, "commit", "-q", "-m", "rename")
			tgit(m.t, m.main, "push", "-q", "origin", "main")
			return r
		}, wantQuestionRed},
		{"N2: the branch moves a file into the workflows, main changes it", func(m *mergeFix) string {
			m.mainEdit("tools.sh", long("end"))
			m.mergeMain()
			write(m.t, filepath.Join(m.wt, wfDir, ".keep"), "")
			tgit(m.t, m.wt, "mv", "tools.sh", wfDir+"tools.sh")
			tgit(m.t, m.wt, "commit", "-q", "-m", "move")
			r := m.head()
			m.recordPush(r)
			m.mainEdit("tools.sh", long("END"))
			return r
		}, wantQuestion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMergeFix(t)
			m.cfg.Reviewers = nil
			head := tt.setup(m)
			m.originAt(head)
			m.startMerge(head)
			m.merge(head)
			switch tt.want {
			case wantMerge:
				m.mergedDone(head)
			case wantQuestion:
				m.mergeQuestion(head, "")
			case wantQuestionRed:
				m.mergeQuestion(head, decision.AnswerNo)
			case wantReturned:
				m.refused(StepAncestry, "")
			}
		})
	}
}

// failed checks that the merge pusher closed its row as start_failed with a reason that holds
// want, posted nothing and merged nothing.
func (m *mergeFix) failed(want string) {
	m.t.Helper()
	row := m.row()
	wantClosed(m.t, row, runs.StartFailed)
	if !strings.Contains(row.Reason, want) {
		m.t.Errorf("reason %q, want it to hold %q", row.Reason, want)
	}
	if len(m.forge.posted) != 0 || len(m.merger.calls) != 0 {
		m.t.Errorf("posted %q, merged %v; want neither", m.forge.posted, m.merger.calls)
	}
}

// A failure of the fetch, the lock or git is no verdict: the row closes as start_failed, with the
// cause and without a comment, so the tick gives it its second attempt.
func TestMergeFailsOnFetchError(t *testing.T) {
	m, head := readyMerge(t)
	m.req.URL = filepath.Join(m.dir, "missing.git")
	m.merge(head)
	m.failed("fetch from the forge")
}

func TestMergeFailsOnBusyLock(t *testing.T) {
	m, head := readyMerge(t)
	// The work deadline is two seconds away: the wait for the lock ends there.
	m.lateBy(m.cfg.Timeout - postTimeout - deadlineMargin - 2*time.Second)
	lock, red := LockClone(context.Background(), m.req.CloneDir)
	if red != nil {
		t.Fatal(red.Why)
	}
	defer lock.Unlock()
	m.merge(head)
	m.failed(".lock")
}

// A git that cannot do merge-tree --write-tree (before 2.38) is a failure with git's own line.
func TestMergeFailsOnMergeTreeError(t *testing.T) {
	m, head := readyMerge(t)
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	stubScript(t, m.bin, "git", "a git that does not know merge-tree --write-tree",
		"#!/bin/sh\ncase \" $* \" in *\" merge-tree \"*) echo 'usage: git merge-tree' >&2; exit 129;; esac\nexec "+real+" \"$@\"\n")
	m.merge(head)
	m.failed("merge-tree")
}

// A squash that conflicts with the default branch is a verdict: a Teruggegeven.
func TestMergeConflictIsReturned(t *testing.T) {
	m := newMergeFix(t)
	m.reviewedBase(doc("X", "g"))
	m.mainEdit(wfDir+"ci.yml", doc("Y", "g"))
	head := m.commit("fragments/396.md", "- fragment\n")
	m.originAt(head)
	m.startMerge(head)
	m.merge(head)
	m.refused(StepMerge, "conflicts")
}

// A PR aimed at another branch than the default branch, or at none the forge names, is never
// merged, also when it is moved there after the first try.
func TestMergeRefusesOtherBase(t *testing.T) {
	for _, base := range []string{"release", ""} {
		t.Run("aimed at "+base, func(t *testing.T) {
			m, head := readyMerge(t)
			m.forge.prs[0].BaseRef = base
			m.merge(head)
			m.refused(StepRoute, "default branch")
		})
	}
	t.Run("moved before the second try", func(t *testing.T) {
		m, head := readyMerge(t)
		m.merger.errs = []error{forge.ErrHeadMoved}
		m.merger.onMerge = func() { m.forge.prs[0].BaseRef = "release" }
		m.merge(head)
		if len(m.merger.calls) != 1 {
			t.Errorf("merges = %v, want only the first try", m.merger.calls)
		}
		body := m.forge.last(t)
		if !strings.Contains(body, "release") {
			t.Errorf("the Teruggegeven does not name the branch:\n%s", body)
		}
		wantClosed(t, m.row(), runs.Returned)
	})
}

// A forge that cannot be read before the second try is a failure to check, not a verdict: the row
// closes as start_failed without a comment, after the one merge call that was made.
func TestMergeFailsOnPRReadBeforeSecondTry(t *testing.T) {
	m, head := readyMerge(t)
	m.merger.errs = []error{forge.ErrHeadMoved}
	m.merger.onMerge = func() { m.forge.prsErr = errors.New("api down") }
	m.merge(head)
	row := m.row()
	wantClosed(t, row, runs.StartFailed)
	if !strings.Contains(row.Reason, "api down") || len(m.forge.posted) != 0 || len(m.merger.calls) != 1 {
		t.Errorf("reason %q, posted %q, merges %v; want the cause, no comment, one merge", row.Reason, m.forge.posted, m.merger.calls)
	}
}
