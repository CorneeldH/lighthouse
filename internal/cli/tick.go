package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/brakefaults"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/experiment"
	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
	"github.com/CorneeldH/lighthouse/internal/usage"
	"github.com/CorneeldH/lighthouse/internal/version"
	"github.com/CorneeldH/lighthouse/internal/workplace"
	"github.com/CorneeldH/lighthouse/internal/workplace/kennforge"
	"github.com/CorneeldH/lighthouse/internal/workplace/local"
)

// tickEnv is what tick and gather read from the machine: the environment, the path of
// host.toml, the GitHub API root, the clock, the forge workplace, the state directory, the
// usage meter, the meminfo file and the subprocess runner. Only tests set ForgeURL, Now,
// Workplace, StateDir, Meter, MemInfo, Pressure, CPUPressure and Run.
type tickEnv struct {
	Getenv   func(string) string
	HostToml string
	ForgeURL string           // the API root of GitHub repos; "" is forge.DefaultBaseURL
	Now      func() time.Time // nil is time.Now
	// Workplace is the workplace of a repo; nil, or a nil it returns, follows [dispatch]
	// workplace: "local" is a local.Adapter, any other value a kennforge.Adapter from
	// [dispatch.forge], [dispatch.profiles], [dispatch.nodes] and the repo.
	Workplace func(repo repoconfig.Repo, node, profile string) workplace.Workplace
	StateDir  string // run instructions, carriers and permission notes; "" is ${XDG_STATE_HOME:-$HOME/.local/state}/lighthouse/dispatch
	// Meter measures the usage windows; nil is a meter on usage.DefaultPaths and the [usage] table of HostToml.
	Meter *usage.Meter
	// MemInfo is the meminfo file of the memory brake; "" is /proc/meminfo.
	MemInfo string
	// MountInfo is the mountinfo file of the scratchpad warning; "" is /proc/self/mountinfo.
	MountInfo string
	// ProcRoot is the /proc the scratchpad cleanup reads liveness from; "" is /proc.
	ProcRoot string
	// Pressure is the PSI file of the memory-pressure brake; "" is /proc/pressure/memory.
	Pressure string
	// CPUPressure is the PSI file of the CPU-pressure brake; "" is /proc/pressure/cpu.
	CPUPressure string
	// Run runs git for the workplace and the sweep; nil is workplace.ExecRunner.
	Run workplace.Runner
	// LsRemote is the sha of refs/heads/<branch> on origin as git sees it in dir, the measure of an
	// investigation run (dispatch.MeasureEnv); nil is git ls-remote. Only tests set it.
	LsRemote func(ctx context.Context, dir, branch string, env []string) (string, error)
	// DBPath is the database tick opened: the pusher gets it as --db. tick and run set it.
	DBPath string
	// Spawn starts the pusher process with the arguments and the environment; nil is spawnDetached.
	// Only tests set it.
	Spawn func(ctx context.Context, args, env []string) error
	// Jobs looks up a scheduled job by name; nil is scheduled.Lookup.
	Jobs func(name string) (scheduled.Job, bool)
	// GitBase is the base URL of the git remotes the branch of a scheduled run is pushed to;
	// "" is https://<the repository host, or github.com>.
	GitBase string
	// BinaryVersion is the version of this binary, compared with the pack of each repo; nil is
	// version.String.
	BinaryVersion func() string

	// serves are the serve clients of the nodes for this tick or lighthouse run (withServes);
	// nil builds a client per workplace.
	serves *nodeServes
}

func (e tickEnv) runner() workplace.Runner {
	if e.Run == nil {
		return workplace.ExecRunner()
	}
	return e.Run
}

func (e tickEnv) binaryVersion() string {
	if e.BinaryVersion == nil {
		return version.String()
	}
	return e.BinaryVersion()
}

func (e tickEnv) now() time.Time {
	if e.Now == nil {
		return time.Now()
	}
	return e.Now()
}

// stateDir is StateDir, or lighthouse/dispatch under XDG_STATE_HOME, or under
// $HOME/.local/state when XDG_STATE_HOME is not an absolute path.
func (e tickEnv) stateDir() (string, error) {
	if e.StateDir != "" {
		return e.StateDir, nil
	}
	return collect.DispatchStateDir(e.Getenv)
}

// workplace returns the workplace of repo on node ("" is self) for profile; stateDir is where
// its carriers go. The local workplace has no nodes and no profile of its own. An adapter on a
// node gets the serve client of that node for this tick.
func (e tickEnv) workplace(cfg hostconfig.Dispatch, repo repoconfig.Repo, stateDir, node, profile string) workplace.Workplace {
	if e.Workplace != nil {
		if w := e.Workplace(repo, node, profile); w != nil {
			return w
		}
	}
	if cfg.Workplace == hostconfig.WorkplaceLocal {
		return &local.Adapter{
			RepoDir: repo.Dir, DefaultBranch: repo.DefaultBranch, Repo: repo.Slug,
			StateDir: stateDir, Run: e.runner(), Home: e.Getenv("HOME"),
		}
	}
	targets := make(map[string]string, len(cfg.Profiles))
	scratchDirs := make(map[string]bool, len(cfg.Profiles))
	for name, p := range cfg.Profiles {
		targets[name] = p.TargetKey
		scratchDirs[name] = p.ScratchTmpdir
	}
	return &kennforge.Adapter{
		Client: kennforge.New(cfg.Forge.URL, cfg.Forge.TokenFile),
		Kind:   repo.Kind, Repo: repo.Slug, StateDir: stateDir,
		Targets: targets, Scratch: scratchDirs, Profile: profile, Node: node, Run: e.runner(),
		Home: e.Getenv("HOME"), UnitPrefix: cfg.Forge.UnitPrefix, Serve: e.serve(cfg, node),
	}
}

// placeKey is one workplace of a tick: a repo, a node ("" is self) and a profile.
type placeKey struct{ repo, node, profile string }

// places returns the workplaces of repos, built lazily, one per (repo, node, profile): a run
// is measured, stopped and removed on the node and in the profile its row holds.
func (e tickEnv) places(cfg hostconfig.Dispatch, stateDir string) func(repo repoconfig.Repo, node, profile string) workplace.Workplace {
	built := map[placeKey]workplace.Workplace{}
	return func(repo repoconfig.Repo, node, profile string) workplace.Workplace {
		k := placeKey{repo.Slug, node, profile}
		w, ok := built[k]
		if !ok {
			w = e.workplace(cfg, repo, stateDir, node, profile)
			built[k] = w
		}
		return w
	}
}

// place is the workplace.Place of one repo.
func (e tickEnv) place(cfg hostconfig.Dispatch, repo repoconfig.Repo, stateDir string) workplace.Place {
	places := e.places(cfg, stateDir)
	return func(node, profile string) workplace.Workplace { return places(repo, node, profile) }
}

