package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/datadir"
	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
	"github.com/CorneeldH/lighthouse/internal/telemetry/transcript"
	"github.com/CorneeldH/lighthouse/internal/transcripts"
	"github.com/CorneeldH/lighthouse/internal/worktreeroot"
)

// collectEnv is what `lighthouse telemetry collect` takes from its surroundings, so a test can
// replace it.
type collectEnv struct {
	Getenv func(string) string
	// HostToml is the host config whose served repos trace review records; "" is none.
	HostToml string
	Now      func() time.Time
	// AfterMeasure, when set, runs after the size of a transcript is measured and before it is
	// read: the moment a growing file is cut off.
	AfterMeasure func()
	// HubTimeout caps the send to the hub at the end of the pass; 0 is hubSendTimeout.
	HubTimeout time.Duration
	// HomeLookups are where the send looks for the home directory after HOME; nil is the defaults.
	HomeLookups []func() (string, error)
}

func defaultCollectEnv() collectEnv {
	return collectEnv{Getenv: os.Getenv, HostToml: hostconfig.Path(), Now: time.Now}
}

// collectOpts are the switches of one collection.
type collectOpts struct {
	RepoDir, DB       string
	SinceLast, DryRun bool
}

// collectSummary is what runCollect did: Lines is the report, one line per transcript, and
// Failed counts the transcripts whose processing went wrong.
type collectSummary struct {
	Lines  []string
	Found  int
	Failed int
	// Scores counts the score records the agentsview pass wrote.
	Scores int
}

func newTelemetryCommand(env collectEnv) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "telemetry",
		Short: "Collect telemetry into lighthouse.db and read its reports",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newTelemetryCollectCommand(env))
	cmd.AddCommand(newTelemetryReadCommands(defaultTelemetryReadEnv())...)
	cmd.AddCommand(newTelemetryClocksCommand(defaultTrajectoryEnv()))
	cmd.AddCommand(newTelemetryScopeCommand(defaultScopeEnv()))
	cmd.AddCommand(newTelemetryMutationCommand(defaultMutationEnv()))
	cmd.AddCommand(newTelemetryRecoveryCommand(defaultMeasureRecoveryEnv()))
	return usageSelf(cmd)
}

// newTelemetryCollectCommand is `lighthouse telemetry collect [--repo-dir <path>] [--db <path>] [--since-last] [--dry-run]`.
func newTelemetryCollectCommand(env collectEnv) *cobra.Command {
	var opts collectOpts
	cmd := &cobra.Command{
		Example:     "  lighthouse telemetry collect --since-last\n  lighthouse telemetry collect --repo-dir . --dry-run",
		Annotations: agentNotes(annJSON, "it writes to lighthouse.db and prints one line per transcript it skipped"),
		Use:         "collect [--repo-dir <path>] [--db <path>] [--since-last] [--dry-run]",
		Short:       "Collect the Claude Code transcripts of a repo into lighthouse.db",
		Long: "Find the transcripts under ~/.claude/projects that belong to the repo (its directory, its\n" +
			"worktree root, its git worktrees, or any directory whose path holds <owner>/<repo>) and\n" +
			"write the setup and the token usage of each, in one transaction per transcript. The\n" +
			"subagent transcripts of a session belong to its main transcript. A transcript that is\n" +
			"left alone gets one line: skip <path>: <reason>.\n\n" +
			"The usage of a Claude Code transcript is also written per skill, as coconut-audit shows\n" +
			"it. A pass without --since-last fills that for the transcripts read before.\n\n" +
			"With [agentsview] in host.toml the Codex and OpenCode sessions of the repo are read from\n" +
			"agentsview too, without a trajectory; a child session counts in its root. The pass ends with\n" +
			"one line agentsview: <state> and stores that state; agentsview is never a reason to fail.\n\n" +
			"With [telemetry] otel_dir in host.toml the OTLP/JSON files in that directory (Claude Code and\n" +
			"Codex logs) are read as well, from where the previous pass stopped; the pass ends with one\n" +
			"line otel: <state>. Without otel_dir nothing is read and no line is printed.\n\n" +
			"--since-last leaves a transcript that did not change since the last pass. --dry-run opens\n" +
			"the database read-only without migrating it, writes nothing (no sidecar either) and\n" +
			"prints what it would do; a database that does not exist is reported.\n\n" +
			"The pass also moves the gate runs the hooks logged for the repo into the database; when that\n" +
			"fails it is one line gate-runs: <reason> and never changes the exit code.\n\n" +
			"With [hub] url in host.toml the pass ends with lighthouse hub send, except with --dry-run;\n" +
			"a failed send is one line and never changes the exit code.\n\n" +
			"Exit: 0 collected, also when transcripts were skipped | 1 a processing, config, git or\n" +
			"database error, also a pass that failed in part | 2 wrong usage.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageErr(fmt.Errorf("%s: takes no arguments, got %d", cmd.CommandPath(), len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			sum, err := runCollect(cmd.Context(), env, opts)
			if len(sum.Lines) > 0 {
				_, _ = io.WriteString(cmd.OutOrStdout(), strings.Join(sum.Lines, "\n")+"\n")
			}
			if err != nil {
				return &exitError{code: 1, err: err}
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&opts.RepoDir, "repo-dir", ".", "the checkout of the repo to collect for")
	cmd.Flags().StringVar(&opts.DB, "db", "", "the database; default the lighthouse.db of the state directory")
	cmd.Flags().BoolVar(&opts.SinceLast, "since-last", false, "leave a transcript that did not change since the last pass")
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "write nothing; read the database read-only and print what would happen")
	return cmd
}

