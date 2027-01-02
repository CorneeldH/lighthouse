package cli

import (
	"context"
	"database/sql"
	"fmt"
	"io"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// withAutoPRs sets pre.AutoPRs (dispatch.CollectAutoPRs), one forge list call, only when
// merge-auto can touch a PR of repo (mergeAutoOn): a repo without it costs no call.
func (e tickEnv) withAutoPRs(ctx context.Context, db *sql.DB, rf repoForge, repo repoconfig.Repo, pre *dispatch.Pre) error {
	if !e.mergeAutoOn(ctx, repo) {
		return nil
	}
	history, err := runs.History(ctx, db, repo.Slug)
	if err != nil {
		return err
	}
	pre.AutoPRs, err = dispatch.CollectAutoPRs(ctx, rf.Forge, *pre, history)
	return err
}

// mergeAutoOn reports whether lighthouse.toml of the last fetched origin/<default> sets a PR kind
// under [decisions.merge-auto]. It fetches nothing: the precheck runs every tick, and the full
// gather fetches (withDecisions). A read that fails, or a merge-auto with a fault, is off: merge-auto
// then decides nothing anyway.
func (e tickEnv) mergeAutoOn(ctx context.Context, repo repoconfig.Repo) bool {
	at := readDecisionSettings(ctx, e.runner(), repo.Dir, "origin/"+repo.DefaultBranch)
	return at.err == nil && len(at.settings.MergeAuto) > 0
}

// withAutoInputs fills what merge-auto needs besides the snapshot: the stored decision on each
// automatic PR at its current head (pr_decisions), and the bot logins ClassifyPR compares with:
// operator, the token login of the tick, and the CI bot login of the repo (botLogin), read only when there is an
// automatic PR to classify. A bot login that does not read is one report line and leaves CIBot
// empty: no PR is then of kind release or pins.
func withAutoInputs(ctx context.Context, db *sql.DB, in *dispatch.RepoInput, repo repoconfig.Repo, operator string,
	report io.Writer) error {
	for _, pr := range in.Snapshot.AutoPRs {
		d, ok, err := store.GetPRDecision(ctx, db, repo.Slug, pr.Number, pr.HeadSHA)
		if err != nil {
			return err
		}
		if ok {
			if in.PRDecisions == nil {
				in.PRDecisions = map[dispatch.PRKey]store.PRDecision{}
			}
			in.PRDecisions[dispatch.PRKey{PR: pr.Number, Head: pr.HeadSHA}] = d
		}
	}
	in.Bots = decision.BotIdentities{Operator: operator}
	if len(in.Snapshot.AutoPRs) == 0 {
		return nil // no PR to classify: lighthouse.toml is not read
	}
	bot, err := botLogin(repo.Dir)
	if err != nil {
		_, _ = fmt.Fprintf(report, "lighthouse: merge-auto %s: CI bot login: %s\n", repo.Slug, oneLine(err))
	}
	in.Bots.CIBot = bot
	return nil
}

// prLists are the PR lists of snap the tick measures and checks: those of the items, of the open
// scheduled runs, and the automatic PRs. Each list shares its array with snap, so a write to one
// of its PRs lands in snap.
func prLists(snap *dispatch.Snapshot) [][]forge.PR {
	out := make([][]forge.PR, 0, len(snap.Items)+len(snap.ScheduledPRs)+1)
	for i := range snap.Items {
		out = append(out, snap.Items[i].PRs)
	}
	for _, prs := range snap.ScheduledPRs {
		out = append(out, prs)
	}
	return append(out, snap.AutoPRs)
}
