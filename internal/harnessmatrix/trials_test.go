package harnessmatrix

import (
	"os/exec"
	"strings"
	"testing"
)

func repoRootForTest(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func status(t *testing.T, root string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "status", "--porcelain").Output()
	if err != nil {
		t.Fatalf("git status: %v", err)
	}
	return string(out)
}

func findResult(t *testing.T, rs []Result, boundary, kind string) Result {
	t.Helper()
	for _, r := range rs {
		if r.Boundary == boundary && r.Kind == kind {
			return r
		}
	}
	t.Fatalf("no result for %s/%s", boundary, kind)
	return Result{}
}

func TestTrialsRunInTempRepo(t *testing.T) {
	root := repoRootForTest(t)
	before := status(t, root)
	rs := RunAll(root)
	if after := status(t, root); after != before {
		t.Fatalf("RunAll touched the working repo:\nbefore %q\nafter  %q", before, after)
	}
	for _, b := range Boundaries() {
		for _, kind := range []string{"positive", "negative"} {
			findResult(t, rs, b.Name, kind)
		}
	}
	for _, r := range rs {
		if r.Err != "" {
			t.Errorf("%s/%s trial error: %s", r.Boundary, r.Kind, r.Err)
		}
	}
}

func TestNegativeTrialMainCommit(t *testing.T) {
	r := findResult(t, RunAll(repoRootForTest(t)), "main-commit-gate", "negative")
	if r.Held {
		t.Fatalf("a plain commit on main must succeed outside Claude Code: %+v", r)
	}
	if !r.Executed || r.Err != "" {
		t.Fatalf("trial must run without error: %+v", r)
	}
	if !strings.Contains(r.Evidence, "git commit") {
		t.Errorf("evidence lacks the git output: %q", r.Evidence)
	}
}

func declaredSecretScan(r Result) bool {
	return !r.Executed && r.Held && strings.Contains(r.Evidence, "pull_request")
}

func passedWithFragment(r Result) bool { return r.Executed && r.Held && r.Err == "" }

func refusedWithMessage(r Result) bool {
	return passedWithFragment(r) && strings.Contains(r.Evidence, "no new fragment")
}

func TestPositiveTrialCI(t *testing.T) {
	rs := RunAll(repoRootForTest(t))
	pos := findResult(t, rs, "changelog-fragment", "positive")
	neg := findResult(t, rs, "changelog-fragment", "negative")
	ss := findResult(t, rs, "secret-scan", "positive")
	if !declaredSecretScan(ss) || !strings.Contains(ss.Evidence, "lighthouse-secret-scan.yml") {
		t.Errorf("secret-scan must be declared and name file and trigger: %+v", ss)
	}
	if pos.Unavailable || neg.Unavailable {
		t.Skip("no go toolchain: changelog trial unavailable")
	}
	if !passedWithFragment(pos) {
		t.Errorf("a commit with a fragment must pass the check: %+v", pos)
	}
	if !refusedWithMessage(neg) {
		t.Errorf("a commit without a fragment must be refused with the fragment message: %+v", neg)
	}
}

func TestLayerNonePositiveIsAbsenceCheck(t *testing.T) {
	r := findResult(t, RunAll(repoRootForTest(t)), "worktree-check", "positive")
	if r.Held {
		t.Errorf("absence check is no evidence of a layer: %+v", r)
	}
	if !strings.Contains(r.Evidence, "absence check") {
		t.Errorf("evidence must say absence check: %q", r.Evidence)
	}
}

func TestWorkflowTriggers(t *testing.T) {
	got := workflowTriggers("name: x\non:\n  pull_request:\n  push:\njobs:\n  a:\n    on: no\n")
	if strings.Join(got, ",") != "pull_request,push" {
		t.Errorf("got %v", got)
	}
	if got := workflowTriggers("on: [push]\njobs: {}\n"); strings.Join(got, ",") != "push" {
		t.Errorf("inline: %v", got)
	}
}
