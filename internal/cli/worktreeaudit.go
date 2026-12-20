package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/prbody"
	"github.com/CorneeldH/lighthouse/internal/procrun"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/worktreeaudit"
)

func defaultWorktreeAuditEnv() worktreeaudit.Env {
	o := newForgeOpener(os.Getenv, prbody.LoopbackAPIURL(os.Getenv(prbody.GitHubAPIURLEnv)))
	o.tokenFallback = forgeTokenFallback
	return worktreeAuditEnvWith(o)
}

// worktreeAuditEnvWith is the environment of worktree-audit with o as the opener of the forge.
// The repo is the one of the lighthouse.toml that config.Path names (LIGHTHOUSE_TOML is honoured);
// git runs for real.
func worktreeAuditEnvWith(o *forgeOpener) worktreeaudit.Env {
	return worktreeaudit.Env{
		Run: procrun.Exec(worktreeaudit.GitTimeout),
		Forge: func() (forge.Forge, error) {
			path, err := config.Path()
			if err != nil {
				return nil, err
			}
			repo, err := repoconfig.LoadFile(path)
			if err != nil {
				return nil, err
			}
			rf, err := o.forRepo(context.Background(), repo)
			if err != nil {
				return nil, err
			}
			return rf.Forge, nil
		},
		Config: func() (*config.Config, error) {
			path, err := config.Path()
			if err != nil {
				return nil, err
			}
			return config.Load(path)
		},
		Alive: worktreeaudit.PidAlive,
	}
}

// auditViews are the mutually exclusive view flags, in the order argparse defined them.
var auditViews = []string{"cleanup", "sessions", "origin", "kpi", "only", "issue"}

// ownCwd is Path.cwd().resolve(): the cwd with its symlinks resolved.
func ownCwd() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(wd); err == nil {
		return real, nil
	}
	return wd, nil
}

// auditFlags are the values of the worktree-audit flags that the run reads.
type auditFlags struct {
	sessions, origin, kpi, json bool
	only, issue, repo           string
}

// parseAuditFlags checks that at most one view is chosen and reads --issue as the int Python would.
func parseAuditFlags(cmd *cobra.Command, f auditFlags) (int, error) {
	var chosen []string
	for _, name := range auditViews {
		if cmd.Flags().Changed(name) {
			chosen = append(chosen, name)
		}
	}
	if len(chosen) > 1 {
		return 0, usageErr(fmt.Errorf("argument --%s: not allowed with argument --%s", chosen[1], chosen[0]))
	}
	nr := 0
	if cmd.Flags().Changed("issue") {
		var ok bool
		if nr, ok = pyInt(f.issue); !ok {
			return 0, usageErr(fmt.Errorf("argument --issue: invalid int value: '%s'", f.issue))
		}
	}
	return nr, nil
}

// collectAudit gathers the rows; a Failure of the collection is printed and exits with its code.
func collectAudit(cmd *cobra.Command, e worktreeaudit.Env, repo string) (*worktreeaudit.Audit, error) {
	audit, err := worktreeaudit.Collect(cmd.Context(), e, repo)
	if err == nil {
		return audit, nil
	}
	var failure *worktreeaudit.Failure
	if errors.As(err, &failure) {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), failure.Message)
		return nil, &exitError{code: failure.Code, err: errSilent}
	}
	return nil, err
}

// worktreeAuditDoc is `--json`: the data of the one view the text shows, under the key of that
// view. Exactly one field is set.
type worktreeAuditDoc struct {
	Cleanup  *[]worktreeaudit.RowDoc `json:"cleanup,omitempty"`
	Sessions *[]worktreeaudit.RowDoc `json:"sessions,omitempty"`
	Origin   *[]worktreeaudit.RowDoc `json:"origin,omitempty"`
	KPI      *worktreeaudit.KPIDoc   `json:"kpi,omitempty"`
	Only     *worktreeaudit.OnlyDoc  `json:"only,omitempty"`
	Issue    *worktreeaudit.IssueDoc `json:"issue,omitempty"`
}

// emitAudit prints the text of a view, or its doc as JSON.
func emitAudit(cmd *cobra.Command, asJSON bool, text string, doc worktreeAuditDoc) error {
	if asJSON {
		return writeJSON(cmd.OutOrStdout(), doc)
	}
	_, err := fmt.Fprint(cmd.OutOrStdout(), text)
	return err
}

// printOnlyView is `--only <branch>`: exit 1 when the branch is not cleanable.
func printOnlyView(cmd *cobra.Command, view worktreeaudit.View, rows []worktreeaudit.Row, f auditFlags) error {
	cwd, err := ownCwd()
	if err != nil {
		return err
	}
	res := view.OnlyResult(rows, f.only, cwd)
	doc := res.Doc()
	if err := emitAudit(cmd, f.json, res.Text(), worktreeAuditDoc{Only: &doc}); err != nil {
		return err
	}
	if !res.Cleanable {
		return &exitError{code: 1, err: errSilent}
	}
	return nil
}

