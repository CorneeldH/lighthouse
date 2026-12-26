package issuestate

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
)

// gatedStatuses are the statuses the block gate guards. Every other status, To do above all,
// is never refused: parking a blocked issue must always be possible.
var gatedStatuses = []string{config.ControllerStatusOption, statusInProgress}

// GatedStatus reports whether a move to status passes the block gate.
func GatedStatus(status string) bool { return slices.Contains(gatedStatuses, status) }

// boardRef names a board item by repo and issue number.
type boardRef struct {
	repo  string
	issue int
}

// BoardBlockers reads the blockers of item it from one BoardItems read: the BlockedBy of its
// item there, whose MergedPR the board fills from the merged linked PRs, cross-repo too. Each
// blocker gets the board status of its own item, "" when it is not on the board. An issue that
// is not on the board has no known blockers: nil.
func BoardBlockers(ctx context.Context, f forge.Forge, it forge.BoardItem) ([]forge.Blocker, error) {
	items, err := f.BoardItems(ctx)
	if err != nil {
		return nil, err
	}
	status := make(map[boardRef]string, len(items))
	var own []forge.Blocker
	for _, x := range items {
		status[boardRef{x.Repo, x.Issue}] = x.EffectiveStatus()
		if x.Repo == it.Repo && x.Issue == it.Issue {
			own = x.BlockedBy
		}
	}
	out := slices.Clone(own)
	for i := range out {
		out[i].Status = status[boardRef{out[i].Repo, out[i].Issue}]
	}
	return out, nil
}

// controllerBlocker is the exception of #1004 as far as the board shows it: the lone active
// blocker is at Controller. The open-run branch needs the run database, which the callers of
// MayMoveTo do not read.
func controllerBlocker(b forge.Blocker) bool { return b.Status == config.ControllerStatusOption }

// MayMoveTo reports whether item it may move to status. A status outside GatedStatus always
// may, without a read. Otherwise MayActivate decides on BoardBlockers with the Controller branch
// of #1004 only; blockers lists the active ones on a refusal. On a failed board read ok is true
// (fail-open) and err is the read error, for the caller to report or to fail on.
func MayMoveTo(ctx context.Context, f forge.Forge, it forge.BoardItem, status string) (ok bool, blockers []forge.Blocker, err error) {
	if !GatedStatus(status) {
		return true, nil, nil
	}
	bs, err := BoardBlockers(ctx, f, it)
	if err != nil {
		return true, nil, err
	}
	ok, blockers = MayActivate(bs, controllerBlocker)
	return ok, blockers, nil
}

// BlockerRefs names bs comma-separated: `#12` for a blocker in repo, `owner/name#3` for one in
// another repo.
func BlockerRefs(bs []forge.Blocker, repo string) string {
	refs := make([]string, len(bs))
	for i, b := range bs {
		refs[i] = "#" + strconv.Itoa(b.Issue)
		if b.Repo != repo {
			refs[i] = b.Repo + refs[i]
		}
	}
	return strings.Join(refs, ", ")
}
