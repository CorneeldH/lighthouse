package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/checkjson"
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/gate"
	"github.com/CorneeldH/lighthouse/internal/importcheck"
)

// importsTune lets a test replace the process runner and the checkers of `imports check`; nil in
// production.
var importsTune func(env *importcheck.Env, checkers map[importcheck.Lang]importcheck.Checker)

// importsUnchecked is the end of a run that could not check: the reason on stderr, exit 3.
func importsUnchecked(cmd *cobra.Command, err error) error {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "imports: COULD NOT CHECK — %v\n", err)
	return &exitError{code: gate.Unchecked, err: errSilent}
}

// newImportsCommand is `lighthouse imports check`, the gate on undeclared direct imports. Every
// failure to check, flag errors included, is exit 3, never cobra's 1 (a finding).
func newImportsCommand() *cobra.Command {
	imports := &cobra.Command{
		Annotations: agentNotes(annJSON, whyParentJSON, annExample, whyParentExample),
		Use:         "imports check",
		Short:       "Gate on undeclared direct imports",
		Long:        "Exit: 0 every direct import is declared | 1 an undeclared import | 3 COULD NOT CHECK (a usage error, an unknown subcommand and a flag error included).",
		Args:        cobra.ArbitraryArgs,
		// Without RunE cobra prints the help and returns 0: a silently green gate.
		RunE: func(cmd *cobra.Command, args []string) error {
			name := "(none)"
			if len(args) > 0 {
				name = args[0]
			}
			return importsUnchecked(cmd, fmt.Errorf("unknown subcommand %s", name))
		},
	}
	var selected, files []string
	var asJSON bool
	check := &cobra.Command{
		Use:     "check [--lang python|go|node]... [--files PATH]...",
		Short:   "Check that every direct import is declared in a manifest",
		Long:    "Exit: 0 every direct import is declared | 1 an undeclared import | 3 COULD NOT CHECK (a usage error and a flag error included).",
		Example: "  lighthouse imports check --lang go\n  lighthouse imports check --files internal/cli/imports.go",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return importsUncheckedJSON(cmd, fmt.Errorf("unexpected argument %q", args[0]), asJSON)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runImportsCheck(cmd, selected, files, asJSON)
		},
	}
	check.Flags().StringArrayVar(&selected, "lang", nil, "language to check: python, go or node (default: the packs of the manifest)")
	check.Flags().StringArrayVar(&files, "files", nil, "check only the projects these files belong to (repo-relative, or absolute under the root)")
	addCheckJSONFlag(check, &asJSON)
	check.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error { return importsUncheckedJSON(cmd, err, asJSON) })
	imports.SetFlagErrorFunc(check.FlagErrorFunc())
	imports.AddCommand(check)
	imports.AddCommand(newImportsBaselineCommand())
	return imports
}

// newImportsBaselineCommand is `lighthouse imports baseline`: it records the findings the
// repository has now, so the gate reports them as baseline and blocks only on new ones.
func newImportsBaselineCommand() *cobra.Command {
	var selected []string
	var asJSON bool
	baseline := &cobra.Command{
		Use:   "baseline [--lang python|go|node]...",
		Short: "Record the undeclared imports of today as the baseline of the imports gate",
		Long: "Writes .lighthouse/imports-baseline.toml with every undeclared direct import the repository has now.\n" +
			"The gate reports these as [baseline] and never blocks on them; a finding that is not in the file is [new] and blocks.\n" +
			"Run it again after declaring dependencies to shrink the file.\n\n" +
			"Exit: 0 written | 3 COULD NOT CHECK (nothing is written then: a partial baseline would hide debt).",
		Example: "  lighthouse imports baseline\n  lighthouse imports baseline --lang python",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return importsUncheckedJSON(cmd, fmt.Errorf("unexpected argument %q", args[0]), asJSON)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runImportsBaseline(cmd, selected, asJSON)
		},
	}
	baseline.Flags().StringArrayVar(&selected, "lang", nil, "language to record: python, go or node (default: the packs of the manifest)")
	addCheckJSONFlag(baseline, &asJSON)
	baseline.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error { return importsUncheckedJSON(cmd, err, asJSON) })
	return baseline
}