// printIssueView is `--issue <nr>`: exit 2 when the PR lookup failed.
func printIssueView(cmd *cobra.Command, e worktreeaudit.Env, view worktreeaudit.View, audit *worktreeaudit.Audit, nr int, asJSON bool) error {
	cwd, err := ownCwd()
	if err != nil {
		return err
	}
	heads, ok := worktreeaudit.IssuePRHeads(cmd.Context(), e, audit.Repo, nr)
	res := view.IssueResult(audit.Rows, nr, heads, ok, cwd)
	doc := res.Doc()
	if err := emitAudit(cmd, asJSON, res.Text(), worktreeAuditDoc{Issue: &doc}); err != nil {
		return err
	}
	if !ok {
		return &exitError{code: 2, err: errSilent}
	}
	return nil
}

// printTableView is the views that need no argument: the one flag that was set, else the cleanup.
func printTableView(cmd *cobra.Command, view worktreeaudit.View, rows []worktreeaudit.Row, f auditFlags) error {
	switch {
	case f.sessions:
		d := view.SessionRows(rows)
		return emitAudit(cmd, f.json, view.Sessions(rows), worktreeAuditDoc{Sessions: &d})
	case f.origin:
		d := view.OriginRows(rows)
		return emitAudit(cmd, f.json, view.Origin(rows), worktreeAuditDoc{Origin: &d})
	case f.kpi:
		d := view.KPICounts(rows)
		return emitAudit(cmd, f.json, view.KPI(rows), worktreeAuditDoc{KPI: &d})
	}
	d := view.CleanupRows(rows)
	return emitAudit(cmd, f.json, view.Cleanup(rows), worktreeAuditDoc{Cleanup: &d})
}

// runWorktreeAudit is `worktree-audit`: flags, collection, then the one view that was chosen.
func runWorktreeAudit(cmd *cobra.Command, env worktreeaudit.Env, f auditFlags) error {
	nr, err := parseAuditFlags(cmd, f)
	if err != nil {
		return err
	}
	e := env
	e.Stderr = cmd.ErrOrStderr()
	if e.Home == "" {
		e.Home, _ = os.UserHomeDir()
	}
	audit, err := collectAudit(cmd, e, f.repo)
	if err != nil {
		return err
	}
	view := worktreeaudit.View{Policy: audit.Policy, Alive: e.Alive, Root: audit.Root}
	switch {
	case cmd.Flags().Changed("only"):
		return printOnlyView(cmd, view, audit.Rows, f)
	case cmd.Flags().Changed("issue"):
		return printIssueView(cmd, e, view, audit, nr, f.json)
	}
	return printTableView(cmd, view, audit.Rows, f)
}

// newWorktreeAuditCommand is `lighthouse worktree-audit`, the port of worktree_audit.py. env starts
// git, opens the forge, reads the config and measures pids; a test hands in a replay.
func newWorktreeAuditCommand(env worktreeaudit.Env) *cobra.Command {
	var cleanup, sessions, origin, kpi, asJSON bool
	var only, issue, repo string
	cmd := scriptCommand(&cobra.Command{
		Example: "  lighthouse worktree-audit --kpi\n  lighthouse worktree-audit --only issue-123-my-slug",
		Use:     "worktree-audit [--cleanup|--sessions|--origin|--kpi|--only <branch>|--issue <nr>] [--repo <path>] [--json]",
		Short:   "Audit worktrees, branches, PR state and sessions. Changes nothing.",
		Long: "Audit worktrees, branches, PR state and sessions. Changes nothing.\n\n" +
			"One row per branch (local or on origin), plus detached worktrees and orphan directories under\n" +
			"the configured worktree root (default .claude/worktrees), each judged on a ladder whose first hit wins. Git runs read-only; the printed\n" +
			"commands are for a human to paste. The default branch comes from `[forge] default_branch`, the\n" +
			"protected refs and paths from `[worktree_audit]`, the repo of the PR lookup from `[forge] repo`.\n\n" +
			"Exit: 0 ok (--only: cleanable) | 1 --only: not cleanable, or git cannot read the repo |\n" +
			"2 wrong usage, a broken config, or --issue: the PR lookup failed.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runWorktreeAudit(cmd, env, auditFlags{sessions: sessions, origin: origin, kpi: kpi, json: asJSON, only: only, issue: issue, repo: repo})
		},
	})
	cmd.Flags().BoolVar(&cleanup, "cleanup", false, "full table + command blocks (default)")
	cmd.Flags().BoolVar(&sessions, "sessions", false, "claude --resume per row, sorted by last session")
	cmd.Flags().BoolVar(&origin, "origin", false, "remote rows only")
	cmd.Flags().BoolVar(&kpi, "kpi", false, "the KPI numbers, one line")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the data of the chosen view as one line of JSON, under the key of that view")
	cmd.Flags().StringVar(&only, "only", "", "one branch + cleanup: yes|no (exit 0 only on yes), for lighthouse-close-issue")
	cmd.Flags().StringVar(&issue, "issue", "", "all branches of an issue, one block each with cleanup: yes|no "+
		"(exit 2 if the PR lookup fails), for lighthouse-close-issue")
	cmd.Flags().StringVar(&repo, "repo", "", "path to the main checkout (default: from git worktree list)")
	return cmd
}
