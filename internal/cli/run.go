package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
)

func newRunCommand() *cobra.Command {
	var dbPath string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "run <owner/name>#<issue>",
		Short: "Start or resume one issue now",
		Long: "Start or resume one issue now, as the next tick would. The repo must be in host.toml\n" +
			"[dispatch] repos. run takes no tick.lock and runs no precheck: it gathers the repo, decides,\n" +
			"and applies only the close, defer, start or resume of that issue. A Returned, a Done, a 🚀\n" +
			"or a workflow pusher stays with the tick. It ends in one line: started, deferred with its\n" +
			"reason, not accepted (the workplace refused the launch), the pusher the next tick starts, or\n" +
			"nothing to start, each with exit 0.\n\n" +
			"Exit: 0 ok | 1 failure (a failed action included) | 2 wrong usage (an unknown flag or argument count).",
		Example: "  lighthouse run CorneeldH/lighthouse#114",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			env := tickEnv{Getenv: os.Getenv, HostToml: hostconfig.Path()}
			return runIssue(cmd.Context(), env, args[0], dbPath, cmd.OutOrStdout(), cmd.ErrOrStderr(), asJSON)
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "path of the SQLite database (default: the lighthouse data directory)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "write the result as one JSON document on stdout")
	return usageExit(cmd)
}

// runTarget is <owner/name>#<issue>, with an issue number from 1. The repo has at least one
// slash: a GitLab project may sit under subgroups (group/sub/project). The split is on the last #.
var runTarget = regexp.MustCompile(`^([A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)+)#([1-9][0-9]*)$`)

// runKinds are the actions run applies for its issue. A close comes along: an open run that
// closes in this decide would otherwise make the claim of the start or resume fail. A pusher
// (KindPush) is tick's alone: see runActions.
var runKinds = map[dispatch.Kind]bool{
	dispatch.KindClose: true, dispatch.KindDefer: true, dispatch.KindStart: true, dispatch.KindResume: true,
}

// runIssue gathers the repo of target, decides, and applies the runKinds actions of its issue.
// It writes one result line to errOut: started, deferred or nothing to start. A failed action
// gets an apply line and returns errSilent. With asJSON the runDoc goes to out as well, also for
// a failed action, before its error returns.
func runIssue(ctx context.Context, env tickEnv, target, dbPath string, out, errOut io.Writer, asJSON bool) error {
	m := runTarget.FindStringSubmatch(target)
	if m == nil {
		return fmt.Errorf("run: %s is not <owner/name>#<issue>", target)
	}
	slug := m[1]
	issue, err := strconv.Atoi(m[2])
	if err != nil {
		return fmt.Errorf("run: %s is not <owner/name>#<issue>", target)
	}
	cfg, err := hostconfig.LoadDispatch(env.HostToml)
	if err != nil {
		return err
	}
	repo, err := findRepo(cfg, slug, env.HostToml)
	if err != nil {
		return fmt.Errorf("run: %w", err)
	}
	rf, err := newForgeOpener(env.Getenv, env.ForgeURL).forRepo(ctx, repo)
	if err != nil {
		return fmt.Errorf("run: %w", err)
	}
	if dbPath == "" {
		if dbPath, err = store.DefaultPath(); err != nil {
			return err
		}
	}
	env.DBPath = dbPath
	st, err := store.OpenShared(ctx, dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	env = env.withServes(cfg, errOut)
	facts, err := readHostFacts(ctx, env, st.DB, cfg, errOut)
	if err != nil {
		return fmt.Errorf("run: the brake cannot check: %w", err)
	}
	facts.Brake.Manual = true // a person who runs an issue decides on memory, slots and software

	pre, err := measuredPre(ctx, env, st.DB, cfg, rf, repo, errOut)
	if err != nil {
		return err
	}
	pre.Markers = facts.Markers[slug]
	in, err := repoInput(ctx, st.DB, cfg, rf.Forge, pre, rf.who, errOut, env.now())
	if err != nil {
		return err
	}
	if err := measureInvestigations(ctx, env, cfg, repo, &in, pre.OpenRuns, errOut); err != nil {
		return err
	}
	// As the tick does: the run must find the name list copy, or its start waits. A failed copy
	// already has its line on errOut and defers the start.
	srMissing, _ := syncSensitiveRefsLists(env, []repoconfig.Repo{repo}, errOut)
	in.SensitiveRefs = sensitiveRefsState(repo, srMissing)
	// run has no board snapshot of all issues, so Decide must not judge the markers of other
	// issues (a marker whose issue is not in Items is dropped): it gets those of this issue only.
	// runKinds already excludes drop_marker, so run never applies such a drop; the filter is belt
	// and braces.
	in.Markers = slices.DeleteFunc(slices.Clone(in.Markers), func(m park.Marker) bool {
		return lastIssueOfSession(in.History, m.SessionID) != issue
	})
	actions, pusher := runActions(dispatch.Decide(decideInput(ctx, env, cfg, []dispatch.RepoInput{in}, &facts.Brake, errOut)), issue)
	res, err := applyActions(ctx, env, st.DB, cfg, facts.MarkerNode, map[string]forge.Forge{repo.Slug: rf.Forge},
		map[string]repoconfig.Repo{repo.Slug: repo}, actions, errOut)
	if err != nil {
		return fmt.Errorf("run: %w", err)
	}
	doc := newRunDoc(res, repo.Slug, issue, facts.PauseUntil, pusher)
	return runResult(res, doc, out, errOut, asJSON)
}

// runActions are the runKinds actions of issue in decided. Only tick starts a pusher, so the close
// that hands a run's PR to the merge pusher stays out as well: applied without its pusher, it
// would close the last open row of the issue and nothing would plan the merge again. pusher
// reports whether decide planned a pusher for issue, which the next tick starts.
func runActions(decided []dispatch.Action, issue int) (actions []dispatch.Action, pusher bool) {
	for _, a := range decided {
		switch {
		case a.Issue != issue:
		case a.Kind == dispatch.KindPush:
			pusher = true
		case runKinds[a.Kind] && !dispatch.HandsToPusher(a):
			actions = append(actions, a)
		}
	}
	return actions, pusher
}

// lastIssueOfSession is the issue of the last run of session in history, 0 without one.
func lastIssueOfSession(history []runs.Row, session string) int {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].SessionID == session {
			return history[i].Issue
		}
	}
	return 0
}

