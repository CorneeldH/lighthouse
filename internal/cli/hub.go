package cli

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/hubsync"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
	"github.com/CorneeldH/lighthouse/internal/version"
)

// hubNotSet is the line of a send without [hub] url.
const hubNotSet = "hub: niet ingesteld"

// newHubCommand is `lighthouse hub`: the work machine's side of the hub.
func newHubCommand(env collectEnv) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hub",
		Short: "Send this machine's telemetry and level log to the hub of [hub] in host.toml",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newHubSendCommand(env))
	return usageSelf(cmd)
}

// newHubSendCommand is `lighthouse hub send [--db <path>] [--repo-dir <path>]`.
func newHubSendCommand(env collectEnv) *cobra.Command {
	var dbPath, repoDir string
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON),
		Example:     "  lighthouse hub send --repo-dir .",
		Use:         "send [--db <path>] [--repo-dir <path>]",
		Short:       "Send what changed since the last send to the hub",
		Long: "Send the rows of lighthouse.db and the new level log lines of the repo that the hub has\n" +
			"not confirmed yet, to [hub] url of host.toml. telemetry collect ends with the same send.\n" +
			"Without [hub] url it prints one line and does nothing.\n\n" +
			"Exit: 0 sent, or nothing to send | 1 the hub refuses (status and detail), or a config,\n" +
			"network or database error | 2 wrong usage.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageErr(fmt.Errorf("%s: takes no arguments, got %d", cmd.CommandPath(), len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			line, err := runHubSend(cmd.Context(), env, dbPath, repoDir)
			if err != nil {
				return &exitError{code: 1, err: err}
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), line)
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&dbPath, "db", "", "the database; default the lighthouse.db of the state directory")
	cmd.Flags().StringVar(&repoDir, "repo-dir", ".", "the checkout whose level log is sent")
	return cmd
}

// runHubSend opens the database shared and sends; the line is what to print on success.
func runHubSend(ctx context.Context, env collectEnv, dbPath, repoDir string) (string, error) {
	hub, err := hostconfig.LoadHub(env.HostToml)
	if err != nil {
		return "", err
	}
	if hub.URL == "" {
		return hubNotSet, nil
	}
	def, err := store.DefaultPath()
	if err != nil {
		return "", err
	}
	dbPath = cmp.Or(dbPath, def)
	st, err := store.OpenShared(ctx, dbPath)
	if err != nil {
		return "", err
	}
	defer func() { _ = st.Close() }()
	res, err := sendHub(ctx, env, hub, st.DB, hubDBKey(dbPath, def), repoDir)
	if err != nil {
		return "", err
	}
	return sentLine(res), nil
}

// hubSendTimeout caps the send at the end of telemetry collect, so a hub that hangs never stalls
// a hook or a cron run.
const hubSendTimeout = 30 * time.Second

// sendToHub is the send at the end of telemetry collect: the one line for its report, "" when
// there is nothing to say (a dry run, no [hub] url, or a host.toml that does not parse at all).
// A failure is that line, never an error; the send gives up after env.HubTimeout.
func sendToHub(ctx context.Context, env collectEnv, st *store.Store, opts collectOpts, repoDir string) string {
	if opts.DryRun {
		return ""
	}
	hub, err := hostconfig.LoadHub(env.HostToml)
	if err != nil {
		return hubConfigNote(env.HostToml, err)
	}
	if hub.URL == "" {
		return ""
	}
	def, err := store.DefaultPath()
	if err != nil {
		return "hub: " + err.Error()
	}
	dbPath := cmp.Or(opts.DB, def)
	timeout := cmp.Or(env.HubTimeout, hubSendTimeout)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	res, err := sendHub(ctx, env, hub, st.DB, hubDBKey(dbPath, def), repoDir)
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Sprintf("hub: time-out na %s, de volgende keer gaat alles mee", timeout)
	case err != nil:
		return err.Error()
	}
	return sentLine(res)
}

// hubConfigNote is the line for a [hub] that does not load, "" when host.toml as a whole does not
// parse: that file is not this feature's to report, and the output stays as without [hub].
func hubConfigNote(path string, err error) string {
	var anyTOML map[string]any
	if _, perr := toml.DecodeFile(path, &anyTOML); perr != nil {
		return ""
	}
	return "hub: [hub] in host.toml is onbruikbaar: " + err.Error()
}