func newTickCommand() *cobra.Command {
	var dbPath string
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "tick",
		Example: "  lighthouse tick",
		Short:   "Run one dispatcher tick",
		Long: "Run one dispatcher tick over the repos in host.toml [dispatch]. Each dispatchable repo gets\n" +
			"a precheck and, when something changed, a full gather. Decide then runs once over the gathered\n" +
			"repos, and apply posts, claims and launches what it decided. Every tick then removes the forge\n" +
			"workspaces of issues that left Controller, when nothing is lost by it. A repo that cannot be\n" +
			"dispatched or gathered is skipped loudly, as is a failed action or cleanup, and tick exits 1; a\n" +
			"read that still gets a 502, 503 or 504 after one retry skips its repo loudly and tick exits 0;\n" +
			"a tick that is still running makes this one exit 0.\n\n" +
			"Exit: 0 ok, a read skipped after a 502, 503 or 504, or a tick still running | 1 a skip or a failure | 2 wrong usage (an unknown flag or argument count).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env := tickEnv{Getenv: os.Getenv, HostToml: hostconfig.Path()}
			return tickWith(cmd.Context(), env, dbPath, cmd.OutOrStdout(), cmd.ErrOrStderr(), asJSON)
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "path of the SQLite database (default: the lighthouse data directory)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "write the result as one JSON document on stdout")
	return usageExit(cmd)
}

// tickLockPath is $XDG_RUNTIME_DIR/lighthouse/tick.lock, with its directory made.
func tickLockPath(getenv func(string) string) (string, error) {
	runtime := getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return "", errors.New("tick: XDG_RUNTIME_DIR is not set: cannot take tick.lock")
	}
	if !filepath.IsAbs(runtime) {
		return "", errors.New("tick: XDG_RUNTIME_DIR is not an absolute path: cannot take tick.lock")
	}
	dir := filepath.Join(runtime, "lighthouse")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("tick: %w", err)
	}
	return filepath.Join(dir, "tick.lock"), nil
}

// tick takes tick.lock, loads the repos of host.toml, opens the forge of each with its own token
// (openForges) and skips, loudly, each one that does not load, shares its slug, is not
// dispatchable, has no forge or whose gather fails; the others get gatherRepo, the gathered ones
// planSchedules (their due schedules, gated) and decideAndApply, every repo whose precheck passed saveRunViews, also when its full gather
// failed, and every repo that was not skipped sweepRepos, due or not. The run views follow
// apply, so a run this tick starts or closes shows at once. A busy lock is
// not an error. At least one skip, failed action, unsaved run view or failed cleanup returns
// errSilent: the reasons are already on errOut.
func tick(ctx context.Context, env tickEnv, dbPath string, errOut io.Writer) error {
	return tickWith(ctx, env, dbPath, io.Discard, errOut, false)
}

// tickWith is tick; with asJSON it also writes a tickDoc to out, for a busy lock too, and before
// errSilent returns. An error before the gather (host.toml, the lock, the database) writes none.
func tickWith(ctx context.Context, env tickEnv, dbPath string, out, errOut io.Writer, asJSON bool) error {
	lockPath, err := tickLockPath(env.Getenv)
	if err != nil {
		return err
	}
	lock, err := flock.TryLock(lockPath)
	if errors.Is(err, flock.ErrHeld) {
		_, _ = fmt.Fprintln(errOut, "lighthouse: previous tick still running")
		busy := newTickDoc(nil, dispatch.Result{})
		busy.Busy = true
		return writeTickDoc(out, asJSON, busy)
	}
	if err != nil {
		return fmt.Errorf("tick: %w", err)
	}
	defer func() { _ = lock.Close() }()

	// Right after the lock: an early return below must not skip them.
	scratchHousekeeping(env, errOut)
	// Before LoadDispatch: a host.toml it refuses must still leave the marker for the runs.
	codexFailed := syncCodexLimits(env, errOut)
	cfg, err := hostconfig.LoadDispatch(env.HostToml)
	if err != nil {
		return err
	}
	loaded := repoconfig.LoadAll(cfg.Repos)
	// Before the gather: a run this tick starts must find the name list copy of its repo.
	srMissing, srFailed := syncSensitiveRefsLists(env, loadedRepos(loaded), errOut)
	forges, err := openForges(ctx, env, loaded)
	if err != nil {
		return fmt.Errorf("tick: %w", err)
	}
	warnNoRepos(env, cfg, errOut)
	warnOtelCollector(env, errOut)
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
		return fmt.Errorf("tick: the brake cannot check: %w", err)
	}
	faultFailed := recordBrakeFaults(ctx, env, st.DB, cfg, facts, errOut)
	pushUsage(ctx, env, errOut)

	g := gatherRepos(ctx, env, st.DB, cfg, facts, loaded, forges, errOut)
	markSensitiveRefs(g.gathered, srMissing)
	planFailed := planSchedules(ctx, env, st.DB, cfg, g.ticked, g.gathered, errOut)
	res, failed, err := decideAndApply(ctx, env, st.DB, cfg, facts, g.ticked, g.gathered, errOut)
	if err != nil {
		return err
	}
	failed = failed || planFailed || faultFailed || codexFailed || srFailed
	if saveRunViews(ctx, env, st.DB, g.viewed, errOut) {
		failed = true
	}
	if runTickTail(ctx, env, st.DB, cfg, loaded, g, errOut) {
		failed = true
	}
	if err := writeTickDoc(out, asJSON, newTickDoc(g.docs, res)); err != nil {
		return err
	}
	if g.skipped || failed {
		return errSilent
	}
	return nil
}

// recordBrakeFaults writes the brake faults of this tick; a write error is one line on errOut and
// true, so the tick ends red after the rest of it ran.
func recordBrakeFaults(ctx context.Context, env tickEnv, db *sql.DB, cfg hostconfig.Dispatch, facts hostFacts, errOut io.Writer) bool {
	err := brakefaults.Record(ctx, db, brakefaults.Detect(facts.Brake, facts.NodeFaults),
		slices.Collect(maps.Keys(facts.Brake.Nodes)), cfg.FaultAlertAfter, env.now())
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: brake faults: %s\n", oneLine(err))
	}
	return err != nil
}

// warnNoRepos says on errOut why there is no repo to check, when cfg has none.
func warnNoRepos(env tickEnv, cfg hostconfig.Dispatch, errOut io.Writer) {
	if len(cfg.Repos) != 0 {
		return
	}
	if env.HostToml == "" {
		_, _ = fmt.Fprintln(errOut, "lighthouse: no host.toml: no repos to check")
		return
	}
	_, _ = fmt.Fprintf(errOut, "lighthouse: no repos in [dispatch] of %s\n", env.HostToml)
}

// tickGather is what the gather loop of a tick leaves: the gathered repos, the repos whose
// precheck passed (checked) or ran (viewed), the forge of each repo that has one, whether a
// repo was skipped and the state of each loaded repo for the tick document (docs).
type tickGather struct {
	docs     []tickRepoDoc
	gathered []gatheredRepo
	checked  []checkedRepo
	viewed   []checkedRepo
	ticked   map[string]forge.Forge
	skipped  bool
}

