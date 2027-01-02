package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// fragA is the fragment most split fixtures start with; cutDay270104 is the verdict that cuts
// the branch of 2027-01-04.
const (
	fragA        = "a.md"
	cutDay270104 = "split release/v0.270104 v0.270104.0-rc.1\n"
)

func addFragment(t *testing.T, root, name, typ string) {
	t.Helper()
	write(t, filepath.Join(root, "changelog.d", name), "---\ntype: "+typ+"\n---\n"+name+" text.\n")
	commit(t, root, "add "+name)
}

func TestSplitFirstTime(t *testing.T) {
	root := taggedRepo(t, map[string]string{fragA: "added"})
	code, stdout, stderr := runCLI("split", "--kind", "minor", "--now", "2027-01-04T09:00:00Z", "--root", root)
	if code != 0 || stdout != cutDay270104 || stderr != "" {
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

// dayRepo has tag v0.28.0 on main and the releasable fragment a.md.
func dayRepo(t *testing.T) string {
	t.Helper()
	root := taggedRepo(t, map[string]string{fragA: "fixed"})
	git(t, root, "tag", "v0.28.0")
	return root
}

func splitAt(t *testing.T, root, now string) (int, string, string) {
	t.Helper()
	return runCLI("split", "--kind", "minor", "--now", now, "--root", root)
}

func TestSplitCutsDayBranch(t *testing.T) {
	root := dayRepo(t)
	code, stdout, stderr := splitAt(t, root, "2027-01-04T09:00:00Z")
	if code != 0 || stdout != cutDay270104 || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestSplitSecondRunSameDaySkips(t *testing.T) {
	root := dayRepo(t)
	git(t, root, "update-ref", "refs/remotes/origin/release/v0.270104", "HEAD")
	addFragment(t, root, "b.md", "fixed")
	code, stdout, _ := splitAt(t, root, "2027-01-04T23:17:00Z")
	if code != 0 || !strings.HasPrefix(stdout, "skip ") || !strings.Contains(stdout, "already cut today") {
		t.Fatalf("code=%d stdout=%q, want skip already cut today", code, stdout)
	}
}

func TestSplitCatchesUpLaterInTheDay(t *testing.T) {
	root := taggedRepo(t, map[string]string{fragA: "internal"})
	git(t, root, "tag", "v0.28.0")
	if _, stdout, _ := splitAt(t, root, "2027-01-04T09:00:00Z"); !strings.HasPrefix(stdout, "skip ") {
		t.Fatalf("morning without fragment: stdout=%q, want skip", stdout)
	}
	addFragment(t, root, "b.md", "fixed")
	code, stdout, stderr := splitAt(t, root, "2027-01-04T18:17:00Z")
	if code != 0 || stdout != cutDay270104 || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestSplitDayWithoutFragmentsSkips(t *testing.T) {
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
	root := dayRepo(t)
	git(t, root, "branch", "release/v0.270104")
	git(t, root, "tag", "-a", "-m", "rc", "v0.270104.0-rc.1", "release/v0.270104")
	addFragment(t, root, "b.md", "fixed")
	tagBefore := refState(t, root, "refs/tags/v0.270104.0-rc.1")
	tipBefore := git(t, root, "rev-parse", "release/v0.270104")
	code, stdout, stderr := splitAt(t, root, "2027-01-05T09:00:00Z")
	if code != 0 || stdout != "split release/v0.270105 v0.270105.0-rc.1\n" || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if after := refState(t, root, "refs/tags/v0.270104.0-rc.1"); after != tagBefore || tagBefore == "" {
		t.Errorf("rc.1 of v0.270104 changed: %q -> %q", tagBefore, after)
	}
	if after := git(t, root, "rev-parse", "release/v0.270104"); after != tipBefore {
		t.Errorf("tip of release/v0.270104 moved: %s -> %s", tipBefore, after)
	}
}

// A fragment that is on any open release branch is not fresh, also when that branch is not the
// highest open one: release/v0.270104 got c.md as a fix, main got it later, release/v0.270105 lacks it.
func TestSplitFragmentOnOlderOpenBranchIsNotFresh(t *testing.T) {
	root := dayRepo(t)
	git(t, root, "checkout", "-q", "-b", "release/v0.270104")
	addFragment(t, root, "c.md", "fixed")
	git(t, root, "checkout", "-q", "main")
	addFragment(t, root, "b.md", "fixed")
	git(t, root, "branch", "release/v0.270105")
	addFragment(t, root, "c.md", "fixed")
	code, stdout, _ := splitAt(t, root, "2027-01-06T09:00:00Z")
	if code != 0 || !strings.HasPrefix(stdout, "skip ") {
		t.Fatalf("code=%d stdout=%q, want skip", code, stdout)
	}
}

// An open branch below the highest final tag is superseded and gets no more releases: its
// fragment, also on main, is still work for the next cut.
func TestSplitSupersededBranchFragmentIsFresh(t *testing.T) {
	root := dayRepo(t)
	git(t, root, "checkout", "-q", "-b", "release/v0.270104")
	addFragment(t, root, "c.md", "fixed")
	git(t, root, "checkout", "-q", "main")
	addFragment(t, root, "c.md", "fixed")
	git(t, root, "tag", "v0.270105.0")
	code, stdout, _ := splitAt(t, root, "2027-01-06T09:00:00Z")
	if code != 0 || !strings.HasPrefix(stdout, "split release/v0.270106 ") {
		t.Fatalf("code=%d stdout=%q, want a cut of release/v0.270106", code, stdout)
	}
}

func TestSplitRefusesLowerVersion(t *testing.T) {
	root := dayRepo(t)
	git(t, root, "tag", "v0.270108.0")
	code, stdout, stderr := splitAt(t, root, "2027-01-04T09:00:00Z")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "v0.270108.0") {
		t.Fatalf("code=%d stdout=%q stderr=%q, want 1 naming v0.270108.0", code, stdout, stderr)
	}
}

func TestSplitRefusesBelowReleaseBranch(t *testing.T) {
	root := dayRepo(t)
	git(t, root, "branch", "release/v0.270108")
	addFragment(t, root, "b.md", "fixed")
	code, _, stderr := splitAt(t, root, "2027-01-04T09:00:00Z")
	if code != 1 || !strings.Contains(stderr, "release/v0.270108") {
		t.Fatalf("code=%d stderr=%q, want 1 naming release/v0.270108", code, stderr)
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
	root := dayRepo(t)
	code, stdout, stderr := splitAt(t, root, "2026-12-31T23:17:00Z")
	if code != 0 || stdout != "split release/v0.261231 v0.261231.0-rc.1\n" {
		t.Fatalf("31 December: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	git(t, root, "branch", "release/v0.261231")
	addFragment(t, root, "b.md", "fixed")
	code, stdout, stderr = splitAt(t, root, "2027-01-01T00:17:00Z")
	if code != 0 || stdout != "split release/v0.270101 v0.270101.0-rc.1\n" {
		t.Fatalf("1 January: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	for _, pair := range [][2]string{
		{"v0.270101.0", "v0.261231.0"},
		{"v0.270201.0", "v0.270131.0"},
		{"v0.270101.0-rc.1", "v0.31.0-dev.3"},
	} {
		if !versionAbove(t, pair[0], pair[1]) {
			t.Errorf("%s does not sort above %s", pair[0], pair[1])
		}
	}
}

// The one week branch that was cut before the train went daily, release/v0.2653, stays open and
// does not block the first day cut.
func TestSplitDayAfterWeekBranch(t *testing.T) {
	root := dayRepo(t)
	git(t, root, "branch", "release/v0.2653")
	git(t, root, "tag", "v0.2653.0-rc.1")
	addFragment(t, root, "b.md", "fixed")
	code, stdout, stderr := splitAt(t, root, "2027-01-04T09:00:00Z")
	if code != 0 || stdout != cutDay270104 || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !versionAbove(t, "v0.270104.0-rc.1", "v0.2653.0") {
		t.Error("the first day version does not sort above v0.2653.0")
	}
}

func TestSplitInvalidNow(t *testing.T) {
	root := dayRepo(t)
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
