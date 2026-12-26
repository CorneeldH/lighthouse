package cli

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/checkinstr"
	"github.com/CorneeldH/lighthouse/internal/checkjson"
	"github.com/CorneeldH/lighthouse/internal/config"
)

// newCheckInstructionsCommand is `lighthouse check-instructions`, the port of
// the former check-instructions.sh script.
func newCheckInstructionsCommand() *cobra.Command {
	var printExceptions, asJSON bool
	cmd := scriptCommand(&cobra.Command{
		Use:     "check-instructions",
		Short:   "Run the deterministic checks over the instruction layer of this repo",
		Example: "  lighthouse check-instructions",
		Long: "Checks 1, 2, 3, 4, 5, 7, 8, 10, 11, 14 and 15, one line each: ok, FAIL or SKIPPED.\n" +
			"Exit: 0 no finding | 1 at least one FAIL | 2 wrong usage | 3 COULD NOT CHECK (no repo root,\n" +
			"broken lighthouse.toml) | 4 --print-mirror-exceptions could not compare a pair.\n" +
			"The repo root is LIGHTHOUSE_REPO_ROOT, else git; the personal skills of check 5 are\n" +
			"CHECK_INSTRUCTIONS_PERSONAL, else $HOME/.claude/skills.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
			if asJSON && printExceptions {
				return usageErr(errors.New("check-instructions: --json cannot be combined with --print-mirror-exceptions"))
			}
			root, err := config.RepoRoot()
			if err != nil {
				return noRepoRoot(cmd, asJSON)
			}
			if asJSON {
				return checkInstructionsJSON(cmd, root)
			}
			var code int
			if printExceptions {
				code = checkinstr.PrintMirrorExceptions(root, out, errOut)
			} else {
				code = instructionsRun(root, personalSkills(), out, errOut)
			}
			if code != 0 {
				return &exitError{code: code}
			}
			return nil
		},
	})
	cmd.Flags().BoolVar(&printExceptions, "print-mirror-exceptions", false,
		"print the current mirror differences in the form of the mirror exceptions file")
	addCheckJSONFlag(cmd, &asJSON)
	return cmd
}

// noRepoRoot is the COULD NOT CHECK of a missing repository root; under --json it also prints the
// envelope.
func noRepoRoot(cmd *cobra.Command, asJSON bool) error {
	const reason = "no repository root: LIGHTHOUSE_REPO_ROOT is not set and git rev-parse --show-toplevel failed"
	code := checkinstr.CouldNotCheck(cmd.ErrOrStderr(), reason)
	if asJSON {
		if err := writeCheckJSON(cmd, checkjson.CouldNotCheck(reason, nil)); err != nil {
			return err
		}
	}
	return &exitError{code: code}
}

// instructionsRun is the text form of the instruction check; a test replaces it.
var instructionsRun = checkinstr.Run

// instructionsCollect is the instruction check behind `check-instructions --json`; a test replaces it.
var instructionsCollect = checkinstr.Collect

// checkInstructionsJSON runs the instruction checks and prints their findings as the shared
// envelope. The exit code is the one of the text form; the COULD NOT CHECK line stays on stderr.
func checkInstructionsJSON(cmd *cobra.Command, root string) error {
	res, code := instructionsCollect(root, personalSkills(), cmd.ErrOrStderr())
	if code == exitCouldNotCheck {
		if err := writeCheckJSON(cmd, checkjson.CouldNotCheck(res.Reason, nil)); err != nil {
			return err
		}
		return &exitError{code: code}
	}
	if err := writeCheckJSON(cmd, instructionsEnvelope(res)); err != nil {
		return err
	}
	if code != 0 {
		return &exitError{code: code}
	}
	return nil
}

// instructionsEnvelope is the envelope of a measured result: FAIL messages as findings, the
// SKIPPED messages as details.
func instructionsEnvelope(res checkinstr.Result) checkjson.Envelope {
	findings := make([]checkjson.Finding, 0, len(res.Findings))
	for _, msg := range res.Findings {
		findings = append(findings, checkjson.Finding{Key: "check-instructions", Message: msg})
	}
	var details any
	if len(res.Skipped) > 0 {
		details = map[string]any{"skipped": res.Skipped}
	}
	return checkjson.New(findings, details)
}

// personalSkills is CHECK_INSTRUCTIONS_PERSONAL, else $HOME/.claude/skills.
func personalSkills() string {
	if dir := os.Getenv("CHECK_INSTRUCTIONS_PERSONAL"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		// No home: the literal text is no directory, so the personal checks say SKIPPED.
		return "$HOME/.claude/skills"
	}
	return filepath.Join(home, ".claude", "skills")
}
