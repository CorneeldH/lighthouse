package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/architecture"
	"github.com/CorneeldH/lighthouse/internal/checkjson"
	"github.com/CorneeldH/lighthouse/internal/config"
)

// newArchitectureCommand is `lighthouse architecture`, the commands on the architecture docs.
func newArchitectureCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "architecture",
		Short: "Generate and check the architecture docs",
	}
	cmd.AddCommand(newArchitectureGenerateCommand(), newArchitectureCheckCommand(), newArchitectureAffectedCommand(), newArchitectureClosesCommand())
	return usageSelf(cmd)
}

// architectureConfig resolves the repo root and config of one subcommand. done is true when the
// command is finished: opted out (nil error) or COULD NOT CHECK (exit 3).
func architectureConfig(cmd *cobra.Command, sub string) (root string, cfg architecture.Config, done bool, err error) {
	return architectureConfigJSON(cmd, sub, false)
}

// architectureConfigJSON is architectureConfig for a command with --json: under asJSON the
// COULD NOT CHECK envelope and the off envelope (status ok, no findings) go to stdout.
func architectureConfigJSON(cmd *cobra.Command, sub string, asJSON bool) (root string, cfg architecture.Config, done bool, err error) {
	errOut := cmd.ErrOrStderr()
	couldNot := func(reason string) error { return architectureCouldNot(cmd, sub, asJSON, reason) }
	root, rerr := config.RepoRoot()
	if rerr != nil {
		return "", cfg, true, couldNot("no repository root: LIGHTHOUSE_REPO_ROOT is not set and git rev-parse --show-toplevel failed")
	}
	cfg, cerr := architecture.ReadConfig(root)
	if cerr != nil {
		return "", cfg, true, couldNot(fmt.Sprintf("lighthouse.toml: %v", cerr))
	}
	if cfg.Dir == "" {
		_, _ = fmt.Fprintf(errOut, "architecture %s: off: [paths] architecture is not set in lighthouse.toml\n", sub)
		if asJSON {
			return "", cfg, true, writeCheckJSON(cmd, checkjson.New(nil, nil))
		}
		return "", cfg, true, nil
	}
	return root, cfg, false, nil
}

// architectureCouldNot reports COULD NOT CHECK on stderr, as an envelope on stdout under --json,
// and returns the exit 3 error.
func architectureCouldNot(cmd *cobra.Command, sub string, asJSON bool, reason string) error {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "architecture %s: COULD NOT CHECK — %s\n", sub, reason)
	if asJSON {
		if err := writeCheckJSON(cmd, checkjson.CouldNotCheck(reason, nil)); err != nil {
			return err
		}
	}
	return &exitError{code: exitCouldNotCheck}
}

// architectureFindings prints the findings as text or as one envelope and returns the exit 1
// error when there is a finding.
func architectureFindings(cmd *cobra.Command, asJSON bool, lines []string) error {
	if asJSON {
		if err := writeCheckJSON(cmd, checkjson.New(lineFindings("architecture.check", lines), nil)); err != nil {
			return err
		}
	} else {
		printLines(cmd.OutOrStdout(), lines)
	}
	if len(lines) > 0 {
		return &exitError{code: 1}
	}
	return nil
}

func newArchitectureGenerateCommand() *cobra.Command {
	return scriptCommand(&cobra.Command{
		Annotations: agentNotes(annJSON, "it writes the generated blocks into the architecture docs; the files are the result"),
		Use:         "generate",
		Short:       "Write the generated blocks of the architecture docs",
		Example:     "  lighthouse architecture generate",
		Long: "Rewrites the block between the architecture markers of each doc under [paths] architecture\n" +
			"and prints each changed path. Nothing outside the markers is touched. go list runs only when a\n" +
			"go.mod is tracked. factory.md is required in the lighthouse repo (go.mod and cmd/lighthouse); generate never creates it.\n" +
			"Exit: 0 done or off ([paths] architecture not set) | 1 factory.md is missing (the other\n" +
			"blocks are written) | 3 COULD NOT CHECK (no repo root,\n" +
			"unparsable lighthouse.toml, go list or git ls-files failed, unparsable front matter).",
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, cfg, done, err := architectureConfig(cmd, "generate")
			if done {
				return err
			}
			changed, gerr := architecture.Generate(root, cfg)
			if errors.Is(gerr, architecture.ErrFactoryMissing) {
				printLines(cmd.OutOrStdout(), changed)
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "architecture generate: %s/factory.md is missing: write it by hand\n", cfg.Dir)
				return &exitError{code: 1}
			}
			if gerr != nil {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "architecture generate: COULD NOT CHECK — %v\n", gerr)
				return &exitError{code: exitCouldNotCheck}
			}
			printLines(cmd.OutOrStdout(), changed)
			return nil
		},
	})
}

