package server

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/CorneeldH/lighthouse/internal/contradiction"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

const (
	// uncheckedAll is the Unchecked key for a repo whose whole stack is not read.
	uncheckedAll = contradiction.RuleAll
	// reasonUnread is the reason of a repo whose first contradictions build is not done.
	reasonUnread = "nog niet gelezen"
	// reasonFailed is the reason of a repo whose contradictions build failed or does not open.
	reasonFailed = contradiction.ReasonReadFailed
)

// ContradictionSource is the source of contradiction.Load for r. Without db the open runs are
// not readable (OpenRuns nil) and the rules that need them are unchecked.
func ContradictionSource(r overview.RepoSource, db *sql.DB) contradiction.Source {
	s := contradiction.Source{Slug: r.Slug, Forge: r.Src, Labels: r.Labels, Board: r.Board, OwnParked: ownParkedOf(r)}
	if db != nil {
		s.OpenRuns = openRunsOf(db, r.Slug)
	}
	return s
}

func openRunsOf(db *sql.DB, slug string) func(context.Context) (map[int]bool, error) {
	return func(ctx context.Context) (map[int]bool, error) {
		open, err := runs.Open(ctx, db, slug)
		if err != nil {
			return nil, err
		}
		ids := make(map[int]bool, len(open))
		for _, o := range open {
			ids[o.Issue] = true
		}
		return ids, nil
	}
}

// ownParkedOf reads whether the tick parked an issue itself, with the login of the token and the
// trust check of the repo, both made at the first call: most runs never need them.
func ownParkedOf(r overview.RepoSource) func(context.Context, int, time.Time) (bool, error) {
	var login string
	var trusted overview.Trusted
	return func(ctx context.Context, issue int, _ time.Time) (bool, error) {
		if trusted == nil {
			who, err := r.Src.Login(ctx)
			if err != nil {
				return false, err
			}
			login, trusted = who, trustOfRepo(r)
		}
		return dispatch.OwnParked(ctx, r.Src, issue, login, trusted)
	}
}

// trustOfRepo is the trust check of r; a repo without one trusts every author, as overview does.
func trustOfRepo(r overview.RepoSource) overview.Trusted {
	if r.NewTrusted == nil {
		return func(context.Context, string) (bool, error) { return true, nil }
	}
	return r.NewTrusted()
}

// contradictions is the stack "Contradictions" of the repos of wanted, in configuration order. It
// reads only the snapshots and never waits. A repo without a good snapshot (not built yet,
// failed, or failing for longer than the threshold) gives one Unchecked, never an empty stack.
func (c *RepoCache) contradictions(wanted []string) ([]contradiction.Finding, []contradiction.Unchecked) {
	findings, unchecked := []contradiction.Finding{}, []contradiction.Unchecked{}
	now := time.Now()
	for _, slug := range c.order {
		if !slices.Contains(wanted, slug) {
			continue
		}
		res, reason := c.contradictionsOf(slug, now)
		if reason != "" {
			unchecked = append(unchecked, contradiction.Unchecked{Repo: slug, Rule: uncheckedAll, Reason: reason})
			continue
		}
		findings = append(findings, res.Findings...)
		unchecked = append(unchecked, res.Unchecked...)
	}
	return findings, unchecked
}

// contradictionsOf is what c holds of slug, or the reason it holds nothing usable.
func (c *RepoCache) contradictionsOf(slug string, now time.Time) (contradiction.Result, string) {
	r := c.repos[slug]
	if r == nil {
		return contradiction.Result{}, reasonFailed
	}
	snap := r.contradictions.Snapshot()
	switch {
	case !snap.Has && snap.Err != nil:
		return contradiction.Result{}, reasonFailed
	case !snap.Has:
		return contradiction.Result{}, reasonUnread
	case snap.Err != nil && now.Sub(snap.BuiltAt) > c.opts.staleAfter().Contradictions:
		return contradiction.Result{}, reasonFailed
	}
	return snap.Val, ""
}
