package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/sensitiverefs"
)

const (
	// srFound is the exit code of a finding; srCouldNotCheck the one of a check that did not run.
	srFound         = 1
	srCouldNotCheck = 3
	// srSecretEnv holds the name list in CI, where no list file exists.
	srSecretEnv = "LIGHTHOUSE_SENSITIVE_REFS"
	// srConfigFile is the pattern config in the repository root.
	srConfigFile = ".sensitive-refs.toml"
)

// srCouldNotCheckErr says COULD NOT CHECK and exits 3: a check that cannot run never passes.
func srCouldNotCheckErr(errOut io.Writer, msg string) error {
	_, _ = fmt.Fprintf(errOut, "sensitive-refs: COULD NOT CHECK — %s\n", msg)
	return &exitError{code: srCouldNotCheck, err: errSilent}
}

func srUsage(cmd *cobra.Command, msg string) error {
	return srCouldNotCheckErr(cmd.ErrOrStderr(), msg)
}

// newSensitiveRefsCommand is `lighthouse sensitive-refs`, which the pre-push hook block and CI call.
func newSensitiveRefsCommand() *cobra.Command {
	return newSensitiveRefsCommandWith(sensitiverefs.DefaultDeps())
}

func newSensitiveRefsCommandWith(deps sensitiverefs.Deps) *cobra.Command {
	cmd := scanGateCommand(&cobra.Command{
		Annotations: agentNotes(annJSON, whyParentJSON, annExample, whyParentExample),
		Use:         gateSensitiveRefs,
		Short:       "Find references to specific parties, machines and accounts in tracked files",
		Long:        "Exit: 0 clean | 1 a finding | 3 COULD NOT CHECK.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return srUsage(cmd, fmt.Sprintf("unknown subcommand %q", args[0]))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return srUsage(cmd, "a subcommand is required (check)")
		},
	}, srUsage)
	cmd.AddCommand(newSensitiveRefsCheckCommand(deps))
	return cmd
}

