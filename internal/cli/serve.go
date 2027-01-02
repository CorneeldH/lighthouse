package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/brakefaults"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/nodeserve"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/server"
	"github.com/CorneeldH/lighthouse/internal/store"
	telemetryreport "github.com/CorneeldH/lighthouse/internal/telemetry/report"
	"github.com/CorneeldH/lighthouse/internal/usage"
	"github.com/CorneeldH/lighthouse/internal/web"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const (
	defaultAddr     = "127.0.0.1:8127"
	shutdownTimeout = 10 * time.Second
	// sharedForgeCalls is how many forge calls serve, or one read command, has in flight over all
	// repos together.
	sharedForgeCalls = 16
	// serveCallTimeout is the time of one forge call of serve, its body included; waiting for a
	// slot does not count.
	serveCallTimeout = 10 * time.Second
	// readCallTimeout is the time of one forge call of a read command (priorities, inbox,
	// questions, returned): the 30 s of the plain client the tick keeps.
	readCallTimeout = 30 * time.Second
)

func newServeCommand() *cobra.Command {
	var addr, dbPath, repo, forgeURL string
	var overviewInterval time.Duration
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, "it runs the server, whose endpoints serve the JSON"),
		Example:     "  lighthouse serve --addr 127.0.0.1:8127",
		Use:         "serve",
		Short:       "Run the lighthouse server",
		Long: "Run the lighthouse server: the API and the web UI on one address. SIGINT and SIGTERM\n" +
			"stop it cleanly; only one server runs per database.\n\n" +
			"Exit: 0 stopped by SIGINT or SIGTERM | 1 wrong usage or failure | 2 unknown flag or argument count.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if overviewInterval <= 0 {
				return fmt.Errorf("--overview-interval must be positive, got %s", overviewInterval)
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			served, err := servedReposWith(hostconfig.Path(), repo, serveOpener(os.Getenv, forgeURL), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			cfg, err := hostconfig.LoadDispatch(hostconfig.Path())
			if err != nil {
				return err
			}
			meta := runsMetaOf(cfg)
			node, err := nodeRoutes(hostconfig.Path(), cfg, os.Getenv)
			if err != nil {
				return err
			}
			hub := loadHub(cmd.ErrOrStderr())
			roots := repoRoots(cfg.Repos, repo)
			return serve(ctx, addr, dbPath, served, meta, brakeSettings{threshold: cfg.FaultAlertAfter, names: nodeNames(cfg)}, node, newLevelReader(cfg, repo), hub, roots, directionReader(cfg.Repos, repo), overviewInterval, server.PrioritiesInterval, cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVar(&addr, "addr", defaultAddr, "address to listen on")
	cmd.Flags().StringVar(&dbPath, "db", "", "path of the SQLite database (default: the lighthouse data directory)")
	cmd.Flags().StringVar(&repo, "repo", os.Getenv("LIGHTHOUSE_FORGE_REPO"),
		"GitHub repository to read questions and returned issues from, as owner/name (default: $LIGHTHOUSE_FORGE_REPO); the token comes from GH_TOKEN or GITHUB_TOKEN; ignored when host.toml has [dispatch] repos")
	cmd.Flags().StringVar(&forgeURL, "forge-url", envOr("LIGHTHOUSE_FORGE_URL", ""),
		"GitHub API base URL for GitHub repos only (default: $LIGHTHOUSE_FORGE_URL, else https://api.github.com); GitLab repos use their [forge] host, and the GitHub token is sent only to this URL")
	// Hidden: only the e2e tests shorten it, so Refresh shows a forge change within a second.
	cmd.Flags().DurationVar(&overviewInterval, "overview-interval", server.RefreshInterval,
		"time from the start of one forge overview build to the next")
	_ = cmd.Flags().MarkHidden("overview-interval")
	return usageExit(cmd)
}

// loadHub reads [hub] of host.toml; a table that does not load is one line on errOut and the hub
// routes stay off.
func loadHub(errOut io.Writer) hostconfig.Hub {
	hub, err := hostconfig.LoadHub(hostconfig.Path())
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: hub routes off: %s\n", oneLine(err))
		return hostconfig.Hub{}
	}
	return hub
}

// uiLogLine is the warning for an embedded UI that does not match web/ of this build; empty
// for every other status.
func uiLogLine(i web.Info) string {
	if i.Status != web.StatusStale {
		return ""
	}
	return fmt.Sprintf("lighthouse: waarschuwing: de ingebouwde UI hoort niet bij web/ van deze build (UI-commit %s); bouw opnieuw, zie docs/install.md", shortCommit(i.Commit))
}

