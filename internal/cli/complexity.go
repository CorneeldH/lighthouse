package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/complexity"
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/gate"
	"github.com/CorneeldH/lighthouse/internal/importcheck"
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
		Annotations: agentNotes(annJSON, whyParentJSON, annExample, whyParentExample),
		Use:         "complexity check|show|tighten|roots",
		Short:       "Gate on function complexity against a hard limit and a counter baseline",
		Long:        "Exit: 0 within the limits | 1 a finding | 3 COULD NOT CHECK (a usage error, an unknown subcommand and a flag error included).",
		Args:        cobra.ArbitraryArgs,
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
		annotate(newComplexitySub("check", "Fail on a function above the hard limit or a counter above the baseline; --require-tight also fails on a counter below it",
			"Exit: 0 within the limits | 1 a function above the hard limit, a counter above the baseline, or with --require-tight below it | 3 COULD NOT CHECK (a usage error included).",
			func(o complexity.Options, env complexity.Env, _ bool) int { return complexity.Run(o, env) }, false, true),
			annJSON, todoCheckJSON),
		annotate(newComplexitySub("show", "Print the counters and the functions above the hard limit",
			"Exit: 0 printed | 3 COULD NOT CHECK (a usage error included). It never judges, so never 1.",
			func(o complexity.Options, env complexity.Env, _ bool) int { return complexity.Show(o, env) }, false, false),
			annJSON, todoCheckJSON),
		annotate(newComplexitySub("tighten", "Lower the baseline to the measured counters; --init writes it from the measurement",
			"Exit: 0 the baseline lowered, or nothing to lower | 1 a counter above the baseline, so nothing is written | 3 COULD NOT CHECK (a usage error included).",
			func(o complexity.Options, env complexity.Env, init bool) int { return complexity.Tighten(o, env, init) }, true, false),
			annJSON, "it writes the baseline file; the file is the result"),
		newComplexityRootsCommand(),
	)
	return parent
}

func newComplexitySub(name, short, long string, run func(complexity.Options, complexity.Env, bool) int, hasInit, hasTight bool) *cobra.Command {
	var selected []string
	var initFlag, tightFlag bool
	use := name + " [--lang go|node]..."
	example := "  lighthouse complexity " + name + " --lang go"
	if hasInit {
		use += " [--init]"
		example += "\n  lighthouse complexity " + name + " --init"
	}
	if hasTight {
		use += " [--require-tight]"
		example += "\n  lighthouse complexity " + name + " --require-tight"
	}
	c := &cobra.Command{
		Use:     use,
		Short:   short,
		Long:    long,
		Example: example,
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

// newComplexityRootsCommand is `complexity roots --lang node`: the Node roots a workflow must
// install before `complexity check`, one repo-relative directory per line. Go measures in-process
// and needs no install step, so only node is accepted.
func newComplexityRootsCommand() *cobra.Command {
	var lang string // lighthouse: allow-language
	c := &cobra.Command{
		Annotations: agentNotes(annJSON, "it prints one Node root per line for the script that installs them"),
		Use:         "roots --lang node",
		Short:       "Print the Node roots to install before the complexity check, one per line",
		Long:        "Exit: 0 printed | 3 COULD NOT CHECK (a missing or other --lang, an error and a usage error included).",
		Example:     "  lighthouse complexity roots --lang node",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return complexityUnchecked(cmd, fmt.Errorf("unexpected argument %q", args[0]))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if lang != "node" {
				return complexityUnchecked(cmd, fmt.Errorf("roots needs --lang node (got %q): go measures in-process and has no install step", lang))
			}
			root, err := config.RepoRoot()
			if err != nil {
				return complexityUnchecked(cmd, err)
			}
			projects, err := importcheck.Discover(root, "node")
			if err != nil {
				return complexityUnchecked(cmd, err)
			}
			var b strings.Builder
			for _, p := range projects {
				b.WriteString(p.Dir + "\n")
			}
			_, _ = fmt.Fprint(cmd.OutOrStdout(), b.String())
			return nil
		},
	}
	c.Flags().StringVar(&lang, "lang", "", "language: node")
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