// runCollect is the whole collection, apart from cobra: tick calls it too. The summary is filled
// as far as the pass came, also when the error is not nil.
func runCollect(ctx context.Context, env collectEnv, opts collectOpts) (collectSummary, error) {
	var sum collectSummary
	repoDir, err := filepath.Abs(opts.RepoDir)
	if err != nil {
		return sum, err
	}
	repo, err := repoconfig.Load(repoDir)
	if err != nil {
		return sum, err
	}
	plansDir, roots, err := collectRoots(ctx, repoDir)
	if err != nil {
		return sum, err
	}

	home := env.Getenv("HOME")
	if !filepath.IsAbs(home) {
		return sum, errors.New("HOME is not an absolute path: no place to find the transcripts")
	}
	found, err := transcripts.Find(filepath.Join(home, ".claude", "projects"), roots, strings.Split(repo.Slug, "/"), transcripts.Options{})
	if err != nil {
		return sum, err
	}
	sum.Found = len(found)

	stateDir, err := collect.StateDir(env.Getenv)
	if err != nil {
		return sum, err
	}
	st, done, err := openCollectStore(ctx, opts, found, &sum)
	if err != nil {
		return sum, err
	}
	if done {
		return sum, nil
	}
	defer func() { _ = st.Close() }()
	if !opts.DryRun {
		sum.addLine(foldGateRuns(ctx, st, repoDir))
	}

	procOpt := collect.Options{
		Repo: repo.Slug, DefaultBranch: repo.DefaultBranch, PlansDir: plansDir, RepoDir: repoDir,
		StateDir: stateDir, Now: env.Now, SinceLast: opts.SinceLast, DryRun: opts.DryRun,
	}
	procOpt.Reviews, procOpt.Controller = collectDeployment(env.Getenv, env.HostToml, repo)
	for _, f := range found {
		out, err := collectOne(ctx, env, st, f, procOpt)
		sum.record(f, out, err, opts.DryRun)
	}
	collectOtel(ctx, env, st, repo, procOpt, &sum)
	status, client := collectAgentsview(ctx, env, st, repo, roots, procOpt, &sum)
	compareClaude(ctx, env, client, status, st, repo, found, procOpt, &sum)
	if !opts.DryRun {
		if err := repriceUsage(ctx, st, &sum); err != nil {
			return sum, err
		}
	}
	sum.addLine(sendToHub(ctx, env, st, opts, repoDir))
	if sum.Failed > 0 {
		return sum, fmt.Errorf("%d of %d transcripts failed", sum.Failed, sum.Found)
	}
	return sum, nil
}

