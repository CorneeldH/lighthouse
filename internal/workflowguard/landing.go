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
	out, err := git("merge-base", m, r)
	if err != nil {
		return Result{}, fmt.Errorf("no merge-base of %s and %s: %w", m, r, err)
	}
	base := strings.TrimSpace(out)
	if base == "" {
		return Result{}, fmt.Errorf("no merge-base of %s and %s", m, r)
	}
	out, err = git("diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--name-only", "-z", m, t, "--", Dir)
	if err != nil {
		return Result{}, fmt.Errorf("cannot diff %s and %s: %w", m, t, err)
	}
	landing := make([]string, 0)
	for p := range pathsIn(out) {
		landing = append(landing, p)
	}
	sort.Strings(landing)
	res := Result{Landing: landing, Deviating: []Deviation{}}
	for _, p := range landing {
		versions := map[string]string{}
		for _, rev := range []string{t, h, r, m, base} {
			v, err := version(git, rev, p)
			if err != nil {
				return Result{}, err
			}
			versions[rev] = v
		}
		switch {
		case versions[t] != versions[h] || versions[h] != versions[r]:
			res.Deviating = append(res.Deviating, Deviation{p, ReasonNotReviewed})
		case versions[m] != versions[base]:
			res.Deviating = append(res.Deviating, Deviation{p, ReasonMainMoved})
		}
	}
	return res, nil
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