// sentLine is the one line of a Send that went through.
func sentLine(res hubsync.SendResult) string {
	switch {
	case res.Skipped:
		return "hub: overgeslagen, een andere verzending loopt"
	case res.Quarantined > 0:
		return fmt.Sprintf("hub: %d items en %d logregels gestuurd, %d in quarantaine", res.Items, res.Log, res.Quarantined)
	}
	return fmt.Sprintf("hub: %d items en %d logregels gestuurd", res.Items, res.Log)
}

// sendHub is the one send both `hub send` and collect run: the rows of db (cursor keyed by dbKey)
// and the logbook of repoDir, to hub. A refusal is an error of one line with status and detail.
func sendHub(ctx context.Context, env collectEnv, hub hostconfig.Hub, db *sql.DB, dbKey, repoDir string) (hubsync.SendResult, error) {
	repoDir, err := filepath.Abs(repoDir)
	if err != nil {
		return hubsync.SendResult{}, err
	}
	repo, err := repoconfig.Load(repoDir)
	if err != nil {
		return hubsync.SendResult{}, err
	}
	dir, err := hubStateDir(env.Getenv)
	if err != nil {
		return hubsync.SendResult{}, err
	}
	repos, err := hubLogRepos(ctx, repoDir, repo.Slug)
	if err != nil {
		return hubsync.SendResult{}, err
	}
	home := sendHome(env.Getenv, env.HomeLookups)
	if home == "" {
		return hubsync.SendResult{}, errHomeUnknown
	}
	state := hubsync.State{Dir: dir, DBKey: dbKey}
	res, err := hubsync.Send(ctx, hubsync.SendEnv{
		Hub: hub, DB: db, State: state, Repos: repos, Home: home, Version: version.String(),
		Roots: hubsync.PathRoots{DataDir: reviewDataDir(env.Getenv), RepoDir: repoDir},
	})
	if errors.Is(err, hubsync.ErrRefused) {
		return res, refusalError(state)
	}
	return res, err
}

// refusalError is the recorded refusal as one line.
func refusalError(state hubsync.State) error {
	r, found, err := state.Refused()
	if err != nil || !found {
		return errors.Join(hubsync.ErrRefused, err)
	}
	return fmt.Errorf("hub weigert: %d %s", r.Status, r.Detail)
}

// hubStateDir is the directory of hubsync.State: hub under the state directory.
func hubStateDir(getenv func(string) string) (string, error) {
	dir, err := collect.StateDir(getenv)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "hub"), nil
}

// errHomeUnknown is a send without a home directory: home paths would go out unscrubbed.
var errHomeUnknown = errors.New("hub: home-map onbekend, niet gestuurd")

// defaultHomeLookups are where sendHome looks after HOME: the process's home, then the user
// database.
var defaultHomeLookups = []func() (string, error){os.UserHomeDir, func() (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	return u.HomeDir, nil
}}

// sendHome is the home directory scrubbed from log lines: an absolute HOME of the environment,
// else the first absolute answer of lookups (nil is defaultHomeLookups), else "".
func sendHome(getenv func(string) string, lookups []func() (string, error)) string {
	if home := getenv("HOME"); filepath.IsAbs(home) {
		return home
	}
	if lookups == nil {
		lookups = defaultHomeLookups
	}
	for _, look := range lookups {
		if home, err := look(); err == nil && filepath.IsAbs(home) {
			return home
		}
	}
	return ""
}

// hubLogRepos are repoDir and its git worktrees under slug, one per logbook file: every worktree
// shares the logbook of its main checkout.
func hubLogRepos(ctx context.Context, repoDir, slug string) ([]hubsync.LogRepo, error) {
	wts, err := gitWorktrees(ctx, repoDir)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var repos []hubsync.LogRepo
	for _, root := range append([]string{repoDir}, wts...) {
		key, err := levellog.FileKey(root)
		if err != nil {
			return nil, err
		}
		if !seen[key] {
			seen[key] = true
			repos = append(repos, hubsync.LogRepo{Root: root, Slug: slug})
		}
	}
	return repos, nil
}

// hubDBKey keys the rows cursor to the database at path: empty for the default database, else
// the first 16 hex characters of the sha256 of its absolute path.
func hubDBKey(path, defaultPath string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if def, err := filepath.Abs(defaultPath); err == nil && def == abs {
		return ""
	}
	sum := sha256.Sum256([]byte(abs))
	return hex.EncodeToString(sum[:])[:16]
}