// findRepo returns the repo of [dispatch] repos with slug; it must be dispatchable. A repo
// that does not load is skipped: it may be another one. A slug that two paths share is an
// error naming both. hostToml names host.toml in the error.
func findRepo(cfg hostconfig.Dispatch, slug, hostToml string) (repoconfig.Repo, error) {
	for _, l := range repoconfig.LoadAll(cfg.Repos) {
		if l.Repo.Slug != slug { // a path that does not load has no slug
			continue
		}
		if l.Err != nil {
			return repoconfig.Repo{}, l.Err
		}
		if err := repoconfig.Dispatchable(l.Repo); err != nil {
			return repoconfig.Repo{}, fmt.Errorf("%s: %w", l.Path, err)
		}
		return l.Repo, nil
	}
	return repoconfig.Repo{}, fmt.Errorf("%s is not in [dispatch] repos of %s", slug, hostToml)
}

// runResult writes what apply did for doc.Repo#doc.Issue to errOut: each deferral, an apply line
// for a failed action, and then the line of doc.Outcome: started, not accepted (the workplace
// refused the launch), the pusher the next tick starts, paused (the pause drops the start without
// a deferral) or nothing to start. A deferral or a failure has no line of its own. A failed
// action returns errSilent. With asJSON the doc goes to out after those lines.
func runResult(res dispatch.Result, doc runDoc, out, errOut io.Writer, asJSON bool) error {
	for _, d := range res.Deferred {
		_, _ = fmt.Fprintf(errOut, "lighthouse: deferred %s\n", d)
	}
	if res.Failed[doc.Repo] != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: apply %s: %s\n", doc.Repo, doc.Error)
	}
	if line := runLine(doc); line != "" {
		_, _ = fmt.Fprintf(errOut, "lighthouse: %s\n", line)
	}
	if asJSON { // before the error returns: a failed action still has its document
		if err := writeJSON(out, doc); err != nil {
			return err
		}
	}
	if res.Failed[doc.Repo] != nil {
		return errSilent
	}
	return nil
}

// runLine is the result line of doc without its "lighthouse: " prefix; a deferral or a failure
// has none (their lines come first).
func runLine(doc runDoc) string {
	target := fmt.Sprintf("%s#%d", doc.Repo, doc.Issue)
	switch doc.Outcome {
	case runStarted:
		return "started " + target
	case runNotAccepted:
		return "not accepted " + target
	case runPusherNext:
		return fmt.Sprintf("the pusher of %s starts at the next tick", target)
	case runPaused:
		return "paused until " + doc.PausedUntil.Format(time.RFC3339)
	case runNothingStart:
		return "nothing to start for " + target
	}
	return ""
}
