package pusher

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// treeIDRe is a full object id on a line of its own: 40 hex (sha1) or 64 hex (sha256).
var treeIDRe = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// mergeTree is the tree of `git merge-tree --write-tree m h` in clone. conflict is true when git
// exited 1 and printed a tree-id; both objects are checked beforehand, so an unknown object, an
// old git without --write-tree (exit 129) or any other failure is an error and never a conflict.
func mergeTree(ctx context.Context, clone, m, h string) (tree string, conflict bool, err error) {
	for _, rev := range []string{m, h} {
		if _, err := runGit(ctx, clone, nil, "rev-parse", "--verify", "-q", rev+"^{commit}"); err != nil {
			return "", false, fmt.Errorf("merge-tree: %s is not a commit in the clone: %w", rev, err)
		}
	}
	out, code, err := runGitStatus(ctx, clone, nil, "merge-tree", "--write-tree", "--no-messages", "--", m, h)
	first, _, _ := strings.Cut(out, "\n")
	first = strings.TrimSpace(first)
	switch {
	case err == nil:
		if !treeIDRe.MatchString(first) {
			return "", false, fmt.Errorf("merge-tree printed %q, not a tree-id", first)
		}
		return first, false, nil
	case code == 1 && treeIDRe.MatchString(first):
		return first, true, nil
	}
	return "", false, err
}
