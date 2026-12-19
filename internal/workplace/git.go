package workplace

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/gitpath"
)

const gitTimeout = 30 * time.Second

// runGit runs git and turns a non-zero exit into an error: an unmeasurable
// worktree is never reported as clean.
func runGit(ctx context.Context, run Runner, args ...string) (string, error) {
	out, code, err := run(ctx, gitTimeout, "git", args...)
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[len(args)-1], err)
	}
	if code != 0 {
		return "", fmt.Errorf("git %s: exit code %d", strings.Join(args, " "), code)
	}
	return out, nil
}

// Dirty reports uncommitted changes, untracked files included.
// --no-optional-locks keeps status from refreshing the index of a worktree
// in which the user may be committing.
func Dirty(ctx context.Context, run Runner, path string) (bool, error) {
	out, err := runGit(ctx, run, "--no-optional-locks", "-C", path, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// ReadGitStand counts the changed files of the worktree by kind (untracked, added in the
// index, deleted in either column, the rest modified) and reads its last commit as
// "<short sha> <subject>". Measured is true once status succeeded; a repo without a commit has
// an empty LastCommit and no error. A git failure is an error, never a clean stand.
func ReadGitStand(ctx context.Context, run Runner, path string) (GitStand, error) {
	out, err := runGit(ctx, run, "--no-optional-locks", "-C", path, "status", "--porcelain")
	if err != nil {
		return GitStand{}, err
	}
	var s GitStand
	for _, line := range strings.Split(out, "\n") {
		if len(line) < 2 {
			continue
		}
		switch {
		case line[:2] == "??":
			s.Untracked++
		case line[0] == 'A':
			s.Added++
		case line[0] == 'D' || line[1] == 'D':
			s.Deleted++
		default:
			s.Modified++
		}
	}
	s.Measured = true
	if _, code, err := run(ctx, gitTimeout, "git", "-C", path, "rev-parse", "--verify", "-q", "HEAD"); err != nil || code != 0 {
		return s, nil
	}
	log, err := runGit(ctx, run, "-C", path, "log", "-1", "--format=%h %s")
	if err != nil {
		return s, nil
	}
	s.LastCommit = strings.TrimSpace(log)
	return s, nil
}

// Unpushed reports commits that exist on no origin ref. A branch that was never
// pushed counts. mergedHead is the head SHA of the issue's merged PR, or ""
// when unknown: every PR is squash-merged and GitHub deletes the head branch,
// so after fetch --prune no commit of the branch is on a remote ref any more.
// Without this exception every finished workspace would stay.
func Unpushed(ctx context.Context, run Runner, path, mergedHead string) (bool, error) {
	if mergedHead != "" {
		merged, err := inMergedPR(ctx, run, path, mergedHead)
		if err != nil {
			return false, err
		}
		if merged {
			return false, nil
		}
	}
	out, err := runGit(ctx, run, "-C", path, "rev-list", "--count", "HEAD", "--not", "--remotes=origin")
	if err != nil {
		return false, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return false, fmt.Errorf("git rev-list: unexpected output %q", out)
	}
	return n > 0, nil
}

// inMergedPR reports whether HEAD is mergedHead or one of its ancestors. Those commits are in
// the merged PR, also when the PR got commits from elsewhere after the last one of this
// workspace. A mergedHead this clone lacks is fetched first: GitHub serves it through
// refs/pull/N/head. When that fails the answer is an error, never a guess.
func inMergedPR(ctx context.Context, run Runner, path, mergedHead string) (bool, error) {
	head, err := runGit(ctx, run, "-C", path, "rev-parse", "HEAD")
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(head) == mergedHead {
		return true, nil
	}
	_, code, err := run(ctx, gitTimeout, "git", "-C", path, "cat-file", "-e", mergedHead+"^{commit}")
	if err != nil {
		return false, fmt.Errorf("git cat-file: %w", err)
	}
	if code != 0 {
		if _, err := runGit(ctx, run, "-C", path, "fetch", "--no-tags", "origin", mergedHead); err != nil {
			return false, fmt.Errorf("merged PR head %s: %w", mergedHead, err)
		}
	}
	_, code, err = run(ctx, gitTimeout, "git", "-C", path, "merge-base", "--is-ancestor", "HEAD", mergedHead)
	if err != nil {
		return false, fmt.Errorf("git merge-base: %w", err)
	}
	switch code {
	case 0:
		return true, nil
	case 1:
		return false, nil
	default:
		return false, fmt.Errorf("git merge-base --is-ancestor: exit code %d", code)
	}
}

// MergeHead returns the SHA of the merge the worktree is in the middle of, or "" when there is
// none. Only exit code 1 of rev-parse means "no MERGE_HEAD"; any other failure is an error.
func MergeHead(ctx context.Context, run Runner, path string) (string, error) {
	out, code, err := run(ctx, gitTimeout, "git", "--no-optional-locks", "-C", path, "rev-parse", "-q", "--verify", "MERGE_HEAD")
	if err != nil {
		return "", fmt.Errorf("git rev-parse MERGE_HEAD: %w", err)
	}
	switch code {
	case 0:
		return strings.TrimSpace(out), nil
	case 1:
		return "", nil
	}
	return "", fmt.Errorf("git rev-parse MERGE_HEAD: exit code %d", code)
}

// MergeOnlyDirt reports true when everything dirty in the worktree comes from the unfinished
// merge of mergeHead: no untracked file, and every path that differs from HEAD is also a path
// the merge brings in (merge base to mergeHead, three dots). A path changed only on the
// branch is the user's own edit and makes it false. Without rename detection a rename counts
// as both of its paths, so neither hides behind the other.
func MergeOnlyDirt(ctx context.Context, run Runner, path, mergeHead string) (bool, error) {
	untracked, err := runGit(ctx, run, "--no-optional-locks", "-C", path, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(untracked) != "" {
		return false, nil
	}
	dirty, err := runGit(ctx, run, "--no-optional-locks", "-C", path, "diff", "--no-renames", "--name-only", "HEAD")
	if err != nil {
		return false, err
	}
	brought, err := runGit(ctx, run, "--no-optional-locks", "-C", path, "diff", "--no-renames", "--name-only", "HEAD..."+mergeHead)
	if err != nil {
		return false, err
	}
	inMerge := map[string]bool{}
	for _, p := range strings.Split(brought, "\n") {
		inMerge[p] = true
	}
	for _, p := range strings.Split(dirty, "\n") {
		if p != "" && !inMerge[p] {
			return false, nil
		}
	}
	return true, nil
}

// OnOrigin reports true when sha is reachable from a ref of origin, so nothing is lost when
// the local copy goes.
func OnOrigin(ctx context.Context, run Runner, path, sha string) (bool, error) {
	out, err := runGit(ctx, run, "--no-optional-locks", "-C", path, "rev-list", "--count", sha, "--not", "--remotes=origin")
	if err != nil {
		return false, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return false, fmt.Errorf("git rev-list: unexpected output %q", out)
	}
	return n == 0, nil
}

// requireToplevel is an error unless path is the toplevel of its own worktree, compared after
// filepath.EvalSymlinks. A directory whose .git link is gone lies in the worktree of an
// enclosing repo, and git -C on it would act on that repo.
func requireToplevel(ctx context.Context, run Runner, path string) error {
	out, err := runGit(ctx, run, "-C", path, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	want, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("worktree %s: %w", path, err)
	}
	top, err := filepath.EvalSymlinks(gitpath.Native(out))
	if err != nil {
		return fmt.Errorf("toplevel of %s: %w", path, err)
	}
	if top != want {
		return fmt.Errorf("%s is not a worktree toplevel", path)
	}
	return nil
}

// octopusMerge reports whether the unfinished merge at path has more than one head. The
// MERGE_HEAD file of the worktree then holds one line per head, and rev-parse MERGE_HEAD
// names only the first.
func octopusMerge(ctx context.Context, run Runner, path string) (bool, error) {
	out, err := runGit(ctx, run, "-C", path, "rev-parse", "--git-path", "MERGE_HEAD")
	if err != nil {
		return false, err
	}
	file := gitpath.Native(out)
	if !filepath.IsAbs(file) {
		file = filepath.Join(path, file)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return false, fmt.Errorf("read MERGE_HEAD: %w", err)
	}
	return len(strings.Fields(string(data))) > 1, nil
}