func importsLangs(selected []string) ([]importcheck.Lang, error) { // lighthouse: allow-language
	var languages []importcheck.Lang // lighthouse: allow-language
	for _, l := range selected {
		switch l {
		case "python", "go", nodeKind:
			languages = append(languages, importcheck.Lang(l))
		default:
			return nil, fmt.Errorf("unknown --lang %q: use python, go or node", l)
		}
	}
	return languages, nil
}

// importsUncheckedJSON is importsUnchecked that under asJSON also writes the COULD NOT CHECK
// envelope to stdout; the stderr line and the exit code do not change.
func importsUncheckedJSON(cmd *cobra.Command, err error, asJSON bool) error {
	rc := importsUnchecked(cmd, err)
	return importsJSONOrExit(cmd, rc, asJSON, checkjson.CouldNotCheck(err.Error(), nil))
}

// importsJSONOrExit writes env to stdout under asJSON and then returns rc; a write error wins.
func importsJSONOrExit(cmd *cobra.Command, rc error, asJSON bool, env checkjson.Envelope) error {
	if asJSON {
		if err := writeCheckJSON(cmd, env); err != nil {
			return err
		}
	}
	return rc
}

// importsInputs is what both `imports check` and `imports baseline` run on: the options with
// the checkers, and the env with the test tune applied.
func importsInputs(cmd *cobra.Command, selected, files []string) (importcheck.Options, importcheck.Env, error) {
	languages, err := importsLangs(selected)
	if err != nil {
		return importcheck.Options{}, importcheck.Env{}, err
	}
	root, err := config.RepoRoot()
	if err != nil {
		return importcheck.Options{}, importcheck.Env{}, err
	}
	relFiles, err := importsRelFiles(root, files)
	if err != nil {
		return importcheck.Options{}, importcheck.Env{}, err
	}
	sourceDirs, err := importsSourceDirs()
	if err != nil {
		return importcheck.Options{}, importcheck.Env{}, err
	}
	checkers := importsCheckers(sourceDirs)
	env := importcheck.Env{Root: root, Stdout: cmd.OutOrStdout(), Stderr: cmd.ErrOrStderr()}
	if importsTune != nil {
		importsTune(&env, checkers)
	}
	return importcheck.Options{Root: root, Langs: languages, Files: relFiles, Checkers: checkers}, env, nil
}

// importsBaselineDetails is the details of `imports baseline --json`.
type importsBaselineDetails struct {
	Recorded int    `json:"recorded"`
	File     string `json:"file"`
}

func runImportsBaseline(cmd *cobra.Command, selected []string, asJSON bool) error {
	o, env, err := importsInputs(cmd, selected, nil)
	if err != nil {
		return importsUncheckedJSON(cmd, err, asJSON)
	}
	var stderr bytes.Buffer
	env.Stderr = io.MultiWriter(env.Stderr, &stderr)
	if asJSON {
		env.Stdout = io.Discard
	}
	findings, recordedLangs, rc := importcheck.Record(o, env)
	if rc != 0 {
		return importsJSONOrExit(cmd, &exitError{code: rc, err: errSilent}, asJSON,
			checkjson.CouldNotCheck(importsReason(stderr.String()), nil))
	}
	if err := importcheck.WriteBaseline(o.Root, recordedLangs, findings); err != nil {
		return importsUncheckedJSON(cmd, err, asJSON)
	}
	if asJSON {
		return writeCheckJSON(cmd, checkjson.New(nil, importsBaselineDetails{len(findings), importcheck.BaselinePath}))
	}
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "imports baseline: %d finding(s) recorded in %s\n", len(findings), importcheck.BaselinePath)
	return nil
}

