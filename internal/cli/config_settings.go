package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/settingspr"
)

// settingsEnv is what `config --all`, `config set`, `config pr` and `config discard` take from
// their surroundings, so a test can replace it.
type settingsEnv struct {
	root func() (string, error)                                      // the checkout of the working directory
	open func(ctx context.Context, root string) (forge.Forge, error) // the forge of that checkout
	base settingspr.Deps                                             // Forge and Status are set per call
}

// defaultSettingsEnv is the checkout config.RepoRoot finds and its forge, with the tokens of
// the other forge commands.
func defaultSettingsEnv() *settingsEnv {
	o := newDefaultForgeOpener()
	return &settingsEnv{
		root: config.RepoRoot,
		open: func(ctx context.Context, root string) (forge.Forge, error) {
			return forgeOpenWith(o, func() (repoconfig.Repo, error) { return repoconfig.Load(root) })(ctx)
		},
	}
}

// adapter is the settings API serve uses, over the one checkout of the working directory and its
// forge, reading live: the CLI has no refresher. A checkout or forge that cannot be opened is
// exit 2.
func (e *settingsEnv) adapter(ctx context.Context) (*settingsAdapter, string, error) {
	root, err := e.root()
	if err != nil {
		return nil, "", &exitError{code: 2, err: err}
	}
	repo, err := repoconfig.Load(root)
	if err != nil {
		return nil, "", &exitError{code: 2, err: err}
	}
	f, err := e.open(ctx, root)
	if err != nil {
		var ee *exitError
		if !errors.As(err, &ee) {
			err = &exitError{code: 2, err: err}
		}
		return nil, "", err
	}
	slug := repo.Slug
	if slug == "" {
		slug = root
	}
	return &settingsAdapter{
		repos:  []checkout{{slug: slug, root: root}},
		forges: map[string]forge.Forge{slug: f},
		status: &settingspr.StatusCache{},
		base:   e.base,
		live:   true,
	}, slug, nil
}

// hostPath is the host.toml the commands write.
func (e *settingsEnv) hostPath() string {
	if e.base.HostTOML != "" {
		return e.base.HostTOML
	}
	return hostconfig.Path()
}

// settingsFail prints err after the command path and returns its exit code: an *exitError keeps
// its code, any other error (a refusal of settingspr included) is 1.
func settingsFail(cmd *cobra.Command, err error) error {
	code := 1
	var ee *exitError
	if errors.As(err, &ee) {
		code = ee.code
	}
	name := strings.TrimPrefix(cmd.CommandPath(), cmd.Root().Name()+" ")
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%s: %v\n", name, err)
	return &exitError{code: code, err: errSilent}
}

// runConfigAll prints the settings of the checkout as get-settings answers them.
func runConfigAll(cmd *cobra.Command, env *settingsEnv, asJSON bool, args []string) error {
	if !asJSON || len(args) > 0 {
		return settingsFail(cmd, &exitError{code: 2, err: errors.New("--all takes no key and needs --json")})
	}
	a, slug, err := env.adapter(cmd.Context())
	if err != nil {
		return settingsFail(cmd, err)
	}
	s, err := a.Settings(cmd.Context(), slug)
	if err != nil {
		return settingsFail(cmd, err)
	}
	return writeJSON(cmd.OutOrStdout(), s)
}

// newConfigSetCommand is `config set <key> <value> [--host] [--unset]`.
func newConfigSetCommand(env *settingsEnv) *cobra.Command {
	var host, unset bool
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON),
		Use:         "set <key> <value> | --unset <key>",
		Short:       "Set or unset one setting: on the settings branch of this repo, or in host.toml",
		Long: "Set one key of lighthouse.toml, or of the stand (level, components.<name>), on the settings\n" +
			"branch of this repo, through the same functions as the serve endpoint; `config pr` opens its pull\n" +
			"request. --host writes host.toml of this machine directly. A str or choice value is bare text,\n" +
			"every other kind a TOML literal. --unset removes the key.\n\n" +
			"Exit: 0 set | 1 refused (unknown key, invalid value, lock held, forge failure) | 2 a wrong\n" +
			"command line, no readable checkout, or no forge.",
		Example: "  lighthouse config set project.language nl\n" +
			"  lighthouse config set worktree_audit.protected_refs '[\"main\"]'\n" +
			"  lighthouse config set --host dispatch.slots 3\n  lighthouse config set --unset level",
		Args: func(_ *cobra.Command, args []string) error {
			if want := 2 - boolInt(unset); len(args) != want {
				return fmt.Errorf("want %d argument(s), got %d", want, len(args))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			c := settingChange{host: host, unset: unset, key: args[0]}
			if !unset {
				c.text = args[1]
			}
			return runConfigSet(cmd, env, c)
		},
	}
	cmd.Flags().BoolVar(&host, "host", false, "write host.toml of this machine instead of the repo")
	cmd.Flags().BoolVar(&unset, "unset", false, "remove the key, so it falls back to its default")
	return cmd
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// settingChange is one `config set` command line.
type settingChange struct {
	host, unset bool
	key, text   string
}

// layer is where the key lives: host.toml with --host, the stand for level and a component,
// lighthouse.toml for the rest.
func (c settingChange) layer() settingspr.Layer {
	switch {
	case c.host:
		return settingspr.LayerHost
	case c.key == "level" || strings.HasPrefix(c.key, "components."):
		return settingspr.LayerStand
	}
	return settingspr.LayerProject
}

// value is the text parsed by the kind of the key: bare text for str, choice and an unknown key
// (Set names the unknown key), a TOML literal for every other kind; nil with --unset.
func (c settingChange) value() (any, error) {
	if c.unset {
		return nil, nil
	}
	switch settingspr.KindOf(c.layer(), c.key) {
	case "str", "choice", "unknown":
		return c.text, nil
	}
	var doc map[string]any
	if _, err := toml.Decode("v = "+c.text, &doc); err != nil {
		return nil, fmt.Errorf("%s: %q is not a TOML literal: %v", c.key, c.text, err)
	}
	return doc["v"], nil
}

// summary is the line `config set` prints: the layer, the key and its value, and for the repo
// the settings branch with what comes next.
func (c settingChange) summary(s settingspr.Settings) string {
	line := string(c.layer()) + ": " + c.key + " = " + c.text
	if c.unset {
		line = string(c.layer()) + ": " + c.key + " unset"
	}
	switch {
	case c.host:
		return line
	case s.Branch.PR != nil:
		return fmt.Sprintf("%s on %s, pushed to pull request #%d", line, s.Branch.Name, s.Branch.PR.Number)
	}
	return line + " on " + s.Branch.Name + "; `lighthouse config pr` opens the pull request"
}

// runConfigSet applies c. --host goes to settingspr.SetHost, the write behind the host layer of
// Set without the allowlist of the UI: the CLI runs as the human, and the UI's hint names this
// command. Every other key goes through Set of the serve endpoint.
func runConfigSet(cmd *cobra.Command, env *settingsEnv, c settingChange) error {
	value, err := c.value()
	if err != nil {
		return settingsFail(cmd, err)
	}
	var s settingspr.Settings
	if c.host {
		err = settingspr.SetHost(env.hostPath(), c.key, value, c.unset)
	} else {
		s, err = setInRepo(cmd.Context(), env, c, value)
	}
	if err != nil {
		return settingsFail(cmd, err)
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), c.summary(s))
	return nil
}

// setInRepo runs Set of the serve endpoint on the checkout of the working directory.
func setInRepo(ctx context.Context, env *settingsEnv, c settingChange, value any) (settingspr.Settings, error) {
	a, slug, err := env.adapter(ctx)
	if err != nil {
		return settingspr.Settings{}, err
	}
	return a.SetSetting(ctx, slug, string(c.layer()), c.key, value, c.unset)
}

// newConfigPRCommand is `config pr`.
func newConfigPRCommand(env *settingsEnv) *cobra.Command {
	return &cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON),
		Use:         "pr",
		Short:       "Open the pull request of this repo's settings branch",
		Long: "Open the pull request of the settings branch, through the same function as the serve\n" +
			"endpoint: it brings the default branch in, pushes, and opens the PR, or returns the open one.\n\n" +
			"Exit: 0 the pull request | 1 refused (pack proof, lock held, forge failure) | 2 no checkout or forge.",
		Example: "  lighthouse config set project.language nl\n  lighthouse config pr",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, slug, err := env.adapter(cmd.Context())
			if err != nil {
				return settingsFail(cmd, err)
			}
			pr, err := a.MakePR(cmd.Context(), slug)
			if err != nil {
				return settingsFail(cmd, err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "pull request #%d: %s\n", pr.Number, pr.URL)
			return nil
		},
	}
}

// newConfigDiscardCommand is `config discard`.
func newConfigDiscardCommand(env *settingsEnv) *cobra.Command {
	return &cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON),
		Use:         "discard",
		Short:       "Throw away the local settings round of this repo",
		Long: "Remove the settings branch and its worktree, through the same function as the serve endpoint;\n" +
			"with an open pull request it refuses: close that on the forge.\n\n" +
			"Exit: 0 discarded, or there was no round | 1 refused | 2 no checkout or forge.",
		Example: "  lighthouse config discard",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, slug, err := env.adapter(cmd.Context())
			if err != nil {
				return settingsFail(cmd, err)
			}
			if err := a.Discard(cmd.Context(), slug); err != nil {
				return settingsFail(cmd, err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "discarded the local settings round of %s\n", slug)
			return nil
		},
	}
}
