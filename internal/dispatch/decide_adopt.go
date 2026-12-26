package dispatch

import (
	"context"
	"errors"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/decision"
)

// KindAdoptDecide asks the judge of the adopt point which candidates of the scheduled jobs in
// AdoptKinds may become issues. It has no issue and no slot: it calls no forge while planning, and
// the brake holds it back with the pause and the usage halt only, because it makes judge calls. It
// comes last of its repo in the output, after every KindScheduledFinish, so a candidate a finish
// publishes in this tick is read on the next one.
const KindAdoptDecide Kind = "adopt_decide"

// adoptAction plans the adopt point of repo: one KindAdoptDecide when the agent decides the point,
// [decisions] is readable and at least one job has a candidate form. Without `adopt` in
// [decisions] (the human default) nothing is planned.
func (in Input) adoptAction(repo RepoInput) (Action, bool) {
	if repo.Deciders[decision.PointAdopt] != decision.KindAgent || repo.DecisionsErr != "" || len(repo.AdoptKinds) == 0 {
		return Action{}, false
	}
	return Action{Kind: KindAdoptDecide, Repo: repo.Snapshot.Repo, Language: repo.Language,
		Decider: string(decision.KindAgent), AdoptKinds: repo.AdoptKinds}, true
}

// decideAdopt is adoptAction as planned actions.
func decideAdopt(in Input, repo RepoInput) []planned {
	if a, ok := in.adoptAction(repo); ok {
		return []planned{{Action: a}}
	}
	return nil
}

// withoutHeldAdopt is ps without its KindAdoptDecide while the pause or a closed usage brake holds
// it back (it makes judge calls); the rest of apply lets it through like any action of group 0,
// without a slot.
func (b *Brake) withoutHeldAdopt(ps []planned) []planned {
	if !b.Paused && b.UsageClosed() == "" {
		return ps
	}
	return slices.DeleteFunc(slices.Clone(ps), func(p planned) bool { return p.Kind == KindAdoptDecide })
}

// adoptDecide is filled in by the executor of the adopt point.
func (ap applier) adoptDecide(_ context.Context, _ Action, _ *Result) error {
	return errors.New("not implemented")
}