// collectRoots reads lighthouse.toml of repoDir and gives the plans directory and the directories
// whose transcripts belong to the repo: the checkout, its worktree root and its git worktrees.
func collectRoots(ctx context.Context, repoDir string) (plansDir string, roots []string, err error) {
	cfg, err := config.Load(filepath.Join(repoDir, "lighthouse.toml"))
	if err != nil {
		return "", nil, err
	}
	plansDir, err = configValue(cfg, "paths.plans")
	if err != nil {
		return "", nil, err
	}
	wtValue, err := configValue(cfg, "worktree.root")
	if err != nil {
		return "", nil, err
	}
	main := repoDir
	if m, err := worktreeroot.MainCheckout(repoDir); err == nil {
		main = m
	}
	roots = []string{repoDir}
	// worktree.root is a discovery root only when it lies inside the main checkout (the
	// repo-local default). An absolute root outside it may be shared by several repos, so
	// everything below it would pull their sessions in; the git worktrees and the slug rule find
	// this repo's worktrees there.
	if wr := worktreeroot.Resolve(main, wtValue); wr == main || worktreeroot.Contains(main, wr) {
		roots = append(roots, wr)
	}
	wts, err := gitWorktrees(ctx, repoDir)
	if err != nil {
		return "", nil, err
	}
	return plansDir, append(roots, wts...), nil
}

// openCollectStore opens the database of the pass. A dry run opens it read-only and, when the
// database is missing or older than this lighthouse, reports what it found and says done: there is
// nothing to compare.
func openCollectStore(ctx context.Context, opts collectOpts, found []transcripts.Session, sum *collectSummary) (st *store.Store, done bool, err error) {
	dbPath := opts.DB
	if dbPath == "" {
		if dbPath, err = store.DefaultPath(); err != nil {
			return nil, false, err
		}
	}
	if !opts.DryRun {
		st, err = store.OpenShared(ctx, dbPath)
		return st, false, err
	}
	st, err = store.OpenReadOnly(ctx, dbPath)
	if errors.Is(err, fs.ErrNotExist) {
		sum.addf("database %s does not exist: nothing would be compared", dbPath)
		sum.addFound(found)
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	have, want, err := store.SchemaVersions(ctx, st.DB)
	if err != nil {
		_ = st.Close()
		return nil, false, err
	}
	if have < want {
		_ = st.Close()
		sum.addf("database %s is at schema %d, this lighthouse writes %d: --dry-run does not migrate", dbPath, have, want)
		sum.addFound(found)
		return nil, true, nil
	}
	return st, false, nil
}

// addFound lists the transcripts of a dry run that stops before it compares them.
func (s *collectSummary) addFound(found []transcripts.Session) {
	for _, f := range found {
		s.addf("found %s", f.Path)
	}
}

// record adds the line of one transcript: what collectOne did with it, or why it failed.
func (s *collectSummary) record(f transcripts.Session, out collect.Outcome, err error, dryRun bool) {
	switch {
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission):
		s.addf("skip %s: %v", f.Path, err)
	case err != nil:
		s.Failed++
		s.addf("fail %s: %v", f.Path, err)
	case out.Kind == "skipped":
		s.addf("skip %s: %s", f.Path, out.Reason)
	case dryRun:
		s.addf("would collect %s as %s", f.Path, out.Kind)
	default:
		s.addf("%s %s", out.Kind, f.Path)
	}
}

// repriceUsage prices a row from before its model had a price, whose transcript may be gone by now.
func repriceUsage(ctx context.Context, st *store.Store, sum *collectSummary) error {
	n, err := telemetry.RepriceUsage(ctx, st.DB)
	if err != nil {
		return err
	}
	switch {
	case n == 1:
		sum.addf("repriced 1 usage row")
	case n > 1:
		sum.addf("repriced %d usage rows", n)
	}
	return nil
}

// addLine adds line to the report, unless it is empty.
func (s *collectSummary) addLine(line string) {
	if line != "" {
		s.Lines = append(s.Lines, line)
	}
}

func (s *collectSummary) addf(format string, args ...any) {
	s.Lines = append(s.Lines, fmt.Sprintf(format, args...))
}

