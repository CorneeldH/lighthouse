package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/checkjson"
	"github.com/CorneeldH/lighthouse/internal/evidence"
)

// The usage lines of these commands.
const (
	evidenceUsage        = "lighthouse evidence [-h] {check,run,publish} ..."
	evidenceCheckUsage   = "lighthouse evidence check [-h] cell"
	evidenceRunUsage     = "lighthouse evidence run [-h] --issue ISSUE --body-file BODY_FILE --cwd CWD [--before-pr]"
	evidencePublishUsage = "lighthouse evidence publish [-h] --issue ISSUE --command COMMAND [--cwd CWD] png"
)

// usageError reports a wrong command line as argparse does: the usage line and the error on
// stderr, exit 2.
func usageError(cmd *cobra.Command, usage, msg string) error {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "usage: %s\n%s: error: %s\n", usage, cmd.CommandPath(), msg)
	return &exitError{code: 2, err: errSilent}
}

// evidenceExit turns the exit code of the evidence package into the error of a command.
func evidenceExit(code int) error {
	if code == 0 {
		return nil
	}
	return &exitError{code: code, err: errSilent}
}

// newEvidenceCommand is `lighthouse evidence check|run|publish`.
func newEvidenceCommand() *cobra.Command {
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, whyParentJSON, annExample, whyParentExample),
		Use:         "evidence {check,run,publish}",
		Short:       "Check a Command cell against the Evidence allowlist, run the Evidence rows of a PR body, or publish a screenshot",
		Long:        "Exit: 2 wrong usage: it takes one of check, run and publish.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return usageError(cmd, evidenceUsage, "the following arguments are required: cmd")
			}
			return usageError(cmd, evidenceUsage, fmt.Sprintf("argument cmd: invalid choice: '%s' (choose from check, run, publish)", args[0]))
		},
		RunE: func(*cobra.Command, []string) error { return nil },
	}
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		usage := evidenceUsage
		switch c.Name() {
		case "check":
			usage = evidenceCheckUsage
		case "run":
			usage = evidenceRunUsage
		case "publish":
			usage = evidencePublishUsage
		}
		return usageError(c, usage, err.Error())
	})
	cmd.AddCommand(newEvidenceCheckCommand(), newEvidenceRunCommand(), newEvidencePublishCommand())
	return cmd
}

// newEvidenceCheckCommand is `lighthouse evidence check <cell>`: exit 0 without output when the
// cell is allowed, exit 1 with the reason on stdout when not, exit 3 when the configuration
// cannot be read.
func newEvidenceCheckCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "check <cell>",
		Short:   "Check one Command cell against the allowlist",
		Long:    "Exit: 0 allowed | 1 not allowed, the reason on stdout | 2 wrong usage | 3 COULD NOT CHECK (the configuration cannot be read).",
		Example: "  lighthouse evidence check \"uv run pytest tests/test_x.py\"",
		Args: func(cmd *cobra.Command, args []string) error {
			switch {
			case len(args) == 0:
				return usageError(cmd, evidenceCheckUsage, "the following arguments are required: cell")
			case len(args) > 1:
				return usageError(cmd, evidenceCheckUsage, "unrecognized arguments: "+strings.Join(args[1:], " "))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if asJSON {
				return evidenceCheckJSON(cmd, args[0])
			}
			return evidenceExit(evidence.CheckCell(args[0], cmd.OutOrStdout()))
		},
	}
	addCheckJSONFlag(cmd, &asJSON)
	return cmd
}

// evidenceCheckJSON is `evidence check --json`: the envelope on stdout, a COULD NOT CHECK line
// on stderr, the exit code of the text form.
func evidenceCheckJSON(cmd *cobra.Command, cell string) error {
	reason, code, err := evidence.CheckData(cell)
	env := checkjson.New(nil, nil)
	switch {
	case err != nil:
		env = evidenceCouldNotCheck(cmd, err.Error())
	case code == 1:
		env = checkjson.New([]checkjson.Finding{{Key: "evidence.check", Message: reason}}, nil)
	}
	return evidenceJSONExit(cmd, env, code)
}

// evidenceCouldNotCheck writes the COULD NOT CHECK line on stderr and returns its envelope.
func evidenceCouldNotCheck(cmd *cobra.Command, reason string) checkjson.Envelope {
	_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "COULD NOT CHECK: "+reason)
	return checkjson.CouldNotCheck(reason, nil)
}

// evidenceJSONExit writes env on stdout and returns the error of exit code.
func evidenceJSONExit(cmd *cobra.Command, env checkjson.Envelope, code int) error {
	if err := writeCheckJSON(cmd, env); err != nil {
		return err
	}
	return evidenceExit(code)
}

// evidenceRow is one Evidence row in the details of `evidence run --json`.
type evidenceRow struct {
	AC      string `json:"ac"`
	Outcome string `json:"outcome"`
	Detail  string `json:"detail"`
}

// evidenceRunEnvelope is the envelope of a measured `evidence run`: the rows in details, every
// row that fails, is invalid or is not measurable a finding; exit 2 the no-block finding.
func evidenceRunEnvelope(rep evidence.Report, code int) checkjson.Envelope {
	if code == 2 {
		return checkjson.New([]checkjson.Finding{{Key: "evidence.run.no-block", Message: rep.Message}}, nil)
	}
	rows := make([]evidenceRow, 0, len(rep.Rows))
	var findings []checkjson.Finding
	for _, r := range rep.Rows {
		rows = append(rows, evidenceRow{AC: r.AC, Outcome: r.Outcome, Detail: r.Detail})
		if r.Outcome == evidence.Fails || r.Outcome == evidence.Invalid || r.Outcome == evidence.Unmeasurable {
			findings = append(findings, checkjson.Finding{Key: "evidence.run", Message: r.AC + ": " + r.Detail})
		}
	}
	return checkjson.New(findings, map[string]any{"rows": rows})
}

