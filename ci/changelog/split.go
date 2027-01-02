package main

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// branchRef is the ref of a release branch: origin's when it exists, else the local one.
func branchRef(root, branch string) string {
	ref := "refs/remotes/origin/" + branch
	if _, err := gitOut(root, "rev-parse", "--verify", "-q", ref); err != nil {
		return "refs/heads/" + branch
	}
	return ref
}

// branchFragments lists the fragment names that changelog.d/ holds on a branch.
func branchFragments(root, branch string) (map[string]bool, error) {
	out, err := gitOut(root, "ls-tree", "--name-only", branchRef(root, branch), fragmentDir+"/")
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, p := range strings.Fields(out) {
		set[path.Base(p)] = true
	}
	return set, nil
}

// openBranches lists the release branches without a `vX.Y.0` tag, highest first.
func openBranches(tags, branches []string) []string {
	var open []string
	for _, b := range branches {
		m := branchRe.FindStringSubmatch(b)
		if m != nil && !contains(tags, fmt.Sprintf("v%s.%s.0", m[1], m[2])) {
			open = append(open, b)
		}
	}
	for i := range open {
		for j := i + 1; j < len(open); j++ {
			a, b := branchRe.FindStringSubmatch(open[i]), branchRe.FindStringSubmatch(open[j])
			if atoi(b[1]) > atoi(a[1]) || atoi(b[1]) == atoi(a[1]) && atoi(b[2]) > atoi(a[2]) {
				open[i], open[j] = open[j], open[i]
			}
		}
	}
	return open
}

// countFresh counts the releasable fragments that no release shipped and no open, not superseded
// release branch holds yet.
func countFresh(root string, tags, branches []string, frags []fragment) (int, error) {
	released, err := releasedFragments(root)
	if err != nil {
		return 0, err
	}
	onBranch, err := fragmentsOnLiveBranches(root, tags, branches)
	if err != nil {
		return 0, err
	}
	fresh := 0
	for _, f := range frags {
		name := filepath.Base(f.path)
		if contains(releasable, f.typ) && !released[name] && !onBranch[name] {
			fresh++
		}
	}
	return fresh, nil
}

// fragmentsOnLiveBranches is the set of fragment names on the open release branches. A superseded
// branch gets no release any more, so what it holds is not shipped by it and is left out.
func fragmentsOnLiveBranches(root string, tags, branches []string) (map[string]bool, error) {
	held := map[string]bool{}
	for _, b := range openBranches(tags, branches) {
		m := branchRe.FindStringSubmatch(b)
		if higherFinalLine(tags, atoi(m[1]), atoi(m[2])) {
			continue
		}
		names, err := branchFragments(root, b)
		if err != nil {
			return nil, err
		}
		for n := range names {
			held[n] = true
		}
	}
	return held, nil
}

// decideSplit says what a split run at now does for kind (minor or major): `split <branch> <rc-tag>`
// for a new release branch, or `skip <reason>`. A minor split cuts the branch of now's ISO week,
// once per week, in the first run that finds a releasable fragment on main that is on no open
// release branch yet; a major split names the next major and has no week check.
func decideSplit(root, kind string, now time.Time) (string, error) {
	tags, err := allTags(root)
	if err != nil {
		return "", err
	}
	branches, err := releaseBranches(root)
	if err != nil {
		return "", err
	}
	var branch string
	if kind == "minor" {
		branch = calverBranch(now)
		b := calverBase(now)
		if contains(branches, branch) || contains(tags, fmt.Sprintf("v%d.%d.0", b[0], b[1])) {
			return "skip already cut this week (" + branch + ")", nil
		}
	}
	frags, err := readFragments(filepath.Join(root, fragmentDir))
	if err != nil {
		return "", err
	}
	fresh, err := countFresh(root, tags, branches, frags)
	if err != nil {
		return "", err
	}
	if fresh == 0 {
		return "skip no releasable fragment that is not in a release branch yet", nil
	}
	if kind == "minor" {
		if err := refuseNotHigher(calverBase(now), tags, branches); err != nil {
			return "", err
		}
	} else {
		version, err := nextTag(kind, "", tags, branches)
		if err != nil {
			return "", err
		}
		v, _ := parseTag(version)
		branch = fmt.Sprintf("release/v%d.%d", v[0], v[1])
	}
	rc, err := nextTag("rc", branch, tags, append(branches, branch))
	if err != nil {
		return "", err
	}
	return "split " + branch + " " + rc, nil
}

// refuseNotHigher is a releaseError when the week line base (vX.Y.0) is not above the highest
// `vX.Y.Z` tag or release branch, so a clock that runs behind never cuts a lower version.
func refuseNotHigher(base [2]int, tags, branches []string) error {
	week := [3]int{base[0], base[1], 0}
	above := func(v [3]int) bool {
		return v[0] > week[0] || v[0] == week[0] && (v[1] > week[1] || v[1] == week[1] && v[2] >= week[2])
	}
	name := fmt.Sprintf("v%d.%d.0", base[0], base[1])
	if v, ok := highestFinal(tags); ok && above(v) {
		return &releaseError{msg: fmt.Sprintf("week version %s is not higher than tag v%d.%d.%d; refusing to split", name, v[0], v[1], v[2])}
	}
	for _, b := range branches {
		if m := branchRe.FindStringSubmatch(b); m != nil && above([3]int{atoi(m[1]), atoi(m[2]), 0}) {
			return &releaseError{msg: fmt.Sprintf("week version %s is not higher than branch %s; refusing to split", name, b)}
		}
	}
	return nil
}
