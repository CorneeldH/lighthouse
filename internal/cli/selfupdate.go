package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/selfupdate"
	"github.com/CorneeldH/lighthouse/internal/version"
)

// selfUpdateTimeout bounds the whole update: the HTTP client in selfupdate has no timeout of its own.
const selfUpdateTimeout = 5 * time.Minute

// selfupdateRun is replaceable so tests can observe the options the command passes.
var selfupdateRun = selfupdate.Run

func newChannelCommand() *cobra.Command {
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, "it prints one word, release or dev, that a script reads as is"),
		Example:     "  lighthouse channel",
		Use:         "channel",
		Short:       "Print the stored self-update channel (release or dev)",
		Long: "Print the stored self-update channel, release or dev.\n\n" +
			"Exit: 0 ok | 1 failure | 2 wrong usage (an unknown flag or argument count).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path := selfupdate.ChannelPath()
			if path == "" {
				return errors.New("channel: no home directory")
			}
			c, err := selfupdate.ReadChannel(path)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), c)
			return nil
		},
	}
	return usageExit(cmd)
}

func newSelfUpdateCommand() *cobra.Command {
	var unit, channel string
	var checkRepos bool
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, "it replaces the binary and prints one line per step"),
		Example:     "  lighthouse self-update --channel release",
		Use:         "self-update",
		Short:       "Replace this binary with the latest release, after verifying its checksum",
		Long: "Replace this binary with the latest release of the channel, after verifying its checksum.\n" +
			"After a replace it reports each repository of [dispatch] repos that the new binary cannot load.\n\n" +
			"Exit: 0 replaced, or already current | 1 failure (no channel, download, checksum or restart) | 2 wrong usage (an unknown flag or argument count).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if checkRepos {
				return checkDispatchRepos(cmd.OutOrStdout())
			}
			return replaceBinary(cmd, channel, unit)
		},
	}
	cmd.Flags().BoolVar(&checkRepos, "check-repos", false, "only report the repos of [dispatch] repos that do not load")
	_ = cmd.Flags().MarkHidden("check-repos")
	cmd.Flags().StringVar(&channel, "channel", "", "channel to follow and store: release or dev (not given: the stored one)")
	cmd.Flags().StringVar(&unit, "restart", "", "systemd user unit to try-restart after a replace (empty: no restart)")
	return usageExit(cmd)
}

// resolveSelfUpdateChannel is the channel to follow: --channel is parsed and stored, else the stored one is read.
func resolveSelfUpdateChannel(cmd *cobra.Command, channel string) (selfupdate.Channel, error) {
	chPath := selfupdate.ChannelPath()
	if !cmd.Flags().Changed("channel") {
		if chPath == "" {
			return "", errors.New("self-update: no home directory to read the channel from")
		}
		return selfupdate.ReadChannel(chPath)
	}
	ch, err := selfupdate.ParseChannel(channel)
	if err != nil {
		return "", err
	}
	if chPath == "" {
		return "", errors.New("--channel: no home directory to store it in")
	}
	if err := selfupdate.WriteChannel(chPath, ch); err != nil {
		return "", err
	}
	return ch, nil
}

// selfUpdateTarget is the path of the running binary with its symlinks resolved.
func selfUpdateTarget() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// replaceBinary is `self-update`: channel, target, update, report.
func replaceBinary(cmd *cobra.Command, channel, unit string) error {
	ch, err := resolveSelfUpdateChannel(cmd, channel)
	if err != nil {
		return err
	}
	exe, err := selfUpdateTarget()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), selfUpdateTimeout)
	defer cancel()
	opts := selfupdate.Options{
		Current:      version.String(),
		Target:       exe,
		GOOS:         runtime.GOOS,
		GOARCH:       runtime.GOARCH,
		Repo:         "CorneeldH/lighthouse",
		APIBase:      "https://api.github.com",
		DownloadBase: "https://github.com",
		Token:        os.Getenv("GH_TOKEN"),
		Channel:      ch,
	}
	if unit != "" {
		opts.Restart = func() error {
			out, err := exec.CommandContext(ctx, "systemctl", "--user", "try-restart", unit).CombinedOutput()
			if err != nil {
				return fmt.Errorf("systemctl --user try-restart %s: %w: %s", unit, err, strings.TrimSpace(string(out)))
			}
			return nil
		}
	}
	res, err := selfupdateRun(ctx, opts)
	if err != nil {
		return err
	}
	reportSelfUpdate(cmd.OutOrStdout(), res, unit)
	if res.Outcome == selfupdate.Replaced {
		if err := selfUpdateCheckRepos(ctx, exe, cmd.OutOrStdout()); err != nil {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "self-update: could not check repos: %v\n", err)
		}
	}
	return nil
}

// selfUpdateCheckRepos runs the replaced binary, so the check uses the new loader; replaceable in tests.
var selfUpdateCheckRepos = func(ctx context.Context, exe string, out io.Writer) error {
	c := exec.CommandContext(ctx, exe, "self-update", "--check-repos")
	c.Stdout = out
	c.Stderr = out
	return c.Run()
}

// checkDispatchRepos writes one line per repo of [dispatch] repos in host.toml that does not load.
func checkDispatchRepos(out io.Writer) error {
	d, err := hostconfig.LoadDispatch(hostconfig.Path())
	if err != nil {
		return err
	}
	for _, l := range repoconfig.LoadAll(d.Repos) {
		if l.Err != nil {
			_, _ = fmt.Fprintf(out, "self-update: repo %s does not load: %v\n", l.Path, l.Err)
		}
	}
	return nil
}

// reportSelfUpdate writes the outcome of selfupdate.Run; the restart line only follows a replace.
func reportSelfUpdate(out io.Writer, r selfupdate.Result, unit string) {
	switch r.Outcome {
	case selfupdate.SkippedDev:
		_, _ = fmt.Fprintln(out, "self-update: skipped — dev build")
	case selfupdate.UpToDate:
		_, _ = fmt.Fprintf(out, "self-update: up to date (%s; newest on channel %s)\n", r.From, r.To)
	case selfupdate.Replaced:
		_, _ = fmt.Fprintf(out, "self-update: replaced %s with %s\n", r.From, r.To)
		if unit != "" {
			_, _ = fmt.Fprintf(out, "self-update: restarted %s\n", unit)
		}
	}
}
