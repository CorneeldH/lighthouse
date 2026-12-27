package priorities

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// RankChange moves one milestone from rank From (nil: it has no rank) to rank To.
type RankChange struct {
	Number int  `json:"number" minimum:"1"`
	From   *int `json:"from" minimum:"1" nullable:"true"`
	To     int  `json:"to" minimum:"1" maximum:"1000000"`
}

// RanksRequest is the list of rank changes in one repo, as the page computed them.
type RanksRequest struct {
	Repo    string       `json:"repo"`
	Changes []RankChange `json:"changes" minItems:"1" maxItems:"200"`
}

// RanksResult names the milestones written, in the order written; never nil.
type RanksResult struct {
	Written []int `json:"written"`
}

// ErrUnknownRepo is returned (wrapped) by Rank when the repo has no forge.
var ErrUnknownRepo = errors.New("unknown repo")

// StaleError says the rank of these milestones on the forge differs from the From of the request.
type StaleError struct{ Numbers []int }

func (e *StaleError) Error() string {
	return fmt.Sprintf("rank changed on the forge for milestones %v", e.Numbers)
}

// WriteError says writing milestone Number failed after the milestones in Written were written.
type WriteError struct {
	Number  int
	Written []int
	Err     error
}

func (e *WriteError) Error() string {
	nums := make([]string, len(e.Written))
	for i, n := range e.Written {
		nums[i] = fmt.Sprint(n)
	}
	return fmt.Sprintf("write milestone %d: %v; written=[%s]", e.Number, e.Err, strings.Join(nums, ","))
}

func (e *WriteError) Unwrap() error { return e.Err }

// Rank writes the `Priority: N` line of the milestones in req on the forge of req.Repo. It reads
// every milestone fresh and writes nothing when one rank differs from its From (*StaleError).
// patch, when not nil, is called with a cache update after every write and on a stale answer.
func Rank(ctx context.Context, forges map[string]forge.Forge, req RanksRequest,
	patch func(func([]Repo) []Repo) bool) (RanksResult, error) {
	if patch == nil {
		patch = func(func([]Repo) []Repo) bool { return false }
	}
	f, ok := forges[req.Repo]
	if !ok {
		return RanksResult{}, fmt.Errorf("%w %q", ErrUnknownRepo, req.Repo)
	}
	fresh, err := readFresh(ctx, f, req.Changes)
	if err != nil {
		return RanksResult{}, err
	}
	if stale := staleNumbers(fresh, req.Changes); len(stale) > 0 {
		patch(func(repos []Repo) []Repo {
			for _, c := range req.Changes {
				repos = WithDescription(repos, req.Repo, c.Number, fresh[c.Number])
			}
			return repos
		})
		return RanksResult{}, &StaleError{Numbers: stale}
	}
	written := []int{}
	for _, c := range req.Changes {
		desc := SetRank(fresh[c.Number], c.To)
		m, err := f.EditMilestone(ctx, c.Number, nil, &desc, nil)
		if err != nil {
			return RanksResult{}, &WriteError{Number: c.Number, Written: written, Err: err}
		}
		patch(func(repos []Repo) []Repo {
			return WithDescription(repos, req.Repo, c.Number, m.Description)
		})
		written = append(written, c.Number)
	}
	return RanksResult{Written: written}, nil
}

// RepoPatch is the list patch Rank takes, made of patch, which changes the cached planning of
// one repo: every change goes to the planning of slug alone.
func RepoPatch(slug string, patch func(slug string, fn func(Repo) Repo) bool) func(func([]Repo) []Repo) bool {
	return func(fn func([]Repo) []Repo) bool {
		return patch(slug, func(r Repo) Repo { return fn([]Repo{r})[0] })
	}
}

// readFresh reads the description of every milestone in changes from the forge.
func readFresh(ctx context.Context, f forge.Forge, changes []RankChange) (map[int]string, error) {
	fresh := make(map[int]string, len(changes))
	for _, c := range changes {
		m, err := f.MilestoneByNumber(ctx, c.Number)
		if err != nil {
			return nil, fmt.Errorf("read milestone %d: %w", c.Number, err)
		}
		fresh[c.Number] = m.Description
	}
	return fresh, nil
}

// staleNumbers lists the milestones whose rank in fresh is not their From.
func staleNumbers(fresh map[int]string, changes []RankChange) []int {
	var stale []int
	for _, c := range changes {
		rank, ok := ParseRank(fresh[c.Number])
		if c.From == nil && !ok {
			continue
		}
		if c.From != nil && ok && rank == *c.From {
			continue
		}
		stale = append(stale, c.Number)
	}
	return stale
}
