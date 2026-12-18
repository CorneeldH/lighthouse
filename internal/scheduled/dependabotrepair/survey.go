package dependabotrepair

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

const (
	dependabotLogin  = "dependabot[bot]"
	dependabotPrefix = "dependabot/"
)

// red is an open same-repo Dependabot PR whose checks are red.
type red struct {
	Number                  int
	Title, HeadRef, HeadSHA string
	URL                     string
}

// checksRed reports whether the rollup state of a PR is red.
func checksRed(state string) bool { return state == "FAILURE" || state == "ERROR" }

// settledIssue is an open repair issue whose PR is done; State is the PR state seen by survey.
type settledIssue struct {
	Issue forge.Issue
	State string
}

var errNoForge = errors.New("dependabot-repair: no forge for the repo in this tick")

// survey reads the forge, writes nothing: the red Dependabot PRs, the open repair issues, and
// the subset of those whose PR is merged, closed or green.
func survey(ctx context.Context, env scheduled.Env) (reds []red, open []forge.Issue, settled []settledIssue, err error) {
	f := env.Forge
	if f == nil {
		return nil, nil, nil, errNoForge
	}
	if f.Kind() == "gitlab" {
		return nil, nil, nil, nil
	}
	if reds, err = listReds(ctx, f); err != nil {
		return nil, nil, nil, err
	}
	if open, err = openIssues(ctx, f); err != nil {
		return nil, nil, nil, err
	}
	if settled, err = settledIssues(ctx, f, open); err != nil {
		return nil, nil, nil, err
	}
	return reds, open, settled, nil
}

// listReds is the open same-repo Dependabot PRs whose checks are red.
func listReds(ctx context.Context, f forge.Forge) ([]red, error) {
	changes, err := f.ListChanges(ctx, "open")
	if err != nil {
		return nil, fmt.Errorf("list open pull requests: %w", err)
	}
	var reds []red
	for _, c := range changes {
		if c.Author != dependabotLogin || !strings.HasPrefix(c.HeadRef, dependabotPrefix) {
			continue
		}
		p, ok, err := branchPR(ctx, f, c.HeadRef, c.Number)
		if err != nil {
			return nil, err
		}
		if ok && p.State == "OPEN" && !p.CrossRepo && checksRed(p.Checks) {
			reds = append(reds, red{Number: c.Number, Title: c.Title, HeadRef: c.HeadRef, HeadSHA: p.HeadSHA, URL: p.URL})
		}
	}
	return reds, nil
}

// branchPR is the PR with number among the PRs of branch.
func branchPR(ctx context.Context, f forge.Forge, branch string, number int) (forge.PR, bool, error) {
	prs, err := f.BranchPRs(ctx, branch)
	if err != nil {
		return forge.PR{}, false, fmt.Errorf("pull requests of %s: %w", branch, err)
	}
	for _, p := range prs {
		if p.Number == number {
			return p, true, nil
		}
	}
	return forge.PR{}, false, nil
}

// openIssues is the open repair issues with a readable marker.
func openIssues(ctx context.Context, f forge.Forge) ([]forge.Issue, error) {
	issues, err := scheduled.FindDecisionIssue(ctx, f, Name, Label, "open")
	if err != nil {
		return nil, err
	}
	var open []forge.Issue
	for _, is := range issues {
		if _, ok := ParseMarker(is.Body); ok {
			open = append(open, is)
		}
	}
	return open, nil
}

// prDone reports whether a PR no longer needs a repair: merged, closed, or open and green.
func prDone(p forge.PR) bool {
	return p.State == "MERGED" || p.State == "CLOSED" || (p.State == "OPEN" && p.Checks == "SUCCESS")
}

// settledIssues is the issues of open whose PR is done.
func settledIssues(ctx context.Context, f forge.Forge, open []forge.Issue) ([]settledIssue, error) {
	var settled []settledIssue
	for _, is := range open {
		m, _ := ParseMarker(is.Body)
		p, ok, err := branchPR(ctx, f, m.Ref, m.PR)
		if err != nil {
			return nil, err
		}
		if ok && prDone(p) {
			settled = append(settled, settledIssue{Issue: is, State: p.State})
		}
	}
	return settled, nil
}
