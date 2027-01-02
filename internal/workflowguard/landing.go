package workflowguard

import (
	"fmt"
	"sort"
	"strings"
)

// The reasons a landing path deviates.
const (
	// ReasonNotReviewed: the version that lands is not the version the branch was reviewed with
	// (rule 1: version(T) differs from version(H) or from version(R)).
	ReasonNotReviewed = "not-reviewed"
	// ReasonMainMoved: main changed the path since the review, so the squash would undo or
	// combine with it (rule 2: version(M) differs from version(base(R))).
	ReasonMainMoved = "main-moved"
)

// Deviation is a landing path that was not reviewed as it lands, with the rule that failed.
type Deviation struct{ Path, Reason string }

// Result is the measurement of Landing.
type Result struct {
	// Landing are the paths under Dir whose version in M differs from the one in T, sorted: what
	// the squash changes in main.
	Landing []string
	// Deviating is the subset of Landing that was not reviewed as it lands, sorted by path.
	Deviating []Deviation
}

// Landing measures what squashing h onto m brings into main under Dir. r is the last pushed
// (reviewed) sha, h the head of the PR, m the default branch and t the tree of the squash, as
// `git merge-tree --write-tree m h` gives it. A path lands when its version (mode and blob) in m
// differs from t. A landing path deviates unless both hold: t, h and r have the same version of
// it (reviewed as it lands), and m has the version it had at merge-base(m, r) (main did not move
// on it since the review). Rule 1 takes precedence in the reason. An empty argument or a git
// failure is an error, never "no deviation".
func Landing(git Git, r, h, m, t string) (Result, error) {
	for name, v := range map[string]string{"r": r, "h": h, "m": m, "t": t} {
		if strings.TrimSpace(v) == "" {
			return Result{}, fmt.Errorf("cannot measure what lands: %s is empty", name)
		}
	}
	base, err := mergeBase(git, m, r)
	if err != nil {
		return Result{}, err
	}
	landing, err := landingPaths(git, m, t)
	if err != nil {
		return Result{}, err
	}
	res := Result{Landing: landing, Deviating: []Deviation{}}
	for _, p := range landing {
		reason, err := deviation(git, p, revs{r: r, h: h, m: m, t: t, base: base})
		if err != nil {
			return Result{}, err
		}
		if reason != "" {
			res.Deviating = append(res.Deviating, Deviation{p, reason})
		}
	}
	return res, nil
}

// revs are the revisions a path is compared in.
type revs struct{ r, h, m, t, base string }

// mergeBase is merge-base(m, r), which must exist.
func mergeBase(git Git, m, r string) (string, error) {
	out, err := git("merge-base", m, r)
	if err != nil {
		return "", fmt.Errorf("no merge-base of %s and %s: %w", m, r, err)
	}
	base := strings.TrimSpace(out)
	if base == "" {
		return "", fmt.Errorf("no merge-base of %s and %s", m, r)
	}
	return base, nil
}

// landingPaths are the paths under Dir in which m and t differ, sorted.
func landingPaths(git Git, m, t string) ([]string, error) {
	out, err := git("diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--name-only", "-z", m, t, "--", Dir)
	if err != nil {
		return nil, fmt.Errorf("cannot diff %s and %s: %w", m, t, err)
	}
	landing := make([]string, 0)
	for p := range pathsIn(out) {
		landing = append(landing, p)
	}
	sort.Strings(landing)
	return landing, nil
}

// deviation is the reason path deviates, or "" when it was reviewed as it lands.
func deviation(git Git, path string, v revs) (string, error) {
	at := map[string]string{}
	for _, rev := range []string{v.t, v.h, v.r, v.m, v.base} {
		ver, err := version(git, rev, path)
		if err != nil {
			return "", err
		}
		at[rev] = ver
	}
	if at[v.t] != at[v.h] || at[v.h] != at[v.r] {
		return ReasonNotReviewed, nil
	}
	if at[v.m] != at[v.base] {
		return ReasonMainMoved, nil
	}
	return "", nil
}

// version is the mode and blob of path in rev; "" when the path does not exist there.
func version(git Git, rev, path string) (string, error) {
	out, err := git("--literal-pathspecs", "ls-tree", "-z", rev, "--", path)
	if err != nil {
		return "", fmt.Errorf("cannot read %s in %s: %w", path, rev, err)
	}
	var parts []string
	for _, entry := range strings.Split(out, "\x00") {
		if meta, _, ok := strings.Cut(entry, "\t"); ok {
			parts = append(parts, meta)
		}
	}
	return strings.Join(parts, "\n"), nil
}
