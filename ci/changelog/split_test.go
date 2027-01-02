package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// fragA is the fragment most split fixtures start with; cutWeek2701 is the verdict that cuts
// the branch of ISO week 2027-W01.
const (
	fragA       = "a.md"
	cutWeek2701 = "split release/v0.2701 v0.2701.0-rc.1\n"
)

func addFragment(t *testing.T, root, name, typ string) {
	t.Helper()
	write(t, filepath.Join(root, "changelog.d", name), "---\ntype: "+typ+"\n---\n"+name+" text.\n")
	commit(t, root, "add "+name)
}

func TestSplitFirstTime(t *testing.T) {
	root := taggedRepo(t, map[string]string{fragA: "added"})
	code, stdout, stderr := runCLI("split", "--kind", "minor", "--now", "2027-01-04T09:00:00Z", "--root", root)
	if code != 0 || stdout != cutWeek2701 || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, _ = runCLI("split", "--kind", "major", "--now", "2027-01-04T09:00:00Z", "--root", root)
	if code != 0 || stdout != "split release/v1.0 v1.0.0-rc.1\n" {
		t.Fatalf("major: code=%d stdout=%q", code, stdout)
	}
}

func TestSplitSkipsWithoutReleasableFragment(t *testing.T) {
	root := taggedRepo(t, map[string]string{fragA: "internal"})
	code, stdout, _ := runCLI("split", "--kind", "minor", "--now", "2027-01-04T09:00:00Z", "--root", root)
	if code != 0 || !strings.HasPrefix(stdout, "skip ") {
		t.Fatalf("code=%d stdout=%q, want skip", code, stdout)
	}
}

func TestSplitSkipsFragmentAlreadyReleased(t *testing.T) {
	root := taggedRepo(t, map[string]string{fragA: "added"})
	git(t, root, "checkout", "-q", "-b", "release/v0.2")
	releaseCommit(t, root, "v0.2.0", []string{fragA}, true)
	git(t, root, "checkout", "-q", "main")
	code, stdout, _ := runCLI("split", "--kind", "minor", "--now", "2027-01-04T09:00:00Z", "--root", root)
	if code != 0 || !strings.HasPrefix(stdout, "skip ") {
		t.Fatalf("code=%d stdout=%q, want skip", code, stdout)
	}
}

// weekRepo has tag v0.28.0 on main and the releasable fragment a.md.
func weekRepo(t *testing.T) string {
	t.Helper()
	root := taggedRepo(t, map[string]string{fragA: "fixed"})
	git(t, root, "tag", "v0.28.0")
	return root
}

func splitAt(t *testing.T, root, now string) (int, string, string) {
	t.Helper()
	return runCLI("split", "--kind", "minor", "--now", now, "--root", root)
}