// shortCommit is the first 7 characters of a commit hash.
func shortCommit(c string) string {
	return c[:min(len(c), 7)]
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// forgeRepos returns the repos serve shows the forge of, and the slugs whose runs /api/runs
// shows. With [dispatch] repos in the host.toml at hostToml, the sources are those that load
// and open, in that order, each narrowed to the issues in Controller when its board has that
// option; slugs holds every repo that loads, also one without a token, each slug once. repo is
// then ignored, with one line on errOut when it is not among them. Without [dispatch] repos,
// repo alone as a GitHub repo without a filter, as in M1, and nothing without repo. A host.toml
// that does not load is an error; a served repo that does not load, has a duplicate slug or
// has no forge (no token, an Open error) gets one line on errOut and is skipped.
func forgeRepos(hostToml, repo, forgeURL string, getenv func(string) string, errOut io.Writer) (sources []overview.RepoSource, slugs []string, err error) {
	served, err := forgeReposFallback(hostToml, repo, forgeURL, getenv, nil, errOut)
	return served.sources, served.slugs, err
}

// forgeReposFallback is forgeRepos with a token fallback (nil is none) for a repo whose token the
// environment does not hold, for the read commands: their forges share one gate of
// sharedForgeCalls and give each call readCallTimeout. The commands skip a repo that does not
// open; its line is on errOut and it is in unopenable, for the sources of --json.
func forgeReposFallback(hostToml, repo, forgeURL string, getenv func(string) string, fallback func(ctx context.Context, kind, host string) string, errOut io.Writer) (serveForge, error) {
	o := gatedOpener(getenv, forgeURL, readCallTimeout)
	o.tokenFallback = fallback
	return servedReposWith(hostToml, repo, o, errOut)
}

// serveForge is what serve, or a read command, reads of the forge: the repos that open, the ones
// that do not (with their reason), the slugs whose runs /api/runs shows, and the forge calls of a
// repo so far.
type serveForge struct {
	sources    []overview.RepoSource
	unopenable []server.Unopenable
	slugs      []string
	calls      func(slug string) int64 // nil counts nothing
	// actors are the repos of [dispatch] that open, which the inbox actions act on.
	actors []inboxActor
}

// serveOpener is the opener of serve: one gate of sharedForgeCalls for all repos,
// serveCallTimeout per call, and a token login asked again after a failure, so one failed GET
// /user at the role check of the start does not fail every later write.
func serveOpener(getenv func(string) string, forgeURL string) *forgeOpener {
	o := gatedOpener(getenv, forgeURL, serveCallTimeout)
	o.retryLogin = true
	return o
}

// gatedOpener is an opener whose forges share one gate of sharedForgeCalls and give each call
// callTimeout.
func gatedOpener(getenv func(string) string, forgeURL string, callTimeout time.Duration) *forgeOpener {
	o := newForgeOpener(getenv, forgeURL)
	o.gate, o.callTimeout = forge.NewGate(sharedForgeCalls), callTimeout
	return o
}

// servedReposWith is forgeReposWith with the calls of the gate of o (gatedOpener).
func servedReposWith(hostToml, repo string, o *forgeOpener, errOut io.Writer) (serveForge, error) {
	served, err := openServed(hostToml, repo, o, errOut)
	served.calls = o.gate.Calls
	return served, err
}

// newTrusted is the NewTrusted of one overview source: every Build gets a fresh Trust, which is
// not safe for concurrent use and keeps the role of a login for as long as it lives.
func newTrusted(f forge.Forge, allowed []string) func() overview.Trusted {
	return func() overview.Trusted { return dispatch.NewTrust(f, allowed).Trusted }
}

// forgeReposWith is forgeRepos with the opener given, so a test can point the GitLab repos at
// a fake through gitlabURL. The GitHub URL is o.githubURL, for GitHub repos only; production
// leaves gitlabURL empty. It also returns each repo that does not open, at its place in the
// configuration, with the reason of its line on errOut; its Slug is the configured path when the
// repo did not load (the slug is then unknown or a duplicate).
func forgeReposWith(hostToml, repo string, o *forgeOpener, errOut io.Writer) (sources []overview.RepoSource, unopenable []server.Unopenable, slugs []string, err error) {
	served, err := openServed(hostToml, repo, o, errOut)
	return served.sources, served.unopenable, served.slugs, err
}

// openServed is forgeReposWith with the inbox actor of every repo of [dispatch] that opens. The
// repo of --repo without [dispatch] repos has no lighthouse.toml, so no actor.
func openServed(hostToml, repo string, o *forgeOpener, errOut io.Writer) (serveForge, error) {
	var sources []overview.RepoSource
	var unopenable []server.Unopenable
	var slugs []string
	var actors []inboxActor
	cfg, err := hostconfig.LoadDispatch(hostToml)
	if err != nil {
		return serveForge{}, err
	}
	// No ctx of a request reaches the opener: the token login (rf.who) of the inbox actions takes none.
	ctx := context.Background()
	skip := func(slug, path string, err error) {
		_, _ = fmt.Fprintf(errOut, "lighthouse: skip %s: %s\n", path, oneLine(err))
		unopenable = append(unopenable, server.Unopenable{Slug: slug, Reason: oneLine(err), Pos: len(sources) + len(unopenable)})
	}
	if len(cfg.Repos) == 0 {
		if repo == "" {
			return serveForge{}, nil
		}
		rf, err := o.forRepo(ctx, repoconfig.Repo{Slug: repo, Kind: "github"})
		if err != nil {
			skip(repo, repo, err)
			return serveForge{unopenable: unopenable, slugs: []string{repo}}, nil
		}
		return serveForge{sources: []overview.RepoSource{{Slug: repo, Src: rf.Forge, Labels: repoconfig.DefaultLabels(),
			NewTrusted: newTrusted(rf.Forge, cfg.AnswerPermissions)}}, slugs: []string{repo}}, nil
	}
	for _, l := range repoconfig.LoadAll(cfg.Repos) {
		path, r := l.Path, l.Repo
		if r.Slug != "" && !slices.Contains(slugs, r.Slug) {
			slugs = append(slugs, r.Slug)
		}
		if l.Err != nil {
			skip(path, path, l.Err)
			continue
		}
		rf, err := o.forRepo(ctx, r)
		if err != nil {
			skip(r.Slug, path, err)
			continue
		}
		sources = append(sources, dispatchSource(r, rf, cfg.AnswerPermissions, path, errOut))
		actors = append(actors, newInboxActor(r, rf, cfg.AnswerPermissions))
	}
	if repo != "" && !slices.Contains(slugs, repo) {
		_, _ = fmt.Fprintf(errOut, "lighthouse: --repo %s ignored: serving the repos of [dispatch]\n", repo)
	}
	return serveForge{sources: sources, unopenable: unopenable, slugs: slugs, actors: actors}, nil
}

// dispatchSource is the overview source of repo r of [dispatch] at path, narrowed to the issues
// in Controller when its board has that option; a board without it gets one line on errOut.
func dispatchSource(r repoconfig.Repo, rf repoForge, allowed []string, path string, errOut io.Writer) overview.RepoSource {
	src := overview.RepoSource{Slug: r.Slug, Src: rf.Forge, Labels: r.Labels, Board: r.Board != nil || r.LabelStatus(),
		NewTrusted: newTrusted(rf.Forge, allowed),
		Controller: r.LabelStatus() || r.Board != nil && r.Board.StatusOptions["Controller"] != ""}
	if src.Board && !src.Controller {
		_, _ = fmt.Fprintf(errOut, "lighthouse: %s: missing forge.board.status_options.Controller: overview shows every open issue\n", path)
	}
	return src
}

// nodeRoutes returns the node-API handler when the host.toml at hostToml has [node], and nil
// without it. It fails when the forge token of [dispatch.forge] is missing or empty, so a node
// never starts serving routes it cannot answer. The state dir is where the tick keeps its own,
// and the profiles are the names of [dispatch.profiles] on this node.
func nodeRoutes(hostToml string, cfg hostconfig.Dispatch, getenv func(string) string) (http.Handler, error) {
	n, present, err := hostconfig.LoadNode(hostToml)
	if err != nil || !present {
		return nil, err
	}
	if err := hostconfig.ValidateNodeForge(cfg); err != nil {
		return nil, err
	}
	stateDir, err := tickEnv{Getenv: getenv}.stateDir()
	if err != nil {
		return nil, err
	}
	profiles := make(map[string]bool, len(cfg.Profiles))
	modes := make(map[string]string, len(cfg.Profiles))
	for name, p := range cfg.Profiles {
		profiles[name] = true
		modes[name] = p.PermissionMode
	}
	return nodeserve.New(nodeserve.Deps{
		StateDir:        stateDir,
		TokenFile:       n.TokenFile,
		Forge:           cfg.Forge,
		Profiles:        profiles,
		PermissionModes: modes,
		TranscriptURL:   cfg.TranscriptURL,
	}), nil
}

// serve opens the store, listens on addr and serves until ctx is done, then shuts down
// within shutdownTimeout. An empty dbPath means the default path. The repos of rs feed the forge
// endpoints through one RepoCache (interval and prioInterval its build intervals), and its slugs
// pick the rows of the tick state that /api/runs shows. node, when not nil, is the
// node-API under /api/node/. directions, when not nil, serves GET /api/direction. levels, when not nil, serves the level endpoints. brake is read at startup: a changed fault_alert_after needs a restart.
func serve(ctx context.Context, addr, dbPath string, rs serveForge, meta server.RunsMeta, brake brakeSettings, node http.Handler, levels server.LevelReader, hub hostconfig.Hub, roots map[string]string,
	directions server.DirectionReader, interval, prioInterval time.Duration, errOut io.Writer) error {
	if dbPath == "" {
		p, err := store.DefaultPath()
		if err != nil {
			return err
		}
		dbPath = p
	}
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		return err
	}
	if lr, ok := levels.(*levelReader); ok {
		lr.withHub(hub, st.DB)
	}
	// The telemetry endpoints read on their own read-only connection; without it they are left out.
	var telemetryReader server.TelemetryReader
	ro, err := store.OpenReadOnlyLive(ctx, dbPath)
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: telemetry endpoints off: %s\n", oneLine(err))
	} else {
		telemetryReader = telemetryreport.NewReader(ro.DB, time.Now)
	}
	closeStores := func() error {
		if ro != nil {
			_ = ro.Close()
		}
		return st.Close()
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		_ = closeStores()
		return err
	}
	_, _ = fmt.Fprintf(errOut, "lighthouse: listening on %s\n", ln.Addr())
	ui := web.Inspect()
	if line := uiLogLine(ui); line != "" {
		_, _ = fmt.Fprintln(errOut, line)
	}

	rep := usage.DefaultReporter()
	refreshCtx, cancelRefresh := context.WithCancel(ctx)
	defer cancelRefresh()
	cacheOpts := cacheOptions(interval, prioInterval, rs.calls, errOut)
	cacheOpts.DB = st.DB // the contradiction rules read the open runs from it
	cache := server.NewRepoCache(rs.sources, rs.unopenable, cacheOpts)
	cacheStopped := make(chan struct{})
	go func() {
		defer close(cacheStopped)
		cache.Run(refreshCtx)
	}()
	_, prioForges := prioritySources(rs.sources)
	settingsAPI, settingsStopped := startSettings(refreshCtx, levels, prioForges, errOut)
	slugs := rs.slugs
	// The judgments end with the refreshers, so a serve error never waits on a running one.
	backlog := newBacklogServe(refreshCtx, st.DB, cache, rs.sources, roots, errOut)
	acts := newInboxActs(rs.actors, runStateIn(st.DB))
	// The role is checked once at the start, in the background so the forge never holds up the
	// first page; every write checks it again.
	role := newRoleCheck()
	roleChecked := make(chan struct{})
	go func() {
		defer close(roleChecked)
		role.run(refreshCtx, acts)
	}()
	srv := &http.Server{Handler: server.New(web.FS(), server.Deps{
		UI:             ui,
		Report:         rep.Report,
		Forge:          rs.sources,
		Overview:       cache.Strict,
		Cache:          cache,
		PriorityForges: prioForges,
		Leftovers: func(ctx context.Context) ([]workplace.Leftover, error) {
			return workplace.Leftovers(ctx, st.DB)
		},
		RunsMeta:  meta,
		Node:      node,
		Levels:    levels,
		Telemetry: telemetryReader,
		Direction: directions,
		HubIngest: hubIngestHandler(st.DB, hub, errOut),
		HubLevel:  hubLevelFunc(st.DB, hub, roots),
		Settings:  settingsAPI,
		Runs: func(ctx context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error) {
			return dispatch.LoadView(ctx, st.DB, slugs)
		},
		ScheduledFailures: func(ctx context.Context) ([]runs.Failure, error) {
			return runs.Unseen(ctx, st.DB, nonNil(slugs))
		},
		MarkScheduledSeen: func(ctx context.Context, repo, schedule, through string) ([]runs.Failure, error) {
			return markScheduledSeen(ctx, st.DB, nonNil(slugs), repo, schedule, through)
		},
		BrakeFaults: func(ctx context.Context) ([]brakefaults.Fault, error) {
			return brake.visible(ctx, st.DB, time.Now())
		},
		MarkBrakeFault: func(ctx context.Context, id int64) ([]brakefaults.Fault, error) {
			return brake.markSeen(ctx, st.DB, id, time.Now())
		},
		AnswerInbox: acts.answer,
		DoneInbox:   acts.done,
		AnswerRole:  role.get,
		// The suggestions read the cached planning, never the forge.
		BacklogSuggestions: backlog.suggestions,
		BacklogJudge:       backlog.judge,
	}), ReadHeaderTimeout: 10 * time.Second}
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	var runErr error
	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutCtx); errors.Is(err, context.DeadlineExceeded) {
			_ = srv.Close()
		}
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			runErr = err
		}
	}
	// The refreshers stop before the store closes, also when serve ended on a serve error.
	cancelRefresh()
	<-cacheStopped
	<-roleChecked
	settingsStopped()
	// A running judgment releases its slot before the store closes.
	backlog.wait()
	if err := closeStores(); err != nil && runErr == nil {
		runErr = err
	}
	return runErr
}