// printLines writes each line on its own line.
func printLines(w io.Writer, lines []string) {
	for _, l := range lines {
		_, _ = fmt.Fprintln(w, l)
	}
}

func newArchitectureCheckCommand() *cobra.Command {
	var asJSON bool
	cmd := scriptCommand(&cobra.Command{
		Use:     "check",
		Short:   "Check the architecture docs against the repo",
		Example: "  lighthouse architecture check",
		Long: "Prints each finding as path:line: message; notes (the (no test yet) counts) go to stderr.\n" +
			"go list runs only when a go.mod is tracked; factory.md is required in the lighthouse repo (go.mod and cmd/lighthouse).\n" +
			"A tracked file under a directory of [paths] retired is a finding, in every repo.\n" +
			"Exit: 0 no finding or off ([paths] architecture not set) | 1 at least one finding |\n" +
			"3 COULD NOT CHECK (no repo root, unparsable lighthouse.toml or front matter, go list or\n" +
			"git ls-files failed).",
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, cfg, done, err := architectureConfigJSON(cmd, "check", asJSON)
			if done {
				return err
			}
			res, cerr := architecture.Check(root, cfg)
			if cerr != nil {
				return architectureCouldNot(cmd, "check", asJSON, cerr.Error())
			}
			printLines(cmd.ErrOrStderr(), res.Notes)
			return architectureFindings(cmd, asJSON, res.Findings)
		},
	})
	addCheckJSONFlag(cmd, &asJSON)
	return cmd
}

func newArchitectureClosesCommand() *cobra.Command {
	var asJSON bool
	cmd := scriptCommand(&cobra.Command{
		Annotations: agentNotes(annStdin, "payload"),
		Use:         "closes",
		Short:       "Check that a PR body closes no issue that is still on the way in",
		Example:     "  gh pr view 123 --json body --jq .body | lighthouse architecture closes",
		Long: "Reads the PR body from stdin. Prints one line per `<keyword> #N` that names the issue of an\n" +
			"on_the_way line of factory.md, with what to do about it. factory.md exists only in the lighthouse\n" +
			"repo (go.mod and cmd/lighthouse): in any other repo closes prints a skip line to stderr and\n" +
			"exits 0.\n" +
			"Exit: 0 no hit, off ([paths] architecture not set) or not the lighthouse repo | 1 at least one hit | 3 COULD NOT CHECK\n" +
			"(no repo root, unparsable lighthouse.toml or front matter, factory.md missing, stdin unreadable).",
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, cfg, done, err := architectureConfigJSON(cmd, "closes", asJSON)
			if done {
				return err
			}
			body, rerr := io.ReadAll(cmd.InOrStdin())
			if rerr != nil {
				return architectureCouldNot(cmd, "closes", asJSON, fmt.Sprintf("stdin: %v", rerr))
			}
			hits, cerr := architecture.ClosesOnTheWay(root, cfg, string(body))
			if errors.Is(cerr, architecture.ErrNoFactoryRepo) {
				const reason = "not the lighthouse repo (no package cmd/lighthouse)"
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "architecture closes: skipped — %s\n", reason)
				if asJSON {
					return writeCheckJSON(cmd, checkjson.New(nil, map[string][]string{"skipped": {reason}}))
				}
				return nil
			}
			if cerr != nil {
				return architectureCouldNot(cmd, "closes", asJSON, cerr.Error())
			}
			return architectureClosesReport(cmd, asJSON, cfg.Dir, hits)
		},
	})
	addCheckJSONFlag(cmd, &asJSON)
	return cmd
}

// architectureClosesReport prints the hits as text or as one envelope and returns the exit 1
// error when there is a hit.
func architectureClosesReport(cmd *cobra.Command, asJSON bool, dir string, hits []architecture.CloseHit) error {
	var findings []checkjson.Finding
	for _, h := range hits {
		msg := fmt.Sprintf("#%d is still on the way in: remove the line for %s from %s/factory.md; "+
			"or correct the body when it names the wrong issue; push a new commit with that change, because editing only the PR body does not clear this check on the tick",
			h.Issue, h.Path, dir)
		findings = append(findings, checkjson.Finding{Key: "architecture.closes", Path: h.Path, Message: msg})
		if !asJSON {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), msg)
		}
	}
	if asJSON {
		if err := writeCheckJSON(cmd, checkjson.New(findings, nil)); err != nil {
			return err
		}
	}
	if len(hits) > 0 {
		return &exitError{code: 1}
	}
	return nil
}

