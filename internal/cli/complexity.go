package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/complexity"
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/gate"
)

// complexityTune lets a test replace the measurement and the process environment of
// `complexity`; nil in production.
var complexityTune func(o *complexity.Options, env *complexity.Env)

// complexityUnchecked is the end of a run that could not check: the reason on stderr, exit 3.
func complexityUnchecked(cmd *cobra.Command, err error) error {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "complexity: COULD NOT CHECK — %v\n", err)
	return &exitError{code: gate.Unchecked, err: errSilent}
}

// newComplexityCommand is `lighthouse complexity check|show|tighten`, the gate on function
// complexity. Every failure to check, flag errors included, is exit 3, never cobra's 1.
func newComplexityCommand() *cobra.Command {
	parent := &cobra.Command{
		Use:   "complexity check|show|tighten",
		Short: "Gate on function complexity against a hard limit and a counter baseline",
		Args:  cobra.ArbitraryArgs,
		// Without RunE cobra prints the help and returns 0: a silently green gate.
		RunE: func(cmd *cobra.Command, args []string) error {
			name := "(none)"
			if len(args) > 0 {
				name = args[0]
			}
			return complexityUnchecked(cmd, fmt.Errorf("unknown subcommand %s", name))
		},
	}
	flagErr := func(cmd *cobra.Command, err error) error { return complexityUnchecked(cmd, err) }
	parent.SetFlagErrorFunc(flagErr)
	parent.AddCommand(
		newComplexitySub("check", "Fail on a function above the hard limit or a counter above the baseline; --require-tight also fails on a counter below it",
			func(o complexity.Options, env complexity.Env, _ bool) int { return complexity.Run(o, env) }, false, true),
		newComplexitySub("show", "Print the counters and the functions above the hard limit",
			func(o complexity.Options, env complexity.Env, _ bool) int { return complexity.Show(o, env) }, false, false),
		newComplexitySub("tighten", "Lower the baseline to the measured counters; --init writes it from the measurement",
			func(o complexity.Options, env complexity.Env, init bool) int { return complexity.Tighten(o, env, init) }, true, false),
	)
	return parent
}

func newComplexitySub(name, short string, run func(complexity.Options, complexity.Env, bool) int, hasInit, hasTight bool) *cobra.Command {
	var selected []string
	var initFlag, tightFlag bool
	use := name + " [--lang go|node]..."
	if hasInit {
		use += " [--init]"
	}
	if hasTight {
		use += " [--require-tight]"
	}
	c := &cobra.Command{
		Use:   use,
		Short: short,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return complexityUnchecked(cmd, fmt.Errorf("unexpected argument %q", args[0]))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runComplexity(cmd, selected, initFlag, tightFlag, run)
		},
	}
	c.Flags().StringArrayVar(&selected, "lang", nil, "language to measure: go or node (default: the packs of the manifest)")
	if hasInit {
		c.Flags().BoolVar(&initFlag, "init", false, "write the baseline from the current measurement (first run, or to replace it)")
	}
	if hasTight {
		c.Flags().BoolVar(&tightFlag, "require-tight", false, "fail when a counter dropped below its baseline: run tighten in the same PR")
	}
	c.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error { return complexityUnchecked(cmd, err) })
	return c
}

func runComplexity(cmd *cobra.Command, selected []string, init, requireTight bool, run func(complexity.Options, complexity.Env, bool) int) error {
	var langs []complexity.Lang // lighthouse: allow-language
	for _, l := range selected {
		switch l {
		case "go", "node":
			langs = append(langs, complexity.Lang(l))
		default:
			return complexityUnchecked(cmd, fmt.Errorf("unknown --lang %q: use go or node", l))
		}
	}
	root, err := config.RepoRoot()
	if err != nil {
		return complexityUnchecked(cmd, err)
	}
	o := complexity.Options{Root: root, Langs: langs, RequireTight: requireTight}
	env := complexity.Env{Stdout: cmd.OutOrStdout(), Stderr: cmd.ErrOrStderr()}
	if complexityTune != nil {
		complexityTune(&o, &env)
	}
	if rc := run(o, env, init); rc != 0 {
		return &exitError{code: rc, err: errSilent}
	}
	return nil
}
