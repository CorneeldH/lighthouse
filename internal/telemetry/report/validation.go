package report

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/telemetry/validation"
)

// Validation is the state of the hand validation of Recovered in one repo.
type Validation struct {
	Repo    string   `json:"repo"`
	Kappa   *float64 `json:"kappa"` // null: not validated, or undefined
	Date    string   `json:"date"`  // newest label, YYYY-MM-DD; "" without labels
	Labeled int      `json:"labeled"`
	Total   int      `json:"total"` // sampled PRs; 0 without a sample
}

// validationRepos are the repos of the data that the repo filter of f leaves.
func validationRepos(repos []string, f Filter) []string {
	if f.Repo == "" {
		return repos
	}
	if slices.Contains(repos, f.Repo) {
		return []string{f.Repo}
	}
	return nil
}

// validationStates reads one Validation per repo, never nil. A database
// without the sample tables has no samples.
func validationStates(ctx context.Context, db *sql.DB, repos []string) ([]Validation, error) {
	have, err := tableSet(ctx, db)
	if err != nil {
		return nil, err
	}
	out := make([]Validation, 0, len(repos))
	for _, repo := range repos {
		v := Validation{Repo: repo}
		if have["recovery_samples"] {
			r, err := validation.BuildReport(ctx, db, repo, validation.DefaultSample)
			switch {
			case errors.Is(err, validation.ErrNoSample):
			case err != nil:
				return nil, fmt.Errorf("report: validation of %s: %w", repo, err)
			default:
				v.Kappa, v.Date, v.Labeled, v.Total = r.Kappa, r.Date, r.Labeled, r.Total
			}
		}
		out = append(out, v)
	}
	return out, nil
}
