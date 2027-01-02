// This file carries the forge side of the recovery measurement, which does one
// search per run, and of its validation, which does one per PR; both filter on
// the PR in memory.

package telemetry

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// IssueSearcher is the part of a forge that ForgeIssues uses.
type IssueSearcher interface {
	SearchIssues(ctx context.Context, text string) ([]forge.Issue, error)
}

// ForgeIssues returns an issue source for GitSource.Issues. The search API
// allows few requests a minute, so the first call does the one search of the
// run, "label:bug created:>=<since>" (since is the oldest merge time of the
// PRs to measure, as a UTC date), and every call filters that result on #<pr>.
// A search error is kept: every call returns it.
func ForgeIssues(f IssueSearcher, since time.Time) func(ctx context.Context, pr int) ([]BugIssue, error) {
	var (
		once   sync.Once
		issues []forge.Issue
		err    error
	)
	return func(ctx context.Context, pr int) ([]BugIssue, error) {
		once.Do(func() {
			issues, err = f.SearchIssues(ctx, "label:bug created:>="+since.UTC().Format("2006-01-02"))
		})
		if err != nil {
			return nil, fmt.Errorf("telemetry: search bug issues: %w", err)
		}
		return mentioning(issues, pr), nil
	}
}

// ForgeAllIssues returns the issues of any label that were created in the
// recovery window of a PR and mention it. One search per PR keeps the result
// under the cap of the search API.
func ForgeAllIssues(f IssueSearcher) func(ctx context.Context, pr int, mergedAt time.Time) ([]BugIssue, error) {
	return func(ctx context.Context, pr int, mergedAt time.Time) ([]BugIssue, error) {
		day := func(t time.Time) string { return t.UTC().Format(time.DateOnly) }
		issues, err := f.SearchIssues(ctx, "created:"+day(mergedAt)+".."+day(mergedAt.Add(RecoveryWindow)))
		if err != nil {
			return nil, fmt.Errorf("telemetry: search issues of #%d: %w", pr, err)
		}
		return mentioning(issues, pr), nil
	}
}

// mentioning keeps the issues that mention #pr.
func mentioning(issues []forge.Issue, pr int) []BugIssue {
	var out []BugIssue
	for _, is := range issues {
		b := BugIssue{Number: is.Number, Title: is.Title, Labels: is.Labels, CreatedAt: is.CreatedAt, Body: is.Body}
		if mentions(b, pr) {
			out = append(out, b)
		}
	}
	return out
}