// importsReason turns the stderr lines of a run that could not check into one reason.
func importsReason(stderr string) string {
	var reasons []string
	for _, line := range strings.Split(strings.TrimSpace(stderr), "\n") {
		if line != "" {
			reasons = append(reasons, strings.TrimPrefix(line, "COULD NOT CHECK — "))
		}
	}
	if len(reasons) == 0 {
		return "a project could not be checked"
	}
	return strings.Join(reasons, "; ")
}

// importsCheckDetails is the details of `imports check --json`.
type importsCheckDetails struct {
	Baseline  []checkjson.Finding `json:"baseline,omitempty"`
	Unchecked []string            `json:"unchecked,omitempty"`
}

func importsFindings(findings []importcheck.Finding) []checkjson.Finding {
	var out []checkjson.Finding
	for _, f := range findings {
		out = append(out, checkjson.Finding{Key: f.ID, Path: f.File, Line: f.Line, Message: f.Import + " — " + f.Reason})
	}
	return out
}

// importsEnvelope is the JSON of a run: new findings win over unchecked, as in the exit code.
func importsEnvelope(res importcheck.Result) checkjson.Envelope {
	if res.Code() == gate.Unchecked {
		return checkjson.CouldNotCheck(strings.Join(res.Unchecked, "; "), nil)
	}
	var details *importsCheckDetails
	if len(res.Baseline) > 0 || len(res.Unchecked) > 0 {
		details = &importsCheckDetails{Baseline: importsFindings(res.Baseline), Unchecked: res.Unchecked}
	}
	return checkjson.New(importsFindings(res.New), details)
}

func runImportsCheck(cmd *cobra.Command, selected, files []string, asJSON bool) error {
	if _, err := importsLangs(selected); err != nil {
		return importsUncheckedJSON(cmd, err, asJSON)
	}
	enabled, err := importsEnabled()
	if err != nil {
		return importsUncheckedJSON(cmd, err, asJSON)
	}
	if !enabled {
		return importsJSONOrExit(cmd, nil, asJSON, checkjson.New(nil, nil))
	}
	o, env, err := importsInputs(cmd, selected, files)
	if err != nil {
		return importsUncheckedJSON(cmd, err, asJSON)
	}
	res, err := importcheck.Check(o, env)
	if err != nil {
		importcheck.PrintCouldNotCheck(env.Stderr, err)
		return importsJSONOrExit(cmd, &exitError{code: gate.Unchecked, err: errSilent}, asJSON, checkjson.CouldNotCheck(err.Error(), nil))
	}
	stdout := env.Stdout
	if asJSON {
		stdout = io.Discard
	}
	res.Print(stdout, env.Stderr)
	var rc error
	if code := res.Code(); code != 0 {
		rc = &exitError{code: code, err: errSilent}
	}
	return importsJSONOrExit(cmd, rc, asJSON, importsEnvelope(res))
}

// nodeKind is the language key of the node checker.
const nodeKind = "node"

// importsCheckers is the checker of each language.
func importsCheckers(sourceDirs []string) map[importcheck.Lang]importcheck.Checker { // lighthouse: allow-language
	return map[importcheck.Lang]importcheck.Checker{ // lighthouse: allow-language
		"go":     importcheck.GoChecker{},
		"python": importcheck.PythonChecker{SourceDirs: sourceDirs, MainCheckout: os.Getenv("CLAUDE_PROJECT_DIR")},
		nodeKind: importcheck.NodeChecker{},
	}
}

// importsConfig reads one key through the config reader; set is false when the key is not set.
func importsConfig(key string) (lines []string, set bool, err error) {
	var out, errOut bytes.Buffer
	switch config.Run([]string{key}, &out, &errOut) {
	case 0:
		return strings.Split(strings.TrimRight(out.String(), "\n"), "\n"), true, nil
	case 1:
		return nil, false, nil
	}
	return nil, false, errors.New(strings.TrimSpace(strings.TrimPrefix(errOut.String(), "config: ")))
}