// gatherRepos runs gatherRepo over each loaded repo that has a forge and skips, loudly, each one
// that has none or whose gather fails. One GET /user per tick for each kind, host, base URL and
// token (forgeOpener), and none when no repo is due.
func gatherRepos(ctx context.Context, env tickEnv, db *sql.DB, cfg hostconfig.Dispatch, facts hostFacts, loaded []repoconfig.Loaded, forges []openedForge, errOut io.Writer) tickGather {
	g := tickGather{ticked: map[string]forge.Forge{}}
	for i, l := range loaded {
		path, repo := l.Path, l.Repo
		of := forges[i]
		var in *dispatch.RepoInput
		var fp string
		var pre *dispatch.Pre
		err := of.err
		if err == nil {
			g.ticked[repo.Slug] = of.rf.Forge
			in, fp, pre, err = gatherRepo(ctx, env, db, cfg, facts, repo, of.rf, errOut)
		}
		if pre != nil {
			g.viewed = append(g.viewed, checkedRepo{repo: repo, pre: *pre})
		}
		if err != nil {
			// A passing outage of the forge (502, 503, 504 after the one retry) skips the repo
			// loudly but does not turn the tick red: the next tick reads it again.
			if !forge.IsTransient(err) {
				g.skipped = true
			}
			_, _ = fmt.Fprintf(errOut, "lighthouse: skip %s: %s\n", path, oneLine(err))
			g.docs = append(g.docs, newTickRepoDoc(l, false, err))
			continue
		}
		g.checked = append(g.checked, checkedRepo{repo: repo, pre: *pre})
		g.docs = append(g.docs, newTickRepoDoc(l, in != nil, nil))
		if in != nil {
			// What this tick could not check or read must be tried again: no saved fingerprint.
			g.gathered = append(g.gathered, gatheredRepo{repo: repo, in: *in, fp: fp, hold: mustRegather(*pre, *in)})
		}
	}
	return g
}

// runTickTail runs what follows the run views: the collection of transcripts, the version
// changes, the pack upgrades, the wait dates, the repo sweeps and the node sweeps. A failed step never holds the next back: it only
// turns the tick red, which failed reports.
func runTickTail(ctx context.Context, env tickEnv, db *sql.DB, cfg hostconfig.Dispatch, loaded []repoconfig.Loaded, g tickGather, errOut io.Writer) (failed bool) {
	// The transcripts of runs go first: the sweeps remove the workspaces and mirrors they come from.
	// A failed collection does not hold the sweeps back (see collectRuns).
	if collectRuns(ctx, env, db, cfg, loadedRepos(loaded), errOut) {
		failed = true
	}
	tel, err := hostconfig.LoadTelemetry(env.HostToml)
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: version change: %s\n", oneLine(err))
		failed = true
	} else if proposeVersionChanges(ctx, env, db, tel, loadedRepos(loaded), g.ticked, errOut) {
		failed = true
	}
	if proposePackUpgrades(ctx, env, loadedRepos(loaded), g.ticked, errOut) {
		failed = true
	}
	if sweepWaitDates(ctx, env, loadedRepos(loaded), g.ticked, errOut) {
		failed = true
	}
	if sweepRepos(ctx, env, db, cfg, g.ticked, g.checked, errOut) {
		failed = true
	}
	if sweepNodes(ctx, env, db, errOut) {
		failed = true
	}
	return failed
}

// loadedRepos are the repos of loaded that loaded without an error.
func loadedRepos(loaded []repoconfig.Loaded) []repoconfig.Repo {
	var out []repoconfig.Repo
	for _, l := range loaded {
		if l.Err == nil {
			out = append(out, l.Repo)
		}
	}
	return out
}

// openedForge is the forge of one loaded repo, or why it has none.
type openedForge struct {
	rf  repoForge
	err error
}

// openForges opens, without output, the forge of each repo in loaded that loaded and is
// dispatchable; the others carry their load, duplicate-slug or Dispatchable error. When no repo
// gets a forge it returns the first token error. When no repo needed a forge, a GitHub token
// must still be set, as before forges were per repo. Its GitHub clients live one tick, so they
// remember each enrichment of an open pull request (forge.GitHub.EnrichMemo).
func openForges(ctx context.Context, env tickEnv, loaded []repoconfig.Loaded) ([]openedForge, error) {
	o := newForgeOpener(env.Getenv, env.ForgeURL)
	o.enrichMemo = true
	out := make([]openedForge, len(loaded))
	var tally openTally
	for i, l := range loaded {
		err := l.Err
		if err == nil {
			err = repoconfig.Dispatchable(l.Repo)
		}
		if err != nil {
			out[i].err = err
			continue
		}
		out[i].rf, out[i].err = o.forRepo(ctx, l.Repo)
		tally.add(out[i].err)
	}
	if err := tally.err(env.Getenv); err != nil {
		return nil, err
	}
	return out, nil
}

// oneLine is the text of err on one line.
func oneLine(err error) string {
	return strings.ReplaceAll(strings.TrimSpace(err.Error()), "\n", "; ")
}

// mustRegather reports a gather the next tick must repeat although its precheck may not change:
// a push by hand that could not be checked (dispatch.Pre.PushedIncomplete), a [decisions] that
// could not be read (dispatch.RepoInput.DecisionsErr) or a PR whose widening could not be measured
// (forge.PR.WideningUnknown), whose [merge] ordered_paths could not be measured
// (forge.PR.OrderUnknown) or whose red jobs could not be read or are not settled yet
// (dispatch.RepoInput.JobsUnsettled).
// Decide holds the routes these touch this tick, and none of them is in the fingerprint, so a
// saved fingerprint would keep the repo not due.
func mustRegather(pre dispatch.Pre, in dispatch.RepoInput) bool {
	if pre.PushedIncomplete || in.DecisionsErr != "" || in.JobsUnsettled() {
		return true
	}
	unknown := func(pr forge.PR) bool { return pr.WideningUnknown || pr.OrderUnknown }
	for _, prs := range prLists(&in.Snapshot) {
		if slices.ContainsFunc(prs, unknown) {
			return true
		}
	}
	return false
}

// gatheredRepo is a repo whose full gather ran in this tick, with its precheck fingerprint.
// hold keeps its tick state from being saved: the gather must be repeated (mustRegather), so the
// next tick gathers again.
type gatheredRepo struct {
	repo repoconfig.Repo
	in   dispatch.RepoInput
	fp   string
	hold bool
}

// checkedRepo is a repo whose precheck passed in this tick, with that precheck.
type checkedRepo struct {
	repo repoconfig.Repo
	pre  dispatch.Pre
}

// saveRunViews replaces the run view of each repo with its open and parked runs as they stand
// after apply (the markers of this host and of the nodes read again), with the titles and measured stands of its precheck. Each repo whose view was not
// saved gets a save run view line on errOut; failed reports one.
func saveRunViews(ctx context.Context, env tickEnv, db *sql.DB, repos []checkedRepo, errOut io.Writer) (failed bool) {
	if len(repos) == 0 {
		return false
	}
	var parked map[string][]runs.Row
	var all []park.Marker
	stateDir, err := env.stateDir()
	var markerDirs []string
	if err == nil {
		markerDirs, err = park.HostMarkerDirs(env.Getenv, stateDir)
	}
	if err == nil {
		all, err = park.ReadMarkersIn(markerDirs)
	}
	if err == nil {
		onNodes, _, _ := env.nodeMarkers(ctx) // a node that does not read shows no parked run
		_, parked, err = controllerMarkers(ctx, db, append(all, onNodes...))
	}
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: save run view: %s\n", oneLine(err))
		return true
	}
	for _, cr := range repos {
		if err := saveRunView(ctx, env, db, cr, parked[cr.repo.Slug]); err != nil {
			failed = true
			_, _ = fmt.Fprintf(errOut, "lighthouse: save run view %s: %s\n", cr.repo.Slug, oneLine(err))
		}
	}
	return failed
}

