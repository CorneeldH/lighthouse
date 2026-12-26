package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/agentaudit"
	"github.com/CorneeldH/lighthouse/internal/checkjson"
	"github.com/CorneeldH/lighthouse/internal/config"
)

// newAgentAuditCommand is `lighthouse agent-audit`. The hook register it reads for
// Env.HookNames is filled by the blank import of internal/hooks in hook.go.
func newAgentAuditCommand() *cobra.Command {
	var repoOnly, strict, asJSON bool
	var only []string
	cmd := scriptCommand(&cobra.Command{
		Use:     "agent-audit [--repo-only] [--only <part>]... [--strict]",
		Short:   "Audit all agentic configuration: sources, conflicts, overlap, surface. Changes nothing.",
		Example: "  lighthouse agent-audit --repo-only --only conflicts\n  lighthouse agent-audit --strict",
		Long: "Audit all agentic configuration of this repository, its user and its enabled plugins.\n" +
			"Changes nothing.\n\n" +
			"Sections, in this order: Sources (a status per source), Conflicts, Overlap candidates,\n" +
			"Surface (the always-loaded skills, commands and agents) and Inventory. Every finding has a\n" +
			"stable key; `[agent_audit] ignore` in lighthouse.toml hides it. `[agent_audit] top` is the\n" +
			"number of largest posts, `description_max_chars` the description length reported as too long.\n\n" +
			"--repo-only skips the user config and the plugins; --only shows only inventory, conflicts,\n" +
			"overlap or surface (repeatable; Sources is always shown).\n\n" +
			"Exit:\n" +
			"  0  measured; without --strict also with findings or a source that could not be checked\n" +
			"  1  --strict and a shown conflict or overlap candidate that is not in ignore\n" +
			"  2  wrong usage\n" +
			"  3  COULD NOT CHECK: the audit as a whole could not measure (no repository root, a broken\n" +
			"     lighthouse.toml; `agent-audit: COULD NOT CHECK — <reason>` on stderr), or --strict and a\n" +
			"     source or hook that could not be checked (managed settings excepted: they are never read)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := checkAuditParts(only); err != nil {
				return err
			}
			env, o, err := agentAuditSetup(repoOnly)
			if err != nil {
				return auditCouldNotCheck(cmd, asJSON, err)
			}
			o.Only, o.Strict = only, strict
			if asJSON {
				return agentAuditJSON(cmd, env, o)
			}
			if code := agentaudit.Run(env, o, cmd.OutOrStdout(), cmd.ErrOrStderr()); code != 0 {
				return &exitError{code: code}
			}
			return nil
		},
	})
	cmd.Flags().BoolVar(&repoOnly, "repo-only", false, "read only the repository: no user config, no plugins")
	cmd.Flags().StringArrayVar(&only, "only", nil, "show only this part: inventory, conflicts, overlap or surface (repeatable)")
	addCheckJSONFlag(cmd, &asJSON)
	cmd.Flags().BoolVar(&strict, "strict", false, "exit 1 on a finding outside ignore, 3 on a source or hook that could not be checked")
	return cmd
}

// checkAuditParts is a usage error for an --only value that is no part.
func checkAuditParts(only []string) error {
	for _, part := range only {
		if !slices.Contains(agentaudit.Parts, part) {
			return usageErr(fmt.Errorf("argument --only: invalid choice: '%s' (choose from %s)",
				part, strings.Join(agentaudit.Parts, ", ")))
		}
	}
	return nil
}

// agentAuditSetup is everything before the measuring: the repository root, the options of
// lighthouse.toml and the environment. Its error is a COULD NOT CHECK.
func agentAuditSetup(repoOnly bool) (agentaudit.Env, agentaudit.Options, error) {
	root, err := config.RepoRoot()
	if err != nil {
		return agentaudit.Env{}, agentaudit.Options{}, err
	}
	o, err := agentAuditOptions()
	if err != nil {
		return agentaudit.Env{}, o, err
	}
	env, err := agentaudit.DefaultEnv(root)
	env.RepoOnly = repoOnly
	return env, o, err
}

// auditCouldNotCheck is the COULD NOT CHECK of the audit as a whole: the line on stderr and,
// under --json, the envelope on stdout.
func auditCouldNotCheck(cmd *cobra.Command, asJSON bool, cause error) error {
	code := agentaudit.CouldNotCheck(cmd.ErrOrStderr(), cause)
	if asJSON {
		if err := writeCheckJSON(cmd, checkjson.CouldNotCheck(cause.Error(), nil)); err != nil {
			return err
		}
	}
	return &exitError{code: code}
}