// evidenceRunJSON is `evidence run --json`: the envelope on stdout, a COULD NOT CHECK line on
// stderr, the exit code of the text form.
func evidenceRunJSON(cmd *cobra.Command, issue int, bodyFile, cwd string, beforePR bool) error {
	rep, code := evidence.RunData(issue, bodyFile, cwd, beforePR)
	if code == 3 {
		return evidenceJSONExit(cmd, evidenceCouldNotCheck(cmd, rep.Message), code)
	}
	return evidenceJSONExit(cmd, evidenceRunEnvelope(rep, code), code)
}

// newEvidenceRunCommand is `lighthouse evidence run --issue N --body-file PATH --cwd DIR
// [--before-pr]`: the Evidence rows as a table on stdout, with the exit codes of evidence.Run.
func newEvidenceRunCommand() *cobra.Command {
	var issue, bodyFile, cwd string
	var beforePR, asJSON bool
	cmd := &cobra.Command{
		Use:     "run --issue N --body-file PATH --cwd DIR [--before-pr]",
		Short:   "Run the Evidence rows of a PR body",
		Long:    "Exit: 0 every row holds | 1 a row fails or is invalid | 2 wrong usage, or no Evidence block for the issue | 3 COULD NOT CHECK | 4 a row is not measurable.",
		Example: "  lighthouse evidence run --issue 123 --body-file pr-body.md --cwd .",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageError(cmd, evidenceRunUsage, "unrecognized arguments: "+strings.Join(args, " "))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := missingFlags(cmd, evidenceRunUsage, "issue", "body-file", "cwd"); err != nil {
				return err
			}
			nr, ok := pythonInt(issue)
			if !ok {
				return usageError(cmd, evidenceRunUsage, fmt.Sprintf("argument --issue: invalid int value: '%s'", issue))
			}
			if asJSON {
				return evidenceRunJSON(cmd, nr, bodyFile, cwd, beforePR)
			}
			return evidenceExit(evidence.Run(nr, bodyFile, cwd, beforePR, cmd.OutOrStdout()))
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&issue, "issue", "", "the issue number of the Evidence block")
	flags.StringVar(&bodyFile, "body-file", "", "the PR body")
	flags.StringVar(&cwd, "cwd", "", "the directory the rows run in")
	flags.BoolVar(&beforePR, "before-pr", false, "do not run a row whose Result waits on the PR")
	addCheckJSONFlag(cmd, &asJSON)
	return cmd
}

// missingFlags is the usage error for the required flags of cmd that were not given, or nil.
func missingFlags(cmd *cobra.Command, usage string, names ...string) error {
	var missing []string
	for _, name := range names {
		if !cmd.Flags().Changed(name) {
			missing = append(missing, "--"+name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return usageError(cmd, usage, "the following arguments are required: "+strings.Join(missing, ", "))
}

// newEvidencePublishCommand is `lighthouse evidence publish <png> --issue N --command CELL
// [--cwd DIR]`: the image link on stdout, with the exit codes of evidence.Publish.
func newEvidencePublishCommand() *cobra.Command {
	var issue, command, cwd string
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON),
		Use:         "publish <png> --issue N --command CELL [--cwd DIR]",
		Short:       "Run the UI test of a Command cell and publish the screenshot it wrote to lighthouse-evidence",
		Long:        "Exit: 0 published, the link on stdout | 1 refused, nothing published | 2 wrong usage | 3 COULD NOT CHECK (the configuration cannot be read).",
		Example:     "  lighthouse evidence publish shot.png --issue 123 --command \"npx playwright test tests/ui/shot.spec.ts\"",
		Args: func(cmd *cobra.Command, args []string) error {
			switch {
			case len(args) == 0:
				return usageError(cmd, evidencePublishUsage, "the following arguments are required: png")
			case len(args) > 1:
				return usageError(cmd, evidencePublishUsage, "unrecognized arguments: "+strings.Join(args[1:], " "))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := missingFlags(cmd, evidencePublishUsage, "issue", "command"); err != nil {
				return err
			}
			nr, ok := pythonInt(issue)
			if !ok {
				return usageError(cmd, evidencePublishUsage, fmt.Sprintf("argument --issue: invalid int value: '%s'", issue))
			}
			return evidenceExit(evidence.Publish(args[0], nr, command, cwd, cmd.OutOrStdout(), cmd.ErrOrStderr()))
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&issue, "issue", "", "the issue number the screenshot belongs to")
	flags.StringVar(&command, "command", "", "the Command cell of the Evidence row: the UI test that writes the PNG")
	flags.StringVar(&cwd, "cwd", ".", "the directory the UI test runs in; png is relative to it")
	return cmd
}

// pythonInt parses s as Python's int(s) does for an ASCII number: surrounding whitespace, a sign,
// decimal digits with single underscores between them (Atoi refuses a second sign). A leading
// zero stays decimal, where strconv's base 0 would read "010" as 8. A value beyond int is
// refused, where Python accepts it.
func pythonInt(s string) (int, bool) {
	s = strings.TrimSpace(s)
	digits := strings.TrimLeft(s, "+-")
	if digits == "" || digits[0] == '_' || digits[len(digits)-1] == '_' || strings.Contains(digits, "__") {
		return 0, false
	}
	n, err := strconv.Atoi(s[:len(s)-len(digits)] + strings.ReplaceAll(digits, "_", ""))
	return n, err == nil
}