// saveRunView saves the run view of one repo; see saveRunViews.
func saveRunView(ctx context.Context, env tickEnv, db *sql.DB, cr checkedRepo, parked []runs.Row) error {
	open, err := runs.OpenBriefs(ctx, db, cr.repo.Slug)
	if err != nil {
		return err
	}
	ids := make([]int64, len(parked))
	for i, r := range parked {
		ids[i] = r.ID
	}
	briefs, err := runs.BriefsByID(ctx, db, ids)
	if err != nil {
		return err
	}
	if err := dispatch.SaveRunView(ctx, db, cr.repo.Slug, dispatch.RunViews(cr.pre, open, briefs), env.now()); err != nil {
		return err
	}
	return dispatch.SaveWaiting(ctx, db, cr.repo.Slug, dispatch.WaitingViews(cr.pre, open), env.now())
}

// sweepRepos runs workplace.Sweep for each repo: the workspaces of issues the controller no
// longer holds go, when nothing is lost by it (workplace.Cleanup), and the workspace of a
// scheduled run without an open row goes forcibly. Each removed
// workspace gets a removed line on errOut, each repo whose sweep failed a cleanup line; a
// workspace it keeps gets no line: it is in Leftover workspaces. A repo without a
// workspace to sweep builds no workplace. failed reports a cleanup line.
func sweepRepos(ctx context.Context, env tickEnv, db *sql.DB, cfg hostconfig.Dispatch, forges map[string]forge.Forge,
	repos []checkedRepo, errOut io.Writer) (failed bool) {
	for _, sr := range repos {
		slug := sr.repo.Slug
		if msg := cloneProblem(ctx, env, cfg, sr.repo); msg != "" {
			failed = true
			_, _ = fmt.Fprintf(errOut, "lighthouse: cleanup %s: %s\n", slug, msg)
		}
		removed, err := sweepOne(ctx, env, db, cfg, forges[slug], sr)
		for _, l := range removed {
			of := fmt.Sprintf("%s#%d", slug, l.Issue)
			if l.Schedule != "" {
				of = slug + " scheduled:" + l.Schedule
			}
			_, _ = fmt.Fprintf(errOut, "lighthouse: removed workspace %s of %s\n", l.WorkspaceID, of)
		}
		if err != nil {
			failed = true
			_, _ = fmt.Fprintf(errOut, "lighthouse: cleanup %s: %s\n", slug, oneLine(err))
		}
	}
	return failed
}

// sweepNodes removes the transcript mirrors and tick-side carriers of node runs that are no
// longer open (sweepNodeLeftovers); a failure gets a cleanup line on errOut, and failed reports it.
func sweepNodes(ctx context.Context, env tickEnv, db *sql.DB, errOut io.Writer) (failed bool) {
	dir, err := env.stateDir()
	if err == nil {
		err = sweepNodeLeftovers(ctx, db, dir)
	}
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: cleanup node leftovers: %s\n", oneLine(err))
		return true
	}
	return false
}

// sweepOne sweeps one repo, whose forge is f; see sweepRepos.
func sweepOne(ctx context.Context, env tickEnv, db *sql.DB, cfg hostconfig.Dispatch, f forge.Forge,
	sr checkedRepo) ([]workplace.Leftover, error) {
	refs, err := runs.Workspaces(ctx, db, sr.repo.Slug)
	if err != nil || len(refs) == 0 {
		return nil, err
	}
	dir, err := env.stateDir()
	if err != nil {
		return nil, err
	}
	in := workplace.SweepInput{
		Repo:         sr.repo.Slug,
		InController: dispatch.InController(sr.pre),
		MergedHead: func(ctx context.Context, branch string) (string, error) {
			prs, err := f.BranchPRs(ctx, branch)
			if err != nil {
				return "", err
			}
			return dispatch.MergedHead(prs), nil
		},
	}
	return workplace.Sweep(ctx, db, env.place(cfg, sr.repo, dir), env.runner(), in, env.now())
}

// decideAndApply decides once over the gathered repos and applies the actions. Each deferral
// gets a deferred line on errOut, each repo with a failed action an apply line. It saves the
// fingerprint of a repo only when none of its actions was deferred or failed and its gather need
// not be repeated (gatheredRepo.hold), so the next tick tries again (spec §3 step 2), and replaces the deferred rows of each gathered repo with the
// deferrals of Decide. forges holds the forge of each gathered repo. failed reports an apply
// line or a state that was not saved. res is the result of apply, empty without a gathered repo.
func decideAndApply(ctx context.Context, env tickEnv, db *sql.DB, cfg hostconfig.Dispatch, facts hostFacts, forges map[string]forge.Forge,
	gathered []gatheredRepo, errOut io.Writer) (res dispatch.Result, failed bool, err error) {
	if len(gathered) == 0 {
		return dispatch.Result{}, false, nil
	}
	inputs := make([]dispatch.RepoInput, len(gathered))
	repos := make(map[string]repoconfig.Repo, len(gathered))
	for i, g := range gathered {
		inputs[i] = g.in
		repos[g.repo.Slug] = g.repo
	}
	actions := dispatch.Decide(decideInput(ctx, env, cfg, inputs, &facts.Brake, errOut))
	if saveIdle(ctx, env, db, gathered, actions, errOut) {
		failed = true
	}
	// An idle mark has no effect: Apply does not know the kind.
	actions = slices.DeleteFunc(actions, func(a dispatch.Action) bool { return a.Kind == dispatch.KindIdle })
	res, err = applyActions(ctx, env, db, cfg, facts.MarkerNode, forges, repos, actions, errOut)
	if err != nil {
		return dispatch.Result{}, false, fmt.Errorf("tick: %w", err)
	}
	for _, g := range gathered {
		// What Decide deferred plus what apply found out, such as a busy workplace; a key in both
		// is one row.
		defers := append(repoDefers(actions, g.repo.Slug), repoDefers(res.DeferredActions, g.repo.Slug)...)
		titles := make(map[int]string, len(g.in.Snapshot.Items))
		for _, it := range g.in.Snapshot.Items {
			titles[it.Issue] = it.Title
		}
		if err := dispatch.SaveDeferred(ctx, db, g.repo.Slug, defers, titles, env.now()); err != nil {
			failed = true
			_, _ = fmt.Fprintf(errOut, "lighthouse: save deferred %s: %s\n", g.repo.Slug, oneLine(err))
		}
	}
	for _, d := range res.Deferred {
		_, _ = fmt.Fprintf(errOut, "lighthouse: deferred %s\n", d)
	}
	for _, g := range gathered {
		slug := g.repo.Slug
		if err := res.Failed[slug]; err != nil {
			failed = true
			_, _ = fmt.Fprintf(errOut, "lighthouse: apply %s: %s\n", slug, oneLine(err))
			continue
		}
		// A deferral of an issue ("<slug>#<n>: ") or of a scheduled run ("<slug> scheduled:..."),
		// or an action apply logged for the next tick (Result.Retry): no fingerprint, so it is due.
		if g.hold || res.Retry[slug] || slices.ContainsFunc(res.Deferred, func(d string) bool {
			return strings.HasPrefix(d, slug+"#") || strings.HasPrefix(d, slug+" ")
		}) {
			continue
		}
		state := dispatch.TickState{Fingerprint: g.fp, FullAt: g.in.Snapshot.GatheredAt}
		if err := dispatch.SaveTickState(ctx, db, slug, state, env.now()); err != nil {
			failed = true
			_, _ = fmt.Fprintf(errOut, "lighthouse: save tick state %s: %s\n", slug, oneLine(err))
		}
	}
	return res, failed, nil
}

