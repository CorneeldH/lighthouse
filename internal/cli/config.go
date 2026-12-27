package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
)

// newConfigCommand is `lighthouse config <key>|host-check`, with `--json` for a value of any
// shape, `--all --json` for every setting, and `set`, `pr` and `discard` to change them. Messages
// are written here and the exit code is returned silently, so execute adds no `lighthouse: `
// prefix.
func newConfigCommand() *cobra.Command { return newConfigCommandWith(defaultSettingsEnv()) }

func newConfigCommandWith(env *settingsEnv) *cobra.Command {
	var asJSON, all, kind, schema bool
	cmd := &cobra.Command{
		Use:   "config <key>|host-check",
		Short: "Print one lighthouse.toml or host.toml value, or change a setting",
		Long: "Print one lighthouse.toml or host.toml value, one line per item; --json prints it as one JSON\n" +
			"document, a table included. host-check tells whether this machine is the controller host.\n" +
			"--all --json prints every setting in its three layers, as `GET /api/settings` of serve does.\n" +
			"set, pr and discard change the settings.\n\n" +
			"Exit: 0 the value, or host-check: this is the controller host | 1 the key is not set,\n" +
			"host-check: another host | 2 not exactly one key, an unknown flag, or a configuration error.",
		Example: "  lighthouse config labels --json\n  lighthouse config host-check\n  lighthouse config --all --json",
		Args:    cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var code int
			switch {
			case all:
				return runConfigAll(cmd, env, asJSON, args)
			case schema:
				return writeSchema(cmd.OutOrStdout())
			case kind:
				for _, key := range args {
					_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\n", key, config.KindOf(key))
				}
				return nil
			}
			if asJSON && len(args) == 1 && args[0] != "host-check" {
				code = runConfigJSON(args[0], cmd.OutOrStdout(), cmd.ErrOrStderr())
			} else {
				code = config.Run(args, cmd.OutOrStdout(), cmd.ErrOrStderr())
			}
			if code == 0 {
				return nil
			}
			return &exitError{code: code, err: errSilent}
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the value as JSON; a table is allowed")
	cmd.Flags().BoolVar(&all, "all", false, "with --json: every setting in its three layers, with the settings branch")
	cmd.Flags().BoolVar(&kind, "kind", false, "print `<key>\\t<kind>` per argument; reads no lighthouse.toml")
	cmd.Flags().BoolVar(&schema, "schema", false, "print the config schema as JSON; reads no lighthouse.toml")
	_ = cmd.Flags().MarkHidden("kind")
	_ = cmd.Flags().MarkHidden("schema")
	cmd.AddCommand(newConfigSetCommand(env), newConfigPRCommand(env), newConfigDiscardCommand(env))
	return usageExit(cmd)
}

// writeSchema prints config.SchemaDump as one JSON document.
func writeSchema(out io.Writer) error {
	return writeJSON(out, config.SchemaDump())
}

// runConfigJSON prints the value of key as one JSON document, with the exit codes of config.Run.
func runConfigJSON(key string, out, errOut io.Writer) int {
	value, err := lookupValue(key)
	if err == nil {
		if err = writeJSON(out, value); err == nil {
			return 0
		}
	}
	if errors.Is(err, config.ErrNotSet) {
		_, _ = fmt.Fprintf(errOut, "config: %s is not set\n", key)
		return 1
	}
	_, _ = fmt.Fprintf(errOut, "config: %v\n", err)
	return 2
}

// lookupValue resolves key; a host.* key never loads lighthouse.toml.
func lookupValue(key string) (any, error) {
	if strings.HasPrefix(key, "host.") {
		return config.HostValue(key)
	}
	path, err := config.Path()
	if err != nil {
		return nil, err
	}
	c, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	return config.Lookup(c, key)
}