func TestSplitCutsWeekBranch(t *testing.T) {
	root := weekRepo(t)
	code, stdout, stderr := splitAt(t, root, "2027-01-04T09:00:00Z")
	if code != 0 || stdout != cutWeek2701 || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestSplitSecondRunSameWeekSkips(t *testing.T) {
	root := weekRepo(t)
	git(t, root, "update-ref", "refs/remotes/origin/release/v0.2701", "HEAD")
	addFragment(t, root, "b.md", "fixed")
	code, stdout, _ := splitAt(t, root, "2027-01-08T09:00:00Z")
	if code != 0 || !strings.HasPrefix(stdout, "skip ") || !strings.Contains(stdout, "already cut this week") {
		t.Fatalf("code=%d stdout=%q, want skip already cut this week", code, stdout)
	}
}

func TestSplitCatchesUpMidWeek(t *testing.T) {
	root := taggedRepo(t, map[string]string{fragA: "internal"})
	git(t, root, "tag", "v0.28.0")
	if _, stdout, _ := splitAt(t, root, "2027-01-04T09:00:00Z"); !strings.HasPrefix(stdout, "skip ") {
		t.Fatalf("monday without fragment: stdout=%q, want skip", stdout)
	}
	addFragment(t, root, "b.md", "fixed")
	code, stdout, stderr := splitAt(t, root, "2027-01-07T09:00:00Z")
	if code != 0 || stdout != cutWeek2701 || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestSplitWeekWithoutFragmentsSkips(t *testing.T) {
	root := taggedRepo(t, map[string]string{fragA: "internal"})
	git(t, root, "tag", "v0.28.0")
	code, stdout, _ := splitAt(t, root, "2027-01-04T09:00:00Z")
	if code != 0 || stdout != "skip no releasable fragment that is not in a release branch yet\n" {
		t.Fatalf("code=%d stdout=%q, want skip no releasable fragment", code, stdout)
	}
	if out := git(t, root, "branch", "--list", "release/*"); out != "" {
		t.Errorf("a branch appeared: %q", out)
	}
}

// refState is the object and creator date of a ref, to prove a run left it alone.
func refState(t *testing.T, root, ref string) string {
	t.Helper()
	return git(t, root, "for-each-ref", "--format=%(objectname) %(creatordate:iso-strict)", ref)
}

func TestSplitOlderRCInSoakUntouched(t *testing.T) {
	root := weekRepo(t)
	git(t, root, "branch", "release/v0.2701")
	git(t, root, "tag", "-a", "-m", "rc", "v0.2701.0-rc.1", "release/v0.2701")
	addFragment(t, root, "b.md", "fixed")
	tagBefore := refState(t, root, "refs/tags/v0.2701.0-rc.1")
	tipBefore := git(t, root, "rev-parse", "release/v0.2701")
	code, stdout, stderr := splitAt(t, root, "2027-01-11T09:00:00Z")
	if code != 0 || stdout != "split release/v0.2702 v0.2702.0-rc.1\n" || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if after := refState(t, root, "refs/tags/v0.2701.0-rc.1"); after != tagBefore || tagBefore == "" {
		t.Errorf("rc.1 of v0.2701 changed: %q -> %q", tagBefore, after)
	}
	if after := git(t, root, "rev-parse", "release/v0.2701"); after != tipBefore {
		t.Errorf("tip of release/v0.2701 moved: %s -> %s", tipBefore, after)
	}
}

// A fragment that is on any open release branch is not fresh, also when that branch is not the
// highest open one: release/v0.2701 got c.md as a fix, main got it later, release/v0.2702 lacks it.
func TestSplitFragmentOnOlderOpenBranchIsNotFresh(t *testing.T) {
	root := weekRepo(t)
	git(t, root, "checkout", "-q", "-b", "release/v0.2701")
	addFragment(t, root, "c.md", "fixed")
	git(t, root, "checkout", "-q", "main")
	addFragment(t, root, "b.md", "fixed")
	git(t, root, "branch", "release/v0.2702")
	addFragment(t, root, "c.md", "fixed")
	code, stdout, _ := splitAt(t, root, "2027-01-18T09:00:00Z")
	if code != 0 || !strings.HasPrefix(stdout, "skip ") {
		t.Fatalf("code=%d stdout=%q, want skip", code, stdout)
	}
}

// An open branch below the highest final tag is superseded and gets no more releases: its
// fragment, also on main, is still work for the next cut.
func TestSplitSupersededBranchFragmentIsFresh(t *testing.T) {
	root := weekRepo(t)
	git(t, root, "checkout", "-q", "-b", "release/v0.2701")
	addFragment(t, root, "c.md", "fixed")
	git(t, root, "checkout", "-q", "main")
	addFragment(t, root, "c.md", "fixed")
	git(t, root, "tag", "v0.2702.0")
	code, stdout, _ := splitAt(t, root, "2027-01-18T09:00:00Z")
	if code != 0 || !strings.HasPrefix(stdout, "split release/v0.2703 ") {
		t.Fatalf("code=%d stdout=%q, want a cut of release/v0.2703", code, stdout)
	}
}

func TestSplitRefusesLowerVersion(t *testing.T) {
	root := weekRepo(t)
	git(t, root, "tag", "v0.2705.0")
	code, stdout, stderr := splitAt(t, root, "2027-01-04T09:00:00Z")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "v0.2705.0") {
		t.Fatalf("code=%d stdout=%q stderr=%q, want 1 naming v0.2705.0", code, stdout, stderr)
	}
}

func TestSplitRefusesBelowReleaseBranch(t *testing.T) {
	root := weekRepo(t)
	git(t, root, "branch", "release/v0.2705")
	addFragment(t, root, "b.md", "fixed")
	code, _, stderr := splitAt(t, root, "2027-01-04T09:00:00Z")
	if code != 1 || !strings.Contains(stderr, "release/v0.2705") {
		t.Fatalf("code=%d stderr=%q, want 1 naming release/v0.2705", code, stderr)
	}
}

// versionAbove reports whether tag a sorts above tag b as semver: a pre-release sorts below its
// own base, the rest by number.
func versionAbove(t *testing.T, a, b string) bool {
	t.Helper()
	key := func(tag string) [4]int {
		if v, ok := parseTag(tag); ok {
			return [4]int{v[0], v[1], v[2], 1}
		}
		m := preTagRe.FindStringSubmatch(tag)
		if m == nil {
			t.Fatalf("not a version: %s", tag)
		}
		return [4]int{atoi(m[1]), atoi(m[2]), atoi(m[3]), 0}
	}
	ka, kb := key(a), key(b)
	for i := range ka {
		if ka[i] != kb[i] {
			return ka[i] > kb[i]
		}
	}
	return false
}

func TestSplitYearBoundarySortsAbove(t *testing.T) {
	root := weekRepo(t)
	code, stdout, stderr := splitAt(t, root, "2026-12-28T09:00:00Z")
	if code != 0 || stdout != "split release/v0.2653 v0.2653.0-rc.1\n" {
		t.Fatalf("week 53: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	git(t, root, "branch", "release/v0.2653")
	addFragment(t, root, "b.md", "fixed")
	code, stdout, stderr = splitAt(t, root, "2027-01-04T09:00:00Z")
	if code != 0 || stdout != cutWeek2701 {
		t.Fatalf("week 1: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	for _, pair := range [][2]string{
		{"v0.2701.0", "v0.2653.0"},
		{"v0.2653.0", "v0.28.0"},
		{"v0.2653.0", "v0.29.0-dev.3"},
		{"v0.2701.0-rc.1", "v0.29.0-dev.3"},
	} {
		if !versionAbove(t, pair[0], pair[1]) {
			t.Errorf("%s does not sort above %s", pair[0], pair[1])
		}
	}
}

func TestSplitInvalidNow(t *testing.T) {
	root := weekRepo(t)
	code, _, stderr := splitAt(t, root, "monday")
	if code == 0 || !strings.Contains(stderr, "invalid --now") {
		t.Fatalf("code=%d stderr=%q, want invalid --now", code, stderr)
	}
}

func TestSplitBadFragmentIsRed(t *testing.T) {
	root := taggedRepo(t, map[string]string{fragA: "bugfix"})
	if code, _, _ := runCLI("split", "--kind", "minor", "--now", "2027-01-04T09:00:00Z", "--root", root); code != 1 {
		t.Fatalf("code=%d, want 1", code)
	}
}
