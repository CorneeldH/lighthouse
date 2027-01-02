package validation

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// Evidence is what a rater sees of one PR. It selects on the recovery window
// alone, never on commit subject, issue label or who closed, so it carries no
// verdict of the heuristic.
type Evidence struct {
	Title   string // subject of the merge commit
	Merge   telemetry.Commit
	Shared  []telemetry.Commit   // window commits that share a file with the merge
	Nearby  []telemetry.Commit   // window commits that share only a directory
	Others  []telemetry.Commit   // the other window commits
	Issues  []telemetry.BugIssue // issues of the window that mention the PR, any label
	Reopens []telemetry.Reopen   // of the issue of the PR, in the window
}

// fragmentDir holds the changelog fragments. Every PR adds one, so it relates
// no commit to another.
const fragmentDir = "changelog.d/"

// SharedFiles are the files that c and the merge both touch, changelog
// fragments left out.
func (e Evidence) SharedFiles(c telemetry.Commit) []string {
	merged := e.mergeFiles()
	var out []string
	for _, f := range c.Files {
		if slices.Contains(merged, f) {
			out = append(out, f)
		}
	}
	return out
}

// mergeFiles are the files of the merge, changelog fragments left out.
func (e Evidence) mergeFiles() []string {
	return slices.DeleteFunc(slices.Clone(e.Merge.Files), func(f string) bool { return strings.HasPrefix(f, fragmentDir) })
}

// Gather reads the evidence of pr, which merged at mergedAt and closed issue (0
// for none). src must list the issues that mention the PR.
func Gather(ctx context.Context, src telemetry.RecoverySource, pr, issue int, mergedAt time.Time) (Evidence, error) {
	end := mergedAt.Add(telemetry.RecoveryWindow)
	inWindow := func(t time.Time) bool { return t.After(mergedAt) && !t.After(end) }

	merge, err := src.MergeCommit(ctx, pr)
	if err != nil {
		return Evidence{}, fmt.Errorf("validation: merge commit of #%d: %w", pr, err)
	}
	e := Evidence{Title: merge.Subject, Merge: merge}

	commits, err := src.CommitsAfter(ctx, mergedAt, end)
	if err != nil {
		return Evidence{}, fmt.Errorf("validation: commits after #%d: %w", pr, err)
	}
	e.split(slices.DeleteFunc(commits, func(c telemetry.Commit) bool { return c.SHA == merge.SHA || !inWindow(c.At) }))

	issues, err := src.IssuesMentioning(ctx, pr)
	if err != nil {
		return Evidence{}, fmt.Errorf("validation: issues mentioning #%d: %w", pr, err)
	}
	e.Issues = slices.DeleteFunc(issues, func(is telemetry.BugIssue) bool { return !inWindow(is.CreatedAt) })

	if issue <= 0 {
		return e, nil
	}
	reopens, err := src.Reopens(ctx, issue)
	if err != nil {
		return Evidence{}, fmt.Errorf("validation: reopens of #%d: %w", issue, err)
	}
	e.Reopens = slices.DeleteFunc(reopens, func(r telemetry.Reopen) bool { return !inWindow(r.At) })
	return e, nil
}

// split sorts the window commits by what they share with the merge.
func (e *Evidence) split(commits []telemetry.Commit) {
	dirs := map[string]bool{}
	for _, f := range e.mergeFiles() {
		dirs[path.Dir(f)] = true
	}
	nearby := func(f string) bool { return !strings.HasPrefix(f, fragmentDir) && dirs[path.Dir(f)] }
	for _, c := range commits {
		switch {
		case len(e.SharedFiles(c)) > 0:
			e.Shared = append(e.Shared, c)
		case slices.ContainsFunc(c.Files, nearby):
			e.Nearby = append(e.Nearby, c)
		default:
			e.Others = append(e.Others, c)
		}
	}
}