// saveIdle saves per gathered repo the idle counts of this evaluation: an issue Decide marked
// KindIdle gets the count it came in with plus one, every other issue loses its count, so only
// evaluations in a row count. failed reports a count that was not saved.
func saveIdle(ctx context.Context, env tickEnv, db *sql.DB, gathered []gatheredRepo, actions []dispatch.Action,
	errOut io.Writer) (failed bool) {
	for _, g := range gathered {
		counts := map[int]int{}
		for _, a := range actions {
			if a.Kind == dispatch.KindIdle && a.Repo == g.repo.Slug {
				counts[a.Issue] = g.in.IdleTicks[a.Issue] + 1
			}
		}
		if err := dispatch.SaveIdle(ctx, db, g.repo.Slug, counts, env.now()); err != nil {
			failed = true
			_, _ = fmt.Fprintf(errOut, "lighthouse: save idle counts %s: %s\n", g.repo.Slug, oneLine(err))
		}
	}
	return failed
}

// applyActions applies actions to repos, each with its forge in forges and its workplace; apply
// logs to errOut with the "lighthouse: " of every tick line. Without actions it applies nothing.
// tick and `lighthouse run` share it. Every repo in repos has a board: Dispatchable guarantees it.
// markerNode is hostFacts.MarkerNode: a marker of a session in it is removed on that node.
func applyActions(ctx context.Context, env tickEnv, db *sql.DB, cfg hostconfig.Dispatch, markerNode map[string]string,
	forges map[string]forge.Forge, repos map[string]repoconfig.Repo, actions []dispatch.Action, errOut io.Writer) (dispatch.Result, error) {
	if len(actions) == 0 {
		return dispatch.Result{}, nil
	}
	dir, err := env.stateDir()
	if err != nil {
		return dispatch.Result{}, err
	}
	markerDirs, err := park.HostMarkerDirs(env.Getenv, dir)
	if err != nil {
		return dispatch.Result{}, err
	}
	places := env.places(cfg, dir)
	// Apply's joined error is dropped on purpose: the same errors are in res.Failed, per
	// repo: the callers write their apply lines from it, and tick decides which fingerprints
	// it saves.
	judges := env.judgesOf(cfg)
	res, _ := dispatch.Apply(ctx, dispatch.Env{
		DB:             db,
		Forge:          func(slug string) forge.Forge { return forges[slug] },
		Workplace:      func(slug, node, profile string) workplace.Workplace { return places(repos[slug], node, profile) },
		Run:            env.runner(),
		MCPConfig:      func(profile string) string { return cfg.Profiles[profile].MCPConfig },
		PermissionMode: permissionModeOf(cfg), Model: modelOf(cfg), MemoryMaxGB: cfg.MemoryMaxGB,
		OtelEndpoint: runOtelEndpoint(cfg, env.HostToml),
		ScheduledJob: scheduledJob(env, db, cfg, forges, repos),
		Remote:       scheduledRemote(env, dir, repos),
		RoundLimit:   func(slug string) string { return repos[slug].Controller.AtRoundLimit },
		Labels:       func(slug string) repoconfig.Labels { return repos[slug].Labels },
		Experiments:  declaredExperiments(repos),
		StateDir:     dir,
		MarkerDir:    markerDirs[0],
		RemoveMarker: func(session, key string) error {
			return env.removeMarker(ctx, cfg, markerDirs, markerNode[session], session, key)
		},
		MaxWait:         cfg.MaxWait,
		Now:             env.now,
		NewSession:      runs.NewSessionID,
		Log:             prefixed{errOut},
		Getenv:          env.Getenv,
		TokenEnv:        func(slug string) string { return tokenEnvName(repos[slug]) },
		TokenEnvs:       tokenEnvs(cfg),
		StartPusher:     env.startPusher(dir),
		RepoDir:         func(slug string) string { return repos[slug].Dir },
		ClassifyAnswer:  env.lazyClassifier(),
		JudgeQuestion:   judges.question,
		JudgeResume:     judges.resume,
		JudgeAdopt:      judges.adopt,
		JudgePermission: judges.permission,
		JudgeDesign:     judges.design,
		JudgeCIRerun:    judges.ciRerun,
		WorkPaths: func(slug string) dispatch.WorkPaths {
			return dispatch.WorkPaths{Specs: repos[slug].SpecsDir, Plans: repos[slug].PlansDir}
		},
		Trust: func(slug string) *dispatch.Trust { return dispatch.NewTrust(forges[slug], cfg.AnswerPermissions) },
	}, actions)
	return res, nil
}

// declaredExperiments are the [[experiment]] declarations of every served repo, in slug order.
func declaredExperiments(repos map[string]repoconfig.Repo) []experiment.Declared {
	var out []experiment.Declared
	for _, slug := range slices.Sorted(maps.Keys(repos)) {
		for _, e := range repos[slug].Experiments {
			out = append(out, experiment.Declared{Repo: slug, Experiment: e})
		}
	}
	return out
}

// removeMarker removes the resume marker of session while its key is key: on node (DELETE
// markers through serve), or in markerDirs when node is "".
func (e tickEnv) removeMarker(ctx context.Context, cfg hostconfig.Dispatch, markerDirs []string, node, session, key string) error {
	if node == "" {
		return park.RemoveMarkerIn(markerDirs, session, key)
	}
	c := e.serve(cfg, node)
	if c == nil {
		return fmt.Errorf("node %s is not in host.toml: its marker stays", node)
	}
	return c.DeleteMarker(ctx, session, key)
}

// prefixed writes each line apply logs with the "lighthouse: " of every tick line: apply
// writes one line per Write.
type prefixed struct{ w io.Writer }

func (p prefixed) Write(b []byte) (int, error) {
	if _, err := io.WriteString(p.w, "lighthouse: "); err != nil {
		return 0, err
	}
	return p.w.Write(b)
}

