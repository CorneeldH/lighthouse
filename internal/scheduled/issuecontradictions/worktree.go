package issuecontradictions

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/scheduled/safefs"
)

// gitLimit bounds every git call on the workplace.
const gitLimit = 2 * time.Minute

// git runs `git -C dir <args>` through env.Run, without hooks or fsmonitor. Output is returned
// untrimmed. An error names the subcommand and the exit code, never stderr or a path of this host.
func git(ctx context.Context, env scheduled.Env, dir string, args ...string) (string, error) {
	out, code, err := env.Run(ctx, gitLimit, "git",
		append([]string{"-C", dir, "--literal-pathspecs", "--no-optional-locks", "-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false"}, args...)...)
	if err != nil {
		return "", fmt.Errorf("git %s: %s", args[0], strings.ReplaceAll(safefs.Cause(err).Error(), dir, "<repo>"))
	}
	if code != 0 {
		return "", fmt.Errorf("git %s: exit code %d", args[0], code)
	}
	return out, nil
}

// changedPaths are the paths of dir that git status shows against HEAD: tracked changes,
// deletions included, and untracked files that are not ignored.
func changedPaths(ctx context.Context, env scheduled.Env, dir string) ([]string, error) {
	diff, err := git(ctx, env, dir, "diff", "--name-only", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", "HEAD", "--")
	if err != nil {
		return nil, err
	}
	others, err := git(ctx, env, dir, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range strings.Split(diff+others, "\x00") {
		if p != "" && !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// readResult reads the result file of dir; a symlink or anything but a regular file is an error.
func readResult(dir string) ([]byte, error) {
	info, err := safefs.Stat(dir, resultPath)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: is not a regular file", resultPath)
	}
	b, err := os.ReadFile(filepath.Join(dir, resultPath))
	if err != nil {
		return nil, safefs.FileErr(resultPath, err)
	}
	return b, nil
}

// resultShown is nil when git status shows a non-blank result file in dir.
func resultShown(ctx context.Context, env scheduled.Env, dir string) error {
	paths, err := changedPaths(ctx, env, dir)
	if err != nil {
		return err
	}
	if !slices.Contains(paths, resultPath) {
		return fmt.Errorf("%s: git status does not show it (missing or ignored)", resultPath)
	}
	b, err := readResult(dir)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(b)) == "" {
		return fmt.Errorf("%s: is empty", resultPath)
	}
	return nil
}

// runID is the run id of the open run row of env.Schedule.Name in env.History, "" when there is
// none. Cleanup gets no Verdict, so it reads the id the gate recorded there.
func runID(env scheduled.Env) string {
	id := ""
	for _, row := range env.History {
		if !row.Open || row.Schedule != env.Schedule.Name {
			continue
		}
		if rec, err := scheduled.DecodeRecord(row.Verdict); err == nil {
			id = rec.Verdict.RunID
		}
	}
	return id
}

// publishedBy reports whether the open decision issue carries run in its marker.
func publishedBy(ctx context.Context, env scheduled.Env, run string) (bool, error) {
	if run == "" {
		return false, nil
	}
	if env.Forge == nil {
		return false, fmt.Errorf("%s: the repo has no forge", Name)
	}
	open, err := scheduled.FindDecisionIssue(ctx, env.Forge, Name, env.Repo.Labels.NeedsSession, "open")
	if err != nil {
		return false, err
	}
	if len(open) == 0 {
		return false, nil
	}
	m, _ := scheduled.ParseMarker(open[0].Body)
	return m.Run == run, nil
}