// cacheOptions are the RepoCache timings of serve: interval and prioInterval between builds,
// each retry no longer than its interval, and one line on errOut per finished build.
func cacheOptions(interval, prioInterval time.Duration, calls func(string) int64, errOut io.Writer) server.RepoCacheOptions {
	return server.RepoCacheOptions{
		RefreshInterval:    interval,
		RefreshRetry:       min(server.RefreshRetry, interval),
		PrioritiesInterval: prioInterval,
		// A failed planning read costs API points, so it retries at PrioritiesRetry, not RefreshRetry.
		PrioritiesRetry: min(server.PrioritiesRetry, prioInterval),
		Log:             func(line string) { _, _ = fmt.Fprintln(errOut, line) },
		Calls:           calls,
	}
}

// prioritySources maps the overview sources to the prioritisation sources and to the forge of
// each slug, which the rank endpoint writes through.
func prioritySources(repos []overview.RepoSource) ([]priorities.Source, map[string]forge.Forge) {
	srcs := make([]priorities.Source, 0, len(repos))
	forges := make(map[string]forge.Forge, len(repos))
	for _, r := range repos {
		srcs = append(srcs, priorities.Source{Slug: r.Slug, Src: r.Src, Labels: r.Labels})
		forges[r.Slug] = r.Src
	}
	return srcs, forges
}