// gatherRepo runs the precheck for repo and, when it is due, the full gather; in is nil when
// the repo is not due. fp is the fingerprint of the precheck: tick saves it after apply.
// pre is the precheck, also when the repo is not due or its full gather fails: tick builds the
// run view and the sweep from it after apply; it is nil only when the precheck failed. A full
// gather writes one gathered line to errOut. rf is the forge of repo.
func gatherRepo(ctx context.Context, env tickEnv, db *sql.DB, cfg hostconfig.Dispatch, facts hostFacts, repo repoconfig.Repo,
	rf repoForge, errOut io.Writer) (in *dispatch.RepoInput, fp string, _ *dispatch.Pre, err error) {
	pre, err := measuredPre(ctx, env, db, cfg, rf, repo, errOut)
	if err != nil {
		return nil, "", nil, err
	}
	pre.Markers, pre.PauseUntil, pre.Unreadable = facts.Markers[repo.Slug], facts.PauseUntil, facts.Unreadable
	pre.MarkersIncomplete = facts.MarkersIncomplete
	fp = dispatch.Fingerprint(pre)
	prev, err := dispatch.LoadTickState(ctx, db, repo.Slug)
	if err != nil {
		return nil, "", &pre, err
	}
	now := env.now()
	boundaries := append(dispatch.Boundaries(cfg, pre.OpenRuns, pre.Runs, pre.Markers, now),
		dispatch.ScheduleBoundaries(repo.Schedules, now)...)
	due, reason := dispatch.Due(prev, fp, now, boundaries)
	if !due {
		return nil, "", &pre, nil
	}
	ri, err := repoInput(ctx, db, cfg, rf.Forge, pre, rf.who, errOut, now)
	if err != nil {
		return nil, "", &pre, err
	}
	if err := measureInvestigations(ctx, env, cfg, repo, &ri, pre.OpenRuns, errOut); err != nil {
		return nil, "", &pre, err
	}
	if ri.IdleTicks, err = dispatch.LoadIdle(ctx, db, repo.Slug); err != nil {
		return nil, "", &pre, err
	}
	env.withDecisions(ctx, cfg, repo, &ri, errOut)
	env.withWidening(ctx, cfg, repo, &ri, errOut)
	env.withOrder(ctx, repo, &ri, errOut)
	withFailedJobs(ctx, rf.Forge, repo, &ri, errOut)
	_, _ = fmt.Fprintf(errOut, "lighthouse: gathered %s: %d items (%s)\n", repo.Slug, len(ri.Snapshot.Items), reason)
	return &ri, fp, &pre, nil
}

// prepare is the board half of a gather: the open runs, the branch of each issue's last run,
// and the board with the PRs of those branches. The To do marks of the last precheck spare the
// comment reads of unchanged To do items (dispatch.ToDoProbe); with save, prepare saves the
// marks when they changed, so the next precheck reads none on an unchanged board. The issues
// whose last run is a push row closed on a question (dispatch.PushQuestionRows) get their
// PushedQuestion; a forge error there is a line on errOut and Pre.PushedIncomplete.
func prepare(ctx context.Context, db *sql.DB, cfg hostconfig.Dispatch, rf repoForge, repo repoconfig.Repo,
	save bool, now time.Time, errOut io.Writer) (dispatch.Pre, error) {
	open, err := runs.Open(ctx, db, repo.Slug)
	if err != nil {
		return dispatch.Pre{}, err
	}
	history, err := runs.History(ctx, db, repo.Slug)
	if err != nil {
		return dispatch.Pre{}, err
	}
	state, err := dispatch.LoadTickState(ctx, db, repo.Slug)
	if err != nil {
		return dispatch.Pre{}, err
	}
	probe := dispatch.ToDoProbe{Known: state.ToDo, TokenLogin: rf.who, Trust: dispatch.NewTrust(rf.Forge, cfg.AnswerPermissions),
		Log: errOut}
	pre, err := dispatch.Prepare(ctx, rf.Forge, repo, open, dispatch.IssueBranches(history),
		dispatch.PushQuestionRows(history), probe)
	if err != nil {
		return dispatch.Pre{}, err
	}
	if save && !dispatch.SameToDo(state.ToDo, pre.ToDo) {
		if err := dispatch.SaveToDo(ctx, db, repo.Slug, pre.ToDo, now); err != nil {
			return dispatch.Pre{}, err
		}
	}
	return pre, nil
}

// measuredPre is the precheck half of a gather that tick and `lighthouse run` share: it
// adopts the sessions of uncertain starts, reads the board half (prepare), and measures the
// open runs. Adoption comes first, so the open runs prepare reads already hold a session that
// showed up in this tick.
func measuredPre(ctx context.Context, env tickEnv, db *sql.DB, cfg hostconfig.Dispatch, rf repoForge,
	repo repoconfig.Repo, errOut io.Writer) (dispatch.Pre, error) {
	if err := adopt(ctx, env, db, cfg, repo, errOut); err != nil {
		return dispatch.Pre{}, err
	}
	pre, err := prepare(ctx, db, cfg, rf, repo, true, env.now(), errOut)
	if err != nil {
		return dispatch.Pre{}, err
	}
	if err := env.withAutoPRs(ctx, db, rf, repo, &pre); err != nil {
		return dispatch.Pre{}, err
	}
	if pre.Stands, pre.Runs, err = measure(ctx, env, cfg, repo, pre.OpenRuns, errOut); err != nil {
		return dispatch.Pre{}, err
	}
	return pre, nil
}

// adopt runs workplace.AdoptSessions for repo when one of its open runs has a workspace but no
// session key; otherwise it builds no workplace. A run it cannot look up keeps no key and gets
// a measure line on errOut: the tick goes on without it.
func adopt(ctx context.Context, env tickEnv, db *sql.DB, cfg hostconfig.Dispatch, repo repoconfig.Repo, errOut io.Writer) error {
	open, err := runs.Open(ctx, db, repo.Slug)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(open, func(r runs.OpenRun) bool { return r.WorkspaceID != "" && r.WorkplaceSession == "" }) {
		return nil
	}
	dir, err := env.stateDir()
	if err != nil {
		return err
	}
	if err := workplace.AdoptSessions(ctx, db, env.place(cfg, repo, dir), repo.Slug); err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: measure %s: %s\n", repo.Slug, oneLine(err))
	}
	return nil
}

// measure measures each open run that has a workspace, on the node and in the profile of the run:
// the stand of its session (only with a session key) and its RunState. A run it cannot measure has neither, and gets a measure line
// on errOut; the other runs are still measured. The error is only for a missing state
// directory.
func measure(ctx context.Context, env tickEnv, cfg hostconfig.Dispatch, repo repoconfig.Repo,
	open []runs.OpenRun, errOut io.Writer) (map[int64]workplace.Stand, map[int64]dispatch.RunState, error) {
	stands := map[int64]workplace.Stand{}
	states := map[int64]dispatch.RunState{}
	var place workplace.Place
	var dir string
	for _, r := range open {
		if r.WorkspaceID == "" {
			continue
		}
		if place == nil {
			var err error
			if dir, err = env.stateDir(); err != nil {
				return nil, nil, err
			}
			place = env.place(cfg, repo, dir)
		}
		m := runProbe{w: place(r.Node, r.Profile), stateDir: dir}
		stand, measured, state, err := m.measure(ctx, r)
		if err != nil {
			_, _ = fmt.Fprintf(errOut, "lighthouse: measure %s: run %d: %s\n", repo.Slug, r.ID, oneLine(err))
			continue
		}
		if measured {
			stands[r.ID] = stand
		}
		states[r.ID] = state
	}
	return stands, states, nil
}