func newArchitectureAffectedCommand() *cobra.Command {
	var commit string
	var except []string
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "affected",
		Short:   "Show which areas the diff affects and whether their doc is in it",
		Example: "  lighthouse architecture affected --except product",
		Long: "Prints one line per affected area: <area> <area doc> touched|untouched. The changed files are\n" +
			"those of HEAD against its merge-base with origin/<[forge] default_branch>, or of --commit.\n" +
			"A file belongs to an area through its packages, skills or paths (a path with affects: false\n" +
			"does not count); a file under no area does not count. --except <area> (repeatable) leaves\n" +
			"an area out of the output and the exit code.\n" +
			"Exit: 0 every affected area is touched, none is affected, or off ([paths] architecture not set) |\n" +
			"1 at least one area is untouched | 2 usage error (a --commit that starts with '-') | 3 COULD NOT CHECK (no repo root, unparsable lighthouse.toml\n" +
			"or front matter, an empty diff, git failed, an unknown area in --except).",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.HasPrefix(commit, "-") {
				return usageErr(fmt.Errorf("architecture affected: --commit %q is not a commit", commit))
			}
			root, cfg, done, err := architectureConfigJSON(cmd, "affected", asJSON)
			if done {
				return err
			}
			statuses, aerr := architectureAffected(root, cfg, commit, except)
			if aerr != nil {
				return architectureCouldNot(cmd, "affected", asJSON, aerr.Error())
			}
			return architectureAffectedReport(cmd, asJSON, statuses)
		},
	}
	cmd.Flags().StringVar(&commit, "commit", "", "use the files of this commit instead of the diff against the merge-base")
	cmd.Flags().StringArrayVar(&except, "except", nil, "leave this area out (repeatable)")
	addCheckJSONFlag(cmd, &asJSON)
	return scriptCommand(cmd)
}

// architectureAffectedReport prints the area statuses as text lines or as one envelope and
// returns the exit 1 error when an area is untouched.
func architectureAffectedReport(cmd *cobra.Command, asJSON bool, statuses []architecture.AreaStatus) error {
	code := 0
	var findings []checkjson.Finding
	areas := []affectedArea{}
	for _, s := range statuses {
		word := "touched"
		if !s.Touched {
			word, code = "untouched", 1
			findings = append(findings, checkjson.Finding{Key: "architecture.affected", Path: s.DocPath,
				Message: fmt.Sprintf("area %s is affected by the diff but its doc %s is not in it", s.Area, s.DocPath)})
		}
		areas = append(areas, affectedArea{Area: s.Area, Doc: s.DocPath, Touched: s.Touched})
		if !asJSON {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s %s %s\n", s.Area, s.DocPath, word)
		}
	}
	if asJSON {
		if err := writeCheckJSON(cmd, checkjson.New(findings, map[string][]affectedArea{"areas": areas})); err != nil {
			return err
		}
	}
	if code != 0 {
		return &exitError{code: code}
	}
	return nil
}

// affectedArea is one entry of details.areas of `architecture affected --json`.
type affectedArea struct {
	Area    string `json:"area"`
	Doc     string `json:"doc"`
	Touched bool   `json:"touched"`
}

// architectureAffected reads the default branch, the changed files and the affected areas.
func architectureAffected(root string, cfg architecture.Config, commit string, except []string) ([]architecture.AreaStatus, error) {
	branch := ""
	if commit == "" {
		var out, errOut bytes.Buffer
		if code := config.Run([]string{"forge.default_branch"}, &out, &errOut); code != 0 {
			return nil, fmt.Errorf("cannot read forge.default_branch: %s", strings.TrimSpace(errOut.String()))
		}
		branch = strings.TrimSpace(out.String())
	}
	changed, err := architecture.ChangedFiles(root, branch, commit)
	if err != nil {
		return nil, emptyDiffHint(err, branch, commit)
	}
	return architecture.Affected(root, cfg, changed, except)
}

// emptyDiffHint says what was empty: the given commit (a merge commit has no files of its own), or
// HEAD against origin/<branch>, where --commit is the way out. Any other error passes unchanged.
func emptyDiffHint(err error, branch, commit string) error {
	switch {
	case !errors.Is(err, architecture.ErrEmptyDiff):
		return err
	case commit != "":
		return fmt.Errorf("%w: commit %s has no changed files", err, commit)
	default:
		return fmt.Errorf("%w: HEAD has no change against origin/%s; pass --commit <sha>", err, branch)
	}
}