// buildPriorities builds the prioritisation lists once, fresh from the forge: without sources
// forge.ErrNotConfigured, otherwise overview.BuildAll and then priorities.Build. It has no cache.
func buildPriorities(ctx context.Context, repos []overview.RepoSource) ([]priorities.Repo, error) {
	srcs, _ := prioritySources(repos)
	if len(srcs) == 0 {
		return nil, forge.ErrNotConfigured
	}
	ov, err := overview.BuildAll(ctx, repos)
	if err != nil {
		return nil, err
	}
	return priorities.Build(ctx, srcs, ov)
}

// nonNil returns slugs, nil as an empty list: serve without served repos shows no repo, where
// runs.Unseen takes nil as every repo.
func nonNil(slugs []string) []string {
	if slugs == nil {
		return []string{}
	}
	return slugs
}

// markScheduledSeen marks the failures of schedule in repo through the ended_at through as seen
// and returns the unseen failures of slugs. A repo outside slugs is server.ErrUnknownRepo and a
// through that is not RFC 3339 runs.ErrNotAFailure; neither writes.
func markScheduledSeen(ctx context.Context, db *sql.DB, slugs []string, repo, schedule, through string) ([]runs.Failure, error) {
	if !slices.Contains(slugs, repo) {
		return nil, fmt.Errorf("%w: %s", server.ErrUnknownRepo, repo)
	}
	at, err := time.Parse(time.RFC3339, through)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", runs.ErrNotAFailure, err)
	}
	if err := runs.MarkSeen(ctx, db, repo, schedule, at, time.Now()); err != nil {
		return nil, err
	}
	return runs.Unseen(ctx, db, slugs)
}

// brakeSettings is what the brake fault endpoints need from host.toml, read once at startup.
type brakeSettings struct {
	threshold time.Duration     // [dispatch] fault_alert_after
	names     map[string]string // node id to node name
}

func (b brakeSettings) visible(ctx context.Context, db *sql.DB, now time.Time) ([]brakefaults.Fault, error) {
	return brakefaults.Visible(ctx, db, b.threshold, b.names, now)
}

// markSeen marks fault id seen and returns the faults still visible; a refused mark writes nothing.
func (b brakeSettings) markSeen(ctx context.Context, db *sql.DB, id int64, now time.Time) ([]brakefaults.Fault, error) {
	if err := brakefaults.MarkSeen(ctx, db, id, now); err != nil {
		return nil, err
	}
	return b.visible(ctx, db, now)
}