// measureInvestigations sets RunState.After of each measured open investigation run in in (trigger
// key investigate:<id>): its workspace measured now (runProbe.investigation). It runs after
// repoInput read the comments and before decide (spec §B3, AC2): a run that writes and then posts its
// verdict is then caught, because a verdict decide sees was there before this measure. A measure
// taken before the comments could miss a write made just before a verdict it reads. A part that does
// not answer gives After with OK false and a measure line. The error is only for a missing state
// directory.
func measureInvestigations(ctx context.Context, env tickEnv, cfg hostconfig.Dispatch, repo repoconfig.Repo,
	in *dispatch.RepoInput, open []runs.OpenRun, errOut io.Writer) error {
	var place workplace.Place
	meter := dispatch.MeasureEnv{Run: env.runner(), LsRemote: env.LsRemote, RepoDir: repo.Dir,
		Env: dispatch.ScrubbedEnv(env.Getenv, tokenEnvName(repo))}
	for _, r := range open {
		state, measured := in.Runs[r.ID]
		if !measured || r.WorkspaceID == "" || !strings.HasPrefix(r.TriggerKey, runs.TriggerInvestigate+":") {
			continue
		}
		if place == nil {
			dir, err := env.stateDir()
			if err != nil {
				return err
			}
			place = env.place(cfg, repo, dir)
		}
		m := runProbe{w: place(r.Node, r.Profile), meter: meter}
		var err error
		if state.After, err = m.investigation(ctx, r); err != nil {
			_, _ = fmt.Fprintf(errOut, "lighthouse: measure %s: run %d: investigation: %s\n", repo.Slug, r.ID, oneLine(err))
		}
		in.Runs[r.ID] = state
	}
	return nil
}

// runProbe measures one open run in its workplace and against the state directory
// (permission notes). The resume markers of the usage guard are not its: tick reads them once
// per tick (readHostFacts) and Decide gets them in RepoInput.Markers.
type runProbe struct {
	w        workplace.Workplace
	stateDir string
	meter    dispatch.MeasureEnv // the measure of an investigation run (investigation)
}

// investigation measures the workspace of the open investigation run r now (spec §B3, AC2): on a
// node through the GitMeter of its workplace, on self with git on the worktree path the workplace
// looks up. A part that does not answer gives a Measure that is not OK, with the error: settle
// then counts the outcome of the run as not proven.
func (m *runProbe) investigation(ctx context.Context, r runs.OpenRun) (*dispatch.Measure, error) {
	ws := workplace.Workspace{ID: r.WorkspaceID}
	if r.Node == "" {
		got, err := m.w.Lookup(ctx, r.WorkspaceID)
		if err != nil {
			return &dispatch.Measure{}, fmt.Errorf("lookup: %w", err)
		}
		ws.Path = got.Path
	}
	after, err := dispatch.MeasureWorkspace(ctx, m.w, r.Node, ws, r.Branch, m.meter)
	return &after, err
}

// measure reads the sessions of the run's workspace, its transcript when the workplace has
// one, its permission note (permission) and its other notes (notes). A workspace the workplace no
// longer knows is Gone, not an error. measured says whether stand holds the stand of the
// session whose key the run recorded.
func (m *runProbe) measure(ctx context.Context, r runs.OpenRun) (stand workplace.Stand, measured bool, s dispatch.RunState, err error) {
	sessions, err := m.w.Sessions(ctx, r.WorkspaceID)
	switch {
	case errors.Is(err, workplace.ErrGone):
		s.Gone = true
	case err != nil:
		return 0, false, dispatch.RunState{}, err
	}
	if r.WorkplaceSession != "" {
		for _, ses := range sessions {
			if ses.Key == r.WorkplaceSession {
				stand, measured, s.SessionAt = ses.Stand(), true, ses.UpdatedAt
				break
			}
		}
	}
	if !s.Gone {
		if s.Transcript, s.TranscriptUnmeasurable, err = m.transcript(ctx, r); err != nil {
			return 0, false, dispatch.RunState{}, err
		}
	}
	if s.Permission, err = m.permission(ctx, r); err != nil {
		return 0, false, dispatch.RunState{}, err
	}
	s.Unit = m.unit(ctx, r, s.Gone)
	s.NoSession = noRunningSession(s.Unit, sessions)
	if err = m.notes(ctx, r, &s); err != nil {
		return 0, false, dispatch.RunState{}, err
	}
	return stand, measured, s, nil
}

// notes reads the notes the session of r left for the controller besides its permission note:
// the post-failed note (postFailed) and the note of its forge guard (sensitiveRefs).
func (m *runProbe) notes(ctx context.Context, r runs.OpenRun, s *dispatch.RunState) (err error) {
	if s.PostFailed, err = m.postFailed(ctx, r); err != nil {
		return err
	}
	s.SensitiveRefs, err = m.sensitiveRefs(r)
	return err
}

// sensitiveRefs is the note the forge guard of the run's session wrote when it refused a write,
// nil without one. Only a run on this host is read: the node API carries no such note, and Decide
// starts no run on a node while the component is on (holdSensitiveRefs).
func (m *runProbe) sensitiveRefs(r runs.OpenRun) (*dispatch.SensitiveRefs, error) {
	if r.Node != "" || r.SessionID == "" {
		return nil, nil
	}
	return dispatch.ReadSensitiveRefs(m.stateDir, r.SessionID)
}

// noRunningSession reports whether the forge names no session that is still working or waiting.
// Only a shared unit (software profile) needs it, and its sessions read held: a failed read never
// gets here. A run without such a unit leaves it false (#1207).
func noRunningSession(u *workplace.UnitState, sessions []workplace.Session) bool {
	return u != nil && u.Shared &&
		!slices.ContainsFunc(sessions, func(ses workplace.Session) bool { return ses.Stand() != workplace.Done })
}

// unit is the state of the run's process unit, nil when it is not measurable: a workplace without
// units, a gone workspace, a run on a node, or a read that failed. A failed read never says
// "gone": the run then stays as it was, and only the time rules apply.
func (m *runProbe) unit(ctx context.Context, r runs.OpenRun, gone bool) *workplace.UnitState {
	ur, ok := m.w.(workplace.UnitReader)
	if !ok || gone || r.Node != "" || r.WorkplaceSession == "" {
		return nil
	}
	st, err := ur.Unit(ctx, r.WorkspaceID)
	if err != nil {
		return nil
	}
	return &st
}

// postFailed is the post-failed note of the run, nil without one. It reads like permission: on a
// node through serve (workplace.PostFailedReader), otherwise from the state directory. Content
// that does not parse is a note with Unreadable set, never an error: the controller must still see
// that a post failed. A serve that does not answer is an error.
func (m *runProbe) postFailed(ctx context.Context, r runs.OpenRun) (*dispatch.PostFailed, error) {
	pr, ok := m.w.(workplace.PostFailedReader)
	if r.Node == "" || !ok {
		return dispatch.ReadPostFailed(m.stateDir, r.SessionID)
	}
	data, mod, err := pr.PostFailed(ctx, r.SessionID)
	if err != nil || data == nil {
		return nil, err
	}
	return dispatch.ParsePostFailed(data, mod), nil
}

// permission is the permission note of the run, nil without one. A run on a node whose
// workplace reads notes there (workplace.PermissionReader) gets it through serve; any other run
// reads the state directory. Every kenn-forge adapter is a PermissionReader, also on self, where
// it is not measurable: hence the node first. A serve that does not answer is an error: the run
// is not measurable this tick.
//
// A note of a missing path on self also gets Candidates (#942): the files in the run's worktree
// that share a tail of the path, searched in the path the workplace looks up. The session gets
// those paths as they are, so this assumes the session sees the worktree at the same path as the
// host, as Relocate does (#237); the note's Worktree only says the run had a worktree. A run on a
// node is not measured: its worktree is on the node, so Candidates stays empty and means "not
// measured", never "no hit".
func (m *runProbe) permission(ctx context.Context, r runs.OpenRun) (*dispatch.Permission, error) {
	pr, ok := m.w.(workplace.PermissionReader)
	if r.Node == "" || !ok {
		return m.selfPermission(ctx, r)
	}
	data, err := pr.Permission(ctx, r.SessionID)
	if err != nil || data == nil {
		return nil, err
	}
	return dispatch.ParsePermission(data)
}

