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

// survey reads the forge, writes nothing: the red Dependabot PRs, the open repair issues, and
// the subset of those whose PR is merged, closed or green.
func survey(ctx context.Context, env scheduled.Env) (reds []red, open []forge.Issue, settled []forge.Issue, err error) {
	f := env.Forge
	if f == nil {
		return nil, nil, nil, errors.New("dependabot-repair: no forge for the repo in this tick")
	}
	if f.Kind() == "gitlab" {
		return nil, nil, nil, nil
	}
	changes, err := f.ListChanges(ctx, "open")
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list open pull requests: %w", err)
	}
	for _, c := range changes {
		if c.Author != dependabotLogin || !strings.HasPrefix(c.HeadRef, dependabotPrefix) {
			continue
		}
		prs, err := f.BranchPRs(ctx, c.HeadRef)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("pull requests of %s: %w", c.HeadRef, err)
		}
		for _, p := range prs {
			if p.Number == c.Number && p.State == "OPEN" && !p.CrossRepo && checksRed(p.Checks) {
				reds = append(reds, red{Number: c.Number, Title: c.Title, HeadRef: c.HeadRef, HeadSHA: p.HeadSHA, URL: p.URL})
			}
		}
	}
	issues, err := scheduled.FindDecisionIssue(ctx, f, Name, Label, "open")
	if err != nil {
		return nil, nil, nil, err
	}
	for _, is := range issues {
		m, ok := ParseMarker(is.Body)
		if !ok {
			continue
		}
		open = append(open, is)
		prs, err := f.BranchPRs(ctx, m.Ref)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("pull requests of %s: %w", m.Ref, err)
		}
		for _, p := range prs {
			if p.Number == m.PR && (p.State == "MERGED" || p.State == "CLOSED" || (p.State == "OPEN" && p.Checks == "SUCCESS")) {
				settled = append(settled, is)
			}
		}
	}
	return reds, open, settled, nil
}
