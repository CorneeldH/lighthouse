package validation

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// Report is the validation state of one repo's sample. While the sample is not
// validated it carries the progress only, so the rater cannot learn what the
// heuristic said about the PRs labelled so far.
type Report struct {
	Repo    string `json:"repo"`
	Sample  string `json:"sample"`
	Total   int    `json:"total"`
	Labeled int    `json:"labeled"`
	// Validated: every sampled PR has a human label.
	Validated bool   `json:"validated"`
	Date      string `json:"date,omitempty"` // newest label, YYYY-MM-DD
	Counts    Cells  `json:"counts"`         // raw sample counts
	Weighted  Cells  `json:"weighted"`       // estimated population counts
	// Kappa, Low and High are nil when not validated or undefined.
	Kappa *float64 `json:"kappa"`
	Low   *float64 `json:"low"`
	High  *float64 `json:"high"`
	// Verdict is sufficient, low, undecided, not_validated or undefined.
	Verdict     string           `json:"verdict"`
	ExtraLabels int              `json:"extra_labels,omitempty"`
	Kinds       map[Kind]int     `json:"kinds"`
	Routes      map[string]Cells `json:"routes"` // raw counts; "unknown" for an empty route
}

// BuildReport compares the heuristic with the human labels of the sample of
// repo; ErrNoSample when there is none.
func BuildReport(ctx context.Context, db *sql.DB, repo, sample string) (Report, error) {
	s, err := Load(ctx, db, repo, sample)
	if err != nil {
		return Report{}, err
	}
	labels, err := Labels(ctx, db, s.Repo, telemetry.AnnotatorHuman)
	if err != nil {
		return Report{}, err
	}
	r, judged := count(s, labels)
	if r.Validated {
		r.Weighted = judged.weighted()
	} else {
		r.Counts, r.Kinds, r.Routes = Cells{}, map[Kind]int{}, map[string]Cells{}
	}
	r.judge(judged, s.Seed)
	return r, nil
}

// count fills the raw counts of the labelled PRs of s.
func count(s Sample, labels map[int]Label) (Report, judgements) {
	r := Report{Repo: s.Repo, Sample: s.Name, Total: len(s.PRs), Kinds: map[Kind]int{}, Routes: map[string]Cells{}}
	judged := judgements{populationRecovered: s.PopulationRecovered, populationNone: s.PopulationNone}
	var newest time.Time
	for _, p := range s.PRs {
		l, ok := labels[p.PR]
		if !ok {
			continue
		}
		r.Labeled++
		r.Kinds[l.Kind]++
		if l.At.After(newest) {
			newest = l.At
		}
		r.tally(p, l.Kind != KindNone, &judged)
	}
	if r.Labeled > 0 {
		r.Date = newest.UTC().Format(time.DateOnly)
	}
	r.Validated = r.Total > 0 && r.Labeled == r.Total
	return r, judged
}

// tally adds the rater's judgement of p to the raw counts and to its stratum.
func (r *Report) tally(p PR, rater bool, judged *judgements) {
	r.Counts.add(p.Recovered, rater, 1)
	route := p.Route
	if route == "" {
		route = "unknown"
	}
	cells := r.Routes[route]
	cells.add(p.Recovered, rater, 1)
	r.Routes[route] = cells
	if p.Recovered {
		judged.recovered = append(judged.recovered, rater)
	} else {
		judged.none = append(judged.none, rater)
	}
}

// judge sets kappa, its interval and the verdict.
func (r *Report) judge(judged judgements, seed int64) {
	if !r.Validated {
		r.Verdict = verdictNotValidated
		return
	}
	r.Verdict = verdictUndefined
	kappa, ok := r.Weighted.Kappa()
	if !ok {
		return
	}
	low, high, ok := judged.interval(seed)
	if !ok {
		return
	}
	r.Kappa, r.Low, r.High = &kappa, &low, &high
	r.Verdict, r.ExtraLabels = verdict(kappa, low, high, r.Total)
}

// Reports builds the report of every repo with this sample, ordered by repo.
func Reports(ctx context.Context, db *sql.DB, sample string) ([]Report, error) {
	repos, err := sampledRepos(ctx, db, sample)
	if err != nil {
		return nil, err
	}
	out := make([]Report, 0, len(repos))
	for _, repo := range repos {
		r, err := BuildReport(ctx, db, repo, sample)
		if err != nil {
			return nil, fmt.Errorf("validation: report of %s: %w", repo, err)
		}
		out = append(out, r)
	}
	return out, nil
}

func sampledRepos(ctx context.Context, db *sql.DB, sample string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT repo FROM recovery_samples WHERE name = ? ORDER BY repo`, sample)
	if err != nil {
		return nil, fmt.Errorf("validation: read samples: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var repo string
		if err := rows.Scan(&repo); err != nil {
			return nil, fmt.Errorf("validation: scan sample: %w", err)
		}
		out = append(out, repo)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("validation: read samples: %w", err)
	}
	return out, nil
}
