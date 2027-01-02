package cli

import (
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/levellog"
)

// newCoconutAuditCommand is `lighthouse coconut-audit`: per gate, hook, skill, section and test
// what it ran, caught and cost over a period, a reason where that is not measured, and a
// proposal to turn it off only after a long enough measurement. It only reads and proposes.
func newCoconutAuditCommand() *cobra.Command {
	var asJSON bool
	var since, transcriptsDir string
	cmd := &cobra.Command{
		Use:   "coconut-audit",
		Short: "Assess per gate and skill what it caught over a period, and propose what could go",
		Long: "Assess per gate, hook, skill, section and test what it ran, caught and cost over a period,\n" +
			"with a reason where that is not measured, and propose turning a part off only after a\n" +
			"long enough measurement. It changes nothing. A missing transcript directory is no error:\n" +
			"the skills are then not measured, with the reason.\n\n" +
			"Exit: 0 printed | 1 any error: a bad --since, no git repository, or an unreadable config or log |\n" +
			"2 wrong usage (cobra).",
		Example: "  lighthouse coconut-audit --since 2026-12-01 --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			from, err := levellog.ParseMoment(since, false)
			if err != nil {
				return err
			}
			root, err := config.RepoRoot()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			// No forge (no token, no config) is no error: the sections are then unmeasured.
			f, _ := forgeOpenFrom(newDefaultForgeOpener(), root)(ctx)
			rep, err := coconut.Build(root, coconut.Options{Since: from, TranscriptDir: transcriptsDir, Forge: f, Ctx: ctx}, time.Now())
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return writeJSON(out, rep)
			}
			writeCoconutText(out, rep)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the report as one JSON document")
	cmd.Flags().StringVar(&since, "since", "", "assess from this moment (RFC3339 or YYYY-MM-DD; default the install)")
	cmd.Flags().StringVar(&transcriptsDir, "transcripts-dir", "", "read the skill loads from this transcript directory only")
	return usageExit(cmd)
}

// writeCoconutText renders the report as text: the period, then one line per part with kind,
// name, stand, caught and proposal; "-" for an empty value.
func writeCoconutText(out io.Writer, rep coconut.Report) {
	if rep.Unmeasured != "" {
		_, _ = fmt.Fprintf(out, "not measured: %s\n", rep.Unmeasured)
		return
	}
	_, _ = fmt.Fprintf(out, "coconut audit since %s (%d measured days)\n", dayOf(rep.Since), rep.MeasuredDays)
	for _, p := range rep.Parts {
		_, _ = fmt.Fprintf(out, "%s  %s  %s  %s  %s\n", p.Kind, p.Name, orDash(p.Stand), measureText(p.Caught), orDash(p.Proposal))
	}
}

// measureText is the value of m, or "not measured" when it has none.
func measureText(m coconut.Measure) string {
	if m.Value == nil {
		return "not measured"
	}
	return strconv.Itoa(*m.Value)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
