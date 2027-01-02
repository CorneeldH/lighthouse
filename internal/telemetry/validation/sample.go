// Package validation checks the Recovered heuristic of the telemetry against
// labels given by hand, on a sample of merged PRs drawn per repo.
package validation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	// DefaultSample names the sample of the issue that asked for the validation.
	DefaultSample = "829"
	// DefaultPerClass is the number of PRs per stratum, recovered and none.
	DefaultPerClass = 15
	// ScoreName is the score under which a rater records its label of a PR.
	ScoreName = "recovered.label"
)

// ErrNoSample means no sample of that name was drawn for the repo.
var ErrNoSample = errors.New("validation: no sample for this repo")

// PR is one sampled PR.
type PR struct {
	PR, Issue int
	MergedAt  time.Time
	Route     string // "" when unmeasured
	Recovered bool   // heuristic outcome, frozen at draw time
}

// Sample is a stratified draw of the measured PRs of one repo.
type Sample struct {
	Repo, Name                          string
	Seed                                int64
	PopulationRecovered, PopulationNone int
	Cutoff, DrawnAt                     time.Time
	PRs                                 []PR // draw order, strata interleaved by hash
}

// Draw draws the sample name of repo, or tops up the stored one until each
// stratum holds perClass PRs, or all it has. A stored sample keeps its seed,
// population counts, cutoff and rows; seed and now then have no effect.
func Draw(ctx context.Context, db *sql.DB, repo, name string, perClass int, seed int64, now time.Time) (Sample, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Sample{}, fmt.Errorf("validation: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	population, err := closedRecoveries(ctx, tx, repo)
	if err != nil {
		return Sample{}, err
	}
	s, err := load(ctx, tx, repo, name)
	if errors.Is(err, ErrNoSample) {
		s, err = create(ctx, tx, repo, name, seed, now, population)
	}
	if err != nil {
		return Sample{}, err
	}
	if err := topUp(ctx, tx, s, population, perClass); err != nil {
		return Sample{}, err
	}
	s, err = load(ctx, tx, repo, name)
	if err != nil {
		return Sample{}, err
	}
	if err := tx.Commit(); err != nil {
		return Sample{}, fmt.Errorf("validation: commit: %w", err)
	}
	return s, nil
}

// Load reads the stored sample name of repo; ErrNoSample when there is none.
func Load(ctx context.Context, db *sql.DB, repo, name string) (Sample, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Sample{}, fmt.Errorf("validation: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	return load(ctx, tx, repo, name)
}

// closedRecoveries is the population: the PRs of repo whose recovery window has
// ended, each once. A PR under several issues is recovered if one of them is; the
// lowest such issue represents it.
func closedRecoveries(ctx context.Context, tx *sql.Tx, repo string) ([]PR, error) {
	prs, err := queryPRs(ctx, tx, `SELECT r.pr, t.issue, r.merged_at, t.route, r.status = 'recovered'
		FROM recoveries r JOIN trajectories t ON t.id = r.trajectory_id
		WHERE t.repo = ? COLLATE NOCASE AND r.status IN ('recovered', 'none')
		ORDER BY r.pr, r.status = 'recovered' DESC, t.issue`, repo)
	if err != nil {
		return nil, err
	}
	return slices.CompactFunc(prs, func(a, b PR) bool { return a.PR == b.PR }), nil
}

// create stores a new sample without PRs, with the counts and the newest merge
// time of the population.
func create(ctx context.Context, tx *sql.Tx, repo, name string, seed int64, now time.Time, population []PR) (Sample, error) {
	if len(population) == 0 {
		return Sample{}, fmt.Errorf("validation: %s has no measured PR whose recovery window has ended; "+
			"run lighthouse measure-recovery --repo-dir <path> --days 90 >/dev/null", repo)
	}
	s := Sample{Repo: repo, Name: name, Seed: seed, DrawnAt: now}
	for _, p := range population {
		if p.Recovered {
			s.PopulationRecovered++
		} else {
			s.PopulationNone++
		}
		if p.MergedAt.After(s.Cutoff) {
			s.Cutoff = p.MergedAt
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO recovery_samples
		(repo, name, seed, population_recovered, population_none, cutoff, drawn_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		s.Repo, s.Name, s.Seed, s.PopulationRecovered, s.PopulationNone, stamp(s.Cutoff), stamp(s.DrawnAt)); err != nil {
		return Sample{}, fmt.Errorf("validation: store sample: %w", err)
	}
	return s, nil
}

// topUp adds the PRs with the lowest hash, merged up to the cutoff, to each
// stratum of s that holds fewer than perClass.
func topUp(ctx context.Context, tx *sql.Tx, s Sample, population []PR, perClass int) error {
	stored := map[int]bool{}
	held := map[bool]int{}
	for _, p := range s.PRs {
		stored[p.PR] = true
		held[p.Recovered]++
	}
	sortByHash(population, s.Seed, s.Repo)
	for _, p := range population {
		if stored[p.PR] || held[p.Recovered] >= perClass || p.MergedAt.After(s.Cutoff) {
			continue
		}
		stored[p.PR] = true
		held[p.Recovered]++
		route := sql.NullString{String: p.Route, Valid: p.Route != ""}
		if _, err := tx.ExecContext(ctx, `INSERT INTO recovery_sample_prs
			(repo, name, pr, issue, merged_at, route, recovered) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			s.Repo, s.Name, p.PR, p.Issue, stamp(p.MergedAt), route, p.Recovered); err != nil {
			return fmt.Errorf("validation: store PR %d: %w", p.PR, err)
		}
	}
	return nil
}

func load(ctx context.Context, tx *sql.Tx, repo, name string) (Sample, error) {
	s := Sample{Name: name}
	var cutoff, drawnAt string
	err := tx.QueryRowContext(ctx, `SELECT repo, seed, population_recovered, population_none, cutoff, drawn_at
		FROM recovery_samples WHERE repo = ? AND name = ?`, repo, name).
		Scan(&s.Repo, &s.Seed, &s.PopulationRecovered, &s.PopulationNone, &cutoff, &drawnAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Sample{}, ErrNoSample
	}
	if err != nil {
		return Sample{}, fmt.Errorf("validation: read sample: %w", err)
	}
	if s.Cutoff, err = time.Parse(time.RFC3339, cutoff); err != nil {
		return Sample{}, fmt.Errorf("validation: cutoff: %w", err)
	}
	if s.DrawnAt, err = time.Parse(time.RFC3339, drawnAt); err != nil {
		return Sample{}, fmt.Errorf("validation: drawn_at: %w", err)
	}
	s.PRs, err = queryPRs(ctx, tx, `SELECT pr, issue, merged_at, route, recovered
		FROM recovery_sample_prs WHERE repo = ? AND name = ?`, repo, name)
	if err != nil {
		return Sample{}, err
	}
	sortByHash(s.PRs, s.Seed, s.Repo)
	return s, nil
}

// queryPRs runs a query whose columns are pr, issue, merged_at, route, recovered.
func queryPRs(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]PR, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("validation: read PRs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []PR
	for rows.Next() {
		var p PR
		var mergedAt string
		var route sql.NullString
		if err := rows.Scan(&p.PR, &p.Issue, &mergedAt, &route, &p.Recovered); err != nil {
			return nil, fmt.Errorf("validation: scan PR: %w", err)
		}
		if p.MergedAt, err = time.Parse(time.RFC3339, mergedAt); err != nil {
			return nil, fmt.Errorf("validation: merged_at of PR %d: %w", p.PR, err)
		}
		p.Route = route.String
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("validation: read PRs: %w", err)
	}
	return out, nil
}

// sortByHash orders prs by a hash of seed, repo and PR number: a random order
// that the same seed gives again on another machine, and another one per repo.
// The repo is hashed in lowercase: slugs compare case-insensitively.
func sortByHash(prs []PR, seed int64, repo string) {
	repo = strings.ToLower(repo)
	key := func(pr int) [sha256.Size]byte { return sha256.Sum256(fmt.Appendf(nil, "%d:%s:%d", seed, repo, pr)) }
	slices.SortFunc(prs, func(a, b PR) int {
		ka, kb := key(a.PR), key(b.PR)
		return bytes.Compare(ka[:], kb[:])
	})
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }
