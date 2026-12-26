package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/checkjson"
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/hookcheck"
)

// hooksCheck is the hook check init runs after it wrote; a test replaces it.
var hooksCheck = func(root string, quiet bool, out, errOut io.Writer) int {
	env := hookcheck.DefaultEnv(root)
	env.Quiet = quiet
	return hookcheck.Run(env, out, errOut)
}

// hooksCollect is the hook check behind `check-hooks --json`; a test replaces it.
var hooksCollect = hookcheck.Collect

// checkHooksAfterInit runs the hook check on root quietly (deviations and one summary line only)
// with all output on errOut. It never changes the exit code of init: a finding (1) or a check
// that could not run (3) ends as one hint line that says which of the two it was.
func checkHooksAfterInit(root string, errOut io.Writer) {
	switch hooksCheck(root, true, errOut, errOut) {
	case 0:
	case 1:
		_, _ = fmt.Fprintln(errOut, "check-hooks: some hooks do not run; see `lighthouse check-hooks` for details")
	default:
		_, _ = fmt.Fprintln(errOut, "check-hooks: could not check the hooks; see `lighthouse check-hooks` for details")
	}
}

// newCheckHooksCommand is `lighthouse check-hooks`.
func newCheckHooksCommand() *cobra.Command {
	var asJSON bool
	cmd := scriptCommand(&cobra.Command{
		Use:     "check-hooks",
		Short:   "Check that the hooks registered in .claude/settings.json can run on this machine",
		Example: "  lighthouse check-hooks",
		Long: "Checks the hooks registered in .claude/settings.json: that the interpreter and the\n" +
			"scripts exist, that line endings are fit for the shell, and that each registered\n" +
			"hook starts in a smoketest.\n" +
			"Exit: 0 every hook can run | 1 at least one finding | 2 wrong usage | 3 COULD NOT CHECK\n" +
			"(no repo root, unreadable settings).\n" +
			"The repo root is LIGHTHOUSE_REPO_ROOT, else git. init runs this check after it wrote,\n" +
			"on stderr, and it never changes the exit code of init.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
			root, err := config.RepoRoot()
			if err != nil {
				const reason = "no repository root: LIGHTHOUSE_REPO_ROOT is not set and git rev-parse --show-toplevel failed"
				code := hookcheck.CouldNotCheck(errOut, reason)
				if asJSON {
					if err := writeCheckJSON(cmd, checkjson.CouldNotCheck(reason, nil)); err != nil {
						return err
					}
				}
				return &exitError{code: code}
			}
			if asJSON {
				return checkHooksJSON(cmd, hookcheck.DefaultEnv(root))
			}
			if code := hooksCheck(root, false, out, errOut); code != 0 {
				return &exitError{code: code}
			}
			return nil
		},
	})
	addCheckJSONFlag(cmd, &asJSON)
	return cmd
}

// checkHooksJSON runs the hook check and prints its findings as the shared envelope. The exit
// code is the one of the text form; the COULD NOT CHECK line stays on stderr.
func checkHooksJSON(cmd *cobra.Command, env hookcheck.Env) error {
	res, code := hooksCollect(env, cmd.ErrOrStderr())
	if code == exitCouldNotCheck {
		if err := writeCheckJSON(cmd, checkjson.CouldNotCheck(res.Reason, nil)); err != nil {
			return err
		}
		return &exitError{code: code}
	}
	findings := make([]checkjson.Finding, 0, len(res.Findings))
	for _, msg := range res.Findings {
		findings = append(findings, checkjson.Finding{Key: "check-hooks", Message: msg})
	}
	var details any
	if len(res.Skipped) > 0 {
		details = map[string]any{"skipped": res.Skipped}
	}
	if err := writeCheckJSON(cmd, checkjson.New(findings, details)); err != nil {
		return err
	}
	if len(findings) > 0 {
		return &exitError{code: 1}
	}
	return nil
}