// agentAuditJSON measures and prints the findings as the shared envelope; the exit code is the
// one of the text form.
func agentAuditJSON(cmd *cobra.Command, env agentaudit.Env, o agentaudit.Options) error {
	data, code, err := agentaudit.Audit(env, o)
	if err != nil {
		return auditCouldNotCheck(cmd, true, err)
	}
	if err := writeCheckJSON(cmd, auditEnvelope(data, code)); err != nil {
		return err
	}
	if code != 0 {
		return &exitError{code: code}
	}
	return nil
}

// auditSource is one source or hook status in the details.
type auditSource struct {
	Source string `json:"source"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

// auditEnvelope is the envelope of a measured audit: conflicts and overlap candidates as
// findings (also at exit 0), the sources and the stale ignore keys as details. Exit 3 after a
// measurement is a --strict source or hook that could not be checked.
func auditEnvelope(d agentaudit.Data, code int) checkjson.Envelope {
	all := append(slices.Clone(d.Conflicts), d.Overlap...)
	findings := make([]checkjson.Finding, 0, len(all))
	for _, f := range all {
		findings = append(findings, checkjson.Finding{Key: f.Key, Message: strings.Join(f.Text, " ")})
	}
	if code == exitCouldNotCheck {
		return checkjson.CouldNotCheck(unmeasuredReason(d.Statuses), findings)
	}
	return checkjson.New(findings, auditDetails(d, all))
}

// auditDetails are the sources, the stale ignore keys and the sources of each finding.
func auditDetails(d agentaudit.Data, all []agentaudit.Finding) map[string]any {
	sources := make([]auditSource, 0, len(d.Statuses))
	for _, s := range d.Statuses {
		sources = append(sources, auditSource{s.Source, s.State, s.Reason})
	}
	details := map[string]any{"sources": sources}
	if len(d.Stale) > 0 {
		details["stale_ignore"] = d.Stale
	}
	bySources := map[string][]string{}
	for _, f := range all {
		if len(f.Sources) > 0 {
			bySources[f.Key] = f.Sources
		}
	}
	if len(bySources) > 0 {
		details["finding_sources"] = bySources
	}
	return details
}

// unmeasuredReason names the sources and hooks that could not be checked (managed settings are
// never read, so never named).
func unmeasuredReason(statuses []agentaudit.Status) string {
	var parts []string
	for _, s := range statuses {
		if s.State == agentaudit.StateCouldNotCh && s.Source != agentaudit.SourceManaged {
			parts = append(parts, strings.TrimSuffix(s.Source+": "+s.Reason, ": "))
		}
	}
	return "--strict: could not check " + strings.Join(parts, "; ")
}

// agentAuditOptions are the [agent_audit] keys of lighthouse.toml; a missing file gives the
// defaults, a broken one an error.
func agentAuditOptions() (agentaudit.Options, error) {
	var o agentaudit.Options
	path, err := config.Path()
	if err != nil {
		return o, err
	}
	cfg, err := config.Load(path)
	if err != nil {
		if _, statErr := os.Stat(path); !errors.Is(statErr, fs.ErrNotExist) {
			return o, err
		}
		if cfg, err = config.Parse(nil, path); err != nil {
			return o, err
		}
	}
	ignore, err := config.Lookup(cfg, "agent_audit.ignore")
	if err != nil {
		return o, err
	}
	list, ok := ignore.([]any)
	if !ok {
		return o, fmt.Errorf("agent_audit.ignore is %T, not a list", ignore)
	}
	for _, k := range list {
		key, ok := k.(string)
		if !ok {
			return o, fmt.Errorf("agent_audit.ignore holds %T, not a string", k)
		}
		o.Ignore = append(o.Ignore, key)
	}
	top, err := config.Lookup(cfg, "agent_audit.top")
	if err != nil {
		return o, err
	}
	maxDesc, err := config.Lookup(cfg, "agent_audit.description_max_chars")
	if err != nil {
		return o, err
	}
	t, okTop := top.(int64)
	m, okMax := maxDesc.(int64)
	if !okTop || !okMax {
		return o, fmt.Errorf("agent_audit.top and agent_audit.description_max_chars must be integers, not %T and %T", top, maxDesc)
	}
	o.Top, o.MaxDesc = int(t), int(m)
	return o, nil
}
