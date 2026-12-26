package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/checkjson"
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/direction"
)

// newDirectionCommand is `lighthouse direction`, the commands on the direction documents.
func newDirectionCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "direction",
		Short: "Work with the direction documents of this repo",
	}
	cmd.AddCommand(newDirectionCheckCommand())
	cmd.AddCommand(newDirectionRefsCommand())
	return usageSelf(cmd)
}

// directionFindings converts "path:line: message" lines to findings with the given key.
func directionFindings(key string, lines []string) []checkjson.Finding {
	fs := make([]checkjson.Finding, 0, len(lines))
	for _, l := range lines {
		f := checkjson.ParsePathLine(l)
		f.Key = key
		fs = append(fs, f)
	}
	return fs
}

func newDirectionCheckCommand() *cobra.Command {
	var asJSON bool
	cmd := scriptCommand(&cobra.Command{
		Use:     "check",
		Short:   "Check the shape of the strategy, the tenets and the area files",
		Example: "  lighthouse direction check",
		Long: "Prints each finding as path:line: message. A repo that sets none of the strategy,\n" +
			"tenets and areas paths of lighthouse.toml opted out: nothing is printed.\n" +
			"Exit: 0 no finding or opted out | 1 at least one finding | 3 COULD NOT CHECK (no repo\n" +
			"root, unparsable lighthouse.toml).",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
			couldNot := func(reason string) error {
				_, _ = fmt.Fprintf(errOut, "direction check: COULD NOT CHECK — %s\n", reason)
				if asJSON {
					if err := writeCheckJSON(cmd, checkjson.CouldNotCheck(reason, nil)); err != nil {
						return err
					}
				}
				return &exitError{code: exitCouldNotCheck}
			}
			root, err := config.RepoRoot()
			if err != nil {
				return couldNot("no repository root: LIGHTHOUSE_REPO_ROOT is not set and git rev-parse --show-toplevel failed")
			}
			if err := direction.CheckConfig(root); err != nil {
				return couldNot(fmt.Sprintf("lighthouse.toml: %v", err))
			}
			findings := direction.Check(root)
			if asJSON {
				if err := writeCheckJSON(cmd, checkjson.New(directionFindings("direction.check", findings), nil)); err != nil {
					return err
				}
				if len(findings) > 0 {
					return &exitError{code: 1}
				}
				return nil
			}
			for _, f := range findings {
				_, _ = fmt.Fprintln(out, f)
			}
			if len(findings) > 0 {
				return &exitError{code: 1}
			}
			return nil
		},
	})
	addCheckJSONFlag(cmd, &asJSON)
	return cmd
}

func newDirectionRefsCommand() *cobra.Command {
	var asJSON bool
	cmd := scriptCommand(&cobra.Command{
		Use:     "refs <file>",
		Short:   "Check the direction IDs a spec or plan cites",
		Example: "  lighthouse direction refs .lighthouse/work/specs/my-spec.md",
		Long: "Prints each finding as path:line: message, and each direction path that is not set as\n" +
			"\"direction refs: overgeslagen — <reason>\". <file> is relative to the repo root or absolute\n" +
			"inside it, and must exist.\n" +
			"Exit: 0 no finding or skipped | 1 at least one finding | 3 COULD NOT CHECK (no repo root,\n" +
			"unparsable lighthouse.toml or headings, unreadable file).",
		RunE: func(cmd *cobra.Command, args []string) error {
			out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
			couldNot := func(reason string) error {
				_, _ = fmt.Fprintf(errOut, "direction refs: COULD NOT CHECK — %s\n", reason)
				if asJSON {
					if err := writeCheckJSON(cmd, checkjson.CouldNotCheck(reason, nil)); err != nil {
						return err
					}
				}
				return &exitError{code: exitCouldNotCheck}
			}
			root, err := config.RepoRoot()
			if err != nil {
				return couldNot("no repository root: LIGHTHOUSE_REPO_ROOT is not set and git rev-parse --show-toplevel failed")
			}
			findings, skipped, err := direction.CheckRefs(root, args[0])
			if err != nil {
				return couldNot(err.Error())
			}
			if asJSON {
				var details any
				if len(skipped) > 0 {
					details = map[string][]string{"skipped": skipped}
				}
				if err := writeCheckJSON(cmd, checkjson.New(directionFindings("direction.refs", findings), details)); err != nil {
					return err
				}
				if len(findings) > 0 {
					return &exitError{code: 1}
				}
				return nil
			}
			for _, s := range skipped {
				_, _ = fmt.Fprintf(out, "direction refs: overgeslagen — %s\n", s)
			}
			for _, f := range findings {
				_, _ = fmt.Fprintln(out, f)
			}
			if len(findings) > 0 {
				return &exitError{code: 1}
			}
			return nil
		},
	})
	addCheckJSONFlag(cmd, &asJSON)
	exactlyOne := cobra.ExactArgs(1)
	cmd.Args = func(c *cobra.Command, args []string) error {
		if err := exactlyOne(c, args); err != nil {
			return usageErr(err)
		}
		return nil
	}
	return cmd
}
