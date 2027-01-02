package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/checkjson"
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/direction"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// newDirectionCommand is `lighthouse direction`, the commands on the direction documents.
func newDirectionCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "direction",
		Short: "Work with the direction documents of this repo",
	}
	cmd.AddCommand(newDirectionCheckCommand())
	cmd.AddCommand(newDirectionRefsCommand())
	cmd.AddCommand(newDirectionShowCommand())
	return usageSelf(cmd)
}

const noRepoRootReason = "no repository root: LIGHTHOUSE_REPO_ROOT is not set and git rev-parse --show-toplevel failed"

// lineFindings converts "path:line: message" lines to findings with the given key.
func lineFindings(key string, lines []string) []checkjson.Finding {
	fs := make([]checkjson.Finding, 0, len(lines))
	for _, l := range lines {
		f := checkjson.ParsePathLine(l)
		f.Key = key
		fs = append(fs, f)
	}
	return fs
}

// directionCouldNot reports COULD NOT CHECK on stderr, as an envelope on stdout under --json,
// and returns the exit 3 error.
func directionCouldNot(cmd *cobra.Command, name string, asJSON bool, reason string) error {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%s: COULD NOT CHECK — %s\n", name, reason)
	if asJSON {
		if err := writeCheckJSON(cmd, checkjson.CouldNotCheck(reason, nil)); err != nil {
			return err
		}
	}
	return &exitError{code: exitCouldNotCheck}
}

// directionReport prints the findings (and the skipped reasons) as text or as one envelope and
// returns the exit 1 error when there is a finding.
func directionReport(cmd *cobra.Command, name string, asJSON bool, findings, skipped []string) error {
	if asJSON {
		var details any
		if len(skipped) > 0 {
			details = map[string][]string{"skipped": skipped}
		}
		if err := writeCheckJSON(cmd, checkjson.New(lineFindings(strings.ReplaceAll(name, " ", "."), findings), details)); err != nil {
			return err
		}
	} else {
		out := cmd.OutOrStdout()
		for _, s := range skipped {
			_, _ = fmt.Fprintf(out, "%s: overgeslagen — %s\n", name, s)
		}
		for _, f := range findings {
			_, _ = fmt.Fprintln(out, f)
		}
	}
	if len(findings) > 0 {
		return &exitError{code: 1}
	}
	return nil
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
			couldNot := func(reason string) error { return directionCouldNot(cmd, "direction check", asJSON, reason) }
			root, err := config.RepoRoot()
			if err != nil {
				return couldNot(noRepoRootReason)
			}
			if err := direction.CheckConfig(root); err != nil {
				return couldNot(fmt.Sprintf("lighthouse.toml: %v", err))
			}
			return directionReport(cmd, "direction check", asJSON, direction.Check(root), nil)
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
			couldNot := func(reason string) error { return directionCouldNot(cmd, "direction refs", asJSON, reason) }
			root, err := config.RepoRoot()
			if err != nil {
				return couldNot(noRepoRootReason)
			}
			findings, skipped, err := direction.CheckRefs(root, args[0])
			if err != nil {
				return couldNot(err.Error())
			}
			return directionReport(cmd, "direction refs", asJSON, findings, skipped)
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

func newDirectionShowCommand() *cobra.Command {
	var asJSON bool
	cmd := scriptCommand(&cobra.Command{
		Use:     "show",
		Short:   "Show the strategy and the areas of this repo",
		Example: "  lighthouse direction show --json",
		Long: "Prints the strategy and one block per area: the first sentence of the diagnosis and of\n" +
			"each crux, and every item in full with its ID. --json prints the data of\n" +
			"GET /api/direction.\n" +
			"Exit: 0 read (also configured:false) | 3 COULD NOT CHECK (no repo root, unparsable\n" +
			"lighthouse.toml or headings).",
		RunE: func(cmd *cobra.Command, _ []string) error {
			couldNot := func(reason string) error { return directionCouldNot(cmd, "direction show", asJSON, reason) }
			root, err := config.RepoRoot()
			if err != nil {
				return couldNot(noRepoRootReason)
			}
			d, err := direction.Read(root, repoconfig.LenientSource(root))
			if err != nil {
				return couldNot(err.Error())
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), d)
			}
			printDirection(cmd.OutOrStdout(), d)
			return nil
		},
	})
	addCheckJSONFlag(cmd, &asJSON)
	return cmd
}

// printDirection is the readable form of `direction show`.
func printDirection(w io.Writer, d direction.Direction) {
	if !d.Configured {
		_, _ = fmt.Fprintln(w, "No direction documents configured; turn them on with `lighthouse init --direction`.")
		return
	}
	if s := d.Strategy; s == nil {
		_, _ = fmt.Fprintln(w, "Strategy: missing")
	} else {
		_, _ = fmt.Fprintf(w, "Strategy (%s)\n", s.Path)
		printSentence(w, "Diagnosis", s.Diagnosis)
		printItems(w, "For whom", s.Audience)
		printItems(w, "Guiding policy", s.Policy)
		printItems(w, "Deliberately not", s.NotNow)
	}
	for _, a := range d.Areas {
		_, _ = fmt.Fprintf(w, "\nArea %s (%s)\n", a.Name, a.Path)
		printSentence(w, "Crux", a.Crux)
		printItems(w, "Guiding policy", a.Policy)
		printItems(w, "Deliberately not", a.NotNow)
	}
	if n := len(d.Findings); n > 0 {
		_, _ = fmt.Fprintf(w, "\nFindings: %d, see `lighthouse direction check`.\n", n)
	}
}

// printSentence prints the first sentence of the first paragraph of s, nothing when s is empty.
func printSentence(w io.Writer, head string, s direction.Section) {
	text, _, _ := strings.Cut(s.Text, "\n\n")
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return
	}
	if i := strings.Index(text, ". "); i >= 0 {
		text = text[:i+1]
	}
	_, _ = fmt.Fprintf(w, "  %s: %s\n", head, text)
}

// printItems prints head and each item in full, with its ID when it has one.
func printItems(w io.Writer, head string, items []direction.Item) {
	if len(items) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "  %s\n", head)
	for _, it := range items {
		id := it.ID
		if id == "" {
			id = "-"
		}
		_, _ = fmt.Fprintf(w, "    %s %s\n", id, it.Text)
	}
}
