package cli

import (
	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/boardstart"
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// newBoardStartCommand is `lighthouse board-start <nr>` and `lighthouse board-start --reopen <nr>`,
// the port of board_start.py. The arguments are raw (no flag parsing): `<nr>` and `--reopen <nr>`
// are positional there, and a wrong one is a usage line on stdout, not a cobra error.
func newBoardStartCommand() *cobra.Command { return newBoardStartCommandWith(newDefaultForgeOpener()) }

// newBoardStartCommandWith opens the forge with o: the repo, board and token_env of
// lighthouse.toml (LIGHTHOUSE_TOML, else the repo root), and the token of o's
// tokenFallback when no variable holds one.
func newBoardStartCommandWith(o *forgeOpener) *cobra.Command {
	return &cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON),
		Use:         "board-start <nr> | --reopen <nr>",
		Example:     "  lighthouse board-start 123\n  lighthouse board-start --reopen 123",
		Short:       "Move a picked-up issue to In progress on the project board (--reopen: from Done)",
		Long: "Without --reopen: To do and On hold become In progress, and so does a Controller item that\n" +
			"carries the blocked_issue label (parked) outside a controller run; a forge error or a wrong argument\n" +
			"prints one line and still exits 0.\n" +
			"With --reopen: Done becomes In progress, fail-closed (any deviation is a failure).\n" +
			"Without [forge.board] both print `board: skipped` and exit 0.\n\n" +
			"Both pass the block gate before In progress: an issue with an active blocker (open, no merged\n" +
			"PR) keeps its status and prints `board: #<nr> stays at <status> (waits on #<x>)`, exit 0, with\n" +
			"--reopen too (a refusal is no failure). The blockers come from the board read; a lone blocker\n" +
			"at Controller on the board lets it through (#1004). board-start reads no run database, so the\n" +
			"open-run branch of that exception does not apply. A failed board read lets the default mode\n" +
			"through and fails --reopen.\n\n" +
			"Exit: 0 ok or skipped | 1 --reopen failed (wrong usage or any deviation) | 2 broken config.",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			env := boardstart.Env{Config: boardstart.LoadConfig, Forge: forgeOpenWith(o, loadRepoAtConfigPath),
				BlockedLabel: blockedLabelAtConfigPath()}
			code := boardstart.Run(cmd.Context(), env, args, cmd.OutOrStdout())
			if code == 0 {
				return nil
			}
			return &exitError{code: code, err: errSilent}
		},
	}
}

// blockedLabelAtConfigPath is the name of the blocked_issue label in the lighthouse.toml of
// config.Path, "" when that cannot be read (board-start then picks up no parked item).
func blockedLabelAtConfigPath() string {
	repo, err := loadRepoAtConfigPath()
	if err != nil {
		return ""
	}
	return repo.Labels.BlockedIssue
}

// loadRepoAtConfigPath reads the lighthouse.toml of config.Path as a repoconfig.Repo, which
// carries token_env.
func loadRepoAtConfigPath() (repoconfig.Repo, error) {
	path, err := config.Path()
	if err != nil {
		return repoconfig.Repo{}, err
	}
	return repoconfig.LoadFile(path)
}
