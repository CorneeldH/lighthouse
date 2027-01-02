package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/levellog"
)

// newCoconutAuditCommand is `lighthouse coconut-audit`: per gate, hook, skill, section and test
// what it ran, caught and cost over a period, a reason where that is not measured, and a
// proposal to turn it off only after a long enough measurement. It only reads and proposes.
func newCoconutAuditCommand() *cobra.Command {
	o := newDefaultForgeOpener()
	return newCoconutAuditCommandWith(func(ctx context.Context, root string) (forge.Forge, error) {
		return forgeOpenFrom(o, root)(ctx)
	})
}

// newCoconutAuditCommandWith is the command with open as the way to reach the forge of root.
func newCoconutAuditCommandWith(open func(context.Context, string) (forge.Forge, error)) *cobra.Command {
	var asJSON bool
	var since, transcriptsDir string
	cmd := &cobra.Command{
		Use:   "coconut-audit",
		Short: "Assess per gate and skill what it caught over a period, and propose what could go",
		Long: "Assess per gate, hook, skill, section and test what it ran, caught and cost over a period,\n" +
			"with a reason where that is not measured, and propose turning a part off only after a\n" +
			"long enough measurement. It changes nothing. A missing transcript directory is no error:\n" +
			"the skills are then not measured, with the reason.\n\n" +
			"The tokens and cost per skill come from lighthouse.db (lighthouse telemetry collect), for\n" +
			"this repository; sessions without a split are counted with their reason.\n\n" +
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
			// No forge (no token, no config) is no error: the sections are then unmeasured, with the cause.
			f, forgeErr := open(ctx, root)
			rep, err := coconut.Build(root, coconut.Options{Since: from, TranscriptDir: transcriptsDir, Forge: f, ForgeErr: forgeErr, Ctx: ctx}, time.Now())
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

// writeCoconutText renders the report as text: the period, since when gate runs are recorded, a
// header, then one line per part with kind, name, stand, ran, caught, blocked, notices, duration
// in ms, tokens, cost and proposal; "-" for an empty value. An unmeasured ran is followed by its
// reason. The number of candidates and the note of a part follow when it has them. The skill cost
// outside the parts, its gaps and its limit close the report.
func writeCoconutText(out io.Writer, rep coconut.Report) {
	if rep.Unmeasured != "" {
		_, _ = fmt.Fprintf(out, "not measured: %s\n", rep.Unmeasured)
		return
	}
	_, _ = fmt.Fprintf(out, "coconut audit since %s (%d measured days)\n", dayOf(rep.Since), rep.MeasuredDays)
	if rep.RunsRecordedSince != "" {
		_, _ = fmt.Fprintf(out, "gate runs recorded since %s\n", dayOf(rep.RunsRecordedSince))
	}
	_, _ = fmt.Fprintln(out, "kind  name  stand  ran  caught  blocked  notices  ms  tokens  cost  proposal")
	for _, p := range rep.Parts {
		_, _ = fmt.Fprintf(out, "%s  %s  %s  %s  %s  %s  %s  %s  %s  %s%s\n", p.Kind, p.Name, orDash(p.Stand),
			ranText(p.Ran), measureText(p.Caught), measureText(p.Blocked), measureText(p.Notices), measureText(p.Cost),
			skillCostText(p.SkillCost), orDash(p.Proposal), partSuffix(p))
	}
	writeSkillCostTotals(out, rep)
}

func writeSkillCostTotals(out io.Writer, rep coconut.Report) {
	if rep.OtherSkills != nil {
		_, _ = fmt.Fprintf(out, "other skills  %s\n", skillCostText(rep.OtherSkills))
	}
	if rep.NoSkill != nil {
		_, _ = fmt.Fprintf(out, "no skill  %s\n", skillCostText(rep.NoSkill))
	}
	if g := rep.SkillCostGaps; g.Reason != "" {
		_, _ = fmt.Fprintf(out, "skill cost gaps: %s\n", gapsText(g))
	}
	if rep.SkillCostLimit != "" {
		_, _ = fmt.Fprintf(out, "limit of the measurement: %s\n", rep.SkillCostLimit)
	}
}

// gapsText counts the sessions without a split; without a count the reason stands alone.
func gapsText(g coconut.SkillCostGaps) string {
	switch g.Sessions {
	case 0:
		return g.Reason
	case 1:
		return fmt.Sprintf("1 session (%s)", g.Reason)
	}
	return fmt.Sprintf("%d sessions (%s)", g.Sessions, g.Reason)
}

// skillCostText is the tokens and cost columns of m.
func skillCostText(m *coconut.SkillCostMeasure) string {
	switch {
	case m == nil:
		return "not measured  not measured"
	case m.CostUSD == nil:
		return fmt.Sprintf("%d  not measured", m.Tokens)
	}
	return fmt.Sprintf("%d  $%.2f (%s)", m.Tokens, *m.CostUSD, m.CostKind)
}

// partSuffix is the candidate count and the note of p, each after two spaces; empty without both.
func partSuffix(p coconut.Part) string {
	var suffix string
	if n := len(p.Candidates); n > 0 {
		suffix += fmt.Sprintf("  %d candidates", n)
	}
	if p.Note != "" {
		suffix += "  (" + p.Note + ")"
	}
	return suffix
}

// ranText is measureText of m, with the reason when it has one.
func ranText(m coconut.Measure) string {
	if m.Unmeasured == "" {
		return measureText(m)
	}
	return measureText(m) + " (" + m.Unmeasured + ")"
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