// importsEnabled is `[imports] check`; not set means on.
func importsEnabled() (bool, error) {
	lines, set, err := importsConfig("imports.check")
	if err != nil || !set {
		return true, err
	}
	return lines[0] != "false", nil
}

func importsSourceDirs() ([]string, error) {
	lines, set, err := importsConfig("python.source_dirs")
	if err != nil || !set {
		return nil, err
	}
	var dirs []string
	for _, l := range lines {
		if l != "" {
			dirs = append(dirs, l)
		}
	}
	return dirs, nil
}

// importsRelFiles turns --files into repo-relative, slash-separated paths. An absolute path
// under the root is made relative; a path outside the root is an error (exit 3), never skipped.
func importsRelFiles(root string, files []string) ([]string, error) {
	roots := []string{filepath.Clean(root)}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		roots = append(roots, real)
	}
	var out []string
	for _, f := range files {
		rel := filepath.ToSlash(f)
		if filepath.IsAbs(f) {
			rel = ""
			for _, r := range roots {
				if p, err := filepath.Rel(r, f); err == nil && !escapes(p) {
					rel = filepath.ToSlash(p)
					break
				}
			}
			if rel == "" {
				return nil, fmt.Errorf("--files %s is outside the repository root %s", f, root)
			}
		} else if escapes(filepath.FromSlash(rel)) {
			return nil, fmt.Errorf("--files %s is outside the repository root %s", f, root)
		}
		out = append(out, rel)
	}
	return out, nil
}

func escapes(rel string) bool {
	c := filepath.Clean(rel)
	return c == ".." || strings.HasPrefix(c, ".."+string(filepath.Separator))
}

// withoutNode drops node from the languages.
func withoutNode(langs []importcheck.Lang) []importcheck.Lang { // lighthouse: allow-language
	var kept []importcheck.Lang // lighthouse: allow-language
	for _, l := range langs {
		if l != nodeKind {
			kept = append(kept, l)
		}
	}
	return kept
}

// importsBaselineAfterInit records what a first init finds as the baseline of the imports gate, so
// a repository does not start with a blocking gate on debt it already had (#1042). It never
// fails init: a repository that cannot be checked yet (no uv, no .venv) gets one line saying how
// to record the baseline later, and until then every finding is new.
func importsBaselineAfterInit(root string, out, errOut io.Writer) {
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(importcheck.BaselinePath))); err == nil {
		return
	}
	packLanguages, err := importcheck.ManifestLanguages(root)
	if err != nil {
		return
	}
	// Node is left out on purpose: its checker (knip) can run the project's own JavaScript
	// configuration, and init must not execute code of a repository nobody has reviewed yet.
	checked := withoutNode(packLanguages)
	if len(checked) == 0 {
		return
	}
	sourceDirs, err := importsSourceDirs()
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "imports baseline: COULD NOT CHECK — %v\n", err)
		return
	}
	checkers := importsCheckers(sourceDirs)
	env := importcheck.Env{Root: root, Stdout: io.Discard, Stderr: errOut}
	if importsTune != nil {
		importsTune(&env, checkers)
	}
	findings, recordedLangs, rc := importcheck.Record(importcheck.Options{Root: root, Langs: checked, Checkers: checkers}, env)
	if rc != 0 {
		_, _ = fmt.Fprintln(errOut, "imports baseline: not written — run `lighthouse imports baseline` once the project can be checked; until then every undeclared import is new and blocks.")
		return
	}
	if err := importcheck.WriteBaseline(root, recordedLangs, findings); err != nil {
		_, _ = fmt.Fprintf(errOut, "imports baseline: COULD NOT CHECK — %v\n", err)
		return
	}
	_, _ = fmt.Fprintf(out, "imports baseline: %d existing finding(s) recorded in %s; they are reported, only new ones block.\n", len(findings), importcheck.BaselinePath)
	if len(checked) < len(packLanguages) {
		_, _ = fmt.Fprintln(out, "imports baseline: node not recorded (its checker runs project code); run `lighthouse imports baseline --lang node` once you trust the repository.")
	}
}