// selfPermission reads the note from the state directory and, for a missing path on self, adds
// the Candidates of the worktree. A note of an earlier run on the same session (OfRun) is not
// searched: Decide does not count it, and the walk would run every tick the note stays.
func (m *runProbe) selfPermission(ctx context.Context, r runs.OpenRun) (*dispatch.Permission, error) {
	p, err := dispatch.ReadPermission(m.stateDir, r.SessionID)
	if err != nil || p == nil || r.Node != "" || !p.Searchable(r.StartedAt) {
		return p, err
	}
	// A workspace the workplace no longer knows (or cannot look up) is not measured: the note
	// still counts, without Candidates.
	if ws, err := m.w.Lookup(ctx, r.WorkspaceID); err == nil {
		p.Candidates = dispatch.FindInWorktree(p.Path, ws.Path)
	}
	return p, nil
}

// transcript is the transcript of the run's session, or nil when it is not measurable: a
// workplace without transcripts, no transcript directory on this host, no transcript file yet
// (an uncertain start whose agent never ran), or a transcript without a timestamp.
// A node that did not answer (workplace.ErrUnanswered) is an error: the run is not measured
// this tick, so a nil transcript never makes it silent. unmeasurable is true when the workplace
// should hold a transcript but cannot show it (workplace.ErrNotMeasurable): Decide then never
// reads the nil as "no work after the Stop" (#514).
func (m *runProbe) transcript(ctx context.Context, r runs.OpenRun) (t *workplace.Transcript, unmeasurable bool, err error) {
	tr, ok := m.w.(workplace.Transcripts)
	if !ok {
		return nil, false, nil
	}
	got, err := tr.Transcript(ctx, r.WorkspaceID, r.SessionID)
	if errors.Is(err, workplace.ErrUnanswered) {
		return nil, false, err // the node did not answer: the run is not measurable, never silent
	}
	if errors.Is(err, workplace.ErrNotMeasurable) {
		return nil, true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &got, false, nil
}

// decideInput is the Input of one decide over repos, with the limits of host.toml [dispatch],
// the node of each profile, and brake; a nil brake is no brake.
func decideInput(ctx context.Context, env tickEnv, cfg hostconfig.Dispatch, repos []dispatch.RepoInput, brake *dispatch.Brake, errOut io.Writer) dispatch.Input {
	return dispatch.Input{Now: env.now(), Night: cfg.Night, Repos: repos, Brake: brake,
		MaxWait: dispatch.Duration(cfg.MaxWait), MaxRuntime: dispatch.Duration(cfg.MaxRuntime),
		ProfileNodes: profileNodes(cfg), TranscriptURL: cfg.TranscriptURL,
		NodeTranscriptURLs: nodeTranscriptURLs(ctx, env, errOut)}
}

// profileNodes maps each profile that names a node to that node's node_id; nil when none
// does. The local workplace has no nodes: every run of it is on this host.
func profileNodes(cfg hostconfig.Dispatch) map[string]string {
	if cfg.Workplace == hostconfig.WorkplaceLocal {
		return nil
	}
	var out map[string]string
	for name := range cfg.Profiles {
		if id := cfg.NodeID(name); id != "" {
			if out == nil {
				out = map[string]string{}
			}
			out[name] = id
		}
	}
	return out
}

// repoInput completes the gather of pre and returns what Decide knows of the repo. It reads
// the history only after the comments: `lighthouse run` takes no tick.lock and writes its
// run row before its Started, so a Started in the snapshot always has its row in the history
// and the orphan rule never hands back a fresh run.
func repoInput(ctx context.Context, db *sql.DB, cfg hostconfig.Dispatch, f forge.Forge, pre dispatch.Pre,
	login func() (string, error), errOut io.Writer, now time.Time) (dispatch.RepoInput, error) {
	who, err := login()
	if err != nil {
		return dispatch.RepoInput{}, err
	}
	snap, err := dispatch.Complete(ctx, f, pre, dispatch.NewTrust(f, cfg.AnswerPermissions), who, errOut, now)
	if err != nil {
		return dispatch.RepoInput{}, err
	}
	history, err := runs.History(ctx, db, pre.Repo.Slug)
	if err != nil {
		return dispatch.RepoInput{}, err
	}
	installed, err := dispatch.Installed(pre.Repo.Dir)
	if err != nil {
		return dispatch.RepoInput{}, err
	}
	in := dispatch.RepoInput{
		Snapshot: snap, Controller: *pre.Repo.Controller, Language: pre.Repo.Language,
		LocationPrefix: pre.Repo.Labels.LocationPrefix, Labels: pre.Repo.Labels,
		DefaultBranch: pre.Repo.DefaultBranch, Installed: installed, History: history, Stands: pre.Stands, Runs: pre.Runs,
		Markers: pre.Markers, Unreadable: pre.Unreadable, MarkersIncomplete: pre.MarkersIncomplete,
		WorkflowPush: cfg.WorkflowPush != nil, PushTimeout: dispatch.PushTimeout(cfg),
		LabelStatus: pre.Repo.LabelStatus(), Closed: pre.Closed,
	}
	err = withAutoInputs(ctx, db, &in, pre.Repo, who, errOut)
	return in, err
}

// tokenEnvs are the token_env names of every repo in host.toml, gathered this tick or not: the
// agent of a scheduled run must not inherit any of them.
func tokenEnvs(cfg hostconfig.Dispatch) []string {
	var out []string
	for _, l := range repoconfig.LoadAll(cfg.Repos) {
		name := l.Repo.TokenEnv
		if l.Err != nil { // a repo that does not load still has a token the agent must not see
			name = repoconfig.LenientTokenEnv(l.Path)
		}
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// cloneProblem is the one-line report, with its repair, of a kenn-forge clone of repo that is not
// bare (kennforge.CheckClone, #478); "" when the clone is sound, when there is nothing to check
// (another workplace, no HOME, no worktree to find the clone from) or when the check itself
// fails: a failing check must not hide the sweep, so it is reported as a problem of its own.
func cloneProblem(ctx context.Context, env tickEnv, cfg hostconfig.Dispatch, repo repoconfig.Repo) string {
	home := env.Getenv("HOME")
	if env.Workplace != nil || cfg.Workplace != hostconfig.WorkplaceKennForge || home == "" {
		return ""
	}
	msg, err := kennforge.CheckClone(ctx, env.runner(), home, repo.Kind, repo.Host, repo.Slug)
	if err != nil {
		return "could not check the kenn-forge clone: " + oneLine(err)
	}
	return msg
}

// permissionModeOf is the permission_mode of a profile of cfg; an unknown profile is "" (auto).
func permissionModeOf(cfg hostconfig.Dispatch) func(profile string) string {
	return func(profile string) string { return cfg.Profiles[profile].PermissionMode }
}

// modelOf is the model and effort of a profile of cfg; an unknown profile has neither.
func modelOf(cfg hostconfig.Dispatch) func(profile string) (model, effort string) {
	return func(profile string) (string, string) {
		p := cfg.Profiles[profile]
		return p.Model, p.Effort
	}
}