func newSensitiveRefsCheckCommand(deps sensitiverefs.Deps) *cobra.Command {
	var prePush bool
	cmd := scanGateCommand(&cobra.Command{
		Annotations: agentNotes(annJSON, "a gate: the caller reads the exit code, the lines are for a human"),
		Use:         "check [--pre-push]",
		Short:       "Scan the tracked files for the patterns of .sensitive-refs.toml and the names of the list",
		Long: "Scan the tracked files under [sensitive_refs] paths for the patterns of " + srConfigFile + " and the\n" +
			"names of the list of this repo (a file next to host.toml, in CI the " + srSecretEnv + " secret).\n" +
			"A finding prints as path:line: kind, never the value or the line; a path that holds a name prints\n" +
			"as (path hidden), line 0 for the name in the path itself.\n\n" +
			"Exit: 0 clean, also with --pre-push when the component is not on | 1 a finding | 3 COULD NOT CHECK.",
		Example: "  lighthouse sensitive-refs check",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return srUsage(cmd, fmt.Sprintf("check takes no arguments, got %d", len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			var rec *gateRecorder // a check by hand is no gate run
			if prePush {
				rec = newGateRecorder(gateSensitiveRefs, srFound)
			}
			return scanGateRun(cmd, srCouldNotCheckErr, rec, func(_ io.Reader, _ io.Writer) (int, error) {
				return sensitiveRefsCheck(deps, rec, prePush, cmd.OutOrStdout())
			})
		},
	}, srUsage)
	cmd.Flags().BoolVar(&prePush, "pre-push", false, "the pre-push hook: do nothing unless the sensitive-refs component is on")
	return cmd
}

// sensitiveRefsCheck prints the findings of the work tree it runs in and returns the exit code;
// an error is COULD NOT CHECK. With prePush it does nothing unless the component is on.
func sensitiveRefsCheck(deps sensitiverefs.Deps, rec *gateRecorder, prePush bool, out io.Writer) (int, error) {
	toplevel, run, err := srStart(rec, prePush)
	if err != nil || !run {
		return 0, err
	}
	repo, paths, err := srSettings(toplevel)
	if err != nil {
		return 0, err
	}
	names, err := srNames(repo)
	if err != nil {
		return 0, err
	}
	findings, err := sensitiverefs.Check(deps, toplevel, filepath.Join(toplevel, srConfigFile), paths, names)
	if err != nil {
		return 0, err
	}
	for _, f := range findings {
		_, _ = fmt.Fprintln(out, f.String())
	}
	if len(findings) > 0 {
		return srFound, nil
	}
	return 0, nil
}

// srStart finds the work tree and, with prePush, whether the component is on; run is false when
// the check has nothing to do.
func srStart(rec *gateRecorder, prePush bool) (toplevel string, run bool, err error) {
	out, err := ssGit(".", "rev-parse", "--show-toplevel")
	toplevel = gitpath.Native(out)
	if err != nil || toplevel == "" {
		return "", false, errors.New("not inside a work tree")
	}
	if !prePush {
		return toplevel, true, nil
	}
	installed, _, err := levels.ReadInstalled(toplevel)
	if err != nil {
		return "", false, fmt.Errorf("could not read %s: %v", levels.InstalledPath, err)
	}
	on := installed.Stand(gateSensitiveRefs) == levels.StandOn
	if !on {
		rec.off()
	}
	return toplevel, on, nil
}

// srNames loads the name list of repo; a missing or empty list says where the list belongs.
func srNames(repo string) ([]sensitiverefs.Name, error) { return srNamesWith(repo, os.Getenv) }

// srNamesWith is srNames with the CI secret read through getenv.
func srNamesWith(repo string, getenv func(string) string) ([]sensitiverefs.Name, error) {
	hostDir := sensitiverefs.HostDir()
	if p := srHostToml(getenv); p != "" {
		hostDir = filepath.Dir(p)
	}
	names, err := sensitiverefs.LoadList(hostDir, repo, getenv(srSecretEnv))
	if errors.Is(err, sensitiverefs.ErrMissing) || errors.Is(err, sensitiverefs.ErrEmpty) {
		return nil, fmt.Errorf("%w: write %s, or set %s in CI", err, srTilde(sensitiverefs.ListPath(hostDir, repo)), srSecretEnv)
	}
	return names, err
}

// srTilde shows path with the home directory as ~, so the account name stays out of a log.
// Only for display: the lookup uses the full path.
func srTilde(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	home = filepath.Clean(home)
	if path == home || strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + path[len(home):]
	}
	return path
}

// srSettings reads forge.repo and [sensitive_refs] paths from the lighthouse.toml of toplevel.
func srSettings(toplevel string) (repo string, paths []string, err error) {
	cfg, err := config.Load(filepath.Join(toplevel, "lighthouse.toml"))
	if err != nil {
		return "", nil, err
	}
	if cfg.Repo == "" {
		return "", nil, errors.New("forge.repo is not set in lighthouse.toml: it names the list of this repo")
	}
	v, err := config.Lookup(cfg, "sensitive_refs.paths")
	if err != nil {
		return "", nil, err
	}
	// config.Load already rejects a paths that is not a list of strings (kStrs), and an unset
	// key gives the default ["."]; this check keeps a failed assertion from scanning everything.
	list, ok := v.([]any)
	if !ok {
		return "", nil, fmt.Errorf("sensitive_refs.paths holds %T, not a list", v)
	}
	if len(list) == 0 {
		// git ls-files with no path lists everything: an empty list would scan the whole repo.
		return "", nil, errors.New("sensitive_refs.paths is empty: name at least one path, or remove the key for the default [\".\"]")
	}
	for _, p := range list {
		s, ok := p.(string)
		if !ok {
			return "", nil, fmt.Errorf("sensitive_refs.paths holds %T, not a string", p)
		}
		paths = append(paths, s)
	}
	return cfg.Repo, paths, nil
}