// configValue is the value of key for cfg, by the function `lighthouse config <key>` uses.
func configValue(cfg *config.Config, key string) (string, error) {
	v, err := config.Lookup(cfg, key)
	if err != nil {
		return "", err
	}
	lines, err := config.Lines(key, v)
	if err != nil {
		return "", err
	}
	if len(lines) != 1 {
		return "", fmt.Errorf("%s: want one value, got %d", key, len(lines))
	}
	return lines[0], nil
}

// gitWorktrees lists the worktree paths of the repo at dir, the main checkout included.
func gitWorktrees(ctx context.Context, dir string) ([]string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return nil, fmt.Errorf("git worktree list in %s: %w", dir, err)
	}
	var paths []string
	for _, ln := range strings.Split(string(out), "\n") {
		if p, ok := strings.CutPrefix(ln, "worktree "); ok {
			paths = append(paths, gitpath.Native(p))
		}
	}
	return paths, nil
}

// collectOne measures, reads and processes one session. The moment before the measuring is
// recorded_at; each file is read up to the size it had then, so lines that arrive later wait
// for the next pass.
func collectOne(ctx context.Context, env collectEnv, st *store.Store, s transcripts.Session, opt collect.Options) (collect.Outcome, error) {
	recorded := env.Now()
	type part struct {
		name, path string
		size       int64
	}
	var parts []part
	var mtime time.Time
	add := func(name, path string) error {
		fi, err := os.Stat(path)
		if err != nil {
			return err
		}
		parts = append(parts, part{name, path, fi.Size()})
		if fi.ModTime().After(mtime) {
			mtime = fi.ModTime()
		}
		return nil
	}
	if err := add(s.ID+".jsonl", s.Path); err != nil {
		return collect.Outcome{}, err
	}
	for _, sub := range s.Subs {
		if err := add(s.ID+"/subagents/"+filepath.Base(sub), sub); err != nil {
			return collect.Outcome{}, err
		}
	}
	if env.AfterMeasure != nil {
		env.AfterMeasure()
	}
	var files []transcript.File
	var opened []*os.File
	defer func() {
		for _, fh := range opened {
			_ = fh.Close()
		}
	}()
	for _, p := range parts {
		fh, err := os.Open(p.path)
		if err != nil {
			return collect.Outcome{}, err
		}
		opened = append(opened, fh)
		files = append(files, transcript.File{Name: p.name, R: io.LimitReader(fh, p.size)})
	}
	return collect.Process(ctx, st.DB, collect.Source{
		SessionID: s.ID, TranscriptPath: s.Path, Files: files, MTime: mtime, Recorded: recorded,
	}, opt)
}

// collectDeployment is what collect adds to the setup of a run: the review records of the data
// directory (traced over the served repos of hostToml, as review-index does) and the
// [controller] of the repo. An unresolvable data directory gives no records.
func collectDeployment(getenv func(string) string, hostToml string, repo repoconfig.Repo) ([]collect.Review, map[string]string) {
	var reviews []collect.Review
	if root := reviewDataDir(getenv); root != "" {
		reviews = collect.LoadReviews(root, servedRepos(hostToml))
	}
	c := repo.Controller
	if c == nil {
		return reviews, nil
	}
	return reviews, map[string]string{
		"profile": c.Profile, "spec_review": strconv.FormatBool(c.SpecReview),
		"plan_review": strconv.FormatBool(c.PlanReview), "at_round_limit": c.AtRoundLimit,
	}
}

// reviewDataDir is datadir.Dir, but its home fallback is getenv("HOME") instead of the home of
// the process, so an injected environment alone decides where records are read. It is "" when
// the environment names no data directory and no absolute HOME, or the directory is unusable.
func reviewDataDir(getenv func(string) string) string {
	env := getenv
	if getenv("LIGHTHOUSE_DATA") == "" && !filepath.IsAbs(getenv("XDG_DATA_HOME")) {
		home := getenv("HOME")
		if !filepath.IsAbs(home) {
			return ""
		}
		env = func(k string) string {
			if k == "XDG_DATA_HOME" {
				return filepath.Join(home, ".local", "share")
			}
			return getenv(k)
		}
	}
	dir, err := datadir.Dir(env)
	if err != nil {
		return ""
	}
	return dir
}
