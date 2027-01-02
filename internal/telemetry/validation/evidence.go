package validation

import (
	"context"
	"fmt"
	"path"
	"slices"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// Evidence is what a rater sees of one PR. It selects on the recovery window
// alone, never on commit subject, issue label or who closed, so it carries no
// verdict of the heuristic.
type Evidence struct {
	Title   string // subject of the merge commit
	Merge   telemetry.Commit
	Related []telemetry.Commit   // window commits that share a directory with the merge
	Others  []telemetry.Commit   // the other window commits
	Issues  []telemetry.BugIssue // issues of the window that mention the PR, any label
	Reopens []telemetry.Reopen   // of the issue of the PR, in the window
}

// SharesFile reports whether c touches a file of the merge.
func (e Evidence) SharesFile(c telemetry.Commit) bool {
	return sharesAny(c.Files, e.Merge.Files, func(f string) string { return f })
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

// split sorts the window commits by whether they share a directory with the
// merge.
func (e *Evidence) split(commits []telemetry.Commit) {
	for _, c := range commits {
		if sharesAny(c.Files, e.Merge.Files, path.Dir) {
			e.Related = append(e.Related, c)
		} else {
			e.Others = append(e.Others, c)
		}
	}
}

// sharesAny reports whether a and b have a file in common under key.
func sharesAny(a, b []string, key func(string) string) bool {
	keys := make(map[string]bool, len(b))
	for _, f := range b {
		keys[key(f)] = true
	}
	for _, f := range a {
		if keys[key(f)] {
			return true
		}
	}
	return false
}
