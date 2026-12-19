package designmetrics

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/scheduled/safefs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// Runner runs one subprocess: workplace.ExecRunner for the CLI, env.Run in the job.
type Runner = workplace.Runner

// gitLimit bounds one git call.
const gitLimit = 2 * time.Minute

// Git runs hardened git commands in one directory.
type Git struct {
	run Runner
	dir string
}

// NewGit returns a Git that runs `git -C dir` through run.
func NewGit(run Runner, dir string) Git { return Git{run: run, dir: dir} }

// Do runs `git -C dir <args>` without hooks, fsmonitor, optional locks, quoted paths or pathspec
// magic. Output is returned untrimmed. An error names the subcommand and the exit code, never
// stderr or a path of this host.
func (g Git) Do(ctx context.Context, args ...string) (string, error) {
	if len(args) == 0 {
		return "", errors.New("git: no subcommand")
	}
	full := append([]string{"-C", g.dir, "--literal-pathspecs", "--no-optional-locks",
		"-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false", "-c", "core.quotePath=false"}, args...)
	out, code, err := g.run(ctx, gitLimit, "git", full...)
	if err != nil {
		return "", fmt.Errorf("git %s: %s", args[0], strings.ReplaceAll(safefs.Cause(err).Error(), g.dir, "<repo>"))
	}
	if code != 0 {
		return "", fmt.Errorf("git %s: exit code %d", args[0], code)
	}
	return out, nil
}

// Tree is the commit a measurement reads.
type Tree struct {
	Ref   string // origin/<branch>
	SHA   string
	Fresh bool // false when the fetch failed and SHA is the last known origin/<branch>
}

// ResolveTree fetches branch from origin and resolves origin/<branch>. A failed fetch is no error:
// the last known ref is used and Fresh is false. No such ref at all is an error.
func ResolveTree(ctx context.Context, g Git, branch string) (Tree, error) {
	if err := checkBranch(ctx, g, branch); err != nil {
		return Tree{}, err
	}
	ref := "origin/" + branch
	// The explicit refspec updates origin/<branch> whatever remote.origin.fetch says.
	_, fetchErr := g.Do(ctx, "fetch", "--quiet", "origin", "+refs/heads/"+branch+":refs/remotes/"+ref)
	// The full ref name: a local branch named origin/<branch> must never shadow the remote ref.
	out, err := g.Do(ctx, "rev-parse", "--verify", "--quiet", "refs/remotes/"+ref+"^{commit}")
	if err != nil {
		return Tree{}, fmt.Errorf("no ref %s: %w", ref, err)
	}
	return Tree{Ref: ref, SHA: strings.TrimSpace(out), Fresh: fetchErr == nil}, nil
}

// checkBranch rejects a branch that is empty, starts with a dash (it would be read as an option) or
// is no valid branch name. A bad branch is a config error, not a stale tree.
func checkBranch(ctx context.Context, g Git, branch string) error {
	if branch == "" || strings.HasPrefix(branch, "-") {
		return fmt.Errorf("invalid branch %q", branch)
	}
	if _, err := g.Do(ctx, "check-ref-format", "--branch", branch); err != nil {
		return fmt.Errorf("invalid branch %q: %w", branch, err)
	}
	return nil
}
