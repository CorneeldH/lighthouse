package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/pins"
)

// defaultPinsEnv is the real environment of `pins check`: real git, the GitHub release API with
// the token of the environment (anonymous without one) and real commands.
func defaultPinsEnv(root string) pins.Env {
	token, _ := forge.Token("github", "", os.Getenv) // no token is allowed: anonymous requests
	return pins.Env{Root: root, Git: pins.NewGitSource(), Releases: forge.New("", token), Run: pins.ExecRunner, HTTPGet: httpGet(&http.Client{Timeout: 10 * time.Second}), HostTools: hostPinTools(hostconfig.Path())}
}

// hostPinTools is what host.toml says about the pins that have a version_url: today the
// [agentsview] table, for the pin of that name. A missing file or table, and a malformed table
// (host-check reports that one), give no entry: the version_url of lighthouse.toml then holds.
// agentsviewPin is the name of the pin that host.toml [agentsview] speaks for.
const agentsviewPin = "agentsview"

func hostPinTools(path string) map[string]pins.HostTool {
	av, err := hostconfig.LoadAgentsView(path)
	if err != nil || !av.Decided {
		return nil
	}
	switch {
	case av.Off:
		return map[string]pins.HostTool{agentsviewPin: {Disabled: true}}
	case av.Enabled:
		return map[string]pins.HostTool{agentsviewPin: {BaseURL: av.URL}}
	}
	return nil // an empty table decides nothing: the version_url of lighthouse.toml holds
}

// httpGet is the real pins.HTTPGetter: a GET with client, a non-2xx answer is an error.
func httpGet(client *http.Client) pins.HTTPGetter {
	return func(ctx context.Context, url string) (string, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return "", err
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			return "", fmt.Errorf("status %d", resp.StatusCode)
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		return string(b), err
	}
}

func newPinsCommand(env func(root string) pins.Env, laneEnv laneSetup) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pins",
		Short: "Check what lighthouse took over from other repositories and tools",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newPinsCheckCommand(env), newPinsLaneCommand(laneEnv))
	return usageExit(cmd)
}

func newPinsCheckCommand(env func(root string) pins.Env) *cobra.Command {
	var opts pins.CheckOptions
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Measure every pin upstream and locally",
		Long: "Measure every pin: skills and files against their upstream repository, plugins and tools\n" +
			"against their latest release and against what is installed here. Each measurement has its own\n" +
			"status (current, behind, ahead, error); they are never merged.\n" +
			"Without --upstream and --local both run.\n\n" +
			"Exit: 0 every pin measured | 1 a measurement is an error, or no git repository | 2 wrong usage.",
		Example: "  lighthouse pins check --upstream --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := os.Getwd()
			if err != nil {
				return err
			}
			root, err := repoRoot(dir)
			if err != nil {
				return err
			}
			rs := pins.Check(cmd.Context(), env(root), opts)
			if asJSON {
				if err := writeJSON(cmd.OutOrStdout(), pins.JSONValue(rs)); err != nil {
					return err
				}
			} else {
				pins.RenderText(cmd.OutOrStdout(), rs)
			}
			for _, r := range rs {
				if r.HasError() {
					return &exitError{code: 1, err: errSilent}
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&opts.Upstream, "upstream", false, "measure against upstream (network)")
	cmd.Flags().BoolVar(&opts.Local, "local", false, "measure against what is installed here (pins with a version_url still make a GET)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of text")
	return cmd
}

// repoRoot is the top level of the git repository that contains dir.
func repoRoot(dir string) (string, error) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("%s is not inside a git repository", dir)
	}
	return gitpath.Native(string(out)), nil
}
